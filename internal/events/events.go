// Package events is the session-events layer (see openspec session-events): an
// append-only, size-ROTATED lifecycle journal, fed by the hook. A tool-finish
// Resumed event is logged only when it clears an existing wait; other accepted
// lifecycle events are logged. The hook also feeds the state markers and notify
// queue; gtmux HQ and any consumer can SUBSCRIBE to sessions' execution by tailing it.
// It is not what the apps' SSE carries: /api/events sends radar revisions, alerts and
// owner-only awake change signals, and replays none of this journal.
//
// Growth is bounded by rotation, never truncation-in-place (which would break a
// follower): when the active file passes the cap it is renamed to a single
// rotated generation and a fresh file starts. Ceiling ≈ (cap × 2).
package events

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/chenchaoyi/gtmux/internal/diag"
	"github.com/chenchaoyi/gtmux/internal/state"
	"github.com/chenchaoyi/gtmux/internal/usercfg"
)

// Record is one logged lifecycle event (the stable additive contract).
type Record struct {
	RecordingPolicy string `json:"recording_policy,omitempty"`
	// TerminalRole is captured by the lifecycle producer. A later tmux pane
	// number has no bearing on the source of a historical event.
	TerminalRole   string `json:"terminal_role,omitempty"`
	MessageID      string `json:"message_id,omitempty"`
	MessageSeq     int64  `json:"message_seq,omitempty"`
	MessageRole    string `json:"message_role,omitempty"`
	HomeID         string `json:"home_id,omitempty"`
	TaskID         string `json:"task_id,omitempty"`
	BindingID      string `json:"binding_id,omitempty"`
	ResourceClosed *bool  `json:"resource_closed,omitempty"` // reap settlement, not writer/turn release
	Outcome        string `json:"outcome,omitempty"`         // structured audit settlement; not agent state
	Phase          string `json:"phase,omitempty"`           // selection | ledger | render | directory-sync
	Ts             int64  `json:"ts"`                        // unix seconds
	// Seq is a strictly increasing sequence number assigned at the single append
	// path (hq-attention-system): it gives consumers a total order and a durable
	// cursor position that survives rotation (byte offsets do not). Additive — a
	// legacy record without it reads as sequence-unknown (0) and is ordered by ts.
	Seq          int64  `json:"seq,omitempty"`
	DispatchHash string `json:"dispatch_hash,omitempty"`
	OpID         string `json:"op_id,omitempty"` // joins an audited act to diagnostics and knowledge
	Event        string `json:"event"`           // Stop | Waiting | Notification | UserPromptSubmit | PreCompact | …
	State        string `json:"state"`           // derived: working | waiting | idle | …
	Pane         string `json:"pane,omitempty"`  // tmux pane id ("" for native)
	Loc          string `json:"loc,omitempty"`
	Session      string `json:"session,omitempty"`
	Agent        string `json:"agent,omitempty"`
	Kind         string `json:"kind,omitempty"`       // waiting kind: permission | plan | question
	RequestAt    int64  `json:"request_at,omitempty"` // maintenance completion: timestamp of its trigger
	// Additive (hq-dispatch): a short content summary — the reply tail on Stop, the
	// prompt's normalized head on UserPromptSubmit (so dispatch verify can match a
	// submission deterministically from the stream, not by screen-reading).
	Summary string `json:"summary,omitempty"`
	// Additive (hq-dispatch): a deterministic turn-end classification on Stop —
	// "asking" (the reply ends on a question to the user) or "report". Empty otherwise.
	Class string `json:"class,omitempty"`
	// Additive (hq-attention-stream): on a prompt submission, whether the payload is a
	// real INSTRUCTION ("instruction") rather than harness-injected content or gtmux's
	// own wake line echoed back. Empty otherwise, and on a legacy record.
	//
	// It deliberately does NOT say WHO authored the instruction: a task `gtmux spawn`
	// delivered carries one too, and this field cannot separate them. An instruction
	// reaching a session is a fleet change either way, and when in doubt the classifier
	// must guess "instruction": a duplicate costs a line, a miss costs the user's words.
	//
	// WHO is answered elsewhere and at READ time, by joining against the audit trail's
	// record of the delivery (AuthorOf, issue #1156). It is not a field here because the
	// hook writing this record does not know: only the sender does, and it says so in its
	// own record a moment later.
	Origin string `json:"origin,omitempty"`
	// Additive (hq-chief-of-staff): a deterministic attention tier —
	// "routine" | "notable" | "important" — stamped at the source (Append) so a
	// supervisor can triage without the raw full text. Absent on a legacy record, which
	// reads as "routine".
	Severity string `json:"severity,omitempty"`
	// AgentSession is the agent's own conversation id for the session that produced
	// this event (hook-pane-identity follow-up). It is what makes a PANE-LESS record
	// attributable later: a pane id can be missing for reasons outside gtmux's control
	// — on 2026-08-18 Claude moved a session into a background host with no
	// $TMUX_PANE, and 28 records over 4h18m landed with no pane while the pane itself
	// worked on — and without this field the only way back was matching the summary
	// prose against transcripts. Measured on three of those records, that matched the
	// right session once: a heuristic with a real miss rate, and not something whose
	// output belongs in an audit trail.
	//
	// With the id present the same recovery is a LOOKUP — session → pane through the
	// resume binding — so a reader can attribute at READ time. Nothing rewrites the
	// stream: the log stays append-only, and this is the key a later join uses.
	AgentSession     string `json:"agent_session,omitempty"`
	KnowledgeAllowed *bool  `json:"knowledge_allowed,omitempty"`
	Client           string `json:"client,omitempty"` // verified native Codex originator
	// AgentKey is the canonical agent key on records that persist session lineage.
	// Agent/AgentSession above remain the event producer's display/session pair.
	AgentKey             string `json:"agent_key,omitempty"`
	PreviousAgentKey     string `json:"previous_agent_key,omitempty"`
	PreviousAgentSession string `json:"previous_agent_session,omitempty"`
	// Actor names WHO performed an AUDITED act, in the action log's own vocabulary:
	// "hq", "agent:%N", "phone:<id>", "user", "system". Set from diag.Caller() at the
	// moment of the act, empty on everything that is not an audit record.
	//
	// The action log has carried this all along and the journal did not, which left the
	// two trails disagreeing about the same act: on 2026-09-20 the log said a send into
	// %18 came from `hq` while the journal recorded only that a send happened. A reader
	// that can only reach the journal — every surface, by the rule that surfaces read
	// status and not logs — therefore could not say who spoke, and the chat attributed
	// HQ's words to the person reading them (who-sent-this-turn).
	Actor string `json:"actor,omitempty"`
}

