---
name: REF-007
description: "The standalone web client in `web/`: hosts, trust of a page, Tailscale, hosting and the app shell. Use when you change the web client."
metadata:
  created: "2026-11-12"
  updated: "2026-11-30"
---

# REF-007: Web client

Status: reference. It describes the code in main.

GoRex's web client is a standalone browser app (`web/`) hosted independently (Cloudflare Workers at `https://web.gorex.uk`, or a local dev server) because neither the desktop app nor its gateway serves HTML. It connects to multiple GoRex hosts simultaneously over their Rex API gateways, renders live split-pane layouts using `libghostty-vt` compiled to WebAssembly on an HTML canvas, and supports IME, soft keyboards, selection, mouse tracking, themes, and host file downloads.

```text
Static host (Cloudflare / dev.mjs) ──(HTML, JS chunks, ghostty-vt.wasm, fonts)──► Browser (web/)
                                                                                     │
         ┌── Browser WebSocket / fetch (LAN HTTP or Tailscale HTTPS) ────────────────┤
         └── In-browser Tailscale WASM (web/tailnet → Control.transport) ────────────┤
                                                                                     ▼
                                                                  GoRex host gateways (/api/control, /api/data, /api/download)
```

## Run as a remote-only browser client

- The browser runs no local shell, PTY, or `internal/rex` code; closing the tab detaches while host sessions keep running.
- Every control connection, data stream, and download routes through `Control.transport` (`Transport` in `web/src/rex.ts`), using either native browser WebSocket/fetch or the page's in-browser Tailscale node.
- All static assets (JS, WASM, fonts, icons, themes) load exclusively from the web client's own origin, never from a GoRex host.

## Connect multiple hosts and keep recent windows live

Host management (`web/src/hosts.ts`, `web/src/hostconn.ts`, `web/src/place.ts`, [`WEB-003`](WEB-003-multihost.md)) keeps every configured host connected at once and remembers the last four windows shown.

- **Saved hosts and status**: stored per browser in `localStorage` (`gorex.hosts`; works in-memory if storage is unavailable) with name, `http(s)://host[:port]`, and icon. Status dots show green (connected), amber (connecting/reconnecting), red (failed, with reason on hover), grey (disconnected), or Tailscale's peer dot for unconnected tailnet hosts. Each row offers **Disconnect** (`unplug`) / **Connect** (`plug`) and **Edit** (pencil); `?host=URL` adds/selects/connects a host and strips the query.
- **Connection budget and backoff**: on load, the page connects all hosts not in `gorex.hostsOff` plus previously opened tailnet hosts (`gorex.tailnetOpened`). At most `4` control connections open concurrently (`opensAtOnce`, slot released after `3 s` `slotWait`, welcome timeout `10 s` `openWait` in `rex.ts`). Retries back off from `3 s` doubling to `30 s`, reset after `10 s` uptime, and fire immediately on `online` or `visibilitychange`. Above `8` active hosts, the UI warns about battery and startup cost.
- **Disconnect, remove, and place**: disconnecting closes control and data sockets, clears cached sessions, and persists the ID in `gorex.hostsOff` (or removes it from `gorex.tailnetOpened`). `gorex.place` (migrating legacy `gorex.host`) restores the last shown host/session/window on reload. With no hosts, `web/src/welcome.ts` offers **Sign in with Tailscale**, **Connect by Address**, and **What do I need?**.
- **Kept windows (`kept`, `keptWindows` in `main.ts`)**: the last `4` windows across hosts remain live. Leaving a window calls `WindowView.park`: hides its room, stops painting, and sends `session.disown_block` so desktop regains size while streams keep receiving output. Returning calls `unpark` (`session.own_block` `take`, resize, paint) with zero snapshot round trip and preserved scrollback. A 5th window evicts the LRU kept window; closing a pane with unsent offline bytes reports the count in the status line.
- **Failure diagnosis (`diagnose` in `web/src/hosts.ts`)**: on WebSocket failure, the page probes `/api/help` via CORS and `no-cors` to distinguish four errors: untrusted origin (shows `gorex rexapi web allow <origin>`), access-rule refusal (shows gateway message), unreachable/blocked host, or mixed content.

## Enforce Origin trust, built-in Tailscale, and browser network rules

