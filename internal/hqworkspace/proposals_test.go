package hqworkspace

import (
	"errors"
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
