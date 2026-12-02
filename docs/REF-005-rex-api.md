---
name: REF-005
description: "The Rex API that `GoRex rexapi` serves to the apps of Rex: paths in, setup, commands and the differences from a Rex server. Use when you change the Rex API gateway."
metadata:
  created: "2026-10-31"
  updated: "2026-12-02"
---

# REF-005: Rex's apps

Status: reference. It describes the code in main.

`GoRex rexapi` is a gateway that speaks Rex's API (revision 24) over GoRex's session server, exposing the same WebSocket endpoints, messages, and errors so Rex's native apps (including Rex Go on iOS) and the standalone web client connect without protocol forks. Next-revision designs live in [`MOD-004`](MOD-004-terminal-ports.md), [`MOD-005`](MOD-005-client-prompts.md), [`MOD-006`](MOD-006-event-drop.md), and [`MOD-007`](MOD-007-focus-history.md).

```text
Rex / iOS / Web clients
   │  (1) rexapi.sock   (2) LAN :7297   (3) Built-in Tailscale :443
   │  (4) Tailcat :7297 (via rexapi-tailcat.sock)   (5) Dev --listen
   ▼
rexapi gateway (Host + Origin + Access checks, block owners, GHOSTSNP streams)
   │
   ▼
GoRex session server (internal/rex: layout, PTYs, size locks, libghostty-vt)
```

## Map Rex concepts onto GoRex's session server

| Rex concept | GoRex equivalent |
| --- | --- |
| session | space (or project under `gorex.projects` v2) |
| window | tab |
| block | pane with a local terminal of this machine |
| floating layer | floating pane |
| block owner | client holding the session's size lock ([`REF-003`](REF-003-session-size.md)) |

- **Embedded by default**: the GoRex session server runs the gateway automatically whenever remote access, the LAN listener, or built-in Tailscale is enabled, and restores it across restarts and upgrades. `GoRex rexapi` runs a standalone instance for development (never run both on the same data directory). State lives in `rexapi/` inside GoRex's data directory; `GOREX_REXAPI_SOCKET` moves the socket.
- **Streams, input, and layout**: terminals stream framed GHOSTSNP snapshots followed by live output; keys, mouse, and focus are encoded by the server for the program's active modes; layout mutations run on the server and appear immediately in open windows; block ownership drives the server's size lock (desktop typing takes size back with `block_owner_changed` reason `taken`, phone typing retakes with reason `input`).

## Expose five listeners behind Host and Origin guards

| Listener | Transport & address | Access rule | Admin methods (`server.tailscale.*`, `server.stop`, `auth_url`) |
| --- | --- | --- | --- |
| Local socket | `rexapi.sock` (`rex -S unix://PATH`) | Current OS user only (`peer_credentials`; omitted on Windows) | Allowed |
| Local network | Plain HTTP, default `<private-ip>:7297` | Allowed CIDR/IP + pairing token (or single-IP `legacy_open`) | Denied |
| Built-in Tailscale | HTTPS, `<machine>-gorex.<tailnet>.ts.net` | Signed-in Tailscale user only (or tailnet ACLs with `--allow-tailnet-members`) | Denied |
| Tailcat | Port `7297` on remote-access address → `rexapi-tailcat.sock` | Allowlisted/paired tailcat clients ([`REF-012`](REF-012-remote-access.md)) | Denied (`server.tailscale.*` blocked; hidden from `server.status`) |
| Dev `--listen` | `http://127.0.0.1:PORT` | Unauthenticated (`anonymous`, local tests only) | Denied |

- **DNS rebinding guard (`Host`)**: on LAN, tailnet, and `--listen`, every path rejects unknown `Host` headers with `421 Misdirected Request` JSON. Accepted hosts are `localhost`, IP literals, built-in Tailscale's MagicDNS name and first label, and names added via `gorex rexapi web host add NAME`. Local socket and tailcat are exempt.
- **Browser guard (`Origin`)**: requests carrying an `Origin` header get `403` before the access rule unless listed in `rexapi/web.json` via `gorex rexapi web allow ORIGIN` (empty by default, [`REF-007`](REF-007-web-client.md)). Native clients send no `Origin`.

### Local network listener and pairing token

Enable in **Settings › Server › Local API › Serve Rex apps on the local network** or via `gorex rexapi lan on`. Settings live in `rexapi/lan.json` (mode `0600`) and reload within `1 s`.

