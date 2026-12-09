package hq

import "testing"

func TestPHP3002_AnalyzeGitHygieneDetectsCollisionsUnpushedReclaimableAndDirtyIdle(t *testing.T) {
	now := int64(1_700_200_000)
	cfg := GitHygieneConfig{UnpushedThresholdSec: 24 * 3600, DirtyIdleThresholdSec: 24 * 3600}

	panes := []GitPaneState{
		{PaneID: "%1", RepoRoot: "/work/gtmux", Worktree: "/work/gtmux", Branch: "feat/a", Dirty: false, LastActivityAt: now - 60},
		{PaneID: "%2", RepoRoot: "/work/gtmux", Worktree: "/work/gtmux", Branch: "feat/a", Dirty: false, LastActivityAt: now - 120},
		{PaneID: "%3", RepoRoot: "/work/api", Worktree: "/work/api-wt1", Branch: "feat/old", IsLinkedWorktree: true, Dirty: false, MergedIntoBase: true, LastActivityAt: now - 300},
		{PaneID: "%4", RepoRoot: "/work/web", Worktree: "/work/web", Branch: "fix/unpushed", UnpushedCount: 3, OldestUnpushedAt: now - 30*3600, LastActivityAt: now - 100},
		{PaneID: "%5", RepoRoot: "/work/mobile", Worktree: "/work/mobile", Branch: "wip/dirty", Dirty: true, LastActivityAt: now - 48*3600},
		{PaneID: "%6", RepoRoot: "/work/clean", Worktree: "/work/clean", Branch: "main", Dirty: false, LastActivityAt: now - 10},
	}

	got := AnalyzeGitHygiene(panes, cfg, now)
	kinds := map[string]int{}
	for _, f := range got {
		kinds[f.Kind]++
	}
	for _, want := range []string{"branch-collision", "reclaimable-worktree", "unpushed-commits", "dirty-idle"} {
		if kinds[want] != 1 {
			t.Fatalf("expected 1 %s finding, got %d (all=%+v)", want, kinds[want], got)
		}
	}
}
