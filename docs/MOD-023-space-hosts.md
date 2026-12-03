---
name: MOD-023
description: "Each space can pick which hosts appear in it across Desktop, Rex Go, and Web, stored per host as hidden_spaces. Use when changing space host filtering, space visibility RPCs, or Edit Spaces / New Space UI."
metadata:
  created: "2026-12-04"
  updated: "2026-12-04"
---

# MOD-023: Pick hosts per space across all clients

Status: accepted.

This doc extends [`MOD-002`](MOD-002-projects.md) so a user can choose which hosts appear in a given space on Desktop, Rex Go (iOS), and Web, with the selection synced across clients through each host's own layout.

## Problem

Under [`MOD-002`](MOD-002-projects.md), every online host (plus any offline host with a project in that space) appears in every space's sidebar, including its header, `+` button, and **No Project** tabs (`projects_sidebar.go`, `ios/GoRex/Views/HostListView.swift`, `web/src/projectsidebar.ts`). When a user connects several machines across work and home (for example `alice-work`, `alice-build`, `alice-mini`, `alice-nas`), unrelated hosts crowd every space even when they belong only to **Work** or only to **Home**.

## Goal

- Let users pick any subset of hosts for any space (including Default), while allowing a single host to appear in multiple spaces at once.
- Sync each space's host visibility across Desktop, Rex Go, and Web without introducing a central server or cross-host conflict resolution.
- Keep host filtering purely a view filter: unchecking a host hides it from that space's sidebar without deleting or moving its projects or stopping any shell.
- Expose host selection in both **Edit Spaces…** and **New Space…** across all three clients.

## Non-goals

- Moving or deleting projects when a host is hidden from a space.
- Introducing a central manifest server or gossip/LWW sync between hosts.
- Filtering the global Inbox or closing running tabs/panes on a hidden host.

## Design

```text
Client (Desktop / Rex Go / Web)
  │  gorex.space.set_visibility {space, hidden} (or queued offline)
  ▼
Each Host's layout.Store
  ├── Spaces: []string          (offered empty space names)
  └── HiddenSpaces: []string    (spaces where this host is hidden)
  │
  ▼  layout event / gorex.space.list {spaces, hidden_spaces}
All Clients
  └── hostShown(host, space) = !hidden(host, space)
```

### Store visibility per host as `HiddenSpaces`

- Each host's `layout.Store` adds one optional field: `HiddenSpaces []string` (`json:"hidden_spaces,omitempty"`). An empty list means the host is visible in all spaces (matching v0.41.x behavior).
- A single host can appear in any number of spaces: unchecking a host in `Work` adds `"Work"` to that host's `HiddenSpaces` without affecting `Default`, `Home`, or any other space.
- `Default` (`""`) is represented by the empty string `""` inside `HiddenSpaces`, so users can hide a host from `Default` just like any named space.
- When creating a new space with specific hosts checked, checked hosts record the space name in `Store.Spaces` (via `spaces.visibility` with `hidden: false` and `offer: true`) so the empty space syncs to other clients, while unchecked hosts add the space name to `HiddenSpaces`.
- `spaces.rename` updates matching entries in `HiddenSpaces` from `from` to `to` (deduplicating if `to` is already hidden). `spaces.delete` removes `name` from `HiddenSpaces`.

### Expose `spaces.visibility` and `hidden_spaces` on the Rex API

- `internal/rex` adds `CapabilitySpaceVisibility = "spaces.visibility"` and `LayoutCommand` op `"spaces.visibility"` with fields `From` (the space name, `""` for Default), `Hidden bool`, and `Offer bool` (when `true` and `!Hidden` and `From != ""`, adds `From` to `Store.Spaces` if no project on the host carries it yet).
- `internal/rexapi` adds `gorex.space.set_visibility {space, hidden, offer?}` (requires `gorex.projects` v2 and `spaces.visibility` capability; returns `{hidden_spaces}`).
- `gorex.space.list` includes `"hidden_spaces": [...]` alongside `"spaces": [...]` (omitted or empty when none).
- `rexapi` `model` keeps `hiddenSpaces` from `Store.HiddenSpaces`, and layout updates propagate `HiddenSpaces` to desktop, Rex Go, and web clients automatically.

### Queue offline changes and fall back locally for SSH-only hosts

- When a host is offline or lacks `CapabilitySpaceVisibility`, the client records the desired visibility change in a local pending queue (`spaceVisibility` in Desktop `settings.json`, `SpaceBook` in iOS `UserDefaults`, `gorex.web.spaceVisibility` in Web `localStorage`) and applies it locally right away.
- On reconnect to a host supporting `spaces.visibility`, the client replays queued visibility updates in order (after queued renames/deletes) and clears them on success.
- Pure SSH hosts (which run no GoRex server) never support `spaces.visibility`; clients keep their hidden-space set locally (and Rex Go syncs it across Apple devices through iCloud KVS alongside `IOS-039` host metadata).
- Offline hosts that are hidden in the active space stay hidden in that space's sidebar even if their cached layout holds projects in that space.

### Pure view filter in the sidebar and host pickers in Edit Spaces and New Space

- **Pure view filter**: If a host is hidden in the active space, the sidebar omits its host section (header, projects, Older, and No Project). Its projects and tabs remain intact on the host and reappear if the host is re-enabled.
- **Active window fallback**: If the user hides the host of the currently focused project/tab on Desktop, the window switches to the first visible project in that space (or keeps the tab open if no other host is visible).
- **Edit Spaces…**: Each space row gains a **Hosts** summary/picker (`All hosts` or `N of M hosts`, expandable or popover/sheet checklist of all known hosts). Unchecking a host that holds N > 0 projects in that space shows an inline hint (`N projects`) so the user knows projects are hidden, not deleted.
- **New Space…**: Below the space name field, an optional **Hosts** checklist defaults to **All hosts** (all checked); unchecking hosts creates the space visible only on the checked hosts.
- **All hosts unchecked**: If a user unchecks every host in a space, the sidebar shows a clear empty state with a button to open **Edit Spaces…**.

