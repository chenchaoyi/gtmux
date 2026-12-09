package hq

import "testing"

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
