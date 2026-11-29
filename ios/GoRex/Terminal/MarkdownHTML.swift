import Foundation

/// Turns a Markdown document into one HTML page for `MarkdownPreviewController`
/// (docs/IOS-037-markdown-preview.md). Every piece of the document's text is
/// HTML-escaped as it is written, so a file can never add markup of its own.
/// The page carries its own style and no script, and it names no remote
/// resource: an image only renders when its source is local.
nonisolated enum MarkdownHTML {
    /// Whether a name or path ends in `.md` or `.markdown` (any case).
    static func isMarkdown(_ path: String) -> Bool {
        guard !path.isEmpty, !path.hasSuffix("/"), !path.hasSuffix("\\") else { return false }
        let name = path.split(whereSeparator: { $0 == "/" || $0 == "\\" }).last.map(String.init) ?? ""
        guard let dot = name.lastIndex(of: "."), dot != name.startIndex else { return false }
        switch name[name.index(after: dot)...].lowercased() {
        case "md", "markdown": return true
        default: return false
        }
    }

    /// The document as a whole page: the rendered blocks and the style, as
    /// light or dark as the phone's current appearance.
    static func page(_ markdown: String) -> String {
        """
        <!DOCTYPE html>
        <html>
        <head>
        <meta charset="utf-8">
        <meta name="viewport" content="width=device-width, initial-scale=1, viewport-fit=cover">
        <meta name="color-scheme" content="light dark">
        <style>
        \(style)
        </style>
        </head>
        <body>
        \(body(markdown))
        </body>
        </html>
        """
    }

    /// The document's blocks as HTML, without the page around them.
    static func body(_ markdown: String) -> String {
        blocks(lines(markdown))
    }

    /// The text as HTML: every character that could start markup or end an
    /// attribute is escaped.
    static func escape(_ text: String) -> String {
        var out = ""
        out.reserveCapacity(text.utf8.count)
        for character in text {
            switch character {
            case "&": out += "&amp;"
            case "<": out += "&lt;"
            case ">": out += "&gt;"
            case "\"": out += "&quot;"
            case "'": out += "&#39;"
            default: out.append(character)
            }
        }
        return out
    }

    /// The document's lines, with CRLF and a lone CR read as LF.
    private static func lines(_ markdown: String) -> [String] {
        markdown
            .replacingOccurrences(of: "\r\n", with: "\n")
            .replacingOccurrences(of: "\r", with: "\n")
            .split(separator: "\n", omittingEmptySubsequences: false)
            .map(String.init)
    }

    // MARK: - Blocks

    /// Renders every block of a document from its start.
    private static func blocks(_ lines: [String]) -> String {
        var html = ""
        var i = 0
        while i < lines.count {
            let line = lines[i]
            let t = trimmed(line)
            if t.isEmpty {
                i += 1
                continue
            }
            if let info = fence(t) {
                i += 1
                var code: [String] = []
                while i < lines.count, !isFenceClose(trimmed(lines[i])) {
                    code.append(lines[i])
                    i += 1
                }
                if i < lines.count { i += 1 } // the closing fence
                let className = info.language.isEmpty ? "" : " class=\"language-\(escape(info.language))\""
                let text = code.isEmpty ? "" : escape(code.joined(separator: "\n")) + "\n"
                html += "<pre><code\(className)>" + text + "</code></pre>\n"
                continue
            }
            if let (level, text) = heading(t) {
                html += "<h\(level)>" + inline(text) + "</h\(level)>\n"
                i += 1
                continue
            }
            if isRule(t) {
                html += "<hr>\n"
                i += 1
                continue
            }
            if t.first == ">" {
                var quoted: [String] = []
                while i < lines.count, trimmed(lines[i]).first == ">" {
                    quoted.append(quoteText(lines[i]))
                    i += 1
                }
                html += "<blockquote>\n" + blocks(quoted) + "</blockquote>\n"
                continue
            }
            if let tableHTML = table(lines, &i) {
                html += tableHTML
                continue
            }
            if indentation(line) >= 4 {
                var code: [String] = []
                while i < lines.count,
                      indentation(lines[i]) >= 4 || lines[i].trimmingCharacters(in: .whitespaces).isEmpty {
                    code.append(stripIndent(lines[i], 4))
                    i += 1
                }
                while let last = code.last, last.trimmingCharacters(in: .whitespaces).isEmpty {
                    code.removeLast()
                }
                let text = code.isEmpty ? "" : escape(code.joined(separator: "\n")) + "\n"
                html += "<pre><code>" + text + "</code></pre>\n"
                continue
            }
            if let first = marker(line), let listHTML = listBlock(lines, &i, indent: first.indent) {
                html += listHTML
                continue
            }
            var text: [String] = []
            while i < lines.count {
                if !text.isEmpty, startsBlock(lines[i]) { break }
                text.append(trimmed(lines[i]).trimmingCharacters(in: .whitespaces))
                i += 1
            }
            // A block of some other kind that ends a paragraph is read next.
            if text.isEmpty {
                i += 1
                continue
            }
            html += "<p>" + inline(text.joined(separator: "\n")) + "</p>\n"
        }
        return html
    }

    /// Whether a line starts a block other than a paragraph, which a
    /// paragraph stops at.
    private static func startsBlock(_ line: String) -> Bool {
        let t = trimmed(line)
        if t.isEmpty { return true }
        if fence(t) != nil || heading(t) != nil || isRule(t) { return true }
        if t.first == ">" { return true }
        if let m = marker(line), m.indent == 0 { return true }
        return false
    }

    private struct Fence {
        let language: String
    }

    private static func fence(_ trimmed: Substring) -> Fence? {
        guard trimmed.hasPrefix("```") else { return nil }
        let rest = trimmed.dropFirst(3).trimmingCharacters(in: .whitespaces)
        // A code fence's information string is a word; a brace block or prose
        // after it does not belong in the class name.
        let language = rest.split(whereSeparator: { $0 == " " || $0 == "\t" || $0 == "," || $0 == "{" })
            .first.map(String.init) ?? ""
        return Fence(language: language)
    }

    private static func isFenceClose(_ trimmed: Substring) -> Bool {
        guard trimmed.hasPrefix("```") else { return false }
        return trimmed.dropFirst(3).allSatisfy { $0 == " " || $0 == "\t" || $0 == "`" }
    }

    private static func heading(_ trimmed: Substring) -> (Int, String)? {
        let hashes = trimmed.prefix(while: { $0 == "#" })
        guard (1...6).contains(hashes.count) else { return nil }
        let rest = trimmed.dropFirst(hashes.count)
        guard rest.isEmpty || rest.first == " " || rest.first == "\t" else { return nil }
        var text = rest.drop(while: { $0 == " " || $0 == "\t" })
        // A closing run of # is no text.
        while text.last == "#" { text = text.dropLast() }
        return (hashes.count, text.trimmingCharacters(in: .whitespaces))
    }

    private static func isRule(_ trimmed: Substring) -> Bool {
        let marks = trimmed.filter { $0 != " " && $0 != "\t" }
        guard marks.count >= 3, let first = marks.first, first == "-" || first == "*" || first == "_" else {
            return false
        }
        return marks.allSatisfy { $0 == first }
    }

    private static func quoteText(_ line: String) -> String {
        var rest = line.drop(while: { $0 == " " || $0 == "\t" })
        if rest.first == ">" { rest = rest.dropFirst() }
        if rest.first == " " || rest.first == "\t" { rest = rest.dropFirst() }
        return String(rest)
    }

    /// A table from the header line at `i`: header cells, a rule of dashes,
    /// then the body rows, which stop at a blank line or a line without a pipe.
    private static func table(_ lines: [String], _ i: inout Int) -> String? {
        guard i + 1 < lines.count, let head = cells(lines[i]), let rule = cells(lines[i + 1]),
              !head.isEmpty, head.count == rule.count,
              rule.allSatisfy({ cell in
                  let dashes = cell.trimmingCharacters(in: CharacterSet(charactersIn: ":"))
                  return !dashes.isEmpty && dashes.allSatisfy { $0 == "-" }
              }) else { return nil }
        i += 2
        var html = "<table>\n<thead>\n<tr>"
        html += head.map { "<th>" + inline($0) + "</th>" }.joined()
        html += "</tr>\n</thead>\n"
        var rows: [String] = []
        while i < lines.count, let row = cells(lines[i]) {
            rows.append("<tr>" + row.map { "<td>" + inline($0) + "</td>" }.joined() + "</tr>\n")
            i += 1
        }
        if !rows.isEmpty {
            html += "<tbody>\n" + rows.joined() + "</tbody>\n"
        }
        return html + "</table>\n"
    }

    /// The cells of a table row, split at pipes that no backslash escapes.
    /// Pipes at the row's ends are borders, not empty cells.
    private static func cells(_ line: String) -> [String]? {
        let t = line.trimmingCharacters(in: .whitespaces)
        guard t.contains("|") else { return nil }
        var cells: [String] = []
        var cell = ""
        var escaped = false
        for character in t {
            if escaped {
                if character != "|" { cell.append("\\") }
                cell.append(character)
                escaped = false
            } else if character == "\\" {
                escaped = true
            } else if character == "|" {
                cells.append(cell.trimmingCharacters(in: .whitespaces))
                cell = ""
            } else {
                cell.append(character)
            }
        }
        cells.append(cell.trimmingCharacters(in: .whitespaces))
        if cells.first?.isEmpty == true { cells.removeFirst() }
        if cells.last?.isEmpty == true { cells.removeLast() }
        return cells
    }

    // MARK: - Lists

    private struct Marker {
        let indent: Int
        let ordered: Bool
        let content: String
    }

    private static func marker(_ line: String) -> Marker? {
        let indent = indentation(line)
        let rest = line.drop(while: { $0 == " " || $0 == "\t" })
        guard let first = rest.first else { return nil }
        let after: Substring
        let ordered: Bool
        if first == "-" || first == "*" || first == "+" {
            after = rest.dropFirst()
            ordered = false
        } else if first.isNumber {
            let digits = rest.prefix(while: { $0.isNumber })
            guard digits.count <= 9 else { return nil }
            let tail = rest.dropFirst(digits.count)
            guard let dot = tail.first, dot == "." || dot == ")" else { return nil }
            after = tail.dropFirst()
            ordered = true
        } else {
            return nil
        }
        guard after.isEmpty || after.first == " " || after.first == "\t" else { return nil }
        return Marker(indent: indent, ordered: ordered,
                      content: String(after.drop(while: { $0 == " " || $0 == "\t" })))
    }

    /// A list whose items share `indent`, with the items nested under them.
    private static func listBlock(_ lines: [String], _ i: inout Int, indent: Int) -> String? {
        guard i < lines.count, let first = marker(lines[i]), first.indent == indent else { return nil }
        let ordered = first.ordered
        var html = ordered ? "<ol>\n" : "<ul>\n"
        while i < lines.count {
            guard let item = marker(lines[i]), item.indent == indent, item.ordered == ordered else { break }
            i += 1
            var text = item.content
            var nested = ""
            while i < lines.count {
                let line = lines[i]
                if line.trimmingCharacters(in: .whitespaces).isEmpty { break }
                if let next = marker(line) {
                    if next.indent >= indent + 2, let sub = listBlock(lines, &i, indent: next.indent) {
                        nested += sub
                        continue
                    }
                    break
                }
                // A line indented under the item continues its text.
                if indentation(line) > indent {
                    text += "\n" + line.trimmingCharacters(in: .whitespaces)
                    i += 1
                    continue
                }
                break
            }
            html += "<li>" + inline(text) + nested + "</li>\n"
            if i < lines.count, lines[i].trimmingCharacters(in: .whitespaces).isEmpty {
                var next = i
                while next < lines.count, lines[next].trimmingCharacters(in: .whitespaces).isEmpty {
                    next += 1
                }
                if next < lines.count, let m = marker(lines[next]), m.indent == indent, m.ordered == ordered {
                    i = next
                } else {
                    break
                }
            }
        }
        return html + (ordered ? "</ol>\n" : "</ul>\n")
    }

    // MARK: - Inline

    /// A line of text as inline HTML: code spans, images, links, bold and
    /// italic, and the rest escaped.
    private static func inline(_ text: String) -> String {
        var out = ""
        var rest = Substring(text)
        while let character = rest.first {
            if character == "`", let (code, after) = codeSpan(rest) {
                out += "<code>" + escape(code) + "</code>"
                rest = after
                continue
            }
            if character == "!", rest.dropFirst().first == "[", let (label, url, after) = link(rest.dropFirst()) {
                if isLocalImage(url) {
                    out += "<img src=\"" + escape(url) + "\" alt=\"" + escape(label) + "\">"
                } else {
                    // A web image is never fetched: its text shows instead.
                    out += escape(label)
                }
                rest = after
                continue
            }
            if character == "[", let (label, url, after) = link(rest) {
                out += "<a href=\"" + escape(url) + "\">" + inline(label) + "</a>"
                rest = after
                continue
            }
            if character == "*" || character == "_", let (html, after) = emphasis(rest) {
                out += html
                rest = after
                continue
            }
            let plain = rest.prefix(while: { !"`![*_".contains($0) })
            if plain.isEmpty {
                out += escape(String(character))
                rest = rest.dropFirst()
            } else {
                out += escape(String(plain))
                rest = rest.dropFirst(plain.count)
            }
        }
        return out
    }

    private static func codeSpan(_ s: Substring) -> (String, Substring)? {
        let body = s.dropFirst()
        guard let end = body.firstIndex(of: "`") else { return nil }
        return (String(body[..<end]), body[body.index(after: end)...])
    }

    /// Bold or italic text from a run of `*` or `_`, and where it ends.
    private static func emphasis(_ s: Substring) -> (String, Substring)? {
        guard let first = s.first else { return nil }
        let marker = String(first)
        let bold = s.hasPrefix(marker + marker)
        let width = bold ? 2 : 1
        let body = s.dropFirst(width)
        guard let end = body.range(of: bold ? marker + marker : marker) else { return nil }
        let inner = body[..<end.lowerBound]
        guard !inner.isEmpty else { return nil }
        let html = bold
            ? "<strong>" + inline(String(inner)) + "</strong>"
            : "<em>" + inline(String(inner)) + "</em>"
        return (html, body[end.upperBound...])
    }

    /// A link or image's label and URL from its `[label](url)` text, and what
    /// follows it.
    private static func link(_ s: Substring) -> (label: String, url: String, after: Substring)? {
        guard s.first == "[" else { return nil }
        let body = s.dropFirst()
        guard let close = body.firstIndex(of: "]") else { return nil }
        let label = String(body[..<close])
        var rest = body[body.index(after: close)...]
        guard rest.first == "(" else { return nil }
        rest = rest.dropFirst()
        guard let end = rest.firstIndex(of: ")") else { return nil }
        var target = rest[..<end].trimmingCharacters(in: .whitespaces)
        // A title after the URL does not load with it.
        if let space = target.firstIndex(where: { $0 == " " || $0 == "\t" }) {
            target = String(target[..<space])
        }
        target = target.trimmingCharacters(in: CharacterSet(charactersIn: "<>"))
        return (label, target, rest[rest.index(after: end)...])
    }

    /// Whether an image stays on this device: a relative or `file:` path, or
    /// an inline image. A web address is not fetched.
    private static func isLocalImage(_ source: String) -> Bool {
        let trimmed = source.trimmingCharacters(in: .whitespaces)
        guard !trimmed.isEmpty else { return false }
        let lower = trimmed.lowercased()
        if lower.hasPrefix("data:image/") { return true }
        guard let url = URL(string: trimmed), let scheme = url.scheme, !scheme.isEmpty else { return true }
        return scheme.lowercased() == "file"
    }

    // MARK: - Line helpers

    private static func trimmed(_ line: String) -> Substring {
        line.drop(while: { $0 == " " || $0 == "\t" })
    }

    /// How many columns a line's leading whitespace spans, a tab counting 4.
    private static func indentation(_ line: String) -> Int {
        var columns = 0
        for character in line {
            if character == " " {
                columns += 1
            } else if character == "\t" {
                columns += 4
            } else {
                break
            }
        }
        return columns
    }

    private static func stripIndent(_ line: String, _ width: Int) -> String {
        var rest = Substring(line)
        var removed = 0
        while removed < width, let character = rest.first {
            if character == " " {
                removed += 1
            } else if character == "\t" {
                removed += 4
            } else {
                break
            }
            rest = rest.dropFirst()
        }
        return String(rest)
    }

    // MARK: - Style

    /// GitHub's readability in the phone's light or dark appearance, with
    /// monospaced code, bordered tables and quoted blocks.
    private static let style = """
    :root { color-scheme: light dark; }
    html { background: #ffffff; }
    body {
      margin: 0; padding: 16px 20px 40px;
      font-family: -apple-system, "Helvetica Neue", Helvetica, Arial, sans-serif;
      font-size: 16px; line-height: 1.6; color: #1f2328;
      -webkit-text-size-adjust: 100%; word-wrap: break-word;
    }
    p, ul, ol, pre, blockquote, table { margin: 0 0 1em; }
    h1, h2, h3, h4, h5, h6 { margin: 1.4em 0 .5em; font-weight: 600; line-height: 1.25; }
    h1 { font-size: 1.75em; padding-bottom: .3em; border-bottom: 1px solid #d1d9e0; }
    h2 { font-size: 1.45em; padding-bottom: .3em; border-bottom: 1px solid #d1d9e0; }
    h3 { font-size: 1.2em; }
    h4 { font-size: 1em; }
    h5, h6 { font-size: .9em; }
    h1:first-child, h2:first-child, h3:first-child { margin-top: 0; }
    a { color: #0969da; text-decoration: none; }
    strong { font-weight: 600; }
    code, pre { font-family: ui-monospace, "SF Mono", Menlo, Consolas, monospace; font-size: .875em; }
    code { padding: .15em .35em; border-radius: 6px; background: rgba(129, 139, 152, .18); }
    pre {
      overflow-x: auto; padding: 12px 14px; border-radius: 8px;
      background: #f6f8fa; line-height: 1.45;
    }
    pre code { padding: 0; background: none; white-space: pre; }
    blockquote { padding: 0 1em; color: #59636e; border-left: .25em solid #d1d9e0; }
    ul, ol { padding-left: 1.8em; }
    li + li { margin-top: .25em; }
    li > ul, li > ol { margin: .25em 0 0; }
    hr { height: 1px; margin: 1.6em 0; border: 0; background: #d1d9e0; }
    table { display: block; max-width: 100%; overflow-x: auto; border-collapse: collapse; }
    th, td { padding: 6px 12px; border: 1px solid #d1d9e0; }
    th { font-weight: 600; background: #f6f8fa; }
    img { max-width: 100%; height: auto; }
    @media (prefers-color-scheme: dark) {
      html { background: #0d1117; }
      body { color: #e6edf3; }
      h1, h2 { border-bottom-color: #3d444d; }
      a { color: #4493f8; }
      code { background: rgba(101, 108, 118, .35); }
      pre { background: #161b22; }
      blockquote { color: #9198a1; border-left-color: #3d444d; }
      hr { background: #3d444d; }
      th, td { border-color: #3d444d; }
      th { background: #161b22; }
    }
    """
}

