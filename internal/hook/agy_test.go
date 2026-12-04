package hook

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/chenchaoyi/gtmux/internal/launchhost"
	"github.com/chenchaoyi/gtmux/internal/state"
)

func TestAgyClassifyPayload(t *testing.T) {
	cases := []struct {
		name    string
		event   string
		payload string
		want    Class
	}{
		{"session start", "SessionStart", `{"conversationId":"c1"}`, Class{Lifecycle: "SessionStart"}},
		{"first invocation opens turn", "PreInvocation", `{"invocationNum":1,"lastUserInput":"fix tests"}`, Class{Lifecycle: "UserPromptSubmit"}},
		{"zero invocation opens turn", "PreInvocation", `{"lastUserInput":"fix tests"}`, Class{Lifecycle: "UserPromptSubmit"}},
		{"subsequent invocation resumes turn", "PreInvocation", `{"invocationNum":3,"lastUserInput":"fix tests"}`, Class{Lifecycle: "Resumed"}},
		{"post tool clears wait", "PostToolUse", `{"toolCall":{"name":"run_command"}}`, Class{Lifecycle: "Resumed"}},
		{"pre tool stays telemetry", "PreToolUse", `{"toolCall":{"name":"run_command"}}`, Class{}},
		{"stop normal", "Stop", `{"terminationReason":"NO_TOOL_CALL"}`, Class{Lifecycle: "Stop"}},
		{"stop terminal step", "Stop", `{"terminationReason":"TERMINAL_STEP_TYPE"}`, Class{Lifecycle: "Stop"}},
		{"stop user canceled", "Stop", `{"terminationReason":"USER_CANCELED"}`, Class{Lifecycle: "Interrupt"}},
		{"stop error", "Stop", `{"terminationReason":"ERROR","error":"timeout"}`, Class{Lifecycle: "StopFailure"}},
		{"stop max invocations", "Stop", `{"terminationReason":"MAX_INVOCATIONS"}`, Class{Lifecycle: "StopFailure"}},
		{"stop token budget", "Stop", `{"terminationReason":"MAX_TOKEN_BUDGET_EXCEEDED"}`, Class{Lifecycle: "StopFailure"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := classifyPayload("agy", tc.event, "", []byte(tc.payload)); got != tc.want {
				t.Fatalf("classifyPayload(agy, %q) = %+v, want %+v", tc.event, got, tc.want)
			}
		})
	}
}

