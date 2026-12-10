package hq

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/chenchaoyi/gtmux/internal/hqworkspace"
	"github.com/chenchaoyi/gtmux/internal/radar"
	"github.com/chenchaoyi/gtmux/internal/state"
)

// CQH-002: prwatch cache and presence snapshots publish atomically with 0600 permissions.
func TestCQH002PRCacheAndPresenceAtomicPrivateWrites(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	prevUmask := syscall.Umask(0)
	defer syscall.Umask(prevUmask)

	savePRCache(PRCache{UpdatedAt: 100, PRs: []PRSnapshot{{Repo: "r1", Number: 1}}})
	savePresence(PresenceSnapshot{State: PresenceAvailable, UpdatedAt: 100})

	paths := []string{prCachePath(), presenceFilePath()}
	before := map[string]os.FileInfo{}
	for _, p := range paths {
		if err := os.Chmod(p, 0o644); err != nil {
			t.Fatal(err)
		}
		fi, err := os.Stat(p)
		if err != nil {
			t.Fatal(err)
		}
		before[p] = fi
	}

	savePRCache(PRCache{UpdatedAt: 200, PRs: []PRSnapshot{{Repo: "r1", Number: 2}}})
	savePresence(PresenceSnapshot{State: PresenceAway, UpdatedAt: 200})

	for _, p := range paths {
		after, err := os.Stat(p)
		if err != nil {
			t.Fatal(err)
		}
		if after.Mode().Perm() != 0o600 {
			t.Errorf("%s mode = %o, want 0600", p, after.Mode().Perm())
		}
		if os.SameFile(before[p], after) {
			t.Errorf("%s was overwritten in place instead of atomic replacement", p)
		}
	}
}

