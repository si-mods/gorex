import SwiftUI
import XCTest

nonisolated final class IPadSidebarTests: XCTestCase {
    @MainActor func testModeWidthsAndVisibility() {
        XCTAssertEqual(IPadSidebarMode.expanded.width, 252)
        XCTAssertEqual(IPadSidebarMode.rail.width, 64)
        XCTAssertEqual(IPadSidebarMode.hidden.width, 0)
        // Responsive widths on unfolded iPhone Duo portrait (669 pt) vs Duo landscape / iPad (>= 860 pt).
        XCTAssertEqual(IPadSidebarMode.expanded.width(for: 669), 216)
        XCTAssertEqual(IPadSidebarMode.rail.width(for: 669), 58)
        XCTAssertEqual(IPadSidebarMode.hidden.width(for: 669), 0)
        XCTAssertEqual(IPadSidebarMode.expanded.width(for: 951), 252)
        XCTAssertEqual(IPadSidebarMode.rail.width(for: 951), 64)
        XCTAssertTrue(IPadSidebarMode.expanded.pushesDetail)
        XCTAssertFalse(IPadSidebarMode.rail.pushesDetail)
        XCTAssertFalse(IPadSidebarMode.hidden.pushesDetail)
        XCTAssertTrue(IPadSidebarMode.expanded.isVisible)
        XCTAssertTrue(IPadSidebarMode.rail.isVisible)
        XCTAssertFalse(IPadSidebarMode.hidden.isVisible)
    }

    @MainActor func testSideStatusBarTopInsetClearsDuoCorner() {
        // Unfolded iPhone Duo landscape: status bar on right (or left) side, top safe area is 0.
        XCTAssertTrue(IPadSafeArea.isSideStatusBar(left: 0, right: 59, top: 0))
        XCTAssertEqual(IPadSafeArea.extraTopPadding(left: 0, right: 59, top: 0), 24)
        XCTAssertEqual(IPadSafeArea.effectiveTopInset(left: 0, right: 59, top: 0), 24)
        XCTAssertEqual(IPadSafeArea.headerTopOffset(left: 0, right: 59, top: 0), 30)
        XCTAssertEqual(IPadSafeArea.sidebarHeaderTopPadding(left: 0, right: 59, top: 0), 30)
        XCTAssertEqual(IPadSafeArea.extraTopPadding(left: 59, right: 0, top: 0), 24)

        // iPad (status bar on top, no side status bar): no extra top padding in fullscreen.
        XCTAssertFalse(IPadSafeArea.isSideStatusBar(left: 0, right: 0, top: 24))
        XCTAssertEqual(IPadSafeArea.extraTopPadding(left: 0, right: 0, top: 24), 0)
        XCTAssertEqual(IPadSafeArea.effectiveTopInset(left: 0, right: 0, top: 24), 24)
        XCTAssertEqual(IPadSafeArea.headerTopOffset(left: 0, right: 0, top: 24), 30)
        XCTAssertEqual(IPadSafeArea.sidebarHeaderTopPadding(left: 0, right: 0, top: 24), 30)

        // Windowed (non-fullscreen) iPad with iPadOS 26 top-leading traffic lights:
        // expanded sidebar places SpacePicker beside the traffic lights and sidebar.left
        // at the trailing edge; both windowed rail and hidden sidebar place sidebar.left
        // in the top bar right beside the traffic lights at the exact same x-coordinate.
        XCTAssertFalse(IPadSafeArea.showsSidebarToggleInDetail(mode: .expanded, topCornerWidth: 0))
        XCTAssertFalse(IPadSafeArea.showsSidebarToggleInDetail(mode: .rail, topCornerWidth: 0))
        XCTAssertTrue(IPadSafeArea.showsSidebarToggleInDetail(mode: .hidden, topCornerWidth: 0))
        XCTAssertFalse(IPadSafeArea.showsSidebarToggleInDetail(mode: .expanded, topCornerWidth: 66))
        XCTAssertTrue(IPadSafeArea.showsSidebarToggleInDetail(mode: .rail, topCornerWidth: 66))
        XCTAssertTrue(IPadSafeArea.showsSidebarToggleInDetail(mode: .hidden, topCornerWidth: 66))
        XCTAssertEqual(IPadSafeArea.detailHeaderLeadingInset(showsSidebarToggle: true, topCornerWidth: 66, sidebarWidth: 0), 70)
        XCTAssertEqual(IPadSafeArea.detailHeaderLeadingInset(showsSidebarToggle: true, topCornerWidth: 66, sidebarWidth: 58), 12)
        XCTAssertEqual(IPadSafeArea.detailHeaderLeadingInset(showsSidebarToggle: true, topCornerWidth: 66, sidebarWidth: 64), IPadPaneTile.outerPadding)
        XCTAssertEqual(IPadSafeArea.detailHeaderLeadingInset(showsSidebarToggle: true, topCornerWidth: 0, sidebarWidth: 0), 12)
        XCTAssertEqual(IPadSafeArea.detailHeaderLeadingInset(showsSidebarToggle: false, topCornerWidth: 66, sidebarWidth: 216), IPadPaneTile.outerPadding)
        XCTAssertEqual(IPadSafeArea.headerLeadingInset(topCornerWidth: 0), 12)
        XCTAssertEqual(IPadSafeArea.headerLeadingInset(topCornerWidth: 76), 80)
        XCTAssertEqual(IPadSafeArea.railHeaderTopPadding(left: 0, right: 0, top: 24, topCornerHeight: 0), 30)
        XCTAssertEqual(IPadSafeArea.railHeaderTopPadding(left: 0, right: 0, top: 24, topCornerHeight: 32), 60)
        XCTAssertEqual(IPadSafeArea.railHeaderTopPadding(left: 0, right: 0, top: 0, topCornerHeight: 36), 40)

        // Unfolded iPhone Duo portrait: must stay >= safeAreaInsets.top (59 pt) so status bar never swallows taps.
        XCTAssertFalse(IPadSafeArea.isSideStatusBar(left: 0, right: 0, top: 59))
        XCTAssertTrue(IPadSafeArea.isDuoPortraitTop(left: 0, right: 0, top: 59))
        XCTAssertEqual(IPadSafeArea.extraTopPadding(left: 0, right: 0, top: 59), 0)
        XCTAssertEqual(IPadSafeArea.effectiveTopInset(left: 0, right: 0, top: 59), 59)
        XCTAssertEqual(IPadSafeArea.headerTopOffset(left: 0, right: 0, top: 59), 59)
        XCTAssertEqual(IPadSafeArea.sidebarHeaderTopPadding(left: 0, right: 0, top: 59), 59)

        // Bottom inset takes max(safeArea.bottom, minimum) without double-padding.
        XCTAssertEqual(IPadSafeArea.effectiveBottomInset(bottom: 21), 21)
        XCTAssertEqual(IPadSafeArea.effectiveBottomInset(bottom: 0), 10)
        XCTAssertEqual(IPadSafeArea.extraBottomPadding(bottomSafeArea: 21), 0)
        XCTAssertEqual(IPadSafeArea.extraBottomPadding(bottomSafeArea: 0), IPadPaneTile.outerPadding)
        XCTAssertEqual(IPadSafeArea.extraBottomPadding(bottomSafeArea: 4), 4)

        // Sidebar footer (48 pt) aligns edge-to-edge with 48 pt KeyBar / ComposerBar (cardBottom + 6)
        // on both iPad and iPhone Duo.
        XCTAssertEqual(IPadSafeArea.sidebarFooterBottomInset(bottom: 21, hasKeyBar: true), 27)
        XCTAssertEqual(IPadSafeArea.sidebarFooterBottomInset(bottom: 0, hasKeyBar: true), 14)
        XCTAssertEqual(IPadSafeArea.sidebarFooterBottomInset(bottom: 20, hasKeyBar: false), 26)
        XCTAssertEqual(IPadSafeArea.sidebarFooterBottomInset(bottom: 0, hasKeyBar: false), 14)

        // When expanded sidebar pushes detail right, compute exact off-screen trailing overflow
        // so Composer's Send button and centered KeyBar stay inside the visible screen.
        let singlePane = CGRect(x: 8, y: 78, width: 935, height: 570)
        XCTAssertEqual(IPadPaneTile.offscreenTrailing(paneRect: singlePane, canvasWidth: 951, pushedOffsetX: 252), 244)
        XCTAssertEqual(IPadPaneTile.offscreenTrailing(paneRect: singlePane, canvasWidth: 951, pushedOffsetX: 0), 0)
        let leftSplitPane = CGRect(x: 8, y: 78, width: 460, height: 570)
        XCTAssertEqual(IPadPaneTile.offscreenTrailing(paneRect: leftSplitPane, canvasWidth: 951, pushedOffsetX: 252), 0)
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

    @MainActor func testIPadPaneTileFramesRespectGuttersAndTopInset() {
        let canvas = CGSize(width: 1016, height: 876) // usableW = 1000, usableH = 800 when topInset = 60, padding = 8
        let left = IPadPaneTile.frame(for: CGRect(x: 0, y: 0, width: 0.55, height: 1), in: canvas, topInset: 60, padding: 8, gap: 8)
        let topRight = IPadPaneTile.frame(for: CGRect(x: 0.55, y: 0, width: 0.45, height: 0.5), in: canvas, topInset: 60, padding: 8, gap: 8)
        let bottomRight = IPadPaneTile.frame(for: CGRect(x: 0.55, y: 0.5, width: 0.45, height: 0.5), in: canvas, topInset: 60, padding: 8, gap: 8)

        XCTAssertEqual(left.minX, 8, accuracy: 0.01)
        XCTAssertEqual(left.minY, 68, accuracy: 0.01)
        XCTAssertEqual(left.height, 800, accuracy: 0.01)
        XCTAssertEqual(topRight.minX - left.maxX, 8, accuracy: 0.01)
        XCTAssertEqual(bottomRight.minY - topRight.maxY, 8, accuracy: 0.01)
        XCTAssertEqual(topRight.maxX, canvas.width - 8, accuracy: 0.01)
        XCTAssertEqual(bottomRight.maxY, canvas.height - 8, accuracy: 0.01)
        XCTAssertFalse(left.intersects(topRight))
        XCTAssertFalse(topRight.intersects(bottomRight))
        XCTAssertEqual(IPadPaneTile.innerPaddingHorizontal, 12)
        XCTAssertEqual(IPadPaneTile.innerPaddingVertical, 10)

        // Trailing inset reserves room for iPhone Duo's landscape side status bar column.
        let sideInsetRect = IPadPaneTile.frame(
            for: CGRect(x: 0.55, y: 0, width: 0.45, height: 0.5),
            in: canvas,
            topInset: 60,
            trailingInset: 64,
            padding: 8,
            gap: 8
        )
        XCTAssertEqual(sideInsetRect.maxX, canvas.width - 64 - 8, accuracy: 0.01)
    }

    @MainActor func testTabFadeCurveAndWidthClamping() {
        XCTAssertEqual(IPadTabFade.width, 30)
        XCTAssertEqual(IPadTabFade.effectiveWidth(for: 180), 30)
        XCTAssertEqual(IPadTabFade.effectiveWidth(for: 18), 18)
        XCTAssertEqual(IPadTabFade.effectiveWidth(for: 0), 0)
        XCTAssertEqual(IPadTabFade.effectiveWidth(for: -10), 0)

        XCTAssertEqual(IPadTabFade.alpha(at: 0), 1.0, accuracy: 0.0001)
        XCTAssertEqual(IPadTabFade.alpha(at: 0.5), 0.25, accuracy: 0.0001)
        XCTAssertEqual(IPadTabFade.alpha(at: 1), 0.0, accuracy: 0.0001)
        XCTAssertEqual(IPadTabFade.alpha(at: -0.5), 1.0, accuracy: 0.0001)
        XCTAssertEqual(IPadTabFade.alpha(at: 1.5), 0.0, accuracy: 0.0001)

        XCTAssertEqual(IPadTabFade.stopSpecs.first, IPadTabFade.StopSpec(location: 0, opacity: 1))
        XCTAssertEqual(IPadTabFade.stopSpecs.last, IPadTabFade.StopSpec(location: 1, opacity: 0))
    }

    @MainActor func testMenuCommandsAndWindowMenuModelStayStableAcrossTicks() {
        let sidebarActions = IPadSidebarActions()
        XCTAssertEqual(IPadSidebarCommands(actions: sidebarActions), IPadSidebarCommands(actions: sidebarActions))
        XCTAssertNotEqual(IPadSidebarCommands(actions: sidebarActions), IPadSidebarCommands(actions: IPadSidebarActions()))

        let terminalActions = IPadTerminalActions()
        XCTAssertEqual(
            IPadTerminalCommands(actions: terminalActions, hasMultiplePanes: false),
            IPadTerminalCommands(actions: terminalActions, hasMultiplePanes: false)
        )
        XCTAssertNotEqual(
            IPadTerminalCommands(actions: terminalActions, hasMultiplePanes: false),
            IPadTerminalCommands(actions: terminalActions, hasMultiplePanes: true)
        )

        let m1 = IPadWindowMenuModel(
            hasWindow: true,
            currentSessionID: "s1",
            inProject: true,
            moveTargets: [.init(id: "s1", label: "GoRex"), .init(id: "s2", label: "Docs")],
            hasSettings: true,
            hasSessionActions: true,
            galleryCount: 0,
            galleryUnseen: false
        )
        let m2 = IPadWindowMenuModel(
            hasWindow: true,
            currentSessionID: "s1",
            inProject: true,
            moveTargets: [.init(id: "s1", label: "GoRex"), .init(id: "s2", label: "Docs")],
            hasSettings: true,
            hasSessionActions: true,
            galleryCount: 0,
            galleryUnseen: false
        )
        let m3 = IPadWindowMenuModel(
            hasWindow: true,
            currentSessionID: "s1",
            inProject: true,
            moveTargets: [.init(id: "s1", label: "GoRex"), .init(id: "s2", label: "Docs")],
            hasSettings: true,
            hasSessionActions: true,
            galleryCount: 1,
            galleryUnseen: true
        )
        XCTAssertEqual(m1, m2)
        XCTAssertNotEqual(m1, m3)
    }

    @MainActor func testTitlePillMaxWidthReservesDeveloperModeAndPorts() {
        // Wide iPad landscape keeps full 380 pt title capsule even with Developer Mode on.
        XCTAssertEqual(
            IPadSafeArea.titlePillMaxWidth(pageWidth: 1194, showSidebarButton: true, developerMode: true),
            380
        )

        // Narrower iPad portrait with expanded sidebar reserves space for the trailing Developer Mode pill.
        let withoutDev = IPadSafeArea.titlePillMaxWidth(pageWidth: 582, showSidebarButton: false, developerMode: false)
        let withDev = IPadSafeArea.titlePillMaxWidth(pageWidth: 582, showSidebarButton: false, developerMode: true)
        XCTAssertEqual(withoutDev, 380)
        XCTAssertEqual(withDev, 304)
        XCTAssertLessThan(withDev, withoutDev)

        // Ports button reserves another 54 pt when visible alongside Developer Mode.
        let withPortsAndDev = IPadSafeArea.titlePillMaxWidth(
            pageWidth: 582,
            showSidebarButton: false,
            hasPortsButton: true,
            developerMode: true
        )
        XCTAssertEqual(withPortsAndDev, 250)

        // Never shrinks below the 140 pt minimum width.
        XCTAssertEqual(
            IPadSafeArea.titlePillMaxWidth(pageWidth: 200, showSidebarButton: true, hasPortsButton: true, developerMode: true),
            140
        )
    }

    @MainActor func testInitialBackgroundResolvesSavedHostAndThemeBeforeSessionStarts() {
        let host = Host(Demo.config())
        let defaults = UserDefaults.standard
        let oldTheme = defaults.object(forKey: "theme")
        let oldBackgrounds = defaults.dictionary(forKey: "backgrounds")
        defer {
            if let oldTheme { defaults.set(oldTheme, forKey: "theme") } else { defaults.removeObject(forKey: "theme") }
            if let oldBackgrounds { defaults.set(oldBackgrounds, forKey: "backgrounds") } else { defaults.removeObject(forKey: "backgrounds") }
        }

        // Without a cached entry, initialBackground matches what TerminalSession.init resolves
        // (theme background when ghostty-themes.json is bundled, or nil in hostless test bundles).
        defaults.removeObject(forKey: "theme")
        defaults.removeObject(forKey: "backgrounds")
        let uncachedSession = TerminalSession(host: host, session: "s-work", block: Demo.claude)
        XCTAssertEqual(TerminalSession.initialBackground(for: host), uncachedSession.background)

        // Cached host background resolves immediately before TerminalSession is created
        // and matches TerminalSession.init's background so frame 0 never flashes black.
        let cached = VTerminal.RGB(0x282828)
        let key = TerminalSession.backgroundKey(for: host)
        defaults.set([key: cached.packed], forKey: "backgrounds")
        let cachedSession = TerminalSession(host: host, session: "s-work", block: Demo.claude)
        XCTAssertEqual(TerminalSession.initialBackground(for: host), cached)
        XCTAssertEqual(cachedSession.background, cached)

        // Changing the active theme changes the cache key so stale backgrounds do not bleed across themes.
        defaults.set("Nord", forKey: "theme")
        XCTAssertNotEqual(TerminalSession.backgroundKey(for: host), key)
        XCTAssertNotEqual(TerminalSession.initialBackground(for: host), cached)
    }

    @MainActor func testTabCloseOutcomeSwitchesOrClearsActiveTarget() {
        let host = Host(Demo.config())
        host.connect()
        defer { host.stop() }

        guard let work = host.sessions.first(where: { $0.id == "s-work" }),
              let windows = work.view?.windows, windows.count == 3,
              let loose = host.sessions.first(where: { $0.project == nil }),
              let looseWin = loose.view?.windows?.first,
              let looseBlock = looseWin.block
        else {
            XCTFail("Demo host missing expected sessions/windows")
            return
        }

        let w0 = windows[0] // w-claude (multi-pane: b-claude, b-logs, b-gpu)
        let w1 = windows[1] // w-dashboard
        let w2 = windows[2] // w-tests

        // Closing the first active tab (even when focused on a secondary split pane) switches to the next tab.
        let activeSplit = TerminalTarget(host: host.id, session: work.id, block: Demo.logs, title: "Logs")
        XCTAssertEqual(
            IPadTabClose.outcome(closingWindow: w0, in: work, on: host, current: activeSplit),
            .switchTo(TerminalTarget(host: host.id, session: work.id, block: w1.block!, title: host.title(w1)))
        )

        // Closing the last active tab in a session falls back to the previous tab.
        let activeLast = TerminalTarget(host: host.id, session: work.id, block: w2.block!, title: host.title(w2))
        XCTAssertEqual(
            IPadTabClose.outcome(closingWindow: w2, in: work, on: host, current: activeLast),
            .switchTo(TerminalTarget(host: host.id, session: work.id, block: w1.block!, title: host.title(w1)))
        )

        // Closing the only tab in a session clears the detail view instead of leaving a dead terminal open.
        let activeLoose = TerminalTarget(host: host.id, session: loose.id, block: looseBlock, title: host.title(looseWin))
        XCTAssertEqual(
            IPadTabClose.outcome(closingWindow: looseWin, in: loose, on: host, current: activeLoose),
            .clear
        )

        // Closing a background tab in the same session, another session, or another host leaves current untouched.
        XCTAssertEqual(
            IPadTabClose.outcome(closingWindow: w1, in: work, on: host, current: activeSplit),
            .unchanged
        )
        XCTAssertEqual(
            IPadTabClose.outcome(closingWindow: looseWin, in: loose, on: host, current: activeSplit),
            .unchanged
        )
        XCTAssertEqual(
            IPadTabClose.outcome(closingWindow: w0, in: work, on: host, current: nil),
            .unchanged
        )

        // Closing an entire session clears the detail view only when it holds the active tab.
        XCTAssertEqual(
            IPadTabClose.outcome(closingSession: work.id, on: host.id, current: activeSplit),
            .clear
        )
        XCTAssertEqual(
            IPadTabClose.outcome(closingSession: loose.id, on: host.id, current: activeSplit),
            .unchanged
        )
        XCTAssertEqual(
            IPadTabClose.outcome(closingSession: work.id, on: UUID(), current: activeSplit),
            .unchanged
        )
    }

    @MainActor func testTiledCanvasKeepsHorizontalSafeAreaOnSideStatusBar() {
        // Regular×regular tiled canvas (iPad & unfolded iPhone Duo) must not ignore horizontal
        // safe area edges, so pushing the detail column right via .offset(x:) never changes
        // pageSize.width or triggers a spurious PTY resize on iPhone Duo landscape.
        XCTAssertEqual(IPadSafeArea.terminalIgnoredEdges(side: true, row: false, tiled: true, left: 0, right: 59), .top)
        XCTAssertEqual(IPadSafeArea.terminalIgnoredEdges(side: true, row: false, tiled: true, left: 59, right: 0), .top)
        XCTAssertEqual(IPadSafeArea.terminalIgnoredEdges(side: true, row: true, tiled: true, left: 0, right: 59), .top)

        // Non-tiled layouts keep existing side status bar expansion behavior.
        XCTAssertEqual(IPadSafeArea.terminalIgnoredEdges(side: true, row: false, tiled: false, left: 0, right: 59), [.top, .trailing])
        XCTAssertEqual(IPadSafeArea.terminalIgnoredEdges(side: true, row: false, tiled: false, left: 59, right: 0), [.top, .leading])
        XCTAssertEqual(IPadSafeArea.terminalIgnoredEdges(side: true, row: true, tiled: false, left: 0, right: 59), .horizontal)
        XCTAssertEqual(IPadSafeArea.terminalIgnoredEdges(side: false, row: false, tiled: false, left: 0, right: 59), .top)
    }

    @MainActor func testSidebarAlignmentMetrics() {
        // Unified two-rail horizontal grid inside the flush sidebar column:
        // 10 pt outer capsules/chrome, 18 pt inner content.
        XCTAssertEqual(IPadSidebarMetrics.panelInset, 0)
        XCTAssertEqual(IPadSidebarMetrics.outerInset, 10)
        XCTAssertEqual(IPadSidebarMetrics.rowInnerPadding, 8)
        XCTAssertEqual(IPadSidebarMetrics.contentInset, 18)

        // Fullscreen header content aligns to contentInset (10 + 8 = 18 pt inside panel);
        // windowed mode stays flush beside iPadOS traffic lights without redundant leading space.
        let fullscreenLeading = IPadSafeArea.headerLeadingInset(topCornerWidth: 0)
        XCTAssertEqual(
            IPadSidebarMetrics.headerLeading(headerLeadingInset: fullscreenLeading)
                + IPadSidebarMetrics.headerContentLeadingPadding(headerLeadingInset: fullscreenLeading),
            IPadSidebarMetrics.contentInset
        )
        let windowedLeading = IPadSafeArea.headerLeadingInset(topCornerWidth: 76)
        XCTAssertEqual(IPadSidebarMetrics.headerContentLeadingPadding(headerLeadingInset: windowedLeading), 0)

        // Scroll clearance always exceeds the panel-local floating footer height.
        let ipadFooterBottom = IPadSafeArea.sidebarFooterBottomInset(bottom: 20, hasKeyBar: false)
        let ipadPanelFooterBottom = IPadSidebarMetrics.panelFooterBottomInset(footerBottomInset: ipadFooterBottom)
        let ipadFooterHeight = IPadSidebarMetrics.footerButtonSize + IPadSidebarMetrics.footerTopPadding + ipadPanelFooterBottom
        XCTAssertEqual(
            IPadSidebarMetrics.scrollBottomPadding(footerBottomInset: ipadFooterBottom),
            ipadFooterHeight + IPadSidebarMetrics.scrollFooterGap
        )
        XCTAssertGreaterThan(IPadSidebarMetrics.scrollBottomPadding(footerBottomInset: ipadFooterBottom), ipadFooterHeight)

        let flatFooterBottom = IPadSafeArea.sidebarFooterBottomInset(bottom: 0, hasKeyBar: false)
        let flatFooterHeight = IPadSidebarMetrics.footerButtonSize
            + IPadSidebarMetrics.footerTopPadding
            + IPadSidebarMetrics.panelFooterBottomInset(footerBottomInset: flatFooterBottom)
        XCTAssertGreaterThan(IPadSidebarMetrics.scrollBottomPadding(footerBottomInset: flatFooterBottom), flatFooterHeight)
    }

    @MainActor func testLargeIPhoneLandscapeSidebarAndConditionalTiling() {
        // Large iPhone landscape (e.g. iPhone 17 Pro Max 956x440, symmetric side safe areas, top=0):
        // not a side-status-bar layout, and headerTopOffset aligns at 8 pt with IPadVerticalSidebar.
        XCTAssertFalse(IPadSafeArea.isSideStatusBar(left: 62, right: 62, top: 0))
        XCTAssertEqual(IPadSafeArea.headerTopOffset(left: 62, right: 62, top: 0), 8)
        XCTAssertEqual(IPadSafeArea.sidebarHeaderTopPadding(left: 62, right: 62, top: 0), 8)

        // Separate defaults & persistence keys for compact-height landscape iPhone vs regular×regular.
        XCTAssertEqual(IPadSidebarState.defaultState(compactHeight: false), IPadSidebarState(mode: .expanded, lastVisible: .expanded))
        XCTAssertEqual(IPadSidebarState.defaultState(compactHeight: true), IPadSidebarState(mode: .rail, lastVisible: .rail))
        XCTAssertNotEqual(IPadSidebarState.modeKey(compactHeight: false), IPadSidebarState.modeKey(compactHeight: true))
        XCTAssertNotEqual(IPadSidebarState.lastVisibleKey(compactHeight: false), IPadSidebarState.lastVisibleKey(compactHeight: true))

        // iPhone 17 Pro Max landscape detail canvas with 58 pt compact rail: 774 x 419 pt, topInset 56, bottomPadding 0.
        let phoneCanvas = CGSize(width: 774, height: 419)
        let twoHorizontal = [
            CGRect(x: 0, y: 0, width: 0.5, height: 1),
            CGRect(x: 0.5, y: 0, width: 0.5, height: 1),
        ]
        let threeHorizontal = [
            CGRect(x: 0, y: 0, width: 1.0 / 3.0, height: 1),
            CGRect(x: 1.0 / 3.0, y: 0, width: 1.0 / 3.0, height: 1),
            CGRect(x: 2.0 / 3.0, y: 0, width: 1.0 / 3.0, height: 1),
        ]
        let fourHorizontal = (0..<4).map { CGRect(x: CGFloat($0) * 0.25, y: 0, width: 0.25, height: 1) }
        let twoVertical = [
            CGRect(x: 0, y: 0, width: 1, height: 0.5),
            CGRect(x: 0, y: 0.5, width: 1, height: 0.5),
        ]
        let demoThreePane = [
            CGRect(x: 0, y: 0, width: 0.55, height: 1),
            CGRect(x: 0.55, y: 0, width: 0.45, height: 0.5),
            CGRect(x: 0.55, y: 0.5, width: 0.45, height: 0.5),
        ]

        // Regular×regular (iPad / unfolded Duo) always tiles simultaneously.
        XCTAssertTrue(IPadPaneTile.canTileSimultaneously(rects: twoVertical, in: phoneCanvas, topInset: 56, bottomPadding: 0, compactHeight: false))
        XCTAssertTrue(IPadPaneTile.canTileSimultaneously(rects: demoThreePane, in: phoneCanvas, topInset: 56, bottomPadding: 0, compactHeight: false))

        // Regular×compact (large iPhone landscape): pure 2- and 3-column horizontal splits tile;
        // vertical splits, mixed vertical splits (Demo Claude Code), and 4+ narrow columns fall back to single-pane.
        XCTAssertTrue(IPadPaneTile.canTileSimultaneously(rects: [CGRect(x: 0, y: 0, width: 1, height: 1)], in: phoneCanvas, topInset: 56, bottomPadding: 0, compactHeight: true))
        XCTAssertTrue(IPadPaneTile.canTileSimultaneously(rects: twoHorizontal, in: phoneCanvas, topInset: 56, bottomPadding: 0, compactHeight: true))
        XCTAssertTrue(IPadPaneTile.canTileSimultaneously(rects: threeHorizontal, in: phoneCanvas, topInset: 56, bottomPadding: 0, compactHeight: true))
        XCTAssertFalse(IPadPaneTile.canTileSimultaneously(rects: fourHorizontal, in: phoneCanvas, topInset: 56, bottomPadding: 0, compactHeight: true))
        XCTAssertFalse(IPadPaneTile.canTileSimultaneously(rects: twoVertical, in: phoneCanvas, topInset: 56, bottomPadding: 0, compactHeight: true))
        XCTAssertFalse(IPadPaneTile.canTileSimultaneously(rects: demoThreePane, in: phoneCanvas, topInset: 56, bottomPadding: 0, compactHeight: true))

        // Before initial geometry measurement, normalized fallback allows pure horizontal splits and rejects vertical splits.
        XCTAssertTrue(IPadPaneTile.canTileSimultaneously(rects: twoHorizontal, in: .zero, topInset: 56, bottomPadding: 0, compactHeight: true))
        XCTAssertFalse(IPadPaneTile.canTileSimultaneously(rects: twoVertical, in: .zero, topInset: 56, bottomPadding: 0, compactHeight: true))
    }

    @MainActor func testPaneSplitGuttersAndLiveRatioOverride() {
        let host = Host(Demo.config())
        host.connect()
        defer { host.stop() }

        guard let work = host.sessions.first(where: { $0.id == "s-work" }),
              let w = work.view?.windows?.first(where: { $0.panes.count == 3 }) else {
            return XCTFail("Demo host missing 3-pane window")
        }

        let gutters = paneSplitGutters(layout: w.layout, panes: w.panes)
        XCTAssertEqual(gutters.count, 2, "3-pane nested layout must yield 2 split gutters")
        let hGutter = gutters.first(where: { !$0.isVerticalSplit })!
        let vGutter = gutters.first(where: { $0.isVerticalSplit })!

        let canvas = CGSize(width: 1000, height: 800)
        let topInset: CGFloat = 56
        let hFrame = IPadPaneTile.gutterFrame(for: hGutter, in: canvas, topInset: topInset, bottomPadding: 8)
        let vFrame = IPadPaneTile.gutterFrame(for: vGutter, in: canvas, topInset: topInset, bottomPadding: 8)

        XCTAssertEqual(hFrame.width, IPadPaneTile.gutterHitBreadth, accuracy: 0.01)
        XCTAssertEqual(vFrame.height, IPadPaneTile.gutterHitBreadth, accuracy: 0.01)
        XCTAssertGreaterThan(hFrame.height, 600)
        XCTAssertGreaterThan(vFrame.width, 300)

        // Dragging right increases ratio; extreme drags clamp to [0.15, 0.85].
        let grown = IPadPaneTile.resizedRatio(
            for: hGutter, startRatio: hGutter.ratio, translation: CGSize(width: 100, height: 0),
            in: canvas, topInset: topInset, bottomPadding: 8
        )
        XCTAssertGreaterThan(grown, hGutter.ratio)
        let maxClamped = IPadPaneTile.resizedRatio(
            for: hGutter, startRatio: hGutter.ratio, translation: CGSize(width: 5000, height: 0),
            in: canvas, topInset: topInset, bottomPadding: 8
        )
        XCTAssertEqual(maxClamped, IPadPaneTile.maxSplitRatio, accuracy: 0.0001)
        let minClamped = IPadPaneTile.resizedRatio(
            for: hGutter, startRatio: hGutter.ratio, translation: CGSize(width: -5000, height: 0),
            in: canvas, topInset: topInset, bottomPadding: 8
        )
        XCTAssertEqual(minClamped, IPadPaneTile.minSplitRatio, accuracy: 0.0001)

        // Live ratioOverrides bypass cached server node.rect so paneCells tracks the drag.
        let overrides: [String: CGFloat] = [hGutter.id: 0.30]
        let cells = paneCells(
            layout: w.layout,
            panes: w.panes,
            name: { $0 },
            record: { _ in nil },
            ratioOverrides: overrides
        )
        let leftCell = cells.first(where: { $0.block == hGutter.beforeBlock })!
        XCTAssertEqual(leftCell.rect.width, 0.30, accuracy: 0.001)
        let rightCell = cells.first(where: { $0.block == hGutter.afterBlock })!
        XCTAssertEqual(rightCell.rect.minX, 0.30, accuracy: 0.001)
        XCTAssertEqual(rightCell.rect.width, 0.70, accuracy: 0.001)
    }

    @MainActor func testDemoHostResizePaneUpdatesLayout() async throws {
        let host = Host(Demo.config())
        host.connect()
        defer { host.stop() }

        guard let work = host.sessions.first(where: { $0.id == "s-work" }),
              let w = work.view?.windows?.first(where: { $0.panes.count == 3 }),
              let hGutter = paneSplitGutters(layout: w.layout, panes: w.panes).first(where: { !$0.isVerticalSplit }) else {
            return XCTFail("Demo host missing 3-pane window")
        }

        try await host.resizePane(
            direction: hGutter.direction,
            beforeBlock: hGutter.beforeBlock,
            afterBlock: hGutter.afterBlock,
            ratio: 0.35,
            in: work.id
        )
        let updatedWindow = host.sessions.first(where: { $0.id == work.id })?.view?.windows?.first(where: { $0.window_id == w.window_id })
        let cells = paneCells(layout: updatedWindow?.layout, panes: updatedWindow?.panes ?? [], name: { $0 }, record: { _ in nil })
        let leftCell = cells.first(where: { $0.block == hGutter.beforeBlock })!
        XCTAssertEqual(leftCell.rect.width, 0.35, accuracy: 0.001)
    }

    @MainActor func testExternalComposerBelowTiledPanelsGeometry() {
        let canvas = CGSize(width: 960, height: 740)
        let topInset: CGFloat = 78

        for bottomSafeArea in [CGFloat(0), CGFloat(4), CGFloat(20)] {
            let composerOffset = IPadPaneTile.externalComposerBottomOffset(bottomSafeArea: bottomSafeArea)
            // ComposerBar bottom aligns 0 pt with IPadVerticalSidebar's 48 pt footer buttons.
            XCTAssertEqual(
                bottomSafeArea + composerOffset,
                IPadSafeArea.sidebarFooterBottomInset(bottom: bottomSafeArea, hasKeyBar: false),
                accuracy: 0.001
            )

            let bottomPadOff = IPadPaneTile.canvasBottomPadding(bottomSafeArea: bottomSafeArea, externalComposer: false)
            XCTAssertEqual(bottomPadOff, IPadSafeArea.extraBottomPadding(bottomSafeArea: bottomSafeArea))

            let restingHeight: CGFloat = 48
            let bottomPadOn = IPadPaneTile.canvasBottomPadding(
                bottomSafeArea: bottomSafeArea,
                externalComposer: true,
                composerRestingHeight: restingHeight
            )
            let paneRect = IPadPaneTile.frame(
                for: CGRect(x: 0, y: 0, width: 1, height: 1),
                in: canvas,
                topInset: topInset,
                bottomPadding: bottomPadOn
            )
            let composerTopY = canvas.height - composerOffset - restingHeight
            // Panel ends cleanly above the external ComposerBar with an exact 8 pt gutter.
            XCTAssertEqual(composerTopY - paneRect.maxY, IPadPaneTile.gutter, accuracy: 0.001)
            XCTAssertLessThan(paneRect.maxY, composerTopY)
        }
    }

    @MainActor func testColumnStripExtractionAndNestedVerticalSplit() {
        // 3 top-level horizontal columns where column 1 has an internal vertical split (0.3 / 0.7),
        // and each node carries window-normalized rects (as sent by the server).
        let layout = PaneLayout(
            rect: [0, 0, 1, 1],
            split: PaneSplit(
                direction: "horizontal",
                ratio: 1.0 / 3.0,
                before: PaneLayout(rect: [0, 0, 1.0 / 3.0, 1], block_id: "b0"),
                after: PaneLayout(
                    rect: [1.0 / 3.0, 0, 2.0 / 3.0, 1],
                    split: PaneSplit(
                        direction: "horizontal",
                        ratio: 0.5,
                        before: PaneLayout(
                            rect: [1.0 / 3.0, 0, 1.0 / 3.0, 1],
                            split: PaneSplit(
                                direction: "vertical",
                                ratio: 0.3,
                                before: PaneLayout(rect: [1.0 / 3.0, 0, 1.0 / 3.0, 0.3], block_id: "b1a"),
                                after: PaneLayout(rect: [1.0 / 3.0, 0.3, 1.0 / 3.0, 0.7], block_id: "b1b")
                            )
                        ),
                        after: PaneLayout(rect: [2.0 / 3.0, 0, 1.0 / 3.0, 1], block_id: "b2")
                    )
                )
            )
        )

        let cols = IPadColumnStrip.columns(layout: layout, panes: ["b0", "b1a", "b1b", "b2"])
        XCTAssertEqual(cols.count, 3)
        XCTAssertTrue(IPadColumnStrip.isScrollable(columnCount: cols.count))
        XCTAssertEqual(cols[0].blocks, ["b0"])
        XCTAssertEqual(cols[1].blocks, ["b1a", "b1b"])
        XCTAssertEqual(cols[2].blocks, ["b2"])

        // Column-local rects must ignore server window-normalized rects and span [0, 1] width.
        XCTAssertEqual(cols[0].cells[0].rect, CGRect(x: 0, y: 0, width: 1, height: 1))
        XCTAssertEqual(cols[1].cells[0].rect.minX, 0, accuracy: 0.001)
        XCTAssertEqual(cols[1].cells[0].rect.width, 1, accuracy: 0.001)
        XCTAssertEqual(cols[1].cells[0].rect.height, 0.3, accuracy: 0.001)
        XCTAssertEqual(cols[1].cells[1].rect.minY, 0.3, accuracy: 0.001)
        XCTAssertEqual(cols[1].cells[1].rect.height, 0.7, accuracy: 0.001)
        XCTAssertEqual(cols[1].gutters.count, 1)
        XCTAssertTrue(cols[1].gutters[0].isVerticalSplit)
        XCTAssertEqual(cols[2].cells[0].rect, CGRect(x: 0, y: 0, width: 1, height: 1))
    }

    @MainActor func testColumnStripMatchesTwoUpFramesExactly() {
        let canvas = CGSize(width: 1024, height: 768)
        let topInset: CGFloat = 78
        let full = CGRect(x: 0, y: 0, width: 1, height: 1)

        // Strip column width reserves `edgePeek` per side and stays constant across every scroll index.
        let twoUpLeft = IPadPaneTile.frame(for: CGRect(x: 0, y: 0, width: 0.5, height: 1), in: canvas, topInset: topInset)
        let expectedColW = twoUpLeft.width - IPadColumnStrip.edgePeek
        XCTAssertEqual(IPadColumnStrip.columnWidth(in: canvas), expectedColW, accuracy: 0.01)

        // At leading == 0 (4 columns): left edge flush at outerPadding, Col 2 peeks 2*edgePeek on right.
        let off0 = IPadColumnStrip.snappedOffset(for: 0, columnCount: 4, in: canvas)
        XCTAssertEqual(off0, 0, accuracy: 0.01)
        let col0At0 = IPadColumnStrip.paneFrame(localRect: full, columnIndex: 0, scrollOffsetX: off0, in: canvas, topInset: topInset)
        let col2At0 = IPadColumnStrip.paneFrame(localRect: full, columnIndex: 2, scrollOffsetX: off0, in: canvas, topInset: topInset)
        XCTAssertEqual(col0At0.minX, IPadPaneTile.outerPadding, accuracy: 0.01)
        XCTAssertEqual(col0At0.width, expectedColW, accuracy: 0.01)
        XCTAssertEqual(canvas.width - col2At0.minX, 2 * IPadColumnStrip.edgePeek, accuracy: 0.01)

        // At middle leading == 1 (4 columns): Col 0 peeks edgePeek on left and Col 3 peeks edgePeek on right.
        let off1 = IPadColumnStrip.snappedOffset(for: 1, columnCount: 4, in: canvas)
        let col0At1 = IPadColumnStrip.paneFrame(localRect: full, columnIndex: 0, scrollOffsetX: off1, in: canvas, topInset: topInset)
        let col1At1 = IPadColumnStrip.paneFrame(localRect: full, columnIndex: 1, scrollOffsetX: off1, in: canvas, topInset: topInset)
        let col3At1 = IPadColumnStrip.paneFrame(localRect: full, columnIndex: 3, scrollOffsetX: off1, in: canvas, topInset: topInset)
        XCTAssertEqual(col0At1.maxX, IPadColumnStrip.edgePeek, accuracy: 0.01)
        XCTAssertEqual(col1At1.width, expectedColW, accuracy: 0.01)
        XCTAssertEqual(canvas.width - col3At1.minX, IPadColumnStrip.edgePeek, accuracy: 0.01)

        // At last leading == 2 (4 columns): Col 1 peeks 2*edgePeek on left, Col 3 sits flush at trailing edge.
        let off2 = IPadColumnStrip.snappedOffset(for: 2, columnCount: 4, in: canvas)
        let col1At2 = IPadColumnStrip.paneFrame(localRect: full, columnIndex: 1, scrollOffsetX: off2, in: canvas, topInset: topInset)
        let col3At2 = IPadColumnStrip.paneFrame(localRect: full, columnIndex: 3, scrollOffsetX: off2, in: canvas, topInset: topInset)
        XCTAssertEqual(col1At2.maxX, 2 * IPadColumnStrip.edgePeek, accuracy: 0.01)
        XCTAssertEqual(col3At2.maxX, canvas.width - IPadPaneTile.outerPadding, accuracy: 0.01)
    }

    @MainActor func testColumnStripScrollSnapRubberBandAndReveal() {
        let canvas = CGSize(width: 1024, height: 768)
        let stride = IPadColumnStrip.columnStride(in: canvas)
        let maxX = IPadColumnStrip.maxScrollOffset(columnCount: 4, in: canvas)
        XCTAssertEqual(maxX, stride * 2 - 2 * IPadColumnStrip.edgePeek, accuracy: 0.01)

        // Rubber-band past leading edge stays negative and bounded.
        let overLeft = IPadColumnStrip.interactiveOffset(leadingColumn: 0, dragTranslationX: 300, columnCount: 4, in: canvas)
        XCTAssertLessThan(overLeft, 0)
        XCTAssertGreaterThan(overLeft, -IPadColumnStrip.columnWidth(in: canvas) * IPadColumnStrip.rubberBandFactor)

        // Rubber-band past trailing edge stays > maxX and bounded.
        let overRight = IPadColumnStrip.interactiveOffset(leadingColumn: 2, dragTranslationX: -300, columnCount: 4, in: canvas)
        XCTAssertGreaterThan(overRight, maxX)
        XCTAssertLessThan(overRight, maxX + IPadColumnStrip.columnWidth(in: canvas) * IPadColumnStrip.rubberBandFactor)

        // Slow drag past half a column snaps to next column; small drag snaps back.
        XCTAssertEqual(
            IPadColumnStrip.snappedLeading(currentOffset: stride * 0.6, velocityX: 0, startLeading: 0, columnCount: 4, in: canvas),
            1
        )
        XCTAssertEqual(
            IPadColumnStrip.snappedLeading(currentOffset: stride * 0.2, velocityX: 0, startLeading: 0, columnCount: 4, in: canvas),
            0
        )
        // Fast left flick advances at least one column even on a short drag.
        XCTAssertEqual(
            IPadColumnStrip.snappedLeading(currentOffset: stride * 0.1, velocityX: -600, startLeading: 0, columnCount: 4, in: canvas),
            1
        )
        // Fast right flick steps back one column.
        XCTAssertEqual(
            IPadColumnStrip.snappedLeading(currentOffset: stride * 1.9, velocityX: 600, startLeading: 2, columnCount: 4, in: canvas),
            1
        )

        // Auto-reveal keeps visible columns stationary and minimally scrolls off-screen columns into view.
        let cols = IPadColumnStrip.columns(layout: nil, panes: ["b0", "b1", "b2", "b3"])
        XCTAssertEqual(IPadColumnStrip.revealedLeading(for: "b0", in: cols, currentLeading: 0), 0)
        XCTAssertEqual(IPadColumnStrip.revealedLeading(for: "b1", in: cols, currentLeading: 0), 0)
        XCTAssertEqual(IPadColumnStrip.revealedLeading(for: "b2", in: cols, currentLeading: 0), 1)
        XCTAssertEqual(IPadColumnStrip.revealedLeading(for: "b3", in: cols, currentLeading: 0), 2)
        XCTAssertEqual(IPadColumnStrip.revealedLeading(for: "b0", in: cols, currentLeading: 2), 0)
    }

    @MainActor func testSidebarLauncherVisibilityRules() {
        let agents: [Host.Agent] = [
            .init(id: "claude", name: "Claude Code", command: ["claude"]),
            .init(id: "codex", name: "Codex", command: ["codex"]),
        ]

        // Active group follows focusedGroupKey when set, otherwise holdsCurrent.
        XCTAssertTrue(IPadSidebarLaunchers.isGroupActive(groupKey: "h|p1", holdsCurrent: true, focusedGroupKey: nil))
        XCTAssertFalse(IPadSidebarLaunchers.isGroupActive(groupKey: "h|p2", holdsCurrent: false, focusedGroupKey: nil))
        XCTAssertTrue(IPadSidebarLaunchers.isGroupActive(groupKey: "h|p2", holdsCurrent: false, focusedGroupKey: "h|p2"))
        XCTAssertFalse(IPadSidebarLaunchers.isGroupActive(groupKey: "h|p1", holdsCurrent: true, focusedGroupKey: "h|p2"))

        // Only the active group on an online host with detected agents and no search query shows the launcher row.
        XCTAssertTrue(IPadSidebarLaunchers.showsRow(active: true, hostOnline: true, agents: agents, query: ""))
        XCTAssertFalse(IPadSidebarLaunchers.showsRow(active: false, hostOnline: true, agents: agents, query: ""))
        XCTAssertFalse(IPadSidebarLaunchers.showsRow(active: true, hostOnline: false, agents: agents, query: ""))
        XCTAssertFalse(IPadSidebarLaunchers.showsRow(active: true, hostOnline: true, agents: [], query: ""))
        XCTAssertFalse(IPadSidebarLaunchers.showsRow(active: true, hostOnline: true, agents: agents, query: "cl"))

        // Empty projects have expandable children only when active with quick launchers available.
        XCTAssertTrue(IPadSidebarLaunchers.hasChildren(windowCount: 0, active: true, hostOnline: true, agents: agents, query: ""))
        XCTAssertFalse(IPadSidebarLaunchers.hasChildren(windowCount: 0, active: false, hostOnline: true, agents: agents, query: ""))
        XCTAssertFalse(IPadSidebarLaunchers.hasChildren(windowCount: 0, active: true, hostOnline: true, agents: [], query: ""))
        XCTAssertTrue(IPadSidebarLaunchers.hasChildren(windowCount: 1, active: false, hostOnline: true, agents: [], query: ""))
        XCTAssertFalse(IPadSidebarLaunchers.hasChildren(windowCount: 0, active: true, hostOnline: true, agents: agents, query: "foo"))

        // Projects always show the ▾ menu (Configure Pinned…); No Project only when overflow agents exist.
        XCTAssertTrue(IPadSidebarLaunchers.showsMenu(menuAgents: [], configurable: true))
        XCTAssertFalse(IPadSidebarLaunchers.showsMenu(menuAgents: [], configurable: false))
        XCTAssertTrue(IPadSidebarLaunchers.showsMenu(menuAgents: [agents[0]], configurable: false))
    }

    @MainActor func testDemoLooseTabLaunchesAgentCommand() async throws {
        let host = Host(Demo.config())
        host.connect()
        defer { host.stop() }
        let result = try await host.newLooseTab(command: ["codex"])
        let (sessionID, blockID) = try XCTUnwrap(result)
        XCTAssertEqual(sessionID, Demo.loose)
        XCTAssertEqual(host.blocks[blockID]?.program, "codex")
        XCTAssertEqual(host.blocks[blockID]?.title, "Codex")
    }

    @MainActor func testColumnStripGestureHostAttachesToWindowAndRespectsCanvasBounds() {
        let window = UIWindow(frame: CGRect(x: 0, y: 0, width: 1024, height: 768))
        // Simulate SwiftUI `.background`: AnchorView lives inside an isolated background wrapper
        // behind a foreground sibling container holding the TerminalViews.
        let backgroundHost = UIView(frame: CGRect(x: 64, y: 0, width: 960, height: 768))
        let anchor = IPadColumnStripGestureHost.AnchorView(frame: backgroundHost.bounds)
        let foregroundPanes = UIView(frame: CGRect(x: 64, y: 0, width: 960, height: 768))
        backgroundHost.addSubview(anchor)
        window.addSubview(backgroundHost)
        window.addSubview(foregroundPanes)

        let coordinator = IPadColumnStripGestureHost.Coordinator(
            enabled: true,
            topInset: 78,
            bottomInset: 64,
            canBegin: { true },
            onDrag: { _, _, _ in }
        )
        coordinator.attach(to: anchor.window, anchor: anchor)

        // Must attach to UIWindow (not backgroundHost) so touches hitting foregroundPanes reach touchPan.
        XCTAssertTrue(coordinator.attachedWindow === window)
        XCTAssertTrue(coordinator.touchPan.view === window)
        XCTAssertTrue(coordinator.scrollPan.view === window)
        XCTAssertEqual(coordinator.touchPan.minimumNumberOfTouches, 2)
        XCTAssertEqual(coordinator.touchPan.maximumNumberOfTouches, 2)
        XCTAssertFalse(coordinator.touchPan.cancelsTouchesInView)

        // Points inside the active tiled canvas are accepted; sidebar, header, and bottom composer are rejected.
        XCTAssertTrue(coordinator.containsTouch(at: CGPoint(x: 300, y: 200)))
        XCTAssertFalse(coordinator.containsTouch(at: CGPoint(x: -20, y: 200)))
        XCTAssertFalse(coordinator.containsTouch(at: CGPoint(x: 300, y: 40)))
        XCTAssertFalse(coordinator.containsTouch(at: CGPoint(x: 300, y: 740)))

        // Detaching cleans up recognizers from UIWindow so none leak after leaving TerminalScreen.
        coordinator.detach()
        XCTAssertNil(coordinator.attachedWindow)
        XCTAssertNil(coordinator.touchPan.view)
        XCTAssertNil(coordinator.scrollPan.view)
    }

    @MainActor func testColumnStripVariableWidthsAndDragResize() {
        let canvas = CGSize(width: 1024, height: 768)
        let topInset: CGFloat = 78
        let cols = IPadColumnStrip.columns(layout: nil, panes: ["b0", "b1", "b2"])
        let defaultW = IPadColumnStrip.columnWidth(in: canvas)

        // Default metrics with no overrides match uniform two-up peek geometry.
        let base = IPadColumnStrip.metrics(for: cols, in: canvas)
        XCTAssertEqual(base.widths.count, 3)
        XCTAssertEqual(base.widths[0], defaultW, accuracy: 0.01)
        XCTAssertEqual(base.widths[1], defaultW, accuracy: 0.01)
        XCTAssertEqual(base.widths[2], defaultW, accuracy: 0.01)
        XCTAssertEqual(base.maxScrollOffset, IPadColumnStrip.maxScrollOffset(columnCount: 3, in: canvas), accuracy: 0.01)

        // Dragging column 0's trailing gutter right by +120 pt widens ONLY column 0 and shifts trailing columns right.
        let nextFrac = IPadColumnStrip.resizedColumnFraction(startWidth: defaultW, translationX: 120, in: canvas)
        let resized = IPadColumnStrip.metrics(for: cols, widthFractions: [cols[0].key: nextFrac], in: canvas)
        XCTAssertEqual(resized.widths[0], defaultW + 120, accuracy: 0.5)
        XCTAssertEqual(resized.widths[1], defaultW, accuracy: 0.01)
        XCTAssertEqual(resized.widths[2], defaultW, accuracy: 0.01)
        XCTAssertEqual(resized.origins[1] - base.origins[1], 120, accuracy: 0.5)
        XCTAssertEqual(resized.origins[2] - base.origins[2], 120, accuracy: 0.5)

        // Gutter frame sits centered in the 8 pt gap right after column 0.
        let gutter = IPadColumnStrip.columnGutterFrame(after: 0, metrics: resized, scrollOffsetX: 0, in: canvas, topInset: topInset)
        XCTAssertEqual(gutter.midX, resized.origins[0] + resized.widths[0] + IPadPaneTile.gutter / 2, accuracy: 0.01)
        XCTAssertEqual(gutter.width, IPadPaneTile.gutterHitBreadth, accuracy: 0.01)

        // Extreme drags clamp cleanly to [minColumnWidthFraction, maxColumnWidthFraction].
        let minFrac = IPadColumnStrip.resizedColumnFraction(startWidth: defaultW, translationX: -900, in: canvas)
        let maxFrac = IPadColumnStrip.resizedColumnFraction(startWidth: defaultW, translationX: 900, in: canvas)
        let clamped = IPadColumnStrip.metrics(for: cols, widthFractions: [cols[0].key: minFrac, cols[1].key: maxFrac], in: canvas)
        XCTAssertGreaterThanOrEqual(clamped.widths[0], IPadColumnStrip.minColumnPixelWidth)
        XCTAssertLessThan(clamped.widths[0], defaultW)
        XCTAssertGreaterThan(clamped.widths[1], defaultW)
        XCTAssertLessThan(clamped.widths[1], canvas.width)

        // Unified focus-owns-resize rule across all columns:
        // - Col 1 focused: gutter 0|1 is Col 1's leading edge (growsLeft == true), gutter 1|2 is Col 1's trailing edge (growsLeft == false).
        let midLeft = IPadColumnStrip.resizeTarget(forGutterAfter: 0, columns: cols, focusedBlock: "b1")
        XCTAssertEqual(midLeft?.column.key, cols[1].key)
        XCTAssertEqual(midLeft?.growsLeft, true)
        let midRight = IPadColumnStrip.resizeTarget(forGutterAfter: 1, columns: cols, focusedBlock: "b1")
        XCTAssertEqual(midRight?.column.key, cols[1].key)
        XCTAssertEqual(midRight?.growsLeft, false)
        // - Col 0 focused: gutter 0|1 is Col 0's trailing edge (growsLeft == false).
        let firstRight = IPadColumnStrip.resizeTarget(forGutterAfter: 0, columns: cols, focusedBlock: "b0")
        XCTAssertEqual(firstRight?.column.key, cols[0].key)
        XCTAssertEqual(firstRight?.growsLeft, false)
        // - Col 2 (last) focused: gutter 1|2 is Col 2's leading edge (growsLeft == true).
        let lastTarget = IPadColumnStrip.resizeTarget(forGutterAfter: 1, columns: cols, focusedBlock: "b2")
        XCTAssertEqual(lastTarget?.column.key, cols[2].key)
        XCTAssertEqual(lastTarget?.growsLeft, true)

        // Anchored scroll offset keeps the stationary edge fixed on screen during both left- and right-expanding drags.
        let widenedLastFrac = IPadColumnStrip.resizedColumnFraction(
            startWidth: defaultW,
            translationX: -140,
            growsLeft: true,
            in: canvas
        )
        let lastResized = IPadColumnStrip.metrics(for: cols, widthFractions: [cols[2].key: widenedLastFrac], in: canvas)
        XCTAssertEqual(lastResized.widths[2], defaultW + 140, accuracy: 0.5)
        XCTAssertEqual(lastResized.widths[0], defaultW, accuracy: 0.01)
        XCTAssertEqual(lastResized.widths[1], defaultW, accuracy: 0.01)
        // When growing Col 1 leftward from scrollX == 0 by +120 pt, scrollOffsetX shifts +120 pt so Col 1's right edge stays pinned.
        let midResized = IPadColumnStrip.metrics(for: cols, widthFractions: [cols[1].key: nextFrac], in: canvas)
        let midScroll = IPadColumnStrip.resizeScrollOffset(
            startScrollX: 0,
            startWidth: defaultW,
            currentWidth: midResized.widths[1],
            growsLeft: true,
            maxScrollOffset: midResized.maxScrollOffset
        )
        XCTAssertEqual(midScroll, 120, accuracy: 0.5)
        XCTAssertEqual(
            midResized.origins[1] + midResized.widths[1] - midScroll,
            base.origins[1] + base.widths[1],
            accuracy: 0.5
        )
        // Final snap stop always reaches maxScrollOffset so the resized last column aligns flush right.
        XCTAssertEqual(lastResized.snapOffsets.last ?? -1, lastResized.maxScrollOffset, accuracy: 0.5)
        let snappedAtEnd = IPadColumnStrip.snappedLeading(
            currentOffset: lastResized.maxScrollOffset,
            velocityX: 0,
            startLeading: 0,
            metrics: lastResized
        )
        XCTAssertEqual(snappedAtEnd, lastResized.maxSnapIndex)
    }

    @MainActor func testDemoHostMovePaneToProjectCreatesNewTab() async throws {
        let host = Host(Demo.config())
        host.connect()
        defer { host.stop() }

        guard let work = host.sessions.first(where: { $0.id == "s-work" }),
              let targetProject = host.sessions.first(where: { $0.project != nil && $0.id != work.id }),
              let multiPaneWindow = work.view?.windows?.first(where: { $0.panes.count == 3 }) else {
            return XCTFail("Demo host missing multi-pane window or second project")
        }
        let targetTabsBefore = targetProject.view?.windows?.count ?? 0
        let movedBlock = "b-logs"

        try await host.movePane(movedBlock, in: work.id, window: multiPaneWindow, to: targetProject.id)

        // Source window keeps the remaining 2 panes without the moved block.
        let updatedSource = host.sessions.first(where: { $0.id == work.id })?.view?.windows?.first(where: { $0.window_id == multiPaneWindow.window_id })
        XCTAssertEqual(updatedSource?.panes.count, 2)
        XCTAssertFalse(updatedSource?.panes.contains(movedBlock) ?? true)

        // Target project automatically gains a new tab holding the moved block, keeping its block metadata alive.
        let updatedTargetTabs = host.sessions.first(where: { $0.id == targetProject.id })?.view?.windows ?? []
        XCTAssertEqual(updatedTargetTabs.count, targetTabsBefore + 1)
        let createdTab = try XCTUnwrap(updatedTargetTabs.last)
        XCTAssertEqual(createdTab.panes, [movedBlock])
        XCTAssertNotNil(host.blocks[movedBlock])
    }

    @MainActor func testWindowProgramKeepsBrandedTileWhenSplitShellFocused() async throws {
        let host = Host(Demo.config())
        host.connect()
        defer { host.stop() }

        guard let work = host.sessions.first(where: { $0.id == "s-work" }),
              let claudeWindow = work.view?.windows?.first(where: { $0.holds("b-claude") }) else {
            return XCTFail("Demo host missing Claude Code window")
        }
        // Split a plain zsh shell beside b-claude.
        let splitID = try await host.newSplit(beside: "b-claude", in: work.id, direction: "horizontal")
        let shellBlock = try XCTUnwrap(splitID)
        guard let updatedWindow = host.sessions.first(where: { $0.id == work.id })?.view?.windows?.first(where: { $0.window_id == claudeWindow.window_id }) else {
            return XCTFail("Updated window missing")
        }

        // Focusing the newly split plain shell must keep the Claude Code brand tile, not revert to zsh.
        XCTAssertEqual(host.blocks[shellBlock]?.program, "zsh")
        XCTAssertEqual(host.windowProgram(updatedWindow, preferring: shellBlock), "claude")

        // When the focused split pane runs its own branded program (e.g. codex), show that program.
        host.blocks[shellBlock]?.program = "codex"
        XCTAssertEqual(host.windowProgram(updatedWindow, preferring: shellBlock), "codex")
        XCTAssertEqual(host.windowProgram(updatedWindow, preferring: "b-claude"), "claude")
    }
}
