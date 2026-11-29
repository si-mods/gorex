---
name: MOD-018
description: "First-principles lifecycle architecture, deterministic exec environment, and explicit agent startup handshake extending MOD-017. Use when changing lifecycle state transitions, agent launching, handshake wrappers, gorex delegate, gorex wait, or client lifecycle adoption."
metadata:
  created: "2026-11-29"
  updated: "2026-11-29"
---

# MOD-018: First-principles lifecycle architecture and agent startup handshake

Status: proposal.

This doc records the first-principles architecture for managed tabs and processes in GoRex and adds two mechanisms to [`MOD-017`](MOD-017-lifecycle.md): a deterministic non-login execution environment and an explicit out-of-band agent startup handshake. [`MOD-017`](MOD-017-lifecycle.md) remains the wire contract for `gorex.lifecycle.*` and `gorex.lifecycle_changed`. This doc refines how the server drives [`MOD-017`](MOD-017-lifecycle.md) transitions, replaces screen-scraping readiness checks with agent-side acknowledgments, and orders the remaining work after [`MOD-017`](MOD-017-lifecycle.md) Phase 1 (`#1298`). It extends [`MOD-001`](MOD-001-osc-7501.md), [`MOD-005`](MOD-005-client-prompts.md), [`MOD-010`](MOD-010-agent-launchers.md), [`MOD-016`](MOD-016-peer-delegation.md), [`MOD-017`](MOD-017-lifecycle.md), and [`DSK-016`](DSK-016-agent-pane-highlight.md).

## Problem

Phase 1 of [`MOD-017`](MOD-017-lifecycle.md) (`#1298`) added `Server.lifecycles` in `internal/rex/lifecycle.go`, pre-`ready` tab rollback, `handoff.Lifecycles` in `internal/rex/upgrade.go`, and `eventLifecycle` entries in `internal/rex/journal.go`. Field work on 2026-11-29 exposed seven architectural deviations between the current implementation and reliable multi-agent operation:

1. **The server infers `ready` from echo and screen scraping.** In `internal/rex/delegate.go`, `waitTUIReadyWith`, `dismissNoticesWith`, `waitPromptEchoWith`, `promptAppearedOnScreen`, and `submitPromptWith` guess TUI readiness from quiet timers (`delegateReadyQuiet`, `delegateReadyFallbackQuiet`), prompt glyphs (`❯`, `›`, `>`), modal regexes (`dismissHint`), 24-rune squashed screen diffs, and output byte allowances (`promptEchoAllowance`). On 2026-11-29, `#1285` recurred when TUI redraw timing shifted. In `omp`, retry pastes ran before the input loop acknowledged the first turn and left three stacked prompt cards in the `omp` input box.
2. **The CLI composes lifecycle state and cleanup.** In `internal/cli/delegate.go`, `delegateCmd` starts remote sessions with `Keep: true` and `Async: true`, `waitDelegateSubscribed` polls `c.DelegateResult` on a `2 s` ticker next to `c.Events()`, and the CLI calls `c.Kill` after completion when `--keep` is false. In `internal/cli/run_cmd.go`, `waitCmd` polls `c.List()` every `100 ms` and calls `c.Capture` for `--contains`. When the CLI disconnects, client-side cleanup never runs and state observation stops.
3. **Agent startup runs through an interactive login shell.** In `internal/rex/agents_unix.go`, `agentCommandWithArgs` wraps every agent binary in `<shell> -lic 'exec <path> "$@"'`. In `internal/rex/agents_windows.go`, `windowsAgentCommandWithArgs` wraps binaries in `pwsh -Command` without `-NoProfile`. Login rc files rewrite `PATH` and print banners into the PTY before the agent starts. On 2026-11-29, a test placed a fake `omp` first on `PATH`, `zsh -lic` ran `path_helper` and `~/.zshrc`, and the child executed the real `omp` binary instead.
4. **Layout placement and process startup mix into one pseudo-transaction.** In `internal/rex/lifecycle.go`, `Server.spawnLifecycle` starts PTYs via `Server.create` and commits the `layout.Tab` via `Server.change` before the agent initializes. Before `#1298`, prompt delivery failures left half-created live tabs in the project sidebar. Even with `#1298` rollback, layout subscribers see a tab appear during `spawning` and vanish seconds later when startup fails.
5. **Callers supply no external task identity.** `Server.doDelegate` in `internal/rex/delegate.go` mints `"del-" + newDelegateUUID()` on the server. `delegateCmd` in `internal/cli/delegate.go` exposes no `--id` or `--owner`. `Host.newWindow` in `ios/GoRex/Rex/Host.swift` calls `session.new_window` with no idempotency key. Any retry after a dropped connection spawns a second tab and a second agent process.
6. **Lifecycle records stay unreachable on the wire.** Before `#1298`, `Server.delegates` lived only in server memory and disappeared on `gorex server upgrade`. After `#1298`, `Server.lifecycles` survives upgrades in `handoff.Lifecycles`, yet `internal/rex/proto.go` exposes no `"lifecycle.*"` ops and `internal/rexapi/` registers no `gorex.lifecycle.*` methods or `gorex.lifecycle_changed` events.
7. **Coordinators scrape panes and close tabs by hand.** During the 2026-11-29 wave, the coordinator could not subscribe to `gorex.lifecycle_changed` or call `gorex.lifecycle.reap`. The coordinator polled `gorex capture` to detect finished turns and called `gorex kill` and `tab.close` manually to remove completed tabs.

## Goal

- Ground all lifecycle mechanics in seven explicit axioms and three separate sources of truth (layout, process, lifecycle).
- Advance `awaiting_prompt → ready` and `busy → idle` for wrapped agents solely from out-of-band agent wrapper acknowledgments, demoting screen probing to a deprecated fallback for unwrapped binaries.
- Launch managed agent processes directly by resolved absolute path with an explicit environment snapshot and no login shell.
- Enforce seven testable invariants covering idempotency, `ready` guarantees, `failed` compensation, layout compare-and-swap failures, `tookOver` protection, non-forced worktree removal, and `gorex server upgrade`.
- Sequence the implementation after [`MOD-017`](MOD-017-lifecycle.md) Phase 1 into five ordered phases: fixed exec environment, Phase 2 events and `wait`, `omp` and `claude` wrappers first, Phase 3 reaper, and client adoption.

