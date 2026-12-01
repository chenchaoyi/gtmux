package transcript

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// AGY-FULL-001: agyLogPath and Load prefer non-empty transcript_full.jsonl over
// compact transcript.jsonl so long replies never show "<truncated N bytes>",
// fall back cleanly when transcript_full.jsonl is absent or empty, and skip
// large GENERIC tool-output lines without dropping turns.
func TestAGYFULL001_PreferFullTranscriptOverCompact(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	home := t.TempDir()
	t.Setenv("AGY_HOME", home)

	writeLog := func(sid, name, body string) string {
		dir := filepath.Join(home, "brain", sid, ".system_generated", "logs")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}

	// 1. Both compact (truncated) and full logs exist: must choose transcript_full.jsonl.
	const fullSID = "full-pref-sess"
	compactBody := strings.Join([]string{
		`{"step_index":0,"source":"USER_EXPLICIT","type":"USER_INPUT","status":"DONE","created_at":"2026-12-01T12:00:00Z","content":"List roadmap"}`,
		`{"step_index":1,"source":"MODEL","type":"PLANNER_RESPONSE","status":"DONE","created_at":"2026-12-01T12:00:05Z","content":"3. Item three <truncated 1659 bytes> 8. Item eight"}`,
	}, "\n") + "\n"
	largeGeneric := `{"step_index":1,"source":"MODEL","type":"GENERIC","status":"DONE","content":"` + strings.Repeat("x", 120000) + `"}`
	fullBody := strings.Join([]string{
		`{"step_index":0,"source":"USER_EXPLICIT","type":"USER_INPUT","status":"DONE","created_at":"2026-12-01T12:00:00Z","content":"List roadmap"}`,
		largeGeneric,
		`{"step_index":2,"source":"MODEL","type":"PLANNER_RESPONSE","status":"DONE","created_at":"2026-12-01T12:00:05Z","content":"3. Item three\n5. Item five\n6. Item six\n7. Item seven\n8. Item eight"}`,
	}, "\n") + "\n"
	writeLog(fullSID, "transcript.jsonl", compactBody)
	fullPath := writeLog(fullSID, "transcript_full.jsonl", fullBody)

	if got := LogPath("agy", fullSID); got != fullPath {
		t.Fatalf("LogPath(agy, %s) = %q, want %q", fullSID, got, fullPath)
	}
	turns, err := Load("agy", fullSID, 10)
	if err != nil {
		t.Fatalf("Load full: %v", err)
	}
	if len(turns) != 1 {
		t.Fatalf("got %d turns, want 1", len(turns))
	}
	if strings.Contains(turns[0].Response, "<truncated") {
		t.Fatalf("response still truncated: %q", turns[0].Response)
	}
	for _, want := range []string{"5. Item five", "6. Item six", "7. Item seven"} {
		if !strings.Contains(turns[0].Response, want) {
			t.Fatalf("response missing %q: %q", want, turns[0].Response)
		}
	}

	// 2. Compact-only session falls back to transcript.jsonl.
	const compactOnlySID = "compact-only-sess"
	compactOnlyPath := writeLog(compactOnlySID, "transcript.jsonl", compactBody)
	if got := LogPath("agy", compactOnlySID); got != compactOnlyPath {
		t.Fatalf("LogPath compact-only = %q, want %q", got, compactOnlyPath)
	}

	// 3. Empty 0-byte transcript_full.jsonl does not mask populated transcript.jsonl.
	const emptyFullSID = "empty-full-sess"
	emptyCompactPath := writeLog(emptyFullSID, "transcript.jsonl", compactBody)
	writeLog(emptyFullSID, "transcript_full.jsonl", "")
	if got := LogPath("agy", emptyFullSID); got != emptyCompactPath {
		t.Fatalf("LogPath empty-full = %q, want %q", got, emptyCompactPath)
	}
}
