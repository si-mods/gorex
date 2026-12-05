import SwiftUI

/// Safari-style iPad vertical sidebar supporting expanded (252 pt) and compact icon rail (64 pt) states.
struct IPadVerticalSidebar<SpacePickerContent: View>: View {
    let mode: IPadSidebarMode
    var headerTopInset: CGFloat = 0
    var headerLeadingInset: CGFloat = 12
    var railHeaderTopInset: CGFloat? = nil
    var showRailSidebarToggle: Bool = true
    var footerBottomInset: CGFloat = 10
    let hosts: [Host]
    let currentSpace: String
    let spaces: [String]
    let hasSpaces: Bool
    @Binding var inbox: Bool
    @Binding var query: String
    @Binding var searching: Bool
    @Binding var collapsed: Set<String>
    @Binding var expanded: Set<String>
    let current: TerminalTarget?
    let zoom: Namespace.ID
    let places: Namespace.ID
    let onSelect: (TerminalTarget) -> Void
    let onClose: (ClosedTabOutcome, TerminalTarget?) -> Void
    let onHide: () -> Void
    let onToggleCompact: () -> Void
    let onOpenSettings: () -> Void
    let onAddHost: () -> Void
    let onNewProject: (Host) -> Void
    let onExitDemo: () -> Void
    @ViewBuilder let spacePicker: () -> SpacePickerContent

    @Environment(HostStore.self) private var store
    @Environment(SpaceBook.self) private var book
    @Environment(\.colorScheme) private var colorScheme
    @Environment(\.accessibilityReduceMotion) private var reduceMotion

    private struct LauncherConfigTarget: Identifiable {
        let host: Host
        let session: Host.Session
        var id: String { "\(host.id.uuidString)|\(session.id)" }
    }

    @FocusState private var searchFocused: Bool
    @State private var opening: Set<String> = []
    @State private var renamingTab: (host: Host, session: String, window: String, title: String)?
    @State private var closingTab: (host: Host, session: Host.Session, window: SessionView.Window, title: String)?
    @State private var renameText = ""
    @State private var openSwipeRowID: String?
    @State private var configuringLaunchers: LauncherConfigTarget?
    @State private var focusedGroupKey: String?

    private static var headerButtonSize: CGFloat { 44 }
    private static var buttonSize: CGFloat { IPadSidebarMetrics.footerButtonSize }
    private static var panelInset: CGFloat { IPadSidebarMetrics.panelInset }

    var body: some View {
        ZStack(alignment: .trailing) {
            Group {
                if mode == .rail {
                    railContent
                } else {
                    expandedContent
                }
            }
            .frame(maxWidth: .infinity, maxHeight: .infinity)
            .ignoresSafeArea([.container, .keyboard], edges: [.top, .bottom])
            .background { sidebarBackground }

            // Whisper-soft hairline so the unified sidebar and pane canvas feel continuous.
            Rectangle()
                .fill(Color.primary.opacity(colorScheme == .dark ? 0.07 : 0.06))
                .frame(width: 0.5)
                .ignoresSafeArea()
        }
        .alert("Rename Tab", isPresented: Binding { renamingTab != nil } set: { if !$0 { renamingTab = nil } }, presenting: renamingTab) { r in
            TextField(r.title, text: $renameText)
            Button("Cancel", role: .cancel) {}
            Button("Save") {
                let h = r.host
                let s = r.session
                let w = r.window
                let next = renameText
                Task {
                    do { try await h.renameWindow(w, in: s, to: next) } catch {
                        Toasts.shared.fail("Can't Rename the Tab", error)
                    }
                }
            }
        }
        .confirmationDialog("Close Tab", isPresented: Binding { closingTab != nil } set: { if !$0 { closingTab = nil } }, presenting: closingTab) { target in
            Button("Close Tab", role: .destructive) {
                closeTab(host: target.host, session: target.session, window: target.window, title: target.title)
            }
        } message: { target in
            Text("Close \"\(target.title)\"?")
        }
        .sheet(item: $configuringLaunchers) { target in
            ProjectLaunchersSheet(host: target.host, sessionID: target.session.id, projectName: target.session.label) { why in
                Toasts.shared.fail("Can't Update Quick Launchers", why: why)
            }
            .sheetToastHost()
        }
        .onChange(of: current) { _, _ in
            if focusedGroupKey != nil {
                withAnimation(reduceMotion ? nil : .snappy) {
                    focusedGroupKey = nil
                }
            }
        }
    }

    private var sidebarBackground: some View {
        ZStack {
            (ScreenStyle.shared.background ?? Color.page)
            if ScreenStyle.shared.background != nil {
                (colorScheme == .light ? Color.black.opacity(0.055) : Color.white.opacity(0.045))
            }
        }
        .ignoresSafeArea()
    }

    // MARK: - Expanded Sidebar (252 pt)

    private var expandedContent: some View {
        ZStack(alignment: .bottom) {
            VStack(spacing: 0) {
                expandedHeader
                if searching || !query.isEmpty {
                    searchField
                        .padding(.horizontal, IPadSidebarMetrics.outerInset)
                        .padding(.bottom, 8)
                        .transition(.opacity.combined(with: .move(edge: .top)))
                }
                if store.demo != nil {
                    compactDemoBanner
                        .padding(.horizontal, IPadSidebarMetrics.outerInset)
                        .padding(.bottom, 6)
                }
                expandedBody
            }
            expandedFooter
        }
        .onChange(of: searching) { _, active in
            if active { searchFocused = true }
        }
    }

