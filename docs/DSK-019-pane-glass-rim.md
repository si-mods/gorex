---
name: DSK-019
description: "Rex-inspired dual-layer optical glass rim and unfocused pane depth for desktop GoRex tiled terminal cards, rendered in a single GPU shader pass with a flat CPU fallback. Use when changing desktop pane borders, glass rim tokens, or unfocused pane dimming in panerim.go, style.go, or view.go."
metadata:
  created: "2026-12-04"
  updated: "2026-12-04"
---

# DSK-019: Desktop pane glass rim and focus depth

Status: in progress.

This doc brings the same Rex-inspired optical glass rim and multi-pane focus depth shipped on iPad (`docs/IOS-042-liquid-glass-panels.md`) to desktop GoRex's tiled terminal cards (`view.go`, `paneCard`), improving edge crispness both over macOS 26 `SystemGlass` and on Windows, Linux, or with the Glass setting off.

## Problem

In `view.go` (`paneCard`), a tiled terminal card draws a single flat `card.Border(k.borderW(), border)` and two drop shadows. On macOS 26 with Glass on, `NSGlassEffectView` supplies refraction, but on Windows, Linux, older macOS, or with Glass off, the single flat stroke looks thin and lacks top-lit glass depth. Furthermore, multi-pane tabs rely solely on border/shadow contrast to separate the active pane from inactive panes, without the subtle unfocused dimming used in Rex and iPad GoRex.

## Goal

- Draw a three-layer optical glass rim around tiled pane cards in a single GPU shader pass (`panerim.go`):
  1. An outer dark contact hairline (`paneRimOuter` / `paneRimOuterFocused`) anchoring the edge against bright or busy backdrops.
  2. A top-biased 4-stop inner specular hairline (`paneRimInner` / `paneRimInnerFocused`) catching overhead light with a subtle bottom bounce.
  3. A soft top inner bevel glow (`paneRimBevel` / `paneRimBevelFocused`) along the top edge.
- Provide an automatic flat two-stroke CPU fallback where `p.Accelerated()` is false (CPU renderer, WARP/llvmpipe, `ui.NewTester`) per `DESIGN.md`.
- Dim unfocused tiled panes subtly (`paneDimScrim`) when a tab has two or more visible panes, keeping single-pane tabs and floating panes untouched.
- Respect explicit theme overrides: when a theme sets `k.paneBorder.A > 0` (`docs/DSK-012-theme-shaders.md`), keep the theme's flat border instead of overriding it.
- Keep `cardR` unchanged across platforms (Windows stays `8`).

## Non-goals

- Changing floating pane chrome (`floatview.go`), popovers (`glassPanel`), or active tab pills (`glassPill`).
- Adding a separate settings toggle for pane rims.
- Altering `drawAgentPaneBorder` (`docs/DSK-016-agent-pane-highlight.md`), which continues to paint above the rim when an agent is active.

## Design

### Color tokens (`style.go`)

Add role-named ink steps to `inkSteps` and derived colors to `colors` (`derive`), so built-in light/dark palettes and custom themes all receive calibrated rim colors:

| Token | Light | Dark | Role |
| --- | --- | --- | --- |
| `paneRimOuter` / `Focused` | black `0.10` / `0.16` | black `0.36` / `0.50` | Outer contact hairline |
| `paneRimInner` / `Focused` | white `0.34` / `0.52` | white `0.11` / `0.22` | Top-biased inner specular hairline |
| `paneRimBevel` / `Focused` | white `0.08` / `0.18` | white `0.06` / `0.14` | Soft top inner bevel glow |
| `paneDimScrim` | black `0.05` | black `0.14` | Unfocused pane depth veil (multi-pane tabs only) |

`headerColors(k, bg)` copies all `paneRim*` and `paneDimScrim` tokens from the lightness-matched reference palette so a dark terminal inside a light window (or a light terminal inside a dark window) always uses rim tokens calibrated for the terminal card's own surface.

### Shader & CPU fallback (`panerim.go`)

- `paneGlassRimShader` compiles once via `shader.MustCompile` with package-level `Uniform` handles and a `sync.Pool` of `NewValues()`.
- For each pixel inside the rounded rect, it computes the inward SDF distance `d` (`ringDist`). Pixels deeper than `5.0` DIPs return transparent immediately so the interior terminal grid pays near-zero fragment cost.
- `0 <= d <= outerW`: outer dark contact rim.
- `outerW <= d <= outerW + innerW`: inner specular hairline modulated by a 4-stop vertical ramp (`1.0` at top, `0.36` at 28%, `0.16` at 78%, `0.36` at bottom).
- `0 <= d <= 3.5` weighted by top bias (`smoothstep(0.18, 0.0, y/size.y)`): soft top inner bevel glow.
- When `!p.Accelerated()`, `paintPaneGlassRim` draws two crisp `p.Stroke` rings (outer contact hairline + inset inner specular hairline) so CPU renders and headless `ui.NewTester` tests remain fast and verifiable.

### Integration (`view.go`)

- In `paneCard` (when `p.float == nil`):
  - If `k.paneBorder.A > 0` (theme override), keep `card.Border(k.borderW(), k.paneBorder)` as before.
  - Otherwise, call `drawPaneGlassRim(card, k, focused, multiPane, a.cardR(k))` before `drawAgentPaneBorder`, painting the optional unfocused `paneDimScrim` (only when `multiPane && !focused`) and the optical rim via `card.Overlay`.

## Code

- `style.go`: `inkSteps` and `colors` fields for `paneRimOuter*`, `paneRimInner*`, `paneRimBevel*`, and `paneDimScrim`.
- `panerim.go`: `paneGlassRimShader`, `paintPaneGlassRim`, and `drawPaneGlassRim`.
- `view.go`: invokes `drawPaneGlassRim` in `paneCard` when `p.float == nil && k.paneBorder.A == 0`.
- `panerim_test.go`: unit tests verifying token derivation, focused vs unfocused rim contrast, multi-pane dimming vs single-pane non-dimming, and `k.paneBorder` theme override preservation.

## Tests

- `go test . -run "TestPaneGlassRim|TestDesignTokens"`: verifies rim rendering in headless `ui.NewTester` (light/dark, focused/unfocused, single vs multi-pane, theme `paneBorder` override) and confirms zero `TestDesignTokens` violations.
- `GOREX_DEBUG` hook screenshots in light and dark modes (both with Glass off and on) inspected visually.
