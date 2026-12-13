import SwiftUI

/// Feature content hosted by the workspace; navigation and lifecycle belong to its owner.
struct HQResourcesView: View {
    @ObservedObject var l10n: L10n
    @ObservedObject var store: HQResourceStore
    let page: HQResourcePage
    var workspace: HQWorkspaceStore? = nil
    var onOverview: (() -> Void)?
    var onAskHQ: ((String) -> Void)? = nil
    @Environment(\.colorScheme) private var scheme

    var body: some View {
        if page == .knowledge {
            HQKnowledgeCalibrationContainer(
                l10n: l10n,
                store: store,
                navigation: store.knowledgeNavigation,
                workspace: workspace,
                onAskHQ: onAskHQ
            )
        } else {
            standardPageBody
        }
    }

    private var standardPageBody: some View {
        VStack(spacing: 0) {
            HStack {
                Label(page.title(l10n), systemImage: page.symbol).font(HQTypography.title)
                Spacer()
                if page == .machine {
                    machineHeaderTrailing
                }
            }.padding(16)
            Divider()
            if let failureText = store.failureMessage(for: page, l10n: l10n) {
                HQPageFailureBanner(
                    message: failureText,
                    retryLabel: l10n.tr("Retry", "重试"),
                    onRetry: { store.refresh() }
                )
            }
            if !store.loadedPages.contains(page), !store.failedPages.contains(page) || store.refreshingPages.contains(page) {
                HQBrandLoading(label: l10n.tr("Loading \(page.title(l10n))…", "正在载入\(page.title(l10n))…"))
                    .frame(maxWidth: .infinity, maxHeight: .infinity)
            } else if store.failedPages.contains(page), !store.loadedPages.contains(page) {
                HQResourceEmpty(l10n.tr("Data unavailable", "暂无可读取的数据"), Theme.Palette.of(scheme))
            } else {
                switch page {
                case .board: HQBoardView(l10n: l10n, store: store, onAskHQ: onAskHQ)
                case .insights: HQInsightsView(l10n: l10n, store: store, onAskHQ: onAskHQ)
                case .knowledge:
                    HQKnowledgeView(l10n: l10n, store: store, navigation: store.knowledgeNavigation, onAskHQ: onAskHQ)
                case .machine: HQMachineView(l10n: l10n, store: store)
                case .usage: HQUsageView(l10n: l10n, store: store, navigation: store.usageNavigation)
                }
            }
        }.frame(maxWidth: .infinity, maxHeight: .infinity)
    }

    @ViewBuilder private var machineHeaderTrailing: some View {
        let p = Theme.Palette.of(scheme)
        let refreshing = store.refreshingPages.contains(.machine)
        HStack(spacing: 8) {
            if let age = HQMachinePresentation.formatAge(since: store.machineUpdatedAt, zh: l10n.lang == "zh") {
                Text(age)
                    .font(HQTypography.caption)
                    .foregroundStyle(p.fg3)
            }
            Button {
                store.refresh()
            } label: {
                HStack(spacing: 4) {
                    Image(systemName: "arrow.clockwise")
                        .font(.system(size: 12, weight: .medium))
                    Text(l10n.tr("Refresh", "刷新"))
                        .font(HQTypography.caption)
                }
                .foregroundStyle(refreshing ? p.fg3 : p.fg2)
            }
            .buttonStyle(.bordered)
            .controlSize(.small)
            .disabled(refreshing)
            .help(l10n.tr("Refresh machine resource snapshot", "立即刷新机器资源状态"))
        }
    }
}

struct HQResourceEmpty: View {
    let text: String
    let p: Theme.Palette
    init(_ text: String, _ p: Theme.Palette) {
        self.text = text
        self.p = p
    }
    var body: some View {
        VStack {
            Spacer()
            Text(text).font(HQTypography.body).foregroundStyle(p.fg3)
                .multilineTextAlignment(.center).padding(24)
            Spacer()
        }.frame(maxWidth: .infinity, maxHeight: .infinity)
    }
}

/// Hosts the Knowledge Base and HQ Calibration segments under a single top segmented switcher.
private struct HQKnowledgeCalibrationContainer: View {
    @ObservedObject var l10n: L10n
    @ObservedObject var store: HQResourceStore
    @ObservedObject var navigation: HQKnowledgeNavigation
    var workspace: HQWorkspaceStore?
    var onAskHQ: ((String) -> Void)?
    @Environment(\.colorScheme) private var scheme

