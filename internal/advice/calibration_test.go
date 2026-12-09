package advice

import (
	"reflect"
	"testing"
)

func TestPHP4002_CategoryCalibrationThrottleAndL3Graduation(t *testing.T) {
	live := []Advice{
		// "pr-hygiene": 5 taken, 0 declined -> 100% -> EligibleForL3
		{ID: "a1", At: 100, About: "PR-Hygiene", Outcome: Taken},
		{ID: "a2", At: 101, About: "pr-hygiene", Outcome: Taken},
		{ID: "a3", At: 102, About: "pr-hygiene", Outcome: Taken},
		{ID: "a4", At: 103, About: "pr-hygiene", Outcome: Taken},
		{ID: "a5", At: 104, About: "pr-hygiene", Outcome: Taken},
		// "noisy-ping": 1 taken, 4 declined -> 20% -> ShouldThrottle
		{ID: "a6", At: 105, About: "noisy-ping", Outcome: Taken},
		{ID: "a7", At: 106, About: "noisy-ping", Outcome: Declined},
		{ID: "a8", At: 107, About: "noisy-ping", Outcome: Declined},
		{ID: "a9", At: 108, About: "noisy-ping", Outcome: Declined},
		{ID: "a10", At: 109, About: "noisy-ping", Outcome: Declined},
		// "small-sample": 4 taken -> below GraduateMinDecided (5) -> neither
		{ID: "a11", At: 110, About: "small-sample", Outcome: Taken},
		{ID: "a12", At: 111, About: "small-sample", Outcome: Taken},
		{ID: "a13", At: 112, About: "small-sample", Outcome: Taken},
		{ID: "a14", At: 113, About: "small-sample", Outcome: Taken},
		{ID: "a15", At: 114, About: "small-sample", Outcome: Moot},
		// "borderline-grad": 6 taken, 1 declined -> 85.7% -> EligibleForL3
		{ID: "a16", At: 115, About: "borderline-grad", Outcome: Taken},
		{ID: "a17", At: 116, About: "borderline-grad", Outcome: Taken},
		{ID: "a18", At: 117, About: "borderline-grad", Outcome: Taken},
		{ID: "a19", At: 118, About: "borderline-grad", Outcome: Taken},
		{ID: "a20", At: 119, About: "borderline-grad", Outcome: Taken},
		{ID: "a21", At: 120, About: "borderline-grad", Outcome: Taken},
		{ID: "a22", At: 121, About: "borderline-grad", Outcome: Declined},
	}

	stats := StatsByAbout(live, 0)
	byCat := map[string]AboutStats{}
	for _, st := range stats {
		byCat[st.About] = st
		if st.ShouldThrottle && st.EligibleForL3 {
			t.Fatalf("category %q cannot be both ShouldThrottle and EligibleForL3", st.About)
		}
	}
	if !byCat["noisy-ping"].ShouldThrottle || byCat["noisy-ping"].EligibleForL3 {
		t.Fatalf("noisy-ping expected ShouldThrottle=true, EligibleForL3=false: %+v", byCat["noisy-ping"])
	}
	if !byCat["pr-hygiene"].EligibleForL3 || byCat["pr-hygiene"].ShouldThrottle {
		t.Fatalf("pr-hygiene expected EligibleForL3=true, ShouldThrottle=false: %+v", byCat["pr-hygiene"])
	}
	if !byCat["borderline-grad"].EligibleForL3 {
		t.Fatalf("borderline-grad (6/7 = 85.7%%) expected EligibleForL3=true: %+v", byCat["borderline-grad"])
	}
	if byCat["small-sample"].EligibleForL3 || byCat["small-sample"].ShouldThrottle {
		t.Fatalf("small-sample (<5 decided) expected neither flag: %+v", byCat["small-sample"])
	}
	if stats[0].About != "noisy-ping" {
		t.Fatalf("expected ShouldThrottle category sorted first, got %q", stats[0].About)
	}

	throttled, eligible := CalibrationSummary(stats)
	if !reflect.DeepEqual(throttled, []string{"noisy-ping"}) {
		t.Fatalf("unexpected throttled list: %v", throttled)
	}
	if !reflect.DeepEqual(eligible, []string{"borderline-grad", "pr-hygiene"}) {
		t.Fatalf("unexpected eligible list: %v", eligible)
	}
}
