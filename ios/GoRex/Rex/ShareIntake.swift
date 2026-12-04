import Foundation
import Observation

/// Coordinates share transfers arriving from GoRexShare via `rexgo://share?id=<UUID>`
/// (docs/IOS-044-share-extension.md).
@Observable final class ShareIntake {
    struct Pending: Identifiable, Equatable {
        let id: UUID
        let manifest: ShareManifest
        var banner: String?
        var target: TerminalTarget?
    }

    static let shared = ShareIntake()

    /// Non-nil when the user needs to pick (or re-pick) a live session in HostListView.
    var picking: Pending?
    /// Non-nil when a transfer is routed to a specific terminal and waiting for TerminalScreen to consume it.
    var delivering: Pending?

    private let store: ShareStore

    init(store: ShareStore = .shared) {
        self.store = store
    }

    /// Handles an incoming `rexgo://share?id=<UUID>` deep link.
    func handle(id: UUID, hostStore: HostStore) {
        guard let manifest = store.read(id: id) else {
            let msg = String(localized: "Shared items are no longer available")
            Toasts.shared.show(Toast(kind: .error, text: msg, seconds: Toast.lifetime(msg)))
            return
        }

        if let t = manifest.target, let host = hostStore.host(t.host) {
            if manifest.hasFiles && host.status == .online && !host.canUpload {
                delivering = nil
                picking = Pending(
                    id: id,
                    manifest: manifest,
                    banner: String(localized: "\(host.config.name) does not support file uploads"),
                    target: nil
                )
                return
            }
            let target = TerminalTarget(host: t.host, session: t.session, block: t.block, title: "", explicit: true)
            picking = nil
            delivering = Pending(id: id, manifest: manifest, banner: nil, target: target)
            Notifier.shared.opening = target
        } else {
            delivering = nil
            let banner: String? = manifest.target != nil
                ? String(localized: "Original host is no longer available — choose another session")
                : nil
            picking = Pending(id: id, manifest: manifest, banner: banner, target: nil)
        }
    }

    /// Routes a pending transfer after the user picks a live session in SharePickerSheet.
    func select(target: TerminalTarget, for pending: Pending) {
        picking = nil
        delivering = Pending(id: pending.id, manifest: pending.manifest, banner: nil, target: target)
        Notifier.shared.opening = target
    }

    /// Returns a transfer to the live session picker without discarding staged files.
    func fallbackToPicker(_ pending: Pending, banner: String) {
        if delivering?.id == pending.id { delivering = nil }
        picking = Pending(id: pending.id, manifest: pending.manifest, banner: banner, target: nil)
    }

    /// Cancels a pending transfer and deletes its staged App Group directory.
    func cancel(_ pending: Pending) {
        if picking?.id == pending.id { picking = nil }
        if delivering?.id == pending.id { delivering = nil }
        store.remove(id: pending.id)
    }

    /// Marks a transfer consumed and cleans up `<App Group>/share/<id>/`.
    func finish(id: UUID) {
        if delivering?.id == id { delivering = nil }
        if picking?.id == id { picking = nil }
        store.remove(id: id)
    }

    /// Foreground fallback: if iOS blocked `UIApplication.open` from the extension,
    /// pick up the oldest unconsumed manifest on next activation.
    func checkUnconsumed(hostStore: HostStore) {
        guard picking == nil, delivering == nil else { return }
        if let id = store.pendingIDs().first {
            handle(id: id, hostStore: hostStore)
        }
    }

    /// Resolves staged file URLs for a manifest.
    func resolvedFiles(for pending: Pending) -> [(url: URL, isImage: Bool)] {
        pending.manifest.items.compactMap { item in
            guard let url = store.resolveFileURL(id: pending.id, relativePath: item.relativePath),
                  FileManager.default.fileExists(atPath: url.path)
            else { return nil }
            return (url, item.kind == .image)
        }
    }
}
