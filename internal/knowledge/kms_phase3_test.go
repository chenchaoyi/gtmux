package knowledge

import (
	"errors"
	"os"
	"strings"
	"testing"
)

func TestKBP3001CASReviseSensitiveEncryptionAndHistory(t *testing.T) {
	home := t.TempDir()
	t.Setenv("GTMUX_HQ_HOME", home)
	t.Setenv("HOME", home)
	t.Setenv("GTMUX_VAULT_BACKEND", "keyfile")

	// Seed a normal entry, a promoted rule entry, and an encrypted sensitive entry.
	normal := knowledgeOp{
		V: knowledgeSchemaV, Op: knowledgeOpAdd,
		ID: "pitfalls/cas-demo", Topic: "pitfalls", Kind: KindPitfalls,
		Title: "Original title", Body: "Original body.", At: 1000,
	}
	if err := commitKnowledgeOp(normal, "add normal"); err != nil {
		t.Fatalf("seed normal: %v", err)
	}
	promoted := knowledgeOp{
		V: knowledgeSchemaV, Op: knowledgeOpAdd,
		ID: "workflows/release-rule", Topic: "workflows", Kind: KindHowto,
		Title: "Release checklist", Body: "Run tests before tag.", At: 1001,
		PromotedAt: 1002, Audience: AudienceHQ, PromoteWhy: "always enforce",
	}
	if err := commitKnowledgeOp(promoted, "add promoted"); err != nil {
		t.Fatalf("seed promoted: %v", err)
	}

	// Initialize vault keyfile and add a sensitive entry.
	if _, _, err := InitVault(); err != nil {
		t.Fatalf("init vault: %v", err)
	}
	sens := knowledgeOp{
		V: knowledgeSchemaV, Op: knowledgeOpAdd,
		ID: "accounts/vault-note", Topic: "accounts", Kind: KindFacts,
		Title: "Secret note", Body: "TOP-SECRET-V1", Sensitive: true, Confirmed: "user confirmed", At: 1003,
	}
	if err := encryptSensitiveOp(&sens); err != nil {
		t.Fatalf("encrypt sensitive: %v", err)
	}
	if err := commitKnowledgeOp(sens, "add sensitive"); err != nil {
		t.Fatalf("seed sensitive: %v", err)
	}

	// 1. Valid CAS revise on normal entry succeeds.
	cur, ok := KnowledgeEntryWithReveal("pitfalls/cas-demo", false)
	if !ok || cur.Revision == "" {
		t.Fatalf("expected live normal entry with revision")
	}
	res, err := KnowledgeRevise(KnowledgeReviseRequest{
		ID:           "pitfalls/cas-demo",
		BaseRevision: cur.Revision,
		Title:        "Updated title",
		Body:         "Updated body with details.",
		Why:          "clarify wording",
	})
	if err != nil {
		t.Fatalf("KnowledgeRevise normal: %v", err)
	}
	if !res.Committed {
		t.Fatalf("expected committed=true")
	}
	updated, ok := KnowledgeEntryWithReveal("pitfalls/cas-demo", false)
	if !ok || updated.Title != "Updated title" || updated.Body != "Updated body with details." {
		t.Fatalf("unexpected updated entry: %+v", updated)
	}

	// 2. Stale base_revision returns ErrRevisionConflict.
	_, err = KnowledgeRevise(KnowledgeReviseRequest{
		ID:           "pitfalls/cas-demo",
		BaseRevision: cur.Revision,
		Title:        "Conflicting edit",
		Body:         "Should fail",
	})
	if !errors.Is(err, ErrRevisionConflict) {
		t.Fatalf("expected ErrRevisionConflict on stale revision, got %v", err)
	}

	// 3. Revising a promoted rule reports pending_carriers.
	promCur, ok := KnowledgeEntryWithReveal("workflows/release-rule", false)
	if !ok {
		t.Fatalf("expected promoted entry")
	}
	promRes, err := KnowledgeRevise(KnowledgeReviseRequest{
		ID:           "workflows/release-rule",
		BaseRevision: promCur.Revision,
		Title:        "Release checklist v2",
		Body:         "Run race tests before tag.",
		Why:          "tighten rule",
	})
	if err != nil {
		t.Fatalf("KnowledgeRevise promoted: %v", err)
	}
	if len(promRes.PendingCarriers) != 1 || promRes.PendingCarriers[0] != "workflows/release-rule" {
		t.Fatalf("expected pending_carriers=[workflows/release-rule], got %v", promRes.PendingCarriers)
	}

	// 4. Revising a sensitive entry encrypts the new body at rest (no plaintext in ledger).
	sensCur, ok := KnowledgeEntryWithReveal("accounts/vault-note", true)
	if !ok || sensCur.Body != "TOP-SECRET-V1" {
		t.Fatalf("expected revealed sensitive entry, got %+v", sensCur)
	}
	if _, err := KnowledgeRevise(KnowledgeReviseRequest{
		ID:           "accounts/vault-note",
		BaseRevision: sensCur.Revision,
		Title:        "Secret note v2",
		Body:         "TOP-SECRET-V2",
		Why:          "rotate value",
	}); err != nil {
		t.Fatalf("KnowledgeRevise sensitive: %v", err)
	}
	rawLedger, err := os.ReadFile(knowledgeLedgerPath())
	if err != nil {
		t.Fatalf("read ledger: %v", err)
	}
	if strings.Contains(string(rawLedger), "TOP-SECRET-V2") {
		t.Fatalf("sensitive revised body leaked as plaintext in .ledger.jsonl")
	}
	sensRevealed, ok := KnowledgeEntryWithReveal("accounts/vault-note", true)
	if !ok || sensRevealed.Body != "TOP-SECRET-V2" || !sensRevealed.Sensitive || !sensRevealed.Encrypted {
		t.Fatalf("expected encrypted+decryptable sensitive v2, got %+v", sensRevealed)
	}

	// 5. History returns newest-first revisions and masks sensitive bodies unless reveal=true.
	hist, err := KnowledgeHistory("pitfalls/cas-demo", false)
	if err != nil {
		t.Fatalf("KnowledgeHistory normal: %v", err)
	}
	if len(hist.Revisions) != 2 || !hist.Revisions[0].Current || hist.Revisions[0].Title != "Updated title" || hist.Revisions[1].Title != "Original title" {
		t.Fatalf("unexpected normal history: %+v", hist.Revisions)
	}

	sensHistMasked, err := KnowledgeHistory("accounts/vault-note", false)
	if err != nil {
		t.Fatalf("KnowledgeHistory sensitive masked: %v", err)
	}
	if len(sensHistMasked.Revisions) != 2 {
		t.Fatalf("expected 2 sensitive revisions, got %d", len(sensHistMasked.Revisions))
	}
	for _, r := range sensHistMasked.Revisions {
		if r.Body != "" {
			t.Fatalf("expected masked sensitive history body, got %q", r.Body)
		}
	}
	sensHistRevealed, err := KnowledgeHistory("accounts/vault-note", true)
	if err != nil {
		t.Fatalf("KnowledgeHistory sensitive revealed: %v", err)
	}
	if sensHistRevealed.Revisions[0].Body != "TOP-SECRET-V2" || sensHistRevealed.Revisions[1].Body != "TOP-SECRET-V1" {
		t.Fatalf("expected revealed sensitive history bodies, got %+v", sensHistRevealed.Revisions)
	}
}
