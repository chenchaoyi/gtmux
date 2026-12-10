package advice

import (
	"reflect"
	"testing"
)

func TestPHP5001_AdviceHarmWeightsDualWindowHoldAndOmissionRecovery(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	now := int64(1_800_000_000)

	// Verify GiveWithHarm + RecordOmission round-trip in the append-only JSONL ledger.
	id1, err := GiveWithHarm("Merge green PR #101", "CI green 4h", "pr-watch", HarmHigh, now-3600)
	if err != nil {
		t.Fatalf("GiveWithHarm failed: %v", err)
	}
	if err := Mark(id1, Taken, "merged", now-1800); err != nil {
		t.Fatalf("Mark taken failed: %v", err)
	}
	if _, err := GiveWithHarm("Bad tier", "x", "pr-watch", "extreme", now); err == nil {
		t.Fatal("expected error on unknown harm tier")
	}
	omID, err := RecordOmission("Missed failing migration in pane %9", "user manually fixed", "pr-watch", HarmHigh, now-600)
	if err != nil {
		t.Fatalf("RecordOmission failed: %v", err)
	}
	liveDisk, err := List()
	if err != nil || len(liveDisk) != 2 {
		t.Fatalf("List() len=%d err=%v, want 2", len(liveDisk), err)
	}
	if liveDisk[0].HarmTier != HarmHigh || liveDisk[1].ID != omID || liveDisk[1].Outcome != Omission || liveDisk[1].Open() {
		t.Fatalf("unexpected folded ledger records: %+v", liveDisk)
	}
	tally := Count(liveDisk, 0)
	if tally.Given != 2 || tally.Taken != 1 || tally.Omissions != 1 || tally.Open != 0 {
		t.Fatalf("unexpected tally: %+v", tally)
	}

	// Build a multi-week ledger covering all 4 Phase 5 calibration cases.
	day := int64(86400)
	live := []Advice{
		// 1. "rebound-cat": 8 old Declined (>14d ago) + 3 recent Taken (<3d ago)
		//    Long rate = 3/11 = 27% (<30%), Short rate = 3/3 = 100% (>=45%) -> Dual-Window HOLD!
		{ID: "r1", At: now - 20*day, About: "rebound-cat", Outcome: Declined},
		{ID: "r2", At: now - 19*day, About: "rebound-cat", Outcome: Declined},
		{ID: "r3", At: now - 18*day, About: "rebound-cat", Outcome: Declined},
		{ID: "r4", At: now - 17*day, About: "rebound-cat", Outcome: Declined},
		{ID: "r5", At: now - 16*day, About: "rebound-cat", Outcome: Declined},
		{ID: "r6", At: now - 15*day, About: "rebound-cat", Outcome: Declined},
		{ID: "r7", At: now - 14*day, About: "rebound-cat", Outcome: Declined},
		{ID: "r8", At: now - 13*day, About: "rebound-cat", Outcome: Declined},
		{ID: "r9", At: now - 3*day, About: "rebound-cat", Outcome: Taken},
		{ID: "r10", At: now - 2*day, About: "rebound-cat", Outcome: Taken},
		{ID: "r11", At: now - 1*day, About: "rebound-cat", Outcome: Taken},

		// 2. "slipping-l3": 10 old Taken (>14d ago) + 3 recent Declined (<3d ago) + 1 recent Taken
		//    Wait: 11/14 = 78.6% (<85%), let's make long >=85%: 18 old Taken + 1 recent Taken + 2 recent Declined -> 19/21 = 90.5%, short = 1/3 = 33.3% (<70%) -> HOLD!
		{ID: "s1", At: now - 25*day, About: "slipping-l3", Outcome: Taken},
		{ID: "s2", At: now - 24*day, About: "slipping-l3", Outcome: Taken},
		{ID: "s3", At: now - 23*day, About: "slipping-l3", Outcome: Taken},
		{ID: "s4", At: now - 22*day, About: "slipping-l3", Outcome: Taken},
		{ID: "s5", At: now - 21*day, About: "slipping-l3", Outcome: Taken},
		{ID: "s6", At: now - 20*day, About: "slipping-l3", Outcome: Taken},
		{ID: "s7", At: now - 19*day, About: "slipping-l3", Outcome: Taken},
		{ID: "s8", At: now - 18*day, About: "slipping-l3", Outcome: Taken},
		{ID: "s9", At: now - 17*day, About: "slipping-l3", Outcome: Taken},
		{ID: "s10", At: now - 16*day, About: "slipping-l3", Outcome: Taken},
		{ID: "s11", At: now - 15*day, About: "slipping-l3", Outcome: Taken},
		{ID: "s12", At: now - 14*day, About: "slipping-l3", Outcome: Taken},
		{ID: "s13", At: now - 13*day, About: "slipping-l3", Outcome: Taken},
		{ID: "s14", At: now - 12*day, About: "slipping-l3", Outcome: Taken},
		{ID: "s15", At: now - 11*day, About: "slipping-l3", Outcome: Taken},
		{ID: "s16", At: now - 10*day, About: "slipping-l3", Outcome: Taken},
		{ID: "s17", At: now - 9*day, About: "slipping-l3", Outcome: Taken},
		{ID: "s18", At: now - 8*day, About: "slipping-l3", Outcome: Taken},
		{ID: "s19", At: now - 3*day, About: "slipping-l3", Outcome: Taken},
		{ID: "s20", At: now - 2*day, About: "slipping-l3", Outcome: Declined},
		{ID: "s21", At: now - 1*day, About: "slipping-l3", Outcome: Declined},

		// 3. "critical-risk": 1 Taken + 5 Declined (16.7% < 30%, 6 < 8 decided), all high harm -> conservative floor HOLD!
		{ID: "c1", At: now - 5*day, About: "critical-risk", HarmTier: HarmHigh, Outcome: Taken},
		{ID: "c2", At: now - 4*day, About: "critical-risk", HarmTier: HarmHigh, Outcome: Declined},
		{ID: "c3", At: now - 3*day, About: "critical-risk", HarmTier: HarmHigh, Outcome: Declined},
		{ID: "c4", At: now - 2*day, About: "critical-risk", HarmTier: HarmHigh, Outcome: Declined},
		{ID: "c5", At: now - 2*day, About: "critical-risk", HarmTier: HarmHigh, Outcome: Declined},
		{ID: "c6", At: now - 1*day, About: "critical-risk", HarmTier: HarmHigh, Outcome: Declined},

		// 4. "recovered-cat": 1 Taken + 5 Declined (would throttle) + 1 recent high-harm omission -> RECOVERED!
		{ID: "o1", At: now - 6*day, About: "recovered-cat", Outcome: Taken},
		{ID: "o2", At: now - 5*day, About: "recovered-cat", Outcome: Declined},
		{ID: "o3", At: now - 4*day, About: "recovered-cat", Outcome: Declined},
		{ID: "o4", At: now - 3*day, About: "recovered-cat", Outcome: Declined},
		{ID: "o5", At: now - 2*day, About: "recovered-cat", Outcome: Declined},
		{ID: "o6", At: now - 2*day, About: "recovered-cat", Outcome: Declined},
		{ID: "o7", At: now - 1*day, About: "recovered-cat", HarmTier: HarmHigh, Outcome: Omission},

		// 5. "l3-blocked-by-omit": 6 Taken + 0 Declined + 1 recent omission -> blocks EligibleForL3!
		{ID: "b1", At: now - 5*day, About: "l3-blocked-by-omit", Outcome: Taken},
		{ID: "b2", At: now - 4*day, About: "l3-blocked-by-omit", Outcome: Taken},
		{ID: "b3", At: now - 3*day, About: "l3-blocked-by-omit", Outcome: Taken},
		{ID: "b4", At: now - 2*day, About: "l3-blocked-by-omit", Outcome: Taken},
		{ID: "b5", At: now - 2*day, About: "l3-blocked-by-omit", Outcome: Taken},
		{ID: "b6", At: now - 1*day, About: "l3-blocked-by-omit", Outcome: Taken},
		{ID: "b7", At: now - 1*day, About: "l3-blocked-by-omit", HarmTier: HarmMedium, Outcome: Omission},
	}

	stats := StatsByAboutAt(live, now, 0)
	byCat := map[string]AboutStats{}
	for _, st := range stats {
		byCat[st.About] = st
	}

	if st := byCat["rebound-cat"]; st.ShouldThrottle || st.HoldState != HoldStateHold || st.HoldReason != "short-long-disagree" {
		t.Fatalf("rebound-cat expected dual-window hold, got %+v", st)
	}
	if st := byCat["slipping-l3"]; st.EligibleForL3 || st.HoldState != HoldStateHold || st.HoldReason != "short-long-disagree" {
		t.Fatalf("slipping-l3 expected dual-window hold blocking L3, got %+v", st)
	}
	if st := byCat["critical-risk"]; st.ShouldThrottle || st.HoldState != HoldStateHold || st.HoldReason != "high-harm-conservative-floor" {
		t.Fatalf("critical-risk expected high-harm conservative floor hold, got %+v", st)
	}
	if st := byCat["recovered-cat"]; st.ShouldThrottle || !st.ThrottleRecovered || st.HoldState != HoldStateRecoverOmission || st.HarmMissed != HarmWeightHigh {
		t.Fatalf("recovered-cat expected omission recovery, got %+v", st)
	}
	if st := byCat["l3-blocked-by-omit"]; st.EligibleForL3 || st.HoldReason != "recent-omission-guard" {
		t.Fatalf("l3-blocked-by-omit expected L3 blocked by recent omission, got %+v", st)
	}

	rep := CalibrationSummaryExtended(stats)
	if !reflect.DeepEqual(rep.Recovered, []string{"recovered-cat"}) {
		t.Fatalf("unexpected recovered list: %v", rep.Recovered)
	}
	wantHeld := []string{"critical-risk", "l3-blocked-by-omit", "rebound-cat", "slipping-l3"}
	if !reflect.DeepEqual(rep.Held, wantHeld) {
		t.Fatalf("unexpected held list: got %v want %v", rep.Held, wantHeld)
	}
}
