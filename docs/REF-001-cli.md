---
name: REF-001
description: "The `gorex` command line: the commands that drive sessions without a window, and the agent hooks. Use when you add or change a CLI command."
metadata:
  created: "2026-10-28"
  updated: "2026-12-05"
---

# REF-001: gorex command line

Status: reference. It describes the code in main.

`gorex` is the same binary as the GoRex app: invoking it with no arguments starts the app, and invoking it with a subcommand drives sessions without opening a window. Passing `-S HOST` before a command targets a saved host from `hosts.json` (by name, alias, or address) instead of the local server.

```text
Shell / Agent ──(gorex CLI)──► Local server (GOREX_SERVER / server.sock)
                    │
                    ├──(-S HOST)────────► Remote host (hosts.json / address)
                    └──(do / rexapi)────► Rex API gateway (rexapi.sock / URL)
```

## Inherit session context from environment variables

Every local terminal opened by GoRex receives these environment variables:

| Variable | Meaning |
| --- | --- |
| `GOREX_SESSION` | The terminal's session ID, used as the default target when `-s` is omitted. |
| `GOREX_BIN_DIR` | Directory prepended to `PATH` containing a `gorex` shim pointing at the app binary. |
| `GOREX_SERVER` | Server socket path; `gorex` connects to it and starts no other server unless `GOREX_DIR` overrides it. |
| `GOREX_PANE` | Pane ID, set on panes created by the app. |
| `GOREX_HOST` / `GOREX_CLIENT` | Set on app panes for a remote host (`GOREX_HOST`) or local host (`GOREX_CLIENT`). Headless server panes for a client with no window get `GOREX_CLIENT` only. |

- A session created by a remote client receives `GOREX_SESSION` but no `gorex` shim, so the remote shell does not mistake this machine's local socket for its own.
- Local-only commands (`hosts`, `remote`, `server`, `update`, `omarchy`) reject `-S`. `action` works remotely when Remote Control is enabled on the target host; `layout` reads any allowed host's layout (Share Layout has been removed).

## Command synopsis

```sh
gorex ls [--json]
gorex clients [--json]
gorex do [-S HOST] [-s SESSION] [-c CLIENT] [--json] METHOD [KEY=VALUE...]
gorex [-S HOST] layout [--json]
gorex [-S HOST] projects [--json]
gorex [-S HOST] project ls [--json] | new [NAME] [--dir DIR] [--space SPACE] [--color COLOR] [--json] | rename PROJECT NAME [--json] | move [--no-project] SESSION [PROJECT] [--json]
gorex [-S HOST] new [--project PROJECT] [--dir DIR] [--name NAME] [--agent NAME] [--json] [-- COMMAND...]
gorex [-S HOST] tab new [--project PROJECT] [--dir DIR] [--name LABEL] [--agent NAME] [--json] [-- COMMAND...]
gorex [-S HOST] tab list [--project PROJECT] [--json]
gorex split [-s SESSION] [--down] [--dir DIR] [--agent NAME] [--json] [-- COMMAND...]
gorex close [-s SESSION] [--tab] [--json]
gorex rename [-s SESSION] [--json] NAME
gorex icon [--bg HEX] [--fg HEX] [--mode mono|color] [--format svg|png] FILE|clear
gorex pack ls [--json] | search [QUERY] [--json] | install [--name ID] [--json] ID|DIR|GIT_URL | update [--check] [ID] | rm ID
gorex send [-s SESSION] [--key KEY]... [--enter] [--agent NAME] [--json] [TEXT...]
gorex paste [-s SESSION] [--agent NAME] [--json] TEXT...
gorex capture [-s SESSION] [--history BYTES] [--raw] [--json]
gorex wait [-s SESSION] [--json] (--exit | --idle | --status STATE | --contains TEXT | --takeover) [--timeout D]
gorex run [--json] [--dir DIR] -- COMMAND...
gorex events
gorex hosts [ls] [--json]
gorex [-S HOST] pair [--json]
gorex prompt ls [--json] | show [--json] NAME
gorex [-S HOST] prompt run [--project PROJECT] [--dir DIR] [--agent ID] [--name NAME] [--mode full|read-only|yolo] [--session SID] [--resume ID] [--label KEY=VALUE]... [--async] [--keep] [--timeout D] [--cancel-on-timeout] [--json] NAME [-- EXTRA...]
gorex skill show|setup|status|remove [--agent NAME] [--project] [--dry-run] [--json]
gorex remote status [--json] | tailscale on|off | address | key | relay HOST|default | reachable IP|off | enable | disable | control on|off | pair start|stop | pending | approve KEY|CODE | reject KEY|CODE | allow NAME KEY | revoke KEY
gorex server status [--json] | restart | upgrade
gorex update
gorex config path | config check [FILE] | config reload | config get agent-highlight [--json] | config set agent-highlight on|off
gorex omarchy status [--json] | bind [--keys KEYS] | unbind [--json]
gorex action run [-s SESSION] [--json] ACTION [KEY=VALUE...]
gorex float [new|toggle|hide-all|raise|lower|cycle|move|resize|dock] [-s SESSION] [--json] [KEY=VALUE...]
gorex teleport [--json] PANE HOST
gorex rex-import [--rex SOCKET] [--session LABEL|ID] [--shell] [--resize] [--json]
gorex rex-mirror --session ID --block ID [--label LABEL] [--socket PATH] [--resize]
gorex version [--json]
```

