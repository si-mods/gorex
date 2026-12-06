import AVFAudio
import GameController
import SwiftUI
import UIKit

/// A window's terminal, full screen, under a clear navigation bar.
struct TerminalScreen: View {
    let target: TerminalTarget
    let host: Host
    /// Opens another terminal in place of this one, or goes back to the
    /// list, for ⌘T and ⌘W.
    let go: (TerminalTarget?) -> Void
    /// Toggles the iPad vertical sidebar from the detail header (when hidden, or in windowed rail mode).
    let showSidebar: (() -> Void)?
    let sidebarHidden: Bool
    let sidebarWidth: CGFloat
    /// Window-level safe area insets forwarded from `HostListView`'s `iPadShell` so the sidebar
    /// and terminal header share the exact same top/bottom safe-area baseline.
    let shellSafeArea: EdgeInsets?
    let shellTopCornerWidth: CGFloat
    /// Horizontal offset applied when the expanded sidebar pushes the detail canvas right,
    /// so Composer's Send button, centered KeyBar, and detail overlays stay inside the visible screen.
    let pushedTrailingOverflow: CGFloat
    /// Opens Settings from the iPad top-bar window menu (docs/IOS-041-ipad-multiplexer.md).
    let openSettings: (() -> Void)?
    /// Made once, as the screen appears: SwiftUI makes the screen again
    /// on each update of the list, and keeps the first State.
    @State private var session: TerminalSession?
    @Environment(\.scenePhase) private var phase
    /// Whether the stream was left in the background, for a resume.
    @State private var suspended = false
    /// This screen, as the Live Activity's owner (TerminalLive) and the
    /// window scheme's (ScreenStyle).
    @State private var liveOwner = UUID()
    /// The panes asked to close, until the server answers.
    @State private var closing: Set<String> = []
    /// Whether the session's sheet is open, as the title opens it.
    @State private var sheet = false
    /// The session's sheet grows out of the title's pill, and shrinks back.
    @Namespace private var zoom
    /// Whether the diagnostics of a failed terminal show.
    @State private var diagnostics = false
    /// The height of the status bar.
    @State private var statusBar: CGFloat = 0
    /// Whether the status bar is in a column at the side, as on a folded phone.
    /// The header buttons then sit in a row at the top, and the terminal
    /// reaches the edge of the window.
    @State private var sideBar = false
    /// Trailing safe-area width of the side status bar column, so the vertical
    /// `PaneBar` rail centers on the same axis as the clock and status ring.
    @State private var sideRightInset: CGFloat = 0
    /// Regular width has the split view's sidebar toggle in the bar, which
    /// side mode would hide.
    @Environment(\.horizontalSizeClass) private var width
    @Environment(\.verticalSizeClass) private var height
    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    /// What is said while the mic is on, and whether it is finishing.
    @State private var said: Dictation.Said?
    @State private var busy = false
    /// Whether the mic asks to download the speech model, or to stop it.
    @State private var asking = false
    @State private var cloudUnconfigured = false
    @State private var stopping = false
    /// Whether the terminal has the key bar, which holds the mic.
    @State private var hasBar = TerminalView.hasBar
    /// Live Settings > Terminal Composer Mode switch so already-open terminals
    /// show or hide the compose bar immediately when toggled.
    @AppStorage(ComposerBar.modeKey) private var composerMode = false
    /// Reserves trailing top-bar room on iPad when Developer Mode's pill sits there.
    @AppStorage("developerMode") private var developerMode = false
    /// Live height + gap of the compose bar when Composer Mode is on, so
    /// PaneBar and Reconnecting sit cleanly above it.
    @State private var composerInset: CGFloat = TerminalView.composerMode
        ? (TerminalView.hasBar ? ComposerBar.baseInset - KeyBar.height : ComposerBar.baseInset)
        : 0
    /// Live `TerminalView` of the focused pane, updated on first mount so the
    /// iPad external `ComposerBar` binds on frame 0 without waiting for another redraw.
    @State private var focusedTerminal: TerminalView?
    /// The ports the pane listens on, for the bar's button.
    @State private var ports: Ports?
    /// Whether the ports sheet shows.
    @State private var portsOpen = false
    @State private var currentTarget: TerminalTarget
    /// Share transfer ready to hand into the active TerminalHost / ComposerBar.
    @State private var readyShare: ShareIntake.Pending?
    @State private var pillDrag: CGFloat = 0
    /// The way the last switch went, 1 from the right, -1 from the left,
    /// for the title's push.
    @State private var slideDir: CGFloat = 1
    /// How many tab switches are sliding: while any is, the terminals'
    /// layout snaps, and the pages beside it stay until the last ends.
    @State private var switching = 0
    /// The terminals on the page: the current one, one that waits to slide
    /// in, those still sliding out, and the window's other panes, kept open
    /// off the page.
    @State private var pages: [Pane] = []
    /// The pane of a switch that waits for its terminal to draw before it
    /// slides in. A newer switch takes its place.
    @State private var incoming: UUID?
    /// The page's size, which a pane's place is a fraction of.
    @State private var pageSize: CGSize = .zero
    /// The two-finger drag between panes under way, if any.
    @State private var paneDrag: PaneDrag?
    /// Whether the terminal has been reconnecting, or holding what was
    /// typed, for a second: a short reconnect shows nothing.
    @State private var stalled = false
    /// Whether the floating pane map shows, briefly after a pane switch.
    @State private var paneMapShown = false
    /// The task that hides the floating map.
    @State private var paneMapTask: Task<Void, Never>?
    /// Whether the screen is gone: a slide finishing after it must not start
    /// the map again.
    @State private var gone = false
    /// The screen's toast host: the toast shows above the key bar, not
    /// over the header (docs/IOS-034-toasts.md).
    @State private var toastSlot = UUID()
    /// Block currently zoomed to fill the iPad tiled canvas, if any.
    @State private var zoomedPane: String?
    /// Alerts/confirmations for the iPad top-bar tab & session menu.
    @State private var renamingTab = false
    @State private var renamingSession = false
    @State private var closingSession = false
    @State private var renameText = ""
    /// Stable action sink for `IPadTerminalCommands` so `FocusedSceneValue` does not
    /// rebuild the iPadOS 26 top menu bar on every terminal update.
    @State private var terminalCommandActions = IPadTerminalActions()
    /// Live split-ratio overrides while dragging an iPad tiled split gutter,
    /// keyed by `PaneSplitGutter.id`, cleared once `session.resize_pane` settles.
    @State private var splitRatioOverrides: [String: CGFloat] = [:]
    @State private var activeGutterID: String?
    @State private var activeGutterStartRatio: CGFloat?
    @GestureState private var isDraggingSplitGutter = false
    /// Leading column index per window for the iPad 3+ column scrollable strip (docs/IOS-051).
    @State private var columnLeadingByWindow: [String: Int] = [:]
    /// Live horizontal drag translation during a two-finger or trackpad column-strip scroll.
    @State private var stripDragX: CGFloat = 0
    @State private var stripDragStartLeading: Int = 0
    @State private var stripDragAxis: PaneAxis?
    /// Per-column width fraction overrides in 3+ column strips, keyed by `IPadColumnStrip.Column.key`.
    @State private var columnWidthOverrides: [String: CGFloat] = [:]
    @State private var activeColumnResizeKey: String?
    @State private var activeColumnStartWidth: CGFloat?
    @State private var activeColumnStartScrollX: CGFloat?
    @State private var activeColumnGrowsLeft = false
    @GestureState private var isDraggingColumnGutter = false

    init(target: TerminalTarget, host: Host, go: @escaping (TerminalTarget?) -> Void, showSidebar: (() -> Void)? = nil, sidebarHidden: Bool = true, sidebarWidth: CGFloat = 0, shellSafeArea: EdgeInsets? = nil, shellTopCornerWidth: CGFloat = 0, pushedTrailingOverflow: CGFloat = 0, openSettings: (() -> Void)? = nil) {
        self.target = target
        self.host = host
        self.go = go
        self.showSidebar = showSidebar
        self.sidebarHidden = sidebarHidden
        self.sidebarWidth = sidebarWidth
        self.shellSafeArea = shellSafeArea
        self.shellTopCornerWidth = shellTopCornerWidth
        self.pushedTrailingOverflow = pushedTrailingOverflow
        self.openSettings = openSettings
        _currentTarget = State(initialValue: Self.remembered(target, host: host))
        // From the first frame, so the bar does not show and then go.
        _sideBar = State(initialValue: Self.sideStatusBar(Self.windowInsets))
    }

