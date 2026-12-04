import SwiftUI

/// A part of the panel that appears once the glass is mostly open: the
/// header first, then each row 30 ms after the last.
private struct Reveal: ViewModifier {
    let stagger: Bool
    let revealed: Bool
    let delay: Double

    func body(content: Content) -> some View {
        content
            .opacity(!stagger || revealed ? 1 : 0)
            .animation(.easeIn(duration: 0.15).delay(delay), value: revealed)
    }
}

/// The space picker atop the list (docs/MOD-002-projects.md, Rex Go), or in a wide
/// window's bar beside the search: the space shown, and a panel of the
/// spaces, with Edit and New Space.
struct SpacePicker: View {
    /// Where the picker shows: a wide window's bar packs its items at the
    /// start, so one wider than there is room for goes into the menu beside
    /// the search.
    enum Place {
        case list
        case bar
        case sidebar
    }

    let spaces: [String]
    let current: String
    let color: (String) -> Color?
    /// The projects of a space.
    let count: (String) -> Int
    let choose: (String) -> Void
    let add: () -> Void
    let edit: () -> Void
    var place: Place = .list
    /// Atop the list: whether the panel is open. The list draws the panel
    /// under the capsule (SpacePanelLayer), with no arrow; the bar, which
    /// has no room below it of its own, opens a popover instead.
    var panel: Binding<Bool>?
    @State private var popover = false
    /// VoiceOver comes back to the capsule as the panel closes.
    @AccessibilityFocusState private var focus: Bool
    @Environment(\.accessibilityReduceMotion) private var still

    var body: some View {
        if let panel {
            capsule { withAnimation(still ? .easeInOut(duration: 0.15) : .snappy) { panel.wrappedValue = true } }
                .accessibilityFocused($focus)
                .onChange(of: panel.wrappedValue) { was, open in
                    if was && !open { focus = true }
                }
                .anchorPreference(key: SpacePickerBounds.self, value: .bounds) { $0 }
                // The panel goes with the picker, as Activity takes its place.
                .onDisappear { withAnimation(still ? .easeInOut(duration: 0.15) : .snappy) { panel.wrappedValue = false } }
        } else {
            capsule { popover = true }
                .popover(isPresented: $popover, attachmentAnchor: .rect(.bounds), arrowEdge: .top) {
                    SpacePanel(spaces: spaces, current: current, color: color, count: count,
                               choose: { s in popover = false; choose(s) },
                               add: { popover = false; add() },
                               edit: { popover = false; edit() })
                        .presentationCompactAdaptation(.popover)
                }
        }
    }

    private func capsule(_ open: @escaping () -> Void) -> some View {
        Button(action: open) {
            if place == .list {
                // The glass is the element the panel grows out of. A bar's
                // own glass is behind it, and two glass effects nest.
                label
                    .glassEffect(.regular.interactive(), in: .capsule)
            } else if place == .sidebar {
                // Inside IPadVerticalSidebar's HStack, allow the label to shrink
                // and truncate cleanly rather than forcing the sidebar wider than
                // its column width (especially in compact non-fullscreen windows).
                label
            } else {
                // A name longer than the room ends in an ellipsis, leaving
                // the search and the toggle their places. Fixed horizontal
                // sizing stops the bar's toolbar item from collapsing the
                // text to zero width while maxWidth still caps long names.
                label
                    .frame(maxWidth: 160)
                    .fixedSize(horizontal: true, vertical: false)
            }
        }
        .buttonStyle(.plain)
        .accessibilityLabel("Space")
        .accessibilityValue(SpaceName.shown(current))
    }

    private var label: some View {
        let compact = place != .list
        return HStack(spacing: place == .sidebar ? 6 : 10) {
            RoundedRectangle(cornerRadius: 4, style: .continuous)
                .fill(color(current) ?? Color.secondary.opacity(0.5))
                .frame(width: 14, height: 14)
            Text(verbatim: SpaceName.shown(current))
                .font(compact ? .title3.bold() : .title2.bold())
                .lineLimit(1)
                .minimumScaleFactor(place == .sidebar ? 0.8 : 1)
                .truncationMode(.tail)
                .contentTransition(.opacity)
            Image(systemName: "chevron.down")
                .font(.subheadline.weight(.semibold))
                .foregroundStyle(.secondary)
        }
        .foregroundStyle(.primary)
        .padding(.horizontal, place == .sidebar ? 0 : (compact ? 12 : 16))
        .frame(minHeight: 44)
        .contentShape(.rect)
    }
}

