---
name: MOD-025
description: "A host's CLI or agent writes UTF-8 text to a connected Rex Go client's clipboard through client.perform (clipboard.write), gorex copy, and the built-in gorex skill. Use when you change client.clipboard.write, clipboard.write in perform.go, gorex copy, the built-in gorex skill guide, or iOS clipboard perform handling."
metadata:
  created: "2026-12-05"
  updated: "2026-12-05"
---

# MOD-025: Writing a connected client's clipboard

Status: proposal.

This doc adds a `clipboard.write` action to the existing `client.perform` channel ([IOS-036](IOS-036-url-open.md)), a convenience `client.clipboard.write` gateway method, a `gorex copy` CLI command, and an entry in GoRex's built-in `gorex` skill. It reuses the gateway's Remote Control gate, client selection, and `client_perform_requested` / `client.reply` lifecycle ([REF-005](REF-005-rex-api.md)).

## Problem

An agent or script on a GoRex host often needs to place text—such as a verification code, a link, a command, or a snippet—onto the user's connected iPhone clipboard. Today, Rex Go only writes `UIPasteboard.general.string` when Ghostty receives an OSC 52 escape sequence from the terminal currently visible on screen (`Ghostty.copy` in `ios/GoRex/Terminal/Ghostty.swift`).

That OSC 52 path fails for agents and background panes for two reasons:

- Agent tool runners capture command stdout in a pipe rather than writing to the GoRex session's PTY, so `printf '\033]52;...'` never reaches Rex Go.
- Even when a program writes OSC 52 to a PTY, `Ghostty.copy` drops it unless that exact pane is currently on screen (`v.onPage == true`).

Meanwhile, the gateway already has a Remote Control–gated `client.perform` channel (`internal/rexapi/perform.go`) and `gorex do` (`internal/cli/do.go`), but `performAsks` only permits `url.open`.

## Goal

- Running `gorex copy "hello"` or piping stdin into `gorex copy` writes the UTF-8 text to the connected Rex Go client's clipboard without requiring OSC 52 or a specific pane on screen.
- Both `client.perform` (`action: "clipboard.write"`) and `client.clipboard.write` enforce the same Remote Control switch, client targeting, and single-reply contract as `url.open`.
- GoRex's built-in `gorex` skill (`internal/cli/skill.go`) documents `gorex copy` so any coding agent running inside GoRex knows how to copy text to the user's connected device.
- Failures—empty text, oversized text, Remote Control off, app in background, disconnected or ambiguous client—return clear, actionable errors with zero silent drops.

## Non-goals

- Reading a client's clipboard from the host. Clipboard access stays write-only (`clipboard-read = deny` in `ios/GoRex/Terminal/Ghostty.swift`, `not_found` in `internal/rexapi/blocks.go`).
- Copying images or rich pasteboard types. This doc covers UTF-8 plain text only.
- Writing the clipboard while Rex Go is suspended in the background. iOS suspends background sockets and restricts background pasteboard writes; the user must bring Rex Go to the foreground.
- Desktop or web client targets in the first phase. The gateway's `canPerform` targets `kind == "app"` clients at API revision 19 or later, which is Rex Go today.
- A separate standalone skill outside the built-in `gorex` skill stub.

## Design

```text
Agent / User (`gorex copy` or `gorex do client.clipboard.write`)
        |
        v
Gateway (`internal/rexapi/perform.go`)
  1. validate UTF-8 text (1..262144 bytes)
  2. check host Remote Control & pickPerformClient
  3. send `client_perform_requested` (action="clipboard.write", args.text)
        |
        v
Rex Go (`ios/GoRex/Rex/Host.swift` -> `PerformRunner`)
  1. check device Remote Control switch & foreground active state
  2. write `UIPasteboard.general.string = text`
  3. show brief toast ("Copied to clipboard")
  4. send `client.reply` ({copied: true, bytes: N})
```

### Reuse `client.perform` with `clipboard.write` and add `client.clipboard.write`

