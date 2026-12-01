import Foundation
import XCTest
@testable import GtmuxBar

// HCS-003: macOS HQMatter decodes responsibility.hold, HQMatterGroup separates
// held open matters into .onHold with distinct labels, and HQWorkspaceStore
// defaults .onHold to collapsed without polluting collapsedSections.
@MainActor
final class HQOnHoldGroupingTests: XCTestCase {
    func testHCS003_HeldOpenMattersRouteToCollapsedOnHoldGroupWithDistinctLabels() throws {
        let json = """
        {
          "schema": 1,
          "revision": 9,
          "matters": [
            {
              "id": "active-1",
              "title": "Active build fix",
              "state": "open",
              "created_at": 1000,
              "updated_at": 2000,
              "revision": 2,
              "participants": []
            },
            {
              "id": "ext-hold-1",
              "title": "Historical icon check",
              "state": "open",
              "created_at": 900,
              "updated_at": 1900,
              "revision": 3,
              "participants": [],
              "responsibility": {
                "hold": {
                  "kind": "external",
                  "condition": "Waiting for device check",
                  "next_check": 3000,
                  "since": 900,
                  "extensions": 2
                }
              }
            },
            {
              "id": "paused-1",
              "title": "Deferred migration",
              "state": "open",
              "created_at": 800,
              "updated_at": 1800,
              "revision": 1,
              "participants": [],
              "responsibility": {
                "hold": {
                  "kind": "paused",
                  "condition": "Paused by user"
                }
              }
            }
          ],
          "conversations": []
        }
        """
        let dec = JSONDecoder()
        dec.keyDecodingStrategy = .convertFromSnakeCase
        let snapshot = try dec.decode(HQWorkspaceSnapshot.self, from: Data(json.utf8))

        XCTAssertEqual(HQMatterGroup.following.matters(in: snapshot).map(\.id), ["active-1"])
        XCTAssertEqual(HQMatterGroup.onHold.matters(in: snapshot).map(\.id), ["ext-hold-1", "paused-1"])

        let ext = try XCTUnwrap(snapshot.matters.first { $0.id == "ext-hold-1" })
        let paused = try XCTUnwrap(snapshot.matters.first { $0.id == "paused-1" })
        XCTAssertTrue(ext.isHeld)
        XCTAssertEqual(ext.responsibility?.hold?.extensions, 2)
        XCTAssertTrue(paused.isHeld)

        let savedMode = L10n.shared.mode
        defer { L10n.shared.mode = savedMode }

        L10n.shared.mode = .en
        XCTAssertEqual(ext.stateLabel(L10n.shared), "Waiting externally")
        XCTAssertEqual(paused.stateLabel(L10n.shared), "Paused")

        L10n.shared.mode = .zh
        XCTAssertEqual(ext.stateLabel(L10n.shared), "等待外部")
        XCTAssertEqual(paused.stateLabel(L10n.shared), "已暂缓")

        let store = HQWorkspaceStore()
        XCTAssertFalse(store.isSectionExpanded(.matters(.onHold)))
        XCTAssertTrue(store.isSectionExpanded(.matters(.following)))
        XCTAssertTrue(store.collapsedSections.isEmpty)

        store.toggleSection(.matters(.onHold))
        XCTAssertTrue(store.isSectionExpanded(.matters(.onHold)))
        XCTAssertTrue(store.collapsedSections.isEmpty)

        store.toggleSection(.matters(.onHold))
        XCTAssertFalse(store.isSectionExpanded(.matters(.onHold)))
    }
}
