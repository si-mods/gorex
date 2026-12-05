import ActivityKit
import SafariServices
import SwiftUI
import UserNotifications

/// Settings, as Rex's iPhone app lays them out: cards of rows that open a
/// page each, the client's label, and a search over the rows' titles.
struct SettingsView: View {
    @Environment(HostStore.self) private var store
    @Environment(\.dismiss) private var dismiss
    @AppStorage("scheme") private var scheme = "dark"
    @AppStorage("theme") private var theme = TerminalTheme.standard
    @AppStorage("clientLabel") private var label = ""
    @AppStorage(TailnetSettings.onKey) private var tailnet = false
    @AppStorage(RemoteControl.key) private var remoteControl = true
    @State private var query = ""
    /// The icon on the Home Screen, for the row to name; the page changes it.
    @State private var appIcon = AppIcon.current

    private struct Item: Identifiable {
        let title: LocalizedStringResource
        let icon: AnyView
        var value: String?
        /// Built when the row is opened, not when Settings draws.
        let page: () -> AnyView
        var id: String { title.key }
    }

    private var cards: [[Item]] {
        let version = Bundle.main.version
        let build = Bundle.main.object(forInfoDictionaryKey: "CFBundleVersion") as? String ?? ""
        return [
            [Item(title: "General", icon: tile("gearshape.fill", .gray),
                  value: String(localized: remoteControl ? "On" : "Off"),
                  page: { AnyView(GeneralSettings()) }),
             Item(title: "Themes", icon: tile("paintpalette.fill", .pink), value: theme.isEmpty ? String(localized: "Host Colors") : theme,
                  page: { AnyView(Themes(selection: $theme)) }),
             Item(title: "App Icon", icon: AnyView(appIcon.image(size: 30)), value: String(localized: appIcon.title),
                  page: { AnyView(AppIconView(current: $appIcon)) })],
            [Item(title: "Terminal", icon: tile("apple.terminal.fill", .gray), page: { AnyView(TerminalSettings()) }),
             Item(title: "Speech Recognition", icon: tile("waveform", .indigo),
                  value: Dictation.shared.model.name,
                  page: { AnyView(SpeechRecognitionSettings()) }),
             Item(title: "Remote Hosts", icon: tile("globe", .orange), page: { AnyView(RemoteHostsView()) }),
             Item(title: "SSH Keys", icon: tile("key.fill", .teal),
                  value: SSHKeyStore.shared.keys.isEmpty ? nil : "\(SSHKeyStore.shared.keys.count)",
                  page: { AnyView(SSHKeysView()) }),
             Item(title: "Tailscale", icon: AnyView(TailscaleGlyph.tile()),
                  value: String(localized: tailnet ? "On · Rex Go Only" : "Off"), page: { AnyView(TailscaleView()) }),
             Item(title: "Share on Hotspot", icon: tile("personalhotspot", .green),
                  value: String(localized: HotspotShare.shared.isSharing ? "On" : "Off"), page: { AnyView(HotspotShareView()) })],
            [Item(title: "Features", icon: tile("sparkles", .blue), page: { AnyView(FeaturesView()) }),
             Item(title: "About", icon: tile("info.circle.fill", .gray),
                  value: "\(version) (\(build))", page: { AnyView(AboutView(version: version, build: build, icon: appIcon)) }),
             Item(title: "Developer", icon: tile("wrench.and.screwdriver.fill", .orange),
                  page: { AnyView(DeveloperView(version: version, build: build)) })],
        ]
    }

    var body: some View {
        let shown = cards.map { $0.filter { matches($0.title) } }.filter { !$0.isEmpty }
        NavigationStack {
            List {
                if matches("Interface") {
                    Section {
                        // A segmented picker shows no label of its own: the row says what it sets.
                        // With large text it goes under the title rather than past the edge.
                        ViewThatFits(in: .horizontal) {
                            SettingsRow(icon: tile("circle.lefthalf.filled", .indigo), title: "Interface") {
                                interfacePicker.fixedSize()
                            }
                            VStack(alignment: .leading, spacing: 10) {
                                SettingsRow(icon: tile("circle.lefthalf.filled", .indigo), title: "Interface") { EmptyView() }
                                interfacePicker
                            }
                        }
                        .listRowBackground(Color.card)
                    }
                }
                ForEach(Array(shown.enumerated()), id: \.offset) { _, items in
                    Section {
                        ForEach(items) { item in
                            NavigationLink { item.page() } label: {
                                SettingsRow(icon: item.icon, title: item.title) {
                                    if let v = item.value { Text(v).foregroundStyle(.secondary).lineLimit(1) }
                                }
                            }
                            .listRowBackground(Color.card)
                        }
                    }
                }
                if matches("Notifications") || matches("Live Activities") {
                    NotificationsSection(showNotifications: matches("Notifications"),
                                         showLiveActivities: matches("Live Activities"))
                }
                if matches("Label") {
                    Section("Client Info") {
                        SettingsRow(icon: nil, title: "Label") {
                            TextField(ControlConnection.label, text: $label)
                                .multilineTextAlignment(.trailing)
                                .foregroundStyle(.secondary)
                                .autocorrectionDisabled()
                                .submitLabel(.done)
                                .onSubmit(sendLabel)
                        }
                        .listRowBackground(Color.card)
                    }
                }
            }
            .scrollContentBackground(.hidden)
            .background(Color.page)
            .overlay { if shown.isEmpty && !matches("Label") && !matches("Interface") && !matches("Notifications") && !matches("Live Activities") { ContentUnavailableView.search(text: query) } }
            .searchable(text: $query, prompt: "Search Settings")
            .textInputAutocapitalization(.never)
            .autocorrectionDisabled()
            .navigationTitle("Settings")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button("Close", systemImage: "xmark", role: .close) { dismiss() }
                }
                DefaultToolbarItem(kind: .search, placement: .bottomBar)
            }
        }
        // A sheet keeps its own scheme: change it here too.
        .preferredColorScheme(GoRexApp.colorScheme(scheme))
    }

    /// The Interface choice. A stored value it does not know shows as
    /// System, as GoRexApp.colorScheme follows the system for it.
    private var interfacePicker: some View {
        let shown = Binding<String> {
            ["system", "light", "dark"].contains(scheme) ? scheme : "system"
        } set: {
            scheme = $0
        }
        return Picker("Interface", selection: shown) {
            Text("System").tag("system")
            Text("Light").tag("light")
            Text("Dark").tag("dark")
        }
        .pickerStyle(.segmented)
        .labelsHidden()
    }

    private func matches(_ title: LocalizedStringResource) -> Bool {
        query.isEmpty || String(localized: title).localizedCaseInsensitiveContains(query)
    }

    /// Tells the connected servers the new label, which later hellos carry.
    private func sendLabel() {
        let l = ControlConnection.label
        for h in store.hosts {
            Task { _ = try? await h.control?.call("client.set_label", ["label": l]) }
        }
    }

    private func tile(_ symbol: String, _ color: Color) -> AnyView {
        AnyView(SettingsTile(color: color) { Image(systemName: symbol).font(.system(size: 17, weight: .medium)) })
    }
}

/// A row's icon as the Settings app draws one: white content on a tile of
/// a color, 30 points, or larger with the corners in proportion.
struct SettingsTile<Content: View>: View {
    let color: Color
    var size: CGFloat = 30
    @ViewBuilder let content: Content

    var body: some View {
        content.foregroundStyle(.white)
            .frame(width: size, height: size)
            .background(color, in: RoundedRectangle(cornerRadius: size * 7 / 30, style: .continuous))
    }
}

/// Notifications and Live Activities: whether the app may post notifications
/// (system state) and whether Live Activities are enabled (in-app toggle, or
/// system state when disabled in iOS Settings). Both refresh on appear and
/// when the app becomes active again.
private struct NotificationsSection: View {
    let showNotifications: Bool
    let showLiveActivities: Bool
    @Environment(HostStore.self) private var store
    @Environment(\.scenePhase) private var phase
    @Environment(\.openURL) private var openURL
    @AppStorage(TerminalLive.enabledKey) private var liveActivities = true
    @State private var status: UNAuthorizationStatus?
    @State private var systemLiveActivities = ActivityAuthorizationInfo().areActivitiesEnabled

