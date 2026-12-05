import Foundation
import QuickLook
import SafariServices
import UIKit

/// What a host's `url.open` perform call opens (docs/IOS-036-url-open.md):
/// a decision that needs no view, so that the tests cover every link a
/// host may send, and a router that does the opening and answers once.
nonisolated enum URLOpen {
    /// What a link opens.
    enum Target: Equatable {
        /// A web page the phone reaches itself.
        case safari(URL)
        /// A message in Mail.
        case mail(URL)
        /// A page on the host's loopback, through the host's relay, in the
        /// in-app browser.
        case browser(URL)
        /// A file on the host, downloaded and shown in Quick Look.
        case quicklook(path: String)
        /// An HTML file on the host, downloaded and shown in the in-app viewer
        /// with relative assets streamed on demand (docs/IOS-028-html-viewer.md).
        case html(path: String)
        /// A Markdown file on the host, downloaded and rendered in the app
        /// (docs/IOS-037-markdown-preview.md).
        case markdown(path: String)
        /// Another scheme's link, which asks before another app opens it.
        case ask(URL, scheme: String)

        /// The `opened` word the answer reports, once the target opened.
        var opened: String {
            switch self {
            case .safari: return "safari"
            case .mail: return "mail"
            case .browser: return "browser"
            case .quicklook: return "quicklook"
            case .html: return "html"
            case .markdown: return "markdown"
            case .ask: return "external"
            }
        }
    }

    /// Why a link does not open, as the answer's error.
    enum Failure: Equatable {
        /// The call named no usable link: empty, too long, or no route.
        case badURL(String)
        /// The link is fine and opening it failed.
        case failed(String)

        var code: String {
            switch self {
            case .badURL: return "bad_url"
            case .failed: return "failed"
            }
        }

        var message: String {
            switch self {
            case .badURL(let message), .failed(let message): return message
            }
        }
    }

    enum Decision: Equatable {
        case open(Target)
        case fail(Failure)
    }

    /// The most bytes of URL a call may carry; a longer one is refused
    /// rather than parsed.
    static let maxBytes = 8192

    /// What to do with a `url.open` call's link: http and https in Safari,
    /// mailto in Mail, a loopback page through the host's relay in the
    /// in-app browser, a file in Quick Look, and any other scheme only
    /// after the person confirms it.
    static func decide(_ raw: String) -> Decision {
        guard raw.utf8.count <= maxBytes else {
            return .fail(.badURL(String(localized: "The link is longer than \(maxBytes) bytes.")))
        }
        guard !raw.isEmpty, let url = URL(string: raw),
              let scheme = url.scheme?.lowercased(), !scheme.isEmpty else {
            return .fail(.badURL(String(localized: "The call names no link.")))
        }
        switch scheme {
        case "http", "https":
            guard let host = url.host, !host.isEmpty else {
                return .fail(.badURL(String(localized: "The link names no host.")))
            }
            return .open(isLoopback(host) ? .browser(url) : .safari(url))
        case "mailto":
            guard !url.absoluteString.dropFirst(scheme.count + 1).isEmpty else {
                return .fail(.badURL(String(localized: "The link names no address.")))
            }
            return .open(.mail(url))
        case "file":
            guard (url.host ?? "").isEmpty || url.host?.lowercased() == "localhost" else {
                return .fail(.badURL(String(localized: "The file link names another machine.")))
            }
            let path = url.path(percentEncoded: false)
            guard !path.isEmpty else {
                return .fail(.badURL(String(localized: "The file link names no path.")))
            }
            if HTMLResourcePath.isHTML(path) {
                return .open(.html(path: path))
            }
            return .open(MarkdownHTML.isMarkdown(path) ? .markdown(path: path) : .quicklook(path: path))
        default:
            return .open(.ask(url, scheme: scheme))
        }
    }

    /// Whether a host is the phone itself, which no browser on the phone
    /// reaches directly.
    static func isLoopback(_ host: String) -> Bool {
        switch host.lowercased() {
        case "localhost", "127.0.0.1", "::1": return true
        default: return false
        }
    }

    /// The port a loopback link needs relayed: the one it names, else its
    /// scheme's.
    static func port(of url: URL) -> Int {
        url.port ?? (url.scheme?.lowercased() == "https" ? 443 : 80)
    }
}

