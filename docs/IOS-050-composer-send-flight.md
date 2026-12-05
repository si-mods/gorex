---
name: IOS-050
description: "When a user taps Send in Rex Go's ComposerBar, the drafted text lifts out of the compose field and glides into the active terminal's cursor position without stalling or flashing. Use when you change ComposerBar's send flow, its send animation, or how sent text transitions into TerminalView."
metadata:
  created: "2026-12-05"
  updated: "2026-12-05"
---

# IOS-050: Composer send flight animation

Status: accepted. Not implemented.

This doc adds a continuous send transition to Rex Go's `ComposerBar` on iPhone and iPad, extending [`IOS-025`](IOS-025-composer.md), [`IOS-030`](IOS-030-composer-centric-bar.md), and [`IOS-011`](IOS-011-continuous-transitions.md). Tapping Send lifts the drafted text out of `ComposerBar.field` and glides it into the active `TerminalView`'s cursor position while the PTY paste and Return run underneath.

## Problem

In `ComposerBar.sendNow` (`ios/GoRex/Terminal/Composer.swift`), tapping Send calls `terminal.insert(text)`, sleeps `150 ms` so TUI agents do not swallow Return inside their paste-burst window, sends `enter`, and only calls `reset()` at the end. The drafted text freezes in `field` for at least `150 ms` and then vanishes in one frame while the terminal jumps to the pasted echo, creating a visible stall and disconnect between composing and sending.

## Goal

- Gate the animation behind an opt-in `Settings > Terminal > Send Animation` toggle (`composerSendFlight` in `UserDefaults` / iCloud KVS), off by default.
- Clear `ComposerBar.field` on the tap frame for text-only sends and glide the pure drafted text continuously from `field` to the active terminal's cursor position (`280 ms` to `420 ms`, scaled by travel distance), without any pill or glass box behind the text.
- Work identically for iPhone's inline `ComposerBar` (`TerminalHost`) and iPad's external `ComposerBar` below tiled panels by animating in `UIWindow` coordinates.
- Preserve attachment error recovery (`IOS-025`): keep drafts and attachments intact while uploading, and launch the flight once uploads succeed and text submission begins.
- Respect `UIAccessibility.isReduceMotionEnabled` with a `150 ms` in-place cross-fade and no movement or scale.

## Non-goals

- **Masking or replacing Ghostty terminal cells**: remote TUIs (Claude Code, Codex, zsh) style or fold pasted text arbitrarily (for example `[Pasted text #1]`), so Rex Go cannot hide or pixel-match rendered terminal rows.
- **Changing the paste-burst timing or upload protocol**: the `150 ms` delay between `insert(text)` and `send("enter")` and batch `upload_begin` stay unchanged (`IOS-025`).
- **Animating direct keyboard typing or quick keys**: only `ComposerBar.sendNow` launches a flight.

## Design

```text
Tap Send ─▶ [attachments?] ─yes─▶ upload batch (keep draft on error) ─┐
                 │ no                                                  ▼
                 └─────────────────────────▶ capture sourceRect + text, reset()
                                                    │
                  ┌─────────────────────────────────┴─────────────────────────────────┐
                  ▼                                                                   ▼
   Window pure-text flight (280-420 ms)              110-160 ms lead → terminal.insert(text) → 150 ms → send("enter")
   sourceRect ──▶ settled cursorRect (clamped) ──▶ soften out
```

### Launch on tap for text-only sends, after upload for attachments

- On a text-only send (`attachments.isEmpty`), `sendNow` captures the trimmed draft text, `field`'s text rect in `window` coordinates, and the terminal's current `transform.ty`, then immediately calls `reset()` and launches the flight before awaiting the `150 ms` paste-burst window.
- `sending` stays `true` through the `150 ms` window so a rapid second tap cannot interleave `insert` and `enter`, while a separate `uploading` flag drives the Send button's activity indicator only during attachment uploads (avoiding a `150 ms` spinner blink on text-only sends).
- After `reset()`, `hint` fades in from `alpha = 0` over `140 ms` after a `90 ms` delay (skipped under Reduce Motion) so the placeholder never overlaps the lifting text on frame `0`.
- When attachments are staged, `sendNow` uploads them first with the draft intact so `failed(error)` still lets the user retry; once the final upload succeeds, it launches the flight and calls `reset()` right as `terminal.insert(text)` runs.
- Attachment-only sends (empty text) skip the text flight and keep the existing upload-and-reset behavior.

### Aim at the terminal's settled cursor in window coordinates

- `ComposerSendFlight.plan(...)` computes the flight geometry as a pure value type from `sourceRect`, `cursorRect`, `terminalVisibleRect`, `slideDeltaY`, and `cellHeight` (all in `window` coordinates).
- Because `reset()` can collapse a multi-line `ComposerBar` (up to `160 pt`) back to `48 pt`, `TerminalView` slides vertically to its new `needed()` offset (`TerminalView.swift`). Adding `newNeededY - oldTransformY` to `cursorRect.origin.y` targets the cursor's settled position rather than its pre-collapse position.
- If the terminal is scrolled up (`scrolledUp == true`) or the cursor falls outside `terminalVisibleRect`, the planner clamps the target inside `terminalVisibleRect` (targeting the lower-left input band when scrolled up) so the flight never leaves the active pane.
- Converting both `field` and `terminal.cursor(width: nil)` into `window` coordinates makes the same code path glide from iPad's external `ComposerBar` straight into whichever tiled pane is focused.

