package hqpane

import (
	"os"
	"testing"
	"time"
)

func TestPerfGuardHQPaneThrottlesSeenStampAndSharesCacheScope(t *testing.T) {
	dir := hqHome(t)
	origNow := seenStampNow
	origLister := lister
	origStamper := stamper
	t.Cleanup(func() {
		seenStampNow = origNow
		lister = origLister
		stamper = origStamper
		seenStampMu.Lock()
		lastSeenPath = ""
		lastSeenPane = ""
		lastSeenAt = time.Time{}
		lastSeenModNs = 0
		seenStampMu.Unlock()
	})

	now := time.Unix(1_700_000_000, 0)
	seenStampNow = func() time.Time { return now }
	stamper = func(string) {}

	listCalls := 0
	lister = func() []string {
		listCalls++
		return []string{pane("%7", dir, dir, dir)}
	}

	beforeWrites := perfSeenStampWrite.Load()
	for i := 0; i < 6; i++ {
		if got := Find(); got != "%7" {
			t.Fatalf("Find = %q, want %%7", got)
		}
		now = now.Add(4 * time.Second)
	}
	if got := perfSeenStampWrite.Load() - beforeWrites; got != 1 {
		t.Fatalf("seen-stamp writes inside 30s window = %d, want 1", got)
	}

	// Removing or modifying the file forces an immediate rewrite.
	if err := os.Remove(seenStampPath()); err != nil {
		t.Fatal(err)
	}
	if got := Find(); got != "%7" {
		t.Fatalf("Find after remove = %q, want %%7", got)
	}
	if got := perfSeenStampWrite.Load() - beforeWrites; got != 2 {
		t.Fatalf("seen-stamp writes after removal = %d, want 2", got)
	}

	// Advancing past 30s triggers the next throttled refresh.
	now = now.Add(seenStampInterval + time.Second)
	if got := Find(); got != "%7" {
		t.Fatalf("Find after interval = %q, want %%7", got)
	}
	if got := perfSeenStampWrite.Load() - beforeWrites; got != 3 {
		t.Fatalf("seen-stamp writes after interval = %d, want 3", got)
	}

	// CacheScope deduplicates repeated Find() calls within one SlowTickEval.
	listCalls = 0
	end := CacheScope()
	for i := 0; i < 8; i++ {
		if got := Find(); got != "%7" {
			t.Fatalf("scoped Find = %q, want %%7", got)
		}
	}
	end()
	if listCalls != 1 {
		t.Fatalf("lister called %d times inside CacheScope, want 1", listCalls)
	}

	// Outside CacheScope, Find() queries lister fresh again.
	_ = Find()
	if listCalls != 2 {
		t.Fatalf("lister calls after exiting CacheScope = %d, want 2", listCalls)
	}
}