    var body: some View {
        // The terminal's background fills the page edge to edge, under the
        // bar and the key bar too; the bar and the text on it take its scheme.
        // Resolve the host/theme initial background before onAppear creates
        // `session` so switching sessions never flashes pure black on frame 0.
        let bg = session?.background ?? TerminalSession.initialBackground(for: host) ?? .black
        let scheme: ColorScheme = bg.light ? .light : .dark
        // The terminal goes up under the clear bar and the status bar: its
        // grid starts below them, and its scrollback fills the band.
        // Each pane sits at its place across the page: off it, to the
        // left or right, or on it. Only the current one takes touches.
        ZStack(alignment: .topLeading) {
            if pages.isEmpty { Color.clear }
            if isIPadTiled {
                let cellsByBlock = Dictionary(uniqueKeysWithValues: paneCellList.map { ($0.block, $0) })
                let topInset = iPadHeaderTop + 48
                let bottomPad = IPadPaneTile.canvasBottomPadding(
                    bottomSafeArea: resolvedSafeAreaBottom,
                    externalComposer: usesExternalComposer,
                    composerRestingHeight: ComposerBar.baseHeight
                )
                let tileAll = canTileSimultaneously
                let activeZoom = tileAll ? zoomedPane.flatMap { cellsByBlock[$0] != nil ? $0 : nil } : nil
                let cols = stripColumns
                let useStrip = tileAll && activeZoom == nil && IPadColumnStrip.isScrollable(columnCount: cols.count)
                let winKey = window?.window_id ?? ""
                let stripMetrics = useStrip
                    ? IPadColumnStrip.metrics(for: cols, widthFractions: columnWidthOverrides, in: pageSize)
                    : IPadColumnStrip.StripMetrics(widths: [], origins: [], snapOffsets: [0], maxScrollOffset: 0)
                let leadingCol = min(max(columnLeadingByWindow[winKey] ?? 0, 0), stripMetrics.maxSnapIndex)
                let scrollOffsetX: CGFloat = if !useStrip {
                    0
                } else if isDraggingColumnGutter,
                          let activeKey = activeColumnResizeKey,
                          let activeIdx = cols.firstIndex(where: { $0.key == activeKey }),
                          let startW = activeColumnStartWidth,
                          let startScroll = activeColumnStartScrollX {
                    IPadColumnStrip.resizeScrollOffset(
                        startScrollX: startScroll,
                        startWidth: startW,
                        currentWidth: stripMetrics.widths[activeIdx],
                        growsLeft: activeColumnGrowsLeft,
                        maxScrollOffset: stripMetrics.maxScrollOffset
                    )
                } else {
                    IPadColumnStrip.interactiveOffset(
                        leadingIndex: leadingCol,
                        dragTranslationX: stripDragX,
                        metrics: stripMetrics,
                        in: pageSize
                    )
                }
                let stripPlacement: [String: (col: Int, rect: CGRect)] = useStrip
                    ? Dictionary(
                        uniqueKeysWithValues: cols.flatMap { col in
                            col.cells.map { ($0.block, (col.index, $0.rect)) }
                        }
                    )
                    : [:]
                ZStack(alignment: .topLeading) {
                    ForEach(pages) { pane in
                        let current = pane.session === session
                        let cellRect = cellsByBlock[pane.block]?.rect ?? (current ? CGRect(x: 0, y: 0, width: 1, height: 1) : nil)
                        let visible = !pane.leaving && cellRect != nil && (tileAll ? (activeZoom == nil || activeZoom == pane.block) : current)
                        if visible, let rawRect = cellRect {
                            let rect: CGRect = if useStrip, let placed = stripPlacement[pane.block] {
                                IPadColumnStrip.paneFrame(
                                    localRect: placed.rect,
                                    columnIndex: placed.col,
                                    metrics: stripMetrics,
                                    scrollOffsetX: scrollOffsetX,
                                    in: pageSize,
                                    topInset: topInset,
                                    bottomPadding: bottomPad
                                )
                            } else {
                                IPadPaneTile.frame(
                                    for: (!tileAll || activeZoom == pane.block) ? CGRect(x: 0, y: 0, width: 1, height: 1) : rawRect,
                                    in: pageSize,
                                    topInset: topInset,
                                    bottomPadding: bottomPad
                                )
                            }
                            tiledPaneView(
                                pane: pane,
                                current: current,
                                zoomed: activeZoom == pane.block,
                                simultaneous: tileAll,
                                rect: rect,
                                background: Color(cgColor: bg.cgColor),
                                scheme: scheme
                            )
                        }
                    }
                    if tileAll && activeZoom == nil && paneCount > 1 {
                        if useStrip {
                            ForEach(cols, id: \.index) { col in
                                ForEach(col.gutters) { gutter in
                                    let gRect = IPadColumnStrip.gutterFrame(
                                        localGutter: gutter,
                                        columnIndex: col.index,
                                        metrics: stripMetrics,
                                        scrollOffsetX: scrollOffsetX,
                                        in: pageSize,
                                        topInset: topInset,
                                        bottomPadding: bottomPad
                                    )
                                    splitGutterHandle(
                                        gutter: gutter,
                                        rect: gRect,
                                        topInset: topInset,
                                        bottomPadding: bottomPad,
                                        columnWidth: stripMetrics.widths[col.index]
                                    )
                                }
                                if let target = IPadColumnStrip.resizeTarget(
                                    forGutterAfter: col.index,
                                    columns: cols,
                                    focusedBlock: currentTarget.block
                                ) {
                                    let cRect = IPadColumnStrip.columnGutterFrame(
                                        after: col.index,
                                        metrics: stripMetrics,
                                        scrollOffsetX: scrollOffsetX,
                                        in: pageSize,
                                        topInset: topInset,
                                        bottomPadding: bottomPad
                                    )
                                    stripColumnGutterHandle(
                                        column: target.column,
                                        growsLeft: target.growsLeft,
                                        currentWidth: stripMetrics.widths[target.column.index],
                                        currentScrollX: scrollOffsetX,
                                        cols: cols,
                                        leadingCol: leadingCol,
                                        windowKey: winKey,
                                        rect: cRect
                                    )
                                }
                            }
                        } else {
                            let gutters = paneSplitGutters(
                                layout: window?.layout,
                                panes: window?.panes ?? [],
                                ratioOverrides: splitRatioOverrides
                            )
                            ForEach(gutters) { gutter in
                                let gRect = IPadPaneTile.gutterFrame(
                                    for: gutter,
                                    in: pageSize,
                                    topInset: topInset,
                                    bottomPadding: bottomPad
                                )
                                splitGutterHandle(
                                    gutter: gutter,
                                    rect: gRect,
                                    topInset: topInset,
                                    bottomPadding: bottomPad,
                                    columnWidth: nil
                                )
                            }
                        }
                    }
                }
                .frame(maxWidth: .infinity, maxHeight: .infinity)
                .clipped()
                .background {
                    IPadColumnStripGestureHost(
                        enabled: useStrip,
                        topInset: topInset,
                        bottomInset: bottomPad,
                        canBegin: { !isDraggingSplitGutter && !isDraggingColumnGutter && (terminal?.columnStripScrollAllowed ?? true) },
                        onDrag: { state, translation, velocity in
                            dragColumnStrip(state, translation, velocity, metrics: stripMetrics, windowKey: winKey)
                        }
                    )
                }
                .onChange(of: isDraggingColumnGutter) { _, dragging in
                    if !dragging {
                        activeColumnResizeKey = nil
                        activeColumnStartWidth = nil
                        activeColumnStartScrollX = nil
                        activeColumnGrowsLeft = false
                    }
                }
                .onChange(of: isDraggingSplitGutter) { _, dragging in
                    if !dragging {
                        activeGutterID = nil
                        activeGutterStartRatio = nil
                    }
                }
            } else {
                ZStack {
                    ForEach(pages) { pane in
                        let current = pane.session === session
                        // Under the fingers too, layout snaps.
                        TerminalRepresentable(session: pane.session, newTab: newTab, closeTab: closeTab, newSplit: newSplit, mic: mic, voice: voiceCapsule, dictating: said != nil && current, composerMode: composerMode, snaps: switching > 0 || paneDrag != nil,
                                              paneInset: 0,
                                              keyBarShift: keyBarShift,
                                              composerTrailingReserve: composerTrailingReserve,
                                              paneRailVisible: paneRailVisible,
                                              onPage: !pane.kept, current: current,
                                              pendingShare: current ? readyShare : nil,
                                              onDeliverShare: { id in
                                                  if readyShare?.id == id { readyShare = nil }
                                                  ShareIntake.shared.finish(id: id)
                                              },
                                              onComposerHeight: { h in if current, composerInset != h { composerInset = h } },
                                              onHoldVoiceStart: { still in if current { startHoldDictation(stillHolding: still) } },
                                              onHoldVoiceFinish: { if current { finishDictation() } },
                                              onHoldVoiceCancel: { if current { terminal?.stopDictating() } },
                                              onPaneDrag: { dragPane($0, $1, $2) },
                                              canSwipe: { switching == 0 && incoming == paneDrag?.pane && (terminal?.paneSwipeAllowed ?? false) })
                            .offset(x: pane.x * pageSize.width, y: pane.y * pageSize.height)
                            // A pane kept off the page is hidden, and so is off the
                            // page before the page's size is known.
                            .opacity(pane.kept || (pageSize.width == 0 && (pane.x != 0 || pane.y != 0)) ? 0 : 1)
                            .allowsHitTesting(current)
                            .accessibilityHidden(!current)
                    }
                }
                .clipped()
            }
        }
            .coordinateSpace(name: "ipadTiledCanvas")
            .onGeometryChange(for: CGSize.self) { $0.size } action: { pageSize = $0 }
            .onAppear { Toasts.shared.mount(toastSlot) }
            .onDisappear { Toasts.shared.unmount(toastSlot) }
            .ignoresSafeArea(.container, edges: Self.edges(side: sideBar, row: sideMode, tiled: isIPadTiled, insets: Self.windowInsets))
            .ignoresSafeArea(.keyboard)
            .overlay(alignment: .top) {
                if let p = session?.progress {
                    ProgressLine(progress: p)
                        .padding(.top, statusBar)
                        .padding(.trailing, pushedTrailingOverflow)
                        .ignoresSafeArea(.container, edges: .top)
                }
            }
            .background {
                // The status bar is the window's inset, read as the page's changes.
                Group {
                    if isIPadTiled {
                        CanvasAmbienceBackground(base: Color(cgColor: bg.cgColor), isLight: bg.light)
                    } else {
                        Color(cgColor: bg.cgColor)
                            .ignoresSafeArea()
                    }
                }
                    .onGeometryChange(for: CGSize.self) { $0.size } action: { _ in
                        statusBar = Self.statusBar
                        let insets = Self.windowInsets
                        sideBar = Self.sideStatusBar(insets)
                        sideRightInset = insets.right
                    }
            }
            // What goes up under the status bar blurs and fades into the
            // background, for the clock over it (non-tiled phone layouts only).
            .overlay(alignment: .top) {
                if !isIPadTiled {
                    TopEdge(color: UIColor(cgColor: bg.cgColor))
                        .frame(height: statusBar + 10)
                        .ignoresSafeArea(.container, edges: .top)
                        .allowsHitTesting(false)
                }
            }
            .modifier(TerminalAgentAccessibility(host: host, target: currentTarget, session: session, paneBlocks: window?.panes ?? []))
            // On iPad or with a hardware keyboard (no KeyBar) when Composer Mode is off,
            // show the floating preview. In Composer Mode, ComposerBar hosts VoiceCapsule inline.
            .overlay(alignment: .bottom) {
                if showsFloatingVoicePreview(hasBar: hasBar, composerMode: composerMode), let said {
                    Heard(said: said) { terminal?.stopDictating() }
                        .frame(maxWidth: .infinity)
                        .padding(.trailing, pushedTrailingOverflow)
                }
            }
            .overlay {
                status
                    .frame(maxWidth: .infinity)
                    .padding(.trailing, pushedTrailingOverflow)
            }
            // The reconnect's note and toasts, above the key bar; they ride the keyboard too.
            .overlay(alignment: .bottom) {
                VStack(spacing: 10) {
                    ToastSlot(host: toastSlot, edge: .bottom)
                    if stalled, let session {
                        Reconnecting(waitingToSend: session.waitingToSend)
                            .transition(.move(edge: .bottom).combined(with: .opacity))
                    }
                }
                .frame(maxWidth: .infinity)
                .padding(.trailing, pushedTrailingOverflow)
                .padding(.bottom, max(0, (hasBar && !usesExternalComposer ? KeyBar.height : 0) + composerInset) + 10)
            }
            // On regular-width tiled screens (iPad, unfolded Duo, landscape iPhone),
            // ComposerBar lives outside and below all tiled pane cards instead of inside
            // the focused pane card.
            .overlay {
                if usesExternalComposer {
                    let showsFallbackPaneBar = paneCount > 1 && !canTileSimultaneously
                    let trailingReserve = pushedTrailingOverflow + (showsFallbackPaneBar ? composerTrailingReserve : 0)
                    let bottomOffset = IPadPaneTile.externalComposerBottomOffset(bottomSafeArea: resolvedSafeAreaBottom)
                    ExternalComposerRepresentable(
                        terminal: activeExternalTerminal,
                        placeholderKey: currentBlockPlaceholderKey,
                        mic: mic,
                        voice: voiceCapsule,
                        dictating: said != nil,
                        bottomOffset: bottomOffset,
                        trailingReserve: trailingReserve,
                        onClose: {
                            if let t = activeExternalTerminal {
                                t.setComposerEnabled(false)
                            } else {
                                UserDefaults.standard.set(false, forKey: ComposerBar.modeKey)
                            }
                        },
                        onComposerHeight: { h in
                            let reported = h + bottomOffset
                            if composerInset != reported { composerInset = reported }
                        },
                        onHoldVoiceStart: { still in startHoldDictation(stillHolding: still) },
                        onHoldVoiceFinish: { finishDictation() },
                        onHoldVoiceCancel: { terminal?.stopDictating() }
                    )
                    .ignoresSafeArea(.keyboard)
                }
            }
            // The window's panes: inline beside KeyBar/ComposerBar on wide screens,
            // or a vertical trailing rail on narrow screens, claiming zero extra height.
            // Ignore the horizontal side-status-bar safe area so the rail hugs the
            // physical right edge below the clock (matching KeyBar/ComposerBar).
            .overlay {
                if paneCount > 1 && (!isIPadTiled || !canTileSimultaneously) {
                    paneBarOverlay
                        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: paneOverlayAlignment)
                        .ignoresSafeArea(.container, edges: sideBar ? .horizontal : [])
                }
            }
            // The layout, floating under the toolbar's right side for a
            // moment after a switch, as Rex Go shows it.
            .overlay(alignment: .topTrailing) {
                if paneMapShown {
                    OwnBody { PaneMiniMap(cells: paneCellList, current: currentTarget.block, currentColor: paneAccent(currentTarget.block)) }
                        .frame(width: 84, height: 56)
                        .padding(.top, 8)
                        .padding(.trailing, 12 + pushedTrailingOverflow)
                        .transition(.opacity.combined(with: .scale(scale: 0.96, anchor: .topTrailing)))
                }
            }
            .animation(.spring(duration: 0.28, bounce: 0.16), value: paneMapShown)
            .task(id: troubled) {
                guard troubled else {
                    withAnimation(.easeOut(duration: 0.2)) { stalled = false }
                    return
                }
                try? await Task.sleep(for: .seconds(1))
                guard !Task.isCancelled else { return }
                withAnimation(.easeOut(duration: 0.2)) { stalled = true }
            }
            // On regular-width iPad, float the entire top-leading chrome cluster
            // (`[sidebar.left] [Title Pill] [⋯] [Ports]`) on one shared 44 pt baseline,
            // matching Rex iPad (IMG_0352) and eliminating duplicate `⋯` on the right.
            .overlay(alignment: .topLeading) {
                if isIPadRegular {
                    GlassEffectContainer(spacing: 10) {
                        HStack(spacing: 10) {
                            if let showSidebar {
                                Button(action: showSidebar) {
                                    Image(systemName: "sidebar.left")
                                        .font(.system(size: 16, weight: .medium))
                                        .foregroundStyle(.primary)
                                        .frame(width: 44, height: 44)
                                        .contentShape(.circle)
                                        .glassEffect(.regular.interactive(), in: .circle)
                                }
                                .buttonStyle(.plain)
                                .accessibilityLabel(sidebarHidden ? "Show Sidebar" : "Hide Sidebar")
                                .accessibilityIdentifier(sidebarHidden ? "ipad-sidebar-show" : "ipad-sidebar-hide")
                            }

                            OwnBody { principalTitlePill }
                                .matchedTransitionSource(id: "title", in: zoom)

                            OwnBody { iPadWindowMenuButton }

                            if let ports, !ports.ports.isEmpty {
                                Button { portsOpen = true } label: {
                                    Image(systemName: "network")
                                        .font(.system(size: 16, weight: .medium))
                                        .foregroundStyle(.primary)
                                        .frame(width: 44, height: 44)
                                        .contentShape(.circle)
                                        .glassEffect(.regular.interactive(), in: .circle)
                                }
                                .buttonStyle(.plain)
                                .accessibilityLabel(Text("Ports, \(ports.ports.count)"))
                            }
                        }
                    }
                    .padding(.leading, IPadSafeArea.detailHeaderLeadingInset(
                        showsSidebarToggle: showSidebar != nil,
                        topCornerWidth: shellTopCornerWidth,
                        sidebarWidth: sidebarWidth
                    ))
                    .padding(.top, iPadHeaderTop)
                    .ignoresSafeArea(.container, edges: .top)
                }
            }
            .alert("Rename Tab", isPresented: $renamingTab) {
                TextField(title, text: $renameText)
                Button("Cancel", role: .cancel) {}
                Button("Save") {
                    guard let w = window else { return }
                    let next = renameText
                    Task {
                        do { try await host.renameWindow(w.window_id, in: currentTarget.session, to: next) } catch {
                            Toasts.shared.fail("Can't Rename the Tab", error)
                        }
                    }
                }
            }
            .alert("Rename Session", isPresented: $renamingSession) {
                TextField(activeSession?.label ?? "", text: $renameText)
                Button("Cancel", role: .cancel) {}
                Button("Save") {
                    guard let s = activeSession else { return }
                    let next = renameText.trimmingCharacters(in: .whitespacesAndNewlines)
                    guard !next.isEmpty else { return }
                    Task {
                        do {
                            if s.project != nil {
                                try await host.updateProject(s.id, name: next)
                            } else {
                                try await host.renameSession(s.id, to: next)
                            }
                        } catch {
                            Toasts.shared.fail("Can't Rename the Session", error)
                        }
                    }
                }
            }
            .confirmationDialog("Close Session", isPresented: $closingSession) {
                Button("Close Session", role: .destructive) {
                    guard let s = activeSession else { return }
                    let label = s.label
                    let canUndo = host.canUndoClose
                    Task {
                        do {
                            try await host.closeSession(s.id, undoable: true)
                            go(nil)
                            if canUndo {
                                UndoCloseStore.shared.record(hostID: host.id, kind: .session, label: label)
                            }
                        } catch {
                            Toasts.shared.fail("Can't Close the Session", error)
                        }
                    }
                }
            } message: {
                Text(UndoCloseStore.closeSessionMessage(
                    name: activeSession?.label ?? "",
                    tabCount: activeSession?.view?.windows?.count ?? 0
                ))
            }
            // The title is read in a body of its own, as the pill's is: a
            // terminal's title that changes does not draw the screen again.
            .modifier(ScreenTitle(host: host, target: currentTarget))
            .navigationBarTitleDisplayMode(.inline)
            .toolbar(isIPadRegular ? .hidden : .automatic, for: .navigationBar)
            .toolbar {
                // On iPhone and compact windows, keep the stock navigation bar chrome.
                if !isIPadRegular {
                    ToolbarItem(placement: .principal) {
                        OwnBody { principalTitlePill }
                    }
                    .sharedBackgroundVisibility(.hidden)
                    .matchedTransitionSource(id: "title", in: zoom)
                    if #available(iOS 27.1, *) {
                        if sideMode {
                            ToolbarItem(placement: .topBarLeading) {
                                backButton
                            }
                            .axisBehavior(.horizontalOnly)
                        }
                        ToolbarItemGroup(placement: .topBarTrailing) {
                            barTrailing
                        }
                        .axisBehavior(.horizontalOnly)
                    } else {
                        ToolbarItemGroup(placement: .topBarTrailing) {
                            barTrailing
                        }
                    }
                }
            }
            .navigationBarBackButtonHidden(sideMode)
            // The sheet takes the terminal's scheme as the bar does; the
            // one below does not reach it under a dark system.
            .sheet(isPresented: $sheet) { SessionSheet(target: currentTarget, host: host, go: { next in
                if let next { switchTo(next) } else { go(nil) }
            }, newTab: newTab)
            .environment(\.colorScheme, scheme)
            .navigationTransition(.zoom(sourceID: "title", in: zoom)) }
            .sheet(isPresented: $portsOpen) {
                PortsView(host: host, target: currentTarget)
            }
            .task(id: currentTarget.block) { await watchPorts() }
            .sheet(isPresented: $diagnostics) {
                NavigationStack {
                    DiagnosticsView(address: host.config.url.host() ?? "", host: host.config, failure: session?.diagnosis)
                        .toolbar {
                            ToolbarItem(placement: .cancellationAction) {
                                Button("Close", systemImage: "xmark", role: .close) { diagnostics = false }
                            }
                        }
                }
                .environment(\.colorScheme, scheme)
            }
            .toolbarBackgroundVisibility(.hidden, for: .navigationBar)
            .toolbarColorScheme(scheme, for: .navigationBar)
            .environment(\.colorScheme, scheme)
            .background {
                if isIPadRegular {
                    Color.clear.modifier(TitledGalleryCover(session: session, host: host, target: currentTarget))
                }
            }
            .focusedSceneValue(\.ipadTerminalCommands, makeTerminalCommands())

            .onChange(of: bg, initial: true) { _, nextBg in
                let s: ColorScheme = nextBg.light ? .light : .dark
                ScreenStyle.shared.set(s, background: Color(cgColor: nextBg.cgColor), by: liveOwner)
            }
            .onAppear {
                gone = false
                let s = session ?? TerminalSession(host: host, session: currentTarget.session, block: currentTarget.block)
                session = s
                if pages.isEmpty { pages = [Pane(session: s, block: currentTarget.block, x: 0)] }
                if let key = viewedKey { ViewedBlockStore.shared.set(currentTarget.block, for: key) }
                s.start()
                if let keptPanes { keep(keptPanes) }
                Notifier.shared.onScreen = currentTarget
                ShareRecents.record(host: currentTarget.host, session: currentTarget.session, block: currentTarget.block)
                host.see(session: currentTarget.session, block: currentTarget.block)
                revealFocusedColumn(animated: false)
                showActivity()
            }
            .onChange(of: currentTarget) {
                ShareRecents.record(host: currentTarget.host, session: currentTarget.session, block: currentTarget.block)
                revealFocusedColumn()
                showActivity()
            }
            .onChange(of: window?.panes) {
                revealFocusedColumn()
            }
            .task(id: shareDeliveryKey) {
                await preparePendingShare()
            }
            .onDisappear {
                gone = true
                ScreenStyle.shared.clear(by: liveOwner)
                paneMapTask?.cancel()
                terminal?.stopDictating()
                dropIncoming()
                host.see(session: currentTarget.session, block: currentTarget.block)
                // Every stream closes; the panes kept off the page open
                // again with the screen.
                for p in pages {
                    p.session.close()
                }
                TerminalLive.shared.close(owner: liveOwner)
                // No terminal on screen: the host's pushes have no target.
                host.setPushTarget()
                pages.removeAll { $0.session !== session }
                if Notifier.shared.onScreen == currentTarget { Notifier.shared.onScreen = nil }
            }
            // The window's other panes open once the current one is live,
            // and follow its panes as they split and close.
            .onChange(of: keptPanes, initial: true) { _, panes in
                if let panes { keep(panes) }
            }
            .onChange(of: ownsAllTiledPanes, initial: true) { _, _ in
                syncPaneOwnership()
            }
            // The mic's, here, as the one in the key bar can't show them.
            .alert("Download the Speech Model?", isPresented: $asking) {
                Button("Download") { Dictation.shared.download(Dictation.shared.model) }
                Button("Cancel", role: .cancel) {}
            } message: {
                Text("Speech is recognised on this device, by \(Dictation.shared.model.name). Its model, \(Dictation.shared.model.size.formatted(.byteCount(style: .file))), downloads once from Hugging Face, or from hf-mirror.com, a mirror run by others, where Hugging Face can't be reached. Delete it in Settings › Terminal.")
            }
            .alert("Cloud ASR Not Configured", isPresented: $cloudUnconfigured) {
                Button("OK", role: .cancel) {}
            } message: {
                Text("Enter your API key for \(Dictation.shared.model.name) in Settings › Speech Recognition.")
            }
            .stopsDownload($stopping)
            .alert("Can't Download the Speech Model", isPresented: Binding { Dictation.shared.error != nil } set: { if !$0 { Dictation.shared.error = nil } }) {
            } message: {
                Text(Dictation.shared.error ?? "")
            }
            .onReceive(NotificationCenter.default.publisher(for: AVAudioSession.interruptionNotification)) { _ in terminal?.stopDictating() }
            .onReceive(NotificationCenter.default.publisher(for: .GCKeyboardDidConnect).merge(with: NotificationCenter.default.publisher(for: .GCKeyboardDidDisconnect))) { _ in hasBar = TerminalView.hasBar }
            .onChange(of: composerMode) { _, on in
                if !on, isIPadTiled {
                    if composerInset != 0 { composerInset = 0 }
                }
            }
            .onChange(of: phase) { _, p in
                // Inactive, as under Control Center or an alert, keeps it.
                if p == .background {
                    // A switch still waiting stops; the window's panes stay
                    // open for the app's grace, then suspend: TerminalLive
                    // registers it with the grace.
                    dropIncoming()
                    terminal?.stopDictating()
                    TerminalLive.shared.background {
                        for pane in pages where !pane.leaving { pane.session.suspend() }
                        suspended = true
                    }
                }
                // Back within the grace, nothing was suspended. What the
                // terminal's program reported meanwhile is seen now.
                if p == .active {
                    TerminalLive.shared.active()
                    host.see(session: currentTarget.session, block: currentTarget.block)
                }
                if p == .active, suspended {
                    for pane in pages where !pane.leaving { pane.session.resume() }
                    suspended = false
                    if let keptPanes { keep(keptPanes) }
                }
            }
            // A new network: the streams continue on it at once, not after
            // a drop is found. In the background, coming back resumes them.
            // Inactive (Control Center, a call) is not the background: the
            // network can change there.
            .onChange(of: NetworkPath.shared.changes) {
                guard phase != .background else { return }
                for pane in pages where !pane.leaving { pane.session.resume() }
            }
    }

    /// Whether this terminal is running in a regular-width window
    /// (iPad, unfolded iPhone Duo, or large iPhone in landscape).
    private var isIPadRegular: Bool {
        width == .regular
    }

    private var isCompactHeight: Bool {
        height == .compact
    }

    /// Rounded card canvas on regular-width windows (docs/IOS-041-ipad-multiplexer.md).
    /// Kept active across all regular widths so rotating or toggling the sidebar never tears
    /// down live `TerminalRepresentable` views.
    private var isIPadTiled: Bool {
        isIPadRegular
    }

    /// Whether ComposerBar lives outside and below all tiled pane cards on regular-width
    /// windows instead of inside the focused pane card.
    private var usesExternalComposer: Bool {
        isIPadTiled && composerMode
    }

    /// Live `TerminalView` for the currently focused pane.
    private var activeExternalTerminal: TerminalView? { terminal }

    /// Key combining the focused block id and its title/program so the external
    /// ComposerBar updates its placeholder whenever the focused pane or its program changes.
    private var currentBlockPlaceholderKey: String {
        let block = host.blocks[currentTarget.block]
        return "\(currentTarget.block)|\(block?.title ?? "")|\(block?.program ?? "")"
    }

    private var stripColumns: [IPadColumnStrip.Column] {
        IPadColumnStrip.columns(
            layout: window?.layout,
            panes: window?.panes ?? [],
            ratioOverrides: splitRatioOverrides
        )
    }

    /// Whether multi-pane layouts render all panes simultaneously on this canvas.
    /// Always `true` on `regular × regular` (iPad / unfolded Duo); on `regular × compact`
    /// (large iPhone landscape), requires every pane to meet minimum readable dimensions.
    private var canTileSimultaneously: Bool {
        let cols = stripColumns
        if IPadColumnStrip.isScrollable(columnCount: cols.count) {
            return IPadColumnStrip.canTileSimultaneously(
                columns: cols,
                in: pageSize,
                topInset: iPadHeaderTop + 48,
                bottomPadding: IPadSafeArea.extraBottomPadding(bottomSafeArea: resolvedSafeAreaBottom),
                compactHeight: isCompactHeight
            )
        }
        return IPadPaneTile.canTileSimultaneously(
            rects: paneCellList.map(\.rect),
            in: pageSize,
            topInset: iPadHeaderTop + 48,
            bottomPadding: IPadPaneTile.canvasBottomPadding(
                bottomSafeArea: resolvedSafeAreaBottom,
                externalComposer: usesExternalComposer,
                composerRestingHeight: ComposerBar.baseHeight
            ),
            compactHeight: isCompactHeight
        )
    }

    private func makeTerminalCommands() -> IPadTerminalCommands {
        terminalCommandActions.newTab = newTab
        terminalCommandActions.splitPane = newSplit
        terminalCommandActions.closePane = { closePane(currentTarget.block) }
        terminalCommandActions.focusNextPane = { focusAdjacentPane(delta: 1) }
        terminalCommandActions.focusPrevPane = { focusAdjacentPane(delta: -1) }
        return IPadTerminalCommands(actions: terminalCommandActions, hasMultiplePanes: paneCount > 1)
    }

    private var activeSession: Host.Session? {
        host.sessions.first(where: { $0.id == currentTarget.session })
    }

    /// Circular glass window `⋯` menu sitting right beside the iPad title capsule
    /// (New Tab, Rename Tab, Move Tab, Close Tab, Settings, Rename Session, Close Session).
    /// Diffed via `IPadWindowMenuModel` so frequent terminal output/title updates do not
    /// rebuild or dismiss the open menu.
    private var iPadWindowMenuButton: some View {
        let targets: [IPadWindowMenuModel.MoveTarget] = host.hasProjects
            ? host.sessions
                .filter { $0.project != nil }
                .sorted { $0.label.localizedStandardCompare($1.label) == .orderedAscending }
                .map { IPadWindowMenuModel.MoveTarget(id: $0.id, label: $0.label) }
            : []
        let gallery = session?.gallery
        let model = IPadWindowMenuModel(
            hasWindow: window != nil,
            currentSessionID: currentTarget.session,
            inProject: activeSession?.project != nil,
            moveTargets: targets,
            hasSettings: openSettings != nil,
            hasSessionActions: !(activeSession?.label.isEmpty ?? true),
            galleryCount: gallery?.entries.count,
            galleryUnseen: gallery?.unseen ?? false
        )
        return IPadWindowMenu(
            model: model,
            gallery: gallery,
            onNewTab: newTab,
            onRenameTab: {
                guard let w = window else { return }
                renameText = w.name ?? title
                renamingTab = true
            },
            onMoveTab: { destination in
                guard let w = window else { return }
                Task {
                    do { try await host.moveTab(w.window_id, to: destination) } catch {
                        Toasts.shared.fail("Can't Move the Tab", error)
                    }
                }
            },
            onCloseTab: closeTab,
            onOpenSettings: openSettings,
            onRenameSession: {
                guard let s = activeSession else { return }
                renameText = s.label
                renamingSession = true
            },
            onCloseSession: {
                closingSession = true
            }
        )
        .equatable()
    }

    /// Renders one rounded terminal card inside the iPad tiled canvas,
    /// with a top-right `⋯` action menu and seamless terminal-colored inner padding.
    @ViewBuilder
    private func tiledPaneView(pane: Pane, current: Bool, zoomed: Bool, simultaneous: Bool, rect: CGRect, background: Color, scheme: ColorScheme) -> some View {
        let shape = RoundedRectangle(cornerRadius: IPadPaneTile.cornerRadius, style: .continuous)
        let rimSpec = GlassPanelRimSpec.resolve(role: .tiledPane(focused: current), isDark: scheme == .dark)
        let paneOverflowRight = IPadPaneTile.offscreenTrailing(
            paneRect: rect,
            canvasWidth: pageSize.width,
            pushedOffsetX: pushedTrailingOverflow
        )
        let showsFallbackPaneBar = current && paneCount > 1 && !simultaneous
        let effectiveKeyBarShift: CGFloat = paneOverflowRight > 0
            ? -paneOverflowRight / 2
            : (showsFallbackPaneBar ? keyBarShift : 0)
        let effectiveComposerReserve: CGFloat = showsFallbackPaneBar
            ? max(paneOverflowRight, composerTrailingReserve)
            : paneOverflowRight
        ZStack(alignment: .topTrailing) {
            ZStack {
                TerminalRepresentable(
                    session: pane.session,
                    newTab: newTab,
                    closeTab: closeTab,
                    newSplit: newSplit,
                    mic: mic,
                    voice: voiceCapsule,
                    dictating: said != nil && current && !usesExternalComposer,
                    composerMode: usesExternalComposer ? false : (composerMode && current),
                    snaps: switching > 0 || paneDrag != nil || stripDragAxis == .horizontal,
                    paneInset: 0,
                    keyBarShift: effectiveKeyBarShift,
                    composerTrailingReserve: effectiveComposerReserve,
                    paneRailVisible: showsFallbackPaneBar && paneRailVisible,
                    hideKeyBar: !current || usesExternalComposer,
                    inTiledCard: true,
                    usesExternalComposer: usesExternalComposer,
                    onPage: true,
                    current: current,
                    pendingShare: current ? readyShare : nil,
                    onDeliverShare: { id in
                        if readyShare?.id == id { readyShare = nil }
                        ShareIntake.shared.finish(id: id)
                    },
                    onComposerHeight: { h in if current, !usesExternalComposer, composerInset != h { composerInset = h } },
                    onCurrentTerminal: { term in
                        if current, focusedTerminal !== term { focusedTerminal = term }
                    },
                    onHoldVoiceStart: { still in if current { startHoldDictation(stillHolding: still) } },
                    onHoldVoiceFinish: { if current { finishDictation() } },
                    onHoldVoiceCancel: { if current { terminal?.stopDictating() } },
                    onPaneDrag: { _, _, _ in },
                    canSwipe: { false }
                )
                .allowsHitTesting(current)
                .padding(.horizontal, IPadPaneTile.innerPaddingHorizontal)
                .padding(.top, IPadPaneTile.innerPaddingVertical)
                .padding(.bottom, (hasBar && !usesExternalComposer) ? 4 : IPadPaneTile.innerPaddingVertical)
                .opacity(rimSpec.contentOpacity)
                .animation(reduceMotion ? nil : .easeOut(duration: 0.16), value: current)

                if !current {
                    Color.clear
                        .contentShape(.rect)
                        .onTapGesture { focusTiledPane(pane.block) }
                }
            }

            tiledPaneMenu(block: pane.block, zoomed: zoomed, canZoom: simultaneous && paneCount > 1)
                .padding(.top, 8)
                .padding(.trailing, 8)
        }
        .background(background)
        .clipShape(shape)
        .glassPanelRim(
            cornerRadius: IPadPaneTile.cornerRadius,
            role: .tiledPane(focused: current),
            scheme: scheme
        )
        .frame(width: rect.width, height: rect.height)
        .position(x: rect.midX, y: rect.midY)
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("ipad-tiled-pane-\(pane.block)")
        .accessibilityLabel(Text(host.paneTitle(pane.block, in: window ?? SessionView.Window(window_id: "")) ?? pane.block))
    }

    /// Per-pane top-right `⋯` action menu on iPad tiled cards (Split Right, Split Down, Move to Project, Zoom, Close).
    private func tiledPaneMenu(block: String, zoomed: Bool, canZoom: Bool) -> some View {
        let moveTargets: [IPadWindowMenuModel.MoveTarget] = host.hasProjects
            ? host.sessions
                .filter { $0.project != nil }
                .sorted { $0.label.localizedStandardCompare($1.label) == .orderedAscending }
                .map { IPadWindowMenuModel.MoveTarget(id: $0.id, label: $0.label) }
            : []
        let inProject = activeSession?.project != nil
        return TiledPaneMenu(
            block: block,
            zoomed: zoomed,
            canZoom: canZoom,
            canClose: paneCount > 1,
            moveTargets: moveTargets,
            currentSessionID: currentTarget.session,
            inProject: inProject,
            onSplitRight: { splitPane(block, direction: "horizontal") },
            onSplitDown: { splitPane(block, direction: "vertical") },
            onMoveToProject: { destination in movePaneToProject(block, to: destination) },
            onToggleZoom: { toggleZoomPane(block) },
            onClose: {
                if zoomedPane == block { zoomedPane = nil }
                closePane(block)
            }
        )
        .equatable()
    }

    private func movePaneToProject(_ block: String, to destination: String) {
        guard let w = window else { return }
        if zoomedPane != nil { zoomedPane = nil }
        let sid = currentTarget.session
        let sibling = (w.panes.count > 1 && block == currentTarget.block)
            ? w.panes.first(where: { $0 != block })
            : nil
        Task {
            do {
                try await host.movePane(block, in: sid, window: w, to: destination)
                if let sibling {
                    focusTiledPane(sibling)
                }
            } catch {
                Toasts.shared.fail("Can't Move the Pane", error)
            }
        }
    }

    private func splitPane(_ block: String, direction: String) {
        if zoomedPane != nil { zoomedPane = nil }
        Task {
            do {
                if let b = try await host.newSplit(beside: block, in: currentTarget.session, direction: direction) {
                    if isIPadTiled {
                        if let keptPanes { keep(keptPanes) }
                        focusTiledPane(b)
                    } else {
                        switchTo(TerminalTarget(host: host.id, session: currentTarget.session, block: b, title: ""), dir: 1)
                    }
                }
            } catch {
                Toasts.shared.fail("Can't Split the Pane", error)
            }
        }
    }

    private func toggleZoomPane(_ block: String) {
        if block != currentTarget.block { focusTiledPane(block) }
        withAnimation(.spring(duration: 0.24, bounce: 0.08)) {
            zoomedPane = zoomedPane == block ? nil : block
        }
    }

    /// Whether all panes in the current window should hold server size ownership
    /// simultaneously (all tiled panes visible on screen without zoom).
    private var ownsAllTiledPanes: Bool {
        guard isIPadTiled, canTileSimultaneously else { return false }
        if let z = zoomedPane, window?.panes.contains(z) == true { return false }
        return true
    }

    /// Synchronizes `TerminalSession.own(_:)` across live panes so every
    /// simultaneously visible tiled pane retains size ownership while
    /// off-screen kept panes stay disowned.
    private func syncPaneOwnership(focusedBlock: String? = nil) {
        let focused = focusedBlock ?? currentTarget.block
        let owned = paneOwnedBlocks(
            focused: focused,
            panes: window?.panes ?? [],
            simultaneousTiled: isIPadTiled && canTileSimultaneously,
            zoomed: zoomedPane
        )
        for pane in pages where !pane.leaving {
            pane.session.own(owned.contains(pane.block))
        }
    }

    /// Promotes an already-visible tiled pane to focused in place without sliding or reconnecting.
    private func focusTiledPane(_ block: String) {
        guard let w = window, w.panes.contains(block), block != currentTarget.block else { return }
        guard let idx = pages.firstIndex(where: { !$0.leaving && $0.block == block }) else {
            selectPane(block)
            return
        }
        let next = TerminalTarget(
            host: host.id,
            session: currentTarget.session,
            block: block,
            title: host.paneTitle(block, in: w) ?? host.title(w)
        )
        if let key = viewedKey { ViewedBlockStore.shared.set(block, for: key) }
        terminal?.stopDictating()
        host.see(session: currentTarget.session, block: currentTarget.block)
        let nextSession = pages[idx].session
        syncPaneOwnership(focusedBlock: block)
        Notifier.shared.onScreen = next
        host.see(session: next.session, block: next.block)
        withAnimation(.easeInOut(duration: 0.16)) {
            for j in pages.indices where !pages[j].leaving {
                pages[j].kept = (j != idx)
            }
            session = nextSession
            currentTarget = next
        }
        revealFocusedColumn(for: block)
        showActivity()
    }

    /// Scrolls the iPad 3+ column strip minimally so `block`'s column is visible.
    private func revealFocusedColumn(for block: String? = nil, animated: Bool = true) {
        guard isIPadTiled, let wid = window?.window_id else { return }
        let cols = stripColumns
        guard IPadColumnStrip.isScrollable(columnCount: cols.count) else {
            columnLeadingByWindow.removeValue(forKey: wid)
            return
        }
        let targetBlock = block ?? currentTarget.block
        let current = columnLeadingByWindow[wid] ?? 0
        let metrics = IPadColumnStrip.metrics(for: cols, widthFractions: columnWidthOverrides, in: pageSize)
        let next = pageSize.width > 0
            ? IPadColumnStrip.revealedLeading(
                for: targetBlock,
                in: cols,
                metrics: metrics,
                currentLeading: current,
                in: pageSize
            )
            : IPadColumnStrip.revealedLeading(for: targetBlock, in: cols, currentLeading: current)
        guard next != current else { return }
        let update = { columnLeadingByWindow[wid] = next }
        if animated && !reduceMotion {
            withAnimation(.spring(duration: 0.32, bounce: 0.08)) { update() }
        } else {
            update()
        }
    }

    /// Handles a two-finger or trackpad horizontal drag across the 3+ column strip,
    /// rubber-banding past the ends and snapping to column boundaries on release.
    private func dragColumnStrip(
        _ state: UIGestureRecognizer.State,
        _ translation: CGPoint,
        _ velocity: CGPoint,
        metrics: IPadColumnStrip.StripMetrics,
        windowKey: String
    ) {
        switch state {
        case .began:
            stripDragAxis = nil
            stripDragStartLeading = min(max(columnLeadingByWindow[windowKey] ?? 0, 0), metrics.maxSnapIndex)
            stripDragX = 0
        case .changed:
            if stripDragAxis == nil {
                guard let axis = paneDragAxis(translation) else { return }
                stripDragAxis = axis
            }
            guard stripDragAxis == .horizontal else { return }
            stripDragX = translation.x
        case .ended:
            let wasHorizontal = stripDragAxis == .horizontal
            stripDragAxis = nil
            guard wasHorizontal else {
                stripDragX = 0
                return
            }
            let currentOffset = IPadColumnStrip.interactiveOffset(
                leadingIndex: stripDragStartLeading,
                dragTranslationX: translation.x,
                metrics: metrics,
                in: pageSize
            )
            let target = IPadColumnStrip.snappedLeading(
                currentOffset: currentOffset,
                velocityX: velocity.x,
                startLeading: stripDragStartLeading,
                metrics: metrics
            )
            let settle = {
                columnLeadingByWindow[windowKey] = target
                stripDragX = 0
            }
            if reduceMotion {
                settle()
            } else {
                withAnimation(.spring(duration: 0.32, bounce: 0.08)) { settle() }
            }
        case .cancelled, .failed:
            stripDragAxis = nil
            if reduceMotion {
                stripDragX = 0
            } else {
                withAnimation(.spring(duration: 0.28, bounce: 0.08)) { stripDragX = 0 }
            }
        default:
            break
        }
    }

    private func focusAdjacentPane(delta: Int) {
        guard let w = window, w.panes.count > 1,
              let idx = w.panes.firstIndex(of: currentTarget.block)
        else { return }
        let nextIdx = (idx + delta + w.panes.count) % w.panes.count
        selectPane(w.panes[nextIdx])
    }

    /// Whether the header sits in a row at the top: a status bar at the
    /// side, in compact width.
    private var sideMode: Bool { sideBar && width != .regular }

    /// The height of the status bar, the window's top inset.
    private static var statusBar: CGFloat { windowInsets.top }

    /// The key window's safe area insets.
    private static var windowInsets: UIEdgeInsets {
        return UIApplication.shared.connectedScenes.compactMap { $0 as? UIWindowScene }
            .first { $0.activationState == .foregroundActive }?.keyWindow?.safeAreaInsets ?? .zero
    }

    private static func edges(side: Bool, row: Bool, tiled: Bool = false, insets: UIEdgeInsets) -> Edge.Set {
        IPadSafeArea.terminalIgnoredEdges(
            side: side,
            row: row,
            tiled: tiled,
            left: insets.left,
            right: insets.right
        )
    }

    /// Resolved window safe-area insets, preferring `shellSafeArea` forwarded from `HostListView`
    /// so `IPadVerticalSidebar` and `TerminalScreen` never disagree on top/bottom baselines.
    private var resolvedSafeArea: (left: CGFloat, right: CGFloat, top: CGFloat, bottom: CGFloat) {
        if let s = shellSafeArea, s.leading > 0 || s.trailing > 0 || s.top > 0 || s.bottom > 0 || shellTopCornerWidth > 0 {
            return (s.leading, s.trailing, s.top, s.bottom)
        }
        let w = Self.windowInsets
        return (w.left, w.right, statusBar > 0 ? statusBar : w.top, w.bottom)
    }

    private var resolvedSafeAreaBottom: CGFloat {
        resolvedSafeArea.bottom
    }

    /// Shared top offset for the 44 pt floating iPad/Duo header bar, identical to `IPadVerticalSidebar`.
    private var iPadHeaderTop: CGFloat {
        let s = resolvedSafeArea
        return IPadSafeArea.headerTopOffset(left: s.left, right: s.right, top: s.top)
    }

    /// Whether the insets put the status bar in a column at one side: a wide
    /// inset on one side only, wider than the top. A phone turned sideways has
    /// both sides alike, and an iPad has none.
    private static func sideStatusBar(_ i: UIEdgeInsets) -> Bool {
        IPadSafeArea.isSideStatusBar(left: i.left, right: i.right, top: i.top)
    }

    private var tiledCardHorizontalInset: CGFloat {
        isIPadTiled ? (IPadPaneTile.outerPadding + IPadPaneTile.innerPaddingHorizontal) : 0
    }

    private var tiledCardBottomLift: CGFloat {
        guard isIPadTiled else { return 0 }
        return IPadSafeArea.extraBottomPadding(bottomSafeArea: resolvedSafeAreaBottom) + 4
    }

    private var panePlacement: PaneBarPlacement {
        paneBarPlacement(
            pageWidth: max(0, pageSize.width - 2 * tiledCardHorizontalInset),
            paneCount: paneCount,
            hasBar: hasBar,
            composerMode: composerMode,
            trailingMargin: 12
        )
    }

    private var keyBarShift: CGFloat {
        guard paneCount > 1, case .bottomInlineKeyBar(_, _, let shift) = panePlacement else { return 0 }
        return shift
    }

    private var composerTrailingReserve: CGFloat {
        guard paneCount > 1, case .bottomInlineComposer(let reserved, _) = panePlacement else { return 0 }
        return reserved
    }

    private var paneRailVisible: Bool {
        paneCount > 1 && panePlacement == .trailingRail
    }

    private var paneOverlayAlignment: Alignment {
        switch panePlacement {
        case .bottomInlineKeyBar: .bottomLeading
        case .bottomInlineComposer, .trailingRail: .bottomTrailing
        }
    }

    @ViewBuilder
    private var paneBarOverlay: some View {
        // The panes' names and records are read in the bar's own body: a title
        // that changes redraws the bar alone.
        switch panePlacement {
        case .bottomInlineKeyBar(let leadingOffset, let maxWidth, _):
            OwnBody {
                PaneBar(
                    cells: paneCellList,
                    current: currentTarget.block,
                    program: { .of(host.blocks[$0]?.program) },
                    select: selectPane,
                    newSplit: newSplit,
                    close: closePane,
                    axis: .horizontal,
                    maxHorizontalWidth: maxWidth
                )
            }
            .padding(.leading, leadingOffset + tiledCardHorizontalInset)
            .padding(.bottom, max(0, (KeyBar.height - PaneBar.height) / 2) + tiledCardBottomLift)
            .transition(.opacity.combined(with: .scale(scale: 0.94)))
        case .bottomInlineComposer(_, let maxWidth):
            OwnBody {
                PaneBar(
                    cells: paneCellList,
                    current: currentTarget.block,
                    program: { .of(host.blocks[$0]?.program) },
                    select: selectPane,
                    newSplit: newSplit,
                    close: closePane,
                    axis: .horizontal,
                    maxHorizontalWidth: maxWidth
                )
            }
            .padding(.trailing, usesExternalComposer ? (IPadPaneTile.outerPadding + pushedTrailingOverflow) : (10 + tiledCardHorizontalInset))
            .padding(.bottom, (usesExternalComposer ? IPadPaneTile.externalComposerBottomOffset(bottomSafeArea: resolvedSafeAreaBottom) : (ComposerBar.gap + tiledCardBottomLift)) + max(0, (ComposerBar.baseHeight - PaneBar.height) / 2))
            .transition(.opacity.combined(with: .scale(scale: 0.94)))
        case .trailingRail:
            OwnBody {
                PaneBar(
                    cells: paneCellList,
                    current: currentTarget.block,
                    program: { .of(host.blocks[$0]?.program) },
                    select: selectPane,
                    newSplit: newSplit,
                    close: closePane,
                    axis: .vertical
                )
            }
            .padding(.trailing, paneRailTrailingPadding(sideBar: sideBar, rightInset: sideRightInset) + tiledCardHorizontalInset)
            .padding(.bottom, max(0, (hasBar && !usesExternalComposer ? KeyBar.height : 0) + composerInset) + 12 + (usesExternalComposer ? 0 : tiledCardBottomLift))
            .transition(.opacity.combined(with: .move(edge: .trailing)))
        }
    }

    @ViewBuilder private var backButton: some View {
        Button { go(nil) } label: {
            Image(systemName: "chevron.left")
        }
        .accessibilityLabel("Back")
    }

    @ViewBuilder private var barTrailing: some View {
        if !hasBar && !isIPadRegular { mic }
        if let ports, !ports.ports.isEmpty {
            Button { portsOpen = true } label: {
                Image(systemName: "network")
            }
            .accessibilityLabel(Text("Ports, \(ports.ports.count)"))
        }
        moreMenu()
    }

    private var mic: Mic { Mic(terminal: { terminal }, said: $said, busy: $busy, asking: $asking, cloudUnconfigured: $cloudUnconfigured, stopping: $stopping) }

    private var voiceCapsule: VoiceCapsule {
        VoiceCapsule(said: said, busy: $busy, cancel: { terminal?.stopDictating() }, finish: {
            finishDictation()
        }, composer: composerMode)
    }

    private var shareDeliveryKey: String {
        guard let p = ShareIntake.shared.delivering,
              let t = p.target,
              t.host == currentTarget.host,
              t.session == currentTarget.session,
              t.block == currentTarget.block
        else { return "" }
        return "\(p.id.uuidString)|\(currentTarget.host.uuidString)|\(currentTarget.session)|\(currentTarget.block)"
    }

    private func preparePendingShare() async {
        guard let pending = ShareIntake.shared.delivering,
              let t = pending.target,
              t.host == currentTarget.host,
              t.session == currentTarget.session,
              t.block == currentTarget.block
        else { return }

        var toast: UUID?
        if host.status == .connecting {
            toast = Toasts.shared.progress(String(localized: "Connecting to \(host.config.name)…"))
            let deadline = Date().addingTimeInterval(15)
            while host.status == .connecting && Date() < deadline && !Task.isCancelled {
                try? await Task.sleep(for: .milliseconds(200))
            }
        }
        guard !Task.isCancelled else { return }

        if host.status != .online {
            let msg = String(localized: "Can't connect to \(host.config.name)")
            Toasts.shared.settle(toast, with: Toast(kind: .error, text: msg, seconds: Toast.lifetime(msg)))
            ShareIntake.shared.fallbackToPicker(pending, banner: String(localized: "\(host.config.name) is offline — choose another session"))
            return
        }
        if toast != nil { Toasts.shared.dismiss() }

        if !host.isDemo {
            let exists = host.sessions.contains { s in
                s.id == currentTarget.session && (s.view?.windows?.contains { $0.holds(currentTarget.block) } == true)
            }
            if !exists {
                ShareIntake.shared.fallbackToPicker(pending, banner: String(localized: "Session closed — choose another"))
                return
            }
        }

        if pending.manifest.hasFiles && !host.canUpload {
            ShareIntake.shared.fallbackToPicker(pending, banner: String(localized: "\(host.config.name) does not support file uploads"))
            return
        }

        if pending.manifest.hasFiles || pending.manifest.mode == .send {
            composerMode = true
        }
        readyShare = pending
    }

    /// Starts voice dictation for ComposerBar's press-and-hold gesture,
    /// reusing the same model-availability checks as tapping the mic.
    private func startHoldDictation(stillHolding: @escaping () -> Bool) {
        let dictation = Dictation.shared
        guard !busy, said == nil else { return }
        if dictation.progress != nil {
            stopping = true
            return
        }
        let begin = {
            guard stillHolding(), !busy, said == nil, dictation.progress == nil else { return }
            if dictation.model.isCloud {
                if CloudASR.isConfigured(dictation.model) {
                    _ = terminal?.dictate { said = $0 }
                } else {
                    cloudUnconfigured = true
                }
                return
            }
            if !dictation.installed.contains(dictation.model) {
                asking = true
            } else {
                _ = terminal?.dictate { said = $0 }
            }
        }
        if dictation.model.isCloud || dictation.scanned {
            begin()
        } else {
            Task {
                _ = await dictation.installedModels()
                begin()
            }
        }
    }

    /// Finishes active dictation and routes the recognised text to the
    /// terminal or composer field.
    private func finishDictation() {
        guard !busy else { return }
        busy = true
        Task {
            await terminal?.typeDictation()
            busy = false
        }
    }

    /// Keeps the bar's ports button current: the pane's ports, every five
    /// seconds while the screen shows.
    private func watchPorts() async {
        ports = nil
        while !Task.isCancelled {
            ports = try? await host.ports(session: currentTarget.session, block: currentTarget.block)
            try? await Task.sleep(for: .seconds(5))
        }
    }

    /// The terminal showing the active session, preferring the session's own
    /// output view and falling back to `focusedTerminal` when matching the active session.
    private var terminal: TerminalView? {
        if let t = session?.output as? TerminalView { return t }
        if let f = focusedTerminal, f.session === session { return f }
        return nil
    }

    /// The session of the window open, as the host has it.
    private var hostSession: Host.Session? {
        host.sessions.first { $0.id == currentTarget.session }
    }

    /// The window open, as its session's view has it.
    private var window: SessionView.Window? {
        hostSession?.view?.windows?.first { $0.holds(currentTarget.block) }
    }

    /// The window's title as its row shows it, when the block open is the
    /// one in front, else as the row gave it, else its session's name, as
    /// for a new session.
    private var title: String { Self.windowTitle(host: host, target: currentTarget) }

    /// Shows the terminal on the page as the Live Activity (TerminalLive),
    /// in place of any other.
    private func showActivity() {
        guard let s = session else { return }
        let (host, target) = (host, currentTarget)
        let attributes = TerminalActivity(host: host.id, hostName: TerminalActivity.cut(host.config.name), session: target.session, block: target.block)
        TerminalLive.shared.show(.init(attributes: attributes, state: { [weak s] in
            let b = host.blocks[target.block]
            return TerminalLive.state(title: Self.windowTitle(host: host, target: target), program: b?.program, records: b?.statuses ?? [],
                                      seen: b?.seen, connected: s.map { $0.state == .live && !$0.reconnecting } ?? false)
        }), owner: liveOwner)
        // The pushes the host sends are for this terminal (gorex.push).
        host.setPushTarget(session: target.session, block: target.block)
    }

    /// The title of a target's window, as `title` gives it: the name the
    /// user gave the window first, then the pane's title, as a row shows it.
    fileprivate static func windowTitle(host: Host, target: TerminalTarget) -> String {
        let session = host.sessions.first { $0.id == target.session }
        let window = session?.view?.windows?.first { $0.holds(target.block) }
        if let w = window, let t = host.title(w, pane: target.block), !t.isEmpty { return t }
        let live = window.map { host.title($0) } ?? ""
        return [live, target.title].first { !$0.isEmpty } ?? session?.label ?? ""
    }

    private var sessionWindows: [(block: String, window: SessionView.Window)] {
        (hostSession?.view?.windows ?? []).compactMap { w in w.block.map { (block: $0, window: w) } }
    }

    /// Where this device remembers the window's last viewed pane.
    private var viewedKey: ViewedBlockKey? {
        guard let w = window else { return nil }
        return Self.key(for: w, session: currentTarget.session, host: host)
    }

    /// How many panes the window has: as many as `paneCellList` has
    /// cells, read without the panes' names and records.
    private var paneCount: Int { window?.panes.count ?? 0 }

    /// The window's panes as the map and the bar show them, from the view's
    /// split tree and the host's names and records.
    private var paneCellList: [PaneCell] {
        guard let w = window else { return [] }
        return paneCells(
            layout: w.layout,
            panes: w.panes,
            name: { host.paneTitle($0, in: w) ?? String(localized: "Terminal") },
            record: { block in host.status([block]).map { PaneRecord(state: $0.state) } },
            agentActive: { host.agentState(for: $0) != nil },
            ratioOverrides: splitRatioOverrides
        )
    }

    /// Interactive split border between two tiled iPad panes: 24 pt hit strip
    /// centered over the 8 pt gap, live drag preview, and double-tap to reset to 50/50.
    /// Interactive drag-to-resize gutter between adjacent columns in a 3+ column
    /// scrollable strip (niri-style: resizes only `column`'s width and shifts
    /// neighbors smoothly; when the last column is focused, its leading gutter
    /// resizes the last column leftward; double-tap resets to default width).
    @ViewBuilder
    private func stripColumnGutterHandle(
        column: IPadColumnStrip.Column,
        growsLeft: Bool,
        currentWidth: CGFloat,
        currentScrollX: CGFloat,
        cols: [IPadColumnStrip.Column],
        leadingCol: Int,
        windowKey: String,
        rect: CGRect
    ) -> some View {
        let active = isDraggingColumnGutter && activeColumnResizeKey == column.key
        let pillW: CGFloat = active ? 4 : 3
        let pillH: CGFloat = active ? 44 : 32
        ZStack {
            Color.clear
            Capsule()
                .fill(active ? Color.accentColor.opacity(0.85) : Color.primary.opacity(0.18))
                .frame(width: pillW, height: pillH)
                .animation(.easeOut(duration: 0.12), value: active)
        }
        .frame(width: rect.width, height: rect.height)
        .contentShape(Rectangle())
        .position(x: rect.midX, y: rect.midY)
        .highPriorityGesture(
            DragGesture(minimumDistance: 2, coordinateSpace: .named("ipadTiledCanvas"))
                .updating($isDraggingColumnGutter) { _, state, _ in
                    state = true
                }
                .onChanged { value in
                    if activeColumnResizeKey != column.key {
                        activeColumnResizeKey = column.key
                        activeColumnStartWidth = currentWidth
                        activeColumnStartScrollX = currentScrollX
                        activeColumnGrowsLeft = growsLeft
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    }
                    let startW = activeColumnStartWidth ?? currentWidth
                    columnWidthOverrides[column.key] = IPadColumnStrip.resizedColumnFraction(
                        startWidth: startW,
                        translationX: value.translation.width,
                        growsLeft: growsLeft,
                        in: pageSize
                    )
                }
                .onEnded { value in
                    let startW = activeColumnStartWidth ?? currentWidth
                    let startScroll = activeColumnStartScrollX ?? currentScrollX
                    let finalFrac = IPadColumnStrip.resizedColumnFraction(
                        startWidth: startW,
                        translationX: value.translation.width,
                        growsLeft: growsLeft,
                        in: pageSize
                    )
                    var nextOverrides = columnWidthOverrides
                    nextOverrides[column.key] = finalFrac
                    let nextMetrics = IPadColumnStrip.metrics(for: cols, widthFractions: nextOverrides, in: pageSize)
                    let finalWidth = nextMetrics.widths[column.index]
                    let settleOffset = IPadColumnStrip.resizeScrollOffset(
                        startScrollX: startScroll,
                        startWidth: startW,
                        currentWidth: finalWidth,
                        growsLeft: growsLeft,
                        maxScrollOffset: nextMetrics.maxScrollOffset
                    )
                    let snapped = IPadColumnStrip.snappedLeading(
                        currentOffset: settleOffset,
                        velocityX: 0,
                        startLeading: leadingCol,
                        metrics: nextMetrics
                    )
                    columnWidthOverrides[column.key] = finalFrac
                    activeColumnResizeKey = nil
                    activeColumnStartWidth = nil
                    activeColumnStartScrollX = nil
                    activeColumnGrowsLeft = false
                    if reduceMotion {
                        columnLeadingByWindow[windowKey] = snapped
                    } else {
                        withAnimation(.spring(duration: 0.28, bounce: 0.08)) {
                            columnLeadingByWindow[windowKey] = snapped
                        }
                    }
                }
        )
        .onTapGesture(count: 2) {
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
            var nextOverrides = columnWidthOverrides
            nextOverrides.removeValue(forKey: column.key)
            let nextMetrics = IPadColumnStrip.metrics(for: cols, widthFractions: nextOverrides, in: pageSize)
            let snapped = IPadColumnStrip.snappedLeading(
                currentOffset: min(currentScrollX, nextMetrics.maxScrollOffset),
                velocityX: 0,
                startLeading: leadingCol,
                metrics: nextMetrics
            )
            let reset = {
                columnWidthOverrides.removeValue(forKey: column.key)
                columnLeadingByWindow[windowKey] = snapped
            }
            if reduceMotion {
                reset()
            } else {
                withAnimation(.spring(duration: 0.28, bounce: 0.08)) { reset() }
            }
        }
        .accessibilityLabel("Resize Column Width")
        .accessibilityIdentifier("ipad-split-gutter-horizontal")
    }

    @ViewBuilder
    private func splitGutterHandle(
        gutter: PaneSplitGutter,
        rect: CGRect,
        topInset: CGFloat,
        bottomPadding: CGFloat,
        columnWidth: CGFloat?
    ) -> some View {
        let active = isDraggingSplitGutter && activeGutterID == gutter.id
        let pillW: CGFloat = gutter.isVerticalSplit ? (active ? 44 : 32) : (active ? 4 : 3)
        let pillH: CGFloat = gutter.isVerticalSplit ? (active ? 4 : 3) : (active ? 44 : 32)
        ZStack {
            Color.clear
            Capsule()
                .fill(active ? Color.accentColor.opacity(0.85) : Color.primary.opacity(0.18))
                .frame(width: pillW, height: pillH)
                .animation(.easeOut(duration: 0.12), value: active)
        }
        .frame(width: rect.width, height: rect.height)
        .contentShape(Rectangle())
        .position(x: rect.midX, y: rect.midY)
        .highPriorityGesture(
            DragGesture(minimumDistance: 2, coordinateSpace: .named("ipadTiledCanvas"))
                .updating($isDraggingSplitGutter) { _, state, _ in
                    state = true
                }
                .onChanged { value in
                    if activeGutterID != gutter.id {
                        activeGutterID = gutter.id
                        activeGutterStartRatio = splitRatioOverrides[gutter.id] ?? gutter.ratio
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    }
                    let start = activeGutterStartRatio ?? gutter.ratio
                    let next = if let colW = columnWidth {
                        IPadColumnStrip.resizedRatio(
                            for: gutter,
                            startRatio: start,
                            translation: value.translation,
                            columnWidth: colW,
                            in: pageSize,
                            topInset: topInset,
                            bottomPadding: bottomPadding
                        )
                    } else {
                        IPadPaneTile.resizedRatio(
                            for: gutter,
                            startRatio: start,
                            translation: value.translation,
                            in: pageSize,
                            topInset: topInset,
                            bottomPadding: bottomPadding
                        )
                    }
                    splitRatioOverrides[gutter.id] = next
                }
                .onEnded { value in
                    let start = activeGutterStartRatio ?? gutter.ratio
                    let finalRatio = if let colW = columnWidth {
                        IPadColumnStrip.resizedRatio(
                            for: gutter,
                            startRatio: start,
                            translation: value.translation,
                            columnWidth: colW,
                            in: pageSize,
                            topInset: topInset,
                            bottomPadding: bottomPadding
                        )
                    } else {
                        IPadPaneTile.resizedRatio(
                            for: gutter,
                            startRatio: start,
                            translation: value.translation,
                            in: pageSize,
                            topInset: topInset,
                            bottomPadding: bottomPadding
                        )
                    }
                    activeGutterID = nil
                    activeGutterStartRatio = nil
                    commitSplitResize(gutter: gutter, ratio: finalRatio)
                }
        )
        .onTapGesture(count: 2) {
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
            commitSplitResize(gutter: gutter, ratio: 0.5)
        }
        .accessibilityLabel(gutter.isVerticalSplit ? "Resize Top and Bottom Panes" : "Resize Left and Right Panes")
        .accessibilityIdentifier("ipad-split-gutter-\(gutter.direction)")
    }

    private func commitSplitResize(gutter: PaneSplitGutter, ratio: CGFloat) {
        let clamped = min(max(ratio, IPadPaneTile.minSplitRatio), IPadPaneTile.maxSplitRatio)
        splitRatioOverrides[gutter.id] = clamped
        let sid = currentTarget.session
        Task {
            do {
                try await host.resizePane(
                    direction: gutter.direction,
                    beforeBlock: gutter.beforeBlock,
                    afterBlock: gutter.afterBlock,
                    ratio: Double(clamped),
                    in: sid
                )
                // Hold the local override briefly so the server's `session_view_changed`
                // arrives before clearing, avoiding a one-frame snap-back.
                try? await Task.sleep(for: .milliseconds(150))
                if activeGutterID != gutter.id {
                    splitRatioOverrides.removeValue(forKey: gutter.id)
                }
            } catch {
                if activeGutterID != gutter.id {
                    splitRatioOverrides.removeValue(forKey: gutter.id)
                }
                Toasts.shared.fail("Can't Resize the Pane", error)
            }
        }
    }

    private static func key(for w: SessionView.Window, session: String, host: Host) -> ViewedBlockKey {
        ViewedBlockKey(machine: host.cacheKey, session: session, window: w.window_id)
    }

    /// The target as this device opens it: the pane it last viewed of the
    /// window takes the place of the window's focused one, when the target
    /// names that focused pane (a row's, not a notification's). An explicit
    /// other pane stays as given.
    private static func remembered(_ target: TerminalTarget, host: Host) -> TerminalTarget {
        guard !target.explicit else { return target }
        guard let s = host.sessions.first(where: { $0.id == target.session }),
              let w = s.view?.windows?.first(where: { $0.holds(target.block) }),
              target.block == w.block
        else { return target }
        let memory = key(for: w, session: target.session, host: host)
        guard let stored = ViewedBlockStore.shared.block(for: memory) else { return target }
        guard w.panes.contains(stored), stored != target.block else {
            if !w.panes.contains(stored) { ViewedBlockStore.shared.forget(memory) }
            return target
        }
        return TerminalTarget(host: target.host, session: target.session, block: stored, title: host.paneTitle(stored, in: w) ?? target.title)
    }

    /// Switches to a pane of the window open, remembering it on this device.
    /// The shared layout's focus is not touched.
    private func selectPane(_ block: String) {
        guard let w = window, w.panes.contains(block), block != currentTarget.block else { return }
        if isIPadTiled {
            focusTiledPane(block)
            return
        }
        if let key = viewedKey { ViewedBlockStore.shared.set(block, for: key) }
        let from = w.panes.firstIndex(of: currentTarget.block) ?? 0
        let to = w.panes.firstIndex(of: block) ?? from
        switchTo(TerminalTarget(host: host.id, session: currentTarget.session, block: block, title: host.paneTitle(block, in: w) ?? host.title(w)), dir: to >= from ? 1 : -1)
    }

    /// A two-finger drag between panes while the fingers are down: the
    /// current pane's page, the axis it locked to and its way (-1 or 1, as
    /// the fingers go), and the pane it brings beside it. With no pane that
    /// way, at the window's edge, it brings none.
    private struct PaneDrag {
        let page: UUID
        var axis: PaneAxis?
        var sign: CGFloat = 1
        var pane: UUID?
        var next: TerminalTarget?
    }

    /// Follows a two-finger drag: once it locks to an axis, the pane
    /// nearest that way opens beside the current one, and both move with
    /// the fingers. As they lift, the switch is made, far or fast enough,
    /// or the panes spring back.
    private func dragPane(_ state: UIGestureRecognizer.State, _ t: CGPoint, _ v: CGPoint) {
        switch state {
        case .began:
            guard let page = pages.first(where: { $0.session === session })?.id else { return }
            paneDrag = PaneDrag(page: page)
        case .changed:
            guard var d = paneDrag else { return }
            // A switch made elsewhere took the page from under the fingers.
            guard pages.first(where: { $0.id == d.page })?.session === session else {
                paneDrag = nil
                return
            }
            if d.axis == nil {
                guard let axis = paneDragAxis(t) else { return }
                d.axis = axis
                d.sign = (axis == .horizontal ? t.x : t.y) < 0 ? -1 : 1
                if let w = window, let block = paneNeighbor(paneCellList, from: currentTarget.block, direction: paneDragDirection(axis, sign: d.sign)) {
                    let next = TerminalTarget(host: host.id, session: currentTarget.session, block: block, title: host.paneTitle(block, in: w) ?? host.title(w))
                    d.next = next
                    d.pane = openIncoming(next, axis: axis, at: -d.sign)
                }
                paneDrag = d
            }
            follow(d, t)
        case .ended:
            guard let d = paneDrag else { return }
            paneDrag = nil
            guard let axis = d.axis, pages.first(where: { $0.id == d.page })?.session === session else { return }
            let along = axis == .horizontal ? t.x : t.y
            let speed = axis == .horizontal ? v.x : v.y
            let size = axis == .horizontal ? pageSize.width : pageSize.height
            if let pane = d.pane, let next = d.next, incoming == pane,
               paneDragCommits(progress: paneDragProgress(along, sign: d.sign, size: size), velocity: speed * d.sign) {
                if let key = viewedKey { ViewedBlockStore.shared.set(next.block, for: key) }
                promote(pane, to: next, dir: -d.sign, axis: axis)
            } else {
                springBack(d)
            }
        default:
            guard let d = paneDrag else { return }
            paneDrag = nil
            springBack(d)
        }
    }

    /// Puts a drag's panes where the fingers have them, at once: the
    /// current one, and the one it brings right beside it, neither past its
    /// end. With none to bring, the current one gives a little.
    private func follow(_ d: PaneDrag, _ t: CGPoint) {
        guard let axis = d.axis, let i = pages.firstIndex(where: { $0.id == d.page }) else { return }
        let along = axis == .horizontal ? t.x : t.y
        let size = axis == .horizontal ? pageSize.width : pageSize.height
        guard size > 0 else { return }
        var tr = Transaction()
        tr.disablesAnimations = true
        withTransaction(tr) {
            if let p = d.pane, let j = pages.firstIndex(where: { $0.id == p }) {
                let at = d.sign * paneDragProgress(along, sign: d.sign, size: size)
                pages[i].move(axis, to: at)
                pages[j].move(axis, to: at - d.sign)
            } else {
                pages[i].move(axis, to: paneRubberBand(along) / size)
            }
        }
    }

    /// Springs a drag's panes back to their places, the current one on
    /// the page, then drops the one it brought, kept open off the page.
    private func springBack(_ d: PaneDrag) {
        guard let axis = d.axis, pages.first(where: { $0.id == d.page })?.session === session else { return }
        withAnimation(.spring(duration: 0.32, bounce: 0.12), completionCriteria: .removed) {
            if let i = pages.firstIndex(where: { $0.id == d.page }) { pages[i].move(axis, to: 0) }
            if let p = d.pane, let j = pages.firstIndex(where: { $0.id == p }) { pages[j].move(axis, to: -d.sign) }
        } completion: {
            if let p = d.pane, incoming == p { dropIncoming() }
        }
    }

    /// Shows the layout under the toolbar's right side for a moment, then
    /// takes it away. Only a pane switch does this; changing tabs does not.
    private func flashPaneMap() {
        guard !gone else { return }
        paneMapTask?.cancel()
        withAnimation(.spring(duration: 0.28, bounce: 0.16)) { paneMapShown = true }
        paneMapTask = Task { @MainActor in
            try? await Task.sleep(for: .seconds(4))
            guard !Task.isCancelled else { return }
            withAnimation(.easeOut(duration: 0.2)) { paneMapShown = false }
        }
    }

    /// The color Rex Go gives the current pane in the map: its program's
    /// tile, preferring the foreground unless that is white.
    private func paneAccent(_ block: String) -> Color {
        let program = Program.of(host.blocks[block]?.program)
        return Color(rgb: program.tileFg == 0xffffff ? program.tileBg : program.tileFg)
    }

    /// A terminal on the page, at x widths and y heights from its place:
    /// -1 off to the left (or above), 0 on the page, 1 off to the right (or
    /// below). Its id is its own, not its block's: a block can come back
    /// while its last pane still slides out.
    private struct Pane: Identifiable {
        let id = UUID()
        let session: TerminalSession
        let block: String
        var x: CGFloat
        var y: CGFloat = 0
        /// Whether it is kept open off the page, hidden, as a pane of the
        /// window open, for a switch to show it at once.
        var kept = false
        /// Whether its stream closed, and it only slides out.
        var leaving = false

        /// Puts it at a place along an axis, and on the page along the other.
        mutating func move(_ axis: PaneAxis, to at: CGFloat) {
            x = axis == .horizontal ? at : 0
            y = axis == .vertical ? at : 0
        }
    }

    /// Opens the window's block in place of this one: it opens off the
    /// page, on the side it comes from, and slides in once its terminal
    /// has drawn what the block shows, or after 300 ms: a pane of the
    /// window kept open has, and slides in at once.
    private func switchTo(_ target: TerminalTarget, dir: CGFloat? = nil) {
        guard target.host == currentTarget.host else {
            go(target)
            return
        }
        let next = Self.remembered(target, host: host)
        guard next.session == currentTarget.session else {
            go(next)
            return
        }
        guard next.block != currentTarget.block else {
            // Back to the one shown: the switch still waiting stops.
            dropIncoming()
            return
        }
        // The same block again, as a second swipe while it opens, waits on;
        // one a drag brings is opened again, as the drag may spring back.
        if paneDrag == nil, let id = incoming, pages.first(where: { $0.id == id })?.block == next.block { return }
        if let s = host.sessions.first(where: { $0.id == next.session }),
           let w = s.view?.windows?.first(where: { $0.holds(next.block) }) {
            ViewedBlockStore.shared.set(next.block, for: Self.key(for: w, session: next.session, host: host))
        }
        let resolvedDir: CGFloat
        if let dir {
            resolvedDir = dir
        } else {
            let all = sessionWindows
            let fromIdx = all.firstIndex { $0.window.holds(currentTarget.block) } ?? 0
            let toIdx = all.firstIndex { $0.window.holds(next.block) } ?? fromIdx
            resolvedDir = toIdx >= fromIdx ? 1 : -1
        }
        let id = openIncoming(next, axis: .horizontal, at: resolvedDir)
        guard let nextSession = pages.first(where: { $0.id == id })?.session else { return }
        Task { @MainActor in
            // Until the terminal has drawn the snapshot, or 300 ms; a
            // failure ends the wait, to show on the new pane.
            let deadline = ContinuousClock.now + .milliseconds(300)
            @MainActor func waits() -> Bool {
                switch nextSession.state {
                case .connecting: true
                case .live: (nextSession.output as? TerminalView)?.drawn != true
                default: false
                }
            }
            while waits(), ContinuousClock.now < deadline, incoming == id {
                try? await Task.sleep(for: .milliseconds(16))
            }
            guard incoming == id else { return }
            promote(id, to: next, dir: resolvedDir)
        }
    }

    /// Opens a block's terminal off the page, at a place along an axis, as
    /// the switch that waits: a newer one drops it. It opens without
    /// animation, so that its surface is made before the slide, not in its
    /// first frame. A pane of the window kept open off the page is shown
    /// there, drawn already. It owns its block once it slides in.
    private func openIncoming(_ next: TerminalTarget, axis: PaneAxis, at: CGFloat) -> UUID {
        dropIncoming()
        var t = Transaction()
        t.disablesAnimations = true
        // Kept, or still sliding out: its stream is open, and a block
        // streams once.
        if let i = pages.firstIndex(where: { !$0.leaving && $0.session !== session && $0.block == next.block }) {
            withTransaction(t) {
                pages[i].move(axis, to: at)
                pages[i].kept = false
            }
            incoming = pages[i].id
            return pages[i].id
        }
        let nextSession = TerminalSession(host: host, session: next.session, block: next.block, owns: false)
        nextSession.start()
        var pane = Pane(session: nextSession, block: next.block, x: 0)
        pane.move(axis, to: at)
        withTransaction(t) { pages.append(pane) }
        incoming = pane.id
        return pane.id
    }

    /// The window's panes to keep open, once the current one is live; nil
    /// before, and without the window.
    private var keptPanes: [String]? {
        guard session?.state == .live, let w = window else { return nil }
        return w.panes
    }

    /// Opens the window's panes that have no terminal, off the page and
    /// not owning their blocks, and closes those kept that left it.
    private func keep(_ panes: [String]) {
        guard !gone, !suspended else { return }
        let open = pages.filter { !$0.leaving }
        let change = paneKeepChanges(open: open.map(\.block), kept: open.filter(\.kept).map(\.block), panes: panes)
        guard !change.open.isEmpty || !change.close.isEmpty else { return }
        for p in pages where p.kept && change.close.contains(p.block) { p.session.close() }
        var t = Transaction()
        t.disablesAnimations = true
        let ownNew = ownsAllTiledPanes
        withTransaction(t) {
            pages.removeAll { $0.kept && change.close.contains($0.block) }
            for block in change.open {
                let s = TerminalSession(host: host, session: currentTarget.session, block: block, owns: ownNew)
                s.start()
                pages.append(Pane(session: s, block: block, x: 1, kept: true))
            }
        }
    }

    /// The window's menu, in the bar.
    @ViewBuilder private func moreMenu() -> some View {
        Menu {
            // The images the pane showed (docs/IOS-007-pane-gallery.md).
            if let g = session?.gallery { GalleryMenuItem(gallery: g) }
            Button("New Window", systemImage: "plus") { newTab() }
            Button("Split Pane", systemImage: "rectangle.split.2x1") { newSplit() }
            if paneCount > 1 {
                Button("Close Pane", systemImage: "xmark.rectangle", role: .destructive) { closePane(currentTarget.block) }
            }
        } label: {
            Image(systemName: "ellipsis")
        }
        .modifier(TitledGalleryCover(session: session, host: host, target: currentTarget))
        .accessibilityLabel("More")
    }

    @ViewBuilder private var principalTitlePill: some View {
        let k = ProgramTiles.scale
        let small: CGFloat = 0.85
        let edge: Edge = slideDir > 0 ? .trailing : .leading
        let hasPorts = ports.map { !$0.ports.isEmpty } ?? false
        let iPadPillMaxWidth: CGFloat? = isIPadRegular
            ? IPadSafeArea.titlePillMaxWidth(
                pageWidth: pageSize.width,
                showSidebarButton: showSidebar != nil,
                hasPortsButton: hasPorts,
                developerMode: developerMode,
                topCornerWidth: (showSidebar != nil && sidebarHidden) ? shellTopCornerWidth : 0
            )
            : nil
        let phonePillMaxWidth: CGFloat? = pageSize.width > 0
            ? max(120, pageSize.width - 144 - (hasPorts ? 54 : 0))
            : nil
        let pillMaxWidth: CGFloat? = isIPadRegular ? iPadPillMaxWidth : phonePillMaxWidth
        let pillProgram: String? = isIPadRegular
            ? (window.map { host.windowProgram($0, preferring: currentTarget.block) } ?? host.blocks[currentTarget.block]?.program)
            : host.blocks[currentTarget.block]?.program
        return ClampedFittingWidth(maxWidth: pillMaxWidth) {
            HStack(spacing: 10) {
                ProgramTile(program: .of(pillProgram))
                    .frame(width: 21 * k, height: 16 * k)
                    .overlay(alignment: .topTrailing) {
                        AgentTileBadge(host: host, block: currentTarget.block)
                            .offset(x: 3.5, y: -3.5)
                    }
                    .scaleEffect(small)
                    .frame(width: 21 * k * small, height: 16 * k * small)
                Text(title.asText)
                    .font(.body.weight(.semibold))
                    .lineLimit(1)
                    .truncationMode(.tail)
                    .id(currentTarget.block)
                    .transition(.push(from: edge))
            }
            .padding(.leading, 12)
            .padding(.trailing, 16)
        }
        .frame(height: 44)
        .clipped()
        // Apply glassEffect directly on the pill (not inside .background) so
        // GlassEffectContainer keeps the glass behind the title text and icon.
        .glassEffect(.regular.interactive(), in: .capsule)
        .contentShape(.capsule)
        .accessibilityElement(children: .combine)
        .accessibilityAddTraits(.isButton)
        .accessibilityIdentifier("terminal-title-pill")
        .offset(x: pillDrag)
        // A tap or a long press opens the session's sheet, whose rows carry
        // the tile of each window's programs; the menu a long press once
        // opened had no room for a tile.
        .onTapGesture { sheet = true }
        .onLongPressGesture(minimumDuration: 0.4) { sheet = true }
        .highPriorityGesture(
            DragGesture(minimumDistance: 12)
                .onChanged { v in
                    guard sessionWindows.count > 1, abs(v.translation.width) > abs(v.translation.height) else { return }
                    pillDrag = max(-28, min(28, v.translation.width * 0.35))
                }
                .onEnded { v in
                    withAnimation(.spring(duration: 0.28, bounce: 0.2)) {
                        pillDrag = 0
                    }
                    guard abs(v.translation.width) > 24, abs(v.translation.width) > abs(v.translation.height) else { return }
                    stepTab(by: v.translation.width < 0 ? 1 : -1)
                }
        )
        .sensoryFeedback(.selection, trigger: currentTarget.block)
        // A tap that opens the sheet taps the hand; closing it does not.
        .sensoryFeedback(trigger: sheet) { _, open in open ? .impact(weight: .light) : nil }
    }

    /// Slides the waiting pane in and the current one out, the way the
    /// switch goes along the axis, from where they are. Within the window,
    /// the current one gives its block back and is kept open off the page;
    /// to another window, its stream and those of the panes kept close.
    private func promote(_ id: UUID, to next: TerminalTarget, dir: CGFloat, axis: PaneAxis = .horizontal) {
        guard let nextSession = pages.first(where: { $0.id == id })?.session else { return }
        incoming = nil
        // A drag still under way loses its page: it ends here.
        paneDrag = nil
        terminal?.stopDictating()
        host.see(session: currentTarget.session, block: currentTarget.block)
        let paneSwitch = next.session == currentTarget.session && (window?.panes.contains(next.block) ?? false)
        if paneSwitch {
            if !ownsAllTiledPanes {
                session?.own(false)
            }
        } else {
            for j in pages.indices where pages[j].id != id && !pages[j].leaving {
                pages[j].session.close()
                pages[j].leaving = true
            }
            // The hidden ones go at once; the current one slides out.
            var t = Transaction()
            t.disablesAnimations = true
            withTransaction(t) { pages.removeAll { $0.kept } }
        }
        guard let i = pages.firstIndex(where: { $0.id == id }) else { return }
        nextSession.own(true)
        Notifier.shared.onScreen = next
        host.see(session: next.session, block: next.block)
        switching += 1
        withAnimation(.spring(duration: 0.32, bounce: 0.12), completionCriteria: .removed) {
            slideDir = dir
            if let j = pages.firstIndex(where: { $0.session === session }) { pages[j].move(axis, to: -dir) }
            pages[i].move(axis, to: 0)
            session = nextSession
            currentTarget = next
        } completion: {
            if paneSwitch { flashPaneMap() }
            switching -= 1
            // Once no slide is left, the pages that closed go, and the
            // window's panes beside it are kept off the page, but one that
            // waits to slide in.
            guard switching == 0 else { return }
            var t = Transaction()
            t.disablesAnimations = true
            // A pane no longer in the window closes.
            let panes = window?.panes ?? []
            for p in pages where !p.leaving && p.session !== session && p.id != incoming && !panes.contains(p.block) { p.session.close() }
            withTransaction(t) {
                pages.removeAll { $0.leaving || ($0.session !== session && $0.id != incoming && !panes.contains($0.block)) }
                for j in pages.indices where pages[j].session !== session && pages[j].id != incoming { pages[j].kept = true }
            }
        }
    }

    /// Drops the pane of a switch that still waits: a pane of the window
    /// open is kept off the page, another closes its stream.
    private func dropIncoming() {
        guard let id = incoming else { return }
        incoming = nil
        let keeps = pages.first(where: { $0.id == id }).map { window?.panes.contains($0.block) == true } ?? false
        if !keeps { pages.first(where: { $0.id == id })?.session.close() }
        var t = Transaction()
        t.disablesAnimations = true
        // A drag that brought it ends, its page back in place.
        if let d = paneDrag, d.pane == id {
            paneDrag = nil
            if let axis = d.axis, let i = pages.firstIndex(where: { $0.id == d.page }) {
                withTransaction(t) { pages[i].move(axis, to: 0) }
            }
        }
        withTransaction(t) {
            if keeps, let i = pages.firstIndex(where: { $0.id == id }) {
                pages[i].kept = true
            } else {
                pages.removeAll { $0.id == id }
            }
        }
    }

    /// Steps from the window a switch still waits to show, if any, so a
    /// second quick swipe goes one window farther.
    private func stepTab(by delta: Int) {
        let all = sessionWindows
        let from = incoming.flatMap { id in pages.first(where: { $0.id == id })?.block } ?? currentTarget.block
        guard all.count > 1, let i = all.firstIndex(where: { $0.window.holds(from) }) else { return }
        let next = all[(i + delta + all.count) % all.count]
        guard !next.window.holds(from) else { return }
        switchTo(TerminalTarget(host: host.id, session: currentTarget.session, block: next.block, title: host.title(next.window)), dir: delta > 0 ? 1 : -1)
    }

    /// Splits the pane in place, a new shell beside it in the same window,
    /// and goes to it.
    private func newSplit() {
        Task {
            do {
                if let b = try await host.newSplit(beside: currentTarget.block, in: currentTarget.session) {
                    switchTo(TerminalTarget(host: host.id, session: currentTarget.session, block: b, title: ""), dir: 1)
                }
            } catch {
                Toasts.shared.fail("Can't Split the Pane", error)
            }
        }
    }

    /// Closes a pane of the window, without asking; when it is the one
    /// shown, goes first to the pane before it, else the one after, so its
    /// stream ending never shows as the window closing.
    private func closePane(_ block: String) {
        // Panes already closing count as gone, so a quick second close
        // neither goes back to one nor closes the window's last.
        guard let w = window, !closing.contains(block) else { return }
        let left = w.panes.filter { !closing.contains($0) }
        guard left.count > 1, let i = left.firstIndex(of: block) else { return }
        let session = currentTarget.session
        let paneLabel = host.blocks[block]?.title ?? ""
        let canUndo = host.canUndoClose
        closing.insert(block)
        if block == currentTarget.block { selectPane(left[i > 0 ? i - 1 : 1]) }
        Task {
            defer { closing.remove(block) }
            // The switch slides in once the pane has drawn, within 300 ms;
            // one that never came leaves the pane open.
            let deadline = ContinuousClock.now + .seconds(1)
            while currentTarget.block == block, ContinuousClock.now < deadline {
                try? await Task.sleep(for: .milliseconds(16))
            }
            guard currentTarget.block != block else { return }
            do {
                try await host.closePane(block, in: session, undoable: true)
                if canUndo {
                    UndoCloseStore.shared.record(hostID: host.id, kind: .pane, label: paneLabel)
                }
            } catch {
                Toasts.shared.fail("Can't Close the Pane", error)
            }
        }
    }

    /// Opens a new tab in the session, and goes to it: a project's in its
    /// folder, checked first (docs/MOD-002-projects.md, New tabs and panes).
    private func newTab() {
        let session = currentTarget.session
        let dir = host.hasProjects ? host.sessions.first { $0.id == session }?.project?.dir : nil
        Task {
            do {
                if let dir, host.listsFolders { try await ProjectFolder.ensure(dir) { try await host.folders($0) } }
                if let b = try await host.newWindow(in: session, cwd: dir) {
                    switchTo(TerminalTarget(host: host.id, session: session, block: b, title: ""), dir: 1)
                }
            } catch let error where ProjectFolder.missing(error) {
                Toasts.shared.fail("Folder Not Found", why: String(localized: "\(dir ?? "") is not on \(host.config.name) any more."))
            } catch {
                Toasts.shared.fail("Can't Open a New Tab", error)
            }
        }
    }

    /// Closes the window, without asking, as its row's Close Tab does, and
    /// goes back to the list.
    private func closeTab() {
        guard let w = window else { return }
        let title = host.title(w)
        let canUndo = host.canUndoClose
        Task {
            do {
                try await host.closeWindow(w.window_id, in: currentTarget.session, undoable: true)
                go(nil)
                if canUndo {
                    UndoCloseStore.shared.record(hostID: host.id, kind: .tab, label: title)
                }
            } catch {
                Toasts.shared.fail("Can't Close the Tab", error)
            }
        }
    }

    /// Whether the terminal reconnects, or holds what was typed, while
    /// its stream is open or opening.
    private var troubled: Bool {
        guard let session, session.state == .connecting || session.state == .live else { return false }
        return session.reconnecting || session.waitingToSend
    }

    @ViewBuilder private var status: some View {
        switch session?.state ?? .connecting {
        case .connecting:
            // A reconnect shows its note above the key bar instead.
            if session?.reconnecting != true { PrismLoading() }
        case .live:
            EmptyView()
        case .exited(let code):
            label(String(localized: "The program exited with code \(code)."))
        case .failed(let why):
            VStack(spacing: 12) {
                label(why)
                HStack {
                    Button("Diagnostics") { diagnostics = true }.buttonStyle(.glass)
                    Button("Retry") { session?.start() }.buttonStyle(.glassProminent).foregroundStyle(Color.page)
                }
            }
        }
    }

    private func label(_ s: String) -> some View {
        Text(s).font(.callout).padding(12).glassEffect(.regular, in: .rect(cornerRadius: 14, style: .continuous))
    }
}

