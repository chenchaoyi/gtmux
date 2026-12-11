package hq

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/chenchaoyi/gtmux/internal/dispatch"
	"github.com/chenchaoyi/gtmux/internal/hqpane"
	"github.com/chenchaoyi/gtmux/internal/hqsurface"
	"github.com/chenchaoyi/gtmux/internal/hqwake"
	"github.com/chenchaoyi/gtmux/internal/radar"
	"github.com/chenchaoyi/gtmux/internal/state"
)

// GitHygieneConfig configures offline local Git hygiene analysis.
type GitHygieneConfig struct {
	UnpushedThresholdSec  int64 // default 24h
	DirtyIdleThresholdSec int64 // default 24h
	ReclaimableGraceSec   int64 // default 1h; freshly created worktrees within this window are not flagged
}

func (c GitHygieneConfig) normalized() GitHygieneConfig {
	if c.UnpushedThresholdSec <= 0 {
		c.UnpushedThresholdSec = 24 * 3600
	}
	if c.DirtyIdleThresholdSec <= 0 {
		c.DirtyIdleThresholdSec = 24 * 3600
	}
	if c.ReclaimableGraceSec <= 0 {
		c.ReclaimableGraceSec = 3600
	}
	return c
}

// GitPaneState is a normalized snapshot of one live pane's local Git context.
type GitPaneState struct {
	PaneID            string
	Loc               string
	Agent             string // agent display name ("" for plain non-agent shell panes)
	PaneStatus        string // live radar status when known: working | waiting | idle | running | ""
	RepoRoot          string // canonical main repository path
	Worktree          string // canonical worktree path
	Branch            string // current branch name ("" if detached)
	IsLinkedWorktree  bool
	Dirty             bool
	UnpushedCount     int
	OldestUnpushedAt  int64 // unix seconds of oldest unpushed commit (0 if none)
	MergedIntoBase    bool  // true if branch is locally merged into base
	AtBaseTip         bool  // true if HEAD equals the base ref (no branch divergence yet)
	WorktreeCreatedAt int64 // unix seconds when the worktree was created (0 if unknown)
	LastActivityAt    int64 // unix seconds of last pane activity/view (0 if unknown)
}

// GitHygieneFinding is one deterministic offline Git hygiene or conflict finding.
type GitHygieneFinding struct {
	Key     string // stable dedup key
	Kind    string // branch-collision | unpushed-commits | reclaimable-worktree | dirty-idle
	Repo    string
	Branch  string
	Panes   []string
	Summary string
}