/// Where the list's picker is, for the panel to open under it.
struct SpacePickerBounds: PreferenceKey {
    static var defaultValue: Anchor<CGRect>? { nil }

    static func reduce(value: inout Anchor<CGRect>?, nextValue: () -> Anchor<CGRect>?) {
        value = value ?? nextValue()
    }
}

/// The panel atop the list, over the page: it grows from the capsule's
/// corner, 8 pt under it, and a tap beside it closes it. Its content
/// staggers in once the glass is mostly open (SpacePanel). It keeps
/// 16 pt from the foot of the page and scrolls its spaces past that.
struct SpacePanelLayer: View {
    let anchor: Anchor<CGRect>?
    @Binding var open: Bool
    let spaces: [String]
    let current: String
    let color: (String) -> Color?
    let count: (String) -> Int
    let choose: (String) -> Void
    let add: () -> Void
    let edit: () -> Void
    @Environment(\.accessibilityReduceMotion) private var still
    /// Set while the panel is on its way out, so the leaving view can
    /// never take the next tap where it is going.
    @State private var leaving = false

    var body: some View {
        GeometryReader { g in
            if open, let anchor {
                let r = g[anchor]
                ZStack(alignment: .topLeading) {
                    Color.clear
                        .contentShape(.rect)
                        .onTapGesture { close() }
                        .accessibilityHidden(true)
                    SpacePanel(spaces: spaces, current: current, color: color, count: count,
                               choose: { s in close(); choose(s) },
                               add: { close(); add() },
                               edit: { close(); edit() },
                               stagger: !still)
                        .fixedSize(horizontal: true, vertical: false)
                        // The glass hugs the panel: the cap below only
                        // limits it, and the room under a short panel stays
                        // the page's.
                        .glassEffect(.regular, in: .rect(cornerRadius: SpacePanel.radius, style: .continuous))
                        .shadow(color: .black.opacity(0.16), radius: 24, y: 8)
                        .frame(maxHeight: max(160, g.size.height - r.maxY - 8 - 16), alignment: .top)
                        // One element holding the rows, modal, so that
                        // VoiceOver keeps to the panel while it is open.
                        .accessibilityElement(children: .contain)
                        .accessibilityAddTraits(.isModal)
                        .accessibilityAction(.escape) { close() }
                        // Laid out over the whole layer, so that the scale
                        // can grow from the capsule's corner.
                        .padding(.leading, r.minX)
                        .padding(.top, r.maxY + 8)
                        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
                        .transition(still ? .opacity : .scale(scale: 0.85, anchor: origin(r, in: g.size)).combined(with: .opacity))
                }
                // Nothing in the layer answers a touch once it is going:
                // the leaving view can no longer be tapped where it was.
                .allowsHitTesting(!leaving)
            }
        }
        .onChange(of: open) { _, isOpen in if isOpen { leaving = false } }
    }

    private func close() {
        guard !leaving else { return }
        leaving = true
        withAnimation(still ? .easeInOut(duration: 0.15) : .snappy) { open = false }
    }

    /// The capsule's bottom-left corner, as a point of the layer.
    private func origin(_ r: CGRect, in size: CGSize) -> UnitPoint {
        guard size.width > 0, size.height > 0 else { return .topLeading }
        return UnitPoint(x: r.minX / size.width, y: r.maxY / size.height)
    }
}

/// The panel the picker opens: a header with Edit, each space with its
/// color and its projects, the one shown marked, and New Space last.
/// Its metrics keep to a 4 pt grid, and its corners nest: a row's face
/// sits `inset` in from the panel's edge, so its radius is the panel's
/// less that inset.
struct SpacePanel: View {
    let spaces: [String]
    let current: String
    let color: (String) -> Color?
    let count: (String) -> Int
    let choose: (String) -> Void
    let add: () -> Void
    let edit: () -> Void
    /// Whether the parts come in one by one once the glass is open.
    var stagger: Bool = false
    /// The staggered parts' entrance, replayed on each open.
    @State private var revealed = false
    /// Whether the parts take touches. They sit out of view until the
    /// entrance has played, but an ongoing touch can still land on one
    /// as the glass goes past: nothing takes a touch until the panel is
    /// mostly open, nor once it has started back.
    @State private var armed = false
    /// The width of the color squares' column, which the plus of New
    /// Space shares; it grows with the text.
    @ScaledMetric(relativeTo: .body) private var mark: CGFloat = 16
    /// VoiceOver goes to the header as the panel opens.
    @AccessibilityFocusState private var heading: Bool

    static let radius: CGFloat = 28
    /// The panel's padding on every side.
    static let inset: CGFloat = 8
    /// The padding inside a row, and in the header.
    static let pad: CGFloat = 12

