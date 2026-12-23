package hq

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/chenchaoyi/gtmux/internal/dispatch"
	"github.com/chenchaoyi/gtmux/internal/events"
	"github.com/chenchaoyi/gtmux/internal/hqwake"
	"github.com/chenchaoyi/gtmux/internal/hqworkspace"
	"github.com/chenchaoyi/gtmux/internal/radar"
	"github.com/chenchaoyi/gtmux/internal/state"
)

func TestR1H009_HQHardeningSuite(t *testing.T) {
	t.Run("prune_stale_action_leases_reaps_expired_unheld_and_preserves_active", func(t *testing.T) {
		t.Setenv("HOME", t.TempDir())
		repoLive := t.TempDir()
		repoStale := t.TempDir()

		// Acquire and keep live lease.
		liveLease, err := AcquireActionLease(repoLive, "main", "send", 3600)
		if err != nil {
			t.Fatalf("AcquireActionLease(live): %v", err)
		}
		defer liveLease.Release()

		// Acquire and release stale lease, then rewrite its metadata with an expired ExpiresAt.
		staleLease, err := AcquireActionLease(repoStale, "feat/old", "reap", 1)
		if err != nil {
			t.Fatalf("AcquireActionLease(stale): %v", err)
		}
		staleKey := staleLease.Key
		if err := staleLease.Release(); err != nil {
			t.Fatalf("Release(stale): %v", err)
		}
		staleMetaPath := filepath.Join(actionLeaseDir(), staleKey+".json")
		expiredMeta, _ := json.Marshal(actionLeaseMeta{
			Key:        staleKey,
			RepoRoot:   repoStale,
			Branch:     "feat/old",
			ActionKind: "reap",
			AcquiredAt: 1_700_000_000,
			ExpiresAt:  1_700_000_120,
		})
		if err := os.WriteFile(staleMetaPath, expiredMeta, 0o600); err != nil {
			t.Fatalf("write expired meta: %v", err)
		}

		pruneStaleActionLeases(time.Now().Add(10 * time.Minute))

		if _, err := os.Stat(staleMetaPath); !os.IsNotExist(err) {
			t.Fatalf("expected stale unheld action-lease metadata removed, stat err=%v", err)
		}
		liveMetaPath := filepath.Join(actionLeaseDir(), liveLease.Key+".json")
		if _, err := os.Stat(liveMetaPath); err != nil {
			t.Fatalf("expected active held action-lease metadata preserved, stat err=%v", err)
		}
	})

	t.Run("yield_guard_fails_closed_when_tmux_list_clients_errors", func(t *testing.T) {
		t.Setenv("HOME", t.TempDir())
		prevReach, prevDriver, prevClients := yieldReachFn, yieldAgentDriverKeyFn, yieldListClientsFn
		t.Cleanup(func() {
			yieldReachFn, yieldAgentDriverKeyFn, yieldListClientsFn = prevReach, prevDriver, prevClients
		})
		yieldReachFn = func(string) (dispatch.ReachReason, bool) { return "", true }
		yieldAgentDriverKeyFn = func(string) string { return "claude" }
		yieldListClientsFn = func() (string, error) { return "", errors.New("tmux unreachable") }

		snap := GatherYieldSnapshot("%12", "work", 0)
		if !snap.UserFocused || snap.FocusIdleSec != 0 {
			t.Fatalf("GatherYieldSnapshot must fail closed on list-clients error, got %+v", snap)
		}
		verdict := CheckCommanderYield(YieldRequest{TargetPane: "%12", TargetSession: "work", Now: 1_800_000_000}, snap)
		if !verdict.Yield || verdict.Reason != "active-user-focus" {
			t.Fatalf("CheckCommanderYield = %+v, want yield active-user-focus", verdict)
		}
	})

	t.Run("rotate_pending_waits_between_paste_and_enter", func(t *testing.T) {
		t.Setenv("HOME", t.TempDir())
		prevStamp := rotationTargetStamp
		rotationTargetStamp = func(string) string { return "100:200:300" }
		t.Cleanup(func() { rotationTargetStamp = prevStamp })

		if err := state.Touch(state.FinishedPath("%9")); err != nil {
			t.Fatalf("Touch FinishedPath: %v", err)
		}

		now := time.Unix(1_800_000_000, 0)
		req := rotationRequest{
			Pane:        "%9",
			Agent:       "agy",
			Retiring:    "sess-old",
			Input:       "/clear",
			CreatedAt:   now.Unix() - 5,
			TargetStamp: "100:200:300",
		}
		if err := writeRotationFile(req, true); err != nil {
			t.Fatalf("writeRotationFile: %v", err)
		}
		var order []string
		var draft string
		io := dispatch.IO{
			Capture:      func() string { return "❯ " + draft },
			CaptureColor: func() string { return "❯ " + draft },
			InMode:       func() bool { return false },
			Paste: func(s string) error {
				draft = s
				order = append(order, "paste:"+s)
				return nil
			},
			Enter: func() error {
				draft = ""
				order = append(order, "enter")
				return nil
			},
			Sleep: func() {
				order = append(order, "sleep")
			},
		}
		advanceHQRotationWithClock(req, "%9", "agy", "sess-old", io, nil, func() time.Time { return now })

		pasteIdx, enterIdx, sleepBetween := -1, -1, false
		for i, step := range order {
			if step == "paste:/clear" {
				pasteIdx = i
			}
			if step == "enter" {
				enterIdx = i
			}
			if pasteIdx >= 0 && enterIdx < 0 && step == "sleep" {
				sleepBetween = true
			}
		}
		if pasteIdx < 0 || enterIdx < 0 || !sleepBetween {
			t.Fatalf("expected bounded settle wait between Paste and Enter, got order=%v", order)
		}
	})

	t.Run("horizon_count_unread_returns_zero_when_watermark_unset", func(t *testing.T) {
		t.Setenv("HOME", t.TempDir())
		events.Append(events.Record{Ts: 1_800_000_000, Event: "Stop", Pane: "%5", Session: "dev"})
		if wm := hqwake.Consumed(); wm != hqwake.WatermarkUnset {
			t.Fatalf("expected fresh watermark unset, got %d", wm)
		}
		if got := countUnreadSinceWatermark("%hq"); got != 0 {
			t.Fatalf("countUnreadSinceWatermark with WatermarkUnset = %d, want 0", got)
		}
	})

	t.Run("holdwatch_triggers_when_pane_errored_bool_is_true", func(t *testing.T) {
		hold := hqworkspace.GoalHold{
			Kind:          "external",
			TriggerKind:   hqworkspace.HoldTriggerPaneDone,
			TriggerTarget: "%22",
		}
		env := HoldTriggerEnv{
			Agents: []radar.Pane{
				{PaneID: "%22", Status: "working", Errored: true},
			},
		}
		fired, reason := EvaluateHoldTriggerPredicate(hold, env)
		if !fired {
			t.Fatalf("expected HoldTriggerPaneDone to fire when p.Errored=true (status=working)")
		}
		if reason == "" {
			t.Fatal("expected non-empty trigger reason")
		}
	})
}
