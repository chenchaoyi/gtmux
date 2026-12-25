package hqworkspace

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"testing"

	"pgregory.net/rapid"
)

type diskRelayFixture struct {
	id        string
	obsID     string
	fetchedID string
	createdAt int64
}

type workspacePerfSM struct {
	store          *Store
	now            int64
	nextMatter     int
	nextMsg        int
	nextEvent      int64
	nextRelay      int
	nextAssess     int
	nextIntent     int
	matters        []string
	openMatters    map[string]bool
	pendingMsgs    map[string]bool
	diskRelays     []diskRelayFixture
	archivedRelays map[string]bool
	intentRelays   map[string]bool
	archivedTotals ArchiveTotals
	policy         CompactionPolicy
}

func (sm *workspacePerfSM) init(home string) {
	sm.store = New(home)
	sm.now = 1796000000
	sm.openMatters = map[string]bool{}
	sm.pendingMsgs = map[string]bool{}
	sm.archivedRelays = map[string]bool{}
	sm.intentRelays = map[string]bool{}
	sm.policy = CompactionPolicy{
		HotChangesMax:               20,
		HotChangesMin:               5,
		HotChangesMaxAgeSec:         3 * 86400,
		HotReconciliationsMax:       6,
		HotReconciliationsMaxAgeSec: 3 * 86400,
		MinProtectedAgeSec:          3600,
	}
	if err := sm.store.ActivateObservations(1, sm.now); err != nil {
		panic(err)
	}
}

func (sm *workspacePerfSM) CreateMatter(rt *rapid.T) {
	if len(sm.matters) >= 12 {
		return
	}
	sm.nextMatter++
	id := fmt.Sprintf("m-%02d", sm.nextMatter)
	if _, err := sm.store.Create(id, "Matter "+id, sm.now); err != nil {
		rt.Fatalf("Create %s: %v", id, err)
	}
	sm.matters = append(sm.matters, id)
	sm.openMatters[id] = true
}

func (sm *workspacePerfSM) CloseMatter(rt *rapid.T) {
	var open []string
	for id, ok := range sm.openMatters {
		if ok {
			open = append(open, id)
		}
	}
	if len(open) == 0 {
		return
	}
	sort.Strings(open)
	id := rapid.SampledFrom(open).Draw(rt, "closeMatter")
	d, err := sm.store.Read()
	if err != nil {
		rt.Fatalf("Read: %v", err)
	}
	m := d.Matters[id]
	if err := sm.store.Update(id, "", "completed", "done", m.Revision, sm.now); err != nil {
		rt.Fatalf("Update %s: %v", id, err)
	}
	delete(sm.openMatters, id)
}

func (sm *workspacePerfSM) SubmitInstruction(rt *rapid.T) {
	if len(sm.matters) == 0 || len(sm.pendingMsgs) >= 6 {
		return
	}
	mid := rapid.SampledFrom(sm.matters).Draw(rt, "submitMatter")
	sm.nextMsg++
	msgID := fmt.Sprintf("msg-%03d", sm.nextMsg)
	if _, err := sm.store.Submit(msgID, mid, "do work", sm.now); err != nil {
		rt.Fatalf("Submit %s: %v", msgID, err)
	}
	sm.pendingMsgs[msgID] = true
}

