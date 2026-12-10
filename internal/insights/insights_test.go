package insights

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/chenchaoyi/gtmux/internal/mine"
)

func writeLines(t *testing.T, path string, lines []string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	var out string
	for _, l := range lines {
		out += l + "\n"
	}
	if err := os.WriteFile(path, []byte(out), 0o600); err != nil {
		t.Fatal(err)
	}
}

func appendLines(t *testing.T, path string, lines []string) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	for _, l := range lines {
		if _, err := f.WriteString(l + "\n"); err != nil {
			t.Fatal(err)
		}
	}
}

func TestINS001_IncrementalScanNoiseSubtractionTruncationAndPruning(t *testing.T) {
	tmp := t.TempDir()
	storeDir := filepath.Join(tmp, "insights")
	claudePath := filepath.Join(tmp, "claude", "proj", "sess-c1.jsonl")
	codexPath := filepath.Join(tmp, "codex", "2026", "12", "10", "rollout-1.jsonl")
	agyPath := filepath.Join(tmp, "agy", "conv-a1", ".system_generated", "logs", "transcript.jsonl")

	now := time.Date(2026, 12, 10, 15, 0, 0, 0, time.UTC)
	ts1 := now.Add(-2 * time.Hour).Format(time.RFC3339)
	ts2 := now.Add(-1 * time.Hour).Format(time.RFC3339)
	ts3 := now.Add(-30 * time.Minute).Format(time.RFC3339)

	machineHeads := mine.HeadsFromSendSummaries([]string{"delivered: auto-dispatched check"})

	writeLines(t, claudePath, []string{
		fmt.Sprintf(`{"type":"user","sessionId":"sess-c1","cwd":"/work/gtmux","timestamp":"%s","message":{"content":"Fix internal/app/app.go build error"}}`, ts1),
		fmt.Sprintf(`{"type":"assistant","sessionId":"sess-c1","timestamp":"%s","message":{"usage":{"input_tokens":1000,"cache_read_input_tokens":4000,"output_tokens":300},"content":[{"type":"tool_use","id":"t1","name":"Read","input":{"path":"/home/.agents/skills/code-review/SKILL.md"}},{"type":"text","text":"Checking file."}]}}`, ts1),
		fmt.Sprintf(`{"type":"user","sessionId":"sess-c1","timestamp":"%s","message":{"content":[{"type":"tool_result","tool_use_id":"t1","content":"ok"}]}}`, ts1),
		// Machine-injected send and wake line must be excluded.
		fmt.Sprintf(`{"type":"user","sessionId":"sess-c1","timestamp":"%s","message":{"content":"auto-dispatched check"}}`, ts1),
		fmt.Sprintf(`{"type":"user","sessionId":"sess-c1","timestamp":"%s","message":{"content":"» gtmux·unread │ 3 unconsumed"}}`, ts1),
	})

	writeLines(t, codexPath, []string{
		fmt.Sprintf(`{"timestamp":"%s","type":"session_meta","payload":{"id":"sess-x1","cwd":"/work/web"}}`, ts1),
		fmt.Sprintf(`{"timestamp":"%s","type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"<environment_context>hidden</environment_context>"}]}}`, ts1),
		fmt.Sprintf(`{"timestamp":"%s","type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"fix it"}]}}`, ts1),
		fmt.Sprintf(`{"timestamp":"%s","type":"response_item","payload":{"type":"message","role":"assistant","content":[{"type":"output_text","text":"Done."}]}}`, ts1),
		fmt.Sprintf(`{"timestamp":"%s","type":"event_msg","payload":{"type":"token_count","info":{"total_token_usage":{"input_tokens":5000,"cached_input_tokens":3000,"output_tokens":400}}}}`, ts1),
	})

	writeLines(t, agyPath, []string{
		fmt.Sprintf(`{"source":"USER_EXPLICIT","type":"USER_INPUT","created_at":"%s","content":"<USER_REQUEST>\n/openspec-propose add insights\n</USER_REQUEST>"}`, ts2),
		fmt.Sprintf(`{"source":"MODEL","type":"PLANNER_RESPONSE","status":"DONE","created_at":"%s","input_tokens":800,"cached_tokens":200,"output_tokens":150,"content":"Drafting proposal."}`, ts2),
	})

	roots := []Root{
		{Agent: "claude", Dir: filepath.Join(tmp, "claude"), Glob: filepath.Join("*", "*.jsonl")},
		{Agent: "codex", Dir: filepath.Join(tmp, "codex"), Glob: filepath.Join("*", "*", "*", "*.jsonl")},
		{Agent: "agy", Dir: filepath.Join(tmp, "agy"), Glob: filepath.Join("*", ".system_generated", "logs", "transcript.jsonl")},
	}

	res1, err := Sync(storeDir, SyncOptions{Now: now, Roots: roots, MachineHeads: machineHeads})
	if err != nil {
		t.Fatalf("first sync failed: %v", err)
	}
	if res1.FilesScanned != 3 || res1.TotalFiles != 3 {
		t.Fatalf("first sync = %+v, want 3 files scanned", res1)
	}

	// Second sync with unchanged files is a pure no-op.
	resNoop, err := Sync(storeDir, SyncOptions{Now: now, Roots: roots, MachineHeads: machineHeads})
	if err != nil {
		t.Fatalf("noop sync failed: %v", err)
	}
	if resNoop.FilesScanned != 0 || resNoop.BytesRead != 0 {
		t.Fatalf("noop sync re-read data: %+v", resNoop)
	}

	// Append a correction turn to Codex and verify incremental offset advancement.
	appendLines(t, codexPath, []string{
		fmt.Sprintf(`{"timestamp":"%s","type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"不对，重新做"}]}}`, ts3),
	})
	res2, err := Sync(storeDir, SyncOptions{Now: now, Roots: roots, MachineHeads: machineHeads})
	if err != nil {
		t.Fatalf("incremental sync failed: %v", err)
	}
	if res2.FilesScanned != 1 {
		t.Fatalf("incremental sync scanned %d files, want 1", res2.FilesScanned)
	}

	idx, _, err := LoadIndex(storeDir)
	if err != nil {
		t.Fatal(err)
	}
	cEntry := idx.Files[filepath.Clean(claudePath)].Summary
	if cEntry.PromptCount != 1 {
		t.Fatalf("claude prompts = %d, want 1 (machine send & wake excluded)", cEntry.PromptCount)
	}
	if cEntry.Skills["code-review"] != 1 {
		t.Fatalf("claude skills = %+v, want code-review=1", cEntry.Skills)
	}
	xEntry := idx.Files[filepath.Clean(codexPath)].Summary
	if xEntry.PromptCount != 2 || xEntry.CorrectionCount != 1 {
		t.Fatalf("codex summary = prompts:%d corrections:%d, want 2/1", xEntry.PromptCount, xEntry.CorrectionCount)
	}
	aEntry := idx.Files[filepath.Clean(agyPath)].Summary
	if aEntry.Skills["openspec-propose"] != 1 {
		t.Fatalf("agy skills = %+v, want openspec-propose=1", aEntry.Skills)
	}

	// Truncate Claude log and ensure reset + rescan succeeds cleanly.
	writeLines(t, claudePath, []string{
		fmt.Sprintf(`{"type":"user","sessionId":"sess-c1","cwd":"/work/gtmux","timestamp":"%s","message":{"content":"Short check"}}`, ts3),
	})
	if _, err := Sync(storeDir, SyncOptions{Now: now, Roots: roots, MachineHeads: machineHeads}); err != nil {
		t.Fatal(err)
	}
	idx, _, _ = LoadIndex(storeDir)
	if got := idx.Files[filepath.Clean(claudePath)].Summary.PromptCount; got != 1 {
		t.Fatalf("after truncation prompt count = %d, want 1", got)
	}

	// Delete Agy file and ensure it is pruned from the ledger.
	_ = os.Remove(agyPath)
	resPrune, err := Sync(storeDir, SyncOptions{Now: now, Roots: roots, MachineHeads: machineHeads})
	if err != nil {
		t.Fatal(err)
	}
	if resPrune.PrunedFiles != 1 || resPrune.TotalFiles != 2 {
		t.Fatalf("prune sync = %+v, want pruned=1 total=2", resPrune)
	}
}

