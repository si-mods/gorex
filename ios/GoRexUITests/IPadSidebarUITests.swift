import XCTest

/// Verifies the three-state Safari-style vertical sidebar (expanded, compact rail, hidden)
/// and tiled multiplexer layout on iPad and unfolded iPhone Duo, capturing screenshots when
/// `GOREX_SHOT_DIR` is set (docs/IOS-040-ipad-vertical-sidebar.md, docs/IOS-041-ipad-multiplexer.md).
final class IPadSidebarUITests: XCTestCase {
    @MainActor
    func testThreeStateVerticalSidebar() throws {
        let app = XCUIApplication()
        if let scheme = ProcessInfo.processInfo.environment["GOREX_TEST_SCHEME"], !scheme.isEmpty {
            app.launchArguments += ["-scheme", scheme]
        }

        if ProcessInfo.processInfo.environment["GOREX_TEST_ORIENTATION"] == "portrait" {
            XCUIDevice.shared.orientation = .portrait
        } else {
            XCUIDevice.shared.orientation = .landscapeLeft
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

        // Skip on compact phones (regular iPhone or folded iPhone Duo).
        let collapseButton = app.buttons["ipad-sidebar-collapse"]
        let hideButton = app.buttons["ipad-sidebar-hide"]
        if !collapseButton.waitForExistence(timeout: 5) && !hideButton.exists {
            throw XCTSkip("Vertical sidebar is only active on regular×regular screens (iPad and unfolded iPhone Duo)")
        }

        let demo = app.buttons.matching(NSPredicate(format: "label CONTAINS 'Try Demo'")).firstMatch
        if demo.waitForExistence(timeout: 6) {
            demo.tap()
        }

        // Ensure the Default space is selected (an earlier test run on the runner may have left another space chosen).
        let spaceButton = app.buttons["Space"]
        if spaceButton.waitForExistence(timeout: 4),
           let val = spaceButton.value as? String, val != "Default" {
            spaceButton.tap()
            let defaultSpace = app.buttons.matching(NSPredicate(format: "label CONTAINS 'Default'")).firstMatch
            if defaultSpace.waitForExistence(timeout: 5) {
                defaultSpace.tap()
            }
        }

        // Ensure the GoRex project is expanded so its tabs are visible in both expanded and rail modes.
        let gorexProject = app.buttons.matching(NSPredicate(format: "label CONTAINS 'GoRex'")).firstMatch
        let claudeRow = app.buttons.matching(NSPredicate(format: "label CONTAINS 'Claude Code'")).firstMatch
        if !claudeRow.waitForExistence(timeout: 4), gorexProject.waitForExistence(timeout: 6) {
            gorexProject.tap()
        }
        XCTAssertTrue(claudeRow.waitForExistence(timeout: 15), "Expected Claude Code tab in expanded sidebar")
        claudeRow.tap()

        XCTAssertTrue(collapseButton.waitForExistence(timeout: 10))
        XCTAssertTrue(hideButton.exists)
        attachAndSave("duo-or-ipad-expanded")

        // Open the header's `⋯` window/session menu (beside the title pill) and screenshot it.
        let windowMenu = app.buttons["ipad-window-menu"]
        XCTAssertTrue(windowMenu.waitForExistence(timeout: 5), "Expected header window menu beside title pill")
        windowMenu.tap()
        XCTAssertTrue(app.buttons["New Tab"].waitForExistence(timeout: 5))
        XCTAssertTrue(app.buttons["Rename Tab"].exists)
        XCTAssertTrue(app.buttons["Close Tab"].exists)
        XCTAssertTrue(app.buttons["Settings"].exists)
        attachAndSave("duo-or-ipad-window-menu")

        // Dismiss menu by tapping the primary pane (or screen center).
        let claudePane = app.descendants(matching: .any)["ipad-tiled-pane-b-claude"]
        if claudePane.waitForExistence(timeout: 3) {
            claudePane.tap()
        } else {
            app.coordinate(withNormalizedOffset: CGVector(dx: 0.7, dy: 0.5)).tap()
        }

        // 2) Collapse to compact icon rail — on both iPad and unfolded Duo (portrait & landscape),
        // the detail width is now >= 480 pt so all 3 panes tile simultaneously.
        collapseButton.tap()
        XCTAssertTrue(expandButton.waitForExistence(timeout: 10))
        let logsPane = app.descendants(matching: .any)["ipad-tiled-pane-b-logs"]
        let gpuPane = app.descendants(matching: .any)["ipad-tiled-pane-b-gpu"]
        XCTAssertTrue(claudePane.waitForExistence(timeout: 10), "Expected primary tiled pane in rail mode")
        XCTAssertTrue(logsPane.waitForExistence(timeout: 10), "Expected top-right tiled pane in rail mode")
        XCTAssertTrue(gpuPane.waitForExistence(timeout: 10), "Expected bottom-right tiled pane in rail mode")
        attachAndSave("duo-or-ipad-rail")

        // Verify per-pane `⋯` action menu and Zoom / Unzoom Pane.
        let claudeMenu = app.buttons["ipad-pane-menu-b-claude"]
        XCTAssertTrue(claudeMenu.waitForExistence(timeout: 5))
        claudeMenu.tap()
        let zoomItem = app.buttons["Zoom Pane"]
        XCTAssertTrue(zoomItem.waitForExistence(timeout: 5))
        XCTAssertTrue(app.buttons["Split Right"].exists)
        XCTAssertTrue(app.buttons["Split Down"].exists)
        attachAndSave("duo-or-ipad-pane-menu")
        zoomItem.tap()

        XCTAssertTrue(claudeMenu.waitForExistence(timeout: 5))
        claudeMenu.tap()
        let unzoomItem = app.buttons["Unzoom Pane"]
        XCTAssertTrue(unzoomItem.waitForExistence(timeout: 5))
        unzoomItem.tap()
        XCTAssertTrue(logsPane.waitForExistence(timeout: 5))

        // 3) Hide sidebar completely for full-width 3-pane canvas.
        XCTAssertTrue(hideButton.waitForExistence(timeout: 5))
        hideButton.tap()
        XCTAssertTrue(showButton.waitForExistence(timeout: 10))
        attachAndSave("duo-or-ipad-hidden")

        // 4) Restore sidebar: must return to last visible state (compact rail).
        showButton.tap()
        XCTAssertTrue(expandButton.waitForExistence(timeout: 10), "Restoring from hidden should return to rail")

        // 5) Expand back to full vertical sidebar.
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
