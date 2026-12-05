---
name: IOS-051
description: "Scrollable horizontal column strip for iPad multi-pane windows with 3 or more columns, plus equalized horizontal split ratios on the server and desktop. Use when changing iPad multi-pane tiling, column scrolling, or horizontal split ratio defaults."
metadata:
  created: "2026-12-05"
  updated: "2026-12-06"
---

# IOS-051: iPad scrollable column strip

Status: accepted.

This doc extends [`IOS-041`](IOS-041-ipad-multiplexer.md) so regular-width iPad and unfolded iPhone Duo windows with three or more horizontal columns keep each column at a constant two-up width with persistent peeking edges of off-screen columns, scroll horizontally with snap-to-column alignment, and keep server and desktop splits evenly balanced when users split right repeatedly.

## Problem

On iPad, [`IOS-041`](IOS-041-ipad-multiplexer.md) fits every pane of a window inside the viewport using the server's normalized `PaneLayout` rectangles. Two side-by-side panes fill an iPad screen cleanly, but adding a third or fourth horizontal split squeezes every pane narrower until terminals become cramped. At the same time, repeated horizontal splits (`pane.split` / `Split Right`) divide only the focused leaf in half, leaving desktop windows with lopsided `50% | 25% | 12.5% | 12.5%` columns when the user returns to the desktop.

## Goal

- Keep each top-level horizontal column at a constant two-up width with persistent peeking edges (`edgePeek = 10 pt`, showing `20 pt` at either end or `10 pt` on both sides in the middle) on regular-width iPad and unfolded iPhone Duo canvases whenever a window has 3 or more top-level horizontal columns.
- Preserve vertical splits inside each column so every column scrolls horizontally as a unit while internal vertical splits keep their ratios and draggable gutters.
- Scroll the column strip horizontally with a two-finger drag (and trackpad horizontal scroll on iPadOS) that snaps cleanly to column boundaries on release, and auto-reveal the target column on `Split Right`, focus changes, or `⌘[` / `⌘]`.
- Equalize contiguous horizontal split chains automatically on `pane.split` (and desktop `splitWith`) when the chain was already equalized, without disturbing custom user-resized dividers or explicit API ratios.

## Non-goals

- Desktop horizontal column scrolling (desktop keeps single-viewport tiling; scrollable desktop columns are deferred to a separate design).
- Wire protocol, saved layout format, or `PaneLayout` schema changes (the existing binary split tree stays unchanged).
- Changes to iPhone single-pane layouts or windows with 1 or 2 columns on iPad.

## Design

```text
  viewport (2 columns visible + peeking edge of off-screen column)
  +------------------+ +------------------+ +
  | Col 0            | | Col 1 (top)      | | Col 2 peeks 20 pt on right
  |                  | +------------------+ | (or 10 pt on both sides in middle)
  |                  | | Col 1 (bottom)   | |
  +------------------+ +------------------+ +
        <==== two-finger drag or tap peek edge (snaps to Col 0..N-2) ====>
```

### Keep 1- and 2-column layouts unchanged; activate the strip with persistent peek edges at 3+ columns

- Extract top-level horizontal columns from `PaneLayout` by walking contiguous `direction == "horizontal"` splits from left to right (`IPadColumnStrip.columns`). Any leaf or `vertical` split node is one column.
- When `columns.count <= 2`, render with the existing `IPadPaneTile.frame` fit-to-canvas layout and keep horizontal split gutters draggable.
- When `columns.count >= 3` and the window is tiled (`isIPadTiled && canTileSimultaneously && zoomedPane == nil`), reserve `edgePeek = 10 pt` per side (`columnWidth = (canvasWidth - trailingInset - 2 * (edgePeek + gutter) - gutter) / 2`, `columnStride = columnWidth + gutter`).
- Because `columnWidth` is constant across all scroll positions (`0 ... N - 2`), scrolling never resizes any terminal PTY: at `leading == 0` the left edge sits flush at `outerPadding` while the next column peeks `20 pt` on the right; at middle indices (`0 < leading < N - 2`) both off-screen neighbors peek `10 pt` symmetrically; at `leading == N - 2` the right edge sits flush while the previous column peeks `20 pt` on the left.
- Tapping a peeking off-screen card calls `focusTiledPane` and smoothly scrolls that column into full view, giving users both immediate spatial awareness and one-tap navigation without extra chrome.
- Render panes inside each column using that column's local `[0, 1] x [0, 1]` subtree coordinates, keeping vertical split ratios and draggable vertical gutters working inside scrolled columns.
- Render a draggable horizontal gutter (`24 pt` hit strip with the same `3 × 32 pt` capsule handle as 2-column mode) between every adjacent pair of columns (`0 ..< N - 1`). Focus owns the resize uniformly across all columns: dragging the focused column's leading gutter leftward expands it leftward while anchoring its right edge (`scrollOffsetX = startScrollX + deltaW`); dragging its trailing gutter rightward expands it rightward while anchoring its left edge (`scrollOffsetX = startScrollX`); width clamps to `30%–85%` of strip usable width (minimum `220 pt`), and double-tapping resets the resized column to the default two-up width.
- Clip only the inner tiled cards container (never the root `TerminalScreen` shell) so off-screen columns do not bleed over the sidebar while full-bleed `CanvasAmbienceBackground` and safe-area regions stay intact.

