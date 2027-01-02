package hq

import (
	"os"
	"strings"
	"testing"

	"github.com/chenchaoyi/gtmux/internal/ansi"
	"github.com/chenchaoyi/gtmux/internal/dispatch"
	"github.com/chenchaoyi/gtmux/internal/events"
	"github.com/chenchaoyi/gtmux/internal/hqworkspace"
	"github.com/chenchaoyi/gtmux/internal/limits"
	"github.com/chenchaoyi/gtmux/internal/radar"
)

const quotaFixture = `──────────────────
>
──────────────────
Antigravity CLI  quota limit reached
Quota limit reached  (Google AI Ultra)
You are subscribed to the best Google AI plan.

> Add AI credits
  Purchase top-up credits in your browser
  Switch model
  Continue with another available model (/model)
  Not now
  Wait until quota resets 4:03 PM

Keyboard: ↑/↓ navigate  enter select  esc close

                 auto · Gemini Neon · high`

func TestAgyQuotaSheet(t *testing.T) {
	for _, c := range []string{"38;5;244", "38;2;126;134;173"} {
		if got := quotaSheet("\x1b[" + c + "m" + quotaFixture + "\x1b[0m"); got != "Gemini Neon" {
			t.Fatal(got)
		}
	}
	if quotaSheet(strings.ReplaceAll(quotaFixture, "Neon", "Carbon")) != "Gemini Carbon" {
		t.Fatal("carbon")
	}
	for _, s := range []string{"esc close", "Run this command?\n" + quotaFixture, quotaFixture + "\n>", "Press up to edit queued messages\n" + quotaFixture, "esc to cancel\n" + quotaFixture, quotaFixture + "\n" + quotaFixture,
		strings.ReplaceAll(quotaFixture, "esc close", "esc cancel"), strings.ReplaceAll(quotaFixture, "Gemini Neon", "Claude"), strings.ReplaceAll(quotaFixture, "\n>\n", "\n> draft\n"), strings.ReplaceAll(quotaFixture, "Switch model", "Allow once"), strings.ReplaceAll(quotaFixture, "Not now", "> Not now")} {
		if quotaSheet(s) != "" {
			t.Fatal(s)
		}
	}
	rule := strings.Repeat("─", 160)
	normal := rule + "\n>\n" + rule + "\n? for shortcuts  auto · Gemini Neon · high"
	if !quotaComposer(normal, "Gemini Neon", false) || quotaComposer(normal, "Gemini Carbon", false) || quotaComposer(quotaFixture, "Gemini Neon", false) {
		t.Fatal("composer")
	}
}

func TestAgyQuotaEvidence(t *testing.T) {
	week := limits.Window{Agent: "agy", Model: "Gemini", Kind: limits.KindWeekModel, ObservedAt: 102, PctUsed: 85}
	session := week
	session.Kind = limits.KindSessionModel
	if quotaRecovered([]limits.Window{week, session}, 101, 105) != 102 {
		t.Fatal("warn is not exhausted")
	}
	for _, mut := range []func(*limits.Window){
		func(w *limits.Window) { w.Agent = "codex" }, func(w *limits.Window) { w.Model = "Claude & GPT" }, func(w *limits.Window) { w.PctUsed = 100 }, func(w *limits.Window) { w.Stale = true }, func(w *limits.Window) { w.ResetUnix = 105 }, func(w *limits.Window) { w.ObservedAt = 101 }, func(w *limits.Window) { w.ObservedAt = 106 }, func(w *limits.Window) { w.Kind = week.Kind },
	} {
		bad := session
		mut(&bad)
		if quotaRecovered([]limits.Window{week, bad}, 101, 105) != 0 {
			t.Fatal(bad)
		}
	}
	user, model := int64(19), int64(20)
	steps := []quotaStep{{Index: &user, Source: "USER_EXPLICIT", Type: "USER_INPUT", Content: quotaContinue, At: "2027-01-01T00:00:01Z"}, {Index: &model, Source: "MODEL", Type: "PLANNER_RESPONSE", Status: "DONE", At: "2027-01-01T00:00:02Z"}}
	if !quotaStarted(steps, 18, 1798761600) || quotaStarted(steps[:1], 18, 0) || quotaStarted(steps, 19, 0) || quotaStarted(steps, 18, 1798761610) {
		t.Fatal("receipt boundary")
	}
	if _, ok := quotaBoundary(steps[:1]); ok {
		t.Fatal("continuation cannot rearm")
	}
	if boundary, ok := quotaBoundary(steps); !ok || boundary != 20 {
		t.Fatal("progress")
	}
	steps[0].Content = "new instruction"
	if quotaStarted(steps, 18, 0) {
		t.Fatal("unrelated input")
	}
}

