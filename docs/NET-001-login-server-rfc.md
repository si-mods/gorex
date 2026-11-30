---
name: NET-001
description: "A proposal for a login server with PAM and a per-user session owner. Use when you plan login, PAM or per-user sessions."
metadata:
  created: "2026-10-29"
  updated: "2026-11-30"
---

# NET-001: RFC: login server and PAM

Status: proposal. Not implemented.

Nothing in this RFC is built: no login, no PAM, and no per-principal owner uid. Separate work (#609, extended in #795 and #851) added a single fixed session user (`GOREX_SESSION_USER`) for all sessions on a Linux server. This RFC records the multi-user design and risks; it is not on the current roadmap epic.

## Problem

The shared server runs every session under one OS account. Device pairing identifies a remote client and session ownership labels its principal, but neither enforces an OS privilege boundary: any client's process can read every other client's files, inspect environment secrets, and signal their processes.

## Goal

- Authenticate remote principals via PAM on a single Linux GoRex server and launch each session's PTY under the authenticated Unix uid/gid.
- Enforce per-uid session ACLs so principals cannot read, attach to, or signal another Unix user's sessions.

## Non-goals

- Replacing SSH or claiming SSH equivalence before implementation.
- Tailscale ACLs (a separate identity source that teams can layer in front).
- Windows service accounts (first implementation targets Linux PAM + NSS only).
- Migrating live sessions between OS users.

## Design

```text
Remote client (tailcat) ──► GoRex server (no PAM in-process) ──► Isolated PAM helper
                                   │ (on success: uid/gid/groups)
                                   ▼
                            PTY master (server) ──► PTY slave (setuid/setgid/initgroups + clean env)
```

### Authenticate through an isolated PAM helper and demote each PTY

- A remote client connects over tailcat with its principal key and sends `{"op":"login","login":{"user":"alice","method":"password","secret":"…"}}` (password first; public-key or device methods later).
- The server delegates PAM verification to a separate helper process rather than loading PAM modules in the daemon, and never retains credentials in memory past the exchange.
- On success, the server returns an opaque `login` id plus accepted `uid` and `gid` (never the password), resolves supplementary groups, and spawns the PTY slave with `setuid`, `setgid`, `initgroups`, and a clean environment while keeping the PTY master in the server.
- Later `create` and `attach` calls carry the `login` id; sessions record both Unix `uid` and remote principal, and ACLs require both to match unless an admin explicitly shares the session.
- Logout revokes the login token, drops the client's connections, and terminates sessions as configured.

## Failure modes

- **PAM helper crash or timeout**: fails closed with no session created, never affecting other users' live sessions, and returns a constant-time error that does not reveal whether an account exists.
- **Unauthenticated `create` when login is enabled**: server rejects `create` from paired clients that omit a valid `login` id.
- **Inherited privilege or environment leak**: failing to close fds, drop capabilities, or strip `GOREX_*` / API / remote keys before `exec` would expose daemon secrets to user shells; enforced in the spawn path.

## Alternatives

- **One server demoting each session to the authenticated uid**: chosen, because it provides file and process isolation without managing per-user supervisors or external daemon lifecycles.
- **Keep one OS account**: rejected, because it provides zero isolation between principals (current shared mode).
- **One server process per Unix user**: rejected, because it requires a supervisor, per-user sockets, and cross-daemon coordination.
- **External login service (`systemd-logind`, SSH)**: rejected, because it adds an external dependency and couples session lifetimes to it.

## Security

- Run PAM on a separate socket/helper with rate limiting, constant-time failure responses, and zero logging of passwords or PAM messages.
- Strip server environment (`GOREX_*` internals, API keys, remote keys), close inherited file descriptors, clear capabilities, and apply a restrictive umask before `exec`.
- Keep session files, layouts, and logs per uid; the root daemon never writes into user home directories except through explicit operations.
- Restrict each remote principal to its authenticated uid; require explicit audited action for admin sharing.

## Migration

- Existing remote pairing and single-account shared mode remain unchanged when login is off.
- Layout and session formats gain an optional owner `uid`; legacy layouts without a `uid` remain owned by the server account.

## Tests

- **Isolation**: two authenticated principals on one server cannot read, attach to, or signal each other's sessions.
- **Fail-closed auth**: failed or timed-out PAM exchanges create no session and do not distinguish nonexistent accounts from bad secrets.
- **Visibility & compatibility**: session output, layout sharing, and `gorex clients` report principal and uid consistently; single-account mode is unchanged when login is disabled.

## Open questions

1. **First auth method**: passwords only in v1, or device-bound public-key login from the start?
2. **Root sessions**: how do `sudo` / root-owned sessions interact with layout sharing?
3. **Seat/cgroup management**: should PAM sessions register with `systemd-logind`?
4. **Local CLI access**: how should the server expose per-user sockets to local CLI clients without granting every user access to the root server socket?
