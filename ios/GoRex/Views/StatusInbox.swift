import SwiftUI

/// Bottom-bar toggle for the Needs You inbox. Kept in its own view so
/// status updates redraw only the badge, without reading block titles.
struct InboxToolbarButton: View {
    let inbox: Bool
    var font: Font? = nil
    var foreground: Color? = nil
    var frameSize: CGSize? = nil
    var plain: Bool = false
    let action: () -> Void
    @Environment(HostStore.self) private var store

    var body: some View {
        let summary = Inbox.summary(store.hosts.flatMap(\.inbox))
        let button = Button(action: action) {
            icon(summary: summary)
                .frame(width: frameSize?.width, height: frameSize?.height)
                .contentShape(.rect)
        }
        .accessibilityLabel(inbox ? Text("Show All Tabs") : Text("Needs You"))
        .accessibilityValue(summary.attentionCount > 0 ? Text("\(summary.attentionCount) needs you") : Text(""))

        if plain {
            button.buttonStyle(.plain)
        } else {
            button
        }
    }

    @ViewBuilder private func icon(summary: Inbox.Summary) -> some View {
        let base = Image(systemName: inbox ? "tray.fill" : "tray")
            .overlay(alignment: .topTrailing) {
                if let text = Inbox.badgeText(summary.attentionCount) {
                    Text(text)
                        .font(.system(size: 10, weight: .bold, design: .rounded))
                        .monospacedDigit()
                        .foregroundStyle(summary.hasError ? Color.white : Color.black)
                        .padding(.horizontal, 4)
                        .frame(minWidth: 16, minHeight: 16)
                        .background(summary.hasError ? Color.red : Color.attention, in: Capsule())
                        .offset(x: 7, y: -5)
                        .accessibilityHidden(true)
                }
            }
        switch (font, foreground) {
        case let (f?, c?):
            base.font(f).foregroundStyle(c)
        case let (f?, nil):
            base.font(f)
        case let (nil, c?):
            base.foregroundStyle(c)
        case (nil, nil):
            base
        }
    }
}

/// The windows of every host by what their programs need: actionable items
/// (blocked, failed, unseen done) first, then background working tasks.
struct StatusInbox: View {
    enum Style {
        /// Full-width card layout for iPhone and compact sheets.
        case card
        /// Dense, borderless two-tier layout for the narrow iPad vertical sidebar (IOS-043).
        case sidebar
    }

    let query: String
    @Binding var collapsed: Set<String>
    /// What the rows move between the lists in.
    let places: Namespace.ID
    var style: Style = .card
    var current: TerminalTarget? = nil
    var showHeader: Bool = true
    var sectionHeaderInset: CGFloat = 0
    var headerTrailing: AnyView? = nil
    let open: (TerminalTarget) -> Void
    @Environment(HostStore.self) private var store
    @Environment(\.accessibilityReduceMotion) private var reduceMotion

    var body: some View {
        let items = store.hosts.flatMap { $0.inbox(matching: query) }
        let sections = Inbox.sections(items)
        let summary = Inbox.summary(items)
        let multiHost = store.hosts.count > 1
        // Hosts not online may need the user too: the inbox can't tell.
        let away = store.hosts.filter { $0.status != .online }

        if showHeader && !store.hosts.isEmpty {
            header(summary: summary)
        }

        if sections.attention.isEmpty && sections.working.isEmpty && away.isEmpty && !store.hosts.isEmpty {
            if query.isEmpty {
                // All done: nothing the search took away.
                Label("Nothing needs you", systemImage: "checkmark.circle")
                    .symbolRenderingMode(.hierarchical)
                    .foregroundStyle(.secondary)
                    .frame(maxWidth: .infinity)
                    .padding(.top, 32)
            } else {
                ContentUnavailableView.search(text: query)
                    .frame(maxWidth: .infinity)
                    .padding(.top, 32)
            }
        }
        // The times go on as the minutes do.
        TimelineView(.everyMinute) { tl in
            if style == .sidebar {
                sidebarBody(sections: sections, away: away, now: tl.date, multiHost: multiHost)
            } else {
                cardBody(sections: sections, away: away, now: tl.date, multiHost: multiHost)
            }
        }
    }

