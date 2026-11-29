import Foundation
import Security

/// Tailcat secret addresses (containing the server PSK), stored apart from
/// iCloud Key-Value Store (docs/IOS-039-icloud-hosts-sync.md).
protocol TailcatSecrets: AnyObject {
    func address(for host: UUID) -> String?
    /// Keeps the host's tailcat address; nil or empty forgets it.
    func set(_ address: String?, for host: UUID)
}

/// Tailcat addresses in iCloud Keychain: service dev.gorex.ios.tailcat-address,
/// account the lowercased host UUID.
final class KeychainTailcatSecrets: TailcatSecrets {
    static let service = "dev.gorex.ios.tailcat-address"

    private func item(_ host: UUID) -> [String: Any] {
        [kSecClass as String: kSecClassGenericPassword,
         kSecAttrService as String: Self.service,
         kSecAttrAccount as String: host.uuidString.lowercased()]
    }

    func address(for host: UUID) -> String? {
        var q = item(host)
        q[kSecReturnData as String] = true
        q[kSecMatchLimit as String] = kSecMatchLimitOne
        q[kSecAttrSynchronizable as String] = kSecAttrSynchronizableAny
        var out: CFTypeRef?
        guard SecItemCopyMatching(q as CFDictionary, &out) == errSecSuccess, let d = out as? Data else { return nil }
        return String(data: d, encoding: .utf8)
    }

    func set(_ address: String?, for host: UUID) {
        store(address, for: host)
    }

    @discardableResult
    func store(_ address: String?, for host: UUID) -> OSStatus {
        var any = item(host)
        any[kSecAttrSynchronizable as String] = kSecAttrSynchronizableAny
        guard let address, !address.isEmpty else {
            let deleted = SecItemDelete(any as CFDictionary)
            return deleted == errSecItemNotFound ? errSecSuccess : deleted
        }
        let data = Data(address.utf8)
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
}

/// Non-secret SSH fields synced across devices (keyID is omitted because
/// SSHKeyStore is device-local).
struct CloudSSH: Codable, Equatable {
    var user: String
    var host: String
    var port: Int
    var socket: String?
    var tcp: String?
    var hostKey: String?

    init(_ ssh: HostConfig.SSH) {
        self.user = ssh.user
        self.host = ssh.host
        self.port = ssh.port
        self.socket = ssh.socket
        self.tcp = ssh.tcp
        self.hostKey = ssh.hostKey
    }

    func toHostSSH(preservingKeyID keyID: UUID?) -> HostConfig.SSH {
        HostConfig.SSH(user: user, host: host, port: port, socket: socket, tcp: tcp, hostKey: hostKey, keyID: keyID)
    }
}

/// A per-host record stored in NSUbiquitousKeyValueStore under `host.<uuid>`.
/// Never holds `tailcat.address` or `lanToken`.
struct CloudHostRecord: Codable, Equatable {
    var version: Int = 1
    var updatedAt: Double?
    var deletedAt: Double?
    var name: String?
    var url: URL?
    var desktop: Bool?
    var icon: String?
    var command: String?
    var transport: HostConfig.Transport?
    /// Machine display name for a tailcat host; the secret address lives in
    /// KeychainTailcatSecrets.
    var tailcatMachine: String?
    var ssh: CloudSSH?

    var isTombstone: Bool { deletedAt != nil }
    var timestamp: Double { deletedAt ?? updatedAt ?? 0 }

    init(config: HostConfig, updatedAt: Double) {
        self.version = 1
        self.updatedAt = updatedAt
        self.deletedAt = nil
        self.name = config.name
        self.url = config.url
        self.desktop = config.desktop
        self.icon = config.icon
        self.command = config.command
        self.transport = config.transport
        self.tailcatMachine = config.tailcat?.machine
        self.ssh = config.ssh.map(CloudSSH.init)
    }

    init(deletedAt: Double) {
        self.version = 1
        self.deletedAt = deletedAt
    }

