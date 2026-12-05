import CoreGraphics

/// A pane's most urgent record, as the map and the bar show it: the state,
/// and a working program's progress when it reports one.
struct PaneRecord: Equatable {
    let state: String
}

/// A pane's place in a window, normalized to the window's room: the block,
/// its box, its name and its record.
struct PaneCell: Identifiable, Equatable {
    let block: String
    let rect: CGRect
    let name: String
    let record: PaneRecord?
    var agentActive: Bool = false

    var id: String { block }
}

/// One internal split border between two subtrees of a window's `PaneLayout`,
/// in normalized `[0, 1]` coordinates, used to render interactive drag-to-resize
/// gutters on iPad tiled layouts (docs/IOS-041-ipad-multiplexer.md).
struct PaneSplitGutter: Identifiable, Equatable {
    let id: String
    /// `"horizontal"` (left/right panes, vertical bar) or `"vertical"` (top/bottom panes, horizontal bar).
    let direction: String
    /// Leaf block on the before side of the border, passed as `before_block_id` to `session.resize_pane`.
    let beforeBlock: String
    /// Leaf block on the after side of the border, passed as `after_block_id` to `session.resize_pane`.
    let afterBlock: String
    /// Normalized bounding rect of this split node.
    let splitRect: CGRect
    /// Effective split ratio in `(0, 1)`.
    let ratio: CGFloat
    /// Normalized coordinate along the split axis (`x` for horizontal, `y` for vertical).
    let boundary: CGFloat
    /// Normalized start coordinate along the cross axis (`y` for horizontal, `x` for vertical).
    let spanStart: CGFloat
    /// Normalized end coordinate along the cross axis (`y` for horizontal, `x` for vertical).
    let spanEnd: CGFloat

    var isVerticalSplit: Bool { direction == "vertical" }
}

/// Stable identifier for a split node's border, shared between `paneCells` and
/// `paneSplitGutters` so live drag overrides apply to both in lockstep.
func paneSplitKey(direction: String, beforeBlock: String, afterBlock: String) -> String {
    "\(direction)|\(beforeBlock)|\(afterBlock)"
}

/// Rightmost/bottommost held leaf inside a `PaneLayout` subtree.
private func trailingHeldLeaf(_ n: PaneLayout, held: Set<String>) -> String? {
    if let b = n.block_id { return held.contains(b) ? b : nil }
    guard let s = n.split else { return nil }
    return trailingHeldLeaf(s.after, held: held) ?? trailingHeldLeaf(s.before, held: held)
}

/// Leftmost/topmost held leaf inside a `PaneLayout` subtree.
private func leadingHeldLeaf(_ n: PaneLayout, held: Set<String>) -> String? {
    if let b = n.block_id { return held.contains(b) ? b : nil }
    guard let s = n.split else { return nil }
    return leadingHeldLeaf(s.before, held: held) ?? leadingHeldLeaf(s.after, held: held)
}

