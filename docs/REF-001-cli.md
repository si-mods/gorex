---
name: REF-001
description: "The `gorex` command line: the commands that drive sessions without a window, and the agent hooks. Use when you add or change a CLI command."
metadata:
  created: "2026-10-28"
  updated: "2026-11-29"
---

# REF-001: gorex command line

Status: reference. It describes the code in main.

`gorex` is the same binary as the app. From a terminal it drives sessions
without opening a window; with no arguments it starts the app.

`-S HOST` before a command uses a saved remote host from `hosts.json`, by
its name or its alias, or an address, instead of this machine's server. Local-only commands (`hosts`,
`remote`, `server`, `update`) do not apply remotely. `action` applies remotely when the host turns Remote
Control on; `layout` reads a host's layout, which every client the host lets in may read (Share Layout
is gone: a host's layout is where its projects and tabs live).

Every local terminal GoRex opens gets:

- `GOREX_SESSION`, the session the terminal belongs to, which commands
  use when `-s` is not given.
- `GOREX_BIN_DIR`, and that directory at the front of `PATH`, where a
  `gorex` shim points at the app binary.
- `GOREX_SERVER`, the server's socket. `gorex` in the terminal connects
  to it, and starts no other server, unless `GOREX_DIR` names another.
- A pane made by the app also gets `GOREX_PANE`, and `GOREX_HOST` for a
  remote host's pane or `GOREX_CLIENT` for a local one. A pane the server
  made for a client with no window open gets `GOREX_CLIENT` only.

A session a remote client created does not get the shim: its shell is
already reachable from another machine, and the shim would make this
machine's local socket look local. It still gets `GOREX_SESSION`.

## Commands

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
gorex wait [-s SESSION | --lifecycle ID [--owner OWNER]] [--json] (--exit | --idle | --status STATE | --contains TEXT | --takeover) [--timeout D]
gorex delegate [--agent ID] [--dir DIR] [--name NAME] [--mode MODE] [--resume ID] [--timeout D] [--cancel-on-timeout] [--async] [--keep] [--id TASK_ID] [--owner OWNER] [--ttl D] [--json] -- PROMPT...
gorex delegate --session SESSION [--timeout D] [--json] -- PROMPT...
gorex delegate --result SESSION [--json]
gorex lifecycle list [--owner OWNER] [--prefix PREFIX] [--state STATE]... [--project PROJECT] [--space SPACE] [--json]
gorex lifecycle get ID [--owner OWNER] [--capture] [--json]
gorex lifecycle close ID [--owner OWNER] [--keep-branch] [--force] [--json]
gorex lifecycle reap [--owner OWNER] [--prefix PREFIX] [--state STATE]... [--idle-for D] [--include-failed] [--force] [--dry-run] [--json]
gorex run [--json] [--dir DIR] -- COMMAND...
gorex events
gorex hosts [ls] [--json]
gorex [-S HOST] pair [--json]
gorex skill show|setup|status|remove [--agent NAME] [--project] [--dry-run] [--json]
gorex remote status [--json] | tailscale on|off | address | key | relay HOST|default | reachable IP|off | enable | disable | control on|off | pair start|stop | pending | approve KEY|CODE | reject KEY|CODE | allow NAME KEY | revoke KEY
gorex server restart | upgrade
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

`pack ls` lists the installed icon packs and themes. Each `--json` item has
a `kind` (`icon-pack` or `theme`); its other fields are as before. The text
form ends each line with the kind. `pack rm ID` removes the icon pack or the
theme (with its assets) of that ID.

`pack update [ID]` fetches the registry and installs again each installed
icon pack and theme whose registry entry differs from what its install
record says: the `ref` when the registry pins one, else the `version`. A
pack with no record, from an older build or a local install, gets the update;
its installed version is then the one its `pack.json` declares, or "version
unknown" for a theme. With an `ID` it updates only that pack and says
when it is up to date. `--check` lists the updates and installs none. The
update keeps the pack's name, so a theme in use stays in use. `pack ls`
shows the recorded version of a theme; it does not fetch the registry. See
[`MOD-012`](MOD-012-program-icon-packs.md), Updates.

