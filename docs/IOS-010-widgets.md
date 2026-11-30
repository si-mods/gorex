---
name: IOS-010
description: "Rex Go widgets: the Inbox widget, the terminal Live Activity target and the planned controls. Use when you change a widget or the widget extension."
metadata:
  created: "2026-11-20"
  updated: "2026-11-30"
---

# IOS-010: Rex Go: widgets

Status: phases 1 and 3 built (#892, #900, #901). Phase 2 not built.

Phase 1 ships the `GoRexWidgets` extension, the App Group snapshot writer, the Inbox widget, and `rexgo://open` / `rexgo://inbox` deep links. Phase 3 embeds the Live Activity of [IOS-006](IOS-006-live-activities.md) (`TerminalActivityView.swift`) in `GoRexWidgets`. Phase 2 (Terminal widget and Control Center controls) is not built. Evidence labels `[code]`, `[doc]`, `[assumption]`, and `[checked]` mark repo facts, Apple docs, unverified claims, and Mac mini verifications.

## Problem

Checking whether an agent needs input or jumping back to a terminal requires opening Rex Go, waiting for hosts to connect, and navigating the list. Before phase 1, Rex Go had no App Group, no widget extension, and `onOpenURL` handled only tailcat pairing codes (`ios/GoRex/Rex/Inbox.swift`, `ProgramTile.swift`, `GoRex.entitlements`) **[code]**.

## Goal

- Ship an **Inbox** widget ("Activity" / "动态") on Home Screen and Lock Screen showing `Host.inbox` items in urgency order (`blocked`, `error`, `done`, `working`).
- Ship a **Terminal** widget and Control Center controls (phase 2) that pin and open a chosen window.
- Mark widgets plainly stale after 10 minutes so they never present old state as live, and share the `GoRexWidgets` target and signing pipeline with [IOS-006](IOS-006-live-activities.md).

## Non-goals

- **Live updates while suspended**: live Lock Screen state belongs to the Live Activity ([IOS-006](IOS-006-live-activities.md)); widgets show the app's last snapshot.
- **Interactive agent actions or host connections in the extension**: the extension has a tight memory cap below built-in Tailscale **[assumption]** and never connects to hosts.
- **macOS/watchOS widgets or inbox ranking changes**: iPhone/iPad only, displaying `Host.inbox` as-is.

## Design

```text
Rex Go app (Host.inbox) -> WidgetPublisher (1 s coalesce + background flush)
      │  atomic write
      ▼
App Group (group.dev.gorex.ios) / widgets / snapshot.json (v: 1)
      │  WidgetCenter.shared.reloadAllTimelines() (policy: .never)
      ▼
GoRexWidgets extension -> InboxWidget / TerminalWidget / TerminalActivity
      │  Link tap: rexgo://open?... or rexgo://inbox
      ▼
HostListView.onOpenURL -> Notifier.shared.opening (explicit: true)
```

### Isolate `GoRexWidgets` and share lightweight models via App Group

- `GoRexWidgets` (`dev.gorex.ios.widgets`, `app-extension` / `com.apple.widgetkit-extension` in `ios/project.yml`, iOS 26 target) links SwiftUI, WidgetKit, and (phase 2) AppIntents only — never GhosttyKit, Tailnet, FluidAudio, or SherpaOnnx **[code]**.
- One `WidgetBundle` hosts the Inbox widget (phase 1), Terminal widget (phase 2), and Live Activity (phase 3). Both targets share App Group `group.dev.gorex.ios`.
- Shared sources compile into both targets: `WidgetSnapshot.swift`, `ios/Shared/Program.swift` (`Program`, `Color.attention`, `Color.done`), `ios/Shared/Tile.swift` (tile + progress ring), and `ios/Shared/Brands.xcassets`. Relative times use SwiftUI `Text(.currentDate, format: .reference(to:))` instead of `Inbox.ago` so timestamps keep ticking without reloads.

### Write an atomic versioned snapshot and mark it stale after 10 minutes

- `WidgetPublisher` watches host inboxes, coalesces writes to 1/s, skips unchanged payloads (ignoring `written`), writes `<App Group>/widgets/snapshot.json` atomically, and calls `WidgetCenter.shared.reloadAllTimelines()` (free in foreground **[doc]**). On background transition, it flushes once inside a short `beginBackgroundTask`. Demo Mode writes like any host for screenshots.
- Snapshot schema (`v: 1`, `written`, `hosts[{id, name, icon, online, items[...], windows?[...]}]`): up to 20 `items`/host in `Inbox.groups` order (`session`, `block`, `window`, `app`, `state`, `kind`, `progress`, `heading`, `detail`, `updated`), with `heading` and `detail` truncated to 200 chars; phase 2 adds optional `windows` (up to 100/host).
- Connecting hosts (`Host.Status.connecting`) retain their last written items from disk so a brief open/close does not wipe the widget; offline/retrying hosts write `online: false` with no items.
- **Saved format ([`irreversible.md`](irreversible.md), class A)**: fields are added as optional only; an unknown `v` or decode failure renders `"Open Rex Go"` only; the file is a rebuildable cache protected with default complete-until-first-unlock encryption (readable on Lock Screen, containing no tokens or addresses).
- **Freshness**: reload policy is `.never` (only the app triggers reloads). The provider emits two entries: `now` (Home Screen shows `"Updated 2 minutes ago"`) and `written + 10 min` (dimmed with `"Open Rex Go to update"`, or dimmed circle on Lock Screen).

### Render Inbox, Terminal, and Control Center families with deep links

- **Inbox widget (`kind: Inbox`, gallery `"Activity"` / `"动态"`)**: static configuration across all hosts; rows are `Link`s to terminals, background opens inbox; heading, detail, and host names are `.privacySensitive()` **[doc]**:
  - **Small**: top program tile + state dot + colored state label + heading + counts (`"1 waiting · 3 working"`), or `"Nothing needs you"` + time when empty.
  - **Medium / Large**: up to 3 rows (Medium) or up to 7 grouped rows using `ViewThatFits` (Large) + `"+N more"`, plus a one-line offline-hosts footer (`"bob-desktop · Offline +1"`).
  - **Lock Screen**: `accessoryCircular` (needs-input count over attention glyph, or working count), `accessoryRectangular` (top heading + state), `accessoryInline` (counts).
- **Terminal widget & Control Center (phase 2, not built)**: `kind: Terminal` with `AppIntentConfiguration` and `WindowEntity`/`EntityQuery` reading `windows` (Small, `accessoryCircular`, `accessoryRectangular`; `"Window closed"` opens host); `ControlWidgetButton` `"Rex Go Inbox"` and configurable `"Open terminal"`.
- **Deep links**: `rexgo://open?host=<uuid>&session=<id>&block=<id>` sets `Notifier.shared.opening` (`explicit: true`) and `rexgo://inbox` opens the inbox via `HostListView.onOpenURL`, keeping the existing pairing-code route. URLs only navigate (never type/create/close), and tapping a widget does not mark records seen (`TerminalScreen`/`Host.see` does).

### Preserve entitlements across unsigned CI archives

- App Group `group.dev.gorex.ios` is configured on both `dev.gorex.ios` (with iCloud) and `dev.gorex.ios.widgets` on the portal **[checked]** (`asc bundle-ids capabilities list`).
- Because `ios/scripts/upload` archives unsigned (`CODE_SIGNING_ALLOWED=NO`), builds through 1.1 (158) lost entitlements at export **[checked]**. `upload` now ad-hoc signs each bundle with its expanded entitlements (`$(TeamIdentifierPrefix)`, `$(CFBundleIdentifier)`) before cloud-managed distribution export; `codesign --verify --deep --strict` passes and preserves both App Group, iCloud KVS, and [IOS-006](IOS-006-live-activities.md)'s `aps-environment` **[checked]**. No Push Notifications capability is added for widgets, and each widget PR adds `ios/WhatToTest.md` bullets.

## Failure modes

- **Corrupt or future-version `snapshot.json`**: widget renders `"Open Rex Go"` cleanly until the next foreground launch rewrites the cache.
- **Rapid or background reloads dropped by WidgetKit**: mitigated by 1 s coalescing, unchanged-content skipping, and the 10-minute stale entry **[assumption: verify on release build]**.
- **Stale deep link (deleted host or closed window)**: missing host opens the host list; closed window follows the existing notification-tap fallback.
- **Missing entitlements in CI export**: prevented by ad-hoc pre-export signing and `codesign --verify --deep --strict`.

## Alternatives

- **App-written snapshot vs extension connecting directly**: snapshot chosen, because built-in Tailscale does not fit in a widget extension's memory budget, reload budgets limit polling to a few times/hour, and a second client would drift.
- **App-written snapshot vs iOS 26 `WidgetPushHandler` (`apns-push-type: widgets`)**: deferred, because widget pushes carry no payload and still require direct extension connectivity plus a host push sender; Live Activities ([IOS-006](IOS-006-live-activities.md)) handle live Lock Screen state.

## Tests

- **Unit (`GoRexTests`)**: snapshot generation (order, caps, offline hosts, 200-char truncation, Demo Mode), 1 s coalescing and unchanged skip, unknown `v` / corrupt JSON fallback, URL parsing (`open`, `inbox`, pairing code).
- **Simulator (Mac mini)**: every family in light/dark with demo snapshot, 10-minute stale entry, and deep-link navigation.
- **Device (TestFlight release)**: verify live widget after leaving app, stale state after 10 min, Lock Screen redaction, and reload responsiveness under rapid foreground updates.

## Phases

1. **Inbox** (built, #892; ~3–4 d): `GoRexWidgets` target, App Group + CI signing fix, snapshot writer, Inbox widget, `rexgo://open` and `rexgo://inbox`.
2. **Terminal and controls** (not built; ~2 d): `windows` snapshot field, Terminal widget, Control Center controls.
3. **Live Activity** (built, #900, #901): phase 1 of [IOS-006](IOS-006-live-activities.md) in `GoRexWidgets`.

## Open questions

1. **Decided**: phase 1 ships to TestFlight on merge, before Live Activities.
2. **Decided**: Lock Screen shows `.privacySensitive()` headings with no separate toggle.
3. **Settled**: App IDs and App Group are on the portal, and `ios/scripts/upload` preserves entitlements via ad-hoc pre-export signing.
4. **Decided**: widget taps do not mark done/error records seen; `TerminalScreen` (`Host.see`) marks them when opened.