/// The cells of a window's tiled panes, in layout order, from the view's
/// split tree. A leaf the window's panes do not hold is skipped, so the map
/// and the pane bar always show the same set. Without a tree, the panes go
/// in a row, as they do before a window is laid out.
/// When `ratioOverrides` is non-empty (during an interactive split drag),
/// cached server `node.rect` boxes are bypassed so panes track the live ratios.
func paneCells(
    layout: PaneLayout?,
    panes: [String],
    name: (String) -> String,
    record: (String) -> PaneRecord?,
    agentActive: (String) -> Bool = { _ in false },
    ratioOverrides: [String: CGFloat] = [:],
    ignoreNodeRects: Bool = false
) -> [PaneCell] {
    guard !panes.isEmpty else { return [] }
    let held = Set(panes)
    let useComputed = ignoreNodeRects || !ratioOverrides.isEmpty
    var out: [PaneCell] = []
    func walk(_ n: PaneLayout, _ rect: CGRect) {
        if let block = n.block_id {
            guard held.contains(block) else { return }
            let box = useComputed ? rect : (norm(n.rect) ?? rect)
            out.append(PaneCell(block: block, rect: box, name: name(block), record: record(block), agentActive: agentActive(block)))
            return
        }
        guard let split = n.split else { return }
        let r = useComputed ? rect : (norm(n.rect) ?? rect)
        let rawRatio: CGFloat
        if let before = trailingHeldLeaf(split.before, held: held),
           let after = leadingHeldLeaf(split.after, held: held),
           let override = ratioOverrides[paneSplitKey(direction: split.direction, beforeBlock: before, afterBlock: after)] {
            rawRatio = override
        } else {
            rawRatio = split.ratio
        }
        let ratio = min(max(rawRatio, 0.05), 0.95)
        let (a, b): (CGRect, CGRect)
        if split.direction == "vertical" {
            a = CGRect(x: r.minX, y: r.minY, width: r.width, height: r.height * ratio)
            b = CGRect(x: r.minX, y: r.minY + a.height, width: r.width, height: r.height - a.height)
        } else {
            a = CGRect(x: r.minX, y: r.minY, width: r.width * ratio, height: r.height)
            b = CGRect(x: r.minX + a.width, y: r.minY, width: r.width - a.width, height: r.height)
        }
        walk(split.before, a)
        walk(split.after, b)
    }
    if let layout {
        walk(layout, CGRect(x: 0, y: 0, width: 1, height: 1))
    }
    guard out.count == panes.count else {
        let n = CGFloat(panes.count)
        return panes.enumerated().map { i, block in
            PaneCell(block: block, rect: CGRect(x: CGFloat(i) / n, y: 0, width: 1 / n, height: 1), name: name(block), record: record(block), agentActive: agentActive(block))
        }
    }
    return out
}

/// All internal split borders of a window's `PaneLayout`, in tree order.
/// Returns empty when fewer than two held panes exist or `layout` is absent.
func paneSplitGutters(
    layout: PaneLayout?,
    panes: [String],
    ratioOverrides: [String: CGFloat] = [:],
    ignoreNodeRects: Bool = false
) -> [PaneSplitGutter] {
    guard panes.count > 1, let layout else { return [] }
    let held = Set(panes)
    let useComputed = ignoreNodeRects || !ratioOverrides.isEmpty
    var out: [PaneSplitGutter] = []
    func walk(_ n: PaneLayout, _ rect: CGRect) {
        guard let split = n.split else { return }
        let r = useComputed ? rect : (norm(n.rect) ?? rect)
        let beforeLeaf = trailingHeldLeaf(split.before, held: held)
        let afterLeaf = leadingHeldLeaf(split.after, held: held)
        let key = (beforeLeaf != nil && afterLeaf != nil)
            ? paneSplitKey(direction: split.direction, beforeBlock: beforeLeaf!, afterBlock: afterLeaf!)
            : nil
        let rawRatio = key.flatMap { ratioOverrides[$0] } ?? split.ratio
        let ratio = min(max(rawRatio, 0.05), 0.95)
        let (a, b): (CGRect, CGRect)
        if split.direction == "vertical" {
            a = CGRect(x: r.minX, y: r.minY, width: r.width, height: r.height * ratio)
            b = CGRect(x: r.minX, y: r.minY + a.height, width: r.width, height: r.height - a.height)
            if let key, let beforeLeaf, let afterLeaf {
                out.append(PaneSplitGutter(
                    id: key,
                    direction: "vertical",
                    beforeBlock: beforeLeaf,
                    afterBlock: afterLeaf,
                    splitRect: r,
                    ratio: ratio,
                    boundary: r.minY + a.height,
                    spanStart: r.minX,
                    spanEnd: r.maxX
                ))
            }
        } else {
            a = CGRect(x: r.minX, y: r.minY, width: r.width * ratio, height: r.height)
            b = CGRect(x: r.minX + a.width, y: r.minY, width: r.width - a.width, height: r.height)
            if let key, let beforeLeaf, let afterLeaf {
                out.append(PaneSplitGutter(
                    id: key,
                    direction: "horizontal",
                    beforeBlock: beforeLeaf,
                    afterBlock: afterLeaf,
                    splitRect: r,
                    ratio: ratio,
                    boundary: r.minX + a.width,
                    spanStart: r.minY,
                    spanEnd: r.maxY
                ))
            }
        }
        walk(split.before, a)
        walk(split.after, b)
    }
    walk(layout, CGRect(x: 0, y: 0, width: 1, height: 1))
    return out
}

