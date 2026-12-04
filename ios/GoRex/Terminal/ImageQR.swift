import CoreImage
import Foundation

/// Classified QR code payload found in a terminal or gallery image
/// (docs/IOS-046-kitty-image-actions.md).
enum DetectedQR: Equatable, Sendable {
    /// A Rex Go tailcat or LAN/URL pairing payload.
    case rexPair(name: String, raw: String)
    /// An HTTP or HTTPS URL.
    case url(URL)
    /// Any other non-empty text payload.
    case text(String)
}

/// Offline QR code detection and classification for images shown in a terminal
/// or its gallery.
enum ImageQR {
    /// Classifies decoded QR strings, preferring a Rex Go pairing code over a
    /// generic URL, and a URL over plain text.
    @MainActor
    static func classify(_ payloads: [String]) -> DetectedQR? {
        var firstURL: URL?
        var firstText: String?
        for raw in payloads {
            let trimmed = raw.trimmingCharacters(in: .whitespacesAndNewlines)
            guard !trimmed.isEmpty else { continue }
            if let config = HostConfig(tailcat: trimmed) {
                return .rexPair(name: config.name, raw: trimmed)
            }
            if let config = HostConfig(pairing: trimmed), config.lanToken != nil {
                return .rexPair(name: config.name, raw: trimmed)
            }
            if firstURL == nil,
               let url = URL(string: trimmed),
               let scheme = url.scheme?.lowercased(),
               (scheme == "http" || scheme == "https"),
               let host = url.host, !host.isEmpty
            {
                firstURL = url
            }
            if firstText == nil {
                firstText = trimmed
            }
        }
        if let firstURL { return .url(firstURL) }
        if let firstText { return .text(firstText) }
        return nil
    }

    /// Reads all QR code strings from a `CGImage`.
    nonisolated static func detect(in cgImage: CGImage) -> [String] {
        detect(in: CIImage(cgImage: cgImage))
    }

    /// Reads all QR code strings from encoded image bytes (such as PNG).
    nonisolated static func detect(in data: Data) -> [String] {
        guard let ci = CIImage(data: data) else { return [] }
        return detect(in: ci)
    }

    /// Reads all QR code strings from a `CIImage`.
    nonisolated static func detect(in image: CIImage) -> [String] {
        let detector = CIDetector(
            ofType: CIDetectorTypeQRCode,
            context: nil,
            options: [CIDetectorAccuracy: CIDetectorAccuracyHigh]
        )
        return (detector?.features(in: image) ?? []).compactMap {
            ($0 as? CIQRCodeFeature)?.messageString
        }
    }

    /// Detects and classifies the most actionable QR code in a `CGImage`.
    @MainActor
    static func scan(_ cgImage: CGImage) -> DetectedQR? {
        classify(detect(in: cgImage))
    }

    /// Detects and classifies the most actionable QR code in image bytes.
    @MainActor
    static func scan(_ data: Data) -> DetectedQR? {
        classify(detect(in: data))
    }
}

/// Converts raw RGBA8888 pixel bytes (as returned by `ghostty_surface_read_image_at`)
/// into a `CGImage`.
nonisolated enum RGBAImage {
    static func makeCGImage(rgba: Data, width: Int, height: Int) -> CGImage? {
        guard width > 0, height > 0 else { return nil }
        let (pixels, overflow1) = width.multipliedReportingOverflow(by: height)
        let (expected, overflow2) = pixels.multipliedReportingOverflow(by: 4)
        guard !overflow1, !overflow2, rgba.count >= expected else { return nil }
        guard let provider = CGDataProvider(data: rgba as CFData) else { return nil }
        let colorSpace = CGColorSpaceCreateDeviceRGB()
        let bitmapInfo = CGBitmapInfo(rawValue: CGImageAlphaInfo.last.rawValue)
        return CGImage(
            width: width,
            height: height,
            bitsPerComponent: 8,
            bitsPerPixel: 32,
            bytesPerRow: width * 4,
            space: colorSpace,
            bitmapInfo: bitmapInfo,
            provider: provider,
            decode: nil,
            shouldInterpolate: false,
            intent: .defaultIntent
        )
    }
}
