package knowledge

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestKBP1001UniqueBareSlugBacklinksAndNonSensitiveSnippets(t *testing.T) {
	asHQ(t)

	writeBody := func(name, content string) string {
		p := filepath.Join(t.TempDir(), name)
		if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}

	if err := knowledgeAdd([]string{
		"--topic", "pitfalls",
		"--title", "alias-guard",
		"--lang", "en",
		"--body-file", writeBody("alias.md", "# Heading\n\nAlways invoke **/bin/rm** so interactive `rm -i` aliases never silently skip cleanup."),
	}); err != nil {
		t.Fatalf("add pitfalls/alias-guard: %v", err)
	}
	if err := knowledgeAdd([]string{
		"--topic", "pitfalls",
		"--title", "retry",
		"--lang", "en",
		"--body-file", writeBody("retry1.md", "Do not spin-retry locked devices."),
	}); err != nil {
		t.Fatalf("add pitfalls/retry: %v", err)
	}
	if err := knowledgeAdd([]string{
		"--topic", "workflows",
		"--title", "retry",
		"--lang", "en",
		"--body-file", writeBody("retry2.md", "Use bounded retry for transient locks."),
	}); err != nil {
		t.Fatalf("add workflows/retry: %v", err)
	}
	if err := knowledgeAdd([]string{
		"--topic", "workflows",
		"--title", "cleanup",
		"--lang", "en",
		"--body-file", writeBody("cleanup.md", "Run disk cleanup while following [[alias-guard]] and review [[retry]] guidance."),
	}); err != nil {
		t.Fatalf("add workflows/cleanup: %v", err)
	}
	secretToken := "super-secret-token-value-9988"
	if err := knowledgeAdd([]string{
		"--topic", "accounts",
		"--title", "secret-token",
		"--lang", "en",
		"--body-file", writeBody("secret.md", secretToken),
		"--sensitive",
		"--confirmed", "owner approved keeping this token encrypted locally",
	}); err != nil {
		t.Fatalf("add accounts/secret-token: %v", err)
	}

	rep, err := Lint(time.Now().Unix())
	if err != nil {
		t.Fatalf("Lint: %v", err)
	}
	sawAmbiguousRetry := false
	for _, f := range rep.Findings {
		if f.Check == "broken-link" && strings.Contains(f.Detail, "alias-guard") {
			t.Errorf("unique bare-slug [[alias-guard]] should resolve, got broken-link: %+v", f)
		}
		if f.Check == "ambiguous-link" && strings.Contains(f.Detail, "retry") {
			sawAmbiguousRetry = true
		}
	}
	if !sawAmbiguousRetry {
		t.Errorf("expected ambiguous-link finding for [[retry]], got findings: %+v", rep.Findings)
	}

	idx := KnowledgeIndex(time.Now().Unix())
	byID := map[string]KnowledgeEntryRow{}
	for _, row := range idx.Entries {
		byID[row.ID] = row
	}
	aliasRow, ok := byID["pitfalls/alias-guard"]
	if !ok {
		t.Fatalf("missing pitfalls/alias-guard in index")
	}
	if aliasRow.BacklinkCount != 1 {
		t.Errorf("pitfalls/alias-guard backlink_count = %d; want 1", aliasRow.BacklinkCount)
	}
	if !strings.Contains(aliasRow.Snippet, "Always invoke /bin/rm") {
		t.Errorf("pitfalls/alias-guard snippet = %q; want stripped first prose line", aliasRow.Snippet)
	}
	if byID["pitfalls/retry"].BacklinkCount != 0 || byID["workflows/retry"].BacklinkCount != 0 {
		t.Errorf("ambiguous [[retry]] must not attach guessed backlinks: pitfalls=%d workflows=%d",
			byID["pitfalls/retry"].BacklinkCount, byID["workflows/retry"].BacklinkCount)
	}
	secretRow, ok := byID["accounts/secret-token"]
	if !ok {
		t.Fatalf("missing accounts/secret-token in index")
	}
	if !secretRow.Sensitive || !secretRow.Encrypted {
		t.Errorf("accounts/secret-token sensitive=%v encrypted=%v; want both true", secretRow.Sensitive, secretRow.Encrypted)
	}
	if secretRow.Snippet != "" || strings.Contains(secretRow.Snippet, secretToken) {
		t.Errorf("sensitive entry must keep snippet empty, got %q", secretRow.Snippet)
	}

	full, ok := KnowledgeEntryWithReveal("pitfalls/alias-guard", false)
	if !ok {
		t.Fatalf("KnowledgeEntryWithReveal(pitfalls/alias-guard) not found")
	}
	if len(full.Backlinks) != 1 || full.Backlinks[0].ID != "workflows/cleanup" {
		t.Errorf("pitfalls/alias-guard backlinks = %+v; want [workflows/cleanup]", full.Backlinks)
	}

	cleanupFull, ok := KnowledgeEntryWithReveal("workflows/cleanup", false)
	if !ok {
		t.Fatalf("KnowledgeEntryWithReveal(workflows/cleanup) not found")
	}
	if len(cleanupFull.Links) != 1 || cleanupFull.Links[0].Ref != "alias-guard" || cleanupFull.Links[0].ID != "pitfalls/alias-guard" {
		t.Errorf("workflows/cleanup outgoing links = %+v; want [alias-guard -> pitfalls/alias-guard]", cleanupFull.Links)
	}

	// Masked read with reveal=false must return empty body without decrypting.
	masked, ok := KnowledgeEntryWithReveal("accounts/secret-token", false)
	if !ok {
		t.Fatalf("KnowledgeEntryWithReveal(accounts/secret-token, false) not found")
	}
	if masked.Body != "" || masked.AltBody != "" || !masked.Sensitive || !masked.Encrypted {
		t.Errorf("masked sensitive entry = %+v; want empty body with sensitive+encrypted true", masked)
	}
	revealed, ok := KnowledgeEntryWithReveal("accounts/secret-token", true)
	if !ok {
		t.Fatalf("KnowledgeEntryWithReveal(accounts/secret-token, true) not found")
	}
	if revealed.Body != secretToken {
		t.Errorf("revealed sensitive entry body = %q; want %q", revealed.Body, secretToken)
	}
}
