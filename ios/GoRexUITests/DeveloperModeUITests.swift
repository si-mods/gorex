import XCTest

/// Verifies the Developer Mode network diagnostics pill aligns vertically with
/// the top-leading SpacePicker row on iPhone and expands cleanly from the
/// top-trailing corner.
final class DeveloperModeUITests: XCTestCase {
    func testDeveloperModePillAlignsWithSpacePicker() throws {
        let app = XCUIApplication()
        app.launchArguments += ["-developerMode", "YES"]
        addUIInterruptionMonitor(withDescription: "system alerts") { alert in
            for b in ["Don't Allow", "Allow", "OK"] where alert.buttons[b].exists {
                alert.buttons[b].tap()
                return true
            }
            return false
        }
        app.launch()
        let springboard = XCUIApplication(bundleIdentifier: "com.apple.springboard")
        let notifAlert = springboard.alerts.firstMatch
        if notifAlert.waitForExistence(timeout: 5) {
            for b in ["Don’t Allow", "Don't Allow", "Allow"] where notifAlert.buttons[b].exists {
                notifAlert.buttons[b].tap()
                break
            }
        }
        let demo = app.buttons["Try Demo Mode"]
        if demo.waitForExistence(timeout: 10) {
            demo.tap()
        }

        let space = app.buttons["Space"]
        XCTAssertTrue(space.waitForExistence(timeout: 30), "SpacePicker did not appear")
        let pill = app.buttons["developer-mode-pill"]
        XCTAssertTrue(pill.waitForExistence(timeout: 15), "Developer Mode pill did not appear")

        let aligned = expectation(for: NSPredicate { _, _ in
            abs(pill.frame.midY - space.frame.midY) <= 2.0
        }, evaluatedWith: nil)
        wait(for: [aligned], timeout: 5)

        let spaceFrame = space.frame
        let pillFrame = pill.frame
        XCTAssertGreaterThan(pillFrame.minX, spaceFrame.maxX,
                             "Developer Mode pill (\(pillFrame)) should sit to the right of SpacePicker (\(spaceFrame))")
        XCTAssertLessThanOrEqual(abs(pillFrame.midY - spaceFrame.midY), 2.0,
                                 "Developer Mode pill midY (\(pillFrame.midY)) should align with SpacePicker midY (\(spaceFrame.midY))")

        let collapsedShot = XCTAttachment(screenshot: XCUIScreen.main.screenshot())
        collapsedShot.name = "iphone-dev-pill-collapsed"
        collapsedShot.lifetime = .keepAlways
        add(collapsedShot)

        pill.tap()
        let collapse = app.buttons["developer-mode-collapse"]
        XCTAssertTrue(collapse.waitForExistence(timeout: 10), "Developer Mode panel did not expand")

        let expandedShot = XCTAttachment(screenshot: XCUIScreen.main.screenshot())
        expandedShot.name = "iphone-dev-pill-expanded"
        expandedShot.lifetime = .keepAlways
        add(expandedShot)

        collapse.tap()
        XCTAssertTrue(pill.waitForExistence(timeout: 10), "Developer Mode pill did not return after collapse")

        // Opening a terminal on iPhone should not show the Developer Mode pill.
        let tab = app.staticTexts["Shell"]
        if tab.waitForExistence(timeout: 10) {
            tab.tap()
            XCTAssertTrue(pill.waitForNonExistence(timeout: 10),
                          "Developer Mode pill should stay hidden on the iPhone terminal screen")
        }
    }
}
