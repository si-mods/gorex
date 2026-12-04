import Foundation
import Security

/// Errors returned by cloud speech-recognition providers.
nonisolated enum CloudASRError: LocalizedError, Equatable, Sendable {
    case notConfigured(String)
    case invalidEndpoint(String)
    case compressionFailed
    case malformedFrame
    case serverError(code: Int, message: String)
    case timedOut

    var errorDescription: String? {
        switch self {
        case .notConfigured(let provider):
            String(localized: "\(provider) is not configured. Enter your API key in Settings › Terminal.")
        case .invalidEndpoint(let url):
            String(localized: "Invalid cloud ASR endpoint: \(url)")
        case .compressionFailed:
            String(localized: "Failed to compress or decompress audio payload.")
        case .malformedFrame:
            String(localized: "Received an invalid response from the speech service.")
        case .serverError(let code, let message):
            message.isEmpty
                ? String(localized: "Speech service returned error \(code).")
                : String(localized: "Speech service error (\(code)): \(message)")
        case .timedOut:
            String(localized: "Speech service timed out.")
        }
    }
}

/// User-configured (BYOK) cloud speech-recognition settings and Keychain secrets.
/// Non-secret settings sync via iCloud KVS (`CloudSettings`); API keys sync via
/// iCloud Keychain (`kSecAttrSynchronizable`).
nonisolated enum CloudASR {
    static let volcURLKey = "cloudASRVolcURL"
    static let volcAppIDKey = "cloudASRVolcAppID"
    static let volcResourceIDKey = "cloudASRVolcResourceID"
    static let volcUseNewKeyKey = "cloudASRVolcUseNewKey"
    static let openAIBaseKey = "cloudASROpenAIBase"
    static let openAIModelKey = "cloudASROpenAIModel"

    static let defaultVolcURL = "wss://openspeech.bytedance.com/api/v3/sauc/bigmodel_async"
    static let defaultVolcResourceID = "volc.bigasr.sauc.duration"
    static let defaultOpenAIBase = "https://api.openai.com/v1"
    static let defaultOpenAIModel = "whisper-1"

    /// Direct console URL where the user can create or copy an API key for the
    /// selected cloud ASR provider.
    static func consoleURL(for model: Dictation.Model, openAIBase: String = "") -> URL? {
        switch model {
        case .volcengine:
            return URL(string: "https://console.volcengine.com/speech/app")
        case .openAI:
            let host = URL(string: openAIBase.trimmingCharacters(in: .whitespacesAndNewlines))?.host()?.lowercased() ?? ""
            if host == "groq.com" || host.hasSuffix(".groq.com") {
                return URL(string: "https://console.groq.com/keys")
            }
            if host == "siliconflow.cn" || host.hasSuffix(".siliconflow.cn")
                || host == "siliconflow.com" || host.hasSuffix(".siliconflow.com") {
                return URL(string: "https://cloud.siliconflow.cn/account/ak")
            }
            if host.hasSuffix(".aliyuncs.com") || host == "aliyuncs.com" {
                return URL(string: "https://bailian.console.aliyun.com/?apiKey=1#/api-key")
            }
            return URL(string: "https://platform.openai.com/api-keys")
        case .senseVoice, .funASRNano:
            return nil
        }
    }

    /// Whether Volcengine uses the new unified `X-Api-Key` header (default true)
    /// rather than legacy `X-Api-App-Key` + `X-Api-Access-Key`.
    static var volcUseNewKey: Bool {
        if let v = UserDefaults.standard.object(forKey: volcUseNewKeyKey) as? Bool { return v }
        return true
    }

    /// Whether a cloud model has the credentials required to start dictation.
    static func isConfigured(_ model: Dictation.Model) -> Bool {
        switch model {
        case .volcengine:
            let hasKey = !(volcKey ?? "").trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
            if volcUseNewKey { return hasKey }
            let hasAppID = !(UserDefaults.standard.string(forKey: volcAppIDKey) ?? "").trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
            return hasKey && hasAppID
        case .openAI:
            return !(openAIKey ?? "").trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
        case .senseVoice, .funASRNano:
            return false
        }
    }

    static var savedVolcengine: VolcengineASR? {
        guard let key = volcKey?.trimmingCharacters(in: .whitespacesAndNewlines), !key.isEmpty else { return nil }
        let d = UserDefaults.standard
        let url = d.string(forKey: volcURLKey)?.trimmingCharacters(in: .whitespacesAndNewlines)
        let appID = volcUseNewKey ? "" : (d.string(forKey: volcAppIDKey)?.trimmingCharacters(in: .whitespacesAndNewlines) ?? "")
        if !volcUseNewKey, appID.isEmpty { return nil }
        let resourceID = d.string(forKey: volcResourceIDKey)?.trimmingCharacters(in: .whitespacesAndNewlines)
        return VolcengineASR(
            url: (url?.isEmpty == false ? url! : defaultVolcURL),
            appID: appID,
            apiKey: key,
            resourceID: (resourceID?.isEmpty == false ? resourceID! : defaultVolcResourceID)
        )
    }

    static var savedOpenAI: OpenAIASR? {
        guard let key = openAIKey?.trimmingCharacters(in: .whitespacesAndNewlines), !key.isEmpty else { return nil }
        let d = UserDefaults.standard
        let base = d.string(forKey: openAIBaseKey)?.trimmingCharacters(in: .whitespacesAndNewlines)
        let model = d.string(forKey: openAIModelKey)?.trimmingCharacters(in: .whitespacesAndNewlines)
        return OpenAIASR(
            base: (base?.isEmpty == false ? base! : defaultOpenAIBase),
            model: (model?.isEmpty == false ? model! : defaultOpenAIModel),
            apiKey: key
        )
    }

    // MARK: - iCloud Keychain

    private static let service = "dev.gorex.ios.asr"

    static var volcKey: String? {
        get { readKey(account: "volcengine") }
        set { writeKey(newValue, account: "volcengine") }
    }

    static var openAIKey: String? {
        get { readKey(account: "openai") }
        set { writeKey(newValue, account: "openai") }
    }

    private static func query(account: String, extra: [CFString: Any]) -> CFDictionary {
        var base: [CFString: Any] = [
            kSecClass: kSecClassGenericPassword,
            kSecAttrService: service,
            kSecAttrAccount: account,
        ]
        for (k, v) in extra { base[k] = v }
        return base as CFDictionary
    }

    private static func readKey(account: String) -> String? {
        var data: CFTypeRef?
        let status = SecItemCopyMatching(
            query(account: account, extra: [kSecReturnData: true, kSecAttrSynchronizable: kSecAttrSynchronizableAny]),
            &data
        )
        guard status == errSecSuccess, let data = data as? Data else { return nil }
        return String(decoding: data, as: UTF8.self)
    }

    private static func writeKey(_ value: String?, account: String) {
        let any = query(account: account, extra: [kSecAttrSynchronizable: kSecAttrSynchronizableAny])
        guard let value, !value.isEmpty else {
            SecItemDelete(any)
            return
        }
        if SecItemUpdate(any, [kSecValueData: Data(value.utf8)] as CFDictionary) == errSecSuccess { return }
        SecItemDelete(any)
        SecItemAdd(query(account: account, extra: [
            kSecValueData: Data(value.utf8),
            kSecAttrSynchronizable: true,
            kSecAttrAccessible: kSecAttrAccessibleAfterFirstUnlock,
        ]), nil)
    }

    // MARK: - Audio encoding

    /// Converts 16 kHz mono Float samples in [-1, 1] into 16-bit signed little-endian PCM.
    static func pcm16Data(from samples: [Float]) -> Data {
        var data = Data(capacity: samples.count * 2)
        for s in samples {
            let clamped = max(-1.0, min(1.0, s))
            var sample = Int16(clamped * 32767.0).littleEndian
            withUnsafeBytes(of: &sample) { data.append(contentsOf: $0) }
        }
        return data
    }

    /// Wraps raw 16-bit signed little-endian PCM in a standard 44-byte RIFF/WAVE header.
    static func encodeWAV(pcm16: Data, sampleRate: Int = 16_000, channels: Int = 1) -> Data {
        let bitsPerSample = 16
        let byteRate = UInt32(sampleRate * channels * (bitsPerSample / 8))
        let blockAlign = UInt16(channels * (bitsPerSample / 8))
        let dataSize = UInt32(pcm16.count)
        let riffSize = UInt32(36) + dataSize

        var wav = Data(capacity: 44 + pcm16.count)
        wav.append(contentsOf: "RIFF".utf8)
        appendLE(riffSize, to: &wav)
        wav.append(contentsOf: "WAVE".utf8)
        wav.append(contentsOf: "fmt ".utf8)
        appendLE(UInt32(16), to: &wav)
        appendLE(UInt16(1), to: &wav) // PCM
        appendLE(UInt16(channels), to: &wav)
        appendLE(UInt32(sampleRate), to: &wav)
        appendLE(byteRate, to: &wav)
        appendLE(blockAlign, to: &wav)
        appendLE(UInt16(bitsPerSample), to: &wav)
        wav.append(contentsOf: "data".utf8)
        appendLE(dataSize, to: &wav)
        wav.append(pcm16)
        return wav
    }

    private static func appendLE<T: FixedWidthInteger>(_ value: T, to data: inout Data) {
        var le = value.littleEndian
        withUnsafeBytes(of: &le) { data.append(contentsOf: $0) }
    }

    // MARK: - Gzip (zlib)

    static func gzipCompress(_ input: Data) throws -> Data {
        var stream = z_stream()
        let initStatus = deflateInit2_(
            &stream,
            Z_DEFAULT_COMPRESSION,
            Z_DEFLATED,
            MAX_WBITS + 16,
            8,
            Z_DEFAULT_STRATEGY,
            ZLIB_VERSION,
            Int32(MemoryLayout<z_stream>.size)
        )
        guard initStatus == Z_OK else { throw CloudASRError.compressionFailed }
        defer { deflateEnd(&stream) }

        var output = Data()
        let chunkSize = 16_384
        var buffer = [UInt8](repeating: 0, count: chunkSize)

        let status: Int32 = input.withUnsafeBytes { raw in
            stream.next_in = UnsafeMutablePointer(mutating: raw.bindMemory(to: Bytef.self).baseAddress)
            stream.avail_in = uInt(input.count)
            var ret: Int32 = Z_OK
            repeat {
                buffer.withUnsafeMutableBytes { outRaw in
                    stream.next_out = outRaw.bindMemory(to: Bytef.self).baseAddress
                    stream.avail_out = uInt(chunkSize)
                    ret = deflate(&stream, Z_FINISH)
                }
                let produced = chunkSize - Int(stream.avail_out)
                if produced > 0 { output.append(contentsOf: buffer[0..<produced]) }
            } while ret == Z_OK
            return ret
        }
        guard status == Z_STREAM_END else { throw CloudASRError.compressionFailed }
        return output
    }

    static func gzipDecompress(_ input: Data, maxBytes: Int = 16 << 20) throws -> Data {
        guard !input.isEmpty else { return Data() }
        var stream = z_stream()
        let initStatus = inflateInit2_(
            &stream,
            MAX_WBITS + 16,
            ZLIB_VERSION,
            Int32(MemoryLayout<z_stream>.size)
        )
        guard initStatus == Z_OK else { throw CloudASRError.compressionFailed }
        defer { inflateEnd(&stream) }

        var output = Data()
        let chunkSize = 16_384
        var buffer = [UInt8](repeating: 0, count: chunkSize)

        let status: Int32 = input.withUnsafeBytes { raw in
            stream.next_in = UnsafeMutablePointer(mutating: raw.bindMemory(to: Bytef.self).baseAddress)
            stream.avail_in = uInt(input.count)
            var ret: Int32 = Z_OK
            repeat {
                buffer.withUnsafeMutableBytes { outRaw in
                    stream.next_out = outRaw.bindMemory(to: Bytef.self).baseAddress
                    stream.avail_out = uInt(chunkSize)
                    ret = inflate(&stream, Z_NO_FLUSH)
                }
                let produced = chunkSize - Int(stream.avail_out)
                if produced > 0 {
                    if output.count + produced > maxBytes { return Z_MEM_ERROR }
                    output.append(contentsOf: buffer[0..<produced])
                }
            } while ret == Z_OK
            return ret
        }
        guard status == Z_STREAM_END else { throw CloudASRError.compressionFailed }
        return output
    }
}

