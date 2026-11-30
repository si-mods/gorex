---
name: WEB-003
description: "The web client keeps connections to several hosts at once. Use when you change hosts, connections or the lifecycle of the web client."
metadata:
  created: "2026-11-13"
  updated: "2026-11-30"
---

# WEB-003: Web client: several hosts at once

Status: built (#533, #534, #536, #537, #538, #539).

This doc defines multi-host connections in the web client (issue #472, umbrella #331, design PR #531). Issues #474 (stay signed in, restore place), #475 (desktop layout/space management), and #477 (uploads) build on this work.

## Problem

Previously (`docs/REF-007-web-client.md`), `web/src/main.ts` kept one connection in module globals (`control`, `live`, `token`, `current`, `generation`, `retry`) and one set of caches (`sessions`, `titles`, `programs`, `statuses`, `seen`, `described`), while `web/src/rex.ts` kept global `transport` and `base` via `setHost`. Switching hosts in `choose(h)` closed the old control socket and panes and wiped every cache, hiding titles and attention dots on background hosts—unlike desktop (`hostConn` in `hosts.go`) and Rex Go (`Host` in `ios/GoRex/Rex/Host.swift`).

## Goal

- Keep live control connections to all saved direct hosts and opened tailnet hosts simultaneously, updating background titles, program tiles, and attention dots.
- Isolate drops and reconnects per host without affecting other hosts or creating duplicate sessions/windows.
- Keep the last 4 shown windows live across all hosts for instant switching, and bind every pane, download, and upload to its owning `HostConn` transport.

## Non-goals

- Sidebar view layout (by-host vs by-space, folding, space chip) — owned by the separate sidebar design; this doc defines only the data/state contract.
- Deduplicating one machine added under two addresses (both hosts show, duplicates and all).
- Keeping all ever-shown windows live (capped at 4), space CRUD (#475), persistent Tailscale sign-in (#474), or editable shortcuts (#476).

## Design

```text
Page (main.ts: stage, shown, kept[4], Tailnet, HostList)
  ├──► HostConn A (Transport A, Control A, caches, backoff) ──► WindowView / Pane / Files / Uploads (bound to A)
  └──► HostConn B (Transport B, Control B, caches, backoff) ──► WindowView / Pane / Files / Uploads (bound to B)
```

### Isolate per-host state and transport in `HostConn`

- Move per-host globals out of `main.ts` and `rex.ts` into `HostConn` (`web/src/hostconn.ts`), holding `host`, `transport`, `control`, `live`, `state` (`connecting`/`connected`/`unreachable`), `problem`, `attempt`, `machine`, `remote`, `sessions`, `titles`, `programs`, `statuses`, `seen`, and `lastWindow`, emitting `HostEvents` (`state`, `sessions`, `view`, `block`).
- Remove `setHost`, `hostTransport`, `apiURL`, and module-global `transport`/`base` from `rex.ts`; pass `Transport` into `Control.open(transport, token)` (stored as `readonly transport`) and `new DataStream(transport)`, adding optional `Transport.url(path)` on `directTransport` for download frames.
- Bind every `WindowView` (`web/src/window.ts`), `windowHost(conn)`, `Pane` (`new DataStream(c.transport)` in `pane.ts`), file download (`files.ts` using `c.transport`), and upload (#477 capturing `c = this.app.control()` once for `/api/upload` or `upload_begin` + `rex.data.bytes.v1`) to its owning `HostConn`; never read a "current connection".
- Qualify all IDs and DOM keys by host — `(host, session)`, `(host, session, window)`, `(host, block)`, `.window[data-host="…"][data-window="…"]` — because two gateways (or one machine added twice) can emit identical IDs.
- Keep page-level globals only for shared UI resources: Ghostty module `g`, fonts, theme, `prefs`, `Tailnet`, `HostList`, Settings, stage (`shown`, notice, status), `kept`, and global chord shortcuts (`keys.ts`); pane input/IME (#473) stays per pane.

### Connect hosts with staggered startup, backoff, and 4 kept windows

- Auto-connect on load: every direct host in `gorex.hosts` not in `gorex.hostsOff`, plus every tailnet host in `gorex.tailnetOpened` once built-in Tailscale discovers it (matching desktop's `savedHost.TailnetOpened`); never-opened tailnet hosts show **Connect**.
- Stagger initial `Control.open` calls to at most 4 at once (matching `probesAtOnce` in `tailnet.ts` to spread wasm TLS handshakes), reconnect with each host's token (60 s gateway `reconnectWait`), and back off per host from 3 s to 30 s (matching desktop `hostBackoff`); `poke()` retries immediately on `online`, `visibilitychange`, or **Retry**.
- Background hosts keep their control socket with `event_scope: "all"` and batch sidebar block updates to one per animation frame; no soft/hard host cap is enforced, but >8 connected/retrying hosts show a battery/startup warning note.
- **Kept windows (`keptWindows = 4`, constant)**: `hide()` calls `WindowView.park()` (detaches from stage, stops painting, calls `session.disown_block` so desktop re-sizes it, keeps data streams and view updates alive). `show()` re-claims blocks (`session.own_block` with `take`) with zero snapshot and preserved scroll position. Showing a 5th window evicts the LRU kept window (`close(false)`); windows are also evicted when removed from view or when their host drops, disconnects, is removed, or has its address edited.
- **Reconnect invariant**: connect/reconnect only runs `session.bootstrap`, `session.list`, and `session.attach`—never `session.create`, `session.new_window`, or `session.new_split` (creation buttons disable while `!live`, failed creations are not retried, `wantWindow` clears on drop, `seen` persists).

### Expose host state, cross-host spaces, shortcuts, and persistence

- **Sidebar contract (`web/src/sidebar.ts`)**: `HostConn` exposes read-only `host` (direct then tailnet), `sessions`, block maps, `lastWindow`, `machine`, and `remote`. Sidebar host dots hide while connected/first attempt, show `--attention` on reconnect (`attempt > 0`), and `--danger` on failure; Host panel / Settings › Hosts always show a dot (`--ok`, `--attention`, `--danger`, grey disconnected) plus **Edit**, **Connect**/**Disconnect** (`unplug` Lucide SVG in `assets/icons`), and `SettingsApp.link(host)`.
- **Offline rows & styling**: offline hosts keep cached rows dimmed via `.dimmed` (`filter: grayscale(1); opacity: 0.65`, never dimming state dots) with a muted problem line (**Retry** `rotate-ccw`, **Edit** `pencil`) and remain clickable to show cached layout + notice; popovers use `.theme-panel` (`backdrop-filter: blur(24px)`).
- **Spaces across hosts (`web/src/spaces.ts`)**: ports Rex Go's `CrossHost` (`ios/GoRex/Rex/Spaces.swift`), fetching `GET /api/spaces` when welcome lists `gorex.spaces` (on connect and new view revision) and computing `rows`, `isMoved`, and `isGone` (resolving remote blocks to the first host of `machine_id`, omitting disconnected/unadded hosts).
- **Keyboard**: next/previous window (`Alt+Shift+]` / `[`, `⌥⇧]` / `[` on Mac) and next/previous space (`Alt+Shift+PageDown` / `PageUp`, `⌃⌘]` / `[` on Mac; `Ctrl+Alt+digit` waits for #476) follow sidebar order across connected hosts and appear in Settings › Keyboard (`shortcutGroups()`).
- **Persistence (`localStorage`, `try`/`catch`, cleared on Reset All Settings)**: keeps `gorex.hosts`, migrates `gorex.host` once into `gorex.place` (`{host, session, window}`, pure helper in `web/src/place.ts`), and adds `gorex.hostsOff` and `gorex.tailnetOpened`. `?host=URL` adds/connects a host without dropping others; Disconnect clears cached sessions and adds to `gorex.hostsOff`.

### Code

- `web/src/hostconn.ts` (new): `HostConn`, `HostEvents`, per-host reconnect/backoff, and caches.
- `web/src/rex.ts`, `pane.ts`, `window.ts`, `files.ts`: per-connection `Transport`, `WindowView.park()`, `Control.transport`.
- `web/src/sidebar.ts`, `web/src/spaces.ts`, `web/src/place.ts` (new): multi-host sidebar data, `CrossHost` port, `gorex.host` migration.
- `web/test.mjs`, `web/test/*.test.ts`, `.github/workflows/ci.yml`: esbuild + `node --test` runner and `web` CI job (Node 24 on `instabox-medium`).

## Failure modes

- **Host drops or unreachable**: only that `HostConn` transitions to `unreachable`; its kept windows evict, shown panes hold their last frame and queue typing (4 MB), cached sidebar rows dim, and other hosts continue unaffected.
- **Hidden browser tab throttles timers**: Chrome slows timers to 1/min after 5 min hidden and gateways send keepalives every 120 s (60 s wait); `visibilitychange` pokes all disconnected hosts immediately on return.
- **Upload interrupted by drop**: upload fails with an error and never retries on a new connection because the server may have accepted partial bytes.
- **Kept pane CPU / socket load**: 4 live windows stay far below browser WebSocket caps (Firefox ~200, Chrome ~255; tailnet sockets use wasm netstack); busy kept panes parse output without painting—if heap/CPU regresses, reduce `keptWindows` or pause hidden streams.
- **One machine added twice**: windows show twice and typing updates both; `park()` disowning blocks prevents fighting over terminal size, though two kept copies double stream cost.

## Alternatives

- **Keep last 4 shown windows live (`keptWindows = 4`)**: chosen, because it matches desktop's instant space switching (#179) while bounding browser WebSocket and libghostty-vt wasm heap costs.
- **Show duplicate hosts when one machine has two addresses**: chosen, because skipping `machine_id` deduplication keeps host identity simple and lets users see which address each copy uses.
- **One browser tab per host**: rejected, because users lose unified cross-host sidebar, attention dots, and keyboard switching.
- **Pause kept streams and re-snapshot on switch**: rejected for v1 (kept as fallback if kept-pane parsing load proves too high).

## Security

- Every host must still allow the page origin (`gorex rexapi web allow`); holding connections to multiple hosts simultaneously means a compromised page reaches all of them at once, so hosting and CSP (`docs/REF-007-web-client.md`) remain the primary defense.
- Data tickets are bound to the issuing `Control` record (`internal/rexapi/gateway.go`), and passing `c.transport` prevents cross-host ticket misuse.

## Migration

- `web/src/place.ts` migrates `gorex.host` once into `gorex.place` and deletes `gorex.host`.
- Tailnet hosts in `gorex.tailnetOpened` and `gorex.place` show as waiting for Tailscale on reload until sign-in (and auto-connect once #474 adds persistent sign-in); two tabs share `localStorage` (last writer wins).

## Tests

- **Unit tests (`cd web && npm test` via `web/test.mjs` + `node --test`, CI `web` job)**: `gorex.host` migration cases (missing, direct, tailnet, removed host, throwing storage) and `CrossHost` cases ported from `ios/GoRexTests/SpacesTests.swift` (`web/test/spaces.test.ts`: `testSpaceTakesOtherHostsWindows`, `testSessionGone`, `testOnlyHostsTheAppReaches`, `testEachWindowOnce`, `testMachineAddedTwice`).
- **Browser E2E (scratch `GOREX_DIR` gateways on ports 7481/7482 + `npm run dev`)**: verify simultaneous control sockets, background OSC 0 title / OSC 7501 attention dot updates, single-host drop/dim/recovery with unchanged `session.list` count, 5-window LRU eviction + `disown_block` sizing, Disconnect/Edit/Remove persistence, and DevTools heap measurement for 4×4 panes.

## Phases

1. **PR 1 (`refactor(web): give each connection its own transport`)**: remove `rex.ts` globals, bind `Control`/`DataStream`/`pane.ts`/`files.ts` to per-connection `Transport` (#533).
2. **PR 2 (`refactor(web): move a host's connection into HostConn`)**: extract `hostconn.ts`, `sidebar.ts`, `WindowView.conn`, backoff (#534).
3. **PR 3 (`feat(web): keep several hosts connected at once`)**: auto-connect all hosts, stagger, pokes, batched updates, cross-host shortcuts, `gorex.place`, `npm test`, CI `web` job, [`REF-007`](REF-007-web-client.md) update (#536).
4. **PR 4 (`feat(web): keep the last four windows live`)**: `kept`, `WindowView.park()`, LRU/drop evictions, heap measurement (#537).
5. **PR 5 (`feat(web): manage hosts while connected`)**: host panel/Settings dots, Connect/Disconnect (`gorex.hostsOff`), Remove/Edit, >8 hosts note (#538).
6. **PR 6 (`feat(web): read the desktop's spaces across hosts`)**: `web/src/spaces.ts` (`CrossHost` port) and `web/test/spaces.test.ts` (#539).
