package coldstore

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestStorageMonth(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)
	old, current := filepath.Join(dir, "2026-11.jsonl"), filepath.Join(dir, "2026-12.jsonl")
	data := bytes.Repeat([]byte("{\"seq\":3}\n"), 5)
	for _, path := range []string{old, current} {
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	for i := range 2 {
		r, err := Run(dir, "compact", now)
		if err != nil || r.Changed != 1-i || r.Duplicates != 8 {
			t.Fatal(r, err)
		}
	}
	if b, err := os.ReadFile(current); err != nil || !bytes.Equal(data, b) {
		t.Fatal("open month changed")
	}
	// A real late arrival can have identical content and must not disappear.
	if err := os.WriteFile(old, data, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Run(dir, "expand", now); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(old); err != nil || !bytes.Equal(b, bytes.Repeat(data, 2)) {
		t.Fatal("late data changed")
	}
	if err := os.WriteFile(old, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Run(dir, "compact", now); err == nil {
		t.Fatal("torn tail accepted")
	}
	if err := os.Remove(old); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(current, old); err != nil {
		t.Fatal(err)
	}
	if _, err := Run(dir, "verify", now); err == nil {
		t.Fatal("followed link")
	}
}