- `performAsks` (`internal/rexapi/perform.go`) accepts `"clipboard.write"` alongside `"url.open"`, requiring `args.text` as a non-empty valid UTF-8 string of at most `262144` bytes (`256 KiB`, `maxClipboardBytes`).
- A `256 KiB` cap keeps the JSON-escaped `client_perform_requested` event safely below the control WebSocket's `1 MiB` (`maxMessage`) frame limit even when text contains heavy escaping.
- `methodClientClipboardWrite` (`internal/rexapi/perform.go`, registered as `"client.clipboard.write"` in `internal/rexapi/methods.go`) accepts `{text, client_id?}` and delegates to `g.perform(c, id, "clipboard.write", args{"text": ...}, performDefaultTimeout)` with the existing `15s` default timeout (`1ms`–`120s` via `client.perform`).
- `help.go` and `doc.go` document `client.clipboard.write` and update `client.perform` to list both `url.open` and `clipboard.write`.

### Write `UIPasteboard.general.string` on Rex Go only when active and permitted

- `Host.swift` dispatches `client_perform_requested` through a shared perform runner (`ClientPerformRunner` or `URLOpenRunner` extended) that routes `"url.open"` and `"clipboard.write"`, and answers `not_supported` for unknown actions.
- For `"clipboard.write"`, Rex Go checks `RemoteControl.isOn` first; when off, it replies `{code: "remote_control_off", message: RemoteControl.hint}` and shows the same Remote Control alert as [IOS-036](IOS-036-url-open.md).
- Rex Go checks `UIApplication.shared.applicationState == .active`; if the app is backgrounded or inactive, it replies `{code: "app_inactive", message: "Rex Go is not in the foreground. Open Rex Go on the device and try again."}` instead of performing a silently dropped pasteboard write.
- Rex Go validates `text` (non-empty, `<= 262144` UTF-8 bytes; otherwise replies `bad_text`), assigns `UIPasteboard.general.string = text` on the main actor, posts a short toast (`"Copied to clipboard"`, reusing [IOS-034](IOS-034-toasts.md)), and replies `{copied: true, bytes: text.utf8.count}` once via `PerformCalls`.

### Add `gorex copy` CLI and document it in the built-in `gorex` skill

- `gorex copy [-S HOST] [-c CLIENT] [--json] [TEXT...]` (`internal/cli/copy.go`, wired in `internal/cli/commands.go`) joins positional `TEXT` arguments with a single space, or reads from `stdin` when no positional arguments are given (failing with usage if stdin is a TTY with no arguments).
- Reading from `stdin` lets users and agents pipe multiline text, JSON, or command output (`git rev-parse HEAD | gorex copy`) without shell-escaping `KEY=VALUE` arguments as `gorex do` requires.
- `gorex copy` rejects empty input or input exceeding `262144` bytes before opening a gateway connection, calls `client.clipboard.write` via `rexapi.CallGateway` (reusing `gatewayEndpoint` from `internal/cli/do.go`), prints `copied` (or raw JSON with `--json`) on success, and exits non-zero with the gateway error on failure.
- `gorexGuide` (`internal/cli/skill.go`) adds `gorex copy` to the Commands block and a short note explaining when to use it ("Copy text to a connected device's clipboard, such as a paired iPhone running Rex Go; reads args or stdin; use `-c CLIENT` when several clients are online"). Because `gorex skill setup` installs a stub that runs `gorex __internal skill`, upgrading GoRex updates every agent's skill automatically.

## Failure modes

| Failure | User / agent sees | Recovery |
| --- | --- | --- |
| Remote Control off on host or device | `remote_control_off`: `"Turn on Remote Control in Settings > General on the device."` (device also shows alert) | Enable Remote Control in Settings > General and retry |
| Rex Go is in the background or screen locked | `app_inactive` (or `client_unavailable` if socket dropped) | Bring Rex Go to the foreground and retry |
| No app client online | `bad_request`: `"no app client is online to perform actions..."` | Open Rex Go paired to this host and retry |
| Multiple app clients online without `-c` | `bad_request` listing eligible `client_id` values | Pass `-c <client_id>` |
| Older Rex Go build (pre-`clipboard.write`) | `not_supported`: `"This app cannot perform clipboard.write."` | Update Rex Go |
| Text empty or over `262144` bytes | Local CLI usage/limit error or `bad_request` before reaching the client | Trim text or share as a file via `url.open` (`file:`) |
| Client disconnects mid-call or exceeds `15s` timeout | `client_unavailable` or `timeout`, plus `client_perform_ended` on the client | Reconnect and retry |

