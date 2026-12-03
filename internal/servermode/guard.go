package servermode

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/chenchaoyi/gtmux/internal/state"
)

// The de-escalation-only guard. This is the load-bearing safety component of server
// mode: a small root-owned LaunchDaemon whose ONLY power is to give sleep back.
//
// The asymmetry is the whole design. Disabling sleep requires a human at the machine
// answering an authorization prompt. Restoring it must work with nobody there at all
// — because the moments that most need sleep back (charge nearly empty, gtmux
// crashed, gtmux uninstalled, the machine rebooted into a login screen) are exactly
// the moments when no one can type a password.
//
// Therefore, by construction:
//   - the script contains NO code path that disables sleep (asserted by test);
//   - it removes itself once it has acted, so it never outlives its purpose;
//   - its removal is triggerable by an UNPRIVILEGED marker, so `off` and uninstall
//     never need a second password;
//   - it only ever runs SIP-protected binaries, and lives in a root-owned directory,
//     so a user-writable path can never become root execution.
const (
	GuardLabel      = "com.gtmux.sleepguard"
	GuardDir        = "/Library/Application Support/gtmux"
	GuardScriptPath = GuardDir + "/sleepguard.sh"
	GuardPlistPath  = "/Library/LaunchDaemons/" + GuardLabel + ".plist"

	// guardInterval is how often the guard re-checks. Short enough that an
	// abandoned machine returns to normal quickly; long enough to be free.
	guardInterval = 30
	// staleSeconds: no heartbeat for this long means gtmux is gone. Wide enough to
	// survive brief serve restarts or load spikes while still rescuing an abandoned Mac.
	staleSeconds = 300
	// bootGraceSeconds: after a reboot, give launchd and desktop login time to bring
	// `gtmux serve` back before concluding the state was abandoned. Without this, a
	// reboot where the user takes more than a few minutes to unlock/log in would kill
	// server mode via LaunchDaemon before the per-user LaunchAgent even starts.
	bootGraceSeconds = 900
	// batteryFloorPct: restore sleep at this charge. Running on battery is a
	// supported use case (carrying a closed laptop between rooms); running it to
	// empty is not.
	batteryFloorPct = 20
	// restoreTries bounds how many times one run writes and reads back before it gives
	// up and leaves everything for the next tick (a second apart).
	restoreTries = 3
)

// RevokePath is the unprivileged marker that asks the guard to stand down. Writing
// it needs no privilege, which is what makes `gtmux awake off` free.
func RevokePath() string { return filepath.Join(StateDir(), "revoke") }

