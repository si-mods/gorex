---
name: NET-005
description: "Desktop GoRex connects to remote hosts over ssh:// using pooled system ssh and forwards the client SSH agent into remote sessions over the host link. Use when you change desktop SSH hosts, SSH agent forwarding, or the ssh.agent capability."
metadata:
  created: "2026-11-29"
  updated: "2026-11-30"
---

# NET-005: Desktop SSH hosts and SSH agent forwarding

Status: phases 1 and 2 built.

This doc extends [`IOS-023`](IOS-023-ssh-hosts.md) to desktop GoRex and adds transport-independent SSH agent forwarding over the existing GoRex host link ([`NET-002`](NET-002-host-links.md)).

## Problem

Desktop GoRex reaches a remote host only through tailcat or Tailscale discovery (`hosts.go`, `internal/rex/remote.go`). A user whose remote machine exposes only OpenSSH `sshd` cannot add it from the desktop app or CLI. Rex Go (iOS) already accepts `ssh://` hosts ([`IOS-023`](IOS-023-ssh-hosts.md)), but the desktop app refuses `ssh://` in `ValidRemoteAddress`.

Remote sessions also have no access to the local SSH agent on the user's workstation. Running `git pull` or `ssh` inside a remote pane fails unless the user copies private keys to the remote machine or opens a separate `ssh -A` session. Forwarding must work on both tailcat hosts and `ssh://` hosts without depending on `ssh -A`.

## Goal

- The desktop Add Remote Host form and CLI (`gorex hosts add`, `gorex -S ssh://...`) accept `ssh://[user@]host[:port][/socket]`.
- An `ssh://` host connects on macOS, Linux, and Windows using only `sshd` on the remote machine, with no new listener, port, or certificate.
- A changed SSH host key is refused with a clear message, and first-contact host keys are never silently accepted.
- Removing an `ssh://` host closes its pooled SSH connection and removes its local forwarded socket.
- A global switch and a per-host opt-in switch (both default off) forward the client's local SSH agent into remote panes over the existing GoRex host link, setting `SSH_AUTH_SOCK` to a server-side `0700` socket.
- With agent forwarding off, `SSH_AUTH_SOCK` is unset in remote panes.
- Agent forwarding works on tailcat hosts and `ssh://` hosts alike, and old servers and old clients stay compatible with no new required wire fields.

## Non-goals

- Interactive SSH password or passphrase prompts on desktop. OpenSSH runs non-interactively with `SSH_ASKPASS_REQUIRE=force` on macOS/Linux and key/agent-only on Windows so connects fail fast without hanging; users authenticate via `ssh-agent` or unencrypted keys and trust new host keys with `ssh` first.
- Remote GoRex installation (`rex server install ssh://`). A host without a running GoRex or Rex socket reports an explicit error.
- Desktop SSH key generation or storage ([`IOS-026`](IOS-026-ssh-keys.md)). Desktop GoRex uses the system `ssh` configuration and local SSH agent.
- Forwarding key-mutating agent operations (`SSH_AGENTC_ADD_IDENTITY`, `SSH_AGENTC_REMOVE_IDENTITY`, `SSH_AGENTC_LOCK`). The proxy forwards only identity listing and signing requests.
- Retroactively injecting `SSH_AUTH_SOCK` into shells that already started before forwarding was enabled. New sessions created while forwarding is active receive the socket path.

## Design

### Behavior

#### Phase 1: Desktop `ssh://` hosts

