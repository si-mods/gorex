import XCTest

nonisolated final class GlassPanelRimTests: XCTestCase {
    @MainActor func testFocusedTiledPaneHasStrongerRimAndFullContentOpacity() {
        let focusedDark = GlassPanelRimSpec.resolve(role: .tiledPane(focused: true), isDark: true)
        let unfocusedDark = GlassPanelRimSpec.resolve(role: .tiledPane(focused: false), isDark: true)

        XCTAssertEqual(focusedDark.contentOpacity, 1.0, accuracy: 0.001)
        XCTAssertLessThan(unfocusedDark.contentOpacity, 1.0)
        XCTAssertGreaterThan(unfocusedDark.contentOpacity, 0.7)

        XCTAssertGreaterThan(focusedDark.outerRimOpacity, unfocusedDark.outerRimOpacity)
        XCTAssertGreaterThan(focusedDark.innerTopOpacity, unfocusedDark.innerTopOpacity)
        XCTAssertGreaterThan(focusedDark.bevelGlowOpacity, unfocusedDark.bevelGlowOpacity)
        XCTAssertGreaterThan(focusedDark.shadowOpacity, unfocusedDark.shadowOpacity)
        XCTAssertTrue(focusedDark.innerUsesPlusLighter)
        XCTAssertFalse(focusedDark.outerUsesPlusDarker)
    }

    @MainActor func testLightModeUsesPlusDarkerOuterRimAndTopBiasedInnerGradient() {
        for role in [GlassPanelRole.tiledPane(focused: true), .sidebarPanel, .card(active: false)] {
            let spec = GlassPanelRimSpec.resolve(role: role, isDark: false)
            XCTAssertTrue(spec.outerUsesPlusDarker)
            XCTAssertFalse(spec.innerUsesPlusLighter)
            XCTAssertGreaterThan(spec.innerTopOpacity, spec.innerUpperMidOpacity)
            XCTAssertGreaterThan(spec.innerUpperMidOpacity, spec.innerLowerMidOpacity)
            XCTAssertGreaterThan(spec.innerBottomOpacity, spec.innerLowerMidOpacity)
        }
    }

    @MainActor func testReduceTransparencyDisablesBevelGlowAndPlusLighter() {
        let darkPane = GlassPanelRimSpec.resolve(
            role: .tiledPane(focused: true),
            isDark: true,
            reduceTransparency: true
        )
        let sidebar = GlassPanelRimSpec.resolve(
            role: .sidebarPanel,
            isDark: false,
            reduceTransparency: true
        )
        let card = GlassPanelRimSpec.resolve(
            role: .card(active: true),
            isDark: true,
            reduceTransparency: true
        )

        XCTAssertEqual(darkPane.bevelGlowOpacity, 0)
        XCTAssertFalse(darkPane.innerUsesPlusLighter)
        XCTAssertEqual(sidebar.bevelGlowOpacity, 0)
        XCTAssertEqual(card.bevelGlowOpacity, 0)
    }

    @MainActor func testIncreaseContrastWidensAndStrengthensRims() {
        let normalLight = GlassPanelRimSpec.resolve(role: .tiledPane(focused: true), isDark: false)
        let highLight = GlassPanelRimSpec.resolve(
            role: .tiledPane(focused: true),
            isDark: false,
            increaseContrast: true
        )

        XCTAssertGreaterThan(highLight.outerRimWidth, normalLight.outerRimWidth)
        XCTAssertGreaterThan(highLight.innerRimWidth, normalLight.innerRimWidth)
        XCTAssertGreaterThan(highLight.outerRimOpacity, normalLight.outerRimOpacity)
        XCTAssertFalse(highLight.outerUsesPlusDarker)

        let normalCard = GlassPanelRimSpec.resolve(role: .card(active: false), isDark: true)
        let highCard = GlassPanelRimSpec.resolve(role: .card(active: false), isDark: true, increaseContrast: true)
        XCTAssertGreaterThan(highCard.outerRimOpacity, normalCard.outerRimOpacity)
        XCTAssertGreaterThan(highCard.innerTopOpacity, normalCard.innerTopOpacity)
    }

    @MainActor func testCardsStayFlatWithoutDropShadow() {
        let cardDark = GlassPanelRimSpec.resolve(role: .card(active: true), isDark: true)
        let cardLight = GlassPanelRimSpec.resolve(role: .card(active: false), isDark: false)
        XCTAssertEqual(cardDark.shadowOpacity, 0)
        XCTAssertEqual(cardLight.shadowOpacity, 0)
        XCTAssertEqual(cardDark.contentOpacity, 1.0)
        XCTAssertEqual(cardLight.contentOpacity, 1.0)
    }
}