// GuardScript renders the guard. Pure, so its exact content is pinned by a golden
// test — this is a security artifact and must never drift silently.
func GuardScript(statePath, revokePath string) string {
	return fmt.Sprintf(`#!/bin/sh
# gtmux sleep guard — DE-ESCALATION ONLY.
#
# Installed by `+"`gtmux awake on`"+` in the same administrator authorization that
# disabled sleep. Its only power is to give sleep back and then delete itself. There
# is deliberately no code path here that disables sleep: the worst thing this file
# can be tricked into doing is letting the Mac sleep.
#
# Generated — do not edit. See openspec/changes/server-mode.
set -u

PMSET=/usr/bin/pmset
IOREG=/usr/sbin/ioreg
STATE='%s'
REVOKE='%s'
EXITLOG='%s/last-exit.json'
FAILLOG='%s/restore-unconfirmed.json'
SELF_PLIST='%s'
SELF_SCRIPT='%s'

now=$(/bin/date +%%s)

# sleep_disabled: the kernel's live answer, read the way gtmux reads it (IOPMrootDomain's
# "SleepDisabled" = Yes; absent means off). Prints 1, 0, or nothing when the kernel's
# power node cannot be read at all.
sleep_disabled() {
  out=$("$IOREG" -r -c IOPMrootDomain -d 1 -w0 2>/dev/null) || return 0
  case "$out" in *IOPMrootDomain*) ;; *) return 0 ;; esac
  if /bin/echo "$out" | /usr/bin/grep '"SleepDisabled"' | /usr/bin/grep -qi '= *Yes'; then
    /bin/echo 1
  else
    /bin/echo 0
  fi
}

# restore <reason>: give sleep back, record why, then remove ourselves. Order
# matters — sleep is restored FIRST, so a failure in the bookkeeping can never
# leave a Mac unable to sleep.
#
# Removing ourselves waits for the kernel to say sleep is back. pmset can exit 0
# without the write taking effect, and a guard that deleted itself, its state and the
# stand-down marker on a write that did not land had nothing left to try again with
# (%%12's reproduction, 2026-10-06). So the write is retried and read back a few times;
# if the kernel still reads disabled, or cannot be read, everything stays and the next
# tick tries again. There is still no path here that disables sleep.
restore() {
  tries=0
  while :; do
    "$PMSET" -a disablesleep 0
    [ "$(sleep_disabled)" = 0 ] && break
    tries=$((tries + 1))
    if [ "$tries" -ge %d ]; then
      /bin/mkdir -p "$(/usr/bin/dirname "$FAILLOG")" 2>/dev/null
      /bin/echo "{\"at\":$now,\"reason\":\"$1\",\"tries\":$tries}" > "$FAILLOG" 2>/dev/null
      exit 1
    fi
    /bin/sleep 1
  done
  /bin/rm -f "$FAILLOG"
  /bin/mkdir -p "$(/usr/bin/dirname "$EXITLOG")" 2>/dev/null
  /bin/echo "{\"at\":$now,\"reason\":\"$1\"}" > "$EXITLOG" 2>/dev/null
  # Clear gtmux's ownership record too. Without this the stamp outlives the state it
  # describes, and the next status read sees "we think it is on, the kernel says it is
  # off" — reporting a normal shutdown as a LAPSE. The state is genuinely over; the
  # record must go with it.
  /bin/rm -f "$STATE" "$REVOKE"
  /bin/rm -f "$SELF_SCRIPT" "$SELF_PLIST"
  /bin/launchctl bootout system/%s 2>/dev/null
  exit 0
}

# 1. Explicit stand-down. An unprivileged marker — this is why turning server mode
#    off, or uninstalling gtmux, never asks for a password.
[ -f "$REVOKE" ] && restore revoked

# 2. Charge floor. Being on battery is fine and expected; running it flat is not.
#    Sample pmset once and match InternalBattery only, matching Go's parsePowerSource
#    so a low-charge UPS or peripheral listed earlier cannot trigger a false exit.
ps_out=$("$PMSET" -g ps 2>/dev/null)
batt=$(/bin/echo "$ps_out" | /usr/bin/grep "InternalBattery" | /usr/bin/grep -o '[0-9]*%%' | /usr/bin/head -1 | /usr/bin/tr -d '%%')
onbatt=$(/bin/echo "$ps_out" | /usr/bin/grep -c "Battery Power")
if [ "$onbatt" -gt 0 ] && [ -n "$batt" ] && [ "$batt" -le %d ]; then
  restore battery-low
fi

# 3. Liveness. No gtmux keeping the heartbeat means nobody is serving anything, so
#    there is nothing left to stay awake for.
#    After a reboot, allow a grace window for launchd to start gtmux again —
#    otherwise a remote machine's restart would end the session it is meant to keep.
boot=$(/usr/sbin/sysctl -n kern.boottime 2>/dev/null | /usr/bin/sed 's/^{ sec = \([0-9]*\).*/\1/')
uptime_s=$((now - ${boot:-0}))
if [ ! -f "$STATE" ]; then
  [ "$uptime_s" -gt %d ] && restore boot-reconcile
  exit 0
fi
beat=$(/usr/bin/stat -f %%m "$STATE" 2>/dev/null || /bin/echo 0)
age=$((now - beat))
if [ "$age" -gt %d ]; then
  [ "$uptime_s" -gt %d ] && restore stale-heartbeat
fi
exit 0
`, statePath, revokePath, GuardDir, GuardDir, GuardPlistPath, GuardScriptPath,
		restoreTries, GuardLabel, batteryFloorPct, bootGraceSeconds, staleSeconds, bootGraceSeconds)
}

