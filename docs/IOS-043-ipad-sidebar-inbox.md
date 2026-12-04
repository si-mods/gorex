---
name: IOS-043
description: "Dense, borderless two-tier Inbox layout for the iPad vertical sidebar so session titles, status messages, host/project context, and active selection remain readable at 216–252 pt width. Use when changing the iPad sidebar Inbox view or StatusInbox sidebar style."
metadata:
  created: "2026-12-04"
  updated: "2026-12-04"
---

# IOS-043: iPad sidebar Inbox redesign

Status: building.

## Problem

On regular-width iPad windows, `IPadVerticalSidebar` embeds `StatusInbox` directly inside its 252 pt (or 216 pt on compact-wide screens) expanded sidebar. `StatusInbox` renders `StatusRow` using the phone's full-width card layout:

- Each row is a 64–70 pt tall pill card (`cornerRadius: 28`) with 32 pt horizontal padding, a 44 × 44 pt scaled program tile, and a trailing `chevron.right` push disclosure indicator — consuming ~114 pt before any text renders.
- When `detail` is empty (the common case for `working` sessions), `StatusRow` places the heading and the `host · ago` metadata side by side on a single horizontal line inside the remaining ~82–118 pt, crushing both title and host name to 3–4 characters (`π · ...`, `PC0...`, `Aqa...`, `Macb...`).
- The row omits project/session context when `detail` is empty and has no selected highlight matching the active detail pane.
- The bulky gray pill cards clash visually with `IPadVerticalSidebar`'s flat, borderless Safari-style vertical tabs (`IOS-040`).

## Goal

- Give `StatusInbox` a dedicated `.sidebar` style used by `IPadVerticalSidebar` while keeping the existing `.card` style unchanged on iPhone and compact sheets.
- Reclaim horizontal width for readable titles (~160–185 pt instead of ~55 pt) by removing the outer pill card padding, oversized 44 pt tile, and phone `chevron.right`, matching `verticalTabRow`'s 22 × 17 pt `ProgramTile` and `IPadSidebarMetrics.rowInnerPadding` (8 pt) vertical rail.
- Stack heading, optional detail message, and host/project/time metadata on separate lines so title and host name never compete horizontally.
- Include the session's project label (when present and distinct from the heading/detail) alongside the host name on the metadata line for clearer context.
- Highlight the currently open tab in Liquid Glass (`.glassEffect(.regular, in: RoundedRectangle(cornerRadius: 14, style: .continuous))`) matching `IPadVerticalSidebar`.
- Align the iPad sidebar Inbox hierarchy with Desktop's flat two-tier layout (`DSK-017`): a flat actionable queue (`blocked`, `error`, `done` in urgency order) at the top, followed by collapsible `Working` and `Offline Hosts` shelves separated by quiet hairline headers.

## Non-goals

- Changing iPhone or compact-width `StatusInbox` cards (`Style.card` stays identical).
- Changing `IPadVerticalSidebar` `.rail` (64 pt icon rail) or `InboxToolbarButton` badge logic.
- Adding inline approve/deny actions or changing `Inbox.sections(_:)` / `Host.see(session:block:)` semantics.

## Design

### Structured sidebar row content (`Inbox.swift`)

- Add an optional `project: String? = nil` field to `InboxItem`, populated in `Host.inbox(matching:)` from `session.label` when `session.project != nil` and `session.label` is non-empty.
- Add `InboxItem.SidebarContent` and `InboxItem.sidebarContent(title:hostName:multiHost:now:locale:)`, a pure helper producing four non-overlapping slots:
  - `heading`: `heading(title:)` (Line 1, full width beside the 22 pt tile and compact trailing indicator).
  - `detail`: `detail(title:)` if non-empty (Line 2, up to 2 lines for actionable items or 1 line for working items).
  - `context`: `hostName` (when `multiHost`) and/or `project` (when distinct from `heading` and `detail`), joined with `" · "`.
  - `ago`: relative age from `Inbox.ago(_:now:locale:)`.

### Sidebar Inbox hierarchy (`StatusInbox.swift`)

`StatusInbox` adds `var style: Style = .card` and `var current: TerminalTarget? = nil`. When `style == .sidebar`:

1. **Caught-up state** (no actionable items, working items exist, empty query): a compact, borderless single-line row (`checkmark.circle.fill` + "Nothing needs you") aligned on `sectionHeaderInset` (`8 pt`), replacing the bulky pill banner.
2. **Actionable queue**: flattens `sections.attention` (`blocked`, `error`, `done`, newest first within each tier) into one scannable list at the top. Each row uses `SidebarStatusRow`:
   - **Line 1**: `22 × 17 pt` `ProgramTile` (bouncing on `blocked`/`error`, blue corner dot on `done`, `AgentTileBadge` when active), full-width heading (`.subheadline`, `.semibold` when selected else `.medium`), and a compact trailing status slot (`Waiting` in `Color.attention` for `blocked`, `Failed` in `.red` for `error`, or `ago` for `done`).
   - **Line 2** (indented 30 pt under the heading): `detail` if present (`.caption`, `.secondary`, up to 2 lines); if `detail` is nil, `context` on the left and trailing `ago` (`.fixedSize()`, never truncated) when `ago` is not already on Line 1.
   - **Line 3** (only when `detail` is present and `context` or unshown `ago` exists): `context` on the left and trailing `ago` in `.caption2` `.tertiary`, indented 30 pt.
   - **Row chrome**: `RoundedRectangle(cornerRadius: 14, style: .continuous)` with `8 pt` horizontal padding and `8 pt` vertical padding. Selected rows get `.glassEffect(.regular, in: shape)`; unselected `blocked`/`error` rows get a subtle 8% semantic tint and 1 pt 28% stroke; unselected `done`/`working` rows stay borderless with `.hoverEffect(.highlight)`.
3. **Working shelf**: collapsible shelf with a quiet header (`Working`, hairline rule, monospaced count, rotating `chevron.right`) holding receded `SidebarStatusRow` items with `ProgramStatusMark` (`working` dots / progress) on Line 1 trailing.
4. **Offline Hosts shelf**: collapsible shelf at the bottom (`Offline Hosts`, hairline rule, count, chevron) listing disconnected or connecting hosts as compact `.caption` rows.

### iPad sidebar integration (`IPadSidebar.swift`)

`IPadVerticalSidebar` passes `style: .sidebar` and `current: current` to `StatusInbox`, keeping the `10 pt` outer inset and `8 pt` inner rail identical to the vertical tab list.

## Tests

- Unit tests in `ios/GoRexTests/InboxTests.swift` verify `InboxItem.sidebarContent(...)` across single-host and multi-host scenarios, deduplication of `project` against `heading` and `detail`, and `Host.inbox` populating `project` for project sessions vs loose sessions.
- Visual verification on iPad Pro Simulator (dark and light modes) with actionable, working, selected, multi-host, and offline host rows.
- `ios/scripts/test-notes check` and `go run ./tools/verify` pass.
