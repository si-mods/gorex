import Observation
import XCTest

/// How the inbox picks a window's record, groups the windows, and drops
/// what the user saw, as the desktop does.
nonisolated final class InboxTests: XCTestCase {
    @MainActor private func record(_ id: String, _ state: String, at t: TimeInterval? = nil) -> Host.ProgramStatus {
        var j: [String: Any] = ["id": id, "state": state]
        if let t { j["updated_at"] = Date(timeIntervalSince1970: t).formatted(.iso8601) }
        return Host.ProgramStatus(json: j)!
    }

    /// updated_at reads as the server writes it; Go's zero time and none
    /// are nil.
    @MainActor func testUpdatedParses() {
        let r = Host.ProgramStatus(json: ["state": "done", "updated_at": "2026-11-07T10:20:30Z"])
        XCTAssertEqual(r?.updated, Date(timeIntervalSince1970: 1_794_046_830))
        XCTAssertNil(Host.ProgramStatus(json: ["state": "done", "updated_at": "0001-01-01T00:00:00Z"])?.updated)
        XCTAssertNil(Host.ProgramStatus(json: ["state": "done", "updated_at": ""])?.updated)
        XCTAssertNil(Host.ProgramStatus(json: ["state": "done"])?.updated)
    }

    /// The most urgent record wins, the latest of those alike; done and
    /// error records updated by the seen time don't count, others do, as
    /// the desktop's MostUrgent reads the server's seen time.
    @MainActor func testMostUrgent() {
        let rs = [record("a", "working", at: 10), record("b", "done", at: 20), record("c", "done", at: 30), record("d", "idle", at: 40)]
        func at(_ t: TimeInterval) -> Date { Date(timeIntervalSince1970: t) }
        XCTAssertEqual(Host.ProgramStatus.mostUrgent(rs, seen: nil)?.id, "c")
        XCTAssertEqual(Host.ProgramStatus.mostUrgent(rs, seen: at(29))?.id, "c")
        XCTAssertEqual(Host.ProgramStatus.mostUrgent(rs, seen: at(30))?.id, "a")
        XCTAssertEqual(Host.ProgramStatus.mostUrgent(rs, seen: at(100))?.id, "a")
        let blocked = record("e", "blocked", at: 1)
        XCTAssertEqual(Host.ProgramStatus.mostUrgent(rs + [blocked], seen: at(100))?.id, "e")
        XCTAssertNil(Host.ProgramStatus.mostUrgent([], seen: nil))
    }

    /// A done record with no time goes once anything was seen.
    @MainActor func testUntimedDoneGoesOnceSeen() {
        let done = record("x", "done")
        XCTAssertEqual(Host.ProgramStatus.mostUrgent([done], seen: nil)?.id, "x")
        XCTAssertNil(Host.ProgramStatus.mostUrgent([done], seen: .distantPast))
    }

    /// How long ago, in the locale's narrow units.
    @MainActor func testAgo() {
        let now = Date(timeIntervalSince1970: 1_000_000)
        func ago(_ s: TimeInterval, _ l: String) -> String { Inbox.ago(now - s, now: now, locale: Locale(identifier: l)) }
        XCTAssertEqual(ago(59, "en"), "now")
        XCTAssertEqual(ago(5 * 60 + 59, "en"), "5m")
        XCTAssertEqual(ago(3 * 3600 + 3599, "en"), "3h")
        XCTAssertEqual(ago(2 * 86400 + 5, "en"), "2d")
        print("ago zh-Hans:", ago(300, "zh-Hans"), ago(3 * 3600, "zh-Hans"), ago(2 * 86400, "zh-Hans"))
        XCTAssertNotEqual(ago(300, "zh-Hans"), "5m")
    }

    /// Groups go blocked, error, done, working, the newest first in each.
    @MainActor func testGroups() {
        func item(_ b: String, _ r: Host.ProgramStatus) -> InboxItem {
            InboxItem(host: UUID(), session: "s", block: b, window: .init(window_id: "w"), status: r)
        }
        let items = [item("w1", record("x", "working", at: 1)), item("d1", record("x", "done", at: 1)),
                     item("b1", record("x", "blocked", at: 1)), item("b2", record("x", "blocked", at: 2)),
                     item("e1", record("x", "error", at: 1))]
        let g = Inbox.groups(items)
        XCTAssertEqual(g.map(\.state), ["blocked", "error", "done", "working"])
        XCTAssertEqual(g[0].items.map(\.block), ["b2", "b1"])
    }

    /// Sections separate actionable states (blocked, error, done) from
    /// background working items, and summary counts only actionable ones.
    @MainActor func testSectionsAndSummary() {
        func item(_ b: String, _ r: Host.ProgramStatus) -> InboxItem {
            InboxItem(host: UUID(), session: "s", block: b, window: .init(window_id: "w"), status: r)
        }
        let w1 = item("w1", record("x", "working", at: 1))
        let w2 = item("w2", record("x", "working", at: 5))
        let d1 = item("d1", record("x", "done", at: 2))
        let b1 = item("b1", record("x", "blocked", at: 3))
        let e1 = item("e1", record("x", "error", at: 4))
        XCTAssertTrue(b1.needsAttention && e1.needsAttention && d1.needsAttention)
        XCTAssertFalse(w1.needsAttention)

        let sec = Inbox.sections([w1, d1, b1, w2, e1])
        XCTAssertEqual(sec.attention.map(\.state), ["blocked", "error", "done"])
        XCTAssertEqual(sec.working.map(\.block), ["w2", "w1"])

        XCTAssertEqual(Inbox.summary([w1, w2]), .init(attentionCount: 0, hasError: false, workingCount: 2))
        XCTAssertEqual(Inbox.summary([w1, b1, d1]), .init(attentionCount: 2, hasError: false, workingCount: 1))
        XCTAssertEqual(Inbox.summary([w1, b1, e1]), .init(attentionCount: 2, hasError: true, workingCount: 1))

        XCTAssertNil(Inbox.badgeText(-1))
        XCTAssertNil(Inbox.badgeText(0))
        XCTAssertEqual(Inbox.badgeText(1), "1")
        XCTAssertEqual(Inbox.badgeText(99), "99")
        XCTAssertEqual(Inbox.badgeText(100), "99+")
    }

    /// The lines and the search, as the desktop's palette tells a record.
    @MainActor func testItemText() {
        var r = record("x", "blocked")
        r.msg = "Allow?"
        let a = InboxItem(host: UUID(), session: "s", block: "b", window: .init(window_id: "w"), status: r)
        XCTAssertEqual(a.heading(title: "zsh"), "zsh")
        XCTAssertEqual(a.detail(title: "zsh"), "Allow?")
        r.msg = nil
        r.title = "Edit"
        let b = InboxItem(host: UUID(), session: "s", block: "b", window: .init(window_id: "w"), status: r)
        XCTAssertEqual(b.heading(title: "zsh"), "Edit")
        XCTAssertEqual(b.detail(title: "zsh"), "zsh")
        let c = InboxItem(host: UUID(), session: "s", block: "b", window: .init(window_id: "w"), status: r)
        XCTAssertEqual(c.detail(title: "Edit"), "")
        XCTAssertTrue(a.matches("allow", title: "zsh") && a.matches("ZSH", title: "zsh") && a.matches("", title: "zsh"))
        XCTAssertFalse(a.matches("edit", title: "zsh"))
        // A record done without a message shows the last one it carried.
        var d = record("x", "done")
        d.lastMsg = "Testing"
        let e = InboxItem(host: UUID(), session: "s", block: "b", window: .init(window_id: "w"), status: d)
        XCTAssertEqual(e.detail(title: "zsh"), "Testing")
        XCTAssertTrue(e.matches("test", title: "zsh"))
        d.msg = "Uploading"
        let f = InboxItem(host: UUID(), session: "s", block: "b", window: .init(window_id: "w"), status: d)
        XCTAssertEqual(f.detail(title: "zsh"), "Uploading")
        XCTAssertFalse(f.matches("test", title: "zsh"))
        // Working without a message: its last one is of an earlier step.
        var g = record("x", "working")
        g.lastMsg = "Testing"
        XCTAssertEqual(InboxItem(host: UUID(), session: "s", block: "b", window: .init(window_id: "w"), status: g).detail(title: "zsh"), "")
    }

    /// Sidebar Inbox row content separates heading, detail, host/project context,
    /// and relative age so none compete on a single truncated line, and avoids
    /// repeating the project label when it matches the heading or detail.
    @MainActor func testSidebarContent() {
        let now = Date(timeIntervalSince1970: 1_000_000)
        let en = Locale(identifier: "en")

        // Multi-host working item without a detail message shows host · project.
        let w = InboxItem(
            host: UUID(),
            session: "s",
            block: "b",
            window: .init(window_id: "w"),
            status: record("omp", "working", at: now.timeIntervalSince1970 - 120),
            project: "gorex"
        )
        XCTAssertEqual(
            w.sidebarContent(title: "Aqara Coordinator", hostName: "alice-mac", multiHost: true, now: now, locale: en),
            .init(heading: "Aqara Coordinator", detail: nil, context: "alice-mac · gorex", ago: "2m")
        )
        // Single-host omits the host name and keeps only the project label.
        XCTAssertEqual(
            w.sidebarContent(title: "Aqara Coordinator", hostName: "alice-mac", multiHost: false, now: now, locale: en),
            .init(heading: "Aqara Coordinator", detail: nil, context: "gorex", ago: "2m")
        )
        // Project matching the heading is not repeated in context.
        XCTAssertEqual(
            w.sidebarContent(title: "gorex", hostName: "alice-mac", multiHost: true, now: now, locale: en),
            .init(heading: "gorex", detail: nil, context: "alice-mac", ago: "2m")
        )
        XCTAssertEqual(
            w.sidebarContent(title: "gorex", hostName: "alice-mac", multiHost: false, now: now, locale: en),
            .init(heading: "gorex", detail: nil, context: nil, ago: "2m")
        )
        // Search also matches project name.
        XCTAssertTrue(w.matches("GOREX", title: "Aqara Coordinator"))

        // Actionable item with a detail message keeps detail separate from host · project.
        var blocked = record("claude", "blocked", at: now.timeIntervalSince1970 - 10)
        blocked.msg = "Approve bash command?"
        let b = InboxItem(
            host: UUID(),
            session: "s",
            block: "b",
            window: .init(window_id: "w"),
            status: blocked,
            project: "backend"
        )
        XCTAssertEqual(
            b.sidebarContent(title: "Fix auth", hostName: "dev-box", multiHost: true, now: now, locale: en),
            .init(heading: "Fix auth", detail: "Approve bash command?", context: "dev-box · backend", ago: "now")
        )
    }

    /// A host lists its windows by their tiled blocks' records, leaves out
    /// idle ones, opens the block whose record it shows, and drops a done
    /// one once the user saw that block.
    @MainActor func testHostInbox() async throws {
        let rex = try FakeRex()
        defer { rex.stop() }
        let view: [String: Any] = ["revision": 1, "session_id": "s", "label": "s", "windows": [
            ["window_id": "w1", "label": "One", "layers": [["blocks": [["block_id": "a"], ["block_id": "b"]]]]],
            ["window_id": "w2", "label": "Two", "layers": [["blocks": [["block_id": "c"]]]]],
        ]]
        let records: [String: [[String: Any]]] = [
            "a": [["id": "omp", "state": "working", "updated_at": "2026-11-07T10:00:00Z"]],
            "b": [["id": "claude", "state": "done", "msg": "Fixed", "updated_at": "2026-11-07T10:05:00Z"]],
            "c": [["id": "", "state": "idle", "updated_at": "2026-11-07T10:06:00Z"]],
        ]
        rex.respond = { m, p in
            switch m {
            case "session.bootstrap":
                ["attach_all": ["sessions": [["session_id": "s", "label": "s"]]], "selected_session": ["view": view]]
            case "com.superlogical.terminal.program_status":
                ["records": records[(p["block_id"] as? String) ?? ""] ?? []]
            default: [:]
            }
        }
        let h = Host(HostConfig(name: "test", url: try await rex.url()))
        h.connect()
        defer { h.stop() }
        await until("read") { h.status == .online && h.blocks.values.filter { $0.statuses != nil }.count == 3 }
        XCTAssertEqual(h.inbox.map { h.title($0.window) }, ["One"])
        XCTAssertEqual(h.inbox.first?.status.state, "done")
        XCTAssertEqual(h.inbox.first?.block, "b")
        h.see(session: "s", block: "a")
        XCTAssertEqual(h.inbox.first?.status.state, "done")
        h.see(session: "s", block: "b")
        XCTAssertEqual(h.inbox.first?.status.state, "working")
        XCTAssertEqual(h.inbox.first?.block, "a")
    }

    /// Without a search, the inbox reads no title, so a title that changes
    /// does not invalidate what read it; a search matches by title.
    @MainActor func testInboxReadsTitlesOnlyForASearch() async throws {
        let rex = try FakeRex()
        defer { rex.stop() }
        // No label, so the window is titled by its block's title.
        let view: [String: Any] = ["revision": 1, "session_id": "s", "label": "s", "windows": [
            ["window_id": "w", "layers": [["blocks": [["block_id": "b"]]]]],
        ]]
        rex.respond = { m, _ in
            switch m {
            case "session.bootstrap":
                ["attach_all": ["sessions": [["session_id": "s", "label": "s"]]], "selected_session": ["view": view]]
            case "com.superlogical.terminal.program_status":
                ["records": [["id": "x", "state": "blocked"]]]
            default: [:]
            }
        }
        let h = Host(HostConfig(name: "test", url: try await rex.url()))
        h.connect()
        defer { h.stop() }
        await until("read") { h.status == .online && h.blocks["b"]?.statuses != nil }
        let block = try XCTUnwrap(h.blocks["b"])
        block.title = "build"
        block.program = "make"

        let changed = Flag()
        let items = withObservationTracking({ h.inbox }, onChange: { changed.set = true })
        XCTAssertEqual(items.count, 1)
        block.title = "test"
        block.program = "go"
        XCTAssertFalse(changed.set, "the inbox without a search depends on a title or program")

        let searched = Flag()
        let found = withObservationTracking({ h.inbox(matching: "TEST") }, onChange: { searched.set = true })
        XCTAssertEqual(found.map(\.block), ["b"])
        XCTAssertTrue(h.inbox(matching: "build").isEmpty)
        block.title = "build"
        XCTAssertTrue(searched.set, "a search depends on the title")
    }

    /// A block on screen sees its records as they come.
    @MainActor func testShownBlockSeesNews() async throws {
        let rex = try FakeRex()
        defer { rex.stop() }
        let view: [String: Any] = ["revision": 1, "session_id": "s", "label": "s", "windows": [
            ["window_id": "w", "label": "W", "layers": [["blocks": [["block_id": "b"]]]]],
        ]]
        rex.respond = { m, _ in
            switch m {
            case "session.bootstrap":
                ["attach_all": ["sessions": [["session_id": "s", "label": "s"]]], "selected_session": ["view": view]]
            case "com.superlogical.terminal.program_status":
                ["records": [["id": "x", "state": "working"]]]
            default: [:]
            }
        }
        var shown = true
        Host.shown = { _, b in shown && b == "b" }
        defer { Host.shown = nil }
        let h = Host(HostConfig(name: "test", url: try await rex.url()))
        h.connect()
        defer { h.stop() }
        await until("read") { h.status == .online && h.blocks["b"]?.statuses != nil }
        func done(_ at: String) {
            rex.event(["type": "session_event", "payload": ["session_id": "s", "event": [
                "type": "block_event", "payload": ["block_id": "b", "name": "program_status_changed", "payload": [
                    "records": [["id": "x", "state": "done", "updated_at": at]]]],
            ]]])
        }
        done("2026-11-07T10:00:00Z")
        await until("done") { h.blocks["b"]?.statuses?.first?.state == "done" }
        XCTAssertTrue(h.inbox.isEmpty)
        shown = false
        done("2026-11-07T10:01:00Z")
        await until("done again") { h.blocks["b"]?.statuses?.first?.updated == Date(timeIntervalSince1970: 1_794_045_660) }
        XCTAssertEqual(h.inbox.first?.status.state, "done")
    }
    /// The server keeps what was seen: a done record its seen_at covers
    /// shows no dot, as after the app starts again; one it does not cover
    /// does, until the block shows, which tells the server with
    /// gorex.see_block; a seen_at an event brings clears it too.
    @MainActor func testServerSeen() async throws {
        let rex = try FakeRex()
        defer { rex.stop() }
        rex.features = [Host.seeFeature]
        let view: [String: Any] = ["revision": 1, "session_id": "s", "label": "s", "windows": [
            ["window_id": "w1", "label": "One", "layers": [["blocks": [["block_id": "a"]]]]],
            ["window_id": "w2", "label": "Two", "layers": [["blocks": [["block_id": "b"]]]]],
        ]]
        let status: [String: [String: Any]] = [
            "a": ["records": [["id": "x", "state": "done", "updated_at": "2026-11-07T10:00:00Z"]], "seen_at": "2026-11-07T10:00:00Z"],
            // A working record later than the error raises no seen.
            "b": ["records": [["id": "y", "state": "error", "updated_at": "2026-11-07T10:05:00Z"],
                              ["id": "z", "state": "working", "updated_at": "2026-11-07T10:06:00Z"]],
                  "seen_at": "2026-11-07T10:00:00Z"],
        ]
        var fail = true
        rex.respond = { m, p in
            switch m {
            case "session.bootstrap":
                ["attach_all": ["sessions": [["session_id": "s", "label": "s"]]], "selected_session": ["view": view]]
            case "com.superlogical.terminal.program_status":
                status[(p["block_id"] as? String) ?? ""] ?? ["records": []]
            case "gorex.see_block" where fail:
                ["error": ["code": "internal", "message": "no"]]
            default: [:]
            }
        }
        let h = Host(HostConfig(name: "test", url: try await rex.url()))
        h.connect()
        defer { h.stop() }
        await until("read") { h.status == .online && h.blocks.values.filter { $0.statuses != nil }.count == 2 }
        XCTAssertNil(h.status(["a"]), "a done record the server saw shows a dot")
        XCTAssertEqual(h.inbox.map(\.block), ["b"])
        XCTAssertEqual(rex.count("gorex.see_block"), 0)

        // A call that fails leaves the record unseen, and the next see
        // calls again.
        h.see(session: "s", block: "b")
        await until("told") { rex.count("gorex.see_block") == 1 }
        try await Task.sleep(for: .milliseconds(200))
        XCTAssertEqual(h.status(["b"])?.state, "error")
        fail = false
        h.see(session: "s", block: "b")
        await until("seen") { h.status(["b"])?.state == "working" }
        XCTAssertEqual(rex.count("gorex.see_block"), 2)
        let told = rex.payloads[rex.calls.lastIndex(of: "gorex.see_block")!]
        XCTAssertEqual(told["session_id"] as? String, "s")
        XCTAssertEqual(told["block_id"] as? String, "b")
        XCTAssertEqual(told["seen_at"] as? String, "2026-11-07T10:05:00Z")
        // Seen already: no call again.
        h.see(session: "s", block: "b")
        h.see(session: "s", block: "a")
        try await Task.sleep(for: .milliseconds(200))
        XCTAssertEqual(rex.count("gorex.see_block"), 2)

        // Another device saw a new record: the event's seen_at clears it.
        func changed(_ seen: String?) {
            var payload: [String: Any] = ["records": [["id": "x", "state": "done", "updated_at": "2026-11-07T10:10:00Z"]]]
            payload["seen_at"] = seen
            rex.event(["type": "session_event", "payload": ["session_id": "s", "event": [
                "type": "block_event", "payload": ["block_id": "a", "name": "program_status_changed", "payload": payload],
            ]]])
        }
        changed(nil)
        await until("done") { h.status(["a"])?.state == "done" }
        changed("2026-11-07T10:10:00Z")
        await until("seen elsewhere") { h.status(["a"]) == nil }
    }

    /// Against a server without gorex.see_block, the app sees for itself,
    /// and calls nothing.
    @MainActor func testSeenWithoutServer() async throws {
        let rex = try FakeRex()
        defer { rex.stop() }
        let view: [String: Any] = ["revision": 1, "session_id": "s", "label": "s", "windows": [
            ["window_id": "w", "label": "W", "layers": [["blocks": [["block_id": "b"]]]]],
        ]]
        rex.respond = { m, _ in
            switch m {
            case "session.bootstrap":
                ["attach_all": ["sessions": [["session_id": "s", "label": "s"]]], "selected_session": ["view": view]]
            case "com.superlogical.terminal.program_status":
                ["records": [["id": "x", "state": "done", "updated_at": "2026-11-07T10:00:00Z"]]]
            default: [:]
            }
        }
        let h = Host(HostConfig(name: "test", url: try await rex.url()))
        h.connect()
        defer { h.stop() }
        await until("read") { h.status == .online && h.blocks["b"]?.statuses != nil }
        XCTAssertEqual(h.status(["b"])?.state, "done")
        h.see(session: "s", block: "b")
        XCTAssertNil(h.status(["b"]))
        try await Task.sleep(for: .milliseconds(200))
        XCTAssertEqual(rex.count("gorex.see_block"), 0)
    }
}

/// Whether an observation fired, as it fires on the thread that changes
/// what it read.
nonisolated private final class Flag: @unchecked Sendable {
    var set = false
}