### Glide as pure text and dissolve into the cursor

- The flight overlay is a standalone non-interactive `UILabel` (`backgroundColor = .clear`, no glass or pill fill, `isUserInteractionEnabled = false`, `isAccessibilityElement = false`) added to `window` so it never blocks touches or steals first responder.
- The label matches `field.font` (`17 pt`) and `.label` color, capped at `3` lines (`byTruncatingTail`) so long pastes never cover the screen.
- At frame `0`, the label sits at `sourceTextRect` with `scale = 1.0` and `alpha = 1.0`, matching the text that just left `field` with no flash.
- A `UIViewPropertyAnimator` with a fluid deceleration curve (`controlPoint1: (0.18, 0.92)`, `controlPoint2: (0.28, 1.0)`) and distance-adaptive duration (`280 ms` to `420 ms`) moves the text to the target cursor position while scaling gently toward the terminal's line height (clamped to `[0.78, 0.94]`). During the final `34%` of travel, the label fades to `alpha = 0` as it reaches the cursor so it blends smoothly into the arriving PTY echo, then removes itself from `window`.
- On text-only sends (with Reduce Motion off), `terminal.insert(text)` waits `110 ms` to `160 ms` (`42%` of flight duration) before pasting so the terminal echo arrives right as the flying text reaches the cursor instead of duplicating the text mid-flight.
- Under `UIAccessibility.isReduceMotionEnabled`, the label stays at `sourceTextRect` with no scale, travel, or insert delay and fades to `alpha = 0` over `150 ms` (`DESIGN.md`, Motion).

### Code

- `ios/GoRex/Terminal/ComposerSendFlight.swift`: `ComposerSendFlight.enabledKey` / `isEnabled`, `ComposerSendFlight.Plan` (pure geometry, distance-adaptive duration, scale, and visible-bounds clamping), and `ComposerSendFlight.launch(...)` (window overlay animation + Reduce Motion fallback).
- `ios/GoRex/Terminal/Composer.swift`: `ComposerBar.sendNow()` checks `ComposerSendFlight.isEnabled`; when enabled, captures source geometry, triggers `ComposerSendFlight.launch`, and calls `reset()` immediately on text-only sends or right after attachment uploads complete.
- `ios/GoRex/Views/SettingsView.swift`, `ios/GoRex/Rex/CloudSettings.swift`, `ios/GoRex/Localizable.xcstrings`: `Send Animation` toggle under `Settings > Terminal` (`settings.composer.sendFlight`), default off, synced via iCloud KVS.
- `ios/GoRexTests/ComposerSendFlightTests.swift`: unit tests for `ComposerSendFlight.Plan` and the default-off setting.

## Failure modes

- **No window or zero-sized geometry**: `ComposerSendFlight.launch` returns immediately without adding an overlay; the text still sends normally.
- **Attachment upload fails**: `reset()` and the flight never run; the draft and thumbnails remain in `ComposerBar` for retry.
- **Pane switch, rotation, or backgrounding mid-flight**: each flight view owns its own animator and removes itself on completion regardless of terminal state, never leaving a stuck view or blocking touches.
- **Rapid consecutive sends**: each launch creates an independent overlay view that cleans itself up, so overlapping flights never cancel or collide with each other.

## Alternatives

- **Window-level flight overlay dissolving at cursor (chosen)**: works across inline iPhone and external iPad `ComposerBar`, requires zero Ghostty surface changes, and tolerates any TUI rendering style.
- **SwiftUI `matchedGeometryEffect` into a fake terminal bubble**: rejected because Ghostty renders the terminal in a Metal surface rather than a SwiftUI message list, and fake bubbles would clash with TUI-rendered prompts.
- **Waiting for PTY echo before clearing `field`**: rejected because remote RTT plus the `150 ms` paste-burst window causes a noticeable stall on every tap.

## Tests

- **Unit (`ComposerSendFlightTests`)**: verifies target placement at cursor, `slideDeltaY` adjustment when a multi-line composer collapses, clamping when `scrolledUp` or cursor is outside `terminalVisibleRect`, scale clamping to `[0.78, 0.94]`, and blank/empty input rejection.
- **Existing suites**: `GoRexTests/ComposerQuickKeysTests` and `GoRexUITests/ComposerUITests` continue to pass.
- **Simulator recording**: record a GIF on iOS Simulator showing text gliding from `ComposerBar` into the terminal cursor with no flash or jump, and attach it to the PR via `shots/pr-<n>`.
- **Invariants**: `docs/invariants.md` names no behavior touched by this animation.