- **Trusted origins (`checkOrigin` in `internal/rexapi/web.go`)**: gateways reject requests with any `Origin` header (`403`, including `Origin: null`) unless normalized `http(s)://host[:port]` (no path/wildcard) is listed in `rexapi/web.json` via `gorex rexapi web allow|deny|status` (reloaded within `1 s`). Trusted origins receive `Access-Control-Allow-Origin`, `Vary: Origin`, and `OPTIONS` preflight approval (`GET`, `POST`, `Content-Type`).
- **Built-in Tailscale ([`WEB-002`](WEB-002-tailscale.md), `web/src/tailnet.ts`, `web/src/guide.ts`, `web/tailnet`)**: joins the tailnet in-tab as an ephemeral device (`gorex-web-XXXX`, customizable in Settings) by downloading the ~`6 MB` gzipped Go WASM engine and signing in via `https://login.tailscale.com/a/...`. Discovers untagged user devices named `*-gorex` (or reporting GoRex) answering `GET /api/help` on `:443` within `3 s` (requires MagicDNS + HTTPS; `--allow-tailnet-members` for other accounts). Closing or reloading the tab signs out; Tailnet Lock and custom control servers are unsupported.
- **Mixed content and Chrome Local Network Access**: an HTTPS page connects over `https://`/`wss://` (Tailscale), or `ws://` to private/loopback/`localhost`/`.local` addresses behind Chrome 142+'s Local Network Access prompt (PNA preflights are not served); other `http://` hosts fail immediately as mixed content. The loopback dev server (`http://127.0.0.1`) reaches both LAN `http://` and tailnet `https://` without an LNA prompt. Chrome's classification of `100.64.0.0/10` is unconfirmed.

## Build, host, cache, and load assets on demand

### Host on Cloudflare Workers or local dev

- **Cloudflare Workers (`web/wrangler.jsonc`)**: deploys `web/dist` as static-asset Worker `gorex-web` at `https://web.gorex.uk` (and `*.workers.dev`) via `npm run deploy` (`npx` Wrangler `4.152.0`). CI (`.github/workflows/ci.yml` `linux` job) auto-deploys on `main` pushes touching `web/**`, `assets/**`, `go.mod`/`go.sum`, or `ci.yml` when `CLOUDFLARE_API_TOKEN` and `CLOUDFLARE_ACCOUNT_ID` are set, or on demand via `gh workflow run ci.yml -R si-mods/gorex -f deploy_web=true`. Desktop **Rex QR… → Web (LAN) → Allow https://web.gorex.uk** trusts the origin.
- **Security and cache headers (`web/_headers`)**: sets `Content-Security-Policy` (`default-src 'none'`, `script-src 'self' 'wasm-unsafe-eval'`, `style-src 'self' 'unsafe-inline'`, `img-src 'self' data: blob:`, `connect-src 'self' http: https: ws: wss:`, `frame-src http: https:`, `manifest-src 'self'`, `worker-src 'self'`), `X-Content-Type-Options: nosniff`, and `Referrer-Policy: no-referrer`. Hashed `/assets` cache `public, max-age=31536000, immutable`; `/`, `index.html`, `sw.js`, and `manifest.webmanifest` are `no-cache`; fonts, icons, brands, and `/pwa` cache 1 day.
- **Local dev (`web/dev.mjs`)**: `npm run dev` serves `http://127.0.0.1:5173` (`--port`, `--host`), rebuilds `src/` (as `app.js` + hashed chunks) and `web/tailnet` on change, sets `__GOREX_SW__` false with a self-unregistering `sw.js`, and omits `_headers`. `GOREX_WEB_DIST=<dir> npm run build` writes to an alternate directory.

### Install as a PWA and manage the Service Worker

- **Manifest and icons**: `web/manifest.webmanifest` (`display: standalone`, `#1c1c1e` dark / `#ececf0` light via `<meta name="theme-color">`, no `window-controls-overlay`) with icons in `web/pwa` generated by `go run ./tools/mkicon -web` (`192`/`512` any & maskable + `180` `apple-touch-icon.png`). Settings › About surfaces `beforeinstallprompt` (Chrome/Edge) or iOS Add to Home Screen instructions.
- **Keyboard Lock**: in standalone fullscreen (Chrome/Edge), requests `navigator.keyboard.lock` for all keys except Escape so Ctrl+W/T/N/Tab reach the terminal while Escape exits fullscreen and closes dialogs.
- **Service Worker (`web/sw.js`, generated by `writeWorker` in `build.mjs`)**: precaches `dist` excluding `index.html`, `_headers`, `sw.js`, and `assets/lazy/` (~`2.5 MB`, including ~`46 KB` of lazy JS chunks for offline dialogs) into `gorex-<version>`, preserving `gorex-assets-v<n>`, and leaves cross-origin, non-GET, and `/api/` requests untouched. Updates check on load, tab return, hourly, and Settings › About › Check for Updates, prompting with Reload (`skip-waiting` + `controllerchange`) rather than auto-reloading.
- **Tailnet streaming downloads**: when controlled by the Service Worker, tailnet file downloads stream without size cap via `save` + `MessagePort` + hidden `save/<id>` fetch + `10 s` `ping` keepalive (fallback without SW buffers a blob capped at `256 MiB`).

