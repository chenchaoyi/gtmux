import AppKit
import SwiftUI

@MainActor
final class HQWorkspaceController: NSObject, NSWindowDelegate {
    static let shared = HQWorkspaceController()
    private(set) var window: NSWindow?
    private let store: HQWorkspaceStore
    private let autosaveName: String?
    init(store: HQWorkspaceStore? = nil, autosaveName: String? = "gtmux-hq-workspace") {
        self.store = store ?? HQWorkspaceStore()
        self.autosaveName = autosaveName
        super.init()
    }
    func show(l10n: L10n, selection: HQWorkspaceSelection? = nil) {
        if let selection { store.select(selection) }
        if window == nil {
            let w = NSWindow(
                contentRect: NSRect(x: 0, y: 0, width: 1100, height: 760),
                styleMask: [.titled, .closable, .miniaturizable, .resizable], backing: .buffered, defer: false
            )
            w.title = "gtmux HQ"
            w.isReleasedWhenClosed = false
            w.minSize = NSSize(width: 900, height: 480)
            w.delegate = self
            let host = NSHostingController(rootView: HQWorkspaceView(l10n: l10n, store: store))
            host.sizingOptions = []
            w.contentViewController = host
            w.setContentSize(NSSize(width: 1100, height: 760))
            w.contentMinSize = NSSize(width: 900, height: 440)
            if let autosaveName { w.setFrameAutosaveName(autosaveName) }
            if let adjusted = Self.adjustedWindowFrame(
                w.frame,
                visibleFrames: NSScreen.screens.map(\.visibleFrame),
                mainVisibleFrame: NSScreen.main?.visibleFrame
            ) {
                w.setFrame(adjusted, display: false)
            }
            window = w
        }
        store.start()
        NSApp.activate(ignoringOtherApps: true)
        window?.makeKeyAndOrderFront(nil)
    }

    /// Preserves a saved window frame on any connected display and only re-centers onto the main
    /// screen when the window would otherwise open off-screen (e.g. after unplugging a monitor).
    static func adjustedWindowFrame(
        _ frame: NSRect,
        visibleFrames: [NSRect],
        mainVisibleFrame: NSRect?
    ) -> NSRect? {
        let minVisibleW = min(120, frame.width)
        let minVisibleH = min(80, frame.height)
        let onAnyScreen = visibleFrames.contains { vf in
            let intersection = vf.intersection(frame)
            return !intersection.isNull && intersection.width >= minVisibleW && intersection.height >= minVisibleH
        }
        if onAnyScreen { return nil }
        guard let target = mainVisibleFrame ?? visibleFrames.first else { return nil }
        var adjusted = frame
        adjusted.size.width = min(adjusted.width, target.width)
        adjusted.size.height = min(adjusted.height, target.height)
        adjusted.origin = CGPoint(
            x: target.midX - adjusted.width / 2,
            y: target.midY - adjusted.height / 2)
        return adjusted
    }
    func windowWillClose(_ notification: Notification) { store.stop() }
    func windowDidChangeOcclusionState(_ notification: Notification) {
        if window?.occlusionState.contains(.visible) == true { store.start() } else { store.stop() }
    }
}
