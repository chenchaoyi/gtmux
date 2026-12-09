import AppKit
import SwiftUI

/// The explainer shown before macOS asks for the administrator password.
///
/// This used to be an NSAlert widened with an accessory view, which backfired: a wide
/// NSAlert switches to a CENTRED layout, so the title centred while the body stayed
/// left-aligned — a mixed-alignment dialog that looks improvised. A sheet of our own
/// keeps one alignment, one type scale, and the same visual language as Preferences,
/// which is where it is presented from.
///
/// Content rules (DESIGN §5): plain, factual, no marketing. It states what a user cannot
/// consent without knowing — that it never expires, what happens on battery (the warning
/// at 30% and the floor at 20%, as `gtmux awake` says), that a closed lid runs hotter,
/// and that remote access, if set up, can stay available while unattended — and nothing
/// else. Keeping the Mac awake starts no serve and no tunnel, so the card names the
/// exposure without promising the connection.
/// Each is ONE sentence: they used to be a bold label over a grey gloss, and a dialog
/// where every item is bold has no emphasis left to spend. The 30% warning and the
/// remote exposure were promised here and missing from the card until 2026-10-06 (%12).
struct ServerModeConfirmView: View {
    @ObservedObject var l10n: L10n
    /// Non-nil when this machine is a configuration the project has not verified.
    var unverifiedOS: String?
    var onConfirm: () -> Void
    var onCancel: () -> Void
    @Environment(\.colorScheme) private var scheme

    private var points: [String] {
        [
            l10n.tr("The Mac keeps working and stops sleeping until this is turned off. The menu bar icon gains a red dot:",
                    "开启后，Mac 合盖时仍会运行，直到你关闭服务器模式。菜单栏图标会显示红点："),
            l10n.tr("On battery, it warns you at 30% and turns itself off at 20%.",
                    "用电池时，电量到 30% 会提醒，到 20% 自动关闭。"),
            l10n.tr("Expect it to warm up with the lid closed.",
                    "合盖后会有一定发热。"),
            l10n.tr("If remote access is set up, it can stay available while you are away from this Mac.",
                    "如果设置了远程访问，你不在 Mac 旁边时，它也可能一直可用。"),
            l10n.tr("Your screen lock is unchanged.", "锁屏不受影响。"),
        ]
    }

    /// The first point ends with the menu-bar mark as it will actually look once this
    /// is on, drawn by the same code that draws the real one. Saying "a red dot
    /// appears" and then showing it is the difference between a claim and an
    /// instruction. Center the image at the text's cap height instead of placing
    /// its lower edge on the baseline, which raises the 18pt glyph above 12pt text.
    private var firstPoint: Text {
        Text(points[0]) + Text("  ")
            + Text(Image(nsImage: StatusItemGlyph.image(mostUrgent: .running, empty: true,
                                                        dark: scheme == .dark,
                                                        awake: true, phase: 0.5)))
                .baselineOffset((NSFont.systemFont(ofSize: 12).capHeight - StatusItemGlyph.size)/2)
    }