// AnalyzeGitHygiene inspects active pane Git states purely and deterministically
// with zero I/O or network calls. Output is sorted deterministically and invariant
// under arbitrary input permutations.
func AnalyzeGitHygiene(panes []GitPaneState, cfg GitHygieneConfig, now int64) []GitHygieneFinding {
	cfg = cfg.normalized()
	var findings []GitHygieneFinding

	type repoBranch struct {
		repo   string
		branch string
	}
	byRepoBranch := map[repoBranch][]string{}
	byWorktree := map[string]GitPaneState{}
	wtMaxActivity := map[string]int64{}
	wtActivePane := map[string]bool{}

	for _, p := range panes {
		repo := filepath.Clean(strings.TrimSpace(p.RepoRoot))
		wt := filepath.Clean(strings.TrimSpace(p.Worktree))
		br := strings.TrimSpace(p.Branch)
		if repo == "" || repo == "." {
			continue
		}
		if wt == "" || wt == "." {
			wt = repo
		}
		// Only agent panes participate in branch-collision detection; plain shell panes
		// viewing the same checkout (e.g. git status or test runner) are normal workflow.
		if strings.TrimSpace(p.Agent) != "" && br != "" && br != "HEAD" && p.PaneID != "" {
			k := repoBranch{repo: repo, branch: br}
			byRepoBranch[k] = append(byRepoBranch[k], p.PaneID)
		}
		if p.PaneStatus == "working" || p.PaneStatus == "waiting" || p.PaneStatus == "running" {
			wtActivePane[wt] = true
		}
		prev, exists := byWorktree[wt]
		if !exists {
			p.RepoRoot = repo
			p.Worktree = wt
			p.Branch = br
			byWorktree[wt] = p
		} else {
			// Order-independent associative merge for the same worktree:
			// conservative on Dirty (OR), AtBaseTip (OR), and MergedIntoBase (AND),
			// max on UnpushedCount/WorktreeCreatedAt, oldest non-zero OldestUnpushedAt,
			// and lexicographically smallest PaneID/Branch.
			prev.Dirty = prev.Dirty || p.Dirty
			prev.IsLinkedWorktree = prev.IsLinkedWorktree || p.IsLinkedWorktree
			prev.MergedIntoBase = prev.MergedIntoBase && p.MergedIntoBase
			prev.AtBaseTip = prev.AtBaseTip || p.AtBaseTip
			if p.WorktreeCreatedAt > prev.WorktreeCreatedAt {
				prev.WorktreeCreatedAt = p.WorktreeCreatedAt
			}
			if p.UnpushedCount > prev.UnpushedCount {
				prev.UnpushedCount = p.UnpushedCount
			}
			if p.OldestUnpushedAt > 0 && (prev.OldestUnpushedAt == 0 || p.OldestUnpushedAt < prev.OldestUnpushedAt) {
				prev.OldestUnpushedAt = p.OldestUnpushedAt
			}
			if p.PaneID < prev.PaneID {
				prev.PaneID = p.PaneID
			}
			if prev.Branch == "" || (br != "" && br < prev.Branch) {
				prev.Branch = br
			}
			byWorktree[wt] = prev
		}
		if p.LastActivityAt > wtMaxActivity[wt] {
			wtMaxActivity[wt] = p.LastActivityAt
		}
	}

	// 1. Dual-pane same-repo same-branch collision.
	for rb, paneList := range byRepoBranch {
		unique := dedupSortedStrings(paneList)
		if len(unique) < 2 {
			continue
		}
		repoName := filepath.Base(rb.repo)
		findings = append(findings, GitHygieneFinding{
			Key:     gitFindingKey("branch-collision", rb.repo, rb.branch),
			Kind:    "branch-collision",
			Repo:    repoName,
			Branch:  rb.branch,
			Panes:   unique,
			Summary: fmt.Sprintf("%s@%s shared by %s", repoName, rb.branch, strings.Join(unique, ",")),
		})
	}

	// 2. Per-worktree findings: unpushed commits, reclaimable merged worktree, dirty idle.
	for wt, st := range byWorktree {
		repoName := filepath.Base(st.RepoRoot)
		if st.UnpushedCount > 0 && st.OldestUnpushedAt > 0 && now-st.OldestUnpushedAt >= cfg.UnpushedThresholdSec {
			findings = append(findings, GitHygieneFinding{
				Key:     gitFindingKey("unpushed-commits", wt, st.Branch),
				Kind:    "unpushed-commits",
				Repo:    repoName,
				Branch:  st.Branch,
				Summary: fmt.Sprintf("%s@%s has %d unpushed commit(s) >%dh", repoName, st.Branch, st.UnpushedCount, cfg.UnpushedThresholdSec/3600),
			})
		}
		recentlyCreated := st.WorktreeCreatedAt > 0 && now >= st.WorktreeCreatedAt && now-st.WorktreeCreatedAt < cfg.ReclaimableGraceSec
		if st.IsLinkedWorktree && !st.Dirty && st.MergedIntoBase && st.Branch != "" &&
			!st.AtBaseTip && !wtActivePane[wt] && !recentlyCreated {
			findings = append(findings, GitHygieneFinding{
				Key:     gitFindingKey("reclaimable-worktree", wt, st.Branch),
				Kind:    "reclaimable-worktree",
				Repo:    repoName,
				Branch:  st.Branch,
				Summary: fmt.Sprintf("reclaimable merged worktree %s (%s)", filepath.Base(wt), st.Branch),
			})
		}
		lastAct := wtMaxActivity[wt]
		if st.Dirty && lastAct > 0 && now-lastAct >= cfg.DirtyIdleThresholdSec {
			findings = append(findings, GitHygieneFinding{
				Key:     gitFindingKey("dirty-idle", wt, st.Branch),
				Kind:    "dirty-idle",
				Repo:    repoName,
				Branch:  st.Branch,
				Summary: fmt.Sprintf("dirty idle worktree %s (%s)", filepath.Base(wt), st.Branch),
			})
		}
	}

	sort.Slice(findings, func(i, j int) bool {
		if findings[i].Kind != findings[j].Kind {
			return findings[i].Kind < findings[j].Kind
		}
		return findings[i].Key < findings[j].Key
	})
	return findings
}

func gitFindingKey(kind, path, branch string) string {
	sum := sha256.Sum256([]byte(kind + "\x00" + path + "\x00" + branch))
	return kind + "-" + hex.EncodeToString(sum[:6])
}

func dedupSortedStrings(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	cp := append([]string(nil), in...)
	sort.Strings(cp)
	out := cp[:0]
	for _, s := range cp {
		if len(out) == 0 || out[len(out)-1] != s {
			out = append(out, s)
		}
	}
	return out
}

func runLocalGit(dir string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
	out, err := cmd.Output()
	return strings.TrimSpace(string(out)), err
}

