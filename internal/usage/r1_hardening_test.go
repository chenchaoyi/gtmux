package usage

import (
	"os"
	"testing"
)

func TestR1H005_SaveCounterUsesAtomicPrivateFileMode(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	saveCounter("claude", "sess-private-1", counter{Offset: 128, Out: 42, In: 10})
	p := counterPath("claude", "sess-private-1")
	info, err := os.Stat(p)
	if err != nil {
		t.Fatalf("stat counter file: %v", err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("counter file mode = %04o, want 0600", info.Mode().Perm())
	}
	got := loadCounter("claude", "sess-private-1")
	if got.Offset != 128 || got.Out != 42 || got.In != 10 {
		t.Fatalf("loadCounter = %+v, want Offset=128 Out=42 In=10", got)
	}
}
