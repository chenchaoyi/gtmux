import AppKit
import Security
import SwiftUI

// Exporting the supervisor's memory, from the surface that sits on top of it.
//
// The memory is the one thing gtmux holds that cannot be reproduced: a board it has
// rewritten for months, a curated knowledge base, and a `LOCAL.md` seeded once and never
// rewritten, so losing it does not self-heal. The CLI can export it and the phone can keep
// a copy — and the menu bar, which runs ON the machine where all of it lives and whose
// whole job is reading it, was the only surface that could not.
//
// The verb is EXPORT, not "back up". gtmux does not run a backup service and will not
// imply one: this writes a file where you point it, and what happens to that file after is
// yours. The row says the same thing the doctor row says, in the same words — how much is
// at risk, and whether anything at all carries it off this disk.
//
// The export is LOCKED (hq-export-passphrase, 2026-09-14). It carries the commander's
// project detail and whatever they told HQ to remember about themselves, and it is the
// copy that leaves the machine — over a USB stick, a synced folder, AirDrop. So the sheet
// asks for a passphrase once, confirms it, and can keep it in this Mac's keychain so the
// next export does not ask again: the lock is for the copy that travels, not a chore for
// the person at their own keyboard. The passphrase goes to the CLI over stdin, never argv.

/// What the CLI knows about the memory, for the row above the button.
struct HQAutomaticBackup {
    var enabled = true
    var keep = 3
    var maxMB = 64
    var points = 0
    var legacy = 0
    var lastError = ""
}

struct HQMemoryState {
    var bytes: Int64 = 0
    var files: Int = 0
    var snapshots: Int = 0
    var automatic: HQAutomaticBackup?
    var offMachine: String = ""
    var exists: Bool = false
    /// The last export on this machine, when there has been one.
    var lastExportAt: Int64 = 0
    var lastExportEncrypted = false

    /// The size a person reads. Same shape as the CLI's, so the two surfaces agree.
    var sizeText: String {
        if bytes >= 1 << 20 { return String(format: "%.1f MB", Double(bytes) / Double(1 << 20)) }
        if bytes >= 1 << 10 { return "\(bytes / (1 << 10)) KB" }
        return "\(bytes) B"
    }
}

/// readHQMemoryState asks `gtmux hq --records --json`.
///
/// Through the CLI, like every other fact this app shows. A second implementation of "how
/// big is the HQ home, and is anything protecting it" is how two surfaces start
/// disagreeing about the same number — and the off-machine sentence in particular has to
/// be the SAME sentence the doctor row prints, not a paraphrase of it.
func readHQMemoryState() -> HQMemoryState {
    GtmuxCLI.capturePoll(["hq", "--records", "--json"]).flatMap(decodeHQMemoryState) ?? HQMemoryState()
}

func decodeHQMemoryState(_ d: Data) -> HQMemoryState? {
    var s = HQMemoryState()
    guard let row = (try? JSONSerialization.jsonObject(with: d)) as? [String: Any],
          row["exists"] is Bool else { return nil }
    s.exists = row["exists"] as? Bool ?? false
    s.bytes = (row["bytes"] as? NSNumber)?.int64Value ?? 0
    s.files = (row["files"] as? NSNumber)?.intValue ?? 0
    s.snapshots = (row["snapshots"] as? NSNumber)?.intValue ?? 0
    if let auto = row["automatic_backup"] as? [String: Any], let policy = auto["policy"] as? [String: Any] {
        var a = HQAutomaticBackup()
        a.enabled = policy["enabled"] as? Bool ?? true
        a.keep = (policy["keep"] as? NSNumber)?.intValue ?? 3
        a.maxMB = (policy["maxMB"] as? NSNumber)?.intValue ?? 64
        a.points = (auto["managed_points"] as? NSNumber)?.intValue ?? 0
        a.legacy = (auto["legacy_archives"] as? NSNumber)?.intValue ?? 0
        a.lastError = auto["last_error"] as? String ?? ""
        s.automatic = a
    }
    s.offMachine = row["off_machine"] as? String ?? ""
    s.lastExportAt = (row["last_export_at"] as? NSNumber)?.int64Value ?? 0
    s.lastExportEncrypted = row["last_export_encrypted"] as? Bool ?? false
    return s
}

// MARK: the passphrase

/// The passphrase floor and ladder — the CLI's (`hq.PassphraseStrength`), so the sheet
/// refuses exactly what the command would refuse instead of finding out from stderr.
enum ExportPassphrase {
    static let minLength = 8

    enum Strength { case short, ok, good }

    static func strength(_ p: String) -> Strength {
        let n = p.count
        if n < minLength { return .short }
        if n < 12 { return .ok }
        return .good
    }
}

