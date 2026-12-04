---
name: DSK-019
description: "The desktop app's Developer Mode: a switch in Settings that shows a floating panel with the app's memory, each tab's memory (the session server's copy and the program's processes) and each host's latency. Use when you change the panel, the stats request or the process memory readers."
metadata:
  created: "2026-12-03"
  updated: "2026-12-04"
---

# DSK-019: Developer Mode on the desktop

Status: proposal.

This doc adds Developer Mode to the desktop app, after the iOS app's Developer Mode (`DeveloperModeOverlay`, Settings › Developer). It adds one request to the session server's protocol, `stats`, behind a capability.

## Problem

- The desktop app has no view of what a tab costs. A tab's memory sits in three places: the app's copy of each pane (the terminal and any web view), the session server's copy of each session (`session.vt`, up to about 8 MiB of scrollback and 8 MiB of Kitty graphics, [`REF-006`](REF-006-session-server.md)), and the processes of the program in the session, such as an agent and the processes it starts.
- The app cannot read the server's copy or the program's processes: they live in another process, and for a remote host on another machine. No request of the protocol (`internal/rex/proto.go`) reports them.
- The app measures each host's connect time and ping (`hostConn.connectMs`, `pingMs` in `hosts.go`), but shows them only in Settings › Remote Hosts. There is no measure of the delay between a key and the program's answer.
- Without numbers, work on memory under pressure has nothing to measure against.

## Goal

- Settings has a Developer group with a Developer Mode switch, off by default.
- With the switch on, each window shows a floating panel. Collapsed, it shows the app's memory and the slowest host's ping. Expanded, it shows the app's memory, each tab's memory in its two parts, each host's connect time, ping and path, and each pane's input latency.
- The expanded panel copies a plain-text report of what it shows.
- With the switch off, the app samples nothing and sends no `stats` request.

## Non-goals

- Freeing memory under pressure. A later doc decides what to drop; this one gives it the numbers.
- The iOS app and the web client. They keep their own Developer Mode. The Rex API gateway (`internal/rexapi`) does not expose `stats`.
- History, charts or export to a file. The panel shows the current values; the report is a copy to the clipboard.
- CPU, disk and GPU memory.
- The same panel on iOS. iOS's Developer Mode keeps its connection bar only, because a phone shows one host's terminal at a time and its memory is the app's own. This divergence is decided; a later iOS doc can read `stats` through the gateway.

## Design

```text
panel (each window) ──every 2 s──► app: own process + each pane's copy
        │
        └──every 2 s──► each host's rex.Client ──"stats"──► session server
                                                             ├─ session.vt bytes
                                                             └─ program's process tree
```

### Turn it on in Settings, off by default

- `settings.DeveloperMode` is a new key, `developer.mode`, in `settings.json`. It is absent unless the user sets it, and absent means off. Builds before it ignore the key.
- Settings › About gets a Developer group with the switch and one line of help, as iOS's Settings › Developer has. A section of its own in the Settings sidebar waits until it has more than one switch.
- The switch applies at once in every window, through the settings watch (`settingswatch.go`).

### Show a collapsed pill, expand it to a card

- The pill floats at the top of the window's pane area, over the panes, like the iOS pill. It shows the app's memory and the slowest connected host's ping, such as `GoRex 412 MB · ping 38 ms`.
- A click expands the pill to a card, which takes the keyboard. A click on its close button, or Escape, collapses it and gives the keyboard back to the active pane.
- The card has three groups: Tabs, Hosts and Panes. Tabs lists every tab of the window, the shown ones and the parked ones. A row shows the tab's name and its total, and expands to its two parts. Hosts lists this computer first, by the sidebar's name for it, then each connected remote host.
- The card has a Copy button. It copies the report: the app's version, the time, and every row of the card, in English, not localized, for whoever reads a bug report.
- The look follows `DESIGN.md`: the pill and the card are `frostPanel`s, like other floating surfaces, with the theme's tokens. They add no colors of their own.

