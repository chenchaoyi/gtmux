// Package transcript turns an agent's on-disk conversation log into a compact
// list of Turns — {prompt, final response, collapsed middle steps} — for the
// mobile/web "对话 (chat)" view. Each agent writes its log in its OWN format, so
// there is one parser per agent (claude.go, codex.go) over a SHARED output model.
//
// The pane→session mapping lives elsewhere (resume.Record gives agent+sessionId);
// here we only take that record and read the log. Files are looked up by GLOB on
// the session id, so we never have to reconstruct an agent's cwd-encoding scheme.
package transcript

import (
	"bufio"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"io"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/chenchaoyi/gtmux/internal/dsh"
)

// tsField matches a log line's "timestamp":"<RFC3339>" — the wall-clock the agent
// stamped that message with.
var tsField = regexp.MustCompile(`"timestamp":"([^"]+)"`)

// kimiMsTs matches a Kimi record's stamp: `"time": <epoch ms>`, a NUMBER on a
// differently-named field, which is why the shared matcher above finds nothing in a
// Kimi journal and both readers silently returned 0 — the `age` criterion of HQ
// self-rotation would have been blind on a Kimi-hosted supervisor while the docs
// claimed Tier 2 gave it, and a criterion with no data is omitted, so nothing would
// have said so.
var kimiMsTs = regexp.MustCompile(`"time":(\d+)`)

// The two Kimi record types that carry the conversation. The scope matters: all sixty
// of Kimi's record types carry a `time`, so an unscoped match would report the last
// token count or permission decision as the last thing the agent SAID.
const (
	kimiMessageRecord = "context.append_message"
	kimiLoopRecord    = "context.append_loop_event"
)

// messageTimeIn extracts a message timestamp (unix seconds) from a raw log chunk —
// the LAST match when `last`, the FIRST otherwise. 0 when there is none.
//
// Kimi is read line by line rather than by one regex over the buffer, because pairing
// the record type with its stamp inside a single expression would depend on which
// comes first in the JSON object. Kimi writes `type` first today; nothing promises it
// always will, and a serialiser that sorts its keys puts `time` first instead. A
// partial line at either edge of the window simply fails to match.
func messageTimeIn(agent, buf string, last bool) int64 {
	if normalizeAgent(agent) == "codex" && last {
		return codexActivityTimeIn(buf)
	}
	if normalizeAgent(agent) == "agy" {
		return agyMessageTimeIn(buf, last)
	}
	if normalizeAgent(agent) == "kimi" {
		out := int64(0)
		for _, ln := range strings.Split(buf, "\n") {
			// Both halves of a turn count: the prompt is an append_message, the reply
			// is a loop event carrying a content.part.
			if !strings.Contains(ln, kimiMessageRecord) && !strings.Contains(ln, "content.part") && !strings.Contains(ln, "tool.call") {
				continue
			}
			m := kimiMsTs.FindStringSubmatch(ln)
			if len(m) != 2 {
				continue
			}
			ms, err := strconv.ParseInt(m[1], 10, 64)
			if err != nil || ms <= 0 {
				continue
			}
			out = ms / 1000
			if !last {
				return out
			}
		}
		return out
	}
	m := tsField.FindAllStringSubmatch(buf, -1)
	if len(m) == 0 {
		return 0
	}
	pick := m[0]
	if last {
		pick = m[len(m)-1]
	}
	if t, err := time.Parse(time.RFC3339Nano, pick[1]); err == nil {
		return t.Unix()
	}
	return 0
}

// LastMessageTime returns the wall-clock (unix seconds) of the LAST message logged
// in an agent's session — when it most recently did anything, i.e. ~when its turn
// ended. It reads the log's TAIL; Codex accepts only typed messages and turn
// boundaries, never settings/usage telemetry or nested timestamps. Unlike file
// mtime, this does not advance on a resume/rewrite without real activity.
// 0 when the bounded tail contains no supported activity with a timestamp.
func LastMessageTime(agent, sessionID string) int64 {
	if normalizeAgent(agent) == "dsh" {
		s, e := dsh.Sessions.Resolve(sessionID)
		if e == nil {
			return s.ActivityAt
		}
		return 0
	}
	if normalizeAgent(agent) == "codex" {
		return codexLastMessageTime(directCodexPathResolver{}, sessionID)
	}
	path, _ := resolveLog(agent, sessionID)
	return lastMessageTimeInFile(agent, path)
}

// LastMessageTime resolves Codex paths through a gather-owned scope.
func (s *CodexPathScope) LastMessageTime(sessionID string) int64 {
	return codexLastMessageTime(s, sessionID)
}

func codexLastMessageTime(resolver codexPathResolver, sessionID string) int64 {
	var latest int64
	for _, path := range resolver.paths(sessionID) {
		if at := lastMessageTimeInFile("codex", path); at > latest {
			latest = at
		}
	}
	return latest
}

