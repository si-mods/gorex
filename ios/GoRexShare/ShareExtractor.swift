import Foundation
import UIKit
import UniformTypeIdentifiers

/// Extracted payload staged into `<App Group>/share/<id>/files/` before the user
/// picks a target session (docs/IOS-044-share-extension.md).
struct ExtractedShare: Sendable {
    let id: UUID
    let items: [ShareManifest.Item]
    let text: String?
    /// File URLs of staged image items for thumbnail previews in ShareSheetView.
    let imageURLs: [URL]

    var hasFiles: Bool { !items.isEmpty }
    var isEmpty: Bool { items.isEmpty && (text ?? "").trimmingCharacters(in: .whitespacesAndNewlines).isEmpty }
}

enum ShareExtractionError: LocalizedError {
    case noContainer
    case empty
    case tooManyItems(Int)
    case fileTooLarge(String)
    case totalTooLarge

    var errorDescription: String? {
        switch self {
        case .noContainer:
            return String(localized: "Unable to access shared storage.")
        case .empty:
            return String(localized: "Nothing supported to share.")
        case let .tooManyItems(max):
            return String(localized: "You can share at most \(max) files at once.")
        case let .fileTooLarge(name):
            return String(localized: "\(name) exceeds the 100 MB per-file limit.")
        case .totalTooLarge:
            return String(localized: "Shared files exceed the 200 MB total limit.")
        }
    }
}

/// Streams NSExtensionItem attachments into `<App Group>/share/<id>/files/`
/// without loading whole files into extension memory.
enum ShareExtractor {
    static func extract(from extensionItems: [NSExtensionItem], store: ShareStore = .shared) async throws -> ExtractedShare {
        let id = UUID()
        guard let filesRoot = store.filesDirectory(id: id) else {
            throw ShareExtractionError.noContainer
        }

        let providers = extensionItems.flatMap { $0.attachments ?? [] }
        if providers.isEmpty {
            let fallbackText = extensionItems
                .compactMap { $0.attributedContentText?.string.trimmingCharacters(in: .whitespacesAndNewlines) }
                .filter { !$0.isEmpty }
                .joined(separator: "\n")
            if fallbackText.isEmpty { throw ShareExtractionError.empty }
            return ExtractedShare(id: id, items: [], text: fallbackText, imageURLs: [])
        }

        var items: [ShareManifest.Item] = []
        var imageURLs: [URL] = []
        var textParts: [String] = []
        var totalBytes: Int64 = 0

        do {
            for provider in providers {
                if provider.hasItemConformingToTypeIdentifier(UTType.fileURL.identifier) {
                    guard items.count < ShareStore.maxItems else {
                        throw ShareExtractionError.tooManyItems(ShareStore.maxItems)
                    }
                    let idx = items.count
                    let staged = try await copyFromFileURLProvider(provider, into: filesRoot, index: idx)
                    try enforceBudgets(staged: staged, total: &totalBytes)
                    items.append(staged.item)
                    if staged.item.kind == .image { imageURLs.append(staged.url) }
                } else if let imageType = matchingImageType(in: provider) {
                    guard items.count < ShareStore.maxItems else {
                        throw ShareExtractionError.tooManyItems(ShareStore.maxItems)
                    }
                    let idx = items.count
                    let staged = try await copyImage(provider: provider, typeID: imageType, into: filesRoot, index: idx)
                    try enforceBudgets(staged: staged, total: &totalBytes)
                    items.append(staged.item)
                    imageURLs.append(staged.url)
                } else if provider.hasItemConformingToTypeIdentifier(UTType.url.identifier) {
                    if let url = try await loadURL(provider: provider) {
                        if url.isFileURL {
                            guard items.count < ShareStore.maxItems else {
                                throw ShareExtractionError.tooManyItems(ShareStore.maxItems)
                            }
                            let idx = items.count
                            let staged = try await copyExistingFileURL(url, suggestedName: provider.suggestedName, into: filesRoot, index: idx)
                            try enforceBudgets(staged: staged, total: &totalBytes)
                            items.append(staged.item)
                            if staged.item.kind == .image { imageURLs.append(staged.url) }
                        } else {
                            let s = url.absoluteString.trimmingCharacters(in: .whitespacesAndNewlines)
                            if !s.isEmpty { textParts.append(s) }
                        }
                    }
                } else if provider.hasItemConformingToTypeIdentifier(UTType.plainText.identifier) {
                    if let s = try await loadPlainText(provider: provider) {
                        let trimmed = s.trimmingCharacters(in: .whitespacesAndNewlines)
                        if !trimmed.isEmpty { textParts.append(trimmed) }
                    }
                } else if let genericType = matchingDataType(in: provider) {
                    guard items.count < ShareStore.maxItems else {
                        throw ShareExtractionError.tooManyItems(ShareStore.maxItems)
                    }
                    let idx = items.count
                    let staged = try await copyFile(provider: provider, typeID: genericType, into: filesRoot, index: idx, isImageHint: false)
                    try enforceBudgets(staged: staged, total: &totalBytes)
                    items.append(staged.item)
                }
            }
        } catch {
            store.remove(id: id)
            throw error
        }

        // Deduplicate identical consecutive text lines (some apps share both URL and plain text).
        var deduped: [String] = []
        for part in textParts where !deduped.contains(part) {
            deduped.append(part)
        }
        let text = deduped.isEmpty ? nil : deduped.joined(separator: "\n")
        let result = ExtractedShare(id: id, items: items, text: text, imageURLs: imageURLs)
        if result.isEmpty {
            store.remove(id: id)
            throw ShareExtractionError.empty
        }
        return result
    }