### Sample only while the switch is on

- While the pill is collapsed, the app samples every 5 s. While the card is expanded, it samples every 2 s and pings each connected host every 5 s, as iOS does.
- Each sample is one `stats` request to each connected host, for the sessions of the window's tabs on that host. Requests to hosts run in parallel, each with a 2 s timeout.
- A sample never runs on the UI thread. The panel reads the last sample.

### Count a tab's memory in two parts, and the app's as a whole

| Part | What it counts | Who reads it |
| --- | --- | --- |
| Session | `session.vt`'s scrollback and screen bytes, and the bytes of its Kitty graphics replay | The server |
| Program | The resident memory of the session's foreground job: on Unix every process of the terminal's foreground process group and all processes under them, on Windows the foreground process and its tree. For a session started with a command, the command's process and its tree. | The server |

- A tab's total is the sum of its panes' parts. A part that is unknown makes the total show `≥` before the number: a host without `session.stats`, or a program the server cannot read.
- A shell at its prompt has no program. Its Program shows none, and it adds nothing unknown to the total. The app tells it from its own session list (`SessionInfo.Idle`, and `Command` for a session started with a command), because the `stats` answer omits `program` in both cases.
- A web or extension pane adds no part, as the app's per-pane memory is not shown.
- The app's own process shows its resident memory and its Go heap (`runtime/metrics`). This line holds every pane's terminal and web view. The panel does not split it by tab: MyGo's terminal does not expose its scrollback size, and WebKit runs pages in other processes.
- Resident memory comes from the system: `VmRSS` in `/proc/<pid>/status` on Linux, `pti_resident_size` of `proc_pidinfo` (`PROC_PIDTASKINFO`) on macOS, and `WorkingSetSize` of `GetProcessMemoryInfo` on Windows.
- The sum of a process tree counts shared pages more than once. The panel says "resident" and does not claim more.

### Ask the server with "stats", behind a capability

- A server that answers `stats` says the capability `session.stats` in its hello. The app sends `stats` only to a server that says it; another host's rows show `—` for Session and Program.
- The request is `{"op":"stats","stats":{"sessions":[...]}}`; no ids means all sessions, and an id the server does not have is left out. The answer is `{"sessions":[...]}`, one entry per session: its `id`, `scrollbackBytes`, `graphicsBytes`, and `program` with the foreground `pid`, its `rss`, the tree's `treeRss`, `processes` count and `truncated`.
- `program` is absent when the shell is at its prompt, the session ended, or the server cannot read the process. A session whose command is a shell reports that shell as its program.
- The emulator tells no size of its scrollback, so `scrollbackBytes` is an estimate: the bytes the program printed, up to the 8 MiB cap, plus 8 bytes a cell of the screen. A clear of the scrollback does not lower it. `graphicsBytes` is the Kitty graphics kept for replay.
- A remote host answers `stats` too (`remoteAllowed` in `internal/rex/remote.go`).
- The server reads the session's bytes under the session's lock and the processes outside it, so a slow read pauses no client.
- `stats` runs beside the connection's read loop, as `dir.list` does, with 2 slots. With no free slot, the server refuses at once, and the panel keeps its last values.
- The walk of a process tree stops at 256 processes and sets `truncated`. A process that ended during the walk is skipped.
- `ProtocolVersion` stays 3: the request only adds, as `dir.list` did.

### Measure input latency in the app

- A pane's input latency is the time from the app writing a key press to the pane's next output from the session.
- A key counts only when the pane printed nothing in the 100 ms before it, so a spinner or streaming output is not taken as an answer. One output answers only the first waiting key.
- The app keeps the last 20 samples of each pane, and the panel shows the last and the median. A sample older than 5 s without output is dropped: not every key has an answer.
- Only while Developer Mode is on does the pane stamp its writes.

### Code

