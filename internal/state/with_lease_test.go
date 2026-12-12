package state

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestC2GC008WithLeaseSerializesContendedCallers(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	held, err := TryLease("c2gc008-test")
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		time.Sleep(30 * time.Millisecond)
		_ = held.Close()
	}()

	var active atomic.Int32
	var maxActive atomic.Int32
	var runs atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			err := WithLease("c2gc008-test", func() error {
				cur := active.Add(1)
				for {
					prev := maxActive.Load()
					if cur <= prev || maxActive.CompareAndSwap(prev, cur) {
						break
					}
				}
				time.Sleep(10 * time.Millisecond)
				runs.Add(1)
				active.Add(-1)
				return nil
			})
			if err != nil {
				t.Errorf("WithLease failed: %v", err)
			}
		}()
	}
	wg.Wait()
	if runs.Load() != 4 {
		t.Fatalf("expected 4 runs, got %d", runs.Load())
	}
	if maxActive.Load() != 1 {
		t.Fatalf("WithLease allowed concurrent execution: maxActive=%d", maxActive.Load())
	}
}
