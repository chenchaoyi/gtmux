package mine

import (
	"bufio"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/chenchaoyi/gtmux/internal/dsh"
	"github.com/chenchaoyi/gtmux/internal/transcript"
)

// convo is the one conversation state machine every agent's reader feeds. An agent's
// log differs in envelope (Claude's records, Codex's payloads, Kimi's journal, the
// transcript gtmux writes for opencode) but not in what the miner needs from it: who
// spoke, what tool ran, what it printed. Each reader translates its envelope into these
// four calls; the judgement (machine subtraction, paste bound, lexicon, error
// signature) lives here once.
type convo struct {
	sourceFile   string
	sourceOffset int64
	o            readOpts
	res          readResult

	lastAssistant string
	spoke         bool              // the assistant has spoken since the last human line
	tools         map[string]string // tool-call id → name, results pending
	shell         func(name string) bool
	session       string
	project       string
}

func newConvo(o readOpts, shell func(string) bool) *convo {
	c := &convo{
		o:     o,
		res:   readResult{errors: map[string]errorHit{}, projects: map[string]projectHit{}},
		shell: shell,
		tools: map[string]string{},
	}
	c.lastAssistant, c.spoke = o.carry.Tail, o.carry.Spoke
	c.session, c.project = o.carry.Session, o.carry.Project
	for id, name := range o.carry.Tools {
		c.tools[id] = name
	}
	return c
}

func (c *convo) meta(session, cwd string) {
	if session != "" {
		c.session = session
	}
	if cwd != "" {
		c.project = filepath.Base(cwd)
	}
}

func (c *convo) assistant(text string) {
	if t := strings.TrimSpace(text); t != "" {
		c.lastAssistant = t
		c.spoke = true
	}
}

func (c *convo) toolCall(id, name string) {
	if id != "" {
		c.tools[id] = name
	}
}

// toolResult tallies an error signature when the tool was a shell and its output
// holds a hard failure.
func (c *convo) toolResult(id, output string, at int64) {
	name := c.tools[id]
	delete(c.tools, id)
	if !c.shell(name) {
		return
	}
	sig, ok := errorSignature(output)
	if !ok {
		return
	}
	h := c.res.errors[sig]
	h.line, h.session = sig, c.session
	h.count++
	h.at = maxInt64(h.at, at)
	c.res.errors[sig] = h
}

// human is a line the agent's log attributes to the user. The subtractions that are
// agent-independent run here: harness blocks and gtmux's wake lines (the hook's own
// classifier), `gtmux send` heads, pastes. Envelope-specific drops (a Codex
// `<environment_context>` block, a Kimi injection origin) happen in the reader before
// this call — a reader passes only what its agent would have shown as a typed turn.
func (c *convo) human(raw string, at int64, uid string) {
	text, kind := transcript.ClassifyUserPrompt(raw)
	if kind != transcript.PromptUser {
		return
	}
	spoke := c.spoke
	c.spoke = false
	if c.o.machine[HeadKey(text)] {
		return // the machine typed this (gtmux send) — not the human
	}
	if utf8.RuneCountInString(text) > pasteRunes {
		return
	}
	c.res.humanLines++
	if c.project != "" {
		ph := c.res.projects[c.project]
		if ph.sessions == nil {
			ph.sessions = map[string]bool{}
		}
		ph.lines++
		ph.at = maxInt64(ph.at, at)
		if c.session != "" {
			ph.sessions[c.session] = true
		}
		c.res.projects[c.project] = ph
	}
	if at < c.o.sinceUnix || !spoke {
		return
	}
	candKind := ""
	switch {
	case isCorrectionShaped(text):
		candKind = KindCorrection
	case isApprovalShaped(text):
		candKind = KindApproval
	default:
		return
	}
	c.res.corrections = append(c.res.corrections, Candidate{
		Kind: candKind, ID: candidateID(c.session, uid), At: at,
		Session: c.session, Project: c.project,
		SourceFile: c.sourceFile, SourceOffset: c.sourceOffset, SourceTurn: uid,
		Line:    clipRunes(strings.Join(strings.Fields(text), " "), lineRunes),
		Context: tailRunes(strings.Join(strings.Fields(c.lastAssistant), " "), contextRunes),
	})
}

