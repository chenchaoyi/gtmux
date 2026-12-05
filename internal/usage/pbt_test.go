package usage

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"pgregory.net/rapid"
)

// TestPBT014_DailyLedgerIncrementalConservation verifies the algebraic conservation
// property for daily token accounting: appending randomized Claude per-turn and Codex
// cumulative JSONL records across arbitrary byte-chunk cuts (including split lines and
// >dailyScanDays sleep gaps before resuming) yields bit-for-bit identical per-day In/Out
// totals as a single fresh updateDaily scan from byte 0 (Wave 2 PBT-014).
func TestPBT014_DailyLedgerIncrementalConservation(t *testing.T) {
	t.Setenv("TZ", "UTC")
	baseDay := time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)

	rapid.Check(t, func(rt *rapid.T) {
		root := t.TempDir()
		claudeDir := filepath.Join(root, "claude")
		codexDir := filepath.Join(root, "codex")
		if err := os.MkdirAll(claudeDir, 0o755); err != nil {
			rt.Fatalf("mkdir claude: %v", err)
		}
		if err := os.MkdirAll(codexDir, 0o755); err != nil {
			rt.Fatalf("mkdir codex: %v", err)
		}
		claudeLog := filepath.Join(claudeDir, "session.jsonl")
		codexLog := filepath.Join(codexDir, "rollout-session.jsonl")
		globs := map[string][]string{
			"claude": {filepath.Join(claudeDir, "*.jsonl")},
			"codex":  {filepath.Join(codexDir, "rollout-*.jsonl")},
		}

		// Generate a multi-day Claude per-turn stream and a Codex cumulative stream
		// spanning up to 20 days (always within dailyKeepDays=30).
		nClaude := rapid.IntRange(1, 20).Draw(rt, "nClaude")
		var claudeBuf strings.Builder
		dayOffset := 0
		for i := 0; i < nClaude; i++ {
			dayOffset += rapid.IntRange(0, 2).Draw(rt, fmt.Sprintf("clDayDelta_%d", i))
			if dayOffset > 20 {
				dayOffset = 20
			}
			ts := baseDay.AddDate(0, 0, dayOffset).Add(time.Duration(i) * time.Minute).Format(time.RFC3339)
			inTok := rapid.Int64Range(1, 5000).Draw(rt, fmt.Sprintf("clIn_%d", i))
			outTok := rapid.Int64Range(1, 5000).Draw(rt, fmt.Sprintf("clOut_%d", i))
			claudeBuf.WriteString(asst(ts, outTok, inTok, 0, 0))
			claudeBuf.WriteByte('\n')
		}

		nCodex := rapid.IntRange(1, 20).Draw(rt, "nCodex")
		var codexBuf strings.Builder
		cxDayOffset := 0
		var cumIn, cumOut int64
		for i := 0; i < nCodex; i++ {
			cxDayOffset += rapid.IntRange(0, 2).Draw(rt, fmt.Sprintf("cxDayDelta_%d", i))
			if cxDayOffset > 20 {
				cxDayOffset = 20
			}
			// Occasionally reset cumulative counters to simulate session counter restart.
			if i > 0 && rapid.IntRange(0, 7).Draw(rt, fmt.Sprintf("cxReset_%d", i)) == 0 {
				cumIn, cumOut = 0, 0
			}
			cumIn += rapid.Int64Range(1, 4000).Draw(rt, fmt.Sprintf("cxIn_%d", i))
			cumOut += rapid.Int64Range(1, 4000).Draw(rt, fmt.Sprintf("cxOut_%d", i))
			ts := baseDay.AddDate(0, 0, cxDayOffset).Add(time.Duration(i) * time.Minute).Format(time.RFC3339)
			codexBuf.WriteString(codexCount(ts, cumIn, cumOut))
			codexBuf.WriteByte('\n')
		}

		claudeBytes := []byte(claudeBuf.String())
		codexBytes := []byte(codexBuf.String())

		// Split both byte streams across K arbitrary chunk cuts (including mid-line cuts).
		chunks := rapid.IntRange(2, 8).Draw(rt, "chunks")
		clCuts := randomCuts(rt, "clCut", len(claudeBytes), chunks)
		cxCuts := randomCuts(rt, "cxCut", len(codexBytes), chunks)
		sleepAfterChunk := rapid.IntRange(0, chunks-1).Draw(rt, "sleepAfterChunk")

		inc := dailyLedger{V: 1, Files: map[string]fileMark{}, Days: map[string]map[string]*Count{}}
		finalNow := baseDay.AddDate(0, 0, 22)

		for c := 0; c < chunks; c++ {
			if err := os.WriteFile(claudeLog, claudeBytes[:clCuts[c]], 0o644); err != nil {
				rt.Fatalf("write claude chunk %d: %v", c, err)
			}
			if err := os.WriteFile(codexLog, codexBytes[:cxCuts[c]], 0o644); err != nil {
				rt.Fatalf("write codex chunk %d: %v", c, err)
			}
			// Stamp advancing mtimes so updateDaily does not skip same-second writes.
			stepTime := baseDay.AddDate(0, 0, 10).Add(time.Duration(c+1) * time.Minute)
			_ = os.Chtimes(claudeLog, stepTime, stepTime)
			_ = os.Chtimes(codexLog, stepTime, stepTime)
			updateDaily(&inc, stepTime, globs)

			// Simulate a >dailyScanDays sleep gap with no writes (regression anchor: %12).
			if c == sleepAfterChunk {
				gapTime := stepTime.AddDate(0, 0, dailyScanDays+2)
				updateDaily(&inc, gapTime, globs)
			}
		}
		// Final scan at finalNow after all chunks are present.
		_ = os.Chtimes(claudeLog, finalNow, finalNow)
		_ = os.Chtimes(codexLog, finalNow, finalNow)
		updateDaily(&inc, finalNow, globs)

		// Single fresh scan from byte 0 on the exact same completed files.
		full := dailyLedger{V: 1, Files: map[string]fileMark{}, Days: map[string]map[string]*Count{}}
		updateDaily(&full, finalNow, globs)

		if len(inc.Days) != len(full.Days) {
			rt.Fatalf("retained day count diverged: incremental=%d full=%d", len(inc.Days), len(full.Days))
		}
		for day, fullAgents := range full.Days {
			incAgents := inc.Days[day]
			if len(incAgents) != len(fullAgents) {
				rt.Fatalf("day %s agent count diverged: inc=%v full=%v", day, incAgents, fullAgents)
			}
			for agent, want := range fullAgents {
				got := incAgents[agent]
				if got == nil || got.In != want.In || got.Out != want.Out {
					rt.Fatalf("conservation violation on %s/%s: incremental=%+v full=%+v", day, agent, got, want)
				}
			}
		}
	})
}

func randomCuts(rt *rapid.T, prefix string, total, chunks int) []int {
	cuts := make([]int, chunks)
	prev := 0
	for i := 0; i < chunks-1; i++ {
		next := rapid.IntRange(prev, total).Draw(rt, fmt.Sprintf("%s_%d", prefix, i))
		cuts[i] = next
		prev = next
	}
	cuts[chunks-1] = total
	return cuts
}
