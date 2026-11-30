---
name: REF-006
description: "The session server: one PTY and one screen for each shell, data flow, recovery, attach and terminal queries. Use when you change `internal/rex` sessions."
metadata:
  created: "2026-11-07"
  updated: "2026-11-30"
---

# REF-006: The session server's terminals

Status: reference. It describes the code in main.

The session server (`GoRex -server`, package `internal/rex`) runs every local shell in its own PTY alongside a headless terminal emulator, `session.vt` (`internal/rex/session.go`). Program output feeds `session.vt` in lockstep with attached clients so sessions survive window quits, full-screen TUIs (`vim`, `lazygit`, `htop`) reattach cleanly at their exact grid, Rex apps receive GHOSTSNP snapshots (`GhosttySnapshot`), and `capture`, `format`, `clear`, `reset`, the CLI, and teleport (`scrollback.txt`) can query the live screen. Terminal modes for `modes` come from a separate parser (`decModes` in `paste.go`), not the emulator.

Related docs: sizes in [`REF-003`](REF-003-session-size.md), program status in [`MOD-001`](MOD-001-osc-7501.md), Rex apps in [`REF-005`](REF-005-rex-api.md), teleport in [`DSK-003`](DSK-003-teleport.md), and server updates in [`DSK-004`](DSK-004-app-server-update.md).

```text
program (shell, vim, claude ...)
     │ PTY (forkpty, or ConPTY on Windows)
     ▼
session.read (64 KiB) ──► graphics.filter (Kitty file images → in-band, recorded)
     ├──► vt.Feed          (screen + ~8 MiB scrollback)
     ├──► modes, batch     (bracketed paste, DEC mode 2026)
     ├──► status.feed      (OSC 7501 records, OSC 133;A)
     └──► attached client queues (2 MiB cap → in-band resync)
               ├──► local window (escape sequences)
               ├──► remote GoRex (escape sequences)
               └──► rexapi gateway (framed GHOSTSNP → Rex apps)
```

## Share one libghostty-vt emulator across desktop and server

- Both desktop windows and the server use `libghostty-vt` via MyGo's terminal plugin (`github.com/egoist/mygo/plugins/terminal`, replaced by `si-mods/mygo` in `go.mod`), built with Zig and loaded dynamically with no cgo.
- A window creates a `terminal.Terminal` with a MyGo view so glass and backdrop shaders compose over it ([`DESIGN.md`](../DESIGN.md)); the server creates a viewless instance (`terminal.New` with a no-read `Conn` in `newVT`), sharing the same code across macOS, Linux, and Windows ConPTY (`pty_windows.go`).
- The iOS app renders in a GhosttyKit Metal surface (`si-mods/ghosttykit-rootshell`, `ios/project.yml`, `ios/GoRex/Terminal/Ghostty.swift`), and its `GhosttyKitAppStore` static library also exports `libghostty-vt` (`GhosttyVt`, [`IOS-032`](IOS-032-merge-ghostty-vt.md)) so `VTerminal.swift` decodes GHOSTSNP snapshots into escape sequences.

## Stream output with bounded queues and shared recovery

### Bound per-client queues instead of stalling fast readers

- `session.read` reads up to `64 KiB` at a time and, under the session lock, feeds `vt`, tracks modes/status, and enqueues the bytes for each client (`attached.send`); each client drains its own queue in `attached.writer`.
- When a local or remote client queues more than `2 MiB` (`maxQueuedBytes`), the server drops its backlog instead of disconnecting it, sending `CAN`, `ST`, `screenReset`, a fresh snapshot with `256 KiB` of scrollback, and live output (`attached.resync`), at most once per `1 s` (logged at most once per client per `10 s`).
- A connection closes only on write timeout or write error; framed attaches are framed only up to the initial snapshot so plain-byte resyncs work transparently. The `rexapi` gateway drains server attaches immediately and collapses slow downstream clients itself (`stream.collapse` in `internal/rexapi/data.go`, [`REF-005`](REF-005-rex-api.md)).

### Recover dropped or starved streams with one policy

Local windows, remote windows, and Rex Go on iOS enforce the same recovery contract (pinned by `TestLostStreamWaitsForItsInput`, `TestLocalPaneTakesKeysAfterItsStreamWasLost`, `TestLocalStreamReattaches`, and `testLostConnectionKeepsConnectingAgain` / `testBackoff` in `ios/GoRexTests/ConnectionTests.swift`):

