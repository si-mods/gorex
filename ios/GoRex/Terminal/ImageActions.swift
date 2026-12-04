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

    /// Saves an image as PNG to Photos (encoding off the main thread) and shows a toast.
    static func save(_ image: UIImage) async {
        let data = await Task.detached(priority: .userInitiated) {
            image.pngData()
        }.value
        guard let data else {
            Toasts.shared.fail("Can't Save Photo", SaveError.encodeFailed)
            return
        }
        await save(data: data)
    }

    /// Reads image bytes from `url` off the main thread and saves them to Photos.
    static func save(url: URL) async {
        do {
            let data = try await Task.detached(priority: .userInitiated) {
                try Data(contentsOf: url)
            }.value
            await save(data: data)
        } catch {
            Toasts.shared.fail("Can't Save Photo", error)
        }
    }

    /// Saves encoded image bytes (PNG/JPEG/etc.) to Photos and shows a toast.
    static func save(data: Data) async {
        let status = await PHPhotoLibrary.requestAuthorization(for: .addOnly)
        guard status == .authorized || status == .limited else {
            Toasts.shared.fail("Can't Save Photo", SaveError.denied)
            return
        }
        do {
            try await performPhotoLibrarySave(data: data)
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
            Toasts.shared.status(String(localized: "Saved to Photos"))
        } catch {
            Toasts.shared.fail("Can't Save Photo", error)
        }
    }

    /// Runs `PHPhotoLibrary.performChanges` outside `@MainActor` isolation.
    /// `PHPhotoLibrary` invokes its change block on a private background
    /// dispatch queue; a closure formed inside a `@MainActor` function inherits
    /// `@MainActor` isolation under Swift 6 (`SWIFT_DEFAULT_ACTOR_ISOLATION =
    /// MainActor`) and traps in `_swift_task_checkIsolatedSwift`
    /// (`_dispatch_assert_queue_fail`).
    nonisolated static func performPhotoLibrarySave(data: Data) async throws {
        try await performPhotoLibrarySave(
            data: data,
            perform: { block in
                try await PHPhotoLibrary.shared().performChanges(block)
            },
            addResource: { bytes in
                let req = PHAssetCreationRequest.forAsset()
                req.addResource(with: .photo, data: bytes, options: nil)
            }
        )
    }

    nonisolated static func performPhotoLibrarySave(
        data: Data,
        perform: @Sendable (@escaping @Sendable () -> Void) async throws -> Void,
        addResource: @escaping @Sendable (Data) -> Void
    ) async throws {
        try await perform {
            addResource(data)
        }
    }
}

/// Outcome of applying a scanned Rex Go pairing code to `HostStore`.
enum PairingResolution {
    case pair(HostConfig)
    case details(HostConfig)
    case added(HostConfig)
}

/// Launches the Rex Go pairing flow from any screen (terminal or full-screen
/// gallery), sharing `resolve(_:in:)` with `RemoteHostsView`.
@MainActor
enum PairingPresenter {
    /// Parses and applies a Rex Go pairing code to `store`. Returns `nil` when
    /// `code` is not a valid tailcat or LAN/URL pairing code.
    static func resolve(_ code: String, in store: HostStore) -> PairingResolution? {
        if let c = HostConfig(tailcat: code) {
            if let h = c.tailcat.flatMap({ store.host(tailcat: $0.address) }) {
                return .details(h.config)
            }
            return .pair(c)
        }
        guard var c = HostConfig(pairing: code) else { return nil }
        if let h = store.host(at: c.url) {
            if let t = c.lanToken, t != h.config.lanToken {
                var u = h.config
                u.lanToken = t
                store.update(u)
            }
            return .details(h.config)
        }
        c.transport = TailnetEngine.shared.transport(of: c.url)
        store.add(c)
        return .added(c)
    }

    static func pair(code: String) {
        guard let store = HostStore.current, let resolution = resolve(code, in: store) else { return }
        switch resolution {
        case .pair(let c):
            presentSheet(TailcatPairSheet(code: c).environment(store))
        case .details(let c):
            presentSheet(HostForm(config: c).environment(store))
        case .added(let c):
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

    /// Presents a view controller on the topmost available controller, waiting
    /// briefly if a context menu or transition is currently dismissing.
    static func presentViewController(_ vc: UIViewController) {
        Task { @MainActor in
            for _ in 0..<12 {
                if let root = TopAlertPresenter.activeWindow()?.rootViewController,
                   let top = TopAlertPresenter.topViewController(from: root)
                {
                    top.present(vc, animated: true)
                    return
                }
                try? await Task.sleep(for: .milliseconds(50))
            }
        }
    }

    private static func presentSheet<V: View>(_ view: V) {
        let host = UIHostingController(rootView: view)
        host.modalPresentationStyle = .pageSheet
        if let sheet = host.sheetPresentationController {
            sheet.detents = [.medium(), .large()]
            sheet.prefersGrabberVisible = true
        }
        presentViewController(host)
    }
}
