import CoreGraphics
import Foundation
import SwiftUI
import UIKit

/// Display mode of the iPad vertical sidebar (docs/IOS-040-ipad-vertical-sidebar.md).
enum IPadSidebarMode: String, CaseIterable, Equatable, Sendable {
    case expanded
    case rail
    case hidden

    /// Default sidebar column width in points (full iPad / wide landscape).
    var width: CGFloat {
        width(for: 1024)
    }

    /// Responsive sidebar column width for regular×regular screens (unfolded iPhone Duo and iPad).
    func width(for containerWidth: CGFloat) -> CGFloat {
        let compactWide = containerWidth > 0 && containerWidth < 860
        switch self {
        case .expanded: return compactWide ? 216 : 252
        case .rail: return compactWide ? 58 : 64
        case .hidden: return 0
        }
    }

    /// Expanding the sidebar pushes the full-width detail canvas to the right
    /// instead of squeezing the tiled terminal panes (iPad and unfolded iPhone Duo).
    var pushesDetail: Bool {
        self == .expanded
    }

    var isVisible: Bool { self != .hidden }
}

/// Top safe-area baseline for regular×regular screens (iPad and unfolded iPhone Duo):
/// - On unfolded iPhone Duo landscape (`isSideStatusBar`), `safeAreaInsets.top` is 0, so enforce
///   a 24 pt baseline to keep top-left controls clear of the physical rounded corner.
/// - On unfolded iPhone Duo portrait (`top > 40`, not side status bar), never place interactive
///   controls above `safeAreaInsets.top` (the system status-bar band swallows touches); instead
///   keep the full `top` inset and trim extra padding below it.
/// - On iPad (`top ≈ 24`), keep the system top safe area unchanged.
enum IPadSafeArea {
    static let sideStatusBarMinTopInset: CGFloat = 24

    static func isSideStatusBar(left: CGFloat, right: CGFloat, top: CGFloat) -> Bool {
        let side = max(left, right)
        return side >= 40 && min(left, right) < 10 && top < side
    }

    static func isDuoPortraitTop(left: CGFloat, right: CGFloat, top: CGFloat) -> Bool {
        !isSideStatusBar(left: left, right: right, top: top) && top > 40
    }

    /// Container safe-area edges that `TerminalScreen`'s content `ZStack` ignores.
    ///
    /// On the regular×regular tiled canvas (iPad and unfolded iPhone Duo),
    /// `HostListView.iPadShell` already keeps the detail column inside the
    /// horizontal safe area and translates it via `.offset(x:)` when the
    /// sidebar expands. Ignoring `.trailing`/`.leading` here would expand
    /// `pageSize.width` into the side status bar only while unpushed and
    /// collapse it back when pushed off-screen, triggering a spurious PTY
    /// resize on every sidebar toggle. Keeping horizontal safe-area respect
    /// keeps `pageSize.width` constant while `.background` still fills behind
    /// the side status bar.
    static func terminalIgnoredEdges(
        side: Bool,
        row: Bool,
        tiled: Bool,
        left: CGFloat,
        right: CGFloat
    ) -> Edge.Set {
        guard !tiled, side else { return .top }
        if row { return .horizontal }
        let column: Edge.Set = left > right ? .leading : .trailing
        return [.top, column]
    }

    /// Extra top padding for views that already respect the top safe area (legacy helper).
    static func extraTopPadding(left: CGFloat, right: CGFloat, top: CGFloat) -> CGFloat {
        guard isSideStatusBar(left: left, right: right, top: top) else { return 0 }
        return max(0, sideStatusBarMinTopInset - top)
    }

    /// Effective top baseline from the screen's top edge (never smaller than `top`, so interactive
    /// controls never sit inside the system status-bar hit-test region).
    static func effectiveTopInset(left: CGFloat, right: CGFloat, top: CGFloat) -> CGFloat {
        if isSideStatusBar(left: left, right: right, top: top) {
            return max(top, sideStatusBarMinTopInset)
        }
        return top
    }

    /// Shared top offset from the screen's top edge for the 44 pt top chrome row
    /// (`IPadVerticalSidebar` header and `TerminalScreen` floating header bar) so both
    /// sit on the exact same vertical centerline across iPad (fullscreen and windowed),
    /// Duo landscape, Duo portrait, and large iPhone landscape (`top == 0`).
    static func headerTopOffset(left: CGFloat, right: CGFloat, top: CGFloat) -> CGFloat {
        let base = effectiveTopInset(left: left, right: right, top: top)
        let extra: CGFloat = isDuoPortraitTop(left: left, right: right, top: top) ? 0 : 6
        return max(8, base + extra)
    }

    /// Total top padding from the top edge of the screen for `IPadVerticalSidebar`'s expanded header.
    static func sidebarHeaderTopPadding(left: CGFloat, right: CGFloat, top: CGFloat) -> CGFloat {
        headerTopOffset(left: left, right: right, top: top)
    }

    /// Whether the `sidebar.left` toggle button should live in the detail content header
    /// (left of the session title) instead of inside the sidebar column:
    /// - Always when the sidebar is hidden (to restore it).
    /// - In non-fullscreen iPad windows (`topCornerWidth > 0`) when in `.rail` mode,
    ///   so the toggle sits on the top row right beside the traffic lights just like `.hidden`
    ///   instead of being pushed down inside the 64 pt rail.
    static func showsSidebarToggleInDetail(mode: IPadSidebarMode, topCornerWidth: CGFloat) -> Bool {
        mode == .hidden || (mode == .rail && topCornerWidth > 0)
    }

    /// Leading inset for the top-leading `SpacePicker` (windowed expanded sidebar header)
    /// and hidden-sidebar `TerminalScreen` `sidebar.left` button so they sit cleanly
    /// beside the iPadOS 26+ non-fullscreen window controls (`containerCornerInsets.topLeading.width`).
    static func headerLeadingInset(topCornerWidth: CGFloat, baseLeading: CGFloat = 12) -> CGFloat {
        guard topCornerWidth > 0 else { return baseLeading }
        return max(baseLeading, topCornerWidth + 4)
    }

    /// Leading padding for `TerminalScreen`'s floating top chrome bar when it hosts the
    /// `sidebar.left` button: keeps the button at the exact same window x-coordinate beside
    /// the traffic lights in both `.hidden` (`sidebarWidth == 0`) and windowed `.rail` modes.
    static func detailHeaderLeadingInset(
        showsSidebarToggle: Bool,
        topCornerWidth: CGFloat,
        sidebarWidth: CGFloat
    ) -> CGFloat {
        guard showsSidebarToggle else { return IPadPaneTile.outerPadding }
        if topCornerWidth > 0 {
            return max(IPadPaneTile.outerPadding, headerLeadingInset(topCornerWidth: topCornerWidth) - sidebarWidth)
        }
        return 12
    }

    /// Top padding for the 64 pt compact icon rail's `sidebar.left` button. Because the rail
    /// column is too narrow to place the button beside the traffic lights horizontally, only
    /// the rail shifts its top button below `topCornerHeight` in non-fullscreen windows while
    /// keeping the terminal header on the normal top row.
    static func railHeaderTopPadding(
        left: CGFloat,
        right: CGFloat,
        top: CGFloat,
        topCornerHeight: CGFloat = 0
    ) -> CGFloat {
        guard topCornerHeight > 0 else { return headerTopOffset(left: left, right: right, top: top) }
        return effectiveTopInset(left: left, right: right, top: top) + topCornerHeight + 4
    }

    /// Bottom inset from the screen's bottom edge (`max(bottomSafeArea, minimum)`), avoiding
    /// double-padding when a home-indicator safe area is already present.
    static func effectiveBottomInset(bottom: CGFloat, minimum: CGFloat = 10) -> CGFloat {
        max(bottom, minimum)
    }

    /// Extra bottom padding inside a view that already respects the bottom safe area,
    /// yielding a total distance of `max(bottomSafeArea, minimum)` from the screen edge.
    static func extraBottomPadding(bottomSafeArea: CGFloat, minimum: CGFloat = IPadPaneTile.outerPadding) -> CGFloat {
        max(0, minimum - bottomSafeArea)
    }

    /// Bottom inset for `IPadVerticalSidebar`'s 48 pt footer buttons so their height, bottom edge,
    /// top edge, and centerline match the 48 pt KeyBar and ComposerBar inside tiled pane cards
    /// (`cardBottom + 4 inner + 2 bar inset = cardBottom + 6`) on both iPad and Duo.
    static func sidebarFooterBottomInset(bottom: CGFloat, hasKeyBar: Bool = true) -> CGFloat {
        max(bottom, IPadPaneTile.outerPadding) + 6
    }

