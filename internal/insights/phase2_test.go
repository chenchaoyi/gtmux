package insights

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestINS2_001_RedactionMasksSecretsPreservesTechnicalIDs(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	// Construct synthetic test fixtures dynamically so static secret scanners do not mistake test inputs for live keys.
	fakeOpenAI := "sk-proj-" + strings.Repeat("Ab12Cd34", 3)
	fakeGH := "ghp_" + strings.Repeat("Xy98Zw76", 4)
	fakeJWT := "eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiJ1c2VyMTIzNCJ9.SflKxwRJSMeKKF2QT4fwpMeJf36POk6yJV_adQssw5c"
	fakePEM := "-----BEGIN RSA PRIVATE KEY-----\nMIIEowIBAAKCAQEAnFakeKeyBody123456\n-----END RSA PRIVATE KEY-----"
	fakeEmail := "alice.dev@example.com"
	fakePhone := "13812345678"
	fakeCard := "4532-0151-1283-0366" // Luhn-valid synthetic test card
	gitSHA := "d7b04d920de248db591cdfcc45447d2676fd1a20"
	uuid := "4ceb22cb-1391-4636-8be1-9f97f212b496"
	filePath := "internal/insights/redact.go:42"

	input := strings.Join([]string{
		"key=" + fakeOpenAI,
		"gh=" + fakeGH,
		"Authorization: Bearer super_secret_token_987654321",
		"jwt=" + fakeJWT,
		fakePEM,
		"password=MySuperSecretValue!",
		"contact=" + fakeEmail,
		"mobile=" + fakePhone,
		"card=" + fakeCard,
		"commit=" + gitSHA,
		"session=" + uuid,
		"file=" + filePath,
	}, "\n")

	redacted, hits := RedactText(input)
	if hits < 8 {
		t.Fatalf("expected >=8 redaction hits, got %d\noutput:\n%s", hits, redacted)
	}
	for _, secret := range []string{fakeOpenAI, fakeGH, fakeJWT, "MIIEowIBAAKCAQEAnFakeKeyBody123456", "super_secret_token_987654321", "MySuperSecretValue!", fakeEmail, fakePhone, fakeCard} {
		if strings.Contains(redacted, secret) {
			t.Fatalf("raw secret %q leaked into redacted output:\n%s", secret, redacted)
		}
	}
	for _, keep := range []string{gitSHA, uuid, filePath} {
		if !strings.Contains(redacted, keep) {
			t.Fatalf("technical identifier %q was unexpectedly altered:\n%s", keep, redacted)
		}
	}

	// Verify BuildRedactedSamplePack scrubs error snippets and counts hits.
	now := time.Date(2026, 12, 10, 15, 0, 0, 0, time.UTC)
	idx := Index{
		Version: indexSchemaVersion,
		Files: map[string]fileEntry{
			"/tmp/s1.jsonl": {
				Path:  "/tmp/s1.jsonl",
				Agent: "codex",
				Summary: SessionSummary{
					SessionID:       "s-friction",
					Agent:           "codex",
					Project:         "gtmux",
					FirstAt:         now.Add(-2 * time.Hour).Unix(),
					LastAt:          now.Add(-1 * time.Hour).Unix(),
					PromptCount:     5,
					TurnCount:       14,
					CorrectionCount: 3,
					FrictionScore:   65,
					FrictionReasons: []string{"bash error loop"},
					Tools: map[string]ToolAccum{
						"Bash": {Calls: 6, Errors: 4, Loops: 1, TopError: "auth failed for " + fakeEmail + " token=" + fakeOpenAI},
					},
				},
			},
		},
	}
	pack := BuildRedactedSamplePack(idx, ReviewOptions{Now: now, Days: 30})
	if pack.RedactedHits == 0 {
		t.Fatalf("expected pack.RedactedHits > 0")
	}
	if len(pack.Samples) != 1 {
		t.Fatalf("expected 1 sample, got %d", len(pack.Samples))
	}
	for _, errLine := range pack.Samples[0].TopToolErrors {
		if strings.Contains(errLine, fakeEmail) || strings.Contains(errLine, fakeOpenAI) {
			t.Fatalf("secret leaked in sample tool error: %q", errLine)
		}
	}
}

