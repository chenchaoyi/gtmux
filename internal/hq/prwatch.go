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
)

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
	_ = state.WriteFile(prCachePath(), b, 0o600)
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

func queryGHOpenPRs(ghPath, repoDir string) ([]PRSnapshot, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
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
	activeBranches := map[string]bool{}
	var allPRs []PRSnapshot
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
		if prs, err := queryGHOpenPRs(ghPath, mainRepo); err == nil {
			allPRs = append(allPRs, prs...)
		}
	}
	savePRCache(PRCache{UpdatedAt: now, PRs: allPRs})

	findings := AnalyzePRSnapshots(allPRs, activeBranches, now)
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
