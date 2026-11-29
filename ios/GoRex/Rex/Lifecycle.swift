import Foundation

/// A server-managed tab/session lifecycle state (`gorex.lifecycle.*` and
/// `gorex.lifecycle_changed`, docs/MOD-017-lifecycle.md).
nonisolated enum LifecycleState: String, Equatable, Sendable {
    case pending
    case spawning
    case awaitingPrompt = "awaiting_prompt"
    case ready
    case busy
    case idle
    case closing
    case closed
    case failed

    /// Whether the lifecycle has ended and will not transition further.
    var isTerminal: Bool { self == .closed || self == .failed }

    /// Whether the lifecycle is still live (not closing, closed, or failed).
    var isActive: Bool { !isTerminal && self != .closing }
}

/// Local snapshot of one server-managed lifecycle kept on `Host`
/// (docs/IOS-039-lifecycle-client.md).
nonisolated struct LifecycleRecord: Equatable, Sendable {
    var id: String
    var owner: String
    var kind: String
    var state: LifecycleState
    var seq: Int
    var substatus: String?
    var projectID: String?
    var tabID: String?
    var paneIDs: [String]
    var agentID: String?
    var tookOverAt: Date?
    var error: String?
    var errorCode: String?
    var rolledBack: Bool

    /// Whether this record can supply the row's existing `sparkles` agent mark
    /// when a block-level `AgentActor` signal is absent.
    var showsAgentMark: Bool {
        kind == "agent" && state.isActive && tookOverAt == nil
    }

    init(
        id: String,
        owner: String = LifecycleSpawnSpec.defaultOwner,
        kind: String = "agent",
        state: LifecycleState,
        seq: Int = 0,
        substatus: String? = nil,
        projectID: String? = nil,
        tabID: String? = nil,
        paneIDs: [String] = [],
        agentID: String? = nil,
        tookOverAt: Date? = nil,
        error: String? = nil,
        errorCode: String? = nil,
        rolledBack: Bool = false
    ) {
        self.id = id
        self.owner = owner
        self.kind = kind
        self.state = state
        self.seq = seq
        self.substatus = substatus
        self.projectID = projectID
        self.tabID = tabID
        self.paneIDs = paneIDs
        self.agentID = agentID
        self.tookOverAt = tookOverAt
        self.error = error
        self.errorCode = errorCode
        self.rolledBack = rolledBack
    }

    /// Parses a `gorex.lifecycle_changed` payload or the `lifecycle` object of
    /// `gorex.lifecycle.spawn` / `gorex.lifecycle.get`.
    init?(json: [String: Any]) {
        guard let id = (json["id"] as? String).flatMap({ $0.isEmpty ? nil : $0 }),
              let rawState = json["state"] as? String,
              let state = LifecycleState(rawValue: rawState)
        else { return nil }

        func nonEmpty(_ key: String) -> String? {
            (json[key] as? String).flatMap { $0.isEmpty ? nil : $0 }
        }

        self.id = id
        self.owner = json["owner"] as? String ?? ""
        self.kind = nonEmpty("kind") ?? "agent"
        self.state = state
        self.seq = (json["seq"] as? Int) ?? (json["lifecycle_seq"] as? Int) ?? 0
        self.substatus = nonEmpty("substatus")
        self.projectID = nonEmpty("project_id")
        self.tabID = nonEmpty("tab_id")

        var panes: [String] = []
        if let ids = json["pane_ids"] as? [String] {
            panes = ids.filter { !$0.isEmpty }
        } else if let ids = json["pane_ids"] as? [Any] {
            panes = ids.compactMap { ($0 as? String).flatMap { $0.isEmpty ? nil : $0 } }
        }
        if panes.isEmpty, let list = json["panes"] as? [[String: Any]] {
            panes = list.compactMap { ($0["pane_id"] as? String).flatMap { $0.isEmpty ? nil : $0 } }
        }
        self.paneIDs = panes

        if let agentObj = json["agent"] as? [String: Any],
           let aid = (agentObj["id"] as? String).flatMap({ $0.isEmpty ? nil : $0 }) {
            self.agentID = aid
        } else {
            self.agentID = nonEmpty("agent")
        }

        self.tookOverAt = AgentActor.parseTime(json["took_over_at"] as? String)
        self.error = nonEmpty("error")
        self.errorCode = nonEmpty("error_code")
        self.rolledBack = json["rolled_back"] as? Bool ?? false
    }

    /// Merges an incoming update into `self`, preserving monotonic `seq` order
    /// and keeping known identifiers when a sparse event omits them.
    func merged(with incoming: LifecycleRecord) -> LifecycleRecord {
        guard incoming.seq >= seq else { return self }
        var next = incoming
        if next.owner.isEmpty { next.owner = owner }
        if next.projectID == nil { next.projectID = projectID }
        if next.tabID == nil { next.tabID = tabID }
        if next.paneIDs.isEmpty { next.paneIDs = paneIDs }
        if next.agentID == nil { next.agentID = agentID }
        if next.tookOverAt == nil { next.tookOverAt = tookOverAt }
        return next
    }
}

/// Request parameters for `gorex.lifecycle.spawn`
/// (docs/IOS-039-lifecycle-client.md).
nonisolated struct LifecycleSpawnSpec: Equatable, Sendable {
    static let defaultOwner = "ios"

    var id: String
    var owner: String
    var kind: String
    var dir: String?
    var name: String?
    var projectID: String?
    var space: String?
    var agent: String?
    var agentMode: String?
    var agentResume: String?
    var prompt: String?
    var keep: Bool
    var waitUntil: String?

    init(
        id: String = UUID().uuidString.lowercased(),
        owner: String = LifecycleSpawnSpec.defaultOwner,
        kind: String,
        dir: String? = nil,
        name: String? = nil,
        projectID: String? = nil,
        space: String? = nil,
        agent: String? = nil,
        agentMode: String? = nil,
        agentResume: String? = nil,
        prompt: String? = nil,
        keep: Bool = true,
        waitUntil: String? = nil
    ) {
        self.id = id
        self.owner = owner
        self.kind = kind
        self.dir = dir
        self.name = name
        self.projectID = projectID
        self.space = space
        self.agent = agent
        self.agentMode = agentMode
        self.agentResume = agentResume
        self.prompt = prompt
        self.keep = keep
        self.waitUntil = waitUntil
    }

    /// JSON request payload for `gorex.lifecycle.spawn`.
    var payload: [String: Any] {
        var p: [String: Any] = [
            "id": id,
            "owner": owner,
            "kind": kind,
            "keep": keep,
        ]
        if let dir, !dir.isEmpty { p["dir"] = dir }
        if let name, !name.isEmpty { p["name"] = name }
        if let projectID, !projectID.isEmpty { p["project_id"] = projectID }
        if let space, !space.isEmpty { p["space"] = space }
        if kind == "agent" {
            var agentSpec: [String: Any] = [:]
            if let agent, !agent.isEmpty { agentSpec["id"] = agent }
            if let agentMode, !agentMode.isEmpty { agentSpec["mode"] = agentMode }
            if let agentResume, !agentResume.isEmpty { agentSpec["resume"] = agentResume }
            if !agentSpec.isEmpty { p["agent"] = agentSpec }
        }
        let hasPrompt = (prompt?.isEmpty == false)
        if let prompt, hasPrompt { p["prompt"] = prompt }
        p["wait_until"] = waitUntil ?? (hasPrompt ? "ready" : "spawning")
        return p
    }
}
