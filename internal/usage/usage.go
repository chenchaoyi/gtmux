// Package usage is the usage-watch layer (see openspec usage-watch): per-session
// token accounting, layered per-agent-type thresholds, and ahead-of-time
// projections — all DETERMINISTIC (parsed from the agent's own session log,
// zero LLM calls, cgo-free), in keeping with the digest layer's cost model.
//
// Three facts per session, three different mechanics:
//   - context footprint: the LAST assistant message's input + cache_read +
//     cache_creation tokens ≈ the live context — exact, from the log tail.
//   - rate: output tokens/min over a recent sliding window — exact from the
//     tail (a 10-min window sits comfortably inside the tail bytes).
//   - cumulative burn: total output tokens — kept in a small persistent counter
//     (state/usage/<session>.json) updated INCREMENTALLY by byte offset, so no
//     caller ever re-scans a 100 MB log (the first-ever scan pays once).
package usage

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/chenchaoyi/gtmux/internal/dsh"
	"github.com/chenchaoyi/gtmux/internal/state"
	"github.com/chenchaoyi/gtmux/internal/transcript"
)

// Session is one agent session's usage snapshot (the CLI/API/digest shape).
type Session struct {
	Agent      string  `json:"agent"` // agent key (claude/codex/…)
	SessionID  string  `json:"sessionId"`
	OutTok     int64   `json:"out"`                  // cumulative output tokens (persistent counter)
	InTok      int64   `json:"in"`                   // cumulative non-cached input tokens
	CtxTok     int64   `json:"ctx_tok"`              // live context footprint (last msg in+cache)
	CtxFrac    float64 `json:"ctx"`                  // CtxTok / the model window
	Window     int64   `json:"window,omitempty"`     // the window CtxFrac was judged against
	RatePerMin int64   `json:"rate"`                 // output tokens/min over the recent window
	LastAt     int64   `json:"last_at"`              // epoch seconds of the last usage message
	Warn       string  `json:"usage_warn,omitempty"` // first breached/projected layer, "" = fine
}

// rateWindow is the sliding window the rate is computed over.
const rateWindow = 10 * time.Minute

// tailBytes bounds the log tail read per call — plenty for the last message +
// a 10-minute window, tiny against a multi-GB log.
const tailBytes = 1 << 20 // 1 MiB

// ForSession computes a session's usage snapshot. ok=false when the agent has
// no log layout or the log doesn't exist (fields then mean nothing).
func ForSession(agent, sessionID string, now time.Time) (Session, bool) {
	return ForSessionScoped(agent, sessionID, now, nil)
}

// ForSessionScoped reuses Codex discovery without caching accounting facts.
func ForSessionScoped(agent, sessionID string, now time.Time, scope *transcript.CodexPathScope) (Session, bool) {
	if agent == "dsh" {
		u, err := dsh.Sessions.Usage(sessionID)
		if err != nil || !u.Seen {
			return Session{}, false
		}
		s := Session{Agent: agent, SessionID: sessionID, OutTok: u.Total.Output, InTok: u.Total.Input,
			CtxTok: u.Pressure, Window: u.Window, LastAt: u.LastAt / 1000, RatePerMin: u.Rate(now)}
		if s.Window > 0 {
			s.CtxFrac = float64(s.CtxTok) / float64(s.Window)
		}
		return s, true
	}
	var path string
	if scope != nil && strings.EqualFold(agent, "codex") {
		path = scope.LogPath(sessionID)
	} else {
		path = transcript.LogPath(agent, sessionID)
	}
	if path == "" {
		return Session{}, false
	}
	fi, err := os.Stat(path)
	if err != nil {
		return Session{}, false
	}
	s := Session{Agent: agent, SessionID: sessionID}

	// Context + rate come from the tail (exact — the tail always contains the
	// last observation), and the tail also says which accounting shape this
	// agent logs, so read it first.
	tail := tailMessages(path, fi.Size())

	if len(tail) > 0 && tail[len(tail)-1].cumulative {
		// The log already states the session's running totals, so there is
		// nothing to accumulate — and nothing to scan: the last line is the
		// answer however long the log is. Summing these would multiply the
		// session's burn by its turn count.
		last := tail[len(tail)-1]
		s.OutTok, s.InTok = last.totalOut, last.totalIn
	} else {
		// Per-message deltas: fold them into a persistent counter, incrementally
		// by byte offset so no caller ever re-scans a huge log.
		c := loadCounter(agent, sessionID)
		if c.Offset > fi.Size() { // log replaced/truncated → rescan from zero
			c = counter{}
		}
		grew, msgs := scanFrom(path, c.Offset, fi.Size())
		var lastCum *msg
		for i := range msgs {
			m := msgs[i]
			if m.cumulative {
				lastCum = &msgs[i]
				continue
			}
			c.Out += m.out
			c.In += m.in
		}
		if lastCum != nil {
			c.Out, c.In = lastCum.totalOut, lastCum.totalIn
		}
		c.Offset = grew
		saveCounter(agent, sessionID, c)
		s.OutTok, s.InTok = c.Out, c.In
	}

	if len(tail) > 0 {
		last := tail[len(tail)-1]
		s.CtxTok = last.ctxTokens()
		s.LastAt = last.at.Unix()
		// Every reading is evidence about the model's window: what was held, fit.
		noteWindowEvidence(agent, last.model, s.CtxTok)
		if w := windowFor(agent, last.model, s.CtxTok, last.window); w > 0 {
			s.Window = w
			s.CtxFrac = float64(s.CtxTok) / float64(w)
		}
		s.RatePerMin = ratePerMin(tail, now)
	}
	return s, true
}

