---
name: MOD-024
description: "Complete OSC 7577 Program Resume Protocol support as GoRex's sole program-resume mechanism: enforce Revision 0.6 parsing and security rules, persist the chosen resume record in layout.Node, and execute OSC 7577 resume commands across server restarts in restore.run and desktop resumeBar. Use when changing OSC 7577 parsing, token handling, layout resume persistence, or program resumption."
metadata:
  created: "2026-12-05"
  updated: "2026-12-05"
---

# MOD-024: OSC 7577 Program Resume Protocol

Status: built.

Replaces: [MOD-021](MOD-021-restore-agent-panes.md) (section "Consolidate resume command building and execution" and heuristic coding-agent resume).

This document specifies end-to-end support for the Program Resume Protocol (OSC 7577, Revision 0.6) as GoRex's sole program-resume mechanism across server restarts, `restore.run`, `gorex restore`, `gorex snapshot`, and desktop `resumeBar`.

## Problem

GoRex already injects `OSC7577_TOKEN` into new sessions, parses OSC 7577 reports into `programResume`, and exposes them through `com.superlogical.terminal.program_resume_records` (#1411), but programs are never actually resumed from those records after a restart:

- `layout.Node` in `internal/layout/layout.go` only persists `Prog`, `Args`, `AgentSession`, and `AgentConfigDir`, so OSC 7577 records vanish whenever the session server restarts, crashes, or reboots.
- `BuildResumeCommand` in `internal/rex/restore.go` only recognizes five hardcoded coding agents (`claude`, `codex`, `omp`, `pi`, `agy`) and ignores OSC 7577 records.
- `internal/rex/resume.go` has several Revision 0.6 compliance gaps: missing or invalid `mac` and out-of-window or stale `time` reports call `reject` instead of being ignored, `ESC c` (RIS) wipes records via `r.reset`, `resumeNeedSeen` accepts unknown lowercase keys, `clear=1` with empty `argv=` is not rejected, and Windows absolute path rules are not enforced.
- `sessionEnv` in `internal/rex/session.go` does not strip an inherited `OSC7577_TOKEN` from the parent process environment before setting the session's own token.

## Goal

- Enforce OSC 7577 Revision 0.6 parsing, ignore-vs-reject semantics, RIS immunity, `need` validation, Windows path validation, and inherited token stripping.
- Persist the chosen OSC 7577 record (`ResumeCommand`, `ResumeCwd`, `ResumeCwdExplicit`) on `layout.Node` whenever a report is accepted or cleared.
- Use persisted OSC 7577 records in `restorePane`, `BuildResumeCommand`, `restore.run`, `gorex restore`, `gorex snapshot`, and desktop `resumeBar` / `autoResume`, taking precedence over heuristic agent detection.
- Prevent shell alias, function, and builtin shadowing and ensure every `argv` element reaches the program verbatim without shell expansion.
- Sanitize Unicode BiDi override characters before displaying resume commands in desktop UI.

## Non-goals

- Interactive Lua `resume.trust` rule engines or process-tree heuristic detection (`source: "detected"`). Those can layer on top of `ProgramResumeRecord` later without changing the wire format or `layout.Node`.
- Restoring terminal modes, alternate screen state, shell history, or environment variables.

## Design

```text
Program emits OSC 7577 (signed with OSC7577_TOKEN)
        |
        v
programResume.feed (internal/rex/resume.go)
  1. ignore bad/missing mac or time (60s window, monotonic per pid)
  2. reject malformed syntax, unknown need, invalid pid/argv/cwd
  3. store record (max 8, 2s exit grace) + capture process cwd if omitted
        |
        v
Server.stamp / refresh (internal/rex/layout_apply.go)
  -> writes ResumeCommand, ResumeCwd, ResumeCwdExplicit to layout.Node (0o600)
        |
        v
Server restart -> restorePane (uses ResumeCwd when valid)
        |
        v
restore.run / BuildResumeCommand (internal/rex/restore.go)
  1. skip if ResumeCwdExplicit && dir missing
  2. format argv verbatim (env -- / command / & Get-Command)
  3. run once in shell prompt, verify, clear failed record
```

### Enforce OSC 7577 Revision 0.6 ignore-vs-reject and token rules

- `sessionEnv` (`internal/rex/session.go`) strips any inherited `OSC7577_TOKEN` from `os.Environ()` so a nested server never leaks its parent terminal's token.
- `programResume.feed` (`internal/rex/resume.go`) ignores RIS (`ESC c`) instead of clearing records, because RIS is unauthenticated terminal output.
- `programResume.report` ignores reports with body `?`, missing `:mac=`, non-lowercase-64-hex `mac`, mismatched SHA-256 `mac`, missing/invalid/out-of-window (`> 60s`) `time`, or `time` earlier than `lastAt[pid]` without removing existing records.
- `programResume.report` rejects (removing records of the reported `pid`) malformed pairs, invalid keys/values (`[a-z]+` and `[A-Za-z0-9_.,+/=-]*`), duplicate keys, non-existent `pid`, unknown keys in `need` (checked only against implemented keys `pid`, `time`, `argv`, `cwd`, `clear`, `need`, `mac`), `clear` combined with any `argv` key (even empty), relative paths or leading `-` in `argv[0]`, and relative paths in `cwd` (applying Revision 0.6 Windows drive-letter and UNC rules on Windows).
- When `cwd` is omitted from a valid report, `programResume.report` records the owning process's directory from `inspect(pid).dir` when absolute (`CwdExplicit = false`); explicit `cwd` sets `CwdExplicit = true`.

### Persist the chosen record in `layout.Node`

- `layout.Node` (`internal/layout/layout.go`) adds three optional `omitempty` fields: `ResumeCommand []string`, `ResumeCwd string`, and `ResumeCwdExplicit bool`.
- `session.chosenResume` (`internal/rex/session.go`) returns the chosen `ProgramResumeRecord` (foreground owner preferred, else newest) and whether `resumeState` has recorded any updates in this session.
- `Server.stamp` (`internal/rex/layout_apply.go`) copies the chosen record onto `layout.Node` immediately when present, preserves persisted resume fields on a freshly restored idle shell (`resumeUpdates == 0`), and clears them once the session clears/drops its record (`resumeUpdates > 0`) or runs a different program without an OSC 7577 record.
- `Server.restorePane` (`internal/rex/journal.go`) starts the restored shell in `n.ResumeCwd` when non-empty and still an existing directory, falling back to `n.Dir` and then home.

### Execute OSC 7577 commands safely in `BuildResumeCommand` and `restore.run`

- `BuildResumeCommand` (`internal/rex/restore.go`) builds resume commands exclusively from persisted OSC 7577 `ResumeCommand` records. Hardcoded coding-agent `--continue` heuristics and `layout.Node` `Args` / `AgentSession` / `AgentConfigDir` persistence are removed; `SessionInfo.AgentSession` remains only for live teleport and delegation.
- If `n.ResumeCwdExplicit` is true and `n.ResumeCwd` no longer exists on disk, `BuildResumeCommand` refuses to resume the record (Revision 0.6 rule) and returns `ok = false`.
- `FormatResumeCommand` (`internal/rex/quote.go`) quotes every `argv` element with `QuoterOf(shell)` so shell metacharacters like `$(reboot)` or `a; b` remain literal text, bypasses shell aliases, functions, and builtins for bare command names (`env --` on POSIX/csh, `command` on fish, `& (Get-Command <prog> -CommandType Application | Select-Object -First 1)` on PowerShell), and prefixes a directory change when `cwd` differs from `n.Dir`.
- `verifyRestore` (`internal/rex/restore.go`) marks a pane `"resumed"` immediately when the resumed program emits a new OSC 7577 report (`ResumeUpdates` advances) or after staying `!Idle` for `3s` (`restoreNoSessionGrace`), and clears the pane's `ResumeCommand` in the layout on failure so a subsequent restart does not retry a failed resume.
- Desktop `resumeHintFor` and `resumeBar` (`resume.go`) show the sanitized OSC 7577 command with a single Run button and invoke `autoResume` when `restoreAgents` is enabled.

### Code

- `internal/rex/resume.go`: Revision 0.6 parser, ignore-vs-reject handling, `CwdExplicit`, `chosen`, Windows path validation.
- `internal/rex/session.go`: strip inherited `OSC7577_TOKEN`, expose `chosenResume`.
- `internal/layout/layout.go`, `internal/layout/tree.go`: `ResumeCommand`, `ResumeCwd`, `ResumeCwdExplicit` fields on `Node`.
- `internal/rex/layout_apply.go`, `internal/rex/journal.go`: stamp and persist OSC 7577 fields, prefer `ResumeCwd` in `restorePane`.
- `internal/rex/quote.go`, `internal/rex/restore.go`: `FormatResumeCommand`, `SanitizeDisplayCommand`, OSC 7577 integration in `BuildResumeCommand` and `restore.run`.
- `resume.go`: OSC 7577 hint display and BiDi sanitization in `resumeBar`.
- `internal/cli/restore_cmd.go`: include OSC 7577 fields in `gorex snapshot` output.
- `internal/cli/sessionstart.go`, `internal/cli/resume_report.go`: SessionStart hook reporting bridge for `agy`, `claude`, and `codex` (reads stdin session/conversation UUID, resolves owning agent PID, signs with `OSC7577_TOKEN` via `rex.FormatOSC7577`, and writes to `/dev/tty` or `CONOUT$`).

## Failure modes

- **Explicit `cwd` deleted before restart**: `BuildResumeCommand` skips the record and leaves the pane at a shell instead of launching the program in the wrong directory.
- **Unquoted shell metacharacters in `argv`**: `QuoterOf(shell)` quotes every argument; for `cmd.exe`, arguments containing `%`, `!`, `"`, or newlines return `ok = false` rather than executing expanded text.
- **Resumed command exits immediately**: `verifyRestore` detects `!Idle -> Idle`, reports `status: "failed"` with the last output line, clears the persisted `ResumeCommand` so it is not retried on the next restart, and desktop shows `did not resume: <line>`.
- **Untrusted terminal output or `cat` of a log containing OSC 7577 or RIS**: bad/missing `mac` and RIS are ignored with zero effect on stored records.

## Alternatives

- **Reuse `layout.Node` + `restore.run` (chosen)**: persists resume state in the existing `0o600` layout store and reuses the single server-owned restore state machine from `MOD-021` across desktop, CLI, and Rex API.
- **Separate `resume-records.json` store (rejected)**: duplicates pane lifecycle pruning, crashes out of sync with `layout.json`, and requires a second migration path.

## Security

- Every report requires a valid SHA-256 `mac` computed with the terminal's 256-bit random `OSC7577_TOKEN` and a `time` within 60 seconds, blocking untrusted output and remote SSH streams.
- Inherited `OSC7577_TOKEN` values are stripped in `sessionEnv`.
- `layout.json` is written with mode `0o600` so other local users cannot read or tamper with saved resume commands.
- Bare command names bypass shell functions, aliases, and builtins, and display strings strip Unicode BiDi controls.

## Migration

- `ResumeCommand`, `ResumeCwd`, and `ResumeCwdExplicit` are optional `omitempty` JSON fields on `layout.Node`. Existing `layout.json` and `layout.jsonl` files decode unchanged with zero values, and older builds ignore the new fields.

## Tests

- `internal/rex/resume_test.go`: Revision 0.6 valid examples (Neovim, lazygit, `resume-wrap`), invalid-report table (ignored bad/missing/reordered `mac`, stale/missing/older `time`, `?`, RIS immunity; rejected relative `argv`, `clear`+`argv`, unknown `need`, relative `cwd`), `CwdExplicit` vs process-cwd fallback, Windows path validation.
- `internal/rex/restore_test.go`, `internal/rex/restore_restart_test.go`: `FormatResumeCommand` quoting (`$(reboot)`, `a; b`, bare vs absolute across sh/fish/pwsh/cmd), `BuildResumeCommand` OSC 7577 precedence and missing explicit `cwd` refusal, full server restart end-to-end test where a program emits OSC 7577, the server restarts, and `restore.run` resumes it in the reported `cwd`.
- `resume_test.go`: desktop `resumeHintFor` and BiDi sanitization for OSC 7577 nodes (preserving `docs/invariants.md` item 7).