    /// Maximum width for the iPad top-bar title capsule so it never collides with
    /// adjacent chrome buttons or the top-trailing Developer Mode pill.
    static func titlePillMaxWidth(
        pageWidth: CGFloat,
        showSidebarButton: Bool,
        hasPortsButton: Bool = false,
        developerMode: Bool = false,
        topCornerWidth: CGFloat = 0
    ) -> CGFloat {
        let extraLeading: CGFloat = showSidebarButton ? max(0, topCornerWidth - 12) : 0
        let chromeReserve: CGFloat = (showSidebarButton ? 136 : 82)
            + extraLeading
            + (hasPortsButton ? 54 : 0)
            + (developerMode ? 196 : 0)
        return min(380, max(140, pageWidth - chromeReserve))
    }
}

/// Single source of truth for `IPadVerticalSidebar` horizontal grid, icon columns,
/// trailing action slots, and floating-footer scroll clearance inside the floating glass panel.
enum IPadSidebarMetrics {
    /// Outer margin around the sidebar column (0 for the flush edge-to-edge sidebar).
    static let panelInset: CGFloat = 0
    /// Outer margin inside the panel for floating chrome, capsules, search bar, demo banner, and tab pills.
    static let outerInset: CGFloat = 10
    /// Inner horizontal padding inside capsules and list rows so all content shares one vertical rail.
    static let rowInnerPadding: CGFloat = 8
    /// Unified leading/trailing content edge inside the panel (`outerInset + rowInnerPadding = 18 pt`).
    static var contentInset: CGFloat { outerInset + rowInnerPadding }

    /// Fixed icon column width for host headers so host names align across differing SF Symbols.
    static let hostIconWidth: CGFloat = 16
    /// Fixed leading mark column width for project groups and "No Project" rows.
    static let groupIconWidth: CGFloat = 14
    /// Fixed size for trailing row action buttons (`+`, `folder.badge.plus`).
    static let trailingActionSize: CGFloat = 24
    /// Fixed width for trailing disclosure chevrons (and empty placeholders when a group has no tabs).
    static let trailingChevronWidth: CGFloat = 20
    /// Height of the inline quick-launcher `New Tab` row under expanded projects and `No Project`.
    static let quickLauncherRowHeight: CGFloat = 34
    /// Size of each monochrome brand glyph inside the quick-launcher row.
    static let quickLauncherGlyphSize: CGFloat = 13
    /// Tap width of each pinned agent glyph button in the quick-launcher cluster.
    static let quickLauncherButtonWidth: CGFloat = 24
    /// Tap width of the trailing `▾` menu button in the quick-launcher cluster.
    static let quickLauncherChevronWidth: CGFloat = 22

    /// Height of the floating footer buttons (`IPadVerticalSidebar.buttonSize`).
    static let footerButtonSize: CGFloat = 48
    /// Top padding above the floating footer row.
    static let footerTopPadding: CGFloat = 8
    /// Breathing room between the last scrolled row and the top edge of the floating footer.
    static let scrollFooterGap: CGFloat = 12

    /// Panel-local leading padding for `expandedHeader` after accounting for `panelInset`.
    static func headerLeading(headerLeadingInset: CGFloat) -> CGFloat {
        max(outerInset, headerLeadingInset - panelInset)
    }

    /// Extra leading padding for header content (`SpacePicker` / Inbox title) so it aligns with
    /// `contentInset` (18 pt inside the panel) in fullscreen while staying flush beside traffic
    /// lights in non-fullscreen iPad windows.
    static func headerContentLeadingPadding(headerLeadingInset: CGFloat) -> CGFloat {
        let local = headerLeading(headerLeadingInset: headerLeadingInset)
        guard local <= max(outerInset, 12) else { return 0 }
        return max(0, contentInset - local)
    }

    /// Panel-local bottom inset for the floating footer buttons after accounting for `panelInset`.
    static func panelFooterBottomInset(footerBottomInset: CGFloat) -> CGFloat {
        max(8, footerBottomInset - panelInset)
    }

    /// Bottom scroll content padding so the last sidebar row clears the floating glass footer.
    static func scrollBottomPadding(footerBottomInset: CGFloat) -> CGFloat {
        footerButtonSize + footerTopPadding + panelFooterBottomInset(footerBottomInset: footerBottomInset) + scrollFooterGap
    }
}

/// Pure state transitions for the three-state iPad vertical sidebar.
struct IPadSidebarState: Equatable, Sendable {
    var mode: IPadSidebarMode
    var lastVisible: IPadSidebarMode

    init(mode: IPadSidebarMode = .expanded, lastVisible: IPadSidebarMode = .expanded) {
        self.mode = mode
        self.lastVisible = lastVisible == .hidden ? .expanded : lastVisible
    }

    /// Default sidebar state for regular-width layouts: expanded on regular×regular (iPad / Duo),
    /// compact icon rail on regular×compact (large iPhone landscape) to preserve terminal width.
    static func defaultState(compactHeight: Bool) -> IPadSidebarState {
        compactHeight
            ? IPadSidebarState(mode: .rail, lastVisible: .rail)
            : IPadSidebarState(mode: .expanded, lastVisible: .expanded)
    }

    static func modeKey(compactHeight: Bool) -> String {
        compactHeight ? "iphoneLandscapeSidebarMode" : "ipadSidebarMode"
    }

    static func lastVisibleKey(compactHeight: Bool) -> String {
        compactHeight ? "iphoneLandscapeSidebarLastVisible" : "ipadSidebarLastVisible"
    }

    /// Toggles between hidden and the last visible width (`⌘\`).
    mutating func toggleVisibility() {
        if mode == .hidden {
            mode = lastVisible
        } else {
            lastVisible = mode
            mode = .hidden
        }
    }

    /// Toggles between expanded (252 pt) and compact icon rail (64 pt) (`⇧⌘\`).
    mutating func toggleCompact() {
        if mode == .rail {
            mode = .expanded
            lastVisible = .expanded
        } else {
            mode = .rail
            lastVisible = .rail
        }
    }

    /// Ensures the sidebar is visible in expanded mode (for example when opening search).
    mutating func showExpanded() {
        mode = .expanded
        lastVisible = .expanded
    }
}

/// A single tab entry rendered in the 64 pt compact icon rail.
struct IPadRailItem: Identifiable, Equatable {
    let id: String
    let groupKey: String
    let hostID: UUID
    let sessionID: String
    let windowID: String
    let block: String
    let allBlocks: Set<String>
    let title: String
    let program: String?
    let state: String?
    let progress: Int?
    let agent: Bool
    var scheduled: Bool = false

    func matches(_ target: TerminalTarget?) -> Bool {
        guard let target else { return false }
        return target.host == hostID && target.session == sessionID && allBlocks.contains(target.block)
    }

    var target: TerminalTarget {
        TerminalTarget(host: hostID, session: sessionID, block: block, title: title)
    }
}

/// Pure builder that flattens visible tabs into compact rail items.
enum IPadRailBuilder {
    /// Matches `HostSection.key(_:_:)` for `expanded` / `collapsed` set lookups.
    static func projectKey(_ host: Host, _ id: String) -> String {
        host.id.uuidString + "|" + id
    }

    /// Collects tabs for the compact icon rail from the hosts shown in the current space.
    static func items(
        hosts: [Host],
        space: String,
        book: SpaceBook,
        expanded: Set<String>,
        collapsed: Set<String>,
        current: TerminalTarget?
    ) -> [IPadRailItem] {
        var out: [IPadRailItem] = []
        for host in hosts where host.status == .online {
            let hostKey = host.id.uuidString
            if collapsed.contains(hostKey) { continue }
            if host.hasProjects {
                let mine = host.sessions.filter { s in
                    s.project.map { book.space($0.space, on: hostKey) == space } ?? false
                }
                let (recent, older) = ProjectOrder.split(mine, used: { $0.project?.used }, name: \.label)
                let orderedProjects = recent + older
                for s in orderedProjects {
                    let key = projectKey(host, s.id)
                    let holdsCurrent = current.map { $0.host == host.id && $0.session == s.id } ?? false
                    guard expanded.contains(key) || holdsCurrent else { continue }
                    appendWindows(of: s, host: host, groupKey: "p:\(hostKey):\(s.id)", into: &out)
                }
                let loose = host.sessions.filter { $0.project == nil }
                let looseKey = projectKey(host, "loose")
                let looseHoldsCurrent = current.map { c in c.host == host.id && loose.contains { $0.id == c.session } } ?? false
                if !collapsed.contains(looseKey) || looseHoldsCurrent {
                    for s in loose {
                        appendWindows(of: s, host: host, groupKey: "l:\(hostKey)", into: &out)
                    }
                }
            } else {
                for s in host.sessions where !collapsed.contains(s.id) {
                    appendWindows(of: s, host: host, groupKey: "s:\(hostKey):\(s.id)", into: &out)
                }
            }
        }
        return out
    }