## Resolve targets and guard ephemeral servers

- **Target resolution**: a target matches a full session ID, a workspace/tab/pane label, a 1-based position in `ls`, or an ID suffix of at least 4 characters. Flag precedence is `-b` (pane label) > `-w` (tab label) > `-s` (session); an ambiguous target exits `3`.
- **Ephemeral server guard**: `new`, `tab new`, `split`, `close`, and `delegate` refuse to mutate a server whose `GOREX_DIR` lies under the system temporary directory, exiting `2` and naming the directory so leaked test env vars do not capture real work. Set `GOREX_ALLOW_EPHEMERAL=1` to opt in for E2E tests; read-only commands (`ls`, `layout`, `tab list`, `capture`, `wait`, `projects`, `version`) still run. `delegate --json` includes `serverDir` (omitted with `-S`).

## Manage projects, tabs, panes, and input

### Create and organize sessions

- **`projects` / `project`**: `projects` (and `project ls`) lists IDs, names, folders, tabs, and panes; `project new` creates a project and its first tab; `project rename` renames it; `project move` moves a session's tab into another project (or out with `--no-project`) without stopping processes.
- **`new` and `delegate`**: `new` opens a tab in a project and prints its session ID. Without `--project`, it resolves `GOREX_SESSION`'s project, then the active project in `Store.Windows` (or the matching/MRU project on a headless host), exiting `3` if no project exists. `delegate` creates a tab via `tab.create` in `--dir`'s project (never an orphan). `ls` shows project, program, and directory; `ls --json` includes `agentActor` (`createdBy`, `lastCliInputAt`, [`DSK-016`](DSK-016-agent-pane-highlight.md)).
- **`tab new` and `tab list`**: `tab new` opens a one-pane tab (`--json` prints `{session, project, projectId, tab, name}`), using `--project`, then `GOREX_SESSION`'s project, then an open window's project, and exits `3` listing projects rather than falling back to MRU. `tab list [--project PROJECT]` prints tab ID, label, project, and pane session IDs (`--json` adds `projectId`).
- **`split`, `close`, `rename`, `events`**: the session server mutates the layout directly so open windows update immediately and closed windows pick it up on launch. `events` streams layout, session, and human takeover (`"event":"takeover"`) changes as JSON lines, including remote hosts when `-S` is set.

### Send input, capture output, and wait on state

- **`send` and `paste`**: `send` types without attaching (`--enter` presses Return); `paste` uses the terminal paste path. `--agent NAME` on `new`, `tab new`, `split`, `send`, and `paste` sets the tab's agent badge (default `cli`); `config set agent-highlight on|off` toggles the highlight and badge in `settings.json`.
- **`send --key KEY`**: sends text first, then each `--key` in order, then Return for `--enter`, encoded by the server for the program's active terminal modes (e.g. `up` sends `ESC O A` in application cursor mode). Accepts letters, digits, US punctuation, `enter`, `escape`/`esc`, `tab`, `space`, `backspace`, `delete`, `insert`, `home`, `end`, `pageup`, `pagedown`, arrows, `f1`–`f24`, and W3C codes (`KeyM`), with case-insensitive modifiers `shift`, `ctrl`, `alt`/`option`, and `super`/`cmd`/`meta`. Shifted punctuation must be sent as text (`shift+1` is refused); example for flushing a queued turn in Antigravity: `gorex send -s <id> --key alt+m`.
- **`capture`, `wait`, `run`**: `capture` prints screen text or `--raw` escape sequences (`--history BYTES` includes scrollback). `wait` blocks until `--exit`, `--idle`, `--status STATE`, `--contains TEXT`, or `--takeover` ([`DSK-016`](DSK-016-agent-pane-highlight.md)), with `--timeout 0` (default) waiting forever; `--exit` returns the program's exit code, other conditions exit `0`, timeout exits `1`. `run` creates a session, runs the command, prints the final screen, and returns the program's exit code.

