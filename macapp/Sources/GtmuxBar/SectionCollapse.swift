import SwiftUI

/// SectionCollapse remembers which popover sections the user folded (A4), so the
/// choice survives reopen. The count stays visible when a section is collapsed.
final class SectionCollapse: ObservableObject {
    static let shared = SectionCollapse()
    @Published private var collapsed: Set<String>
    private let key = "popover.collapsedSections"

    private let defaults: UserDefaults

    init(defaults: UserDefaults = .standard) {
        self.defaults = defaults
        let raw = defaults.string(forKey: key) ?? ""
        collapsed = Set(raw.split(separator: ",").map(String.init))
    }

    /// The errored and needs-review sections fold on their own keys so folding Idle
    /// never hides errored or unreviewed sessions.
    private func key(_ s: Status, errored: Bool, needsReview: Bool) -> String {
        if errored { return "errored" }
        if needsReview { return "needs_review" }
        return s.rawValue
    }

    func isCollapsed(_ s: Status, errored: Bool = false, needsReview: Bool = false) -> Bool {
        collapsed.contains(key(s, errored: errored, needsReview: needsReview))
    }

    enum ExternalGroup: String { case elsewhere, external }
    func isCollapsed(_ group: ExternalGroup) -> Bool { collapsed.contains(group.rawValue) }
    func toggle(_ group: ExternalGroup) { toggleKey(group.rawValue) }

    func toggle(_ s: Status, errored: Bool = false, needsReview: Bool = false) {
        toggleKey(key(s, errored: errored, needsReview: needsReview))
    }

    private func toggleKey(_ k: String) {
        if collapsed.contains(k) { collapsed.remove(k) } else { collapsed.insert(k) }
        defaults.set(collapsed.sorted().joined(separator: ","), forKey: key)
    }
}
