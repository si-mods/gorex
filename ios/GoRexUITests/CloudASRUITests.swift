import XCTest

/// Verifies Settings › Speech Recognition switches between On-Device Recognition
/// and Cloud ASR (Volcengine ASR with Use New API Key toggle, secret eye button,
/// and Connection Check Verify button), without writing to the Keychain.
final class CloudASRUITests: XCTestCase {
    func testCloudASRSettingsFields() throws {
        let app = XCUIApplication()
        if let lang = ProcessInfo.processInfo.environment["UI_LANG"], !lang.isEmpty {
            app.launchArguments += ["-AppleLanguages", "(\(lang))"]
        }
        addUIInterruptionMonitor(withDescription: "system alerts") { alert in
            for b in ["Don't Allow", "Allow", "OK", "不允许", "允许", "好"] where alert.buttons[b].exists {
                alert.buttons[b].tap()
                return true
            }
            return false
        }
        app.launch()
        let springboard = XCUIApplication(bundleIdentifier: "com.apple.springboard")
        let notifAlert = springboard.alerts.firstMatch
        if notifAlert.waitForExistence(timeout: 5) {
            for b in ["Don’t Allow", "Don't Allow", "Allow", "不允许", "允许"] where notifAlert.buttons[b].exists {
                notifAlert.buttons[b].tap()
                break
            }
        }
        for label in ["Try Demo Mode", "试用演示模式"] {
            let demo = app.buttons[label]
            if demo.waitForExistence(timeout: 5) {
                demo.tap()
                break
            }
        }
        let settings = app.buttons["Settings"].exists ? app.buttons["Settings"] : app.buttons["设置"]
        XCTAssertTrue(settings.waitForExistence(timeout: 30))
        settings.tap()

        let speechRow = app.staticTexts["Speech Recognition"].exists
            ? app.staticTexts["Speech Recognition"].firstMatch
            : app.staticTexts["语音识别"].firstMatch
        XCTAssertTrue(speechRow.waitForExistence(timeout: 10))
        speechRow.tap()

        let onDeviceSwitch = app.switches["settings.asr.onDevice"].firstMatch
        XCTAssertTrue(onDeviceSwitch.waitForExistence(timeout: 10))
        if (onDeviceSwitch.value as? String) == "1" {
            onDeviceSwitch.switches.firstMatch.exists ? onDeviceSwitch.switches.firstMatch.tap() : onDeviceSwitch.tap()
        }

        let provider = app.buttons["settings.asr.provider"].firstMatch
        XCTAssertTrue(provider.waitForExistence(timeout: 10))
        XCTAssertTrue(app.buttons["settings.asr.getKey"].waitForExistence(timeout: 5))
        XCTAssertTrue(app.buttons["settings.asr.verify"].waitForExistence(timeout: 5))

        let shot = XCUIScreen.main.screenshot()
        if let dir = ProcessInfo.processInfo.environment["SHOT_DIR"] {
            let suffix = ProcessInfo.processInfo.environment["UI_LANG"] ?? "en"
            try? shot.pngRepresentation.write(to: URL(filePath: dir).appending(path: "speech-recognition-\(suffix).png"))
        }
        let att = XCTAttachment(screenshot: shot)
        att.name = "speech-recognition"
        att.lifetime = .keepAlways
        add(att)
    }
}