/// The passphrase, kept in this Mac's keychain when the commander asks — one generic
/// password item, read back to prefill the next export. gtmux's own service name, so it is
/// findable and deletable in Keychain Access like anything else.
enum ExportPassphraseStore {
    private static let service = "gtmux HQ export"
    private static let account = "passphrase"

    private static var query: [String: Any] {
        [kSecClass as String: kSecClassGenericPassword,
         kSecAttrService as String: service,
         kSecAttrAccount as String: account]
    }

    static func read() -> String? {
        var q = query
        q[kSecReturnData as String] = true
        q[kSecMatchLimit as String] = kSecMatchLimitOne
        var out: CFTypeRef?
        guard SecItemCopyMatching(q as CFDictionary, &out) == errSecSuccess,
              let d = out as? Data else { return nil }
        return String(data: d, encoding: .utf8)
    }

    static func write(_ p: String) {
        SecItemDelete(query as CFDictionary)
        var q = query
        q[kSecValueData as String] = Data(p.utf8)
        SecItemAdd(q as CFDictionary, nil)
    }

    static func delete() {
        SecItemDelete(query as CFDictionary)
    }
}

// MARK: the flow

/// The export, as a small state machine the sheet renders: ask → write → done or failed.
@MainActor
final class HQExportFlow: ObservableObject {
    enum Step: Equatable {
        case ask
        case exporting
        case done(path: String, size: String)
        case failed(String)
    }

    @Published var step: Step = .ask
    @Published var passphrase = ""
    @Published var confirm = ""
    @Published var reveal = false
    @Published var remember = true
    /// The keychain had one: the sheet opens on a single line instead of two fields,
    /// and "change" reopens them.
    @Published var remembered = false
    @Published var editing = false

    init(readPassphrase: () -> String? = ExportPassphraseStore.read) {
        if let saved = readPassphrase(), !saved.isEmpty {
            passphrase = saved
            confirm = saved
            remembered = true
        }
    }

    var strength: ExportPassphrase.Strength { ExportPassphrase.strength(passphrase) }
    var matches: Bool { !confirm.isEmpty && confirm == passphrase }
    /// The export may run: long enough, and typed the same twice (a remembered one
    /// already was).
    var ready: Bool { strength != .short && (remembered && !editing || matches) }

    /// Ask where, then write. The save panel comes AFTER the passphrase: a file the
    /// commander has already named and placed, then refused for a short passphrase, is
    /// the wrong order — decide the lock first, then the place.
    func run(l10n: L10n) {
        guard ready else { return }
        let panel = NSSavePanel()
        panel.title = l10n.tr("Export HQ backup", "导出 HQ 备份")
        panel.nameFieldStringValue = "gtmux-hq-" + memoryDateStamp() + ".tar.gz.age"
        panel.allowedContentTypes = []
        panel.message = l10n.tr(
            "Exports the board, knowledge base and LOCAL.md as an encrypted file. Save it outside this Mac for backup.",
            "将态势板、知识库和 LOCAL.md 导出为加密文件。建议保存到这台 Mac 以外，作为备份。")
        guard panel.runModal() == .OK, let url = panel.url else { return }
        if remember {
            ExportPassphraseStore.write(passphrase)
        } else if remembered {
            ExportPassphraseStore.delete()
        }
        step = .exporting
        let pass = passphrase
        let fallback = l10n.tr("export failed", "导出失败")
        DispatchQueue.global(qos: .userInitiated).async {
            let r = GtmuxCLI.captureBounded(
                ["hq", "--export", url.path, "--passphrase-stdin"],
                timeout: 60,
                stdin: Data((pass + "\n").utf8)
            )
            // The CLI adds .age when the name lacks it; read the size from the file it says
            // it wrote rather than the one we asked for.
            let written = url.path.hasSuffix(".age") ? url.path : url.path + ".age"
            let size = (try? FileManager.default.attributesOfItem(atPath: written)[.size] as? Int64)
                .map { HQMemoryState(bytes: $0).sizeText } ?? ""
            DispatchQueue.main.async {
                if r.status == 0 {
                    self.step = .done(path: written, size: size)
                } else {
                    let msg = r.stderr.trimmingCharacters(in: .whitespacesAndNewlines)
                    self.step = .failed(msg.isEmpty ? fallback : msg)
                }
            }
        }
    }
}

// MARK: the sheet

/// The export sheet: the lock first, then the place, then what was written.
struct HQExportSheet: View {
    @ObservedObject var l10n: L10n
    @ObservedObject var flow: HQExportFlow
    var onClose: () -> Void
    @Environment(\.colorScheme) private var scheme
    @Environment(\.hqWorkspaceSheetSize) private var sheetSize

