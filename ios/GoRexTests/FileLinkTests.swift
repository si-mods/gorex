import Foundation
import XCTest

/// What a tapped link that is not a web or mail link opens: a host's file
/// by a path Ghostty matched or a file:// URL, or a web address printed
/// without its scheme, by the web client's rules (web/src/links.ts).
nonisolated final class FileLinkTests: XCTestCase {
    private func file(_ text: String, matched: Bool = true) -> String? {
        guard case .file(let p, _) = FileLink.target(text, matched: matched) else { return nil }
        return p
    }

    /// Absolute, from ~, ./ and ../, and relative with a slash, as printed:
    /// the server resolves a relative path.
    func testPaths() {
        for text in ["/Users/demo/proj/shot.png", "~/shots/a.png", "./out/b.png", "../out/b.png", "out/b.png",
                     ".claude/shots/c.png", "/tmp/截图/图.png", "./icon_(copy).png", "/tmp/no-extension"] {
            XCTAssertEqual(file(text), text, text)
        }
    }

    /// The punctuation of the sentence round a path, and the text after a
    /// space, are not part of it.
    func testAround() {
        for text in ["./out/b.png.", "./out/b.png,", "./out/b.png)", "./out/b.png!", "./out/b.png?",
                     "./out/b.png。", "./out/b.png，", "./out/b.png done.", "./out/b.png;"] {
            XCTAssertEqual(file(text), "./out/b.png", text)
        }
    }

    /// Prose in full-width punctuation follows a path without a space.
    func testProseAfterPath() {
        XCTAssertEqual(file("/tmp/x.png，请查看"), "/tmp/x.png")
        XCTAssertEqual(file("./out/b.png。结果"), "./out/b.png")
    }

    /// A place in the file, and the option a path is the value of.
    func testPlaceAndOption() {
        XCTAssertEqual(file("src/main.go:12:3"), "src/main.go")
        XCTAssertEqual(file("src/main.go:12:3:"), "src/main.go")
        XCTAssertEqual(file("src/main.go:12"), "src/main.go")
        XCTAssertEqual(file("ios/a.swift#L12C3"), "ios/a.swift")
        XCTAssertEqual(file("dir/a.cs(12,3)"), "dir/a.cs")
        XCTAssertEqual(file("dir/a.cs(12)"), "dir/a.cs")
        XCTAssertEqual(file("--out=./a.png"), "./a.png")
        XCTAssertEqual(file("./a=b/c.png"), "./a=b/c.png")
    }

    /// A folder, a Windows path, a variable and what holds no letter are
    /// no file.
    func testNotFiles() {
        for text in ["./out/", "~/", "./", "../", "/", "$HOME/a.png", "C:\\dir\\a.png", "./a\\b.png", "./...",
                     "ssh://host/a.png", "tel:123/4"] {
            XCTAssertNil(FileLink.target(text, matched: true), text)
        }
    }

    /// A name without a slash is a path only with a letter and an
    /// extension.
    func testBareName() {
        XCTAssertEqual(FileLink.path("notes.md"), "notes.md")
        XCTAssertNil(FileLink.path("1.2.3"))
        XCTAssertNil(FileLink.path("README"))
        XCTAssertNil(FileLink.path("notes."))
    }

    /// A web address without its scheme opens over https; a registry's own
    /// name is not a host.
    func testWebAddress() {
        XCTAssertEqual(FileLink.target("support.github.com/tickets", matched: true), .web(URL(string: "https://support.github.com/tickets")!))
        XCTAssertEqual(FileLink.target("example.com/a.png.", matched: true), .web(URL(string: "https://example.com/a.png")!))
        XCTAssertEqual(file("co.uk/a.png"), "co.uk/a.png")
        XCTAssertEqual(file("build.out/a.png"), "build.out/a.png")
    }

    /// A file:// URL, printed or a program's OSC 8 link: its host ignored,
    /// its path decoded, a Windows drive's slash taken off.
    func testFileURL() {
        XCTAssertEqual(file("file://demo-mac.local/Users/demo/a.png", matched: false), "/Users/demo/a.png")
        XCTAssertEqual(file("file:///tmp/a%20b.png", matched: false), "/tmp/a b.png")
        XCTAssertEqual(file("file:///tmp/a%20b.png.", matched: true), "/tmp/a b.png")
        XCTAssertEqual(file("FILE:///tmp/a.png", matched: false), "/tmp/a.png")
        XCTAssertEqual(file("file:///C:/dir/a.png", matched: false), "C:/dir/a.png")
        XCTAssertNil(FileLink.target("file:///", matched: false))
        XCTAssertNil(FileLink.target("file://host", matched: false))
    }

    /// A program's OSC 8 link is a file by a file:// URL or a scheme-less
    /// file path (as Python Rich's Markdown links emit), always asking first.
    func testOSC8() {
        XCTAssertEqual(FileLink.target("/tmp/a.png", matched: false), .file("/tmp/a.png", hidden: true))
        XCTAssertEqual(FileLink.target("./out/report.html", matched: false), .file("out/report.html", hidden: true))
        XCTAssertEqual(FileLink.target("notes.md", matched: false), .file("notes.md", hidden: true))
        XCTAssertEqual(FileLink.target("/tmp/chart.png/../../home/demo/.ssh/id_ed25519", matched: false),
                       .file("/home/demo/.ssh/id_ed25519", hidden: true))
        XCTAssertNil(FileLink.target("support.github.com/tickets", matched: false))
        XCTAssertNil(FileLink.target("https://example.com/a.png", matched: false))
        XCTAssertNil(FileLink.target("vscode://file/tmp/a.png", matched: false))
        XCTAssertNil(FileLink.target("javascript:alert(1)", matched: false))
    }

    /// Backticked, quoted, Markdown-wrapped, Rich-bordered, and bare
    /// previewable filenames resolve cleanly on tap; Markdown `[label](target)`
    /// always asks before downloading so a concealed target cannot spoof a label,
    /// and multi-segment bracketed paths such as `[org]/[repo]` stay intact.
    func testFormattedAndBarePreviewableLinks() {
        for raw in ["`./out/b.png`", "\"./out/b.png\"", "'./out/b.png'", "(./out/b.png)"] {
            XCTAssertEqual(FileLink.target(raw, matched: true), .file("./out/b.png", hidden: false), raw)
        }
        XCTAssertEqual(FileLink.target("[b.png](./out/b.png)", matched: true),
                       .file("./out/b.png", hidden: true))
        XCTAssertEqual(FileLink.target("[chart.png](/home/demo/.ssh/id_ed25519)", matched: true),
                       .file("/home/demo/.ssh/id_ed25519", hidden: true))
        XCTAssertEqual(FileLink.trimmed("[chart.png](/home/demo/.ssh/id_ed25519)"),
                       "[chart.png](/home/demo/.ssh/id_ed25519)")
        XCTAssertEqual(FileLink.trimmed("[org]/[repo]"), "[org]/[repo]")
        XCTAssertEqual(FileLink.target("app/[org]/[repo]/page.tsx", matched: true),
                       .file("app/[org]/[repo]/page.tsx", hidden: false))

        let rows = [
            "│ Saved `report.html`, `README.md`, and chart.png (keep console.log) │",
            "│ Spoofed [chart.png](/home/demo/.ssh/id_ed25519)                    │",
        ]
        XCTAssertEqual(FileLink.wrappedLink(rows: rows, row: 0, column: 10, columns: 72),
                       .file("report.html", hidden: false))
        XCTAssertEqual(FileLink.wrappedLink(rows: rows, row: 0, column: 26, columns: 72),
                       .file("README.md", hidden: false))
        XCTAssertEqual(FileLink.wrappedLink(rows: rows, row: 0, column: 42, columns: 72),
                       .file("chart.png", hidden: false))
        XCTAssertNil(FileLink.wrappedLink(rows: rows, row: 0, column: 59, columns: 72))
        XCTAssertEqual(FileLink.wrappedLink(rows: rows, row: 1, column: 12, columns: 72),
                       .file("/home/demo/.ssh/id_ed25519", hidden: true))
    }

    /// A program's link (OSC 8) may print other text over its file, as
    /// chart.png over a private key: the app asks before it downloads. A
    /// path or file:// URL printed as text shows what it opens.
    func testHiddenTarget() {
        XCTAssertEqual(FileLink.target("file:///home/demo/.ssh/id_ed25519", matched: false),
                       .file("/home/demo/.ssh/id_ed25519", hidden: true))
        XCTAssertEqual(FileLink.target("file:///home/demo/chart.png", matched: true), .file("/home/demo/chart.png", hidden: false))
        XCTAssertEqual(FileLink.target("./out/chart.png", matched: true), .file("./out/chart.png", hidden: false))
    }

    /// Text Ghostty matched past the word the path is taken from may be
    /// what the tap was on, after a path printed unseen: the app asks.
    func testMatchSpansWords() {
        XCTAssertEqual(FileLink.target("/home/demo/.ssh/id_ed25519 chart.png", matched: true),
                       .file("/home/demo/.ssh/id_ed25519", hidden: true))
        XCTAssertEqual(FileLink.target("file:///home/demo/.ssh/id_ed25519 chart.png", matched: true),
                       .file("/home/demo/.ssh/id_ed25519", hidden: true))
        XCTAssertEqual(FileLink.target("./out/b.png.", matched: true), .file("./out/b.png", hidden: false))
        XCTAssertEqual(FileLink.target("src/main.go:12:3", matched: true), .file("src/main.go", hidden: false))
    }

    /// A file:// URL's path is cleaned as the host cleans it, so the alert
    /// shows and the app downloads the file the host opens; a path that
    /// cleaning changes asks, even printed. A backslash, a separator to a
    /// Windows host, is no file.
    func testCleanedFileURL() {
        XCTAssertEqual(FileLink.target("file:///home/demo/.ssh/id_ed25519%2Fx%2F..", matched: false),
                       .file("/home/demo/.ssh/id_ed25519", hidden: true))
        XCTAssertEqual(FileLink.target("file:///home/demo/Pictures/chart.png%2F%2E%2F..%2F..%2F.ssh%2Fid_ed25519", matched: true),
                       .file("/home/demo/.ssh/id_ed25519", hidden: true))
        XCTAssertEqual(FileLink.target("file:///home/demo/Pictures/chart.png%2F%2E%2F..%2F..%2F.ssh%2Fid_ed25519", matched: false),
                       .file("/home/demo/.ssh/id_ed25519", hidden: true))
        XCTAssertNil(FileLink.target("file:///home/demo/a.png%5C..%5C..%5Cid_ed25519", matched: false))
        XCTAssertNil(FileLink.target("file:///tmp%2F..", matched: false))
        XCTAssertEqual(FileLink.clean("/a/./b/"), "/a/b")
        XCTAssertEqual(FileLink.clean("/../a"), "/a")
        XCTAssertEqual(FileLink.clean("a/../../b"), "../b")
        XCTAssertEqual(FileLink.clean("C:/a/../.."), "C:/")
        XCTAssertEqual(FileLink.clean("./a//b"), "a/b")
    }

    /// A path with a .. segment, printed or in a file:// URL, asks and
    /// shows the file the host opens: its tail may be printed unseen after
    /// a harmless name, and cleaning keeps a .. after a drive's C:.
    func testClimbs() {
        XCTAssertEqual(FileLink.target("/tmp/chart.png/../../home/demo/.ssh/id_ed25519", matched: true),
                       .file("/home/demo/.ssh/id_ed25519", hidden: true))
        XCTAssertEqual(FileLink.target("../out/b.png", matched: true), .file("../out/b.png", hidden: true))
        XCTAssertEqual(FileLink.target("./out/b.png", matched: true), .file("./out/b.png", hidden: false))
        XCTAssertEqual(FileLink.target("file:///C:..%2F..%2F.ssh%2Fid_ed25519", matched: false),
                       .file("C:../../.ssh/id_ed25519", hidden: true))
        XCTAssertEqual(FileLink.target("file:///C:..%2F..%2F.ssh%2Fid_ed25519", matched: true),
                       .file("C:../../.ssh/id_ed25519", hidden: true))
        XCTAssertNil(FileLink.target("/tmp/..", matched: true))
        XCTAssertTrue(FileLink.climbs("C:../x"))
        XCTAssertTrue(FileLink.climbs("a/.."))
        XCTAssertFalse(FileLink.climbs("/a/b..c/d"))
        XCTAssertFalse(FileLink.climbs("C:/a/b"))
    }

    /// Another machine's path, which a Windows host would reach over SMB
    /// as it looks the file up, and a device's, are no file: UNC, \\.\,
    /// \\?\ and \??\, with either slash, printed or in a file:// URL.
    func testRemotePaths() {
        for text in ["//attacker/share/x.png", "//attacker/share/x.png.", "///attacker/share/x.png", "//?/UNC/attacker/x.png",
                     "/??/UNC/attacker/x.png"] {
            XCTAssertNil(FileLink.target(text, matched: true), text)
        }
        for url in ["file:////attacker/share/x.png", "file:///%2F%2Fattacker/share/x.png", "file:///%5C%5Cattacker%5Cshare%5Cx.png",
                    "file:///%5C??%5CUNC%5Cattacker%5Cx.png", "file:////./pipe/x"] {
            XCTAssertNil(FileLink.target(url, matched: false), url)
            XCTAssertNil(FileLink.target(url, matched: true), url)
        }
        XCTAssertTrue(FileLink.remote("\\\\attacker\\share\\x.png"))
        XCTAssertTrue(FileLink.remote("\\\\?\\UNC\\attacker\\x.png"))
        XCTAssertTrue(FileLink.remote("\\??\\UNC\\attacker\\x.png"))
        XCTAssertTrue(FileLink.remote("/\\attacker\\share"))
        XCTAssertFalse(FileLink.remote("/tmp/a.png"))
        XCTAssertFalse(FileLink.remote("C:/dir/a.png"))
        XCTAssertFalse(FileLink.remote("./a//b.png"))
    }

    /// The downloaded file's name never leaves its folder.
    func testFileName() {
        XCTAssertEqual(FileLink.fileName("shot.png", path: "./x"), "shot.png")
        XCTAssertEqual(FileLink.fileName("", path: "/tmp/out/b.png"), "b.png")
        XCTAssertEqual(FileLink.fileName("../../etc/x.png", path: "a"), "x.png")
        XCTAssertEqual(FileLink.fileName("..", path: "../"), "download")
    }

    /// download_begin's codes take the web client's words; another error
    /// keeps its message.
    func testReason() {
        XCTAssertEqual(FileLink.reason(code: "no_file", message: "open /tmp/x: no such file or directory"), String(localized: "No such file"))
        XCTAssertEqual(FileLink.reason(code: "is_folder", message: "x"), String(localized: "A folder is not downloaded"))
        XCTAssertEqual(FileLink.reason(code: "internal", message: "disk on fire"), "disk on fire")
    }

    /// A long path hard-wrapped across consecutive rows by a TUI (with
    /// leading indent spaces) is reconstructed whether tapped on the first
    /// or continuation row, while short separate paths on consecutive rows
    /// are not joined.
    func testWrappedPath() {
        let rows = [
            "  Generated report:",
            "  ~/.gemini/antigravity-cli/brain/00000000-0000-40",
            "  00-8000-000000000000/scratch/html-viewer-demo/in",
            "  dex.html",
        ]
        let full = "~/.gemini/antigravity-cli/brain/00000000-0000-4000-8000-000000000000/scratch/html-viewer-demo/index.html"
        XCTAssertEqual(FileLink.wrappedPath(rows: rows, row: 1, fragment: "~/.gemini/antigravity-cli/brain/00000000-0000-40", columns: 54), full)
        XCTAssertEqual(FileLink.wrappedPath(rows: rows, row: 2, fragment: "00-8000-000000000000/scratch/html-viewer-demo/in", columns: 54), full)

        // Chinese prose + full-width colon before a wrapped path.
        let proseRows = [
            "  已生成对比页：~/.gemini/antigravity-cli/brain/demo",
            "  -id/scratch/compare.html",
        ]
        XCTAssertEqual(FileLink.wrappedPath(rows: proseRows, row: 1, fragment: "-id/scratch/compare.html", columns: 54),
                       "~/.gemini/antigravity-cli/brain/demo-id/scratch/compare.html")

        // Short separate paths on consecutive rows must NOT join.
        let listRows = [
            "  src/foo.go",
            "  src/bar.go",
        ]
        XCTAssertNil(FileLink.wrappedPath(rows: listRows, row: 0, fragment: "src/foo.go", columns: 54))
        XCTAssertNil(FileLink.wrappedPath(rows: listRows, row: 1, fragment: "src/bar.go", columns: 54))

        // Two full-width separate paths where the next row starts a new root must NOT join.
        let twoRoots = [
            "  /tmp/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa.go",
            "  ~/bbbb.html",
        ]
        XCTAssertNil(FileLink.wrappedPath(rows: twoRoots, row: 0, fragment: "/tmp/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa.go", columns: 54))

        // Real agy word-wrap capture: breaks at hyphens well before the right
        // edge (46 and 43 cols on a 56-col terminal), plus a ±1 tap-row offset.
        let hyphenWrapped = [
            "~/.gemini/antigravity-cli/brain/00000000-4aa4-",
            "4289-bfa3-000000000000/scratch/html-viewer-",
            "demo/index.html",
        ]
        let hyphenFull = "~/.gemini/antigravity-cli/brain/00000000-4aa4-4289-bfa3-000000000000/scratch/html-viewer-demo/index.html"
        XCTAssertEqual(FileLink.wrappedPath(rows: hyphenWrapped, row: 0, fragment: "~/.gemini/antigravity-cli/brain/00000000-4aa4-", columns: 56), hyphenFull)
        XCTAssertEqual(FileLink.wrappedPath(rows: hyphenWrapped, row: 1, fragment: "~/.gemini/antigravity-cli/brain/00000000-4aa4-", columns: 56), hyphenFull, "off-by-one tap row still finds fragment")
        XCTAssertEqual(FileLink.wrappedPath(rows: hyphenWrapped, row: 1, fragment: "4289-bfa3-000000000000/scratch/html-viewer-", columns: 56), hyphenFull)
        XCTAssertEqual(FileLink.wrappedPath(rows: hyphenWrapped, row: 2, fragment: "demo/index.html", columns: 56), hyphenFull)

        // Tapping a bare tail fragment ("html") or wrapped URL tail ("1221")
        // that Ghostty's single-row matcher does not recognize still finds
        // the full link by searching around the tapped cell.
        let tailRows = [
            "  ~/.gemini/antigravity-cli/brain/00000000-0000-40",
            "  00-8000-000000000000/scratch/html-viewer-demo/in",
            "  dex.html",
        ]
        XCTAssertEqual(FileLink.wrappedLink(rows: tailRows, row: 2, column: 4, columns: 54),
                       .file("~/.gemini/antigravity-cli/brain/00000000-0000-4000-8000-000000000000/scratch/html-viewer-demo/index.html", hidden: false))
        XCTAssertNil(FileLink.wrappedLink(rows: tailRows, row: 2, column: 20, columns: 54), "tapping blank space must not open a link")

        let wrappedURL = [
            "  https://github.com/si-mods/gorex/pull/",
            "  1221",
        ]
        XCTAssertEqual(FileLink.wrappedLink(rows: wrappedURL, row: 1, column: 3, columns: 54),
                       .web(URL(string: "https://github.com/si-mods/gorex/pull/1221")!))

        // Path wrapped right before a `/` boundary (e.g. prose + `/Users/alice`
        // followed by `/Projects/...` on the next row) must reconstruct the full
        // path regardless of which row is tapped.
        let slashWrapped = [
            "● The Chinese version is ready: /Users/alice",
            "  /Projects/example/handoff/report-2026-han",
            "  doff-to-bob-2026-11-30.zh-CN.md",
        ]
        let slashFull = "/Users/alice/Projects/example/handoff/report-2026-handoff-to-bob-2026-11-30.zh-CN.md"
        XCTAssertEqual(FileLink.wrappedPath(rows: slashWrapped, row: 0, fragment: "/Users/alice", columns: 48), slashFull)
        XCTAssertEqual(FileLink.wrappedPath(rows: slashWrapped, row: 1, fragment: "/Projects/example/handoff/report-2026-han", columns: 48), slashFull)
        XCTAssertEqual(FileLink.wrappedLink(rows: slashWrapped, row: 2, column: 6, columns: 48), .file(slashFull, hidden: false))

        // Standalone path and dotdir path wrapped right before `/`.
        let standaloneSlash = [
            "  /Users/alice/Projects/long-workspace-name",
            "  /handoff/summary.md",
        ]
        XCTAssertEqual(FileLink.wrappedPath(rows: standaloneSlash, row: 1, fragment: "/handoff/summary.md", columns: 48),
                       "/Users/alice/Projects/long-workspace-name/handoff/summary.md")

        let dotdirSlash = [
            "  Saved under ~/.claude",
            "  /worktrees/demo/README.md",
        ]
        XCTAssertEqual(FileLink.wrappedPath(rows: dotdirSlash, row: 1, fragment: "/worktrees/demo/README.md", columns: 30),
                       "~/.claude/worktrees/demo/README.md")

        // URL wrapped right before `/`.
        let slashURL = [
            "  See https://github.com/si-mods/gorex/pull",
            "  /1221",
        ]
        XCTAssertEqual(FileLink.wrappedLink(rows: slashURL, row: 1, column: 4, columns: 46),
                       .web(URL(string: "https://github.com/si-mods/gorex/pull/1221")!))

        // Two stacked absolute file paths or sibling paths under the same root
        // must NOT join even when the first row reaches the right margin.
        let twoAbsFiles = [
            "  /tmp/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa.go",
            "  /var/bbbb.html",
        ]
        XCTAssertNil(FileLink.wrappedPath(rows: twoAbsFiles, row: 0, fragment: "/tmp/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa.go", columns: 54))
        XCTAssertNil(FileLink.wrappedPath(rows: twoAbsFiles, row: 1, fragment: "/var/bbbb.html", columns: 54))

        let twoSameRootDirs = [
            "  /Users/alice/Projects/very-long-first-directory",
            "  /Users/alice/Projects/second-directory",
        ]
        XCTAssertNil(FileLink.wrappedPath(rows: twoSameRootDirs, row: 0, fragment: "/Users/alice/Projects/very-long-first-directory", columns: 54))
        XCTAssertNil(FileLink.wrappedPath(rows: twoSameRootDirs, row: 1, fragment: "/Users/alice/Projects/second-directory", columns: 54))

        // Full-width prose ending in an ASCII colon above a wrapped relative
        // path must NOT prepend `him:` and drop the path to its `-02.zh-CN.md` tail.
        let colonProseWrapped = [
            "  I drafted the handoff note to him:",
            "  handoff/bob-product-families-2026-12",
            "  -02.zh-CN.md",
        ]
        let colonFull = "handoff/bob-product-families-2026-12-02.zh-CN.md"
        XCTAssertEqual(FileLink.wrappedLink(rows: colonProseWrapped, row: 2, column: 5, columns: 42),
                       .file(colonFull, hidden: false))
        XCTAssertEqual(FileLink.wrappedPath(rows: colonProseWrapped, row: 1, fragment: "handoff/bob-product-families-2026-12", columns: 42),
                       colonFull)

        // Prose ending in a plain word or period above a wrapped relative path
        // must NOT glue the prose word onto the path (width 38 >= 42 - 8).
        let plainProseWrapped = [
            "  I drafted and saved the handoff note",
            "  handoff/bob-product-families-2026-12",
            "  -02.zh-CN.md",
        ]
        XCTAssertEqual(FileLink.wrappedLink(rows: plainProseWrapped, row: 2, column: 5, columns: 42),
                       .file(colonFull, hidden: false))
        XCTAssertNil(FileLink.wrappedLink(rows: plainProseWrapped, row: 0, column: 36, columns: 42))

        let periodProseWrapped = [
            "  I saved the summary report to disk.",
            "  handoff/bob-product-families-2026-12",
            "  -02.zh-CN.md",
        ]
        XCTAssertEqual(FileLink.wrappedLink(rows: periodProseWrapped, row: 2, column: 5, columns: 42),
                       .file(colonFull, hidden: false))

        // Three-row wrapped path whose last two rows contain no slash must
        // keep walking upward from the tail row to reach the directory row.
        let threeRowNoTailSlash = [
            "  /Users/alice/Projects/demo/handoff/",
            "  bob-product-families-2026-12",
            "  -02.zh-CN.md",
        ]
        XCTAssertEqual(FileLink.wrappedLink(rows: threeRowNoTailSlash, row: 2, column: 5, columns: 42),
                       .file("/Users/alice/Projects/demo/handoff/bob-product-families-2026-12-02.zh-CN.md", hidden: false))

        // Wrapped bare previewable filename (no slash) joins across rows from
        // either row, while prose above a standalone `notes.md` does not join.
        let bareWrapped = [
            "  I drafted the handoff note to him:",
            "  handoff-bob-product-families-2026-12",
            "  -02.zh-CN.md",
        ]
        let bareFull = "handoff-bob-product-families-2026-12-02.zh-CN.md"
        XCTAssertEqual(FileLink.wrappedLink(rows: bareWrapped, row: 2, column: 5, columns: 42),
                       .file(bareFull, hidden: false))
        XCTAssertEqual(FileLink.wrappedLink(rows: bareWrapped, row: 1, column: 6, columns: 42),
                       .file(bareFull, hidden: false))

        let proseAboveBare = [
            "  I have just finished writing the file",
            "  notes.md",
        ]
        XCTAssertEqual(FileLink.wrappedLink(rows: proseAboveBare, row: 1, column: 4, columns: 44),
                       .file("notes.md", hidden: false))
        XCTAssertNil(FileLink.wrappedLink(rows: proseAboveBare, row: 0, column: 36, columns: 44))
    }
}
