package dispatch

import (
	"os"
	"path/filepath"
	"testing"
)

func TestC2GC008RecordSendPublishesAtomicallyWithPrivateMode(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	RecordSend("%42", "abc123", 1_790_500_123)
	p := filepath.Join(sendsDir(), sanitizePane("%42")+".json")
	fi, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o600 {
		t.Fatalf("sends record mode = %o, want 0600", fi.Mode().Perm())
	}
	hash, ts := RecentSend("%42")
	if hash != "abc123" || ts != 1_790_500_123 {
		t.Fatalf("RecentSend = (%q, %d), want (abc123, 1790500123)", hash, ts)
	}
}
