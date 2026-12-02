import UIKit
import WebKit

/// Shows a downloaded Markdown file as a document, or as its source, over
/// the terminal (docs/IOS-037-markdown-preview.md). The page comes from
/// `MarkdownHTML`: no script runs in it, remote network images are dropped,
/// and relative local images under the file's directory stream on demand
/// from the host through `HTMLSchemeHandler`. The file's folder goes as the
/// viewer closes, as Quick Look's does.
final class MarkdownPreviewController: UIViewController, WKNavigationDelegate {
    private let fileURL: URL
    private let entryPath: String
    private let resolver: HTMLResourcePath
    private let schemeHandler: HTMLSchemeHandler?
    private let openSibling: ((String) -> Void)?
    private let closed: () -> Void
    private var didClose = false
    private var didLoad = false

    private var webView: WKWebView!
    private let sourceView = UITextView()
    private let spinner = UIActivityIndicatorView(style: .large)
    private let mode = UISegmentedControl(items: [String(localized: "Rendered"), String(localized: "Source")])
    private(set) lazy var shareButton: UIBarButtonItem = {
        let item = UIBarButtonItem(image: UIImage(systemName: "square.and.arrow.up"), primaryAction: UIAction { [weak self] _ in
            self?.share()
        })
        item.accessibilityLabel = String(localized: "Share")
        item.hidesSharedBackground = true
        return item
    }()

    init(fileURL: URL,
         hostPath: String,
         loader: HTMLSchemeHandler.Loader? = nil,
         openSibling: ((String) -> Void)? = nil,
         closed: @escaping () -> Void) {
        self.fileURL = fileURL
        let entry = hostPath.isEmpty ? fileURL.lastPathComponent : hostPath
        self.entryPath = entry
        let resolver = HTMLResourcePath(entryPath: entry)
        self.resolver = resolver
        if let loader {
            self.schemeHandler = HTMLSchemeHandler(resolver: resolver, cachedEntryURL: nil, loader: loader)
        } else {
            self.schemeHandler = nil
        }
        self.openSibling = openSibling
        self.closed = closed
        super.init(nibName: nil, bundle: nil)
    }

    required init?(coder: NSCoder) { fatalError() }