    var body: some View {
        let p = Theme.Palette.of(scheme)
        VStack(alignment: .leading, spacing: 14) {
            switch flow.step {
            case .ask: ask(p)
            case .exporting:
                HStack(spacing: 8) {
                    ProgressView().controlSize(.small)
                    Text(l10n.tr("Encrypting backup…", "正在加密备份…")).font(HQTypography.body)
                }
                .frame(maxWidth: .infinity, minHeight: 80)
            case let .done(path, size): done(path: path, size: size, p)
            case let .failed(msg): failed(msg, p)
            }
        }
        .padding(22)
        .frame(width: min(480, sheetSize.width))
        .font(HQTypography.body)
        .background(p.bg)
    }

    /// The ask step, in three blocks with a rule between them: what this is · the
    /// passphrase · what happens after.
    ///
    /// It used to be seven things stacked flat, three of them sharing a row, and a label
    /// in a fixed 64pt box beside its field. "Passphrase" does not fit that box at 12pt
    /// and came out as "Passphras / e" — and no single width could have held both it and
    /// 口令, which is why the labels now sit ABOVE their fields and the width question
    /// stops existing. The sheet is 480 wide so the primary button can finish its
    /// sentence; at 440 it read "Choose where and exp…".
    @ViewBuilder private func ask(_ p: Theme.Palette) -> some View {
        VStack(alignment: .leading, spacing: 6) {
            Text(l10n.tr("Export HQ backup", "导出 HQ 备份")).font(HQTypography.section)
            Text(l10n.tr(
                "The export includes the board, knowledge base and LOCAL.md. Choose a password to encrypt the file before saving it.",
                "导出内容包括态势板、知识库和 LOCAL.md。请设置密码，加密后再保存。"))
                .font(HQTypography.caption).foregroundStyle(p.fg2)
                .fixedSize(horizontal: false, vertical: true)
        }

        Divider()

        if flow.remembered && !flow.editing {
            // The keychain has one. A line, not a form: the decision was made last time.
            HStack(spacing: 9) {
                Image(systemName: "key.fill").font(HQTypography.caption).foregroundStyle(p.fg2)
                Text(l10n.tr("Using the password saved in Keychain", "使用钥匙串中保存的密码"))
                    .font(HQTypography.caption)
                Spacer()
                Button(l10n.tr("Change…", "更改…")) {
                    flow.editing = true
                    flow.passphrase = ""
                    flow.confirm = ""
                }
                .buttonStyle(.link).font(HQTypography.caption)
            }
            .padding(11)
            .background(RoundedRectangle(cornerRadius: 8, style: .continuous).fill(p.rowSelected.opacity(0.5)))
        } else {
            VStack(alignment: .leading, spacing: 10) {
                // `Show` rides the FIRST field's own label line: it belongs to that field,
                // and it used to sit beside the strength reading, which is a different
                // subject entirely.
                field(l10n.tr("Password", "密码"), text: $flow.passphrase, p) {
                    Toggle(l10n.tr("Show", "显示"), isOn: $flow.reveal)
                        .toggleStyle(.checkbox).font(HQTypography.caption)
                }
                field(l10n.tr("Confirm password", "确认密码"), text: $flow.confirm, p) { EmptyView() }
                hint(p)
                Toggle(l10n.tr("Save password in Keychain",
                               "将密码保存到钥匙串"), isOn: $flow.remember)
                    .toggleStyle(.checkbox).font(HQTypography.caption)
                    .fixedSize(horizontal: false, vertical: true)
            }
        }

        Divider()

        // The warning gets its own line. Nothing shares a row with the buttons any more,
        // which is what lets the primary one say what it does.
        VStack(alignment: .leading, spacing: 14) {
            Text(l10n.tr("Keep your password safe. This backup cannot be recovered without it.",
                         "请妥善保存密码，遗失后将无法恢复这份备份。"))
                .font(HQTypography.caption).foregroundStyle(p.fg3)
                .fixedSize(horizontal: false, vertical: true)
            HStack(spacing: 10) {
                Spacer()
                Button(l10n.tr("Cancel", "取消"), action: onClose).keyboardShortcut(.cancelAction)
                Button(l10n.tr("Export backup…", "导出备份…")) { flow.run(l10n: l10n) }
                    .keyboardShortcut(.defaultAction)
                    .disabled(!flow.ready)
            }
        }
    }

    /// One labelled field, the label ABOVE it and full width. `trailing` is a control that
    /// belongs to this field and rides its label line.
    @ViewBuilder private func field<T: View>(
        _ label: String, text: Binding<String>, _ p: Theme.Palette, @ViewBuilder trailing: () -> T
    ) -> some View {
        VStack(alignment: .leading, spacing: 5) {
            HStack(spacing: 8) {
                Text(label).font(HQTypography.navigation).foregroundStyle(p.fg)
                Spacer()
                trailing()
            }
            if flow.reveal {
                TextField("", text: text).textFieldStyle(.roundedBorder).font(HQTypography.body)
                    .accessibilityLabel(label)
            } else {
                SecureField("", text: text).textFieldStyle(.roundedBorder).font(HQTypography.body)
                    .accessibilityLabel(label)
            }
        }
    }