    func toHostConfig(id: UUID, existing: HostConfig?, tailcatAddress: String?, lanToken: String?) -> HostConfig? {
        guard !isTombstone, let name, let url else { return nil }
        let tailcat: HostConfig.Tailcat? = tailcatMachine.map { machine in
            HostConfig.Tailcat(address: tailcatAddress ?? existing?.tailcat?.address ?? "", machine: machine)
        }
        let hostSSH = ssh?.toHostSSH(preservingKeyID: existing?.ssh?.keyID)
        var config = HostConfig(
            id: id,
            name: name,
            url: url,
            desktop: desktop ?? false,
            icon: icon,
            command: command,
            transport: transport,
            tailcat: tailcat,
            ssh: hostSSH,
            demo: nil
        )
        if config.sendsToken {
            config.lanToken = lanToken ?? existing?.lanToken
        }
        return config
    }
}

/// Synced order of real host UUIDs stored under `hosts.order`.
struct CloudOrderRecord: Codable, Equatable {
    var updatedAt: Double
    var ids: [String]
}

/// Mirrors HostStore's real hosts with NSUbiquitousKeyValueStore and iCloud
/// Keychain (docs/IOS-039-icloud-hosts-sync.md).
final class CloudHosts {
    static let shared = CloudHosts()
    static let hostPrefix = "host."
    static let orderKey = "hosts.order"
    static let tombstoneTTL: TimeInterval = 30 * 24 * 60 * 60
    static let settle = Duration.milliseconds(1500)

    private static let timesKey = "cloudHostTimes"
    private static let orderTimeKey = "cloudHostsOrderTime"

    enum LocalChange {
        case upsert(HostConfig)
        case remove(UUID)
        case reorder([UUID])
    }

    private let cloud: CloudStore
    private let secrets: TailcatSecrets
    private let tokens: LANTokens
    private let defaults: UserDefaults
    private let now: () -> Date

    private weak var store: HostStore?
    private var started = false
    private var applyingCloud = false
    private var pending: Task<Void, Never>?
    private var dirtyUpserts: [UUID: HostConfig] = [:]
    private var dirtyDeletes: Set<UUID> = []
    private var dirtyOrder: [UUID]?
    private var hostTimes: [String: Double] = [:]
    private var orderTime: Double = 0

    init(
        cloud: CloudStore = NSUbiquitousKeyValueStore.default,
        secrets: TailcatSecrets = KeychainTailcatSecrets(),
        tokens: LANTokens = KeychainLANTokens(),
        defaults: UserDefaults = .standard,
        now: @escaping () -> Date = { .now }
    ) {
        self.cloud = cloud
        self.secrets = secrets
        self.tokens = tokens
        self.defaults = defaults
        self.now = now
    }

    /// Attaches to HostStore, reconciles with iCloud once, and follows both
    /// local edits and external iCloud notifications.
    func start(_ store: HostStore) {
        guard !started else { return }
        started = true
        self.store = store
        loadTimes()
        store.onLocalChange = { [weak self] change in
            self?.localChanged(change)
        }
        _ = cloud.synchronize()
        reconcileAll()
        NotificationCenter.default.addObserver(
            forName: NSUbiquitousKeyValueStore.didChangeExternallyNotification,
            object: nil,
            queue: .main
        ) { [weak self] n in
            let keys = n.userInfo?[NSUbiquitousKeyValueStoreChangedKeysKey] as? [String] ?? []
            let reason = n.userInfo?[NSUbiquitousKeyValueStoreChangeReasonKey] as? Int
            MainActor.assumeIsolated { self?.cloudChanged(keys: keys, reason: reason) }
        }
    }

    /// Re-reads iCloud Keychain secrets for hosts whose tailcat address or LAN
    /// token was missing when the KV record arrived (for example on foreground
    /// or after device unlock).
    func refreshSecrets() {
        guard let store else { return }
        applyingCloud = true
        defer { applyingCloud = false }
        for h in store.hosts where !h.isDemo {
            var updated = h.config
            var changed = false
            if let tc = updated.tailcat {
                if tc.address.isEmpty, let addr = secrets.address(for: h.id), !addr.isEmpty {
                    updated.tailcat = HostConfig.Tailcat(address: addr, machine: tc.machine)
                    changed = true
                } else if !tc.address.isEmpty, secrets.address(for: h.id) != tc.address {
                    // Retry pushing a tailcat secret missed while the Keychain was locked.
                    secrets.set(tc.address, for: h.id)
                }
            }
            if updated.sendsToken, (updated.lanToken ?? "").isEmpty,
               let tok = tokens.token(for: h.id), !tok.isEmpty {
                updated.lanToken = tok
                changed = true
            }
            if changed {
                store.applyCloudUpsert(updated)
            }
        }
    }

