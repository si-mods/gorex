---
name: IOS-045
description: "Adds BYOK cloud ASR providers (Volcengine Doubao streaming WebSocket and OpenAI-compatible HTTP transcriptions) to Rex Go dictation without downloading local Core ML models. Use when changing iOS cloud speech recognition, dictation providers, or dictation settings."
metadata:
  created: "2026-12-04"
  updated: "2026-12-04"
---

# IOS-045: BYOK cloud ASR for iOS dictation

Status: built.

This doc extends [`IOS-031`](IOS-031-coreml-funasr-nano.md) and [`IOS-008`](IOS-008-icloud-sync.md) by adding user-configured (BYOK) cloud speech recognition providers to Rex Go dictation alongside on-device Core ML models.

## Problem

Rex Go dictation (`ios/GoRex/Terminal/Dictation.swift`) only supports on-device Core ML models (`SenseVoice Small` and `Fun-ASR-Nano`). Users who want higher Chinese-English technical accuracy, real-time streaming latency, or zero local model storage (240 to 700 MB on disk plus 180 MB RAM) cannot bring their own cloud ASR API keys such as Volcengine Doubao Speech or OpenAI-compatible transcription endpoints.

## Goal

- Support BYOK **Volcengine Doubao** streaming ASR over WebSocket v3 (`wss://openspeech.bytedance.com/api/v3/sauc/bigmodel_async`) with real-time incremental text while the mic is on.
- Support BYOK **OpenAI-compatible** HTTP transcription (`POST {base}/audio/transcriptions`) covering OpenAI, Groq, SiliconFlow, DashScope, and self-hosted Whisper servers.
- Require zero local model downloads (neither Core ML ASR weights nor Silero VAD) when a cloud provider is selected.
- Store cloud ASR API keys in iCloud Keychain and non-secret settings in iCloud KVS, matching `Polish` (`IOS-008`).

## Non-goals

- Shipping a GoRex-hosted ASR proxy or built-in shared API keys.
- Adding cloud ASR to the desktop or web clients (iOS only here).
- Auto-sending dictated text to the terminal (dictation always fills the field or pastes without Return; see `docs/lessons.md`).

## Design

```text
Mic (16 kHz Float PCM) -> SampleRing -> Listening
                                           |-- On-device (.senseVoice / .funASRNano): Silero VAD + Core ML
                                           |-- Volcengine (.volcengine): 200 ms PCM -> gzip -> WS v3 binary frames -> live Said updates
                                           '-- OpenAI (.openAI): buffer PCM -> 16-bit WAV -> POST /audio/transcriptions -> final text
```

### Choose on-device or cloud in Speech Recognition settings

- `Settings › Speech Recognition` (also linked from `Settings › Terminal`) presents a dedicated `Speech Transcription (ASR)` card with an `On-Device Recognition` toggle at the top.
- With `On-Device Recognition` on, the card shows the local Core ML models (`SenseVoice Small` and `Fun-ASR-Nano`) with download and swipe-to-delete controls.
- With `On-Device Recognition` off, the card reveals the cloud `Provider` menu (`Volcengine ASR` with a green `Streaming` badge, or `OpenAI-Compatible` with a blue `HTTP` badge), the Volcengine `Use New API Key` toggle (`X-Api-Key` vs legacy `APP ID` + `Access Token`), a rounded credential input with an eye show/hide button and a `Get API Key` link that opens the provider's console in `SFSafariViewController`, a `Connection Check` row with a live `Verify` button, and a collapsed `Advanced` section for custom `Resource ID` and `Endpoint`.
- `Polish` sits in its own section below `Speech Transcription (ASR)`.
- Tapping the mic with a cloud model selected and no key configured shows an alert pointing to `Settings › Speech Recognition` instead of the Core ML download prompt.

### Stream audio to Volcengine Doubao over WebSocket v3

- `VolcengineASR` opens a `URLSessionWebSocketTask` to the configured endpoint (default `wss://openspeech.bytedance.com/api/v3/sauc/bigmodel_async`) with `X-Api-Resource-Id` (default `volc.bigasr.sauc.duration`) and a per-session `X-Api-Connect-Id` UUID.
- When `App ID` is set, the handshake sends `X-Api-App-Key` and `X-Api-Access-Key`; when `App ID` is empty, it sends the unified `X-Api-Key` header.
- Frame 1 is a gzip-compressed JSON `fullClientRequest` (`msgType = 0x1`, `flags = 0x1`, `sequence = 1`) requesting 16 kHz 16-bit mono raw PCM with ITN, punctuation, and utterance boundaries (`show_utterances: true`).
- Audio streams in 200 ms chunks (`3200` samples = `6400` bytes of 16-bit little-endian PCM) as gzip-compressed `audioOnlyRequest` frames (`msgType = 0x2`, `flags = 0x1`, incrementing sequence); on mic stop, the trailing audio is sent with `flags = 0x3` and a negative sequence number.
- Incoming `fullServerResponse` frames (`msgType = 0x9`) decompress gzip when indicated, map definite utterances to `Dictation.Said.phrases` and open utterances to `Dictation.Said.open`, and resolve on the final negative-sequence response (15 s timeout after mic stop).

