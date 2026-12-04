package state

import (
	"testing"
	"time"

	"pgregory.net/rapid"
)

type paneModel struct {
	active     bool
	waiting    bool
	bgCount    int
	bgLabel    string
	bgItems    []BackgroundItem
	turnErr    string
	usageWarn  string
	completion *Completion
}

type paneStateMachine struct {
	panes []string
	model map[string]*paneModel
}

func (sm *paneStateMachine) init(rt *rapid.T) {
	sm.panes = []string{"%1", "%2", "%3"}
	sm.model = make(map[string]*paneModel, len(sm.panes))
	for _, p := range sm.panes {
		sm.model[p] = &paneModel{}
	}
}

func (sm *paneStateMachine) pickPane(rt *rapid.T) string {
	return rapid.SampledFrom(sm.panes).Draw(rt, "pane")
}

func (sm *paneStateMachine) MarkActive(rt *rapid.T) {
	p := sm.pickPane(rt)
	if err := Touch(ActivePath(p)); err != nil {
		rt.Fatalf("Touch active: %v", err)
	}
	sm.model[p].active = true
}

func (sm *paneStateMachine) ClearActive(rt *rapid.T) {
	p := sm.pickPane(rt)
	Remove(ActivePath(p))
	sm.model[p].active = false
}

func (sm *paneStateMachine) MarkWaiting(rt *rapid.T) {
	p := sm.pickPane(rt)
	if err := Touch(WaitingPath(p)); err != nil {
		rt.Fatalf("Touch waiting: %v", err)
	}
	sm.model[p].waiting = true
}

func (sm *paneStateMachine) ClearWaiting(rt *rapid.T) {
	p := sm.pickPane(rt)
	Remove(WaitingPath(p))
	sm.model[p].waiting = false
}

func (sm *paneStateMachine) WriteBg(rt *rapid.T) {
	p := sm.pickPane(rt)
	nItems := rapid.IntRange(0, 3).Draw(rt, "nItems")
	label := rapid.SampledFrom([]string{"running tests", "2 subagents", "background build"}).Draw(rt, "label")
	count := rapid.IntRange(1, 5).Draw(rt, "count")
	var items []BackgroundItem
	for i := 0; i < nItems; i++ {
		items = append(items, BackgroundItem{
			Kind:   rapid.SampledFrom([]string{"subagent", "task"}).Draw(rt, "kind"),
			Label:  rapid.SampledFrom([]string{"Codebase Auditor", "Web Tests", "Go Race"}).Draw(rt, "itemLabel"),
			Detail: rapid.SampledFrom([]string{"Reading file", "Running"}).Draw(rt, "itemDetail"),
		})
	}
	if len(items) > 0 {
		if err := WriteBackgroundItems(p, count, label, items); err != nil {
			rt.Fatalf("WriteBackgroundItems: %v", err)
		}
		if count < len(items) {
			count = len(items)
		}
	} else {
		if err := WriteBackground(p, count, label); err != nil {
			rt.Fatalf("WriteBackground: %v", err)
		}
	}
	m := sm.model[p]
	m.bgCount = count
	m.bgLabel = label
	m.bgItems = items
}

func (sm *paneStateMachine) ClearBg(rt *rapid.T) {
	p := sm.pickPane(rt)
	ClearBackground(p)
	m := sm.model[p]
	m.bgCount = 0
	m.bgLabel = ""
	m.bgItems = nil
}

func (sm *paneStateMachine) RecordAgentCompletion(rt *rapid.T) {
	p := sm.pickPane(rt)
	agent := rapid.SampledFrom([]string{"Claude Code", "Codex", "Antigravity"}).Draw(rt, "agent")
	sid := rapid.SampledFrom([]string{"sid-a", "sid-b", "sid-c"}).Draw(rt, "sid")
	tid := rapid.SampledFrom([]string{"turn-1", "turn-2"}).Draw(rt, "tid")
	at := time.Unix(1_700_000_000+rapid.Int64Range(1, 1000).Draw(rt, "dt"), 0).UTC()
	if err := RecordCompletion(p, agent, sid, tid, at); err != nil {
		rt.Fatalf("RecordCompletion: %v", err)
	}
	sm.model[p].completion = &Completion{Agent: agent, SessionID: sid, TurnID: tid, At: at.Unix()}
}

