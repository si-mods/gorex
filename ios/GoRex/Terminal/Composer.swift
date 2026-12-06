import UIKit
import UniformTypeIdentifiers

/// The compose bar (docs/IOS-025-composer.md, docs/IOS-030-composer-centric-bar.md),
/// up while Settings > Terminal's Composer Mode is on: an adaptive glass pill
/// pinned above the keyboard or home indicator. At rest or with a short single
/// line, `+`, the message field, the screen's mic, and Send share one 48 pt row;
/// as soon as the draft wraps or includes a newline, the field reflows in place
/// across the full width above a dedicated `[ +  …  Mic  Send ]` bottom action
/// row (Grok-style), growing smoothly up to `fieldMax` before scrolling.
/// Swiping left on the bar (or choosing `More Keys` in `+`) unfurls a
/// Notes-style pure-glass quick-keys strip across the bottom row, and swiping
/// right or tapping `✕` returns to the message field. Attachments stage in a
/// temporary folder and upload as one batch before pasting the text and sending Return.
final class ComposerBar: UIView, UITextViewDelegate, UIGestureRecognizerDelegate {
    /// A staged attachment: its file in the folder, and its thumbnail for
    /// the strip, nil for a file that is no image.
    private struct Attachment {
        let url: URL
        let thumb: UIImage?
    }

    /// The setting (Settings > Terminal) that pins the bar above the key
    /// bar and moves the mic into it.
    static let modeKey = "composerMode"

    private weak var terminal: TerminalView?
    /// The folder the attachments stage in, emptied as a send goes.
    private let dir: URL
    /// The next attachment's staging folder's number.
    private var staged = 0
    private var attachments: [Attachment] = []
    /// A send is up: blocks concurrent sends while attachments upload or the
    /// 150 ms paste-burst window finishes.
    private var sending = false
    /// Attachments are actively uploading: drives the Send button spinner so
    /// text-only sends don't blink an activity indicator for 150 ms.
    private var uploading = false
    /// The pickers' delegates, held while their picker is up.
    private var filePick: FilePick?
    private var shot: CameraShot?