    var body: some View {
        VStack(spacing: 0) {
            HStack(spacing: 12) {
                Label(
                    navigation.sectionTab == .calibration
                        ? l10n.tr("HQ Calibration", "HQ 调教")
                        : HQResourcePage.knowledge.title(l10n),
                    systemImage: navigation.sectionTab == .calibration
                        ? "slider.horizontal.3"
                        : HQResourcePage.knowledge.symbol
                )
                .font(HQTypography.title)
                Spacer(minLength: 8)
                Picker("", selection: $navigation.sectionTab) {
                    Text(l10n.tr("Knowledge", "知识库")).tag(KnowledgeSectionTab.knowledge)
                    Text(l10n.tr("HQ Calibration", "HQ 调教")).tag(KnowledgeSectionTab.calibration)
                }
                .pickerStyle(.segmented)
                .labelsHidden()
                .frame(width: 240)
                .accessibilityIdentifier("hq-knowledge-section-picker")
            }
            .padding(16)
            Divider()

            if navigation.sectionTab == .calibration {
                if let workspace {
                    HQCalibrationView(l10n: l10n, store: workspace)
                } else {
                    HQCalibrationFallbackHost(l10n: l10n, resources: store)
                }
            } else {
                if let failureText = store.failureMessage(for: .knowledge, l10n: l10n) {
                    HQPageFailureBanner(
                        message: failureText,
                        retryLabel: l10n.tr("Retry", "重试"),
                        onRetry: { store.refresh() }
                    )
                }
                if !store.loadedPages.contains(.knowledge),
                   !store.failedPages.contains(.knowledge) || store.refreshingPages.contains(.knowledge)
                {
                    HQBrandLoading(label: l10n.tr(
                        "Loading \(HQResourcePage.knowledge.title(l10n))…",
                        "正在载入\(HQResourcePage.knowledge.title(l10n))…"
                    ))
                    .frame(maxWidth: .infinity, maxHeight: .infinity)
                } else if store.failedPages.contains(.knowledge), !store.loadedPages.contains(.knowledge) {
                    HQResourceEmpty(l10n.tr("Data unavailable", "暂无可读取的数据"), Theme.Palette.of(scheme))
                } else {
                    HQKnowledgeView(l10n: l10n, store: store, navigation: navigation, onAskHQ: onAskHQ)
                }
            }
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
    }
}

/// Bounded, actionable refresh-failure banner aligned with the 960pt reading column.
struct HQPageFailureBanner: View {
    let message: String
    let retryLabel: String
    let onRetry: () -> Void
    @Environment(\.colorScheme) private var scheme

    var body: some View {
        let shape = RoundedRectangle(cornerRadius: 8, style: .continuous)
        HStack(spacing: 12) {
            Image(systemName: "exclamationmark.triangle")
                .font(.system(size: 14, weight: .semibold))
                .foregroundStyle(Theme.Status.errored)
            Text(message)
                .font(HQTypography.body)
                .foregroundStyle(Theme.Palette.of(scheme).fg)
                .fixedSize(horizontal: false, vertical: true)
                .frame(maxWidth: .infinity, alignment: .leading)
            Button(retryLabel, action: onRetry)
                .buttonStyle(.bordered)
                .controlSize(.small)
        }
        .padding(.horizontal, 16)
        .padding(.vertical, 10)
        .background(shape.fill(Theme.Status.errored.opacity(scheme == .dark ? 0.14 : 0.08)))
        .overlay(shape.strokeBorder(Theme.Status.errored.opacity(0.32), lineWidth: 1))
        .padding(.horizontal, 14)
        .padding(.top, 10)
        .frame(maxWidth: 960, alignment: .leading)
        .frame(maxWidth: .infinity)
        .accessibilityIdentifier("hq-page-failure-banner")
    }
}

/// Fallback store owner when HQResourcesView is hosted standalone without a parent workspace store.
private struct HQCalibrationFallbackHost: View {
    @ObservedObject var l10n: L10n
    @StateObject private var fallbackStore: HQWorkspaceStore

    init(l10n: L10n, resources: HQResourceStore) {
        self.l10n = l10n
        _fallbackStore = StateObject(wrappedValue: HQWorkspaceStore(resources: resources))
    }

    var body: some View {
        HQCalibrationView(l10n: l10n, store: fallbackStore)
    }
}
