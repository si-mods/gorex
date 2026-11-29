---
name: MOD-019
description: "Move operational rules out of prose notes into CLI pre-flight guards, lifecycle protocol state machines, server reapers, and CI checks. Use when adding an operational rule, changing CLI guards in internal/cli/commands.go, updating internal/rex/lifecycle.go, or updating repository docs."
metadata:
  created: "2026-11-29"
  updated: "2026-11-29"
---

# MOD-019: Code guardrails in place of remembered rules

Status: proposal.

> MOD-017 and MOD-018 were reverted on 2026-11-29; references to them here are historical and this proposal is not current design.

This doc classifies operational rules that callers and contributors currently hold in prose checklists, assigns each machine-decidable rule to the earliest code layer that can enforce it, and defines the repository documentation policy once each guard lands. It aligns the ephemeral `GOREX_DIR` CLI guard (`internal/cli/commands.go`, PR open), the server lifecycle and reaper protocol in [`MOD-017`](MOD-017-lifecycle.md) (`internal/rex/lifecycle.go`), the startup handshake and fixed execution environment in `MOD-018` (in review), and the repository CI gates in `.github/workflows/pr-verified.yml`, `.github/workflows/ci.yml`, `ios/scripts/test-notes`, and `tools/verify`.

## Problem

Prose rules constrain only the caller who remembers to read and execute them. Code constrains every caller.

On 2026-11-29, two operational failures occurred in the same session where prose notes already existed to prevent them:

1. **Leaked `GOREX_DIR` routed tasks to a temporary server.** An operator note said to check `GOREX_DIR` before delegating, and the check was skipped. An earlier test had run `export GOREX_DIR=/tmp/gxt` inside a persistent shell. When `gorex delegate` (`internal/cli/delegate.go`) ran, `clientSocket()` (`internal/rex/client.go`) and `rex.Dir()` (`internal/rex/home.go`) dialed `/tmp/gxt/server.sock` instead of `~/.gorex/server.sock` ([`MOD-013`](MOD-013-home-dir.md)). Two delegated runs started on the temporary server, reported `"status": "running"` with no field naming which server directory held them, and vanished when that temporary server stopped.
2. **Finished sessions stayed open.** A second operator note said to close finished sessions when done, and the sessions stayed open until closed by hand.