    private var expandedHeader: some View {
        let localLeading = IPadSidebarMetrics.headerLeading(headerLeadingInset: headerLeadingInset)
        let contentLeading = IPadSidebarMetrics.headerContentLeadingPadding(headerLeadingInset: headerLeadingInset)
        return HStack(spacing: localLeading > IPadSidebarMetrics.outerInset ? 6 : 8) {
            if inbox {
                inboxHeaderTitle
                    .padding(.leading, contentLeading)
            } else if hasSpaces {
                spacePicker()
                    .padding(.leading, contentLeading)
            }

            Spacer(minLength: 4)

            glassCircleButton(systemImage: "sidebar.left", label: String(localized: "Hide Sidebar"), size: Self.headerButtonSize, action: onHide)
                .accessibilityIdentifier("ipad-sidebar-hide")
        }
        .frame(minHeight: Self.headerButtonSize)
        .padding(.leading, localLeading)
        .padding(.trailing, IPadSidebarMetrics.outerInset)
        .padding(.top, max(8, headerTopInset - Self.panelInset))
        .padding(.bottom, 8)
    }

    private var inboxHeaderTitle: some View {
        let summary = Inbox.summary(store.hosts.flatMap { $0.inbox(matching: query) })
        return HStack(spacing: 8) {
            Text("Needs You")
                .font(.title3.bold())
                .lineLimit(1)
                .minimumScaleFactor(0.8)
            if let text = Inbox.badgeText(summary.attentionCount) {
                Text(text)
                    .font(.caption.weight(.bold))
                    .monospacedDigit()
                    .foregroundStyle(summary.hasError ? Color.white : Color.black)
                    .padding(.horizontal, 7)
                    .padding(.vertical, 2)
                    .background(summary.hasError ? Color.red : Color.attention, in: Capsule())
                    .fixedSize()
            }
        }
    }

    private var searchField: some View {
        HStack(spacing: 6) {
            Image(systemName: "magnifyingglass")
                .font(.footnote.weight(.medium))
                .foregroundStyle(.secondary)
            TextField("Search tabs", text: $query)
                .font(.subheadline)
                .textInputAutocapitalization(.never)
                .autocorrectionDisabled()
                .focused($searchFocused)
            if !query.isEmpty {
                Button {
                    query = ""
                } label: {
                    Image(systemName: "xmark.circle.fill")
                        .font(.footnote)
                        .foregroundStyle(.secondary)
                }
                .buttonStyle(.plain)
            }
        }
        .padding(.horizontal, IPadSidebarMetrics.rowInnerPadding)
        .padding(.vertical, 7)
        .background(.fill.tertiary, in: Capsule())
    }

    private var compactDemoBanner: some View {
        HStack(spacing: 8) {
            Image(systemName: "sparkles")
                .font(.caption.weight(.semibold))
                .foregroundStyle(.secondary)
            Text("Demo Mode")
                .font(.caption.weight(.semibold))
                .foregroundStyle(.secondary)
            Spacer(minLength: 4)
            Button("Exit Demo", action: onExitDemo)
                .font(.caption.weight(.semibold))
                .buttonStyle(.plain)
                .foregroundStyle(Color.accentColor)
        }
        .padding(.horizontal, IPadSidebarMetrics.rowInnerPadding)
        .padding(.vertical, 7)
        .background(.fill.quaternary, in: Capsule())
    }

    @ViewBuilder private var expandedBody: some View {
        let bottomClearance = IPadSidebarMetrics.scrollBottomPadding(footerBottomInset: footerBottomInset)
        if store.hosts.isEmpty {
            ScrollView {
                NoHostsView(zoom: zoom, tryDemo: { store.enterDemo() }, addHost: onAddHost)
                    .padding(.top, 12)
                    .padding(.bottom, bottomClearance)
                    .containerRelativeFrame(.vertical, alignment: .center)
            }
            .scrollIndicators(.hidden)
            .frame(maxWidth: .infinity, maxHeight: .infinity)
        } else if inbox {
            ScrollView {
                LazyVStack(alignment: .leading, spacing: 20) {
                    StatusInbox(
                        query: query,
                        collapsed: $collapsed,
                        places: places,
                        style: .sidebar,
                        current: current,
                        showHeader: false,
                        sectionHeaderInset: IPadSidebarMetrics.rowInnerPadding,
                        open: onSelect
                    )
                }
                .padding(.horizontal, IPadSidebarMetrics.outerInset)
                .padding(.top, 8)
                .padding(.bottom, bottomClearance)
            }
            .scrollEdgeEffectStyle(.soft, for: .all)
        } else {
            ScrollView {
                LazyVStack(alignment: .leading, spacing: 14) {
                    ForEach(hosts) { host in
                        expandedHostSection(host)
                    }
                }
                .animation(reduceMotion ? nil : .snappy, value: query)
                .padding(.horizontal, IPadSidebarMetrics.outerInset)
                .padding(.top, 4)
                .padding(.bottom, bottomClearance)
            }
            .scrollEdgeEffectStyle(.soft, for: .all)
        }
    }