    /// Handles an external iCloud KV Store notification.
    func cloudChanged(keys changed: [String], reason: Int?) {
        guard store != nil else { return }
        if reason == nil || reason == NSUbiquitousKeyValueStoreServerChange {
            var orderChanged = false
            for key in changed {
                if key == Self.orderKey {
                    orderChanged = true
                } else if let id = Self.hostID(from: key) {
                    applyCloudHost(id: id)
                }
            }
            if orderChanged { applyCloudOrder() }
        } else {
            reconcileAll()
        }
    }

    /// Records a local mutation from HostStore and schedules a debounced KV push.
    func localChanged(_ change: LocalChange) {
        guard !applyingCloud else { return }
        let ts = now().timeIntervalSince1970
        switch change {
        case .upsert(let config):
            guard config.demo != true else { return }
            let idKey = Self.idKey(config.id)
            hostTimes[idKey] = max(ts, (hostTimes[idKey] ?? 0) + 0.001)
            saveTimes()
            if let addr = config.tailcat?.address, !addr.isEmpty {
                secrets.set(addr, for: config.id)
            }
            dirtyDeletes.remove(config.id)
            dirtyUpserts[config.id] = config
        case .remove(let id):
            let idKey = Self.idKey(id)
            hostTimes[idKey] = max(ts, (hostTimes[idKey] ?? 0) + 0.001)
            saveTimes()
            secrets.set(nil, for: id)
            dirtyUpserts.removeValue(forKey: id)
            dirtyDeletes.insert(id)
        case .reorder(let ids):
            orderTime = max(ts, orderTime + 0.001)
            saveTimes()
            dirtyOrder = ids
        }
        scheduleFlush()
    }

    /// Sends any pending KV Store writes immediately and prunes expired tombstones.
    func flush() {
        pending?.cancel()
        pending = nil
        let upserts = dirtyUpserts
        let deletes = dirtyDeletes
        let order = dirtyOrder
        dirtyUpserts.removeAll()
        dirtyDeletes.removeAll()
        dirtyOrder = nil

        for (id, config) in upserts {
            let ts = hostTimes[Self.idKey(id)] ?? now().timeIntervalSince1970
            pushHost(config, updatedAt: ts)
        }
        for id in deletes {
            let ts = hostTimes[Self.idKey(id)] ?? now().timeIntervalSince1970
            pushTombstone(id: id, deletedAt: ts)
        }
        if let order {
            pushOrder(order, updatedAt: orderTime)
        }
        pruneExpiredTombstones()
    }

    // MARK: - Reconciliation

    private func reconcileAll() {
        guard let store else { return }
        let rep = cloud.dictionaryRepresentation
        var cloudIDs: Set<UUID> = []
        for key in rep.keys {
            if let id = Self.hostID(from: key) {
                cloudIDs.insert(id)
            }
        }
        for id in cloudIDs {
            applyCloudHost(id: id)
        }
        // Push local real hosts missing from the cloud (or newer locally).
        let ts = now().timeIntervalSince1970
        for h in store.hosts where !h.isDemo {
            let id = h.id
            if !cloudIDs.contains(id) {
                let idKey = Self.idKey(id)
                let t = hostTimes[idKey] ?? ts
                hostTimes[idKey] = t
                if let addr = h.config.tailcat?.address, !addr.isEmpty {
                    secrets.set(addr, for: id)
                }
                pushHost(h.config, updatedAt: t)
            }
        }
        saveTimes()
        if rep[Self.orderKey] != nil {
            applyCloudOrder()
        } else {
            let ids = store.hosts.filter { !$0.isDemo }.map(\.id)
            if !ids.isEmpty {
                let t = orderTime > 0 ? orderTime : ts
                orderTime = t
                saveTimes()
                pushOrder(ids, updatedAt: t)
            }
        }
        pruneExpiredTombstones()
    }

