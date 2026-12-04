---
name: DSK-021
description: "Desktop Settings Integrations page for installing and removing GoRex coding agent skills, session hooks, and automatic pane naming. Use when changing the Integrations settings section or the desktop skill setup bridge."
metadata:
  created: "2026-12-04"
  updated: "2026-12-04"
---

# DSK-021: Desktop Settings Integrations page

Status: built.

## Problem

GoRex ships `gorex skill setup`, `gorex skill status`, and `gorex skill remove` (`internal/cli/skill.go`) to install the GoRex skill and `SessionStart` hooks for supported coding agents (Claude Code, Codex, Antigravity CLI, OpenCode, Pi, and Devin). However, the desktop Settings window (`settingsview.go`) has no UI for this integration. Users who install the desktop app expect a Settings switch like Rex's **Integrations** page (`Integrate with available agents`), and without running the CLI manually with `--pane-naming`, agents such as Antigravity CLI (`agy`) never receive the `SessionStart` hook or auto-rename their panes.

## Goal

1. Add an **Integrations** section to the desktop Settings sidebar and window (`settingsview.go`, `integrationsview.go`).
2. Match Rex's **Coding Agents** card: show the supported coding agent glyphs, a primary **Integrate with available agents** toggle (`Installs a GoRex skill and session hooks for supported agents.`), and the explanatory footnote beneath the card.
3. Add an **Auto-name panes** toggle inside the same card so users can enable or disable `--feature-pane-naming` without the CLI, defaulting to enabled when turning integration on from off.
4. Derive toggle state directly from the on-disk skill and hook files via `internal/cli`, so changes made in the desktop UI and the `gorex skill` CLI always stay in sync.

## Non-goals

- Automatically modifying third-party agent config files on app launch without user action.
- Per-project (`--project`) skill setup in the Settings window; project-scoped setup remains a CLI flag (`gorex skill setup --project`).
- Adding new coding agent harnesses beyond the six already supported in `internal/cli/skill.go`.

## Design

### Exported integration API (`internal/cli/skill_api.go`)

Add a thin exported facade over the existing user-scope functions in `internal/cli/skill.go` and `internal/cli/hooks.go` so the desktop app calls them directly in-process without spawning a subprocess:

- `AgentIntegrationStatus() (IntegrationStatus, error)` inspects all six known agents at user scope and returns per-agent detection, skill state, hook state, whether any integration is installed (`Integrated`), and whether pane naming is enabled (`PaneNaming`).
- `SetupAgentIntegrations(paneNaming bool) (IntegrationResult, error)` runs the same user-scope install flow as `gorex skill setup --pane-naming=<paneNaming>` (creating or updating skills and `SessionStart` hooks for detected agents, or the shared skill if none are detected, and cleaning legacy extensions).
- `RemoveAgentIntegrations() (IntegrationResult, error)` runs the same user-scope remove flow as `gorex skill remove`.

### Settings sidebar and page (`settingsview.go`, `integrationsview.go`)

- Add `"integrations"` to `sections` in `settingsview.go` between `"hosts"` and `"file"`, with an indigo primary hue and localized title (`Integrations` / `集成`).
- When the user opens `"integrations"`, refresh the cached `IntegrationStatus` from disk.
- Render a `Coding Agents` `settingsGroup` whose footnote reads `Teach Claude Code, Codex, Antigravity CLI, OpenCode, Pi and Devin how to use GoRex.`:
  - **Row 1 (Primary toggle)**: A row of 18px brand glyphs (`claude`, `codex`, `agy`, `opencode`, `pi`, `devin`) above `Integrate with available agents`, hint `Installs a GoRex skill and session hooks for supported agents.`, and a `ui.Switch`. Turning it on calls `cli.SetupAgentIntegrations(true)` (preserving `PaneNaming` if already on, defaulting to `true` when turning on from off). Turning it off calls `cli.RemoveAgentIntegrations()`.
  - **Row 2 (Pane naming toggle)**: `Auto-name panes` with hint `Ask agents to label their pane after the task on the first prompt.` and a `ui.Switch`. When integration is off, the row is dimmed (`dimmed`) and toggling it turns integration on with the chosen pane-naming value; when integration is on, toggling it updates installed hooks immediately via `cli.SetupAgentIntegrations(on)`.
  - **Conflict or error feedback**: If any step returns `conflict` or `failed`, display a concise inline error message in `k.danger` and a settings toast with the details without overwriting invalid user JSON files.

## Failure modes

- **Malformed agent settings JSON**: `internal/cli/hooks.go` refuses to overwrite invalid JSON and returns a `conflict` step. The Integrations page keeps the file untouched, surfaces the conflict message inline in `k.danger`, and re-reads actual disk status.
- **No coding agents detected on disk**: Matches `gorex skill setup` behavior by installing the shared skill under `~/.agents/skills/gorex` so `Integrated` reflects the installed state cleanly.
- **Permission error writing home config**: Surfaced as an error message and toast; the switch reflects the actual post-operation disk status rather than optimistic UI state.

## Alternatives

- **Store a boolean in `settings.json` and reconcile on startup**: Rejected because users also run `gorex skill setup` / `remove` from the CLI; duplicating state in `settings.json` would drift from disk. Reading real disk status on section open and after each toggle guarantees a single source of truth.
- **Spawn `gorex skill setup --json` as a subprocess**: Rejected because the desktop binary already links `internal/cli`; direct in-process calls are instantaneous, avoid Windows console/PATH edge cases, and are straightforward to test with isolated `HOME`/`USERPROFILE` directories.

## Tests

- `internal/cli/skill_test.go`: unit tests for `AgentIntegrationStatus`, `SetupAgentIntegrations(true/false)`, and `RemoveAgentIntegrations`, covering detected agents (`agy`, `claude`, `codex`), pane-naming toggling, and conflict preservation.
- `integrationsview_test.go`: `ui.NewTester` tests verifying the Integrations sidebar tab, Coding Agents group rendering, toggling integration on/off against an isolated temp home directory, and toggling Auto-name panes.
- Visual verification via `GOREX_DEBUG` screenshots in light and dark mode on desktop.
