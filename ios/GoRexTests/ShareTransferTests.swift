import Foundation
import XCTest

/// Unit tests for GoRexShare transfer primitives (docs/IOS-044-share-extension.md).
nonisolated final class ShareTransferTests: XCTestCase {
    private func tempStore() -> (ShareStore, URL) {
        let root = FileManager.default.temporaryDirectory
            .appending(path: "share-tests-\(UUID().uuidString)", directoryHint: .isDirectory)
        return (ShareStore(root: root), root)
    }

    func testShareDeepLinkRoundTripAndValidation() throws {
        let id = UUID()
        let link = ShareDeepLink(id: id)
        XCTAssertEqual(ShareDeepLink(url: link.url), link)
        XCTAssertEqual(
            ShareDeepLink(url: try XCTUnwrap(URL(string: "REXGO://share?id=\(id.uuidString.lowercased())"))),
            link
        )
        for bad in [
            "rexgo://share",
            "rexgo://share?id=",
            "rexgo://share?id=not-a-uuid",
            "rexgo://open?id=\(id.uuidString)",
            "https://share?id=\(id.uuidString)",
        ] {
            XCTAssertNil(ShareDeepLink(url: try XCTUnwrap(URL(string: bad))), bad)
        }
    }

    func testSanitizeFileName() {
        XCTAssertEqual(ShareStore.sanitizeFileName("handoff.md"), "handoff.md")
        XCTAssertEqual(ShareStore.sanitizeFileName("../secret.txt"), ".._secret.txt")
        XCTAssertEqual(ShareStore.sanitizeFileName("a/b\\c.png"), "a_b_c.png")
        XCTAssertEqual(ShareStore.sanitizeFileName(".."), "File")
        XCTAssertEqual(ShareStore.sanitizeFileName("   "), "File")
        XCTAssertEqual(ShareStore.sanitizeFileName(nil, fallback: "Photo.JPG"), "Photo.JPG")
    }

    func testManifestRoundTripAndPathTraversalRejection() throws {
        let (store, root) = tempStore()
        defer { try? FileManager.default.removeItem(at: root) }

        let id = UUID()
        let hostID = UUID()
        let good = ShareManifest(
            created: Date(timeIntervalSince1970: 1_800_000_000),
            target: .init(host: hostID, session: "s1", block: "b1"),
            mode: .compose,
            text: "Review this handoff",
            items: [
                .init(kind: .file, relativePath: "files/0/handoff.md", name: "handoff.md", uti: "net.daringfireball.markdown", size: 42),
            ]
        )
        try store.write(good, id: id)
        XCTAssertEqual(store.read(id: id), good)
        XCTAssertNotNil(store.resolveFileURL(id: id, relativePath: "files/0/handoff.md"))

        // Reject paths escaping `<id>/files/`.
        XCTAssertNil(store.resolveFileURL(id: id, relativePath: "../manifest.json"))
        XCTAssertNil(store.resolveFileURL(id: id, relativePath: "files/../../escape.txt"))
        XCTAssertNil(store.resolveFileURL(id: id, relativePath: "/etc/passwd"))
        XCTAssertNil(store.resolveFileURL(id: id, relativePath: "manifest.json"))

        let badID = UUID()
        let bad = ShareManifest(
            created: Date(timeIntervalSince1970: 1_800_000_000),
            target: nil,
            mode: .compose,
            text: nil,
            items: [
                .init(kind: .file, relativePath: "files/../../evil.sh", name: "evil.sh", uti: nil, size: 10),
            ]
        )
        try store.write(bad, id: badID)
        XCTAssertNil(store.read(id: badID), "manifest with escaping relativePath must be rejected")
    }

    func testSweepExpiredRemovesOldTransfersOnly() throws {
        let (store, root) = tempStore()
        defer { try? FileManager.default.removeItem(at: root) }

        let oldID = UUID()
        let freshID = UUID()
        let now = Date(timeIntervalSince1970: 1_800_100_000)

        let manifest = ShareManifest(created: now, target: nil, mode: .compose, text: "hi", items: [])
        try store.write(manifest, id: oldID)
        try store.write(manifest, id: freshID)

        let oldDir = try XCTUnwrap(store.transferDirectory(id: oldID))
        let freshDir = try XCTUnwrap(store.transferDirectory(id: freshID))
        let expiredDate = now.addingTimeInterval(-(ShareStore.ttl + 60))
        try FileManager.default.setAttributes([.modificationDate: expiredDate], ofItemAtPath: oldDir.path)
        try FileManager.default.setAttributes([.modificationDate: now], ofItemAtPath: freshDir.path)

        store.sweepExpired(now: now)
        XCTAssertNil(store.read(id: oldID))
        XCTAssertNotNil(store.read(id: freshID))
    }

    func testShareRecentsStoresAndCaps() throws {
        let suite = "dev.gorex.tests.recents.\(UUID().uuidString)"
        let ud = try XCTUnwrap(UserDefaults(suiteName: suite))
        defer { ud.removePersistentDomain(forName: suite) }

        let host = UUID()
        let t1 = Date(timeIntervalSince1970: 1_800_000_100)
        let t2 = Date(timeIntervalSince1970: 1_800_000_200)
        ShareRecents.record(host: host, session: "s", block: "b1", at: t1, defaults: ud)
        ShareRecents.record(host: host, session: "s", block: "b2", at: t2, defaults: ud)

        let loaded = ShareRecents.load(defaults: ud)
        XCTAssertEqual(loaded[ShareRecents.compositeKey(host: host, session: "s", block: "b1")], t1)
        XCTAssertEqual(loaded[ShareRecents.compositeKey(host: host, session: "s", block: "b2")], t2)
    }
}
