package insights

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/chenchaoyi/gtmux/internal/i18n"
)

func TestW2H001_SchemaV2InvalidatesStaleLedgerAndFiltersSkillNoise(t *testing.T) {
	tmp := t.TempDir()
	storeDir := filepath.Join(tmp, "insights")
	if err := os.MkdirAll(storeDir, 0o700); err != nil {
		t.Fatal(err)
	}
	// Seed a stale v1 index containing legacy RUN_ID skill noise and a stale prompt count.
	stale := Index{
		Version:    1,
		LastSyncAt: 1000,
		Files: map[string]fileEntry{
			"/legacy/fake.jsonl": {
				Summary: SessionSummary{
					SessionID:   "legacy-1",
					Agent:       "agy",
					PromptCount: 99,
					Skills:      map[string]int{"RUN_ID": 6, "id": 3},
				},
			},
		},
	}
	raw, err := json.Marshal(stale)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(indexPath(storeDir), raw, 0o600); err != nil {
		t.Fatal(err)
	}

	// Loading the v1 index must discard stale entries and reset to schema v2.
	loaded, _, err := LoadIndex(storeDir)
	if err != nil {
		t.Fatalf("LoadIndex: %v", err)
	}
	if loaded.Version != indexSchemaVersion || indexSchemaVersion < 2 {
		t.Fatalf("expected indexSchemaVersion >= 2, got loaded=%d const=%d", loaded.Version, indexSchemaVersion)
	}
	if len(loaded.Files) != 0 {
		t.Fatalf("expected stale v1 entries to be cleared on load, got %d", len(loaded.Files))
	}

	// Verify skill extraction ignores shell variables and code blocks while retaining real skills.
	now := time.Now().UTC()
	ts := now.Format(time.RFC3339)
	claudeLog := filepath.Join(tmp, "claude", "sess-noise.jsonl")
	if err := os.MkdirAll(filepath.Dir(claudeLog), 0o755); err != nil {
		t.Fatal(err)
	}
	lines := []string{
		`{"type":"user","timestamp":"` + ts + `","sessionId":"s-noise","cwd":"/work/gtmux","message":{"role":"user","content":"Check $code and $hammer and $id and $RUN_ID in prose, plus ` + "`$not-a-skill`" + ` and\n` + "```sh\\necho $also-in-code\\n```" + `\nThen invoke $openspec-propose to draft the spec"}}`,
		`{"type":"assistant","timestamp":"` + ts + `","message":{"role":"assistant","content":[{"type":"tool_use","id":"t1","name":"read_file","input":{"path":"/Users/dev/.agents/skills/playwright/SKILL.md"}},{"type":"tool_use","id":"t2","name":"skill","input":{"name":"code-review-expert"}}]}}`,
		`{"type":"user","timestamp":"` + ts + `","sessionId":"s-noise","cwd":"/work/gtmux","message":{"role":"user","content":"/id should not count as a skill"}}`,
		`{"type":"user","timestamp":"` + ts + `","sessionId":"s-noise","cwd":"/work/gtmux","message":{"role":"user","content":"/openspec-apply apply the tasks"}}`,
		`{"type":"user","timestamp":"` + ts + `","sessionId":"s-noise","cwd":"/work/gtmux","message":{"role":"user","content":"» · gtmux·tick workspace reconciliation | pending:1"}}`,
	}
	if err := os.WriteFile(claudeLog, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := Sync(storeDir, SyncOptions{Roots: []Root{{Agent: "claude", Glob: claudeLog}}}); err != nil {
		t.Fatalf("Sync: %v", err)
	}
	idx, sz, err := LoadIndex(storeDir)
	if err != nil {
		t.Fatalf("LoadIndex after sync: %v", err)
	}
	rep := BuildReport(idx, sz, QueryOptions{Days: 30, Now: now.Add(time.Minute), InstalledSkills: []string{"playwright", "openspec-propose", "code-review-expert"}})
	gotSkills := map[string]int{}
	for _, sk := range rep.Skills {
		gotSkills[sk.Name] = sk.Invocations
	}
	for _, forbidden := range []string{"code", "hammer", "id", "RUN_ID", "not-a-skill", "also-in-code"} {
		if gotSkills[forbidden] != 0 {
			t.Errorf("unexpected false-positive skill %q count=%d (all=%v)", forbidden, gotSkills[forbidden], gotSkills)
		}
	}
	for _, expected := range []string{"openspec-propose", "playwright", "code-review-expert", "openspec-apply"} {
		if gotSkills[expected] < 1 {
			t.Errorf("expected real skill %q to be recorded, got skills=%v", expected, gotSkills)
		}
	}
	// System wake prompt must not be counted as a human prompt.
	if rep.Summary.Prompts != 3 {
		t.Errorf("expected 3 real human prompts (excluding system wake), got %d", rep.Summary.Prompts)
	}
}

func TestW2H001_DeterministicReviewLocalizesBilingual(t *testing.T) {
	now := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	idx := Index{
		Version: indexSchemaVersion,
		Files: map[string]fileEntry{
			"/s1.jsonl": {
				Summary: SessionSummary{
					SessionID:       "s1",
					Agent:           "claude",
					Project:         "gtmux",
					FirstAt:         now.Add(-2 * time.Hour).Unix(),
					LastAt:          now.Add(-time.Hour).Unix(),
					PromptCount:     6,
					TurnCount:       20,
					CorrectionCount: 2,
					InputTokens:     10000,
					CachedTokens:    8000,
					OutputTokens:    1500,
					Buckets: map[string]PromptBucketAccum{
						BucketGrounded:   {Prompts: 3, Turns: 6, Corrections: 0},
						BucketShortVague: {Prompts: 3, Turns: 14, Corrections: 2},
					},
					Skills: map[string]int{"openspec-propose": 3},
					Tools: map[string]ToolAccum{
						"run_command": {Calls: 12, Errors: 5, Loops: 1, TopError: "exit status 1"},
					},
					HourBins: map[string]int{"0:23": 4, "0:10": 2},
				},
			},
		},
	}

	origLang := i18n.Lang()
	defer i18n.SetLang(origLang)

	i18n.SetLang("en")
	enRev, err := GenerateReview(t.TempDir(), idx, ReviewOptions{
		Days:            30,
		Now:             now,
		InstalledSkills: []string{"openspec-propose", "dormant-a", "dormant-b", "dormant-c"},
	})
	if err != nil {
		t.Fatalf("GenerateReview(en): %v", err)
	}
	if !strings.Contains(enRev.Headline, "Reviewed 1 sessions") {
		t.Errorf("expected English headline, got %q", enRev.Headline)
	}
	if len(enRev.Strengths) == 0 || len(enRev.Improvements) == 0 || len(enRev.Recommendations) == 0 {
		t.Fatalf("expected non-empty English 3-column review: %+v", enRev)
	}

	i18n.SetLang("zh")
	zhRev, err := GenerateReview(t.TempDir(), idx, ReviewOptions{
		Days:            30,
		Now:             now,
		InstalledSkills: []string{"openspec-propose", "dormant-a", "dormant-b", "dormant-c"},
	})
	if err != nil {
		t.Fatalf("GenerateReview(zh): %v", err)
	}
	if !strings.Contains(zhRev.Headline, "已复盘 1 个会话") {
		t.Errorf("expected Chinese headline, got %q", zhRev.Headline)
	}
	for _, s := range zhRev.Strengths {
		if strings.Contains(s.Title, "Strong prompt cache") || strings.Contains(s.Title, "File-grounded") {
			t.Errorf("expected Chinese strength title, got %q", s.Title)
		}
	}
	for _, imp := range zhRev.Improvements {
		if strings.Contains(imp.Title, "Short under-specified") || strings.Contains(imp.Title, "Recurring") {
			t.Errorf("expected Chinese improvement title, got %q", imp.Title)
		}
	}
	for _, rec := range zhRev.Recommendations {
		if strings.Contains(rec.Title, "Lead prompts") || strings.Contains(rec.Title, "Codify preflight") {
			t.Errorf("expected Chinese recommendation title, got %q", rec.Title)
		}
	}
}
