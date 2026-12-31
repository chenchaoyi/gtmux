import AppKit
import XCTest

// Controllers create their own windows. Stop implicit transitions in the
// fixture process while leaving SwiftUI content animations and focus intact.
private final class WindowTransitions {
    private let center: NotificationCenter
    private var tokens: [NSObjectProtocol] = []

    init(center: NotificationCenter = .default) {
        self.center = center
        for name in [NSWindow.didBecomeKeyNotification, NSWindow.willCloseNotification] {
            tokens.append(center.addObserver(forName: name, object: nil, queue: .main) { note in
                guard let window = note.object as? NSWindow else { return }
                MainActor.assumeIsolated { window.animationBehavior = .none }
            })
        }
    }

    deinit {
        for token in tokens { center.removeObserver(token) }
    }
}

class WindowFixtureTestCase: XCTestCase {
    private var transitions: WindowTransitions?

    override func setUp() {
        super.setUp()
        transitions = WindowTransitions()
    }

    override func tearDown() {
        transitions = nil
        super.tearDown()
    }
}

final class WindowFixtureTests: XCTestCase {
    @MainActor func testMWF004WindowTransitionsStayScopedToTheirFixture() {
        _ = NSApplication.shared
        let center = NotificationCenter()
        func probe(_ name: Notification.Name, expected: NSWindow.AnimationBehavior) {
            let window = NSWindow(contentRect: NSRect(x: 0, y: 0, width: 100, height: 100),
                                  styleMask: [.titled], backing: .buffered, defer: true)
            window.isReleasedWhenClosed = false
            defer { window.close() }
            window.animationBehavior = .documentWindow
            center.post(name: name, object: window)
            XCTAssertEqual(window.animationBehavior, expected)
        }

        withExtendedLifetime(WindowTransitions(center: center)) {
            probe(NSWindow.didBecomeKeyNotification, expected: .none)
            probe(NSWindow.willCloseNotification, expected: .none)
        }
        probe(NSWindow.didBecomeKeyNotification, expected: .documentWindow)
        probe(NSWindow.willCloseNotification, expected: .documentWindow)
    }
}
