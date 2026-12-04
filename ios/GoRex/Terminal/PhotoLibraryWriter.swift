import Foundation
import Photos

/// Writes encoded image bytes to the system Photos library outside
/// `@MainActor` isolation.
///
/// `PHPhotoLibrary.performChanges(_:)` executes its change block on an internal
/// background dispatch queue. Under Swift 6 (`SWIFT_DEFAULT_ACTOR_ISOLATION =
/// MainActor`), a closure created inside a `@MainActor` function inherits
/// `@MainActor` isolation and traps in `_swift_task_checkIsolatedSwift` /
/// `_dispatch_assert_queue_fail` as soon as Photos invokes it off-main.
nonisolated enum PhotoLibraryWriter {
    static func save(data: Data) async throws {
        try await save(
            data: data,
            perform: { block in
                try await PHPhotoLibrary.shared().performChanges(block)
            },
            addResource: { bytes in
                let req = PHAssetCreationRequest.forAsset()
                req.addResource(with: .photo, data: bytes, options: nil)
            }
        )
    }

    static func save(
        data: Data,
        perform: @Sendable (@escaping @Sendable () -> Void) async throws -> Void,
        addResource: @escaping @Sendable (Data) -> Void
    ) async throws {
        try await perform {
            addResource(data)
        }
    }
}