// OriginInstruction marks a prompt submission whose payload is a real instruction —
// typed prose or a slash command. See Record.Origin: author-agnostic by design.
const OriginInstruction = "instruction"

const (
	TerminalRoleHQ         = "hq"
	TerminalRoleWorker     = "worker"
	TerminalRoleUnverified = "unverified"
)

// ControlPrefix namespaces gtmux's OWN control records (`gtmux:distill`,
// `gtmux:self-check`, `gtmux:reconcile`, …) apart from the agent lifecycle events the
// hook appends. They ride the same Record shape so one line format serves every reader.
const ControlPrefix = "gtmux:"

// IsControl reports whether a record is gtmux's own bookkeeping rather than fleet
// activity. Sensors MUST exclude control records from the deltas they measure: a
// maintenance trigger that counted itself would satisfy its own zero-change gate
// forever, and a raised self-check would read as "the user was recently pinged" and
// suppress the very idle condition that raised it.
func IsControl(r Record) bool { return strings.HasPrefix(r.Event, ControlPrefix) }

// Severity levels (attention tiers), lowest → highest.
const (
	SevRoutine   = "routine"
	SevNotable   = "notable"
	SevImportant = "important"
)

// SeverityRank orders the tiers for "this level and above" filtering; an
// unrecognized/empty level ranks as routine (0).
func SeverityRank(level string) int {
	switch level {
	case SevNotable:
		return 1
	case SevImportant:
		return 2
	default:
		return 0 // routine, and any legacy/empty value
	}
}