    /// The delay of the first row, and the step between them.
    private static let rowDelay = 0.18
    private static let rowStep = 0.03

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            HStack {
                Text("Spaces")
                    .font(.headline)
                    .accessibilityAddTraits(.isHeader)
                    .accessibilityFocused($heading)
                Spacer()
                Button(action: edit) {
                    Text("Edit")
                        .font(.subheadline.weight(.semibold))
                }
                .buttonStyle(.borderless)
                .accessibilityLabel("Edit Spaces")
                .accessibilityInputLabels([Text("Edit"), Text("Edit Spaces")])
            }
            .padding(.horizontal, Self.pad)
            .frame(minHeight: 44)
            .modifier(Reveal(stagger: stagger, revealed: revealed, delay: 0.12))
            // The spaces scroll when the screen has no room for them all, at
            // a large text size or with many spaces; the header and New
            // Space stay in view.
            ViewThatFits(in: .vertical) {
                rows
                ScrollView { rows }
                    .scrollBounceBehavior(.basedOnSize)
            }
            Divider()
                .padding(.horizontal, Self.pad)
                .padding(.vertical, 4)
                .modifier(Reveal(stagger: stagger, revealed: revealed, delay: Self.rowDelay + Double(spaces.count) * Self.rowStep))
            Button(action: add) {
                HStack(spacing: Self.pad) {
                    Image(systemName: "plus")
                        .font(.subheadline.weight(.semibold))
                        .frame(width: mark)
                    Text("New Space")
                        .lineLimit(1)
                    Spacer()
                }
                .padding(.horizontal, Self.pad)
                .frame(minHeight: 44)
                .contentShape(.rect)
            }
            .buttonStyle(.plain)
            .foregroundStyle(.tint)
            .modifier(Reveal(stagger: stagger, revealed: revealed, delay: Self.rowDelay + Double(spaces.count + 1) * Self.rowStep))
        }
        .padding(Self.inset)
        .frame(minWidth: 288, idealWidth: 288)
        .allowsHitTesting(armed || !stagger)
        .onAppear { revealed = true; heading = true }
        .task {
            guard stagger else { return }
            try? await Task.sleep(for: .milliseconds(320))
            armed = true
        }
    }

    private var rows: some View {
        VStack(spacing: 4) {
            ForEach(Array(spaces.enumerated()), id: \.element) { i, s in row(s, at: i) }
        }
    }

    /// A space's row: its color, its name and its projects; the one shown
    /// is bold, checked and tinted.
    private func row(_ s: String, at i: Int) -> some View {
        let on = s == current
        return Button { choose(s) } label: {
            HStack(spacing: Self.pad) {
                RoundedRectangle(cornerRadius: 4, style: .continuous)
                    .fill(color(s) ?? Color.secondary.opacity(0.45))
                    .frame(width: mark, height: mark)
                VStack(alignment: .leading, spacing: 0) {
                    Text(verbatim: SpaceName.shown(s))
                        .font(.body.weight(on ? .semibold : .regular))
                        .lineLimit(1)
                    Text(projects(count(s)))
                        .font(.caption)
                        .foregroundStyle(.secondary)
                        .lineLimit(1)
                }
                Spacer(minLength: 8)
                if on {
                    Image(systemName: "checkmark")
                        .font(.subheadline.weight(.bold))
                        .foregroundStyle(color(s) ?? .primary)
                        // The row says Selected already.
                        .accessibilityHidden(true)
                }
            }
            .padding(.horizontal, Self.pad)
            .frame(minHeight: 52)
            .background {
                if on {
                    RoundedRectangle(cornerRadius: Self.radius - Self.inset, style: .continuous)
                        .fill((color(s) ?? .primary).opacity(0.12))
                }
            }
            .contentShape(.rect)
        }
        .buttonStyle(.plain)
        .accessibilityAddTraits(on ? .isSelected : [])
        .modifier(Reveal(stagger: stagger, revealed: revealed, delay: Self.rowDelay + Double(i) * Self.rowStep))
    }

    private func projects(_ n: Int) -> String {
        n == 0 ? String(localized: "No projects") : String(localized: "\(n) projects")
    }
}

/// Edit Spaces…: each space's color, hosts and name, and their order. A rename
/// or a deletion reaches every host with projects, now or as it connects;
/// a deletion moves the space's projects to Default and closes no tab.
/// Default keeps its name and stays.
struct EditSpaces: View {
    struct HostItem: Identifiable {
        let id: String
        let name: String
    }

