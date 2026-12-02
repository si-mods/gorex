---
name: DSK-017
description: "Desktop replaces muted working dots with accent working dots, removes orange attention dots from tabs and pane headers in favor of tile bounce, and adds an Inbox mode matching iOS IOS-027. Use when you change desktop tab status indicators or desktop Inbox mode."
metadata:
  created: "2026-12-02"
  updated: "2026-12-02"
---

# DSK-017: Desktop status indicators and Inbox mode

Status: built.

## Problem

Three issues affect how GoRex Desktop surfaces program activity across tabs and hosts:

- The three-dot `working` indicator (`workingDots` in `statusdots.go`) draws in `k.textMuted` instead of the active theme's `k.accent`, making active work blend into inactive chrome.
- Session tabs, pane headers, and sidebar rows draw orange `k.attention` dots for bell attention (`attentionDot`) and for `blocked` and `done` records (`statusDot`), duplicating the program tile bounce (`blocked`, `error`, bell) and the blue corner dot (`done`). Saved tabs of inactive projects (`projects_sidebar.go`) do not bounce their program tile when `blocked` or `error`.
- Desktop has no persistent Inbox mode comparable to Rex Go's `StatusInbox` ([`IOS-027`](IOS-027-inbox-triage.md)). Users with many projects or hosts must scan every project group or open the command palette (`openNeedsPalette`) to triage waiting programs.

## Goal

- Draw `workingDots` in `k.accent` everywhere `statusDot` renders it.
- Remove orange `k.attention` dots from session tabs, pane headers, and regular sidebar rows, keeping `k.accent` working dots, `k.danger` error dots, `k.done` blue tile corner dots, and program tile bounce.
- Bounce the program tile for `blocked` and `error` states on both active tabs and saved (inactive-project) tabs.
- Add a desktop Inbox mode aligned with [`IOS-027`](IOS-027-inbox-triage.md): a badged toggle button in the sidebar (switching the sidebar list to Inbox) and in horizontal tab bar / hidden-sidebar title bars (opening an Inbox popover).

## Non-goals

- Inline approve/deny actions, snooze, or server-side triage state.
- Changes to the iOS app, web client, or `rex.ProgramStatus` wire protocol.
- Removing `k.attention` from non-tab chrome (remote host connection status, pairing banners, stream interruption toasts, or settings notices).

## Design

### Tab, pane, and sidebar indicators

- `statusDot` in `statusdots.go` draws only two trailing indicators on tabs, pane headers, and regular sidebar rows: `workingDots(c, k.accent)` when `s.State == "working"`, and a 7x7 `k.danger` dot when `s.State == "error"`.
- `blocked` and `done` draw no trailing orange dot on tabs, pane headers, or regular sidebar rows. `done` continues to show the rimless `k.done` blue corner dot on the program tile (`drawDoneDotOffset`). `blocked` and `error` bounce the program tile (`tileBounceAt(tileAttention, ...)`).
- Saved tabs of inactive projects in `projects_sidebar.go` (`workspaceTabs`) apply the same `tileBounceAt(tileAttention, ...)` transform when `s.State` is `"blocked"` or `"error"` and motion is enabled.
- `attentionDot` and `attentionPop` (bell orange dots on tabs and pane headers) are removed; bell attention still triggers `tileMotion` bounce on the tab's program tile and counts in `needsYou`.

### Desktop Inbox model

- `inbox.go` collects `inboxItem` records across all open windows (`st.apps`) and hidden workspaces (`st.workspaces` where `w.app == nil`) on this machine and all connected remote hosts.
- Only panes/sessions with a `ProgramStatus` in `["blocked", "error", "done", "working"]` (after `seenOf` filtering via `rex.MostUrgent`) appear in the Inbox.
- `inboxActionableStates` is `["blocked", "error", "done"]`. `inboxSummary` counts `attentionCount` (actionable items only; `working` does not increment the badge), `hasError`, and `workingCount`.
- `inboxBadgeText(count)` returns `""` for `0`, `"99+"` for `> 99`, and the decimal count otherwise.
- `inboxSections(items)` splits items into `attention` (non-empty groups for `blocked`, `error`, `done` in that order, newest `Updated` first within each group) and `working` (newest `Updated` first).

### Desktop Inbox entry and presentation

- **Sidebar mode** (`left` or `right` tab placement, sidebar visible): an Inbox icon button (`assets/icons/inbox.svg`) sits in the sidebar footer beside Settings and New Project, showing a capsule count badge when `attentionCount > 0` (`k.danger` with white text when `hasError`, else `k.attention` with dark ink). Toggling it sets `a.inboxMode` and swaps the sidebar's scrollable list between `projectsList` and `inboxList`.
- **Horizontal tab bar or hidden sidebar** (`above`, `below`, or `prefs.SidebarHidden`): the same badged Inbox button appears beside `titleButtons` and opens an Inbox popover (`popoverBase` with `glassPanel`, `popoverShadow`, `radiusXL`, 340 DIP wide) rendering the same `inboxList`.
- **Hierarchy inside `inboxList`**:
  - Top header with "Needs You" title and a count pill when `attentionCount > 0`.
  - When no actionable items, no working items, and no away hosts exist: a centered "Nothing needs you" empty state with `circle-check`.
  - When `attention` is empty and `working` is non-empty: a compact "Nothing needs you" banner card above the `working` section.
  - Actionable groups (`blocked`, `error`, `done`) render first with a semantic 8x8 dot (`k.attention`, `k.danger`, `k.done`), section title, item count, and collapse chevron (`a.inboxCollapsed`). `blocked` and `error` rows carry a 35% opacity semantic border.
  - Each row shows the program tile (with bounce or done dot), heading, optional detail line, relative timestamp (plus host name when multiple hosts exist), and trailing semantic status mark (`workingDots(c, k.accent)` for `working`, colored dot for actionable states).
  - Clicking a row focuses the target pane via `a.focusNeedy(item.target)` (switching workspace/window/tab/pane and marking seen) and closes the popover if open.
  - Below a subtle divider, the `working` section renders with quieter typography.
  - Disconnected or connecting remote hosts (`a.awayHosts()`) appear at the bottom so the user knows their panes are not covered.

## Alternatives

- **Keep orange dot for `blocked` on tabs**: rejected because the bouncing program tile already signals `blocked`, and the user requested removing all orange dots from session tabs and pane headers.
- **Inbox only in the command palette**: rejected because the command palette is transient and has no persistent badge or collapsible sections.

## Tests

- Unit tests in `inbox_test.go` cover `inboxSummary`, `inboxBadgeText` (`0`, normal, `99+`), `inboxSections` ordering and newest-first sorting, and `inboxItems` collection across active and hidden workspaces.
- Headless UI tests (`ui.NewTester`) verify: `workingDots` draws with `k.accent`, `tabEnd` and `activityBadge` draw no orange dot for bell/`blocked`/`done` while keeping red dot for `error` and tile bounce for `blocked`, sidebar Inbox toggle switches the list and renders the badge, and clicking an Inbox row focuses the target pane.
- Update `animation_test.go` to remove `TestAttentionPops` and keep `TestWorkingDotsAnimate` and `TestTileBounce`.
- `go run ./tools/verify` passes.
