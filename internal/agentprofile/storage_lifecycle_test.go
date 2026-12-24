package agentprofile

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/chenchaoyi/gtmux/internal/state"
)

func TestStorageScratch(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	dir := state.StorePath("participant-profiles", "v2")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	for _, name := range []string{".profile-123", ".profile-124", ".profile-125", ".profile-126", ".profile-old", "session.json", "lease.lock"} {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte("data"), 0600); err != nil {
			t.Fatal(err)
		}
		if name != ".profile-124" {
			if err := os.Chtimes(path, now.Add(-200*time.Hour), now.Add(-200*time.Hour)); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := os.Link(filepath.Join(dir, ".profile-125"), filepath.Join(dir, "extra")); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(filepath.Join(dir, ".profile-126"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		t.Fatal(err)
	}
	if n, size, err := ProfileScratch(now, false); err != nil || n != 1 || size != 4 {
		t.Fatal(n, size, err)
	}
	n, size, err := ProfileScratch(now, true)
	if err != nil || n != 1 || size != 4 {
		t.Fatal(n, size, err)
	}
	if _, err = os.Stat(filepath.Join(dir, ".profile-123")); !os.IsNotExist(err) {
		t.Fatal("wrong file reclaimed")
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 7 {
		t.Fatal(entries, err)
	}
}