// Severity classifies a record's attention tier deterministically (no LLM) from
// fields the record already carries. It ranks URGENCY — how much someone is waiting on
// the supervisor — NOT relevance: a Waiting (the pane needs the user), an "asking"
// turn-end, and a crashed turn (StopFailure — the turn died on an agent/API error, which
// must never read as a finish) are important. A "report" turn-end, the session lifecycle
// events, and a submission that carries an INSTRUCTION are notable — they change the
// picture without anyone being blocked. Everything else is routine.
//
// A submitted instruction was routine until hq-attention-stream, while the playbook
// called `--severity important` "the attention stream" — so an HQ following its own
// playbook could not see what the user told a session to do. Severity is pure, so the
// verdict has to arrive on the record (Origin), stamped by the hook's own classifier.
func Severity(r Record) string {
	switch r.Event {
	case "Waiting":
		if r.Kind != "" {
			return SevImportant
		}
		return SevNotable
	case "Stop":
		if r.Class == "asking" {
			return SevImportant
		}
		return SevNotable
	case "StopFailure":
		return SevImportant
	case "SessionStart", "SessionEnd", "Resumed", "PreCompact", "Interrupt", "TurnStarted":
		return SevNotable
	case "UserPromptSubmit":
		if r.Origin == OriginInstruction {
			return SevNotable // an instruction reached a session — a fleet change
		}
		return SevRoutine // harness injection, an echoed wake line: not an act
	default:
		return SevRoutine
	}
}

// Path is the active event log.
func Path() string { return state.StorePath("events.jsonl") }

// rotatedPath is the single retained older generation.
func rotatedPath() string { return state.StorePath("events.1.jsonl") }

// defaultCapBytes is the active-file size cap (config eventsCapMB, default 20).
const defaultCapMB = 20

// capBytes reads the configured cap (~/.config/gtmux/config.json eventsCapMB),
// defaulting to 20 MB. A non-positive value disables the log entirely (0 cap).
func capBytes() int64 {
	size, _ := configuredCapBytes()
	return size
}

func configuredCapBytes() (int64, error) {
	mb := defaultCapMB
	var c struct {
		EventsCapMB *int `json:"eventsCapMB"`
	}
	err := usercfg.Load(&c)
	if err == nil && c.EventsCapMB != nil {
		mb = *c.EventsCapMB
	}
	return int64(mb) << 20, err
}

// Append writes one record (best-effort — a telemetry log must never fail a
// hook). It rotates FIRST when the active file is at/over the cap, so the log
// can never single-point-explode.
func Append(r Record) {
	if err := appendChecked(r); err != nil {
		diag.ReportStoreFailure("events", err)
	}
}

// AppendChecked lets a source reconciler advance only after journal delivery.
// A disabled journal cannot claim coverage of a conversation's messages.
func AppendChecked(r Record) error {
	return appendWithCap(r, capBytes(), true)
}

func appendChecked(r Record) error {
	return appendWithCap(r, capBytes(), false)
}

