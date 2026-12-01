package app

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/chenchaoyi/gtmux/internal/hqworkspace"
)

func TestWorkspaceDetailAndHTTPReadExposeBriefingAndDecisionStatus(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("PATH", t.TempDir())

	s := workspaceStore()
	oldAt := time.Now().Unix() - 5*86400
	if _, err := s.Register("hitl-wire-goal", "Track migration", "Waiting on verification before final merge.", "open", hqworkspace.Origin{Kind: "board", Ref: "notes/board.md#mig"}, oldAt); err != nil {
		t.Fatal(err)
	}
	d, err := s.Read()
	if err != nil {
		t.Fatal(err)
	}
	q := hqworkspace.UserInput{
		ID:      "dec-old-1",
		Kind:    "decision",
		Prompt:  "Run extra CI?",
		Why:     "Need trace logs",
		Impact:  "Creates a draft branch",
		Choices: []string{"Allow once", "Keep local"},
	}
	if err := s.RequestInput("hitl-wire-goal", q, d.Matters["hitl-wire-goal"].Revision, oldAt+60); err != nil {
		t.Fatal(err)
	}
	d, _ = s.Read()
	if err := s.ClearInput("hitl-wire-goal", "dec-old-1", "hq-clear-old-1", "Withdrawn: local logs were sufficient.", d.Matters["hitl-wire-goal"].Revision, oldAt+120); err != nil {
		t.Fatal(err)
	}
	before, err := s.Read()
	if err != nil {
		t.Fatal(err)
	}

	raw, err := workspaceHTTPRead("hitl-wire-goal", 0)
	if err != nil {
		t.Fatal(err)
	}
	var detail workspaceDetailReport
	if err := json.Unmarshal(raw, &detail); err != nil {
		t.Fatal(err)
	}
	if detail.Schema != hqworkspace.WireSchema {
		t.Fatalf("schema = %d, want %d", detail.Schema, hqworkspace.WireSchema)
	}
	if detail.Projection == nil || detail.Projection.Briefing == nil {
		t.Fatalf("missing projection.briefing in detail: %s", string(raw))
	}
	b := detail.Projection.Briefing
	if b.Health != "stale" || !b.Stale || !b.HumanActionNeeded || !b.LiveSessionsKnown || b.ActiveSessionCount != 0 {
		t.Fatalf("unexpected wire briefing: %+v", b)
	}
	if b.Summary != "Withdrawn: local logs were sufficient." {
		t.Fatalf("unexpected briefing summary: %q", b.Summary)
	}

	foundWithdrawn := false
	for _, msg := range detail.Messages {
		if msg.ID == "dec-old-1" {
			foundWithdrawn = true
			if msg.DecisionStatus != "withdrawn" || msg.ResolvedBy != "hq-clear-old-1" || msg.ResolvedAt != oldAt+120 {
				t.Fatalf("unexpected decision metadata on wire: %+v", msg)
			}
		}
	}
	if !foundWithdrawn {
		t.Fatal("missing dec-old-1 message in detail")
	}

	after, err := s.Read()
	if err != nil || after.Revision != before.Revision || len(after.Messages) != len(before.Messages) {
		t.Fatal("detail read mutated workspace")
	}
}
