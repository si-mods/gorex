---
name: MOD-022
description: "Each project has a host-owned home page with saved prompt snippets for one-click agent dispatch and a customizable project icon. Use when changing project prompts, project icons, project.update, or the desktop project home view."
metadata:
  created: "2026-12-02"
  updated: "2026-12-02"
---

# MOD-022: Project home, prompt snippets, and project icons

Status: accepted.

This doc adds a per-project home page, host-owned prompt snippets for one-click agent dispatch, and customizable project icons across hosts. It extends [`MOD-002`](MOD-002-projects.md), [`MOD-010`](MOD-010-agent-launchers.md), and [`MOD-020`](MOD-020-orthogonal-primitives.md).

## Problem

Users repeatedly start the same agent workflows in a project (such as `/goal …` or `/loop …`), which requires opening a tab, launching an agent CLI, and retyping or pasting the prompt each time. Projects in the sidebar also all share one `folder` glyph, making visually similar projects harder to scan at a glance. Project metadata already lives on the host that owns the folder (`layout.Workspace`), and `delegate` (`MOD-020`) already launches an agent tab in a project folder and delivers a prompt, but there is no UI surface to store reusable snippets or pick a project icon.

## Goal

- Store reusable `Prompts` snippets and an optional `Icon` glyph name on `layout.Workspace` on each host, alongside `Color` and `Launchers`.
- Expose `prompts` and `icon` in `project.update` (`internal/rex`) and `gorex.project.update` / `gorex.project.list` (`internal/rexapi`) so desktop, iOS, and web share the same host-owned data.
- Keep clicking a project row in the desktop sidebar toggling collapse/expand, and add an explicit Home button on the project row and context menu that opens the Project Home page in the main content area.
- Allow creating, editing, deleting, and one-click dispatching prompt snippets from the Project Home page via `Client.Delegate` (`Async: true`, `Keep: true`), switching focus to the newly opened agent tab.
- Allow picking a project icon from built-in glyphs in the Project Home page and in the project's sidebar context menu.

## Non-goals

- Template variable interpolation (such as `{{branch}}`) in prompt snippets; Phase 1 stores plain text prompts.
- Custom uploaded SVG or PNG project icons; icons come from GoRex's built-in `assets/icons` set.
- iOS (Rex Go) and Web Project Home UIs; Phase 1 ships the host model, Rex API fields, and Desktop UI, while Phase 2 adds iOS and Web views.
- Replacing `New Tab` quick launchers (`MOD-010`) or changing `No Project` workspaces (which have `Dir == ""` and no home page).

## Design

```text
Sidebar Home button ──► Project Home (Desktop) ──► project.update (icon / prompts) ──► Host layout.Workspace
                               │
                               └──► Click "Dispatch" ──► Client.Delegate(Dir, Agent, Prompt, Async, Keep) ──► New Agent Tab in Project
```

### Keep prompt snippets and icon on host-owned `layout.Workspace`

- Add `Icon string` (`json:"icon,omitempty"`) and `Prompts []PromptSnippet` (`json:"prompts,omitempty"`) to `layout.Workspace` in `internal/layout/layout.go`.
- Each `PromptSnippet` carries `ID` (unique within the project), `Title` (1–80 runes), `Prompt` (1–8192 bytes, printable UTF-8 with newlines/tabs), `Agent` (optional canonical CLI ID from `MOD-010`, empty for project default), and `Mode` (optional delegate mode).
- Cap each project at 50 prompt snippets; reject invalid icon names, oversized titles/prompts, empty prompts, or duplicate IDs in `internal/rex/projects.go` before mutating layout state.
- Allow only known built-in glyph names (`folder`, `file-code`, `terminal`, `globe`, `server`, `database`, `cloud`, `cpu`, `layers`, `bot`, `sparkles`, `git-branch`, `app-window`, `sticky-note`, `shield-check`, `activity`, `hard-drive`, `laptop`, `layout-grid`, `house`), with `""` meaning default `folder`.

### Extend `project.update` and Rex API additively

- Add `Icon *string` (`json:"icon,omitempty"`) and `Prompts *[]layout.PromptSnippet` (`json:"prompts,omitempty"`) to `rex.LayoutCommand` (`internal/rex/proto.go`).
- When `Icon != nil`, validate and set `w.Icon` (`""` resets to default `folder`). When `Prompts != nil`, validate, normalize IDs (assigning a random ID if empty), and replace `w.Prompts`.
- Mirror `icon` and `prompts` on `rexapi.ProjectInfo` and `gorex.project.update` (`internal/rexapi/projects.go`) so future iOS and web clients read and write the same host state.
- Bump no breaking protocol version; older servers ignore unknown fields and older clients ignore `icon` and `prompts` in layout JSON.

### Open Project Home from an explicit sidebar entry

