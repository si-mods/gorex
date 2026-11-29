---
name: IOS-036
description: "Rex Go answers a host's url.open perform call: Safari for a web link, Mail for mailto, the host's loopback relay in an in-app browser, Quick Look for a file, and a question before another scheme opens, with one client.reply and an actionable Remote Control error. Use when you change URLOpen.swift, the client_perform_requested handling in Host.swift, or the Remote Control switch."
metadata:
  created: "2026-11-29"
  updated: "2026-11-29"
---

# IOS-036: A host opens a link on Rex Go

Status: built.

This doc adds the iPhone side of the client perform channel. A host's agent asks the app that is paired with it to open a link, and the app reports what opened. It follows [MOD-005](MOD-005-client-prompts.md)'s call and reply shapes and reuses the port relay of [IOS-014](IOS-014-pane-ports.md), the downloads of [WEB-001](WEB-001-open-files.md), and the API of [REF-005](REF-005-rex-api.md).

## Problem

An agent on the host prints a URL, or names a file, and wants the person to see it. The desktop app can open it. Rex Go could only open a link the person tapped in the terminal, and an agent had no way to ask the phone.

## Goal

- A `client_perform_requested` event with action `url.open` opens its link on the phone, by one router, and reports `client.reply` exactly once.
- The person's data and apps decide what opens: a web page in Safari, a message in Mail, a loopback page through the host's relay in an in-app browser, a file in Quick Look, another scheme only after a confirm.
- A link too long, malformed, or with no route is refused with a `bad_url` or `failed` error; nothing crashes and nothing is silently dropped.
- A refused call because Remote Control is off names `Settings > General` in the words the server uses.

## Non-goals

- A server change. The channel and its revisions are the host's half.
- Opening a loopback page when the phone has no route to the host's network. The relay is [IOS-014](IOS-014-pane-ports.md)'s, and a connection over tailcat or the Unix socket has none.
- A history of performed calls, or a list of links an agent sent.
- Reading a scheme's link in the app without the person's confirmation.

## Design

### Behavior

- The event carries `call_id`, `action`, `args.url` and `timeout_ms`; `client_perform_ended` carries `call_id` and `reason` (`replied`, `timeout`, `cancelled`, `client_gone`).
- `http` and `https` open in Safari and report `safari`.
- `mailto` opens in Mail and reports `mail`.
- A link whose host is `localhost`, `127.0.0.1` or `::1`, with a port, opens through `gorex.port.open` — the same relay the Ports sheet opens — and the relay's address is shown in `SFSafariViewController`, reporting `browser`. The port is the link's, else the scheme's (80 or 443).
- `file:` downloads the path through the existing `download` call for the terminal on screen and shows `.html` / `.htm` in `HTMLViewerController` (`opened: "html"`), `.md` / `.markdown` in `MarkdownPreviewController` (`opened: "markdown"`), and any other file in Quick Look (`opened: "quicklook"`). A preview already up is dismissed before the new one presents, so files do not stack.
- Any other scheme shows an alert that names the scheme. Open hands the link to the system and reports `external`; Cancel answers `cancelled`. An alert a sheet's dismissal takes away answers `cancelled` too.
- An empty link, one over 8192 bytes, one without a host for `http(s)`, or a `file:` link without a path answers `bad_url`. A relay or download that fails answers `failed`, keeping the host's words; a `remote_control_off` error keeps its code.
- The app answers a call once. A `client_perform_ended` for a call the app has open drops a late answer; one for a call it never had changes nothing.

### Remote Control

- Settings > General holds the switch, on until the person turns it off: whether a host may ask this device to open a link or show a file.
- With the switch off, a perform call answers `{ code: "remote_control_off", message: "Turn on Remote Control in Settings > General on the device." }` and the app shows that sentence in an alert, so a person who sees a refused request finds the switch.
- The sentence is the server's, word for word, in `RemoteControl.hint`.

### Model

- `ios/GoRex/Rex/URLOpen.swift`:
  - `URLOpen.decide(_:)` — the whole rule, a pure function from the call's link to `open(Target)` or `fail(Failure)`, so the tests need no UIKit.
  - `URLOpen.port(of:)`, `URLOpen.isLoopback(_:)`, and `Target.opened`, the word a reply reports.
  - `ClientPerform.from(_:)` reads the event, and `ClientReply.body` builds the `result` or `error` of `client.reply`.
  - `PerformCalls` holds the calls waiting for an answer and sends each answer once, through the host.
  - `URLOpenRunner.run` does the opening: Safari and Mail with `UIApplication.open`, the relay with `Host.openPort`, the download with `Host.download` and `OpenedFiles.save`, Quick Look with `OpenedFiles.Preview`, and the question with an `ObservableAlertController`.
- `ios/GoRex/Rex/Host.swift`: the perform cases of `apply`, `performPane` (the terminal on screen, else the first pane), and `sendPerform`, which is `client.reply` on the control connection.
- `ios/GoRex/Views/SettingsView.swift`: the General page and its Remote Control switch.
- `ios/GoRex/Terminal/OpenedFiles.swift`: the downloads' folder, saved file, Quick Look controller and veil, moved out of `TerminalView+Open.swift` so the tests build them without a Ghostty terminal.

## Security

- The switch is the person's consent for a host to drive the phone; it is off per device and stored locally.
- A `file:` path downloads only from the host's own download method, for a terminal that is open, and lands in the app's temporary folder that Quick Look removes as it closes.
- A loopback relay binds the host's address on the phone's network only, as [IOS-014](IOS-014-pane-ports.md) documents, and lives 10 minutes at most.
- Another scheme's link reaches the system's apps only after the alert names the scheme.

## Migration

- No saved data changes. The switch is new and defaults on.
- An older host sends no `client_perform_requested`; the app ignores one without a call or an action.

## Tests

- `GoRexTests/URLOpenTests.swift` covers https and http in Safari, mailto in Mail, `localhost`, `127.0.0.1`, `[::1]` and their ports through the relay, `file:` in Quick Look, another scheme asking with its name, an over-limit link, six invalid links, the event's parse, the reply's shape, one reply per call, an ended or unknown call answered not at all, and the Remote Control sentence and its default.
- The iOS test workflow (`ios-test.yml`) runs the suite on an iPhone simulator, `URLOpenTests` among them.

## Phases

1. The router, the event handling, the Remote Control switch and the tests (built).
2. A later doc: opening the page in the app when the phone has no route to the host.