    private func cardBody(
        sections: (attention: [(state: String, items: [InboxItem])], working: [InboxItem]),
        away: [Host],
        now: Date,
        multiHost: Bool
    ) -> some View {
        VStack(alignment: .leading, spacing: 24) {
            if sections.attention.isEmpty && !sections.working.isEmpty && query.isEmpty {
                caughtUpBanner
            }
            ForEach(sections.attention, id: \.state) { g in
                section(g.state, g.items, now: now, secondary: false, multiHost: multiHost)
            }
            if !sections.working.isEmpty {
                if !sections.attention.isEmpty {
                    Divider().opacity(0.5)
                }
                section("working", sections.working, now: now, secondary: true, multiHost: multiHost)
            }
            if !away.isEmpty {
                VStack(alignment: .leading, spacing: 8) {
                    ForEach(away) { h in
                        Label {
                            Text(verbatim: h.config.name + " · " + (h.status == .connecting ? String(localized: "Connecting…") : String(localized: "Offline")))
                        } icon: {
                            Image(systemName: "wifi.slash").symbolRenderingMode(.hierarchical)
                        }
                    }
                }
                .font(.subheadline)
                .foregroundStyle(.secondary)
                .padding(.horizontal, sectionHeaderInset)
            }
        }
    }

    private func sidebarBody(
        sections: (attention: [(state: String, items: [InboxItem])], working: [InboxItem]),
        away: [Host],
        now: Date,
        multiHost: Bool
    ) -> some View {
        let actionable = sections.attention.flatMap(\.items)
        return VStack(alignment: .leading, spacing: 12) {
            if actionable.isEmpty && !sections.working.isEmpty && query.isEmpty {
                sidebarCaughtUpRow
            }

            if !actionable.isEmpty {
                VStack(spacing: 4) {
                    ForEach(actionable) { item in
                        sidebarItemButton(item, now: now, secondary: false, multiHost: multiHost)
                    }
                }
            }

            if !sections.working.isEmpty {
                let key = "inbox.working"
                let isCollapsed = collapsed.contains(key)
                VStack(alignment: .leading, spacing: 4) {
                    sidebarShelfHeader(key: key, title: "Working", count: sections.working.count, isCollapsed: isCollapsed)
                    if !isCollapsed {
                        VStack(spacing: 2) {
                            ForEach(sections.working) { item in
                                sidebarItemButton(item, now: now, secondary: true, multiHost: multiHost)
                            }
                        }
                    }
                }
            }

            if !away.isEmpty {
                let key = "inbox.away"
                let isCollapsed = collapsed.contains(key)
                VStack(alignment: .leading, spacing: 4) {
                    sidebarShelfHeader(key: key, title: "Offline Hosts", count: away.count, isCollapsed: isCollapsed)
                    if !isCollapsed {
                        VStack(alignment: .leading, spacing: 4) {
                            ForEach(away) { h in
                                HStack(spacing: 6) {
                                    Image(systemName: "wifi.slash")
                                        .font(.caption2)
                                        .symbolRenderingMode(.hierarchical)
                                        .foregroundStyle(.secondary)
                                    Text(verbatim: h.config.name)
                                        .font(.caption)
                                        .foregroundStyle(.secondary)
                                        .lineLimit(1)
                                        .truncationMode(.tail)
                                    Spacer(minLength: 4)
                                    Text(h.status == .connecting ? "Connecting…" : "Offline")
                                        .font(.caption2)
                                        .foregroundStyle(.tertiary)
                                        .fixedSize()
                                }
                                .padding(.horizontal, sectionHeaderInset)
                                .padding(.vertical, 3)
                            }
                        }
                    }
                }
            }
        }
    }

