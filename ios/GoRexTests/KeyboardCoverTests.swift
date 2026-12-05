import CoreGraphics
import XCTest

/// Unit tests for `KeyboardCover.dockedOverlap` so docked bottom
/// keyboards slide the terminal while floating or undocked iPad keyboards
/// never shove the terminal off the top of the screen.
nonisolated final class KeyboardCoverTests: XCTestCase {
    @MainActor func testDockedBottomKeyboardCoversHost() {
        let screen = CGRect(x: 0, y: 0, width: 1024, height: 768)
        let docked = CGRect(x: 0, y: 500, width: 1024, height: 268)
        XCTAssertEqual(
            KeyboardCover.dockedOverlap(end: docked, screen: screen, convertedMinY: 500, hostMaxY: 768),
            268
        )
    }

    @MainActor func testFloatingKeyboardInMiddleReturnsZero() {
        let screen = CGRect(x: 0, y: 0, width: 1024, height: 768)
        let floating = CGRect(x: 570, y: 310, width: 320, height: 270)
        XCTAssertEqual(
            KeyboardCover.dockedOverlap(end: floating, screen: screen, convertedMinY: 310, hostMaxY: 768),
            0
        )
    }

    @MainActor func testFloatingKeyboardAtBottomEdgeReturnsZero() {
        let screen = CGRect(x: 0, y: 0, width: 1024, height: 768)
        let floatingBottom = CGRect(x: 570, y: 498, width: 320, height: 270)
        XCTAssertEqual(
            KeyboardCover.dockedOverlap(end: floatingBottom, screen: screen, convertedMinY: 498, hostMaxY: 768),
            0
        )
    }

    @MainActor func testUndockedSplitKeyboardReturnsZero() {
        let screen = CGRect(x: 0, y: 0, width: 1024, height: 768)
        let undocked = CGRect(x: 0, y: 300, width: 1024, height: 268)
        XCTAssertEqual(
            KeyboardCover.dockedOverlap(end: undocked, screen: screen, convertedMinY: 300, hostMaxY: 768),
            0
        )
    }

    @MainActor func testDismissedKeyboardReturnsZero() {
        let screen = CGRect(x: 0, y: 0, width: 1024, height: 768)
        let dismissed = CGRect(x: 0, y: 768, width: 1024, height: 268)
        XCTAssertEqual(
            KeyboardCover.dockedOverlap(end: dismissed, screen: screen, convertedMinY: 768, hostMaxY: 768),
            0
        )
        XCTAssertEqual(
            KeyboardCover.dockedOverlap(end: dismissed, screen: screen, convertedMinY: 768, hostMaxY: 768, extraAboveKeyboard: 56),
            0
        )
    }

    @MainActor func testDockedKeyboardWithExternalComposerCoversHost() {
        let screen = CGRect(x: 0, y: 0, width: 1180, height: 820)
        let docked = CGRect(x: 0, y: 500, width: 1180, height: 320)
        // Tiled pane host ends at y = 730 (above resting ComposerBar); docked keyboard top is at 500
        // and external ComposerBar (56 pt) sits above it at y = 444 -> overlap is 730 - 444 = 286.
        XCTAssertEqual(
            KeyboardCover.dockedOverlap(end: docked, screen: screen, convertedMinY: 420, hostMaxY: 650, extraAboveKeyboard: 56),
            286
        )
        // Top-half split pane ending above ComposerBar (hostMaxY = 316, composer top at 364) stays at 0.
        XCTAssertEqual(
            KeyboardCover.dockedOverlap(end: docked, screen: screen, convertedMinY: 420, hostMaxY: 316, extraAboveKeyboard: 56),
            0
        )
        // Floating iPad keyboard with external composer still returns 0.
        let floating = CGRect(x: 570, y: 310, width: 320, height: 270)
        XCTAssertEqual(
            KeyboardCover.dockedOverlap(end: floating, screen: screen, convertedMinY: 230, hostMaxY: 650, extraAboveKeyboard: 56),
            0
        )
    }

    @MainActor func testShouldBecomeFirstResponderOnTap() {
        XCTAssertFalse(
            KeyboardCover.shouldBecomeFirstResponderOnTap(isPad: true, hasHardwareKeyboard: false),
            "Tapping the terminal view on iPad without a hardware keyboard must not auto-raise the software keyboard"
        )
        XCTAssertTrue(
            KeyboardCover.shouldBecomeFirstResponderOnTap(isPad: true, hasHardwareKeyboard: true),
            "Tapping the terminal view on iPad with a hardware keyboard should claim focus"
        )
        XCTAssertTrue(
            KeyboardCover.shouldBecomeFirstResponderOnTap(isPad: false, hasHardwareKeyboard: false),
            "Tapping the terminal view on iPhone should still raise the keyboard"
        )
        XCTAssertTrue(
            KeyboardCover.shouldBecomeFirstResponderOnTap(isPad: false, hasHardwareKeyboard: true),
            "Tapping the terminal view on iPhone with a hardware keyboard should claim focus"
        )
    }
}
