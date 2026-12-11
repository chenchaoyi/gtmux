import SwiftUI

/// Interactive HQ Calibration panel: 30-day scorecard, per-category proactivity overrides,
/// omission reporting form, and recent feedback capture into Knowledge Base.
struct HQCalibrationView: View {
    @ObservedObject var l10n: L10n
    @ObservedObject var store: HQWorkspaceStore
    @Environment(\.colorScheme) private var scheme

    @State private var omissionExpanded = false
    @State private var omissionWhat = ""
    @State private var omissionAbout = "neglect"
    @State private var omissionHarm = "medium"
    @State private var omissionWhy = ""
    @State private var omissionNotice: String?
    @State private var omissionError: String?
    @State private var feedbackCaptureError: String?
    @State private var savingFeedbackIDs: Set<String> = []

    private static let canonicalCategories = ["neglect", "momentum", "hygiene", "autonomy_upgrade", "general"]

    var body: some View {
        let p = Theme.Palette.of(scheme)
        Group {
            if store.calibration == nil && store.calibrationLoading {
                HQBrandLoading(label: l10n.tr("Loading HQ calibration…", "正在载入 HQ 调教数据…"))
                    .frame(maxWidth: .infinity, maxHeight: .infinity)
            } else {
                ScrollView {
                    VStack(alignment: .leading, spacing: 20) {
                        headerSection(p)
                        if let err = store.calibrationError {
                            errorBanner(err)
                        }
                        if let snap = store.calibration {
                            scorecardSection(snap, p: p)
                            categoriesSection(snap.categories, p: p)
                            omissionSection(categories: snap.categories, p: p)
                            recentFeedbackSection(snap.recentFeedback, p: p)
                        } else if store.calibrationError == nil {
                            emptyState(p)
                        }
                    }
                    .padding(20)
                    .frame(maxWidth: 920, alignment: .leading)
                    .frame(maxWidth: .infinity)
                }
            }
        }
        .background(p.bg)
        .task {
            await store.loadCalibration()
        }
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("hq-calibration-view")
    }

    @ViewBuilder
    private func headerSection(_ p: Theme.Palette) -> some View {
        let days = store.calibration?.windowDays ?? 30
        HStack(alignment: .top, spacing: 12) {
            VStack(alignment: .leading, spacing: 4) {
                Text(l10n.tr("HQ Calibration", "HQ 调教"))
                    .font(HQTypography.section)
                    .foregroundStyle(p.fg)
                Text(l10n.tr(
                    "Last \(days) days · Tune how proactive HQ is per category and report missed alerts.",
                    "近 \(days) 天 · 按类别调节 HQ 主动建议频率，并随时反馈漏报以校准判断。"
                ))
                .font(HQTypography.caption)
                .foregroundStyle(p.fg2)
            }
            Spacer(minLength: 8)
            Button {
                Task { await store.loadCalibration() }
            } label: {
                HStack(spacing: 4) {
                    Image(systemName: "arrow.clockwise")
                        .font(.system(size: 13, weight: .medium))
                        .accessibilityHidden(true)
                    Text(l10n.tr("Refresh", "刷新"))
                        .font(HQTypography.caption)
                }
            }
            .buttonStyle(.bordered)
            .controlSize(.small)
            .disabled(store.calibrationLoading)
            .accessibilityIdentifier("hq-calibration-refresh")
        }
    }

    @ViewBuilder
    private func errorBanner(_ message: String) -> some View {
        HStack(spacing: 10) {
            Image(systemName: "exclamationmark.triangle")
                .font(.system(size: 14, weight: .medium))
                .foregroundStyle(Theme.Status.errored)
                .accessibilityHidden(true)
            Text(message)
                .font(HQTypography.caption)
                .foregroundStyle(.primary)
                .textSelection(.enabled)
            Spacer(minLength: 8)
            Button(l10n.tr("Retry", "重试")) {
                Task { await store.loadCalibration() }
            }
            .buttonStyle(.bordered)
            .controlSize(.small)
        }
        .padding(.horizontal, 14)
        .padding(.vertical, 10)
        .background(Theme.Status.errored.opacity(0.08), in: RoundedRectangle(cornerRadius: 8))
        .overlay(RoundedRectangle(cornerRadius: 8).strokeBorder(Theme.Status.errored.opacity(0.25)))
    }