func TestAgyHookRunEmitsContractJSONAndRecordsState(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("TMUX_PANE", "%91")

	origStdout := agyHookStdout
	origStart := startHookWorker
	defer func() {
		agyHookStdout = origStdout
		startHookWorker = origStart
	}()

	// Verify sync detach triggers for non-detached agy hooks and stays off for --detached.
	if !shouldDetachSyncHook("agy", []string{"--agent", "agy", "Stop"}) {
		t.Fatal("non-detached agy hook should detach sync work")
	}
	if shouldDetachSyncHook("agy", []string{"--detached", "--agent", "agy", "Stop"}) {
		t.Fatal("--detached agy worker must not re-detach")
	}

	// Force synchronous execution in-process by returning false from startHookWorker so we
	// verify both stdout JSON contract and state mutations in one run.
	startHookWorker = func([]string, []byte, launchhost.Evidence, launchhost.AgentProcess) bool { return false }

	var buf bytes.Buffer
	agyHookStdout = &buf
	prePayload := `{"conversationId":"agy-sess-1","cwd":"/tmp/work","modelName":"gemini-4-neon-high","invocationNum":1,"hookEventName":"PreInvocation","lastUserInput":"<USER_REQUEST>\nRefactor parser\n</USER_REQUEST>\n<ADDITIONAL_METADATA>\nnow\n</ADDITIONAL_METADATA>"}`
	if rc := Run(strings.NewReader(prePayload), []string{"--agent", "agy", "PreInvocation"}); rc != 0 {
		t.Fatalf("PreInvocation rc = %d, want 0", rc)
	}
	if got := strings.TrimSpace(buf.String()); got != `{}` {
		t.Fatalf("PreInvocation stdout = %q, want {}", got)
	}
	if !state.Exists(state.ActivePath("%91")) {
		t.Fatal("PreInvocation(1) did not mark pane active")
	}
	if got := cleanAgyPromptText("<USER_REQUEST>\nRefactor parser\n</USER_REQUEST>\n<ADDITIONAL_METADATA>\nnow\n</ADDITIONAL_METADATA>"); got != "Refactor parser" {
		t.Fatalf("cleanAgyPromptText = %q", got)
	}

	// Stop emits required decision JSON so agy allows the loop to terminate cleanly.
	buf.Reset()
	stopPayload := `{"conversationId":"agy-sess-1","cwd":"/tmp/work","terminationReason":"NO_TOOL_CALL","fullyIdle":true}`
	if rc := Run(strings.NewReader(stopPayload), []string{"--agent", "agy", "Stop"}); rc != 0 {
		t.Fatalf("Stop rc = %d, want 0", rc)
	}
	var stopResp map[string]string
	if err := json.Unmarshal(buf.Bytes(), &stopResp); err != nil || stopResp["decision"] != "stop" {
		t.Fatalf("Stop stdout = %q, want JSON with decision=stop", buf.String())
	}
	if state.Exists(state.ActivePath("%91")) {
		t.Fatal("Stop did not clear active marker")
	}

	// User cancellation marks turn outcome as interrupted rather than finished.
	buf.Reset()
	cancelPayload := `{"conversationId":"agy-sess-1","cwd":"/tmp/work","terminationReason":"USER_CANCELED"}`
	if rc := Run(strings.NewReader(cancelPayload), []string{"--agent", "agy", "Stop"}); rc != 0 {
		t.Fatalf("Cancel Stop rc = %d, want 0", rc)
	}
	if got := state.ReadMarker(state.TurnOutcomePath("%91")); got != "interrupted" {
		t.Fatalf("TurnOutcome = %q, want interrupted", got)
	}

	// Detached worker must NOT print stdout JSON again.
	buf.Reset()
	if rc := Run(strings.NewReader(stopPayload), []string{"--detached", "--agent", "agy", "Stop"}); rc != 0 {
		t.Fatalf("detached Stop rc = %d", rc)
	}
	if buf.Len() != 0 {
		t.Fatalf("detached worker wrote stdout %q, want empty", buf.String())
	}
}

func TestAgySubagentHookIgnoredWithoutMutatingParent(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("TMUX_PANE", "%92")

	origStdout := agyHookStdout
	origStart := startHookWorker
	defer func() {
		agyHookStdout = origStdout
		startHookWorker = origStart
	}()
	startHookWorker = func([]string, []byte, launchhost.Evidence, launchhost.AgentProcess) bool { return false }

	var buf bytes.Buffer
	agyHookStdout = &buf

	// Start parent turn on %92.
	parentPayload := `{"conversationId":"parent-conv","rootConversationId":"parent-conv","cwd":"/tmp/work","invocationNum":1,"hookEventName":"PreInvocation","lastUserInput":"Parent task"}`
	if rc := Run(strings.NewReader(parentPayload), []string{"--agent", "agy", "PreInvocation"}); rc != 0 {
		t.Fatalf("parent PreInvocation rc = %d", rc)
	}
	if got := state.ReadMarker(state.ActivePath("%92")); got != "parent-conv" {
		t.Fatalf("active marker = %q, want parent-conv", got)
	}

	// Subagent Stop carrying rootConversationId != conversationId must still emit valid JSON
	// stdout ({"decision":"stop"}) while leaving parent active marker untouched.
	buf.Reset()
	subStopPayload := `{"conversationId":"child-subagent","rootConversationId":"parent-conv","cwd":"/tmp/work","terminationReason":"NO_TOOL_CALL","hookEventName":"Stop"}`
	if rc := Run(strings.NewReader(subStopPayload), []string{"--agent", "agy", "Stop"}); rc != 0 {
		t.Fatalf("subagent Stop rc = %d", rc)
	}
	if got := strings.TrimSpace(buf.String()); got != `{"decision":"stop"}` {
		t.Fatalf("subagent Stop stdout = %q, want decision=stop JSON", got)
	}
	if got := state.ReadMarker(state.ActivePath("%92")); got != "parent-conv" {
		t.Fatalf("subagent Stop clobbered parent active marker: %q", got)
	}
}