    private var sidebarCaughtUpRow: some View {
        HStack(spacing: 6) {
            Image(systemName: "checkmark.circle.fill")
                .font(.caption)
                .symbolRenderingMode(.hierarchical)
                .foregroundStyle(.secondary)
            Text("Nothing needs you")
                .font(.caption.weight(.medium))
                .foregroundStyle(.secondary)
                .lineLimit(1)
            Spacer(minLength: 0)
        }
        .padding(.horizontal, sectionHeaderInset)
        .padding(.vertical, 4)
    }

    private func sidebarShelfHeader(key: String, title: LocalizedStringKey, count: Int, isCollapsed: Bool) -> some View {
        Button {
            withAnimation(reduceMotion ? nil : .snappy) {
                if isCollapsed { collapsed.remove(key) } else { collapsed.insert(key) }
            }
        } label: {
            HStack(spacing: 6) {
                Text(title)
                    .font(.caption.weight(.semibold))
                    .foregroundStyle(.secondary)
                    .lineLimit(1)
                Rectangle()
                    .fill(Color.primary.opacity(0.08))
                    .frame(height: 0.5)
                    .frame(maxWidth: .infinity)
                Text(verbatim: "\(count)")
                    .font(.caption2.monospacedDigit())
                    .foregroundStyle(.tertiary)
                    .fixedSize()
                Image(systemName: "chevron.right")
                    .font(.system(size: 10, weight: .semibold))
                    .foregroundStyle(.tertiary)
                    .rotationEffect(.degrees(isCollapsed ? 0 : 90))
                    .frame(width: 14, height: 20)
            }
            .padding(.horizontal, sectionHeaderInset)
            .padding(.vertical, 4)
            .contentShape(.rect)
        }
        .buttonStyle(.plain)
        .accessibilityLabel(isCollapsed ? "Expand" : "Collapse")
    }

    @ViewBuilder private func sidebarItemButton(_ item: InboxItem, now: Date, secondary: Bool, multiHost: Bool) -> some View {
        if let host = store.hosts.first(where: { $0.id == item.host }) {
            let selected = isSelected(item)
            Button {
                open(TerminalTarget(host: item.host, session: item.session, block: item.block, title: host.title(item.window), explicit: true))
            } label: {
                SidebarStatusRow(
                    host: host,
                    item: item,
                    now: now,
                    secondary: secondary,
                    showHost: multiHost,
                    selected: selected,
                    horizontalPadding: sectionHeaderInset
                )
            }
            .buttonStyle(.plain)
            .hoverEffect(.highlight)
            .accessibilityAddTraits(selected ? .isSelected : [])
            .modifier(MatchedPlace(place: Self.place(item), own: .inbox(item.id), namespace: places))
        }
    }

    private func isSelected(_ item: InboxItem) -> Bool {
        guard let current else { return false }
        return current.host == item.host && current.session == item.session && item.window.holds(current.block)
    }

    private func header(summary: Inbox.Summary) -> some View {
        HStack(spacing: 8) {
            Text("Needs You")
                .font(.title2.weight(.bold))
            if let text = Inbox.badgeText(summary.attentionCount) {
                Text(text)
                    .font(.caption.weight(.bold))
                    .monospacedDigit()
                    .foregroundStyle(summary.hasError ? Color.white : Color.black)
                    .padding(.horizontal, 7)
                    .padding(.vertical, 2)
                    .background(summary.hasError ? Color.red : Color.attention, in: Capsule())
            }
            Spacer()
            if let headerTrailing {
                headerTrailing
            }
        }
    }

    private var caughtUpBanner: some View {
        HStack(spacing: 10) {
            Image(systemName: "checkmark.circle.fill")
                .symbolRenderingMode(.hierarchical)
                .foregroundStyle(.secondary)
            Text("Nothing needs you")
                .font(.subheadline.weight(.medium))
                .foregroundStyle(.secondary)
            Spacer()
        }
        .padding(.horizontal, 16)
        .padding(.vertical, 12)
        .background(.fill.quinary, in: RoundedRectangle(cornerRadius: 20, style: .continuous))
    }

