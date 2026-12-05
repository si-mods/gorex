---
name: MOD-021
description: "Automatically resume coding-agent panes after a server restart via a single server-owned restore engine, surface failed resumes, expose gorex restore and snapshot commands, and preserve project-less workspaces across restarts. Use when changing agent resume hints, server restore logic, restore.run, or layout snapshots."
metadata:
  created: "2026-11-30"
  updated: "2026-12-05"
---

# MOD-021: Automatic restore of agent panes

Status: replaced by [MOD-024](MOD-024-osc-7577-program-resume.md).

This document specifies a single server-owned engine that resumes coding-agent panes after a session server restart, surfaces failed resumes, exposes `gorex restore` and `gorex snapshot`, and preserves project-less workspaces across restarts.

## Problem

After a server restart or crash, shells return but running coding-agent sessions are lost and resume failures are silent. Verified behavior in the current codebase:

- `restorePane` in `internal/rex/journal.go` recreates each lost pane with `CreateOptions{Dir, Cols, Rows, Labels}` only, so every pane returns as an idle shell with the same session ID and directory.
- `Node` in `internal/layout/layout.go` already records `Prog`, `Args`, `AgentSession`, and `AgentConfigDir`.
- The desktop app builds a hint in `resumeHintFor` (`resume.go`), attaches it in `reconcile.go` when a restored session is idle, renders `resumeBar`, and types `cmd + "\r"` via `runResume` (`Client.InputHuman`) on click (covered by `TestRestoreOffersRun` in `resume_test.go`).
- `agentContinue` in `resume.go` resumes `omp` by name only (`omp --continue`), even though the layout stores `AgentSession` and `ompResume` in `internal/rex/omp.go` already resumes by conversation ID. Claude Code already resumes by UUID via `ClaudeResumeExe` in `internal/rex/quote.go` with `CLAUDE_CONFIG_DIR` and PowerShell quoting.
- Observed failure: when a Claude Code profile login expired, `claude --resume` exited in about 1 second, the pane fell back to a shell, and the failure stayed invisible for 20 minutes.
- Observed bug: after a server restart, one workspace with no project (`Dir == ""`), its single tab, and its single pane disappeared (`gorex layout --json` reported 6 sessions before restart and 5 after).

## Goal

- Centralize resume command generation, shell readiness wait, one-shot execution, and failure verification inside `internal/rex` so desktop, Rex API, and CLI share one state machine.
- Resume `omp` panes by their recorded UUID via `rex.OmpResume`, falling back to `omp --continue` when absent or not a valid UUID (P2).
- Automatically resume restored coding-agent panes once when `restoreAgents` is enabled (default `true`), while never auto-running non-agent commands or user-opened panes (P1).
- Detect failed resumes immediately on shell return (or within `10s`) and show `did not resume: <line>` using only new output printed after the resume command (P3).
- Expose `CapabilityRestore`, server/Rex API `restore.run`, and `gorex restore [--dry-run] [--pane ID] [--wait]` (P4).
- Expose `gorex snapshot [FILE]` and `gorex restore --snapshot FILE`, refusing non-empty targets and writing no new state files in `GOREX_DIR` (P5).
- Fix project-less workspace loss on server restart with a regression test that fails before the fix (P6).

## Non-goals

- Patching agent transcript files or writing `repl-mode` records.
- Running an OAuth flow or reading agent credentials.
- Adding logon hooks, batch files, or PowerShell startup scripts to the repository.

## Design

```text
Server restart -> restorePane (bare shell) -> Desktop / CLI / Rex API
                                                    |
                                           RPC: restore.run
                                                    |
                                     server engine (internal/rex)
                                       1. per-SID one-shot guard
                                       2. wait prompt (output + 200ms Idle, <=5s)
                                       3. record output offset, type command
                                       4. verify (!Idle->Idle fail | AgentSession | 3s !Idle, <=10s)
                                       5. store & return {resumed|shell|failed, detail}
```

### Consolidate resume command building and execution in `internal/rex` (P2 + P4)

- Export `OmpResume(shell, id string) (string, bool)` in `internal/rex/omp.go` and a shared `BuildResumeCommand(shell string, n layout.Node)` in `internal/rex/restore.go`.
- `BuildResumeCommand` resolves Claude Code via `ClaudeResumeExe`, `omp` via `OmpResume` when `IsUUID(n.AgentSession)` holds (else `omp --continue`), and other known agents (`codex`, `pi`, `agy`) via `agentContinue`. Untrusted non-UUID `AgentSession` values are never interpolated.
- Both desktop (`resumeHintFor` in `resume.go`) and server (`restore.run`) call `BuildResumeCommand`, eliminating duplicate quoting and agent tables.
- Track a per-session restore state on the server (`restoredOnce`, last status and failure detail) so multiple desktop windows, Web, iOS, and CLI cannot launch duplicate agents on the same pane.

