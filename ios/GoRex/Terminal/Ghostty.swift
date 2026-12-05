import GhosttyKit
import UIKit

/// The Ghostty app the terminals' surfaces belong to, after rootshell's
/// GhosttyApp. Ghostty calls back from its own threads: a wakeup ticks the
/// app on the main thread, and the actions a surface sends reach its view
/// there.
enum Ghostty {
    /// It starts on its first use, after GoRexApp's init. The downloaded
    /// font is known before, for a terminal that names it.
    static let app: ghostty_app_t? = {
        Maple.shared.register()
        watchBackground()
        guard ghostty_init(0, nil) == 0, let config = config("minimum-contrast = \(TerminalView.minimumContrast)") else { return nil }
        var runtime = ghostty_runtime_config_s(
            userdata: nil,
            supports_selection_clipboard: false,
            wakeup_cb: { _ in Ghostty.wakeup() },
            action_cb: { _, target, action in Ghostty.action(target, action) },
            read_clipboard_cb: { _, _, _, _, _, _ in GHOSTTY_CLIPBOARD_READ_UNAVAILABLE },
            confirm_read_clipboard_cb: { _, _, _, _ in },
            write_clipboard_cb: { view, clipboard, content, count, _ in Ghostty.copy(view, clipboard, content, count) },
            close_surface_cb: { _, _ in })
        // The app keeps the config it starts with.
        return ghostty_app_new(&runtime, config)
    }()

    /// The views by their surfaces, for the actions.
    private static var views: [Int: Weak] = [:]

    private struct Weak { weak var view: TerminalView? }

    static func register(_ view: TerminalView, for surface: ghostty_surface_t) {
        views[Int(bitPattern: surface)] = Weak(view: view)
    }

    static func unregister(_ surface: ghostty_surface_t) {
        views[Int(bitPattern: surface)] = nil
    }

    /// No surface presents a frame while the app is out of the foreground,
    /// which iOS forbids and whose lock-screen snapshot kills for it: the
    /// latch arms at resign-active and at enter-background, and it clears
    /// only when the app is active again. It is born armed: a launch
    /// straight into the background gets neither notification. The gate it
    /// mirrors into is process-wide, synchronous when it closes, and drops
    /// the frames not yet committed (docs/IOS-019-background-gpu.md).
    private(set) static var secureDrawProhibited = true {
        didSet { ghostty_presentation_set_allowed(!secureDrawProhibited) }
    }

    private static var secureGeneration = 0

    private static func watchBackground() {
        ghostty_presentation_set_allowed(false)
        let center = NotificationCenter.default
        center.addObserver(forName: UIApplication.willResignActiveNotification, object: nil, queue: .main) { _ in
            MainActor.assumeIsolated { secure() }
        }
        center.addObserver(forName: UIApplication.didEnterBackgroundNotification, object: nil, queue: .main) { _ in
            MainActor.assumeIsolated { secure(pause: false) }
        }
        center.addObserver(forName: UIApplication.didBecomeActiveNotification, object: nil, queue: .main) { _ in
            MainActor.assumeIsolated { unsecure() }
        }
    }

    /// Arms the latch and pauses every surface before the lock screen's
    /// snapshot: the bounded drain confirms no frame is in the GPU. The
    /// resign hides its reason — lock, a transient sheet and a call all
    /// send the same notification — so a transient resign pauses too. Half
    /// a second on, the state tells it apart: still inactive but neither
    /// locked nor backgrounded means a sheet, where drawing is allowed
    /// and the snapshot is already taken, and the surfaces resume there.
    private static func secure(pause: Bool = true) {
        secureGeneration += 1
        let generation = secureGeneration
        secureDrawProhibited = true
        guard pause else { return }
        for view in views.values.lazy.compactMap(\.view) {
            guard let s = view.surface else { continue }
            ghostty_surface_set_occlusion(s, false)
            _ = ghostty_surface_drain_renderer_to_idle(s, 100_000_000)
        }
        DispatchQueue.main.asyncAfter(deadline: .now() + 0.5) {
            MainActor.assumeIsolated {
                guard secureDrawProhibited, generation == secureGeneration,
                      UIApplication.shared.applicationState == .inactive,
                      UIApplication.shared.isProtectedDataAvailable else { return }
                unsecure()
            }
        }
    }

