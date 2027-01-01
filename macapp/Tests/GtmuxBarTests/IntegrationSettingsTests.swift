import AppKit
import SwiftUI
import XCTest
@testable import GtmuxBar

@MainActor final class IntegrationSettingsTests: XCTestCase {
    private func sample(_ skill: String = "installed", hooks: [String] = ["codex", "claude"], service: Bool = true) throws -> Data {
        try JSONSerialization.data(withJSONObject: [
            "registered_hooks": hooks, "user_app": true, "login_item_file": true, "system_app": true,
            "skill": ["state": skill], "service_files": service
        ])
    }

    private func inventory(_ data: Data) throws -> IntegrationInventory {
        try JSONDecoder().decode(IntegrationInventory.self, from: data)
    }

    func testRAC005ReviewBoundaries() throws {
        let state = try inventory(sample("conflict", hooks: ["auto", "codex", "codex", "--agent", "../a"]))
        XCTAssertNil(IntegrationReview(state, selection: []))
        XCTAssertNil(IntegrationReview(state, selection: [.skill]))
        XCTAssertNil(IntegrationReview(state, selection: [.installSkill]))
        XCTAssertNil(IntegrationReview(state, selection: [.hook("auto")]))
        XCTAssertNil(IntegrationReview(state, selection: [.hook("codex"), .hook("unknown")]))
        XCTAssertEqual(state.removable, [.hook("codex"), .service])
        let review = try XCTUnwrap(IntegrationReview(state, selection: [.hook("codex")]))
        XCTAssertEqual(review.actions, [.hook("codex")])
        let changed = try sample("absent")
        var calls = [[String]]()
        let (_, result) = review.apply { args in calls.append(args); return changed }
        XCTAssertEqual(calls, [["install", "status", "--json"]])
        XCTAssertEqual(result, .stale)
        XCTAssertEqual(review.apply { _ in nil }.1, .unavailable)
        XCTAssertNil(IntegrationReview.inspect { _ in Data("{}".utf8) })
    }

    func testRAC006SelectiveExecution() throws {
        let status = ["install", "status", "--json"]
        let original = try sample()
        let after = try sample("absent", hooks: ["claude"])
        let before = try inventory(original)
        let review = try XCTUnwrap(IntegrationReview(before, selection: [.hook("codex"), .service, .skill]))
        var calls = [[String]]()
        let (final, result) = review.apply { args in
            calls.append(args)
            if args == status { return calls.count == 1 ? original : after }
            return args.first == "serve" ? nil : Data()
        }
        XCTAssertEqual(calls, [status, ["uninstall", "hooks", "--agent", "codex"], ["uninstall", "skill"],
                               ["serve", "--unservice"], status])
        XCTAssertEqual(result, .check([.service]))
        XCTAssertEqual(final?.removable, [.hook("claude"), .service])
        XCTAssertEqual(review.apply { _ in original }.1, .check(review.actions))
        let install = try XCTUnwrap(IntegrationReview(try XCTUnwrap(final), selection: [.installSkill]))
        calls = []
        let installed = try sample(hooks: ["claude"])
        XCTAssertEqual(install.apply { args in
            calls.append(args)
            return calls.count == 3 ? installed : after
        }.1, .complete)
        XCTAssertEqual(calls, [status, ["install", "skill"], status])
        XCTAssertNil(IntegrationReview(try XCTUnwrap(final), selection: [.installSkill, .service]))
    }

    func testRAC010RetainedSkillFolder() throws {
        let original = try sample()
        let retained = try sample("unmanaged")
        let review = try XCTUnwrap(IntegrationReview(try inventory(original), selection: [.skill]))
        var calls = [[String]]()
        let (final, result) = review.apply { args in
            calls.append(args)
            return calls.count == 1 ? original : retained
        }
        XCTAssertEqual(calls, [["install", "status", "--json"], ["uninstall", "skill"], ["install", "status", "--json"]])
        XCTAssertEqual(result, .complete)
        let after = try XCTUnwrap(final)
        XCTAssertNil(IntegrationReview(after, selection: [.installSkill]))
        XCTAssertNil(IntegrationReview(after, selection: [.skill]))
        XCTAssertFalse(IntegrationAction.skill.verified(in: try inventory(sample("conflict"))))
        try checkLayout(retainedFolder: true)
    }

    func testRAC007IntegrationLayout() throws {
        try checkLayout(retainedFolder: false)
    }

    private func checkLayout(retainedFolder: Bool) throws {
        let prefix = retainedFolder ? "retained-" : ""
        _ = NSApplication.shared
        for width in [390, 800, 1440] {
            for lang in ["en", "zh"] {
                for dark in [true, false] {
                    let state = try inventory(sample(retainedFolder ? "unmanaged" : (dark ? "conflict" : "absent")))
                    let content = IntegrationControls(inventory: state, selected: .constant([.service]),
                                                      tr: { lang == "en" ? $0 : $1 }, review: { _ in XCTFail() })
                        .padding(16)
                        .frame(width: CGFloat(width), alignment: .leading)
                        .background(Color(nsColor: .windowBackgroundColor))
                        .environment(\.colorScheme, dark ? .dark : .light)
                    let view = NSHostingView(rootView: content)
                    view.appearance = NSAppearance(named: dark ? .darkAqua : .aqua)
                    view.frame = CGRect(origin: .zero, size: view.fittingSize)
                    view.layoutSubtreeIfNeeded()
                    XCTAssertEqual(view.fittingSize.width, CGFloat(width), accuracy: 1)
                    XCTAssertGreaterThan(view.fittingSize.height, 200)
                    XCTAssertLessThan(view.fittingSize.height, 580)
                    if let path = ProcessInfo.processInfo.environment["GTMUX_CONTROLS_PREVIEW_DIR"] {
                        let image = try XCTUnwrap(view.bitmapImageRepForCachingDisplay(in: view.bounds))
                        view.cacheDisplay(in: view.bounds, to: image)
                        let png = try XCTUnwrap(image.representation(using: .png, properties: [:]))
                        try png.write(to: URL(fileURLWithPath: path).appendingPathComponent("\(prefix)\(lang)-\(width)-\(dark).png"))
                    }
                }
            }
        }
    }
}
