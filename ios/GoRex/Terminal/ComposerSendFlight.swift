import UIKit

/// Plans and animates the continuous send transition from `ComposerBar.field`
/// to the active `TerminalView`'s cursor position in window coordinates
/// (`docs/IOS-048-composer-send-flight.md`).
enum ComposerSendFlight {
    /// Spring flight duration (long enough to hide the 150 ms TUI paste-burst
    /// window inside the glide so the field clears on tap with no stall).
    static let flightDuration: TimeInterval = 0.30
    static let flightDamping: CGFloat = 0.88
    /// In-place cross-fade duration under Reduce Motion (`DESIGN.md`, Motion).
    static let reduceMotionDuration: TimeInterval = 0.15
    static let maxLines = 3
    static let minScale: CGFloat = 0.78
    static let maxScale: CGFloat = 0.94
    static let defaultScale: CGFloat = 0.88
    static let pillHorizontalPad: CGFloat = 10
    static let pillVerticalPad: CGFloat = 5
    static let pillCornerRadius: CGFloat = 14
    static let visibleInsetX: CGFloat = 12
    static let visibleInsetY: CGFloat = 8

    /// Pure geometry plan in `UIWindow` coordinates, computed before launching
    /// the overlay so layout math is unit-testable without a live Ghostty surface.
    struct Plan: Equatable {
        /// Text shown in the flying pill (leading/trailing blank lines trimmed).
        let text: String
        /// Initial pill frame in window coordinates; the label inside sits at
        /// the exact source text origin so frame 0 matches `field` with no flash.
        let sourcePillFrame: CGRect
        /// Initial label frame inside the pill.
        let labelFrame: CGRect
        /// Target center in window coordinates after compensating for terminal
        /// slide and clamping inside the visible terminal viewport.
        let targetCenter: CGPoint
        /// Target uniform scale factor, matched to `terminal.cell.height`.
        let scale: CGFloat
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
        let textH = min(max(sourceTextRect.height, fontLineHeight), min(maxTextHeight, max(fontLineHeight, ceil(fittedTextSize.height))))

        let pillW = textW + pillHorizontalPad * 2
        let pillH = textH + pillVerticalPad * 2
        let sourcePillFrame = CGRect(
            x: sourceTextRect.minX - pillHorizontalPad,
            y: sourceTextRect.minY - pillVerticalPad,
            width: pillW,
            height: pillH
        )
        let labelFrame = CGRect(
            x: pillHorizontalPad,
            y: pillVerticalPad,
            width: textW,
            height: textH
        )

        let scale: CGFloat
        if cellHeight > 0, fontLineHeight > 0 {
            scale = min(maxScale, max(minScale, cellHeight / fontLineHeight))
        } else {
            scale = defaultScale
        }

        let scaledW = pillW * scale
        let scaledH = pillH * scale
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
            rawMinX = cursorRect.minX - pillHorizontalPad * scale
            rawMinY = (cursorRect.minY + slideDeltaY) - pillVerticalPad * scale
        }

        let clampedMinX = min(max(rawMinX, usable.minX), max(usable.minX, usable.maxX - scaledW))
        let clampedMinY = min(max(rawMinY, usable.minY), max(usable.minY, usable.maxY - scaledH))
        let targetCenter = CGPoint(x: clampedMinX + scaledW / 2, y: clampedMinY + scaledH / 2)

        return Plan(
            text: trimmed,
            sourcePillFrame: sourcePillFrame,
            labelFrame: labelFrame,
            targetCenter: targetCenter,
            scale: scale
        )
    }

    /// Launches a self-cleaning non-interactive flight overlay on `window`.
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
    ) {
        let trimmed = text.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty, sourceTextRect.width > 1, sourceTextRect.height > 1 else { return }

        let label = UILabel()
        label.text = trimmed
        label.font = font
        label.textColor = textColor
        label.numberOfLines = maxLines
        label.lineBreakMode = .byTruncatingTail
        label.backgroundColor = .clear
        label.isUserInteractionEnabled = false
        label.isAccessibilityElement = false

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
            return
        }

        let container = UIView(frame: plan.sourcePillFrame)
        container.backgroundColor = .clear
        container.isUserInteractionEnabled = false
        container.isAccessibilityElement = false
        container.accessibilityIdentifier = "composer.sendFlight"

        let pillBg = UIView(frame: container.bounds)
        pillBg.autoresizingMask = [.flexibleWidth, .flexibleHeight]
        pillBg.backgroundColor = UIColor.secondarySystemBackground.withAlphaComponent(0.90)
        pillBg.layer.cornerRadius = pillCornerRadius
        pillBg.layer.cornerCurve = .continuous
        pillBg.layer.borderWidth = 0.5
        pillBg.layer.borderColor = UIColor.separator.withAlphaComponent(0.35).cgColor
        pillBg.alpha = 0
        pillBg.isUserInteractionEnabled = false
        pillBg.isAccessibilityElement = false
        container.addSubview(pillBg)

        label.frame = plan.labelFrame
        container.addSubview(label)
        window.addSubview(container)

        if reduceMotion {
            UIView.animate(
                withDuration: reduceMotionDuration,
                delay: 0,
                options: [.curveEaseOut, .allowUserInteraction]
            ) {
                container.alpha = 0
            } completion: { _ in
                container.removeFromSuperview()
            }
            return
        }

        let moveAnimator = UIViewPropertyAnimator(duration: flightDuration, dampingRatio: flightDamping) {
            container.center = plan.targetCenter
            container.transform = CGAffineTransform(scaleX: plan.scale, y: plan.scale)
        }
        moveAnimator.isUserInteractionEnabled = true
        moveAnimator.addCompletion { _ in
            container.removeFromSuperview()
        }

        UIView.animateKeyframes(
            withDuration: flightDuration,
            delay: 0,
            options: [.allowUserInteraction, .calculationModeCubic]
        ) {
            UIView.addKeyframe(withRelativeStartTime: 0.0, relativeDuration: 0.32) {
                pillBg.alpha = 1
            }
            UIView.addKeyframe(withRelativeStartTime: 0.62, relativeDuration: 0.38) {
                container.alpha = 0
            }
        }

        moveAnimator.startAnimation()
    }
}
