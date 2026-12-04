import Foundation

/// Deep link that hands a staged share transfer from GoRexShare to Rex Go:
/// `rexgo://share?id=<UUID>` (docs/IOS-044-share-extension.md).
nonisolated struct ShareDeepLink: Equatable, Sendable {
    let id: UUID

    init(id: UUID) {
        self.id = id
    }

    init?(url: URL) {
        guard let c = URLComponents(url: url, resolvingAgainstBaseURL: false),
              c.scheme?.lowercased() == "rexgo",
              c.host?.lowercased() == "share",
              let raw = c.queryItems?.first(where: { $0.name == "id" })?.value,
              let id = UUID(uuidString: raw)
        else { return nil }
        self.id = id
    }

    var url: URL {
        var c = URLComponents()
        c.scheme = "rexgo"
        c.host = "share"
        c.queryItems = [.init(name: "id", value: id.uuidString)]
        return c.url!
    }
}

/// Versioned manifest written by GoRexShare into `<App Group>/share/<id>/manifest.json`
/// and consumed by the main app (docs/IOS-044-share-extension.md).
nonisolated struct ShareManifest: Codable, Equatable, Sendable {
    static let format = 1

    enum Mode: String, Codable, Equatable, Sendable {
        case compose
        case send
    }

    enum ItemKind: String, Codable, Equatable, Sendable {
        case image
        case file
    }

    struct Target: Codable, Equatable, Sendable {
        var host: UUID
        var session: String
        var block: String
    }

    struct Item: Codable, Equatable, Sendable {
        var kind: ItemKind
        /// Path relative to the transfer directory; must stay under `files/`.
        var relativePath: String
        var name: String
        var uti: String?
        var size: Int64
    }

    var v: Int = Self.format
    var created: Date
    /// Chosen terminal target, or nil to open the live picker in the main app.
    var target: Target?
    var mode: Mode
    var text: String?
    var items: [Item]

    var hasFiles: Bool { !items.isEmpty }
}