// CQH-010: HQ sensor & reliability hardening across prwatch, selfrotate, holdwatch,
// spinwatch, diskhygiene, and EnforceCommanderYield.
func TestCQH010HQSensorsAndYieldGuardHardening(t *testing.T) {
	t.Run("prwatch_merges_failed_repos_preserves_updated_at_and_bounds_context", func(t *testing.T) {
		prior := PRCache{
			UpdatedAt: 1000,
			PRs: []PRSnapshot{
				{Repo: "repo-a", Number: 10, CheckState: "PENDING"},
				{Repo: "repo-b", Number: 20, CheckState: "SUCCESS"},
			},
		}

		prevQuery := prWatchQueryFn
		t.Cleanup(func() { prWatchQueryFn = prevQuery })

		// Partial failure: repo-a succeeds, repo-b fails -> repo-b prior PR preserved, UpdatedAt advances.
		prWatchQueryFn = func(ctx context.Context, ghPath, repoDir string) ([]PRSnapshot, error) {
			if filepath.Base(repoDir) == "repo-a" {
				return []PRSnapshot{{Repo: "repo-a", Number: 10, CheckState: "SUCCESS"}}, nil
			}
			return nil, errors.New("gh network timeout")
		}
		merged, shouldSave := sweepPRCache(context.Background(), prior, "gh", []string{"/w/repo-a", "/w/repo-b"}, 2000)
		if !shouldSave || merged.UpdatedAt != 2000 || len(merged.PRs) != 2 {
			t.Fatalf("partial merge = (%+v, save=%v), want UpdatedAt=2000 len=2", merged, shouldSave)
		}
		foundA, foundB := false, false
		for _, pr := range merged.PRs {
			if pr.Repo == "repo-a" && pr.CheckState == "SUCCESS" {
				foundA = true
			}
			if pr.Repo == "repo-b" && pr.Number == 20 {
				foundB = true
			}
		}
		if !foundA || !foundB {
			t.Fatalf("expected fresh repo-a and preserved repo-b PRs, got %+v", merged.PRs)
		}

		// All failed (0 succeeded): must NOT advance UpdatedAt or clobber prior PRs.
		prWatchQueryFn = func(ctx context.Context, ghPath, repoDir string) ([]PRSnapshot, error) {
			return nil, errors.New("gh unavailable")
		}
		allFailed, shouldSave := sweepPRCache(context.Background(), prior, "gh", []string{"/w/repo-a", "/w/repo-b"}, 3000)
		if shouldSave || allFailed.UpdatedAt != 1000 || len(allFailed.PRs) != 2 {
			t.Fatalf("all-failed sweep = (%+v, save=%v), want preserved prior UpdatedAt=1000 save=false", allFailed, shouldSave)
		}

		// Canceled sweep context skips remaining queries without dropping prior cache.
		canceledCtx, cancel := context.WithCancel(context.Background())
		cancel()
		called := 0
		prWatchQueryFn = func(ctx context.Context, ghPath, repoDir string) ([]PRSnapshot, error) {
			called++
			return nil, ctx.Err()
		}
		timedOut, shouldSave := sweepPRCache(canceledCtx, prior, "gh", []string{"/w/repo-a"}, 4000)
		if called != 0 || shouldSave || timedOut.UpdatedAt != 1000 {
			t.Fatalf("canceled sweep: called=%d save=%v cache=%+v", called, shouldSave, timedOut)
		}
	})

	t.Run("selfrotate_updates_checked_at_when_codex_recovery_not_ready", func(t *testing.T) {
		t.Setenv("HOME", t.TempDir())
		oldFind, oldRef := selfRotateFindPane, selfRotateSessionRef
		t.Cleanup(func() {
			selfRotateFindPane, selfRotateSessionRef = oldFind, oldRef
		})

		refCalls := 0
		selfRotateFindPane = func() string { return "%hq" }
		selfRotateSessionRef = func(string) (string, string) {
			refCalls++
			return "codex", "unready-codex-session"
		}

		const base = int64(5000)
		selfRotateSensor(base)
		st := readRotateState()
		if st.CheckedAt != base {
			t.Fatalf("CheckedAt = %d, want %d after unready codex return", st.CheckedAt, base)
		}
		if st.Session != "" {
			t.Fatalf("unready codex session must not be adopted, got %q", st.Session)
		}

		// Subsequent slow ticks inside SelfRotateCheckSec must not re-probe.
		selfRotateSensor(base + 20)
		selfRotateSensor(base + 40)
		if refCalls != 1 {
			t.Fatalf("refCalls = %d, want 1 (pacing gate should prevent per-tick storm)", refCalls)
		}
	})

	t.Run("holdwatch_pr_ci_continues_past_pending_match", func(t *testing.T) {
		env := HoldTriggerEnv{
			PRCache: PRCache{
				UpdatedAt: 1000,
				PRs: []PRSnapshot{
					{Repo: "repo-a", Number: 42, Branch: "feat/shared", CheckState: "PENDING"},
					{Repo: "repo-b", Number: 42, Branch: "feat/shared", CheckState: "SUCCESS"},
				},
			},
		}
		// Match by bare PR number across multiple repos.
		okNum, whyNum := EvaluateHoldTriggerPredicate(hqworkspace.GoalHold{
			Kind:          "external",
			TriggerKind:   hqworkspace.HoldTriggerPRCI,
			TriggerTarget: "42",
		}, env)
		if !okNum || whyNum == "" {
			t.Fatalf("HoldTriggerPRCI by number returned (%v, %q), want true for repo-b#42 SUCCESS", okNum, whyNum)
		}
		// Match by branch name across multiple repos.
		okBr, whyBr := EvaluateHoldTriggerPredicate(hqworkspace.GoalHold{
			Kind:          "external",
			TriggerKind:   hqworkspace.HoldTriggerPRCI,
			TriggerTarget: "feat/shared",
		}, env)
		if !okBr || whyBr == "" {
			t.Fatalf("HoldTriggerPRCI by branch returned (%v, %q), want true for repo-b#42 SUCCESS", okBr, whyBr)
		}
	})

	t.Run("spinwatch_unlocks_before_deliver_cleans_dead_marker_and_disk_hygiene_prunes", func(t *testing.T) {
		t.Setenv("HOME", t.TempDir())
		hqHome := state.HQHome()
		if err := os.MkdirAll(hqHome, 0o700); err != nil {
			t.Fatal(err)
		}

		// Reset spinwatch globals cleanly.
		spinWatchMu.Lock()
		spinWorkSince = map[string]int64{}
		spinWatchMu.Unlock()
		t.Cleanup(func() {
			spinWatchMu.Lock()
			spinWorkSince = map[string]int64{}
			spinWatchMu.Unlock()
		})

		// Seed a working pane and trigger escalation; verify spinWatchMu is NOT held during deliver.
		var deliveredMu sync.Mutex
		var delivered []string
		prevFindHQ := spinWatchFindHQ
		prevDeliver := spinWatchDeliver
		t.Cleanup(func() {
			spinWatchFindHQ = prevFindHQ
			spinWatchDeliver = prevDeliver
		})
		spinWatchFindHQ = func() string { return "%hq" }
		spinWatchDeliver = func(pane, msg string) {
			if !spinWatchMu.TryLock() {
				t.Errorf("spinWatchMu was still held during hqnudge.Deliver")
			} else {
				spinWatchMu.Unlock()
			}
			deliveredMu.Lock()
			delivered = append(delivered, msg)
			deliveredMu.Unlock()
		}

		// Mark %99 as working, trigger escalation past threshold (verifying unlock before deliver),
		// then drop %99 (dead pane) and verify its marker file is removed.
		spinWatchMu.Lock()
		spinWorkSince["%99"] = 1000
		spinWatchMu.Unlock()
		spinWatchSweep(1000+spinWatchThreshold+60, func() []radar.Pane {
			return []radar.Pane{{PaneID: "%99", Loc: "dev:0.0", Status: "working"}}
		})
		if len(delivered) != 1 {
			t.Fatalf("expected 1 spinwatch escalation delivery, got %d", len(delivered))
		}
		if !state.Exists(spinWatchMarker("%99")) {
			t.Fatal("expected spinwatch dedup marker after escalation")
		}
		// Dead-pane sweep: %99 is absent from live panes -> marker must be removed.
		spinWatchSweep(1000+spinWatchThreshold+120, func() []radar.Pane { return nil })
		if state.Exists(spinWatchMarker("%99")) {
			t.Fatal("dead pane spinwatch marker was not removed on cleanup")
		}

		// Verify unlock-before-deliver when an HQ pane is resolvable via fake pane?
		// Directly verify diskHygieneSweep prunes stale spinwatch, gitwatch seen-*, and prwatch seen-*
		// while preserving active last-run and cache.json files.
		now := time.Unix(1_800_000_000, 0)
		oldTime := now.Add(-(markerMaxAge + 24*time.Hour))
		files := map[string]bool{
			state.StorePath("spinwatch", "%dead"):    true,  // should be pruned
			state.StorePath("spinwatch", "%live"):    false, // live pane kept
			state.StorePath("gitwatch", "seen-old"):  true,  // should be pruned
			state.StorePath("gitwatch", "last-run"):  false, // preserved
			state.StorePath("prwatch", "seen-old"):   true,  // should be pruned
			state.StorePath("prwatch", "last-run"):   false, // preserved
			state.StorePath("prwatch", "cache.json"): false, // preserved
		}
		for p := range files {
			if err := state.WritePrivateFile(p, []byte("1")); err != nil {
				t.Fatal(err)
			}
			if err := os.Chtimes(p, oldTime, oldTime); err != nil {
				t.Fatal(err)
			}
		}
		prevLive := livePanes
		t.Cleanup(func() { livePanes = prevLive })
		livePanes = func() (map[string]bool, bool) {
			return map[string]bool{"%live": true}, true
		}

		diskHygieneSweep(now.Unix())

		for p, wantRemoved := range files {
			_, err := os.Stat(p)
			removed := os.IsNotExist(err)
			if removed != wantRemoved {
				t.Errorf("diskHygieneSweep(%s): removed=%v, want %v (err=%v)", p, removed, wantRemoved, err)
			}
		}
	})

	t.Run("enforce_commander_yield_acquires_lease_before_snap_and_fails_closed_on_error", func(t *testing.T) {
		t.Setenv("HOME", t.TempDir())
		repo := t.TempDir()
		now := int64(1_800_000_000)

		// 1. Lease must already be held when snapFn executes.
		leaseWasHeldInSnap := false
		verdict, rel := EnforceCommanderYield(YieldRequest{
			TargetPane:    "%12",
			TargetSession: "dev",
			ObservedSeq:   10,
			PlannedAt:     now - 1,
			Now:           now,
		}, repo, "feat/y", "send", func(paneID, sessionName string, observedSeq int64) YieldSnapshot {
			leaseWasHeldInSnap = IsActionLeaseHeld(repo, "feat/y", "send")
			return YieldSnapshot{ComposerClear: true}
		})
		defer rel()
		if verdict.Yield {
			t.Fatalf("expected pass, got yield %+v", verdict)
		}
		if !leaseWasHeldInSnap {
			t.Fatal("expected action lease to be acquired BEFORE snapFn ran")
		}
		rel()

		// 2. Non-nil lease error (other than ErrActionLeaseHeld) must fail closed and not run snapFn.
		prevAcquire := acquireActionLeaseFn
		t.Cleanup(func() { acquireActionLeaseFn = prevAcquire })
		acquireActionLeaseFn = func(repoRoot, branch, actionKind string, ttlSec int64) (*ActionLease, error) {
			return nil, errors.New("lock dir permission denied")
		}
		snapCalled := false
		verdictErr, relErr := EnforceCommanderYield(YieldRequest{
			TargetPane:    "%12",
			TargetSession: "dev",
			ObservedSeq:   10,
			PlannedAt:     now - 1,
			Now:           now,
		}, repo, "feat/y", "send", func(paneID, sessionName string, observedSeq int64) YieldSnapshot {
			snapCalled = true
			return YieldSnapshot{ComposerClear: true}
		})
		relErr()
		if !verdictErr.Yield || verdictErr.Reason != "action-lease-error" {
			t.Fatalf("expected fail-closed action-lease-error yield, got %+v", verdictErr)
		}
		if snapCalled {
			t.Fatal("snapFn must not run when lease acquisition fails")
		}
	})
}
