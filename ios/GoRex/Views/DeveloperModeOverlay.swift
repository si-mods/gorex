import SwiftUI
import UIKit

/// Shared palette and status indicator for the Developer Mode pill and card.
private enum DeveloperModeStyle {
    static let amber = Color(red: 0.92, green: 0.68, blue: 0.30)
    static let green = Color(red: 0.36, green: 0.85, blue: 0.48)
    static let red = Color(red: 0.96, green: 0.38, blue: 0.38)

    static func toneColor(_ tone: DeveloperModeSummary.Tone) -> Color {
        switch tone {
        case .ready: green
        case .reconnecting: amber
        case .offline: red
        case .idle: .secondary
        }
    }

    static func hostColor(_ status: Host.DevStatus) -> Color {
        switch status {
        case .ready: green
        case .reconnecting, .connecting: amber
        case .offline: red
        }
    }

    static func statusDot(color: Color, halo: Bool) -> some View {
        ZStack {
            if halo {
                Circle()
                    .fill(color.opacity(0.28))
                    .frame(width: 16, height: 16)
            }
            Circle()
                .fill(color)
                .frame(width: 8, height: 8)
        }
        .frame(width: halo ? 16 : 8, height: halo ? 16 : 8)
    }
}

/// 44 pt Developer Mode glass pill button. On iPhone (`compact: true`) it
/// renders a minimal status badge without host counts or chevron (e.g. `30m`,
/// `12ms`, or a 44×44 status dot circle) inline in the home header row; on iPad
/// (`compact: false`) it renders the full summary in the top-trailing chrome bar.
struct DeveloperModePillButton: View {
    var compact: Bool = false
    var horizontalPadding: CGFloat = 16
    var trailingInset: CGFloat = 0
    let onTap: () -> Void

    @Environment(HostStore.self) private var store

    private var needsLiveTick: Bool {
        store.hosts.contains { $0.devStatus == .reconnecting || $0.devStatus == .connecting }
    }

    var body: some View {
        Group {
            if needsLiveTick {
                TimelineView(.periodic(from: .now, by: 0.1)) { context in
                    pill(summary: DeveloperModeSummary.compute(hosts: store.hosts, now: context.date))
                }
            } else {
                pill(summary: DeveloperModeSummary.compute(hosts: store.hosts, now: .now))
            }
        }
    }

    private func pill(summary: DeveloperModeSummary) -> some View {
        let primary = compact ? summary.compactText : summary.primaryText
        let secondary = compact ? nil : summary.secondaryText
        let hasText = primary != nil || secondary != nil
        return Button(action: onTap) {
            HStack(spacing: compact ? 6 : 8) {
                DeveloperModeStyle.statusDot(color: DeveloperModeStyle.toneColor(summary.tone), halo: true)
                if let primary {
                    Text(primary)
                        .font(.system(size: 13, weight: .semibold).monospacedDigit())
                        .foregroundStyle(.primary)
                }
                if let secondary {
                    Text(secondary)
                        .font(.system(size: 13, weight: .regular).monospacedDigit())
                        .foregroundStyle(.secondary)
                }
                if !compact {
                    Image(systemName: "chevron.down")
                        .font(.system(size: 11, weight: .semibold))
                        .foregroundStyle(.secondary)
                }
            }
            .lineLimit(1)
            .padding(.horizontal, hasText ? horizontalPadding : 0)
            .frame(minWidth: 44, minHeight: 44, maxHeight: 44)
            .glassEffect(.regular.interactive(), in: .capsule)
        }
        .buttonStyle(.plain)
        .padding(.trailing, trailingInset)
        .accessibilityIdentifier("developer-mode-pill")
    }
}

/// Floating Developer Mode HUD for iPad and unfolded Duo: collapses to a 44 pt
/// glass pill at the trailing end of the top chrome bar and expands into
/// `DeveloperModeCardView`.
struct DeveloperModeOverlay: View {
    var trailingInset: CGFloat = 12
    var pillHorizontalPadding: CGFloat = 16

    @State private var expanded = false

