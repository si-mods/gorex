import CoreGraphics
import XCTest

/// Unit tests for `TerminalView.dockedKeyboardCover` so docked bottom
/// keyboards slide the terminal while floating or undocked iPad keyboards
/// never shove the terminal off the top of the screen.
nonisolated final class KeyboardCoverTests: XCTestCase {
    @MainActor func testDockedBottomKeyboardCoversHost() {
        let screen = CGRect(x: 0, y: 0, width: 1024, height: 768)
        let docked = CGRect(x: 0, y: 500, width: 1024, height: 268)
        XCTAssertEqual(
            TerminalView.dockedKeyboardCover(end: docked, screen: screen, convertedMinY: 500, hostMaxY: 768),
            268
        )
    }

    @MainActor func testFloatingKeyboardInMiddleReturnsZero() {
        let screen = CGRect(x: 0, y: 0, width: 1024, height: 768)
        let floating = CGRect(x: 570, y: 310, width: 320, height: 270)
        XCTAssertEqual(
            TerminalView.dockedKeyboardCover(end: floating, screen: screen, convertedMinY: 310, hostMaxY: 768),
            0
        )
    }

    @MainActor func testFloatingKeyboardAtBottomEdgeReturnsZero() {
        let screen = CGRect(x: 0, y: 0, width: 1024, height: 768)
        let floatingBottom = CGRect(x: 570, y: 498, width: 320, height: 270)
        XCTAssertEqual(
            TerminalView.dockedKeyboardCover(end: floatingBottom, screen: screen, convertedMinY: 498, hostMaxY: 768),
            0
        )
    }

    @MainActor func testUndockedSplitKeyboardReturnsZero() {
        let screen = CGRect(x: 0, y: 0, width: 1024, height: 768)
        let undocked = CGRect(x: 0, y: 300, width: 1024, height: 268)
        XCTAssertEqual(
            TerminalView.dockedKeyboardCover(end: undocked, screen: screen, convertedMinY: 300, hostMaxY: 768),
            0
        )
    }

    @MainActor func testDismissedKeyboardReturnsZero() {
        let screen = CGRect(x: 0, y: 0, width: 1024, height: 768)
        let dismissed = CGRect(x: 0, y: 768, width: 1024, height: 268)
        XCTAssertEqual(
            TerminalView.dockedKeyboardCover(end: dismissed, screen: screen, convertedMinY: 768, hostMaxY: 768),
            0
        )
    }
}