func TestAgyQuotaScopeAndEpisode(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	const problem = "generating and executing: transport error (ResourceExhausted, HTTP 429): Individual quota reached."
	p := radar.Pane{PaneID: "%2", Agent: "Antigravity", Status: "idle", Errored: true, ErrorText: problem}
	if !quotaIdle(p) {
		t.Fatal("idle")
	}
	for _, mut := range []func(*radar.Pane){func(p *radar.Pane) { p.Bg = true }, func(p *radar.Pane) { p.Activity = true }, func(p *radar.Pane) { p.Status = "waiting" }, func(p *radar.Pane) { p.QueuedPrompts = []string{"next"} }, func(p *radar.Pane) { p.ErrorText = "HTTP 429" }} {
		bad := p
		mut(&bad)
		if quotaIdle(bad) {
			t.Fatal(bad)
		}
	}
	f := events.Record{Pane: p.PaneID, Agent: "Antigravity", AgentSession: "sid", Ts: 10, Event: "StopFailure", Seq: 17, Summary: problem}
	if _, ok := quotaFailure([]events.Record{f}, p.PaneID, "sid", 17); !ok {
		t.Fatal("failure")
	}
	for _, e := range []string{"UserPromptSubmit", "Stop", "Interrupt", "Resumed", "SessionEnd", events.AuditEventSend} {
		if _, ok := quotaFailure([]events.Record{f, {Seq: 18, Pane: p.PaneID, Event: e}}, p.PaneID, "sid", 17); ok {
			t.Fatal(e)
		}
	}
	db := hqworkspace.Empty()
	m := hqworkspace.Matter{ID: "job", State: "open", Participants: []hqworkspace.Association{{Role: "execution", From: 5, Conversation: hqworkspace.Conversation{Agent: "agy", SessionID: "sid"}}}}
	db.Matters["job"] = m
	if quotaScope(db, "sid", 10) == "" || quotaScope(db, "other", 10) != "" {
		t.Fatal("scope")
	}
	m.Responsibility = &hqworkspace.Responsibility{Hold: &hqworkspace.GoalHold{Kind: "paused"}}
	db.Matters["job"] = m
	if quotaScope(db, "sid", 10) != "" {
		t.Fatal("pause")
	}
	n := 0
	for range 3 {
		quotaNotice(f, func(string, string) { n++ })
	}
	if n != 1 {
		t.Fatalf("notices %d", n)
	}
	path := quotaPath("sid", 17, "claimed")
	if quotaClaim(path) != nil || !os.IsExist(quotaClaim(path)) {
		t.Fatal("claim must survive repeated execution")
	}
}

func TestAgyQuotaActionBoundaries(t *testing.T) {
	for _, tc := range []struct{ stop, want string }{
		{"focus", "g"}, {"lease", "g"}, {"claim", "gc"}, {"identity", "gcg"}, {"escape", "gcge"}, {"draft", "gcgeb"}, {"queued", "gcgebd"}, {"uncertain", "gcgebds"}, {"", "gcgebds"},
	} {
		var calls string
		a := quotaAction{
			guard: func() string {
				calls += "g"
				if tc.stop == "focus" || tc.stop == "lease" || tc.stop == "identity" && calls == "gcg" {
					return tc.stop
				}
				return ""
			},
			claim: func() error {
				calls += "c"
				if tc.stop == "claim" {
					return os.ErrExist
				}
				return nil
			},
			escape: func() error {
				calls += "e"
				if tc.stop == "escape" {
					return os.ErrPermission
				}
				return nil
			},
			empty: func() bool { calls += "b"; return tc.stop != "draft" },
			deliver: func() dispatch.Result {
				calls += "d"
				if tc.stop == "queued" {
					return dispatch.Result{State: dispatch.StateQueued}
				}
				return dispatch.Result{State: dispatch.StateLanded, Delivered: true}
			},
			started: func() bool { calls += "s"; return tc.stop != "uncertain" },
		}
		if got := a.run(); calls != tc.want || (got == "started") != (tc.stop == "") {
			t.Fatalf("%s %s %s", tc.stop, calls, got)
		}
	}
}

