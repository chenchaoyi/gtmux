package mine

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// C2HQ-008: Transcript mining deduplicates intra-pass duplicate candidate IDs, evicts
// bounded emitted.json entries by insertion order (oldest first, not lexicographical
// hex sort), and skips committing the ledger when OnCandidates returns an error.
func TestC2HQ008_IntraPassDedupInsertionOrderEvictionAndOnCandidatesRollback(t *testing.T) {
	t.Run("intra_pass_duplicate_ids_deduplicated", func(t *testing.T) {
		t.Setenv("HOME", t.TempDir())
		now := time.Unix(1_800_000_000, 0).UTC()
		logsDir := filepath.Join(t.TempDir(), "claude-proj")
		if err := os.MkdirAll(logsDir, 0o700); err != nil {
			t.Fatal(err)
		}
		ts0 := now.Add(-3 * time.Minute).Format(time.RFC3339)
		ts1 := now.Add(-2 * time.Minute).Format(time.RFC3339)
		ts2 := now.Add(-1 * time.Minute).Format(time.RFC3339)
		// Same sessionId + uuid appearing across two files yields the same candidateID.
		payload := strings.Join([]string{
			`{"type":"user","sessionId":"dup-sess","cwd":"/repo/demo","uuid":"u0","timestamp":"` + ts0 + `","message":{"role":"user","content":"Clean up temporary files."}}`,
			`{"type":"assistant","sessionId":"dup-sess","cwd":"/repo/demo","uuid":"a1","timestamp":"` + ts1 + `","message":{"role":"assistant","content":[{"type":"text","text":"Running rm -rf directly."}]}}`,
			`{"type":"user","sessionId":"dup-sess","cwd":"/repo/demo","uuid":"u-same","timestamp":"` + ts2 + `","message":{"role":"user","content":"That's wrong, revert that right now!"}}`,
		}, "\n") + "\n"
		for _, name := range []string{"a.jsonl", "b.jsonl"} {
			if err := os.WriteFile(filepath.Join(logsDir, name), []byte(payload), 0o600); err != nil {
				t.Fatal(err)
			}
		}

		rep, err := Run(filepath.Join(t.TempDir(), "mine-ledger"), Options{
			Roots: []Root{{Agent: "claude", Dir: logsDir, Glob: "*.jsonl"}},
			Now:   now,
			Since: now.Add(-time.Hour),
		})
		if err != nil {
			t.Fatalf("Run: %v", err)
		}
		if len(rep.Candidates) != 1 || rep.Skipped != 1 {
			t.Fatalf("expected 1 unique candidate and 1 intra-pass skipped duplicate, got candidates=%d skipped=%d", len(rep.Candidates), rep.Skipped)
		}
	})

	t.Run("bounded_emitted_evicts_oldest_inserted_not_smallest_hex", func(t *testing.T) {
		l := &ledger{
			Sources:  map[string]sourceMark{},
			Emitted:  map[string]bool{},
			Errors:   map[string]*errorTally{},
			Projects: map[string]*projectTally{},
		}
		// Insert oldest IDs starting with "ffff..." (lexicographically largest).
		oldestID := "ffff00000001"
		l.markEmitted(oldestID)
		for i := 0; i < maxEmittedIDs-1; i++ {
			l.markEmitted(fmt.Sprintf("8000%08x", i))
		}
		// Insert newest ID starting with "0000..." (lexicographically smallest!).
		// Lexicographical sort used to evict newestID immediately; insertion-order
		// eviction MUST keep newestID and evict oldestID.
		newestID := "000000000001"
		l.markEmitted(newestID)

		ids := l.boundedEmittedIDs()
		if len(ids) != maxEmittedIDs {
			t.Fatalf("boundedEmittedIDs len = %d, want %d", len(ids), maxEmittedIDs)
		}
		if l.Emitted[oldestID] {
			t.Fatalf("oldest inserted ID %s should have been evicted", oldestID)
		}
		if !l.Emitted[newestID] {
			t.Fatalf("newest inserted ID %s (small hex prefix) was wrongly evicted", newestID)
		}
		if ids[len(ids)-1] != newestID {
			t.Fatalf("expected newest ID %s at tail of insertion-ordered emitted.json, got %s", newestID, ids[len(ids)-1])
		}
	})

	t.Run("on_candidates_error_prevents_ledger_commit", func(t *testing.T) {
		t.Setenv("HOME", t.TempDir())
		now := time.Unix(1_800_000_000, 0).UTC()
		logsDir := filepath.Join(t.TempDir(), "claude-proj")
		if err := os.MkdirAll(logsDir, 0o700); err != nil {
			t.Fatal(err)
		}
		ts0 := now.Add(-3 * time.Minute).Format(time.RFC3339)
		ts1 := now.Add(-2 * time.Minute).Format(time.RFC3339)
		ts2 := now.Add(-1 * time.Minute).Format(time.RFC3339)
		payload := strings.Join([]string{
			`{"type":"user","sessionId":"s-commit","cwd":"/repo/demo","uuid":"u0","timestamp":"` + ts0 + `","message":{"role":"user","content":"Prepare the PR."}}`,
			`{"type":"assistant","sessionId":"s-commit","cwd":"/repo/demo","uuid":"a1","timestamp":"` + ts1 + `","message":{"role":"assistant","content":[{"type":"text","text":"Skipping tests."}]}}`,
			`{"type":"user","sessionId":"s-commit","cwd":"/repo/demo","uuid":"u1","timestamp":"` + ts2 + `","message":{"role":"user","content":"That's wrong, you should have run the tests!"}}`,
		}, "\n") + "\n"
		if err := os.WriteFile(filepath.Join(logsDir, "s.jsonl"), []byte(payload), 0o600); err != nil {
			t.Fatal(err)
		}

		ledgerDir := filepath.Join(t.TempDir(), "mine-ledger")
		wantErr := errors.New("downstream spool full")
		_, err := Run(ledgerDir, Options{
			Roots:        []Root{{Agent: "claude", Dir: logsDir, Glob: "*.jsonl"}},
			Now:          now,
			Since:        now.Add(-time.Hour),
			OnCandidates: func(Report) error { return wantErr },
		})
		if !errors.Is(err, wantErr) {
			t.Fatalf("Run error = %v, want %v", err, wantErr)
		}
		st := ReadStatus(ledgerDir, 5)
		if st.Passes != 0 || st.Sources != 0 || st.Emitted != 0 {
			t.Fatalf("failed OnCandidates must leave ledger uncommitted, got %+v", st)
		}

		// Second pass without error succeeds and sees the candidate.
		rep, err := Run(ledgerDir, Options{
			Roots: []Root{{Agent: "claude", Dir: logsDir, Glob: "*.jsonl"}},
			Now:   now,
			Since: now.Add(-time.Hour),
		})
		if err != nil {
			t.Fatalf("second Run failed: %v", err)
		}
		if len(rep.Candidates) != 1 {
			t.Fatalf("second Run candidates = %d, want 1", len(rep.Candidates))
		}
	})
}
