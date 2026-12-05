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
        guard location.y >= inset else { return nil }
        if let hit = readKittyImage(at: location) {
            return kittyContextMenuConfiguration(hit)
        }
        if let raw = linkAt(location), let target = LinkContextTarget.resolve(raw) {
            return linkContextMenuConfiguration(target, at: location)
        }
        return nil
    }

    private func linkContextMenuConfiguration(_ target: LinkContextTarget, at location: CGPoint) -> UIContextMenuConfiguration {
        hideSelection()
        clearGhosttySelection()
        pendingImagePreview = nil
        pendingLinkPreview = (target.displayText, location)
        let sourceRect = CGRect(x: location.x, y: location.y, width: 1, height: 1)
        let tapRow = cell.height > 0 ? Int(((location.y - inset) / cell.height).rounded(.down)) : nil
        return UIContextMenuConfiguration(
            identifier: nil,
            previewProvider: nil,
            actionProvider: { [weak self] _ in
                var children: [UIMenuElement] = []
                switch target {
                case .web(let url):
                    children.append(
                        UIAction(
                            title: String(localized: "Open in Browser"),
                            image: UIImage(systemName: "safari")
                        ) { _ in
                            UIApplication.shared.open(url)
                        }
                    )
                    children.append(
                        UIAction(
                            title: String(localized: "Copy Link"),
                            image: UIImage(systemName: "doc.on.doc")
                        ) { _ in
                            UIPasteboard.general.string = target.copyText
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            Toasts.shared.status(String(localized: "Copied Link"))
                        }
                    )
                    children.append(
                        UIAction(
                            title: String(localized: "Share"),
                            image: UIImage(systemName: "square.and.arrow.up")
                        ) { [weak self] _ in
                            self?.shareLink(url, from: sourceRect)
                        }
                    )
                case .file(let path, let hidden):
                    if self?.session.host.canDownload == true {
                        children.append(
                            UIAction(
                                title: String(localized: "Open"),
                                image: UIImage(systemName: "doc.text")
                            ) { [weak self] _ in
                                guard let self else { return }
                                self.lastTapRow = tapRow
                                self.openFile(path, hidden: hidden)
                            }
                        )
                    }
                    children.append(
                        UIAction(
                            title: String(localized: "Copy Path"),
                            image: UIImage(systemName: "doc.on.doc")
                        ) { _ in
                            UIPasteboard.general.string = target.copyText
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            Toasts.shared.status(String(localized: "Copied Path"))
                        }
                    )
                }
                return UIMenu(title: target.displayText, children: children)
            }
        )
    }

    private func kittyContextMenuConfiguration(_ hit: KittyImageHit) -> UIContextMenuConfiguration {
        hideSelection()
        pendingLinkPreview = nil
        pendingImagePreview = hit
        let image = hit.image
        let cgImage = hit.cgImage
        let sourceRect = hit.rect
        return UIContextMenuConfiguration(
            identifier: nil,
            previewProvider: nil,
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

    func contextMenuInteraction(
        _ interaction: UIContextMenuInteraction,
        previewForHighlightingMenuWithConfiguration configuration: UIContextMenuConfiguration
    ) -> UITargetedPreview? {
        kittyTargetedPreview() ?? linkTargetedPreview()
    }

    func contextMenuInteraction(
        _ interaction: UIContextMenuInteraction,
        previewForDismissingMenuWithConfiguration configuration: UIContextMenuConfiguration
    ) -> UITargetedPreview? {
        kittyTargetedPreview() ?? linkTargetedPreview()
    }

    func contextMenuInteraction(
        _ interaction: UIContextMenuInteraction,
        willEndFor configuration: UIContextMenuConfiguration,
        animator: (any UIContextMenuInteractionAnimating)?
    ) {
        if let animator {
            animator.addCompletion { [weak self] in
                self?.pendingImagePreview = nil
                self?.pendingLinkPreview = nil
            }
        } else {
            pendingImagePreview = nil
            pendingLinkPreview = nil
        }
    }

    private func linkTargetedPreview() -> UITargetedPreview? {
        guard let link = pendingLinkPreview else { return nil }
        let maxW = max(120, min(bounds.width - 32, 320))
        let padX: CGFloat = 12
        let padY: CGFloat = 8
        let label = UILabel()
        label.text = link.text
        label.font = .monospacedSystemFont(ofSize: 13, weight: .medium)
        label.textColor = .label
        label.numberOfLines = 2
        label.lineBreakMode = .byTruncatingMiddle
        let textSize = label.sizeThatFits(CGSize(width: maxW - padX * 2, height: 44))
        let pill = UIView(frame: CGRect(origin: .zero, size: CGSize(
            width: ceil(textSize.width) + padX * 2,
            height: ceil(textSize.height) + padY * 2
        )))
        pill.backgroundColor = .secondarySystemBackground
        pill.layer.cornerRadius = 12
        pill.layer.cornerCurve = .continuous
        label.frame = CGRect(x: padX, y: padY, width: ceil(textSize.width), height: ceil(textSize.height))
        pill.addSubview(label)

        let params = UIPreviewParameters()
        params.backgroundColor = .clear
        params.visiblePath = UIBezierPath(roundedRect: pill.bounds, cornerRadius: 12)
        let target = UIPreviewTarget(container: self, center: link.location)
        return UITargetedPreview(view: pill, parameters: params, target: target)
    }

    private func shareLink(_ url: URL, from rect: CGRect) {
        let vc = UIActivityViewController(activityItems: [url], applicationActivities: nil)
        if let pop = vc.popoverPresentationController {
            pop.sourceView = self
            pop.sourceRect = rect.isEmpty ? CGRect(x: bounds.midX, y: bounds.midY, width: 1, height: 1) : rect
        }
        PairingPresenter.presentViewController(vc)
    }

    private func kittyTargetedPreview() -> UITargetedPreview? {
        guard let hit = pendingImagePreview else { return nil }
        let maxSide: CGFloat = 320
        let size = hit.image.size
        let previewSize: CGSize
        if size.width > 0, size.height > 0 {
            let scale = min(maxSide / size.width, maxSide / size.height, 1)
            previewSize = CGSize(
                width: max(48, round(size.width * scale)),
                height: max(48, round(size.height * scale))
            )
        } else {
            previewSize = CGSize(width: 48, height: 48)
        }

        let iv = UIImageView(image: hit.image)
        iv.contentMode = .scaleAspectFit
        iv.backgroundColor = .clear
        iv.frame = CGRect(origin: .zero, size: previewSize)

        let params = UIPreviewParameters()
        params.backgroundColor = .clear
        // Explicit sharp-corner rect removes the system rounded-corner mask.
        params.visiblePath = UIBezierPath(rect: iv.bounds)

        let center = hit.rect.isEmpty
            ? CGPoint(x: bounds.midX, y: bounds.midY)
            : CGPoint(x: hit.rect.midX, y: hit.rect.midY)
        let target = UIPreviewTarget(container: self, center: center)
        return UITargetedPreview(view: iv, parameters: params, target: target)
    }

    private func shareKittyImage(_ image: UIImage, from rect: CGRect) {
        let items: [Any] = [image.pngData() ?? image]
        let vc = UIActivityViewController(activityItems: items, applicationActivities: nil)
        if let pop = vc.popoverPresentationController {
            pop.sourceView = self
            pop.sourceRect = rect.isEmpty ? CGRect(x: bounds.midX, y: bounds.midY, width: 1, height: 1) : rect
        }
        PairingPresenter.presentViewController(vc)
    }
}