    private struct StagedFile: Sendable {
        let item: ShareManifest.Item
        let url: URL
    }

    private static func enforceBudgets(staged: StagedFile, total: inout Int64) throws {
        if staged.item.size > ShareStore.maxFileBytes {
            throw ShareExtractionError.fileTooLarge(staged.item.name)
        }
        total += staged.item.size
        if total > ShareStore.maxTotalBytes {
            throw ShareExtractionError.totalTooLarge
        }
    }

    private static func matchingImageType(in provider: NSItemProvider) -> String? {
        provider.registeredTypeIdentifiers.first { UTType($0)?.conforms(to: .image) == true }
    }

    private static func matchingDataType(in provider: NSItemProvider) -> String? {
        provider.registeredTypeIdentifiers.first {
            guard let t = UTType($0) else { return false }
            return t.conforms(to: .data) && !t.conforms(to: .plainText) && !t.conforms(to: .url) && !t.conforms(to: .fileURL)
        }
    }

    /// Resolves a `public.file-url` provider to the real file on disk. Calling
    /// `loadFileRepresentation(forTypeIdentifier: "public.file-url")` on iOS writes
    /// a 262-byte binary plist containing the URL string instead of the file itself,
    /// so we load the URL item and copy the referenced file directly (falling back
    /// to a concrete content UTI if the URL is not directly readable).
    private static func copyFromFileURLProvider(_ provider: NSItemProvider, into filesRoot: URL, index: Int) async throws -> StagedFile {
        if let fileURL = try await loadFileURL(provider: provider) {
            do {
                return try await copyExistingFileURL(fileURL, suggestedName: provider.suggestedName, into: filesRoot, index: index)
            } catch {
                if let imageType = matchingImageType(in: provider) {
                    return try await copyImage(provider: provider, typeID: imageType, into: filesRoot, index: index)
                }
                if let dataType = matchingDataType(in: provider) {
                    return try await copyFile(provider: provider, typeID: dataType, into: filesRoot, index: index, isImageHint: false)
                }
                throw error
            }
        }
        if let imageType = matchingImageType(in: provider) {
            return try await copyImage(provider: provider, typeID: imageType, into: filesRoot, index: index)
        }
        if let dataType = matchingDataType(in: provider) {
            return try await copyFile(provider: provider, typeID: dataType, into: filesRoot, index: index, isImageHint: false)
        }
        throw CocoaError(.fileReadUnknown)
    }

