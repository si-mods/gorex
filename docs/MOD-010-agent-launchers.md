---
name: MOD-010
description: "Each GoRex host detects installed agent CLIs and clients offer them as quick launchers on the New Tab row under each project. Use when changing agent CLI detection, gorex.agents.list, or project launcher rows."
metadata:
  created: "2026-11-22"
  updated: "2026-12-05"
---

# MOD-010: Agent CLI launchers under each project

Status: accepted.

This doc adds per-host detection of installed agent CLIs and extends the `New Tab` row under each project with quick launchers across iOS, desktop, and web. It extends [`MOD-002`](MOD-002-projects.md).

## Problem

Starting an agent CLI in a project takes two steps: tap `New Tab` to open a shell in the project folder, then type `claude` or `codex`. On iOS, Rex Go minimizes soft-keyboard use, so typing a launch command every time adds friction. Project lists (`ios/GoRex/Views/HostSection.swift`, `projects_sidebar.go`, `web/src/projectsidebar.ts`) already know each project folder and carry brand icons for supported agent CLIs (`programs.go`, `ios/Shared/Program.swift`, `web/src/programs.ts`).

## Goal

- Detect six known agent CLIs on each host server: `claude`, `codex`, `agy`, `omp`, `devin`, and `hermes`.
- Extend each open project's `New Tab` row with up to three pinned monochrome brand glyphs plus a `▾` menu of installed agents, synced per project via `Workspace.Launchers`.
- Launch the chosen agent CLI directly in the project folder and close the tab when the agent process exits.

## Non-goals

- Custom arbitrary shell commands or custom CLI arguments per launcher.
- Keeping a shell open after the agent CLI exits.
- Adding brand SVGs beyond the CLIs already in `programs.go`, `ios/Shared/Program.swift`, and `web/src/programs.ts`.

## Design

```text
Host server (PATH probe, 2s timeout / 60s cache) ──► gorex.agents.list ──► Client project row (New Tab | [3 pinned glyphs] [▾]) ──► tab.create / new_window(cwd, command)
```

### Extend the New Tab row with monochrome pinned glyphs and a menu

- Once per connection to a host advertising `gorex.agents`, the client fetches `gorex.agents.list` and caches `[]AgentInfo`.
- Under each expanded project on iPhone/web — and on desktop and the iPad vertical sidebar, only under the currently active project or `No Project` group — on a host with at least one detected agent, the `New Tab` row keeps plain shell launch on the left and adds a right-side cluster of up to three pinned monochrome glyphs (matching `+`/`▾` visual weight so running tab tiles stay dominant) plus `▾`.
- On iOS, desktop, and web, `▾` lists only the installed agent CLIs not already shown as glyph buttons on the row (omitting the divider when none remain), followed by the pin controls (`Quick Launchers` submenu on desktop and web; `Configure Pinned…` sheet on iOS). Under `No Project` on iPad, where per-project pin storage is not used, `▾` appears only when more than three agents are installed.
- On desktop and the iPad vertical sidebar, the row appears only under the active project or `No Project` group (tapping an inactive project header activates and expands it, even with zero open tabs; other projects keep their header `+`), and iPad omits the `New Tab` text label to keep the strip compact (`+`, pinned glyphs, `▾`); iPhone (`HostSection`) and web currently keep `No Project` as a plain `New Tab` row. Under offline hosts, zero detected agents, search filtering on iPad, or older servers, no quick-launcher row is shown.
- Tapping a glyph or menu item validates the project folder (as `New Tab` does), opens a tab running `command` in that folder, and closes the tab automatically when the PTY exits (`internal/rex/layout_life.go`, `watchExit`).

### Detect installed agents on each host with login-environment commands

| Field | Type | Meaning |
| --- | --- | --- |
| `id` | `string` | Canonical key matching `programs.go` (`claude`, `codex`, `agy`, `omp`, `devin`, `hermes`) |
| `name` | `string` | Display name (`Claude Code`, `Codex`, `Antigravity`, `omp`, `Devin`, `Hermes`) |
| `command` | `[]string` | Exact argv passed to `tab.create` or `session.new_window` |

