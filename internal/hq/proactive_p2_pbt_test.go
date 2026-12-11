package hq

import (
	"testing"

	"pgregory.net/rapid"
)

func TestPBT025_PresenceTotalClassificationAndActionLeaseDeterminism(t *testing.T) {
	t.Run("EstimatePresence always produces a valid state and Away is monotone in idle", func(t *testing.T) {
		rapid.Check(t, func(rt *rapid.T) {
			cfg := DefaultPresenceConfig()
			snap := PresenceSnapshot{State: PresenceAvailable, UpdatedAt: 1_700_000_000, StateSince: 1_700_000_000}
			now := int64(1_700_000_000)
			steps := rapid.IntRange(1, 25).Draw(rt, "steps")
			for i := 0; i < steps; i++ {
				now += rapid.Int64Range(1, 600).Draw(rt, "dt")
				hasHID := rapid.Bool().Draw(rt, "hasHID")
				hidIdle := rapid.Int64Range(-10, 3600).Draw(rt, "hidIdle")
				hasTmux := rapid.Bool().Draw(rt, "hasTmux")
				tmuxIdle := rapid.Int64Range(-10, 3600).Draw(rt, "tmuxIdle")
				win := rapid.SampledFrom([]string{"", "s:@1:%1", "s:@1:%2", "s:@2:%3"}).Draw(rt, "win")
				fin := rapid.Bool().Draw(rt, "fin")

				prevState := snap.State
				snap = EstimatePresence(snap, PresenceSample{
					Now:                now,
					HIDIdleSec:         hidIdle,
					HasHID:             hasHID,
					TmuxMinIdleSec:     tmuxIdle,
					HasTmux:            hasTmux,
					ActiveWindowKey:    win,
					RecentPaneFinished: fin,
				}, cfg)

				if !IsValidPresenceState(snap.State) {
					rt.Fatalf("invalid presence state: %q", snap.State)
				}
				if snap.UpdatedAt != now {
					rt.Fatalf("UpdatedAt = %d, want %d", snap.UpdatedAt, now)
				}
				// Monotonicity: when any signal exists and effective idle >= AwaySec, state MUST be Away.
				eff := int64(0)
				hasSig := hasHID || hasTmux
				ch := hidIdle
				if ch < 0 {
					ch = 0
				}
				ct := tmuxIdle
				if ct < 0 {
					ct = 0
				}
				switch {
				case hasHID && hasTmux:
					eff = ch
					if ct < eff {
						eff = ct
					}
				case hasHID:
					eff = ch
				case hasTmux:
					eff = ct
				}
				if hasSig && eff >= cfg.AwaySec && snap.State != PresenceAway {
					rt.Fatalf("effectiveIdle=%d >= AwaySec=%d yielded %s, want away", eff, cfg.AwaySec, snap.State)
				}
				if hasSig && eff < cfg.AwaySec && snap.State == PresenceAway {
					rt.Fatalf("active signal (hasSig=%t eff=%d) yielded away", hasSig, eff)
				}
				if !hasSig && prevState == PresenceAway && snap.State != PresenceAway {
					rt.Fatalf("missing signal while away failed to preserve away (got %s)", snap.State)
				}
				if !hasSig && prevState != PresenceAway && snap.State == PresenceAway {
					rt.Fatalf("missing signal from %s unexpectedly yielded away", prevState)
				}
			}
		})
	})

	t.Run("CanonicalActionLeaseKey is deterministic, case-insensitive on kind, and never contains path separators", func(t *testing.T) {
		rapid.Check(t, func(rt *rapid.T) {
			repo := "/tmp/" + rapid.StringMatching(`[a-z0-9_-]{1,12}`).Draw(rt, "repo")
			branch := rapid.StringMatching(`[a-zA-Z0-9/_-]{1,16}`).Draw(rt, "branch")
			kind := rapid.SampledFrom([]string{"reap", "REAP", "Review", "retry", "cleanup"}).Draw(rt, "kind")

			k1 := CanonicalActionLeaseKey(repo, branch, kind)
			k2 := CanonicalActionLeaseKey(repo+"/.", " "+branch+" ", kind)
			if k1 != k2 || len(k1) != len("action-")+16 {
				rt.Fatalf("key instability: %q vs %q", k1, k2)
			}
		})
	})
}
