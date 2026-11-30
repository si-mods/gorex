---
name: WEB-002
description: "The web client runs Tailscale in the page with WebAssembly, so it needs no Tailscale app. Use when you change the web tailnet engine."
metadata:
  created: "2026-11-12"
  updated: "2026-11-30"
---

# WEB-002: Web client: built-in Tailscale

Status: phases 1 to 3 built (#410, #546, #547). Phases 4 and 5 not built.

Phases 1 to 3 run in the page's own origin; Phase 4 (separate-origin node frame) and Phase 5 (`hostinfo.SetApp("gorex")`) are not built. Differences between the target design and current code are noted inline and under **As built**.

## Problem

On a tailnet, the web client ([`REF-007`](REF-007-web-client.md)) reaches `https://<machine>-gorex.<tailnet>.ts.net`, requiring the Tailscale app and system VPN on the viewing device. Borrowed computers, work laptops with corporate VPNs, and tablets without Tailscale cannot connect away from home. Like Rex Go ([`IOS-001`](IOS-001-tailnet.md)), the browser can run Tailscale's userspace stack compiled to WebAssembly (`cmd/tsconnect`: control and DERP over WebSockets + `netstack`).

## Goal

- Let the user sign in to Tailscale inside the web page, discover their GoRex machines from the tailnet network map, and open terminals/downloads over the in-page node with no Tailscale app, VPN, or `?host=` URL.

## Non-goals

- Custom GoRex login (identity remains tailnet `identify`), Headscale support for now (gateway needs HTTPS certs; WebSocket control unverified), `?host=` links to tailnet hosts, direct UDP (browsers use DERP over WebSocket only), gateway auth changes, or bundling wasm in the desktop app.

## Design

```text
Web page (web/src/tailnet.ts) ──► Tailnet wasm engine (web/tailnet: netstack + wgengine + TLS bakedroots + wsclient)
                                       │ wss://controlplane & wss://*.tailscale.com (DERP)
                                       ▼
                                  GoRex gateway (:443, identify + checkOrigin + hostAllowed)
```

### Run a trimmed `js/wasm` Tailscale engine behind a `Transport` seam

- `web/tailnet` (`package main`, `//go:build js && wasm`, pinned to repo `go.mod`) adapts `cmd/tsconnect/wasm/wasm_js.go` (`ipnlocal.LocalBackend`, `wgengine` + `netstack`, `tsdial.Dialer`), dropping SSH, `ipnserver`, `logpolicy`, and `logtail` (no `log.tailscale.com` uploads).
- Each gateway connection dials TCP:443 over `netstack` with Go TLS verified against `tailscale.com/net/bakedroots` (`x509.SystemCertPool` is empty in `js/wasm`), custom `http.Transport{DialContext}` (bypassing browser `fetch`), and `web/wsclient` (RFC 6455 client preserving close code `4000` and fragments, replacing `x/net/websocket` since `coder/websocket` has no `js` dialer).
- `web/src/rex.ts` abstracts `directTransport(url)` and `tailnetTransport(host)` behind `Transport { socket(path, protocol): SocketLike; fetch(path, init?): Promise<Response> }`. Tailnet downloads fetch into a `Blob` (`<a download>`, capped at 256 MiB / `too_large`), or stream uncapped through the Service Worker (`save/<id>`, [`REF-007`](REF-007-web-client.md)).
- **Target vs As built (origin & thread)**: the target architecture runs the engine in a dedicated Worker inside a separate-origin hidden `<iframe>` (**node frame**, Phase 4) via `MessageChannel`, loading wasm lazily only when Tailscale is enabled. As built (Phases 1–3), it runs on the page thread (`queueMicrotask` events) in the page's origin exposing `gorexTailnet(config, emit)` (`start`, `login`, `logout`, `stop`, `rename`, `netmap`, `request`, `socket`).

### Keep the wasm asset under Cloudflare's 25 MiB stored and 7 MB transfer budgets

- `web/build.mjs` builds `web/tailnet` with `GOOS=js GOARCH=wasm GOEXPERIMENT=nojsonv2 go build -trimpath -ldflags "-s -w"` using `wasmbuild.Tags()` plus 5 extra `ts_omit_` tags (`c2n`, `dns`, `health`, `ipnbus`, `logtail`, keeping `netstack` and `bakedroots`; `tailnetlock` stays omitted, `nethttpomithttp2` rejected because `ts2021` requires HTTP/2 over Noise).
- No `wasm-opt` (Binaryen took >4 min for 1.5% gzip gain and worse brotli); the build gzips to content-hashed `dist/assets` (`immutable`, 1-year cache, lazy-loaded via `DecompressionStream("gzip")` + `WebAssembly.instantiate`).

| Build (Go 1.27.3, pinned `tailscale.com`) | Raw | gzip -9 | brotli 11 |
| --- | --- | --- | --- |
| `tsconnect` wasm unchanged | 29.81 MB | 6.88 MB | 4.86 MB |
| Spike engine + `tsconnect` tags | 29.06 MB | 6.72 MB | 4.75 MB |
| + 5 `ts_omit_` tags + lean `main` | 27.05 MB | 6.28 MB | 4.41 MB |
| + `GOEXPERIMENT=nojsonv2` (shipped) | 26.12 MB (93 KB under 25 MiB) | 6.08 MB | 4.28 MB |
| After `wasm-opt -Oz` (Binaryen 123) | 23.61 MB | 5.99 MB | 4.33 MB |

### Persist node state per tab lock and discover same-user gateways

- **State & tab lock**: supports **Stay signed in** (`LoginDefault`, default in `prefs.tailscalePersist`, persisted in IndexedDB via `web/src/tailstore.ts` + `persistStore`/`mem.Store`, 180-day tailnet expiry; #546, #547) and **This tab only** (`LoginEphemeral`, memory only). A `navigator.locks` Web Lock + `BroadcastChannel` ensures one tab owns the node key at a time (second tab offers takeover). Device name defaults to `gorex-web-<4 chars>` (OS `js`, validated by `internal/tailnode` rules, editable in `gorex.settings` `tailscaleName`).
- **Sign-in UX**: clicking **Sign in** opens a blank tab synchronously (`opener = null`, avoiding popup blockers) and navigates it when the login URL arrives (~1–2.3 s), falling back to a `target="_blank" rel="noopener noreferrer"` link; `NeedsMachineAuth` prompts for admin approval.
- **Host discovery (`web/src/tailnet.ts`)**: watches `NotifyPeerChanges` plus a 15 s map poll; filters same-user untagged peers matching `Hostinfo.App == "gorex"` (Phase 5, not built) or `*-gorex` hostname (`defaultHostname`), then probes `GET /api/help` (3 s timeout, max 4 concurrent; retries refusing hosts every 15 s and non-answering hosts every 60 s). `200` lists the host as `kind: "tailnet"`, ID `ts:<StableNodeID>`; `403` maps refusal text (`web allow`, `--allow-tailnet-members`, built-in Tailscale off).
- **Gateway checks**: unchanged—`identify` admits same-user untagged devices, engine forwards page `Origin` (`checkOrigin` requires `gorex rexapi web allow <origin>`) and MagicDNS `Host`/SNI (`hostAllowed`).

### As built differences (Phases 1–3)

- **Origin**: **Stay signed in** persists keys in IndexedDB inside the page origin (diverging from the Phase 4 rule that persistent keys wait for the node frame).
- **Settings & discovery**: no custom Control Server field (CSP restricts to Tailscale servers), no **Look for GoRex on all my devices** toggle yet, and `hostinfo.SetApp("gorex")` (Phase 5) is not yet added.

## Failure modes

- **Two tabs using one persistent node key**: Web Lock blocks the second tab with a takeover prompt; takeover signals the first tab via `BroadcastChannel` to stop its node and drop tailnet hosts.
- **Popup blocked or closed during sign-in**: UI falls back to a clickable login URL link; Cancel closes the blank tab.
- **Gateway refuses browser (403)**: UI maps refusal JSON (`writeRefusal`) to exact CLI fix (`gorex rexapi web allow <origin>` or `--allow-tailnet-members`) and re-probes every 15 s.
- **Large download without Service Worker**: blob fallback caps at 256 MiB and reports `too_large`.
- **Future Go removes `GOEXPERIMENT=nojsonv2` or `tailscale.com` grows >93 KB**: raw wasm exceeds Cloudflare's 25 MiB stored limit; enable `wasm-opt -Oz` (23.61 MB) as fallback.

## Alternatives

- **Custom `web/tailnet` wasm engine**: chosen, because it avoids external Tailscale app/VPN dependencies while reusing Go's `tailscale.com` stack and matching Rex Go's `identify` trust model.
- **Tailscale app on viewing device / Tailscale Funnel**: rejected, because the app requires installing a VPN and Funnel hides caller identity behind Tailscale ingress.
- **`@tailscale/connect` npm package**: rejected, because it pins its own Tailscale version, bundles SSH, and lacks WebSockets and streaming responses.
- **Hosted proxy Worker joining the tailnet**: rejected, because it would hold users' tailnet credentials on a server.
- **Browser tailcat**: deferred as a sibling transport ([`WEB-006`](WEB-006-tailcat.md)) reusing the wasm build, `netstack`/DERP-WS core, `Transport` seam, and node frame.

## Security

- **Node key blast radius**: an untagged browser node reaches everything on the user's tailnet; XSS in the holding origin can use the node or exfiltrate keys (client-side encryption does not help). Phase 4 isolates keys in a separate-origin **node frame** (`*.workers.dev`, `frame-ancestors`, strict `postMessage` origin check, port-443 GoRex-host-only API) with CSP `default-src 'none'; script-src 'self' 'wasm-unsafe-eval'; connect-src 'self' https://controlplane.tailscale.com wss://controlplane.tailscale.com wss://*.tailscale.com; worker-src 'self'`.
- **Tagged access option**: users can advertise `tag:gorex-web` with a tailnet grant restricted to gateway port 443 (`--allow-tailnet-members`) and explicit key expiry.
- **Revocation**: Sign out calls `logout()` and clears IndexedDB; removing the device in the Tailscale admin console ends access immediately.

## Tests

- **Spike verified (Windows, Go 1.27.3, Chrome 156)**: wasm build sizes (26.12 / 6.08 / 4.28 MB), `NeedsLogin` in 60 ms and login URL in 1.3–2.3 s over `wss://controlplane.tailscale.com/ts2021` under tight CSP (log upload blocked cleanly), control/DERP ignore `Origin`, synchronous `window.open` works, `bakedroots.Get()` validates Let's Encrypt chains and rejects wrong names.
- **Unit & integration**: `web/wsclient` tested against `coder/websocket` desktop tests; end-to-end signed-in netmap/HTTP/WebSocket/gateway checks run against a live tailnet gateway.

## Phases

1. **Engine** (built, #410): `web/tailnet`, `build.mjs` gzipped hashed asset, dev sign-in/host listing.
2. **Transport** (built, #410): `rex.ts` `Transport` seam, `tailnetTransport`, terminal + blob/SW download.
3. **Settings & hosts** (built, #410, #546, #547): Tailscale Settings, sign-in, tailnet host group, Web Lock, persistent/ephemeral modes, expired-login handling.
4. **Node frame** (not built): separate origin, CSP, narrow `postMessage` API.
5. **Gateway** (not built): `hostinfo.SetApp("gorex")` once verified that control forwards `App` to peers.

## Open questions

1. **Does Tailscale control forward `Hostinfo.App` to peers?** If not, rely on hostname rule or tailnet node attributes.
2. **Does Headscale support `/ts2021` over WebSocket and CORS on `/key`?** Unverified.
3. **Tailnet Lock**: does signing a browser node work when `tailnetlock` is omitted from wasm?
4. **Safari 7-day storage cap**: does **Stay signed in** survive 7 days in a partitioned frame's IndexedDB?
5. **DERP-only performance & Worker execution**: throughput/latency on busy terminals, mobile battery cost, and whether Go wasm runs cleanly inside a dedicated Worker.
