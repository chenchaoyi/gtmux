package knowledge

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	"filippo.io/age"
	"filippo.io/age/armor"
	"github.com/chenchaoyi/gtmux/internal/dispatch"
	"github.com/chenchaoyi/gtmux/internal/i18n"
	"github.com/chenchaoyi/gtmux/internal/state"
	"golang.org/x/term"
)

const (
	minBackupPassphraseRunes = 8
	defaultClipboardClearSec = 60
)

// vaultMeta records non-secret backup provenance so `vault status` can tell
// whether the current key has been backed up off-device.
type vaultMeta struct {
	LastBackupAt         int64  `json:"last_backup_at,omitempty"`
	LastBackupMethod     string `json:"last_backup_method,omitempty"`
	PublicKeyFingerprint string `json:"public_key_fingerprint,omitempty"`
}

// Package-level seams allow unit tests to exercise clipboard handoff, delayed
// clearing, and external password-manager CLIs without touching host state.
var (
	clipboardReadFn          = osClipboardRead
	clipboardWriteFn         = osClipboardWrite
	scheduleClipboardClearFn = scheduleDetachedClipboardClear
	hasPasswordsAppFn        = osHasPasswordsApp
	openPasswordsAppFn       = osOpenPasswordsApp
	runExternalStdinFn       = runExternalCommandWithStdin
	lookPathFn               = exec.LookPath
	scryptWorkFactor         = 0 // 0 uses age's default scrypt work factor.
)

func vaultMetaPath() string { return filepath.Join(Dir(), ".vault-meta.json") }

func readVaultMeta() vaultMeta {
	b, err := os.ReadFile(vaultMetaPath())
	if err != nil {
		return vaultMeta{}
	}
	var m vaultMeta
	if err := json.Unmarshal(b, &m); err != nil {
		return vaultMeta{}
	}
	return m
}

func recordVaultBackup(method, fingerprint string) {
	if err := state.MkdirAll(Dir(), 0o700); err != nil {
		return
	}
	m := vaultMeta{
		LastBackupAt:         time.Now().Unix(),
		LastBackupMethod:     method,
		PublicKeyFingerprint: fingerprint,
	}
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return
	}
	_ = state.WriteFile(vaultMetaPath(), append(b, '\n'), 0o600)
}

func formatRecoveryPayload(secret, fingerprint string, now time.Time) string {
	var sb strings.Builder
	sb.WriteString("# gtmux HQ knowledge vault recovery key\n")
	if fingerprint != "" {
		sb.WriteString("# public-key-fingerprint: " + fingerprint + "\n")
	}
	sb.WriteString("# created: " + now.UTC().Format(time.RFC3339) + "\n")
	sb.WriteString("# restore: gtmux knowledge vault restore <this-file>\n")
	sb.WriteString(strings.TrimSpace(secret) + "\n")
	return sb.String()
}

// extractAgeSecretKey extracts and validates the AGE-SECRET-KEY-1 line from a raw
// or comment-annotated recovery payload.
func extractAgeSecretKey(raw string) (string, error) {
	for _, line := range strings.Split(raw, "\n") {
		s := strings.TrimSpace(line)
		if s == "" || strings.HasPrefix(s, "#") {
			continue
		}
		if _, err := age.ParseX25519Identity(s); err == nil {
			return s, nil
		}
	}
	return "", fmt.Errorf("no valid AGE-SECRET-KEY-1 recovery key found")
}

