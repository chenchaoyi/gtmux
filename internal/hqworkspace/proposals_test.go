package hqworkspace

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

func TestPHP2003_ProposalsLifecycleIrreversibleGuardAndOverviewProjection(t *testing.T) {
	store := New(t.TempDir())
	now := int64(1_700_000_000)

	revProp, err := store.CreateProposal(ProposalInput{
		Category:       ProposalCategoryHygiene,
		Project:        "gtmux",
		Summary:        "Reap merged worktree wt-1",
		WhyNow:         "Branch merged 2d ago with clean worktree",
		ProposedAction: "gtmux reap wt-1",
		AutonomyLevel:  "L2",
		Reversibility:  ProposalReversible,
		AdviceID:       "adv-1",
	}, now)
	if err != nil {
		t.Fatalf("CreateProposal reversible failed: %v", err)
	}
	irrevProp, err := store.CreateProposal(ProposalInput{
		Category:       ProposalCategoryMomentum,
		Project:        "gtmux",
		Summary:        "Publish v1.0.252 to App Store",
		WhyNow:         "Release notes ready",
		ProposedAction: "fastlane deliver",
		AutonomyLevel:  "L4",
		Reversibility:  ProposalIrreversible,
		AdviceID:       "adv-2",
	}, now+1)
	if err != nil {
		t.Fatalf("CreateProposal irreversible failed: %v", err)
	}

	// Overview exposes both active proposals.
	d, err := store.Read()
	if err != nil {
		t.Fatal(err)
	}
	ov := BuildOverview(d, now+10)
	if len(ov.Proposals) != 2 {
		t.Fatalf("Overview.Proposals len = %d, want 2", len(ov.Proposals))
	}

	// Irreversible/L4 proposal refuses standing always-allow.
	if _, err := store.ActProposal(ProposalActInput{ID: irrevProp.ID, Action: ProposalActionAlways}, now+20); !errors.Is(err, ErrProposalIrreversibleAlways) {
		t.Fatalf("always on irreversible = %v, want ErrProposalIrreversibleAlways", err)
	}

	// Defer hides proposal until defer_until elapses, then resurfaces it.
	deferred, err := store.ActProposal(ProposalActInput{ID: irrevProp.ID, Action: ProposalActionDefer, DeferSec: 3600}, now+25)
	if err != nil || deferred.Status != ProposalStatusDeferred {
		t.Fatalf("defer failed: %+v err=%v", deferred, err)
	}
	openSoon, err := store.ListProposals(false, now+100)
	if err != nil || len(openSoon) != 1 || openSoon[0].ID != revProp.ID {
		t.Fatalf("openSoon = %+v, want only revProp", openSoon)
	}
	openLater, err := store.ListProposals(false, now+3700)
	if err != nil || len(openLater) != 2 {
		t.Fatalf("openLater len = %d, want 2", len(openLater))
	}

	// Reversible L2 accepts always-allow.
	allowed, err := store.ActProposal(ProposalActInput{ID: revProp.ID, Action: ProposalActionAlways, Reason: "safe cleanup"}, now+30)
	if err != nil || allowed.Status != ProposalStatusAlwaysAllowed {
		t.Fatalf("always on reversible L2 failed: %+v err=%v", allowed, err)
	}
}

func TestUDC003OverviewDecisionsSummary(t *testing.T) {
	store := New(t.TempDir())
	now := int64(1_800_000_000)
	if _, err := store.CreateProposal(ProposalInput{
		Category:       ProposalCategoryHygiene,
		Summary:        "Clean stale build cache",
		WhyNow:         "Disk usage 92%",
		ProposedAction: "go clean -cache",
		AutonomyLevel:  "L1",
		Reversibility:  ProposalReversible,
	}, now-60); err != nil {
		t.Fatalf("create proposal: %v", err)
	}
	d, err := store.Read()
	if err != nil {
		t.Fatalf("read store: %v", err)
	}
	d.Matters["m-block"] = Matter{
		ID:        "m-block",
		Title:     "Approve production cutover",
		State:     "needs-input",
		CreatedAt: now - 300,
		UpdatedAt: now - 100,
		UserInput: &UserInput{
			ID:     "u-1",
			Kind:   "decision",
			Prompt: "Proceed with rollout?",
			At:     now - 100,
		},
	}
	ov := BuildOverview(d, now)
	if ov.Decisions.BlockingCount != 1 || ov.Decisions.SuggestionsCount != 1 || ov.Decisions.TotalCount != 2 {
		t.Fatalf("unexpected unified Decisions summary: %+v", ov.Decisions)
	}
}