func (sm *paneStateMachine) WriteTransientMarkers(rt *rapid.T) {
	p := sm.pickPane(rt)
	errTxt := rapid.SampledFrom([]string{"rate limit", "api 503", ""}).Draw(rt, "errTxt")
	warnTxt := rapid.SampledFrom([]string{"resets 11pm", ""}).Draw(rt, "warnTxt")
	if errTxt != "" {
		if err := WriteMarker(TurnErrorPath(p), errTxt); err != nil {
			rt.Fatalf("WriteMarker turn-error: %v", err)
		}
	} else {
		Remove(TurnErrorPath(p))
	}
	if warnTxt != "" {
		if err := WriteMarker(UsageWarnPath(p), warnTxt); err != nil {
			rt.Fatalf("WriteMarker usagewarn: %v", err)
		}
	} else {
		Remove(UsageWarnPath(p))
	}
	sm.model[p].turnErr = errTxt
	sm.model[p].usageWarn = warnTxt
}

// ReapDeadPanes models closing a subset of panes (cross-agent / dead-pane cleanup).
// Per state.ReapDeadPaneState's fail-safe contract, an empty live set must refuse to
// reap anything (protecting against a transient tmux list-panes failure); a non-empty
// live set must remove all markers for non-live panes while leaving live panes untouched.
func (sm *paneStateMachine) ReapDeadPanes(rt *rapid.T) {
	live := map[string]bool{}
	for _, p := range sm.panes {
		if rapid.Bool().Draw(rt, "live_"+p) {
			live[p] = true
		}
	}
	removed := ReapDeadPaneState(live)
	if len(live) == 0 {
		if removed != 0 {
			rt.Fatalf("ReapDeadPaneState(empty) removed %d files, want 0", removed)
		}
		return
	}
	for _, p := range sm.panes {
		if !live[p] {
			sm.model[p] = &paneModel{}
		}
	}
}

func (sm *paneStateMachine) Check(rt *rapid.T) {
	waitSet := WaitingSet()
	for _, p := range sm.panes {
		want := sm.model[p]
		if got := Exists(ActivePath(p)); got != want.active {
			rt.Fatalf("pane %s active=%v want=%v", p, got, want.active)
		}
		if got := Exists(WaitingPath(p)); got != want.waiting {
			rt.Fatalf("pane %s waiting=%v want=%v", p, got, want.waiting)
		}
		if got := waitSet[p]; got != want.waiting {
			rt.Fatalf("pane %s WaitingSet=%v want=%v", p, got, want.waiting)
		}
		gotCount, gotLabel, gotItems := ReadBackgroundDetail(p)
		if gotCount != want.bgCount || gotLabel != want.bgLabel || len(gotItems) != len(want.bgItems) {
			rt.Fatalf("pane %s bg=(%d,%q,%d items) want=(%d,%q,%d items)",
				p, gotCount, gotLabel, len(gotItems), want.bgCount, want.bgLabel, len(want.bgItems))
		}
		if got := ReadMarker(TurnErrorPath(p)); got != want.turnErr {
			rt.Fatalf("pane %s turnErr=%q want=%q", p, got, want.turnErr)
		}
		if got := ReadMarker(UsageWarnPath(p)); got != want.usageWarn {
			rt.Fatalf("pane %s usageWarn=%q want=%q", p, got, want.usageWarn)
		}
		comp, ok := ReadCompletion(p)
		if want.completion == nil {
			if ok {
				rt.Fatalf("pane %s unexpected completion %+v", p, comp)
			}
		} else {
			if !ok || comp.Agent != want.completion.Agent || comp.SessionID != want.completion.SessionID || comp.TurnID != want.completion.TurnID {
				rt.Fatalf("pane %s completion=(%v,%+v) want=%+v", p, ok, comp, *want.completion)
			}
		}
	}
}

// TestPBT006_PaneLifecycleAndBgStateMachine runs a model-based rapid.StateMachine
// across multi-pane active/waiting/bg/completion/reap transitions (Wave 1 PBT-006).
func TestPBT006_PaneLifecycleAndBgStateMachine(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		t.Setenv("HOME", t.TempDir())
		sm := &paneStateMachine{}
		sm.init(rt)
		rt.Repeat(rapid.StateMachineActions(sm))
	})
}