    @ViewBuilder private func section(_ state: String, _ items: [InboxItem], now: Date, secondary: Bool, multiHost: Bool) -> some View {
        let key = "inbox." + state
        let isCollapsed = collapsed.contains(key)
        VStack(alignment: .leading, spacing: 10) {
            HStack(spacing: 8) {
                if let tint = Self.sectionTint(state) {
                    Circle()
                        .fill(tint)
                        .frame(width: 8, height: 8)
                }
                Text(Self.names[state] ?? "")
                    .font(secondary ? .headline.weight(.semibold) : .title3.weight(.semibold))
                    .foregroundStyle(secondary ? .secondary : .primary)
                Text(verbatim: "\(items.count)")
                    .font(.subheadline.weight(.medium))
                    .monospacedDigit()
                    .foregroundStyle(.tertiary)
                Spacer()
                Button {
                    withAnimation(reduceMotion ? nil : .snappy) { if isCollapsed { collapsed.remove(key) } else { collapsed.insert(key) } }
                } label: {
                    Image(systemName: "chevron.down").rotationEffect(.degrees(isCollapsed ? -90 : 0)).frame(width: 36, height: 36).contentShape(.circle)
                }
                .accessibilityLabel(isCollapsed ? "Expand" : "Collapse")
                .buttonStyle(.plain)
                .foregroundStyle(.secondary)
                .font(.body.weight(.semibold))
            }
            .padding(.horizontal, sectionHeaderInset)
            if !isCollapsed {
                VStack(spacing: 12) {
                    ForEach(items) { item in
                        if let host = store.hosts.first(where: { $0.id == item.host }) {
                            Button {
                                open(TerminalTarget(host: item.host, session: item.session, block: item.block, title: host.title(item.window), explicit: true))
                            } label: {
                                StatusRow(host: host, item: item, now: now, secondary: secondary, showHost: multiHost)
                            }
                            .buttonStyle(.plain)
                            .hoverEffect(.highlight)
                            .modifier(MatchedPlace(place: Self.place(item), own: .inbox(item.id), namespace: places))
                        }
                    }
                }
            }
        }
    }

    private static func sectionTint(_ state: String) -> Color? {
        switch state {
        case "blocked": Color.attention
        case "error": .red
        case "done": Color.done
        default: nil
        }
    }

    private static func place(_ item: InboxItem) -> RowPlace {
        RowPlace(host: item.host, session: item.session, window: item.window.window_id)
    }

    static let names: [String: LocalizedStringKey] = [
        "blocked": "Needs Input", "error": "Failed", "done": "Done", "working": "Working",
    ]
}

/// A window in the inbox: its program's tile, what its program tells, and
/// how long ago. It reads its own block's title and program, so a title
/// that changes redraws this row only.
private struct StatusRow: View {
    let host: Host
    let item: InboxItem
    let now: Date
    let secondary: Bool
    let showHost: Bool

    private var title: String { host.title(item.window) }
    private var detail: String { item.detail(title: title) }

    var body: some View {
        let shape = RoundedRectangle(cornerRadius: 28, style: .continuous)
        HStack(spacing: 14) {
            ProgramTile(program: tile)
                .frame(width: 21 * ProgramTiles.scale, height: 16 * ProgramTiles.scale)
                .overlay(alignment: .topTrailing) {
                    if host.isScheduled([item.block]) {
                        ScheduleTileBadge()
                            .offset(x: 3.5, y: -3.5)
                    } else {
                        AgentTileBadge(host: host, block: item.block)
                            .offset(x: 3.5, y: -3.5)
                    }
                }
                .scaleEffect(1.4)
                .tileBounce(state: item.status.state)
                .frame(width: 44, height: 44)
            if detail.isEmpty {
                HStack(spacing: 8) {
                    headingText
                    Spacer(minLength: 4)
                    VStack(alignment: .trailing, spacing: 4) {
                        mark
                        metaText
                    }
                }
            } else {
                VStack(alignment: .leading, spacing: 2) {
                    HStack(spacing: 8) {
                        headingText
                        Spacer(minLength: 4)
                        mark
                    }
                    HStack(spacing: 8) {
                        Text(detail.asText).foregroundStyle(.secondary).lineLimit(1)
                        Spacer(minLength: 4)
                        metaText
                    }
                    .font(.subheadline)
                }
            }
            Image(systemName: "chevron.right").font(.footnote.weight(.semibold)).foregroundStyle(.gray)
        }
        .truncationMode(.tail)
        .padding(.leading, 14)
        .padding(.trailing, 18)
        .frame(minHeight: secondary ? 64 : 70)
        .background(secondary ? AnyShapeStyle(.fill.quinary) : AnyShapeStyle(.fill.quaternary), in: shape)
        .overlay {
            if let stroke = borderColor {
                shape.strokeBorder(stroke, lineWidth: 1)
            }
        }
        .contentShape(shape)
    }