    var body: some View {
        Group {
            if expanded {
                DeveloperModeCardView {
                    withAnimation(.spring(duration: 0.26, bounce: 0.12)) {
                        expanded = false
                    }
                }
                .transition(.opacity.combined(with: .scale(scale: 0.96, anchor: .topTrailing)))
            } else {
                DeveloperModePillButton(
                    compact: false,
                    horizontalPadding: pillHorizontalPadding,
                    trailingInset: trailingInset
                ) {
                    withAnimation(.spring(duration: 0.28, bounce: 0.14)) {
                        expanded = true
                    }
                }
                .transition(.opacity.combined(with: .scale(scale: 0.96, anchor: .topTrailing)))
            }
        }
    }
}

/// Expanded live Developer Mode diagnostics card: network path summary,
/// Built-in Tailscale status, per-host status/RTT, scrolling event log, and
/// Share/Copy/Clear.
struct DeveloperModeCardView: View {
    let onCollapse: () -> Void

    @Environment(HostStore.self) private var store
    @Environment(\.colorScheme) private var colorScheme
    @AppStorage(TailnetSettings.onKey) private var tailnetOn = false
    @State private var diagnostics = NetworkDiagnostics()
    @State private var copied = false

    private let logStore = ConnectionLog.store
    private let tailnet = TailnetEngine.shared

    var body: some View {
        TimelineView(.periodic(from: .now, by: 0.1)) { context in
            let summary = DeveloperModeSummary.compute(hosts: store.hosts, now: context.date)
            expandedCard(summary: summary, now: context.date)
        }
        .onAppear { diagnostics.start() }
        .onDisappear { diagnostics.stop() }
        .task {
            while !Task.isCancelled {
                await pingConnectedHosts()
                try? await Task.sleep(for: .seconds(5))
            }
        }
        .task(id: copied) {
            guard copied else { return }
            try? await Task.sleep(for: .seconds(1.5))
            copied = false
        }
        .sensoryFeedback(.success, trigger: copied) { _, new in new }
    }

