package hq

import (
	"context"
	"errors"
	"testing"

	"github.com/chenchaoyi/gtmux/internal/hqworkspace"
)

func TestPHP3003_PRWatchClassificationCacheRoundTripAndOptInGuard(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	now := int64(1_700_100_000)

	// Cache round-trip.
	want := PRCache{
		UpdatedAt: now,
		PRs: []PRSnapshot{
			{Repo: "gtmux", Number: 2100, Branch: "feat/green", CheckState: "SUCCESS", Mergeable: "MERGEABLE", UpdatedAt: now - 7200},
			{Repo: "gtmux", Number: 2101, Branch: "feat/fail-orphan", CheckState: "FAILURE", UpdatedAt: now - 600},
			{Repo: "gtmux", Number: 2102, Branch: "feat/fail-active", CheckState: "FAILURE", UpdatedAt: now - 600},
			{Repo: "gtmux", Number: 2103, Branch: "feat/review-orphan", CheckState: "SUCCESS", ReviewDecision: "CHANGES_REQUESTED", UpdatedAt: now - 600},
		},
	}
	savePRCache(want)
	loaded := LoadPRCache()
	if loaded.UpdatedAt != now || len(loaded.PRs) != 4 {
		t.Fatalf("PRCache round-trip mismatch: %+v", loaded)
	}

	active := map[string]bool{"feat/fail-active": true}
	findings := AnalyzePRSnapshots(loaded.PRs, active, now)
	kinds := map[string]int{}
	for _, f := range findings {
		kinds[f.Kind]++
	}
	if kinds["ci-green-unmerged"] != 1 || kinds["ci-failed-orphan"] != 1 || kinds["review-pending"] != 1 {
		t.Fatalf("unexpected PR findings: %+v", findings)
	}
}

func TestR3H006_PRCacheClearsEmptySkipsFailedSweepAndExpiresHoldTriggers(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	now := int64(1_700_200_000)

	// 1. Empty repoDirs clears a non-empty prior cache, and no-ops when already empty.
	priorNonEmpty := PRCache{
		UpdatedAt: now - 600,
		PRs:       []PRSnapshot{{Repo: "gtmux", Number: 42, Branch: "feat/old", CheckState: "SUCCESS", UpdatedAt: now - 7200}},
	}
	cleared, shouldSave := sweepPRCache(context.Background(), priorNonEmpty, "gh", nil, now)
	if !shouldSave || len(cleared.PRs) != 0 || cleared.UpdatedAt != 0 {
		t.Fatalf("empty repoDirs with non-empty prior = (%+v, save=%v), want empty cache with save=true", cleared, shouldSave)
	}
	noopCache, shouldSave := sweepPRCache(context.Background(), PRCache{}, "gh", nil, now)
	if shouldSave || len(noopCache.PRs) != 0 {
		t.Fatalf("empty repoDirs with empty prior = (%+v, save=%v), want save=false", noopCache, shouldSave)
	}

	// 2. When gh fails for all repos (succeeded == 0), sweepPRCache reports shouldSave=false
	// so prWatchSweep skips AnalyzePRSnapshots and waking.
	prevQuery := prWatchQueryFn
	t.Cleanup(func() { prWatchQueryFn = prevQuery })
	prWatchQueryFn = func(ctx context.Context, ghPath, repoDir string) ([]PRSnapshot, error) {
		return nil, errors.New("gh auth expired")
	}
	kept, shouldSave := sweepPRCache(context.Background(), priorNonEmpty, "gh", []string{"/w/gtmux"}, now)
	if shouldSave || len(kept.PRs) != 1 {
		t.Fatalf("failed gh sweep = (%+v, save=%v), want prior kept with save=false", kept, shouldSave)
	}

	// 3. Stale PRCache older than DefaultPRCacheTTLSec does not fire HoldTriggerPRCI.
	hold := hqworkspace.GoalHold{
		Kind:          "external",
		TriggerKind:   hqworkspace.HoldTriggerPRCI,
		TriggerTarget: "gtmux#42",
	}
	staleEnv := HoldTriggerEnv{
		Now: now,
		PRCache: PRCache{
			UpdatedAt: now - DefaultPRCacheTTLSec - 60,
			PRs:       []PRSnapshot{{Repo: "gtmux", Number: 42, Branch: "feat/old", CheckState: "SUCCESS"}},
		},
	}
	if ok, why := EvaluateHoldTriggerPredicate(hold, staleEnv); ok {
		t.Fatalf("expired PRCache spuriously fired HoldTriggerPRCI (%s)", why)
	}

	// Fresh cache with an individually stale carried-over PR entry also expires.
	mixedEnv := HoldTriggerEnv{
		Now: now,
		PRCache: PRCache{
			UpdatedAt: now - 30,
			PRs: []PRSnapshot{
				{Repo: "gtmux", Number: 42, Branch: "feat/old", CheckState: "SUCCESS", FetchedAt: now - DefaultPRCacheTTLSec - 60},
				{Repo: "gtmux", Number: 43, Branch: "feat/live", CheckState: "SUCCESS", FetchedAt: now - 30},
			},
		},
	}
	if ok, why := EvaluateHoldTriggerPredicate(hold, mixedEnv); ok {
		t.Fatalf("stale PRSnapshot entry spuriously fired HoldTriggerPRCI (%s)", why)
	}
	freshHold := hold
	freshHold.TriggerTarget = "gtmux#43"
	if ok, _ := EvaluateHoldTriggerPredicate(freshHold, mixedEnv); !ok {
		t.Fatal("fresh PRSnapshot entry failed to fire HoldTriggerPRCI")
	}
}
