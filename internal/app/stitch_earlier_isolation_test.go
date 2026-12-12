package app

import (
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/chenchaoyi/gtmux/internal/events"
	"github.com/chenchaoyi/gtmux/internal/transcript"
)

func TestC2GC004StitchEarlierIsolatesCachedAndCallerSlices(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("CODEX_HOME", "")

	predID := "c2gc004-pred-session"
	curID := "c2gc004-cur-session"
	dir := filepath.Join(home, ".claude", "projects", "-hq")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	predLog := `{"type":"user","message":{"role":"user","content":"pred prompt"}}` + "\n" +
		`{"type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"pred reply"}]}}` + "\n"
	if err := os.WriteFile(filepath.Join(dir, predID+".jsonl"), []byte(predLog), 0o600); err != nil {
		t.Fatal(err)
	}
	const now = int64(1_790_477_900)
	events.AuditHQSessionAgents("claude", curID, "claude", predID, now)

	// Warm defaultLoader cache with predID.
	warm, err := transcript.Load("claude", predID, maxTranscriptTurns)
	if err != nil || len(warm) != 1 || warm[0].Agent != "" || warm[0].SessionID != "" {
		t.Fatalf("warm Load = %+v %v", warm, err)
	}

	origCurrent := []transcript.Turn{{Prompt: "cur prompt", Response: "cur reply"}}
	stitched, oldest := stitchEarlier(origCurrent, curID, "rotate", now, 1, now+1)
	if oldest != predID || len(stitched) != 2 {
		t.Fatalf("oldest=%q len=%d", oldest, len(stitched))
	}
	if origCurrent[0].Break != nil {
		t.Fatalf("stitchEarlier mutated caller's current slice: %+v", origCurrent[0])
	}

	// Reload predID from cache: Agent and SessionID must remain unmutated.
	after, err := transcript.Load("claude", predID, maxTranscriptTurns)
	if err != nil || len(after) != 1 {
		t.Fatalf("after Load = %+v %v", after, err)
	}
	if after[0].Agent != "" || after[0].SessionID != "" {
		t.Fatalf("stitchEarlier corrupted cached predecessor turn: %+v", after[0])
	}

	// Concurrent stitchEarlier + transcript.Load must be race-free.
	var wg sync.WaitGroup
	for g := 0; g < 6; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 8; i++ {
				cur := []transcript.Turn{{Prompt: "cur", Response: "resp"}}
				got, _ := stitchEarlier(cur, curID, "rotate", now, 1, now+1)
				if len(got) != 2 || got[0].SessionID != predID {
					t.Errorf("concurrent stitchEarlier unexpected: %+v", got)
					return
				}
			}
		}()
	}
	wg.Wait()
}