/// A rect from the view's [x, y, w, h], normalized; nil when it is absent.
private func norm(_ r: [Double]?) -> CGRect? {
    guard let r, r.count == 4, r[2] > 0, r[3] > 0 else { return nil }
    return CGRect(x: r[0], y: r[1], width: r[2], height: r[3])
}

/// Which way a pane switch goes from the current pane.
enum PaneDirection {
    case left, right, up, down
}

/// The pane nearest the current one in a direction, by their places: a
/// candidate must lie mostly that way, so a swipe down from a pane that
/// spans the height does not jump to a diagonal. Nil when none is there.
func paneNeighbor(_ cells: [PaneCell], from current: String, direction: PaneDirection) -> String? {
    guard let here = cells.first(where: { $0.block == current }) else { return nil }
    let c = CGPoint(x: here.rect.midX, y: here.rect.midY)
    var best: (block: String, score: CGFloat)?
    for cell in cells where cell.block != current {
        let p = CGPoint(x: cell.rect.midX, y: cell.rect.midY)
        let dx = p.x - c.x, dy = p.y - c.y
        let primary: CGFloat, secondary: CGFloat
        switch direction {
        case .left: primary = -dx; secondary = abs(dy)
        case .right: primary = dx; secondary = abs(dy)
        case .up: primary = -dy; secondary = abs(dx)
        case .down: primary = dy; secondary = abs(dx)
        }
        guard primary > 0.001, primary >= secondary else { continue }
        let score = primary + secondary * 1.5
        if best == nil || score < best!.score { best = (cell.block, score) }
    }
    return best?.block
}

/// The axis a two-finger drag between panes moves along.
enum PaneAxis {
    case horizontal, vertical
}

/// The axis a pane drag locks to once its fingers have gone a few points:
/// the one they went farther along. Nil until then.
func paneDragAxis(_ translation: CGPoint, lockAfter: CGFloat = 10) -> PaneAxis? {
    guard max(abs(translation.x), abs(translation.y)) >= lockAfter else { return nil }
    return abs(translation.x) >= abs(translation.y) ? .horizontal : .vertical
}

/// The pane a drag brings, as the content follows the fingers: a drag
/// left (sign -1) brings the pane on the right, a drag up the one below.
func paneDragDirection(_ axis: PaneAxis, sign: CGFloat) -> PaneDirection {
    switch axis {
    case .horizontal: sign < 0 ? .right : .left
    case .vertical: sign < 0 ? .down : .up
    }
}

/// How far a drag has moved the panes along its way, 0 to 1: the fingers'
/// way over the page's size, no farther back or on than the panes go.
func paneDragProgress(_ along: CGFloat, sign: CGFloat, size: CGFloat) -> CGFloat {
    guard size > 0 else { return 0 }
    return min(max(along * sign / size, 0), 1)
}

/// How far the pane moves under a drag with no pane to bring: a fifth of
/// the fingers' way at first, less as they go, never 40 points.
func paneRubberBand(_ along: CGFloat, resistance: CGFloat = 0.2, limit: CGFloat = 40) -> CGFloat {
    let d = abs(along) * resistance
    let band = limit * d / (d + limit)
    return along < 0 ? -band : band
}