// MARK: - Volcengine Doubao Streaming ASR (WebSocket v3)

/// Streams 16 kHz 16-bit mono PCM over Volcengine's SAUC v3 binary WebSocket
/// protocol (`wss://openspeech.bytedance.com/api/v3/sauc/bigmodel_async`),
/// emitting live interim and definite utterances into `Dictation.Said`.
nonisolated struct VolcengineASR: Sendable {
    var url: String
    var appID: String
    var apiKey: String
    var resourceID: String
    var session: URLSession = .shared
    /// How long to wait for the final server response after the mic stops.
    var finishTimeout: Duration = .seconds(15)

    /// 200 ms of 16 kHz mono audio per WebSocket packet.
    static let chunkSamples = 3_200
    private static let poll = Duration.milliseconds(40)

    nonisolated struct Utterance: Equatable, Sendable {
        let text: String
        let definite: Bool
    }

    nonisolated enum ServerMessage: Equatable, Sendable {
        case response(sequence: Int32?, isFinal: Bool, text: String, utterances: [Utterance])
        case error(code: UInt32, message: String)
    }

    // Protocol constants
    static let protocolVersion: UInt8 = 0x1
    static let headerSizeWords: UInt8 = 0x1
    static let msgTypeFullClient: UInt8 = 0x1
    static let msgTypeAudioOnly: UInt8 = 0x2
    static let msgTypeFullServer: UInt8 = 0x9
    static let msgTypeError: UInt8 = 0xF
    static let flagPosSequence: UInt8 = 0x1
    static let flagNegNoSequence: UInt8 = 0x2
    static let flagNegWithSequence: UInt8 = 0x3
    static let serialNone: UInt8 = 0x0
    static let serialJSON: UInt8 = 0x1
    static let compressNone: UInt8 = 0x0
    static let compressGzip: UInt8 = 0x1

    /// Builds the WebSocket upgrade request with Volcengine v3 auth headers.
    func handshakeRequest(connectID: String = UUID().uuidString) -> URLRequest? {
        let trimmed = url.trimmingCharacters(in: .whitespacesAndNewlines)
        guard let endpoint = URL(string: trimmed),
              let scheme = endpoint.scheme?.lowercased(),
              scheme == "wss" || scheme == "ws" else { return nil }
        var r = URLRequest(url: endpoint)
        if appID.isEmpty {
            r.setValue(apiKey, forHTTPHeaderField: "X-Api-Key")
        } else {
            r.setValue(appID, forHTTPHeaderField: "X-Api-App-Key")
            r.setValue(apiKey, forHTTPHeaderField: "X-Api-Access-Key")
        }
        r.setValue(resourceID, forHTTPHeaderField: "X-Api-Resource-Id")
        r.setValue(connectID, forHTTPHeaderField: "X-Api-Connect-Id")
        return r
    }

    /// Encodes the initial JSON configuration frame (sequence 1, gzipped).
    static func encodeFullClientRequest(sequence: Int32 = 1) throws -> Data {
        let payload: [String: Any] = [
            "user": ["uid": "rex-go"],
            "audio": [
                "format": "pcm",
                "codec": "raw",
                "rate": 16_000,
                "bits": 16,
                "channel": 1,
            ],
            "request": [
                "model_name": "bigmodel",
                "enable_itn": true,
                "enable_punc": true,
                "show_utterances": true,
            ],
        ]
        let json = try JSONSerialization.data(withJSONObject: payload)
        let compressed = try CloudASR.gzipCompress(json)
        return frame(
            msgType: msgTypeFullClient,
            flags: flagPosSequence,
            serialization: serialJSON,
            compression: compressGzip,
            sequence: sequence,
            payload: compressed
        )
    }

    /// Encodes a streaming PCM audio packet; the final packet carries a negative sequence.
    static func encodeAudioRequest(_ pcm16: Data, sequence: Int32, isLast: Bool) throws -> Data {
        let compressed = pcm16.isEmpty ? Data() : try CloudASR.gzipCompress(pcm16)
        let compression = pcm16.isEmpty ? compressNone : compressGzip
        let flags = isLast ? flagNegWithSequence : flagPosSequence
        let seq = isLast ? -abs(sequence) : abs(sequence)
        return frame(
            msgType: msgTypeAudioOnly,
            flags: flags,
            serialization: serialNone,
            compression: compression,
            sequence: seq,
            payload: compressed
        )
    }

    private static func frame(msgType: UInt8, flags: UInt8, serialization: UInt8, compression: UInt8,
                              sequence: Int32, payload: Data) -> Data {
        var out = Data(capacity: 12 + payload.count)
        out.append((protocolVersion << 4) | headerSizeWords)
        out.append((msgType << 4) | (flags & 0x0F))
        out.append((serialization << 4) | (compression & 0x0F))
        out.append(0x00)
        appendBE(sequence, to: &out)
        appendBE(UInt32(payload.count), to: &out)
        out.append(payload)
        return out
    }

    /// Parses a binary server frame into a transcription response or error.
    static func parseServerFrame(_ data: Data) throws -> ServerMessage {
        guard data.count >= 4 else { throw CloudASRError.malformedFrame }
        let headerSize = Int(data[0] & 0x0F) * 4
        guard headerSize >= 4, data.count >= headerSize else { throw CloudASRError.malformedFrame }
        let msgType = (data[1] >> 4) & 0x0F
        let flags = data[1] & 0x0F
        let compression = data[2] & 0x0F

        var offset = headerSize

        if msgType == msgTypeError {
            guard offset + 8 <= data.count else { throw CloudASRError.malformedFrame }
            let code = readBEUInt32(data, at: offset)
            offset += 4
            let size = Int(readBEUInt32(data, at: offset))
            offset += 4
            guard offset + size <= data.count else { throw CloudASRError.malformedFrame }
            var body = Data(data[offset..<(offset + size)])
            if compression == compressGzip, !body.isEmpty {
                body = try CloudASR.gzipDecompress(body)
            }
            let message = extractErrorMessage(from: body)
            return .error(code: code, message: message)
        }

        guard msgType == msgTypeFullServer else { throw CloudASRError.malformedFrame }

        var sequence: Int32?
        if (flags & 0x01) != 0 {
            guard offset + 4 <= data.count else { throw CloudASRError.malformedFrame }
            sequence = readBEInt32(data, at: offset)
            offset += 4
        }
        let isFinal = flags == flagNegNoSequence || flags == flagNegWithSequence || (sequence.map { $0 < 0 } ?? false)

        guard offset + 4 <= data.count else { throw CloudASRError.malformedFrame }
        let payloadSize = Int(readBEUInt32(data, at: offset))
        offset += 4
        guard offset + payloadSize <= data.count else { throw CloudASRError.malformedFrame }

        var payload = Data(data[offset..<(offset + payloadSize)])
        if compression == compressGzip, !payload.isEmpty {
            payload = try CloudASR.gzipDecompress(payload)
        }

        guard !payload.isEmpty else {
            return .response(sequence: sequence, isFinal: isFinal, text: "", utterances: [])
        }
        guard let json = try JSONSerialization.jsonObject(with: payload) as? [String: Any] else {
            throw CloudASRError.malformedFrame
        }
        if let code = json["code"] as? Int, code != 0, code != 1000, code != 20_000_000 {
            let msg = (json["message"] as? String) ?? ""
            return .error(code: UInt32(max(0, code)), message: msg)
        }
        let result = json["result"] as? [String: Any]
        let text = (result?["text"] as? String) ?? ""
        var utterances: [Utterance] = []
        if let rawList = result?["utterances"] as? [[String: Any]] {
            utterances = rawList.compactMap { item in
                guard let t = item["text"] as? String else { return nil }
                return Utterance(text: t, definite: (item["definite"] as? Bool) ?? false)
            }
        }
        return .response(sequence: sequence, isFinal: isFinal, text: text, utterances: utterances)
    }

    /// Tests the WebSocket handshake and credentials by sending an initial config
    /// frame and an empty final audio packet, then checking the server reply.
    func verify(timeout: Duration = .seconds(10)) async throws {
        guard let req = handshakeRequest() else { throw CloudASRError.invalidEndpoint(url) }
        let ws = session.webSocketTask(with: req)
        ws.resume()
        defer { ws.cancel(with: .goingAway, reason: nil) }

        let initial = try Self.encodeFullClientRequest(sequence: 1)
        let emptyLast = try Self.encodeAudioRequest(Data(), sequence: 2, isLast: true)
        try await withThrowingTaskGroup(of: Void.self) { group in
            group.addTask {
                try await ws.send(.data(initial))
                try await ws.send(.data(emptyLast))
                let message = try await ws.receive()
                let data: Data
                switch message {
                case .data(let d): data = d
                case .string(let s): data = Data(s.utf8)
                @unknown default: throw CloudASRError.malformedFrame
                }
                let parsed = try Self.parseServerFrame(data)
                if case .error(let code, let msg) = parsed {
                    throw CloudASRError.serverError(code: Int(code), message: msg)
                }
            }
            group.addTask {
                try await Task.sleep(for: timeout)
                throw CloudASRError.timedOut
            }
            defer { group.cancelAll() }
            try await group.next()
        }
    }

    /// Streams audio from `ring` over WebSocket until `ring.finished`, updating `show` live.
    func run(audio: SampleRing, show: AsyncStream<Dictation.Said>.Continuation) async throws -> String {
        guard let req = handshakeRequest() else { throw CloudASRError.invalidEndpoint(url) }
        let ws = session.webSocketTask(with: req)
        ws.resume()
        defer { ws.cancel(with: .goingAway, reason: nil) }

        let initial = try Self.encodeFullClientRequest(sequence: 1)
        try await ws.send(.data(initial))

        return try await withThrowingTaskGroup(of: String?.self) { group in
            // Task 1: Stream 200 ms PCM chunks to the server, ending with a negative sequence.
            group.addTask {
                var chunk = [Float](repeating: 0, count: Self.chunkSamples)
                var filled = 0
                var seq: Int32 = 2
                while true {
                    try Task.checkCancellation()
                    let over = audio.finished
                    let n = chunk.withUnsafeMutableBufferPointer {
                        audio.read(into: UnsafeMutableBufferPointer(rebasing: $0[filled...]))
                    }
                    filled += n
                    if filled == chunk.count {
                        let pcm = CloudASR.pcm16Data(from: chunk)
                        let frame = try Self.encodeAudioRequest(pcm, sequence: seq, isLast: false)
                        try await ws.send(.data(frame))
                        seq += 1
                        filled = 0
                    } else if over {
                        let tail = filled > 0 ? CloudASR.pcm16Data(from: Array(chunk[..<filled])) : Data()
                        let frame = try Self.encodeAudioRequest(tail, sequence: seq, isLast: true)
                        try await ws.send(.data(frame))
                        // Wait up to finishTimeout for the receiver to collect the final packet.
                        try await Task.sleep(for: finishTimeout)
                        throw CloudASRError.timedOut
                    } else {
                        try await Task.sleep(for: Self.poll)
                    }
                }
            }

            // Task 2: Receive recognition responses and publish live Dictation.Said updates.
            group.addTask {
                var latestText = ""
                while true {
                    try Task.checkCancellation()
                    let message = try await ws.receive()
                    let data: Data
                    switch message {
                    case .data(let d): data = d
                    case .string(let s): data = Data(s.utf8)
                    @unknown default: continue
                    }
                    let parsed = try Self.parseServerFrame(data)
                    switch parsed {
                    case .error(let code, let msg):
                        throw CloudASRError.serverError(code: Int(code), message: msg)
                    case .response(_, let isFinal, let text, let utterances):
                        let said = Self.buildSaid(text: text, utterances: utterances, isFinal: isFinal)
                        let candidate = text.trimmingCharacters(in: .whitespacesAndNewlines)
                        if !candidate.isEmpty { latestText = candidate }
                        else if !said.text.isEmpty { latestText = said.text }
                        show.yield(said)
                        if isFinal { return latestText }
                    }
                }
            }

            defer { group.cancelAll() }
            while let result = try await group.next() {
                if let final = result { return final }
            }
            return ""
        }
    }

    static func buildSaid(text: String, utterances: [Utterance], isFinal: Bool) -> Dictation.Said {
        if !utterances.isEmpty {
            let definite = utterances.filter(\.definite).map(\.text).filter { !$0.isEmpty }
            let open = Dictation.joined(utterances.filter { !$0.definite }.map(\.text))
            if isFinal {
                let all = definite + (open.isEmpty ? [] : [open])
                return Dictation.Said(phrases: all, open: "")
            }
            return Dictation.Said(phrases: definite, open: open)
        }
        let cleaned = text.trimmingCharacters(in: .whitespacesAndNewlines)
        if isFinal {
            return Dictation.Said(phrases: cleaned.isEmpty ? [] : [cleaned], open: "")
        }
        return Dictation.Said(phrases: [], open: cleaned)
    }

    private static func appendBE<T: FixedWidthInteger>(_ value: T, to data: inout Data) {
        var be = value.bigEndian
        withUnsafeBytes(of: &be) { data.append(contentsOf: $0) }
    }

    private static func readBEUInt32(_ data: Data, at offset: Int) -> UInt32 {
        UInt32(data[offset]) << 24 | UInt32(data[offset + 1]) << 16 | UInt32(data[offset + 2]) << 8 | UInt32(data[offset + 3])
    }

    private static func readBEInt32(_ data: Data, at offset: Int) -> Int32 {
        Int32(bitPattern: readBEUInt32(data, at: offset))
    }

    private static func extractErrorMessage(from data: Data) -> String {
        if let json = try? JSONSerialization.jsonObject(with: data) as? [String: Any] {
            if let msg = json["message"] as? String, !msg.isEmpty { return msg }
            if let err = json["error"] as? String, !err.isEmpty { return err }
        }
        return String(decoding: data, as: UTF8.self).trimmingCharacters(in: .whitespacesAndNewlines)
    }
}