// EncryptRecoveryBundle encrypts an age X25519 identity into an armored scrypt
// recovery bundle readable by `gtmux knowledge vault restore` and `age -d`.
func EncryptRecoveryBundle(secret, fingerprint, passphrase string, now time.Time) ([]byte, error) {
	if _, err := age.ParseX25519Identity(strings.TrimSpace(secret)); err != nil {
		return nil, fmt.Errorf("invalid vault identity: %w", err)
	}
	if utf8.RuneCountInString(passphrase) < minBackupPassphraseRunes {
		return nil, fmt.Errorf("recovery passphrase must be at least %d characters", minBackupPassphraseRunes)
	}
	r, err := age.NewScryptRecipient(passphrase)
	if err != nil {
		return nil, err
	}
	if scryptWorkFactor > 0 {
		r.SetWorkFactor(scryptWorkFactor)
	}
	var buf bytes.Buffer
	aw := armor.NewWriter(&buf)
	w, err := age.Encrypt(aw, r)
	if err != nil {
		return nil, err
	}
	if _, err := io.WriteString(w, formatRecoveryPayload(secret, fingerprint, now)); err != nil {
		_ = w.Close()
		_ = aw.Close()
		return nil, err
	}
	if err := w.Close(); err != nil {
		_ = aw.Close()
		return nil, err
	}
	if err := aw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func isEncryptedRecoveryBundle(data []byte) bool {
	trimmed := bytes.TrimSpace(data)
	return bytes.HasPrefix(trimmed, []byte(armor.Header)) || bytes.HasPrefix(trimmed, []byte("age-encryption.org/v1"))
}

// DecryptRecoveryBundle decrypts an armored or binary scrypt age recovery bundle
// and returns the validated AGE-SECRET-KEY-1 identity string.
func DecryptRecoveryBundle(data []byte, passphrase string) (string, error) {
	if passphrase == "" {
		return "", fmt.Errorf("empty recovery passphrase")
	}
	id, err := age.NewScryptIdentity(passphrase)
	if err != nil {
		return "", err
	}
	trimmed := bytes.TrimSpace(data)
	var src io.Reader = bytes.NewReader(trimmed)
	if bytes.HasPrefix(trimmed, []byte(armor.Header)) {
		src = armor.NewReader(src)
	}
	r, err := age.Decrypt(src, id)
	if err != nil {
		return "", fmt.Errorf("wrong passphrase or corrupt recovery bundle: %w", err)
	}
	plain, err := io.ReadAll(r)
	if err != nil {
		return "", err
	}
	return extractAgeSecretKey(string(plain))
}

func clipboardSHA256(text string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(text)))
	return hex.EncodeToString(sum[:])
}

// clearClipboardIfHashMatches wipes the OS clipboard only if its current trimmed
// contents match expectedHash, preserving anything the operator copied afterward.
func clearClipboardIfHashMatches(expectedHash string) (bool, error) {
	if expectedHash == "" {
		return false, nil
	}
	cur, err := clipboardReadFn()
	if err != nil {
		return false, err
	}
	if clipboardSHA256(cur) != expectedHash {
		return false, nil
	}
	if err := clipboardWriteFn(""); err != nil {
		return false, err
	}
	return true, nil
}

func detachedClipboardClearCmd(exe, expectedHash string, delaySec int) *exec.Cmd {
	cmd := exec.Command(exe, "knowledge", "vault", "--clear-clipboard-if-hash", expectedHash, "--after", strconv.Itoa(delaySec))
	cmd.Stdin = nil
	cmd.Stdout = nil
	cmd.Stderr = nil
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	return cmd
}

func scheduleDetachedClipboardClear(expectedHash string, delaySec int) error {
	if delaySec <= 0 || expectedHash == "" {
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := detachedClipboardClearCmd(exe, expectedHash, delaySec)
	if err := cmd.Start(); err != nil {
		return err
	}
	_ = cmd.Process.Release()
	return nil
}

func runExternalCommandWithStdin(bin string, args []string, stdin string) error {
	cmd := exec.Command(bin, args...)
	cmd.Stdin = strings.NewReader(stdin)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg != "" {
			return fmt.Errorf("%s failed: %w (%s)", filepath.Base(bin), err, msg)
		}
		return fmt.Errorf("%s failed: %w", filepath.Base(bin), err)
	}
	return nil
}

func backupTo1Password(secret, fp string) error {
	bin, err := lookPathFn("op")
	if err != nil {
		return fmt.Errorf("1Password CLI (`op`) not found in PATH")
	}
	title := "gtmux KB vault"
	if fp != "" {
		title = fmt.Sprintf("gtmux KB vault (%s)", fp)
	}
	payload := map[string]any{
		"title":    title,
		"category": "SECURE_NOTE",
		"fields": []map[string]any{
			{
				"id":      "notesPlain",
				"type":    "STRING",
				"purpose": "NOTES",
				"label":   "notesPlain",
				"value":   formatRecoveryPayload(secret, fp, time.Now()),
			},
		},
	}
	b, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	// Pass the JSON item template on stdin so the recovery key never appears in argv.
	return runExternalStdinFn(bin, []string{"item", "create", "-"}, string(b))
}