### Auto-resume known coding agents only, triggered once by desktop `restoreAgents` (P1)

- Add `RestoreAgents *bool` (`json:"restoreAgents,omitempty"`) to `settings` in `settings.go`, loaded by `loadSettings`. Absent or `true` enables automatic resume; `false` leaves the manual strip.
- Auto-resume applies strictly to known coding agents (`h.cont != ""`). Non-agent foreground commands (`h.cont == ""`, such as `vim` or deployment scripts) can have irreversible side effects and stay manual behind the `Run` button.
- When `reconcile.go` attaches a restored idle pane with an agent hint and `restoreAgents` is enabled, the desktop app calls server `restore.run` for that pane instead of typing locally with `InputHuman`.
- User-opened panes never carry a restored layout hint and never trigger `restore.run`.

### Wait for shell readiness and detect failure from state transitions and new output (P3 + P4)

- Before typing into a restored shell, the server waits up to `5s` for the shell to emit at least one byte of initial output and remain `Idle` for `200ms`, preventing swallowed input while shell profiles load on Windows ConPTY or Unix shells.
- Before typing, the server records the current plain-text output length (or screen baseline) for that session.
- After typing, the server polls session state every `150ms` for up to `10s`:
  - If `SessionInfo.AgentSession` becomes non-empty, mark `status: "resumed"`.
  - If the session transitions from busy (`!Idle`) back to `Idle` with `AgentSession == ""`, mark `status: "failed"` immediately instead of waiting out the full `10s`.
  - For agents that do not populate `AgentSession` (`codex`, `pi`, `agy`), staying `!Idle` continuously for `3s` marks `status: "resumed"`.
  - At the `10s` deadline, `!Idle` marks `resumed` and `Idle` with empty `AgentSession` marks `failed`.
- On failure, extract `<line>` as the last non-empty non-prompt line strictly from output produced after the baseline (`StripANSI`). Desktop `resumeBar` stays visible showing `did not resume: <line>` alongside `Continue`, `Run`, and dismiss (`×`).

### Expose `restore.run` capability, Rex API method, and `gorex restore` CLI (P4)

- Add capability `CapabilityRestore = "restore.run"` in `internal/rex/proto.go` and advertise it in `Hello.Capabilities`.
- Add server op `"restore.run"` in `internal/rex` and Rex API method `"restore.run"` in `internal/rexapi`, accepting `{pane?, dryRun?, wait?}` and returning per-pane `{pane, sid, agent, conversation, status, detail}` where `status` is `resumed`, `shell`, or `failed`.
- Panes without a known agent resume command return `status: "shell"`. With `dryRun: true`, the server returns the planned entries without typing.
- Add `gorex restore [--dry-run] [--pane ID] [--wait] [--json]` in `internal/cli`.

### Export and import layout snapshots with one source of truth (P5)

- Add `gorex snapshot [FILE]` in `internal/cli` to write `{version, layout, panes: [{sid, dir, prog, args, agentSession, agentConfigDir}]}` from the server's layout to `FILE` or stdout.
- Treat `layout` as the sole source of truth on import; `panes` is a human-readable summary so the two fields cannot drift.
- Add `gorex restore --snapshot FILE` in `internal/cli` to import `layout` only when the target server has zero sessions, refusing non-empty targets with a clear reason. Missing pane directories fall back to the host home directory as in `restorePane`.
- After importing the layout, `gorex restore --snapshot FILE` invokes `restore.run` unless `--dry-run` is set. No new state files are written into `GOREX_DIR`.

### Preserve project-less workspaces across server restart (P6)

- Investigate and fix the root cause that loses a workspace with no project (`Dir == ""`), its tab, and its pane across a server restart.
- Keep existing session IDs and wire fields unchanged, and add a restart test in `internal/rex` that reproduces the failure before the fix.

### Code