    /// Collects Inbox tabs for the compact icon rail when Inbox mode is active.
    static func inboxItems(hosts: [Host]) -> [IPadRailItem] {
        let raw = hosts.flatMap { $0.inbox(matching: "") }
        let sections = Inbox.sections(raw)
        var out: [IPadRailItem] = []
        for group in sections.attention {
            for item in group.items {
                guard let host = hosts.first(where: { $0.id == item.host }) else { continue }
                out.append(makeItem(host: host, sessionID: item.session, window: item.window, block: item.block, groupKey: "inbox:attention"))
            }
        }
        for item in sections.working {
            guard let host = hosts.first(where: { $0.id == item.host }) else { continue }
            out.append(makeItem(host: host, sessionID: item.session, window: item.window, block: item.block, groupKey: "inbox:working"))
        }
        return out
    }

    private static func appendWindows(of session: Host.Session, host: Host, groupKey: String, into out: inout [IPadRailItem]) {
        for w in session.view?.windows ?? [] {
            guard let block = w.block else { continue }
            out.append(makeItem(host: host, sessionID: session.id, window: w, block: block, groupKey: groupKey))
        }
    }

    private static func makeItem(host: Host, sessionID: String, window: SessionView.Window, block: String, groupKey: String) -> IPadRailItem {
        let status = host.status([block] + window.panes)
        var all = Set(window.panes)
        all.insert(block)
        return IPadRailItem(
            id: "\(host.id.uuidString)/\(sessionID)/\(window.window_id)",
            groupKey: groupKey,
            hostID: host.id,
            sessionID: sessionID,
            windowID: window.window_id,
            block: block,
            allBlocks: all,
            title: host.title(window),
            program: host.blocks[block]?.program,
            state: status?.state,
            progress: status?.progress,
            agent: host.windowAgentState(window) != nil,
            scheduled: host.isScheduled([block] + window.panes)
        )
    }
}

/// Pure pixel-rect layout for simultaneous multi-pane tiling on regular-width iPad
/// (docs/IOS-041-ipad-multiplexer.md).
enum IPadPaneTile {
    static let cornerRadius: CGFloat = 12
    static let outerPadding: CGFloat = 8
    static let gutter: CGFloat = 8
    static let innerPaddingHorizontal: CGFloat = 12
    static let innerPaddingVertical: CGFloat = 10
    static let minCompactTileHeight: CGFloat = 220
    static let minCompactTileWidth: CGFloat = 220
    /// Extra bottom gap for the external `ComposerBar` below tiled panels, matching
    /// `IPadSafeArea.sidebarFooterBottomInset` (`max(bottom, outerPadding) + 6`).
    static let externalComposerBottomGap: CGFloat = 6

    /// Bottom inset from the safe-area-bounded canvas bottom to the external `ComposerBar`
    /// on regular-width tiled screens, aligning its 48 pt pill 0 pt with `IPadVerticalSidebar`'s
    /// 48 pt footer buttons.
    static func externalComposerBottomOffset(bottomSafeArea: CGFloat) -> CGFloat {
        IPadSafeArea.extraBottomPadding(bottomSafeArea: bottomSafeArea) + externalComposerBottomGap
    }

    /// Total bottom padding reserved for `IPadPaneTile.frame` on regular-width tiled screens.
    /// When `externalComposer` is active, reserves the resting `ComposerBar` height + its bottom
    /// offset + `gutter` so every tiled panel ends cleanly above the resting compose bar.
    /// Opening the software keyboard never changes this padding (no panel resize or PTY reflow);
    /// `TerminalView` slides its content via transform instead, matching iPhone.
    static func canvasBottomPadding(
        bottomSafeArea: CGFloat,
        externalComposer: Bool,
        composerRestingHeight: CGFloat = 48
    ) -> CGFloat {
        let base = IPadSafeArea.extraBottomPadding(bottomSafeArea: bottomSafeArea)
        guard externalComposer else { return base }
        return base + externalComposerBottomGap + composerRestingHeight + gutter
    }

    /// Whether multi-pane windows can render all panes simultaneously on this canvas.
    /// - On `regular × regular` screens (iPad and unfolded iPhone Duo), always returns `true`.
    /// - On `regular × compact` screens (large iPhone landscape), enables simultaneous tiling
    ///   only when every pane meets readable height and width thresholds (pure horizontal splits),
    ///   falling back to single-pane focus + `PaneSwitcher` whenever a vertical split or narrow
    ///   column would squeeze panes below those thresholds.
    static func canTileSimultaneously(
        rects: [CGRect],
        in canvasSize: CGSize,
        topInset: CGFloat,
        trailingInset: CGFloat = 0,
        padding: CGFloat = outerPadding,
        bottomPadding: CGFloat? = nil,
        gap: CGFloat = gutter,
        compactHeight: Bool
    ) -> Bool {
        guard compactHeight, rects.count > 1 else { return true }
        guard canvasSize.width > 0, canvasSize.height > 0 else {
            return rects.allSatisfy { $0.height >= 0.99 && $0.width >= 0.30 }
        }
        return rects.allSatisfy { rect in
            let pixel = frame(
                for: rect,
                in: canvasSize,
                topInset: topInset,
                trailingInset: trailingInset,
                padding: padding,
                bottomPadding: bottomPadding,
                gap: gap
            )
            return pixel.height >= minCompactTileHeight && pixel.width >= minCompactTileWidth
        }
    }

    /// Maps a normalized `[0, 1] x [0, 1]` pane rectangle into pixel coordinates inside `canvasSize`,
    /// keeping `outerPadding` on canvas edges, reserving `trailingInset` for a side status bar
    /// column (e.g. unfolded iPhone Duo landscape), and exact `gutter` between neighboring panes.
    static func frame(
        for normalized: CGRect,
        in canvasSize: CGSize,
        topInset: CGFloat,
        trailingInset: CGFloat = 0,
        padding: CGFloat = outerPadding,
        bottomPadding: CGFloat? = nil,
        gap: CGFloat = gutter
    ) -> CGRect {
        let bottomPad = bottomPadding ?? padding
        let usableW = max(0, canvasSize.width - trailingInset - 2 * padding)
        let usableH = max(0, canvasSize.height - topInset - padding - bottomPad)
        guard usableW > 0, usableH > 0 else { return .zero }

        let halfGap = gap / 2
        let leftInset: CGFloat = normalized.minX > 0.001 ? halfGap : 0
        let rightInset: CGFloat = normalized.maxX < 0.999 ? halfGap : 0
        let topGap: CGFloat = normalized.minY > 0.001 ? halfGap : 0
        let bottomGap: CGFloat = normalized.maxY < 0.999 ? halfGap : 0

        let x = padding + normalized.minX * usableW + leftInset
        let y = topInset + padding + normalized.minY * usableH + topGap
        let w = max(1, normalized.width * usableW - leftInset - rightInset)
        let h = max(1, normalized.height * usableH - topGap - bottomGap)
        return CGRect(x: x, y: y, width: w, height: h)
    }

    /// How many points of a tiled pane extend past the visible trailing edge of the window
    /// when the expanded sidebar pushes the detail canvas right by `pushedOffsetX`.
    static func offscreenTrailing(
        paneRect: CGRect,
        canvasWidth: CGFloat,
        pushedOffsetX: CGFloat
    ) -> CGFloat {
        guard pushedOffsetX > 0, canvasWidth > 0 else { return 0 }
        return max(0, (paneRect.maxX + pushedOffsetX) - canvasWidth)
    }

    /// Clamped ratio bounds for interactive split-gutter dragging on iPad.
    static let minSplitRatio: CGFloat = 0.15
    static let maxSplitRatio: CGFloat = 0.85
    /// Touch/pointer hit target breadth centered on the 8 pt gutter between tiled panes.
    static let gutterHitBreadth: CGFloat = 24

    /// Frame in canvas coordinates for a split gutter's interactive hit strip,
    /// centered directly on the 8 pt gap between the adjacent tiled pane cards.
    static func gutterFrame(
        for gutter: PaneSplitGutter,
        in canvasSize: CGSize,
        topInset: CGFloat,
        trailingInset: CGFloat = 0,
        padding: CGFloat = outerPadding,
        bottomPadding: CGFloat? = nil,
        hitBreadth: CGFloat = gutterHitBreadth
    ) -> CGRect {
        let bottomPad = bottomPadding ?? padding
        let usableW = max(0, canvasSize.width - trailingInset - 2 * padding)
        let usableH = max(0, canvasSize.height - topInset - padding - bottomPad)
        guard usableW > 0, usableH > 0 else { return .zero }

        if gutter.isVerticalSplit {
            let centerY = topInset + padding + gutter.boundary * usableH
            let x = padding + gutter.spanStart * usableW
            let w = max(1, (gutter.spanEnd - gutter.spanStart) * usableW)
            return CGRect(x: x, y: centerY - hitBreadth / 2, width: w, height: hitBreadth)
        } else {
            let centerX = padding + gutter.boundary * usableW
            let y = topInset + padding + gutter.spanStart * usableH
            let h = max(1, (gutter.spanEnd - gutter.spanStart) * usableH)
            return CGRect(x: centerX - hitBreadth / 2, y: y, width: hitBreadth, height: h)
        }
    }

