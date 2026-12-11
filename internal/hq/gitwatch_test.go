package hq

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestPHP3002_AnalyzeGitHygieneDetectsCollisionsUnpushedReclaimableAndDirtyIdle(t *testing.T) {
	now := int64(1_700_200_000)
	cfg := GitHygieneConfig{UnpushedThresholdSec: 24 * 3600, DirtyIdleThresholdSec: 24 * 3600}

	panes := []GitPaneState{
		{PaneID: "%1", Agent: "Claude Code", RepoRoot: "/work/gtmux", Worktree: "/work/gtmux", Branch: "feat/a", Dirty: false, LastActivityAt: now - 60},
		{PaneID: "%2", Agent: "Codex", RepoRoot: "/work/gtmux", Worktree: "/work/gtmux", Branch: "feat/a", Dirty: false, LastActivityAt: now - 120},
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

func TestR3H006_GitWatchAgentOnlyCollisionAndFreshWorktreeGate(t *testing.T) {
	now := int64(1_700_200_000)
	cfg := GitHygieneConfig{
		UnpushedThresholdSec:  24 * 3600,
		DirtyIdleThresholdSec: 24 * 3600,
		ReclaimableGraceSec:   3600,
	}

	// 1. Plain shell panes (Agent == "") do NOT trigger branch-collision with an agent pane or each other.
	// 2. Freshly created linked worktrees (AtBaseTip, WorktreeCreatedAt < 1h, or active working pane)
	// do NOT trigger reclaimable-worktree; an old idle diverged+merged worktree DOES.
	panes := []GitPaneState{
		// One agent + one plain shell on same branch -> NO branch-collision.
		{PaneID: "%1", Agent: "Claude Code", RepoRoot: "/work/app", Worktree: "/work/app", Branch: "feat/shared"},
		{PaneID: "%2", Agent: "", RepoRoot: "/work/app", Worktree: "/work/app", Branch: "feat/shared"},
		// Two plain shells on same branch -> NO branch-collision.
		{PaneID: "%3", Agent: "", RepoRoot: "/work/lib", Worktree: "/work/lib", Branch: "main"},
		{PaneID: "%4", Agent: "", RepoRoot: "/work/lib", Worktree: "/work/lib", Branch: "main"},
		// Fresh clean linked worktree at base tip (0 divergence) -> NOT reclaimable.
		{PaneID: "%5", Agent: "Codex", PaneStatus: "idle", RepoRoot: "/work/api", Worktree: "/work/api-wt-tip", Branch: "feat/fresh-tip", IsLinkedWorktree: true, MergedIntoBase: true, AtBaseTip: true, WorktreeCreatedAt: now - 7200},
		// Recently created (<1h) linked worktree -> NOT reclaimable.
		{PaneID: "%6", Agent: "Codex", PaneStatus: "idle", RepoRoot: "/work/api", Worktree: "/work/api-wt-new", Branch: "feat/fresh-age", IsLinkedWorktree: true, MergedIntoBase: true, AtBaseTip: false, WorktreeCreatedAt: now - 600},
		// Active working pane in merged worktree -> NOT reclaimable.
		{PaneID: "%7", Agent: "Claude Code", PaneStatus: "working", RepoRoot: "/work/api", Worktree: "/work/api-wt-busy", Branch: "feat/busy", IsLinkedWorktree: true, MergedIntoBase: true, AtBaseTip: false, WorktreeCreatedAt: now - 7200},
		// Genuine old idle merged worktree -> YES reclaimable.
		{PaneID: "%8", Agent: "Claude Code", PaneStatus: "idle", RepoRoot: "/work/api", Worktree: "/work/api-wt-done", Branch: "feat/merged-done", IsLinkedWorktree: true, MergedIntoBase: true, AtBaseTip: false, WorktreeCreatedAt: now - 7200},
	}

	got := AnalyzeGitHygiene(panes, cfg, now)
	if len(got) != 1 || got[0].Kind != "reclaimable-worktree" || got[0].Branch != "feat/merged-done" {
		t.Fatalf("expected only reclaimable-worktree for feat/merged-done, got %+v", got)
	}

	// 3. Real local git repo check: a brand-new linked worktree at main tip reports AtBaseTip=true & createdAt>0.
	if _, err := exec.LookPath("git"); err != nil {
		return
	}
	tmp := t.TempDir()
	mainDir := filepath.Join(tmp, "repo")
	wtDir := filepath.Join(tmp, "wt-fresh")
	runGit := func(dir string, args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=test@example.com",
			"GIT_COMMITTER_NAME=test", "GIT_COMMITTER_EMAIL=test@example.com",
		)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, out)
		}
	}
	if err := os.MkdirAll(mainDir, 0o755); err != nil {
		t.Fatal(err)
	}
	runGit(mainDir, "init", "-b", "main")
	if err := os.WriteFile(filepath.Join(mainDir, "README.md"), []byte("hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(mainDir, "add", "README.md")
	runGit(mainDir, "commit", "-m", "init")
	runGit(mainDir, "worktree", "add", "-b", "feat/fresh", wtDir, "main")

	dirty, _, _, merged, atBaseTip, createdAt := inspectLocalGitWorktree(wtDir, "feat/fresh", true)
	if dirty || !merged || !atBaseTip || createdAt <= 0 {
		t.Fatalf("inspectLocalGitWorktree(fresh) = (dirty=%v merged=%v atBaseTip=%v createdAt=%d), want (false, true, true, >0)",
			dirty, merged, atBaseTip, createdAt)
	}
	freshFindings := AnalyzeGitHygiene([]GitPaneState{{
		PaneID: "%9", Agent: "Claude Code", PaneStatus: "idle",
		RepoRoot: mainDir, Worktree: wtDir, Branch: "feat/fresh",
		IsLinkedWorktree: true, Dirty: dirty, MergedIntoBase: merged,
		AtBaseTip: atBaseTip, WorktreeCreatedAt: createdAt,
	}}, cfg, createdAt+7200)
	if len(freshFindings) != 0 {
		t.Fatalf("fresh linked worktree at base tip must not emit findings: %+v", freshFindings)
	}
}
