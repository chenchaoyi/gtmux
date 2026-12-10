import XCTest
@testable import GtmuxScreenshot

final class SensitiveTextScannerTests: XCTestCase {
    func testSMU001_DetectsSecretsAndPIIWithoutFalsePositivesOnCodeIdentifiers() {
        let apiLine = "OPENAI_API_KEY=sk-proj-AbCdEf1234567890GhIjKlMnOpQrStUvWxYz"
        let apiMatches = SensitiveTextScanner.matches(in: apiLine)
        XCTAssertFalse(apiMatches.isEmpty)
        XCTAssertEqual(apiMatches.first?.kind, .secret)

        let ghLine = "token: ghp_1234567890abcdefABCDEF1234567890abcd"
        let ghMatches = SensitiveTextScanner.matches(in: ghLine)
        XCTAssertEqual(ghMatches.first?.kind, .secret)

        let pwLine = "密码：MyS3cretPass!99"
        let pwMatches = SensitiveTextScanner.matches(in: pwLine)
        XCTAssertEqual(pwMatches.first?.kind, .password)
        XCTAssertEqual(String(pwLine[pwMatches[0].range]), "MyS3cretPass!99")

        let emailPhone = "Contact alice.dev@example.com or 13812345678 at 10.24.5.18"
        let epMatches = SensitiveTextScanner.matches(in: emailPhone)
        XCTAssertEqual(epMatches.map(\.kind), [.email, .phone, .ipAddress])

        // Plain git SHA, UUID, loopback IP, and camelCase identifiers must NOT trigger false positives.
        let safeLines = [
            "commit 407bee605fa14e42070912861f47c607aebf02d29",
            "id=550e8400-e29b-41d4-a716-446655440000",
            "Listening on 127.0.0.1:8080",
            "ScreenshotEditorWindowControllerDelegateMethod",
            "token: true",
        ]
        for safe in safeLines {
            XCTAssertTrue(SensitiveTextScanner.matches(in: safe).isEmpty, "Unexpected match in: \(safe)")
        }
    }
}
