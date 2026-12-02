import GhosttyKit
import UIKit

/// A file a tap opens (docs/WEB-001-open-files.md, The iOS client): a path the
/// terminal printed, or a file:// link, downloaded from the host for this
/// pane's block, so that a relative path resolves against the directory of
/// its program, and shown by Quick Look, whose share button saves it or
/// sends it to another app. After a moment without the file a spinner
/// shows, and a tap beside it cancels; a failure tells why in an alert.
extension TerminalView {
    func openFile(_ path: String, hidden: Bool = false) {
        // On an older host a path is plain text, as before.
        guard session.host.canDownload else { return }
        if hidden {
            ask(path) { [weak self] in self?.openFileCandidates([path], display: path) }
            return
        }
        let tapRow = lastTapRow
        openFileCandidates(primary: path, display: path) { [weak self] in
            guard let self, let tapRow, self.surface != nil else { return [path] }
            let rows: [String] = await withCheckedContinuation { cont in
                self.readViewportRows { lines in cont.resume(returning: lines) }
            }
            return FileLink.fileCandidates(rows: rows, row: tapRow, fragment: path)
        }
    }

    /// Tries an ordered list of wrapped file path candidates against the host
    /// filesystem, opening the first one that exists. When `display` is `nil`
    /// (tap landed on non-file text), any failure falls through to `onMiss`
    /// without alerting so taps on prose keep normal behavior.
    func openFileCandidates(_ candidates: [String], display: String?, onMiss: (() -> Void)? = nil) {
        guard let first = candidates.first, session.host.canDownload else {
            onMiss?()
            return
        }
        openFileCandidates(primary: display ?? first, display: display, onMiss: onMiss) { candidates }
    }

    private func openFileCandidates(
        primary: String,
        display: String?,
        onMiss: (() -> Void)? = nil,
        resolve: @escaping () async -> [String]
    ) {
        let host = session.host, block = session.block, sid = session.session
        // A second tap on the same path while it downloads does nothing.
        let key = [sid, block, primary].joined(separator: "\n")
        guard OpenedFiles.opening.insert(key).inserted else { return }
        let explicit = display != nil
        let download = Task { () -> (URL, String)? in
            let candidates = await resolve()
            var lastError: Error?
            for candidate in candidates {
                try Task.checkCancellation()
                do {
                    let r = try await host.download(candidate, block: block, session: sid, maxBytes: OpenedFiles.maxBytes)
                    let saved = try await OpenedFiles.save(r, path: candidate)
                    return (saved, candidate)
                } catch let error as RexError where error.code == "no_file" || error.code == "not_found"
                    || ((error.code == "is_folder" || error.code == "not_regular") && candidate != display) {
                    lastError = error
                    continue
                } catch {
                    if !explicit { return nil }
                    throw error
                }
            }
            if !explicit { return nil }
            throw lastError ?? RexError(code: "not_found", message: primary)
        }
        let veil = OpenedFiles.Veil {
            download.cancel()
            OpenedFiles.opening.remove(key)
        }
        let waits: Task<Void, any Error>? = explicit ? Task {
            try await Task.sleep(for: .milliseconds(300))
            // The result may have come in the same moment: a veil added
            // after it was taken off would stay.
            guard !Task.isCancelled, let v = shown?.view else { return }
            veil.frame = v.bounds
            v.addSubview(veil)
        } : nil
        Task {
            let result = await download.result
            waits?.cancel()
            veil.removeFromSuperview()
            if !download.isCancelled { OpenedFiles.opening.remove(key) }
            switch result {
            case .success(let (url, _)?) where download.isCancelled:
                try? FileManager.default.removeItem(at: url.deletingLastPathComponent())
            case .success(let (url, openedPath)?):
                preview(url, path: openedPath)
            case .success(nil):
                guard !download.isCancelled else { return }
                onMiss?()
            case .failure(let error):
                guard !download.isCancelled, !(error is CancellationError) else { return }
                let reason = (error as? RexError).map { FileLink.reason(code: $0.code, message: $0.message) } ?? error.localizedDescription
                alert(String(localized: "Can't Open File"), reason + "\n" + (display ?? primary))
            }
        }
    }

    /// Asks before a program's link (OSC 8) downloads a file: the text
    /// tapped need not show the path, so the alert names the file and its
    /// host in full. Cancel gives the keyboard back, if it was up.
    private func ask(_ path: String, open: @escaping () -> Void) {
        let typing = keyboardUp
        let message = String(localized: "The link you tapped names a file on \(session.host.config.name) that its text may not show:")
        let a = UIAlertController(title: String(localized: "Open This File?"), message: message + "\n\n" + path, preferredStyle: .alert)
        a.addAction(UIAlertAction(title: String(localized: "Cancel"), style: .cancel) { [weak self] _ in if typing { self?.becomeFirstResponder() } })
        a.addAction(UIAlertAction(title: String(localized: "Open"), style: .default) { _ in open() })
        present(a)
    }

    /// Shows a downloaded file over the terminal; HTML files open in the
    /// in-app web view (docs/IOS-028-html-viewer.md), and other files in Quick
    /// Look. The keyboard goes while it is up and comes back as it closes, if
    /// it was up.
    private func preview(_ url: URL, path: String) {
        // With no view controller to show it, the file would stay.
        guard shown != nil else {
            try? FileManager.default.removeItem(at: url.deletingLastPathComponent())
            return
        }
        let typing = typingBeforeLink
        resignFirstResponder()
        let restore: () -> Void = { [weak self] in if typing { self?.becomeFirstResponder() } }
        let host = session.host, block = session.block, sid = session.session
        let loader: HTMLSchemeHandler.Loader = { resourcePath, maxBytes in
            try await host.download(resourcePath, block: block, session: sid, maxBytes: maxBytes)
        }
        if HTMLResourcePath.isHTML(url.lastPathComponent) {
            let viewer = HTMLViewerController(fileURL: url, hostPath: path, loader: loader, closed: restore)
            presentFullScreen(viewer)
        } else if MarkdownHTML.isMarkdown(url.lastPathComponent) {
            let viewer = MarkdownPreviewController(
                fileURL: url,
                hostPath: path,
                loader: loader,
                openSibling: { [weak self] sibling in self?.openFileCandidates([sibling], display: sibling) },
                closed: restore
            )
            presentFullScreen(viewer)
        } else {
            present(OpenedFiles.Preview(url, closed: restore))
        }
    }

    /// Shows a file viewer over the terminal in the terminal's appearance,
    /// so that the page's light or dark style matches it.
    private func presentFullScreen(_ root: UIViewController) {
        let nav = UINavigationController(rootViewController: root)
        nav.modalPresentationStyle = .fullScreen
        let activeScheme = ScreenStyle.shared.terminal
            ?? GoRexApp.colorScheme(UserDefaults.standard.string(forKey: "scheme") ?? "dark")
        switch activeScheme {
        case .dark: nav.overrideUserInterfaceStyle = .dark
        case .light: nav.overrideUserInterfaceStyle = .light
        case nil: nav.overrideUserInterfaceStyle = .unspecified
        @unknown default: nav.overrideUserInterfaceStyle = .unspecified
        }
        present(nav)
    }
}
