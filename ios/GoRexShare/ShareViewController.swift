import SwiftUI
import UIKit

/// Entry point for the GoRexShare extension (`com.apple.share-services`).
/// Embeds `ShareSheetView` and hands off completed manifests to Rex Go via
/// `rexgo://share?id=<UUID>` (docs/IOS-044-share-extension.md).
@objc(ShareViewController)
final class ShareViewController: UIViewController {
    override func viewDidLoad() {
        super.viewDidLoad()
        view.backgroundColor = .systemBackground

        let items = (extensionContext?.inputItems as? [NSExtensionItem]) ?? []
        let root = ShareSheetView(
            extensionItems: items,
            onOpenHostApp: { [weak self] url, completion in
                self?.openHostApp(url: url, completion: completion)
            },
            onCancel: { [weak self] in
                self?.extensionContext?.cancelRequest(withError: CocoaError(.userCancelled))
            },
            onComplete: { [weak self] in
                self?.extensionContext?.completeRequest(returningItems: nil)
            }
        )

        let hosting = UIHostingController(rootView: root)
        addChild(hosting)
        hosting.view.translatesAutoresizingMaskIntoConstraints = false
        view.addSubview(hosting.view)
        NSLayoutConstraint.activate([
            hosting.view.topAnchor.constraint(equalTo: view.topAnchor),
            hosting.view.bottomAnchor.constraint(equalTo: view.bottomAnchor),
            hosting.view.leadingAnchor.constraint(equalTo: view.leadingAnchor),
            hosting.view.trailingAnchor.constraint(equalTo: view.trailingAnchor),
        ])
        hosting.didMove(toParent: self)
    }

    /// Walks the responder chain to reach UIApplication and open `rexgo://share?id=...`.
    private func openHostApp(url: URL, completion: @escaping @MainActor @Sendable (Bool) -> Void) {
        var responder: UIResponder? = self
        while let current = responder {
            if let app = current as? UIApplication {
                app.open(url, options: [:], completionHandler: { ok in
                    Task { @MainActor in completion(ok) }
                })
                return
            }
            responder = current.next
        }
        completion(false)
    }
}