// inspectLocalGitWorktree reads purely local Git metadata (zero network, zero gh).
func inspectLocalGitWorktree(wt, branch string, isLinked bool) (dirty bool, unpushed int, oldestUnpushed int64, merged, atBaseTip bool, createdAt int64) {
	if d, err := dispatch.WorktreeDirty(wt); err == nil {
		dirty = d
	}
	if cntOut, err := runLocalGit(wt, "rev-list", "--count", "@{u}..HEAD"); err == nil {
		if n, parseErr := strconv.Atoi(cntOut); parseErr == nil && n > 0 {
			unpushed = n
			if tsOut, err2 := runLocalGit(wt, "log", "--reverse", "-n", "1", "--format=%ct", "@{u}..HEAD"); err2 == nil {
				if ts, err3 := strconv.ParseInt(tsOut, 10, 64); err3 == nil && ts > 0 {
					oldestUnpushed = ts
				}
			}
		}
	}
	if isLinked && branch != "" && branch != "main" && branch != "master" {
		for _, base := range []string{"origin/main", "main", "origin/master", "master"} {
			baseSHA, err := runLocalGit(wt, "rev-parse", "--verify", "--quiet", base)
			if err != nil {
				continue
			}
			headSHA, headErr := runLocalGit(wt, "rev-parse", "--verify", "--quiet", "HEAD")
			if headErr == nil && headSHA != "" && headSHA == baseSHA {
				atBaseTip = true
			}
			if _, err := runLocalGit(wt, "merge-base", "--is-ancestor", "HEAD", base); err == nil {
				merged = true
			}
			break
		}
		if fi, err := os.Stat(filepath.Join(wt, ".git")); err == nil {
			createdAt = fi.ModTime().Unix()
		} else if fi, err := os.Stat(wt); err == nil {
			createdAt = fi.ModTime().Unix()
		}
	}
	return dirty, unpushed, oldestUnpushed, merged, atBaseTip, createdAt
}

const gitFindingDedupSec int64 = 24 * 3600

// gitWatchSweep runs in SlowTickEval at the configured interval (default 20m),
// performing purely offline read-only Git hygiene checks across active tmux panes.
func gitWatchSweep(now int64) {
	cfg := hqsurface.LoadProactive()
	if !cfg.GitWatchEnabled() || inStartupCooldown(now) || hqpane.Find() == "" {
		return
	}
	lastRunPath := state.StorePath("gitwatch", "last-run")
	if last := state.ReadInt64Marker(lastRunPath); last > 0 && now-last < cfg.GitIntervalSec() {
		return
	}
	_ = state.WriteInt64Marker(lastRunPath, now)

	hqHome := filepath.Clean(state.HQHome())
	if r, err := filepath.EvalSymlinks(hqHome); err == nil {
		hqHome = r
	}
	rows := radar.GatherPanes()
	agentStatus := map[string]string{}
	for _, a := range radar.CachedAgents() {
		if a.PaneID != "" {
			agentStatus[a.PaneID] = a.Status
		}
	}
	wtCache := map[string]GitPaneState{}
	var states []GitPaneState
	for _, row := range rows {
		if row.Cwd == "" || row.Role == "supervisor" {
			continue
		}
		wt, br, isLinked, ok := dispatch.WorktreeContext(row.Cwd)
		if !ok || wt == "" {
			continue
		}
		if r, err := filepath.EvalSymlinks(wt); err == nil {
			wt = r
		}
		if wt == hqHome || strings.HasPrefix(wt, hqHome+string(filepath.Separator)) {
			continue
		}
		mainRepo := dispatch.MainRepo(wt)
		if mainRepo == "" {
			mainRepo = wt
		}
		if r, err := filepath.EvalSymlinks(mainRepo); err == nil {
			mainRepo = r
		}
		st, cached := wtCache[wt]
		if !cached {
			dirty, unpushed, oldest, merged, atBaseTip, createdAt := inspectLocalGitWorktree(wt, br, isLinked)
			st = GitPaneState{
				RepoRoot:          mainRepo,
				Worktree:          wt,
				Branch:            br,
				IsLinkedWorktree:  isLinked,
				Dirty:             dirty,
				UnpushedCount:     unpushed,
				OldestUnpushedAt:  oldest,
				MergedIntoBase:    merged,
				AtBaseTip:         atBaseTip,
				WorktreeCreatedAt: createdAt,
			}
			wtCache[wt] = st
		}
		st.PaneID = row.PaneID
		st.Loc = row.Loc
		if row.Tier == "agent" {
			if row.Agent != "" {
				st.Agent = row.Agent
			} else {
				st.Agent = "agent"
			}
		} else {
			st.Agent = ""
		}
		st.PaneStatus = agentStatus[row.PaneID]
		st.LastActivityAt = row.ViewedAt
		states = append(states, st)
	}

	findings := AnalyzeGitHygiene(states, GitHygieneConfig{
		UnpushedThresholdSec:  cfg.GitUnpushedSec(),
		DirtyIdleThresholdSec: cfg.GitUnpushedSec(),
	}, now)
	if len(findings) == 0 {
		return
	}
	var fresh []GitHygieneFinding
	for _, f := range findings {
		mp := state.StorePath("gitwatch", "seen-"+f.Key)
		if prev := state.ReadInt64Marker(mp); prev > 0 && now-prev < gitFindingDedupSec {
			continue
		}
		_ = state.WriteInt64Marker(mp, now)
		fresh = append(fresh, f)
	}
	if len(fresh) == 0 {
		return
	}
	var summaries []string
	for i, f := range fresh {
		if i >= 4 {
			summaries = append(summaries, fmt.Sprintf("+%d more", len(fresh)-i))
			break
		}
		summaries = append(summaries, f.Summary)
	}
	nudgeHQPane(hqwake.Line(hqwake.ClassGitHygiene, fmt.Sprintf("%d finding(s)", len(fresh)), strings.Join(summaries, " · ")), "")
}