- **Pairing token**: 32 random bytes base64url (`token` in `lan.json`), sent as `Authorization: Bearer <token>` or `?k=<token>` (constant-time comparison; `k` stripped before logging). WebTransport sends `?k=` once on `CONNECT /api/wt` and marks the session authenticated in server context.
- **Distribution and storage**: QR codes carry the token in the URL fragment (`http://192.0.2.10:7297/#k=<token>`, or `&k=` from `lan qr`) so it never hits server logs. Rex Go stores it in iOS Keychain and forwards it as `Authorization: Bearer` (never exposing it to hotspot browsers); the web client stores it in `localStorage` and sends `?k=` to avoid CORS preflight. **Settings › Server › Local API → Rex QR…** and `gorex rexapi pair` show the Tailscale HTTPS address once ready, falling back to the LAN URL (UI hides token text; QR and Copy include it).
- **Upgrade, rotation, and legacy**: pre-token `lan.json` files auto-generate a token on first read (failing closed if unwritable). `lan token rotate` takes effect within `1 s` and closes all active LAN HTTP, WebSocket, and WebTransport connections. `legacy_open` permits single `/32` or `/128` IPs (`::ffff:a.b.c.d` normalized) without a token, provided the IP is also in an allowed network.
- **Security**: anyone with the token in an allowed network (or on `legacy_open`) gets a full shell as you, and port `7297` is unencrypted HTTP where the token and terminal bytes cross the LAN in the clear. Prefer tailcat, built-in Tailscale, or WebTransport (pinned self-signed cert), and narrow `lan allow` to a `/32` or VPN subnet.
- **Desktop terminals**: remote-created sessions (from your system Tailscale user or paired tailcat desktops) not shown in a local tab appear under **Desktop terminals**.

### Built-in Tailscale and Tailcat

- **Built-in Tailscale**: joins your tailnet as `<machine>-gorex` with an embedded Tailscale engine (shared with desktop Tailscale discovery on macOS/Windows). Requires MagicDNS and HTTPS enabled in the tailnet admin console. `--control-url` (for Headscale) requires `https://`, except `http://` for literal `localhost`, loopback, RFC 1918, `fc00::/7`, or link-local IPs (not names like `http://headscale.lan`, not `100.64.0.0/10` or `fd7a:115c:a1e0::/48`); a refused saved `http` URL keeps Tailscale off. Pass an empty `control_url` (`server.tailscale.enable '{"allow_tailnet_members":false,"control_url":""}'` or clear in Settings) to return to Tailscale's control server. `--auth-key-file` uses the key once without saving or logging it.
- **Tailcat**: the session server listens on port `7297` beside `7464` (pairing stays on `7464`), dials `rexapi-tailcat.sock` (user-only), writes a header line with the client's key and name, and proxies bytes. Clients appear as `{"kind": "device", "transport": "tailcat", "display": "<client name>", "path": ["tailcat"]}` and disconnect immediately when removed in Settings or when remote access turns off.

## Gateway CLI commands

| Command | Purpose |
| --- | --- |
| `GoRex rexapi [--listen URL] [--socket PATH] [--tailnet-dir DIR]` | Run a standalone development gateway. |
| `GoRex rexapi lan on \| off \| status \| listen HOST:PORT` | Toggle or configure the LAN listener. |
| `GoRex rexapi lan allow NETWORK \| deny NETWORK` | Allow or deny a CIDR or single IP. |
| `GoRex rexapi lan token show \| rotate` | Print or rotate the pairing token (closes all LAN connections). |
| `GoRex rexapi lan legacy add ADDRESS \| remove ADDRESS \| list` | Manage single-IP tokenless legacy clients. |
| `GoRex rexapi lan qr [--origin URL]` | Print web client pairing link and QR for WebTransport with token. |
| `GoRex rexapi web allow ORIGIN \| deny ORIGIN` | Manage trusted browser origins (`http(s)://host[:port]`, no path/wildcard; `rexapi/web.json`). |
| `GoRex rexapi web host add NAME \| host remove NAME \| status` | Manage extra allowed `Host` DNS names (no port/wildcard) and inspect web trust. |
| `GoRex rexapi tailscale on [--hostname NAME] [--control-url URL] [--allow-tailnet-members] [--auth-key-file FILE]` | Enable built-in Tailscale. |
| `GoRex rexapi tailscale off \| login \| logout \| rename NAME \| status` | Control and inspect built-in Tailscale. |
| `GoRex rexapi pair [--json]` | Print the tailnet pairing address as a QR code (no credential). |
| `GoRex rexapi call METHOD [JSON]` | Invoke any Rex API method (as `rex api call`). |
| `gorex do [-S HOST] METHOD [KEY=VALUE...]` | Invoke a gateway method with `KEY=VALUE` arguments ([`REF-001`](REF-001-cli.md)). |

