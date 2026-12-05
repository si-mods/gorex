---
name: IOS-052
description: "Undo Close on iOS/iPadOS via Rex revision 20 client.undo_close with a Toast Undo button and Shift+Cmd+T, horizontal swipe-to-close and blue Rename on sidebar tab rows, and tab-count wording on Close Session confirmation. Use when changing iOS close paths, UndoCloseStore, TabSwipeRow, or Close Session dialogs."
metadata:
  created: "2026-12-05"
  updated: "2026-12-05"
---

# IOS-052: Undo Close, Sidebar Swipe Actions, and Close Session Confirmation

Status: built.

## Problem

1. **Closing a tab, pane, or session on iOS cannot be undone.** The Rex API server (revision 20+) already implements `undoable: true` on `block.close`, `session.close_window`, and `session.destroy`, plus `client.undo_close` to reopen held closes within ~60 seconds. Rex Go sends none of these flags, so an accidental close ends the shell immediately.
2. **Closing or renaming a tab in the sidebar requires a long press.** Both `IPadSidebar` and `HostSection` render tab rows inside `ScrollView` + `LazyVStack`, so tabs have only a context menu and no quick swipe-to-close or swipe-to-rename gesture.
3. **Close Session confirmation omits the tab count.** `TerminalScreen` asks `"Close <name> and every tab in it?"` without telling the user how many tabs will be closed.

## Goal

- Human closes of panes, tabs, and sessions on hosts at API revision 20+ (and Demo) send `undoable: true`, record an entry in `UndoCloseStore`, and show a glass `Toast` with an `Undo` button (swipeable to dismiss).
- `Undo Close` is available in the iPadOS `Tab` menu and on `⇧⌘T`, restoring the newest non-expired close and focusing what came back.
- Swiping a tab row left in `IPadSidebar` or `HostSection` reveals a blue `Rename` action next to a red `Close` action; swiping all the way across triggers `Close` directly (backed by Undo Close).
- `Close Session` confirmation dialogs name the session and state how many tabs will close.

## Design

### Undo Close (`ios/GoRex/Rex/UndoClose.swift`, `Host.swift`)

- `Host.canUndoClose` is true for `isDemo` or `control.apiRevision >= 20`.
- `closePane`, `closeWindow`, and `closeSession` accept `undoable: Bool = false`. When `undoable && canUndoClose`, they include `"undoable": true` in the RPC payload.
- `Host.undoClose()` calls `client.undo_close` and returns `UndoCloseResult(sessionID, windowID, blockID)`. Demo mode keeps a local LIFO stack mirroring the same behavior.
- `UndoCloseStore.shared` holds a LIFO stack (capped at 8, 58 s TTL matching the server's 60 s `HoldTTL`) of recent closes across hosts.
- Recording a close shows a top-of-screen `Toast` (`atTop: true`, `seconds: 6`, `button: Undo`, swipe up to hide) so it stays visible above keyboards, `ComposerBar`, and `TerminalScreen` transitions. Tapping `Undo` or pressing `⇧⌘T` calls `host.undoClose()` and invokes `HostListView`'s restore handler to navigate to the restored `(host, session, block)`.

### Sidebar Swipe Actions (`ios/GoRex/Views/TabSwipeRow.swift`)

- Because `IPadSidebar` and `HostSection` use `ScrollView` + `LazyVStack` (not `List`), `TabSwipeRow` provides a horizontal-only `DragGesture` that yields to vertical scrolling:
  - Swiping left snaps open (`92 pt`) and slides in two translucent iOS 26 Liquid Glass circular icons from the trailing edge (`GlassEffectContainer(spacing: 8)`): blue `Rename` (`.glassEffect(.regular.tint(.blue.opacity(0.28)).interactive(), in: .circle)`, 36 pt) beside red `Close` (`.glassEffect(.regular.tint(.red.opacity(0.32)).interactive(), in: .circle)`, 36 pt), traveling right behind the row without ever overlapping under the sliding pill.
  - Full left swipe (past 55% of row width) morphs the red `Close` circle into a red Liquid Glass capsule with haptic feedback and closes the tab immediately on release, backed by the top-of-screen Undo Close toast. Tapping the red `Close` circle also closes immediately with Undo Close.
  - Parent views bind `openID: String?` so only one row stays open at a time.

### Close Session Confirmation

- `TerminalScreen` and `HostSection` format the confirmation message with both the session name and its tab count (e.g., `"Close \"<name>\" and its 3 tabs?"`, or singular `"1 tab"`).

## Tests

- `UndoCloseTests`: stack cap, TTL expiry, `UndoCloseStore` toast trigger and button press, `Host` demo undo for pane, window, and session.
- `TabSwipeTests`: threshold geometry for partial reveal vs full-swipe close.
- `CloseSessionMessageTests`: singular, plural, and zero-tab confirmation copy.