func backupToPass(secret, fp string) error {
	bin, err := lookPathFn("pass")
	if err != nil {
		return fmt.Errorf("`pass` CLI not found in PATH")
	}
	entry := "gtmux/kb-vault"
	if fp != "" {
		entry = "gtmux/kb-vault-" + fp
	}
	return runExternalStdinFn(bin, []string{"insert", "-m", "-f", entry}, formatRecoveryPayload(secret, fp, time.Now()))
}

func readPassphrase(passFile string, confirm bool) (string, error) {
	if passFile != "" {
		raw, err := dispatch.ReadPayload(passFile, os.Stdin)
		if err != nil {
			return "", err
		}
		pw := strings.TrimRight(raw, "\r\n")
		if confirm && utf8.RuneCountInString(pw) < minBackupPassphraseRunes {
			return "", fmt.Errorf("recovery passphrase must be at least %d characters", minBackupPassphraseRunes)
		}
		if pw == "" {
			return "", fmt.Errorf("empty recovery passphrase")
		}
		return pw, nil
	}
	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) {
		return "", fmt.Errorf("passphrase requires an interactive terminal or --passphrase-file <path|->")
	}
	if confirm {
		fmt.Fprint(os.Stderr, i18n.Tr("Enter recovery passphrase (at least 8 characters): ", "请输入恢复口令（至少 8 位）："))
	} else {
		fmt.Fprint(os.Stderr, i18n.Tr("Enter recovery passphrase: ", "请输入恢复口令："))
	}
	pw1, err := term.ReadPassword(fd)
	fmt.Fprintln(os.Stderr)
	if err != nil {
		return "", err
	}
	s1 := string(pw1)
	if confirm {
		if utf8.RuneCountInString(s1) < minBackupPassphraseRunes {
			return "", fmt.Errorf("recovery passphrase must be at least %d characters", minBackupPassphraseRunes)
		}
		fmt.Fprint(os.Stderr, i18n.Tr("Confirm recovery passphrase: ", "请再次确认恢复口令："))
		pw2, err := term.ReadPassword(fd)
		fmt.Fprintln(os.Stderr)
		if err != nil {
			return "", err
		}
		if s1 != string(pw2) {
			return "", errors.New(i18n.Tr("passphrases do not match", "两次输入的口令不一致"))
		}
	}
	if s1 == "" {
		return "", fmt.Errorf("empty recovery passphrase")
	}
	return s1, nil
}

func defaultBackupFilePath(fp string) string {
	name := "gtmux-kb-recovery.age"
	if fp != "" {
		name = fmt.Sprintf("gtmux-kb-recovery-%s.age", fp[:min(8, len(fp))])
	}
	if home := state.Home(); home != "" {
		return filepath.Join(home, name)
	}
	return name
}

func resolveBackupTargetPath(rawPath, fp string) string {
	p := rawPath
	if strings.HasPrefix(p, "~/") {
		if home := state.Home(); home != "" {
			p = filepath.Join(home, strings.TrimPrefix(p, "~/"))
		}
	}
	if st, err := os.Stat(p); err == nil && st.IsDir() {
		name := "gtmux-kb-recovery.age"
		if fp != "" {
			name = fmt.Sprintf("gtmux-kb-recovery-%s.age", fp[:min(8, len(fp))])
		}
		return filepath.Join(p, name)
	}
	return p
}