func lastMessageTimeInFile(agent, path string) int64 {
	if path == "" {
		return 0
	}
	fi, err := os.Stat(path)
	if err != nil {
		return 0
	}
	cacheKind := "last-msg:" + agent
	if cached, ok := getFileStatCache(cacheKind, path, fi); ok {
		return cached.(int64)
	}
	f, err := os.Open(path)
	if err != nil {
		return 0
	}
	defer f.Close()
	fi, err = f.Stat()
	if err != nil {
		return 0
	}
	perfReadMisses.Add(1)
	const tail = 64 << 10
	start := int64(0)
	if fi.Size() > tail {
		start = fi.Size() - tail
	}
	buf := make([]byte, fi.Size()-start)
	if _, err := f.ReadAt(buf, start); err != nil && err != io.EOF {
		return 0
	}
	ts := messageTimeIn(agent, string(buf), true)
	putFileStatCache(cacheKind, path, fi, ts)
	return ts
}

// FirstMessageTime returns the wall-clock (unix seconds) of the FIRST message logged
// in an agent's session — i.e. when the conversation actually STARTED. It is the
// head-read twin of LastMessageTime, and it exists so a session's AGE can be read from
// the agent's own record rather than from when gtmux happened to start watching: a
// serve restart must not reset a twelve-hour-old session's age to zero, which is
// exactly the moment a stale supervisor most needs to be told to rotate.
//
// Only the head is read (the first timestamp is on the log's first lines), so this
// costs one small read no matter how large the log has grown. 0 when the log or a
// timestamp can't be found.
func FirstMessageTime(agent, sessionID string) int64 {
	if normalizeAgent(agent) == "dsh" {
		s, e := dsh.Sessions.Resolve(sessionID)
		if e == nil {
			return s.FirstAt
		}
		return 0
	}
	if normalizeAgent(agent) == "codex" {
		var earliest int64
		for _, path := range codexLogPaths(sessionID) {
			if at := firstMessageTimeInFile(agent, path); at > 0 && (earliest == 0 || at < earliest) {
				earliest = at
			}
		}
		return earliest
	}
	path, _ := resolveLog(agent, sessionID)
	return firstMessageTimeInFile(agent, path)
}

func firstMessageTimeInFile(agent, path string) int64 {
	if path == "" {
		return 0
	}
	f, err := os.Open(path)
	if err != nil {
		return 0
	}
	defer f.Close()
	buf := make([]byte, 64<<10)
	n, err := f.Read(buf)
	if n == 0 || (err != nil && err != io.EOF) {
		return 0
	}
	return messageTimeIn(agent, string(buf[:n]), false)
}

// Session-reset kinds — how a conversation was started over. Both are the agent's own
// slash commands; `gtmux hq --rotate` types one of them, so a supervisor rotation reports
// the same way a hand-typed reset does.
const (
	ResetClear = "clear" // /clear — the conversation before it is in a PREVIOUS session log
	ResetNew   = "new"   // /new — same effect, different command
)

// SessionOrigin reports whether a session BEGAN by resetting the conversation before it
// (`/clear` or `/new`), and when. ("", 0) when it did not, or cannot be told.
//
// It exists because the chat view reads exactly ONE session — the pane's current resume
// record — so a reset makes the history it can show start over at zero. Without this the
// view has no way to say WHY it went short, and the emptiness reads as a bug: on
// 2026-08-09 a 400-turn HQ shift was cleared and the phone showed three bubbles, which
// cost a diagnosis to explain (the first guess, that the view reads tmux scrollback and
// lost it to history-limit, was wrong in every part).
//
// The judgment is the FIRST non-meta user entry, and nothing else: a reset session opens
// with the slash invocation itself, while an ordinary one opens with a real prompt (or a
// wake line). That keeps it a HEAD read — one small read no matter how large the log
// grew — and keeps it from firing on a `/clear` typed mid-session, which would have
// started its own log anyway.
//
// Claude Code only: its log is the one that records the invocation. Other agents return
// no claim, which the view renders as no hint rather than a wrong one.
func SessionOrigin(agent, sessionID string) (reset string, at int64) {
	if normalizeAgent(agent) != "claude" {
		return "", 0
	}
	path, _ := resolveLog(agent, sessionID)
	if path == "" {
		return "", 0
	}
	f, err := os.Open(path)
	if err != nil {
		return "", 0
	}
	defer f.Close()
	buf := make([]byte, 64<<10)
	n, err := f.Read(buf)
	if n == 0 || (err != nil && err != io.EOF) {
		return "", 0
	}
	lines := strings.Split(string(buf[:n]), "\n")
	for i, ln := range lines {
		s := strings.TrimSpace(ln)
		if s == "" {
			continue
		}
		var e claudeLine
		if json.Unmarshal([]byte(s), &e) != nil {
			// The head cut the last line in half — anything past it is unparseable,
			// so stop rather than skipping on to a later entry and mis-reading it as
			// the first one.
			if i == len(lines)-1 {
				break
			}
			continue
		}
		if e.Type != "user" || e.IsMeta || e.IsSidechain || e.Message == nil {
			continue
		}
		var raw string
		if json.Unmarshal(e.Message.Content, &raw) != nil || !isSlashWrapper(raw) {
			return "", 0 // the session opened with something else — not a reset
		}
		switch slashCommandName(raw) {
		case "/clear":
			reset = ResetClear
		case "/new":
			reset = ResetNew
		default:
			return "", 0
		}
		if t, err := time.Parse(time.RFC3339Nano, e.Timestamp); err == nil {
			at = t.Unix()
		}
		return reset, at
	}
	return "", 0
}

