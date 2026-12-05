package app

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/chenchaoyi/gtmux/internal/state"
	"github.com/chenchaoyi/gtmux/internal/tmux"
)

func TestPanesUnwatchAndFocusSessionGuards(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	// CSW-003 part 1: strict %N validation blocks relative path traversal in unwatch.
	watchedDir := filepath.Dir(state.WatchedPath("%1"))
	if err := os.MkdirAll(watchedDir, 0o755); err != nil {
		t.Fatalf("mkdir watchedDir: %v", err)
	}
	sentinel := filepath.Join(filepath.Dir(watchedDir), "sentinel.txt")
	if err := os.WriteFile(sentinel, []byte("keep"), 0o644); err != nil {
		t.Fatalf("write sentinel: %v", err)
	}
	traversal := "%0./../sentinel.txt"
	if rc := paneWatch("unwatch", traversal); rc != 2 {
		t.Fatalf("paneWatch(unwatch, %q) = %d, want 2", traversal, rc)
	}
	if _, err := os.Stat(sentinel); err != nil {
		t.Fatalf("traversal target deleted sentinel file: %v", err)
	}
	if strictPaneIDRe.MatchString("%0.1") || strictPaneIDRe.MatchString("%0./../x") || !strictPaneIDRe.MatchString("%42") {
		t.Fatal("strictPaneIDRe must accept exact %<digits> only")
	}

	// Valid watched pane unwatch still removes its own marker cleanly.
	marker := state.WatchedPath("%42")
	if err := state.Touch(marker); err != nil {
		t.Fatalf("touch marker: %v", err)
	}
	if rc := paneWatch("unwatch", "%42"); rc != 0 {
		t.Fatalf("paneWatch(unwatch, %%42) = %d, want 0", rc)
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("expected watched marker to be removed, stat err = %v", err)
	}

	// CSW-003 part 2: focus rejects a nonexistent session instead of spawning a tab.
	t.Setenv("TMUX", "")
	oldBin := tmux.Bin
	fakeTmux := filepath.Join(t.TempDir(), "tmux")
	script := "#!/bin/sh\nfor arg in \"$@\"; do\n  if [ \"$arg\" = \"has-session\" ]; then exit 1; fi\ndone\nexit 0\n"
	if err := os.WriteFile(fakeTmux, []byte(script), 0o755); err != nil {
		t.Fatalf("write fake tmux: %v", err)
	}
	tmux.Bin = fakeTmux
	t.Cleanup(func() { tmux.Bin = oldBin })

	rc, attrs := focus([]string{"nonexistent-session-xyz"})
	if rc == 0 {
		t.Fatalf("focus(nonexistent) returned rc=0, attrs=%v; want non-zero", attrs)
	}
}