func knowledgeVaultBackup(args []string) int {
	var (
		filePath   string
		passFile   string
		toTarget   string
		copyMode   bool
		noOpen     bool
		openApp    bool
		clearAfter = defaultClipboardClearSec
	)
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "-h" || a == "--help":
			return knowledgeVaultBackupUsage()
		case a == "--copy":
			copyMode = true
		case a == "--no-open":
			noOpen = true
		case a == "--open-passwords":
			openApp = true
		case a == "--file":
			if i+1 >= len(args) {
				i18n.Sae("gtmux knowledge vault backup: --file needs a path", "gtmux knowledge vault backup: --file 需要文件路径")
				return 2
			}
			i++
			filePath = args[i]
		case strings.HasPrefix(a, "--file="):
			filePath = strings.TrimPrefix(a, "--file=")
		case a == "--passphrase-file":
			if i+1 >= len(args) {
				i18n.Sae("gtmux knowledge vault backup: --passphrase-file needs a path or -", "gtmux knowledge vault backup: --passphrase-file 需要路径或 -")
				return 2
			}
			i++
			passFile = args[i]
		case strings.HasPrefix(a, "--passphrase-file="):
			passFile = strings.TrimPrefix(a, "--passphrase-file=")
		case a == "--to":
			if i+1 >= len(args) {
				i18n.Sae("gtmux knowledge vault backup: --to needs one of copy, file, 1password, pass", "gtmux knowledge vault backup: --to 需要指定 copy、file、1password 或 pass")
				return 2
			}
			i++
			toTarget = strings.ToLower(strings.TrimSpace(args[i]))
		case strings.HasPrefix(a, "--to="):
			toTarget = strings.ToLower(strings.TrimSpace(strings.TrimPrefix(a, "--to=")))
		case a == "--clear-after":
			if i+1 >= len(args) {
				i18n.Sae("gtmux knowledge vault backup: --clear-after needs seconds", "gtmux knowledge vault backup: --clear-after 需要秒数")
				return 2
			}
			i++
			n, err := strconv.Atoi(args[i])
			if err != nil || n < 0 {
				i18n.Sae("gtmux knowledge vault backup: invalid --clear-after value", "gtmux knowledge vault backup: --clear-after 必须是非负整数秒数")
				return 2
			}
			clearAfter = n
		case strings.HasPrefix(a, "--clear-after="):
			n, err := strconv.Atoi(strings.TrimPrefix(a, "--clear-after="))
			if err != nil || n < 0 {
				i18n.Sae("gtmux knowledge vault backup: invalid --clear-after value", "gtmux knowledge vault backup: --clear-after 必须是非负整数秒数")
				return 2
			}
			clearAfter = n
		default:
			i18n.Sae("gtmux knowledge vault backup: unknown option '"+a+"'", "gtmux knowledge vault backup: 未知选项 '"+a+"'")
			return 2
		}
	}

	id, backend, err := loadVaultIdentity()
	if err != nil {
		i18n.Sae("gtmux knowledge vault backup: "+err.Error(), "gtmux knowledge vault backup: "+err.Error())
		return 1
	}
	secret := id.String()
	fp := publicKeyFingerprint(id.Recipient().String())

	// Normalize mode flags.
	switch toTarget {
	case "":
	case "copy", "clipboard":
		copyMode = true
	case "file":
		if filePath == "" {
			filePath = defaultBackupFilePath(fp)
		}
	case "1password", "pass":
	default:
		i18n.Sae("gtmux knowledge vault backup: unsupported --to target '"+toTarget+"' (use copy, file, 1password, or pass)",
			"gtmux knowledge vault backup: 不支持的 --to 目标 '"+toTarget+"'（可选 copy、file、1password、pass）")
		return 2
	}

	// Interactive menu when no explicit mode was requested on a TTY.
	if !copyMode && filePath == "" && toTarget == "" {
		if !term.IsTerminal(int(os.Stdin.Fd())) || !term.IsTerminal(int(os.Stdout.Fd())) {
			return knowledgeVaultBackupUsage()
		}
		return runInteractiveVaultBackup(secret, backend, fp, clearAfter, noOpen)
	}

	if copyMode {
		return executeClipboardBackup(secret, backend, fp, clearAfter, openApp, noOpen)
	}
	if toTarget == "1password" {
		if err := backupTo1Password(secret, fp); err != nil {
			i18n.Sae("gtmux knowledge vault backup: "+err.Error(), "gtmux knowledge vault backup: "+err.Error())
			return 1
		}
		recordVaultBackup("1password", fp)
		i18n.Say(fmt.Sprintf("✓ saved recovery key to 1Password as Secure Note (gtmux KB vault · pub %s)", fp),
			fmt.Sprintf("✓ 已将恢复密钥保存到 1Password 安全备忘录（gtmux KB vault · 公钥指纹 %s）", fp))
		return 0
	}
	if toTarget == "pass" {
		if err := backupToPass(secret, fp); err != nil {
			i18n.Sae("gtmux knowledge vault backup: "+err.Error(), "gtmux knowledge vault backup: "+err.Error())
			return 1
		}
		recordVaultBackup("pass", fp)
		i18n.Say(fmt.Sprintf("✓ saved recovery key to pass (`gtmux/kb-vault-%s`)", fp),
			fmt.Sprintf("✓ 已将恢复密钥保存到 pass（`gtmux/kb-vault-%s`）", fp))
		return 0
	}
	return executeFileBackup(secret, fp, filePath, passFile)
}