// LastMessageError reports whether an agent's session ENDED on an API/tool error —
// i.e. the LAST real message in its Claude Code transcript is an entry flagged
// `isApiErrorMessage:true` (e.g. "API Error: Unable to connect to API"). It returns
// a short summary for display. Mid-turn retry errors that recovered are NOT flagged
// (their last message is a normal assistant/user entry). Non-Claude or unreadable
// logs → (false, ""). Reads the same tail as LastMessageTime.
type lastErrCacheEntry struct {
	ino       uint64
	size      int64
	mtimeNano int64
	errored   bool
	summary   string
}

const lastErrCacheCap = 512

var (
	lastErrMu    sync.Mutex
	lastErrCache = map[string]lastErrCacheEntry{}
)

func cachedLastErr(path string, fi os.FileInfo) (lastErrCacheEntry, bool) {
	key := lastErrCacheEntry{ino: fileIno(fi), size: fi.Size(), mtimeNano: fi.ModTime().UnixNano()}
	lastErrMu.Lock()
	defer lastErrMu.Unlock()
	got, ok := lastErrCache[path]
	if ok && got.ino == key.ino && got.size == key.size && got.mtimeNano == key.mtimeNano {
		return got, true
	}
	return lastErrCacheEntry{}, false
}

func storeLastErr(path string, fi os.FileInfo, errored bool, summary string) (bool, string) {
	entry := lastErrCacheEntry{
		ino: fileIno(fi), size: fi.Size(), mtimeNano: fi.ModTime().UnixNano(),
		errored: errored, summary: summary,
	}
	lastErrMu.Lock()
	if len(lastErrCache) >= lastErrCacheCap {
		lastErrCache = map[string]lastErrCacheEntry{}
	}
	lastErrCache[path] = entry
	lastErrMu.Unlock()
	return errored, summary
}

func LastMessageError(agent, sessionID string) (bool, string) {
	if normalizeAgent(agent) == "dsh" {
		s, e := dsh.Sessions.Resolve(sessionID)
		return e == nil && s.EndReason == "error", ""
	}
	if normalizeAgent(agent) == "agy" {
		path := LogPath(agent, sessionID)
		if path == "" {
			return false, ""
		}
		if fi, err := os.Stat(path); err == nil {
			if hit, ok := cachedLastErr("agy:"+path, fi); ok {
				return hit.errored, hit.summary
			}
			errored, summary := agyLastMessageError(path)
			return storeLastErr("agy:"+path, fi, errored, summary)
		}
		return agyLastMessageError(path)
	}
	path, _ := resolveLog(agent, sessionID)
	if path == "" {
		return false, ""
	}
	f, err := os.Open(path)
	if err != nil {
		return false, ""
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return false, ""
	}
	if hit, ok := cachedLastErr(path, fi); ok {
		return hit.errored, hit.summary
	}
	const tail = 64 << 10
	start := int64(0)
	if fi.Size() > tail {
		start = fi.Size() - tail
	}
	buf := make([]byte, fi.Size()-start)
	if _, err := f.ReadAt(buf, start); err != nil && err != io.EOF {
		return false, ""
	}
	lines := strings.Split(string(buf), "\n")
	if start > 0 && len(lines) > 0 {
		lines = lines[1:] // drop the partial first line (tail began mid-line)
	}
	// Scan backward to the last REAL message (skip blanks, meta, sidechain, and
	// non-message events). That message decides how the session ended.
	for i := len(lines) - 1; i >= 0; i-- {
		s := strings.TrimSpace(lines[i])
		if s == "" {
			continue
		}
		var e claudeLine
		if json.Unmarshal([]byte(s), &e) != nil || e.IsMeta || e.IsSidechain || e.Message == nil {
			continue
		}
		if e.IsAPIError {
			return storeLastErr(path, fi, true, errorSummary(e.Message.Content))
		}
		return storeLastErr(path, fi, false, "") // the last real message was normal → completed
	}
	return storeLastErr(path, fi, false, "")
}

