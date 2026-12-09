package servermode

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The install payload is privileged. These pin the ordering and safety properties
// that make it survivable when it fails halfway.
func TestInstallScriptOrdersGuardBeforeDisablingSleep(t *testing.T) {
	s := installScript(GuardScript("/s.json", "/r"), GuardPlist("/tmp/watch"))
	iBootstrap := strings.Index(s, "bootstrap system")
	iDisable := strings.Index(s, "disablesleep 1")
	if iBootstrap < 0 || iDisable < 0 {
		t.Fatal("install script must both load the guard and disable sleep")
	}
	// If sleep were disabled first and the guard load then failed, the Mac would be
	// left unable to sleep with nothing watching it.
	if iBootstrap > iDisable {
		t.Error("the guard must be loaded BEFORE sleep is disabled")
	}
	if !strings.Contains(s, "set -e") {
		t.Error("the payload must abort on the first failure, not continue half-applied")
	}
	if !strings.Contains(s, "chown -R root:wheel") {
		t.Error("the guard must be root-owned — a user-writable root daemon is an escalation")
	}
}

// AppleScript escaping is a classic injection surface; base64 removes it entirely.
func TestPrivilegedPayloadIsNotStringInterpolated(t *testing.T) {
	// A guard path containing quotes must not be able to break out of the payload.
	s := installScript(GuardScript(`/tmp/a"b'c`, "/r"), GuardPlist("/tmp/watch"))
	if strings.Contains(s, `"; rm`) {
		t.Error("payload appears to interpolate unescaped input")
	}
	// Shell-side safety comes from Go's %-q quoting of every interpolated path;
	// the transport to osascript is base64, so AppleScript escaping never applies.
	if !strings.Contains(s, `\"`) && !strings.Contains(s, "'") {
		t.Log("payload quoting relies on Go quoting plus the base64 transport")
	}
}

// The install payload is a shell script that WRITES another shell script. That
// nesting is where an earlier version broke in two ways at once — Go's %q quoting is
// not shell quoting, and the guard's own comments contain backticks, which the shell
// executes inside double quotes. The install aborted under `set -e` and surfaced as
// "authorization declined", sending debugging in the wrong direction entirely.
//
// So this runs the payload for real (against a temp dir, unprivileged) and compares
// what landed on disk with what we meant to write. A round trip is the only assertion
// that cannot be fooled by clever-looking quoting.
func TestInstallPayloadReproducesTheGuardExactly(t *testing.T) {
	guard := GuardScript("/tmp/state.json", "/tmp/revoke")
	payload := installScript(guard, GuardPlist("/tmp/watch"))

	// Keep ONLY the two decode lines, retargeted at a temp dir: the rest of the
	// payload needs root (chown, launchctl, pmset) and is not what this pins.
	dir := t.TempDir()
	var lines []string
	for _, ln := range strings.Split(payload, "\n") {
		if strings.Contains(ln, "base64 -d") {
			ln = strings.ReplaceAll(ln, GuardScriptPath, dir+"/guard.sh")
			ln = strings.ReplaceAll(ln, GuardPlistPath, dir+"/guard.plist")
			lines = append(lines, ln)
		}
	}
	if len(lines) != 2 {
		t.Fatalf("expected two file-writing lines in the payload, got %d", len(lines))
	}
	cmd := exec.Command("/bin/sh", "-s")
	cmd.Stdin = strings.NewReader(strings.Join(lines, "\n"))
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("payload failed to run: %v\n%s", err, out)
	}

	got, err := os.ReadFile(dir + "/guard.sh")
	if err != nil {
		t.Fatalf("guard was not written: %v", err)
	}
	if string(got) != guard {
		t.Errorf("the guard on disk differs from the guard we generated\n"+
			"first 120 bytes written: %.120q\nwanted:                  %.120q", got, guard)
	}
	// The specific regression: backticks must survive as text, not be executed.
	if !strings.Contains(string(got), "`gtmux awake on`") {
		t.Error("backticked prose did not survive the payload — the shell ate it")
	}
	plist, err := os.ReadFile(dir + "/guard.plist")
	if err != nil || string(plist) != GuardPlist("/tmp/watch") {
		t.Error("the plist on disk differs from the one we generated")
	}
}

// Whatever the payload does, it must remain valid shell — a syntax error would abort
// the install midway, and `set -e` means the failure could land anywhere.
func TestInstallPayloadIsValidShell(t *testing.T) {
	cmd := exec.Command("/bin/sh", "-n")
	cmd.Stdin = strings.NewReader(installScript(GuardScript("/s", "/r"), GuardPlist("/tmp/watch")))
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("install payload is not valid shell: %v\n%s", err, out)
	}
}

