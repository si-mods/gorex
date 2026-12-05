import Foundation
import Observation

/// What `client.undo_close` brings back on a Rex API revision 20+ server.
struct UndoCloseResult: Equatable, Sendable {
    let sessionID: String
    let windowID: String?
    let blockID: String?

    init(sessionID: String, windowID: String? = nil, blockID: String? = nil) {
        self.sessionID = sessionID
        self.windowID = windowID
        self.blockID = blockID
    }

    init?(payload: [String: Any]) {
        guard let sessionID = payload["session_id"] as? String, !sessionID.isEmpty else { return nil }
        let windowID = (payload["window_id"] as? String).flatMap { $0.isEmpty ? nil : $0 }
        let blockID = (payload["block_id"] as? String).flatMap { $0.isEmpty ? nil : $0 }
        self.init(sessionID: sessionID, windowID: windowID, blockID: blockID)
    }
}

/// Client-side LIFO history of recent undoable closes across hosts
/// (docs/IOS-052-undo-close-and-swipe.md).
///
/// The server holds each closed pane, window, or session for ~60 s (`HoldTTL`).
/// This store tracks which host received the newest close so both the Toast's
/// Undo button and `⇧⌘T` call `client.undo_close` on the right host.
@MainActor
@Observable
final class UndoCloseStore {
    static let shared = UndoCloseStore()

    enum Kind: Equatable, Sendable {
        case pane
        case tab
        case session
    }

    struct Entry: Identifiable, Equatable, Sendable {
        let id: UUID
        let hostID: UUID
        let kind: Kind
        let label: String
        let at: Date

        init(id: UUID = UUID(), hostID: UUID, kind: Kind, label: String, at: Date) {
            self.id = id
            self.hostID = hostID
            self.kind = kind
            self.label = label
            self.at = at
        }
    }

    /// Server holds closes for 60 s; expire locally at 58 s to avoid races.
    static let ttl: TimeInterval = 58
    /// Matches desktop's per-window cap (docs/DSK-018-undo-close.md).
    static let maxEntries = 8
    /// How long the Undo toast stays on screen before hiding (⇧⌘T still works until `ttl`).
    static let toastDuration: Double = 6

    private(set) var entries: [Entry] = []
    /// Wired by `HostListView` so Undo from either the toast or `⇧⌘T` restores navigation.
    @ObservationIgnored var onUndo: (@MainActor (Entry) -> Void)?

    @ObservationIgnored private let now: () -> Date
    @ObservationIgnored private let toasts: Toasts

    init(now: @escaping () -> Date = Date.init, toasts: Toasts = .shared) {
        self.now = now
        self.toasts = toasts
    }

    /// Drops expired entries and reports whether an undoable close is available.
    var hasPending: Bool {
        let cutoff = now().addingTimeInterval(-Self.ttl)
        return entries.contains { $0.at > cutoff }
    }

    /// Records an undoable close and shows a toast with an Undo button.
    @discardableResult
    func record(hostID: UUID, kind: Kind, label: String) -> Entry {
        prune()
        let entry = Entry(hostID: hostID, kind: kind, label: label.trimmingCharacters(in: .whitespacesAndNewlines), at: now())
        entries.append(entry)
        if entries.count > Self.maxEntries {
            entries.removeFirst(entries.count - Self.maxEntries)
        }
        let text = Self.toastMessage(kind: kind, label: entry.label)
        let entryID = entry.id
        toasts.show(Toast(
            kind: .status,
            text: text,
            symbol: "arrow.uturn.backward.circle",
            button: Toast.Choice(label: String(localized: "Undo")) { [weak self] in
                guard let self, let popped = self.pop(id: entryID) else { return }
                self.onUndo?(popped)
            },
            seconds: Self.toastDuration,
            atTop: true
        ))
        return entry
    }

    /// Pops and returns the newest non-expired entry (for `⇧⌘T` / menu command).
    func popLatest() -> Entry? {
        prune()
        return entries.popLast()
    }

    /// Pops and returns a specific entry if it is still live.
    func pop(id: UUID) -> Entry? {
        prune()
        guard let i = entries.lastIndex(where: { $0.id == id }) else { return nil }
        return entries.remove(at: i)
    }

    /// Removes all entries belonging to a host (e.g. after disconnect or server `not_found`).
    func clear(hostID: UUID) {
        entries.removeAll { $0.hostID == hostID }
    }

    /// Drops entries older than `ttl`.
    func prune() {
        let cutoff = now().addingTimeInterval(-Self.ttl)
        entries.removeAll { $0.at <= cutoff }
    }

    /// Toast message for a closed pane, tab, or session.
    static func toastMessage(kind: Kind, label: String) -> String {
        let clean = label.trimmingCharacters(in: .whitespacesAndNewlines)
        switch kind {
        case .pane:
            return clean.isEmpty
                ? String(localized: "Closed pane")
                : String(localized: "Closed pane \"\(clean)\"")
        case .tab:
            return clean.isEmpty
                ? String(localized: "Closed tab")
                : String(localized: "Closed \"\(clean)\"")
        case .session:
            return clean.isEmpty
                ? String(localized: "Closed session")
                : String(localized: "Closed session \"\(clean)\"")
        }
    }

    /// Confirmation message for Close Session, naming the session and how many tabs will close.
    static func closeSessionMessage(name: String, tabCount: Int) -> String {
        let clean = name.trimmingCharacters(in: .whitespacesAndNewlines)
        let display = clean.isEmpty ? String(localized: "this session") : clean
        if tabCount <= 0 {
            return String(localized: "Close \"\(display)\"?")
        }
        if tabCount == 1 {
            return String(localized: "Close \"\(display)\" and its 1 tab?")
        }
        return String(localized: "Close \"\(display)\" and its \(tabCount) tabs?")
    }
}
