import SwiftUI
import UIKit

/// Live session picker shown in the main app when the user taps "Pick live session
/// in Rex Go…" or when a snapshot target is closed / unsupported
/// (docs/IOS-044-share-extension.md).
struct SharePickerSheet: View {
    let pending: ShareIntake.Pending
    let store: HostStore
    let onSelect: (TerminalTarget) -> Void
    let onCancel: () -> Void

    @State private var search = ""

    private struct LiveRow: Identifiable {
        let host: Host
        let session: String
        let block: String
        let title: String
        let project: String?
        let app: String?
        let state: String?
        let lastActive: Date?

        var id: String { "\(host.id.uuidString)|\(session)|\(block)" }
    }

    private var hasFiles: Bool { pending.manifest.hasFiles }

    private var allRows: [LiveRow] {
        let recents = ShareRecents.load()
        var rows: [LiveRow] = []
        for host in store.hosts {
            let inboxByBlock = Dictionary(
                Inbox.groups(host.inbox).flatMap(\.items).map { ($0.block, $0) },
                uniquingKeysWith: { first, _ in first }
            )
            for s in host.sessions {
                for w in s.view?.windows ?? [] {
                    guard let block = w.block ?? w.blockIDs.first else { continue }
                    let inboxItem = inboxByBlock[block]
                    let title = host.title(w)
                    let app = WidgetPublisher.program(inboxItem?.status.app, block: host.blocks[block]?.program)
                    let project = s.label.flatMap { $0.isEmpty ? nil : $0 }
                    let key = ShareRecents.compositeKey(host: host.id, session: s.id, block: block)
                    rows.append(LiveRow(
                        host: host,
                        session: s.id,
                        block: block,
                        title: title,
                        project: project,
                        app: app,
                        state: inboxItem?.status.state,
                        lastActive: recents[key]
                    ))
                }
            }
        }
        return rows
    }

    private var filteredRows: [LiveRow] {
        let q = search.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        guard !q.isEmpty else { return allRows }
        return allRows.filter { row in
            row.title.lowercased().contains(q)
                || row.host.config.name.lowercased().contains(q)
                || (row.project?.lowercased().contains(q) == true)
        }
    }

    private var recentRows: [LiveRow] {
        filteredRows
            .compactMap { row -> (LiveRow, Date)? in
                guard let d = row.lastActive else { return nil }
                return (row, d)
            }
            .sorted { $0.1 > $1.1 }
            .prefix(5)
            .map(\.0)
    }

    private var groupedByHost: [(host: Host, rows: [LiveRow])] {
        let byHost = Dictionary(grouping: filteredRows, by: { $0.host.id })
        return store.hosts.compactMap { host in
            guard let rows = byHost[host.id], !rows.isEmpty else { return nil }
            return (host, rows)
        }
    }

    var body: some View {
        NavigationStack {
            List {
                if let banner = pending.banner, !banner.isEmpty {
                    Section {
                        Label(banner, systemImage: "exclamationmark.circle.fill")
                            .font(.subheadline)
                            .foregroundStyle(.orange)
                    }
                }

                Section {
                    summaryRow
                }

                if allRows.isEmpty {
                    Section {
                        ContentUnavailableView {
                            Label("No Active Sessions", systemImage: "terminal")
                        } description: {
                            Text("Connect to a host or wait for hosts to come online.")
                        }
                    }
                } else {
                    if !recentRows.isEmpty {
                        Section("Recent") {
                            ForEach(recentRows) { row in
                                rowButton(row, showHost: true)
                            }
                        }
                    }

                    ForEach(groupedByHost, id: \.host.id) { group in
                        Section {
                            ForEach(group.rows) { row in
                                rowButton(row, showHost: false)
                            }
                        } header: {
                            HStack(spacing: 6) {
                                if let icon = group.host.config.icon {
                                    Image(systemName: icon)
                                }
                                Text(group.host.config.name)
                                if group.host.status != .online {
                                    Text(group.host.status == .connecting ? "Connecting…" : "Offline")
                                        .font(.caption2)
                                        .foregroundStyle(.secondary)
                                }
                            }
                        }
                    }
                }
            }
            .searchable(text: $search, prompt: "Search sessions")
            .navigationTitle("Send to Session")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button("Cancel") { onCancel() }
                }
            }
        }
    }

    @ViewBuilder
    private var summaryRow: some View {
        VStack(alignment: .leading, spacing: 6) {
            if !pending.manifest.items.isEmpty {
                let count = pending.manifest.items.count
                let label = count == 1 ? pending.manifest.items[0].name : String(localized: "\(count) items")
                Label(label, systemImage: pending.manifest.items.allSatisfy { $0.kind == .image } ? "photo.on.rectangle" : "doc.on.doc")
                    .font(.subheadline.weight(.medium))
            }
            if let text = pending.manifest.text, !text.isEmpty {
                Text(text)
                    .font(.subheadline)
                    .foregroundStyle(.secondary)
                    .lineLimit(2)
            }
        }
    }

    @ViewBuilder
    private func rowButton(_ row: LiveRow, showHost: Bool) -> some View {
        let uploadBlocked = hasFiles && row.host.status == .online && !row.host.canUpload
        Button {
            let target = TerminalTarget(
                host: row.host.id,
                session: row.session,
                block: row.block,
                title: row.title,
                explicit: true
            )
            onSelect(target)
        } label: {
            HStack(spacing: 12) {
                ProgramTile(program: Program.of(row.app), scale: 1.4)
                    .frame(width: 30, height: 24)
                VStack(alignment: .leading, spacing: 2) {
                    Text(row.title)
                        .foregroundStyle(uploadBlocked ? .secondary : .primary)
                        .lineLimit(1)
                    HStack(spacing: 6) {
                        if showHost { Text(row.host.config.name) }
                        if let project = row.project, project != row.title { Text(project) }
                        if uploadBlocked { Text("Uploads not supported") }
                    }
                    .font(.caption)
                    .foregroundStyle(.secondary)
                    .lineLimit(1)
                }
                Spacer()
                if let state = row.state {
                    Circle()
                        .fill(stateColor(state))
                        .frame(width: 8, height: 8)
                }
            }
            .contentShape(Rectangle())
        }
        .disabled(uploadBlocked)
    }

    private func stateColor(_ state: String) -> Color {
        switch state {
        case "blocked", "error": return .attention
        case "done": return .done
        case "working": return .secondary
        default: return .clear
        }
    }
}
