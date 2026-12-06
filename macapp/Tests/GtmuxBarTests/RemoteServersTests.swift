import XCTest
@testable import GtmuxBar

final class RemoteServersTests: XCTestCase {
    // Verifies SSD-005: RemoteServersStore decodes /api/remotes, hides switcher when empty,
    // builds /api/remote/<id>/api/agents URLs, and routes remote clicks to Web deep links.
    func testRemoteServersDecodeSelectionAndHonestWebDeepLink() throws {
        let emptyJSON = #"{"local":{"name":"MyMac","host":"MyMac"},"remotes":[]}"#
        let emptyPayload = try XCTUnwrap(RemoteServersStore.decodeRemotes(Data(emptyJSON.utf8)))
        let store = RemoteServersStore()
        store.applyPayload(emptyPayload)
        XCTAssertFalse(store.hasRemotes, "single-machine setup must hide switcher")
        XCTAssertFalse(store.isViewingRemote)

        let populatedJSON = """
        {
          "local": {"name": "MyMac", "host": "MyMac"},
          "remotes": [
            {"id": "bwh", "name": "bwh", "url": "https://tunnel.example.test/p35047", "probed": true, "online": true, "waiting": 2, "total": 4}
          ]
        }
        """
        let populated = try XCTUnwrap(RemoteServersStore.decodeRemotes(Data(populatedJSON.utf8)))
        store.applyPayload(populated)
        XCTAssertTrue(store.hasRemotes)
        XCTAssertEqual(store.localName, "MyMac")
        XCTAssertEqual(store.remotes.first?.waiting, 2)

        let base = try XCTUnwrap(URL(string: "http://127.0.0.1:8765"))
        let agentsURL = try XCTUnwrap(RemoteServersStore.agentsURL(baseURL: base, remoteID: "bwh"))
        XCTAssertEqual(agentsURL.absoluteString, "http://127.0.0.1:8765/api/remote/bwh/api/agents")

        let webURL = try XCTUnwrap(RemoteServersStore.webPaneURL(baseURL: base, remoteID: "bwh", paneID: "%4"))
        XCTAssertEqual(webURL.absoluteString, "http://127.0.0.1:8765/?server=bwh#pane=%254")

        let attachCmd = RemoteServersStore.attachCommand(remoteURL: "https://tunnel.example.test/p35047", paneID: "%4")
        XCTAssertEqual(attachCmd, "gtmux attach 'https://tunnel.example.test/p35047' '%4'")

        // Removing the selected remote falls back cleanly to This Mac.
        store.selectedID = "bwh"
        store.applyPayload(emptyPayload)
        XCTAssertNil(store.selectedID)
        XCTAssertFalse(store.isViewingRemote)
    }
}