    @ViewBuilder private func expandedHostSection(_ host: Host) -> some View {
        let hostKey = host.id.uuidString
        let isCollapsed = collapsed.contains(hostKey)
        VStack(alignment: .leading, spacing: 4) {
            // Minimal host header row
            HStack(spacing: 6) {
                Button {
                    withAnimation(reduceMotion ? nil : .snappy) {
                        if isCollapsed { collapsed.remove(hostKey) } else { collapsed.insert(hostKey) }
                    }
                } label: {
                    HStack(spacing: 6) {
                        Image(systemName: host.config.icon ?? "desktopcomputer")
                            .font(.caption.weight(.semibold))
                            .foregroundStyle(host.status == .online ? Color.primary.opacity(0.75) : Color.secondary)
                            .frame(width: IPadSidebarMetrics.hostIconWidth)
                        Text(verbatim: host.config.name)
                            .font(.subheadline.weight(.semibold))
                            .foregroundStyle(host.status == .online ? Color.primary : Color.secondary)
                            .lineLimit(1)
                        if host.status != .online {
                            Circle()
                                .fill(Color.secondary.opacity(0.6))
                                .frame(width: 5, height: 5)
                        }
                    }
                    .contentShape(.rect)
                }
                .buttonStyle(.plain)

                Spacer(minLength: 4)

                if host.status == .online && host.hasProjects {
                    Button { onNewProject(host) } label: {
                        Image(systemName: "folder.badge.plus")
                            .font(.caption.weight(.medium))
                            .foregroundStyle(.secondary)
                            .frame(width: IPadSidebarMetrics.trailingActionSize, height: IPadSidebarMetrics.trailingActionSize)
                            .contentShape(.circle)
                    }
                    .buttonStyle(.plain)
                    .hoverEffect(.highlight)
                    .accessibilityLabel("New Project")
                    .matchedTransitionSource(id: ZoomSource.newProject(host.id), in: zoom)
                }
            }
            .padding(.horizontal, IPadSidebarMetrics.rowInnerPadding)
            .padding(.top, 4)

            if !isCollapsed {
                if host.status == .online {
                    if host.hasProjects {
                        expandedProjects(for: host)
                    } else {
                        expandedSessions(for: host)
                    }
                } else {
                    HStack(spacing: 6) {
                        Image(systemName: "wifi.slash")
                            .font(.caption)
                            .foregroundStyle(.secondary)
                        Text(host.status == .connecting ? "Connecting…" : "Offline")
                            .font(.caption)
                            .foregroundStyle(.secondary)
                    }
                    .padding(.horizontal, IPadSidebarMetrics.rowInnerPadding)
                    .padding(.vertical, 6)
                }
            }
        }
    }

    @ViewBuilder private func expandedProjects(for host: Host) -> some View {
        let hostKey = host.id.uuidString
        let mine = host.sessions.filter { s in
            s.project.map { book.space($0.space, on: hostKey) == currentSpace } ?? false
        }.filter { matches(session: $0, on: host) }
        let (recent, older) = ProjectOrder.split(mine, used: { $0.project?.used }, name: \.label)
        let loose = host.sessions.filter { $0.project == nil }
        let looseWindows = loose.flatMap { s in
            (s.view?.windows ?? []).compactMap { w -> (Host.Session, SessionView.Window, String)? in
                guard let b = w.block, matches(window: w, on: host) else { return nil }
                return (s, w, b)
            }
        }

        ForEach(recent) { s in
            expandedProjectGroup(host: host, session: s)
        }

        if !older.isEmpty {
            let olderKey = HostSection.key(host, "older")
            let olderOpen = expanded.contains(olderKey) || !query.isEmpty
            VStack(alignment: .leading, spacing: 2) {
                Button {
                    withAnimation(reduceMotion ? nil : .snappy) {
                        if expanded.contains(olderKey) { expanded.remove(olderKey) } else { expanded.insert(olderKey) }
                    }
                } label: {
                    HStack(spacing: 4) {
                        Text("Older")
                            .font(.caption.weight(.semibold))
                            .foregroundStyle(.secondary)
                        Spacer(minLength: 4)
                        Text(verbatim: "\(older.count)")
                            .font(.caption2.monospacedDigit())
                            .foregroundStyle(.tertiary)
                        Image(systemName: "chevron.right")
                            .font(.system(size: 10, weight: .semibold))
                            .foregroundStyle(.tertiary)
                            .rotationEffect(.degrees(olderOpen ? 90 : 0))
                            .frame(width: IPadSidebarMetrics.trailingChevronWidth, height: IPadSidebarMetrics.trailingActionSize)
                    }
                    .padding(.horizontal, IPadSidebarMetrics.rowInnerPadding)
                    .padding(.vertical, 4)
                    .contentShape(.rect)
                }
                .buttonStyle(.plain)

                if olderOpen {
                    ForEach(older) { s in
                        expandedProjectGroup(host: host, session: s)
                    }
                }
            }
        }

        if query.isEmpty || !looseWindows.isEmpty {
            let looseKey = HostSection.key(host, "loose")
            let holdsCurrent = current.map { c in c.host == host.id && loose.contains { $0.id == c.session } } ?? false
            let isActive = IPadSidebarLaunchers.isGroupActive(groupKey: looseKey, holdsCurrent: holdsCurrent, focusedGroupKey: focusedGroupKey)
            let showLaunchers = IPadSidebarLaunchers.showsRow(active: isActive, hostOnline: host.status == .online, agents: host.agents, query: query)
            let hasChildren = IPadSidebarLaunchers.hasChildren(windowCount: looseWindows.count, active: isActive, hostOnline: host.status == .online, agents: host.agents, query: query)
            let isOpen = !hasChildren || !collapsed.contains(looseKey) || !query.isEmpty
            let canActivate = host.status == .online && !host.agents.isEmpty && query.isEmpty
            VStack(alignment: .leading, spacing: 2) {
                HStack(spacing: 4) {
                    Button {
                        withAnimation(reduceMotion ? nil : .snappy) {
                            if !isActive && canActivate {
                                focusedGroupKey = looseKey
                                collapsed.remove(looseKey)
                            } else if hasChildren {
                                if collapsed.contains(looseKey) { collapsed.remove(looseKey) } else { collapsed.insert(looseKey) }
                            }
                        }
                    } label: {
                        HStack(spacing: 6) {
                            Image(systemName: "terminal")
                                .font(.caption2.weight(.semibold))
                                .foregroundStyle(.secondary)
                                .frame(width: IPadSidebarMetrics.groupIconWidth)
                            Text("No Project")
                                .font(.caption.weight(.semibold))
                                .foregroundStyle(.secondary)
                                .lineLimit(1)
                            Spacer(minLength: 4)
                        }
                        .contentShape(.rect)
                    }
                    .buttonStyle(.plain)
                    .disabled(!hasChildren && !canActivate)

                    if opening.contains(looseKey) {
                        ProgressView()
                            .controlSize(.mini)
                            .frame(width: IPadSidebarMetrics.trailingActionSize, height: IPadSidebarMetrics.trailingActionSize)
                    } else {
                        Button { newLooseTab(on: host) } label: {
                            Image(systemName: "plus.circle")
                                .font(.caption.weight(.medium))
                                .foregroundStyle(.secondary)
                                .frame(width: IPadSidebarMetrics.trailingActionSize, height: IPadSidebarMetrics.trailingActionSize)
                                .contentShape(.circle)
                        }
                        .buttonStyle(.plain)
                        .hoverEffect(.highlight)
                        .accessibilityLabel("New Tab")
                    }

                    if hasChildren {
                        Button {
                            withAnimation(reduceMotion ? nil : .snappy) {
                                if collapsed.contains(looseKey) { collapsed.remove(looseKey) } else { collapsed.insert(looseKey) }
                            }
                        } label: {
                            Image(systemName: "chevron.right")
                                .font(.system(size: 10, weight: .semibold))
                                .foregroundStyle(.tertiary)
                                .rotationEffect(.degrees(isOpen ? 90 : 0))
                                .frame(width: IPadSidebarMetrics.trailingChevronWidth, height: IPadSidebarMetrics.trailingActionSize)
                                .contentShape(.rect)
                        }
                        .buttonStyle(.plain)
                    } else {
                        Color.clear
                            .frame(width: IPadSidebarMetrics.trailingChevronWidth, height: IPadSidebarMetrics.trailingActionSize)
                    }
                }
                .padding(.horizontal, IPadSidebarMetrics.rowInnerPadding)
                .padding(.vertical, 4)

                if isOpen {
                    ForEach(looseWindows, id: \.1.window_id) { s, w, b in
                        verticalTabRow(host: host, session: s, window: w, block: b)
                    }
                    if showLaunchers {
                        quickLauncherRow(
                            host: host,
                            session: nil,
                            launchers: nil,
                            configurable: false,
                            busy: opening.contains(looseKey),
                            accessibilityID: "ipad-quick-launcher-loose-\(host.id.uuidString)"
                        )
                        .transition(reduceMotion ? .identity : .opacity)
                    }
                }
            }
        }
    }