- `internal/rex/omp.go`: exported `OmpResume`.
- `internal/rex/restore.go`, `internal/rex/proto.go`, `internal/rex/server_ops.go`, `internal/rex/client.go`: `CapabilityRestore`, `BuildResumeCommand`, shell-ready wait, incremental output capture, `restore.run` handler and client call.
- `internal/rexapi/restore.go`, `internal/rexapi/methods.go`: `restore.run` gateway method.
- `settings.go`, `resume.go`, `reconcile.go`, `state.go`: `settings.RestoreAgents`, desktop call to `restore.run`, `resumeBar` failure banner `did not resume: <line>`.
- `internal/cli/restore_cmd.go`, `internal/cli/commands.go`: `gorex restore` and `gorex snapshot`.

## Failure modes

- **Expired agent login or immediate exit**: The pane transitions `!Idle -> Idle` without `AgentSession`; the server reports `status: "failed"` with `detail: <line>` from post-command output, and desktop shows `did not resume: <line>` in `resumeBar`.
- **Multiple clients reconnecting at once**: The server's per-SID `restoredOnce` guard ensures only the first `restore.run` types the command; subsequent calls return the recorded status without duplicate launches.
- **Invalid or tampered `AgentSession` in `layout.json`**: `IsUUID` rejects non-UUID strings and falls back to `--continue`.
- **Unknown shell (for example, `nu`)**: `QuoterOf` returns `nil`; no command is typed and `restore.run` reports `status: "shell"`.
- **Slow shell profile on startup**: If the shell never becomes stably idle within `5s`, `restore.run` reports `status: "failed"` with a prompt-timeout detail instead of typing blindly.
- **Non-empty target layout on `--snapshot` import**: `gorex restore --snapshot FILE` refuses before mutating server state and exits non-zero.

## Alternatives

Options considered for where automatic resume lives:

1. **Single server-owned restore engine (`restore.run`) invoked by desktop (behind `restoreAgents`), CLI, and Rex API (recommended)**: Eliminates duplicated quoting, prompt-wait, and verification logic across client and server, prevents multi-client duplicate launches, and preserves failure status across window rebuilds.
2. **Duplicate desktop-only auto-resume plus separate server `restore.run` (rejected)**: Splits command building, readiness waiting, and 10-second polling across two codebases and risks double execution when desktop and CLI both run.
3. **Unconditional auto-resume inside `restorePane` during server boot (rejected)**: Types into shells before any client attaches or during rapid restarts and gives users no opt-out via `restoreAgents`.

## Migration

- `settings.json` adds optional boolean key `restoreAgents` (default `true` when absent). Existing files require no migration.
- `restore.run` is an additive Rex API method and `rex` protocol op gated by `CapabilityRestore`. Existing wire fields, session IDs, and settings keys stay unchanged.

## Tests

- **P6**: Restart test in `internal/rex` with a project-less workspace and one pane confirming workspace, tab, and pane return after restart (naming the test that failed before the fix).
- **P2**: Table tests covering `OmpResume` and `BuildResumeCommand` for `omp` UUID resume, empty/non-UUID fallback, and `pwsh` / `bash` quoting.
- **P4**: Tests in `internal/rex` using a fake agent binary writing `argv` to a file (`resumed`), a fake agent exiting `1` with an error line (`failed`, reporting only post-command output), and duplicate `restore.run` calls proving one-shot idempotency; plus `internal/rexapi` and `internal/cli` tests.
- **P1 & P3**: Desktop tests based on `TestRestoreOffersRun` verifying auto-resume via `restore.run` when `restoreAgents` is `true`, no typing when `restoreAgents` is `false`, no auto-run for non-agent commands or user-opened panes, and `did not resume: <line>` in `resumeBar` when a fake agent exits with an error.
- **P5**: Tests in `internal/cli` for `gorex snapshot` export and `gorex restore --snapshot` succeeding on an empty layout and refusing on a non-empty layout.

## Phases

Implementation begins only after approval of this design document, in the following order:

1. **P6 (separate `fix` PR if independent)**: Fix project-less workspace loss on restart.
2. **P2 + P4 core**: Add `OmpResume`, `BuildResumeCommand`, `CapabilityRestore`, and server `restore.run` engine in `internal/rex`.
3. **P1 + P3**: Add `restoreAgents` setting and desktop integration with `restore.run` and `did not resume: <line>` strip.
4. **P4 API/CLI + P5**: Add Rex API `restore.run`, `gorex restore`, `gorex snapshot`, and `gorex restore --snapshot`.

## Open questions

1. **Approval to proceed**: Do you approve this revised `MOD-021` (server-owned restore engine, agent-only auto-resume, fast failure detection, `layout` as snapshot source of truth, P6 first) to move from `proposal` to `accepted` and begin implementation? Decider: user.