    /// Computes the clamped new ratio for a split gutter given its starting ratio
    /// and drag translation in canvas coordinates.
    static func resizedRatio(
        for gutter: PaneSplitGutter,
        startRatio: CGFloat,
        translation: CGSize,
        in canvasSize: CGSize,
        topInset: CGFloat,
        trailingInset: CGFloat = 0,
        padding: CGFloat = outerPadding,
        bottomPadding: CGFloat? = nil
    ) -> CGFloat {
        let bottomPad = bottomPadding ?? padding
        let usableW = max(0, canvasSize.width - trailingInset - 2 * padding)
        let usableH = max(0, canvasSize.height - topInset - padding - bottomPad)
        let span = gutter.isVerticalSplit
            ? gutter.splitRect.height * usableH
            : gutter.splitRect.width * usableW
        guard span > 1 else { return min(max(startRatio, minSplitRatio), maxSplitRatio) }
        let delta = (gutter.isVerticalSplit ? translation.height : translation.width) / span
        return min(max(startRatio + delta, minSplitRatio), maxSplitRatio)
    }
}

/// Pure horizontal column-strip geometry, scroll clamping, rubber-banding,
/// snap targeting, and auto-reveal for iPad windows with 3+ horizontal columns
/// (docs/IOS-051-ipad-scrollable-columns.md).
enum IPadColumnStrip {
    static let visibleColumnCount = 2
    /// Symmetrical edge-peek margin reserved per side when 3+ columns are
    /// present: shows `2 * edgePeek` (20 pt) of the next/previous card at the
    /// ends and `edgePeek` (10 pt) on both sides at middle positions, while
    /// keeping `columnWidth` constant across all scroll offsets (zero PTY resize).
    static let edgePeek: CGFloat = 10
    static let minColumnWidthFraction: CGFloat = 0.30
    static let maxColumnWidthFraction: CGFloat = 0.85
    static let minColumnPixelWidth: CGFloat = 220
    static let flickVelocityThreshold: CGFloat = 450
    static let projectionSeconds: CGFloat = 0.18
    static let rubberBandFactor: CGFloat = 0.35

    /// One top-level horizontal column in the strip. Each column holds either
    /// a single pane or a vertical (or nested) subtree laid out inside its
    /// local `[0, 1] x [0, 1]` coordinates.
    struct Column: Equatable {
        let index: Int
        let blocks: [String]
        let cells: [PaneCell]
        let gutters: [PaneSplitGutter]

        /// Stable identifier for persisting per-column width overrides across
        /// neighboring splits/closes.
        var key: String { blocks.first ?? "col-\(index)" }
    }

    /// Precomputed variable-width strip geometry for `columns`.
    struct StripMetrics: Equatable {
        let widths: [CGFloat]
        let origins: [CGFloat]
        let snapOffsets: [CGFloat]
        let maxScrollOffset: CGFloat

        var maxSnapIndex: Int { max(0, snapOffsets.count - 1) }
    }

    /// Whether a window with `columnCount` top-level columns uses the
    /// scrollable two-up strip instead of fitting all columns into one screen.
    static func isScrollable(columnCount: Int) -> Bool {
        columnCount > visibleColumnCount
    }

    /// Extracts top-level horizontal columns from `layout` in left-to-right
    /// order. Any leaf or vertical split node becomes one column whose inner
    /// panes keep their local ratios and internal gutters.
    static func columns(
        layout: PaneLayout?,
        panes: [String],
        ratioOverrides: [String: CGFloat] = [:]
    ) -> [Column] {
        guard !panes.isEmpty else { return [] }
        let held = Set(panes)
        var nodes: [PaneLayout] = []
        func collect(_ n: PaneLayout) {
            if let split = n.split, split.direction != "vertical" {
                collect(split.before)
                collect(split.after)
                return
            }
            if !heldBlocks(in: n, held: held).isEmpty {
                nodes.append(n)
            }
        }
        if let layout {
            collect(layout)
        }
        let collectedCount = nodes.reduce(0) { $0 + heldBlocks(in: $1, held: held).count }
        guard !nodes.isEmpty, collectedCount == panes.count else {
            return panes.enumerated().map { index, block in
                Column(
                    index: index,
                    blocks: [block],
                    cells: [PaneCell(block: block, rect: CGRect(x: 0, y: 0, width: 1, height: 1), name: "", record: nil)],
                    gutters: []
                )
            }
        }
        return nodes.enumerated().map { index, node in
            let blocks = heldBlocks(in: node, held: held)
            let localCells = paneCells(
                layout: node,
                panes: blocks,
                name: { _ in "" },
                record: { _ in nil },
                ratioOverrides: ratioOverrides,
                ignoreNodeRects: true
            )
            let localGutters = paneSplitGutters(
                layout: node,
                panes: blocks,
                ratioOverrides: ratioOverrides,
                ignoreNodeRects: true
            )
            return Column(index: index, blocks: blocks, cells: localCells, gutters: localGutters)
        }
    }

    private static func heldBlocks(in node: PaneLayout, held: Set<String>) -> [String] {
        if let block = node.block_id {
            return held.contains(block) ? [block] : []
        }
        guard let split = node.split else { return [] }
        return heldBlocks(in: split.before, held: held) + heldBlocks(in: split.after, held: held)
    }

    /// Constant width of one column in the 3+ column scrollable strip,
    /// reserving `edgePeek` per side so off-screen neighbors always peek into
    /// view without ever resizing terminals while scrolling.
    static func columnWidth(
        in canvasSize: CGSize,
        trailingInset: CGFloat = 0,
        padding: CGFloat = IPadPaneTile.outerPadding,
        gap: CGFloat = IPadPaneTile.gutter
    ) -> CGFloat {
        let usableW = max(0, canvasSize.width - trailingInset - 2 * padding - 2 * edgePeek)
        return max(1, (usableW - gap) / CGFloat(visibleColumnCount))
    }

    /// Distance from the leading edge of column `i` to column `i + 1`.
    static func columnStride(
        in canvasSize: CGSize,
        trailingInset: CGFloat = 0,
        padding: CGFloat = IPadPaneTile.outerPadding,
        gap: CGFloat = IPadPaneTile.gutter
    ) -> CGFloat {
        columnWidth(in: canvasSize, trailingInset: trailingInset, padding: padding, gap: gap) + gap
    }

    /// Computes per-column pixel widths, strip origins, and snapped scroll
    /// offsets honoring optional per-column width fractions (`widthFractions`
    /// keyed by `Column.key`). When `widthFractions` is empty, matches the
    /// uniform two-up peek layout identically.
    static func metrics(
        for columns: [Column],
        widthFractions: [String: CGFloat] = [:],
        in canvasSize: CGSize,
        trailingInset: CGFloat = 0,
        padding: CGFloat = IPadPaneTile.outerPadding,
        gap: CGFloat = IPadPaneTile.gutter
    ) -> StripMetrics {
        guard !columns.isEmpty else {
            return StripMetrics(widths: [], origins: [], snapOffsets: [0], maxScrollOffset: 0)
        }
        let usableW = max(1, canvasSize.width - trailingInset - 2 * padding - 2 * edgePeek)
        let defaultW = max(1, (usableW - gap) / CGFloat(visibleColumnCount))
        let minW = min(defaultW, max(minColumnPixelWidth, usableW * minColumnWidthFraction))
        let maxW = max(defaultW, usableW * maxColumnWidthFraction)

        var widths: [CGFloat] = []
        widths.reserveCapacity(columns.count)
        var origins: [CGFloat] = []
        origins.reserveCapacity(columns.count)
        var cursor = padding
        for col in columns {
            let w: CGFloat = if let frac = widthFractions[col.key] {
                min(max(frac * usableW, minW), maxW)
            } else {
                defaultW
            }
            origins.append(cursor)
            widths.append(w)
            cursor += w + gap
        }
        let totalEnd = (origins.last ?? padding) + (widths.last ?? 0)
        let viewportEnd = canvasSize.width - trailingInset - padding
        let maxScroll = max(0, totalEnd - viewportEnd)

        var snaps: [CGFloat] = [0]
        if maxScroll > 0.5 {
            for idx in 1..<columns.count {
                let raw = max(0, origins[idx] - (padding + edgePeek))
                let clamped = min(raw, maxScroll)
                if let last = snaps.last, clamped - last > 0.5 {
                    snaps.append(clamped)
                }
                if clamped >= maxScroll - 0.5 {
                    break
                }
            }
            if let last = snaps.last, maxScroll - last > 0.5 {
                snaps.append(maxScroll)
            }
        }
        return StripMetrics(widths: widths, origins: origins, snapOffsets: snaps, maxScrollOffset: maxScroll)
    }