## Differences from a Rex server

Full error mapping lives in `internal/rexapi/doc.go`. Key behavioral differences:

- **Unsupported Rex features**: no detached blocks, Lua scripts, config file, or host list (`client.set_script`, `hosts.put` fail with `not_supported`; `client.keymap` is empty). Floating layers are visible and `session.set_layer_state` minimizes/restores them, but Rex clients cannot create or close floats.
- **Sessions, windows, and IDs**: IDs persist across gateway and GoRex restarts. Closing a session's last window leaves an empty space for Rex clients (whereas desktop deletes the space). Creating a focused window in an unshown space brings that space into the last-focused GoRex window (or next window opened within `30 s`). App actions require an open GoRex window (`conflict` otherwise). Remote-host panes are omitted from Rex views (see `GET /api/spaces`); closing a window/session containing them drops them and ends the remote session.
- **Server status and tickets**: `server.stop` works only on the local socket (`if_idle` refuses while anything is active; an open desktop app restarts the server). Tailscale `auth_url` is sent only on the local socket (LAN/tailnet see `needs_login` without a URL). Revision 8 `data_tickets` on `session.bootstrap` are served for all terminal blocks. Revision 12 `listeners` lists the local socket first (`peer_credentials`, omitted on Windows), then `--listen` and LAN (`anonymous`); built-in Tailscale is reported under `tailscale`.
- **Mid-stream resync (`stream.collapse`)**: the gateway continuously drains server output so the session server never drops it. When a slow downstream client lags by `2 MiB` after the last snapshot, the gateway drops queued bytes, waits for drain (or resume) plus a `1 s` cooldown, reattaches, and sends in order: (1) `ESC \` + RIS + clear screen/scrollback, (2) `resize`, (3) GoRex's `{"type":"terminal_reset"}` (so clients reapply cursor style), (4) escape-sequence screen + up to `256 KiB` scrollback, and (5) `theme` (if set) and `child_exited` (if exited). Byte counters remain continuous; RIS in program output also emits `terminal_reset`. Failed reattach closes `4000` (session gone), sends `child_exited` (exited), or closes `1011` (other error or empty post-snapshot attach).

## GoRex extensions on the Rex API

### Ask a client to open a URL (revision 19)

- **Methods**: `client.perform {client_id?, action: "url.open", args: {url}, timeout_ms?}` and shorthand `client.url.open {url, client_id?}` (listed in `session.help`, `help.all`, `/llms.txt`; callable via `gorex do client.url.open url=https://example.com`). Unsupported actions fail with `not_supported`.
- **Flow**: gateway sends `client_perform_requested` (`{call_id, action, args, timeout_ms}`) only to the target revision-19+ client connection (call IDs share a sequence with `client_prompt_requested`); client answers via `client.reply {call_id, result: {opened}}` (`safari`, `mail`, `browser`, `quicklook`, or `external`); gateway emits `client_perform_ended` (`replied`, `timeout`, `cancelled`, or `client_gone`).
- **Constraints**: requires Remote Control (`remote_control_off` otherwise); `url` must be absolute and `<= 8192` bytes; omitting `client_id` requires exactly one online app client (`bad_request` otherwise); `timeout_ms` defaults to `15000` and clamps to `120000`. Errors: `remote_control_off`, `bad_request`, `not_supported`, `timeout`, `cancelled`, `client_unavailable`, `not_found`.

### Retry create calls (`idempotency_key`, revision 26 at revision 24)

