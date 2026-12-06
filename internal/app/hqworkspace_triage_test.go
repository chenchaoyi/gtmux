package app

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/chenchaoyi/gtmux/internal/conversation"
	"github.com/chenchaoyi/gtmux/internal/events"
	"github.com/chenchaoyi/gtmux/internal/hqworkspace"
	"github.com/chenchaoyi/gtmux/internal/resume"
	"github.com/chenchaoyi/gtmux/internal/sessionpolicy"
	"github.com/chenchaoyi/gtmux/internal/state"
	"github.com/chenchaoyi/gtmux/internal/tmux"
)

func TestWorkspaceTriageIngestion(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("CODEX_HOME", filepath.Join(state.Home(), ".codex"))
	oldBin := tmux.Bin
	tmux.Bin = ""
	t.Cleanup(func() { tmux.Bin = oldBin })
	source := &phase1CursorSource{}
	s, _, linked := phase1CursorStore(t, source, true)
	now := time.Now().Unix()
	for _, id := range []string{"one", "two"} {
		if _, err := s.Create(id, id, now); err != nil {
			t.Fatal(err)
		}
		c := hqworkspace.Conversation{Agent: "claude", SessionID: "overlap"}
		if err := s.Associate(id, hqworkspace.Association{ID: id, Conversation: c, Role: "execution", From: now - 10}, 0, now); err != nil {
			t.Fatal(err)
		}
	}
	if err := resume.Save("hq:0.0", resume.Record{Agent: "claude", Cwd: state.HQHome(), SessionID: "old-hq", UpdatedAt: now}); err != nil {
		t.Fatal(err)
	}
	home := conversation.HomeID("codex")
	rollout := filepath.Join(os.Getenv("CODEX_HOME"), "sessions", "2026", "11", "19", "rollout-2026-11-19T00-00-00-followed.jsonl")
	if err := os.MkdirAll(filepath.Dir(rollout), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(rollout, []byte("{\"type\":\"session_meta\",\"payload\":{\"id\":\"followed\",\"originator\":\"codex_desktop\",\"source\":\"vscode\"}}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	follow, err := sessionpolicy.Save("followed", sessionpolicy.Settings{HQ: true})
	if err != nil {
		t.Fatal(err)
	}
	now = follow.FollowSince
	source.rows = []events.Record{
		{Seq: 1, Ts: now, Agent: "Claude Code", AgentSession: "plain", Pane: "%2", Session: "terminal", Event: "UserPromptSubmit", Origin: events.OriginInstruction},
		{Seq: 2, Ts: now, Agent: "Claude Code", AgentSession: "overlap", Pane: "%3", Session: "terminal", Event: "Stop"},
		{Seq: 3, Ts: now, Agent: "Claude Code", AgentSession: "old-hq", Pane: "%8", Session: "hq", Event: "Stop"},
		{Seq: 4, Ts: now, Agent: "Claude Code", Pane: "%5", Session: "missing", Event: "Stop"},
		{Seq: 5, Ts: now, Agent: "Codex", AgentSession: "not-followed", HomeID: home, Event: "Stop"},
		{Seq: 6, Ts: now, Agent: "Codex", AgentSession: "followed", HomeID: "foreign", Event: "Stop"},
		{Seq: 7, Ts: now - 1, Agent: "Codex", AgentSession: "followed", HomeID: home, Event: "Stop"},
		{Seq: 8, Ts: now, Agent: "Codex", AgentSession: "followed", HomeID: home, Event: "Stop"},
		phase1CursorEvent(linked, 9),
		{Seq: 10, Ts: now, Agent: "Claude Code", AgentSession: "sent", Pane: "%9", Session: "terminal", Event: "UserPromptSubmit", Origin: events.OriginInstruction, Actor: "hq"},
	}
	source.latest = 10
	if err := ingestWorkspaceObservations(s, now); err != nil {
		t.Fatal(err)
	}
	first := phase1CursorDatabase(t, s)
	if err := ingestWorkspaceObservations(s, now+1); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(first, phase1CursorDatabase(t, s)) || first.ObservationCursors["events"] != 10 || len(first.Reconciliations) != 4 {
		t.Fatal("source cursor or dedup changed", first)
	}
	for id, kind := range map[string]string{"event-1": "triage-unassigned:UserPromptSubmit", "event-2": "triage-ambiguous:Stop", "event-8": "triage-unassigned:Stop"} {
		o := first.Reconciliations[id].Observation
		if o.Kind != kind || o.MatterID != "" || o.Continuation {
			t.Fatal(o)
		}
	}
	if o := first.Reconciliations["event-9"].Observation; !o.Continuation || o.MatterID != "cursor-goal" {
		t.Fatal("unique participant lost continuation", o)
	}
}

func TestHRR003IngestionRoutesActiveAndIdleSessionsPastCompletedMatters(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	oldBin := tmux.Bin
	tmux.Bin = ""
	t.Cleanup(func() { tmux.Bin = oldBin })
	source := &phase1CursorSource{}
	s, _, _ := phase1CursorStore(t, source, true)

	now := time.Now().Unix()
	activeConv := hqworkspace.Conversation{Agent: "agy", SessionID: "pane-14-session"}
	idleConv := hqworkspace.Conversation{Agent: "claude", SessionID: "pane-idle-session"}

	// Seed completed matters on both sessions, then open one new matter on activeConv.
	for _, tc := range []struct {
		id   string
		conv hqworkspace.Conversation
	}{
		{"old-active-1", activeConv},
		{"old-active-2", activeConv},
		{"old-idle-1", idleConv},
		{"old-idle-2", idleConv},
	} {
		if _, err := s.Create(tc.id, tc.id, now-200); err != nil {
			t.Fatal(err)
		}
		if err := s.Associate(tc.id, hqworkspace.Association{ID: tc.id + "-a", Conversation: tc.conv, Role: "execution", From: now - 200}, 0, now-190); err != nil {
			t.Fatal(err)
		}
		d := phase1CursorDatabase(t, s)
		if err := s.Update(tc.id, "", "completed", "Done", d.Matters[tc.id].Revision, now-100); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.Create("current-active", "Active work", now-50); err != nil {
		t.Fatal(err)
	}
	if err := s.Associate("current-active", hqworkspace.Association{ID: "cur-a", Conversation: activeConv, Role: "execution", From: now - 50}, 0, now-40); err != nil {
		t.Fatal(err)
	}

	source.rows = []events.Record{
		{Seq: 1, Ts: now, Agent: "Antigravity", AgentSession: activeConv.SessionID, Pane: "%14", Session: "dev", Event: "Stop", Summary: "round done"},
		{Seq: 2, Ts: now, Agent: "Claude Code", AgentSession: idleConv.SessionID, Pane: "%9", Session: "dev", Event: "Stop", Summary: "new idle turn"},
	}
	source.latest = 2
	if err := ingestWorkspaceObservations(s, now); err != nil {
		t.Fatal(err)
	}
	d := phase1CursorDatabase(t, s)
	if o := d.Reconciliations["event-1"].Observation; o.Kind != "Stop" || o.MatterID != "current-active" || !o.Continuation {
		t.Fatalf("active session with completed history should route directly to current-active, got %+v", o)
	}
	if o := d.Reconciliations["event-2"].Observation; o.Kind != "triage-unassigned:Stop" || o.MatterID != "" {
		t.Fatalf("idle session with only completed history should route to triage-unassigned, got %+v", o)
	}
}
