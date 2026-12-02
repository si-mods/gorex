---
name: IOS-040
description: "iPadOS 26 Safari-style three-state vertical sidebar (expanded, compact icon rail, hidden) for Rex Go on iPad in regular width. Use when changing the iPad sidebar shell, rail items, or sidebar collapse behavior."
metadata:
  created: "2026-12-03"
  updated: "2026-12-03"
---

# IOS-040: iPad vertical sidebar

Status: accepted. Not implemented.

This doc replaces stock `NavigationSplitView` on regular-width iPad windows with a Safari-style vertical sidebar that switches cleanly between an expanded tab list, a compact icon rail, and a hidden full-screen state. iPhone and compact iPad Split View windows keep the existing `NavigationStack` flow unchanged.

## Problem

In `ios/GoRex/Views/HostListView.swift`, regular-width windows render `NavigationSplitView` with the phone's card-based list as the sidebar. That layout has only two states: an open ~320 pt card column that consumes a large share of terminal width, or a completely hidden sidebar that removes one-tap tab switching and ambient visibility into running agents (`working`, `blocked`, `error`, `done`).

## Goal

- Give iPad regular-width windows a three-state vertical sidebar modeled after iPadOS 26 Safari Vertical Tabs: expanded (252 pt), compact icon rail (64 pt), and hidden (0 pt).
- Keep one-tap tab switching and live program status marks visible in the 64 pt icon rail while reclaiming ~190–250 pt of horizontal room for the terminal.
- Preserve the active `TerminalSession` without reconnecting when switching between expanded, rail, and hidden states.
- Keep iPhone (all orientations) and compact iPad Split View / Slide Over (`horizontalSizeClass == .compact`) completely unchanged.

## Non-goals

- Changing iPhone or iPhone Duo navigation (`NavigationStack` and existing `NavigationSplitView` on non-iPad regular-width devices stay untouched).
- Adding multi-window drag-out or tabbed split terminals inside the detail pane.
- Replacing the phone's card-based `HostSection` list layout.

## Design

```text
[Expanded 252pt] <-- bottom-left expand/collapse --> [Compact Rail 64pt]
       |                                                    |
   sidebar.left / ⌘\                                  sidebar.left / ⌘\
       v                                                    v
                    [Hidden 0pt (detail full width)]
```

### Gate strictly on iPad regular width

- Enable `IPadSidebarShell` only when `UIDevice.current.userInterfaceIdiom == .pad && horizontalSizeClass == .regular`.
- Narrow iPad windows (Slide Over and compact Split View) fall back to `stack`, and non-iPad regular-width windows keep `split`.
- Persist the active mode in `@AppStorage("ipadSidebarMode")` (`expanded`, `rail`, `hidden`; default `expanded`) and the last visible mode in `@AppStorage("ipadSidebarLastVisible")` (`expanded` or `rail`; default `expanded`).

### Three-state controls and keyboard shortcuts

- The top-leading circular glass button (`sidebar.left`) inside the sidebar hides the sidebar to `.hidden`; when hidden, the detail navigation bar shows the same `sidebar.left` button in `.topBarLeading` to restore `lastVisible`.
- The bottom-leading circular glass button toggles between `.expanded` (`arrow.down.right.and.arrow.up.left`) and `.rail` (`arrow.up.left.and.arrow.down.right`), matching iPadOS 26 Safari.
- Hardware keyboard shortcuts mirror Safari: `⌘\` toggles visibility (`hidden` ↔ `lastVisible`), and `⇧⌘\` toggles compact width (`expanded` ↔ `rail`).

### Expanded sidebar layout (252 pt)

- Top bar holds the `sidebar.left` button on the leading edge, the compact `SpacePicker` (`.bar` placement) when spaces exist and Inbox is off, and a compact search toggle (`magnifyingglass`) that reveals an inline search field on demand.
- Body renders a dense vertical tab list with flat host/project headers (no heavy outer cards): each tab row shows `ProgramTiles`, single-line truncated title, and `ProgramStatusMark`, with the active tab highlighted in a full-width Liquid Glass capsule (`.glassEffect(.regular, in: .capsule)`).
- Footer pins the bottom-leading collapse-to-rail button on the left and `InboxToolbarButton` plus Settings (`gearshape`) on the right.

### Compact icon rail layout (64 pt)

- Top holds the circular `sidebar.left` hide button; bottom pins compact Inbox, Settings, and expand-to-sidebar buttons vertically.
- Middle scrolls a vertical stack of 44 × 44 pt circular tab targets for the visible tabs in the current space (online hosts' expanded projects and loose tabs, or Inbox items when Inbox is active), with a short horizontal hairline separating distinct hosts or groups.
- Each rail button displays the tab's front `ProgramTile` with a corner status dot (`blocked`, `error`, `done`, or `working` indicator) and highlights the active tab in a circular Liquid Glass pill (`.glassEffect(.regular, in: .circle)`).
- Hovering with a trackpad shows the tab title tooltip (`.help`), and long-pressing opens the tab context menu.

### Detail pane continuity

- The detail pane sits in the same structural `HStack` slot wrapped in a `NavigationStack` with `.id(target)` on `TerminalScreen`, so toggling between `.expanded`, `.rail`, and `.hidden` resizes the terminal container smoothly without recreating `TerminalSession` or dropping the stream.
- Sidebar width animates with `.spring(duration: 0.28, bounce: 0.08)` and snaps immediately when `accessibilityReduceMotion` is enabled.

### Code

- `ios/GoRex/Rex/IPadSidebarModel.swift`: `IPadSidebarMode`, `IPadSidebarState`, `IPadRailItem`, and `IPadRailBuilder` pure state and rail collection helpers.
- `ios/GoRex/Views/IPadSidebar.swift`: expanded vertical sidebar view and compact icon rail view.
- `ios/GoRex/Views/HostListView.swift`: routes `.pad && width == .regular` to `iPadShell`, sharing existing host/space/project sheets, alerts, and actions.
- `ios/GoRex/Views/TerminalScreen.swift`: accepts an optional `showSidebar: (() -> Void)?` callback to render the leading `sidebar.left` toolbar button when the iPad sidebar is hidden.

## Alternatives

- **Custom `HStack` shell on iPad**: chosen over `NavigationSplitView`, because SwiftUI's `NavigationSplitView` only supports full-width or hidden columns and cannot animate into a 64 pt icon rail with custom Liquid Glass controls.
- **Replacing `split` for all regular-width devices (including iPhone Duo)**: rejected, because the user requested an iPad-only experience and keeping iPhone Duo untouched avoids regressing existing Duo XCUITests.

## Tests

- State transitions and rail tab filtering: unit tests in `ios/GoRexTests/IPadSidebarTests.swift` covering mode toggles, `lastVisible` restoration, widths, and rail item ordering/filtering.
- Visual and interaction check: `xcodebuild` simulator build and headless iPad Pro Simulator screenshots in both dark and light modes covering `.expanded`, `.rail`, and `.hidden` states with an active terminal.