/// Whether a pane drag switches as the fingers lift: past 35% of the way,
/// or flung its way at 500 points a second. One flung back stays.
/// The velocity is along the drag's way, negative when flung back.
func paneDragCommits(progress: CGFloat, velocity: CGFloat) -> Bool {
    guard velocity > -200 else { return false }
    return progress >= 0.35 || velocity >= 500
}

/// The panes to open and to close so that every pane of the window stays
/// open: open, the blocks with a terminal (on the page or kept off it);
/// kept, those kept off it, which alone close.
func paneKeepChanges(open: [String], kept: [String], panes: [String]) -> (open: [String], close: [String]) {
    var seen = Set(open)
    let opening = panes.filter { seen.insert($0).inserted }
    let closing = kept.filter { !panes.contains($0) }
    return (opening, closing)
}

/// Pure layout metrics for `PaneBar`, shared between SwiftUI layout and tests.
enum PaneBarMetrics {
    static let height: CGFloat = 32
    static let tileWidth: CGFloat = 29
    static let horizontalTileHeight: CGFloat = 24
    static let verticalTileHeight: CGFloat = 26
    static let capsuleHorizontalPad: CGFloat = 6
    static let capsuleVerticalPad: CGFloat = 6
    static let itemSpacing: CGFloat = 8
    static let plusSize: CGFloat = 30
    /// Total width of the vertical trailing rail capsule (`tileWidth + 4 * 2`).
    static let verticalRailWidth: CGFloat = tileWidth + 8
    /// Minimum inline width: two tiles in the capsule plus the `+` button.
    static let minInlineWidth: CGFloat = tileWidth * 2 + capsuleHorizontalPad * 2 + itemSpacing + plusSize
    /// Matches `KeyBar`'s centered row width cap in `TerminalView.swift`.
    static let keyBarMaxWidth: CGFloat = 440
    /// Minimum page width where `ComposerBar` reserves trailing room for an
    /// inline `PaneBar` (iPhone Duo unfolded, landscape iPhone, iPad).
    static let composerInlineMinPageWidth: CGFloat = 560

    static func idealHorizontalWidth(count: Int) -> CGFloat {
        CGFloat(max(1, count)) * tileWidth + capsuleHorizontalPad * 2 + itemSpacing + plusSize
    }
}

/// Where `PaneBar` sits so it never claims a dedicated horizontal band above
/// `KeyBar` or `ComposerBar` (`paneInset = 0`).
enum PaneBarPlacement: Equatable {
    /// Inline on the same bottom row, immediately to the right of `KeyBar`'s
    /// 440 pt strip; `keyBarShift` shifts `KeyBar` left so the combined
    /// `[KeyBar + PaneBar]` cluster stays symmetrically centered.
    case bottomInlineKeyBar(leadingOffset: CGFloat, maxWidth: CGFloat, keyBarShift: CGFloat)
    /// Inline on the same bottom row at the trailing edge beside `ComposerBar`,
    /// which reserves `reservedWidth` on its trailing constraint.
    case bottomInlineComposer(reservedWidth: CGFloat, maxWidth: CGFloat)
    /// Vertical floating rail along the trailing edge above the bottom bar.
    case trailingRail
}