    private func expandedProjectGroup(host: Host, session s: Host.Session) -> some View {
        let key = HostSection.key(host, s.id)
        let isOpen = expanded.contains(key) || !query.isEmpty
        let windows = (s.view?.windows ?? []).compactMap { w -> (SessionView.Window, String)? in
            guard let b = w.block, matches(window: w, on: host) else { return nil }
            return (w, b)
        }
        let holdsCurrent = current.map { $0.host == host.id && $0.session == s.id } ?? false
        let isActive = IPadSidebarLaunchers.isGroupActive(groupKey: key, holdsCurrent: holdsCurrent, focusedGroupKey: focusedGroupKey)
        let showLaunchers = IPadSidebarLaunchers.showsRow(active: isActive, hostOnline: host.status == .online, agents: host.agents, query: query)
        let hasChildren = IPadSidebarLaunchers.hasChildren(windowCount: windows.count, active: isActive, hostOnline: host.status == .online, agents: host.agents, query: query)
        let canActivate = host.status == .online && !host.agents.isEmpty && query.isEmpty
        return VStack(alignment: .leading, spacing: 2) {
            HStack(spacing: 4) {
                Button {
                    withAnimation(reduceMotion ? nil : .snappy) {
                        if !isActive && canActivate {
                            focusedGroupKey = key
                            expanded.insert(key)
                        } else if expanded.contains(key) {
                            expanded.remove(key)
                            if focusedGroupKey == key { focusedGroupKey = nil }
                        } else {
                            expanded.insert(key)
                        }
                    }
                } label: {
                    HStack(spacing: 6) {
                        Group {
                            if let color = Color(project: s.project?.color) {
                                Circle()
                                    .fill(color)
                                    .frame(width: 6, height: 6)
                            } else {
                                Color.clear
                                    .frame(width: 6, height: 6)
                            }
                        }
                        .frame(width: IPadSidebarMetrics.groupIconWidth)
                        Text(verbatim: s.label)
                            .font(.caption.weight(.semibold))
                            .foregroundStyle(.secondary)
                            .lineLimit(1)
                        Spacer(minLength: 4)
                    }
                    .contentShape(.rect)
                }
                .buttonStyle(.plain)

                if opening.contains(s.id) {
                    ProgressView()
                        .controlSize(.mini)
                        .frame(width: IPadSidebarMetrics.trailingActionSize, height: IPadSidebarMetrics.trailingActionSize)
                } else {
                    Button { newProjectTab(s, on: host) } label: {
                        Image(systemName: "plus.circle")
                            .font(.caption.weight(.medium))
                            .foregroundStyle(.secondary)
                            .frame(width: IPadSidebarMetrics.trailingActionSize, height: IPadSidebarMetrics.trailingActionSize)
                            .contentShape(.circle)
                    }
                    .buttonStyle(.plain)
                    .hoverEffect(.highlight)
                    .disabled(opening.contains(s.id))
                    .accessibilityLabel("New Tab")
                }

                if hasChildren {
                    Button {
                        withAnimation(reduceMotion ? nil : .snappy) {
                            if expanded.contains(key) { expanded.remove(key) } else { expanded.insert(key) }
                        }
                    } label: {
                        Image(systemName: "chevron.right")
                            .font(.system(size: 10, weight: .semibold))
                            .foregroundStyle(.tertiary)
                            .rotationEffect(.degrees(isOpen ? 90 : 0))
                            .frame(width: IPadSidebarMetrics.trailingChevronWidth, height: IPadSidebarMetrics.trailingActionSize)
                            .contentShape(.rect)
                    }
                    .buttonStyle(.plain)
                } else {
                    Color.clear
                        .frame(width: IPadSidebarMetrics.trailingChevronWidth, height: IPadSidebarMetrics.trailingActionSize)
                }
            }
            .padding(.horizontal, IPadSidebarMetrics.rowInnerPadding)
            .padding(.vertical, 4)
            .contextMenu {
                Button("New Tab", systemImage: "plus") { newProjectTab(s, on: host) }
                if !host.agents.isEmpty {
                    Divider()
                    Button("Quick Launchers…", systemImage: "bolt") {
                        configuringLaunchers = LauncherConfigTarget(host: host, session: s)
                    }
                }
            }

            if isOpen {
                ForEach(windows, id: \.0.window_id) { w, b in
                    verticalTabRow(host: host, session: s, window: w, block: b)
                }
                if showLaunchers {
                    quickLauncherRow(
                        host: host,
                        session: s,
                        launchers: s.project?.launchers,
                        configurable: true,
                        busy: opening.contains(s.id),
                        accessibilityID: "ipad-quick-launcher-\(s.id)"
                    )
                    .transition(reduceMotion ? .identity : .opacity)
                }
            }
        }
    }

