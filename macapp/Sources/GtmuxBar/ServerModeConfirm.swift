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
            l10n.tr("A red dot in the menu bar means it’s on.", "菜单栏红点表示已开启。"),
            l10n.tr("On battery, you’ll get a warning at 30%. Sleep resumes at 20%.",
                    "用电池时，电量降至 30% 会提醒，降至 20% 自动恢复睡眠。"),
            l10n.tr("A closed Mac can get hot. Keep it out of bags.", "合盖后散热较慢，请勿放入包内。"),
            l10n.tr("The screen still locks. Devices with remote access may still connect.",
                    "锁屏不受影响。已授权的设备仍可尝试远程连接。"),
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
            HStack(spacing: 8) {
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

            Text(l10n.tr("Your Mac keeps working with the lid closed until you turn off server mode.",
                         "Mac 合盖后仍会运行，直到你关闭服务器模式。"))
                .font(.system(size: 12))
                .foregroundStyle(.secondary)
                .fixedSize(horizontal: false, vertical: true)
                .padding(.bottom, 12)

            // Hanging indent: the wrapped line of a bullet lines up with its text,
            // not with the bullet. The NSAlert version wrapped back to the margin.
            VStack(alignment: .leading, spacing: 8) {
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
                    Text(l10n.tr("Not tested on macOS \(os). After turning it on, close the lid for 2 minutes and check the connection from your phone.",
                                 "尚未在 macOS \(os) 上验证。开启后合盖 2 分钟，再用手机连接这台 Mac。"))
                        .font(.system(size: 11))
                        .foregroundStyle(cautionInk)
                        .fixedSize(horizontal: false, vertical: true)
                }
                .padding(12)
                .frame(maxWidth: .infinity, alignment: .leading)
                .background(RoundedRectangle(cornerRadius: 8)
                    .fill(Theme.Status.errored.opacity(scheme == .dark ? 0.16 : 0.10)))
                .overlay(RoundedRectangle(cornerRadius: 8)
                    .stroke(Theme.Status.errored.opacity(0.34)))
                .padding(.top, 12)
            }

            Divider().padding(.vertical, 12)

            VStack(alignment: .leading, spacing: 8) {
                Text(l10n.tr("Enter your administrator password when macOS asks. Turning off normally needs no password.",
                             "开启需要管理员密码，关闭通常不需要。"))
                DisclosureGroup(l10n.tr("Use Touch ID in Terminal", "在终端使用触控 ID")) {
                    Text(l10n.tr("If sudo supports Touch ID on this Mac, run gtmux awake on in Terminal.",
                                 "如果这台 Mac 的 sudo 已支持触控 ID，可在终端运行 gtmux awake on。"))
                        .textSelection(.enabled)
                        .fixedSize(horizontal: false, vertical: true)
                        .padding(.top, 4)
                }
            }
            .font(.system(size: 12))
            .foregroundStyle(.primary)
            .fixedSize(horizontal: false, vertical: true)
            .frame(maxWidth: .infinity, alignment: .leading)

            HStack(spacing: 8) {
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
        .padding(20)
        .frame(width: 420)
    }
}
