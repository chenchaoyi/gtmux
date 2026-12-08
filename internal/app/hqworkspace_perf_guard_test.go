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

// TestPerfGuardCompactThenRescanRelayZeroReingest verifies WST-002:
// archiving settled historical relay-report, relay-ask, relay-inbox, and
// relay-fetched observations and then rescanning the same relay files on disk
// must trigger 0 re-ingested pending reconciliations and 0 snapshot rewrites,
// while brand-new relays arriving afterwards still ingest normally.
func TestPerfGuardCompactThenRescanRelayZeroReingest(t *testing.T) {
	home := t.TempDir()
	s := hqworkspace.New(home)
	oldTs := int64(1794000000)
	now := oldTs + 20*86400

	if err := s.ActivateObservations(1, oldTs); err != nil {
		t.Fatal(err)
	}

	oldRead, oldSeq, oldRelay, oldObs := workspaceReadEvents, workspaceEventSequence, workspaceRelayRecords, workspaceObserveEvent
	t.Cleanup(func() {
		workspaceReadEvents, workspaceEventSequence, workspaceRelayRecords, workspaceObserveEvent = oldRead, oldSeq, oldRelay, oldObs
	})
	workspaceReadEvents = func(int64) ([]events.Record, bool) { return nil, false }
	workspaceEventSequence = func() int64 { return 1 }
	workspaceObserveEvent = func(string, string, string, string, int64, ...string) bool { return true }

	relays := []relay.Request{
		{
			ID:        "old-report-1",
			Kind:      "report",
			For:       "hq",
			Agent:     "codex",
			HomeID:    "h1",
			ThreadID:  "t1",
			Body:      "historical completed report",
			CreatedAt: oldTs + 10,
		},
		{
			ID:           "old-ask-1",
			Kind:         "ask",
			For:          "hq",
			Agent:        "codex",
			HomeID:       "h1",
			ThreadID:     "t1",
			Body:         "historical ask",
			CreatedAt:    oldTs + 20,
			ReplyAt:      oldTs + 30,
			FetchedAt:    oldTs + 40,
			State:        "replied",
			ReplyChannel: "inbox",
		},
	}
	workspaceRelayRecords = func() []relay.Request { return relays }

	// Initialize relay-start cursor at oldTs, then ingest historical relays.
	if err := ingestWorkspaceObservations(s, oldTs); err != nil {
		t.Fatalf("init relay-start: %v", err)
	}
	if err := ingestWorkspaceObservations(s, oldTs+50); err != nil {
		t.Fatalf("ingest historical relays: %v", err)
	}

	// Claim & assess all historical relay observations so they are settled.
	d, err := s.Read()
	if err != nil {
		t.Fatal(err)
	}
	for idx, q := range hqworkspace.ReconciliationQueue(d, oldTs+60) {
		claimed, err := s.ClaimObservation(q.Observation.ID, "hq-test", oldTs+60)
		if err != nil {
			t.Fatalf("claim %s: %v", q.Observation.ID, err)
		}
		if _, err := s.Assess(hqworkspace.Assessment{
			ID:            "ass-hist-" + string(rune('a'+idx)),
			ObservationID: q.Observation.ID,
			Owner:         claimed.Owner,
			Generation:    claimed.Generation,
			Decision:      "noted",
			Reason:        "historical settled",
		}, oldTs+61, false); err != nil {
			t.Fatalf("assess %s: %v", q.Observation.ID, err)
		}
	}

	// Compact after 20 days: archives all settled historical relay reconciliations & assessments.
	rep, err := s.Compact(now, hqworkspace.DefaultCompactionPolicy())
	if err != nil {
		t.Fatalf("Compact: %v", err)
	}
	if !rep.Compacted || rep.ArchivedReconciliations < 3 {
		t.Fatalf("expected historical relay reconciliations to be archived, got %+v", rep)
	}

	// Rescan the exact same historical relay files on disk: 0 writes, 0 pending!
	_, writesBefore := hqworkspace.PerfCounters()
	if err := ingestWorkspaceObservations(s, now+30); err != nil {
		t.Fatalf("rescan after compact: %v", err)
	}
	_, writesAfter := hqworkspace.PerfCounters()
	if got := writesAfter - writesBefore; got != 0 {
		t.Fatalf("expected 0 records.json writes when rescanning archived relays, got %d", got)
	}
	afterRescan, err := s.Read()
	if err != nil {
		t.Fatal(err)
	}
	if pending := hqworkspace.ReconciliationQueue(afterRescan, now+30); len(pending) != 0 {
		t.Fatalf("expected 0 pending reconciliations after rescanning archived relays, got %d: %+v", len(pending), pending)
	}

	// A brand-new relay arriving after compaction must still ingest as pending.
	relays = append(relays, relay.Request{
		ID:        "fresh-report-2",
		Kind:      "report",
		For:       "hq",
		Agent:     "codex",
		HomeID:    "h1",
		ThreadID:  "t1",
		Body:      "brand new report after compact",
		CreatedAt: now + 60,
	})
	if err := ingestWorkspaceObservations(s, now+65); err != nil {
		t.Fatalf("ingest brand-new relay: %v", err)
	}
	afterNew, err := s.Read()
	if err != nil {
		t.Fatal(err)
	}
	if q, ok := afterNew.Reconciliations["relay-fresh-report-2"]; !ok || q.State != "pending" {
		t.Fatalf("expected fresh-report-2 to ingest as pending, got ok=%v q=%+v", ok, q)
	}
}
