import Foundation
import XCTest

/// Tailcat secret addresses in memory, for CloudHostsTests.
final class MemoryTailcatSecrets: TailcatSecrets {
    var addresses: [UUID: String] = [:]
    func address(for host: UUID) -> String? { addresses[host] }
    func set(_ address: String?, for host: UUID) {
        if let address, !address.isEmpty {
            addresses[host] = address
        } else {
            addresses.removeValue(forKey: host)
        }
    }
}

/// Remote Hosts iCloud sync tests (docs/IOS-039-icloud-hosts-sync.md).
nonisolated final class CloudHostsTests: XCTestCase {
    @MainActor private func makeDevice(
        cloud: FakeCloud,
        secrets: MemoryTailcatSecrets,
        tokens: MemoryLANTokens,
        clock: @escaping () -> Date
    ) -> (HostStore, CloudHosts) {
        let suite = "cloud-hosts-\(UUID().uuidString)"
        let defaults = UserDefaults(suiteName: suite)!
        addTeardownBlock { UserDefaults().removePersistentDomain(forName: suite) }
        let store = HostStore(tokens: tokens, defaults: defaults)
        addTeardownBlock {
            Task { @MainActor in store.hosts.forEach { $0.stop() } }
        }
        let sync = CloudHosts(cloud: cloud, secrets: secrets, tokens: tokens, defaults: defaults, now: clock)
        return (store, sync)
    }

    @MainActor func testConcurrentAddsMergeWithoutClobber() throws {
        var t = Date(timeIntervalSince1970: 1_700_000_000)
        let cloud = FakeCloud()
        let secrets = MemoryTailcatSecrets()
        let tokens = MemoryLANTokens()

        let (storeA, syncA) = makeDevice(cloud: cloud, secrets: secrets, tokens: tokens, clock: { t })
        let (storeB, syncB) = makeDevice(cloud: cloud, secrets: secrets, tokens: tokens, clock: { t })
        syncA.start(storeA)
        syncB.start(storeB)

        let hostA = try XCTUnwrap(HostConfig(pairing: "https://alice-mac.example.ts.net"))
        let hostB = try XCTUnwrap(HostConfig(pairing: "https://alice-linux.example.ts.net"))
        storeA.add(hostA)
        syncA.flush()
        t = t.addingTimeInterval(5)
        storeB.add(hostB)
        syncB.flush()

        syncA.cloudChanged(keys: [CloudHosts.cloudKey(for: hostB.id)], reason: NSUbiquitousKeyValueStoreServerChange)
        syncB.cloudChanged(keys: [CloudHosts.cloudKey(for: hostA.id)], reason: NSUbiquitousKeyValueStoreServerChange)

        XCTAssertEqual(Set(storeA.hosts.map(\.id)), Set([hostA.id, hostB.id]))
        XCTAssertEqual(Set(storeB.hosts.map(\.id)), Set([hostA.id, hostB.id]))
    }

    @MainActor func testTailcatSecretNeverEntersKVStore() throws {
        let now = Date(timeIntervalSince1970: 1_700_000_000)
        let cloud = FakeCloud()
        let secrets = MemoryTailcatSecrets()
        let tokens = MemoryLANTokens()

        let (storeA, syncA) = makeDevice(cloud: cloud, secrets: secrets, tokens: tokens, clock: { now })
        syncA.start(storeA)

        let secretAddr = "tc-secret-psk-example-0123456789"
        let tc = try XCTUnwrap(HostConfig(tailcat: "rexgo://tailcat?a=\(secretAddr)&n=alice-mac"))
        storeA.add(tc)
        syncA.flush()

        let rawData = try XCTUnwrap(cloud.values[CloudHosts.cloudKey(for: tc.id)] as? Data)
        let rawText = String(decoding: rawData, as: UTF8.self)
        XCTAssertFalse(rawText.contains(secretAddr), "tailcat address must not enter KV store: \(rawText)")
        XCTAssertEqual(secrets.addresses[tc.id], secretAddr)

        let (storeB, syncB) = makeDevice(cloud: cloud, secrets: secrets, tokens: tokens, clock: { now })
        syncB.start(storeB)
        let synced = try XCTUnwrap(storeB.host(tc.id)?.config)
        XCTAssertEqual(synced.tailcat?.machine, "alice-mac")
        XCTAssertEqual(synced.tailcat?.address, secretAddr)
    }

    @MainActor func testMissingTailcatSecretRecoversOnRefresh() throws {
        let now = Date(timeIntervalSince1970: 1_700_000_000)
        let cloud = FakeCloud()
        let secretsA = MemoryTailcatSecrets()
        let secretsB = MemoryTailcatSecrets()
        let tokens = MemoryLANTokens()

        let (storeA, syncA) = makeDevice(cloud: cloud, secrets: secretsA, tokens: tokens, clock: { now })
        syncA.start(storeA)
        let secretAddr = "tc-secret-delayed-keychain"
        let tc = try XCTUnwrap(HostConfig(tailcat: "rexgo://tailcat?a=\(secretAddr)&n=alice-mac"))
        storeA.add(tc)
        syncA.flush()

        // Device B receives KV before Keychain delivers the tailcat address.
        let (storeB, syncB) = makeDevice(cloud: cloud, secrets: secretsB, tokens: tokens, clock: { now })
        syncB.start(storeB)
        XCTAssertEqual(storeB.host(tc.id)?.config.tailcat?.machine, "alice-mac")
        XCTAssertEqual(storeB.host(tc.id)?.config.tailcat?.address, "")

        // Keychain sync arrives later; refreshSecrets populates it.
        secretsB.addresses[tc.id] = secretAddr
        syncB.refreshSecrets()
        XCTAssertEqual(storeB.host(tc.id)?.config.tailcat?.address, secretAddr)
    }

    @MainActor func testSSHPreservesLocalKeyID() throws {
        var t = Date(timeIntervalSince1970: 1_700_000_000)
        let cloud = FakeCloud()
        let secrets = MemoryTailcatSecrets()
        let tokens = MemoryLANTokens()

        let (storeA, syncA) = makeDevice(cloud: cloud, secrets: secrets, tokens: tokens, clock: { t })
        let (storeB, syncB) = makeDevice(cloud: cloud, secrets: secrets, tokens: tokens, clock: { t })
        syncA.start(storeA)
        syncB.start(storeB)

        let keyA = UUID()
        let keyB = UUID()
        var sshHost = try XCTUnwrap(HostConfig(ssh: "ssh://alice@alice-box.example.com:2222"))
        sshHost.ssh?.hostKey = "SHA256:exampleHostKeyFingerprint"
        sshHost.ssh?.keyID = keyA
        storeA.add(sshHost)
        syncA.flush()

        let rawData = try XCTUnwrap(cloud.values[CloudHosts.cloudKey(for: sshHost.id)] as? Data)
        let rawText = String(decoding: rawData, as: UTF8.self)
        XCTAssertFalse(rawText.contains(keyA.uuidString), "local keyID must not sync: \(rawText)")

        syncB.cloudChanged(keys: [CloudHosts.cloudKey(for: sshHost.id)], reason: NSUbiquitousKeyValueStoreServerChange)
        var bConfig = try XCTUnwrap(storeB.host(sshHost.id)?.config)
        XCTAssertNil(bConfig.ssh?.keyID)
        XCTAssertEqual(bConfig.ssh?.hostKey, "SHA256:exampleHostKeyFingerprint")

        // Device B assigns its own local keyID, then Device A renames the host.
        bConfig.ssh?.keyID = keyB
        storeB.update(bConfig)
        syncB.flush()

        t = t.addingTimeInterval(10)
        var renamed = sshHost
        renamed.name = "Alice Build Box"
        storeA.update(renamed)
        syncA.flush()

        syncB.cloudChanged(keys: [CloudHosts.cloudKey(for: sshHost.id)], reason: NSUbiquitousKeyValueStoreServerChange)
        let after = try XCTUnwrap(storeB.host(sshHost.id)?.config)
        XCTAssertEqual(after.name, "Alice Build Box")
        XCTAssertEqual(after.ssh?.keyID, keyB)
    }

    @MainActor func testTombstoneDeletesOnOtherDeviceAndPrunes() throws {
        var t = Date(timeIntervalSince1970: 1_700_000_000)
        let cloud = FakeCloud()
        let secrets = MemoryTailcatSecrets()
        let tokens = MemoryLANTokens()

        let (storeA, syncA) = makeDevice(cloud: cloud, secrets: secrets, tokens: tokens, clock: { t })
        let (storeB, syncB) = makeDevice(cloud: cloud, secrets: secrets, tokens: tokens, clock: { t })
        syncA.start(storeA)
        syncB.start(storeB)

        let tc = try XCTUnwrap(HostConfig(tailcat: "rexgo://tailcat?a=tc-del-secret&n=alice-mac"))
        storeA.add(tc)
        syncA.flush()
        syncB.cloudChanged(keys: [CloudHosts.cloudKey(for: tc.id)], reason: NSUbiquitousKeyValueStoreServerChange)
        XCTAssertNotNil(storeB.host(tc.id))

        t = t.addingTimeInterval(10)
        storeA.remove(tc.id)
        syncA.flush()
        XCTAssertNil(secrets.addresses[tc.id])

        syncB.cloudChanged(keys: [CloudHosts.cloudKey(for: tc.id)], reason: NSUbiquitousKeyValueStoreServerChange)
        XCTAssertNil(storeB.host(tc.id))
        XCTAssertNotNil(cloud.values[CloudHosts.cloudKey(for: tc.id)])

        // Advance past 30-day TTL and flush: expired tombstone is pruned.
        t = t.addingTimeInterval(CloudHosts.tombstoneTTL + 60)
        syncA.flush()
        XCTAssertNil(cloud.values[CloudHosts.cloudKey(for: tc.id)])
    }

    @MainActor func testNewerEditRevivesOlderTombstone() throws {
        var t = Date(timeIntervalSince1970: 1_700_000_000)
        let cloud = FakeCloud()
        let secrets = MemoryTailcatSecrets()
        let tokens = MemoryLANTokens()

        let (storeA, syncA) = makeDevice(cloud: cloud, secrets: secrets, tokens: tokens, clock: { t })
        let (storeB, syncB) = makeDevice(cloud: cloud, secrets: secrets, tokens: tokens, clock: { t })
        syncA.start(storeA)
        syncB.start(storeB)

        let h = try XCTUnwrap(HostConfig(pairing: "https://alice-mac.example.ts.net"))
        storeA.add(h)
        syncA.flush()
        syncB.cloudChanged(keys: [CloudHosts.cloudKey(for: h.id)], reason: NSUbiquitousKeyValueStoreServerChange)

        // Device A deletes at t + 5, Device B edits at t + 20.
        t = t.addingTimeInterval(5)
        storeA.remove(h.id)
        syncA.flush()

        t = t.addingTimeInterval(15)
        var edited = h
        edited.name = "Revived Mac"
        storeB.update(edited)

        // Device B receives the older tombstone; its newer edit wins and revives.
        syncB.cloudChanged(keys: [CloudHosts.cloudKey(for: h.id)], reason: NSUbiquitousKeyValueStoreServerChange)
        XCTAssertEqual(storeB.host(h.id)?.config.name, "Revived Mac")
        let revivedData = try XCTUnwrap(cloud.values[CloudHosts.cloudKey(for: h.id)] as? Data)
        let revived = try JSONDecoder().decode(CloudHostRecord.self, from: revivedData)
        XCTAssertFalse(revived.isTombstone)
        XCTAssertEqual(revived.name, "Revived Mac")
    }

    @MainActor func testNewerLocalDeleteRejectsOlderCloudRecord() throws {
        var t = Date(timeIntervalSince1970: 1_700_000_000)
        let cloud = FakeCloud()
        let secrets = MemoryTailcatSecrets()
        let tokens = MemoryLANTokens()

        let (storeA, syncA) = makeDevice(cloud: cloud, secrets: secrets, tokens: tokens, clock: { t })
        syncA.start(storeA)

        let h = try XCTUnwrap(HostConfig(pairing: "https://alice-mac.example.ts.net"))
        storeA.add(h)
        syncA.flush()

        // Delete locally at t + 10, but do not flush yet (settle window).
        t = t.addingTimeInterval(10)
        storeA.remove(h.id)
        XCTAssertNil(storeA.host(h.id))

        // An older active cloud record arrives before flush: must not resurrect.
        syncA.cloudChanged(keys: [CloudHosts.cloudKey(for: h.id)], reason: NSUbiquitousKeyValueStoreServerChange)
        XCTAssertNil(storeA.host(h.id))
        let cloudData = try XCTUnwrap(cloud.values[CloudHosts.cloudKey(for: h.id)] as? Data)
        let record = try JSONDecoder().decode(CloudHostRecord.self, from: cloudData)
        XCTAssertTrue(record.isTombstone)
    }

    @MainActor func testOrderSyncsAndKeepsLocalExtras() throws {
        var t = Date(timeIntervalSince1970: 1_700_000_000)
        let cloud = FakeCloud()
        let secrets = MemoryTailcatSecrets()
        let tokens = MemoryLANTokens()

        let (storeA, syncA) = makeDevice(cloud: cloud, secrets: secrets, tokens: tokens, clock: { t })
        let (storeB, syncB) = makeDevice(cloud: cloud, secrets: secrets, tokens: tokens, clock: { t })
        syncA.start(storeA)
        syncB.start(storeB)

        let h1 = try XCTUnwrap(HostConfig(pairing: "https://one.example.ts.net"))
        let h2 = try XCTUnwrap(HostConfig(pairing: "https://two.example.ts.net"))
        storeA.add(h1)
        storeA.add(h2)
        syncA.flush()

        syncB.cloudChanged(keys: [CloudHosts.cloudKey(for: h1.id), CloudHosts.cloudKey(for: h2.id), CloudHosts.orderKey], reason: NSUbiquitousKeyValueStoreServerChange)
        let localOnly = try XCTUnwrap(HostConfig(pairing: "https://local.example.ts.net"))
        storeB.add(localOnly)

        t = t.addingTimeInterval(10)
        storeA.move(toOrder: [h2.id, h1.id])
        syncA.flush()

        syncB.cloudChanged(keys: [CloudHosts.orderKey], reason: NSUbiquitousKeyValueStoreServerChange)
        XCTAssertEqual(storeB.hosts.map(\.id), [h2.id, h1.id, localOnly.id])
    }

    @MainActor func testDemoHostNeverSyncs() {
        let now = Date(timeIntervalSince1970: 1_700_000_000)
        let cloud = FakeCloud()
        let secrets = MemoryTailcatSecrets()
        let tokens = MemoryLANTokens()

        let (store, sync) = makeDevice(cloud: cloud, secrets: secrets, tokens: tokens, clock: { now })
        sync.start(store)
        store.enterDemo()
        sync.flush()
        XCTAssertTrue(cloud.values.isEmpty)
        store.exitDemo()
        sync.flush()
        XCTAssertTrue(cloud.values.isEmpty)
    }

    @MainActor func testLANTokenSyncsViaTokensStoreNotKV() throws {
        let now = Date(timeIntervalSince1970: 1_700_000_000)
        let cloud = FakeCloud()
        let secrets = MemoryTailcatSecrets()
        let tokens = MemoryLANTokens()

        let (storeA, syncA) = makeDevice(cloud: cloud, secrets: secrets, tokens: tokens, clock: { now })
        syncA.start(storeA)

        let tok = "test-lan-token-0123456789abcdef"
        let lan = try XCTUnwrap(HostConfig(pairing: "http://192.0.2.10:7297/#k=\(tok)"))
        storeA.add(lan)
        syncA.flush()

        let rawData = try XCTUnwrap(cloud.values[CloudHosts.cloudKey(for: lan.id)] as? Data)
        let rawText = String(decoding: rawData, as: UTF8.self)
        XCTAssertFalse(rawText.contains(tok), "lanToken must not enter KV store: \(rawText)")

        let (storeB, syncB) = makeDevice(cloud: cloud, secrets: secrets, tokens: tokens, clock: { now })
        syncB.start(storeB)
        XCTAssertEqual(storeB.host(lan.id)?.config.lanToken, tok)
    }

    @MainActor func testReapprovePolicyNeverRemovesSyncedHost() {
        // Fresh QR scan removes unapproved host on cancel/timeout.
        XCTAssertTrue(HostConfig.shouldRemoveUnapprovedHost(reapprove: false, kept: false, online: false))
        XCTAssertFalse(HostConfig.shouldRemoveUnapprovedHost(reapprove: false, kept: true, online: false))
        XCTAssertFalse(HostConfig.shouldRemoveUnapprovedHost(reapprove: false, kept: false, online: true))
        // Re-approving a synced host NEVER removes it on cancel/timeout.
        XCTAssertFalse(HostConfig.shouldRemoveUnapprovedHost(reapprove: true, kept: false, online: false))
        XCTAssertFalse(HostConfig.shouldRemoveUnapprovedHost(reapprove: true, kept: true, online: false))
        XCTAssertFalse(HostConfig.shouldRemoveUnapprovedHost(reapprove: true, kept: false, online: true))
    }

    @MainActor func testSyncedTailcatHostNeedsApprovalWhileLocalAddDoesNot() throws {
        let now = Date(timeIntervalSince1970: 1_700_000_000)
        let cloud = FakeCloud()
        let secrets = MemoryTailcatSecrets()
        let tokens = MemoryLANTokens()

        let (storeA, syncA) = makeDevice(cloud: cloud, secrets: secrets, tokens: tokens, clock: { now })
        syncA.start(storeA)
        let tc = try XCTUnwrap(HostConfig(tailcat: "rexgo://tailcat?a=tc-secret-approval-test&n=alice-mac"))
        storeA.add(tc)
        syncA.flush()

        // Device A added the host locally: already approved here.
        XCTAssertEqual(storeA.host(tc.id)?.needsTailcatApproval, false)

        // Device B receives the host via iCloud: needs approval until it connects.
        let (storeB, syncB) = makeDevice(cloud: cloud, secrets: secrets, tokens: tokens, clock: { now })
        syncB.start(storeB)
        XCTAssertEqual(storeB.host(tc.id)?.needsTailcatApproval, true)
    }

    @MainActor func testTailscaleAutoIntroductionApprovesSyncedTailcatHost() async throws {
        let now = Date(timeIntervalSince1970: 1_700_000_000)
        let cloud = FakeCloud()
        let secrets = MemoryTailcatSecrets()
        let tokens = MemoryLANTokens()

        let (storeA, syncA) = makeDevice(cloud: cloud, secrets: secrets, tokens: tokens, clock: { now })
        syncA.start(storeA)
        let tcMatch = try XCTUnwrap(HostConfig(tailcat: "rexgo://tailcat?a=tc-intro-match&n=alice-mac"))
        let tcOther = try XCTUnwrap(HostConfig(tailcat: "rexgo://tailcat?a=tc-intro-other&n=alice-linux"))
        storeA.add(tcMatch)
        storeA.add(tcOther)
        syncA.flush()

        let (storeB, syncB) = makeDevice(cloud: cloud, secrets: secrets, tokens: tokens, clock: { now })
        syncB.start(storeB)
        XCTAssertEqual(storeB.host(tcMatch.id)?.needsTailcatApproval, true)
        XCTAssertEqual(storeB.host(tcOther.id)?.needsTailcatApproval, true)

        let prev = Host.tailcatIntroduce
        defer { Host.tailcatIntroduce = prev }
        Host.tailcatIntroduce = { addr in addr == "tc-intro-match" }

        await storeB.introduceUnapprovedTailcatHosts()
        XCTAssertEqual(storeB.host(tcMatch.id)?.needsTailcatApproval, false)
        XCTAssertEqual(storeB.host(tcOther.id)?.needsTailcatApproval, true)
    }
}