- **Infinite reattach while alive**: clients reattach with `250 ms` doubling to `2 s` backoff, reclaim size and focus, and replace the screen from a fresh snapshot.
- **Starved stream watchdog (`paneStream.watch`)**: if session output grows while a stream delivers nothing, the client closes it to trigger reattach and logs a throttled goroutine dump.
- **Bounded offline typing**: keys typed during an outage queue in order up to `64 KiB` and `10 s` (`maxQueuedInput`, `queuedInputTTL`), then drop so stale keystrokes never hit an unseen screen.
- **Delayed interruption notice**: after `1 s` (`streamNoteDelay`), the pane shows *"The terminal stream was interrupted. Reconnecting automatically."* Brief glitches show nothing.
- **Terminal termination**: a terminal ends only when its program exits, its window closes, the server refuses the stream, or its snapshot is unreadable. Host transports redial forever (`1 s`–`30 s` on desktop, `0.5 s`–`10 s` on iOS).

## Attach, snapshot, and resync after resize

A client sends an `Attach` line (`internal/rex/proto.go`). If it supplies a size, `resizeForAttach` applies it unless the last-active client is still attached or a size lock is held. The server replies `{"ok":true}`, sends the snapshot (`snapshotLocked`, waiting up to `100 ms` via `waitBatchLocked` for DEC mode 2026 synchronized updates to finish), and then streams live output; bytes written by the client become PTY input.

| Client | Attach format and behavior |
| --- | --- |
| Local GoRex window | `rex.Stream` (`client.go`), unframed escape sequences (`vt.Snapshot`: title, screen/scrollback/cursor/modes, Kitty graphics; `History` trims oldest scrollback). Terminal renders at session size (`ResizeByConn`). |
| Remote GoRex window | Same over remote listener (`hosts.go`, `hostStream`), with bounded queue and write timeouts. |
| Rex apps (`internal/rexapi`) | Framed (`SnapshotHeader` with length, size, format) with `Snapshot: "ghostty"` (GHOSTSNP + title + Kitty graphics; `startStream` in `data.go`). Gateway refuses servers lacking `snapshot.ghostty` or falling back to escape sequences. |

- **Kitty graphics**: `graphics.filter` (`imageDir`) rewrites file-medium images up to `4 MiB` into in-band chunks (at most `6 MiB` added per read) so remote windows can display them. `graphics.record` keeps the last `8 MiB` for `graphics.replay` after snapshots, replacing prior transmits of the same id and dropping freed ids (`d=I` without placement); upgrades carry this history in `sessionState.Images`.
- **Post-resize resync**: `150 ms` after a session's last resize, the server resends the alternate screen to all clients (`resyncScreen`). For the main screen, the desktop app sends an in-band `resync` (`resyncPane` in `state.go`, retrying every `50 ms` up to 20 times until the session matches the pane size) so reset and screen stay ordered with stream output; against older servers without `resync`, it falls back to capture plus `64 KiB` of scrollback (`resyncHistory`).

## Route terminal queries and encode structured input

- **Single answerer**: only the authority's answers reach the program (`authorityLocked`, `answererLocked`, `admit`; [`REF-003`](REF-003-session-size.md)). From every other client, `dropReplies` strips CPR, DA, DSR, DECRPM, window size, keyboard-protocol flags, and OSC/DCS/APC strings except OSC 5522 (Kitty clipboard paste).
- **Server emulator fallback**: when the authority is mute (`Attach.Mute`, used by `rexapi`) or no client is attached, `vt`'s `vtConn` answers cursor and size queries at the session's grid, skipping color queries (OSC, `CSI ? 997`). Answer ownership is decided at feed time (`answerLocked`) so concurrent attaches never duplicate or drop a reply.
- **Non-client ops and OSC 7501**: `input`, `key`, `mouse`, `focusReport`, and `paste` (`inputProgram`) always strip replies; the server answers OSC 7501 queries itself (`statusReply`).
- **Input encoding (`internal/rex/input.go`)**: `Key` (`vt.EncodeKey`, mapping Rex `key_a` to W3C `KeyCode` across legacy, modifyOtherKeys, and Kitty keyboard modes), `Mouse` (`vt.EncodeMouse`), `FocusReport` (`vt.EncodeFocus`), and `paste` (wrapping bracketed paste from `session.modes`, including for ConPTY).

## Track OSC 7501 status records and seen timestamps

