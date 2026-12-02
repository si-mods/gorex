---
name: DSK-012
description: "Theme packs get shader slots (the window background and the faces of roles), metric seeds (corner scale, border width, UI font, shadow), glass and spaceTint keys, and five new roles, so that a pack can rebuild a rich web theme such as Blue Window or Potion Workshop. Use when you add shaders or metrics to theme manifests, change the theme shader API, or port a theme from another app."
metadata:
  created: "2026-11-24"
  updated: "2026-12-02"
---

# DSK-012: Theme shaders and metrics

Status: built (#1096, #1105, #1107, #1118, #1119, #1126). The two packs of phase 5 are in their own repos and use version 2 (v0.2.0 of each). Phase 3 dropped (User decisions, 5). Phase 4 dropped (DSK-010 User decisions 8).

GoRex ships capabilities, never a look ([DSK-008](DSK-008-theme.md) Non-goals): every look of this doc comes from a pack's own shaders and assets. This doc extends [DSK-008](DSK-008-theme.md) (manifest and face resolver) and [DSK-010](DSK-010-theme-ambience.md) (assets, layers, still rule) to rebuild two probe themes from `freestylefly/codex-themes` ("Blue Window" and "Potion Workshop"). Replaces: [DSK-008](DSK-008-theme.md), the glass non-goal, the glass alternative, and the Security rule "A theme manifest is data"; [DSK-010](DSK-010-theme-ambience.md), the non-goal "any code in a pack", the first Security item, and the asset caps changed below.

## Problem

Before this doc, a GoRex theme could set 31 color seeds, 7 sidebar roles, `sidebar.*` metrics, and a Ghostty theme name (`internal/theme/theme.go`, `Parse`). #1120 removed DSK-010's glows, still images, sprites, and brand row, and DSK-010 dropped particles, mascot, and ticker (DSK-010 User decisions 8 and 9). A theme now draws pixels only with its own shaders.

The probe themes inject 175 KB of CSS and 63 KB of JS (`assets/inject/dream-skin.css`, `renderer-inject.js`) driven by `assets/presets/*/theme.json` (11 colors, layout, hero, wallpaper, 6 effect strengths, 5 metrics):

| Need | Blue Window | Potion Workshop | GoRex before this doc |
| --- | --- | --- | --- |
| Palette, light and dark | 11 colors, dark equals light | 11 colors each | Seeds; dark equal to light gives light-only |
| Vertical gradient on faces | Title bar, rows, buttons, pane header | No | Flat role colors only |
| Grain / paper texture | No | `noise: 0.38` | No layer |
| Full-window wallpaper | 1586×992 px at 0.2 | No | `ambience.images` capped at 1024 px, corner anchor |
| Opaque hero illustration | Mascot, `contain` | 1586×992 px, `cover` | Images capped at 0.25 opacity |
| Floating motes | No | `particles: 0.12`, `float: 0.12` | Never built |
| Corner radius, border, font, shadow | `none`, 1 px blue, Tahoma, `sm` | `sm`, thin, `rounded`, `md` hard offset | Fixed constants in `tokens.go` and shadow helpers |
| Chrome face roles | Title bar, sidebar, pane header, buttons | Yes | No roles |
| Mascot and status lines | Mascot, `statusText`, `quote` | `statusText`, `quote` | Dropped (DSK-010 phase 3) |

These needs split into four classes: **Pixels** (gradients, grain, textures, wallpaper, hero, motes), **Metrics** (radius, border, font, shadow), **Structure** (toolbars, rails), and **Behavior** (mascot clicks). Adding a manifest key per pixel effect does not scale. MyGo's `ui/shader` (`shader.Compile`) already compiles Kage fragment shaders (Go syntax, GLSL built-ins, up to 4 images) for Metal, Direct3D 11, OpenGL, WebGL 2, and CPU, and GoRex uses it for `background` (`style.go`), `dim.go`, and `frost.go`. Because MyGo accepts dynamic loops (`internal/shader/stmt.go`), theme shaders need their own loop-bound check.

## Goal

- Let a theme pack provide moving or still Kage shaders for the window background and up to 16 face roles (8 in v1).
- Let a pack configure corner scale, border width, UI font family, shadow size/hardness, glass on/off over the user's Glass setting, and whether Space colors tint the window palette.
- Enforce 4.5:1 text contrast (3:1 `textMuted`) at load time, falling back to flat theme colors with a warning on any failed check or on the CPU renderer.
- Keep older builds loading new packs as flat colors with warnings, and rebuild both probe themes with every omission justified.

## Non-goals

- **Structure**: themes do not add toolbars, rails, panels, Blue Window's friend list, or Potion Workshop's rotated notes (rotated terminals do not read).
- **Terminal text shaders**: Ghostty-style `custom-shader` is a user setting (`terminal.shader` in a later doc), not a theme choice.
- **Bundled font files**: font parsers widen attack surface and licenses forbid redistribution; themes name installed families only.
- **Mascot, ticker, and `ambient` slot**: mascot/ticker dropped (DSK-010 User decisions 8); `ambient` slot dropped (User decisions 5).
- **iOS and web client**: deferred to later docs reading the same manifest keys.

## Design

```text
theme.json + *.kage + images
      │
      ▼ (async on loadArt goroutine; windows draw flat colors meanwhile)
6 load checks: compile -> loops (<=256) -> uniforms -> cost (<=8x) -> face/sidebar contrast (4.5:1 / 3:1)
      │                                        │
      ├─ pass (GPU only) ──────────────────────┼─ fail / CPU renderer / Ambience Off
      ▼                                        ▼
paintBackground / paintFace (<=30 fps)    Flat role color + Extensions page warning
```

### Declare shader slots, metrics, glass, and roles in the manifest

- Six optional top-level keys extend `theme.json`: `shaders`, `metrics`, `glass`, `spaceTint`, `description` (at most 160 chars, stripped of control/bidi chars by `cleanText`, shown under the theme name on the Extensions page; non-strings drop with a warning), and `version` (at most 32 chars, cleaned by `cleanText`, shown on the Extensions page and in `gorex pack ls`; non-strings drop with a warning).
- `shaders.api` selects version `1` or `2`; unknown versions drop `shaders` with a warning, and every build drops `shaders.ambient` with "not drawn by this build" (phase 3 dropped, User decisions 5).
- `shaders.background` takes a slot, and `shaders.faces` maps face role names to slots (non-face roles drop with a warning). Each slot names a `.kage` asset `source`, up to 4 image assets (`image0`–`image3`), and `params` (numbers, number lists, or role color values).
- Every shaded face requires a flat color (from the manifest or the built-in 5 sidebar faces) to pick the text ladder and serve as CPU/failure fallback; `titleBar.background`, `sideBar.background`, and `paneHeader.background` drop without a manifest role value.

```json
{
  "name": "Blue Window",
  "seeds": { "light": { "accent": "#2876c8" }, "dark": { "accent": "#2876c8" } },
  "roles": { "titleBar.background": "#2876c8", "pane.border": "#2876c880" },
  "assets": { "wall": "wallpaper.png", "bar": "xp-bar.kage", "row": "xp-row.kage", "bg": "wall.kage" },
  "shaders": {
    "api": 1,
    "background": { "source": "bg", "images": ["wall"], "params": { "Opacity": 0.2 } },
    "faces": {
      "titleBar.background": { "source": "bar", "params": { "Top": "#73b9ed", "Bottom": "#2876c8" } },
      "sideBar.tabActiveBackground": { "source": "row" }
    }
  },
  "metrics": { "radius": 0.2, "border": 1, "font": ["Tahoma", "Segoe UI", "system"], "shadow": { "scale": 0.5 } },
  "glass": false
}
```

### Bind stable Kage uniforms and layer stacks across API versions 1 and 2

- A theme shader has a `Fragment` entry point, returns premultiplied color, uses MyGo's `rectSize()`/`pixelScale()`/image helpers, and declares only the API uniforms it reads (`GorexAlpha` and `themeFragment` are reserved for GoRex's glass wrapper).
- Version 1 is a stability promise: future versions only add uniforms, and any breaking bump keeps reading the prior version for at least one year. Unset v1 params default to zero with a warning.

