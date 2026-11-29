---
name: LIFECYCLE-001
description: "One protocol for the whole lifecycle of a tab and its sessions: idempotent spawn, state machine, prompt verification with rollback, ownership, reap, move, close and upgrade restore. Use when changing tab or session creation, gorex delegate, gorex wait, layout commands or Rex API lifecycle methods."
metadata:
  created: "2026-11-29"
  updated: "2026-11-29"
---

# LIFECYCLE-001: Tab and session lifecycle protocol

Status: proposal.

This doc defines one server-owned lifecycle protocol for creating, configuring, observing, moving, closing, reaping, and restoring a tab and its panes as one atomic unit across the CLI, the desktop app, Rex Go on iOS, and external coordinators. It extends [`MOD-001`](MOD-001-osc-7501.md), [`MOD-002`](MOD-002-projects.md), [`MOD-005`](MOD-005-client-prompts.md), [`MOD-016`](MOD-016-peer-delegation.md), and [`DSK-016`](DSK-016-agent-pane-highlight.md).

## Problem

GoRex exposes layout and session primitives across two layers: internal `rex.LayoutCommand` ops in `internal/rex/layout_apply.go` (`space.create`, `tab.create`, `pane.split`, `tab.to_space`, `project.create`, `project.move`, `tab.close`, `pane.close`, `layout.apply`) and Rex API methods in `internal/rexapi/` (`session.create`, `session.new_window`, `session.new_split`, `session.move_window`, `gorex.move_window`, `session.close_window`, `block.close`, `session.set_label`, `gorex.project.*`, `gorex.space.*`). Higher-level workflows such as `gorex delegate` (`internal/cli/delegate.go`, `internal/rex/delegate.go`) and Rex Go tab creation (`ios/GoRex/Rex/Host.swift`) compose these calls by hand, which leaves seven reliability gaps:

- **Half-created tabs survive failed prompt delivery (#1285).** In `Server.doDelegate` (`internal/rex/delegate.go`), `createDelegatedTab` commits the new tab to `layout.Store` first and then runs `waitTUIReady` and `deliverTurnPrompt`. When an agent startup modal covers the input box and swallows bracketed paste, `deliverTurnPrompt` retries blindly, returns `"did not accept prompt after 3 attempts"`, and leaves an orphaned live pane in the user's project sidebar.
- **Multi-pane creation is not one layout transaction.** `Gateway.buildWindow` (`internal/rexapi/layout_spec.go`) issues `tab.create`, then `pane.rename`, then one `pane.split` per split node. Intermediate states publish to connected clients, and a failure mid-tree relies on a best-effort `tab.close`.
- **Retries create duplicate tabs.** Neither `tab.create`, `session.new_window`, nor `delegate` accepts a caller-supplied idempotency key. When a mobile connection drops in `Host.online` (`ios/GoRex/Rex/Host.swift`) or a coordinator restarts during `waitDelegateSubscribed` (`internal/cli/delegate.go`), retrying spawns a second tab and a second agent process.
- **No explicit lifecycle state machine exists.** `delegatedRun.status` (`internal/rex/delegate.go`) tracks only `"running"`, `"completed"`, `"blocked"`, `"failed"`, and `"timeout"` in memory. Clients cannot distinguish process spawn from TUI settle or prompt acceptance, and `gorex wait` (`internal/cli/run_cmd.go`) polls `c.List()` every `100 ms` or scrapes terminal text with `--contains`.
- **No task identity, owner lease, or reaper exists.** `AgentActor` (`internal/rex/session.go`, [`DSK-016`](DSK-016-agent-pane-highlight.md)) records `createdBy`, `agent`, and `parentSession` for UI highlights, and `session.owner` (`internal/rex/journal.go`) records a peer public key, but nothing tracks a coordinator's logical task ID (such as `GOREX-1285` or `AQARA-42`), a TTL, or abandoned panes left behind after a coordinator crash.
- **Delegation state vanishes on `gorex server upgrade`.** `handoff` and `sessionState` (`internal/rex/upgrade.go`) preserve PTY descriptors, screen snapshots, OSC 7501 records, and `AgentActor`, while `Server.delegates` (`map[string]*delegatedRun` in `internal/rex/delegate.go`) lives only in memory. An in-place upgrade loses transcript file offsets, `agentSession` IDs, and turn state.

## Goal

- Provide one `gorex.lifecycle.*` protocol and `gorex.lifecycle_changed` event stream usable by the CLI, the desktop app, Rex Go (`ios/GoRex/Rex/Host.swift`), the web client, and external scripts or coordinators.
- Guarantee idempotent `spawn` keyed by `(owner, id)` so repeating a spawn request after a timeout or disconnect returns the same lifecycle instance without opening duplicate panes.
- Drive every tab through a deterministic server-side state machine (`pending` → `spawning` → `awaiting_prompt` → `ready` → `busy` → `idle` → `closing` → `closed`, plus `failed`) observed through server events rather than client screen scraping.
- Guarantee atomic rollback before `ready`: if process creation, layout placement, TUI readiness, or prompt acceptance fails, the server closes the panes it created and records failure evidence (`error`, `raw_capture`, transition log) in the lifecycle record and event stream.
- Support ownership, TTL, `--keep`, and safe `reap` of abandoned panes while never reaping a pane that a human took over (`tookOverAt` set).
- Preserve lifecycle identity (`id`, `project_id`, `tab_id`, `pane_ids`, `agent_session`, transcript offset) across project/space moves and in-place `gorex server upgrade`.

## Non-goals

- Replacing low-level interactive layout mutations (`pane.resize`, `pane.swap`, `float.set_state`, `tab.set` drag arrangements). Interactive pane geometry inside an existing tab continues to use `rex.LayoutCommand` and `layout.apply`.
- Cross-host git synchronization inside `spawn`. Moving uncommitted working trees stays in `gorex teleport` ([`DSK-003`](DSK-003-teleport.md)).
- Server-enforced OS sandboxes for `--mode read-only` ([`MOD-016`](MOD-016-peer-delegation.md)). Agent permission flags remain application-level hints.
- Multi-host distributed transactions. Each GoRex server owns the lifecycles of the tabs and processes on its own host ([`MOD-002`](MOD-002-projects.md)).

## Design

### Behavior

1. **Create and configure (`spawn`).** A caller (such as `gorex delegate`, `gorex new`, Rex Go's quick launcher, or an external coordinator) sends `gorex.lifecycle.spawn` with a caller-supplied task `id` (for example `"GOREX-1285"`), `owner`, `kind` (`"agent"` or `"shell"`), target `dir` or `project_id`, optional split `panes` tree, `agent`, `prompt`, `deadline`, and `keep`/`ttl_ms`. Calling `spawn` again with the same `(owner, id)` and matching parameters returns the existing instance in its current state.
2. **Startup and prompt verification.** The server places all requested panes of the tab in one layout commit (`spawning`). For an agent or prompted tab, the server waits for the TUI input prompt to settle, presses Escape to dismiss startup notices, pastes the prompt (`awaiting_prompt`), verifies that the prompt text appeared in the input box, submits Return, and confirms turn acceptance via the agent transcript or OSC 7501 before marking the instance `ready` and `busy`. If startup or prompt acceptance fails, the server closes the created tab, transitions the instance to `failed` (`rolled_back: true`), and emits `gorex.lifecycle_changed` with the captured screen diagnostic.
3. **Observe (`gorex.lifecycle_changed` and `wait`).** Subscribers on `/api/control` or `gorex events` receive edge-triggered `gorex.lifecycle_changed` events on every state transition. `gorex wait -s <id-or-sid> --status <state>` subscribes first, checks current state, and returns immediately once the instance reaches or has already passed `<state>`, or exits non-zero at once if the instance enters `failed` or `closed`.
4. **Warm turns (`send`).** While an instance is `idle` (or `ready`), a caller sends follow-up work via `gorex.lifecycle.send`, which transitions `idle` → `awaiting_prompt` → `busy` → `idle` without rolling back prior work if a later prompt fails.
5. **Move, close, reap, and restore.** `gorex.lifecycle.move` moves the unit's tab across projects or spaces on the host while keeping `id`, `tab_id`, and `pane_ids` unchanged. `gorex.lifecycle.close` ends the tab's panes while preserving any git branch by default (`keep_branch: true`), refusing to kill a human-taken-over tab unless `force: true`. `gorex.lifecycle.reap` sweeps expired or abandoned instances for an `owner` or task prefix. In-place `gorex server upgrade` hands active lifecycle records to the new binary so all IDs, PTYs, and transcript offsets survive.

### 1. Resource model

A `Lifecycle` instance represents one managed tab (or a split subtree spawned into an existing tab) and all sessions created for it on one host:

```json
{
  "id": "GOREX-1285",
  "owner": "coordinator:main",
  "principal": "local",
  "kind": "agent",
  "state": "busy",
  "substatus": "",
  "seq": 5,
  "spec_hash": "sha256:9f2c8a...",
  "dir": "/home/alice/code/gorex",
  "space": "Work",
  "project_id": "session:7b2e4d10-3a11-8b42-9c01-445566778899",
  "tab_id": "window:018f3c2a-7b40-7112-8a9e-001122334455",
  "placement": {
    "mode": "new_tab",
    "after_tab_id": "",
    "focus": false
  },
  "panes": [
    {
      "role": "primary",
      "pane_id": "block:4d91a0c2-1122-8f00-aabb-ccddeeff0011",
      "sid": "ef03fcf48f3b",
      "label": "claude",
      "command": ["/bin/zsh", "-lic", "exec /usr/local/bin/claude \"$@\"", "--", "--session-id", "c81d4e2e-bcf2-11e6-869b-7df92533d2db"],
      "pid": 48210,
      "exited": false,
      "exit_code": 0
    }
  ],
  "agent": {
    "id": "claude",
    "mode": "full",
    "agent_session": "c81d4e2e-bcf2-11e6-869b-7df92533d2db",
    "resumed": false,
    "transcript_offset": 18432
  },
  "prompt": "Fix startup notice handling in prompt delivery",
  "turn": 1,
  "result": "",
  "raw_capture": "",
  "error": "",
  "error_code": "",
  "rolled_back": false,
  "keep": false,
  "keep_branch": true,
  "branch": "fix/1285-prompt-overlay",
  "ttl_ms": 1800000,
  "deadline": "2026-11-29T10:30:00Z",
  "cancel_on_deadline": true,
  "parent_session": "a1b2c3d4e5f6",
  "took_over_at": null,
  "created_at": "2026-11-29T10:15:00Z",
  "updated_at": "2026-11-29T10:15:03Z"
}
```

#### Mapping to existing GoRex and Rex API identifiers

Every ID in `Lifecycle` maps deterministically to the existing five-level hierarchy in [`MOD-002`](MOD-002-projects.md) and `internal/rexapi/ids.go` with no new ID namespace for workspaces, tabs, or panes:

| Lifecycle field | GoRex server model (`internal/layout`, `internal/rex`) | Rex API model (`internal/rexapi`) | Stability across move and upgrade |
| --- | --- | --- | --- |
| `id` | `Lifecycle.ID` (caller task key, unique per `owner` on host) | `id` in `gorex.lifecycle.*` | Immutable for the life of the record |
| `space` | `layout.Workspace.Space` (`""` is Default) | `session.project.space` | Updates on `gorex.space.rename` or `project.update` |
| `project_id` | `layout.Workspace.ID` (matched by `matchProjectForDir` or `noProject`) | `session:<uuid>` via `sessionID(ws.ID)` (`UUIDv8` in `internal/rexapi/ids.go`) | Changes only when `gorex.lifecycle.move` moves the tab to another project |
| `tab_id` | `layout.Tab.ID` (`layout.NewTabID()`) | `window:<Tab.ID>` (`mWindow.id` in `internal/rexapi/model.go`) | Preserved across `project.move`, `tab.to_space`, and `server upgrade` |
| `panes[i].sid` | `session.id` (12-hex PTY ID in `internal/rex/session.go`) | internal `mBlock.sid` (`GOREX_SESSION` inside the shell) | Preserved across moves, `server upgrade`, and crash restore |
| `panes[i].pane_id` | `layout.Node.SID` | `block:<uuid>` via `blockID(sid)` (`UUIDv8` in `internal/rexapi/ids.go`) | Preserved wherever `sid` survives |
| `agent.agent_session` | `session.AgentSession` / `delegatedRun.agentSession` | `agent.agent_session` | Preserved for warm turns and cold `--resume` |

### 2. State machine

```
pending ──► spawning ──► awaiting_prompt ──► ready ──► busy ◄──► idle ──► closing ──► closed
   │           │                │                        │         │
   └───────────┴────────────────┴──► failed (rollback)   └─────────┴──► failed (no rollback)
```

- **Pre-`ready` rollback rule:** `ready` is the commit boundary of spawn. Any failure in `pending`, `spawning`, or `awaiting_prompt` (turn 1) transitions to `failed`, closes every pane that `spawn` created, removes the tab if empty, sets `rolled_back: true`, and retains the tombstone record.
- **Post-`ready` preservation rule:** Once an instance reaches `ready`, its panes hold real user or agent state. A non-zero process exit or turn error in `busy` transitions to `failed` with `rolled_back: false` (leaving the tab open for inspection until closed or reaped), and a warm follow-up failure on `gorex.lifecycle.send` (turn > 1) returns the instance to `idle` with `error` populated when the interactive TUI is still alive.

| Transition | Trigger | Authoritative server detector (no client screen scraping) |
| --- | --- | --- |
| `∅ → pending` | `gorex.lifecycle.spawn` accepted | Argument validation (`rex.VolumePath`, agent lookup in `internal/rex/agents.go`) and `(owner, id)` reservation under `Server.lifecycleMu`. |
| `pending → spawning` | PTY creation and layout placement begin | `Server.createHeld` starts PTY(s) and `Server.commitLayout` writes the tab and split tree into `layout.Store` in one revision. |
| `spawning → awaiting_prompt` | Initial `prompt` is non-empty and TUI settled | Server internal TUI readiness check (`waitTUIReadyWith` in `internal/rex/delegate.go`: non-empty VT frame, quiet window, OSC 7501 `idle` in `internal/rex/status.go` or bracketed paste `?2004h` in `internal/rex/session_vt.go`). |
| `spawning → ready` | Initial `prompt` is empty and shell or TUI settled | For `kind: "shell"`, PTY is live (`SessionInfo.Idle` via foreground PGID in `internal/rex/proc_*.go` or running `command`). For `kind: "agent"`, `waitTUIReadyWith` succeeded. |
| `awaiting_prompt → ready` | Initial prompt accepted on turn 1 | `deliverPromptWith` confirms `PromptAccepted` from `agentTranscript.ParseRow` (`internal/rex/delegate_transcript.go`), OSC 7501 transition to `working`/`done`, or post-paste output beyond `promptEchoAllowance`. |
| `ready → busy` | Turn 1 execution or custom `command` running | Emitted immediately after `ready` when a prompt or non-shell command is active. Substate `substatus: "blocked"` mirrors OSC 7501 `state=blocked` or `MOD-005` prompt wait without leaving `busy`. |
| `ready → idle` | Promptless shell or agent waiting at input prompt | Emitted immediately after `ready` when `prompt` is empty and no foreground child command is running. |
| `busy → idle` | Turn completes while session stays alive | `tailDelegate` observes `TurnDone` in transcript JSONL, OSC 7501 transitions to `idle`/`done`, or shell foreground PGID returns to the login shell (`SessionInfo.Idle`). |
| `idle → awaiting_prompt` | `gorex.lifecycle.send` starts warm turn `N > 1` | `deliverTurnPrompt` begins pasting the follow-up prompt. Once accepted, the instance transitions `awaiting_prompt → busy` (skipping `ready`, which marks initial spawn). |
| `busy | idle → closing` | `gorex.lifecycle.close`, `reap`, UI tab close, or sync auto-close (`!keep` on clean exit) | `Server.apply` removes the tab/panes from `layout.Store` and starts `Server.endAll`. |
| `closing → closed` | All lifecycle PTYs reaped | `watchExit` (`internal/rex/server.go`) closes `ss.done` for all `panes` and confirms layout removal. |
| `pending | spawning | awaiting_prompt → failed` | Missing folder, missing agent, early exit, undismissed notice, echo failure, or deadline | Server aborts startup, runs compensating `tab.close`/`pane.close` rollback (`rolled_back: true`), captures `sessionPlainText` into `raw_capture`, and emits `gorex.lifecycle_changed`. |
| `busy → failed` | Primary PTY exits non-zero, transcript `IsError` with exit, or `cancel_on_deadline` | `watchExit` records `ExitCode != 0` or deadline timer kills PTY (`rolled_back: false`). |

#### Guarantees for `gorex wait --status`

`gorex wait [-s TARGET] --status <STATE>` (`internal/cli/run_cmd.go`) gains first-class support for lifecycle states alongside legacy OSC 7501 states:

1. **Subscribe-before-check:** `wait` subscribes to the event stream before calling `gorex.lifecycle.get`, eliminating the `100 ms` `c.List()` polling loop and closing all race windows.
2. **Monotonic milestone satisfaction:** Waiting for `--status ready` succeeds immediately if the instance is already in `ready`, `busy`, or `idle` (`seq` passed the `ready` milestone). Waiting for `--status idle` after turn `N` waits until `state == "idle"` with `turn >= N` (or `state == "closed"` when `!keep` auto-closed on clean completion).
3. **Fail-fast termination:** If the caller waits for `ready`, `busy`, or `idle` and the instance transitions to `failed` (or `closed` before reaching the target state), `wait` exits immediately with `ExitFailed` (`1`) and prints `error` and `error_code` instead of hanging until `--timeout`.
4. **Blocked surfacing:** `wait --status idle` optionally pairs with `--stop-on-blocked` (used by synchronous `delegate`) to return promptly when `state == "busy"` and `substatus == "blocked"`.

### 3. Methods and events

The Rex API gateway (`internal/rexapi/methods.go`) registers seven methods under feature `"gorex.lifecycle"` (`"feature_versions": {"gorex.lifecycle": 1}` in welcome), backed by `"lifecycle.*"` ops on the session server (`internal/rex/proto.go`, `CapabilityLifecycle = "lifecycle"` in `remoteAllowed`).

#### Method mapping and transaction boundaries

| Method | Purpose | Existing methods / internal ops composed | Single atomic `commitLayout` transaction | Outside `commitLayout` (async I/O with compensating rollback) |
| --- | --- | --- | --- | --- |
| `gorex.lifecycle.spawn` | Idempotently create tab/panes, start process(es), and optionally deliver prompt 1 | `rex.ProjectFolder`, `matchProjectForDir` / `project.create`, `startPaneWithActor`, `tab.create` + `SplitTree`, `waitTUIReady`, `deliverTurnPrompt` | Inserting/matching workspace + creating `layout.Tab` + placing full split tree of `layout.Node`s + `Workspace.Used` in one `commitLayout(after, rev)` | Folder `stat` before lock, PTY `fork/exec` (`a.made`), TUI settle, Escape overlay dismissal, bracketed paste, echo check, and Return ack |
| `gorex.lifecycle.send` | Deliver warm follow-up prompt to `ready`/`idle` instance | `deliverTurnPrompt` (`ss.pasteFromActor`, `ss.keyFromActor`, `ss.write`) | None (layout does not change) | Prompt paste, echo check, and Return ack |
| `gorex.lifecycle.get` | Read one instance by `id` (and `owner`) or `sid`/`tab_id` | Replaces `delegate.result` + `session.view` + `gorex ls` joins | Read-only snapshot under `lifecycleMu` | Optional `sessionPlainText` capture when `include_capture: true` or failed/blocked |
| `gorex.lifecycle.list` | List instances filtered by `owner`, `prefix`, `state`, `project_id`, or `space` | Replaces client-side `gorex ls` + `gorex layout` filtering | Read-only snapshot under `lifecycleMu` | None |
| `gorex.lifecycle.move` | Move lifecycle tab to another project, `No Project`, or space/tab position | `project.move` (`moveToProject`), `project.update` (`SpaceName`), `tab.to_space`, `tab.move` | Removing tab from source workspace, inserting into target workspace, and updating `Space` in one `commitLayout` | `Gateway.keepAttached` block-owner reconciliation after commit |
| `gorex.lifecycle.close` | Close lifecycle tab/panes with `keep_branch` and takeover safety | `tab.close` / `pane.close` (with `Base: Tab.Rev`) + `endAll` | Unlinking lifecycle `pane_ids` / `Tab.ID` from `layout.Store` in one `commitLayout` (preserving `layout.apply` invariants) | `Server.endAll` PTY termination and wait outside `applyMu`, plus optional clean worktree prune |
| `gorex.lifecycle.reap` | Sweep abandoned, expired, or terminal instances matching filter | Batch `tab.close` / `pane.close` via `applyBatch` (`layout.apply` semantics) + `endAll` | Removing all reaped tabs/panes from `layout.Store` in one `applyBatch` commit | `Server.endAll` PTY kills in parallel |

Keeping `layout.apply`'s atomicity (`internal/rex/layout_apply.go`) requires a strict split: every change to `layout.Store` executes inside `Server.change` as a single compare-and-swap on `s.layoutRev` with `Tab.Rev` conflict detection and `localSIDs` conservation checks, whereas OS-blocking operations (`ProjectFolder` stat, process `fork/exec`, TUI rendering waits, prompt paste/ack, and `endAll` process reaping) never hold `applyMu`.

#### Concrete request and response payloads

**1. `gorex.lifecycle.spawn`**

Request:
```json
{
  "id": "GOREX-1285",
  "owner": "coordinator:main",
  "kind": "agent",
  "dir": "/home/alice/code/gorex",
  "project_id": "",
  "space": "Work",
  "create_project": false,
  "name": "Fix #1285 prompt overlay",
  "placement": {
    "mode": "new_tab",
    "anchor_pane_id": "",
    "direction": "horizontal",
    "focus": false
  },
  "panes": {
    "pane": {"role": "primary", "label": "claude"}
  },
  "agent": {
    "id": "auto",
    "mode": "full",
    "resume": ""
  },
  "prompt": "Fix startup overlay swallowing delegated prompts",
  "keep": false,
  "keep_branch": true,
  "branch": "fix/1285-prompt-overlay",
  "ttl_ms": 1800000,
  "deadline": "2026-11-29T10:30:00Z",
  "cancel_on_deadline": true,
  "wait_until": "ready"
}
```

- `wait_until` accepts `"spawning"` (return as soon as layout IDs exist, ~50 ms), `"ready"` (default for `--async`: return only after prompt acceptance or rollback so callers never see a fake `"running"` handle for `#1285`), or `"idle"` (synchronous execution until the turn completes or blocks, bounded by connection keepalive or `timeout_ms`).
- `panes` uses the recursive `specTree` shape (`{"pane": {...}}` or `{"split": {"direction": "horizontal", "ratio": 0.5, "before": ..., "after": ...}}`), committed in one `layout.Store` write rather than N sequential `pane.split` calls.

Response:
```json
{
  "created": true,
  "lifecycle": {
    "id": "GOREX-1285",
    "owner": "coordinator:main",
    "kind": "agent",
    "state": "busy",
    "seq": 5,
    "project_id": "session:7b2e4d10-3a11-8b42-9c01-445566778899",
    "tab_id": "window:018f3c2a-7b40-7112-8a9e-001122334455",
    "panes": [
      {
        "role": "primary",
        "pane_id": "block:4d91a0c2-1122-8f00-aabb-ccddeeff0011",
        "sid": "ef03fcf48f3b"
      }
    ],
    "agent": {
      "id": "claude",
      "mode": "full",
      "agent_session": "c81d4e2e-bcf2-11e6-869b-7df92533d2db"
    },
    "turn": 1,
    "rolled_back": false
  }
}
```

**2. `gorex.lifecycle.send`**

Request:
```json
{
  "id": "GOREX-1285",
  "owner": "coordinator:main",
  "turn": 2,
  "prompt": "Add a unit test for late splash overlays",
  "wait_until": "ready"
}
```
`turn` is an optional idempotency sequence. If `lifecycle.turn == 2` is already `busy` or `idle` with the same prompt hash, `send` returns the existing turn without pasting twice. If `turn` mismatches, `send` returns `conflict`.

**3. `gorex.lifecycle.get` and `gorex.lifecycle.list`**

`gorex.lifecycle.get` request (lookup by `id` + `owner`, `tab_id`, or `sid`) and `gorex.lifecycle.list` request/response:
```json
{"id": "GOREX-1285", "owner": "coordinator:main", "include_capture": false}
```
```json
{"owner": "coordinator:main", "prefix": "GOREX-", "states": ["spawning", "awaiting_prompt", "busy", "idle"]}
```
```json
{"lifecycles": [{"id": "GOREX-1285", "owner": "coordinator:main", "state": "busy", "seq": 5}]}
```

**4. `gorex.lifecycle.move`**

Request and response:
```json
{
  "id": "GOREX-1285",
  "owner": "coordinator:main",
  "project_id": "session:11223344-5566-8777-9888-99aabbccddee",
  "space": "Work",
  "before_tab_id": ""
}
```
```json
{
  "lifecycle": {"id": "GOREX-1285", "project_id": "session:11223344-5566-8777-9888-99aabbccddee", "space": "Work", "seq": 6},
  "from_revision": 12,
  "to_revision": 8
}
```

**5. `gorex.lifecycle.close` and `gorex.lifecycle.reap`**

`gorex.lifecycle.close` request/response and `gorex.lifecycle.reap` request/response:
```json
{"id": "GOREX-1285", "owner": "coordinator:main", "keep_branch": true, "remove_worktree": false, "force": false}
```
```json
{"lifecycle": {"id": "GOREX-1285", "state": "closed", "keep_branch": true, "branch": "fix/1285-prompt-overlay"}}
```
```json
{"owner": "coordinator:main", "prefix": "AQARA-", "idle_for_ms": 600000, "include_failed": true, "dry_run": false}
```
```json
{"reaped": ["AQARA-41", "AQARA-42"], "skipped_taken_over": ["AQARA-43"]}
```

**6. Event `gorex.lifecycle_changed`**

Emitted on `/api/control` to connections with `event_scope: "all"` or attached to `project_id`, and mirrored on the session server subscribe stream (`internal/rex/events.go`) as `{"event": "lifecycle", "lifecycle": ...}` for `gorex events`:

```json
{
  "type": "gorex.lifecycle_changed",
  "seq": 104,
  "session_id": "session:7b2e4d10-3a11-8b42-9c01-445566778899",
  "payload": {
    "id": "GOREX-1285",
    "owner": "coordinator:main",
    "previous_state": "awaiting_prompt",
    "state": "failed",
    "substatus": "",
    "lifecycle_seq": 4,
    "project_id": "session:7b2e4d10-3a11-8b42-9c01-445566778899",
    "tab_id": "window:018f3c2a-7b40-7112-8a9e-001122334455",
    "pane_ids": ["block:4d91a0c2-1122-8f00-aabb-ccddeeff0011"],
    "turn": 1,
    "error_code": "prompt_blocked_by_notice",
    "error": "delegated agy prompt blocked by undismissed startup notice after 3 attempts",
    "rolled_back": true,
    "raw_capture": "┃ Introducing Workspace Sync ...\nPress Ctrl+G to continue",
    "updated_at": "2026-11-29T10:15:08Z"
  }
}
```

### 4. Reliability, idempotency, and rollback

#### Idempotency by `(owner, id)`

- The server computes `spec_hash` (SHA-256 over canonical `kind`, cleaned `dir`, `project_id`, `panes` shape, `agent.id`, `agent.mode`, `agent.resume`, and initial `prompt`).
- When `gorex.lifecycle.spawn` arrives for an existing `(owner, id)`:
  - If `spec_hash` matches and `state` is active (`pending`, `spawning`, `awaiting_prompt`, `ready`, `busy`, `idle`), the server attaches to the in-flight waiter for `wait_until` and returns `"created": false` with the same `Lifecycle` instance.
  - If `spec_hash` matches and `state` is terminal (`closed` or `failed`), the server returns `"created": false` with the terminal tombstone unless the caller passes `"recreate_if_terminal": true`, preventing a late retry after cleanup from resurrecting a finished task.
  - If `spec_hash` differs, the server returns HTTP 409 `conflict` (`code: "idempotency_conflict"`) with the existing record.

#### Prompt acceptance verification (#1285)

`deliverPromptWith` (`internal/rex/delegate.go`) becomes the `awaiting_prompt` driver with four strict invariants:

1. **Frame settle before paste:** `waitTUIReadyWith` requires non-empty rendered VT text and a `400 ms` quiet window after any early control-only OSC 7501 `idle` sequence, bounded at `20 s` (`delegateReadyWait`).
2. **Overlay dismissal:** Before each paste and before pressing Return, `dismissNoticesWith` inspects `screenTail(txt, rows)` for modal hints (`esc to dismiss/close`, `Introducing …`, and interactive `client_prompt_requested` blockers), sends `KeyInput{Key: "Escape"}` via `ss.keyFromActor`, and waits up to `1.5 s` for the modal to clear (up to 3 dismissals).
3. **Input-box echo check:** After `ss.pasteFromActor`, `waitPromptEchoWith` polls up to `600 ms` for `promptAppearedOnScreen(pre, cur, prompt)` (24-rune squashed head/tail delta or `[Pasted…` chip count increase) or immediate transcript `PromptAccepted`. In bracketed-paste mode (`ss.bracketedPaste() == true`), if nothing echoed and no turn started, the paste was swallowed: the driver **never sends Return to an empty box**, backs off `300 ms × attempt`, re-runs overlay dismissal, and retries up to 3 total attempts.
4. **Submission ack or fail-fast:** After echo settles (`200 ms`), `submitPromptWith` sends Return up to 4 times (`2 s` apart) until `agentTranscript.ParseRow` emits `PromptAccepted`, OSC 7501 transitions to `working`/`blocked`/`done`, or non-transcript output exceeds `promptEchoAllowance`. Child exit or a non-dismissible auth error fails immediately without sleeping through remaining retries.

#### Atomic rollback on pre-`ready` failure

If `spawning` or `awaiting_prompt` (turn 1) fails or hits `deadline`:

1. The server snapshots `sessionPlainText(ss)` (`<= 16 KiB` tail) into `Lifecycle.RawCapture` before killing the PTY so the exact overlay or shell error is preserved.
2. Inside `Server.change`, the server unlinks **only** the `pane_ids` created by this `Lifecycle`. If the tab (`Tab.ID`) holds no other panes (for example, no split added by a human meanwhile), the tab is removed (`removeTab`). If another pane shares the tab, only the lifecycle's leaves unlink (`unlink`).
3. `Server.endAll` terminates the created PTYs outside `applyMu`.
4. The lifecycle record transitions to `state: "failed"`, `rolled_back: true`, `error_code` (`"folder_missing"`, `"agent_not_found"`, `"child_exited_early"`, `"prompt_blocked_by_notice"`, `"prompt_not_accepted"`, or `"deadline_exceeded"`), and broadcasts `gorex.lifecycle_changed`. No orphan pane remains in `layout.Store` or `Server.sessions`.

### 5. Ownership and reap

- **Authenticated `owner` namespace:** On `server.sock`, `principal` is `"local"` and `owner` is caller-chosen (defaulting to `"cli:" + $GOREX_SESSION` or `"app:desktop"`). Over remote links (`internal/rex/remote.go`) or Rex API control connections (`internal/rexapi/clients.go`), the server namespaces `owner` under the authenticated peer/principal so one client cannot overwrite or reap another principal's tasks unless `force: true` is called locally.
- **TTL, `--keep`, and abandonment:**
  - `keep: false` (default for synchronous runs): when a synchronous caller finishes or disconnects, or when `idle` exceeds `ttl_ms` (`ttl_ms > 0`), the instance is eligible for reap.
  - `keep: true` (`--keep`): the tab remains open in `idle` after completion (`ttl_ms: 0` disables idle reap) so a person or warm `lifecycle.send` can continue in it.
  - **Human takeover shield ([`DSK-016`](DSK-016-agent-pane-highlight.md)):** When human UI input sets `session.tookOverAt` (`TakeoverEvent`), `Lifecycle.TookOverAt` latches that timestamp. Both the background TTL reaper (`every 60 s`) and `gorex.lifecycle.reap` skip any instance with non-null `took_over_at` (reporting it in `skipped_taken_over`) unless `force: true` is explicitly set.
- **Coordinator workflow (`GOREX-` and `AQARA-` tasks):**
  - A coordinator assigns deterministic task IDs (`id: "GOREX-1285"`, `id: "AQARA-42"`) under `owner: "coordinator:main"` with `ttl_ms: 1800000` (30 minutes) and `deadline`.
  - After a coordinator restart, `gorex.lifecycle.list {"owner": "coordinator:main"}` recovers every running `GOREX-*` and `AQARA-*` worker and its `state`, `tab_id`, and `turn` without screen scraping. Re-issuing `spawn` for an in-flight ticket attaches to the existing tab.
  - At the end of a wave, `gorex.lifecycle.reap {"owner": "coordinator:main", "prefix": "AQARA-", "idle_for_ms": 300000}` closes all finished or abandoned `AQARA-*` tabs in one batch layout commit while preserving any tab a developer clicked into to debug.

### 6. Move, close, and restore

- **Moving across projects and spaces:** `gorex.lifecycle.move` calls `moveToProject` (`internal/rex/projects.go`) when `project_id` changes (`""` moves to `No Project`), `updateProject` when `space` changes on the project, or `toSpace` / `moveTab` (`internal/rex/layout_apply.go`) when ordering tabs. Because `layout.Tab.ID` and `layout.Node.SID` stay constant across workspace moves, `tab_id` (`window:<Tab.ID>`), `pane_id` (`block:<uuid>`), PTY processes, size locks (`keepAttached` in `internal/rexapi/movewindow.go`), and transcript tailers survive intact. `gorex.lifecycle_changed` publishes the new `project_id` and `space`.
- **Closing with `keep_branch` semantics:** Agent tasks frequently run inside dedicated git worktrees (such as `.claude/worktrees/GOREX-1285` on branch `fix/1285-prompt-overlay`). `gorex.lifecycle.close` defaults to `keep_branch: true` and `remove_worktree: false`: closing the tab kills the PTYs and removes the tab from `layout.Store` while leaving the git branch and commits intact, recording `branch` and `dir` on the `closed` tombstone so the coordinator can open a PR or `--resume` later. When `remove_worktree: true` is passed, the server removes the worktree directory only if `git status --porcelain` is empty (or `force: true`), and still keeps the git ref whenever `keep_branch: true`. If `took_over_at` is non-null and `force` is `false`, `close` returns `conflict` (`code: "taken_over"`).
- **Restoring across `gorex server upgrade` and crash recovery:**
  - **In-place upgrade (`gorex server upgrade`, [`invariants.md`](invariants.md) #1):** `handoff` in `internal/rex/upgrade.go` adds optional `Lifecycles []lifecycleState` (`json:"lifecycles,omitempty"`). Because `upgrade()` holds `s.ops.Lock()` and `sessionState` hands over live PTY master descriptors, screen snapshots, OSC 7501 records, and `AgentActor`, `Resume()` re-attaches every `Lifecycle` to its live `session` (`SID`) and `layout.Tab.ID`, restarting `tailDelegate` from saved `transcript_offset` without losing a byte or changing any ID. If `upgrade()` begins while `awaiting_prompt` is in flight, the server drains active prompt delivery for up to `2 s` before writing `handoff.json`. If delivery is still mid-paste, `Resume()` checks `promptAccepted` and `promptAppearedOnScreen` before retrying so a prompt is never submitted twice.
  - **Crash or restart recovery ([`invariants.md`](invariants.md) #2 and #7):** `journalEntry` in `internal/rex/journal.go` appends `event: "lifecycle"` records to `layout.jsonl`. When a new server restores panes after an unclean stop (`restorePane`), `SID` and `Tab.ID` stay identical, shells restart in `Dir`, `resume.go` offers `--continue` / `--resume <agent_session>`, pre-`ready` lifecycles mark themselves `failed` (`error_code: "server_restarted"`), and `busy`/`idle` lifecycles restore as `idle` (`substatus: "restored"`) with `agent.agent_session` intact for cold resume.

### 7. Gaps table

| Requested behavior | Current method / file | Disposition | What changes |
| --- | --- | --- | --- |
| Idempotent tab/session creation by task `id` | `tab.create` (`internal/rex/layout_apply.go`), `session.new_window` (`internal/rexapi/layout.go`), `doDelegate` (`internal/rex/delegate.go`) | **new** (`gorex.lifecycle.spawn`) | Add `(owner, id)` registry with `spec_hash` conflict check and single-commit multi-pane `Tab` placement. |
| Atomic multi-pane split creation | `Gateway.buildWindow` (`internal/rexapi/layout_spec.go`), `layout.apply` (`internal/rex/layout_apply.go`) | **extend** `Server.createTab` + **reuse** `layout.apply` invariants | Start all leaves in `a.made`, commit the whole `Tab` split tree in one `commitLayout`, and kill `a.made` on commit failure. |
| Deterministic lifecycle state machine | `delegatedRun.status` (`internal/rex/delegate.go`), OSC 7501 (`internal/rex/status.go`) | **new** (`Lifecycle.State`, `gorex.lifecycle_changed`) | Replace ad-hoc 5-string `delegatedRun` state with 8-state machine + `failed` and monotonic `seq`. |
| Event-driven `wait --status` without polling or scraping | `waitCmd` (`internal/cli/run_cmd.go`) | **extend** `gorex wait` | Subscribe to `c.Events()` before `lifecycle.get` and support milestone ordering and fail-fast on `failed`/`closed`. |
| Prompt echo/overlay check + rollback (#1285) | `deliverPromptWith` (`internal/rex/delegate.go`) | **extend** `deliverPromptWith` + **new** rollback | Reuse Escape dismissal and 24-rune echo probes, and add compensating `tab.close`/`pane.close` rollback on pre-`ready` failure while saving `raw_capture`. |
| Warm multi-turn prompt delivery | `doDelegateSend` (`internal/rex/delegate.go`) | **extend** into `gorex.lifecycle.send` | Add turn-number idempotency (`turn`) and `idle → awaiting_prompt → busy → idle` transitions without pre-`ready` rollback. |
| Ownership, TTL, `--keep`, and abandoned pane reap | `AgentActor` (`internal/rex/session.go`), `session.owner` (`internal/rex/journal.go`) | **new** (`gorex.lifecycle.reap` + background sweep) | Add `owner`, `ttl_ms`, `deadline`, and batch reap via `applyBatch`, shielding human `tookOverAt` panes. |
| Move tab across projects and spaces keeping IDs | `gorex.project.move` (`internal/rexapi/projects.go`), `gorex.move_window` (`internal/rexapi/movewindow.go`) | **reuse** underlying ops + **new** `gorex.lifecycle.move` | Wrap `moveToProject` / `updateProject` / `toSpace`, update `Lifecycle.ProjectID`/`Space`, and emit `gorex.lifecycle_changed`. |
| Close tab with `keep_branch` and takeover check | `tab.close` (`internal/rex/layout_apply.go`), `session.close_window` (`internal/rexapi/layout.go`) | **extend** via `gorex.lifecycle.close` | Guard against `tookOverAt` unless `force`, preserve git branch (`keep_branch: true`), and record `closed` tombstone. |
| Interactive client questions during lifecycle | `client_prompt_requested` / `client.reply` (`internal/rexapi/prompts.go`, `ios/GoRex/Rex/Host.swift`) | **reuse** [`MOD-005`](MOD-005-client-prompts.md) | Surface `substatus: "blocked"` on `Lifecycle` while a `MOD-005` or OSC 7501 prompt awaits human reply. |
| Survive `gorex server upgrade` with live sessions | `upgrade` / `Resume` (`internal/rex/upgrade.go`), `layout.jsonl` (`internal/rex/journal.go`) | **extend** `handoff` and `journalEntry` | Persist `Lifecycles` in `handoff.json` and `event: "lifecycle"` in `layout.jsonl`, and resume transcript tailers in place. |
| iOS idempotent agent/tab launch and status | `Host.newWindow`, `Host.apply` (`ios/GoRex/Rex/Host.swift`) | **extend** `Host.swift` | Gate on `gorex.lifecycle`, call `gorex.lifecycle.spawn` with client UUID on retry, and apply `gorex.lifecycle_changed`. |

## Alternatives

- **Compose existing `session.new_window`, `gorex paste`, and `gorex capture` purely in clients:** Rejected. Network drops between client steps leave half-created tabs (#1285), screen scraping from remote clients adds round-trip latency and races with TUI redraws, and every client (CLI, desktop, iOS, coordinators) would re-implement retry, rollback, and reaper logic differently.
- **Put prompt delivery inside `layout.apply` under `applyMu`:** Rejected. `waitTUIReady` and `deliverTurnPrompt` can take up to `20 s` on cold agent startup, and holding `applyMu` would stall every window resize, tab switch, and sidebar update on the host. Single-commit `Tab` placement plus compensating pre-`ready` rollback gives atomic failure semantics without blocking the layout engine.
- **Require OSC 7501 emission from every agent CLI before shipping:** Rejected. Only Claude Code and Pi emit native OSC 7501 today ([`MOD-001`](MOD-001-osc-7501.md)), whereas `codex`, `omp`, `agy`, and `devin` rely on server-side transcript adapters and VT mode checks (`internal/rex/delegate_transcript.go`). Keeping adapter + OSC 7501 synthesis on the server gives clients one uniform `gorex.lifecycle_changed` contract now.

## Security

- Lifecycle methods run over GoRex's existing authenticated transports: local `server.sock` peer credentials, paired `tailcat` / Tailscale links (`internal/rex/remote.go`), and Rex API listeners (`internal/rexapi/`). No listener, port, or credential is added.
- Directory paths in `spawn` and `move` pass through `rex.VolumePath` before any filesystem `stat` so device and pipe paths on Windows and Unix are refused (`internal/rex/projects.go`).
- Agent arguments pass as argv slices through `agentCommandWithArgs` (`internal/rex/agents.go`), never shell-interpolated strings.
- Principal scoping prevents one remote peer from reading `raw_capture`, closing, or reaping lifecycles owned by a different principal unless overridden locally on `server.sock`.

## Migration

### Step-by-step migration of `gorex delegate`

`gorex delegate` (`internal/cli/delegate.go`) becomes a thin CLI caller of the lifecycle protocol without breaking any existing flag or JSON output key:

1. **Phase 1 — Server lifecycle engine behind existing `"delegate"` ops:** Build `internal/rex/lifecycle.go` (`spawn`, `send`, `get`, `list`, `move`, `close`, `reap`, `handoff.Lifecycles`, `layout.jsonl` entries) and rewrite `doDelegate`, `doDelegateSend`, and `doDelegateResult` in `internal/rex/delegate.go` to call the lifecycle engine internally (`id: "del-" + newUUID()` when unset, `wait_until: "ready"` for `--async`, `wait_until: "idle"` for sync). Every current `gorex delegate` call immediately gains `#1285` pre-`ready` rollback and `server upgrade` persistence.
2. **Phase 2 — Expose `gorex.lifecycle.*` and `gorex.lifecycle_changed`:** Register the Rex API methods in `internal/rexapi/lifecycle.go` (feature `"gorex.lifecycle"` version 1) and session-server `"lifecycle.*"` ops (`CapabilityLifecycle = "lifecycle"`). Extend `gorex events` and `gorex wait --status`.
3. **Phase 3 — Switch `internal/cli/delegate.go` to `gorex.lifecycle.*` with fallback:** Map every CLI flag directly onto `gorex.lifecycle.*` when `h.Can(rex.CapabilityLifecycle)` is true, falling back to legacy `c.Delegate*` only when `-S HOST` targets an older server:
   - `--agent`, `--mode`, `--resume` → `agent: {id, mode, resume}`
   - `--dir`, `--name` → `dir`, `name`
   - `--session <SID>` → `gorex.lifecycle.send` (resolving `SID` or lifecycle `id`)
   - `--result <SID>` → `gorex.lifecycle.get` mapped to `delegateOutput` (`host`, `session`, `agent`, `mode`, `status`, `exitCode`, `agentSession`, `result`, `rawCapture`, `error`)
   - `--async` → `spawn` with `wait_until: "ready"` (returning `"status": "running"` only after prompt acceptance, or `"status": "failed"` after rollback)
   - `--keep` → `keep: true` (when `false` in sync mode, CLI or server closes on clean `idle` completion)
   - `--timeout D` and `--cancel-on-timeout` → `deadline` + `cancel_on_deadline` + event-driven wait on `gorex.lifecycle_changed` (removing the `2 s` `DelegateResult` polling ticker in `waitDelegateSubscribed`)
   - Add optional `--id <TASK_ID>`, `--owner <OWNER>`, and `--ttl <D>` flags to `gorex delegate` and `gorex new`, plus `gorex lifecycle <subcommand>`.
4. **Phase 4 — Client adoption (`Host.swift`, desktop, web):** Update Rex Go (`ios/GoRex/Rex/Host.swift`) and the desktop quick launcher to call `gorex.lifecycle.spawn` when `"gorex.lifecycle"` is present, keeping `session.new_window` fallback for older hosts. Retain the server's `"delegate"` wire shim for older CLIs.

### Wire protocol and persistence compatibility (`docs/irreversible.md`)

Adding `gorex.lifecycle.*`, `gorex.lifecycle_changed`, `handoff.Lifecycles`, and `journalEntry` `"lifecycle"` touches the wire protocol and saved files in [`docs/irreversible.md`](irreversible.md):

1. **(Recommended) Additive capability-gated protocol and optional JSON fields:** Gate Rex API methods on welcome feature `"gorex.lifecycle"` (version 1) and session-server ops on `CapabilityLifecycle = "lifecycle"` (`ProtocolVersion = 3`). Write `lifecycles` in `handoff.json` with `omitempty` and `"event": "lifecycle"` lines in `layout.jsonl` (which `readJournal` in `internal/rex/journal.go` already skips when unknown). *Breaks:* nothing in GoRex `0.15` through current `main` or Rex Go `1.1+`.
2. **Mutate existing `session.new_window` and `session_view_changed` schemas to require lifecycle fields:** Rejected. This option breaks standard Rex API clients and older Rex Go builds that validate revision 12–17 schemas.
3. **Store lifecycles inside `layout.Store` (`layout.json`):** Rejected. `layout.json` is rewritten on every focus/resize and cached in `hosts-layout.json` by clients, which would bloat layout sync payloads with `raw_capture` and prompt text.

## Tests

- **State machine and rollback (`internal/rex/lifecycle_test.go`):** Deterministic fake-clock unit tests driving every transition (`pending` → `spawning` → `awaiting_prompt` → `ready` → `busy` → `idle` → `closing` → `closed`), verifying that an undismissable startup overlay (#1285), missing folder, or early exit transitions to `failed`, removes the created tab from `layout.Store`, kills the PTY, sets `rolled_back: true`, and preserves `raw_capture`.
- **Idempotency and concurrency (`internal/rex/lifecycle_test.go`):** Concurrent `spawn` calls with the same `(owner, id)` spawn one PTY and one `Tab`, repeating after `closed`/`failed` returns the tombstone, and mismatched `spec_hash` returns `idempotency_conflict`.
- **Rex API contract and events (`internal/rexapi/lifecycle_test.go`):** End-to-end `/api/control` tests for `gorex.lifecycle.spawn/send/get/list/move/close/reap` and ordered `gorex.lifecycle_changed` delivery, plus `gorex wait --status ready|idle` race-free wakeup and fail-fast on `failed`.
- **Ownership, takeover shield, and reap (`internal/rex/lifecycle_test.go`):** Verify `reap` closes expired `AQARA-*` tabs in one batch commit, skips tabs with `tookOverAt` set ([`DSK-016`](DSK-016-agent-pane-highlight.md)), and enforces principal isolation across remote peers.
- **Invariants (`docs/invariants.md`):**
  - *Invariant 1 (a window comes back on its sessions):* `internal/rex/upgrade_test.go` verifies `handoff.Lifecycles` preserves `id`, `tab_id`, `pane_ids`, `state`, `agent_session`, and transcript offset across `Server.upgrade` / `Resume`.
  - *Invariant 2 (a crash loses no session) & Invariant 7 (resume offers the program that ran):* `internal/rex/journal_test.go` verifies `layout.jsonl` `"lifecycle"` entries reconcile pre-`ready` tasks to `failed` and `busy`/`idle` tasks to `idle` (`restored`) with `--resume` intact.
  - *Invariant 6 (a pane ends only when its session ends) & Invariant 8 (workspaces, tabs and layouts are saved):* verify pre-`ready` rollback unlinks only lifecycle-created leaves when a tab was split by hand, and `move` preserves running shells across projects.

## Phases

1. **Server lifecycle engine & `#1285` rollback:** `internal/rex/lifecycle.go`, `handoff.Lifecycles`, `layout.jsonl` persistence, and `doDelegate*` rewired onto it.
2. **Rex API & CLI observation:** `internal/rexapi/lifecycle.go` (`gorex.lifecycle.*`, `gorex.lifecycle_changed`, `/llms.txt` and `help.all` schemas), `gorex lifecycle` subcommands, and event-driven `gorex wait --status`.
3. **CLI `delegate` migration & coordinator reaper:** `internal/cli/delegate.go` migrated to `gorex.lifecycle.*` with `--id`/`--owner`/`--ttl` flags, background TTL reaper, and `keep_branch` worktree close checks.
4. **Rex Go & desktop integration:** `ios/GoRex/Rex/Host.swift` and desktop launcher migrated to `gorex.lifecycle.spawn` and `gorex.lifecycle_changed`.

## Open questions

1. **Design doc category code for `tools/verify`:** `tools/verify/designdocs.go` enforces 2–4 letter category codes listed in [`DOC-001`](DOC-001-design-docs.md) (`[A-Z]{2,4}`), whereas this RFC was requested at `docs/LIFECYCLE-001-lifecycle.md`. Before merging to `main`, should we rename this file to `docs/MOD-017-lifecycle.md` under existing category `MOD` (recommended), or add a 4-letter `LIFE` category to `DOC-001`? *Decider: user.*
2. **Tombstone retention window for idempotency:** How long should `closed` and `failed` lifecycle records remain addressable by `(owner, id)` before eviction so late retries see the tombstone rather than creating a new tab — 24 hours capped at 1,000 tombstones per host (recommended), or until server restart? *Decider: user.*
3. **Default idle TTL for `--async` spawns without `--keep`:** When an async caller disconnects without `keep: true` and without setting `ttl_ms`, should the tab stay in `idle` until explicit `gorex.lifecycle.reap` (recommended, avoiding surprise tab loss), or auto-reap after a default such as `30m`? *Decider: user.*
4. **Multi-pane state aggregation:** When `spawn` creates a split tab with multiple panes (for example, primary agent pane plus a log/server shell pane), should lifecycle `busy`/`idle` track only the `primary` pane while rollback and `close` manage all panes together (recommended), or require every pane in the tab to be `idle`? *Decider: user.*
5. **Optional worktree directory removal on `close`:** Should `gorex.lifecycle.close` never touch the filesystem (`keep_branch: true` only records metadata, recommended for v1), or also accept `remove_worktree: true` to run `git worktree remove` when `git status --porcelain` is clean? *Decider: user.*