/// The note of a terminal that reconnects, above the key bar, or above the
/// keyboard where the terminal has none: it lets the terminal show, and
/// touches go through it.
private struct Reconnecting: View {
    let waitingToSend: Bool

    var body: some View {
        VStack(spacing: 4) {
            HStack(spacing: 8) {
                ProgressView()
                Text("Reconnecting…")
            }
            if waitingToSend {
                Text("What you type is sent when the connection is back.")
                    .font(.caption)
                    .foregroundStyle(.secondary)
            }
        }
        .font(.callout)
        .multilineTextAlignment(.center)
        .padding(.horizontal, 14)
        .padding(.vertical, 10)
        .glassEffect(.regular, in: .rect(cornerRadius: 14, style: .continuous))
        .padding(.horizontal, 16)
        .accessibilityElement(children: .combine)
        .allowsHitTesting(false)
    }
}

/// What a terminal shows while its stream opens: the app's prism, its
/// beam sweeping through the glass into the fan of colours and drawing
/// back, as the icon holds it still. Reduce Motion shows it lit, still.
private struct PrismLoading: View {
    /// How far the beam's sweep has reached, as a fraction of the icon's
    /// width: under 0 it is all out, over 1 all in.
    @State private var edge: CGFloat = -0.2
    @Environment(\.accessibilityReduceMotion) private var still

