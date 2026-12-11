package hq

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/chenchaoyi/gtmux/internal/dispatch"
	"github.com/chenchaoyi/gtmux/internal/hqpane"
	"github.com/chenchaoyi/gtmux/internal/hqsurface"
	"github.com/chenchaoyi/gtmux/internal/hqwake"
	"github.com/chenchaoyi/gtmux/internal/radar"
	"github.com/chenchaoyi/gtmux/internal/state"
	"github.com/chenchaoyi/gtmux/internal/toolpath"
)

// PRSnapshot is one cached open pull request entry produced by the opt-in `gh` probe.
type PRSnapshot struct {
	Repo           string `json:"repo"`
	Number         int    `json:"number"`
	Title          string `json:"title"`
	URL            string `json:"url,omitempty"`
	Branch         string `json:"branch"`
	CheckState     string `json:"check_state"`     // SUCCESS | FAILURE | PENDING | ""
	ReviewDecision string `json:"review_decision"` // APPROVED | CHANGES_REQUESTED | REVIEW_REQUIRED | ""
	Mergeable      string `json:"mergeable"`       // MERGEABLE | CONFLICTING | UNKNOWN | ""
	UpdatedAt      int64  `json:"updated_at"`
	FetchedAt      int64  `json:"fetched_at,omitempty"` // unix seconds when gtmux last polled this PR
}

// PRCache stores the latest cached PR snapshots on disk for both wake diffing and
// conditional GoalHold (`on_pr_ci`) evaluation.
type PRCache struct {
	UpdatedAt int64        `json:"updated_at"`
	PRs       []PRSnapshot `json:"prs"`
}

// PRFinding is one actionable finding derived from cached PR snapshots.
type PRFinding struct {
	Key     string
	Kind    string // ci-green-unmerged | ci-failed-orphan | review-pending
	Repo    string
	Number  int
	Branch  string
	Summary string
}

const (
	prGreenGraceSec int64 = 3600
	prDedupSec      int64 = 24 * 3600
	// DefaultPRCacheTTLSec bounds how long cached PR snapshots remain eligible for
	// conditional GoalHold (`on_pr_ci`) evaluation and failed-repo carry-over.
	DefaultPRCacheTTLSec int64 = 2 * 3600
)

// FilterFreshPRCache returns only PR entries within ttlSec of now.
// When now <= 0, the cache is returned unchanged (preserves pure fixture tests without a clock).
func FilterFreshPRCache(c PRCache, now, ttlSec int64) PRCache {
	if now <= 0 {
		return c
	}
	if ttlSec <= 0 {
		ttlSec = DefaultPRCacheTTLSec
	}
	if c.UpdatedAt <= 0 || now-c.UpdatedAt > ttlSec {
		return PRCache{}
	}
	fresh := make([]PRSnapshot, 0, len(c.PRs))
	for _, pr := range c.PRs {
		fetchedAt := pr.FetchedAt
		if fetchedAt <= 0 {
			fetchedAt = c.UpdatedAt
		}
		if now-fetchedAt > ttlSec {
			continue
		}
		fresh = append(fresh, pr)
	}
	return PRCache{UpdatedAt: c.UpdatedAt, PRs: fresh}
}

// AnalyzePRSnapshots classifies cached PRs purely and deterministically.
// Active worker branches suppress orphan failure and review-pending alarms.
func AnalyzePRSnapshots(prs []PRSnapshot, activeBranches map[string]bool, now int64) []PRFinding {
	var out []PRFinding
	for _, pr := range prs {
		check := strings.ToUpper(strings.TrimSpace(pr.CheckState))
		rev := strings.ToUpper(strings.TrimSpace(pr.ReviewDecision))
		mergeable := strings.ToUpper(strings.TrimSpace(pr.Mergeable))
		active := activeBranches[pr.Branch] || activeBranches[pr.Repo+":"+pr.Branch]

		switch {
		case check == "SUCCESS" && mergeable != "CONFLICTING" && pr.UpdatedAt > 0 && now-pr.UpdatedAt >= prGreenGraceSec:
			out = append(out, PRFinding{
				Key:     fmt.Sprintf("green-%s-%d", pr.Repo, pr.Number),
				Kind:    "ci-green-unmerged",
				Repo:    pr.Repo,
				Number:  pr.Number,
				Branch:  pr.Branch,
				Summary: fmt.Sprintf("%s#%d CI green & unmerged (%s)", pr.Repo, pr.Number, pr.Branch),
			})
		case (check == "FAILURE" || check == "ERROR") && !active:
			out = append(out, PRFinding{
				Key:     fmt.Sprintf("fail-%s-%d", pr.Repo, pr.Number),
				Kind:    "ci-failed-orphan",
				Repo:    pr.Repo,
				Number:  pr.Number,
				Branch:  pr.Branch,
				Summary: fmt.Sprintf("%s#%d CI failed with no active worker (%s)", pr.Repo, pr.Number, pr.Branch),
			})
		case rev == "CHANGES_REQUESTED" && !active:
			out = append(out, PRFinding{
				Key:     fmt.Sprintf("review-%s-%d", pr.Repo, pr.Number),
				Kind:    "review-pending",
				Repo:    pr.Repo,
				Number:  pr.Number,
				Branch:  pr.Branch,
				Summary: fmt.Sprintf("%s#%d changes requested with no active worker", pr.Repo, pr.Number),
			})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Kind != out[j].Kind {
			return out[i].Kind < out[j].Kind
		}
		return out[i].Key < out[j].Key
	})
	return out
}

