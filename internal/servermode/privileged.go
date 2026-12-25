package servermode

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/chenchaoyi/gtmux/internal/i18n"
	"github.com/chenchaoyi/gtmux/internal/state"
)

// The privileged half. Everything here is written so that the FAILURE modes are
// safe: a refused authorization changes nothing, a partial install is undone, and
// nothing is ever reported as on until the kernel has been asked and agreed.

// EnableThresholdPct is the charge below which enabling is refused: a session that
// would end almost immediately is not worth an authorization prompt.
const EnableThresholdPct = 30

// Variables so tests stand in for the authorization dialog and the root-owned guard
// files, which a test must never raise or read. The waits are how long Disable gives the
// kernel: the guard normally wakes on the marker within about a second, a direct write
// lands faster.
const (
	sudoBin          = "/usr/bin/sudo"
	sudoAuthSentinel = "__GTMUX_PRIV_AUTH_OK__"
)

var (
	runPrivileged    = runPrivilegedDefault
	isLocalTTY       = sudoAvailableForLocalTTY
	runSudo          = runPrivilegedSudo
	runOsascript     = runPrivilegedOsascript
	sudoExecutable   = sudoBin
	guardInstalled   = GuardInstalled
	guardRestoreWait = 8 * time.Second
	writeRestoreWait = 3 * time.Second
)

var (
	ErrUnsupported  = errors.New("server mode is not supported on this platform")
	ErrLowBattery   = errors.New("battery too low to start server mode")
	ErrNotVerified  = errors.New("the sleep setting did not take effect")
	ErrGuardMissing = errors.New("the de-escalation guard could not be installed")
	ErrNoAuth       = errors.New("administrator authorization was declined or unavailable")
	// ErrPrivilegedFailed: the user DID authorize, but the privileged script failed.
	// A separate error because the remedy is completely different.
	ErrPrivilegedFailed = errors.New("the privileged step failed after you authorized it")
)

// isUserCancelled recognises the dialog being dismissed. osascript reports it as
// error -128 ("User canceled"); a headless session (no GUI to show the dialog) also
// lands here, which is the correct outcome — enabling needs a human at the machine.
func isUserCancelled(out string) bool {
	return strings.Contains(out, "-128") ||
		strings.Contains(strings.ToLower(out), "user canceled") ||
		strings.Contains(strings.ToLower(out), "user cancelled")
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	if s == "" {
		return "no output"
	}
	return s
}

func isCharDevice(f *os.File) bool {
	if f == nil {
		return false
	}
	fi, err := f.Stat()
	if err != nil {
		return false
	}
	return (fi.Mode() & os.ModeCharDevice) != 0
}

// sudoAvailableForLocalTTY reports whether the process is attached to a local,
// interactive terminal where sudo can prompt the human at the machine (or trigger
// native macOS Touch ID via /etc/pam.d/sudo_local's pam_tid.so). Any SSH session
// returns false so remote headless escalation stays refused via the osascript path.
func sudoAvailableForLocalTTY() bool {
	return sudoAvailableForEnv(os.Getenv, isCharDevice(os.Stdin), isCharDevice(os.Stderr), sudoExecutable)
}

func sudoAvailableForEnv(getenv func(string) string, stdinTTY, stderrTTY bool, bin string) bool {
	if getenv("SSH_CONNECTION") != "" || getenv("SSH_CLIENT") != "" || getenv("SSH_TTY") != "" {
		return false
	}
	if !stdinTTY || !stderrTTY {
		return false
	}
	if bin == "" {
		return false
	}
	_, err := os.Stat(bin)
	return err == nil
}

// runPrivilegedDefault prefers sudo in a local interactive terminal (avoiding the
// legacy macOS AppleScript malware-warning dialog and allowing Touch ID when
// pam_tid.so is configured), and falls back to osascript for non-TTY callers
// (such as the menu-bar app) or SSH sessions.
func runPrivilegedDefault(script, prompt string) (string, error) {
	if isLocalTTY() {
		return runSudo(script, prompt)
	}
	return runOsascript(script, prompt)
}

