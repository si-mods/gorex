import SwiftUI
import UIKit

/// Secondary session-picker sheet presented inside the iOS Share Sheet
/// (docs/IOS-044-share-extension.md).
struct ShareSheetView: View {
    let extensionItems: [NSExtensionItem]
    let onOpenHostApp: (URL, @escaping @MainActor @Sendable (Bool) -> Void) -> Void
    let onCancel: () -> Void
    let onComplete: () -> Void

    @State private var payload: ExtractedShare?
    @State private var extractError: String?
    @State private var loading = true
    @State private var sending = false
    @State private var savedFallback = false
    @State private var note = ""
    @State private var search = ""
    @State private var snapshot: WidgetSnapshot?

    private static let staleThreshold: TimeInterval = 10 * 60

    private struct SessionRow: Identifiable {
        let host: WidgetSnapshot.Host
        let window: WidgetSnapshot.Window

        var id: String { "\(host.id.uuidString)|\(window.session)|\(window.block)" }
        var disabled: Bool { false }
    }

    private var hasFiles: Bool { payload?.hasFiles == true }

    private var isStale: Bool {
        guard let snapshot else { return true }
        return Date().timeIntervalSince(snapshot.written) >= Self.staleThreshold
    }

    private var allRows: [SessionRow] {
        guard let snapshot else { return [] }
        return snapshot.hosts.flatMap { host in
            (host.windows ?? []).map { SessionRow(host: host, window: $0) }
        }
    }

    private var filteredRows: [SessionRow] {
        let q = search.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        guard !q.isEmpty else { return allRows }
        return allRows.filter { row in
            row.window.title.lowercased().contains(q)
                || row.host.name.lowercased().contains(q)
                || (row.window.project?.lowercased().contains(q) == true)
        }
    }

    private var recentRows: [SessionRow] {
        let recents = ShareRecents.load()
        return filteredRows
            .compactMap { row -> (SessionRow, Date)? in
                let d = row.window.lastActive ?? recents[row.id]
                guard let d else { return nil }
                return (row, d)
            }
            .sorted { $0.1 > $1.1 }
            .prefix(5)
            .map(\.0)
    }

    private var hostsWithRows: [(host: WidgetSnapshot.Host, rows: [SessionRow])] {
        guard let snapshot else { return [] }
        let byHost = Dictionary(grouping: filteredRows, by: { $0.host.id })
        return snapshot.hosts.compactMap { host in
            guard let rows = byHost[host.id], !rows.isEmpty else { return nil }
            return (host, rows)
        }
    }