    private func expandedCard(summary: DeveloperModeSummary, now: Date) -> some View {
        let networkLine = diagnostics.snapshot.summaryLine(
            now: now,
            tailnetOn: tailnetOn,
            tailnetState: tailnet.status.state,
            tailnetIP: tailnet.status.ips?.first
        )
        let tailnetRow = TailnetDiagnosticRow.compute(
            enabled: tailnetOn,
            state: tailnet.status.state,
            signingIn: tailnet.signingIn,
            hasAuthURL: tailnet.status.auth_url != nil,
            loginSheetOpen: tailnet.loginSheetOpen,
            ip: tailnet.status.ips?.first,
            tailnetName: tailnet.status.suffix,
            failure: tailnet.failure ?? tailnet.status.error
        )
        let entries = logStore.entries
        let report = makeReport(networkLine: networkLine, tailnetRow: tailnetRow, entries: entries, now: now)

        return VStack(alignment: .leading, spacing: 12) {
            // Header row
            HStack(spacing: 8) {
                DeveloperModeStyle.statusDot(color: DeveloperModeStyle.toneColor(summary.tone), halo: true)
                Text(summary.primaryText)
                    .font(.system(size: 15, weight: .semibold))
                    .foregroundStyle(.primary)
                if let secondary = summary.secondaryText {
                    Text(secondary)
                        .font(.system(size: 15, weight: .regular).monospacedDigit())
                        .foregroundStyle(.secondary)
                }
                Spacer(minLength: 8)
                Button(action: onCollapse) {
                    Image(systemName: "chevron.up")
                        .font(.system(size: 12, weight: .semibold))
                        .foregroundStyle(.secondary)
                        .frame(width: 28, height: 28)
                        .background(Color.primary.opacity(0.10), in: Circle())
                }
                .buttonStyle(.plain)
                .accessibilityLabel("Collapse Developer Mode")
                .accessibilityIdentifier("developer-mode-collapse")
            }

            // Network path summary
            Text(networkLine)
                .font(.system(size: 12).monospacedDigit())
                .foregroundStyle(.secondary)
                .lineSpacing(2)
                .fixedSize(horizontal: false, vertical: true)

            // Built-in Tailscale + hosts list card
            if tailnetRow != nil || !store.hosts.isEmpty {
                VStack(spacing: 0) {
                    if let tailnetRow {
                        tailnetStatusRow(tailnetRow)
                        if !store.hosts.isEmpty {
                            Divider().overlay(Color.primary.opacity(0.08))
                        }
                    }
                    ForEach(Array(store.hosts.enumerated()), id: \.element.id) { index, host in
                        if index > 0 {
                            Divider().overlay(Color.primary.opacity(0.08))
                        }
                        hostRow(host, now: now)
                    }
                }
                .background(
                    Color.primary.opacity(colorScheme == .dark ? 0.055 : 0.04),
                    in: RoundedRectangle(cornerRadius: 14, style: .continuous)
                )
                .overlay(
                    RoundedRectangle(cornerRadius: 14, style: .continuous)
                        .strokeBorder(Color.primary.opacity(0.08), lineWidth: 0.5)
                )
            }

            // Live connection log (newest first)
            ScrollView {
                if entries.isEmpty {
                    Text("No connection events yet.")
                        .font(.system(size: 11, design: .monospaced))
                        .foregroundStyle(.secondary)
                        .frame(maxWidth: .infinity, alignment: .leading)
                        .padding(.vertical, 4)
                } else {
                    LazyVStack(alignment: .leading, spacing: 6) {
                        ForEach(entries.reversed()) { entry in
                            HStack(alignment: .top, spacing: 10) {
                                Text(entry.shortTime)
                                    .font(.system(size: 11, design: .monospaced))
                                    .foregroundStyle(.secondary)
                                    .frame(width: 68, alignment: .leading)
                                Text(entry.message)
                                    .font(.system(size: 11, design: .monospaced))
                                    .foregroundStyle(.primary.opacity(0.88))
                                    .fixedSize(horizontal: false, vertical: true)
                                    .frame(maxWidth: .infinity, alignment: .leading)
                            }
                        }
                    }
                    .padding(.vertical, 2)
                }
            }
            .frame(maxHeight: 140)

            // Bottom action bar: Share / Copy / Clear
            HStack(spacing: 10) {
                ShareLink(item: report) {
                    Label("Share", systemImage: "square.and.arrow.up")
                        .font(.system(size: 14, weight: .medium))
                        .foregroundStyle(.primary)
                        .frame(maxWidth: .infinity, minHeight: 42)
                        .background(
                            Color.primary.opacity(colorScheme == .dark ? 0.11 : 0.07),
                            in: RoundedRectangle(cornerRadius: 12, style: .continuous)
                        )
                }
                .buttonStyle(.plain)
                .accessibilityIdentifier("developer-mode-share")

                Button {
                    UIPasteboard.general.string = report
                    copied = true
                } label: {
                    Label(copied ? "Copied" : "Copy", systemImage: copied ? "checkmark" : "doc.on.doc")
                        .font(.system(size: 14, weight: .medium))
                        .foregroundStyle(.primary)
                        .frame(maxWidth: .infinity, minHeight: 42)
                        .background(
                            Color.primary.opacity(colorScheme == .dark ? 0.11 : 0.07),
                            in: RoundedRectangle(cornerRadius: 12, style: .continuous)
                        )
                }
                .buttonStyle(.plain)
                .accessibilityIdentifier("developer-mode-copy")

                Button {
                    ConnectionLog.clear()
                } label: {
                    Text("Clear")
                        .font(.system(size: 14, weight: .medium))
                        .foregroundStyle(DeveloperModeStyle.red)
                        .frame(maxWidth: .infinity, minHeight: 42)
                        .background(
                            DeveloperModeStyle.red.opacity(colorScheme == .dark ? 0.16 : 0.12),
                            in: RoundedRectangle(cornerRadius: 12, style: .continuous)
                        )
                }
                .buttonStyle(.plain)
                .accessibilityIdentifier("developer-mode-clear")
            }
        }
        .padding(.horizontal, 14)
        .padding(.vertical, 12)
        .frame(maxWidth: 440)
        .background {
            RoundedRectangle(cornerRadius: 22, style: .continuous)
                .fill(.ultraThinMaterial)
                .overlay(
                    RoundedRectangle(cornerRadius: 22, style: .continuous)
                        .fill(colorScheme == .dark
                            ? Color(red: 0.11, green: 0.12, blue: 0.14).opacity(0.72)
                            : Color(.systemBackground).opacity(0.65))
                )
        }
        .overlay(
            RoundedRectangle(cornerRadius: 22, style: .continuous)
                .strokeBorder(Color.primary.opacity(colorScheme == .dark ? 0.16 : 0.10), lineWidth: 0.5)
        )
        .shadow(color: .black.opacity(colorScheme == .dark ? 0.35 : 0.12), radius: 18, y: 8)
        .padding(.horizontal, 12)
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("developer-mode-panel")
    }

