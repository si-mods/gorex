---
name: IOS-039
description: "Rex Go spawns tabs and agent turns through gorex.lifecycle.spawn with client-generated UUID idempotency, observes gorex.lifecycle_changed in a local state map, falls back to session.new_window on older hosts, and reconciles missing tabs on connect with gorex.lifecycle.get. Use when changing Lifecycle.swift, Host.swift lifecycle handling, or iOS tab/agent launch."
metadata:
  created: "2026-11-29"
  updated: "2026-11-29"
---

# IOS-039: Rex Go lifecycle protocol client

Status: built.

This doc decides how Rex Go on iOS adopts the server-owned tab and session lifecycle protocol defined in [`MOD-017`](MOD-017-lifecycle.md) (Phase 4). It builds on [`IOS-035`](IOS-035-agent-highlight.md), [`IOS-038`](IOS-038-tile-status-marks.md), and [`MOD-010`](MOD-010-agent-launchers.md).

## Problem

1. **Mobile reconnects duplicate tabs.** Rex Go previously opened every project tab and quick-launcher agent through `session.new_window` without an idempotency key. If a control connection dropped mid-request on cellular or after app suspension and retried, the host could spawn a second tab or agent process.
2. **No lifecycle observation on iOS.** Without handling `gorex.lifecycle_changed`, Rex Go could not track server-managed lifecycle states (`pending`, `spawning`, `awaiting_prompt`, `ready`, `busy`, `idle`, `closing`, `closed`, `failed`), suppress duplicate replay launches, or surface an active agent mark when a block-level `agentActor` payload had not yet arrived.
3. **Stale client assumptions after disconnect.** If a managed tab rolled back or closed while Rex Go was offline, reconnecting without querying `gorex.lifecycle.get` left no authoritative terminal state in the client.

## Goal

- Detect `"gorex.lifecycle"` in the Rex API welcome features (`Host.lifecycleFeature`) and route tab and agent launches through `gorex.lifecycle.spawn` with `owner: "ios"` and a stable client-generated UUID `id` preserved across retries of the same launch.
- Fall back transparently to `session.new_window` (and `session.create` for legacy sessions) when the host does not advertise `"gorex.lifecycle"`, or when a custom non-agent command argv is configured.
- Observe `gorex.lifecycle_changed` events in a small local map (`id -> LifecycleRecord` with state and monotonic `seq`) on `Host`.
- Use the local lifecycle map to prevent duplicate launches on replay, supply the existing row `sparkles` mark (`AgentHighlight.State`) when block-level `agentActor` is absent, and clear that mark immediately on `closed` or `failed` without adding any new UI.
- On connect/reconnect, reconcile any known non-terminal lifecycle whose tab is absent from the host's live views via `gorex.lifecycle.get`, recording `failed`/`closed` rather than silently resurrecting the tab.

## Non-goals

- Adding new badges, pills, or visual states beyond the existing `sparkles` agent mark from [`IOS-035`](IOS-035-agent-highlight.md) and [`IOS-038`](IOS-038-tile-status-marks.md).
- Persisting lifecycle records to disk across app launches; the local map lives in memory on `Host`.
- Changing any Go server or gateway code in `internal/`.

## Design

### 1. Feature gate and spawn payload

`Host.hasLifecycle` is true for non-demo hosts whose active `ControlConnection` advertises `"gorex.lifecycle"` in `features`.

When `hasLifecycle` is true, launching a tab or agent turn constructs a `LifecycleSpawnSpec`:

| Field | Value |
| --- | --- |
| `owner` | `"ios"` |
| `id` | Client-generated lowercase UUID, kept unchanged across retries of the same launch |
| `kind` | `"agent"` when launching an agent CLI or prompted turn; `"shell"` for a plain shell tab |
| `dir` | Project folder or working directory when non-empty |
| `project_id` | Target Rex session ID (`session:<uuid>`) when targeting a session/project |
| `name` | Optional tab label when provided |
| `space` | Optional space name when provided |
| `agent` | `{"id": "<agent-id>", ...}` (with optional `mode`, `resume`) when `kind == "agent"` and an agent ID is supplied |
| `prompt` | Initial turn prompt when non-empty |
| `keep` | `true` by default for interactive iOS tabs |
| `wait_until` | `"ready"` when `prompt` is non-empty; `"spawning"` otherwise so interactive tabs open promptly |

When `hasLifecycle` is false, or when a custom non-agent shell command (`command` or `config.command`) is requested, `Host.newWindow` falls back to `session.new_window` unchanged.

### 2. Idempotency and retry across reconnects

Every launch carries a `launchID` (defaulting to a fresh lowercase UUID). Before sending `gorex.lifecycle.spawn`, `Host` checks its local `lifecycles[launchID]` map:

- If an active record already exists with a primary pane (`paneIDs.first`), `Host` returns that block ID directly without sending a duplicate RPC.
- If a terminal record (`closed` or `failed`) already exists for `launchID`, `Host` does not resurrect it; `failed` throws the recorded error and `closed` returns `nil`.

If `gorex.lifecycle.spawn` fails because the control connection dropped (`RexError.code == "offline"` or `URLError`), `Host` waits for `online()`, re-checks `lifecycles[launchID]` (in case `gorex.lifecycle_changed` arrived on reconnect), and retries `gorex.lifecycle.spawn` once with the **same** `(owner: "ios", id: launchID)` payload.

### 3. Observing `gorex.lifecycle_changed`

`Host.apply(_:)` handles `"gorex.lifecycle_changed"` (both direct and unwrapped from `session_event`) and parses `LifecycleRecord` (`id`, `owner`, `kind`, `state`, `seq` or `lifecycle_seq`, `substatus`, `project_id`, `tab_id`, `pane_ids`/`panes`, `agent.id`, `took_over_at`, `error`, `error_code`, `rolled_back`).

Updates into `Host.lifecycles[id]` are monotonic by `seq`: an incoming record with a lower `seq` than the stored record is ignored, and equal/newer records preserve known `tabID`/`projectID`/`paneIDs`/`agentID` metadata if omitted from a sparse event.

### 4. Row agent mark fallback

`Host.agentState(for:at:)` and `Host.windowAgentState(_:at:)` keep the existing block-level `AgentActor` rules as primary:

- If a block has an explicit `agentActor`, was locally taken over (`agentCleared`), or exited (`exited`), the block-level decision wins.
- When block-level `agentActor` is absent (and the block has not been locally cleared or exited, and `AgentHighlight.isEnabled` is true), `Host` checks `lifecycles` for a matching active agent record (`kind == "agent"`, `state` not in `closing`/`closed`/`failed`, `tookOverAt == nil`) by `paneIDs` or `tabID`.
- When that lifecycle transitions to `closed` or `failed` (or `closing`), `showsAgentMark` becomes `false` and the existing `sparkles` mark clears immediately.

### 5. Restore on connect

On every `bootstrap(_:)`, if `lifecycles` holds any non-terminal record, `Host` marks reconciliation pending. As soon as all sessions on the host have loaded their views (`sessions.allSatisfy { $0.view != nil }`), `Host` checks each non-terminal lifecycle against the live `window_id` and `block_id` sets:

- If the lifecycle's tab and panes are absent from the live views, `Host` calls `gorex.lifecycle.get` with `id` (and `owner` when non-empty).
- The returned record updates `Host.lifecycles[id]` (reflecting `failed` or `closed` and clearing any agent mark).
- If the host answers `not_found`, `Host` records the entry as `closed` locally rather than resurrecting it.

### Code

| File | Role |
| --- | --- |
| `ios/GoRex/Rex/Lifecycle.swift` | `LifecycleState`, `LifecycleRecord`, `LifecycleSpawnSpec`, and payload/event parsing. |
| `ios/GoRex/Rex/Host.swift` | `lifecycleFeature`, `hasLifecycle`, `lifecycles` map, `spawnLifecycle`, `newWindow` protocol path + fallback, `gorex.lifecycle_changed` handling, lifecycle-backed `agentState`/`windowAgentState`, and `reconcileLifecycles` via `gorex.lifecycle.get`. |
| `ios/GoRex/Views/HostSection.swift` | Passes the quick-launcher `Host.Agent` ID through `newProjectTab` to `Host.newWindow`. |
| `ios/GoRexTests/LifecycleTests.swift` | Unit and `FakeRex` integration tests for spawn payload shape, UUID stability across retries, event parsing and monotonic seq, feature fallback, replay deduplication, agent-mark fallback/clearing, and reconnect restore. |

## Tests

- **Spawn payload shape:** `owner: "ios"`, `id`, `kind`, `dir`, `project_id`, `agent`, `prompt`, `wait_until`.
- **UUID stability across retries:** Disconnect during `gorex.lifecycle.spawn` retries after reconnect with the exact same `id`.
- **Event parsing & row mark:** `gorex.lifecycle_changed` updates `state` and `seq`, ignores stale lower `seq`, drives `agentState`/`windowAgentState` when block `agentActor` is absent, and clears on `closed`/`failed`.
- **Feature fallback:** Hosts without `"gorex.lifecycle"` continue using `session.new_window`.
- **No duplicate spawn on replay:** Replaying a launch whose `id` is already active (or terminal) in `lifecycles` does not issue a second `gorex.lifecycle.spawn`.
- **Restore on connect:** Reconnecting when a known lifecycle's tab is gone queries `gorex.lifecycle.get` and reflects `failed`/`closed` in `lifecycles`.