The same pattern appears across `docs/lessons.md`: callers scraped terminal text and sent `ctrl+c` or `Escape` by hand when startup banners swallowed input (#1259, #1285), created duplicate tabs after network timeouts because retries carried no idempotency key ([`MOD-017`](MOD-017-lifecycle.md)), depended on interactive `.zshrc` side effects during process launch, and killed a live server on 2026-11-25 by filtering `taskkill` on image name (`gorex.exe`). Adding more reminders to [`REF-001`](REF-001-cli.md) or [`REF-014`](REF-014-develop.md) grows the prose while leaving every failure path open.

## Goal

- Enforce every machine-decidable rule with a severe consequence in the CLI (`ExitUsage = 2`), the session server API, the lifecycle state machine, or CI so invalid actions fail before data or sessions are lost.
- Expose server identity (`serverDir`) in `gorex delegate --json` and provide a caller-side assertion helper so automated callers never dispatch work to an unintended `GOREX_DIR`.
- Move readiness, idempotency, prompt acceptance, reproducible launch environments, and pre-`ready` rollback out of caller scripts and into `internal/rex/lifecycle.go` ([`MOD-017`](MOD-017-lifecycle.md)) and `MOD-018` (in review).
- Reclaim finished or expired sessions and clean linked git worktrees through the server reaper (`lifecycleReap`) and non-destructive close policy (`lifecycleClose`), never through caller memory or `--force`.
- Keep repository documentation ([`REF-001`](REF-001-cli.md), `CHANGELOG.md`, and this doc) focused on *why* each invariant exists and how its code mechanism works, deleting duplicated manual steps once enforcement lands.

## Non-goals

- Replacing product taste, visual review (`DESIGN.md`), or irreversible format choices ([`docs/irreversible.md`](irreversible.md)) with heuristics. Decisions that require human judgment stay in documentation and ask the user.
- Re-specifying the full lifecycle state diagram of [`MOD-017`](MOD-017-lifecycle.md) or the wire framing of `MOD-018`. This doc binds each operational rule to those mechanisms and defines layer ownership, rollout order, and verification.
- Kernel-level sandboxing of supported agent launchers ([`MOD-016`](MOD-016-peer-delegation.md)). Execution modes such as `--mode read-only` remain launcher flags validated before spawn.

## Design

### Behavior

1. **Ephemeral `GOREX_DIR` refusal.** When a local shell has `GOREX_DIR` pointing at a temporary directory (for example `/tmp/gxt`) without `GOREX_ALLOW_EPHEMERAL=1`, running `gorex delegate`, `gorex new`, `gorex split`, or `gorex close` (without `-S HOST`) exits `2` (`ExitUsage`) before `connect()` dials or spawns any server. Test suites opt in explicitly with `GOREX_ALLOW_EPHEMERAL=1`.
2. **Visible server provenance on delegation.** `gorex delegate --json` includes `"serverDir"` in its JSON output (`delegateOutput` in `internal/cli/delegate.go`), populated from the target server's `Hello.ServerDir`. A caller or script can assert the expected server home via `--expect-server-dir <DIR>` or a caller helper (`assertDelegateTarget`), failing with exit `2` if a call reaches the wrong directory.
3. **Deterministic launch and startup handshake.** Starting each supported agent launcher (`internal/rex/agents.go`) resolves an absolute executable path, captures a deterministic environment snapshot without running interactive `.zshrc` hooks, and waits for explicit `ready`, `idle`, and `exit` events (`MOD-018`, in review). If the process exits early or stays silent past the startup deadline, the server rolls back the created tab (`rolled_back: true` in `internal/rex/lifecycle.go`) and exits `1`.
4. **Automatic session and worktree reclamation.** Callers spawn managed lifecycles with `--id <ID>`, `--owner <OWNER>`, and `--ttl <DURATION>`. When an instance stays `idle` past its TTL (or finishes a synchronous `!keep` run) and no human has typed in the session (`tookOverAt` is zero), the server reaps the tab automatically, runs `git worktree remove` without `--force` on linked worktrees, verifies stale metadata with `git worktree prune`, and preserves dirty worktrees with `error_code: "worktree_kept"`.
5. **Merge and shell safety gates.** `.github/workflows/pr-verified.yml` rejects pull requests missing a `Verified:` line or `fix:` test name, `ios/scripts/test-notes` rejects iOS app changes missing tester bullets in `ios/WhatToTest.md`, and `tools/verify/guard.go` denies un-scoped heavy `go test`, missing `-R si-mods/gorex`, `git worktree remove --force`, and image-name process kills (`pkill GoRex`, `taskkill /IM gorex.exe`).

### 1. Classification principle

Every operational rule falls into one of four classes, and each class belongs to one enforcement home:

| Rule class | Criterion | Enforcement home | Failure mode when violated |
| --- | --- | --- | --- |
| **Pre-flight & gate** | Machine-decidable from caller env, argv, git diff, or PR metadata, with severe blast radius | CLI guard (`internal/cli/commands.go`), tool hook (`tools/verify/guard.go`), or CI workflow (`.github/workflows/`) | Command exits `2` (`ExitUsage`), hook returns `deny`, or CI check exits `1` |
| **Protocol semantics** | Readiness, idempotent retry, launch environment, takeover boundary, or rollback | Server API and state machine (`internal/rex/lifecycle.go` in [`MOD-017`](MOD-017-lifecycle.md), `MOD-018` in review) | Structured API `error_code`, deterministic state transition, or atomic pre-`ready` rollback |
| **Resource reclamation** | Closing idle tabs, expiring abandoned runs, or removing clean linked worktrees | Server TTL reaper (`lifecycleReap`), sync auto-close, and `git worktree` close policy (`internal/rex/lifecycle.go`) | Automatic `idle → closing → closed` transition, or `error_code: "worktree_kept"` when dirty |
| **Product taste & judgment** | Defaults, deletion policy, visual quality, or cross-version compatibility promises | Documentation (`DESIGN.md`, [`docs/irreversible.md`](irreversible.md), [`DOC-001`](DOC-001-design-docs.md)) | Caller stops, presents numbered options with a recommendation, and waits for the user |

### 2. Rule inventory

The table below lists every currently "remembered" rule across repository docs, with its target enforcement point, failure contract, and proof test.

| # | Remembered rule | Written today | Machine-decidable | Proposed enforcement point | Failure behavior | Proof test / command |
| --- | --- | --- | --- | --- | --- | --- |
| R1 | Do not run `delegate`, `new`, `split`, or `close` against a leaked ephemeral `GOREX_DIR` | [`REF-001`](REF-001-cli.md), [`REF-014`](REF-014-develop.md) | Yes (`GOREX_DIR` under temp paths when `-S` is unset and `GOREX_ALLOW_EPHEMERAL!=1`) | `checkEphemeralDir` in `internal/cli/commands.go` before `connect()` on `delegate`, `new`, `split`, `close` (PR open) | CLI exits `2` (`ExitUsage`) and prints `GOREX_DIR` plus `GOREX_ALLOW_EPHEMERAL=1` hint on stderr | `TestEphemeralDirGuard` (`internal/cli/commands_test.go`) |
| R2 | Verify which server directory received a delegated run | [`REF-001`](REF-001-cli.md), [`MOD-016`](MOD-016-peer-delegation.md) | Yes (`rex.Dir()` on target server vs caller expectation) | `Hello.ServerDir` (`internal/rex/proto.go`), `delegateOutput.ServerDir` (`"serverDir"` in `internal/cli/delegate.go`), and caller helper `assertDelegateTarget` / `--expect-server-dir` | Mismatch exits `2` (`ExitUsage`) or returns `error_code: "server_dir_mismatch"` before accepting handle | `TestDelegateJSONServerDir` (`internal/cli/delegate_test.go`) |
| R3 | Close sessions when runs finish or callers disconnect | [`REF-001`](REF-001-cli.md), [`MOD-016`](MOD-016-peer-delegation.md) | Yes (reaper: `ttl_ms`, `IdleFor`, sync `!keep`, and `tookOverAt == zero`) | Background TTL sweep and `lifecycleReap` keyed by `(owner, id)` in `internal/rex/lifecycle.go` ([`MOD-017`](MOD-017-lifecycle.md) Phase 3) | Expired idle tabs auto-close (`idle → closing → closed`). Sessions with `tookOverAt` stay open in `skipped_taken_over` | `TestLifecycleReapTTLAndTakeover` (`internal/rex/lifecycle_test.go`) |
| R4 | Remove linked worktrees on close, prune stale entries, and never pass `--force` | [`REF-014`](REF-014-develop.md), [`docs/irreversible.md`](irreversible.md) | Yes (`git status --porcelain`, `.git` file check, `worktree prune`, argv check) | `lifecycleRemoveWorktree` + `git worktree prune` check in `internal/rex/lifecycle.go`, and `guardReason` in `tools/verify/guard.go` | Dirty worktree stays on disk with `error_code: "worktree_kept"` on `closed` record. `git worktree remove -f/--force` denied by hook | `TestLifecycleCloseWorktreePolicy` (`internal/rex/lifecycle_test.go`), `TestGuardWorktreeForce` (`tools/verify/main_test.go`) |
| R5 | Rescue swallowed prompts or startup modals with `ctrl+c` / `Escape` and avoid blind scraping | [`MOD-016`](MOD-016-peer-delegation.md) | Yes (protocol: explicit readiness and turn state) | Startup handshake (`MOD-018`, in review) writing `ready`, `idle`, and `exit` events, plus pre-`ready` rollback in `internal/rex/lifecycle.go`. Scraping in `internal/rex/delegate.go` demoted to fallback | Silent or wedged process misses handshake deadline, triggers atomic tab rollback (`rolled_back: true`), and fails with `error_code: "handshake_timeout"` (exit `1`) | `TestLifecycleHandshakeSilentAgent` (`internal/rex/lifecycle_test.go`) |
| R6 | Make launched environments reproducible without interactive rc side effects | [`MOD-010`](MOD-010-agent-launchers.md), `docs/lessons.md` | Yes (protocol: deterministic argv and env snapshot) | Fixed exec contract (`MOD-018`, in review) in `internal/rex/agents_unix.go` and `internal/rex/agents_windows.go`: absolute binary path, non-login shell, captured env snapshot, stripped nested-session vars | Missing binary rolls back pre-`ready` with `error_code: "agent_not_found"` (exit `1`). Interactive `.zshrc` aliases and prompts never run | `TestAgentExecFixedEnv` (`internal/rex/agents_test.go`) |
| R7 | Check `gorex ls` before retrying a timed-out spawn so retries do not duplicate tabs | [`REF-001`](REF-001-cli.md), [`MOD-016`](MOD-016-peer-delegation.md) | Yes (protocol: `(owner, id)` + `spec_hash`) | `lifecycleSpawn` idempotency registry in `internal/rex/lifecycle.go` ([`MOD-017`](MOD-017-lifecycle.md)) exposed via `--id` and `--owner` in `internal/cli/delegate.go` | Matching retry returns `created: false` with existing `Lifecycle`. Different spec returns `error_code: "idempotency_conflict"` (exit `1`) | `TestLifecycleSpawnIdempotent` (`internal/rex/lifecycle_test.go`) |
| R8 | Stop sending automated keys or closing a session after a human types in it | [`REF-001`](REF-001-cli.md), [`DSK-016`](DSK-016-agent-pane-highlight.md) | Yes (protocol: latched `TookOverAt` timestamp) | Takeover check in `lifecycleSend`, `lifecycleClose` (`internal/rex/lifecycle.go`), and actor-stamped `InputFromSession` (`internal/rex/server.go`) unless `force: true` | API returns `error_code: "taken_over"` and CLI exits `1` without writing bytes or closing the tab | `TestLifecycleTakeoverBlocksSendAndClose` (`internal/rex/lifecycle_test.go`) |
| R9 | Do not kill a live server by process name (`pkill GoRex`, `taskkill /IM gorex.exe`) | [`REF-014`](REF-014-develop.md), `docs/lessons.md` | Yes (command argv in pre-tool hook) | Extend `guardReason` in `tools/verify/guard.go` to deny `pkill`, `killall`, `taskkill /IM`, and `Stop-Process -Name` matching `gorex` | Hook returns `deny` naming `<exe> server upgrade` and socket `shutdown` before the shell runs | `TestGuardProcessKillByName` (`tools/verify/main_test.go`) |
| R10 | Do not push or merge without CI, `Verified:`, `WhatToTest`, `-R si-mods/gorex`, and scoped local tests | [`REF-015`](REF-015-ci.md), `REVIEW.md`, `docs/lessons.md` | Yes for gates, no for visual/design review | Already enforced: `.github/workflows/pr-verified.yml`, `ios/scripts/test-notes` in `.github/workflows/ci.yml`, and `tools/verify` (`main.go`, `designdocs.go`, `arch.go`, `guard.go`) | Missing `Verified:` or `fix:` test fails `pr-verified.yml`. Missing iOS tester note fails `test-notes check`. Bad `-R` or heavy `go test` denied by hook | `TestGuard`, `TestDesignDocs` (`tools/verify/`), `ios/scripts/test-notes check` |
| R11 | Keep git branches by default on close, and ask before irreversible format or UX changes | [`docs/irreversible.md`](irreversible.md), `DESIGN.md` | No (product taste and human policy) | Default `KeepBranch: true` in `internal/rex/lifecycle.go`. Policy stays in `DESIGN.md` and [`docs/irreversible.md`](irreversible.md) | Code preserves git refs by default. Contributors stop and ask the user before deleting branches or changing saved schemas | `TestLifecycleCloseKeepsBranch` (`internal/rex/lifecycle_test.go`) |

#### What stays in documentation for R10 and R11

CI workflows and `tools/verify` prove that code formats, cross-compiles, lints, passes unit tests, cites a `Verified:` summary (`.github/workflows/pr-verified.yml`), and supplies tester-facing release bullets (`ios/scripts/test-notes`). Documentation retains four irreducibly human judgments:

- **Visual and interaction craft (`DESIGN.md`, `docs/lessons.md`):** No linter can judge whether glass contrast, sidebar row hierarchy, or a swipe transition feels coherent on a real display.
- **When a change needs a design doc ([`DOC-001`](DOC-001-design-docs.md)):** `tools/verify/designdocs.go` validates front matter, numbering, and `updated` dates once a doc exists, while humans and reviewers judge whether a behavioral change needs a new proposal.
- **Irreversible compatibility choices ([`docs/irreversible.md`](irreversible.md)):** Changing `layout.jsonl`, wire framing, pairing keys, or published tags requires presenting numbered options and waiting for the owner.
- **Branch deletion and destructive confirmation:** `KeepBranch: true` protects commits automatically, while deciding when a merged or abandoned branch may be deleted belongs to the user.

### 3. Enforcement matrix

Each rule is owned by the highest-leverage layer that sees all required context, and never pushed to a lower layer that lacks caller intent or runs after damage occurred.

| Mechanism | Files | Rules owned | Failure contract | Why this layer owns it (and why not a lower layer) |
| --- | --- | --- | --- | --- |
| **CLI pre-flight & shell hook** | `internal/cli/commands.go`, `internal/cli/delegate.go`, `tools/verify/guard.go` | R1 (ephemeral `GOREX_DIR`), R2 (caller `serverDir` assert), R4 (`worktree remove -f`), R9 (name-based kill), R10 (`gh -R`, heavy `go test`, pre-push `verify`) | CLI exits `ExitUsage` (`2`) before dialing. Hook emits `deny` before spawning shell | Ambient env vars (`GOREX_DIR`) and shell commands (`pkill`, `gh`, `git worktree remove -f`) exist only in the caller process. Once `rex.Connect()` dials `/tmp/gxt/server.sock`, the production server never sees the call and the temp server cannot know `GOREX_DIR` leaked. CI never sees interactive sessions |
| **RPC / Rex API boundary** | `internal/rex/proto.go`, `internal/rexapi/` | R2 (`Hello.ServerDir`), R7 (`idempotency_conflict`), R8 (`taken_over` refusal), `rex.VolumePath` & mode checks | Structured `error_code` (`idempotency_conflict`, `taken_over`, `folder_missing`, `agent_not_found`) mapped to CLI exit `1` or HTTP `400`/`409` | Desktop, Rex Go (`ios/GoRex/Rex/Host.swift`), web, and `-S HOST` peers bypass local CLI pre-flight checks. Enforcing idempotency and takeover at the RPC boundary protects every client uniformly |
| **Server state machine & reaper** | `internal/rex/lifecycle.go`, `internal/rex/delegate.go`, `internal/rex/agents_unix.go`, `internal/rex/agents_windows.go` | R3 (TTL reaper & sync close), R4 (`lifecycleRemoveWorktree` + `prune`), R5 (`MOD-018` handshake & pre-`ready` rollback), R6 (fixed exec env), R11 (`KeepBranch: true`) | Deterministic `gorex.lifecycle_changed` transitions, compensating `tab.close` rollback (`rolled_back: true`), `error_code: "worktree_kept"`, batch `applyBatch` reap | Clients disconnect, time out, or run `--async`. Only `rex.Server` owns PTY lifetimes, `layout.Store` compare-and-swap revisions (`applyMu`), `handoff.json` across `server upgrade`, and background timers that fire after a caller exits |
| **CI workflows & repo gates** | `.github/workflows/pr-verified.yml`, `.github/workflows/ci.yml`, `ios/scripts/test-notes`, `tools/verify/designdocs.go`, `tools/verify/arch.go` | R10 (`Verified:` gate, `fix:` test citation, `WhatToTest` locale check, doc front matter, package DAG, cross-OS compile/lint/test) | GitHub check fails (`exit 1`) and blocks merge. Base-branch script execution (`pull_request_target`, `HEAD^1`) prevents self-editing gates | Repository metadata, PR descriptions, cross-platform builds, and TestFlight release notes do not exist inside a single CLI call or session server |
| **Unit & integration tests** | `internal/cli/*_test.go`, `internal/rex/lifecycle_test.go`, `internal/rex/agents_test.go`, `tools/verify/*_test.go` | Regression proof for R1–R11 | `go test` fails in `tools/verify` and CI (`tools/ciplan`) | Code guards without dedicated negative tests can silently regress during refactors ([`docs/invariants.md`](invariants.md)). Tests pin every exit code, error code, rollback, and reaper skip |

### 4. Concrete code and protocol surfaces

- **CLI ephemeral `GOREX_DIR` guard (`internal/cli/commands.go`):** `checkEphemeralDir(cmd string, errOut io.Writer) bool` runs at the top of `newCmd`, `splitCmd`, `closeCmd`, and `delegateCmd` when `serverTarget == ""`. When `os.Getenv("GOREX_DIR")` resolves inside `os.TempDir()` (or platform temp roots) and `os.Getenv("GOREX_ALLOW_EPHEMERAL") != "1"`, the CLI prints `"gorex %s: refusing ephemeral GOREX_DIR=%q (unset GOREX_DIR or set GOREX_ALLOW_EPHEMERAL=1 for tests)\n"` and returns `ExitUsage` (`2`).
- **Target visibility and caller assertion (`internal/rex/proto.go`, `internal/cli/delegate.go`):** `Hello` adds `ServerDir string` (`json:"serverDir,omitempty"`), filled with `Dir()` on the session server. `delegateOutput` adds `ServerDir string` (`json:"serverDir,omitempty"`):

```json
{
  "host": "alice-laptop",
  "serverDir": "/home/alice/.gorex",
  "session": "ef03fcf48f3b",
  "agent": "auto",
  "mode": "full",
  "status": "running"
}
```

  A caller-side helper `assertDelegateTarget(got delegateOutput, wantDir string)` (exposed on CLI via `--expect-server-dir <DIR>`) rejects any response whose `serverDir` mismatches `wantDir` or falls under a temp root without `GOREX_ALLOW_EPHEMERAL=1`.
- **Lifecycle reaper and worktree hygiene (`internal/rex/lifecycle.go`):** `Server.Serve` and `Server.Resume` start a 60-second background ticker calling `s.lifecycleReap(LifecycleReap{})`, which closes `LifecycleIdle` entries whose `TTLMs > 0` has elapsed while skipping entries with non-zero `TookOverAt`. On close or reap, `lifecycleRemoveWorktree` checks that `dir` is a linked git worktree (`.git` is a regular file, never the main `.git` directory), runs `git -C <common> worktree remove -- <top>` (never `--force`), and runs `git -C <common> worktree prune` so no stale `.git/worktrees/<name>` administrative entry lingers after directory deletion.
- **Hook guards (`tools/verify/guard.go`):** `guardReason` adds two fast segment checks alongside `ghWrites` and `heavyTest`: denying `git worktree remove` when `-f` or `--force` is present, and denying `pkill`, `killall`, `taskkill`, or `Stop-Process` when an image-name or pattern argument matches `gorex` (case-insensitive).

### 5. Repository docs policy

Once a code guardrail lands on `main` and reaches active hosts via `gorex server upgrade`, repository documentation follows three rules:

1. **Delete duplicated manual steps.** Remove prose instructions that tell a caller to check environment variables by hand before running a command, scrape terminal text for readiness, list sessions manually before retrying a timed-out call, or close finished sessions by hand.
2. **Keep *why* and mechanism reference.** Document the invariant each guard protects, the flags and environment variables that control it (`--id`, `--owner`, `--ttl`, `--expect-server-dir`, `GOREX_ALLOW_EPHEMERAL=1`), and the exit codes or `error_code` values returned on violation (`2`, `taken_over`, `worktree_kept`, `handshake_timeout`).
3. **Keep human-judgment rules.** Retain visual, architectural, and irreversible-change rules (`DESIGN.md`, `REVIEW.md`, [`docs/irreversible.md`](irreversible.md)) where code cannot decide for the user.

| Repository file | Remove once code guard ships | Keep in repository documentation |
| --- | --- | --- |
| [`docs/REF-001-cli.md`](REF-001-cli.md) | Manual pre-flight steps asking callers to inspect `GOREX_DIR`, check `gorex ls` before retrying, scrape terminal output for readiness, or close finished sessions by hand | CLI flag, exit-code (`ExitUsage = 2`), `GOREX_ALLOW_EPHEMERAL=1`, `serverDir`, `--id`, and `--ttl` reference, plus *why* each guard exists |
| `CHANGELOG.md` | Nothing removed (append-only release history) | User-visible behavior changes, exit codes, and `GOREX_ALLOW_EPHEMERAL=1` migration notes per release |
| `docs/MOD-019-guardrails.md` | Proposal-only transition notes superseded by shipped phases | Classification rationale, layer ownership matrix, updated `Status:` line with merged PR numbers, and verification contracts |

## Alternatives

- **Keep rules in prose guides and add stronger wording:** Rejected. The 2026-11-29 `GOREX_DIR` failure happened while a written note already told the operator to check the variable. Stronger wording does not survive leaked shell state.
- **Enforce ephemeral `GOREX_DIR` inside `rex.Server` instead of `internal/cli`:** Rejected. Test suites (`newTestApp`, `internal/rex/*_test.go`, `GOREX_DEBUG` runs) legitimately start isolated servers in `t.TempDir()`. Only the CLI caller knows whether a command intended to target a test harness (`GOREX_ALLOW_EPHEMERAL=1`) or inherited a leaked `GOREX_DIR`.
- **Force-delete worktrees (`git worktree remove --force`) in the reaper so cleanup never leaves directories behind:** Rejected. Uncommitted files inside a timed-out or failed worktree may hold the only copy of an investigation or partial fix ([`docs/irreversible.md`](irreversible.md)). Recording `error_code: "worktree_kept"` closes the PTY cleanly while preserving work on disk.

## Security

- **Information exposure on remote peers:** `Hello.ServerDir` reports the GoRex data directory path only over already authenticated GoRex control connections (`server.sock` locally and device-key-authenticated `tailcat` / Tailscale links in `internal/rex/remote.go`, [`NET-002`](NET-002-host-links.md)). No unauthenticated listener or public endpoint receives host paths.
- **Principal isolation on reaper and close:** Over remote links, `owner` namespaces under the authenticated peer identity ([`MOD-017`](MOD-017-lifecycle.md)), so `gorex.lifecycle.reap` and `gorex.lifecycle.close` cannot close or delete worktrees belonging to another principal.
- **Filesystem traversal safety:** `lifecycleRemoveWorktree` passes `dir` through `rex.VolumePath`, confirms `.git` is a linked-worktree file via `os.Stat` and `os.SameFile`, and passes `--` before the path in `git worktree remove`.

## Migration

### Rollout order and dependencies

Guards land in four ordered waves so callers are protected immediately and duplicated prose steps are removed only after code enforcement is live:

1. **Wave 1 — Caller pre-flight and hook guards (no server dependency):**
   - Land ephemeral `GOREX_DIR` refusal (`GOREX_ALLOW_EPHEMERAL=1` override) in `internal/cli/commands.go` plus `Hello.ServerDir` and `delegateOutput.ServerDir` in `internal/cli/delegate.go` (PR open), alongside `tools/verify/guard.go` rules denying `git worktree remove -f/--force` and image-name `pkill`/`taskkill`.
   - **Workflow impact:** Any end-to-end test script, `scripts/chaos.sh`, or UI-testing snippet that sets `GOREX_DIR=/tmp/...` and invokes `gorex delegate`, `new`, `split`, or `close` exits `2` until it exports `GOREX_ALLOW_EPHEMERAL=1`. In-process Go tests (`rex.Server` without CLI subprocesses) need no change. CLI subprocess tests in `internal/cli/*_test.go` set `t.Setenv("GOREX_ALLOW_EPHEMERAL", "1")` outside the negative guard test.
2. **Wave 2 — Startup handshake and fixed exec environment (`MOD-018`, in review):**
   - Land structured `ready`/`idle`/`exit` reporting and non-login absolute-path execution for each supported agent launcher in `internal/rex/agents_*.go`, `internal/rex/delegate.go`, and `internal/rex/lifecycle.go` (building on [`MOD-017`](MOD-017-lifecycle.md) Phase 1, #1298).
   - **Workflow impact:** Launched processes no longer source interactive shell aliases or banner-printing rc hooks during spawn. Standard binary locations (`agentSearchDirs`) and captured environment variables still resolve, and uninstrumented binaries fall back to VT settle checks during transition.
3. **Wave 3 — Lifecycle RPCs, TTL reaper, takeover gate, and worktree prune ([`MOD-017`](MOD-017-lifecycle.md) Phases 2–3):**
   - Expose `gorex.lifecycle.*` (`internal/rexapi/lifecycle.go`), CLI `--id`/`--owner`/`--ttl` and `--expect-server-dir`, the 60-second background TTL reaper, server-enforced `taken_over` input/close refusal, and `git worktree prune` verification on close/reap.
   - **Dependencies:** Depends on Wave 2 (`MOD-018`) for exact `idle` detection so the TTL reaper never closes a session whose transcript parser missed an active turn.
   - **Workflow impact:** Automated `send`/`close` calls against human-taken-over sessions now fail with `taken_over` (exit `1`) unless `--force` is passed.
4. **Wave 4 — Repository documentation cleanup:**
   - Update [`docs/REF-001-cli.md`](REF-001-cli.md), `CHANGELOG.md`, and the `Status:` line of `docs/MOD-019-guardrails.md` once Waves 1–3 ship.

### Compatibility note ([`docs/irreversible.md`](irreversible.md))

- **Wire protocol (`ProtocolVersion = 3`):** `Hello.ServerDir`, `delegateOutput.ServerDir`, `CapabilityLifecycle`, and `MOD-018` handshake fields are additive (`omitempty`). Older `gorex` CLIs talking to a newer server ignore unknown JSON keys. Newer `gorex` CLIs talking to an older remote host (`-S HOST`) enforce local `GOREX_DIR` checks locally, leave `serverDir` empty when the remote `Hello` lacks it, and fall back from `CapabilityLifecycle` to `CapabilityDelegate`.
- **Saved files and live sessions:** `layout.json`, `settings.json`, `hosts.json`, and session IDs do not change format. `handoff.json` and `layout.jsonl` carry optional `lifecycles` / `"event": "lifecycle"` entries already introduced in #1298, preserving live shells across `gorex server upgrade` (Invariant 1).

## Tests

Every rule has an exact failing command or unit test that proves enforcement:

```sh
# R1: Ephemeral GOREX_DIR refused with exit 2 and no socket created
GOREX_DIR=/tmp/x gorex delegate -- "echo hi"        # exits 2
GOREX_DIR=/tmp/x GOREX_ALLOW_EPHEMERAL=1 gorex new  # allowed for test harnesses

# R2: Target visibility and caller assertion
GOREX_DIR=/tmp/x GOREX_ALLOW_EPHEMERAL=1 gorex delegate --expect-server-dir ~/.gorex --json -- "hi"  # exits 2 (server_dir_mismatch)
```

- **R1 (`TestEphemeralDirGuard` in `internal/cli/commands_test.go`):** Invokes `Main` for `delegate`, `new`, `split`, and `close` with `GOREX_DIR` set to `t.TempDir()` and `GOREX_ALLOW_EPHEMERAL` unset → asserts return code `ExitUsage` (`2`), stderr substring `"GOREX_ALLOW_EPHEMERAL=1"`, and `os.ErrNotExist` on `<temp>/server.sock`. Repeats with `GOREX_ALLOW_EPHEMERAL=1` and with `-S build-linux` → asserts pre-flight passes.
- **R2 (`TestDelegateJSONServerDir` in `internal/cli/delegate_test.go`):** Runs `delegateCmd` with `--json` against a test server → asserts `delegateOutput.ServerDir == rex.Dir()`. Runs with `--expect-server-dir /nonexistent/home` → asserts exit code `2` and `server_dir_mismatch`.
- **R3 (`TestLifecycleReapTTLAndTakeover` in `internal/rex/lifecycle_test.go`):** Spawns two lifecycles (`Owner: "ci"`, `TTLMs: 50`), drives both to `LifecycleIdle`, latches `lifecycleTookOver` on the second, sleeps past `50 ms`, and calls `lifecycleReap` → asserts the first is `LifecycleClosed` with zero panes in `layout.Store` and the second stays `LifecycleIdle` inside `skipped_taken_over`.
- **R4 (`TestLifecycleCloseWorktreePolicy` in `internal/rex/lifecycle_test.go`, `TestGuardWorktreeForce` in `tools/verify/main_test.go`):** Closes a lifecycle in a dirty linked git worktree → asserts `State == LifecycleClosed`, `ErrorCode == "worktree_kept"`, uncommitted file intact, and branch ref kept. Closes a clean linked worktree → asserts directory removed and `git worktree prune --dry-run` is empty. Passes `git worktree remove -f /tmp/wt` to `guardReason` → asserts non-empty deny string.
- **R5 (`TestLifecycleHandshakeSilentAgent` in `internal/rex/lifecycle_test.go`):** Spawns a fake binary that sleeps without sending `MOD-018` `ready` → asserts `State == LifecycleFailed`, `ErrorCode == "handshake_timeout"`, `RolledBack == true`, and zero orphan tabs in `layout.Store`.
- **R6 (`TestAgentExecFixedEnv` in `internal/rex/agents_test.go`):** Writes a marker file side effect and alias into `$HOME/.zshrc` and spawns a supported agent launcher → asserts the absolute binary runs directly with the captured env snapshot, the `.zshrc` marker file is not created, and nested-session variables are stripped.
- **R7 (`TestLifecycleSpawnIdempotent` in `internal/rex/lifecycle_test.go`):** Calls `lifecycleSpawn` twice with `(Owner: "user", ID: "example-42")` and identical spec → asserts `created == false` and identical `TabID`/`SID`. Calls a third time with altered `Prompt` → asserts `*LifecycleConflictError`.
- **R8 (`TestLifecycleTakeoverBlocksSendAndClose` in `internal/rex/lifecycle_test.go`):** Sets `TookOverAt` on an `idle` lifecycle and invokes `lifecycleSend` and `lifecycleClose{Force: false}` → asserts both fail with `taken_over` and the session stays live.
- **R9 (`TestGuardProcessKillByName` in `tools/verify/main_test.go`):** Passes `pkill GoRex`, `killall gorex`, `taskkill /F /IM gorex.exe`, and `Stop-Process -Name GoRex` to `guardReason` → asserts each returns a non-empty deny reason naming `gorex server upgrade`.
- **R10 (`TestDesignDocs` and `TestGuard` in `tools/verify/`, `ios/scripts/test-notes check`):** Verifies stale `metadata.updated` fails `checkDesignDocs`, missing `ios/WhatToTest.md` bullets fail `test-notes check`, and missing `Verified:` fails `.github/workflows/pr-verified.yml`.
- **R11 (`TestLifecycleCloseKeepsBranch` in `internal/rex/lifecycle_test.go`):** Closes a clean worktree lifecycle with default `KeepBranch: true` → asserts `git rev-parse --verify refs/heads/<branch>` still succeeds after the worktree folder is removed.
- **Invariants touched ([`docs/invariants.md`](invariants.md)):** Invariant 1 (in-place `upgrade` preserves `Lifecycles` and `ServerDir`), Invariant 2 (journal recovery restores settled lifecycles and fails pre-`ready` ones), and Invariant 6 (rolled-back and reaped sessions leave `layout.Store` immediately).

## Phases

1. **Design proposal (`MOD-019`):** Agree on the classification model, rule inventory, layer ownership, rollout order, and repository docs policy (this PR).
2. **Wave 1 guards:** Merge ephemeral `GOREX_DIR` CLI guard + `delegate --json` `serverDir` (`internal/cli/commands.go`, `internal/cli/delegate.go`), plus `tools/verify/guard.go` checks for `git worktree remove --force` and process-name kills, and add `GOREX_ALLOW_EPHEMERAL=1` to test harnesses.
3. **Wave 2 handshake & exec (`MOD-018`):** Merge `ready`/`idle`/`exit` handshake and fixed non-login exec environment for each supported agent launcher (`internal/rex/agents_*.go`, `internal/rex/delegate.go`, `internal/rex/lifecycle.go`).
4. **Wave 3 reaper & CLI lifecycle ([`MOD-017`](MOD-017-lifecycle.md) Phases 2–3):** Merge `gorex.lifecycle.*` gateway methods, `--id`/`--owner`/`--ttl`, `--expect-server-dir`, background TTL reaper, takeover input/close refusal, and `git worktree prune` verification.
5. **Wave 4 repository docs update:** Remove superseded manual steps from [`docs/REF-001-cli.md`](REF-001-cli.md), record behavior changes in `CHANGELOG.md`, and update `docs/MOD-019-guardrails.md`.

## Open questions

1. **Which `GOREX_DIR` paths count as ephemeral in `checkEphemeralDir`?**
   - **(Recommended) Option 1:** Match `os.TempDir()`, `/tmp`, `/private/tmp`, `/var/tmp`, `/var/folders`, and Windows `%TEMP%` / `%TMP%`, while allowing `~/.gorex` and `rex.DevDir()` without `GOREX_ALLOW_EPHEMERAL=1`. Catches scratch test paths without adding friction to `mygo dev` or custom permanent volumes.
   - **Option 2:** Refuse *any* non-empty `GOREX_DIR` unless `GOREX_ALLOW_EPHEMERAL=1` is set. Simpler rule, but breaks users who relocate their permanent GoRex home with `GOREX_DIR` ([`MOD-013`](MOD-013-home-dir.md)). Owner decides.
2. **What is the default `--ttl` for `gorex delegate --async` when `--keep` is false?**
   - **(Recommended) Option 1:** Default `--ttl 30m` (measured from entry into `idle`, never while `busy`) when `--keep` is false, and `0` (disabled) when `--keep` is true. Automatically reclaims forgotten async tabs after completion while keeping `--keep` tabs open indefinitely.
   - **Option 2:** Default `--ttl 0` unless the caller passes `--ttl` explicitly, relying on explicit `gorex lifecycle reap` calls. Avoids surprising interactive users, but leaves idle tabs open when a script omits `--ttl`. Owner decides.
3. **Should read-only CLI commands (`ls`, `capture`, `wait`, `layout`) also fail on an ephemeral `GOREX_DIR`?**
   - **(Recommended) Option 1:** Print a one-line stderr warning naming `GOREX_DIR` on read-only commands and exit `2` only on state-mutating commands (`delegate`, `new`, `split`, `close`, `send`, `paste`, `project`). Lets a user inspect a crashed test directory without setting an override while blocking accidental session creation.
   - **Option 2:** Exit `2` on read-only commands too unless `GOREX_ALLOW_EPHEMERAL=1` is set. Prevents misreading an empty `/tmp` server as "zero running sessions", at the cost of extra typing during debugging. Owner decides.
4. **How long does the server keep VT screen-scraping fallback once `MOD-018` ships?**
   - **(Recommended) Option 1:** Keep `MOD-017` VT settle + echo verification as an automatic fallback for one minor release when a supported agent launcher (`internal/rex/agents.go`) does not emit `MOD-018` handshake events (marking `substatus: "legacy_scrape"`), then require the handshake once launcher wrappers ship. Prevents breaking remote hosts whose installed agent binaries update on a different schedule.
   - **Option 2:** Require the `MOD-018` handshake immediately for each supported agent launcher and fail uninstrumented binaries with `handshake_unsupported`. Simpler server code, but breaks hosts with older installed binaries on upgrade. Owner decides.
