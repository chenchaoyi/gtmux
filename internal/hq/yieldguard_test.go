package hq

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/chenchaoyi/gtmux/internal/dispatch"
	"github.com/chenchaoyi/gtmux/internal/events"
)

func TestPHQ005_CheckCommanderYieldAllCollisionVectors(t *testing.T) {
	baseReq := YieldRequest{
		TargetPane:    "%7",
		TargetSession: "gtmux",
		ObservedSeq:   100,
		PlannedAt:     1000,
		Now:           1005,
	}
	cleanSnap := YieldSnapshot{
		LatestUserInstructionSeq: 95,
		PaneStatus:               "idle",
		DraftPresent:             false,
		ComposerClear:            true,
		UserFocused:              false,
		FocusIdleSec:             300,
	}

	if v := CheckCommanderYield(baseReq, cleanSnap); v.Yield {
		t.Fatalf("clean snapshot should not yield: %+v", v)
	}

	cases := []struct {
		name       string
		mutateReq  func(*YieldRequest)
		mutateSnap func(*YieldSnapshot)
		wantReason string
	}{
		{
			name:       "stale plan past TTL",
			mutateReq:  func(r *YieldRequest) { r.Now = r.PlannedAt + DefaultYieldMaxAgeSec + 1 },
			wantReason: "plan-stale",
		},
		{
			name:       "newer user instruction landed after plan",
			mutateSnap: func(s *YieldSnapshot) { s.LatestUserInstructionSeq = 101 },
			wantReason: "user-instruction-after-plan",
		},
		{
			name:       "target pane is working",
			mutateSnap: func(s *YieldSnapshot) { s.PaneStatus = "working" },
			wantReason: "pane-busy",
		},
		{
			name:       "target pane is waiting on user",
			mutateSnap: func(s *YieldSnapshot) { s.PaneStatus = "waiting" },
			wantReason: "pane-busy",
		},
		{
			name:       "target pane holds unsubmitted draft",
			mutateSnap: func(s *YieldSnapshot) { s.DraftPresent = true },
			wantReason: "draft-or-unclear-composer",
		},
		{
			name:       "target composer unclear",
			mutateSnap: func(s *YieldSnapshot) { s.ComposerClear = false },
			wantReason: "draft-or-unclear-composer",
		},
		{
			name: "user actively focused in target pane",
			mutateSnap: func(s *YieldSnapshot) {
				s.UserFocused = true
				s.FocusIdleSec = 15
			},
			wantReason: "active-user-focus",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := baseReq
			snap := cleanSnap
			if tc.mutateReq != nil {
				tc.mutateReq(&req)
			}
			if tc.mutateSnap != nil {
				tc.mutateSnap(&snap)
			}
			v := CheckCommanderYield(req, snap)
			if !v.Yield || v.Reason != tc.wantReason {
				t.Fatalf("got %+v, want Yield=true Reason=%q", v, tc.wantReason)
			}
		})
	}

	// Focused user who has been idle beyond ActiveFocusWindowSec does not block L2.
	idleFocus := cleanSnap
	idleFocus.UserFocused = true
	idleFocus.FocusIdleSec = DefaultActiveFocusWindowSec + 30
	if v := CheckCommanderYield(baseReq, idleFocus); v.Yield {
		t.Fatalf("long-idle focused pane should not yield: %+v", v)
	}
}

func TestPHQ005_LatestUserInstructionSeqForTarget(t *testing.T) {
	recs := []events.Record{
		{Seq: 101, Event: "Stop", Pane: "%7", Session: "gtmux"},
		{Seq: 102, Event: "UserPromptSubmit", Origin: "instruction", Pane: "%9", Session: "other"},
		{Seq: 103, Event: "UserPromptSubmit", Origin: "instruction", Pane: "%7", Session: "gtmux"},
		{Seq: 104, Event: "UserPromptSubmit", Origin: "instruction", Pane: "%8", Loc: "gtmux:1.0"},
	}
	if got := LatestUserInstructionSeqForTarget(recs, "%7", "gtmux"); got != 104 {
		t.Fatalf("LatestUserInstructionSeqForTarget = %d, want 104", got)
	}
	if got := LatestUserInstructionSeqForTarget(recs, "%7", ""); got != 103 {
		t.Fatalf("pane-only match = %d, want 103", got)
	}
}