    var body: some View {
        Section {
            if showNotifications {
                SettingsRow(icon: nil, title: "Notifications") {
                    switch status {
                    case .denied:
                        Button("Open Settings") {
                            if let url = URL(string: UIApplication.openNotificationSettingsURLString) { openURL(url) }
                        }
                    case .notDetermined:
                        Button("Turn On") {
                            Task {
                                await Notifier.shared.requestAuthorization()
                                await refresh()
                            }
                        }
                    case .authorized, .provisional, .ephemeral:
                        Text("On").foregroundStyle(.secondary)
                    default:
                        EmptyView()
                    }
                }
                .listRowBackground(Color.card)
            }
            if showLiveActivities {
                if systemLiveActivities {
                    Toggle("Live Activities", isOn: $liveActivities)
                        .listRowBackground(Color.card)
                        .onChange(of: liveActivities) { _, on in
                            TerminalLive.shared.setEnabled(on)
                            for h in store.hosts { h.refreshPushRegistration() }
                        }
                } else {
                    SettingsRow(icon: nil, title: "Live Activities") {
                        Button("Open Settings") {
                            if let url = URL(string: UIApplication.openSettingsURLString) { openURL(url) }
                        }
                    }
                    .listRowBackground(Color.card)
                }
            }
        } footer: {
            if (showNotifications && status == .denied) || showLiveActivities {
                VStack(alignment: .leading, spacing: 4) {
                    if showNotifications && status == .denied {
                        Text("Notifications are off")
                    }
                    if showLiveActivities {
                        if !systemLiveActivities {
                            Text("Live Activities are off in iOS Settings")
                        } else {
                            Text("Show the active terminal in the Dynamic Island and on the Lock Screen.")
                        }
                    }
                }
            }
        }
        .task { await refresh() }
        .onChange(of: phase) { _, p in
            if p == .active { Task { await refresh() } }
        }
    }

    private func refresh() async {
        status = await UNUserNotificationCenter.current().notificationSettings().authorizationStatus
        systemLiveActivities = ActivityAuthorizationInfo().areActivitiesEnabled
    }
}

/// A settings row: an icon, a title, and what goes on the right.
private struct SettingsRow<Trailing: View>: View {
    let icon: AnyView?
    let title: LocalizedStringResource
    @ViewBuilder let trailing: Trailing

    var body: some View {
        HStack(spacing: 14) {
            if let icon { icon.accessibilityHidden(true) }
            Text(title).alignmentGuide(.listRowSeparatorLeading) { $0[.leading] }
            Spacer(minLength: 12)
            trailing
        }
    }
}

/// The terminal's themes, after rootshell's ThemeSettingsView: a preview
/// of the one chosen, a filter by its background, a search, and a swatch of
/// each one's colors. "" keeps the host's colors.
private struct Themes: View {
    @Binding var selection: String
    @State private var query = ""
    /// Light themes, dark ones, or all of them.
    @State private var light: Bool?

    var body: some View {
        let shown = TerminalTheme.all.filter {
            (light == nil || $0.light == light) && (query.isEmpty || $0.name.localizedCaseInsensitiveContains(query))
        }
        List {
            if light == nil, query.isEmpty {
                row(nil)
            }
            ForEach(shown, id: \.name) { row($0) }
            if shown.isEmpty {
                EmptyState("No matching themes", symbol: "paintpalette")
                    .listRowBackground(Color.card)
            }
        }
        .scrollContentBackground(.hidden)
        .background(Color.page)
        .safeAreaInset(edge: .top) {
            VStack(spacing: 12) {
                if let t = TerminalTheme.all.first(where: { $0.name == selection }) { Preview(theme: t) }
                Picker("Filter", selection: $light) {
                    Text("All").tag(Bool?.none)
                    Text("Dark").tag(Bool?.some(false))
                    Text("Light").tag(Bool?.some(true))
                }
                .pickerStyle(.segmented)
            }
            .padding(.horizontal, 20)
            .padding(.bottom, 8)
            .background(Color.page)
        }
        .searchable(text: $query)
        .navigationTitle("Themes")
        .navigationBarTitleDisplayMode(.inline)
    }

    private func row(_ t: TerminalTheme?) -> some View {
        let id = t?.name ?? ""
        return Button {
            selection = id
            NotificationCenter.default.post(name: .terminalTheme, object: nil)
        } label: {
            HStack(spacing: 12) {
                Swatch(theme: t)
                Text(t?.name ?? String(localized: "Host Colors")).foregroundStyle(.primary)
                Spacer()
                if id == selection { Image(systemName: "checkmark").fontWeight(.semibold) }
            }
        }
        .listRowBackground(Color.card)
    }
}

/// A theme's background with a few of its colors on it; the host's colors,
/// unknown here, as a computer.
private struct Swatch: View {
    let theme: TerminalTheme?

    var body: some View {
        HStack(spacing: 3) {
            if let theme {
                ForEach([1, 2, 3, 4, 5], id: \.self) { Circle().fill(Color(rgb: UInt32(theme.colors[$0]))).frame(width: 7, height: 7) }
            } else {
                Image(systemName: "desktopcomputer").font(.caption).foregroundStyle(.secondary)
            }
        }
        .frame(width: 56, height: 22)
        .background(theme.map { Color(rgb: UInt32($0.colors[16])) } ?? Color.page, in: RoundedRectangle(cornerRadius: 5, style: .continuous))
        .overlay(RoundedRectangle(cornerRadius: 5, style: .continuous).strokeBorder(.secondary.opacity(0.3), lineWidth: 0.5))
    }
}

/// A few lines of a shell in a theme's colors and the terminal's font,
/// after rootshell's TerminalSnippetView.
private struct Preview: View {
    let theme: TerminalTheme
    @AppStorage("fontFamily") private var family = ""

    var body: some View {
        // Palette 4 is blue, 2 green, 1 red; 17 the foreground, 18 the cursor.
        VStack(alignment: .leading, spacing: 2) {
            line(("~/gorex ", 4), ("ls", 17))
            line(("docs  src  ", 4), ("build.sh  ", 2), ("README.md", 17))
            line(("~/gorex ", 4), ("git status -s", 17))
            line((" M ", 1), ("main.go", 17))
            line(("?? ", 1), ("notes.txt", 17))
            line(("~/gorex ", 4), ("█", 18))
        }
        .font(Fonts.face(TerminalView.family(family), size: 13))
        .lineLimit(1)
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(12)
        .background(color(16), in: RoundedRectangle(cornerRadius: 10, style: .continuous))
    }

    private func color(_ i: Int) -> Color { Color(rgb: UInt32(theme.colors[i])) }

    /// A line of runs, each in a theme color; shell text, not localized.
    private func line(_ runs: (String, Int)...) -> Text {
        Text(runs.reduce(into: AttributedString()) { $0 += AttributedString($1.0, attributes: AttributeContainer().foregroundColor(color($1.1))) })
    }
}

/// The terminal's fonts: Ghostty's own, then the monospaced ones iOS has,
/// by the family names Ghostty finds them by; Maple Mono once downloaded.
private enum Fonts {
    /// SF Mono has no family name to type: iOS names it privately, so the
    /// name is read off the system's monospaced face.
    static let sfMono = UIFont.monospacedSystemFont(ofSize: 12, weight: .regular).familyName
    static let all: [(family: String, name: String)] = [("", "JetBrains Mono"), (sfMono, "SF Mono"), ("Menlo", "Menlo"), ("Courier New", "Courier New")]

    /// A family's face, for a preview. Ghostty's own, JetBrains Mono, is
    /// inside GhosttyKit; the app bundles its own copy of the regular face
    /// (UIAppFonts) for this.
    static func face(_ family: String, size: CGFloat) -> Font {
        family == sfMono ? .system(size: size, design: .monospaced) : .custom(family.isEmpty ? "JetBrains Mono" : family, size: size)
    }
}

