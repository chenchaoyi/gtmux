import Darwin
import Foundation
import XCTest
@testable import GtmuxBar

// STM-001: Paths.storageLayout survives APFS st_dev renumbering across macOS
// reboots while rejecting altered marker inodes or zeroed device numbers.
final class PathsRebootTests: XCTestCase {
    private func makePrivateDir(_ path: String) throws -> stat {
        try FileManager.default.createDirectory(atPath: path, withIntermediateDirectories: true, attributes: [.posixPermissions: 0o700])
        var st = stat()
        XCTAssertEqual(lstat(path, &st), 0)
        return st
    }

    private func writePrivateFile(_ path: String, _ text: String) throws {
        let data = Data(text.utf8)
        XCTAssertTrue(FileManager.default.createFile(atPath: path, contents: data, attributes: [.posixPermissions: 0o600]))
    }

    // STM-001
    func testStorageLayoutSurvivesRebootDevRenumberingAndRejectsTamperedInode() throws {
        let root = URL(fileURLWithPath: NSTemporaryDirectory())
            .appendingPathComponent("gtmux-paths-reboot-\(UUID().uuidString)").path
        defer { try? FileManager.default.removeItem(atPath: root) }

        _ = try makePrivateDir(root)
        let markStat = try makePrivateDir(root + "/.storage-purpose")
        let ino = UInt64(markStat.st_ino)
        let journalPath = root + "/.storage-layout-transition.json"

        // Simulated pre-reboot APFS st_dev (different from live rootStat.st_dev) with matching inode.
        try writePrivateFile(journalPath, """
        {"Version":4,"Phase":"categories-active","Marker":{"Dev":99999991,"Inode":\(ino)}}
        """)
        XCTAssertEqual(Paths.storageLayout(at: root), .categories)

        // Tampered inode must still return .unavailable.
        try? FileManager.default.removeItem(atPath: journalPath)
        try writePrivateFile(journalPath, """
        {"Version":4,"Phase":"categories-active","Marker":{"Dev":99999991,"Inode":\(ino + 1)}}
        """)
        XCTAssertEqual(Paths.storageLayout(at: root), .unavailable)

        // Zero Dev must still return .unavailable.
        try? FileManager.default.removeItem(atPath: journalPath)
        try writePrivateFile(journalPath, """
        {"Version":4,"Phase":"categories-active","Marker":{"Dev":0,"Inode":\(ino)}}
        """)
        XCTAssertEqual(Paths.storageLayout(at: root), .unavailable)
    }
}
