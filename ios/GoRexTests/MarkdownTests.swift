import Foundation
import UIKit
import XCTest

/// The page a tapped Markdown file shows, and where its links go
/// (docs/IOS-037-markdown-preview.md).
nonisolated final class MarkdownTests: XCTestCase {
    private func body(_ markdown: String) -> String { MarkdownHTML.body(markdown) }

    func testMarkdownFilesAreDetected() {
        for path in ["README.md", "notes.MD", "docs/guide.markdown", "Guide.Markdown", "a/b/c.md"] {
            XCTAssertTrue(MarkdownHTML.isMarkdown(path), path)
        }
        for path in ["", ".md", "index.md/", "index.md\\", "main.go", "notes.md.bak", "readme", "dir.md.txt"] {
            XCTAssertFalse(MarkdownHTML.isMarkdown(path), path)
        }
    }

    func testTextIsEscapedEverywhere() {
        let paragraph = body("<script>alert('&')</script>")
        XCTAssertFalse(paragraph.lowercased().contains("<script"))
        XCTAssertTrue(paragraph.contains("&lt;script&gt;alert(&#39;&amp;&#39;)&lt;/script&gt;"))

        XCTAssertTrue(body("# <b>H</b>").contains("<h1>&lt;b&gt;H&lt;/b&gt;</h1>"))
        XCTAssertTrue(body("`a < b & c`").contains("<code>a &lt; b &amp; c</code>"))
        XCTAssertTrue(body("**<i>x</i>**").contains("<strong>&lt;i&gt;x&lt;/i&gt;</strong>"))
    }

    func testLinkAndCodeQuotesAreEscaped() {
        let link = body("[x](https://example.com/a?b=1&c=\"d\")")
        XCTAssertTrue(link.contains("<a href=\"https://example.com/a?b=1&amp;c=&quot;d&quot;\">x</a>"), link)
        let code = body("```\n<img src=\"x\">\n```")
        XCTAssertTrue(code.contains("&lt;img src=&quot;x&quot;&gt;"), code)
        XCTAssertFalse(code.contains("<img"), code)
    }

    func testHeadings() {
        let html = body("# One\n\n## Two\n\n### Three\n\n###### Six\n\n#NotAHeading")
        XCTAssertTrue(html.contains("<h1>One</h1>"), html)
        XCTAssertTrue(html.contains("<h2>Two</h2>"), html)
        XCTAssertTrue(html.contains("<h3>Three</h3>"), html)
        XCTAssertTrue(html.contains("<h6>Six</h6>"), html)
        XCTAssertTrue(html.contains("<p>#NotAHeading</p>"), html)
    }

    func testFencedCodeWithALanguage() {
        let html = body("```swift\nlet x = \"<1>\"\n```\n\nafter")
        XCTAssertTrue(html.contains("<pre><code class=\"language-swift\">let x = &quot;&lt;1&gt;&quot;\n</code></pre>"), html)
        XCTAssertTrue(html.contains("<p>after</p>"), html)
    }

    func testIndentedCode() {
        XCTAssertTrue(body("    let x = 1\n    let y = 2").contains("<pre><code>let x = 1\nlet y = 2\n</code></pre>"))
    }

    func testNestedList() {
        let html = body("- one\n  - two\n  - three\n- four")
        XCTAssertTrue(html.hasPrefix("<ul>\n"), html)
        XCTAssertTrue(html.contains("<li>one<ul>"), html)
        XCTAssertTrue(html.contains("<li>two</li>"), html)
        XCTAssertTrue(html.contains("<li>four</li>"), html)
        XCTAssertEqual(html.components(separatedBy: "<ul>").count - 1, 2, html)
        XCTAssertEqual(html.components(separatedBy: "</ul>").count - 1, 2, html)
    }

    func testOrderedList() {
        let html = body("1. one\n2. two")
        XCTAssertTrue(html.hasPrefix("<ol>\n"), html)
        XCTAssertTrue(html.contains("<li>one</li>"), html)
        XCTAssertTrue(html.contains("<li>two</li>"), html)
    }

    func testTable() {
        let html = body("| a | b |\n| --- | ---: |\n| 1 | 2 |\n| 3 | 4 |")
        XCTAssertTrue(html.contains("<table>"), html)
        XCTAssertTrue(html.contains("<th>a</th><th>b</th>"), html)
        XCTAssertTrue(html.contains("<td>1</td><td>2</td>"), html)
        XCTAssertTrue(html.contains("<td>3</td><td>4</td>"), html)
    }

    func testBlockquoteAndRule() {
        XCTAssertTrue(body("> quoted\n> more").contains("<blockquote>"))
        XCTAssertTrue(body("> quoted\n> more").contains("<p>quoted\nmore</p>"))
        XCTAssertEqual(body("---"), "<hr>\n")
    }

    func testBoldItalicAndLink() {
        let html = body("**bold** and *italic* and [Rex](https://example.com)")
        XCTAssertTrue(html.contains("<strong>bold</strong>"), html)
        XCTAssertTrue(html.contains("<em>italic</em>"), html)
        XCTAssertTrue(html.contains("<a href=\"https://example.com\">Rex</a>"), html)
    }

    func testOnlyLocalImagesRender() {
        let remote = body("![shot](https://example.com/a.png)")
        XCTAssertFalse(remote.contains("<img"), remote)
        XCTAssertTrue(remote.contains("shot"), remote)

        let relative = body("![shot](./a.png)")
        XCTAssertTrue(relative.contains("<img src=\"./a.png\" alt=\"shot\">"), relative)

        let local = body("![<b>](file:///tmp/a.png)")
        XCTAssertTrue(local.contains("<img src=\"file:///tmp/a.png\" alt=\"&lt;b&gt;\">"), local)
    }

    func testEmptyDocument() {
        XCTAssertEqual(body(""), "")
        let page = MarkdownHTML.page("")
        XCTAssertTrue(page.contains("<!DOCTYPE html>"), page)
        XCTAssertTrue(page.contains("<body>"), page)
        XCTAssertFalse(page.contains("<p>"), page)
    }

    func testWindowsLineEndsAndLoneCarriageReturns() {
        let html = body("# A\r\n\r\nB\rC")
        XCTAssertFalse(html.contains("\r"), html)
        XCTAssertTrue(html.contains("<h1>A</h1>"), html)
        XCTAssertTrue(html.contains("<p>B\nC</p>"), html)
    }

    func testLinksStayInSafariTheSameFileOrNowhere() {
        let local = URL(fileURLWithPath: "/tmp/Opened/1/notes.md")
        let host = "/home/alice/notes.md"
        func destination(_ raw: String) -> MarkdownLink.Destination {
            MarkdownLink.destination(of: URL(string: raw)!, hostPath: host, localFile: local)
        }
        XCTAssertEqual(destination("https://example.com/a"), .safari(URL(string: "https://example.com/a")!))
        XCTAssertEqual(destination("http://example.com"), .safari(URL(string: "http://example.com")!))
        XCTAssertEqual(destination("file:///home/alice/notes.md"), .sameFile)
        XCTAssertEqual(destination("file:///home/alice/notes.md#top"), .sameFile)
        XCTAssertEqual(destination("file:///home/alice/other.md"), .ignore)
        XCTAssertEqual(destination("rexgo://open"), .ignore)
        XCTAssertEqual(destination("javascript:alert(1)"), .ignore)
        XCTAssertEqual(MarkdownLink.destination(of: local, hostPath: host, localFile: local), .sameFile)
        XCTAssertEqual(destination("about:blank#section"), .allow)
        XCTAssertEqual(destination("gorex-file://local/notes.md#section"), .allow)
        XCTAssertEqual(destination("gorex-file://local/notes.md"), .sameFile)
        XCTAssertEqual(destination("gorex-file://local/assets/chart.png"), .hostFile("/home/alice/assets/chart.png"))
        XCTAssertEqual(destination("gorex-file://local/report.html"), .hostFile("/home/alice/report.html"))
        XCTAssertEqual(destination("gorex-file://local/%2e%2e/secret"), .ignore)
    }

    func testTildePathsNameTheSameFile() {
        let local = URL(fileURLWithPath: "/tmp/Opened/1/Readme.md")
        let link = URL(string: "file:///home/alice/project/Readme.md")!
        XCTAssertEqual(MarkdownLink.destination(of: link, hostPath: "~/project/Readme.md", localFile: local), .sameFile)
        XCTAssertEqual(MarkdownLink.destination(of: link, hostPath: "~/project/Other.md", localFile: local), .ignore)
    }

    @MainActor
    func testPreviewControllerHasShareButtonAndAnchorsPopover() throws {
        let dir = FileManager.default.temporaryDirectory.appendingPathComponent("md-share-test-\(UUID().uuidString)")
        try FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
        defer { try? FileManager.default.removeItem(at: dir) }
        let file = dir.appendingPathComponent("notes.md")
        try Data("# Hello\n".utf8).write(to: file)

        let vc = MarkdownPreviewController(fileURL: file, hostPath: "/tmp/notes.md", closed: {})
        vc.loadViewIfNeeded()

        let items = try XCTUnwrap(vc.navigationItem.rightBarButtonItems)
        XCTAssertEqual(items.count, 3)
        XCTAssertEqual(items[0].accessibilityLabel, String(localized: "Done"))
        XCTAssertTrue(items[1] === vc.shareButton)
        XCTAssertEqual(items[1].accessibilityLabel, String(localized: "Share"))
        XCTAssertTrue(items[2].customView is UISegmentedControl)
        for item in items {
            XCTAssertTrue(item.hidesSharedBackground)
        }

        let nav = UINavigationController(rootViewController: vc)
        let window = UIWindow(frame: CGRect(x: 0, y: 0, width: 466, height: 678))
        window.rootViewController = nav
        window.makeKeyAndVisible()
        defer { window.isHidden = true }

        vc.share()
        let presented = try XCTUnwrap(vc.presentedViewController as? UIActivityViewController)
        XCTAssertTrue(presented.popoverPresentationController?.barButtonItem === vc.shareButton)
    }
}