func TestINS2_002_OptInReviewPersistenceFallbackAndKBSavedMarker(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	dir := t.TempDir()
	now := time.Date(2026, 12, 10, 16, 0, 0, 0, time.UTC)
	idx := Index{
		Version: indexSchemaVersion,
		Files: map[string]fileEntry{
			"/tmp/a.jsonl": {
				Path:  "/tmp/a.jsonl",
				Agent: "codex",
				Summary: SessionSummary{
					SessionID:       "s-grounded",
					Agent:           "codex",
					Project:         "gtmux",
					FirstAt:         now.Add(-4 * time.Hour).Unix(),
					LastAt:          now.Add(-3 * time.Hour).Unix(),
					PromptCount:     4,
					TurnCount:       6,
					CorrectionCount: 0,
					InputTokens:     2000,
					CachedTokens:    8000,
					OutputTokens:    1200,
					Buckets: map[string]PromptBucketAccum{
						BucketGrounded: {Prompts: 4, Corrections: 0, Turns: 6},
					},
					Skills: map[string]int{"/openspec-apply": 2},
				},
			},
			"/tmp/b.jsonl": {
				Path:  "/tmp/b.jsonl",
				Agent: "claude",
				Summary: SessionSummary{
					SessionID:       "s-vague",
					Agent:           "claude",
					Project:         "gtmux",
					FirstAt:         now.Add(-2 * time.Hour).Unix(),
					LastAt:          now.Add(-1 * time.Hour).Unix(),
					PromptCount:     5,
					TurnCount:       20,
					CorrectionCount: 3,
					FrictionScore:   70,
					FrictionReasons: []string{"rework>=3", "tool_loop"},
					Buckets: map[string]PromptBucketAccum{
						BucketShortVague: {Prompts: 5, Corrections: 3, Turns: 20},
					},
					Tools: map[string]ToolAccum{
						"Bash": {Calls: 8, Errors: 5, Loops: 1, TopError: "command not found: foo"},
					},
				},
			},
		},
	}

	// Verify before first run LoadLatestReview returns nil, nil.
	if prev, err := LoadLatestReview(dir); err != nil || prev != nil {
		t.Fatalf("expected nil review initially, got %+v err=%v", prev, err)
	}

	// Failing custom runner falls back cleanly to deterministic engine.
	rev, err := GenerateReview(dir, idx, ReviewOptions{
		Now:             now,
		Days:            30,
		InstalledSkills: []string{"/openspec-apply", "/unused-a", "/unused-b", "/unused-c"},
		Runner: func(RedactedSamplePack) (ReviewReport, error) {
			return ReviewReport{}, errors.New("runner offline")
		},
	})
	if err != nil {
		t.Fatalf("GenerateReview failed: %v", err)
	}
	if rev.Engine != "deterministic" {
		t.Fatalf("engine = %q, want deterministic fallback", rev.Engine)
	}
	if len(rev.Strengths) == 0 || len(rev.Improvements) == 0 || len(rev.Recommendations) == 0 {
		t.Fatalf("expected non-empty 3-column review: %+v", rev)
	}

	// Reload from disk.
	loaded, err := LoadLatestReview(dir)
	if err != nil || loaded == nil {
		t.Fatalf("LoadLatestReview failed: loaded=%v err=%v", loaded, err)
	}
	if loaded.ID != rev.ID || len(loaded.Recommendations) != len(rev.Recommendations) {
		t.Fatalf("reloaded review mismatch: got %+v want %+v", loaded, rev)
	}

	// Mark first recommendation saved and confirm persistence.
	recID := loaded.Recommendations[0].ID
	ok, err := MarkRecommendationSaved(dir, loaded.ID, recID)
	if err != nil || !ok {
		t.Fatalf("MarkRecommendationSaved failed: ok=%v err=%v", ok, err)
	}
	reloaded, err := LoadLatestReview(dir)
	if err != nil || reloaded == nil || !reloaded.Recommendations[0].SavedToKB {
		t.Fatalf("expected recommendation %q SavedToKB=true after reload, got %+v", recID, reloaded)
	}

	// Custom runner hook succeeds when provided.
	customRev, err := GenerateReview(dir, idx, ReviewOptions{
		Now:  now.Add(time.Minute),
		Days: 30,
		Runner: func(pack RedactedSamplePack) (ReviewReport, error) {
			return ReviewReport{
				Engine:    "local-model",
				Headline:  "Custom coaching summary for alice@example.com",
				Strengths: []ReviewItem{{Title: "Custom strength", Detail: "Solid", Metric: "ok"}},
			}, nil
		},
	})
	if err != nil {
		t.Fatalf("custom runner GenerateReview failed: %v", err)
	}
	if customRev.Engine != "local-model" {
		t.Fatalf("engine = %q, want local-model", customRev.Engine)
	}
	if strings.Contains(customRev.Headline, "alice@example.com") {
		t.Fatalf("final redaction pass did not mask email in custom headline: %q", customRev.Headline)
	}
}

