import CoreGraphics

/// Pure keyboard overlap math for `TerminalView` so docked bottom keyboards
/// slide the terminal while floating or undocked iPad keyboards stay ignored.
enum KeyboardCover {
    /// Overlap between a docked bottom keyboard (plus an optional external bar
    /// riding above it, such as iPad's external `ComposerBar`) and the terminal host.
    /// Floating, undocked, or dismissed keyboards return 0 so the terminal stays
    /// full-screen instead of sliding off the top, matching `keyboardLayoutGuide`.
    static func dockedOverlap(
        end: CGRect,
        screen: CGRect,
        convertedMinY: CGFloat,
        hostMaxY: CGFloat,
        extraAboveKeyboard: CGFloat = 0
    ) -> CGFloat {
        guard end.width >= screen.width - 1, end.maxY >= screen.maxY - 1 else { return 0 }
        guard end.minY < screen.maxY - 1 else { return 0 }
        return max(0, hostMaxY - (convertedMinY - extraAboveKeyboard))
    }

    /// Whether a plain tap on `TerminalView` should call `becomeFirstResponder()`
    /// to claim keyboard focus. On iPad without a hardware keyboard, tapping the
    /// terminal must not automatically pop up the software keyboard (users tap the
    /// composer field instead); with a hardware keyboard attached, claiming focus
    /// routes keystrokes without raising a software keyboard.
    static func shouldBecomeFirstResponderOnTap(isPad: Bool, hasHardwareKeyboard: Bool) -> Bool {
        !isPad || hasHardwareKeyboard
    }
}
