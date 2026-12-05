import Foundation
import XCTest

/// What a `clipboard.write` perform call accepts, rejects, and replies
/// (docs/MOD-025-client-clipboard.md).
nonisolated final class ClipboardWriteTests: XCTestCase {
    func testValidTextCopiesWhenActive() {
        let text = "hello\n世界"
        XCTAssertEqual(
            ClipboardWrite.decide(text, isActive: true),
            .copy(text: text, bytes: text.utf8.count)
        )
    }

    func testExactLimitCopies() {
        let exact = String(repeating: "a", count: ClipboardWrite.maxBytes)
        XCTAssertEqual(
            ClipboardWrite.decide(exact, isActive: true),
            .copy(text: exact, bytes: ClipboardWrite.maxBytes)
        )
    }

    func testOverLimitFailsWithBadText() {
        let tooLong = String(repeating: "a", count: ClipboardWrite.maxBytes + 1)
        guard case .fail(let failure) = ClipboardWrite.decide(tooLong, isActive: true) else {
            return XCTFail("oversized text must fail")
        }
        XCTAssertEqual(failure.code, "bad_text")
    }

    func testMissingOrEmptyTextFailsWithBadText() {
        for raw in [nil, ""] as [String?] {
            guard case .fail(let failure) = ClipboardWrite.decide(raw, isActive: true) else {
                return XCTFail("empty text must fail")
            }
            XCTAssertEqual(failure.code, "bad_text")
        }
    }

    func testBackgroundFailsFastWithAppInactive() {
        guard case .fail(let failure) = ClipboardWrite.decide("hello", isActive: false) else {
            return XCTFail("inactive app must fail fast")
        }
        XCTAssertEqual(failure.code, "app_inactive")
    }

    func testEventParseAndReplyShape() {
        let call = ClientPerform.from([
            "call_id": "42",
            "action": "clipboard.write",
            "args": ["text": "token-123"],
            "timeout_ms": 15000,
        ])
        XCTAssertEqual(call?.callID, "42")
        XCTAssertEqual(call?.action, "clipboard.write")
        XCTAssertEqual(call?.text, "token-123")
        XCTAssertNil(call?.url)

        let body = ClientReply.copied(bytes: 9).body
        let result = body["result"] as? [String: Any]
        XCTAssertEqual(result?["copied"] as? Bool, true)
        XCTAssertEqual(result?["bytes"] as? Int, 9)
    }

    func testToastMessageIncludesHostNameOrFallsBack() {
        XCTAssertTrue(ClipboardWrite.toastMessage(hostName: "alice-laptop").contains("alice-laptop"))
        XCTAssertFalse(ClipboardWrite.toastMessage(hostName: nil).isEmpty)
        XCTAssertFalse(ClipboardWrite.toastMessage(hostName: "   ").isEmpty)
    }
}
