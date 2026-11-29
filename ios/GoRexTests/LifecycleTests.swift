import XCTest

/// Tests for the iOS lifecycle protocol client (`gorex.lifecycle.spawn`,
/// `gorex.lifecycle.get`, `gorex.lifecycle_changed`, docs/IOS-039-lifecycle-client.md).
nonisolated final class LifecycleTests: XCTestCase {
    // MARK: - Payload shape

    func testSpawnPayloadShape() throws {
        let id = "11111111-2222-3333-4444-555555555555"
        let agentSpec = LifecycleSpawnSpec(
            id: id,
            kind: "agent",
            dir: "/home/alice/code/app",
            projectID: "session:proj-1",
            agent: "claude",
            agentMode: "full",
            prompt: "Run the unit tests"
        )
        let payload = agentSpec.payload
        XCTAssertEqual(payload["owner"] as? String, "ios")
        XCTAssertEqual(payload["id"] as? String, id)
        XCTAssertEqual(payload["kind"] as? String, "agent")
        XCTAssertEqual(payload["dir"] as? String, "/home/alice/code/app")
        XCTAssertEqual(payload["project_id"] as? String, "session:proj-1")
        XCTAssertEqual(payload["prompt"] as? String, "Run the unit tests")
        XCTAssertEqual(payload["keep"] as? Bool, true)
        XCTAssertEqual(payload["wait_until"] as? String, "ready")
        let agentObj = try XCTUnwrap(payload["agent"] as? [String: Any])
        XCTAssertEqual(agentObj["id"] as? String, "claude")
        XCTAssertEqual(agentObj["mode"] as? String, "full")

        let shellSpec = LifecycleSpawnSpec(
            id: id,
            kind: "shell",
            dir: "/home/alice/code/app",
            projectID: "session:proj-1"
        )
        let shellPayload = shellSpec.payload
        XCTAssertEqual(shellPayload["owner"] as? String, "ios")
        XCTAssertEqual(shellPayload["id"] as? String, id)
        XCTAssertEqual(shellPayload["kind"] as? String, "shell")
        XCTAssertEqual(shellPayload["dir"] as? String, "/home/alice/code/app")
        XCTAssertNil(shellPayload["agent"])
        XCTAssertNil(shellPayload["prompt"])
        XCTAssertEqual(shellPayload["wait_until"] as? String, "spawning")
    }

    @MainActor func testNewWindowSpawnsThroughLifecycleProtocol() async throws {
        let rex = try FakeRex()
        defer { rex.stop() }
        rex.features = [Host.lifecycleFeature]
        rex.featureVersions = [Host.lifecycleFeature: 1]
        let view: [String: Any] = ["revision": 1, "session_id": "session:p1", "label": "App", "windows": []]
        rex.respond = { method, payload in
            switch method {
            case "session.bootstrap":
                return ["attach_all": ["sessions": [["session_id": "session:p1", "label": "App"]]], "selected_session": ["view": view]]
            case "gorex.lifecycle.spawn":
                return [
                    "created": true,
                    "lifecycle": [
                        "id": payload["id"] ?? "",
                        "owner": payload["owner"] ?? "ios",
                        "kind": payload["kind"] ?? "agent",
                        "state": "busy",
                        "seq": 3,
                        "project_id": "session:p1",
                        "tab_id": "window:w1",
                        "pane_ids": ["block:b1"],
                        "agent": ["id": "claude"],
                    ],
                ]
            default:
                return [:]
            }
        }

        let h = Host(HostConfig(name: "alice-laptop", url: try await rex.url()))
        h.connect()
        defer { h.stop() }
        await until("online") { h.status == .online }
        XCTAssertTrue(h.hasLifecycle)

        let launchID = "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"
        let block = try await h.newWindow(
            in: "session:p1",
            cwd: "/home/alice/code/app",
            command: ["claude"],
            agent: "claude",
            prompt: "Fix failing tests",
            launchID: launchID
        )
        XCTAssertEqual(block, "block:b1")
        XCTAssertEqual(rex.count("gorex.lifecycle.spawn"), 1)
        XCTAssertEqual(rex.count("session.new_window"), 0)

        let sent = try XCTUnwrap(rex.payload("gorex.lifecycle.spawn"))
        XCTAssertEqual(sent["owner"] as? String, "ios")
        XCTAssertEqual(sent["id"] as? String, launchID)
        XCTAssertEqual(sent["kind"] as? String, "agent")
        XCTAssertEqual(sent["dir"] as? String, "/home/alice/code/app")
        XCTAssertEqual(sent["project_id"] as? String, "session:p1")
        XCTAssertEqual(sent["prompt"] as? String, "Fix failing tests")
        XCTAssertEqual((sent["agent"] as? [String: Any])?["id"] as? String, "claude")
        XCTAssertEqual(h.lifecycles[launchID]?.state, .busy)
        XCTAssertEqual(h.lifecycles[launchID]?.seq, 3)
    }

    // MARK: - UUID stability across retries

    @MainActor func testUUIDStabilityAcrossReconnectRetry() async throws {
        let rex = try FakeRex()
        defer { rex.stop() }
        rex.features = [Host.lifecycleFeature]
        let view: [String: Any] = ["revision": 1, "session_id": "session:p1", "label": "App", "windows": []]
        var spawnAttempts = 0
        rex.respond = { method, payload in
            switch method {
            case "session.bootstrap":
                return ["attach_all": ["sessions": [["session_id": "session:p1", "label": "App"]]], "selected_session": ["view": view]]
            case "gorex.lifecycle.spawn":
                spawnAttempts += 1
                if spawnAttempts == 1 {
                    // Simulate a mid-launch drop before the server answers.
                    FakeRex.close(rex.controls[0], .protocolCode(.goingAway))
                    return nil
                }
                return [
                    "created": false,
                    "lifecycle": [
                        "id": payload["id"] ?? "",
                        "owner": payload["owner"] ?? "ios",
                        "kind": "agent",
                        "state": "busy",
                        "seq": 4,
                        "project_id": "session:p1",
                        "tab_id": "window:w1",
                        "pane_ids": ["block:b1"],
                        "agent": ["id": "codex"],
                    ],
                ]
            default:
                return [:]
            }
        }

        let h = Host(HostConfig(name: "alice-laptop", url: try await rex.url()))
        h.connect()
        defer { h.stop() }
        await until("online") { h.status == .online }

        let task = Task {
            try await h.newWindow(in: "session:p1", cwd: "/home/alice/code/app", agent: "codex")
        }
        await until("first spawn dropped") { spawnAttempts == 1 && h.control == nil }
        h.reconnectIfNeeded()

        let block = try await task.value
        XCTAssertEqual(block, "block:b1")
        let calls = rex.payloads(of: "gorex.lifecycle.spawn")
        XCTAssertEqual(calls.count, 2)
        let firstID = try XCTUnwrap(calls[0]["id"] as? String)
        let secondID = try XCTUnwrap(calls[1]["id"] as? String)
        XCTAssertFalse(firstID.isEmpty)
        XCTAssertEqual(firstID, secondID, "retry after disconnect must reuse the exact same UUID")
        XCTAssertEqual(calls[0]["owner"] as? String, "ios")
        XCTAssertEqual(calls[1]["owner"] as? String, "ios")
    }

    // MARK: - Event parsing, monotonic seq, and row agent mark

    @MainActor func testLifecycleChangedEventParsingAndAgentMark() async throws {
        let rex = try FakeRex()
        defer { rex.stop() }
        rex.features = [Host.lifecycleFeature]
        let view: [String: Any] = [
            "revision": 1,
            "session_id": "session:p1",
            "label": "App",
            "windows": [[
                "window_id": "window:w1",
                "focused_block_id": "block:b1",
                "layers": [["blocks": [["block_id": "block:b1"]]]],
            ]],
        ]
        rex.respond = { method, _ in
            switch method {
            case "session.bootstrap":
                return ["attach_all": ["sessions": [["session_id": "session:p1", "label": "App"]]], "selected_session": ["view": view]]
            default:
                return [:]
            }
        }

        let h = Host(HostConfig(name: "alice-laptop", url: try await rex.url()))
        h.connect()
        defer { h.stop() }
        await until("online") { h.status == .online && h.sessions.first?.view != nil }
        let window = try XCTUnwrap(h.sessions.first?.view?.windows?.first)

        // No block-level agentActor and no lifecycle yet -> no mark.
        XCTAssertNil(h.windowAgentState(window))
        XCTAssertNil(h.agentState(for: "block:b1"))

        // Emit gorex.lifecycle_changed wrapped in session_event (seq 2, busy).
        rex.event([
            "type": "session_event",
            "payload": [
                "session_id": "session:p1",
                "event": [
                    "type": "gorex.lifecycle_changed",
                    "payload": [
                        "id": "lc-1",
                        "owner": "ios",
                        "kind": "agent",
                        "state": "busy",
                        "lifecycle_seq": 2,
                        "project_id": "session:p1",
                        "tab_id": "window:w1",
                        "pane_ids": ["block:b1"],
                        "agent": ["id": "claude"],
                    ],
                ],
            ],
        ])
        await until("busy applied") { h.lifecycles["lc-1"]?.state == .busy }
        XCTAssertEqual(h.lifecycles["lc-1"]?.seq, 2)
        // Row shows existing sparkles mark from lifecycle state when block-level agentActor is absent.
        let activeMark = try XCTUnwrap(h.windowAgentState(window))
        XCTAssertEqual(activeMark.symbolName, AgentHighlight.badgeSymbol)
        XCTAssertEqual(activeMark.agentName, "claude")

        // Stale lower-seq event must not overwrite newer state.
        rex.event([
            "type": "gorex.lifecycle_changed",
            "payload": [
                "id": "lc-1",
                "owner": "ios",
                "kind": "agent",
                "state": "spawning",
                "seq": 1,
            ],
        ])
        try await Task.sleep(for: .milliseconds(80))
        XCTAssertEqual(h.lifecycles["lc-1"]?.state, .busy)
        XCTAssertEqual(h.lifecycles["lc-1"]?.seq, 2)

        // Transition to failed clears the row's agent mark.
        rex.event([
            "type": "gorex.lifecycle_changed",
            "payload": [
                "id": "lc-1",
                "owner": "ios",
                "kind": "agent",
                "state": "failed",
                "seq": 3,
                "error": "prompt blocked",
                "rolled_back": true,
            ],
        ])
        await until("failed applied") { h.lifecycles["lc-1"]?.state == .failed }
        XCTAssertEqual(h.lifecycles["lc-1"]?.seq, 3)
        XCTAssertNil(h.agentState(for: "block:b1"))
        XCTAssertNil(h.windowAgentState(window))

        // Separate lifecycle transitioning to closed also clears its mark.
        rex.event([
            "type": "gorex.lifecycle_changed",
            "payload": [
                "id": "lc-2",
                "owner": "ios",
                "kind": "agent",
                "state": "idle",
                "seq": 1,
                "tab_id": "window:w1",
                "pane_ids": ["block:b1"],
                "agent": ["id": "codex"],
            ],
        ])
        await until("lc-2 idle") { h.windowAgentState(window)?.agentName == "codex" }

        rex.event([
            "type": "gorex.lifecycle_changed",
            "payload": [
                "id": "lc-2",
                "owner": "ios",
                "kind": "agent",
                "state": "closed",
                "seq": 2,
            ],
        ])
        await until("lc-2 closed") { h.lifecycles["lc-2"]?.state == .closed }
        XCTAssertNil(h.windowAgentState(window))
    }

    // MARK: - Fallback when feature is absent

    @MainActor func testFallbackToSessionNewWindowWhenFeatureAbsent() async throws {
        let rex = try FakeRex()
        defer { rex.stop() }
        // No "gorex.lifecycle" in rex.features.
        let view: [String: Any] = ["revision": 1, "session_id": "session:p1", "label": "App", "windows": []]
        rex.respond = { method, _ in
            switch method {
            case "session.bootstrap":
                return ["attach_all": ["sessions": [["session_id": "session:p1", "label": "App"]]], "selected_session": ["view": view]]
            case "session.new_window":
                return ["block_ids": ["block:legacy"]]
            default:
                return [:]
            }
        }

        let h = Host(HostConfig(name: "older-host", url: try await rex.url()))
        h.connect()
        defer { h.stop() }
        await until("online") { h.status == .online }
        XCTAssertFalse(h.hasLifecycle)

        let block = try await h.newWindow(in: "session:p1", cwd: "/home/alice/code/app", command: ["claude"], agent: "claude")
        XCTAssertEqual(block, "block:legacy")
        XCTAssertEqual(rex.count("session.new_window"), 1)
        XCTAssertEqual(rex.count("gorex.lifecycle.spawn"), 0)
    }

    // MARK: - No duplicate spawn on replay

    @MainActor func testNoDuplicateSpawnOnReplay() async throws {
        let rex = try FakeRex()
        defer { rex.stop() }
        rex.features = [Host.lifecycleFeature]
        let view: [String: Any] = ["revision": 1, "session_id": "session:p1", "label": "App", "windows": []]
        rex.respond = { method, payload in
            switch method {
            case "session.bootstrap":
                return ["attach_all": ["sessions": [["session_id": "session:p1", "label": "App"]]], "selected_session": ["view": view]]
            case "gorex.lifecycle.spawn":
                return [
                    "created": true,
                    "lifecycle": [
                        "id": payload["id"] ?? "",
                        "owner": "ios",
                        "kind": "agent",
                        "state": "busy",
                        "seq": 2,
                        "project_id": "session:p1",
                        "tab_id": "window:w1",
                        "pane_ids": ["block:b1"],
                        "agent": ["id": "claude"],
                    ],
                ]
            default:
                return [:]
            }
        }

        let h = Host(HostConfig(name: "alice-laptop", url: try await rex.url()))
        h.connect()
        defer { h.stop() }
        await until("online") { h.status == .online }

        let launchID = "22222222-3333-4444-5555-666666666666"
        let first = try await h.newWindow(in: "session:p1", cwd: "/home/alice/code/app", agent: "claude", launchID: launchID)
        XCTAssertEqual(first, "block:b1")
        XCTAssertEqual(rex.count("gorex.lifecycle.spawn"), 1)

        // Replaying the same launch ID returns the tracked block without another spawn RPC.
        let replay = try await h.newWindow(in: "session:p1", cwd: "/home/alice/code/app", agent: "claude", launchID: launchID)
        XCTAssertEqual(replay, "block:b1")
        XCTAssertEqual(rex.count("gorex.lifecycle.spawn"), 1)

        // If the lifecycle transitions to closed, replay does not resurrect it.
        rex.event([
            "type": "gorex.lifecycle_changed",
            "payload": ["id": launchID, "owner": "ios", "state": "closed", "seq": 3],
        ])
        await until("closed") { h.lifecycles[launchID]?.state == .closed }
        let afterClose = try await h.newWindow(in: "session:p1", cwd: "/home/alice/code/app", agent: "claude", launchID: launchID)
        XCTAssertNil(afterClose)
        XCTAssertEqual(rex.count("gorex.lifecycle.spawn"), 1)
    }

    // MARK: - Restore on connect

    @MainActor func testRestoreQueriesLifecycleGetWhenTabGoneOnConnect() async throws {
        let rex = try FakeRex()
        defer { rex.stop() }
        rex.features = [Host.lifecycleFeature]

        var hasWindow = true
        rex.respond = { method, payload in
            switch method {
            case "session.bootstrap":
                let windows: [[String: Any]] = hasWindow ? [[
                    "window_id": "window:gone",
                    "focused_block_id": "block:gone",
                    "layers": [["blocks": [["block_id": "block:gone"]]]],
                ]] : []
                let view: [String: Any] = ["revision": hasWindow ? 1 : 2, "session_id": "session:p1", "label": "App", "windows": windows]
                return ["attach_all": ["sessions": [["session_id": "session:p1", "label": "App"]]], "selected_session": ["view": view]]
            case "gorex.lifecycle.get":
                if payload["id"] as? String == "lc-gone" {
                    return [
                        "lifecycle": [
                            "id": "lc-gone",
                            "owner": "ios",
                            "kind": "agent",
                            "state": "failed",
                            "seq": 5,
                            "error": "exited with code 1",
                        ],
                    ]
                }
                return ["error": ["code": "not_found", "message": "no lifecycle"]]
            default:
                return [:]
            }
        }

        let h = Host(HostConfig(name: "alice-laptop", url: try await rex.url()))
        h.connect()
        defer { h.stop() }
        await until("online") { h.status == .online && h.sessions.first?.view != nil }

        // Observe two active lifecycles before disconnect.
        rex.event([
            "type": "gorex.lifecycle_changed",
            "payload": [
                "id": "lc-gone",
                "owner": "ios",
                "kind": "agent",
                "state": "busy",
                "seq": 2,
                "project_id": "session:p1",
                "tab_id": "window:gone",
                "pane_ids": ["block:gone"],
                "agent": ["id": "claude"],
            ],
        ])
        rex.event([
            "type": "gorex.lifecycle_changed",
            "payload": [
                "id": "lc-evicted",
                "owner": "ios",
                "kind": "agent",
                "state": "idle",
                "seq": 2,
                "project_id": "session:p1",
                "tab_id": "window:evicted",
                "pane_ids": ["block:evicted"],
                "agent": ["id": "codex"],
            ],
        ])
        await until("tracked") { h.lifecycles["lc-gone"]?.state == .busy && h.lifecycles["lc-evicted"]?.state == .idle }

        // Disconnect and reconnect with the tabs gone from the host's layout.
        hasWindow = false
        FakeRex.close(rex.controls[0], .protocolCode(.goingAway))
        await until("offline") { h.control == nil }
        h.reconnectIfNeeded()

        await until("reconciled") {
            h.lifecycles["lc-gone"]?.state == .failed && h.lifecycles["lc-evicted"]?.state == .closed
        }
        XCTAssertEqual(rex.count("gorex.lifecycle.get"), 2)
        XCTAssertEqual(rex.count("gorex.lifecycle.spawn"), 0)
        XCTAssertNil(h.agentState(for: "block:gone"))
        XCTAssertNil(h.agentState(for: "block:evicted"))
    }
}
