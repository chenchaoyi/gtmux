package hqworkspace

import "testing"

func TestPHP3004_ConditionalGoalHoldValidationZeroIdleWritesAndImmediateWake(t *testing.T) {
	now := int64(1_700_000_000)

	// Validation: triggers on paused/refused holds or invalid kinds are rejected.
	d := Empty()
	m := Matter{ID: "m1", Title: "Wait CI", State: "open", CreatedAt: now, UpdatedAt: now}
	if err := validateResponsibility(d, m, Responsibility{
		StepID: "s1", Action: "merge", AuthorityRef: "events:1",
		Hold: &GoalHold{Kind: "paused", SourceRef: "user", Condition: "paused", TriggerKind: HoldTriggerPRCI},
	}, now); err == nil {
		t.Fatal("expected error for trigger on paused hold")
	}
	if err := validateResponsibility(d, m, Responsibility{
		StepID: "s1", Action: "merge", AuthorityRef: "events:1",
		Hold: &GoalHold{Kind: "external", SourceRef: "ci", Condition: "wait", NextCheck: now + 3600, TriggerKind: "invalid_trigger"},
	}, now); err == nil {
		t.Fatal("expected error for invalid trigger_kind")
	}

	// Store test: zero writes when unsatisfied, immediate owes-hq when fired.
	home := t.TempDir()
	store := New(home)
	err := store.transaction(func(db *Database) error {
		db.Matters["m1"] = Matter{
			ID: "m1", Title: "Wait PR", State: "open", CreatedAt: now, UpdatedAt: now,
			Responsibility: &Responsibility{
				StepID: "s1", Action: "merge", AuthorityRef: "events:1",
				Hold: &GoalHold{
					Kind: "external", SourceRef: "pr", Condition: "wait CI",
					NextCheck: now + 7200, TriggerKind: HoldTriggerPRCI, TriggerTarget: "gtmux#2130",
				},
			},
		}
		db.Revision++
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	writesBefore := perfWriteCount.Load()
	fired, err := store.EvaluateHoldTriggers(now+60, func(_ Matter, _ GoalHold) (bool, string) {
		return false, ""
	})
	if err != nil || fired != 0 || perfWriteCount.Load() != writesBefore {
		t.Fatalf("unsatisfied trigger wrote disk: fired=%d err=%v writesBefore=%d after=%d", fired, err, writesBefore, perfWriteCount.Load())
	}

	fired, err = store.EvaluateHoldTriggers(now+120, func(_ Matter, h GoalHold) (bool, string) {
		return h.TriggerKind == HoldTriggerPRCI && h.TriggerTarget == "gtmux#2130", "gtmux#2130 CI SUCCESS"
	})
	if err != nil || fired != 1 {
		t.Fatalf("satisfied trigger failed: fired=%d err=%v", fired, err)
	}
	after, err := store.Read()
	if err != nil {
		t.Fatal(err)
	}
	gs := GoalResponsibility(after, after.Matters["m1"], now+120)
	if gs.State != "owes-hq" {
		t.Fatalf("GoalResponsibility after trigger = %+v, want owes-hq", gs)
	}
	if GoalCheckStamp(home) == 0 {
		t.Fatal("expected GoalCheckStamp to advance after trigger fired")
	}
}

// C2HQ-006: EvaluateHoldTriggers records hold-trigger-fired via changed(), updates
// m.Revision via saveMatter(), and immediately synchronizes the goal-followup
// reconciliation observation via syncGoal() without double-incrementing d.Revision.
func TestC2HQ006_EvaluateHoldTriggersRevisionIntegrityAndSyncGoal(t *testing.T) {
	now := int64(1_800_000_000)
	home := t.TempDir()
	store := New(home)

	// Create matter properly so revision & changes start cleanly at 1.
	m, err := store.Create("m-trig", "Wait for CI", now)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	err = store.transaction(func(db *Database) error {
		cur := db.Matters[m.ID]
		cur.Responsibility = &Responsibility{
			StepID: "s1", Action: "merge PR", AuthorityRef: "events:1",
			Hold: &GoalHold{
				Kind: "external", SourceRef: "pr", Condition: "wait CI",
				NextCheck: now + 7200, TriggerKind: HoldTriggerPRCI, TriggerTarget: "gtmux#2200",
			},
		}
		changed(db, now+10, "set-hold", cur.ID, "s1", "wait CI")
		saveMatter(db, cur, now+10)
		syncGoal(db, db.Matters[cur.ID], now+10)
		return nil
	})
	if err != nil {
		t.Fatalf("seed hold: %v", err)
	}
	before, err := store.Read()
	if err != nil {
		t.Fatal(err)
	}
	key := goalKey(before.Matters[m.ID])
	beforeRec, ok := before.Reconciliations[key]
	if !ok || beforeRec.State != "assessed" {
		t.Fatalf("expected seeded goal-followup %s to be assessed while held, got ok=%v rec=%+v", key, ok, beforeRec)
	}

	fired, err := store.EvaluateHoldTriggers(now+120, func(_ Matter, h GoalHold) (bool, string) {
		return h.TriggerKind == HoldTriggerPRCI && h.TriggerTarget == "gtmux#2200", "CI green"
	})
	if err != nil || fired != 1 {
		t.Fatalf("EvaluateHoldTriggers = (%d, %v), want (1, nil)", fired, err)
	}

	after, err := store.Read()
	if err != nil {
		t.Fatal(err)
	}
	if len(after.Changes) == 0 {
		t.Fatal("expected non-empty Changes")
	}
	// Every Change.Seq must be strictly contiguous 1..after.Revision with zero gaps.
	for i, ch := range after.Changes {
		wantSeq := uint64(i + 1)
		if ch.Seq != wantSeq {
			t.Fatalf("Changes[%d].Seq = %d, want contiguous %d (all changes: %+v)", i, ch.Seq, wantSeq, after.Changes)
		}
	}
	if after.Changes[len(after.Changes)-1].Seq != after.Revision {
		t.Fatalf("last Change.Seq = %d, want Database.Revision = %d", after.Changes[len(after.Changes)-1].Seq, after.Revision)
	}

	// Find the hold-trigger-fired change and verify m.Revision matches its exact Seq.
	var firedSeq uint64
	for _, ch := range after.Changes {
		if ch.Kind == "hold-trigger-fired" && ch.Matter == m.ID {
			firedSeq = ch.Seq
		}
	}
	if firedSeq == 0 {
		t.Fatalf("missing hold-trigger-fired change in %+v", after.Changes)
	}
	updated := after.Matters[m.ID]
	if updated.Revision != firedSeq {
		t.Fatalf("updated matter Revision = %d, want hold-trigger-fired Seq %d", updated.Revision, firedSeq)
	}

	// syncGoal must have immediately uncovered the goal-followup from assessed -> pending
	// with Generation incremented.
	afterRec, ok := after.Reconciliations[key]
	if !ok {
		t.Fatalf("expected goal-followup %s in Reconciliations", key)
	}
	if afterRec.State != "pending" || afterRec.Generation <= beforeRec.Generation {
		t.Fatalf("goal-followup after trigger = %+v, want pending with generation > %d", afterRec, beforeRec.Generation)
	}
}
