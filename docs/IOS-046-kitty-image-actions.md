---
name: IOS-046
description: "Rex Go adds long-press image actions on Kitty inline images and in the pane gallery: direct save to Photos, offline QR code detection, and one-tap Rex Go host pairing. Use when you change Kitty image hit-testing, terminal context menus, or QR actions on iOS."
metadata:
  created: "2026-12-04"
  updated: "2026-12-04"
---

# IOS-046: Long-press Kitty image actions and QR pairing on iOS

Status: built (#1508).

This doc defines long-press actions on Kitty inline images in Rex Go on iOS and matching actions in the pane gallery ([`IOS-007`](IOS-007-pane-gallery.md)). It extends the `si-mods/ghosttykit-rootshell` C API ([`IOS-032`](IOS-032-merge-ghostty-vt.md)) with coordinate hit-testing for rendered Kitty placements.

## Problem

Programs and agents draw QR codes and screenshots directly inside a terminal pane using the Kitty graphics protocol. A user on iOS who sees a Rex Go pairing QR code in a terminal cannot act on it directly: long-pressing in `TerminalView` always starts text selection, saving an image requires opening the More menu, entering Gallery, opening the share sheet, and picking Save Image, and scanning a pairing QR code requires saving or screenshotting it first and switching to Remote Hosts.

## Goal

- Hit-test rendered Kitty placements in `TerminalView` at the touch point, accounting for scrollback, smooth scroll offset, top inset overscan, and Z-order.
- Show a native iOS context menu when the user long-presses a Kitty image in the terminal, without breaking text selection or loupe gestures on text.
- Save the image losslessly to the system Photos library in one tap, with toast feedback.
- Detect QR codes offline with `CIDetectorTypeQRCode`: offer one-tap Rex Go pairing (`TailcatPairSheet` or host add/update) when the QR code is a Rex Go pairing payload, browser open/copy for HTTP(S) URLs, and copy for other text.
- Expose the same direct save and QR actions in `GalleryView` and `GalleryPager`.

## Non-goals

- Decoding animated Kitty images as video or GIF; hit-testing reads the currently rendered frame.
- Adding a new server RPC or changing the Kitty graphics wire protocol.
- Changing desktop or web terminal image interactions.

## Design

### GhosttyKit C API

`si-mods/ghostty-rootshell` adds `kittyPlacementAt(pos_px_x, pos_px_y)` on the generic renderer and exports two C functions in `include/ghostty.h` and `src/apprt/embedded.zig`:

- `ghostty_surface_read_image_at(surface, x, y, out)`: converts view points `(x, y)` to framebuffer pixels, locks `renderer_state.mutex` then `renderer.draw_mutex` (matching `updateFrame` lock order), scans `kitty_placements` in reverse Z-order, unions the rendered rects of all placements sharing the hit `image_id` (handling row-sliced and Unicode placeholder virtual placements), and copies the full RGBA8888 image along with the union rect in view points.
- `ghostty_surface_free_image(surface, img)`: frees the RGBA buffer allocated by `ghostty_surface_read_image_at`.

### Terminal interaction

- `TerminalView` attaches a `UIContextMenuInteraction` (`imageMenu`).
- `TerminalView.gestureRecognizerShouldBegin(_:)` returns `false` for `longPress` when `hasKittyImage(at:)` hits a placement, so text selection never fights the context menu. Long-pressing anywhere outside a Kitty image behaves unchanged.
- `TerminalView+Image.swift` builds a `UIImage` from the RGBA buffer, previews the image cleanly in the context menu, and resolves QR payloads asynchronously via `UIDeferredMenuElement.uncached` so the menu opens without frame drops.

### Image actions and pairing

`ios/GoRex/Terminal/ImageActions.swift` centralizes three helpers shared by `TerminalView`, `GalleryView`, and `GalleryPager`:

- `ImageQR`: decodes QR strings from `UIImage` or image `Data` with `CIDetectorTypeQRCode`, and classifies payloads with priority `.rexPair` (`HostConfig(tailcat:)` or `HostConfig(pairing:)`), `.url` (`http`/`https`), then `.text`.
- `PhotoSaver`: requests `.addOnly` authorization via `PHPhotoLibrary` and writes lossless PNG data via `PHAssetCreationRequest`, reporting success or permission errors through `Toasts.shared`.
- `PairingPresenter`: mirrors `RemoteHostsView.pair(_:)` on `HostStore.current`, presenting `TailcatPairSheet` (or `HostForm` if already paired) on `TopAlertPresenter.topViewController` so pairing works from both the terminal and full-screen gallery covers.

### Gallery integration

- `GalleryView` thumbnail context menu adds "Save to Photos" and, for local Kitty PNGs containing a QR code, the matching QR action (including Rex Go pairing).
- `GalleryPager` detects QR codes on the currently loaded page and shows a "Save to Photos" button and, when a QR code is present, a QR/pairing action button in the bottom bar.

## Tests

- Unit tests in `ios/GoRexTests/ImageActionsTests.swift` cover `ImageQR.classify` (tailcat pair, LAN pair, HTTP(S) URL, plain text, priority ordering), `ImageQR.detect` on generated CoreImage QR codes, and `RGBAImage.makeCGImage` buffer conversion.
- Build and run `GoRexTests` on the Mac mini simulator against the updated `GhosttyKitAppStore` release.
