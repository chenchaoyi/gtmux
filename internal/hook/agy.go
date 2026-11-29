package hook

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/chenchaoyi/gtmux/internal/transcript"
)

// agyHookStdout is where agy hook contract JSON responses are written. Replaced in tests.
var agyHookStdout io.Writer = os.Stdout

// writeAgyHookResponse emits the JSON object Antigravity CLI expects on stdout for every
// hook command. Detached workers skip writing because the synchronous front-end already
// answered agy before handing off slow work.
func writeAgyHookResponse(agentKey, rawEvent string, args []string) {
	if agentKey != "agy" || argsHave(args, "--detached") {
		return
	}
	if rawEvent == "Stop" {
		_, _ = fmt.Fprintln(agyHookStdout, `{"decision":"stop"}`)
		return
	}
	_, _ = fmt.Fprintln(agyHookStdout, `{}`)
}

// classifyAgyPayload refines agy lifecycle events using payload fields documented in the
// Antigravity hooks contract:
//   - PreInvocation fires before every model call in a turn; only the opening call
//     (invocationNum <= 1) starts a user turn, while later calls act as Resumed so they
//     do not double-count user prompts or emit duplicate receipts.
//   - Stop carries terminationReason to distinguish normal completion, cancellation, and
//     execution failures.
func classifyAgyPayload(event string, c Class, raw []byte) Class {
	var p struct {
		InvocationNum     int    `json:"invocationNum"`
		TerminationReason string `json:"terminationReason"`
	}
	_ = json.Unmarshal(raw, &p)
	switch event {
	case "PreInvocation":
		if p.InvocationNum > 1 {
			return Class{Lifecycle: "Resumed"}
		}
		return c
	case "Stop":
		switch p.TerminationReason {
		case "USER_CANCELED":
			return Class{Lifecycle: "Interrupt"}
		case "ERROR", "MAX_INVOCATIONS", "MAX_FORCED_INVOCATIONS", "MAX_TOKEN_BUDGET_EXCEEDED":
			return Class{Lifecycle: "StopFailure"}
		default:
			return c
		}
	}
	return c
}

// cleanAgyPromptText unwraps the <USER_REQUEST> envelope agy writes around user input
// and strips standalone <SYSTEM_MESSAGE> blocks using the shared transcript cleaner.
func cleanAgyPromptText(raw string) string {
	return transcript.CleanAgyUserContent(raw)
}

var (
	reAgyBgTaskID    = regexp.MustCompile(`Tool is running as a background task with task id:\s*([^\s\\]+)`)
	reAgyBgTaskDesc  = regexp.MustCompile(`Task Description:\s*([^\r\n]+)`)
	reAgySubCreated  = regexp.MustCompile(`"conversationId":\s*"([0-9a-fA-F-]{8,})"`)
	reAgySysSender   = regexp.MustCompile(`sender=([^\s]+)`)
	reAgySysTaskDone = regexp.MustCompile(`Task id "([^"]+)" (?:finished|was killed|terminated)`)
	reAgyUUID        = regexp.MustCompile(`[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}`)
)

const agyBgTailBytes = 128 * 1024

// summarizeAgyBackground inspects Antigravity's Stop payload (`fullyIdle`) and bounded
// transcript tail to report in-flight background commands and subagents (`bg_count`, `bg_text`).
//
//   - `fullyIdle: true` guarantees zero background tasks in flight -> (0, "").
//   - `fullyIdle: false` guarantees at least one background task/subagent in flight ->
//     returns (max(count, 1), label).
//   - `fullyIdle == nil` (e.g. proto3 default-false omission) reports active tasks
//     started since the latest explicit user input in the transcript, avoiding false
//     positives on minimal synthetic payloads that omit `fullyIdle`.
func summarizeAgyBackground(fullyIdle *bool, transcriptPath, sessionID string) (int, string) {
	if fullyIdle != nil && *fullyIdle {
		return 0, ""
	}
	lines := readAgyTranscriptTail(transcriptPath, sessionID)
	count, label := scanAgyActiveTasks(lines, true)
	if count == 0 && fullyIdle != nil && !*fullyIdle {
		// An earlier turn's long-running task or daemon may have started before the
		// latest USER_INPUT; broaden to the full bounded tail before falling back.
		count, label = scanAgyActiveTasks(lines, false)
		if count == 0 {
			count = 1
		}
	}
	if r := []rune(strings.TrimSpace(label)); len(r) > bgLabelMax {
		label = strings.TrimSpace(string(r[:bgLabelMax-1])) + "…"
	} else {
		label = strings.TrimSpace(label)
	}
	return count, label
}

func readAgyTranscriptTail(transcriptPath, sessionID string) []string {
	candidates := make([]string, 0, 3)
	if strings.TrimSpace(transcriptPath) != "" {
		dir := filepath.Dir(transcriptPath)
		// Prefer transcript_full.jsonl beside transcript.jsonl so long tool outputs do
		// not truncate trailing SYSTEM_MESSAGE completion blocks.
		candidates = append(candidates, filepath.Join(dir, "transcript_full.jsonl"), transcriptPath)
	}
	if sessionID != "" && !strings.ContainsAny(sessionID, `/\`) && !strings.Contains(sessionID, "..") {
		base := filepath.Join(transcript.AgyHome(), "brain", sessionID, ".system_generated", "logs")
		candidates = append(candidates,
			filepath.Join(base, "transcript_full.jsonl"),
			filepath.Join(base, "transcript.jsonl"),
		)
	}
	for _, p := range candidates {
		f, err := os.Open(p)
		if err != nil {
			continue
		}
		st, err := f.Stat()
		if err != nil {
			_ = f.Close()
			continue
		}
		var start int64
		if st.Size() > agyBgTailBytes {
			start = st.Size() - agyBgTailBytes
			_, _ = f.Seek(start, io.SeekStart)
		}
		buf, err := io.ReadAll(f)
		_ = f.Close()
		if err != nil || len(buf) == 0 {
			continue
		}
		raw := string(buf)
		if start > 0 {
			if nl := strings.IndexByte(raw, '\n'); nl >= 0 {
				raw = raw[nl+1:]
			}
		}
		return strings.Split(strings.TrimSpace(raw), "\n")
	}
	return nil
}

type agyTrackedTask struct {
	id        string
	label     string
	timerCond string
}

func unquoteAgyArg(v string) string {
	v = strings.TrimSpace(v)
	if len(v) >= 2 && v[0] == '"' && v[len(v)-1] == '"' {
		var s string
		if json.Unmarshal([]byte(v), &s) == nil {
			return s
		}
		return strings.Trim(v, `"`)
	}
	return v
}

