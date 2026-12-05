package radar

import (
	"testing"

	"github.com/chenchaoyi/gtmux/internal/resource"
)

func TestMDX002_ResourceHistoryRingBoundedAndThrottled(t *testing.T) {
	var ring resourceHistoryRing

	// Initial sample recorded.
	m1 := resource.Machine{MemFreePct: 40, DiskUsePct: 80, LoadRatio: 0.754}
	got := ring.record(1000, m1)
	if len(got) != 1 || got[0].At != 1000 || got[0].LoadRatio != 0.75 {
		t.Fatalf("unexpected first sample: %+v", got)
	}

	// Mutating returned slice must not corrupt ring state.
	got[0].MemFreePct = 99
	got2 := ring.record(1005, m1) // <10s and unchanged -> throttled
	if len(got2) != 1 || got2[0].MemFreePct != 40 {
		t.Fatalf("expected throttled sample and defensive copy, got: %+v", got2)
	}

	// Changed reading within 10s IS recorded so sudden spikes show immediately.
	m2 := resource.Machine{MemFreePct: 35, DiskUsePct: 80, LoadRatio: 0.90}
	got3 := ring.record(1006, m2)
	if len(got3) != 2 || got3[1].MemFreePct != 35 {
		t.Fatalf("expected changed reading to record immediately, got: %+v", got3)
	}

	// Exceeding maxResourceHistoryPoints keeps only the newest 24 chronological entries.
	for i := 0; i < 35; i++ {
		ts := int64(2000 + i*20)
		m := resource.Machine{MemFreePct: 30 + (i % 10), DiskUsePct: 81, LoadRatio: 0.5 + float64(i)*0.01}
		got = ring.record(ts, m)
	}
	if len(got) != maxResourceHistoryPoints {
		t.Fatalf("ring len = %d, want cap %d", len(got), maxResourceHistoryPoints)
	}
	for i := 1; i < len(got); i++ {
		if got[i].At <= got[i-1].At {
			t.Fatalf("samples not strictly chronological at %d: %+v", i, got)
		}
	}
	if got[len(got)-1].At != 2000+34*20 {
		t.Fatalf("newest sample lost: last.At=%d", got[len(got)-1].At)
	}
}