func runInteractiveVaultBackup(secret, backend, fp string, clearAfter int, noOpen bool) int {
	i18n.Say(fmt.Sprintf("Your vault key is already saved in %s for daily use on this host (pub %s).", backend, fp),
		fmt.Sprintf("你的密钥已自动存入本机 %s（公钥指纹 %s），本机日常使用无需操作。", backend, fp))
	i18n.Say("Choose how to create an off-device backup for machine migration or reinstall:",
		"请选择换机/重装用的异地备份方式：")

	type option struct {
		key   string
		label string
	}
	var opts []option
	if hasPasswordsAppFn() {
		opts = append(opts, option{
			key:   "copy",
			label: i18n.Tr("Copy recovery key silently to clipboard (auto-clears in 60s) and open Apple Passwords", "静默复制到剪贴板（60 秒后自动清空）并打开系统「密码」App"),
		})
	} else {
		opts = append(opts, option{
			key:   "copy",
			label: i18n.Tr("Copy recovery key silently to clipboard (auto-clears in 60s) for your password manager", "静默复制到剪贴板（60 秒后自动清空），直接粘贴到你的密码管理器"),
		})
	}
	defaultFile := defaultBackupFilePath(fp)
	opts = append(opts, option{
		key:   "file",
		label: i18n.Tr("Save passphrase-encrypted recovery file (.age) to "+defaultFile, "生成口令加密恢复文件（.age），保存到 "+defaultFile+"（可放任意网盘）"),
	})
	if _, err := lookPathFn("op"); err == nil {
		opts = append(opts, option{
			key:   "1password",
			label: i18n.Tr("Save directly to 1Password via `op`", "通过 `op` 一键存入 1Password"),
		})
	}
	if _, err := lookPathFn("pass"); err == nil {
		opts = append(opts, option{
			key:   "pass",
			label: i18n.Tr("Save directly to `pass`", "通过 `pass` 一键存入密码库"),
		})
	}
	for i, o := range opts {
		fmt.Printf("  %d) %s\n", i+1, o.label)
	}
	fmt.Fprint(os.Stderr, i18n.Tr(fmt.Sprintf("Select [1-%d] (default 1): ", len(opts)), fmt.Sprintf("请选择 [1-%d]（默认 1）：", len(opts))))
	reader := bufio.NewReader(os.Stdin)
	line, _ := reader.ReadString('\n')
	choice := strings.TrimSpace(line)
	idx := 0
	if choice != "" {
		n, err := strconv.Atoi(choice)
		if err != nil || n < 1 || n > len(opts) {
			i18n.Sae("gtmux knowledge vault backup: invalid selection", "gtmux knowledge vault backup: 无效选项")
			return 2
		}
		idx = n - 1
	}
	switch opts[idx].key {
	case "copy":
		return executeClipboardBackup(secret, backend, fp, clearAfter, true, noOpen)
	case "file":
		fmt.Fprint(os.Stderr, i18n.Tr(fmt.Sprintf("Output path [%s]: ", defaultFile), fmt.Sprintf("保存路径 [%s]：", defaultFile)))
		pLine, _ := reader.ReadString('\n')
		target := strings.TrimSpace(pLine)
		if target == "" {
			target = defaultFile
		}
		return executeFileBackup(secret, fp, target, "")
	case "1password":
		if err := backupTo1Password(secret, fp); err != nil {
			i18n.Sae("gtmux knowledge vault backup: "+err.Error(), "gtmux knowledge vault backup: "+err.Error())
			return 1
		}
		recordVaultBackup("1password", fp)
		i18n.Say(fmt.Sprintf("✓ saved recovery key to 1Password (pub %s)", fp),
			fmt.Sprintf("✓ 已将恢复密钥存入 1Password（公钥指纹 %s）", fp))
		return 0
	case "pass":
		if err := backupToPass(secret, fp); err != nil {
			i18n.Sae("gtmux knowledge vault backup: "+err.Error(), "gtmux knowledge vault backup: "+err.Error())
			return 1
		}
		recordVaultBackup("pass", fp)
		i18n.Say(fmt.Sprintf("✓ saved recovery key to pass (pub %s)", fp),
			fmt.Sprintf("✓ 已将恢复密钥存入 pass（公钥指纹 %s）", fp))
		return 0
	}
	return 1
}