func TestINS002_AggregatorKPIsHeatmapSkillsDormantToolsAndFriction(t *testing.T) {
	now := time.Date(2026, 12, 10, 16, 0, 0, 0, time.UTC)
	idx := Index{
		Version:    indexSchemaVersion,
		LastSyncAt: now.Unix(),
		Files: map[string]fileEntry{
			"/a": {
				Agent: "claude",
				Summary: SessionSummary{
					SessionID:       "s1",
					Agent:           "claude",
					Project:         "gtmux",
					SourcePath:      "/a",
					FirstAt:         now.Add(-2 * time.Hour).Unix(),
					LastAt:          now.Add(-1 * time.Hour).Unix(),
					PromptCount:     5,
					TurnCount:       10,
					CorrectionCount: 0,
					InputTokens:     2000,
					CachedTokens:    8000,
					OutputTokens:    1000,
					HourBins:        map[string]int{"3:15": 5},
					Buckets: map[string]PromptBucketAccum{
						BucketGrounded: {Prompts: 5, Corrections: 0, Turns: 10},
					},
					Skills: map[string]int{"openspec-propose": 2},
					Tools: map[string]ToolAccum{
						"read_file": {Calls: 10, Errors: 0},
					},
					FrictionScore: 0,
				},
			},
			"/b": {
				Agent: "codex",
				Summary: SessionSummary{
					SessionID:       "s2",
					Agent:           "codex",
					Project:         "gtmux",
					SourcePath:      "/b",
					FirstAt:         now.Add(-3 * time.Hour).Unix(),
					LastAt:          now.Add(-30 * time.Minute).Unix(),
					PromptCount:     4,
					TurnCount:       16,
					CorrectionCount: 2,
					InputTokens:     4000,
					CachedTokens:    6000,
					OutputTokens:    2000,
					HourBins:        map[string]int{"5:23": 4}, // Sat 23:00 (weekend + late night)
					Buckets: map[string]PromptBucketAccum{
						BucketShortVague: {Prompts: 4, Corrections: 2, Turns: 16},
					},
					Skills: map[string]int{"ee-code": 1},
					Tools: map[string]ToolAccum{
						"edit_file": {Calls: 6, Errors: 4, MaxStreak: 3, Loops: 1, TopError: "target not found"},
					},
					FrictionScore:   65,
					FrictionReasons: []string{"tool_loop:1", "high_rework:50%"},
				},
			},
			"/old": {
				Agent: "agy",
				Summary: SessionSummary{
					SessionID:   "s-old",
					Agent:       "agy",
					Project:     "legacy",
					FirstAt:     now.Add(-45 * 24 * time.Hour).Unix(),
					LastAt:      now.Add(-45 * 24 * time.Hour).Unix(),
					PromptCount: 3,
					TurnCount:   6,
				},
			},
		},
	}

	rep := BuildReport(idx, 1024, QueryOptions{
		Now:             now,
		Days:            30,
		InstalledSkills: []string{"openspec-propose", "ee-code", "unused-skill"},
	})

	if rep.Summary.Sessions != 2 || rep.Summary.Prompts != 9 || rep.Summary.HighFrictionCount != 1 {
		t.Fatalf("summary = %+v, want 2 sessions, 9 prompts, 1 high friction", rep.Summary)
	}
	if rep.Summary.CacheHitRate < 0.69 || rep.Summary.CacheHitRate > 0.71 {
		t.Fatalf("cache hit rate = %.3f, want ~0.700", rep.Summary.CacheHitRate)
	}
	if rep.Heatmap.MaxCell != 5 || rep.Heatmap.Grid[3][15] != 5 || rep.Heatmap.Grid[5][23] != 4 {
		t.Fatalf("heatmap unexpected: max=%d [3][15]=%d [5][23]=%d", rep.Heatmap.MaxCell, rep.Heatmap.Grid[3][15], rep.Heatmap.Grid[5][23])
	}
	if rep.Heatmap.LateNightPct < 0.44 || rep.Heatmap.WeekendPct < 0.44 {
		t.Fatalf("lateNight=%.2f weekend=%.2f, want ~0.44", rep.Heatmap.LateNightPct, rep.Heatmap.WeekendPct)
	}
	if len(rep.DormantSkills) != 1 || rep.DormantSkills[0].Name != "unused-skill" {
		t.Fatalf("dormant skills = %+v, want [unused-skill]", rep.DormantSkills)
	}
	if len(rep.Tools) < 1 || rep.Tools[0].Tool != "edit_file" || rep.Tools[0].Loops != 1 {
		t.Fatalf("top friction tool = %+v, want edit_file with 1 loop", rep.Tools)
	}
	if len(rep.Friction) != 1 || rep.Friction[0].SessionID != "s2" {
		t.Fatalf("friction sessions = %+v, want [s2]", rep.Friction)
	}
	if rep.PromptFinding == "" {
		t.Fatalf("expected quantitative prompt finding comparing grounded vs short_vague")
	}

	// Agent filter isolates claude only.
	repClaude := BuildReport(idx, 1024, QueryOptions{Now: now, Days: 30, Agent: "claude", InstalledSkills: []string{}})
	if repClaude.Summary.Sessions != 1 || repClaude.Summary.Prompts != 5 {
		t.Fatalf("filtered claude summary = %+v", repClaude.Summary)
	}

	// All-time (days=0) includes s-old.
	allSess := ListSessions(idx, QueryOptions{Now: now, Days: 0})
	if allSess.Total != 3 {
		t.Fatalf("all-time sessions total = %d, want 3", allSess.Total)
	}
}

