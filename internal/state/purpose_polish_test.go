package state

import (
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"
)

// PSP-001: InspectPrivateTree exempts verified owner-owned purpose compatibility
// symlinks (logs -> diagnostics/logs and uploads -> attachments/uploads) under
// state.Dir while still flagging altered, nested, or non-directory targets.
func TestPSP001_InspectPrivateTreeAllowsManagedPurposeSymlinksOnly(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	if err := InitializePurposeStorage(); err != nil {
		t.Fatal(err)
	}
	report := InspectPrivateTree(Dir())
	if report.Wide != 0 || report.Unverified != 0 {
		t.Fatalf("initialized purpose storage with logs/uploads symlinks flagged: %+v", report)
	}

	// Wide permissions on the target directory itself must still be caught directly.
	logsDest := filepath.Join(Dir(), "diagnostics", "logs")
	if err := os.Chmod(logsDest, 0o755); err != nil {
		t.Fatal(err)
	}
	reportWide := InspectPrivateTree(Dir())
	if reportWide.Wide != 1 || reportWide.Unverified != 0 {
		t.Fatalf("expected wide target directory to be caught with Unverified=0, got %+v", reportWide)
	}
	if err := os.Chmod(logsDest, 0o700); err != nil {
		t.Fatal(err)
	}

	// A nested symlink named "logs" inside a subdirectory must stay unverified.
	nestedDir := filepath.Join(Dir(), "nested")
	if err := MkdirAll(nestedDir, 0o700); err != nil {
		t.Fatal(err)
	}
	nestedLink := filepath.Join(nestedDir, "logs")
	if err := os.Symlink("diagnostics/logs", nestedLink); err != nil {
		t.Fatal(err)
	}
	reportNested := InspectPrivateTree(Dir())
	if reportNested.Unverified != 1 {
		t.Fatalf("expected nested logs symlink to be flagged unverified, got %+v", reportNested)
	}
	_ = os.Remove(nestedLink)
	_ = os.Remove(nestedDir)

	// Redirecting the top-level uploads symlink elsewhere must be flagged unverified.
	uploadsLink := filepath.Join(Dir(), "uploads")
	if err := os.Remove(uploadsLink); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/tmp", uploadsLink); err != nil {
		t.Fatal(err)
	}
	reportBad := InspectPrivateTree(Dir())
	if reportBad.Unverified != 1 {
		t.Fatalf("expected redirected uploads symlink to be flagged unverified, got %+v", reportBad)
	}

	// Replacing diagnostics/logs with a regular file must cause logs symlink to fail verification.
	if err := os.Remove(uploadsLink); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("attachments/uploads", uploadsLink); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(logsDest); err != nil {
		t.Fatal(err)
	}
	if err := WritePrivateFile(logsDest, []byte("not-a-dir")); err != nil {
		t.Fatal(err)
	}
	reportNonDir := InspectPrivateTree(Dir())
	if reportNonDir.Unverified != 1 {
		t.Fatalf("expected non-directory logs target to be flagged unverified, got %+v", reportNonDir)
	}
}

// PSP-002: Forward purpose migration removes an empty unheld sibling
// lease-wake-proof-archive.lock so the empty layout-v3 directory tree is pruned
// cleanly, while preserving non-empty files or actively held locks fail-closed.
func TestPSP002_PurposePruneRemovesEmptyUnheldWakeArchiveLockOnly(t *testing.T) {
	stopped := func() error { return nil }

	t.Run("removes empty unheld sibling lock and prunes layout-v3", func(t *testing.T) {
		t.Setenv("HOME", t.TempDir())
		if err := WritePrivateFile(filepath.Join(Dir(), "hqwake", "accepted-archive.jsonl"), []byte("{}\n")); err != nil {
			t.Fatal(err)
		}
		if err := ChangeStorageLayout(true, stopped); err != nil {
			t.Fatal(err)
		}
		if err := ChangeWorkflowLayout(true, stopped); err != nil {
			t.Fatal(err)
		}
		lockPath := filepath.Join(Dir(), "layout-v3", "hq", "wake", "delivery-verification", "lease-wake-proof-archive.lock")
		if err := WritePrivateFile(lockPath, nil); err != nil {
			t.Fatal(err)
		}
		if err := ChangePurposeLayout(true, stopped); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Lstat(filepath.Join(Dir(), "layout-v3")); !os.IsNotExist(err) {
			t.Fatalf("expected layout-v3 to be fully pruned, got err=%v", err)
		}
	})

	t.Run("preserves non-empty file at sibling lock path", func(t *testing.T) {
		t.Setenv("HOME", t.TempDir())
		if err := WritePrivateFile(filepath.Join(Dir(), "hqwake", "accepted-archive.jsonl"), []byte("{}\n")); err != nil {
			t.Fatal(err)
		}
		if err := ChangeStorageLayout(true, stopped); err != nil {
			t.Fatal(err)
		}
		if err := ChangeWorkflowLayout(true, stopped); err != nil {
			t.Fatal(err)
		}
		lockPath := filepath.Join(Dir(), "layout-v3", "hq", "wake", "delivery-verification", "lease-wake-proof-archive.lock")
		if err := WritePrivateFile(lockPath, []byte("keep-me")); err != nil {
			t.Fatal(err)
		}
		if err := ChangePurposeLayout(true, stopped); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(lockPath)
		if err != nil || string(data) != "keep-me" {
			t.Fatalf("non-empty file must be preserved, got %q err=%v", string(data), err)
		}
	})

	t.Run("preserves actively flocked sibling lock", func(t *testing.T) {
		t.Setenv("HOME", t.TempDir())
		if err := WritePrivateFile(filepath.Join(Dir(), "hqwake", "accepted-archive.jsonl"), []byte("{}\n")); err != nil {
			t.Fatal(err)
		}
		if err := ChangeStorageLayout(true, stopped); err != nil {
			t.Fatal(err)
		}
		if err := ChangeWorkflowLayout(true, stopped); err != nil {
			t.Fatal(err)
		}
		lockPath := filepath.Join(Dir(), "layout-v3", "hq", "wake", "delivery-verification", "lease-wake-proof-archive.lock")
		if err := WritePrivateFile(lockPath, nil); err != nil {
			t.Fatal(err)
		}
		fd, err := unix.Open(lockPath, unix.O_RDWR|unix.O_CLOEXEC, 0)
		if err != nil {
			t.Fatal(err)
		}
		if err := unix.Flock(fd, unix.LOCK_EX|unix.LOCK_NB); err != nil {
			_ = unix.Close(fd)
			t.Fatal(err)
		}
		t.Cleanup(func() {
			_ = unix.Flock(fd, unix.LOCK_UN)
			_ = unix.Close(fd)
		})
		if err := ChangePurposeLayout(true, stopped); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Lstat(lockPath); err != nil {
			t.Fatalf("actively held sibling lock must be preserved, got err=%v", err)
		}
	})
}
