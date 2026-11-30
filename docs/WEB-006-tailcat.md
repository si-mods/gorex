---
name: WEB-006
description: "The web client becomes a tailcat client of a GoRex host: a device key the browser keeps, DERP over WebSocket, and the usual pairing window. Use when you change the web tailcat engine, its keys or its pairing."
metadata:
  created: "2026-11-23"
  updated: "2026-11-30"
---

# WEB-006: Web client over tailcat

Status: proposal.

This doc designs the browser tailcat path deferred by [`NET-002`](NET-002-host-links.md) (Phase 7) and [`NET-004`](NET-004-public-relay.md) (Phase 3). The web client runs tailcat in WebAssembly, persists a device key in browser storage, and pairs through the host's existing pairing window.

## Problem

Today the web client ([`REF-007`](REF-007-web-client.md)) connects only via unencrypted LAN HTTP or the in-page Tailscale node ([`WEB-002`](WEB-002-tailscale.md)), which requires a Tailscale account, interactive sign-in, and turns the tab into a full tailnet device. Users on borrowed machines or without Tailscale have no encrypted remote path. [`NET-004`](NET-004-public-relay.md) provides a public-certificate DERP relay (`derp.gorex.uk`), leaving only the browser tailcat client, key storage, and pairing UX to build.

## Goal

- Let users paste a host's tailcat address (`rexgo://tailcat?a=…&n=…` or bare `tc…`), compare fingerprints, and approve on the host with no Tailscale account or shared LAN.
- Run entirely over `wss:` DERP with one persistent device key per browser (with a **This tab only** option), tab-locked to one tab at a time, appearing in the host's Devices list as a revocable device without needing `web allow` origin rules.

## Non-goals

- Direct UDP paths (browsers have no UDP; all traffic is relayed) or connecting to a host's self-signed embedded relay ([`NET-002`](NET-002-host-links.md); browsers cannot pin certs).
- Separate-origin node frame (keys live in the page origin for now, sharing Phase 4 with [`WEB-002`](WEB-002-tailscale.md)).
- Camera QR scanning (paste first), new host listeners/protocols ([`IOS-002`](IOS-002-tailcat.md) already serves `RemotePort` pairing and gateway port 7297), opening `derp.gorex.uk` admission, or acting as a host.

## Design

```text
Web page (web/src/tailcat.ts, IndexedDB key + Web Lock) ──► web/tailcat wasm (tailcat.Client + wsclient)
                                                                 │ wss://<relay>/derp (subprotocol "derp")
                                                                 ▼
                                                            DERP relay (public TLS cert + AddWebSocketSupport)
                                                                 │ WireGuard
                                                                 ▼
                                                            GoRex host (RemotePort pair / 7297 gateway HTTP)
```

### Pair via the existing host window and diagnose relay refusals

