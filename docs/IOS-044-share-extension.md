---
name: IOS-044
description: "Rex Go iOS Share Extension: share screenshots, files, URLs, and text from other apps (Photos, WeChat, Files, Safari) directly into a chosen terminal session via App Group handoff. Use when building or changing the GoRexShare extension, share payload format, or main-app share intake."
metadata:
  created: "2026-12-04"
  updated: "2026-12-04"
---

# IOS-044: Rex Go: Share Extension

Status: built (phases 1 and 2).

This doc adds an iOS Share Extension (`GoRexShare`) so users can share screenshots, photos, files (such as a handoff document received in WeChat), URLs, and text from any iOS app directly into a chosen terminal session without saving to Files first. It extends the App Group snapshot of [IOS-010](IOS-010-widgets.md) (`group.dev.gorex.ios`), the compose bar and batch upload of [IOS-025](IOS-025-composer.md), and `Upload.send` (Rex API rev 11 `upload_begin`).

## Problem

Sending content from another iOS app to a terminal agent (such as Claude Code or Codex) requires multiple app switches and manual staging:

- **Files from chat apps (for example, a `.md` handoff in WeChat)**: the user must save the file to the Files app, switch to Rex Go, open the target session, tap Add File, and search for the saved file.
- **Screenshots and photos**: the user must leave Photos, open Rex Go, navigate to the session, and pick the image again via Add Photo (`ios/GoRex/Terminal/TerminalView+Upload.swift`).
- **Links and text**: the user must copy, switch apps, locate the session, and paste.

`ios/project.yml` currently ships no `com.apple.share-services` extension, and `HostListView.onOpenURL` handles only `rexgo://open`, `rexgo://inbox`, and `rexgo://tailcat`.

## Goal

- Expose **Rex Go** in the iOS system Share Sheet for single or multiple images, arbitrary files, web URLs, and plain text.
- Present a secondary session picker sheet (matching chat-app share menus) listing recently used sessions and all hosts' windows, with search and an optional message field.
- Hand off staged payloads to the main app through the App Group container (`group.dev.gorex.ios`) and open the target terminal with the payload staged in Composer (or uploaded directly when sent with a note).
- Keep `GoRexShare` lightweight (no `Tailnet.xcframework` or `GhosttyKit`) and preserve its App Group entitlement in `ios/scripts/upload`.

## Non-goals

- **Direct network uploads from the Share Extension**: built-in Tailscale (`TailnetEngine`) runs in the main app process and cannot run a second node inside a ~120 MB Share Extension. All uploads execute in the main app.
- **Video or oversized file transfers (> 200 MB total)**: initial scope targets screenshots, photos, documents, code files, links, and text.
- **Creating new hosts or sessions inside the Share Extension**: users who need a new session tap "Pick in Rex Go…" to open the live picker in the main app.

## Design

```text
Source App (Photos / WeChat / Files / Safari)
      │  iOS Share Sheet -> Rex Go
      ▼
GoRexShare Extension (SwiftUI, no Tailnet / GhosttyKit)
      │  1. Read App Group session snapshot (recents + hosts/windows)
      │  2. Pick target session (+ optional note, or "Pick in Rex Go...")
      │  3. Stream-copy files to <App Group>/share/<id>/ + manifest.json (v: 1)
      │  4. Open rexgo://share?id=<id>
      ▼
Rex Go Main App (HostListView.onOpenURL)
      │  1. Validate transfer id and manifest.json
      │  2. Open target TerminalTarget (or show live SharePickerSheet)
      │  3. Wait for host online (15 s cap) -> stage in ComposerBar or Upload.send
      ▼
Target Host Terminal (server types paths + note) -> delete <App Group>/share/<id>/
```

### Show an in-extension session picker with a live main-app fallback

- **Sheet layout**: tapping Rex Go in the Share Sheet opens a sheet over the source app with three sections: a compact payload preview (up to 4 image thumbnails with `+N` overflow, file names and sizes, or a 2-line text/URL snippet), an optional single-line note field, and a searchable session list.
- **List order**: pins **Recent** sessions (up to 5, ordered by `lastActive`) above **All Hosts** grouped by host, showing `ProgramTile` (from `ios/Shared/`), window title, host name, and inbox state mark.
- **Capability gating**: hosts with `canUpload == false` (SSH hosts or servers below API rev 11) appear disabled with `"Uploads not supported"` when the share contains files or images, while remaining selectable for text-only or URL shares.
- **Freshness and fallback**: when the snapshot is older than `10 min` or absent, a top banner shows its age and offers **"Pick live session in Rex Go…"** (`target: null`), which opens the main app's live `HostStore` picker. The same row stays pinned at the bottom of fresh lists for newly created sessions.