// errorSummary pulls a short, one-line error string out of a Claude error entry's
// content (a bare string, or a text block), trimmed of the "API Error:" prefix and
// truncated for a radar row.
func errorSummary(content json.RawMessage) string {
	var s string
	if json.Unmarshal(content, &s) != nil {
		var blocks []claudeBlock
		if json.Unmarshal(content, &blocks) == nil {
			for _, b := range blocks {
				if b.Text != "" {
					s = b.Text
					break
				}
			}
		}
	}
	s = strings.TrimSpace(s)
	s = strings.TrimSpace(strings.TrimPrefix(s, "API Error:"))
	if i := strings.IndexAny(s, "\r\n"); i >= 0 {
		s = s[:i]
	}
	const max = 80
	if len(s) > max {
		s = strings.TrimSpace(s[:max]) + "…"
	}
	return s
}

// Step is one collapsed middle action in a turn (a tool call). The chat view
// shows turns as prompt → (N steps, collapsed) → final response.
type Step struct {
	Kind             string    `json:"kind"`             // "tool" for now
	Title            string    `json:"title"`            // tool name (Edit, Bash, exec_command…)
	Detail           string    `json:"detail,omitempty"` // a short arg summary (path / command head)
	Operation        string    `json:"operation,omitempty"`
	Action           string    `json:"action,omitempty"`        // selected recorded intent, not inferred execution
	SubjectCount     int       `json:"subject_count,omitempty"` // distinct recorded file targets within this one call
	Input            string    `json:"input,omitempty"`         // selected original input, with whitespace preserved
	InputKind        string    `json:"input_kind,omitempty"`
	Workdir          string    `json:"workdir,omitempty"`
	DetailsTruncated bool      `json:"details_truncated,omitempty"`
	InputRef         string    `json:"input_ref,omitempty"` // source-position reader, never a file path or input capability
	Call             *ToolCall `json:"call,omitempty"`      // metadata in polls; bodies only on explicit scoped detail read
	detailIdentity   string
	fullInput        string
	fullWorkdir      string
	recordedCallID   string // native/response mirrors; never an external identity or input capability
}

// Turn is one user instruction and what the agent ultimately answered, with the
// intermediate tool calls folded into Steps.
type Turn struct {
	// RecordID is an opaque source-position identity for readers, never an input capability.
	RecordID      string `json:"record_id,omitempty"`
	Ordinal       int    `json:"turn_ordinal,omitempty"`
	HistoryBefore string `json:"history_before,omitempty"`

	// PromptMessageSeq identifies a DSH public append for server-side attribution.
	// It is parser evidence, never a client-facing field or an input capability.
	PromptMessageSeq *int64 `json:"-"`

	SessionID string `json:"session_id,omitempty"`
	// Kind is "" for ordinary user/assistant turns, or "command" for local
	// slash-command executions (e.g. /rename, /compact, /status) parsed from logs.
	Kind   string `json:"kind,omitempty"`
	Prompt string `json:"prompt"`
	// Agent is the owner of THIS turn's session. HQ can stitch Claude and Codex
	// conversations into one history, so the current pane's agent cannot label
	// every older reply. Filled at serve time, not by the log parsers.
	Agent string `json:"agent,omitempty"`
	// Response is the full reply (all segment texts joined by a blank line) — kept
	// for back-compat and simple consumers.
	Response string `json:"response"`
	// Segments are the reply in chronological order: an agent emits a turn as
	// several assistant messages interleaved with tool calls (text → tools → text →
	// …). Each Segment is one text bubble plus the tool steps that ran AFTER it
	// (until the next text), so the chat can render each text as its own speech
	// bubble with the intermediate process shown between bubbles.
	Segments []Segment `json:"segments,omitempty"`
	// Time is the prompt's wall-clock timestamp (RFC3339, as logged by the agent),
	// for the chat view's per-turn time label. "" when the log line carried none.
	Time string `json:"time,omitempty"`
	// From names who DELIVERED this prompt, when it was not the person reading. It is
	// absent for every turn the reader themselves produced — typed in the pane, sent
	// from their phone, sent from the browser — which is nearly all of them, so a
	// reader that knows nothing about this field renders the conversation as before.
	//
	// The parser never sets it: a session log records what arrived, not who caused it
	// to arrive. It is filled in at SERVE time by joining against gtmux's own record of
	// the deliveries it performed (who-sent-this-turn).
	From *Sender `json:"from,omitempty"`
	// Break is set on the FIRST turn of a session when the transcript stitches an
	// earlier session in front of it (hq-console-history): this turn began a new
	// conversation by `/clear` or `/new`, and what precedes it in the array is the
	// session that came before. A reader draws the seam; nothing else changes.
	Break *SessionBreak `json:"session_break,omitempty"`
}

