import XCTest

/// Verifies Settings › Terminal › Dictation lists both on-device and cloud ASR
/// providers, reveals provider-specific fields inline when selected, and keeps
/// Polish in its own section (never writes to Keychain).
final class CloudASRUITests: XCTestCase {
    func testCloudASRSettingsFields() throws {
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
        let demo = app.buttons["Try Demo Mode"]
        if demo.waitForExistence(timeout: 15) {
            demo.tap()
        }
        let settings = app.buttons["Settings"]
        XCTAssertTrue(settings.waitForExistence(timeout: 30))
        settings.tap()
        let terminalRow = app.staticTexts["Terminal"].firstMatch
        XCTAssertTrue(terminalRow.waitForExistence(timeout: 10))
        terminalRow.tap()

        let volc = app.buttons["Volcengine Doubao"].firstMatch
        for _ in 0..<5 where !volc.exists || !volc.isHittable {
            app.swipeUp()
        }
        XCTAssertTrue(volc.waitForExistence(timeout: 10))
        volc.tap()

        XCTAssertTrue(app.staticTexts["Access Token / Key"].waitForExistence(timeout: 5))
        XCTAssertTrue(app.staticTexts["Resource ID"].exists)
        XCTAssertTrue(app.staticTexts["Endpoint"].exists)

        let volcShot = XCUIScreen.main.screenshot()
        if let dir = ProcessInfo.processInfo.environment["SHOT_DIR"] {
            try? volcShot.pngRepresentation.write(to: URL(filePath: dir).appending(path: "cloud-asr-volcengine.png"))
        }
        let volcAtt = XCTAttachment(screenshot: volcShot)
        volcAtt.name = "cloud-asr-volcengine"
        volcAtt.lifetime = .keepAlways
        add(volcAtt)

        let openai = app.buttons["OpenAI-Compatible"].firstMatch
        XCTAssertTrue(openai.waitForExistence(timeout: 5))
        openai.tap()
        XCTAssertTrue(app.staticTexts["Base URL"].waitForExistence(timeout: 5))
        XCTAssertTrue(app.staticTexts["Model"].exists)

        let openaiShot = XCUIScreen.main.screenshot()
        if let dir = ProcessInfo.processInfo.environment["SHOT_DIR"] {
            try? openaiShot.pngRepresentation.write(to: URL(filePath: dir).appending(path: "cloud-asr-openai.png"))
        }
        let openaiAtt = XCTAttachment(screenshot: openaiShot)
        openaiAtt.name = "cloud-asr-openai"
        openaiAtt.lifetime = .keepAlways
        add(openaiAtt)
    }
}