    let spaces: [String]
    let carried: Set<String>
    let hosts: [HostItem]
    /// The projects of a space on the hosts connected now.
    let projects: (String) -> Int
    /// Whether host (by UUID string) is hidden in space.
    let isHostHidden: (String, String) -> Bool
    /// Number of projects host holds in space.
    let hostProjects: (String, String) -> Int
    /// Toggles visibility of host in space.
    let setHostHidden: (String, String, Bool) -> Void
    /// Renames a space, from one name to another.
    let rename: (String, String) -> Void
    /// Deletes a space, after the user confirms.
    let delete: (String) -> Void
    @Environment(SpaceBook.self) private var book
    @Environment(\.dismiss) private var dismiss
    @State private var list: [String] = []
    @State private var renaming: String?
    @State private var name = ""
    /// The space to delete, once the user confirms.
    @State private var deleting: String?
    /// The space whose hosts checklist sheet is open.
    @State private var pickingHosts: String?

    var body: some View {
        NavigationStack {
            List {
                Section {
                    ForEach(list, id: \.self) { s in row(s) }
                        .onMove { from, to in
                            list.move(fromOffsets: from, toOffset: to)
                            book.reorder(list)
                        }
                        .onDelete { at in
                            deleting = at.first.map { list[$0] }
                        }
                        .listRowBackground(Color.card)
                } footer: {
                    Text("A space is the name on its projects. Renaming one renames it on every host; deleting one moves its projects to Default. A host that is offline takes the change when it connects.")
                }
            }
            .environment(\.editMode, .constant(.active))
            .scrollContentBackground(.hidden)
            .background(Color.page.ignoresSafeArea())
            .navigationTitle("Edit Spaces")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .confirmationAction) {
                    Button("Done") { dismiss() }
                }
            }
            .alert("Rename Space", isPresented: Binding { renaming != nil } set: { if !$0 { renaming = nil } }, presenting: renaming) { s in
                TextField(s, text: $name)
                Button("Cancel", role: .cancel) {}
                Button("Save") {
                    let to = name.trimmingCharacters(in: .whitespacesAndNewlines)
                    guard !to.isEmpty, to != s else { return }
                    rename(s, to)
                    list = list.contains(to) ? list.filter { $0 != s } : list.map { $0 == s ? to : $0 }
                }
            }
            .alert(deleting.map { String(localized: "Delete space \(SpaceName.shown($0))?") } ?? "",
                   isPresented: Binding { deleting != nil } set: { if !$0 { deleting = nil } }, presenting: deleting) { s in
                Button("Cancel", role: .cancel) {}
                Button("Delete", role: .destructive) {
                    delete(s)
                    list.removeAll { $0 == s }
                }
            } message: { s in
                Text("Its \(projects(s)) projects move to Default. No tab closes.")
            }
            .sheet(isPresented: Binding { pickingHosts != nil } set: { if !$0 { pickingHosts = nil } }) {
                if let s = pickingHosts {
                    SpaceHostsSheet(
                        space: s,
                        hosts: hosts,
                        isHostHidden: { isHostHidden($0, s) },
                        hostProjects: { hostProjects($0, s) },
                        setHostHidden: { setHostHidden($0, s, $1) }
                    )
                }
            }
        }
        .onAppear { list = spaces }
    }

    /// A menu item's icon: the color's dot, checked when it is the
    /// space's color. A palette-colored UIImage keeps its color inside
    /// menus, where a tinted SF Symbol comes out monochrome.
    private func menuDot(_ color: UIColor, on: Bool, outline: Bool = false) -> Image {
        let name = on ? (outline ? "checkmark.circle" : "checkmark.circle.fill")
            : (outline ? "circle" : "circle.fill")
        return Image(uiImage: UIImage(systemName: name,
                                      withConfiguration: UIImage.SymbolConfiguration(paletteColors: [color]))!)
    }

    /// A space's row: its color to pick, its name, and Rename.
    private func row(_ s: String) -> some View {
        HStack(spacing: 12) {
            Menu {
                ForEach(ProjectColor.all, id: \.id) { c in
                    Button {
                        book.setColor(c.id, for: s)
                    } label: {
                        Label {
                            Text(HostSection.colorName(c.id))
                        } icon: {
                            menuDot(UIColor(Color(project: c.id) ?? .secondary), on: book.colors[s] == c.id)
                        }
                    }
                }
                Divider()
                Button {
                    book.setColor(nil, for: s)
                } label: {
                    Label {
                        Text("No Color")
                    } icon: {
                        menuDot(.secondaryLabel, on: book.colors[s] == nil, outline: true)
                    }
                }
            } label: {
                Circle()
                    .fill(Color(project: book.colors[s]) ?? Color.secondary.opacity(0.4))
                    .frame(width: 22, height: 22)
            }
            .accessibilityLabel("Color")
            .accessibilityValue(book.colors[s].map { HostSection.colorName($0) } ?? String(localized: "No Color"))
            Text(verbatim: SpaceName.shown(s))
            Spacer()
            if hosts.count > 1 {
                let shownCount = hosts.filter { !isHostHidden($0.id, s) }.count
                Button {
                    pickingHosts = s
                } label: {
                    Text(shownCount == hosts.count ? String(localized: "All hosts") : String(localized: "\(shownCount)/\(hosts.count) hosts"))
                        .font(.subheadline)
                        .foregroundStyle(.secondary)
                }
                .buttonStyle(.borderless)
            }
            if !s.isEmpty {
                Button("Rename") {
                    name = s
                    renaming = s
                }
                .buttonStyle(.borderless)
            }
        }
        .deleteDisabled(s.isEmpty)
    }
}