/// Settings > General: what a host may ask this device to do, and the
/// Remote Control switch a refused perform call names
/// (docs/IOS-036-url-open.md).
private struct GeneralSettings: View {
    @AppStorage(RemoteControl.key) private var remoteControl = true

    var body: some View {
        List {
            Section {
                Toggle("Remote Control", isOn: $remoteControl)
                    .listRowBackground(Color.card)
            } footer: {
                Text("Lets a host ask this device to open a link or show a file. Turn it off and the host's request is refused with the sentence that names this switch: “\(RemoteControl.localizedHint)”")
            }
        }
        .scrollContentBackground(.hidden)
        .background(Color.page)
        .navigationTitle("General")
        .navigationBarTitleDisplayMode(.inline)
    }
}

/// The terminal's options: its font, font size, composer mode and minimum
/// contrast.
private struct TerminalSettings: View {
    @AppStorage("fontSize") private var fontSize = 12.0
    @AppStorage("fontFamily") private var family = ""
    @AppStorage("fontLigatures") private var ligatures = true
    @AppStorage("minimumContrast") private var contrast = 0.0
    @AppStorage(ComposerBar.modeKey) private var composerMode = false
    @AppStorage(ComposerSendFlight.enabledKey) private var sendFlight = false
    @AppStorage(ComposerQuickKey.storageKey) private var quickKeysRaw = ComposerQuickKey.defaultRaw

    /// The minimum contrasts offered, 0 the default, off; a stored one not
    /// among them, by its number.
    private var contrasts: [(Double, String)] {
        var all = [(0.0, String(localized: "Off (Default)")), (2, "2"), (3, "3"),
                   (4.5, String(localized: "4.5 (WCAG AA)")), (7, String(localized: "7 (WCAG AAA)"))]
        let current = TerminalView.minimumContrast
        if ![1, 2, 3, 4.5, 7].contains(current) { all.append((contrast, current.formatted())) }
        return all
    }
    /// The option to show: a stored 1 is as good as off, so it shows Off.
    private var contrastChoice: Binding<Double> {
        Binding {
            contrasts.contains { $0.0 == contrast } ? contrast : 0
        } set: {
            contrast = $0
            NotificationCenter.default.post(name: .minimumContrast, object: nil)
        }
    }
    private let maple = Maple.shared
    private let dictation = Dictation.shared

    var body: some View {
        List {
            Stepper(value: $fontSize, in: 8...24) {
                LabeledContent("Font Size", value: String(localized: "\(Int(fontSize)) pt"))
            }
            .onChange(of: fontSize) { NotificationCenter.default.post(name: .terminalFont, object: nil) }
            .onChange(of: family) { NotificationCenter.default.post(name: .terminalFont, object: nil) }
            .listRowBackground(Color.card)
            Section("Font") {
                ForEach(Fonts.all, id: \.family) { row($0.family, $0.name) }
                if maple.installed {
                    row(Maple.family, Maple.family)
                        .swipeActions { Button("Delete", role: .destructive) { maple.delete() } }
                } else {
                    download.swipeActions { if !maple.saved.isEmpty { Button("Delete", role: .destructive) { maple.delete() } } }
                }
            }
            Section {
                Toggle("Ligatures", isOn: $ligatures)
                    .listRowBackground(Color.card)
                    .onChange(of: ligatures) { NotificationCenter.default.post(name: .terminalFont, object: nil) }
            } footer: {
                Text("Draws pairs like != and => as one glyph, in fonts that have the shapes.")
            }
            Section {
                NavigationLink {
                    SpeechRecognitionSettings()
                } label: {
                    LabeledContent("Speech Recognition", value: dictation.model.name)
                }
                .listRowBackground(Color.card)
            }
            Section {
                Toggle("Composer Mode", isOn: $composerMode)
                    .listRowBackground(Color.card)
                Toggle("Send Animation", isOn: $sendFlight)
                    .accessibilityIdentifier("settings.composer.sendFlight")
                    .listRowBackground(Color.card)
                let keys = ComposerQuickKey.decode(quickKeysRaw)
                NavigationLink {
                    ComposerQuickKeysSettings()
                } label: {
                    LabeledContent("Layout") {
                        HStack(spacing: 8) {
                            ForEach(keys.prefix(5)) { k in
                                QuickKeyGlyph(key: k, size: 13)
                                    .foregroundStyle(.secondary)
                            }
                            if keys.count > 5 {
                                Text(verbatim: "+\(keys.count - 5)")
                                    .font(.footnote)
                                    .foregroundStyle(.secondary)
                            }
                        }
                    }
                }
                .accessibilityIdentifier("settings.composer.quickKeys")
                .listRowBackground(Color.card)
            } footer: {
                Text("Pins the compose bar above the key bar and moves the mic into it, so typing and dictation land in the message field for you to read before Send. It takes effect on a terminal opened after the change.")
            }
            Section {
                Picker("Minimum Contrast", selection: contrastChoice) {
                    ForEach(contrasts, id: \.0) { value, name in
                        Text(verbatim: name).tag(value)
                    }
                }
                .pickerStyle(.menu)
                .listRowBackground(Color.card)
            } footer: {
                Text("Turns text too close to its background black or white, colors programs set too, so it reads; its color is lost, so errors and warnings may look alike. Box drawing keeps its colors. Off shows programs' colors as they are.")
            }
        }
        .scrollContentBackground(.hidden)
        .background(Color.page)
        .navigationTitle("Terminal")
        .navigationBarTitleDisplayMode(.inline)
    }

    private func row(_ f: String, _ name: String) -> some View {
        Button { family = f } label: {
            HStack {
                Text(name).font(Fonts.face(f, size: 17)).foregroundStyle(.primary)
                Spacer()
                if f == TerminalView.family(family) { Image(systemName: "checkmark").fontWeight(.semibold) }
            }
        }
        .listRowBackground(Color.card)
    }

    /// Maple Mono, not downloaded: what's left to fetch and a download, or
    /// the download's progress and a stop.
    private var download: some View {
        Button { maple.progress == nil ? maple.download() : maple.cancel() } label: {
            VStack(alignment: .leading, spacing: 4) {
                HStack {
                    Text(verbatim: Maple.family).foregroundStyle(.primary)
                    Spacer()
                    if let p = maple.progress {
                        ProgressView(value: p).frame(width: 64)
                        Image(systemName: "stop.circle").accessibilityLabel("Cancel")
                    } else {
                        Text(maple.remaining.formatted(.byteCount(style: .file))).foregroundStyle(.secondary)
                        Image(systemName: "arrow.down.circle").accessibilityLabel("Download")
                    }
                }
                if let e = maple.error { Text(e).font(.footnote).foregroundStyle(.red) }
            }
        }
        .listRowBackground(Color.card)
    }
}

/// Speech Recognition (ASR) and Polish settings: toggles between private
/// on-device Core ML models and BYOK cloud providers (Volcengine Doubao
/// streaming WebSocket or OpenAI-compatible HTTP) with live connection check.
private struct SpeechRecognitionSettings: View {
    @AppStorage(Polish.baseKey) private var polishBase = ""
    @AppStorage(Polish.modelKey) private var polishModel = ""
    @AppStorage(Polish.voiceEditKey) private var voiceEdit = true
    @AppStorage(CloudASR.volcURLKey) private var volcURL = ""
    @AppStorage(CloudASR.volcAppIDKey) private var volcAppID = ""
    @AppStorage(CloudASR.volcResourceIDKey) private var volcResourceID = ""
    @AppStorage(CloudASR.volcUseNewKeyKey) private var volcUseNewKey = true
    @AppStorage(CloudASR.openAIBaseKey) private var openAIBase = ""
    @AppStorage(CloudASR.openAIModelKey) private var openAIModel = ""
    @AppStorage("dictationLastLocal") private var lastLocalRaw = Dictation.Model.senseVoice.rawValue
    @AppStorage("dictationLastCloud") private var lastCloudRaw = Dictation.Model.volcengine.rawValue