/// Where a link in a rendered Markdown document goes
/// (docs/IOS-037-markdown-preview.md): a web page to Safari, a link inside
/// this document to the page itself, this same file to the viewer again, a
/// relative sibling file under the Markdown file's directory to `hostFile`,
/// and anything else nowhere. No other scheme ever reaches an app.
nonisolated enum MarkdownLink {
    enum Destination: Equatable {
        /// A web page, which opens in Safari.
        case safari(URL)
        /// A link this document navigates to itself, as `#section`.
        case allow
        /// A link that names the document the viewer already shows.
        case sameFile
        /// A relative sibling file on the host under the entry file's directory.
        case hostFile(String)
        /// A link the viewer ignores: another file outside the directory, or another scheme.
        case ignore
    }

    static func destination(of url: URL, hostPath: String, localFile: URL) -> Destination {
        switch url.scheme?.lowercased() ?? "" {
        case "http", "https":
            return .safari(url)
        case "about":
            // A fragment link in a page loaded from a string keeps the
            // document's address; a link to another address does not.
            return url.fragment == nil ? .ignore : .allow
        case HTMLResourcePath.scheme:
            let resolver = HTMLResourcePath(entryPath: hostPath)
            if resolver.isEntry(url) {
                return url.fragment == nil ? .sameFile : .allow
            }
            if let sibling = resolver.hostPath(for: url) {
                return .hostFile(sibling)
            }
            return .ignore
        case "file":
            return isSameFile(url, hostPath: hostPath, localFile: localFile) ? .sameFile : .ignore
        default:
            return .ignore
        }
    }

    /// Whether a `file:` link names the document the viewer shows: its host
    /// path, the tail of a `~` path, or the downloaded copy in the app.
    static func isSameFile(_ url: URL, hostPath: String, localFile: URL) -> Bool {
        guard url.scheme?.lowercased() == "file" else { return false }
        let path = normalize(url.path(percentEncoded: false))
        guard !path.isEmpty else { return false }
        if !hostPath.isEmpty, path == normalize(hostPath) { return true }
        if path == normalize(localFile.path) { return true }
        if hostPath.hasPrefix("~/") {
            let tail = normalize(String(hostPath.dropFirst(2)))
            return !tail.isEmpty && path.hasSuffix("/" + tail)
        }
        return false
    }

    private static func normalize(_ path: String) -> String {
        (path as NSString).standardizingPath
    }
}
