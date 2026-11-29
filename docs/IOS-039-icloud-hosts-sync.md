---
name: IOS-039
description: "Rex Go syncs remote hosts across a user's Apple devices through iCloud while keeping each device's tailcat identity separate. Use when you work on iCloud host sync, tailcat re-approval, or synchronizable LAN tokens."
metadata:
  created: "2026-11-29"
  updated: "2026-11-29"
---

# IOS-039: Rex Go: iCloud sync for remote hosts

Status: in progress (Phases 1–2 built).

This doc extends [`IOS-008`](IOS-008-icloud-sync.md) to sync the Remote Hosts list across a user's iPhone and iPad through iCloud. It follows [`NET-002`](NET-002-host-links.md) so each device keeps its own tailcat client key and its own Tailscale identity.

## Problem

A user who installs Rex Go on a second iPhone or iPad gets their appearance, font, dictation, and Composer settings from [`IOS-008`](IOS-008-icloud-sync.md), but their Remote Hosts list is empty. `HostStore` (`ios/GoRex/Rex/Host.swift`) stores `HostConfig` records only in local `UserDefaults` (`hosts`), and `KeychainLANTokens` (`ios/GoRex/Rex/LANTokens.swift`) stores LAN pairing tokens with `kSecAttrAccessibleAfterFirstUnlockThisDeviceOnly`. Adding every tailcat, Tailscale, SSH, and LAN host again on each device is slow and error-prone.

## Goal

- Adding, renaming, editing, reordering, or removing a host on one device updates the user's other iOS devices through iCloud.
- Each device keeps its own tailcat client key and Tailscale node key, so devices never collide on WireGuard handshakes and desktop GoRex can revoke each device on its own.
- No secret (tailcat pre-shared-key address or LAN pairing token) ever enters `NSUbiquitousKeyValueStore`.
- A synced tailcat host connects automatically when both devices share a Tailscale tailnet, or pairs in one tap without scanning a QR code when Tailscale is off.
- Synced SSH hosts carry their connection details and trusted host-key fingerprint while leaving local SSH private keys and per-device `keyID` selections untouched.
- Synced LAN hosts carry their pairing tokens through iCloud Keychain.

## Non-goals

- Syncing the tailcat client private key across devices.
- Syncing Tailscale state, login credentials, or node keys across devices.
- Syncing SSH private keys (`SSHKeyStore`). That remains local and may become an opt-in setting in a later doc.
- Syncing the Demo Mode host (`demo == true`).
- Desktop-to-iOS host sync through iCloud.

## Design

### Behavior

1. **Adding or editing a host on Device A**: The user adds or edits a tailcat, Tailscale, LAN, or SSH host as today. `HostStore` saves locally, writes the non-secret host metadata to iCloud Key-Value Store, and writes any secret (`tailcat.address` or `lanToken`) to iCloud Keychain.
2. **Receiving the host on Device B**: Device B merges the synced host into `HostStore` and keeps the user's host order.
3. **Connecting a synced tailcat host on Device B**:
   - **Path 1 (Tailscale auto-introduction)**: When built-in Tailscale is on and both Device B and the GoRex server belong to the same tailnet user, Device B introduces its own tailcat client key over the tailnet (`NET-002` Tailscale rule). The server verifies the peer with `WhoIs`, adds Device B's key to its allowlist, and the host comes online without user interaction.
   - **Path 2 (One-tap approval without Tailscale)**: When Tailscale is off or the host is not on the same tailnet, the server refuses Device B's unknown key. Instead of a generic offline error, the host shows a `Needs Approval` state with an `Approve` action in the host section and in Settings › Remote Hosts. Tapping `Approve` opens `TailcatPairSheet` directly with the synced `tailcat.address` and `tailcat.machine`, so the user never scans a QR code or types an address. Approving once on desktop GoRex brings the host online. Dismissing `TailcatPairSheet` for an already-synced host leaves the host in `Needs Approval` and does not delete it from iCloud.
4. **Connecting a synced LAN host on Device B**: Device B reads `lanToken` from iCloud Keychain (`dev.gorex.ios.lan-token`) and connects normally.
5. **Connecting a synced SSH host on Device B**: Device B receives `user`, `host`, `port`, `socket`, `tcp`, and `hostKey`. It leaves `ssh.keyID` as `nil` (Automatic) so Device B tries its own local keys from `SSHKeyStore` or prompts for a password.
6. **When iCloud Keychain is off on Device B**: A synced tailcat or LAN host still appears in the list, because its metadata arrived via Key-Value Store, while its secret did not. The host shows a clear message telling the user to turn on iCloud Keychain or pair the host again.
7. **Removing a host**: Deleting a host on Device A writes a tombstone to iCloud Key-Value Store and deletes its iCloud Keychain secret. Device B removes the host on the next sync.

### Model

#### Storage split

