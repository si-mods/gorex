---
name: IOS-005
description: "Rex Go reaches every pane of a tab and keeps a last-viewed record on each device. Use when you change pane switching on iOS."
metadata:
  created: "2026-11-16"
  updated: "2026-12-02"
---

# IOS-005: Rex Go iOS: panes inside a tab, and a view record on each device

Status: phase 1 built (#639, #653, #665). Phases 2 and 3 not built.

This doc lets Rex Go on iOS reach every tiled pane of a tab while keeping a device-local "last viewed" record that never mutates shared desktop focus. It addresses #521 (cross-client split access without forcing desktop focus) alongside #518 (cross-host spaces, now [MOD-002](MOD-002-projects.md)) and #520 (tabs/pane names), modeled on `Rex Beta.app` 0.1.0 build 1987 (`6c4ecb4`, helper `rex 0.1.0-preview.19`, API rev 14; `Rex.dmg` build 1642 `a92aace` is 345 builds older, timed out under Gatekeeper/syspolicyd on read-only mount, and lacks an iOS binary) and the DevelopersIO 2026-10-31 public test of TestFlight `Rex Dev 0.1.0 (1577)` (<https://dev.classmethod.jp/en/articles/reona-superlogical-rex-beta-try/>).

## Problem

On desktop, `layout.Store` (`internal/layout/layout.go`) holds the full split tree (`Tab.Root`, `Vertical`, `Ratio`, `Tab.Focus`, `Tab.Zoom`, `Rev`), exposed via `session.view`'s `layer.layout` and `blocks[]` (`internal/rexapi/model.go`). Previously, Rex Go iOS read only `windows[].focused_block_id` (`ios/GoRex/Rex/SessionView.swift`), leaving other panes in a split tab unreachable. Calling `session.focus_block` to switch panes on iOS would overwrite shared `Tab.Focus` and yank desktop focus (breaking rule 5 of #521).

## Goal

- Expose all tiled panes of the current tab on iOS via a bottom pane bar, 4-direction two-finger swipe, and transient layout thumbnail, while keeping `SessionSheet` for the tab axis.
- Remember each tab's last-viewed pane independently per device in `UserDefaults`, without ever writing `Tab.Focus`, `Tab.Zoom`, `Root`, or `Ratio`.
- Reflect desktop layout changes (add, close, rename, ratio drag) live through `session_view_changed`, keeping local rotation, keyboard, and full-screen presentation out of the shared layout.

## Non-goals

- **Editable splits on iOS**: no divider dragging, closing, or renaming panes on iPhone (only creating a split via `session.new_split`).
- **Cross-host panes, browser/note panes, and floats/canvas**: deferred to phases 2–3 (`filterNode` in `internal/rexapi/model.go` drops `Host != ""`, and `/api/spaces` lacks tab/order/name).
- **Live desktop-to-desktop geometry follow**: `adoptions.go` syncs only names after adoption; live ratio mirroring needs a separate design.
- **Changing shared PTY input/size semantics**: concurrent typing interleaving and `own_block` size-locking remain as-is.

## Design

```text
Server session.view (layers[0].blocks + layer.layout)
      │  read-only; session_view_changed refreshes
      ▼
SessionView.Window.panes + PaneLayout (paneCells / paneNeighbor)
      │
      ├──► PaneBar (bottom icons + dots) ──┐
      ├──► Two-finger swipe (45° cone) ────┼──► selectPane(block) -> ViewedBlockStore (UserDefaults)
      └──► PaneMiniMap (4 s auto-fade) ────┘          │              + switchTo() + host.see()
                                                      ▼              (NO focus_block / zoom_block)
                                              TerminalSession (own_block take / disown_block)
```

### Separate device-local viewed block from server layout focus

| Concept | Owner | Role | Mutated by iOS pane switch? |
| --- | --- | --- | --- |
| **layout focus** | Server `layout.Tab.Focus` | Desktop keyboard focus, split/move/close anchor, `focused_block_id`, active window | Never |
| **viewed block** | Client `ViewedBlockStore` | Local UI cache of last pane viewed per `(machine, session, window)` | Yes (local only) |

- Rex's protocol has no per-client view focus (`ClientView` omits it; `session.attach`'s `focused` is size ownership, and macOS keeps `WorkspaceLastFocusedSessionStore` locally). `ViewedBlockStore` (`ios/GoRex/Rex/ViewedBlock.swift`) is a client cache, never a source of truth.
- Entries persist in `UserDefaults` under `viewedBlocks.v1` (never iCloud, so devices stay independent), keyed by `ViewedBlockKey(machine, session, window)` joined with a unit separator. `machine` is `Host.cacheKey` (`host:<UUID>`), stable even when `machine_id` is learned later (replacing removed `SpaceStore`/`spaceMachineKey`).
- When a window opens, resolution checks in order: (1) explicit navigation target (notification, Inbox, deep link), (2) `ViewedBlockStore` entry if still in `panes`, (3) `window.focused_block_id`, (4) `panes.first`. Invalid or closed entries are ignored and cleaned up lazily.

