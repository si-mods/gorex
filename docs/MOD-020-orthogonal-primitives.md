---
name: MOD-020
description: "Four orthogonal primitives for atomic tab creation, delegate rollback, event-driven wait, and session labels. Use when changing tab.create, delegate prompt delivery, gorex wait, or session metadata."
metadata:
  created: "2026-11-29"
  updated: "2026-11-30"
---

# MOD-020: Orthogonal session and tab primitives

Status: proposal.

This doc defines four independent, composable primitives on the existing GoRex session and layout model. They replace the reverted unified lifecycle stack (`#1317`) and extend [`MOD-001`](MOD-001-osc-7501.md), [`MOD-002`](MOD-002-projects.md), [`MOD-016`](MOD-016-peer-delegation.md), and [`DSK-016`](DSK-016-agent-pane-highlight.md).

## Problem

Four concrete gaps in the existing session, layout, event, and delegation primitives force callers into fragile workarounds:

- **Non-atomic multi-pane tabs and duplicate retries**: `Gateway.buildWindow` (`internal/rexapi/layout_spec.go`) runs `tab.create`, `pane.rename`, and `pane.split` as separate commands, exposing half-built tabs and opening duplicate tabs on network retry.
- **Orphan tabs on failed `delegate` startup (#1285)**: `Server.doDelegate` (`internal/rex/delegate.go`) commits a tab with `createDelegatedTab`, then runs `waitTUIReady` and `deliverTurnPrompt`; if prompt delivery fails, the unused tab stays open in the sidebar.
- **Polling in `gorex wait`**: `waitCmd` (`internal/cli/run_cmd.go`) polls `c.List()` every `100 ms` for `--exit`, `--idle`, and `--status`, even though `waitTakeoverCmd` already uses subscribe-before-list.
- **No session tags for external schedulers**: `session` (`internal/rex/session.go`) has no key-value labels, so parallel agent callers cannot select their own sessions in `gorex ls` or compose cleanup via shell pipes.

## Goal

- Commit a multi-pane tab in one `layout.Store` revision and deduplicate short-window retries with an optional idempotency key.
- Close any tab that `Server.doDelegate` created when initial prompt delivery fails, while returning the error and captured screen tail.
- Drive `gorex wait` (`--exit`, `--idle`, `--status`, `--takeover`) from server events with zero polling.
- Attach bounded key-value labels to sessions, preserve them across `gorex server upgrade` and crash recovery, and filter by label in `gorex ls`.

## Non-goals

- **No unified `Lifecycle` object or state machine**: add no `gorex.lifecycle.*` API, `gorex.lifecycle_changed` stream, or `gorex lifecycle` subcommand.
- **No server-side scheduler, TTL reaper, or tombstone registry**: deadlines, idle timeouts, and batch sweeps stay in the caller or external scripts.
- **No git branch or worktree management in the session server**: worktree creation, retention, and pruning belong to the caller.

## Design

```text
CLI / Rex API caller
  ├── tab.create (Tree + IdempotencyKey) ─► Server.idempotency (5m LRU, 256 cap) ─► one Server.change commit
  ├── delegate (new tab)                 ─► waitTUIReady / deliverTurnPrompt fail ─► capture tail + tab.close
  ├── gorex wait (--exit/--idle/--status)─► c.Subscribe() before c.List()         ─► wake on sessions/takeover
  └── --label KEY=VALUE / gorex label    ─► session.Labels (≤16 pairs)            ─► handoff.json + layout.jsonl
```

### Commit multi-pane tabs atomically with a 5-minute idempotency LRU

- A client sends a split `Tree` and optional `--idempotency-key` (`idempotency_key` in Rex API) to `tab.create` or `session.new_window`.
- `Server.apply` checks an in-memory map `Server.idempotency` keyed by `(peer, key)` (5-minute TTL, 256-entry LRU cap per host) before starting any PTY.
- On a hit whose tab still exists in `layout.Store`, the server returns the recorded `TabID` and `SIDs` without opening a second tab.
- On a miss with `Tree` set, the server starts every leaf pane into `a.made` and inserts the full split tree inside one `Server.change` commit; `Gateway.buildWindow` sends one `tab.create` with `Tree` instead of chained `pane.split` calls.

### Close the tab in `Server.doDelegate` when initial prompt delivery fails

- When `waitTUIReady` or `deliverTurnPrompt` fails on a tab that `doDelegate` just created, capture `sessionPlainText(ss)` first for diagnostics.
- Call `s.apply(LayoutCommand{Op: "tab.close", Tab: tabID})` and return the error with the captured screen tail so no empty tab lingers in the sidebar.
- Keep existing `#1285` overlay dismissal and echo verification in `deliverPromptWith` unchanged.
- Once initial prompt delivery succeeds, never auto-close the tab on later turn or process errors.

### Drive `gorex wait` from server events with subscribe-before-list

- When `--contains` is empty, `waitCmd` calls `c.Subscribe()` before the initial `c.List()` so no transition between list and subscribe is missed.
- `waitCmd` blocks in `select` on `c.Events()` and the `--timeout` timer, re-checking `c.List()` on each `"sessions"` or `"takeover"` event until the predicate matches or the session disappears.
- Keep `100 ms` polling only when `--contains` is set (screen text matching has no event stream).

### Attach bounded key-value labels to sessions for external composition

- Add `Labels map[string]string` (`json:"labels,omitempty"`) to `session`, capped at 16 pairs, 64-byte keys, 256-byte values, printable UTF-8.
- Support repeatable `--label KEY=VALUE` on `new`, `tab new`, `split`, `delegate`, and `ls` (AND filter semantics), plus `gorex label -s SID KEY=VALUE` (empty value deletes the key) over `"session.label"` notifying `"sessions"` subscribers.
- Persist `Labels` in `handoff.json` across `gorex server upgrade` and in `layout.jsonl` across crash recovery.
- Callers compose sweeping, takeover checks, and TTL policy with standard Unix tools:

```sh
gorex ls --label owner=ci --json \
  | jq -r '.[] | select(.idle and (.agentActor.tookOverAt == null)) | .id' \
  | xargs -r -n1 gorex close -s
```

### Code

- `internal/rex/layout_apply.go`, `internal/rex/proto.go`, `internal/rexapi/layout_spec.go`, `internal/rexapi/layout.go`: `LayoutCommand.Tree`, `IdempotencyKey`, `Server.idempotency`, single-revision `tab.create`, and `Gateway.buildWindow`.
- `internal/rex/delegate.go`: screen-tail capture and `tab.close` rollback in `Server.doDelegate`.
- `internal/cli/run_cmd.go`: subscribe-before-list event loop in `waitCmd`.
- `internal/rex/session.go`, `internal/rex/server_ops.go`, `internal/rex/upgrade.go`, `internal/rex/journal.go`, `internal/cli/commands.go`: `Labels` on `session`/`SessionInfo`/`CreateOptions`/`LayoutCommand`/`DelegateOptions`/`sessionState`/`journalSession`, `"session.label"`, and CLI `--label` / `gorex label`.

## Failure modes

- **Commit failure during multi-pane `tab.create`**: `a.made` kills every PTY started for the failed command so no orphan processes or half-built tabs remain.
- **Expired or evicted idempotency key (or closed tab)**: after 5 minutes, LRU eviction past 256 entries, or manual tab close, a repeat call creates a fresh tab rather than reviving dead state.
- **Delegate failure after prompt delivery**: tab stays open so the user can inspect output; rollback applies only to startup delivery failures on newly created tabs.
- **Target session closes while `gorex wait` is blocked**: `"sessions"` event wakes `waitCmd` immediately and returns an exit/gone result instead of hanging until `--timeout`.
- **Invalid or oversized labels**: server rejects >16 pairs, keys >64 B, values >256 B, or non-printable UTF-8 at validation time before mutating state or writing `layout.jsonl`.

## Alternatives

- **Four orthogonal primitives on existing commands**: chosen, because each solves one concrete gap with minimal code and composes through Unix pipes.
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
- **Delegate rollback (`internal/rex/delegate_test.go`)**: verify undismissable startup overlay or failed prompt echo closes the created tab, leaves zero orphan panes in `layout.Store`, and returns the captured tail.
- **Event-driven `wait` (`internal/cli/run_cmd_test.go`)**: verify `--exit`, `--idle`, and `--status` wake from events without `100 ms` polling and fail fast on external close.
- **Labels & invariants (`internal/rex/upgrade_test.go`, `internal/rex/journal_test.go`, `internal/cli/commands_test.go`)**: verify `--label` creation, `ls --label` AND filtering, and survival across `gorex server upgrade` (`docs/invariants.md` #1) and crash recovery (`docs/invariants.md` #2).

## Phases

Each phase ships independently in its own small PR:

1. **Delegate startup rollback (`internal/rex/delegate.go`)**: close newly created tab on failed initial prompt delivery.
2. **Event-driven `gorex wait` (`internal/cli/run_cmd.go`)**: replace `100 ms` polling with subscribe-before-list for `--exit`, `--idle`, and `--status`.
3. **Atomic multi-pane `tab.create` & idempotency (`internal/rex/layout_apply.go`, `internal/rexapi/layout_spec.go`)**: commit `Tree` in one revision with 5-minute `(peer, key)` LRU.
4. **Session labels (`internal/rex`, `internal/cli`)**: add `Labels`, `--label` / `gorex label`, and `handoff`/`journal` persistence.

## Open questions

1. **Idempotency key window**: Is a 5-minute in-memory LRU (256 entries per host, recommended) sufficient, or should it persist across `gorex server upgrade`? *Decider: user.*
2. **Human-takeover guard on `gorex close`**: Should `gorex close` stay unconditional and let callers filter `tookOverAt == null` via `gorex ls --json` (recommended), or add `--skip-taken-over`? *Decider: user.*
3. **Rex API exposure for labels**: Should Phase 4 keep `Labels` on the GoRex session server and CLI first (recommended), or also expose `labels` on Rex API `session.new_window` and `session.view` in the same PR? *Decider: user.*