/// Chooses `PaneBar`'s placement from the available width and active bottom
/// chrome. Wide screens (iPhone Duo, landscape iPhone, iPad in Composer Mode)
/// place it inline on the bottom row; narrow screens and bar-less screens use
/// the vertical trailing rail.
func paneBarPlacement(
    pageWidth: CGFloat,
    paneCount: Int,
    hasBar: Bool,
    composerMode: Bool,
    trailingMargin: CGFloat = 12
) -> PaneBarPlacement {
    if composerMode {
        guard pageWidth >= PaneBarMetrics.composerInlineMinPageWidth else { return .trailingRail }
        let maxBudget = max(PaneBarMetrics.minInlineWidth, floor(pageWidth * 0.30))
        let maxWidth = min(PaneBarMetrics.idealHorizontalWidth(count: paneCount), maxBudget)
        return .bottomInlineComposer(reservedWidth: maxWidth + PaneBarMetrics.itemSpacing, maxWidth: maxWidth)
    }
    if hasBar {
        let horizontalMargin = max(12, trailingMargin)
        let available = pageWidth - horizontalMargin * 2 - PaneBarMetrics.keyBarMaxWidth - PaneBarMetrics.itemSpacing
        if available >= PaneBarMetrics.minInlineWidth {
            let maxWidth = min(PaneBarMetrics.idealHorizontalWidth(count: paneCount), available)
            let clusterWidth = PaneBarMetrics.keyBarMaxWidth + PaneBarMetrics.itemSpacing + maxWidth
            let clusterLeading = (pageWidth - clusterWidth) / 2
            let keyBarCenter = clusterLeading + PaneBarMetrics.keyBarMaxWidth / 2
            let keyBarShift = keyBarCenter - pageWidth / 2
            let paneLeading = clusterLeading + PaneBarMetrics.keyBarMaxWidth + PaneBarMetrics.itemSpacing
            return .bottomInlineKeyBar(leadingOffset: paneLeading, maxWidth: maxWidth, keyBarShift: keyBarShift)
        }
        return .trailingRail
    }
    return .trailingRail
}

/// Maps a local drag coordinate along `PaneBar`'s capsule to the clamped tile
/// index for single-finger scrubbing.
func paneScrubIndex(location: CGFloat, count: Int, padding: CGFloat, stride: CGFloat) -> Int? {
    guard count > 0, stride > 0 else { return nil }
    let raw = Int(floor((location - padding) / stride))
    return min(max(raw, 0), count - 1)
}

/// Trailing padding for the vertical `PaneBar` rail. When the side status bar
/// occupies the trailing column (e.g. folded iPhone Duo), centers the rail on
/// the same vertical axis as the clock and status ring.
func paneRailTrailingPadding(sideBar: Bool, rightInset: CGFloat, baseMargin: CGFloat = 10) -> CGFloat {
    guard sideBar, rightInset > PaneBarMetrics.verticalRailWidth else { return baseMargin }
    return max(baseMargin, (rightInset - PaneBarMetrics.verticalRailWidth) / 2)
}

/// Whether the floating `Heard` dictation preview should be shown at the
/// bottom of `TerminalScreen`. Only needed when neither the phone `KeyBar`
/// nor `ComposerBar` is hosting `VoiceCapsule` inline (i.e., iPad or
/// hardware-keyboard iPhone with Composer Mode off).
func showsFloatingVoicePreview(hasBar: Bool, composerMode: Bool) -> Bool {
    !hasBar && !composerMode
}

/// Which blocks of the current window should hold server size ownership
/// (`session.own_block`). When multiple panes are tiled simultaneously on
/// screen (iPad / unfolded Duo / landscape iPhone without an active zoom),
/// every visible pane keeps ownership so shifting focus never disowns an
/// unfocused pane or lets another client resize it. Otherwise only the
/// focused pane owns its block while off-screen kept panes stay disowned.
func paneOwnedBlocks(
    focused: String,
    panes: [String],
    simultaneousTiled: Bool,
    zoomed: String?
) -> Set<String> {
    let activeZoom = zoomed.flatMap { panes.contains($0) ? $0 : nil }
    guard simultaneousTiled, activeZoom == nil else { return [focused] }
    var owned = Set(panes)
    owned.insert(focused)
    return owned
}

/// Inputs that require refreshing hosted `Mic` / `VoiceCapsule` SwiftUI views
/// inside `TerminalRepresentable` and `ExternalComposerRepresentable`.
/// Tracking `terminalID` ensures hosted closures refresh when the active
/// terminal first attaches or switches panes/tabs on iPad, even while idle.
struct DictationHostState: Equatable {
    let said: Dictation.Said?
    let busy: Bool
    let composerMode: Bool
    let terminalID: ObjectIdentifier?
}
