---
name: EXT-001
description: "Extension packs give pane kinds. A pack holds a web page that runs in a web view of the pane and calls a scoped bridge. The Notes and Browser panes move out of the app into two registry packs. Use when you change the extension runtime, a pane kind, the bridge API or the pack format."
metadata:
  created: "2026-11-25"
  updated: "2026-11-30"
---

# EXT-001: Extension panes

Status: proposal.

This doc defines functional extension packs installed via `gorex pack install` (extending [`DSK-008`](DSK-008-theme.md) packs and [`MOD-002`](MOD-002-projects.md) panes). Each pack provides webview-backed pane kinds using a scoped bridge, moving the built-in Notes and Browser panes out of `package main` into two registry packs.

## Problem

Notes (`note.go`, `notesave.go`) and Browser (`browser.go`) are hardcoded in `package main`: `Pane` (`state.go`) carries `browser` and `note` fields checked via `!= nil` across `view.go`, `closeconfirm.go`, `teleport.go`, `paste.go`, and `commands.go`, and `layout.Node` hardcodes `Kind`/`Note`/`NoteSize`/`NotePreview`/`URL`/`ID`. Meanwhile, registry packs (`index.json`) carry only static data (icons/themes) and Lua ([`REF-002`](REF-002-lua.md)) cannot define drawn panes.

## Goal

- Support `kind: "extension"` packs in registry `index.json`, installed into `<config>/exts/<id>/` via `gorex pack install` or Settings › Extensions (Featured list, enable/remove).
- Let enabled packs register pane kinds (appearing in New Tab, Split, palette, and `gorex action run`) rendered in a trusted web view with an optional untrusted `web` slot and a permission-scoped Go bridge.
- Extract Notes (`gorex-notes`) and Browser (`gorex-browser`) into registry packs while preserving existing behavior, `notes/<id>.txt` storage, and serialized layout compatibility, showing install/enable placeholders when a pack is absent or disabled.

## Non-goals

- Moving the infinite canvas out of `package main` (it is a native tab layout mode, not a pane kind; a web view cannot draw terminal panes).
- Lua pane kinds, iOS/web extension rendering (remote clients see `Unavailable` placeholders), pack signing/review flow (registry packs are hand-accepted in this phase), or session/resume/teleport participation for extension panes.

## Design

```text
Pack (<config>/exts/<id>/ext.json + index.html) ──► internal/ext registry ──► Pane.ext (extPane)
                                                                                 ├── Native pane header
                                                                                 ├── Trusted web view ◄──► Extension bridge (permission-scoped)
                                                                                 └── Optional untrusted web slot (internet URLs, no bridge)
```

### Define packs declaratively in `ext.json` and host them in `extPane`

- An extension pack folder contains `ext.json`, `index.html`, and assets. Key manifest fields: `id` (folder & registry ID), `name`, `version`, `engine: "webview"`, `api: 1` (packs needing a newer bridge load disabled), `panes[]` (`kind`, `title`, `icon`, `fields`, `files` such as `["{note}.txt"]` deleted on permanent close, `opaque_tiled` default `true` / `false` for Notes, `chrome_height` over a `web` slot with `0` = header height), `storage.dir` (default `exts/<id>/data`, Notes uses `notes`), optional `slots: ["web"]`, `permissions` (`state`, `storage`, `invoke`, `web`, `env`), and `commands[]` (`placement: "tab"|"split"`, mutually exclusive `action` or `event` delivered as `ext.command`).
- `Pane.ext` (`extPane`) replaces `Pane.browser` and `Pane.note`, keeping the native pane header (title, icon, buttons) and rendering the pack's trusted `index.html` (plus an untrusted `web` slot underneath when declared, e.g. Browser puts its address bar in `chrome_height` above the web slot).
- If a layout references a kind with no enabled pack, `extPane` renders a placeholder card naming the pack with Enable or Install while preserving the node and its state intact on save.

### Expose one permission-scoped `Extension` bridge and page events

- The app binds one Go service, `Extension`, resolving caller identity via `mygo`'s `CallerPage` → web view → pane → pack, and rejecting any call outside the manifest's `permissions` or from a page without a pane.
- Page events delivered via `mygo`: `ext.state` (remote layout updates), `ext.web` (slot navigation state), and `ext.command` (command `event` string).

| Bridge call | Permission | Behavior |
| --- | --- | --- |
| `State()`, `SetState(state)` | `state` | Read/replace pane state fields (JSON, capped size) and save layout (`id` is spawn-only, read-only) |
| `ReadFile`, `WriteFile`, `DeleteFile`, `ListFiles` | `storage` | CRUD strictly jailed inside the pack's `storage.dir` under GoRex's data dir |
| `Invoke(action, args)` | `invoke` | Run a manifest-whitelisted built-in action (like Lua `gorex.invoke`) |
| `WebNavigate(url)`, `WebURL()`, `WebBack()`, `WebForward()`, `WebReload()` | `web` | Steer the untrusted `web` slot (`browserURL` rules enforced) |
| `Env()` | `env` | Return locale, appearance, and theme surface colors |