- `session.create`, `session.new_window`, `session.new_split` and `session.new_block` take Rex revision 26's optional `idempotency_key` (a string of up to 128 bytes; `welcome.limits.max_idempotency_key_bytes` publishes the cap). GoRex accepts it at revision 24, before claiming revision 26; `session.new_layer` is `not_supported`, so no key applies there.
- The gateway keeps a successful call's result for five minutes (256-entry LRU), keyed by principal and method. A retry with the same key creates nothing and returns the earlier response; a repeated key on another method or by another principal is a different call. A call that is still running is waited for, and a call that failed is not remembered. Replay returns the first call's response even if what it created has since closed.
- The member is ignored on every other method, as Rex does. The help document lists it on the four methods at revision 20 and later.

### Tunnels on Unix sockets (a Rex revision after 24, at revision 24)

- **Options**: `com.superlogical.tunnel.dial` and `.listen` take `path` in place of their TCP address: `path` with `host`/`port` or `address`/`port` is `bad_request`. `path` is absolute or starts with `~/` for the server account's home, is resolved once at creation (`~`, `.`, `..` and doubled slashes; symbolic links stay), and may not contain `:`. A Windows server answers `bad_request`.
- **Listen** (`internal/rexapi/tunnel.go`): missing parent directories are made 0700 and the socket 0600. A stale socket that nothing listens on is replaced; a socket in use is `conflict`; any other file is `bad_request` and left alone. The socket is removed when the block closes, and `connection_requested` carries an empty `peer` for a socket connection.
- **Info**: `target` (dial) or `address` (listen) is the resolved path, and `requested_path` is the option as sent, left out for a TCP tunnel.
- **Deviation**: the `ssh_agent` option of a listen tunnel is not ported; GoRex's SSH agent forwarding is the client's `SSH_AUTH_SOCK`, not a session-wide tunnel.
- **Help**: the creator's flavors carry `path` in their `options_schema`, and `/llms.txt` adds the section.

### Undo a close (`client.undo_close`, revision 20 at revision 19)

### Undo a close (`client.undo_close`, revision 20 at revision 24)

- **Closing**: `block.close`, `session.close_window` and `session.destroy` take `undoable` (boolean). When the caller is attached to the session, the GoRex server keeps what was closed running, out of the layout (`internal/rex/holds.go`), for a minute; `block_closed` waits for the release and the blocks' data streams end at once with `4000`. A held session keeps no client attached and sends no `block_closed` for its blocks.
- **Undoing**: `client.undo_close` takes nothing and answers `{session_id, window_id?, block_id?}`. Each client has one history for the whole server (8 closes, newest first); expired or released entries are skipped, and nothing left answers `not_found`. The server puts the pane, window or session back in its place with its IDs, a new window at the end when the place is gone, and focus moves for every attached client. The caller owns the reopened blocks when attached (reason `take`); an undone session has no owner and no attached clients.
- **Freeing**: a hold expires after a minute, when its client detaches from the session (blocks and windows) or disconnects for good (sessions too), when the client has more than 8 newer closes, or when another client closes the session; a session's holds are freed by its destroy unless they are the destroying client's own.
- **Deviations**: a server stop, upgrade or gateway restart loses held closes (held sessions are left out of the upgrade inventory); stream closes use GoRex's `4000` rather than Rex's `block_closed` code; span sessions have no `session_moved` event on undo; a block that is starting is held like any other; blocks of another host are closed at once.
- **Help**: the help document lists `client.undo_close` at revision 20 and later, and `undoable` on the three methods at revision 20 and later; `/llms.txt` adds the section.

### Copy files (`com.superlogical.fs`, revision 23 at revision 24)

- **Creator**: `com.superlogical.fs`, flavor `com.superlogical.fs.fs`, listed in `block_creator.list` and the help document when the server's welcome lists `fs` (GoRex always sets it; there is no `--no-fs` switch). Create it detached with `session.new_block` and option `working_dir` (absolute or `~`, must exist; default home); close it with `block.close`, which gives up its waiting transfers.
- **Methods**: `com.superlogical.fs.upload_begin {ref, path, roots, entries, size}` → `{ticket, expires_in_ms, path}`, and `download_begin {ref, paths, recursive}` → `{ticket, expires_in_ms, roots, entries, size}`. Each reserves one of at most 16 waiting transfers and issues a single-use `rex.data.bytes.v1` ticket; an unopened transfer is dropped when the ticket expires.
- **Tar** (`internal/rexapi/fstar.go`): plain uncompressed PAX. Uploads unpack into a hidden staging directory beside the destination, check names (relative, no `..`, no duplicates, no hard links, no write through a link), enforce `roots`/`entries`/`size`, check for type conflicts before moving, then merge top-level entries into place; failures leave the destination as it was except for renames already done. Downloads walk the matches before answering, follow a path named as a link, send links inside a tree as links, skip devices/FIFOs/sockets inside and refuse one named as a path.
- **Stream endings**: `ok` (1000), `policy` (1008), `resource_exhausted` (1013), `internal` (1011), `aborted` (1001); a download sends an empty binary message before its close, and an upload ends on the client's empty message.
- **Help**: `/llms.txt` adds the revision 23 section; the creator appears in the help document's block types.

