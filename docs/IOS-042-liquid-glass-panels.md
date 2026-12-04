---
name: IOS-042
description: "Rex-inspired Liquid Glass panel surfaces and dual-layer specular rims across iPad and iOS: optical sandwich edges and focus depth for iPad tiled panes, floating Liquid Glass iPad sidebar, subtle ambient canvas backdrop, and unified glass rim tokens for iPhone cards. Use when changing panel rims, iPad sidebar glass styling, canvas ambience, or iPhone HostSection card borders."
metadata:
  created: "2026-12-04"
  updated: "2026-12-04"
---

# IOS-042: Liquid Glass panel surfaces and specular rims

Status: in progress.

This doc extends [`IOS-040`](IOS-040-ipad-vertical-sidebar.md) and [`IOS-041`](IOS-041-ipad-multiplexer.md) to give Rex Go's panels and cards across iPad and iPhone the crisp, tactile Liquid Glass edge depth of desktop Rex while staying faithful to iOS 26 Human Interface Guidelines and zero-overhead Ghostty Metal rendering.

## Problem

On iPad (`TerminalScreen.tiledPaneView`), multi-pane cards currently sit over a flat background with a single `0.5 pt` vertical white stroke and no focus depth between active and inactive panes. In dark themes the edge reads flat; in light themes a single white stroke disappears against bright terminal backgrounds. Meanwhile, `IPadVerticalSidebar` renders as a flush solid column with a `0.5 pt` divider instead of an iPadOS 26 floating Liquid Glass panel, and iPhone project cards (`HostSection.card`) have no edge definition beyond a quaternary fill.

## Goal

- Give iPad tiled terminal panes a three-layer optical rim (`GlassPanelRim`) modeled after Rex's Modern material: an outer dark contact rim (`outside`), a top-biased inner specular hairline (`plusLighter` in dark mode), and a subtle top inner bevel glow, paired with focus depth (`1.0` active vs `0.82` inactive pane content opacity).
- Upgrade `IPadVerticalSidebar` (expanded and compact icon rail) into a floating iPadOS 26 Liquid Glass panel over a continuous ambient canvas backdrop, grouping adjacent glass controls inside `GlassEffectContainer`.
- Add a restrained theme-derived ambient canvas backdrop behind the iPad tiled canvas and floating sidebar so the glass material has subtle luminance variation to refract without distracting from terminal text.
- Apply the same `GlassPanelRim` token family to iPhone `HostSection` cards and group adjacent glass header buttons in `GlassEffectContainer`.
- Respect `accessibilityReduceTransparency` and `colorSchemeContrast == .increased` across every surface with opaque/high-contrast fallbacks.

## Non-goals

- Putting `.glassEffect` directly over the live Ghostty Metal terminal text grid (Apple HIG reserves Liquid Glass for the functional layer; blurring terminal glyphs hurts legibility and GPU budget).
- Changing iPad sidebar widths, keyboard shortcuts, safe-area alignment (`IPadSafeArea`), or multi-pane tiling geometry (`IPadPaneTile`).
- Adding new user-facing settings toggles for panel rims.

## Design

### 1. Shared optical rim primitive (`GlassPanelRim.swift`)

Introduce a pure specification type `GlassPanelRimSpec` (unit-tested independently of SwiftUI rendering) and a `.glassPanelRim(cornerRadius:role:scheme:)` view modifier with three roles:

- `.tiledPane(focused: Bool)`: full three-layer optical edge + elevation shadow + focus content opacity (`1.0` active, `0.82` inactive).
- `.sidebarPanel`: crisp Liquid Glass outer contact rim + top-biased specular hairline for the floating iPad sidebar.
- `.card(active: Bool)`: restrained dual-layer hairline for iPhone `HostSection` project/group cards (slightly stronger specular top edge when `active`).

Each rim combines:

1. **Outer contact rim (`outside`)**: `0.75 pt` (`1.0 pt` under Increase Contrast) dark hairline (`black` at `0.34–0.48` dark; `plusDarker` `0.06–0.09` light, boosted to `0.22` under Increase Contrast) to separate the bright specular highlight from light or busy backdrops.
2. **Inner specular hairline (`inside`)**: `0.75 pt` top-biased 4-stop vertical gradient (`[0.0, 0.28, 0.78, 1.0]`, `.plusLighter` in dark mode) mimicking overhead light catching a chamfered glass edge, with a subtle bottom bounce highlight.
3. **Top inner bevel glow**: soft `1.5 pt` blurred top-offset inner highlight masked to the continuous rounded rect (disabled when Reduce Transparency is on).

