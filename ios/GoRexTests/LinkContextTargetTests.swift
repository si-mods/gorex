import Foundation
import XCTest

nonisolated final class LinkContextTargetTests: XCTestCase {
    func testResolvesWebAndMailURLs() {
        XCTAssertEqual(
            LinkContextTarget.resolve("https://example.com/docs/guide."),
            .web(URL(string: "https://example.com/docs/guide")!)
        )
        XCTAssertEqual(
            LinkContextTarget.resolve("mailto:alice@example.com"),
            .web(URL(string: "mailto:alice@example.com")!)
        )
        XCTAssertEqual(
            LinkContextTarget.resolve("github.com/si-mods/gorex"),
            .web(URL(string: "https://github.com/si-mods/gorex")!)
        )
    }

    func testResolvesFilePathsAndFileURLs() {
        XCTAssertEqual(
            LinkContextTarget.resolve("ios/GoRex/Terminal/TerminalView.swift"),
            .file(path: "ios/GoRex/Terminal/TerminalView.swift", hidden: false)
        )
        XCTAssertEqual(
            LinkContextTarget.resolve("file:///tmp/demo/report.md"),
            .file(path: "/tmp/demo/report.md", hidden: false)
        )
    }

    func testRejectsUnsupportedSchemesAndPlainWords() {
        XCTAssertNil(LinkContextTarget.resolve("javascript:alert(1)"))
        XCTAssertNil(LinkContextTarget.resolve("plainword"))
        XCTAssertNil(LinkContextTarget.resolve(""))
    }

    func testDisplayAndCopyTextMatchResolvedTarget() {
        let web = LinkContextTarget.resolve("https://example.com/a?b=1")
        XCTAssertEqual(web?.displayText, "https://example.com/a?b=1")
        XCTAssertEqual(web?.copyText, "https://example.com/a?b=1")

        let file = LinkContextTarget.resolve("src/app/main.go")
        XCTAssertEqual(file?.displayText, "src/app/main.go")
        XCTAssertEqual(file?.copyText, "src/app/main.go")
    }
}