    /// One line under both fields saying the one thing to fix, or that there is nothing.
    ///
    /// It carries a MARK as well as a colour, so the reading survives a colour-blind
    /// reader and a screenshot.
    ///
    /// The row is ALWAYS rendered, empty text and all, and that is what keeps the buttons
    /// still while you type: an empty Text still occupies its line height, so the sheet is
    /// the same height before and after the first keystroke. Not rendering it when there
    /// is nothing to say costs 26pt of jump under the pointer, which is what the layout
    /// test measures. (`minHeight` is a floor, not the mechanism.)
    @ViewBuilder private func hint(_ p: Theme.Palette) -> some View {
        let (text, color, symbol): (String, Color, String) = {
            if flow.passphrase.isEmpty { return ("", p.fg3, "") }
            switch flow.strength {
            case .short:
                return (l10n.tr("Use at least \(ExportPassphrase.minLength) characters", "密码至少需要 \(ExportPassphrase.minLength) 位"),
                        Theme.Status.waiting, "exclamationmark.circle")
            case .ok, .good:
                if !flow.confirm.isEmpty && !flow.matches {
                    return (l10n.tr("Passwords do not match", "两次输入的密码不一致"), Theme.Status.waiting, "exclamationmark.circle")
                }
                if flow.strength == .good {
                    return (l10n.tr("Recommended password length", "密码长度符合建议"), Theme.Status.idle, "checkmark")
                }
                return (l10n.tr("Use 12 or more characters for a stronger password", "建议使用至少 12 位密码"), p.fg2, "circle")
            }
        }()
        HStack(spacing: 6) {
            if !symbol.isEmpty {
                Image(systemName: symbol).font(HQTypography.caption).foregroundStyle(color)
            }
            Text(text).font(HQTypography.caption).foregroundStyle(color)
            Spacer()
        }
        .frame(minHeight: 16) // a floor; the row being present at all is what holds it
    }

    @ViewBuilder private func done(path: String, size: String, _ p: Theme.Palette) -> some View {
        HStack(spacing: 8) {
            Image(systemName: "lock.fill").font(HQTypography.navigation).foregroundStyle(Theme.Status.idle)
            Text(l10n.tr("Encrypted backup exported", "已导出加密备份")).font(HQTypography.section)
        }
        VStack(alignment: .leading, spacing: 5) {
            Text(path).font(HQTypography.code).foregroundStyle(p.fg).textSelection(.enabled)
                .lineLimit(2).truncationMode(.middle)
            if !size.isEmpty {
                Text(size).font(HQTypography.caption).foregroundStyle(p.fg2)
            }
        }
        .padding(10)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(RoundedRectangle(cornerRadius: 8, style: .continuous).fill(p.rowSelected.opacity(0.5)))
        Text(flow.remember
             ? l10n.tr("Opens with the password in this Mac's keychain, gtmux hq --import, or any age tool.",
                       "密码已存入这台 Mac 的钥匙串。可用 gtmux hq --import 或 age 工具解密。")
             : l10n.tr("Opens with your password: gtmux hq --import, or any age tool. gtmux keeps no copy of it.",
                       "可用你的密码通过 gtmux hq --import 或 age 工具解密。gtmux 不保存密码。"))
            .font(HQTypography.caption).foregroundStyle(p.fg2)
            .fixedSize(horizontal: false, vertical: true)
        HStack {
            Button(l10n.tr("Show in Finder", "在访达中显示")) {
                NSWorkspace.shared.activateFileViewerSelecting([URL(fileURLWithPath: path)])
            }
            Spacer()
            Button(l10n.tr("Done", "完成"), action: onClose).keyboardShortcut(.defaultAction)
        }
    }

    @ViewBuilder private func failed(_ msg: String, _ p: Theme.Palette) -> some View {
        Text(l10n.tr("Export failed", "导出失败")).font(HQTypography.section)
        // The CLI's own words, unedited — they already say what to do next.
        ScrollView {
            Text(msg).font(HQTypography.code).foregroundStyle(Theme.Status.waiting).textSelection(.enabled)
                .frame(maxWidth: .infinity, alignment: .leading)
        }.frame(height: min(220, max(80, sheetSize.height - 160)))
        HStack {
            Spacer()
            Button(l10n.tr("Back", "返回")) { flow.step = .ask }
            Button(l10n.tr("Close", "关闭"), action: onClose).keyboardShortcut(.cancelAction)
        }
    }
}

private func memoryDateStamp() -> String {
    let f = DateFormatter()
    f.dateFormat = "yyyyMMdd"
    return f.string(from: Date())
}
