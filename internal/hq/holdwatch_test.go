package hq

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/chenchaoyi/gtmux/internal/hqworkspace"
	"github.com/chenchaoyi/gtmux/internal/radar"
	"github.com/chenchaoyi/gtmux/internal/resource"
	"github.com/chenchaoyi/gtmux/internal/state"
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

func TestRLH005_ResourceOKPerResourceTargets(t *testing.T) {
	t.Setenv("HOME", t.TempDir()) // ensure default resource thresholds

	holdFor := func(target string) hqworkspace.GoalHold {
		return hqworkspace.GoalHold{
			Kind:          "external",
			TriggerKind:   hqworkspace.HoldTriggerResourceOK,
			TriggerTarget: target,
		}
	}

	// Disk stressed (amber/red) while memory, load, and battery are normal and read.
	diskStressed := HoldTriggerEnv{
		Resource: resource.Report{
			Machine: resource.Machine{
				DiskFreeGB: 10, DiskUsePct: 95,
				MemFreePct: 50, MemTier: "normal",
				LoadRatio: 0.4, NCPU: 8,
				Battery: &resource.Battery{Present: true, Percent: 80, OnAC: false},
				Tier:    "red",
				Read:    resource.Readings{Disk: true, Memory: true, Load: true, Battery: true},
			},
		},
	}
	if ok, why := EvaluateHoldTriggerPredicate(holdFor("disk"), diskStressed); ok {
		t.Fatalf("disk target must not fire when disk is red (why=%q)", why)
	}
	if ok, why := EvaluateHoldTriggerPredicate(holdFor(""), diskStressed); ok {
		t.Fatalf("empty target must not fire when overall Tier is red (why=%q)", why)
	}
	if ok, why := EvaluateHoldTriggerPredicate(holdFor("unknown-metric"), diskStressed); ok {
		t.Fatalf("unknown target must fall back to whole-machine check (why=%q)", why)
	}
	for _, tc := range []struct {
		target     string
		wantReason string
	}{
		{"memory", "host memory back to normal"},
		{" MEM ", "host memory back to normal"},
		{"load", "host load back to normal"},
		{"CPU", "host load back to normal"},
		{"Battery", "host battery back to normal"},
	} {
		ok, why := EvaluateHoldTriggerPredicate(holdFor(tc.target), diskStressed)
		if !ok || why != tc.wantReason {
			t.Errorf("target %q on diskStressed = (%v, %q), want (true, %q)", tc.target, ok, why, tc.wantReason)
		}
	}

	// Disk normal (only Disk read), other metrics stressed or unread.
	diskOnlyOK := HoldTriggerEnv{
		Resource: resource.Report{
			Machine: resource.Machine{
				DiskFreeGB: 120, DiskUsePct: 40,
				MemTier:   "critical",
				LoadRatio: 2.5,
				Battery:   &resource.Battery{Present: true, Percent: 5, OnAC: false},
				Tier:      "red",
				Read:      resource.Readings{Disk: true, Memory: true, Load: true, Battery: true},
			},
		},
	}
	if ok, why := EvaluateHoldTriggerPredicate(holdFor(" Disk "), diskOnlyOK); !ok || why != "host disk back to normal" {
		t.Fatalf("disk target = (%v, %q), want (true, 'host disk back to normal')", ok, why)
	}
	for _, stressed := range []string{"memory", "mem", "load", "cpu", "battery"} {
		if ok, why := EvaluateHoldTriggerPredicate(holdFor(stressed), diskOnlyOK); ok {
			t.Errorf("target %q must not fire when stressed (why=%q)", stressed, why)
		}
	}

	// Incomplete readings (Read.* == false) must not fire for their respective target.
	unread := HoldTriggerEnv{
		Resource: resource.Report{
			Machine: resource.Machine{
				DiskFreeGB: 200, DiskUsePct: 20, MemTier: "normal", LoadRatio: 0.1,
				Read: resource.Readings{},
			},
		},
	}
	for _, target := range []string{"disk", "memory", "load", "battery", ""} {
		if ok, why := EvaluateHoldTriggerPredicate(holdFor(target), unread); ok {
			t.Errorf("target %q must not fire without reading (why=%q)", target, why)
		}
	}

	// Battery normal when desktop (BatteryNotApplicable) or plugged into AC even at low %.
	desktop := HoldTriggerEnv{
		Resource: resource.Report{
			Machine: resource.Machine{
				Read: resource.Readings{BatteryNotApplicable: true},
			},
		},
	}
	if ok, why := EvaluateHoldTriggerPredicate(holdFor("battery"), desktop); !ok || why != "host battery back to normal" {
		t.Fatalf("desktop battery = (%v, %q), want ok", ok, why)
	}
	onAC := HoldTriggerEnv{
		Resource: resource.Report{
			Machine: resource.Machine{
				Battery: &resource.Battery{Present: true, Percent: 5, OnAC: true},
				Read:    resource.Readings{Battery: true},
			},
		},
	}
	if ok, why := EvaluateHoldTriggerPredicate(holdFor("battery"), onAC); !ok || why != "host battery back to normal" {
		t.Fatalf("on-AC battery = (%v, %q), want ok", ok, why)
	}

	// Unrecognized target falls back to whole-machine check and fires when all normal.
	allOK := HoldTriggerEnv{
		Resource: resource.Report{
			Machine: resource.Machine{
				DiskFreeGB: 120, DiskUsePct: 40, MemTier: "normal", LoadRatio: 0.2,
				Read: resource.Readings{Disk: true, Memory: true, Load: true, BatteryNotApplicable: true},
			},
		},
	}
	if ok, why := EvaluateHoldTriggerPredicate(holdFor("custom"), allOK); !ok || why != "host resources back to normal" {
		t.Fatalf("unrecognized target fallback = (%v, %q), want whole-machine fire", ok, why)
	}
}

