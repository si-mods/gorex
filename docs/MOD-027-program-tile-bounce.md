---
name: MOD-027
description: "Program tiles bounce identically across Desktop, iPhone, and iPad when a session finishes unseen (done) or needs attention (blocked, error, or bell). Use when changing program tile bounce motion, tile status rendering, or adding a new tab or session list surface on any platform."
metadata:
  created: "2026-12-05"
  updated: "2026-12-05"
---

# MOD-027: Cross-platform program tile bounce

Status: built.

Every GoRex client shows a session or tab's program as a rounded `ProgramTile`. When a background task finishes unseen or needs the user's attention, that tile bounces like a macOS Dock icon. This doc locks the state-to-motion mapping, timings, and required surfaces across Desktop, iPhone, and iPad so platforms never drift apart.

## Problem

- PR `#594` introduced Dock-style bouncing on iOS for both `done` (2.4 s celebratory double-hop) and `blocked`/`error` (1.6 s energetic double-hop).
- PR `#898` brought the same motion to Desktop, then PR `#1046` disabled `done` bouncing on Desktop only, leaving Desktop and iPhone inconsistent.
- The iPad vertical sidebar (`IPadSidebar.swift`) rendered `ProgramTile` directly in both expanded rows and the compact icon rail without `.tileBounce(state:)`, so neither `done` nor `blocked`/`error` bounced on iPad outside the Inbox panel.

## Decision

1. **One state-to-motion rule on every platform.** Every client maps the most urgent unseen state of a tab or session to the same motion:

| State | Motion | Cycle | Corner / trailing mark |
| --- | --- | --- | --- |
| `blocked`, `error`, or desktop bell/unseen-end | `attention` (energetic double-hop) | 1.6 s | Attention / error status dot (trailing or rail badge) |
| `done` (unseen) | `done` (celebratory double-hop) | 2.4 s | Blue `done` corner dot on the tile |
| `working` | `none` (still) | — | Progress ring or animated `WorkingDots` |
| `idle` or `nil` | `none` (still) | — | None |

2. **Shared keyframe timings.** All platforms use the same double-hop rhythm with squash and stretch anchored at the bottom center of the tile. Desktop scales the vertical lift by `2/3` to match its smaller `21×16` tile against iOS's `1.5×` list tile:

| Track | `attention` (1.6 s cycle) | `done` (2.4 s cycle) |
| --- | --- | --- |
| Vertical lift (`offsetY` / `dy`) | `0 → -6.5 pt` (`-4.333` desktop) at 160 ms → `0` at 300 ms → `-2.6 pt` (`-1.733` desktop) at 420 ms → `0` at 540 ms, rest to 1600 ms | `0 → -5.0 pt` (`-3.333` desktop) at 160 ms → `0` at 300 ms → `-2.0 pt` (`-1.333` desktop) at 410 ms → `0` at 520 ms, rest to 2400 ms |
| Horizontal scale (`scaleX`) | `1.0 → 0.96` (60 ms) → `1.0` (160 ms) → `1.05` (300 ms) → `1.0` (420 ms) → `1.02` (540 ms) → `1.0` (620 ms), rest to 1600 ms | `1.0 → 0.97` (60 ms) → `1.0` (160 ms) → `1.04` (300 ms) → `1.0` (410 ms) → `1.0` (520 ms), rest to 2400 ms |
| Vertical scale (`scaleY`) | `1.0 → 1.05` (60 ms) → `1.0` (160 ms) → `0.94` (300 ms) → `1.0` (420 ms) → `0.97` (540 ms) → `1.0` (620 ms), rest to 1600 ms | `1.0 → 1.04` (60 ms) → `1.0` (160 ms) → `0.95` (300 ms) → `1.0` (410 ms) → `1.0` (520 ms), rest to 2400 ms |

3. **Required surfaces.** Every list or strip that represents a switchable session/tab with a `ProgramTile` must apply this bounce:
- **Desktop**: top tab bar (`tabs.go`), project and legacy sidebars including saved/collapsed tabs (`projects_sidebar.go`, `sidebar.go`), and Inbox rows (`inbox.go`).
- **iPhone**: host/project session rows and `SessionSheet` via `ProgramTiles` (`ProgramTile.swift`, `HostListView.swift`), and Inbox rows (`StatusInbox.swift`).
- **iPad**: expanded vertical sidebar rows (`IPadSidebar.swift` `verticalTabRow`), compact 64 pt icon rail buttons (`IPadSidebar.swift` `railItemButton`), and sidebar Inbox rows (`StatusInbox.swift`).
- **Excluded surfaces**: static program pickers, quick-launcher menus, share sheets, widgets/Live Activities, and the active terminal title pill (which represents the already-focused pane and is already seen).

4. **Pause and accessibility rules.**
- When Reduce Motion is enabled (or Desktop animation style is `Off`), tiles stay still while keeping their static `done` corner dot and status marks.
- When the app is inactive/backgrounded (iOS `scenePhase != .active`) or the window is hidden (Desktop `WindowHidden()`), the bounce pauses. On Desktop, an unfocused but visible window keeps bouncing so background completions and prompts stay visible across windows, matching macOS Dock icons.
- Once the user views the finished pane (`see`), `done` and `error` records are marked seen and the bounce stops immediately.

## Invariants

- No platform or tab/session list surface may omit `done` or `attention` tile bouncing.
- A single-platform PR must never alter the state-to-motion table above; any future change to which states bounce or their timings must update this doc and Desktop, iPhone, and iPad in the same PR.
- Every new tab list, sidebar, rail, or inbox surface on any platform must wire the shared bounce helper (`tileMotionForState` / `tileBounceAt` on Desktop, `.tileBounce(state:)` on iOS) rather than drawing a static `ProgramTile`.

## Implementation

- Desktop: `tabs.go` (`tileMotion`, `tileMotionForState`, `tileBounces`, `tileBounceAt`, `tiles`), `projects_sidebar.go` (saved tabs), `inbox.go` (Inbox rows), `animation_test.go` (`TestTileBounce`).
- iOS / iPad: `ios/GoRex/Views/ProgramTile.swift` (`TileMotion`, `TileBounceModifier`, `ProgramTiles`), `ios/GoRex/Views/IPadSidebar.swift` (`verticalTabRow`, `railItemButton`), `ios/GoRex/Views/StatusInbox.swift`, `ios/GoRexTests/ListMotionTests.swift`.
