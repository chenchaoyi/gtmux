import AppKit
import SwiftUI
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
        XCTAssertEqual(schemeBody["target"], "https://box.example/#c=ABCD1234")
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
        XCTAssertFalse(state.shouldShowSecretField)
        XCTAssertNil(state.expandedPlatform)

        // Plain host without secret cannot submit.
        state.target = "192.168.1.20:8765"
        state.manual = true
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
            asyncFetcher: { _ in nil },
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

    func testMBPAIR001OwnerLinkRequiresAnUnambiguousDestination() {
        let state = AddRemoteHostState()
        for link in ["https://BOX.example/p7/#c=1234ABCD",
                     "gtmux://pair?url=https%3A%2F%2Fbox.example%2Fp7&c=1234ABCD"] {
            state.target = link
            XCTAssertTrue(state.canSubmit)
            XCTAssertEqual(state.address, "https://box.example/p7")
            XCTAssertEqual(state.requestBody(), ["target": "https://box.example/p7/#c=1234ABCD"])
        }
        state.target = "http://studio.local:8765/#c=abcde12345678901"
        XCTAssertEqual(state.address, "http://studio.local:8765")
        for bad in ["", "not a link", "ftp://box.example/#c=1234ABCD",
                    "https://a:b@box.example/#c=1234ABCD", "https://box.example:65536/#c=1234ABCD",
                    "https://box.example/#c=", "https://box.example/#code=1234ABCD",
                    "https://box.example/#g=1234ABCD", "https://box.example/#t=1234ABCD",
                    "https://box.example/#c=1234ABCD&g=1234ABCD",
                    "https://box.example/?t=value#c=1234ABCD",
                    "gtmux://pair?url=https://box.example&c=1234ABCD&c=1234ABCD",
                    "gtmux://share?url=https://box.example&c=1234ABCD"] {
            state.target = bad
            XCTAssertFalse(state.canSubmit, bad)
        }
    }

    func testMBPAIR002SwitchingCredentialsClearsOldSecrets() {
        let state = AddRemoteHostState()
        state.target = "studio.local"
        XCTAssertFalse(state.canSubmit)
        state.toggleGuide(.linux)
        state.manual = true
        XCTAssertNil(state.expandedPlatform)
        XCTAssertEqual(state.address, "http://studio.local:8765")
        state.secret = "invalid"
        XCTAssertFalse(state.canSubmit)
        state.useToken = true
        XCTAssertEqual(state.secret, "")
        state.secret = "ABCD1234"
        state.name = " Studio "
        XCTAssertEqual(state.requestBody(), ["target": "studio.local", "name": "Studio", "token": "ABCD1234"])
        state.busy = true
        XCTAssertFalse(state.canSubmit)
        state.busy = false
        state.target = "server.example"
        XCTAssertTrue(state.secret.isEmpty)
        state.secret = "different"
        state.manual = false
        XCTAssertTrue(state.secret.isEmpty)
        XCTAssertTrue(state.target.isEmpty)
        XCTAssertFalse(state.useToken)
        XCTAssertFalse(state.canSubmit)
    }

    private let serverJSON = #"{"id":"lab","name":"Studio","url":"https://box.example/p7"}"#
    private let ownerLink = "https://box.example/p7/#c=0123456789abcdef"

    @MainActor
    func testMBPAIR003DuplicateRetryAndSuccess() async throws {
        let local = try XCTUnwrap(URL(string: "http://localhost:8765"))
        var responses = [
            (Data(#"{"error":"enroll: HTTP 401 (code expired?)"}"#.utf8), 502),
            (Data(#"{"error":"do not display this payload"}"#.utf8), 502),
            (Data("{\"remote\":\(serverJSON)}".utf8), 200)
        ]
        let store = RemoteServersStore(endpointProvider: { (local, "fixture") }, asyncFetcher: { _ in nil },
                                       asyncHTTPFetcher: { _ in
            guard !responses.isEmpty else { XCTFail("Unexpected POST"); return nil }
            return responses.removeFirst()
        })
        store.remotes = [try JSONDecoder().decode(RemoteServerSummary.self, from: Data(serverJSON.utf8))]
        let state = AddRemoteHostState()
        state.target = ownerLink.replacingOccurrences(of: "p7", with: "p8")
        XCTAssertNil(state.existing(in: store.remotes))
        state.target = ownerLink
        XCTAssertEqual(state.existing(in: store.remotes)?.id, "lab")
        await state.submit(to: store)
        XCTAssertEqual(responses.count, 3)
        state.replacing = true
        await state.submit(to: store)
        XCTAssertEqual(state.error, .invalidCode)
        XCTAssertTrue(state.target.isEmpty)
        state.target = ownerLink
        state.replacing = true
        await state.submit(to: store)
        XCTAssertEqual(state.error, .remoteUnavailable)
        XCTAssertFalse(try XCTUnwrap(state.error).localizedMessage(.shared).contains("payload"))
        XCTAssertEqual(state.target, ownerLink)
        XCTAssertTrue(state.canSubmit)
        await state.submit(to: store)
        XCTAssertEqual(state.connected?.id, "lab")
        XCTAssertTrue(state.target.isEmpty && state.secret.isEmpty)
        XCTAssertFalse(state.canSubmit)
        XCTAssertNil(store.selectedID)
        XCTAssertEqual(store.remotes.count, 1)
        XCTAssertTrue(responses.isEmpty)
    }

    @MainActor
    func testMBPAIR003DelayedListCannotUndoNewSelection() async throws {
        let local = try XCTUnwrap(URL(string: "http://localhost:8765"))
        let started = expectation(description: "List request in flight")
        var pending: CheckedContinuation<Data?, Never>?
        let response = Data("{\"remote\":\(serverJSON)}".utf8)
        let store = RemoteServersStore(endpointProvider: { (local, "fixture") }, asyncFetcher: { request in
            guard request.url?.path == "/api/remotes", request.url?.query == nil else { return nil }
            return await withCheckedContinuation { continuation in
                pending = continuation
                started.fulfill()
            }
        }, asyncHTTPFetcher: { _ in (response, 200) })
        let stale = store.refreshList(probe: false)
        await fulfillment(of: [started], timeout: 3)
        let state = AddRemoteHostState()
        state.target = ownerLink
        await state.submit(to: store)
        store.select(state.connected?.id)
        try XCTUnwrap(pending).resume(returning: Data(#"{"local":{"name":"Local"},"remotes":[]}"#.utf8))
        await stale.value
        XCTAssertEqual(store.selectedRemote?.id, "lab")
    }

    @MainActor
    func testMBPAIR004NativeSheetLayoutsAndViewAction() async throws {
        NativeUIProbe.prepareAccessibility()
        let l10n = L10n.shared
        let previous = l10n.mode
        defer { l10n.mode = previous }
        let sample = try JSONDecoder().decode(RemoteServerSummary.self, from: Data(serverJSON.utf8))
        let output = ProcessInfo.processInfo.environment["GTMUX_PAIRING_PREVIEW_DIR"]
        for language in [LangMode.zh, .en] {
            l10n.mode = language
            for dark in [false, true] {
                for width: CGFloat in [390, 456] {
                    for phase in ["start", "confirm", "manual", "mac", "linux", "existing", "expired", "retry", "success"] {
                        let state = AddRemoteHostState()
                        let store = RemoteServersStore(endpointProvider: { nil })
                        switch phase {
                        case "manual":
                            state.manual = true
                            state.target = "studio.local:8765"
                        case "linux": state.toggleGuide(.linux)
                        case "mac": state.toggleGuide(.macos)
                        case "expired": state.error = .invalidCode
                        case "confirm": state.target = ownerLink
                        case "retry":
                            state.target = ownerLink
                            state.error = .remoteUnavailable
                        case "existing":
                            state.target = ownerLink
                            store.remotes = [sample]
                        case "success":
                            state.connected = sample
                            store.remotes = [sample]
                        default: break
                        }
                        let name = "\(phase)-\(language.rawValue)-\(dark ? "dark" : "light")-\(Int(width))"
                        let sheet = AddRemoteHostSheet(l10n: l10n, store: store, state: state, width: width) { server in
                            store.select(server?.id)
                        }
                        let host = NSHostingView(rootView: sheet
                            .background(Color(nsColor: .windowBackgroundColor))
                            .environment(\.colorScheme, dark ? .dark : .light))
                        let size = host.fittingSize
                        XCTAssertEqual(size.width, width, accuracy: 1, name)
                        XCTAssertLessThan(size.height, 580, name)
                        let window = NSWindow(contentRect: NSRect(origin: .zero, size: size),
                                              styleMask: [.titled], backing: .buffered, defer: false)
                        // A matrix of animated closes can exhaust AppKit's worker pool.
                        window.animationBehavior = .none
                        window.isReleasedWhenClosed = false
                        window.appearance = NSAppearance(named: dark ? .darkAqua : .aqua)
                        window.contentView = host
                        window.orderBack(nil)
                        defer {
                            window.orderOut(nil)
                            window.contentView = nil
                            window.close()
                        }
                        try await Task.sleep(nanoseconds: 60_000_000)
                        host.layoutSubtreeIfNeeded()
                        let view = phase == "success" || phase == "existing"
                        let action = try XCTUnwrap(NativeUIProbe.find(view ? "pair-view" : "pair-connect", in: host), name)
                        let frame = action.accessibilityFrame()
                        XCTAssertFalse(frame.isEmpty, name)
                        XCTAssertTrue(window.frame.contains(frame), name)
                        if phase == "start" {
                            XCTAssertNotNil(NativeUIProbe.find("pair-link", in: host))
                            XCTAssertNil(NativeUIProbe.find("pair-secret", in: host))
                        } else if phase == "manual" {
                            XCTAssertNotNil(NativeUIProbe.find("pair-secret", in: host))
                        } else if phase == "retry" {
                            XCTAssertNotNil(NativeUIProbe.find("pair-error", in: host))
                        }
                        if let output {
                            let dir = URL(fileURLWithPath: output, isDirectory: true)
                            try FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
                            let bitmap = try XCTUnwrap(host.bitmapImageRepForCachingDisplay(in: host.bounds))
                            host.cacheDisplay(in: host.bounds, to: bitmap)
                            try XCTUnwrap(bitmap.representation(using: .png, properties: [:]))
                                .write(to: dir.appendingPathComponent(name + ".png"))
                        }
                        if phase == "start" {
                            let manual = try XCTUnwrap(NativeUIProbe.find("pair-manual", in: host))
                            XCTAssertTrue(manual.accessibilityPerformPress(), name)
                            XCTAssertTrue(state.manual, name)
                        }
                        if view {
                            XCTAssertTrue(action.accessibilityPerformPress(), name)
                            XCTAssertEqual(store.selectedID, sample.id, name)
                        }
                    }
                }
            }
        }

        // Use the same queue as notification badge rendering after the last fixture.
        let ready = expectation(description: "Background work can run after the pairing previews")
        DispatchQueue.global(qos: .userInitiated).async { ready.fulfill() }
        await fulfillment(of: [ready], timeout: 5)
    }
}
