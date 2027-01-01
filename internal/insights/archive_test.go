package insights

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/chenchaoyi/gtmux/internal/dsh"
	"github.com/klauspost/compress/zstd"
)

func syncFixture(t *testing.T, dir string, opts SyncOptions) (Index, SyncResult) {
	t.Helper()
	res, err := Sync(dir, opts)
	if err != nil {
		t.Fatal(err)
	}
	idx, _, err := LoadIndex(dir)
	if err != nil {
		t.Fatal(err)
	}
	return idx, res
}

func TestInsightsRetainsMissingV3Summary(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	live := filepath.Join(dir, "live.jsonl")
	writeLines(t, live, []string{"{}"})
	now := time.Now()
	missing := filepath.Join(dir, "missing.jsonl")
	s := SessionSummary{Agent: "codex", SessionID: "one", Project: "repo", PromptCount: 2, LastAt: now.AddDate(0, 0, -10).Unix(), SourcePath: missing, FrictionScore: 42}
	if err := saveIndex(dir, Index{Files: map[string]fileEntry{missing: {Summary: s}, live: {Summary: SessionSummary{Agent: "claude", SessionID: "two", PromptCount: 1}}, filepath.Join(dir, "empty"): {}}}); err != nil {
		t.Fatal(err)
	}
	idx, res := syncFixture(t, dir, SyncOptions{Roots: []Root{}})
	if res.PrunedFiles != 1 || !idx.Files[missing].Summary.SourceDeleted || idx.Files[live].Summary.SourceDeleted {
		t.Fatal(res, idx)
	}
	q := QueryOptions{Agent: "codex", Project: "repo", Days: 30, Now: now}
	rep := BuildReport(idx, 0, q)
	if rep.Summary.Prompts != 2 || len(rep.Friction) != 1 || !rep.Friction[0].SourceDeleted || rep.Friction[0].SourcePath != "" {
		t.Fatal(rep)
	}
	if got := ListSessions(idx, q); got.Total != 1 || !got.Sessions[0].SourceDeleted || got.Sessions[0].SourcePath != "" {
		t.Fatal(got)
	}
	q.Days = 7
	if ListSessions(idx, q).Total != 0 || BuildReport(idx, 0, q).Summary.Sessions != 0 {
		t.Fatal("window ignored")
	}
	pack := BuildRedactedSamplePack(idx, ReviewOptions{Agent: "codex", Now: now})
	if len(pack.Samples) != 0 || pack.Report.Summary.Prompts != 2 {
		t.Fatal(pack)
	}
}