### Stage in Composer by default and allow one-tap send with a note

- **Default tap (no note)**: opens the target terminal in the main app, activates `ComposerBar`, stages all shared files into the thumbnail strip, prefills any shared text/URL, and focuses the input field so the user can add context (or dictate) before pressing Send.
- **Send action (note entered, or explicit Send button)**: opens the target terminal and runs the same batch sequence as `ComposerBar.sendNow` — `Upload.send` with `batch` (`id`, `index`, `count`), wait for the final stream to close so the server types paths first, `insert(text)`, wait `150 ms`, and `send("enter")`.
- **Text or URL only**: prefills `ComposerBar` (or pastes into the terminal without Return when Composer Mode is off).

### Extend `WidgetSnapshot` and hand off payloads via App Group manifest

- **Snapshot fields (`ios/Shared/WidgetSnapshot.swift`)**: keep `v: 1` and populate the existing optional `Host.windows` (up to `100` windows/host) alongside optional `Host.canUpload: Bool?`, `Window.project: String?`, and `Window.lastActive: Date?` (backward-compatible saved format per `docs/irreversible.md`, class A). `WidgetPublisher` continues `1 s` coalescing and background `flush()`.
- **Handoff directory**: `<App Group>/share/<transfer-id>/` holds `manifest.json` (`v: 1`) and `files/<index>/<sanitized-filename>`.
- **Budgets**: cap each transfer at `10` items, `100 MB` per file, and `200 MB` total. `ShareExtractor` uses `NSItemProvider.loadFileRepresentation` with `FileManager.copyItem` (streaming on disk, never loading full files into RAM) to stay under a `60 MB` extension peak.
- **Activation rule (`NSExtensionActivationRule`)**: accept `public.image`, `public.file-url`, `public.url`, and `public.plain-text`. Extraction priority per item: `public.file-url` (preserving original name and extension), `public.image` (preserving original HEIC/PNG/JPEG via `Upload.photoName`, PNG fallback for in-memory `UIImage`), non-file `public.url`, then `public.plain-text`.
- **Deep link**: extension calls `UIApplication.open(_:options:completionHandler:)` via the responder chain with `rexgo://share?id=<uuid>`, then completes the extension request.

### Add `GoRexShare` target and preserve entitlements in unsigned archives

- **`ios/project.yml`**: add `GoRexShare` (`type: app-extension`, `PRODUCT_BUNDLE_IDENTIFIER: dev.gorex.ios.share`, `com.apple.share-services`) compiling `GoRexShare` and `Shared`, linking `SwiftUI` and `UniformTypeIdentifiers` only, embedded by `GoRex`.
- **Portal and signing**: register `dev.gorex.ios.share` with App Group `group.dev.gorex.ios` on the Apple Developer Portal, add `ios/GoRexShare/GoRexShare.entitlements`, and add `sign "$1/PlugIns/GoRexShare.appex" GoRexShare/GoRexShare.entitlements` in `ios/scripts/upload` `sign_entitlements()`.

### Code

- `ios/GoRexShare/ShareViewController.swift`, `ShareSheetView.swift`, `ShareExtractor.swift`, `GoRexShare.entitlements`: extension host, session picker UI, streaming item extractor, and App Group entitlement.
- `ios/Shared/ShareTransfer.swift`: `ShareManifest`, `ShareDeepLink` (`rexgo://share?id=`), path validation, and `24 h` cleanup.
- `ios/Shared/WidgetSnapshot.swift` & `ios/GoRex/WidgetPublisher.swift`: optional `windows`, `canUpload`, `project`, and `lastActive` fields.
- `ios/GoRex/Views/HostListView.swift` & `ios/GoRex/Views/SharePickerSheet.swift`: `rexgo://share` routing and live session picker fallback.
- `ios/GoRex/Terminal/Composer.swift` & `ios/GoRex/Terminal/TerminalView+Upload.swift`: external staged-file intake into `ComposerBar` or direct batch send.
- `ios/project.yml` & `ios/scripts/upload`: extension target and ad-hoc pre-export signing.