// Sender is who put a prompt into the pane, for a turn the reader did not write.
//
// Label is what a surface prints when it has no icon to draw; Agent and Pane are what it
// draws one FROM. A supervisor has no pane of its own worth naming in a chat, so HQ
// carries its label alone.
type Sender struct {
	Kind  string `json:"kind"`            // "hq" | "agent"
	Label string `json:"label"`           // "HQ", or the sending session's name
	Agent string `json:"agent,omitempty"` // the sender's agent, for its icon
	Pane  string `json:"pane,omitempty"`  // the sending pane, when it has one
}

// SessionBreak marks where one session ended and the next began.
type SessionBreak struct {
	Kind string `json:"kind"`         // "clear" | "new" | "" when the log did not say
	At   int64  `json:"at,omitempty"` // unix second the new session began
}

// Segment is one chronological piece of a turn's reply: an assistant text bubble
// and the tool calls that followed it. Either side may be empty (a tools-only
// segment renders as just the collapsed step group; a text-only one as a bubble).
type Segment struct {
	Text    string         `json:"text,omitempty"`
	Steps   []Step         `json:"steps,omitempty"`
	Context *ContextRecord `json:"context,omitempty"`
}

// maxTailBytes bounds the raw tail read for non-Codex agents. Codex uses the
// record-based reader: one active turn can contain gigabytes of non-chat data.
const maxTailBytes = 64 << 20 // 64 MiB

// Load returns up to maxTurns most-recent turns (oldest-first) for an agent
// session, backed by a process-wide incremental cache. Codex streams chat records
// once and then consumes appended complete lines. Other agents stream the source
// on cold load, retain a bounded tail, and reparse the active turn on growth. Unknown agent or missing log yields
// no history; neither path changes the source log.
func Load(agent, sessionID string, maxTurns int) ([]Turn, error) {
	return defaultLoader.load(agent, sessionID, maxTurns)
}

// stepFn folds one decoded log line into the running parse state. Each agent has
// its own (claudeStep / codexStep) over the SHARED parseState.
type stepFn func(line string, st *parseState)

// resolveLog maps an agent + session id to its on-disk log path and parser.
// LogPath exposes a session's on-disk log location ("" when the agent has no
// known log layout) for consumers that read raw log facts the turn parser
// doesn't surface — e.g. internal/usage extracting per-message token usage.
func LogPath(agent, sessionID string) string {
	p, _ := resolveLog(agent, sessionID)
	return p
}

// LogRevision identifies the currently visible transcript files for an HTTP
// ETag. Codex can continue one session in several rollouts, so the first file's
// size alone cannot tell a Chat client that newer turns were appended elsewhere.
func LogRevision(agent, sessionID string) string {
	paths := []string{LogPath(agent, sessionID)}
	if normalizeAgent(agent) == "codex" {
		paths = codexLogPaths(sessionID)
	}
	if len(paths) == 0 || paths[0] == "" {
		return ""
	}
	h := fnv.New64a()
	for _, path := range paths {
		fi, err := os.Stat(path)
		if err != nil {
			return ""
		}
		// Size, mtime and file identity, as the parse cache judges change: size alone
		// kept the ETag of a same-size rewrite or an atomic replace (%12, 2026-10-06).
		_, _ = fmt.Fprintf(h, "%s:%d:%d:%d\n", path, fi.Size(), fi.ModTime().UnixNano(), fileIno(fi))
	}
	return fmt.Sprintf("%x", h.Sum64())
}

// AgentForSession identifies an older HQ conversation from its own log. Legacy
// handoff records contain only session ids; this lets their turns keep their
// original agent after the live HQ pane switches tools. Ambiguity is left unknown.
func AgentForSession(sessionID string) string {
	if sessionID == "" {
		return ""
	}
	var found string
	for _, agent := range []string{"claude", "codex", "kimi", "opencode", "agy", "dsh"} {
		if LogPath(agent, sessionID) == "" {
			continue
		}
		if found != "" {
			return ""
		}
		found = agent
	}
	return found
}

func resolveLog(agent, sessionID string) (string, stepFn) {
	switch normalizeAgent(agent) {
	case "dsh":
		s, e := dsh.Sessions.Resolve(sessionID)
		if e != nil {
			return "", nil
		}
		return s.Path, func(line string, st *parseState) { _ = dshStep([]byte(line), st) }
	case "claude":
		return claudeLogPath(sessionID), claudeStep
	case "codex":
		return codexLogPath(sessionID), codexStep
	case "opencode":
		return opencodeLogPath(sessionID), opencodeStep
	case "kimi":
		return kimiLogPath(sessionID), kimiStep
	case "agy":
		return agyLogPath(sessionID), agyStep
	}
	return "", nil
}