- Clicking a project row keeps toggling collapse/expand (`MOD-002`).
- Each folder-backed project row adds a `house` icon button (matching the `+` button's size and visual weight) and a `Project Home` context menu item; clicking either sets `App.homeProject` to that workspace and renders the Project Home page in place of the terminal pane area.
- Clicking any tab, creating a new tab, or dispatching a snippet clears `App.homeProject` and returns to the terminal view.
- Closing a project that is currently open on `App.homeProject` clears `App.homeProject`.

### Dispatch prompt snippets with `Client.Delegate`

- On the Project Home page, clicking `Dispatch` on a snippet resolves the target agent: `snippet.Agent` if non-empty, else the project's first pinned installed agent (`projectLaunchers`), else the host's first detected agent.
- Desktop calls `cl.Delegate(rex.DelegateOptions{Agent: agentID, Dir: w.Dir, Name: snippet.Title, Prompt: snippet.Prompt, Mode: snippet.Mode, Async: true, Keep: true})` on the project's host client (local or remote).
- `doDelegate` (`MOD-020`) starts the interactive agent TUI in `w.Dir`, attaches the new tab to the matching project, and delivers the prompt; Desktop clears `App.homeProject` and focuses the newly created session once its layout update arrives (or immediately selects the session by `DelegateResult.Session`).
- Desktop also renders quick launch buttons (plain shell + detected agents) and an inline/card editor for creating, editing, and deleting snippets, plus an icon picker grid in the Project Home header and an `Icon` submenu in the project's sidebar context menu.

### Code

- `internal/layout/layout.go`: `PromptSnippet`, `Workspace.Icon`, `Workspace.Prompts`, `ProjectIcons`, `ValidatePromptSnippets`, `IsValidProjectIcon`.
- `internal/rex/proto.go` & `internal/rex/projects.go`: `LayoutCommand.Icon`, `LayoutCommand.Prompts`, `UpdateProject` validation and mutation.
- `internal/rexapi/projects.go`: `ProjectInfo.Icon`, `ProjectInfo.Prompts`, `gorex.project.update` handling.
- `symbol.go`: add SF Symbol mappings for `house`, `database`, `hard-drive`, `shield-check`, `layout-grid`.
- `state.go`, `projects_sidebar.go`: copy `Icon` and `Prompts` onto desktop `Workspace`, render `projectFolderTile` using `w.Icon`, add sidebar Home button, `Project Home` and `Icon` context menu items.
- `project_home.go`, `view.go`, `app.go`: `App.homeProject` view state, Project Home page layout, snippet list/editor, icon picker, and `dispatchProjectPrompt`.
- `locales/*.json` & `locales/catalog_gen.go`: localized strings for Project Home, snippet actions, and icon picker.

## Failure modes

- **Host offline when dispatching or saving**: show a toast error and keep the Project Home open so the user does not lose unsaved snippet edits.
- **No agent CLI installed on the host**: show a clear error toast on dispatch; the user can still launch a plain shell tab from the header.
- **Delegate startup fails (overlay/prompt delivery error)**: `MOD-020` closes the orphan tab automatically and returns an error, which Desktop displays in a toast.
- **Older server without `icon` or `prompts` support**: `project.update` ignores unknown fields; reading older `layout.json` defaults `Icon` to `""` (`folder`) and `Prompts` to `nil`.

## Alternatives

- **Store snippets in host-owned `layout.Workspace`**: chosen, because desktop, iOS, and web all connect to the host directly and share snippets without extra sync infrastructure or git noise.
- **Store snippets in `.gorex/prompts.json` inside each repo**: rejected, because users also work in non-git folders or shared repos where personal prompts should not dirty `git status`.
- **Click project row to open Home instead of collapsing**: rejected by user decision, because keeping row click for collapse/expand avoids breaking muscle memory.
- **Paste prompt into active pane instead of opening a new agent tab**: rejected by user decision, because one-click dispatch should start a clean agent tab via `MOD-020`.

## Security

- `project.update` and `delegate` reuse the existing host authorization boundary (`server.sock`, paired devices, tailnet) and add no new listener or credential.
- Snippet count (50), title length (80 runes), prompt length (8 KB), and fixed icon allowlist prevent `layout.jsonl` bloat and path/injection abuse.
- Prompts are only dispatched on explicit user click, never automatically on page load.

## Migration

- All new JSON fields (`icon`, `prompts`) use `omitempty` and default cleanly when absent.
- Existing `layout.json` / `layout.jsonl` files load with `Icon: ""` (rendered as `folder`) and `Prompts: nil`.
- Touches no item in [`invariants.md`](invariants.md) destructively; `gorex server upgrade` preserves `layout.Workspace` fields automatically.

## Tests

- **Model & server (`internal/layout`, `internal/rex/projects_test.go`)**: validation caps, icon allowlist, round-trip persistence, and `project.update` for `icon` and `prompts`.
- **Rex API (`internal/rexapi/projects_test.go`)**: `gorex.project.list` and `gorex.project.update` with `icon` and `prompts`.
- **Desktop (`project_home_test.go`)**: `ui.NewTester` verifying sidebar Home button opens Project Home, creating/editing/deleting a snippet, changing project icon updates `projectFolderTile`, and clicking Dispatch invokes `Delegate` with expected options.
- **Visual verification**: `GOREX_DEBUG` screenshot of the Project Home page and custom project icons in the sidebar (`gorex-ui-testing`).

## Phases

1. **Host model, RPC, and Desktop Project Home + Project Icons**: this PR.
2. **iOS (Rex Go) and Web Project Home + Project Icons**: follow-up PRs reading the same `Workspace.Icon` and `Workspace.Prompts`.
