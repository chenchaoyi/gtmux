import Foundation
import XCTest
@testable import GtmuxBar

final class UpdaterReliabilityTests: XCTestCase {
    // MUN-001: CLI-only updates complete cleanly on exit:0 and detached PATH preserves Homebrew dirs.
    func testCLIOnlyUpdateCompletesWithoutFalseFailureAndPreservesHomebrewPATH() {
        XCTAssertEqual(
            postExitZeroAction(
                secondsSinceExitZero: 0.5,
                grace: 12,
                runningVersion: "1.0.239",
                installedVersion: "1.0.239",
                expectsAppUpdate: false
            ),
            .complete
        )
        XCTAssertEqual(
            postExitZeroAction(
                secondsSinceExitZero: 20,
                grace: 12,
                runningVersion: "1.0.239",
                installedVersion: "1.0.239",
                expectsAppUpdate: false
            ),
            .complete
        )
        XCTAssertEqual(
            postExitZeroAction(
                secondsSinceExitZero: 20,
                grace: 12,
                runningVersion: "1.0.239",
                installedVersion: "1.0.239",
                expectsAppUpdate: true
            ),
            .fail
        )

        let cliOnlyJSON = Data(#"{"current":"1.0.238","latest":"1.0.239","update":true,"cli_update":true,"app_update":false}"#.utf8)
        let parsed = Updater.parseCheckResult(cliOnlyJSON)
        XCTAssertEqual(parsed?.update, true)
        XCTAssertEqual(parsed?.cliUpdate, true)
        XCTAssertEqual(parsed?.appUpdate, false)

        let env = Updater.detachedEnvironment(base: ["PATH": "/usr/bin:/bin"], home: "/Users/example")
        let pathParts = (env["PATH"] ?? "").split(separator: ":").map(String.init)
        XCTAssertTrue(pathParts.contains("/opt/homebrew/bin"), "PATH missing /opt/homebrew/bin: \(pathParts)")
        XCTAssertTrue(pathParts.contains("/usr/local/bin"), "PATH missing /usr/local/bin: \(pathParts)")
        XCTAssertTrue(pathParts.contains("/Users/example/.local/bin"), "PATH missing ~/.local/bin: \(pathParts)")
    }

    // MUN-002: Notification action handling executes callbacks on the main thread when invoked off-main.
    func testNotificationActionDispatchesOnMainThread() {
        let mgr = NotificationManager()
        let expJump = expectation(description: "jump runs on main thread")
        let expText = expectation(description: "text reply runs on main thread")
        var jumpOnMain = false
        var textOnMain = false

        mgr.start(
            onJump: { pane in
                jumpOnMain = Thread.isMainThread && pane == "%7"
                expJump.fulfill()
            },
            onSendText: { pane, text in
                textOnMain = Thread.isMainThread && pane == "%8" && text == "yes"
                expText.fulfill()
            }
        )

        let expDone1 = expectation(description: "jump completion")
        let expDone2 = expectation(description: "text completion")
        DispatchQueue.global(qos: .userInitiated).async {
            mgr.dispatchNotificationAction(action: "JUMP", pane: "%7") {
                expDone1.fulfill()
            }
            mgr.dispatchNotificationAction(action: "REPLY_TEXT", pane: "%8", userText: "yes") {
                expDone2.fulfill()
            }
        }

        wait(for: [expJump, expText, expDone1, expDone2], timeout: 5)
        XCTAssertTrue(jumpOnMain, "onJump must execute on main thread")
        XCTAssertTrue(textOnMain, "onSendText must execute on main thread")
    }
}
