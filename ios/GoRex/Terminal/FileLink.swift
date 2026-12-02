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

    /// Reconstructs a long file path that a TUI (such as Claude Code or
    /// Antigravity CLI) hard-wrapped across consecutive rows on a narrow
    /// screen, given the visible `rows`, the tapped `row`, the `fragment`
    /// Ghostty matched on that row, and the terminal width in `columns`.
    /// Returns `nil` if the fragment does not span multiple wrapped rows.
    static func wrappedPath(rows: [String], row: Int, fragment: String, columns: Int) -> String? {
        guard columns > 0, !rows.isEmpty, !fragment.isEmpty else { return nil }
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
        guard let foundRow = anchorRow, let range = anchorRange else { return nil }
        let line = rows[foundRow]

        // Expand within `line` to the enclosing non-delimiter token.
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

        guard let joined = wrappedToken(rows: rows, foundRow: foundRow, tokStart: tokStart, tokEnd: tokEnd, columns: columns) else {
            return nil
        }
        guard case .file(let full, let hidden) = target(joined, matched: true), !hidden, full != fragment else {
            return nil
        }
        return full
    }

    /// Searches the token at `(row, column)` and its adjacent wrapped rows
    /// for a file path or web URL (for example when the user taps the tail
    /// fragment `html` or `1221` of a wrapped link that Ghostty's single-row
    /// matcher did not recognize).
    static func wrappedLink(rows: [String], row: Int, column: Int, columns: Int) -> Target? {
        guard columns > 0, rows.indices.contains(row), column >= 0 else { return nil }
        let isDelimiter: (Character) -> Bool = { $0.isWhitespace || proseDelimiters.contains($0) }
        let line = rows[row]
        guard let tapIndex = index(atDisplayColumn: column, in: line), !isDelimiter(line[tapIndex]) else {
            return nil
        }

        // Expand around `tapIndex` to the enclosing non-delimiter token.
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

        let token = String(line[tokStart..<tokEnd])
        // Try expanding across wrapped rows using the same rules as `wrappedPath`,
        // allowing web URLs as well as file paths.
        if let full = wrappedToken(rows: rows, foundRow: row, tokStart: tokStart, tokEnd: tokEnd, columns: columns) {
            if let url = WebLink.url(full, matched: true) { return .web(url) }
            if let t = target(full, matched: true) {
                switch t {
                case .file(let p, let hidden) where !hidden && (p.contains("/") || isPreviewableFile(p)):
                    return .file(p, hidden: false)
                case .web(let u): return .web(u)
                default: break
                }
            }
        }
        // Single-row fallback if Ghostty missed a valid URL or path token.
        if let url = WebLink.url(token, matched: true) { return .web(url) }
        if let t = target(token, matched: true) {
            switch t {
            case .file(let p, let hidden) where p.contains("/") || isPreviewableFile(p):
                return .file(p, hidden: hidden)
            case .web(let u): return .web(u)
            default: break
            }
        }
        return nil
    }

    private static func wrappedToken(rows: [String], foundRow: Int, tokStart: String.Index, tokEnd: String.Index, columns: Int) -> String? {
        let isDelimiter: (Character) -> Bool = { $0.isWhitespace || proseDelimiters.contains($0) }
        let isSentencePunctuation: (Character) -> Bool = { ",;:!?".contains($0) }
        let line = rows[foundRow]
        let trimmedRightString: (String) -> String = { s in
            String(s.reversed().drop(while: { $0.isWhitespace }).reversed())
        }
        // A row wrapped into `nextToken` when it ends on a mid-path separator
        // (`-`, `/`, `_`), reaches near the right margin, or `nextToken` starts
        // with a mid-path separator (`/`, `-`, `_`, `.`) and could not fit on
        // `prevLine`. ASCII sentence punctuation (`,`, `;`, `:`, `!`, `?`)
        // ends prose rather than a wrapped path (except `:` before `//`).
        let looksWrapped: (String, Substring) -> Bool = { prevLine, nextToken in
            let trimmed = trimmedRightString(prevLine)
            guard let last = trimmed.last, !isDelimiter(last), !nextToken.isEmpty else { return false }
            if isSentencePunctuation(last) {
                return last == ":" && nextToken.hasPrefix("//")
            }
            if last == "-" || last == "/" || last == "_" { return true }
            let w = displayWidth(trimmed)
            if w >= max(columns - 8, 1) { return true }
            if let first = nextToken.first, first == "/" || first == "-" || first == "_" || first == "." {
                return w + displayWidth(String(nextToken)) > max(columns - 6, 1)
            }
            return false
        }

        // Whether `prev` (at the end of a row of display width `prevLineWidth`)
        // and `next` (at the start of the following row) look like two halves of
        // one wrapped path/URL rather than prose followed by a separate path or
        // bare filename. Shared by both the upward and downward walks.
        let canJoin: (Substring, Bool, Int, Substring) -> Bool = { prev, prevAtRowStart, prevLineWidth, next in
            let prevHasLinkMarker = prev.contains("/") || prev.contains("://")
                || prev.hasPrefix("~") || prev.hasPrefix(".")
                || prev.last.map({ $0 == "-" || $0 == "_" }) == true
            let nextIsContinuation = next.first.map({ $0 == "/" || $0 == "-" || $0 == "_" || $0 == "." }) == true
            let prevEndsWithPeriod = prev.last == "."
            if prevHasLinkMarker || prevAtRowStart || nextIsContinuation {
                return !prevEndsWithPeriod || prevHasLinkMarker || prevAtRowStart
            }
            if next.contains("/") && !prevEndsWithPeriod {
                // A plain prose word before a relative path (e.g. "sent the note" /
                // "handoff/foo.md") only joins on a hard character wrap at the margin.
                return prevLineWidth >= max(columns - 2, 1)
            }
            return false
        }

        var joined = String(line[tokStart..<tokEnd])
        var startRow = foundRow
        var endRow = foundRow
        let maxSteps = 6

        var atRowStart = line[..<tokStart].allSatisfy { $0.isWhitespace }
        var startRowTok = line[tokStart..<tokEnd]
        var r = foundRow - 1
        while atRowStart, r >= max(0, foundRow - maxSteps) {
            let prevLine = rows[r]
            guard looksWrapped(prevLine, startRowTok) else { break }
            let trimmedRight = trimmedRightString(prevLine)
            guard !trimmedRight.isEmpty else { break }
            var pStart = trimmedRight.endIndex
            while pStart > trimmedRight.startIndex {
                let before = trimmedRight.index(before: pStart)
                if isDelimiter(trimmedRight[before]) { break }
                pStart = before
            }
            let prevTok = trimmedRight[pStart..<trimmedRight.endIndex]
            guard !prevTok.isEmpty else { break }
            let prevAtRowStart = trimmedRight[..<pStart].allSatisfy { $0.isWhitespace }
            if isSeparateRoot(prev: prevTok, prevAtRowStart: prevAtRowStart, next: Substring(joined)) { break }
            guard canJoin(prevTok, prevAtRowStart, displayWidth(trimmedRight), Substring(joined)) else { break }
            joined = String(prevTok) + joined
            startRow = r
            startRowTok = prevTok
            atRowStart = prevAtRowStart
            r -= 1
        }

        var atRowEnd = line[tokEnd...].allSatisfy { $0.isWhitespace }
        var endRowAtRowStart = line[..<tokStart].allSatisfy { $0.isWhitespace }
        r = foundRow + 1
        while atRowEnd, r <= min(rows.count - 1, foundRow + maxSteps) {
            let nextLine = rows[r]
            let afterSpaces = nextLine.drop(while: { $0.isWhitespace })
            guard let firstChar = afterSpaces.first, !isDelimiter(firstChar) else { break }
            let nextTok = afterSpaces.prefix(while: { !isDelimiter($0) })
            guard !nextTok.isEmpty else { break }
            if isSeparateRoot(prev: Substring(joined), prevAtRowStart: endRowAtRowStart, next: nextTok) { break }
            guard looksWrapped(rows[endRow], nextTok) else { break }
            let endRowWidth = displayWidth(trimmedRightString(rows[endRow]))
            guard canJoin(Substring(joined), endRowAtRowStart, endRowWidth, nextTok) else { break }
            joined += nextTok
            endRow = r
            endRowAtRowStart = true
            let rest = afterSpaces.dropFirst(nextTok.count)
            atRowEnd = rest.allSatisfy { $0.isWhitespace }
            r += 1
        }

        return startRow != endRow ? joined : nil
    }

    /// Returns true when `next` starts a separate path or URL root that should
    /// not be joined onto `prev`. Explicit roots (`~/`, `./`, `../`, `http://`,
    /// `https://`) never continue a token that does not end with `/`. A leading
    /// `/` can be a genuine wrap point (e.g. `/Users/alice` wrapped before
    /// `/Projects/...`), so it only blocks joining when `prev` already looks
    /// like a complete file path (ends with a file extension) or when two
    /// standalone absolute paths stacked on consecutive rows share the same
    /// top-level directory (e.g. `/tmp/...` followed by `/tmp/...`).
    private static func isSeparateRoot(prev: Substring, prevAtRowStart: Bool, next: Substring) -> Bool {
        guard !prev.hasSuffix("/") else { return false }
        if next.hasPrefix("~/") || next.hasPrefix("./") || next.hasPrefix("../")
            || next.hasPrefix("http://") || next.hasPrefix("https://") {
            return true
        }
        guard next.hasPrefix("/") else { return false }
        if hasFileExtension(prev) { return true }
        if prevAtRowStart, let prevRoot = topLevelComponent(prev), prevRoot == topLevelComponent(next) {
            return true
        }
        return false
    }

    /// Whether `path`'s final segment looks like a filename with an extension
    /// (excluding dotfiles like `.gemini` and URL hosts like `https://host.com`).
    private static func hasFileExtension(_ path: Substring) -> Bool {
        var subject = path
        if let schemeEnd = subject.range(of: "://") {
            let afterScheme = subject[schemeEnd.upperBound...]
            guard let firstSlash = afterScheme.firstIndex(of: "/") else { return false }
            subject = afterScheme[firstSlash...]
        }
        let lastSegment = subject.split(separator: "/").last ?? subject
        guard let dot = lastSegment.lastIndex(of: "."), dot > lastSegment.startIndex else {
            return false
        }
        let ext = lastSegment[lastSegment.index(after: dot)...]
        guard !ext.isEmpty, ext.count <= 8 else { return false }
        return ext.allSatisfy { $0.isASCII && ($0.isLetter || $0.isNumber) }
    }

    /// The first directory component of an absolute path (e.g. `"Users"` for
    /// `"/Users/alice"`), or `nil` if the path is not rooted with `/`.
    private static func topLevelComponent(_ path: Substring) -> Substring? {
        guard path.hasPrefix("/") else { return nil }
        let rest = path.dropFirst()
        guard let slash = rest.firstIndex(of: "/") else { return nil }
        let comp = rest[..<slash]
        return comp.isEmpty ? nil : comp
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