func executeClipboardBackup(secret, backend, fp string, clearAfter int, openApp, noOpen bool) int {
	if err := clipboardWriteFn(secret); err != nil {
		i18n.Sae("gtmux knowledge vault backup: "+err.Error(), "gtmux knowledge vault backup: "+err.Error())
		return 1
	}
	recordVaultBackup("clipboard", fp)

	clearedNoteEN := "clipboard will stay populated (--clear-after 0)"
	clearedNoteZH := "未启用自动清空（--clear-after 0）"
	if clearAfter > 0 {
		hash := clipboardSHA256(secret)
		if err := scheduleClipboardClearFn(hash, clearAfter); err == nil {
			clearedNoteEN = fmt.Sprintf("clipboard will auto-clear in %ds if unchanged", clearAfter)
			clearedNoteZH = fmt.Sprintf("如剪贴板内容未变，将在 %d 秒后自动清空", clearAfter)
		}
	}

	i18n.Say(fmt.Sprintf("✓ recovery key copied to clipboard (not printed; source: %s · %s)", backend, clearedNoteEN),
		fmt.Sprintf("✓ 恢复密钥已静默复制到剪贴板（终端未打印明文；来源：%s · %s）", backend, clearedNoteZH))

	opened := false
	shouldOpen := !noOpen && (openApp || (hasPasswordsAppFn() && term.IsTerminal(int(os.Stdin.Fd()))))
	if shouldOpen && openPasswordsAppFn() {
		opened = true
	}

	userLabel := "hq-" + fp
	if opened {
		i18n.Say(fmt.Sprintf("  Opened Apple Passwords — click `+`, set Website/Title: `gtmux-kb-vault`, User Name: `%s`, and paste into Password.", userLabel),
			fmt.Sprintf("  已为你打开系统「密码」App — 点 `+` 新建：网站/标题填 `gtmux-kb-vault`，用户名填 `%s`，在密码框按 ⌘V 粘贴保存即可（将随 iCloud 自动同步）。", userLabel))
	} else {
		i18n.Say(fmt.Sprintf("  Paste into your password manager — suggested Title: `gtmux-kb-vault`, Account: `%s`.", userLabel),
			fmt.Sprintf("  请直接粘贴到你的密码管理器 — 建议标题：`gtmux-kb-vault`，用户名/标识：`%s`。", userLabel))
	}
	i18n.Say("  On a new machine, copy that password and run: `gtmux knowledge vault restore --from-clipboard`",
		"  换新机器恢复时，复制该密码并运行：`gtmux knowledge vault restore --from-clipboard`")
	return 0
}