/// Sheet for picking which hosts appear in an existing space.
struct SpaceHostsSheet: View {
    let space: String
    let hosts: [EditSpaces.HostItem]
    let isHostHidden: (String) -> Bool
    let hostProjects: (String) -> Int
    let setHostHidden: (String, Bool) -> Void
    @Environment(\.dismiss) private var dismiss

    var body: some View {
        NavigationStack {
            List {
                Section {
                    ForEach(hosts) { host in
                        let checked = !isHostHidden(host.id)
                        let projs = hostProjects(host.id)
                        Button {
                            setHostHidden(host.id, checked)
                        } label: {
                            HStack(spacing: 12) {
                                Image(systemName: checked ? "checkmark.circle.fill" : "circle")
                                    .foregroundStyle(checked ? Color.accentColor : Color.secondary)
                                    .font(.title3)
                                VStack(alignment: .leading, spacing: 2) {
                                    Text(verbatim: host.name)
                                        .foregroundStyle(.primary)
                                    if !checked, projs > 0 {
                                        Text("\(projs) projects hidden")
                                            .font(.caption)
                                            .foregroundStyle(.secondary)
                                    }
                                }
                                Spacer()
                            }
                            .contentShape(.rect)
                        }
                        .buttonStyle(.plain)
                        .listRowBackground(Color.card)
                    }
                } footer: {
                    Text("Unchecked hosts stay hidden in this space. Their projects and tabs are not deleted.")
                }
            }
            .scrollContentBackground(.hidden)
            .background(Color.page.ignoresSafeArea())
            .navigationTitle(SpaceName.shown(space))
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .confirmationAction) {
                    Button("Done") { dismiss() }
                }
            }
        }
    }
}

/// Sheet for creating a new space with an optional host checklist.
struct NewSpaceSheet: View {
    let hosts: [EditSpaces.HostItem]
    let create: (String, Set<String>) -> Void
    @Environment(\.dismiss) private var dismiss
    @State private var name = ""
    @State private var hidden: Set<String> = []

    private var trimmed: String { name.trimmingCharacters(in: .whitespacesAndNewlines) }

    var body: some View {
        NavigationStack {
            Form {
                Section {
                    TextField("Name", text: $name)
                        .textInputAutocapitalization(.words)
                } footer: {
                    Text("The space stays here, empty, until a project moves into it.")
                }
                if hosts.count > 1 {
                    Section("Hosts") {
                        ForEach(hosts) { host in
                            let checked = !hidden.contains(host.id)
                            Button {
                                if checked { hidden.insert(host.id) } else { hidden.remove(host.id) }
                            } label: {
                                HStack(spacing: 12) {
                                    Image(systemName: checked ? "checkmark.circle.fill" : "circle")
                                        .foregroundStyle(checked ? Color.accentColor : Color.secondary)
                                        .font(.title3)
                                    Text(verbatim: host.name)
                                        .foregroundStyle(.primary)
                                    Spacer()
                                }
                                .contentShape(.rect)
                            }
                            .buttonStyle(.plain)
                        }
                    }
                }
            }
            .scrollContentBackground(.hidden)
            .background(Color.page.ignoresSafeArea())
            .navigationTitle("New Space")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button("Cancel") { dismiss() }
                }
                ToolbarItem(placement: .confirmationAction) {
                    Button("Add") {
                        guard !trimmed.isEmpty else { return }
                        create(trimmed, hidden)
                        dismiss()
                    }
                    .disabled(trimmed.isEmpty)
                }
            }
        }
    }
}