func (sm *workspacePerfSM) CancelInstruction(rt *rapid.T) {
	if len(sm.pendingMsgs) == 0 {
		return
	}
	ids := make([]string, 0, len(sm.pendingMsgs))
	for id := range sm.pendingMsgs {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	msgID := rapid.SampledFrom(ids).Draw(rt, "cancelMsg")
	if err := sm.store.Cancel(msgID, sm.now); err != nil {
		rt.Fatalf("Cancel %s: %v", msgID, err)
	}
	delete(sm.pendingMsgs, msgID)
}

func (sm *workspacePerfSM) IngestEvent(rt *rapid.T) {
	d, err := sm.store.Read()
	if err != nil {
		rt.Fatalf("Read: %v", err)
	}
	cur := d.ObservationCursors["events"]
	sm.nextEvent = cur + 1
	o := Observation{
		ID:         fmt.Sprintf("event-%d", sm.nextEvent),
		Kind:       "Stop",
		Body:       "finished turn",
		OccurredAt: sm.now,
	}
	if err := sm.store.Ingest("events", cur, sm.nextEvent, []Observation{o}, sm.now); err != nil {
		rt.Fatalf("Ingest event: %v", err)
	}
}

func (sm *workspacePerfSM) AddDiskRelay(rt *rapid.T) {
	if len(sm.diskRelays) >= 16 {
		return
	}
	sm.nextRelay++
	rid := fmt.Sprintf("rel-%03d", sm.nextRelay)
	r := diskRelayFixture{
		id:        rid,
		obsID:     "relay-" + rid,
		fetchedID: "fetched:" + rid,
		createdAt: sm.now,
	}
	sm.diskRelays = append(sm.diskRelays, r)
	sm.RescanDiskRelays(rt)
}

// RescanDiskRelays simulates ingestWorkspaceObservations scanning all historical
// relay files still sitting on disk. Once every relay is seen or archived, a
// rescan must perform 0 records.json writes and never re-enqueue archived relays.
func (sm *workspacePerfSM) RescanDiskRelays(rt *rapid.T) {
	d, err := sm.store.Read()
	if err != nil {
		rt.Fatalf("Read: %v", err)
	}
	var facts []Observation
	for _, r := range sm.diskRelays {
		if _, seen := d.Reconciliations[r.obsID]; !seen && !d.IsArchivedObservation(r.obsID) {
			facts = append(facts, Observation{
				ID:         r.obsID,
				Kind:       "relay-report",
				Body:       "disk relay " + r.id,
				Ref:        "relay:" + r.id,
				OccurredAt: r.createdAt,
			})
		}
		if _, seen := d.Reconciliations[r.fetchedID]; !seen && !d.IsArchivedObservation(r.fetchedID) {
			facts = append(facts, Observation{
				ID:         r.fetchedID,
				Kind:       "relay-fetched",
				Body:       "disk fetched " + r.id,
				Ref:        "relay:" + r.id,
				OccurredAt: r.createdAt + 1,
			})
		}
	}
	if len(facts) == 0 {
		// Even if a buggy caller re-submits archived observations directly to Ingest,
		// recordObservation must refuse to re-create them or rewrite records.json.
		if len(sm.archivedRelays) > 0 {
			archivedIDs := make([]string, 0, len(sm.archivedRelays))
			for id := range sm.archivedRelays {
				archivedIDs = append(archivedIDs, id)
			}
			sort.Strings(archivedIDs)
			var replayed []Observation
			for _, id := range archivedIDs {
				replayed = append(replayed, Observation{ID: id, Kind: "relay-report", Body: "stale replay", OccurredAt: sm.now - 100})
				if len(replayed) >= 2 {
					break
				}
			}
			_, writesBefore := PerfCounters()
			if err := sm.store.Ingest("relay-start", d.ObservationCursors["relay-start"], d.ObservationCursors["relay-start"], replayed, sm.now); err != nil {
				rt.Fatalf("Ingest archived replay: %v", err)
			}
			_, writesAfter := PerfCounters()
			if writesAfter != writesBefore {
				rt.Fatalf("replaying archived relay IDs triggered %d unexpected snapshot writes", writesAfter-writesBefore)
			}
		}
		return
	}
	start := d.ObservationCursors["relay-start"]
	if err := sm.store.Ingest("relay-start", start, start, facts, sm.now); err != nil {
		rt.Fatalf("Ingest disk relays: %v", err)
	}
}

func (sm *workspacePerfSM) ClaimAndAssess(rt *rapid.T) {
	d, err := sm.store.Read()
	if err != nil {
		rt.Fatalf("Read: %v", err)
	}
	queue := ReconciliationQueue(d, sm.now)
	if len(queue) == 0 {
		return
	}
	q := queue[rapid.IntRange(0, len(queue)-1).Draw(rt, "queueIdx")]
	if q.Observation.Kind == "goal-followup" || q.Observation.NeedsTriage() {
		return
	}
	var matterID string
	var revision uint64
	if q.Observation.MatterID != "" {
		canon := CanonicalMatter(d, q.Observation.MatterID)
		if m, ok := d.Matters[canon]; ok {
			matterID = m.ID
			revision = m.Revision
		}
	}
	claimed, err := sm.store.ClaimObservation(q.Observation.ID, "hq-pbt", sm.now)
	if err != nil {
		rt.Fatalf("ClaimObservation %s: %v", q.Observation.ID, err)
	}
	sm.nextAssess++
	if _, err := sm.store.Assess(Assessment{
		ID:            fmt.Sprintf("ass-%04d", sm.nextAssess),
		ObservationID: q.Observation.ID,
		MatterID:      matterID,
		Revision:      revision,
		Owner:         claimed.Owner,
		Generation:    claimed.Generation,
		Decision:      "noted",
		Reason:        "pbt settled",
	}, sm.now, false); err != nil {
		rt.Fatalf("Assess %s: %v", q.Observation.ID, err)
	}
}

func (sm *workspacePerfSM) ArmIntentAttempt(rt *rapid.T) {
	if len(sm.diskRelays) == 0 || len(sm.matters) == 0 || len(sm.intentRelays) >= 2 {
		return
	}
	r := sm.diskRelays[rapid.IntRange(0, len(sm.diskRelays)-1).Draw(rt, "intentRelay")]
	if sm.archivedRelays[r.obsID] || sm.archivedRelays[r.fetchedID] {
		return
	}
	mid := rapid.SampledFrom(sm.matters).Draw(rt, "intentMatter")
	sm.nextIntent++
	intentID := fmt.Sprintf("intent-%02d", sm.nextIntent)
	if err := sm.store.transaction(func(d *Database) error {
		if _, ok := d.Reconciliations[r.obsID]; !ok {
			return nil
		}
		d.IntentAttempts[intentID] = IntentAttempt{MatterID: mid, ReplyID: r.id, State: "armed"}
		changed(d, sm.now, "goal-drive-intent", mid, intentID, r.id)
		return nil
	}); err != nil {
		rt.Fatalf("ArmIntentAttempt: %v", err)
	}
	d, _ := sm.store.Read()
	if _, ok := d.IntentAttempts[intentID]; ok {
		sm.intentRelays[r.obsID] = true
		sm.intentRelays[r.fetchedID] = true
	}
}

func (sm *workspacePerfSM) ScanGoals(rt *rapid.T) {
	// First run a bounded sweep (may create or supersede goal-followups).
	if err := sm.store.ScanGoals(sm.now, 4); err != nil {
		rt.Fatalf("ScanGoals: %v", err)
	}
	// If all matters are closed, once a full sweep has settled any newly-closed
	// matters' stale goal-followups, a follow-up ScanGoals MUST trigger 0
	// records.json writes (only runtime/scan-cursor.json may advance).
	if len(sm.openMatters) == 0 && len(sm.matters) > 0 {
		// A batch stops at the end of the sorted IDs, even with spare capacity.
		// Finish a partial page before settling all (at most twelve) matters.
		if cursor, ok := readScanCursor(sm.store.dir); ok && cursor != "" {
			if err := sm.store.ScanGoals(sm.now, 64); err != nil {
				rt.Fatalf("finish partial ScanGoals: %v", err)
			}
		}
		if err := sm.store.ScanGoals(sm.now, 64); err != nil {
			rt.Fatalf("settle ScanGoals: %v", err)
		}
		_, writesBefore := PerfCounters()
		if err := sm.store.ScanGoals(sm.now, 4); err != nil {
			rt.Fatalf("idle ScanGoals: %v", err)
		}
		_, writesAfter := PerfCounters()
		if writesAfter != writesBefore {
			rt.Fatalf("idle ScanGoals over closed matters triggered %d snapshot writes", writesAfter-writesBefore)
		}
	}
}

func (sm *workspacePerfSM) AdvanceClock(rt *rapid.T) {
	jump := rapid.SampledFrom([]int64{10, 600, 3700, 2 * 86400, 5 * 86400, 12 * 86400}).Draw(rt, "clockJump")
	sm.now += jump
}

func (sm *workspacePerfSM) Compact(rt *rapid.T) {
	before, err := sm.store.Read()
	if err != nil {
		rt.Fatalf("Read before compact: %v", err)
	}
	rep, err := sm.store.Compact(sm.now, sm.policy)
	if err != nil {
		rt.Fatalf("Compact: %v", err)
	}
	sm.archivedTotals.Changes += rep.ArchivedChanges
	sm.archivedTotals.Reconciliations += rep.ArchivedReconciliations
	sm.archivedTotals.Assessments += rep.ArchivedAssessments

	after, err := sm.store.Read()
	if err != nil {
		rt.Fatalf("Read after compact: %v", err)
	}
	if len(after.Changes) > sm.policy.HotChangesMax+1 {
		rt.Fatalf("hot Changes exceeded cap after Compact: len=%d cap=%d", len(after.Changes), sm.policy.HotChangesMax+1)
	}
	for id, q := range before.Reconciliations {
		if _, stillHot := after.Reconciliations[id]; !stillHot {
			if !isTerminalReconciliationState(q.State) {
				rt.Fatalf("non-terminal reconciliation %s (%s) was wrongly pruned", id, q.State)
			}
			if sm.intentRelays[id] {
				rt.Fatalf("IntentAttempt-referenced reconciliation %s was wrongly pruned", id)
			}
			if !isCursorBoundedEventID(id, before.ObservationCursors["events"]) {
				if !after.IsArchivedObservation(id) {
					rt.Fatalf("pruned non-cursor reconciliation %s missing tombstone", id)
				}
				sm.archivedRelays[id] = true
			}
		}
	}
	if rep.Compacted {
		raw, err := os.ReadFile(filepath.Join(sm.store.dir, ArchivesDirName, ArchiveManifestFile))
		if err != nil {
			rt.Fatalf("read manifest: %v", err)
		}
		var m ArchiveManifest
		if err := json.Unmarshal(raw, &m); err != nil {
			rt.Fatalf("decode manifest: %v", err)
		}
		if m.Totals != sm.archivedTotals {
			rt.Fatalf("manifest totals=%+v want %+v", m.Totals, sm.archivedTotals)
		}
	}
}

func (sm *workspacePerfSM) Check(rt *rapid.T) {
	d, err := sm.store.Read()
	if err != nil {
		rt.Fatalf("Check Read: %v", err)
	}
	wantPending := hasPendingMessages(d)
	gotPending, err := sm.store.HasPendingMessages()
	if err != nil {
		rt.Fatalf("HasPendingMessages: %v", err)
	}
	if gotPending != wantPending {
		rt.Fatalf("HasPendingMessages=%v want=%v", gotPending, wantPending)
	}
	// Second immediate HasPendingMessages on unchanged file MUST perform 0 decodes.
	decBefore, _ := PerfCounters()
	gotAgain, err := sm.store.HasPendingMessages()
	if err != nil {
		rt.Fatalf("HasPendingMessages repeat: %v", err)
	}
	decAfter, _ := PerfCounters()
	if gotAgain != wantPending || decAfter != decBefore {
		rt.Fatalf("cached HasPendingMessages repeat=(%v, decodes=%d) want=(%v, 0)", gotAgain, decAfter-decBefore, wantPending)
	}
	// No archived relay ID may ever reappear in Reconciliations.
	for id := range sm.archivedRelays {
		if _, reappeared := d.Reconciliations[id]; reappeared {
			rt.Fatalf("archived relay %s reappeared in Reconciliations", id)
		}
	}
	// Every open matter's current goal-followup, if created, must still exist.
	for id := range sm.intentRelays {
		if _, ok := d.Reconciliations[id]; !ok {
			rt.Fatalf("protected IntentAttempt relay %s vanished", id)
		}
	}
}

// TestPBT015_HQWorkspaceCompactionCacheAndTombstoneStateMachine verifies PBT-015:
// random interleavings of workspace mutations, disk-relay rescans, clock jumps,
// ScanGoals, and Compact preserve cache equivalence, zero idle rewrites, zero
// relay re-ingestion, bounded hot growth, and archive manifest conservation.
func TestPBT015_HQWorkspaceCompactionCacheAndTombstoneStateMachine(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		sm := &workspacePerfSM{}
		sm.init(t.TempDir())
		rt.Repeat(rapid.StateMachineActions(sm))
	})
}