func TestRLH006_PaneDoneVanishedPaneDetection(t *testing.T) {
	// 1. Predicate-level checks.
	holdPct99 := hqworkspace.GoalHold{
		Kind:          "external",
		TriggerKind:   hqworkspace.HoldTriggerPaneDone,
		TriggerTarget: "%99",
	}
	holdLoc := hqworkspace.GoalHold{
		Kind:          "external",
		TriggerKind:   hqworkspace.HoldTriggerPaneDone,
		TriggerTarget: "work:0.0",
	}

	// Valid LivePanes map without %99 -> triggers pane exited.
	if ok, why := EvaluateHoldTriggerPredicate(holdPct99, HoldTriggerEnv{
		Agents:    []radar.Pane{{PaneID: "%10", Loc: "other:0.0", Status: "working"}},
		LivePanes: map[string]bool{"%10": true, "other:0.0": true},
	}); !ok || why != "pane %99 exited" {
		t.Fatalf("vanished pane %%99 = (%v, %q), want (true, 'pane %%99 exited')", ok, why)
	}

	// Valid LivePanes map with %99 still present -> does NOT trigger.
	if ok, why := EvaluateHoldTriggerPredicate(holdPct99, HoldTriggerEnv{
		Agents:    nil,
		LivePanes: map[string]bool{"%99": true},
	}); ok {
		t.Fatalf("live non-agent pane %%99 must not trigger (why=%q)", why)
	}

	// LivePanes == nil (tmux unreachable or omitted) -> fails safe, never false-triggers.
	if ok, why := EvaluateHoldTriggerPredicate(holdPct99, HoldTriggerEnv{
		Agents:    nil,
		LivePanes: nil,
	}); ok {
		t.Fatalf("nil LivePanes must fail safe (why=%q)", why)
	}

	// Location target: ID-only LivePanes map must NOT falsely mark work:0.0 exited.
	if ok, why := EvaluateHoldTriggerPredicate(holdLoc, HoldTriggerEnv{
		Agents:    nil,
		LivePanes: map[string]bool{"%10": true},
	}); ok {
		t.Fatalf("ID-only LivePanes must not falsely trigger location target (why=%q)", why)
	}
	// Location target with location-aware LivePanes (or empty server map) triggers cleanly.
	if ok, why := EvaluateHoldTriggerPredicate(holdLoc, HoldTriggerEnv{
		Agents:    nil,
		LivePanes: map[string]bool{"%10": true, "other:0.0": true},
	}); !ok || why != "pane work:0.0 exited" {
		t.Fatalf("vanished loc work:0.0 = (%v, %q), want (true, 'pane work:0.0 exited')", ok, why)
	}

	// 2. End-to-end holdTriggerSweep test with injected holdLivePanes.
	t.Setenv("HOME", t.TempDir())
	now := int64(1_790_000_000)
	hqHome := state.HQHome()
	wsPath := filepath.Join(hqHome, "workspace", "records.json")
	if err := os.MkdirAll(filepath.Dir(wsPath), 0o700); err != nil {
		t.Fatal(err)
	}
	seedDB := hqworkspace.Database{
		Schema:   3,
		Revision: 1,
		Matters: map[string]hqworkspace.Matter{
			"m-vanished": {
				ID: "m-vanished", Title: "Wait for %77", State: "open", CreatedAt: now - 60, UpdatedAt: now - 60,
				Responsibility: &hqworkspace.Responsibility{
					StepID: "s1", Action: "follow up", AuthorityRef: "events:1",
					Hold: &hqworkspace.GoalHold{
						Kind: "external", SourceRef: "worker", Condition: "pane finishes",
						NextCheck: now + 3600, TriggerKind: hqworkspace.HoldTriggerPaneDone, TriggerTarget: "%77",
					},
				},
			},
		},
		Messages:           map[string]hqworkspace.Message{},
		IntentAttempts:     map[string]hqworkspace.IntentAttempt{},
		Reconciliations:    map[string]hqworkspace.Reconciliation{},
		Assessments:        map[string]hqworkspace.AssessmentReceipt{},
		ObservationCursors: map[string]int64{},
	}
	raw, err := json.Marshal(seedDB)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(wsPath, raw, 0o600); err != nil {
		t.Fatal(err)
	}

	// First sweep: tmux query fails (known=false) -> must fail safe, hold stays untriggered.
	origLive := holdLivePanes
	t.Cleanup(func() { holdLivePanes = origLive })
	probeCalls := 0
	holdLivePanes = func() (map[string]bool, bool) {
		probeCalls++
		return nil, false
	}
	holdTriggerSweep(now, func() []radar.Pane { return nil }, resource.Report{}, PresenceSnapshot{})
	if probeCalls != 1 {
		t.Fatalf("expected 1 lazy live-pane probe, got %d", probeCalls)
	}
	store := hqworkspace.New(hqHome)
	dbAfterFail, err := store.Read()
	if err != nil {
		t.Fatal(err)
	}
	if dbAfterFail.Matters["m-vanished"].Responsibility.Hold.TriggeredAt != 0 {
		t.Fatal("unreachable tmux must not trigger vanished-pane hold")
	}

	// Second sweep: tmux answers with live panes not including %77 -> hold fires cleanly.
	holdLivePanes = func() (map[string]bool, bool) {
		return map[string]bool{"%10": true, "work:0.0": true}, true
	}
	holdTriggerSweep(now+20, func() []radar.Pane { return nil }, resource.Report{}, PresenceSnapshot{})
	dbAfterExit, err := store.Read()
	if err != nil {
		t.Fatal(err)
	}
	hold := dbAfterExit.Matters["m-vanished"].Responsibility.Hold
	if hold.TriggeredAt == 0 || !strings.Contains(hold.TriggerEvidence, "pane %77 exited") {
		t.Fatalf("expected vanished-pane hold to trigger, got TriggeredAt=%d Evidence=%q", hold.TriggeredAt, hold.TriggerEvidence)
	}
}