func prCachePath() string {
	return state.StorePath("prwatch", "cache.json")
}

// LoadPRCache reads the persisted PR/CI cache (empty cache if absent or unreadable).
func LoadPRCache() PRCache {
	b, err := os.ReadFile(prCachePath())
	if err != nil {
		return PRCache{}
	}
	var c PRCache
	if err := json.Unmarshal(b, &c); err != nil {
		return PRCache{}
	}
	return c
}

func savePRCache(c PRCache) {
	b, err := json.Marshal(c)
	if err != nil {
		return
	}
	_ = state.WritePrivateFile(prCachePath(), b)
}

type ghPRRow struct {
	Number            int    `json:"number"`
	Title             string `json:"title"`
	URL               string `json:"url"`
	HeadRefName       string `json:"headRefName"`
	ReviewDecision    string `json:"reviewDecision"`
	Mergeable         string `json:"mergeable"`
	UpdatedAt         string `json:"updatedAt"`
	StatusCheckRollup []struct {
		Conclusion string `json:"conclusion"`
		State      string `json:"state"`
		Status     string `json:"status"`
	} `json:"statusCheckRollup"`
}

func summarizeGHChecks(row ghPRRow) string {
	if len(row.StatusCheckRollup) == 0 {
		return ""
	}
	hasPending := false
	for _, c := range row.StatusCheckRollup {
		concl := strings.ToUpper(strings.TrimSpace(c.Conclusion))
		st := strings.ToUpper(strings.TrimSpace(c.State))
		status := strings.ToUpper(strings.TrimSpace(c.Status))
		if concl == "FAILURE" || concl == "TIMED_OUT" || concl == "CANCELLED" || st == "FAILURE" || st == "ERROR" {
			return "FAILURE"
		}
		if (concl == "" && status != "COMPLETED") || st == "PENDING" || st == "EXPECTED" {
			hasPending = true
		}
	}
	if hasPending {
		return "PENDING"
	}
	return "SUCCESS"
}

const prWatchSweepTimeout = 30 * time.Second

var prWatchQueryFn = queryGHOpenPRsCtx

func queryGHOpenPRsCtx(parent context.Context, ghPath, repoDir string) ([]PRSnapshot, error) {
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, ghPath, "pr", "list",
		"--author", "@me", "--state", "open", "--limit", "10",
		"--json", "number,title,url,headRefName,statusCheckRollup,reviewDecision,mergeable,updatedAt")
	cmd.Dir = repoDir
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	var rows []ghPRRow
	if err := json.Unmarshal(out, &rows); err != nil {
		return nil, err
	}
	repoName := filepath.Base(filepath.Clean(repoDir))
	res := make([]PRSnapshot, 0, len(rows))
	for _, r := range rows {
		var upd int64
		if t, err := time.Parse(time.RFC3339, r.UpdatedAt); err == nil {
			upd = t.Unix()
		}
		res = append(res, PRSnapshot{
			Repo:           repoName,
			Number:         r.Number,
			Title:          r.Title,
			URL:            r.URL,
			Branch:         r.HeadRefName,
			CheckState:     summarizeGHChecks(r),
			ReviewDecision: r.ReviewDecision,
			Mergeable:      r.Mergeable,
			UpdatedAt:      upd,
		})
	}
	return res, nil
}

