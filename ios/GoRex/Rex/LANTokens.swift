import Foundation
import Security

/// The LAN gateway's pairing tokens (HostConfig.lanToken), by host: the
/// Keychain in the app, a dictionary in tests. The hosts' list in
/// UserDefaults never holds one.
protocol LANTokens: AnyObject {
    func token(for host: UUID) -> String?
    /// Keeps the host's token; nil forgets it.
    func set(_ token: String?, for host: UUID)
}

/// The tokens in the iCloud Keychain, a generic password per host: service
/// dev.gorex.ios.lan-token, account the host's id (docs/IOS-039-icloud-hosts-sync.md).
final class KeychainLANTokens: LANTokens {
    static let service = "dev.gorex.ios.lan-token"
    private static let syncedKey = "lanTokensSynced"

    private func item(_ host: UUID) -> [String: Any] {
        [kSecClass as String: kSecClassGenericPassword,
         kSecAttrService as String: Self.service,
         kSecAttrAccount as String: host.uuidString.lowercased()]
    }

    func token(for host: UUID) -> String? {
        var q = item(host)
        q[kSecReturnData as String] = true
        q[kSecMatchLimit as String] = kSecMatchLimitOne
        q[kSecAttrSynchronizable as String] = kSecAttrSynchronizableAny
        var out: CFTypeRef?
        guard SecItemCopyMatching(q as CFDictionary, &out) == errSecSuccess, let d = out as? Data else { return nil }
        return String(data: d, encoding: .utf8)
    }

    func set(_ token: String?, for host: UUID) {
        store(token, for: host)
    }

    /// Replaces the host's item in the iCloud Keychain; the status of the
    /// last Keychain call, for a test to tell a simulator without a Keychain.
    @discardableResult
    func store(_ token: String?, for host: UUID) -> OSStatus {
        var any = item(host)
        any[kSecAttrSynchronizable as String] = kSecAttrSynchronizableAny
        guard let token, !token.isEmpty else {
            let deleted = SecItemDelete(any as CFDictionary)
            return deleted == errSecItemNotFound ? errSecSuccess : deleted
        }
        let data = Data(token.utf8)
        // Update the synchronizable item in place when present so iCloud
        // Keychain follows the change cleanly; otherwise replace any local item
        // with a synchronizable one.
        var synced = item(host)
        synced[kSecAttrSynchronizable as String] = true
        if SecItemUpdate(synced as CFDictionary, [kSecValueData as String: data] as CFDictionary) == errSecSuccess {
            return errSecSuccess
        }
        SecItemDelete(any as CFDictionary)
        var add = synced
        add[kSecValueData as String] = data
        add[kSecAttrAccessible as String] = kSecAttrAccessibleAfterFirstUnlock
        return SecItemAdd(add as CFDictionary, nil)
    }

    /// Moves tokens an older build kept on this device only to the iCloud
    /// Keychain, once. A synced token already there wins; a locked Keychain
    /// retries on the next launch or unlock.
    static func syncTokens(defaults: UserDefaults = .standard) {
        guard !defaults.bool(forKey: syncedKey) else { return }
        let query: [String: Any] = [
            kSecClass as String: kSecClassGenericPassword,
            kSecAttrService as String: Self.service,
            kSecAttrSynchronizable as String: false,
            kSecMatchLimit as String: kSecMatchLimitAll,
            kSecReturnAttributes as String: true,
            kSecReturnData as String: true,
        ]
        var result: CFTypeRef?
        let status = SecItemCopyMatching(query as CFDictionary, &result)
        if status == errSecItemNotFound {
            defaults.set(true, forKey: syncedKey)
            return
        }
        guard status == errSecSuccess, let items = result as? [[String: Any]] else { return }
        for entry in items {
            guard let account = entry[kSecAttrAccount as String] as? String,
                  let data = entry[kSecValueData as String] as? Data else { continue }
            let syncedQuery: [String: Any] = [
                kSecClass as String: kSecClassGenericPassword,
                kSecAttrService as String: Self.service,
                kSecAttrAccount as String: account,
                kSecAttrSynchronizable as String: true,
            ]
            if SecItemCopyMatching(syncedQuery as CFDictionary, nil) != errSecSuccess {
                var add = syncedQuery
                add[kSecValueData as String] = data
                add[kSecAttrAccessible as String] = kSecAttrAccessibleAfterFirstUnlock
                let added = SecItemAdd(add as CFDictionary, nil)
                guard added == errSecSuccess else { return }
            }
            let localQuery: [String: Any] = [
                kSecClass as String: kSecClassGenericPassword,
                kSecAttrService as String: Self.service,
                kSecAttrAccount as String: account,
                kSecAttrSynchronizable as String: false,
            ]
            SecItemDelete(localQuery as CFDictionary)
        }
        defaults.set(true, forKey: syncedKey)
    }
}