### Upload WAV to OpenAI-compatible endpoints on stop

- `OpenAIASR` accumulates 16 kHz 16-bit mono PCM while the mic is on, capped at 5 minutes (9.6 MB) to bound memory.
- On mic stop, audio shorter than 0.2 s returns empty text without a network call; otherwise `CloudASR.encodeWAV` wraps the PCM in a 44-byte RIFF/WAVE header and sends a `multipart/form-data` `POST {base}/audio/transcriptions` with `Authorization: Bearer <key>`, `model` (default `whisper-1`), and `response_format=json` (30 s timeout).
- `Polish` continues to run after any dictation provider finishes when a Polish key is configured.

### Keep secrets in iCloud Keychain and endpoints in iCloud KVS

- API keys live in iCloud Keychain under service `dev.gorex.ios.asr` (`account: "volcengine"` and `account: "openai"`) with `kSecAttrSynchronizable: true` and `kSecAttrAccessibleAfterFirstUnlock`.
- Non-secret fields (`cloudASRVolcURL`, `cloudASRVolcAppID`, `cloudASRVolcResourceID`, `cloudASROpenAIBase`, `cloudASROpenAIModel`) live in `UserDefaults` and sync via `CloudSettings.keys`.
- `SettingsView` writes a Keychain key only when the user edits that field, so a transient Keychain read error never clears a saved key.

### Code

- `ios/GoRex/Terminal/CloudASR.swift`: `CloudASR` config/Keychain store, gzip helpers, WAV encoder, `VolcengineASR` binary framing and WebSocket streaming client, and `OpenAIASR` multipart HTTP client.
- `ios/GoRex/Terminal/Dictation.swift`: `.volcengine` and `.openAI` cases on `Dictation.Model`, `isCloud` / `isReady`, and `Listening(runner:)` for cloud backends.
- `ios/GoRex/Rex/CloudSettings.swift`: registers the five non-secret cloud ASR keys for iCloud KVS sync.
- `ios/GoRex/Views/SettingsView.swift`: cloud model rows, inline provider config fields, and dedicated `Polish` section.
- `ios/GoRex/Views/TerminalScreen.swift`: cloud configuration check and alert on mic tap/hold instead of Core ML download prompt.

## Failure modes

- **Missing credentials**: mic tap shows a clear alert directing the user to `Settings › Terminal` and does not start recording.
- **Auth failure or server error**: Volcengine `0xF` error frames, non-success JSON codes, or OpenAI non-2xx HTTP responses surface the server message in the existing "Can't Recognise Speech" alert and stop recording cleanly.
- **Network drop or stall**: Volcengine enforces a 15 s post-stop response deadline and OpenAI enforces a 30 s request timeout; cancelling dictation cancels the active task and closes the WebSocket with `.goingAway`.
- **Backgrounding**: `TerminalScreen` calls `stopDictating()` on `.background`, which cancels the cloud task and closes the socket immediately.

## Alternatives

- **Volcengine WebSocket v3 + OpenAI HTTP**: chosen, because Volcengine delivers real-time streaming Chinese-English dictation while OpenAI `/audio/transcriptions` covers dozens of other BYOK providers with one simple client.
- **Volcengine HTTP Flash only**: simpler than WebSocket framing, but loses live streaming feedback while speaking.
- **Local Silero VAD + cloud chunking**: avoids sending silence to OpenAI, but forces a Core ML VAD download even for cloud-only users.

## Security

- Audio leaves the device only when the user explicitly selects a cloud model and enters their own API key.
- Credentials are never written to `UserDefaults`, logs, or iCloud KVS; they stay in iCloud Keychain.
- `NSMicrophoneUsageDescription` in `ios/project.yml` states that speech is recognised on-device or by a cloud service the user configures.

## Migration

- Existing users keep their saved `dictationModel` (`.senseVoice` or `.funASRNano`) with no change in behavior.
- Existing `Polish` keys and settings keep the same Keychain service and `UserDefaults` keys; only their Settings section header changes.

## Tests

- Volcengine binary framing: unit tests verify full-client request header/sequence/gzip layout, audio-only positive and negative sequence frames, server response parsing (gzipped and uncompressed, definite vs open utterances), and `0xF` error frame decoding.
- OpenAI multipart & WAV: unit tests verify 44-byte WAV header fields, `POST {base}/audio/transcriptions` URL, Bearer auth, multipart fields, JSON parsing, and error handling via `URLProtocol` stub.
- Listening lifecycle: unit tests verify `Listening(runner:)` streams `Dictation.Said` updates, finishes with final text, and cancels cleanly.
- iCloud sync: unit test verifies the five cloud ASR keys are registered in `CloudSettings.keys`.

## Phases

1. Single PR: design doc, `CloudASR.swift`, `Dictation.swift`, `CloudSettings.swift`, `SettingsView.swift`, `TerminalScreen.swift`, `project.yml`, unit tests, and What to Test fragment.
