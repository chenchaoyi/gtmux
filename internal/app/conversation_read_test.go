package app

import (
	"encoding/base64"
	"errors"
	"github.com/chenchaoyi/gtmux/internal/resume"
	"github.com/chenchaoyi/gtmux/internal/server"
	"github.com/chenchaoyi/gtmux/internal/sessionpolicy"
	"github.com/chenchaoyi/gtmux/internal/tmux"
	"os"
	"path/filepath"
	"testing"
)

func TestCAS003PaneAssociationIsNotAnEmptyConversation(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("CODEX_HOME", "")
	stub := filepath.Join(t.TempDir(), "tmux")
	if e := os.WriteFile(stub, []byte("#!/bin/sh\ncase \"$6\" in '#{pane_id}') echo '%1';; *) echo 'fixture:0.0';; esac\n"), 0700); e != nil {
		t.Fatal(e)
	}
	old := tmux.Bin
	tmux.Bin = stub
	t.Cleanup(func() { tmux.Bin = old })
	check := func() {
		t.Helper()
		for _, history := range []bool{false, true} {
			_, _, e := transcriptWindowForPane("%1", 0, history)
			if !errors.Is(e, server.ErrConversationUnassociated) {
				t.Fatal("bad association disguised as empty history", e)
			}
		}
	}
	check()
	if e := resume.Save("fixture:0.0", resume.Record{Agent: "claude", SessionID: "empty"}); e != nil {
		t.Fatal(e)
	}
	b, _, e := transcriptForPane("%1", 0)
	if e != nil || string(b) != "[]" {
		t.Fatal("genuine empty changed", string(b), e)
	}
	// A source I/O failure is not an empty conversation either.
	logDir := filepath.Join(os.Getenv("HOME"), ".claude", "projects", "fixture", "empty.jsonl")
	if err := os.MkdirAll(logDir, 0700); err != nil {
		t.Fatal(err)
	}
	if _, _, err := transcriptForPane("%1", 0); !errors.Is(err, server.ErrConversationUnavailable) {
		t.Fatal("source read error swallowed", err)
	}
	if err := os.Remove(logDir); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(resume.Dir(), base64.RawURLEncoding.EncodeToString([]byte("fixture:0.0"))+".json")
	if e := os.WriteFile(path, []byte(`{"agent":"claude","sessionId":"empty"} garbage`), 0600); e != nil {
		t.Fatal(e)
	}
	check()
	if e := resume.Save("fixture:0.0", resume.Record{Agent: "codex", SessionID: "stale", Frontend: "0123456789abcdef0123456789abcdef"}); e != nil {
		t.Fatal(e)
	}
	check()
}

// PBI-001: Cross-agent pane reuse refuses stale Claude transcript, observed Codex
// history, and participant profile when the live pane is running Antigravity (agy).
func TestPBI001_CrossAgentPaneRefusesStaleTranscriptAndProfile(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("CODEX_HOME", "")

	// Seed a real Claude transcript on disk and bind Diting:0.0 to it.
	claudeDir := filepath.Join(home, ".claude", "projects", "-tmp-old")
	if err := os.MkdirAll(claudeDir, 0o700); err != nil {
		t.Fatal(err)
	}
	claudeLog := filepath.Join(claudeDir, "claude-old-1.jsonl")
	claudeTurn := `{"type":"user","timestamp":"2026-08-08T09:30:00Z","message":{"role":"user","content":"old claude secret"}}` + "\n" +
		`{"type":"assistant","timestamp":"2026-08-08T09:30:02Z","message":{"role":"assistant","content":[{"type":"text","text":"No response requested."}]}}` + "\n"
	if err := os.WriteFile(claudeLog, []byte(claudeTurn), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := resume.Save("Diting:0.0", resume.Record{Agent: "claude", SessionID: "claude-old-1", Cwd: "/tmp/old"}); err != nil {
		t.Fatal(err)
	}

	// Stub tmux so %42 is Diting:0.0 currently running foreground command `agy`.
	stub := filepath.Join(t.TempDir(), "tmux")
	script := `#!/bin/sh
case "$6" in
  '#{pane_id}') echo '%42' ;;
  '#{pane_current_command}') echo 'agy' ;;
  '#{pane_pid}') echo 'not-a-pid' ;;
  *) echo 'Diting:0.0' ;;
esac
`
	if err := os.WriteFile(stub, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	old := tmux.Bin
	tmux.Bin = stub
	t.Cleanup(func() { tmux.Bin = old })

	// 1. /api/transcript must refuse Claude's stale conversation on the agy pane.
	b, _, err := transcriptForPane("%42", 0)
	if !errors.Is(err, server.ErrConversationUnassociated) {
		t.Fatalf("transcriptForPane on cross-agent pane: err=%v body=%s, want ErrConversationUnassociated", err, string(b))
	}
	if string(b) != "[]" {
		t.Fatalf("cross-agent refusal must not leak turns: %s", string(b))
	}

	// 2. Observed Codex history must also refuse a non-Codex pane.
	if _, _, err := transcriptObservedForPane("%42", 0, 20); !errors.Is(err, server.ErrConversationUnassociated) {
		t.Fatalf("transcriptObservedForPane on agy pane: err=%v, want ErrConversationUnassociated", err)
	}

	// 3. /api/participant-profile must refuse Claude's stale profile on the agy pane.
	if _, err := participantProfile("%42", "", "", ""); !errors.Is(err, sessionpolicy.ErrUnverified) {
		t.Fatalf("participantProfile on cross-agent pane: err=%v, want ErrUnverified", err)
	}
}