    private let size: CGFloat = 80

    var body: some View {
        ZStack {
            // The icon's art layers: the beam and the fan, the glass
            // prism over them, as it draws the light passing through.
            Image("PrismSpectrum").resizable()
                .mask {
                    LinearGradient(stops: [
                        .init(color: .white, location: 0),
                        .init(color: .white, location: max(edge - 0.14, 0)),
                        .init(color: .clear, location: min(max(edge, 0.001), 1)),
                        .init(color: .clear, location: 1),
                    ], startPoint: .leading, endPoint: .trailing)
                }
            Image("PrismBody").resizable().opacity(0.55)
        }
        .frame(width: size, height: size)
        .onAppear {
            guard !still else {
                edge = 1.1
                return
            }
            withAnimation(.easeInOut(duration: 1.5).repeatForever()) { edge = 1.1 }
        }
        .accessibilityLabel("Connecting…")
    }
}

/// The mic: a tap turns it on, and what is said shows as it is spoken,
/// recognised on the phone (Dictation); a tap turns it off and types it
/// into the terminal, unsent, once it spins as its last phrase is. Its
/// first tap asks to download the models, and while they download it shows
/// how far, and a tap asks to stop it. It goes off, typing nothing, as the
/// screen goes or a call comes. It is on while something is said.
///
/// In the key bar it is given again only as what is said, or busy, changes
/// (DictationShown): an input it shows besides those goes in there too.
private struct Mic: View {
    let terminal: () -> TerminalView?
    @Binding var said: Dictation.Said?
    @Binding var busy: Bool
    @Binding var asking: Bool
    @Binding var cloudUnconfigured: Bool
    @Binding var stopping: Bool
    private let dictation = Dictation.shared
    private var on: Bool { said != nil && !busy }

