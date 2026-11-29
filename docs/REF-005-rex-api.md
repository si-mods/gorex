---
name: REF-005
description: "The Rex API that `GoRex rexapi` serves to the apps of Rex: paths in, setup, commands and the differences from a Rex server. Use when you change the Rex API gateway."
metadata:
  created: "2026-10-31"
  updated: "2026-11-29"
---

# REF-005: Rex's apps

Status: reference. It describes the code in main.

Rex's own apps, the iPhone one among them, connect to GoRex as they
connect to a Rex server. `GoRex rexapi` serves Rex's API, revision 19, from
the session server the GoRex app runs: the same WebSocket endpoints, the
same messages, the same errors. Rex's apps need no change. The design
docs for the next revisions are [MOD-004-terminal-ports.md](MOD-004-terminal-ports.md),
[MOD-005-client-prompts.md](MOD-005-client-prompts.md), [MOD-006-event-drop.md](MOD-006-event-drop.md)
and [MOD-007-focus-history.md](MOD-007-focus-history.md).

## How it works

`GoRex rexapi` is a gateway. It connects to the GoRex server of this
machine (it starts none), reads the layout the app keeps there, and shows
it to Rex clients in Rex's terms:

| Rex | GoRex |
| --- | --- |
| session | space |
| window | tab |
| block | pane with a terminal of this machine |
| floating layer | floating pane |
| owner of a block | the client that holds the session's size |

- **Terminals** stream as Ghostty snapshots (GHOSTSNP), then what the
  program prints, as on a Rex server. The GoRex server takes the snapshot
  from the emulator it keeps for each session, so a full-screen program
  comes back exactly.
- **Typing** goes through the server, which encodes each key, the pointer
  and the focus with the modes the program set (cursor keys, the Kitty
  keyboard protocol, bracketed paste, mouse reports).
- **Size.** A client that owns a block sizes its terminal, through the
  server's size lock: the desktop shows the pane at that size meanwhile.
  The lock is renewed while the client stays, and given back when it
  leaves. A desktop pane that types takes the size back: the block then
  has no owner (`block_owner_changed`, reason `taken`) until the client
  that took it types again (reason `input`).
