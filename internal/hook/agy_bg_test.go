package hook

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/chenchaoyi/gtmux/internal/state"
)

// AGY-BG-001: Antigravity Stop hook records in-flight background commands and subagents
// when fullyIdle is false (or omitted with unclosed turn tasks) and clears on fullyIdle:true.
func TestAGYBG001_StopHookBackgroundLifecycle(t *testing.T) {
	hermeticEnv(t)
	agyHome := t.TempDir()
	t.Setenv("AGY_HOME", agyHome)
	t.Setenv("TMUX_PANE", "%20")

	origStdout := agyHookStdout
	t.Cleanup(func() { agyHookStdout = origStdout })
	var sink strings.Builder
	agyHookStdout = &sink

	sessID := "eb857b74-63c6-42fd-8469-cc01c3053a94"
	logDir := filepath.Join(agyHome, "brain", sessID, ".system_generated", "logs")
	if err := os.MkdirAll(logDir, 0o755); err != nil {
		t.Fatal(err)
	}
	txPath := filepath.Join(logDir, "transcript.jsonl")

	writeTx := func(lines ...string) {
		t.Helper()
		if err := os.WriteFile(txPath, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	// 1. Stop with fullyIdle:false and a backgrounded run_command + active subagent.
	writeTx(
		`{"step_index":1,"source":"USER_EXPLICIT","type":"USER_INPUT","status":"DONE","content":"Watch CI and audit"}`,
		`{"step_index":2,"source":"MODEL","type":"PLANNER_RESPONSE","status":"DONE","tool_calls":[{"name":"run_command","args":{"CommandLine":"\"python3 watch_ci.py --workflow ci.yml\"","toolSummary":"\"Watch PR CI\""}},{"name":"invoke_subagent","args":{"Role":"\"Mobile UI Auditor\"","TypeName":"\"research\""}}]}`,
		`{"step_index":3,"source":"MODEL","type":"GENERIC","status":"RUNNING","content":"Created At: 2026-11-29T07:44:00+08:00\nTool is running as a background task with task id: eb857b74-63c6-42fd-8469-cc01c3053a94/task-3413\nTask Description: python3 watch_ci.py --workflow ci.yml"}`,
		`{"step_index":4,"source":"MODEL","type":"GENERIC","status":"DONE","content":"Created the following subagent:\n{\n  \"conversationId\": \"11111111-2222-3333-4444-555555555555\"\n}"}`,
	)

	stopFalse := `{"conversationId":"` + sessID + `","cwd":"/tmp/work","transcriptPath":"` + txPath + `","terminationReason":"NO_TOOL_CALL","fullyIdle":false}`
	if rc := Run(strings.NewReader(stopFalse), []string{"--detached", "--agent", "agy", "Stop"}); rc != 0 {
		t.Fatalf("Stop(fullyIdle:false) rc = %d, want 0", rc)
	}
	n, label := state.ReadBackground("%20")
	if n != 2 || label != "Mobile UI Auditor" {
		t.Fatalf("after dual bg launch: ReadBackground = (%d, %q), want (2, %q)", n, label, "Mobile UI Auditor")
	}

	// 2. Subagent finishes via SYSTEM_MESSAGE while run_command remains running, and proto3 omits fullyIdle:false.
	writeTx(
		`{"step_index":1,"source":"USER_EXPLICIT","type":"USER_INPUT","status":"DONE","content":"Watch CI and audit"}`,
		`{"step_index":2,"source":"MODEL","type":"PLANNER_RESPONSE","status":"DONE","tool_calls":[{"name":"run_command","args":{"CommandLine":"\"export FOO=1\\npython3 watch_ci.py --workflow ci.yml\"","toolSummary":"\"Watch PR CI\""}},{"name":"invoke_subagent","args":{"Role":"\"Mobile UI Auditor\"","TypeName":"\"research\""}}]}`,
		`{"step_index":3,"source":"MODEL","type":"GENERIC","status":"RUNNING","content":"Tool is running as a background task with task id: eb857b74-63c6-42fd-8469-cc01c3053a94/task-3413\nTask Description: python3 watch_ci.py --workflow ci.yml"}`,
		`{"step_index":4,"source":"MODEL","type":"GENERIC","status":"DONE","content":"Created the following subagent:\n{\n  \"conversationId\": \"11111111-2222-3333-4444-555555555555\"\n}"}`,
		`{"step_index":5,"source":"SYSTEM","type":"SYSTEM_MESSAGE","status":"DONE","content":"[Message] sender=11111111-2222-3333-4444-555555555555 priority=MESSAGE_PRIORITY_HIGH content=Done"}`,
	)
	stopOmitted := `{"conversationId":"` + sessID + `","cwd":"/tmp/work","transcriptPath":"` + txPath + `","terminationReason":"NO_TOOL_CALL"}`
	if rc := Run(strings.NewReader(stopOmitted), []string{"--detached", "--agent", "agy", "Stop"}); rc != 0 {
		t.Fatalf("Stop(omitted fullyIdle) rc = %d, want 0", rc)
	}
	n, label = state.ReadBackground("%20")
	if n != 1 || label != "python3 watch_ci.py --workflow ci.yml" {
		t.Fatalf("after subagent completion: ReadBackground = (%d, %q), want (1, %q)", n, label, "python3 watch_ci.py --workflow ci.yml")
	}

	// 3. Stop with fullyIdle:true clears the background marker immediately.
	stopTrue := `{"conversationId":"` + sessID + `","cwd":"/tmp/work","transcriptPath":"` + txPath + `","terminationReason":"NO_TOOL_CALL","fullyIdle":true}`
	if rc := Run(strings.NewReader(stopTrue), []string{"--detached", "--agent", "agy", "Stop"}); rc != 0 {
		t.Fatalf("Stop(fullyIdle:true) rc = %d, want 0", rc)
	}
	if n, _ := state.ReadBackground("%20"); n != 0 {
		t.Fatalf("after fullyIdle:true: ReadBackground count = %d, want 0", n)
	}
}