func TestINS2_003_CursorAndGeminiPureGoIncrementalAdapters(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	storeDir := filepath.Join(tmp, "insights")
	now := time.Date(2026, 12, 10, 14, 0, 0, 0, time.UTC)

	// 1. Cursor agent-transcripts JSONL fixture.
	cursorFile := filepath.Join(tmp, ".cursor", "projects", "Users-dev-work-gtmux", "agent-transcripts", "c-sess-1", "c-sess-1.jsonl")
	if err := os.MkdirAll(filepath.Dir(cursorFile), 0o755); err != nil {
		t.Fatal(err)
	}
	ts1 := now.Add(-40 * time.Minute).Format(time.RFC3339)
	ts2 := now.Add(-35 * time.Minute).Format(time.RFC3339)
	cursorChunk1 := `{"role":"user","timestamp":"` + ts1 + `","message":{"content":[{"type":"text","text":"Inspect internal/insights/store.go and add Cursor support"}]}}` + "\n" +
		`{"role":"assistant","timestamp":"` + ts1 + `","message":{"usage":{"input_tokens":800,"cache_read_input_tokens":2200,"output_tokens":300},"content":[{"type":"tool_use","id":"tc1","name":"Bash","input":{"command":"go test ./..."}},{"type":"text","text":"Running tests"}]}}` + "\n" +
		`{"role":"user","timestamp":"` + ts1 + `","message":{"content":[{"type":"tool_result","tool_use_id":"tc1","is_error":true,"content":"exit status 1: build failed"}]}}` + "\n"
	if err := os.WriteFile(cursorFile, []byte(cursorChunk1), 0o600); err != nil {
		t.Fatal(err)
	}

	// 2. Gemini CLI session JSON + .project_root fixture.
	geminiProjDir := filepath.Join(tmp, ".gemini", "tmp", "proj-hash-1")
	geminiFile := filepath.Join(geminiProjDir, "chats", "session-g1.json")
	if err := os.MkdirAll(filepath.Dir(geminiFile), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(geminiProjDir, ".project_root"), []byte("/work/my-gemini-app\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	geminiJSON := `{
  "sessionId": "g-sess-1",
  "messages": [
    {"type":"user","timestamp":"` + ts1 + `","content":"Check cmd/gtmux/main.go and run /code-review"},
    {"type":"gemini","timestamp":"` + ts2 + `","content":"Done checking.","tokens":{"input":1200,"cached":400,"output":250,"thought":50},"toolCalls":[
      {"id":"g1","name":"run_shell_command","status":"error","resultDisplay":"permission denied"},
      {"id":"g2","name":"run_shell_command","status":"success","resultDisplay":"ok"}
    ]}
  ]
}`
	if err := os.WriteFile(geminiFile, []byte(geminiJSON), 0o600); err != nil {
		t.Fatal(err)
	}

	roots := []Root{
		{Agent: "cursor", Glob: filepath.Join(tmp, ".cursor", "projects", "*", "agent-transcripts", "*", "*.jsonl")},
		{Agent: "gemini", Glob: filepath.Join(tmp, ".gemini", "tmp", "*", "chats", "session-*.json")},
	}

	res1, err := Sync(storeDir, SyncOptions{Now: now, Roots: roots})
	if err != nil {
		t.Fatalf("first Sync failed: %v", err)
	}
	if res1.FilesScanned != 2 {
		t.Fatalf("first Sync scanned %d files, want 2", res1.FilesScanned)
	}

	// Unchanged pass scans 0 files.
	resNoop, err := Sync(storeDir, SyncOptions{Now: now.Add(time.Second), Roots: roots})
	if err != nil || resNoop.FilesScanned != 0 {
		t.Fatalf("noop Sync scanned %d files err=%v, want 0", resNoop.FilesScanned, err)
	}

	// Append a second turn to Cursor JSONL and verify incremental resume.
	f, err := os.OpenFile(cursorFile, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.WriteString(`{"role":"user","timestamp":"` + ts2 + `","message":{"content":"No, fix the import error in store.go instead"}}` + "\n" +
		`{"role":"assistant","timestamp":"` + ts2 + `","message":{"content":[{"type":"text","text":"Fixed!"}]}}` + "\n")
	_ = f.Close()

	res2, err := Sync(storeDir, SyncOptions{Now: now.Add(2 * time.Second), Roots: roots})
	if err != nil {
		t.Fatalf("second Sync failed: %v", err)
	}
	if res2.FilesScanned != 1 {
		t.Fatalf("incremental Sync scanned %d files, want 1 (cursor only)", res2.FilesScanned)
	}

	idx, sz, err := LoadIndex(storeDir)
	if err != nil {
		t.Fatal(err)
	}
	rep := BuildReport(idx, sz, QueryOptions{Now: now, Days: 30})
	if rep.Summary.Sessions != 2 {
		t.Fatalf("sessions = %d, want 2 (cursor + gemini)", rep.Summary.Sessions)
	}
	if rep.Summary.Prompts != 3 {
		t.Fatalf("prompts = %d, want 3 (2 cursor + 1 gemini)", rep.Summary.Prompts)
	}

	agents := map[string]AgentShare{}
	for _, a := range rep.Agents {
		agents[a.Agent] = a
	}
	if agents["cursor"].Prompts != 2 || agents["gemini"].Prompts != 1 {
		t.Fatalf("unexpected agent shares: %+v", agents)
	}
	foundGeminiProj := false
	for _, p := range rep.Projects {
		if p.Project == "my-gemini-app" {
			foundGeminiProj = true
		}
	}
	if !foundGeminiProj {
		t.Fatalf("expected Gemini .project_root project my-gemini-app in %+v", rep.Projects)
	}
}