func TestSWK002_InsightsExcludesSystemWakesPreservesWorkspaceMessages(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	storeDir := filepath.Join(tmp, "insights")
	now := time.Date(2026, 12, 10, 16, 0, 0, 0, time.UTC)
	ts := now.Add(-10 * time.Minute).Format(time.RFC3339)

	logPath := filepath.Join(tmp, "agy", "brain", "hq-conv", ".system_generated", "logs", "transcript.jsonl")
	if err := os.MkdirAll(filepath.Dir(logPath), 0o755); err != nil {
		t.Fatal(err)
	}
	lines := []string{
		`{"source":"USER_EXPLICIT","type":"USER_INPUT","created_at":"` + ts + `","content":"<USER_REQUEST>\n» · gtmux·tick workspace reconciliation | pending:3 · #8a8bd9\n</USER_REQUEST>"}`,
		`{"source":"MODEL","type":"PLANNER_RESPONSE","created_at":"` + ts + `","content":"Reconciled."}`,
		`{"source":"USER_EXPLICIT","type":"USER_INPUT","created_at":"` + ts + `","content":"<USER_REQUEST>\n» gtmux·startup │ your first turn\n</USER_REQUEST>"}`,
		`{"source":"MODEL","type":"PLANNER_RESPONSE","created_at":"` + ts + `","content":"Ready."}`,
		`{"source":"USER_EXPLICIT","type":"USER_INPUT","created_at":"` + ts + `","content":"<USER_REQUEST>\n[CONTROL gtmux:self-rotate] ctx 80%\n</USER_REQUEST>"}`,
		`{"source":"MODEL","type":"PLANNER_RESPONSE","created_at":"` + ts + `","content":"Rotating."}`,
		`{"source":"USER_EXPLICIT","type":"USER_INPUT","created_at":"` + ts + `","content":"<USER_REQUEST>\n[gtmux workspace message m1; matter auth]\nFix internal/app/turnsender.go\n</USER_REQUEST>"}`,
		`{"source":"MODEL","type":"PLANNER_RESPONSE","created_at":"` + ts + `","content":"Fixed."}`,
		`{"source":"USER_EXPLICIT","type":"USER_INPUT","created_at":"` + ts + `","content":"<USER_REQUEST>\n我睡觉了，你跟进整体工作\n</USER_REQUEST>"}`,
		`{"source":"MODEL","type":"PLANNER_RESPONSE","created_at":"` + ts + `","content":"收到。"}`,
	}
	if err := os.WriteFile(logPath, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	roots := []Root{{Agent: "agy", Glob: filepath.Join(tmp, "agy", "brain", "*", ".system_generated", "logs", "transcript.jsonl")}}
	if _, err := Sync(storeDir, SyncOptions{Now: now, Roots: roots}); err != nil {
		t.Fatalf("Sync failed: %v", err)
	}
	idx, sz, err := LoadIndex(storeDir)
	if err != nil {
		t.Fatal(err)
	}
	rep := BuildReport(idx, sz, QueryOptions{Now: now, Days: 30, InstalledSkills: []string{}})
	if rep.Summary.Prompts != 2 {
		t.Fatalf("Summary.Prompts = %d, want 2 (1 workspace message + 1 direct human; 3 system wakes excluded)", rep.Summary.Prompts)
	}
	// Verify unwrapped workspace message with file path landed in grounded bucket.
	groundedCount := 0
	for _, b := range rep.PromptBuckets {
		if b.ID == BucketGrounded {
			groundedCount = b.Prompts
		}
	}
	if groundedCount != 1 {
		t.Fatalf("grounded bucket prompts = %d, want 1 (unwrapped workspace message)", groundedCount)
	}
}