### Keep legacy layout fields for Notes and Browser and share by kind

- Notes keeps `{"kind":"note","note":"<id>","noteSize":n,"notePreview":b}`; Browser keeps `url`/`id` and adds `kind:"browser"` (ignored by older builds). Packs declare their `fields` in `ext.json` so layout serialization queries the registry instead of hardcoding switches in `state.go`.
- Server sharing (`internal/rex/layout_filter.go` `filterLayoutNode`) passes `browser` nodes with state fields and turns all other sessionless kinds into `Unavailable` (a `shareable` manifest flag waits until the server knows about packs).

### Code

- `internal/ext` (new): manifest parsing/validation, kind registry, `extPane`, `Extension` bridge, storage jail.
- `internal/iconpack`, `internal/cli/pack.go`: `KindExtension`, `extensions` array in `RegistryIndex`, install/remove/list for `<config>/exts/`.
- `state.go`, `view.go`, `commands.go`: `Pane.ext` (`paneKey` = `ext:<kind>:<node id>`), `p.kind()` dispatch, pack command registration; remove `note.go`, `notesave.go`, `browser.go` as packs land.
- `internal/rex/layout_filter.go` & `si-mods/gorex-registry`: `browser` share rule, `extensions` index, `gorex-notes` and `gorex-browser` repos.

## Failure modes

- **Pack missing, disabled, or `api` version too new**: pane renders a placeholder card offering Install/Enable (or stays disabled for newer `api`), retaining its serialized node and state on save with zero data loss.
- **Path traversal or unauthorized bridge call**: `storage.dir` and `ReadFile`/`WriteFile` reject `..` and absolute paths; calls lacking permission or a bound pane fail closed.
- **Untrusted web page attempts bridge call**: the `web` slot is an untrusted web view with no Go bridge, no permissions, and no downloads.
- **Layout downgrade check fails**: if a pre-change build cannot read a pack's layout, the pack stays uninstalled and panes show placeholders without overwriting data.

## Alternatives

This change touches saved layout format (`docs/irreversible.md`):

- **Option 1 (recommended): Keep legacy field set for `note` and `browser` (`kind:"browser"` added)**: chosen, because older builds read both panes cleanly and downgrades lose nothing; third-party kinds will use `{"kind":"ext","ext":"<pack>","state":{...}}` in a later doc.
- **Option 2: Move all ext panes to `{"kind":"ext","ext","state"}` now**: rejected, because old builds treat `kind:"ext"` as a dead terminal pane and drop `ext`/`state` on save, destroying note links and browser URLs.
- **Option 3: Write both legacy and `ext`/`state` fields**: rejected, because `layout.Node` does not preserve unknown fields on round trip and duplicating state adds complexity for no gain over Option 1.

## Security

- Trusted pack pages access only `Extension`, scoped by `CallerPage` → pane → manifest `permissions`; other origins/windows get no bridge.
- Storage calls are jailed inside `<data>/<storage.dir>` (`..` and absolute paths fail); `SetState` enforces a fixed size cap and JSON-only values.
- The `web` slot is strictly untrusted (no bridge, no downloads, `browserURL` enforced). Registry packs are hand-vetted until signing ships.

## Migration

- Zero layout migration: existing `kind:"note"` and `url` nodes load into `gorex-notes` / `gorex-browser` when installed or placeholders when absent, and `notes/*.txt` stays in place.
- Fresh installs have no Notes or Browser panes until installed from Settings › Extensions (Featured) or a placeholder card.

## Tests

- **Layout & placeholders**: round-trip `kind:"note"`, `kind:"browser"`, and `url` across old/new builds; verify missing and disabled packs render placeholders and preserve node fields on save.
- **Bridge & web slot**: verify calls from unbound pages, missing permissions, and `..` storage escapes fail; verify `WebNavigate` enforces `browserURL` and the `web` slot cannot reach the bridge.
- **Feature parity**: debug-hook tests verifying `gorex-notes` edit/preview/save to `notes/<id>.txt` and `gorex-browser` navigation, address bar, and cross-client `url` sync.

## Phases

1. **Runtime**: `internal/ext` (manifest, host, bridge, storage jail), `KindExtension` in `internal/iconpack`/`pack.go`, registry `extensions`, placeholder pane, `Pane.ext` dispatch in `state.go`/`view.go`.
2. **`gorex-notes` pack**: registry repo, manifest/page, `storage`/`state` bridge, remove `note.go` and `notesave.go`.
3. **`gorex-browser` pack**: `web` slot and bridge, `kind:"browser"`, remove `browser.go`.
4. **Cleanup**: remove `Pane.browser`/`Pane.note` and `!= nil` checks, add `docs/lessons.md` entry.

## Open questions

1. **Generic `{"kind":"ext","ext","state"}` node**: decided when the first third-party pack ships (triggers `docs/irreversible.md`).
2. **Third-party pack trust**: signing, review flow, or install prompt—decided with the first third-party pack.
3. **Custom pack pane headers**: whether packs can replace the native pane header (Browser starts with chrome inside its page).
4. **Bridge `api` versioning**: how `api` increments and degrades for older packs on a newer bridge.