- `settings.go`, `settingsview.go`: the key and the switch.
- `devmode.go` (new): the sampler, the pill, the card and the report. `devlatency.go` (new): the input latency samples; `panestream.go` stamps them.
- `debug.go`: the `devmode open|close|rows|demo` verb of the `GOREX_DEBUG` hook, for tests and screenshots with made-up data.
- `internal/procmem` (new): resident memory of a process and of a process tree, one file for each OS. The server and the app both use it, and the ports scan (`portPIDs` in `internal/rex/ports.go`) now lists a terminal's processes through it instead of three copies of its own.
- `internal/rex/proto.go`, `stats.go`, `server_ops.go`, `client.go`: `CapabilitySessionStats`, the `stats` request (`doStats`), its answer types, and `Client.Stats`, which returns `ErrNoStats` without asking a server that did not say the capability.
- `locales/*.json`: the strings of the switch and the panel.

## Failure modes

- **Old server, local or remote**: it does not say `session.stats`. The app does not ask, and Session and Program show `—`. The rest of the panel works.
- **Host offline or slow**: the request times out after 2 s. The host's rows keep their last values, dimmed, with the age of the sample.
- **Process of another user, or access denied**: the server cannot read it. Program shows `—` for that session.
- **Many sessions**: one request per host per sample, not one per session. The process walk is capped at 256 processes per session, and a request names at most 1024 distinct sessions.
- **Pipeline whose first process ended**: the server counts the processes of the group that are left. With none left, `program` is absent.
- **Switch off while a sample runs**: the sample's result is dropped, and no new one starts.

## Alternatives

- **The app's memory per pane**: not shown, because MyGo's terminal keeps its scrollback size internal and reading its text copies the whole scrollback under a lock. A MyGo change that exposes the size, merged on `si-mods/mygo` first, can add the part later.

- **New request behind a capability (chosen)**: `stats` only adds, and an old server is never asked, because the capability gates it.
- **Memory fields in the session list event**: rejected, because every client, iOS and web too, would receive them on each event, also with Developer Mode off.
- **Desktop side only**: rejected, because the server's copy and the program's processes are most of a tab's memory, and a remote host's processes are on another machine.
- **Read local processes from the app by the foreground pid**: rejected, because it would be a second way for the local host only, and remote hosts would still need the request.

## Security

- `stats` runs on the control connection that already lets its client type into every session. It reveals memory sizes of those sessions' processes, nothing a client of that connection could not already read with a shell.
- The report holds no host addresses or user paths: hosts appear by their alias, tabs by their name.

## Migration

- `settings.json`: a new key with a default. Old builds ignore it.
- Protocol: a new request behind a new capability, within version 3. An old app never sends it; a new app does not send it to an old server.

## Tests

- `internal/procmem`: the resident memory of the test's own process is above 0, and a tree with a child process counts 2 processes.
- `internal/rex`: `stats` on a session running `sleep` returns the session's bytes and a program with a pid and `rss` above 0; a session at its prompt returns no program; the hello says `session.stats`.
- Old server: a client of a server without `session.stats` does not send `stats`, and the panel shows `—` (unit test with a fake hello).
- Panel: `ui.NewTester` shows no pill with the switch off, the pill with it on, and the card's three groups after a click; an idle shell adds no `≥`, an unreadable program does; this computer is listed under Hosts. A screenshot with made-up data through the `GOREX_DEBUG` hook's `devmode demo`.
- Input latency: the median of known samples, and a sample dropped after 5 s.

## Phases

1. Developer Mode, `stats` and the panel: this PR.

## Open questions

1. Resident memory or footprint on macOS: Activity Monitor shows `phys_footprint` (`proc_pid_rusage`), not resident memory. The panel uses resident memory on every OS for now. The owner decides after comparing both on a Mac.
2. The app's memory per pane: it needs MyGo's terminal to expose its scrollback size, and a way to attribute WebKit's processes to a pane. The owner decides whether a later PR adds them.