### Program Resume (`program_resume_records`, revision 24 at revision 24)

- **Protocol** (`internal/rex/resume.go`): every session sets `OSC7577_TOKEN` to a fresh 43-character token after the client's own variables, and verifies each OSC 7577 report's mac as SHA-256 of the body before its final `:mac=` plus `:` and the token. The grammar is strict: `pid`, `time`, `argv` or `clear`, optional `cwd` and `need`, unknown keys ignored unless `need` names one; the time must be within a minute, `argv` elements are base64 UTF-8 without control characters, the first names a bare program or an absolute path, and `cwd` is absolute. A wrong mac is ignored; a report that breaks a rule or names a process that is not running is rejected and takes that process's record.
- **Records**: at most 8, newest report first. A report replaces its process's record, `clear` removes it, and a record stays about 2 seconds past its process. `chosen` marks the foreground program's record, or the newest one when the foreground has none.
- **Method**: `com.superlogical.terminal.program_resume_records` takes no arguments and returns `{records: [{owner: {pid, name}, program, cwd?, reported_at, chosen?, command}]}`. Called on a block, it doesn't wake an idle terminal.
- **Event**: `program_resume_changed` arrives inside `block_event` with `{records, reason}`; the records leave `command` out, because every client listening receives it and a command can hold a secret. Reasons are `report`, `clear`, `rejected`, `owner_exited` and `rules_changed` (GoRex sends the first four).
- **Deviations**: GoRex has no trust rules yet, so `trusted`, `rule` and `untrusted_reason` are left out, and a client treats every record as one it would ask the user about. GoRex cannot read a process's parent, so `chosen` does not skip a record whose ancestor has one.
- **Help**: the help document lists the method and the event; `/llms.txt` adds the revision 24 section.

### Two zooms (`tiled_zoomed_block_id`, revision 21 at revision 24)

- **View**: every window of `session.view`, `session.attach` and `session.bootstrap` carries `tiled_zoomed_block_id` when its tiled layer is zoomed, beside `zoomed_block_id` (the focused block when it is zoomed). If they are equal the tiled zoom has focus and is drawn behind the floating layers; if `zoomed_block_id` differs it is a zoomed floating layer drawn in front; if only the tiled one is set, focus is in an unzoomed floating layer. GoRex serves it at revision 24; older Rex clients ignore the member, and `zoomed_block_id` keeps its old meaning while the tiled block has focus.
- **Focus rules** (`internal/rex/layout_apply.go`): a tiled zoom follows its block — it stays when focus moves into a floating layer, and ends only when focus lands on another tiled block, or the block closes, floats or leaves. A floating zoom ends when focus moves to any other block. Splitting the zoomed block, or zooming it again, keeps it; a split of another pane ends it where focus lands.
- **Layout changes**: a move, swap, split or float no longer refuses or ends a zoom by itself; a swap moves the zoom with its block and does not give it to the block that takes its place, and moving the zoomed block follows it to the destination's tiled layer. `session.zoom_block` changes the layer its target is in and leaves the other alone. `gorex.merge_windows` and `gorex.move_block_to_new_window` still refuse a zoomed window.
- **Help**: the view schemas gain `tiled_zoomed_block_id` recursively (all three methods), and `/llms.txt` adds the revision 21 section.

### Transfer a window between sessions (`session.transfer_window`, revision 22 at revision 24)

