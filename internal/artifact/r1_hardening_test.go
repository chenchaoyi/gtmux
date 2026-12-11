package artifact

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestR1H005_ArtifactEntriesIgnoresDotfilesAndTempFilesAt512Limit(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	dir := directory()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}

	// Populate exactly MaxFiles (512) artifact pairs (1024 files).
	for i := 0; i < MaxFiles; i++ {
		id := fmt.Sprintf("%032x", i+1)
		if err := os.WriteFile(filepath.Join(dir, id+".data"), []byte("x"), 0o600); err != nil {
			t.Fatalf("write data %d: %v", i, err)
		}
		if err := os.WriteFile(filepath.Join(dir, id+".json"), []byte("{}"), 0o600); err != nil {
			t.Fatalf("write json %d: %v", i, err)
		}
	}

	// Add dotfiles (.DS_Store, .lock, .revocations.json) and temp files that previously
	// pushed ReadDir past MaxFiles*2+2 and self-locked the artifact store.
	for _, extra := range []string{".lock", ".revocations.json", ".DS_Store", ".private-stale", "scratch.tmp"} {
		if err := os.WriteFile(filepath.Join(dir, extra), []byte("meta"), 0o600); err != nil {
			t.Fatalf("write extra %s: %v", extra, err)
		}
	}

	rows, err := entries()
	if err != nil {
		t.Fatalf("entries() failed at MaxFiles with dotfiles/temp files: %v", err)
	}
	if len(rows) != MaxFiles*2 {
		t.Fatalf("entries() count = %d, want %d", len(rows), MaxFiles*2)
	}

	// Adding one more artifact .data file beyond MaxFiles*2 must still fail closed.
	overflow := fmt.Sprintf("%032x.data", MaxFiles+1)
	if err := os.WriteFile(filepath.Join(dir, overflow), []byte("x"), 0o600); err != nil {
		t.Fatalf("write overflow: %v", err)
	}
	if _, err := entries(); err != ErrUnavailable {
		t.Fatalf("entries() beyond MaxFiles*2 = %v, want ErrUnavailable", err)
	}
}