### Reuse `session.view` panes, layout geometry, names, and status with zero duplication

- Rename `SessionView.Window.tiled` to `panes` (`layers?.first?.blocks?.map(\.block_id) ?? []`) with no alias across `Host.swift`, `HostListView.swift`, and `Inbox.swift`. `internal/rexapi/model.go` always emits the tiled layer first, so no `Layer.kind` is added; canvas tabs have no pane list.
- Decode `PaneLayout` (`rect`, `block_id`, `split: {direction, ratio, before, after}`) read-only for thumbnail rendering and directional neighbor lookup (`paneCells` and `paneNeighbor` in `ios/GoRex/Rex/PaneGeometry.swift`), computing missing `rect` recursively from `direction` and `ratio` and skipping leaves not in `panes` so the thumbnail and bar always match.
- Extract `paneTitle(_ block:)` (`blocks[].label` filtering `"shell"` -> `host.blocks[block]?.title` -> program name; `"Terminal"` fallback on buttons, `window.label` on window rows) shared by `Host.title(_:)`, and reuse `host.status([block])` with `ProgramStatusMark` so no second resolver can drift.

### Switch panes along the pane axis without altering tabs or desktop layout

- **Tab axis** stays `SessionSheet` (no expanded pane rows) and the title pill gesture; each tab remembers its own viewed block. The title drops the `ProgramTiles` stack and keeps one icon for the current program plus `paneTitle` and tab name.
- **Pane bar (`PaneBar`)**: never occupies a dedicated horizontal band above `KeyBar`/`ComposerBar` (`paneInset = 0`), reclaiming 52 pt of vertical terminal height. Placement adapts by available width (`paneBarPlacement`):
  - **Wide screens (iPhone Duo unfolded, landscape iPhone, iPad in Composer Mode)**: sits **inline to the right** of `KeyBar` (beside its 440 pt centered strip) or `ComposerBar` (which reserves trailing width on wide screens) on the same bottom row; scrolls horizontally inside the capsule when many panes overflow.
  - **Narrow screens (portrait iPhone, folded Duo) or no bottom bar (iPad without Composer, hardware keyboard)**: floats as a **vertical trailing rail** along the right edge above the bottom bar (with `+` below the capsule); `TerminalHost`'s scroll-to-bottom button shifts left so they never overlap.
  - Shows one 21×16 `ProgramTile` button per pane with a light highlight on the current pane, overlaid state dot (yellow blocked, red error, blue done, small gray working), VoiceOver `paneTitle + state`, context menu to close, and a separate round `+` button outside the capsule. Dragging a single finger across the capsule scrubs between panes along the bar's axis with selection haptics without conflicting with terminal gestures. Hidden when `panes.count == 1`.
- **Two-finger swipe**: flicking up/down/left/right on the terminal switches to the nearest pane in a 45° cone via `PaneLayout` (content follows fingers; stops at edges, never crossing tabs). One-finger scroll/select/tap stays untouched, and the gesture yields to selected text, mouse-capturing TUIs (vim, Claude Code), or an in-progress switch.
- **Layout thumbnail (`PaneMiniMap`)**: non-interactive pass-through indicator popping up top-right below the ellipsis after a pane switch (not tab switch), highlighting the active pane in its tile color (0.25 s fade) and other panes gray, auto-fading after ~4 s.
- **Unified switch & split**: all pane entries call `selectPane(block)` -> `ViewedBlockStore.set` -> `switchTo` (sliding by `panes` index delta, fading if equal) -> `host.see(session:block:)` (marks done/error read on server), calling no layout RPC. `+`, toolbar Split Pane, and ⌘D share one `session.new_split` (`direction: horizontal, side: after, focus: false`) call and switch locally.

### Preserve existing shared PTY input and size-lock semantics

- Concurrent typing from iPhone and desktop interleaves into the same PTY (`(*session).input`, `internal/rexapi/input.go`) with no second PTY created.
- Opening a pane sends `own_block take` (`TerminalSession.swift`), locking PTY grid size to the phone (`(*Gateway).tookOwnership` in `internal/rexapi/owners.go`) so desktop content reflows until `disown_block` restores desktop size (`(*session).endSizeLockLocked`). Keyboard appearance does not resize (`keyboard(_:)` in `TerminalView.swift`); rotation calls `fit` + `resize`.

