import XCTest
@testable import GtmuxBar

final class AddRemoteHostTests: XCTestCase {
    // Verifies ONB-005: RemoteServersStore.makeAddRemoteBody handles pasted pairing links,
    // host + short pairing codes, host + bearer tokens, and optional custom names.
    func testMakeAddRemoteBodySmartDetectionAndClassification() {
        let linkBody = RemoteServersStore.makeAddRemoteBody(
            target: "  https://tunnel.example/p35047/#c=0123456789abcdef  ",
            secret: "ignored-secret",
            name: "  Lab Box  "
        )
        XCTAssertEqual(linkBody["target"], "https://tunnel.example/p35047/#c=0123456789abcdef")
        XCTAssertNil(linkBody["code"])
        XCTAssertNil(linkBody["token"])
        XCTAssertEqual(linkBody["name"], "Lab Box")

        let schemeBody = RemoteServersStore.makeAddRemoteBody(
            target: "gtmux://pair?url=https://box.example&c=ABCD1234",
            secret: "ignored",
            name: "   "
        )
        XCTAssertEqual(schemeBody["target"], "gtmux://pair?url=https://box.example&c=ABCD1234")
        XCTAssertNil(schemeBody["code"])
        XCTAssertNil(schemeBody["token"])
        XCTAssertNil(schemeBody["name"])

        let shortCodeBody = RemoteServersStore.makeAddRemoteBody(
            target: "192.168.1.20:8765",
            secret: "PAIR-1234",
            name: "Studio"
        )
        XCTAssertEqual(shortCodeBody, [
            "target": "192.168.1.20:8765",
            "code": "PAIR-1234",
            "name": "Studio",
        ])

        let hexCodeBody = RemoteServersStore.makeAddRemoteBody(
            target: "studio.local:8765",
            secret: "0123456789abcdef",
            name: ""
        )
        XCTAssertEqual(hexCodeBody, [
            "target": "studio.local:8765",
            "code": "0123456789abcdef",
        ])

        let tokenBody = RemoteServersStore.makeAddRemoteBody(
            target: "https://server.example",
            secret: "my-long-owner-bearer-token-secret-value",
            name: ""
        )
        XCTAssertEqual(tokenBody, [
            "target": "https://server.example",
            "token": "my-long-owner-bearer-token-secret-value",
        ])
    }

    // Verifies ONB-005: AddRemoteHostState validates inputs, hides the secret field
    // when a complete pairing link is pasted, and toggles macOS/Linux setup guides.
    func testAddRemoteHostStateValidationLinkDetectionAndOSGuides() {
        let state = AddRemoteHostState()
        XCTAssertFalse(state.canSubmit)
        XCTAssertTrue(state.shouldShowSecretField)
        XCTAssertNil(state.expandedPlatform)

        // Plain host without secret cannot submit.
        state.target = "192.168.1.20:8765"
        XCTAssertFalse(state.isLinkDetected)
        XCTAssertTrue(state.shouldShowSecretField)
        XCTAssertFalse(state.canSubmit)

        // Adding a pairing code enables submission.
        state.secret = "4F7K-Q9X2"
        XCTAssertTrue(state.canSubmit)
        XCTAssertEqual(state.requestBody()["code"], "4F7K-Q9X2")

        // Pasting a complete pairing link hides the secret field and enables submit without secret.
        state.secret = ""
        state.target = "https://tunnel.example/p7/#c=abcdef0123456789"
        XCTAssertTrue(state.isLinkDetected)
        XCTAssertFalse(state.shouldShowSecretField)
        XCTAssertTrue(state.canSubmit)

        // Toggle macOS and Linux guides.
        state.toggleGuide(.macos)
        XCTAssertEqual(state.expandedPlatform, .macos)
        state.toggleGuide(.linux)
        XCTAssertEqual(state.expandedPlatform, .linux)
        state.toggleGuide(.linux)
        XCTAssertNil(state.expandedPlatform)

        let macSteps = AddRemoteHostState.steps(for: .macos)
        XCTAssertTrue(macSteps.contains { $0.command == "gtmux pair" })
        XCTAssertTrue(macSteps.contains { $0.command?.contains("brew install") == true })

        let linuxSteps = AddRemoteHostState.steps(for: .linux)
        XCTAssertTrue(linuxSteps.contains { $0.command == "gtmux pair" })
        XCTAssertTrue(linuxSteps.contains { $0.command?.contains("downloads.gtmux.ccy.dev/install.sh") == true })
    }

    // Verifies ONB-005: RemoteServersStore addRemote and removeRemote target local
    // /api/remotes with local bearer auth and decode success and server errors cleanly.
    func testAddAndRemoveRemotePostToLocalServe() async throws {
        var captured: [URLRequest] = []
        let baseURL = try XCTUnwrap(URL(string: "http://127.0.0.1:8765"))
        let store = RemoteServersStore(
            endpointProvider: { (baseURL, "local-owner-tok") },
            asyncHTTPFetcher: { req in
                captured.append(req)
                if req.httpMethod == "POST" {
                    let json = #"{"remote":{"id":"vps","name":"VPS","url":"https://vps.example"}}"#
                    return (Data(json.utf8), 200)
                }
                if req.httpMethod == "DELETE" {
                    return (Data(#"{"ok":true}"#.utf8), 200)
                }
                return nil
            }
        )

        let addResult = await store.addRemote(
            target: "https://vps.example/#c=0123456789abcdef",
            secret: "",
            name: "VPS"
        )
        guard case .success(let added) = addResult else {
            return XCTFail("Expected addRemote to succeed")
        }
        XCTAssertEqual(added.id, "vps")
        XCTAssertEqual(captured.count, 1)
        XCTAssertEqual(captured[0].httpMethod, "POST")
        XCTAssertEqual(captured[0].url?.absoluteString, "http://127.0.0.1:8765/api/remotes")
        XCTAssertEqual(captured[0].value(forHTTPHeaderField: "Authorization"), "Bearer local-owner-tok")

        let removeResult = await store.removeRemote(id: "vps")
        guard case .success = removeResult else {
            return XCTFail("Expected removeRemote to succeed")
        }
        XCTAssertEqual(captured.count, 2)
        XCTAssertEqual(captured[1].httpMethod, "DELETE")
        XCTAssertEqual(captured[1].url?.absoluteString, "http://127.0.0.1:8765/api/remotes?id=vps")
    }

    // Verifies ONB-005: PairingCodeContent mobile app hint matches the progressive mobile flow.
    func testPairingCodeContentUpdatedMobileHint() {
        let l10n = L10n.shared
        let previous = l10n.mode
        defer { l10n.mode = previous }
        l10n.mode = .en
        XCTAssertEqual(PairingDeliveryValues.mobileAppHint(l10n), "Get Started → Pair via QR Code")
        l10n.mode = .zh
        XCTAssertEqual(PairingDeliveryValues.mobileAppHint(l10n), "开始连接 → 扫码配对")
    }
}
