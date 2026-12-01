---
name: MOD-020
description: "Unified agent delegation over four orthogonal session/tab primitives and a thin four-method AgentAdapter. Use when changing tab.create, delegate, gorex wait, session labels, or human-to-agent pane handoff."
metadata:
  created: "2026-11-29"
  updated: "2026-11-30"
---

# MOD-020: Unified agent delegation over orthogonal primitives

Status: built (#1350, #1351, #1353, #1355, #1356).

This doc unifies delegating work to another coding agent on top of four small, orthogonal session and layout primitives plus a thin `AgentAdapter` interface. It replaces the reverted unified lifecycle stack (`#1317`) and extends [`MOD-001`](MOD-001-osc-7501.md), [`MOD-002`](MOD-002-projects.md), [`MOD-010`](MOD-010-agent-launchers.md), [`MOD-016`](MOD-016-peer-delegation.md), and [`DSK-016`](DSK-016-agent-pane-highlight.md).

## Problem

Delegating a task to another agent is currently split across three incompatible paths (`gorex delegate`, raw `new`/`send`/`wait`/`capture`, and vendor-locked subagents), driven by five concrete gaps:

- **Monolithic `delegate.go` mixes session plumbing with CLI quirks**: `internal/rex/delegate.go` (~1,380 lines) bundles tab creation, TUI readiness heuristics, popup dismissal, transcript polling, and cleanup into one RPC, so every new agent CLI adds fragile scraping code.
- **Delegated panes and human-opened agent panes are separate worlds**: a caller cannot use `gorex delegate --session <SID>` to send a follow-up turn to a pane the user opened via `+ Claude`, nor does automation cleanly yield when a human takes over the keyboard.
- **Multi-pane tab creation is non-atomic and unsafe to retry**: `Gateway.buildWindow` (`internal/rexapi/layout_spec.go`) chains `tab.create`, `pane.rename`, and `pane.split`, exposing half-built tabs and duplicating tabs on network retry.
- **Failed `delegate` startup leaves orphan tabs (#1285)**: `Server.doDelegate` commits a tab before `waitTUIReady` and `deliverTurnPrompt`, leaving an unused tab in the sidebar when prompt delivery fails.
- **Polling `gorex wait` and untagged sessions block external composition**: `waitCmd` (`internal/cli/run_cmd.go`) polls `c.List()` every `100 ms` instead of subscribing to events, and `session` (`internal/rex/session.go`) has no key-value labels for `gorex ls` filtering or shell-pipe cleanup.

## Goal

- Unify local, remote (`-S HOST`), sync, async, multi-turn, and parallel/swarm delegation behind one two-layer model: four generic session/layout primitives plus a four-method `AgentAdapter`.
- Make every agent pane (human-opened or delegated) a standard `session` with uniform metadata (`agent`, `agentSession`, `status`, `tookOverAt`, `labels`) and human-first takeover yielding.
- Commit multi-pane tabs in one `layout.Store` revision with 5-minute retry deduplication, and close newly created `delegate` tabs automatically when initial prompt delivery fails.
- Drive `gorex wait` (`--exit`, `--idle`, `--status`, `--takeover`) from server events with zero polling, and persist bounded session labels across `gorex server upgrade` and crash recovery.

## Non-goals

- **No unified `Lifecycle` object or state machine**: add no `gorex.lifecycle.*` API, `gorex.lifecycle_changed` stream, or `gorex lifecycle` subcommand.
- **No server-side scheduler, TTL reaper, or tombstone registry**: deadlines, idle sweeps, retries, and swarm coordination live in the caller or shell scripts.
- **No git branch or worktree management in the session server**: workspace sync stays in the caller (`git push`, `git worktree`, or `gorex teleport`).

## Design

```text
Caller / Policy Plane (human, main agent, script, swarm: worktrees, fan-out, TTL sweeps)
        │  gorex [-S HOST] delegate  (thin composition, not a parallel stack)
        ▼
┌─────────────────────────────────────┬──────────────────────────────────────┐
│ Generic Execution Primitives        │ Thin AgentAdapter (per CLI)          │
│ • tab.create (atomic + 5m LRU key)  │ • Launch(dir, mode, resumeID)        │
│ • delegate startup tab.close        │ • Deliver(session, prompt)           │
│ • wait (subscribe-before-list)      │ • Status(OSC 7501 / hooks)           │
│ • session.Labels (≤16 pairs)        │ • ReadResult(transcript | capture)   │
└─────────────────────────────────────┴──────────────────────────────────────┘
        │  Location-transparent transport: local socket / Tailscale / tailcat
        ▼
GoRex Session Server (visible PTYs, layout.Store, human takeover priority)
```

### Keep GoRex as the execution plane and unify sync, async, multi-turn, and swarm

- Every delegated run reduces to four irreducible facts: a visible `Session`, a `Turn` (prompt), five observable states (`running`, `idle`/`done`, `blocked`, `exited`, `taken_over`), and a `Result` (`host`, `session`, `agentSession`, text).
- `gorex [-S HOST] delegate` is a thin composition of the generic primitives rather than a parallel server stack: **sync** = `Start/Reuse -> Deliver -> Wait -> ReadResult -> Close (unless --keep)`; **async** = `Start/Reuse -> Deliver -> return handle`; **warm/cold multi-turn** = reuse `--session` or `--resume`; **swarm** = fan out `--async --label batch=X` and collect via `wait` and `ls --label`.
- Both human-opened panes (`+ Claude`, `gorex tab new`) and delegated panes share the same `session` struct and metadata (`agent`, `agentSession`, `status`, `tookOverAt`, `labels`), so `delegate --session <SID>` works on any live agent pane.
- Human input always wins: if `tookOverAt != null` while a delegated turn is waiting, `delegate` stops waiting and returns `status: "taken_over"` instead of fighting the user for keyboard control.

### Isolate CLI quirks behind a four-method `AgentAdapter`

- Replace ad-hoc per-agent branches in `internal/rex/delegate.go` with one small `AgentAdapter` interface implemented per CLI (`claude`, `codex`, `agy`, `omp`, `devin`):
  - `Launch(dir, mode, resumeID) (cmd, env, error)`: reuses `MOD-010` launchers and permission-mode flags (`full`, `read-only`, `yolo`).
  - `Deliver(ss, prompt) error`: delivers one turn, preferring native non-TUI/IPC entrypoints when available and falling back to ready-wait + overlay dismissal + paste/echo ack (`#1285`).
  - `Status(ss) TurnState`: reads `MOD-001` OSC 7501 / hook status (`running`, `idle`, `blocked`, `done`, `error`) instead of custom per-agent polling loops.
  - `ReadResult(ss) (result, agentSession, rawCapture)`: extracts the last assistant message from off-band transcripts when supported, falling back to plain `capture` text.

### Commit multi-pane tabs atomically with a 5-minute idempotency LRU

- A client sends a split `Tree` and optional `--idempotency-key` (`idempotency_key` in Rex API) to `tab.create` or `session.new_window`.
- `Server.apply` checks an in-memory map `Server.idempotency` keyed by `(peer, key)` (5-minute TTL, 256-entry LRU cap per host) before starting any PTY.
- On a hit whose tab still exists in `layout.Store`, the server returns the recorded `TabID` and `SIDs` without opening a duplicate tab.
- On a miss with `Tree` set, the server starts every leaf pane into `a.made` and inserts the full split tree inside one `Server.change` commit; `Gateway.buildWindow` sends one `tab.create` with `Tree` instead of chained `pane.split` calls.

### Accept Rex revision 26's `idempotency_key` on every create method

- `session.create`, `session.new_window`, `session.new_split` and `session.new_block` take an optional `idempotency_key` of up to 128 bytes; `session.new_layer` is `not_supported`, so no key applies there.
- The gateway keeps a successful call's result as JSON in an in-memory cache for five minutes (256-entry LRU), keyed by `(principal, method, key)`. The principal drops its per-connection details (pid, address, display), and all anonymous callers share one scope, so a retry from another connection of the same person finds its key.
- A retry returns the remembered response without calling the handler; a concurrent repeat waits for the running call's result; a failed call is not remembered and runs again. Replay is the first call's response even if what it created has since closed.
- The layer is above the layout server, unlike `tab.create`'s `IdempotencyKey`, because Rex's promise is about the API response, not about whether the tab still exists. The field is ignored on every other method. `welcome.limits.max_idempotency_key_bytes` publishes the cap.
- GoRex stays at revision 19: Rex clients gate the field on revision 26, so nothing changes for them until revisions 20–25 are ported and the revision moves.

### Close newly created `delegate` tabs on failed startup prompt delivery

- When `waitTUIReady` or `Deliver` fails on a tab that `Server.doDelegate` just created, capture `sessionPlainText(ss)` first for diagnostics.
- Call `s.apply(LayoutCommand{Op: "tab.close", Tab: tabID})` and return the error with the captured tail so no empty tab lingers in the sidebar.
- Once initial prompt delivery succeeds (or when targeting an existing `--session`), never auto-close the tab on later turn errors.

### Drive `gorex wait` from server events with subscribe-before-list

- When `--contains` is empty, `waitCmd` calls `c.Subscribe()` before the initial `c.List()` so no state transition between list and subscribe is missed.
- `waitCmd` blocks in `select` on `c.Events()` and `--timeout`, re-checking `c.List()` on each `"sessions"` or `"takeover"` event until the predicate matches or the session disappears.
- Keep `100 ms` polling only when `--contains` is set, because screen-text matching has no event stream.

### Attach bounded key-value labels to sessions for external composition

- Add `Labels map[string]string` (`json:"labels,omitempty"`) to `session`, capped at 16 pairs, 64-byte keys, 256-byte values, printable UTF-8.
- Support repeatable `--label KEY=VALUE` on `new`, `tab new`, `split`, `delegate`, and `ls` (AND filter semantics), plus `gorex label -s SID KEY=VALUE` (empty value deletes the key) over `"session.label"` notifying `"sessions"` subscribers.
- Persist `Labels` in `handoff.json` across `gorex server upgrade` and in `layout.jsonl` across crash recovery so callers compose sweeping and TTL policies with standard Unix pipes:

```sh
gorex ls --label owner=ci --json \
  | jq -r '.[] | select(.idle and (.agentActor.tookOverAt == null)) | .id' \
  | xargs -r -n1 gorex close -s
```

### Code

- `internal/rex/layout_apply.go`, `internal/rex/proto.go`, `internal/rexapi/layout_spec.go`, `internal/rexapi/layout.go`: `LayoutCommand.Tree`, `IdempotencyKey`, `Server.idempotency`, single-revision `tab.create`, and `Gateway.buildWindow`.
- `internal/rex/delegate.go`, `internal/rex/agent_adapter.go`: `AgentAdapter` interface, per-CLI adapters, startup `tab.close` rollback, `taken_over` yield, and targeting any live agent `session`.
- `internal/cli/run_cmd.go`: subscribe-before-list event loop in `waitCmd`.
- `internal/rex/session.go`, `internal/rex/server_ops.go`, `internal/rex/upgrade.go`, `internal/rex/journal.go`, `internal/cli/commands.go`: `Labels` on `session`/`SessionInfo`/`CreateOptions`/`LayoutCommand`/`DelegateOptions`/`sessionState`/`journalSession`, `"session.label"`, and CLI `--label` / `gorex label`.

## Failure modes

- **Commit failure during multi-pane `tab.create`**: `a.made` kills every PTY started for the failed command so no orphan processes or half-built tabs remain.
- **Expired or evicted idempotency key (or closed tab)**: after 5 minutes, LRU eviction past 256 entries, or manual tab close, a repeat call creates a fresh tab instead of reviving dead state.
- **Delegate failure after prompt delivery or on existing `--session`**: tab stays open for human inspection; rollback runs only on startup delivery failure of a newly created tab.
- **Human takes over during a delegated turn**: `tookOverAt` fires a `"takeover"` event, `delegate` returns `status: "taken_over"`, and automation stops sending input.
- **Target session closes while `gorex wait` is blocked**: `"sessions"` event wakes `waitCmd` immediately and returns an exit/gone result instead of hanging until `--timeout`.
- **Missing off-band transcript or invalid labels**: `ReadResult` falls back cleanly to plain `capture` text; labels exceeding 16 pairs, 64 B keys, 256 B values, or non-printable UTF-8 fail validation before mutating state.

## Alternatives

- **Generic primitives + thin `AgentAdapter`**: chosen, because it unifies human-opened and delegated panes while shrinking `delegate.go` instead of building a parallel orchestration stack.
- **In-memory 5-minute idempotency LRU**: chosen, because it covers mobile disconnects and script retries without disk tombstones or `spec_hash` conflict semantics.
- **Unified lifecycle protocol (`MOD-017`)**: rejected and reverted in `#1317`, because it bundled layout transactions, scheduling, TTL reaping, tombstones, and worktree policy into a 7,300-line parallel stack.
- **Client-side `pane.split` loops and rollback**: rejected, because a mid-loop disconnect leaks a half-built tab and broadcasts intermediate layouts to desktop and iOS clients.

## Security

- Idempotency keys are scoped by authenticated `peer` on `Server` (`""` for local `server.sock`), isolating remote peers from colliding with or reading each other's results.
- Label caps (16 pairs, 64 B key, 256 B value, printable UTF-8) prevent memory and `layout.jsonl` bloat.
- Adds no new listener, transport, or credential.

## Migration

- All new JSON fields (`Tree`, `IdempotencyKey`, `Labels`) use `omitempty` and default cleanly when absent.
- Older servers ignore unknown fields or report missing capabilities; CLI `--label` degrades cleanly when unsupported.
- `gorex server upgrade` from an older build restores sessions with empty `Labels`; downgrading ignores unknown `labels` in `handoff.json` and `layout.jsonl`.

## Tests

- **Atomic tab & idempotency (`internal/rex/layout_apply_test.go`, `internal/rexapi/layout_test.go`)**: verify single-revision multi-pane `tab.create`, `a.made` PTY cleanup on commit failure, same-`(peer, key)` deduplication, and cross-peer isolation.
- **Delegate rollback, adapter & takeover (`internal/rex/delegate_test.go`)**: verify startup overlay/echo failure closes newly created tabs with captured tail, `AgentAdapter` falls back to `capture`, human-opened agent panes accept `--session`, and human keystrokes return `taken_over`.
- **Event-driven `wait` (`internal/cli/run_cmd_test.go`)**: verify `--exit`, `--idle`, and `--status` wake from events without `100 ms` polling and fail fast on external close.
- **Labels & invariants (`internal/rex/upgrade_test.go`, `internal/rex/journal_test.go`, `internal/cli/commands_test.go`)**: verify `--label` creation, `ls --label` AND filtering, and survival across `gorex server upgrade` (`docs/invariants.md` #1) and crash recovery (`docs/invariants.md` #2).

## Phases

Each phase is independent and ships in its own small PR:

1. **Delegate startup rollback (`internal/rex/delegate.go`)**: close newly created tab on failed initial prompt delivery (#1350).
2. **Event-driven `gorex wait` (`internal/cli/run_cmd.go`)**: replace `100 ms` polling with subscribe-before-list for `--exit`, `--idle`, and `--status` (#1351).
3. **Atomic multi-pane `tab.create` & idempotency (`internal/rex/layout_apply.go`, `internal/rexapi/layout_spec.go`)**: commit `Tree` in one revision with 5-minute `(peer, key)` LRU (#1353).
4. **Session labels (`internal/rex`, `internal/cli`)**: add `Labels`, `--label` / `gorex label`, and `handoff`/`journal` persistence (#1355).
5. **Thin `AgentAdapter` & human-pane unification (`internal/rex/delegate.go`, `internal/rex/agent_adapter.go`)**: extract the 4-method `AgentAdapter`, allow `delegate --session` on human-opened agent panes, and yield with `status: "taken_over"` on human takeover (#1356).

## Decisions

1. **Idempotency key window**: 5-minute in-memory LRU (256 entries per host); no persistence across `gorex server upgrade`.
2. **Human-takeover guard on `gorex close`**: keep `gorex close` unconditional; callers filter `tookOverAt == null` via `gorex ls --json`.
3. **Rex API exposure for labels**: keep `Labels` on the GoRex session server and CLI in Phase 4; defer Rex API exposure to a follow-up if needed.
4. **Targeting human-opened panes in Phase 5**: detect the running agent automatically from `session.agent` / OSC 7501 when `--agent` is omitted.
5. **Rex's revision 26 `idempotency_key` at revision 19**: implement it now on every create method, but keep the advertised revision at 19 because revisions 20–25 are not ported; Rex clients gate the field on 26, so nothing changes for them until the revision moves.