    @State private var polishKey = ""
    @State private var polishKeyLoaded = ""
    @State private var polishKeyEdited = false
    @State private var volcKey = ""
    @State private var volcKeyLoaded = ""
    @State private var volcKeyEdited = false
    @State private var openAIKey = ""
    @State private var openAIKeyLoaded = ""
    @State private var openAIKeyEdited = false

    @State private var showSecret = false
    @State private var showAdvanced = false
    @State private var stopping = false
    @State private var verifying = false
    @State private var verifyResult: VerifyResult?
    @State private var consoleSheet: ConsoleSheetItem?
    @Environment(\.scenePhase) private var phase
    private let dictation = Dictation.shared

    private struct ConsoleSheetItem: Identifiable {
        let id = UUID()
        let url: URL
    }

    private enum VerifyResult: Equatable {
        case ok
        case failed(String)
    }

    private var onDevice: Binding<Bool> {
        Binding {
            !dictation.model.isCloud
        } set: { isLocal in
            verifyResult = nil
            if isLocal {
                let target = Dictation.Model(rawValue: lastLocalRaw).flatMap { $0.isCloud ? nil : $0 } ?? .senseVoice
                dictation.model = target
            } else {
                let target = Dictation.Model(rawValue: lastCloudRaw).flatMap { $0.isCloud ? $0 : nil } ?? .volcengine
                dictation.model = target
            }
        }
    }

    private var isVolcengine: Bool { dictation.model == .volcengine }

    private var secretBinding: Binding<String> {
        if isVolcengine {
            Binding { volcKey } set: {
                volcKey = $0
                if volcKey != volcKeyLoaded { volcKeyEdited = true }
                verifyResult = nil
            }
        } else {
            Binding { openAIKey } set: {
                openAIKey = $0
                if openAIKey != openAIKeyLoaded { openAIKeyEdited = true }
                verifyResult = nil
            }
        }
    }

    var body: some View {
        List {
            Section {
                Toggle(isOn: onDevice) {
                    VStack(alignment: .leading, spacing: 3) {
                        Text("On-Device Recognition")
                        Text("Private transcription on this device, no ASR API Key needed.")
                            .font(.footnote)
                            .foregroundStyle(.secondary)
                    }
                }
                .accessibilityIdentifier("settings.asr.onDevice")
                .listRowBackground(Color.card)

                if !dictation.model.isCloud {
                    ForEach(Dictation.Model.allCases.filter { !$0.isCloud }, id: \.self, content: localModelRow)
                } else {
                    providerRow
                    if isVolcengine {
                        Toggle(isOn: $volcUseNewKey) {
                            VStack(alignment: .leading, spacing: 3) {
                                Text("Use New API Key")
                                Text("New console uses API Key; turn off for legacy APP ID + Token.")
                                    .font(.footnote)
                                    .foregroundStyle(.secondary)
                            }
                        }
                        .onChange(of: volcUseNewKey) { verifyResult = nil }
                        .accessibilityIdentifier("settings.asr.volcUseNewKey")
                        .listRowBackground(Color.card)

                        if !volcUseNewKey {
                            labeledInputRow("APP ID", placeholder: "APP ID", text: $volcAppID)
                        }
                        secretInputRow(title: volcUseNewKey ? "API Key" : "Access Token",
                                       consoleURL: CloudASR.consoleURL(for: .volcengine))
                    } else {
                        secretInputRow(title: "API Key",
                                       consoleURL: CloudASR.consoleURL(for: .openAI, openAIBase: openAIBase))
                        labeledInputRow("Base URL", placeholder: CloudASR.defaultOpenAIBase, text: $openAIBase, url: true)
                        labeledInputRow("Model", placeholder: CloudASR.defaultOpenAIModel, text: $openAIModel)
                    }
                    verifyRow
                }
            } header: {
                Text("Speech Transcription (ASR)")
                    .textCase(nil)
            }

            if dictation.model == .volcengine {
                Section {
                    DisclosureGroup("Advanced", isExpanded: $showAdvanced) {
                        LabeledContent("Resource ID") {
                            TextField(CloudASR.defaultVolcResourceID, text: $volcResourceID)
                        }
                        LabeledContent("Endpoint") {
                            TextField(CloudASR.defaultVolcURL, text: $volcURL).keyboardType(.URL)
                        }
                    }
                    .multilineTextAlignment(.trailing)
                    .textInputAutocapitalization(.never)
                    .autocorrectionDisabled()
                    .listRowBackground(Color.card)
                }
            }

            Section {
                Group {
                    LabeledContent("API Key") {
                        SecureField("Off", text: $polishKey)
                            .onChange(of: polishKey) { if polishKey != polishKeyLoaded { polishKeyEdited = true } }
                            .onSubmit(saveKeys)
                    }
                    LabeledContent("Base URL") {
                        TextField(Polish.defaultBase, text: $polishBase).keyboardType(.URL)
                    }
                    LabeledContent("Model") {
                        TextField(Polish.defaultModel, text: $polishModel)
                    }
                    Toggle(isOn: $voiceEdit) {
                        VStack(alignment: .leading, spacing: 3) {
                            Text("Voice Edit Draft")
                            Text("When the compose box has text, speak corrections or rewrites to edit it in place.")
                                .font(.footnote)
                                .foregroundStyle(.secondary)
                        }
                    }
                    .accessibilityIdentifier("settings.polish.voiceEdit")
                }
                .multilineTextAlignment(.trailing)
                .textInputAutocapitalization(.never)
                .autocorrectionDisabled()
                .listRowBackground(Color.card)
            } header: {
                HStack {
                    Text("Polish")
                        .textCase(nil)
                    Spacer()
                    Button {
                        consoleSheet = ConsoleSheetItem(url: Polish.consoleURL(for: polishBase))
                    } label: {
                        Label("Get API Key", systemImage: "arrow.up.right.square")
                            .font(.footnote)
                            .textCase(nil)
                    }
                    .buttonStyle(.plain)
                    .foregroundStyle(.tint)
                    .accessibilityIdentifier("settings.polish.getKey")
                }
            } footer: {
                Text("With an API key, the text you dictate and words from the terminal screen go to the service you set here, which corrects misheard terms and punctuation. Without a key, nothing is sent for polishing. The key and these settings sync through iCloud to your other devices.")
            }
        }
        .scrollContentBackground(.hidden)
        .background(Color.page)
        .stopsDownload($stopping)
        .onDisappear(perform: saveKeys)
        .onAppear {
            if !polishKeyEdited {
                polishKeyLoaded = Polish.savedKey ?? ""
                polishKey = polishKeyLoaded
            }
            if !volcKeyEdited {
                volcKeyLoaded = CloudASR.volcKey ?? ""
                volcKey = volcKeyLoaded
            }
            if !openAIKeyEdited {
                openAIKeyLoaded = CloudASR.openAIKey ?? ""
                openAIKey = openAIKeyLoaded
            }
        }
        .onChange(of: phase) { if phase != .active { saveKeys() } }
        .sheet(item: $consoleSheet) { item in
            SafariSheet(url: item.url).ignoresSafeArea()
        }
        .navigationTitle("Speech Recognition")
        .navigationBarTitleDisplayMode(.large)
    }

    private var providerRow: some View {
        HStack(spacing: 10) {
            Text("Provider")
            Spacer()
            Menu {
                Button { selectCloud(.volcengine) } label: {
                    if isVolcengine {
                        Label("Volcengine ASR", systemImage: "checkmark")
                    } else {
                        Text("Volcengine ASR")
                    }
                }
                Button { selectCloud(.openAI) } label: {
                    if !isVolcengine {
                        Label("OpenAI-Compatible", systemImage: "checkmark")
                    } else {
                        Text("OpenAI-Compatible")
                    }
                }
            } label: {
                HStack(spacing: 8) {
                    Text(isVolcengine ? String(localized: "Volcengine ASR") : String(localized: "OpenAI-Compatible"))
                        .foregroundStyle(.primary)
                    Text(isVolcengine ? String(localized: "Streaming") : String(localized: "HTTP"))
                        .font(.caption.weight(.medium))
                        .foregroundStyle(isVolcengine ? Color.green : Color.blue)
                        .padding(.horizontal, 10)
                        .padding(.vertical, 4)
                        .background((isVolcengine ? Color.green : Color.blue).opacity(0.16), in: Capsule())
                    Image(systemName: "chevron.up.chevron.down")
                        .font(.caption.weight(.semibold))
                        .foregroundStyle(.secondary)
                }
            }
            .accessibilityIdentifier("settings.asr.provider")
        }
        .listRowBackground(Color.card)
    }

