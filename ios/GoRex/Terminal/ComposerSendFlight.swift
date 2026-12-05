import UIKit

/// Plans and animates the continuous send transition from `ComposerBar.field`
/// to the active `TerminalView`'s cursor position in window coordinates
/// (`docs/IOS-050-composer-send-flight.md`).
enum ComposerSendFlight {
    /// UserDefaults / iCloud KVS key for Settings > Terminal > Send Animation.
    /// Defaults to `false` (off).
    static let enabledKey = "composerSendFlight"

    /// Whether the user enabled the send flight animation in Settings > Terminal.
    static var isEnabled: Bool {
        UserDefaults.standard.bool(forKey: enabledKey)
    }

    /// Distance-adaptive glide bounds: crisp for short hops, unhurried for
    /// full-screen travel so the text never feels jumpy.
    static let minDuration: TimeInterval = 0.28
    static let maxDuration: TimeInterval = 0.42
    static let durationPointsPerSecond: Double = 2400.0
    static let baseDuration: TimeInterval = 0.26
    /// In-place cross-fade duration under Reduce Motion (`DESIGN.md`, Motion).
    static let reduceMotionDuration: TimeInterval = 0.15
    static let maxLines = 3
    static let minScale: CGFloat = 0.78
    static let maxScale: CGFloat = 0.94
    static let defaultScale: CGFloat = 0.88
    static let visibleInsetX: CGFloat = 12
    static let visibleInsetY: CGFloat = 8

    /// Pure geometry plan in `UIWindow` coordinates, computed before launching
    /// the overlay so layout math is unit-testable without a live Ghostty surface.
    struct Plan: Equatable {
        /// Text shown in the flying label (leading/trailing blank lines trimmed).
        let text: String
        /// Initial label frame in window coordinates, matching `field`'s text
        /// origin so frame 0 has no flash or shift.
        let sourceFrame: CGRect
        /// Target center in window coordinates after compensating for terminal
        /// slide and clamping inside the visible terminal viewport.
        let targetCenter: CGPoint
        /// Target uniform scale factor, matched to `terminal.cell.height`.
        let scale: CGFloat
        /// Distance-adaptive glide duration in seconds.
        let duration: TimeInterval
        /// Lead delay before calling `terminal.insert(text)` so the terminal
        /// echo arrives as the flying text approaches the cursor instead of
        /// appearing twice mid-flight.
        let insertDelay: TimeInterval
    }

    /// Computes a flight plan in window coordinates, returning `nil` when the
    /// text is blank or the source/viewport geometry is degenerate.
    static func plan(
        text: String,
        fittedTextSize: CGSize,
        fontLineHeight: CGFloat,
        sourceTextRect: CGRect,
        cursorRect: CGRect,
        terminalVisibleRect: CGRect,
        slideDeltaY: CGFloat,
        cellHeight: CGFloat,
        scrolledUp: Bool
    ) -> Plan? {
        let trimmed = text.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty,
              sourceTextRect.width > 1,
              sourceTextRect.height > 1,
              terminalVisibleRect.width > 1,
              terminalVisibleRect.height > 1 else {
            return nil
        }

        let maxTextHeight = max(fontLineHeight, fontLineHeight * CGFloat(maxLines))
        let textW = min(sourceTextRect.width, max(1, ceil(fittedTextSize.width)))
        let textH = min(
            max(sourceTextRect.height, fontLineHeight),
            min(maxTextHeight, max(fontLineHeight, ceil(fittedTextSize.height)))
        )

        let sourceFrame = CGRect(
            x: sourceTextRect.minX,
            y: sourceTextRect.minY,
            width: textW,
            height: textH
        )

        let scale: CGFloat
        if cellHeight > 0, fontLineHeight > 0 {
            scale = min(maxScale, max(minScale, cellHeight / fontLineHeight))
        } else {
            scale = defaultScale
        }

        let scaledW = textW * scale
        let scaledH = textH * scale
        let usable = terminalVisibleRect.insetBy(
            dx: min(visibleInsetX, terminalVisibleRect.width / 4),
            dy: min(visibleInsetY, terminalVisibleRect.height / 4)
        )

        let rawMinX: CGFloat
        let rawMinY: CGFloat
        if scrolledUp {
            rawMinX = usable.minX
            rawMinY = usable.maxY - scaledH
        } else {
            rawMinX = cursorRect.minX
            rawMinY = cursorRect.minY + slideDeltaY
        }

        let clampedMinX = min(max(rawMinX, usable.minX), max(usable.minX, usable.maxX - scaledW))
        let clampedMinY = min(max(rawMinY, usable.minY), max(usable.minY, usable.maxY - scaledH))
        let targetCenter = CGPoint(x: clampedMinX + scaledW / 2, y: clampedMinY + scaledH / 2)

        let dx = targetCenter.x - sourceFrame.midX
        let dy = targetCenter.y - sourceFrame.midY
        let distance = hypot(dx, dy)
        let duration = min(maxDuration, max(minDuration, baseDuration + Double(distance) / durationPointsPerSecond))
        let insertDelay = min(0.16, max(0.11, duration * 0.42))

        return Plan(
            text: trimmed,
            sourceFrame: sourceFrame,
            targetCenter: targetCenter,
            scale: scale,
            duration: duration,
            insertDelay: insertDelay
        )
    }