    var body: some View {
        Group {
            if let p = dictation.progress {
                Circle().stroke(.secondary.opacity(0.3), lineWidth: 2.5)
                    .overlay { Circle().trim(from: 0, to: p).stroke(.primary, style: StrokeStyle(lineWidth: 2.5, lineCap: .round)).rotationEffect(.degrees(-90)) }
                    .frame(width: 18, height: 18)
                    .accessibilityLabel("Downloading the Speech Model")
                    .accessibilityValue(p.formatted(.percent.precision(.fractionLength(0))))
                    .accessibilityHint("Tap to stop.")
            } else if busy {
                ProgressView().accessibilityLabel("Recognising")
            } else {
                // On, it is the red dot of a recording.
                Image(systemName: on ? "circle.fill" : "mic")
                    .foregroundStyle(on ? AnyShapeStyle(.red) : AnyShapeStyle(.primary))
                    .accessibilityLabel("Dictate")
                    .accessibilityHint("Tap to speak, and again to type what you said.")
            }
        }
        .frame(width: 36, height: 36)
        .contentShape(.circle)
        .onTapGesture {
            guard !busy else { return }
            if dictation.progress != nil {
                stopping = true
            } else if on {
                busy = true
                Task {
                    await terminal()?.typeDictation()
                    busy = false
                }
            } else if dictation.model.isCloud || dictation.scanned {
                turnOn()
            } else {
                // The scan for the models on disk, quick, ends first: the
                // mic never offers to download one already there.
                Task {
                    _ = await dictation.installedModels()
                    turnOn()
                }
            }
        }
        .accessibilityAddTraits(on ? [.isButton, .isSelected] : .isButton)
    }