    private var borderColor: Color? {
        switch item.status.state {
        case "blocked": Color.attention.opacity(0.35)
        case "error": Color.red.opacity(0.35)
        default: nil
        }
    }

    private var headingText: some View {
        let heading = item.heading(title: title)
        let agentActive = host.agentState(for: item.block, at: now) != nil
        return Text(heading.isEmpty ? " " : heading.asText)
            .font(.body.weight(.medium))
            .foregroundStyle(secondary ? .secondary : .primary)
            .lineLimit(1)
            .accessibilityLabel(Text(AgentHighlight.accessibilityLabel(for: heading.asText, active: agentActive)))
    }

    @ViewBuilder private var metaText: some View {
        let ago = item.status.updated.map { Inbox.ago($0, now: now) }
        let parts = [showHost ? host.config.name : nil, ago].compactMap { $0 }.filter { !$0.isEmpty }
        if !parts.isEmpty {
            Text(verbatim: parts.joined(separator: " · "))
                .font(.subheadline)
                .foregroundStyle(.tertiary)
                .lineLimit(1)
        }
    }

    /// The program the record names when it is one known, else the block's.
    private var tile: Program {
        if let app = item.status.app, let p = Program.programs[app.lowercased()] { return p }
        return .of(host.blocks[item.block]?.program)
    }

    /// As the desktop's dot: the progress or the dots of work while
    /// working, else the dot of attention, red for an error.
    @ViewBuilder private var mark: some View {
        ProgramStatusMark(state: item.status.state, progress: item.status.progress, dotSize: 8, showDone: true)
    }
}

/// Compact, borderless two-tier row for the narrow iPad vertical sidebar
/// (IOS-043). Stacks heading, optional detail message, and host/project/time
/// metadata vertically so none of them get crushed on a single line.
private struct SidebarStatusRow: View {
    let host: Host
    let item: InboxItem
    let now: Date
    let secondary: Bool
    let showHost: Bool
    let selected: Bool
    let horizontalPadding: CGFloat

    private var title: String { host.title(item.window) }

