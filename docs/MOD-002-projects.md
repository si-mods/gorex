---
name: MOD-002
description: "Projects are folders on each host, inside a space, and hosts own them. Use when you change spaces, projects or where layouts live."
metadata:
  created: "2026-11-17"
  updated: "2026-12-02"
---

# MOD-002: Projects: folders on each host, inside a space

Status: built (#775, #776, #778, #779). Replaces the v0.38.0 design (#708).

This doc defines projects as built in v0.41.0 (issues #519 and #771), replacing the v0.38.0 design (#708) where a project replaced a space. It keeps the v0.38.0 folder browser (`dir.list`, `dir.mkdir`), folder check, new-tab-in-folder rule, and Rex Go / web folder sheets.

## Problem

In v0.38.0 and v0.39.0, every project took one top-level group and replaced a space. In practice, users keep a few spaces (such as **Work** and **Life**) that span several hosts, with multiple folder-backed projects per host and several tabs (dev, server, logs) per project (#771). Making each project a top-level manual group split related hosts and projects apart, while a hand-mixed cross-host space was rarely needed.

## Goal

- Organize all clients around one five-level hierarchy: Space → Host → Project → Tab → Pane, following Codex's sidebar model.
- Store every project and its tabs on the host that owns its folder, with no cross-client manifest sync.
- Migrate v0.38.0–v0.40.x layouts without stopping or starting any running shell.

## Design

```text
Space (label on projects) ──► Host (hosts.json) ──► Project (Workspace + Dir) ──► Tab (Window) ──► Pane (Block)
                                       │
                                       └──► No Project (Workspace with Dir == "")
```

### Standardize five levels and one vocabulary across clients

| Level | Word (zh-Hans) | What it is | GoRex code | Rex API |
| --- | --- | --- | --- | --- |
| 1 | Space (空间) | Picker at the top of the sidebar (Work, Life) | Name on each project | None (GoRex only) |
| 2 | Host (主机) | This machine or `alice-tower` | `hosts.json` entry (`internal/hosts`, `Label`) | Gateway |
| 3 | Project (项目) | Folder on the host | `Workspace` with a `Dir` | Session |
| 4 | Tab (标签页) | `dev`, `logs` | `Tab` | Window |
| 5 | Pane (分屏) | One shell in a tab's splits | `Pane` | Block |

- Drop "Session" from UI and docs outside Rex API names (`session.*`, `session_id`); rename Rex Go "Window" (#760) to "Tab" and "Block" to "Pane".
- Use `project_id`, `tab_id`, and `pane_id` in `gorex.*` methods with raw Rex IDs (`session:…`, `window:…`, `block:…`) so IDs pass between Rex and GoRex calls unchanged.
- Allow in-place renaming of every level (space in Edit Spaces…, host alias in host menu, project and tab via Rename…) without altering folders, tabs, or processes.

### Keep projects on their host with one project per folder

- Each host's `internal/layout` stores projects as `Workspace` records (`ID`, `Name`, `Color`, `Space`, `Dir`, `Used`, embedded `Layout`) and drops `Host` from `layout.Workspace` and app `Workspace`.
- `Dir` is absolute, symlink-resolved, disk-cased on Windows (`rex.ProjectFolder`), and unique per host; creating a duplicate returns `code: "exists"` (HTTP 409) with the existing `project_id`, and a project's folder and host never change.
- One workspace per host has `Dir == ""` for **No Project** tabs ("Tabs with no project" on desktop, "No Project" on Rex Go and web), shown in every space; a project with zero tabs stays on its host until closed.
- Order projects by `Used` descending (updated at most once per minute per pane on input, immediately on new tab); projects unused for 30 days collapse under an **Older** row.
- Drop `ShareLayout` (every admitted client reads and follows host layouts; `remote.shareLayoutSet` is a no-op and `remote.status` reports `shareLayout: true`), drop `gorex.spaces_sync` / iCloud copy ([`IOS-004`](IOS-004-centralized-spaces.md)), and move tabs with their panes/processes only within one host (`Move to Project`, `Move out of Project`, or drag).

### Derive spaces from project labels without syncing a list

- A space is a string on projects (`""` is `"Default"`), plus `Store.Spaces` for old/empty names on the host; each client stores space colors, order, expanded projects (`sidebarOpen` / `gorex.web.expanded`), active space/project/tab (`shownProjects` in `settings.json`), window size, and sidebar width locally.
- **New Space…** adds an empty space locally until a project moves into it; spaces with no projects disappear unless created empty on this client.
- **Rename** sends `gorex.space.rename {from, to}` to connected hosts and queues offline renames in `settings.json` (`spaceRenames`) until each host connects.
- **Delete Space…** (all spaces except Default) confirms `"Delete space <name>? Its N projects move to Default. No tab closes."` (noting offline hosts move on reconnect), sends `gorex.space.delete {name}` (falling back to `gorex.space.rename {from: name, to: ""}` on v0.41.0 hosts lacking `spaces.delete`), queues offline hosts as renames to `""`, and switches to Default if shown.

### Browse and create folders on the target host

- `dir.list` (`gorex.dir.list`, welcome `gorex.dir_list`) takes `{path, hidden}` (`""` = home, root on Windows lists drives) and returns `{path, parent, home, dirs, more, code}` with sorted directory names only, capped at 2000 entries (`more: true`), refusing missing/denied paths (`"not_found"`, `"denied"`).
- `dir.mkdir` (`gorex.dir.mkdir`, welcome `gorex.dir_mkdir` / `CapabilityDirMkdir`) resolves absolute, `~`, or home-relative paths through `rex.VolumePath` (refusing drive roots, device, and pipe paths) and creates parents with mode `0755` (`MkdirAll` semantics); both ops use the same authorization as `session.create`.
- **New Project** (host `+`, `⇧⌘N`, palette, or File menu) opens a floating glass sheet modeled on T3 Code's `CommandPalette.tsx`: the path field starts at `~/`, unwraps pasted paths (`resolvePastedPath`), shows hidden folders when the leaf starts with `.`, ranks rows with `scoreQueryMatch` (exact, prefix, boundary, substring, fuzzy), and navigates with `↑`/`↓`/`Tab`/`Enter`/`⌘+Enter`/`Esc` plus native `Choose…` on this machine.
- Submitting a non-existent leaf switches the button to **Create & Add** (calling `dir.mkdir` first); submitting an existing project folder focuses it (asking to move spaces if in another space); opening new tabs (`⌘T`, tab-bar `+`, project `+`/New Tab) starts in the project folder, splits use the pane's start dir, and No Project starts in home.

### Unify sidebar rows, folder tiles, and offline caches across clients

- **Desktop sidebar**: lists added hosts (`hosts.json`, connected or holding a space project; tailnet discovery stays in Add Remote Host, #761) as uppercase section headers with state dot and `+`, flush project rows (`sideRowH`, folder tile `tileW`×`tileH` in neutral face with project-colored `folder` SVG from `assets/icons/`, name, persistent chevron when non-empty, hover/active `+`, no tab count or path), and a `folder-plus` icon at the footer; active open project gets a 4 px outset `groupFace` (2 px gap to neighbors, `sideInsets` 10 px + 8 px sidebar edge) and `liftedPill` active tab; project context menu has New Tab, Rename…, Color, Move to Space, Reveal Folder (local only), and Close Project…; tabs on top show `host › project ▾` in the title bar and that project's tabs in the tab bar.
- **Desktop host layouts**: remote peers may send `tab.set` and `layout.apply` (`rex.remoteCommand`) for that host's own panes only (refusing foreign hosts, invisible places, `windows.set`, `kills.taken`, `show.taken`, `adopt.taken`); browser panes stay visible while notes appear as unavailable (`lockedTabs`); app converts between `appForm` (with `Node.Host`) and `hostForm`, never pushes active-tab changes to hosts, and caches last-seen host layouts in `hosts-layout.json` beside `hosts.json`.
- **Rex Go (iOS)**: top space picker opens an 8 pt drop panel (popover on wide windows) with Edit and New Space; each host renders project cards (12 pt gap, 50 pt min row height / 44 pt touch target, 21×16 DIP raised neutral gradient `projectFolderTile` with hairline border and tight drop shadow, persistent chevron, New Tab row, and an in-memory `collapsed` **No Project** card); wide windows highlight the current open project card (4 pt inset / 18 pt radius under Older) and lift the active tab; `+` opens the folder browser with a Space row (`gorex.project.create`), and tab menus offer `Move to Project` (`gorex.project.move`).
- **Web client**: `projectGroup` / `groupHead` in `web/src/projectsidebar.ts` matches desktop rows (32 px height, 21×16 px radius 4.5 px neutral tile, 200 ms chevron/fold animation via `folds` respecting `prefers-reduced-motion`, 4 px / 20 px radius `.pgroup.face`, `--pill-lift`, 6 px group gap, 10 px insets, `projectNoProjectName`, `gorex.web.expanded` persistence, footer `folder-plus` icon).
- **Offline & background tabs**: clients display offline hosts greyed from their read-only cache (last projects, tab names, program tiles); unshown tabs get program title, icon, and folder from the host's session list without attaching panes (idle shells show shell + folder, clearing stale done/error status).

### Expose versioned project RPCs on the Rex API

- `gorex.projects` in welcome `features` carries `"feature_versions": {"gorex.projects": 2}`; older v0.38.0–v0.40.x hosts without v2 show sessions as No Project tabs and keep adoptions waiting.
- Methods: `gorex.project.create {name, dir, space}` → `{project_id, tab_id}` (`rex.VolumePath` + folder check), `gorex.project.move {tab_id, project_id}` (`""` → No Project), `gorex.project.update {project_id, name?, color?, space?}`, `gorex.project.adopt {project?, tabs: [{title, split}]}` (idempotent, starts no shells, skips unknown panes), `gorex.space.list`, `gorex.space.rename {from, to}`, and `gorex.space.delete {name}` → `{projects}` (`""` fails with `bad_request`).
- Session lists and views attach `project: {dir, space, used, home_machine}` (`{}` for No Project); `home_machine` lets Rex Go 1.1 and v0.39.0 web locate the host, while deprecated `gorex.project.set_home` (local only) and `gorex.spaces_apply` (no-op workspace creation) remain as shims in code until old clients retire.

### Code

- `internal/layout/layout.go`, `internal/layout/migrate.go`: `Workspace` (`Space`, `Dir`, `Used`), `Store.Spaces`, `Store.Adopt`, `RepairHostPanes`, and `unnameProjectTabs` (`layout.tabnames`).
- `internal/rex/`: `ProjectFolder`, `VolumePath`, `dir.list`, `dir.mkdir`, `remoteCommand`, `adopt.taken`, and `remote.shareLayoutSet` shim.
- `internal/rexapi/`: `gorex.project.*`, `gorex.space.*`, `gorex.dir.list`, `gorex.dir.mkdir`, and `feature_versions`.
- Desktop (`projects_sidebar.go`, `hosts.go`, `state.go`): `hostForm`/`appForm`, `hosts-layout.json`, `shownProjects`, `spaceRenames`, `lockedTabs`, `groupFace`, `liftedPill`, and New Project sheet.
- iOS (`ios/GoRex/`) & Web (`web/src/projectsidebar.ts`): `projectFolderTile`, `projectGroup`, `groupHead`, and `gorex.web.expanded`.

## Failure modes

- **Missing project folder**: opening a tab fails with a note offering **Reveal Folder** or **Close Project**; adoptions whose folder is missing place their tabs in No Project.
- **Offline host**: actions fail with a note naming the host; cached projects show greyed and read-only, pending space renames/deletes wait in `spaceRenames`, and pending adoptions show `"Waiting for <host>"`.
- **Duplicate folder or device path**: `gorex.project.create` returns `code: "exists"` (409) with `project_id`; `rex.VolumePath` rejects device/pipe paths and Windows drive roots.
- **Old v0.38.0–v0.40.x host or client**: hosts without `gorex.projects` v2 keep adoptions waiting until upgraded; old clients using `tab.set` with foreign panes trigger `layout.RepairHostPanes` on load and log the offending call.
- **Directory listing overflow**: `dir.list` caps results at 2000 entries and sets `more: true` so large directories never stall the server or UI.

## Alternatives

- **Projects live on their host without client sync**: chosen, because desktop, Rex Go, and web all read the host directly and avoid `gorex.spaces_sync` / iCloud merge conflicts.
- **Spaces as labels on projects instead of a synced space list**: chosen, because no global manifest exists and renames/deletes replay cleanly per host.
- **v0.38.0 top-level projects replacing spaces (#708)**: rejected, because users group multiple hosts and projects inside a few top-level spaces like Work and Life.
- **Bare folder icon in project rows (#832)**: rejected, because a bare icon read as a tab tile; wrapping the folder in a neutral tile of tab-tile size (`#896`) aligns columns and distinguishes projects from running programs.

## Security

- `dir.list` and `dir.mkdir` require the same authorization as `session.create` (a caller that can start a shell can already inspect and create directories) and pass paths through `rex.VolumePath` to block device/pipe paths.
- Remote layout commands (`tab.set`, `layout.apply`) are restricted to the host's own panes; note contents never leave their host and appear to peers as unavailable panes (`lockedTabs`).

## Migration

- No shell stops or starts; tabs that previously spanned multiple hosts split into one tab per host holding that host's panes (floats join their host's split), and the original file is saved as `layout.json.v039`.
- On server load, local projects stay in `"Default"` (duplicate folders merge), old spaces move local tabs to No Project (reusing the first old space's ID as `"Tabs with no project"` for Rex Go 1.1) and register their names in `Store.Spaces`, foreign panes move into `Store.Adopt`, and `unnameProjectTabs` runs once (`layout.tabnames`) to clear v0.41.0/v0.41.1 project-named first tabs.
- As each host connects, desktop sends `gorex.project.adopt`, forgets each adoption on reply (`adopt.taken`), skips ended sessions, and drops stale remote kills from old layouts (keeping app-owned `hosts.json` `Kills`); teleport adopts arriving sessions into No Project.

| Before (v0.39.0, this desktop) | After |
| --- | --- |
| Project `gorex`, folder here, tab `dev` split in 2 local panes | Project `gorex` here, tab `dev`, same split |
| Project `trainer` homed on `alice-tower`, tab `train` (1 pane there) | Project `trainer` made on `alice-tower`, tab `train` in it |
| Space `Work`, tab `api` split: local left, `alice-tower` right | Tab `api` here (left) and tab `api` on `alice-tower` (right), both No Project |
| Project `trainer` on `alice-tower`, tab `mon`: 2 panes there, 1 local | Tab `mon` in `trainer` on `alice-tower` (2-pane split) + tab `mon` here in No Project |
| `alice-tower` offline at upgrade | Adoption waits (`"Waiting for alice-tower"`) and completes on connect |

## Tests

- **Model**: every Migration table case preserves live shells; double adoption is a no-op; project round-trips with space; tab moves preserve panes and processes.
- **Rex API**: `gorex.project.create` validates folder and opens a tab; `gorex.project.move` keeps panes; old clients see sessions unchanged.
- **Desktop**: `ui.NewTester` and `GOREX_DEBUG` screenshots verify space filtering, host `+` project creation, `⌘T` in project folder, folder tiles, and `groupFace`.
- **Rex Go & Web**: simulator test against a real gateway for projects under each host, create, and move; web sidebar `npm test` and `npm run check`.

## Phases

1. **Server model**: `Workspace.Space`, `Used`, unique folder check, drop `Host`/`ShareLayout`, migration + adoptions, `gorex.project.*`/`gorex.space.*` RPCs (#775).
2. **Desktop**: host-owned layouts, adoptions on connect, `projects_sidebar.go`, title bar picker, drag/menu move, space picker, offline `hosts-layout.json` (#776).
3. **Rex Go**: space picker, projects per host, create/move, offline cache, drop manifest, "Window" → "Tab" (#778).
4. **Web client**: unified project sidebar, space picker, create/move, No Project group (#779).
5. **Docs**: update README, [`REF-010`](REF-010-desktop-app.md), [`REF-005`](REF-005-rex-api.md), [`REF-001`](REF-001-cli.md), and mark [`IOS-004`](IOS-004-centralized-spaces.md) replaced.

## Open questions

1. **Project in more than one space**: not planned; Move to Space is the only supported action.