func scanAgyActiveTasks(lines []string, sinceLastUserTurn bool) (int, string) {
	if len(lines) == 0 {
		return 0, ""
	}
	type step struct {
		Source    string `json:"source"`
		Type      string `json:"type"`
		Content   string `json:"content"`
		ToolCalls []struct {
			Name string            `json:"name"`
			Args map[string]string `json:"args"`
		} `json:"tool_calls"`
	}
	parsed := make([]step, 0, len(lines))
	startIdx := 0
	for _, raw := range lines {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		var s step
		if json.Unmarshal([]byte(raw), &s) != nil {
			continue
		}
		if sinceLastUserTurn && s.Type == "USER_INPUT" && (s.Source == "" || s.Source == "USER_EXPLICIT") {
			startIdx = len(parsed)
		}
		parsed = append(parsed, s)
	}

	var order []agyTrackedTask
	removeID := func(id string) {
		if id == "" {
			return
		}
		next := order[:0]
		for _, item := range order {
			if item.id == id || item.timerCond == "any" || item.timerCond == id {
				continue
			}
			next = append(next, item)
		}
		order = next
	}

	var pendingCmdSummaries []string
	var pendingSubRoles []string
	pendingTimerCond := ""

	for _, s := range parsed[startIdx:] {
		switch s.Type {
		case "PLANNER_RESPONSE":
			pendingCmdSummaries = nil
			pendingSubRoles = nil
			pendingTimerCond = ""
			for _, tc := range s.ToolCalls {
				switch tc.Name {
				case "run_command":
					sum := unquoteAgyArg(tc.Args["toolSummary"])
					cmd := firstMeaningfulCommand(unquoteAgyArg(tc.Args["CommandLine"]))
					if cmd != "" {
						pendingCmdSummaries = append(pendingCmdSummaries, cmd)
					} else {
						pendingCmdSummaries = append(pendingCmdSummaries, sum)
					}
				case "schedule":
					pendingTimerCond = unquoteAgyArg(tc.Args["TimerCondition"])
				case "manage_task":
					if unquoteAgyArg(tc.Args["Action"]) == "kill" {
						removeID(unquoteAgyArg(tc.Args["TaskId"]))
					}
				case "invoke_subagent":
					role := unquoteAgyArg(tc.Args["Role"])
					if role == "" {
						role = unquoteAgyArg(tc.Args["TypeName"])
					}
					pendingSubRoles = append(pendingSubRoles, role)
				case "manage_subagents":
					act := unquoteAgyArg(tc.Args["Action"])
					if act == "kill_all" {
						next := order[:0]
						for _, item := range order {
							if strings.Contains(item.id, "/task-") {
								next = append(next, item)
							}
						}
						order = next
					} else if act == "kill" {
						for _, id := range reAgyUUID.FindAllString(tc.Args["ConversationIds"], -1) {
							removeID(id)
						}
					}
				}
			}
		case "GENERIC":
			if m := reAgyBgTaskID.FindStringSubmatch(s.Content); len(m) == 2 {
				id := m[1]
				label := ""
				if len(pendingCmdSummaries) > 0 {
					label = pendingCmdSummaries[0]
					pendingCmdSummaries = pendingCmdSummaries[1:]
				}
				if label == "" {
					if dm := reAgyBgTaskDesc.FindStringSubmatch(s.Content); len(dm) == 2 {
						label = firstMeaningfulCommand(dm[1])
					}
				}
				order = append(order, agyTrackedTask{id: id, label: label, timerCond: pendingTimerCond})
				pendingTimerCond = ""
			}
			if strings.Contains(s.Content, "Created the following subagent:") {
				if sm := reAgySubCreated.FindStringSubmatch(s.Content); len(sm) == 2 {
					role := "subagent"
					if len(pendingSubRoles) > 0 && pendingSubRoles[0] != "" {
						role = pendingSubRoles[0]
						pendingSubRoles = pendingSubRoles[1:]
					}
					order = append(order, agyTrackedTask{id: sm[1], label: role})
				}
			}
		case "SYSTEM_MESSAGE":
			for _, sm := range reAgySysSender.FindAllStringSubmatch(s.Content, -1) {
				removeID(sm[1])
			}
			for _, dm := range reAgySysTaskDone.FindAllStringSubmatch(s.Content, -1) {
				removeID(dm[1])
			}
		}
	}

	if len(order) == 0 {
		return 0, ""
	}
	label := order[len(order)-1].label
	if label == "" {
		for i := len(order) - 1; i >= 0; i-- {
			if order[i].label != "" {
				label = order[i].label
				break
			}
		}
	}
	return len(order), label
}
