package hq

import (
	"testing"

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
