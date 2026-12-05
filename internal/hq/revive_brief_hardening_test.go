package hq

import (
	"testing"
	"time"

	"github.com/chenchaoyi/gtmux/internal/dispatch"
	"github.com/chenchaoyi/gtmux/internal/state"
)

func TestHQB001_ClearStaleTurnMarkersOnlyTargetsRevivedPane(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	for _, p := range []string{"%33", "%7"} {
		if err := state.WriteMarker(state.ActivePath(p), "session-"+p); err != nil {
			t.Fatal(err)
		}
		if err := state.Touch(state.WaitingPath(p)); err != nil {
			t.Fatal(err)
		}
	}

	clearStaleTurnMarkers("%33")

	if state.Exists(state.ActivePath("%33")) || state.Exists(state.WaitingPath("%33")) {
		t.Fatal("revived pane must have stale active and waiting markers cleared")
	}
	if !state.Exists(state.ActivePath("%7")) || !state.Exists(state.WaitingPath("%7")) {
		t.Fatal("unrelated live pane markers must not be removed")
	}
}

func TestHQB003_DeliverHQBriefingWithLockRetry(t *testing.T) {
	t.Run("transient_lock_contention_retries_and_succeeds", func(t *testing.T) {
		attempts := 0
		sleeps := 0
		res := deliverHQBriefingWithLockRetry(5*time.Second, 500*time.Millisecond, func(time.Duration) {
			sleeps++
		}, func() dispatch.Result {
			attempts++
			if attempts < 3 {
				return dispatch.Result{State: dispatch.StateRefusedWaiting, Evidence: "hq-input-locked"}
			}
			return dispatch.Result{Delivered: true, State: dispatch.StateLanded}
		})
		if !res.Delivered || res.State != dispatch.StateLanded || attempts != 3 || sleeps != 2 {
			t.Fatalf("expected retry success on attempt 3: res=%+v attempts=%d sleeps=%d", res, attempts, sleeps)
		}
	})

	t.Run("persistent_lock_exhausts_bounded_budget", func(t *testing.T) {
		attempts := 0
		sleeps := 0
		res := deliverHQBriefingWithLockRetry(2*time.Second, 500*time.Millisecond, func(time.Duration) {
			sleeps++
		}, func() dispatch.Result {
			attempts++
			return dispatch.Result{State: dispatch.StateRefusedWaiting, Evidence: "hq-input-locked"}
		})
		if res.Delivered || res.State != dispatch.StateRefusedWaiting || res.Evidence != "hq-input-locked" {
			t.Fatalf("expected hq-input-locked after exhaustion, got %+v", res)
		}
		if attempts != 5 || sleeps != 4 {
			t.Fatalf("expected 1 initial + 4 retries (5 attempts, 4 sleeps), got attempts=%d sleeps=%d", attempts, sleeps)
		}
	})

	t.Run("real_refusal_stops_immediately", func(t *testing.T) {
		attempts := 0
		sleeps := 0
		res := deliverHQBriefingWithLockRetry(5*time.Second, 500*time.Millisecond, func(time.Duration) {
			sleeps++
		}, func() dispatch.Result {
			attempts++
			return dispatch.Result{State: dispatch.StateRefusedDraft, Evidence: "user-draft"}
		})
		if res.Delivered || res.State != dispatch.StateRefusedDraft || attempts != 1 || sleeps != 0 {
			t.Fatalf("real refusal must stop without retrying: res=%+v attempts=%d sleeps=%d", res, attempts, sleeps)
		}
	})
}