## Drive remote hosts, gateways, packs, and the desktop

| Command group | Behavior and key rules |
| --- | --- |
| `clients`, `hosts`, `pair` | `clients` prints principal, peer key, remote/kept flags, and attached seconds. `hosts` lists saved names and aliases (addresses hidden). `pair` prints the built-in Tailscale QR (no credential; `-S` reads from host hello; `--json` prints address; exits `1` if Tailscale is off or signed out). |
| `do` | Calls one Rex API gateway method ([`REF-005`](REF-005-rex-api.md)) locally or via `-S` (saved host, `unix://PATH`, `host:port`, `http://host:port`; saved tailcat hosts lack keys so use their Rex API address or run on the host). `-s`/`-c` set `session_id`/`client_id`; `KEY=VALUE` parses as JSON when valid, else string. Prints `opened` target for `{"opened": ...}`, else JSON. Exits `1` on method error (with `error` JSON on stdout under `--json`), `4` if no gateway. Example: `gorex do client.url.open url=https://example.com` (`remote_control_off` when Remote Control is off). |
| `remote` | `status` hides address and prints `key=`; `key` prints local client key; `relay HOST\|gorex` sets relay ([`NET-004`](NET-004-public-relay.md)); `control on\|off` persists across remote-access toggles (destructive actions stay refused); `pending` lists JSON requests (address codes first, then tailcat keys); `approve CODE` works only when one code waits (with two+, `reject CODE` all and retry); keys approve/reject tailcat requests. |
| `server` & `update` | `server restart` stops the local server so the next launch/command recreates layout shells with the same IDs and directories (old output lost; exits `0` ok, `1` too old, `4` unreachable). `server upgrade` hands off in place on macOS/Linux keeping shells and output (requires newer executable mtime; same build is no-op; older or same-mtime different path refused). `update` installs Linux signed releases in place (warns if dpkg-managed; `/opt` needs owner/`sudo`) and hands off the server; macOS uses Check for Updates. |
| `pack` | `pack ls` lists installed icon packs and themes (`kind`: `icon-pack` or `theme`; shows recorded version without network). `pack update [--check] [ID]` compares registry `ref` (else `version`) against install record (`pack.json` or `"version unknown"` when missing), keeping pack name so active themes stay active ([`MOD-012`](MOD-012-program-icon-packs.md)). `pack rm ID` deletes the pack or theme and its assets. |
| `prompt` | Manages built-in and user Markdown prompt templates (`<dataDir>/prompts/<name>.md`, overriding built-ins of the same name; [`MOD-025`](MOD-025-cli-prompts.md)). `prompt ls` (alias `prompts`) lists templates; `prompt show NAME` prints the body; `prompt run [--project PROJECT] NAME [-- EXTRA...]` delegates the resolved prompt via `delegate`. |
| `omarchy` | Follows Omarchy desktop palette when `appearance.theme` is unset and `appearance.omarchy` is not false ([`DSK-015`](DSK-015-omarchy.md)). `status` exits `0` with/without Omarchy; `bind [--keys KEYS]` writes `SUPER + SHIFT + R` between `-- gorex omarchy: begin` and `-- gorex omarchy: end` in Hyprland's `bindings.lua`; `unbind` removes it. `bind`/`unbind` exit `1` without Omarchy and refuse symlinks and `-S`. |
| `action`, `float`, `teleport`, `rex-import` | `action run` executes a built-in window action (values stay strings). `float` runs `float.*` window actions (`new`, `dock`, etc.). `teleport PANE HOST` moves a local pane to a host ([`DSK-003`](DSK-003-teleport.md)), printing the new session ID and exiting `1` if the server cannot show it. `rex-import` mirrors a Rex server into spaces/tabs/panes via `rex-mirror` (or `--shell`; `--resize` passes pane size; tracked in `rex-import.json`; same as **Space ▸ Import from Rex**). |
| `gorex rexapi` | Separate gateway command family ([`REF-005`](REF-005-rex-api.md)): `lan on\|off\|status\|listen\|allow\|deny\|token\|legacy`, `tailscale on\|off\|login\|logout\|rename\|status`, `pair`, and `call METHOD [JSON]`. Runs automatically inside the server when LAN or built-in Tailscale is enabled. |

