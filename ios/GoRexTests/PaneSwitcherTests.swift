import XCTest

nonisolated final class PaneSwitcherTests: XCTestCase {
    private let window = """
    {
      "payload": {
        "revision": 3,
        "session_id": "session:one",
        "windows": [{
          "window_id": "window:one",
          "focused_block_id": "block:a",
          "layers": [{
            "blocks": [{"block_id": "block:a", "label": "train"},
                       {"block_id": "block:b", "label": "logs"},
                       {"block_id": "block:c", "label": "gpu"}],
            "layout": {
              "rect": [0, 0, 1, 1],
              "split": {
                "split_id": "split:one",
                "direction": "horizontal",
                "ratio": 0.4,
                "before": {"rect": [0, 0, 0.4, 1], "block_id": "block:a"},
                "after": {
                  "rect": [0.4, 0, 0.6, 1],
                  "split": {
                    "split_id": "split:two",
                    "direction": "vertical",
                    "ratio": 0.5,
                    "before": {"rect": [0.4, 0, 0.6, 0.5], "block_id": "block:b"},
                    "after": {"rect": [0.4, 0.5, 0.6, 0.5], "block_id": "block:c"}
                  }
                }
              }
            }
          }]
        }]
      }
    }
    """.data(using: .utf8)!

    @MainActor func testPanesAndLayout() throws {
        let view = try SessionView(response: window)
        let w = try XCTUnwrap(view.windows?.first)
        XCTAssertEqual(w.panes, ["block:a", "block:b", "block:c"])
        let split = try XCTUnwrap(w.layout?.split)
        XCTAssertEqual(split.direction, "horizontal")
        XCTAssertEqual(split.ratio, 0.4, accuracy: 0.0001)
        XCTAssertEqual(split.before.block_id, "block:a")
        XCTAssertEqual(split.after.split?.direction, "vertical")
    }

    @MainActor func testCellsFollowTheTree() throws {
        let view = try SessionView(response: window)
        let w = try XCTUnwrap(view.windows?.first)
        let cells = paneCells(layout: w.layout, panes: w.panes, name: { $0 }, record: { _ in nil })
        XCTAssertEqual(cells.map(\.block), ["block:a", "block:b", "block:c"])
        XCTAssertEqual(Double(cells[0].rect.origin.x), 0, accuracy: 0.0001)
        XCTAssertEqual(Double(cells[0].rect.width), 0.4, accuracy: 0.0001)
        XCTAssertEqual(Double(cells[1].rect.minY), 0, accuracy: 0.0001)
        XCTAssertEqual(Double(cells[1].rect.height), 0.5, accuracy: 0.0001)
        XCTAssertEqual(Double(cells[2].rect.minY), 0.5, accuracy: 0.0001)
    }

    @MainActor func testCellsWithoutATreeGoInARow() {
        let cells = paneCells(layout: nil, panes: ["a", "b", "c"], name: { $0 }, record: { _ in nil })
        XCTAssertEqual(cells.map(\.block), ["a", "b", "c"])
        XCTAssertEqual(Double(cells[1].rect.origin.x), 1.0 / 3, accuracy: 0.0001)
        XCTAssertEqual(Double(cells[2].rect.maxX), 1, accuracy: 0.0001)
    }

    @MainActor func testCellsLeaveOutBlockTheWindowDoesNotHold() throws {
        let view = try SessionView(response: window)
        let w = try XCTUnwrap(view.windows?.first)
        let cells = paneCells(layout: w.layout, panes: ["block:a", "block:c"], name: { $0 }, record: { _ in nil })
        XCTAssertEqual(cells.map(\.block), ["block:a", "block:c"])
    }

    @MainActor func testViewedBlockStore() throws {
        let suite = "PaneSwitcherTests.\(UUID().uuidString)"
        let defaults = try XCTUnwrap(UserDefaults(suiteName: suite))
        defer { defaults.removePersistentDomain(forName: suite) }
        let store = ViewedBlockStore(defaults: defaults)
        let key = ViewedBlockKey(machine: "m", session: "s", window: "w")
        XCTAssertNil(store.block(for: key))
        store.set("block:a", for: key)
        XCTAssertEqual(store.block(for: key), "block:a")
        store.set("block:b", for: key)
        XCTAssertEqual(store.block(for: key), "block:b")
        let other = ViewedBlockKey(machine: "m", session: "s", window: "w2")
        XCTAssertNil(store.block(for: other))
        store.forget(key)
        XCTAssertNil(store.block(for: key))
    }


    @MainActor func testCellsComputeMissingRects() {
        let layout = PaneLayout(split: PaneSplit(direction: "horizontal", ratio: 0.25,
                                                 before: PaneLayout(block_id: "a"),
                                                 after: PaneLayout(block_id: "b")))
        let cells = paneCells(layout: layout, panes: ["a", "b"], name: { $0 }, record: { _ in nil })
        XCTAssertEqual(Double(cells[0].rect.width), 0.25, accuracy: 0.0001)
        XCTAssertEqual(Double(cells[1].rect.minX), 0.25, accuracy: 0.0001)
    }


    @MainActor func testCellsFallBackWhenTreeMissesAHeldPane() {
        let layout = PaneLayout(block_id: "a")
        let cells = paneCells(layout: layout, panes: ["a", "b"], name: { $0 }, record: { _ in nil })
        XCTAssertEqual(cells.map(\.block), ["a", "b"])
        XCTAssertEqual(Double(cells[0].rect.width), 0.5, accuracy: 0.0001)
    }

    @MainActor func testPaneNeighborFollowsTheLayout() {
        let cells = [
            PaneCell(block: "left", rect: CGRect(x: 0, y: 0, width: 0.55, height: 1), name: "left", record: nil),
            PaneCell(block: "top", rect: CGRect(x: 0.55, y: 0, width: 0.45, height: 0.5), name: "top", record: nil),
            PaneCell(block: "bottom", rect: CGRect(x: 0.55, y: 0.5, width: 0.45, height: 0.5), name: "bottom", record: nil),
        ]
        XCTAssertEqual(paneNeighbor(cells, from: "top", direction: .left), "left")
        XCTAssertEqual(paneNeighbor(cells, from: "top", direction: .down), "bottom")
        XCTAssertNil(paneNeighbor(cells, from: "top", direction: .up))
        XCTAssertNil(paneNeighbor(cells, from: "top", direction: .right))
        XCTAssertEqual(paneNeighbor(cells, from: "bottom", direction: .up), "top")
        XCTAssertEqual(paneNeighbor(cells, from: "bottom", direction: .left), "left")
        XCTAssertNil(paneNeighbor(cells, from: "left", direction: .down))
        XCTAssertNotNil(paneNeighbor(cells, from: "left", direction: .right))
    }

    @MainActor func testPaneDragLocksToTheFartherAxis() {
        XCTAssertNil(paneDragAxis(CGPoint(x: 6, y: -5)))
        XCTAssertEqual(paneDragAxis(CGPoint(x: -12, y: 4)), .horizontal)
        XCTAssertEqual(paneDragAxis(CGPoint(x: 3, y: 11)), .vertical)
        // The content follows the fingers: left brings the right pane.
        XCTAssertEqual(paneDragDirection(.horizontal, sign: -1), .right)
        XCTAssertEqual(paneDragDirection(.horizontal, sign: 1), .left)
        XCTAssertEqual(paneDragDirection(.vertical, sign: -1), .down)
        XCTAssertEqual(paneDragDirection(.vertical, sign: 1), .up)
    }

    @MainActor func testPaneDragProgressStaysOnItsWay() {
        XCTAssertEqual(paneDragProgress(-100, sign: -1, size: 400), 0.25)
        XCTAssertEqual(paneDragProgress(50, sign: -1, size: 400), 0)
        XCTAssertEqual(paneDragProgress(900, sign: 1, size: 400), 1)
        XCTAssertEqual(paneDragProgress(10, sign: 1, size: 0), 0)
    }

    @MainActor func testPaneRubberBandGivesLittle() {
        XCTAssertEqual(paneRubberBand(0), 0)
        XCTAssertEqual(Double(paneRubberBand(10)), 1.905, accuracy: 0.001)
        XCTAssertLessThan(paneRubberBand(10_000), 40)
        XCTAssertEqual(paneRubberBand(-200), -paneRubberBand(200))
    }

    @MainActor func testPaneDragCommits() {
        // Far enough, or fast enough its way.
        XCTAssertTrue(paneDragCommits(progress: 0.35, velocity: 0))
        XCTAssertTrue(paneDragCommits(progress: 0.1, velocity: 500))
        XCTAssertFalse(paneDragCommits(progress: 0.34, velocity: 499))
        XCTAssertFalse(paneDragCommits(progress: 0, velocity: 0))
        // Flung back, it stays, however far it went.
        XCTAssertFalse(paneDragCommits(progress: 0.8, velocity: -300))
        XCTAssertTrue(paneDragCommits(progress: 0.8, velocity: -100))
    }

    @MainActor func testPaneKeepChanges() {
        // The window's other panes open, once each; the current one is open.
        var c = paneKeepChanges(open: ["a"], kept: [], panes: ["a", "b", "c", "b"])
        XCTAssertEqual(c.open, ["b", "c"])
        XCTAssertEqual(c.close, [])
        // A split opens; a pane that closed goes; the page's own stay.
        c = paneKeepChanges(open: ["a", "b", "c", "x"], kept: ["b", "c"], panes: ["a", "c", "d"])
        XCTAssertEqual(c.open, ["d"])
        XCTAssertEqual(c.close, ["b"])
        // Nothing changed, nothing to do.
        c = paneKeepChanges(open: ["a", "b"], kept: ["b"], panes: ["a", "b"])
        XCTAssertEqual(c.open, [])
        XCTAssertEqual(c.close, [])
    }

    @MainActor func testPaneBarPlacementInlineBesideKeyBarOnWideScreen() {
        // iPhone Duo folded landscape (678 pt): [KeyBar(440) + 8 + PaneBar(108)] = 556 pt,
        // centered with 61 pt margins on both sides.
        let duo = paneBarPlacement(pageWidth: 678, paneCount: 2, hasBar: true, composerMode: false)
        XCTAssertEqual(duo, .bottomInlineKeyBar(leadingOffset: 509, maxWidth: 108, keyBarShift: -58))

        // Unfolded / landscape wide (840 pt) with 3 panes (137 pt): cluster = 585 pt,
        // leading = 127.5, KeyBar right = 567.5, PaneBar leading = 575.5.
        let wide = paneBarPlacement(pageWidth: 840, paneCount: 3, hasBar: true, composerMode: false)
        XCTAssertEqual(wide, .bottomInlineKeyBar(leadingOffset: 575.5, maxWidth: 137, keyBarShift: -72.5))

        // Many panes cap to available width (678 - 24 - 440 - 8 = 206 pt) and scroll inside the capsule.
        let overflow = paneBarPlacement(pageWidth: 678, paneCount: 8, hasBar: true, composerMode: false)
        XCTAssertEqual(overflow, .bottomInlineKeyBar(leadingOffset: 460, maxWidth: 206, keyBarShift: -107))
    }

    @MainActor func testPaneBarPlacementTrailingRailOnNarrowOrBarlessScreen() {
        XCTAssertEqual(
            paneBarPlacement(pageWidth: 393, paneCount: 2, hasBar: true, composerMode: false),
            .trailingRail
        )
        XCTAssertEqual(
            paneBarPlacement(pageWidth: 560, paneCount: 2, hasBar: true, composerMode: false),
            .trailingRail
        )
        XCTAssertEqual(
            paneBarPlacement(pageWidth: 1024, paneCount: 2, hasBar: false, composerMode: false),
            .trailingRail
        )
    }

    @MainActor func testPaneBarPlacementInlineBesideComposerOnWideScreen() {
        let twoPanes = paneBarPlacement(pageWidth: 840, paneCount: 2, hasBar: true, composerMode: true)
        XCTAssertEqual(twoPanes, .bottomInlineComposer(reservedWidth: 116, maxWidth: 108))

        let manyPanes = paneBarPlacement(pageWidth: 840, paneCount: 8, hasBar: true, composerMode: true)
        XCTAssertEqual(manyPanes, .bottomInlineComposer(reservedWidth: 260, maxWidth: 252))

        XCTAssertEqual(
            paneBarPlacement(pageWidth: 393, paneCount: 2, hasBar: true, composerMode: true),
            .trailingRail
        )
    }

    @MainActor func testPaneScrubIndexClampsAndMapsCoordinates() {
        XCTAssertNil(paneScrubIndex(location: 10, count: 0, padding: 6, stride: 29))
        XCTAssertNil(paneScrubIndex(location: 10, count: 3, padding: 6, stride: 0))
        XCTAssertEqual(paneScrubIndex(location: -5, count: 3, padding: 6, stride: 29), 0)
        XCTAssertEqual(paneScrubIndex(location: 6, count: 3, padding: 6, stride: 29), 0)
        XCTAssertEqual(paneScrubIndex(location: 35, count: 3, padding: 6, stride: 29), 1)
        XCTAssertEqual(paneScrubIndex(location: 64, count: 3, padding: 6, stride: 29), 2)
        XCTAssertEqual(paneScrubIndex(location: 200, count: 3, padding: 6, stride: 29), 2)
    }

    @MainActor func testPaneRailTrailingPaddingCentersUnderSideStatusBar() {
        // Normal portrait iPhone keeps the 10 pt edge margin.
        XCTAssertEqual(paneRailTrailingPadding(sideBar: false, rightInset: 0), 10)
        // Side status bar on the left leaves rightInset at 0 -> 10 pt margin.
        XCTAssertEqual(paneRailTrailingPadding(sideBar: true, rightInset: 0), 10)
        // Folded iPhone Duo with 84 pt right side-status-bar column centers the 37 pt rail at 42 pt.
        XCTAssertEqual(paneRailTrailingPadding(sideBar: true, rightInset: 84), 23.5)
    }

    @MainActor func testFloatingVoicePreviewHiddenWhenComposerOrKeyBarHostsVoice() {
        // iPad / hardware-keyboard iPhone without Composer Mode: no bar hosts VoiceCapsule.
        XCTAssertTrue(showsFloatingVoicePreview(hasBar: false, composerMode: false))
        // iPad / hardware-keyboard iPhone in Composer Mode: ComposerBar hosts VoiceCapsule inline.
        XCTAssertFalse(showsFloatingVoicePreview(hasBar: false, composerMode: true))
        // Phone with KeyBar (no Composer Mode): KeyBar hosts VoiceCapsule.
        XCTAssertFalse(showsFloatingVoicePreview(hasBar: true, composerMode: false))
        // Phone in Composer Mode: ComposerBar hosts VoiceCapsule inline.
        XCTAssertFalse(showsFloatingVoicePreview(hasBar: true, composerMode: true))
    }

    @MainActor func testDictationHostStateRefreshesWhenTerminalAppearsOrSwitches() {
        final class Token {}
        let paneA = Token()
        let paneB = Token()
        // Initial mount before onAppear sets session/terminal.
        var gate = ChangeGate(DictationHostState(said: nil, busy: false, composerMode: true, terminalID: nil))
        XCTAssertFalse(gate.update(DictationHostState(said: nil, busy: false, composerMode: true, terminalID: nil)))
        // Active terminal attaches: must refresh hosted Mic/VoiceCapsule closures.
        XCTAssertTrue(gate.update(DictationHostState(said: nil, busy: false, composerMode: true, terminalID: ObjectIdentifier(paneA))))
        // Steady state on the same terminal: no redundant rootView churn.
        XCTAssertFalse(gate.update(DictationHostState(said: nil, busy: false, composerMode: true, terminalID: ObjectIdentifier(paneA))))
        // Switching to another split pane or tab: must refresh closures for the new terminal.
        XCTAssertTrue(gate.update(DictationHostState(said: nil, busy: false, composerMode: true, terminalID: ObjectIdentifier(paneB))))
    }

    @MainActor func testPaneOwnedBlocksKeepsAllSimultaneousTiledPanesOwnedAcrossFocusChanges() {
        let panes = ["block:a", "block:b", "block:c"]
        // Simultaneous tiling without zoom: every visible pane stays owned regardless of focus.
        let ownedFocusA = paneOwnedBlocks(focused: "block:a", panes: panes, simultaneousTiled: true, zoomed: nil)
        let ownedFocusB = paneOwnedBlocks(focused: "block:b", panes: panes, simultaneousTiled: true, zoomed: nil)
        XCTAssertEqual(ownedFocusA, Set(panes))
        XCTAssertEqual(ownedFocusB, Set(panes))

        // Active zoom hides sibling panes: only the focused zoomed pane owns its block.
        XCTAssertEqual(
            paneOwnedBlocks(focused: "block:a", panes: panes, simultaneousTiled: true, zoomed: "block:a"),
            ["block:a"]
        )

        // Stale zoomed block no longer in window falls back to owning all tiled panes.
        XCTAssertEqual(
            paneOwnedBlocks(focused: "block:a", panes: panes, simultaneousTiled: true, zoomed: "block:gone"),
            Set(panes)
        )

        // Single-pane paging (iPhone / compact fallback): only the focused pane owns its block.
        XCTAssertEqual(
            paneOwnedBlocks(focused: "block:a", panes: panes, simultaneousTiled: false, zoomed: nil),
            ["block:a"]
        )
        XCTAssertEqual(
            paneOwnedBlocks(focused: "block:b", panes: panes, simultaneousTiled: false, zoomed: nil),
            ["block:b"]
        )
    }
}
