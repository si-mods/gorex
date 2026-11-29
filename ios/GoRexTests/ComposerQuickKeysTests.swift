import Foundation
import XCTest

/// Unit tests for `ComposerQuickKey` default order (`Enter` rightmost before
/// `✕`), `Group` coverage, `UserDefaults` encoding/decoding, deduplication,
/// and pure-icon assets.
nonisolated final class ComposerQuickKeysTests: XCTestCase {
    @MainActor func testDefaultOrderPlacesEnterLast() {
        XCTAssertEqual(ComposerQuickKey.defaultKeys, [.esc, .tab, .delete, .stick, .more, .enter])
        XCTAssertEqual(ComposerQuickKey.decode(nil), [.esc, .tab, .delete, .stick, .more, .enter])
        XCTAssertEqual(ComposerQuickKey.decode(""), [.esc, .tab, .delete, .stick, .more, .enter])
        XCTAssertEqual(ComposerQuickKey.decode("unknown,invalid"), [.esc, .tab, .delete, .stick, .more, .enter])
    }

    @MainActor func testDecodePreservesCustomOrderAndDeduplicates() {
        let decoded = ComposerQuickKey.decode("ctrl_c, shift_tab, page_up, enter, ctrl_c, bogus, esc")
        XCTAssertEqual(decoded, [.ctrlC, .shiftTab, .pageUp, .enter, .esc])
        XCTAssertEqual(ComposerQuickKey.encode(decoded), "ctrl_c,shift_tab,page_up,enter,esc")
        XCTAssertEqual(ComposerQuickKey.encode([]), ComposerQuickKey.defaultRaw)
    }

    @MainActor func testGroupsCoverAllCasesWithoutDuplicates() {
        let grouped = ComposerQuickKey.Group.allCases.flatMap(\.keys)
        XCTAssertEqual(grouped.count, ComposerQuickKey.allCases.count)
        XCTAssertEqual(Set(grouped), Set(ComposerQuickKey.allCases))
    }

    @MainActor func testEveryQuickKeyProvidesPureIcon() {
        for key in ComposerQuickKey.allCases {
            XCTAssertNotNil(key.icon(), "Missing icon for \(key.rawValue)")
        }
    }
}
