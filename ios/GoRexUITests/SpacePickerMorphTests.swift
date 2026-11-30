import XCTest

/// Drives the space picker for the screen recording in the PR: open the
/// panel, pick Life, open again and tap beside it to close.
final class SpacePickerMorphTests: XCTestCase {
    func testSpacePanelMorph() throws {
        let app = XCUIApplication()
        // A fresh install raises the notification-permission alert over the
        // launch; decline it so the first screen is reachable.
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
        XCTAssertTrue(demo.waitForExistence(timeout: 30))
        demo.tap()
        let capsule = app.buttons["Space"]
        XCTAssertTrue(capsule.waitForExistence(timeout: 30))
        sleep(3)
        capsule.tap()
        XCTAssertTrue(app.staticTexts["Spaces"].waitForExistence(timeout: 10))
        app.buttons["Life, 1 project"].tap()
        XCTAssertTrue(app.staticTexts["Spaces"].waitForNonExistence(timeout: 10))
        capsule.tap()
        XCTAssertTrue(app.staticTexts["Spaces"].waitForExistence(timeout: 10))
        // Beside the panel: right of its last row, inside the list it
        // covers. A fixed share of the screen lands on the bottom bar on a
        // short screen (466 x 678 pt on the runner's iPhone Duo), which is
        // not the list's and does not close the panel.
        let last = app.buttons["New Space"]
        XCTAssertTrue(last.waitForExistence(timeout: 5))
        app.coordinate(withNormalizedOffset: .zero)
            .withOffset(CGVector(dx: last.frame.maxX + 24, dy: last.frame.midY)).tap()
        XCTAssertTrue(app.staticTexts["Spaces"].waitForNonExistence(timeout: 10))
    }

    func testSidebarSpacePickerShowsCurrentName() throws {
        let app = XCUIApplication()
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
        let capsule = app.buttons["Space"]
        let demo = app.buttons["Try Demo Mode"]
        if !capsule.exists, demo.waitForExistence(timeout: 15) {
            demo.tap()
            if !capsule.waitForExistence(timeout: 5), demo.exists {
                demo.tap()
            }
        }
        XCTAssertTrue(capsule.waitForExistence(timeout: 30))

        // The current space's name must be rendered with positive width, not
        // collapsed to zero inside the sidebar's toolbar item.
        let initial = try XCTUnwrap(capsule.value as? String)
        let initialText = capsule.staticTexts[initial]
        XCTAssertTrue(initialText.waitForExistence(timeout: 5), "Space picker missing label for \(initial)")
        XCTAssertGreaterThan(initialText.frame.width, 20, "Space picker label '\(initial)' collapsed to \(initialText.frame.width) pt")
        let toggle = app.buttons["Hide Sidebar"]
        if toggle.exists {
            XCTAssertLessThan(capsule.frame.maxX, toggle.frame.minX, "Space picker overlaps sidebar toggle")
        }

        // Switch to Life and verify the picker updates and still shows its name.
        capsule.tap()
        XCTAssertTrue(app.staticTexts["Spaces"].waitForExistence(timeout: 10))
        app.buttons["Life, 1 project"].tap()
        XCTAssertTrue(app.staticTexts["Spaces"].waitForNonExistence(timeout: 10))
        XCTAssertEqual(capsule.value as? String, "Life")
        let lifeText = capsule.staticTexts["Life"]
        XCTAssertTrue(lifeText.waitForExistence(timeout: 5), "Space picker missing label for Life")
        XCTAssertGreaterThan(lifeText.frame.width, 15, "Space picker label 'Life' collapsed to \(lifeText.frame.width) pt")
        if toggle.exists {
            XCTAssertLessThan(capsule.frame.maxX, toggle.frame.minX, "Space picker overlaps sidebar toggle after switching")
        }
    }
}
