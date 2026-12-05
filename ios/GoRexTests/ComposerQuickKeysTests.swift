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
        let decoded = ComposerQuickKey.decode("ctrl_c, shift_tab, alt_m, ctrl_enter, space, page_up, enter, ctrl_c, bogus, esc")
        XCTAssertEqual(decoded, [.ctrlC, .shiftTab, .altM, .ctrlEnter, .space, .pageUp, .enter, .esc])
        XCTAssertEqual(ComposerQuickKey.encode(decoded), "ctrl_c,shift_tab,alt_m,ctrl_enter,space,page_up,enter,esc")
        XCTAssertEqual(ComposerQuickKey.encode([]), ComposerQuickKey.defaultRaw)
    }

    @MainActor func testGroupsCoverAllCasesWithoutDuplicates() {
        let grouped = ComposerQuickKey.Group.allCases.flatMap(\.keys)
        XCTAssertEqual(grouped.count, ComposerQuickKey.allCases.count)
        XCTAssertEqual(Set(grouped), Set(ComposerQuickKey.allCases))
        XCTAssertTrue(ComposerQuickKey.Group.primary.keys.contains(.altM))
        XCTAssertTrue(ComposerQuickKey.Group.primary.keys.contains(.ctrlEnter))
        XCTAssertTrue(ComposerQuickKey.Group.editing.keys.contains(.space))
    }

    @MainActor func testEveryQuickKeyProvidesPureIcon() {
        for key in ComposerQuickKey.allCases {
            XCTAssertNotNil(key.icon(), "Missing icon for \(key.rawValue)")
        }
    }

    @MainActor func testAltMKeyEventEncodesOptionM() {
        XCTAssertEqual(
            KeyEvent.typing("m", alt: true),
            [KeyEvent(code: 0x2E, text: "m", mods: .alt, unshifted: "m")]
        )
    }

    @MainActor func testCtrlEnterKeyEventEncodesControlEnter() {
        XCTAssertEqual(
            KeyEvent.named("enter", shift: false, ctrl: true, alt: false),
            KeyEvent(code: 0x24, text: "", mods: .ctrl)
        )
    }

    @MainActor func testCtrlEnterGlyphMatchesRegularSymbolOpticalSize() throws {
        let glyph = try XCTUnwrap(ComposerQuickKey.ctrlEnter.icon())
        let esc = try XCTUnwrap(UIImage(
            systemName: "escape",
            withConfiguration: UIImage.SymbolConfiguration(pointSize: 17, weight: .regular, scale: .large)
        ))
        XCTAssertEqual(glyph.size, CGSize(width: 24, height: 24))
        XCTAssertLessThanOrEqual(abs(glyph.size.width - esc.size.width), 3.0)
        XCTAssertLessThanOrEqual(abs(glyph.size.height - esc.size.height), 3.0)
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

    @MainActor func testStickGlyphMatchesRegularSymbolOpticalSize() throws {
        let stick = try XCTUnwrap(ComposerQuickKey.stick.icon())
        let esc = try XCTUnwrap(UIImage(
            systemName: "escape",
            withConfiguration: UIImage.SymbolConfiguration(pointSize: 17, weight: .regular, scale: .large)
        ))
        XCTAssertEqual(stick.size, CGSize(width: 24, height: 24))
        // `UIButton.Configuration` renders 17 pt regular SF Symbols at `.large`
        // scale (~22 pt for `escape`); keep the 24 pt canvas (21.75 pt ring)
        // closely matched so the circular arrow-stick icon does not look tiny.
        XCTAssertLessThanOrEqual(abs(stick.size.width - esc.size.width), 3.0)
        XCTAssertLessThanOrEqual(abs(stick.size.height - esc.size.height), 3.0)
    }

    @MainActor func testPanProgressTracksAndClampsHorizontalDrag() {
        XCTAssertEqual(ComposerQuickKey.panProgress(translationX: 0, span: 360, startExpanded: false), 0, accuracy: 0.001)
        XCTAssertEqual(ComposerQuickKey.panProgress(translationX: -180, span: 360, startExpanded: false), 0.5, accuracy: 0.001)
        XCTAssertEqual(ComposerQuickKey.panProgress(translationX: -500, span: 360, startExpanded: false), 1, accuracy: 0.001)
        XCTAssertEqual(ComposerQuickKey.panProgress(translationX: 80, span: 360, startExpanded: false), 0, accuracy: 0.001)

        XCTAssertEqual(ComposerQuickKey.panProgress(translationX: 0, span: 360, startExpanded: true), 1, accuracy: 0.001)
        XCTAssertEqual(ComposerQuickKey.panProgress(translationX: 180, span: 360, startExpanded: true), 0.5, accuracy: 0.001)
        XCTAssertEqual(ComposerQuickKey.panProgress(translationX: 500, span: 360, startExpanded: true), 0, accuracy: 0.001)
        XCTAssertEqual(ComposerQuickKey.panProgress(translationX: -80, span: 360, startExpanded: true), 1, accuracy: 0.001)

        // Small/zero span clamps to minimum 120 pt so progress never divides by zero.
        XCTAssertEqual(ComposerQuickKey.panProgress(translationX: -60, span: 0, startExpanded: false), 0.5, accuracy: 0.001)
    }

    @MainActor func testShouldExpandAfterPanHonorsThresholdAndFlickVelocity() {
        // Opening from collapsed: slow drag commits at >= 35%, bounces back below.
        XCTAssertFalse(ComposerQuickKey.shouldExpandAfterPan(progress: 0.25, velocityX: -50, startExpanded: false))
        XCTAssertTrue(ComposerQuickKey.shouldExpandAfterPan(progress: 0.35, velocityX: -50, startExpanded: false))
        // Fast left flick commits even at low progress.
        XCTAssertTrue(ComposerQuickKey.shouldExpandAfterPan(progress: 0.10, velocityX: -320, startExpanded: false))

        // Closing from expanded: slow drag collapses below 65%, stays open at >= 65%.
        XCTAssertTrue(ComposerQuickKey.shouldExpandAfterPan(progress: 0.75, velocityX: 50, startExpanded: true))
        XCTAssertFalse(ComposerQuickKey.shouldExpandAfterPan(progress: 0.60, velocityX: 50, startExpanded: true))
        // Fast right flick collapses even at high progress.
        XCTAssertFalse(ComposerQuickKey.shouldExpandAfterPan(progress: 0.90, velocityX: 320, startExpanded: true))
    }

    @MainActor func testPeekShowsOnceAndRespectsReduceMotion() throws {
        let suite = "ComposerQuickKeysTests.peek.\(UUID().uuidString)"
        let defaults = try XCTUnwrap(UserDefaults(suiteName: suite))
        defer { defaults.removePersistentDomain(forName: suite) }

        XCTAssertTrue(ComposerQuickKey.shouldShowPeek(in: defaults, reduceMotion: false))
        XCTAssertFalse(ComposerQuickKey.shouldShowPeek(in: defaults, reduceMotion: true))

        ComposerQuickKey.markPeekSeen(in: defaults)
        XCTAssertFalse(ComposerQuickKey.shouldShowPeek(in: defaults, reduceMotion: false))
        XCTAssertFalse(ComposerQuickKey.shouldShowPeek(in: defaults, reduceMotion: true))
    }

    @MainActor func testStickPadDirectionUsesSmallerDeadZoneAndDominantAxis() {
        XCTAssertEqual(StickPad.deadZone, 8)
        XCTAssertNil(StickPad.direction(dx: 0, dy: 0))
        XCTAssertNil(StickPad.direction(dx: 8, dy: 0))
        XCTAssertNil(StickPad.direction(dx: 0, dy: -8))
        // Past the 8 pt dead zone (previously 12 pt), all four directions fire immediately.
        XCTAssertEqual(StickPad.direction(dx: 9, dy: 0), "arrow_right")
        XCTAssertEqual(StickPad.direction(dx: -9, dy: 0), "arrow_left")
        XCTAssertEqual(StickPad.direction(dx: 0, dy: 9), "arrow_down")
        XCTAssertEqual(StickPad.direction(dx: 0, dy: -9), "arrow_up")
        // Dominant axis wins on diagonals.
        XCTAssertEqual(StickPad.direction(dx: 10, dy: -9), "arrow_right")
        XCTAssertEqual(StickPad.direction(dx: -9, dy: 10), "arrow_down")
    }
}