## Alternatives

- **Reuse `client.perform` (`clipboard.write`) (chosen)**: Zero new event types, reuses Remote Control, `pickPerformClient`, `PerformCalls`, and timeout handling, because `client.perform` was built specifically for host-to-client device actions.
- **Keep OSC 52 and teach agents to write to a session PTY**: Poor fit, because agent Bash tools capture stdout, writing raw bytes into a live PTY collides with running TUI programs, and `Ghostty.copy` drops writes from non-visible panes.
- **Add a new `internal/rex` session-server RPC and broadcast event**: Poor fit, because Rex Go connects to the `internal/rexapi` gateway, not the Unix socket protocol, so it would duplicate the perform broker already in `internal/rexapi/perform.go`.
- **Create a separate standalone skill instead of updating `gorexGuide`**: Poor fit, because GoRex already maintains one self-updating built-in skill (`gorex __internal skill`) for all `gorex` CLI commands.

## Security

- **Consent**: Both host-side Remote Control (`g.remoteControlOn()`) and device-side Remote Control (`RemoteControl.isOn`) must be enabled, matching `url.open`.
- **Visibility**: Rex Go shows a brief `"Copied to clipboard"` toast whenever a host writes the clipboard, so background or unexpected overwrites are never silent.
- **No read-back**: The action is strictly write-only; the reply returns only `{copied: true, bytes: N}` and never returns prior clipboard contents.
- **Memory bound**: Both the CLI/gateway and the iOS client enforce the `262144`-byte UTF-8 ceiling before writing to `UIPasteboard`.

## Migration

- No saved files, session IDs, or wire frame formats change. `client_perform_requested` and `client_perform_ended` already exist at API revision `19` (`performRevision`).
- An older Rex Go build receiving `action: "clipboard.write"` already replies `not_supported` (`URLOpenRunner.run`), so no API revision bump is required.
- Agents using the `gorex` skill stub pick up `gorex copy` automatically after upgrading the `gorex` binary without re-running `gorex skill setup`.

## Tests

- `internal/rexapi/perform_test.go`: `client.clipboard.write` and `client.perform action=clipboard.write` happy path, empty text, invalid UTF-8, `262144`-byte boundary and `262145`-byte rejection, Remote Control off, zero/multiple clients, timeout, and client disconnect.
- `internal/rexapi/contract_test.go`: add `client.clipboard.write` to the gateway method list and verify `help` entry.
- `internal/cli/copy_test.go`: positional args, multiline stdin pipe, TTY-with-no-args usage error, empty/oversized input rejection, `--json` output, and `-c CLIENT` forwarding.
- `internal/cli/skill_test.go`: verify `gorex __internal skill` includes `gorex copy`.
- `ios/GoRexTests/ClipboardWriteTests.swift`: pure decision tests for valid text, empty text, `262144`-byte limit, Remote Control off, inactive app state, single-reply guarantee, and unknown action `not_supported`.

## Phases

1. Gateway (`client.clipboard.write` and `clipboard.write` in `perform.go`), `gorex copy` CLI, built-in `gorex` skill update, and iOS `clipboard.write` handler + toast in one PR.

## Open questions

- **Toast copy**: Show `"Copied to clipboard"` alone, or include the host name (`"Copied from alice-laptop"`) so multi-host users know which host wrote the clipboard? Recommendation: `"Copied from <host>"` when the host has a display name, falling back to `"Copied to clipboard"`.
- **Foreground-only vs. silent best-effort**: Should `clipboard.write` fail fast with `app_inactive` when `applicationState != .active`, or attempt `UIPasteboard.general.string = text` anyway? Recommendation: fail fast with `app_inactive` so agents never falsely tell the user the copy succeeded when iOS blocked it.