// runPrivilegedSudo executes a base64-encoded shell script as root via sudo.
// A stdout sentinel emitted before the payload runs unambiguously distinguishes
// declined/failed sudo authentication (ErrNoAuth) from a post-authentication
// script failure (ErrPrivilegedFailed), even when timestamp_timeout=0 or sudo
// output is localized.
func runPrivilegedSudo(script, prompt string) (string, error) {
	enc := base64.StdEncoding.EncodeToString([]byte(script))
	shellCmd := fmt.Sprintf(
		`/bin/echo %s; echo %s | /usr/bin/base64 -d | /bin/sh`,
		sudoAuthSentinel, enc)
	sudoPrompt := fmt.Sprintf("[gtmux] %s\n%s", strings.ReplaceAll(prompt, "\n", " "), i18n.Tr("Password: ", "密码："))
	cmd := exec.Command(sudoExecutable, "-p", sudoPrompt, "/bin/sh", "-c", shellCmd)
	cmd.Stdin = os.Stdin
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = io.MultiWriter(os.Stderr, &errBuf)
	err := cmd.Run()

	stdoutStr := outBuf.String()
	authed := strings.Contains(stdoutStr, sudoAuthSentinel)
	cleanOut := stripAuthSentinel(stdoutStr)
	combined := cleanOut
	if errStr := errBuf.String(); errStr != "" {
		if combined != "" && !strings.HasSuffix(combined, "\n") {
			combined += "\n"
		}
		combined += errStr
	}

	if err == nil {
		return combined, nil
	}
	if !authed {
		return combined, fmt.Errorf("%w: %v", ErrNoAuth, err)
	}
	return combined, fmt.Errorf("%w: %s", ErrPrivilegedFailed, firstLine(combined))
}

func stripAuthSentinel(s string) string {
	s = strings.Replace(s, sudoAuthSentinel+"\r\n", "", 1)
	s = strings.Replace(s, sudoAuthSentinel+"\n", "", 1)
	s = strings.Replace(s, sudoAuthSentinel, "", 1)
	return s
}

// runPrivilegedOsascript executes a shell script as root via one macOS authorization
// prompt.
//
// The script is passed base64-encoded rather than interpolated: AppleScript string
// escaping is a well-known source of injection and of silently-mangled commands, and
// base64 has no characters that need escaping at all.
//
// It returns the combined output. Note that output — not the exit status — is what
// callers must judge: `pmset` exits 0 even when it refuses for lack of privilege.
func runPrivilegedOsascript(script, prompt string) (string, error) {
	enc := base64.StdEncoding.EncodeToString([]byte(script))
	osa := fmt.Sprintf(
		`do shell script "echo %s | /usr/bin/base64 -d | /bin/sh" with prompt "%s" with administrator privileges`,
		enc, strings.ReplaceAll(prompt, `"`, `'`))
	out, err := exec.Command("osascript", "-e", osa).CombinedOutput()
	if err == nil {
		return string(out), nil
	}
	// Distinguish "the user said no" from "the script blew up". Reporting a failed
	// install as a declined authorization sends the user looking in exactly the wrong
	// place — it cost a debugging session to learn that.
	if isUserCancelled(string(out)) {
		return string(out), fmt.Errorf("%w: %v", ErrNoAuth, err)
	}
	return string(out), fmt.Errorf("%w: %s", ErrPrivilegedFailed, firstLine(string(out)))
}

// LowBatteryError carries the reading that caused the refusal, even if power changes later.
type LowBatteryError struct{ Percent int }

func (e *LowBatteryError) Error() string {
	return fmt.Sprintf("%s: %d%% left, floor is %d%%", ErrLowBattery, e.Percent, EnableThresholdPct)
}

func (e *LowBatteryError) Unwrap() error { return ErrLowBattery }

// Enable turns on the clamshell tier: it disables sleep AND installs the guard in
// one authorization, then VERIFIES the effect before claiming success.
//
// The verification is not defensive padding. `pmset` reports success when it has
// done nothing, and the setting is invisible to that tool's own reporting, so an
// unverified enable is how gtmux would end up telling someone their Mac is being
// kept awake when it is not — and later that sleep was restored when it was not.
func Enable() error {
	sup := Supported()
	if !sup.OK {
		return fmt.Errorf("%w (%s)", ErrUnsupported, sup.Reason)
	}
	if src, pct, hasBattery := Power(); hasBattery && src == PowerBattery && pct < EnableThresholdPct {
		return &LowBatteryError{Percent: pct}
	}

	// A stale stand-down marker would make the guard undo this a moment after it
	// lands, which would look like "it just doesn't work".
	ClearRevoke()
	if err := state.MkdirAll(StateDir(), 0o755); err != nil {
		return err
	}

	install := installScript(GuardScript(StatePath(), RevokePath()), GuardPlist(StateDir()))
	if _, err := runPrivileged(install,
		i18n.Tr("Authorize gtmux to keep this Mac awake with the lid closed.", "请授权 gtmux 让 Mac 在合盖后继续运行。")); err != nil {
		return err
	}

	// Ask the kernel, not the command. Give the write a moment to land first.
	if !awaitSleepDisabled(true, 3*time.Second) {
		_ = disablesleepOffBestEffort()
		return ErrNotVerified
	}
	// A Mac that cannot sleep with nothing installed to restore it is strictly worse
	// than one that never enabled. Undo rather than leave that behind.
	if !GuardInstalled() {
		_ = disablesleepOffBestEffort()
		return ErrGuardMissing
	}
	return writeStamp(TierClamshell)
}