    private func secretInputRow(title: LocalizedStringKey, consoleURL: URL?) -> some View {
        VStack(alignment: .leading, spacing: 10) {
            HStack {
                Text(title)
                Spacer()
                if let consoleURL {
                    Button {
                        consoleSheet = ConsoleSheetItem(url: consoleURL)
                    } label: {
                        Label("Get API Key", systemImage: "arrow.up.right.square")
                            .font(.footnote)
                    }
                    .buttonStyle(.plain)
                    .foregroundStyle(.tint)
                    .accessibilityIdentifier("settings.asr.getKey")
                }
            }
            HStack(spacing: 10) {
                Group {
                    if showSecret {
                        TextField("", text: secretBinding)
                    } else {
                        SecureField("", text: secretBinding)
                    }
                }
                .textInputAutocapitalization(.never)
                .autocorrectionDisabled()
                .padding(.horizontal, 14)
                .frame(height: 44)
                .background(Color.primary.opacity(0.07), in: RoundedRectangle(cornerRadius: 12, style: .continuous))
                .onSubmit(saveKeys)

                Button {
                    showSecret.toggle()
                } label: {
                    Image(systemName: showSecret ? "eye.slash" : "eye")
                        .font(.system(size: 16, weight: .medium))
                        .foregroundStyle(.primary)
                        .frame(width: 44, height: 44)
                        .background(Color.primary.opacity(0.07), in: RoundedRectangle(cornerRadius: 12, style: .continuous))
                }
                .buttonStyle(.plain)
                .accessibilityLabel(showSecret ? "Hide API Key" : "Show API Key")
            }
        }
        .padding(.vertical, 4)
        .listRowBackground(Color.card)
    }

    private func labeledInputRow(_ title: LocalizedStringKey, placeholder: String, text: Binding<String>, url: Bool = false) -> some View {
        VStack(alignment: .leading, spacing: 10) {
            Text(title)
            TextField(placeholder, text: text)
                .keyboardType(url ? .URL : .default)
                .textInputAutocapitalization(.never)
                .autocorrectionDisabled()
                .padding(.horizontal, 14)
                .frame(height: 44)
                .background(Color.primary.opacity(0.07), in: RoundedRectangle(cornerRadius: 12, style: .continuous))
                .onChange(of: text.wrappedValue) { verifyResult = nil }
        }
        .padding(.vertical, 4)
        .listRowBackground(Color.card)
    }

    private var verifyRow: some View {
        VStack(alignment: .leading, spacing: 8) {
            HStack {
                Text("Connection Check")
                Spacer()
                Button(action: runVerify) {
                    Group {
                        if verifying {
                            ProgressView().controlSize(.small)
                        } else {
                            Text("Verify")
                                .font(.subheadline.weight(.medium))
                                .foregroundStyle(.primary)
                        }
                    }
                    .frame(minWidth: 68, minHeight: 36)
                    .padding(.horizontal, 10)
                    .background(Color.primary.opacity(0.09), in: RoundedRectangle(cornerRadius: 10, style: .continuous))
                }
                .buttonStyle(.plain)
                .disabled(verifying)
                .accessibilityIdentifier("settings.asr.verify")
            }
            if let verifyResult {
                switch verifyResult {
                case .ok:
                    Label("Connection verified", systemImage: "checkmark.circle.fill")
                        .font(.footnote)
                        .foregroundStyle(.green)
                case .failed(let message):
                    Label(message, systemImage: "exclamationmark.triangle.fill")
                        .font(.footnote)
                        .foregroundStyle(.red)
                }
            }
        }
        .listRowBackground(Color.card)
    }

    private func localModelRow(_ m: Dictation.Model) -> some View {
        let downloading = dictation.downloading == m
        return Button {
            if downloading, dictation.progress != nil { stopping = true; return }
            dictation.model = m
            lastLocalRaw = m.rawValue
            Task {
                let installed = await dictation.installedModels()
                if !installed.contains(m), dictation.progress == nil, dictation.model == m { dictation.download(m) }
            }
        } label: {
            VStack(alignment: .leading, spacing: 4) {
                HStack {
                    Text(verbatim: m.name).foregroundStyle(.primary)
                    Spacer()
                    if downloading, let p = dictation.progress {
                        ProgressView(value: p).frame(width: 64)
                        Image(systemName: "stop.circle").accessibilityLabel("Cancel")
                    } else {
                        Text(m.size.formatted(.byteCount(style: .file))).foregroundStyle(.secondary)
                        if dictation.scanned, !dictation.installed.contains(m) {
                            Image(systemName: "arrow.down.circle").accessibilityLabel("Download")
                        }
                    }
                    if m == dictation.model { Image(systemName: "checkmark").fontWeight(.semibold) }
                }
                if downloading, let e = dictation.error { Text(e).font(.footnote).foregroundStyle(.red) }
            }
        }
        .swipeActions { Button("Delete", role: .destructive) { dictation.delete(m) } }
        .listRowBackground(Color.card)
    }

    private func selectCloud(_ model: Dictation.Model) {
        dictation.model = model
        lastCloudRaw = model.rawValue
        verifyResult = nil
    }

    private func runVerify() {
        saveKeys()
        verifying = true
        verifyResult = nil
        let model = dictation.model
        Task {
            defer { verifying = false }
            do {
                switch model {
                case .volcengine:
                    guard let client = CloudASR.savedVolcengine else {
                        throw CloudASRError.notConfigured(model.name)
                    }
                    try await client.verify()
                case .openAI:
                    guard let client = CloudASR.savedOpenAI else {
                        throw CloudASRError.notConfigured(model.name)
                    }
                    try await client.verify()
                case .senseVoice, .funASRNano:
                    return
                }
                verifyResult = .ok
            } catch {
                verifyResult = .failed(error.localizedDescription)
            }
        }
    }

    private func saveKeys() {
        if polishKeyEdited {
            polishKeyEdited = false
            polishKeyLoaded = polishKey
            Polish.savedKey = polishKey
        }
        if volcKeyEdited {
            volcKeyEdited = false
            volcKeyLoaded = volcKey
            CloudASR.volcKey = volcKey
        }
        if openAIKeyEdited {
            openAIKeyEdited = false
            openAIKeyLoaded = openAIKey
            CloudASR.openAIKey = openAIKey
        }
    }
}

/// Presents a provider console page inside the app so the user can copy their
/// API key and return directly to the settings field.
private struct SafariSheet: UIViewControllerRepresentable {
    let url: URL

    func makeUIViewController(context: Context) -> SFSafariViewController {
        SFSafariViewController(url: url)
    }

    func updateUIViewController(_ vc: SFSafariViewController, context: Context) {}
}

/// Renders a `ComposerQuickKey`'s pure symbol (or optically balanced arrow-stick
/// glyph) in SwiftUI rows and previews.
private struct QuickKeyGlyph: View {
    let key: ComposerQuickKey
    var size: CGFloat = 17

    var body: some View {
        if let symbol = key.symbolName {
            Image(systemName: symbol)
                .font(.system(size: size, weight: .regular))
        } else if let image = key.icon(pointSize: size) {
            Image(uiImage: image)
                .resizable()
                .scaledToFit()
                .frame(width: size * (24.0 / 17.0), height: size * (24.0 / 17.0))
        }
    }
}

