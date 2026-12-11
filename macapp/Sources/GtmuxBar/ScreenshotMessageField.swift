import AppKit
import SwiftUI

/// A native multiline note: normal Return and input-method handling stay with
/// NSTextView; only the explicit send chord is intercepted.
struct MultilineMessageField: NSViewRepresentable {
    @Binding var text: String
    let label: String
    let help: String
    let canSend: () -> Bool
    let onSend: () -> Void
    var focusKey: String? = nil
    var fontSize: CGFloat = 13
    @Environment(\.isEnabled) private var isEnabled

    func makeCoordinator() -> Coordinator { Coordinator(self) }

    func makeNSView(context: Context) -> NSScrollView {
        let scroll = NSScrollView()
        scroll.drawsBackground = false
        scroll.hasVerticalScroller = true
        scroll.autohidesScrollers = true
        let note = MessageTextView()
        note.isRichText = false
        note.isEditable = true
        note.allowsUndo = true
        note.drawsBackground = false
        note.font = .systemFont(ofSize: fontSize)
        note.textColor = .textColor
        note.insertionPointColor = .textColor
        note.textContainerInset = CGSize(width: 8, height: 4)
        note.textContainer?.lineFragmentPadding = 4
        note.isVerticallyResizable = true
        note.isHorizontallyResizable = false
        note.autoresizingMask = [.width]
        note.textContainer?.widthTracksTextView = true
        note.maxSize = CGSize(width: CGFloat.greatestFiniteMagnitude, height: CGFloat.greatestFiniteMagnitude)
        note.delegate = context.coordinator
        scroll.documentView = note
        updateNSView(scroll, context: context)
        return scroll
    }

    func updateNSView(_ scroll: NSScrollView, context: Context) {
        context.coordinator.parent = self
        guard let note = scroll.documentView as? MessageTextView else { return }
        note.isEditable = isEnabled
        note.isSelectable = isEnabled
        let focusKeyChanged = focusKey != nil && context.coordinator.focusKey != focusKey
        if focusKeyChanged {
            context.coordinator.focusKey = focusKey
            note.focusPending = true
        }
        // Do not replace text during composition or ordinary cursor movement.
        if note.string != text && !note.hasMarkedText() {
            let oldLen = (note.string as NSString).length
            let newLen = (text as NSString).length
            let selection = note.selectedRange()
            note.string = text
            let moveToEnd =
                oldLen == 0
                || (selection.location == 0 && newLen > oldLen)
                || selection.location >= oldLen
                || focusKeyChanged
            let targetLocation = moveToEnd ? newLen : min(selection.location, newLen)
            let targetRange = NSRange(location: targetLocation, length: 0)
            note.setSelectedRange(targetRange)
            if moveToEnd {
                if note.focusPending || note.window?.firstResponder !== note {
                    note.moveCaretToEndOnFocus = true
                }
                note.scrollCaretToVisible(targetRange)
                DispatchQueue.main.async { [weak note] in
                    guard let note, !note.hasMarkedText() else { return }
                    let end = (note.string as NSString).length
                    if note.selectedRange().location == end {
                        note.scrollCaretToVisible(NSRange(location: end, length: 0))
                    }
                }
            }
        } else if focusKeyChanged, !note.string.isEmpty, !note.hasMarkedText() {
            // Re-focusing a prefilled composer whose caret sits at 0 moves it to the end.
            if note.selectedRange().location == 0 {
                let endRange = NSRange(location: (note.string as NSString).length, length: 0)
                note.setSelectedRange(endRange)
                if note.focusPending || note.window?.firstResponder !== note {
                    note.moveCaretToEndOnFocus = true
                }
                note.scrollCaretToVisible(endRange)
            }
        }
        if note.font?.pointSize != fontSize { note.font = .systemFont(ofSize: fontSize) }
        note.canSend = canSend
        note.onSend = onSend
        if isEnabled && note.focusPending {
            DispatchQueue.main.async { note.focusIfNeeded() }
        }
        note.setAccessibilityLabel(label)
        note.setAccessibilityHelp(help)
        scroll.toolTip = help
    }

    final class Coordinator: NSObject, NSTextViewDelegate {
        var focusKey: String?
        var parent: MultilineMessageField
        init(_ parent: MultilineMessageField) { self.parent = parent }
        func textDidChange(_ notification: Notification) {
            guard let note = notification.object as? NSTextView, note.isEditable else { return }
            (note as? MessageTextView)?.moveCaretToEndOnFocus = false
            parent.text = note.string
        }
        func textViewDidChangeSelection(_ notification: Notification) {
            guard let note = notification.object as? MessageTextView else { return }
            if note.window?.firstResponder === note {
                note.moveCaretToEndOnFocus = false
            }
        }
    }
}

class MessageTextView: NSTextView {
    var focusPending = false
    var moveCaretToEndOnFocus = false
    override func viewDidMoveToWindow() { super.viewDidMoveToWindow(); focusIfNeeded() }
    func scrollCaretToVisible(_ range: NSRange) {
        if let container = textContainer {
            layoutManager?.ensureLayout(for: container)
        }
        scrollRangeToVisible(range)
    }
    func focusIfNeeded() {
        if isEditable, focusPending, let window {
            let shouldMoveToEnd = moveCaretToEndOnFocus || (!string.isEmpty && selectedRange().location == 0)
            if window.makeFirstResponder(self) {
                focusPending = false
                moveCaretToEndOnFocus = false
                if shouldMoveToEnd && !hasMarkedText() {
                    let endRange = NSRange(location: (string as NSString).length, length: 0)
                    setSelectedRange(endRange)
                    scrollCaretToVisible(endRange)
                    DispatchQueue.main.async { [weak self] in
                        guard let self, !self.hasMarkedText() else { return }
                        let latestEnd = (self.string as NSString).length
                        if self.selectedRange().location == latestEnd {
                            self.scrollCaretToVisible(NSRange(location: latestEnd, length: 0))
                        }
                    }
                }
            }
        }
    }
    var canSend: () -> Bool = { false }
    var onSend: () -> Void = {}

    private func handleSend(_ event: NSEvent) -> Bool {
        let modifiers = event.modifierFlags.intersection([.command, .shift, .option, .control])
        guard [UInt16(36), UInt16(76)].contains(event.keyCode), modifiers == .command else { return false }
        if isEditable && !event.isARepeat && !hasMarkedText() && canSend() { onSend() }
        return true
    }
    override func performKeyEquivalent(with event: NSEvent) -> Bool {
        if handleSend(event) { return true }
        return super.performKeyEquivalent(with: event)
    }
    override func keyDown(with event: NSEvent) {
        if !handleSend(event) { super.keyDown(with: event) }
    }
}

// Compatibility names keep the screenshot flow on the same shared input implementation.
typealias ScreenshotMessageField = MultilineMessageField
typealias ScreenshotNoteTextView = MessageTextView