// installScript is the one privileged payload: place the guard root-owned, load it,
// then disable sleep. Order matters — the guard is in place BEFORE sleep is
// disabled, so there is never a window where the Mac cannot sleep and nothing is
// watching.
//
// File contents are embedded as BASE64, never as shell-quoted text. An earlier
// version interpolated them with Go's %q, which produced two failures at once: Go
// quoting is not shell quoting (its `\n` stays a literal backslash-n inside shell
// double quotes, so the guard was written as one broken line), and the guard's own
// comments contain BACKTICKS — which the shell executes inside double quotes. With
// `set -e` that aborted the whole install, and the caller reported it as "authorization
// declined". Base64's alphabet has no character the shell treats specially, so this
// class of bug cannot recur. (Same footgun as the `--body "$(…)"` one in CLAUDE.md.)
func installScript(guard, plist string) string {
	return fmt.Sprintf(`set -e
/bin/mkdir -p %[1]q
/bin/echo %[2]q | /usr/bin/base64 -d > %[3]q
/usr/sbin/chown -R root:wheel %[1]q
/bin/chmod 755 %[3]q
/bin/echo %[4]q | /usr/bin/base64 -d > %[5]q
/usr/sbin/chown root:wheel %[5]q
/bin/chmod 644 %[5]q
/bin/launchctl bootout system/%[6]s 2>/dev/null || true
/bin/launchctl bootstrap system %[5]q
/usr/bin/pmset -a disablesleep 1
`, GuardDir, base64.StdEncoding.EncodeToString([]byte(guard)), GuardScriptPath,
		base64.StdEncoding.EncodeToString([]byte(plist)), GuardPlistPath, GuardLabel)
}

// DisableRemote stands server mode down WITHOUT any authorization prompt: it writes
// the unprivileged marker and lets the guard do the rest on its next tick.
//
// This is the only correct behaviour for a request that did not come from someone
// sitting at the Mac. Raising an authorization dialog for a remote caller would put a
// password prompt on an unattended screen with nobody to answer it — and block the
// serve request handler waiting for a reply that never comes. The phone tapping
// "turn off" must not be able to hang the Mac's UI.
//
// This call returns after writing the marker; the guard acts when it next runs.
// Whether sleep came back is for the next status read to report, not for this call to
// promise. The guard keeps retrying a restore the kernel does not confirm.
func DisableRemote() error { return Revoke() }

// Disable turns server mode off. It asks for NO password in the normal case.
//
// Writing the stand-down marker needs no privilege, and the daemon watches that path,
// so launchd normally wakes it within about a second and it restores sleep as root.
// Making the user
// authenticate to make their machine SAFER was a mistake in the first version: it put
// a password prompt in front of the one action that must never be able to fail, and
// it was purely to save a few seconds of waiting.
//
// The privileged fallback survives for the one case that needs it — the guard is
// missing (someone removed it, or the sleep setting was never ours), where nothing
// else can restore sleep.
func Disable() error {
	if err := Revoke(); err != nil {
		return err
	}
	if guardInstalled() {
		// The daemon does the work. Wait briefly so callers can report the result,
		// but a timeout is NOT a failure: the marker is down and it will act. Only a
		// confirmed reading clears our record: an unreadable kernel is not "sleep is
		// back", and the marker must stay for the guard to act on.
		if awaitSleepDisabled(false, guardRestoreWait) {
			clearStamp()
			ClearRevoke()
		}
		return nil
	}
	// No guard: only a privileged write can put this right, and it is done only when
	// the kernel says so. The authorization succeeding says nothing about the write, and
	// pmset exits 0 when it refuses. This used to return the nil error of a write the
	// kernel never confirmed, and the CLI reported it as done (%12, 2026-10-06).
	script := `/usr/bin/pmset -a disablesleep 0`
	out, err := runPrivileged(script, i18n.Tr("Authorize gtmux to restore sleep.", "请授权 gtmux 恢复正常睡眠。"))
	if err != nil {
		return err
	}
	if WriteRefused(out) {
		return fmt.Errorf("%w: %s", ErrPrivilegedFailed, firstLine(out))
	}
	if !awaitSleepDisabled(false, writeRestoreWait) {
		return ErrNotVerified
	}
	clearStamp()
	ClearRevoke()
	return nil
}

