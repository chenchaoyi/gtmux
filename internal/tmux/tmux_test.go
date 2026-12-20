package tmux

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// withEmptyBin temporarily blanks the resolved tmux binary so the documented
// "no tmux" early-return paths can be exercised without execing a real tmux.
// (The package guarantees a zero value / error when Bin == "".)
func withEmptyBin(t *testing.T) {
	t.Helper()
	saved := Bin
	Bin = ""
	t.Cleanup(func() { Bin = saved })
}

// TestInTmux is the pure env predicate: TMUX set (non-empty) ⇒ true.
func TestInTmux(t *testing.T) {
	cases := []struct {
		name string
		set  bool
		val  string
		want bool
	}{
		{"unset → false", false, "", false},
		{"empty → false", true, "", false},
		{"set to socket path → true", true, "/tmp/tmux-501/default,1234,0", true},
		{"set to arbitrary non-empty → true", true, "x", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if c.set {
				t.Setenv("TMUX", c.val)
			} else {
				// Setenv then unset to guarantee a clean slate regardless of host env.
				t.Setenv("TMUX", "placeholder")
				if err := unsetenv("TMUX"); err != nil {
					t.Fatalf("unset TMUX: %v", err)
				}
			}
			if got := InTmux(); got != c.want {
				t.Errorf("InTmux() = %v, want %v", got, c.want)
			}
		})
	}
}

// TestRunNoBin: with no tmux binary, Run returns ("", exec.ErrNotFound) and never
// shells out.
func TestRunNoBin(t *testing.T) {
	withEmptyBin(t)
	out, err := Run("has-session")
	if out != "" {
		t.Errorf("Run out = %q, want empty", out)
	}
	if err != exec.ErrNotFound {
		t.Errorf("Run err = %v, want exec.ErrNotFound", err)
	}
}

// TestOKNoBin: OK reports false when there is no tmux binary.
func TestOKNoBin(t *testing.T) {
	withEmptyBin(t)
	if OK("has-session") {
		t.Error("OK with empty Bin must be false")
	}
}

// TestServerUpNoBin: ServerUp is false when there is no tmux binary.
func TestServerUpNoBin(t *testing.T) {
	withEmptyBin(t)
	if ServerUp() {
		t.Error("ServerUp with empty Bin must be false")
	}
}

// TestLinesNoBin: Lines returns nil (not a zero-length non-nil slice) on error.
func TestLinesNoBin(t *testing.T) {
	withEmptyBin(t)
	if got := Lines("list-panes"); got != nil {
		t.Errorf("Lines = %#v, want nil", got)
	}
}

// TestCapturePaneNoBin: both capture variants degrade to "" without tmux.
func TestCapturePaneNoBin(t *testing.T) {
	withEmptyBin(t)
	if got := CapturePane("%1"); got != "" {
		t.Errorf("CapturePane = %q, want empty", got)
	}
	if got := CapturePaneColor("%1"); got != "" {
		t.Errorf("CapturePaneColor = %q, want empty", got)
	}
}

// TestSendTextNoBin: SendText surfaces the no-tmux error when there is text to
// type; with empty text and no Enter it is a no-op that still succeeds (nothing
// is sent, so nothing can fail).
func TestSendTextNoBin(t *testing.T) {
	withEmptyBin(t)
	cases := []struct {
		name    string
		text    string
		enter   bool
		wantErr error
	}{
		{"text typed → ErrNotFound", "hello", false, exec.ErrNotFound},
		{"text + enter → ErrNotFound (text leg fails first)", "hi", true, exec.ErrNotFound},
		{"empty text, enter requested → ErrNotFound (Enter leg)", "", true, exec.ErrNotFound},
		{"empty text, no enter → nil no-op", "", false, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := SendText("%1", c.text, c.enter)
			if err != c.wantErr {
				t.Errorf("SendText(%q, enter=%v) err = %v, want %v", c.text, c.enter, err, c.wantErr)
			}
		})
	}
}