/// Customizes the icons and order of Composer Mode's Notes-style second page
/// (`docs/IOS-030-composer-centric-bar.md`), aligned with official Rex's
/// `Layout` screen: grouped `Primary` / `Editing` / `Navigation` checkmark
/// cards, an `Edit` toggle for list reordering, and a floating bottom preview
/// whose icons can be dragged directly to sort.
private struct ComposerQuickKeysSettings: View {
    @AppStorage(ComposerQuickKey.storageKey) private var raw = ComposerQuickKey.defaultRaw
    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    @State private var editing = false
    @State private var draggedKey: ComposerQuickKey?
    @State private var dragOrder: [ComposerQuickKey]?
    @State private var dragCenterX: CGFloat = 0
    @State private var dragGrabOffset: CGFloat = 0
    @State private var hasDragGrabOffset = false
    @State private var liftFeedback = 0
    @State private var selectionFeedback = 0
    @GestureState private var isDraggingPreview = false

    private var included: [ComposerQuickKey] {
        ComposerQuickKey.decode(raw)
    }

    private var displayedKeys: [ComposerQuickKey] {
        dragOrder ?? included
    }

    private var editAnimation: Animation {
        reduceMotion ? .easeOut(duration: 0.15) : .snappy(duration: 0.25)
    }

    private var reorderAnimation: Animation {
        reduceMotion ? .easeOut(duration: 0.15) : .snappy(duration: 0.22)
    }

    var body: some View {
        let keys = displayedKeys
        let selectedSet = Set(keys)
        List {
            if editing {
                Section {
                    ForEach(keys) { k in
                        HStack(spacing: 14) {
                            QuickKeyGlyph(key: k, size: 18)
                                .foregroundStyle(.primary)
                                .frame(width: 26, height: 26)
                                .accessibilityHidden(true)
                            Text(k.settingsTitle)
                                .alignmentGuide(.listRowSeparatorLeading) { $0[.leading] }
                        }
                        .accessibilityIdentifier("composer.quickKeys.included.\(k.rawValue)")
                        .deleteDisabled(keys.count <= 1)
                        .listRowBackground(Color.card)
                    }
                    .onMove { indices, newOffset in
                        var next = included
                        next.move(fromOffsets: indices, toOffset: newOffset)
                        save(next)
                        selectionFeedback += 1
                    }
                    .onDelete { offsets in
                        guard included.count > 1 else { return }
                        var next = included
                        for idx in offsets.sorted(by: >) where next.count > 1 {
                            next.remove(at: idx)
                        }
                        save(next)
                        selectionFeedback += 1
                    }
                } header: {
                    sectionHeader("Order")
                } footer: {
                    Text("Swipe left on the compose bar to show these keys. Drag handles change their order, and the close button stays on the right to return to the message field.")
                }
            } else {
                ForEach(ComposerQuickKey.Group.allCases, id: \.self) { group in
                    Section {
                        ForEach(group.keys) { k in
                            let selected = selectedSet.contains(k)
                            Button {
                                withAnimation(editAnimation) {
                                    toggle(k)
                                }
                            } label: {
                                HStack(spacing: 14) {
                                    QuickKeyGlyph(key: k, size: 18)
                                        .foregroundStyle(.primary)
                                        .frame(width: 26, height: 26)
                                        .accessibilityHidden(true)
                                    Text(k.settingsTitle)
                                        .foregroundStyle(.primary)
                                        .alignmentGuide(.listRowSeparatorLeading) { $0[.leading] }
                                    Spacer()
                                    if selected {
                                        Image(systemName: "checkmark")
                                            .font(.system(size: 15, weight: .medium))
                                            .foregroundStyle(.primary)
                                    }
                                }
                            }
                            .disabled(selected && keys.count <= 1)
                            .accessibilityIdentifier("composer.quickKeys.row.\(k.rawValue)")
                            .accessibilityAddTraits(selected ? .isSelected : [])
                            .listRowBackground(Color.card)
                        }
                    } header: {
                        sectionHeader(group.title)
                    }
                }
            }

            if keys != ComposerQuickKey.defaultKeys {
                Section {
                    Button("Reset to Default") {
                        withAnimation(editAnimation) {
                            save(ComposerQuickKey.defaultKeys)
                            selectionFeedback += 1
                        }
                    }
                    .accessibilityIdentifier("composer.quickKeys.reset")
                    .listRowBackground(Color.card)
                }
            }
        }
        .environment(\.editMode, .constant(editing ? .active : .inactive))
        .scrollContentBackground(.hidden)
        .background(Color.page)
        .safeAreaInset(edge: .bottom) {
            VStack(spacing: 6) {
                if keys.count > 1 {
                    Text("Drag icons to reorder")
                        .font(.caption)
                        .foregroundStyle(.secondary)
                }
                previewBar
            }
            .padding(.horizontal, 12)
            .padding(.top, 10)
            .padding(.bottom, 6)
            .background(
                LinearGradient(
                    colors: [Color.page.opacity(0), Color.page.opacity(0.92), Color.page],
                    startPoint: .top,
                    endPoint: .bottom
                )
                .ignoresSafeArea()
            )
        }
        .toolbar {
            ToolbarItem(placement: .topBarTrailing) {
                Button(editing ? "Done" : "Edit") {
                    withAnimation(editAnimation) {
                        editing.toggle()
                    }
                }
                .accessibilityIdentifier("composer.quickKeys.edit")
            }
        }
        .onChange(of: isDraggingPreview) { _, active in
            if !active && draggedKey != nil {
                finishPreviewDrag()
            }
        }
        .onDisappear {
            finishPreviewDrag()
        }
        .sensoryFeedback(.impact(weight: .light), trigger: liftFeedback)
        .sensoryFeedback(.selection, trigger: selectionFeedback)
        .navigationTitle("Layout")
        .navigationBarTitleDisplayMode(.inline)
    }

    private func sectionHeader(_ title: LocalizedStringResource) -> some View {
        Text(title)
            .textCase(nil)
            .font(.subheadline.weight(.semibold))
            .foregroundStyle(.primary)
    }

    private func toggle(_ key: ComposerQuickKey) {
        var next = included
        if let idx = next.firstIndex(of: key) {
            guard next.count > 1 else { return }
            next.remove(at: idx)
        } else if next.last == .enter {
            // Keep Return beside the right-edge close button unless reordered.
            next.insert(key, at: next.count - 1)
        } else {
            next.append(key)
        }
        save(next)
        selectionFeedback += 1
    }

    private var previewBar: some View {
        let keys = displayedKeys
        return GeometryReader { geo in
            let innerW = max(1, geo.size.width - 16)
            let overflows = CGFloat(keys.count + 1) * 46 > max(260, innerW) + 0.5
            let slotW = overflows ? CGFloat(48) : innerW / CGFloat(keys.count + 1)
            let trackW = slotW * CGFloat(keys.count)
            HStack(spacing: 0) {
                if overflows {
                    ScrollView(.horizontal, showsIndicators: false) {
                        HStack(spacing: 0) {
                            ForEach(Array(keys.enumerated()), id: \.element.id) { idx, k in
                                previewKeyCell(key: k, index: idx, slotW: slotW)
                                    .gesture(overflowDragGesture(for: k, slotW: slotW, trackW: trackW))
                            }
                        }
                        .frame(width: trackW, height: 36)
                        .coordinateSpace(name: "previewTrack")
                    }
                    .scrollDisabled(draggedKey != nil)
                    .mask(
                        HStack(spacing: 0) {
                            Color.black
                            LinearGradient(colors: [.black, .clear], startPoint: .leading, endPoint: .trailing)
                                .frame(width: 20)
                        }
                    )
                } else {
                    HStack(spacing: 0) {
                        ForEach(Array(keys.enumerated()), id: \.element.id) { idx, k in
                            previewKeyCell(key: k, index: idx, slotW: slotW)
                        }
                    }
                    .frame(width: trackW, height: 36)
                    .contentShape(Rectangle())
                    .coordinateSpace(name: "previewTrack")
                    .gesture(directDragGesture(slotW: slotW, trackW: trackW))
                }
                Image(systemName: "xmark")
                    .font(.system(size: 15, weight: .regular))
                    .foregroundStyle(.primary)
                    .opacity(draggedKey == nil ? 1 : 0.35)
                    .frame(width: overflows ? 44 : slotW, height: 36)
                    .accessibilityHidden(true)
            }
            .padding(.horizontal, 8)
            .frame(width: geo.size.width, height: 48)
        }
        .frame(height: 48)
        .glassEffect(.regular, in: .capsule)
        .accessibilityElement(children: .contain)
        .accessibilityLabel("Layout")
        .accessibilityIdentifier("composer.quickKeys.preview")
    }

