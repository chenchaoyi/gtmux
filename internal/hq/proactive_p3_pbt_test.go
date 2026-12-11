package hq

import (
	"reflect"
	"testing"

	"pgregory.net/rapid"
)

func TestPBT026_Phase3OffPaneRadarAndConditionalHoldInvariants(t *testing.T) {
	t.Run("AnalyzeGitHygiene is permutation-invariant and emits unique keys", func(t *testing.T) {
		rapid.Check(t, func(rt *rapid.T) {
			now := int64(1_700_500_000)
			n := rapid.IntRange(1, 10).Draw(rt, "n")
			panes := make([]GitPaneState, n)
			for i := 0; i < n; i++ {
				repo := rapid.SampledFrom([]string{"/work/alpha", "/work/beta", "/work/gamma"}).Draw(rt, "repo")
				branch := rapid.SampledFrom([]string{"main", "feat/x", "fix/y", ""}).Draw(rt, "branch")
				linked := rapid.Bool().Draw(rt, "linked")
				wt := repo
				if linked {
					wt = repo + "-wt-" + rapid.SampledFrom([]string{"1", "2"}).Draw(rt, "wtid")
				}
				dirty := rapid.Bool().Draw(rt, "dirty")
				unpushed := rapid.IntRange(0, 5).Draw(rt, "unpushed")
				age := rapid.Int64Range(0, 48*3600).Draw(rt, "age")
				panes[i] = GitPaneState{
					PaneID:            "%" + rapid.SampledFrom([]string{"1", "2", "3", "4", "5", "6"}).Draw(rt, "pid"),
					Agent:             rapid.SampledFrom([]string{"", "Claude Code", "Codex"}).Draw(rt, "agent"),
					PaneStatus:        rapid.SampledFrom([]string{"", "idle", "working", "waiting"}).Draw(rt, "status"),
					RepoRoot:          repo,
					Worktree:          wt,
					Branch:            branch,
					IsLinkedWorktree:  linked,
					Dirty:             dirty,
					UnpushedCount:     unpushed,
					OldestUnpushedAt:  now - age,
					MergedIntoBase:    rapid.Bool().Draw(rt, "merged"),
					AtBaseTip:         rapid.Bool().Draw(rt, "atBaseTip"),
					WorktreeCreatedAt: now - rapid.Int64Range(0, 4*3600).Draw(rt, "createdAge"),
					LastActivityAt:    now - rapid.Int64Range(0, 48*3600).Draw(rt, "actAge"),
				}
			}
			cfg := GitHygieneConfig{}
			base := AnalyzeGitHygiene(panes, cfg, now)
			// Verify unique keys.
			seen := map[string]bool{}
			for _, f := range base {
				if seen[f.Key] {
					rt.Fatalf("duplicate git finding key %q", f.Key)
				}
				seen[f.Key] = true
			}
			// Reverse permutation must match base findings identically.
			rev := make([]GitPaneState, len(panes))
			for i := range panes {
				rev[len(panes)-1-i] = panes[i]
			}
			gotRev := AnalyzeGitHygiene(rev, cfg, now)
			if !reflect.DeepEqual(base, gotRev) {
				rt.Fatalf("permutation broke AnalyzeGitHygiene:\nbase=%+v\nrev=%+v", base, gotRev)
			}
		})
	})

	t.Run("AnalyzePRSnapshots suppresses orphan failure and review-pending when branch has an active worker", func(t *testing.T) {
		rapid.Check(t, func(rt *rapid.T) {
			now := int64(1_700_500_000)
			branch := "feat/" + rapid.StringMatching(`[a-z]{3,8}`).Draw(rt, "branch")
			check := rapid.SampledFrom([]string{"SUCCESS", "FAILURE", "ERROR", "PENDING"}).Draw(rt, "check")
			review := rapid.SampledFrom([]string{"APPROVED", "CHANGES_REQUESTED", ""}).Draw(rt, "review")
			active := rapid.Bool().Draw(rt, "active")

			prs := []PRSnapshot{{
				Repo:           "gtmux",
				Number:         rapid.IntRange(1, 5000).Draw(rt, "num"),
				Branch:         branch,
				CheckState:     check,
				ReviewDecision: review,
				Mergeable:      "MERGEABLE",
				UpdatedAt:      now - 7200,
			}}
			activeMap := map[string]bool{}
			if active {
				activeMap[branch] = true
			}
			findings := AnalyzePRSnapshots(prs, activeMap, now)
			for _, f := range findings {
				if active && (f.Kind == "ci-failed-orphan" || f.Kind == "review-pending") {
					rt.Fatalf("active branch %q emitted %s", branch, f.Kind)
				}
			}
		})
	})
}