### Build pipeline, fonts, and three-tier caching

`npm run build` (`web/build.mjs`, requires Node 22+, Git, optional Go; cache in `$GOREX_WEB_CACHE` / `$XDG_CACHE_HOME/gorex-web` / `~/.cache/gorex-web`; `npm test` runs `web/test.mjs` on `web/test/*.test.ts`):

1. Downloads Zig `0.17.0` (unless `ZIG` is set) and checks out the pinned Ghostty commit matching `si-mods/mygo` (`--ghostty-source <path>` to reuse).
2. Pre-fetches `deps/libghostty-vt.txt` packages before running `zig build --system <packages> -Demit-lib-vt -Dtarget=wasm32-freestanding -Doptimize=ReleaseSmall` (~`910 KB` `ghostty-vt.wasm`; avoids Zig 0.17 fresh-cache segfault; `--rebuild-wasm` forces rebuild; CI caches via `GOREX_WEB_CACHE`).
3. Runs `npm ci` if needed, validates locales via `web/i18n.mjs` (`src/locales.gen.ts`), and type-checks with `tsc --noEmit`.
4. Emits hashed assets, `ios/GoRex/ghostty-themes.json`, and Maple Mono NF CN v7.9 font chunks (`web/fonts/maple.mjs`: fetches 4 faces by HTTP range from `MapleMono-NF-CN.zip`, verifies SHA-256, subsets with `harfbuzzjs` + `wawoff2` into 95 unicode-range chunks/face ordered by `web/fonts/cjk-order.txt`, `32.1 MB` total, `5`–`170 KB`/chunk, `81 KB` index; `web/src/maple.ts` loads needed chunks into `document.fonts` so canvas never falls back to system CJK).
5. Builds `web/tailnet` (`GOOS=js GOARCH=wasm`, `GOEXPERIMENT=nojsonv2`, `-trimpath -ldflags "-s -w"`) into `tailnet-<hash>.wasm.gz` (~`6.1 MB`) and `tailnet-<hash>.js` (`wasm_exec.js`).
6. Runs two-pass esbuild ES module bundling with code splitting, writes `assets/manifest-<hash>.json` (`__ASSET_MANIFEST__`, `__BOOT_ASSETS__`), and copies JetBrains Mono (`assets/fonts`), icons (`assets/icons`), and brands (`assets/brands`).

| Stage | Assets | Size (raw / brotli) |
| --- | --- | --- |
| Boot (9 requests, `1,246 KB` / `318 KB` total) | `index.html`, `app-<hash>.js` + 5 shared chunks, manifest, `ghostty-vt` wasm, `maple/index`, JetBrains Mono (4 faces) | `49/9`, `198/59`, `53/7`, `914/235`, `81/17 KB`, `1.1 MB` fonts |
| On-demand code chunks (`chunks.ts`) | `js/welcome` (`2.5 KB`), `js/settings` (`18/6 KB`), `js/guide` (`10 KB`), `js/tailengine` (`3 KB`), `js/files` (`5.6 KB`), `js/viewer` (`6 KB`) | Loaded via `loader.module`; progress panel after `150 ms` |
| Lazy data (`assets/lazy/`) | `ghostty-themes` (`195/58 KB`), `tailnet/exec` (`17 KB`), `tailnet/engine` (`6.06 MB`), `maple/<face>/<n>` (`5`–`170 KB` each) | Cached in `gorex-assets-v1` (Cache Storage, `crypto.subtle` hash-verified) |

- **Loader (`web/src/loader.ts` / `gorexLoader`)**: exposes `configure`, `init`, `asset`, `names`, `load`, `release`, `json`, `response` (`WebAssembly.instantiateStreaming` with cloned progress stream), `module`, `script`, and `stats`. Deduplicates concurrent fetches, retries network/5xx at `0.5`, `1`, `2 s`, and shows progress bars (`web/src/progress.ts`) only after `150 ms`.
- **Three caches**: Service Worker (`gorex-<version>`) caches boot + JS chunks; Loader (`gorex-assets-v1`) persists lazy files across versions and prunes stale entries on `init`; browser HTTP cache (`immutable`, 1 yr) backs plain-HTTP origins without Cache Storage.

