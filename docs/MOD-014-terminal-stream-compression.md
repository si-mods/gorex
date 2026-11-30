---
name: MOD-014
description: "Terminal data streams compress program output and graphics with WebSocket permessage-deflate to save bytes and time on slow links. Use when you change the data connection's WebSocket options, the stream resume, or a client's terminal feed."
metadata:
  created: "2026-11-26"
  updated: "2026-11-30"
---

# MOD-014: Compressed terminal output

Status: accepted. Not implemented. The user picked option 1 (WebSocket permessage-deflate) on 2026-11-26.

## Problem

Terminal data streams in `internal/rexapi/data.go` (`(*stream).feedOutput` → `s.buf` → `(*stream).write` in `maxChunk` messages) send every byte raw. Scrollback replays, large `cat` floods, and Kitty graphics images move uncompressed over slow cellular tailnets or WAN `ssh://` links. Live captures against Rex 0.1.1 (snapshot 2146) show Rex uses standard WebSocket `permessage-deflate` with `server_no_context_takeover` and `client_no_context_takeover` on `rex.data.terminal.v1` (cutting ~1.4 MB of `jot` output to ~700 KB, while leaving handshakes raw and keeping `parzlib` internal to scrollback pages and `zstd` inside Tailscale control). Our `internal/rexapi/control.go` disables compression because Apple's WebSocket client dropped a ~50 KB compressed `block_creator.list` message written by `coder/websocket`.

## Goal

- Compress terminal output and Kitty graphics on `/api/data` whenever both ends speak `permessage-deflate`, with zero custom negotiation, flags, or subprotocol changes.
- Keep `RESUME`, `collapse`, `mark`, and reconnect tokens counting logical stream bytes untouched.
- Prevent and verify against the known Apple ~50 KB compressed-message drop under shipped settings.

## Non-goals

- Control connections stay uncompressed (messages are small, and the ~50 KB drop occurred there).
- `bytes` streams (uploads, downloads, tunnels), client-to-server input, server-internal scrollback compression (`parzlib`), and user-facing settings are out of scope in this phase.

## Design

```text
PTY output ──► s.buf ──► (*stream).write (32 KiB compressedChunk / 64 KiB maxChunk) ──► WebSocket permessage-deflate (RSV1) ──► Client inflate (logical bytes)
```

### Negotiate permessage-deflate with no context takeover

- `internal/rexapi/data.go` sets `CompressionMode: websocket.CompressionNoContextTakeover` on `/api/data` `Accept` and keeps the default few-hundred-byte `CompressionThreshold` so HELLO, WELCOME, and interactive typing go raw.
- `URLSessionWebSocketTask` on iOS and browser `WebSocket` on web offer `permessage-deflate` and inflate transparently with no wire changes; Go clients (`internal/rexapi/cli.go` `dataHello`, `internal/rexpeer`, desktop) opt in via `websocket.DialOptions`.
- No ticket, HELLO, WELCOME, or subprotocol (`rex.data.terminal.v1`) field changes; `s.buf`, `appendBytes`, `dropUnsent`, `collapse`, `feedResumed`, and `applyResync` stay unchanged because compression sits strictly below the logical byte stream.

### Cap compressed chunks below Apple's ~50 KB drop threshold

- `(*stream).write` splits output at `compressedChunk` (32 KiB wire bytes) instead of `maxChunk` (64 KiB) whenever the request offered `Sec-WebSocket-Extensions` (since `coder/websocket` does not expose negotiated state).
- Because `CompressionNoContextTakeover` makes every message an independent deflate stream, splitting at 32 KiB is free and keeps payloads well below the ~50 KB drop point; if a real device still drops, fall back to [`MOD-015`](MOD-015-terminal-rexz-frames.md) rather than adding per-client transport hacks.
- On iOS, `TerminalStream` records `Sec-WebSocket-Extensions` from the upgrade `HTTPURLResponse`, logs it on the `ConnectionLog` WELCOME line, and notes the large-compressed-message hazard if a compressed `read` drops (ships first as a standalone diagnostic).

### Expected and measured wire savings

A probe against a 0.65.0 server read the same stream twice (offering vs omitting the extension) and confirmed the expected 2–5x text gain with CPU cost of a few hundred microseconds per 64 KiB message and a maximum compressed payload of 19,394 B (from 65,536 B raw; only 65 of 1,119 flood messages exceeded `CompressionThreshold`):

