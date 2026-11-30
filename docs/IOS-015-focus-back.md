---
name: IOS-015
description: "Rex Go remembers the panes, tabs and sessions the person viewed on this device, and a Back action returns to them without moving the shared focus. Use when you change pane navigation on iOS, the view record, or the Back button."
metadata:
  created: "2026-11-21"
  updated: "2026-11-30"
---

# IOS-015: Going back to the previous pane

Status: accepted. Not implemented.

This doc adds a device-local Back action to Rex Go that walks back through previously viewed panes, tabs, and sessions without moving shared desktop focus. It extends [IOS-005](IOS-005-pane-switching.md) and follows [DOC-001](DOC-001-design-docs.md).

## Problem

Rex Go shows one pane at a time across panes (pane switcher), tabs (session sheet), and sessions (session list). [IOS-005](IOS-005-pane-switching.md) remembers the last-viewed pane per tab, but there is no way back: jumping to another session to answer an agent forces hunting through lists to return, and a closed pane lands on the next pane instead of the one viewed before.

## Goal

- Provide a Back action that steps through previously viewed panes, tabs, and sessions across hosts on this device.
- Skip closed panes, tabs, or sessions automatically and never mutate shared server focus.
- Persist the walk across app restarts in `UserDefaults`.

## Non-goals

- **Shared server focus history**: `focus_history.reverse` ([MOD-007](MOD-007-focus-history.md)) moves shared desktop focus, which [IOS-005](IOS-005-pane-switching.md) forbids.
- **Cross-device history sync or visual app switcher**: each device keeps its own walk, exposed as a single Back button.
- **Pruning away-host places immediately**: entries for disconnected hosts stay in the list until the host returns or ages past the 32-entry cap.

## Design

```text
Open pane / tab / session -> push leaving place to ViewHistory (max 32, UserDefaults)
                                   │  (dedupe consecutive; sync newest -> IOS-005 record)
                                   ▼
Tap Back -> walk below current place -> skip current / closed / away-host places
                                   │
                                   ▼
                     Connect host if needed -> switch local view only
```

### Add a toolbar Back button that walks device-local places

- The terminal toolbar (and `PaneSwitcher`, if design review keeps it) gains a **Back** button, disabled when no reachable prior place remains and hidden/restored alongside the full-screen toolbar.
- Each tap moves to the previous place `(host ID, session ID, tab block ID, pane block ID)` on this device without sending any server focus command.
- Opening any pane, tab, or session records the place being left, skipping consecutive duplicates. When the current pane closes, the replacement pane is recorded so Back returns to the pane before the closed one.
- Stepping to a place on a disconnected host opens that host first using the standard connecting UI.

### Store a 32-entry walk in `UserDefaults` and skip invalid places

- `ViewHistory` keeps up to 32 places newest-first in `UserDefaults` beside [IOS-005](IOS-005-pane-switching.md)'s last-view record (never synced to iCloud or the server).
- The walk starts below the current place and skips any entry matching the current view, any entry whose host/session/tab/pane no longer exists or cannot be shown, and any entry whose host is away or whose session is not loaded (keeping away-host entries in storage for when the host reconnects).

### Code

- `ios/GoRex/Rex/ViewHistory.swift`: list storage, 32-entry cap, duplicate suppression, and walk logic.
- `ios/GoRex/Rex/Host.swift`: represent current host/view as a place and check whether a place still exists.
- `ios/GoRex/Views/TerminalScreen.swift` & `PaneSwitcher.swift`: Back button, disabled state, and optional pane-axis entry.
- [IOS-005](IOS-005-pane-switching.md) last-view record: read once to seed the list, then updated from the list's newest entry.

## Failure modes

- **Target pane, tab, or session closed**: skipped silently during the walk until a valid prior place is found (or Back disables if none left).
- **Target host away or session unloaded**: entry is skipped while unavailable but retained in the 32-entry list so it works once the host reconnects.
- **Corrupt `UserDefaults` record on upgrade**: unreadable data is dropped and the walk starts empty.

## Alternatives

- **Local `ViewHistory` vs `focus_history.reverse` ([MOD-007](MOD-007-focus-history.md))**: local walk chosen, because `focus_history.reverse` moves desktop focus.
- **Dedicated list vs SwiftUI navigation stack**: dedicated list chosen, because SwiftUI tracks screens, not in-screen pane switches.
- **Device-local `UserDefaults` vs server-side or ephemeral history**: `UserDefaults` chosen, because server history duplicates MOD-007 and leaks viewing activity, while ephemeral state loses the walk across relaunches.

## Migration

- Zero server or protocol changes. Existing [IOS-005](IOS-005-pane-switching.md) `UserDefaults` records seed the newest place of the list; unreadable records drop cleanly.

## Tests

- **Unit**: record 3 places and walk back; consecutive duplicate recorded once; removed pane/tab/session skipped; >32 entries evict oldest.
- **UI (simulator / Mac mini)**: open 3 panes, navigate across them, and step back with the Back button. Touches no item in [`invariants.md`](invariants.md).

## Phases

1. `ViewHistory` list, `UserDefaults` persistence, and walk logic.
2. Toolbar Back button, disabled state, and full-screen visibility.
3. Away-host handling and optional `PaneSwitcher` entry.
