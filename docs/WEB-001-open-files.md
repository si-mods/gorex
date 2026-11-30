---
name: WEB-001
description: "The web and iOS clients open a file that a pane prints by downloading it from the host. Use when you change file links or downloads."
metadata:
  created: "2026-11-12"
  updated: "2026-11-30"
---

# WEB-001: Opening a host's files from the web and iOS clients

Status: built (#410, #599, #721, #729, #732).

The gateway, server, web client, and iOS client all ship their halves (`internal/rexapi/download.go`, `host.go`, `internal/rex` `openToSend`/`Client.GetFile`, `web/src/files.ts`, `web/src/viewer.ts`, `ios/GoRex/Terminal/FileLink.swift`, `TerminalView+Open.swift`).

## Problem

Desktop GoRex opens printed file paths with Cmd/Ctrl+click by downloading remote files over `file.get` (`internal/rex/transfer.go`, `upload.go` `download`, `find.go` `openLink`). Previously, the web client ([`REF-007`](REF-007-web-client.md)) and Rex Go (`Terminal/WebLink.swift`) opened only web/mail URLs, the Rex API gateway could upload (`POST /api/upload`, `gorex.upload`, `gorex.upload.deflate-raw`) and list directories (`list_dir`) but could not read files, and `fileGet` called `os.Open` before `Stat`, allowing a FIFO or device to block the server.

## Goal

- Let web and iOS clients click/tap printed file paths and OSC 8 `file://` hyperlinks to view images (or QuickLook files on iOS) and download other files from the host safely.
- Harden `fileGet` against FIFOs/devices and harden the gateway against DNS rebinding via `Host` checks and control-issued one-shot tickets.

## Design

```text
Pane click/tap (path or OSC 8 file://) ──► Control WS: download_begin ──► Server file.get (stat + O_NONBLOCK + Fstat)
                                                   │ returns one-shot ticket (60s TTL, max 4/conn)
                                                   ▼
                                           Web: GET /api/download?ticket=... (image viewer ≤50 MiB / browser download ≤1 GiB)
                                           iOS: rex.data.bytes.v1 stream (≤256 MiB) ──► QLPreviewController
```

### Issue one-shot download tickets on the control connection and validate `Host`

- Control RPC `com.superlogical.terminal.download_begin` (block method: `{"session_id", "block_id", "args": {"path"}}`, advertised via welcome feature `gorex.download` when `CapabilityFileTransfer` is present) opens `file.get` immediately and returns `{ticket, name, size, mtime, type}` (`mtime` RFC 3339 UTC to the second; `type` from a fixed table for images/PDF/text/JSON/HTML before OS MIME).
- Tickets are random, single-use, expire after 60 s or when the control connection closes (closing `file.get`), and cap at 4 open tickets per control connection (5th returns `conflict`; already-redeemed downloads continue if control closes).
- `GET /api/download?ticket=…` streams up to `maxDownloadFileBytes` (1 GiB, no `Range` in v1) with `Content-Type: application/octet-stream`, `Content-Length`, `Last-Modified`, `Cache-Control: no-store`, `X-Content-Type-Options: nosniff`, `Content-Disposition: attachment` (ASCII + `filename*=UTF-8''…` via `mime.FormatMediaType`), and CORS `Access-Control-Allow-Origin` + `Access-Control-Expose-Headers: Content-Disposition, Content-Length` for trusted origins; unknown/used/lapsed tickets return 404.
- `download_begin` maps errors deterministically: `not_found` (missing block/session), `is_folder` (409, `rex.Folder`), `not_regular` (409), `no_file` (404, `ENOENT`), `denied` (403, `EACCES`/`ERROR_ACCESS_DENIED`/`rex.LinksOutside` #732), `too_large` (413), `not_supported` (no `CapabilityFileTransfer`), `bad_request`, `conflict`, and `internal`; gateway logs `rexapi: download <client> <block> <path> <bytes>` and refusals.
- **Host check (DNS rebinding defense)**: on LAN, tailnet, and `--listen` (excluding local socket and tailcat `<id>.tailcat.invalid`), the gateway rejects any `Host` other than `localhost`, an IP literal, built-in Tailscale MagicDNS name / first label, or user-added names (`gorex rexapi web host add|remove NAME`, `web status`) with HTTP 421 across all paths.

### Open regular files safely on the server and guard paths on clients

- **Server (`internal/rex/transfer.go` `openToSend` / `fileGet`)**: on Windows refuses `\\.\`, `\\?\pipe\`, and `\\?\GLOBALROOT` first; stats before open, opens with `O_NONBLOCK` on Unix, and re-checks via `Fstat` so swapped FIFOs or devices fail immediately without blocking. Paths resolve absolute, `~/`, or relative to foreground process cwd (else session start dir).
- **Shared client path rules (`web/src/links.ts`, `ios/GoRex/Terminal/FileLink.swift`)**: active only when host advertises `gorex.download` / Rex API rev 13+ (`Host.canDownload`); strips `:line:col`, `(12,3)`, `--name=`, quotes/backticks, Markdown `[label](path)`, and trailing full-width prose punctuation. Rejects folders (trailing `/`), backslash Windows paths (`file:///C:/dir/x` works), `$`-prefixed paths, and remote/UNC/device/NT paths (`//server/share`, `\\.\`, `\\?\`, `\??\`) to prevent Windows SMB NTLM leaks.
- **Path confirmation**: prompts before opening if cleaning changes a `file://` URL (`cleanPath` / `FileLink.clean`, including decoded `%2F` climbing or decoded backslashes), if any path contains `..` (`climbs` / `FileLink.climbs`, including `C:../x`), or on web when an OSC 8 `file://` link's displayed text does not match the path/URL/suffix (on iOS, Ghostty omits displayed text for OSC 8, so every OSC 8 `file://` or scheme-less Rich path prompts).

### View images in-page on web and preview any supported file in QuickLook on iOS

- **Web (`web/src/files.ts`, `viewer.ts`)**: Ctrl/Cmd+click requests a ticket (ignoring duplicate in-flight clicks). For images (`png`, `jpg`, `jpeg`, `gif`, `webp`, `avif`, `bmp`, `ico`, `svg`) ≤50 MiB whose magic bytes match the image type and decoded dimensions ≤100 MP, opens a frosted modal viewer (`zoom-in`, `zoom-out`, `scan`, `download`, `x` Lucide icons, fit-to-window, Ctrl+wheel/pinch zoom, drag pan, Esc/outside-click close returning focus, revoking `blob:` URL on close; CSP allows `blob:` for images only). All other files, >50 MiB images, or signature mismatches navigate a hidden link to `/api/download?ticket=…` for streaming browser download (zero host-data blobs on page origin); viewer Download fetches a fresh ticket.
- **iOS (`TerminalView+Open.swift`, `Rex/Download.swift`)**: single tap (no modifier, respects mouse tracking, ignores duplicate in-flight taps; `FileLink.wrappedLink` also joins TUI-wrapped paths and bare previewable filenames `html`/`htm`/`md`/`markdown`/`pdf`/images) downloads via `Host.download` (`rex.data.bytes.v1`, capped at 256 MiB / `OpenedFiles.maxBytes`) into a temp file deleted on QuickLook dismiss and app launch. Shows progress after 0.3 s (tap outside cancels stream), opens `QLPreviewController` (iOS 26 tap toggles bar), and localizes errors (`No such file`, `A folder is not downloaded`, `Not a regular file`, `Permission denied`, `Too large`, `The host does not send files`) in `Localizable.xcstrings`.
- **Desktop visibility**: `file.get` emits `transfer` events, so connected desktop apps see web/iOS downloads in their transfer list.

## Failure modes

- **File truncated mid-stream**: gateway aborts the HTTP response (`panic(http.ErrAbortHandler)`) so browsers never accept a partial file as complete.
- **Ticket expired, reused, or >4 concurrent**: returns 404 (expired/reused) or `conflict` (5th open ticket); iOS rejecting a >256 MiB file before reading leaves its ticket open until the 60 s TTL expires.
- **FIFO, device, symlink escape, or missing file**: server refuses without blocking (`not_regular`, `denied` via `rex.LinksOutside`, `no_file`, `is_folder`); clients show localized status/alert errors.
- **Image spoofing or decompression bomb (web)**: magic-byte mismatch falls back to attachment download; images >100 MP refuse to render in the viewer and offer download.

## Alternatives

- **Control-issued one-shot ticket + `Host` check**: chosen, because browsers always send `Origin` on WebSockets and one-shot tickets cannot be forged by a DNS-rebinding page.
- **Plain `GET /api/download?block_id=…&path=…` with custom header**: rejected, because a DNS-rebinding page is same-origin with a plain-HTTP gateway, sends no `Origin`, triggers no preflight, sends no `Sec-Fetch-*`, and can attach any custom header.

## Security

- Gateway always serves `Content-Type: application/octet-stream`, `Content-Disposition: attachment`, `X-Content-Type-Options: nosniff`, and `Cache-Control: no-store`, so downloaded files never execute in the gateway origin.
- `Host` allowlisting (421) blocks DNS rebinding across all HTTP endpoints; `remotePath` filtering blocks Windows SMB/NTLM leaks; `cleanPath`/`climbs`/OSC 8 prompts block disguised sensitive-path clicks (such as `.ssh/id_ed25519`).

## Migration

- Additive: older servers omit `gorex.download` / rev 13, so web and iOS leave file paths as plain text and never invoke `download_begin`.

## Tests

- **Gateway (`internal/rexapi`)**: `download_begin` path resolution, error codes (`is_folder`, `not_regular`, `no_file`, `denied` on Unix, `too_large`, `internal`), `GET /api/download` headers/single-use/expiry/closed-control/mid-stream-abort, `Host` 421 on `/api/download` and `/api/spaces`, welcome `gorex.download` gating.
- **Server (`internal/rex`)**: `fileGet` refuses FIFO and device without blocking.
- **iOS (`ios/GoRexTests`)**: Swift path finder parity (absolute, `~/`, relative, `:line:col`, brackets, folders, schemeless URLs, Windows paths, `file://`), plus Simulator tap test opening QuickLook for a fake PNG and `No such file` alert.
- **Web (ego lite against scratch gateway)**: underline gating, Ctrl+click PNG viewer (zoom/pan/pinch/Esc/focus/download), mismatched-bytes download without blob, missing/folder errors, double-click dedup, mouse-tracking bypass.

## Open questions

1. **In-page PDF and plain-text viewer on web**: deferred past v1 (requires safe `<iframe>` blob handling).
2. **Clicking inline Kitty/sixel images to open the viewer**: separate change (needs no download).
3. **Reverse-proxy `Host` names**: addressed by `gorex rexapi web host add|remove NAME`.
