import SwiftUI

/// Sidebar-level actions exposed to the iPadOS 26 system menu bar (`View` menu).
struct IPadSidebarCommands {
    let toggleSidebar: () -> Void
    let toggleCompact: () -> Void
    let toggleInbox: () -> Void
    let focusSearch: () -> Void
}

/// Terminal-level actions exposed to the iPadOS 26 system menu bar (`Tab` and `Pane` menus).
struct IPadTerminalCommands {
    let newTab: () -> Void
    let splitPane: () -> Void
    let closePane: () -> Void
    let focusNextPane: () -> Void
    let focusPrevPane: () -> Void
    let hasMultiplePanes: Bool
}

private struct IPadSidebarCommandsKey: FocusedValueKey {
    typealias Value = IPadSidebarCommands
}

private struct IPadTerminalCommandsKey: FocusedValueKey {
    typealias Value = IPadTerminalCommands
}

extension FocusedValues {
    var ipadSidebarCommands: IPadSidebarCommands? {
        get { self[IPadSidebarCommandsKey.self] }
        set { self[IPadSidebarCommandsKey.self] = newValue }
    }

    var ipadTerminalCommands: IPadTerminalCommands? {
        get { self[IPadTerminalCommandsKey.self] }
        set { self[IPadTerminalCommandsKey.self] = newValue }
    }
}

/// Native iPadOS 26 menu bar commands (`View`, `Tab`, `Pane`) mirroring desktop GoRex / Rex
/// (docs/IOS-041-ipad-multiplexer.md).
struct IPadMenuCommands: Commands {
    @FocusedValue(\.ipadSidebarCommands) private var sidebar
    @FocusedValue(\.ipadTerminalCommands) private var terminal

    var body: some Commands {
        CommandMenu("View") {
            Button("Toggle Sidebar") { sidebar?.toggleSidebar() }
                .keyboardShortcut("\\", modifiers: .command)
                .disabled(sidebar == nil)

            Button("Toggle Compact Sidebar") { sidebar?.toggleCompact() }
                .keyboardShortcut("\\", modifiers: [.command, .shift])
                .disabled(sidebar == nil)

            Divider()

            Button("Needs You") { sidebar?.toggleInbox() }
                .keyboardShortcut("i", modifiers: [.command, .shift])
                .disabled(sidebar == nil)

            Button("Search tabs") { sidebar?.focusSearch() }
                .keyboardShortcut("f", modifiers: .command)
                .disabled(sidebar == nil)
        }

        CommandMenu("Tab") {
            Button("New Tab") { terminal?.newTab() }
                .keyboardShortcut("t", modifiers: .command)
                .disabled(terminal == nil)
        }

        CommandMenu("Pane") {
            Button("Split Pane") { terminal?.splitPane() }
                .keyboardShortcut("d", modifiers: .command)
                .disabled(terminal == nil)

            Divider()

            Button("Previous Pane") { terminal?.focusPrevPane() }
                .keyboardShortcut("[", modifiers: .command)
                .disabled(terminal?.hasMultiplePanes != true)

            Button("Next Pane") { terminal?.focusNextPane() }
                .keyboardShortcut("]", modifiers: .command)
                .disabled(terminal?.hasMultiplePanes != true)

            Divider()

            Button("Close Pane") { terminal?.closePane() }
                .keyboardShortcut("w", modifiers: [.command, .shift])
                .disabled(terminal?.hasMultiplePanes != true)
        }
    }
}
