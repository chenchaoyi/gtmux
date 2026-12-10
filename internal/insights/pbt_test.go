package insights

import (
	"fmt"
	"math/rand"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func TestPBT031_IncrementalSplitEquivalenceAndBoundedRates(t *testing.T) {
	rng := rand.New(rand.NewSource(20261210))
	baseTime := time.Date(2026, 12, 10, 10, 0, 0, 0, time.UTC)

	prompts := []string{
		"fix it",
		"Fix bug in internal/app/app.go line 42",
		"Please implement a structured multi-step refactor:\n1. Add parser\n2. Add tests\n3. Update docs",
		"不对，重新做一下这个接口",
		"Check /tmp/shot.png and align the top header spacing cleanly",
		"update readme",
		"that's wrong, you broke the build",
	}
	tools := []string{"Bash", "Edit", "Read"}

	for trial := 0; trial < 100; trial++ {
		dirFull := t.TempDir()
		dirInc := t.TempDir()
		logFull := filepath.Join(dirFull, "logs", "proj", "s.jsonl")
		logInc := filepath.Join(dirInc, "logs", "proj", "s.jsonl")

		nTurns := 2 + rng.Intn(10)
		var lines []string
		curTime := baseTime.Add(-time.Duration(rng.Intn(48)) * time.Hour)
		callSeq := 0
		for turn := 0; turn < nTurns; turn++ {
			curTime = curTime.Add(time.Duration(1+rng.Intn(20)) * time.Minute)
			ts := curTime.Format(time.RFC3339)
			p := prompts[rng.Intn(len(prompts))]
			lines = append(lines, fmt.Sprintf(`{"type":"user","sessionId":"s-%d","cwd":"/repo/demo","timestamp":"%s","message":{"content":%q}}`, trial, ts, p))

			nCalls := rng.Intn(4)
			for c := 0; c < nCalls; c++ {
				callSeq++
				cid := fmt.Sprintf("c%d", callSeq)
				tn := tools[rng.Intn(len(tools))]
				arg := `{"path":"a.go"}`
				if rng.Intn(5) == 0 {
					arg = `{"path":"/home/.agents/skills/demo-skill/SKILL.md"}`
				}
				lines = append(lines, fmt.Sprintf(`{"type":"assistant","sessionId":"s-%d","timestamp":"%s","message":{"usage":{"input_tokens":%d,"cache_read_input_tokens":%d,"output_tokens":%d},"content":[{"type":"tool_use","id":"%s","name":"%s","input":%s}]}}`,
					trial, ts, 100+rng.Intn(500), rng.Intn(1000), 20+rng.Intn(200), cid, tn, arg))
				isErr := rng.Intn(3) == 0
				body := "ok"
				if isErr {
					body = "command exited with code 1"
				}
				lines = append(lines, fmt.Sprintf(`{"type":"user","sessionId":"s-%d","timestamp":"%s","message":{"content":[{"type":"tool_result","tool_use_id":"%s","is_error":%t,"content":%q}]}}`,
					trial, ts, cid, isErr, body))
			}
			lines = append(lines, fmt.Sprintf(`{"type":"assistant","sessionId":"s-%d","timestamp":"%s","message":{"content":[{"type":"text","text":"reply"}]}}`, trial, ts))
		}

		// Full single-pass scan.
		writeLines(t, logFull, lines)
		fullRoots := []Root{{Agent: "claude", Dir: filepath.Join(dirFull, "logs"), Glob: filepath.Join("*", "*.jsonl")}}
		if _, err := Sync(filepath.Join(dirFull, "store"), SyncOptions{Now: baseTime, Roots: fullRoots}); err != nil {
			t.Fatalf("trial %d full sync: %v", trial, err)
		}

		// Split at 2 randomized line boundaries and scan incrementally.
		incRoots := []Root{{Agent: "claude", Dir: filepath.Join(dirInc, "logs"), Glob: filepath.Join("*", "*.jsonl")}}
		incStore := filepath.Join(dirInc, "store")
		cut1 := 1 + rng.Intn(max(1, len(lines)-1))
		cut2 := cut1 + rng.Intn(max(1, len(lines)-cut1+1))
		writeLines(t, logInc, lines[:cut1])
		if _, err := Sync(incStore, SyncOptions{Now: baseTime, Roots: incRoots}); err != nil {
			t.Fatalf("trial %d inc sync 1: %v", trial, err)
		}
		if cut2 > cut1 {
			appendLines(t, logInc, lines[cut1:cut2])
			if _, err := Sync(incStore, SyncOptions{Now: baseTime, Roots: incRoots}); err != nil {
				t.Fatalf("trial %d inc sync 2: %v", trial, err)
			}
		}
		if cut2 < len(lines) {
			appendLines(t, logInc, lines[cut2:])
			if _, err := Sync(incStore, SyncOptions{Now: baseTime, Roots: incRoots}); err != nil {
				t.Fatalf("trial %d inc sync 3: %v", trial, err)
			}
		}

		// Re-running with no new bytes must be a strict no-op.
		noopRes, err := Sync(incStore, SyncOptions{Now: baseTime, Roots: incRoots})
		if err != nil {
			t.Fatalf("trial %d noop sync: %v", trial, err)
		}
		if noopRes.FilesScanned != 0 || noopRes.BytesRead != 0 {
			t.Fatalf("trial %d noop res = %+v", trial, noopRes)
		}

		idxFull, _, _ := LoadIndex(filepath.Join(dirFull, "store"))
		idxInc, _, _ := LoadIndex(incStore)
		sFull := idxFull.Files[filepath.Clean(logFull)].Summary
		sInc := idxInc.Files[filepath.Clean(logInc)].Summary
		sFull.SourcePath, sInc.SourcePath = "", ""
		if !reflect.DeepEqual(sFull, sInc) {
			t.Fatalf("trial %d incremental summary diverged:\nfull=%+v\ninc =%+v", trial, sFull, sInc)
		}

		rep := BuildReport(idxInc, 512, QueryOptions{Now: baseTime, Days: 30, InstalledSkills: []string{"demo-skill", "other"}})
		if rep.Summary.CorrectionRate < 0 || rep.Summary.CorrectionRate > 1 ||
			rep.Summary.CacheHitRate < 0 || rep.Summary.CacheHitRate > 1 ||
			rep.Summary.HighFrictionRate < 0 || rep.Summary.HighFrictionRate > 1 ||
			rep.Heatmap.LateNightPct < 0 || rep.Heatmap.LateNightPct > 1 ||
			rep.Heatmap.WeekendPct < 0 || rep.Heatmap.WeekendPct > 1 {
			t.Fatalf("trial %d out-of-range rate in report: %+v", trial, rep.Summary)
		}
		if rep.Summary.Prompts < 0 || rep.Summary.Sessions < 0 || rep.Summary.TotalTokens < 0 {
			t.Fatalf("trial %d negative count in summary: %+v", trial, rep.Summary)
		}
	}
}
