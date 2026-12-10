package advice

import (
	"fmt"
	"testing"

	"pgregory.net/rapid"
)

func TestPBT030_AdviceOmissionRecoveryDualWindowAndHarmConservation(t *testing.T) {
	cats := []string{"", "git-hygiene", "pr-watch", "neglect", "release"}
	outcomes := []string{"", Taken, Declined, Moot, Omission}
	harms := []string{"", HarmLow, HarmMedium, HarmHigh}
	now := int64(1_800_000_000)

	rapid.Check(t, func(rt *rapid.T) {
		n := rapid.IntRange(0, 50).Draw(rt, "n")
		live := make([]Advice, n)
		for i := range live {
			ageDays := rapid.Int64Range(0, 28).Draw(rt, fmt.Sprintf("age-%d", i))
			live[i] = Advice{
				ID:       fmt.Sprintf("a%d", i+1),
				At:       now - ageDays*86400,
				About:    rapid.SampledFrom(cats).Draw(rt, fmt.Sprintf("cat-%d", i)),
				HarmTier: rapid.SampledFrom(harms).Draw(rt, fmt.Sprintf("harm-%d", i)),
				Outcome:  rapid.SampledFrom(outcomes).Draw(rt, fmt.Sprintf("out-%d", i)),
			}
		}

		total := Count(live, 0)
		stats := StatsByAboutAt(live, now, 0)

		var sumGiven, sumTaken, sumDeclined, sumMoot, sumOpen, sumOmissions int
		for _, st := range stats {
			// Property 1: Mutual exclusion across ShouldThrottle, EligibleForL3, and ThrottleRecovered.
			if st.ShouldThrottle && st.EligibleForL3 {
				rt.Fatalf("mutual exclusion violated (throttle & L3): %+v", st)
			}
			if st.ShouldThrottle && st.ThrottleRecovered {
				rt.Fatalf("mutual exclusion violated (throttle & recovered): %+v", st)
			}
			if st.HighHarmOmissions > 0 && st.EligibleForL3 {
				rt.Fatalf("high-harm omission failed to block EligibleForL3: %+v", st)
			}
			sumGiven += st.Given
			sumTaken += st.Taken
			sumDeclined += st.Declined
			sumMoot += st.Moot
			sumOpen += st.Open
			sumOmissions += st.Omissions
		}

		// Property 2: Exact outcome conservation including omissions.
		if sumGiven != total.Given || sumTaken != total.Taken || sumDeclined != total.Declined ||
			sumMoot != total.Moot || sumOpen != total.Open || sumOmissions != total.Omissions {
			rt.Fatalf("conservation violated: sums=(%d,%d,%d,%d,%d,%d) total=%+v",
				sumGiven, sumTaken, sumDeclined, sumMoot, sumOpen, sumOmissions, total)
		}

		// Property 3: Adding a recent high-harm omission ALWAYS clears ShouldThrottle and blocks EligibleForL3.
		target := "pr-watch"
		withOmit := append(append([]Advice(nil), live...), Advice{
			ID:       "omit-recent",
			At:       now - 60,
			About:    target,
			HarmTier: HarmHigh,
			Outcome:  Omission,
		})
		after := findAboutStat(StatsByAboutAt(withOmit, now, 0), target)
		if after.ShouldThrottle {
			rt.Fatalf("recent high-harm omission failed to clear ShouldThrottle: %+v", after)
		}
		if after.EligibleForL3 {
			rt.Fatalf("recent high-harm omission failed to block EligibleForL3: %+v", after)
		}
	})
}