| Load | Expected ratio | Measured (deflate / raw bytes) | Measured ratio |
| --- | --- | --- | --- |
| Text flood (`jot`, ~1.5 MB logical) | ~2–4x | 527,680 / 1,492,904 | 2.83x |
| Ghostty snapshot / scrollback replay | ~2–5x | — | — |
| Base64 / Kitty graphics (`/dev/urandom`, ~590 KB) | ~1.3x | 509,368 / 589,914 | 1.16x |
| Repeated line (`yes`, ~300 KB) | — | 1,170 / 260,236 | ~222x |
| Already-compressed binary / interactive typing | ~1x / none (raw below threshold) | — | — |

### Code

- `internal/rexapi/data.go`: `CompressionNoContextTakeover` on `/api/data` `Accept` and `compressedChunk` (32 KiB) splitting in `(*stream).write`.
- `internal/rexapi/cli.go`, `internal/rexpeer`, desktop: `websocket.DialOptions` opt-in.
- iOS `TerminalStream`: log negotiated `Sec-WebSocket-Extensions` and compressed read-drop hint.

## Failure modes

- **Peer lacks permessage-deflate**: WebSocket upgrade omits the extension and falls back to a raw stream automatically with no retry or flag.
- **Large compressed message drops Apple client**: `compressedChunk` (32 KiB) and no-context-takeover keep payloads under ~20 KB; if a device still drops, switch to [`MOD-015`](MOD-015-terminal-rexz-frames.md).
- **Inflate bomb from malicious server**: `URLSessionWebSocketTask.maximumMessageSize` (1 MiB) and Go `SetReadLimit` bound delivered message size.
- **Mid-stream disconnect and RESUME**: logical byte counters are independent of compression state, so `RESUME` replays identical bytes across compressed or raw reconnects.

## Alternatives

This choice is irreversible on the wire (`docs/irreversible.md`); the user picked option 1 on 2026-11-26:

- **Option 1 (picked): WebSocket `permessage-deflate`, no context takeover**: chosen, because it matches Rex, adds zero custom protocol or RESUME state, and degrades cleanly when unsupported (tradeoff: limited to WebSocket transports and ~2–4x ratio vs ~7–12x for a rolling dictionary).
- **Option 2: Counted `rexz` content frames (`gorex.data.terminal.v1`, [`MOD-015`](MOD-015-terminal-rexz-frames.md))**: rejected, because it requires a private subprotocol, feature flag, iOS inflate/order parser, and mid-frame resume logic.
- **Option 3: Hybrid (`permessage-deflate` + `rexz` fallback)**: rejected, because maintaining two wire formats is only justified if iOS device tests prove WebSocket compression unreachable.

## Security

- Compression under TLS or WireGuard can widen chosen-plaintext side channels, but the stream carries only terminal output the client already sees and no new secrets.
- `URLSessionWebSocketTask.maximumMessageSize` (1 MiB) and Go `SetReadLimit` cap decompression bombs.
- `no_context_takeover` prevents compressor state from bleeding between streams on a shared socket pool.

## Migration

- Fully backward-compatible: new+new compresses, new+old and old+new negotiate raw or compressed transparently, and Rex (superlogical) clients negotiate `permessage-deflate` as they already expect.
- Nothing is persisted to disk; in-place server upgrades keep open streams as-is, and new data connections negotiate per connection.

## Tests

- **Go contract (`internal/rexapi`)**: verify deflating client receives identical stream bytes, server negotiates `CompressionNoContextTakeover`, writes split at `compressedChunk`, and mid-stream `RESUME` replays identical bytes with and without compression.
- **iOS simulator & device gate**: verify a >50 KiB compressed `GHOSTSNP` scrollback replay (~550 KB burst already passed in 0.65.0 simulator with zero drops and `permessage-deflate` logged) does not drop on a real device, and measure large `cat` / Kitty image bytes on `ssh macmini` with Network Link Conditioner.

## Phases

1. iOS diagnostic logging for negotiated `Sec-WebSocket-Extensions` and compressed-drop hint.
2. Server `/api/data` `permessage-deflate` accept, `compressedChunk` splitting, and contract tests.
3. Optional: opt-in on Go clients (`internal/cli`, desktop, `rexpeer`).
4. Optional: control connection compression after the data path proves the ~50 KB drop is gone.

## Open questions

1. **Irreversible wire choice**: resolved — Option 1 (`permessage-deflate` with no context takeover) picked 2026-11-26.
2. **Exact `compressedChunk` size**: 32 KiB is a conservative cap below ~50 KB; device testing may lower it.
3. **`bytes` streams (uploads/downloads)**: whether to enable later (`gorex.upload.deflate-raw` already covers upload bodies).