// TestSendKeyNoBin: SendKey surfaces the no-tmux error.
func TestSendKeyNoBin(t *testing.T) {
	withEmptyBin(t)
	if err := SendKey("%1", "Enter"); err != exec.ErrNotFound {
		t.Errorf("SendKey err = %v, want exec.ErrNotFound", err)
	}
}

// TestDisplayNoBin: Display returns "" without tmux, for both targeted and
// untargeted forms (exercising the optional -t branch in arg building).
func TestDisplayNoBin(t *testing.T) {
	withEmptyBin(t)
	if got := Display("", "#{session_name}"); got != "" {
		t.Errorf("Display(no target) = %q, want empty", got)
	}
	if got := Display("%1", "#{pane_id}"); got != "" {
		t.Errorf("Display(target) = %q, want empty", got)
	}
}

// TestCommandForcesUTF8 guards the daemon-radar fix: every tmux invocation must
// pass `-u` first, or a process with no UTF-8 locale (serve/tunnel LaunchAgents)
// makes tmux replace the ✳ agent glyph with "_" and the radar reports zero
// agents ("phone connected but empty" bug).
func TestCommandForcesUTF8(t *testing.T) {
	saved := Bin
	Bin = "/usr/bin/true"
	t.Cleanup(func() { Bin = saved })
	c := command("list-panes", "-a")
	if len(c.Args) < 2 || c.Args[1] != "-u" {
		t.Fatalf("expected -u as first tmux arg, got %v", c.Args)
	}
}

// TestUTF8Env injects a UTF-8 locale only when none is already selected.
func TestUTF8Env(t *testing.T) {
	hasUTF8CType := func(env []string) bool {
		for _, e := range env {
			if strings.HasPrefix(e, "LC_CTYPE=") && strings.Contains(strings.ToUpper(e), "UTF") {
				return true
			}
		}
		return false
	}

	// No locale at all (the LaunchAgent case) → inject one.
	for _, k := range []string{"LC_ALL", "LC_CTYPE", "LANG"} {
		t.Setenv(k, "placeholder")
		os.Unsetenv(k)
	}
	if !hasUTF8CType(utf8Env()) {
		t.Fatal("utf8Env must inject a UTF-8 LC_CTYPE when no locale is set")
	}

	// Already UTF-8 via LANG → leave the env untouched (no injected LC_CTYPE).
	t.Setenv("LANG", "en_US.UTF-8")
	if hasUTF8CType(utf8Env()) {
		t.Fatal("utf8Env must not add LC_CTYPE when LANG is already UTF-8")
	}
}

// unsetenv fully clears an env var. We call t.Setenv first (in the caller) so the
// testing framework restores the original value on cleanup; os.Unsetenv just
// blanks it for the duration of this test.
func unsetenv(key string) error {
	return os.Unsetenv(key)
}

func TestAttendedFrom(t *testing.T) {
	lines := []string{
		"%1\t1\t1\t1", // focused pane of an attached session → attended
		"%2\t0\t1\t1", // inactive pane in the active window
		"%3\t1\t0\t1", // active pane of a BACKGROUND window
		"%4\t1\t1\t0", // focused, but the session is detached
		"%5\t1\t1\t2", // two attached clients still counts
		"malformed line",
	}
	cases := map[string]bool{"%1": true, "%2": false, "%3": false, "%4": false, "%5": true, "%9": false}
	for pane, want := range cases {
		if got := attendedFrom(lines, pane); got != want {
			t.Fatalf("attendedFrom(%s) = %v, want %v", pane, got, want)
		}
	}
}

