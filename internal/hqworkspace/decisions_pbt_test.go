package hqworkspace

import (
	"fmt"
	"testing"

	"pgregory.net/rapid"
)

func TestPBT032_OverviewDecisionsConservationUnderMatterAndProposalMutations(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		now := int64(1_800_000_000)
		db := Database{
			Matters:   map[string]Matter{},
			Proposals: map[string]Proposal{},
		}

		steps := rapid.IntRange(1, 50).Draw(rt, "steps")
		matterSeq := 0
		propSeq := 0
		var matterIDs []string
		var propIDs []string

		checkConservation := func(step int) {
			ov := BuildOverview(db, now)

			// Oracle 1: exact count of unanswered blocking matters (state == "needs-input" && UserInput != nil && AnswerID == "").
			wantBlocking := 0
			for _, m := range Matters(db) {
				if m.State == "needs-input" && m.UserInput != nil && m.UserInput.AnswerID == "" {
					wantBlocking++
				}
			}

			// Oracle 2: exact count of open active proposals at now.
			wantSuggestions := len(OpenProposals(db, now))

			if ov.Decisions.BlockingCount != wantBlocking {
				rt.Fatalf("step %d: BlockingCount=%d, want %d", step, ov.Decisions.BlockingCount, wantBlocking)
			}
			if ov.Decisions.SuggestionsCount != wantSuggestions {
				rt.Fatalf("step %d: SuggestionsCount=%d, want %d", step, ov.Decisions.SuggestionsCount, wantSuggestions)
			}
			if ov.Decisions.TotalCount != ov.Decisions.BlockingCount+ov.Decisions.SuggestionsCount {
				rt.Fatalf("step %d: TotalCount=%d != Blocking(%d)+Suggestions(%d)",
					step, ov.Decisions.TotalCount, ov.Decisions.BlockingCount, ov.Decisions.SuggestionsCount)
			}
			if len(ov.Proposals) != ov.Decisions.SuggestionsCount {
				rt.Fatalf("step %d: len(ov.Proposals)=%d != SuggestionsCount=%d",
					step, len(ov.Proposals), ov.Decisions.SuggestionsCount)
			}
			// HumanInput preview slice is bounded at 3 and never exceeds BlockingCount.
			if len(ov.HumanInput) > 3 || len(ov.HumanInput) > ov.Decisions.BlockingCount {
				rt.Fatalf("step %d: HumanInput len=%d inconsistent with BlockingCount=%d",
					step, len(ov.HumanInput), ov.Decisions.BlockingCount)
			}
		}

		for step := 0; step < steps; step++ {
			op := rapid.SampledFrom([]string{
				"create_matter",
				"ask_matter",
				"answer_matter",
				"close_matter",
				"create_proposal",
				"act_proposal",
				"advance_clock",
			}).Draw(rt, "op")

			switch op {
			case "create_matter":
				matterSeq++
				id := fmt.Sprintf("m-%d", matterSeq)
				state := rapid.SampledFrom([]string{"open", "needs-input", "closed"}).Draw(rt, "mstate")
				var ui *UserInput
				if state == "needs-input" && rapid.Bool().Draw(rt, "hasQuestion") {
					ui = &UserInput{ID: fmt.Sprintf("q-%d", matterSeq), Prompt: "need decision", At: now}
				}
				db.Matters[id] = Matter{
					ID:        id,
					Title:     "Matter " + id,
					State:     state,
					UserInput: ui,
					CreatedAt: now,
					UpdatedAt: now,
				}
				matterIDs = append(matterIDs, id)

			case "ask_matter":
				if len(matterIDs) == 0 {
					continue
				}
				id := rapid.SampledFrom(matterIDs).Draw(rt, "mid")
				m := db.Matters[id]
				m.State = "needs-input"
				m.UserInput = &UserInput{ID: fmt.Sprintf("q-%d-%d", step, now), Prompt: "approve?", At: now}
				m.UpdatedAt = now
				db.Matters[id] = m

			case "answer_matter":
				if len(matterIDs) == 0 {
					continue
				}
				id := rapid.SampledFrom(matterIDs).Draw(rt, "mid")
				m := db.Matters[id]
				if m.UserInput != nil {
					ui := *m.UserInput
					ui.AnswerID = fmt.Sprintf("ans-%d", step)
					m.UserInput = &ui
				}
				if rapid.Bool().Draw(rt, "reopenAfterAnswer") {
					m.State = "open"
				}
				m.UpdatedAt = now
				db.Matters[id] = m

			case "close_matter":
				if len(matterIDs) == 0 {
					continue
				}
				id := rapid.SampledFrom(matterIDs).Draw(rt, "mid")
				m := db.Matters[id]
				m.State = "closed"
				m.UpdatedAt = now
				db.Matters[id] = m

			case "create_proposal":
				propSeq++
				id := fmt.Sprintf("prop-%d", propSeq)
				ttl := rapid.Int64Range(60, 7200).Draw(rt, "ttl")
				p, err := ApplyProposalCreate(&db, ProposalInput{
					ID:             id,
					Category:       rapid.SampledFrom([]string{ProposalCategoryNeglect, ProposalCategoryMomentum, ProposalCategoryHygiene, ProposalCategoryAutonomyUpgrade}).Draw(rt, "cat"),
					Summary:        "Summary " + id,
					WhyNow:         "Why " + id,
					ProposedAction: "Action " + id,
					AutonomyLevel:  rapid.SampledFrom([]string{"L1", "L2", "L3", "L4"}).Draw(rt, "lvl"),
					Reversibility:  rapid.SampledFrom([]string{ProposalReversible, ProposalIrreversible}).Draw(rt, "rev"),
					HarmTier:       rapid.SampledFrom([]string{"", ProposalHarmLow, ProposalHarmMedium, ProposalHarmHigh}).Draw(rt, "harm"),
					ExpiresAt:      now + ttl,
				}, now)
				if err != nil {
					rt.Fatalf("ApplyProposalCreate: %v", err)
				}
				propIDs = append(propIDs, p.ID)

			case "act_proposal":
				if len(propIDs) == 0 {
					continue
				}
				id := rapid.SampledFrom(propIDs).Draw(rt, "pid")
				action := rapid.SampledFrom([]string{
					ProposalActionApprove,
					ProposalActionDefer,
					ProposalActionDismiss,
					ProposalActionAlways,
				}).Draw(rt, "act")
				deferSec := rapid.Int64Range(30, 1800).Draw(rt, "deferSec")
				_, _ = ApplyProposalAct(&db, ProposalActInput{
					ID:       id,
					Action:   action,
					DeferSec: deferSec,
				}, now)

			case "advance_clock":
				now += rapid.Int64Range(10, 4000).Draw(rt, "dt")
			}

			checkConservation(step)
		}
	})
}
