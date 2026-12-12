package hq

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/chenchaoyi/gtmux/internal/events"
	"github.com/chenchaoyi/gtmux/internal/hqnudge"
	"github.com/chenchaoyi/gtmux/internal/hqwake"
	"github.com/chenchaoyi/gtmux/internal/knowledge"
	"github.com/chenchaoyi/gtmux/internal/mine"
	"github.com/chenchaoyi/gtmux/internal/state"
)

// C2HQ-004: An orphaned cross-session .legacy-uncertain file from a rotated/dead HQ
// pane must NOT suppress unreadSensorFor for the live HQ pane.
func TestC2HQ004_UnreadSensorNotSuppressedByOrphanedLegacyUncertain(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("GTMUX_STARTUP_COOLDOWN", "0")

	// Seed an orphaned .legacy-uncertain wake + attempt record owned by a dead pane %dead.
	queueDir := state.WorkflowPath("hq-nudges")
	attemptsDir := state.WorkflowPath("hq-nudge-attempts")
	if err := os.MkdirAll(queueDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(attemptsDir, 0o700); err != nil {
		t.Fatal(err)
	}
	baseName := "1700000000000000001-99.p1.txt"
	parkedPath := filepath.Join(queueDir, baseName+".legacy-uncertain")
	if err := os.WriteFile(parkedPath, []byte("» ◆ gtmux·waiting  %14 stale"), 0o600); err != nil {
		t.Fatal(err)
	}
	attJSON, _ := json.Marshal(map[string]any{
		"id":      "#deadbe",
		"since":   int64(1700000000),
		"pane":    "%dead",
		"target":  strings.Repeat("a", 32),
		"payload": "» ◆ gtmux·waiting  %14 stale · #deadbe",
		"entries": []string{baseName},
	})
	if err := os.WriteFile(filepath.Join(attemptsDir, "deadbe.json"), attJSON, 0o600); err != nil {
		t.Fatal(err)
	}

	if hqnudge.PendingFor("%live") {
		t.Fatalf("PendingFor(%%live) must ignore orphaned .legacy-uncertain from %%dead")
	}

	// Advance stream past HQ watermark and verify unreadSensorFor still queues an unread knock.
	now := int64(1_800_000_000)
	hqwake.Consume(1)
	events.Append(events.Record{Ts: now - 300, Event: "Stop", Pane: "%7", Summary: "finished task", Severity: events.SevNotable})
	events.Append(events.Record{Ts: now - 250, Event: "Stop", Pane: "%7", Summary: "second task", Severity: events.SevNotable})

	unreadSensorFor("%live", now-200) // opens debounce window
	unreadSensorFor("%live", now)     // past debounce -> must enqueue unread knock

	// Verify an unread .txt file was queued (not suppressed) and the dead parked file stayed intact.
	entries, err := os.ReadDir(queueDir)
	if err != nil {
		t.Fatal(err)
	}
	foundUnread := false
	foundOrphan := false
	for _, e := range entries {
		if e.Name() == filepath.Base(parkedPath) {
			foundOrphan = true
			continue
		}
		if strings.HasSuffix(e.Name(), ".txt") {
			b, _ := os.ReadFile(filepath.Join(queueDir, e.Name()))
			if strings.Contains(string(b), hqwake.ClassUnread) {
				foundUnread = true
			}
		}
	}
	if !foundUnread {
		t.Fatal("unreadSensorFor was suppressed by orphaned cross-session .legacy-uncertain")
	}
	if !foundOrphan {
		t.Fatal("orphaned dead-session .legacy-uncertain file must remain untouched on disk")
	}
}

// C2HQ-008: runMinePassWithCap must NOT advance the transcript miner ledger when
// appending candidates to the knowledge spool fails, so candidates are retried instead
// of permanently dropped.
func TestC2HQ008_MinePassDoesNotCommitLedgerOnSpoolFailure(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	if err := os.MkdirAll(hqKnowledgeDir(), 0o700); err != nil {
		t.Fatal(err)
	}

	now := time.Unix(1_800_000_000, 0).UTC()
	logsDir := filepath.Join(t.TempDir(), "proj")
	if err := os.MkdirAll(logsDir, 0o700); err != nil {
		t.Fatal(err)
	}
	logPath := filepath.Join(logsDir, "sess-1.jsonl")
	ts0 := now.Add(-3 * time.Minute).Format(time.RFC3339)
	ts1 := now.Add(-2 * time.Minute).Format(time.RFC3339)
	ts2 := now.Add(-1 * time.Minute).Format(time.RFC3339)
	transcriptBody := strings.Join([]string{
		`{"type":"user","sessionId":"s1","cwd":"/repo/demo","uuid":"u0","timestamp":"` + ts0 + `","message":{"role":"user","content":"Check release readiness."}}`,
		`{"type":"assistant","sessionId":"s1","cwd":"/repo/demo","uuid":"u1","timestamp":"` + ts1 + `","message":{"role":"assistant","content":[{"type":"text","text":"I will deploy to production now."}]}}`,
		`{"type":"user","sessionId":"s1","cwd":"/repo/demo","uuid":"u2","timestamp":"` + ts2 + `","message":{"role":"user","content":"That's wrong, revert that and open a PR first!"}}`,
	}, "\n") + "\n"
	if err := os.WriteFile(logPath, []byte(transcriptBody), 0o600); err != nil {
		t.Fatal(err)
	}

	opts := mine.Options{
		Roots: []mine.Root{{Agent: "claude", Dir: logsDir, Glob: "*.jsonl"}},
		Now:   now,
		Since: now.Add(-time.Hour),
	}

	// Inject a spool append failure on the first pass.
	origAppend := appendMinedCandidate
	t.Cleanup(func() { appendMinedCandidate = origAppend })
	spoolErr := errors.New("simulated spool write failure")
	appendMinedCandidate = func(knowledge.Candidate) error { return spoolErr }

	if _, err := runMinePassWithCap(opts, 0); !errors.Is(err, spoolErr) {
		t.Fatalf("expected spool error, got %v", err)
	}
	stAfterFail := mine.ReadStatus(mineDir(), 5)
	if stAfterFail.Passes != 0 || stAfterFail.Emitted != 0 || stAfterFail.Sources != 0 {
		t.Fatalf("failed spool pass must NOT commit miner ledger, got %+v", stAfterFail)
	}

	// Restore real spool append: retry must still see and deliver the candidate.
	appendMinedCandidate = origAppend
	rep, err := runMinePassWithCap(opts, 0)
	if err != nil {
		t.Fatalf("retry runMinePassWithCap failed: %v", err)
	}
	if len(rep.Candidates) != 1 {
		t.Fatalf("retry expected 1 candidate (not lost on prior spool error), got %d", len(rep.Candidates))
	}
	stAfterOK := mine.ReadStatus(mineDir(), 5)
	if stAfterOK.Passes != 1 || stAfterOK.Emitted != 1 {
		t.Fatalf("expected committed ledger after successful spool write, got %+v", stAfterOK)
	}
}
