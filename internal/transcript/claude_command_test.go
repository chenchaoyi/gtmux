package transcript

import "testing"

func TestCHQ001ClaudeCommandPromotionAndLocalOutputExtraction(t *testing.T) {
	lines := []string{
		// 1. Prompt-expanding slash skill: assistant responds with tool_use + text -> must promote out of Kind:"command".
		`{"type":"user","timestamp":"2026-12-08T01:00:00Z","message":{"role":"user","content":"<command-name>/review</command-name><command-args>PR 42</command-args>"}}`,
		`{"type":"assistant","timestamp":"2026-12-08T01:00:02Z","message":{"role":"assistant","content":[{"type":"tool_use","name":"Read","input":{"file_path":"main.go"}},{"type":"text","text":"Reviewed **PR 42**."}]}}`,
		// 2. Local command with stdout in the exact same user message.
		`{"type":"user","timestamp":"2026-12-08T01:01:00Z","message":{"role":"user","content":"<command-name>/status</command-name>\n<local-command-stdout>Model: claude-opus-4-6</local-command-stdout>"}}`,
		// 3. Local command followed by empty stdout + non-empty stderr in a meta user entry.
		`{"type":"user","timestamp":"2026-12-08T01:02:00Z","message":{"role":"user","content":"<command-name>/cost</command-name>"}}`,
		`{"type":"user","isMeta":true,"timestamp":"2026-12-08T01:02:01Z","message":{"role":"user","content":"<local-command-stdout></local-command-stdout>\n<local-command-stderr>Quota warning</local-command-stderr>"}}`,
	}
	st := &parseState{}
	for _, line := range lines {
		claudeStep(line, st)
	}
	st.flush()
	turns := st.turns
	if len(turns) != 3 {
		t.Fatalf("want 3 turns, got %d: %+v", len(turns), turns)
	}

	// Turn 0: promoted from Kind:"command" to regular conversational turn.
	if turns[0].Kind != "" {
		t.Fatalf("prompt-expanding /review must clear Kind, got %q", turns[0].Kind)
	}
	if turns[0].Prompt != "/review PR 42" || len(turns[0].Segments) != 1 || len(turns[0].Segments[0].Steps) != 1 {
		t.Fatalf("prompt-expanding /review lost prompt or steps: %+v", turns[0])
	}

	// Turn 1: same-message stdout preserved.
	if turns[1].Kind != "command" || turns[1].Prompt != "/status" || len(turns[1].Segments) != 1 || turns[1].Segments[0].Text != "Model: claude-opus-4-6" {
		t.Fatalf("same-message stdout not preserved: %+v", turns[1])
	}

	// Turn 2: empty stdout must not shadow stderr.
	if turns[2].Kind != "command" || turns[2].Prompt != "/cost" || len(turns[2].Segments) != 1 || turns[2].Segments[0].Text != "Quota warning" {
		t.Fatalf("stderr shadowed by empty stdout: %+v", turns[2])
	}
}
