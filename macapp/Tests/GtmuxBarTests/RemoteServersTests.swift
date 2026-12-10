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

    // Verifies SSP-003 & MSH-001: loopback Open-in-Web deep links use a single-use enroll
    // code fragment (#c=...) alongside pane selection instead of leaking a raw master token,
    // and remote agents sort waiting-first.
    func testLoopbackWebDeepLinkIncludesOwnerTokenAndSortsRemoteAgents() throws {
        let base = try XCTUnwrap(URL(string: "http://127.0.0.1:8765"))
        let paneLink = try XCTUnwrap(RemoteServersStore.webPaneURL(
            baseURL: base, remoteID: "bwh", paneID: "%4", enrollCode: "shortlived123"
        ))
        XCTAssertEqual(paneLink.absoluteString, "http://127.0.0.1:8765/?server=bwh#c=shortlived123&pane=%254")
        XCTAssertFalse(paneLink.absoluteString.contains("#t="))

        let serverOnlyLink = try XCTUnwrap(RemoteServersStore.webPaneURL(
            baseURL: base, remoteID: "bwh", paneID: nil, enrollCode: "shortlived123"
        ))
        XCTAssertEqual(serverOnlyLink.absoluteString, "http://127.0.0.1:8765/?server=bwh#c=shortlived123")
        XCTAssertFalse(serverOnlyLink.absoluteString.contains("#t="))

        var idle = Agent(); idle.paneID = "%1"; idle.status = "idle"
        var working = Agent(); working.paneID = "%2"; working.status = "working"
        var waiting = Agent(); waiting.paneID = "%3"; waiting.status = "waiting"
        let sorted = RemoteServersStore.sortAgents([idle, working, waiting])
        XCTAssertEqual(sorted.map(\.paneID), ["%3", "%2", "%1"])
    }

    // Verifies SSP2-003: cross-server waiting aggregation, remote options decoding,
    // options/send URL routing, and direct Ghostty attach launch args.
    func testCrossServerWaitingCountsRemoteOptionsDecodeAndTerminalAttachArgs() throws {
        let json = """
        {
          "local": {"name": "MyMac", "host": "MyMac"},
          "remotes": [
            {"id": "bwh", "name": "bwh", "url": "https://tunnel.example/p1", "probed": true, "online": true, "waiting": 2, "total": 4},
            {"id": "lab", "name": "lab", "url": "https://tunnel.example/p2", "probed": true, "online": true, "waiting": 1, "total": 2},
            {"id": "off", "name": "off", "url": "https://tunnel.example/p3", "probed": true, "online": false, "waiting": 5, "total": 5}
          ]
        }
        """
        let payload = try XCTUnwrap(RemoteServersStore.decodeRemotes(Data(json.utf8)))
        let store = RemoteServersStore()
        store.applyPayload(payload)
        XCTAssertEqual(store.totalRemoteWaiting, 3)
        XCTAssertEqual(store.otherServersWaiting, 3)
        store.selectedID = "bwh"
        XCTAssertEqual(store.otherServersWaiting, 1)

        let base = try XCTUnwrap(URL(string: "http://127.0.0.1:8765"))
        XCTAssertEqual(
            RemoteServersStore.optionsURL(baseURL: base, remoteID: "bwh", paneID: "%2")?.absoluteString,
            "http://127.0.0.1:8765/api/remote/bwh/api/options?id=%252"
        )
        XCTAssertEqual(
            RemoteServersStore.sendURL(baseURL: base, remoteID: "bwh")?.absoluteString,
            "http://127.0.0.1:8765/api/remote/bwh/api/send"
        )

        let wrapped = #"{"options":[{"n":1,"label":"Approve"},{"n":2,"label":"Cancel"}]}"#
        let decoded = RemoteServersStore.decodeOptions(Data(wrapped.utf8))
        XCTAssertEqual(decoded.map(\.n), [1, 2])
        XCTAssertEqual(decoded.map(\.label), ["Approve", "Cancel"])

        let args = RemoteServersStore.ghosttyAttachArgs(
            gtmuxPath: "/Users/ccy/.local/bin/gtmux",
            remoteURL: "https://tunnel.example/p1",
            paneID: "%2"
        )
        XCTAssertEqual(args, ["-na", "Ghostty", "--args", "-e", "/Users/ccy/.local/bin/gtmux", "attach", "https://tunnel.example/p1", "%2"])
    }
}