    private static func loadFileURL(provider: NSItemProvider) async throws -> URL? {
        try await withCheckedThrowingContinuation { cont in
            _ = provider.loadItem(forTypeIdentifier: UTType.fileURL.identifier, options: nil) { @Sendable item, error in
                if let url = item as? URL {
                    cont.resume(returning: url)
                } else if let data = item as? Data {
                    if let url = URL(dataRepresentation: data, relativeTo: nil), url.isFileURL {
                        cont.resume(returning: url)
                    } else if let str = String(data: data, encoding: .utf8)?.trimmingCharacters(in: .whitespacesAndNewlines),
                              let url = URL(string: str), url.isFileURL {
                        cont.resume(returning: url)
                    } else if let plist = try? PropertyListSerialization.propertyList(from: data, format: nil),
                              let url = Self.extractFileURL(fromPlist: plist) {
                        cont.resume(returning: url)
                    } else {
                        cont.resume(returning: nil)
                    }
                } else if let str = item as? String, let url = URL(string: str), url.isFileURL {
                    cont.resume(returning: url)
                } else if let error {
                    cont.resume(throwing: error)
                } else {
                    cont.resume(returning: nil)
                }
            }
        }
    }

    nonisolated private static func extractFileURL(fromPlist plist: Any) -> URL? {
        if let s = plist as? String, let u = URL(string: s), u.isFileURL { return u }
        if let arr = plist as? [Any] {
            for elem in arr {
                if let u = extractFileURL(fromPlist: elem) { return u }
            }
        }
        if let dict = plist as? [String: Any] {
            for val in dict.values {
                if let u = extractFileURL(fromPlist: val) { return u }
            }
        }
        return nil
    }

    private static func copyFile(provider: NSItemProvider, typeID: String, into filesRoot: URL, index: Int, isImageHint: Bool) async throws -> StagedFile {
        let suggested = provider.suggestedName
        return try await withCheckedThrowingContinuation { cont in
            _ = provider.loadFileRepresentation(forTypeIdentifier: typeID) { @Sendable url, error in
                cont.resume(with: Result {
                    guard let url else { throw error ?? CocoaError(.fileReadUnknown) }
                    return try Self.copyDiskFile(from: url, suggestedName: suggested, typeID: typeID, into: filesRoot, index: index, isImageHint: isImageHint)
                })
            }
        }
    }

    private static func copyImage(provider: NSItemProvider, typeID: String, into filesRoot: URL, index: Int) async throws -> StagedFile {
        do {
            return try await copyFile(provider: provider, typeID: typeID, into: filesRoot, index: index, isImageHint: true)
        } catch {
            // Fallback for in-memory UIImage providers (e.g. screenshot markup tools).
            let suggested = provider.suggestedName
            let data: Data = try await withCheckedThrowingContinuation { cont in
                _ = provider.loadObject(ofClass: UIImage.self) { @Sendable obj, err in
                    cont.resume(with: Result {
                        guard let img = obj as? UIImage, let png = img.pngData() else {
                            throw err ?? CocoaError(.fileReadUnknown)
                        }
                        return png
                    })
                }
            }
            return try await Task.detached {
                let slotDir = filesRoot.appending(path: String(index), directoryHint: .isDirectory)
                try FileManager.default.createDirectory(at: slotDir, withIntermediateDirectories: true)
                let base = ShareStore.sanitizeFileName(suggested, fallback: "Image-\(index + 1)")
                let name = (base as NSString).pathExtension.isEmpty ? "\(base).PNG" : base
                let dest = slotDir.appending(path: name)
                try data.write(to: dest, options: [.atomic, .completeFileProtectionUntilFirstUserAuthentication])
                let item = ShareManifest.Item(
                    kind: .image,
                    relativePath: "files/\(index)/\(name)",
                    name: name,
                    uti: UTType.png.identifier,
                    size: Int64(data.count)
                )
                return StagedFile(item: item, url: dest)
            }.value
        }
    }