## Non-goals

- Renaming or breaking any method, state value, or JSON field defined in [`MOD-017`](MOD-017-lifecycle.md).
- Removing login shells from interactive human shell tabs (`kind: "shell"` with empty `command` still starts `-zsh` or `pwsh` as terminal emulators do).
- Adding OS-level filesystem sandboxes for `--mode read-only` ([`MOD-016`](MOD-016-peer-delegation.md)).
- Running distributed transactions across multiple GoRex hosts ([`MOD-002`](MOD-002-projects.md)).

## Design

### Behavior

1. **Deterministic spawn.** A caller sends `gorex.lifecycle.spawn` with a caller-owned `(owner, id)` key. The server validates `dir` via `rex.VolumePath`, resolves the agent executable path against its captured `ExecEnvSnapshot`, reserves `(owner, id)`, commits the tab in `layout.Store` in one compare-and-swap revision, and executes `gorex -agent-wrap <agent>` directly without a login shell.
2. **Out-of-band startup handshake.** Before `fork/exec`, the server creates a dedicated pipe, mints `GOREX_LIFECYCLE_ID`, and passes `GOREX_LIFECYCLE_FD` (Unix) or `GOREX_LIFECYCLE_PIPE` (Windows) to the child. The wrapper configures the agent's hooks, records `agent_session`, and writes `ready` on the pipe right before the TUI enters its input loop.
3. **Authoritative state transitions.** For wrapped agents, only a valid `ready` message on the pipe advances `awaiting_prompt → ready` (after turn-1 prompt acceptance when `prompt` is non-empty). At the end of each turn, the wrapper writes `idle`. On process exit, the wrapper writes `exit` with the child exit status.
4. **Pre-`ready` compensation.** If validation, layout compare-and-swap, `fork/exec`, the startup handshake, or turn-1 prompt delivery fails, the server stores non-empty diagnostic output in `raw_capture`, unlinks the created leaves from `layout.Store`, kills every process that `spawn` started, and marks the record `failed` with `rolled_back: true`.
5. **Race-free event waiting.** `gorex wait -s <id> --status <state>` registers its event subscription before reading `gorex.lifecycle.get`, matching the register-then-recheck pattern used by `Gateway.openPerform` in `internal/rexapi/perform.go`. It returns immediately once the lifecycle reaches the target milestone or exits non-zero at once on `failed` or premature `closed`.
6. **Safe close and reap.** `gorex.lifecycle.close` and `gorex.lifecycle.reap` unlink panes in one batch commit, terminate processes outside `applyMu`, refuse to reap panes a human took over (`took_over_at` set) unless `force: true`, and never pass `--force` to `git worktree remove`.

### Model

#### 1. Axioms

Seven first-principles facts govern every rule in this document:

1. **A process and a layout are two different lives.** The OS kernel owns the PTY and process (`startPTY`, `kill`, and `wait` in `internal/rex/pty_unix.go` and `internal/rex/pty_windows.go`). The GoRex server owns the layout tree (`layout.Store`, replaced atomically in `Server.change` in `internal/rex/layout_apply.go`). Their only stable runtime link is `pid`, paired with the server's `sid` on the PTY master descriptor.
2. **Irreversible operations cannot roll back.** Process `fork/exec`, writing bytes to a TUI (`ss.pasteFromActor`, `ss.write`), and running `git worktree remove` change external kernel, process, or filesystem state. The server can only compensate for them (kill processes, close tabs, save `raw_capture`, or preserve dirty worktrees), never roll them back.
3. **Only the layout is transactional.** `layout.Store` supports compare-and-swap revisions on the store (`Server.layoutRev`) and on each tab (`layout.Tab.Rev`). Process creation and TUI I/O are not transactional and never execute under `applyMu`.
4. **State is either observed or notified.** Sampling (`sampleTUI`, `c.List()`, screen text probes) leaves blind windows between reads and misinterprets intermediate frames. Notifications (kernel `wait`, handshake pipe acks, `gorex.lifecycle_changed` events) have no sampling window.
5. **Caller identity must be supplied by the caller.** Server-generated IDs (`"del-" + newDelegateUUID()`) are lost whenever a connection drops before the response arrives. Idempotency across retries is impossible without a caller-supplied `(owner, id)` key.
6. **A login shell is implicit code.** Launching through `zsh -lic` runs `/etc/zprofile`, `~/.zprofile`, and `~/.zshrc`, which rewrite `PATH` and environment variables on every spawn. Identical spawn requests can therefore run different binaries (as observed when `zsh -lic` replaced a test's fake `omp` on `PATH` with the system `omp`).
7. **User data outranks tidiness.** A git worktree or branch can hold the user's only copy of uncommitted edits, untracked files, or unmerged commits. Automatic forced worktree or branch deletion can destroy user work and must never run.

#### 2. Three sources of truth

GoRex partitions runtime state across three owners with separate persistence and mutation rules:

| Source of truth | Owner | Persistence | Mutation rule |
| --- | --- | --- | --- |
| **Layout** | Server layout engine (`layout.Store` in `internal/rex/layout_apply.go`) | `layout.json`, `eventLayout` in `layout.jsonl` (`internal/rex/journal.go`), and `handoff.Layout` (`internal/rex/upgrade.go`) | Atomic compare-and-swap (`Server.layoutRev` and `layout.Tab.Rev`) inside `Server.change` conserving `localSIDs` |
| **Process** | OS kernel (`pty` in `internal/rex/pty_unix.go` and `internal/rex/pty_windows.go`, linked by `pid`) | Not persistable across crash or reboot. Live descriptors pass across in-place `gorex server upgrade` via `handoff.Sessions` | Compensate only (`p.hangup`, `p.kill`, `Server.endAll`, `p.wait`) outside `applyMu` |
| **Lifecycle** | Server registry (`Server.lifecycles` under `Server.lifecycleMu` in `internal/rex/lifecycle.go`) | Append-only `eventLifecycle` in `layout.jsonl`, `handoff.Lifecycles` on upgrade, and 24-hour / 1,000-entry tombstones | Monotonic event-driven transitions (`Lifecycle.Seq`, `Server.setLifecycleState`) driven by kernel and handshake notifications |

Clients never synthesize or compose lifecycle state locally. Every client reads `Server.lifecycles` and subscribes to `gorex.lifecycle_changed`.

#### 3. Target state machine and transition edges

The state machine advances along `pending` → `spawning` → `awaiting_prompt` → `ready` → `busy` ⇄ `idle` → `closing` → `closed`. Pre-`ready` failures (`pending`, `spawning`, `awaiting_prompt`) transition to `failed` with full compensation (`rolled_back: true`). Post-`ready` failures (`busy`) transition to `failed` without removing the tab (`rolled_back: false`).

Each edge has one authoritative writer, persisted evidence, and an explicit compensation action:

| Edge | Named trigger | Writer | Evidence kept on `Lifecycle` and `layout.jsonl` | Compensation |
| --- | --- | --- | --- | --- |
| `∅ → pending` | `gorex.lifecycle.spawn` validated and `(owner, id)` reserved | `Server.lifecycleSpawn` (`internal/rex/lifecycle.go`) | `id`, `owner`, `principal`, `spec_hash`, `created_at`, `seq = 1` | None (no tab and no process exist yet) |
| `pending → spawning` | Atomic layout compare-and-swap commits workspace and `layout.Tab` | `Server.spawnLifecycle` after `Server.change` | `project_id`, `space`, `tab_id`, leaf `pane_ids` and `sid`s, `exec_env_hash` | If `Server.change` fails, `Server.endAll` kills all started PTYs and moves to `failed` |
| `spawning → awaiting_prompt` | `fork/exec` succeeded for all panes and handshake pipe opened | `Server.spawnLifecycle` / `Server.driveLifecycleStartup` | `panes[i].pid`, `panes[i].resolved_path`, `panes[i].command`, `turn` (`0` or `1`) | On any partial `fork/exec` error, `Server.endAll` kills earlier panes and `rollbackLifecycle` unlinks the tab |
| `awaiting_prompt → ready` | Agent wrapper writes `ready` ack on handshake pipe (and turn-1 prompt accepted when `prompt != ""`) | `Server.readLifecycleHandshake` (`internal/rex/lifecycle_handshake.go`) | `agent.id`, non-empty `agent.agent_session`, primary `pid` verified, `rolled_back = false` | Commit boundary crossed. Later failures keep the tab open |
| `ready → busy` | Initial `prompt` active on turn 1 (`substatus: "blocked"` when awaiting human input) | `Server.driveLifecycleStartup` / `Server.readLifecycleHandshake` | `turn = 1`, `prompt`, `substatus`, `agent.transcript_offset` | None |
| `ready → idle` | Spawn had empty `prompt` and agent or shell awaits input | `Server.driveLifecycleStartup` | `turn = 0`, `updated_at` (starts `ttl_ms` idle timer when `ttl_ms > 0`) | None |
| `busy → idle` | Agent wrapper writes `idle` at end of turn (or shell foreground PGID returns) | `Server.readLifecycleHandshake` (fallback: `Server.lifecycleTurnDone`) | `result`, `agent.transcript_offset`, `substatus = ""`, `updated_at` | When synchronous `!keep` applies, server initiates `closing` |
| `idle → awaiting_prompt` | `gorex.lifecycle.send` submits warm turn `N > 1` | `Server.lifecycleSend` | `turn = N`, `turnHash`, `prompt` | Warm prompt failure with live TUI returns to `idle` with `error` set (no tab rollback) |
| `awaiting_prompt → busy` | Warm turn `N > 1` accepted by wrapper `busy` ack | `Server.lifecycleSend` / `Server.readLifecycleHandshake` | `turn = N`, `substatus = ""` | None |
| `ready \| busy \| idle → closing` | `gorex.lifecycle.close`, `reap`, UI `tab.close`/`pane.close`, or clean primary exit | `Server.lifecycleClose`, `Server.lifecycleReap`, `Server.lifecycleClosingPanes` | `previous_state`, `took_over_at` verified, `keep_branch` | Refuses with `taken_over` conflict when `took_over_at` is non-zero and `force` is false |
| `closing → closed` | All lifecycle PTYs waited by kernel and unlinked from `layout.Store` | `Server.lifecycleClose`, `Server.lifecycleClosedPanes`, `Server.lifecyclePaneExited` | `panes[i].exited = true`, `panes[i].exit_code`, `branch`, optional `error_code = "worktree_kept"` + `raw_capture` | Dirty worktrees stay on disk with git output recorded |
| `pending \| spawning \| awaiting_prompt → failed` | Validation error, CAS failure, `fork/exec` error, early exit, or handshake timeout/error | `Server.failLifecycle` / `Server.rollbackLifecycle` | `rolled_back = true`, `error_code`, `error`, non-empty `raw_capture` (`<= 16 KiB`) | Unlink lifecycle leaves and empty `Tab` in `Server.change`, kill all started processes via `Server.endAll` |
| `busy → failed` | Primary process exits non-zero (`exit` ack `code != 0` or `watchExit`) or `cancel_on_deadline` | `Server.readLifecycleHandshake` / `Server.lifecyclePrimaryAgentExited` | `rolled_back = false`, `error_code`, `error`, `panes[0].exit_code`, non-empty `raw_capture` | Tab stays open for user inspection unless `cancel_on_deadline` closed it |

While an agent is in `busy`, interactive client prompts (`client_prompt_requested` in `internal/rexapi/prompts.go`) set `substatus: "blocked"` until answered via `client.reply`, whereas non-blocking client actions (`client_perform_requested` such as `url.open` in `internal/rexapi/perform.go`) run orthogonally without changing lifecycle state.

#### 4. Agent startup handshake

The handshake replaces terminal screen guessing with an explicit control pipe between `Server` and a built-in wrapper entrypoint (`gorex -agent-wrap <agent> -- <abs-path> [args...]`, following the same single-binary helper pattern as `gorex -session-exec` in `internal/rex/sessionexec.go`).

##### Pipe transport and environment variables

- Before starting the primary agent PTY, `Server.spawnLifecycle` generates `GOREX_LIFECYCLE_ID` (`<owner>/<id>#<128bit-nonce>`) and creates a unidirectional pipe.
- On Unix (`internal/rex/pty_unix.go` and `internal/rex/sessionexec.go`), `startPTY` passes the pipe write end in `exec.Cmd.ExtraFiles` as file descriptor `3`, keeps descriptor `3` open across `closeOnExecAll` and `SessionExecMain`, and sets `GOREX_LIFECYCLE_ID` and `GOREX_LIFECYCLE_FD=3` in the child environment.
- On Windows (`internal/rex/pty_windows.go`), the server opens a private named pipe `\\.\pipe\gorex-lifecycle-<128bit-hex>` restricted to the current user SID with `PIPE_REJECT_REMOTE_CLIENTS`, and sets `GOREX_LIFECYCLE_ID` and `GOREX_LIFECYCLE_PIPE` in the child environment.
- Inside the wrapper, `GOREX_LIFECYCLE_FD` is marked close-on-exec before spawning user tools, and agent hook scripts invoke `gorex -lifecycle-ack <event>` to emit structured frames over the inherited descriptor or named pipe.

##### Handshake wire messages

`Server.readLifecycleHandshake` (`internal/rex/lifecycle_handshake.go`) reads newline-delimited JSON frames (max `4 KiB` per line) and verifies `lifecycle_id` against the spawn nonce:

| Message `event` | When wrapper writes it | Required fields | Server transition and action |
| --- | --- | --- | --- |
| `ready` | Right before entering the TUI input loop, after hooks and session storage initialize | `event`, `lifecycle_id`, `pid`, `agent`, `agent_session` | Records `agent_session` and `pid`. Moves `awaiting_prompt → ready → idle` when `prompt == ""`, or begins turn-1 delivery when `prompt != ""` |
| `busy` | When turn `turn` starts processing the submitted prompt | `event`, `lifecycle_id`, `turn`, `agent_session` | Confirms prompt receipt without screen echo checks. Moves `awaiting_prompt → ready → busy` (turn 1) or `awaiting_prompt → busy` (turn > 1) |
| `idle` | At the end of each turn when the agent returns to input wait | `event`, `lifecycle_id`, `turn`, `agent_session`, optional `result` | Runs one final `pollTranscriptOnce` read for assistant text and transitions `busy → idle` |
| `exit` | In the wrapper exit handler right after `wait` on the agent child | `event`, `lifecycle_id`, `code`, optional `error`, `agent_session` | Stores exit code and wrapper stderr diagnostic. Drives `failed` (`rolled_back: true` pre-`ready`, `false` post-`ready`) or `closing → closed` |

##### Per-agent wrappers

GoRex provides five wrapper drivers in `internal/rex/agent_wrap.go`:

1. **`claude` (`wrap-claude`):** Pre-allocates `--session-id <uuid>` (or forwards `--resume <id>`), injects ephemeral `--settings` hook entries (`SessionStart`, `UserPromptSubmit`, `Stop`) pointing to `gorex -lifecycle-ack`, and executes `<abs-claude-path>` directly. `SessionStart` writes `ready` with `pid` and `agent_session`. `UserPromptSubmit` writes `busy`. `Stop` writes `idle`. The wrapper supervisor writes `exit` with the process exit code when `claude` exits.
2. **`omp` (`wrap-omp`):** Passes a bundled GoRex lifecycle extension (`session_start`, `agent_start`, `agent_end`) to `<abs-omp-path>`. The extension writes `ready` with `agent_session` only after the TUI editor mounts and binds input keys, eliminating the 2026-11-29 race that stacked three prompt cards in the `omp` input area. `agent_start` writes `busy`, `agent_end` writes `idle`, and the wrapper supervisor writes `exit` on termination.
3. **`agy` (`wrap-agy`):** Attaches `SessionStart` and turn-completion hooks calling `gorex -lifecycle-ack`, suppresses first-run modal notices via non-interactive config flags, and executes `<abs-agy-path>`. `SessionStart` writes `ready` with the conversation UUID once input is ready, the turn-end hook writes `idle`, and the wrapper supervisor writes `exit` on termination.
4. **`codex` (`wrap-codex`):** Launches `<abs-codex-path>` with a `--config` `notify` hook invoking `gorex -lifecycle-ack idle`. The wrapper watches the newly created rollout JSONL in `<CODEX_HOME>/sessions` for `session_meta` (`payload.id`) paired with bracketed-paste activation (`?2004h`) to write `ready` with `agent_session`, writes `idle` from the `notify` hook on `task_complete`, and writes `exit` when `codex` terminates.
5. **`devin` (`wrap-devin`):** Injects `DEVIN_SESSION_STORE=files`, executes `<abs-devin-path>`, watches `<sessions>/<id>/log.jsonl` creation plus TUI input initialization to write `ready` with `<id>` as `agent_session`, writes `idle` when `turn_end` or `done` flushes to `log.jsonl`, and writes `exit` when `devin` terminates.

##### Failure modes when a wrapper is absent or silent

- **Missing or silent ack on a wrapped agent:** Once an agent's wrapper is enabled, the server trusts **only** handshake messages for that agent. If the child exits early, closes the handshake pipe before writing `ready`, or hits `ready_timeout` (`20 s` or `deadline`), `Server.rollbackLifecycle` transitions `awaiting_prompt → failed` (`error_code: "handshake_failed"` or `"handshake_timeout"`, `rolled_back: true`), kills the process group, removes the created tab, and saves `raw_capture`. The server never sends blind Escape or Return keys.
- **Unwrapped agent fallback:** When `spawn` launches an agent whose wrapper has not shipped yet or a custom third-party binary, the server sets `Lifecycle.Substatus = "deprecated_probing"`, logs one deprecation notice, and runs `waitTUIReadyWith` and `deliverPromptWith` (`internal/rex/delegate.go`) with full pre-`ready` rollback on failure. When the caller sets `require_handshake: true` on `gorex.lifecycle.spawn`, any unwrapped agent fails immediately at `pending → failed` (`error_code: "wrapper_missing"`, `rolled_back: true`) before creating a PTY or layout tab.

#### 5. Execution environment

Managed agent spawns remove login-shell indirection from `internal/rex/agents_unix.go` and `internal/rex/agents_windows.go`:

- **Direct execution by absolute path:** `Server.spawnLifecycle` resolves the binary once using `findExecutableInDirs` (Unix) or `findWindowsTool` (Windows) over the effective `PATH` slice, stores the resolved path in `LifecyclePane.ResolvedPath`, and passes `[/path/to/gorex, "-agent-wrap", agentID, "--", resolvedPath, ...args]` directly to `startPTY`. Neither `zsh -lic` nor `pwsh` profile scripts run. On Windows, `.cmd` shims created by `npm` execute through `%SystemRoot%\System32\cmd.exe /d /s /c` (`/d` disables `AutoRun` registry commands).
- **Controlled `ExecEnvSnapshot`:** When the server starts (and on explicit `gorex server reload-env`), `Server.captureExecEnv` (`internal/rex/execenv.go`) captures one immutable base environment snapshot containing `HOME`, `USER`, `LOGNAME`, `SHELL`, `LANG`, `LC_*`, `TMPDIR`, `SSH_AUTH_SOCK`, proxy variables, XDG and AppData roots, deterministic tool directories (`agentSearchDirs` and `windowsAgentDirs`), and AI provider variables (`ANTHROPIC_*`, `OPENAI_*`, `GEMINI_*`, `GOOGLE_*`, `CLAUDE_CONFIG_DIR`, `CODEX_HOME`, `DEVIN_*`).
- **Deterministic per-spawn layering:** Each `spawn` constructs its child environment in strict precedence order: (1) server `ExecEnvSnapshot`, (2) caller `LifecycleSpawn.Env` overrides (so a caller's prepended `PATH` entry always stays first), (3) per-agent cleanups from `buildDelegateLaunch` (removing `CLAUDECODE`, `CLAUDE_CODE_ENTRYPOINT`, `CLAUDE_CODE_SSE_PORT`), and (4) `GOREX_SERVER`, `GOREX_SESSION`, `GOREX_LIFECYCLE_ID`, and `GOREX_LIFECYCLE_FD` or `GOREX_LIFECYCLE_PIPE`.
- **Captured metadata and secret redaction:** `handoff.ExecEnv` (`internal/rex/upgrade.go`) carries the base `ExecEnvSnapshot` across `gorex server upgrade` so an upgrade never mutates `PATH` mid-wave. Each `Lifecycle` stores `exec_env_hash` (`sha256` over sorted `KEY=VALUE` entries with secret values hashed per key) and `panes[i].resolved_path` in `Server.lifecycles` and `layout.jsonl`. Raw secret values (`*_KEY`, `*_TOKEN`, `*_SECRET`, `*_PASSWORD`, `*_AUTH*`) are never persisted in `Lifecycle`, `layout.jsonl`, or events.
- **Why non-reproducible spawns disappear:** Binary lookup (`findExecutableInDirs`) and kernel `execve` consume the exact same `PATH` slice. User shell dotfiles cannot reorder `PATH`, print motd text into the PTY buffer before TUI startup, or hang on interactive shell prompts, and test doubles placed in `LifecycleSpawn.Env` run deterministically on every host.

#### 6. Invariants

Seven invariants hold across all lifecycle operations and have direct automated tests:

1. **`spawn(owner, id)` is idempotent, and a spec change returns conflict:** Calling `gorex.lifecycle.spawn` again with the same `(owner, id)` and identical `spec_hash` returns `created: false` and the existing `Lifecycle` (`tab_id`, `pane_ids`, `pid`). Calling `spawn` with the same `(owner, id)` and a different `spec_hash` returns `idempotency_conflict` (HTTP 409) without starting a process or modifying `layout.Store`.
2. **`ready` implies the tab is present and primary `agentSession` is non-empty:** For every lifecycle of `kind: "agent"` in `ready`, `busy`, or `idle`, `find(st, "", rec.PrimarySID())` succeeds in `layout.Store`, `rec.TabID` exists in its workspace, and `rec.Agent.AgentSession` is non-empty.
3. **`failed` before `ready` leaves no tab of that lifecycle in the layout and keeps non-empty `raw_capture`:** For every lifecycle in `failed` with `rolled_back == true`, zero `pane_ids` of that lifecycle remain in `layout.Store`, any empty `Tab` created by that `spawn` is removed, every started `pid` has exited, and `rec.RawCapture` is non-empty (populated from `sessionPlainText` and wrapper stderr, or from the structured server failure reason when failure occurs prior to PTY output).
4. **Any layout compare-and-swap failure kills every process already started:** Whenever `Server.change` fails (`res.Code != ""`) during `spawnLifecycle`, `killMade` calls `Server.endAll` on all sessions in `a.made` and reaps their `pid`s before `spawnLifecycle` records `failed` (`error_code: "layout_conflict"`). Zero orphan sessions remain in `Server.sessions`.
5. **`close` is idempotent, and `reap` never touches `tookOver` panes:** Calling `gorex.lifecycle.close` on a `closed` or `failed` lifecycle returns the terminal tombstone without error or layout mutation. Neither `gorex.lifecycle.reap` nor `Server.reapLoop` ever closes or signals a lifecycle with non-zero `took_over_at` (or pane `AgentActor.TookOverAt`) unless `force: true` is passed, reporting skipped IDs in `skipped_taken_over`.
6. **Worktree removal never passes `--force`, and failure keeps `worktree_kept` plus reason:** `lifecycleRemoveWorktree` invokes `git worktree remove -- <top>` without `--force` and never deletes git branches. When git refuses removal because of modified, untracked, or locked files, the directory stays on disk and the `closed` record stores `error_code: "worktree_kept"`, `error` with the reason, and git's output in `raw_capture`.
7. **After `gorex server upgrade`, `(owner, id)`, `tab_id`, `pane_ids`, and `pid`s are unchanged:** Across `Server.upgrade` and `Resume` (`internal/rex/upgrade.go`), every active lifecycle retains its exact `(owner, id)`, `TabID`, `Panes[i].PaneID`, `Panes[i].SID`, `Panes[i].PID`, `Agent.AgentSession`, `Agent.TranscriptOffset`, `ExecEnvSnapshot`, and live handshake pipe descriptor.

### Code

| Path | Symbols added or updated | Role |
| --- | --- | --- |
| `internal/rex/execenv.go` | `ExecEnvSnapshot`, `Server.captureExecEnv`, `Server.reloadExecEnv`, `execEnvHash` | Captures base environment once, layers per-spawn `Env`, redacts secrets, and computes `exec_env_hash` |
| `internal/rex/agent_wrap.go` | `AgentWrapMain` (`-agent-wrap`), `LifecycleAckMain` (`-lifecycle-ack`), `wrapClaude`, `wrapOmp`, `wrapAgy`, `wrapCodex`, `wrapDevin` | Runs resolved agent binaries directly without a login shell and emits `ready`, `busy`, `idle`, and `exit` |
| `internal/rex/lifecycle_handshake.go` | `handshakePipe`, `Server.openHandshakePipe`, `Server.readLifecycleHandshake` | Manages Unix `ExtraFiles` fd `3` and Windows named pipe reads with nonce validation and `4 KiB` line bounds |
| `internal/rex/lifecycle.go` | `Lifecycle.ExecEnvHash`, `LifecyclePane.ResolvedPath`, `LifecycleSpawn.Env`, `LifecycleSpawn.RequireHandshake`, `LifecycleClose.RemoveWorktree`, `Server.reapLoop` | Drives handshake-first state machine, guarantees non-empty `RawCapture` on `failed`, and runs TTL sweeps |
| `internal/rex/agents_unix.go`, `internal/rex/agents_windows.go` | `resolveAgentExecutable`, `directAgentCommand` | Replaces `zsh -lic` and `pwsh -Command` profile wrappers for managed lifecycles |
| `internal/rex/pty_unix.go`, `internal/rex/pty_windows.go`, `internal/rex/sessionexec.go` | `sessionSpawn.handshakeFD`, `closeOnExecExcept`, `SessionExecMain` | Preserves handshake fd `3` across Unix `fork/exec` and `-session-exec` user drops |
| `internal/rex/upgrade.go` | `handoff.ExecEnv`, `lifecycleState.HandshakeFD`, `lifecycleState.HandshakePipe` | Transfers captured `ExecEnvSnapshot` and live handshake descriptors across `gorex server upgrade` |
| `internal/rex/proto.go`, `internal/rex/events.go` | `CapabilityLifecycle`, `"lifecycle.*"` ops, `Event.Lifecycle` | Exposes lifecycle requests and edge-triggered `gorex.lifecycle_changed` events on the session server |
| `internal/rexapi/lifecycle.go` | `methodLifecycleSpawn`, `methodLifecycleSend`, `methodLifecycleGet`, `methodLifecycleList`, `methodLifecycleMove`, `methodLifecycleClose`, `methodLifecycleReap` | Registers Rex API feature `"gorex.lifecycle"` (version 1) and publishes `gorex.lifecycle_changed` |
| `internal/cli/delegate.go`, `internal/cli/run_cmd.go`, `internal/cli/lifecycle.go` | `delegateCmd`, `waitCmd`, `lifecycleCmd` | Adds `--id`, `--owner`, `--ttl`, event-driven `wait --status`, and `gorex lifecycle` subcommands |
| `ios/GoRex/Rex/Host.swift` | `Host.lifecycleFeature`, `Host.newWindow`, `Host.apply(_:)` | Sends client UUID idempotency keys to `gorex.lifecycle.spawn` and handles `gorex.lifecycle_changed` |

## Alternatives

- **Keep `zsh -lic` and prepend the binary's directory to `PATH`:** Rejected. `/etc/zprofile` (`path_helper` on macOS) and `~/.zshrc` reorder `PATH` after inheriting the parent environment, print shell banners into the PTY, and execute arbitrary user hooks on every spawn.
- **Send handshake messages in-band over PTY stdout via OSC 7501:** Rejected. PTY stdout mixes program output, child stderr, shell warnings, and Windows ConPTY cursor rewrites. An out-of-band pipe descriptor (`GOREX_LIFECYCLE_FD` or `GOREX_LIFECYCLE_PIPE`) cannot collide with terminal output or be forged by pasted text.
- **Defer `layout.Tab` creation until `ready` instead of pre-`ready` compensation:** Rejected. Unattached sessions violate `localSIDs` conservation in `internal/rex/layout_apply.go` and hide starting tabs from callers using `wait_until: "spawning"`. Single-commit placement plus deterministic pre-`ready` rollback preserves layout invariants at every step.
- **Write standalone shell wrapper scripts into `GOREX_DIR`:** Rejected. Subcommands inside the `gorex` executable (`-agent-wrap` and `-lifecycle-ack`) avoid stale files on disk, work identically on macOS, Linux, and Windows, and upgrade atomically with the binary.

## Security

- The handshake channel opens no TCP or LAN listener. On Unix it uses an anonymous kernel `pipe` inherited only by the spawned wrapper via `ExtraFiles`. On Windows it uses a local named pipe with a 128-bit random name, `PIPE_REJECT_REMOTE_CLIENTS`, and a DACL restricted to the server user's SID.
- `Server.readLifecycleHandshake` checks the per-spawn random nonce in `GOREX_LIFECYCLE_ID` and enforces a `4 KiB` maximum line size.
- Direct execution without `zsh -lic` removes shell interpolation and dotfile code execution from automated spawns.
- `execEnvHash` redacts secret values (`*_KEY`, `*_TOKEN`, `*_SECRET`, `*_PASSWORD`, `*_AUTH*`) before writing `Lifecycle` or `layout.jsonl`, and `LifecycleSpawn.Env` is restricted to authenticated callers holding command-execution permission on the host.
- `rex.VolumePath` validates all `dir` and git worktree paths prior to `os.Stat` (`internal/rex/projects.go`).

## Migration

### Relationship to [`MOD-017`](MOD-017-lifecycle.md) and ordered work plan

[`MOD-017`](MOD-017-lifecycle.md) stays the wire protocol contract. `MOD-018` adds the controlled execution environment and startup handshake under that contract, and re-orders the post-`#1298` implementation into five stages so foundational causes land first:

1. **Fixed exec environment:** Ship `ExecEnvSnapshot` (`internal/rex/execenv.go`), `handoff.ExecEnv` (`internal/rex/upgrade.go`), `LifecycleSpawn.Env`, and direct non-login binary execution (`internal/rex/agents_unix.go`, `internal/rex/agents_windows.go`).
2. **Phase 2 events and `wait`:** Expose `"lifecycle.*"` ops (`internal/rex/proto.go`), `gorex.lifecycle.*` and `gorex.lifecycle_changed` (`internal/rexapi/lifecycle.go`), `gorex lifecycle` CLI commands, and subscribe-before-get `gorex wait --status` (`internal/cli/run_cmd.go`) so callers stop polling and scraping.
3. **Handshake pipe and `omp` + `claude` wrappers first:** Land `GOREX_LIFECYCLE_FD` / `GOREX_LIFECYCLE_PIPE` (`internal/rex/lifecycle_handshake.go`) and `gorex -agent-wrap` (`internal/rex/agent_wrap.go`) for `omp` and `claude` first (Step 3a), eliminating `#1285` and stacked `omp` prompt cards, followed by `agy`, `codex`, and `devin` (Step 3b).
4. **Phase 3 reaper and `delegate` CLI cutover:** Migrate `internal/cli/delegate.go` onto `gorex.lifecycle.*` (`--id`, `--owner`, `--ttl`), enable `Server.reapLoop` (`60 s` TTL sweep skipping `took_over_at`), and gate worktree removal on explicit `remove_worktree: true`.
5. **Client adoption:** Migrate `ios/GoRex/Rex/Host.swift`, the desktop quick launcher, and external coordinators onto `gorex.lifecycle.spawn` and `gorex.lifecycle_changed`.

### Component delta: what changes and what stays

- **`delegate` (`internal/rex/delegate.go` and `internal/cli/delegate.go`):**
  - *Changes:* `internal/cli/delegate.go` adds `--id`, `--owner`, and `--ttl`, routes through `gorex.lifecycle.spawn`, `send`, and `get` when `CapabilityLifecycle` is present, waits on `gorex.lifecycle_changed` instead of the `2 s` `DelegateResult` ticker in `waitDelegateSubscribed`, and lets the server close `!keep` tabs instead of calling `c.Kill` from the client. `internal/rex/delegate.go` bypasses `waitTUIReadyWith`, `dismissNoticesWith`, and `waitPromptEchoWith` for wrapped agents, retaining them only behind `substatus: "deprecated_probing"`.
  - *Stays:* Existing CLI flags (`--agent`, `--dir`, `--name`, `--mode`, `--session`, `--resume`, `--result`, `--async`, `--keep`, `--timeout`, `--cancel-on-timeout`, `--json`), `delegateOutput` JSON fields, `agentTranscript` assistant-text parsing (`internal/rex/delegate_transcript.go`), and legacy `"delegate*"` wire ops for older CLIs.
- **`lifecycle.go` (`internal/rex/lifecycle.go`):**
  - *Changes:* `LifecycleSpawn` adds `Env`, `RequireHandshake`, and `RemoveWorktree`. `LifecyclePane` adds `ResolvedPath`. `Lifecycle` adds `ExecEnvHash`. `spawnLifecycle` launches agents through `gorex -agent-wrap` with the handshake pipe, enforces handshake-only `ready` for wrapped agents, populates non-empty `RawCapture` on every `failed` path (including pre-PTY errors and wrapper stderr), adds `Server.reapLoop`, defaults `close` to `remove_worktree: false` unless asked, and hands live handshake descriptors across `lifecycleHandoff` and `adoptLifecycles`.
  - *Stays:* `LifecycleState` constants, `Settled()` and `Terminal()`, `(owner, id)` and `spec_hash` idempotency, 24-hour / 1,000-entry tombstones, single-commit `Server.change` placement and `killMade` CAS cleanup, `rollbackLifecycle` leaf-only unlinking, `lifecycleTookOver`, `lifecycleMove`, non-forced `lifecycleRemoveWorktree`, and `layout.jsonl` crash recovery.
- **`wait` (`internal/cli/run_cmd.go`):**
  - *Changes:* When `-s <target>` names a lifecycle ID or managed `sid` on a `CapabilityLifecycle` server, `waitCmd` subscribes to `c.Events()` before calling `gorex.lifecycle.get`, evaluates monotonic lifecycle milestones (`spawning`, `awaiting_prompt`, `ready`, `busy`, `idle`, `closed`) and `--stop-on-blocked`, and exits `ExitFailed` immediately with `error` and `error_code` on `failed` or early `closed`, removing the `100 ms` `c.List()` loop.
  - *Stays:* `--exit`, `--idle`, `--contains`, and `--takeover` (`waitTakeoverCmd`) for unmanaged sessions, `--timeout` and `--json`, and `c.List()` polling against pre-`CapabilityLifecycle` servers.
- **iOS host (`ios/GoRex/Rex/Host.swift`):**
  - *Changes:* Adds `static let lifecycleFeature = "gorex.lifecycle"`. When advertised in `control.features`, `Host.newWindow` and agent quick-launcher taps allocate a client `UUID` per user action and call `gorex.lifecycle.spawn` (`owner: "ios:\(deviceKey)"`, `id: actionUUID`) so reconnects in `HostStore.foreground` and `HostStore.networkChanged` retry idempotently without creating duplicate tabs. `Host.apply(_:)` handles `"gorex.lifecycle_changed"` to update window state and surface pre-`ready` rollback failures through `IOS-034` toasts.
  - *Stays:* `HostConfig`, transports (`system`, `tailnet`, `tailcat`, `ssh`), `SessionView` revision sync, OSC 7501 `ProgramStatus`, `Block.applyAgentActor` and `clearAgentLocal` (`IOS-035`), `Prompt` and `PerformCalls`, Demo Mode (`demoAddWindow`), and `session.new_window` fallback for older hosts.

### Wire and saved-file compatibility ([`docs/irreversible.md`](irreversible.md))

All wire and persistence extensions (`CapabilityLifecycle`, Rex API `"gorex.lifecycle"`, `handoff.ExecEnv`, `lifecycleState.HandshakeFD`, `Lifecycle.ExecEnvHash`, and `LifecyclePane.ResolvedPath`) are additive `omitempty` fields or capability-gated methods. Existing GoRex `0.15` through `0.69.0` builds and Rex Go `1.1+` clients continue operating without breakage.

## Tests

- **Deterministic exec environment (`internal/rex/execenv_test.go`, `internal/rex/agents_test.go`):** Place a fake `omp` executable in a temp directory prepended via `LifecycleSpawn.Env` while `.zshrc` and `.zprofile` in a fake `HOME` overwrite `PATH` and print banner lines. Verify `spawnLifecycle` runs the fake `omp` by absolute path with zero rc output and records `ResolvedPath` and redacted `ExecEnvHash`.
- **Handshake-only `ready` gate (`internal/rex/lifecycle_handshake_test.go`):** Spawn a synthetic wrapped binary that prints `❯ ` and enables `?2004h` immediately, waits `2 s`, and only then writes `ready` on `GOREX_LIFECYCLE_FD` / `GOREX_LIFECYCLE_PIPE`. Verify the lifecycle remains in `awaiting_prompt` until the `ready` frame arrives and rolls back on pipe EOF without `ready`.
- **Wrapper turn framing for `omp` and `claude` (`internal/rex/agent_wrap_test.go`):** Drive `wrap-omp` and `wrap-claude` with fake CLIs that delay editor mount, verifying `ready` fires once, turn-1 prompt delivers once without stacking prompt cards, `idle` transitions `busy → idle`, and `exit` records the exact exit status.
- **Seven invariants suite (`internal/rex/lifecycle_test.go`):**
  - Verify concurrent `spawn(owner, id)` calls create one tab and one `pid`, and mismatched `spec_hash` returns `idempotency_conflict`.
  - Assert every `ready` agent record has its tab in `layout.Store` and non-empty `Agent.AgentSession`.
  - Fault-inject folder missing, `applyHook` CAS conflict, `startPTY` failure, wrapper timeout, and non-zero pre-`ready` exit, asserting zero remaining layout panes, reaped `pid`s, and non-empty `RawCapture`.
  - Verify `close` idempotency, `tookOverAt` immunity in `lifecycleReap`, and non-forced `lifecycleRemoveWorktree` keeping dirty trees with `error_code == "worktree_kept"`.
- **Race-free `gorex wait` (`internal/cli/lifecycle_wait_test.go`, `internal/rexapi/lifecycle_test.go`):** Verify subscribe-before-get wakeup on `gorex wait --status ready|idle` with zero `c.List()` calls and immediate `ExitFailed` on `failed`.
- **Repository invariants ([`docs/invariants.md`](invariants.md)):** Extend `internal/rex/upgrade_test.go` (*Invariant 1*) to verify `(owner, id)`, `tab_id`, `pane_ids`, `pid`s, `ExecEnv`, and live `HandshakeFD` survive `Server.upgrade` and `Resume`. Extend `internal/rex/journal_test.go` (*Invariants 2 and 7*) and `internal/rex/layout_life_test.go` (*Invariants 6 and 8*) for crash recovery and leaf-only rollback.

## Phases

1. **Fixed exec environment:** `internal/rex/execenv.go`, non-login direct launch in `internal/rex/agents_*.go`, and `handoff.ExecEnv`.
2. **Phase 2 wire protocol and `wait`:** `internal/rex/proto.go`, `internal/rexapi/lifecycle.go` (`gorex.lifecycle.*`, `gorex.lifecycle_changed`), `gorex lifecycle` CLI, and subscribe-before-get `gorex wait --status`.
3. **Agent startup handshake and wrappers:** `internal/rex/lifecycle_handshake.go` and `internal/rex/agent_wrap.go` (`wrap-claude` and `wrap-omp` in 3a, `wrap-agy`, `wrap-codex`, and `wrap-devin` in 3b).
4. **Phase 3 reaper and `delegate` CLI migration:** `internal/cli/delegate.go` on `gorex.lifecycle.*`, `Server.reapLoop`, and explicit `remove_worktree` close controls.
5. **Client adoption:** `ios/GoRex/Rex/Host.swift`, desktop quick launcher, and coordinator migration onto `gorex.lifecycle.spawn` and `gorex.lifecycle_changed`.

## Open questions

1. **Turn-1 prompt delivery channel for wrapped agents:**
   - *(Recommended) Pass the initial prompt to `gorex -agent-wrap` via an inherited descriptor or CLI flag when the agent accepts initial-prompt arguments or hooks (`claude`, `omp`, `codex`), and write to the PTY master after `ready` only for agents that read prompts exclusively from TTY stdin:* eliminates PTY bracketed-paste framing on cold start and breaks nothing.
   - *Always write turn 1 through the PTY master after wrapper `ready`, relying on wrapper `busy` to confirm receipt:* shares one path with warm `send`, at the cost of keeping PTY input framing in cold start.
   - *Decider: user.*
2. **Sunset schedule for `substatus: "deprecated_probing"` fallback:**
   - *(Recommended) Keep deprecated screen probing active until all five built-in wrappers ship in Phase 3b, then default `require_handshake` to `true` for built-in agents in the next release while permitting `require_handshake: false` for custom binaries:* keeps `agy`, `codex`, and `devin` working during Phase 3a and deletes heuristic retries for built-in agents right after Phase 3b.
   - *Disable screen probing immediately in Phase 3a and reject `delegate` for `agy`, `codex`, and `devin` until Phase 3b:* removes fallback code earlier, at the cost of temporarily breaking three supported agents.
   - *Decider: user.*
3. **Refreshing `ExecEnvSnapshot` on a running server:**
   - *(Recommended) Capture `ExecEnvSnapshot` once at server startup, carry it across `gorex server upgrade`, and provide an explicit `gorex server reload-env` command (`gorex.env.reload`) when the user installs a new tool or rotates an API key:* keeps `PATH` invariant across an entire coordinator wave without restarting shells.
   - *Re-probe login-shell `PATH` automatically whenever `agentsCacheTTL` (`60 s`) expires:* detects newly installed binaries automatically, at the cost of re-introducing background login-shell execution and mid-wave `PATH` changes.
   - *Decider: user.*
4. **Windows handshake pipe preservation across `gorex server upgrade`:**
   - *(Recommended) Duplicate active named-pipe server handles into the upgraded server via `handoff.Lifecycles` (`DuplicateHandle`, matching `pty.handoff` in `internal/rex/pty_windows.go`):* keeps wrappers stateless and preserves in-flight turns across Windows upgrades.
   - *Close the pipe on upgrade and have `gorex -agent-wrap` reconnect to a named pipe authenticated by the nonce in `GOREX_LIFECYCLE_ID`:* avoids extra handle entries in `handoff.json`, at the cost of reconnect and buffering state in every wrapper.
   - *Decider: user.*
