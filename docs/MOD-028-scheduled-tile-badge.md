---
name: MOD-028
description: "Sessions with an active scheduled or looping task (set via `gorex label schedule=<val>`) display a circular loop badge at the top-right corner of their ProgramTile across Desktop, iPhone, and iPad, replacing the unseen done dot. Use when changing session label sync, scheduled/loop tile badges, or agent cron hooks."
metadata:
  created: "2026-12-06"
  updated: "2026-12-06"
---

# MOD-028: Scheduled task badge on program tiles

Status: built.

Agents such as Antigravity (`schedule` cron/timers) and Claude Code (`/loop` via `CronCreate` / `CronDelete`) can keep recurring tasks armed inside an otherwise idle terminal session. This doc defines how any agent or script marks a session as scheduled using existing GoRex session labels — without extending OSC 7501 — and how Desktop, iPhone, and iPad render the badge on the program tile.

## Problem

- Between scheduled runs, an agent reports `idle` (or `done`) over OSC 7501, so a tab with an active cron or loop looks identical to an ordinary idle tab.
- Extending OSC 7501 requires upstream terminal and agent changes; rewriting the tab title with `gorex rename` pollutes user-chosen titles and fights auto-titling.

## Decision

1. **Reuse `gorex label` (no OSC 7501 change).** Any agent hook or user script marks a session as having an active scheduled/loop task by setting the `schedule` session label (`rex.SessionInfo.Labels["schedule"]`):
- Arm: `gorex label -s "$GOREX_SESSION" schedule=1` (any non-empty value counts as scheduled).
- Clear: `gorex label -s "$GOREX_SESSION" schedule=` (empty value deletes the key).
- Because `session.label` already persists on the session server and notifies `"sessions"` subscribers (`internal/rex/server_ops.go`), Desktop receives the update immediately via `SessionInfo.Labels`.

2. **Forward `scheduled` to Rex API and iOS.**
- `internal/rexapi/seen.go` (`statusPayload`) includes `"scheduled": true` alongside `records`, `seen_at`, and `agentActor` whenever `info.Labels["schedule"] != ""`, and omits it otherwise.
- `internal/rexapi/events_blocks.go` (`statusSignature`) includes the scheduled boolean so `watchBlocks` emits `program_status_changed` as soon as `gorex label` toggles `schedule`.
- `ios/GoRex/Rex/Host.swift` stores `scheduled: Bool` on `Host.Block` (updated from both `program_status` and `program_status_changed`) and exposes `host.isScheduled(_ blocks: [String]) -> Bool`.

3. **Top-right corner badge that replaces the `done` dot.**
- Across Desktop (top tabs, sidebars, saved tabs, Inbox), iPhone (`ProgramTiles`, `StatusInbox`), and iPad (expanded sidebar `verticalTabRow`, compact 64 pt icon rail `railItemButton`, `StatusInbox`), a scheduled session displays a circular loop badge (`repeat` glyph inside a tinted circle with a cutout rim) at the **top-right (`.topTrailing`) corner** of its `ProgramTile`.
- **Priority**: the scheduled loop badge has higher corner priority than the unseen `done` blue dot — when a scheduled session is also `done`, the loop badge **replaces** the blue dot at the top-right corner while the tile still performs its `done` bounce (`MOD-027`).
- On Desktop, if both `agent` (`sparkles`) and `schedule` are active on the same tile, `agent` keeps the corner while active; otherwise `schedule` owns the top-right corner and suppresses the `done` dot.
- On the iPad compact icon rail (`railItemButton`), urgent `blocked` / `error` status dots keep top priority so errors are never hidden; `schedule` takes priority over `done`, `working`, and `agent` dots.

4. **Agent hook integration.**
- **Claude Code**: `PostToolUse` hook matching `CronCreate` / `CronDelete` calls `gorex label -s "$GOREX_SESSION" schedule=1` or `schedule=`.
- **Antigravity (`agy`)**: `PostToolUse` hook matching `schedule` / `manage_task` (or skill convention) calls the same `gorex label` command.

## Invariants

- Toggling `schedule` via `gorex label` updates Desktop, iPhone, and iPad without restarting the session or emitting OSC 7501.
- A scheduled tile never stacks both the loop badge and the `done` blue dot on top of each other: the loop badge replaces the `done` dot while preserving `done` bounce motion (`MOD-027`).
- `block_creator.list` schema is untouched (staying within the 64 KiB client read limit).

## Implementation

- Wire & Rex API: `internal/rexapi/seen.go` (`isScheduled`, `statusPayload`), `internal/rexapi/events_blocks.go` (`statusSignature`), `internal/rexapi/seen_test.go`.
- Desktop: `assets/icons/repeat.svg`, `tabs.go` (`tabScheduled`, `drawScheduleTileMark`, `tiles`), `projects_sidebar.go` (saved tabs), `inbox.go` (Inbox rows), `tokens_test.go`, `DESIGN.md`.
- iOS / iPad: `ios/GoRex/Rex/Host.swift` (`Block.scheduled`, `isScheduled`), `ios/GoRex/Views/ProgramTile.swift` (`ScheduleTileBadge`, `ProgramTiles`), `ios/GoRex/Views/HostListView.swift`, `ios/GoRex/Views/SessionSheet.swift`, `ios/GoRex/Views/StatusInbox.swift`, `ios/GoRex/Views/IPadSidebar.swift`, `ios/GoRex/Rex/IPadSidebarModel.swift`.
