import AppKit
import SwiftUI

// The source outline and author order match the phone. Mac presentation labels
// distinguish the sessions table, supplemental HQ notes and handoff entries.

struct BoardOutlineView: View {
    let markdown: String
    let p: Theme.Palette
    let l10n: L10n
    var snapshot = false
    var embedded = false
    var onFocusPane: ((String) -> Void)? = nil

    @State private var openingPane = false
    @State private var focusError: String?
    @State private var open: Set<String> = []
    @State private var seeded = false

    var body: some View {
        let sections = BoardOutline.parse(markdown)
        let ask = snapshot ? nil : BoardPresentation.attention(sections)
        let visible = BoardPresentation.visible(sections, liftedID: ask?.id)
        let stack = LazyVStack(alignment: .leading, spacing: 0) {
            if let ask {
                askBand(ask, p)
            }
            ForEach(visible) { sec in
                sectionRow(sec, liftedID: ask?.id)
            }
        }
        Group {
            if embedded {
                stack
            } else {
                ScrollView {
                    stack
                        .frame(maxWidth: 920, alignment: .leading)
                        .padding(.horizontal, 20)
                        .padding(.vertical, 16)
                        .frame(maxWidth: .infinity)
                }
            }
        }
        .overlay(alignment: .topTrailing) {
            if openingPane {
                ProgressView().controlSize(.small).padding(8)
                    .accessibilityLabel(l10n.tr("Opening pane", "正在打开窗格"))
            }
        }
        .environment(\.openURL, OpenURLAction { url in
            guard !snapshot, let pane = BoardPaneReference.target(url) else { return .discarded }
            if let onFocusPane {
                onFocusPane(pane)
            } else {
                focus(pane)
            }
            return .handled
        })
        .alert(l10n.tr("Unable to open pane", "无法打开窗格"), isPresented: Binding(
            get: { focusError != nil }, set: { if !$0 { focusError = nil } }
        )) {
            Button(l10n.tr("OK", "好"), role: .cancel) { focusError = nil }
        } message: {
            Text(focusError ?? "")
        }
        .onAppear {
            guard !snapshot, !seeded, let first = visible.first(where: { !$0.title.isEmpty }) else { return }
            seeded = true
            open = [first.id]
        }
    }

    /// The lifted section: HQ's own words, under a heading in the attention colour.
    @ViewBuilder private func askBand(_ sec: BoardSection, _ p: Theme.Palette) -> some View {
        VStack(alignment: .leading, spacing: 8) {
            HStack(spacing: 8) {
                Image(systemName: "exclamationmark.circle.fill")
                    .font(.system(size: 15, weight: .semibold)).foregroundStyle(Theme.Status.waiting)
                Text(BoardPresentation.title(sec.title, zh: l10n.lang == "zh"))
                    .font(HQTypography.rowTitle)
                    .foregroundStyle(Theme.Status.waiting)
                Spacer()
            }
            MarkdownBlocks(blocks: Markdown.parseBlocks(sec.body), p: p, spacing: 8, paneLinks: !snapshot)
        }
        .padding(.horizontal, 14)
        .padding(.vertical, 12)
        .background(RoundedRectangle(cornerRadius: 10, style: .continuous).fill(Theme.Status.waiting.opacity(0.07)))
        .overlay(RoundedRectangle(cornerRadius: 10, style: .continuous).stroke(Theme.Status.waiting.opacity(0.28), lineWidth: 1))
        .padding(.bottom, 12)
    }