### 2. Ambient canvas backdrop (`CanvasAmbienceBackground`)

Replace the flat solid wash behind the iPad tiled canvas and `iPadShell` with `CanvasAmbienceBackground(base:light:)`:

- Base terminal theme background color + recessed surface wash (`black 0.055` light / `white 0.035` dark).
- Subtle top-leading atmospheric sheen (`RadialGradient` at `4–6%` opacity) so both the floating Liquid Glass sidebar and pane rims catch gentle depth.
- Automatically collapses to a flat recessed fill when `accessibilityReduceTransparency` is enabled.

### 3. Floating Liquid Glass iPad sidebar (`IPadSidebar.swift` + `HostListView.swift`)

- `iPadShell` paints `CanvasAmbienceBackground` across the full container behind both the detail column and the sidebar column.
- `IPadVerticalSidebar` insets its rounded panel (`8 pt` leading/vertical, `2 pt` trailing; `20 pt` continuous corner radius in expanded mode, `24 pt` in compact rail mode) while adjusting internal header/footer padding by the same `8 pt` so header and footer controls keep their exact screen-space alignment with `TerminalScreen`.
- The panel surface uses native `.glassEffect(.regular, in: .rect(cornerRadius: radius, style: .continuous))` (falling back to a solid theme-tinted surface under Reduce Transparency) plus `.glassPanelRim(..., role: .sidebarPanel, ...)`.
- Active tab rows inside the glass sidebar use a luminous translucent capsule fill + subtle rim rather than nested `.glassEffect` (following Apple HIG's rule against stacking glass on glass).
- Adjacent footer controls and iPad `TerminalScreen` top chrome controls are grouped in `GlassEffectContainer` for unified optical edges.

### 4. iPhone cards (`HostSection.swift`)

- `HostSection.card(face:)` applies `.glassPanelRim(cornerRadius: CardShape.radius, role: .card(active: face), scheme: colorScheme)`.
- Host header `+` and `⋯` circular glass buttons are wrapped in `GlassEffectContainer(spacing: 8)`.

## Code

- `ios/GoRex/Views/GlassPanelRim.swift`: `GlassPanelRimSpec`, `GlassPanelRimModifier`, `CanvasAmbienceBackground`, and `View.glassPanelRim(...)`.
- `ios/GoRex/Views/TerminalScreen.swift`: applies `CanvasAmbienceBackground`, `GlassPanelRim`, focus depth (`contentOpacity`), and `GlassEffectContainer` around the iPad top chrome cluster.
- `ios/GoRex/Views/IPadSidebar.swift` & `ios/GoRex/Views/HostListView.swift`: floating Liquid Glass sidebar panel over shared ambient canvas + `GlassEffectContainer` for footer controls.
- `ios/GoRex/Views/HostSection.swift`: applies `GlassPanelRim` to project/group cards and `GlassEffectContainer` to host header buttons.
- `ios/GoRexTests/GlassPanelRimTests.swift`: unit tests for `GlassPanelRimSpec` across roles, color schemes, Reduce Transparency, and Increase Contrast.

## Alternatives

- **Applying `.glassEffect` directly to every `tiledPaneView` container**: rejected as default because multiple live Ghostty Metal terminals refreshing at 60–120 Hz behind system glass blur add unnecessary GPU compositing cost and risk tint-shifting terminal color themes. The optical three-layer rim achieves the same crisp chamfered glass edge at zero Metal cost while reserving real `.glassEffect` for the floating sidebar and chrome controls.

## Tests

- Unit tests in `ios/GoRexTests/GlassPanelRimTests.swift` verifying all `GlassPanelRimSpec` roles (dark/light, focused/unfocused, Reduce Transparency, Increase Contrast).
- iPad Pro & iPhone Simulator builds + dark/light screenshots verifying tiled pane rims, focus depth, floating Liquid Glass sidebar (expanded & compact rail), and iPhone `HostSection` cards.
