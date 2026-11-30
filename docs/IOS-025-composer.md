---
name: IOS-025
description: "Rex Go's Composer Mode is a bar pinned over the key bar that writes a message, attaches photos, camera shots and files, and sends the lot as one prompt: the attachment paths first, then the text and Return. Use when you change the compose bar, its attachments, or the batch upload that carries them."
metadata:
  created: "2026-11-25"
  updated: "2026-11-30"
---

# IOS-025: A composer for messages with attachments

Status: proposal.

This doc adds Composer Mode to Rex Go (matching Rex's iOS composer) so a user can draft text, stage photos/camera shots/files, and submit everything to a terminal as one prompt. It extends Add Photo / Add File (`ios/GoRex/Terminal/TerminalView+Upload.swift`) and coordinates with [`IOS-030`](IOS-030-composer-centric-bar.md).

## Problem

Agents like Claude Code and Codex expect a prompt and its referenced images in a single submission. Currently, Add Photo uploads and pastes a path immediately before the user writes the message, and typing straight into the terminal sends every Return with no chance to review or edit before sending.

## Goal

- Pin a compose bar (`composerMode` in `UserDefaults`) over the key bar that drafts messages, stages attachments, and hosts inline voice dictation.
- Submit staged attachments as one batch so the server types their paths first, followed by the message text and Return.
- Keep text composition working on hosts with `canUpload` disabled, without attachments.

## Non-goals

- **Persisting drafts across hosts or terminals**: leaving a terminal clears its unsent compose bar.
- **Sending attachments without Return or editable paths**: paths are always typed by the server at Send.
- **Referencing pre-existing host files**: every staged attachment uploads at Send.

## Design

```text
Stage (Photo / Camera JPEG / File -> temp dir + thumbnail strip)
      │
      ▼  Tap Send (enabled when text or attachments present)
sendNow -> upload_begin (batch id/index/count if >1; wait last stream close, API rev 11)
      │  server types attachment paths
      ▼
insert(text) -> wait 150 ms (TUI paste-burst window) -> clear modifiers -> send("enter")
```

### Adapt a 48 pt glass pill into a two-row card without resizing the PTY

- Composer Mode (`composerMode`) toggles immediately on open and new terminals from Settings > Terminal, the key bar left-capsule Compose button (`square.and.pencil`, `keybar.compose`), `+` / `⋯` › `Show Key Bar`, or a downward swipe on the bar (first swipe dismisses the keyboard, next exits Composer Mode), transferring first-responder focus cleanly.
- At rest, `ComposerBar` is a `48 pt` glass pill (radius `24 pt`): `+` on the left, a single-line field in the middle (placeholder naming the target block, e.g. `"Message to Claude Code"`), and mic + Send on the right. Wrapping past one line or inserting a newline expands it into a Grok-style two-row card (full-width field growing to `160 pt` then scrolling with caret tracking, plus a `36 pt` bottom action row); clearing back to one line collapses it to `48 pt`.
- Showing, growing, or hiding the bar slides the terminal vertically without resizing the PTY grid, keeping the program's input row uncovered.
- The `+` menu offers Paste, Photo, Camera (when available), and File (when `canUpload` is on), plus on iPhone `More Keys`, `Hide Keyboard`, and `Show Key Bar`; the key bar hides redundant `⌘` in Composer Mode while highlighting Compose. Staged attachments render in a thumbnail strip above the input row with tap-to-remove.

### Run inline voice dictation and swipe-to-reveal quick keys on iPhone

- **Inline voice**: the key bar's right capsule keeps only the arrow stick and keyboard; the compose bar holds the mic beside Send. While dictating, the bottom `36 pt` row cross-fades to Cancel + live waveform/scrolling transcript + Done (keeping `48 pt` height at rest and any multi-line draft visible above), landing text in the field without auto-sending. Press-and-hold anywhere on the bar (outside `+`, Send, quick keys, attachments, or existing text) starts push-to-talk.
- **Swipe to switch (iPhone, `userInterfaceIdiom != .pad`)**: left/right `UISwipeGestureRecognizer` (`cancelsTouchesInView = false`) unfurls customizable inline quick keys (`Esc`, `Tab`, `Delete`, arrow stick, `⋯` More Keys, `Enter`, `✕` per [`IOS-030`](IOS-030-composer-centric-bar.md)) via `setQuickKeysExpanded(_:animated:)` with light haptic feedback (`UIImpactFeedbackGenerator(style: .light)`). Swiping left keeps `field` as first responder (`FieldClipView` drops hit-testing without zeroing `alpha` or disabling `isUserInteractionEnabled`) so the keyboard stays put; swiping right collapses `quickPill` and restores focus to `field`.
- **Gesture priority & accessibility**: `gestureRecognizerShouldBegin(_:)` blocks horizontal swipes during `voiceActive`, `sending`, `holdingVoice`, active `dismissPan`/`stickDrag`, touches inside `strip` or `stickBtn`, or active editing with a non-empty selection (`field.selectedRange.length > 0`), while `shouldBeRequiredToFailBy` preempts ancestor navigation-pop pans. VoiceOver exposes `More Keys` in `accessibilityCustomActions`, and Reduce Motion uses a `150 ms` cross-fade with no spring scale.

### Stage attachments locally and submit paths before text in one batch

- `Attachment` stages each file in a temporary directory with a strip thumbnail (original file for Photo, JPEG for Camera, moved copy for File).
- Send stays disabled when both text and strip are empty, and spins while uploading (locking the attach menu).
- `sendNow` uploads staged files in order with `batch` (`id`, `index`, `count`) on `upload_begin` (omitted for a single file). Because Rex API revision 11 closes the final file's stream only after the server types the paths, awaiting it orders paths before text; the app then calls `insert(text)`, waits `150 ms` for TUI bracketed-paste / paste-burst windows (Devin CLI, Codex, Claude Code), clears held key-bar modifiers, calls `send("enter")`, and empties the field, strip, and staging folder.

### Code

- `ios/GoRex/Terminal/Composer.swift`: `ComposerBar`, `modeKey`, camera/document picker delegates.
- `ios/GoRex/Terminal/TerminalView.swift` & `TerminalView+Upload.swift`: `TerminalHost` bar mounting, `micHolder`/`micTarget`, `dictationInsert`, `becomeFirstResponder`/`resignFirstResponder` overrides, shared `stage`/`photo`/`PhotoPicker`.
- `ios/GoRex/Rex/Upload.swift` & `Host.swift`: optional `batch` (`id`, `index`, `count`) on `upload_begin`.
- `ios/GoRex/Views/SettingsView.swift`, `FeaturesView.swift`, `ios/project.yml`, `ios/GoRex/InfoPlist.xcstrings`: Settings toggle/Quick Keys customization, Files & Photos help, camera usage description.

## Failure modes

- **Upload or send error**: keeps the message text and staged attachments intact and shows the error so the user can retry without losing their draft.
- **Host with `canUpload` off**: hides Photo, Camera, and File in `+` while keeping text composition and Paste working.
- **Terminal left with unsent draft**: unsent draft and temporary staging folder are discarded (Non-goals).

## Alternatives

- **Batch upload at Send vs upload on pick**: batch at Send chosen, because `upload_begin` types paths on arrival and would interleave paths before the prompt is ready.
- **Server-typed paths vs client-typed paths**: server-typed chosen, because `upload_begin` has no flag to suppress path typing.
- **Pinned bar over key bar vs modal sheet or ad-hoc key-bar popup**: pinned mode bar chosen, because sheets dismiss the keyboard and hide the terminal, and one Settings/key-bar mode avoids competing ad-hoc triggers (`⇧⌘I`).
- **Compose buffer vs second terminal field**: compose buffer chosen, because a terminal forwards input immediately rather than buffering a reviewable draft.

## Security

- Camera usage description names terminal photo capture; photo picker keeps system access controls.
- Adds no new listener or credential; batch fields ride the existing authenticated `upload_begin` call.

## Tests

- **Unit (`UploadTests`)**: verifies `batch`, `index`, and `count` on `upload_begin` against `FakeRex`.
- **UI (`ComposerUITests`)**: verifies bar hidden by default, pinned bar + inline mic with `composerMode` on, left swipe revealing `Esc`/`Tab` quick keys, and right swipe restoring compose field focus.
- **Simulator**: screenshot of pinned capsule over key bar; end-to-end send with 2 attachments + text against `FakeRex` or dev host confirming paths arrive before text in one submission. No [`invariants.md`](invariants.md) item names the upload path.