/// A `client_perform_requested` event: an action the host asks this app to
/// do, and the time it waits for the answer.
nonisolated struct ClientPerform: Equatable {
    let callID: String
    let action: String
    /// The link of a `url.open`; nil for another action.
    let url: String?
    /// The text of a `clipboard.write`; nil for another action.
    let text: String?
    /// How long the host waits; zero when it does not say.
    let timeout: TimeInterval

    init(callID: String, action: String, url: String? = nil, text: String? = nil, timeout: TimeInterval = 0) {
        self.callID = callID
        self.action = action
        self.url = url
        self.text = text
        self.timeout = timeout
    }

    /// Reads a perform event's payload, or nil for an event without a call
    /// or an action, which cannot be answered at all.
    static func from(_ payload: [String: Any]) -> ClientPerform? {
        guard let callID = payload["call_id"] as? String, !callID.isEmpty,
              let action = payload["action"] as? String else { return nil }
        let args = payload["args"] as? [String: Any]
        let seconds = (payload["timeout_ms"] as? Int).map { TimeInterval($0) / 1000 } ?? 0
        return ClientPerform(callID: callID, action: action, url: args?["url"] as? String,
                             text: args?["text"] as? String, timeout: seconds)
    }
}

/// What a `client.reply` to a perform call carries: what opened, or why
/// nothing did.
nonisolated enum ClientReply: Equatable {
    case opened(String)
    case copied(bytes: Int)
    case failed(code: String, message: String)

    /// The `result` or `error` the call carries, beside its `call_id`.
    var body: [String: Any] {
        switch self {
        case .opened(let kind): return ["result": ["opened": kind]]
        case .copied(let bytes): return ["result": ["copied": true, "bytes": bytes]]
        case .failed(let code, let message): return ["error": ["code": code, "message": message]]
        }
    }
}

/// The perform calls a host asked and this app answers: exactly one reply
/// for each call, and none once the host ends it. An end for a call the
/// app never had changes nothing.
final class PerformCalls {
    /// Where an answer goes, set once the host exists.
    var send: ((String, ClientReply) -> Void)?
    private var open: Set<String> = []

    /// The calls still waiting for an answer.
    var pending: Int { open.count }

    func begin(_ callID: String) { open.insert(callID) }

    /// The host ended the call: answered elsewhere, timed out or cancelled,
    /// so a late answer is dropped.
    func end(_ callID: String) { open.remove(callID) }

    /// Answers a call, once. A second answer, or one for a call the app does
    /// not have open, is dropped; the first answer is what the host keeps.
    @discardableResult
    func reply(_ callID: String, _ reply: ClientReply) -> Bool {
        guard open.remove(callID) != nil else { return false }
        send?(callID, reply)
        return true
    }
}

/// The device's Remote Control switch, in Settings > General: whether a
/// host may ask this app to open links and files. The sentence an error
/// names is the server's, word for word, so that the person finds the
/// switch whatever screen reads it.
nonisolated enum RemoteControl {
    /// The page of the app's settings that holds the switch.
    static let page = "Settings > General"
    /// What a person sees when the switch is off, as the server writes it.
    static let hint = "Turn on Remote Control in Settings > General on the device."
    /// Localized hint for on-device UI (Settings footer and alert).
    static var localizedHint: String {
        String(localized: "Turn on Remote Control in Settings > General on the device.")
    }
    /// The stored switch; on until the person turns it off.
    static let key = "remoteControl"

    static var isOn: Bool {
        get { UserDefaults.standard.object(forKey: key) as? Bool ?? true }
        set { UserDefaults.standard.set(newValue, forKey: key) }
    }

    /// The message of an error a person reads: one that needs the switch
    /// names where it is, and any other keeps its own words.
    static func message(code: String, message: String) -> String {
        switch code {
        case "remote_control_off": return hint
        default: return message.isEmpty ? String(localized: "The link did not open.") : message
        }
    }
}

