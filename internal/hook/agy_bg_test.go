package hook

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/chenchaoyi/gtmux/internal/notify"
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

// BG-SUB-002: Antigravity Stop hook stores all active subagents/tasks as bg_items
// and suppresses premature desktop done notifications while bgCount > 0.
func TestBGSUB002_StopRecordsItemsAndSuppressesPrematureDoneNotify(t *testing.T) {
	hermeticEnv(t)
	agyHome := t.TempDir()
	t.Setenv("AGY_HOME", agyHome)
	t.Setenv("TMUX_PANE", "%22")

	origStdout := agyHookStdout
	origSend := sendDesktopNotification
	t.Cleanup(func() {
		agyHookStdout = origStdout
		sendDesktopNotification = origSend
	})
	var sink strings.Builder
	agyHookStdout = &sink
	var sent []notify.Options
	sendDesktopNotification = func(o notify.Options) { sent = append(sent, o) }

	sessID := "eb857b74-63c6-42fd-8469-cc01c3053a99"
	logDir := filepath.Join(agyHome, "brain", sessID, ".system_generated", "logs")
	if err := os.MkdirAll(logDir, 0o755); err != nil {
		t.Fatal(err)
	}
	txPath := filepath.Join(logDir, "transcript.jsonl")
	tx := strings.Join([]string{
		`{"step_index":1,"source":"USER_EXPLICIT","type":"USER_INPUT","status":"DONE","content":"Audit all settings"}`,
		`{"step_index":2,"source":"MODEL","type":"PLANNER_RESPONSE","status":"DONE","tool_calls":[{"name":"invoke_subagent","args":{"Role":"\"Web and CLI Settings Auditor\"","TypeName":"\"research\""}},{"name":"invoke_subagent","args":{"Role":"\"macOS Preferences UX Auditor\"","TypeName":"\"research\""}},{"name":"invoke_subagent","args":{"Role":"\"Mobile Settings UX Auditor\"","TypeName":"\"research\""}}]}`,
		`{"step_index":3,"source":"MODEL","type":"GENERIC","status":"DONE","content":"Created the following subagent:\n{\"conversationId\":\"11111111-1111-1111-1111-111111111111\"}"}`,
		`{"step_index":4,"source":"MODEL","type":"GENERIC","status":"DONE","content":"Created the following subagent:\n{\"conversationId\":\"22222222-2222-2222-2222-222222222222\"}"}`,
		`{"step_index":5,"source":"MODEL","type":"GENERIC","status":"DONE","content":"Created the following subagent:\n{\"conversationId\":\"33333333-3333-3333-3333-333333333333\"}"}`,
	}, "\n") + "\n"
	if err := os.WriteFile(txPath, []byte(tx), 0o600); err != nil {
		t.Fatal(err)
	}

	stopFalse := `{"conversationId":"` + sessID + `","cwd":"/tmp/work","transcriptPath":"` + txPath + `","terminationReason":"NO_TOOL_CALL","fullyIdle":false}`
	if rc := Run(strings.NewReader(stopFalse), []string{"--detached", "--agent", "agy", "Stop"}); rc != 0 {
		t.Fatalf("Stop(fullyIdle:false) rc = %d, want 0", rc)
	}
	n, _, items := state.ReadBackgroundDetail("%22")
	if n != 3 || len(items) != 3 {
		t.Fatalf("ReadBackgroundDetail = (%d, %+v), want 3 subagent items", n, items)
	}
	for i, want := range []string{"Web and CLI Settings Auditor", "macOS Preferences UX Auditor", "Mobile Settings UX Auditor"} {
		if items[i].Kind != "subagent" || items[i].Label != want {
			t.Fatalf("items[%d] = %+v, want subagent %q", i, items[i], want)
		}
	}
	if len(sent) != 0 {
		t.Fatalf("expected done desktop notification to be suppressed while subagents run, got %+v", sent)
	}

	// Once fullyIdle:true arrives, background clears and done notification is allowed.
	stopTrue := `{"conversationId":"` + sessID + `","cwd":"/tmp/work","transcriptPath":"` + txPath + `","terminationReason":"NO_TOOL_CALL","fullyIdle":true}`
	if rc := Run(strings.NewReader(stopTrue), []string{"--detached", "--agent", "agy", "Stop"}); rc != 0 {
		t.Fatalf("Stop(fullyIdle:true) rc = %d, want 0", rc)
	}
	if n, _, _ := state.ReadBackgroundDetail("%22"); n != 0 {
		t.Fatalf("after fullyIdle:true: count = %d, want 0", n)
	}
	if len(sent) != 1 || sent[0].Kind != "done" {
		t.Fatalf("after fullyIdle:true: sent = %+v, want 1 done notification", sent)
	}
}
