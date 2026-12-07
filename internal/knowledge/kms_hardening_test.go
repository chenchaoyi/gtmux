package knowledge

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestKBMH001VaultLockedEncryptedCarryHypothesisCleanRepoHistoryAndCache(t *testing.T) {
	home := t.TempDir()
	t.Setenv("GTMUX_HQ_HOME", home)
	t.Setenv("HOME", home)
	t.Setenv("GTMUX_VAULT_BACKEND", "keyfile")

	// Seed a normal entry, a hypothesis entry, a plaintext sensitive entry, and an encrypted sensitive entry.
	normal := knowledgeOp{
		V: knowledgeSchemaV, Op: knowledgeOpAdd,
		ID: "pitfalls/folded-rev", Topic: "pitfalls", Kind: KindPitfalls,
		Title: "Folded rev v1", Body: "Body v1", At: 1000, Hits: 3, Tags: []string{"ops"},
	}
	if err := commitKnowledgeOp(normal, "add normal"); err != nil {
		t.Fatalf("add normal: %v", err)
	}
	hypo := knowledgeOp{
		V: knowledgeSchemaV, Op: knowledgeOpAdd,
		ID: "pitfalls/unverified", Topic: "pitfalls", Kind: KindPitfalls,
		Title: "Maybe flaky", Body: "Needs confirmation", Status: StatusHypothesis, At: 1001,
	}
	if err := commitKnowledgeOp(hypo, "add hypo"); err != nil {
		t.Fatalf("add hypo: %v", err)
	}
	plainSens := knowledgeOp{
		V: knowledgeSchemaV, Op: knowledgeOpAdd,
		ID: "accounts/later-sensitive", Topic: "accounts", Kind: KindFacts,
		Title: "Later sensitive", Body: "PLAIN-SECRET-TOKEN", At: 1002,
	}
	if err := commitKnowledgeOp(plainSens, "add later sensitive"); err != nil {
		t.Fatalf("add plainSens: %v", err)
	}
	// Mark sensitive post-hoc, verify body search skips it, then retire it.
	if err := commitKnowledgeOp(knowledgeOp{
		V: knowledgeSchemaV, Op: knowledgeOpSensitive,
		ID: "accounts/later-sensitive", Sensitive: true, Confirmed: "user confirmed", At: 1003,
	}, "mark sensitive"); err != nil {
		t.Fatalf("mark sensitive: %v", err)
	}
	matches, err := KnowledgeBodyMatchIDs("PLAIN-SECRET-TOKEN")
	if err != nil {
		t.Fatalf("KnowledgeBodyMatchIDs: %v", err)
	}
	if matches["accounts/later-sensitive"] {
		t.Fatalf("KnowledgeBodyMatchIDs matched a Sensitive: true entry")
	}
	if err := KnowledgeRetire("accounts/later-sensitive", "rotated"); err != nil {
		t.Fatalf("retire sensitive: %v", err)
	}

	// Retired sensitive entry history stays masked and current=false.
	retHist, err := KnowledgeHistory("accounts/later-sensitive", false)
	if err != nil {
		t.Fatalf("KnowledgeHistory retired sensitive: %v", err)
	}
	if len(retHist.Revisions) != 1 || retHist.Revisions[0].Body != "" || !retHist.Revisions[0].Sensitive || retHist.Revisions[0].Current {
		t.Fatalf("expected masked non-current retired sensitive history, got %+v", retHist.Revisions)
	}

	// Revise normal entry and verify KnowledgeHistory current Revision matches entry.revision 1:1.
	curNormal, ok := KnowledgeEntryWithReveal("pitfalls/folded-rev", false)
	if !ok {
		t.Fatalf("expected pitfalls/folded-rev")
	}
	if _, err := KnowledgeRevise(KnowledgeReviseRequest{
		ID: "pitfalls/folded-rev", BaseRevision: curNormal.Revision,
		Title: "Folded rev v2", Body: "Body v2", Why: "update",
	}); err != nil {
		t.Fatalf("KnowledgeRevise normal: %v", err)
	}
	curNormal2, ok := KnowledgeEntryWithReveal("pitfalls/folded-rev", false)
	if !ok {
		t.Fatalf("expected updated pitfalls/folded-rev")
	}
	normHist, err := KnowledgeHistory("pitfalls/folded-rev", false)
	if err != nil {
		t.Fatalf("KnowledgeHistory normal: %v", err)
	}
	if len(normHist.Revisions) != 2 || !normHist.Revisions[0].Current || normHist.Revisions[0].Revision != curNormal2.Revision {
		t.Fatalf("history current revision %q != entry.revision %q", normHist.Revisions[0].Revision, curNormal2.Revision)
	}

	// CLI revise without --body-file preserves existing body instead of wiping to "".
	if err := knowledgeReviseCmd([]string{"pitfalls/folded-rev", "--revision", curNormal2.Revision, "--title", "Folded rev v3"}); err != nil {
		t.Fatalf("knowledgeReviseCmd title-only: %v", err)
	}
	curNormal3, ok := KnowledgeEntryWithReveal("pitfalls/folded-rev", false)
	if !ok || curNormal3.Title != "Folded rev v3" || curNormal3.Body != "Body v2" {
		t.Fatalf("title-only CLI revise wiped or failed to preserve body: %+v", curNormal3)
	}

	// Promoting an unconfirmed hypothesis is refused.
	if _, err := KnowledgePromote("pitfalls/unverified", AudienceMachine, "", "try promote", true); err == nil {
		t.Fatalf("expected error promoting hypothesis entry")
	}

	// cleanRepo expands ~/ and KnowledgePromote rejects nonexistent repository directory.
	subRepo := filepath.Join(home, "my-repo")
	if err := os.MkdirAll(subRepo, 0o755); err != nil {
		t.Fatalf("mkdir subRepo: %v", err)
	}
	if got := cleanRepo("~/my-repo"); got != subRepo {
		t.Fatalf("cleanRepo(~/my-repo) = %q, want %q", got, subRepo)
	}
	if _, err := KnowledgePromote("pitfalls/folded-rev", AudienceRepo, "~/does-not-exist-xyz", "bad repo", false); err == nil {
		t.Fatalf("expected error promoting to nonexistent repo directory")
	}

	// Initialize vault, create encrypted entry, verify encrypted carry refusal and locked-vault safety.
	if _, _, err := InitVault(); err != nil {
		t.Fatalf("InitVault: %v", err)
	}
	encOp := knowledgeOp{
		V: knowledgeSchemaV, Op: knowledgeOpAdd,
		ID: "accounts/enc-secret", Topic: "accounts", Kind: KindFacts,
		Title: "Vault secret", Body: "REAL-SECRET-VALUE", Sensitive: true, Confirmed: "yes", At: 1010,
	}
	if err := encryptSensitiveOp(&encOp); err != nil {
		t.Fatalf("encryptSensitiveOp: %v", err)
	}
	if err := commitKnowledgeOp(encOp, "add enc"); err != nil {
		t.Fatalf("commit enc: %v", err)
	}
	if _, err := KnowledgePromote("accounts/enc-secret", AudienceHQ, "", "try carry", true); err == nil {
		t.Fatalf("expected error carrying encrypted entry into plaintext LOCAL.md")
	}

	// Simulate locked vault (remove private key file, keep .vault.pub).
	encBeforeLock, ok := KnowledgeEntryWithReveal("accounts/enc-secret", true)
	if !ok || encBeforeLock.Body != "REAL-SECRET-VALUE" || encBeforeLock.VaultLocked {
		t.Fatalf("expected unlocked secret before lock test, got %+v", encBeforeLock)
	}
	if err := os.Remove(vaultKeyPath()); err != nil {
		t.Fatalf("remove vault key: %v", err)
	}
	lockedView, ok := KnowledgeEntryWithReveal("accounts/enc-secret", true)
	if !ok || !lockedView.VaultLocked {
		t.Fatalf("expected VaultLocked=true when key missing, got %+v", lockedView)
	}
	if _, err := KnowledgeRevise(KnowledgeReviseRequest{
		ID: "accounts/enc-secret", BaseRevision: lockedView.Revision,
		Title: "Overwrite attempt", Body: "placeholder",
	}); err == nil || !strings.Contains(err.Error(), "vault key is unavailable") {
		t.Fatalf("expected locked-vault revise refusal, got %v", err)
	}
}