func TestAgySubagentWithoutRootIDIgnoredAcrossLifecycle(t *testing.T) {
	home := t.TempDir()
	agyHome := filepath.Join(home, "agy")
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, "share"))
	t.Setenv("AGY_HOME", agyHome)
	t.Setenv("TMUX_PANE", "%93")

	parentID := "11111111-2222-3333-4444-555555555555"
	childID := "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"

	// Plant parent transcript recording invoke_subagent output for childID (matches real JSONL escaping).
	parentLog := filepath.Join(agyHome, "brain", parentID, ".system_generated", "logs", "transcript.jsonl")
	if err := os.MkdirAll(filepath.Dir(parentLog), 0o755); err != nil {
		t.Fatal(err)
	}
	parentLines := strings.Join([]string{
		`{"step_index":0,"source":"USER_EXPLICIT","type":"USER_INPUT","status":"DONE","content":"<USER_REQUEST>\nAudit the app\n</USER_REQUEST>"}`,
		`{"step_index":1,"source":"MODEL","type":"GENERIC","status":"DONE","content":"Created the following subagent:\n{\n  \"conversationId\": \"` + childID + `\"\n}"}`,
	}, "\n") + "\n"
	if err := os.WriteFile(parentLog, []byte(parentLines), 0o644); err != nil {
		t.Fatal(err)
	}

	origStdout := agyHookStdout
	origStart := startHookWorker
	defer func() {
		agyHookStdout = origStdout
		startHookWorker = origStart
	}()
	startHookWorker = func([]string, []byte, launchhost.Evidence, launchhost.AgentProcess) bool { return false }

	var buf bytes.Buffer
	agyHookStdout = &buf

	// Start parent turn on %93 (no rootConversationId, matching real agy hooks).
	parentPayload := `{"conversationId":"` + parentID + `","cwd":"/tmp/work","invocationNum":1,"hookEventName":"PreInvocation","lastUserInput":"<USER_REQUEST>\nAudit the app\n</USER_REQUEST>"}`
	if rc := Run(strings.NewReader(parentPayload), []string{"--agent", "agy", "PreInvocation"}); rc != 0 {
		t.Fatalf("parent PreInvocation rc = %d", rc)
	}
	if got := state.ReadMarker(state.ActivePath("%93")); got != parentID {
		t.Fatalf("active marker = %q, want %s", got, parentID)
	}

	// 1. Subagent SessionStart fires BEFORE child transcript exists, omitting rootConversationId.
	buf.Reset()
	subStart := `{"conversationId":"` + childID + `","cwd":"/tmp/work","hookEventName":"SessionStart"}`
	if rc := Run(strings.NewReader(subStart), []string{"--agent", "agy", "SessionStart"}); rc != 0 {
		t.Fatalf("subagent SessionStart rc = %d", rc)
	}
	if got := strings.TrimSpace(buf.String()); got != `{}` {
		t.Fatalf("subagent SessionStart stdout = %q, want {}", got)
	}

	// 2. Child transcript now opens with SYSTEM_MESSAGE + promptless tool calls; PreInvocation and Stop fire without rootConversationId.
	childLog := filepath.Join(agyHome, "brain", childID, ".system_generated", "logs", "transcript.jsonl")
	if err := os.MkdirAll(filepath.Dir(childLog), 0o755); err != nil {
		t.Fatal(err)
	}
	childLines := strings.Join([]string{
		`{"step_index":0,"source":"SYSTEM","type":"SYSTEM_MESSAGE","status":"DONE","content":"Perform a deep audit..."}`,
		`{"step_index":1,"source":"MODEL","type":"PLANNER_RESPONSE","status":"DONE","tool_calls":[{"id":"c1","name":"read_file","args":{}}]}`,
	}, "\n") + "\n"
	if err := os.WriteFile(childLog, []byte(childLines), 0o644); err != nil {
		t.Fatal(err)
	}

	buf.Reset()
	subPre := `{"conversationId":"` + childID + `","transcriptPath":"` + childLog + `","cwd":"/tmp/work","invocationNum":1,"hookEventName":"PreInvocation"}`
	if rc := Run(strings.NewReader(subPre), []string{"--agent", "agy", "PreInvocation"}); rc != 0 {
		t.Fatalf("subagent PreInvocation rc = %d", rc)
	}
	if got := strings.TrimSpace(buf.String()); got != `{}` {
		t.Fatalf("subagent PreInvocation stdout = %q, want {}", got)
	}

	buf.Reset()
	subStop := `{"conversationId":"` + childID + `","transcriptPath":"` + childLog + `","cwd":"/tmp/work","terminationReason":"NO_TOOL_CALL","hookEventName":"Stop"}`
	if rc := Run(strings.NewReader(subStop), []string{"--agent", "agy", "Stop"}); rc != 0 {
		t.Fatalf("subagent Stop rc = %d", rc)
	}
	if got := strings.TrimSpace(buf.String()); got != `{"decision":"stop"}` {
		t.Fatalf("subagent Stop stdout = %q, want decision=stop", got)
	}

	// Parent active marker must remain parentID, never overwritten or cleared by child.
	if got := state.ReadMarker(state.ActivePath("%93")); got != parentID {
		t.Fatalf("parent active marker was clobbered: got %q, want %s", got, parentID)
	}
}

