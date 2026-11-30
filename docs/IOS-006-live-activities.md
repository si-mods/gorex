---
name: IOS-006
description: "Rex Go shows a terminal in the Dynamic Island and on the Lock Screen through Live Activities. Use when you change Live Activities or their line."
metadata:
  created: "2026-11-17"
  updated: "2026-11-30"
---

# IOS-006: Rex Go: Live Activities for sessions

Status: phase 1 built (#892, #900, #901). Phase 2 in part — the sender, `push.register`, `push.seen`, the relay, the blocked record's alert push, the actions and push-to-start — is built (#995, #996, #1001); its per-host activity, and phase 3, are proposals.

This doc decides how Rex Go surfaces terminal and coding-agent state on the Lock Screen, Dynamic Island, Apple Watch, CarPlay, and paired Mac menu bar for public TestFlight and App Store users. Phase 1 is built as `TerminalActivity` and `TerminalLive` in `GoRexWidgets` ([IOS-010](IOS-010-widgets.md)). Phase 2 delivers background updates and push-to-start through the push relay of [NET-003](NET-003-push-relay.md) (`gorex.push.register`, `gorex.push.seen`; `HostActivity` remains a proposal). Evidence labels `[code]`, `[doc]`, and `[assumption]` mark verified code, Apple docs (checked 2026-11, iOS 26 target), and open assumptions.

## Problem

Rex Go's status inbox and local blocked notifications work only while the app runs in the foreground. Seconds after the user locks the phone or switches apps, iOS suspends Rex Go (along with its built-in Tailscale engine, [IOS-001](IOS-001-tailnet.md)), closing host connections so blocked agents wait unnoticed.

## Goal

- Show the open terminal's program, state, and latest line in the Dynamic Island and Lock Screen, staying live for a short background grace (~25 s) before marking itself paused.
- Keep Live Activities and "needs input" alerts live while Rex Go is suspended via the push relay ([NET-003](NET-003-push-relay.md)), with direct Approve/Deny actions for permission/auth prompts.
- Fall back cleanly to phase 1 (foreground + grace, then paused) when a host or relay cannot push, never displaying stale data as live.

## Non-goals

- **Free-text Lock Screen replies**: `question` prompts require typing and open the terminal; only `permission` and `auth` get action buttons.
- **Persistent background modes**: rejected for App Review Guideline 2.5.4 and battery drain (user chose grace on 2026-11-20).
- **Non-reporting programs & host-held APNs keys**: GoRex installs no agent hooks beyond OSC 7501, and the APNs `.p8` key lives only on the relay ([NET-003](NET-003-push-relay.md)).
- **One activity per session by default**: Dynamic Island shows one activity at a time and concurrent activity limits are undocumented.

## Design

```text
Agent (OSC 7501) -> Host session server (status.go, events_blocks.go)
      │                                     │
      ├─ Foreground / ~25s grace (WS)       └─ Suspended: signed push -> relay.gorex.uk (NET-003)
      ▼                                                                        │ HTTP/2 APNs
Rex Go app (TerminalLive, BackgroundGrace)                                     ▼
      │ local ActivityKit update                                     GoRexWidgets extension
      └──────────────────────────────► Dynamic Island / Lock Screen (ApproveIntent / DenyIntent)
```

### Build on OSC 7501 records and ActivityKit's hard platform limits

- Programs report `idle`, `working`, `blocked` (`permission`/`question`/`auth`), `done`, and `error` via OSC 7501 ([MOD-001](MOD-001-osc-7501.md)); `internal/rex/status.go` keeps up to 64 records/session (192 B title, 2048 B msg; OSC 133;A drops all except `done`/`error`; `MostUrgent`/`StatusRank` orders blocked > error > done > working > idle; survives upgrade, not restart) and `events_blocks.go` emits `program_status_changed`/`program_status_removed` **[code]**.
- Rex Go maintains one `event_scope: all` control connection per host (`Host.swift`, `Host.ProgramStatus`, `Notifier`, `Host.inbox`) **[code]**.
- ActivityKit constraints (iOS 26) **[doc]**: starts only in foreground, via `LiveActivityIntent`, or via push-to-start (`pushToStartTokenUpdates`, `input-push-token: 1`); runs sandboxed with no network; max 8 h active + 4 h Lock Screen (12 h total); ≤4 KB static+dynamic payload; Lock Screen clipped past 160 pt; compact/minimal narrowed to 28 pt (`isDynamicIslandLimitedInWidth`); animations ≤2 s (none in Always On; timers/progress move natively); `staleDate` flips `isStale`; priority 10 counts against an undocumented hourly budget (raised by `NSSupportsLiveActivitiesFrequentUpdates`), while priority 5 does not; APNs uses HTTP/2 with hourly ES256 `.p8` JWT.

### Run one `TerminalActivity` for the active terminal with an app-wide background grace (phase 1)

- **Attributes & state**: static host id/name, session, block; dynamic window title, program id, most urgent record (`id`, `state`, `kind`, `progress`, `title`, `updated`), `line`, and `connected`. Titles/host truncate at 200 chars / 400 UTF-8 bytes and `line` at 80 chars / 240 bytes (whole characters only), keeping total size well under 4 KB (`TerminalLiveTests`).
- **Lifecycle & seen**: starts when a terminal opens in foreground (or remotely via push-to-start, adopting via `activityUpdates` so an open screen does not end it) if Live Activities are enabled; updates coalesce to 1 per 2 s (`readRows` on output); ends on screen close, terminal switch, user dismissal, or 8 h limit. `Host.shown` (`Notifier.inFront`) is false in background so `done`/`error` records stay unread until seen in foreground (`gorex.see_block`) or reported by id once shown on the Lock Screen (`gorex.push.seen`, [NET-003](NET-003-push-relay.md)).
- **Background grace**: replaced by app-wide [`IOS-012`](IOS-012-background-and-network-changes.md) (`BackgroundGrace`). On `.background`, streams and Tailscale stay alive until 5 s before `backgroundTimeRemaining` expires, 25 s after the 1 s read (≤26 s total), a memory warning, or expiration handler (dictation and pending pane switches stop immediately). Updates set `staleDate = graceEnd + 5 s`; on expiry, streams suspend and one final update sets `connected: false` and `staleDate = now`. Returning during grace cancels it (`BackgroundGrace.awake`) without resetting connections.
- **Presentations**: Compact leading (program tile), Compact trailing (state glyph / progress ring / timer), Minimal (tile), Expanded bottom region under camera (#901: tile, title, state-first second row so long host names never clip state, system monospaced `line`), and Lock Screen `TerminalActivityCard` (127 pt tall, 3 fixed rows: 16 pt top with state word + timer/progress, 21 pt bold 2-line `line`, 16 pt bottom showing window title or `"Paused — open Rex Go"`). Background uses an OKLCH two-stop gradient (`L` 0.40/0.20, `C` 0.85/0.55 capped at 0.16; neutral `<0.035` gets cool graphite `C` 0.012 `H` 260) with a 190 pt right-offset faint glyph (12% / 6% paused), 2 pt attention rim when blocked, `.privacySensitive()` text, and Dynamic Type capped at xLarge.

### Extract a readable status `line` and sanitize all terminal text

- `TerminalLive.state` / `TerminalActivity.screenLine` selects `line` in priority order (reading Ghostty rows one by one to avoid soft-wrap joins, cursor row from IME `TerminalView.drawnBottom`):
  1. Most urgent unseen record's non-blank `msg` (any state, including `idle`).
  2. For `done`/`error`, its non-blank `last_msg`.
  3. Above a TUI input block at bottom (≤10 rows between U+2500–U+259F box rules with ≤5 footer lines containing cursor or prompt `> › ❯ ❭ ▌ » ▶`, or lowest non-shell prompt `› ❭ ▌` below blank/rule with ≤5 footer lines), skipping blanks, box-drawing/titled rules, and boxed lines. (Tested against 100×40 captures of Claude Code, Devin, and Pi; Codex showed sign-in; a table quote matching a prompt is a known miss.)
  4. Above cursor row when text sits below the cursor.
  5. Last non-blank line at/above cursor (preserves plain shell prompts including `❯`), else last non-empty screen line.
- `String.shownText` (`ios/Shared/ShownText.swift`) sanitizes `line`, titles, record text, and OSC 9/777 notifications (`Notifier.post`): strips CSI/OSC/DCS/ESC, C0/C1 controls (keeping tab/newlines), bidi/zero-width chars, PUA glyphs, noncharacters, and U+FFFD; keeps emoji/CJK/combining marks; appends U+FE0E to text-default emoji (⏺, ❤); treats rule-only lines as blank.

### Answer permission prompts from the Lock Screen via `AppIntent` (phase 2b)

- When the top record is `blocked` with `kind` `permission` or `auth` (never `question`), the Lock Screen card bottom row and Expanded bottom region show **Approve** and **Deny** `Button(intent:)` controls using `AppIntent` (`ApproveIntent`, `DenyIntent`, `openAppWhenRun = false`) rather than `LiveActivityIntent` because only the app process holds host connections **[doc]**.
- Approve writes Return and Deny writes Escape to the block's stdin over the control connection (`perform()` bootstraps the connection, verifies the record is still blocked, writes bytes, and lets the next push/update redraw) **[assumption: agents accept Return/Escape]**. Double taps are safe; locked-screen taps rely on device possession **[assumption]**.

### Push updates and push-to-start through the relay (phase 2) and propose `HostActivity`

- **Host sender & relay ([NET-003](NET-003-push-relay.md))**: runs inside the host gateway (`events_blocks.go`), tracking each phone's device key, target `(session, block)`, seen ids, and last sent state. It coalesces working/progress updates at priority 5 (every few seconds) and sends blocked/done/error at priority 10 (once per change, carrying an alert that replaces the local blocked notification, or an ordinary alert push if Live Activities are off), plus `connected: false` on disconnect.
- **Registration**: phone calls `gorex.push.register` (device key, target, enabled flag -> returns host push key and relay URL `relay.gorex.uk`), `gorex.push.seen`, and `push.unregister` over its authenticated control connection. Push tokens bind directly at the relay over the public network and never reach the host, avoiding tailnet wake delays on push-to-start.
- **Per-host `HostActivity` (proposal, not built)**: one activity per host showing the top `Host.inbox` record, counts (`blocked`, `working`, `done`, `failed`), and `relevance-score` (blocked highest), coalesced to 1/s locally and stamped with `timestamp` so out-of-order pushes do not regress state; stale after 30 s (phase 1) or a few minutes (push).
- **Build & release**: `GoRexWidgets` (`dev.gorex.ios.widgets`, SwiftUI + WidgetKit only, no GhosttyKit/Tailnet/FluidAudio/SherpaOnnx); `NSSupportsLiveActivities` (phase 1), `NSSupportsLiveActivitiesFrequentUpdates` + `aps-environment` (phase 2, preserved via ad-hoc entitlement signing in `ios/scripts/upload` per [IOS-010](IOS-010-widgets.md)). Sandbox vs production APNs environment reported at bind; broadcast channels unused.

## Failure modes

- **Relay or host unreachable while suspended**: pushes stop; activity flips `isStale` at `staleDate` and dims to `"Paused — open Rex Go"`, falling back to phase 1 behavior.
- **`AppIntent` cold-start timeout on Tailscale**: built-in Tailscale startup can exceed iOS's few-second intent budget **[assumption]**; intent fails cleanly, activity stays blocked, and user taps through to the terminal.
- **Unregistered or stale APNs token**: relay drops tokens rejected by APNs; phone re-binds on next `pushTokenUpdates` / launch.
- **8-hour ActivityKit ceiling or server restart**: iOS ends the activity at 8 h (next foreground or push-to-start starts a new one); server restart clears in-memory OSC 7501 records (in-place upgrade preserves them).

## Alternatives

- **Foreground + grace + relay (phases 1 & 2, chosen)**: only path that gives public TestFlight/App Store users live background updates without violating App Review or leaking the developer's APNs key.
- **Keep app alive via `audio`/`location`/`voip` background modes**: rejected, because it violates App Review Guideline 2.5.4 and drains battery (rootshell uses `location` only for its Location Diary).
- **Host sends directly to APNs**: rejected, because only the app's developer team can hold the `.p8` key.
- **Silent pushes, Background App Refresh, or Packet Tunnel `NetworkExtension`**: rejected, because silent pushes (2–3/hr) and BAR are throttled/unreliable and Packet Tunnel reintroduces a system VPN ([IOS-001](IOS-001-tailnet.md)).
- **Reference (`rootshell`)** **[code]**: foreground-only Live Activities (`pushType: nil`, frozen on background) plus E2E-encrypted (X-Wing HPKE) alert pushes via a stateless relay; Live Activity pushes cannot be decrypted by an extension.

## Tests

- **Unit (`TerminalLiveTests`)**: content-state ranking/counts/seen, 2 s coalescing, 4 KB payload cap with max-length strings, `screenLine` against 100×40 agent captures, `shownText`, `testCardHeight` (127 pt < 160 pt); host sender against fake relay and relay against fake APNs (HTTP/2, errors, unregistered tokens).
- **Simulator (Mac mini)**: start, update, stale, end, and `xcrun simctl push` / Push Notifications Console.
- **Device**: lock with working agent -> trigger blocked -> verify island/Lock Screen update; disconnect host -> verify paused; test past 8 h.

## Phases

1. **Terminal activity** (built, #892, #900, #901; ~3–4 d): `TerminalActivity` in `GoRexWidgets`, ~25 s grace, paused state, 8 h restart.
2. **Host sender, relay, actions, push-to-start** (built in part, #995, #996, #1001; ~5–7 d + 2–3 d for 2b): sender, `gorex.push.register`, `gorex.push.seen`, relay ([NET-003](NET-003-push-relay.md)), blocked alert push, Approve/Deny `AppIntent`, push-to-start. Per-host `HostActivity` not built.
3. **Follow a session not on screen** (not built; ~2–3 d): start a terminal activity from a session row menu.

## Open questions

1. Do phases 1 and 2 ship to TestFlight as they land?
2. **Decided (2026-11-22)**: pushes carry title, line, and record message in plain text across `relay.gorex.uk` and Apple; relay stores no content ([NET-003](NET-003-push-relay.md)).
3. Verify CI App Store Connect key permissions for extension App ID / push capability and confirm exported IPA retains `aps-environment` (resolved for App Group via ad-hoc pre-export signing in [IOS-010](IOS-010-widgets.md)).