func executeFileBackup(secret, fp, rawPath, passFile string) int {
	target := resolveBackupTargetPath(rawPath, fp)
	pw, err := readPassphrase(passFile, true)
	if err != nil {
		i18n.Sae("gtmux knowledge vault backup: "+err.Error(), "gtmux knowledge vault backup: "+err.Error())
		return 1
	}
	bundle, err := EncryptRecoveryBundle(secret, fp, pw, time.Now())
	if err != nil {
		i18n.Sae("gtmux knowledge vault backup: "+err.Error(), "gtmux knowledge vault backup: "+err.Error())
		return 1
	}
	if err := state.MkdirAll(filepath.Dir(target), 0o700); err != nil {
		i18n.Sae("gtmux knowledge vault backup: "+err.Error(), "gtmux knowledge vault backup: "+err.Error())
		return 1
	}
	if err := state.WriteFile(target, bundle, 0o600); err != nil {
		i18n.Sae("gtmux knowledge vault backup: "+err.Error(), "gtmux knowledge vault backup: "+err.Error())
		return 1
	}
	recordVaultBackup("file", fp)
	i18n.Say(fmt.Sprintf("✓ wrote passphrase-encrypted recovery bundle to %s (0600 · pub %s)", target, fp),
		fmt.Sprintf("✓ 已生成口令加密恢复文件：%s（权限 0600 · 公钥指纹 %s）", target, fp))
	i18n.Say(fmt.Sprintf("  Safe to store in cloud drive or private backup. Restore on any host with:\n  gtmux knowledge vault restore %s", target),
		fmt.Sprintf("  该文件本身已强加密，可放心存入网盘或私人备份。换机恢复只需运行：\n  gtmux knowledge vault restore %s", target))
	return 0
}

func knowledgeVaultRestore(args []string) int {
	var (
		filePath      string
		passFile      string
		fromClipboard bool
	)
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "-h" || a == "--help":
			return knowledgeVaultRestoreUsage()
		case a == "--from-clipboard":
			fromClipboard = true
		case a == "--file":
			if i+1 >= len(args) {
				i18n.Sae("gtmux knowledge vault restore: --file needs a path or -", "gtmux knowledge vault restore: --file 需要路径或 -")
				return 2
			}
			i++
			filePath = args[i]
		case strings.HasPrefix(a, "--file="):
			filePath = strings.TrimPrefix(a, "--file=")
		case a == "--passphrase-file":
			if i+1 >= len(args) {
				i18n.Sae("gtmux knowledge vault restore: --passphrase-file needs a path or -", "gtmux knowledge vault restore: --passphrase-file 需要路径或 -")
				return 2
			}
			i++
			passFile = args[i]
		case strings.HasPrefix(a, "--passphrase-file="):
			passFile = strings.TrimPrefix(a, "--passphrase-file=")
		case strings.HasPrefix(a, "-"):
			i18n.Sae("gtmux knowledge vault restore: unknown option '"+a+"'", "gtmux knowledge vault restore: 未知选项 '"+a+"'")
			return 2
		default:
			if filePath != "" {
				i18n.Sae("gtmux knowledge vault restore: unexpected extra argument '"+a+"'", "gtmux knowledge vault restore: 多余的参数 '"+a+"'")
				return 2
			}
			filePath = a
		}
	}

	if fromClipboard && filePath != "" {
		i18n.Sae("gtmux knowledge vault restore: use either a file path or --from-clipboard, not both",
			"gtmux knowledge vault restore: 请选择文件或 --from-clipboard，不要同时指定")
		return 2
	}
	if !fromClipboard && filePath == "" {
		return knowledgeVaultRestoreUsage()
	}

	var (
		rawBytes []byte
		clipHash string
	)
	if fromClipboard {
		txt, err := clipboardReadFn()
		if err != nil {
			i18n.Sae("gtmux knowledge vault restore: "+err.Error(), "gtmux knowledge vault restore: "+err.Error())
			return 1
		}
		rawBytes = []byte(txt)
		clipHash = clipboardSHA256(txt)
	} else {
		p := filePath
		if strings.HasPrefix(p, "~/") {
			if home := state.Home(); home != "" {
				p = filepath.Join(home, strings.TrimPrefix(p, "~/"))
			}
		}
		raw, err := dispatch.ReadPayload(p, os.Stdin)
		if err != nil {
			i18n.Sae("gtmux knowledge vault restore: "+err.Error(), "gtmux knowledge vault restore: "+err.Error())
			return 1
		}
		rawBytes = []byte(raw)
	}

	var (
		secret string
		err    error
	)
	if isEncryptedRecoveryBundle(rawBytes) {
		pw, pwErr := readPassphrase(passFile, false)
		if pwErr != nil {
			i18n.Sae("gtmux knowledge vault restore: "+pwErr.Error(), "gtmux knowledge vault restore: "+pwErr.Error())
			return 1
		}
		secret, err = DecryptRecoveryBundle(rawBytes, pw)
	} else {
		secret, err = extractAgeSecretKey(string(rawBytes))
	}
	if err != nil {
		i18n.Sae("gtmux knowledge vault restore: "+err.Error(), "gtmux knowledge vault restore: "+err.Error())
		return 1
	}

	rep, err := ImportVaultKey(secret)
	if err != nil {
		i18n.Sae("gtmux knowledge vault restore: "+err.Error(), "gtmux knowledge vault restore: "+err.Error())
		return 1
	}

	clearedMsgEN := ""
	clearedMsgZH := ""
	if fromClipboard && clipHash != "" {
		if cleared, _ := clearClipboardIfHashMatches(clipHash); cleared {
			clearedMsgEN = " · clipboard cleared"
			clearedMsgZH = " · 已自动清空剪贴板"
		}
	}

	i18n.Say(fmt.Sprintf("✓ vault key restored into %s (pub %s · %d encrypted entry(ies) readable%s)",
		rep.Backend, rep.PublicKeyFingerprint, rep.SensitiveEncrypted, clearedMsgEN),
		fmt.Sprintf("✓ 恢复密钥已写入本机 %s（公钥指纹 %s · 可解密 %d 条敏感条目%s）",
			rep.Backend, rep.PublicKeyFingerprint, rep.SensitiveEncrypted, clearedMsgZH))
	return 0
}