func (c *convo) finish() readResult {
	c.res.carry = carryState{Session: c.session, Project: c.project, Spoke: c.spoke, Tail: tailRunes(c.lastAssistant, contextRunes), Tools: pendingTools(c.tools)}
	return c.res
}

// maxLogLineBytes bounds single-line buffering in readLog so a multi-gigabyte
// log line cannot exhaust process memory. Oversized lines are drained to their
// terminating newline, advancing the byte watermark accurately without parsing.
const maxLogLineBytes = 4 << 20

// readLog walks a log from start to its last COMPLETE line, handing each line to step,
// and returns the offset after that line — a trailing partial line (the agent
// mid-write) is left for the next pass.
func readLog(path string, start int64, o readOpts, shell func(string) bool, step func(line string, c *convo)) (res readResult, end int64, err error) {
	c := newConvo(o, shell)
	f, err := os.Open(path)
	if err != nil {
		return c.finish(), start, err
	}
	defer f.Close()
	if _, err := f.Seek(start, io.SeekStart); err != nil {
		return c.finish(), start, err
	}
	r := bufio.NewReaderSize(f, 256*1024)
	off := start
	var buf []byte
	for {
		buf = buf[:0]
		var lineBytes int64
		oversized := false
		sawNewline := false
		var rerr error
		for {
			frag, ferr := r.ReadSlice('\n')
			lineBytes += int64(len(frag))
			if !oversized {
				if len(buf)+len(frag) > maxLogLineBytes {
					oversized = true
					buf = buf[:0]
				} else {
					buf = append(buf, frag...)
				}
			}
			if ferr == bufio.ErrBufferFull {
				continue
			}
			if len(frag) > 0 && frag[len(frag)-1] == '\n' {
				sawNewline = true
			}
			rerr = ferr
			break
		}
		if rerr != nil && rerr != io.EOF {
			return c.finish(), off, rerr
		}
		if !sawNewline {
			break // partial tail — not consumed
		}
		if lineBytes == 0 {
			break
		}
		c.sourceFile, c.sourceOffset = path, off
		off += lineBytes
		if !oversized {
			step(string(buf), c)
		}
		if rerr == io.EOF {
			break
		}
	}
	return c.finish(), off, nil
}

// pendingTools keeps the tool-call ids whose result has not arrived, bounded — a
// runaway map would only mean a log that never answers its tool calls.
func pendingTools(m map[string]string) map[string]string {
	if len(m) == 0 {
		return nil
	}
	out := map[string]string{}
	for id, name := range m {
		if len(out) >= 16 {
			break
		}
		out[id] = name
	}
	return out
}

// Bounds. A typed line longer than pasteRunes is a paste, not a reaction; the clips keep
// a spool line readable.
const (
	pasteRunes   = 1500
	lineRunes    = 300
	contextRunes = 240
)

func clipRunes(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n]) + "…"
}

func tailRunes(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)
	return "…" + string(r[len(r)-n:])
}

type readOpts struct {
	policySince int64 // desktop learning consent; fences all content, including errors
	sinceUnix   int64
	machine     map[string]bool
	// dshSession carries the pre-resolved DSH session from mine.Run so readDSH
	// avoids re-scanning all DSH sessions for every file.
	dshSession *dsh.Session
	// carry is the conversational state at the offset a pass resumes from: whether the
	// assistant had spoken since the last human line, the tail of what it said, and the
	// tool-call ids still waiting for a result. Without it a pass that resumes right
	// after an assistant reply cannot see that the next human line answers one.
	carry carryState
}

// carryState is persisted per file in the ledger.
type carryState struct {
	Session string            `json:"session,omitempty"`
	Project string            `json:"project,omitempty"`
	Spoke   bool              `json:"spoke,omitempty"`
	Tail    string            `json:"tail,omitempty"`
	Tools   map[string]string `json:"tools,omitempty"` // tool-call id → name, results pending
}

type errorHit struct {
	line    string
	count   int
	at      int64
	session string
}

type projectHit struct {
	lines    int
	at       int64
	sessions map[string]bool
}

type readResult struct {
	humanLines  int
	corrections []Candidate
	errors      map[string]errorHit
	projects    map[string]projectHit
	carry       carryState
}
