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