// parseState accumulates turns as a parser walks the log linearly, tracking the
// byte offset at which each turn began so the cache can restart incrementally.
type parseState struct {
	recordedSeen map[string]bool
	nextOrdinal  int
	onTurn       func(Turn) bool
	stop         bool
	sourceID     string
	fullTools    bool
	stepOff      int64
	stepOrdinal  int

	turns               []Turn
	turnStarts          []int64 // turnStarts[i] = byte offset of turns[i]'s first line
	cur                 *Turn
	curStart            int64
	byteCap             int64
	retainedBytes       int64
	turnCap             int             // optional retention limit while streaming
	off                 int64           // start offset of the line currently being fed to a step
	toolDetailBytes     int             // additional tool-input bytes retained in the active turn
	pendingContexts     []ContextRecord // prefix instructions wait for a real turn
	pendingContextStart int64
}

// flush commits the in-progress turn (if it carries any content) and records
// where it started. Response is derived here from the segment texts.
func (st *parseState) flush() {
	st.recordedSeen = nil
	if st.cur != nil && (st.cur.Prompt != "" || len(st.cur.Segments) > 0) {
		var texts []string
		for _, s := range st.cur.Segments {
			if s.Text != "" {
				texts = append(texts, s.Text)
			}
		}
		st.cur.Response = strings.Join(texts, "\n\n")
		if st.cur.RecordID == "" && st.sourceID != "" {
			st.cur.RecordID = fmt.Sprintf("%s:%d", st.sourceID, st.curStart)
		}
		if st.cur.Ordinal == 0 {
			st.nextOrdinal++
			st.cur.Ordinal = st.nextOrdinal
		} else {
			st.nextOrdinal = st.cur.Ordinal
		}
		if st.onTurn != nil && !st.onTurn(*st.cur) {
			st.stop = true
		}
		st.retainedBytes += cachedTurnBytes([]Turn{*st.cur})
		st.turns = append(st.turns, *st.cur)
		st.turnStarts = append(st.turnStarts, st.curStart)
		if st.turnCap > 0 && len(st.turns) > st.turnCap {
			st.retainedBytes -= cachedTurnBytes(st.turns[:len(st.turns)-st.turnCap])
			st.turns = append([]Turn(nil), st.turns[len(st.turns)-st.turnCap:]...)
			st.turnStarts = append([]int64(nil), st.turnStarts[len(st.turnStarts)-st.turnCap:]...)
		}
		for st.byteCap > 0 && len(st.turns) > 1 && st.retainedBytes > st.byteCap {
			st.retainedBytes -= cachedTurnBytes(st.turns[:1])
			st.turns = append([]Turn(nil), st.turns[1:]...)
			st.turnStarts = append([]int64(nil), st.turnStarts[1:]...)
		}
	}
	st.cur = nil
	st.toolDetailBytes = 0
}

// addText starts a new reply segment (a text bubble).
func (st *parseState) addText(text string) {
	st.ensure()
	st.cur.Segments = append(st.cur.Segments, Segment{Text: text})
}

// lastSegmentText reports whether the current turn's last segment text already
// equals s — so a Codex task_complete doesn't duplicate the closing agent_message.
func lastSegmentText(st *parseState, s string) bool {
	if st.cur == nil || len(st.cur.Segments) == 0 {
		return false
	}
	for i := len(st.cur.Segments) - 1; i >= 0; i-- {
		segment := st.cur.Segments[i]
		if segment.Context != nil && segment.Text == "" && len(segment.Steps) == 0 {
			continue
		}
		return segment.Text == s
	}
	return false
}

// addSteps attaches tool steps to the current segment (the tools that ran after the
// last text bubble); if none exists yet, opens a leading tools-only segment so the
// steps that preceded the first text still appear in order.
func (st *parseState) addSteps(steps []Step) {
	if len(steps) == 0 {
		return
	}
	st.ensure()
	for i := range steps {
		step := &steps[i]
		if st.stepOff != st.off {
			st.stepOff, st.stepOrdinal = st.off, 0
		}
		if st.sourceID != "" {
			step.InputRef = toolInputRef(st.sourceID, st.off, st.stepOrdinal, *step)
			if step.Call != nil {
				step.Call.Ref = step.InputRef
			}
		}
		st.stepOrdinal++
		if st.fullTools {
			step.Input, step.Workdir, step.DetailsTruncated = step.fullInput, step.fullWorkdir, false
		}
		step.fullInput, step.fullWorkdir = "", ""
		if st.fullTools {
			continue
		}
		for _, field := range []*string{&step.Input, &step.Workdir} {
			value, cut := boundedToolText(*field, maxTurnToolDetailBytes-st.toolDetailBytes)
			*field = value
			step.DetailsTruncated = step.DetailsTruncated || cut
			st.toolDetailBytes += len(value)
		}
	}
	if len(st.cur.Segments) == 0 {
		st.cur.Segments = append(st.cur.Segments, Segment{})
	}
	last := &st.cur.Segments[len(st.cur.Segments)-1]
	last.Steps = append(last.Steps, steps...)
}

// open starts a fresh turn at a user prompt, closing the previous one. ts is the
// prompt's log timestamp (RFC3339), used for the chat view's time label.
func (st *parseState) open(prompt, ts string) {
	st.flush()
	st.cur = &Turn{Prompt: prompt, Time: ts}
	st.curStart = st.off
	st.attachContexts()
}

