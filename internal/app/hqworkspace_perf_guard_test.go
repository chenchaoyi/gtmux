package app

import (
	"testing"

	"github.com/chenchaoyi/gtmux/internal/events"
	"github.com/chenchaoyi/gtmux/internal/hqworkspace"
	"github.com/chenchaoyi/gtmux/internal/relay"
)

// TestPerfGuardEmptyObservationIngestNoRewriteChurn verifies WSP-005:
// routine-only event advances with zero workspace observations defer rewriting
// records.json within the checkpoint window, while any real observation commits
// immediately with its updated cursor.
func TestPerfGuardEmptyObservationIngestNoRewriteChurn(t *testing.T) {
	home := t.TempDir()
	s := hqworkspace.New(home)
	if _, err := s.Create("perf-matter", "Perf matter", 1000); err != nil {
		t.Fatal(err)
	}
	conv := hqworkspace.Conversation{Agent: "claude", HomeID: "h1", SessionID: "s1", Name: "worker"}
	if err := s.Associate("perf-matter", hqworkspace.Association{
		ID: "assoc-1", Conversation: conv, Role: "execution", From: 1000,
	}, 1, 1000); err != nil {
		t.Fatal(err)
	}
	if err := s.ActivateObservations(10, 1000); err != nil {
		t.Fatal(err)
	}
	// Initialize relay-start and attention cursor once before measuring steady-state ticks.
	oldRead, oldSeq, oldRelay, oldObs := workspaceReadEvents, workspaceEventSequence, workspaceRelayRecords, workspaceObserveEvent
	t.Cleanup(func() {
		workspaceReadEvents, workspaceEventSequence, workspaceRelayRecords, workspaceObserveEvent = oldRead, oldSeq, oldRelay, oldObs
	})
	var feed []events.Record
	var latest int64 = 10
	workspaceReadEvents = func(after int64) ([]events.Record, bool) {
		var out []events.Record
		for _, r := range feed {
			if r.Seq > after {
				out = append(out, r)
			}
		}
		return out, false
	}
	workspaceEventSequence = func() int64 { return latest }
	workspaceRelayRecords = func() []relay.Request { return nil }
	workspaceObserveEvent = func(string, string, string, string, int64, ...string) bool { return true }

	if err := ingestWorkspaceObservations(s, 1001); err != nil {
		t.Fatalf("bootstrap ingest: %v", err)
	}
	before, err := s.Read()
	if err != nil {
		t.Fatal(err)
	}
	_, writesBefore := hqworkspace.PerfCounters()

	// Emit 10 routine-only ticks (non-workspace audit events) within the 15-min window.
	for i := range 10 {
		latest++
		feed = append(feed, events.Record{
			Seq:   latest,
			Ts:    1010 + int64(i)*30,
			Event: "gtmux:audit:wake-delivered",
		})
		if err := ingestWorkspaceObservations(s, 1010+int64(i)*30); err != nil {
			t.Fatalf("routine tick %d: %v", i, err)
		}
	}

	_, writesAfterRoutine := hqworkspace.PerfCounters()
	if got := writesAfterRoutine - writesBefore; got != 0 {
		t.Fatalf("expected 0 records.json rewrites across 10 routine-only ticks, got %d", got)
	}
	mid, err := s.Read()
	if err != nil {
		t.Fatal(err)
	}
	if mid.Revision != before.Revision || len(mid.Changes) != len(before.Changes) {
		t.Fatalf("routine ticks unexpectedly mutated records.json: rev %d->%d changes %d->%d",
			before.Revision, mid.Revision, len(before.Changes), len(mid.Changes))
	}

	// Now emit one real Stop observation; it must commit immediately with updated cursor.
	latest++
	realSeq := latest
	feed = append(feed, events.Record{
		Seq:          realSeq,
		Ts:           1400,
		Event:        "Stop",
		Agent:        "Claude Code",
		HomeID:       "h1",
		AgentSession: "s1",
		Pane:         "%9",
		Session:      "work",
		Summary:      "finished work",
	})
	if err := ingestWorkspaceObservations(s, 1400); err != nil {
		t.Fatalf("real observation ingest: %v", err)
	}
	after, err := s.Read()
	if err != nil {
		t.Fatal(err)
	}
	if after.ObservationCursors["events"] != realSeq {
		t.Fatalf("expected events cursor=%d after real observation, got %d", realSeq, after.ObservationCursors["events"])
	}
	if _, ok := after.Reconciliations["event-21"]; !ok {
		t.Fatalf("expected real observation event-21 to be queued immediately, got %+v", after.Reconciliations)
	}
}
