import XCTest

nonisolated final class UndoCloseTests: XCTestCase {
    @MainActor
    func testRecordShowsToastAndPressTriggersUndo() {
        var now = Date(timeIntervalSince1970: 1_000)
        let toasts = Toasts(schedule: { _, _ in {} }, announce: { _ in })
        let store = UndoCloseStore(now: { now }, toasts: toasts)
        let hostID = UUID()

        var restored: UndoCloseStore.Entry?
        store.onUndo = { restored = $0 }

        let entry = store.record(hostID: hostID, kind: .tab, label: "server")
        XCTAssertEqual(toasts.current?.text, "Closed \"server\"")
        XCTAssertEqual(toasts.current?.button?.label, "Undo")
        XCTAssertEqual(toasts.current?.seconds, UndoCloseStore.toastDuration)
        XCTAssertEqual(toasts.current?.atTop, true)
        XCTAssertTrue(store.hasPending)

        // Undo Close toasts always show at the root top slot even when a terminal mounts a bottom slot.
        let terminalSlot = UUID()
        toasts.mount(terminalSlot)
        XCTAssertTrue(toasts.shows(nil))
        XCTAssertFalse(toasts.shows(terminalSlot))
        let sheetSlot = UUID()
        toasts.mount(sheetSlot, isSheet: true)
        XCTAssertTrue(toasts.shows(sheetSlot))
        XCTAssertFalse(toasts.shows(nil))
        toasts.unmount(sheetSlot)
        toasts.unmount(terminalSlot)

        guard let toastID = toasts.current?.id else { return XCTFail("missing toast") }
        toasts.press(toastID)

        XCTAssertEqual(restored, entry)
        XCTAssertFalse(store.hasPending)
        XCTAssertNil(toasts.current)

        // Advance time past TTL to verify expiry on remaining items.
        _ = store.record(hostID: hostID, kind: .pane, label: "zsh")
        now = now.addingTimeInterval(UndoCloseStore.ttl + 1)
        XCTAssertFalse(store.hasPending)
        XCTAssertNil(store.popLatest())
    }

    @MainActor
    func testStackCapsAtMaxEntriesLIFO() {
        let now = Date(timeIntervalSince1970: 2_000)
        let toasts = Toasts(schedule: { _, _ in {} }, announce: { _ in })
        let store = UndoCloseStore(now: { now }, toasts: toasts)
        let hostID = UUID()

        for i in 1...(UndoCloseStore.maxEntries + 3) {
            store.record(hostID: hostID, kind: .tab, label: "tab-\(i)")
        }

        XCTAssertEqual(store.entries.count, UndoCloseStore.maxEntries)
        XCTAssertEqual(store.popLatest()?.label, "tab-\(UndoCloseStore.maxEntries + 3)")
        XCTAssertEqual(store.entries.first?.label, "tab-4")
    }

    @MainActor
    func testDemoHostUndoCloseWindowAndSession() async throws {
        let host = Host(HostConfig(name: "Demo", url: URL(string: "http://127.0.0.1")!, demo: true))
        host.connect()

        guard let session = host.sessions.first, let window = session.view?.windows?.first else {
            return XCTFail("expected demo session and window")
        }
        let originalWindowCount = session.view?.windows?.count ?? 0

        try await host.closeWindow(window.window_id, in: session.id, undoable: true)
        let afterWindowClose = host.sessions.first(where: { $0.id == session.id })?.view?.windows?.count
        XCTAssertEqual(afterWindowClose, originalWindowCount - 1)

        let restoredWin = try await host.undoClose()
        XCTAssertEqual(restoredWin?.sessionID, session.id)
        XCTAssertEqual(restoredWin?.windowID, window.window_id)
        let afterWindowUndo = host.sessions.first(where: { $0.id == session.id })?.view?.windows?.count
        XCTAssertEqual(afterWindowUndo, originalWindowCount)

        let originalSessionCount = host.sessions.count
        try await host.closeSession(session.id, undoable: true)
        XCTAssertEqual(host.sessions.count, originalSessionCount - 1)

        let restoredSession = try await host.undoClose()
        XCTAssertEqual(restoredSession?.sessionID, session.id)
        XCTAssertEqual(host.sessions.count, originalSessionCount)
    }

    @MainActor func testUndoCloseResultParsing() {
        let full = UndoCloseResult(payload: [
            "session_id": "s1",
            "window_id": "w1",
            "block_id": "b1",
        ])
        XCTAssertEqual(full, UndoCloseResult(sessionID: "s1", windowID: "w1", blockID: "b1"))

        let sessionOnly = UndoCloseResult(payload: ["session_id": "s2"])
        XCTAssertEqual(sessionOnly, UndoCloseResult(sessionID: "s2", windowID: nil, blockID: nil))

        XCTAssertNil(UndoCloseResult(payload: [:]))
    }

    @MainActor func testCloseSessionMessageNamesSessionAndTabCount() {
        XCTAssertEqual(
            UndoCloseStore.closeSessionMessage(name: "api", tabCount: 0),
            "Close \"api\"?"
        )
        XCTAssertEqual(
            UndoCloseStore.closeSessionMessage(name: "api", tabCount: 1),
            "Close \"api\" and its 1 tab?"
        )
        XCTAssertEqual(
            UndoCloseStore.closeSessionMessage(name: "api", tabCount: 4),
            "Close \"api\" and its 4 tabs?"
        )
    }

    @MainActor func testTabSwipeGeometryThresholds() {
        let width: CGFloat = 250
        XCTAssertEqual(
            TabSwipeGeometry.outcome(offset: -20, predictedEndOffset: -30, rowWidth: width),
            .closed
        )
        XCTAssertEqual(
            TabSwipeGeometry.outcome(offset: -70, predictedEndOffset: -100, rowWidth: width),
            .open
        )
        XCTAssertEqual(
            TabSwipeGeometry.outcome(offset: -170, predictedEndOffset: -190, rowWidth: width),
            .fullSwipeClose
        )
        XCTAssertEqual(
            TabSwipeGeometry.outcome(offset: -120, predictedEndOffset: -180, rowWidth: width),
            .fullSwipeClose
        )
        XCTAssertEqual(TabSwipeGeometry.slideOffset(revealWidth: 0), TabSwipeGeometry.revealedWidth)
        XCTAssertEqual(TabSwipeGeometry.slideOffset(revealWidth: TabSwipeGeometry.revealedWidth / 2), TabSwipeGeometry.revealedWidth / 2)
        XCTAssertEqual(TabSwipeGeometry.slideOffset(revealWidth: TabSwipeGeometry.revealedWidth), 0)
        XCTAssertEqual(TabSwipeGeometry.slideOffset(revealWidth: TabSwipeGeometry.revealedWidth + 40), 0)
        XCTAssertFalse(TabSwipeGeometry.shouldIgnoreTap(isDragging: false, isOpen: false, sinceDragEnded: nil))
        XCTAssertTrue(TabSwipeGeometry.shouldIgnoreTap(isDragging: true, isOpen: false, sinceDragEnded: nil))
        XCTAssertTrue(TabSwipeGeometry.shouldIgnoreTap(isDragging: false, isOpen: true, sinceDragEnded: nil))
        XCTAssertTrue(TabSwipeGeometry.shouldIgnoreTap(isDragging: false, isOpen: false, sinceDragEnded: .milliseconds(50)))
        XCTAssertFalse(TabSwipeGeometry.shouldIgnoreTap(isDragging: false, isOpen: false, sinceDragEnded: .milliseconds(400)))
        XCTAssertFalse(TabSwipeGeometry.shouldBeginHorizontalPan(velocity: CGPoint(x: -50, y: -200), isOpen: false))
        XCTAssertFalse(TabSwipeGeometry.shouldBeginHorizontalPan(velocity: CGPoint(x: 200, y: 0), isOpen: false))
        XCTAssertTrue(TabSwipeGeometry.shouldBeginHorizontalPan(velocity: CGPoint(x: -200, y: 20), isOpen: false))
        XCTAssertTrue(TabSwipeGeometry.shouldBeginHorizontalPan(velocity: CGPoint(x: 200, y: 20), isOpen: true))
    }
}