    /// Compact icon-only quick-launcher strip (`+`, pinned monochrome agent glyphs, and `▾` menu)
    /// aligned with `verticalTabRow`'s leading 22 pt tile column under the active project
    /// (docs/MOD-010-agent-launchers.md).
    private func quickLauncherRow(
        host: Host,
        session: Host.Session?,
        launchers: [String]?,
        configurable: Bool,
        busy: Bool,
        accessibilityID: String
    ) -> some View {
        let glyphs = Host.launcherGlyphs(launchers, of: host.agents)
        let menuAgents = Host.launcherMenuAgents(launchers, of: host.agents)
        let showMenu = IPadSidebarLaunchers.showsMenu(menuAgents: menuAgents, configurable: configurable)
        let launch: ([String]?) -> Void = { command in
            if let session {
                newProjectTab(session, on: host, command: command)
            } else {
                newLooseTab(on: host, command: command)
            }
        }

        return HStack(spacing: 4) {
            Button { launch(nil) } label: {
                Image(systemName: "plus")
                    .font(.system(size: 13, weight: .medium))
                    .foregroundStyle(.secondary)
                    .frame(width: 22, height: IPadSidebarMetrics.quickLauncherRowHeight)
                    .contentShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
            }
            .buttonStyle(.plain)
            .hoverEffect(.highlight)
            .help("New Tab")
            .accessibilityLabel("New Tab")

            ForEach(glyphs) { agent in
                Button { launch(agent.command) } label: {
                    ProgramGlyph(program: .of(agent.id))
                        .foregroundStyle(.secondary)
                        .frame(width: IPadSidebarMetrics.quickLauncherGlyphSize, height: IPadSidebarMetrics.quickLauncherGlyphSize)
                        .frame(width: IPadSidebarMetrics.quickLauncherButtonWidth, height: IPadSidebarMetrics.quickLauncherRowHeight)
                        .contentShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
                }
                .buttonStyle(.plain)
                .hoverEffect(.highlight)
                .help(agent.name)
                .accessibilityLabel("New \(agent.name) Tab")
            }

            if showMenu {
                Menu {
                    if !menuAgents.isEmpty {
                        ForEach(menuAgents) { agent in
                            Button { launch(agent.command) } label: {
                                Label {
                                    Text(agent.name)
                                } icon: {
                                    ProgramTile(program: .of(agent.id), scale: 1, plate: false)
                                        .frame(width: 21, height: 16)
                                }
                            }
                        }
                        if configurable {
                            Divider()
                        }
                    }
                    if configurable, let session {
                        Button("Configure Pinned…", systemImage: "pin") {
                            configuringLaunchers = LauncherConfigTarget(host: host, session: session)
                        }
                    }
                } label: {
                    Image(systemName: "chevron.down")
                        .font(.system(size: 11, weight: .semibold))
                        .foregroundStyle(.secondary)
                        .frame(width: IPadSidebarMetrics.quickLauncherChevronWidth, height: IPadSidebarMetrics.quickLauncherRowHeight)
                        .contentShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
                }
                .buttonStyle(.plain)
                .hoverEffect(.highlight)
                .accessibilityLabel("Quick Launchers")
            }

            Spacer(minLength: 0)
        }
        .padding(.horizontal, IPadSidebarMetrics.rowInnerPadding)
        .disabled(busy)
        .opacity(busy ? 0.5 : 1)
        .accessibilityIdentifier(accessibilityID)
    }