    /// Chooses which column the gutter right after `columnIndex` resizes using
    /// one unified rule: focus owns the resize. If the right neighbor
    /// (`columnIndex + 1`) is focused, this gutter is its leading edge so
    /// dragging left expands it leftward (`growsLeft == true`); otherwise it
    /// resizes `columnIndex` rightward (`growsLeft == false`).
    static func resizeTarget(
        forGutterAfter columnIndex: Int,
        columns: [Column],
        focusedBlock: String
    ) -> (column: Column, growsLeft: Bool)? {
        guard columnIndex >= 0, columnIndex < columns.count - 1 else { return nil }
        if columns[columnIndex + 1].blocks.contains(focusedBlock) {
            return (columns[columnIndex + 1], true)
        }
        return (columns[columnIndex], false)
    }

    /// Scroll offset during a column-resize drag so the stationary edge of the
    /// resized column stays anchored on screen while its dragged edge tracks
    /// the finger 1:1:
    /// - `growsLeft == true`: keeps the right edge anchored (`startScrollX + deltaW`).
    /// - `growsLeft == false`: keeps the left edge anchored (`startScrollX`).
    static func resizeScrollOffset(
        startScrollX: CGFloat,
        startWidth: CGFloat,
        currentWidth: CGFloat,
        growsLeft: Bool,
        maxScrollOffset: CGFloat
    ) -> CGFloat {
        let raw = growsLeft ? (startScrollX + (currentWidth - startWidth)) : startScrollX
        return min(max(raw, 0), maxScrollOffset)
    }

    /// Computes the clamped width fraction (relative to strip usable width)
    /// when dragging a column gutter horizontally by `translationX`.
    /// When `growsLeft` is `true` (last column resized from its leading edge),
    /// dragging left (`translationX < 0`) widens the column.
    static func resizedColumnFraction(
        startWidth: CGFloat,
        translationX: CGFloat,
        growsLeft: Bool = false,
        in canvasSize: CGSize,
        trailingInset: CGFloat = 0,
        padding: CGFloat = IPadPaneTile.outerPadding,
        gap: CGFloat = IPadPaneTile.gutter
    ) -> CGFloat {
        let usableW = max(1, canvasSize.width - trailingInset - 2 * padding - 2 * edgePeek)
        let defaultW = max(1, (usableW - gap) / CGFloat(visibleColumnCount))
        let minW = min(defaultW, max(minColumnPixelWidth, usableW * minColumnWidthFraction))
        let maxW = max(defaultW, usableW * maxColumnWidthFraction)
        let delta = growsLeft ? -translationX : translationX
        let nextW = min(max(startWidth + delta, minW), maxW)
        return nextW / usableW
    }

    /// Interactive horizontal scroll offset using variable-width `metrics`.
    static func interactiveOffset(
        leadingIndex: Int,
        dragTranslationX: CGFloat,
        metrics: StripMetrics,
        in canvasSize: CGSize,
        trailingInset: CGFloat = 0,
        padding: CGFloat = IPadPaneTile.outerPadding,
        gap: CGFloat = IPadPaneTile.gutter
    ) -> CGFloat {
        let clamped = min(max(leadingIndex, 0), metrics.maxSnapIndex)
        let base = metrics.snapOffsets.isEmpty ? 0 : metrics.snapOffsets[clamped]
        let raw = base - dragTranslationX
        let limit = max(1, columnWidth(in: canvasSize, trailingInset: trailingInset, padding: padding, gap: gap) * rubberBandFactor)
        if raw < 0 {
            let over = -raw
            return -(over * limit / (over + limit))
        }
        if raw > metrics.maxScrollOffset {
            let over = raw - metrics.maxScrollOffset
            return metrics.maxScrollOffset + (over * limit / (over + limit))
        }
        return raw
    }

    /// Snapped index into `metrics.snapOffsets` when a two-finger drag ends.
    static func snappedLeading(
        currentOffset: CGFloat,
        velocityX: CGFloat,
        startLeading: Int,
        metrics: StripMetrics
    ) -> Int {
        let maxIdx = metrics.maxSnapIndex
        guard maxIdx > 0 else { return 0 }
        let projected = currentOffset - velocityX * projectionSeconds
        var target = 0
        var bestDist = CGFloat.greatestFiniteMagnitude
        for idx in 0...maxIdx {
            let dist = abs(metrics.snapOffsets[idx] - projected)
            if dist < bestDist {
                bestDist = dist
                target = idx
            }
        }
        if velocityX < -flickVelocityThreshold {
            target = max(target, startLeading + 1)
        } else if velocityX > flickVelocityThreshold {
            target = min(target, startLeading - 1)
        }
        return min(max(target, 0), maxIdx)
    }

    /// Minimal snap index adjustment to ensure `block`'s column is visible
    /// inside `canvasSize` under variable-width `metrics`.
    static func revealedLeading(
        for block: String,
        in columns: [Column],
        metrics: StripMetrics,
        currentLeading: Int,
        in canvasSize: CGSize,
        trailingInset: CGFloat = 0,
        padding: CGFloat = IPadPaneTile.outerPadding
    ) -> Int {
        let maxIdx = metrics.maxSnapIndex
        let clamped = min(max(currentLeading, 0), maxIdx)
        guard let colIndex = columns.firstIndex(where: { $0.blocks.contains(block) }),
              colIndex < metrics.origins.count, colIndex < metrics.widths.count else {
            return clamped
        }
        let colStart = metrics.origins[colIndex]
        let colEnd = colStart + metrics.widths[colIndex]
        let currentOff = metrics.snapOffsets[clamped]
        let viewLeft = currentOff + padding - 1
        let viewRight = currentOff + canvasSize.width - trailingInset - padding + 1
        if colStart >= viewLeft && colEnd <= viewRight {
            return clamped
        }
        if colStart < viewLeft {
            return min(colIndex, maxIdx)
        }
        // Column extends past the right edge: choose the earliest snap index
        // that brings its trailing edge into view (or aligns its leading edge).
        for idx in 0...maxIdx {
            let off = metrics.snapOffsets[idx]
            let right = off + canvasSize.width - trailingInset - padding + 1
            if colEnd <= right {
                return idx
            }
        }
        return min(colIndex, maxIdx)
    }

    /// Maps a pane's local `[0, 1] x [0, 1]` rect inside `columnIndex` to
    /// pixel coordinates using variable-width `metrics`.
    static func paneFrame(
        localRect: CGRect,
        columnIndex: Int,
        metrics: StripMetrics,
        scrollOffsetX: CGFloat,
        in canvasSize: CGSize,
        topInset: CGFloat,
        padding: CGFloat = IPadPaneTile.outerPadding,
        bottomPadding: CGFloat? = nil,
        gap: CGFloat = IPadPaneTile.gutter
    ) -> CGRect {
        guard columnIndex >= 0, columnIndex < metrics.origins.count, columnIndex < metrics.widths.count else {
            return .zero
        }
        let bottomPad = bottomPadding ?? padding
        let usableH = max(0, canvasSize.height - topInset - padding - bottomPad)
        let colW = metrics.widths[columnIndex]
        guard colW > 0, usableH > 0 else { return .zero }

        let halfGap = gap / 2
        let leftGap: CGFloat = localRect.minX > 0.001 ? halfGap : 0
        let rightGap: CGFloat = localRect.maxX < 0.999 ? halfGap : 0
        let topGap: CGFloat = localRect.minY > 0.001 ? halfGap : 0
        let bottomGap: CGFloat = localRect.maxY < 0.999 ? halfGap : 0

        let colOriginX = metrics.origins[columnIndex] - scrollOffsetX
        let x = colOriginX + localRect.minX * colW + leftGap
        let y = topInset + padding + localRect.minY * usableH + topGap
        let w = max(1, localRect.width * colW - leftGap - rightGap)
        let h = max(1, localRect.height * usableH - topGap - bottomGap)
        return CGRect(x: x, y: y, width: w, height: h)
    }

    /// Interactive hit strip frame for the horizontal drag-resize gutter right
    /// after `columnIndex` (`0 ..< columns.count - 1`).
    static func columnGutterFrame(
        after columnIndex: Int,
        metrics: StripMetrics,
        scrollOffsetX: CGFloat,
        in canvasSize: CGSize,
        topInset: CGFloat,
        padding: CGFloat = IPadPaneTile.outerPadding,
        bottomPadding: CGFloat? = nil,
        gap: CGFloat = IPadPaneTile.gutter,
        hitBreadth: CGFloat = IPadPaneTile.gutterHitBreadth
    ) -> CGRect {
        guard columnIndex >= 0, columnIndex < metrics.origins.count - 1 else { return .zero }
        let bottomPad = bottomPadding ?? padding
        let usableH = max(0, canvasSize.height - topInset - padding - bottomPad)
        guard usableH > 0 else { return .zero }
        let centerX = metrics.origins[columnIndex] + metrics.widths[columnIndex] + gap / 2 - scrollOffsetX
        let y = topInset + padding
        return CGRect(x: centerX - hitBreadth / 2, y: y, width: hitBreadth, height: usableH)
    }

