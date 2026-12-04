import UIKit

/// Terminal quick-key actions available on Composer Mode's Notes-style second
/// page (`docs/IOS-030-composer-centric-bar.md`). Users can toggle keys across
/// Rex-style `Primary`, `Editing`, and `Navigation` sections and reorder them
/// via `Edit` in `Settings > Terminal > Layout`, while the close button
/// (`composer.keys.collapse`) stays pinned at the far right.
enum ComposerQuickKey: String, CaseIterable, Identifiable {
    enum Group: CaseIterable {
        case primary
        case editing
        case navigation

        var title: LocalizedStringResource {
            switch self {
            case .primary: "Primary"
            case .editing: "Editing"
            case .navigation: "Navigation"
            }
        }

        var keys: [ComposerQuickKey] {
            switch self {
            case .primary: [.esc, .tab, .shiftTab, .ctrlC, .altM, .ctrlEnter, .more]
            case .editing: [.delete, .paste, .forwardDelete, .enter, .space, .home, .end, .pageUp, .pageDown]
            case .navigation: [.stick, .up, .down, .left, .right]
            }
        }
    }

    case esc
    case tab
    case delete
    case stick
    case more
    case enter
    case space
    case shiftTab = "shift_tab"
    case ctrlC = "ctrl_c"
    case altM = "alt_m"
    case ctrlEnter = "ctrl_enter"
    case paste
    case forwardDelete = "forward_delete"
    case home
    case end
    case pageUp = "page_up"
    case pageDown = "page_down"
    case up
    case down
    case left
    case right

    static let storageKey = "composerQuickKeys"
    /// One-time flag recording that the user has seen the quick-keys peek
    /// nudge or already discovered the quick-keys strip on their own.
    static let peekSeenKey = "composerQuickKeysPeekSeen"
    /// Horizontal progress used by the one-time peek nudge (~14% of pill
    /// width, enough to reveal the leading quick key cleanly at the right edge).
    static let peekProgress: CGFloat = 0.14
    /// Default order: `Enter` sits on the right immediately before the pinned `✕`.
    static let defaultKeys: [ComposerQuickKey] = [.esc, .tab, .delete, .stick, .more, .enter]
    static let defaultRaw = defaultKeys.map(\.rawValue).joined(separator: ",")

    /// Optically balanced arrow-stick icon sized (`21.75 pt` outer ring on a
    /// `24 pt` canvas) and stroked (`1.55 pt`) to match `17 pt` regular SF
    /// Symbols (such as `escape`) on the Notes-style Liquid Glass toolbar.
    static let stickGlyph = UIGraphicsImageRenderer(size: CGSize(width: 24, height: 24)).image { _ in
        let c = CGPoint(x: 12, y: 12)
        let ring = UIBezierPath(arcCenter: c, radius: 10.1, startAngle: 0, endAngle: 2 * .pi, clockwise: true)
        ring.lineWidth = 1.55
        ring.stroke()
        UIBezierPath(arcCenter: c, radius: 2.5, startAngle: 0, endAngle: 2 * .pi, clockwise: true).fill()
        for i in 0..<4 {
            let head = UIBezierPath()
            head.move(to: CGPoint(x: 0, y: -8.1))
            head.addLine(to: CGPoint(x: 2.05, y: -5.6))
            head.addLine(to: CGPoint(x: -2.05, y: -5.6))
            head.close()
            head.apply(CGAffineTransform(rotationAngle: CGFloat(i) * .pi / 2).concatenating(CGAffineTransform(translationX: c.x, y: c.y)))
            head.fill()
        }
    }.withRenderingMode(.alwaysTemplate)

    /// Optically balanced `⌃↵` glyph on a `24 pt` canvas matching `17 pt`
    /// regular SF Symbols on the Notes-style Liquid Glass toolbar.
    static let ctrlEnterGlyph = UIGraphicsImageRenderer(size: CGSize(width: 24, height: 24)).image { _ in
        let caret = UIBezierPath()
        caret.move(to: CGPoint(x: 3.5, y: 9.0))
        caret.addLine(to: CGPoint(x: 7.0, y: 5.0))
        caret.addLine(to: CGPoint(x: 10.5, y: 9.0))
        caret.lineWidth = 1.6
        caret.lineCapStyle = .round
        caret.lineJoinStyle = .round
        caret.stroke()

        let ret = UIBezierPath()
        ret.move(to: CGPoint(x: 20.5, y: 7.5))
        ret.addLine(to: CGPoint(x: 20.5, y: 15.5))
        ret.addLine(to: CGPoint(x: 8.5, y: 15.5))
        ret.move(to: CGPoint(x: 12.0, y: 12.0))
        ret.addLine(to: CGPoint(x: 8.5, y: 15.5))
        ret.addLine(to: CGPoint(x: 12.0, y: 19.0))
        ret.lineWidth = 1.6
        ret.lineCapStyle = .round
        ret.lineJoinStyle = .round
        ret.stroke()
    }.withRenderingMode(.alwaysTemplate)

    var id: String { rawValue }

    /// Accessibility label on the compact Composer toolbar button.
    var barLabel: LocalizedStringResource {
        switch self {
        case .esc: "Esc"
        case .tab: "Tab"
        case .delete: "Delete"
        case .stick: "Arrow Keys"
        case .more: "More Keys"
        case .enter: "Enter"
        case .space: LocalizedStringResource("Space Key", defaultValue: "Space")
        case .shiftTab: "Shift+Tab"
        case .ctrlC: "Ctrl+C"
        case .altM: "Alt+M"
        case .ctrlEnter: "Ctrl+Enter"
        case .paste: "Paste"
        case .forwardDelete: "Forward Delete"
        case .home: "Home"
        case .end: "End"
        case .pageUp: "Page Up"
        case .pageDown: "Page Down"
        case .up: "Up Arrow"
        case .down: "Down Arrow"
        case .left: "Left Arrow"
        case .right: "Right Arrow"
        }
    }

