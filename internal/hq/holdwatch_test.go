package hq

import (
	"testing"

	"github.com/chenchaoyi/gtmux/internal/hqworkspace"
	"github.com/chenchaoyi/gtmux/internal/radar"
	"github.com/chenchaoyi/gtmux/internal/resource"
)

func TestPHP3004_HoldTriggerPredicatesCoverAllFourConditionKinds(t *testing.T) {
	env := HoldTriggerEnv{
		Agents: []radar.Pane{
			{PaneID: "%10", Loc: "work:0.0", Status: "done"},
			{PaneID: "%11", Loc: "work:0.1", Status: "working"},
		},
		PRCache: PRCache{
			PRs: []PRSnapshot{
				{Repo: "gtmux", Number: 2130, Branch: "feat/pbt", CheckState: "SUCCESS"},
				{Repo: "gtmux", Number: 2131, Branch: "feat/wip", CheckState: "PENDING"},
			},
		},
		Presence: PresenceSnapshot{State: PresenceBreakpoint, BreakpointReason: "return-from-away"},
		Resource: resource.Report{
			Machine: resource.Machine{
				DiskFreeGB: 100, DiskUsePct: 50, MemFreePct: 40, LoadRatio: 0.5, NCPU: 8,
				Read: resource.Readings{Disk: true, Memory: true, Load: true, Battery: true},
			},
		},
	}

	if ok, _ := EvaluateHoldTriggerPredicate(hqworkspace.GoalHold{Kind: "external", TriggerKind: hqworkspace.HoldTriggerPaneDone, TriggerTarget: "%10"}, env); !ok {
		t.Fatal("on_pane_done should fire for done pane %10")
	}
	if ok, _ := EvaluateHoldTriggerPredicate(hqworkspace.GoalHold{Kind: "external", TriggerKind: hqworkspace.HoldTriggerPaneDone, TriggerTarget: "%11"}, env); ok {
		t.Fatal("on_pane_done must not fire for working pane %11")
	}
	if ok, _ := EvaluateHoldTriggerPredicate(hqworkspace.GoalHold{Kind: "external", TriggerKind: hqworkspace.HoldTriggerPRCI, TriggerTarget: "gtmux#2130"}, env); !ok {
		t.Fatal("on_pr_ci should fire for SUCCESS PR gtmux#2130")
	}
	if ok, _ := EvaluateHoldTriggerPredicate(hqworkspace.GoalHold{Kind: "external", TriggerKind: hqworkspace.HoldTriggerPRCI, TriggerTarget: "gtmux#2131"}, env); ok {
		t.Fatal("on_pr_ci must not fire for PENDING PR gtmux#2131")
	}
	if ok, _ := EvaluateHoldTriggerPredicate(hqworkspace.GoalHold{Kind: "external", TriggerKind: hqworkspace.HoldTriggerUserReturn}, env); !ok {
		t.Fatal("on_user_return should fire on return-from-away breakpoint")
	}
	if ok, _ := EvaluateHoldTriggerPredicate(hqworkspace.GoalHold{Kind: "external", TriggerKind: hqworkspace.HoldTriggerResourceOK}, env); !ok {
		t.Fatal("on_resource_ok should fire when machine is complete and TierNormal")
	}
}
