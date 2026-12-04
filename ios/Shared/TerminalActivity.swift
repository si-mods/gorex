import ActivityKit
import Foundation

/// The terminal on screen as a Live Activity: its program, its state and
/// its latest line on the Lock Screen and in the Dynamic Island
/// (docs/IOS-006-live-activities.md, Terminal activity). The app starts and
/// updates it; the widget extension draws it. It is encoded with every
/// update, attributes and state together under ActivityKit's 4 KB.
nonisolated struct TerminalActivity: ActivityAttributes, Hashable, Sendable {
    var host: UUID
    var hostName: String
    var session: String
    var block: String

    struct ContentState: Codable, Hashable, Sendable {
        /// The window's title.
        var title: String
        /// The program whose tile it shows, by its id or its process.
        var program: String?
        /// The block's most urgent record; nil for none, as a plain shell.
        var record: Record?
        /// The line that tells the latest state: the record's message
        /// (TerminalLive.state), or empty when the program reports none.
        var line: String
        /// Whether the stream is open; false once the app left it.
        var connected: Bool
    }

    /// Its name as a start push's attributes-type and the relay's start
    /// binding carry it (docs/NET-003-push-relay.md, Push to start).
    static let attributesType = "TerminalActivity"

    /// An OSC 7501 record, as a status inbox's row shows it.
    struct Record: Codable, Hashable, Sendable {
        /// The record's id, as program_status reports it, "" for the
        /// root record: gorex.push.seen reports the shown ones seen.
        /// nil in a push of a host that predates it.
        var id: String?
        /// blocked, error, done or working.
        var state: String
        var kind: String?
        var progress: Int?
        var title: String?
        var updated: Date?
    }

    /// The most characters of the line, and of a title or a name, and the
    /// most bytes of each, for characters of many combining marks.
    static let maxLine = 80
    static let maxLineBytes = 240
    static let maxText = 200
    static let maxTextBytes = 400

    /// The text cut to at most max characters and at most bytes UTF-8
    /// bytes, whole characters only.
    static func cut(_ s: String, _ max: Int = maxText, bytes: Int = maxTextBytes) -> String {
        if s.utf8.count <= bytes, s.count <= max { return s }
        var n = 0, used = 0, end = s.startIndex
        for c in s {
            let b = c.utf8.count
            if n == max || used + b > bytes { break }
            n += 1
            used += b
            end = s.index(after: end)
        }
        return String(s[..<end])
    }

    /// Box-drawing and block characters, which TUIs draw rules and boxes of.
    private static func boxChar(_ c: Character) -> Bool {
        c.unicodeScalars.allSatisfy { (0x2500...0x259F).contains($0.value) }
    }

    /// A line of box-drawing characters and spaces only, such as a rule or
    /// a box's top or bottom; or the edge of a box that carries a title,
    /// drawn as a run of them on each side (──── title ────): it opens
    /// with two or more and ends with one. A side of a box alone opens
    /// none (│ text │), nor does a tree's ├─.
    static func rule(_ s: String) -> Bool {
        guard s.contains(where: { !$0.isWhitespace }) else { return false }
        if s.allSatisfy({ $0.isWhitespace || boxChar($0) }) { return true }
        let t = s.trimmingCharacters(in: .whitespaces)
        let lead = t.prefix(while: boxChar).count
        return lead >= 2 && t.last.map(boxChar) == true
    }

    /// What a tap opens: this terminal, as a widget's row opens one.
    var url: URL { WidgetLink.open(host: host, session: session, block: block).url }
}
