---
name: MOD-020
description: "Four orthogonal primitives for atomic tab creation, delegate rollback, event-driven wait, and session labels. Use when changing tab.create, delegate prompt delivery, gorex wait, or session metadata."
metadata:
  created: "2026-11-29"
  updated: "2026-11-29"
---

# MOD-020: Orthogonal session and tab primitives

Status: proposal.

This doc defines four small, orthogonal primitives on the existing GoRex session and layout model. They replace the reverted unified lifecycle stack (`#1317`) and extend [`MOD-001`](MOD-001-osc-7501.md), [`MOD-002`](MOD-002-projects.md), [`MOD-016`](MOD-016-peer-delegation.md), and [`DSK-016`](DSK-016-agent-pane-highlight.md).

## Problem

GoRex already has clean session, layout, event, and delegation primitives, but four concrete gaps force callers into fragile workarounds:

- **Multi-pane tab creation is not atomic, and retries open duplicate tabs.** `Gateway.buildWindow` (`internal/rexapi/layout_spec.go`) runs `tab.create`, `pane.rename`, and `pane.split` as separate layout commands. Connected clients see half-built tabs, and a retry after a network drop opens a second tab.
- **Failed prompt delivery leaves an orphan tab (#1285).** `Server.doDelegate` (`internal/rex/delegate.go`) commits a tab with `createDelegatedTab`, then runs `waitTUIReady` and `deliverTurnPrompt`. If prompt delivery fails, `doDelegate` returns an error and leaves the unused tab open in the sidebar.
- **`gorex wait` polls every 100 ms.** `waitCmd` (`internal/cli/run_cmd.go`) calls `c.List()` in a `100 ms` loop for `--exit`, `--idle`, and `--status`, even though `waitTakeoverCmd` in the same file already subscribes to server events before reading initial state.
- **External schedulers cannot tag or filter sessions cleanly.** `session` (`internal/rex/session.go`) has no general key-value labels. Callers that run parallel agent tasks cannot select their own sessions with `gorex ls` or compose cleanup with standard shell pipelines.

## Goal

- Commit a whole multi-pane tab in one `layout.Store` revision and deduplicate short-window network retries with an optional idempotency key.
- Close the tab that `Server.doDelegate` created whenever initial prompt delivery fails, while returning the failure reason and screen tail.
- Drive `gorex wait` for `--exit`, `--idle`, `--status`, and `--takeover` from the existing event stream with zero polling.
- Attach bounded key-value labels to sessions, preserve them across `gorex server upgrade`, and filter by label in `gorex ls`.

## Non-goals

- **No unified `Lifecycle` object or state machine.** GoRex does not add a parallel `gorex.lifecycle.*` API, `gorex.lifecycle_changed` stream, or `gorex lifecycle` subcommand.
- **No server-side job scheduler, TTL reaper, or tombstone registry.** Task deadlines, idle timeouts, and batch sweeps stay in the caller or an external script.
- **No git branch or worktree management in the session server.** Worktree creation, retention, and pruning belong to the caller, not the terminal daemon.

## Design

### Behavior

Each primitive solves one problem and composes with the others through existing commands and Unix pipes.

1. **Atomic tab creation with retry safety:** A client sends a split tree and an optional `--idempotency-key` (or `idempotency_key` in Rex API) to `tab.create` or `session.new_window`. The server starts all panes and commits the full tree in one layout update. If the same client repeats the request within the deduplication window after a disconnect, the server returns the existing tab and session IDs instead of opening a second tab.
2. **Clean rollback on failed `delegate` startup:** When `gorex delegate` creates a new tab and prompt delivery fails (for example, an undismissable startup overlay), the server captures the screen tail for diagnostics, closes the tab it just created, and returns the error. No empty tab remains in the project sidebar.
3. **Zero-polling `gorex wait`:** A caller runs `gorex wait -s SID --idle`, `--exit`, `--status blocked`, or `--takeover`. The CLI subscribes to server events first, reads the current session state once, and wakes immediately when the matching transition arrives or fails fast if the session disappears.
4. **Composable session labels:** A caller tags sessions at creation time (`gorex new --label owner=ci --label task=42`, `gorex tab new`, `gorex split`, `gorex delegate`) or later (`gorex label -s SID owner=ci`). Callers then compose any workflow with standard tools:

```sh
# Find idle CI sessions that no human took over, and close them.
gorex ls --label owner=ci --json \
  | jq -r '.[] | select(.idle and (.agentActor.tookOverAt == null)) | .id' \
  | xargs -r -n1 gorex close -s
```

### Model

| Primitive | Existing surface extended | New state | Failure and lifetime rules |
| --- | --- | --- | --- |
| Atomic tab + idempotency | `LayoutCommand` (`tab.create`), `session.new_window` | In-memory LRU map `(peer, key) -> {tabID, sids, at}` with 5-minute TTL | All panes start before `commitLayout`. On commit failure, `a.made` ends every started PTY. Expired keys drop from memory with no disk persistence. |
| Delegate startup cleanup | `Server.doDelegate` | None | Cleanup runs only when `doDelegate` created the tab and initial prompt delivery fails. Once prompt delivery succeeds, the tab stays open on later errors. |
| Event-driven `wait` | `waitCmd`, `Server.subscribe` | None | Subscribe before `c.List()`. Re-evaluate on `sessions` or `takeover` events. Keep `100 ms` polling only when `--contains` is set. |
| Session labels | `session`, `SessionInfo`, `gorex ls`, `handoff`, `layout.jsonl` | `Labels map[string]string` on `session` (max 16 pairs, key <= 64 B, value <= 256 B) | Survives `gorex server upgrade` via `handoff.json` and crash recovery via `layout.jsonl`. Empty key deletes a label on update. |

### Code

1. **Atomic tab creation and idempotency (`internal/rex/layout_apply.go`, `internal/rex/proto.go`, `internal/rexapi/layout_spec.go`, `internal/rexapi/layout.go`):**
   - Extend `LayoutCommand` with optional `Tree *LayoutSpec` and `IdempotencyKey string`.
   - In `Server.apply`, check an in-memory map `Server.idempotency` keyed by `(peer, key)` before starting PTYs. Return the recorded `TabID` and `SIDs` if an entry is still within 5 minutes and its tab still exists in `layout.Store`.
   - When `Tree` is set on `tab.create`, start every leaf pane into `a.made` and insert the full split tree inside one `Server.change` commit. Update `Gateway.buildWindow` to send one `tab.create` with `Tree` instead of a chain of `pane.split` calls.
2. **Delegate startup rollback (`internal/rex/delegate.go`):**
   - In `Server.doDelegate`, capture `sessionPlainText(ss)` before closing the tab whenever `waitTUIReady` or `deliverTurnPrompt` returns an error on a newly created tab.
   - Call `s.apply(LayoutCommand{Op: "tab.close", Tab: tabID})` and return the error with the captured tail. Keep the existing `#1285` overlay dismissal and echo verification in `deliverPromptWith` unchanged.
3. **Event-driven `gorex wait` (`internal/cli/run_cmd.go`):**
   - Call `c.Subscribe()` before the first `c.List()` when `--contains` is empty.
   - Block on `select` over `c.Events()` and the `--timeout` timer. Re-check `c.List()` on each `"sessions"` or `"takeover"` event until the requested predicate holds or the target session disappears.
4. **Session labels (`internal/rex/session.go`, `internal/rex/proto.go`, `internal/rex/server_ops.go`, `internal/rex/upgrade.go`, `internal/rex/journal.go`, `internal/cli/commands.go`):**
   - Add `Labels map[string]string` (`json:"labels,omitempty"`) to `session`, `SessionInfo`, `CreateOptions`, `LayoutCommand`, `DelegateOptions`, `sessionState`, and `journalSession`.
   - Add `"session.label"` op (or extend `"rename"` / `gorex label`) to set or clear labels on a live session and notify `"sessions"` subscribers.
   - Add repeatable `--label KEY=VALUE` flags to `new`, `tab new`, `split`, `delegate`, and `ls` (filtering with AND semantics).

## Alternatives

- **Unified server lifecycle protocol (`MOD-017`):** Rejected and reverted in `#1317`. It bundled layout transactions, prompt verification, job scheduling, TTL reaping, tombstones, and git worktree policy into a 7,300-line parallel stack (`gorex.lifecycle.*`).
- **Keep client-side `pane.split` loops and client-side rollback:** Rejected. A dropped connection between `tab.create` and `pane.split` still leaks a half-built tab and broadcasts intermediate states to desktop and iOS clients.
- **Persistent disk tombstones for idempotency keys:** Rejected. A 5-minute in-memory window handles mobile disconnects and immediate coordinator retries without unbounded tombstone storage or `spec_hash` conflict semantics.

## Security

- Idempotency keys are scoped by authenticated `peer` on `Server` (`""` for local `server.sock`), so a remote peer cannot collide with or read another peer's tab creation result.
- Label count and byte lengths are capped at validation time (16 pairs, 64-byte keys, 256-byte values, printable UTF-8) to prevent memory or `layout.jsonl` bloat.
- No new listener, transport, or credential is added.

## Migration

- Every new JSON field (`Tree`, `IdempotencyKey`, `Labels`) uses `omitempty` and defaults cleanly when absent.
- Older servers ignore unknown fields or report missing capabilities; CLI `--label` checks server support or degrades cleanly.
- Upgrading from an older build via `gorex server upgrade` restores sessions with empty `Labels`, and downgrading ignores unknown `labels` in `handoff.json` and `layout.jsonl`.

## Tests

- **Atomic tab and idempotency (`internal/rex/layout_apply_test.go`, `internal/rexapi/layout_test.go`):** Verify a multi-pane `tab.create` commits in one layout revision, kills all `a.made` PTYs on commit failure, and deduplicates repeat calls with the same `(peer, idempotency_key)` while isolating different peers.
- **Delegate rollback (`internal/rex/delegate_test.go`):** Verify that an undismissable startup overlay or failed prompt echo closes the created tab, leaves zero orphan panes in `layout.Store`, and returns the captured error text.
- **Event-driven `wait` (`internal/cli/run_cmd_test.go`):** Verify `gorex wait --exit`, `--idle`, and `--status` wake immediately from events with no `100 ms` polling delay and fail fast if the session is closed externally.
- **Session labels and invariants (`internal/rex/upgrade_test.go`, `internal/rex/journal_test.go`, `internal/cli/commands_test.go`):** Verify `--label` creation, `gorex ls --label` filtering, and preservation across `gorex server upgrade` (`docs/invariants.md` #1) and crash recovery (`docs/invariants.md` #2).

## Phases

Each phase is independent and ships in its own small PR:

1. **Delegate startup rollback (`internal/rex/delegate.go`):** Close newly created tab on failed initial prompt delivery.
2. **Event-driven `gorex wait` (`internal/cli/run_cmd.go`):** Replace `100 ms` polling with subscribe-before-list for `--exit`, `--idle`, and `--status`.
3. **Atomic multi-pane `tab.create` and short-lived idempotency (`internal/rex/layout_apply.go`, `internal/rexapi/layout_spec.go`):** Commit full `Tree` in one revision with 5-minute `(peer, key)` deduplication.
4. **Session labels (`internal/rex`, `internal/cli`):** Add `Labels`, `--label` flags on creation and `ls`, and `handoff`/`journal` persistence.

## Open questions

1. **Idempotency key window:** Is a 5-minute in-memory LRU (capped at 256 entries per host, recommended) sufficient for mobile and script retries, or should it persist across `gorex server upgrade`? *Decider: user.*
2. **Human-takeover guard on `gorex close`:** Should `gorex close` stay unconditional and let callers filter `tookOverAt == null` via `gorex ls --json` (recommended, keeping `close` simple), or add a `--skip-taken-over` flag? *Decider: user.*
3. **Rex API exposure for labels:** Should Phase 4 keep `Labels` on the GoRex session server and CLI first (recommended), or also expose `labels` on Rex API `session.new_window` and `session.view` in the same PR? *Decider: user.*