    /// Maps an internal split gutter inside `columnIndex` to canvas coordinates
    /// using variable-width `metrics`.
    static func gutterFrame(
        localGutter: PaneSplitGutter,
        columnIndex: Int,
        metrics: StripMetrics,
        scrollOffsetX: CGFloat,
        in canvasSize: CGSize,
        topInset: CGFloat,
        padding: CGFloat = IPadPaneTile.outerPadding,
        bottomPadding: CGFloat? = nil,
        hitBreadth: CGFloat = IPadPaneTile.gutterHitBreadth
    ) -> CGRect {
        guard columnIndex >= 0, columnIndex < metrics.origins.count, columnIndex < metrics.widths.count else {
            return .zero
        }
        let bottomPad = bottomPadding ?? padding
        let usableH = max(0, canvasSize.height - topInset - padding - bottomPad)
        let colW = metrics.widths[columnIndex]
        guard colW > 0, usableH > 0 else { return .zero }

        let colOriginX = metrics.origins[columnIndex] - scrollOffsetX
        if localGutter.isVerticalSplit {
            let centerY = topInset + padding + localGutter.boundary * usableH
            let x = colOriginX + localGutter.spanStart * colW
            let w = max(1, (localGutter.spanEnd - localGutter.spanStart) * colW)
            return CGRect(x: x, y: centerY - hitBreadth / 2, width: w, height: hitBreadth)
        } else {
            let centerX = colOriginX + localGutter.boundary * colW
            let y = topInset + padding + localGutter.spanStart * usableH
            let h = max(1, (localGutter.spanEnd - localGutter.spanStart) * usableH)
            return CGRect(x: centerX - hitBreadth / 2, y: y, width: hitBreadth, height: h)
        }
    }

    /// Computes the clamped new ratio when dragging an internal gutter inside
    /// a column whose current width is `columnWidth`.
    static func resizedRatio(
        for localGutter: PaneSplitGutter,
        startRatio: CGFloat,
        translation: CGSize,
        columnWidth: CGFloat,
        in canvasSize: CGSize,
        topInset: CGFloat,
        padding: CGFloat = IPadPaneTile.outerPadding,
        bottomPadding: CGFloat? = nil
    ) -> CGFloat {
        let bottomPad = bottomPadding ?? padding
        let usableH = max(0, canvasSize.height - topInset - padding - bottomPad)
        let span = localGutter.isVerticalSplit
            ? localGutter.splitRect.height * usableH
            : localGutter.splitRect.width * columnWidth
        guard span > 1 else {
            return min(max(startRatio, IPadPaneTile.minSplitRatio), IPadPaneTile.maxSplitRatio)
        }
        let delta = (localGutter.isVerticalSplit ? translation.height : translation.width) / span
        return min(max(startRatio + delta, IPadPaneTile.minSplitRatio), IPadPaneTile.maxSplitRatio)
    }

    /// Snapped horizontal scroll offset for `leadingColumn` in `0 ... max(0, columnCount - 2)`:
    /// - `leading == 0`: left edge flush at `padding`, right off-screen column peeks `2 * edgePeek`.
    /// - middle (`0 < leading < maxIdx`): both off-screen neighbors peek `edgePeek` symmetrically.
    /// - `leading == maxIdx` (`maxIdx > 0`): right edge flush at `padding`, left off-screen column peeks `2 * edgePeek`.
    static func snappedOffset(
        for leadingColumn: Int,
        columnCount: Int,
        in canvasSize: CGSize,
        trailingInset: CGFloat = 0,
        padding: CGFloat = IPadPaneTile.outerPadding,
        gap: CGFloat = IPadPaneTile.gutter
    ) -> CGFloat {
        let maxIdx = max(0, columnCount - visibleColumnCount)
        guard maxIdx > 0 else { return 0 }
        let clamped = min(max(leadingColumn, 0), maxIdx)
        let stride = columnStride(in: canvasSize, trailingInset: trailingInset, padding: padding, gap: gap)
        if clamped == 0 {
            return 0
        }
        if clamped == maxIdx {
            return max(0, CGFloat(maxIdx) * stride - 2 * edgePeek)
        }
        return max(0, CGFloat(clamped) * stride - edgePeek)
    }

    /// Maximum horizontal scroll offset so the last two columns sit flush at the trailing edge
    /// while the preceding column peeks `2 * edgePeek` on the left.
    static func maxScrollOffset(
        columnCount: Int,
        in canvasSize: CGSize,
        trailingInset: CGFloat = 0,
        padding: CGFloat = IPadPaneTile.outerPadding,
        gap: CGFloat = IPadPaneTile.gutter
    ) -> CGFloat {
        snappedOffset(
            for: max(0, columnCount - visibleColumnCount),
            columnCount: columnCount,
            in: canvasSize,
            trailingInset: trailingInset,
            padding: padding,
            gap: gap
        )
    }

    /// Clamps a leading column index to `0 ... max(0, columnCount - 2)`.
    static func clampedLeading(_ index: Int, columnCount: Int) -> Int {
        min(max(index, 0), max(0, columnCount - visibleColumnCount))
    }

    /// Returns the minimal leading column change needed to bring `block`'s
    /// column into the 2-column viewport without moving if already visible.
    static func revealedLeading(
        for block: String,
        in columns: [Column],
        currentLeading: Int
    ) -> Int {
        let clamped = clampedLeading(currentLeading, columnCount: columns.count)
        guard let colIndex = columns.firstIndex(where: { $0.blocks.contains(block) }) else {
            return clamped
        }
        if colIndex < clamped {
            return colIndex
        }
        if colIndex >= clamped + visibleColumnCount {
            return clampedLeading(colIndex - (visibleColumnCount - 1), columnCount: columns.count)
        }
        return clamped
    }

    /// Live horizontal scroll offset during a two-finger drag, with smooth
    /// rubber-band resistance past `[0, maxScrollOffset]`.
    static func interactiveOffset(
        leadingColumn: Int,
        dragTranslationX: CGFloat,
        columnCount: Int,
        in canvasSize: CGSize,
        trailingInset: CGFloat = 0,
        padding: CGFloat = IPadPaneTile.outerPadding,
        gap: CGFloat = IPadPaneTile.gutter
    ) -> CGFloat {
        let maxX = maxScrollOffset(columnCount: columnCount, in: canvasSize, trailingInset: trailingInset, padding: padding, gap: gap)
        let base = snappedOffset(
            for: leadingColumn,
            columnCount: columnCount,
            in: canvasSize,
            trailingInset: trailingInset,
            padding: padding,
            gap: gap
        )
        let raw = base - dragTranslationX
        let limit = max(1, columnWidth(in: canvasSize, trailingInset: trailingInset, padding: padding, gap: gap) * rubberBandFactor)
        if raw < 0 {
            let over = -raw
            return -(over * limit / (over + limit))
        }
        if raw > maxX {
            let over = raw - maxX
            return maxX + (over * limit / (over + limit))
        }
        return raw
    }

    /// Snapped leading column index when a two-finger drag ends.
    static func snappedLeading(
        currentOffset: CGFloat,
        velocityX: CGFloat,
        startLeading: Int,
        columnCount: Int,
        in canvasSize: CGSize,
        trailingInset: CGFloat = 0,
        padding: CGFloat = IPadPaneTile.outerPadding,
        gap: CGFloat = IPadPaneTile.gutter
    ) -> Int {
        let maxIdx = max(0, columnCount - visibleColumnCount)
        guard maxIdx > 0 else { return 0 }
        let projected = currentOffset - velocityX * projectionSeconds
        var target = 0
        var bestDist = CGFloat.greatestFiniteMagnitude
        for idx in 0...maxIdx {
            let snapX = snappedOffset(
                for: idx,
                columnCount: columnCount,
                in: canvasSize,
                trailingInset: trailingInset,
                padding: padding,
                gap: gap
            )
            let dist = abs(snapX - projected)
            if dist < bestDist {
                bestDist = dist
                target = idx
            }
        }
        if velocityX < -flickVelocityThreshold {
            target = max(target, startLeading + 1)
        } else if velocityX > flickVelocityThreshold {
            target = min(target, startLeading - 1)
        }
        return min(max(target, 0), maxIdx)
    }

    /// Maps a pane's local `[0, 1] x [0, 1]` rect inside `columnIndex` to
    /// pixel coordinates on `canvasSize` at `scrollOffsetX`.
    static func paneFrame(
        localRect: CGRect,
        columnIndex: Int,
        scrollOffsetX: CGFloat,
        in canvasSize: CGSize,
        topInset: CGFloat,
        trailingInset: CGFloat = 0,
        padding: CGFloat = IPadPaneTile.outerPadding,
        bottomPadding: CGFloat? = nil,
        gap: CGFloat = IPadPaneTile.gutter
    ) -> CGRect {
        let bottomPad = bottomPadding ?? padding
        let usableH = max(0, canvasSize.height - topInset - padding - bottomPad)
        let colW = columnWidth(in: canvasSize, trailingInset: trailingInset, padding: padding, gap: gap)
        let stride = colW + gap
        guard colW > 0, usableH > 0 else { return .zero }

        let halfGap = gap / 2
        let leftGap: CGFloat = localRect.minX > 0.001 ? halfGap : 0
        let rightGap: CGFloat = localRect.maxX < 0.999 ? halfGap : 0
        let topGap: CGFloat = localRect.minY > 0.001 ? halfGap : 0
        let bottomGap: CGFloat = localRect.maxY < 0.999 ? halfGap : 0

        let colOriginX = padding + CGFloat(columnIndex) * stride - scrollOffsetX
        let x = colOriginX + localRect.minX * colW + leftGap
        let y = topInset + padding + localRect.minY * usableH + topGap
        let w = max(1, localRect.width * colW - leftGap - rightGap)
        let h = max(1, localRect.height * usableH - topGap - bottomGap)
        return CGRect(x: x, y: y, width: w, height: h)
    }

