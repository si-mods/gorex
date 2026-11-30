---
name: DSK-010
description: "History: a theme pack's assets folder, pinned ref and appearance.ambience stay; the glows, watermark, swimming sprites and brand row it built are removed, and its mascot and ticker were never built. Use when you change the asset install of theme packs or the ambience setting, or need why GoRex draws no built-in theme look."
metadata:
  created: "2026-11-24"
  updated: "2026-11-30"
---

# DSK-010: Theme assets and ambience

Status: superseded. The asset install of phase 1 (#1083) stays: `assets`, the `<id>.assets` folder, and the pinned `ref`, which theme shaders read ([DSK-012](DSK-012-theme-shaders.md)). So does `appearance.ambience`, which now turns theme shaders off and still. The glows, still images, sprites, and brand row of phases 1 and 2 (#1083, #1099) were removed by #1120 under [DSK-008](DSK-008-theme.md) Non-goals (User decisions, 9). Phase 3 (mascot and ticker) was dropped (User decisions, 8).

This doc originally aimed to port `dafy-whale-theme` ("蓝色大肥鱼") to GoRex using declarative ambience layers, a mascot, a brand row, and a quote ticker. Only the asset pipeline, pinned-commit registry install, `appearance.ambience` still rule, and the no-built-in-looks decisions remain active; everything else (`ambience`, `brand`, `mascot`, `ticker`, sprite sheets, SVG assets, `appearance.mascot`) is gone from the code.

## Problem

Before phase 1 (#1083), `theme.Install` copied only `theme.json` to `<config>/themes/<id>.json`, so theme packs could not bundle images or other assets, registry installs cloned the mutable default branch instead of a reviewed commit, and GoRex had no setting to freeze or disable theme motion.

## Design (what stays in `main`)

```text
registry index.json (repo + 40-char ref)
      │
      ▼ iconpack.Checkout (shallow fetch exact ref, verify HEAD)
theme.Install -> <config>/themes/<id>.json + <config>/themes/<id>.assets/
      │
      ▼ internal/theme/assets.go (Lstat, byte cap, header check, async decode)
DSK-012 theme shaders + appearance.ambience (Moving / Still / Off)
```

### Install pack assets into `<id>.assets/` from a pinned 40-char commit `ref`

- A third-party theme pack lives in its own public git repo (`theme.json`, `assets/`, `LICENSE`, `NOTICE`); neither `gorex` nor `gorex-registry` stores third-party assets.
- `theme.Install` copies `theme.json` to `<config>/themes/<id>.json` and named `assets` to `<config>/themes/<id>.assets/` via temp folder + rename (names ending in `.json` are refused; `theme.List` reads `.json` only; `theme.Remove` deletes both).
- Registry `themes` entries with an external `repo` require a 40-hex-char commit `ref` (no tags; first-party packs in `gorex-registry` using `subdir` need no `ref`). `iconpack.Checkout` runs `git fetch --depth 1 origin <ref>` + detached checkout and verifies `HEAD == ref`, failing with no fallback on mismatch.
- Registry CI (`si-mods/gorex-registry#6`) clones each external pack at `ref` and validates caps, formats, manifest references, `NOTICE`, and license files. GoRex enforces the same caps locally at install and load (`gorex pack install <folder>` has only GoRex's check).

### Validate asset paths, headers, and memory caps before decoding

- `internal/theme/assets.go` opens each file with `os.Lstat` (regular file only, no symlinks; asset names use letters, digits, `-`, `_`; file names obey `theme.ValidName` with no path separators, `..`, drive letters, or `://`).
- The loader reads up to the byte cap, inspects headers (`image.DecodeConfig` for PNG, logical screen/block count for GIF, `acTL` for APNG) before decoding on a goroutine with panic recovery, and drops bad assets with a warning so the rest of the theme loads.
- Original DSK-010 caps (manifest 64 KiB, 16 names, 1 MiB/file, 4 MiB/pack, 1024 px still, 512 px / 64-frame / 16 MiB animated, 48 MiB decoded per theme) were extended by [DSK-012](DSK-012-theme-shaders.md) to 24 names, `.kage` (16 KiB), 2048 px / 2 MiB shader images, and 8 MiB/pack while keeping 48 MiB decoded memory. Optional MyGo M1 (`ui.DecodeLimits`) was never required because GoRex checks headers first.

### Freeze or disable theme shaders with `appearance.ambience` and the still rule

- `appearance.ambience` in `settings.json` takes `""` (Moving), `"still"`, or `"off"` — with no control on the Extensions page (User decisions, 5). **Toggle Theme Ambience** (`appearance.ambience.toggle`) and the sidebar button toggle between `"off"` and the prior in-memory mode (Moving or Still; defaults to Moving after restart) whenever the theme has a background shader or a moving shader.
- **Still rule** (now shared by [DSK-012](DSK-012-theme-shaders.md) `themeShaderMoves`): motion freezes at its last frame and requests no frames when Ambience is Still, Animation is Off, OS Reduce Motion is on (`motion(c)` is nil), the window is inactive (`Context.WindowActive`) or hidden (`Context.WindowHidden`), the device is on battery (`mygo.Power.IsOnBattery`, polled at most every 10 s), or the CPU renderer is active (`!Painter.Accelerated`).
- **Off**: draws the built-in background instead of the theme's background shader and stops all shader motion.

### Code

- `internal/theme/theme.go` & `internal/theme/assets.go`: asset manifest parsing, path/header/cap validation, and async decoding.
- `theme.Install` / `theme.Remove` / `theme.List` and `iconpack.Checkout`: `<id>.assets/` lifecycle and pinned `ref` checkout.
- `settings.go`, `commands.go`, `sidebar.go`: `appearance.ambience` setting, `appearance.ambience.toggle`, and sidebar toggle button.

## Failure modes

- **Bad asset or decompression bomb**: rejected at `Lstat`/header check or recovered on decode goroutine; asset drops with a warning and theme colors still load.
- **Unreachable or mismatched `ref` at install**: `iconpack.Checkout` fails the install without falling back to the default branch.
- **Orphaned `<id>.assets/` from an older build**: newer builds clean up asset folders lacking a manifest during install or remove (never during list).

## Alternatives (retained context)

- **Pinned 40-char commit `ref` vs tags/default branch**: commit `ref` chosen, because pack owners can move tags or push unreviewed commits after registry review.
- **Local pack assets vs remote URLs / install-time fetch**: local pack assets chosen, because remote URLs leak IPs, fail offline, and bypass license review.
- **Theme-owned shaders vs built-in glows/sprites/mascot/ticker**: shaders ([DSK-012](DSK-012-theme-shaders.md)) chosen, because fixed built-in looks hard-code style with knobs instead of giving capabilities (User decisions 6, 8, 9).

## Security

- Packs carry data, images, and ([DSK-012](DSK-012-theme-shaders.md)) sandboxed shaders — never URLs, runtime network requests, or scripts.
- Strict file-name checks, `os.Lstat`, byte/dimension/frame caps, panic recovery, and pinned `ref` checkouts bound install and decode risk.
- Registry packs require redistributable licenses and a `NOTICE` file. (For the original `si-mods/gorex-theme-dafy-whale` probe: MIT whale art from `1190fasheqi/dafeiyu-pet` and downscaled ≤256 px fish PNGs from `YunYueSama/codex-deepseek-pet` under "大肥鱼项目署名许可 1.0" with `LICENSE-fish.txt` and `NOTICE` credit were accepted; unlicensed GIFs, unverified `meme_dafeiyu.png`, and DeepSeek's trademark logo were excluded.)

## Migration

- **Removal (#1120)**: the parser drops `ambience`, `brand`, `mascot`, `ticker`, sprite-sheet asset objects, and SVG assets with warnings; colors, valid assets, and shaders still load. `appearance.mascot` is ignored on load and dropped on next save.
- **Older builds**: ignore `assets`, `ref` (cloning default branch for `theme.json` only), and `appearance.ambience` (dropping it on save); `theme.List` skips `<id>.assets/`.

## Tests

- **Active**: `TestAssetLimits` (paths, symlinks, byte/pixel/frame caps, crafted headers), `TestInstallThemeAssets`, `TestPackInstallTheme`, `TestCheckoutRef` (exact SHA, no fallback), `TestParseText`, `TestAmbienceStill`, `TestAmbienceSettings`, and registry CI (`si-mods/gorex-registry#6`).
- **Removed with #1120**: tests for glows, free region, sidebar sprite cap, sprite paths, brand row, mascot, and ticker.

## Phases

1. **Assets and still layers** (built #1083; registry CI `si-mods/gorex-registry#6`): asset install/caps, pinned `ref`, `appearance.ambience` (stay); glows, still images, brand row (removed #1120).
2. **Moving layers** (built #1099; sprites removed #1120): still rule, toggle button/command (stay); sprites measured 7.2%–9.5% CPU at 20 fps (11.0%–11.4% at 30 fps) on Windows 1920×1032 due to `IDXGISwapChain1::Present1` cost.
3. **Mascot and ticker**: dropped (User decisions, 8).
4. **Dafy Whale pack**: external repo `si-mods/gorex-theme-dafy-whale` (not in gorex or registry).

## User decisions

Decisions 1–4 were made 2026-11-24, 5 on #1083, 6 on #1099, and 7–9 on 2026-11-25 (referenced by [DSK-008](DSK-008-theme.md) and [DSK-012](DSK-012-theme-shaders.md)):

1. **Mascot without sidebar**: hidden when sidebar is hidden or tabs are on top (phase 3 later dropped).
2. **Motion behind sidebar**: originally capped at alpha 0.12 with 4.5:1/3:1 contrast check (sprites later removed).
3. **Fish sprites**: allowed `fish_idle.png`/`fish_happy.png` from `YunYueSama/codex-deepseek-pet` with full "大肥鱼项目署名许可 1.0" text, credit, and accepted character-design residual risk.
4. **Battery**: animations freeze on battery.
5. **No switches on Extensions page**: `appearance.ambience` stays in `settings.json` (plus sidebar button / command palette), with no Extensions page control.
6. **No built-in particle look**: GoRex ships no bubble/particle shader; particles come from theme shaders ([DSK-012](DSK-012-theme-shaders.md)); `ambience.particles` drops with a warning.
7. **Phase 2 over idle CPU budget**: merged at 20 fps without tuning `Present1` cost or changing MyGo.
8. **No mascot or ticker**: phase 3 dropped because fixed bob/bubbles/fade hard-code a look and behavior; parser drops `mascot` and `ticker` with warnings.
9. **No built-in looks**: removed glows, watermark, brand row, and sprites (#1120) as hard-coded looks, establishing the rule in [DSK-008](DSK-008-theme.md) Non-goals; kept asset install, pinned `ref`, and `appearance.ambience` for [DSK-012](DSK-012-theme-shaders.md).
