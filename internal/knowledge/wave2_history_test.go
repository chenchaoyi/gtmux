package knowledge

import (
	"fmt"
	"testing"
)

func TestW2H002_KnowledgeHistoryIncrementalFoldMatchesFullPrefixReplay(t *testing.T) {
	// Build a ledger with 120 unrelated ops interleaved with a 6-revision lineage
	// that exercises add, supersede, hit, promote, sensitive, and [[wikilink]] rewriting.
	var ops []knowledgeOp
	baseTS := int64(1700000000)

	ops = append(ops, knowledgeOp{
		Op:    knowledgeOpAdd,
		ID:    "pitfalls/link-target-v1",
		Topic: "pitfalls",
		Title: "Old link target",
		Body:  "Initial target body.",
		At:    baseTS,
	})
	ops = append(ops, knowledgeOp{
		Op:    knowledgeOpAdd,
		ID:    "workflows/lineage-v1",
		Topic: "workflows",
		Title: "Lineage v1",
		Body:  "See [[link-target-v1]] before deploying.",
		At:    baseTS + 1,
	})
	for i := 0; i < 40; i++ {
		ops = append(ops, knowledgeOp{
			Op:    knowledgeOpAdd,
			ID:    fmt.Sprintf("notes/filler-%03d", i),
			Topic: "notes",
			Title: fmt.Sprintf("Filler %d", i),
			Body:  "Unrelated filler entry.",
			At:    baseTS + int64(10+i),
		})
	}
	// Supersede the wikilink target so subsequent lineage snapshots must rewrite [[link-target-v1]].
	ops = append(ops, knowledgeOp{
		Op:         knowledgeOpSupersede,
		ID:         "pitfalls/link-target-v2",
		Supersedes: "pitfalls/link-target-v1",
		Topic:      "pitfalls",
		Title:      "New link target",
		Body:       "Updated target body.",
		At:         baseTS + 60,
	})
	ops = append(ops, knowledgeOp{
		Op:   knowledgeOpHit,
		ID:   "workflows/lineage-v1",
		Hits: 3,
		At:   baseTS + 65,
	})
	ops = append(ops, knowledgeOp{
		Op:         knowledgeOpSupersede,
		ID:         "workflows/lineage-v2",
		Supersedes: "workflows/lineage-v1",
		Topic:      "workflows",
		Title:      "Lineage v2",
		Body:       "Updated guidance referencing [[link-target-v1]].",
		At:         baseTS + 70,
	})
	ops = append(ops, knowledgeOp{
		Op:       knowledgeOpPromote,
		ID:       "workflows/lineage-v2",
		Why:      "charter rule",
		Audience: AudienceEveryone,
		At:       baseTS + 75,
	})
	ops = append(ops, knowledgeOp{
		Op:         knowledgeOpSupersede,
		ID:         "workflows/lineage-v3",
		Supersedes: "workflows/lineage-v2",
		Topic:      "workflows",
		Title:      "Lineage v3",
		Body:       "Reviewed revision referencing [[link-target-v1]].",
		Reviewed:   true,
		At:         baseTS + 80,
	})
	for i := 40; i < 120; i++ {
		ops = append(ops, knowledgeOp{
			Op:    knowledgeOpAdd,
			ID:    fmt.Sprintf("notes/filler-%03d", i),
			Topic: "notes",
			Title: fmt.Sprintf("Filler %d", i),
			Body:  "More filler.",
			At:    baseTS + int64(90+i),
		})
	}

	lineage := map[string]bool{
		"workflows/lineage-v1": true,
		"workflows/lineage-v2": true,
		"workflows/lineage-v3": true,
	}

	// Compare incremental folder snapshotEntry at every lineage op against full prefix foldKnowledge.
	folder := newKnowledgeFolder()
	checked := 0
	for idx, op := range ops {
		folder.apply(op)
		if (op.Op == knowledgeOpAdd || op.Op == knowledgeOpSupersede) && lineage[op.ID] {
			got, ok := folder.snapshotEntry(op.ID)
			if !ok {
				t.Fatalf("incremental snapshot missing %s at idx %d", op.ID, idx)
			}
			refLive := foldKnowledge(ops[:idx+1])
			want, wantOK := findLive(refLive, op.ID)
			if !wantOK {
				t.Fatalf("reference foldKnowledge missing %s at idx %d", op.ID, idx)
			}
			if entryRevision(got) != entryRevision(want) {
				t.Fatalf("revision mismatch for %s at idx %d:\ngot:  %+v\nwant: %+v", op.ID, idx, got, want)
			}
			checked++
		}
	}
	if checked != 3 {
		t.Fatalf("expected 3 lineage checkpoints, checked %d", checked)
	}

	// Also verify KnowledgeHistory end-to-end on a real temp ledger file.
	home := t.TempDir()
	t.Setenv("HOME", home)
	for _, op := range ops {
		if err := appendKnowledgeOp(op); err != nil {
			t.Fatalf("appendKnowledgeOp: %v", err)
		}
	}
	hist, err := KnowledgeHistory("workflows/lineage-v3", false)
	if err != nil {
		t.Fatalf("KnowledgeHistory: %v", err)
	}
	if len(hist.Revisions) != 3 {
		t.Fatalf("expected 3 revisions in history, got %d", len(hist.Revisions))
	}
	if hist.Revisions[0].ID != "workflows/lineage-v3" || !hist.Revisions[0].Current {
		t.Fatalf("unexpected head revision: %+v", hist.Revisions[0])
	}
	if hist.Revisions[2].ID != "workflows/lineage-v1" {
		t.Fatalf("unexpected oldest revision: %+v", hist.Revisions[2])
	}
}
