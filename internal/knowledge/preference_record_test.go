package knowledge

import (
	"testing"
)

func TestPHP2003_RecordPreferencePersistsConsultableKindPreference(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	now := int64(1_700_000_000)

	id, err := RecordPreference("hygiene-reap", "Auto-allow hygiene: Reap merged worktree", "Commander granted L2 auto-allow for merged worktree cleanup.", []string{"autonomy", "hygiene"}, now)
	if err != nil {
		t.Fatalf("RecordPreference failed: %v", err)
	}
	if id != "best-practices/pref-hygiene-reap" {
		t.Fatalf("unexpected preference ID: %q", id)
	}

	// Re-recording the same slug supersedes cleanly rather than failing on duplicate ID.
	id2, err := RecordPreference("hygiene-reap", "Auto-allow hygiene: Reap merged worktree", "Updated note.", []string{"autonomy", "hygiene"}, now+10)
	if err != nil || id2 != id {
		t.Fatalf("superseding RecordPreference failed: id=%q err=%v", id2, err)
	}

	ops, err := readKnowledgeOps()
	if err != nil {
		t.Fatal(err)
	}
	live := foldKnowledge(ops)
	res, err := consultEntries(live, ConsultRequest{
		Role:        "hq",
		Action:      "propose",
		Query:       "hygiene reap merged worktree",
		TokenBudget: 1000,
	}, now+20)
	if err != nil {
		t.Fatalf("consultEntries failed: %v", err)
	}
	entry, ok := findLive(live, id)
	if !ok || entry.Kind != KindPreference {
		t.Fatalf("live entry %s missing or wrong kind: ok=%t kind=%q", id, ok, entry.Kind)
	}
	found := false
	for _, it := range res.Items {
		if it.ID == id {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("recorded preference %s not surfaced to HQ Consult: %+v", id, res.Items)
	}
}