    @ViewBuilder private func sectionRow(_ sec: BoardSection, liftedID: String?) -> some View {
        let shown = open.contains(sec.id) || sec.title.isEmpty
        let children = BoardPresentation.visible(sec.children, liftedID: liftedID)
        let title = BoardPresentation.title(sec.title, zh: l10n.lang == "zh")
        VStack(alignment: .leading, spacing: 0) {
            if !sec.title.isEmpty {
                Button {
                    toggle(sec.id)
                } label: {
                    HStack(alignment: .center, spacing: 8) {
                        BoardDisclosureGlyph(expanded: shown, p: p)
                        Text(title)
                            .font(HQTypography.rowTitle)
                            .foregroundStyle(p.fg)
                            .lineLimit(shown ? nil : 2)
                            .multilineTextAlignment(.leading)
                        Spacer(minLength: 8)
                        if let n = BoardPresentation.count(sec, children: children) {
                            Text("\(n)")
                                .font(HQTypography.caption.monospacedDigit())
                                .foregroundStyle(p.fg2)
                                .padding(.horizontal, 7)
                                .padding(.vertical, 2)
                                .background(Capsule().fill(p.rowSelected.opacity(0.55)))
                                .overlay(Capsule().stroke(p.divider, lineWidth: 1))
                        }
                    }
                    .padding(.horizontal, 8)
                    .padding(.vertical, 8)
                    .frame(maxWidth: .infinity, minHeight: 44, alignment: .leading)
                    .contentShape(Rectangle())
                }
                .buttonStyle(.plain)
                .modifier(BoardHoverChrome(hoverFill: p.rowSelected.opacity(0.55), cornerRadius: 8))
                .help(BoardPresentation.isSessions(sec.title)
                      ? l10n.tr("Sessions recorded in HQ’s latest board update.", "HQ 最近一次更新时记录的会话。")
                      : title == l10n.tr("Handoff log", "交接记录")
                        ? l10n.tr("Notes retained for HQ handoff and continuity.", "HQ 保留的交接和工作记录。") : title)
                .accessibilityValue(l10n.tr(shown ? "Expanded" : "Collapsed", shown ? "已展开" : "已收起"))
                Divider().overlay(p.divider)
            }
            if shown {
                if sec.id != liftedID {
                    ForEach(Array(BoardPresentation.body(sec).enumerated()), id: \.offset) { i, group in
                        if group.notes {
                            notesRow(group.blocks, id: "\(sec.id):notes:\(i)")
                                .padding(.leading, 16)
                        } else {
                            MarkdownBlocks(blocks: group.blocks, p: p, spacing: 10, foldRows: true, clampProse: true, paneLinks: !snapshot)
                                .padding(.vertical, 10)
                        }
                    }
                }
                ForEach(children) { kid in
                    entryRow(kid)
                }
            }
        }
    }