`omarchy` reports an Omarchy desktop ([`DSK-015`](DSK-015-omarchy.md)) and
keeps the optional key binding. GoRex follows the desktop's palette by
itself: on a machine with Omarchy, while `appearance.theme` is unset and
`appearance.omarchy` is not false, it takes the theme's colors when it
starts, and repaints the window when the desktop changes theme. It writes
nothing into the desktop's configuration. `omarchy status` shows the
detection and its root, the theme name and mode, whether the window
follows the desktop, and the keys of the binding; `--json` prints one
object, and the command exits 0 with or without Omarchy. `omarchy bind`
adds a `SUPER + SHIFT + R` binding to Hyprland's `bindings.lua`
(`--keys KEYS`), and `omarchy unbind` removes it. The binding sits between
`-- gorex omarchy: begin` and `-- gorex omarchy: end`, so a write replaces
it and every other line of the file stays. `bind` and `unbind` exit 1 on
a machine without Omarchy, and refuse a symlinked file. Each changes this
machine's files, so `-S` is refused.

Targets are a full session ID, a workspace, tab or pane label, a position
in `ls` (1 is the first), or the end of an ID (at least four characters).
`-b` chooses a pane label, `-w` a tab label; `-b` wins over `-w`, which
wins over `-s`. An ambiguous target exits 3. `rename` gives a pane a label.

`new`, `tab new`, `split`, `close` and `delegate` refuse to change sessions
when the server's directory lies under the system temporary directory, as one named
by a `GOREX_DIR` a test exported is: that server and its sessions go away
with the test, so a shell that inherited the variable would send its work
there. The refusal exits 2 and names the directory; `GOREX_ALLOW_EPHEMERAL=1`
opts in, which an isolated end-to-end test sets explicitly. Read-only
commands (`ls`, `layout`, `tab list`, `capture`, `wait`, `projects`,
`version`) still work. `delegate --json` includes `serverDir`, the directory
of the server the task went to (omitted with `-S`).

- `projects` (and `project ls`) lists the host's projects with their IDs, names,
  folders, tabs and panes. `project new` creates a project for a folder and opens
  its first tab in it; `project rename` renames a project; `project move` moves a
  session's tab into another project (or out of projects with `--no-project`)
  while keeping its running processes.
- `new` opens a tab in a project and prints its session ID. Without `--project`,
  it places the tab in the caller's `GOREX_SESSION` project, else the active
  project in `Store.Windows` (or the matching/most recently used project on a
  headless host), and exits 3 when the server has no project yet. `ls` shows
  each session's project alongside its program and directory, and `ls --json`
  includes `agentActor` (`createdBy` and `lastCliInputAt`) on every session
  ([DSK-016](DSK-016-agent-pane-highlight.md)). `delegate` places its tab the
  same way: a `tab.create` in the project of its `--dir`, never an orphan
  session.
- `tab new` opens one tab with one pane in a project and prints the pane's
  session ID; `--json` prints `{session, project, projectId, tab, name}`.
  Without `--project`, it uses the caller's `GOREX_SESSION` project, else the
  project an open window shows, and exits 3 listing the projects when neither
  names one; it never falls back to the most recently used project. `--dir`
  sets the starting directory, `--name` the tab label, and the command after
  `--` runs in the new pane. `tab list [--project PROJECT]` prints each tab's
  ID, label, project and pane session IDs (`--json` adds `projectId`), so a
  caller can pick a `-w` target before splitting.
- `send` types without attaching; `--enter` presses Return. `paste` uses
  the terminal's paste path, which programs can handle differently. `--agent NAME`
  on `new`, `tab new`, `split`, `send`, and `paste` sets the agent badge label
  shown on the tab (default `cli`). `config set agent-highlight off|on` toggles
  the pane highlight and tab badge in `settings.json`.
- `send --key KEY` presses a named key or chord, as `alt+m`, `ctrl+c`,
  `shift+tab`, `escape`, `up` or `f5`; repeat it for several keys. The
  text goes first, then each key in order, then Return for `--enter`. The
  server encodes each key as the program's terminal modes ask, as a
  window's keystroke is: `up` is `ESC O A` in application cursor mode.
  Keys are letters, digits, the punctuation of a US keyboard, `enter`,
  `escape` (`esc`), `tab`, `space`, `backspace`, `delete`, `insert`,
  `home`, `end`, `pageup`, `pagedown`, the arrows, `f1` to `f24`, or a
  W3C code such as `KeyM`. Modifiers are `shift`, `ctrl`, `alt`
  (`option`) and `super` (`cmd`, `meta`). Names ignore case: `Alt+M` is
  `alt+m`, and only `shift` adds shift. Write a shifted character such
  as `!` as text: `shift+1` is refused, as the character it types depends
  on the keyboard layout. An agent TUI that queues input during a turn
  often has a key to send it now, as Alt+M in Antigravity:
  `gorex send -s <id> --key alt+m`.