| Data | Store | Encryption | Key format |
| --- | --- | --- | --- |
| Non-secret host metadata | `NSUbiquitousKeyValueStore` | iCloud standard | `host.<uuid-lowercase>` |
| Real host order | `NSUbiquitousKeyValueStore` | iCloud standard | `hosts.order` |
| Tailcat secret address (`tailcat.address`) | iCloud Keychain (`kSecAttrSynchronizable: true`) | End-to-end | Service `dev.gorex.ios.tailcat-address`, account `<uuid-lowercase>` |
| LAN pairing token (`lanToken`) | iCloud Keychain (`kSecAttrSynchronizable: true`) | End-to-end | Service `dev.gorex.ios.lan-token`, account `<uuid-lowercase>` |
| Local `ssh.keyID` and local cache | `UserDefaults` (`hosts`) | Device local | Unchanged `[HostConfig]` JSON array |

#### Per-host KV record (`host.<uuid>`)

Storing one key per host avoids clobbering when two devices add different hosts while offline. Each value is a UTF-8 JSON object encoded as `Data`:

- Active host: `version` (`1`), `updatedAt` (Unix seconds, `Double`), `name`, `url`, `desktop`, `icon`, `command`, `transport`, `tailcatMachine` (`String?`, machine label only, never the address), and `ssh` (`user`, `host`, `port`, `socket`, `tcp`, `hostKey`, omitting `keyID`).
- Deleted host (tombstone): `version` (`1`), `deletedAt` (Unix seconds, `Double`).

#### Host order (`hosts.order`)

A JSON object `{ "updatedAt": <Double>, "ids": ["<uuid>", ...] }` stored as `Data`. Last `updatedAt` wins for the relative order of known IDs. Any active host ID not listed in `ids` appends at the end in deterministic order.

#### Merge rules

- **Per-host conflict**: Compare `updatedAt` (or `deletedAt` for a tombstone). The newer timestamp wins. A delete newer than the local edit removes the local host. An edit newer than a tombstone revives the host.
- **Preserving device-local fields**: When applying a cloud update to an existing local SSH host, keep the local `ssh.keyID` intact.
- **Tombstone retention**: Keep tombstones for 30 days so offline devices observe deletions. Prune expired tombstones when the device next writes.
- **Initial sync and account change**: Follow the same reconciliation rules as `CloudSettings` (`IOS-008`): on `NSUbiquitousKeyValueStoreInitialSyncChange` or `NSUbiquitousKeyValueStoreAccountChange`, merge every local host with every `host.<uuid>` key in the cloud and push local-only hosts without deleting them.
- **Settling**: Debounce local writes with a short settle timer (matching `CloudSettings.settle`) so rapid drags or edits do not flood iCloud.
- **Secrets missing at merge time**: A KV record may arrive seconds before iCloud Keychain delivers `tailcat.address` or `lanToken`. Re-read the Keychain item when the host reconnects, when the app returns to the foreground, or when the user taps `Retry`.

### Code

- `ios/GoRex/Rex/CloudHosts.swift` (new): Mirrors `HostStore` with `NSUbiquitousKeyValueStore` (`host.<uuid>` and `hosts.order`) and `TailcatSecrets` (iCloud Keychain for `tailcat.address`).
- `ios/GoRex/Rex/LANTokens.swift`: Update `KeychainLANTokens` to use `kSecAttrSynchronizable: true` and `kSecAttrAccessibleAfterFirstUnlock`, plus a one-time `syncTokens()` migration from local `ThisDeviceOnly` items (same pattern as `Polish.syncKey()` in `ios/GoRex/Terminal/Polish.swift`).
- `ios/GoRex/Rex/Host.swift`:
  - Add `HostStore` hooks for applying merged cloud changes (`applyCloudHosts`) and notifying `CloudHosts` on `add`, `update`, `remove`, and `move`.
  - Distinguish an unapproved tailcat peer error (for example `Host.Status.needsApproval` or a dedicated flag on `Host`) from generic network offline errors.
- `ios/GoRex/Tailnet/TailnetEngine.swift` and `internal/tailnode/`: Expose Tailscale introduction for synced tailcat hosts when built-in Tailscale is on and the peer is on the same tailnet.
- `ios/GoRex/Views/RemoteHostsView.swift` and `ios/GoRex/Views/HostSection.swift`:
  - Show `Needs Approval` badge and `Approve` button for unapproved tailcat hosts.
  - Allow `TailcatPairSheet` to run in `reapprove` mode where dismissing or timing out does not call `store.remove(code.id)`.

## Alternatives

- **Syncing the tailcat client private key through iCloud Keychain**: Rejected. Two devices online at the same time with the same WireGuard/tailcat private key overwrite each other's handshakes on the server and DERP relay. Desktop GoRex also loses the ability to identify or revoke individual devices.
- **Storing all hosts in one `hosts` key in `NSUbiquitousKeyValueStore`**: Rejected. Last-writer-wins on a single key drops a host when two devices add different hosts before syncing. Per-host keys (`host.<uuid>`) merge cleanly without a backend server.
- **Using CloudKit (`CKDatabase`) instead of `NSUbiquitousKeyValueStore` + iCloud Keychain**: Rejected for now. `NSUbiquitousKeyValueStore` (1 MB, 1024 keys) already covers dozens of hosts, needs no new CloudKit container or schema migration, and reuses the entitlement shipped in `IOS-008`.
- **Putting `tailcat.address` inside `NSUbiquitousKeyValueStore`**: Rejected. A tailcat address carries a pre-shared key (`IOS-002`), and `IOS-008` forbids storing secrets outside end-to-end encrypted iCloud Keychain.