    @ViewBuilder private func entryRow(_ kid: BoardSection) -> some View {
        let shown = open.contains(kid.id)
        VStack(alignment: .leading, spacing: 0) {
            Divider().overlay(p.divider)
            Button {
                toggle(kid.id)
            } label: {
                HStack(alignment: .center, spacing: 8) {
                    BoardDisclosureGlyph(expanded: shown, p: p)
                    Text(BoardPresentation.title(kid.title, zh: l10n.lang == "zh"))
                        .font(HQTypography.rowTitle)
                        .foregroundStyle(p.fg2)
                        .lineLimit(shown ? nil : 2)
                        .multilineTextAlignment(.leading)
                    Spacer(minLength: 6)
                }
                .padding(.horizontal, 8)
                .padding(.vertical, 6)
                .frame(maxWidth: .infinity, minHeight: 44, alignment: .leading)
                .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            .modifier(BoardHoverChrome(hoverFill: p.rowSelected.opacity(0.55), cornerRadius: 8))
            .accessibilityValue(l10n.tr(shown ? "Expanded" : "Collapsed", shown ? "已展开" : "已收起"))
            if shown, !kid.body.isEmpty {
                MarkdownBlocks(blocks: Markdown.parseBlocks(kid.body), p: p, spacing: 9, foldRows: true, clampProse: true, paneLinks: !snapshot)
                    .padding(.leading, 8)
                    .padding(.bottom, 10)
            }
        }
        // An entry belongs to the section above it, and the indent is what says so.
        .padding(.leading, 16)
    }

    private func notesRow(_ blocks: [MDBlock], id: String) -> some View {
        let shown = open.contains(id)
        return VStack(alignment: .leading, spacing: 0) {
            Button { toggle(id) } label: {
                HStack(spacing: 8) {
                    BoardDisclosureGlyph(expanded: shown, p: p)
                    Text(l10n.tr("HQ notes", "HQ 备注"))
                        .font(HQTypography.rowTitle).foregroundStyle(p.fg2)
                    Spacer(minLength: 0)
                }
                .padding(.horizontal, 8)
                .padding(.vertical, 6)
                .frame(maxWidth: .infinity, minHeight: 44, alignment: .leading)
                .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            .modifier(BoardHoverChrome(hoverFill: p.rowSelected.opacity(0.55), cornerRadius: 8))
            .help(l10n.tr("Supplemental handoff and diagnostic notes from HQ.", "HQ 记录的交接和检查情况等补充信息。"))
            .accessibilityValue(l10n.tr(shown ? "Expanded" : "Collapsed", shown ? "已展开" : "已收起"))
            if shown {
                MarkdownBlocks(blocks: blocks, p: p, spacing: 9, foldRows: true, paneLinks: !snapshot)
                    .padding(.leading, 32).padding(.bottom, 12)
            }
        }
    }

    private func focus(_ pane: String) {
        guard !openingPane else { return }
        openingPane = true
        let zh = l10n.lang == "zh"
        DispatchQueue.global(qos: .userInitiated).async {
            let result = GtmuxCLI.captureResult(["focus", pane])
            DispatchQueue.main.async {
                openingPane = false
                focusError = BoardPaneReference.failureMessage(
                    pane: pane, status: result.status, stderr: result.stderr, zh: zh)
            }
        }
    }

    private func toggle(_ id: String) {
        if open.contains(id) { open.remove(id) } else { open.insert(id) }
    }
}

/// One stacked field of a table row: a column heading and its cell.
struct MDField: Equatable {
    let label: String
    let value: [MDInline]
}

/// stackFields pairs a row's cells with their column headings, dropping the empty ones.
///
/// Half the board's cells are `—` or blank, and a label with nothing after it is noise —
/// the same rule the phone's `stackRows` applies, so a row is the same height wherever it
/// is read.
func stackFields(header: [[MDInline]], row: [[MDInline]]) -> [MDField] {
    row.dropFirst().enumerated().compactMap { i, cell in
        let text = mdPlain(cell).trimmingCharacters(in: .whitespaces)
        guard !text.isEmpty, text != "—", text != "-" else { return nil }
        return MDField(label: mdPlain(header.count > i + 1 ? header[i + 1] : [])
            .trimmingCharacters(in: .whitespaces), value: cell)
    }
}

/// What a closed row shows beside its head, so a reader can find the one they want
/// without opening any of them: the first non-empty field.
func rowSubtitle(header: [[MDInline]], row: [[MDInline]]) -> String {
    stackFields(header: header, row: row).first.map { mdPlain($0.value) } ?? ""
}

/// One table row as a card, foldable with a full-row clickable header, hover chrome,
/// flexible field labels, and long-cell clamping.
struct TableCard: View {
    @Environment(\.markdownTypography) private var typography
    @Environment(\.openURL) private var openURL
    let header: [[MDInline]]
    let row: [[MDInline]]
    let p: Theme.Palette
    let fold: Bool
    let index: Int
    var paneLinks: Bool = false

    @State private var open = false
    @State private var expandedCells: Set<Int> = []

    private var disclosureLabel: String {
        let verb = open ? L10n.shared.tr("Collapse", "收起") : L10n.shared.tr("Expand", "展开")
        return "\(verb) \(mdPlain(row.first ?? []))"
    }

    private var headerPane: String? {
        guard paneLinks else { return nil }
        return BoardPaneReference.firstPane(in: mdPlain(row.first ?? []))
    }

    var body: some View {
        let shut = fold && !open
        let fields = stackFields(header: header, row: row)
        VStack(alignment: .leading, spacing: 0) {
            if fold {
                HStack(alignment: .center, spacing: 8) {
                    Button { open.toggle() } label: {
                        HStack(alignment: .center, spacing: 8) {
                            BoardDisclosureGlyph(expanded: !shut, p: p)
                            mdSpansText(row.first ?? [], size: typography.heading3, weight: .semibold, p: p, paneLinks: false)
                                .lineLimit(shut ? 1 : 2)
                                .fixedSize(horizontal: false, vertical: true)
                            let sub = rowSubtitle(header: header, row: row)
                            if !sub.isEmpty {
                                Text(sub)
                                    .font(.system(size: typography.caption))
                                    .foregroundStyle(p.fg2)
                                    .lineLimit(1)
                                    .truncationMode(.tail)
                            }
                            Spacer(minLength: 4)
                        }
                        .padding(.horizontal, 10)
                        .padding(.vertical, 8)
                        .frame(maxWidth: .infinity, minHeight: 44, alignment: .leading)
                        .contentShape(Rectangle())
                    }
                    .buttonStyle(.plain)
                    .modifier(BoardHoverChrome(hoverFill: p.rowSelected.opacity(0.6), cornerRadius: 8))
                    .accessibilityLabel(Text(disclosureLabel))
                    .accessibilityValue(L10n.shared.tr(open ? "Expanded" : "Collapsed", open ? "已展开" : "已收起"))

                    if let pane = headerPane, let url = URL(string: "gtmux-board://pane/" + pane.dropFirst()) {
                        Button {
                            openURL(url)
                        } label: {
                            HStack(spacing: 4) {
                                Image(systemName: "arrow.up.forward.square")
                                    .font(.system(size: 12, weight: .medium))
                                Text(pane)
                                    .font(.system(size: 11, weight: .medium, design: .monospaced))
                            }
                            .foregroundStyle(Color.accentColor)
                            .padding(.horizontal, 8)
                            .padding(.vertical, 4)
                            .background(Color.accentColor.opacity(0.10), in: RoundedRectangle(cornerRadius: 6, style: .continuous))
                            .overlay(RoundedRectangle(cornerRadius: 6, style: .continuous).strokeBorder(Color.accentColor.opacity(0.25), lineWidth: 1))
                        }
                        .buttonStyle(.plain)
                        .modifier(BoardHoverChrome(hoverFill: Color.accentColor.opacity(0.12), cornerRadius: 6))
                        .padding(.trailing, 8)
                        .help(L10n.shared.tr("Open pane \(pane)", "跳转到窗格 \(pane)"))
                    }
                }
            } else if let first = row.first {
                mdSpansText(first, size: typography.heading3, weight: .semibold, p: p, paneLinks: paneLinks)
                    .padding(.horizontal, 12)
                    .padding(.top, 10)
                    .padding(.bottom, 6)
            }
            if !shut && !fields.isEmpty {
                Divider().overlay(p.divider)
                VStack(alignment: .leading, spacing: 8) {
                    ForEach(Array(fields.enumerated()), id: \.offset) { idx, f in
                        let longCell = mdPlainLength(f.value) > MDProseClampChars
                        let cellOpen = expandedCells.contains(idx)
                        HStack(alignment: .firstTextBaseline, spacing: 12) {
                            Text(f.label)
                                .font(.system(size: typography.caption, weight: .medium))
                                .foregroundStyle(p.fg3)
                                .frame(minWidth: 80, maxWidth: 120, alignment: .leading)
                                .fixedSize(horizontal: false, vertical: true)
                            VStack(alignment: .leading, spacing: 4) {
                                mdSpansText(f.value, size: typography.body, weight: .regular, p: p, paneLinks: paneLinks)
                                    .lineLimit(longCell && !cellOpen ? MDProseClampLines : nil)
                                    .fixedSize(horizontal: false, vertical: true)
                                if longCell {
                                    Button {
                                        if cellOpen { expandedCells.remove(idx) } else { expandedCells.insert(idx) }
                                    } label: {
                                        Text(L10n.shared.tr(cellOpen ? "Collapse" : "Show more", cellOpen ? "收起" : "展开全文"))
                                            .font(.system(size: typography.caption, weight: .medium))
                                            .foregroundStyle(Color.accentColor)
                                    }
                                    .buttonStyle(.plain)
                                }
                            }
                            .frame(maxWidth: .infinity, alignment: .leading)
                        }
                    }
                }
                .padding(.horizontal, 12)
                .padding(.vertical, 10)
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(
            RoundedRectangle(cornerRadius: 8, style: .continuous)
                .fill(shut ? p.rowSelected.opacity(0.24) : p.rowSelected.opacity(0.42))
        )
        .overlay(
            RoundedRectangle(cornerRadius: 8, style: .continuous)
                .strokeBorder(p.divider, lineWidth: 1)
        )
        .padding(.vertical, 3)
    }
}

/// Shared SF Symbol disclosure chevron (>= 14pt, smooth 90-degree rotation per UI-CRAFT §2).
struct BoardDisclosureGlyph: View {
    let expanded: Bool
    let p: Theme.Palette

    var body: some View {
        Image(systemName: "chevron.right")
            .font(.system(size: 14, weight: .semibold))
            .foregroundStyle(p.fg2)
            .rotationEffect(.degrees(expanded ? 90 : 0))
            .animation(.easeInOut(duration: 0.16), value: expanded)
            .frame(width: 24, height: 24)
            .contentShape(Rectangle())
            .accessibilityHidden(true)
    }
}

/// Reusable hover surface tint + leak-free pointing hand cursor for interactive board controls.
struct BoardHoverChrome: ViewModifier {
    let hoverFill: Color
    var cornerRadius: CGFloat = 8
    var pointingHand: Bool = true
    @State private var hovering = false

    func body(content: Content) -> some View {
        content
            .background(
                RoundedRectangle(cornerRadius: cornerRadius, style: .continuous)
                    .fill(hovering ? hoverFill : Color.clear)
            )
            .contentShape(RoundedRectangle(cornerRadius: cornerRadius, style: .continuous))
            .onHover { over in
                if over {
                    if !hovering {
                        hovering = true
                        if pointingHand { NSCursor.pointingHand.push() }
                    }
                } else if hovering {
                    hovering = false
                    if pointingHand { NSCursor.pop() }
                }
            }
            .onDisappear {
                if hovering {
                    hovering = false
                    if pointingHand { NSCursor.pop() }
                }
            }
    }
}