func TestInsightsCompressedRolloutHandoff(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("CODEX_HOME", home)
	t.Setenv("DSH_HOME", filepath.Join(home, "dsh"))
	t.Setenv("KIMI_CODE_HOME", filepath.Join(home, "kimi"))
	t.Setenv("AGY_CONFIG_DIR", filepath.Join(home, "agy"))
	dir := filepath.Join(home, "store")
	path := filepath.Join(home, "sessions", "2026", "10", "02", "rollout-a.jsonl")
	lines := []string{
		`{"type":"session_meta","payload":{"id":"native-id","cwd":"/repo/demo"}}`,
		`{"type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"Fix tests"}]}}`,
		`{"type":"response_item","payload":{"type":"function_call","call_id":"a","name":"exec_command"}}`,
		`{"type":"response_item","payload":{"type":"function_call_output","call_id":"a","output":[{"type":"input_text","text":"Process exited with code 1\nOutput:\nfailed test"}]}}`,
	}
	writeLines(t, path, lines)
	syncFixture(t, dir, SyncOptions{})
	enc, err := zstd.NewWriter(nil, zstd.WithEncoderConcurrency(1))
	if err != nil {
		t.Fatal(err)
	}
	defer enc.Close()
	compressed := enc.EncodeAll([]byte(strings.Join(lines, "\n")+"\n"), nil)
	write := func(p string, b []byte) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	check := func() SyncResult {
		t.Helper()
		idx, res := syncFixture(t, dir, SyncOptions{})
		q := QueryOptions{InstalledSkills: []string{}}
		rep := BuildReport(idx, 0, q)
		if rep.Summary.Sessions != 1 || rep.Summary.Prompts != 1 || len(rep.Tools) != 1 || rep.Tools[0].Errors != 1 || rep.Tools[0].TopError != "failed test" {
			t.Fatal(rep)
		}
		got := ListSessions(idx, q)
		if got.Total != 1 || got.Sessions[0].SourceDeleted || got.Sessions[0].SessionID != "native-id" {
			t.Fatal(got)
		}
		return res
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	write(path+".zst", compressed)
	if r := check(); r.FilesScanned != 1 || r.TotalFiles != 1 {
		t.Fatal(r)
	}
	if r := check(); r.BytesRead != 0 || r.FilesScanned != 0 {
		t.Fatal(r)
	}
	moved := filepath.Join(home, "archived_sessions", "rollout-b.jsonl.zst")
	write(moved, compressed)
	check()
	if err := os.Remove(path + ".zst"); err != nil {
		t.Fatal(err)
	}
	check()
	write(moved, compressed[:len(compressed)-4])
	if r := check(); r.FilesScanned != 0 {
		t.Fatal("corrupt input replaced good summary")
	}
}

func TestInsightsDSHCommittedFrames(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("DSH_HOME", dir)
	path := filepath.Join(dsh.Home(), "sessions", "project", "visible", "session.v4.jsonl.zstd")
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	enc, err := zstd.NewWriter(nil, zstd.WithEncoderCRC(true), zstd.WithEncoderConcurrency(1))
	if err != nil {
		t.Fatal(err)
	}
	defer enc.Close()
	frame := func(lines ...string) []byte { return enc.EncodeAll([]byte(strings.Join(lines, "\n")+"\n"), nil) }
	data := frame(`{"type":"session","version":4,"id":"visible","cwd":"/repo/demo"}`,
		`{"type":"user/message","time":1000,"data":{"role":"user","source":{"kind":"injection"},"content":[{"type":"text","text":"skip"}]}}`,
		`{"type":"user/message","time":2000,"data":{"role":"user","source":{"kind":"user"},"content":[{"type":"text","text":"verify"}]}}`,
		`{"type":"tool/call","data":{"name":"bash","callId":"a","arguments":"{}"}}`)
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	opts := SyncOptions{Roots: []Root{}, IncludeDSH: true}
	idx, _ := syncFixture(t, dir, opts)
	if idx.Files[path].Summary.PromptCount != 1 {
		t.Fatal(idx)
	}
	next := frame(`{"type":"tool/result","data":{"message":{"toolCallId":"a","isError":true,"content":[{"type":"text","text":"failed"}]}}}`,
		`{"type":"assistant/message","time":3000,"data":{"turn":1,"step":1,"message":{"role":"assistant","content":[{"type":"text","text":"done"}]},"usage":{"inputTokens":11,"outputTokens":5,"cacheReadTokens":4}}}`)
	if err := os.WriteFile(path, append(data, next...), 0600); err != nil {
		t.Fatal(err)
	}
	idx, res := syncFixture(t, dir, opts)
	s := idx.Files[path].Summary
	if s.PromptCount != 1 || s.Tools["run_command"].Errors != 1 || s.InputTokens != 11 || s.CachedTokens != 4 || res.BytesRead != int64(len(next)) {
		t.Fatal(s, res)
	}
}

func TestInsightsToolAttribution(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "s", ".system_generated", "logs", "transcript.jsonl")
	opts := SyncOptions{Roots: []Root{{Agent: "agy", Glob: path}}}
	writeLines(t, path, []string{
		`{"type":"USER_INPUT","content":"test"}`,
		`{"type":"PLANNER_RESPONSE","step_index":10,"tool_calls":[{"name":"run_command"},{"name":"edit_file"}]}`,
		`{"type":"GENERIC","step_index":11,"status":"RUNNING"}`,
	})
	syncFixture(t, dir, opts)
	appendLines(t, path, []string{
		`{"type":"GENERIC","step_index":12,"status":"ERROR","error":"target content not found"}`,
		`{"type":"GENERIC","step_index":11,"status":"DONE","content":"Error: in documentation"}`,
		`{"type":"GENERIC","step_index":12,"status":"ERROR","error":"duplicate"}`,
		`{"type":"PLANNER_RESPONSE","status":"ERROR","error":"no tool"}`,
		`{"type":"ERROR_MESSAGE","error":"unattributed"}`,
	})
	idx, _ := syncFixture(t, dir, opts)
	tools := idx.Files[path].Summary.Tools
	if len(tools) != 2 || tools["run_command"].Errors != 0 || tools["edit_file"].Errors != 1 || tools["edit_file"].TopError != "target content not found" {
		t.Fatal(tools)
	}
	a := newAccumulator(&SessionSummary{}, &carryState{}, nil)
	for i, fail := range []bool{true, true, true, true, false, true, true, true} {
		id := fmt.Sprint(i)
		a.toolCall(id, "Bash", "", 0)
		a.toolCall(id, "Bash", "", 0)
		a.toolResult(id, fail, "error: message", 0)
		a.toolResult(id, true, "duplicate", 0)
	}
	if got := a.s.Tools["run_command"]; got.Calls != 8 || got.Errors != 7 || got.MaxStreak != 4 || got.Loops != 2 {
		t.Fatal(got)
	}
	if _, failed := codexOutcome([]byte(`"Process exited with code 0\nOutput:\nError: exit status 1"`)); failed {
		t.Fatal("successful command misclassified")
	}
}