### Scroll with two-finger drag, trackpad scroll, snap, and auto-reveal

- Attach a non-cancelling two-finger `UIPanGestureRecognizer` (`minimumNumberOfTouches = 2`, `maximumNumberOfTouches = 2`) and a trackpad continuous-scroll `UIPanGestureRecognizer` (`allowedTouchTypes = []`, `allowedScrollTypesMask = .continuous`) over the tiled canvas when `columns.count >= 3 && zoomedPane == nil`.
- Lock the gesture to horizontal movement once `abs(dx) >= 10 && abs(dx) >= abs(dy)` (`paneDragAxis`) and cancel if a terminal pinch starts, so single-finger scrollback, tap-to-focus, text selection, and pinch-to-zoom remain unaffected.
- Apply rubber-band damping (`limit = columnWidth * 0.35`) when dragging past `0` or `(N - 2) * columnStride`.
- On gesture end, project `scrollOffsetX - velocityX * 0.18` (or step at least one column when `abs(velocityX) > 450 pt/s`), clamp to `0 ... N - 2`, and animate to the snapped column index with `.spring(duration: 0.32, bounce: 0.08)`.
- Store `leadingColumn` per `window_id` so switching tabs preserves scroll position. Whenever a pane is focused (`focusTiledPane`, `focusAdjacentPane`) or created via `Split Right` (`splitPane`), reveal its column (`col < leading ? col : (col > leading + 1 ? col - 1 : leading)`) and clamp `leadingColumn` when columns close.
- Keep all live `TerminalRepresentable` views mounted at their column width so horizontal scrolling causes zero PTY resizes or reconnects (see [`REF-003`](REF-003-session-size.md)).

### Equalize contiguous horizontal split chains on split

- Add `layout.EqualizeHorizontalChain(root, split)` in `internal/layout/tree.go` (and the matching desktop tree helper) to walk up from a newly created horizontal split while each parent is also a horizontal split whose pre-split ratio was already equalized within `0.015` of its column-count share (`leftCols / (leftCols + rightCols)`).
- Recompute ratios across that equalized horizontal chain to `leftCols / (leftCols + rightCols)`, leaving vertical splits and any custom-resized ancestor splits untouched.
- Call this helper in `internal/rex/layout_apply.go` (`split`) and desktop `state.go` (`splitWith`) on horizontal splits, and re-equalize an already-equalized horizontal chain on `Tab.Remove` so closing a column returns 3 equal columns cleanly to `50% | 50%`.

### Code

- `internal/layout/tree.go`: `EqualizeHorizontalChain` and `Remove` equalized-chain rebalance.
- `internal/rex/layout_apply.go` and `state.go`: invoke horizontal-chain equalization on horizontal splits.
- `ios/GoRex/Rex/IPadSidebarModel.swift`: `IPadColumnStrip` pure column extraction, strip frame computation, rubber-band offset, snap target, and auto-reveal math.
- `ios/GoRex/Views/TerminalScreen.swift`: render 3+ column strips, host the two-finger + trackpad horizontal scroll recognizer, snap and auto-reveal on split/focus/close.

## Failure modes

- **No `PaneLayout` tree yet**: falls back to one column per pane in `window.panes` order, matching `paneCells`.
- **Two-finger pinch conflicts with pan**: gesture cancels if `abs(dy) > abs(dx)` before lock or while zooming, and never cancels single-finger touches.
- **User dragged a custom horizontal ratio on desktop**: `EqualizeHorizontalChain` detects the non-equalized ancestor ratio (`> 0.015` off) and stops climbing, preserving the user's custom split and explicit `session.new_split` ratios.

## Alternatives

- **Single-finger horizontal swipe to scroll the strip**: rejected in favor of two-finger drag because single-finger horizontal drags conflict with terminal touch selection and TUI horizontal gestures.
- **Flatten all panes into equal-height columns on iPad**: rejected because preserving vertical splits inside each half-screen column matches desktop mental models and avoids hiding stacked panes.
- **Always equalize the entire horizontal chain unconditionally**: rejected because it would clobber custom user-dragged dividers and explicit `session.new_split` API ratios.

## Tests

- Go unit tests in `internal/layout/tree_test.go` and `internal/rex/layout_apply_test.go`: repeated horizontal splits produce `1/2`, `1/3`, `1/4` equal shares; closing a column from an equalized chain rebalances; custom ancestor ratios and vertical splits stay preserved.
- Swift unit tests in `ios/GoRexTests/IPadSidebarTests.swift`: `IPadColumnStrip` column extraction (flat, nested vertical splits), 2-up pixel parity at snapped indices, rubber-band bounds, snap velocity thresholds, and auto-reveal/clamp transitions.
- iPad Simulator UI verification (`GoRexUITests`): 3+ column window renders columns at 2-up width, auto-reveals new column on `Split Right`, and scrolls/snaps cleanly without clipping safe areas.