    /// Turns the mic on, or asks to download / configure its model first.
    private func turnOn() {
        guard !busy, said == nil, dictation.progress == nil else { return }
        if dictation.model.isCloud {
            if CloudASR.isConfigured(dictation.model) {
                _ = terminal()?.dictate { said = $0 }
            } else {
                cloudUnconfigured = true
            }
            return
        }
        if !dictation.installed.contains(dictation.model) {
            asking = true
        } else {
            _ = terminal()?.dictate { said = $0 }
        }
    }
}

/// What is said while the mic is on, at the bottom, over the key bar and
/// the keyboard, in glass as the screen's notes are: the microphone's
/// level, then what is for good, and in grey the phrase still open; three
/// lines at most, the newest. Being polished, all of it is grey, after a
/// sparkle.
private struct Heard: View {
    let said: Dictation.Said
    let cancel: () -> Void

    var body: some View {
        let settled = said.polishing ? "" : said.settled
        var open = AttributedString(said.text.dropFirst(settled.count))
        open.foregroundColor = .secondary
        let text = Text(AttributedString(settled) + open).font(.callout)
        return HStack(spacing: 10) {
            if said.polishing {
                Image(systemName: "sparkles").foregroundStyle(.secondary).symbolEffect(.pulse).frame(height: 18).accessibilityLabel("Polishing")
            } else {
                Level()
            }
            ViewThatFits(in: .vertical) {
                text
                ScrollView { text }.defaultScrollAnchor(.bottom).scrollIndicators(.hidden)
            }
            .frame(maxWidth: .infinity, maxHeight: 64, alignment: .leading)
            Button(action: cancel) {
                Image(systemName: "xmark")
                    .font(.footnote.weight(.semibold))
                    .foregroundStyle(.secondary)
                    .frame(width: 28, height: 28)
                    .contentShape(.circle)
            }
            .buttonStyle(.plain)
            .accessibilityLabel("Cancel")
        }
        .padding(12)
        .glassEffect(.regular, in: .rect(cornerRadius: 14, style: .continuous))
        .padding([.horizontal, .bottom], 12)
    }
}

