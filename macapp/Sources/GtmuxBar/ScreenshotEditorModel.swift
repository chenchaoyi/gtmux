import AppKit
import GtmuxScreenshot
import SwiftUI

/// What the editor's status line says.
enum ScreenshotStatus: Equatable {
    case idle
    case copied
    case saved(String)
    case sending
    case result(ScreenshotSendResult)
    case error(String)
}

/// Where a send went, fixed when Send is pressed.
struct ScreenshotSendTarget: Equatable {
    let paneID: String
    let session: String
    let name: String
}

/// The editor's state: capture, contextual tool/style preferences, selection, crop,
/// on-demand secret redaction suggestions, note, target, and send status.
final class ScreenshotEditorModel: ObservableObject {
    let doc: ScreenshotDocument
    let captureFile: URL
    private let defaults: UserDefaults

    @Published var tool: AnnotationTool = .rect {
        didSet {
            if tool != .select { selectedID = nil }
            if tool == .crop && pendingCrop == nil {
                pendingCrop = doc.cropRect ?? doc.bounds.insetBy(dx: doc.pointSize.width * 0.08, dy: doc.pointSize.height * 0.08)
            }
            if tool != .crop { pendingCrop = nil }
            if tool.isPrivacy {
                privacyMode = tool == .mosaic ? .mosaic : .redact
                persistPreferences()
            }
        }
    }

    @Published var color: AnnotationColor {
        didSet {
            persistPreferences()
            if let id = selectedID { doc.setStyle(id: id, color: color) }
        }
    }

    @Published var width: AnnotationWidth {
        didSet {
            persistPreferences()
            if let id = selectedID { doc.setStyle(id: id, width: width) }
        }
    }

    @Published var privacyMode: AnnotationPrivacyMode {
        didSet {
            persistPreferences()
            if tool.isPrivacy && tool != privacyMode.tool {
                tool = privacyMode.tool
            }
        }
    }

    /// Selected mark ID when using the `Select` tool.
    @Published var selectedID: UUID?
    /// Active interactive crop rectangle while in `Crop` mode.
    @Published var pendingCrop: CGRect?
    /// On-demand sensitive text boxes found by `scanSecrets()`.
    @Published var secretSuggestions: [RedactionSuggestion] = []
    @Published var scanningSecrets = false
    @Published var secretScanNote: String?

    /// A text mark being typed, at its point in image space.
    @Published var textAt: CGPoint?
    @Published var textValue = ""
    @Published var note = ""
    @Published var targetID: String?
    var targetSession: String?
    @Published var status: ScreenshotStatus = .idle {
        didSet { doc.editingEnabled = !editingBlocked }
    }
    @Published var busyExporting = false {
        didSet { doc.editingEnabled = !editingBlocked }
    }
    @Published var sendingTarget: ScreenshotSendTarget?
    let recentPane: String?

    init(doc: ScreenshotDocument, captureFile: URL, target: String?, recentPane: String? = nil,
         defaults: UserDefaults = .standard) {
        self.doc = doc
        self.captureFile = captureFile
        self.targetID = target
        self.recentPane = recentPane
        self.defaults = defaults
        let prefs = AnnotationPreferences.load(from: defaults)
        self.color = prefs.color
        self.width = prefs.width
        self.privacyMode = prefs.privacyMode
    }

    var sending: Bool { status == .sending }
    var editingBlocked: Bool { busyExporting || Self.blocksEditing(status) }

    static func blocksEditing(_ status: ScreenshotStatus) -> Bool {
        if status == .sending { return true }
        if case .result(let result) = status { return result.isSuccess }
        return false
    }

    var canSend: Bool { !editingBlocked && targetID != nil }
    var hasWork: Bool { doc.hasEdits || !note.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty }

    var isRetry: Bool {
        if case .result(.notConfirmed) = status { return true }
        if case .result(.failed) = status { return true }
        return false
    }

    var selectedAnnotation: Annotation? {
        guard let selectedID else { return nil }
        return doc.items.first(where: { $0.id == selectedID })
    }

    var exportPointSize: CGSize { doc.effectivePointSize }

    private func persistPreferences() {
        AnnotationPreferences(color: color, width: width, privacyMode: privacyMode).save(to: defaults)
    }

    func selectPrivacyTool() {
        tool = privacyMode.tool
    }

    func deleteSelected() {
        guard !editingBlocked, let id = selectedID else { return }
        doc.remove(id: id)
        selectedID = nil
    }

    func applyCrop() {
        guard !editingBlocked else { return }
        if let crop = pendingCrop {
            doc.setCrop(crop)
        }
        pendingCrop = nil
        tool = .select
    }

    func resetCrop() {
        guard !editingBlocked else { return }
        doc.setCrop(nil)
        pendingCrop = nil
        tool = .select
    }