    /// Maps an internal split gutter inside `columnIndex` to canvas coordinates.
    static func gutterFrame(
        localGutter: PaneSplitGutter,
        columnIndex: Int,
        scrollOffsetX: CGFloat,
        in canvasSize: CGSize,
        topInset: CGFloat,
        trailingInset: CGFloat = 0,
        padding: CGFloat = IPadPaneTile.outerPadding,
        bottomPadding: CGFloat? = nil,
        gap: CGFloat = IPadPaneTile.gutter,
        hitBreadth: CGFloat = IPadPaneTile.gutterHitBreadth
    ) -> CGRect {
        let bottomPad = bottomPadding ?? padding
        let usableH = max(0, canvasSize.height - topInset - padding - bottomPad)
        let colW = columnWidth(in: canvasSize, trailingInset: trailingInset, padding: padding, gap: gap)
        let stride = colW + gap
        guard colW > 0, usableH > 0 else { return .zero }

        let colOriginX = padding + CGFloat(columnIndex) * stride - scrollOffsetX
        if localGutter.isVerticalSplit {
            let centerY = topInset + padding + localGutter.boundary * usableH
            let x = colOriginX + localGutter.spanStart * colW
            let w = max(1, (localGutter.spanEnd - localGutter.spanStart) * colW)
            return CGRect(x: x, y: centerY - hitBreadth / 2, width: w, height: hitBreadth)
        } else {
            let centerX = colOriginX + localGutter.boundary * colW
            let y = topInset + padding + localGutter.spanStart * usableH
            let h = max(1, (localGutter.spanEnd - localGutter.spanStart) * usableH)
            return CGRect(x: centerX - hitBreadth / 2, y: y, width: hitBreadth, height: h)
        }
    }

    /// Computes the clamped new ratio when dragging an internal gutter inside a column.
    static func resizedRatio(
        for localGutter: PaneSplitGutter,
        startRatio: CGFloat,
        translation: CGSize,
        in canvasSize: CGSize,
        topInset: CGFloat,
        trailingInset: CGFloat = 0,
        padding: CGFloat = IPadPaneTile.outerPadding,
        bottomPadding: CGFloat? = nil,
        gap: CGFloat = IPadPaneTile.gutter
    ) -> CGFloat {
        let bottomPad = bottomPadding ?? padding
        let usableH = max(0, canvasSize.height - topInset - padding - bottomPad)
        let colW = columnWidth(in: canvasSize, trailingInset: trailingInset, padding: padding, gap: gap)
        let span = localGutter.isVerticalSplit
            ? localGutter.splitRect.height * usableH
            : localGutter.splitRect.width * colW
        guard span > 1 else {
            return min(max(startRatio, IPadPaneTile.minSplitRatio), IPadPaneTile.maxSplitRatio)
        }
        let delta = (localGutter.isVerticalSplit ? translation.height : translation.width) / span
        return min(max(startRatio + delta, IPadPaneTile.minSplitRatio), IPadPaneTile.maxSplitRatio)
    }

    /// Checks whether every pane in `columns` meets readable minimum tile
    /// dimensions when rendered in the two-up scrollable strip on compact-height
    /// regular-width screens (large iPhone landscape).
    static func canTileSimultaneously(
        columns: [Column],
        in canvasSize: CGSize,
        topInset: CGFloat,
        trailingInset: CGFloat = 0,
        padding: CGFloat = IPadPaneTile.outerPadding,
        bottomPadding: CGFloat? = nil,
        gap: CGFloat = IPadPaneTile.gutter,
        compactHeight: Bool
    ) -> Bool {
        guard compactHeight else { return true }
        guard canvasSize.width > 0, canvasSize.height > 0 else {
            return columns.allSatisfy { col in
                col.cells.allSatisfy { $0.rect.height >= 0.99 && $0.rect.width >= 0.60 }
            }
        }
        return columns.allSatisfy { col in
            col.cells.allSatisfy { cell in
                let pixel = paneFrame(
                    localRect: cell.rect,
                    columnIndex: col.index,
                    scrollOffsetX: 0,
                    in: canvasSize,
                    topInset: topInset,
                    trailingInset: trailingInset,
                    padding: padding,
                    bottomPadding: bottomPadding,
                    gap: gap
                )
                return pixel.height >= IPadPaneTile.minCompactTileHeight
                    && pixel.width >= IPadPaneTile.minCompactTileWidth
            }
        }
    }
}

/// Attaches a non-cancelling two-finger pan recognizer and a trackpad
/// continuous-scroll recognizer to the hosting `UIWindow`, hit-testing against
/// the tiled canvas's anchor bounds so horizontal strip scrolling works over
/// focused panes, unfocused panes, and gutters (even when hosted in a SwiftUI
/// `.background` sibling behind foreground `TerminalView`s) without interfering
/// with the sidebar, top bar, external composer, or single-finger gestures.
struct IPadColumnStripGestureHost: UIViewRepresentable {
    let enabled: Bool
    let topInset: CGFloat
    let bottomInset: CGFloat
    let canBegin: () -> Bool
    let onDrag: (UIGestureRecognizer.State, CGPoint, CGPoint) -> Void

    func makeCoordinator() -> Coordinator {
        Coordinator(
            enabled: enabled,
            topInset: topInset,
            bottomInset: bottomInset,
            canBegin: canBegin,
            onDrag: onDrag
        )
    }

    func makeUIView(context: Context) -> AnchorView {
        let v = AnchorView()
        v.isUserInteractionEnabled = false
        v.backgroundColor = .clear
        v.onWindowChange = { [weak coordinator = context.coordinator, weak v] window in
            coordinator?.attach(to: window, anchor: v)
        }
        return v
    }

    func updateUIView(_ uiView: AnchorView, context: Context) {
        let c = context.coordinator
        c.enabled = enabled
        c.topInset = topInset
        c.bottomInset = bottomInset
        c.canBegin = canBegin
        c.onDrag = onDrag
        c.attach(to: uiView.window, anchor: uiView)
        c.syncEnabled()
    }

    static func dismantleUIView(_ uiView: AnchorView, coordinator: Coordinator) {
        uiView.onWindowChange = nil
        coordinator.detach()
    }

    final class AnchorView: UIView {
        var onWindowChange: ((UIWindow?) -> Void)?

        override func didMoveToWindow() {
            super.didMoveToWindow()
            onWindowChange?(window)
        }
    }

    final class Coordinator: NSObject, UIGestureRecognizerDelegate {
        var enabled: Bool
        var topInset: CGFloat
        var bottomInset: CGFloat
        var canBegin: () -> Bool
        var onDrag: (UIGestureRecognizer.State, CGPoint, CGPoint) -> Void

        private(set) weak var attachedWindow: UIWindow?
        private weak var anchorView: UIView?
        let touchPan = UIPanGestureRecognizer()
        let scrollPan = UIPanGestureRecognizer()