- **Unix (macOS, Linux)**: combine the session user's login interactive shell `PATH` (2 s probe timeout, 60 s cache), server `PATH`, and common user bin dirs (`~/.local/bin`, `~/.hermes/hermes-agent/.hermes/bin`, `~/.hermes/bin`, `$BUN_INSTALL/bin`, `~/.bun/bin`, `~/.npm-global/bin`, `~/.volta/bin`, `~/.local/share/pnpm`, mise/asdf shims, `~/.cargo/bin`, `/opt/homebrew/bin`, `/usr/local/bin`); check for a regular executable file, and wrap POSIX/fish shells (`zsh`, `bash`, `sh`, `fish`, `ksh`, `dash`) as `[shell, "-lic", "exec '<resolvedPath>'"]` (else `[resolvedPath]`).
- **Windows**: resolve via `exec.LookPath`, registry `PATH`, and common user dirs (`%APPDATA%\npm`, `~/.local/bin`, `~/.hermes/hermes-agent/.hermes/bin`, `~/.hermes/bin`, `$BUN_INSTALL\bin`, `~/.bun/bin`, `%LOCALAPPDATA%\Volta\bin`, `%LOCALAPPDATA%\pnpm`, mise shims), accepting only `.exe` and `.cmd`; wrap with PowerShell (user shell if PowerShell, else `pwsh.exe`, else `powershell.exe`) as `[shell, "-Command", "& '<resolvedPath>'; exit $LASTEXITCODE"]`, or fall back to `[resolvedPath]` (`.exe`) and `[comspec, "/c", resolvedPath]` (`.cmd`).

### Code

- `internal/rex/`: `proto.go` (`CapabilityAgents = "agents.list"`, `AgentInfo`, `Response.Agents`), `agents.go`, `agents_unix.go`, `agents_windows.go`, and `agents.list` handling in `server_ops.go`, `client.go`, `remote.go`.
- `internal/rexapi/`: `agents.go` (`featureAgents = "gorex.agents"`, `methodGorexAgentsList` = `gorex.agents.list`, `agentsListEntry`, `llmsAgents`) wired into `upload.go`, `methods.go`, `help.go`.
- `ios/GoRex/`: `Rex/Host.swift` (`Host.Agent`, `Host.agentsFeature`, `newWindow(in:cwd:command:)`, `newLooseTab(command:)`, `shell(cwd:command:)`), `Rex/Demo.swift` (`claude`, `codex`, `agy`), `Rex/IPadSidebarModel.swift` (`IPadSidebarLaunchers`), `Views/HostSection.swift` (`newProjectTab(_:command:)`, `ProjectLaunchersSheet`), `Views/IPadSidebar.swift` (`quickLauncherRow`, `newProjectTab(_:on:command:)`, `newLooseTab(on:command:)`).
- Desktop (`hostconn.go`, `app.go`, `state.go`, `projects_sidebar.go`): cache `[]rex.AgentInfo`, `newTabInWithCommand`, `newTabOnWithCommand`, and launcher row rendering.
- Web (`web/src/hostconn.ts`, `projectops.ts`, `projectsidebar.ts`, `web/index.html`): `agentsFeature`, `Agent`, `newWindow`/`newTab` command param, and launcher cluster styling.

## Failure modes

- **Slow or broken login shell `PATH` probe (Unix)**: the 2 s timeout aborts the shell probe and detection falls back to server `PATH` plus common user binary directories.
- **Older server without `gorex.agents`**: clients leave `agents` empty and render plain `New Tab`; calling `gorex.agents.list` directly returns `not_supported`.
- **Missing project folder or offline host**: launching an agent triggers the same folder/offline error handling as plain `New Tab`.

## Alternatives

- **Monochrome pinned glyphs + `▾` on `New Tab` row**: chosen by user decision, because it keeps 1–2 everyday agents one tap away without outshining running tab tiles or wrapping on narrow phones.
- **Horizontal bar of full brand tiles (implemented first, then revised)**: rejected by user decision, because saturated tiles outshone live tabs and crowded on hosts with many CLIs.
- **Agents only inside `▾` menu (no pinned glyphs)**: rejected by user decision, because frequent agents should take one tap.
- **Stay in shell after exit (`claude; exec zsh -l`)**: rejected by user decision; exiting the agent should close the tab directly.
- **Icon + text label per agent / client-side hardcoded list**: rejected, because labels wrap on phones and hardcoded lists show uninstalled CLIs.

## Security

- `gorex.agents.list` reveals only which of six fixed known agent binaries exist on the session user's `PATH`, accepts no arbitrary paths or commands, and uses the same authorization as `gorex.dir.list` and `session.create`.

## Migration

- Fully additive: older servers omit `agents.list`/`gorex.agents` (clients show plain `New Tab`), and older clients ignore the capability.

## Tests

- **Go (`internal/rex/agents_test.go`, `internal/rexapi/agents_test.go`)**: fake `PATH` detection, non-executable/missing binaries, generated Unix/Windows commands, `gorex.agents.list`, welcome gating, help schema, `/llms.txt`, and `not_supported`.
- **Desktop (`projectui_test.go`)**: `ui.NewTester` verifying launcher row render and agent-command tab launch, plus real-window screenshot.
- **iOS (`ios/GoRexTests/`) & Web (`web/src/`)**: `Host.Agent` parsing, `newWindow` command payload, iOS Simulator screenshot, and web `npm test` + `npm run check`.
