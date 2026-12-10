package usage

import (
	"os"
	"testing"
	"time"
)

func TestINS003_PruneStaleCountersRemovesOnlyOldOrphans(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", home)

	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	saveCounter("claude", "recent-orphan", counter{Offset: 100, Out: 10, In: 20})
	saveCounter("claude", "old-backed", counter{Offset: 200, Out: 30, In: 40})
	saveCounter("agy", "old-orphan", counter{Offset: 300, Out: 50, In: 60})

	oldTime := now.Add(-90 * 24 * time.Hour)
	recentTime := now.Add(-5 * 24 * time.Hour)
	_ = os.Chtimes(counterPath("claude", "recent-orphan"), recentTime, recentTime)
	_ = os.Chtimes(counterPath("claude", "old-backed"), oldTime, oldTime)
	_ = os.Chtimes(counterPath("agy", "old-orphan"), oldTime, oldTime)

	removed := PruneStaleCounters(now, 60*24*time.Hour, func(agent, sid string) bool {
		return agent == "claude" && sid == "old-backed"
	})
	if removed != 1 {
		t.Fatalf("removed = %d, want 1", removed)
	}
	if _, err := os.Stat(counterPath("claude", "recent-orphan")); err != nil {
		t.Fatalf("recent orphan counter was removed: %v", err)
	}
	if _, err := os.Stat(counterPath("claude", "old-backed")); err != nil {
		t.Fatalf("old backed counter was removed: %v", err)
	}
	if _, err := os.Stat(counterPath("agy", "old-orphan")); !os.IsNotExist(err) {
		t.Fatalf("old orphan counter still exists: %v", err)
	}
}