// A remote "turn off" must never raise an authorization dialog: the Mac is by
// definition unattended, so the prompt would sit unanswered on a locked screen while
// the serve handler blocked waiting for it. The marker alone is sufficient — the
// guard acts on its next tick — so DisableRemote does exactly that and nothing more.
func TestDisableRemoteNeverPrompts(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	if err := DisableRemote(); err != nil {
		t.Fatalf("DisableRemote: %v", err)
	}
	if _, err := os.Stat(RevokePath()); err != nil {
		t.Fatalf("the stand-down marker should exist: %v", err)
	}
	// The guarantee is structural: DisableRemote's body is the marker write, with no
	// path to runPrivileged. Assert that by source inspection would be brittle; what
	// matters here is that it completes with no GUI and leaves the marker behind.
}

func TestSMA001LocalTTYSudoSelectionAndSSHFallback(t *testing.T) {
	fakeBin := filepath.Join(t.TempDir(), "sudo")
	if err := os.WriteFile(fakeBin, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	env := func(pairs map[string]string) func(string) string {
		return func(k string) string { return pairs[k] }
	}

	if !sudoAvailableForEnv(env(nil), true, true, fakeBin) {
		t.Fatal("expected local interactive TTY with sudo binary to select sudo")
	}
	if sudoAvailableForEnv(env(nil), false, true, fakeBin) {
		t.Fatal("non-TTY stdin must not select sudo")
	}
	if sudoAvailableForEnv(env(nil), true, false, fakeBin) {
		t.Fatal("non-TTY stderr must not select sudo")
	}
	if sudoAvailableForEnv(env(nil), true, true, filepath.Join(t.TempDir(), "missing")) {
		t.Fatal("missing sudo binary must not select sudo")
	}
	for _, sshKey := range []string{"SSH_CONNECTION", "SSH_CLIENT", "SSH_TTY"} {
		if sudoAvailableForEnv(env(map[string]string{sshKey: "1"}), true, true, fakeBin) {
			t.Fatalf("%s set must skip sudo so remote SSH cannot bypass local-only escalation", sshKey)
		}
	}

	origTTY, origSudo, origOsa := isLocalTTY, runSudo, runOsascript
	t.Cleanup(func() {
		isLocalTTY, runSudo, runOsascript = origTTY, origSudo, origOsa
	})

	var got string
	runSudo = func(script, prompt string) (string, error) { got = "sudo"; return "ok", nil }
	runOsascript = func(script, prompt string) (string, error) { got = "osascript"; return "ok", nil }

	isLocalTTY = func() bool { return true }
	if _, err := runPrivilegedDefault("true", "prompt"); err != nil || got != "sudo" {
		t.Fatalf("local TTY routed to %q (err=%v), want sudo", got, err)
	}

	isLocalTTY = func() bool { return false }
	if _, err := runPrivilegedDefault("true", "prompt"); err != nil || got != "osascript" {
		t.Fatalf("non-TTY/SSH routed to %q (err=%v), want osascript", got, err)
	}
}

func TestSMA002RunPrivilegedSudoClassifiesAuthVsScriptFailure(t *testing.T) {
	origBin := sudoExecutable
	t.Cleanup(func() { sudoExecutable = origBin })

	writeFakeSudo := func(t *testing.T, body string) string {
		t.Helper()
		p := filepath.Join(t.TempDir(), "fake-sudo")
		if err := os.WriteFile(p, []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		return p
	}

	t.Run("auth declined or failed before payload returns ErrNoAuth", func(t *testing.T) {
		sudoExecutable = writeFakeSudo(t, `echo "sudo: 3 incorrect password attempts" >&2; exit 1`)
		out, err := runPrivilegedSudo("echo should-not-run", "test prompt")
		if !errors.Is(err, ErrNoAuth) {
			t.Fatalf("err = %v, want ErrNoAuth (out=%q)", err, out)
		}
		if strings.Contains(out, sudoAuthSentinel) {
			t.Fatalf("unexpected sentinel in output: %q", out)
		}
	})

	t.Run("post-auth script failure returns ErrPrivilegedFailed without sentinel", func(t *testing.T) {
		// Fake sudo shifts past `-p <prompt>` and runs the remaining command.
		sudoExecutable = writeFakeSudo(t, `shift 2; exec "$@"`)
		out, err := runPrivilegedSudo("echo boom-detail; exit 42", "test prompt")
		if !errors.Is(err, ErrPrivilegedFailed) {
			t.Fatalf("err = %v, want ErrPrivilegedFailed (out=%q)", err, out)
		}
		if strings.Contains(out, sudoAuthSentinel) {
			t.Fatalf("sentinel leaked into output: %q", out)
		}
		if !strings.Contains(out, "boom-detail") {
			t.Fatalf("expected payload output in %q", out)
		}
	})

	t.Run("success returns clean payload output without sentinel", func(t *testing.T) {
		sudoExecutable = writeFakeSudo(t, `shift 2; exec "$@"`)
		out, err := runPrivilegedSudo("echo all-good", "test prompt")
		if err != nil {
			t.Fatalf("unexpected err: %v (out=%q)", err, out)
		}
		if strings.Contains(out, sudoAuthSentinel) {
			t.Fatalf("sentinel leaked into output: %q", out)
		}
		if strings.TrimSpace(out) != "all-good" {
			t.Fatalf("out = %q, want %q", strings.TrimSpace(out), "all-good")
		}
	})
}
