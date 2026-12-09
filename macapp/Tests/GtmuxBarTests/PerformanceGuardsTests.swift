import Combine
import Foundation
import XCTest
@testable import GtmuxBar

final class PerformanceGuardsTests: XCTestCase {
    func testSPR012HTTPReaderReusesSingleURLSessionWhileEnforcingBoundaries() throws {
        let config = URLSessionConfiguration.ephemeral
        config.protocolClasses = [PerfHTTPFixtureProtocol.self]
        let client = RadarSnapshotHTTP(configuration: config)

        for _ in 0..<6 {
            let req = URLRequest(url: try XCTUnwrap(URL(string: "https://perf.example.test/valid")))
            XCTAssertEqual(client.read(req), Data("[]".utf8))
        }
        XCTAssertEqual(client.sessionCreateCount, 1, "repeated reads must reuse one ephemeral URLSession")

        for blocked in ["redirect", "unauthorized", "oversized"] {
            let req = URLRequest(url: try XCTUnwrap(URL(string: "https://perf.example.test/" + blocked)))
            XCTAssertNil(client.read(req), "blocked boundary must return nil: \(blocked)")
        }
        XCTAssertEqual(client.sessionCreateCount, 1, "boundary checks must keep reusing the same session")
    }

    func testSPR012ReaderServesAgentsResourceAndAwakeViaHTTPWithCLIFallback() {
        let agentsJSON = Data(#"[{"pane_id":"%1","agent":"Codex","status":"idle","task":"ok"}]"#.utf8)
        let resourceJSON = Data(#"{"machine":{"tier":"normal","disk_use_pct":42}}"#.utf8)
        let awakeJSON = Data("""
        {"state":"off","power":"ac","guard":{"installed":false,"healthy":false},
         "system_disablesleep":false,"owned_by_gtmux":false,
         "platform":{"ok":true,"verified":true}}
        """.utf8)

        var httpPaths: [String] = []
        var cliCalls = 0
        var serveAvailable = true

        let reader = RadarSnapshotReader(
            readHTTPPath: { path in
                httpPaths.append(path)
                guard serveAvailable else { return nil }
                switch path {
                case "api/agents": return agentsJSON
                case "api/resource": return resourceJSON
                case "api/awake": return awakeJSON
                default: return nil
                }
            },
            readCLI: { args in
                cliCalls += 1
                switch args {
                case ["agents", "--json"]: return agentsJSON
                case ["resource", "--json"]: return resourceJSON
                case ["awake", "--json"]: return awakeJSON
                default: return nil
                }
            }
        )

        XCTAssertEqual(reader.captureAgents()?.first?.paneID, "%1")
        XCTAssertEqual(reader.captureResource()?.machine.diskUsePct, 42)
        XCTAssertEqual(reader.captureAwake()?.state, "off")
        XCTAssertEqual(cliCalls, 0, "live serve must avoid CLI forks for agents, resource, and awake")
        XCTAssertEqual(httpPaths, ["api/agents", "api/resource", "api/awake"])

        serveAvailable = false
        XCTAssertEqual(reader.captureResource()?.machine.diskUsePct, 42)
        XCTAssertEqual(reader.captureAwake()?.state, "off")
        XCTAssertEqual(cliCalls, 2, "unavailable serve must fall back cleanly to CLI")
    }

    func testSPR012AgentStoreAndServerModeStoreSuppressNoOpPublishes() throws {
        let snapA = Data(#"[{"pane_id":"%1","agent":"Codex","status":"idle","task":"same"}]"#.utf8)
        let snapB = Data(#"[{"pane_id":"%1","agent":"Codex","status":"working","task":"same"}]"#.utf8)
        let lock = NSLock()
        var currentSnap = snapA

        let store = AgentStore(readPoll: { _ in
            lock.lock(); defer { lock.unlock() }
            return currentSnap
        })

        var agentPublishes = 0
        let firstPublish = expectation(description: "initial refresh publishes once")
        let changePublish = expectation(description: "changed refresh publishes once")
        let sub = store.$agents.dropFirst().sink { rows in
            agentPublishes += 1
            if agentPublishes == 1 { firstPublish.fulfill() }
            if agentPublishes == 2 && rows.first?.status == "working" { changePublish.fulfill() }
        }
        defer { sub.cancel() }

        store.refresh()
        wait(for: [firstPublish], timeout: 2)

        // Five consecutive identical refreshes must emit zero additional SwiftUI updates.
        for _ in 0..<5 {
            store.refresh()
            RunLoop.main.run(until: Date().addingTimeInterval(0.05))
        }
        XCTAssertEqual(agentPublishes, 1, "unchanged polls must not re-publish @Published agents")

        lock.lock(); currentSnap = snapB; lock.unlock()
        store.refresh()
        wait(for: [changePublish], timeout: 2)
        XCTAssertEqual(agentPublishes, 2)

        // ServerModeStore suppresses unchanged publishes and supports sleep stop/resume.
        let statusOff = try JSONDecoder().decode(ServerModeStatus.self, from: Data("""
        {"state":"off","power":"ac","guard":{"installed":false,"healthy":false},
         "system_disablesleep":false,"owned_by_gtmux":false,
         "platform":{"ok":true,"verified":true}}
        """.utf8))
        let smStore = ServerModeStore(readAwake: { statusOff })
        var smPublishes = 0
        let smFirst = expectation(description: "initial server-mode status publishes once")
        let smSub = smStore.$status.dropFirst().sink { _ in
            smPublishes += 1
            if smPublishes == 1 { smFirst.fulfill() }
        }
        defer { smSub.cancel() }

        smStore.start(interval: 60)
        XCTAssertTrue(smStore.isPolling)
        wait(for: [smFirst], timeout: 2)

        for _ in 0..<3 {
            smStore.refresh()
            RunLoop.main.run(until: Date().addingTimeInterval(0.05))
        }
        XCTAssertEqual(smPublishes, 1, "unchanged ServerModeStatus must not re-publish")

        smStore.stop()
        XCTAssertFalse(smStore.isPolling, "sleep must pause ServerModeStore polling timer")
        smStore.resume()
        XCTAssertTrue(smStore.isPolling, "wake must resume ServerModeStore polling timer")
        smStore.stop()
    }

    func testSPR012AwakeBreathingCadenceIsTwoFPS() {
        XCTAssertEqual(AppDelegate.awakeTimerInterval, 0.5, accuracy: 0.0001)
        XCTAssertEqual(AppDelegate.awakeCycleDuration, 2.4, accuracy: 0.0001)
    }
}

private final class PerfHTTPFixtureProtocol: URLProtocol, @unchecked Sendable {
    override class func canInit(with request: URLRequest) -> Bool { true }
    override class func canonicalRequest(for request: URLRequest) -> URLRequest { request }
    override func startLoading() {
        guard let url = request.url else { return }
        if url.path == "/redirect" {
            let target = URLRequest(url: URL(string: "https://external.example.test/valid")!)
            let response = HTTPURLResponse(url: url, statusCode: 302, httpVersion: "HTTP/1.1",
                                           headerFields: ["Location": target.url!.absoluteString])!
            client?.urlProtocol(self, wasRedirectedTo: target, redirectResponse: response)
            return
        }
        let status = url.path == "/unauthorized" ? 403 : 200
        let response = HTTPURLResponse(url: url, statusCode: status, httpVersion: "HTTP/1.1",
                                       headerFields: ["Content-Type": "application/json"])!
        client?.urlProtocol(self, didReceive: response, cacheStoragePolicy: .notAllowed)
        let body = url.path == "/oversized" ? Data(repeating: 120, count: 4_194_305) : Data("[]".utf8)
        client?.urlProtocol(self, didLoad: body)
        client?.urlProtocolDidFinishLoading(self)
    }
    override func stopLoading() {}
}