// MARK: - OpenAI-Compatible Cloud ASR (HTTP /audio/transcriptions)

/// Buffers 16 kHz mono audio while the mic is on, wraps it as a WAV file on stop,
/// and uploads it to an OpenAI-compatible `/audio/transcriptions` endpoint.
nonisolated struct OpenAIASR: Sendable {
    var base: String
    var model: String
    var apiKey: String
    var session: URLSession = .shared
    var timeout: Duration = .seconds(30)

    /// Minimum audio to upload (0.2 s at 16 kHz, 16-bit mono = 6400 bytes).
    static let minPCMBytes = 3_200 * 2
    /// Maximum audio buffered per dictation (5 min at 16 kHz, 16-bit mono = 9.6 MB).
    static let maxPCMBytes = 5 * 60 * 16_000 * 2
    private static let poll = Duration.milliseconds(50)

    /// Builds a `POST {base}/audio/transcriptions` multipart/form-data request.
    func request(wav: Data, boundary: String = "GoRex-\(UUID().uuidString)") -> URLRequest? {
        let trimmed = base.trimmingCharacters(in: .whitespacesAndNewlines).trimmingCharacters(in: CharacterSet(charactersIn: "/"))
        guard let url = URL(string: trimmed + "/audio/transcriptions"),
              url.scheme == "https" || url.scheme == "http" else { return nil }

        var body = Data()
        func appendField(_ name: String, _ value: String) {
            body.append(contentsOf: "--\(boundary)\r\n".utf8)
            body.append(contentsOf: "Content-Disposition: form-data; name=\"\(name)\"\r\n\r\n".utf8)
            body.append(contentsOf: "\(value)\r\n".utf8)
        }
        appendField("model", model)
        appendField("response_format", "json")
        body.append(contentsOf: "--\(boundary)\r\n".utf8)
        body.append(contentsOf: "Content-Disposition: form-data; name=\"file\"; filename=\"audio.wav\"\r\n".utf8)
        body.append(contentsOf: "Content-Type: audio/wav\r\n\r\n".utf8)
        body.append(wav)
        body.append(contentsOf: "\r\n--\(boundary)--\r\n".utf8)

        var r = URLRequest(url: url, timeoutInterval: timeout / .seconds(1))
        r.httpMethod = "POST"
        r.setValue("Bearer \(apiKey)", forHTTPHeaderField: "Authorization")
        r.setValue("multipart/form-data; boundary=\(boundary)", forHTTPHeaderField: "Content-Type")
        r.httpBody = body
        return r
    }

    /// Uploads raw 16-bit 16 kHz mono PCM as WAV and returns the transcribed text.
    func transcribe(pcm16: Data) async throws -> String {
        guard pcm16.count >= Self.minPCMBytes else { return "" }
        let wav = CloudASR.encodeWAV(pcm16: pcm16)
        guard let req = request(wav: wav) else { throw CloudASRError.invalidEndpoint(base) }
        let (data, response) = try await session.data(for: req)
        let code = (response as? HTTPURLResponse)?.statusCode ?? 0
        guard (200..<300).contains(code) else {
            let message = Self.extractErrorMessage(from: data)
            throw CloudASRError.serverError(code: code, message: message)
        }
        if let json = try? JSONSerialization.jsonObject(with: data) as? [String: Any],
           let text = json["text"] as? String {
            return text.trimmingCharacters(in: .whitespacesAndNewlines)
        }
        return String(decoding: data, as: UTF8.self).trimmingCharacters(in: .whitespacesAndNewlines)
    }

    /// Sends a 0.3 s silent WAV clip to verify endpoint reachability and API key.
    func verify() async throws {
        let silentPCM = Data(count: 4_800 * 2)
        _ = try await transcribe(pcm16: silentPCM)
    }

    /// Buffers audio from `ring` until the mic stops, then uploads and yields the result.
    func run(audio: SampleRing, show: AsyncStream<Dictation.Said>.Continuation) async throws -> String {
        var pcm = Data()
        var buf = [Float](repeating: 0, count: 3_200)
        while true {
            try Task.checkCancellation()
            let over = audio.finished
            let n = buf.withUnsafeMutableBufferPointer { audio.read(into: $0) }
            if n > 0, pcm.count < Self.maxPCMBytes {
                let remainingSamples = (Self.maxPCMBytes - pcm.count) / 2
                let take = min(n, remainingSamples)
                if take > 0 { pcm.append(CloudASR.pcm16Data(from: Array(buf[..<take]))) }
            }
            if over, n == 0 { break }
            if n == 0 { try await Task.sleep(for: Self.poll) }
        }
        try Task.checkCancellation()
        let text = try await transcribe(pcm16: pcm)
        if !text.isEmpty {
            show.yield(Dictation.Said(phrases: [text], open: ""))
        }
        return text
    }

    private static func extractErrorMessage(from data: Data) -> String {
        if let json = try? JSONSerialization.jsonObject(with: data) as? [String: Any] {
            if let err = json["error"] as? [String: Any], let msg = err["message"] as? String, !msg.isEmpty { return msg }
            if let msg = json["message"] as? String, !msg.isEmpty { return msg }
        }
        return String(decoding: data, as: UTF8.self).trimmingCharacters(in: .whitespacesAndNewlines)
    }
}