func appendWithCap(r Record, cap int64, required bool) (err error) {
	if cap <= 0 {
		// Leave a gap in an existing sequence if a user instruction could not
		// be recorded. No event file, body or target identity is written.
		if r.Event == "UserPromptSubmit" && r.Origin == OriginInstruction {
			if _, err := os.Lstat(seqPath()); !os.IsNotExist(err) && advanceSequence(os.O_RDWR) == 0 {
				return fmt.Errorf("cannot advance existing sequence while event recording is disabled")
			}
		}
		if required {
			return fmt.Errorf("event journal is disabled")
		}
		return nil
	}
	// Sequence allocation and the journal are both fallible. A missed user
	// instruction invalidates previous coverage even if the next ordinary
	// record can reuse a perfectly contiguous sequence.
	if r.Event == "UserPromptSubmit" && r.Origin == OriginInstruction {
		defer func() {
			if err != nil {
				err = errors.Join(err, invalidateRecording())
			}
		}()
	}
	if err := state.MkdirAll(state.Dir(), 0o755); err != nil {
		return err
	}
	// Only these sources can establish an authority boundary for a continuation.
	if r.Event == "UserPromptSubmit" || r.Event == "Stop" || r.Event == "StopFailure" {
		r.RecordingPolicy = RecordingPolicy()
		if size, err := configuredCapBytes(); err != nil || size <= 0 {
			return fmt.Errorf("event recording policy changed during append")
		}
	}
	// Stamp a missing timestamp defensively so time-windowed readers and sensors
	// never silently drop records whose caller forgot to set Ts.
	if r.Ts == 0 {
		r.Ts = time.Now().Unix()
	}
	// Stamp the attention tier at the source so it is persisted and queryable
	// without recompute; leave an explicitly-set value untouched (future-proofing).
	if r.Severity == "" {
		r.Severity = Severity(r)
	}
	// Hold the exclusive sequence lock across sequence assignment, rotation, and
	// O_APPEND write so concurrent writers cannot double-rotate events.1.jsonl or
	// commit out-of-order Seq values.
	return withSequenceLock(os.O_RDWR|os.O_CREATE, func(advance func() int64) error {
		if r.Event == "UserPromptSubmit" || r.Event == "Stop" || r.Event == "StopFailure" {
			r.RecordingPolicy = RecordingPolicy()
			if size, err := configuredCapBytes(); err != nil || size <= 0 {
				return fmt.Errorf("event recording policy changed during append")
			}
		}
		if r.Seq == 0 {
			r.Seq = advance()
			if r.Seq == 0 {
				return fmt.Errorf("sequence counter unavailable")
			}
		}
		if err := rotateIfNeeded(cap); err != nil {
			return err
		}
		line, err := json.Marshal(r)
		if err != nil {
			return err
		}
		f, err := state.OpenFile(Path(), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
		if err != nil {
			return err
		}
		line = append(line, '\n')
		n, werr := f.Write(line)
		cerr := f.Close()
		if werr != nil {
			return werr
		}
		if n != len(line) {
			return fmt.Errorf("short write: %d/%d bytes", n, len(line))
		}
		return cerr
	})
}

// rotateIfNeeded renames the active file to the single rotated generation when it
// reaches the cap. A rename is cheap + atomic-ish; a concurrent appender simply
// opens the fresh file on its next Append.
func rotateIfNeeded(cap int64) error {
	fi, err := os.Stat(Path())
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if fi.Size() < cap {
		return nil
	}
	return os.Rename(Path(), rotatedPath()) // overwrites any prior generation
}

// OverCeiling reports whether the active log has grown past ~2× its rotation cap —
// a sign rotation is NOT firing (it should keep the active file under the cap). It is
// a cheap, LLM-free health probe for the self-check sensor. False when the log is
// absent or the cap is disabled.
func OverCeiling() bool {
	cap := capBytes()
	if cap <= 0 {
		return false
	}
	fi, err := os.Stat(Path())
	if err != nil {
		return false
	}
	return fi.Size() > 2*cap
}

// Read returns records from the last `sinceSecs` seconds (0 = all retained),
// oldest-first, spanning the rotated generation so a recent window isn't cut at
// a rotation boundary. now is the reference time in unix seconds.
func Read(sinceSecs, now int64) []Record {
	if sinceSecs <= 0 {
		return readMatching(func(Record) bool { return true })
	}
	return readTailSinceCutoff(now - sinceSecs)
}

const tailStopRun = 64

func readTailSinceCutoff(cutoff int64) []Record {
	var perFile [][]Record
	var seen []os.FileInfo
	for _, path := range []string{Path(), rotatedPath()} {
		f, err := os.Open(path)
		if err != nil {
			continue
		}
		fi, err := f.Stat()
		duplicate := false
		for _, prev := range seen {
			if err == nil && os.SameFile(prev, fi) {
				duplicate = true
			}
		}
		if err != nil || duplicate {
			f.Close()
			continue
		}
		seen = append(seen, fi)
		var rev []Record
		oldRun := 0
		complete := newestLines(f, fi.Size(), func(line []byte) bool {
			var hdr struct {
				Ts int64 `json:"ts"`
			}
			if json.Unmarshal(line, &hdr) != nil {
				return true
			}
			if hdr.Ts >= cutoff {
				oldRun = 0
				var r Record
				if json.Unmarshal(line, &r) == nil {
					rev = append(rev, r)
				}
				return true
			}
			if hdr.Ts > 0 {
				oldRun++
				if oldRun >= tailStopRun {
					return false
				}
			}
			return true
		})
		f.Close()
		for l, r := 0, len(rev)-1; l < r; l, r = l+1, r-1 {
			rev[l], rev[r] = rev[r], rev[l]
		}
		perFile = append(perFile, rev)
		if !complete {
			break
		}
	}
	var out []Record
	for i := len(perFile) - 1; i >= 0; i-- {
		out = append(out, perFile[i]...)
	}
	return out
}

// Filter while scanning, before retaining Record values and their strings. A
// caught-up cursor must not materialize the entire journal on every serve tick.
func readMatching(keep func(Record) bool) []Record {
	var out []Record
	for _, p := range []string{rotatedPath(), Path()} { // oldest generation first
		scanFile(p, func(r Record) {
			if keep(r) {
				out = append(out, r)
			}
		})
	}
	return out
}

func scanFile(path string, visit func(Record)) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 1<<20)
	for sc.Scan() {
		var r Record
		if json.Unmarshal(sc.Bytes(), &r) != nil {
			continue
		}
		visit(r)
	}
}