## Failure modes

- **Host cold start or reconnecting**: main app navigates to the terminal, displays a progress toast (`"Connecting to <host>…"`), and holds the payload for up to `15 s` until `host.status == .online`; on timeout, keeps staged files and offers Retry or Pick Another Session.
- **Target window closed since snapshot**: main app detects missing `session`/`block` and opens `SharePickerSheet` with `"Session closed — choose another"` without discarding staged files.
- **Host lacks upload support (`canUpload == false`)**: file/image shares show an error toast and offer Pick Another Session; text/URL shares proceed normally.
- **Disk full or size cap exceeded**: `ShareExtractor` deletes the partial transfer folder and shows the exact limit in the extension sheet.
- **Abandoned transfers**: `GoRexApp.init` sweeps `<App Group>/share/*` entries older than `24 h` (matching `OpenedFiles.clean()`).
- **Host-app launch blocked by iOS**: if `UIApplication.open` fails, the extension informs the user `"Saved for Rex Go — open Rex Go to send"`, and the main app surfaces unconsumed manifests on next foreground activation.

## Alternatives

- **Hybrid picker (in-extension + live main-app fallback) vs thin extension (main-app picker only)**: hybrid chosen, because users expect a WeChat-style secondary menu over the source app and can cancel without leaving Photos or WeChat, while "Pick live session in Rex Go…" covers stale snapshots. A thin extension can still ship as Phase 1 if faster delivery is preferred.
- **App Group handoff vs in-extension upload**: App Group handoff chosen, because `Tailnet.xcframework` cannot run a second node inside the extension and iOS terminates long extension network tasks.
- **Default to Composer vs auto-send on tap**: Composer default chosen, because screenshots and handoff files sent to coding agents almost always need a prompt, and accidental auto-Return can disrupt an active shell.

## Security

- Transfer files stay inside the private `group.dev.gorex.ios` container with `.completeFileProtectionUntilFirstUserAuthentication`, are deleted immediately after consumption, and expire after `24 h`.
- `ShareTransfer` rejects any `rexgo://share?id=` that is not a valid UUID and rejects any `relativePath` escaping `<transfer-id>/files/`.
- `GoRexShare` reads no auth tokens, SSH keys, or Tailscale keys.

## Migration

- `WidgetSnapshot` remains `v: 1` with optional fields only; older `GoRexWidgets` builds decode it without change (`docs/irreversible.md`, class A).
- `ShareManifest` is a new `v: 1` format with no legacy reader.

## Tests

- **Unit (`GoRexTests`)**: `ShareManifest` round-trip and path-traversal rejection, `ShareDeepLink` parsing and invalid URL rejection, `WidgetPublisher` writing `windows`/`canUpload`/`lastActive`, and `24 h` stale-directory sweep.
- **Simulator (Mac mini)**: share single/multi images from Photos, a `.md` file from Files, a URL from Safari, and plain text; verify preview, handoff, Composer staging, and batch upload against `FakeRex`.
- **Device (TestFlight)**: verify WeChat file share, screenshot thumbnail share, cold-start handoff, offline host retry, and `codesign -d --entitlements :-` on `GoRexShare.appex` via `DESTINATION=export ios/scripts/upload`.

## Phases

1. **Phase 1 — App Group handoff + live main-app picker**: `GoRexShare` target, Portal Bundle ID, `ios/scripts/upload` signing, `ShareExtractor`, `ShareManifest`, `rexgo://share`, `SharePickerSheet`, and `ComposerBar` intake.
2. **Phase 2 — In-extension session picker**: populate `WidgetSnapshot.Host.windows` / `canUpload` / `lastActive`, build `ShareSheetView` with recents, search, optional note send, and live-picker fallback.

## Open questions

1. **Initial release scope**: ship Phase 1 (thin extension -> live main-app picker) first, or ship Phase 1 + Phase 2 (in-extension secondary menu) together? Owner decides.
2. **Default delivery action without a note**: stage in `ComposerBar` (recommended) vs upload and type paths immediately like `Add Photo`? Owner decides.
3. **Host destination directory**: reuse `upload_begin` temp directory + typed path (recommended) vs add a server option to save into the session's current working directory? Owner decides.
