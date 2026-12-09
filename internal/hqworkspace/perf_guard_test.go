package hqworkspace

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// TestPerfGuardReadCacheZeroDecodeOnUnchangedFile verifies WSP-001:
// repeated HasPendingMessages checks against an unchanged records.json perform
// zero additional JSON decodes, and writes invalidate the cache immediately.
func TestPerfGuardReadCacheZeroDecodeOnUnchangedFile(t *testing.T) {
	s := New(t.TempDir())
	if _, err := s.Create("steady-matter", "Steady matter", 1000); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Publish("hq-report-1", "steady-matter", "", "progress", "all clear", "", 1001); err != nil {
		t.Fatal(err)
	}

	// Warm the stat-validated cache once.
	pending, err := s.HasPendingMessages()
	if err != nil {
		t.Fatal(err)
	}
	if pending {
		t.Fatal("expected no pending messages before queueing an instruction")
	}

	decodesBefore, _ := PerfCounters()
	for i := range 100 {
		p, err := s.HasPendingMessages()
		if err != nil {
			t.Fatalf("call %d: %v", i, err)
		}
		if p {
			t.Fatalf("call %d: unexpected pending=true on unchanged snapshot", i)
		}
	}
	decodesAfter, _ := PerfCounters()
	if got := decodesAfter - decodesBefore; got != 0 {
		t.Fatalf("expected 0 JSON decodes on 100 unchanged HasPendingMessages calls, got %d", got)
	}

	// Commit a pending user instruction and verify immediate invalidation.
	if _, err := s.Submit("msg-pending-1", "steady-matter", "continue", 1002); err != nil {
		t.Fatal(err)
	}
	pending, err = s.HasPendingMessages()
	if err != nil {
		t.Fatal(err)
	}
	if !pending {
		t.Fatal("expected HasPendingMessages=true immediately after Send")
	}
}

