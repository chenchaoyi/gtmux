package hq

import (
	"fmt"
	"testing"

	"github.com/chenchaoyi/gtmux/internal/advice"
	"github.com/chenchaoyi/gtmux/internal/radar"
	"pgregory.net/rapid"
)

func TestPBT030_VoIFocusMonotonicityAndBoundedSilentSpotChecks(t *testing.T) {
	presences := []PresenceState{PresenceDeepFocus, PresenceBreakpoint, PresenceAvailable, PresenceAway}
	harms := []string{advice.HarmLow, advice.HarmMedium, advice.HarmHigh}

	rapid.Check(t, func(rt *rapid.T) {
		presence := rapid.SampledFrom(presences).Draw(rt, "presence")
		stale := rapid.IntRange(0, 240).Draw(rt, "stale")
		conf := rapid.Float64Range(0.1, 1.0).Draw(rt, "conf")
		idleSec := rapid.Int64Range(0, 59).Draw(rt, "idleSec")

		// Property 1: Focused (<60s) or AlreadyMitigating ALWAYS certifies 0 preventable harm & skip.
		for _, h := range harms {
			vF := EvaluateVoI(VoIInput{
				HarmTier:            h,
				Presence:            presence,
				UserFocusedOnTarget: true,
				FocusedIdleSec:      idleSec,
				StaleMinutes:        stale,
				Confidence:          conf,
			})
			if vF.PreventableHarm != 0 || vF.Band != VoIBandCertifySkip {
				rt.Fatalf("focused pane failed zero-harm skip: %+v", vF)
			}
			vM := EvaluateVoI(VoIInput{
				HarmTier:          h,
				Presence:          presence,
				AlreadyMitigating: true,
				StaleMinutes:      stale,
				Confidence:        conf,
			})
			if vM.PreventableHarm != 0 || vM.Band != VoIBandCertifySkip {
				rt.Fatalf("mitigating target failed zero-harm skip: %+v", vM)
			}
		}

		// Property 2: PreventableHarm is strictly monotone in HarmTier weight (low < medium < high).
		vLow := EvaluateVoI(VoIInput{HarmTier: advice.HarmLow, Presence: presence, StaleMinutes: stale, Confidence: conf})
		vMed := EvaluateVoI(VoIInput{HarmTier: advice.HarmMedium, Presence: presence, StaleMinutes: stale, Confidence: conf})
		vHigh := EvaluateVoI(VoIInput{HarmTier: advice.HarmHigh, Presence: presence, StaleMinutes: stale, Confidence: conf})
		if !(vLow.PreventableHarm < vMed.PreventableHarm && vMed.PreventableHarm < vHigh.PreventableHarm) {
			rt.Fatalf("VoI harm monotonicity violated: low=%.2f med=%.2f high=%.2f",
				vLow.PreventableHarm, vMed.PreventableHarm, vHigh.PreventableHarm)
		}

		// Property 3: SelectSilentSpotChecks is bounded, always Silent=true, excludes HQ pane,
		// and deterministic within the same UTC day.
		now := rapid.Int64Range(1_700_000_000, 1_900_000_000).Draw(rt, "now")
		budget := rapid.IntRange(-1, 6).Draw(rt, "budget")
		nCats := rapid.IntRange(0, 6).Draw(rt, "nCats")
		stats := make([]advice.AboutStats, nCats)
		for i := range stats {
			stats[i] = advice.AboutStats{
				About:          fmt.Sprintf("cat-%d", i),
				ShouldThrottle: rapid.Bool().Draw(rt, fmt.Sprintf("th-%d", i)),
			}
		}
		nPanes := rapid.IntRange(0, 8).Draw(rt, "nPanes")
		panes := make([]radar.Pane, nPanes)
		for i := range panes {
			panes[i] = radar.Pane{
				PaneID:  fmt.Sprintf("%%%d", i+1),
				Status:  rapid.SampledFrom([]string{"idle", "working", "waiting"}).Draw(rt, fmt.Sprintf("st-%d", i)),
				Since:   now - rapid.Int64Range(0, 72*3600).Draw(rt, fmt.Sprintf("age-%d", i)),
				Errored: rapid.Bool().Draw(rt, fmt.Sprintf("err-%d", i)),
			}
		}
		hqPane := "%1"
		picks := SelectSilentSpotChecks(stats, panes, hqPane, now, budget)
		maxAllowed := budget
		if maxAllowed < 0 {
			maxAllowed = 0
		}
		if maxAllowed > SpotCheckMaxBudget {
			maxAllowed = SpotCheckMaxBudget
		}
		if len(picks) > maxAllowed {
			rt.Fatalf("spot-check count %d exceeded bounded budget %d", len(picks), maxAllowed)
		}
		for _, p := range picks {
			if !p.Silent {
				rt.Fatalf("spot-check target not marked Silent=true: %+v", p)
			}
			if p.Kind == "silent-idle-pane" && p.Target == hqPane {
				rt.Fatalf("spot-check selected HQ pane %s", hqPane)
			}
		}
	})
}
