package usage

import (
	"fmt"
	"os"
	"sync"
	"testing"
)

func TestC2GC008ModelWindowAtomicLeasePreservesConcurrentHighWaterMarks(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		i := i
		wg.Add(1)
		go func() {
			defer wg.Done()
			model := fmt.Sprintf("model-%d", i)
			noteWindowEvidence("claude", model, int64(250_000+i*10_000))
			noteWindowEvidence("claude", model, int64(200_000)) // lower mark must not regress
		}()
	}
	wg.Wait()

	for i := 0; i < 8; i++ {
		want := int64(250_000 + i*10_000)
		if got := evidencedWindow("claude", fmt.Sprintf("model-%d", i)); got != want {
			t.Fatalf("model-%d high-water = %d, want %d", i, got, want)
		}
	}
	fi, err := os.Stat(windowSeenPath())
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o600 {
		t.Fatalf("model-windows.json mode = %o, want 0600", fi.Mode().Perm())
	}
}
