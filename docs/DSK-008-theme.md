---
name: DSK-008
description: "A theme framework for the desktop chrome: color seeds derive semantic roles, and every face resolves with its text colors as one value. Use when you change the palette, add a surface role, ship theme packs, or pair a theme with terminal colors."
metadata:
  created: "2026-11-23"
  updated: "2026-11-30"
---

# DSK-008: Desktop theme framework

Status: built (#1065, #1067, #1074). Phase 4, the terminal key, is in review.

This doc decides the theming model for desktop chrome (sidebar, pane cards, dialogs, menus). It extends `DESIGN.md` palette rules and [DSK-007](DSK-007-sidebar-style.md) settings keys, drawing its three-layer structure and material/ink model from Vibe Design Tips (tip 010, liquid glass). It replaces no doc.

## Problem

`style.go` stores 48 literal colors in `lightColors` and `darkColors` with no link between a face and the text drawn on it. Only `headerColors` flips text lightness when a pane card has the opposite appearance. Under [DSK-007](DSK-007-sidebar-style.md), setting `sidebar.selection` to `"fill"` and overriding `tabActive` to a light color in a dark window leaves light text unreadable on a light face. Raw literals also hide ink alpha rules, forcing theme authors to write 48 values instead of 31 seeds.

## Goal

- Derive the desktop palette from **31 seeds** per appearance plus fixed ink rules, keeping the built-in look byte-identical.
- Resolve every **surface role** as one value (`face` + text ladder) so components cannot pair unreadable text with a face.
- Represent themes as JSON manifests installable from the registry or local folders, with optional `sidebar` and Ghostty `terminal` keys.
- Migrate [DSK-007](DSK-007-sidebar-style.md) `sidebar.colorCustomizations` tokens into VS Code-style role names automatically.

## Non-goals

- **Terminal palette definitions**: terminal colors stay in Ghostty themes (`terminal.theme` per [DSK-009](DSK-009-terminal-settings.md)); manifests only name a Ghostty theme per appearance.
- **Glass control**: originally a user setting (`noGlass`), now replaced by [DSK-012](DSK-012-theme-shaders.md) so themes can override glass on or off.
- **Built-in theme looks**: GoRex ships capabilities (seeds, roles, assets, theme shaders in [DSK-012](DSK-012-theme-shaders.md)), never hard-coded shapes, shading, motion, or behaviors (user rule 2026-11-25, [DSK-010](DSK-010-theme-ambience.md) User decisions 6, 8, 9).
- **iOS, web client, and motion tokens**: iOS and `web/` keep their own palettes (a later WEB doc can read JSON manifests); motion tokens wait for a later phase (`animation` already stops motion).

## Design

```text
Layer 1: Built-in seeds (31/appearance) ──► derive() ──► 48-field colors
Layer 2: Theme manifest seeds ───────────┘                 │
Layer 3: Theme manifest roles ─────────────────────────────┼──► applyTheme() (atomic palettes)
Layer 4: User *.colorCustomizations ───────────────────────┘        │
                                                                    ▼
                                               surface(k, role) -> {face, text ladder}
```

### Layer four resolution levels without changing the built-in look

- A theme manifest (`<config>/themes/<name>.json`, selected by `appearance.theme` or Settings > Extensions > Window Theme; empty means built-in) sets partial `seeds`, `roles` (hex or `{"light","dark"}`), optional `terminal`, and optional `sidebar` (`rowHeight`, `indent`, `tabIndent`, `fontSize`, `groupPadding`, `groupBy`, `groupBackground`, `icons`, `selection`).
- Color resolution layers in order, each overwriting the previous: (1) built-in seeds, (2) theme seeds, (3) theme roles, (4) user `sidebar.colorCustomizations` (and future `*.colorCustomizations`). `sidebar.*` metrics layer similarly: code constant -> theme `sidebar` -> user `settings.json`.
- `appearance` keeps its light/dark/system meaning while Ghostty theme selection moves to `terminal.theme` ([DSK-009](DSK-009-terminal-settings.md)). `applyTheme` publishes both appearances through one atomic `palettes` pointer and drops palette-keyed caches (`menuStyleOf`, `spaceColors`), so themes apply live with no restart.

### Derive 17 ink roles from 31 seeds per appearance

- 31 explicit seeds per appearance preserve exact built-in colors (including near-equal values like dark `surface` vs `panel` that differ by 1 in blue, and plum-tinted light shadows/backdrops):

| Group | Seeds |
| --- | --- |
| Window gradient | `bgTop`, `bgMid`, `bgLow`, `bgBottom`, `bgTint` |
| Text ladder | `text`, `textMuted`, `textFaint`, `iconMuted`, `emptyMark` |
| Status | `busy`, `attention`, `done`, `exited`, `danger` |
| Accent | `accent`, `accentHover`, `accentPressed`, `accentText` |
| Opaque faces | `panel`, `field`, `fieldBorder`, `surface`, `surfaceHover`, `surfacePressed` |
| Tinted faces | `card`, `cardFocused`, `shadow`, `shadowFocused`, `backdrop`, `pillTint` |

- `accentText` is an explicit seed (white in light, `#10151c` in dark) because lightness rules fail on mid-lightness accents like Ayu Light (`#f29718`, 2.28:1 with white).
- `derive(seeds)` computes 17 ink roles using `lightInk`/`darkInk` alpha constants chosen by `isDark(panel)` (contrast ink is black on light, white on dark; step 0 is `ui.Transparent`):
  - Contrast ink: `hover`, `pressed`, `tabHover`, `tabSep`, `groupFace`, `panelBorder`.
  - White ink: `cardBorder`, `cardBorderFocused`, `track`, `trackBorder`, `tabActive`, `pillFace`, `pillShadow`, `pillLift`.
  - Black / seed ink: `liftShadow` (black), `panelGlass` (`panel` alpha), `panelSel` (`accent` alpha); material `hover` brightens the tint with no shadow.
- Radii (`radiusS`–`radiusXL`) stay constants in `tokens.go` (scaled later by [DSK-012](DSK-012-theme-shaders.md)), and nested corners keep `concentric(outer, inset)` clamped at `>= 0`.

### Resolve every face with its text ladder as one value

- Callers ask `surface(k, role)` for a face plus its paired text ladder (`text`, `textMuted`, `textFaint`, `iconMuted`) instead of reading raw fields. When a face's lightness (composited over `panel` if translucent) differs from the palette, the resolver returns the other appearance's ladder (`headerColors` joins this path).
- Under a theme, [DSK-012](DSK-012-theme-shaders.md) extends pairing to guarantee 4.5:1 `text` and 3:1 `textMuted` contrast (theme matching -> theme other -> built-in matching -> built-in other -> generated ink); without a theme, the built-in pairing rule stays unchanged.
- Opaque faces and translucent materials are distinct: materials pair with fixed black/white ink (86%/60% black on light, 94%/64% white on dark), reading backdrop lightness only when it is a palette color and using dense theme ink over live backdrops (never pixel-sampling, so ink never flickers). User overrides must be opaque faces.
- `ui.Preferences.ReduceTransparency` makes faces over system materials or live backdrops opaque, but leaves the five sidebar faces unchanged because they sit on GoRex's opaque painted gradient (`colorsOf` does not read the flag).

### Rename DSK-007 sidebar tokens to VS Code-style role names

- Manifests and `*.colorCustomizations` use `<area>.<property>` names mapped through one allowlist in `internal/theme` (`seedField`, `roleField` in `style.go`):

| DSK-007 token | Role name |
| --- | --- |
| `groupFace` | `sideBar.activeGroupBackground` |
| `pillLift` | `sideBar.activeGroupTabBackground` |
| `liftShadow` | `sideBar.activeGroupTabShadow` |
| `track` | `sideBar.trackBackground` |
| `tabSep` | `sideBar.tabSeparator` |
| `tabHover` | `sideBar.tabHoverBackground` |
| `tabActive` | `sideBar.tabActiveBackground` |

### Pair a Ghostty terminal theme per appearance under user overrides

- Optional `terminal: {"light": "<name>", "dark": "<name>"}` names shipped or user-folder Ghostty themes, passed as Ghostty's `light:<name>,dark:<name>` pair so terminals follow window appearance without forcing it (an omitted appearance uses GoRex's own terminal colors).
- Precedence (highest first): (1) user `terminal.theme` ([DSK-009](DSK-009-terminal-settings.md)), (2) theme manifest `terminal`, (3) Ghostty config theme/colors, (4) GoRex defaults. Applying a theme updates all open panes live and displays the active pair on the Follow Ghostty card.