/// The microphone's level, as a call's: its last levels in bars, the
/// newest at the right; under Reduce Motion, a waveform that stays still.
private struct Level: View {
    @Environment(\.accessibilityReduceMotion) private var still

    var body: some View {
        let levels = Array(Dictation.shared.levels.suffix(5))
        Group {
            if still {
                Image(systemName: "waveform")
            } else {
                HStack(spacing: 2) {
                    ForEach(levels.indices, id: \.self) { i in
                        Capsule().frame(width: 3, height: 4 + 14 * CGFloat(levels[i]))
                    }
                }
                .animation(.easeOut(duration: 0.1), value: levels)
            }
        }
        .frame(height: 18)
        .accessibilityHidden(true)
    }
}

/// A soft edge at the top of the page: blurred and in the background's
/// color at the top, clear below. Drives the blur alpha alongside UIKit's
/// navigation `transitionCoordinator` so interactive swipe-back and pop
/// transitions fade the blur smoothly instead of snapping off.
private struct TopEdge: UIViewControllerRepresentable {
    let color: UIColor

    func makeUIViewController(context: Context) -> Controller {
        Controller(color: color)
    }

    func updateUIViewController(_ vc: Controller, context: Context) {
        vc.setColor(color)
    }

    final class Controller: UIViewController {
        private let edgeView: EdgeFadeView

        init(color: UIColor) {
            self.edgeView = EdgeFadeView(edge: .top, color: color)
            super.init(nibName: nil, bundle: nil)
        }

        @available(*, unavailable)
        required init?(coder: NSCoder) { fatalError() }

        override func loadView() {
            view = edgeView
        }

        override func viewWillAppear(_ animated: Bool) {
            super.viewWillAppear(animated)
            if let tc = transitionCoordinator {
                edgeView.blurView.alpha = 0
                tc.animate(alongsideTransition: { _ in
                    self.edgeView.blurView.alpha = 1
                }, completion: { ctx in
                    if ctx.isCancelled { self.edgeView.blurView.alpha = 0 }
                })
            } else {
                edgeView.blurView.alpha = 1
            }
        }

        override func viewDidAppear(_ animated: Bool) {
            super.viewDidAppear(animated)
            edgeView.blurView.alpha = 1
        }

        override func viewWillDisappear(_ animated: Bool) {
            super.viewWillDisappear(animated)
            if let tc = transitionCoordinator {
                tc.animate(alongsideTransition: { _ in
                    self.edgeView.blurView.alpha = 0
                }, completion: { ctx in
                    if ctx.isCancelled { self.edgeView.blurView.alpha = 1 }
                })
            } else {
                edgeView.blurView.alpha = 0
            }
        }

        func setColor(_ c: UIColor) {
            edgeView.setColor(c)
        }
    }
}

/// The progress a program reports, as a thin line atop the terminal: its
/// share, or all of it faint while it can't tell, red on an error.
private struct ProgressLine: View {
    let progress: TerminalSession.Progress

    var body: some View {
        GeometryReader { g in
            Rectangle()
                .fill(progress.failed ? Color.red : Color.accentColor)
                .opacity(progress.fraction == nil ? 0.4 : 1)
                .frame(width: g.size.width * (progress.fraction ?? 1))
                .animation(.default, value: progress)
        }
        .frame(height: 2)
        .allowsHitTesting(false)
    }
}

/// What is said while the mic is on: a compact single-row capsule in both the
/// key bar and Composer Mode (`composer`). In Composer Mode, circular 36 pt
/// Cancel and accent Done buttons frame the live waveform and scrolling
/// transcript at the pill's 48 pt resting height. Dictation never sends: Done
/// lands the text in the field.
///
/// In the key bar it is given again only as what is said, or busy, changes
/// (DictationShown): an input it shows besides those goes in there too.
private struct VoiceCapsule: View {
    let said: Dictation.Said?
    @Binding var busy: Bool
    let cancel: () -> Void
    let finish: () -> Void
    var composer = false

    var body: some View {
        let settled = (said?.polishing == true ? "" : said?.settled) ?? ""
        let full = said?.text ?? ""
        let open: AttributedString = {
            var a = AttributedString(full.dropFirst(min(settled.count, full.count)))
            a.foregroundColor = .secondary
            return a
        }()
        if composer {
            let transcript: Text = if said?.polishing == true {
                Text("Polishing…").foregroundStyle(.secondary)
            } else if full.isEmpty {
                Text("Listening…").foregroundStyle(.secondary)
            } else {
                Text(AttributedString(settled) + open)
            }
            HStack(spacing: 8) {
                Button {
                    Haptics.tapped()
                    cancel()
                } label: {
                    Image(systemName: "xmark")
                        .font(.system(size: 15, weight: .semibold))
                        .foregroundStyle(Color.primary)
                        .frame(width: 36, height: 36)
                        .background(Color(uiColor: .tertiarySystemFill), in: Circle())
                        .contentShape(.circle)
                }
                .buttonStyle(.plain)
                .disabled(busy)
                .accessibilityLabel("Cancel")

                HStack(spacing: 6) {
                    if said?.polishing == true {
                        Image(systemName: "sparkles")
                            .foregroundStyle(.secondary)
                            .symbolEffect(.pulse)
                            .frame(height: 18)
                            .accessibilityLabel("Polishing")
                    } else {
                        Level()
                    }
                    ScrollViewReader { proxy in
                        ScrollView(.horizontal) {
                            HStack(spacing: 0) {
                                transcript.font(.system(size: 16)).lineLimit(1)
                                Color.clear.frame(width: 1, height: 1).id("end")
                            }
                        }
                        .scrollIndicators(.hidden)
                        .defaultScrollAnchor(.trailing)
                        .onChange(of: full) { _, _ in
                            proxy.scrollTo("end", anchor: .trailing)
                        }
                    }
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .mask {
                        LinearGradient(stops: [
                            .init(color: .clear, location: 0),
                            .init(color: .black, location: 0.05),
                            .init(color: .black, location: 1),
                        ], startPoint: .leading, endPoint: .trailing)
                    }
                }

                Button {
                    Haptics.tapped()
                    finish()
                } label: {
                    Group {
                        if busy {
                            ProgressView()
                                .tint(Color(uiColor: .systemBackground))
                                .accessibilityLabel("Recognising")
                        } else {
                            Image(systemName: "checkmark")
                                .font(.system(size: 15, weight: .semibold))
                                .foregroundStyle(Color(uiColor: .systemBackground))
                                .accessibilityLabel("Done")
                        }
                    }
                    .frame(width: 36, height: 36)
                    .background(Color.accentColor, in: Circle())
                    .contentShape(.circle)
                }
                .buttonStyle(.plain)
                .disabled(busy)
            }
            .frame(height: 36)
        } else {
            let text = Text(AttributedString(settled) + open).font(.callout)
            HStack(spacing: 8) {
                if said?.polishing == true {
                    Image(systemName: "sparkles").foregroundStyle(.secondary).symbolEffect(.pulse).frame(height: 18).accessibilityLabel("Polishing")
                } else {
                    Level()
                }
                ScrollViewReader { proxy in
                    ScrollView(.horizontal) {
                        HStack(spacing: 0) {
                            text.lineLimit(1)
                            Color.clear.frame(width: 1, height: 1).id("end")
                        }
                    }
                    .scrollIndicators(.hidden)
                    .defaultScrollAnchor(.trailing)
                    .onChange(of: full) { _, _ in
                        proxy.scrollTo("end", anchor: .trailing)
                    }
                }
                .frame(maxWidth: .infinity, alignment: .leading)
                .mask {
                    LinearGradient(stops: [
                        .init(color: .clear, location: 0),
                        .init(color: .black, location: 0.06),
                        .init(color: .black, location: 1),
                    ], startPoint: .leading, endPoint: .trailing)
                }
                Button {
                    Haptics.tapped()
                    cancel()
                } label: {
                    Image(systemName: "xmark")
                        .font(.footnote.weight(.semibold))
                        .foregroundStyle(.secondary)
                        .frame(width: 28, height: 28)
                        .contentShape(.circle)
                }
                .buttonStyle(.plain)
                .accessibilityLabel("Cancel")
                Button {
                    Haptics.tapped()
                    finish()
                } label: {
                    Group {
                        if busy {
                            ProgressView().accessibilityLabel("Recognising")
                        } else {
                            Image(systemName: "circle.fill")
                                .foregroundStyle(.red)
                                .accessibilityLabel("Finish Dictation")
                        }
                    }
                    .frame(width: 34, height: 34)
                    .contentShape(.circle)
                }
                .buttonStyle(.plain)
                .disabled(busy)
            }
            .padding(.leading, 12)
            .padding(.trailing, 6)
        }
    }
}

/// Its content, made in a body of its own: what the content reads of an
/// observed model, as the host's titles, draws this view again, not the one
/// that holds it.
private struct OwnBody<Content: View>: View {
    @ViewBuilder let content: () -> Content

    var body: some View { content() }
}

/// Updates the current terminal view's VoiceOver label, posts edge-triggered
/// takeover announcements, and expires all panes of the window at 60 s in its
/// own body so OSC title or `lastCliInputAt` changes do not redraw `TerminalScreen`.
private struct TerminalAgentAccessibility: ViewModifier {
    let host: Host
    let target: TerminalTarget
    let session: TerminalSession?
    let paneBlocks: [String]

    func body(content: Content) -> some View {
        let title = TerminalScreen.windowTitle(host: host, target: target).asText
        let active = host.agentState(for: target.block) != nil
        let label = AgentHighlight.accessibilityLabel(for: title, active: active)
        content
            .onChange(of: label, initial: true) { _, next in
                session?.accessibilityTitle = next
            }
            .onChange(of: session.map(ObjectIdentifier.init), initial: true) { _, _ in
                session?.accessibilityTitle = label
            }
            .modifier(AgentVoiceOverModifier(host: host, block: target.block, extraBlocks: paneBlocks, title: title))
    }
}

/// The screen's navigation title, read in the modifier's own body.
/// Fits a single child tightly to its natural width when it fits within
/// `maxWidth`, and clamps the proposal to `maxWidth` when it is wider so
/// `Text` truncates cleanly with an ellipsis instead of clipping.
private struct ClampedFittingWidth: Layout {
    let maxWidth: CGFloat?

    func sizeThatFits(proposal: ProposedViewSize, subviews: Subviews, cache: inout ()) -> CGSize {
        guard let child = subviews.first else { return .zero }
        let limit = [proposal.width, maxWidth].compactMap { $0 }.min()
        let ideal = child.sizeThatFits(.unspecified)
        let idealW = ceil(ideal.width)
        if let limit, idealW > limit {
            return child.sizeThatFits(ProposedViewSize(width: limit, height: proposal.height))
        }
        return CGSize(width: idealW, height: ideal.height)
    }

    func placeSubviews(in bounds: CGRect, proposal: ProposedViewSize, subviews: Subviews, cache: inout ()) {
        guard let child = subviews.first else { return }
        child.place(at: bounds.origin, proposal: ProposedViewSize(bounds.size))
    }
}

private struct ScreenTitle: ViewModifier {
    let host: Host
    let target: TerminalTarget

    func body(content: Content) -> some View {
        content.navigationTitle(TerminalScreen.windowTitle(host: host, target: target).asText)
    }
}

/// The pane's gallery, titled as the screen, the title read in the
/// modifier's own body.
private struct TitledGalleryCover: ViewModifier {
    let session: TerminalSession?
    let host: Host
    let target: TerminalTarget

    func body(content: Content) -> some View {
        content.galleryCover(session, title: TerminalScreen.windowTitle(host: host, target: target))
    }
}

private struct TerminalRepresentable: UIViewRepresentable {
    let session: TerminalSession
    let newTab: () -> Void
    let closeTab: () -> Void
    let newSplit: () -> Void
    let mic: Mic
    let voice: VoiceCapsule
    let dictating: Bool
    let composerMode: Bool
    let snaps: Bool
    /// How far the pane bar reaches over the terminal, for the cursor to
    /// stay above it; 0 when the bar is away.
    let paneInset: CGFloat
    /// Horizontal offset applied to `KeyBar` so `[KeyBar + PaneBar]` centers cleanly.
    let keyBarShift: CGFloat
    /// Extra trailing width reserved beside ComposerBar for an inline PaneBar.
    let composerTrailingReserve: CGFloat
    /// Whether the vertical trailing PaneBar rail is visible along the right edge.
    let paneRailVisible: Bool
    /// Hides the bottom KeyBar on unfocused tiled panes (unfolded iPhone Duo).
    var hideKeyBar = false
    /// Whether this terminal sits inside a rounded iPad/Duo tiled pane card.
    var inTiledCard = false
    /// Whether an external `ComposerBar` rides above the docked keyboard on iPad,
    /// so `TerminalView` slides its content clear of both keyboard and compose bar
    /// without resizing any tiled panel.
    var usesExternalComposer = false
    /// Whether the terminal shows: one kept off the page draws nothing.
    let onPage: Bool
    /// Whether it is the pane shown, the one that takes touches.
    let current: Bool
    /// Share transfer staged by GoRexShare ready to deliver into this terminal.
    var pendingShare: ShareIntake.Pending? = nil
    /// Called once files have been copied out of the App Group transfer directory.
    var onDeliverShare: ((UUID) -> Void)? = nil
    /// Reports the compose bar's live height + gap so PaneBar sits above it.
    let onComposerHeight: (CGFloat) -> Void
    /// Reports this pane's live `TerminalView` when it is the current pane.
    var onCurrentTerminal: ((TerminalView) -> Void)? = nil
    /// Press-and-hold on the compose bar starts dictation and converts to text on release.
    let onHoldVoiceStart: (_ stillHolding: @escaping () -> Bool) -> Void
    let onHoldVoiceFinish: () -> Void
    let onHoldVoiceCancel: () -> Void
    /// Follows a two-finger drag between panes: its state, and how far and
    /// how fast the fingers went.
    let onPaneDrag: (UIGestureRecognizer.State, CGPoint, CGPoint) -> Void
    /// Whether a drag may switch now: no other switch under way, no
    /// selection, no full-screen program with the mouse, no pinch.
    let canSwipe: () -> Bool