### Code

- `internal/layout/layout.go`, `internal/layout/names.go`: `Store.HiddenSpaces` field and round-trip preservation in `Clone`/copy helpers.
- `internal/rex/proto.go`, `internal/rex/projects.go`, `internal/rex/layout_apply.go`: `CapabilitySpaceVisibility`, `LayoutCommand` fields (`Hidden`, `Offer`), `setSpaceVisibility`, and `renameSpace`/`deleteSpace` updates to `HiddenSpaces`.
- `internal/rexapi/model.go`, `internal/rexapi/projects.go`, `internal/rexapi/methods.go`, `internal/rexapi/protocol.go`: `gorex.space.set_visibility`, `hidden_spaces` in `gorex.space.list`, and capability advertisement.
- Desktop (`settings.go`, `spaces.go`, `projects_sidebar.go`, `hosts.go`, `state.go`): `spaceVisibility` queue, `hostHiddenInSpace`, `hostShown`, and host checklists in **New Space…** and **Edit Spaces…**.
- Web (`web/src/hostconn.ts`, `web/src/projectmodel.ts`, `web/src/projectops.ts`, `web/src/projectsidebar.ts`, `web/src/projectdialog.ts`): `hiddenSpaces` on `HostModel`, `setSpaceVisibility` RPC + pending queue, sidebar filtering, and host checklists in New/Edit Space dialogs.
- Rex Go (`ios/GoRex/Rex/Host.swift`, `ios/GoRex/Rex/SpaceBook.swift`, `ios/GoRex/Views/HostListView.swift`, `ios/GoRex/Views/SpacePicker.swift`): `hiddenSpaces` on `ProjectListing`, `setSpaceVisibility` RPC + offline queue + SSH local/iCloud fallback, and host checklists in `EditSpaces` and New Space sheet.

## Failure modes

- **Offline host during edit**: Client applies the change locally immediately and queues `spaces.visibility` until the host reconnects; other clients see the change once the host comes back online and receives the queued command.
- **Older v0.41.x host without `spaces.visibility`**: Host ignores unknown JSON fields and rejects unknown RPCs; client checks `CapabilitySpaceVisibility` before sending and keeps the visibility choice in its local override map so filtering still works on that client.
- **Pure SSH host (no GoRex server)**: No RPC is sent; visibility stays in the client's local store (and iCloud KVS on iOS).
- **Newly added host**: Because `HiddenSpaces` defaults to empty, a newly added host appears in existing spaces until unchecked; this is an accepted trade-off for conflict-free host-owned state.

## Alternatives

- **Host-owned `HiddenSpaces` (chosen)**: Chosen, because each host is the single source of truth for its own visibility with zero cross-host merge conflicts and no `machine_id` reconciliation across Desktop, iOS, and Web.
- **Replicated `Space → [host_id]` allowlist with LWW gossip**: Rejected, because hosts lack a shared identity for SSH-only hosts and gossip reintroduces the merge complexity removed when [`MOD-002`](MOD-002-projects.md) replaced [`IOS-004`](IOS-004-centralized-spaces.md).
- **Client-local only storage**: Rejected, because the user wants one space-to-hosts configuration shared across Desktop, Rex Go, and Web.

## Security

- `gorex.space.set_visibility` and `gorex.space.list` use the same peer authorization as `gorex.space.rename` and `gorex.space.delete`.
- Visibility affects only local host layout metadata; no host learns about other hosts' names, addresses, or IDs.

## Migration

- `HiddenSpaces` uses `omitempty` in `layout.Store`. Existing `v0.41.x` `layout.json` files decode with `HiddenSpaces == nil` (visible in all spaces).
- Older `v0.41.x` builds reading a newer `layout.json` ignore the unknown `hidden_spaces` key without error. No running shell stops or starts.

## Tests

- **Layout (`internal/layout`)**: Round-trip `Store.HiddenSpaces`, backward compatibility with `v0.41.x` JSON lacking `hidden_spaces`, and `names.go` preservation.
- **Rex & RexAPI (`internal/rex`, `internal/rexapi`)**: `spaces.visibility` toggles `""` (Default) and named spaces, `offer: true` adds to `Store.Spaces`, `spaces.rename` and `spaces.delete` update `HiddenSpaces`, `gorex.space.list` returns `hidden_spaces`, and old-server fallback when `CapabilitySpaceVisibility` is absent.
- **Desktop**: Unit tests for `hostShown`, offline replay queue, and `ui.NewTester` / Mac mini E2E verification of New Space and Edit Spaces host pickers.
- **Web**: `npm run check` and `npm test` covering `projectmodel` / `projectops` space host filtering and pending visibility replay.
- **iOS**: `ProjectTests.swift` covering `SpaceBook` visibility state, offline replay, rename/delete cleanup, and simulator build/E2E verification.

## Phases

1. **Server model & Rex API**: `Store.HiddenSpaces`, `spaces.visibility`, `gorex.space.set_visibility`, and `gorex.space.list` `hidden_spaces`.
2. **Desktop**: Offline queue, sidebar filtering, and New Space / Edit Spaces host pickers.
3. **Web client**: `HostModel.hiddenSpaces`, offline queue, sidebar filtering, and New/Edit Space host pickers.
4. **Rex Go (iOS)**: `ProjectListing.hiddenSpaces`, `SpaceBook` queue + SSH fallback, `HostListView` filtering, and `EditSpaces` / New Space host pickers.

## Open questions

None.
