import QuickLook
import UIKit

/// The files taps open: those downloading, and those shown, each in a
/// folder of its own under the app's temporary folder, which goes as its
/// preview closes. The app empties the folder as it starts, of the files
/// a run left.
enum OpenedFiles {
    static var opening: Set<String> = []

    /// The largest file a tap downloads, as the web client holds one in
    /// memory (web/src/files.ts maxBlobBytes): the download is read whole.
    static let maxBytes = 256 << 20

    nonisolated static let folder = FileManager.default.temporaryDirectory.appending(path: "Opened")

    static func clean() {
        try? FileManager.default.removeItem(at: folder)
    }

    /// Moves the file in off the main thread.
    static func save(_ r: DownloadResult, path: String) async throws -> URL {
        // A cancelled download leaves no file.
        if Task.isCancelled, let file = r.file {
            try? FileManager.default.removeItem(at: file)
            throw CancellationError()
        }
        let folder = folder
        return try await Task.detached { try write(r, path: path, in: folder) }.value
    }

    nonisolated private static func write(_ r: DownloadResult, path: String, in folder: URL) throws -> URL {
        guard let file = r.file else { throw RexError(code: "protocol", message: "the download sent no file") }
        let dir = folder.appending(path: UUID().uuidString)
        let url = dir.appending(path: FileLink.fileName(r.name, path: path))
        do {
            try FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
            try FileManager.default.moveItem(at: file, to: url)
        } catch {
            try? FileManager.default.removeItem(at: dir)
            try? FileManager.default.removeItem(at: file)
            throw error
        }
        return url
    }

    /// Quick Look over one downloaded file.
    final class Preview: QLPreviewController, QLPreviewControllerDataSource, QLPreviewControllerDelegate {
        private let url: URL
        private let closed: () -> Void

        init(_ url: URL, closed: @escaping () -> Void) {
            self.url = url
            self.closed = closed
            super.init(nibName: nil, bundle: nil)
            dataSource = self
            delegate = self
        }

        required init?(coder: NSCoder) { fatalError() }

        func numberOfPreviewItems(in controller: QLPreviewController) -> Int { 1 }

        func previewController(_ controller: QLPreviewController, previewItemAt index: Int) -> any QLPreviewItem {
            url as NSURL
        }

        func previewControllerDidDismiss(_ controller: QLPreviewController) {
            try? FileManager.default.removeItem(at: url.deletingLastPathComponent())
            closed()
        }
    }

    /// What shows while a file downloads: a spinner on glass in the
    /// middle, over a clear veil that takes the touches, and whose tap
    /// beside the spinner cancels.
    final class Veil: UIView {
        private let cancel: () -> Void
        private let pill = UIVisualEffectView(effect: UIGlassEffect(style: .regular))

        init(cancel: @escaping () -> Void) {
            self.cancel = cancel
            super.init(frame: .zero)
            autoresizingMask = [.flexibleWidth, .flexibleHeight]
            let spinner = UIActivityIndicatorView(style: .medium)
            spinner.startAnimating()
            pill.cornerConfiguration = .capsule()
            pill.clipsToBounds = true
            pill.isAccessibilityElement = true
            pill.accessibilityLabel = String(localized: "Opening File")
            pill.contentView.addSubview(spinner)
            addSubview(pill)
            for v in [pill, spinner] as [UIView] { v.translatesAutoresizingMaskIntoConstraints = false }
            NSLayoutConstraint.activate([
                pill.centerXAnchor.constraint(equalTo: centerXAnchor),
                pill.centerYAnchor.constraint(equalTo: centerYAnchor),
                pill.widthAnchor.constraint(equalToConstant: 56),
                pill.heightAnchor.constraint(equalToConstant: 56),
                spinner.centerXAnchor.constraint(equalTo: pill.contentView.centerXAnchor),
                spinner.centerYAnchor.constraint(equalTo: pill.contentView.centerYAnchor),
            ])
            addGestureRecognizer(UITapGestureRecognizer(target: self, action: #selector(tapped)))
        }

        required init?(coder: NSCoder) { fatalError() }

        @objc private func tapped(_ g: UITapGestureRecognizer) {
            guard !pill.frame.contains(g.location(in: self)) else { return }
            removeFromSuperview()
            cancel()
        }
    }
}