// Format renders a record as one compact human line (shared by the CLI printer
// and any consumer): "HH:MM:SS  state·kind  loc  agent  (event)".
//
// A CONTROL record carries none of those columns — it has no pane, loc or state — so it
// renders as its tag + event + summary instead. Without this branch a raised maintenance
// trigger printed as a row of blanks, which is why `gtmux events` could not answer "did
// the periodic distill run?" even once the record was in the journal.
func Format(r Record) string { return FormatAttributed(r, "") }

// FormatAttributed renders a record, optionally naming a pane it was ATTRIBUTED to at
// READ time rather than recorded with.
//
// The two are shown differently on purpose — `(%13)` was observed, `(~%13)` was worked
// out — because they can disagree. A recorded pane is what the hook saw at the moment
// the event happened; an attributed one is where that conversation lives NOW, resolved
// through the resume binding. For a session that has since moved panes the second
// answers a slightly different question, and a reader who cannot tell them apart would
// have no way to notice.
func FormatAttributed(r Record, attributed string) string {
	if IsControl(r) {
		line := clock(r.Ts) + "  [CONTROL " + r.Event + "]"
		// An audited act names who performed it, so the journal line reads the same as
		// the action log's (who-sent-this-turn). Absent on everything else.
		if r.Actor != "" {
			line += "  " + r.Actor + " →"
		}
		if r.Summary != "" {
			line += "  " + r.Summary
		}
		return line
	}
	var b strings.Builder
	b.WriteString(clock(r.Ts))
	b.WriteString("  ")
	st := r.State
	if r.Kind != "" {
		st += "·" + r.Kind
	}
	b.WriteString(pad(st, 16))
	loc := r.Loc
	if loc == "" {
		loc = r.Session
	}
	b.WriteString("  ")
	b.WriteString(pad(loc, 14))
	if r.Agent != "" {
		b.WriteString("  ")
		b.WriteString(r.Agent)
	}
	switch {
	case r.Pane != "":
		b.WriteString(" (" + r.Pane + ")")
	case attributed != "":
		b.WriteString(" (~" + attributed + ")")
	}
	return b.String()
}

// clock renders a record's unix ts as HH:MM:SS (local), "--:--:--" for 0.
func clock(ts int64) string {
	if ts <= 0 {
		return "--:--:--"
	}
	return time.Unix(ts, 0).Format("15:04:05")
}

func pad(s string, n int) string {
	if len(s) >= n {
		return s
	}
	return s + strings.Repeat(" ", n-len(s))
}