    /// Opens the gate and puts each surface's occlusion back on its page:
    /// a resign that never became a background gets no willEnterForeground,
    /// so the views' own show() cannot cover it.
    private static func unsecure() {
        secureDrawProhibited = false
        for view in views.values.lazy.compactMap(\.view) {
            guard let s = view.surface else { continue }
            ghostty_surface_set_occlusion(s, view.onPage)
        }
    }

    /// A config of Ghostty's lines over its defaults: a remote terminal's,
    /// whose keys all go to the program and whose pastes are not questioned.
    static func config(_ lines: String) -> ghostty_config_t? {
        let text = """
        keybind = clear
        clipboard-paste-protection = false
        clipboard-read = deny
        confirm-close-surface = false
        macos-option-as-alt = true
        \(lines)
        """
        guard let c = ghostty_config_new() else { return nil }
        let url = FileManager.default.temporaryDirectory.appending(path: "ghostty-\(UUID().uuidString).conf")
        if (try? text.write(to: url, atomically: false, encoding: .utf8)) != nil {
            url.path.withCString { ghostty_config_load_file(c, $0) }
            try? FileManager.default.removeItem(at: url)
        }
        ghostty_config_finalize(c)
        return c
    }

    /// At most one tick waits on the main thread: a tick does all the work
    /// that is ready, so the wakeups that come meanwhile are its own.
    nonisolated private static let ticks = Coalesced()

    nonisolated private static func wakeup() {
        ticks.run {
            MainActor.assumeIsolated { if let app { ghostty_app_tick(app) } }
        }
    }

    /// The actions a view takes: the grid size Ghostty settled on, the
    /// background a program set, a selection that changed, the scrollback
    /// that moved or grew, a link under the mouse or clicked, and what a
    /// program tells the user: a bell, a notification, its progress and a
    /// long command's end.
    nonisolated private static func action(_ target: ghostty_target_s, _ action: ghostty_action_s) -> Bool {
        guard target.tag == GHOSTTY_TARGET_SURFACE, let s = target.target.surface else { return false }
        let key = Int(bitPattern: s)
        switch action.tag {
        case GHOSTTY_ACTION_PTY_RESIZE:
            let r = action.action.pty_resize
            DispatchQueue.main.async {
                MainActor.assumeIsolated {
                    views[key]?.view?.resized(cols: Int(r.cols), rows: Int(r.rows), width: Int(r.width_px), height: Int(r.height_px))
                }
            }
            return true
        case GHOSTTY_ACTION_COLOR_CHANGE where action.action.color_change.kind == GHOSTTY_ACTION_COLOR_KIND_BACKGROUND:
            let c = action.action.color_change
            DispatchQueue.main.async {
                MainActor.assumeIsolated { views[key]?.view?.session.drew(background: VTerminal.RGB(r: c.r, g: c.g, b: c.b)) }
            }
            return true
        case GHOSTTY_ACTION_SELECTION_CHANGED:
            // The view does it once a frame, for all that came (FrameWork).
            DispatchQueue.main.async {
                MainActor.assumeIsolated { views[key]?.view?.owed.owe(.selection) }
            }
            return true
        case GHOSTTY_ACTION_SCROLLBAR:
            DispatchQueue.main.async {
                MainActor.assumeIsolated { views[key]?.view?.owed.owe([.selection, .scroll]) }
            }
            return true
        case GHOSTTY_ACTION_MOUSE_OVER_LINK:
            // Told during the view's own move of the mouse, on the main
            // thread, which reads it right after.
            let l = action.action.mouse_over_link
            guard Thread.isMainThread else { return true }
            let url: String? = if let u = l.url, l.len > 0 {
                String(decoding: UnsafeRawBufferPointer(start: u, count: Int(l.len)), as: UTF8.self)
            } else {
                nil
            }
            MainActor.assumeIsolated { views[key]?.view?.hoveredLinkURL = url }
            return true
        case GHOSTTY_ACTION_OPEN_URL:
            // The URL lives only for the call.
            let o = action.action.open_url
            guard let u = o.url else { return true }
            let text = String(decoding: UnsafeRawBufferPointer(start: u, count: Int(o.len)), as: UTF8.self)
            let matched = o.kind != GHOSTTY_ACTION_OPEN_URL_KIND_OSC8
            DispatchQueue.main.async { MainActor.assumeIsolated { open(text, matched: matched, in: views[key]?.view) } }
            return true
        case GHOSTTY_ACTION_RING_BELL:
            // Only the terminal on the page rings: one kept off it is quiet.
            DispatchQueue.main.async { MainActor.assumeIsolated { if views[key]?.view?.onPage == true { bell() } } }
            return true
        case GHOSTTY_ACTION_DESKTOP_NOTIFICATION:
            let n = action.action.desktop_notification
            let title = n.title.map { String(cString: $0) } ?? "", body = n.body.map { String(cString: $0) } ?? ""
            DispatchQueue.main.async {
                MainActor.assumeIsolated { views[key]?.view.map { notify(title, body, $0.session) } }
            }
            return true
        case GHOSTTY_ACTION_PROGRESS_REPORT:
            let r = action.action.progress_report
            let fraction = r.progress < 0 ? nil : Double(r.progress) / 100
            let p: TerminalSession.Progress? = switch r.state {
            case GHOSTTY_PROGRESS_STATE_REMOVE: nil
            case GHOSTTY_PROGRESS_STATE_INDETERMINATE: .init()
            case GHOSTTY_PROGRESS_STATE_ERROR: .init(fraction: fraction, failed: true)
            default: .init(fraction: fraction)
            }
            DispatchQueue.main.async {
                MainActor.assumeIsolated { views[key]?.view?.session.progress = p }
            }
            return true
        case GHOSTTY_ACTION_COMMAND_FINISHED:
            // Only a long one, told while the user is away.
            let f = action.action.command_finished
            guard f.duration > 10_000_000_000 else { return true }
            let code = Int(f.exit_code)
            DispatchQueue.main.async {
                MainActor.assumeIsolated {
                    guard UIApplication.shared.applicationState != .active, let v = views[key]?.view else { return }
                    notify(String(localized: "Command finished"), code > 0 ? String(localized: "Exit code \(code)") : "", v.session)
                }
            }
            return true
        default:
            return false
        }
    }