### Code

- `ios/GoRex/Rex/SessionView.swift` & `Host.swift`: rename `tiled` -> `panes`, add `PaneLayout`/`PaneSplit`, extract shared `paneTitle`.
- `ios/GoRex/Rex/ViewedBlock.swift`: `ViewedBlockKey` and `ViewedBlockStore` (`UserDefaults` `viewedBlocks.v1`).
- `ios/GoRex/Rex/PaneGeometry.swift`: UI-free `PaneCell`, `PaneRecord`, `paneCells`, `paneNeighbor`.
- `ios/GoRex/Views/PaneSwitcher.swift` & `TerminalScreen.swift`: `PaneMiniMap`, `PaneBar`, `selectPane`, 4-way two-finger swipe, KeyBar inset coordination. Go and web: unchanged.

## Failure modes

- **Viewed block closes on desktop**: stream ends with code 4000 (`onDrop` in `TerminalSession.swift`); view stays in the ended state instead of auto-switching so the user does not lose output context.
- **Viewed block moves to another window**: `SessionView.holds` tracks the new window, connection stays open, and bar/thumbnail update to the new group.
- **Desktop zooms another pane**: `Tab.Zoom` affects desktop only; iOS still views and switches across all panes in `panes`.
- **Stale cache entry or missing `rect`**: cache entries absent from `panes` fall back to `focused_block_id` -> `panes.first` and clean up; missing `rect` computes recursively from splits.
- **Small thumbnail cells or gesture conflict**: `PaneMiniMap` is display-only (no hit-test misses; `PaneBar` gives 44 pt targets), and two-finger swipe yields to text selection and mouse-capturing TUIs.

## Alternatives

- **Local `ViewedBlockStore` vs server `view_focus` or iCloud sync**: local `UserDefaults` chosen, because a server field creates a second focus with conflict/cleanup rules and iCloud breaks per-device independence.
- **Rename `tiled` -> `panes` vs keeping an alias**: rename chosen, because duplicate properties drift.
- **Shared `paneTitle`/`Host.status` vs pane-specific resolvers**: shared helpers chosen, because separate chains drift from window titles.
- **Two-axis UI (bar + minimap + swipe) vs fake window rows or separate pane list page**: two-axis UI chosen, because fake windows risk duplicate attaches and a third list repeats the bar and minimap.
- **Stay on `own_block take` vs read-only preview**: `own_block take` kept for phase 1, because skipping resize until first keystroke needs a separate UX decision.

## Tests

- **Unit (`ios/GoRexTests/PaneSwitcherTests.swift`)**: 3-level nested splits + floats + custom/default labels (`panes` order, `paneTitle`, `PaneLayout` rects, single-pane status); `ViewedBlockStore` fallback chain, persistence, cleanup; spy verifying `selectPane` makes zero layout RPCs.
- **E2E (Mac mini CuaDriver)**: 3-pane tab + 2-pane tab on desktop; verify minimap/bar match, switch via bar/swipe, switch tabs and relaunch app; verify desktop `layout.json` (`tabs[].focus`, `zoom`, `root`, `rev`) is unchanged; desktop add/close/rename/divider drag syncs to iOS; concurrent typing interleaves; rotation/keyboard do not mutate layout; vim/Claude Code selection and mouse capture do not trigger accidental switches.

## Phases

1. **Phase 1 (built, #639, #653, #665)**: `panes` rename, `PaneLayout`, `PaneMiniMap`, `PaneBar`, two-finger swipe, `ViewedBlockStore`, zero Go/protocol changes.
2. **Phase 2 (not built)**: floats and canvas support, richer pane-name presentation (e.g., long-press tooltip), further Rex Go polish.
3. **Phase 3 (not built, separate design)**: cross-host panes (extend `/api/spaces` with `remote_panes` vs `gorex.tab_panes`, with cross-server merge/expiry rules) and live desktop geometry follow.

## Open questions

1. **Size grab UX**: should iOS explain desktop reflow in help/UI, or add a read-only preview that delays `own_block take` until first keystroke?
2. **Concurrent typing**: should iOS show a hint when another client is actively sharing/typing in the same PTY?
3. **Closed pane behavior**: keep staying on the ended screen with an entry to sibling panes, or auto-switch?
4. **Floats in group panes**: should floating panes join the pane bar in phase 2? (Product decides.)
