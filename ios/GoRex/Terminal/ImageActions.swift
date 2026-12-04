import Photos
import SwiftUI
import UIKit

/// Saves images losslessly to the system Photos library with toast feedback
/// (docs/IOS-046-kitty-image-actions.md).
@MainActor
enum PhotoSaver {
    private enum SaveError: LocalizedError {
        case denied
        case encodeFailed

        var errorDescription: String? {
            switch self {
            case .denied:
                String(localized: "Allow photo access in Settings to save images.")
            case .encodeFailed:
                String(localized: "Could not encode image.")
            }
        }
    }

    /// Saves an image as PNG to Photos and shows a status or error toast.
    static func save(_ image: UIImage) async {
        guard let data = image.pngData() else {
            Toasts.shared.fail("Can't Save Photo", SaveError.encodeFailed)
            return
        }
        await save(data: data)
    }

    /// Saves encoded image bytes (PNG/JPEG/etc.) to Photos and shows a toast.
    static func save(data: Data) async {
        let status = await PHPhotoLibrary.requestAuthorization(for: .addOnly)
        guard status == .authorized || status == .limited else {
            Toasts.shared.fail("Can't Save Photo", SaveError.denied)
            return
        }
        do {
            try await PHPhotoLibrary.shared().performChanges {
                let req = PHAssetCreationRequest.forAsset()
                req.addResource(with: .photo, data: data, options: nil)
            }
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
            Toasts.shared.status(String(localized: "Saved to Photos"))
        } catch {
            Toasts.shared.fail("Can't Save Photo", error)
        }
    }
}

/// Launches the Rex Go pairing flow from any screen (terminal or full-screen
/// gallery), mirroring `RemoteHostsView.pair(_:)`.
@MainActor
enum PairingPresenter {
    static func pair(code: String) {
        guard let store = HostStore.current else { return }
        if let c = HostConfig(tailcat: code) {
            if let h = c.tailcat.flatMap({ store.host(tailcat: $0.address) }) {
                presentSheet(HostForm(config: h.config).environment(store))
            } else {
                presentSheet(TailcatPairSheet(code: c).environment(store))
            }
            return
        }
        guard var c = HostConfig(pairing: code) else { return }
        if let h = store.host(at: c.url) {
            if let t = c.lanToken, t != h.config.lanToken {
                var u = h.config
                u.lanToken = t
                store.update(u)
            }
            presentSheet(HostForm(config: h.config).environment(store))
        } else {
            c.transport = TailnetEngine.shared.transport(of: c.url)
            store.add(c)
            Toasts.shared.status(String(localized: "Added \(c.name)"))
        }
    }

    /// Executes the primary action for a detected QR code.
    static func perform(_ qr: DetectedQR) {
        switch qr {
        case .rexPair(_, let raw):
            pair(code: raw)
        case .url(let url):
            UIApplication.shared.open(url)
        case .text(let text):
            UIPasteboard.general.string = text
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
            Toasts.shared.status(String(localized: "Copied QR Code"))
        }
    }

    /// Human-readable title for the primary QR action.
    static func actionTitle(for qr: DetectedQR) -> String {
        switch qr {
        case .rexPair(let name, _):
            name.isEmpty ? String(localized: "Pair with Rex Go") : String(localized: "Pair with \(name)")
        case .url(let url):
            if let host = url.host, !host.isEmpty {
                String(localized: "Open \(host)")
            } else {
                String(localized: "Open Link")
            }
        case .text:
            String(localized: "Copy QR Code")
        }
    }

    /// SF Symbol for the primary QR action.
    static func actionSymbol(for qr: DetectedQR) -> String {
        switch qr {
        case .rexPair: "qrcode.viewfinder"
        case .url: "safari"
        case .text: "qrcode"
        }
    }

    private static func presentSheet<V: View>(_ view: V) {
        guard let root = TopAlertPresenter.activeWindow()?.rootViewController,
              let top = TopAlertPresenter.topViewController(from: root) else { return }
        let host = UIHostingController(rootView: view)
        host.modalPresentationStyle = .pageSheet
        if let sheet = host.sheetPresentationController {
            sheet.detents = [.medium(), .large()]
            sheet.prefersGrabberVisible = true
        }
        top.present(host, animated: true)
    }
}