## Localize the UI in English and Simplified Chinese

- Settings › Appearance › Language selects `System`, `English`, or `简体中文` (`language` in `gorex.settings`). `System` maps `zh`, `zh-CN`, `zh-SG`, `zh-Hans` to `zh-Hans`, and `zh-TW`/`zh-HK`/`zh-Hant` to English; switches apply live without reload (`<html lang>`, `languagechange`).
- Catalogs (`web/locales/en.json`, `web/locales/zh-Hans.json`) use ARB JSON with ICU MessageFormat (`web/src/icu.ts`), bundled (~`7 KB` gzipped each), with `Intl` helpers (`formatNumber`, `formatSize`, `formatList`, `formatDate` in `web/src/i18n.ts`). Stored UI strings use `() => t(...)` (`Msg`) and `localize(el, ...)`.
- `web/i18n.mjs` generates `web/src/locales.gen.ts` (typed keys/args for `tsc`) and fails on parse errors, ASCII `"..."` (use `"…"`), placeholder mismatches, or extra keys; `--ci` / `$CI` also fails on missing or unused keys.

## Code modules (`web/src/`)

| File | Responsibility |
| --- | --- |
| `rex.ts`, `hostconn.ts` | `rex.control.v1` (hello rev 10), `rex.data.terminal.v1` (`HELLO` ticket → `WELCOME`, GHOSTSNP, `rex1` APC), `HostConn` reconnect/backoff, `HostEvents`. |
| `ghostty.ts`, `terminal.ts`, `box.ts` | Loads `ghostty-vt.wasm`, validates ABI via `ghostty_type_json` (hard-coded `GHOSTTY_MODS_*`), dirty-row rAF canvas rendering, key encoder, procedural box/block/sextant/Powerline shapes. |
| `main.ts`, `window.ts`, `pane.ts` | Multi-host orchestration, `kept` windows (`park`/`unpark`), split tree + divider drags, pane streams, `textarea.pane-input`, chunked writes (`128 KB`/msg, `4 MB` offline queue). |
| `sidebar.ts`, `manage.ts`, `programs.ts` | Tab bar/sidebar rendering, right-click & `500 ms` long-press menus, inline rename, drag-and-drop, iOS-parity program tiles (`process_changed`, OSC 7501, blocked dot, progress ring). |
| `keys.ts`, `pointer.ts`, `links.ts` | Keyboard shortcuts, `libghostty-vt` selection & mouse encoding, link detection (OSC 8, URL, schemeless host, host file path). |
| `files.ts`, `viewer.ts`, `themes.ts` | `download_begin` + `/api/download`, image signature/megapixel check & frosted viewer, 861 Ghostty theme picker. |
| `settings.ts`, `prefs.ts`, `tailnet.ts`, `guide.ts`, `loader.ts` | Settings `<dialog>`, `gorex.settings` storage, built-in Tailscale engine + sign-in guide, asset/chunk loader. |

## Manage split panes, spaces, projects, and shortcuts

- **Split layout and focus**: renders `session.view` tiled splits with `8px` gaps, `zoomed_block_id`, pane headers (Split Right/Down, Zoom, Close), focus (`session.focus_block`), and divider drags (`session.resize_pane`; double-click resets to `0.5`). Layout transitions animate with `Snappy` (`320 ms`), `Natural` (`500 ms`), or `Off` (disabled during drags, initial show, or `prefers-reduced-motion`); terminals hold size while moving.
- **Tab placement (`body[data-tabs]`) and sidebar**: `Above` (default bar with host button, space/project chip, tabs, +, Settings), `Left Side`, or `Right Side` (overlays on phone width). Sidebar view switches between `Hosts` and `Spaces`; offline hosts show dimmed rows (`dimmed`).
- **Projects v2 (`gorex.projects` v2, [`MOD-002`](MOD-002-projects.md))**: displays five levels (Space, Host, Project, Tab, Pane). Space picker manages names (`gorex.space.rename`, `gorex.space.delete` falling back to `rename` to `""` on `method_not_found`, persisted in `gorex.web.spaces` / `gorex.web.expanded`). Projects sort by `project.used` (unused > 30 days collapse under **Older**), alongside **No Project** (`project: {}`). Host `+` creates via `gorex.project.create` (`exists` jumps to existing project and offers space move via `gorex.project.update`); tab drags call `gorex.project.move`; offline hosts show cached read-only projects (`gorex.web.projects-cache`).