- `capture` prints the screen as text, or the escape sequences with
  `--raw`.
- `wait --exit` exits with the program's status; the other conditions
  exit 0, and a timeout exits 1. `--timeout 0` (the default) waits forever. `--takeover` waits until human UI input takes over an agent-driven session ([DSK-016](DSK-016-agent-pane-highlight.md)).
  `wait --lifecycle ID [--owner OWNER] --status STATE` waits for a tab the
  server manages for a caller ([MOD-017](MOD-017-lifecycle.md)): it
  subscribes to the server's events before reading the record, so no
  transition between the two is lost, and returns as soon as the record
  reaches the state — `ready` already passed by `busy` or `idle` — or
  exits 1 at once when it fails or closes first. `--status` defaults to
  `ready`, and `--json` prints the record.
- `delegate` starts an agent turn in a tab the server manages
  ([MOD-017](MOD-017-lifecycle.md), [MOD-016](MOD-016-peer-delegation.md)),
  waits for the prompt to be accepted, and with no `--async` for the turn.
  `--keep` leaves the tab open after a clean synchronous exit, which closes
  it otherwise (keeping the worktree); `--async` returns as soon as the
  instance is ready. `--id TASK_ID` and `--owner OWNER` (default `delegate`)
  name the instance, so a repeat call with the same pair and options returns
  the tab that is already there and a different spec exits 1 with a
  conflict; `--ttl D` closes the instance once it has sat idle or failed for
  that long. `--session SESSION` and `--result SESSION` read and continue an
  existing instance, by its ID or a pane's session ID. `--json` prints the
  fields it always did (`session`, `agent`, `status`, `result`, …) plus
  `lifecycle: {id, owner, state}` when the server serves the protocol. On a
  server without it, `--id`, `--owner` and `--ttl` exit 1, and the call
  keeps the `delegate` ops.
- `lifecycle` reads and ends the tabs the server manages for callers
  (`gorex delegate` among them), by the caller's `(owner, id)`:
  `list` filters `--owner`, `--prefix`, `--state`, `--project` and
  `--space`; `get` prints one record, `--capture` its live screen;
  `close` ends the tab, keeping the git branch and worktree with
  `--keep-branch` (the default; `--keep-branch=false` removes a clean
  worktree, never forcing one), and refusing a tab a human took over
  unless `--force`; `reap` closes the idle (not updated for `--idle-for`),
  expired or failed (`--include-failed`) records a filter selects,
  `--dry-run` naming them, and leaves a taken-over tab unless `--force`.
  A JSON `list` is `{"lifecycles": […]}`, `close` and `get` the record,
  and `reap` `{"reaped": […], "skipped_taken_over": […]}`.
  The server itself sweeps every minute: an idle or failed instance whose
  `ttl_ms` (`delegate --ttl`) passed is closed unless a human took it over,
  and a worktree is never force-removed by that sweep.
- `run` creates a session, runs the command, prints what the screen shows
  when it ends, and exits with the program's status.
- `split` changes the layout; the command after `--` runs in the new
  pane, or a shell does. The session server makes the change, and an
  open window shows it at once, a closed one as it opens. `close` and
  `rename` work the same way.
- `events` prints each layout, session, or human takeover (`"event":"takeover"`) change as one JSON line; with a
  remote host, it subscribes to that host's layout and takeover events too.
- `clients` prints the principal, peer key, whether it is remote, through a
  kept connection, and how many seconds it has been attached.
- `do` calls one method of the Rex API gateway (`gorex rexapi`, [REF-005](REF-005-rex-api.md)):
  the gateway of this machine, or the one `-S` names. `-s` and `-c` set
  `session_id` and `client_id`; the other `KEY=VALUE` pairs are the
  method's arguments, each a JSON value when it reads as one
  (`timeout_ms=5000`, `args={"url":"https://example.com"}`) and the
  string otherwise. `--json` prints the result as JSON; without it a
  `{"opened": …}` result prints what opened it, and any other result
  prints as JSON. A method's error exits 1, with its code and message on
  stderr and, with `--json`, an `error` object on stdout; no gateway
  there exits 4. `gorex do client.url.open url=https://example.com`
  asks the single online app client to open a URL, while Remote Control
  is on: the code is `remote_control_off` otherwise. `-S` takes a
  gateway address as well as a saved host: `unix://PATH`, `host:port`
  or `http://host:port`; a saved tailcat host's gateway takes a key this
  command does not carry, so name that host's Rex API address, or run
  the command on the host.