    @ViewBuilder
    private func emptyState(_ p: Theme.Palette) -> some View {
        VStack(alignment: .leading, spacing: 10) {
            Text(l10n.tr("Calibration data is unavailable.", "暂未读取到 HQ 调教数据。"))
                .font(HQTypography.body)
                .foregroundStyle(p.fg2)
            Button(l10n.tr("Load calibration", "重新载入")) {
                Task { await store.loadCalibration() }
            }
            .buttonStyle(.bordered)
            .controlSize(.small)
        }
        .padding(16)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Color.primary.opacity(0.025), in: RoundedRectangle(cornerRadius: 10))
        .overlay(RoundedRectangle(cornerRadius: 10).strokeBorder(Color.primary.opacity(0.08)))
    }

    @ViewBuilder
    private func scorecardSection(_ snap: HQCalibrationSnapshot, p: Theme.Palette) -> some View {
        let columns = [GridItem(.adaptive(minimum: 140), spacing: 12)]
        LazyVGrid(columns: columns, spacing: 12) {
            scoreCard(
                label: l10n.tr("Given", "已建议"),
                value: snap.tally.given,
                tint: p.fg,
                id: "given"
            )
            scoreCard(
                label: l10n.tr("Taken", "已采纳"),
                value: snap.tally.taken,
                tint: Theme.Status.working,
                id: "taken"
            )
            scoreCard(
                label: l10n.tr("Declined", "已忽略"),
                value: snap.tally.declined,
                tint: p.fg2,
                id: "declined"
            )
            scoreCard(
                label: l10n.tr("Omissions", "漏报"),
                value: snap.tally.omissions,
                tint: snap.tally.omissions > 0 ? Theme.Status.waiting : p.fg2,
                id: "omissions"
            )
        }
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("hq-calibration-scorecard")
    }

    @ViewBuilder
    private func scoreCard(label: String, value: Int, tint: Color, id: String) -> some View {
        VStack(alignment: .leading, spacing: 6) {
            Text(label)
                .font(HQTypography.caption)
                .foregroundStyle(.secondary)
            Text("\(value)")
                .font(.system(size: 22, weight: .semibold).monospacedDigit())
                .foregroundStyle(tint)
        }
        .padding(.horizontal, 14)
        .padding(.vertical, 12)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Color.primary.opacity(0.03), in: RoundedRectangle(cornerRadius: 10))
        .overlay(RoundedRectangle(cornerRadius: 10).strokeBorder(Color.primary.opacity(0.08)))
        .accessibilityIdentifier("hq-calibration-kpi-\(id)")
    }

    @ViewBuilder
    private func categoriesSection(_ categories: [HQCalibrationCategory], p: Theme.Palette) -> some View {
        VStack(alignment: .leading, spacing: 10) {
            HStack(spacing: 8) {
                Text(l10n.tr("Proactivity by Category", "分类主动度"))
                    .font(HQTypography.section)
                Text("\(categories.count)")
                    .font(HQTypography.caption.monospacedDigit())
                    .foregroundStyle(.secondary)
                Spacer(minLength: 4)
            }
            if categories.isEmpty {
                Text(l10n.tr("No calibration categories recorded yet.", "暂时没有可调教的建议分类。"))
                    .font(HQTypography.body)
                    .foregroundStyle(.secondary)
                    .padding(.vertical, 8)
            } else {
                VStack(spacing: 0) {
                    ForEach(categories) { cat in
                        if cat.id != categories.first?.id {
                            Divider().padding(.horizontal, 16)
                        }
                        categoryRow(cat, p: p)
                    }
                }
                .background(Color.primary.opacity(0.025), in: RoundedRectangle(cornerRadius: 10))
                .clipShape(RoundedRectangle(cornerRadius: 10))
                .overlay(RoundedRectangle(cornerRadius: 10).strokeBorder(Color.primary.opacity(0.08)))
            }
        }
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("hq-calibration-categories")
    }

    @ViewBuilder
    private func categoryRow(_ cat: HQCalibrationCategory, p: Theme.Palette) -> some View {
        let modeTint = effectiveModeTint(cat.effectiveMode, p: p)
        let selectionBinding = Binding<String>(
            get: { cat.selectedOverrideMode },
            set: { nextMode in
                guard nextMode != cat.selectedOverrideMode else { return }
                Task {
                    await store.setCalibrationOverride(about: cat.about, mode: nextMode, reason: nil)
                }
            }
        )
        HStack(alignment: .center, spacing: 12) {
            VStack(alignment: .leading, spacing: 5) {
                HStack(spacing: 8) {
                    Image(systemName: cat.categorySymbol)
                        .font(.system(size: 14, weight: .medium))
                        .foregroundStyle(modeTint)
                        .frame(width: 18, alignment: .center)
                        .accessibilityHidden(true)
                    Text(cat.categoryLabel(l10n))
                        .font(HQTypography.rowTitle)
                        .foregroundStyle(p.fg)
                    Text(cat.effectiveModeLabel(l10n))
                        .font(.system(size: 11, weight: .semibold))
                        .foregroundStyle(modeTint)
                        .padding(.horizontal, 7)
                        .padding(.vertical, 2)
                        .background(modeTint.opacity(0.12), in: RoundedRectangle(cornerRadius: 5))
                        .accessibilityIdentifier("hq-calibration-badge-\(cat.about)")
                    if cat.throttleRecovered {
                        Text(l10n.tr("Recovered", "已恢复"))
                            .font(.system(size: 11, weight: .medium))
                            .foregroundStyle(Theme.Status.working)
                            .padding(.horizontal, 6)
                            .padding(.vertical, 2)
                            .background(Theme.Status.working.opacity(0.10), in: RoundedRectangle(cornerRadius: 5))
                    }
                }
                HStack(spacing: 8) {
                    Text(acceptanceSummary(cat))
                        .font(HQTypography.caption.monospacedDigit())
                        .foregroundStyle(p.fg2)
                    if cat.omissions > 0 {
                        Text(Self.omissionCountText(cat.omissions, l10n: l10n))
                            .font(HQTypography.caption.monospacedDigit())
                            .foregroundStyle(Theme.Status.waiting)
                    }
                    if let reason = cat.userOverrideReason, !reason.isEmpty {
                        Text("· \(reason)")
                            .font(HQTypography.caption)
                            .foregroundStyle(p.fg3)
                            .lineLimit(1)
                    }
                }
            }
            .frame(maxWidth: .infinity, alignment: .leading)

            HStack(spacing: 8) {
                if store.calibrationBusyAbout == cat.about {
                    ProgressView().controlSize(.small)
                }
                Picker("", selection: selectionBinding) {
                    Text(l10n.tr("Auto", "自动")).tag("auto")
                    Text(l10n.tr("Active", "保持提醒")).tag("normal")
                    Text(l10n.tr("Quiet", "静音")).tag("quiet")
                }
                .pickerStyle(.segmented)
                .labelsHidden()
                .frame(width: 210)
                .disabled(store.calibrationBusyAbout != nil)
                .accessibilityIdentifier("hq-calibration-mode-\(cat.about)")
            }
        }
        .padding(.horizontal, 16)
        .padding(.vertical, 12)
        .frame(minHeight: 48)
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("hq-calibration-category-\(cat.about)")
    }

    @ViewBuilder
    private func omissionSection(categories: [HQCalibrationCategory], p: Theme.Palette) -> some View {
        let allAbouts: [String] = {
            var seen = Set<String>()
            var result: [String] = []
            for name in Self.canonicalCategories + categories.map(\.about) {
                if seen.insert(name).inserted { result.append(name) }
            }
            return result
        }()

        DisclosureGroup(isExpanded: $omissionExpanded) {
            VStack(alignment: .leading, spacing: 12) {
                TextField(
                    l10n.tr("What did HQ miss? (required)", "HQ 漏报了什么？(必填)"),
                    text: $omissionWhat
                )
                .textFieldStyle(.roundedBorder)
                .disabled(store.calibrationOmissionSubmitting)
                .accessibilityIdentifier("hq-calibration-omission-what")

                HStack(spacing: 12) {
                    Picker(l10n.tr("Category", "分类"), selection: $omissionAbout) {
                        ForEach(allAbouts, id: \.self) { name in
                            Text(HQCalibrationCategory(about: name).categoryLabel(l10n)).tag(name)
                        }
                    }
                    .pickerStyle(.menu)
                    .disabled(store.calibrationOmissionSubmitting)

                    HStack(spacing: 8) {
                        Text(l10n.tr("Impact", "影响程度"))
                            .font(HQTypography.caption)
                            .foregroundStyle(p.fg2)
                        Picker("", selection: $omissionHarm) {
                            Text(l10n.tr("Low", "低")).tag("low")
                            Text(l10n.tr("Medium", "中")).tag("medium")
                            Text(l10n.tr("High", "高")).tag("high")
                        }
                        .pickerStyle(.segmented)
                        .labelsHidden()
                        .frame(maxWidth: 220)
                        .disabled(store.calibrationOmissionSubmitting)
                    }
                }

                TextField(
                    l10n.tr("Optional context or why it mattered…", "选填：补充背景或为何重要…"),
                    text: $omissionWhy
                )
                .textFieldStyle(.roundedBorder)
                .disabled(store.calibrationOmissionSubmitting)
                .accessibilityIdentifier("hq-calibration-omission-why")

                HStack(spacing: 10) {
                    if let err = omissionError {
                        Text(err)
                            .font(HQTypography.caption)
                            .foregroundStyle(Theme.Status.errored)
                            .fixedSize(horizontal: false, vertical: true)
                    } else if let notice = omissionNotice {
                        Text(notice)
                            .font(HQTypography.caption)
                            .foregroundStyle(Theme.Status.working)
                    }
                    Spacer(minLength: 8)
                    Button(
                        store.calibrationOmissionSubmitting
                            ? l10n.tr("Reporting…", "提交中…")
                            : l10n.tr("Report Omission", "提交漏报")
                    ) {
                        let what = omissionWhat.trimmingCharacters(in: .whitespacesAndNewlines)
                        guard !what.isEmpty else { return }
                        omissionNotice = nil
                        omissionError = nil
                        Task {
                            let ok = await store.reportCalibrationOmission(
                                what: what,
                                about: omissionAbout,
                                harm: omissionHarm,
                                why: omissionWhy
                            )
                            if ok {
                                omissionWhat = ""
                                omissionWhy = ""
                                omissionNotice = l10n.tr("Recorded for HQ calibration.", "已记录漏报，将用于 HQ 校准。")
                            } else {
                                omissionError = store.calibrationError
                            }
                        }
                    }
                    .buttonStyle(.borderedProminent)
                    .controlSize(.small)
                    .disabled(
                        store.calibrationOmissionSubmitting
                            || omissionWhat.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
                    )
                    .accessibilityIdentifier("hq-calibration-omission-submit")
                }
            }
            .padding(.top, 12)
        } label: {
            HStack(spacing: 8) {
                Image(systemName: "exclamationmark.bubble")
                    .font(.system(size: 14, weight: .medium))
                    .foregroundStyle(Theme.Status.waiting)
                    .accessibilityHidden(true)
                VStack(alignment: .leading, spacing: 2) {
                    Text(l10n.tr("Report HQ Omission", "报告 HQ 漏报"))
                        .font(HQTypography.rowTitle)
                        .foregroundStyle(p.fg)
                    Text(l10n.tr(
                        "Log something HQ failed to flag so throttled categories recover.",
                        "记录 HQ 未能及时提醒的事项，帮助自动降频的类别恢复监测。"
                    ))
                    .font(HQTypography.caption)
                    .foregroundStyle(p.fg2)
                }
            }
            .padding(.vertical, 2)
        }
        .padding(.horizontal, 16)
        .padding(.vertical, 12)
        .background(Color.primary.opacity(0.025), in: RoundedRectangle(cornerRadius: 10))
        .overlay(RoundedRectangle(cornerRadius: 10).strokeBorder(Color.primary.opacity(0.08)))
        .accessibilityIdentifier("hq-calibration-omission-group")
    }

    @ViewBuilder
    private func recentFeedbackSection(_ items: [HQCalibrationFeedbackItem], p: Theme.Palette) -> some View {
        VStack(alignment: .leading, spacing: 10) {
            HStack(spacing: 8) {
                Text(l10n.tr("Recent Feedback", "近期反馈"))
                    .font(HQTypography.section)
                Text("\(items.count)")
                    .font(HQTypography.caption.monospacedDigit())
                    .foregroundStyle(.secondary)
                Spacer(minLength: 4)
            }
            if let captureErr = feedbackCaptureError {
                Text(captureErr)
                    .font(HQTypography.caption)
                    .foregroundStyle(Theme.Status.errored)
                    .fixedSize(horizontal: false, vertical: true)
                    .accessibilityIdentifier("hq-calibration-capture-error")
            }
            if items.isEmpty {
                Text(l10n.tr(
                    "Dismissed suggestions, omissions, and annotated decisions will appear here.",
                    "忽略的建议、报告的漏报与带备注的反馈会汇总展示在这里。"
                ))
                .font(HQTypography.body)
                .foregroundStyle(.secondary)
                .padding(.vertical, 8)
            } else {
                VStack(spacing: 0) {
                    ForEach(items) { item in
                        if item.id != items.first?.id {
                            Divider().padding(.horizontal, 16)
                        }
                        feedbackRow(item, p: p)
                    }
                }
                .background(Color.primary.opacity(0.025), in: RoundedRectangle(cornerRadius: 10))
                .clipShape(RoundedRectangle(cornerRadius: 10))
                .overlay(RoundedRectangle(cornerRadius: 10).strokeBorder(Color.primary.opacity(0.08)))
            }
        }
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("hq-calibration-recent-feedback")
    }

    @ViewBuilder
    private func feedbackRow(_ item: HQCalibrationFeedbackItem, p: Theme.Palette) -> some View {
        let saved = store.calibrationSavedFeedbackIDs.contains(item.id)
        let busy = savingFeedbackIDs.contains(item.id)
        let outcomeTint = feedbackOutcomeTint(item.outcome, p: p)
        let timestamp = (item.markedAt ?? 0) > 0 ? (item.markedAt ?? item.at) : item.at

        HStack(alignment: .top, spacing: 12) {
            VStack(alignment: .leading, spacing: 5) {
                HStack(spacing: 6) {
                    Text(feedbackOutcomeLabel(item.outcome))
                        .font(.system(size: 11, weight: .semibold))
                        .foregroundStyle(outcomeTint)
                        .padding(.horizontal, 6)
                        .padding(.vertical, 2)
                        .background(outcomeTint.opacity(0.12), in: RoundedRectangle(cornerRadius: 5))
                    if let about = item.about, !about.isEmpty {
                        Text(HQCalibrationCategory(about: about).categoryLabel(l10n))
                            .font(.system(size: 11, weight: .medium))
                            .foregroundStyle(p.fg2)
                            .padding(.horizontal, 6)
                            .padding(.vertical, 2)
                            .background(Color.primary.opacity(0.05), in: RoundedRectangle(cornerRadius: 5))
                    }
                    if item.harmTier?.lowercased() == "high" {
                        Text(l10n.tr("High impact", "高影响"))
                            .font(.system(size: 11, weight: .semibold))
                            .foregroundStyle(Theme.Status.errored)
                            .padding(.horizontal, 6)
                            .padding(.vertical, 2)
                            .background(Theme.Status.errored.opacity(0.10), in: RoundedRectangle(cornerRadius: 5))
                    }
                    if timestamp > 0 {
                        Text(HQKnowledgeDateFormatters.relativeString(for: timestamp, lang: l10n.lang))
                            .font(HQTypography.caption)
                            .foregroundStyle(p.fg3)
                    }
                }
                Text(item.what)
                    .font(HQTypography.rowTitle)
                    .foregroundStyle(p.fg)
                    .fixedSize(horizontal: false, vertical: true)
                if let words = item.words, !words.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                    Text(words)
                        .font(HQTypography.body)
                        .foregroundStyle(p.fg2)
                        .fixedSize(horizontal: false, vertical: true)
                } else if let why = item.why, !why.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                    Text(why)
                        .font(HQTypography.caption)
                        .foregroundStyle(p.fg2)
                        .fixedSize(horizontal: false, vertical: true)
                }
            }
            .frame(maxWidth: .infinity, alignment: .leading)

            Button {
                guard !saved, !busy else { return }
                savingFeedbackIDs.insert(item.id)
                feedbackCaptureError = nil
                let topic = (item.outcome == "taken") ? "best-practices" : "corrections"
                let detail = [item.what, item.words ?? item.why ?? ""]
                    .map { $0.trimmingCharacters(in: .whitespacesAndNewlines) }
                    .filter { !$0.isEmpty }
                    .joined(separator: " — ")
                Task {
                    let err = await store.captureFeedbackToKB(topic: topic, lesson: detail, feedbackID: item.id)
                    savingFeedbackIDs.remove(item.id)
                    feedbackCaptureError = err
                }
            } label: {
                HStack(spacing: 4) {
                    Image(systemName: saved ? "checkmark" : "bookmark")
                        .font(.system(size: 12, weight: .medium))
                        .accessibilityHidden(true)
                    Text(
                        saved
                            ? l10n.tr("Saved", "已沉淀")
                            : (busy ? l10n.tr("Saving…", "沉淀中…") : l10n.tr("Save to KB", "沉淀为规则"))
                    )
                }
            }
            .buttonStyle(.bordered)
            .controlSize(.small)
            .disabled(saved || busy)
            .accessibilityIdentifier("hq-calibration-save-kb-\(item.id)")
        }
        .padding(.horizontal, 16)
        .padding(.vertical, 12)
    }

    static func omissionCountText(_ count: Int, l10n: L10n) -> String {
        l10n.tr(
            "· \(count) \(count == 1 ? "omission" : "omissions")",
            "· 漏报 \(count)"
        )
    }

    private func acceptanceSummary(_ cat: HQCalibrationCategory) -> String {
        let decided = cat.taken + cat.declined
        guard cat.hasRate, decided > 0 else {
            return l10n.tr("No decided samples yet", "暂无已决定样本")
        }
        let pct = Int((cat.takenRate * 100).rounded())
        return l10n.tr(
            "\(cat.taken)/\(decided) accepted (\(pct)%)",
            "采纳 \(cat.taken)/\(decided)（\(pct)%）"
        )
    }

    private func effectiveModeTint(_ mode: String, p: Theme.Palette) -> Color {
        switch mode {
        case "quiet": return p.fg2
        case "throttled": return Theme.Status.waiting
        case "l3_ready": return Color.accentColor
        default: return Theme.Status.working
        }
    }

    private func feedbackOutcomeTint(_ outcome: String?, p: Theme.Palette) -> Color {
        switch outcome {
        case "omission": return Theme.Status.errored
        case "declined": return Theme.Status.waiting
        case "taken": return Theme.Status.working
        default: return p.fg2
        }
    }

    private func feedbackOutcomeLabel(_ outcome: String?) -> String {
        switch outcome {
        case "omission": return l10n.tr("Omission", "漏报")
        case "declined": return l10n.tr("Declined", "已忽略")
        case "taken": return l10n.tr("Taken", "已采纳")
        default: return outcome ?? l10n.tr("Note", "反馈")
        }
    }
}
