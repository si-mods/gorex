---
name: NET-002
description: "One device identity for all paths, tailcat for sessions, and Tailscale only as an introduction. Use when you change pairing, device keys or how hosts connect."
metadata:
  created: "2026-11-12"
  updated: "2026-11-30"
---

# NET-002: Host links: one identity, any path, one switch

Status: phases 1 to 3 built (#495, #498, #501, #507, #511, #541). Phase 4 not built. Phase 5 is built in part: the built-in node exists (#573), but it carries no introduction. Phases 6 and 7 not built.

This accepted model covers desktop, Rex Go (iOS), and the web client, and sets the frame for [`DSK-005`](DSK-005-tailnet.md).

## Problem

Clients reach a GoRex host in five ways with separate identities: tailcat port 7464 (desktop allowlist), tailcat port 7297 (Rex Go gateway allowlist), Tailscale discovery port 7464 (`tailscale:<scope>:<node>`), gateway HTTPS on tailnet port 443 (Tailscale user), and unencrypted gateway HTTP on LAN port 7297 / WebTransport 7298 (allowed networks + sniffable pairing token or legacy list). Settings exposes transport switches before user intent, one machine reached two ways appears as two hosts, direct-dial machines (LAN or router WireGuard) still need an external relay or plaintext HTTP, and every new relay would add a sixth stack.

## Goal

- Unify admission on one device key across every path, reducing transports to how keys are introduced and where peers rendezvous ([`IOS-002`](IOS-002-tailcat.md): trust, encryption, path, rendezvous).
- Let any dialable host act as its own embedded DERP relay (**Reachable at**) and pair by IP/hostname with a 6-digit MITM-safe code.
- Demote Tailscale to an introduction mechanism (no desktop sessions over the tailnet) and simplify Settings › Server to one switch.

## Design

```text
Introduction (Pairing window / Pair by address / QR / Tailscale WhoIs)
        │ exchanges device key + server tailcat address(es)
        ▼
Client (device key) ──► Rendezvous (tailcat DERP / own derper / host embedded DERP) ──► Direct WireGuard (7464 desktop, 7297 gateway)
```

### Authenticate every session by device key and separate introductions

- Every client holds one device key (`remote-client.json` on desktop, Keychain on Rex Go); every serving host holds `nodeKey` in `remote.json`, embedded in its tailcat address. The allowlist admits connections by client key alone on every port.
- Four introductions place a client key on the allowlist and return the server's key-bearing address(es): pairing window (client fingerprint), pairing by address (6-digit code of both keys), QR code (scan + window), and Tailscale (same-user `WhoIs`, replacing the tailnet session path).
- **Pairing by address (`internal/pairaddr`, `internal/rex/pairaddr.go`, `remotectl pair IP NAME`, `ios/tailnet/pairaddr.go`)**: only active while **Reachable at** and the pairing window are open (else 404). Over TLS 1.3 (no cert chain check, no HTTP proxy) on `/gorex/pair` (`Upgrade: gorex-pair-v1`), the client sends `commit = SHA-256("gorex-pair-v1/commit\0" || K_C || N_C || u16be(len(name)) || name)` (32 B), the server replies with `K_S || N_S` (64 B, 32 B random nonces per attempt), and the client opens `K_C || N_C || u16be(len(name)) || name`.
- Both sides compute `h = SHA-256("gorex-pair-v1/code\0" || EXPORTER-gorex-pair-v1(32B) || SHA-256(cert) || K_C || K_S || N_C || N_S)` and display `u64be(h[:8]) % 1_000_000` (6 digits). A failed, rejected, timed-out (2 min total, 10 s per message), or disconnected attempt after `N_S` closes the pairing window (1 try per MITM). Limits: 1 pending request per source (IPv6 `/64`), 8 total; `gorex remote pending` lists requests, `gorex remote approve CODE` requires exactly one pending request; client confirms via `PairByAddress` / `Confirm` / `Mismatch` and pins the listener cert on the first address (warning to remove unknown device if returned addresses mismatch `K_S`).
- **Tailscale introduction rule**: on port 7464, the server verifies `WhoIs` against a fresh same-user snapshot under the allowlist lock (untagged, unexpired, not shared-in; note any untagged account device including CI auth-key runners gets a shell, [`REF-012`](REF-012-remote-access.md)). One key per node ID; entries stay valid only while vouched for (revoked after 3 failed snapshot reads, sign-out, tailnet change, or rule off). Remove blocks the node ID until re-allowed; paired entries stay until removed.

### Run all sessions over tailcat with the host as an optional embedded relay

- Every GoRex client session runs over tailcat WireGuard (port 7464 desktop, 7297 gateway) with one allowlist, pairing window, and revocation path; rendezvous uses tailcat's default relay, a self-hosted `derper` (`gorex remote relay HOST`), the host itself (**Reachable at**), or a future public relay.
- **Embedded relay (`internal/rex/ownrelay.go`, `gorex remote reachable IP|auto|off`, where `auto` picks the machine's private IPv4 address, verified in `spike/own-relay`)**: runs `tailscale.com/derp/derpserver` in-process on fixed port 7464 (HTTP/1.1 only, HTTP/2 disabled for DERP upgrade, no HTTP proxy) with a self-signed cert pinned via `tailcfg.DERPNode.CertName` (`sha256-raw:`) in a second 316-char tailcat address (and second tailcat server sharing keys/allowlist, because a tailcat node uses one relay).
- Answering UDP STUN on the same port 7464 eliminates the 3 s initial connect delay (later connects take ~40 ms; still works without UDP). `derpserver` verifies keys via a loopback random-path admission URL (admitting host key, allowlisted keys, or any key while pairing window is open; fail-closed). Revoke or pairing-window close drops all embedded-relay connections so allowed keys reconnect.
- A host is stored once by server key with multiple addresses tried in order; `gorex remote address` prints the second address on line 2 (`gorex remote status` hides secret addresses).
- **Windows Firewall (`internal/rex/firewall.go`)**: checked via hidden PowerShell `HNetCfg.FwPolicy2` COM API (no admin) at start, after 5 min staleness, and on `remote.firewallCheck` (ignoring Store-app owner-only rules; blocked only if all active profiles block). When blocked, Settings offers **Allow** (elevates to add inbound TCP+UDP port 7464 rules `"GoRex Reachable at"` surviving updates/IP changes, kept when toggled off) and `gorex remote status` prints `reachableFirewall=blocked` plus `netsh` commands; explicit Windows block rules override and require manual removal.

### Simplify Settings, host rows, client capabilities, and removals

- **Settings › Server**: shows **Let other devices connect** (one switch), **Devices** (name, paired/Tailscale source, last seen, Remove; refused at bottom with Allow), and **Add a device** (pairing window + QR). **Show Details** holds Tailscale auto-connect (`Sign in`, [`DSK-005`](DSK-005-tailnet.md)), **LAN reachable** switch (the machine's private IPv4, editable; with second address/QR), **Relay**, and compatibility gateway listeners for Rex's own app.
- **Remote Hosts & path diagnostics**: Add Remote Host accepts IP/hostname, tailcat address, or tailnet-discovered hosts (never auto-added). Connected rows show transport tag (`tailcat`/`tailnet`), active path (direct UDP endpoint or relay), connect time, and control RTT via `remote.tailcatStatus` (`tailcat.Client.DiscoPing` + control `ping`, refreshed after 30 s; older servers return `"unknown op"`).
- **Three clients**: Desktop (7464, `remote-client.json`) gets all features. Rex Go (7297, Keychain, [`IOS-002`](IOS-002-tailcat.md)) gets embedded relay (`rexgo://tailcat`) and pair-by-address unchanged, keeping built-in Tailscale for Rex servers/443 until future Tailscale intro. Web stays outside identity for now (no sockets/device key; browser cannot pin self-signed certs for embedded relay; future wasm tailcat uses public-cert relay, [`WEB-006`](WEB-006-tailcat.md)).
- **What goes away on desktop (Phase 6)**: `remote.tailnetDial` (`internal/rex/server.go`), `relayTailnet`, `connectTailnet`, `IsTailnetTarget` (`remote.go`), `Request.TailnetTarget` (`proto.go`), `tailscale:` cases in `hosts.go` (`TailnetOpened`, `reconcileTailnet`), `hostsview.go`, `state.go`, and `internal/cli/commands.go` (`tailnetOnline` already removed in #761); `system_tailnet.go` keeps only same-user snapshot, probe, and `WhoIs`.

## Failure modes

- **MITM or wrong code during pair-by-address**: any non-approval exit after `N_S` closes the pairing window (1-in-1,000,000 guess odds); server key mismatch on returned addresses warns user to remove the newest device on the host.
- **Pending request flood**: server caps pending pair-by-address connections at 1 per source (`/64` IPv6) and 8 total; `approve` refuses when >1 request is waiting.
- **Tailscale snapshot failure or sign-out**: 3 consecutive failed snapshot reads, sign-out, tailnet switch, or toggling the rule off closes Tailscale-introduced connections and refuses their keys until a fresh snapshot vouches for them.
- **Windows Firewall or NAT blocks port 7464**: Windows reports `reachableFirewall=blocked` with one-click **Allow**; without UDP STUN, initial connect waits 3 s before falling back to TCP DERP.
- **Path diagnostic fails or unsupported**: `remote.tailcatStatus` hides missing metrics and retries after 30 s; older servers returning `"unknown op"` show tag and numbers only.

## Alternatives

- **Embedded `derpserver` with pinned cert**: chosen, because the spike proved unchanged desktop/Rex Go tailcat clients connect with zero custom handshake or second session listener.
- **Custom TCP listener with Noise handshake**: rejected, because `controlbase` fixes Tailscale's prologue and a new listener would duplicate framing, addressing, and pre-auth limits.
- **Pair-by-address with client fingerprint only / 12-char code without commitment**: rejected, because client-only fingerprints allow MITM and 12-char hashes are too long to compare by eye.
- **Keep tailnet desktop sessions or add a GoRex account server**: rejected, because tailnet sessions duplicate identity and an account server reintroduces the removed coordinator.

## Security

- Admission is the allowlist alone on every address; the embedded relay never admits sessions and verifies client keys against the loopback allowlist endpoint (open to any key only during pairing window).
- Tailcat addresses carry the server key and pre-shared key (secret); `gorex remote status` never prints them, and Tailscale introductions send them only after `WhoIs` passes.
- Relays observe node keys, ciphertext, timing, and packet sizes; Tailscale auto-connect widens trust to all account devices and stays off by default across upgrades.
- Pair-by-address shows a large 6-digit code with name/source, Approve is never the default button, and revocation drops connections on all addresses immediately.

## Migration

- Upgrades turn nothing on: machines with Tailscale discovery on and remote access off prompt once in Settings before starting the listener.
- Saved `tailscale:` hosts self-introduce on next connect and save by tailcat address; old `tailscale:` session owner labels drop without stopping sessions.
- Hosts predating Phase 4 keep using the tailnet relay until both sides upgrade.

## Tests

- **Pair-by-address (`internal/pairaddr`, `internal/rex/pairaddr.go`)**: commitment mismatch closes connection, 6-digit code matches both sides, failed/timed-out attempt closes window, source/total caps (1/8) and >1-pending approve refusal hold.
- **Embedded relay (`internal/rex/ownrelay.go`)**: pinned cert connects, wrong pin fails, unauthorized key rejected by loopback check, revoke closes connections, STUN removes 3 s delay.
- **Firewall (`internal/rex/firewall.go`) & path status**: profile allow/block parsing, `remote.tailcatStatus` fallback on older servers.

## Phases

1. **Spike** (done): embedded relay with unchanged tailcat clients (`spike/own-relay`).
2. **Reachable at** (built: #495, #498, #501, #507, #511): embedded relay, CLI, pair-by-address, desktop Settings/Add Host, Rex Go Add Host, docs.
3. **Settings in new words** (built: #541): one switch, Devices, Add a device, Show Details.
4. **Tailscale introduction on system client (Linux)** (not built): key exchange, node-bound entries, snapshot rule, refused nodes.
5. **Built-in node introduction on Windows/macOS** ([`DSK-005`](DSK-005-tailnet.md)): node built (#573), introduction waiting on Phase 4.
6. **Sessions leave the tailnet** (not built): remove tailnet session relay and migrate saved `tailscale:` hosts.
7. **Later docs**: Rex Go Tailscale introduction, web tailcat key ([`WEB-006`](WEB-006-tailcat.md)), public relay.

## Open questions

1. **Relay change rotates address**: with multi-address hosts, how a server pushes the new address to connected clients before retiring the old one.
2. **Port-forwarded embedded relay**: DERP uses HTTPS (one TCP port), while direct upgrade needs UDP; untested through NAT port forwards.
3. **Non-Windows firewalls**: macOS and third-party/network firewalls may block port 7464 silently (only Windows Firewall is inspected).
4. **Fixed port 7464 conflict**: Linux system Tailscale mode listens on port 7464 on the Tailscale IP, colliding if **Reachable at** binds the same IP or all interfaces; Linux system vs built-in node choice tracked in [`DSK-005`](DSK-005-tailnet.md).
5. **Route display**: settled — `DiscoPing` reports the instantaneous path (`remote.tailcatStatus`), which may change afterward.