    private static func copyExistingFileURL(_ url: URL, suggestedName: String?, into filesRoot: URL, index: Int) async throws -> StagedFile {
        try await Task.detached {
            let accessed = url.startAccessingSecurityScopedResource()
            defer { if accessed { url.stopAccessingSecurityScopedResource() } }
            return try Self.copyDiskFile(from: url, suggestedName: suggestedName, typeID: nil, into: filesRoot, index: index, isImageHint: false)
        }.value
    }

    nonisolated private static func copyDiskFile(from source: URL, suggestedName: String?, typeID: String?, into filesRoot: URL, index: Int, isImageHint: Bool) throws -> StagedFile {
        let slotDir = filesRoot.appending(path: String(index), directoryHint: .isDirectory)
        try FileManager.default.createDirectory(at: slotDir, withIntermediateDirectories: true)

        let rawName: String
        if isImageHint {
            let base = suggestedName.flatMap { $0.isEmpty ? nil : $0 } ?? "Photo"
            let ext = source.pathExtension
            if ext.isEmpty || !(base as NSString).pathExtension.isEmpty {
                rawName = base
            } else {
                rawName = base + "." + ext.uppercased()
            }
        } else {
            rawName = source.lastPathComponent.isEmpty ? (suggestedName ?? "File") : source.lastPathComponent
        }
        let name = ShareStore.sanitizeFileName(rawName, fallback: isImageHint ? "Photo-\(index + 1).JPG" : "File-\(index + 1)")
        let dest = slotDir.appending(path: name)
        if FileManager.default.fileExists(atPath: dest.path) {
            try FileManager.default.removeItem(at: dest)
        }
        try FileManager.default.copyItem(at: source, to: dest)
        try? FileManager.default.setAttributes(
            [.protectionKey: FileProtectionType.completeUntilFirstUserAuthentication],
            ofItemAtPath: dest.path
        )

        let size = Int64((try? dest.resourceValues(forKeys: [.fileSizeKey]).fileSize) ?? 0)
        let extType = UTType(filenameExtension: dest.pathExtension)
        let resolvedUTI = extType?.identifier ?? typeID
        let isImage = isImageHint || (extType?.conforms(to: .image) == true)
        let item = ShareManifest.Item(
            kind: isImage ? .image : .file,
            relativePath: "files/\(index)/\(name)",
            name: name,
            uti: resolvedUTI,
            size: size
        )
        return StagedFile(item: item, url: dest)
    }

    private static func loadURL(provider: NSItemProvider) async throws -> URL? {
        try await withCheckedThrowingContinuation { cont in
            _ = provider.loadItem(forTypeIdentifier: UTType.url.identifier, options: nil) { @Sendable item, error in
                if let url = item as? URL {
                    cont.resume(returning: url)
                } else if let data = item as? Data, let str = String(data: data, encoding: .utf8), let url = URL(string: str) {
                    cont.resume(returning: url)
                } else if let str = item as? String, let url = URL(string: str) {
                    cont.resume(returning: url)
                } else if let error {
                    cont.resume(throwing: error)
                } else {
                    cont.resume(returning: nil)
                }
            }
        }
    }

    private static func loadPlainText(provider: NSItemProvider) async throws -> String? {
        try await withCheckedThrowingContinuation { cont in
            _ = provider.loadItem(forTypeIdentifier: UTType.plainText.identifier, options: nil) { @Sendable item, error in
                if let s = item as? String {
                    cont.resume(returning: s)
                } else if let data = item as? Data, let s = String(data: data, encoding: .utf8) {
                    cont.resume(returning: s)
                } else if let error {
                    cont.resume(throwing: error)
                } else {
                    cont.resume(returning: nil)
                }
            }
        }
    }
}