/// Does what a decision says: Safari, Mail, the host's loopback relay in an
/// in-app browser, Quick Look over a downloaded file, or a question before
/// another app opens a link. Each path answers its call exactly once.
enum URLOpenRunner {
    @MainActor
    static func run(_ call: ClientPerform, host: Host, replies: PerformCalls) {
        switch call.action {
        case "url.open", "clipboard.write":
            break
        default:
            replies.reply(call.callID, .failed(code: "not_supported",
                message: String(localized: "This app cannot perform \(call.action).")))
            return
        }
        guard RemoteControl.isOn else {
            replies.reply(call.callID, .failed(code: "remote_control_off", message: RemoteControl.hint))
            alert(title: String(localized: "Remote Control Is Off"), message: RemoteControl.localizedHint)
            return
        }
        if call.action == "clipboard.write" {
            switch ClipboardWrite.decide(call.text, isActive: UIApplication.shared.applicationState == .active) {
            case .fail(let failure):
                replies.reply(call.callID, .failed(code: failure.code, message: failure.message))
            case .copy(let text, let bytes):
                UIPasteboard.general.string = text
                Toasts.shared.status(ClipboardWrite.toastMessage(hostName: host.config.name),
                                     symbol: "doc.on.clipboard")
                replies.reply(call.callID, .copied(bytes: bytes))
            }
            return
        }
        switch URLOpen.decide(call.url ?? "") {
        case .fail(let failure):
            replies.reply(call.callID, .failed(code: failure.code, message: failure.message))
        case .open(let target):
            open(target, call: call, host: host, replies: replies)
        }
    }

    @MainActor
    private static func open(_ target: URLOpen.Target, call: ClientPerform, host: Host, replies: PerformCalls) {
        switch target {
        case .safari(let url), .mail(let url):
            Task {
                let opened = await UIApplication.shared.open(url)
                replies.reply(call.callID, opened ? .opened(target.opened) : .failed(
                    code: "failed",
                    message: String(localized: "No app opened \(url.absoluteString).")))
            }
        case .browser(let url):
            Task { await browser(url, call: call, host: host, replies: replies) }
        case .quicklook(let path), .html(let path), .markdown(let path):
            Task { await file(path, opens: target.opened, call: call, host: host, replies: replies) }
        case .ask(let url, let scheme):
            Task { await ask(url, scheme: scheme, call: call, replies: replies) }
        }
    }

    /// Opens a loopback page through the relay PortsView uses, in the
    /// in-app browser, so that the page stays in Rex Go.
    @MainActor
    private static func browser(_ url: URL, call: ClientPerform, host: Host, replies: PerformCalls) async {
        guard let pane = host.performPane else {
            replies.reply(call.callID, .failed(
                code: "failed",
                message: String(localized: "No terminal is open on this host to reach the page.")))
            return
        }
        do {
            let relay = try await host.openPort(session: pane.session, block: pane.block, port: URLOpen.port(of: url))
            guard let top = await topController() else {
                replies.reply(call.callID, .failed(code: "failed",
                    message: String(localized: "No screen is open to show the page.")))
                return
            }
            let browser = SFSafariViewController(url: relay)
            browser.modalPresentationStyle = .fullScreen
            top.present(browser, animated: true)
            replies.reply(call.callID, .opened("browser"))
        } catch {
            failure(error, call: call, replies: replies)
        }
    }

