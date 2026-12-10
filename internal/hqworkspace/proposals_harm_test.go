package hqworkspace

import "testing"

func TestPHP5002_ProposalsHarmTierValidationAndHarmFirstSorting(t *testing.T) {
	db := Empty()
	now := int64(1_800_000_000)

	// Invalid harm tier is rejected loudly.
	if _, err := ApplyProposalCreate(&db, ProposalInput{
		Category:       ProposalCategoryHygiene,
		Summary:        "Bad harm tier",
		WhyNow:         "test",
		ProposedAction: "noop",
		HarmTier:       "urgent",
	}, now); err == nil {
		t.Fatal("expected error for invalid harm tier")
	}

	lowNew, err := ApplyProposalCreate(&db, ProposalInput{
		ID:             "p-low-new",
		Category:       ProposalCategoryHygiene,
		Summary:        "Prune stale cache",
		WhyNow:         "Minor disk cleanup",
		ProposedAction: "clean cache",
		HarmTier:       ProposalHarmLow,
	}, now+300)
	if err != nil {
		t.Fatal(err)
	}
	medMid, err := ApplyProposalCreate(&db, ProposalInput{
		ID:             "p-med-mid",
		Category:       ProposalCategoryMomentum,
		Summary:        "Merge green PR #42",
		WhyNow:         "All checks green",
		ProposedAction: "merge pr",
		// Unset HarmTier defaults to effective medium weight (3).
	}, now+200)
	if err != nil {
		t.Fatal(err)
	}
	highOld, err := ApplyProposalCreate(&db, ProposalInput{
		ID:             "p-high-old",
		Category:       ProposalCategoryNeglect,
		Summary:        "Fix failing production migration check",
		WhyNow:         "Blocks deploy pipeline",
		ProposedAction: "inspect migration",
		HarmTier:       ProposalHarmHigh,
	}, now+100)
	if err != nil {
		t.Fatal(err)
	}
	highNew, err := ApplyProposalCreate(&db, ProposalInput{
		ID:             "p-high-new",
		Category:       ProposalCategoryNeglect,
		Summary:        "Disk free below 5 GB",
		WhyNow:         "Builds will fail soon",
		ProposedAction: "reclaim build cache",
		HarmTier:       ProposalHarmHigh,
	}, now+150)
	if err != nil {
		t.Fatal(err)
	}

	open := OpenProposals(db, now+400)
	if len(open) != 4 {
		t.Fatalf("OpenProposals len = %d, want 4", len(open))
	}
	wantOrder := []string{highNew.ID, highOld.ID, medMid.ID, lowNew.ID}
	for i, want := range wantOrder {
		if open[i].ID != want {
			t.Fatalf("OpenProposals[%d] = %s, want %s (full: %+v)", i, open[i].ID, want, open)
		}
	}
}
