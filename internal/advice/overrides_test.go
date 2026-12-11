package advice

import (
	"testing"
)

func TestUDC001ExpireStaleIdempotent(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	now := int64(1_800_000_000)

	staleID, err := Give("clean old cache", "disk tight", "hygiene", now-10*86400)
	if err != nil {
		t.Fatalf("give stale: %v", err)
	}
	recentID, err := Give("review open PR", "fresh", "momentum", now-2*86400)
	if err != nil {
		t.Fatalf("give recent: %v", err)
	}
	closedID, err := Give("already done", "done", "hygiene", now-20*86400)
	if err != nil {
		t.Fatalf("give closed: %v", err)
	}
	if err := Mark(closedID, Taken, "accepted", now-19*86400); err != nil {
		t.Fatalf("mark closed: %v", err)
	}

	expired, err := ExpireStale(now, DefaultAdviceTTLSec)
	if err != nil {
		t.Fatalf("ExpireStale first: %v", err)
	}
	if expired != 1 {
		t.Fatalf("expected 1 expired, got %d", expired)
	}

	expired2, err := ExpireStale(now, DefaultAdviceTTLSec)
	if err != nil {
		t.Fatalf("ExpireStale second: %v", err)
	}
	if expired2 != 0 {
		t.Fatalf("expected 0 expired on rerun, got %d", expired2)
	}

	live, err := List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	byID := map[string]Advice{}
	for _, a := range live {
		byID[a.ID] = a
	}
	if byID[staleID].Outcome != Moot {
		t.Fatalf("stale advice should be moot, got %q", byID[staleID].Outcome)
	}
	if byID[staleID].Words != "auto-expired after 7d" {
		t.Fatalf("unexpected auto-expiry note: %q", byID[staleID].Words)
	}
	if !byID[recentID].Open() {
		t.Fatalf("recent advice should remain open, got %q", byID[recentID].Outcome)
	}
	if byID[closedID].Outcome != Taken {
		t.Fatalf("already-taken advice must stay taken, got %q", byID[closedID].Outcome)
	}
}

func TestUDC002OverridesAndCalibrationSnapshot(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	now := int64(1_800_000_000)

	// Build a category ("hygiene") that auto-throttles (0/6 accepted).
	for i := 0; i < 6; i++ {
		id, err := GiveWithHarm("cleanup suggestion", "noise", "hygiene", HarmLow, now-int64(i+1)*3600)
		if err != nil {
			t.Fatalf("give hygiene %d: %v", i, err)
		}
		if err := Mark(id, Declined, "only on weekends", now-int64(i)*3600); err != nil {
			t.Fatalf("mark hygiene %d: %v", i, err)
		}
	}
	// Build a healthy category ("momentum", 6/6 accepted).
	for i := 0; i < 6; i++ {
		id, err := GiveWithHarm("push PR", "ready", "momentum", HarmMedium, now-int64(i+1)*3600)
		if err != nil {
			t.Fatalf("give momentum %d: %v", i, err)
		}
		if err := Mark(id, Taken, "", now-int64(i)*3600); err != nil {
			t.Fatalf("mark momentum %d: %v", i, err)
		}
	}

	// Override hygiene -> normal (unthrottle), momentum -> quiet (suppress).
	if _, err := SetOverride("hygiene", "normal", "keep reminding me", now); err != nil {
		t.Fatalf("set hygiene normal: %v", err)
	}
	if _, err := SetOverride("momentum", "quiet", "busy sprint", now); err != nil {
		t.Fatalf("set momentum quiet: %v", err)
	}

	snap, err := BuildCalibrationSnapshot(now, 30*86400)
	if err != nil {
		t.Fatalf("BuildCalibrationSnapshot: %v", err)
	}
	byCat := map[string]AboutStats{}
	for _, st := range snap.Categories {
		byCat[st.About] = st
	}
	for _, canon := range CanonicalProactiveCategories {
		if _, ok := byCat[canon]; !ok {
			t.Fatalf("canonical category %q missing from snapshot", canon)
		}
	}
	if byCat["hygiene"].ShouldThrottle || byCat["hygiene"].EffectiveMode != EffectiveModeNormal || byCat["hygiene"].UserOverride != OverrideNormal {
		t.Fatalf("expected hygiene forced normal, got %+v", byCat["hygiene"])
	}
	if !byCat["momentum"].ShouldThrottle || byCat["momentum"].EffectiveMode != EffectiveModeQuiet || byCat["momentum"].UserOverride != OverrideQuiet {
		t.Fatalf("expected momentum forced quiet, got %+v", byCat["momentum"])
	}
	if len(snap.RecentFeedback) == 0 {
		t.Fatalf("expected recent feedback entries for declined hygiene items")
	}

	// Reset hygiene back to auto -> restores automatic throttling.
	if _, err := SetOverride("hygiene", "auto", "", now+10); err != nil {
		t.Fatalf("reset hygiene auto: %v", err)
	}
	snap2, err := BuildCalibrationSnapshot(now+10, 30*86400)
	if err != nil {
		t.Fatalf("BuildCalibrationSnapshot after reset: %v", err)
	}
	for _, st := range snap2.Categories {
		if st.About == "hygiene" {
			if !st.ShouldThrottle || st.EffectiveMode != EffectiveModeThrottled || st.UserOverride != "" {
				t.Fatalf("expected hygiene restored to auto-throttled, got %+v", st)
			}
		}
	}
}
