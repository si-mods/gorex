import XCTest

/// Verifies the three-state Safari-style iPad vertical sidebar (expanded, compact rail, hidden)
/// and captures screenshots when `GOREX_SHOT_DIR` is set (docs/IOS-040-ipad-vertical-sidebar.md).
final class IPadSidebarUITests: XCTestCase {
    @MainActor
    func testThreeStateVerticalSidebar() throws {
        guard UIDevice.current.userInterfaceIdiom == .pad else {
            throw XCTSkip("Vertical sidebar is iPad-only")
        }

        XCUIDevice.shared.orientation = .landscapeLeft

        let app = XCUIApplication()
        if let scheme = ProcessInfo.processInfo.environment["GOREX_TEST_SCHEME"], !scheme.isEmpty {
            app.launchArguments += ["-scheme", scheme]
        }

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
        if notifAlert.waitForExistence(timeout: 3) {
            for b in ["Don’t Allow", "Don't Allow", "Allow"] where notifAlert.buttons[b].exists {
                notifAlert.buttons[b].tap()
                break
            }
        }

        // Normalize starting state through the UI so existing simulator defaults never break the test.
        let showButton = app.buttons["ipad-sidebar-show"]
        if showButton.waitForExistence(timeout: 2) {
            showButton.tap()
        }
        let expandButton = app.buttons["ipad-sidebar-expand"]
        if expandButton.waitForExistence(timeout: 2) {
            expandButton.tap()
        }

        let demo = app.buttons["Try Demo Mode"]
        if demo.waitForExistence(timeout: 6) {
            demo.tap()
        }

        // Ensure the GoRex project is expanded so its tabs are visible in both expanded and rail modes.
        let gorexProject = app.buttons["GoRex"]
        let claudeRow = app.buttons.matching(NSPredicate(format: "label CONTAINS 'Claude Code'")).firstMatch
        if !claudeRow.waitForExistence(timeout: 5), gorexProject.waitForExistence(timeout: 5) {
            gorexProject.tap()
        }
        XCTAssertTrue(claudeRow.waitForExistence(timeout: 15), "Expected Claude Code tab in expanded sidebar")
        claudeRow.tap()

        let collapseButton = app.buttons["ipad-sidebar-collapse"]
        let hideButton = app.buttons["ipad-sidebar-hide"]
        XCTAssertTrue(collapseButton.waitForExistence(timeout: 10))
        XCTAssertTrue(hideButton.exists)

        // Let the terminal settle for a crisp screenshot.
        sleep(2)
        attachAndSave("ipad-sidebar-expanded")

        // 1) Collapse to 64 pt compact icon rail.
        collapseButton.tap()
        XCTAssertTrue(expandButton.waitForExistence(timeout: 10))
        sleep(1)
        attachAndSave("ipad-sidebar-rail")

        // Switch tabs directly from the compact icon rail.
        let dashboardRail = app.buttons.matching(NSPredicate(format: "label CONTAINS 'Dashboard'")).firstMatch
        if dashboardRail.waitForExistence(timeout: 5) {
            dashboardRail.tap()
            sleep(1)
            attachAndSave("ipad-sidebar-rail-switched")
        }

        // 2) Hide sidebar completely from the rail.
        XCTAssertTrue(hideButton.waitForExistence(timeout: 5))
        hideButton.tap()
        XCTAssertTrue(showButton.waitForExistence(timeout: 10))
        sleep(1)
        attachAndSave("ipad-sidebar-hidden")

        // 3) Restore sidebar: must return to last visible state (compact rail).
        showButton.tap()
        XCTAssertTrue(expandButton.waitForExistence(timeout: 10), "Restoring from hidden should return to rail")

        // 4) Expand back to full 252 pt vertical sidebar.
        expandButton.tap()
        XCTAssertTrue(collapseButton.waitForExistence(timeout: 10))
    }

    @MainActor
    private func attachAndSave(_ name: String) {
        let screenshot = XCUIScreen.main.screenshot()
        let attachment = XCTAttachment(screenshot: screenshot)
        attachment.name = name
        attachment.lifetime = .keepAlways
        add(attachment)

        if let dir = ProcessInfo.processInfo.environment["GOREX_SHOT_DIR"], !dir.isEmpty {
            let prefix = ProcessInfo.processInfo.environment["GOREX_SHOT_PREFIX"] ?? ""
            let filename = prefix.isEmpty ? "\(name).png" : "\(prefix)-\(name).png"
            let url = URL(fileURLWithPath: dir).appendingPathComponent(filename)
            try? screenshot.pngRepresentation.write(to: url)
        }
    }
}
