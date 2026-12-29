package hqnudge

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/chenchaoyi/gtmux/internal/events"
	"github.com/chenchaoyi/gtmux/internal/hqpane"
	"github.com/chenchaoyi/gtmux/internal/resume"
	"github.com/chenchaoyi/gtmux/internal/state"
	"github.com/chenchaoyi/gtmux/internal/tmux"
)

func TestHDW002LiveIdentityAcrossCommandRename(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Cleanup(hqpane.SetListerForTest(func() []string { return []string{"%17\t" + state.HQHome() + "\t/\t/"} }))
	stub := filepath.Join(home, "tmux")
	if err := os.WriteFile(stub, []byte(`#!/bin/sh
for field do :; done
case "$field" in
  '#{pid}:#{session_created}:#{pane_pid}') echo 23:1700000000:29 ;;
  '#{session_name}:#{window_index}.#{pane_index}') echo fixture:0.0 ;;
  '#{pane_current_command}') echo "$TEST_FOREGROUND" ;;
  *) exit 1 ;;
esac
`), 0700); err != nil {
		t.Fatal(err)
	}
	original := tmux.Bin
	tmux.Bin = stub
	t.Cleanup(func() { tmux.Bin = original })
	if err := resume.Save("fixture:0.0", resume.Record{Agent: "claude", SessionID: "synthetic"}); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TEST_FOREGROUND", "claude")
	want := liveWakeIdentity("%17")
	if want == "" {
		t.Fatal("expected a bound session")
	}
	t.Setenv("TEST_FOREGROUND", "2.1.237")
	if liveWakeIdentity("%17") != want {
		t.Fatal("version title lost wake identity")
	}
	t.Setenv("TEST_FOREGROUND", "zsh")
	if liveWakeIdentity("%17") != "" {
		t.Fatal("shell inherited wake identity")
	}
}

func TestHDW003DrainRetiresOnlyAfterExpiry(t *testing.T) {
	f, _ := seedStrandedLegacyUncertain(t)
	previous := prod
	prod = f.io()
	t.Cleanup(func() { prod = previous })
	prod.identity = func(string) string { return strings.Repeat("b", 32) }
	pastes, enters := f.pastes, f.enters
	f.nano += int64(legacyUncertainRetireTTL - time.Minute)
	Drain("%hq")
	if legacyUncertainCount() != 1 {
		t.Fatal("premature retirement")
	}
	f.nano += int64(2 * time.Minute)
	Drain("%hq")
	Drain("%hq")
	if legacyUncertainCount() != 0 || len(auditRecords(t, events.AuditEventWakeDropped)) != 1 {
		t.Fatal("expected one audited retirement")
	}
	if pastes != f.pastes || enters != f.enters {
		t.Fatal("cleanup attempted to send input")
	}
}
