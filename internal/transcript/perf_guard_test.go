package transcript

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestPerfGuardTranscriptStatCachesZeroRedundantReads verifies SPR-004:
// AgySessionTitle, agyLastMessageError, lastMessageTimeInFile, and
// codexLastTurnEventIn reuse stat-validated caches on unchanged files and
// immediately observe appended records.
func TestPerfGuardTranscriptStatCachesZeroRedundantReads(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("AGY_HOME", dir)

	// 1. Agy annotation title (.pbtxt)
	annDir := filepath.Join(dir, "annotations")
	if err := os.MkdirAll(annDir, 0o700); err != nil {
		t.Fatal(err)
	}
	sid := "11111111-2222-3333-4444-555555555555"
	annPath := filepath.Join(annDir, sid+".pbtxt")
	if err := os.WriteFile(annPath, []byte("title: \"First Title\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	// 2. Agy transcript.jsonl
	agyPath := filepath.Join(dir, "agy-transcript.jsonl")
	if err := os.WriteFile(agyPath, []byte(`{"type":"PLANNER_RESPONSE","status":"DONE","created_at":"2026-12-08T01:00:00Z"}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	// 3. Codex rollout.jsonl
	codexPath := filepath.Join(dir, "codex-rollout.jsonl")
	if err := os.WriteFile(codexPath, []byte(`{"timestamp":"2026-12-08T01:00:00Z","type":"event_msg","payload":{"type":"task_started","turn_id":"t1"}}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	// Warm all 4 caches once.
	if got := AgySessionTitle(sid); got != "First Title" {
		t.Fatalf("AgySessionTitle=%q", got)
	}
	if errored, _ := agyLastMessageError(agyPath); errored {
		t.Fatal("expected no agy error initially")
	}
	if ts := lastMessageTimeInFile("agy", agyPath); ts == 0 {
		t.Fatal("expected non-zero agy last message time")
	}
	if ev := codexLastTurnEventIn(codexPath); ev.Kind != "task_started" {
		t.Fatalf("codexLastTurnEventIn=%+v", ev)
	}

	missesBefore := PerfFileReadMisses()
	for range 20 {
		if got := AgySessionTitle(sid); got != "First Title" {
			t.Fatalf("cached AgySessionTitle=%q", got)
		}
		if errored, _ := agyLastMessageError(agyPath); errored {
			t.Fatal("cached agyLastMessageError flipped")
		}
		if ts := lastMessageTimeInFile("agy", agyPath); ts == 0 {
			t.Fatal("cached lastMessageTimeInFile=0")
		}
		if ev := codexLastTurnEventIn(codexPath); ev.Kind != "task_started" {
			t.Fatalf("cached codexLastTurnEventIn=%+v", ev)
		}
	}
	if delta := PerfFileReadMisses() - missesBefore; delta != 0 {
		t.Fatalf("expected 0 stat-cache misses across 80 unchanged lookups, got %d", delta)
	}

	// Mutate every file and confirm immediate invalidation.
	future := time.Now().Add(2 * time.Second)
	if err := os.WriteFile(annPath, []byte("title: \"Renamed Title\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_ = os.Chtimes(annPath, future, future)
	if got := AgySessionTitle(sid); got != "Renamed Title" {
		t.Fatalf("updated AgySessionTitle=%q", got)
	}

	f, err := os.OpenFile(agyPath, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.WriteString(`{"type":"ERROR_MESSAGE","error":"rate limited","created_at":"2026-12-08T01:05:00Z"}` + "\n")
	_ = f.Close()
	_ = os.Chtimes(agyPath, future, future)
	if errored, txt := agyLastMessageError(agyPath); !errored || txt == "" {
		t.Fatalf("expected updated agy error after append, got errored=%v txt=%q", errored, txt)
	}

	f2, err := os.OpenFile(codexPath, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f2.WriteString(`{"timestamp":"2026-12-08T01:05:00Z","type":"event_msg","payload":{"type":"task_complete","turn_id":"t1"}}` + "\n")
	_ = f2.Close()
	_ = os.Chtimes(codexPath, future, future)
	if ev := codexLastTurnEventIn(codexPath); ev.Kind != "task_complete" {
		t.Fatalf("expected task_complete after append, got %+v", ev)
	}
}
