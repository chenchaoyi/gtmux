import XCTest
@testable import GtmuxBar

final class RemoteAccessDetectionTests: XCTestCase {
    private func makeAgentsDir() throws -> URL {
        let dir = FileManager.default.temporaryDirectory
            .appendingPathComponent("gtmux-remote-access-test-\(UUID().uuidString)", isDirectory: true)
        try FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
        addTeardownBlock { try? FileManager.default.removeItem(at: dir) }
        return dir
    }

    private func touch(_ dir: URL, _ name: String) throws {
        let url = dir.appendingPathComponent(name)
        try Data("<plist/>".utf8).write(to: url)
    }

    func testDetectsDirectModeFromRemoteLinkPlist() throws {
        let dir = try makeAgentsDir()
        try touch(dir, "com.gtmux.serve.plist")
        try touch(dir, "com.gtmux.remotelink.plist")

        let remote = RemoteAccess(agentsDir: dir.path)
        XCTAssertEqual(remote.mode, .anywhere)
        XCTAssertEqual(remote.backend, .selfHosted)
    }

    func testDetectsDirectModeFromLegacySelfTunnelPlist() throws {
        let dir = try makeAgentsDir()
        try touch(dir, "com.gtmux.serve.plist")
        try touch(dir, "com.gtmux.selftunnel.plist")

        let remote = RemoteAccess(agentsDir: dir.path)
        XCTAssertEqual(remote.mode, .anywhere)
        XCTAssertEqual(remote.backend, .selfHosted)
    }

    func testDetectsStandardLanAndOffModes() throws {
        let dir = try makeAgentsDir()
        XCTAssertEqual(RemoteAccess(agentsDir: dir.path).mode, .off)
        XCTAssertEqual(RemoteAccess(agentsDir: dir.path).backend, .none)

        try touch(dir, "com.gtmux.serve.plist")
        let lan = RemoteAccess(agentsDir: dir.path)
        XCTAssertEqual(lan.mode, .lan)
        XCTAssertEqual(lan.backend, .none)

        try touch(dir, "com.gtmux.tunnel.plist")
        let standard = RemoteAccess(agentsDir: dir.path)
        XCTAssertEqual(standard.mode, .anywhere)
        XCTAssertEqual(standard.backend, .cloudflare)
    }
}
