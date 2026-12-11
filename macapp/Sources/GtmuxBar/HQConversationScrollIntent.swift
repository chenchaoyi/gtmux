import AppKit
import Combine
import SwiftUI

/// Keep user-scroll observation stable across SwiftUI body updates. AppKit posts
/// both notifications on the main thread; didLive also covers legacy mouse events.
/// When bound to a specific enclosing NSScrollView, notifications from sibling
/// scroll views (such as the sidebar or matter header) are ignored.
@MainActor final class HQConversationScrollIntent: ObservableObject {
    @Published private(set) var generation: UInt64 = 0
    private(set) weak var targetScrollView: NSScrollView?
    private var observation: AnyCancellable?

    init(center: NotificationCenter = .default, targetScrollView: NSScrollView? = nil) {
        self.targetScrollView = targetScrollView
        observation = center.publisher(for: NSScrollView.willStartLiveScrollNotification)
            .merge(with: center.publisher(for: NSScrollView.didLiveScrollNotification))
            .sink { [weak self] notification in
                MainActor.assumeIsolated {
                    guard let self else { return }
                    if let target = self.targetScrollView {
                        guard let sender = notification.object as? NSScrollView, sender === target else {
                            return
                        }
                    }
                    self.generation &+= 1
                }
            }
    }

    func bind(scrollView: NSScrollView?) {
        targetScrollView = scrollView
    }
}

/// Resolves the enclosing NSScrollView of a SwiftUI ScrollView so scroll-intent
/// cancellation only responds to live scrolls on the conversation itself.
struct HQEnclosingScrollViewBinder: NSViewRepresentable {
    let onResolve: (NSScrollView?) -> Void

    func makeNSView(context: Context) -> ProbeView {
        let view = ProbeView()
        view.onResolve = onResolve
        return view
    }

    func updateNSView(_ nsView: ProbeView, context: Context) {
        nsView.onResolve = onResolve
        nsView.resolveEnclosingScrollView()
    }

    final class ProbeView: NSView {
        var onResolve: ((NSScrollView?) -> Void)?
        private weak var lastReported: NSScrollView?

        override func viewDidMoveToSuperview() {
            super.viewDidMoveToSuperview()
            resolveEnclosingScrollView()
        }

        override func viewDidMoveToWindow() {
            super.viewDidMoveToWindow()
            resolveEnclosingScrollView()
        }

        func resolveEnclosingScrollView() {
            let found = enclosingScrollView
            guard found !== lastReported else { return }
            lastReported = found
            onResolve?(found)
        }
    }
}
