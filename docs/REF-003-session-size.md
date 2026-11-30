---
name: REF-003
description: "How one session gets one terminal size when several clients attach: authority, focus claims and the idle policy. Use when you change sizes or attach."
metadata:
  created: "2026-10-29"
  updated: "2026-11-30"
---

# REF-003: Session size with several clients

Status: reference. It describes the code in main.

A session has one PTY and one terminal grid, even when several clients attach at once (for example, a Mac window and a remote machine or iPhone mirroring the same session). Letting the last resizer win would flip the PTY between grids and corrupt inline programs such as Claude Code or shell prompts that never emit a full redraw. Instead, the server picks one **authority** whose size governs the session.

```text
Desktop windows (focus + typing + 60s presence) ──┐
                                                  ├──► authorityLocked() ──► PTY + server vt (1 grid)
iOS / Rex API client (size lock, 30s lease) ──────┘
```

## Pick one authority per session

The server (`internal/rex/session.go`, `authorityLocked`) selects the authority in strict priority order:

1. **Size lock (`lockSize`)**: a device that claimed the size explicitly, such as the layout sheet or the iPhone app via the Rex API gateway.
2. **Last active window**: the attached client that typed last or claimed focus last.
3. **Last sized attach**: the client that attached last with a size; an unsized attach (such as the Rex API gateway stream) becomes authority only when no sized client is attached.

Every attached client records its attach size and each subsequent resize:

- A resize from the authority applies after it settles for `150 ms` (`resizeSettle`), so a window drag resizes the PTY once.
- A resize from a non-authority client is only recorded; when authority changes (typing, focus claim, or detach), the session applies the new authority's recorded size immediately.
- A newly attaching client does not resize a session that another client is actively typing in; focus reports (`CSI I` / `CSI O`) do not count as typing.
- Only the authority's terminal answers (cursor position, colors, modes) reach the program. When the authority is mute (`Attach.Mute`, used by the Rex API gateway) or no client is attached, the server's emulator answers cursor and size queries at the session's grid, skipping color queries (`OSC 4`, `10`, `11`, color scheme) so programs fall back to their own timeout. Which terminal answers is decided when the query is read, not when the answer is written.

## Gate focus claims on local presence

Typing is an indirect signal, so desktop windows also claim sessions explicitly via the `focus` request or `focused` on attach. Because an unattended machine can keep GoRex in the foreground indefinitely, a focus claim also requires local **presence**: keyboard or mouse input anywhere on that machine within the last `60 seconds` (`presentFor`).

| Platform | Idle time source |
| --- | --- |
| macOS | `CGEventSourceSecondsSinceLastEventType` (HID system state, any input) |
| Windows | `GetLastInputInfo` and `GetTickCount` |
| Others | Unknown; the claim is always sent |

- The app checks focus each frame and sends a claim only on change: a focused window claims every pane in its active tab and drops claims for other tabs or unfocused windows.
- A pane whose stream attaches or reconnects claims immediately if its window is focused and present; older servers that return an error to `focus` are ignored.
- Idle time is sampled at most once per second; returning to an idle machine whose GoRex window is already focused triggers a fresh claim without requiring a focus change.
- Typing always claims the session regardless of idle time, because typing is itself presence.

| Scenario | Result |
| --- | --- |
| Mac in use + unattended PC mirroring sessions | PC idle > 60 s: launch and reconnects claim nothing, resizes only recorded; Mac keeps the size. |
| User moves to the PC | Any OS input makes PC present; focused PC window claims on next frame check (or typing) and applies PC size. |
| User returns to the Mac | Clicking or typing in the Mac window re-claims immediately and restores Mac size. |
| App restarts on active machine | Window gains focus while present, so panes claim without needing a keypress. |

## Override windows with a Rex API size lock on iPhone

The iPhone app (`ios/`) connects through the Rex API gateway (`internal/rexapi`, `owners.go`), which uses a **size lock** above window authorities so whoever types last between phone and desktop holds the grid.

