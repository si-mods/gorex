import XCTest

/// Verifies the navigation bar's principal title pill adapts its width to the
/// title text instead of using a fixed 180 pt minimum width, while growing
/// cleanly for wider titles and contracting when switching back to short ones.
final class TitlePillUITests: XCTestCase {
    @MainActor
    func testTitlePillAdaptsToTextLength() throws {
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
        if notifAlert.waitForExistence(timeout: 2) {
            for b in ["Don’t Allow", "Don't Allow", "Allow"] where notifAlert.buttons[b].exists {
                notifAlert.buttons[b].tap()
                break
            }
        }

        // Skip on regular×regular screens (iPad / unfolded iPhone Duo), where the
        // title sits directly on the custom header without a glass capsule.
        if app.buttons["ipad-sidebar-collapse"].waitForExistence(timeout: 2)
            || app.buttons["ipad-sidebar-hide"].exists
            || app.buttons["ipad-sidebar-show"].exists {
            throw XCTSkip("Capsule width check applies to the compact navigation bar")
        }

        // Ensure we start from the Demo host list.
        if app.buttons["terminal-title-pill"].exists {
            app.navigationBars.buttons.element(boundBy: 0).tap()
        }
        if !app.buttons["Shell"].exists {
            let demo = app.buttons["Try Demo Mode"]
            if demo.waitForExistence(timeout: 10) {
                demo.tap()
            }
        }

        // 1. Short title ("Shell") should hug its text tightly, well below the old 180 pt floor.
        let shellRow = app.buttons["Shell"]
        XCTAssertTrue(shellRow.waitForExistence(timeout: 15), "Expected Shell tab in Demo host")
        shellRow.tap()

        let pill = app.buttons["terminal-title-pill"]
        XCTAssertTrue(pill.waitForExistence(timeout: 10), "Expected principal title pill")
        waitForPillLabel(pill, containing: "Shell")

        let shellWidth = pill.frame.width
        saveShot("pill-short-shell")
        XCTAssertLessThan(shellWidth, 145, "Short 'Shell' pill should hug text (got \(shellWidth) pt)")

        // Return to the host list and open the longer "Claude Code" tab.
        app.navigationBars.buttons.element(boundBy: 0).tap()
        let claudeRow = app.buttons.matching(NSPredicate(format: "label CONTAINS 'Claude Code'")).firstMatch
        if !claudeRow.waitForExistence(timeout: 3) {
            let gorexProject = app.buttons.matching(NSPredicate(format: "label CONTAINS 'GoRex'")).firstMatch
            if gorexProject.waitForExistence(timeout: 5) {
                gorexProject.tap()
            }
        }
        XCTAssertTrue(claudeRow.waitForExistence(timeout: 10), "Expected Claude Code tab in Demo host")
        claudeRow.tap()
        XCTAssertTrue(pill.waitForExistence(timeout: 10))
        waitForPillLabel(pill, containing: "Claude Code")

        // 2. Wider title ("Claude Code") should grow well beyond "Shell".
        let claudeWidth = pill.frame.width
        saveShot("pill-claude-code")
        XCTAssertGreaterThan(claudeWidth, shellWidth + 15, "'Claude Code' pill (\(claudeWidth)) should be wider than 'Shell' (\(shellWidth))")

        // 3. Switch to the 3-letter "GPU" pane inside the same window and verify it contracts.
        let gpuPane = app.buttons.matching(NSPredicate(format: "label CONTAINS 'GPU'")).firstMatch
        if gpuPane.waitForExistence(timeout: 5) {
            gpuPane.tap()
            waitForPillLabel(pill, containing: "GPU")
            let gpuWidth = pill.frame.width
            saveShot("pill-short-gpu")
            XCTAssertLessThan(gpuWidth, 130, "Short 'GPU' pill should contract tightly (got \(gpuWidth) pt)")
            XCTAssertLessThan(gpuWidth, claudeWidth - 20, "'GPU' pill (\(gpuWidth)) should be narrower than 'Claude Code' (\(claudeWidth))")

            // Switch back to "Claude Code" and verify the capsule expands back cleanly.
            let claudePane = app.buttons.matching(NSPredicate(format: "label CONTAINS 'Claude Code'")).firstMatch
            if claudePane.waitForExistence(timeout: 5) {
                claudePane.tap()
                waitForPillLabel(pill, containing: "Claude Code")
                let expandedWidth = pill.frame.width
                XCTAssertGreaterThan(expandedWidth, gpuWidth + 20, "Pill should expand back when switching to 'Claude Code' (got \(expandedWidth) vs \(gpuWidth))")
            }
        }

        // 4. Check "Dashboard" (the title that historically truncated when unfixed).
        app.navigationBars.buttons.element(boundBy: 0).tap()
        let dashboardRow = app.buttons.matching(NSPredicate(format: "label CONTAINS 'Dashboard'")).firstMatch
        if dashboardRow.waitForExistence(timeout: 5) {
            dashboardRow.tap()
            XCTAssertTrue(pill.waitForExistence(timeout: 10))
            waitForPillLabel(pill, containing: "Dashboard")
            let dashboardWidth = pill.frame.width
            saveShot("pill-dashboard")
            XCTAssertGreaterThan(dashboardWidth, shellWidth + 10, "'Dashboard' pill (\(dashboardWidth)) should be wider than 'Shell' (\(shellWidth))")
        }
    }

    @MainActor
    private func waitForPillLabel(_ pill: XCUIElement, containing text: String) {
        let pred = NSPredicate(format: "label CONTAINS %@", text)
        let exp = expectation(for: pred, evaluatedWith: pill)
        wait(for: [exp], timeout: 10)
    }

    private func saveShot(_ name: String) {
        let shot = XCUIScreen.main.screenshot()
        let att = XCTAttachment(screenshot: shot)
        att.name = name
        att.lifetime = .keepAlways
        add(att)
        if let dir = ProcessInfo.processInfo.environment["GOREX_SHOT_DIR"], !dir.isEmpty {
            let url = URL(fileURLWithPath: dir).appendingPathComponent("\(name).png")
            try? shot.pngRepresentation.write(to: url)
        }
    }
}
