import AppKit
import SwiftUI
import XCTest
@testable import GtmuxBar

final class HQUsagePresentationTests: XCTestCase {
    private func report() throws -> HQUsageReport {
        try JSONDecoder().decode(HQUsageReport.self, from: Data("""
        {"sources":[{"agent":"dsh","name":"DeepSeek Harness"}],"limits":{"dsh_account_status":"signed-out","windows":[
        {"agent":"claude","agent_name":"Claude Code","label":"claude week","pct_used":100,"stale":true,"observed_at":100},
        {"agent":"codex","agent_name":"Codex","label":"codex week","pct_used":12,"observed_at":200,"plan_type":"prolite"},
        {"agent":"codex","agent_name":"Codex","label":"codex session","pct_used":90,"stale":true,"observed_at":100}],
        "unknown":[{"agent":"kimi","agent_name":"Kimi Code","reason":"rolled-over"}]}}
        """.utf8))
    }

    func testMixedFreshnessKeepsCurrentCapacitySeparateWithoutLosingHistory() throws {
        let u = try report()
        let current = hqUsageWindowGroups(u.limits!.windows!, historical: false)
        let history = hqUsageWindowGroups(u.limits!.windows!, historical: true)
        XCTAssertEqual(current.map(\.id), ["codex"])
        XCTAssertEqual(current.first?.windows.map(\.pctUsed), [12])
        XCTAssertEqual(history.map(\.id), ["claude", "codex"])
        XCTAssertEqual(history.flatMap(\.windows).map(\.pctUsed), [100, 90])
        XCTAssertEqual(u.limits?.unknown?.first?.agentName, "Kimi Code")
        XCTAssertFalse(hqUsageShowsLead(u.limits!.windows!))
        var warning = current[0].windows[0]
        warning.tier = "warn"
        XCTAssertTrue(hqUsageShowsLead([warning]))
        XCTAssertTrue(hqUsageShowsLead([warning, warning]))
        XCTAssertEqual(hqUsageSourceNote(u.limits?.dshAccountStatus, zh: true), "未登录 DeepSeek Account")
    }

    func testEpochOnlyResetRemainsReadableWithoutParsingProviderText() throws {
        var window = try report().limits!.windows![1]
        window.resetUnix = 86400 * 3
        XCTAssertTrue(hqUsageResetSummary(window, zh: false, now: Date(timeIntervalSince1970: 0)).contains("resets in 3d"))
        window.resetUnix = nil
        window.resetAt = "provider reset text"
        XCTAssertEqual(hqUsageResetSummary(window, zh: true), "provider reset text")
    }

    @MainActor func testHistoricalDetailsAreAvailableWithoutDominatingTheDefaultView() throws {
        let u = try report()
        let mode = L10n.shared.mode
        defer { L10n.shared.mode = mode }
        for language in [LangMode.en, .zh] {
            L10n.shared.mode = language
            for scheme in [ColorScheme.light, .dark] {
                var heights: [CGFloat] = []
                for expanded in [false, true] {
                    let view = HQUsageAccounts(l10n: .shared, report: u, detailsExpanded: expanded)
                        .padding(14).frame(width: 600).environment(\.colorScheme, scheme)
                        .background(Theme.Palette.of(scheme).bg)
                    let renderer = ImageRenderer(content: view)
                    renderer.scale = 2
                    let image = try XCTUnwrap(renderer.nsImage)
                    heights.append(image.size.height)
                    if let path = ProcessInfo.processInfo.environment["GTMUX_UI_EVIDENCE_DIR"] {
                        let bitmap = try XCTUnwrap(NSBitmapImageRep(data: try XCTUnwrap(image.tiffRepresentation)))
                        try XCTUnwrap(bitmap.representation(using: .png, properties: [:]))
                            .write(to: URL(fileURLWithPath: path).appendingPathComponent("usage-\(language.rawValue)-\(scheme)-\(expanded ? "expanded" : "compact").png"))
                    }
                }
                XCTAssertGreaterThan(heights[1], heights[0], "Historical and source details must remain available on expansion")
            }
        }
    }

    // SAM-002
    @MainActor func testSAM002_UsageBurnRateFormatsCompactPerMinute() throws {
        XCTAssertEqual(hqFormatUsageBurnRate(0), "0/m")
        XCTAssertEqual(hqFormatUsageBurnRate(412.4), "412/m")
        XCTAssertEqual(hqFormatUsageBurnRate(12_400), "12k/m")
        XCTAssertEqual(hqFormatUsageBurnRate(2_910_000), "2.9M/m")
        XCTAssertFalse(hqFormatUsageBurnRate(850).hasSuffix("/s"))

        let burnJSON = """
        {
          "sources": [{"agent": "codex", "name": "Codex"}],
          "sessions": [
            {"pane_id": "%1", "loc": "gtmux:0.0", "agent": "Codex", "agent_key": "codex", "tok": 184000, "ctx": 0.64, "rate": 12400},
            {"pane_id": "%2", "loc": "api:0.0", "agent": "Claude Code", "agent_key": "claude", "tok": 42000, "ctx": 0.31, "rate": 412}
          ]
        }
        """
        let burnData = Data(burnJSON.utf8)
        _ = try JSONDecoder().decode(HQUsageReport.self, from: burnData)
        let resourceStore = HQResourceStore(read: { args in
            args == ["usage", "--json"] ? burnData : nil
        })
        resourceStore.start(page: .usage)
        defer { resourceStore.stop() }
        let deadline = Date().addingTimeInterval(1.0)
        while resourceStore.usage == nil && Date() < deadline {
            RunLoop.main.run(until: Date().addingTimeInterval(0.02))
        }
        XCTAssertNotNil(resourceStore.usage)
        let nav = HQUsageNavigation(defaults: UserDefaults(suiteName: "gtmux-sam002-\(UUID().uuidString)") ?? .standard)

        NativeUIProbe.prepareAccessibility()
        let root = HQUsageView(l10n: .shared, store: resourceStore, navigation: nav)
            .frame(width: 720, height: 420)
        let host = NSHostingView(rootView: root)
        let window = NSWindow(
            contentRect: NSRect(x: 0, y: 0, width: 720, height: 420),
            styleMask: [.borderless],
            backing: .buffered,
            defer: false
        )
        window.isReleasedWhenClosed = false
        window.contentView = host
        window.orderBack(nil)
        defer { window.close() }
        host.layoutSubtreeIfNeeded()
        RunLoop.main.run(until: Date().addingTimeInterval(0.08))
        host.layoutSubtreeIfNeeded()

        let labels = NativeUIProbe.elements(host).compactMap { el -> String? in
            (el.accessibilityValue() as? String) ?? el.accessibilityLabel()
        }
        XCTAssertTrue(labels.contains { $0.contains("12k/m") }, "Expected compact per-minute burn rate 12k/m in HQUsageView")
        XCTAssertTrue(labels.contains { $0.contains("412/m") }, "Expected per-minute burn rate 412/m in HQUsageView")
        XCTAssertFalse(labels.contains { $0.contains("12400/s") || $0.contains("412/s") }, "HQUsageView must never render /s for per-minute rates")
    }
}
