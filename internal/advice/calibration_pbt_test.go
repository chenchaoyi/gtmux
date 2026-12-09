package advice

import (
	"fmt"
	"testing"

	"pgregory.net/rapid"
)

func TestPBT027_AdviceCalibrationConservationMutualExclusionAndMonotonicity(t *testing.T) {
	cats := []string{"", "git-hygiene", "PR-Hygiene", "neglect", "momentum", "deploy"}
	outcomes := []string{"", Taken, Declined, Moot}

	rapid.Check(t, func(t *rapid.T) {
		n := rapid.IntRange(0, 40).Draw(t, "n")
		live := make([]Advice, n)
		for i := range live {
			live[i] = Advice{
				ID:      fmt.Sprintf("a%d", i+1),
				At:      int64(1000 + i),
				About:   rapid.SampledFrom(cats).Draw(t, fmt.Sprintf("about-%d", i)),
				Outcome: rapid.SampledFrom(outcomes).Draw(t, fmt.Sprintf("out-%d", i)),
			}
		}

		total := Count(live, 0)
		stats := StatsByAbout(live, 0)

		var sumGiven, sumTaken, sumDeclined, sumMoot, sumOpen int
		for _, st := range stats {
			// Property 1: Mutual exclusion between ShouldThrottle and EligibleForL3.
			if st.ShouldThrottle && st.EligibleForL3 {
				t.Fatalf("category %q simultaneously ShouldThrottle and EligibleForL3: %+v", st.About, st)
			}
			decided := st.Taken + st.Declined
			if decided < ThrottleMinDecided && st.ShouldThrottle {
				t.Fatalf("category %q throttled with < %d decided: %+v", st.About, ThrottleMinDecided, st)
			}
			if decided < GraduateMinDecided && st.EligibleForL3 {
				t.Fatalf("category %q graduated with < %d decided: %+v", st.About, GraduateMinDecided, st)
			}
			sumGiven += st.Given
			sumTaken += st.Taken
			sumDeclined += st.Declined
			sumMoot += st.Moot
			sumOpen += st.Open
		}
		// Property 2: Exact conservation across all outcomes.
		if sumGiven != total.Given || sumTaken != total.Taken || sumDeclined != total.Declined || sumMoot != total.Moot || sumOpen != total.Open {
			t.Fatalf("count conservation violated: sum=(%d,%d,%d,%d,%d) total=%+v", sumGiven, sumTaken, sumDeclined, sumMoot, sumOpen, total)
		}

		// Property 3: CalibrationSummary partitions throttled and eligible with zero overlap.
		throttled, eligible := CalibrationSummary(stats)
		tSet := map[string]bool{}
		for _, c := range throttled {
			tSet[c] = true
		}
		for _, c := range eligible {
			if tSet[c] {
				t.Fatalf("CalibrationSummary overlap on category %q", c)
			}
		}

		// Property 4: Monotonicity — adding a Taken outcome to a category never decreases its TakenRate
		// and never turns a non-throttled category into ShouldThrottle; adding Declined never increases TakenRate.
		targetCat := "git-hygiene"
		before := findAboutStat(stats, targetCat)
		withTaken := append(append([]Advice(nil), live...), Advice{ID: "a999", At: 9999, About: targetCat, Outcome: Taken})
		afterTaken := findAboutStat(StatsByAbout(withTaken, 0), targetCat)
		if before.HasRate && afterTaken.TakenRate < before.TakenRate-1e-12 {
			t.Fatalf("adding Taken lowered TakenRate: %.4f -> %.4f", before.TakenRate, afterTaken.TakenRate)
		}
		if !before.ShouldThrottle && before.Taken+before.Declined >= ThrottleMinDecided && afterTaken.ShouldThrottle {
			t.Fatalf("adding Taken turned non-throttled category into ShouldThrottle")
		}
		withDeclined := append(append([]Advice(nil), live...), Advice{ID: "a998", At: 9999, About: targetCat, Outcome: Declined})
		afterDeclined := findAboutStat(StatsByAbout(withDeclined, 0), targetCat)
		if before.HasRate && afterDeclined.TakenRate > before.TakenRate+1e-12 {
			t.Fatalf("adding Declined raised TakenRate: %.4f -> %.4f", before.TakenRate, afterDeclined.TakenRate)
		}
	})
}

func findAboutStat(stats []AboutStats, cat string) AboutStats {
	for _, st := range stats {
		if st.About == cat {
			return st
		}
	}
	return AboutStats{About: cat}
}
