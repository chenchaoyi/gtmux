package transcript

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"pgregory.net/rapid"
)

type transcriptCacheSM struct {
	dir        string
	sid        string
	annPath    string
	agyPath    string
	codexPath  string
	mtimeStep  int64
	eventClock time.Time
	dirty      bool
}

func (sm *transcriptCacheSM) init(dir string) {
	sm.dir = dir
	sm.sid = "11111111-2222-3333-4444-555555555555"
	annDir := filepath.Join(dir, "annotations")
	if err := os.MkdirAll(annDir, 0o700); err != nil {
		panic(err)
	}
	sm.annPath = filepath.Join(annDir, sm.sid+".pbtxt")
	sm.agyPath = filepath.Join(dir, "agy.jsonl")
	sm.codexPath = filepath.Join(dir, "codex.jsonl")
	sm.eventClock = time.Date(2026, 12, 8, 1, 0, 0, 0, time.UTC)
	sm.dirty = true
}

func (sm *transcriptCacheSM) bumpMtime(path string) {
	sm.mtimeStep += 2
	ts := time.Now().Add(time.Duration(sm.mtimeStep) * time.Second)
	_ = os.Chtimes(path, ts, ts)
	sm.dirty = true
}

func (sm *transcriptCacheSM) RewriteTitle(rt *rapid.T) {
	title := rapid.SampledFrom([]string{"Alpha", "Beta Task", "修复 CPU 占用", ""}).Draw(rt, "title")
	body := ""
	if title != "" {
		body = fmt.Sprintf("title: %q\n", title)
	}
	if err := os.WriteFile(sm.annPath, []byte(body), 0o600); err != nil {
		rt.Fatalf("write title: %v", err)
	}
	sm.bumpMtime(sm.annPath)
}

func (sm *transcriptCacheSM) AppendAgyLine(rt *rapid.T) {
	sm.eventClock = sm.eventClock.Add(time.Second)
	ts := sm.eventClock.Format(time.RFC3339Nano)
	kind := rapid.SampledFrom([]string{"done", "err", "planner_err", "user"}).Draw(rt, "agyKind")
	var line string
	switch kind {
	case "done":
		line = fmt.Sprintf(`{"type":"PLANNER_RESPONSE","status":"DONE","created_at":%q}`+"\n", ts)
	case "err":
		line = fmt.Sprintf(`{"type":"ERROR_MESSAGE","error":"upstream timeout","created_at":%q}`+"\n", ts)
	case "planner_err":
		line = fmt.Sprintf(`{"type":"PLANNER_RESPONSE","status":"ERROR","error":"bad gateway","created_at":%q}`+"\n", ts)
	case "user":
		line = fmt.Sprintf(`{"type":"USER_INPUT","created_at":%q}`+"\n", ts)
	}
	f, err := os.OpenFile(sm.agyPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		rt.Fatalf("open agy: %v", err)
	}
	_, _ = f.WriteString(line)
	_ = f.Close()
	sm.bumpMtime(sm.agyPath)
}

func (sm *transcriptCacheSM) AppendCodexTurn(rt *rapid.T) {
	sm.eventClock = sm.eventClock.Add(time.Second)
	ts := sm.eventClock.Format(time.RFC3339Nano)
	kind := rapid.SampledFrom([]string{"task_started", "task_complete", "turn_aborted"}).Draw(rt, "codexKind")
	turnID := rapid.SampledFrom([]string{"t1", "t2", "t3"}).Draw(rt, "turnID")
	line := fmt.Sprintf(`{"timestamp":%q,"type":"event_msg","payload":{"type":%q,"turn_id":%q}}`+"\n", ts, kind, turnID)
	f, err := os.OpenFile(sm.codexPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		rt.Fatalf("open codex: %v", err)
	}
	_, _ = f.WriteString(line)
	_ = f.Close()
	sm.bumpMtime(sm.codexPath)
}