| Uniform | Type | Version | Value |
| --- | --- | --- | --- |
| `Time` | `float` | 1+ | Seconds since theme applied, modulo 3600; frozen while still |
| `Dark` | `float` | 1+ | `1` in dark appearance, `0` in light |
| `Origin` | `vec2` | 1+ | Top-left of drawn rect in window DIPs |
| `Window` | `vec2` | 1+ | Size of the window whose background painted last, in DIPs |
| `Seed<Name>` | `vec4` | 1+ | Resolved seed color, not premultiplied (e.g., `SeedAccent`, `SeedBgTop`) |
| `Pointer` | `vec4` | 2+ | `x,y` pointer in window DIPs; `z=1` while over window (else `0`, last `x,y` kept); `w=1` while primary button down |
| `State` | `vec4` | 2+ | Per-element control state on element-bound face shaders: `x` hovered, `y` pressed, `z` primary/selected/focused, `w` disabled (`1`/`0`) |

- **API v2 declared params** (following Figma's shader property model, without effect shaders or built-in looks): every non-API exported uniform requires a `//gorex:param` comment right above its `var` (up to 16 params; preceding comment lines up to 80 chars describe it; one line above `var A, B float` declares both). Undeclared/unparseable/mismatched uniforms or declarations on API uniforms fail check 3. Manifest `params` override defaults; unknown/mismatched params drop to default with a warning, and out-of-range numbers/points clamp with a warning.

| Kind | Uniform type | Comment arguments | Manifest value |
| --- | --- | --- | --- |
| `number` | `float` | `default min max` (`min < max`, `min ≤ default ≤ max`) | number |
| `toggle` | `float` | `on` or `off` (uniform is `1` or `0`) | `true` or `false` |
| `point` | `vec2` | `x y` in `0..1` (fraction of drawn rect) | `[x, y]` |
| `color` | `vec3` or `vec4` | `#rrggbb[aa]`, `light/dark`, `seed:<name>`, or `role:<name>` | same, or `{"light","dark"}` (not premultiplied; ignores `sidebar.colorCustomizations`) |

- **API v2 layers**: a slot is a single layer or a list of 1–4 layers (`source`, `images`, `params`, optional `opacity` 0–1 clamped with warning). Lists >4 drop the slot; themes cap at 16 layers total (counted background first, then sorted face names), dropping whole slots that exceed the cap so a slot never draws half its look. Layers composite source-over premultiplied (over the flat color on faces); under glass, `GorexAlpha` multiplies each layer (two opaque layers at `a` cover `1 - (1-a)²`). Warnings for multi-layer slots name `layer N`.
- **API v2 pointer tracking**: `Pointer` is tracked only when a slot reads it, via `Painter.Pointer` and `Painter.WatchPointer` (si-mods/mygo#46), repainting without rebuilding the view and without disturbing hover/press/terminal input. Faces reading `Time` or `Pointer` repaint independently via `faceShader.PaintMaterial` (si-mods/mygo#47). On macOS, moves over web view panes keep the last position; touch input does not move `Pointer`; in v1, `Pointer` is an ordinary param.

### Run shaders only on GPU and freeze them under the still rule

- `background` (DSK-010 layer 1) replaces the built-in `background` shader, wrapped with `GorexAlpha` (`backgroundAlpha`) under glass, and reverts to the built-in background when Ambience is Off.
- One helper `paintFace(e, k, role, face)` (and `faceMaterialOf(role, face)` for glass pill fallbacks) draws face shaders on GPU and flat colors elsewhere. System glass pills (`glassPill` on macOS 26 with glass on) keep the system pill, and user `sidebar.colorCustomizations` or space tints override the role flat.
- Shaded faces cover `titleBar` (sidebar head), sidebar column, pane header, active project group, chosen row (`sidebarChosen`, `glassPill`/`liftedPill` without glass, `pillLift` fallback), hovered sidebar/tab rows, tab track, and the 7 v2 control faces (up to 16 face shaders per pack).
- Shaders reading `Time` or `Pointer` animate at up to 30 fps (`themeShaderFPS`) only while `themeShaderMoves` holds (DSK-010 still rule: Ambience Moving, Animation on, no Reduce Motion, window active and not hidden, not on battery, GPU present). `Time` advances by at most `0.1 s` per moving frame from 0 at apply; while still, `Time` freezes, `Pointer.z`/`w` are `0`, and GoRex requests no frames.

### Gate every shader on six load-time checks before drawing

All six checks run asynchronously on the `loadArt` goroutine (windows draw flat colors until done); a panic drops the slot, results store only if the theme is still selected under one lock, and failures log in English plus a localized warning on the Extensions page ("Theme shader not used: …" or "Theme shader note: …").

1. **Compile**: `shader.Compile` with recover; source ≤16 KiB; entry point must be `Fragment`; rejecting `backdropAt`/`backdropSample` (`readsBackdrop`) prevents reading terminal text.
2. **Loops**: every `for` loop has constant bounds and total per-pixel runs ≤256 via `(*shader.Shader).LoopRuns` (si-mods/mygo#45; e.g., 8 inside 4 = 36). Dynamic bounds, mutated counters, stalled float counters, or recursion fail.
3. **Uniforms**: every uniform matches the API table, `params`, or v2 declarations; wrong types, unknown `Seed<Name>`, or params targeting API uniforms fail.
4. **Cost**: CPU `ui.Render` at 64×64 px across `Time` `{0, 1.7, 37, 600, 3599}`, `Window` `{64×64, 1280×800, 3840×2160}`, `Origin` `{0,0; 900,500}`, fastest of 3 runs on the slowest sample; ratio >8× the built-in `background` fails. In v2, layer costs sum per slot.
5. **Face contrast**: 96×32 px in both appearances across `Time` `{0, 1, 2, 3, 37, 600, 3599}`, `Origin` `{0,0; 900,500; 200,40}`, `Window` `{1280×800, 3840×2160}`. Inside `faceTextInset` (4 DIPs L/R, 2 DIPs T/B, allowing edge borders/stitches), every pixel (composited over `panel` if alpha <1) must meet 4.5:1 for `text` and 3:1 for `textMuted` against the flat color's ladder.
6. **Sidebar band contrast**: 1280×800 at 1/8 scale (`sidebarWidthIn(1280)`, 160 px scaled via transform) over `bgBottom` at `Time` `{0, 37, 3599}`; `text` ≥4.5:1 and `textMuted` ≥3:1 (skipped per appearance when `sideBar.background` is opaque).

- **API v2 param-range variants**: checks 4–6 run on variant 1 (manifest + defaults, `allSamples`), then one-layer-at-a-time variants (`fewSamples`: check 4 at `Time=0, 1280×800, 0,0` re-timed fastest of 3 if over 8×; check 5 at `Time=0, 1280×800`, 3 origins; check 6 at `Time=0`): each `number` min/max, flipped `toggle`, `point` `(0,0)`/`(1,1)`, and for `Pointer` shaders `z=0`, center `(z=1,w=1)`, top-left `(z=1)`, plus sidebar center for `background`. Identical variants skip, and only the varied layer re-times cost.
- **Measured load cost** (`BenchmarkThemeShaderChecks`, Windows Intel Core i9-12900, 3×10 runs; Mac unmeasured): v1 (1 bg + 4 faces) takes 230–520 ms (target 200 ms); v2 with 8 params/slot (17 variants) took 10.3 s with `allSamples` and 2.8 s with `fewSamples` (3.3 s with 2-layer bg; target 2 s). Because checks run off-thread while flat colors draw, they delay shaders, not the window. Sampling cannot prove every input, so the 256-loop and 16 KiB limits remain hard bounds.

### Scale chrome metrics, override glass, and guarantee face contrast

| Metric key | Range / default | Effect |
| --- | --- | --- |
| `radius` | `0..1`, default `1` | Scales `tokens.go` radii (`radiusS`–`radiusXXL`, `radiusTile`), `capsule`, `pillRadius`, `cardR`, and stock `ui.Theme.Radius` (9 window, 14 Settings); `concentric` runs after; window corners and cached `drawTileImage` tiles stay unchanged |
| `border` | `0`, `1`, or `2` DIP | Width of pane card, panel, field, popover, menu, dialog, and frost borders (`k.panelBorder`) |
| `font` | Up to 4 names (`system`, `rounded`, `mono`) | Chrome `uiFont` family (type ramp unchanged; terminal/`monoFamily` unchanged); first installed wins with system fallback; `mono` is bundled JetBrains Mono; `rounded` is macOS system rounded (MyGo M1), falls through elsewhere |
| `shadow.scale` | `0..2`, default `1` | Multiplies offset and blur of `raisedShadow`, `toastShadow`, `popoverShadow`, `dialogShadow` |
| `shadow.hard` | `bool`, default `false` | Sets shadow blur to `0` for hard paper-style offsets |

- **Glass override**: top-level `glass` (`true`/`false`) overrides `noGlass` via `glassOn`/`windowGlass` without writing to `settings.json`, disables the Settings switch with "Set by the theme <name>", and applies live via `applyGlass` (Windows windows opened without material need reopen per `DESIGN.md`). Reduce Transparency keeps its effect. Both probes set `"glass": false`.
- **Space tint override**: top-level `spaceTint` (`true`/`false`, default `true` when omitted) decides whether a Space's color tints the window palette (background gradient, tint, `tabActive`, `accent` ladder, `panelSel`). When `false`, Space color does not override the active theme's palette in either the main window or the settings window (Space swatch dots in the space switcher remain unchanged). Non-boolean values drop with a warning `"spaceTint: not true or false"`.
- **New roles** (added to the 5 existing `sideBar.*` faces; unset roles draw nothing new; `sidebar.colorCustomizations` stays `sideBar.*`-only):

| Role | Kind | Target |
| --- | --- | --- |
| `titleBar.background` | Face | Title bar row (`titleH`) |
| `sideBar.background` | Face | Sidebar column under rows |
| `paneHeader.background` | Face | Terminal and note pane headers (`headerColors`; browser/float keep theirs) |
| `button.background` | Face | Standalone buttons (`State` in v2); flat fallback sets widget `Accent`/`AccentText` (primary buttons, switches, radios; not segments, focus ring, selection, or menu highlight) |
| `dropdown.background`, `segmented.background` | Face | `Select` button; `Segmented` segments (`State.z` selected) |
| `windowControl.background`, `windowControl.closeBackground` | Face | Title bar min/max and close buttons |
| `checkbox.background`, `radio.background` | Face | `Checkbox`/`CheckboxState`/`CheckboxGroup` box; `Radio` circle |
| `pane.border`, `window.border` | Color | Pane card border (focused and unfocused; shadow shows focus); outer window border |
| `menu.background`, `menu.border` | Color | Drawn menu panel background; menu border and separator |
| `scrollbar.track`, `scrollbar.thumb`, `scrollbar.hover`, `scrollbar.active` | Color | Scrollbar track and thumb states |

- **Guaranteed contrast (`faceLadder` in `style.go`)**: under a theme (no-theme keeps DSK-008 via `TestThemeNoneKeepsPalettes`), a face over `panel` picks the first ladder meeting 4.5:1 `text` and 3:1 `textMuted`: (1) theme's matching-lightness ladder, (2) theme's other ladder, (3) built-in matching ladder (`lightColors`/`darkColors`), (4) built-in other ladder, (5) generated `inkLadder` (white/black `text`, `textMuted` at least alpha ≥0.72 keeping 3:1; e.g., `#2876c8` gets white since dark ladder `#f2f2f7` is 4.2:1). Nested faces re-pair (`pillColors` on active tab/row where system glass is absent); popovers/menus opened from a face keep the window ladder.

### Raise pack asset caps for 2048 px shaders while holding 48 MiB decoded memory

| Item | DSK-010 | DSK-012 |
| --- | --- | --- |
| Formats | PNG, GIF, APNG | Adds `.kage` (UTF-8, no NUL, ≤16 KiB) |
| Asset names | 16 | 24 |
| Shader-only still image | 1024 px, 1 MiB | 2048 px, 2 MiB (sharp on 2560 px windows) |
| Pack size / decoded memory | 4 MiB / 48 MiB | 8 MiB / 48 MiB (unchanged; 3× 2048² fills it) |

### Port the two probe themes within these capability boundaries

| Probe feature | Blue Window | Potion Workshop |
| --- | --- | --- |
| Palette & faces | Light-only seeds; `faces` gradients on title bar, sidebar, chosen row, pane header, buttons | Light/dark seeds; `background` grain/fibers + paper `faces` with stitched/torn edges |
| Wallpaper / hero / motes | `background` wallpaper (`image0`, cover at 0.2) + robot hero in free area | `background` hero (focus `0.27, 0.56`) + soft gold motes layer |
| Metrics & glass | `radius: 0.2`, `border: 1` blue, `["Tahoma","Segoe UI","system"]`, `shadow.scale: 0.5`, `glass: false` | `radius: 0.5`, `border: 1` brown 26%, `["rounded","system"]`, `shadow: {scale:1, hard:true}`, `glass: false` |
| Omitted | Brand (#1120), status/quote ticker (dropped), toolbar/rail/friend list (structure) | Brand (#1120), status/quote ticker (dropped), rotated notes (structure) |

- **Known limits**: tiled panes cover most of a background hero (Potion Workshop looks closest to its preview on an empty page); macOS glass pills skip face shaders; packs omitting `glass` show moving backgrounds through translucent terminals (`termOpacity` 0.8) unless user sets Ambience Still/Off; GPU frame time is unmeasured; Codex copy changes to GoRex/neutral text.

### Code

- `internal/theme/theme.go`, `internal/theme/metrics.go` & `internal/theme/shaders.go`: parse `shaders` (`ShaderAPI1`/`ShaderAPI2`, `ShaderSlot`, `ShaderLayer`, `parseSlot`, `ParseShaderSource`, `ParamDecl`, `apiUniformsV2`, `CheckUniforms`, `ResolveParams`), `metrics`, `glass`, `spaceTint`, `description`, `Kage` format, and role allowlist.
- `themeshader.go`: compile (`compileLayer`), load checks (`slotEnv`, `layerCost`, `costLimit`, `checkSlot`, `rangeVariants`), GPU draw (`draw`, `paintFace`, `faceMaterialOf`, `faceShader.PaintMaterial`), per-window pointer/clock (`tickShaders`, `shaderWindow`, `windowShader`, `shaderClock`, `themeLayer.pointerAt`).
- `style.go`, `space.go`, `tokens.go`, `menus.go`: `paintBackground` background slot, `faceLadder`/`inkLadder`/`pillColors`, `themeSpaceTint`, `k.radius(...)` & shadow helpers (`TestDesignTokens` forbids bare tokens), `uiFont` from atomic `palettes`.

## Failure modes

- **Shader fails compile, loop, uniform, cost, or contrast check**: slot is dropped (whole slot dropped in v2 multi-layer), flat theme color draws instead, and Extensions page displays a localized warning with English detail.
- **CPU renderer**: theme shaders never execute; every slot falls back to flat colors.
- **Theme switched mid-check**: async `loadArt` goroutine checks selection under one lock and discards stale results.
- **GPU driver bug on shader compilation**: registry CI tests shaders on D3D11, Metal, and OpenGL; local packs (`gorex pack install <folder>`) skip CI at the user's risk.
- **Glass enabled on Windows after opening without material**: flat background draws until window reopens.

## Alternatives

- **Kage vs GLSL**: Kage chosen, because MyGo compiles it to Metal/D3D11/OpenGL/WebGL 2/CPU without C++ translators (glslang/SPIRV-Cross).
- **Shader slots vs per-effect manifest keys**: shader slots chosen, because per-effect keys (DSK-010) multiply parsers and caps with every theme.
- **CPU interpreter cost ratio vs live GPU timer**: interpreter ratio chosen, because MyGo exposes no GPU timer and the ratio is deterministic and testable.
- **Declarations in shader vs manifest (v2)**: `//gorex:param` in shader chosen, because the shader owns uniform semantics and moves between packs as one file.
- **Rejected**: shaders over panes (hurts terminal legibility); backdrop-reading / Figma effect shaders (exposes terminal text and needs offscreen window texture); bundled font files (Non-goals); built-in shader library (violates DSK-008 no-looks rule); per-theme user budget (Ambience Moving/Still/Off suffices).

## Security

- Replaces DSK-008 "A theme manifest is data": packs may carry Kage shaders, which have no file, network, clock, or syscall access and output only pixel colors.
- Inputs are strictly API uniforms, params, and pack images; `readsBackdrop` blocks reading terminal text or other apps' pixels.
- Constant-bound ≤256-run loops and the 8× cost check prevent GPU hangs; the still rule and Ambience setting stop frames on slow drivers.
- Registry CI compiles and draws listed shaders on D3D11, Metal, and OpenGL; local packs run load checks without CI. Shaders cannot display text, open links, run commands, or write settings. All DSK-008/DSK-010 path, pinned `ref`, no-URL, and byte-cap rules remain.

## Migration

- `shaders`, `metrics`, `glass`, `spaceTint`, `description`, and new roles are optional with defaults; manifests without them render byte-identically (`TestThemeNoneKeepsPalettes`).
- Older builds drop unknown keys/roles with warnings (ignoring `spaceTint` and falling back to existing Space tint behavior), drop `.kage` and >1024 px / >4 MiB / >16-name assets (`internal/theme/assets.go`), and keep flat colors and DSK-010 layers.
- No settings key changes (`docs/irreversible.md` does not apply). Builds supporting v2 keep reading v1 for at least one year; v1-only builds drop v2 `shaders` with "not an API this build knows".

## Tests

- **Parse & metrics**: `TestParseShaders`, `TestParseMetrics`, `TestParseDescription`, `TestThemeDescription`, `TestThemeMetrics`, `TestDesignTokens`, `TestThemeGlass`, `TestThemeSpaceTint`, `TestThemeLayers`, `TestParseDrops`.
- **Checks & contrast**: `TestThemeShaderChecks`, `TestThemeShaderSwitch`, `TestShaderUniforms`, `TestShaderAssets`, `TestFaceShaderContrast`, `TestFaceLadderLightOnly`, `TestFaceShaderInset`.
- **Runtime**: `TestBackgroundShader`, `TestThemeBackgroundShader`, `TestThemeShaderCPU`, `TestThemeShaderStill`, `TestThemeShaderFaceTime`.
- **API v2**: `TestShaderDeclarations`, `TestParseShadersV2`, `TestThemeShaderBindings`, `TestThemeShaderRange`, `TestParseShaderLayers`, `TestThemeShaderLayers`, `TestThemeShaderPointer`, MyGo `TestWatchPointer`.
- **Visual**: `GOREX_DEBUG` screenshots of both packs (light/dark, tiled/canvas/empty, glass on/off) beside probe `preview.png`. No `docs/invariants.md` item covers themes.

## Phases

1. **Metrics, roles, and glass** (built): `metrics`, 5 flat roles, `k.radius`/shadows, font list + MyGo M1 `rounded`, `glass` key.
2. **Shader runtime** (built): MyGo M2 loop bounds, `.kage` assets, API v1, `background`/`faces`, 6 load checks, raised asset caps, CPU fallback, Windows benchmark.
3. **Ambient slot**: dropped (User decisions, 5).
4. **Mascot and ticker**: dropped (DSK-010 User decisions, 8).
5. **Two packs** (built, v0.2.0 in own repos): `si-mods/gorex-theme-blue-window` and `si-mods/gorex-theme-potion-workshop`, pinned `ref` in registry, new art, probe names.
6. **Shader API version 2** (built): declared params + range checks, layer stacks, `Pointer` uniform, and packs updated to v2.

## User decisions

1. **Probe art license (2026-11-24)**: packs ship new GoRex-made art in the probes' style, never images from `freestylefly/codex-themes`.
2. **Glass (2026-11-24)**: themes may override `noGlass` (replaces DSK-008 rule).
3. **Pack names (2026-11-24)**: keep "Blue Window" and "Potion Workshop"; credit `codex-themes` and its repo URL in description and `NOTICE` without implying endorsement.
4. **Local shader packs (2026-11-24)**: `gorex pack install <folder>` allows shaders from phase 2 under load checks (no registry CI).
5. **Ambient slot dropped (2026-11-25)**: both packs set `glass: false` and draw motion in `background`; a 640×400 CPU test at `Time` 0/1.5/3/4.5 s showed at most 14/255 change over 0.3%–7% of terminal area (real GPU window unmeasured), and Ambience Still/Off stops motion. A later doc can add `ambient` clipped outside panes/floats if needed.