// openCommand starts a lightweight local slash-command turn (kind:"command").
func (st *parseState) openCommand(cmd, ts string) {
	st.flush()
	st.cur = &Turn{Kind: "command", Prompt: cmd, Time: ts}
	st.curStart = st.off
	st.attachContexts()
}

// ensure opens a prompt-less turn for assistant output that arrived with no
// preceding prompt (the tail began mid-turn).
func (st *parseState) ensure() {
	if st.cur == nil {
		st.cur = &Turn{}
		st.curStart = st.off
		st.attachContexts()
	}
}

// parseTurns streams path from startOffset through step. Pass startOffset = -1 to
// "tail" the last maxTailBytes (dropping the partial first line); pass a known
// line-aligned offset (from a prior parse) to resume incrementally. Returns the
// turns, the byte offset where the LAST turn began (-1 if none), and the file
// size it parsed to.
func parseTurns(path string, startOffset int64, step stepFn) ([]Turn, int64, int64, error) {
	return parseTurnsFrom(path, startOffset, step, 0)
}

func parseTurnsFrom(path string, startOffset int64, step stepFn, ordinal int) ([]Turn, int64, int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, -1, 0, err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return nil, -1, 0, err
	}
	size := fi.Size()

	start := startOffset
	dropPartial := false
	if start < 0 { // tail mode
		start = 0
		if size > maxTailBytes {
			start = size - maxTailBytes
			dropPartial = true // we seeked into the middle of a line
		}
	}
	if start > size {
		start = size
	}
	if _, err := f.Seek(start, io.SeekStart); err != nil {
		return nil, -1, size, err
	}

	r := bufio.NewReaderSize(f, 64*1024)
	off := start
	if dropPartial {
		first, _ := r.ReadString('\n')
		off += int64(len(first))
	}
	st := &parseState{off: off, sourceID: recordSourceID(path), nextOrdinal: ordinal, turnCap: cacheTurnCap, byteCap: cacheByteCap}
	for {
		line, rerr := r.ReadString('\n')
		if len(line) > 0 {
			st.off = off
			if strings.TrimSpace(line) != "" {
				step(strings.TrimRight(line, "\n"), st)
			}
			off += int64(len(line))
		}
		if rerr != nil {
			if rerr != io.EOF {
				return nil, -1, size, rerr
			}
			break
		}
	}
	st.flush()
	last := int64(-1)
	if n := len(st.turnStarts); n > 0 {
		last = st.turnStarts[n-1]
	}
	return st.turns, last, size, nil
}

// cacheTurnCap bounds how many turns the cache retains per session, so a
// long-lived session can't grow the cache without limit. Trimming the FRONT is
// safe — we only ever extend forward, and the incremental restart depends on the
// last turn's offset, not the front.
const cacheTurnCap = 800

type cacheEntry struct {
	path                string
	size                int64
	turns               []Turn
	nextLine            int64 // Codex: first byte not yet consumed as a complete JSONL record
	lastTurn            int64 // byte offset of the last turn's start (-1 if none)
	pendingContexts     []ContextRecord
	pendingContextStart int64
	// file and mtime are the log as it was stat'ed BEFORE the parse: which file (an
	// atomic replace is another file at the same path) and when it last changed (a
	// rewrite in place can keep the size). Size alone used to stand for "unchanged",
	// so a same-size rewrite or replace served the old turns (%12, 2026-10-06).
	file          os.FileInfo
	mtime         time.Time
	lastUse       time.Time
	used          uint64
	retainedBytes int64
}

// Loader caches parsed transcripts per session and re-parses incrementally as the
// log grows (see Load).
type Loader struct {
	mu         sync.Mutex
	m          map[string]*cacheEntry
	dsh        map[string]*dshCacheEntry
	cacheNow   func() time.Time
	cacheClock uint64
}

var defaultLoader = &Loader{m: map[string]*cacheEntry{}}

func (l *Loader) load(agent, sessionID string, maxTurns int) ([]Turn, error) {
	if sessionID == "" {
		return nil, nil
	}
	if normalizeAgent(agent) == "dsh" {
		turns, _, err := l.loadDSH(sessionID, maxTurns)
		return turns, err
	}
	if normalizeAgent(agent) == "codex" {
		return l.loadCodexPaths(codexLogPaths(sessionID), maxTurns)
	}
	path, step := resolveLog(agent, sessionID)
	if path == "" || step == nil {
		return nil, nil
	}
	return l.loadFile(path, step, maxTurns)
}

// Load reads content through the operation's path snapshot, with the same
// incremental parser and file identity checks as a direct transcript read.
func (s *CodexPathScope) Load(sessionID string, maxTurns int) ([]Turn, error) {
	return defaultLoader.loadCodexPaths(s.paths(sessionID), maxTurns)
}

