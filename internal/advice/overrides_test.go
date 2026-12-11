package advice

import (
	"os"
	"path/filepath"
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

func TestSCV001OverridesStateIsolationMarkIfOpenAndCorruptGuard(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	now := int64(1_800_000_000)

	// ExpireStale on a fresh HOME without advice.jsonl creates no .advice.lock file.
	expired, err := ExpireStale(now, DefaultAdviceTTLSec)
	if err != nil || expired != 0 {
		t.Fatalf("ExpireStale empty = %d, %v; want 0, nil", expired, err)
	}
	if _, err := os.Stat(Path() + ".lock"); !os.IsNotExist(err) {
		t.Fatalf("expected no lock file created when advice.jsonl does not exist, stat err=%v", err)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(Path()), ".advice.lock")); !os.IsNotExist(err) {
		t.Fatalf("expected no .advice.lock created on empty HOME, stat err=%v", err)
	}

	// ApplyOverrides clears stale EligibleForL3/ThrottleRecovered and sets HoldReason=user-override.
	base := []AboutStats{
		{
			About:             "momentum",
			Given:             6,
			Taken:             6,
			EligibleForL3:     true,
			ThrottleRecovered: true,
			HoldState:         HoldStateRecoverOmission,
			HoldReason:        "recent-omission-recovery",
		},
		{
			About:             "hygiene",
			Given:             6,
			Declined:          6,
			ShouldThrottle:    true,
			ThrottleRecovered: true,
			HoldState:         HoldStateChangeThrottle,
			HoldReason:        "windows-agree",
		},
	}
	out := ApplyOverrides(base, map[string]CategoryOverride{
		"momentum": {About: "momentum", Mode: OverrideNormal},
		"hygiene":  {About: "hygiene", Mode: OverrideQuiet},
	})
	byCat := map[string]AboutStats{}
	for _, st := range out {
		byCat[st.About] = st
	}
	if m := byCat["momentum"]; m.EligibleForL3 || m.ThrottleRecovered || m.HoldState != HoldStateHold || m.HoldReason != "user-override" || m.EffectiveMode != EffectiveModeNormal {
		t.Fatalf("unexpected normal override state: %+v", m)
	}
	if h := byCat["hygiene"]; !h.ShouldThrottle || h.EligibleForL3 || h.ThrottleRecovered || h.HoldState != HoldStateHold || h.HoldReason != "user-override" || h.EffectiveMode != EffectiveModeQuiet {
		t.Fatalf("unexpected quiet override state: %+v", h)
	}

	// CalibrationSummaryExtended excludes user-muted quiet categories from auto-Throttled.
	rep := CalibrationSummaryExtended(out)
	if len(rep.Throttled) != 0 || len(rep.Eligible) != 0 || len(rep.Recovered) != 0 {
		t.Fatalf("expected user-overridden categories excluded from auto calibration report, got %+v", rep)
	}

	// MarkIfOpen marks once and refuses to overwrite an already-decided advice.
	id, err := Give("Check branch hygiene", "stale branch", "hygiene", now-100)
	if err != nil {
		t.Fatalf("Give: %v", err)
	}
	ok, err := MarkIfOpen(id, Taken, "accepted", now-50)
	if err != nil || !ok {
		t.Fatalf("first MarkIfOpen = %v, %v; want true, nil", ok, err)
	}
	ok2, err := MarkIfOpen(id, Moot, "proposal expired", now)
	if err != nil || ok2 {
		t.Fatalf("second MarkIfOpen = %v, %v; want false, nil", ok2, err)
	}
	live, err := List()
	if err != nil || len(live) != 1 || live[0].Outcome != Taken {
		t.Fatalf("MarkIfOpen overwrote Taken outcome: %+v err=%v", live, err)
	}

	// RecordOmission normalizes mixed-case about to lowercase.
	omID, err := RecordOmission("Missed alert", "context", "Hygiene", HarmHigh, now)
	if err != nil {
		t.Fatalf("RecordOmission: %v", err)
	}
	live2, _ := List()
	foundOm := false
	for _, a := range live2 {
		if a.ID == omID {
			foundOm = true
			if a.About != "hygiene" {
				t.Fatalf("RecordOmission about = %q, want hygiene", a.About)
			}
		}
	}
	if !foundOm {
		t.Fatalf("omission %s not found in ledger", omID)
	}

	// SetOverride refuses to silently wipe a corrupt calibration-overrides.json file.
	if err := os.MkdirAll(filepath.Dir(OverridesPath()), 0o700); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(OverridesPath(), []byte("{not-json"), 0o600); err != nil {
		t.Fatalf("write corrupt overrides: %v", err)
	}
	if _, err := SetOverride("hygiene", "quiet", "test", now); err == nil {
		t.Fatalf("expected SetOverride to fail on corrupt calibration-overrides.json")
	}
}