// AGYQR-005: this is the actual dispatch verifier, including its retry loop.
func TestAgyQuotaSubmit(t *testing.T) {
	rule := strings.Repeat("─", 160)
	screen := func(draft string) string {
		hint := "? for shortcuts"
		if draft != "" {
			hint = ""
		}
		return "Add AI credits: example.invalid\nError ID: fixture\n\n" + rule + "\n\x1b[38;5;102m>\x1b[0m " + draft + "\n" + rule + "\n" + hint + "       auto · Gemini Carbon · high\n\n"
	}
	for _, edit := range []string{"x" + quotaContinue, quotaContinue + " ", quotaContinue + "\nmore", quotaContinue + "\n> " + quotaContinue} {
		if quotaComposer(screen(edit), "Gemini Carbon", true) {
			t.Fatal("edited draft accepted")
		}
	}
	for _, mode := range []string{"success", "uncertain", "user", "edited", "existing", "copy-mode"} {
		draft := ""
		if mode == "existing" {
			draft = quotaContinue
		}
		var now int64 = 100
		var pastes, enters int
		capture := func() string { return screen(draft) }
		io := dispatch.IO{
			Now: func() int64 { return now }, Sleep: func() { now++ },
			InMode: func() bool { return mode == "copy-mode" }, Capture: func() string { return ansi.Strip(capture()) }, CaptureColor: capture,
			Paste: func(s string) error { pastes++; draft = s; return nil },
			Enter: func() error { enters++; return nil },
			Events: func(int64) []dispatch.Ev {
				if enters == 1 && mode == "success" {
					return []dispatch.Ev{{Kind: dispatch.EvSubmit, Seq: 42, Ts: now, Head: dispatch.NormalizeNeedle(quotaContinue), DispatchHash: dispatch.PayloadHash("%4", quotaContinue)}}
				}
				return nil
			},
		}
		r := guardedQuotaDelivery(io, dispatch.Opts{Pane: "%4", HasComposer: true, HookEquipped: true, DeliverTimeout: 8}, "Gemini Carbon", func() string {
			if pastes > 0 && mode == "user" {
				return "user-input"
			}
			return ""
		}, func() string {
			if pastes > 0 && mode == "edited" {
				return screen(draft + " extra")
			}
			return capture()
		})
		if pastes > 1 || enters > 1 || r.Delivered != (mode == "success") {
			t.Fatalf("%s pastes=%d enters=%d result=%+v", mode, pastes, enters, r)
		}
		switch mode {
		case "success", "uncertain":
			if pastes != 1 || enters != 1 || mode == "uncertain" && r.Submission != dispatch.SubmissionUnknown {
				t.Fatal(mode, r)
			}
		case "user", "edited":
			if pastes != 1 || enters != 0 || r.Submission != dispatch.SubmissionNotSubmitted {
				t.Fatal(mode, r)
			}
		default:
			if pastes != 0 || enters != 0 {
				t.Fatal(mode, r)
			}
		}
	}
}

func TestAgyQuotaLateWork(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	user, model := int64(19), int64(20)
	const start = 1798761600
	steps := []quotaStep{{Index: &user, Source: "USER_EXPLICIT", Type: "USER_INPUT", Content: quotaContinue, At: "2027-01-01T00:00:01Z"}, {Index: &model, Source: "MODEL", Type: "PLANNER_RESPONSE", Status: "DONE", At: "2027-01-01T00:00:20Z"}}
	for i, mode := range []string{"slow", "expired", "replacement", "unfollowed", "superseded"} {
		r := quotaReceipt{Plan: quotaPlan{Pane: "%7", SID: "example", Step: 18, Failure: int64(i + 1), Scope: "open"}, Submitted: start}
		if err := r.save(); err != nil {
			t.Fatal(err)
		}
		n, reads := 0, 0
		settle := func(got quotaReceipt, started bool) {
			n++
			if got != r || started != (mode == "slow") {
				t.Fatalf("%s: %+v started=%v", mode, got, started)
			}
		}
		read := func(p quotaPlan) ([]quotaStep, bool) {
			reads++
			if reads == 1 {
				return steps[:1], true
			}
			if mode == "superseded" {
				return steps[1:], true
			}
			return steps, mode != "replacement" && mode != "unfollowed"
		}
		quotaReceiptSweep(start+10, read, settle)
		if n != 0 {
			t.Fatal("receipt only")
		}
		if mode != "expired" {
			quotaReceiptSweep(start+30, read, settle)
		}
		quotaReceiptSweep(start+300, read, settle)
		quotaReceiptSweep(start+320, read, settle)
		if n != 1 || reads > 2 {
			t.Fatal(mode, n, reads)
		}
	}
}