- `hosts` lists saved remote hosts, each by its name and the alias it was
  given in GoRex, if any; addresses stay hidden.
- `pair` prints the QR code another device scans to reach a server in Rex:
  this machine's built-in Tailscale address, which holds no credential, or
  with `-S` a host's, which its hello carries. `--json` prints the address
  alone. A server with built-in Tailscale off, or not signed in, sends
  none, and the command exits 1 saying so.
- `remote status` shows the local server's remote access without its
  address; `key=` is the host's public key. `remote key` prints this
  machine's client key, for a host's allowlist or a relay operator's
  list. `remote relay HOST` homes the address on a relay of one's own,
  `remote relay gorex` on the team's (docs/NET-004-public-relay.md).
  `remote control on|off` lets paired clients run app actions through the
  window. It applies to every paired client, and persists even while remote access is off.
  Destructive actions stay refused.
- `remote pending` prints the pairing requests as JSON: those by address
  first, each with its code, name and source, then those over tailcat,
  with their key. `remote approve CODE` approves the request by address
  of that code, only while it is the one waiting; with two or more, reject
  them all with `remote reject CODE` and ask again. A key approves or
  rejects a request over tailcat.
- `server restart` stops the local server, and the next one starts the
  sessions of the layout again, as one after a crash does: new shells at
  the directories their panes were in, with the same ids, so the windows
  attach to them; what the old ones printed is gone. Quit and End All
  still ends sessions. It starts no server itself: the open app
  reconnects and starts the next one, else the next `gorex` command or
  the next launch does, which brings the sessions back; until then none
  runs. Run inside a pane, it tells of the new shell first, then ends
  with the pane. It exits 0 when it is done, 1 when the server is too old
  to bring its sessions back (quit it once with Quit and End All, or kill
  it), and 4 when no server runs or the server did not stop.
- `server upgrade` hands the local server over to the executable you
  invoked on macOS or Linux. Shell processes and their output survive
  while clients reconnect. The executable's modification time must be
  newer than the server's, as for an app-initiated upgrade. The exact
  build already running is a no-op; an older build, or a different path
  with the same modification time, is refused.
- `update` checks the signed release feed and installs a newer version
  where the executable is on Linux: the directory it runs from, which the
  user running the command must be able to write, so a system install
  under `/opt` takes its owner or `sudo`. It installs without opening a
  window and hands the running server over to the new build, which keeps
  its sessions. Use the same `GOREX_DIR` as the server if you set one.
  When a dpkg package installed the build, `update` names it first: that
  package replaces the build at its next upgrade. On macOS use Check for
  Updates in the app.
- `rex-import` reads a Rex server and makes its sessions in GoRex: a space
  per session, a tab per window, a pane per block. Each pane runs this
  program's `rex-mirror`, which draws the Rex block and types into it, or
  runs a shell in its directory with `--shell`; `--resize` lets a mirror
  give the block the pane's size. Sessions already imported are recorded
  in `rex-import.json` in the data directory and left alone.
- `rex-mirror` is what those panes run; it needs the GoRex window open for
  the import, not to mirror.
- The window's **Space ▸ Import from Rex**, and the palette's *Import from
  Rex*, do what `rex-import` does with mirrors, for every session not
  recorded yet.
- `action run` runs a built-in action by its ID, through the window.
  Values after the action are strings; the CLI does not guess types.
- `float` floats or docks panes through the window: `new` opens a floating
  terminal, `dock` puts the focused float back among the tiled panes, and
  the other subcommands name the `float.*` actions.
- `teleport` moves a pane of this machine to a host
  ([DSK-003-teleport.md](DSK-003-teleport.md)), named as `-S` names one: by its name as
  Remote Hosts shows it, or its address. It prints the new session's ID
  there, and has the server show the pane as that session, with or
  without a window; with no tab showing the pane, its session ends and
  the new one waits on the host; when the server cannot show the new
  session, as of a host the window does not know, both stay and it exits
  1.

