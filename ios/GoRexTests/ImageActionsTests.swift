import CoreImage
import CoreImage.CIFilterBuiltins
import XCTest

nonisolated final class ImageActionsTests: XCTestCase {
    @MainActor func testClassifyTailcatPairingQR() {
        let code = "rexgo://tailcat?a=tcPlaceholderAddr01&n=alice-laptop"
        let detected = ImageQR.classify([code])
        XCTAssertEqual(detected, .rexPair(name: "alice-laptop", raw: code))
    }

    @MainActor func testClassifyLANPairingQRWithToken() {
        let code = "http://alice-laptop.local:7777/#k=0123456789abcdef0123456789abcdef"
        let detected = ImageQR.classify([code])
        if case .rexPair(_, let raw) = detected {
            XCTAssertEqual(raw, code)
        } else {
            XCTFail("Expected .rexPair, got \(String(describing: detected))")
        }
    }

    @MainActor func testClassifyPlainWebsiteURLDoesNotTreatAsPairing() {
        let urlString = "https://example.com"
        let detected = ImageQR.classify([urlString])
        XCTAssertEqual(detected, .url(URL(string: urlString)!))
    }

    @MainActor func testClassifyPrefersRexPairOverURLAndText() {
        let pairCode = "rexgo://tailcat?a=tcPlaceholderAddr02&n=dev-box"
        let detected = ImageQR.classify(["hello", "https://example.com/docs", pairCode])
        XCTAssertEqual(detected, .rexPair(name: "dev-box", raw: pairCode))
    }

    @MainActor func testClassifyPlainText() {
        let detected = ImageQR.classify(["  some-otp-secret  "])
        XCTAssertEqual(detected, .text("some-otp-secret"))
    }

    @MainActor func testDetectQRFromGeneratedImage() throws {
        let payload = "rexgo://tailcat?a=tcPlaceholderAddr03&n=work-pc"
        let cg = try makeQRCodeCGImage(payload)
        let detected = ImageQR.scan(cg)
        XCTAssertEqual(detected, .rexPair(name: "work-pc", raw: payload))
    }

    func testRGBAImageMakeCGImage() {
        // 2x2 RGBA pixels (red, green, blue, white)
        let bytes: [UInt8] = [
            255, 0, 0, 255,
            0, 255, 0, 255,
            0, 0, 255, 255,
            255, 255, 255, 255,
        ]
        let cg = RGBAImage.makeCGImage(rgba: Data(bytes), width: 2, height: 2)
        XCTAssertNotNil(cg)
        XCTAssertEqual(cg?.width, 2)
        XCTAssertEqual(cg?.height, 2)
        XCTAssertNil(RGBAImage.makeCGImage(rgba: Data([1, 2, 3]), width: 2, height: 2))
    }

    @MainActor func testPhotoSaverChangeBlockRunsOnBackgroundQueueWithoutMainActorTrap() async throws {
        final class Capture: @unchecked Sendable {
            let lock = NSLock()
            var received: Data?
            var ranOffMainThread = false
        }

        let payload = Data([0x89, 0x50, 0x4E, 0x47])
        let capture = Capture()

        try await PhotoSaver.performPhotoLibrarySave(
            data: payload,
            perform: { changeBlock in
                await withCheckedContinuation { continuation in
                    DispatchQueue.global(qos: .userInitiated).async {
                        changeBlock()
                        continuation.resume()
                    }
                }
            },
            addResource: { bytes in
                capture.lock.withLock {
                    capture.received = bytes
                    capture.ranOffMainThread = !Thread.isMainThread
                }
            }
        )

        capture.lock.withLock {
            XCTAssertEqual(capture.received, payload)
            XCTAssertTrue(capture.ranOffMainThread)
        }
    }

    private func makeQRCodeCGImage(_ text: String) throws -> CGImage {
        let filter = CIFilter.qrCodeGenerator()
        filter.message = Data(text.utf8)
        filter.correctionLevel = "M"
        let raw = try XCTUnwrap(filter.outputImage)
        // Scale up and add white quiet zone, matching real QR rendering.
        let scaled = raw.transformed(by: CGAffineTransform(scaleX: 10, y: 10))
        let padded = scaled.extent.insetBy(dx: -40, dy: -40)
        let white = CIImage(color: .white).cropped(to: padded)
        let composed = scaled.composited(over: white)
        let ctx = CIContext()
        return try XCTUnwrap(ctx.createCGImage(composed, from: padded))
    }
}