- **Layout changes** (new window, split, close, rename, focus, zoom, swap,
  move, resize, and GoRex's own move of a window to another session) the
  GoRex server makes itself; an open window shows them at once.

The GoRex server runs the gateway itself while remote access, the local
network listener or built-in Tailscale is on, and again after it
restarts or upgrades: nothing else needs to run. `GoRex rexapi` runs one of its own,
for development; the two never run on the same data directory at once.

The gateway listens on five places:

- its local socket, `rexapi.sock` in GoRex's data directory, for this
  user only. The Rex CLI reaches it with `rex -S unix://PATH`, and the
  methods that administer the gateway or the server (`server.tailscale.*`, `server.stop`) are accepted
  only there, as on a Rex server;
- the local network, over plain HTTP, while that listener is on: only
  the networks it allows get in, with the pairing token (below);
- the tailnet, over HTTPS, while built-in Tailscale is on;
- the session server's tailcat address, on Rex's port 7297, while remote
  access is on (below);
- with `GoRex rexapi --listen http://127.0.0.1:PORT`, a TCP port that lets
  everyone in unauthenticated: for tests on this machine only.

None serves a web page. A browser's request carries its page's origin,
and the gateway refuses it on every path, with 403 before the access
rule, unless the origin is one the host trusts (`gorex rexapi web allow
ORIGIN`, empty by default). This is how the standalone web client
(docs/REF-007-web-client.md), hosted elsewhere, reaches a host. Native clients
send no origin and are not affected.

Before that, on the local network, the tailnet and `--listen`, the
gateway answers only a request whose `Host` is one of its own names, as
a defence against DNS rebinding (a page that points a name of its own at
the gateway's address sends no origin): `localhost`, an IP address (the
listener's own among them), built-in Tailscale's MagicDNS name and its
first label, or a name added with `gorex rexapi web host add NAME`, such
as one a reverse proxy in front of the gateway serves. Any other `Host`
gets `421 Misdirected Request` with a JSON error, on every path. The
local socket and tailcat are not checked: no browser reaches either.

## Local network

When the phone reaches this machine by its address on the local network,
directly or through a VPN to it, Rex's app connects without Tailscale.
Settings › Server › Local API › Serve Rex apps on the local network turns the listener on.
It listens on this machine's private address with Rex's port, such as
`192.0.2.10:7297`, and lets in that address's network, such as
`192.0.2.0/24`; change either there. The same from the command line:

```sh
gorex rexapi lan on                 # this machine's address and network
gorex rexapi lan allow 198.51.100.2     # the phone's VPN address, alone
gorex rexapi lan deny 192.0.2.0/24
gorex rexapi lan listen 0.0.0.0:7297
gorex rexapi lan status
gorex rexapi lan token show         # the pairing token
gorex rexapi lan token rotate       # a new one; every device must pair again
gorex rexapi lan legacy add 192.0.2.40   # a device that cannot send a token
gorex rexapi lan legacy remove 192.0.2.40
gorex rexapi lan legacy list
```

### Pairing token

A caller must be in a network allowed **and** show the listener's
pairing token: 32 random bytes, base64url, kept as `token` in
`rexapi/lan.json` (mode 0600). It goes either as the header
`Authorization: Bearer <token>` or as the query parameter `k=<token>`,
on every request and WebSocket. The gateway compares it in constant time
and takes `k` out of the request before anything logs it.

- **Getting it.** The pairing code holds it in the URL's fragment, which
  a client never sends: `http://192.0.2.10:7297/#k=<token>`. Scan
  **Settings › Server › Local API → Rex QR…**, or paste that URL by hand.
  The web pairing link of `gorex rexapi lan qr` carries it as `&k=` in
  the fragment; the web client reads it from the fragment only, never
  from the page's query, so it never reaches the web server's logs. The
  web client keeps it in the browser's `localStorage` with the host, so a
  script injected into the web client's origin could read it. It sends it
  as `?k=` (no custom header, so no CORS preflight). Rex Go keeps it in
  the iOS Keychain; its hotspot share adds it as `Authorization: Bearer`
  to what it forwards, and never gives it to the browser. On WebTransport the token goes once, as `?k=` on the
  `CONNECT` to `/api/wt`; the session's streams need no token of their
  own, as the session is marked authenticated in the server's own
  context, which no header a client sends can set.
- **Upgrading.** A `lan.json` from before the token gets one the first
  time the gateway reads it (added to the file as it is then; when the
  file cannot be written, the listener stays off with that error rather
  than serve with a token no device can learn), and from then on a
  device without it gets 403: *re-scan the pairing QR code, or run `gorex rexapi lan legacy add
  <IP>`*. The server's log says the same, with the device's address.
- **Rotating.** `gorex rexapi lan token rotate` makes a new token. The
  gateway takes it within a second and closes every connection on the
  local network (HTTP, WebSocket and WebTransport); each device must scan
  the new code.
- **Legacy list.** An app that cannot send a token, such as Rex's own
  app, gets in from an address on `legacy_open`, without the token. The
  list takes single addresses only (`/32` or `/128`; `::ffff:a.b.c.d`
  is the IPv4 address), never a network,
  and the address must be in a network allowed too.

A device in no network allowed gets 403 as well. Every refusal is in the
server's log with the device's address, which is how to find the one to
allow.

Mind what this listener is:

- **Anyone with the token, in a network allowed, gets a full shell as
  you.** So does anyone at an address on the legacy list. Allow as
  little as you can: the phone's address alone (`/32`), or the VPN's
  network rather than the whole home network.
- **It is not encrypted.** Port 7297 is plain HTTP. What you type, what
  the terminals show **and the pairing token** cross the local network
  in the clear: anyone who can sniff that network can take the token
  and use it. A VPN protects the way to the network, not the last hop in
  it. Prefer an encrypted way: tailcat or built-in Tailscale for Rex Go,
  WebTransport (self-signed, pinned certificate) for the web client.

The settings live in `rexapi/lan.json` in GoRex's data directory; the
server's gateway follows a change within a second, without a restart.
**Settings › Server › Local API → Rex QR…** shows this gateway's pairing
address as a code for Rex to scan, as `gorex rexapi pair` does: the
built-in Tailscale address, `https://<machine>-gorex.<tailnet>.ts.net`.
The code holds the address only, not a credential, and the device that
scans it must be on the same tailnet. Until built-in Tailscale is on and
its HTTPS address is ready, the dialog shows the local network
listener's address instead, `http://<address>:7297/#k=<token>`, for a
device on the same network. The dialog shows the address without the
token; the code and Copy carry it.

A session that a GoRex desktop of yours made on this machine (one of its
remote hosts' panes) and that no local tab shows is under **Desktop
terminals**. Opening a terminal there attaches to the existing process.
A desktop counts as yours when it reached this machine over system
Tailscale, which lets in only your own Tailscale user, or paired with it
over tailcat: every paired client sees every session.

## Built-in Tailscale

Like a Rex server, the gateway joins your tailnet as a device of its own,
with a copy of Tailscale inside it: the machine needs no Tailscale
installed, and the device does not clash with a Rex server's. Its name is
this machine's with `-gorex`, such as `studio-gorex`.

The tailnet needs MagicDNS and HTTPS certificates turned on (the admin
console's DNS page). By default the gateway lets in only the Tailscale
user who signed the device in; every other caller gets 403.
`--allow-tailnet-members` lets in everyone the tailnet's access rules
allow.

On Windows and macOS, the desktop's Tailscale discovery uses this same
device: turning **Tailscale discovery and connections** on in Settings
also turns built-in Tailscale on. Sign in with the button there.

## Tailcat

Rex Go reaches the machine over tailcat, at the address of GoRex's
remote access ([REF-012](REF-012-remote-access.md)): WireGuard end to end, directly or
through a DERP relay, with no Tailscale account and no VPN on the phone.
The gateway keeps no tailcat of its own. The session server listens on
port 7297 of its address beside 7464, and lets in only the clients that
may command its layout over 7464: the keys of its allowlist and its
network (an unknown key gets nothing; pairing stays on 7464). For each, it dials
the gateway's socket, `rexapi-tailcat.sock` in GoRex's data directory
(this user only), and writes a line with the client's key and name, then
the bytes. With no gateway there, the connection closes and the client
dials again.

A client over tailcat is identified as
`{"kind": "device", "transport": "tailcat", "display": "<client name>", "path": ["tailcat"]}`.
It gets Rex's API as the owner does over built-in Tailscale, layout
included, but not `server.tailscale.*`. Remove in Settings › Server › Devices,
its sessions no longer shared, or turning remote
access off closes its connections. `server.status` does not list this listener: its address is
a secret.

## Set up

1. Open GoRex.
2. Turn built-in Tailscale on; the GoRex server starts the gateway for it:

   ```sh
   GoRex rexapi tailscale on
   ```

   The first time, it prints a sign-in link: open it and sign in. Or sign
   in without a browser with an auth key:
   `GoRex rexapi tailscale on --auth-key-file key.txt` (the key is used
   once, and never saved or logged). A tailnet run by your own control
   server, such as Headscale, takes its URL:
   `GoRex rexapi tailscale on --control-url https://headscale.example.com`,
   or in Settings › Server, under the Tailscale switch. The URL must be `https`:
   the control traffic itself is encrypted, but the device fetches the
   server's key over the URL unauthenticated, so over `http` anyone on
   the path could swap the key. `http` is accepted only for `localhost`
   or a loopback, private (RFC 1918, `fc00::/7`) or link-local IP
   address, judged as written and not resolved; a name such as
   `http://headscale.lan` and Tailscale's own ranges (`100.64.0.0/10`,
   `fd7a:115c:a1e0::/48`) need `https`. A saved `http` URL that is
   refused keeps the device off, and `GoRex rexapi tailscale status` and
   Settings say why. Turn it off first to switch
   servers; an explicit empty `control_url`
   (`GoRex rexapi call server.tailscale.enable '{"allow_tailnet_members":false,"control_url":""}'`)
   or an empty field in Settings returns the device to Tailscale's own.
3. Wait for `https: available` in `GoRex rexapi tailscale status`.
4. Show the address as a QR code, and scan it with Rex on the phone:

   ```sh
   GoRex rexapi pair
   ```

   The code holds only the address, not a credential: the phone must be on
   the same tailnet, signed in as you.

Built-in Tailscale stays on across restarts of the gateway, with its
sign-in, until `GoRex rexapi tailscale off`. `tailscale logout` signs the
device out; `tailscale rename NAME` renames it.

## Commands

| Command | What it does |
| --- | --- |
| `GoRex rexapi [--listen URL] [--socket PATH] [--tailnet-dir DIR]` | a gateway of its own, for development; the server runs one while remote access, the local network or built-in Tailscale is on |
| `GoRex rexapi lan on \| off \| status` | the listener on the local network |
| `GoRex rexapi lan listen HOST:PORT` | the address it listens on |
| `GoRex rexapi lan allow NETWORK` / `deny NETWORK` | the networks let in: a CIDR, or an address alone |
| `GoRex rexapi lan token show \| rotate` | the pairing token; rotate makes a new one and closes every connection on the local network |
| `GoRex rexapi lan legacy add ADDRESS \| remove ADDRESS \| list` | addresses let in without the token, for apps that cannot send one: single addresses only |
| `GoRex rexapi lan qr [--origin URL]` | the web client's pairing link and QR code for WebTransport, with the token |
| `GoRex rexapi web allow ORIGIN` / `deny ORIGIN` | the web pages trusted, by origin, such as `https://gorex-web.example.workers.dev`: `http(s)://host[:port]`, no path or wildcard; in `rexapi/web.json`, followed within a second (docs/REF-007-web-client.md) |
| `GoRex rexapi web host add NAME` / `host remove NAME` | the host names the gateway answers besides `localhost`, IP addresses and built-in Tailscale's names: a DNS name, no port or wildcard; in `rexapi/web.json` |
| `GoRex rexapi web status` | the web pages trusted, and the host names added |
| `GoRex rexapi tailscale on [--hostname NAME] [--control-url URL] [--allow-tailnet-members] [--auth-key-file FILE]` | turn built-in Tailscale on |
| `GoRex rexapi tailscale off \| login \| logout \| rename NAME \| status` | the rest of `server.tailscale.*`, and its status |
| `GoRex rexapi pair [--json]` | the tailnet address as a QR code |
| `GoRex rexapi call METHOD [JSON]` | call any method, as `rex api call` does |
| `gorex do [-S HOST] METHOD [KEY=VALUE…]` | call a method of the gateway, with its arguments as words ([REF-001](REF-001-cli.md)) |

The gateway's state lives in `rexapi/` in GoRex's data directory.
`GOREX_REXAPI_SOCKET` moves the socket, for a data directory whose path is
too long for one.

## What differs from a Rex server

The wire is Rex's; where GoRex cannot do what Rex does, the method fails
with the error code Rex's documentation gives the closest meaning, and
says why. The full list is in `internal/rexapi/doc.go`. The ones a user
meets:

- Floating layers are shown, but not made or closed from a Rex client:
  the GoRex window takes no such commands yet. A hidden floating pane is
  a minimized layer: its header has a minimize button, a chip over the
  tab shows it again, and `session.set_layer_state` minimizes it and
  brings it back from a Rex client, with the focus when asked.
- `server.stop` stops the session server (local socket only). With the GoRex
  app open, the app starts a new server a moment later, so it works as a
  restart; quit the app first to keep the server down. `if_idle` refuses while
  any session, shell or other client is in use.
- There are no detached blocks, Lua scripts, configuration file or host
  list: `client.set_script`, `hosts.put` and the like fail with
  `not_supported`, and `client.keymap` is empty. `client.perform` does
  what [Asking a client to open a URL](#asking-a-client-to-open-a-url)
  describes.
- Every ID lasts: a window is named by its tab's own ID, which GoRex
  keeps in the layout, so windows, sessions and blocks keep their IDs
  across restarts of the gateway and of GoRex.
- Closing a session's last window leaves its space empty, as a Rex
  session goes on with no windows: make the next window from the client.
  A GoRex window that showed it shows another space, or closes. On the
  desktop the space goes with its last tab instead.
- A new window made with the focus in a session no GoRex window shows
  brings that session's space into view, in the GoRex window focused
  last, or in the next one to open within 30 seconds; one made without
  the focus leaves every GoRex window where it is.
- An app action still needs the GoRex window, and fails with `conflict`
  without it. Closing a window or session that holds a pane of another
  host drops that pane, and the GoRex app ends its session on that host,
  as it ends one its user closes: at once, or once the app runs and the
  host is connected again.
- Tabs and panes of remote hosts are left out of the views. GoRex's
  own `GET /api/spaces` tells which they are (below).
- Built-in Tailscale's sign-in link, `auth_url`, goes only to the local
  socket: whoever opens it first claims the device. Over the local
  network or the tailnet, `server.status`, `session.bootstrap`'s
  `server_status` and `tailscale_status_changed` leave it out, so such a
  client sees `needs_login` with no link, and a new link alone sends it
  no event. Get the link on this machine, from
  `GoRex rexapi tailscale status` or `GoRex rexapi tailscale login`.
- Revision 8's `data_tickets` on `session.bootstrap` is served: a client
  that asks for the terminal blocks gets a ticket for each one, and opens
  its terminals without a `data.connect` round trip each. Only terminals
  have tickets, since every GoRex block is a terminal.
- Revision 12's `listeners` on `server.status`, and on
  `session.bootstrap`'s `server_status`, lists the local socket first, as
  the primary endpoint (`peer_credentials`; on Windows its admission is
  left out), then `--listen`'s port and the local network's listener
  while it listens (`anonymous`), each with the address it is bound to.
  Built-in Tailscale is not in the list, as on a Rex server: `tailscale`
  describes it.
- A terminal's data stream can start over in the middle. The gateway
  reads the session's output all the time, so the GoRex server never
  drops it as a client too far behind. A connection slower than the
  program prints falls behind the gateway instead. Once the gateway holds
  2 MiB of output that came after the newest snapshot and that the
  connection did not take, it drops those bytes, and the output that
  follows. Once a connection has taken all the bytes kept, and at least a
  second has passed since the last resync, the gateway attaches to the
  session again. A stream with no connection first waits for a client to
  resume it. The gateway then sends on the same stream, in order:
  1. `ESC \` (which ends any string or sequence left open), RIS, and the
     sequences that clear the screen and scrollback;
  2. a `resize` message with the session's size;
  3. a `terminal_reset` message (`{"type":"terminal_reset"}`), GoRex's
     own;
  4. the screen, with up to 256 KiB of scrollback, as escape sequences;
  5. the `theme` message, if a client set one, and `child_exited`, if
     the program ended.

  Then the output follows. The byte counts of a resume stay those of the
  stream. RIS keeps the colours a client gave its terminal, but resets
  the cursor style: on `terminal_reset`, a client sets again what it set
  on the terminal itself (the web client sets its cursor again). The
  gateway does the same when the GoRex server ends its attach while the
  session runs. A RIS in the session's output, as the GoRex server sends
  when its own client falls behind or the terminal is reset, is followed
  by `terminal_reset` too. When it cannot attach again, the stream closes with
  `4000` if the session is gone, sends `child_exited` if the program
  ended, and else closes with `1011`. It also closes with `1011` when an
  attach ends with no output after its snapshot.

## Asking a client to open a URL

Rex's API has no way for a server to ask one of its clients to do
something; `client.perform` was `not_supported`. The gateway now asks,
with two events of the change stream, and one method of GoRex's own:

```
→ {"type": "event", "payload": {"type": "client_perform_requested",
   "payload": {"call_id": "7", "action": "url.open",
               "args": {"url": "https://example.com"},
               "timeout_ms": 15000}}}
← {"type": "request", "id": "…", "method": "client.reply",
   "payload": {"call_id": "7", "result": {"opened": "safari"}}}
→ {"type": "event", "payload": {"type": "client_perform_ended",
   "payload": {"call_id": "7", "reason": "replied"}}}
```

- `client.perform` takes `client_id` (optional), `action`, `args` and
  `timeout_ms`. `action` names a creator and a method: `url.open` is the
  one this server performs, and another fails with `not_supported`.
- `client.url.open` is the same call for a URL: `{"url": "…",
  "client_id": "…"}`. It is GoRex's own method, listed by
  `session.help`, `help.all` and `/llms.txt`.
- `url` is absolute, as `https://example.com`, `mailto:…` or
  `file:///…`, and at most 8192 bytes; `args` carries it unchanged. The
  client opens it; what it opened comes back as `result.opened`, one of
  `safari`, `mail`, `browser`, `quicklook` or `external`.
- Without `client_id` the call goes to the single online app client.
  With none, or several, it fails with `bad_request` and names what to
  do; `client_id` names one.
- Only while Remote Control is on (`gorex remote control on`, Settings ›
  General on the device): otherwise the code is `remote_control_off`,
  and the message is `Turn on Remote Control in Settings > General on
  the device.`
- `timeout_ms` defaults to 15000 and a longer one is clamped to 120000.
  The timeout, the asking connection closing, a stopped gateway or the
  client's connection ending all send `client_perform_ended`, with
  `timeout`, `cancelled`, `cancelled` or `client_gone`, and forget the
  call; the method gets `timeout`, `cancelled` or `client_unavailable`.
- Call ids are one sequence with the prompts' (`client_prompt_requested`),
  so a `client.reply` names one call of that connection. The connection
  that was asked is the one whose reply counts; another gets
  `not_found`, as does a reply to a call that ended.
- `client_perform_requested` and `client_perform_ended` first appear at
  API revision 19, and go only to the connection of the client they
  name; a client at an older revision is not asked.
- `gorex do` calls it from the command line
  ([REF-001](REF-001-cli.md)): `gorex do client.url.open url=https://example.com`.

## Spaces across hosts

A GoRex space may hold panes of this machine and of remote hosts. Each
host's gateway shows its own terminals only, and Rex Go connects to each
host apart. To show the desktop's spaces as they are, the gateway tells
its own clients, at `GET /api/spaces`, which panes of other hosts each
space holds, named as those hosts' own gateways name them:

```json
{"machine_id": "9c63…", "sessions": [{"session_id": "session:…", "revision": 4,
  "remote_blocks": [{"machine": "f4b7…", "block_id": "block:…"}]}]}
```

- `machine_id` is a machine's lasting ID: a hash of its GoRex client key,
  the same whichever address reaches it, and no user-editable name. The
  desktop learns each host's from the host's hello, and keeps it in
  `hosts.json` as `machine`.
- A client shows a remote block only through its own connection to that
  machine's gateway, which it was let into there. The answer holds no
  address, key nor name of a host, and opens nothing: a block of a
  machine the client does not reach is of no use to it.
- The welcome lists the feature `gorex.spaces` when the gateway serves
  it. Rex's views are unchanged, but a change of a space's remote blocks
  is a new revision of its session, so a client reads them again on
  `session_view_changed`.

Rex Go groups windows by these spaces by default (Settings › Grouping):
a desktop's space lists its windows on other hosts too, which leave
their own host's list. Those of a host it has not added, or that is
offline, are left out.

## Moving a window to another session

Rex's API moves a window only within its session (`session.move_window`);
`session.move` orders sessions. GoRex's own method `gorex.move_window`
moves a window to another session, as the desktop's Move to Space moves a
tab to another space. The welcome lists the feature `gorex.move_window`
when the GoRex server can make the move (`CapabilityTabToSpace`, its
`tab.to_space` command); call it only then.

```
→ {"method": "gorex.move_window",
   "payload": {"session_id": "<session>", "window_id": "<window>",
               "to_session_id": "<other session>",
               "before_window_id": "<window of the other session>"}}
← {"revision": 42, "to_revision": 7}
```

- `before_window_id` is optional: without it the window goes to the end.
- The window keeps its ID, label, layout, floating layers, focus and
  zoom. Its blocks keep their IDs, and their programs go on.
- The other session's active window stays. The session the window left
  makes the next window active, else the one before it.
- The window that was a session's last destroys the session, as the
  desktop's space goes with its last tab: the result has
  `"session_destroyed": true` and no `revision`, and the connections that
  hear of every session get `session_destroyed`.
- The session left sends `window_closed`, `block_closed` for each block
  and `session_view_changed`; the session reached sends `window_created`,
  `block_created` for each block and `session_view_changed`.
- An owner of a block that is not attached to the session the block went
  to loses it: the next attached client in line gets it
  (`block_owner_changed`, reason `disconnect`).
- Errors: `conflict` (the connection is not attached to `session_id`),
  `session_not_found`, `not_found` (a window not in its session),
  `bad_request` (`to_session_id` is `session_id`, a missing or unknown
  argument), `not_supported` (the GoRex server is older).

`session.help`, `help.all` and `/llms.txt` describe it after Rex's
methods; `/api/help` is Rex's document as it is.

## Seen program status

A program's `done` and `error` records (OSC 7501) stay until the user
sees them. The GoRex server keeps when they were seen, per session, so
every client agrees: the desktop's panes and Rex Go read the same time,
and a record seen on one device is seen on all, after a restart too.
The welcome lists the feature `gorex.see_block` when the server keeps it
(`CapabilityStatusSeen`); call it only then.

```
→ {"method": "gorex.see_block",
   "payload": {"session_id": "<session>", "block_id": "<block>",
               "seen_at": "2026-11-13T09:30:00Z"}}
← {}
```

- `seen_at` is the `updated_at` of the latest done or error record the user saw. A time
  of a whole second, as `updated_at` has, covers that second.
- The seen time only moves forward, and never past the block's latest
  `done` or `error` record. Within one second, a second `done` or `error`
  record after the one seen reads as seen too, as `updated_at` has whole
  seconds.
- `com.superlogical.terminal.program_status` and the
  `program_status_changed` event carry `seen_at` beside `records` once a
  client saw some; a change of it sends `program_status_changed`. A
  `done` or `error` record whose `updated_at` is not after `seen_at` was
  seen, as the desktop's `MostUrgent` reads it.
- Errors: `conflict` (the connection is not attached to `session_id`),
  `not_found` (a block not in its session), `bad_request` (a missing,
  unknown or malformed argument), `not_supported` (the GoRex server is
  older).

## Projects

A project is a folder of the host, in a space (`docs/MOD-002-projects.md`). Each
GoRex workspace is a Rex session: a project, or the host's one workspace
of tabs with no project. GoRex's own methods name a project by its
session ID (`project_id`), a tab by its window ID (`tab_id`) and a pane by
its block ID (`pane_id`), so an ID from a Rex method passes unchanged.

- The welcome lists the feature and its version, when the GoRex server
  keeps projects so (`CapabilityProjects`); call the methods only then.
  A welcome with `gorex.projects` but no `feature_versions` entry is a
  host of v0.38.0 to v0.40.x:

  ```json
  {"type": "welcome", "features": ["gorex.spaces", "…", "gorex.projects"],
   "feature_versions": {"gorex.projects": 2}, "…": "…"}
  ```

- Each session in `session.list`, `session_created` and every view carries
  `project`; `{}` for the tabs with no project. `space` is left out for
  Default, `used` (RFC 3339) until a tab of the project took input or was
  made, `color` (a preset or `#rrggbb`) left out for the default color.
  `home_machine` is this machine, for clients of v0.38.0 to v0.40.x
  (deprecated). Rex's apps ignore the field.

  ```json
  {"session_id": "session:…", "label": "windflow",
   "project": {"dir": "/home/me/code/windflow", "space": "Work",
               "used": "2026-11-18T09:30:00Z", "color": "teal",
               "home_machine": "9c63…"}}
  ```

- `gorex.project.create {name, dir, space}` → `{project_id, tab_id}`: the
  project and its first tab in the folder. `dir` goes through
  `rex.VolumePath` first (a device or pipe path is `bad_request`), then a
  folder not there is `not_found`. The folder is kept as `gorex.dir.list`
  names it, its symlinks resolved (on Windows in the case it has on disk),
  so two paths of one folder (`/tmp/x`, `/private/tmp/x`) are one
  project; the same holds for `gorex.project.adopt` and `set_home`. A folder that is a project of this host
  already answers an error, with the project's ID in the error object:

  ```
  ← {"type": "response", "id": "…",
     "error": {"code": "exists", "message": "/home/me/code/windflow is a project already",
               "status": 409, "project_id": "session:…"}}
  ```

- `gorex.project.adopt {project?: {name, dir, space}, tabs: [{title, split}]}`
  → `{project_id}`: arranges panes that run already into the tabs given,
  in the project, made unless the host has one of the folder (a folder
  not there makes none: the tabs go to the tabs with no project). Each
  `split` is a tree of `{"pane_id": "block:…"}` leaves and
  `{"vertical", "ratio", "a", "b"}` splits. It starts no shell and opens no
  tab of its own; an unknown pane is skipped; each pane leaves the tab it
  was in; adopting again changes nothing.
- `gorex.project.move {tab_id, project_id}` → `{project_id, tab_id}`:
  moves a tab with its panes; `project_id` `""` is the tabs with no
  project. The project it leaves stays.
- `gorex.project.update {project_id, name?, color?, space?}` →
  `{project_id, project}`; `space` `""` is Default, left out keeps it;
  `color` `"default"` gives the default color back, `""` keeps it.
- `gorex.space.rename {from, to}` → `{projects}`: every project of this
  host of space `from` goes to `to`.
- `gorex.space.delete {name}` → `{projects}`: every project of this host
  of space `name` goes to Default, and `name` leaves the names the host
  offers. No tab closes and no shell stops. An empty `name` (Default)
  fails with `bad_request`. A host of v0.41.0 has no such method; a
  client sends it `gorex.space.rename {from: name, to: ""}` instead.
- `gorex.space.list` → `{spaces}`: the names this host's projects carry,
  then those it offers though none does (the spaces of a layout of before
  projects). `""` is Default.
- `session.new_window` without a `cwd`, in a project, starts in the
  folder; a folder gone fails with `conflict` (`folder_missing`) and
  starts no shell. A `cwd` given wins.
- `gorex.project.set_home {session_id, machine_id, dir}` → `{revision, project}`
  is deprecated, and goes once phases 3 and 4 of `docs/MOD-002-projects.md` ship.
  It stays for Rex Go 1.1 and the web client of v0.39.0, which make a
  project as `session.create` then `set_home`. It sets a folder of this
  machine only: another `machine_id` fails with `bad_request`, a folder
  that is a project already with `exists` (and `project_id`), a
  `machine_id` of `""` clears the folder.
- `gorex.spaces_apply` reads `home_machine` and `dir` and ignores them. A
  space no session is makes no workspace: its windows go to the tabs with
  no project, but a project's windows stay.
- Errors: `bad_request`, `not_found`, `exists`, `conflict`,
  `not_supported` (the GoRex server is older).

## Files of a host

The web client opens a file path printed in a pane as the desktop does
(docs/WEB-001-open-files.md). The welcome lists the feature
`gorex.download` when the GoRex server sends files
(`CapabilityFileTransfer`). It takes two steps.

`com.superlogical.terminal.download_begin`, a block method like
`upload_begin`, opens the file with `file.get` for the block's session
and answers a ticket:

```
→ {"method": "com.superlogical.terminal.download_begin",
   "payload": {"session_id": "<session>", "block_id": "<block>",
               "args": {"path": "<path>"}}}
← {"ticket": "<base64url>", "name": "report.png", "size": 48213,
   "mtime": "2026-11-12T09:30:00Z", "type": "image/png"}
```

- `path` is absolute, from `~/`, or relative to the directory of the
  block's program in the foreground, else the session's.
- `type` is a guess from the name's extension; `mtime` is left out when
  the server sends none.
- A ticket is good for one download, and lapses after 60 s unused or
  when its control connection closes, which closes its `file.get`. A
  control connection holds at most 4.
- Errors: `not_found` (no block, or its session ended), `is_folder`,
  `not_regular` (a FIFO, a device, a socket), `no_file`, `denied` (a
  file this user may not read, or a symlink on the path that leads out
  of its folder),
  `too_large` (over 1 GiB), `not_supported` (the server sends no files),
  `conflict` (4 tickets open already), `bad_request`, else `internal`
  with the server's text. Each refusal is logged with its code.

`GET /api/download?ticket=…` streams the ticket's file, once: `200` with
`Content-Type: application/octet-stream`, `Content-Length`,
`Last-Modified`, `Cache-Control: no-store`, `X-Content-Type-Options:
nosniff`, and `Content-Disposition: attachment` with an ASCII
`filename=` and, for any other name, `filename*=utf-8''…`. A trusted page
also gets `Access-Control-Expose-Headers: Content-Disposition,
Content-Length`. An unknown, used or lapsed ticket gets `404`. A file
that ends short of its size aborts the response. `Range` is not taken.
Each download is logged as `rexapi: download <client address> <block>
<path> <bytes>`.

## Directories of a host

A folder picker, as the one of a project's folder (docs/MOD-002-projects.md),
browses a host's directories with GoRex's own method `gorex.dir.list`.
The welcome lists the feature `gorex.dir_list` when the GoRex server
lists directories (`CapabilityDirList`, its `dir.list` op); call it only
then. It lists this machine's directories: a client lists another host's
through that host's own gateway.

```
→ {"method": "gorex.dir.list", "payload": {"path": "~/src", "hidden": false}}
← {"path": "/home/user/src", "parent": "/home/user", "home": "/home/user",
   "dirs": ["api", "web"], "more": false}
```

- `path` is absolute, `~` or `~/…` of the home directory, or relative to
  it; left out or empty, it is the home directory. It is cleaned, so
  `..` goes up a name, and then its symlinks are resolved: the result's
  `path` is the directory listed. Windows' junctions (mount points) are
  not resolved, as Go's `filepath.EvalSymlinks` leaves them: the path
  goes through them as it was asked. A loop of symlinks is `not_found`.
- `/` is the top of the machine. On Windows it lists the drives, each as
  its root (`C:\`), and it is the `parent` of a drive's root. A share's
  root (`\\server\share`) has no parent.
- On Windows, a drive with no root after it is of the drive's root:
  `C:` is `C:\`, and `C:x` is `C:\x`. A path rooted with no drive (`\x`,
  `/x`) and an incomplete share (`//`, `\\server`) are `not_found`, with
  no `parent`.
- A child's path is `path` and its name joined with `/`; the server
  cleans it (to `\` on Windows). At Windows' drives, each name is a path
  of its own.
- `dirs` holds directories only, and symlinks and junctions to one, never files,
  sorted without regard to case, at most 2000; `more` is true when there
  were more. Hidden ones, a name with a leading dot and on Windows one of
  the hidden attribute, come only with `hidden: true`.
- `parent` is `""` at the top. `home` is the home directory of the user
  the sessions run as, its symlinks resolved.
- A directory that is not there answers `code: "not_found"`, and one this
  machine's user may not read `code: "denied"`, with `path`, `parent`
  and `home` still set, so a picker can go elsewhere.
- The server lists aside from the connection's other requests, two at a
  time per connection and 16 in all, and gives up on a listing after 10
  seconds: a directory on a mount that hangs, as an SMB or NFS share
  whose server is gone, fails the call with `internal` and holds nothing
  else. A third listing on a connection, or one past the server's 16, is
  refused with `conflict`: try again later. A listing past its deadline
  goes on counting toward the 16 till the system returns it, so a host
  with mounts that hang may refuse listings till they return, or till
  the GoRex server restarts.
- It is allowed to the callers that may take a file with
  `download_begin` (the server's `file.get`), which reads any path the
  sessions' user may read already; through the gateway, those are the callers of
  `session.create`. A stopping gateway refuses it with `conflict`, as it
  does `session.create`.
- Errors: `bad_request` (an unknown or malformed argument),
  `not_supported` (the GoRex server is older), `conflict` (the gateway is
  stopping, or too many listings run), else `internal` with the server's
  text (a listing over 10 seconds, or another failure).

`gorex.dir.mkdir` makes a directory, with its parents: the folder the New
Project sheet's "Create & Add" names. The welcome lists the feature
`gorex.dir_mkdir` (`CapabilityDirMkdir`); a server without it answers
`not_supported`.

```
→ {"method": "gorex.dir.mkdir", "payload": {"path": "~/src/new"}}
← {}
```

- `path` reads as `gorex.dir.list`'s does: absolute, `~` or `~/…` of the
  home directory, or relative to it; a drive's top is refused, and a
  device or pipe path too.
- The folder and its parents are made as the sessions' user with mode
  `0755`; a folder already there is a success.
- It is allowed to the callers that may list directories. A stopping
  gateway refuses it with `conflict`.
- Errors: `bad_request`, `not_supported`, `conflict`, else `internal`
  with the server's text (permission denied among them).

## Lifecycles

A caller that creates tabs for tasks — `gorex delegate`, a coordinator,
an app's quick launcher — uses the server's lifecycle protocol
([MOD-017](MOD-017-lifecycle.md)) rather than composing `session.new_window`
and `session.new_split`. The welcome lists the feature `gorex.lifecycle`
and `feature_versions: {"gorex.lifecycle": 1}` when the GoRex server
serves it (`CapabilityLifecycle`); call the methods only then. A caller
names every task by `(owner, id)`, so a retry after a dropped connection
returns the same tab instead of a second one.

```
→ {"method": "gorex.lifecycle.spawn",
   "payload": {"id": "example-42", "owner": "ci", "kind": "agent",
               "dir": "~/src/gorex", "agent": {"id": "claude"},
               "prompt": "Fix the startup overlay", "wait_until": "ready"}}
← {"created": true,
   "lifecycle": {"id": "example-42", "owner": "ci", "kind": "agent",
                 "state": "busy", "seq": 5,
                 "project_id": "session:…", "tab_id": "window:…",
                 "pane_ids": ["block:…"], "agent_session": "…"}}
```

- `spawn` (`id`, `owner`, required; `kind` agent or shell; `dir`, `name`,
  `project_id`, `space`, `agent` `{id, mode, resume}`, `prompt`, `keep`,
  `keep_branch`, `branch`, `ttl_ms`, `wait_until`) places the tab in one
  layout commit, starts its panes, and delivers the first prompt.
  `wait_until` is `spawning` (return once the tab is placed), `ready` (the
  default: the first prompt is accepted) or `idle` (the first turn
  ended). Repeating it with the same options returns the same record with
  `created: false`; different options fail with `conflict`. A spawn that
  fails before `ready` closes what it made and answers the record in
  `failed`, with `error`, `error_code` and `raw_capture`.
- The record carries `state` (`pending`, `spawning`, `awaiting_prompt`,
  `ready`, `busy`, `idle`, `closing`, `closed`, `failed`), a rising `seq`,
  `project_id` (a session), `tab_id` (a window), `pane_ids` and `panes`
  (block IDs and the server's `sid`s), `agent_session`, `turn`, `result`,
  `error`, `rolled_back`, `keep`, `keep_branch`, `branch`, `ttl_ms`,
  `took_over_at`, and when it was created and updated. A terminal record
  stays addressable for 24 hours (at most 1,000 per host), so a late retry
  sees the tombstone rather than a new tab.
- `get` takes `id` and `owner`, or `session_id` (the session of the
  lifecycle's project, or a pane's `sid`) or `tab_id`; a project with
  several lifecycles answers `conflict` naming their IDs.
  `include_capture` reads the primary pane's live screen into
  `raw_capture`. A miss is `not_found`.
- `list` filters `owner`, `prefix`, `state` (or `states`), `project_id`
  and `space`, oldest first, answering `lifecycles`.
- `send` (`id`, `prompt`, optional `owner`, `turn`, `async`,
  `timeout_ms`) delivers a warm turn with the same paste, echo and Return
  checks as delegate; `turn` makes a repeated send idempotent. It answers
  the record and `turn` (`session`, `status`, `exit_code`,
  `agent_session`, `result`, `raw_capture`, `error`).
- `close` (`id` or `session_id`, `keep_branch` true by default, `force`)
  ends the tab; a second close returns the closed record. A tab a human
  took over fails with `conflict` unless `force`. A worktree is removed
  only when `keep_branch` is false, and never with `--force`: one with
  uncommitted changes stays, with `error_code: "worktree_kept"` and git's
  reason.
- `reap` (`owner`, `prefix`, `state`, `project_id`, `space`, `idle_for_ms`,
  `include_failed`, `force`, `dry_run`) closes the idle, expired or
  terminal records a filter selects in one batch, answering `reaped` and
  `skipped_taken_over`: a tab a human took over stays unless `force`. A
  `dry_run` names what it would reap and closes nothing.

Every transition is the server event `gorex.lifecycle_changed`, sent to
the connections of the lifecycle's project and to those that asked for
every event (`session.attach_all` with `event_scope: "all"`). Its payload
is the record with `previous_state`, so a client waits on the stream
rather than polling or reading the screen:

```
← {"type": "event", "seq": 104,
   "payload": {"type": "session_event",
               "payload": {"session_id": "session:…",
                           "event": {"type": "gorex.lifecycle_changed",
                                     "payload": {"id": "example-42",
                                                 "state": "idle",
                                                 "previous_state": "busy",
                                                 "seq": 7, "turn": 1}}}}}
```

Errors: `bad_request` (an unknown or malformed argument, an unknown
state, or no `id` and `owner` for spawn), `not_found`, `conflict`
(idempotency, a taken-over tab, or a project with several lifecycles),
`not_supported` (the GoRex server is older), else `internal` with the
server's text.

## Troubleshooting

| Symptom | Check |
| --- | --- |
| `GoRex is not running on this machine` | Open GoRex first: the gateway starts no server. |
| `tailscale: needs_login` | Open the `sign in` link of `GoRex rexapi tailscale status`, or run `GoRex rexapi tailscale login` for a new one. |
| `https: pending` stays, or Tailscale turns off with an error | Turn on MagicDNS and HTTPS in the tailnet's admin console, then `GoRex rexapi tailscale on` again. |
| The phone gets 403 | It is signed in to Tailscale as another user, or is a tagged device: sign it in as you, or turn on `--allow-tailnet-members`. |
| A page or client gets 421 | It reached the gateway by a name the gateway doesn't know: use its IP address, `localhost` or the tailnet name, or add the name with `GoRex rexapi web host add NAME`. |
| `no Rex API gateway on …` | The gateway is not running, or listens on another socket (`--socket`, `GOREX_REXAPI_SOCKET`). |
