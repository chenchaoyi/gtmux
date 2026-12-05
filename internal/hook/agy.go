package hook

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/chenchaoyi/gtmux/internal/resume"
	"github.com/chenchaoyi/gtmux/internal/state"
	"github.com/chenchaoyi/gtmux/internal/tmux"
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
// transcript tail to report in-flight background commands and subagents (`bg_count`,
// `bg_text`, and structured `bg_items`).
//
//   - `fullyIdle: true` guarantees zero background tasks in flight -> (0, "", nil).
//   - `fullyIdle: false` guarantees at least one background task/subagent in flight ->
//     returns (max(count, 1), label, items).
//   - `fullyIdle == nil` (e.g. proto3 default-false omission) reports active tasks
//     started since the latest explicit user input in the transcript, avoiding false
//     positives on minimal synthetic payloads that omit `fullyIdle`.
func summarizeAgyBackground(fullyIdle *bool, transcriptPath, sessionID string) (int, string, []state.BackgroundItem) {
	if fullyIdle != nil && *fullyIdle {
		return 0, "", nil
	}
	lines := readAgyTranscriptTail(transcriptPath, sessionID)
	count, label, items := scanAgyActiveTasks(lines, true)
	if count == 0 && fullyIdle != nil && !*fullyIdle {
		// An earlier turn's long-running task or daemon may have started before the
		// latest USER_INPUT; broaden to the full bounded tail before falling back.
		count, label, items = scanAgyActiveTasks(lines, false)
		if count == 0 {
			count = 1
		}
	}
	label = clampBgLabel(label)
	return count, label, items
}

