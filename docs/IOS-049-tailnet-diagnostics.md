---
name: IOS-049
description: "Network Diagnostics card shows built-in Tailscale status and sign-in progress alongside each host's connection, and TailnetEngine records lifecycle and sign-in steps in ConnectionLog. Use when changing DeveloperModeOverlay, NetworkDiagnostics, or TailnetEngine logging."
metadata:
  created: "2026-12-05"
  updated: "2026-12-05"
---

# IOS-049: Built-in Tailscale Status in Network Diagnostics

Status: built.

## Problem

When Developer Mode (Network Diagnostics) is turned on, the expanded diagnostics card lists each host's connection status and live `ConnectionLog` events, while built-in Tailscale only appears as a terse token in the network path summary (`Tailnet <state>`). None of `TailnetEngine`'s sign-in steps (starting engine, requesting auth URL, opening sign-in sheet, awaiting approval, running, socket reset, failure) are visible in the card or exported report.

## Goal

- Show a **Built-in Tailscale** row in the diagnostics card alongside each host's connection whenever built-in Tailscale is enabled, active, or failed.
- Reflect every step of a sign-in (starting, requesting sign-in URL, sign-in sheet open, waiting for sign-in, awaiting admin approval, running with IP/tailnet, or error) with matching status color.
- Record non-secret built-in Tailscale lifecycle and sign-in events in `ConnectionLog` so they appear in the live event log and exported diagnostics report.

## Design

- `TailnetDiagnosticRow` (`ios/GoRex/Rex/NetworkDiagnostics.swift`) maps `(enabled, state, signingIn, hasAuthURL, loginSheetOpen, ip, tailnetName, failure)` into a `DeveloperModeSummary.Tone`, subtitle, optional metric badge, and report line.
- `TailnetEngine` exposes an observable `loginSheetOpen` flag and logs lifecycle/sign-in transitions via `ConnectionLog.note("tailscale: ...")` without ever logging auth keys or auth URLs.
- `DeveloperModeOverlay` renders the Built-in Tailscale row at the top of the connections card when visible and includes it in `DeveloperModeSummary.diagnosticReport`.

## Tests

- `TailnetDiagnosticsTests`: verifies every state and sign-in step mapping and exported report formatting.
