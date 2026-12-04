import XCTest

/// Cloud ASR unit tests: WAV & gzip encoding, Volcengine SAUC v3 binary protocol
/// framing and parsing, OpenAI-compatible multipart HTTP requests, Listening
/// streaming lifecycle, and CloudSettings sync registration.
nonisolated final class CloudASRTests: XCTestCase {
    override func tearDown() {
        ASRStub.set(nil)
        super.tearDown()
    }

    private func openAI(base: String = CloudASR.defaultOpenAIBase, model: String = CloudASR.defaultOpenAIModel, key: String = "sk-test") -> OpenAIASR {
        let config = URLSessionConfiguration.ephemeral
        config.protocolClasses = [ASRStub.self]
        return OpenAIASR(base: base, model: model, apiKey: key, session: URLSession(configuration: config), timeout: .seconds(2))
    }

    func testGzipRoundTrip() throws {
        let original = Data("Hello 火山引擎 Volcengine ASR 1234567890!".utf8)
        let compressed = try CloudASR.gzipCompress(original)
        XCTAssertGreaterThan(compressed.count, 2)
        XCTAssertEqual(compressed[0], 0x1F)
        XCTAssertEqual(compressed[1], 0x8B)
        let decompressed = try CloudASR.gzipDecompress(compressed)
        XCTAssertEqual(decompressed, original)
    }

    func testPCM16AndWAVEncoding() {
        let samples: [Float] = [-1.5, -1.0, 0.0, 0.5, 1.0, 1.5]
        let pcm = CloudASR.pcm16Data(from: samples)
        XCTAssertEqual(pcm.count, samples.count * 2)

        let wav = CloudASR.encodeWAV(pcm16: pcm, sampleRate: 16_000, channels: 1)
        XCTAssertEqual(wav.count, 44 + pcm.count)
        XCTAssertEqual(String(decoding: wav[0..<4], as: UTF8.self), "RIFF")
        XCTAssertEqual(String(decoding: wav[8..<12], as: UTF8.self), "WAVE")
        XCTAssertEqual(String(decoding: wav[12..<16], as: UTF8.self), "fmt ")
        XCTAssertEqual(String(decoding: wav[36..<40], as: UTF8.self), "data")
        // Little-endian data chunk size at bytes 40..44 equals pcm.count
        let dataSize = UInt32(wav[40]) | (UInt32(wav[41]) << 8) | (UInt32(wav[42]) << 16) | (UInt32(wav[43]) << 24)
        XCTAssertEqual(Int(dataSize), pcm.count)
    }

    func testVolcengineHandshakeHeaders() throws {
        let appAuth = VolcengineASR(
            url: CloudASR.defaultVolcURL,
            appID: "123456",
            apiKey: "tok-abc",
            resourceID: "volc.seedasr.sauc.duration"
        )
        let r1 = try XCTUnwrap(appAuth.handshakeRequest(connectID: "conn-1"))
        XCTAssertEqual(r1.url?.absoluteString, CloudASR.defaultVolcURL)
        XCTAssertEqual(r1.value(forHTTPHeaderField: "X-Api-App-Key"), "123456")
        XCTAssertEqual(r1.value(forHTTPHeaderField: "X-Api-Access-Key"), "tok-abc")
        XCTAssertNil(r1.value(forHTTPHeaderField: "X-Api-Key"))
        XCTAssertEqual(r1.value(forHTTPHeaderField: "X-Api-Resource-Id"), "volc.seedasr.sauc.duration")
        XCTAssertEqual(r1.value(forHTTPHeaderField: "X-Api-Connect-Id"), "conn-1")

        let keyAuth = VolcengineASR(
            url: CloudASR.defaultVolcURL,
            appID: "",
            apiKey: "unified-key",
            resourceID: CloudASR.defaultVolcResourceID
        )
        let r2 = try XCTUnwrap(keyAuth.handshakeRequest(connectID: "conn-2"))
        XCTAssertEqual(r2.value(forHTTPHeaderField: "X-Api-Key"), "unified-key")
        XCTAssertNil(r2.value(forHTTPHeaderField: "X-Api-App-Key"))
        XCTAssertNil(r2.value(forHTTPHeaderField: "X-Api-Access-Key"))

        let invalid = VolcengineASR(url: "https://example.com", appID: "", apiKey: "k", resourceID: "r")
        XCTAssertNil(invalid.handshakeRequest())
    }

    func testVolcengineEncodeFullClientAndAudioFrames() throws {
        let full = try VolcengineASR.encodeFullClientRequest(sequence: 1)
        XCTAssertGreaterThan(full.count, 12)
        XCTAssertEqual(full[0], 0x11)
        XCTAssertEqual(full[1], 0x11) // msgType=1, flags=1 (POS_SEQUENCE)
        XCTAssertEqual(full[2], 0x11) // serial=JSON(1), compress=gzip(1)
        XCTAssertEqual(full[3], 0x00)
        // Sequence == 1 (BE)
        XCTAssertEqual(Array(full[4..<8]), [0, 0, 0, 1])
        let payloadLen = Int(UInt32(full[8]) << 24 | UInt32(full[9]) << 16 | UInt32(full[10]) << 8 | UInt32(full[11]))
        XCTAssertEqual(full.count, 12 + payloadLen)
        let unzipped = try CloudASR.gzipDecompress(Data(full[12...]))
        let json = try XCTUnwrap(JSONSerialization.jsonObject(with: unzipped) as? [String: Any])
        let audio = try XCTUnwrap(json["audio"] as? [String: Any])
        XCTAssertEqual(audio["format"] as? String, "pcm")
        XCTAssertEqual(audio["rate"] as? Int, 16_000)

        let pcm = Data(repeating: 0x2A, count: 640)
        let chunk = try VolcengineASR.encodeAudioRequest(pcm, sequence: 2, isLast: false)
        XCTAssertEqual(chunk[1], 0x21) // msgType=2, flags=1
        XCTAssertEqual(chunk[2], 0x01) // serial=none(0), compress=gzip(1)
        XCTAssertEqual(Array(chunk[4..<8]), [0, 0, 0, 2])

        let last = try VolcengineASR.encodeAudioRequest(Data(), sequence: 3, isLast: true)
        XCTAssertEqual(last[1], 0x23) // msgType=2, flags=3 (NEG_WITH_SEQUENCE)
        XCTAssertEqual(last[2], 0x00) // empty tail uncompressed
        let negSeq = Int32(bitPattern: UInt32(last[4]) << 24 | UInt32(last[5]) << 16 | UInt32(last[6]) << 8 | UInt32(last[7]))
        XCTAssertEqual(negSeq, -3)
    }

    func testVolcengineParseServerFrames() throws {
        // 1. Gzipped interim response with definite + open utterances
        let interimJSON = """
            {"code":1000,"result":{"text":"你好世界","utterances":[{"text":"你好","definite":true},{"text":"世界","definite":false}]}}
            """
        let gz = try CloudASR.gzipCompress(Data(interimJSON.utf8))
        var frame = Data([0x11, 0x91, 0x11, 0x00])
        var seq: Int32 = Int32(2).bigEndian
        withUnsafeBytes(of: &seq) { frame.append(contentsOf: $0) }
        var len = UInt32(gz.count).bigEndian
        withUnsafeBytes(of: &len) { frame.append(contentsOf: $0) }
        frame.append(gz)

        let parsed = try VolcengineASR.parseServerFrame(frame)
        guard case .response(let s, let isFinal, let text, let utterances) = parsed else {
            return XCTFail("Expected response")
        }
        XCTAssertEqual(s, 2)
        XCTAssertFalse(isFinal)
        XCTAssertEqual(text, "你好世界")
        XCTAssertEqual(utterances, [.init(text: "你好", definite: true), .init(text: "世界", definite: false)])

        let said = VolcengineASR.buildSaid(text: text, utterances: utterances, isFinal: false)
        XCTAssertEqual(said.phrases, ["你好"])
        XCTAssertEqual(said.open, "世界")

        // 2. Uncompressed final response with negative sequence
        let finalJSON = Data(#"{"result":{"text":"你好世界。"}}"#.utf8)
        var finalFrame = Data([0x11, 0x93, 0x10, 0x00])
        var negSeq: Int32 = Int32(-3).bigEndian
        withUnsafeBytes(of: &negSeq) { finalFrame.append(contentsOf: $0) }
        var finalLen = UInt32(finalJSON.count).bigEndian
        withUnsafeBytes(of: &finalLen) { finalFrame.append(contentsOf: $0) }
        finalFrame.append(finalJSON)

        let parsedFinal = try VolcengineASR.parseServerFrame(finalFrame)
        guard case .response(let fs, let finalFlag, let finalText, _) = parsedFinal else {
            return XCTFail("Expected final response")
        }
        XCTAssertEqual(fs, -3)
        XCTAssertTrue(finalFlag)
        XCTAssertEqual(finalText, "你好世界。")

        // 3. Error frame (msgType 0xF)
        let errBody = Data(#"{"message":"invalid token"}"#.utf8)
        var errFrame = Data([0x11, 0xF0, 0x10, 0x00])
        var errCode = UInt32(45000001).bigEndian
        withUnsafeBytes(of: &errCode) { errFrame.append(contentsOf: $0) }
        var errLen = UInt32(errBody.count).bigEndian
        withUnsafeBytes(of: &errLen) { errFrame.append(contentsOf: $0) }
        errFrame.append(errBody)

        let parsedErr = try VolcengineASR.parseServerFrame(errFrame)
        XCTAssertEqual(parsedErr, .error(code: 45000001, message: "invalid token"))
    }

    func testOpenAIRequestAndTranscribe() async throws {
        let client = openAI(base: "https://api.example.com/v1/", model: "whisper-large-v3-turbo", key: "sk-123")
        let req = try XCTUnwrap(client.request(wav: Data("WAVDATA".utf8), boundary: "B1"))
        XCTAssertEqual(req.url?.absoluteString, "https://api.example.com/v1/audio/transcriptions")
        XCTAssertEqual(req.httpMethod, "POST")
        XCTAssertEqual(req.value(forHTTPHeaderField: "Authorization"), "Bearer sk-123")
        XCTAssertEqual(req.value(forHTTPHeaderField: "Content-Type"), "multipart/form-data; boundary=B1")
        let bodyString = String(decoding: try XCTUnwrap(req.httpBody), as: UTF8.self)
        XCTAssertTrue(bodyString.contains("name=\"model\"\r\n\r\nwhisper-large-v3-turbo"))
        XCTAssertTrue(bodyString.contains("filename=\"audio.wav\""))

        // Stubbed 200 JSON response
        ASRStub.set(.init(status: 200, body: Data(#"{"text":"打开 TerminalView"}"#.utf8)))
        let pcm = Data(repeating: 1, count: OpenAIASR.minPCMBytes)
        let text = try await client.transcribe(pcm16: pcm)
        XCTAssertEqual(text, "打开 TerminalView")

        // Too short audio skips network
        let empty = try await client.transcribe(pcm16: Data(repeating: 1, count: 100))
        XCTAssertEqual(empty, "")

        // Stubbed 401 error response
        ASRStub.set(.init(status: 401, body: Data(#"{"error":{"message":"bad api key"}}"#.utf8)))
        do {
            _ = try await client.transcribe(pcm16: pcm)
            XCTFail("Expected serverError")
        } catch let err as CloudASRError {
            XCTAssertEqual(err, .serverError(code: 401, message: "bad api key"))
        }

        // Verify succeeds on 200 and surfaces serverError on 401
        ASRStub.set(.init(status: 200, body: Data(#"{"text":""}"#.utf8)))
        try await client.verify()
        ASRStub.set(.init(status: 401, body: Data(#"{"error":{"message":"invalid key"}}"#.utf8)))
        do {
            try await client.verify()
            XCTFail("Expected serverError")
        } catch let err as CloudASRError {
            XCTAssertEqual(err, .serverError(code: 401, message: "invalid key"))
        }
    }

    func testListeningRunnerStreamsAndFinishes() async throws {
        let listening = Listening { audio, show in
            var received = 0
            var buf = [Float](repeating: 0, count: 1600)
            while true {
                let over = audio.finished
                let n = buf.withUnsafeMutableBufferPointer { audio.read(into: $0) }
                received += n
                if n > 0 {
                    show.yield(Dictation.Said(phrases: [], open: "partial-\(received)"))
                }
                if over, n == 0 { break }
                if n == 0 { try await Task.sleep(for: .milliseconds(10)) }
            }
            let final = "done-\(received)"
            show.yield(Dictation.Said(phrases: [final], open: ""))
            return final
        }

        listening.add([Float](repeating: 0.1, count: 1600))
        let result = try await listening.finish()
        XCTAssertEqual(result, "done-1600")
    }

    @MainActor func testCloudSettingsRegistersCloudASRKeys() {
        let registered = Set(CloudSettings.keys.map(\.key))
        XCTAssertTrue(registered.contains(CloudASR.volcURLKey))
        XCTAssertTrue(registered.contains(CloudASR.volcAppIDKey))
        XCTAssertTrue(registered.contains(CloudASR.volcResourceIDKey))
        XCTAssertTrue(registered.contains(CloudASR.volcUseNewKeyKey))
        XCTAssertTrue(registered.contains(CloudASR.openAIBaseKey))
        XCTAssertTrue(registered.contains(CloudASR.openAIModelKey))
    }

    func testCloudModelsRequireNoLocalRelease() {
        XCTAssertTrue(Dictation.Model.volcengine.isCloud)
        XCTAssertTrue(Dictation.Model.openAI.isCloud)
        XCTAssertNil(Dictation.Model.volcengine.release)
        XCTAssertNil(Dictation.Model.openAI.release)
        XCTAssertEqual(Dictation.Model.volcengine.size, 0)
        XCTAssertEqual(Dictation.Model.openAI.size, 0)
        XCTAssertFalse(Dictation.present(.volcengine))
        XCTAssertFalse(Dictation.present(.openAI))
    }

    func testConsoleURLsMatchProviders() {
        XCTAssertEqual(CloudASR.consoleURL(for: .volcengine)?.absoluteString, "https://console.volcengine.com/speech/app")
        XCTAssertEqual(CloudASR.consoleURL(for: .openAI)?.absoluteString, "https://platform.openai.com/api-keys")
        XCTAssertEqual(CloudASR.consoleURL(for: .openAI, openAIBase: "https://api.groq.com/openai/v1")?.absoluteString, "https://console.groq.com/keys")
        XCTAssertEqual(CloudASR.consoleURL(for: .openAI, openAIBase: "https://api.siliconflow.cn/v1")?.absoluteString, "https://cloud.siliconflow.cn/account/ak")
        XCTAssertEqual(CloudASR.consoleURL(for: .openAI, openAIBase: "https://dashscope.aliyuncs.com/compatible-mode/v1")?.absoluteString, "https://bailian.console.aliyun.com/?apiKey=1#/api-key")
        XCTAssertNil(CloudASR.consoleURL(for: .senseVoice))
        XCTAssertEqual(Polish.consoleURL().absoluteString, "https://platform.deepseek.com/api_keys")
        XCTAssertEqual(Polish.consoleURL(for: "https://openrouter.ai/api/v1").absoluteString, "https://openrouter.ai/keys")
        XCTAssertEqual(Polish.consoleURL(for: "https://api.openai.com/v1").absoluteString, "https://platform.openai.com/api-keys")
    }
}

private nonisolated final class ASRStub: URLProtocol {
    struct Reply: Sendable {
        var status: Int
        var body: Data
    }

    private static let lock = NSLock()
    private static nonisolated(unsafe) var reply: Reply?

    static func set(_ r: Reply?) {
        lock.withLock { reply = r }
    }

    override class func canInit(with request: URLRequest) -> Bool { true }
    override class func canonicalRequest(for request: URLRequest) -> URLRequest { request }

    override func startLoading() {
        let r = Self.lock.withLock { Self.reply }
        guard let r, let url = request.url else {
            client?.urlProtocol(self, didFailWithError: URLError(.cannotLoadFromNetwork))
            return
        }
        let response = HTTPURLResponse(url: url, statusCode: r.status, httpVersion: nil, headerFields: nil)!
        client?.urlProtocol(self, didReceive: response, cacheStoragePolicy: .notAllowed)
        client?.urlProtocol(self, didLoad: r.body)
        client?.urlProtocolDidFinishLoading(self)
    }

    override func stopLoading() {}
}
