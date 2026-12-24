package app

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/chenchaoyi/gtmux/internal/state"
)

func TestStorageCommands(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	dir := state.StorePath("participant-profiles", "v2")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	old := filepath.Join(dir, ".profile-123")
	if err := os.WriteFile(old, []byte("private-body"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(old, now.Add(-200*time.Hour), now.Add(-200*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(old, filepath.Join(dir, ".profile-124")); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"status", "verify", "cleanup"} {
		r, e := storageAction(mode, mode == "cleanup", false, now)
		if e != nil {
			t.Fatal(e)
		}
		out, _ := json.Marshal(r)
		if bytes.Contains(out, []byte("private-body")) || bytes.Contains(out, []byte(".profile-123")) {
			t.Fatal("leaked private content")
		}
		if _, e = os.Stat(old); e != nil {
			t.Fatal(e)
		}
	}
	if cmdStorage([]string{"cleanup", "--unknown"}) != 2 || cmdStorage([]string{"expand", "--dry-run"}) != 2 {
		t.Fatal("accepted invalid options")
	}
	if r, e := storageAction("cleanup", false, false, now); e != nil || r.Scratch != 1 {
		t.Fatal(r, e)
	}
	if _, e := os.Stat(old); !os.IsNotExist(e) {
		t.Fatal("stale file remains")
	}
	if _, e := os.Lstat(filepath.Join(dir, ".profile-124")); e != nil {
		t.Fatal("removed symlink")
	}
}