func clampBgLabel(label string) string {
	label = strings.TrimSpace(label)
	if r := []rune(label); len(r) > bgLabelMax {
		return strings.TrimSpace(string(r[:bgLabelMax-1])) + "…"
	}
	return label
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
	kind      string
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

func scanAgyActiveTasks(lines []string, sinceLastUserTurn bool) (int, string, []state.BackgroundItem) {
	if len(lines) == 0 {
		return 0, "", nil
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
				order = append(order, agyTrackedTask{id: id, kind: "task", label: label, timerCond: pendingTimerCond})
				pendingTimerCond = ""
			}
			if strings.Contains(s.Content, "Created the following subagent:") {
				if sm := reAgySubCreated.FindStringSubmatch(s.Content); len(sm) == 2 {
					role := "subagent"
					if len(pendingSubRoles) > 0 && pendingSubRoles[0] != "" {
						role = pendingSubRoles[0]
						pendingSubRoles = pendingSubRoles[1:]
					}
					order = append(order, agyTrackedTask{id: sm[1], kind: "subagent", label: role})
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
		return 0, "", nil
	}
	items := make([]state.BackgroundItem, 0, len(order))
	for _, it := range order {
		lbl := clampBgLabel(it.label)
		if lbl == "" {
			if it.kind == "subagent" {
				lbl = "subagent"
			} else {
				lbl = "background task"
			}
		}
		items = append(items, state.BackgroundItem{
			Kind:  it.kind,
			Label: lbl,
		})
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
	return len(order), label, items
}

const (
	agySubagentHeadBytes   = 16 * 1024
	agyParentTailScanBytes = 256 * 1024
)

func agySubagentMarkerKey(convID string) string {
	return "agy-sub:" + convID
}

// isAgySubagentHook reports whether an Antigravity hook payload belongs to a child
// subagent rather than the pane's top-level conversation.
//
// Antigravity CLI's current hooks contract omits rootConversationId from hook payloads,
// so subagents launched via invoke_subagent inherit $TMUX_PANE and fire SessionStart,
// PreInvocation, and Stop with their own conversationId. To keep them from overwriting
// the parent pane's resume binding, active marker, or event stream, check four signals:
//  1. Explicit payload fields (rootConversationId / parentConversationId, camel or snake).
//  2. Cached subagent marker from an earlier hook for the same conversationId.
//  3. The child's own transcript head: subagent transcripts start with step 0
//     source:"SYSTEM", type:"SYSTEM_MESSAGE" and have no USER_EXPLICIT USER_INPUT.
//  4. The parent pane's incumbent agy transcript tail recording invoke_subagent's
//     "Created the following subagent:" output naming this conversationId (catches
//     SessionStart even before the child flushes its first transcript line).
func isAgySubagentHook(pane string, raw []byte) bool {
	var p struct {
		ConversationID       string `json:"conversationId"`
		ConversationIDSnake  string `json:"conversation_id"`
		RootConversationID   string `json:"rootConversationId"`
		RootConvIDSnake      string `json:"root_conversation_id"`
		ParentConversationID string `json:"parentConversationId"`
		ParentConvIDSnake    string `json:"parent_conversation_id"`
		TranscriptPath       string `json:"transcriptPath"`
		TranscriptPathSnake  string `json:"transcript_path"`
		LastUserInput        string `json:"lastUserInput"`
	}
	_ = json.Unmarshal(raw, &p)
	convID := strings.TrimSpace(p.ConversationID)
	if convID == "" {
		convID = strings.TrimSpace(p.ConversationIDSnake)
	}
	rootID := strings.TrimSpace(p.RootConversationID)
	if rootID == "" {
		rootID = strings.TrimSpace(p.RootConvIDSnake)
	}
	parentID := strings.TrimSpace(p.ParentConversationID)
	if parentID == "" {
		parentID = strings.TrimSpace(p.ParentConvIDSnake)
	}
	if convID != "" && ((rootID != "" && rootID != convID) || (parentID != "" && parentID != convID)) {
		markHelperSession(agySubagentMarkerKey(convID))
		return true
	}
	if convID != "" && isHelperSession(agySubagentMarkerKey(convID)) {
		return true
	}
	// Check parent pane lineage BEFORE trusting lastUserInput so a subagent whose
	// payload carries non-empty lastUserInput cannot bypass subagent filtering.
	if pane != "" && convID != "" && isAgySubagentOfPane(pane, convID) {
		markHelperSession(agySubagentMarkerKey(convID))
		return true
	}
	// A subagent never carries an explicit human prompt; skip disk checks when a real prompt is present.
	if cleanAgyPromptText(p.LastUserInput) != "" {
		return false
	}
	tPath := strings.TrimSpace(p.TranscriptPath)
	if tPath == "" {
		tPath = strings.TrimSpace(p.TranscriptPathSnake)
	}
	if tPath == "" && convID != "" {
		tPath = transcript.LogPath("agy", convID)
	}
	if tPath != "" && isAgySubagentTranscript(tPath) {
		if convID != "" {
			markHelperSession(agySubagentMarkerKey(convID))
		}
		return true
	}
	return false
}

// isAgySubagentTranscript inspects the head of an agy transcript.jsonl. A subagent
// conversation opens with a SYSTEM_MESSAGE prompt and contains no USER_EXPLICIT
// USER_INPUT step, whereas a top-level user conversation opens with USER_INPUT.
func isAgySubagentTranscript(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	buf, err := io.ReadAll(io.LimitReader(f, agySubagentHeadBytes))
	if err != nil || len(buf) == 0 {
		return false
	}
	sawFirst := false
	firstWasSystem := false
	for _, line := range strings.Split(string(buf), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var step struct {
			Source  string `json:"source"`
			Type    string `json:"type"`
			Content string `json:"content"`
		}
		if json.Unmarshal([]byte(line), &step) != nil {
			continue
		}
		if !sawFirst {
			sawFirst = true
			firstWasSystem = step.Source == "SYSTEM" && step.Type == "SYSTEM_MESSAGE"
			if !firstWasSystem {
				return false
			}
			continue
		}
		if step.Type == "USER_INPUT" && (step.Source == "" || step.Source == "USER_EXPLICIT") && transcript.CleanAgyUserContent(step.Content) != "" {
			return false
		}
	}
	return firstWasSystem
}

// isAgySubagentOfPane checks whether the pane's incumbent agy conversation spawned convID
// via invoke_subagent by scanning the bounded tail of its transcript.
func isAgySubagentOfPane(pane, convID string) bool {
	seen := map[string]bool{}
	var candidates []string
	addCandidate := func(id string) {
		id = strings.TrimSpace(id)
		if id == "" || id == convID || seen[id] {
			return
		}
		seen[id] = true
		candidates = append(candidates, id)
	}
	if activeID := state.ReadMarker(state.ActivePath(pane)); activeID != "" {
		addCandidate(activeID)
	}
	if loc := tmux.Display(pane, "#{session_name}:#{window_index}.#{pane_index}"); loc != "" {
		if prev, ok := resume.Load(loc); ok && prev.Agent == "agy" {
			addCandidate(prev.SessionID)
		}
	}
	for _, parentID := range candidates {
		if agyTranscriptSpawnedSubagent(parentID, convID) {
			return true
		}
	}
	return false
}

func agyTranscriptSpawnedSubagent(parentID, childID string) bool {
	p := transcript.LogPath("agy", parentID)
	if p == "" {
		return false
	}
	paths := []string{p}
	if filepath.Base(p) == "transcript_full.jsonl" {
		paths = append(paths, filepath.Join(filepath.Dir(p), "transcript.jsonl"))
	} else if filepath.Base(p) == "transcript.jsonl" {
		paths = append(paths, filepath.Join(filepath.Dir(p), "transcript_full.jsonl"))
	}
	for _, path := range paths {
		if agyFileTailMentionsSubagent(path, childID) {
			return true
		}
	}
	return false
}

func agyFileTailMentionsSubagent(path, childID string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil || fi.Size() == 0 {
		return false
	}
	var start int64
	if fi.Size() > agyParentTailScanBytes {
		start = fi.Size() - agyParentTailScanBytes
	}
	if _, err := f.Seek(start, io.SeekStart); err != nil {
		return false
	}
	buf, err := io.ReadAll(f)
	if err != nil || len(buf) == 0 {
		return false
	}
	s := string(buf)
	if !strings.Contains(s, childID) {
		return false
	}
	for _, line := range strings.Split(s, "\n") {
		if strings.Contains(line, childID) && strings.Contains(line, "Created the following subagent") {
			return true
		}
	}
	return false
}
