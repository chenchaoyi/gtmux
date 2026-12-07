package knowledge

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestKBP2001CapturePromoteDismissConfirmAndSync(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	// Ensure HQ dir exists for LOCAL.md carry target.
	hqDir := filepath.Join(home, ".config", "gtmux", "hq")
	if err := os.MkdirAll(hqDir, 0o755); err != nil {
		t.Fatal(err)
	}

	// Seed three live entries: ordinary, hypothesis, and sensitive.
	if err := commitKnowledgeOp(knowledgeOp{
		Op: knowledgeOpAdd, ID: "pitfalls/rm-alias", Topic: "pitfalls",
		Title: "Avoid interactive rm alias", Body: "Use /bin/rm in automation scripts.",
		At: 1790000100, Kind: "pitfalls", Provenance: ProvSelf, Hits: 2, Lang: "en",
	}, "seed ordinary"); err != nil {
		t.Fatal(err)
	}
	if err := commitKnowledgeOp(knowledgeOp{
		Op: knowledgeOpAdd, ID: "workflows/check-hyp", Topic: "workflows",
		Title: "Suspected build cache quirk", Body: "Verify whether cache invalidates.",
		At: 1790000200, Kind: KindHowto, Provenance: ProvSelf, Status: StatusHypothesis, Hits: 1, Lang: "en",
	}, "seed hypothesis"); err != nil {
		t.Fatal(err)
	}
	if err := commitKnowledgeOp(knowledgeOp{
		Op: knowledgeOpAdd, ID: "accounts/api-key", Topic: "accounts",
		Title: "Private API key note", Body: "Stored on this machine only.",
		At: 1790000300, Kind: "facts", Provenance: ProvSelf, Sensitive: true, Hits: 1, Lang: "en",
	}, "seed sensitive"); err != nil {
		t.Fatal(err)
	}

	// 1. Capture queues a candidate; invalid topic is rejected.
	if _, err := KnowledgeCapture("nonexistent-topic", "some lesson"); err == nil {
		t.Fatal("expected unknown topic error")
	}
	cand, err := KnowledgeCapture("pitfalls", "Always pass --yes to non-interactive archive")
	if err != nil {
		t.Fatalf("KnowledgeCapture failed: %v", err)
	}
	if cand.Topic != "pitfalls" || !strings.HasPrefix(cand.Key, "pitfalls/") {
		t.Fatalf("unexpected candidate: %+v", cand)
	}
	pendingBefore, err := readCandidates()
	if err != nil || len(pendingBefore) != 1 {
		t.Fatalf("pending candidates before dismiss = %d (err=%v), want 1", len(pendingBefore), err)
	}

	// 2. Dismiss settles the candidate with reason.
	if err := KnowledgeDismiss(cand.Key, "already documented in AGENTS.md"); err != nil {
		t.Fatalf("KnowledgeDismiss failed: %v", err)
	}
	pendingAfter, err := readCandidates()
	if err != nil || len(pendingAfter) != 0 {
		t.Fatalf("pending candidates after dismiss = %d (err=%v), want 0", len(pendingAfter), err)
	}

	// 3. Confirm transitions hypothesis entry to confirmed live status.
	if err := KnowledgeConfirm("workflows/check-hyp"); err != nil {
		t.Fatalf("KnowledgeConfirm failed: %v", err)
	}
	hypEntry, ok := KnowledgeEntry("workflows/check-hyp")
	if !ok {
		t.Fatalf("KnowledgeEntry(hypothesis) not found")
	}
	if hypEntry.Status == StatusHypothesis {
		t.Fatalf("expected hypothesis status cleared after confirm, got %q", hypEntry.Status)
	}

	// 4. Sensitive entry refuses non-hq audience.
	if _, err := KnowledgePromote("accounts/api-key", AudienceMachine, "", "should not leave machine", false); err == nil {
		t.Fatal("expected sensitive entry to refuse machine audience")
	}

	// 5. One-step promote with carryNow=true lands into LOCAL.md.
	ref, err := KnowledgePromote("pitfalls/rm-alias", AudienceHQ, "", "Prevents silent no-op removals", true)
	if err != nil {
		t.Fatalf("KnowledgePromote(carryNow=true) failed: %v", err)
	}
	if ref == "" {
		t.Fatal("expected non-empty landed ref from carryNow=true")
	}
	promoted, ok := KnowledgeEntry("pitfalls/rm-alias")
	if !ok {
		t.Fatalf("KnowledgeEntry(pitfalls/rm-alias) not found")
	}
	if promoted.LandedAt == 0 || promoted.Audience != AudienceHQ {
		t.Fatalf("expected entry landed for hq, got landed_at=%d audience=%q", promoted.LandedAt, promoted.Audience)
	}

	// 6. Sync local machine carriers succeeds cleanly.
	if _, err := KnowledgeSync(); err != nil {
		t.Fatalf("KnowledgeSync failed: %v", err)
	}
}