    @ViewBuilder private func expandedSessions(for host: Host) -> some View {
        ForEach(host.sessions) { s in
            let windows = (s.view?.windows ?? []).compactMap { w -> (SessionView.Window, String)? in
                guard let b = w.block, matches(window: w, on: host) else { return nil }
                return (w, b)
            }
            ForEach(windows, id: \.0.window_id) { w, b in
                verticalTabRow(host: host, session: s, window: w, block: b)
            }
        }
    }

    /// A Safari/Rex-style vertical tab row: leading icon, single-line fading title,
    /// trailing status mark, highlighted in a full-width Liquid Glass capsule when selected.
    private func verticalTabRow(host: Host, session: Host.Session, window: SessionView.Window, block: String) -> some View {
        let selected = isSelected(host: host, session: session, window: window)
        let title = host.title(window)
        let status = host.status([block] + window.panes)
        let scheduled = host.isScheduled([block] + window.panes)
        let agentActive = host.windowAgentState(window) != nil
        let hasStatusMark = agentActive
            || status?.state == "blocked"
            || status?.state == "error"
            || status?.state == "working"

        let swipeID = "\(host.id.uuidString):\(session.id):\(window.window_id)"
        return TabSwipeRow(
            rowID: swipeID,
            openRowID: $openSwipeRowID,
            onRename: {
                renameText = window.name ?? title
                renamingTab = (host, session.id, window.window_id, title)
            },
            onClose: {
                closingTab = (host, session, window, title)
            }
        ) { guardTap in
            Button {
                guardTap {
                    onSelect(TerminalTarget(host: host.id, session: session.id, block: block, title: title))
                }
            } label: {
                HStack(spacing: 9) {
                    ProgramTile(program: .of(host.blocks[block]?.program), scale: 1.05, plate: false)
                        .frame(width: 22, height: 17)
                        .overlay(alignment: .topTrailing) {
                            if scheduled {
                                ScheduleTileBadge(size: 9.5)
                                    .offset(x: 3, y: -3)
                            } else if status?.state == "done" {
                                Circle()
                                    .fill(Color.done)
                                    .frame(width: 6, height: 6)
                                    .offset(x: 2, y: -2)
                            }
                        }
                        .tileBounce(state: status?.state)

                    FadingTabLabel(text: title, selected: selected)

                    if hasStatusMark {
                        ProgramStatusMark(state: status?.state, progress: status?.progress, agent: agentActive, dotSize: 6.5)
                    }
                }
                .padding(.horizontal, IPadSidebarMetrics.rowInnerPadding)
                .frame(minHeight: 38)
                .contentShape(Capsule())
                .background {
                    if selected {
                        Capsule()
                            .fill(Color.clear)
                            .glassEffect(.regular, in: .capsule)
                    }
                }
            }
            .buttonStyle(.plain)
            .hoverEffect(.highlight)
            .accessibilityLabel(Text(AgentHighlight.accessibilityLabel(for: title.asText, active: agentActive)))
            .accessibilityAddTraits(selected ? .isSelected : [])
        }
        .contextMenu { tabContextMenu(host: host, session: session, window: window, title: title) }
    }

    private var expandedFooter: some View {
        GlassEffectContainer(spacing: 10) {
            HStack(spacing: 10) {
                glassCircleButton(
                    systemImage: "arrow.down.right.and.arrow.up.left",
                    label: String(localized: "Collapse Sidebar"),
                    action: onToggleCompact
                )
                .accessibilityIdentifier("ipad-sidebar-collapse")

                Spacer()

                // Unified floating bottom glass capsule: Search, Inbox, Settings (docs/IOS-041-ipad-multiplexer.md).
                HStack(spacing: 2) {
                    if !store.hosts.isEmpty {
                        Button {
                            withAnimation(reduceMotion ? nil : .snappy) {
                                if searching || !query.isEmpty {
                                    query = ""
                                    searching = false
                                    searchFocused = false
                                } else {
                                    searching = true
                                    searchFocused = true
                                }
                            }
                        } label: {
                            Image(systemName: searching || !query.isEmpty ? "xmark" : "magnifyingglass")
                                .font(.system(size: 16, weight: .medium))
                                .foregroundStyle(.primary)
                                .frame(width: 40, height: Self.buttonSize)
                                .contentShape(.rect)
                        }
                        .buttonStyle(.plain)
                        .accessibilityLabel(searching || !query.isEmpty ? "Close" : "Search tabs")
                        .accessibilityIdentifier("ipad-sidebar-search")
                    }

                    InboxToolbarButton(
                        inbox: inbox,
                        font: .system(size: 16, weight: .medium),
                        foreground: .primary,
                        frameSize: CGSize(width: 40, height: Self.buttonSize),
                        plain: true
                    ) {
                        withAnimation(reduceMotion ? nil : .snappy) { inbox.toggle() }
                    }
                    .accessibilityIdentifier("ipad-sidebar-inbox")

                    Button(action: onOpenSettings) {
                        Image(systemName: "gear")
                            .font(.system(size: 16, weight: .medium))
                            .foregroundStyle(.primary)
                            .frame(width: 40, height: Self.buttonSize)
                            .contentShape(.rect)
                    }
                    .buttonStyle(.plain)
                    .accessibilityLabel("Settings")
                    .matchedTransitionSource(id: ZoomSource.settings, in: zoom)
                    .accessibilityIdentifier("ipad-sidebar-settings")
                }
                .padding(.horizontal, 4)
                .glassEffect(.regular.interactive(), in: .capsule)
            }
        }
        .padding(.horizontal, IPadSidebarMetrics.outerInset)
        .padding(.top, IPadSidebarMetrics.footerTopPadding)
        .padding(.bottom, IPadSidebarMetrics.panelFooterBottomInset(footerBottomInset: footerBottomInset))
    }