// "No server" is an answer (no pane is alive); any other failure is not one.
func TestNoServer(t *testing.T) {
	for stderr, want := range map[string]bool{
		"no server running on /private/tmp/tmux-501/default\n":                            true,
		"error connecting to /private/tmp/tmux-501/default (No such file or directory)\n": true,
		"error connecting to /private/tmp/tmux-501/default (Permission denied)\n":         false,
		"server exited unexpectedly\n":                                                    false,
		"":                                                                                false,
	} {
		if got := NoServer(stderr); got != want {
			t.Errorf("NoServer(%q) = %v, want %v", stderr, got, want)
		}
	}
}

// Without a tmux binary nothing is known about panes.
func TestPaneIDsWithoutTmuxIsUnknown(t *testing.T) {
	saved := Bin
	Bin = ""
	t.Cleanup(func() { Bin = saved })
	if ids, known := PaneIDs(); known || ids != nil {
		t.Fatalf("PaneIDs() = %v, %v; want unknown", ids, known)
	}
}

func TestUTF8EnvironmentRespectsLocalePrecedence(t *testing.T) {
	t.Setenv("LC_ALL", "C")
	t.Setenv("LANG", "en_US.UTF-8")
	t.Setenv("LC_CTYPE", "en_US.UTF-8")
	env := utf8Env()
	if got := env[len(env)-1]; got != "LC_ALL="+defaultUTF8Locale {
		t.Fatalf("non-UTF LC_ALL still wins: %s", got)
	}
}

func TestSAC003SendTextPreservesLeadingDashAndTrailingSemicolon(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	dir := t.TempDir()
	logPath := filepath.Join(dir, "argv.log")
	stub := filepath.Join(dir, "fake-tmux")
	script := "#!/bin/sh\nfor a in \"$@\"; do printf '%s\\n' \"$a\" >> \"$SAC003_LOG\"; done\nprintf -- '---\\n' >> \"$SAC003_LOG\"\n"
	if err := os.WriteFile(stub, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SAC003_LOG", logPath)

	saved := Bin
	Bin = stub
	t.Cleanup(func() { Bin = saved })

	cases := []struct {
		name     string
		text     string
		enter    bool
		wantText string
	}{
		{"leading -R flag lookalike", "-R", false, "-R"},
		{"leading -l flag lookalike", "-l", false, "-l"},
		{"leading -n flag lookalike", "-n", true, "-n"},
		{"standalone semicolon", ";", false, `\;`},
		{"trailing semicolon", "echo ok;", true, `echo ok\;`},
		{"interior semicolon untouched", "echo a; echo b", false, "echo a; echo b"},
		{"leading dash and trailing semicolon", "-t foo;", false, `-t foo\;`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_ = os.Remove(logPath)
			if err := SendText("%9", tc.text, tc.enter); err != nil {
				t.Fatalf("SendText(%q, %v) err = %v", tc.text, tc.enter, err)
			}
			raw, err := os.ReadFile(logPath)
			if err != nil {
				t.Fatal(err)
			}
			calls := strings.Split(strings.TrimSuffix(string(raw), "---\n"), "---\n")
			if tc.enter && len(calls) != 2 {
				t.Fatalf("expected 2 tmux invocations, got %d (%q)", len(calls), string(raw))
			}
			if !tc.enter && len(calls) != 1 {
				t.Fatalf("expected 1 tmux invocation, got %d (%q)", len(calls), string(raw))
			}
			gotFirst := strings.Split(strings.TrimSuffix(calls[0], "\n"), "\n")
			wantFirst := []string{"-u", "send-keys", "-t", "%9", "-l", "--", tc.wantText}
			if !reflect.DeepEqual(gotFirst, wantFirst) {
				t.Fatalf("first invocation argv = %q, want %q", gotFirst, wantFirst)
			}
			if tc.enter {
				gotSecond := strings.Split(strings.TrimSuffix(calls[1], "\n"), "\n")
				wantSecond := []string{"-u", "send-keys", "-t", "%9", "Enter"}
				if !reflect.DeepEqual(gotSecond, wantSecond) {
					t.Fatalf("enter invocation argv = %q, want %q", gotSecond, wantSecond)
				}
			}
		})
	}
}