    private func tailnetStatusRow(_ row: TailnetDiagnosticRow) -> some View {
        HStack(spacing: 12) {
            DeveloperModeStyle.statusDot(color: DeveloperModeStyle.toneColor(row.tone), halo: false)
            VStack(alignment: .leading, spacing: 2) {
                Text("Built-in Tailscale")
                    .font(.system(size: 15, weight: .semibold))
                    .foregroundStyle(.primary)
                    .lineLimit(1)
                Text(row.subtitle)
                    .font(.system(size: 12).monospacedDigit())
                    .foregroundStyle(.secondary)
                    .lineLimit(1)
            }
            Spacer(minLength: 8)
            if let metric = row.metric {
                Text(metric)
                    .font(.system(size: 13, weight: .medium).monospacedDigit())
                    .foregroundStyle(DeveloperModeStyle.toneColor(row.tone))
            }
        }
        .padding(.horizontal, 14)
        .padding(.vertical, 10)
        .accessibilityIdentifier("developer-mode-tailnet-row")
    }

    private func hostRow(_ host: Host, now: Date) -> some View {
        let metric = hostMetric(host, now: now)
        return HStack(spacing: 12) {
            DeveloperModeStyle.statusDot(color: DeveloperModeStyle.hostColor(host.devStatus), halo: false)
            VStack(alignment: .leading, spacing: 2) {
                Text(host.config.name)
                    .font(.system(size: 15, weight: .semibold))
                    .foregroundStyle(.primary)
                    .lineLimit(1)
                Text(hostSubtitle(host, now: now))
                    .font(.system(size: 12).monospacedDigit())
                    .foregroundStyle(.secondary)
                    .lineLimit(1)
            }
            Spacer(minLength: 8)
            if let metric {
                Text(metric.text)
                    .font(.system(size: 14, weight: .medium).monospacedDigit())
                    .foregroundStyle(metric.color)
            }
        }
        .padding(.horizontal, 14)
        .padding(.vertical, 10)
    }

    private func hostSubtitle(_ host: Host, now: Date) -> String {
        switch host.devStatus {
        case .ready:
            if host.isDemo { return "demo" }
            if let ms = host.connectDurationMs { return "connect \(ms) ms" }
            return "ready"
        case .reconnecting:
            let elapsed = host.reconnectSince.map { DeveloperModeSummary.formatDuration(now.timeIntervalSince($0)) } ?? "0.0s"
            return "reconnecting \(elapsed)"
        case .connecting:
            let elapsed = host.reconnectSince.map { DeveloperModeSummary.formatDuration(now.timeIntervalSince($0)) } ?? "0.0s"
            return "connecting \(elapsed)"
        case .offline:
            if case .offline(let why) = host.status, !why.isEmpty { return why }
            return "offline"
        }
    }

    private func hostMetric(_ host: Host, now: Date) -> (text: String, color: Color)? {
        switch host.devStatus {
        case .ready:
            if let ms = host.pingMs { return ("\(ms) ms", .primary) }
            if host.isDemo { return ("0 ms", .primary) }
            return nil
        case .reconnecting, .connecting:
            let elapsed = host.reconnectSince.map { DeveloperModeSummary.formatDuration(now.timeIntervalSince($0)) } ?? "0.0s"
            return (elapsed, DeveloperModeStyle.amber)
        case .offline:
            return nil
        }
    }

    private func pingConnectedHosts() async {
        let connections = store.hosts.compactMap { $0.status == .online ? $0.control : nil }
        await withTaskGroup(of: Void.self) { group in
            for c in connections {
                group.addTask { _ = await c.measurePing() }
            }
        }
    }

    private func makeReport(
        networkLine: String,
        tailnetRow: TailnetDiagnosticRow?,
        entries: [ConnectionLog.Entry],
        now: Date
    ) -> String {
        let build = Bundle.main.infoDictionary?["CFBundleVersion"] as? String ?? "0"
        let system = "\(UIDevice.current.systemName) \(UIDevice.current.systemVersion)"
        return DeveloperModeSummary.diagnosticReport(
            version: Bundle.main.version,
            build: build,
            system: system,
            networkLine: networkLine,
            hosts: store.hosts,
            entries: entries,
            tailnet: tailnetRow,
            now: now
        )
    }
}