    /// Launches a self-cleaning non-interactive pure-text flight overlay on
    /// `window` and returns the lead delay before `terminal.insert(text)`
    /// (or `0` when skipped / Reduce Motion).
    @discardableResult
    static func launch(
        text: String,
        font: UIFont,
        textColor: UIColor,
        sourceTextRect: CGRect,
        cursorRect: CGRect,
        terminalVisibleRect: CGRect,
        slideDeltaY: CGFloat,
        cellHeight: CGFloat,
        scrolledUp: Bool,
        in window: UIWindow,
        reduceMotion: Bool = UIAccessibility.isReduceMotionEnabled
    ) -> TimeInterval {
        let trimmed = text.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty, sourceTextRect.width > 1, sourceTextRect.height > 1 else { return 0 }

        let label = UILabel()
        label.text = trimmed
        label.font = font
        label.textColor = textColor
        label.numberOfLines = maxLines
        label.lineBreakMode = .byTruncatingTail
        label.backgroundColor = .clear
        label.isUserInteractionEnabled = false
        label.isAccessibilityElement = false
        label.accessibilityIdentifier = "composer.sendFlight"

        let fitted = label.sizeThatFits(CGSize(
            width: sourceTextRect.width,
            height: font.lineHeight * CGFloat(maxLines)
        ))

        guard let plan = plan(
            text: trimmed,
            fittedTextSize: fitted,
            fontLineHeight: font.lineHeight,
            sourceTextRect: sourceTextRect,
            cursorRect: cursorRect,
            terminalVisibleRect: terminalVisibleRect,
            slideDeltaY: slideDeltaY,
            cellHeight: cellHeight,
            scrolledUp: scrolledUp
        ) else {
            return 0
        }

        label.frame = plan.sourceFrame
        window.addSubview(label)

        if reduceMotion {
            UIView.animate(
                withDuration: reduceMotionDuration,
                delay: 0,
                options: [.curveEaseOut, .allowUserInteraction]
            ) {
                label.alpha = 0
            } completion: { _ in
                label.removeFromSuperview()
            }
            return 0
        }

        let moveAnimator = UIViewPropertyAnimator(
            duration: plan.duration,
            controlPoint1: CGPoint(x: 0.18, y: 0.92),
            controlPoint2: CGPoint(x: 0.28, y: 1.0)
        ) {
            label.center = plan.targetCenter
            label.transform = CGAffineTransform(scaleX: plan.scale, y: plan.scale)
        }
        moveAnimator.isUserInteractionEnabled = true
        moveAnimator.addCompletion { _ in
            label.removeFromSuperview()
        }

        UIView.animate(
            withDuration: plan.duration * 0.34,
            delay: plan.duration * 0.66,
            options: [.curveEaseIn, .allowUserInteraction]
        ) {
            label.alpha = 0
        }

        moveAnimator.startAnimation()
        return plan.insertDelay
    }
}