func (sm *transcriptCacheSM) TruncateOrDelete(rt *rapid.T) {
	which := rapid.SampledFrom([]string{"ann", "agy", "codex"}).Draw(rt, "target")
	del := rapid.Bool().Draw(rt, "delete")
	path := sm.annPath
	switch which {
	case "agy":
		path = sm.agyPath
	case "codex":
		path = sm.codexPath
	}
	if del {
		_ = os.Remove(path)
		sm.dirty = true
		return
	}
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		rt.Fatalf("truncate %s: %v", path, err)
	}
	sm.bumpMtime(path)
}

func (sm *transcriptCacheSM) ReadAll(rt *rapid.T) {
	// Warm or verify cached lookups.
	gotTitle := AgySessionTitle(sm.sid)
	gotErr, gotErrText := agyLastMessageError(sm.agyPath)
	gotAgyTs := lastMessageTimeInFile("agy", sm.agyPath)
	gotCodex := codexLastTurnEventIn(sm.codexPath)

	// Immediate second read with no intervening mutation MUST incur 0 cache misses.
	missesBefore := PerfFileReadMisses()
	if AgySessionTitle(sm.sid) != gotTitle {
		rt.Fatal("AgySessionTitle unstable on cached repeat")
	}
	if e2, txt2 := agyLastMessageError(sm.agyPath); e2 != gotErr || txt2 != gotErrText {
		rt.Fatal("agyLastMessageError unstable on cached repeat")
	}
	if lastMessageTimeInFile("agy", sm.agyPath) != gotAgyTs {
		rt.Fatal("lastMessageTimeInFile unstable on cached repeat")
	}
	if codexLastTurnEventIn(sm.codexPath) != gotCodex {
		rt.Fatal("codexLastTurnEventIn unstable on cached repeat")
	}
	if delta := PerfFileReadMisses() - missesBefore; delta != 0 {
		rt.Fatalf("expected 0 stat-cache misses on unchanged repeat reads, got %d", delta)
	}

	// Oracle: wipe the stat cache and re-read fresh from disk; cached results MUST match bit-for-bit.
	fileStatMu.Lock()
	fileStatCache = map[fileStatKey]fileStatEntry{}
	fileStatMu.Unlock()

	freshTitle := AgySessionTitle(sm.sid)
	freshErr, freshErrText := agyLastMessageError(sm.agyPath)
	freshAgyTs := lastMessageTimeInFile("agy", sm.agyPath)
	freshCodex := codexLastTurnEventIn(sm.codexPath)

	if gotTitle != freshTitle {
		rt.Fatalf("AgySessionTitle cached=%q fresh=%q", gotTitle, freshTitle)
	}
	if gotErr != freshErr || gotErrText != freshErrText {
		rt.Fatalf("agyLastMessageError cached=(%v,%q) fresh=(%v,%q)", gotErr, gotErrText, freshErr, freshErrText)
	}
	if gotAgyTs != freshAgyTs {
		rt.Fatalf("lastMessageTimeInFile cached=%d fresh=%d", gotAgyTs, freshAgyTs)
	}
	if gotCodex != freshCodex {
		rt.Fatalf("codexLastTurnEventIn cached=%+v fresh=%+v", gotCodex, freshCodex)
	}
	sm.dirty = false
}

func (sm *transcriptCacheSM) Check(rt *rapid.T) {}

// TestPBT017_StatCacheSoundnessAndZeroRedundantReads verifies PBT-017:
// across random appends, rewrites, truncations, and deletions, stat-cached
// transcript metadata lookups always match fresh disk reads bit-for-bit and
// trigger zero cache misses on consecutive unchanged reads.
func TestPBT017_StatCacheSoundnessAndZeroRedundantReads(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		dir := t.TempDir()
		t.Setenv("AGY_HOME", dir)
		sm := &transcriptCacheSM{}
		sm.init(dir)
		rt.Repeat(rapid.StateMachineActions(sm))
	})
}