| Action | Trigger | Rex API / GoRex method |
| --- | --- | --- |
| New / Rename / Close Space | Sidebar `+` / `Alt+Shift+N`, heading menu | `session.create` (`initial_windows`), `session.set_label`, `session.destroy` |
| New / Rename / Reset / Close Window | Row menu, double-click (`500 ms`), `Alt+Shift+R` | `session.new_window`, `session.set_window_label` (`""` resets), `session.close_window` |
| Order / Move to Space / Merge Window | Row menu or drag (outer quarters order; middle half merges) | `session.move_window`, `gorex.move_window` (gated), `gorex.merge_windows` (gated; refuses cross-host/note/browser/stale rev) |
| Split / Zoom / Close / Rename Pane | Header buttons/menu (`shell` treated as unnamed) | `session.new_split`, `session.zoom_block`, `block.close`, `session.set_block_label` |
| Swap / Move Beside / Move to Window / New Window | Header drag (center `0.2` swaps, edge splits if `gorex.move_window`) or menu | `session.swap_blocks`, `session.move_block`, `gorex.move_block_to_new_window` (gated) |

### Keyboard shortcuts (`KeyboardEvent.code`)

| Command | macOS | Windows / Linux |
| --- | --- | --- |
| Split right / Split down / Zoom | `⌘D` / `⇧⌘D` / `⇧⌘↩` | `Ctrl+Shift+D` / `Ctrl+Shift+E` / `Ctrl+Shift+Enter` |
| Focus pane / Move divider (`5%` step) | `⌥⌘+Arrow` / `⌃⌘+Arrow` | `Alt+Arrow` / `Alt+Shift+Arrow` |
| Close pane / New window / Close window | `⌥⇧W` / `⌥⇧T` / `⌥⇧Q` | `Alt+Shift+W` / `Alt+Shift+T` / `Alt+Shift+Q` |
| Next / Prev window (across connected hosts) | `⌥⇧]` / `⌥⇧[` | `Alt+Shift+]` / `Alt+Shift+[` |
| Next / Prev space (across connected hosts) | `⌃⌘]` / `⌃⌘[` | `Alt+Shift+PageDown` / `Alt+Shift+PageUp` |
| Rename window / New Project / Settings | `⌥⇧R` / `⌥⇧N` / `⌘,` | `Alt+Shift+R` / `Alt+Shift+N` / `Ctrl+,` |
| Copy / Paste | `⌘C` / `⌘V` | `Ctrl+Shift+C` / `Ctrl+Shift+V`, `Shift+Insert` (Windows also `Ctrl+V` when text on clipboard) |

## Handle input, rendering, selection, links, and files