1. In Settings › Remote Hosts, the user clicks Add Remote Host and chooses between **Address** and **SSH** via a segmented switcher (matching Rex Go's `HostForm` in [`IOS-023`](IOS-023-ssh-hosts.md)).
   - In **SSH** mode, the dialog scans `~/.ssh/config` (including `Include` files) for concrete `Host` aliases and lists them for one-click quick connect, above structured fields: **Hostname** (required; pasting an `ssh://` URL auto-fills the fields), **Port** (optional, default 22), **Username** (optional, defaulting to `~/.ssh/config`), **Socket** (optional absolute path such as `/run/gorex/server.sock`), and **Name** (optional, defaulting to `user@host` or `host` and shown as the dynamic placeholder). Per-field inline validation explains invalid values under the relevant field, and **Pair as** is hidden.
   - In **Address** mode, pasting `ssh://alice@alice-laptop`, `ssh://alice@alice-laptop:2222`, or `ssh://alice@alice-laptop/run/gorex/server.sock` also works directly (unmasking the field, hiding **Pair as**, and defaulting **Name** to the SSH target if left blank).
   - The CLI also accepts `gorex hosts add <name> <address>` and `gorex -S ssh://alice@alice-laptop ls`.
2. Desktop GoRex validates and builds the address using the [`IOS-023`](IOS-023-ssh-hosts.md) grammar (`ParseSSHAddress` / `BuildSSHAddress`), with `user` optional so `~/.ssh/config` defaults apply.
3. On macOS and Linux, GoRex opens one pooled system `ssh` ControlMaster per host and forwards the remote GoRex Unix socket to a local AF_UNIX socket under `GOREX_DIR/ssh/` (or a per-process atomic `os.MkdirTemp` `0700` directory if `GOREX_DIR` exceeds the Unix `sun_path` limit). On Windows, Win32-OpenSSH cannot streamlocal-forward a Unix socket, so GoRex opens one pooled in-process `golang.org/x/crypto/ssh` client per host (reading `~/.ssh/config` via `ssh -G` when available, verifying `~/.ssh/known_hosts`, authenticating via the Windows OpenSSH agent pipe `\\.\pipe\openssh-ssh-agent` and unencrypted `IdentityFile` keys, and opening `direct-streamlocal@openssh.com` channels directly to the remote Unix socket, as Rex Go does in [`IOS-023`](IOS-023-ssh-hosts.md)). Pooled connections close on app quit (`OnBeforeQuit`), on CLI exit, and on host removal.
4. If the address omits `/socket`, GoRex runs socket discovery over the ControlMaster to locate the remote GoRex or Rex socket.
5. Where the host's sshd opens no Unix socket at all — Win32-OpenSSH's `direct-streamlocal` cannot open a Windows AF_UNIX socket ([#2321](https://github.com/PowerShell/Win32-OpenSSH/issues/2321)) — the server also listens on `127.0.0.1` with a token, writes `{"port","token"}` to `$GOREX_DIR/ssh-tcp.json` (0600), and the client reaches that listener through the SSH session's TCP forwarding (`direct-tcpip` on Windows, `ssh -O forward -L` on macOS and Linux), sending the token first. Discovery asks for the Unix socket first, then for `ssh-tcp.json` with the Windows shell, then a Unix one; a restarted server's new port and token are picked up on the next connect.
6. Host keys follow OpenSSH `known_hosts` semantics (`StrictHostKeyChecking=ask`). A changed key is refused immediately with a clear error. An unknown host key or a password/passphrase prompt triggers the non-interactive `SSH_ASKPASS` helper (`SSH_ASKPASS_REQUIRE=force`), which records the prompt and exits non-zero immediately so `ssh` never hangs or silently trusts a key. Password and passphrase prompts are unsupported; users load keys in `ssh-agent` and verify new host keys with `ssh` first.
7. Once connected, the host behaves like any other remote host: session list, panes, layout sync, reconnect after the SSH link drops, and diagnostics showing the `ssh` transport tag. In Settings › Remote Hosts, each `ssh://` host row also displays its `ssh://` target (while tailcat addresses stay hidden as secrets), matching Rex Go's `HostRow`. When the desktop app is running, `gorex hosts add` and `gorex hosts rm` route through the local server's command channel so the app stays the single writer of `hosts.json`.
8. Removing the host sends `ssh -O exit` to the ControlMaster, kills its process group if needed, and removes the local control and forwarded sockets.

#### Phase 2: SSH agent forwarding

1. Settings › Remote Hosts adds a global **SSH Agent Forwarding** switch (default off) and an **Agent socket** field (default empty, which uses `$SSH_AUTH_SOCK`, or a custom path such as 1Password or Secretive).
2. Each host row in Settings › Remote Hosts has a per-host **Forward SSH agent** switch (default off, enabled when the global switch is on).
3. When both switches are on and the remote server advertises the `ssh.agent` capability, the client opens a reverse-stream connection (`op: "ssh.agent"`) over the existing host link (tailcat or `ssh://`).
4. The remote server creates an atomic `0700` directory with an `agent.sock` Unix socket owned by the session user and returns its path. Under `GOREX_SESSION_USER` (where `GOREX_DIR` is root's `0700` directory), the server places the socket in an atomic `os.MkdirTemp` `0700` directory chowned to the session user so sessions can traverse it. Stale `ag-*` directories under `GOREX_DIR/agent` are swept on server startup.
5. Every remote session created while forwarding is active (via `create`, `tab.create`, `pane.split`, `delegate`, or `teleport`) gets `SSH_AUTH_SOCK=<agent.sock>`. Every remote session created while forwarding is off has `SSH_AUTH_SOCK` unset so the remote host's own agent does not leak into remote panes.
6. When a program inside a remote pane connects to `$SSH_AUTH_SOCK` (for example `ssh-add -l` or `ssh -T git@github.com`), the server forwards the ssh-agent protocol v1 frame over the `ssh.agent` stream to the client. The client bounds concurrent in-flight requests (`maxAgentInflight = 8`, replying `SSH_AGENT_FAILURE` when full), forwards allowed requests to its local agent socket, and returns the reply. If the agent tunnel drops while the host link remains up, the desktop app re-forwards with exponential backoff.
7. When the forwarding client disconnects or disables forwarding, the server closes the listener and removes `agent.sock` and its directory.

### Model

- **Address grammar**: `ssh://[user@]host[:port][/socket]`. Passwords (`user:pass@`), queries (`?`), fragments (`#`), spaces, control characters, empty hosts, and leading `-` in user, host, or socket are refused.
- **Host storage (`hosts.json`)**: `Address` remains an opaque string. `Host` gains an optional `ForwardAgent bool` (`json:"forwardAgent,omitempty"`), defaulting to `false`.
- **Client settings (`settings.json`)**: `SSHAgentForward bool` (`json:"sshAgentForward,omitempty"`) and `SSHAgentSocket string` (`json:"sshAgentSocket,omitempty"`), both defaulting to off / empty.
- **Wire protocol**: `Hello.Capabilities` adds `CapabilitySSHAgent = "ssh.agent"`. `Request` adds optional `SSHAgent string` (`json:"sshAgent,omitempty"`) on `hello` (`"none"` when a remote client connects with forwarding off). A dedicated stream header `{"op":"ssh.agent","conn":"<id>"}` establishes the reverse tunnel and answers `{"socket":"<path>"}`.
- **Binary framing on `ssh.agent`**: each frame is `[uint32be reqID][uint32be payloadLen][payload]`. `payload` is the ssh-agent protocol v1 message body without the outer 4-byte agent length prefix. Maximum frame payload is 256 KiB. Allowed client-to-agent request types are `SSH_AGENTC_REQUEST_IDENTITIES` (11), `SSH_AGENTC_SIGN_REQUEST` (13), and `SSH_AGENTC_EXTENSION` (27). All other types return `SSH_AGENT_FAILURE` (5).

### Code

- `internal/rex/ssh_addr.go`: `SSHAddress`, `ParseSSHAddress`, `IsSSHAddress`, `ValidRemoteAddress` extension.
- `internal/rex/ssh_unix.go` and `internal/rex/ssh_other.go`: pooled system `ssh` ControlMaster manager (`sshPool`), `ssh -G` config inspection, remote socket discovery, `-L` streamlocal forwarding (`ExitOnForwardFailure=yes`, `StreamLocalBindUnlink=yes`, `StreamLocalBindMask=0177`), `SSH_ASKPASS` bridge (`SSH_ASKPASS_REQUIRE=force`), host-key error classification, `CloseSSHHost`.
- `internal/rex/agent_forward.go`, `internal/rex/agent_forward_unix.go`, `internal/rex/agent_forward_other.go`: server-side `0700` Unix socket listener, multiplexed protocol v1 framing, `keptConn` lifecycle binding, client-side `StartSSHAgentForward` proxy, and `ResolveSSHAgentSocket` (env + custom + known 1Password/Secretive paths).
- `internal/rex/proto.go`, `internal/rex/server.go`, `internal/rex/server_ops.go`, `internal/rex/session.go`, `internal/rex/layout_apply.go`: `CapabilitySSHAgent`, `ssh.agent` stream dispatch in `Server.handle`, `keptConn` agent policy and socket tracking, `sessionEnv` `SSH_AUTH_SOCK` injection or stripping.
- `internal/hosts/hosts.go`: optional `ForwardAgent` field.
- `internal/cli/hosts_cmd.go`: `gorex hosts add` and `gorex hosts rm` subcommands accepting `ssh://` and tailcat addresses.
- `hosts.go`, `hostsview.go`, `settings.go`, `locales/*.json`: `ssh://` add flow without tailcat pairing, `ssh` transport badge in `hostDiag`, `CloseSSHHost` on `removeHost`, global agent forwarding switch and socket path setting, per-host agent forwarding toggle, and `StartSSHAgentForward` lifecycle in `runHost`.

## Alternatives

- **In-process `golang.org/x/crypto/ssh` client on desktop**: avoids spawning `ssh`, but loses `~/.ssh/config` (`ProxyJump`, `Match`, `IdentityAgent`, `Include`, certificates, FIDO2/hardware keys) that desktop users rely on. System `ssh` with `ControlMaster` honors the user's full OpenSSH config, matching upstream Rex's CLI.
- **Using `ssh -A` for agent forwarding**: works only over `ssh://`, breaks on tailcat hosts, and exposes the agent to every command on the SSH session rather than only GoRex panes. Tunneling protocol v1 frames over the GoRex host link works identically across tailcat and `ssh://`.
- **Multiplexing agent frames as JSON lines on the control connection**: simpler connection count, but base64-encodes binary signatures and mixes agent I/O with control keepalives. A dedicated `ssh.agent` stream matches `attach`, `file.put`, and `teleport` and binds cleanly to `keptConn`.

## Security

- **SSH admission and host keys**: authentication and authorization rest on OpenSSH `sshd` and the remote socket's peer credentials. `StrictHostKeyChecking=ask` never silently accepts unknown keys. Changed keys fail immediately. Leading `-` in host, user, or socket is rejected and `--` separates SSH options from the destination to prevent option injection.
- **Local tunnel sockets**: `ControlPath` and forwarded sockets live in a `0700` directory with `StreamLocalBindMask=0177` (mode `0600`).
- **Agent forwarding risk (same as `ssh -A`)**: while agent forwarding is active, any process running as the remote user or as remote `root` can connect to the server-side `agent.sock` and request signatures from the client's local SSH agent. Forwarding is therefore off by default both globally and per host.
- **No key persistence**: private keys never leave the client's local agent. No key or signature is written to disk. The server-side socket exists only while a forwarding client is connected, lives inside a `0700` directory, and is removed on disconnect.
- **Filtered agent operations**: the client proxy rejects key-mutating agent requests (`ADD_IDENTITY`, `REMOVE_IDENTITY`, `LOCK`, `UNLOCK`) with `SSH_AGENT_FAILURE`.

## Migration

- `hosts.json`: `Address` stays an opaque string. `ForwardAgent` is optional with `omitempty` and defaults to `false`. Old builds ignore unknown JSON keys, and new builds read old `hosts.json` files without migration.
- `settings.json`: `sshAgentForward` and `sshAgentSocket` are optional with `omitempty`, defaulting to off and empty.
- Wire protocol: `CapabilitySSHAgent` is additive under `ProtocolVersion = 3`. An old server omits `"ssh.agent"` from `Hello.Capabilities`, so a new client skips agent forwarding and connects normally. An old client never sends `"ssh.agent"` or `Request.SSHAgent`, so a new server behaves as before.

## Tests

- `internal/rex/ssh_addr_test.go`: `ParseSSHAddress` valid forms, optional user/port/socket, percent-decoding, and refusals (password, query, fragment, spaces, control chars, leading `-`, relative socket, bad port).
- `internal/rex/ssh_unix_test.go`: `ssh -G` parsing, `ControlMaster` + `-L` forward end to end against a local test `sshd` or fake `ssh` script, socket discovery, host key changed refusal, non-interactive unknown host key refusal (no hang), reconnect after drop, and `CloseSSHHost` cleanup.
- `internal/rex/agent_forward_test.go`: end-to-end agent forwarding over a GoRex server with an in-process `golang.org/x/crypto/ssh/agent` keyring (`List` and `Sign` succeed, `Add`/`Remove` refused), `0700` socket permissions, socket removal on disconnect, `SSH_AUTH_SOCK` set when forwarding is on and unset when forwarding is off, and backward compatibility with old server / old client.
- `internal/hosts/hosts_test.go`: loading an old `hosts.json` without `forwardAgent` decodes cleanly with `ForwardAgent == false`, and round-tripping an `ssh://` host.
- `internal/cli/hosts_cmd_test.go`: `gorex hosts add` and `gorex hosts rm` with `ssh://` addresses.
- Root UI tests (`hosts_test.go`, `TestDesignTokens`, `TestGlassInk`): Add Remote Host accepting `ssh://`, host row showing `ssh` tag and agent forwarding toggle, and Settings global switch.

## Phases

1. Desktop `ssh://` host transport, CLI `hosts add/rm`, and Add Remote Host UI support on macOS and Linux.
2. Transport-independent SSH agent forwarding over the host link (`ssh.agent`), global and per-host opt-in UI, and backward-compatibility tests.