    // MARK: - Compact Icon Rail (64 pt)

    private var railContent: some View {
        let items = inbox
            ? IPadRailBuilder.inboxItems(hosts: store.hosts)
            : IPadRailBuilder.items(hosts: hosts, space: currentSpace, book: book, expanded: expanded, collapsed: collapsed, current: current)

        return VStack(spacing: 0) {
            if showRailSidebarToggle {
                glassCircleButton(systemImage: "sidebar.left", label: String(localized: "Hide Sidebar"), size: Self.headerButtonSize, action: onHide)
                    .accessibilityIdentifier("ipad-sidebar-hide")
                    .padding(.top, max(8, (railHeaderTopInset ?? headerTopInset) - Self.panelInset))
                    .padding(.bottom, 10)
            } else {
                Spacer()
                    .frame(height: max(8, (railHeaderTopInset ?? headerTopInset) - Self.panelInset))
            }

            ScrollView(.vertical) {
                LazyVStack(spacing: 6) {
                    ForEach(Array(items.enumerated()), id: \.element.id) { i, item in
                        if i > 0 && items[i - 1].groupKey != item.groupKey {
                            Rectangle()
                                .fill(Color.primary.opacity(0.14))
                                .frame(width: 24, height: 0.5)
                                .padding(.vertical, 3)
                        }
                        railItemButton(item)
                    }
                }
                .padding(.vertical, 4)
            }
            .scrollIndicators(.hidden)
            .scrollEdgeEffectStyle(.soft, for: .vertical)

            GlassEffectContainer(spacing: 10) {
                VStack(spacing: 10) {
                    InboxToolbarButton(
                        inbox: inbox,
                        font: .system(size: 16, weight: .medium),
                        foreground: .primary,
                        frameSize: CGSize(width: Self.buttonSize, height: Self.buttonSize),
                        plain: true
                    ) {
                        withAnimation(reduceMotion ? nil : .snappy) { inbox.toggle() }
                    }
                    .glassEffect(.regular.interactive(), in: .circle)
                    .accessibilityIdentifier("ipad-sidebar-inbox")

                    Button(action: onOpenSettings) {
                        Image(systemName: "gear")
                            .font(.system(size: 16, weight: .medium))
                            .foregroundStyle(.primary)
                            .frame(width: Self.buttonSize, height: Self.buttonSize)
                            .contentShape(.circle)
                            .glassEffect(.regular.interactive(), in: .circle)
                    }
                    .buttonStyle(.plain)
                    .accessibilityLabel("Settings")
                    .matchedTransitionSource(id: ZoomSource.settings, in: zoom)
                    .accessibilityIdentifier("ipad-sidebar-settings")

                    glassCircleButton(
                        systemImage: "arrow.up.left.and.arrow.down.right",
                        label: String(localized: "Expand Sidebar"),
                        action: onToggleCompact
                    )
                    .accessibilityIdentifier("ipad-sidebar-expand")
                }
            }
            .padding(.top, IPadSidebarMetrics.footerTopPadding)
            .padding(.bottom, IPadSidebarMetrics.panelFooterBottomInset(footerBottomInset: footerBottomInset))
        }
    }

    private func railItemButton(_ item: IPadRailItem) -> some View {
        let selected = item.matches(current)
        return Button {
            onSelect(item.target)
        } label: {
            ZStack {
                if selected {
                    Circle()
                        .fill(Color.clear)
                        .glassEffect(.regular, in: .circle)
                }
                ProgramTile(program: .of(item.program), scale: 1.22, plate: false)
                    .frame(width: 26, height: 20)
                    .overlay(alignment: .topTrailing) {
                        railStatusBadge(state: item.state, agent: item.agent, scheduled: item.scheduled)
                            .offset(x: 4, y: -4)
                    }
                    .tileBounce(state: item.state)
            }
            .frame(width: 44, height: 44)
            .contentShape(.circle)
        }
        .buttonStyle(.plain)
        .hoverEffect(.highlight)
        .help(item.title)
        .accessibilityLabel(Text(AgentHighlight.accessibilityLabel(for: item.title.asText, active: item.agent)))
        .accessibilityAddTraits(selected ? .isSelected : [])
        .contextMenu {
            if let host = store.host(item.hostID),
               let session = host.sessions.first(where: { $0.id == item.sessionID }),
               let window = session.view?.windows?.first(where: { $0.window_id == item.windowID }) {
                tabContextMenu(host: host, session: session, window: window, title: item.title)
            }
        }
    }

    @ViewBuilder private func railStatusBadge(state: String?, agent: Bool, scheduled: Bool) -> some View {
        let urgentColor: Color? = switch state {
        case "blocked": Color.attention
        case "error": Color.red
        default: nil
        }
        let secondaryColor: Color? = switch state {
        case "done": Color.done
        case "working": Color.accentColor
        default: nil
        }

        if let urgentColor {
            Circle()
                .fill(urgentColor)
                .frame(width: 7, height: 7)
                .padding(1)
                .background(Circle().fill(colorScheme == .dark ? Color.black.opacity(0.85) : Color.white.opacity(0.95)))
        } else if scheduled {
            ScheduleTileBadge(size: 10)
        } else if let secondaryColor {
            Circle()
                .fill(secondaryColor)
                .frame(width: 7, height: 7)
                .padding(1)
                .background(Circle().fill(colorScheme == .dark ? Color.black.opacity(0.85) : Color.white.opacity(0.95)))
        } else if agent {
            Image(systemName: AgentHighlight.badgeSymbol)
                .font(.system(size: 9, weight: .bold))
                .foregroundStyle(AgentHighlight.color(for: colorScheme))
                .padding(1)
                .background(Circle().fill(colorScheme == .dark ? Color.black.opacity(0.8) : Color.white.opacity(0.9)))
        }
    }