// TestPerfGuardScanGoalsZeroRewriteWhenIdle verifies WSP-002:
// repeated ScanGoals sweeps over steady matters advance runtime/scan-cursor.json
// with zero records.json rewrites and zero goal-scan noise appended to Changes.
func TestPerfGuardScanGoalsZeroRewriteWhenIdle(t *testing.T) {
	s := New(t.TempDir())
	d := Empty()
	for i := range 150 {
		id := fmt.Sprintf("steady-%03d", i)
		d.Matters[id] = Matter{ID: id, Title: id, State: "completed", CreatedAt: 100, UpdatedAt: 100, Revision: 1}
	}
	changed(&d, 100, "seed", "", "", "steady fixture")
	if err := os.MkdirAll(s.dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := s.write(d, os.Rename); err != nil {
		t.Fatal(err)
	}

	before, err := s.Read()
	if err != nil {
		t.Fatal(err)
	}
	_, writesBefore := PerfCounters()

	seenCursors := map[string]bool{}
	for i := range 5 {
		if err := s.ScanGoals(200+int64(i)*30, 64); err != nil {
			t.Fatalf("ScanGoals sweep %d: %v", i, err)
		}
		cur, ok := readScanCursor(s.dir)
		if !ok {
			t.Fatalf("sweep %d: expected runtime/scan-cursor.json to exist", i)
		}
		seenCursors[cur] = true
	}

	_, writesAfter := PerfCounters()
	if got := writesAfter - writesBefore; got != 0 {
		t.Fatalf("expected 0 records.json rewrites during 5 idle ScanGoals sweeps, got %d", got)
	}
	after, err := s.Read()
	if err != nil {
		t.Fatal(err)
	}
	if after.Revision != before.Revision || len(after.Changes) != len(before.Changes) {
		t.Fatalf("idle ScanGoals mutated snapshot: rev %d->%d changes %d->%d",
			before.Revision, after.Revision, len(before.Changes), len(after.Changes))
	}
	// 150 matters with limit=64 visits 3 distinct cursor positions (steady-063, steady-127, "").
	if len(seenCursors) < 3 {
		t.Fatalf("expected runtime scan cursor to paginate and wrap across 3 positions, got %v", seenCursors)
	}
}

// TestPerfGuardCompactionBoundsSnapshotAndPreservesArchives verifies WSP-003:
// Compact durably archives aged changes and settled reconciliations/assessments
// into UTC YYYY-MM JSONL shards + manifest.json before pruning records.json,
// preserves all active state, shrinks snapshot size, and is idempotent.
func TestPerfGuardCompactionBoundsSnapshotAndPreservesArchives(t *testing.T) {
	s := New(t.TempDir())
	d := Empty()
	now := int64(1796688000) // 2026-12-08 UTC
	octTs := now - 45*86400
	novTs := now - 15*86400
	recentTs := now - 3600

	// Active open matter whose goal-followup must never be archived even if old.
	activeMatter := Matter{ID: "active-goal", Title: "Active Goal", State: "open", CreatedAt: octTs, UpdatedAt: octTs, Revision: 1}
	d.Matters[activeMatter.ID] = activeMatter
	activeGoalID := goalKey(activeMatter)
	d.Reconciliations[activeGoalID] = Reconciliation{
		Observation: Observation{ID: activeGoalID, Kind: "goal-followup", MatterID: activeMatter.ID, OccurredAt: octTs},
		State:       "assessed",
		ReceivedAt:  octTs,
		ReceiptID:   "ass-active-goal",
	}
	d.Assessments["ass-active-goal"] = AssessmentReceipt{
		Assessment: Assessment{ID: "ass-active-goal", ObservationID: activeGoalID, Decision: "noted", Reason: "active"},
		At:         octTs,
		QueueState: "assessed",
	}

	// Non-terminal reconciliations (pending / leased / deferred) must stay hot even if old.
	for _, st := range []string{"pending", "leased", "deferred"} {
		id := "hot-" + st
		d.Reconciliations[id] = Reconciliation{
			Observation: Observation{ID: id, Kind: "Stop", OccurredAt: octTs},
			State:       st,
			ReceivedAt:  octTs,
			NextCheck:   now + 600,
		}
	}

	// Seed 1200 aged settled reconciliations + assessments across two months.
	for i := range 1200 {
		ts := octTs + int64(i)
		if i >= 600 {
			ts = novTs + int64(i)
		}
		rid := fmt.Sprintf("old-rec-%04d", i)
		aid := fmt.Sprintf("old-ass-%04d", i)
		d.Reconciliations[rid] = Reconciliation{
			Observation: Observation{ID: rid, Kind: "Stop", Body: "completed worker summary payload", OccurredAt: ts},
			State:       "assessed",
			ReceivedAt:  ts,
			ReceiptID:   aid,
		}
		d.Assessments[aid] = AssessmentReceipt{
			Assessment: Assessment{ID: aid, ObservationID: rid, Decision: "no-followup", Reason: "archived in test"},
			At:         ts,
			QueueState: "assessed",
		}
	}

	// Seed 4000 changes (3500 aged across two months + 500 recent).
	for i := range 4000 {
		ts := octTs + int64(i)
		if i >= 2000 && i < 3500 {
			ts = novTs + int64(i)
		} else if i >= 3500 {
			ts = recentTs + int64(i-3500)
		}
		changed(&d, ts, "continuation-reminder", "", fmt.Sprintf("t-%04d", i), "history entry")
	}

	if err := os.MkdirAll(s.dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := s.write(d, os.Rename); err != nil {
		t.Fatal(err)
	}

	rep, err := s.Compact(now, DefaultCompactionPolicy())
	if err != nil {
		t.Fatalf("Compact: %v", err)
	}
	if !rep.Compacted {
		t.Fatal("expected Compact to archive cold records")
	}
	if rep.ArchivedChanges != 3500 || rep.ArchivedReconciliations != 1200 || rep.ArchivedAssessments != 1200 {
		t.Fatalf("unexpected archived counts: %+v", rep)
	}
	if rep.AfterBytes >= rep.BeforeBytes/3 {
		t.Fatalf("expected records.json to shrink substantially: before=%d after=%d", rep.BeforeBytes, rep.AfterBytes)
	}

	// Verify active and non-terminal records survived intact in records.json.
	after, err := s.Read()
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := after.Reconciliations[activeGoalID]; !ok {
		t.Fatal("active matter goal-followup was wrongly pruned")
	}
	if _, ok := after.Assessments["ass-active-goal"]; !ok {
		t.Fatal("assessment referenced by active goal-followup was wrongly pruned")
	}
	for _, st := range []string{"pending", "leased", "deferred"} {
		if _, ok := after.Reconciliations["hot-"+st]; !ok {
			t.Fatalf("non-terminal reconciliation %q was wrongly pruned", st)
		}
	}
	if len(after.Reconciliations) != 4 || len(after.Assessments) != 1 {
		t.Fatalf("unexpected surviving counts: recs=%d ass=%d", len(after.Reconciliations), len(after.Assessments))
	}
	// 500 recent changes + 1 compact summary change.
	if len(after.Changes) != 501 || after.Changes[len(after.Changes)-1].Kind != "compact" {
		t.Fatalf("unexpected surviving changes: len=%d last=%+v", len(after.Changes), after.Changes[len(after.Changes)-1])
	}

	// Verify manifest.json and every JSONL shard line parses cleanly.
	rawManifest, err := os.ReadFile(filepath.Join(s.dir, ArchivesDirName, ArchiveManifestFile))
	if err != nil {
		t.Fatalf("read archive manifest: %v", err)
	}
	var manifest ArchiveManifest
	if err := json.Unmarshal(rawManifest, &manifest); err != nil {
		t.Fatalf("decode manifest: %v", err)
	}
	if manifest.Totals.Changes != 3500 || manifest.Totals.Reconciliations != 1200 || manifest.Totals.Assessments != 1200 {
		t.Fatalf("manifest totals mismatch: %+v", manifest.Totals)
	}
	countShardLines := func(category string) int {
		total := 0
		for _, rel := range manifest.Shards[category] {
			f, err := os.Open(filepath.Join(s.dir, ArchivesDirName, filepath.FromSlash(rel)))
			if err != nil {
				t.Fatalf("open shard %s: %v", rel, err)
			}
			sc := bufio.NewScanner(f)
			for sc.Scan() {
				var obj map[string]any
				if err := json.Unmarshal(sc.Bytes(), &obj); err != nil {
					_ = f.Close()
					t.Fatalf("invalid JSON line in %s: %v", rel, err)
				}
				total++
			}
			_ = f.Close()
		}
		return total
	}
	if got := countShardLines("changes"); got != 3500 {
		t.Fatalf("changes archive lines=%d want 3500", got)
	}
	if got := countShardLines("reconciliations"); got != 1200 {
		t.Fatalf("reconciliations archive lines=%d want 1200", got)
	}
	if got := countShardLines("assessments"); got != 1200 {
		t.Fatalf("assessments archive lines=%d want 1200", got)
	}

	// Second immediate Compact must be a no-op with 0 writes.
	_, writesBefore := PerfCounters()
	rep2, err := s.Compact(now+60, DefaultCompactionPolicy())
	if err != nil {
		t.Fatalf("second Compact: %v", err)
	}
	_, writesAfter := PerfCounters()
	if rep2.Compacted || writesAfter != writesBefore {
		t.Fatalf("expected idempotent no-op second Compact: rep=%+v writes=%d", rep2, writesAfter-writesBefore)
	}
}

// TestPerfGuardCompactTombstonesPreventReingestAndProtectIntents verifies WST-001:
// Compact records lightweight tombstones in ArchivedObservations for pruned
// non-cursor observations (relay-*, inbox:*, fetched:*), skips tombstones for
// cursor-bounded event-* IDs, protects IntentAttempts references, and blocks
// Store.Ingest from re-creating archived IDs as pending.
func TestPerfGuardCompactTombstonesPreventReingestAndProtectIntents(t *testing.T) {
	s := New(t.TempDir())
	d := Empty()
	now := int64(1796688000)
	oldTs := now - 20*86400
	d.ObservationCursors["events"] = 500

	// Active IntentAttempt referencing relay-keep must keep its reconciliations hot.
	d.IntentAttempts["intent-1"] = IntentAttempt{MatterID: "m1", ReplyID: "keep-1", State: "armed"}
	for _, id := range []string{"relay-keep-1", "inbox:keep-1", "fetched:keep-1"} {
		d.Reconciliations[id] = Reconciliation{
			Observation: Observation{ID: id, Kind: "relay-report", OccurredAt: oldTs},
			State:       "assessed",
			ReceivedAt:  oldTs,
		}
	}

	// Settled old relay observations (not referenced by IntentAttempts): archived + tombstoned.
	for _, id := range []string{"relay-old-1", "inbox:old-1", "fetched:old-1"} {
		d.Reconciliations[id] = Reconciliation{
			Observation: Observation{ID: id, Kind: "relay-report", OccurredAt: oldTs},
			State:       "assessed",
			ReceivedAt:  oldTs,
		}
	}
	// Cursor-bounded old event observation: archived WITHOUT bloating ArchivedObservations.
	d.Reconciliations["event-100"] = Reconciliation{
		Observation: Observation{ID: "event-100", Kind: "Stop", OccurredAt: oldTs},
		State:       "assessed",
		ReceivedAt:  oldTs,
	}

	if err := os.MkdirAll(s.dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := s.write(d, os.Rename); err != nil {
		t.Fatal(err)
	}

	rep, err := s.Compact(now, DefaultCompactionPolicy())
	if err != nil {
		t.Fatalf("Compact: %v", err)
	}
	if rep.ArchivedReconciliations != 4 {
		t.Fatalf("expected 4 archived reconciliations (3 old relay + 1 old event), got %+v", rep)
	}

	after, err := s.Read()
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"relay-keep-1", "inbox:keep-1", "fetched:keep-1"} {
		if _, ok := after.Reconciliations[id]; !ok {
			t.Fatalf("IntentAttempt-referenced reconciliation %q was wrongly pruned", id)
		}
	}
	for _, id := range []string{"relay-old-1", "inbox:old-1", "fetched:old-1"} {
		if _, ok := after.Reconciliations[id]; ok {
			t.Fatalf("old relay reconciliation %q should have been pruned", id)
		}
		if !after.IsArchivedObservation(id) {
			t.Fatalf("old relay reconciliation %q missing archived tombstone", id)
		}
	}
	if after.IsArchivedObservation("event-100") {
		t.Fatal("cursor-bounded event-100 should not bloat ArchivedObservations")
	}

	// Attempting to re-ingest archived relay IDs must be an idempotent no-op.
	err = s.Ingest("relay-start", 0, 0, []Observation{
		{ID: "relay-old-1", Kind: "relay-report", Body: "replayed body", OccurredAt: oldTs},
		{ID: "fetched:old-1", Kind: "relay-fetched", Body: "replayed fetched", OccurredAt: oldTs},
	}, now+10)
	if err != nil {
		t.Fatalf("Ingest archived IDs returned error: %v", err)
	}
	final, err := s.Read()
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := final.Reconciliations["relay-old-1"]; ok {
		t.Fatal("archived relay-old-1 was re-ingested into Reconciliations")
	}
	if _, ok := final.Reconciliations["fetched:old-1"]; ok {
		t.Fatal("archived fetched:old-1 was re-ingested into Reconciliations")
	}
	if q := ReconciliationQueue(final, now+10); len(q) != 0 {
		t.Fatalf("expected 0 pending reconciliations after archived replay, got %d", len(q))
	}
}