`gorex rexapi` is not a command of this line: it serves Rex's API to Rex
clients from the server the app already runs. The server runs that
gateway itself while the local network listener or built-in Tailscale is
on; `gorex rexapi` alone runs one of its own, for development.
`gorex rexapi lan on|off|status`, `gorex rexapi lan listen HOST:PORT`,
`gorex rexapi lan allow|deny NETWORK`, `gorex rexapi lan token
show|rotate` and `gorex rexapi lan legacy add|remove|list ADDRESS` set
the listener on the local network and its pairing token; `gorex rexapi tailscale on|off|login|logout|rename|status`,
`gorex rexapi pair`, the gateway's own view of the first, and `gorex
rexapi call METHOD [JSON]` talk to the gateway. See [REF-005-rex-api.md](REF-005-rex-api.md).

Exit codes: 0 ok, 1 failed, 2 usage, 3 no such session or target, 4
server unreachable. A signal exits 130. `run` and `wait --exit` return the
program's own status, which can collide with 1–4; the rest return the
codes above. `wait --json`, `run --json` and `action run --json` print a
JSON object while keeping the same exit status.

## Agents

A local session's shell already has `gorex` on `PATH`, so an agent can run:

```sh
gorex new --dir /tmp/demo
gorex send -s <id> --enter 'make test'
gorex wait -s <id> --contains FAIL --timeout 120s
gorex capture -s <id>
```

### The skill and its hooks

`gorex skill setup` installs a `gorex` skill that points at the guide the
installed binary prints, so upgrading GoRex updates what agents are told.
It finds Claude Code (`~/.claude`), Codex (`~/.codex`), Antigravity CLI
(`~/.gemini/antigravity-cli` or `~/.gemini/config`), Devin
(`~/.config/devin`, or `$XDG_CONFIG_HOME/devin`), OpenCode
(`~/.config/opencode`, or `$XDG_CONFIG_HOME/opencode`), and Pi
(`~/.pi/agent`, or `$PI_CODING_AGENT_DIR`). A named `--agent` is set up
even when its directory is absent; an unknown one is an error.

The skill goes into Claude Code's own `skills/gorex` directory, into
`~/.gemini/config/skills/gorex` for Antigravity CLI, and into the shared
`~/.agents/skills/gorex` directory that Codex, Devin, OpenCode and Pi
read. With no agent found, only the shared skill is written.

Claude Code, Codex, Antigravity CLI and Devin also get a session-start
hook, added to `~/.claude/settings.json`, `~/.codex/hooks.json`,
`~/.gemini/config/hooks.json` and `~/.config/devin/config.json`. The hook
runs `gorex __internal session-start --agent NAME`, which prints the
session, pane and connection for the agent's context — for Devin as the
JSON `hookSpecificOutput.additionalContext` it expects — and labels the
pane when `--pane-naming` is on. Devin runs hooks through a POSIX shell
on every platform, so on Windows its command is `sh -c "gorex.cmd …"`
rather than `cmd /c`, and the injected context names `gorex.cmd` for the
same reason. Only GoRex's own hook is added or removed: every other
setting and hook is left as it was, and a settings file that
is not valid JSON is reported as a conflict instead of rewritten.

- `gorex skill status` reports each agent and whether its skill and hook
  are missing, current, outdated or in conflict. `--json` has the same
  information for scripts.
- `gorex skill remove` removes GoRex's skill and hook from every known
  agent, including agents no longer installed, and cleans up the skill
  and Pi/omp extension older builds wrote. It never removes a file GoRex
  did not write.
- `gorex skill setup --dry-run` reports without changing anything;
  `--force` replaces a `gorex` skill the user wrote.
- `--project` writes into the current repository instead: the shared
  `.agents/skills/gorex`, with `--agent claude` `.claude/skills/gorex`
  and a hook in `.claude/settings.local.json`, with `--agent agy` a
  hook in `.agents/hooks.json`, and with `--agent devin` a hook in
  `.devin/config.json`. Codex project hooks are
  skipped because Codex asks the user to trust the project and each hook;
  set those up for the account instead.
- `gorex skill show` prints the same guide the skill tells agents to read.
  `gorex __internal skill` and `gorex __internal session-start` are the
  commands the installed files run and are not part of the documented
  command line.

Host add/remove are not part of this slice.
