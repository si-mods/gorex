import UIKit
import XCTest

nonisolated final class SelectionGestureTests: XCTestCase {
    @MainActor func testEndedWithZeroTouchesUsesLastValidPointInsteadOfOrigin() {
        var g = SelectionGestureState()
        let start = CGPoint(x: 180, y: 420)
        let moved = CGPoint(x: 240, y: 460)

        XCTAssertEqual(
            g.update(state: .began, touches: 1, location: start, requireSingleTouch: true, mouseCaptured: false),
            .begin(start, shift: false)
        )
        XCTAssertTrue(g.active)

        XCTAssertEqual(
            g.update(state: .changed, touches: 1, location: moved, requireSingleTouch: true, mouseCaptured: false),
            .move(moved, shift: false)
        )

        // UIKit reports .zero when numberOfTouches == 0 on lift; release must
        // keep the last valid point instead of jumping to (0, 0).
        XCTAssertEqual(
            g.update(state: .ended, touches: 0, location: .zero, requireSingleTouch: true, mouseCaptured: false),
            .end(fallback: moved, shift: false)
        )
        XCTAssertFalse(g.active)
    }

    @MainActor func testCancelledInterruptReturnsCancelWithoutMovingToOrigin() {
        var g = SelectionGestureState()
        let start = CGPoint(x: 200, y: 500)

        XCTAssertEqual(
            g.update(state: .began, touches: 1, location: start, requireSingleTouch: true, mouseCaptured: true),
            .begin(start, shift: true)
        )
        // A second finger landing (e.g. start of a pinch) must not jump the
        // selection to the two-finger centroid.
        XCTAssertEqual(
            g.update(state: .changed, touches: 2, location: CGPoint(x: 50, y: 50), requireSingleTouch: true, mouseCaptured: true),
            .ignore
        )
        // Pinch cancels longPress with 0 touches and location (0, 0).
        XCTAssertEqual(
            g.update(state: .cancelled, touches: 0, location: .zero, requireSingleTouch: true, mouseCaptured: true),
            .cancel(shift: true)
        )
        XCTAssertFalse(g.active)
        // Duplicate cancel/end after inactive is ignored.
        XCTAssertEqual(
            g.update(state: .cancelled, touches: 0, location: .zero, requireSingleTouch: true, mouseCaptured: true),
            .ignore
        )
    }

    @MainActor func testShiftModifierSnapshotStaysConsistentAcrossMouseCaptureChange() {
        var g = SelectionGestureState()
        let p1 = CGPoint(x: 100, y: 200)
        let p2 = CGPoint(x: 150, y: 260)

        XCTAssertEqual(
            g.update(state: .began, touches: 1, location: p1, requireSingleTouch: false, mouseCaptured: true),
            .begin(p1, shift: true)
        )
        // Even if the TUI disables mouse reporting mid-drag, move and release
        // keep the same Shift modifier as the press.
        XCTAssertEqual(
            g.update(state: .changed, touches: 1, location: p2, requireSingleTouch: false, mouseCaptured: false),
            .move(p2, shift: true)
        )
        XCTAssertEqual(
            g.update(state: .ended, touches: 1, location: p2, requireSingleTouch: false, mouseCaptured: false),
            .end(fallback: p2, shift: true)
        )
    }

    @MainActor func testBeganWithZeroTouchesIsIgnored() {
        var g = SelectionGestureState()
        XCTAssertEqual(
            g.update(state: .began, touches: 0, location: .zero, requireSingleTouch: true, mouseCaptured: false),
            .ignore
        )
        XCTAssertFalse(g.active)
    }
}