- Desktop's **Add a device** QR dialog adds a copyable `rexgo://tailcat?a=<address>&n=<name>` string with Copy (matching `gorex remote address`); web **Add host** accepts that link or a bare `tc…` address and rejects anything else.
- Web pairs with a default editable device name (`web-<4 random chars>`, mirroring Rex Go's `iphone-rex-kqzt`), displays the returned fingerprint for comparison, shows waiting/refused states, and connects on approval like any other host.
- Settings shows copyable **This browser's key** (`nodekey:…`) used for both host Devices and relay allowlists ([`NET-004`](NET-004-public-relay.md)); the key persists in IndexedDB by default, with a **This tab only** memory-only option (warning that reloads create a new device) and a required `navigator.locks` + `BroadcastChannel` tab lock (preventing two tailcat clients from sharing one key).
- If `check(address)` sees a pinned-cert self-hosted relay (IP + `sha256-raw:`), connect fails immediately explaining that browsers need the host's DERP-homed address.
- If pairing drops with a bare close at an allowlisted relay, the page probes `GET /derp/admit?key=<key>` ([`NET-004`](NET-004-public-relay.md)) using the relay base URL from `check`: a negative answer reports a relay refusal naming the browser's Device key instead of a generic host refusal.

### Build a lean `web/tailcat` wasm engine sharing `web/jsbridge`

- `web/tailcat` (`package main`, `//go:build js && wasm`) exposes `gorexTailcat(config)` and shares the build pipeline, compressed hashed asset, lazy loader, and `web/jsbridge` (promises, streamed responses, `web/wsclient`) with `web/tailnet`.
- Engine calls: `key()`, `privkey()`, `check(address)`, `pair(address, name)` (`remote.pair` JSON line to `RemotePort`, `internal/rex/remote.go` `pairConn`), `request(address, method, path, headers, body, timeoutMs)` (plain HTTP/1.1 over WireGuard `DialTCPPort(7297)`), `socket(address, path, protocol, emit)` (`web/wsclient`), and `close(address)`.
- Uses one `tailcat.Client` (`github.com/tailscale/tailcat`) per address with no `LocalBackend`, no control client, no TLS/`bakedroots`, and no `derpmap.json` fetch (`ConnInfo` embeds the region); under `GOOS=js`, `derphttp` automatically dials `wss://<relay>/derp` (`derp` subprotocol) using browser TLS verification.
- On the page, `web/src/tailcat.ts` + `catstore.ts` + `catengine.ts` mirror `tailnet.ts`, storing `kind: "tailcat"` and `address` (kept secret, never logged or shown back in Edit; `url` holds `"tailcat"`); `web/_headers` already allows `wss:` in `connect-src`.
- Relays need three properties: a public CA TLS cert, `derpserver.AddWebSocketSupport` (`si-mods/gorex-relay` and upstream `derper`), and the browser's `nodekey:` on `derp-allowed.json` if allowlisted. Host `identify` (`internal/rexapi/tailcat.go`) already treats tailcat streams as `kind: "device"` with no `Origin` header required.

## Failure modes

- **Machine's own pinned-cert relay address pasted**: `check(address)` fails fast with a clear message directing the user to the host's DERP-homed address.
- **Relay allowlist rejects browser key**: DERP closes silently; `GET /derp/admit?key=<key>` disambiguates relay refusal and displays the browser's `nodekey:` for the operator.
- **Two tabs open with the same device key**: Web Lock blocks the second tab and offers takeover so two `tailcat.Client` instances never steal each other's packets.
- **Browser storage cleared or key revoked**: clearing IndexedDB generates a new key requiring re-pairing (old host allowlist entry stays until removed); host Remove closes relayed connections immediately and surfaces refusal on the host row.

## Alternatives

- **Browser `tailcat` wasm over `wss:` DERP**: chosen, because it needs no Tailscale account or server-side credentials while reusing the host's existing pairing window and `RemotePort`/7297 listeners.
- **Tailnet path only ([`WEB-002`](WEB-002-tailscale.md))**: rejected as the only path, because it requires a Tailscale account and exposes the full tailnet to the tab.
- **Hosted proxy joining the tailnet / extending [`NET-003`](NET-003-push-relay.md) push API**: rejected, because a proxy holds user credentials and a POST push API cannot carry terminal streams.
- **Separate page-local TLS pairing listener / memory-only device key**: rejected, because `RemotePort` pairing already exists without a cert and memory-only keys would force re-pairing on every reload.

## Security

- The device key lives in page-origin IndexedDB (same XSS exposure as [`WEB-002`](WEB-002-tailscale.md) until the Phase 4 node frame, but narrower: reaches only paired hosts over tailcat).
- Tailcat addresses contain the server key and pre-shared key; the page never logs them, never puts them in URLs, and hides them in Edit forms.
- Host allowlist, relay allowlist, and relay visibility (keys, ciphertext, timing/size only) remain unchanged from [`NET-002`](NET-002-host-links.md).

## Migration

- Zero host format, protocol, or listener changes. `gorex.hosts` entries add `kind` and `address` without breaking existing fields; older pages never write such entries.

## Tests

- **Engine (`GOOS=js GOARCH=wasm`)**: compiles and connects via WebSocket DERP against a test `derpserver` wrapped with `AddWebSocketSupport`.
- **Pairing & transport**: `pair` returns fingerprint (window open), pending error, and refusal (window closed); `request`/`socket` open control WS and stream responses over a local `derpserver`.
- **Tab lock & browser E2E**: second tab cannot steal key without taking lock; full flow (pair, terminal, reload reconnect, host Remove refusal) tested through both the tailcat fleet and a self-hosted WS `derpserver`; verify `derp.gorex.uk` answers `Upgrade: websocket` (`derp` subprotocol).

## Phases

1. **Spike & engine**: build `web/tailcat` for `js/wasm`, verify pair/session over local WS `derpserver`, settle open questions.
2. **Web page**: `web/src/tailcat.ts`, host form, pairing UI, key display, tab lock.
3. **Host & relay**: copyable address in desktop QR dialog and `si-mods/gorex-relay` WebSocket deployment note.

## Open questions

1. **Does the `tailcat.dev` fleet accept DERP over WebSocket?** Likely yes (upstream ships `web/main_js.go`), verify in Phase 1 spike.
2. **Does `derp.gorex.uk` wrap its handler with `AddWebSocketSupport`?** Check in `si-mods/gorex-relay`; add in Phase 3 if missing.
3. **Wasm asset size**: verify `web/tailcat` fits well under Cloudflare's 25 MiB stored limit (should be smaller than `web/tailnet`).
4. **Default pairing name**: `web-<rand>`, browser+OS (`web-firefox-linux`), or user-prompted first? Decided in Phase 2.