- **Typing, IME, and paste (`web/src/pane.ts`)**: a hidden `textarea.pane-input` tracks `Terminal.cursorCell` for IME candidate windows and mobile keyboards. `keydown` encodes non-composing keys (skipping `isComposing` and `keyCode` `229`); IME renders underlined preedit and commits UTF-8 on `compositionend` (deduping Safari/Firefox); soft keyboards map `beforeinput` `insertText` and `deleteContentBackward` (`0x7f`). Paste normalizes line endings to CR, wraps in `ESC [ 200 ~`…`ESC [ 201 ~` (stripping inner `ESC [ 201 ~`) under mode `2004`, or strips control chars except Tab/CR otherwise; context menu Paste uses `navigator.clipboard.readText` in secure contexts.
- **Canvas rendering (`web/src/terminal.ts`)**: JetBrains Mono + Maple CN at `15px` (`6×4px` padding, `devicePixelRatio`-aware, bold `700`), ligature-preserving `fillText`, faint `0.5` opacity, single/double/curly/dotted/dashed underlines, `darkTerm` + xterm-256 + minimum contrast `3`, DECSCUSR cursor (hollow unfocused, `600 ms` blink), theme selection colors or invert.
- **Selection and mouse (`web/src/pointer.ts`)**: driven by `libghostty-vt` (`ghostty_selection_gesture_*`, `GHOSTTY_TERMINAL_OPT_SELECTION`, `formatter.h`, `ghostty_mouse_encoder_*`). Click/double/triple selects (`500 ms`), edge drag auto-scrolls (`15 ms`/row), touch long-press (`500 ms`, `10px`) shows handles + Copy/Paste menu, one-finger swipe scrolls, two fingers zoom. Copy uses `navigator.clipboard.writeText` with `document.execCommand("copy")` fallback on plain HTTP. Mouse tracking (`9`, `1000`, `1002`, `1003`; encodings `X10`, `1005`, `1006`, `1015`, `1016`) forwards clicks/motion unless `Shift` is held; clicks into unfocused panes only move focus; wheel sends buttons `4`/`5` (mouse tracking), arrows (alt screen mode `1007`), or scrolls scrollback (`Shift` always scrolls).
- **Links (`web/src/links.ts`)**: Ctrl-hover (`⌘` on macOS) underlines and opens in order: (1) OSC 8 hyperlinks (`ghostty_grid_ref_hyperlink_uri`, trimming trailing Markdown prose), (2) text URLs (`http`, `https`, `ftp`, `file`, `mailto:`), (3) schemeless domains (country TLDs + ~100 gTLDs, `:line:col` trimmed, opened via `https`), and (4) host file paths / `file://` URLs when `gorex.download` is supported (no trailing `/`, no backslashes). Web links open with `noopener,noreferrer`.
- **Host file downloads and image viewer (`web/src/files.ts`, `web/src/viewer.ts`, [`WEB-001`](WEB-001-open-files.md))**: calls `com.superlogical.terminal.download_begin` (deduping in-flight clicks). Images (`png`, `jpg`/`jpeg`, `gif`, `webp`, `avif`, `bmp`, `ico`, `svg`) up to `50 MiB` and `100` megapixels whose magic bytes (or `<svg` header) match open in a frosted viewer (fit/actual/zoom/pan/pinch/download; blob URL revoked on close); larger/non-image/mismatched files trigger a browser attachment download from `/api/download?ticket=...`.

## Configure themes and settings

Settings (`web/src/settings.ts`, `web/src/prefs.ts`) opens as a modal `<dialog>` (`Ctrl+,` / `⌘,`), storing all preferences in `localStorage` `gorex.settings` (migrating `gorex.theme`) and applying changes immediately.

| Section | Options |
| --- | --- |
| Host card | Active window's host, address, connection state/reason, page origin, and `gorex rexapi web allow` command. |
| Appearance | Window scheme (`System` following terminal luma / `data-scheme="light"`, `Light`, `Dark`); Tab placement (`Above`, `Left Side`, `Right Side`); Sidebar view (`Spaces`, `Hosts`); Show pane headers; Animation style (`Snappy`, `Natural`, `Off`); Liquid Glass (`Off` default) + Light/Dark tint `0%`–`150%` (`100%` default, [`WEB-005`](WEB-005-liquid-glass.md)); Text size `8`–`32px` (`15` default); Language. |
| Terminal | Font (JetBrains Mono, Maple Mono NF CN, or installed monospace; CJK always Maple), Cursor style (`Block`/`Bar`/`Underline` via DECSCUSR `setCursor`) & blink, Copy on selection, Minimum contrast (`3` default, `Off`, `2`, `3`, `4.5`, `7`), Reset to Defaults. |
| Theme | 861 Ghostty themes (`ios/GoRex/ghostty-themes.json`, default Gruvbox Dark via `__STANDARD_THEME__` + cached `themeColors`, plus Host Colors), All/Dark/Light filter, search, swatches. |
| Keyboard / Hosts / Tailscale / About | Shortcut list; host CRUD; Tailscale toggle/status/device name/sign in & out; commit/build/Ghostty commit, Install App / Check for Updates, and Reset All Settings (clears all `gorex.*` keys and reloads). |

## Failure modes and limits

- **Not in the web client**: file/image uploads or pasting images/files; floating layers; scroll bars; cursor text color; space colors and desktop space strip; pane program icons and activity badges; hiding the sidebar; desktop glass/terminal opacity, Dock badge, settings file, and shortcut recording.
- **Selection limits**: no Shift+click extend, block (rectangular) selection, horizontal wheel buttons (`6`/`7`), middle-click paste, auto-scroll while dragging touch handles, Select All, or loupe.
- **Offline and storage limits**: without `localStorage`, hosts and settings last only for the current tab; without a Service Worker (first load or dev server), tailnet downloads cap at `256 MiB`; if Maple Mono NF CN faces are missing at build time, the client builds with a warning and renders no CJK text.
