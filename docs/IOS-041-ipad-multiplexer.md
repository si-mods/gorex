---
name: IOS-041
description: "Desktop-style iPad multiplexer experience extending IOS-040: simultaneous multi-pane tiling canvas, enriched floating header pill, high-density sidebar with path suffixes and floating bottom bar, and iPadOS 26 menu bar commands. Use when changing iPad multi-pane layout, sidebar density, or iPadOS menu commands."
metadata:
  created: "2026-12-03"
  updated: "2026-12-05"
---

# IOS-041: iPad multiplexer layout

Status: built (#1439), extended to `regular × compact` (large iPhone landscape).

This doc extends [`IOS-040`](IOS-040-ipad-vertical-sidebar.md) to bring desktop-class terminal multiplexing to regular-width screens: `regular × regular` (iPad and unfolded iPhone Duo) and `regular × compact` (large iPhone in landscape, such as iPhone 17 Pro Max at 956 × 440 pt). It covers simultaneous multi-pane tiling, a refined left-aligned floating header capsule with project context and Tab/Session menu, a high-density desktop-style vertical sidebar (with responsive 216 pt / 58 pt widths below 860 pt), and native iPadOS 26 menu bar commands.

## Problem

Even with the three-state vertical sidebar from `IOS-040`, regular-width iPad windows still display only one terminal pane at a time and hide sibling panes off-screen behind `PaneBar`. In addition, the sidebar lacks muted project path suffixes (`~/code/gorex`), the floating title pill does not show project context or path, and hardware-keyboard users have no native iPadOS 26 menu bar entries for Tab, Pane, and View actions.

## Goal

- Render all panes of a multi-pane window simultaneously on regular-width iPad screens (`pageSize.width >= 500`) using `paneCells` normalized rectangles, with rounded 12 pt pane cards, 8 pt gutters, focused-pane highlight, and tap-to-focus.
- Upgrade the iPad title pill to display program icon, title, muted project path suffix, agent indicator, and project name subtitle.
- Refine the expanded iPad vertical sidebar to match desktop information density: host icon + name headers, clean text project headers with trailing `+` and collapse chevron, tab rows with muted `~/...` path suffixes, and a floating bottom glass bar (collapse-to-rail on the left, grouped Search + Inbox + Settings glass capsule on the right).
- Expose `View`, `Tab`, and `Pane` commands in the iPadOS 26 menu bar (`GoRexApp.swift`) backed by `FocusedValues` actions.

## Non-goals

- Stage Manager multi-scene / multi-window (`UIApplicationSupportsMultipleScenes` stays `false`).
- Any visual or behavioral change on iPhone, iPhone Duo, or compact iPad Split View.

## Design

```text
+--------------------+---------------------------------------------+
| [sidebar] Default  |        [icon] Claude Code ~/code/gorex      |
|                    | +-------------------------+---------------+ |
| Demo Mac       ... | |                         | logs pane     | |
| GoRex        +  v  | |   Claude Code (active)  |               | |
| * Claude ~/code/.. | |                         +---------------+ |
| * Dash   ~/code/.. | |                         | gpu pane      | |
|                    | |                         |               | |
| [collapse] [Q|I|S] | +-------------------------+---------------+ |
+--------------------+---------------------------------------------+
```

### Multi-pane tiling canvas on regular-width iPad

- Enable tiled rendering in `TerminalScreen` when `UIDevice.current.userInterfaceIdiom == .pad && horizontalSizeClass == .regular && paneCount > 1 && pageSize.width >= 500`.
- Compute each leaf pane's pixel frame from `paneCells(...)` via `IPadPaneTile.frame(for:in:topInset:padding:gap:)`, reserving `statusBar + 58` pt at the top so every rounded pane card starts cleanly below the floating header pill.
- Render each visible pane inside a 12 pt continuous rounded rectangle clipped to its frame, with an 8 pt outer margin and 8 pt gutter over a subtly recessed canvas background.
- Highlight the focused pane with a crisp accent-tinted hairline border (`1.25 pt`) and unfocused panes with a subtle `0.75 pt` hairline; tapping an unfocused pane calls `focusTiledPane(_:)` to promote its existing `TerminalSession` in place without sliding or reconnecting.
- Hide `paneBarOverlay` while tiled since every pane is already visible on screen.
- When Composer Mode is on, host a single external `ComposerBar` outside and below all tiled pane cards (`IPadPaneTile.canvasBottomPadding` reserves `ComposerBar.baseHeight + IPadPaneTile.gutter`, aligning its 48 pt bottom row with the sidebar footer buttons) and retarget it automatically as pane focus or tabs change.

### Enriched floating header pill

- On regular-width iPad (`UIDevice.current.userInterfaceIdiom == .pad && horizontalSizeClass == .regular`), `principalTitlePill` displays the program icon, title, optional muted `~/...` path suffix, and a subtle project-name caption line below when the tab belongs to a project.
- Keep the existing tap/long-press to open `SessionSheet` and horizontal swipe to switch tabs intact.

### High-density expanded sidebar and floating bottom glass bar

- Replace bulky folder icons on expanded project rows with clean typographic project labels (with a subtle colored dot when a project color is set) and aligned trailing `+` and chevron controls.
- Append a muted single-line shortened path suffix (`IPadPathFormat.short`) beside the tab title on project tabs so tabs running the same program in different directories stay distinguishable.
- Float the expanded sidebar footer as an overlay over the soft-fading scroll edge: bottom-leading circular collapse-to-rail glass button and bottom-trailing unified glass capsule holding Search (`magnifyingglass`), Inbox (`InboxToolbarButton`), and Settings (`gearshape`).
- Preserve the 64 pt compact icon rail and 0 pt hidden modes from `IOS-040` unchanged.

### iPadOS 26 system menu bar commands

- Publish active window actions through `FocusedValues` (`IPadMenuActions`: toggle sidebar, toggle compact rail, toggle inbox, focus search, new tab, split pane, close pane, next/previous pane).
- Wire `CommandMenu("View")`, `CommandMenu("Tab")`, and `CommandMenu("Pane")` in `GoRexApp.swift` so iPadOS 26's top menu bar and hardware keyboard discoverability HUD show all actions with their shortcuts (`⌘\`, `⇧⌘\`, `⌘T`, `⌘D`, `⌘W`, `⌘[`, `⌘]`).

### Large iPhone landscape (`regular × compact`) adaptation

Large iPhones in landscape (e.g. iPhone 17 Pro Max at `956 × 440 pt`, safe area `832 × 419 pt`) have regular width (~832 pt) but compact height (~440 pt). Rather than falling back to the legacy system `NavigationSplitView`, they share the same `iPadShell` and rounded card canvas with two compact-height rules:

1. **Compact-rail-first sidebar**: `regular × compact` keeps its own persisted `IPadSidebarState` (`iphoneLandscapeSidebarMode` / `iphoneLandscapeSidebarLastVisible`) defaulting to `.rail` (58 pt) instead of `.expanded`, preserving terminal width on rotation while letting users expand (pushing the canvas right without PTY reflow) or hide the sidebar.
2. **Conditional simultaneous multi-pane tiling**: `IPadPaneTile.canTileSimultaneously` enables simultaneous multi-pane rendering when every pane frame meets minimum readable dimensions (`>= 220 pt` tall and `>= 220 pt` wide — e.g. 2- or 3-column pure horizontal splits). Whenever a vertical split or narrow column would squeeze any pane below those thresholds, the canvas stays mounted in single-pane focus mode (rendering the active pane at full card size without tearing down live `TerminalRepresentable` views) and displays the inline `PaneSwitcher` bar along the bottom of the card.

### Drag-to-resize split gutters

- When multiple panes are tiled simultaneously (`activeZoom == nil`), each internal split border in `PaneLayout` exposes a `24 pt` touch/pointer hit strip centered on the `8 pt` gap between adjacent pane cards (`paneSplitGutters` in `PaneGeometry.swift`, `IPadPaneTile.gutterFrame` in `IPadSidebarModel.swift`).
- Dragging a gutter updates local `splitRatioOverrides` live at 60/120 fps (clamped to `[0.15, 0.85]`), bypassing cached server `node.rect` values during the drag so panes resize smoothly under the finger without waiting for network round-trips.
- Releasing the drag (or double-tapping the gutter to reset to `0.5`) commits the new ratio via `Host.resizePane` (`session.resize_pane` with `direction`, `before_block_id`, `after_block_id`, and `ratio`), keeping the local override until the call settles so the split never snaps back.
- Gutters sit only in the gap between cards, leaving touch selection and scrolling inside terminal panes unaffected.

### Code

- `ios/GoRex/Rex/IPadSidebarModel.swift`: adds `IPadPaneTile` frame calculation and `IPadPathFormat.short(_:)` path shortening.
- `ios/GoRex/Views/TerminalScreen.swift`: renders the tiled multi-pane canvas on iPad regular width, adds in-place `focusTiledPane(_:)`, enriches `principalTitlePill` on iPad, and publishes pane/tab `FocusedValues` actions.
- `ios/GoRex/Views/IPadSidebar.swift`: upgrades expanded sidebar host/project/tab rows with path suffixes and floating bottom glass pill bar.
- `ios/GoRex/Views/HostListView.swift` & `ios/GoRex/GoRexApp.swift`: publishes sidebar `FocusedValues` actions and registers iPadOS 26 `View` / `Tab` / `Pane` menu bar commands.

## Alternatives

- **Reusing `pages` in `TerminalScreen` for tiled rendering**: chosen over building a second `TerminalSession` pool, because `keptPanes` already maintains live streams for every pane of the active window and promoting an unfocused pane requires zero reconnections.
- **Interactive drag-to-resize split gutters**: implemented as a `24 pt` hit target centered over the `8 pt` inter-pane gap (`session.resize_pane`) so drags never conflict with in-pane terminal selection.

## Tests

- Pure geometry and path formatting: unit tests in `ios/GoRexTests/IPadSidebarTests.swift` covering `IPadPaneTile.frame` (horizontal/vertical splits, gutters, top inset, non-overlap) and `IPadPathFormat.short` (`/Users/...`, `/home/...`, non-home paths).
- End-to-end iPad Simulator verification: `GoRexUITests/IPadSidebarUITests` verifies all 3 tiled panes of Demo Mode's `Claude Code` tab are rendered simultaneously on screen, tapping an unfocused pane switches focus, and captures screenshots of expanded + tiled, compact rail + tiled, and hidden + tiled states.