// PBI-002: Antigravity subagent hooks with non-empty lastUserInput and >256KB
// transcript_full.jsonl still get filtered via compact transcript.jsonl, and
// StopFailure/SessionStart clear stale bg and usagewarn markers.
func TestPBI002_AgySubagentLastUserInputAndMarkerCleanup(t *testing.T) {
	hermeticEnv(t)
	agyHome := t.TempDir()
	t.Setenv("AGY_HOME", agyHome)
	t.Setenv("TMUX_PANE", "%94")

	parentID := "aaaa1111-1111-4111-8111-111111111111"
	childID := "bbbb2222-2222-4222-8222-222222222222"
	logDir := filepath.Join(agyHome, "brain", parentID, ".system_generated", "logs")
	if err := os.MkdirAll(logDir, 0o755); err != nil {
		t.Fatal(err)
	}
	// Compact transcript.jsonl records the spawn; transcript_full.jsonl overflows 256KB afterward.
	spawnLine := `{"step_index":1,"source":"MODEL","type":"GENERIC","status":"DONE","content":"Created the following subagent:\n{\"conversationId\":\"` + childID + `\"}"}` + "\n"
	if err := os.WriteFile(filepath.Join(logDir, "transcript.jsonl"), []byte(spawnLine), 0o644); err != nil {
		t.Fatal(err)
	}
	filler := strings.Repeat("x", 300*1024)
	if err := os.WriteFile(filepath.Join(logDir, "transcript_full.jsonl"), []byte(spawnLine+`{"step_index":2,"content":"`+filler+`"}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_ = state.WriteMarker(state.ActivePath("%94"), parentID)

	// Subagent PreInvocation carrying a non-empty lastUserInput must STILL be filtered.
	raw := []byte(`{"conversationId":"` + childID + `","lastUserInput":"Audit settings","hookEventName":"PreInvocation"}`)
	if !isAgySubagentHook("%94", raw) {
		t.Fatal("expected subagent hook with non-empty lastUserInput and >256KB full log to be filtered")
	}

	// StopFailure clears stale bg marker, and SessionStart clears stale usagewarn marker.
	origStdout := agyHookStdout
	origStart := startHookWorker
	defer func() {
		agyHookStdout = origStdout
		startHookWorker = origStart
	}()
	startHookWorker = func([]string, []byte, launchhost.Evidence, launchhost.AgentProcess) bool { return false }
	var buf bytes.Buffer
	agyHookStdout = &buf

	_ = state.WriteBackground("%94", 2, "stale cmd")
	_ = state.WriteMarker(state.UsageWarnPath("%94"), "ctx 92%")
	stopFail := `{"conversationId":"` + parentID + `","cwd":"/tmp/work","terminationReason":"ERROR"}`
	if rc := Run(strings.NewReader(stopFail), []string{"--detached", "--agent", "agy", "Stop"}); rc != 0 {
		t.Fatalf("StopFailure rc = %d", rc)
	}
	if n, _ := state.ReadBackground("%94"); n != 0 {
		t.Fatalf("StopFailure left stale bg marker count=%d", n)
	}
	sessStart := `{"conversationId":"cccc3333-3333-4333-8333-333333333333","cwd":"/tmp/work"}`
	if rc := Run(strings.NewReader(sessStart), []string{"--detached", "--agent", "agy", "SessionStart"}); rc != 0 {
		t.Fatalf("SessionStart rc = %d", rc)
	}
	if got := state.ReadMarker(state.UsageWarnPath("%94")); got != "" {
		t.Fatalf("SessionStart left stale usagewarn marker %q", got)
	}
}