    let field: UITextView = ComposeTextView()
    /// The placeholder, which names the block the message goes to.
    private let hint = UILabel()
    /// Right-edge fade mask for long placeholders so they fade out cleanly
    /// before the mic/send icons instead of clipping abruptly or overlapping.
    private let hintMask: CAGradientLayer = {
        let g = CAGradientLayer()
        g.colors = [UIColor.black.cgColor, UIColor.black.cgColor, UIColor.clear.cgColor]
        g.startPoint = CGPoint(x: 0, y: 0.5)
        g.endPoint = CGPoint(x: 1, y: 0.5)
        return g
    }()
    private let attach = QuickKeyButton()
    private let send = QuickKeyButton()
    /// Notes-style pure-glass quick-keys bar (IOS-030): sits directly
    /// on the outer Liquid Glass capsule (`backgroundColor = .clear`, no nested
    /// inner fill) with unified `17 pt` monochrome icons and a pinned rightmost
    /// `✕` (`collapseBtn`) so every control meets Apple HIG's 44 × 44 pt minimum.
    private let quickPill = QuickPillView()
    private let keysFadeHost = QuickPillView()
    private let keysScroll = QuickKeysScrollView()
    private let quickKeys = QuickStackView()
    private let arrowKeys = QuickStackView()
    private let collapseBtn = QuickKeyButton()
    private var collapseWidth: NSLayoutConstraint!
    private var keyWidthConstraints: [NSLayoutConstraint] = []
    private let keysFadeMask: CAGradientLayer = {
        let g = CAGradientLayer()
        g.startPoint = CGPoint(x: 0, y: 0.5)
        g.endPoint = CGPoint(x: 1, y: 0.5)
        return g
    }()
    private var lastKeysFade: (w: CGFloat, h: CGFloat, left: Bool, right: Bool)?
    private var lastQuickAvailW: CGFloat = 0
    private var quickKeysExpanded = false
    /// Whether the inline quick-keys second page is active (keyboard input
    /// routes directly to `terminal` instead of `field`).
    var isQuickKeysExpanded: Bool { quickKeysExpanded }
    private var arrowsExpanded = false
    private var pressing: Task<Void, Never>?
    private let tick = UIImpactFeedbackGenerator(style: .light)
    /// Where the screen's mic lands, beside Send.
    let micHolder: UIView = QuickPillView()
    /// Where the screen's single-row voice controls land while dictating,
    /// cross-fading across the bottom 36 pt row inside the compose pill.
    let voiceHolder = UIView()
    private let fieldClip = FieldClipView()
    private let scrollFadeMask: CAGradientLayer = {
        let g = CAGradientLayer()
        g.startPoint = CGPoint(x: 0.5, y: 0)
        g.endPoint = CGPoint(x: 0.5, y: 1)
        return g
    }()
    private var lastScrollFade: (w: CGFloat, h: CGFloat, top: Bool, bottom: Bool)?
    private let rowBox = RowBoxView()
    private var compactConstraints: [NSLayoutConstraint] = []
    private var expandedConstraints: [NSLayoutConstraint] = []
    private var fieldHeight: NSLayoutConstraint!
    private var multiLine = false
    private var lastRowWidth: CGFloat = 0
    private var lastEffectiveMax: CGFloat = 0
    private var voiceActive = false
    /// Press-and-hold anywhere on the compose bar to dictate (push-to-talk):
    /// holding starts voice recording, releasing converts speech to text.
    private lazy var holdVoice = UILongPressGestureRecognizer(target: self, action: #selector(heldForVoice))
    private var holdingVoice = false
    /// Downward drag or flick on the bar dismisses the keyboard first if up,
    /// and closes Composer Mode on the next swipe.
    private lazy var dismissPan = UIPanGestureRecognizer(target: self, action: #selector(draggedDown))
    /// Interactive horizontal pan that slides smoothly between the compose
    /// field and the quick-keys strip (1:1 finger tracking with velocity flick).
    private lazy var quickPan: UIPanGestureRecognizer = {
        let g = UIPanGestureRecognizer(target: self, action: #selector(pannedQuickKeys))
        g.cancelsTouchesInView = false
        g.delegate = self
        return g
    }()
    private var quickPanActive = false
    private var quickPanStartExpanded = false
    private var peekTask: Task<Void, Never>?
    private var peeking = false
    private var isReduceMotion: Bool {
        UIAccessibility.isReduceMotionEnabled || UserDefaults.standard.bool(forKey: "reduceMotion")
    }
    /// Called when the user closes Composer Mode via swipe-down or menu.
    var onClose: (() -> Void)?
    /// Whether an upload or inline dictation is running and closing must wait.
    var isBusy: Bool { sending || voiceActive }
    var onHoldVoiceStart: ((_ stillHolding: @escaping () -> Bool) -> Void)?
    var onHoldVoiceFinish: (() -> Void)?
    var onHoldVoiceCancel: (() -> Void)?
    /// The attachments' thumbnails, over the input row while there are any.
    private let strip = UIScrollView()
    private let thumbs = UIStackView()
    /// Called when the bar's laid-out height changes (multi-line growth or
    /// attachments), so the host can slide the terminal and bottom edge.
    var onHeightChange: ((CGFloat) -> Void)?
    private var lastHeight: CGFloat = 0
    /// Single-line row height and concentric 6 pt padding inside the 24 pt
    /// radius pill (`18 + 6 = 24`), fixing the resting height at 48 pt.
    private static let fieldMin: CGFloat = 36
    private static let vPad: CGFloat = 6
    private static let hPad: CGFloat = 6
    private static let buttonGap: CGFloat = 8
    private static let rowGap: CGFloat = 8
    private static let compactInsets = UIEdgeInsets(top: 7.5, left: 4, bottom: 7.5, right: 4)
    private static let expandedInsets = UIEdgeInsets(top: 8, left: 10, bottom: 6, right: 10)
    /// Attachment strip geometry: 56 × 56 pt continuous-corner cards inset 12 pt
    /// inside the 24 pt glass pill (`vPad 6 + stripTopPad 6 = 12`, concentric
    /// `thumbRadius = 12`), with a 44 × 44 pt remove hit target and 20 × 20 pt
    /// high-contrast corner badge fully inside each thumbnail's bounds.
    private static let thumbSize: CGFloat = 56
    private static let thumbRadius: CGFloat = 12
    private static let removeHitSize: CGFloat = 44
    private static let removeBadgeSize: CGFloat = 20
    private static let removeBadgeInset: CGFloat = 4
    private static let stripTopPad: CGFloat = 6
    private static let stripSidePad: CGFloat = 6
    private static let stripHeight: CGFloat = stripTopPad + thumbSize
    /// Gap between the compose bar and the keyboard or safe area below it.
    static let gap: CGFloat = 6
    /// Resting height of the single-row pill with no attachments (48 pt).
    static let baseHeight: CGFloat = vPad + fieldMin + vPad
    /// Bottom inset reserved so the resting bar never covers the program's own
    /// input row (54 pt).
    static let baseInset: CGFloat = baseHeight + gap
    /// How tall the full-width field grows (~7 lines) before it scrolls instead.
    private static let fieldMax: CGFloat = 160

    init(terminal: TerminalView?) {
        self.terminal = terminal
        dir = FileManager.default.temporaryDirectory.appending(path: "Composer").appending(path: UUID().uuidString)
        super.init(frame: .zero)
        accessibilityIdentifier = "composer"
        accessibilityContainerType = .semanticGroup

        let glass = UIVisualEffectView(effect: UIGlassEffect(style: .regular))
        glass.cornerConfiguration = .uniformCorners(radius: 24)
        glass.clipsToBounds = true
        glass.translatesAutoresizingMaskIntoConstraints = false
        addSubview(glass)
        NSLayoutConstraint.activate([
            glass.leadingAnchor.constraint(equalTo: leadingAnchor),
            glass.trailingAnchor.constraint(equalTo: trailingAnchor),
            glass.topAnchor.constraint(equalTo: topAnchor),
            glass.bottomAnchor.constraint(equalTo: bottomAnchor),
        ])

        var cfg = UIButton.Configuration.filled()
        cfg.image = UIImage(systemName: "plus")
        cfg.preferredSymbolConfigurationForImage = UIImage.SymbolConfiguration(pointSize: 17, weight: .medium)
        cfg.baseBackgroundColor = .tertiarySystemFill
        cfg.baseForegroundColor = .label
        cfg.background.cornerRadius = 18
        attach.configuration = cfg
        attach.accessibilityLabel = String(localized: "Add Attachment")
        rebuildAttachMenu()
        attach.showsMenuAsPrimaryAction = true
        attach.addAction(UIAction { [weak self] _ in
            self?.cancelPeek(restore: true)
            Haptics.tapped()
        }, for: .touchDown)

        field.font = .systemFont(ofSize: 17)
        field.textColor = .label
        field.backgroundColor = .clear
        field.textContainerInset = Self.compactInsets
        field.textContainer.lineFragmentPadding = 0
        field.isScrollEnabled = false
        field.showsVerticalScrollIndicator = false
        field.alwaysBounceVertical = false
        // Keep CLI commands and flags (such as `omp --resume`) literal ASCII
        // instead of converting `--` into an em-dash `—`, curly-quoting, or
        // capitalizing/rewriting command names.
        field.autocorrectionType = .no
        field.autocapitalizationType = .none
        field.spellCheckingType = .no
        field.smartQuotesType = .no
        field.smartDashesType = .no
        field.smartInsertDeleteType = .no
        field.delegate = self
        field.setContentHuggingPriority(.defaultLow, for: .horizontal)
        field.setContentCompressionResistancePriority(.defaultLow, for: .horizontal)
        field.inputAssistantItem.leadingBarButtonGroups = []
        field.inputAssistantItem.trailingBarButtonGroups = []
        field.accessibilityLabel = String(localized: "Message")
        field.accessibilityIdentifier = "composer.message"

        updatePlaceholder()
        hint.font = field.font
        hint.textColor = .placeholderText
        hint.numberOfLines = 1
        hint.lineBreakMode = .byClipping
        hint.setContentCompressionResistancePriority(.defaultLow, for: .horizontal)
        hint.isUserInteractionEnabled = false
        hint.translatesAutoresizingMaskIntoConstraints = false
        field.addSubview(hint)

        micHolder.backgroundColor = .tertiarySystemFill
        micHolder.layer.cornerRadius = 18

        let sendSym = UIImage.SymbolConfiguration(pointSize: 15, weight: .semibold)
        let sendActiveFg = UIColor { $0.userInterfaceStyle == .dark ? .black : .white }
        let sendActiveBg = UIColor { $0.userInterfaceStyle == .dark ? .white : .black }
        let sendIdleFg = UIColor.tertiaryLabel
        var s = UIButton.Configuration.filled()
        s.image = UIImage(systemName: "arrow.up", withConfiguration: sendSym)?
            .withTintColor(sendIdleFg, renderingMode: .alwaysOriginal)
        s.baseBackgroundColor = .tertiarySystemFill
        s.baseForegroundColor = sendIdleFg
        s.background.cornerRadius = 18
        send.configuration = s
        send.configurationUpdateHandler = { [weak self] btn in
            UIView.performWithoutAnimation {
                guard var cfg = btn.configuration else { return }
                let uploading = self?.uploading == true
                cfg.showsActivityIndicator = uploading
                if uploading {
                    cfg.image = nil
                    cfg.baseBackgroundColor = .tertiarySystemFill
                    cfg.baseForegroundColor = .secondaryLabel
                } else if btn.isEnabled {
                    cfg.image = UIImage(systemName: "arrow.up", withConfiguration: sendSym)?
                        .withTintColor(sendActiveFg, renderingMode: .alwaysOriginal)
                    cfg.baseBackgroundColor = sendActiveBg
                    cfg.baseForegroundColor = sendActiveFg
                } else {
                    cfg.image = UIImage(systemName: "arrow.up", withConfiguration: sendSym)?
                        .withTintColor(sendIdleFg, renderingMode: .alwaysOriginal)
                    cfg.baseBackgroundColor = .tertiarySystemFill
                    cfg.baseForegroundColor = sendIdleFg
                }
                btn.configuration = cfg
            }
        }
        send.accessibilityLabel = String(localized: "Send")
        send.isEnabled = false
        send.addAction(UIAction { _ in Haptics.tapped() }, for: .touchDown)
        send.addAction(UIAction { [weak self] _ in self?.sendNow() }, for: .touchUpInside)

        thumbs.axis = .horizontal
        thumbs.spacing = 10
        thumbs.alignment = .center
        thumbs.isLayoutMarginsRelativeArrangement = true
        thumbs.directionalLayoutMargins = NSDirectionalEdgeInsets(
            top: Self.stripTopPad,
            leading: Self.stripSidePad,
            bottom: 0,
            trailing: Self.stripSidePad
        )
        thumbs.translatesAutoresizingMaskIntoConstraints = false
        strip.addSubview(thumbs)
        strip.contentInsetAdjustmentBehavior = .never
        strip.delaysContentTouches = false
        strip.showsHorizontalScrollIndicator = false
        strip.isHidden = true

        // Notes-style pure-glass quick-keys bar (IOS-030): sits directly on the
        // outer Liquid Glass capsule with no nested inner fill, unified 17 pt
        // monochrome icons, customizable key order, and a pinned rightmost `✕`.
        let closeCfg = UIImage.SymbolConfiguration(pointSize: 15, weight: .regular)
        var closeBtnCfg = UIButton.Configuration.filled()
        closeBtnCfg.image = UIImage(systemName: "xmark", withConfiguration: closeCfg)
        closeBtnCfg.baseBackgroundColor = .clear
        closeBtnCfg.baseForegroundColor = .label
        closeBtnCfg.cornerStyle = .capsule
        closeBtnCfg.contentInsets = .zero
        collapseBtn.configuration = closeBtnCfg
        collapseBtn.accessibilityLabel = String(localized: "Hide")
        collapseBtn.accessibilityIdentifier = "composer.keys.collapse"
        collapseBtn.configurationUpdateHandler = { btn in
            UIView.performWithoutAnimation {
                var cfg = btn.configuration ?? closeBtnCfg
                cfg.baseBackgroundColor = btn.isHighlighted ? .tertiarySystemFill : .clear
                btn.configuration = cfg
            }
        }
        collapseBtn.translatesAutoresizingMaskIntoConstraints = false
        collapseBtn.heightAnchor.constraint(equalToConstant: 36).isActive = true
        collapseWidth = collapseBtn.widthAnchor.constraint(equalToConstant: 48)
        collapseWidth.isActive = true
        collapseBtn.addAction(UIAction { [weak self] _ in
            guard let self else { return }
            self.tick.impactOccurred()
            if self.arrowsExpanded {
                self.setArrowsExpanded(false, animated: true)
            } else {
                self.setQuickKeysExpanded(false, animated: true)
            }
        }, for: .touchUpInside)

        quickKeys.axis = .horizontal
        quickKeys.alignment = .center
        quickKeys.spacing = 0
        quickKeys.translatesAutoresizingMaskIntoConstraints = false

        arrowKeys.axis = .horizontal
        arrowKeys.alignment = .center
        arrowKeys.distribution = .fillEqually
        arrowKeys.spacing = 0
        arrowKeys.alpha = 0
        arrowKeys.isHidden = true
        arrowKeys.isUserInteractionEnabled = false
        arrowKeys.translatesAutoresizingMaskIntoConstraints = false
        for dir in [ComposerQuickKey.left, .up, .down, .right] {
            arrowKeys.addArrangedSubview(makeQuickButton(for: dir))
        }

        keysScroll.contentInsetAdjustmentBehavior = .never
        keysScroll.delaysContentTouches = false
        keysScroll.canCancelContentTouches = true
        keysScroll.showsHorizontalScrollIndicator = false
        keysScroll.showsVerticalScrollIndicator = false
        keysScroll.alwaysBounceHorizontal = false
        keysScroll.isScrollEnabled = false
        keysScroll.delegate = self
        keysScroll.translatesAutoresizingMaskIntoConstraints = false
        keysScroll.addSubview(quickKeys)

        keysFadeHost.translatesAutoresizingMaskIntoConstraints = false
        keysFadeHost.addSubview(keysScroll)

        quickPill.backgroundColor = .clear
        quickPill.alpha = 0
        quickPill.isHidden = true
        quickPill.transform = CGAffineTransform(scaleX: 0.96, y: 0.96)
        quickPill.translatesAutoresizingMaskIntoConstraints = false
        quickPill.addSubview(keysFadeHost)
        quickPill.addSubview(arrowKeys)
        quickPill.addSubview(collapseBtn)
        rebuildQuickKeys()

        voiceHolder.alpha = 0
        voiceHolder.isHidden = true
        voiceHolder.translatesAutoresizingMaskIntoConstraints = false

        field.translatesAutoresizingMaskIntoConstraints = false
        fieldClip.addSubview(field)
        rowBox.translatesAutoresizingMaskIntoConstraints = false
        for v in [fieldClip, attach, micHolder, send, quickPill, voiceHolder] {
            v.translatesAutoresizingMaskIntoConstraints = false
            rowBox.addSubview(v)
        }

        let body = QuickStackView(arrangedSubviews: [strip, rowBox])
        body.axis = .vertical
        body.spacing = Self.rowGap
        body.translatesAutoresizingMaskIntoConstraints = false
        glass.contentView.addSubview(body)

        let micDown = PressWatcher(target: self, action: #selector(pressMic))
        micDown.minimumPressDuration = 0
        micDown.cancelsTouchesInView = false
        micHolder.addGestureRecognizer(micDown)

        strip.translatesAutoresizingMaskIntoConstraints = false
        fieldHeight = fieldClip.heightAnchor.constraint(equalToConstant: Self.fieldMin)
        compactConstraints = [
            fieldClip.leadingAnchor.constraint(equalTo: attach.trailingAnchor, constant: Self.buttonGap),
            fieldClip.trailingAnchor.constraint(equalTo: micHolder.leadingAnchor, constant: -Self.buttonGap),
            fieldClip.bottomAnchor.constraint(equalTo: rowBox.bottomAnchor),
        ]
        expandedConstraints = [
            fieldClip.leadingAnchor.constraint(equalTo: rowBox.leadingAnchor),
            fieldClip.trailingAnchor.constraint(equalTo: rowBox.trailingAnchor),
            fieldClip.bottomAnchor.constraint(equalTo: attach.topAnchor, constant: -Self.rowGap),
        ]
        NSLayoutConstraint.activate([
            body.leadingAnchor.constraint(equalTo: glass.contentView.leadingAnchor, constant: Self.hPad),
            body.trailingAnchor.constraint(equalTo: glass.contentView.trailingAnchor, constant: -Self.hPad),
            body.topAnchor.constraint(equalTo: glass.contentView.topAnchor, constant: Self.vPad),
            body.bottomAnchor.constraint(equalTo: glass.contentView.bottomAnchor, constant: -Self.vPad),
            fieldClip.topAnchor.constraint(equalTo: rowBox.topAnchor),
            fieldHeight,
            field.leadingAnchor.constraint(equalTo: fieldClip.leadingAnchor),
            field.trailingAnchor.constraint(equalTo: fieldClip.trailingAnchor),
            field.topAnchor.constraint(equalTo: fieldClip.topAnchor),
            field.bottomAnchor.constraint(equalTo: fieldClip.bottomAnchor),
            attach.leadingAnchor.constraint(equalTo: rowBox.leadingAnchor),
            attach.bottomAnchor.constraint(equalTo: rowBox.bottomAnchor),
            attach.widthAnchor.constraint(equalToConstant: 36),
            attach.heightAnchor.constraint(equalToConstant: 36),
            send.trailingAnchor.constraint(equalTo: rowBox.trailingAnchor),
            send.bottomAnchor.constraint(equalTo: rowBox.bottomAnchor),
            send.widthAnchor.constraint(equalToConstant: 36),
            send.heightAnchor.constraint(equalToConstant: 36),
            micHolder.trailingAnchor.constraint(equalTo: send.leadingAnchor, constant: -Self.buttonGap),
            micHolder.bottomAnchor.constraint(equalTo: rowBox.bottomAnchor),
            micHolder.widthAnchor.constraint(equalToConstant: 36),
            micHolder.heightAnchor.constraint(equalToConstant: 36),
            quickPill.leadingAnchor.constraint(equalTo: rowBox.leadingAnchor),
            quickPill.trailingAnchor.constraint(equalTo: rowBox.trailingAnchor),
            quickPill.bottomAnchor.constraint(equalTo: rowBox.bottomAnchor),
            quickPill.heightAnchor.constraint(equalToConstant: Self.fieldMin),
            collapseBtn.trailingAnchor.constraint(equalTo: quickPill.trailingAnchor, constant: -2),
            collapseBtn.centerYAnchor.constraint(equalTo: quickPill.centerYAnchor),
            keysFadeHost.leadingAnchor.constraint(equalTo: quickPill.leadingAnchor, constant: 2),
            keysFadeHost.trailingAnchor.constraint(equalTo: collapseBtn.leadingAnchor),
            keysFadeHost.topAnchor.constraint(equalTo: quickPill.topAnchor),
            keysFadeHost.bottomAnchor.constraint(equalTo: quickPill.bottomAnchor),
            arrowKeys.leadingAnchor.constraint(equalTo: keysFadeHost.leadingAnchor),
            arrowKeys.trailingAnchor.constraint(equalTo: keysFadeHost.trailingAnchor),
            arrowKeys.topAnchor.constraint(equalTo: keysFadeHost.topAnchor),
            arrowKeys.bottomAnchor.constraint(equalTo: keysFadeHost.bottomAnchor),
            keysScroll.leadingAnchor.constraint(equalTo: keysFadeHost.leadingAnchor),
            keysScroll.trailingAnchor.constraint(equalTo: keysFadeHost.trailingAnchor),
            keysScroll.topAnchor.constraint(equalTo: keysFadeHost.topAnchor),
            keysScroll.bottomAnchor.constraint(equalTo: keysFadeHost.bottomAnchor),
            quickKeys.leadingAnchor.constraint(equalTo: keysScroll.contentLayoutGuide.leadingAnchor),
            quickKeys.trailingAnchor.constraint(equalTo: keysScroll.contentLayoutGuide.trailingAnchor),
            quickKeys.centerYAnchor.constraint(equalTo: keysScroll.frameLayoutGuide.centerYAnchor),
            quickKeys.heightAnchor.constraint(equalTo: keysScroll.frameLayoutGuide.heightAnchor),
            voiceHolder.leadingAnchor.constraint(equalTo: rowBox.leadingAnchor),
            voiceHolder.trailingAnchor.constraint(equalTo: rowBox.trailingAnchor),
            voiceHolder.bottomAnchor.constraint(equalTo: rowBox.bottomAnchor),
            voiceHolder.heightAnchor.constraint(equalToConstant: Self.fieldMin),
            thumbs.leadingAnchor.constraint(equalTo: strip.contentLayoutGuide.leadingAnchor),
            thumbs.trailingAnchor.constraint(equalTo: strip.contentLayoutGuide.trailingAnchor),
            thumbs.topAnchor.constraint(equalTo: strip.contentLayoutGuide.topAnchor),
            thumbs.bottomAnchor.constraint(equalTo: strip.contentLayoutGuide.bottomAnchor),
            thumbs.heightAnchor.constraint(equalTo: strip.frameLayoutGuide.heightAnchor),
            strip.heightAnchor.constraint(equalToConstant: Self.stripHeight),
            hint.leadingAnchor.constraint(equalTo: field.frameLayoutGuide.leadingAnchor, constant: 4),
            hint.centerYAnchor.constraint(equalTo: field.frameLayoutGuide.centerYAnchor),
            hint.trailingAnchor.constraint(equalTo: field.frameLayoutGuide.trailingAnchor, constant: -4),
        ] + compactConstraints)

        accessibilityCustomActions = [
            UIAccessibilityCustomAction(name: String(localized: "Hide Composer")) { [weak self] _ in
                self?.requestClose()
                return true
            },
            UIAccessibilityCustomAction(name: String(localized: "More Keys")) { [weak self] _ in
                guard let self else { return false }
                self.setQuickKeysExpanded(!self.quickKeysExpanded, animated: true)
                return true
            },
        ]

        // The bar's mic dictates into the field, not the terminal.
        bindDictation(to: terminal)

        holdVoice.minimumPressDuration = 0.25
        holdVoice.allowableMovement = .greatestFiniteMagnitude
        holdVoice.delegate = self
        addGestureRecognizer(holdVoice)

        dismissPan.delegate = self
        addGestureRecognizer(dismissPan)
        addGestureRecognizer(quickPan)
        NotificationCenter.default.addObserver(self, selector: #selector(keyboardFrameChanged),
                                               name: UIResponder.keyboardDidChangeFrameNotification, object: nil)
        NotificationCenter.default.addObserver(self, selector: #selector(quickKeysSettingChanged),
                                               name: .composerQuickKeys, object: nil)
    }

    @objc private func keyboardFrameChanged() {
        guard multiLine else { return }
        setNeedsLayout()
    }

    @objc private func quickKeysSettingChanged() {
        rebuildQuickKeys()
    }

    /// Retargets this compose bar to another live terminal (used when ComposerBar
    /// lives outside and below tiled panels on iPad as pane focus or tabs change).
    func attach(to next: TerminalView?) {
        if terminal === next {
            updatePlaceholder()
            return
        }
        let wasOnPrevTerminal = quickKeysExpanded && terminal?.isFirstResponder == true
        if let prev = terminal {
            prev.dictationInsert = nil
            prev.dictationDraft = nil
            prev.dictationReplace = nil
            prev.bar.setComposerMode(false)
            (prev.superview as? TerminalHost)?.detachExternalComposer(self)
        }
        terminal = next
        if let next {
            bindDictation(to: next)
            next.bar.setComposerMode(true)
            (next.superview as? TerminalHost)?.attachExternalComposer(self)
            if wasOnPrevTerminal {
                _ = next.becomeFirstResponder()
            }
        }
        rebuildAttachMenu()
        updatePlaceholder()
    }

    /// Updates the placeholder text to name the currently targeted pane/program.
    func updatePlaceholder() {
        let block = terminal.flatMap { $0.session.host.blocks[$0.session.block] }
        let name = block?.title.flatMap { $0.isEmpty ? nil : $0 } ?? block?.program.flatMap { $0.isEmpty ? nil : $0 }
        let next = name.map { String(format: String(localized: "Message to %@"), $0) } ?? String(localized: "Message")
        if hint.text != next { hint.text = next }
    }

    private func bindDictation(to target: TerminalView?) {
        guard let target else { return }
        target.dictationInsert = { [weak self] text in self?.hear(text) }
        target.dictationDraft = { [weak self] in self?.field.text ?? "" }
        target.dictationReplace = { [weak self] text in self?.replaceDraft(text) }
    }

    private func rebuildAttachMenu() {
        var items: [UIMenuElement] = [
            UIAction(title: String(localized: "Paste"), image: UIImage(systemName: "doc.on.clipboard")) { [weak self] _ in self?.pasteClipboard() },
        ]
        if terminal?.session.host.canUpload == true {
            items.append(UIAction(title: String(localized: "Photo"), image: UIImage(systemName: "photo")) { [weak self] _ in self?.addPhotos() })
            if UIImagePickerController.isSourceTypeAvailable(.camera) {
                items.append(UIAction(title: String(localized: "Camera"), image: UIImage(systemName: "camera")) { [weak self] _ in self?.takePhoto() })
            }
            items.append(UIAction(title: String(localized: "File"), image: UIImage(systemName: "doc")) { [weak self] _ in self?.addFiles() })
        }
        items.append(UIDeferredMenuElement.uncached { [weak self] done in
            var tail: [UIMenuElement] = []
            let keysAction = UIAction(title: String(localized: "More Keys"), image: UIImage(systemName: "command")) { [weak self] _ in
                self?.tick.impactOccurred()
                self?.setQuickKeysExpanded(true, animated: true)
            }
            keysAction.accessibilityIdentifier = "composer.keys.toggle"
            tail.append(keysAction)
            if self?.terminal?.keyboardUp == true {
                tail.append(UIAction(title: String(localized: "Hide Keyboard"), image: UIImage(systemName: "keyboard.chevron.compact.down")) { [weak self] _ in
                    _ = self?.terminal?.resignFirstResponder()
                })
            }
            if UIDevice.current.userInterfaceIdiom != .pad {
                tail.append(UIAction(title: String(localized: "Show Key Bar"), image: UIImage(systemName: "keyboard")) { [weak self] _ in
                    self?.requestClose()
                })
            } else {
                tail.append(UIAction(title: String(localized: "Hide Composer"), image: UIImage(systemName: "xmark.circle")) { [weak self] _ in
                    self?.requestClose()
                })
            }
            done([UIMenu(options: .displayInline, children: tail)])
        })
        attach.menu = UIMenu(children: items)
    }

    required init?(coder: NSCoder) { fatalError() }

    override func didMoveToWindow() {
        super.didMoveToWindow()
        if window == nil {
            cancelPeek(restore: false)
        } else {
            schedulePeekIfNeeded()
        }
    }

    override func layoutSubviews() {
        super.layoutSubviews()
        let w = rowBox.bounds.width
        let effMax = effectiveFieldMax
        let quickW = max(0, quickPill.bounds.width - 4)
        let quickChanged = quickW > 0 && abs(quickW - lastQuickAvailW) > 0.5
        if w > 0, abs(w - lastRowWidth) > 0.5 || (multiLine && abs(effMax - lastEffectiveMax) > 0.5) || quickChanged {
            lastRowWidth = w
            lastEffectiveMax = effMax
            if quickChanged {
                lastQuickAvailW = quickW
                layoutQuickKeys()
            }
            updateFieldLayout(animated: false)
            super.layoutSubviews()
        }
        field.layoutIfNeeded()
        updateScrollFade()
        if keysScroll.isScrollEnabled {
            keysScroll.layoutIfNeeded()
            updateQuickKeysFade()
        }
        if hint.bounds.width > 0, hint.intrinsicContentSize.width > hint.bounds.width {
            let fade = min(24, hint.bounds.width * 0.25) / hint.bounds.width
            CATransaction.begin()
            CATransaction.setDisableActions(true)
            hintMask.frame = hint.bounds
            hintMask.locations = [0, NSNumber(value: Double(1 - fade)), 1]
            CATransaction.commit()
            hint.layer.mask = hintMask
        } else {
            hint.layer.mask = nil
        }
        if bounds.height != lastHeight {
            lastHeight = bounds.height
            onHeightChange?(bounds.height)
        }
    }

    /// Caps the text view height in tight viewports (such as landscape with
    /// the software keyboard up) so the bar never overflows the screen top.
    private var effectiveFieldMax: CGFloat {
        guard let host = superview, host.bounds.height > 0 else { return Self.fieldMax }
        let bottomY = frame.maxY > 0 ? frame.maxY : host.bounds.height - host.safeAreaInsets.bottom
        let available = bottomY - host.safeAreaInsets.top - 56
        let chrome = Self.vPad * 2 + (multiLine ? Self.fieldMin + Self.rowGap : 0) + (attachments.isEmpty ? 0 : Self.stripHeight + Self.rowGap)
        return max(56, min(Self.fieldMax, available - chrome))
    }

    /// Syncs visibility of the bottom action controls and single-row message
    /// field when `More Keys` or inline voice dictation is active. In multi-line
    /// mode, `field` sits above the 36 pt bottom row and stays visible.
    private func syncChromeVisibility(still: Bool = true) {
        let hideActions = quickKeysExpanded || voiceActive
        let hideField = hideActions && !multiLine
        let hiddenScale = still ? CGAffineTransform.identity : CGAffineTransform(scaleX: 0.96, y: 0.96)
        for v in [attach, micHolder, send] {
            v.alpha = hideActions ? 0 : 1
            v.transform = hideActions ? hiddenScale : .identity
            v.isUserInteractionEnabled = !hideActions
        }
        fieldClip.passthrough = hideField
        // Keep alpha > 0 and isUserInteractionEnabled == true on field's ancestor
        // chain so UIKit never auto-resigns field's first responder (which would
        // dismiss an open software keyboard when swiping left into quick keys).
        fieldClip.alpha = hideField ? 0.001 : 1
        fieldClip.transform = hideField ? hiddenScale : .identity
    }

    /// Softens scrolled multi-line edges so lines never slice abruptly against
    /// the top or bottom of `fieldClip` when `field.isScrollEnabled` is active.
    private func updateScrollFade() {
        let w = fieldClip.bounds.width, h = fieldClip.bounds.height
        guard field.isScrollEnabled, w > 0, h > 24 else {
            if fieldClip.layer.mask != nil {
                fieldClip.layer.mask = nil
                lastScrollFade = nil
            }
            return
        }
        let maxY = max(0, field.contentSize.height - field.bounds.height)
        let fadeTop = field.contentOffset.y > 1
        let fadeBottom = field.contentOffset.y < maxY - 1
        guard fadeTop || fadeBottom else {
            fieldClip.layer.mask = nil
            lastScrollFade = nil
            return
        }
        if let prev = lastScrollFade, prev.w == w, prev.h == h, prev.top == fadeTop, prev.bottom == fadeBottom {
            return
        }
        lastScrollFade = (w, h, fadeTop, fadeBottom)
        let tFrac = min(0.18, 12 / h)
        let bFrac = min(0.15, 10 / h)
        let clear = UIColor.clear.cgColor
        let solid = UIColor.black.cgColor
        CATransaction.begin()
        CATransaction.setDisableActions(true)
        scrollFadeMask.frame = fieldClip.bounds
        scrollFadeMask.colors = [fadeTop ? clear : solid, solid, solid, fadeBottom ? clear : solid]
        scrollFadeMask.locations = [0, NSNumber(value: Double(tFrac)), NSNumber(value: Double(1 - bFrac)), 1]
        fieldClip.layer.mask = scrollFadeMask
        CATransaction.commit()
    }

    /// Reflows `field` between the compact 48 pt single-row pill and the
    /// Grok-style full-width two-row card without re-parenting `field` (keeping
    /// keyboard focus, selection, and IME marked text intact), and updates
    /// `fieldHeight` + scroll state explicitly so `isScrollEnabled` never
    /// collapses `intrinsicContentSize`.
    private func updateFieldLayout(animated: Bool) {
        let totalW = rowBox.bounds.width > 0
            ? rowBox.bounds.width
            : max(220, (bounds.width > 0 ? bounds.width : 353) - Self.hPad * 2)
        let compactControlsW = Self.fieldMin * 3 + Self.buttonGap * 3
        let compactInnerW = max(60, totalW - compactControlsW - Self.compactInsets.left - Self.compactInsets.right)
        let text = field.text ?? ""
        let hasMarked = field.markedTextRange != nil

        let wantMulti: Bool
        if text.isEmpty && !hasMarked {
            wantMulti = false
        } else if text.contains("\n") {
            wantMulti = true
        } else {
            let probeW = compactInnerW + field.textContainerInset.left + field.textContainerInset.right
            let compactFitH = field.sizeThatFits(CGSize(width: probeW, height: .greatestFiniteMagnitude)).height
            let pureTextH = compactFitH - field.textContainerInset.top - field.textContainerInset.bottom
            let lineH = (field.font ?? .systemFont(ofSize: 17)).lineHeight
            if !multiLine {
                wantMulti = pureTextH > lineH * 1.45
            } else if hasMarked {
                // Keep layout steady while composing Pinyin/Shuangpin marked text.
                wantMulti = true
            } else {
                wantMulti = pureTextH > lineH * 1.3
            }
        }

        let modeChanged = wantMulti != multiLine
        if modeChanged {
            multiLine = wantMulti
            if wantMulti {
                NSLayoutConstraint.deactivate(compactConstraints)
                NSLayoutConstraint.activate(expandedConstraints)
                field.textContainerInset = Self.expandedInsets
            } else {
                NSLayoutConstraint.deactivate(expandedConstraints)
                NSLayoutConstraint.activate(compactConstraints)
                field.textContainerInset = Self.compactInsets
            }
            syncChromeVisibility(still: true)
        }

        let targetH: CGFloat
        let tall: Bool
        if multiLine {
            let maxH = effectiveFieldMax
            lastEffectiveMax = maxH
            let rawH = ceil(field.sizeThatFits(CGSize(width: totalW, height: .greatestFiniteMagnitude)).height)
            tall = rawH > maxH + 0.5
            targetH = min(max(Self.fieldMin, rawH), maxH)
        } else {
            tall = false
            targetH = Self.fieldMin
        }

        if field.isScrollEnabled != tall {
            field.isScrollEnabled = tall
            field.showsVerticalScrollIndicator = tall
            if !tall {
                field.contentOffset = .zero
            }
            updateScrollFade()
        }

        let heightChanged = abs(fieldHeight.constant - targetH) > 0.5
        if heightChanged {
            fieldHeight.constant = targetH
        }

        if modeChanged, animated, window != nil, !isReduceMotion {
            UIView.animate(withDuration: 0.22, delay: 0, usingSpringWithDamping: 0.92, initialSpringVelocity: 0,
                           options: [.beginFromCurrentState, .allowUserInteraction]) {
                (self.superview ?? self).layoutIfNeeded()
            }
        } else if modeChanged || heightChanged {
            setNeedsLayout()
        }
    }

    /// Scrolls the active caret (including a trailing newline) cleanly into view
    /// once the message field exceeds `effectiveFieldMax`.
    private func scrollCaretToVisible(_ t: UITextView) {
        guard let end = t.selectedTextRange?.end else { return }
        rowBox.layoutIfNeeded()
        t.layoutIfNeeded()
        let caret = t.caretRect(for: end)
        let nsLen = (t.text as NSString).length
        let atEnd = t.selectedRange.location == nsLen && t.selectedRange.length == 0 && t.markedTextRange == nil
        if atEnd, t.text.hasSuffix("\n") || !caret.origin.y.isFinite || caret.isNull || caret.isInfinite {
            let bottomY = max(0, t.contentSize.height - t.bounds.height)
            if abs(t.contentOffset.y - bottomY) > 0.5 {
                t.setContentOffset(CGPoint(x: 0, y: bottomY), animated: false)
            }
            return
        }
        guard caret.origin.x.isFinite, caret.origin.y.isFinite, !caret.isNull, !caret.isInfinite else { return }
        let padded = CGRect(
            x: caret.minX,
            y: max(0, caret.minY - t.textContainerInset.top),
            width: max(1, caret.width),
            height: caret.height + t.textContainerInset.top + t.textContainerInset.bottom
        )
        t.scrollRectToVisible(padded, animated: false)
    }

    /// Where an open lands: the field's keyboard on the compose page.
    func focus() {
        if quickKeysExpanded {
            setQuickKeysExpanded(false, animated: false)
        }
        field.becomeFirstResponder()
    }

    /// Atomically hands keyboard focus between `field` and `terminal` when
    /// switching between the compose page and the quick-keys page so the
    /// software keyboard stays up without flickering. Does not raise the
    /// keyboard when it is currently dismissed.
    private func transferKeyboardFocus(toTerminal: Bool) {
        if toTerminal {
            if field.isFirstResponder {
                _ = terminal?.becomeFirstResponder()
            }
        } else {
            if terminal?.isFirstResponder == true {
                _ = field.becomeFirstResponder()
            }
        }
    }

    /// Cross-fades the bottom row into the inline single-row voice view while
    /// dictating, keeping the resting pill height steady (and keeping any
    /// multi-line draft visible above it).
    func setVoice(active: Bool) {
        guard active != voiceActive else { return }
        voiceActive = active
        if active {
            cancelPeek(restore: false)
        }
        if active, quickPanActive {
            quickPanActive = false
            quickPill.isHidden = true
            quickPill.alpha = 0
            quickPill.transform = .identity
            quickPill.isUserInteractionEnabled = false
        }
        if active, quickKeysExpanded {
            setQuickKeysExpanded(false, animated: false)
        }
        let still = isReduceMotion
        if active {
            voiceHolder.isHidden = false
            voiceHolder.transform = still ? .identity : CGAffineTransform(scaleX: 0.96, y: 0.96)
            let apply = {
                self.syncChromeVisibility(still: still)
                self.voiceHolder.alpha = 1
                self.voiceHolder.transform = .identity
            }
            if still {
                UIView.animate(withDuration: 0.15, animations: apply)
            } else {
                UIView.animate(withDuration: 0.26, delay: 0, usingSpringWithDamping: 0.88, initialSpringVelocity: 0, animations: apply)
            }
        } else {
            let apply = {
                self.syncChromeVisibility(still: still)
                self.voiceHolder.alpha = 0
                self.voiceHolder.transform = still ? .identity : CGAffineTransform(scaleX: 0.96, y: 0.96)
            }
            let done: (Bool) -> Void = { _ in
                if !self.voiceActive { self.voiceHolder.isHidden = true }
            }
            if still {
                UIView.animate(withDuration: 0.15, animations: apply, completion: done)
            } else {
                UIView.animate(withDuration: 0.22, delay: 0, usingSpringWithDamping: 0.9, initialSpringVelocity: 0, animations: apply, completion: done)
            }
        }
    }

    @objc private func pressMic(_ g: UILongPressGestureRecognizer) {
        guard g.state == .began else { return }
        Haptics.tapped()
    }

    @discardableResult
    private func requestClose() -> Bool {
        guard !sending, !voiceActive else { return false }
        Haptics.tapped()
        onClose?()
        return true
    }

    @objc private func draggedDown(_ g: UIPanGestureRecognizer) {
        switch g.state {
        case .began, .changed:
            cancelPeek(restore: true)
            if holdingVoice {
                holdVoice.isEnabled = false
                holdVoice.isEnabled = true
            }
            let dy = max(0, g.translation(in: self).y)
            transform = CGAffineTransform(translationX: 0, y: dy * 0.5)
        case .ended:
            let dy = g.translation(in: self).y
            let vy = g.velocity(in: self).y
            if dy > 28 || vy > 300 {
                // Two-stage downward swipe (IOS-030): dismiss the software
                // keyboard first if up (whether owned by `field` or `terminal`),
                // then a second swipe exits Composer Mode.
                if terminal?.keyboardUp == true || field.isFirstResponder {
                    Haptics.tapped()
                    if let terminal {
                        _ = terminal.resignFirstResponder()
                    } else {
                        field.resignFirstResponder()
                    }
                    UIView.animate(withDuration: 0.2, delay: 0, usingSpringWithDamping: 0.85, initialSpringVelocity: 0) {
                        self.transform = .identity
                    }
                } else if !requestClose() {
                    UIView.animate(withDuration: 0.2, delay: 0, usingSpringWithDamping: 0.85, initialSpringVelocity: 0) {
                        self.transform = .identity
                    }
                }
            } else {
                UIView.animate(withDuration: 0.2, delay: 0, usingSpringWithDamping: 0.85, initialSpringVelocity: 0) {
                    self.transform = .identity
                }
            }
        case .cancelled, .failed:
            UIView.animate(withDuration: 0.2) { self.transform = .identity }
        default:
            break
        }
    }

    /// Splits the quick-keys strip in place into four tap/hold arrow buttons,
    /// or folds back to the configured quick keys.
    private func setArrowsExpanded(_ expanded: Bool, animated: Bool) {
        guard expanded != arrowsExpanded else { return }
        arrowsExpanded = expanded
        if !expanded {
            pressing?.cancel()
            terminal?.release()
        }
        let apply = {
            if expanded {
                self.keysFadeHost.alpha = 0
                self.keysFadeHost.transform = CGAffineTransform(scaleX: 0.92, y: 0.92)
                self.arrowKeys.alpha = 1
                self.arrowKeys.transform = .identity
            } else {
                self.keysFadeHost.alpha = 1
                self.keysFadeHost.transform = .identity
                self.arrowKeys.alpha = 0
                self.arrowKeys.transform = CGAffineTransform(scaleX: 0.86, y: 0.92)
            }
        }
        let finish: (Bool) -> Void = { _ in
            self.keysFadeHost.isHidden = self.arrowsExpanded
            self.arrowKeys.isHidden = !self.arrowsExpanded
            if !self.arrowsExpanded {
                self.keysFadeHost.transform = .identity
                self.arrowKeys.transform = .identity
            }
        }
        if expanded {
            arrowKeys.isHidden = false
            arrowKeys.alpha = 0
            arrowKeys.transform = CGAffineTransform(scaleX: 0.86, y: 0.92)
            keysFadeHost.isUserInteractionEnabled = false
            arrowKeys.isUserInteractionEnabled = true
        } else {
            keysFadeHost.isHidden = false
            keysFadeHost.isUserInteractionEnabled = true
            arrowKeys.isUserInteractionEnabled = false
        }
        if animated && !isReduceMotion {
            UIView.animate(
                withDuration: 0.24,
                delay: 0,
                usingSpringWithDamping: 0.85,
                initialSpringVelocity: 0,
                options: [.allowUserInteraction, .beginFromCurrentState],
                animations: apply,
                completion: finish
            )
        } else {
            apply()
            finish(true)
        }
    }

    /// Rebuilds the Notes-style quick-keys buttons from `UserDefaults` so
    /// customizing icons or order in Settings updates open terminals live.
    private func rebuildQuickKeys() {
        pressing?.cancel()
        setArrowsExpanded(false, animated: false)
        keyWidthConstraints = []
        for sub in quickKeys.arrangedSubviews {
            quickKeys.removeArrangedSubview(sub)
            sub.removeFromSuperview()
        }
        for key in ComposerQuickKey.current() {
            let btn = makeQuickButton(for: key)
            let w = btn.widthAnchor.constraint(equalToConstant: 48)
            w.isActive = true
            keyWidthConstraints.append(w)
            quickKeys.addArrangedSubview(btn)
        }
        lastQuickAvailW = 0
        layoutQuickKeys()
        setNeedsLayout()
    }

    private func makeQuickButton(for key: ComposerQuickKey) -> UIButton {
        var c = UIButton.Configuration.filled()
        c.image = key.icon(pointSize: 17, weight: .regular)
        c.baseBackgroundColor = .clear
        c.baseForegroundColor = .label
        c.cornerStyle = .capsule
        c.contentInsets = .zero
        let b = QuickKeyButton(configuration: c)
        b.accessibilityLabel = String(localized: key.barLabel)
        b.accessibilityIdentifier = key.accessibilityID
        b.configurationUpdateHandler = { btn in
            UIView.performWithoutAnimation {
                var cfg = btn.configuration ?? c
                cfg.baseBackgroundColor = btn.isHighlighted ? .tertiarySystemFill : .clear
                btn.configuration = cfg
            }
        }
        b.translatesAutoresizingMaskIntoConstraints = false
        b.heightAnchor.constraint(equalToConstant: 36).isActive = true

        func attachRepeat(_ name: String) {
            b.addAction(UIAction { [weak self] _ in
                guard let self else { return }
                self.pressing?.cancel()
                self.pressing = Task { [weak self] in
                    var delay = 0.4
                    repeat {
                        guard let self else { break }
                        self.terminal?.send(name, holding: true)
                        self.tick.impactOccurred(intensity: delay == 0.4 ? 1 : 0.5)
                        try? await Task.sleep(for: .seconds(delay))
                        delay = 0.05
                    } while !Task.isCancelled
                }
            }, for: .touchDown)
            b.addAction(UIAction { [weak self] _ in
                self?.pressing?.cancel()
                self?.terminal?.release()
            }, for: [.touchUpInside, .touchUpOutside, .touchCancel])
        }

        switch key {
        case .esc:
            b.addAction(UIAction { [weak self] _ in
                self?.tick.impactOccurred()
                self?.terminal?.send("escape")
            }, for: .touchUpInside)
        case .tab:
            b.addAction(UIAction { [weak self] _ in
                self?.tick.impactOccurred()
                self?.terminal?.send("tab")
            }, for: .touchUpInside)
        case .enter:
            b.addAction(UIAction { [weak self] _ in
                self?.tick.impactOccurred()
                self?.terminal?.send("enter")
            }, for: .touchUpInside)
        case .space:
            b.addAction(UIAction { [weak self] _ in
                self?.tick.impactOccurred()
                self?.terminal?.type(" ")
            }, for: .touchUpInside)
        case .delete:
            attachRepeat("backspace")
        case .forwardDelete:
            attachRepeat("delete")
        case .home:
            b.addAction(UIAction { [weak self] _ in
                self?.tick.impactOccurred()
                self?.terminal?.send("home")
            }, for: .touchUpInside)
        case .end:
            b.addAction(UIAction { [weak self] _ in
                self?.tick.impactOccurred()
                self?.terminal?.send("end")
            }, for: .touchUpInside)
        case .pageUp:
            b.addAction(UIAction { [weak self] _ in
                self?.tick.impactOccurred()
                self?.terminal?.send("page_up")
            }, for: .touchUpInside)
        case .pageDown:
            b.addAction(UIAction { [weak self] _ in
                self?.tick.impactOccurred()
                self?.terminal?.send("page_down")
            }, for: .touchUpInside)
        case .up:
            attachRepeat("arrow_up")
        case .down:
            attachRepeat("arrow_down")
        case .left:
            attachRepeat("arrow_left")
        case .right:
            attachRepeat("arrow_right")
        case .shiftTab:
            b.addAction(UIAction { [weak self] _ in
                self?.tick.impactOccurred()
                self?.terminal?.sendShiftTab()
            }, for: .touchUpInside)
        case .ctrlC:
            b.addAction(UIAction { [weak self] _ in
                self?.tick.impactOccurred()
                self?.terminal?.sendCtrlC()
            }, for: .touchUpInside)
        case .altM:
            b.addAction(UIAction { [weak self] _ in
                self?.tick.impactOccurred()
                self?.terminal?.sendAltM()
            }, for: .touchUpInside)
        case .ctrlEnter:
            b.addAction(UIAction { [weak self] _ in
                self?.tick.impactOccurred()
                self?.terminal?.sendCtrlEnter()
            }, for: .touchUpInside)
        case .paste:
            b.addAction(UIAction { [weak self] _ in
                self?.tick.impactOccurred()
                self?.terminal?.paste(nil)
            }, for: .touchUpInside)
        case .stick:
            b.addAction(UIAction { [weak self] _ in
                self?.tick.impactOccurred()
                self?.setArrowsExpanded(true, animated: true)
            }, for: .touchUpInside)
        case .more:
            b.showsMenuAsPrimaryAction = true
            b.addAction(UIAction { [weak self] _ in self?.tick.impactOccurred() }, for: .touchDown)
            b.menu = UIMenu(children: [
                UIAction(title: String(localized: "Ctrl+C"), image: UIImage(systemName: "xmark.circle")) { [weak self] _ in
                    self?.terminal?.sendCtrlC()
                },
                UIAction(title: String(localized: "Shift+Tab"), image: UIImage(systemName: "arrow.left.to.line")) { [weak self] _ in
                    self?.terminal?.sendShiftTab()
                },
                UIAction(title: String(localized: "Alt+M"), image: UIImage(systemName: "m.circle")) { [weak self] _ in
                    self?.terminal?.sendAltM()
                },
                UIAction(title: String(localized: "Ctrl+Enter"), image: ComposerQuickKey.ctrlEnter.icon()) { [weak self] _ in
                    self?.terminal?.sendCtrlEnter()
                },
                UIDeferredMenuElement.uncached { [weak self] done in
                    var tail: [UIMenuElement] = []
                    if self?.terminal?.keyboardUp == true {
                        tail.append(UIAction(title: String(localized: "Hide Keyboard"), image: UIImage(systemName: "keyboard.chevron.compact.down")) { [weak self] _ in
                            _ = self?.terminal?.resignFirstResponder()
                        })
                    }
                    if UIDevice.current.userInterfaceIdiom != .pad {
                        tail.append(UIAction(title: String(localized: "Show Key Bar"), image: UIImage(systemName: "keyboard")) { [weak self] _ in
                            self?.requestClose()
                        })
                    } else {
                        tail.append(UIAction(title: String(localized: "Hide Composer"), image: UIImage(systemName: "xmark.circle")) { [weak self] _ in
                            self?.requestClose()
                        })
                    }
                    done([UIMenu(options: .displayInline, children: tail)])
                },
            ])
        }
        return b
    }

    /// Sizes quick-key slots equally across the capsule when every configured
    /// key plus `✕` fits at ≥ 46 pt, and switches seamlessly to Notes-style
    /// edge-faded horizontal scrolling (48 pt per key, `✕` pinned right) when
    /// the user enables more keys in Settings.
    private func layoutQuickKeys() {
        let fallbackW = max(260, (bounds.width > 0 ? bounds.width - Self.hPad * 2 : 361) - 4)
        let availW = quickPill.bounds.width > 4 ? quickPill.bounds.width - 4 : fallbackW
        let n = max(1, keyWidthConstraints.count)
        let minFixedSlot: CGFloat = 46
        let overflows = CGFloat(n + 1) * minFixedSlot > availW + 0.5
        if overflows {
            collapseWidth.constant = 44
            for c in keyWidthConstraints { c.constant = 48 }
            if !keysScroll.isScrollEnabled {
                keysScroll.isScrollEnabled = true
            }
            updateQuickKeysFade()
        } else {
            let slotW = floor((availW / CGFloat(n + 1)) * 2) / 2
            for c in keyWidthConstraints { c.constant = slotW }
            collapseWidth.constant = max(44, availW - slotW * CGFloat(n))
            if keysScroll.isScrollEnabled {
                keysScroll.isScrollEnabled = false
            }
            if keysScroll.contentOffset.x != 0 {
                keysScroll.contentOffset = .zero
            }
            if keysFadeHost.layer.mask != nil {
                keysFadeHost.layer.mask = nil
                lastKeysFade = nil
            }
        }
    }

    private func updateQuickKeysFade() {
        let w = keysFadeHost.bounds.width, h = keysFadeHost.bounds.height
        guard keysScroll.isScrollEnabled, w > 24, h > 0 else {
            if keysFadeHost.layer.mask != nil {
                keysFadeHost.layer.mask = nil
                lastKeysFade = nil
            }
            return
        }
        let maxX = max(0, keysScroll.contentSize.width - keysScroll.bounds.width)
        let fadeLeft = keysScroll.contentOffset.x > 1
        let fadeRight = keysScroll.contentOffset.x < maxX - 1
        guard fadeLeft || fadeRight else {
            keysFadeHost.layer.mask = nil
            lastKeysFade = nil
            return
        }
        if let prev = lastKeysFade, prev.w == w, prev.h == h, prev.left == fadeLeft, prev.right == fadeRight {
            return
        }
        lastKeysFade = (w, h, fadeLeft, fadeRight)
        let lFrac = min(0.18, 16 / w)
        let rFrac = min(0.22, 20 / w)
        let clear = UIColor.clear.cgColor
        let solid = UIColor.black.cgColor
        CATransaction.begin()
        CATransaction.setDisableActions(true)
        keysFadeMask.frame = keysFadeHost.bounds
        keysFadeMask.colors = [fadeLeft ? clear : solid, solid, solid, fadeRight ? clear : solid]
        keysFadeMask.locations = [0, NSNumber(value: Double(lFrac)), NSNumber(value: Double(1 - rFrac)), 1]
        keysFadeHost.layer.mask = keysFadeMask
        CATransaction.commit()
    }

    private var quickTransitionTravel: CGFloat {
        max(rowBox.bounds.width + Self.hPad * 2, 200)
    }

    private func setChromeInteractive(_ interactive: Bool) {
        for v in [attach, micHolder, send] {
            v.isUserInteractionEnabled = interactive
        }
        fieldClip.passthrough = !interactive && !multiLine
    }

    /// Applies horizontal paging progress (`0` = compose bar, `1` = quick keys)
    /// for both interactive dragging and programmatic expand/collapse.
    /// Under Reduce Motion (`still == true`), uses a pure cross-fade without
    /// horizontal translation.
    private func applyQuickTransition(progress: CGFloat, still: Bool) {
        let p = max(0, min(1, progress))
        let travel = quickTransitionTravel
        let chromeAlpha = max(0, 1 - p * 1.15)
        // Under sliding motion, `glass` already clips `quickPill` to the pill's
        // rounded edge, so ramping alpha faster keeps the leading key crisp as
        // soon as it peeks into view (both during the first-time nudge and drag).
        let quickAlpha = still ? p : min(1, p * 6)
        let chromeTx = still ? CGAffineTransform.identity : CGAffineTransform(translationX: -p * travel, y: 0)
        let quickTx = still ? CGAffineTransform.identity : CGAffineTransform(translationX: (1 - p) * travel, y: 0)
        for v in [attach, micHolder, send] {
            v.alpha = chromeAlpha
            v.transform = chromeTx
        }
        if !multiLine {
            // Keep alpha > 0 so UIKit never auto-resigns field's first
            // responder (which would dismiss an open software keyboard).
            fieldClip.alpha = max(0.001, chromeAlpha)
            fieldClip.transform = chromeTx
        }
        quickPill.alpha = quickAlpha
        quickPill.transform = quickTx
    }

    /// Plays a one-time horizontal peek nudge on first appearance so users see
    /// the leading quick key emerge at the right edge of the pill and learn
    /// that the bar slides left for terminal keys. Skipped once seen or under
    /// Reduce Motion, and cancelled immediately on any user interaction.
    private func schedulePeekIfNeeded() {
        guard ComposerQuickKey.shouldShowPeek(reduceMotion: isReduceMotion) else { return }
        guard peekTask == nil, !peeking, !quickKeysExpanded, !voiceActive, !sending, !quickPanActive else { return }
        peekTask = Task { @MainActor [weak self] in
            try? await Task.sleep(for: .seconds(0.8))
            guard let self, !Task.isCancelled else { return }
            self.peekTask = nil
            guard self.window != nil,
                  !self.quickKeysExpanded,
                  !self.voiceActive,
                  !self.sending,
                  !self.quickPanActive,
                  !self.holdingVoice,
                  !self.isReduceMotion,
                  self.bounds.width >= 200,
                  ComposerQuickKey.shouldShowPeek(reduceMotion: self.isReduceMotion) else { return }
            ComposerQuickKey.markPeekSeen()
            self.peeking = true
            self.layoutQuickKeys()
            self.quickPill.accessibilityElementsHidden = true
            self.quickPill.isHidden = false
            self.quickPill.isUserInteractionEnabled = false
            self.applyQuickTransition(progress: 0, still: false)
            UIView.animate(
                withDuration: 0.38,
                delay: 0,
                usingSpringWithDamping: 0.84,
                initialSpringVelocity: 0.2,
                options: [.allowUserInteraction, .beginFromCurrentState]
            ) {
                self.applyQuickTransition(progress: ComposerQuickKey.peekProgress, still: false)
            }
            self.peekTask = Task { @MainActor [weak self] in
                try? await Task.sleep(for: .seconds(0.80))
                guard let self, !Task.isCancelled else { return }
                self.peekTask = nil
                guard self.peeking, !self.quickKeysExpanded, !self.quickPanActive, !self.voiceActive else { return }
                UIView.animate(
                    withDuration: 0.42,
                    delay: 0,
                    usingSpringWithDamping: 0.82,
                    initialSpringVelocity: 0.1,
                    options: [.allowUserInteraction, .beginFromCurrentState],
                    animations: {
                        self.applyQuickTransition(progress: 0, still: false)
                    },
                    completion: { _ in
                        guard !self.quickKeysExpanded, !self.quickPanActive else { return }
                        self.peeking = false
                        self.quickPill.isHidden = true
                        self.quickPill.transform = .identity
                        self.quickPill.accessibilityElementsHidden = false
                    }
                )
            }
        }
    }

    private func cancelPeek(restore: Bool) {
        peekTask?.cancel()
        peekTask = nil
        guard peeking else { return }
        peeking = false
        guard restore, !quickKeysExpanded, !quickPanActive, !voiceActive else { return }
        UIView.animate(
            withDuration: 0.22,
            delay: 0,
            usingSpringWithDamping: 0.88,
            initialSpringVelocity: 0,
            options: [.allowUserInteraction, .beginFromCurrentState],
            animations: {
                self.applyQuickTransition(progress: 0, still: self.isReduceMotion)
            },
            completion: { _ in
                guard !self.quickKeysExpanded, !self.quickPanActive else { return }
                self.quickPill.isHidden = true
                self.quickPill.transform = .identity
                self.quickPill.accessibilityElementsHidden = false
            }
        )
    }

    /// Smoothly expands or collapses the inline quick-keys pill with spring
    /// physics (or a plain fade under Reduce Motion).
    private func setQuickKeysExpanded(_ expanded: Bool, animated: Bool) {
        guard expanded != quickKeysExpanded else { return }
        cancelPeek(restore: false)
        quickPanActive = false
        quickKeysExpanded = expanded
        transferKeyboardFocus(toTerminal: expanded)
        let still = isReduceMotion
        if expanded {
            ComposerQuickKey.markPeekSeen()
            layoutQuickKeys()
            quickPill.accessibilityElementsHidden = false
            quickPill.isHidden = false
            quickPill.isUserInteractionEnabled = false
            if animated {
                applyQuickTransition(progress: 0, still: still)
            }
        } else {
            pressing?.cancel()
            setArrowsExpanded(false, animated: false)
            quickPill.isUserInteractionEnabled = false
        }
        let apply = {
            if self.voiceActive {
                self.syncChromeVisibility(still: still)
                self.quickPill.alpha = 0
                self.quickPill.transform = .identity
            } else {
                self.applyQuickTransition(progress: expanded ? 1 : 0, still: still)
                self.setChromeInteractive(!expanded)
            }
        }
        let done: (Bool) -> Void = { _ in
            guard !self.quickPanActive else { return }
            if self.quickKeysExpanded {
                self.quickPill.isUserInteractionEnabled = true
                if self.keysScroll.isScrollEnabled {
                    self.updateQuickKeysFade()
                }
            } else {
                self.quickPill.isHidden = true
                self.quickPill.transform = .identity
            }
        }
        guard animated else {
            apply()
            done(true)
            return
        }
        if still {
            UIView.animate(withDuration: 0.15, animations: apply, completion: done)
        } else {
            UIView.animate(withDuration: 0.34, delay: 0, usingSpringWithDamping: 0.86, initialSpringVelocity: 0.2, options: [.allowUserInteraction, .beginFromCurrentState], animations: apply, completion: done)
        }
    }

    private func cancelTrackedControls(in root: UIView) {
        if let c = root as? UIControl { c.cancelTracking(with: nil) }
        for sub in root.subviews { cancelTrackedControls(in: sub) }
    }

    @objc private func pannedQuickKeys(_ g: UIPanGestureRecognizer) {
        let still = isReduceMotion
        let travel = quickTransitionTravel
        switch g.state {
        case .began:
            cancelPeek(restore: false)
            ComposerQuickKey.markPeekSeen()
            quickPanActive = true
            quickPanStartExpanded = quickKeysExpanded
            quickPill.accessibilityElementsHidden = false
            if quickPanStartExpanded {
                cancelTrackedControls(in: quickPill)
                pressing?.cancel()
                setArrowsExpanded(false, animated: false)
                quickPill.isUserInteractionEnabled = false
                if keysScroll.isScrollEnabled {
                    keysScroll.contentOffset.x = 0
                }
            } else {
                for v in [attach, micHolder, send] { cancelTrackedControls(in: v) }
                layoutQuickKeys()
                quickPill.isHidden = false
                quickPill.isUserInteractionEnabled = false
            }
            let p = ComposerQuickKey.panProgress(
                translationX: g.translation(in: self).x,
                span: travel,
                startExpanded: quickPanStartExpanded
            )
            applyQuickTransition(progress: p, still: still)
        case .changed:
            guard quickPanActive else { return }
            if quickPanStartExpanded, keysScroll.isScrollEnabled {
                keysScroll.contentOffset.x = 0
            }
            let p = ComposerQuickKey.panProgress(
                translationX: g.translation(in: self).x,
                span: travel,
                startExpanded: quickPanStartExpanded
            )
            applyQuickTransition(progress: p, still: still)
        case .ended, .cancelled, .failed:
            guard quickPanActive else { return }
            quickPanActive = false
            let tx = g.translation(in: self).x
            let vx = g.velocity(in: self).x
            let p = ComposerQuickKey.panProgress(
                translationX: tx,
                span: travel,
                startExpanded: quickPanStartExpanded
            )
            let target = g.state == .ended
                ? ComposerQuickKey.shouldExpandAfterPan(progress: p, velocityX: vx, startExpanded: quickPanStartExpanded)
                : quickPanStartExpanded
            let changed = target != quickKeysExpanded
            quickKeysExpanded = target
            if changed {
                tick.impactOccurred()
                transferKeyboardFocus(toTerminal: target)
            }
            let remaining = max(24, abs((target ? 1 : 0) - p) * travel)
            let springVelocity = min(3.0, abs(vx) / remaining)
            let apply = {
                self.applyQuickTransition(progress: target ? 1 : 0, still: still)
                self.setChromeInteractive(!target)
            }
            let done: (Bool) -> Void = { _ in
                guard !self.quickPanActive else { return }
                if self.quickKeysExpanded {
                    self.quickPill.isUserInteractionEnabled = true
                    if self.keysScroll.isScrollEnabled {
                        self.updateQuickKeysFade()
                    }
                } else {
                    self.quickPill.isHidden = true
                    self.quickPill.transform = .identity
                }
            }
            if still {
                UIView.animate(withDuration: 0.15, animations: apply, completion: done)
            } else {
                UIView.animate(withDuration: 0.34, delay: 0, usingSpringWithDamping: 0.86, initialSpringVelocity: springVelocity, options: [.allowUserInteraction, .beginFromCurrentState], animations: apply, completion: done)
            }
        default:
            break
        }
    }

    override func gestureRecognizerShouldBegin(_ g: UIGestureRecognizer) -> Bool {
        if g === quickPan {
            guard !voiceActive, !sending, !holdingVoice else { return false }
            if dismissPan.state == .began || dismissPan.state == .changed { return false }
            let v = quickPan.velocity(in: self)
            guard abs(v.x) > abs(v.y) else { return false }
            if quickKeysExpanded {
                guard v.x > 0 else { return false }
            } else {
                guard v.x < 0 else { return false }
            }
            let p = g.location(in: self)
            if !strip.isHidden, strip.frame.contains(convert(p, to: strip.superview)) {
                return false
            }
            if quickKeysExpanded, !quickPill.isHidden, !arrowsExpanded {
                // When overflow scrolling is active and scrolled away from the
                // leading edge, let horizontal drags inside `keysScroll` scroll
                // back first instead of collapsing (while `collapseBtn` still
                // accepts a drag or tap at any offset).
                if keysScroll.isScrollEnabled,
                   keysScroll.contentOffset.x > 2,
                   !collapseBtn.bounds.contains(convert(p, to: collapseBtn)),
                   keysFadeHost.bounds.contains(convert(p, to: keysFadeHost)) {
                    return false
                }
            }
            let inField = !fieldClip.passthrough && fieldClip.frame.contains(convert(p, to: rowBox))
            if inField, field.isFirstResponder, field.selectedRange.length > 0 {
                return false
            }
            return true
        }
        if g === dismissPan {
            guard !voiceActive, !sending, !holdingVoice else { return false }
            if quickPan.state == .began || quickPan.state == .changed { return false }
            let v = dismissPan.velocity(in: self)
            guard v.y > 0, v.y > abs(v.x) else { return false }
            let p = g.location(in: self)
            let inField = fieldClip.frame.contains(convert(p, to: rowBox))
            // Keep vertical drags inside multi-line or scrollable text dedicated
            // to UITextView cursor placement, selection handles, and scrolling.
            if inField, field.isScrollEnabled || (multiLine && field.isFirstResponder) {
                return false
            }
            return true
        }
        guard g === holdVoice else { return super.gestureRecognizerShouldBegin(g) }
        guard !voiceActive, !sending else { return false }
        if dismissPan.state == .began || dismissPan.state == .changed { return false }
        if quickPan.state == .began || quickPan.state == .changed { return false }
        let p = g.location(in: self)
        if !attach.isHidden, attach.alpha > 0, attach.frame.contains(convert(p, to: rowBox)) { return false }
        if !quickPill.isHidden, quickPill.frame.contains(convert(p, to: rowBox)) { return false }
        if send.alpha > 0, send.frame.contains(convert(p, to: rowBox)) { return false }
        if !strip.isHidden, strip.frame.contains(convert(p, to: strip.superview)) { return false }
        // Keep UITextView's own long-press loupe/selection when text is in the
        // field, while still allowing press-and-hold on the mic or empty chrome.
        if !(field.text ?? "").isEmpty,
           fieldClip.frame.contains(convert(p, to: rowBox)),
           !micHolder.frame.contains(convert(p, to: rowBox)) {
            return false
        }
        return true
    }

    func gestureRecognizer(_ g: UIGestureRecognizer, shouldRecognizeSimultaneouslyWith other: UIGestureRecognizer) -> Bool {
        if g === dismissPan, !multiLine || !field.isFirstResponder, !field.isScrollEnabled, other.view?.isDescendant(of: field) == true {
            return true
        }
        if g === quickPan,
           !(field.isFirstResponder && field.selectedRange.length > 0),
           other.view?.isDescendant(of: field) == true {
            return true
        }
        if g === quickPan, quickKeysExpanded, keysScroll.isScrollEnabled, keysScroll.contentOffset.x <= 2, other.view === keysScroll {
            return true
        }
        return false
    }

    func gestureRecognizer(_ g: UIGestureRecognizer, shouldBeRequiredToFailBy other: UIGestureRecognizer) -> Bool {
        if g === quickPan, other.view?.isDescendant(of: self) != true {
            return true
        }
        return false
    }

    @objc private func heldForVoice(_ g: UILongPressGestureRecognizer) {
        switch g.state {
        case .began:
            cancelPeek(restore: true)
            holdingVoice = true
            Haptics.refreshed()
            onHoldVoiceStart? { [weak self] in self?.holdingVoice == true }
        case .ended:
            let was = holdingVoice
            holdingVoice = false
            if was {
                Haptics.tapped()
                onHoldVoiceFinish?()
            }
        case .cancelled, .failed:
            let was = holdingVoice
            holdingVoice = false
            if was { onHoldVoiceCancel?() }
        default:
            break
        }
    }

    /// Pastes clipboard text into the compose field at the current selection
    /// (or at the end when unfocused).
    private func pasteClipboard() {
        guard let text = UIPasteboard.general.string, !text.isEmpty else { return }
        if let range = field.selectedTextRange {
            field.replace(range, withText: text)
        } else {
            field.text = (field.text ?? "") + text
        }
        textViewDidChange(field)
    }

    /// What the mic recognised, into the field where it can be read and
    /// edited before Send, spaced from what is already there.
    private func hear(_ text: String) {
        if !field.text.isEmpty, !field.text.hasSuffix(" "), !field.text.hasSuffix("\n"), !text.hasPrefix(" ") {
            field.text += " "
        }
        field.text += text
        textViewDidChange(field)
    }

    /// Replaces the full compose draft after a voice edit, registering an undo
    /// action so native iOS Undo/Redo restores the previous draft.
    private func replaceDraft(_ text: String) {
        let previous = field.text ?? ""
        guard previous != text else { return }
        field.undoManager?.registerUndo(withTarget: self) { target in
            target.replaceDraft(previous)
        }
        field.text = text
        field.selectedRange = NSRange(location: (text as NSString).length, length: 0)
        textViewDidChange(field)
    }

    func textViewDidBeginEditing(_ t: UITextView) {
        cancelPeek(restore: true)
        if quickKeysExpanded, !voiceActive, !sending {
            setQuickKeysExpanded(false, animated: true)
        }
    }

    func textViewDidChange(_ t: UITextView) {
        hint.isHidden = !t.text.isEmpty || t.markedTextRange != nil
        updateFieldLayout(animated: true)
        update()
        if t.isScrollEnabled {
            scrollCaretToVisible(t)
        }
    }

    func textViewDidChangeSelection(_ t: UITextView) {
        guard t.isScrollEnabled, !t.isDragging, !t.isDecelerating else { return }
        scrollCaretToVisible(t)
    }

    func scrollViewDidScroll(_ scrollView: UIScrollView) {
        if scrollView === field {
            updateScrollFade()
        } else if scrollView === keysScroll {
            updateQuickKeysFade()
        }
    }

    /// The photo picker over the terminal; each pick is staged as its
    /// original file and joins the strip, as Add Photo's are.
    private func addPhotos() {
        field.resignFirstResponder()
        terminal?.present(PhotoPicker { [weak self] providers in
            guard let self, !providers.isEmpty else { return }
            Task {
                do {
                    for p in providers {
                        let url = try await TerminalView.photo(p, into: nextDir())
                        stage(Attachment(url: url, thumb: UIImage(contentsOfFile: url.path())))
                    }
                } catch {
                    failed(error)
                }
                focus()
            }
        })
    }

    /// The camera over the terminal, where the device has one; the shot
    /// is written as a JPEG and joins the strip.
    private func takePhoto() {
        field.resignFirstResponder()
        let p = UIImagePickerController()
        p.sourceType = .camera
        let shot = CameraShot { [weak self] image in
            guard let self else { return }
            defer { focus() }
            guard let image else { return }
            do {
                guard let data = image.jpegData(compressionQuality: 0.9) else { throw CocoaError(.fileWriteUnknown) }
                let into = nextDir()
                try FileManager.default.createDirectory(at: into, withIntermediateDirectories: true)
                let url = into.appending(path: Self.shotName())
                try data.write(to: url)
                stage(Attachment(url: url, thumb: image))
            } catch {
                failed(error)
            }
        }
        self.shot = shot
        p.delegate = shot
        terminal?.present(p)
    }

    /// A shot's file name, as the camera's are.
    private static func shotName() -> String {
        let f = DateFormatter()
        f.dateFormat = "yyyyMMdd-HHmmss"
        return "Photo-\(f.string(from: Date())).JPG"
    }

    /// The document picker over the terminal; its copies move into the
    /// folder and join the strip, as Add File's do.
    private func addFiles() {
        field.resignFirstResponder()
        let p = UIDocumentPickerViewController(forOpeningContentTypes: [.item], asCopy: true)
        p.allowsMultipleSelection = true
        let pick = FilePick { [weak self] urls in
            guard let self else { return }
            let into = nextDir()
            Task {
                do {
                    let moved = try await Task.detached { try TerminalView.stage(urls, into: into) }.value
                    moved.forEach { stage(Attachment(url: $0, thumb: nil)) }
                } catch {
                    failed(error)
                }
                focus()
            }
        }
        filePick = pick
        p.delegate = pick
        terminal?.present(p)
    }

    /// The staging folder of the next attachment.
    private func nextDir() -> URL {
        defer { staged += 1 }
        return dir.appending(path: String(staged))
    }

    /// Imports files and optional text handed off from GoRexShare, copying files
    /// into ComposerBar's own staging folder so the App Group transfer can be
    /// cleaned up immediately (docs/IOS-044-share-extension.md).
    func importShare(files: [(url: URL, isImage: Bool)], text: String?, autoSend: Bool, onCopied: (() -> Void)? = nil) {
        let trimmed = (text ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
        if !trimmed.isEmpty {
            if (field.text ?? "").isEmpty {
                field.text = trimmed
            } else {
                field.text = (field.text ?? "") + "\n" + trimmed
            }
            textViewDidChange(field)
        }

        if files.isEmpty {
            update()
            onCopied?()
            if autoSend {
                sendNow()
            } else {
                focus()
            }
            return
        }

        let stagingRoot = nextDir()
        Task { [weak self] in
            guard let self else { return }
            do {
                let staged: [(url: URL, isImage: Bool)] = try await Task.detached {
                    var out: [(URL, Bool)] = []
                    for (i, entry) in files.enumerated() {
                        let slot = stagingRoot.appending(path: String(i))
                        try FileManager.default.createDirectory(at: slot, withIntermediateDirectories: true)
                        let dest = slot.appending(path: entry.url.lastPathComponent)
                        if FileManager.default.fileExists(atPath: dest.path) {
                            try FileManager.default.removeItem(at: dest)
                        }
                        try FileManager.default.copyItem(at: entry.url, to: dest)
                        out.append((dest, entry.isImage))
                    }
                    return out
                }.value
                onCopied?()
                for entry in staged {
                    let thumb = entry.isImage ? UIImage(contentsOfFile: entry.url.path()) : nil
                    stage(Attachment(url: entry.url, thumb: thumb))
                }
                if autoSend {
                    sendNow()
                } else {
                    focus()
                }
            } catch {
                onCopied?()
                failed(error)
            }
        }
    }

    /// An attachment joins the strip, which shows once it has one.
    private func stage(_ a: Attachment) {
        attachments.append(a)
        thumbs.addArrangedSubview(cell(a))
        strip.isHidden = false
        updateFieldLayout(animated: false)
        update()
    }

    /// Takes an attachment out of the strip, and its file with it.
    private func remove(_ a: Attachment, _ cell: UIView) {
        attachments.removeAll { $0.url == a.url }
        cell.removeFromSuperview()
        strip.isHidden = attachments.isEmpty
        let url = a.url.deletingLastPathComponent()
        Task.detached { try? FileManager.default.removeItem(at: url) }
        updateFieldLayout(animated: false)
        update()
    }

    /// Send lights up with the app's accent fill while a message or attachment
    /// is ready to send.
    private func update() {
        let on = !sending && (!(field.text ?? "").trimmingCharacters(in: .whitespacesAndNewlines).isEmpty || !attachments.isEmpty)
        send.isEnabled = on
        send.setNeedsUpdateConfiguration()
    }

    /// Uploads the attachments as one batch — the server types their
    /// paths together once every file is up — then pastes the text and
    /// sends Return. Text-only sends launch the send-flight overlay and clear
    /// the field on tap so the 150 ms paste-burst window is hidden inside the
    /// glide (IOS-050); attachment sends keep the draft intact until upload
    /// succeeds so a failure lets the user retry.
    func sendNow() {
        guard let terminal, !sending else { return }
        let text = field.text ?? ""
        let hasText = !text.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
        let hasAttachments = !attachments.isEmpty
        guard hasText || hasAttachments else { return }

        sending = true
        attach.isEnabled = false
        update()
        terminal.bar.uploading += 1

        if !hasAttachments {
            let flightEnabled = ComposerSendFlight.isEnabled
            let insertDelay = flightEnabled ? launchFlightAndReset(text: text, to: terminal) : 0
            Task { [weak self] in
                guard let self else { return }
                defer {
                    sending = false
                    attach.isEnabled = true
                    terminal.bar.uploading -= 1
                    update()
                }
                if insertDelay > 0 {
                    try? await Task.sleep(for: .milliseconds(Int(insertDelay * 1000)))
                }
                terminal.insert(text)
                // Separate Enter from the preceding bracketed paste so TUI
                // agents (Devin CLI, Codex, Claude Code) don't swallow Return
                // inside their paste-burst window, and clear any held key-bar
                // modifiers so Enter is always an unmodified submit.
                try? await Task.sleep(for: .milliseconds(150))
                terminal.release()
                terminal.send("enter")
                if !flightEnabled {
                    reset()
                }
            }
            return
        }

        uploading = true
        update()
        Task { [weak self] in
            guard let self else { return }
            defer {
                sending = false
                uploading = false
                attach.isEnabled = true
                terminal.bar.uploading -= 1
                update()
            }
            do {
                let files = attachments.map(\.url)
                let batchID = "composer-\(UUID().uuidString.lowercased())"
                for (i, f) in files.enumerated() {
                    try await terminal.session.host.upload(f, block: terminal.session.block, session: terminal.session.session,
                                                           batch: files.count > 1 ? (batchID, i, files.count) : nil)
                }
            } catch {
                failed(error)
                return
            }
            let currentText = field.text ?? ""
            let currentHasText = !currentText.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
            let flightEnabled = ComposerSendFlight.isEnabled
            uploading = false
            update()
            if currentHasText {
                if flightEnabled {
                    launchFlightAndReset(text: currentText, to: terminal)
                }
                terminal.insert(currentText)
            } else {
                reset()
            }
            // Separate Enter from the preceding bracketed paste / attachment paths
            // so TUI agents (Devin CLI, Codex, Claude Code) don't swallow Return
            // inside their paste-burst window, and clear any held key-bar modifiers
            // so Enter is always an unmodified submit.
            try? await Task.sleep(for: .milliseconds(150))
            terminal.release()
            terminal.send("enter")
            if currentHasText && !flightEnabled {
                reset()
            }
        }
    }

    /// Captures the field's text geometry and the active terminal's cursor in
    /// window coordinates, clears the compose bar, and launches the flight
    /// overlay toward the terminal's settled cursor position (IOS-050).
    @discardableResult
    private func launchFlightAndReset(text: String, to terminal: TerminalView) -> TimeInterval {
        guard let window = field.window else {
            reset()
            return 0
        }
        let sourceTextRect = field.convert(field.bounds.inset(by: field.textContainerInset), to: window)
        let cursorRect = terminal.convert(terminal.cursor(width: nil), to: window)
        let oldTy = terminal.transform.ty
        let font = field.font ?? .systemFont(ofSize: 17)
        let textColor = field.textColor ?? .label
        let cellHeight = terminal.cell.height
        let scrolledUp = terminal.scrolledUp

        reset()
        if !isReduceMotion {
            hint.alpha = 0
            UIView.animate(
                withDuration: 0.14,
                delay: 0.09,
                options: [.curveEaseOut, .beginFromCurrentState, .allowUserInteraction]
            ) {
                self.hint.alpha = 1
            }
        }

        let slideDeltaY = terminal.needed() - oldTy
        let hostView = terminal.superview ?? terminal
        var visibleRect = hostView.convert(hostView.bounds, to: window)
        let topInset = min(terminal.inset, visibleRect.height / 2)
        visibleRect.origin.y += topInset
        visibleRect.size.height = max(0, visibleRect.size.height - topInset)
        let barTop = convert(bounds, to: window).minY
        if barTop > visibleRect.minY, barTop < visibleRect.maxY {
            visibleRect.size.height = barTop - visibleRect.minY
        }

        return ComposerSendFlight.launch(
            text: text,
            font: font,
            textColor: textColor,
            sourceTextRect: sourceTextRect,
            cursorRect: cursorRect,
            terminalVisibleRect: visibleRect,
            slideDeltaY: slideDeltaY,
            cellHeight: cellHeight,
            scrolledUp: scrolledUp,
            in: window,
            reduceMotion: isReduceMotion
        )
    }

    /// A sent bar empties for the next message: its field, its strip and
    /// its staging folder, which is made again as it fills.
    private func reset() {
        field.text = ""
        for c in thumbs.arrangedSubviews { c.removeFromSuperview() }
        attachments = []
        strip.isHidden = true
        let dir = dir
        Task.detached { try? FileManager.default.removeItem(at: dir) }
        textViewDidChange(field)
    }

    /// An attachment's thumbnail, or a document mark, with a 44 × 44 pt remove
    /// button and inset circular × badge completely inside the thumbnail bounds.
    private func cell(_ a: Attachment) -> UIView {
        let c = UIView()
        c.translatesAutoresizingMaskIntoConstraints = false
        c.backgroundColor = .secondarySystemFill
        c.layer.cornerRadius = Self.thumbRadius
        c.layer.cornerCurve = .continuous
        c.clipsToBounds = true
        c.accessibilityIdentifier = "composer.attachment"
        c.accessibilityContainerType = .semanticGroup
        let body = a.thumb.map { UIImageView(image: $0) } ?? UIImageView(image: UIImage(systemName: "doc.fill"))
        body.contentMode = a.thumb == nil ? .center : .scaleAspectFill
        body.tintColor = .secondaryLabel
        body.isAccessibilityElement = false
        body.translatesAutoresizingMaskIntoConstraints = false
        c.addSubview(body)

        let badge = UIView()
        badge.isUserInteractionEnabled = false
        badge.isAccessibilityElement = false
        badge.backgroundColor = UIColor(white: 0.12, alpha: 0.82)
        badge.layer.cornerRadius = Self.removeBadgeSize / 2
        badge.layer.borderWidth = 0.75
        badge.layer.borderColor = UIColor.white.withAlphaComponent(0.32).cgColor
        badge.translatesAutoresizingMaskIntoConstraints = false

        let glyphCfg = UIImage.SymbolConfiguration(pointSize: 10, weight: .bold)
        let glyph = UIImageView(
            image: UIImage(systemName: "xmark", withConfiguration: glyphCfg)?
                .withTintColor(.white, renderingMode: .alwaysOriginal)
        )
        glyph.isUserInteractionEnabled = false
        glyph.isAccessibilityElement = false
        glyph.translatesAutoresizingMaskIntoConstraints = false
        badge.addSubview(glyph)

        var btnCfg = UIButton.Configuration.plain()
        btnCfg.background.backgroundColor = .clear
        btnCfg.contentInsets = .zero
        let x = UIButton(configuration: btnCfg, primaryAction: UIAction { [weak self, weak c] _ in
            Haptics.tapped()
            if let c { self?.remove(a, c) }
        })
        x.configurationUpdateHandler = { [weak badge] btn in
            UIView.performWithoutAnimation {
                badge?.transform = btn.isHighlighted ? CGAffineTransform(scaleX: 0.9, y: 0.9) : .identity
                badge?.alpha = btn.isHighlighted ? 0.85 : 1
            }
        }
        x.accessibilityLabel = String(localized: "Remove Attachment")
        x.accessibilityIdentifier = "composer.attachment.remove"
        x.translatesAutoresizingMaskIntoConstraints = false
        x.addSubview(badge)
        c.addSubview(x)

        NSLayoutConstraint.activate([
            c.widthAnchor.constraint(equalToConstant: Self.thumbSize),
            c.heightAnchor.constraint(equalToConstant: Self.thumbSize),
            body.leadingAnchor.constraint(equalTo: c.leadingAnchor),
            body.trailingAnchor.constraint(equalTo: c.trailingAnchor),
            body.topAnchor.constraint(equalTo: c.topAnchor),
            body.bottomAnchor.constraint(equalTo: c.bottomAnchor),
            x.topAnchor.constraint(equalTo: c.topAnchor),
            x.trailingAnchor.constraint(equalTo: c.trailingAnchor),
            x.widthAnchor.constraint(equalToConstant: Self.removeHitSize),
            x.heightAnchor.constraint(equalToConstant: Self.removeHitSize),
            badge.topAnchor.constraint(equalTo: x.topAnchor, constant: Self.removeBadgeInset),
            badge.trailingAnchor.constraint(equalTo: x.trailingAnchor, constant: -Self.removeBadgeInset),
            badge.widthAnchor.constraint(equalToConstant: Self.removeBadgeSize),
            badge.heightAnchor.constraint(equalToConstant: Self.removeBadgeSize),
            glyph.centerXAnchor.constraint(equalTo: badge.centerXAnchor),
            glyph.centerYAnchor.constraint(equalTo: badge.centerYAnchor),
        ])
        return c
    }

    private func failed(_ error: Error) {
        Toasts.shared.fail("Can't Upload", error)
    }
}

/// Text view that keeps `contentOffset` pinned to `.zero` while non-scrolling,
/// preventing UIKit from synchronously shifting Line 1 out of view when a
/// newline or wrap arrives before Auto Layout updates the view's height.
private final class ComposeTextView: UITextView {
    /// Share the terminal's input context so handing keyboard focus between
    /// the composer field and the terminal preserves the user's current input
    /// method without switching keyboard languages automatically.
    override var textInputContextIdentifier: String? { "terminal" }

    override var contentOffset: CGPoint {
        get { super.contentOffset }
        set { super.contentOffset = isScrollEnabled ? newValue : .zero }
    }
}

/// Container for `field` that drops touch hit-testing while covered by the
/// inline quick-keys or voice pill without disabling `isUserInteractionEnabled`
/// or zeroing `alpha` on `field`'s ancestor chain (either of which makes UIKit
/// automatically resign `field` as first responder and close the keyboard).
private final class FieldClipView: UIView {
    var passthrough = false
    override func hitTest(_ point: CGPoint, with event: UIEvent?) -> UIView? {
        passthrough ? nil : super.hitTest(point, with: event)
    }
}

/// Inner container of `ComposerBar` that extends vertical hit-testing into the
/// outer 6 pt concentric padding in both single-row and multi-line layouts so
/// 36 pt controls at the bottom edge always receive their full 44 pt tap target.
private final class RowBoxView: UIView {
    override func point(inside point: CGPoint, with event: UIEvent?) -> Bool {
        bounds.insetBy(dx: -4, dy: -6).contains(point)
    }
}

/// Horizontal scroll view for overflow quick keys that keeps 44 pt vertical
/// hit targets and cancels button touches into a scroll when dragged.
private final class QuickKeysScrollView: UIScrollView {
    override func touchesShouldCancel(in view: UIView) -> Bool {
        true
    }

    override func point(inside point: CGPoint, with event: UIEvent?) -> Bool {
        let dy = max(0, (44 - bounds.height) / 2)
        return bounds.insetBy(dx: 0, dy: -dy).contains(point)
    }
}

/// Stack view that extends its vertical hit-test area to Apple HIG's 44 pt
/// minimum so touches near the pill's outer edges reach child controls instead
/// of clipping at the 32–36 pt stack bounds.
private final class QuickStackView: UIStackView {
    override func point(inside point: CGPoint, with event: UIEvent?) -> Bool {
        let dy = max(0, (44 - bounds.height) / 2)
        return bounds.insetBy(dx: 0, dy: -dy).contains(point)
    }
}

/// Container that extends its vertical hit-test area to Apple HIG's 44 pt
/// minimum so 36 pt controls inside the 48 pt pill stay visually compact
/// without sacrificing vertical tap comfort.
private final class QuickPillView: UIView {
    override func point(inside point: CGPoint, with event: UIEvent?) -> Bool {
        let dy = max(0, (44 - bounds.height) / 2)
        return bounds.insetBy(dx: 0, dy: -dy).contains(point)
    }
}

/// Button with a 44 pt minimum vertical hit target.
private final class QuickKeyButton: UIButton {
    override func point(inside point: CGPoint, with event: UIEvent?) -> Bool {
        let dy = max(0, (44 - bounds.height) / 2)
        return bounds.insetBy(dx: 0, dy: -dy).contains(point)
    }
}

/// The camera's delegate for the composer: its shot, or nil on Cancel.
private final class CameraShot: NSObject, UIImagePickerControllerDelegate, UINavigationControllerDelegate {
    private let picked: (UIImage?) -> Void

    init(picked: @escaping (UIImage?) -> Void) { self.picked = picked }

    func imagePickerController(_ picker: UIImagePickerController, didFinishPickingMediaWithInfo info: [UIImagePickerController.InfoKey: Any]) {
        picked(info[.originalImage] as? UIImage)
        picker.dismiss(animated: true)
    }

    func imagePickerControllerDidCancel(_ picker: UIImagePickerController) {
        picker.dismiss(animated: true)
    }
}

/// The document picker's delegate for the composer: the copies it made.
private final class FilePick: NSObject, UIDocumentPickerDelegate {
    private let picked: ([URL]) -> Void

    init(picked: @escaping ([URL]) -> Void) { self.picked = picked }

    func documentPicker(_ controller: UIDocumentPickerViewController, didPickDocumentsAt urls: [URL]) {
        picked(urls)
    }
}