/// Manages `<App Group>/share/` staging directories, path validation, and 24 h cleanup.
nonisolated struct ShareStore: Sendable {
    static let maxItems = 10
    static let maxFileBytes: Int64 = 100 * 1024 * 1024
    static let maxTotalBytes: Int64 = 200 * 1024 * 1024
    static let ttl: TimeInterval = 24 * 3600

    static let shared = ShareStore(root: Self.defaultRoot)

    let root: URL?

    init(root: URL?) {
        self.root = root
    }

    static var defaultRoot: URL? {
        FileManager.default.containerURL(forSecurityApplicationGroupIdentifier: WidgetSnapshot.group)?
            .appending(path: "share", directoryHint: .isDirectory)
    }

    func transferDirectory(id: UUID) -> URL? {
        root?.appending(path: id.uuidString, directoryHint: .isDirectory)
    }

    func filesDirectory(id: UUID) -> URL? {
        transferDirectory(id: id)?.appending(path: "files", directoryHint: .isDirectory)
    }

    func manifestURL(id: UUID) -> URL? {
        transferDirectory(id: id)?.appending(path: "manifest.json", directoryHint: .notDirectory)
    }

    /// Sanitizes an untrusted filename from another app so it cannot traverse directories.
    static func sanitizeFileName(_ raw: String?, fallback: String = "File") -> String {
        let trimmed = (raw ?? "")
            .trimmingCharacters(in: .whitespacesAndNewlines)
            .replacingOccurrences(of: "/", with: "_")
            .replacingOccurrences(of: "\\", with: "_")
            .replacingOccurrences(of: "\0", with: "")
        let cleaned = trimmed.filter { !$0.isNewline }
        if cleaned.isEmpty || cleaned == "." || cleaned == ".." {
            return fallback
        }
        return cleaned
    }

    /// Resolves `relativePath` under `<transfer-id>/files/` and rejects any traversal outside it.
    func resolveFileURL(id: UUID, relativePath: String) -> URL? {
        guard let dir = transferDirectory(id: id)?.standardizedFileURL,
              let filesDir = filesDirectory(id: id)?.standardizedFileURL,
              !relativePath.isEmpty,
              !relativePath.hasPrefix("/")
        else { return nil }
        let candidate = dir.appending(path: relativePath).standardizedFileURL
        let prefix = filesDir.path(percentEncoded: false)
        let prefixWithSlash = prefix.hasSuffix("/") ? prefix : prefix + "/"
        guard candidate.path(percentEncoded: false).hasPrefix(prefixWithSlash) else { return nil }
        return candidate
    }

    func write(_ manifest: ShareManifest, id: UUID) throws {
        guard let url = manifestURL(id: id) else {
            throw CocoaError(.fileNoSuchFile)
        }
        try FileManager.default.createDirectory(at: url.deletingLastPathComponent(), withIntermediateDirectories: true)
        let encoder = JSONEncoder()
        encoder.dateEncodingStrategy = .iso8601
        encoder.outputFormatting = .sortedKeys
        let data = try encoder.encode(manifest)
        try data.write(to: url, options: [.atomic, .completeFileProtectionUntilFirstUserAuthentication])
    }

    func read(id: UUID) -> ShareManifest? {
        guard let url = manifestURL(id: id),
              let data = try? Data(contentsOf: url)
        else { return nil }
        struct Format: Decodable { var v: Int }
        let decoder = JSONDecoder()
        decoder.dateDecodingStrategy = .iso8601
        guard (try? decoder.decode(Format.self, from: data))?.v == ShareManifest.format,
              let manifest = try? decoder.decode(ShareManifest.self, from: data)
        else { return nil }
        // Validate every item's relative path stays under files/.
        for item in manifest.items {
            guard resolveFileURL(id: id, relativePath: item.relativePath) != nil else { return nil }
        }
        return manifest
    }

    func remove(id: UUID) {
        guard let dir = transferDirectory(id: id) else { return }
        try? FileManager.default.removeItem(at: dir)
    }

    /// Lists unconsumed transfer IDs sorted oldest-first (used as foreground fallback
    /// if iOS blocked `UIApplication.open` from the Share Extension).
    func pendingIDs() -> [UUID] {
        guard let root,
              let entries = try? FileManager.default.contentsOfDirectory(
                  at: root,
                  includingPropertiesForKeys: [.creationDateKey],
                  options: [.skipsHiddenFiles]
              )
        else { return [] }
        let paired: [(UUID, Date)] = entries.compactMap { url in
            guard let id = UUID(uuidString: url.lastPathComponent),
                  let manifest = read(id: id)
            else { return nil }
            return (id, manifest.created)
        }
        return paired.sorted { $0.1 < $1.1 }.map(\.0)
    }

    /// Removes transfer directories older than `ttl` (24 h by default).
    func sweepExpired(now: Date = Date()) {
        guard let root,
              let entries = try? FileManager.default.contentsOfDirectory(
                  at: root,
                  includingPropertiesForKeys: [.contentModificationDateKey, .creationDateKey],
                  options: [.skipsHiddenFiles]
              )
        else { return }
        for url in entries {
            let values = try? url.resourceValues(forKeys: [.contentModificationDateKey, .creationDateKey])
            let date = values?.contentModificationDate ?? values?.creationDate ?? .distantPast
            if now.timeIntervalSince(date) >= Self.ttl {
                try? FileManager.default.removeItem(at: url)
            }
        }
    }
}

/// Tracks recently used terminal windows in the shared App Group defaults so
/// GoRexShare can pin Recent sessions at the top of its picker.
nonisolated enum ShareRecents {
    private static let key = "share.recents.v1"
    private static let maxEntries = 50

    private static var defaults: UserDefaults? {
        UserDefaults(suiteName: WidgetSnapshot.group)
    }

    static func compositeKey(host: UUID, session: String, block: String) -> String {
        "\(host.uuidString)|\(session)|\(block)"
    }

    static func record(host: UUID, session: String, block: String, at date: Date = Date(), defaults: UserDefaults? = nil) {
        guard let ud = defaults ?? self.defaults else { return }
        var map = load(defaults: ud)
        map[compositeKey(host: host, session: session, block: block)] = date
        if map.count > maxEntries {
            let keep = map.sorted { $0.value > $1.value }.prefix(maxEntries)
            map = Dictionary(uniqueKeysWithValues: keep.map { ($0.key, $0.value) })
        }
        let raw = map.mapValues { $0.timeIntervalSince1970 }
        ud.set(raw, forKey: key)
    }

    static func load(defaults: UserDefaults? = nil) -> [String: Date] {
        guard let ud = defaults ?? self.defaults,
              let raw = ud.dictionary(forKey: key) as? [String: TimeInterval]
        else { return [:] }
        return raw.mapValues { Date(timeIntervalSince1970: $0) }
    }
}