    func cancelCrop() {
        pendingCrop = nil
        tool = .select
    }

    /// Runs on-demand Apple Vision + regex/entropy scan for secrets & PII.
    @MainActor
    func scanSecrets() {
        guard !editingBlocked, !scanningSecrets else { return }
        scanningSecrets = true
        secretScanNote = nil
        let image = doc.image
        Task { [weak self] in
            do {
                let found = try await SensitiveTextVisionScanner.scan(image: image)
                await MainActor.run { [weak self] in
                    guard let self else { return }
                    self.scanningSecrets = false
                    guard !self.editingBlocked else { return }
                    self.secretSuggestions = found
                    let l = L10n.shared
                    self.secretScanNote = found.isEmpty
                        ? l.tr("No secrets detected", "未发现敏感信息")
                        : l.tr("Found \(found.count) item(s)", "发现 \(found.count) 处敏感信息")
                }
            } catch {
                await MainActor.run { [weak self] in
                    guard let self else { return }
                    self.scanningSecrets = false
                    guard !self.editingBlocked else { return }
                    self.secretScanNote = L10n.shared.tr("Scan unavailable", "无法扫描")
                }
            }
        }
    }

    func redactSuggestion(_ suggestion: RedactionSuggestion) {
        guard !editingBlocked else { return }
        let pt = suggestion.pointRect(scale: doc.scale, clampedTo: doc.bounds)
        guard !pt.isNull, pt.width >= 2, pt.height >= 2 else { return }
        doc.add(Annotation(.redact(pt), color: .ink, width: .medium))
        secretSuggestions.removeAll { $0 == suggestion }
    }

    func redactAllSuggestions() {
        guard !editingBlocked, !secretSuggestions.isEmpty else { return }
        let marks: [Annotation] = secretSuggestions.compactMap { s in
            let pt = s.pointRect(scale: doc.scale, clampedTo: doc.bounds)
            guard !pt.isNull, pt.width >= 2, pt.height >= 2 else { return nil }
            return Annotation(.redact(pt), color: .ink, width: .medium)
        }
        doc.addMany(marks)
        secretSuggestions.removeAll()
        secretScanNote = L10n.shared.tr("Redacted \(marks.count) item(s)", "已脱敏 \(marks.count) 处")
    }

    func commitText() {
        guard !editingBlocked else { return }
        let s = textValue.trimmingCharacters(in: .whitespacesAndNewlines)
        if let at = textAt, !s.isEmpty {
            doc.add(Annotation(.text(s, at: at), color: color, width: width))
        }
        textAt = nil
        textValue = ""
    }

    func commitPendingText() {
        if textAt != nil { commitText() }
        if tool == .crop, pendingCrop != nil { applyCrop() }
    }

    func cancelText() {
        guard !editingBlocked else { return }
        textAt = nil
        textValue = ""
    }

    /// Immutable value snapshot passed off MainActor for flattening and PNG encoding.
    struct RenderSnapshot: @unchecked Sendable {
        let image: CGImage
        let pointSize: CGSize
        let items: [Annotation]
        let cropRect: CGRect?
        let exportPointSize: CGSize
    }

    func renderSnapshot() -> RenderSnapshot {
        RenderSnapshot(
            image: doc.image,
            pointSize: doc.pointSize,
            items: doc.items,
            cropRect: doc.cropRect,
            exportPointSize: exportPointSize
        )
    }

    nonisolated static func flattenAndEncodePNG(_ snapshot: RenderSnapshot) -> (CGImage, Data)? {
        guard let cg = AnnotationRenderer.flatten(
            image: snapshot.image,
            pointSize: snapshot.pointSize,
            items: snapshot.items,
            cropRect: snapshot.cropRect
        ), let png = AnnotationRenderer.pngData(cg, pointSize: snapshot.exportPointSize) else {
            return nil
        }
        return (cg, png)
    }

    func flattened() -> CGImage? { AnnotationRenderer.flatten(doc) }

    @discardableResult
    func copy(to pasteboard: NSPasteboard = .general) -> Bool {
        guard !editingBlocked else { return false }
        commitPendingText()
        guard let cg = flattened(), AnnotationRenderer.copy(cg, pointSize: exportPointSize, to: pasteboard) else {
            status = .error(L10n.shared.tr("Could not render the image.", "无法生成图片。"))
            return false
        }
        status = .copied
        return true
    }

    func write(to url: URL) -> Bool {
        guard !editingBlocked else { return false }
        commitPendingText()
        guard let cg = flattened(), let png = AnnotationRenderer.pngData(cg, pointSize: exportPointSize) else { return false }
        do {
            try png.write(to: url, options: .atomic)
            return true
        } catch {
            return false
        }
    }
}
