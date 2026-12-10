package connect

import (
	"os"
	"syscall"
	"testing"
)

// CQH-002: remotes.json persists atomically with 0600 permissions via WritePrivateFile.
func TestCQH002SaveRemotesAtomicPrivateWrite(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	prevUmask := syscall.Umask(0)
	defer syscall.Umask(prevUmask)

	if _, err := SaveRemote("https://host-a.example", "tok-1", "Host A", nil); err != nil {
		t.Fatalf("SaveRemote first: %v", err)
	}
	path := remotesPath()
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatal(err)
	}
	before, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := SaveRemote("https://host-b.example", "tok-2", "Host B", nil); err != nil {
		t.Fatalf("SaveRemote second: %v", err)
	}
	after, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if after.Mode().Perm() != 0o600 {
		t.Fatalf("remotes.json mode = %o, want 0600", after.Mode().Perm())
	}
	if os.SameFile(before, after) {
		t.Fatal("remotes.json was overwritten in place instead of atomic replacement")
	}
	if tok := LoadRemoteToken("https://host-b.example"); tok != "tok-2" {
		t.Fatalf("LoadRemoteToken = %q, want tok-2", tok)
	}
}