- **Ownership and lease**: opening a terminal or reconnecting calls `session.own_block` with mode `take` (`TerminalSession.claim`). The gateway takes `lockSize` with the phone's last requested size and renews it every `5 seconds` (`renewEvery`) against a `30 second` lease (`sizeLease`).
- **Phone resizes**: after rotation, pinch-zoom, or layout change, the phone waits `100 ms` (`TerminalSession.fit`) and sends `resize`. The gateway records `desired` and applies it immediately if the client owns the block or no client owns it (`resizeBlock`, `LockedResize`), otherwise holds it until ownership. The phone never resizes for the soft keyboard and ignores stream `resize` messages.
- **Desktop while locked**: `lockSize` overrides window focus claims and resizes (`followAuthorityLocked`); `SessionInfo.SizedBy` is empty and `SizeLock` names the phone's client. Typing or pasting in a local pane unlocks at the pane's size (`App.takeSize`, `UnlockSize(sid, "", cols, rows)`), but a remote-host pane (`p.host != nil`) cannot unlock until the lock ends.
- **Release and retake**: within `5 s`, the gateway's next renewal (`renewOwned`) fails and clears the owner (`block_owner_changed`, reason `taken`), while keeping the phone's `take` claim; a `30 s` lease expiry ends the same way. If a `take` claimant later sends input (`write`, or key/paste via `block.event` or `client.key`), the gateway retakes the lock before delivering input (`takeOnInput`, reason `input`); `request`-only or non-claimant clients do not retake on input.
- **Disconnect and election**: closing the terminal calls `session.disown_block`. Dropping the connection (such as iOS backgrounding) releases blocks (`releaseBlocks`, reason `lost`) and remembers them so a timely reconnect restores unclaimed blocks (`restoreBlocks`). Waiting API clients inherit the lock in order: newest `take`, then newest `request` (`electLocked`). With no next owner, `UnlockSize(sid, "", 0, 0)` and `endSizeLockLocked` restore the window authority's recorded size immediately across all local and remote windows.

## Match what desktop windows and phones draw

Desktop windows and iOS handle mismatched grids differently because a desktop pane can clip while a narrow phone cannot.

### Keep desktop windows aligned with the session grid

- Each attach sends `Attach.Client`, and the server reports the authority in `SessionInfo.SizedBy` (empty during `SizeLock`). A non-authority window adopts the session's grid rather than its pane size and sends `resync` on its stream to replace bytes previously laid out at the wrong width.
- Typing or pasting in a pane claims authority immediately without waiting for the `500 ms` session poll, and resyncs back to the pane's size; between polls, a full-screen replay may arrive briefly before capture replaces it.
- A pane's own resize waits for the server to settle (`150 ms`, `resizeSettle`, `sizeWait`, `sizeSettle`) before resizing the local terminal, preventing premature reflow into scrollback that `resync` cannot mend; an already-matching size (`unlockSize`) applies without waiting.

### Shadow-emulate and reflow on iPhone when grids differ

- **Shadow emulation on mismatch**: `TerminalFeed` maintains a shadow `VTerminal` (`libghostty-vt`) on its background queue at the server's reported grid (from `resize` APC messages). When the server grid differs from the phone viewport, incoming output feeds the shadow terminal, encodes non-destructively (`VTerminal.reflowedReplay`), reflows to the phone's width, and coalesces (`~80 ms`) into DEC mode 2026 (`\x1b[?2026h` ... `\x1b[?2026l`) frames—preventing wrapped `CSI n A` + `CSI 0 J` redraws from duplicating lines into scrollback.
- **Passthrough on match**: once the server grid matches the phone viewport, `TerminalFeed` flushes one final sync frame and passes raw bytes directly to GhosttyKit.
- **Why the phone still claims size on interaction**: `SIGWINCH` lets TUIs adapt tables and status bars to the phone width, keeps full-screen coordinates (`vim`, `htop`, mouse clicks) accurate, and avoids shadow-reflow CPU cost and scrollback jumps.

### Defer terminal resizes during a divider drag

- Dragging a pane divider (or moving a pane) moves the pane frames with the pointer while terminals hold their resting size, avoiding per-frame reflows and repeated inline redraws.
- On release, the terminal adopts the final size once the session settles (`150 ms`, `sizeWait`), requests `resync`, and trims pane history to the session's screen plus the last `64 KB` (`resyncHistory`). A press that ends where it started takes no size and sends no resync.

## Failure modes and limits

- **Clipped non-authority pane**: a desktop window that does not hold authority renders the authority's grid and clips right columns and bottom rows (including inline agent prompts) until the pane grows or reclaims size; GoRex never scales fonts to fit.
- **Machine-level presence**: presence tracks OS-wide input, not per-window input, so activity in another app counts as present (in practice, that other app also takes window focus).
- **Remote-host unlock gap**: a desktop viewing a session over a remote host (`p.host != nil`) cannot break an active Rex API size lock by typing; it regains control only when the lock is released or its `30 s` lease expires.
- **Scrollback width mismatch**: programs that keep old-width scrollback across a resize retain that wrapping permanently because `resync` resets only the visible screen.
