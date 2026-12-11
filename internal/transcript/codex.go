package transcript

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/chenchaoyi/gtmux/internal/state"
)

// Codex logs live at $CODEX_HOME/sessions/YYYY/MM/DD/rollout-<ts>-<sessionId>.jsonl
// (default CODEX_HOME=~/.codex), with archived_sessions/ as a fallback. Each line
// is {timestamp, type, payload}.
//
// Observed schema contract (sanitized examples live in testdata/codex-current.jsonl):
//   - user prompts appear as response_item message/role=user/input_text in Codex 0.157+;
//     older rollouts may use event_msg/user_message. Some versions emit both.
//   - tool calls live in `response_item` as function_call (JSON-string arguments)
//     or custom_tool_call (plain-text input); these interleave with event_msg in file order, so a single
//     linear pass keeps steps in the right place.
//   - injected AGENTS.md and environment context is filtered; current Codex writes
//     assistant commentary/final answers as response_item/message output_text while
//     older rollouts use event_msg/agent_message and event_msg/task_complete.
//   - response_item/function_call and custom_tool_call carry tool calls; unknown records, including
//     token_count, do not affect turn parsing.

type codexLine struct {
	Type      string          `json:"type"`
	Timestamp string          `json:"timestamp"`
	Payload   json.RawMessage `json:"payload"`
}

