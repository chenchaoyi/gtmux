package advice

import (
	"testing"

	"pgregory.net/rapid"
)

func TestPBT032_ExpireStaleAndCalibrationOverridesInvariants(t *testing.T) {
	t.Run("ExpireStale_idempotence_and_TTL_boundary", func(t *testing.T) {
		rapid.Check(t, func(rt *rapid.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)

			now := rapid.Int64Range(1_700_000_000, 1_900_000_000).Draw(rt, "now")
			ttl := rapid.Int64Range(60, 14*86400).Draw(rt, "ttl")
			cutoff := now - ttl
			n := rapid.IntRange(1, 20).Draw(rt, "count")

			type expectedState struct {
				id           string
				at           int64
				initialState string
				shouldExpire bool
			}
			var seeded []expectedState
			wantExpired := 0
			for i := 0; i < n; i++ {
				// Concentrate timestamps around the exact TTL boundary as well as older/newer.
				offset := rapid.SampledFrom([]int64{-ttl - 100, -ttl - 1, -ttl, -ttl + 1, -10, 0, 10}).Draw(rt, "offset")
				at := now + offset
				id, err := GiveWithHarm("advice item", "reason", rapid.SampledFrom(CanonicalProactiveCategories).Draw(rt, "about"), HarmMedium, at)
				if err != nil {
					rt.Fatalf("GiveWithHarm: %v", err)
				}
				stateChoice := rapid.SampledFrom([]string{"", Taken, Declined, Moot}).Draw(rt, "outcome")
				if stateChoice != "" {
					if err := Mark(id, stateChoice, "prior", at+1); err != nil {
						rt.Fatalf("Mark: %v", err)
					}
				}
				shouldExp := stateChoice == "" && at <= cutoff
				if shouldExp {
					wantExpired++
				}
				seeded = append(seeded, expectedState{id: id, at: at, initialState: stateChoice, shouldExpire: shouldExp})
			}

			got1, err := ExpireStale(now, ttl)
			if err != nil {
				rt.Fatalf("ExpireStale pass 1: %v", err)
			}
			if got1 != wantExpired {
				rt.Fatalf("ExpireStale pass 1 = %d, want %d (now=%d ttl=%d cutoff=%d)", got1, wantExpired, now, ttl, cutoff)
			}

			// Second immediate pass must be strictly idempotent (0 newly expired).
			got2, err := ExpireStale(now, ttl)
			if err != nil {
				rt.Fatalf("ExpireStale pass 2: %v", err)
			}
			if got2 != 0 {
				rt.Fatalf("ExpireStale pass 2 = %d, want 0 (not idempotent)", got2)
			}

			live, err := List()
			if err != nil {
				rt.Fatalf("List: %v", err)
			}
			byID := make(map[string]Advice, len(live))
			for _, a := range live {
				byID[a.ID] = a
			}
			for _, s := range seeded {
				a, ok := byID[s.id]
				if !ok {
					rt.Fatalf("missing advice %s after ExpireStale", s.id)
				}
				if s.shouldExpire {
					if a.Outcome != Moot {
						rt.Fatalf("advice %s (at=%d <= cutoff=%d) outcome=%q, want moot", s.id, s.at, cutoff, a.Outcome)
					}
				} else if a.Outcome != s.initialState {
					rt.Fatalf("advice %s (at=%d, initial=%q) mutated unexpectedly to %q", s.id, s.at, s.initialState, a.Outcome)
				}
			}
		})
	})

	t.Run("calibration_overrides_precedence_and_mutual_exclusion", func(t *testing.T) {
		rapid.Check(t, func(rt *rapid.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)

			now := int64(1_800_000_000)
			cats := []string{"neglect", "momentum", "hygiene", "autonomy_upgrade", "custom"}
			var list []Advice
			numRecs := rapid.IntRange(0, 40).Draw(rt, "numRecs")
			for i := 0; i < numRecs; i++ {
				cat := rapid.SampledFrom(cats).Draw(rt, "cat")
				harm := rapid.SampledFrom([]string{HarmLow, HarmMedium, HarmHigh}).Draw(rt, "harm")
				out := rapid.SampledFrom([]string{"", Taken, Declined, Moot, Omission}).Draw(rt, "out")
				age := rapid.Int64Range(1, 25*86400).Draw(rt, "age")
				list = append(list, Advice{
					ID:       "a",
					At:       now - age,
					About:    cat,
					HarmTier: harm,
					Outcome:  out,
					MarkAt:   now - age + 1,
				})
			}

			baseStats := StatsByAboutAt(list, now, now-30*86400)
			baseByCat := make(map[string]AboutStats, len(baseStats))
			for _, st := range baseStats {
				baseByCat[st.About] = st
			}

			// Persist random auto/normal/quiet overrides via SetOverride + LoadOverrides.
			modes := map[string]string{}
			for _, cat := range cats {
				mode := rapid.SampledFrom([]string{OverrideAuto, OverrideNormal, OverrideQuiet}).Draw(rt, "mode_"+cat)
				modes[cat] = mode
				if _, err := SetOverride(cat, mode, "pbt-"+mode, now); err != nil {
					rt.Fatalf("SetOverride(%s, %s): %v", cat, mode, err)
				}
			}
			loaded, err := LoadOverrides()
			if err != nil {
				rt.Fatalf("LoadOverrides: %v", err)
			}
			for cat, mode := range modes {
				if mode == OverrideAuto {
					if _, exists := loaded[cat]; exists {
						rt.Fatalf("auto override for %s remained persisted in calibration-overrides.json", cat)
					}
				} else {
					if ov, exists := loaded[cat]; !exists || ov.Mode != mode {
						rt.Fatalf("loaded override for %s = %+v (exists=%v), want mode=%q", cat, ov, exists, mode)
					}
				}
			}

			applied := ApplyOverrides(baseStats, loaded)
			appliedByCat := make(map[string]AboutStats, len(applied))
			for _, st := range applied {
				appliedByCat[st.About] = st
				// Strict mutual exclusion invariant across all states.
				activeFlags := 0
				if st.ShouldThrottle {
					activeFlags++
				}
				if st.EligibleForL3 {
					activeFlags++
				}
				if st.ThrottleRecovered {
					activeFlags++
				}
				if activeFlags > 1 {
					rt.Fatalf("mutual exclusion violated for %s: throttle=%v l3=%v recovered=%v",
						st.About, st.ShouldThrottle, st.EligibleForL3, st.ThrottleRecovered)
				}
			}

			for cat, mode := range modes {
				st, ok := appliedByCat[cat]
				switch mode {
				case OverrideQuiet:
					if !ok {
						rt.Fatalf("quiet override missing from applied stats for %s", cat)
					}
					if !st.ShouldThrottle || st.EligibleForL3 || st.ThrottleRecovered || st.EffectiveMode != EffectiveModeQuiet || st.UserOverride != OverrideQuiet {
						rt.Fatalf("quiet override precedence violated for %s: %+v", cat, st)
					}
				case OverrideNormal:
					if !ok {
						rt.Fatalf("normal override missing from applied stats for %s", cat)
					}
					if st.ShouldThrottle || st.EligibleForL3 || st.ThrottleRecovered || st.EffectiveMode != EffectiveModeNormal || st.UserOverride != OverrideNormal {
						rt.Fatalf("normal override precedence violated for %s: %+v", cat, st)
					}
				case OverrideAuto:
					base, hadBase := baseByCat[cat]
					if hadBase {
						if st.ShouldThrottle != base.ShouldThrottle || st.EligibleForL3 != base.EligibleForL3 || st.ThrottleRecovered != base.ThrottleRecovered {
							rt.Fatalf("auto mode altered computed SilentEvo flags for %s: got %+v vs base %+v", cat, st, base)
						}
					}
				}
			}
		})
	})
}