    private func applyCloudHost(id: UUID) {
        guard let store else { return }
        let key = Self.cloudKey(for: id)
        guard let data = cloud.object(forKey: key) as? Data,
              let record = try? JSONDecoder().decode(CloudHostRecord.self, from: data) else {
            return
        }
        let idKey = Self.idKey(id)
        let localTime = hostTimes[idKey] ?? 0
        let existing = store.host(id)?.config

        if record.isTombstone {
            guard record.timestamp > localTime else {
                // Local edit is newer than the cloud tombstone: revive in cloud.
                if let existing, existing.demo != true {
                    pushHost(existing, updatedAt: localTime)
                }
                return
            }
            hostTimes[idKey] = record.timestamp
            saveTimes()
            guard existing != nil else { return }
            applyingCloud = true
            store.applyCloudRemove(id)
            applyingCloud = false
            return
        }

        if localTime > record.timestamp {
            // Local state (edit or deletion) is newer than the cloud record.
            if let existing, existing.demo != true {
                pushHost(existing, updatedAt: localTime)
            } else if existing == nil {
                pushTombstone(id: id, deletedAt: localTime)
            }
            return
        }

        let tailcatAddr = record.tailcatMachine != nil ? secrets.address(for: id) : nil
        let lanTok = tokens.token(for: id)
        guard let merged = record.toHostConfig(
            id: id,
            existing: existing,
            tailcatAddress: tailcatAddr,
            lanToken: lanTok
        ) else { return }

        hostTimes[idKey] = record.timestamp
        saveTimes()
        if existing != merged {
            applyingCloud = true
            store.applyCloudUpsert(merged)
            applyingCloud = false
            if merged.tailcat.map({ !$0.address.isEmpty }) == true {
                Task { [weak store] in await store?.introduceUnapprovedTailcatHosts() }
            }
        }
    }

    private func applyCloudOrder() {
        guard let store,
              let data = cloud.object(forKey: Self.orderKey) as? Data,
              let record = try? JSONDecoder().decode(CloudOrderRecord.self, from: data) else {
            return
        }
        guard record.updatedAt >= orderTime else {
            let ids = store.hosts.filter { !$0.isDemo }.map(\.id)
            if !ids.isEmpty { pushOrder(ids, updatedAt: orderTime) }
            return
        }
        orderTime = record.updatedAt
        saveTimes()
        let cloudOrder = record.ids.compactMap(UUID.init(uuidString:))
        applyingCloud = true
        store.applyCloudOrder(cloudOrder)
        applyingCloud = false
    }

    // MARK: - Cloud Writes

    private func pushHost(_ config: HostConfig, updatedAt: Double) {
        let record = CloudHostRecord(config: config, updatedAt: updatedAt)
        guard let data = try? JSONEncoder().encode(record) else { return }
        cloud.set(data, forKey: Self.cloudKey(for: config.id))
    }

    private func pushTombstone(id: UUID, deletedAt: Double) {
        let record = CloudHostRecord(deletedAt: deletedAt)
        guard let data = try? JSONEncoder().encode(record) else { return }
        cloud.set(data, forKey: Self.cloudKey(for: id))
    }

    private func pushOrder(_ ids: [UUID], updatedAt: Double) {
        let record = CloudOrderRecord(updatedAt: updatedAt, ids: ids.map { Self.idKey($0) })
        guard let data = try? JSONEncoder().encode(record) else { return }
        cloud.set(data, forKey: Self.orderKey)
    }

    private func pruneExpiredTombstones() {
        let cutoff = now().timeIntervalSince1970 - Self.tombstoneTTL
        for (key, value) in cloud.dictionaryRepresentation where key.hasPrefix(Self.hostPrefix) {
            guard let data = value as? Data,
                  let record = try? JSONDecoder().decode(CloudHostRecord.self, from: data),
                  let deletedAt = record.deletedAt,
                  deletedAt < cutoff else { continue }
            cloud.removeObject(forKey: key)
        }
    }

    private func scheduleFlush() {
        pending?.cancel()
        pending = Task { [weak self] in
            try? await Task.sleep(for: Self.settle)
            guard !Task.isCancelled else { return }
            self?.flush()
        }
    }

    private func loadTimes() {
        hostTimes = defaults.dictionary(forKey: Self.timesKey) as? [String: Double] ?? [:]
        orderTime = defaults.double(forKey: Self.orderTimeKey)
    }

    private func saveTimes() {
        defaults.set(hostTimes, forKey: Self.timesKey)
        defaults.set(orderTime, forKey: Self.orderTimeKey)
    }

    static func cloudKey(for id: UUID) -> String {
        hostPrefix + idKey(id)
    }

    static func idKey(_ id: UUID) -> String {
        id.uuidString.lowercased()
    }

    static func hostID(from key: String) -> UUID? {
        guard key.hasPrefix(hostPrefix) else { return nil }
        return UUID(uuidString: String(key.dropFirst(hostPrefix.count)))
    }
}
