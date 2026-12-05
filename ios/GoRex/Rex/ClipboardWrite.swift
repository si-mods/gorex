import Foundation

/// What a host's `clipboard.write` perform call writes to the device
/// pasteboard (docs/MOD-026-client-clipboard.md): a pure decision function
/// so tests cover every bound and state without UIKit.
nonisolated enum ClipboardWrite {
    /// The most UTF-8 bytes a call may copy (256 KiB), matching the gateway's
    /// MaxClipboardBytes.
    static let maxBytes = 262_144

    enum Failure: Equatable {
        /// The call had missing, empty, or oversized text.
        case badText(String)
        /// Rex Go is not in the foreground, so iOS would drop the write.
        case appInactive(String)

        var code: String {
            switch self {
            case .badText: return "bad_text"
            case .appInactive: return "app_inactive"
            }
        }

        var message: String {
            switch self {
            case .badText(let message), .appInactive(let message): return message
            }
        }
    }

    enum Decision: Equatable {
        case copy(text: String, bytes: Int)
        case fail(Failure)
    }

    /// Decides whether a `clipboard.write` call may write to `UIPasteboard`.
    static func decide(_ raw: String?, isActive: Bool) -> Decision {
        guard isActive else {
            return .fail(.appInactive("Rex Go is not in the foreground. Open Rex Go on the device and try again."))
        }
        guard let raw, !raw.isEmpty else {
            return .fail(.badText("The call carries no text."))
        }
        let bytes = raw.utf8.count
        guard bytes <= maxBytes else {
            return .fail(.badText("The text is longer than \(maxBytes) bytes."))
        }
        return .copy(text: raw, bytes: bytes)
    }

    /// Short toast text shown after writing the clipboard.
    static func toastMessage(hostName: String?) -> String {
        let trimmed = hostName?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        if !trimmed.isEmpty {
            return String(localized: "Copied from \(trimmed)")
        }
        return String(localized: "Copied to clipboard")
    }
}