    /// What a program copies (OSC 52) goes to the clipboard, only from the
    /// terminal on the page in the app in front. Its text lives only for the
    /// call.
    nonisolated private static func copy(_ view: UnsafeMutableRawPointer?, _ clipboard: ghostty_clipboard_e, _ content: UnsafePointer<ghostty_clipboard_content_s>?, _ count: Int) {
        guard clipboard == GHOSTTY_CLIPBOARD_STANDARD, let view, let content else { return }
        let items = UnsafeBufferPointer(start: content, count: count)
        guard let c = items.first(where: { $0.mime.map { String(cString: $0) } == "text/plain" }) ?? items.first, let d = c.data else { return }
        let text = String(decoding: UnsafeRawBufferPointer(start: d, count: c.len), as: UTF8.self)
        let key = Int(bitPattern: view)
        DispatchQueue.main.async {
            MainActor.assumeIsolated {
                guard UIApplication.shared.applicationState == .active,
                      let v = views.values.lazy.compactMap(\.view).first(where: { Int(bitPattern: Unmanaged.passUnretained($0).toOpaque()) == key }),
                      v.onPage, v.window?.isKeyWindow == true else { return }
                UIPasteboard.general.string = text
            }
        }
    }

    /// Opens a web or mail link, else a web address printed without its
    /// scheme, else a file of the host the view's pane shows (FileLink); a
    /// program's link to another app stays shut.
    private static func open(_ text: String, matched: Bool, in view: TerminalView?) {
        if let url = WebLink.url(text, matched: matched) {
            UIApplication.shared.open(url)
            return
        }
        switch FileLink.target(text, matched: matched) {
        case .web(let url): UIApplication.shared.open(url)
        case .file(let path, let hidden): view?.openFile(path, hidden: hidden)
        case nil: break
        }
    }

    private static func notify(_ title: String, _ body: String, _ s: TerminalSession) {
        Notifier.shared.post(title, body, host: s.host, session: s.session, block: s.block)
    }

    /// A light tap for a bell, at most one each half second.
    private static let haptic = UIImpactFeedbackGenerator(style: .light)
    private static var rang = ContinuousClock.now - .seconds(1)

    private static func bell() {
        guard rang.duration(to: .now) >= .milliseconds(500) else { return }
        rang = .now
        haptic.impactOccurred()
    }
}