func TestR3H006_YieldGuardDefaultObservedSeqBareShellAndCrossActionLock(t *testing.T) {
	t.Run("omitted_observed_seq_defaults_to_latest_journal_seq", func(t *testing.T) {
		t.Setenv("HOME", t.TempDir())
		now := int64(1_800_000_000)

		// Seed historical user instructions in the journal before L2 command starts.
		events.Append(events.Record{Ts: now - 120, Event: "UserPromptSubmit", Origin: events.OriginInstruction, Pane: "%7", Session: "dev", Summary: "earlier task"})
		events.Append(events.Record{Ts: now - 60, Event: "Stop", Pane: "%7", Session: "dev"})
		wantSeq := events.LatestSeq()
		if wantSeq < 2 {
			t.Fatalf("expected journal LatestSeq >= 2, got %d", wantSeq)
		}

		// Stub reach/driver/list-clients so GatherYieldSnapshot runs against the real journal without tmux.
		prevReach, prevDriver, prevClients := yieldReachFn, yieldAgentDriverKeyFn, yieldListClientsFn
		t.Cleanup(func() {
			yieldReachFn, yieldAgentDriverKeyFn, yieldListClientsFn = prevReach, prevDriver, prevClients
		})
		yieldReachFn = func(string) (dispatch.ReachReason, bool) { return "", true }
		yieldAgentDriverKeyFn = func(string) string { return "claude" }
		yieldListClientsFn = func() (string, error) { return "", nil }

		var seenObserved int64
		verdict, rel := EnforceCommanderYield(YieldRequest{
			TargetPane:    "%7",
			TargetSession: "dev",
			ObservedSeq:   0, // omitted
			PlannedAt:     now - 1,
			Now:           now,
		}, "", "", "send", func(paneID, sessionName string, observedSeq int64) YieldSnapshot {
			seenObserved = observedSeq
			return GatherYieldSnapshot(paneID, sessionName, observedSeq)
		})
		rel()
		if seenObserved != wantSeq {
			t.Fatalf("observedSeq passed to snapFn = %d, want %d", seenObserved, wantSeq)
		}
		if verdict.Yield {
			t.Fatalf("omitted ObservedSeq falsely yielded on historical instruction: %+v", verdict)
		}
	})

	t.Run("bare_shell_unreadable_does_not_false_yield_while_draft_waiting_copymode_block", func(t *testing.T) {
		t.Setenv("HOME", t.TempDir())
		prevReach, prevDriver, prevClients := yieldReachFn, yieldAgentDriverKeyFn, yieldListClientsFn
		t.Cleanup(func() {
			yieldReachFn, yieldAgentDriverKeyFn, yieldListClientsFn = prevReach, prevDriver, prevClients
		})
		yieldListClientsFn = func() (string, error) { return "", nil }

		// 1. Bare shell / exited pane (no agent driver) with ReachUnreadable -> ComposerClear stays true.
		yieldAgentDriverKeyFn = func(string) string { return "" }
		yieldReachFn = func(string) (dispatch.ReachReason, bool) { return dispatch.ReachUnreadable, false }
		snap := GatherYieldSnapshot("%20", "dev", 0)
		if snap.DraftPresent || !snap.ComposerClear {
			t.Fatalf("bare shell ReachUnreadable must not false-yield: %+v", snap)
		}

		// 2. Live agent pane with ReachUnreadable -> still fails closed.
		yieldAgentDriverKeyFn = func(string) string { return "claude" }
		yieldReachFn = func(string) (dispatch.ReachReason, bool) { return dispatch.ReachUnreadable, false }
		snapAgent := GatherYieldSnapshot("%20", "dev", 0)
		if snapAgent.ComposerClear {
			t.Fatalf("live agent ReachUnreadable must still fail closed: %+v", snapAgent)
		}

		// 3. Even on a non-agent pane, actual ReachDraft / ReachWaiting / ReachCopyMode must still block.
		yieldAgentDriverKeyFn = func(string) string { return "" }
		for _, reason := range []dispatch.ReachReason{dispatch.ReachDraft, dispatch.ReachWaiting, dispatch.ReachCopyMode} {
			yieldReachFn = func(string) (dispatch.ReachReason, bool) { return reason, false }
			s := GatherYieldSnapshot("%20", "dev", 0)
			if s.ComposerClear {
				t.Fatalf("reason=%q must still block (ComposerClear=false): %+v", reason, s)
			}
			if reason == dispatch.ReachDraft && !s.DraftPresent {
				t.Fatalf("ReachDraft must set DraftPresent=true: %+v", s)
			}
		}
	})

	t.Run("send_and_reap_leases_on_same_repo_branch_are_mutually_exclusive", func(t *testing.T) {
		t.Setenv("HOME", t.TempDir())
		repo := t.TempDir()

		if kSend, kReap := CanonicalActionLeaseKey(repo, "feat/x", "send"), CanonicalActionLeaseKey(repo, "feat/x", "reap"); kSend != kReap {
			t.Fatalf("send vs reap keys must match for same (repo, branch): %q vs %q", kSend, kReap)
		}

		sendLease, err := AcquireActionLease(repo, "feat/x", "send", 120)
		if err != nil {
			t.Fatalf("AcquireActionLease(send) failed: %v", err)
		}
		defer func() { _ = sendLease.Release() }()

		// Metadata file still preserves action_kind="send".
		metaBytes, err := os.ReadFile(filepath.Join(actionLeaseDir(), sendLease.Key+".json"))
		if err != nil {
			t.Fatalf("read lease metadata: %v", err)
		}
		var meta actionLeaseMeta
		if err := json.Unmarshal(metaBytes, &meta); err != nil || meta.ActionKind != "send" {
			t.Fatalf("lease metadata action_kind = %q (err=%v), want send", meta.ActionKind, err)
		}

		// Contending reap lease on the exact same repo+branch must fail with ErrActionLeaseHeld.
		if _, err := AcquireActionLease(repo, "feat/x", "reap", 120); !errors.Is(err, ErrActionLeaseHeld) {
			t.Fatalf("contending reap acquire error = %v, want ErrActionLeaseHeld", err)
		}
		if !IsActionLeaseHeld(repo, "feat/x", "reap") {
			t.Fatal("IsActionLeaseHeld(reap) returned false while send holds the (repo, branch) lease")
		}
	})
}
