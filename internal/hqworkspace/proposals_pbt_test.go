package hqworkspace

import (
	"testing"

	"pgregory.net/rapid"
)

func TestPBT025_ProposalStateMachineIrreversibilityAndVisibilityInvariants(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		db := Empty()
		now := int64(1_700_000_000)
		var ids []string

		steps := rapid.IntRange(1, 30).Draw(rt, "steps")
		for i := 0; i < steps; i++ {
			now += rapid.Int64Range(1, 3600).Draw(rt, "dt")
			op := rapid.IntRange(0, 2).Draw(rt, "op")
			if op == 0 || len(ids) == 0 {
				cat := rapid.SampledFrom([]string{
					ProposalCategoryNeglect, ProposalCategoryMomentum,
					ProposalCategoryHygiene, ProposalCategoryAutonomyUpgrade,
				}).Draw(rt, "cat")
				lvl := rapid.SampledFrom([]string{"L1", "L2", "L3", "L4"}).Draw(rt, "lvl")
				rev := rapid.SampledFrom([]string{ProposalReversible, ProposalIrreversible}).Draw(rt, "rev")
				ttl := rapid.Int64Range(600, 10000).Draw(rt, "ttl")
				p, err := ApplyProposalCreate(&db, ProposalInput{
					Category:       cat,
					Summary:        "Summary " + rapid.StringMatching(`[a-z]{3,8}`).Draw(rt, "sum"),
					WhyNow:         "Reason",
					ProposedAction: "Run safe check",
					AutonomyLevel:  lvl,
					Reversibility:  rev,
					ExpiresAt:      now + ttl,
				}, now)
				if err != nil {
					rt.Fatalf("ApplyProposalCreate failed: %v", err)
				}
				ids = append(ids, p.ID)
			} else {
				id := rapid.SampledFrom(ids).Draw(rt, "id")
				act := rapid.SampledFrom([]string{
					ProposalActionApprove, ProposalActionDefer,
					ProposalActionDismiss, ProposalActionAlways,
				}).Draw(rt, "act")
				deferSec := rapid.Int64Range(60, 7200).Draw(rt, "deferSec")
				before := db.Proposals[id]
				_, err := ApplyProposalAct(&db, ProposalActInput{
					ID: id, Action: act, DeferSec: deferSec,
				}, now)
				after := db.Proposals[id]
				// Universal safety invariant: irreversible or L3/L4 proposals can NEVER enter always_allowed.
				if !before.AllowsStandingAuto() && after.Status == ProposalStatusAlwaysAllowed {
					rt.Fatalf("safety breach: non-eligible proposal %+v entered always_allowed", after)
				}
				if act == ProposalActionAlways && !before.AllowsStandingAuto() && err == nil {
					rt.Fatalf("always action succeeded on non-eligible proposal %+v", before)
				}
			}

			// Visibility invariant: OpenProposals never contains terminal, expired, or active-deferred items.
			open := OpenProposals(db, now)
			for _, p := range open {
				if p.ExpiresAt > 0 && now >= p.ExpiresAt {
					rt.Fatalf("expired proposal %s leaked into OpenProposals at now=%d", p.ID, now)
				}
				if p.Status == ProposalStatusDeferred && p.DeferUntil > now {
					rt.Fatalf("still-deferred proposal %s leaked into OpenProposals (until=%d > now=%d)", p.ID, p.DeferUntil, now)
				}
				if p.Status != ProposalStatusOpen && p.Status != ProposalStatusDeferred {
					rt.Fatalf("terminal proposal %s (%s) leaked into OpenProposals", p.ID, p.Status)
				}
			}
		}
	})
}