// GuardPlist renders the LaunchDaemon.
//
//   - RunAtLoad covers the reboot path.
//   - WatchPaths makes "turn it off" prompt without any authorization: writing the
//     unprivileged stand-down marker has launchd wake the daemon, normally within a
//     second, so the user never has to type a password to make their Mac safer. (How
//     soon is launchd's to schedule; gtmux does not promise it.) Before this, turning it
//     off raised a password prompt purely to avoid waiting for the next tick — a bad
//     trade nobody asked for.
//   - StartInterval remains the backstop for everything WatchPaths cannot see
//     (charge falling, a heartbeat going stale, an abandoned boot).
func GuardPlist(watchDir string) string {
	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key><string>%s</string>
	<key>ProgramArguments</key>
	<array><string>/bin/sh</string><string>%s</string></array>
	<key>RunAtLoad</key><true/>
	<key>WatchPaths</key>
	<array><string>%s</string></array>
	<key>StartInterval</key><integer>%d</integer>
</dict>
</plist>
`, GuardLabel, GuardScriptPath, watchDir, guardInterval)
}

// GuardInstalled reports whether both halves are present. One without the other
// cannot restore sleep, which is the only job it has.
func GuardInstalled() bool {
	return fileExists(guardPlist) && fileExists(guardScript)
}

// Revoke asks the guard to stand down. Unprivileged by design. When an installed
// guard still watches a pre-migration path inside state.Dir(), write that legacy
// marker too (refusing symlinks) so `gtmux awake off` remains password-free.
func Revoke() error {
	if err := state.MkdirAll(StateDir(), 0o755); err != nil {
		return err
	}
	err := state.WriteFile(RevokePath(), []byte("1\n"), 0o644)
	if _, legacyRevoke, ok := GuardWatchedPaths(); ok && legacyRevoke != RevokePath() {
		writeLegacyRevokeIfOwned(legacyRevoke)
	}
	return err
}

func writeLegacyRevokeIfOwned(legacyRevoke string) {
	root := filepath.Clean(state.Dir())
	clean := filepath.Clean(legacyRevoke)
	rel, err := filepath.Rel(root, clean)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) || filepath.Base(clean) != "revoke" {
		return
	}
	cur := root
	parts := strings.Split(filepath.Dir(rel), string(os.PathSeparator))
	for _, p := range parts {
		if p == "" || p == "." {
			continue
		}
		cur = filepath.Join(cur, p)
		if info, statErr := os.Lstat(cur); statErr == nil {
			if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
				return
			}
		} else if !os.IsNotExist(statErr) {
			return
		}
	}
	parentInfo, err := os.Lstat(filepath.Dir(clean))
	if err != nil || parentInfo.Mode()&os.ModeSymlink != 0 || !parentInfo.IsDir() {
		return
	}
	if info, statErr := os.Lstat(clean); statErr == nil && info.Mode()&os.ModeSymlink != 0 {
		return
	}
	_ = state.WriteFile(clean, []byte("1\n"), 0o644)
}

// ClearRevoke removes a stale stand-down marker so a later enable is not undone by
// it a second after it lands.
func ClearRevoke() {
	_ = os.Remove(RevokePath())
	if _, legacyRevoke, ok := GuardWatchedPaths(); ok && legacyRevoke != RevokePath() {
		root := filepath.Clean(state.Dir()) + string(os.PathSeparator)
		if strings.HasPrefix(filepath.Clean(legacyRevoke), root) {
			_ = os.Remove(legacyRevoke)
		}
	}
}

// GuardCanOnlyRestore is the invariant, checked as data rather than trusted as
// prose: the rendered script must contain no instruction that disables sleep.
func GuardCanOnlyRestore(script string) bool {
	for _, ln := range strings.Split(script, "\n") {
		code, _, _ := strings.Cut(ln, "#") // ignore comments
		if strings.Contains(code, "disablesleep 1") {
			return false
		}
	}
	return true
}