- **Arguments**: `session_id`, `window_id`, `to_session_id`, optional `before_window_id` and `focus` (default false). Result `{revision, to_revision}`. GoRex serves it at revision 24; `gorex.move_window` remains GoRex's own name for the same move.
- **Behavior**: the window keeps its ID, label, layout, focus, zoom and floating layers, and its blocks keep their IDs and programs. Without `focus` the destination's active window stays; with it, the moved window becomes active. The calling client becomes an owner of the moved blocks when attached to the destination (reason `take`); an owner attached to the source only loses them (reason `disconnect`). Data streams on the moved blocks end with `4000` and are reopened through the destination.
- **Deviations**: if the window was the source's last, GoRex destroys the session, as its desktop does with an emptied space, where Rex leaves it with no windows; connections that hear of every session get `session_destroyed`, and `revision` is the source's last revision plus one. The source's events come in GoRex's close order: `block_closed`, `window_closed`, then `session_view_changed`, not Rex's order. GoRex has no maximum number of windows. A server without `rex.CapabilityTabToSpace` answers `not_supported`.
- **Errors**: `bad_request` when `to_session_id` is `session_id` or an argument is wrong; `session_not_found` names the unknown session; `not_found` for an unknown window or `before_window_id`; `conflict` when the move itself is refused, leaving the window where it is.

### List cross-host spaces (`gorex.spaces`)

- `GET /api/spaces` returns `{"machine_id": "<hash>", "sessions": [{"session_id": "session:...", "revision": 4, "remote_blocks": [{"machine": "<hash>", "block_id": "block:..."}]}]}`.
- `machine_id` is a stable hash of the host's GoRex client key (saved as `machine` in `hosts.json`), exposing no addresses, keys, or host names. Clients render remote blocks only over their own authenticated connections to those hosts. Changes bump the session's revision (`session_view_changed`).

### Move a window across sessions (`gorex.move_window`)

- Requires `CapabilityTabToSpace` (`tab.to_space`). Call `gorex.move_window {session_id, window_id, to_session_id, before_window_id?}` → `{revision?, to_revision, session_destroyed?}` (omitting `before_window_id` appends).
- Preserves window/block IDs, labels, layout, floats, focus, zoom, and running processes. Moving the last window destroys the source session (`"session_destroyed": true`, emits `session_destroyed`). Source emits `window_closed`, `block_closed`, `session_view_changed`; destination emits `window_created`, `block_created`, `session_view_changed`. Unattached block owners lose ownership (`block_owner_changed`, reason `disconnect`). Errors: `conflict`, `session_not_found`, `not_found`, `bad_request`, `not_supported`.

### Sync seen program status (`gorex.see_block`)

- Requires `CapabilityStatusSeen`. Call `gorex.see_block {session_id, block_id, seen_at}` → `{}` with the RFC 3339 `updated_at` of the latest viewed `done`/`error` record.
- Moves only forward, capped at the latest `done`/`error` (1-second granularity); surfaces `seen_at` on `com.superlogical.terminal.program_status` and `program_status_changed`. Errors: `conflict`, `not_found`, `bad_request`, `not_supported`.

### Manage projects and spaces (`gorex.projects` v2)

Requires `CapabilityProjects` (`welcome.features` includes `gorex.projects` and `feature_versions["gorex.projects"] == 2`; missing `feature_versions` indicates v0.38.0–v0.40.x; [`MOD-002`](MOD-002-projects.md)). Project IDs are session IDs (`project_id`), tab IDs are window IDs (`tab_id`), and pane IDs are block IDs (`pane_id`). Sessions carry `project: {dir, space?, used?, color?, home_machine?}` (`{}` for No Project; `home_machine` deprecated).

| Method | Payload → Result | Rules & errors |
| --- | --- | --- |
| `gorex.project.create` | `{name, dir, space}` → `{project_id, tab_id}` | Validates `dir` via `rex.VolumePath` (device/pipe → `bad_request`), resolves symlinks/Windows case (`not_found` if missing). Existing folder returns `exists` (`status: 409`) with `project_id`. |
| `gorex.project.adopt` | `{project?: {name, dir, space}, tabs: [{title, split}]}` → `{project_id}` | Arranges running panes (`{"pane_id"}` leaves, `{"vertical", "ratio", "a", "b"}` splits) into project (or No Project if dir missing); starts no shells; idempotent. |
| `gorex.project.move` | `{tab_id, project_id}` → `{project_id, tab_id}` | Moves tab and panes (`project_id: ""` = No Project); keeps source project. |
| `gorex.project.update` | `{project_id, name?, color?, space?}` → `{project_id, project}` | `space: ""` = Default (omitted keeps); `color: "default"` resets (`""` keeps). |
| `gorex.space.rename` / `delete` / `list` | `{from, to}` / `{name}` / `{}` → `{projects}` / `{projects}` / `{spaces}` | `delete` moves projects to Default without closing tabs (empty `name` → `bad_request`; v0.41.0 fallback: `rename` to `""`). `list` returns used then offered names (`""` = Default). |
| `session.new_window` | `{..., cwd?}` | Defaults to project folder (`conflict` / `folder_missing` if gone); explicit `cwd` wins. |
| `gorex.project.set_home` (deprecated) | `{session_id, machine_id, dir}` → `{revision, project}` | Retained for Rex Go 1.1 / web v0.39.0; local `machine_id` only (`""` clears). `gorex.spaces_apply` ignores `home_machine`/`dir`. |