    final class Coordinator {
        let mic: UIHostingController<Mic>
        let voice: UIHostingController<VoiceCapsule>
        /// What the two were last given to show. Each update of the screen,
        /// as a frame of a two-finger drag, makes them again; given again
        /// only on a change, they do not lay out for nothing. Tracking the
        /// terminal's identity ensures closures stay bound to the live pane.
        var shown: ChangeGate<DictationHostState>
        var lastDeliveredShareID: UUID?
        weak var lastReportedTerminal: TerminalView?

        init(mic: UIHostingController<Mic>, voice: UIHostingController<VoiceCapsule>, shown: DictationHostState) {
            self.mic = mic
            self.voice = voice
            self.shown = ChangeGate(shown)
        }
    }

    /// The mic and the voice capsule in the key bar.
    func makeCoordinator() -> Coordinator {
        let m = UIHostingController(rootView: mic)
        m.safeAreaRegions = []
        m.view.backgroundColor = .clear
        let v = UIHostingController(rootView: voice)
        v.safeAreaRegions = []
        v.view.backgroundColor = .clear
        return Coordinator(mic: m, voice: v, shown: DictationHostState(said: voice.said, busy: voice.busy, composerMode: composerMode, terminalID: nil))
    }

    /// The view lands without the keyboard, and on a phone with its key
    /// bar: a tap gives it the keyboard, as one does in the terminal.
    func makeUIView(context: Context) -> TerminalHost {
        let host = TerminalHost(TerminalView(session: session), inlineComposer: composerMode)
        for (sub, container) in [(context.coordinator.mic.view!, host.micTarget),
                                 (context.coordinator.voice.view!, host.voiceTarget)] {
            sub.frame = container.bounds
            sub.autoresizingMask = [.flexibleWidth, .flexibleHeight]
            container.addSubview(sub)
        }
        updateUIView(host, context: context)
        return host
    }

    func updateUIView(_ v: TerminalHost, context: Context) {
        v.snaps = snaps
        v.inTiledCard = inTiledCard
        v.setComposerMode(composerMode)
        for (sub, container) in [(context.coordinator.mic.view!, v.micTarget),
                                 (context.coordinator.voice.view!, v.voiceTarget)] where sub.superview !== container {
            sub.frame = container.bounds
            sub.autoresizingMask = [.flexibleWidth, .flexibleHeight]
            container.addSubview(sub)
        }
        v.terminal.newTab = newTab
        v.terminal.closeTab = closeTab
        v.terminal.newSplit = newSplit
        v.terminal.paneInset = paneInset
        v.aboveBar = paneInset
        v.terminal.bar.rowShift = keyBarShift
        v.composerTrailingReserve = composerTrailingReserve
        v.paneRailVisible = paneRailVisible
        v.terminal.hideBar = hideKeyBar
        v.terminal.usesExternalComposer = usesExternalComposer
        v.terminal.onPage = onPage
        v.accessibilityElementsHidden = !current
        v.terminal.isAccessibilityElement = current
        // A pane switched away from gives up the keyboard itself: left to
        // the hit testing turned off, UIKit would give it back as the pane
        // comes back, and a switch never shows the keyboard. With a
        // hardware keyboard, which shows none, the pane switched to takes
        // the keys at once.
        let arrived = current && !v.current
        v.current = current
        if !current, v.hasOwnKeyboard { _ = v.terminal.resignFirstResponder() }
        if arrived, GCKeyboard.coalesced != nil { _ = v.terminal.becomeFirstResponder() }
        if current, context.coordinator.lastReportedTerminal !== v.terminal {
            context.coordinator.lastReportedTerminal = v.terminal
            let term = v.terminal
            let report = onCurrentTerminal
            Task { @MainActor in report?(term) }
        } else if !current {
            context.coordinator.lastReportedTerminal = nil
        }
        v.onComposerHeight = onComposerHeight
        v.onHoldVoiceStart = onHoldVoiceStart
        v.onHoldVoiceFinish = onHoldVoiceFinish
        v.onHoldVoiceCancel = onHoldVoiceCancel
        if arrived {
            let inset = v.currentComposerInset
            Task { @MainActor in onComposerHeight(inset) }
        }
        v.onPaneDrag = onPaneDrag
        v.canSwipe = canSwipe
        v.setBottomEdgeColor(UIColor(cgColor: (session.background ?? .black).cgColor))
        if context.coordinator.shown.update(DictationHostState(said: voice.said, busy: voice.busy, composerMode: composerMode, terminalID: ObjectIdentifier(v.terminal))) {
            context.coordinator.mic.rootView = mic
            context.coordinator.voice.rootView = voice
        }
        v.setVoice(active: dictating)
        if current, let pending = pendingShare, context.coordinator.lastDeliveredShareID != pending.id {
            context.coordinator.lastDeliveredShareID = pending.id
            let files = ShareIntake.shared.resolvedFiles(for: pending)
            let autoSend = pending.manifest.mode == .send
            let id = pending.id
            let finish = onDeliverShare
            v.deliverShare(files: files, text: pending.manifest.text, autoSend: autoSend) {
                finish?(id)
            }
        }
    }

    static func dismantleUIView(_ v: TerminalHost, coordinator: Coordinator) { v.terminal.close() }
}

/// Transparent passthrough host that pins a single `ComposerBar` below all
/// tiled pane cards on regular-width screens (iPad, unfolded Duo, landscape iPhone)
/// while still tracking `keyboardLayoutGuide` when a soft keyboard rises.
private final class ExternalComposerHost: UIView {
    let composer: ComposerBar
    private var trailingConstraint: NSLayoutConstraint!
    private var bottomConstraint: NSLayoutConstraint!

    var trailingReserve: CGFloat = 0 {
        didSet {
            guard trailingReserve != oldValue else { return }
            trailingConstraint.constant = -(IPadPaneTile.outerPadding + trailingReserve)
        }
    }

    var bottomOffset: CGFloat = IPadPaneTile.externalComposerBottomGap {
        didSet {
            guard bottomOffset != oldValue else { return }
            updateBottomGap()
        }
    }

    init(terminal: TerminalView?, bottomOffset: CGFloat, trailingReserve: CGFloat) {
        composer = ComposerBar(terminal: nil)
        self.bottomOffset = bottomOffset
        self.trailingReserve = trailingReserve
        super.init(frame: .zero)
        composer.attach(to: terminal)
        backgroundColor = .clear
        composer.translatesAutoresizingMaskIntoConstraints = false
        addSubview(composer)
        trailingConstraint = composer.trailingAnchor.constraint(
            equalTo: trailingAnchor,
            constant: -(IPadPaneTile.outerPadding + trailingReserve)
        )
        bottomConstraint = composer.bottomAnchor.constraint(
            equalTo: keyboardLayoutGuide.topAnchor,
            constant: -bottomOffset
        )
        NSLayoutConstraint.activate([
            composer.leadingAnchor.constraint(equalTo: leadingAnchor, constant: IPadPaneTile.outerPadding),
            trailingConstraint,
            bottomConstraint,
        ])
        NotificationCenter.default.addObserver(
            self,
            selector: #selector(keyboardFrameChanged(_:)),
            name: UIResponder.keyboardWillChangeFrameNotification,
            object: nil
        )
        NotificationCenter.default.addObserver(
            self,
            selector: #selector(keyboardFrameChanged(_:)),
            name: UIResponder.keyboardDidChangeFrameNotification,
            object: nil
        )
    }

    required init?(coder: NSCoder) { fatalError() }

    @objc private func keyboardFrameChanged(_ note: Notification) {
        // Defer one turn so UIKit finishes updating `keyboardLayoutGuide.layoutFrame`
        // for both fullscreen and windowed iPadOS scenes, then update the gap purely in UIKit.
        DispatchQueue.main.async { [weak self] in
            guard let self else { return }
            self.setNeedsLayout()
            self.layoutIfNeeded()
            self.updateBottomGap()
        }
    }

    func updateBottomGap() {
        guard bounds.height > 0 else { return }
        let guideLift = max(0, bounds.height - keyboardLayoutGuide.layoutFrame.minY)
        let targetGap = guideLift > 0.5 ? ComposerBar.gap : bottomOffset
        if abs(bottomConstraint.constant + targetGap) > 0.5 {
            bottomConstraint.constant = -targetGap
            layoutIfNeeded()
        }
    }

    override func layoutSubviews() {
        super.layoutSubviews()
        guard bounds.height > 0, composer.bounds.height > 0 else { return }
        updateBottomGap()
    }

    override func point(inside point: CGPoint, with event: UIEvent?) -> Bool {
        composer.frame.contains(point)
    }
}

private struct ExternalComposerRepresentable: UIViewRepresentable {
    let terminal: TerminalView?
    let placeholderKey: String
    let mic: Mic
    let voice: VoiceCapsule
    let dictating: Bool
    let bottomOffset: CGFloat
    let trailingReserve: CGFloat
    let onClose: () -> Void
    let onComposerHeight: (CGFloat) -> Void
    let onHoldVoiceStart: (_ stillHolding: @escaping () -> Bool) -> Void
    let onHoldVoiceFinish: () -> Void
    let onHoldVoiceCancel: () -> Void

    final class Coordinator {
        let mic: UIHostingController<Mic>
        let voice: UIHostingController<VoiceCapsule>
        var shown: ChangeGate<DictationHostState>
        var lastPlaceholderKey = ""

        init(mic: UIHostingController<Mic>, voice: UIHostingController<VoiceCapsule>, shown: DictationHostState) {
            self.mic = mic
            self.voice = voice
            self.shown = ChangeGate(shown)
        }
    }

    func makeCoordinator() -> Coordinator {
        let m = UIHostingController(rootView: mic)
        m.safeAreaRegions = []
        m.view.backgroundColor = .clear
        let v = UIHostingController(rootView: voice)
        v.safeAreaRegions = []
        v.view.backgroundColor = .clear
        return Coordinator(
            mic: m,
            voice: v,
            shown: DictationHostState(
                said: voice.said,
                busy: voice.busy,
                composerMode: true,
                terminalID: terminal.map(ObjectIdentifier.init)
            )
        )
    }

    func makeUIView(context: Context) -> ExternalComposerHost {
        let host = ExternalComposerHost(
            terminal: terminal,
            bottomOffset: bottomOffset,
            trailingReserve: trailingReserve
        )
        for (sub, container) in [(context.coordinator.mic.view!, host.composer.micHolder),
                                 (context.coordinator.voice.view!, host.composer.voiceHolder)] {
            sub.frame = container.bounds
            sub.autoresizingMask = [.flexibleWidth, .flexibleHeight]
            container.addSubview(sub)
        }
        host.composer.attach(to: terminal)
        updateUIView(host, context: context)
        let report = onComposerHeight
        Task { @MainActor in report(ComposerBar.baseHeight) }
        return host
    }

    func updateUIView(_ host: ExternalComposerHost, context: Context) {
        host.bottomOffset = bottomOffset
        host.trailingReserve = trailingReserve
        host.composer.attach(to: terminal)
        if context.coordinator.lastPlaceholderKey != placeholderKey {
            context.coordinator.lastPlaceholderKey = placeholderKey
            host.composer.updatePlaceholder()
        }
        host.composer.onClose = onClose
        host.composer.onHeightChange = { [weak host, weak terminal] h in
            host?.updateBottomGap()
            terminal?.externalComposerExtra = h + ComposerBar.gap
            let report = onComposerHeight
            Task { @MainActor in report(h) }
        }
        host.composer.onHoldVoiceStart = onHoldVoiceStart
        host.composer.onHoldVoiceFinish = onHoldVoiceFinish
        host.composer.onHoldVoiceCancel = onHoldVoiceCancel
        if context.coordinator.shown.update(DictationHostState(
            said: voice.said,
            busy: voice.busy,
            composerMode: true,
            terminalID: terminal.map(ObjectIdentifier.init)
        )) {
            context.coordinator.mic.rootView = mic
            context.coordinator.voice.rootView = voice
        }
        host.composer.setVoice(active: dictating)
    }

    static func dismantleUIView(_ host: ExternalComposerHost, coordinator: Coordinator) {
        host.composer.attach(to: nil)
    }
}

extension View {
    /// Asks before a tap stops the speech model's download.
    func stopsDownload(_ asking: Binding<Bool>) -> some View {
        alert("Stop Downloading the Speech Model?", isPresented: asking) {
            Button("Stop Downloading", role: .destructive) { Dictation.shared.cancel() }
            Button("Keep Downloading", role: .cancel) {}
        }
    }
}

private struct IPadWindowMenu: View, Equatable {
    let model: IPadWindowMenuModel
    let gallery: PaneGallery?
    let onNewTab: () -> Void
    let onRenameTab: () -> Void
    let onMoveTab: (String) -> Void
    let onCloseTab: () -> Void
    let onOpenSettings: (() -> Void)?
    let onRenameSession: () -> Void
    let onCloseSession: () -> Void

    static func == (lhs: Self, rhs: Self) -> Bool {
        lhs.model == rhs.model && lhs.gallery === rhs.gallery
    }

    var body: some View {
        Menu {
            if let g = gallery { GalleryMenuItem(gallery: g) }
            Button("New Tab", systemImage: "plus", action: onNewTab)
            if model.hasWindow {
                Button("Rename Tab", systemImage: "pencil", action: onRenameTab)
                if !model.moveTargets.isEmpty {
                    Menu("Move Tab", systemImage: "arrow.left.arrow.right") {
                        ForEach(model.moveTargets) { t in
                            Button {
                                onMoveTab(t.id)
                            } label: {
                                if t.id == model.currentSessionID {
                                    Label(t.label, systemImage: "checkmark")
                                } else {
                                    Text(t.label)
                                }
                            }
                            .disabled(t.id == model.currentSessionID)
                        }
                        Divider()
                        Button("No Project") {
                            onMoveTab("")
                        }
                        .disabled(!model.inProject)
                    }
                }
                Button("Close Tab", systemImage: "xmark", action: onCloseTab)
            }
            if model.hasSettings, let onOpenSettings {
                Divider()
                Button("Settings", systemImage: "gear", action: onOpenSettings)
            }
            if model.hasSessionActions {
                Divider()
                Button("Rename Session", systemImage: "pencil", action: onRenameSession)
                Button("Close Session", systemImage: "trash", role: .destructive, action: onCloseSession)
            }
        } label: {
            Image(systemName: "ellipsis")
                .font(.system(size: 16, weight: .medium))
                .foregroundStyle(.primary)
                .frame(width: 44, height: 44)
                .contentShape(.circle)
                .glassEffect(.regular.interactive(), in: .circle)
        }
        .buttonStyle(.plain)
        .accessibilityLabel("More")
        .accessibilityIdentifier("ipad-window-menu")
    }
}

/// Equatable wrapper for the per-pane top-right `⋯` menu so terminal ticks do not
/// rebuild or dismiss the open pane menu.
private struct TiledPaneMenu: View, Equatable {
    let block: String
    let zoomed: Bool
    let canZoom: Bool
    let canClose: Bool
    let moveTargets: [IPadWindowMenuModel.MoveTarget]
    let currentSessionID: String
    let inProject: Bool
    let onSplitRight: () -> Void
    let onSplitDown: () -> Void
    let onMoveToProject: (String) -> Void
    let onToggleZoom: () -> Void
    let onClose: () -> Void

    static func == (lhs: Self, rhs: Self) -> Bool {
        lhs.block == rhs.block
            && lhs.zoomed == rhs.zoomed
            && lhs.canZoom == rhs.canZoom
            && lhs.canClose == rhs.canClose
            && lhs.moveTargets == rhs.moveTargets
            && lhs.currentSessionID == rhs.currentSessionID
            && lhs.inProject == rhs.inProject
    }

    var body: some View {
        Menu {
            Button("Split Right", systemImage: "rectangle.split.2x1", action: onSplitRight)
            Button("Split Down", systemImage: "rectangle.split.1x2", action: onSplitDown)
            if !moveTargets.isEmpty {
                Divider()
                Menu("Move to Project", systemImage: "folder") {
                    ForEach(moveTargets) { t in
                        Button {
                            onMoveToProject(t.id)
                        } label: {
                            if t.id == currentSessionID {
                                Label(t.label, systemImage: "checkmark")
                            } else {
                                Text(t.label)
                            }
                        }
                        .disabled(t.id == currentSessionID)
                    }
                    Divider()
                    Button("No Project") {
                        onMoveToProject("")
                    }
                    .disabled(!inProject)
                }
            }
            if canZoom {
                Divider()
                Button(
                    zoomed ? "Unzoom Pane" : "Zoom Pane",
                    systemImage: zoomed ? "arrow.down.right.and.arrow.up.left" : "arrow.up.left.and.arrow.down.right",
                    action: onToggleZoom
                )
            }
            if canClose {
                Divider()
                Button("Close Pane", systemImage: "xmark", role: .destructive, action: onClose)
            }
        } label: {
            Image(systemName: "ellipsis")
                .font(.system(size: 13, weight: .semibold))
                .foregroundStyle(.secondary)
                .frame(width: 28, height: 28)
                .contentShape(.circle)
                .glassEffect(.regular.interactive(), in: .circle)
        }
        .buttonStyle(.plain)
        .accessibilityLabel("Pane Actions")
        .accessibilityIdentifier("ipad-pane-menu-\(block)")
    }
}
