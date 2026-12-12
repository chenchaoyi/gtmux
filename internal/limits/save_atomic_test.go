package limits

import (
	"os"
	"testing"
)

func TestC2GC008LimitsSavePublishesAtomicallyWithPrivateMode(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	save(Report{
		At: 1_790_500_000,
		Windows: []Window{
			{Agent: "claude", Label: "claude session", PctUsed: 42},
		},
	})
	fi, err := os.Stat(cachePath())
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o600 {
		t.Fatalf("limits.json mode = %o, want 0600", fi.Mode().Perm())
	}
	got, ok := Load()
	if !ok || got.At != 1_790_500_000 || len(got.Windows) != 1 || got.Windows[0].PctUsed != 42 {
		t.Fatalf("Load after save = %+v (ok=%t)", got, ok)
	}
}