### Download host files (`gorex.download`)

Requires `CapabilityFileTransfer` ([`WEB-001`](WEB-001-open-files.md)):

1. Call `com.superlogical.terminal.download_begin {session_id, block_id, args: {path}}` → `{ticket, name, size, mtime?, type}` (`path` may be absolute, `~/`, or relative to foreground program/session cwd). Single-use ticket expires in `60 s` or on control close; max `4` open tickets per connection; max file size `1 GiB`. Errors: `not_found`, `is_folder`, `not_regular`, `no_file`, `denied` (unreadable or symlink escaping folder), `too_large`, `not_supported`, `conflict` (4 tickets open), `bad_request`, `internal`.
2. Stream via `GET /api/download?ticket=...`: `200` with `Content-Type: application/octet-stream`, `Content-Length`, `Last-Modified`, `Cache-Control: no-store`, `X-Content-Type-Options: nosniff`, `Content-Disposition: attachment` (`filename=` + `filename*=utf-8''...`), and `Access-Control-Expose-Headers: Content-Disposition, Content-Length` for trusted origins. Rejects `Range`; invalid/used/expired tickets return `404`; short reads abort; logged as `rexapi: download <client address> <block> <path> <bytes>`.

### Browse and create host directories (`gorex.dir_list`, `gorex.dir_mkdir`)

- **`gorex.dir.list {path, hidden}`** (`CapabilityDirList`) → `{path, parent, home, dirs, more}`: resolves `path` (empty = home, `~`, relative to home, or absolute; resolves symlinks, preserves Windows junctions; symlink loop → `not_found`). `/` lists Windows drive roots (`C:\`, `parent: ""`); shares (`\\server\share`) have no parent; `C:`/`C:x` root on `C:\`; `\x`, `/x`, `//`, `\\server` return `not_found`. Returns up to `2000` case-insensitively sorted directories/symlinks/junctions (`more: true` if truncated; dotfiles/Windows hidden only when `hidden: true`). `not_found` and `denied` still include `path`, `parent`, and `home`. Runs concurrently (`2` per connection, `16` per server, `10 s` timeout; hung SMB/NFS mounts hold slots until return or server restart; excess returns `conflict`). Allowed to `session.create` callers (`conflict` when stopping).
- **`gorex.dir.mkdir {path}`** (`CapabilityDirMkdir`) → `{}`: creates directory and parents as session user (`0755`, idempotent); refuses drive roots, devices, and pipes (`bad_request`, `not_supported`, `conflict`, `internal`).

## Failure modes and troubleshooting

| Symptom | Cause and fix |
| --- | --- |
| `GoRex is not running on this machine` | Open GoRex first; the gateway never starts a session server. |
| `tailscale: needs_login` | Open the sign-in link from `GoRex rexapi tailscale status`, or run `GoRex rexapi tailscale login`. |
| `https: pending` stays, or Tailscale turns off with an error | Enable MagicDNS and HTTPS in the tailnet admin console, then run `GoRex rexapi tailscale on`. |
| Phone gets `403` | Signed in to Tailscale as another user or tagged device: sign in as you, or enable `--allow-tailnet-members`. On LAN, re-scan the pairing QR or run `gorex rexapi lan legacy add <IP>` / `lan allow`. |
| Client gets `421` | `Host` header is not `localhost`, an IP, or the tailnet name: add it via `GoRex rexapi web host add NAME`. |
| `no Rex API gateway on ...` | Gateway is stopped or uses a different socket (`--socket`, `GOREX_REXAPI_SOCKET`). |