### Code

- `style.go`: `seeds`, `derive(seeds) colors`, `surface(k, role)`, `headerColors`, `applyTheme` (atomic `palettes`), `colorsOf`, `ladderOf`, `seedField`, `roleField`.
- `internal/theme`: manifest parser, validator, allowlists, and `theme.ColorFor` shared by `checkSidebarColors` and `sidebarPalette`.
- `settings.go`: `appearance.theme`, `loadTheme`, `migrateSettings` (renames DSK-007 tokens).
- Registry & CLI: `index.json` `themes` array (`"kind": "theme"`, ignored by older builds reading only `packs`); `gorex pack install <id|folder>` via `iconpack.Checkout` writes `<config>/themes/<id>.json` plus an install record in `<config>/themes/<id>.assets/` for Extensions updates ([MOD-012](MOD-012-program-icon-packs.md)).

## Alternatives

- **Paired `surface(k, role)` vs flat palette or CSS-variable overrides**: paired resolver chosen, because separate face/text tokens allow unreadable combinations and require 48 raw values.
- **Lightness-aware pairing vs one fixed pairing per appearance**: lightness check chosen, because dark terminals in light windows are supported.
- **Named Ghostty themes vs 22 terminal colors in manifest**: Ghostty names chosen, because Ghostty ships 800+ tested palettes already exposed in the picker.
- **User `terminal.theme` over manifest `terminal`**: user wins, because explicit user configuration must not be overridden by a chrome pack.
- **Palette-based ink vs pixel sampling**: palette-based ink chosen, because frame reads are expensive and sampled ink flickers near the flip point.
- **Glass override**: originally rejected here for draw cost, later reversed by [DSK-012](DSK-012-theme-shaders.md).

