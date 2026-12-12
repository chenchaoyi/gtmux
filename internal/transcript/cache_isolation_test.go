package transcript

import (
	"sync"
	"testing"
)

func TestC2GC004LoadClonesCachedSlicesForClaudeAndCodex(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("CODEX_HOME", "")

	claudeSID := "c2gc004-claude-session"
	writeClaudeLog(t, home, claudeSID, []string{
		`{"type":"user","message":{"role":"user","content":"first prompt"}}`,
		`{"type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"first reply"}]}}`,
		`{"type":"user","message":{"role":"user","content":"second prompt"}}`,
		`{"type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"second reply"}]}}`,
	})

	codexSID := "c2gc004-codex-session"
	writeCodexLog(t, home, codexSID, []string{
		`{"timestamp":"2026-06-28T10:00:00Z","type":"event_msg","payload":{"type":"user_message","message":"codex one"}}`,
		`{"timestamp":"2026-06-28T10:00:01Z","type":"event_msg","payload":{"type":"agent_message","message":"codex reply one"}}`,
		`{"timestamp":"2026-06-28T10:00:02Z","type":"event_msg","payload":{"type":"user_message","message":"codex two"}}`,
		`{"timestamp":"2026-06-28T10:00:03Z","type":"event_msg","payload":{"type":"agent_message","message":"codex reply two"}}`,
	})

	for _, tc := range []struct {
		agent, sid, wantFirst string
	}{
		{"claude", claudeSID, "first prompt"},
		{"codex", codexSID, "codex one"},
	} {
		t.Run(tc.agent, func(t *testing.T) {
			// Warm cache.
			first, err := Load(tc.agent, tc.sid, 10)
			if err != nil || len(first) != 2 {
				t.Fatalf("Load warm = %v, len=%d", err, len(first))
			}
			// Mutate fields and append into returned slice.
			first[0].Prompt = "CORRUPTED"
			first[0].Agent = "mutated"
			first = append(first, Turn{Prompt: "extra"})
			_ = first

			// Reload from cache: must be completely untouched.
			second, err := Load(tc.agent, tc.sid, 10)
			if err != nil || len(second) != 2 {
				t.Fatalf("Load second = %v, len=%d", err, len(second))
			}
			if second[0].Prompt != tc.wantFirst || second[0].Agent != "" {
				t.Fatalf("cache backing array was mutated: %+v", second[0])
			}

			// Concurrent loads + mutations must pass -race cleanly.
			var wg sync.WaitGroup
			for g := 0; g < 8; g++ {
				wg.Add(1)
				go func() {
					defer wg.Done()
					for i := 0; i < 10; i++ {
						turns, err := Load(tc.agent, tc.sid, 10)
						if err != nil || len(turns) != 2 {
							t.Errorf("concurrent Load = %v len=%d", err, len(turns))
							return
						}
						turns[0].Prompt = "race-write"
						turns = append(turns, Turn{Prompt: "extra"})
						_ = turns
					}
				}()
			}
			wg.Wait()
		})
	}
}
