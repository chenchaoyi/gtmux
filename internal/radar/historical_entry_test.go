package radar

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/chenchaoyi/gtmux/internal/tmux"
)

func TestHDW001DriverFallbackWithoutPID(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	stub := filepath.Join(home, "tmux")
	if err := os.WriteFile(stub, []byte(`#!/bin/sh
for field do :; done
case "$field" in
  '#{pane_pid}') echo unavailable ;;
  '#{pane_current_command}') echo "$TEST_FOREGROUND" ;;
  *) exit 1 ;;
esac
`), 0700); err != nil {
		t.Fatal(err)
	}
	original := tmux.Bin
	tmux.Bin = stub
	t.Cleanup(func() { tmux.Bin = original })
	for _, tc := range []struct{ command, want string }{{"claude", "claude"}, {"zsh", ""}} {
		t.Setenv("TEST_FOREGROUND", tc.command)
		if got := AgentDriverKey("%17"); got != tc.want {
			t.Fatalf("command %q: got %q, want %q", tc.command, got, tc.want)
		}
	}
}
