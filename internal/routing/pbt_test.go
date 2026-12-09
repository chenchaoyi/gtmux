package routing

import (
	"fmt"
	"strings"
	"testing"

	"github.com/chenchaoyi/gtmux/internal/limits"
	"pgregory.net/rapid"
)

func TestPBT018_QuotaRoutingDominanceStaleImmunityAndDetailParity(t *testing.T) {
	allAgents := []string{"claude", "codex", "gemini", "kimi", "opencode"}

	t.Run("QuotaStatus is permutation-invariant, ignores stale windows, and pairs detail with worst tier", func(t *testing.T) {
		rapid.Check(t, func(t *rapid.T) {
			warnPct := rapid.IntRange(50, 95).Draw(t, "warnPct")
			n := rapid.IntRange(0, 8).Draw(t, "nWindows")
			wins := make([]limits.Window, n)
			for i := 0; i < n; i++ {
				tier := rapid.SampledFrom([]string{"", limits.TierWarn, limits.TierFull}).Draw(t, fmt.Sprintf("tier%d", i))
				pct := rapid.IntRange(0, 105).Draw(t, fmt.Sprintf("pct%d", i))
				wins[i] = limits.Window{
					Agent:   rapid.SampledFrom([]string{"claude", "codex"}).Draw(t, fmt.Sprintf("agent%d", i)),
					Label:   fmt.Sprintf("w%d", i),
					PctUsed: pct,
					Tier:    tier,
					Stale:   rapid.Bool().Draw(t, fmt.Sprintf("stale%d", i)),
				}
			}
			st1, pct1, det1 := QuotaStatus(limits.Report{Windows: wins}, "claude", warnPct)

			// Reversed permutation must produce identical result.
			rev := make([]limits.Window, len(wins))
			for i := range wins {
				rev[len(wins)-1-i] = wins[i]
			}
			st2, pct2, det2 := QuotaStatus(limits.Report{Windows: rev}, "claude", warnPct)
			if st1 != st2 || pct1 != pct2 || det1 != det2 {
				t.Fatalf("permutation broke QuotaStatus: (%q,%d,%q) != (%q,%d,%q)", st1, pct1, det1, st2, pct2, det2)
			}

			// Verify stale windows never count and worst-tier detail belongs to a matching window.
			hasFresh := false
			hasExhausted := false
			hasTight := false
			for _, w := range wins {
				if w.Stale || AgentKey(w.Agent) != "claude" {
					continue
				}
				hasFresh = true
				if w.Tier == limits.TierFull || w.PctUsed >= 100 {
					hasExhausted = true
				} else if w.Tier == limits.TierWarn || w.PctUsed >= warnPct {
					hasTight = true
				}
			}
			if !hasFresh {
				if st1 != QuotaUnknown {
					t.Fatalf("no fresh windows yet state=%q, want unknown", st1)
				}
				return
			}
			if hasExhausted {
				if st1 != QuotaExhausted {
					t.Fatalf("fresh exhausted window yet state=%q", st1)
				}
				// Detail must come from an exhausted window, never a healthy one.
				matchedExhausted := false
				for _, w := range wins {
					if !w.Stale && AgentKey(w.Agent) == "claude" && (w.Tier == limits.TierFull || w.PctUsed >= 100) {
						if det1 == fmt.Sprintf("%s %d%%", w.Label, w.PctUsed) {
							matchedExhausted = true
						}
					}
				}
				if !matchedExhausted {
					t.Fatalf("QuotaExhausted paired with non-exhausted detail %q", det1)
				}
			} else if hasTight && st1 != QuotaTight {
				t.Fatalf("fresh tight window yet state=%q", st1)
			}
		})
	})

	t.Run("Resolve enforces healthy/unknown > tight > exhausted dominance even when exhausted has lower pct", func(t *testing.T) {
		rapid.Check(t, func(t *rapid.T) {
			warnPct := 80
			installed := map[string]bool{}
			var cands []Profile
			var wins []limits.Window
			for _, ag := range allAgents {
				if rapid.Bool().Draw(t, "inst_"+ag) {
					installed[ag] = true
				}
				cands = append(cands, Profile{Agent: ag})
				kind := rapid.IntRange(0, 4).Draw(t, "quota_"+ag)
				switch kind {
				case 0: // no window (unknown)
				case 1: // healthy
					wins = append(wins, limits.Window{Agent: ag, Label: "5h", PctUsed: rapid.IntRange(0, 79).Draw(t, "hp_"+ag), Tier: ""})
				case 2: // tight
					wins = append(wins, limits.Window{Agent: ag, Label: "5h", PctUsed: rapid.IntRange(80, 99).Draw(t, "tp_"+ag), Tier: limits.TierWarn})
				case 3: // exhausted at 100%
					wins = append(wins, limits.Window{Agent: ag, Label: "5h", PctUsed: 100, Tier: limits.TierFull})
				case 4: // plan-capped exhausted at lower numeric pct (reproduces saturated-loop bug!)
					wins = append(wins, limits.Window{Agent: ag, Label: "wk", PctUsed: rapid.IntRange(10, 79).Draw(t, "ep_"+ag), Tier: limits.TierFull})
				}
			}
			if len(installed) == 0 {
				installed["claude"] = true
			}
			cfg := Config{
				QuotaWarnPct: warnPct,
				Presets: map[string]PresetConfig{
					"pbt": {Candidates: cands},
				},
			}
			env := Env{
				Config:    cfg,
				Limits:    limits.Report{Windows: wins},
				HasLimits: true,
				LookPath: func(bin string) (string, error) {
					for ag := range installed {
						if strings.Contains(bin, ag) {
							return "/usr/local/bin/" + bin, nil
						}
					}
					return "", fmt.Errorf("not found: %s", bin)
				},
			}
			res, err := Resolve(Request{Preset: "pbt"}, env)
			if err != nil {
				t.Fatalf("Resolve failed: %v", err)
			}
			chosenKey := AgentKey(res.Profile.Agent)
			if !installed[chosenKey] {
				t.Fatalf("chose uninstalled agent %q", chosenKey)
			}
			chosenState, _, _ := QuotaStatus(env.Limits, chosenKey, warnPct)
			// Check tier dominance across all installed candidates.
			rank := func(st string) int {
				switch st {
				case QuotaHealthy, QuotaUnknown:
					return 2
				case QuotaTight:
					return 1
				default:
					return 0
				}
			}
			bestPossible := 0
			for ag := range installed {
				st, _, _ := QuotaStatus(env.Limits, ag, warnPct)
				if r := rank(st); r > bestPossible {
					bestPossible = r
				}
			}
			if rank(chosenState) < bestPossible {
				t.Fatalf("tier dominance violated: chose %s (%s, rank=%d) when an installed candidate had rank=%d", chosenKey, chosenState, rank(chosenState), bestPossible)
			}
		})
	})
}