    /// Row title inside Rex-style `Settings > Terminal > Layout`.
    var settingsTitle: LocalizedStringResource {
        switch self {
        case .esc: "Escape"
        case .delete: "Backspace"
        case .enter: "Return"
        default: barLabel
        }
    }

    var symbolName: String? {
        switch self {
        case .esc: "escape"
        case .tab: "arrow.right.to.line"
        case .delete: "delete.left"
        case .stick: nil
        case .more: "ellipsis"
        case .enter: "return"
        case .space: "space"
        case .shiftTab: "arrow.left.to.line"
        case .ctrlC: "xmark.circle"
        case .altM: "m.circle"
        case .ctrlEnter: nil
        case .paste: "doc.on.clipboard"
        case .forwardDelete: "delete.right"
        case .home: "arrow.up.to.line"
        case .end: "arrow.down.to.line"
        case .pageUp: "chevron.up.2"
        case .pageDown: "chevron.down.2"
        case .up: "arrow.up"
        case .down: "arrow.down"
        case .left: "arrow.left"
        case .right: "arrow.right"
        }
    }

    var accessibilityID: String? {
        switch self {
        case .more: "composer.keys"
        default: nil
        }
    }

    func icon(pointSize: CGFloat = 17, weight: UIImage.SymbolWeight = .regular) -> UIImage? {
        if let symbolName {
            return UIImage(systemName: symbolName, withConfiguration: UIImage.SymbolConfiguration(pointSize: pointSize, weight: weight))
        }
        switch self {
        case .stick: return Self.stickGlyph
        case .ctrlEnter: return Self.ctrlEnterGlyph
        default: return nil
        }
    }

    static func decode(_ raw: String?) -> [ComposerQuickKey] {
        guard let raw else { return defaultKeys }
        var seen = Set<ComposerQuickKey>()
        var parsed: [ComposerQuickKey] = []
        for part in raw.split(separator: ",") {
            let token = part.trimmingCharacters(in: .whitespacesAndNewlines)
            if let key = ComposerQuickKey(rawValue: token), seen.insert(key).inserted {
                parsed.append(key)
            }
        }
        return parsed.isEmpty ? defaultKeys : parsed
    }

    static func encode(_ keys: [ComposerQuickKey]) -> String {
        var seen = Set<ComposerQuickKey>()
        let unique = keys.filter { seen.insert($0).inserted }
        let list = unique.isEmpty ? defaultKeys : unique
        return list.map(\.rawValue).joined(separator: ",")
    }

    static func current(in defaults: UserDefaults = .standard) -> [ComposerQuickKey] {
        decode(defaults.string(forKey: storageKey))
    }

    /// Maps a horizontal position `x` along a track of `count` equal slots
    /// (each `slotWidth` points wide) to the clamped slot index.
    static func slotIndex(at x: CGFloat, slotWidth: CGFloat, count: Int) -> Int {
        guard count > 1, slotWidth > 0 else { return 0 }
        return max(0, min(count - 1, Int(floor(x / slotWidth))))
    }

    /// Reorders `keys` by moving `key` to `targetIndex` (clamped to valid
    /// bounds). Returns `nil` when `key` is missing or already at the target.
    static func moved(_ key: ComposerQuickKey, to targetIndex: Int, in keys: [ComposerQuickKey]) -> [ComposerQuickKey]? {
        guard let from = keys.firstIndex(of: key), keys.count > 1 else { return nil }
        let to = max(0, min(keys.count - 1, targetIndex))
        guard from != to else { return nil }
        var next = keys
        let item = next.remove(at: from)
        next.insert(item, at: to)
        return next
    }

    /// Maps a horizontal pan translation along `ComposerBar` to clamped
    /// `[0, 1]` transition progress (`0` = compose bar, `1` = quick keys).
    static func panProgress(translationX: CGFloat, span: CGFloat, startExpanded: Bool) -> CGFloat {
        let width = max(span, 120)
        let delta = -translationX / width
        let raw = (startExpanded ? 1 : 0) + delta
        return max(0, min(1, raw))
    }

    /// Resolves whether releasing an interactive horizontal pan on
    /// `ComposerBar` commits to expanded quick keys (`true`) or collapses
    /// back to the compose field (`false`).
    static func shouldExpandAfterPan(progress: CGFloat, velocityX: CGFloat, startExpanded: Bool) -> Bool {
        let flickThreshold: CGFloat = 280
        if velocityX <= -flickThreshold { return true }
        if velocityX >= flickThreshold { return false }
        let commitThreshold: CGFloat = startExpanded ? 0.65 : 0.35
        return progress >= commitThreshold
    }

    /// Whether the one-time quick-keys peek nudge should play on first
    /// appearance. Suppressed once seen or when Reduce Motion is enabled.
    static func shouldShowPeek(in defaults: UserDefaults = .standard, reduceMotion: Bool = UIAccessibility.isReduceMotionEnabled) -> Bool {
        !reduceMotion && !defaults.bool(forKey: peekSeenKey)
    }

    static func markPeekSeen(in defaults: UserDefaults = .standard) {
        if !defaults.bool(forKey: peekSeenKey) {
            defaults.set(true, forKey: peekSeenKey)
        }
    }
}