    @ViewBuilder
    private func previewKeyCell(key: ComposerQuickKey, index: Int, slotW: CGFloat) -> some View {
        let isDragged = draggedKey == key
        let slotCenter = (CGFloat(index) + 0.5) * slotW
        let offsetX: CGFloat = isDragged ? (dragCenterX - slotCenter) : 0
        ZStack {
            Circle()
                .fill(Color.primary.opacity(isDragged ? 0.14 : 0))
                .frame(width: 36, height: 36)
            QuickKeyGlyph(key: key, size: 17)
                .foregroundStyle(.primary)
        }
        .frame(width: slotW, height: 36)
        .contentShape(Rectangle())
        .scaleEffect(isDragged ? (reduceMotion ? 1.0 : 1.18) : 1.0)
        .opacity(draggedKey == nil || isDragged ? 1.0 : 0.65)
        .offset(x: offsetX)
        .zIndex(isDragged ? 10 : 0)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(Text(key.settingsTitle))
        .accessibilityIdentifier("composer.quickKeys.preview.\(key.rawValue)")
    }

    private func directDragGesture(slotW: CGFloat, trackW: CGFloat) -> some Gesture {
        DragGesture(minimumDistance: 4, coordinateSpace: .named("previewTrack"))
            .updating($isDraggingPreview) { _, state, _ in
                state = true
            }
            .onChanged { value in
                updateDirectDrag(value: value, slotW: slotW, trackW: trackW)
            }
            .onEnded { _ in
                finishPreviewDrag()
            }
    }

    private func overflowDragGesture(for key: ComposerQuickKey, slotW: CGFloat, trackW: CGFloat) -> some Gesture {
        LongPressGesture(minimumDuration: 0.2)
            .sequenced(before: DragGesture(minimumDistance: 0, coordinateSpace: .named("previewTrack")))
            .updating($isDraggingPreview) { value, state, _ in
                if case .second(true, _) = value {
                    state = true
                }
            }
            .onChanged { value in
                switch value {
                case .first:
                    break
                case .second(true, nil):
                    beginOverflowDrag(for: key, slotW: slotW)
                case .second(true, let drag?):
                    updateOverflowDrag(for: key, drag: drag, slotW: slotW, trackW: trackW)
                default:
                    break
                }
            }
            .onEnded { _ in
                finishPreviewDrag()
            }
    }

    private func updateDirectDrag(value: DragGesture.Value, slotW: CGFloat, trackW: CGFloat) {
        if draggedKey == nil {
            let keys = included
            guard keys.count > 1 else { return }
            let startIdx = ComposerQuickKey.slotIndex(at: value.startLocation.x, slotWidth: slotW, count: keys.count)
            let key = keys[startIdx]
            let slotCenter = (CGFloat(startIdx) + 0.5) * slotW
            dragOrder = keys
            dragGrabOffset = value.startLocation.x - slotCenter
            hasDragGrabOffset = true
            dragCenterX = clampedCenter(value.location.x - dragGrabOffset, slotW: slotW, trackW: trackW)
            withAnimation(reorderAnimation) {
                draggedKey = key
            }
            liftFeedback += 1
        }
        guard let key = draggedKey else { return }
        dragCenterX = clampedCenter(value.location.x - dragGrabOffset, slotW: slotW, trackW: trackW)
        applyReorder(for: key, slotW: slotW)
    }

    private func beginOverflowDrag(for key: ComposerQuickKey, slotW: CGFloat) {
        guard draggedKey == nil else { return }
        let keys = included
        guard keys.count > 1, let idx = keys.firstIndex(of: key) else { return }
        dragOrder = keys
        dragCenterX = (CGFloat(idx) + 0.5) * slotW
        dragGrabOffset = 0
        hasDragGrabOffset = false
        withAnimation(reorderAnimation) {
            draggedKey = key
        }
        liftFeedback += 1
    }

    private func updateOverflowDrag(for key: ComposerQuickKey, drag: DragGesture.Value, slotW: CGFloat, trackW: CGFloat) {
        if draggedKey == nil {
            beginOverflowDrag(for: key, slotW: slotW)
        }
        guard let activeKey = draggedKey else { return }
        if !hasDragGrabOffset {
            let keys = dragOrder ?? included
            let idx = keys.firstIndex(of: activeKey) ?? 0
            let slotCenter = (CGFloat(idx) + 0.5) * slotW
            dragGrabOffset = drag.startLocation.x - slotCenter
            hasDragGrabOffset = true
        }
        dragCenterX = clampedCenter(drag.location.x - dragGrabOffset, slotW: slotW, trackW: trackW)
        applyReorder(for: activeKey, slotW: slotW)
    }

    private func applyReorder(for key: ComposerQuickKey, slotW: CGFloat) {
        let keys = dragOrder ?? included
        let targetIdx = ComposerQuickKey.slotIndex(at: dragCenterX, slotWidth: slotW, count: keys.count)
        guard let next = ComposerQuickKey.moved(key, to: targetIdx, in: keys) else { return }
        withAnimation(reorderAnimation) {
            dragOrder = next
        }
        selectionFeedback += 1
    }

    private func finishPreviewDrag() {
        guard draggedKey != nil || dragOrder != nil else { return }
        let finalOrder = dragOrder
        withAnimation(reorderAnimation) {
            draggedKey = nil
            dragOrder = nil
            dragCenterX = 0
            dragGrabOffset = 0
            hasDragGrabOffset = false
        }
        if let finalOrder, finalOrder != included {
            save(finalOrder)
        }
    }

    private func clampedCenter(_ x: CGFloat, slotW: CGFloat, trackW: CGFloat) -> CGFloat {
        let half = slotW * 0.5
        return max(half, min(trackW - half, x))
    }

    private func save(_ next: [ComposerQuickKey]) {
        raw = ComposerQuickKey.encode(next)
        NotificationCenter.default.post(name: .composerQuickKeys, object: nil)
    }
}

/// The keyboard input InputTrace recorded, a line for each call: Copy takes
/// it all as text, for a report.
private struct InputTraceView: View {
    @State private var lines = InputTrace.lines
    @State private var copied = false

    var body: some View {
        List(lines.indices, id: \.self) { i in
            Text(verbatim: lines[i]).font(.caption.monospaced()).textSelection(.enabled)
                .listRowBackground(Color.card)
        }
        .overlay { if lines.isEmpty { ContentUnavailableView("No Keyboard Input", systemImage: "keyboard") } }
        .scrollContentBackground(.hidden)
        .background(Color.page)
        .navigationTitle("Keyboard Input Log")
        .navigationBarTitleDisplayMode(.inline)
        .toolbar {
            ToolbarItem(placement: .primaryAction) {
                Button(copied ? "Copied" : "Copy", systemImage: copied ? "checkmark" : "doc.on.doc") {
                    UIPasteboard.general.string = lines.joined(separator: "\n")
                    copied = true
                }
                .disabled(lines.isEmpty)
            }
            ToolbarItem(placement: .primaryAction) {
                Button("Clear", systemImage: "trash") {
                    InputTrace.clear()
                    lines = []
                }
                .disabled(lines.isEmpty)
            }
        }
        .task(id: copied) {
            try? await Task.sleep(for: .seconds(1.5))
            copied = false
        }
        .sensoryFeedback(.success, trigger: copied) { _, new in new }
    }
}

/// The app's name, commit, device and iOS version, as About shows them
/// and the Developer page's report copies them.
private struct DeviceFacts {
    let name = Bundle.main.object(forInfoDictionaryKey: "CFBundleDisplayName") as? String ?? "Rex Go"
    /// The short git hash the upload builds from; empty for a local build.
    let commit = Bundle.main.object(forInfoDictionaryKey: "GoRexCommit") as? String ?? ""
    let system = UIDevice.current.systemName + " " + UIDevice.current.systemVersion