## Security

- Originally data-only (hex values and names, ≤64 KiB manifest); [DSK-012](DSK-012-theme-shaders.md) extends packs with sandboxed shaders.
- Theme names allow only letters, digits, `-`, `_`, `.` (confining `appearance.theme` to `<config>/themes`). Terminal theme names forbid `/`, `\`, `,`, `"`, and control chars (≤64 bytes) and must appear in Ghostty's known theme list, preventing Windows device names like `CON`.
- Unknown keys, seeds, roles, and bad colors drop with warnings without crashing startup.

## Migration

- Built-in seeds reproduce `lightColors` and `darkColors` byte-for-byte.
- `migrateSettings` backs up `settings.json.bak` ([DSK-009](DSK-009-terminal-settings.md)) and renames DSK-007 tokens in `sidebar.colorCustomizations` to role names (preserving exact values; role name wins if both exist; hand-edited legacy tokens migrate on next load).
- Older builds drop unknown role names, `terminal` key, and `appearance.theme` (dropping `appearance.theme` on save) with warnings and fall back safely to built-in colors.

## Tests

- **Derivation & layers**: `TestDeriveKeepsPalettes`, `TestThemeNoneKeepsPalettes`, `TestThemeLayers`, `TestThemeAccentText`, `TestReduceTransparency`.
- **Pairing & migration**: light `sideBar.tabActiveBackground` in dark window gets dark text; live-backdrop material gets dense ink; DSK-007 token migration preserves exact values and prefers role name when both exist.
- **Manifest, terminal & install**: `TestParseDrops`, `TestParseFails`, `TestSettingsTerminalAndAppearanceTheme`, `TestPackInstallTheme`, `TestInstall`, `TestIconPacksSettingsView` ([MOD-012](MOD-012-program-icon-packs.md)), `TestParseTerminal`, `TestThemeTerminalKnown`, `TestThemeTerminal`, `TestUseThemeTerminal`. No `docs/invariants.md` item covers the palette.

## Phases

1. **Pairing** (built, #1065): `surface` resolver on chosen/hovered/active-group sidebar rows (excluding system glass pills, tab track, separators/shadows); DSK-007 token rename and migration.
2. **Seeds** (built, #1067): `derive` replaces literals (17 derived ink roles, 30 -> 31 seeds after `accentText`), byte-exact.
3. **Manifest** (built, #1074): `internal/theme`, `appearance.theme`, `themes` registry kind, Extensions page ([MOD-012](MOD-012-program-icon-packs.md)), sample `slate` pack.
4. **Terminal** (in review): optional `terminal` key below `terminal.theme`; sample `ayu` and `ayu-mirage` packs.
