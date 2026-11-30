---
name: MOD-019
description: "Move operational rules out of prose notes into CLI pre-flight guards, lifecycle protocol state machines, server reapers, and CI checks. Use when adding an operational rule, changing CLI guards in internal/cli/commands.go, updating internal/rex/lifecycle.go, or updating repository docs."
metadata:
  created: "2026-11-29"
  updated: "2026-11-30"
---

# MOD-019: Code guardrails in place of remembered rules

Status: proposal.

> MOD-017 and MOD-018 were reverted on 2026-11-29; references to them here are historical and this proposal is not current design.

This doc classifies operational rules currently held in prose checklists, assigns each machine-decidable rule to the earliest code layer that can enforce it, and defines repository documentation policy once guards ship. It aligns the ephemeral `GOREX_DIR` CLI guard (`internal/cli/commands.go`), the server lifecycle/reaper protocol in [`MOD-017`](MOD-017-lifecycle.md), the startup handshake and fixed exec environment in `MOD-018`, and CI gates in `.github/workflows/pr-verified.yml`, `.github/workflows/ci.yml`, `ios/scripts/test-notes`, and `tools/verify`.

## Problem

Prose rules constrain only callers who remember to check them; code constrains every caller. On 2026-11-29, two failures occurred despite existing operator notes: a leaked `export GOREX_DIR=/tmp/gxt` caused `gorex delegate` (`internal/cli/delegate.go`) via `clientSocket()` (`internal/rex/client.go`) and `rex.Dir()` (`internal/rex/home.go`) to dial `/tmp/gxt/server.sock` instead of `~/.gorex/server.sock` ([`MOD-013`](MOD-013-home-dir.md)), losing two runs when the temp server stopped; and finished sessions stayed open until closed by hand. `docs/lessons.md` records the same pattern: manual `ctrl+c`/`Escape` banner scraping (#1259, #1285), duplicate tabs after timeout retries, interactive `.zshrc` launch side effects, and killing a live server on 2026-11-25 via `taskkill /IM gorex.exe`.

## Goal

- Enforce every machine-decidable rule with severe blast radius in the CLI (`ExitUsage = 2`), RPC boundary, server lifecycle/reaper, or CI before data or sessions are lost.
- Expose `serverDir` in `gorex delegate --json` and enforce caller expectations via `--expect-server-dir` / `assertDelegateTarget`.
- Move readiness, idempotency, fixed launch environments, pre-`ready` rollback, and TTL/worktree reclamation into `internal/rex/lifecycle.go` and `internal/rex/agents_*.go`.
- Prune duplicated manual steps from [`REF-001`](REF-001-cli.md) once guards land, keeping *why* each invariant exists and human-judgment policies.

## Non-goals

- Replacing visual/product taste (`DESIGN.md`) or irreversible format decisions ([`docs/irreversible.md`](irreversible.md)) with heuristics.
- Re-specifying the full state diagram of [`MOD-017`](MOD-017-lifecycle.md) or wire framing of `MOD-018`.
- Kernel-level sandboxing of agent launchers ([`MOD-016`](MOD-016-peer-delegation.md)); `--mode read-only` remains a validated launcher flag.

## Design

```text
Caller env/argv ──► CLI guard & hook (exit 2 / deny) ──► RPC boundary (error_code) ──► Server reaper & state machine ──► CI gates
```

### Assign each rule to the earliest layer with full context

| Rule class | Criterion | Enforcement home | Failure behavior |
| --- | --- | --- | --- |
| **Pre-flight & gate** | Decidable from env, argv, git diff, or PR metadata | `internal/cli/commands.go`, `tools/verify/guard.go`, `.github/workflows/` | CLI exits `2` (`ExitUsage`), hook returns `deny`, or CI exits `1` |
| **Protocol semantics** | Readiness, idempotent retry, exec env, takeover, rollback | `internal/rex/lifecycle.go`, `internal/rexapi/`, `internal/rex/agents_*.go` | Structured `error_code`, deterministic transition, or pre-`ready` rollback |
| **Resource reclamation** | Idle tab expiry, sync auto-close, clean linked worktree removal | `lifecycleReap` (60 s ticker), `lifecycleClose`, `lifecycleRemoveWorktree` | `idle → closing → closed`, or `error_code: "worktree_kept"` if dirty |
| **Product taste & judgment** | Visual craft, design doc need, irreversible formats, branch deletion | `DESIGN.md`, [`docs/irreversible.md`](irreversible.md), [`DOC-001`](DOC-001-design-docs.md) | Stop, present numbered options + recommendation, wait for user |

- Ambient env (`GOREX_DIR`) and shell commands (`pkill`, `gh`, `git worktree remove -f`) exist only in the caller process, so CLI pre-flight and `tools/verify/guard.go` must catch them before dialing or spawning.
- Desktop, Rex Go (`ios/GoRex/Rex/Host.swift`), web, and `-S HOST` peers bypass local CLI guards, so `Hello.ServerDir`, idempotency, takeover, and `rex.VolumePath` enforce uniformly at the RPC boundary.
- Only `rex.Server` owns PTY lifetimes, `layout.Store` CAS revisions (`applyMu`), `handoff.json` across `server upgrade`, and timers after callers exit, so reaping and rollback belong in the server.

### Inventory all eleven rules and their enforcement points

| # | Rule (current prose) | Enforcement point | Failure contract | Proof test |
| --- | --- | --- | --- | --- |
| R1 | No `delegate`/`new`/`split`/`close` against leaked temp `GOREX_DIR` ([`REF-001`](REF-001-cli.md), [`REF-014`](REF-014-develop.md)) | `checkEphemeralDir` in `internal/cli/commands.go` when `-S` unset and `GOREX_ALLOW_EPHEMERAL!=1` | Exit `2` before `connect()`, printing `GOREX_DIR` + override hint | `TestEphemeralDirGuard` |
| R2 | Verify target server dir on delegate ([`REF-001`](REF-001-cli.md), [`MOD-016`](MOD-016-peer-delegation.md)) | `Hello.ServerDir`, `delegateOutput.ServerDir` (`"serverDir"`), `--expect-server-dir` / `assertDelegateTarget` | Exit `2` or `error_code: "server_dir_mismatch"` | `TestDelegateJSONServerDir` |
| R3 | Close finished or abandoned sessions ([`REF-001`](REF-001-cli.md), [`MOD-016`](MOD-016-peer-delegation.md)) | 60 s `lifecycleReap` keyed by `(owner, id)`, sync `!keep`, `ttl_ms`, `tookOverAt == zero` | Expired idle tabs close; taken-over sessions stay in `skipped_taken_over` | `TestLifecycleReapTTLAndTakeover` |
| R4 | Remove clean linked worktrees, prune stale entries, never `--force` ([`REF-014`](REF-014-develop.md), [`docs/irreversible.md`](irreversible.md)) | `lifecycleRemoveWorktree` + `git worktree prune`; `guardReason` in `tools/verify/guard.go` | Dirty worktree stays with `error_code: "worktree_kept"`; `-f`/`--force` denied | `TestLifecycleCloseWorktreePolicy`, `TestGuardWorktreeForce` |
| R5 | Replace blind scraping / manual `ctrl+c` with startup handshake ([`MOD-016`](MOD-016-peer-delegation.md)) | `MOD-018` `ready`/`idle`/`exit` events + pre-`ready` rollback (`internal/rex/lifecycle.go`); scraping demoted to fallback | Silent/wedged agent rolls back tab (`rolled_back: true`), `handshake_timeout` (exit `1`) | `TestLifecycleHandshakeSilentAgent` |
| R6 | Reproducible launch env without `.zshrc` side effects ([`MOD-010`](MOD-010-agent-launchers.md), `docs/lessons.md`) | Fixed non-login exec contract in `internal/rex/agents_unix.go` and `agents_windows.go` (absolute path, captured env, stripped nested vars) | Missing binary rolls back with `agent_not_found` (exit `1`) | `TestAgentExecFixedEnv` |
| R7 | Idempotent spawn retries without manual `gorex ls` ([`REF-001`](REF-001-cli.md), [`MOD-016`](MOD-016-peer-delegation.md)) | `lifecycleSpawn` `(owner, id)` + `spec_hash` via `--id` / `--owner` | Matching retry returns `created: false`; mismatch returns `idempotency_conflict` (exit `1`) | `TestLifecycleSpawnIdempotent` |
| R8 | Stop automated input/close after human takeover ([`REF-001`](REF-001-cli.md), [`DSK-016`](DSK-016-agent-pane-highlight.md)) | Latched `TookOverAt` in `lifecycleSend`, `lifecycleClose`, actor-stamped `InputFromSession` (`internal/rex/server.go`) | Returns `taken_over` (exit `1`) unless `force: true` | `TestLifecycleTakeoverBlocksSendAndClose` |
| R9 | Never kill a live server by process name ([`REF-014`](REF-014-develop.md), `docs/lessons.md`) | `guardReason` denies `pkill`, `killall`, `taskkill /IM`, `Stop-Process -Name` matching `gorex` | Hook returns `deny` naming `<exe> server upgrade` and socket `shutdown` | `TestGuardProcessKillByName` |
| R10 | Enforce CI, `Verified:`, `WhatToTest`, `-R si-mods/gorex`, scoped tests ([`REF-015`](REF-015-ci.md), `REVIEW.md`) | `.github/workflows/pr-verified.yml`, `.github/workflows/ci.yml`, `ios/scripts/test-notes`, `tools/verify` (`main.go`, `designdocs.go`, `arch.go`, `guard.go`) | CI exits `1` (base-branch execution via `pull_request_target` / `HEAD^1`); hook denies bad `-R` or heavy `go test` | `TestGuard`, `TestDesignDocs`, `ios/scripts/test-notes check` |
| R11 | Keep git branches by default; ask on irreversible changes ([`docs/irreversible.md`](irreversible.md), `DESIGN.md`) | Default `KeepBranch: true` in `internal/rex/lifecycle.go`; policy stays in docs | Branches preserved automatically; humans decide deletion and schema/UX changes | `TestLifecycleCloseKeepsBranch` |

### Enforce concrete CLI, RPC, reaper, and hook contracts

- **CLI guard (`internal/cli/commands.go`)**: `checkEphemeralDir(cmd, errOut)` runs at the top of `newCmd`, `splitCmd`, `closeCmd`, and `delegateCmd` when `serverTarget == ""`; if `GOREX_DIR` resolves inside `os.TempDir()` (or platform temp roots) without `GOREX_ALLOW_EPHEMERAL=1`, it prints `"gorex %s: refusing ephemeral GOREX_DIR=%q (unset GOREX_DIR or set GOREX_ALLOW_EPHEMERAL=1 for tests)\n"` and returns `ExitUsage` (`2`).
- **Target provenance (`internal/rex/proto.go`, `internal/cli/delegate.go`)**: `Hello.ServerDir` (`json:"serverDir,omitempty"`) populates `delegateOutput.ServerDir` (`"serverDir"` alongside `host`, `session`, `agent`, `mode`, `status`); `--expect-server-dir <DIR>` / `assertDelegateTarget` exits `2` on mismatch or unapproved temp root.
- **Reaper & worktree hygiene (`internal/rex/lifecycle.go`)**: `Server.Serve` and `Server.Resume` tick every 60 s calling `s.lifecycleReap(LifecycleReap{})`, closing `LifecycleIdle` entries past `TTLMs > 0` while skipping non-zero `TookOverAt`; `lifecycleRemoveWorktree` verifies `.git` is a regular file (never main `.git` dir), runs `git -C <common> worktree remove -- <top>` (never `--force`), and runs `git -C <common> worktree prune`.
- **Hook guards (`tools/verify/guard.go`)**: `guardReason` adds fast checks alongside `ghWrites` and `heavyTest` to deny `git worktree remove -f/--force` and case-insensitive `gorex` name-based kills (`pkill`, `killall`, `taskkill`, `Stop-Process`).
- **Docs cleanup policy**: once a guard ships and hosts upgrade, delete duplicated manual pre-flight/scraping/reaping steps from [`REF-001`](REF-001-cli.md), keep flag/exit-code/invariant references (`ExitUsage = 2`, `GOREX_ALLOW_EPHEMERAL=1`, `serverDir`, `--id`, `--ttl`) and `CHANGELOG.md` history, and keep human-judgment rules in `DESIGN.md`, `REVIEW.md`, [`DOC-001`](DOC-001-design-docs.md), and [`docs/irreversible.md`](irreversible.md).

## Failure modes

- **Leaked temp `GOREX_DIR`**: CLI exits `2` before creating `<temp>/server.sock`; test harnesses opt in with `GOREX_ALLOW_EPHEMERAL=1` and `-S HOST` bypasses the local guard.
- **Silent or missing agent binary**: startup misses the handshake deadline or fails exec, rolling back the tab atomically (`rolled_back: true`) with `handshake_timeout` or `agent_not_found` (exit `1`) and leaving zero orphan tabs.
- **Dirty linked worktree on close/reap**: PTY closes cleanly while files and branch ref stay intact, recording `error_code: "worktree_kept"`.
- **Human takeover during automation**: `TookOverAt` blocks `lifecycleSend` and `lifecycleClose` with `error_code: "taken_over"` (exit `1`) unless `force: true`.
- **Duplicate retry after timeout**: matching `(owner, id)` + `spec_hash` returns `created: false` with the existing `Lifecycle`; altered spec returns `idempotency_conflict`.

## Alternatives

- **Enforce ephemeral `GOREX_DIR` in `internal/cli` instead of `rex.Server`**: chosen, because in-process tests (`newTestApp`, `t.TempDir()`, `GOREX_DEBUG`) legitimately run servers in temp dirs; only the CLI caller knows whether a temp dir was intended (`GOREX_ALLOW_EPHEMERAL=1`).
- **Keep rules in stronger prose guides**: rejected, because the 2026-11-29 `GOREX_DIR` failure happened despite an existing written rule.
- **Force-delete worktrees (`git worktree remove --force`) in the reaper**: rejected, because dirty timed-out worktrees can hold the only copy of partial work ([`docs/irreversible.md`](irreversible.md)).

## Security

- `Hello.ServerDir` is returned only over authenticated control links (`server.sock` locally, device-key-authenticated `tailcat`/Tailscale links in `internal/rex/remote.go`, [`NET-002`](NET-002-host-links.md)), never on unauthenticated endpoints.
- Remote `owner` values namespace under the authenticated peer identity ([`MOD-017`](MOD-017-lifecycle.md)) so peers cannot reap or remove another principal's lifecycles or worktrees.
- `lifecycleRemoveWorktree` checks paths via `rex.VolumePath`, confirms `.git` is a linked-worktree file via `os.Stat`/`os.SameFile`, and passes `--` before the path to `git worktree remove`.

## Migration

- **Wire compatibility (`ProtocolVersion = 3`)**: `Hello.ServerDir`, `delegateOutput.ServerDir`, `CapabilityLifecycle`, and `MOD-018` handshake fields are additive (`omitempty`); old CLIs ignore unknown keys, and new CLIs fall back to `CapabilityDelegate` when talking to older remote hosts.
- **Saved files & upgrades**: `layout.json`, `settings.json`, `hosts.json`, and session IDs are unchanged; optional `lifecycles` / `"event": "lifecycle"` entries in `handoff.json` and `layout.jsonl` (#1298) preserve live shells across `gorex server upgrade` (Invariant 1).
- **Test harness impact**: scripts setting `GOREX_DIR=/tmp/...` (e.g., `scripts/chaos.sh`, CLI subprocess tests) must export `GOREX_ALLOW_EPHEMERAL=1`; in-process Go tests need no change.

## Tests

- **CLI guards (`internal/cli/commands_test.go`, `delegate_test.go`)**: `TestEphemeralDirGuard` verifies exit `2`, stderr hint, no `<temp>/server.sock`, and bypass with `GOREX_ALLOW_EPHEMERAL=1` or `-S build-linux`; `TestDelegateJSONServerDir` verifies `delegateOutput.ServerDir == rex.Dir()` and exit `2` / `server_dir_mismatch` on `--expect-server-dir /nonexistent/home`.
- **Server lifecycle (`internal/rex/lifecycle_test.go`, `agents_test.go`)**: `TestLifecycleReapTTLAndTakeover` (50 ms TTL + `skipped_taken_over`), `TestLifecycleCloseWorktreePolicy` (dirty `worktree_kept` + clean removal with empty `git worktree prune --dry-run`), `TestLifecycleHandshakeSilentAgent` (`handshake_timeout` + `RolledBack`), `TestAgentExecFixedEnv` (no `.zshrc` marker, stripped nested vars), `TestLifecycleSpawnIdempotent` (`created: false` + `*LifecycleConflictError`), `TestLifecycleTakeoverBlocksSendAndClose` (`taken_over`), and `TestLifecycleCloseKeepsBranch`.
- **Hooks & CI (`tools/verify/main_test.go`, `ios/scripts/test-notes`)**: `TestGuardWorktreeForce`, `TestGuardProcessKillByName` (`pkill GoRex`, `killall gorex`, `taskkill /F /IM gorex.exe`, `Stop-Process -Name GoRex`), `TestDesignDocs`, `TestGuard`, and `ios/scripts/test-notes check`.
- **Invariants touched ([`docs/invariants.md`](invariants.md))**: Invariant 1 (`upgrade` preserves `Lifecycles` and `ServerDir`), Invariant 2 (journal recovery restores settled lifecycles and fails pre-`ready` ones), Invariant 6 (rolled-back/reaped sessions leave `layout.Store` immediately).

## Phases

1. **Design proposal (`MOD-019`)**: agree on classification, rule inventory, layer ownership, rollout order, and docs policy.
2. **Wave 1 — Caller pre-flight & hook guards**: `checkEphemeralDir`, `Hello.ServerDir`, `delegateOutput.ServerDir`, `tools/verify/guard.go` rules (`worktree remove -f`, name-based kills), and `GOREX_ALLOW_EPHEMERAL=1` in test harnesses.
3. **Wave 2 — Startup handshake & fixed exec (`MOD-018`)**: `ready`/`idle`/`exit` events and non-login absolute-path exec in `internal/rex/agents_*.go`, `delegate.go`, and `lifecycle.go` (building on #1298).
4. **Wave 3 — Lifecycle RPCs, reaper & takeover ([`MOD-017`](MOD-017-lifecycle.md) Phases 2–3)**: `gorex.lifecycle.*` (`internal/rexapi/lifecycle.go`), `--id`/`--owner`/`--ttl`/`--expect-server-dir`, 60 s reaper, `taken_over` gate, and `git worktree prune` check (depends on Wave 2 for exact `idle`).
5. **Wave 4 — Docs cleanup**: remove superseded manual steps from [`REF-001`](REF-001-cli.md), update `CHANGELOG.md`, and update `MOD-019` `Status:`.

## Open questions

1. **Which `GOREX_DIR` paths count as ephemeral in `checkEphemeralDir`?** (Recommended) Option 1: match `os.TempDir()`, `/tmp`, `/private/tmp`, `/var/tmp`, `/var/folders`, and Windows `%TEMP%`/`%TMP%`, allowing `~/.gorex` and `rex.DevDir()`. Option 2: refuse any non-empty `GOREX_DIR` without `GOREX_ALLOW_EPHEMERAL=1` (breaks relocated permanent homes, [`MOD-013`](MOD-013-home-dir.md)). Owner decides.
2. **Default `--ttl` for `gorex delegate --async` when `--keep` is false?** (Recommended) Option 1: `30m` measured from entry into `idle` (`0` when `--keep` is true). Option 2: `0` unless passed explicitly. Owner decides.
3. **Should read-only CLI commands (`ls`, `capture`, `wait`, `layout`) fail on ephemeral `GOREX_DIR`?** (Recommended) Option 1: print a one-line stderr warning on read-only commands and exit `2` only on mutating commands (`delegate`, `new`, `split`, `close`, `send`, `paste`, `project`). Option 2: exit `2` on read-only commands too. Owner decides.
4. **How long to keep VT screen-scraping fallback after `MOD-018` ships?** (Recommended) Option 1: keep `MOD-017` VT settle + echo verification for one minor release (`substatus: "legacy_scrape"`) for uninstrumented binaries. Option 2: require `MOD-018` immediately and fail with `handshake_unsupported`. Owner decides.