    private var cautionInk: Color {
        scheme == .dark ? Theme.Status.errored : Theme.Quota.amberTextLight
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            HStack(spacing: 10) {
                // The laptop, not a red power symbol: red is "waiting for you" in the
                // status language, and a 20pt red mark at the top of a dialog reads as
                // an alarm. It also matches the row in Preferences this came from.
                Image(systemName: "laptopcomputer")
                    .font(.system(size: 20, weight: .regular))
                    .foregroundStyle(.secondary)
                Text(l10n.tr("Turn on server mode?", "开启服务器模式？"))
                    .font(.system(size: 15, weight: .semibold))
            }
            .padding(.bottom, 8)

            Text(l10n.tr("The Mac keeps running with the lid closed: an agent finishes what it started, and your phone still reaches it.",
                         "合盖后任务继续运行，手机也能连接这台 Mac。"))
                .font(.system(size: 12))
                .foregroundStyle(.secondary)
                .fixedSize(horizontal: false, vertical: true)
                .padding(.bottom, 13)

            // Hanging indent: the wrapped line of a bullet lines up with its text,
            // not with the bullet. The NSAlert version wrapped back to the margin.
            VStack(alignment: .leading, spacing: 10) {
                ForEach(Array(points.enumerated()), id: \.offset) { i, line in
                    HStack(alignment: .firstTextBaseline, spacing: 7) {
                        Circle().frame(width: 3, height: 3).foregroundStyle(.tertiary)
                            .padding(.top, 5)
                        // The mark rides at the end of the first sentence, so the claim
                        // and the thing it describes are read in one pass.
                        (i == 0 ? firstPoint : Text(line))
                            .font(.system(size: 12))
                            .fixedSize(horizontal: false, vertical: true)
                    }
                }
            }

            if let os = unverifiedOS {
                // A caution the reader must be able to READ: amber as ink on white is
                // the one thing #F59E0B is bad at, so the tint carries the colour and
                // the text takes the darker amber the quota bars already use.
                HStack(alignment: .top, spacing: 9) {
                    Image(systemName: "exclamationmark.triangle")
                        .font(.system(size: 12))
                        .foregroundStyle(cautionInk)
                    Text(l10n.tr("gtmux has not tested macOS \(os), and the setting it uses is undocumented. Check it once: turn it on, shut the lid for two minutes, then see whether your phone still gets through.",
                                 "尚未在 macOS \(os) 上验证此功能，所用系统设置也没有公开文档。开启后请合盖两分钟，检查手机能否继续连接。"))
                        .font(.system(size: 11))
                        .foregroundStyle(cautionInk)
                        .fixedSize(horizontal: false, vertical: true)
                }
                .padding(11)
                .frame(maxWidth: .infinity, alignment: .leading)
                .background(RoundedRectangle(cornerRadius: 8)
                    .fill(Theme.Status.errored.opacity(scheme == .dark ? 0.16 : 0.10)))
                .overlay(RoundedRectangle(cornerRadius: 8)
                    .stroke(Theme.Status.errored.opacity(0.34)))
                .padding(.top, 14)
            }

            Divider().padding(.vertical, 12)

            // Explain what the upcoming system dialog actually looks like: macOS wraps
            // osascript elevation in a generic script password prompt and disables
            // Touch ID there. Telling the user up front removes the "is this sketchy?"
            // surprise and points to the Terminal `sudo` path when Touch ID is preferred.
            VStack(alignment: .leading, spacing: 4) {
                Text(l10n.tr(
                    "macOS will show its system script administrator password dialog once (Touch ID is unavailable there; turning off later needs no password).",
                    "接下来 macOS 会弹出一次系统脚本管理员密码框（苹果在该弹窗中禁用了指纹；后续关闭无需密码）。"))
                    .font(.system(size: 11))
                    .foregroundStyle(.secondary)
                    .fixedSize(horizontal: false, vertical: true)
                (Text(l10n.tr("Prefer Touch ID? Run ", "想用指纹授权？可在终端运行 "))
                    + Text("gtmux awake on").font(.system(size: 11, design: .monospaced))
                    + Text(l10n.tr(" in Terminal (uses sudo; supports Touch ID when pam_tid is enabled).",
                                   "（走 sudo，开启 pam_tid 后支持指纹）。")))
                    .font(.system(size: 11))
                    .foregroundStyle(.tertiary)
                    .fixedSize(horizontal: false, vertical: true)
            }
            .frame(maxWidth: .infinity, alignment: .leading)

            HStack(spacing: 10) {
                Spacer()
                Button(l10n.tr("Cancel", "取消"), action: onCancel)
                    .keyboardShortcut(.cancelAction)
                Button(unverifiedOS == nil
                       ? l10n.tr("Turn on", "开启")
                       : l10n.tr("Turn on anyway", "仍然开启"), action: onConfirm)
                    .keyboardShortcut(.defaultAction)
                    .buttonStyle(.borderedProminent)
            }
            .padding(.top, 12)
        }
        .padding(18)
        .frame(width: 420)
    }
}
