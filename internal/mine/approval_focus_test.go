package mine

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func writeSynthClaudeLog(t *testing.T, dir, project, name string, records []map[string]any) string {
	t.Helper()
	pdir := filepath.Join(dir, project)
	if err := os.MkdirAll(pdir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(pdir, name)
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	for _, r := range records {
		b, err := json.Marshal(r)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.Write(append(b, '\n')); err != nil {
			t.Fatal(err)
		}
	}
	return path
}

func TestPHP4001_PositiveApprovalPrecedenceAndProjectFocus(t *testing.T) {
	now := time.Unix(1_760_000_000, 0)
	ts := func(offsetSec int64) string {
		return time.Unix(now.Unix()+offsetSec, 0).UTC().Format(time.RFC3339)
	}

	logRoot := t.TempDir()
	ledgerDir := t.TempDir()

	writeSynthClaudeLog(t, logRoot, "proj-alpha", "s1.jsonl", []map[string]any{
		{"type": "assistant", "sessionId": "s1", "cwd": "/work/alpha", "uuid": "a1", "timestamp": ts(-300), "message": map[string]any{"content": "Here is a compact bullet summary."}},
		// Generic short acknowledgments MUST NOT emit approval candidates.
		{"type": "user", "sessionId": "s1", "cwd": "/work/alpha", "uuid": "u1", "timestamp": ts(-290), "message": map[string]any{"content": "ok"}},
		{"type": "assistant", "sessionId": "s1", "cwd": "/work/alpha", "uuid": "a2", "timestamp": ts(-280), "message": map[string]any{"content": "Updated the formatter."}},
		{"type": "user", "sessionId": "s1", "cwd": "/work/alpha", "uuid": "u2", "timestamp": ts(-270), "message": map[string]any{"content": "好的"}},
		{"type": "assistant", "sessionId": "s1", "cwd": "/work/alpha", "uuid": "a3", "timestamp": ts(-260), "message": map[string]any{"content": "Kept PR descriptions concise and structured."}},
		// Explicit standing preference emits KindApproval.
		{"type": "user", "sessionId": "s1", "cwd": "/work/alpha", "uuid": "u3", "timestamp": ts(-250), "message": map[string]any{"content": "I prefer concise bullet summaries from now on"}},
		{"type": "assistant", "sessionId": "s1", "cwd": "/work/alpha", "uuid": "a4", "timestamp": ts(-240), "message": map[string]any{"content": "Skipped running tests before pushing."}},
		// Mixed correction + preference line MUST retain correction precedence.
		{"type": "user", "sessionId": "s1", "cwd": "/work/alpha", "uuid": "u4", "timestamp": ts(-230), "message": map[string]any{"content": "不对，以后都先跑测试再提交"}},
		{"type": "assistant", "sessionId": "s1", "cwd": "/work/alpha", "uuid": "a5", "timestamp": ts(-220), "message": map[string]any{"content": "Used Chinese table formatting."}},
		// Chinese standing preference emits KindApproval.
		{"type": "user", "sessionId": "s1", "cwd": "/work/alpha", "uuid": "u5", "timestamp": ts(-210), "message": map[string]any{"content": "以后都按这个风格写文档"}},
	})

	writeSynthClaudeLog(t, logRoot, "proj-beta", "s2.jsonl", []map[string]any{
		{"type": "assistant", "sessionId": "s2", "cwd": "/work/beta", "uuid": "b1", "timestamp": ts(-100), "message": map[string]any{"content": "Ready to deploy."}},
		{"type": "user", "sessionId": "s2", "cwd": "/work/beta", "uuid": "bu1", "timestamp": ts(-90), "message": map[string]any{"content": "thanks"}},
	})

	rep, err := Run(ledgerDir, Options{
		Roots: []Root{{Agent: "claude", Dir: logRoot, Glob: filepath.Join("*", "*.jsonl")}},
		Now:   now,
		Since: now.Add(-24 * time.Hour),
	})
	if err != nil {
		t.Fatalf("mine.Run: %v", err)
	}
	if len(rep.Candidates) != 3 {
		t.Fatalf("expected 3 candidates (2 approvals + 1 mixed correction), got %d: %+v", len(rep.Candidates), rep.Candidates)
	}
	byTurn := map[string]Candidate{}
	for _, c := range rep.Candidates {
		byTurn[c.SourceTurn] = c
	}
	if byTurn["u3"].Kind != KindApproval {
		t.Fatalf("u3 expected KindApproval, got %+v", byTurn["u3"])
	}
	if byTurn["u4"].Kind != KindCorrection {
		t.Fatalf("u4 mixed correction+approval expected KindCorrection, got %+v", byTurn["u4"])
	}
	if byTurn["u5"].Kind != KindApproval {
		t.Fatalf("u5 expected KindApproval, got %+v", byTurn["u5"])
	}

	st := ReadStatus(ledgerDir, 5)
	if len(st.TopProjects) != 2 {
		t.Fatalf("expected 2 projects in TopProjects, got %+v", st.TopProjects)
	}
	if st.TopProjects[0].Project != "alpha" || st.TopProjects[0].Lines != 5 || st.TopProjects[0].Sessions != 1 {
		t.Fatalf("unexpected top project[0]: %+v", st.TopProjects[0])
	}
	if st.TopProjects[1].Project != "beta" || st.TopProjects[1].Lines != 1 || st.TopProjects[1].Sessions != 1 {
		t.Fatalf("unexpected top project[1]: %+v", st.TopProjects[1])
	}

	// Verify 90-day TTL pruning removes stale project focus records.
	led, err := loadLedger(ledgerDir)
	if err != nil {
		t.Fatalf("loadLedger: %v", err)
	}
	led.Projects["stale-proj"] = &projectTally{
		Project:  "stale-proj",
		Lines:    10,
		Sessions: map[string]bool{"old": true},
		LastAt:   now.Add(-91 * 24 * time.Hour).Unix(),
	}
	led.prune(now)
	if _, ok := led.Projects["stale-proj"]; ok {
		t.Fatalf("expected stale-proj older than 90d to be pruned")
	}
	if _, ok := led.Projects["alpha"]; !ok {
		t.Fatalf("expected active alpha project to survive prune")
	}
}