    override func viewDidLoad() {
        super.viewDidLoad()
        view.backgroundColor = .systemBackground
        navigationItem.title = fileURL.lastPathComponent
        mode.selectedSegmentIndex = 0
        mode.accessibilityLabel = String(localized: "View")
        mode.addTarget(self, action: #selector(modeChanged), for: .valueChanged)
        let done = UIBarButtonItem(image: UIImage(systemName: "checkmark"), primaryAction: UIAction { [weak self] _ in
            self?.dismiss(animated: true)
        })
        done.accessibilityLabel = String(localized: "Done")
        let modeItem = UIBarButtonItem(customView: mode)
        // iOS 26 draws a glass background behind each bar item. The switch
        // paints its own capsule, and Share and Done read as bare glyphs,
        // so the bar adds no second layer around any of them.
        done.hidesSharedBackground = true
        modeItem.hidesSharedBackground = true
        navigationItem.rightBarButtonItems = [done, shareButton, modeItem]

        let config = WKWebViewConfiguration()
        config.websiteDataStore = .nonPersistent()
        config.defaultWebpagePreferences.allowsContentJavaScript = false
        config.preferences.javaScriptCanOpenWindowsAutomatically = false
        if let schemeHandler {
            config.setURLSchemeHandler(schemeHandler, forURLScheme: HTMLResourcePath.scheme)
        }
        let web = WKWebView(frame: .zero, configuration: config)
        web.backgroundColor = .systemBackground
        web.scrollView.backgroundColor = .systemBackground
        web.navigationDelegate = self
        web.translatesAutoresizingMaskIntoConstraints = false
        view.addSubview(web)
        webView = web

        sourceView.isEditable = false
        sourceView.isSelectable = true
        sourceView.alwaysBounceVertical = true
        sourceView.backgroundColor = .systemBackground
        sourceView.textColor = .label
        sourceView.textContainerInset = UIEdgeInsets(top: 16, left: 12, bottom: 24, right: 12)
        sourceView.isHidden = true
        sourceView.accessibilityLabel = String(localized: "Source")
        let body = UIFont.preferredFont(forTextStyle: .body)
        let mono = body.fontDescriptor.withDesign(.monospaced)
            .map { UIFont(descriptor: $0, size: 0) }
            ?? UIFont.monospacedSystemFont(ofSize: 15, weight: .regular)
        sourceView.font = mono
        sourceView.translatesAutoresizingMaskIntoConstraints = false
        view.addSubview(sourceView)

        spinner.startAnimating()
        spinner.translatesAutoresizingMaskIntoConstraints = false
        view.addSubview(spinner)

        NSLayoutConstraint.activate([
            web.topAnchor.constraint(equalTo: view.safeAreaLayoutGuide.topAnchor),
            web.leadingAnchor.constraint(equalTo: view.leadingAnchor),
            web.trailingAnchor.constraint(equalTo: view.trailingAnchor),
            web.bottomAnchor.constraint(equalTo: view.bottomAnchor),

            sourceView.topAnchor.constraint(equalTo: view.safeAreaLayoutGuide.topAnchor),
            sourceView.leadingAnchor.constraint(equalTo: view.leadingAnchor),
            sourceView.trailingAnchor.constraint(equalTo: view.trailingAnchor),
            sourceView.bottomAnchor.constraint(equalTo: view.bottomAnchor),

            spinner.centerXAnchor.constraint(equalTo: view.centerXAnchor),
            spinner.centerYAnchor.constraint(equalTo: view.centerYAnchor),
        ])

        Task { [weak self] in await self?.load() }
    }

    /// Reads the downloaded file off the main thread, then renders it and
    /// fills the source view with the same text.
    private func load() async {
        let fileURL = self.fileURL
        let text = await Task.detached { () -> String in
            guard let data = try? Data(contentsOf: fileURL) else { return "" }
            return String(data: data, encoding: .utf8)
                ?? String(data: data, encoding: .isoLatin1)
                ?? ""
        }.value
        guard !didClose else { return }
        didLoad = true
        sourceView.text = text
        renderHTML(text)
    }

    private func renderHTML(_ text: String) {
        let html = MarkdownHTML.page(text)
        if let schemeHandler {
            schemeHandler.setEntryOverride(data: Data(html.utf8))
            webView.load(URLRequest(url: resolver.entryURL))
        } else {
            webView.loadHTMLString(html, baseURL: nil)
        }
    }

    @objc private func modeChanged() {
        let source = mode.selectedSegmentIndex == 1
        sourceView.isHidden = !source
        webView.isHidden = source
        if source { sourceView.flashScrollIndicators() }
    }

    func makeShareSheet() -> UIActivityViewController {
        let activity = UIActivityViewController(activityItems: [fileURL], applicationActivities: nil)
        activity.popoverPresentationController?.barButtonItem = shareButton
        return activity
    }

    private func share() {
        present(makeShareSheet(), animated: true)
    }

    override func viewDidDisappear(_ animated: Bool) {
        super.viewDidDisappear(animated)
        if isBeingDismissed || navigationController?.isBeingDismissed == true {
            finish()
        }
    }

    private func finish() {
        guard !didClose else { return }
        didClose = true
        schemeHandler?.cancelAll()
        webView?.stopLoading()
        webView?.navigationDelegate = nil
        try? FileManager.default.removeItem(at: fileURL.deletingLastPathComponent())
        closed()
    }

    // MARK: - WKNavigationDelegate

    func webView(_ webView: WKWebView, didFinish navigation: WKNavigation!) {
        spinner.stopAnimating()
        spinner.isHidden = true
    }

    func webView(_ webView: WKWebView, didFail navigation: WKNavigation!, withError error: any Error) {
        spinner.stopAnimating()
        spinner.isHidden = true
    }

    func webView(_ webView: WKWebView, didFailProvisionalNavigation navigation: WKNavigation!, withError error: any Error) {
        spinner.stopAnimating()
        spinner.isHidden = true
    }

    func webView(_ webView: WKWebView,
                 decidePolicyFor navigationAction: WKNavigationAction,
                 decisionHandler: @escaping @MainActor (WKNavigationActionPolicy) -> Void) {
        // The document's own load, from a string, is no tap on a link.
        guard navigationAction.navigationType != .other, let url = navigationAction.request.url else {
            decisionHandler(.allow)
            return
        }
        switch MarkdownLink.destination(of: url, hostPath: entryPath, localFile: fileURL) {
        case .allow:
            decisionHandler(.allow)
        case .sameFile:
            // The page reloads from the same text: another file never loads.
            decisionHandler(.cancel)
            if didLoad { renderHTML(sourceView.text) }
        case .hostFile(let siblingPath):
            decisionHandler(.cancel)
            if let openSibling {
                dismiss(animated: true) { openSibling(siblingPath) }
            }
        case .safari(let target):
            UIApplication.shared.open(target)
            decisionHandler(.cancel)
        case .ignore:
            decisionHandler(.cancel)
        }
    }
}