func knowledgeVaultClearClipboard(args []string) int {
	var (
		expectedHash string
		delaySec     int
	)
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--clear-clipboard-if-hash":
			if i+1 < len(args) {
				i++
				expectedHash = args[i]
			}
		case "--after":
			if i+1 < len(args) {
				i++
				if n, err := strconv.Atoi(args[i]); err == nil && n > 0 {
					delaySec = n
				}
			}
		}
	}
	if expectedHash == "" {
		return 0
	}
	if delaySec > 0 {
		time.Sleep(time.Duration(delaySec) * time.Second)
	}
	_, _ = clearClipboardIfHashMatches(expectedHash)
	return 0
}

func knowledgeVaultBackupUsage() int {
	i18n.Say(`usage: gtmux knowledge vault backup [options]
  (no flags on TTY)                   # interactive backup wizard
  --copy [--clear-after 60] [--no-open] # silently copy key to clipboard (auto-clears) and open Passwords on macOS
  --file <path> [--passphrase-file <path|->] # write a passphrase-encrypted 0600 .age recovery bundle
  --to <copy|file|1password|pass>     # send recovery key directly to a supported target (stdin only, never argv)`,
		`用法：gtmux knowledge vault backup [选项]
  （交互终端无参数）                   # 启动交互式备份向导
  --copy [--clear-after 60] [--no-open] # 静默复制到剪贴板（默认 60 秒后自动清空），macOS 自动打开「密码」App
  --file <路径> [--passphrase-file <路径|->] # 生成口令加密的 0600 .age 恢复文件（可放任意网盘）
  --to <copy|file|1password|pass>     # 直接写入指定目标（仅走标准输入，密钥绝不出现在命令行参数中）`)
	return 2
}

func knowledgeVaultRestoreUsage() int {
	i18n.Say(`usage: gtmux knowledge vault restore [<file> | --from-clipboard] [--passphrase-file <path|->]
  <file>                              # restore from an encrypted .age recovery bundle or raw key file
  --from-clipboard                    # import recovery key from clipboard and clear clipboard immediately`,
		`用法：gtmux knowledge vault restore [<文件> | --from-clipboard] [--passphrase-file <路径|->]
  <文件>                              # 从加密 .age 恢复文件或原始密钥文件还原并写入本机密钥库
  --from-clipboard                    # 从剪贴板导入恢复密钥并立即清空剪贴板`)
	return 2
}