- `status.go` parses OSC 7501 and OSC 133;A in Go (keeping up to `64` records in `session.status`, exposed in `SessionInfo.Statuses` and `Status`) because MyGo's terminal plugin does not forward OSC 7501 reports to Go.
- A shell prompt (`133;A`), foreground return to shell (`info`), or program exit clears all records except `done` and `error`; RIS (`ESC c`) clears all records.
- `programStatus.seen` (`SessionInfo.StatusSeen`) tracks the `updated` timestamp of the latest `done`/`error` record a user viewed (`seeStatus` from desktop panes, `gorex.see_block` from Rex Go). It moves only forward, never past the latest `done`/`error`, broadcasts a `sessions` event, is read via `MostUrgent(Statuses, StatusSeen)`, and survives restarts and in-place upgrades.

## Manage server startup, upgrades, restarts, and exits

- **macOS `launchd` startup (`job_darwin.go`, `servercopy_darwin.go`)**: `rex.Connect` → `Spawn` APFS-clones (`cp -Rpc`, preserving build mtimes) the signed bundle to `Dir()/server/Versions/<build>/GoRex.app` with a `Current` link, removes prior unused builds, writes `server.plist` (`RunAtLoad` false, `server.log`, SHA-256 label per data dir, minimal env: `PATH`, `HOME`, `USER`, `LOGNAME`, `SHELL`, `TMPDIR`, `SSH_AUTH_SOCK`, `LANG`, `LC_*`, `GOREX_APP_EXE`), and runs `launchctl bootstrap gui/<uid>` + `launchctl kickstart`. Running under `launchd` instead of as the app's child prevents macOS Background Task Management / `loginwindow` (`askBTM: Error -98`, `applicationDeath`) from killing sessions when the app exits or relaunches for an update. `adopt` (`workspace.go`) upgrades older servers to `rex.ServerExecutable()`. Non-bundle binaries and other OSes spawn detached.
- **Session exit (`run`)**: drains remaining PTY output, caches escape sequences + Kitty graphics, GHOSTSNP, text, and title, and closes `vt`. After an upgrade, `resumeSession` rebuilds GHOSTSNP and text from the escape sequences.
- **In-place upgrade on macOS/Linux (`upgrade_unix.go`)**: probes `-server -handoff-version`, pauses PTY reads (`pause`) and drops clients, writes `handoff.json` (`sessionState`: PID, PTY fd, starting dir, size, escape-sequence snapshot, graphics history, title, output/bell counters, last input/output times, exit state, status records + seen time), and `exec`s `-server -resume` keeping children and listener/lock/PTY descriptors. Uses escape sequences rather than GHOSTSNP because GHOSTSNP is not guaranteed stable across `libghostty-vt` versions.
- **Restart and crash**: `gorex server restart`, crash, kill, or reboot ends processes; the next server replays `layout.jsonl` (`journal.go`) via `restoreLost` / `restorePane` to spawn fresh shells with the same IDs, directories, and sizes, empty screens, and no status records.
- **Windows upgrade (`upgrade_windows.go`)**: spawns the new binary inheriting console handles and signal pipes so consoles stay alive, closes the journal (`stopForUpgrade`, reopening via `goOn` on failure) so the new server can compact it without rename conflicts, and falls back to prompting the user for a restart (`adopt` in `workspace.go`).
- **Teleport**: packs the last `1 MiB` of `format` text as `scrollback.txt` and feeds it dimmed into the target emulator via `CreateOptions.prelude` ([`DSK-003`](DSK-003-teleport.md)).

## Failure modes and limits

- **Memory caps**: scrollback is capped at `~8 MiB` per session (`scrollback`), and Kitty graphics replay history at `8 MiB`.
- **Dual-emulator drift**: desktop windows and the server each parse output with `libghostty-vt`; server `resyncScreen` repairs the alternate screen and app `resyncPane` repairs resized main screens, but nothing repairs main-screen drift when size did not change.
- **Unanswered queries**: color queries (OSC, `CSI ? 997`) time out while `vt` answers (Rex app authority or no client), and any query fed while an answering window disconnects before replying goes unanswered.
- **False-positive reply stripping**: `dropReplies` strips input matching reply shapes from non-authority clients, including Shift+F3 (`CSI 1;2R`, which matches CPR).
- **Mid-sequence upgrade cut**: partial sequences buffered in `decModes`, `graphics.pending`, or `vt` at upgrade time are lost; the tail of an in-flight Kitty transfer passes through unrecorded (`graphics.cut`).
- **Windows updates**: when console signal pipes cannot be inherited or handoff fails, a server update becomes a restart that loses screen state.
- **GHOSTSNP compatibility**: iOS `GhosttyKitAppStore` (`si-mods/ghostty-rootshell`) must remain wire-compatible with the server's GHOSTSNP v1 format, including skipping unknown optional record tags.