## Security

- **Tailcat client keys stay device-bound**: Compromising or losing one iOS device requires revoking only that device in desktop GoRex's Settings › Server › Devices.
- **Secrets use end-to-end encryption**: Both `tailcat.address` and `lanToken` live only in iCloud Keychain (`kSecAttrSynchronizable: true`, `kSecAttrAccessibleAfterFirstUnlock`). Neither ever touches `NSUbiquitousKeyValueStore`.
- **SSH private keys stay local**: Syncing an SSH host config without its private key lets the user keep separate keys per device and revoke a lost device's SSH key independently.
- **Tailscale introduction enforces same-user peer checks**: Per `NET-002`, the server admits a Tailscale-introduced key only for an untagged, non-expired, same-user peer verified by `WhoIs`.

## Migration

### Irreversible choices (`docs/irreversible.md`)

Two choices affect existing installs and older builds. Please confirm before implementation:

1. **Cloud KV layout**:
   - **Option 1 (Recommended)**: Per-host keys (`host.<uuid>`) plus `hosts.order`, with `tailcat.address` stored in iCloud Keychain (`dev.gorex.ios.tailcat-address`). Breaks nothing in older builds (`UserDefaults["hosts"]` format stays identical). If the choice does not hold, the app can introduce a `v2` prefix and ignore `host.<uuid>`.
   - **Option 2**: Single `hosts.v1` JSON array in `NSUbiquitousKeyValueStore`. Simpler code, but concurrent edits on two devices silently drop hosts.
2. **LAN token Keychain migration (`dev.gorex.ios.lan-token`)**:
   - **Option 1 (Recommended)**: Migrate existing `ThisDeviceOnly` items once at launch to `kSecAttrSynchronizable: true` with `kSecAttrAccessibleAfterFirstUnlock` (same as `Polish.syncKey()` in `IOS-008`), guarded by a `lanTokensSynced` flag. Older builds that query without `kSecAttrSynchronizableAny` will not see migrated tokens after a downgrade, and the user would re-scan the LAN QR code once.
   - **Option 2**: Keep `dev.gorex.ios.lan-token` local and do not sync LAN tokens. Older builds keep reading them on downgrade, but LAN hosts on Device B fail with unauthorized until re-scanned.

### Local `UserDefaults["hosts"]` compatibility

`UserDefaults["hosts"]` keeps its existing `[HostConfig]` JSON schema with no renamed or required fields. Both older and newer builds decode it without migration.

## Tests

- **Per-host merge and conflict resolution (`CloudHostsTests`)**: Two devices add different hosts concurrently and both survive. Newer `updatedAt` wins on rename/edit. Newer tombstone deletes local host. Local `ssh.keyID` is preserved when cloud updates an SSH host. Demo host never pushes to cloud.
- **Secret separation (`CloudHostsTests`)**: Assert the serialized `host.<uuid>` payload never contains `tailcat.address` or `lanToken`, and that `TailcatSecrets` and `KeychainLANTokens` store them with `kSecAttrSynchronizable: true`.
- **Missing Keychain secret (`CloudHostsTests`)**: A synced tailcat host whose `tailcat.address` is absent from Keychain loads safely without crashing and recovers once the secret arrives.
- **One-tap re-approval (`RemoteHostsUITests` / unit tests)**: Dismissing `TailcatPairSheet` in `reapprove` mode does not call `HostStore.remove(_:)` and leaves the host in `Needs Approval`.
- **Tailscale auto-introduction**: Go test in `internal/tailnode` / `internal/remote` confirming a second device on the same tailnet introduces its new tailcat key and connects without manual approval.

## Phases

1. **Phase 1 (Host metadata + LAN token + SSH host sync)**: `CloudHosts`, `TailcatSecrets`, `KeychainLANTokens` migration, `HostStore` integration, and `CloudHostsTests`.
2. **Phase 2 (One-tap tailcat re-approval)**: `Needs Approval` state on `Host` and `HostSection`/`RemoteHostsView`, plus `TailcatPairSheet` `reapprove` mode.
3. **Phase 3 (Tailscale auto-introduction on iOS)**: Automatic tailcat key introduction over Tailscale when both devices share a tailnet (`NET-002`).

## Open questions

1. **Irreversible choices above**: Confirm Option 1 for per-host KV keys (`host.<uuid>`) plus Keychain `tailcat.address`, and Option 1 for migrating `dev.gorex.ios.lan-token` to synchronizable iCloud Keychain (User decides). Note: `internal/rexapi/lan.go` uses one server-level LAN token (`#k=TOKEN`), so a synced `lanToken` works directly on Device B.
