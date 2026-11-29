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

    @MainActor func testSlotIndexClampsToTrackBounds() {
        XCTAssertEqual(ComposerQuickKey.slotIndex(at: -20, slotWidth: 48, count: 6), 0)
        XCTAssertEqual(ComposerQuickKey.slotIndex(at: 0, slotWidth: 48, count: 6), 0)
        XCTAssertEqual(ComposerQuickKey.slotIndex(at: 47.9, slotWidth: 48, count: 6), 0)
        XCTAssertEqual(ComposerQuickKey.slotIndex(at: 48, slotWidth: 48, count: 6), 1)
        XCTAssertEqual(ComposerQuickKey.slotIndex(at: 260, slotWidth: 48, count: 6), 5)
        XCTAssertEqual(ComposerQuickKey.slotIndex(at: 999, slotWidth: 48, count: 6), 5)
        XCTAssertEqual(ComposerQuickKey.slotIndex(at: 25, slotWidth: 48, count: 1), 0)
        XCTAssertEqual(ComposerQuickKey.slotIndex(at: 25, slotWidth: 0, count: 6), 0)
    }

    @MainActor func testMovedReordersAndGuardsNoOps() {
        let base: [ComposerQuickKey] = [.esc, .tab, .delete, .enter]
        XCTAssertEqual(
            ComposerQuickKey.moved(.enter, to: 0, in: base),
            [.enter, .esc, .tab, .delete]
        )
        XCTAssertEqual(
            ComposerQuickKey.moved(.esc, to: 99, in: base),
            [.tab, .delete, .enter, .esc]
        )
        XCTAssertEqual(
            ComposerQuickKey.moved(.tab, to: 2, in: base),
            [.esc, .delete, .tab, .enter]
        )
        XCTAssertNil(ComposerQuickKey.moved(.tab, to: 1, in: base))
        XCTAssertNil(ComposerQuickKey.moved(.ctrlC, to: 0, in: base))
        XCTAssertNil(ComposerQuickKey.moved(.esc, to: 0, in: [.esc]))
    }
}
