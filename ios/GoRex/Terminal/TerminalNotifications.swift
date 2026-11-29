import Foundation

/// What Settings tells the terminals, on the main thread.
extension Notification.Name {
    /// Settings changed the minimum contrast.
    static let minimumContrast = Notification.Name("minimumContrast")
    /// Settings changed the terminal theme.
    static let terminalTheme = Notification.Name("terminalTheme")
    /// Settings changed the terminal font family, size or ligatures.
    static let terminalFont = Notification.Name("terminalFont")
    /// Settings changed the composer's quick-keys selection or order.
    static let composerQuickKeys = Notification.Name("composerQuickKeys")
}
