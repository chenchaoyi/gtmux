package dispatchbridge

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/chenchaoyi/gtmux/internal/resume"
	"github.com/chenchaoyi/gtmux/internal/tmux"
)

// RCR-001: When a pane previously ran Codex (leaving a retired Codex frontend
// index) and now runs a known non-Codex agent (such as agy or Claude Code)
// before its first turn, DispatchIO must NOT hijack delivery into the dead
// Codex RPC submitter, while preserving fail-closed Codex routing for unretired
// records and shell/Codex/bridge foregrounds.
func TestRCR001_DispatchIOSkipsRetiredCodexNativeSubmitForOtherKnownAgent(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	loc := "hq:0.0"

	// Stub tmux to return a controlled #{pane_current_command} and loc.
	bin := t.TempDir()
	fgFile := filepath.Join(bin, "fg")
	tmuxStub := filepath.Join(bin, "tmux")
	script := "#!/bin/sh\n" +
		"for arg in \"$@\"; do\n" +
		"  case \"$arg\" in\n" +
		"    *pane_current_command*) cat '" + fgFile + "'; exit 0 ;;\n" +
		"    *session_name*window_index*pane_index*) printf '%s\\n' '" + loc + "'; exit 0 ;;\n" +
		"  esac\n" +
		"done\n" +
		"exit 0\n"
	if err := os.WriteFile(tmuxStub, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	oldBin := tmux.Bin
	tmux.Bin = tmuxStub
	t.Cleanup(func() { tmux.Bin = oldBin })

	setFG := func(cmd string) {
		if err := os.WriteFile(fgFile, []byte(cmd+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	retired := resume.Record{
		Agent:           "codex",
		SessionID:       "01a226a2-c661-7551-9f5d-ad8a4b67725f",
		HomeID:          "a5aeff6655d7a88079089e92a8d68c41",
		Frontend:        "ad50f4abeebf7d3303fab8b7b11ad349",
		FrontendRetired: true,
		Cwd:             home,
	}
	if err := resume.Save(loc, retired); err != nil {
		t.Fatal(err)
	}

	for _, fg := range []string{"agy", "claude", "2.1.332", "kimi", "gemini"} {
		setFG(fg)
		// Even when hqnudge's prepareNativeWake passes "codex", a live non-Codex
		// agent on a retired Codex record must fall through to terminal paste.
		io := DispatchIO("%13", "codex")
		if io.SubmitNative != nil {
			t.Fatalf("fg=%q with retired Codex record must not attach SubmitNative", fg)
		}
	}

	// Shells, Codex itself, and the gtmux wrapper must keep fail-closed Codex routing.
	for _, fg := range []string{"bash", "zsh", "codex", "gtmux", ""} {
		setFG(fg)
		io := DispatchIO("%13", "codex")
		if io.SubmitNative == nil {
			t.Fatalf("fg=%q with retired Codex record must still fail closed via SubmitNative", fg)
		}
	}

	// An unretired (active) Codex frontend index must always keep SubmitNative.
	if err := os.RemoveAll(resume.Dir()); err != nil {
		t.Fatal(err)
	}
	active := retired
	active.FrontendRetired = false
	if err := resume.Save(loc, active); err != nil {
		t.Fatal(err)
	}
	setFG("agy")
	if io := DispatchIO("%13", "codex"); io.SubmitNative == nil {
		t.Fatal("unretired Codex record must keep SubmitNative attached")
	}
}