// awaitSleepDisabled polls the live kernel state until it matches want. Polling
// rather than reading once: the write is asynchronous, and reading too early was
// what made an earlier draft report a successful restore as a failure. A reading
// that cannot be taken matches neither value.
func awaitSleepDisabled(want bool, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for {
		if on, known := ReadSleepDisabled(); known && on == want {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(200 * time.Millisecond)
	}
}

// disablesleepOffBestEffort undoes a partially-applied enable. Best effort: it runs
// inside a failure path, and the guard is the real backstop.
func disablesleepOffBestEffort() error {
	_ = Revoke()
	_, err := runPrivileged(`/usr/bin/pmset -a disablesleep 0
/bin/launchctl bootout system/`+GuardLabel+` 2>/dev/null || true`,
		i18n.Tr("Authorize gtmux to undo an incomplete change.", "请授权 gtmux 撤销未完成的更改。"))
	return err
}

var stateWriteMu sync.Mutex

// writeStateAtomic replaces state.json via a synced temp file + rename so concurrent
// readers (LoadState, sleepguard.sh) never observe a truncated or partially-written
// stamp.
func writeStateAtomic(b []byte) error {
	dir := StateDir()
	if err := state.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	f, err := state.CreateTemp(dir, ".state-*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmp)
		}
	}()
	if _, err := f.Write(b); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmp, StatePath()); err != nil {
		return err
	}
	cleanup = false
	return nil
}

// writeStamp records that gtmux owns this state — the thing that separates "ours to
// clean up" from "someone else's, report only".
func writeStamp(tier string) error {
	stateWriteMu.Lock()
	defer stateWriteMu.Unlock()
	now := time.Now().Unix()
	b, err := json.Marshal(Record{Tier: tier, Since: now, HeartbeatAt: now})
	if err != nil {
		return err
	}
	return writeStateAtomic(b)
}

// Heartbeat refreshes liveness. It is what tells the guard gtmux is still here to
// serve — never an expiry.
func Heartbeat() error {
	stateWriteMu.Lock()
	defer stateWriteMu.Unlock()
	rec, ok := LoadState()
	if !ok {
		return nil // not ours / not on
	}
	rec.HeartbeatAt = time.Now().Unix()
	b, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	return writeStateAtomic(b)
}

// HeartbeatIfOwnedAt refreshes an owned server-mode stamp without spawning pmset or
// ioreg, returning true only when a write occurred. Used by serve's dedicated heartbeat
// loop and fast tick so hub or slow-tick stalls cannot starve the sleepguard window.
func HeartbeatIfOwnedAt(now time.Time, minInterval time.Duration) bool {
	stateWriteMu.Lock()
	defer stateWriteMu.Unlock()
	rec, ok := LoadState()
	if !ok {
		return false
	}
	if minInterval > 0 && rec.HeartbeatAt > 0 && now.Sub(time.Unix(rec.HeartbeatAt, 0)) < minInterval {
		return false
	}
	rec.HeartbeatAt = now.Unix()
	b, err := json.Marshal(rec)
	if err != nil {
		return false
	}
	return writeStateAtomic(b) == nil
}

func clearStamp() {
	stateWriteMu.Lock()
	defer stateWriteMu.Unlock()
	_ = os.Remove(StatePath())
}

// ClearStampForLapse drops our ownership record after the setting stopped taking
// effect on its own. The state is genuinely over — keeping the stamp would make
// every later status report a lapse that already happened, and would make the guard
// look responsible for something it did not do.
func ClearStampForLapse() {
	clearStamp()
	ClearRevoke()
}
