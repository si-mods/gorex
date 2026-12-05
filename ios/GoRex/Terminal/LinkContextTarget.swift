import Foundation

/// Resolves a Ghostty hovered link string into an actionable context-menu target.
nonisolated enum LinkContextTarget: Equatable {
    case web(URL)
    case file(path: String, hidden: Bool)

    static func resolve(_ raw: String) -> LinkContextTarget? {
        if let url = WebLink.url(raw, matched: true) {
            return .web(url)
        }
        switch FileLink.target(raw, matched: true) {
        case .web(let url):
            return .web(url)
        case .file(let path, let hidden):
            return .file(path: path, hidden: hidden)
        case nil:
            return nil
        }
    }

    /// Title shown at the top of the context menu and in the lift preview pill.
    var displayText: String {
        switch self {
        case .web(let url):
            return url.absoluteString
        case .file(let path, _):
            return path
        }
    }

    /// Text placed on the clipboard by Copy Link / Copy Path.
    var copyText: String {
        displayText
    }
}