    var body: some View {
        let content = item.sidebarContent(
            title: title,
            hostName: host.config.name,
            multiHost: showHost,
            now: now
        )
        let agentActive = host.agentState(for: item.block, at: now) != nil
        let shape = RoundedRectangle(cornerRadius: 14, style: .continuous)
        let agoOnLine1 = item.status.state == "done"
        let metaAgo = agoOnLine1 ? nil : content.ago
        let showSeparateMetaLine: Bool = {
            if content.detail != nil {
                return content.context != nil
            }
            return content.context != nil || metaAgo != nil
        }()

        VStack(alignment: .leading, spacing: 3) {
            HStack(spacing: 8) {
                ProgramTile(program: tile, scale: 1.05, plate: false)
                    .frame(width: 22, height: 17)
                    .overlay(alignment: .topTrailing) {
                        if host.isScheduled([item.block]) {
                            ScheduleTileBadge(size: 9.5)
                                .offset(x: 3, y: -3)
                        } else if item.status.state == "done" {
                            Circle()
                                .fill(Color.done)
                                .frame(width: 6, height: 6)
                                .offset(x: 2, y: -2)
                        } else {
                            AgentTileBadge(host: host, block: item.block)
                                .offset(x: 3, y: -3)
                        }
                    }
                    .tileBounce(state: item.status.state)
                    .frame(width: 22, height: 20)

                Text(content.heading.isEmpty ? " " : content.heading.asText)
                    .font(.subheadline.weight(selected ? .semibold : (secondary ? .regular : .medium)))
                    .foregroundStyle(selected ? Color.primary : (secondary ? Color.primary.opacity(0.86) : Color.primary))
                    .lineLimit(1)
                    .truncationMode(.tail)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .accessibilityLabel(Text(AgentHighlight.accessibilityLabel(for: content.heading.asText, active: agentActive)))

                trailingLine1(ago: agoOnLine1 ? content.ago : nil)
            }

            if let detail = content.detail {
                if showSeparateMetaLine {
                    Text(detail.asText)
                        .font(.caption)
                        .foregroundStyle(.secondary)
                        .lineLimit(secondary ? 1 : 2)
                        .truncationMode(.tail)
                        .padding(.leading, 30)
                } else {
                    HStack(spacing: 6) {
                        Text(detail.asText)
                            .font(.caption)
                            .foregroundStyle(.secondary)
                            .lineLimit(secondary ? 1 : 2)
                            .truncationMode(.tail)
                        Spacer(minLength: 4)
                        if let metaAgo {
                            Text(verbatim: metaAgo)
                                .font(.caption2)
                                .monospacedDigit()
                                .foregroundStyle(.tertiary)
                                .fixedSize()
                        }
                    }
                    .padding(.leading, 30)
                }
            }

            if showSeparateMetaLine {
                HStack(spacing: 6) {
                    if let context = content.context {
                        Text(verbatim: context)
                            .font(content.detail == nil ? .caption : .caption2)
                            .foregroundStyle(content.detail == nil ? .secondary : .tertiary)
                            .lineLimit(1)
                            .truncationMode(.tail)
                        if let metaAgo {
                            Spacer(minLength: 4)
                            Text(verbatim: metaAgo)
                                .font(.caption2)
                                .monospacedDigit()
                                .foregroundStyle(.tertiary)
                                .fixedSize()
                        }
                    } else if let metaAgo {
                        Text(verbatim: metaAgo)
                            .font(.caption2)
                            .monospacedDigit()
                            .foregroundStyle(.tertiary)
                            .fixedSize()
                    }
                }
                .padding(.leading, 30)
            }
        }
        .padding(.horizontal, horizontalPadding)
        .padding(.vertical, 8)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background {
            if selected {
                shape
                    .fill(Color.clear)
                    .glassEffect(.regular, in: shape)
            } else if let tint = attentionTint {
                shape.fill(tint)
            }
        }
        .overlay {
            if !selected, let stroke = borderColor {
                shape.strokeBorder(stroke, lineWidth: 1)
            }
        }
        .contentShape(shape)
    }

    @ViewBuilder private func trailingLine1(ago: String?) -> some View {
        switch item.status.state {
        case "working":
            ProgramStatusMark(state: "working", progress: item.status.progress, dotSize: 6.5)
                .fixedSize()
        case "blocked":
            Text("Waiting")
                .font(.caption2.weight(.semibold))
                .foregroundStyle(Color.attention)
                .fixedSize()
        case "error":
            Text("Failed")
                .font(.caption2.weight(.semibold))
                .foregroundStyle(.red)
                .fixedSize()
        default:
            if let ago {
                Text(verbatim: ago)
                    .font(.caption2)
                    .monospacedDigit()
                    .foregroundStyle(.tertiary)
                    .fixedSize()
            }
        }
    }

    private var attentionTint: Color? {
        switch item.status.state {
        case "blocked": Color.attention.opacity(0.08)
        case "error": Color.red.opacity(0.08)
        default: nil
        }
    }

    private var borderColor: Color? {
        switch item.status.state {
        case "blocked": Color.attention.opacity(0.28)
        case "error": Color.red.opacity(0.28)
        default: nil
        }
    }

    private var tile: Program {
        if let app = item.status.app, let p = Program.programs[app.lowercased()] { return p }
        return .of(host.blocks[item.block]?.program)
    }
}