func TestSCV002OverviewDecisionsBlockingCountNotCappedAtThree(t *testing.T) {
	store := New(t.TempDir())
	now := int64(1_800_000_000)
	for i := 0; i < 2; i++ {
		if _, err := store.CreateProposal(ProposalInput{
			Category:       ProposalCategoryHygiene,
			Summary:        fmt.Sprintf("Proposal %d", i+1),
			WhyNow:         "reason",
			ProposedAction: "echo ok",
			AutonomyLevel:  "L1",
			Reversibility:  ProposalReversible,
		}, now-int64(i+1)*60); err != nil {
			t.Fatalf("create proposal %d: %v", i, err)
		}
	}
	d, err := store.Read()
	if err != nil {
		t.Fatalf("read store: %v", err)
	}
	for i := 0; i < 5; i++ {
		id := fmt.Sprintf("m-block-%d", i+1)
		d.Matters[id] = Matter{
			ID:        id,
			Title:     fmt.Sprintf("Blocking decision %d", i+1),
			State:     "needs-input",
			CreatedAt: now - int64(500-i*10),
			UpdatedAt: now - int64(100-i*10),
			UserInput: &UserInput{
				ID:     fmt.Sprintf("u-%d", i+1),
				Kind:   "decision",
				Prompt: "Approve?",
				At:     now - int64(100-i*10),
			},
		}
	}
	ov := BuildOverview(d, now)
	if len(ov.HumanInput) != 3 {
		t.Fatalf("expected HumanInput preview capped at 3, got %d", len(ov.HumanInput))
	}
	if ov.Decisions.BlockingCount != 5 || ov.Decisions.SuggestionsCount != 2 || ov.Decisions.TotalCount != 7 {
		t.Fatalf("expected Decisions={5,2,7}, got %+v", ov.Decisions)
	}
}