    /// The hardware model, as iPhone18,2; the simulator names the one it
    /// simulates.
    let device: String = ProcessInfo.processInfo.environment["SIMULATOR_MODEL_IDENTIFIER"] ?? {
        var u = utsname()
        uname(&u)
        return withUnsafeBytes(of: u.machine) { String(decoding: $0.prefix { $0 != 0 }, as: UTF8.self) }
    }()
}

/// A host's Rex version while it is online, for About's list and the
/// debug report.
private func rex(_ h: Host, _ versions: [UUID: String]) -> String? {
    h.status == .online ? versions[h.id].map { "Rex \($0)" } : nil
}

/// Each online host's Rex version, as server.version tells it.
private func rexVersions(_ hosts: [Host]) async -> [UUID: String] {
    var versions: [UUID: String] = [:]
    for h in hosts where h.status == .online {
        if let v = try? await h.control?.call("server.version").payload["rex_version"] as? String { versions[h.id] = v }
    }
    return versions
}

/// About, as Rex's iPhone app lays it out: the app and its version, the
/// hosts' Rex versions, and the open source the app ships.
private struct AboutView: View {
    let version: String
    let build: String
    /// The icon in use, as Settings keeps it.
    let icon: AppIcon
    @Environment(HostStore.self) private var store
    /// Each host's Rex version, as server.version tells it.
    @State private var versions: [UUID: String] = [:]
    private let facts = DeviceFacts()

    /// The open source the app ships, by its section in the notices.
    private static let components = [("Ghostty", "MIT"), ("JetBrains Mono", "SIL OFL 1.1"), ("rootshell", "MIT"),
                                     ("iTerm2-Color-Schemes", "MIT"), ("Simple Icons", "CC0 1.0")]

    var body: some View {
        List {
            Section {
                VStack(spacing: 6) {
                    icon.image(size: 110)
                        .padding(.bottom, 8)
                    Text(facts.name).font(.largeTitle.bold())
                    Text("Version \(version) (\(build))").foregroundStyle(.secondary)
                }
                .frame(maxWidth: .infinity)
                .listRowBackground(Color.clear)
            }
            Section("Version Info") {
                LabeledContent("Version", value: "\(version) (\(build))")
                if !facts.commit.isEmpty {
                    LabeledContent("Commit") { Text(facts.commit).monospaced() }
                }
                LabeledContent("Device", value: facts.device)
                // "System" is the interface's System elsewhere.
                LabeledContent { Text(facts.system) } label: { Text(LocalizedStringResource("About System", defaultValue: "System")) }
            }
            .listRowBackground(Color.card)
            if !store.hosts.isEmpty {
                Section("Hosts") {
                    ForEach(store.hosts) { h in
                        LabeledContent(h.config.name, value: rex(h, versions) ?? String(localized: "not connected"))
                    }
                }
                .listRowBackground(Color.card)
            }
            Section {
                ForEach(Self.components, id: \.0) { name, license in
                    NavigationLink { Notices(section: name) } label: { LabeledContent(name, value: license) }
                }
                Link(destination: URL(string: "https://github.com/si-mods/gorex")!) {
                    LabeledContent("GitHub", value: "si-mods/gorex")
                }
            } header: {
                Text("Open Source")
            } footer: {
                Text("Code, fonts and themes that ship with Rex Go.")
            }
            .listRowBackground(Color.card)
        }
        .scrollContentBackground(.hidden)
        .background(Color.page)
        .navigationTitle("About")
        .navigationBarTitleDisplayMode(.inline)
        .task(id: store.hosts.map(\.status)) { versions = await rexVersions(store.hosts) }
    }
}

/// The developer's page: the Developer Mode HUD's switch, keyboard input
/// recording for a keyboard bug's report, and the version and debug info
/// to copy into one.
private struct DeveloperView: View {
    let version: String
    let build: String
    @Environment(HostStore.self) private var store
    @AppStorage("developerMode") private var developerMode = false
    @AppStorage(InputTrace.key) private var trace = false
    /// Each host's Rex version, as server.version tells it.
    @State private var versions: [UUID: String] = [:]
    /// The row last copied, by its icon, for it to say so a moment.
    @State private var copied: String?
    private let facts = DeviceFacts()

    var body: some View {
        List {
            Section {
                Toggle("Developer Mode", isOn: $developerMode)
            } footer: {
                Text("Shows a floating connection bar over the app with live host status, network path, and recent connection events.")
            }
            .listRowBackground(Color.card)
            Section {
                Toggle("Record Keyboard Input", isOn: $trace)
                    .onChange(of: trace) { if !trace { InputTrace.clear() } }
                NavigationLink("Keyboard Input Log") { InputTraceView() }
            } header: {
                Text("Keyboard Input")
            } footer: {
                Text("Records what the keyboard sends the terminal, typed text included, to copy into a report of a keyboard bug. The log stays in memory until the app quits; turning recording off clears it.")
            }
            .listRowBackground(Color.card)
            Section {
                copy("Copy Version Info", icon: "info.circle", versionInfo)
                copy("Copy Debug Info", icon: "doc.on.doc", debugInfo)
            } header: {
                Text("Problem Report")
            } footer: {
                Text("Include version info when you report a problem. Debug info also describes the network and the hosts.")
            }
            .listRowBackground(Color.card)
        }
        .scrollContentBackground(.hidden)
        .background(Color.page)
        .navigationTitle("Developer")
        .navigationBarTitleDisplayMode(.inline)
        .task(id: store.hosts.map(\.status)) { versions = await rexVersions(store.hosts) }
        .task(id: copied) {
            try? await Task.sleep(for: .seconds(1.5))
            copied = nil
        }
        .sensoryFeedback(.success, trigger: copied) { _, new in new != nil }
    }

    private func copy(_ title: LocalizedStringKey, icon: String, _ text: String) -> some View {
        Button {
            UIPasteboard.general.string = text
            copied = icon
        } label: {
            LabeledContent {
                if copied == icon { Text("Copied") }
            } label: {
                Label(title, systemImage: icon)
            }
        }
    }

    // What the rows copy is for whoever reads the report: not localized.

    private var versionInfo: String {
        ["\(facts.name) \(version) (\(build))", facts.commit.isEmpty ? nil : "Commit \(facts.commit)", "Device \(facts.device)", "System \(facts.system)"]
            .compactMap { $0 }.joined(separator: "\n")
            + store.hosts.map { "\n\($0.config.name): \(rex($0, versions) ?? "not connected")" }.joined()
    }

    private var debugInfo: String {
        versionInfo + store.hosts.map { h in
            let status = switch h.status {
            case .online: "online"
            case .connecting: "connecting"
            case .offline(let why): "offline (\(why))"
            }
            return "\n\n\(h.config.name)\nURL \(h.config.url.absoluteString)\nStatus \(status)\nSessions \(h.sessions.count)"
        }.joined()
    }
}

/// The third-party notices, scrolled to a component's section.
private struct Notices: View {
    let section: String
    private let parts = (Bundle.main.url(forResource: "THIRD_PARTY_NOTICES", withExtension: "md")
        .flatMap { try? String(contentsOf: $0, encoding: .utf8) } ?? "").split(separator: /\n(?=## )/).map(String.init)

    var body: some View {
        ScrollViewReader { proxy in
            ScrollView {
                VStack(alignment: .leading, spacing: 0) {
                    ForEach(parts.indices, id: \.self) { Text(parts[$0]).id($0) }
                }
                .font(.caption.monospaced()).textSelection(.enabled).padding(20)
            }
            .onAppear {
                if let i = parts.firstIndex(where: { $0.hasPrefix("## " + section) }) { proxy.scrollTo(i, anchor: .top) }
            }
        }
        .background(Color.page)
        .navigationTitle("Third-Party Notices")
        .navigationBarTitleDisplayMode(.inline)
    }
}
