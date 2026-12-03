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

        // Ensure Default space is selected if an earlier simulator run left another space active.
        let gorexProject = app.buttons["GoRex"]
        let claudeRow = app.buttons.matching(NSPredicate(format: "label CONTAINS 'Claude Code'")).firstMatch
        if !claudeRow.waitForExistence(timeout: 3) && !gorexProject.waitForExistence(timeout: 2) {
            let spacePicker = app.buttons.matching(NSPredicate(format: "label BEGINSWITH 'Space,'")).firstMatch
            if spacePicker.waitForExistence(timeout: 2) {
                spacePicker.tap()
                let defaultSpace = app.buttons["Default"]
                if defaultSpace.waitForExistence(timeout: 3) {
                    defaultSpace.tap()
                }
            }
        }
        if !claudeRow.waitForExistence(timeout: 5), gorexProject.waitForExistence(timeout: 5) {
            gorexProject.tap()
        }
        XCTAssertTrue(claudeRow.waitForExistence(timeout: 15), "Expected Claude Code tab in expanded sidebar")
        claudeRow.tap()

        // Demo Mode's Claude Code window has 3 panes: all 3 should tile simultaneously on iPad.
        let claudePane = app.descendants(matching: .any)["ipad-tiled-pane-b-claude"]
        let logsPane = app.descendants(matching: .any)["ipad-tiled-pane-b-logs"]
        let gpuPane = app.descendants(matching: .any)["ipad-tiled-pane-b-gpu"]
        XCTAssertTrue(claudePane.waitForExistence(timeout: 10), "Expected primary tiled pane")
        XCTAssertTrue(logsPane.waitForExistence(timeout: 10), "Expected top-right tiled pane")
        XCTAssertTrue(gpuPane.waitForExistence(timeout: 10), "Expected bottom-right tiled pane")

        let collapseButton = app.buttons["ipad-sidebar-collapse"]
        let hideButton = app.buttons["ipad-sidebar-hide"]
        XCTAssertTrue(collapseButton.waitForExistence(timeout: 10))
        XCTAssertTrue(hideButton.exists)

        // 1) Expanded sidebar + 3-pane tiled canvas with per-pane `⋯` action buttons.
        let claudeMenu = app.buttons["ipad-pane-menu-b-claude"]
        let logsMenu = app.buttons["ipad-pane-menu-b-logs"]
        XCTAssertTrue(claudeMenu.waitForExistence(timeout: 10), "Expected top-right menu on primary tiled pane")
        XCTAssertTrue(logsMenu.waitForExistence(timeout: 10), "Expected top-right menu on secondary tiled pane")
        attachAndSave("ipad-multiplexer-expanded")

        // Open the header's `⋯` window/session menu (beside the title pill) and screenshot it.
        let windowMenu = app.buttons["ipad-window-menu"]
        XCTAssertTrue(windowMenu.waitForExistence(timeout: 5), "Expected header window menu beside title pill")
        windowMenu.tap()
        XCTAssertTrue(app.buttons["New Tab"].waitForExistence(timeout: 5))
        XCTAssertTrue(app.buttons["Rename Tab"].exists)
        XCTAssertTrue(app.buttons["Close Tab"].exists)
        XCTAssertTrue(app.buttons["Settings"].exists)
        attachAndSave("ipad-window-menu-open")
        // Dismiss menu by tapping the primary pane
        claudePane.tap()

        // Open per-pane `⋯` menu, verify actions, screenshot it, and test Zoom / Unzoom Pane.
        claudeMenu.tap()
        let zoomItem = app.buttons["Zoom Pane"]
        XCTAssertTrue(zoomItem.waitForExistence(timeout: 5), "Expected Zoom Pane in per-pane menu")
        XCTAssertTrue(app.buttons["Split Right"].exists)
        XCTAssertTrue(app.buttons["Split Down"].exists)
        XCTAssertTrue(app.buttons["Close Pane"].exists)
        attachAndSave("ipad-pane-menu-open")
        zoomItem.tap()

        // Unzoom back to 3-pane layout.
        XCTAssertTrue(claudeMenu.waitForExistence(timeout: 5))
        claudeMenu.tap()
        let unzoomItem = app.buttons["Unzoom Pane"]
        XCTAssertTrue(unzoomItem.waitForExistence(timeout: 5))
        unzoomItem.tap()
        XCTAssertTrue(logsPane.waitForExistence(timeout: 5))

        // 2) Collapse to 64 pt compact icon rail while keeping all 3 tiled panes visible.
        collapseButton.tap()
        XCTAssertTrue(expandButton.waitForExistence(timeout: 10))
        XCTAssertTrue(logsPane.exists)
        attachAndSave("ipad-multiplexer-rail")

        // 3) Hide sidebar completely for full-width 3-pane canvas.
        XCTAssertTrue(hideButton.waitForExistence(timeout: 5))
        hideButton.tap()
        XCTAssertTrue(showButton.waitForExistence(timeout: 10))
        attachAndSave("ipad-multiplexer-hidden")

        // 4) Restore sidebar: must return to last visible state (compact rail).
        showButton.tap()
        XCTAssertTrue(expandButton.waitForExistence(timeout: 10), "Restoring from hidden should return to rail")

        // 5) Expand back to full 252 pt vertical sidebar.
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