type codexPayload struct {
	Type    string `json:"type"`
	Role    string `json:"role"`
	Phase   string `json:"phase"`   // response_item assistant: commentary | final_answer
	Message string `json:"message"` // event_msg user_message/agent_message
	Content []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"content"` // response_item message (Codex 0.157+ user input)
	LastAgentMessage string          `json:"last_agent_message"` // event_msg task_complete
	Name             string          `json:"name"`               // response_item function_call
	Input            string          `json:"input"`              // custom_tool_call freeform input
	Arguments        string          `json:"arguments"`          // response_item function_call (JSON string)
	CallID           string          `json:"call_id"`
	SessionID        string          `json:"session_id"` // session_meta (first line)
	ID               string          `json:"id"`         // current session_meta
	Source           json.RawMessage `json:"source"`     // creation context; not current ownership
	Originator       string          `json:"originator"` // codex-tui | codex_work_desktop | Codex Desktop
	Cwd              string          `json:"cwd"`        // session_meta (first line)
}

// CodexHome is where Codex keeps its sessions, for the packages that need to
// read them without re-deriving the layout (limits reads rate limits out of the
// same rollouts this package reads transcripts from).
func CodexHome() string { return codexHome() }

func codexHome() string {
	if h := os.Getenv("CODEX_HOME"); h != "" {
		return h
	}
	return filepath.Join(state.Home(), ".codex")
}

func codexLogPath(sessionID string) string {
	paths := codexLogPaths(sessionID)
	if len(paths) == 0 {
		return ""
	}
	// Raw-log consumers (notably usage's byte-offset counter) must keep their
	// existing file identity when Codex starts a continuation. Readers that
	// need the whole conversation use codexLogPaths instead.
	return paths[0]
}

// A desktop Codex conversation can continue in a second rollout named
// rollout-<timestamp>-<sessionID>_<instanceID>.jsonl. The suffix is not a new
// conversation: session_meta.id still names the original conversation. Match
// that ID before accepting a suffixed file, so a similarly named session cannot
// lend its completion or messages to this one.
type codexPathResolver interface {
	paths(string) []string
}

type directCodexPathResolver struct{}

var codexCandidateDiscoveries atomic.Uint64

// CodexCandidateDiscoveryCount reports total Codex rollout-tree enumerations.
// It is diagnostic instrumentation and does not retain paths or transcript data.
func CodexCandidateDiscoveryCount() uint64 { return codexCandidateDiscoveries.Load() }

func (directCodexPathResolver) paths(sessionID string) []string {
	return codexLogPathsFresh(sessionID)
}

// CodexPathScope is a gather-owned snapshot of Codex rollout names. It caches
// only filesystem discovery and matching paths; transcript facts are read fresh.
type CodexPathScope struct {
	mu          sync.Mutex
	initialized bool
	discoveries uint64
	candidates  []string
	pathsByID   map[string][]string
	discover    func() []string
}

// DiscoveryCount reports how many candidate snapshots this scope has taken.
func (s *CodexPathScope) DiscoveryCount() uint64 {
	if s == nil {
		return 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.discoveries
}

// NewCodexPathScope creates a fresh, lazy scope for one radar gather.
func NewCodexPathScope() *CodexPathScope {
	return newCodexPathScope(enumerateCodexCandidates)
}

func newCodexPathScope(discover func() []string) *CodexPathScope {
	if discover == nil {
		discover = enumerateCodexCandidates
	}
	return &CodexPathScope{pathsByID: make(map[string][]string), discover: discover}
}

func (s *CodexPathScope) paths(sessionID string) []string {
	if s == nil {
		return codexLogPathsFresh(sessionID)
	}
	if sessionID == "" || strings.ContainsAny(sessionID, `*/?[]\\`) {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if paths, ok := s.pathsByID[sessionID]; ok {
		return append([]string(nil), paths...)
	}
	if !s.initialized {
		s.candidates = s.discover()
		s.discoveries++
		s.initialized = true
	}
	paths := resolveCodexLogPaths(sessionID, s.candidates)
	s.pathsByID[sessionID] = append([]string(nil), paths...)
	return append([]string(nil), paths...)
}

// Paths returns matching rollout paths in stable order. The slice is a copy.
func (s *CodexPathScope) Paths(sessionID string) []string { return s.paths(sessionID) }

func enumerateCodexCandidates() []string {
	codexCandidateDiscoveries.Add(1)
	var paths []string
	for _, pattern := range []string{
		filepath.Join(codexHome(), "sessions", "*", "*", "*", "rollout-*.jsonl"),
		filepath.Join(codexHome(), "archived_sessions", "rollout-*.jsonl"),
	} {
		matches, _ := filepath.Glob(pattern)
		paths = append(paths, matches...)
	}
	return paths
}

func codexLogPaths(sessionID string) []string {
	return codexLogPathsFresh(sessionID)
}

func codexLogPathsFresh(sessionID string) []string {
	if sessionID == "" || strings.ContainsAny(sessionID, `*/?[]\\`) {
		return nil
	}
	return resolveCodexLogPaths(sessionID, enumerateCodexCandidates())
}

func resolveCodexLogPaths(sessionID string, candidates []string) []string {
	return foldCodexLogPaths(matchingCodexLogPaths(sessionID, candidates))
}

func matchingCodexLogPaths(sessionID string, candidates []string) []string {
	if sessionID == "" || strings.ContainsAny(sessionID, `*/?[]\\`) {
		return nil
	}
	var paths []string
	for _, path := range candidates {
		name := filepath.Base(path)
		isBase, isContinuation := codexRolloutName(name, sessionID)
		if !isBase && !isContinuation {
			continue
		}
		meta := readCodexSessionMeta(path)
		id := meta.ID
		if id == "" {
			id = meta.SessionID // legacy Codex session_meta
		}
		if id != "" && id != sessionID || id == "" && isContinuation {
			continue
		}
		paths = append(paths, path)
	}
	return paths
}

func foldCodexLogPaths(paths []string) []string {
	// The rollout name starts with its creation timestamp; sorting by basename
	// keeps resumed files in conversation order across day directories/archives.
	sort.SliceStable(paths, func(i, j int) bool {
		return filepath.Base(paths[i]) < filepath.Base(paths[j])
	})
	// An archived copy can briefly coexist with the live file. Keep the live
	// one (collected first) so Chat never duplicates its turns.
	unique := paths[:0]
	for _, path := range paths {
		if len(unique) == 0 || filepath.Base(unique[len(unique)-1]) != filepath.Base(path) {
			unique = append(unique, path)
		}
	}
	return unique
}

// CodexClient identifies the client that created a conversation from its own
// session_meta. The rollout's `source` can be "vscode" for both the desktop app
// and TUI, so only the explicit originator is used. Unknown stays unknown.
func CodexClient(sessionID string) string {
	identity, _ := codexIdentityFor(directCodexPathResolver{}, sessionID)
	return identity.CreationClient
}

// CodexClient resolves the client through a gather-owned scope.
func (s *CodexPathScope) CodexClient(sessionID string) string {
	identity, _ := codexIdentityFor(s, sessionID)
	return identity.CreationClient
}

// CodexFileIdentity reads only a rollout's metadata header. Unknown originators
// stay unknown, and the returned ID is never inferred from a filename or cwd.
func CodexFileIdentity(path string) (id, client string) {
	m := readCodexSessionMeta(path)
	id = m.ID
	if id == "" {
		id = m.SessionID
	}
	if id == "" {
		return "", ""
	}
	switch m.Originator {
	case "codex_work_desktop", "Codex Desktop":
		client = "chatgpt_desktop"
	case "codex-tui":
		client = "terminal"
	}
	return id, client
}

// CodexSessionForCwd finds a unique Codex session started in
// `cwd` and returns its session id. Codex's `notify` payload (unlike Claude's
// hooks) carries NO conversation id, so the resume/transcript machinery would
// otherwise have nothing to key on — we derive it from the on-disk rollout whose
// session_meta.cwd matches the pane's dir. If more than one session matches,
// recency alone is not identity and the function returns ok=false.
func CodexSessionForCwd(cwd string) (string, bool) {
	if cwd == "" {
		return "", false
	}
	var files []string
	for _, pat := range []string{
		filepath.Join(codexHome(), "sessions", "*", "*", "*", "rollout-*.jsonl"),
		filepath.Join(codexHome(), "archived_sessions", "rollout-*.jsonl"),
	} {
		m, _ := filepath.Glob(pat)
		files = append(files, m...)
	}
	var found string
	for _, f := range files {
		if sid, fcwd := codexSessionMeta(f); sid != "" && fcwd == cwd {
			if found != "" && found != sid {
				return "", false
			}
			found = sid
		}
	}
	return found, found != ""
}

// codexSessionMeta reads a rollout's first line (the session_meta record) and
// returns its session id + cwd. Cheap: only the first line is read.
func codexSessionMeta(path string) (sessionID, cwd string) {
	p := readCodexSessionMeta(path)
	// Current Codex writes session_meta.id; session_id is the legacy spelling.
	// Using only session_id left new TUI sessions unbound to their panes, so an
	// earlier agent's resume record could keep owning the location indefinitely.
	if p.ID != "" {
		return p.ID, p.Cwd
	}
	return p.SessionID, p.Cwd
}

func readCodexSessionMeta(path string) codexPayload {
	f, err := os.Open(path)
	if err != nil {
		return codexPayload{}
	}
	defer f.Close()
	return scanCodexSessionMeta(f)
}

const codexSessionMetaBudget = 1 << 20 // session_meta can contain large base_instructions

func scanCodexSessionMeta(r io.Reader) codexPayload {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), codexSessionMetaBudget)
	if !sc.Scan() {
		return codexPayload{}
	}
	return parseCodexSessionMeta(sc.Bytes())
}

func parseCodexSessionMeta(row []byte) codexPayload {
	var e codexLine
	if json.Unmarshal(row, &e) != nil || e.Type != "session_meta" {
		return codexPayload{}
	}
	var p codexPayload
	if json.Unmarshal(e.Payload, &p) != nil {
		return codexPayload{}
	}
	return p
}

// CodexLastTurnBoundary returns the latest task start, completion, or abort
// from every matching rollout. An end event proves the turn ended even when a
// Stop hook was delivered without a usable pane identity. Reading only the tail
// keeps this bounded for long-lived sessions; an oversized final record simply
// leaves the boundary unknown.
func CodexLastTurnBoundary(sessionID string) (string, time.Time) {
	return codexLastTurnBoundary(directCodexPathResolver{}, sessionID)
}

// CodexLastTurnBoundary resolves boundaries through a gather-owned scope.
func (s *CodexPathScope) CodexLastTurnBoundary(sessionID string) (string, time.Time) {
	return codexLastTurnBoundary(s, sessionID)
}

// CodexTurnEvent is bounded lifecycle metadata, never conversation content.
// Ambiguous means equally dated rollout files disagree; it is not exact-turn proof.
type CodexTurnEvent struct {
	Kind      string
	TurnID    string
	At        time.Time
	Ambiguous bool
}

func CodexLastTurnEvent(sessionID string) CodexTurnEvent {
	return codexLastTurnEvent(directCodexPathResolver{}, sessionID)
}

// CodexLastTurnEvent shares path discovery but reads facts fresh, like the legacy API.
func (s *CodexPathScope) CodexLastTurnEvent(sessionID string) CodexTurnEvent {
	return codexLastTurnEvent(s, sessionID)
}

func codexLastTurnBoundary(resolver codexPathResolver, sessionID string) (string, time.Time) {
	event := codexLastTurnEvent(resolver, sessionID)
	return event.Kind, event.At
}

func codexLastTurnEvent(resolver codexPathResolver, sessionID string) CodexTurnEvent {
	var latest CodexTurnEvent
	for _, path := range resolver.paths(sessionID) {
		event := codexLastTurnEventIn(path)
		if event.At.After(latest.At) {
			latest = event
		} else if !event.At.IsZero() && event.At.Equal(latest.At) && (event.Kind != latest.Kind || event.TurnID != latest.TurnID) {
			latest.Ambiguous = true
		}
	}
	return latest
}

func codexLastTurnEventIn(path string) CodexTurnEvent {
	info, err := os.Stat(path)
	if err != nil {
		return CodexTurnEvent{}
	}
	if cached, ok := getFileStatCache("codex-turn", path, info); ok {
		return cached.(CodexTurnEvent)
	}
	f, err := os.Open(path)
	if err != nil {
		return CodexTurnEvent{}
	}
	defer f.Close()
	info, err = f.Stat()
	if err != nil {
		return CodexTurnEvent{}
	}
	perfReadMisses.Add(1)
	const tailBytes int64 = 256 << 10
	start := max(int64(0), info.Size()-tailBytes)
	buf := make([]byte, info.Size()-start)
	if _, err := f.ReadAt(buf, start); err != nil && err != io.EOF {
		return CodexTurnEvent{}
	}
	if start > 0 {
		i := bytes.IndexByte(buf, '\n')
		if i < 0 {
			putFileStatCache("codex-turn", path, info, CodexTurnEvent{})
			return CodexTurnEvent{}
		}
		buf = buf[i+1:]
	}
	lines := bytes.Split(buf, []byte{'\n'})
	for i := len(lines) - 1; i >= 0; i-- {
		var line codexLine
		if json.Unmarshal(lines[i], &line) != nil || line.Type != "event_msg" {
			continue
		}
		var payload struct {
			Type   string `json:"type"`
			TurnID string `json:"turn_id"`
		}
		if json.Unmarshal(line.Payload, &payload) != nil || (payload.Type != "task_started" && payload.Type != "task_complete" && payload.Type != "turn_aborted") {
			continue
		}
		at, err := time.Parse(time.RFC3339Nano, line.Timestamp)
		if err == nil {
			ev := CodexTurnEvent{Kind: payload.Type, TurnID: payload.TurnID, At: at}
			putFileStatCache("codex-turn", path, info, ev)
			return ev
		}
	}
	putFileStatCache("codex-turn", path, info, CodexTurnEvent{})
	return CodexTurnEvent{}
}

// codexStep folds one Codex log line into the parse state: event_msg user_message
// opens a turn; agent_message / task_complete set the (latest/authoritative)
// reply; response_item function_call/custom_tool_call adds a tool step.
func codexStep(line string, st *parseState) {
	if codexNativeEvent(line, st) {
		return
	}
	var e codexLine
	if json.Unmarshal([]byte(line), &e) != nil || len(e.Payload) == 0 {
		return
	}
	var p codexPayload
	if json.Unmarshal(e.Payload, &p) != nil {
		return
	}
	switch e.Type {
	case "event_msg":
		switch p.Type {
		case "user_message":
			if prompt, ok := codexUserPrompt(p.Message); ok {
				codexOpenPrompt(st, prompt, e.Timestamp)
			}
			st.promptContexts(p.Message, "codex/event_msg.user_message", e.Timestamp)
		case "agent_message":
			if msg := strings.TrimSpace(p.Message); msg != "" && !lastSegmentText(st, msg) {
				st.addText(msg) // each agent message starts a new bubble
			}
		case "task_complete":
			// authoritative final reply — append it unless an agent_message already
			// carried it (avoid duplicating the closing paragraph).
			if fin := strings.TrimSpace(p.LastAgentMessage); fin != "" && !lastSegmentText(st, fin) {
				st.addText(fin)
			}
		}
	case "response_item":
		if p.Type == "message" && p.Role == "user" {
			var parts []string
			for _, block := range p.Content {
				if block.Type == "input_text" && strings.TrimSpace(block.Text) != "" {
					parts = append(parts, block.Text)
				}
			}
			raw := strings.Join(parts, "\n")
			if prompt, ok := codexUserPrompt(raw); ok {
				codexOpenPrompt(st, prompt, e.Timestamp)
			}
			st.promptContexts(raw, "codex/response_item.message.user", e.Timestamp)
		} else if p.Type == "message" && p.Role == "assistant" &&
			(p.Phase == "commentary" || p.Phase == "final_answer") {
			// Current Codex emits these as soon as it speaks, including mid-turn.
			// Only the public phases are chat; reasoning and unknown phases stay out.
			var parts []string
			for _, block := range p.Content {
				if (block.Type == "output_text" || block.Type == "text") && strings.TrimSpace(block.Text) != "" {
					parts = append(parts, block.Text)
				}
			}
			if msg := strings.TrimSpace(strings.Join(parts, "\n")); msg != "" && !lastSegmentText(st, msg) {
				st.addText(msg)
			}
		} else if p.Type == "function_call" && p.Name != "" {
			st.addRecordedStep("codex", toolStep(p.Name, codexToolName(p.Name), json.RawMessage(p.Arguments), codexToolDetail(p.Arguments)), p.CallID)
		} else if p.Type == "custom_tool_call" && p.Name != "" {
			step := Step{Kind: "tool", Title: codexToolName(p.Name), Operation: toolOperation(p.Name)}
			// exec's custom form is Codex code-mode, unlike legacy JSON exec commands.
			// Keep the literal submitted input; never infer nested calls from code.
			if p.Name == "exec" {
				step.Operation = "code"
			}
			step.fullInput = p.Input
			step.Input, step.DetailsTruncated = boundedToolText(p.Input, maxToolInputBytes)
			step.InputKind = "text"
			if step.Operation == "code" {
				step.InputKind = "code"
			} else if step.Operation == "command" {
				step.InputKind = "command"
			}
			step.Detail = clip(strings.Join(strings.Fields(step.Input), " "), 80)
			st.addRecordedStep("codex", step, p.CallID)
		}
	}
}

// codexInjectedPrefixes lists harness-injected user-role envelopes persisted by
// Codex rollouts (AGENTS.md instructions, environment snapshots, permissions,
// collaboration mode, instructions, and turn-aborted markers). None were typed
// by the user.
var codexInjectedPrefixes = []string{
	"# AGENTS.md instructions",
	"<environment_context>",
	"<permissions instructions>",
	"<collaboration_mode>",
	"<INSTRUCTIONS>",
	"<user_instructions>",
	"<turn_aborted>",
}

// IsCodexInjectedMessage reports whether raw is a Codex harness-injected
// user-role message rather than a human-authored prompt.
func IsCodexInjectedMessage(raw string) bool {
	s := strings.TrimSpace(raw)
	if s == "" {
		return false
	}
	for _, prefix := range codexInjectedPrefixes {
		if strings.HasPrefix(s, prefix) {
			return true
		}
	}
	return false
}

func codexUserPrompt(raw string) (string, bool) {
	s := strings.TrimSpace(raw)
	// Desktop persists page-navigation controls as user-role messages. Remove
	// only the observed envelope with valid page_id JSON, preserving any real
	// text after it and literal mentions elsewhere in a user's message.
	const openPage = "<external_codex_apps_open_page>"
	const closePage = "</external_codex_apps_open_page>"
	for strings.HasPrefix(s, openPage) {
		end := strings.Index(s, closePage)
		if end < len(openPage) {
			break
		}
		var control map[string]json.RawMessage
		if json.Unmarshal([]byte(s[len(openPage):end]), &control) != nil || len(control) != 1 {
			break
		}
		page, exists := control["page_id"]
		var pageID *string
		if !exists || json.Unmarshal(page, &pageID) != nil {
			break
		}
		s = strings.TrimSpace(s[end+len(closePage):])
	}
	// Codex writes repository instructions and harness envelopes as role=user
	// response_items. They were supplied by the harness, not typed in chat.
	if IsCodexInjectedMessage(s) {
		return "", false
	}
	return CleanUserPrompt(s)
}

// Some rollouts carry both the response_item and event_msg form of the same
// user input. They are adjacent before any reply; keep one prompt bubble.
func codexOpenPrompt(st *parseState, prompt, timestamp string) {
	if st.cur != nil && st.cur.Prompt == prompt {
		onlyContext := true
		for _, segment := range st.cur.Segments {
			if segment.Context == nil {
				onlyContext = false
				break
			}
		}
		if onlyContext {
			return
		}
	}
	st.open(prompt, timestamp)
}

// codexToolName tidies a raw function name (exec_command → "exec") for display.
func codexToolName(name string) string {
	switch name {
	case "exec_command", "shell", "local_shell":
		return "exec"
	case "apply_patch":
		return "patch"
	}
	return name
}

// codexToolDetail pulls a short summary out of a function_call's JSON-string args
// (explicit title / description, then command / path / workdir).
func codexToolDetail(args string) string {
	if strings.TrimSpace(args) == "" {
		return ""
	}
	var m map[string]any
	if json.Unmarshal([]byte(args), &m) != nil {
		return clip(args, 80)
	}
	for _, k := range []string{"title", "description", "cmd", "command", "file_path", "path", "query", "workdir"} {
		if v, ok := m[k]; ok {
			switch t := v.(type) {
			case string:
				if strings.TrimSpace(t) != "" {
					return clip(t, 80)
				}
			case []any:
				if k == "title" || k == "description" {
					continue
				}
				var parts []string
				for _, x := range t {
					if s, ok := x.(string); ok {
						parts = append(parts, s)
					}
				}
				if len(parts) > 0 {
					return clip(strings.Join(parts, " "), 80)
				}
			}
		}
	}
	return ""
}