        init(
            enabled: Bool,
            topInset: CGFloat,
            bottomInset: CGFloat,
            canBegin: @escaping () -> Bool,
            onDrag: @escaping (UIGestureRecognizer.State, CGPoint, CGPoint) -> Void
        ) {
            self.enabled = enabled
            self.topInset = topInset
            self.bottomInset = bottomInset
            self.canBegin = canBegin
            self.onDrag = onDrag
            super.init()

            touchPan.addTarget(self, action: #selector(handlePan(_:)))
            touchPan.minimumNumberOfTouches = 2
            touchPan.maximumNumberOfTouches = 2
            touchPan.cancelsTouchesInView = false
            touchPan.delaysTouchesBegan = false
            touchPan.delegate = self

            scrollPan.addTarget(self, action: #selector(handlePan(_:)))
            scrollPan.allowedTouchTypes = []
            scrollPan.allowedScrollTypesMask = .continuous
            scrollPan.cancelsTouchesInView = false
            scrollPan.delaysTouchesBegan = false
            scrollPan.delegate = self

            syncEnabled()
        }

        func attach(to window: UIWindow?, anchor: UIView?) {
            anchorView = anchor
            guard attachedWindow !== window else { return }
            detach()
            anchorView = anchor
            guard let window else { return }
            window.addGestureRecognizer(touchPan)
            window.addGestureRecognizer(scrollPan)
            attachedWindow = window
            syncEnabled()
        }

        func detach() {
            if let w = attachedWindow {
                w.removeGestureRecognizer(touchPan)
                w.removeGestureRecognizer(scrollPan)
            }
            attachedWindow = nil
            anchorView = nil
        }

        func syncEnabled() {
            touchPan.isEnabled = enabled
            scrollPan.isEnabled = enabled
        }

        func containsTouch(at pointInAnchor: CGPoint) -> Bool {
            guard let anchor = anchorView, !anchor.isHidden, anchor.window != nil else { return false }
            let activeRect = CGRect(
                x: 0,
                y: topInset,
                width: anchor.bounds.width,
                height: max(0, anchor.bounds.height - topInset - bottomInset)
            )
            return activeRect.contains(pointInAnchor)
        }

        @objc private func handlePan(_ g: UIPanGestureRecognizer) {
            guard let host = anchorView ?? g.view else { return }
            if g.state == .changed, !enabled || !canBegin() {
                onDrag(.cancelled, g.translation(in: host), .zero)
                g.isEnabled = false
                g.isEnabled = enabled
                return
            }
            onDrag(g.state, g.translation(in: host), g.velocity(in: host))
        }

        func gestureRecognizerShouldBegin(_ g: UIGestureRecognizer) -> Bool {
            guard g === touchPan || g === scrollPan else { return true }
            guard enabled, canBegin(), let anchor = anchorView else { return false }
            return containsTouch(at: g.location(in: anchor))
        }

        func gestureRecognizer(_ g: UIGestureRecognizer, shouldRecognizeSimultaneouslyWith other: UIGestureRecognizer) -> Bool {
            true
        }
    }
}

/// Trailing fade-out geometry and quadratic opacity curve for overflowing iPad sidebar tab titles,
/// matching desktop `fadeText` (`tabs.go`, 30 pt fade width, `(1 - t)^2` falloff).
enum IPadTabFade {
    struct StopSpec: Equatable, Sendable {
        let location: CGFloat
        let opacity: Double
    }

    static let width: CGFloat = 30

    static func effectiveWidth(for containerWidth: CGFloat) -> CGFloat {
        max(0, min(width, containerWidth))
    }

    static func alpha(at progress: Double) -> Double {
        let clamped = min(max(progress, 0), 1)
        let remaining = 1 - clamped
        return remaining * remaining
    }

    static let stopSpecs: [StopSpec] = [0.0, 0.25, 0.5, 0.75, 1.0].map { t in
        StopSpec(location: CGFloat(t), opacity: alpha(at: t))
    }
}

/// Mutable action sink for `IPadSidebarCommands` so `FocusedSceneValue` stays equal
/// across `HostListView` body re-evaluations and does not rebuild the iPadOS menu bar.
final class IPadSidebarActions {
    var toggleSidebar: () -> Void = {}
    var toggleCompact: () -> Void = {}
    var toggleInbox: () -> Void = {}
    var focusSearch: () -> Void = {}
    var undoClose: () -> Void = {}
}

/// Sidebar-level actions exposed to the iPadOS 26 system menu bar (`View` menu).
struct IPadSidebarCommands: Equatable {
    let id: ObjectIdentifier
    let actions: IPadSidebarActions

    init(actions: IPadSidebarActions) {
        self.id = ObjectIdentifier(actions)
        self.actions = actions
    }

    static func == (lhs: Self, rhs: Self) -> Bool {
        lhs.id == rhs.id
    }
}

/// Mutable action sink for `IPadTerminalCommands` so `FocusedSceneValue` only changes
/// when `hasMultiplePanes` changes, avoiding menu bar redraws on terminal output ticks.
final class IPadTerminalActions {
    var newTab: () -> Void = {}
    var splitPane: () -> Void = {}
    var closePane: () -> Void = {}
    var focusNextPane: () -> Void = {}
    var focusPrevPane: () -> Void = {}
}

/// Terminal-level actions exposed to the iPadOS 26 system menu bar (`Tab` and `Pane` menus).
struct IPadTerminalCommands: Equatable {
    let id: ObjectIdentifier
    let hasMultiplePanes: Bool
    let actions: IPadTerminalActions

    init(actions: IPadTerminalActions, hasMultiplePanes: Bool) {
        self.id = ObjectIdentifier(actions)
        self.hasMultiplePanes = hasMultiplePanes
        self.actions = actions
    }

    static func == (lhs: Self, rhs: Self) -> Bool {
        lhs.id == rhs.id && lhs.hasMultiplePanes == rhs.hasMultiplePanes
    }
}

/// Structural snapshot for the iPad header `⋯` menu. Comparing only this value prevents
/// frequent terminal output, OSC title, and activity updates from rebuilding or dismissing
/// the open `Menu`.
struct IPadWindowMenuModel: Equatable {
    struct MoveTarget: Equatable, Identifiable {
        let id: String
        let label: String
    }

    let hasWindow: Bool
    let currentSessionID: String
    let inProject: Bool
    let moveTargets: [MoveTarget]
    let hasSettings: Bool
    let hasSessionActions: Bool
    let galleryCount: Int?
    let galleryUnseen: Bool
}

/// Result of closing a tab or session relative to the currently displayed detail target.
enum ClosedTabOutcome: Equatable {
    /// The closed tab or session was not active; keep the detail selection unchanged.
    case unchanged
    /// The closed tab was active and an adjacent tab in the same session can take its place.
    case switchTo(TerminalTarget)
    /// The closed tab or session was active and no replacement tab remains; clear the detail view.
    case clear
}

/// Pure selection transitions when a tab or session is closed from the sidebar.
enum IPadTabClose {
    /// Computes how the active detail target should update when closing `window` in `session`
    /// on `host`. Prefers the next tab in the same session, then the previous tab, else clears
    /// to empty so the detail canvas never stays mounted on a closed tab.
    static func outcome(
        closingWindow window: SessionView.Window,
        in session: Host.Session,
        on host: Host,
        current: TerminalTarget?
    ) -> ClosedTabOutcome {
        guard let current,
              current.host == host.id,
              current.session == session.id,
              window.holds(current.block)
        else { return .unchanged }

        let windows = session.view?.windows ?? []
        guard let idx = windows.firstIndex(where: { $0.window_id == window.window_id }) else {
            return .clear
        }

        let candidates = Array(windows[(idx + 1)...]) + Array(windows[..<idx].reversed())
        if let replacement = candidates.first(where: { $0.block != nil }),
           let block = replacement.block {
            return .switchTo(TerminalTarget(
                host: host.id,
                session: session.id,
                block: block,
                title: host.title(replacement)
            ))
        }
        return .clear
    }

    /// Computes how the active detail target should update when closing an entire `session`
    /// on `hostID`.
    static func outcome(
        closingSession sessionID: String,
        on hostID: UUID,
        current: TerminalTarget?
    ) -> ClosedTabOutcome {
        guard let current, current.host == hostID, current.session == sessionID else {
            return .unchanged
        }
        return .clear
    }
}

/// Pure visibility rules for the iPad vertical sidebar's quick-launcher `New Tab` row
/// (docs/MOD-010-agent-launchers.md). Mirrors desktop (`projects_sidebar.go`): only the
/// active project (or `No Project`) group shows the quick-launcher row.
enum IPadSidebarLaunchers {
    /// Whether `groupKey` is the active sidebar group: follows `focusedGroupKey` when the user
    /// tapped a project/`No Project` header, otherwise follows the group holding `current`.
    static func isGroupActive(groupKey: String, holdsCurrent: Bool, focusedGroupKey: String?) -> Bool {
        if let focusedGroupKey {
            return groupKey == focusedGroupKey
        }
        return holdsCurrent
    }

    /// Whether an open project or `No Project` group renders the quick-launcher row:
    /// only when it is the active group on an online host with at least one detected agent CLI
    /// and no active search filter.
    static func showsRow(active: Bool, hostOnline: Bool, agents: [Host.Agent], query: String) -> Bool {
        active && hostOnline && !agents.isEmpty && query.isEmpty
    }

    /// Whether a project or `No Project` group has expandable children (tabs or a quick-launcher row),
    /// matching desktop's `hasChildren := n > 0 || len(agents) > 0` for the active workspace.
    static func hasChildren(windowCount: Int, active: Bool, hostOnline: Bool, agents: [Host.Agent], query: String) -> Bool {
        windowCount > 0 || showsRow(active: active, hostOnline: hostOnline, agents: agents, query: query)
    }

    /// Whether the quick-launcher row's trailing `▾` menu button should be shown:
    /// always for configurable projects (`Configure Pinned…`), and for `No Project`
    /// only when more agents are installed than fit in the pinned glyph cluster.
    static func showsMenu(menuAgents: [Host.Agent], configurable: Bool) -> Bool {
        configurable || !menuAgents.isEmpty
    }
}