// ratePerMin is output tokens per minute over the recent window.
//
// The two log shapes need different arithmetic for the same number. Deltas are
// summed. Running totals are DIFFERENCED, and the baseline is the last reading
// from BEFORE the window when there is one — using the first reading inside it
// would credit the window with nothing at all whenever only one reading landed
// in it, which is the common case on a slow turn.
func ratePerMin(tail []msg, now time.Time) int64 {
	cut := now.Add(-rateWindow)
	if len(tail) > 0 && tail[len(tail)-1].cumulative {
		var base *msg
		var first time.Time
		for i := range tail {
			if tail[i].at.Before(cut) {
				base = &tail[i]
				continue
			}
			if first.IsZero() {
				first = tail[i].at
				if base == nil {
					base = &tail[i]
				}
			}
		}
		if base == nil || first.IsZero() {
			return 0
		}
		out := tail[len(tail)-1].totalOut - base.totalOut
		if out <= 0 {
			return 0
		}
		from := base.at
		if from.Before(cut) {
			from = cut
		}
		return perMinute(out, now.Sub(from).Minutes())
	}
	var winOut int64
	var first time.Time
	for _, m := range tail {
		if m.at.Before(cut) {
			continue
		}
		if first.IsZero() {
			first = m.at
		}
		winOut += m.out
	}
	if first.IsZero() {
		return 0
	}
	return perMinute(winOut, now.Sub(first).Minutes())
}

// perMinute divides, with a one-minute floor so a burst measured over seconds
// is not extrapolated into an alarming rate.
func perMinute(out int64, mins float64) int64 {
	if mins < 1 {
		mins = 1
	}
	return int64(float64(out) / mins)
}

// counter is the persistent per-session cumulative record.
type counter struct {
	Offset int64 `json:"offset"` // bytes of the log already folded in
	Out    int64 `json:"out"`
	In     int64 `json:"in"`
}

// Dir holds the per-session usage counters.
func Dir() string { return state.StorePath("usage") }

func counterPath(agent, sessionID string) string {
	return filepath.Join(Dir(), base64.RawURLEncoding.EncodeToString([]byte(agent+"\x00"+sessionID))+".json")
}

func loadCounter(agent, sessionID string) counter {
	var c counter
	b, err := os.ReadFile(counterPath(agent, sessionID))
	if err != nil {
		legacy := filepath.Join(Dir(), base64.RawURLEncoding.EncodeToString([]byte(sessionID))+".json")
		b, err = os.ReadFile(legacy)
	}
	if err == nil {
		_ = json.Unmarshal(b, &c)
	}
	return c
}

func saveCounter(agent, sessionID string, c counter) {
	if err := state.MkdirAll(Dir(), 0o755); err != nil {
		return
	}
	b, _ := json.Marshal(c)
	_ = state.WriteFile(counterPath(agent, sessionID), b, 0o644)
}
