---
name: IOS-030
description: "On iPhone, Composer Mode replaces the separate bottom key bar with an adaptive Composer pill: a single-row 48 pt pill ([+, field, Mic, Send]) at rest that smoothly reflows into a Grok-style two-row card (full-width message field above a [+, …, Mic, Send] action row) as soon as text wraps or adds a newline, while swiping left or + unfurls a Notes-style pure-glass quick-keys strip customizable in Settings > Terminal, and a two-stage downward swipe dismisses the keyboard first and exits Composer Mode second. Use when you change Composer Mode's adaptive layout, quick keys, swipe-down behavior, or how Composer Mode hides KeyBar."
metadata:
  created: "2026-11-26"
  updated: "2026-12-06"
---

# IOS-030: Composer-centric iPhone action bar

Status: built (#1268, #1286).

This doc extends [`IOS-025`](IOS-025-composer.md) and [`IOS-029`](IOS-029-key-bar-two-capsules.md). When Composer Mode is on, iPhone hides the separate 52 pt `KeyBar` beneath `ComposerBar` and condenses `ComposerBar` itself into a single-row 48 pt pill, keeping every compose, voice, attachment, and terminal-key action reachable without taking extra vertical height from the terminal.

## Problem

Stacking a multi-row `ComposerBar` (with a dedicated top grabber row and separate bottom action row) takes 112 pt to 170 pt above the keyboard or home indicator, hiding three to five terminal lines even while the compose field holds a single short sentence or nothing at all. Most terminal keys in `KeyBar` are needed only occasionally while driving a coding agent from Composer Mode.

## Goal

- Reclaim both the separate 52 pt `KeyBar` and the second row + grabber row of `ComposerBar` on iPhone so resting Composer Mode uses a single 48 pt pill (`54 pt` with gap, matching `KeyBar` height) without triggering a PTY resize.
- Keep `+` (Attach & Paste), the message field, `Mic`, and `Send` on one horizontal row while empty or typing a short single line, then smoothly reflow into a Grok-style two-row card — full-width message field on top (growing up to `160 pt` before scrolling) and `[ +  …  Mic  Send ]` on the bottom action row — as soon as text wraps or includes a newline.
- Unfurl a Notes-style pure-glass quick-keys strip directly on the outer Liquid Glass capsule (with no nested inner fill and unified `17 pt` monochrome icons) across the bottom `36 pt` row via a left swipe on `ComposerBar`, `More Keys` in `+`, or VoiceOver custom actions. Place `Enter` on the right beside a pinned `✕` return button (`composer.keys.collapse`) by default (`[ Esc  Tab  Delete  Stick  ⋯  Enter  ✕ ]`), keep `≥ 44 × 44 pt` tap targets (scrolling horizontally with soft edge fades when more keys are enabled), and let users customize the icons and their order in `Settings > Terminal > Layout`.
- Keep `Hide Keyboard` and `Show Key Bar` one menu tap away in both `+` and `⋯`, and keep a two-stage downward swipe on `ComposerBar` (without hijacking cursor/selection drags or scrolling inside multi-line text) to dismiss the software keyboard first when up and exit Composer Mode second.

## Non-goals

- Changing the traditional `KeyBar` when Composer Mode is off (`IOS-029`).
- Changing the iPad `inputAssistantItem` shortcut bar.

## Design

### Behavior

- When Composer Mode is on (iPhone):
  - `KeyBar` is hidden and `ComposerBar` anchors directly above `keyboardLayoutGuide.topAnchor` with `ComposerBar.gap` (6 pt).
  - At rest or with a short single-line draft, `ComposerBar` is a single-row `48 pt` glass pill (`radius: 24`, `6 pt` concentric padding around `36 × 36 pt` circular controls): `+` on the left, the single-line message field in the middle, and circular `Mic` + accent `Send` on the right.
  - As soon as the draft contains a newline or wraps past the single-row slot width, `field` reflows in place (without re-parenting or dropping IME marked text) to span the full width of the card above a dedicated `36 pt` bottom action row (`[ +  …  Mic  Send ]`), growing smoothly up to `160 pt` (capped to viewport height in landscape) via an explicit height constraint before scrolling with automatic caret tracking. Clearing or deleting back within a single short line collapses the card smoothly back into the `48 pt` single-row pill. Staged attachments appear in the horizontal thumbnail strip above the text when present.
  - Tapping `+` opens a menu with `Paste` and (when supported) `Photo`, `Camera`, and `File`, followed by an inline terminal section with `More Keys` (`composer.keys.toggle`), `Hide Keyboard` (when the keyboard is up), and `Show Key Bar` on iPhone (or `Hide Composer` on iPad).
  - Swiping left on `ComposerBar` (or choosing `More Keys` in `+`) works on both iPhone and iPad: it unfurls `quickPill` full-width across the bottom `36 pt` action row (`36 pt` visual height with `44 pt` vertical hit target, `damping 0.82`) directly on the pure Liquid Glass capsule (`backgroundColor = .clear`, no nested inner pill) with unified `17 pt` regular-weight monochrome symbols and an optically balanced `stickGlyph`, while temporarily fading out `+`, `Mic`, and `Send` (and visually hiding `field` via `FieldClipView` only when in single-row mode, keeping multi-line drafts visible above). When the software keyboard is open, expanding quick keys atomically transfers first-responder ownership from `field` to `TerminalView` (sharing the `"terminal"` `textInputContextIdentifier` so the active keyboard language never switches) so Backspace, Return, and direct typing go straight to the terminal without modifying the composer draft; collapsing quick keys (swipe right or `✕`) transfers focus back to `field` only if the keyboard is open, never popping up a dismissed keyboard. Tapping directly into a visible multi-line draft collapses quick keys and returns focus to `field`. By default it shows `[ Esc  Tab  Delete  Stick  ⋯  Enter ]` with `Enter` on the right beside the pinned rightmost `✕` button (`composer.keys.collapse`). When all configured keys and `✕` fit at `≥ 46 pt` each, they share equal slots across the capsule. When the user enables additional keys so slots would drop below `46 pt`, the key strip left of `✕` scrolls horizontally (`48 pt` per key) with soft leading and trailing gradient edge fades while `✕` stays pinned at the right. Under Reduce Motion, the transition cross-fades without bounce.
  - Users can customize which quick-key icons appear and their order in `Settings > Terminal > Layout` on both iPhone and iPad (`composerQuickKeys` in `UserDefaults`, default `"esc,tab,delete,stick,more,enter"`), aligned with official Rex's `Layout` screen: grouped `Primary`, `Editing`, and `Navigation` cards toggle checkmarks (`✓`) on pure-icon terminal keys (`Escape`, `Tab`, `Shift+Tab`, `Ctrl+C`, `Alt+M`, `Ctrl+Enter`, `More Keys`, `Backspace`, `Paste`, `Forward Delete`, `Return`, `Space`, `Home`, `End`, `Page Up`, `Page Down`, `Arrow Keys`, and directional arrows), the top-right `Edit` button switches to a drag-reorderable list with `Reset to Default`, and a live Liquid Glass capsule preview floats at the bottom. Changes update open terminals immediately via `Notification.Name.composerQuickKeys`.
  - Tapping `Escape`, `Tab`, `Return`, `Shift+Tab`, `Ctrl+C`, `Paste`, `Home`, `End`, `Page Up`, or `Page Down` sends the action directly to the terminal, and holding `Backspace`, `Forward Delete`, or an arrow key repeats it. Pressing and dragging `Stick` (`◎`) shows `StickPad` and sends repeated arrow keys, without triggering the bar's downward dismiss pan or push-to-talk long press.
  - Tapping `⋯` (`composer.keys`) opens a native menu with `Ctrl+C`, `Shift+Tab`, `Alt+M`, `Ctrl+Enter`, plus an inline section with `Hide Keyboard` (when the keyboard is up) and `Show Key Bar` on iPhone (which turns Composer Mode off and restores `KeyBar`) or `Hide Composer` on iPad.
  - Dictation (via tapping `Mic` or pressing and holding the bar) cross-fades the bottom `36 pt` row inline into the voice bar (`[ Cancel  waveform + live transcript  Done ]`), keeping any multi-line draft visible above it; `Done` inserts text into the field and never auto-sends.
  - Swiping down on `ComposerBar`: if the software keyboard is up (whether focused on `field` or on `TerminalView` from the quick-keys page, and the gesture did not start inside an active multi-line text area where touches belong to selection/scrolling), dismisses the keyboard and keeps Composer Mode open; if the keyboard is already down, closes Composer Mode and restores `KeyBar` (where `Compose` reopens it in one tap). VoiceOver exposes `Hide Composer` and `More Keys` as custom accessibility actions on `ComposerBar`.
- When Composer Mode is off:
  - The traditional three-capsule `KeyBar` (`IOS-029`) shows as before.

### Model

- `ComposerBar.baseHeight` is `48 pt` (`6 + 36 + 6`) and `ComposerBar.baseInset` is `54 pt` (`48 + 6`).
- `ComposeTextView` pins `contentOffset` to `.zero` while non-scrolling so synchronous `UITextView` newline scrolling never shifts Line 1 before Auto Layout grows `fieldHeight`, and `ComposerBar` drives `fieldHeight` explicitly (`sizeThatFits` clamped to `[36, effectiveFieldMax]`) so enabling `isScrollEnabled` past `160 pt` never collapses `intrinsicContentSize`.
- `TerminalView.keyBarHiddenForComposer` is true on iPhone while `ComposerBar` is active. `TerminalView.barCover` continues to reserve `KeyBar.height` (`52 pt`) so Ghostty's `band` stays constant (no PTY resize), while `TerminalView.covered` subtracts `KeyBar.height` so the terminal slides up only by the keyboard + excess `ComposerBar` height (`2 pt` at rest, growing smoothly with multi-line text or attachments).
- `TerminalHost.reportedComposerInset` subtracts `KeyBar.height` on iPhone so `PaneBar` and `Reconnecting` sit 10 pt above `ComposerBar`.

### Code

- `ios/GoRex/Terminal/ComposerQuickKey.swift` and `ios/GoRex/Terminal/Composer.swift`: `ComposerQuickKey` catalog, `UserDefaults` persistence (`composerQuickKeys`, `composerQuickKeysPeekSeen`), and interactive pan math (`panProgress` / `shouldExpandAfterPan`), `ComposeTextView`, adaptive single-row (`compactConstraints`) ↔ Grok full-width multi-line (`expandedConstraints`) reflow inside `rowBox`, explicit `fieldHeight` + caret auto-scroll, prominent accent `Send` state, Notes-style pure-glass `quickPill` with pinned rightmost `✕`, edge-faded overflow scrolling, and live `.composerQuickKeys` reload, interactive horizontal `quickPan` switching (1:1 finger tracking with velocity-matched spring commit/bounce-back, falling back to cross-fade under Reduce Motion) plus a one-time first-appearance peek nudge (`schedulePeekIfNeeded`, suppressed once seen or under Reduce Motion), `accessibilityCustomActions`, and two-stage `draggedDown(_:)`.
- `ios/GoRex/Views/SettingsView.swift`: `Layout` row under `Settings > Terminal`'s Composer section and Rex-aligned `ComposerQuickKeysSettings` (`Primary` / `Editing` / `Navigation` checkmark sections, `Edit` reorder mode, `Reset to Default`, and an interactive floating bottom preview capsule where icons drag directly to sort — immediately when all keys fit, or after a brief hold when the strip scrolls horizontally — while keeping the rightmost `✕` pinned).
- `ios/GoRex/Terminal/TerminalNotifications.swift`: `Notification.Name.composerQuickKeys` for live quick-keys updates.
- `ios/GoRex/Views/TerminalScreen.swift`: single-row `VoiceCapsule` when `composer` is true, matching the `36 pt` inner height of `ComposerBar`, and initial `composerInset` accounting for `TerminalView.hasBar`.
- `ios/GoRex/Terminal/TerminalView.swift`: exposes `TerminalView.sendCtrlC()`, `TerminalView.sendShiftTab()`, `TerminalView.sendAltM()`, `TerminalView.sendCtrlEnter()`, and `TerminalView.keyBarHiddenForComposer`; `TerminalHost` hides `terminal.bar` and anchors `ComposerBar` directly to `keyboardLayoutGuide.topAnchor` on iPhone.
- `ios/GoRexTests/ComposerQuickKeysTests.swift` and `ios/GoRexUITests/ComposerUITests.swift`: verifies `ComposerQuickKey` default/custom ordering and group coverage, single-row `ComposerBar` height and button alignment at rest, full-width multi-line reflow above the bottom action row, non-collapsing scrollable height past `fieldMax`, collapse back to single-row on clear, Notes-style quick-keys expansion from `+` and horizontal swipes, `Settings > Terminal > Layout` customization + overflow scrolling, and swipe-down / `Show Key Bar` dismissal.

## Tests

- `GoRexTests/ComposerQuickKeysTests` and `GoRexUITests/ComposerUITests` via `ios-test.yml` (iPhone Duo) and Mac mini iPhone 17 simulator.
- Simulator screenshots of the single-row Composer pill (light and dark, before and after), Notes-style quick-keys strip, and `Settings > Terminal > Layout`.
- No invariant of `docs/invariants.md` names `ComposerBar` or `KeyBar`.
