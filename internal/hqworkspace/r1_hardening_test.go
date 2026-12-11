package hqworkspace

import (
	"errors"
	"testing"
)

func TestR1H008_ProposalValidationAndExpiredActPersistence(t *testing.T) {
	if err := ValidateProposalInput(ProposalInput{
		Category:       "invalid-cat",
		Summary:        "s",
		WhyNow:         "w",
		ProposedAction: "a",
	}); err == nil {
		t.Fatal("ValidateProposalInput accepted invalid category")
	}
	if err := ValidateProposalInput(ProposalInput{
		Category:       ProposalCategoryNeglect,
		Summary:        "s",
		WhyNow:         "w",
		ProposedAction: "a",
		HarmTier:       "extreme",
	}); err == nil {
		t.Fatal("ValidateProposalInput accepted invalid harm tier")
	}

	store := New(t.TempDir())
	now := int64(1_800_000_000)
	created, err := store.CreateProposal(ProposalInput{
		Category:       ProposalCategoryHygiene,
		Summary:        "Prune stale branch",
		WhyNow:         "merged 10d ago",
		ProposedAction: "git branch -d feat/old",
		ExpiresAt:      now + 60,
		AdviceID:       "adv-linked-1",
	}, now)
	if err != nil {
		t.Fatalf("CreateProposal: %v", err)
	}

	// Act after expiry: must return ErrProposalExpired AND persist expired status to disk.
	updated, err := store.ActProposal(ProposalActInput{
		ID:     created.ID,
		Action: ProposalActionApprove,
	}, now+120)
	if !errors.Is(err, ErrProposalExpired) {
		t.Fatalf("ActProposal err = %v, want ErrProposalExpired", err)
	}
	if updated.Status != ProposalStatusExpired || updated.AdviceID != "adv-linked-1" {
		t.Fatalf("ActProposal returned %+v, want expired with AdviceID preserved", updated)
	}

	db, err := store.Read()
	if err != nil {
		t.Fatalf("store.Read: %v", err)
	}
	persisted, ok := db.Proposals[created.ID]
	if !ok {
		t.Fatalf("proposal %s missing from disk", created.ID)
	}
	if persisted.Status != ProposalStatusExpired {
		t.Fatalf("persisted proposal status = %q, want %q", persisted.Status, ProposalStatusExpired)
	}
}
