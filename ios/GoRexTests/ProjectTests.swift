import XCTest

/// Projects on each host, inside a space (docs/MOD-002-projects.md, Rex Go): what
/// the host's welcome and sessions say, the Rex API calls the list makes,
/// the spaces this device keeps, and the copy of a host's projects shown
/// while it is away.
nonisolated final class ProjectTests: XCTestCase {
    // MARK: Welcome

    /// A feature's version reads from each form a welcome may give it; a
    /// feature with none has no version.
    @MainActor func testFeatureVersions() {
        func version(_ welcome: [String: Any]) -> Int? {
            ControlConnection.features(of: welcome).1[Host.projectsFeature]
        }
        XCTAssertNil(version(["features": ["gorex.projects", "gorex.dir_list"]]))
        XCTAssertTrue(ControlConnection.features(of: ["features": ["gorex.projects"]]).0.contains(Host.projectsFeature))
        XCTAssertEqual(version(["features": ["gorex.projects"], "feature_versions": ["gorex.projects": 2]]), 2)
        XCTAssertEqual(version(["features": [["name": "gorex.projects", "version": 2], "gorex.dir_list"]]), 2)
        XCTAssertEqual(version(["features": ["gorex.projects.v2"]]), 2)
        let (names, _) = ControlConnection.features(of: ["features": [["name": "gorex.projects", "version": 2], "gorex.dir_list"]])
        XCTAssertEqual(names, [Host.projectsFeature, Host.dirListFeature])
    }

    /// Only a host whose welcome gives gorex.projects version 2 lists
    /// projects; one of before keeps its sessions as before.
    @MainActor func testOnlyVersionTwoHasProjects() async throws {
        let cases: [([String], [String: Int], Bool)] = [
            ([], [:], false), (["gorex.projects"], [:], false),
            (["gorex.projects"], ["gorex.projects": 1], false), (["gorex.projects"], ["gorex.projects": 2], true),
        ]
        for (features, versions, want) in cases {
            let (rex, h) = try await connect(features: features, versions: versions)
            XCTAssertEqual(h.hasProjects, want, "\(features) \(versions)")
            h.stop()
            rex.stop()
        }
    }

    // MARK: Sessions

    /// A session's project reads its folder, space, last use and color; a
    /// session of no project has none, and a malformed field reads empty.
    @MainActor func testSessionViewProject() throws {
        let good = #"{"payload":{"revision":1,"session_id":"s1","project":{"dir":"/srv/acme-api","space":"Work","used":"2026-11-18T09:30:00.123456789+08:00","color":"teal"}}}"#
        let p = try XCTUnwrap(try SessionView(response: Data(good.utf8)).project)
        XCTAssertEqual(p.dir, "/srv/acme-api")
        XCTAssertEqual(p.space, "Work")
        XCTAssertEqual(p.color, "teal")
        XCTAssertEqual(p.used, Date(timeIntervalSince1970: 1_794_965_400))
        let loose = #"{"payload":{"revision":1,"session_id":"s1","project":{}}}"#
        XCTAssertEqual(try SessionView(response: Data(loose.utf8)).project?.dir, "")
        let bad = #"{"payload":{"revision":1,"session_id":"s1","project":"nope"}}"#
        XCTAssertEqual(try SessionView(response: Data(bad.utf8)).project?.dir, "")
        XCTAssertNil(SessionView.Project.of([:]))
        XCTAssertNil(SessionView.Project.of(["dir": ""]))
        let listed = SessionView.Project.of(["dir": "/a", "space": "Life", "used": "2026-11-18T01:30:00Z"])
        XCTAssertEqual(listed, .init(dir: "/a", space: "Life", used: Date(timeIntervalSince1970: 1_794_965_400)))
        XCTAssertNil(SessionView.Project.time("0001-01-01T00:00:00Z"))
        XCTAssertNil(SessionView.Project.time("yesterday"))
    }

    /// A host with projects lists its sessions with a folder as projects,
    /// in their spaces, and the tabs of the others as tabs with no project.
    @MainActor func testHostListsProjectsAndLooseTabs() async throws {
        let (rex, h) = try await connect(features: [Host.projectsFeature], versions: [Host.projectsFeature: 2], sessions: [
            session("session:api", "acme-api", project: ["dir": "/tmp/demo/acme-api", "space": "Work", "used": "2026-11-18T01:00:00Z", "color": "teal"],
                    tabs: [("window:dev", "dev"), ("window:logs", "logs")]),
            session("session:site", "site", project: ["dir": "/tmp/demo/site", "space": ""], tabs: []),
            session("session:loose", "", project: [:], tabs: [("window:scratch", "scratch")]),
        ], spaceList: ["Work", "", "Old"])
        defer { h.stop(); rex.stop() }
        await until("the views") { h.sessions.allSatisfy { $0.view != nil } }
        // The old space no project carries is offered, for the picker.
        await until("the spaces offered") { h.offeredSpaces == ["Old"] }
        let l = ProjectListing(host: h)
        XCTAssertEqual(l.projects.map(\.name), ["acme-api", "site"])
        XCTAssertEqual(l.projects[0].space, "Work")
        XCTAssertEqual(l.projects[0].tabs.map(\.title), ["dev", "logs"])
        XCTAssertEqual(l.projects[0].color, "teal")
        XCTAssertNil(l.projects[1].color)
        XCTAssertEqual(l.projects[1].space, "")
        XCTAssertEqual(l.loose.map(\.title), ["scratch"])
        XCTAssertEqual(l.spaces, ["Work", ""])
        XCTAssertEqual(l.pickerSpaces, ["Work", "", "Old"])
    }

    /// The copy kept for a host away holds each tab's pane programs, the
    /// front one first, for its tiles; a pane whose program was never
    /// read lists none. A copy a build before tiles wrote has no programs,
    /// and decodes as none.
    @MainActor func testListingKeepsPrograms() async throws {
        let rex = try FakeRex()
        defer { rex.stop() }
        rex.features = [Host.projectsFeature]
        rex.featureVersions = [Host.projectsFeature: 2]
        let project: [String: Any] = ["dir": "/tmp/demo/acme-api", "space": "", "home_machine": "m-office"]
        let view: [String: Any] = ["revision": 1, "session_id": "s", "label": "acme-api", "project": project, "windows": [
            ["window_id": "w1", "focused_block_id": "b1", "layers": [["blocks": [["block_id": "b1"], ["block_id": "b2"]]]]],
            ["window_id": "w2", "focused_block_id": "b3", "layers": [["blocks": [["block_id": "b3"]]]]],
        ]]
        let names = ["b1": "nvim", "b2": "top"]
        rex.respond = { m, p in
            switch m {
            case "session.bootstrap":
                ["attach_all": ["sessions": [["session_id": "s", "label": "acme-api", "project": project]]], "selected_session": ["view": view]]
            case "com.superlogical.terminal.process":
                names[p["block_id"] as? String ?? ""].map { ["foreground": ["name": $0]] } ?? [:]
            default: [:]
            }
        }
        let h = Host(HostConfig(name: "office", url: try await rex.url()))
        h.connect()
        defer { h.stop() }
        await until("the programs") { h.blocks["b1"]?.program == "nvim" && h.blocks["b2"]?.program == "top" }
        let l = ProjectListing(host: h)
        XCTAssertEqual(l.projects[0].tabs.map(\.id), ["w1", "w2"])
        XCTAssertEqual(l.projects[0].tabs[0].programs, ["nvim", "top"] as [String?])
        let t2 = try XCTUnwrap(l.projects[0].tabs[1].programs)
        XCTAssertEqual(t2, [nil])
        // A copy written before tiles has no programs, and decodes as none.
        let old = #"{"x":{"projects":[],"loose":[{"id":"w","title":"t"}]}}"#
        let decoded = try JSONDecoder().decode([String: ProjectListing].self, from: Data(old.utf8))
        XCTAssertNil(decoded["x"]?.loose[0].programs)
    }

    // MARK: Rex API calls

    /// gorex.project.create sends the name, folder and space, and gives the
    /// project and its first tab; the tab's block reads from its view.
    @MainActor func testCreateProject() async throws {
        let (rex, h) = try await connect(features: [Host.projectsFeature], versions: [Host.projectsFeature: 2])
        defer { h.stop(); rex.stop() }
        rex.respond = { method, _ in
            switch method {
            case "gorex.project.create": ["project_id": "session:api", "tab_id": "window:dev"]
            case "session.view": ["revision": 1, "session_id": "session:api", "label": "acme-api",
                                  "windows": [["window_id": "window:dev", "focused_block_id": "block:dev"]]]
            default: [:]
            }
        }
        let made = try await h.createProject(name: "acme-api", dir: "/tmp/demo/acme-api", space: "Work")
        XCTAssertEqual(made, .made(project: "session:api", tab: "window:dev"))
        let p = try XCTUnwrap(rex.payload("gorex.project.create"))
        XCTAssertEqual(p["name"] as? String, "acme-api")
        XCTAssertEqual(p["dir"] as? String, "/tmp/demo/acme-api")
        XCTAssertEqual(p["space"] as? String, "Work")
        let block = try await h.block(ofTab: "window:dev", in: "session:api")
        XCTAssertEqual(block, "block:dev")
    }

    /// A folder that is a project already gives that project, told in the
    /// answer or as an error.
    @MainActor func testCreateProjectThatExists() async throws {
        let (rex, h) = try await connect(features: [Host.projectsFeature], versions: [Host.projectsFeature: 2], sessions: [
            session("session:api", "acme-api", project: ["dir": "/tmp/demo/acme-api", "space": "Life"], tabs: []),
        ])
        defer { h.stop(); rex.stop() }
        rex.respond = { method, _ in method == "gorex.project.create" ? ["code": "exists", "project_id": "session:api"] : [:] }
        let told = try await h.createProject(name: "api", dir: "/tmp/demo/acme-api", space: "Work")
        XCTAssertEqual(told, .exists(project: "session:api"))
        rex.respond = { method, _ in
            method == "gorex.project.create" ? ["error": ["code": "exists", "message": "a project of this folder exists"]] : [:]
        }
        let failed = try await h.createProject(name: "api", dir: "/tmp/demo/acme-api", space: "Work")
        XCTAssertEqual(failed, .exists(project: "session:api"))
        rex.respond = { method, _ in
            method == "gorex.project.create" ? ["error": ["code": "exists", "message": "exists", "project_id": "session:other"]] : [:]
        }
        let named = try await h.createProject(name: "api", dir: "/tmp/demo/acme-api/", space: "Work")
        XCTAssertEqual(named, .exists(project: "session:other"))
        rex.respond = { method, _ in
            method == "gorex.project.create" ? ["error": ["code": "exists", "message": "a project of this folder exists"]] : [:]
        }
        do {
            _ = try await h.createProject(name: "x", dir: "/tmp/demo/other", space: "")
            XCTFail("an exists of an unknown folder gave a project")
        } catch {
            XCTAssertEqual((error as? RexError)?.code, "exists")
        }
    }

    /// Move to Project, a project's update and a space's rename send what
    /// the doc names, and leave out what does not change.
    @MainActor func testMoveUpdateAndRenameSpace() async throws {
        let (rex, h) = try await connect(features: [Host.projectsFeature], versions: [Host.projectsFeature: 2])
        defer { h.stop(); rex.stop() }
        try await h.moveTab("window:dev", to: "session:site")
        try await h.moveTab("window:dev", to: "")
        try await h.updateProject("session:api", space: "Life")
        try await h.updateProject("session:api", name: "API", color: "teal")
        try await h.updateProject("session:api", color: "default")
        try await h.renameSpace(from: "Work", to: "Office")
        let moves = rex.payloads(of: "gorex.project.move")
        XCTAssertEqual(moves.map { $0["tab_id"] as? String }, ["window:dev", "window:dev"])
        XCTAssertEqual(moves.map { $0["project_id"] as? String }, ["session:site", ""])
        let updates = rex.payloads(of: "gorex.project.update")
        XCTAssertEqual(Set(updates[0].keys), ["project_id", "space"])
        XCTAssertEqual(updates[0]["space"] as? String, "Life")
        XCTAssertEqual(Set(updates[1].keys), ["project_id", "name", "color"])
        // No Color sends the default color: the server keeps a color of "".
        XCTAssertEqual(updates[2]["color"] as? String, "default")
        let rename = try XCTUnwrap(rex.payload("gorex.space.rename"))
        XCTAssertEqual(rename["from"] as? String, "Work")
        XCTAssertEqual(rename["to"] as? String, "Office")
    }

    /// New Tab with No Project on a host that has no such workspace yet, as
    /// a fresh one, makes it once with session.create, its tab in it; with
    /// one, the tab opens in it.
    @MainActor func testNewLooseTab() async throws {
        let (rex, h) = try await connect(features: [Host.projectsFeature], versions: [Host.projectsFeature: 2])
        defer { h.stop(); rex.stop() }
        rex.respond = { method, _ in
            switch method {
            case "session.create": ["session_id": "session:np", "initial_windows": [["window_id": "window:1", "block_ids": ["block:1"]]]]
            case "session.new_window": ["block_ids": ["block:2"]]
            default: [:]
            }
        }
        let first = try await h.newLooseTab()
        XCTAssertEqual(first?.0, "session:np")
        XCTAssertEqual(rex.count("session.create"), 1)
        rex.event(["type": "session_created", "payload": ["session": ["session_id": "session:np", "label": "", "project": [String: Any]()]]])
        await until("the tabs with no project") { h.sessions.contains { $0.id == "session:np" } }
        let second = try await h.newLooseTab()
        XCTAssertEqual(second?.1, "block:2")
        XCTAssertEqual(rex.count("session.create"), 1)
        XCTAssertEqual(rex.payload("session.new_window")?["session_id"] as? String, "session:np")
    }

    /// A new tab of a project opens with its folder as cwd.
    @MainActor func testNewTabInFolder() async throws {
        let (rex, h) = try await connect(features: [Host.projectsFeature], versions: [Host.projectsFeature: 2])
        defer { h.stop(); rex.stop() }
        rex.respond = { method, _ in method == "session.new_window" ? ["block_ids": ["block:new"]] : [:] }
        let b = try await h.newWindow(in: "session:api", cwd: "/tmp/demo/acme-api")
        XCTAssertEqual(b, "block:new")
        let layout = try XCTUnwrap(rex.payload("session.new_window")?["layout"] as? [String: Any])
        let options = (layout["block"] as? [String: Any])?["options"] as? [String: Any]
        XCTAssertEqual(options?["cwd"] as? String, "/tmp/demo/acme-api")
    }

    // MARK: Demo Mode

    /// Demo Mode's projects change on the phone as the server's would.
    @MainActor func testDemoProjects() async throws {
        let h = Host(Demo.config())
        h.connect()
        defer { h.stop() }
        XCTAssertTrue(h.hasProjects)
        let made = try await h.createProject(name: "windflow", dir: Demo.home + "/code/windflow", space: "Work")
        guard case .made(let project, let tab) = made else { return XCTFail("\(made)") }
        let block = try await h.block(ofTab: tab, in: project)
        XCTAssertNotNil(block)
        let again = try await h.createProject(name: "wf", dir: Demo.home + "/code/windflow", space: "")
        XCTAssertEqual(again, .exists(project: project))
        try await h.moveTab("w-shell", to: project)
        XCTAssertEqual(h.sessions.first { $0.id == project }?.view?.windows?.map(\.window_id), [tab, "w-shell"])
        try await h.moveTab("w-shell", to: "")
        XCTAssertEqual(h.sessions.first { $0.id == Demo.loose }?.view?.windows?.map(\.window_id), ["w-shell"])
        try await h.updateProject(project, name: "Windflow", color: "teal", space: "Life")
        let p = try XCTUnwrap(h.sessions.first { $0.id == project })
        XCTAssertEqual(p.label, "Windflow")
        XCTAssertEqual(p.project?.color, "teal")
        XCTAssertEqual(p.project?.space, "Life")
        try await h.updateProject(project, color: "default")
        XCTAssertNil(h.sessions.first { $0.id == project }?.project?.color)
        try await h.renameSpace(from: "Life", to: "Home")
        XCTAssertEqual(Set(h.sessions.compactMap(\.project?.space)), ["", "Home"])
    }

    // MARK: Order

    /// Projects go latest used first; those not used for 30 days go to
    /// Older; one never used counts as recent, after those used.
    @MainActor func testOrderByLastUse() {
        let now = Date(timeIntervalSince1970: 100 * 86400)
        let items: [(String, Date?)] = [
            ("old", now.addingTimeInterval(-40 * 86400)), ("new", now.addingTimeInterval(-60)),
            ("never", nil), ("week", now.addingTimeInterval(-7 * 86400)), ("older", now.addingTimeInterval(-90 * 86400)),
        ]
        let (recent, older) = ProjectOrder.split(items, used: \.1, name: \.0, now: now)
        XCTAssertEqual(recent.map(\.0), ["new", "week", "never"])
        XCTAssertEqual(older.map(\.0), ["old", "older"])
    }

    // MARK: Spaces

    @MainActor private func book() -> (SpaceBook, UserDefaults, URL) {
        let suite = "projects-\(UUID().uuidString)"
        let d = UserDefaults(suiteName: suite)!
        let url = FileManager.default.temporaryDirectory.appendingPathComponent("\(suite).json")
        addTeardownBlock {
            UserDefaults().removePersistentDomain(forName: suite)
            try? FileManager.default.removeItem(at: url)
        }
        return (SpaceBook(defaults: d, listingsURL: url), d, url)
    }

    /// The picker lists Default, the spaces carried and those made here, in
    /// the user's order, then new ones by name; a made space drops once a
    /// project carried it and none does any more.
    @MainActor func testPickerSpaces() {
        let (b, _, _) = book()
        XCTAssertEqual(b.spaces(carried: []), [""])
        XCTAssertEqual(b.spaces(carried: ["Work", "Life"]), ["", "Life", "Work"])
        b.reorder(["Work", "", "Life"])
        XCTAssertEqual(b.spaces(carried: ["Work", "Life", "Lab"]), ["Work", "", "Life", "Lab"])
        XCTAssertEqual(b.add("  Side  ", carried: ["Work"]), "Side")
        XCTAssertEqual(b.chosen, "Side")
        XCTAssertNil(b.add("   ", carried: []))
        XCTAssertEqual(b.spaces(carried: ["Work"]), ["Work", "", "Side"])
        b.settle(carried: ["Work", "Side"])
        XCTAssertEqual(b.made, [])
        XCTAssertEqual(b.spaces(carried: ["Work"]), ["Work", ""])
        // A made space no project carries can go.
        b.add("Empty", carried: [])
        b.delete("Empty", on: [])
        XCTAssertEqual(b.spaces(carried: []), [""])
        XCTAssertEqual(b.chosen, "")
    }

    /// A rename moves the space's place, color and choice at once, and
    /// waits for each host until it is sent; a host away shows its last
    /// projects under the new name meanwhile.
    @MainActor func testRenameQueuesForEachHost() {
        let (b, _, _) = book()
        b.reorder(["Work", ""])
        b.setColor("teal", for: "Work")
        b.chosen = "Work"
        b.remember(ProjectListing(projects: [.init(id: "p", name: "acme-api", dir: "/tmp/demo/acme-api", space: "Work", tabs: [])]), for: "away")
        b.rename("Work", to: "Office", on: ["away", "here"])
        XCTAssertEqual(b.order, ["Office", ""])
        XCTAssertEqual(b.colors, ["Office": "teal"])
        XCTAssertEqual(b.chosen, "Office")
        XCTAssertEqual(b.renames["away"], [.init(from: "Work", to: "Office")])
        XCTAssertEqual(b.listing(for: "away")?.spaces, ["Office"])
        XCTAssertEqual(b.space("Work", on: "here"), "Office")
        b.rename("Office", to: "Lab", on: ["away"])
        XCTAssertEqual(b.space("Work", on: "away"), "Lab")
        b.sent(.init(from: "Work", to: "Office"), to: "here")
        XCTAssertNil(b.renames["here"])
        XCTAssertEqual(b.renames["away"]?.count, 2)
        // Default keeps its name.
        b.rename("", to: "Home", on: ["here"])
        XCTAssertNil(b.renames["here"])
        b.forget(host: "away")
        XCTAssertNil(b.renames["away"])
        XCTAssertNil(b.listing(for: "away"))
    }

    /// A deletion drops the space's place, color and choice at once, and
    /// waits for each host until it is sent; a host away shows its last
    /// projects of the space in Default meanwhile. Default stays.
    @MainActor func testDeleteQueuesForEachHost() {
        let (b, _, _) = book()
        b.reorder(["Work", "", "Life"])
        b.setColor("teal", for: "Work")
        b.chosen = "Work"
        b.remember(ProjectListing(projects: [.init(id: "p", name: "acme-api", dir: "/tmp/demo/acme-api", space: "Work", tabs: [])]), for: "away")
        b.delete("Work", on: ["away", "here"])
        XCTAssertEqual(b.order, ["", "Life"])
        XCTAssertEqual(b.colors, [:])
        XCTAssertEqual(b.chosen, "")
        XCTAssertEqual(b.renames["away"], [.init(from: "Work", to: "")])
        XCTAssertEqual(b.listing(for: "away")?.spaces, [""])
        XCTAssertEqual(b.space("Work", on: "here"), "")
        XCTAssertEqual(b.spaces(carried: []), [""])
        b.delete("", on: ["here"])
        XCTAssertEqual(b.renames["here"]?.count, 1)
    }

    /// gorex.space.delete sends the name and gives the projects moved; no
    /// rename goes with it.
    @MainActor func testDeleteSpace() async throws {
        let (rex, h) = try await connect(features: [Host.projectsFeature], versions: [Host.projectsFeature: 2])
        defer { h.stop(); rex.stop() }
        let base = rex.respond
        rex.respond = { m, p in m == "gorex.space.delete" ? ["projects": 3] : base(m, p) }
        let moved = try await h.deleteSpace("Work")
        XCTAssertEqual(moved, 3)
        XCTAssertEqual(rex.payload("gorex.space.delete")?["name"] as? String, "Work")
        XCTAssertEqual(rex.count("gorex.space.rename"), 0)
    }

    /// A server of v0.41.0 does not know gorex.space.delete: the space is
    /// renamed to Default there instead. Another error is not retried.
    @MainActor func testDeleteSpaceFallsBackToRename() async throws {
        let (rex, h) = try await connect(features: [Host.projectsFeature], versions: [Host.projectsFeature: 2])
        defer { h.stop(); rex.stop() }
        let base = rex.respond
        rex.respond = { m, p in
            switch m {
            case "gorex.space.delete":
                ["error": ["code": "method_not_found", "message": "gorex.space.delete is not a method this server has"]]
            case "gorex.space.rename":
                ["projects": 2]
            default: base(m, p)
            }
        }
        let moved = try await h.deleteSpace("Work")
        XCTAssertEqual(moved, 2)
        let rename = try XCTUnwrap(rex.payload("gorex.space.rename"))
        XCTAssertEqual(rename["from"] as? String, "Work")
        XCTAssertEqual(rename["to"] as? String, "")

        rex.respond = { m, p in m == "gorex.space.delete" ? ["error": ["code": "internal", "message": "failed"]] : base(m, p) }
        do {
            try await h.deleteSpace("Life")
            XCTFail("an internal error should fail")
        } catch {
            XCTAssertEqual((error as? RexError)?.code, "internal")
        }
        XCTAssertEqual(rex.count("gorex.space.rename"), 1)
    }

    /// A deletion for a host that is away waits in the book, and goes, in
    /// order after the renames before it, once the host connects.
    @MainActor func testDeleteWaitsForOfflineHost() async throws {
        let (b, _, _) = book()
        let rex = try FakeRex()
        rex.features = [Host.projectsFeature]
        rex.featureVersions = [Host.projectsFeature: 2]
        rex.respond = { m, _ in
            switch m {
            case "session.bootstrap": ["attach_all": ["sessions": []]]
            case "gorex.space.list": ["spaces": []]
            case "gorex.space.delete": ["projects": 1]
            default: [:]
            }
        }
        let h = Host(HostConfig(name: "office", url: try await rex.url()))
        defer { h.stop(); rex.stop() }
        let key = h.id.uuidString
        b.rename("Life", to: "Home", on: [key])
        b.delete("Work", on: [key])
        // Away: nothing goes, and both wait.
        let early = await b.send(to: h)
        XCTAssertFalse(early)
        XCTAssertEqual(b.renames[key], [.init(from: "Life", to: "Home"), .init(from: "Work", to: "")])
        XCTAssertEqual(rex.count("gorex.space.delete"), 0)

        h.connect()
        await until("online") { h.status == .online }
        let sent = await b.send(to: h)
        XCTAssertTrue(sent)
        XCTAssertNil(b.renames[key])
        XCTAssertEqual(rex.payload("gorex.space.rename")?["to"] as? String, "Home")
        XCTAssertEqual(rex.payload("gorex.space.delete")?["name"] as? String, "Work")
        let order = rex.calls.filter { $0.hasPrefix("gorex.space.") && $0 != "gorex.space.list" }
        XCTAssertEqual(order, ["gorex.space.rename", "gorex.space.delete"])
    }

    /// A card's rows group by session as the filter of each row did.
    @MainActor func testShownGroupsRowsBySession() {
        let rows = [("a", "1"), ("b", "2"), ("a", "3"), ("c", "4"), ("b", "5"), ("a", "6")].map { (session: $0.0, window: $0.1) }
        let grouped = RowGroups.shown(rows)
        XCTAssertEqual(Set(grouped.keys), ["a", "b", "c"])
        for r in rows {
            XCTAssertEqual(grouped[r.session], rows.filter { $0.session == r.session }.map(\.window))
        }
        XCTAssertTrue(RowGroups.shown([]).isEmpty)
    }

    /// What the book keeps is there at the next launch.
    @MainActor func testBookPersists() {
        let (b, d, url) = book()
        b.reorder(["Life", ""])
        b.setColor("rose", for: "Life")
        b.add("Lab", carried: [])
        b.rename("Life", to: "Home", on: ["h"])
        b.remember(ProjectListing(projects: [.init(id: "p", name: "site", dir: "/tmp/demo/site", space: "",
                                                   used: Date(timeIntervalSince1970: 1000), tabs: [.init(id: "w", title: "dev")])],
                                  loose: [.init(id: "x", title: "scratch")]), for: "h")
        b.flush()
        let again = SpaceBook(defaults: d, listingsURL: url)
        XCTAssertEqual(again.order, ["Home", ""])
        XCTAssertEqual(again.colors, ["Home": "rose"])
        XCTAssertEqual(again.made, ["Lab"])
        XCTAssertEqual(again.chosen, "Lab")
        XCTAssertEqual(again.renames["h"], [.init(from: "Life", to: "Home")])
        XCTAssertEqual(again.listings, b.listings)
    }

    /// The manifest of before, its reports, its settings and each host's
    /// last machine are dropped, not carried over.
    @MainActor func testOldDataDropped() throws {
        let suite = "old-\(UUID().uuidString)"
        let d = try XCTUnwrap(UserDefaults(suiteName: suite))
        defer { UserDefaults().removePersistentDomain(forName: suite) }
        let dir = FileManager.default.temporaryDirectory.appendingPathComponent(suite)
        try FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
        defer { try? FileManager.default.removeItem(at: dir) }
        for name in ["spaces-manifest.json", "spaces-manifest.reported.json", "projects-cache.json"] {
            try Data("{}".utf8).write(to: dir.appendingPathComponent(name))
        }
        for key in ["spaceSync.icloud", "spaceSync.desktop", "spaceSync.primaryHost", "hostMachines", "grouping", "space", "hosts"] {
            d.set("x", forKey: key)
        }
        SpaceBook.dropOldData(defaults: d, directory: dir)
        XCTAssertEqual(try FileManager.default.contentsOfDirectory(atPath: dir.path), ["projects-cache.json"])
        XCTAssertEqual(d.string(forKey: "hosts"), "x")
        for key in ["spaceSync.icloud", "spaceSync.desktop", "spaceSync.primaryHost", "hostMachines", "grouping", "space"] {
            XCTAssertNil(d.object(forKey: key), key)
        }
    }

    // MARK: Folders

    /// A cwd the server would leave for home when it is gone is checked
    /// first: a folder not there, or not readable, fails as folder_missing.
    @MainActor func testEnsureFolder() async throws {
        try await ProjectFolder.ensure("/srv/w") { Host.Folders(path: $0, parent: "/srv", home: "/home/demo", dirs: []) }
        for code in ["not_found", "denied"] {
            do {
                try await ProjectFolder.ensure("/srv/gone") {
                    Host.Folders(path: $0, parent: "/srv", home: "/home/demo", dirs: [], code: code)
                }
                XCTFail("a \(code) folder passed")
            } catch {
                XCTAssertTrue(ProjectFolder.missing(error), "\(error)")
            }
        }
        // Demo Mode's tree: a folder gone fails, one there passes.
        try await ProjectFolder.ensure("~/code/windflow") { Demo.folders($0) }
        do {
            try await ProjectFolder.ensure("~/code/gone") { Demo.folders($0) }
            XCTFail("a gone demo folder passed")
        } catch {
            XCTAssertTrue(ProjectFolder.missing(error))
        }
    }

    @MainActor func testFolderMissing() {
        XCTAssertTrue(ProjectFolder.missing(RexError(code: "conflict", message: "folder_missing: /srv/windflow is not a folder")))
        XCTAssertFalse(ProjectFolder.missing(RexError(code: "conflict", message: "Open the GoRex window on office")))
        XCTAssertFalse(ProjectFolder.missing(RexError(code: "not_found", message: "folder_missing")))
    }

    @MainActor func testShortAndName() {
        XCTAssertEqual(ProjectFolder.short("/Users/demo/code/gorex"), "~/code/gorex")
        XCTAssertEqual(ProjectFolder.short("/home/demo"), "~")
        XCTAssertEqual(ProjectFolder.short("/srv/windflow"), "/srv/windflow")
        XCTAssertEqual(ProjectFolder.name(of: "/Users/demo/code/gorex/"), "gorex")
        XCTAssertEqual(ProjectFolder.name(of: #"C:\src\windflow"#), "windflow")
    }

    @MainActor func testProjectColors() {
        XCTAssertEqual(ProjectColor.hex("teal"), 0x12A594)
        XCTAssertEqual(ProjectColor.hex("#0090ff"), 0x0090FF)
        XCTAssertNil(ProjectColor.hex(""))
        XCTAssertNil(ProjectColor.hex("plaid"))
    }

    /// gorex.dir.list's answer, and a child's path.
    @MainActor func testFolders() {
        let f = Host.Folders(["path": "/home/demo", "parent": "/home", "home": "/home/demo", "dirs": ["code"], "more": true])
        XCTAssertEqual(f.child("code"), "/home/demo/code")
        XCTAssertTrue(f.more)
        XCTAssertNil(f.code)
        XCTAssertEqual(Host.Folders(path: "/", parent: "", home: "/", dirs: []).child("Users"), "/Users")
        XCTAssertEqual(Host.Folders(path: "", parent: "", home: "", dirs: []).child(#"C:\"#), #"C:\"#)
        XCTAssertEqual(Host.Folders(["path": "/x", "code": "denied"]).code, "denied")
    }

    /// Demo Mode's folders browse as a host's do.
    @MainActor func testDemoFolders() {
        XCTAssertEqual(Demo.folders("").path, Demo.home)
        XCTAssertTrue(Demo.folders("~/code").dirs.contains("gorex"))
        XCTAssertEqual(Demo.folders("~/code/..").path, Demo.home)
        XCTAssertNil(Demo.folders("~/code/gorex/cmd").code)
        XCTAssertEqual(Demo.folders("~/nowhere").code, "not_found")
        XCTAssertEqual(Demo.folders("/").parent, "")
    }

    /// gorex.agents.list's answer parses valid agent records and skips invalid ones.
    @MainActor func testAgentParsing() {
        let parsed = Host.Agent.parse(["agents": [
            ["id": "claude", "name": "Claude Code", "command": ["/bin/zsh", "-lic", "exec claude"]],
            ["id": "codex", "command": ["codex"]],
            ["id": "", "command": ["bad"]],
            ["id": "agy", "command": []],
        ]])
        XCTAssertEqual(parsed, [
            Host.Agent(id: "claude", name: "Claude Code", command: ["/bin/zsh", "-lic", "exec claude"]),
            Host.Agent(id: "codex", name: "Codex", command: ["codex"]),
        ])
        XCTAssertFalse(Demo.agents.isEmpty)

        let pDefault = SessionView.Project.of(["dir": "/code/demo"])
        XCTAssertNil(pDefault?.launchers)
        let pPinned = SessionView.Project.of(["dir": "/code/demo", "launchers": ["claude"]])
        XCTAssertEqual(pPinned?.launchers, ["claude"])
        let pNone = SessionView.Project.of(["dir": "/code/demo", "launchers": [String]()])
        XCTAssertEqual(pNone?.launchers, [])
    }

    /// A project's pinned launchers filter the host's agents in display
    /// order; its New Tab row shows glyphs for the first launcherGlyphCap
    /// of them, and its ▾ menu lists only the remaining installed agents
    /// (docs/MOD-010-agent-launchers.md).
    @MainActor func testPinnedAgents() {
        let agents = ["claude", "codex", "agy", "omp", "devin"].map {
            Host.Agent(id: $0, name: $0, command: [$0])
        }
        XCTAssertEqual(Host.pinnedAgents(nil, of: agents).map(\.id), ["claude", "codex", "agy", "omp", "devin"])
        XCTAssertEqual(Host.pinnedAgents(["devin", "claude"], of: agents).map(\.id), ["claude", "devin"])
        XCTAssertEqual(Host.pinnedAgents(["gone"], of: agents), [])
        XCTAssertEqual(Host.pinnedAgents([], of: agents), [])
        XCTAssertEqual(Host.launcherGlyphs(nil, of: agents).map(\.id), ["claude", "codex", "agy"])
        XCTAssertEqual(Host.launcherGlyphs(["omp", "devin", "codex", "agy"], of: agents).map(\.id), ["codex", "agy", "omp"])
        XCTAssertEqual(Host.launcherGlyphs([], of: agents), [])
        XCTAssertEqual(Host.launcherGlyphCap, 3)

        XCTAssertEqual(Host.launcherMenuAgents(nil, of: agents).map(\.id), ["omp", "devin"])
        XCTAssertEqual(Host.launcherMenuAgents(["omp", "devin", "codex", "agy"], of: agents).map(\.id), ["claude", "devin"])
        XCTAssertEqual(Host.launcherMenuAgents(["codex"], of: agents).map(\.id), ["claude", "agy", "omp", "devin"])
        XCTAssertEqual(Host.launcherMenuAgents([], of: agents).map(\.id), ["claude", "codex", "agy", "omp", "devin"])
        let three = Array(agents.prefix(3))
        XCTAssertEqual(Host.launcherMenuAgents(nil, of: three), [])
    }

    // MARK: Helpers

    /// A session list entry of the fake server, with its view: tabs by ID
    /// and name, each with one block.
    @MainActor private func session(_ id: String, _ label: String, project: [String: Any], tabs: [(String, String)]) -> [String: Any] {
        // As the server writes it: a project carries home_machine too.
        var project = project
        if project["dir"] != nil { project["home_machine"] = "m-office" }
        return ["session_id": id, "label": label, "project": project, "view": [
            "revision": 1, "session_id": id, "label": label, "project": project,
            "windows": tabs.map { w, name in
                ["window_id": w, "label": name, "focused_block_id": "block:" + w, "layers": [["blocks": [["block_id": "block:" + w]]]]] as [String: Any]
            },
        ] as [String: Any]]
    }

    /// A host online against a fake server of the features and versions
    /// given, which lists the sessions given.
    @MainActor private func connect(features: [String], versions: [String: Int], sessions: [[String: Any]] = [],
                                     spaceList: [String] = []) async throws -> (FakeRex, Host) {
        let rex = try FakeRex()
        rex.features = features
        rex.featureVersions = versions
        let views = Dictionary(uniqueKeysWithValues: sessions.map { ($0["session_id"] as! String, $0["view"]!) })
        rex.respond = { method, payload in
            switch method {
            case "session.bootstrap":
                ["attach_all": ["sessions": sessions.map { $0.filter { $0.key != "view" } }]]
            case "gorex.space.list":
                ["spaces": spaceList]
            case "session.attach":
                (views[payload["session_id"] as? String ?? ""]).map { ["view": $0] } ?? [:]
            default: [:]
            }
        }
        let h = Host(HostConfig(name: "office", url: try await rex.url()))
        h.connect()
        await until("online") { h.status == .online }
        return (rex, h)
    }

    @Test func spaceBookVisibilityOverridesAndCleanup() {
        let suite = "gorex.tests.\(UUID().uuidString)"
        let defaults = UserDefaults(suiteName: suite)!
        defer { defaults.removePersistentDomain(forName: suite) }
        let dir = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
        let book = SpaceBook(defaults: defaults, listingsURL: dir.appendingPathComponent("cache.json"))

        #expect(book.isHostHidden("h1", in: "Work", hostHidden: ["Work"]) == true)
        #expect(book.isHostHidden("h1", in: "Home", hostHidden: ["Work"]) == false)

        book.queueVisibility(host: "h1", space: "Work", hidden: false)
        #expect(book.isHostHidden("h1", in: "Work", hostHidden: ["Work"]) == false)

        book.queueVisibility(host: "h1", space: "Work", hidden: true)
        book.rename("Work", to: "Job", on: ["h1"])
        #expect(book.isHostHidden("h1", in: "Job", hostHidden: []) == true)

        book.delete("Job", on: ["h1"])
        #expect(book.visibility["h1"] == nil)
    }
}
