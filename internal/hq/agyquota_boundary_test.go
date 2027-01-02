package hq

import (
	"os"
	"strings"
	"testing"

	"github.com/chenchaoyi/gtmux/internal/ansi"
	"github.com/chenchaoyi/gtmux/internal/dispatch"
	"github.com/chenchaoyi/gtmux/internal/hqworkspace"
)

func TestAgyQuotaJournal(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	rule := strings.Repeat("─", 160)
	for i, tc := range []struct{ mode, want, stage string }{
		{"no-journal", "", ""},
		{"hold", "P", quotaPasted},
		{"enter-journal-failed", "P", quotaPasted},
		{"lost", "PE", quotaSubmitUnknown},
		{"crash", "PE", quotaSubmitUnknown},
	} {
		const start = 1798761600
		now := int64(start)
		r := quotaReceipt{Plan: quotaPlan{SID: "sid", Pane: "%7", Step: 18, Failure: int64(i + 1), Scope: "open"}, Submitted: start}
		var draft, calls, disk string
		capture := func() string {
			return rule + "\n> " + draft + "\n" + rule + "\n? for shortcuts  auto · Gemini Neon · high"
		}
		io := dispatch.IO{Now: func() int64 { return now }, Sleep: func() { now++ }, Capture: capture, CaptureColor: capture,
			Paste: func(s string) error {
				if disk != quotaPasteUnknown {
					t.Fatal("paste without journal")
				}
				calls += "P"
				draft = s
				return nil
			},
			Enter: func() error {
				if disk != quotaSubmitUnknown {
					t.Fatal("Enter without journal")
				}
				calls += "E"
				return nil
			},
		}
		io.Capture = func() string { return ansi.Strip(capture()) }
		io = r.track(io, func(bool) bool { return true }, func(next quotaReceipt) error {
			if tc.mode == "no-journal" || tc.mode == "enter-journal-failed" && next.Stage == quotaSubmitUnknown {
				return os.ErrPermission
			}
			disk = next.Stage
			return next.save()
		})
		res := guardedQuotaDelivery(io, dispatch.Opts{Pane: "%7", HasComposer: true, HookEquipped: true, DeliverTimeout: 8}, "Gemini Neon", func() string {
			if tc.mode == "hold" && draft != "" {
				return "hold"
			}
			return ""
		}, capture)
		if res.Delivered || calls != tc.want || r.Stage != tc.stage {
			t.Fatalf("%s calls=%s stage=%s result=%+v", tc.mode, calls, r.Stage, res)
		}
		if r.Stage == "" {
			continue
		}
		var alerts []string
		notify := func(v quotaReceipt) { alerts = append(alerts, v.Stage) }
		var steps []quotaStep
		read := func(quotaPlan) ([]quotaStep, bool) { return steps, true }
		settled := 0
		settle := func(v quotaReceipt, started bool) {
			settled++
			if started != (tc.mode != "crash") {
				t.Fatal(tc.mode)
			}
		}
		if tc.mode != "crash" {
			r.finish("held", read, notify)
		}
		sweepQuotaStages(start+20, read, settle, notify)
		if tc.mode == "crash" && len(alerts) != 0 {
			t.Fatal("raced writer")
		}
		sweepQuotaStages(start+65, read, settle, notify)
		if len(alerts) != 1 || alerts[0] != tc.stage {
			t.Fatal(tc.mode, alerts)
		}
		if tc.mode != "crash" {
			user, model := int64(19), int64(20)
			steps = []quotaStep{{Index: &user, Type: "USER_INPUT", Source: "USER_EXPLICIT", At: "2027-01-01T00:01:10Z", Content: quotaContinue}}
			sweepQuotaStages(start+75, read, settle, notify)
			sweepQuotaStages(start+80, read, settle, notify)
			if len(alerts) != 2 || alerts[1] != quotaReceived || settled != 0 {
				t.Fatal(tc.mode, alerts, settled)
			}
			steps = append(steps, quotaStep{Index: &model, Type: "PLANNER_RESPONSE", Source: "MODEL", Status: "DONE", At: "2027-01-01T00:01:25Z"})
			sweepQuotaStages(start+90, read, settle, notify)
		}
		sweepQuotaStages(start+300, read, settle, notify)
		if settled != 1 || calls != tc.want {
			t.Fatal(tc.mode, calls, settled)
		}
	}
}

func TestAgyQuotaHandoff(t *testing.T) {
	old := hqworkspace.Conversation{Agent: "agy", SessionID: "old"}
	next := hqworkspace.Conversation{Agent: "agy", SessionID: "replacement"}
	for _, mode := range []string{"reference", "execution", "retired", "retargeted", "dispatch"} {
		db := hqworkspace.Empty()
		m := hqworkspace.Matter{ID: "job", State: "open", Participants: []hqworkspace.Association{{ID: "first", Role: "execution", From: 5, Conversation: old}}}
		a := hqworkspace.Association{ID: "second", Role: "execution", From: 12, Conversation: next}
		switch mode {
		case "retargeted":
			m.Responsibility = &hqworkspace.Responsibility{Intent: &hqworkspace.ActionIntent{Target: next}}
		case "dispatch":
			db.Messages["next"] = hqworkspace.Message{MatterID: m.ID, Speaker: "hq", Kind: "instruction", Target: next, At: 12}
		default:
			if mode == "reference" {
				a.Role = "reference"
			}
			if mode == "retired" {
				a.Until = 13
				a.RemovedAt = 14
			}
			m.Participants = append(m.Participants, a)
		}
		db.Matters[m.ID] = m
		if allowed := quotaScope(db, old.SessionID, 10) != ""; allowed != (mode == "reference") {
			t.Fatal(mode, allowed)
		}
	}
}
