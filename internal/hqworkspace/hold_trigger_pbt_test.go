package hqworkspace

import (
	"testing"

	"pgregory.net/rapid"
)

func TestPBT026_ConditionalGoalHoldZeroIdleWritesAndMonotonicWake(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		home := t.TempDir()
		store := New(home)
		now := int64(1_700_000_000)
		trigKind := rapid.SampledFrom([]string{
			HoldTriggerPaneDone, HoldTriggerPRCI, HoldTriggerUserReturn, HoldTriggerResourceOK,
		}).Draw(rt, "trigKind")

		err := store.transaction(func(d *Database) error {
			d.Matters["m1"] = Matter{
				ID: "m1", Title: "Held Goal", State: "open", CreatedAt: now, UpdatedAt: now,
				Responsibility: &Responsibility{
					StepID: "s1", Action: "continue", AuthorityRef: "events:1",
					Hold: &GoalHold{
						Kind: "external", SourceRef: "src", Condition: "wait",
						NextCheck: now + 86400, TriggerKind: trigKind, TriggerTarget: "target-1",
					},
				},
			}
			d.Revision++
			return nil
		})
		if err != nil {
			rt.Fatal(err)
		}

		// Repeated unsatisfied evaluations must write 0 bytes and keep State=="held".
		idleChecks := rapid.IntRange(1, 5).Draw(rt, "idleChecks")
		writesBefore := perfWriteCount.Load()
		for i := 0; i < idleChecks; i++ {
			fired, err := store.EvaluateHoldTriggers(now+int64(i+1)*30, func(_ Matter, _ GoalHold) (bool, string) {
				return false, ""
			})
			if err != nil || fired != 0 {
				rt.Fatalf("unexpected fire on false predicate: fired=%d err=%v", fired, err)
			}
		}
		if perfWriteCount.Load() != writesBefore {
			rt.Fatalf("idle EvaluateHoldTriggers wrote %d time(s), want 0", perfWriteCount.Load()-writesBefore)
		}

		// Once fired, GoalResponsibility is monotonically owes-hq and re-running triggers fires 0 times.
		fired, err := store.EvaluateHoldTriggers(now+500, func(_ Matter, _ GoalHold) (bool, string) {
			return true, "satisfied"
		})
		if err != nil || fired != 1 {
			rt.Fatalf("expected 1 fire, got fired=%d err=%v", fired, err)
		}
		d, err := store.Read()
		if err != nil {
			rt.Fatal(err)
		}
		if gs := GoalResponsibility(d, d.Matters["m1"], now+500); gs.State != "owes-hq" {
			rt.Fatalf("state after fire = %s, want owes-hq", gs.State)
		}
		writesAfterFire := perfWriteCount.Load()
		fired2, err := store.EvaluateHoldTriggers(now+600, func(_ Matter, _ GoalHold) (bool, string) {
			return true, "satisfied again"
		})
		if err != nil || fired2 != 0 || perfWriteCount.Load() != writesAfterFire {
			rt.Fatalf("already-fired hold re-fired or re-wrote: fired2=%d writesDelta=%d", fired2, perfWriteCount.Load()-writesAfterFire)
		}
	})
}
