package advice

import (
	"fmt"
	"math"
	"testing"

	"pgregory.net/rapid"
)

func TestPBT019_AdviceConservationAndThrottleCircuitBreaker(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		cats := []string{"reap", "deploy", "review", "rotate", ""}
		n := rapid.IntRange(0, 30).Draw(t, "n")
		list := make([]Advice, n)
		for i := 0; i < n; i++ {
			list[i] = Advice{
				ID:      fmt.Sprintf("adv-%d", i),
				About:   rapid.SampledFrom(cats).Draw(t, fmt.Sprintf("cat%d", i)),
				Outcome: rapid.SampledFrom([]string{"", Taken, Declined, Moot}).Draw(t, fmt.Sprintf("out%d", i)),
				At:      int64(1000 + i),
			}
		}
		total := Count(list, 0)
		stats := StatsByAbout(list, 0)
		sumGiven, sumTaken, sumDeclined, sumMoot, sumOpen := 0, 0, 0, 0, 0
		for _, s := range stats {
			if s.Taken+s.Declined+s.Moot+s.Open != s.Given {
				t.Fatalf("category %q counts do not sum: %+v", s.About, s)
			}
			decided := s.Taken + s.Declined
			wantRate := 0.0
			if decided > 0 {
				wantRate = float64(s.Taken) / float64(decided)
			}
			if math.Abs(s.TakenRate-wantRate) > 1e-9 {
				t.Fatalf("category %q TakenRate=%v, want %v", s.About, s.TakenRate, wantRate)
			}
			wantThrottle := decided >= ThrottleMinDecided && wantRate < ThrottleRateFloor
			if s.ShouldThrottle != wantThrottle {
				t.Fatalf("category %q ShouldThrottle=%t, want %t (decided=%d rate=%v)", s.About, s.ShouldThrottle, wantThrottle, decided, wantRate)
			}
			sumGiven += s.Given
			sumTaken += s.Taken
			sumDeclined += s.Declined
			sumMoot += s.Moot
			sumOpen += s.Open
		}
		if sumGiven != total.Given || sumTaken != total.Taken || sumDeclined != total.Declined || sumMoot != total.Moot || sumOpen != total.Open {
			t.Fatalf("StatsByAbout sums (%d,%d,%d,%d,%d) != Count (%+v)", sumGiven, sumTaken, sumDeclined, sumMoot, sumOpen, total)
		}
	})
}
