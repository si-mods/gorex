---
name: MOD-025
description: "GoRex CLI manages built-in and user-defined Markdown prompt templates under gorex prompt and dispatches them through gorex delegate. Use when adding built-in prompts, changing prompt discovery in GOREX_DIR/prompts, or updating gorex prompt ls, show, or run."
metadata:
  created: "2026-12-05"
  updated: "2026-12-06"
---

# MOD-025: Reusable CLI prompt templates

Status: built.

This doc adds a `gorex prompt` subcommand that stores reusable agent prompts as Markdown files and runs them through [`MOD-016`](MOD-016-peer-delegation.md) peer delegation. It extends [`REF-001`](REF-001-cli.md) and [`MOD-013`](MOD-013-home-dir.md).

## Problem

Users repeat long, multi-step prompts across projects, such as auditing and pruning agent-facing documentation. `gorex delegate` (`internal/cli/delegate.go`) accepts only inline prompt arguments on the command line, so users must copy text from chat history or external notes every time. There is no built-in prompt library and no standard folder under `GOREX_DIR` for personal prompt templates.

## Goal

- `gorex prompt ls [--json]` lists every available prompt template, showing its name, source (`builtin` or `user`), and one-line description.
- `gorex prompt show [--json] NAME` prints the raw prompt body for piping or inspection, or JSON metadata plus body with `--json`. Flags may appear before or after `NAME`.
- `gorex [-S HOST] prompt run [delegate flags...] [--project PROJECT] NAME [delegate flags...] [-- EXTRA...]` resolves the template, optionally resolves `--project` to a working directory via the server layout, appends optional `--constraints-file` and trailing extra instructions, supports `--dry-run` to inspect the resolved payload without launching, and delegates through `gorex delegate`.
- Built-in templates ship inside the binary starting with `audit-docs` (auditing agent-facing docs, auto-adapting when git/CI is absent, and defaulting to report-only without deleting files unless explicitly authorized).
- User templates live as plain Markdown files at `<dataDir>/prompts/<name>.md` (`~/.gorex/prompts/` or `$GOREX_DIR/prompts/`) and override built-in templates of the same name.

## Non-goals

- Template variable substitution engines (such as Go `text/template`). Extra context is passed as trailing arguments after `NAME` and appended as a new paragraph.
- Desktop or iOS prompt-picker UI. Clients can call `gorex prompt ls --json` later without changing the file format.
- Syncing user prompt files over iCloud or remote hosts. Prompt resolution happens on the invoking CLI machine and sends the resolved text over the existing `delegate` RPC.

## Design

### Store user prompts as plain Markdown in `rex.Dir()/prompts`

- Resolve the user prompt directory as `filepath.Join(rex.Dir(), "prompts")`, which automatically honors `GOREX_DIR` and `MOD-013` home-dir rules.
- Treat every non-directory `*.md` file directly inside that directory as a user prompt whose name is the filename without `.md`.
- Accept optional YAML front matter (`---` ... `---`) at the top of a file only to read a `description:` line and strip the front matter from the rendered body.
- When a file has no front matter `description`, derive the summary from the first non-empty body line (stripping leading `#` markers, capped at 72 runes).
- Reject prompt names that are empty, contain path separators, contain `..`, or fall outside `[A-Za-z0-9][A-Za-z0-9._-]*`.

### Let user files override built-in prompts

- Built-in prompts live in `internal/cli/prompts_cmd.go` as a small static slice starting with `audit-docs`.
- Merge built-in and user prompts by name: a user file `<name>.md` replaces a built-in prompt of the same name and reports `source: "user"` with its `path`.
- Sort `gorex prompt ls` output lexicographically by name so output is deterministic across platforms.

### Reuse `gorex delegate` for `gorex prompt run`

