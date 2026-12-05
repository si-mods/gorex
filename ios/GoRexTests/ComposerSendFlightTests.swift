import UIKit
import XCTest

/// Unit tests for `ComposerSendFlight.Plan` geometry, distance-adaptive timing,
/// terminal-slide compensation, scrolled-up / off-screen cursor clamping, and
/// scale bounds (`docs/IOS-050-composer-send-flight.md`).
nonisolated final class ComposerSendFlightTests: XCTestCase {
    private let visible = CGRect(x: 0, y: 96, width: 393, height: 420)
    private let source = CGRect(x: 54, y: 540, width: 240, height: 22)

    @MainActor func testBlankOrDegenerateInputsReturnNil() {
        XCTAssertNil(ComposerSendFlight.plan(
            text: "   \n\t  ",
            fittedTextSize: CGSize(width: 40, height: 20),
            fontLineHeight: 20,
            sourceTextRect: source,
            cursorRect: CGRect(x: 20, y: 300, width: 9, height: 18),
            terminalVisibleRect: visible,
            slideDeltaY: 0,
            cellHeight: 18,
            scrolledUp: false
        ))
        XCTAssertNil(ComposerSendFlight.plan(
            text: "ls -la",
            fittedTextSize: CGSize(width: 40, height: 20),
            fontLineHeight: 20,
            sourceTextRect: .zero,
            cursorRect: CGRect(x: 20, y: 300, width: 9, height: 18),
            terminalVisibleRect: visible,
            slideDeltaY: 0,
            cellHeight: 18,
            scrolledUp: false
        ))
        XCTAssertNil(ComposerSendFlight.plan(
            text: "ls -la",
            fittedTextSize: CGSize(width: 40, height: 20),
            fontLineHeight: 20,
            sourceTextRect: source,
            cursorRect: CGRect(x: 20, y: 300, width: 9, height: 18),
            terminalVisibleRect: .zero,
            slideDeltaY: 0,
            cellHeight: 18,
            scrolledUp: false
        ))
    }

    @MainActor func testFrameZeroLabelOriginMatchesSourceTextRect() throws {
        let plan = try XCTUnwrap(ComposerSendFlight.plan(
            text: "  git status  \n",
            fittedTextSize: CGSize(width: 82, height: 20),
            fontLineHeight: 20,
            sourceTextRect: source,
            cursorRect: CGRect(x: 28, y: 320, width: 9, height: 17),
            terminalVisibleRect: visible,
            slideDeltaY: 0,
            cellHeight: 17,
            scrolledUp: false
        ))

        XCTAssertEqual(plan.text, "git status")
        // Pure-text label sits at the exact source text origin so frame 0 has no flash.
        XCTAssertEqual(plan.sourceFrame.minX, source.minX, accuracy: 0.01)
        XCTAssertEqual(plan.sourceFrame.minY, source.minY, accuracy: 0.01)
        XCTAssertEqual(plan.sourceFrame.width, 82, accuracy: 0.01)
        XCTAssertEqual(plan.scale, 17.0 / 20.0, accuracy: 0.001)
        XCTAssertGreaterThanOrEqual(plan.duration, ComposerSendFlight.minDuration)
        XCTAssertLessThanOrEqual(plan.duration, ComposerSendFlight.maxDuration)
        XCTAssertGreaterThanOrEqual(plan.insertDelay, 0.11)
        XCTAssertLessThanOrEqual(plan.insertDelay, 0.16)
    }

    @MainActor func testDurationScalesWithTravelDistance() throws {
        let near = try XCTUnwrap(ComposerSendFlight.plan(
            text: "pwd",
            fittedTextSize: CGSize(width: 30, height: 20),
            fontLineHeight: 20,
            sourceTextRect: source,
            cursorRect: CGRect(x: 54, y: 480, width: 9, height: 17),
            terminalVisibleRect: visible,
            slideDeltaY: 0,
            cellHeight: 17,
            scrolledUp: false
        ))
        let far = try XCTUnwrap(ComposerSendFlight.plan(
            text: "pwd",
            fittedTextSize: CGSize(width: 30, height: 20),
            fontLineHeight: 20,
            sourceTextRect: source,
            cursorRect: CGRect(x: 20, y: 110, width: 9, height: 17),
            terminalVisibleRect: visible,
            slideDeltaY: 0,
            cellHeight: 17,
            scrolledUp: false
        ))

        XCTAssertGreaterThan(far.duration, near.duration)
        XCTAssertLessThanOrEqual(far.duration, ComposerSendFlight.maxDuration)
    }

    @MainActor func testSlideDeltaYCompensatesForMultiLineCollapse() throws {
        let base = try XCTUnwrap(ComposerSendFlight.plan(
            text: "run tests",
            fittedTextSize: CGSize(width: 70, height: 20),
            fontLineHeight: 20,
            sourceTextRect: source,
            cursorRect: CGRect(x: 28, y: 260, width: 9, height: 17),
            terminalVisibleRect: visible,
            slideDeltaY: 0,
            cellHeight: 17,
            scrolledUp: false
        ))
        let shifted = try XCTUnwrap(ComposerSendFlight.plan(
            text: "run tests",
            fittedTextSize: CGSize(width: 70, height: 20),
            fontLineHeight: 20,
            sourceTextRect: source,
            cursorRect: CGRect(x: 28, y: 260, width: 9, height: 17),
            terminalVisibleRect: visible,
            slideDeltaY: 64,
            cellHeight: 17,
            scrolledUp: false
        ))

        XCTAssertEqual(shifted.targetCenter.y - base.targetCenter.y, 64, accuracy: 0.01)
        XCTAssertEqual(shifted.targetCenter.x, base.targetCenter.x, accuracy: 0.01)
    }

    @MainActor func testScrolledUpAndOffscreenCursorClampInsideViewport() throws {
        let scrolled = try XCTUnwrap(ComposerSendFlight.plan(
            text: "echo hi",
            fittedTextSize: CGSize(width: 60, height: 20),
            fontLineHeight: 20,
            sourceTextRect: source,
            cursorRect: CGRect(x: 200, y: 900, width: 9, height: 17),
            terminalVisibleRect: visible,
            slideDeltaY: 0,
            cellHeight: 17,
            scrolledUp: true
        ))
        let scaledH = scrolled.sourceFrame.height * scrolled.scale
        let scaledW = scrolled.sourceFrame.width * scrolled.scale
        XCTAssertEqual(
            scrolled.targetCenter.y + scaledH / 2,
            visible.maxY - ComposerSendFlight.visibleInsetY,
            accuracy: 0.01
        )
        XCTAssertEqual(
            scrolled.targetCenter.x - scaledW / 2,
            visible.minX + ComposerSendFlight.visibleInsetX,
            accuracy: 0.01
        )

        let offscreen = try XCTUnwrap(ComposerSendFlight.plan(
            text: "echo hi",
            fittedTextSize: CGSize(width: 60, height: 20),
            fontLineHeight: 20,
            sourceTextRect: source,
            cursorRect: CGRect(x: 600, y: -120, width: 9, height: 17),
            terminalVisibleRect: visible,
            slideDeltaY: 0,
            cellHeight: 17,
            scrolledUp: false
        ))
        XCTAssertGreaterThanOrEqual(offscreen.targetCenter.y - scaledH / 2, visible.minY + ComposerSendFlight.visibleInsetY - 0.01)
        XCTAssertLessThanOrEqual(offscreen.targetCenter.x + scaledW / 2, visible.maxX - ComposerSendFlight.visibleInsetX + 0.01)
    }

    @MainActor func testScaleClampsToBoundsAndDefaultsWhenCellHeightMissing() throws {
        let tinyCell = try XCTUnwrap(ComposerSendFlight.plan(
            text: "pwd",
            fittedTextSize: CGSize(width: 30, height: 20),
            fontLineHeight: 20,
            sourceTextRect: source,
            cursorRect: CGRect(x: 20, y: 300, width: 8, height: 8),
            terminalVisibleRect: visible,
            slideDeltaY: 0,
            cellHeight: 8,
            scrolledUp: false
        ))
        XCTAssertEqual(tinyCell.scale, ComposerSendFlight.minScale, accuracy: 0.001)

        let hugeCell = try XCTUnwrap(ComposerSendFlight.plan(
            text: "pwd",
            fittedTextSize: CGSize(width: 30, height: 20),
            fontLineHeight: 20,
            sourceTextRect: source,
            cursorRect: CGRect(x: 20, y: 300, width: 20, height: 32),
            terminalVisibleRect: visible,
            slideDeltaY: 0,
            cellHeight: 32,
            scrolledUp: false
        ))
        XCTAssertEqual(hugeCell.scale, ComposerSendFlight.maxScale, accuracy: 0.001)

        let zeroCell = try XCTUnwrap(ComposerSendFlight.plan(
            text: "pwd",
            fittedTextSize: CGSize(width: 30, height: 20),
            fontLineHeight: 20,
            sourceTextRect: source,
            cursorRect: CGRect(x: 20, y: 300, width: 9, height: 18),
            terminalVisibleRect: visible,
            slideDeltaY: 0,
            cellHeight: 0,
            scrolledUp: false
        ))
        XCTAssertEqual(zeroCell.scale, ComposerSendFlight.defaultScale, accuracy: 0.001)
    }

    @MainActor func testDefaultSettingIsOffAndReflectsUserDefaults() {
        let key = ComposerSendFlight.enabledKey
        let prev = UserDefaults.standard.object(forKey: key)
        defer {
            if let prev {
                UserDefaults.standard.set(prev, forKey: key)
            } else {
                UserDefaults.standard.removeObject(forKey: key)
            }
        }

        UserDefaults.standard.removeObject(forKey: key)
        XCTAssertFalse(ComposerSendFlight.isEnabled)

        UserDefaults.standard.set(true, forKey: key)
        XCTAssertTrue(ComposerSendFlight.isEnabled)

        UserDefaults.standard.set(false, forKey: key)
        XCTAssertFalse(ComposerSendFlight.isEnabled)
    }
}
