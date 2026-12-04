import GhosttyKit
import UIKit

/// Long-press context menu for Kitty inline images rendered in `TerminalView`
/// (docs/IOS-046-kitty-image-actions.md): direct save to Photos, copy, share,
/// and offline QR code actions including one-tap Rex Go pairing.
extension TerminalView: UIContextMenuInteractionDelegate {
    struct KittyImageHit {
        let image: UIImage
        let cgImage: CGImage
        let rect: CGRect
    }

    /// Fast hit-test used by `gestureRecognizerShouldBegin` so `longPress`
    /// defers to `UIContextMenuInteraction` when touching a Kitty image.
    func hasKittyImage(at point: CGPoint) -> Bool {
        guard let s = surface else { return false }
        var raw = ghostty_image_s()
        guard ghostty_surface_read_image_at(s, point.x, point.y, &raw) else { return false }
        ghostty_surface_free_image(s, &raw)
        return true
    }

    /// Reads the topmost rendered Kitty image under `point` (in view points).
    func readKittyImage(at point: CGPoint) -> KittyImageHit? {
        guard let s = surface else { return nil }
        var raw = ghostty_image_s()
        guard ghostty_surface_read_image_at(s, point.x, point.y, &raw) else { return nil }
        defer { ghostty_surface_free_image(s, &raw) }
        guard let ptr = raw.data, raw.data_len > 0 else { return nil }
        let rgba = Data(bytes: ptr, count: Int(raw.data_len))
        guard let cg = RGBAImage.makeCGImage(rgba: rgba, width: Int(raw.width), height: Int(raw.height)) else {
            return nil
        }
        let rect = CGRect(x: raw.x, y: raw.y, width: raw.width_pt, height: raw.height_pt)
        return KittyImageHit(image: UIImage(cgImage: cg), cgImage: cg, rect: rect)
    }

    func contextMenuInteraction(
        _ interaction: UIContextMenuInteraction,
        configurationForMenuAtLocation location: CGPoint
    ) -> UIContextMenuConfiguration? {
        guard location.y >= inset, let hit = readKittyImage(at: location) else { return nil }
        hideSelection()
        let image = hit.image
        let cgImage = hit.cgImage
        let sourceRect = hit.rect
        return UIContextMenuConfiguration(
            identifier: nil,
            previewProvider: { KittyImagePreviewController(image: image) },
            actionProvider: { [weak self] _ in
                var children: [UIMenuElement] = []

                // Detect QR codes off the main thread so the context menu opens
                // with zero frame drop and inserts QR/pairing actions immediately.
                let qrElement = UIDeferredMenuElement.uncached { completion in
                    Task { @MainActor in
                        let payloads = await Task.detached(priority: .userInitiated) {
                            ImageQR.detect(in: cgImage)
                        }.value
                        guard let detected = ImageQR.classify(payloads) else {
                            completion([])
                            return
                        }
                        var qrActions: [UIAction] = [
                            UIAction(
                                title: PairingPresenter.actionTitle(for: detected),
                                image: UIImage(systemName: PairingPresenter.actionSymbol(for: detected))
                            ) { _ in
                                PairingPresenter.perform(detected)
                            },
                        ]
                        if case .url(let url) = detected {
                            qrActions.append(
                                UIAction(
                                    title: String(localized: "Copy Link"),
                                    image: UIImage(systemName: "doc.on.doc")
                                ) { _ in
                                    UIPasteboard.general.string = url.absoluteString
                                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                    Toasts.shared.status(String(localized: "Copied Link"))
                                }
                            )
                        }
                        completion([UIMenu(options: .displayInline, children: qrActions)])
                    }
                }
                children.append(qrElement)

                children.append(
                    UIAction(
                        title: String(localized: "Save to Photos"),
                        image: UIImage(systemName: "square.and.arrow.down")
                    ) { _ in
                        Task { await PhotoSaver.save(image) }
                    }
                )

                children.append(
                    UIAction(
                        title: String(localized: "Copy Image"),
                        image: UIImage(systemName: "doc.on.doc")
                    ) { _ in
                        UIPasteboard.general.image = image
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        Toasts.shared.status(String(localized: "Copied Image"))
                    }
                )

                children.append(
                    UIAction(
                        title: String(localized: "Share"),
                        image: UIImage(systemName: "square.and.arrow.up")
                    ) { [weak self] _ in
                        self?.shareKittyImage(image, from: sourceRect)
                    }
                )

                return UIMenu(children: children)
            }
        )
    }

    private func shareKittyImage(_ image: UIImage, from rect: CGRect) {
        guard let root = window?.rootViewController,
              let top = TopAlertPresenter.topViewController(from: root) else { return }
        let items: [Any] = [image.pngData() ?? image]
        let vc = UIActivityViewController(activityItems: items, applicationActivities: nil)
        if let pop = vc.popoverPresentationController {
            pop.sourceView = self
            pop.sourceRect = rect.isEmpty ? CGRect(x: bounds.midX, y: bounds.midY, width: 1, height: 1) : rect
        }
        top.present(vc, animated: true)
    }
}

/// Crisp preview controller shown inside the iOS context menu when long-pressing
/// a Kitty image.
private final class KittyImagePreviewController: UIViewController {
    private let image: UIImage

    init(image: UIImage) {
        self.image = image
        super.init(nibName: nil, bundle: nil)
    }

    required init?(coder: NSCoder) { fatalError() }

    override func viewDidLoad() {
        super.viewDidLoad()
        let iv = UIImageView(image: image)
        iv.contentMode = .scaleAspectFit
        iv.frame = view.bounds
        iv.autoresizingMask = [.flexibleWidth, .flexibleHeight]
        view.addSubview(iv)

        let maxSide: CGFloat = 320
        let size = image.size
        if size.width > 0, size.height > 0 {
            let scale = min(maxSide / size.width, maxSide / size.height, 1)
            preferredContentSize = CGSize(
                width: max(120, size.width * scale),
                height: max(120, size.height * scale)
            )
        }
    }
}