- Extract the delegation execution core from `delegateCmd` (`internal/cli/delegate.go`) into a shared `runDelegate` helper so `gorex prompt run` and `gorex delegate` share validation, `-S HOST` routing, `--async`, `--keep`, `--timeout`, `--cancel-on-timeout`, `--mode`, `--agent`, `--model`, `--session`, `--resume`, `--label`, `--progress`, and `--json`.
- Parse interspersed flags before `--` in `prompt run` and `prompt show` so `gorex prompt run audit-docs --agent agy --json` honors every flag instead of letting Go's `flag.FlagSet` stop at `audit-docs`. Unknown `--flag` tokens before `--` fail with `ExitUsage` instead of leaking into the prompt text.
- Support `--dry-run` on `prompt run` to emit the resolved `{promptName, agent, model, mode, dir, name, prompt}` payload (plain text or `--json`) without launching a session, and `--constraints-file <path>` (`-` for stdin) to append extra constraints cleanly.
- When `--json` is set, every error path (usage, missing prompt, connection, or failed turn) emits valid JSON on stdout with `status: "failed"`, `error`, and optional `errorCode`/`hint`.
- Allow `--project PROJECT` on `gorex prompt run` to look up the project directory through `resolveProject` (`internal/cli/projects_cmd.go`). Reject passing both `--project` and `--dir` with `ExitUsage` (2).
- Default `--name` to the prompt name when the caller does not pass `--name` and is not continuing an existing `--session`.
- Append any extra positional arguments after `NAME` (for example `gorex prompt run audit-docs -- focus on internal/cli`) to the template body separated by a blank line.

### Code

- `internal/cli/prompts_cmd.go`: Built-in templates, user directory discovery, optional front-matter parsing, and `promptCmd` (`ls`, `show`, `run`).
- `internal/cli/delegate.go`: Extract `delegateParams` and `runDelegate` from `delegateCmd`.
- `internal/cli/commands.go`: Wire `case "prompt":` and `case "prompts":` (alias for `prompt ls`) in `Main` and `usage`.
- `internal/cli/skill.go` and `docs/REF-001-cli.md`: Document `gorex prompt ls | show | run`.

## Failure modes

- **Missing `~/.gorex/prompts` directory**: treat `os.ErrNotExist` as zero user prompts and still serve built-in templates.
- **Unknown prompt name**: `show` and `run` print a clear error to stderr and exit `ExitTarget` (3) without contacting the server.
- **Invalid prompt name (path traversal)**: reject with `ExitUsage` (2) before touching the filesystem.
- **Unreadable user `.md` file**: `show` and `run` fail with `ExitFailed` (1) and the OS error; `ls` fails with `ExitFailed` (1) if the directory cannot be read.
- **Both `--project` and `--dir` specified**: fail fast with `ExitUsage` (2) before connecting to the server.

## Alternatives

- **Plain `.md` files with optional front matter vs JSON manifest**: plain `.md` files win because prompts are multi-line prose that users edit directly in any editor without escaping quotes or newlines.
- **Dedicated `gorex prompt` subcommand vs `gorex project audit-docs`**: `gorex prompt` wins because it scales to user-defined prompts while still supporting `--project` when targeting a GoRex project.
- **Local prompt resolution vs server-side prompt storage**: local CLI resolution wins because it needs no wire-protocol change (`docs/irreversible.md`) and works with existing remote servers over `-S HOST`.

## Tests

- `internal/cli/prompts_test.go`:
  - `ls` lists built-in `audit-docs` when no user directory exists, both human and `--json`.
  - `show` prints exact body and `--json` metadata; unknown name exits `ExitTarget` (3); traversal name (`../secret`) exits `ExitUsage` (2).
  - User `.md` files in `$GOREX_DIR/prompts/` appear in `ls`, support optional front matter `description`, and override built-in `audit-docs`.
  - `run` rejects `--project` + `--dir` together, resolves `--project` against a real test server layout, appends trailing extra instructions, and dispatches the resolved prompt through `delegate`.
