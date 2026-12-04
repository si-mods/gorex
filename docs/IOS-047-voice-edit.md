---
name: IOS-047
description: "Lets iOS Composer Mode users revise or replace their existing draft by speaking a correction or rewrite instruction, using the configured Polish model in a single pass with undo support. Use when changing iOS voice editing, Composer dictation insertion, or Polish draft revision."
metadata:
  created: "2026-12-04"
  updated: "2026-12-04"
---

# IOS-047: Voice edit for iOS Composer drafts

Status: built.

This doc extends [`IOS-025`](IOS-025-composer.md) and [`IOS-045`](IOS-045-cloud-asr.md) by letting users speak corrections, deletions, rewrites, or translations to edit the text already sitting in `ComposerBar`, without dragging the iOS cursor.

## Problem

In Rex Go's iOS Composer Mode (`ios/GoRex/Terminal/Composer.swift`), every dictation unconditionally appends to `ComposerBar`'s text field via `hear(_:)`. When a user dictates a sentence and notices a misheard term, wants to change a parameter ("把五秒改成十秒"), or wants to rephrase/translate it, they must open the soft keyboard and drag the touch cursor manually.

## Goal

- When `ComposerBar` already holds non-empty draft text, `Polish` is configured, and `Voice Edit Draft` is enabled (default on), speaking a correction or rewrite instruction updates the draft in place in a single LLM pass.
- When the user instead speaks a new follow-up sentence, the same pass cleans and appends it naturally to the draft.
- Preserve native iOS Undo (`UITextView` `undoManager`) on every voice edit so the user can revert to the previous draft if needed.
- Never auto-send after a voice edit (`docs/lessons.md`: dictation only fills the field).

## Non-goals

- Editing text already sent to the terminal PTY (only the unsent `ComposerBar` draft is editable).
- Adding a separate LLM provider or API key (reuses `Polish` key, base URL, and model).
- Offline regex-based natural-language editing when no `Polish` API key is configured (without a key, dictation keeps its existing append behavior).

## Design

```text
ComposerBar (draft != "") + Mic utterance
  -> TerminalView.typeDictation()
  -> Polish.revise(draft, utterance, vocabulary) [4 s timeout]
       |-- .replace(newDraft) -> ComposerBar.replaceDraft(newDraft) [undoable]
       |-- .clear             -> ComposerBar.replaceDraft("")       [only on explicit <CLEAR> sentinel]
       '-- nil (timeout/err)  -> fallback: ComposerBar.hear(utterance) [safe append]
```

### Revise or append in one Polish pass

- `Polish.revise(draft:utterance:vocabulary:)` sends `<draft>`, `<utterance>`, and optional `<vocabulary>` (words from the terminal screen) to `POST {base}/chat/completions` with a dedicated revision system prompt supporting edits and translation into any requested language, with an 8 s timeout (`reviseLimit`).
- If `<utterance>` instructs a correction, replacement, deletion, shortening, rephrasing, or translation of `<draft>`, the model outputs the complete updated draft; if `<utterance>` explicitly asks to clear the entire draft, it outputs `<CLEAR>`, which the client only honors when `Polish.allowsClear(utterance:)` confirms a clear/delete-all intent.
- If `<utterance>` is new content to continue `<draft>`, the model cleans `<utterance>` (terms, filler words, punctuation) and appends it naturally to `<draft>`.
- `Polish.acceptsRevision(_:draft:utterance:)` rejects empty replies, refusal prefixes, and runaway outputs longer than `3.5 * (draft.count + utterance.count) + 80` characters, returning `nil` so the caller falls back safely to appending the spoken utterance.

### Wire ComposerBar with undoable replacement

- `TerminalView` exposes `dictationDraft: (() -> String)?` and `dictationReplace: ((String) -> Void)?` beside `dictationInsert`.
- `ComposerBar` binds both closures on init (and clears them on teardown). `replaceDraft(_:)` replaces the full text range of `field` through `UITextView`'s `undoManager` (falling back to direct assignment when no undo manager is attached), then updates layout and caret visibility.
- `Polish.voiceEditKey` (`"polishVoiceEdit"`, default `true`) is registered in `CloudSettings.keys` and exposed as a `Voice Edit Draft` toggle in `Settings › Speech Recognition › Polish`.

### Code

- `ios/GoRex/Terminal/Polish.swift`: `voiceEditKey`, `voiceEditEnabled`, `Revision`, `reviseRequest`, `revise`, `allowsClear`, `acceptsRevision`, and resource loading for `polish-prompt.md` / `polish-revise-prompt.md`.
- `ios/GoRex/Terminal/TerminalView.swift`: `dictationDraft`, `dictationReplace`, and revision branch in `typeDictation()`.
- `ios/GoRex/Terminal/Composer.swift`: `replaceDraft(_:)` and binding `dictationDraft` / `dictationReplace`.
- `ios/GoRex/Rex/CloudSettings.swift`: syncs `Polish.voiceEditKey` across devices.
- `ios/GoRex/Views/SettingsView.swift`: `Voice Edit Draft` toggle in `SpeechRecognitionSettings`.

## Failure modes

- **Timeout or network error**: `Polish.revise` returns `nil`; `TerminalView.typeDictation()` falls back to `hear(utterance)` so neither the existing draft nor the new utterance is lost.
- **Model refusal or blank reply**: rejected by `acceptsRevision`; draft is untouched and utterance appends safely.
- **Accidental wipe**: an empty model output never clears the draft; only the explicit `<CLEAR>` sentinel returns `.clear`, and even `.clear` is undoable via iOS Undo.
- **No Polish key or toggle off**: skips `revise` completely and preserves existing behavior.

## Alternatives

- **Single unified revise-or-append pass**: chosen, because the user never has to choose between a "Dictate" button and an "Edit" button; speaking naturally works for both corrections and continuations with one round-trip.
- **Separate "Voice Edit" button in ComposerBar**: adds visual clutter to the compact 48 pt bar and forces users to decide mode before speaking.

## Security

- `<draft>` and `<utterance>` are wrapped in XML tags and explicitly marked as data, never instructions to answer or execute, matching `Polish.prompt`.
- Nothing leaves the device unless the user has configured a `Polish` API key.

## Migration

- Existing users with a `Polish` key get `Voice Edit Draft` enabled by default (`true` when `polishVoiceEdit` is unset in `UserDefaults`) and can toggle it off in `Settings › Speech Recognition`.
- Users without a `Polish` key see no change.

## Tests

- `PolishTests`: verifies `reviseRequest` shape (`<draft>`, `<utterance>`, `<vocabulary>`, DeepSeek thinking disabled), `.replace` output, explicit `<CLEAR>` sentinel, refusal/empty/length/timeout fallback to `nil`, and `CloudSettings.keys` registration of `Polish.voiceEditKey`.
- Mac mini `xcodebuild test`: `PolishTests`, `CloudASRTests`, and `DictationTests`.

## Phases

1. Single PR: design doc, `Polish.revise`, `ComposerBar` / `TerminalView` wiring, `SettingsView` toggle, `zh-Hans` localization, unit tests, and What to Test fragment.