// sweepPRCache queries each discovered repository under a bounded sweep context,
// merges prior cached PRs for any repository whose query failed or timed out
// (dropping entries older than DefaultPRCacheTTLSec), clears a non-empty cache when
// no repositories remain open, and avoids advancing UpdatedAt when zero repositories succeeded.
func sweepPRCache(ctx context.Context, prior PRCache, ghPath string, repoDirs []string, now int64) (PRCache, bool) {
	if len(repoDirs) == 0 {
		if len(prior.PRs) == 0 {
			return prior, false
		}
		return PRCache{}, true
	}
	var freshPRs []PRSnapshot
	succeededRepos := map[string]bool{}
	failedRepos := map[string]bool{}
	succeeded := 0
	for _, mainRepo := range repoDirs {
		repoName := filepath.Base(filepath.Clean(mainRepo))
		if ctx.Err() != nil {
			failedRepos[repoName] = true
			continue
		}
		prs, err := prWatchQueryFn(ctx, ghPath, mainRepo)
		if err != nil {
			failedRepos[repoName] = true
			continue
		}
		succeeded++
		succeededRepos[repoName] = true
		for i := range prs {
			if prs[i].FetchedAt <= 0 {
				prs[i].FetchedAt = now
			}
		}
		freshPRs = append(freshPRs, prs...)
	}
	if succeeded == 0 {
		return prior, false
	}
	merged := make([]PRSnapshot, 0, len(freshPRs)+len(prior.PRs))
	merged = append(merged, freshPRs...)
	for _, pr := range prior.PRs {
		if failedRepos[pr.Repo] && !succeededRepos[pr.Repo] {
			fetchedAt := pr.FetchedAt
			if fetchedAt <= 0 {
				fetchedAt = prior.UpdatedAt
			}
			if fetchedAt > 0 && now-fetchedAt > DefaultPRCacheTTLSec {
				continue
			}
			if pr.FetchedAt <= 0 {
				pr.FetchedAt = fetchedAt
			}
			merged = append(merged, pr)
		}
	}
	return PRCache{UpdatedAt: now, PRs: merged}, true
}

// prWatchSweep runs ONLY when `hqProactive.prWatch` is explicitly true.
// Resolves `gh` via toolpath.Look and caches results under state.StorePath("prwatch", "cache.json").
func prWatchSweep(now int64) {
	cfg := hqsurface.LoadProactive()
	if !cfg.PRWatch || inStartupCooldown(now) || hqpane.Find() == "" {
		return
	}
	lastRunPath := state.StorePath("prwatch", "last-run")
	if last := state.ReadInt64Marker(lastRunPath); last > 0 && now-last < cfg.PRIntervalSec() {
		return
	}
	ghPath := toolpath.Look("gh")
	if ghPath == "" {
		return
	}
	_ = state.WriteInt64Marker(lastRunPath, now)

	seenRepos := map[string]bool{}
	var repoDirs []string
	activeBranches := map[string]bool{}
	for _, row := range radar.GatherPanes() {
		if row.Cwd == "" || row.Role == "supervisor" {
			continue
		}
		wt, br, _, ok := dispatch.WorktreeContext(row.Cwd)
		if !ok || wt == "" {
			continue
		}
		mainRepo := dispatch.MainRepo(wt)
		if mainRepo == "" {
			mainRepo = wt
		}
		repoName := filepath.Base(filepath.Clean(mainRepo))
		if br != "" {
			activeBranches[br] = true
			activeBranches[repoName+":"+br] = true
		}
		if seenRepos[mainRepo] {
			continue
		}
		seenRepos[mainRepo] = true
		repoDirs = append(repoDirs, mainRepo)
	}
	prior := LoadPRCache()
	sweepCtx, cancel := context.WithTimeout(context.Background(), prWatchSweepTimeout)
	defer cancel()
	nextCache, shouldSave := sweepPRCache(sweepCtx, prior, ghPath, repoDirs, now)
	if shouldSave {
		savePRCache(nextCache)
	}
	if !shouldSave || len(repoDirs) == 0 {
		return
	}

	findings := AnalyzePRSnapshots(nextCache.PRs, activeBranches, now)
	var fresh []PRFinding
	for _, f := range findings {
		mp := state.StorePath("prwatch", "seen-"+f.Key)
		if prev := state.ReadInt64Marker(mp); prev > 0 && now-prev < prDedupSec {
			continue
		}
		_ = state.WriteInt64Marker(mp, now)
		fresh = append(fresh, f)
	}
	if len(fresh) == 0 {
		return
	}
	var parts []string
	for i, f := range fresh {
		if i >= 4 {
			parts = append(parts, fmt.Sprintf("+%d more", len(fresh)-i))
			break
		}
		parts = append(parts, f.Summary)
	}
	nudgeHQPane(hqwake.Line(hqwake.ClassPRWatch, fmt.Sprintf("%d PR finding(s)", len(fresh)), strings.Join(parts, " · ")), "")
}