    /// Downloads and shows a sibling file tapped inside a `url.open` Markdown preview.
    @MainActor
    private static func openSiblingFile(_ path: String, pane: (session: String, block: String), host: Host) async {
        guard host.canDownload else { return }
        do {
            let download = try await host.download(path, block: pane.block, session: pane.session,
                                                   maxBytes: OpenedFiles.maxBytes)
            let url = try await OpenedFiles.save(download, path: path)
            guard let top = await topController() else {
                try? FileManager.default.removeItem(at: url.deletingLastPathComponent())
                return
            }
            let loader: HTMLSchemeHandler.Loader = { resourcePath, maxBytes in
                try await host.download(resourcePath, block: pane.block, session: pane.session, maxBytes: maxBytes)
            }
            let next: UIViewController
            if HTMLResourcePath.isHTML(url.lastPathComponent) {
                let viewer = HTMLViewerController(fileURL: url, hostPath: path, loader: loader, closed: {})
                let nav = UINavigationController(rootViewController: viewer)
                nav.modalPresentationStyle = .fullScreen
                next = nav
            } else if MarkdownHTML.isMarkdown(url.lastPathComponent) {
                let viewer = MarkdownPreviewController(
                    fileURL: url,
                    hostPath: path,
                    loader: loader,
                    openSibling: { nextSibling in
                        Task { @MainActor in
                            await openSiblingFile(nextSibling, pane: pane, host: host)
                        }
                    },
                    closed: {}
                )
                let nav = UINavigationController(rootViewController: viewer)
                nav.modalPresentationStyle = .fullScreen
                next = nav
            } else {
                next = OpenedFiles.Preview(url, closed: {})
            }
            showPreview(next, from: top)
        } catch {
            let reason = (error as? RexError).map { FileLink.reason(code: $0.code, message: $0.message) } ?? error.localizedDescription
            alert(title: String(localized: "Can't Open File"), message: reason + "\n" + path)
        }
    }

    /// Downloads a file from the host, as a tapped path does, and shows it:
    /// a Markdown file in the app's viewer, another file in Quick Look.
    @MainActor
    private static func file(_ path: String, opens kind: String, call: ClientPerform,
                             host: Host, replies: PerformCalls) async {
        guard host.canDownload else {
            replies.reply(call.callID, .failed(
                code: "failed",
                message: String(localized: "The host does not allow downloads.")))
            return
        }
        guard let pane = host.performPane else {
            replies.reply(call.callID, .failed(
                code: "failed",
                message: String(localized: "No terminal is open on this host to read the file.")))
            return
        }
        do {
            let download = try await host.download(path, block: pane.block, session: pane.session,
                                                   maxBytes: OpenedFiles.maxBytes)
            let url = try await OpenedFiles.save(download, path: path)
            guard let top = await topController() else {
                try? FileManager.default.removeItem(at: url.deletingLastPathComponent())
                replies.reply(call.callID, .failed(code: "failed",
                    message: String(localized: "No screen is open to show the file.")))
                return
            }
            let loader: HTMLSchemeHandler.Loader = { resourcePath, maxBytes in
                try await host.download(resourcePath, block: pane.block, session: pane.session, maxBytes: maxBytes)
            }
            let next: UIViewController
            if kind == "html" {
                let viewer = HTMLViewerController(fileURL: url, hostPath: path, loader: loader, closed: {})
                let nav = UINavigationController(rootViewController: viewer)
                nav.modalPresentationStyle = .fullScreen
                next = nav
            } else if kind == "markdown" {
                let viewer = MarkdownPreviewController(
                    fileURL: url,
                    hostPath: path,
                    loader: loader,
                    openSibling: { sibling in
                        Task { @MainActor in
                            await openSiblingFile(sibling, pane: pane, host: host)
                        }
                    },
                    closed: {}
                )
                let nav = UINavigationController(rootViewController: viewer)
                nav.modalPresentationStyle = .fullScreen
                next = nav
            } else {
                next = OpenedFiles.Preview(url, closed: {})
            }
            guard replies.reply(call.callID, .opened(kind)) else {
                try? FileManager.default.removeItem(at: url.deletingLastPathComponent())
                return
            }
            showPreview(next, from: top)
        } catch {
            failure(error, call: call, replies: replies)
        }
    }

