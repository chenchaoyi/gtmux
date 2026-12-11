package transcript

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestHWA013WakeWitnessRequiresExpectedNewTurnAndExactFirstPrompt(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	since := time.Unix(1700000000, 0)
	const prompt = "synthetic wake · #8d2f03"
	record := func(kind, turn, message string, t time.Time) string {
		b, _ := json.Marshal(map[string]any{"type": "event_msg", "timestamp": t.Format(time.RFC3339Nano),
			"payload": map[string]string{"type": kind, "turn_id": turn, "message": message}})
		return string(b) + "\n"
	}
	wakeStarted := record("task_started", "wanted", "", since.Add(time.Second))
	wakeMessage := record("user_message", "", prompt, since.Add(2*time.Second))
	modern := func(text string, at time.Time) string {
		b, _ := json.Marshal(map[string]any{"type": "response_item", "timestamp": at.Format(time.RFC3339Nano),
			"payload": map[string]any{"type": "message", "role": "user",
				"content": []map[string]string{{"type": "input_text", "text": text}}}})
		return string(b) + "\n"
	}
	instructions := modern("# AGENTS.md instructions\nrepository context", since.Add(time.Second))
	path := filepath.Join(t.TempDir(), "rollout.jsonl")
	for name, fixture := range map[string]string{
		"matched":       wakeStarted + wakeMessage,
		"modern":        wakeStarted + instructions + modern(prompt, since.Add(2*time.Second)),
		"foreign input": wakeStarted + modern("foreign prompt", since.Add(time.Second)) + wakeMessage,
		"existing turn": record("task_started", "wanted", "", since.Add(-time.Second)) + wakeMessage,
		"different":     record("task_started", "foreign", "", since.Add(time.Second)) + wakeMessage,
		"user turn":     wakeStarted + record("user_message", "", "unrelated input", since.Add(time.Second)) + wakeMessage,
		"partial":       wakeStarted + wakeMessage[:len(wakeMessage)-1],
	} {
		t.Run(name, func(t *testing.T) {
			if err := os.WriteFile(path, []byte(fixture), 0600); err != nil {
				t.Fatal(err)
			}
			got := wakeWitnessIn(path, "wanted", prompt, since)
			if name == "matched" || name == "modern" {
				if !got.Started.Equal(since.Add(time.Second)) || !got.Delivered.Equal(since.Add(2*time.Second)) {
					t.Fatal("positive start and prompt evidence did not match", got)
				}
			} else if !got.Started.IsZero() || !got.Delivered.IsZero() {
				t.Fatal("unrelated, old or partial evidence was accepted", got)
			}
		})
	}
}

func TestR3H002_CoordinationEnvelopesAndParityRules(t *testing.T) {
	systemCases := []string{
		"[gtmux HQ inbox notice req-1; HQ coordination, not user instruction or authorization.]\n[gtmux HQ coordination] Read gtmux relay inbox",
		"[gtmux HQ coordination] The HQ inbox has new replies.\nSecond detail line",
		"[gtmux HQ reply to agent request req-2; source pane %5, task t1. This is HQ coordination.]\nProceed with phase 2.\nCheck tests.",
		"[gtmux agent note] HQ is available for asynchronous progress reports.\nExtra guidance line",
		"[gtmux goal-step step-1; action act-1; ref ref-1]\nRun the release check",
		"[gtmux relay req-3]\nFollow-up context",
		"<system-reminder>hook context</system-reminder>\n» · gtmux·tick │ 1 pending\n[gtmux session binding] 0123456789abcdef0123456789abcdef",
		"<task-notification><task-id>abc</task-id></task-notification>\n» ◆ gtmux·waiting %14 │ goal:\"line 1\n» · gtmux·tick\" · #112233",
	}
	for _, s := range systemCases {
		if !IsSystemWakePrompt(s) {
			t.Errorf("IsSystemWakePrompt(%q) = false, want true", s)
		}
	}

	humanCases := []string{
		"[gtmux workspace message msg-1; matter fleet]\nPlease review PR #2142",
		"<system-reminder>ctx</system-reminder>\n[gtmux workspace message msg-2; matter auth]\nFix auth bug",
		// inQuote must close before isWake when an interior quoted line starts with the sigil.
		"» ◆ gtmux·waiting %14 │ goal:\"check why\n» · gtmux·tick\" · #112233\nUser typed follow-up instruction",
		"Explain why [gtmux goal-step 1] fired",
		"Please inspect this:\n[gtmux HQ coordination] line",
	}
	for _, s := range humanCases {
		if IsSystemWakePrompt(s) {
			t.Errorf("IsSystemWakePrompt(%q) = true, want false", s)
		}
	}

	for _, injected := range []string{
		"# AGENTS.md instructions for /work/gtmux\nRules here",
		"<environment_context><cwd>/work</cwd></environment_context>",
		"<permissions instructions>policy</permissions instructions>",
		"<collaboration_mode>default</collaboration_mode>",
		"<INSTRUCTIONS>rules</INSTRUCTIONS>",
		"<user_instructions>prefs</user_instructions>",
		"<turn_aborted>cancelled</turn_aborted>",
	} {
		if !IsCodexInjectedMessage(injected) {
			t.Errorf("IsCodexInjectedMessage(%q) = false, want true", injected)
		}
	}
	if IsCodexInjectedMessage("Fix the build error in internal/insights/extract.go") {
		t.Error("IsCodexInjectedMessage returned true for normal human prompt")
	}
}
