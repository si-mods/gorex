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

        // Skip on compact phones (regular iPhone, folded iPhone Duo) and compact-height landscape iPhones.
        if app.windows.firstMatch.frame.height < 500 {
            throw XCTSkip("Full 3-pane vertical-split tiling test is for regular×regular screens (iPad and unfolded iPhone Duo)")
        }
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
        let expandedShot = attachAndSave("duo-or-ipad-expanded")
        assertSafeAreaNotClipped(in: expandedShot)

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

        // 6) Verify a long tab title renders without project folder suffix and fades smoothly at trailing edge.
        XCTAssertTrue(windowMenu.waitForExistence(timeout: 5))
        windowMenu.tap()
        let renameButton = app.buttons["Rename Tab"]
        XCTAssertTrue(renameButton.waitForExistence(timeout: 5))
        renameButton.tap()
        let renameField = app.alerts["Rename Tab"].textFields.firstMatch
        XCTAssertTrue(renameField.waitForExistence(timeout: 5))
        renameField.tap()
        renameField.typeText("Investigate iPad Sidebar Overflow Fade Behavior")
        app.alerts["Rename Tab"].buttons["Save"].tap()
        let renamedRow = app.buttons.matching(NSPredicate(format: "label CONTAINS 'Investigate iPad Sidebar'")).firstMatch
        XCTAssertTrue(renamedRow.waitForExistence(timeout: 5), "Expected renamed long tab title in expanded sidebar")
        attachAndSave("duo-or-ipad-long-title-fade")
    }

    /// Verifies the redesigned iPad sidebar Needs You Inbox (IOS-043):
    /// borderless two-tier rows with readable titles, detail/project context,
    /// collapsible Working shelf, and Liquid Glass selection highlight.
    @MainActor
    func testSidebarInbox() throws {
        let app = XCUIApplication()
        if let scheme = ProcessInfo.processInfo.environment["GOREX_TEST_SCHEME"], !scheme.isEmpty {
            app.launchArguments += ["-scheme", scheme]
        }
        XCUIDevice.shared.orientation = .landscapeLeft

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

        let showButton = app.buttons["ipad-sidebar-show"]
        if showButton.waitForExistence(timeout: 2) { showButton.tap() }
        let expandButton = app.buttons["ipad-sidebar-expand"]
        if expandButton.waitForExistence(timeout: 2) { expandButton.tap() }

        if app.windows.firstMatch.frame.height < 500 {
            throw XCTSkip("iPad sidebar inbox test requires regular×regular screen")
        }

        let demo = app.buttons.matching(NSPredicate(format: "label CONTAINS 'Try Demo'")).firstMatch
        if demo.waitForExistence(timeout: 6) {
            demo.tap()
        }

        // Open a tab first so the detail pane is active when we switch to Inbox.
        let gorexProject = app.buttons.matching(NSPredicate(format: "label CONTAINS 'GoRex'")).firstMatch
        let claudeRow = app.buttons.matching(NSPredicate(format: "label CONTAINS 'Claude Code'")).firstMatch
        if !claudeRow.waitForExistence(timeout: 4), gorexProject.waitForExistence(timeout: 6) {
            gorexProject.tap()
        }
        if claudeRow.waitForExistence(timeout: 10) {
            claudeRow.tap()
        }

        // Toggle Inbox on in the expanded sidebar.
        let inboxButton = app.buttons["ipad-sidebar-inbox"]
        XCTAssertTrue(inboxButton.waitForExistence(timeout: 10), "Expected Inbox button in expanded sidebar footer")
        inboxButton.tap()

        XCTAssertTrue(app.staticTexts["Needs You"].waitForExistence(timeout: 8), "Expected Needs You header in sidebar")
        let shot = attachAndSave("ipad-sidebar-inbox")
        assertSafeAreaNotClipped(in: shot)
    }

    @MainActor
    @discardableResult
    private func attachAndSave(_ name: String) -> XCUIScreenshot {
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
        return screenshot
    }

    /// Guards against root-level `.clipped()` cutting off child backgrounds at the top/bottom
    /// safe-area insets (which exposes pure black window bars under the status bar and home indicator).
    private func assertSafeAreaNotClipped(in screenshot: XCUIScreenshot) {
        guard let cgImage = screenshot.image.cgImage else {
            XCTFail("Expected CGImage from screenshot")
            return
        }
        let width = cgImage.width
        let height = cgImage.height
        guard width > 40, height > 40 else { return }

        var pixel = [UInt8](repeating: 0, count: 4)
        let colorSpace = CGColorSpaceCreateDeviceRGB()
        func rgb(atX x: Int, y: Int) -> (UInt8, UInt8, UInt8) {
            guard let ctx = CGContext(
                data: &pixel,
                width: 1,
                height: 1,
                bitsPerComponent: 8,
                bytesPerRow: 4,
                space: colorSpace,
                bitmapInfo: CGImageAlphaInfo.premultipliedLast.rawValue
            ) else { return (0, 0, 0) }
            ctx.draw(cgImage, in: CGRect(x: -x, y: -(height - 1 - y), width: width, height: height))
            return (pixel[0], pixel[1], pixel[2])
        }

        // Sample the middle of the detail canvas at the very top (status bar) and bottom (home indicator)
        // safe-area strips, away from status bar text/icons and the home indicator pill.
        let topRGB = rgb(atX: Int(Double(width) * 0.55), y: 4)
        let bottomRGB = rgb(atX: Int(Double(width) * 0.80), y: height - 4)
        XCTAssertTrue(
            topRGB.0 > 4 || topRGB.1 > 4 || topRGB.2 > 4,
            "Top safe area should not be clipped to pure black, got RGB\(topRGB)"
        )
        XCTAssertTrue(
            bottomRGB.0 > 4 || bottomRGB.1 > 4 || bottomRGB.2 > 4,
            "Bottom safe area should not be clipped to pure black, got RGB\(bottomRGB)"
        )
    }

    /// Verifies large iPhone landscape (`regular × compact`) behavior:
    /// compact-rail-first sidebar, single-pane fallback for vertical splits (`Claude Code`),
    /// and simultaneous side-by-side tiling for pure horizontal splits (`Split Right`).
    @MainActor
    func testLargeIPhoneLandscapeMultiplexer() throws {
        let app = XCUIApplication()
        if let scheme = ProcessInfo.processInfo.environment["GOREX_TEST_SCHEME"], !scheme.isEmpty {
            app.launchArguments += ["-scheme", scheme]
        }
        // Reset persisted landscape sidebar mode to verify compact-rail default.
        app.launchArguments += ["-iphoneLandscapeSidebarMode", "rail", "-iphoneLandscapeSidebarLastVisible", "rail"]
        XCUIDevice.shared.orientation = .landscapeLeft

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

        let winFrame = app.windows.firstMatch.frame
        if winFrame.height >= 500 || winFrame.width < 700 {
            throw XCTSkip("Large iPhone landscape test only runs on regular×compact windows (got \(Int(winFrame.width))x\(Int(winFrame.height)))")
        }

        // Starts in compact icon rail on landscape iPhone.
        let expandButton = app.buttons["ipad-sidebar-expand"]
        XCTAssertTrue(expandButton.waitForExistence(timeout: 8), "Expected compact icon rail by default on landscape iPhone")

        // Expand sidebar to enter Demo Mode and select tabs.
        expandButton.tap()
        let collapseButton = app.buttons["ipad-sidebar-collapse"]
        XCTAssertTrue(collapseButton.waitForExistence(timeout: 5))

        let demo = app.buttons.matching(NSPredicate(format: "label CONTAINS 'Try Demo'")).firstMatch
        if demo.waitForExistence(timeout: 6) {
            demo.tap()
        }

        let spaceButton = app.buttons["Space"]
        if spaceButton.waitForExistence(timeout: 4),
           let val = spaceButton.value as? String, val != "Default" {
            spaceButton.tap()
            let defaultSpace = app.buttons.matching(NSPredicate(format: "label CONTAINS 'Default'")).firstMatch
            if defaultSpace.waitForExistence(timeout: 5) {
                defaultSpace.tap()
            }
        }

        let gorexProject = app.buttons.matching(NSPredicate(format: "label CONTAINS 'GoRex'")).firstMatch
        let claudeRow = app.buttons.matching(NSPredicate(format: "label CONTAINS 'Claude Code'")).firstMatch
        if !claudeRow.waitForExistence(timeout: 4), gorexProject.waitForExistence(timeout: 6) {
            gorexProject.tap()
        }
        XCTAssertTrue(claudeRow.waitForExistence(timeout: 15), "Expected Claude Code tab in expanded sidebar")
        claudeRow.tap()

        // 1) Expanded sidebar over landscape iPhone.
        let expandedShot = attachAndSave("iphone-landscape-expanded")
        assertSafeAreaNotClipped(in: expandedShot)

        // 2) Collapse to compact rail on Claude Code (has vertical split on right):
        //    must fall back to single-pane focus (b-claude visible, b-logs NOT simultaneously tiled).
        collapseButton.tap()
        XCTAssertTrue(expandButton.waitForExistence(timeout: 8))
        let claudePane = app.descendants(matching: .any)["ipad-tiled-pane-b-claude"]
        let logsPane = app.descendants(matching: .any)["ipad-tiled-pane-b-logs"]
        XCTAssertTrue(claudePane.waitForExistence(timeout: 8), "Expected focused Claude pane in single-pane fallback")
        XCTAssertFalse(logsPane.exists, "Vertical split must not tile simultaneously on compact-height landscape iPhone")
        attachAndSave("iphone-landscape-vertical-fallback")

        // 3) Open single-pane Dashboard tab and Split Right -> 2 side-by-side panes must tile simultaneously!
        expandButton.tap()
        let dashboardRow = app.buttons.matching(NSPredicate(format: "label CONTAINS 'Dashboard'")).firstMatch
        XCTAssertTrue(dashboardRow.waitForExistence(timeout: 8))
        dashboardRow.tap()
        collapseButton.tap()
        XCTAssertTrue(expandButton.waitForExistence(timeout: 8))

        let dashMenu = app.buttons.matching(NSPredicate(format: "identifier BEGINSWITH 'ipad-pane-menu-'")).firstMatch
        XCTAssertTrue(dashMenu.waitForExistence(timeout: 8), "Expected pane menu button on Dashboard card")
        dashMenu.tap()
        let splitRight = app.buttons["Split Right"]
        XCTAssertTrue(splitRight.waitForExistence(timeout: 5))
        splitRight.tap()

        // Wait for 2 tiled panes to appear simultaneously.
        let tiledPanes = app.descendants(matching: .any).matching(NSPredicate(format: "identifier BEGINSWITH 'ipad-tiled-pane-'"))
        let exp = XCTNSPredicateExpectation(predicate: NSPredicate(format: "count == 2"), object: tiledPanes)
        XCTAssertEqual(XCTWaiter.wait(for: [exp], timeout: 10), .completed, "Expected 2 side-by-side tiled panes after Split Right")
        attachAndSave("iphone-landscape-horizontal-tiled")

        // 4) Hide sidebar to verify full-width 2-pane horizontal tiling.
        let hideButton = app.buttons["ipad-sidebar-hide"]
        XCTAssertTrue(hideButton.waitForExistence(timeout: 5))
        hideButton.tap()
        XCTAssertTrue(app.buttons["ipad-sidebar-show"].waitForExistence(timeout: 8))
        attachAndSave("iphone-landscape-hidden")
    }

    /// Regression test: opening the software keyboard on iPad / unfolded iPhone Duo
    /// must not push the sidebar's bottom icons upward (neither above the keyboard
    /// nor up into the top header due to double keyboard safe-area inset).
    @MainActor
    func testSidebarFooterStaysAnchoredWhenKeyboardOpens() throws {
        let app = XCUIApplication()
        if let scheme = ProcessInfo.processInfo.environment["GOREX_TEST_SCHEME"], !scheme.isEmpty {
            app.launchArguments += ["-scheme", scheme]
        }
        XCUIDevice.shared.orientation = .landscapeLeft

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

        let showButton = app.buttons["ipad-sidebar-show"]
        if showButton.waitForExistence(timeout: 2) { showButton.tap() }
        let expandButton = app.buttons["ipad-sidebar-expand"]
        if expandButton.waitForExistence(timeout: 2) { expandButton.tap() }

        let windowHeight = app.windows.firstMatch.frame.height
        if windowHeight < 500 {
            throw XCTSkip("Sidebar keyboard anchor test requires regular×regular screen (iPad / unfolded iPhone Duo)")
        }
        let collapseButton = app.buttons["ipad-sidebar-collapse"]
        let hideButton = app.buttons["ipad-sidebar-hide"]
        if !collapseButton.waitForExistence(timeout: 5) && !hideButton.exists {
            throw XCTSkip("Vertical sidebar is only active on regular×regular screens (iPad and unfolded iPhone Duo)")
        }

        let demo = app.buttons.matching(NSPredicate(format: "label CONTAINS 'Try Demo'")).firstMatch
        if demo.waitForExistence(timeout: 6) {
            demo.tap()
        }

        let gorexProject = app.buttons.matching(NSPredicate(format: "label CONTAINS 'GoRex'")).firstMatch
        let claudeRow = app.buttons.matching(NSPredicate(format: "label CONTAINS 'Claude Code'")).firstMatch
        if !claudeRow.waitForExistence(timeout: 4), gorexProject.waitForExistence(timeout: 6) {
            gorexProject.tap()
        }
        if claudeRow.waitForExistence(timeout: 10) {
            claudeRow.tap()
        }

        let searchButton = app.buttons["ipad-sidebar-search"]
        let inboxButton = app.buttons["ipad-sidebar-inbox"]
        let settingsButton = app.buttons["ipad-sidebar-settings"]
        XCTAssertTrue(collapseButton.waitForExistence(timeout: 10))
        XCTAssertTrue(searchButton.waitForExistence(timeout: 5))
        XCTAssertTrue(inboxButton.exists)
        XCTAssertTrue(settingsButton.exists)

        let baselineCollapseY = collapseButton.frame.midY
        let baselineInboxY = inboxButton.frame.midY
        let baselineSettingsY = settingsButton.frame.midY
        XCTAssertGreaterThan(baselineSettingsY, windowHeight * 0.7, "Baseline footer should sit near the bottom edge")

        // Open the software keyboard by focusing the sidebar search field (works regardless of Composer Mode).
        searchButton.tap()
        let searchField = app.textFields["Search tabs"]
        XCTAssertTrue(searchField.waitForExistence(timeout: 5))
        if !app.keyboards.element.waitForExistence(timeout: 4) {
            searchField.tap()
        }
        XCTAssertTrue(app.keyboards.element.waitForExistence(timeout: 6), "Expected software keyboard to open")
        attachAndSave("ipad-sidebar-expanded-keyboard")

        XCTAssertEqual(collapseButton.frame.midY, baselineCollapseY, accuracy: 4, "Collapse button must stay anchored at bottom when keyboard opens")
        XCTAssertEqual(inboxButton.frame.midY, baselineInboxY, accuracy: 4, "Inbox button must stay anchored at bottom when keyboard opens")
        XCTAssertEqual(settingsButton.frame.midY, baselineSettingsY, accuracy: 4, "Settings button must stay anchored at bottom when keyboard opens")
    }

    @MainActor
    func testExternalComposerBelowTiledPanels() throws {
        let app = XCUIApplication()
        if let scheme = ProcessInfo.processInfo.environment["GOREX_TEST_SCHEME"], !scheme.isEmpty {
            app.launchArguments += ["-scheme", scheme]
        }
        app.launchArguments += ["-composerMode", "YES"]
        XCUIDevice.shared.orientation = .landscapeLeft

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

        if app.windows.firstMatch.frame.height < 500 {
            throw XCTSkip("External composer below tiled panels test is for regular×regular screens (iPad / unfolded Duo)")
        }

        let showButton = app.buttons["ipad-sidebar-show"]
        if showButton.waitForExistence(timeout: 2) {
            showButton.tap()
        }
        let expandButton = app.buttons["ipad-sidebar-expand"]
        if expandButton.waitForExistence(timeout: 2) {
            expandButton.tap()
        }

        let demo = app.buttons.matching(NSPredicate(format: "label CONTAINS 'Try Demo'")).firstMatch
        if demo.waitForExistence(timeout: 6) {
            demo.tap()
        }

        let gorexProject = app.buttons.matching(NSPredicate(format: "label CONTAINS 'GoRex'")).firstMatch
        let claudeRow = app.buttons.matching(NSPredicate(format: "label CONTAINS 'Claude Code'")).firstMatch
        if !claudeRow.waitForExistence(timeout: 4), gorexProject.waitForExistence(timeout: 6) {
            gorexProject.tap()
        }
        XCTAssertTrue(claudeRow.waitForExistence(timeout: 15), "Expected Claude Code tab in expanded sidebar")
        claudeRow.tap()

        // Collapse sidebar to compact rail so multi-pane split + external composer are cleanly framed.
        let collapseButton = app.buttons["ipad-sidebar-collapse"]
        if collapseButton.waitForExistence(timeout: 5) {
            collapseButton.tap()
        }

        let composer = app.otherElements["composer"]
        XCTAssertTrue(composer.waitForExistence(timeout: 10), "Expected external ComposerBar on iPad")

        let tiledPanes = app.otherElements.matching(NSPredicate(format: "identifier BEGINSWITH 'ipad-tiled-pane-'"))
        XCTAssertTrue(tiledPanes.firstMatch.waitForExistence(timeout: 10), "Expected tiled pane cards on iPad")

        let composerFrame = composer.frame
        XCTAssertGreaterThan(composerFrame.height, 40)
        XCTAssertGreaterThan(composerFrame.width, 300)

        let count = tiledPanes.count
        XCTAssertGreaterThanOrEqual(count, 2, "Expected multi-pane split in Demo Claude Code tab")
        var restingPaneFrames: [CGRect] = []
        for i in 0..<count {
            let paneFrame = tiledPanes.element(boundBy: i).frame
            restingPaneFrames.append(paneFrame)
            XCTAssertLessThan(
                paneFrame.maxY,
                composerFrame.minY,
                "Tiled pane \(i) (\(paneFrame)) must end strictly above external ComposerBar (\(composerFrame))"
            )
            XCTAssertFalse(
                paneFrame.intersects(composerFrame),
                "Tiled pane \(i) (\(paneFrame)) must not overlap external ComposerBar (\(composerFrame))"
            )
        }

        attachAndSave("ipad-composer-below-split-panels")

        // Tapping the focused terminal view on iPad must not automatically raise the software keyboard.
        XCTAssertFalse(app.keyboards.element.exists, "Expected software keyboard to start dismissed")
        tiledPanes.element(boundBy: 0).coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.5)).tap()
        XCTAssertFalse(
            app.keyboards.element.waitForExistence(timeout: 2),
            "Tapping the terminal view on iPad must not automatically raise the software keyboard"
        )

        // Tap the compose field to raise the iPad software keyboard and verify every
        // tiled pane keeps its exact resting frame (no panel resize or PTY redraw,
        // matching iPhone's transform-only TerminalView.slide).
        let messageField = app.textViews["composer.message"]
        XCTAssertTrue(messageField.waitForExistence(timeout: 5), "Expected composer.message field")
        messageField.tap()
        if app.keyboards.element.waitForExistence(timeout: 6) {
            let raisedComposerFrame = composer.frame
            XCTAssertLessThan(
                raisedComposerFrame.minY,
                composerFrame.minY - 20,
                "Expected ComposerBar to lift above the software keyboard (\(raisedComposerFrame) vs resting \(composerFrame))"
            )
            for i in 0..<count {
                let paneFrame = tiledPanes.element(boundBy: i).frame
                let resting = restingPaneFrames[i]
                XCTAssertEqual(
                    paneFrame.minX, resting.minX, accuracy: 0.5,
                    "With keyboard open, tiled pane \(i) X must not change (\(paneFrame) vs \(resting))"
                )
                XCTAssertEqual(
                    paneFrame.minY, resting.minY, accuracy: 0.5,
                    "With keyboard open, tiled pane \(i) Y must not change (\(paneFrame) vs \(resting))"
                )
                XCTAssertEqual(
                    paneFrame.width, resting.width, accuracy: 0.5,
                    "With keyboard open, tiled pane \(i) width must not change (\(paneFrame) vs \(resting))"
                )
                XCTAssertEqual(
                    paneFrame.height, resting.height, accuracy: 0.5,
                    "With keyboard open, tiled pane \(i) height must not shrink or redraw (\(paneFrame) vs \(resting))"
                )
            }
            attachAndSave("ipad-composer-below-split-panels-keyboard")
        }
    }

    /// Verifies IOS-048 scrollable column strip: splitting into 3+ columns keeps
    /// each column at the exact two-up width and auto-reveals new columns without
    /// clipping safe areas.
    @MainActor
    func testScrollableColumnStripOnSplitRight() throws {
        let app = XCUIApplication()
        XCUIDevice.shared.orientation = .landscapeLeft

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

        let showButton = app.buttons["ipad-sidebar-show"]
        if showButton.waitForExistence(timeout: 2) {
            showButton.tap()
        }
        let expandButton = app.buttons["ipad-sidebar-expand"]
        if expandButton.waitForExistence(timeout: 2) {
            expandButton.tap()
        }

        if app.windows.firstMatch.frame.height < 500 {
            throw XCTSkip("Scrollable column strip test is for regular×regular screens (iPad and unfolded iPhone Duo)")
        }
        let collapseButton = app.buttons["ipad-sidebar-collapse"]
        let hideButton = app.buttons["ipad-sidebar-hide"]
        if !collapseButton.waitForExistence(timeout: 5) && !hideButton.exists {
            throw XCTSkip("Vertical sidebar is only active on regular×regular screens")
        }

        let demo = app.buttons.matching(NSPredicate(format: "label CONTAINS 'Try Demo'")).firstMatch
        if demo.waitForExistence(timeout: 6) {
            demo.tap()
        }

        let gorexProject = app.buttons.matching(NSPredicate(format: "label CONTAINS 'GoRex'")).firstMatch
        let claudeRow = app.buttons.matching(NSPredicate(format: "label CONTAINS 'Claude Code'")).firstMatch
        if !claudeRow.waitForExistence(timeout: 4), gorexProject.waitForExistence(timeout: 6) {
            gorexProject.tap()
        }
        XCTAssertTrue(claudeRow.waitForExistence(timeout: 15))
        claudeRow.tap()

        // Collapse sidebar to rail so the 2-column baseline is centered cleanly.
        if collapseButton.waitForExistence(timeout: 5) {
            collapseButton.tap()
        }

        let claudePane = app.descendants(matching: .any)["ipad-tiled-pane-b-claude"]
        let logsPane = app.descendants(matching: .any)["ipad-tiled-pane-b-logs"]
        XCTAssertTrue(claudePane.waitForExistence(timeout: 10))
        XCTAssertTrue(logsPane.waitForExistence(timeout: 10))
        // Demo mode's 2-column split uses a 55/45 ratio, so the equalized
        // two-up width is their mean; the 3+ column strip reserves 10 pt per side for peek edges.
        let twoUpWidth = (claudePane.frame.width + logsPane.frame.width) / 2
        let expectedStripWidth = twoUpWidth - 10
        XCTAssertGreaterThan(expectedStripWidth, 240)

        // Split Right on b-claude -> 3 columns: [b-claude, newPane1, b-logs/b-gpu].
        let claudeMenu = app.buttons["ipad-pane-menu-b-claude"]
        XCTAssertTrue(claudeMenu.waitForExistence(timeout: 5))
        claudeMenu.tap()
        let splitRight = app.buttons["Split Right"]
        XCTAssertTrue(splitRight.waitForExistence(timeout: 5))
        splitRight.tap()

        // Wait for the newly split pane to appear in the 3-column strip.
        let tiledPanes = app.descendants(matching: .any).matching(NSPredicate(format: "identifier BEGINSWITH 'ipad-tiled-pane-'"))
        let fourPanes = XCTNSPredicateExpectation(predicate: NSPredicate(format: "count >= 4"), object: tiledPanes)
        XCTAssertEqual(XCTWaiter.wait(for: [fourPanes], timeout: 5), .completed, "Expected 4 tiled panes after Split Right")

        // Column 0 must keep the constant strip column width (not squeezed to 1/3).
        XCTAssertEqual(claudePane.frame.width, expectedStripWidth, accuracy: 2.0, "Column 0 must keep strip column width in 3-column strip")

        // Find the newly added pane and verify it also has the constant strip column width.
        let newPane = tiledPanes.allElementsBoundByIndex.first { el in
            let id = el.identifier
            return id != "ipad-tiled-pane-b-claude" && id != "ipad-tiled-pane-b-logs" && id != "ipad-tiled-pane-b-gpu"
        }
        let createdPane = try XCTUnwrap(newPane, "Expected newly split pane in 3-column strip")
        XCTAssertTrue(createdPane.waitForExistence(timeout: 5))
        XCTAssertEqual(createdPane.frame.width, expectedStripWidth, accuracy: 2.0, "New column must match strip column width")

        // Off-screen Column 2 (b-logs) must peek cleanly from the trailing edge of the viewport.
        let windowFrame = app.windows.firstMatch.frame
        XCTAssertLessThan(logsPane.frame.minX, windowFrame.maxX, "Column 2 should peek into the trailing edge of the viewport")

        // Unified focus-owns-resize rule:
        // 1) createdPane (Column 1) is currently focused, so gutter 0|1 is its left edge:
        //    dragging LEFT expands Column 1 leftward while Column 0 stays at default width.
        let hGutter = app.descendants(matching: .any)["ipad-split-gutter-horizontal"].firstMatch
        XCTAssertTrue(hGutter.waitForExistence(timeout: 5), "Expected draggable horizontal column gutter in 3-column strip")
        let gutterStart = hGutter.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.5))
        gutterStart.press(forDuration: 0.05, thenDragTo: gutterStart.withOffset(CGVector(dx: -80, dy: 0)))
        let widenedCol1 = XCTNSPredicateExpectation(
            predicate: NSPredicate { _, _ in createdPane.frame.width > expectedStripWidth + 30 },
            object: nil
        )
        XCTAssertEqual(XCTWaiter.wait(for: [widenedCol1], timeout: 5), .completed, "Dragging focused Column 1's left gutter left should widen Column 1")
        XCTAssertEqual(claudePane.frame.width, expectedStripWidth, accuracy: 2.0, "Unfocused Column 0 width must stay unchanged")
        hGutter.doubleTap()
        let resetCol1 = XCTNSPredicateExpectation(
            predicate: NSPredicate { _, _ in abs(createdPane.frame.width - expectedStripWidth) <= 2.5 },
            object: nil
        )
        XCTAssertEqual(XCTWaiter.wait(for: [resetCol1], timeout: 5), .completed, "Double-tapping gutter should reset Column 1 to default width")

        // 2) Focus Column 0 (b-claude): now gutter 0|1 is Column 0's right edge,
        //    so dragging RIGHT expands Column 0 rightward while Column 1 stays at default width.
        claudePane.tap()
        let gutterStart2 = hGutter.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.5))
        gutterStart2.press(forDuration: 0.05, thenDragTo: gutterStart2.withOffset(CGVector(dx: 80, dy: 0)))
        let widenedCol0 = XCTNSPredicateExpectation(
            predicate: NSPredicate { _, _ in claudePane.frame.width > expectedStripWidth + 30 },
            object: nil
        )
        XCTAssertEqual(XCTWaiter.wait(for: [widenedCol0], timeout: 5), .completed, "Dragging focused Column 0's right gutter right should widen Column 0")
        XCTAssertEqual(createdPane.frame.width, expectedStripWidth, accuracy: 2.0, "Unfocused Column 1 width must stay unchanged")
        hGutter.doubleTap()
        let resetCol0 = XCTNSPredicateExpectation(
            predicate: NSPredicate { _, _ in abs(claudePane.frame.width - expectedStripWidth) <= 2.5 },
            object: nil
        )
        XCTAssertEqual(XCTWaiter.wait(for: [resetCol0], timeout: 5), .completed, "Double-tapping gutter should reset Column 0 to default width")

        let shot3 = attachAndSave("ipad-scrollable-columns-3col")
        assertSafeAreaNotClipped(in: shot3)

        // Split Right again on the newly created pane -> 4 columns; strip auto-reveals newest column
        // at middle leading == 1 so both off-screen neighbors peek symmetrically.
        let newBlockID = createdPane.identifier.replacingOccurrences(of: "ipad-tiled-pane-", with: "")
        let newPaneMenu = app.buttons["ipad-pane-menu-\(newBlockID)"]
        XCTAssertTrue(newPaneMenu.waitForExistence(timeout: 5))
        newPaneMenu.tap()
        XCTAssertTrue(splitRight.waitForExistence(timeout: 5))
        splitRight.tap()

        let fivePanes = XCTNSPredicateExpectation(predicate: NSPredicate(format: "count >= 5"), object: tiledPanes)
        XCTAssertEqual(XCTWaiter.wait(for: [fivePanes], timeout: 5), .completed, "Expected 5 tiled panes after second Split Right")
        let scrolledLeft = XCTNSPredicateExpectation(
            predicate: NSPredicate { _, _ in claudePane.frame.minX < 0 },
            object: nil
        )
        XCTAssertEqual(XCTWaiter.wait(for: [scrolledLeft], timeout: 5), .completed, "Auto-reveal should scroll column 0 offscreen to the left when column 2 is focused")

        XCTAssertEqual(createdPane.frame.width, expectedStripWidth, accuracy: 2.0, "Column width must stay constant at 4 columns")
        XCTAssertGreaterThan(claudePane.frame.maxX, 0, "Column 0 should peek into the leading edge at middle scroll position")
        XCTAssertLessThan(logsPane.frame.minX, windowFrame.maxX, "Column 3 should peek into the trailing edge at middle scroll position")

        let shot4 = attachAndSave("ipad-scrollable-columns-4col")
        assertSafeAreaNotClipped(in: shot4)
    }
}