    /// Replaces the preview that shows, if one does, so that files do not
    /// stack: another file's, or the one a tapped path opened.
    @MainActor
    private static func showPreview(_ next: UIViewController, from top: UIViewController) {
        // A Markdown viewer shows inside a navigation controller, which is
        // what the presenter dismisses.
        var current = top
        while let nav = current.navigationController,
              nav.viewControllers.first === current,
              nav.presentingViewController != nil {
            current = nav
        }
        if isPreview(current), let below = current.presentingViewController {
            below.dismiss(animated: false) { below.present(next, animated: true) }
        } else {
            top.present(next, animated: true)
        }
    }

    /// Whether a controller is one a file opened, and the next file replaces.
    @MainActor
    private static func isPreview(_ controller: UIViewController) -> Bool {
        if controller is QLPreviewController || controller is MarkdownPreviewController || controller is HTMLViewerController { return true }
        if let nav = controller as? UINavigationController,
           nav.viewControllers.first is MarkdownPreviewController || nav.viewControllers.first is HTMLViewerController { return true }
        return false
    }

    /// Asks before another app opens a link of a scheme the app does not
    /// know, and names the scheme.
    @MainActor
    private static func ask(_ url: URL, scheme: String, call: ClientPerform, replies: PerformCalls) async {
        guard let top = await topController() else {
            replies.reply(call.callID, .failed(code: "failed",
                message: String(localized: "No screen is open to ask.")))
            return
        }
        let cancel = String(localized: "The person cancelled.")
        let alert = ObservableAlertController(
            title: String(localized: "Open \(scheme) Link?"),
            message: String(localized: "This link uses the “\(scheme)” scheme. Open it in another app on this device?"),
            preferredStyle: .alert)
        // An alert a sheet's dismissal takes away answers as a cancel.
        alert.onUnexpectedDismiss = { replies.reply(call.callID, .failed(code: "cancelled", message: cancel)) }
        alert.addAction(UIAlertAction(title: String(localized: "Cancel"), style: .cancel) { [weak alert] _ in
            alert?.markHandled()
            replies.reply(call.callID, .failed(code: "cancelled", message: cancel))
        })
        alert.addAction(UIAlertAction(title: String(localized: "Open"), style: .default) { [weak alert] _ in
            alert?.markHandled()
            Task {
                let opened = await UIApplication.shared.open(url)
                replies.reply(call.callID, opened ? .opened("external") : .failed(
                    code: "failed",
                    message: String(localized: "No app opened \(url.absoluteString).")))
            }
        })
        top.present(alert, animated: true)
    }

    /// Answers a link that failed, keeping the host's own error words.
    @MainActor
    private static func failure(_ error: Error, call: ClientPerform, replies: PerformCalls) {
        let rex = error as? RexError
        let code = rex?.code == "remote_control_off" ? "remote_control_off" : "failed"
        replies.reply(call.callID, .failed(
            code: code,
            message: RemoteControl.message(code: rex?.code ?? code, message: rex?.message ?? error.localizedDescription)))
    }

    /// The view controller to show over, waiting while a sheet is in the
    /// middle of a transition.
    @MainActor
    private static func topController() async -> UIViewController? {
        let end = ContinuousClock.now.advanced(by: .seconds(2))
        while ContinuousClock.now < end {
            if let root = TopAlertPresenter.activeWindow()?.rootViewController,
               let top = TopAlertPresenter.topViewController(from: root) { return top }
            try? await Task.sleep(for: .milliseconds(100))
        }
        return nil
    }

    /// Tells the person why a call did not open, when there is no other
    /// screen that says so.
    @MainActor
    private static func alert(title: String, message: String) {
        Task {
            guard let top = await topController() else { return }
            let alert = UIAlertController(title: title, message: message, preferredStyle: .alert)
            alert.addAction(UIAlertAction(title: String(localized: "OK"), style: .default))
            top.present(alert, animated: true)
        }
    }
}
