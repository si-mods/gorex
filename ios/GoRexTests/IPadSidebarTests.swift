import XCTest

nonisolated final class IPadSidebarTests: XCTestCase {
    @MainActor func testModeWidthsAndVisibility() {
        XCTAssertEqual(IPadSidebarMode.expanded.width, 252)
        XCTAssertEqual(IPadSidebarMode.rail.width, 64)
        XCTAssertEqual(IPadSidebarMode.hidden.width, 0)
        XCTAssertTrue(IPadSidebarMode.expanded.isVisible)
        XCTAssertTrue(IPadSidebarMode.rail.isVisible)
        XCTAssertFalse(IPadSidebarMode.hidden.isVisible)
    }

    @MainActor func testToggleVisibilityRemembersLastVisibleMode() {
        var state = IPadSidebarState(mode: .expanded, lastVisible: .expanded)
        state.toggleVisibility()
        XCTAssertEqual(state.mode, .hidden)
        XCTAssertEqual(state.lastVisible, .expanded)

        state.toggleVisibility()
        XCTAssertEqual(state.mode, .expanded)

        state.toggleCompact()
        XCTAssertEqual(state.mode, .rail)
        XCTAssertEqual(state.lastVisible, .rail)

        state.toggleVisibility()
        XCTAssertEqual(state.mode, .hidden)
        XCTAssertEqual(state.lastVisible, .rail)

        state.toggleVisibility()
        XCTAssertEqual(state.mode, .rail)
    }

    @MainActor func testToggleCompactFromHiddenOpensRail() {
        var state = IPadSidebarState(mode: .hidden, lastVisible: .expanded)
        state.toggleCompact()
        XCTAssertEqual(state.mode, .rail)
        XCTAssertEqual(state.lastVisible, .rail)

        state.toggleCompact()
        XCTAssertEqual(state.mode, .expanded)
        XCTAssertEqual(state.lastVisible, .expanded)
    }

    @MainActor func testShowExpandedAlwaysRestoresExpanded() {
        var state = IPadSidebarState(mode: .hidden, lastVisible: .rail)
        state.showExpanded()
        XCTAssertEqual(state.mode, .expanded)
        XCTAssertEqual(state.lastVisible, .expanded)
    }

    @MainActor func testInitNormalizesHiddenLastVisibleToExpanded() {
        let state = IPadSidebarState(mode: .hidden, lastVisible: .hidden)
        XCTAssertEqual(state.lastVisible, .expanded)
    }

    @MainActor func testRailBuilderCollectsCurrentSpaceAndActiveProject() {
        let host = Host(Demo.config())
        host.connect()
        defer { host.stop() }
        let book = SpaceBook()
        let workKey = IPadRailBuilder.projectKey(host, "s-work")

        // When GoRex project is expanded, rail includes its 3 tabs + 1 loose tab (not Life's dotfiles).
        let expandedItems = IPadRailBuilder.items(
            hosts: [host],
            space: "",
            book: book,
            expanded: [workKey],
            collapsed: [],
            current: nil
        )
        XCTAssertEqual(expandedItems.map(\.windowID), ["w-claude", "w-dashboard", "w-tests", "w-shell"])
        XCTAssertEqual(expandedItems.first?.program, "claude")
        XCTAssertEqual(expandedItems.first?.state, "blocked")
        XCTAssertEqual(expandedItems.first?.agent, true)

        // Multi-pane matching: w-claude holds b-claude, b-logs, b-gpu.
        let logsTarget = TerminalTarget(host: host.id, session: "s-work", block: Demo.logs, title: "Logs")
        XCTAssertTrue(expandedItems[0].matches(logsTarget))
        XCTAssertFalse(expandedItems[1].matches(logsTarget))

        // Even if GoRex is collapsed, keeping an active tab inside it still keeps its tabs in the rail.
        let activeCollapsed = IPadRailBuilder.items(
            hosts: [host],
            space: "",
            book: book,
            expanded: [],
            collapsed: [],
            current: logsTarget
        )
        XCTAssertEqual(activeCollapsed.map(\.windowID), ["w-claude", "w-dashboard", "w-tests", "w-shell"])

        // When collapsed and no active tab is inside GoRex, only the loose tab appears.
        let onlyLoose = IPadRailBuilder.items(
            hosts: [host],
            space: "",
            book: book,
            expanded: [],
            collapsed: [],
            current: nil
        )
        XCTAssertEqual(onlyLoose.map(\.windowID), ["w-shell"])
    }

    @MainActor func testRailBuilderInboxOrdersAttentionBeforeWorking() {
        let host = Host(Demo.config())
        host.connect()
        defer { host.stop() }
        let items = IPadRailBuilder.inboxItems(hosts: [host])
        XCTAssertFalse(items.isEmpty)
        let firstWorking = items.firstIndex { $0.groupKey == "inbox:working" }
        let lastAttention = items.lastIndex { $0.groupKey == "inbox:attention" }
        if let firstWorking, let lastAttention {
            XCTAssertLessThan(lastAttention, firstWorking)
        }
    }
}