func (s *CodexPathScope) LogPath(sessionID string) string {
	paths := s.paths(sessionID)
	if len(paths) == 0 {
		return ""
	}
	return paths[0] // keep the base rollout's byte-offset accounting identity
}

func (l *Loader) loadCodexPaths(paths []string, maxTurns int) ([]Turn, error) {
	limit := maxTurns
	if limit <= 0 || limit > cacheTurnCap {
		limit = cacheTurnCap
	}
	var turns []Turn
	ordinal := 0
	for _, path := range paths {
		part, err := l.loadCodexFile(path, limit)
		if err != nil {
			return nil, err
		}
		for _, original := range part {
			t := original
			t.Ordinal += ordinal
			turns = append(turns, t)
		}
		if len(part) > 0 {
			ordinal += part[len(part)-1].Ordinal
		}
		turns = lastN(turns, limit)
	}
	return turns, nil
}

func (l *Loader) loadFile(path string, step stepFn, maxTurns int) ([]Turn, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	if hit := l.cached(path); hit != nil && hit.path == path {
		if fi, err := os.Stat(path); err == nil {
			same := hit.file != nil && os.SameFile(hit.file, fi)
			switch {
			case same && fi.Size() == hit.size && fi.ModTime().Equal(hit.mtime): // unchanged
				return lastN(hit.turns, maxTurns), nil
			case same && fi.Size() > hit.size && hit.lastTurn >= 0 && len(hit.turns) > 0:
				// grew → re-parse only from the last turn's start and splice.
				tail, last, size, perr := parseTurnsFrom(path, hit.lastTurn, step, hit.turns[len(hit.turns)-1].Ordinal-1)
				if perr == nil {
					merged := make([]Turn, 0, len(hit.turns)-1+len(tail))
					merged = append(merged, hit.turns[:len(hit.turns)-1]...)
					merged = append(merged, tail...)
					newLast := hit.lastTurn
					if len(tail) > 0 {
						newLast = last
					}
					if len(merged) > cacheTurnCap {
						merged = append([]Turn(nil), merged[len(merged)-cacheTurnCap:]...)
					}
					l.retain(&cacheEntry{path: path, size: size, turns: merged, lastTurn: newLast, file: fi, mtime: fi.ModTime()})
					return lastN(merged, maxTurns), nil
				}
			}
		}
	}

	// Cold, shrunk, replaced or rewritten: stream from the source beginning for ordinals.
	fi, _ := os.Stat(path) // nil leaves the next call to parse again
	turns, last, size, err := parseTurnsFrom(path, 0, step, 0)
	if err != nil {
		delete(l.m, path)
		return nil, err
	}
	if len(turns) > cacheTurnCap {
		turns = append([]Turn(nil), turns[len(turns)-cacheTurnCap:]...)
	}
	entry := &cacheEntry{path: path, size: size, turns: turns, lastTurn: last}
	if fi != nil {
		entry.file, entry.mtime = fi, fi.ModTime()
	}
	l.retain(entry)
	if len(turns) == 0 {
		return nil, nil
	}
	return lastN(turns, maxTurns), nil
}

// normalizeAgent maps a display name or key ("Claude Code", "claude", "Codex")
// to a parser key.
func normalizeAgent(agent string) string {
	a := strings.ToLower(agent)
	switch {
	case strings.Contains(a, "claude"):
		return "claude"
	case strings.Contains(a, "codex"):
		return "codex"
	case strings.Contains(a, "opencode"):
		return "opencode"
	case a == "dsh" || strings.Contains(a, "deepseek"):
		return "dsh"
	case strings.Contains(a, "kimi"):
		return "kimi"
	case a == "agy" || strings.Contains(a, "antigravity"):
		return "agy"
	}
	return a
}

// lastN trims turns to the most recent n (oldest-first order preserved) and
// clones the returned slice so callers cannot mutate or append into cached
// backing arrays held by defaultLoader.
func lastN(turns []Turn, n int) []Turn {
	if n > 0 && len(turns) > n {
		turns = turns[len(turns)-n:]
	}
	return slices.Clone(turns)
}

// clip shortens s to max runes with an ellipsis, collapsing whitespace — for a
// step's one-line detail.
func clip(s string, max int) string {
	s = strings.TrimSpace(strings.Join(strings.Fields(s), " "))
	r := []rune(s)
	if len(r) > max {
		return string(r[:max]) + "…"
	}
	return s
}

// fileIno is a file's inode, or 0 where the platform does not say.
func fileIno(fi os.FileInfo) uint64 {
	if st, ok := fi.Sys().(*syscall.Stat_t); ok {
		return uint64(st.Ino)
	}
	return 0
}

// No source path leaves the parser; different rollout shards can reuse offsets.
func recordSourceID(path string) string {
	sum := sha256.Sum256([]byte(path))
	return fmt.Sprintf("log-%x", sum[:12])
}