// C2HQ-008: Proposals refuse duplicate IDs, enforce byte-length caps, record contiguous
// Changes entries, and prune old terminal/expired proposals during Store.Compact.
func TestC2HQ008_ProposalDuplicateCapsChangesAndCompaction(t *testing.T) {
	store := New(t.TempDir())
	now := int64(1_800_000_000)

	// Length caps in ValidateProposalInput.
	base := ProposalInput{
		Category:       ProposalCategoryHygiene,
		Summary:        "Clean merged branch",
		WhyNow:         "Merged 2d ago",
		ProposedAction: "git branch -d old",
	}
	oversized := []struct {
		name string
		mut  func(*ProposalInput)
	}{
		{"id", func(in *ProposalInput) { in.ID = strings.Repeat("a", MaxProposalIDBytes+1) }},
		{"project", func(in *ProposalInput) { in.Project = strings.Repeat("p", MaxProposalRefFieldBytes+1) }},
		{"summary", func(in *ProposalInput) { in.Summary = strings.Repeat("s", MaxProposalSummaryBytes+1) }},
		{"why_now", func(in *ProposalInput) { in.WhyNow = strings.Repeat("w", MaxProposalDetailBytes+1) }},
		{"proposed_action", func(in *ProposalInput) { in.ProposedAction = strings.Repeat("x", MaxProposalDetailBytes+1) }},
		{"evidence_count", func(in *ProposalInput) {
			in.EvidenceRefs = make([]string, MaxProposalEvidenceRefs+1)
			for i := range in.EvidenceRefs {
				in.EvidenceRefs[i] = fmt.Sprintf("ref:%d", i)
			}
		}},
		{"evidence_len", func(in *ProposalInput) { in.EvidenceRefs = []string{strings.Repeat("e", MaxProposalEvidenceBytes+1)} }},
	}
	for _, tc := range oversized {
		in := base
		tc.mut(&in)
		if err := ValidateProposalInput(in); err == nil {
			t.Errorf("ValidateProposalInput accepted oversized %s", tc.name)
		}
	}

	// Duplicate ID must fail with ErrConflict without overwriting existing proposal.
	first, err := store.CreateProposal(ProposalInput{
		ID:             "prop-fixed-1",
		Category:       ProposalCategoryHygiene,
		Summary:        "Original summary",
		WhyNow:         "Original why",
		ProposedAction: "echo first",
	}, now-10*86400)
	if err != nil {
		t.Fatalf("first CreateProposal: %v", err)
	}
	if _, err := store.CreateProposal(ProposalInput{
		ID:             "prop-fixed-1",
		Category:       ProposalCategoryMomentum,
		Summary:        "Overwrite attempt",
		WhyNow:         "Should fail",
		ProposedAction: "echo second",
	}, now-9*86400); !errors.Is(err, ErrConflict) {
		t.Fatalf("duplicate CreateProposal err = %v, want ErrConflict", err)
	}
	d, err := store.Read()
	if err != nil {
		t.Fatal(err)
	}
	if d.Proposals[first.ID].Summary != "Original summary" {
		t.Fatalf("duplicate CreateProposal overwrote original: %+v", d.Proposals[first.ID])
	}

	// Dismiss the old proposal (>7d ago) and add an expired old proposal, a recent
	// dismissed proposal (<24h), an active open proposal, and an active deferred proposal.
	if _, err := store.ActProposal(ProposalActInput{ID: first.ID, Action: ProposalActionDismiss, Reason: "old"}, now-9*86400); err != nil {
		t.Fatalf("dismiss old: %v", err)
	}
	if _, err := store.CreateProposal(ProposalInput{
		ID: "prop-expired-old", Category: ProposalCategoryNeglect,
		Summary: "Old expired", WhyNow: "stale", ProposedAction: "archive",
		ExpiresAt: now - 8*86400,
	}, now-15*86400); err != nil {
		t.Fatalf("create old expired: %v", err)
	}
	if _, err := store.CreateProposal(ProposalInput{
		ID: "prop-recent-dismissed", Category: ProposalCategoryHygiene,
		Summary: "Recent dismissed", WhyNow: "now", ProposedAction: "noop",
	}, now-3600); err != nil {
		t.Fatalf("create recent dismissed: %v", err)
	}
	if _, err := store.ActProposal(ProposalActInput{ID: "prop-recent-dismissed", Action: ProposalActionDismiss}, now-1800); err != nil {
		t.Fatalf("dismiss recent: %v", err)
	}
	if _, err := store.CreateProposal(ProposalInput{
		ID: "prop-active-open", Category: ProposalCategoryMomentum,
		Summary: "Active open", WhyNow: "now", ProposedAction: "go",
		ExpiresAt: now + 86400,
	}, now-12*86400); err != nil {
		t.Fatalf("create active open: %v", err)
	}
	if _, err := store.CreateProposal(ProposalInput{
		ID: "prop-active-deferred", Category: ProposalCategoryMomentum,
		Summary: "Active deferred", WhyNow: "now", ProposedAction: "later",
		ExpiresAt: now + 86400,
	}, now-12*86400); err != nil {
		t.Fatalf("create active deferred: %v", err)
	}
	if _, err := store.ActProposal(ProposalActInput{ID: "prop-active-deferred", Action: ProposalActionDefer, DeferSec: 7200}, now-10*86400); err != nil {
		t.Fatalf("defer active: %v", err)
	}

	// Verify contiguous Changes recorded for every proposal create/act.
	beforeCompact, err := store.Read()
	if err != nil {
		t.Fatal(err)
	}
	for i, ch := range beforeCompact.Changes {
		if ch.Seq != uint64(i+1) {
			t.Fatalf("Changes[%d].Seq = %d, want contiguous %d", i, ch.Seq, i+1)
		}
	}
	if uint64(len(beforeCompact.Changes)) != beforeCompact.Revision {
		t.Fatalf("len(Changes)=%d != Revision=%d", len(beforeCompact.Changes), beforeCompact.Revision)
	}

	rep, err := store.Compact(now, DefaultCompactionPolicy())
	if err != nil {
		t.Fatalf("Compact: %v", err)
	}
	if !rep.Compacted || rep.PrunedProposals != 2 {
		t.Fatalf("Compact report = %+v, want Compacted=true PrunedProposals=2", rep)
	}
	afterCompact, err := store.Read()
	if err != nil {
		t.Fatal(err)
	}
	for _, gone := range []string{"prop-fixed-1", "prop-expired-old"} {
		if _, ok := afterCompact.Proposals[gone]; ok {
			t.Errorf("old terminal/expired proposal %s should have been pruned", gone)
		}
	}
	for _, keep := range []string{"prop-recent-dismissed", "prop-active-open", "prop-active-deferred"} {
		if _, ok := afterCompact.Proposals[keep]; !ok {
			t.Errorf("active or recent proposal %s must survive compaction", keep)
		}
	}
}