    var body: some View {
        NavigationStack {
            Group {
                if savedFallback {
                    fallbackView
                } else if loading {
                    VStack(spacing: 12) {
                        ProgressView()
                        Text("Preparing shared items…")
                            .font(.subheadline)
                            .foregroundStyle(.secondary)
                    }
                    .frame(maxWidth: .infinity, maxHeight: .infinity)
                } else if let extractError {
                    ContentUnavailableView {
                        Label("Can't Share", systemImage: "exclamationmark.triangle")
                    } description: {
                        Text(extractError)
                    } actions: {
                        Button("Close") { onCancel() }
                            .buttonStyle(.borderedProminent)
                    }
                } else if let payload {
                    contentList(payload: payload)
                }
            }
            .navigationTitle("Rex Go")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button("Cancel") {
                        if let id = payload?.id {
                            ShareStore.shared.remove(id: id)
                        }
                        onCancel()
                    }
                    .disabled(sending)
                }
            }
        }
        .task {
            snapshot = WidgetSnapshot.url.flatMap(WidgetSnapshot.read)
            do {
                payload = try await ShareExtractor.extract(from: extensionItems)
            } catch {
                extractError = error.localizedDescription
            }
            loading = false
        }
    }

    private var fallbackView: some View {
        ContentUnavailableView {
            Label("Saved for Rex Go", systemImage: "checkmark.circle.fill")
        } description: {
            Text("Open Rex Go to finish sending your shared items.")
        } actions: {
            Button("Done") { onComplete() }
                .buttonStyle(.borderedProminent)
        }
    }

    @ViewBuilder
    private func contentList(payload: ExtractedShare) -> some View {
        List {
            Section {
                previewCard(payload: payload)
                TextField("Add a message (optional)", text: $note, axis: .vertical)
                    .lineLimit(1...3)
            }

            if isStale {
                Section {
                    Button {
                        handoff(payload: payload, target: nil)
                    } label: {
                        HStack(spacing: 10) {
                            Image(systemName: "arrow.up.right.square")
                                .foregroundStyle(.tint)
                            VStack(alignment: .leading, spacing: 2) {
                                Text("Pick live session in Rex Go…")
                                    .font(.body.weight(.medium))
                                if let written = snapshot?.written {
                                    Text("Session list updated \(written, style: .relative) ago")
                                        .font(.caption)
                                        .foregroundStyle(.secondary)
                                } else {
                                    Text("Open Rex Go to load your active sessions")
                                        .font(.caption)
                                        .foregroundStyle(.secondary)
                                }
                            }
                            Spacer()
                            Image(systemName: "chevron.right")
                                .font(.caption.weight(.semibold))
                                .foregroundStyle(.tertiary)
                        }
                    }
                    .disabled(sending)
                }
            }

            if !recentRows.isEmpty {
                Section("Recent") {
                    ForEach(recentRows) { row in
                        sessionButton(row: row, payload: payload, showHost: true)
                    }
                }
            }

            ForEach(hostsWithRows, id: \.host.id) { group in
                Section {
                    ForEach(group.rows) { row in
                        sessionButton(row: row, payload: payload, showHost: false)
                    }
                } header: {
                    HStack(spacing: 6) {
                        if let icon = group.host.icon {
                            Image(systemName: icon)
                        }
                        Text(group.host.name)
                        if !group.host.online {
                            Text("Offline")
                                .font(.caption2)
                                .foregroundStyle(.secondary)
                        }
                    }
                }
            }

            if !isStale {
                Section {
                    Button {
                        handoff(payload: payload, target: nil)
                    } label: {
                        Label("Pick live session in Rex Go…", systemImage: "arrow.up.right.square")
                    }
                    .disabled(sending)
                }
            }
        }
        .searchable(text: $search, placement: .navigationBarDrawer(displayMode: .always), prompt: "Search sessions")
        .overlay {
            if sending {
                ProgressView()
                    .padding(20)
                    .background(.regularMaterial, in: RoundedRectangle(cornerRadius: 12))
            }
        }
    }

    @ViewBuilder
    private func previewCard(payload: ExtractedShare) -> some View {
        VStack(alignment: .leading, spacing: 8) {
            if !payload.imageURLs.isEmpty {
                HStack(spacing: 8) {
                    ForEach(Array(payload.imageURLs.prefix(4).enumerated()), id: \.offset) { _, url in
                        if let uiImage = UIImage(contentsOfFile: url.path) {
                            Image(uiImage: uiImage)
                                .resizable()
                                .scaledToFill()
                                .frame(width: 56, height: 56)
                                .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
                        }
                    }
                    if payload.imageURLs.count > 4 {
                        Text("+\(payload.imageURLs.count - 4)")
                            .font(.subheadline.weight(.semibold))
                            .foregroundStyle(.secondary)
                            .frame(width: 44, height: 56)
                            .background(.secondary.opacity(0.12), in: RoundedRectangle(cornerRadius: 8, style: .continuous))
                    }
                }
            }

            let fileItems = payload.items.filter { $0.kind == .file }
            ForEach(Array(fileItems.prefix(3).enumerated()), id: \.offset) { _, item in
                HStack(spacing: 8) {
                    Image(systemName: "doc.fill")
                        .foregroundStyle(.secondary)
                    Text(item.name)
                        .font(.subheadline)
                        .lineLimit(1)
                    Spacer()
                    Text(ByteCountFormatter.string(fromByteCount: item.size, countStyle: .file))
                        .font(.caption)
                        .foregroundStyle(.secondary)
                }
            }
            if fileItems.count > 3 {
                Text("+\(fileItems.count - 3) more files")
                    .font(.caption)
                    .foregroundStyle(.secondary)
            }

            if let text = payload.text, !text.isEmpty {
                Text(text)
                    .font(.subheadline)
                    .foregroundStyle(.secondary)
                    .lineLimit(2)
            }
        }
        .padding(.vertical, 2)
    }

    @ViewBuilder
    private func sessionButton(row: SessionRow, payload: ExtractedShare, showHost: Bool) -> some View {
        let uploadBlocked = hasFiles && row.host.canUpload == false
        Button {
            let target = ShareManifest.Target(host: row.host.id, session: row.window.session, block: row.window.block)
            handoff(payload: payload, target: target)
        } label: {
            HStack(spacing: 12) {
                ProgramTile(program: Program.of(row.window.app), scale: 1.4)
                    .frame(width: 30, height: 24)
                VStack(alignment: .leading, spacing: 2) {
                    Text(row.window.title)
                        .font(.body)
                        .foregroundStyle(uploadBlocked ? .secondary : .primary)
                        .lineLimit(1)
                    HStack(spacing: 6) {
                        if showHost {
                            Text(row.host.name)
                        }
                        if let project = row.window.project, !project.isEmpty, project != row.window.title {
                            Text(project)
                        }
                        if uploadBlocked {
                            Text("Uploads not supported")
                        }
                    }
                    .font(.caption)
                    .foregroundStyle(.secondary)
                    .lineLimit(1)
                }
                Spacer()
                if let state = row.window.state {
                    Circle()
                        .fill(stateColor(state))
                        .frame(width: 8, height: 8)
                }
            }
            .contentShape(Rectangle())
        }
        .disabled(sending || uploadBlocked)
    }

    private func stateColor(_ state: String) -> Color {
        switch state {
        case "blocked", "error": return .attention
        case "done": return .done
        case "working": return .secondary
        default: return .clear
        }
    }

    private func handoff(payload: ExtractedShare, target: ShareManifest.Target?) {
        guard !sending else { return }
        sending = true

        let trimmedNote = note.trimmingCharacters(in: .whitespacesAndNewlines)
        let combinedText: String? = {
            switch (trimmedNote.isEmpty ? nil : trimmedNote, payload.text) {
            case let (n?, t?): return "\(n)\n\(t)"
            case let (n?, nil): return n
            case let (nil, t?): return t
            case (nil, nil): return nil
            }
        }()
        let mode: ShareManifest.Mode = (target != nil && !trimmedNote.isEmpty) ? .send : .compose
        let manifest = ShareManifest(
            created: Date(),
            target: target,
            mode: mode,
            text: combinedText,
            items: payload.items
        )

        do {
            try ShareStore.shared.write(manifest, id: payload.id)
        } catch {
            extractError = error.localizedDescription
            sending = false
            return
        }

        let url = ShareDeepLink(id: payload.id).url
        onOpenHostApp(url) { opened in
            if opened {
                onComplete()
            } else {
                sending = false
                savedFallback = true
            }
        }
    }
}