## Exit codes

| Code | Meaning |
| --- | --- |
| `0` | Success. |
| `1` | Command or method failed (also timeout in `wait`, or Omarchy absent in `omarchy bind`/`unbind`). |
| `2` | Usage error, or mutation refused on an ephemeral temp `GOREX_DIR`. |
| `3` | No such session/target, ambiguous target, or no project available for `new` / `tab new`. |
| `4` | Server or Rex API gateway unreachable, or server did not stop on `server restart`. |
| `130` | Interrupted by signal. |

`run` and `wait --exit` pass through the child program's exit status (which can collide with `1`–`4`). `wait --json`, `run --json`, and `action run --json` print JSON while keeping the same exit code.

## Set up agent skills and session-start hooks

Because local terminals put `gorex` on `PATH`, agents can drive panes directly (`gorex new --dir /tmp/demo`, `gorex send -s <id> --enter 'make test'`, `gorex wait -s <id> --contains FAIL --timeout 120s`, `gorex capture -s <id>`). `gorex skill setup` installs a thin `gorex` skill pointing at the binary's own guide (`gorex skill show`) so upgrades refresh agent instructions automatically.

| Agent | Detection directory | Skill path (account) | Session-start hook file (account) | Project-scope (`--project`) |
| --- | --- | --- | --- | --- |
| Claude Code (`claude`) | `~/.claude` | `~/.claude/skills/gorex` | `~/.claude/settings.json` | `.claude/skills/gorex`, `.claude/settings.local.json` |
| Codex (`codex`) | `~/.codex` | `~/.agents/skills/gorex` | `~/.codex/hooks.json` | `.agents/skills/gorex` (hooks skipped: per-project trust prompt) |
| Antigravity CLI (`agy`) | `~/.gemini/antigravity-cli` or `~/.gemini/config` | `~/.gemini/config/skills/gorex` | `~/.gemini/config/hooks.json` | `.agents/skills/gorex`, `.agents/hooks.json` |
| Devin (`devin`) | `~/.config/devin` or `$XDG_CONFIG_HOME/devin` | `~/.agents/skills/gorex` | `~/.config/devin/config.json` | `.agents/skills/gorex`, `.devin/config.json` |
| OpenCode (`opencode`) | `~/.config/opencode` or `$XDG_CONFIG_HOME/opencode` | `~/.agents/skills/gorex` | None | `.agents/skills/gorex` |
| Pi (`pi`) | `~/.pi/agent` or `$PI_CODING_AGENT_DIR` | `~/.agents/skills/gorex` | None | `.agents/skills/gorex` |

- With no agent detected, `setup` writes only `~/.agents/skills/gorex`. Passing `--agent NAME` sets up that agent even if its directory is absent; unknown agent names error.
- Session-start hooks run `gorex __internal session-start --agent NAME`, injecting session/pane/connection context (as `hookSpecificOutput.additionalContext` JSON for Devin, with POSIX `sh -c "gorex.cmd ..."` on Windows) and labeling the pane when `--pane-naming` is on. Only GoRex's own hook entry is touched; invalid JSON files are reported as conflicts instead of overwritten.
- `skill status [--json]` reports `missing`, `current`, `outdated`, or `conflict` per agent. `skill setup --dry-run` previews without writing; `--force` overwrites a user-authored `gorex` skill.
- `skill remove` removes GoRex's skill and hook from all known agents (including uninstalled ones) plus legacy Pi/omp extensions, never deleting files GoRex did not write. `gorex __internal skill` and `gorex __internal session-start` are internal entry points. Host add/remove commands are out of scope for this CLI slice.
