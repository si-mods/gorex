import Foundation

/// What a tapped link that is not a web or mail link opens, as the desktop
/// and the web client find it (web/src/links.ts, docs/WEB-001-open-files.md): a
/// file of the host, by a path Ghostty matched in the text or by a file://
/// URL, or a web address printed without its scheme. Ghostty matches only
/// paths with a slash, so a bare file name, as notes.md, is no link here.
nonisolated enum FileLink {
    enum Target: Equatable {
        /// The path to ask the host for, as printed: the server resolves a
        /// relative one against the directory of the session's program.
        /// Hidden when the text tapped need not show it: a program's link
        /// (OSC 8) may print chart.png over file:///home/u/.ssh/id_ed25519,
        /// so the app asks before it downloads.
        case file(String, hidden: Bool)
        case web(URL)
    }

    /// The target of a link Ghostty found in the text, else of a program's
    /// OSC 8 link (a file:// URL or a scheme-less file path such as Python
    /// Rich's Markdown links, which always asks before downloading).
    static func target(_ text: String, matched: Bool) -> Target? {
        guard matched else { return osc8Target(text) }
        // A word ends at a space or at the full-width punctuation of prose
        // (web/src/links.ts proseDelimiters), which has no space round it.
        let rawWord = trimmed(String(text.prefix { !$0.isWhitespace && !proseDelimiters.contains($0) }))
        // Text Ghostty matched past the word may be what the tap was on: a
        // program can print the path unseen (SGR 8, or in the background's
        // color) and a harmless name after it, so the app asks.
        var spans = rawWord != trimmed(text.trimmingCharacters(in: .whitespacesAndNewlines))
        var word = rawWord
        // A Markdown inline link [label](target) may show any label (or hide
        // part of the text via SGR 8), so it always asks with the cleaned path.
        if let mdTarget = unwrapMarkdownTarget(rawWord) {
            word = trimmed(mdTarget)
            spans = true
        }
        if word.lowercased().hasPrefix("file:") { return fileURLTarget(word, hidden: spans) }
        guard !word.contains("://"), let path = path(word) else { return nil }
        if webPath(path), let url = URL(string: "https://" + path) { return .web(url) }
        // A path that climbs (/tmp/chart.png/../../home/u/.ssh/id_ed25519,
        // its tail printed unseen) or came from [label](target) asks, and
        // shows the cleaned file the host opens.
        guard climbs(path) || spans else { return .file(path, hidden: false) }
        if climbs(path) {
            let c = clean(path)
            guard c != "/", c != "." else { return nil }
            return .file(c, hidden: true)
        }
        return .file(path, hidden: true)
    }

    /// Extracts the target of a Markdown inline link `[label](target)` or
    /// `![label](target)`, returning nil for plain paths.
    private static func unwrapMarkdownTarget(_ s: String) -> String? {
        guard (s.hasPrefix("[") || s.hasPrefix("![")),
              let mid = s.range(of: "]("),
              s.hasSuffix(")") else { return nil }
        let inner = s[mid.upperBound..<s.index(before: s.endIndex)]
        return inner.isEmpty ? nil : String(inner)
    }

    /// An OSC 8 hyperlink's file target: a file:// URL or a scheme-less file
    /// path (as Rich / Textual Markdown links emit), always marked hidden so
    /// the app confirms the real host path before downloading.
    private static func osc8Target(_ text: String) -> Target? {
        if text.lowercased().hasPrefix("file:") {
            return fileURLTarget(text, hidden: true)
        }
        guard !text.isEmpty,
              !text.contains(where: \.isWhitespace),
              !text.contains(":"),
              let p = path(text),
              !webPath(p) else { return nil }
        let c = clean(p)
        guard c != "/", c != "." else { return nil }
        return .file(c, hidden: true)
    }

    /// Whether a path has a .. segment, after a Windows drive's C: too
    /// (C:../x climbs, and cleaning keeps it).
    static func climbs(_ path: String) -> Bool {
        var rest = Substring(path)
        let chars = Array(path)
        if chars.count >= 2, chars[1] == ":", chars[0].isASCII, chars[0].isLetter { rest = rest.dropFirst(2) }
        return rest.split(separator: "/", omittingEmptySubsequences: false).contains("..")
    }

    /// A file:// URL's file, by its path cleaned (clean): what is shown and
    /// downloaded is the file the host opens, and a path that cleaning
    /// changes (dot segments that push the file out of the alert's view),
    /// or that climbs (a decoded %2F.., C:..), is hidden, so the app asks.
    private static func fileURLTarget(_ url: String, hidden: Bool) -> Target? {
        guard let p = fileURLPath(url) else { return nil }
        let c = clean(p)
        guard c != "/", c != "." else { return nil }
        return .file(c, hidden: hidden || c != p || climbs(p))
    }

    /// A path cleaned lexically as Go's path/filepath.Clean does on the
    /// host: empty and . segments dropped, .. taking the segment before
    /// it off (none above the root), a trailing slash gone; a Windows
    /// drive (C:) stays in front.
    static func clean(_ path: String) -> String {
        var vol = "", rest = Substring(path)
        let chars = Array(path)
        if chars.count >= 2, chars[1] == ":", chars[0].isASCII, chars[0].isLetter {
            vol = String(path.prefix(2))
            rest = rest.dropFirst(2)
        }
        let rooted = rest.hasPrefix("/")
        var out: [Substring] = []
        for seg in rest.split(separator: "/", omittingEmptySubsequences: true) {
            if seg == "." { continue }
            if seg == ".." {
                if let last = out.last, last != ".." { out.removeLast() } else if !rooted { out.append(seg) }
                continue
            }
            out.append(seg)
        }
        let body = (rooted ? "/" : "") + out.joined(separator: "/")
        return vol + (body.isEmpty ? "." : body)
    }

    /// The full-width punctuation of prose and TUI box-drawing borders, which
    /// have no space round a path; the gallery's scanner splits words at it too.
    static let proseDelimiters = Set("，。；：！？、（）【】《》「」『』│┃║╭╮╯╰┌┐└┘├┤┬┴┼─━═")

    /// The path a matched word prints, without the place in the file
    /// (main.go:12:3, main.cs(12,3), a.swift#L12C3) and the name of the option or
    /// variable it is the value of (--out=a/b.png); nil for a folder's (a
    /// trailing /), one written with backslashes, a variable's ($HOME/x,
    /// which the host does not expand), another machine's (remote) and
    /// what holds no letter or digit.
    /// A name without a slash needs a letter and an extension, so that
    /// version 1.2.3 is none.
    static func path(_ word: String) -> String? {
        var s = Substring(word)
        if let eq = s.firstIndex(of: "="), !s[..<eq].contains("/") { s = s[s.index(after: eq)...] }
        var p = String(s).replacing(#/(?::\d+(?::\d+)?|\(\d+(?:,\d+)?\)|#L\d+(?:C\d+)?)$/#, with: "")
        p = trimmed(p)
        guard !p.isEmpty, !p.hasSuffix("/"), !p.hasPrefix("$"), !remote(p),
              !p.contains(where: { $0 == "\\" || $0 == ":" || $0 == "\0" }),
              p.contains(where: { $0.isLetter || $0.isNumber }) else { return nil }
        if !p.contains("/") {
            guard p.contains(where: \.isLetter), let dot = p.lastIndex(of: "."), p.index(after: dot) != p.endIndex else { return nil }
        }
        return p
    }

    /// The path a file:// URL names on the host, as the desktop's download
    /// reads it: the host part ignored, the path decoded, and a Windows
    /// drive's leading slash taken off (file:///C:/x is C:/x); nil for
    /// another URL, one without a path, one with a backslash (a separator
    /// to a Windows host, which could climb out unseen) or one of another
    /// machine (remote).
    static func fileURLPath(_ text: String) -> String? {
        guard text.lowercased().hasPrefix("file://"), let url = URL(string: text) else { return nil }
        var p = url.path(percentEncoded: false)
        let chars = Array(p)
        if chars.count > 2, chars[2] == ":" { p.removeFirst() }
        return p.isEmpty || p == "/" || p.contains("\\") || remote(p) ? nil : p
    }

    /// Whether a path names another machine or a device, not a file of the
    /// host's disks, as Windows reads it: a UNC path (//server/share,
    /// \\server\share), a device's (\\.\, \\?\) or an NT one (\??\), with
    /// either slash. A Windows host's stat of //attacker/share/x.png would
    /// reach that SMB server and hand it the user's NTLM hash.
    static func remote(_ path: String) -> Bool {
        let p = path.replacing("\\", with: "/")
        return p.hasPrefix("//") || p.hasPrefix("/??/")
    }

    /// A word without surrounding quotes, backticks, enclosing brackets,
    /// sentence-ending punctuation, or closing brackets it did not open.
    static func trimmed(_ text: String) -> String {
        var s = text
        let closePairs: [Character: Character] = [")": "(", "]": "[", "}": "{"]
        let wrapPairs: [Character: Character] = ["(": ")", "[": "]", "{": "}"]
        while let c = s.last {
            if ".,;:!?'\"".contains(c) || c == "`" || c == ">" || (!c.isASCII && c.isPunctuation) {
                s.removeLast()
            } else if let open = closePairs[c], s.count(where: { $0 == c }) > s.count(where: { $0 == open }) {
                s.removeLast()
            } else {
                break
            }
        }
        while let first = s.first {
            if "'\"`<".contains(first) {
                s.removeFirst()
            } else if let close = wrapPairs[first], s.count >= 2, s.last == close, outerPairSpansAll(s, open: first, close: close) {
                s.removeFirst()
                s.removeLast()
            } else if let close = wrapPairs[first],
                      s.count(where: { $0 == first }) > s.count(where: { $0 == close }) {
                s.removeFirst()
            } else {
                break
            }
        }
        while let c = s.last, "'\"`>".contains(c) {
            s.removeLast()
        }
        return s
    }

    /// Whether the opening bracket at `s.startIndex` stays open until the
    /// matching closing bracket at the end (so `[org]/[repo]` is preserved).
    private static func outerPairSpansAll(_ s: String, open: Character, close: Character) -> Bool {
        var depth = 0
        let lastIdx = s.index(before: s.endIndex)
        var idx = s.startIndex
        while idx < lastIdx {
            let c = s[idx]
            if c == open {
                depth += 1
            } else if c == close {
                depth -= 1
                if depth == 0 { return false }
            }
            idx = s.index(after: idx)
        }
        return depth == 1 && s[lastIdx] == close
    }

    /// Whether a bare filename (without a slash) has a previewable document or
    /// image extension so tapping `report.html`, `README.md`, or `chart.png`
    /// streams and previews it without matching arbitrary code identifiers.
    static func isPreviewableFile(_ path: String) -> Bool {
        if HTMLResourcePath.isHTML(path) || MarkdownHTML.isMarkdown(path) { return true }
        guard !path.isEmpty, !path.hasSuffix("/"), !path.hasSuffix("\\") else { return false }
        let name = path.split(whereSeparator: { $0 == "/" || $0 == "\\" }).last.map(String.init) ?? ""
        guard let dot = name.lastIndex(of: "."), dot != name.startIndex else { return false }
        switch name[name.index(after: dot)...].lowercased() {
        case "png", "jpg", "jpeg", "gif", "webp", "svg", "bmp", "ico", "avif", "heic", "heif", "tif", "tiff", "pdf":
            return true
        default:
            return false
        }
    }

    /// Whether a path reads as a web address without its scheme, as
    /// support.github.com/tickets: its first part a host name under a
    /// top-level domain, and not a registry's own name such as co.uk.
    static func webPath(_ path: String) -> Bool {
        guard let slash = path.firstIndex(of: "/") else { return false }
        let name = path[..<slash].lowercased()
        let labels = name.split(separator: ".", omittingEmptySubsequences: false)
        guard labels.count > 1, let tld = labels.last, tlds.contains(String(tld)) else { return false }
        return !(labels.count == 2 && tld.count == 2 && registryNames.contains(String(labels[0])))
    }

    /// The name a downloaded file takes in its own folder: the host's name
    /// for it, else the path's last part, never one that leaves the folder.
    static func fileName(_ name: String, path: String) -> String {
        for n in [name, path] {
            let last = n.split(whereSeparator: { $0 == "/" || $0 == "\\" }).last.map(String.init) ?? ""
            if !last.isEmpty, last != ".", last != ".." { return last }
        }
        return "download"
    }

    /// The words for download_begin's error codes, as the web client's
    /// (web/src/files.ts errorText); else the error's own message.
    static func reason(code: String, message: String) -> String {
        switch code {
        case "no_file": String(localized: "No such file")
        case "is_folder": String(localized: "A folder is not downloaded")
        case "not_regular": String(localized: "Not a regular file")
        case "denied": String(localized: "Permission denied")
        case "too_large": String(localized: "Too large")
        case "not_supported": String(localized: "The host does not send files")
        default: message
        }
    }

    /// The top-level domains a web address without its scheme may end in,
    /// as the web client's (web/src/links.ts tlds): every two-letter
    /// country code of the public suffix list, and common generic ones.
    private static let tlds: Set<String> = Set((
        "ac ad ae af ag ai al am ao aq ar as at au aw ax az ba bb bd be bf bh bi bj bm bn bo br bs bt bv bw by bz ca cc cd cf cg ch ci " +
        "cl cm cn co cr cu cv cw cx cy cz de dj dk dm do dz ec ee eg es et eu fi fj fm fo fr ga gb gd ge gf gg gh gi gl gm gn gp gq gr gs " +
        "gt gu gw gy hk hm hn hr ht hu id ie il im in io iq ir is it je jo jp ke kg ki km kn kp kr kw ky kz la lb lc li lk lr ls lt lu lv " +
        "ly ma mc md me mg mh mk ml mn mo mp mq mr ms mt mu mv mw mx my mz na nc ne nf ng ni nl no nr nu nz om pa pe pf ph pk pl pm pn pr " +
        "ps pt pw py qa re ro rs ru rw sa sb sc sd sg sh si sj sk sl sm sn so sr ss st su sv sx sy sz tc td tf tg th tj tk tl tm tn to tr " +
        "tt tv tw tz ua ug uk us uy uz va vc ve vg vi vn vu wf ws ye yt za zm zw " +
        "com net org edu gov mil int info biz name pro mobi aero asia cat coop jobs museum tel travel post " +
        "dev app page blog cloud tech online site store shop xyz top live news ink wiki world space website club design digital " +
        "email link fun art icu vip work today run rocks one zone systems software solutions network media agency studio team " +
        "tools codes engineering services academy center chat social group global company host hosting moe google"
    ).split(separator: " ").map(String.init))

    /// Second-level names a country's registry keeps, as co.uk: a public
    /// suffix itself, not a host.
    private static let registryNames: Set<String> = ["ac", "co", "com", "edu", "go", "gob", "gov", "mil", "ne", "net", "nic", "or", "org"]

    /// TUI box-drawing border characters that may appear in row margins.
    private static let boxBorders = Set("│┃║╭╮╯╰┌┐└┘├┤┬┴┼─━═")

    /// Result of inspecting a tapped cell `(row, column)` and its adjacent
    /// rows when Ghostty's single-row matcher did not claim the tap.
    enum TappedLink: Equatable {
        /// Ordered, deduplicated file path candidates (most likely first) to
        /// verify against the host filesystem. `display` is the tapped
        /// single-row file path when that token itself looks like a file or
        /// previewable filename (shown on an all-miss alert); when `nil`, the
        /// tap was on non-file text and an all-miss falls through to a tap.
        case files([String], display: String?)
        /// A confirm-first single-row file target (e.g. `../foo.md` or
        /// `[label](target)`).
        case hiddenFile(String)
        case web(URL)
    }

    /// Maximum adjacent rows searched above or below the tapped row, and
    /// maximum file candidates probed against the host filesystem.
    private static let maxWrapSteps = 4
    private static let maxFileCandidates = 8

    /// Ordered, deduplicated candidate file paths spanning consecutive rows
    /// around `row` that include `fragment` (for a link Ghostty matched on
    /// `row`). Always ends with `fragment` as a fallback when not already
    /// listed, letting the host filesystem decide which wrapped span exists.
    static func fileCandidates(rows: [String], row: Int, fragment: String) -> [String] {
        guard !rows.isEmpty, !fragment.isEmpty else { return fragment.isEmpty ? [] : [fragment] }
        let isDelimiter: (Character) -> Bool = { $0.isWhitespace || proseDelimiters.contains($0) }

        // Locate the row nearest to `row` that contains `fragment` so a 1–2
        // row tap-coordinate rounding offset never misses the wrapped line.
        let clamped = min(max(row, 0), rows.count - 1)
        var anchorRow: Int?
        var anchorRange: Range<String.Index>?
        for delta in 0..<rows.count {
            let candidates = delta == 0 ? [clamped] : [clamped - delta, clamped + delta]
            for idx in candidates where rows.indices.contains(idx) {
                if let r = rows[idx].range(of: fragment) {
                    anchorRow = idx
                    anchorRange = r
                    break
                }
            }
            if anchorRow != nil { break }
        }
        guard let foundRow = anchorRow, let range = anchorRange else { return [fragment] }
        let line = rows[foundRow]

        var tokStart = range.lowerBound
        while tokStart > line.startIndex {
            let prev = line.index(before: tokStart)
            if isDelimiter(line[prev]) { break }
            tokStart = prev
        }
        var tokEnd = range.upperBound
        while tokEnd < line.endIndex, !isDelimiter(line[tokEnd]) {
            tokEnd = line.index(after: tokEnd)
        }

        let (above, below) = adjacentTokens(rows: rows, foundRow: foundRow, tokStart: tokStart, tokEnd: tokEnd)
        var out = rankedFileCandidates(center: line[tokStart..<tokEnd], above: above, below: below)
        if !out.contains(fragment) {
            if out.count >= maxFileCandidates { out[out.count - 1] = fragment } else { out.append(fragment) }
        }
        return out
    }

    /// Inspects the token at `(row, column)` and its adjacent wrapped rows for
    /// a web URL or ordered file path candidates (for example when the user
    /// taps the tail fragment `-02.zh-CN.md`, `dex.html`, or `1221` of a
    /// wrapped link that Ghostty's single-row matcher did not recognize).
    static func tappedLink(rows: [String], row: Int, column: Int, columns: Int) -> TappedLink? {
        guard columns > 0, rows.indices.contains(row), column >= 0 else { return nil }
        let isDelimiter: (Character) -> Bool = { $0.isWhitespace || proseDelimiters.contains($0) }
        let line = rows[row]
        guard let tapIndex = index(atDisplayColumn: column, in: line), !isDelimiter(line[tapIndex]) else {
            return nil
        }

        var tokStart = tapIndex
        while tokStart > line.startIndex {
            let prev = line.index(before: tokStart)
            if isDelimiter(line[prev]) { break }
            tokStart = prev
        }
        var tokEnd = line.index(after: tapIndex)
        while tokEnd < line.endIndex, !isDelimiter(line[tokEnd]) {
            tokEnd = line.index(after: tokEnd)
        }

        let center = line[tokStart..<tokEnd]
        let token = String(center)
        let (above, below) = adjacentTokens(rows: rows, foundRow: row, tokStart: tokStart, tokEnd: tokEnd)

        if let url = wrappedWebURL(rows: rows, foundRow: row, center: center, above: above, below: below, columns: columns) {
            return .web(url)
        }
        if let url = WebLink.url(token, matched: true) { return .web(url) }

        var singleRowPath: String?
        if let t = target(token, matched: true) {
            switch t {
            case .web(let u): return .web(u)
            case .file(let p, true) where p.contains("/") || isPreviewableFile(p):
                return .hiddenFile(p)
            case .file(let p, false) where p.contains("/") || isPreviewableFile(p):
                singleRowPath = p
            default: break
            }
        }

        let candidates = rankedFileCandidates(center: center, above: above, below: below)
        return candidates.isEmpty ? nil : .files(candidates, display: singleRowPath)
    }

    /// Collects the adjacent row-edge tokens that could structurally continue
    /// `rows[foundRow][tokStart..<tokEnd]` across wrapped rows (ignoring
    /// leading/trailing whitespace and TUI box-drawing borders).
    private static func adjacentTokens(
        rows: [String],
        foundRow: Int,
        tokStart: String.Index,
        tokEnd: String.Index
    ) -> (above: [Substring], below: [Substring]) {
        let isDelimiter: (Character) -> Bool = { $0.isWhitespace || proseDelimiters.contains($0) }
        let isMargin: (Character) -> Bool = { $0.isWhitespace || boxBorders.contains($0) }
        let line = rows[foundRow]

        var above: [Substring] = []
        var atRowStart = line[..<tokStart].allSatisfy(isMargin)
        var r = foundRow - 1
        while atRowStart, r >= max(0, foundRow - maxWrapSteps) {
            let prevLine = rows[r]
            var end = prevLine.endIndex
            while end > prevLine.startIndex {
                let before = prevLine.index(before: end)
                if !isMargin(prevLine[before]) { break }
                end = before
            }
            var start = end
            while start > prevLine.startIndex {
                let before = prevLine.index(before: start)
                if isDelimiter(prevLine[before]) { break }
                start = before
            }
            let prevTok = prevLine[start..<end]
            guard !prevTok.isEmpty else { break }
            above.append(prevTok)
            atRowStart = prevLine[..<start].allSatisfy(isMargin)
            r -= 1
        }

        var below: [Substring] = []
        var atRowEnd = line[tokEnd...].allSatisfy(isMargin)
        r = foundRow + 1
        while atRowEnd, r <= min(rows.count - 1, foundRow + maxWrapSteps) {
            let nextLine = rows[r]
            let afterMargin = nextLine.drop(while: isMargin)
            let nextTok = afterMargin.prefix(while: { !isDelimiter($0) })
            guard !nextTok.isEmpty else { break }
            below.append(nextTok)
            atRowEnd = afterMargin.dropFirst(nextTok.count).allSatisfy(isMargin)
            r += 1
        }

        return (above, below)
    }

    /// Generates, filters, ranks, and caps all valid file path candidates
    /// formed by contiguous row spans containing `center`.
    private static func rankedFileCandidates(
        center: Substring,
        above: [Substring],
        below: [Substring]
    ) -> [String] {
        struct Entry {
            let path: String
            let hasSlash: Bool
            let rowCount: Int
            let explicitRoot: Bool
            let up: Int
        }

        var entries: [Entry] = []
        var singleRowPath: String?
        for up in 0...above.count {
            for down in 0...below.count {
                var span = ""
                if up > 0 {
                    for tok in above[0..<up].reversed() { span += tok }
                }
                span += center
                if down > 0 {
                    for tok in below[0..<down] { span += tok }
                }
                guard case .file(let p, false) = target(span, matched: true),
                      p.contains("/") || isPreviewableFile(p) else { continue }
                if up == 0 && down == 0 { singleRowPath = p }
                let root = p.hasPrefix("/") || p.hasPrefix("~/") || p.hasPrefix("./")
                entries.append(Entry(path: p, hasSlash: p.contains("/"), rowCount: up + down + 1, explicitRoot: root, up: up))
            }
        }

        entries.sort { a, b in
            if a.hasSlash != b.hasSlash { return a.hasSlash }
            if a.rowCount != b.rowCount { return a.rowCount > b.rowCount }
            if a.explicitRoot != b.explicitRoot { return a.explicitRoot }
            return a.up > b.up
        }

        var seen: Set<String> = []
        var out: [String] = []
        for e in entries where seen.insert(e.path).inserted {
            out.append(e.path)
            if out.count == maxFileCandidates { break }
        }
        if let single = singleRowPath, !out.contains(single) {
            if out.count >= maxFileCandidates { out[out.count - 1] = single } else { out.append(single) }
        }
        return out
    }

    /// Reconstructs a web URL wrapped across adjacent rows around `foundRow`.
    /// Unlike file paths, URLs cannot be verified against the host filesystem,
    /// so rows only join across a URL wrap boundary (trailing `/ - _`, leading
    /// `/ ? & # -`, or near the right margin).
    private static func wrappedWebURL(
        rows: [String],
        foundRow: Int,
        center: Substring,
        above: [Substring],
        below: [Substring],
        columns: Int
    ) -> URL? {
        let isMargin: (Character) -> Bool = { $0.isWhitespace || boxBorders.contains($0) }
        let isClosingOrSentence: (Character) -> Bool = { ".,;!?)]}`'\"".contains($0) }
        let rowWrapped: (Int, Substring) -> Bool = { rowIdx, nextTok in
            let trimmed = String(rows[rowIdx].reversed().drop(while: isMargin).reversed())
            guard let last = trimmed.last, !nextTok.isEmpty else { return false }
            let nextClean = nextTok.drop(while: { "\"'`(<[".contains($0) })
            if nextClean.hasPrefix("http://") || nextClean.hasPrefix("https://") { return false }
            if last == "/" || last == "-" || last == "_" { return true }
            if isClosingOrSentence(last) { return false }
            if let first = nextTok.first, "/?&#-".contains(first) { return true }
            return displayWidth(trimmed) >= max(columns - 4, 1)
        }

        var joined = String(center)
        var startRow = foundRow
        var endRow = foundRow

        var nextForUp = center
        for tok in above {
            let prevRow = startRow - 1
            guard rowWrapped(prevRow, nextForUp) else { break }
            joined = String(tok) + joined
            startRow = prevRow
            nextForUp = tok
            if tok.contains("://") { break }
        }

        for tok in below {
            guard rowWrapped(endRow, tok) else { break }
            joined += tok
            endRow += 1
        }

        guard startRow != endRow else { return nil }
        if let url = WebLink.url(joined, matched: true) { return url }
        if case .web(let url) = target(joined, matched: true) { return url }
        return nil
    }

    private static func index(atDisplayColumn column: Int, in line: String) -> String.Index? {
        var col = 0
        var idx = line.startIndex
        while idx < line.endIndex {
            let w = displayWidth(String(line[idx]))
            if column < col + w { return idx }
            col += w
            idx = line.index(after: idx)
        }
        return nil
    }

    /// Terminal display columns of a string (2 for East Asian wide scalars).
    private static func displayWidth(_ text: String) -> Int {
        text.unicodeScalars.reduce(0) { n, s in
            let v = s.value
            let wide = (0x1100...0x115F).contains(v)
                || (0x2E80...0xA4CF).contains(v)
                || (0xAC00...0xD7A3).contains(v)
                || (0xF900...0xFAFF).contains(v)
                || (0xFE10...0xFE6F).contains(v)
                || (0xFF00...0xFF60).contains(v)
                || (0xFFE0...0xFFE6).contains(v)
                || (0x20000...0x3FFFD).contains(v)
            return n + (wide ? 2 : 1)
        }
    }
}