    // MARK: - Helpers

    private func glassCircleButton(systemImage: String, label: String, size: CGFloat = IPadVerticalSidebar.buttonSize, action: @escaping () -> Void) -> some View {
        Button(action: action) {
            Image(systemName: systemImage)
                .font(.system(size: size >= 38 ? 16 : 14, weight: .medium))
                .foregroundStyle(.primary)
                .frame(width: size, height: size)
                .contentShape(.circle)
                .glassEffect(.regular.interactive(), in: .circle)
        }
        .buttonStyle(.plain)
        .accessibilityLabel(label)
    }

    private func isSelected(host: Host, session: Host.Session, window: SessionView.Window) -> Bool {
        guard let current else { return false }
        return current.host == host.id && current.session == session.id && window.holds(current.block)
    }

    private func matches(window: SessionView.Window, on host: Host) -> Bool {
        query.isEmpty || host.title(window).localizedCaseInsensitiveContains(query)
    }

    private func matches(session: Host.Session, on host: Host) -> Bool {
        query.isEmpty
            || session.label.localizedCaseInsensitiveContains(query)
            || (session.view?.windows ?? []).contains { matches(window: $0, on: host) }
    }

    @ViewBuilder private func tabContextMenu(host: Host, session: Host.Session, window: SessionView.Window, title: String) -> some View {
        let id = window.window_id
        Button("Rename Tab…", systemImage: "pencil") {
            renameText = window.name ?? title
            renamingTab = (host, session.id, id, title)
        }
        if window.name != nil {
            Button("Reset Name", systemImage: "arrow.uturn.backward") {
                Task {
                    do { try await host.renameWindow(id, in: session.id, to: "") } catch {
                        Toasts.shared.fail("Can't Rename the Tab", error)
                    }
                }
            }
        }
        Divider()
        Button("New Tab", systemImage: "plus") {
            if host.hasProjects, session.project != nil {
                newProjectTab(session, on: host)
            } else {
                newLooseTab(on: host)
            }
        }
        Button("Close Tab", systemImage: "xmark", role: .destructive) {
            closeTab(host: host, session: session, window: window, title: title)
        }
    }

    private func closeTab(host: Host, session: Host.Session, window: SessionView.Window, title: String) {
        let closing = current
        let outcome = IPadTabClose.outcome(closingWindow: window, in: session, on: host, current: closing)
        let canUndo = host.canUndoClose
        Task {
            do {
                try await host.closeWindow(window.window_id, in: session.id, undoable: true)
                onClose(outcome, closing)
                if canUndo {
                    UndoCloseStore.shared.record(hostID: host.id, kind: .tab, label: title)
                }
            } catch {
                Toasts.shared.fail("Can't Close the Tab", error)
            }
        }
    }

    private func newProjectTab(_ s: Host.Session, on host: Host, command: [String]? = nil) {
        guard let dir = s.project?.dir else { return }
        opening.insert(s.id)
        Task {
            defer { opening.remove(s.id) }
            do {
                if host.listsFolders { try await ProjectFolder.ensure(dir) { try await host.folders($0) } }
                if let b = try await host.newWindow(in: s.id, cwd: dir, command: command) {
                    expanded.insert(HostSection.key(host, s.id))
                    onSelect(TerminalTarget(host: host.id, session: s.id, block: b, title: ""))
                }
            } catch {
                Toasts.shared.fail("Can't Open a New Tab", error)
            }
        }
    }

    private func newLooseTab(on host: Host, command: [String]? = nil) {
        let looseKey = HostSection.key(host, "loose")
        opening.insert(looseKey)
        Task {
            defer { opening.remove(looseKey) }
            do {
                if let (s, b) = try await host.newLooseTab(command: command) {
                    onSelect(TerminalTarget(host: host.id, session: s, block: b, title: ""))
                }
            } catch {
                Toasts.shared.fail("Can't Open a New Tab", error)
            }
        }
    }
}

/// Single-line tab title that renders crisp when it fits and fades smoothly
/// at its trailing edge when overflowing, matching desktop `fadeText` (`tabs.go`)
/// without inserting an ellipsis.
private struct FadingTabLabel: View {
    let text: String
    let selected: Bool

    var body: some View {
        let styled = Text(text.isEmpty ? " " : text.asText)
            .font(.subheadline.weight(selected ? .semibold : .regular))
            .foregroundStyle(selected ? Color.primary : Color.primary.opacity(0.86))
            .lineLimit(1)

        ViewThatFits(in: .horizontal) {
            styled
                .fixedSize(horizontal: true, vertical: false)

            styled
                .hidden()
                .frame(minWidth: 0, maxWidth: .infinity, alignment: .leading)
                .overlay(alignment: .leading) {
                    styled
                        .fixedSize(horizontal: true, vertical: false)
                }
                .clipped()
                .mask {
                    GeometryReader { geo in
                        let fade = IPadTabFade.effectiveWidth(for: geo.size.width)
                        HStack(spacing: 0) {
                            Color.black
                            LinearGradient(
                                stops: IPadTabFade.stopSpecs.map {
                                    .init(color: .black.opacity($0.opacity), location: $0.location)
                                },
                                startPoint: .leading,
                                endPoint: .trailing
                            )
                            .frame(width: fade)
                        }
                    }
                }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
    }
}
