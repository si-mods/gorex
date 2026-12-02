---
name: DSK-018
description: "Human closes on the desktop send Undoable to the session server and record up to 8 holds per window so Undo Close (Cmd+Shift+T / Ctrl+Shift+Z) reopens them within the server's one-minute hold window. Use when changing desktop close paths, undo-close history, or the Undo Close command."
metadata:
  created: "2026-12-02"
  updated: "2026-12-02"
---

# DSK-018: Undo close on the desktop

Status: built.

This doc decides how the desktop app uses the session server's held closes (`internal/rex/holds.go`) so a person can undo an accidental pane, tab or project close. It extends [`DSK-013`](DSK-013-messages.md) for the status toast shown after a held close.

## Problem

The session server supports undoable closes (`pane.close`, `tab.close`, `space.close` with `Undoable: true`, returning a `Hold` id kept for `rex.HoldTTL`, one minute) and `hold.undo` to put them back with their IDs and running sessions. The desktop app does not send `Undoable: true` on any close path, so closing a pane (`⌘W`), a tab (`⇧⌘W`), a floating pane or a project ends the sessions at once and cannot be undone.

## Goal

- Every human close of a local pane, tab, floating pane or project sends `Undoable: true` and records the returned hold in a per-window LIFO stack capped at 8 entries.
- Scripted, remote, exit, teleport, quit and window-detach closes stay immediate with `Undoable: false`.
- An "Undo Close" command (`close.undo`, `⇧⌘T` on macOS, `Ctrl+Shift+Z` elsewhere) pops the newest live hold, sends `hold.undo`, and shows and focuses what came back.
- A status toast confirms each undoable close and hints at the shortcut.

## Non-goals

- No undo for panes on remote hosts or extension panes without a local session (`holdPane` requires a local session).
- No undo for `Delete Space` (named project groups in `spaces.go`), which keeps its confirm dialog (`DSK-013`).
- No undo for `Quit and End All Sessions` (`cmdEndAll`) or CLI `gorex kill`.

## Design

```text
User close (⌘W / ⇧⌘W / × / confirm yes)
  -> pane.close / tab.close / space.close (Undoable: true)
  -> server holds sessions for 1m (rex.HoldTTL), returns Hold id
  -> window pushes onto LIFO stack (cap 8; evicts oldest via hold.release)
  -> status toast ("Closed <label> — ⇧⌘T to undo")

Undo Close (⇧⌘T / Ctrl+Shift+Z / menu / palette)
  -> pop newest non-expired entry
  -> hold.undo -> server restores layout & sessions
  -> reconcile + select space/tab + focus restored pane
```

### Human closes send Undoable; non-human closes stay immediate

- Human closes enter through `askClosePane`, `askCloseTab`, `endAsked` (`closeconfirm.go`) and `workspaceConfirm` (`workspaceview.go`), which route to `userClosePane`, `userCloseTab` and `userCloseWorkspace` (`undo.go`).
- Existing confirmation popconfirms and dialogs stay unchanged; undo works in addition to them.
- When closing the last workspace, `userCloseWorkspace` opens a fresh workspace before sending `space.close` so the window stays open and can still undo the close.
- Non-human closes (`closePane`, `closeTab`, `closeWorkspace`, `dropPane`, `endPane`, `teleport.go`, `quitAndEnd`, `detach`) stay immediate and never set `Undoable: true`.
- When a target cannot be held (no server, read-only server, remote host pane, or extension pane without a session), the user close falls back to the immediate local close.

### Per-window LIFO stack capped at 8 holds

- Each `App` window holds an `undoStack` of at most 8 `undoEntry` records, newest last.
- Each entry stores the server `hold` id, kind (`pane`, `tab`, `space`), display `label`, timestamp `at`, and `spaceID`, `tabID`, `sid` for UI selection.
- Pushing a 9th entry drops the oldest entry and sends `hold.release` so the server ends its sessions immediately instead of waiting out `rex.HoldTTL` (60 s).

### Undo Close command and non-conflicting shortcut

- `cmdUndoClose` (`close.undo`) uses `CmdOrCtrl+Shift+T` (`⇧⌘T`) on macOS and `Ctrl+Shift+Z` on Windows and Linux.
- `Cmd+Z` and `Cmd+Shift+Z` are left to `RoleUndo` and `RoleRedo` in the Edit menu; `Ctrl+Shift+T` is left to `cmdNewTab` on non-macOS.
- `cmdUndoClose` is listed in the Shell menu and the command palette right after `Close Pane` and `Close Tab`.
- Running `undoClose` pops entries from newest to oldest, skipping any whose age is at least `rex.HoldTTL` or for which the server answers `hold_not_found`. If nothing live remains, it does nothing visible and shows no error.
- On success, `undoClose` switches the window to `res.Space` if needed, selects `res.Tab`, and calls `revealNew` on `res.New`.

### Status toast feedback

- When a human close records a hold, the window shows a `toastStatus` toast (`toast.go`) reading `"Closed {label} — {keys} to undo"`.
- The toast reuses the single window toast slot from [`DSK-013`](DSK-013-messages.md) with no new UI framework or tokens.

### Code

- `undo.go`: `undoStack`, `undoEntry`, `userClosePane`, `userCloseTab`, `userCloseWorkspace`, `undoClose`.
- `app.go`: `App.undo` field.
- `closeconfirm.go`: `askClosePane`, `askCloseTab`, `endAsked` route to `userClosePane` and `userCloseTab`.
- `workspaceview.go`: `workspaceConfirm` routes to `userCloseWorkspace`.
- `commands.go`, `menubar.go`: `cmdUndoClose` registration, Shell menu and palette placement.
- `internal/rex/holds.go`: set `h.pane` for floating panes in `holdPane` so `undoBlock` restores floats without dereferencing nil.

## Failure modes

- **Hold expired or already released**: skipped locally when `now - at >= rex.HoldTTL`, or on server `hold_not_found` by trying the next stack entry; an empty stack is a silent no-op.
- **Server disconnected or read-only**: human closes fall back to local close; `undoClose` is a silent no-op.
- **Server restart or upgrade**: held closes are lost on the server (`REF-005`); `hold.undo` answers `hold_not_found` and the desktop skips the stale entry silently.

## Alternatives

- **Direct `pane.close` / `tab.close` / `space.close` commands via `store.send`**: chosen, because `layout.apply` batches do not return `Hold` ids and require every omitted session to be ended.
- **`Cmd+Z` accelerator**: rejected, because `mygo.RoleUndo` already claims `Cmd+Z` in the Edit menu for text fields.
- **Per-store global undo stack**: rejected, because per-window stacks keep undo scoped to the window where the user closed the pane or tab.

## Tests

- `undo_test.go`: human pane (tiled and floating), tab and workspace closes send `Undoable: true`, record holds and show status toast; scripted/internal/quit closes do not record holds; `undoClose` sends `hold.undo` for the newest live hold, restores layout and focus, and skips expired/missing holds; stack caps at 8 and releases the oldest hold.
- `internal/rex/holds_test.go`: floating pane `pane.close` with `Undoable: true` and `hold.undo`.
- `commands_test.go`: `TestAccelsUnique`, `TestMenuAccelsLeaveTerminalKeys`, `TestActionRegistry`.
