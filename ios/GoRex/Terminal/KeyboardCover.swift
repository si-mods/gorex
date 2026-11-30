import CoreGraphics

/// Pure keyboard overlap math for `TerminalView` so docked bottom keyboards
/// slide the terminal while floating or undocked iPad keyboards stay ignored.
enum KeyboardCover {
    /// Overlap between a docked bottom keyboard and the terminal host.
    /// Floating or undocked iPad keyboards (narrower than the screen or raised
    /// above its bottom edge) return 0 so the terminal stays full-screen
    /// instead of sliding off the top, matching `keyboardLayoutGuide`.
    static func dockedOverlap(end: CGRect, screen: CGRect, convertedMinY: CGFloat, hostMaxY: CGFloat) -> CGFloat {
        guard end.width >= screen.width - 1, end.maxY >= screen.maxY - 1 else { return 0 }
        return max(0, hostMaxY - convertedMinY)
    }
}