func TestInsightsHumanSignalsAndReview(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	wt := filepath.Join(dir, "branch")
	writeLines(t, filepath.Join(wt, ".git"), []string{"gitdir: ../repo/.git/worktrees/branch"})
	if normalizeProject(filepath.Join(wt, "sub")) != "repo" || normalizeProject(dir) != "" || normalizeProject("-") != "" || normalizeProject("new-chat") != "" {
		t.Fatal("worktree or placeholder attribution")
	}
	a := newAccumulator(&SessionSummary{}, &carryState{}, nil)
	for _, p := range []string{"[gtmux workspace message m1; matter a]\nfix this", "» gtmux·tick", "[gtmux relay report]\n不对", "dispatch this\n[gtmux agent note] use gtmux relay report|ask", "/model fast", "thanks!!", "我说的是另一个文件"} {
		a.humanPrompt(p, 100, false)
		a.assistantReply(101)
	}
	if a.s.PromptCount != 3 || a.s.CorrectionCount != 1 || len(a.s.Skills) != 0 || a.s.Buckets[BucketShortVague].Prompts != 3 {
		t.Fatal(a.s)
	}
	for _, n := range a.s.HourBins {
		if n != 3 {
			t.Fatal(a.s.HourBins)
		}
	}
	path := filepath.Join(dir, "subagent.jsonl")
	writeLines(t, path, []string{`{"type":"session_meta","payload":{"id":"child","source":{"subagent":{"thread_spawn":{}}}}}`, `{"type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"machine task"}]}}`})
	idx, _ := syncFixture(t, dir, SyncOptions{Roots: []Root{{Agent: "codex", Glob: path}}})
	if idx.Files[path].Summary.PromptCount != 0 {
		t.Fatal(idx)
	}
	b := []PromptBucket{{ID: BucketShortVague, Prompts: 2, CorrectionRate: 1}, {ID: BucketGrounded, Prompts: 5}}
	if buildPromptFinding(b) != "" {
		t.Fatal("small sample")
	}
	b[0].Prompts, b[0].Corrections = 8, 8
	finding := buildPromptFinding(b)
	if !strings.Contains(finding, "8/8") || !strings.Contains(finding, "0/5") {
		t.Fatal(finding)
	}
	rev := synthesizeDeterministicReview(RedactedSamplePack{Report: Report{Summary: Summary{Sessions: 4, Prompts: 13}, PromptFinding: finding, Tools: []ToolStat{{Tool: "edit_file", Calls: 6, Errors: 4, AffectedSessions: 2, Loops: 1, MaxStreak: 4}}}})
	if len(rev.Recommendations) != 2 || rev.Recommendations[0].Evidence != finding || rev.Recommendations[1].ID != "rec-tool-edit-file" {
		t.Fatal(rev)
	}
}
