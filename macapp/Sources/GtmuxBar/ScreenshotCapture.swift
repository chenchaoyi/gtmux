import AppKit
import CoreGraphics
import GtmuxScreenshot
import ScreenCaptureKit

/// Screen Recording permission, as the capture sees it. Injectable for tests without TCC.
struct ScreenCaptureAccess {
    var preflight: () -> Bool = { CGPreflightScreenCaptureAccess() }
    var request: () -> Bool = { CGRequestScreenCaptureAccess() }
    static let settingsURL = URL(string: "x-apple.systempreferences:com.apple.preference.security?Privacy_ScreenCapture")!
}

enum CaptureOutcome: Equatable {
    case image(URL)
    case cancelled
    case failed(String)
}

/// System interactive capture fallback when display freezing cannot run.
enum ScreenshotCapture {
    static func configuration(pointSize: CGSize, scale: CGFloat, window: Bool) -> SCStreamConfiguration {
        ScreenshotCaptureConfig.make(pointSize: pointSize, scale: scale, window: window)
    }

    static let tool = "/usr/sbin/screencapture"

    static func arguments(output: URL) -> [String] {
        ["-i", "-x", "-o", "-t", "png", output.path]
    }

    static func outcome(fileAt url: URL, exitStatus: Int32) -> CaptureOutcome {
        let size = (try? FileManager.default.attributesOfItem(atPath: url.path)[.size] as? NSNumber)?.intValue ?? 0
        if size > 0 {
            try? FileManager.default.setAttributes([.posixPermissions: 0o600], ofItemAtPath: url.path)
            return .image(url)
        }
        try? FileManager.default.removeItem(at: url)
        return exitStatus == 0 || exitStatus == 1 ? .cancelled : .failed("screencapture exited \(exitStatus)")
    }

    /// Atomically writes temporary screenshot PNG data with strict `0o600` owner-only permissions
    /// so captures under `TMPDIR` are never readable by other local users, even during staging.
    static func writeTemporaryPNG(_ data: Data, to url: URL) throws {
        let fm = FileManager.default
        let dir = url.deletingLastPathComponent()
        let staging = dir.appendingPathComponent(".\(url.lastPathComponent).\(UUID().uuidString).tmp")
        guard fm.createFile(atPath: staging.path, contents: data, attributes: [.posixPermissions: 0o600]) else {
            throw CocoaError(.fileWriteUnknown)
        }
        do {
            _ = try fm.replaceItemAt(url, withItemAt: staging)
            try fm.setAttributes([.posixPermissions: 0o600], ofItemAtPath: url.path)
        } catch {
            try? fm.removeItem(at: staging)
            throw error
        }
    }

    static func temporaryURL(now: Date = Date()) -> URL {
        let f = DateFormatter()
        f.locale = Locale(identifier: "en_US_POSIX")
        f.dateFormat = "yyyyMMdd-HHmmss"
        return FileManager.default.temporaryDirectory
            .appendingPathComponent("gtmux-shot-\(f.string(from: now))-\(UUID().uuidString.prefix(6)).png")
    }

    static func run(output: URL, completion: @escaping (CaptureOutcome) -> Void) {
        let p = Process()
        p.executableURL = URL(fileURLWithPath: tool)
        p.arguments = arguments(output: output)
        p.terminationHandler = { proc in
            let result = outcome(fileAt: output, exitStatus: proc.terminationStatus)
            DispatchQueue.main.async { completion(result) }
        }
        do {
            try p.run()
        } catch {
            DispatchQueue.main.async { completion(.failed(error.localizedDescription)) }
        }
    }
}
