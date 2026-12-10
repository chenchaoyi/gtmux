package insights

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/chenchaoyi/gtmux/internal/state"
)

const reviewSchemaVersion = 1

func reviewPath(dir string) string { return filepath.Join(dir, "review.json") }

// LoadLatestReview reads the persisted opt-in coaching review (nil when never generated).
func LoadLatestReview(dir string) (*ReviewReport, error) {
	if dir == "" {
		dir = Dir()
	}
	p := reviewPath(dir)
	b, err := os.ReadFile(p)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var rev ReviewReport
	if err := json.Unmarshal(b, &rev); err != nil || rev.Version != reviewSchemaVersion {
		return nil, nil
	}
	return &rev, nil
}

// SaveReview persists a ReviewReport atomically inside the insights store directory.
func SaveReview(dir string, rev ReviewReport) error {
	if dir == "" {
		dir = Dir()
	}
	if err := state.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	rev.Version = reviewSchemaVersion
	b, err := json.MarshalIndent(rev, "", "  ")
	if err != nil {
		return err
	}
	p := reviewPath(dir)
	if state.IsManagedPath(p) {
		return state.WritePrivateFile(p, b)
	}
	return state.WriteFile(p, b, 0o600)
}

// GenerateReview builds a redacted sample pack, synthesizes a 3-column coaching
// review (using opts.Runner if provided, with deterministic fallback), and
// persists the result in review.json.
func GenerateReview(dir string, idx Index, opts ReviewOptions) (ReviewReport, error) {
	if dir == "" {
		dir = Dir()
	}
	now := opts.Now
	if now.IsZero() {
		now = time.Now()
	}
	pack := BuildRedactedSamplePack(idx, opts)

	var rev ReviewReport
	usedCustom := false
	if opts.Runner != nil {
		if custom, err := opts.Runner(pack); err == nil && (len(custom.Strengths) > 0 || len(custom.Improvements) > 0 || len(custom.Recommendations) > 0) {
			rev = custom
			usedCustom = true
		}
	}
	if !usedCustom {
		rev = synthesizeDeterministicReview(pack)
	}

	rev.Version = reviewSchemaVersion
	if rev.GeneratedAt == 0 {
		rev.GeneratedAt = now.Unix()
	}
	rev.Days = pack.Days
	rev.Agent = pack.Agent
	rev.Project = pack.Project
	rev.SampledSessions = len(pack.Samples)
	rev.RedactedHits = pack.RedactedHits
	if rev.Engine == "" {
		rev.Engine = "deterministic"
	}
	if rev.ID == "" {
		rev.ID = reviewID(rev.GeneratedAt, rev.Days, rev.Agent, rev.Project)
	}
	// Guarantee final redaction pass across all emitted prose.
	rev.Headline, _ = RedactText(rev.Headline)
	for i := range rev.Strengths {
		rev.Strengths[i].Title, _ = RedactText(rev.Strengths[i].Title)
		rev.Strengths[i].Detail, _ = RedactText(rev.Strengths[i].Detail)
		rev.Strengths[i].Evidence, _ = RedactText(rev.Strengths[i].Evidence)
	}
	for i := range rev.Improvements {
		rev.Improvements[i].Title, _ = RedactText(rev.Improvements[i].Title)
		rev.Improvements[i].Detail, _ = RedactText(rev.Improvements[i].Detail)
		rev.Improvements[i].Evidence, _ = RedactText(rev.Improvements[i].Evidence)
	}
	for i := range rev.Recommendations {
		rev.Recommendations[i].Title, _ = RedactText(rev.Recommendations[i].Title)
		rev.Recommendations[i].Lesson, _ = RedactText(rev.Recommendations[i].Lesson)
		rev.Recommendations[i].Evidence, _ = RedactText(rev.Recommendations[i].Evidence)
		if rev.Recommendations[i].ID == "" {
			rev.Recommendations[i].ID = fmt.Sprintf("rec-%d", i+1)
		}
	}

	unlock, err := lockInsightsDir(dir)
	if err != nil {
		return ReviewReport{}, err
	}
	defer unlock()
	if err := SaveReview(dir, rev); err != nil {
		return ReviewReport{}, err
	}
	return rev, nil
}

// MarkRecommendationSaved marks a recommendation as captured in KB inside review.json.
func MarkRecommendationSaved(dir, reviewID, recID string) (bool, error) {
	if dir == "" {
		dir = Dir()
	}
	if strings.TrimSpace(recID) == "" {
		return false, nil
	}
	unlock, err := lockInsightsDir(dir)
	if err != nil {
		return false, err
	}
	defer unlock()
	rev, err := LoadLatestReview(dir)
	if err != nil || rev == nil {
		return false, err
	}
	if reviewID != "" && rev.ID != reviewID {
		return false, nil
	}
	updated := false
	for i := range rev.Recommendations {
		if rev.Recommendations[i].ID == recID {
			rev.Recommendations[i].SavedToKB = true
			updated = true
			break
		}
	}
	if !updated {
		return false, nil
	}
	return true, SaveReview(dir, *rev)
}

func reviewID(ts int64, days int, agent, project string) string {
	sum := sha256.Sum256([]byte(fmt.Sprintf("%d:%d:%s:%s", ts, days, agent, project)))
	return "rev-" + hex.EncodeToString(sum[:6])
}

func synthesizeDeterministicReview(pack RedactedSamplePack) ReviewReport {
	rep := pack.Report
	rev := ReviewReport{
		Version:         reviewSchemaVersion,
		GeneratedAt:     pack.GeneratedAt,
		Days:            pack.Days,
		Agent:           pack.Agent,
		Project:         pack.Project,
		Engine:          "deterministic",
		SampledSessions: len(pack.Samples),
		RedactedHits:    pack.RedactedHits,
	}

	if rep.Summary.Sessions == 0 {
		rev.Headline = "No sessions in this window yet — run a few agent sessions and regenerate."
		return rev
	}

	// Find prompt bucket comparisons.
	buckets := map[string]PromptBucket{}
	for _, b := range rep.PromptBuckets {
		buckets[b.ID] = b
	}
	grounded := buckets[BucketGrounded]
	structured := buckets[BucketStructured]
	shortVague := buckets[BucketShortVague]

	// 1. Strengths
	if rep.Summary.CacheHitRate >= 0.55 && rep.Summary.TotalTokens > 0 {
		rev.Strengths = append(rev.Strengths, ReviewItem{
			Title:    "Strong prompt cache reuse",
			Detail:   "Long-lived context stays warm across turns, reducing redundant input token cost.",
			Evidence: fmt.Sprintf("%d sessions · %.0f%% cache hit rate", rep.Summary.Sessions, rep.Summary.CacheHitRate*100),
			Metric:   fmt.Sprintf("%.0f%% cache", rep.Summary.CacheHitRate*100),
			Severity: "positive",
		})
	}
	if grounded.Prompts > 0 && (shortVague.Prompts == 0 || grounded.AvgTurns <= shortVague.AvgTurns || grounded.CorrectionRate <= shortVague.CorrectionRate) {
		detail := "Prompts anchored with file paths, error excerpts, or commands converge cleanly with fewer follow-up clarifications."
		ev := fmt.Sprintf("Grounded: %.1f avg turns, %.0f%% rework (%d prompts)", grounded.AvgTurns, grounded.CorrectionRate*100, grounded.Prompts)
		if shortVague.Prompts > 0 {
			ev += fmt.Sprintf(" vs Short/vague: %.1f avg turns, %.0f%% rework", shortVague.AvgTurns, shortVague.CorrectionRate*100)
		}
		rev.Strengths = append(rev.Strengths, ReviewItem{
			Title:    "File-grounded prompts drive fast convergence",
			Detail:   detail,
			Evidence: ev,
			Metric:   fmt.Sprintf("%.1f turns", grounded.AvgTurns),
			Severity: "positive",
		})
	} else if structured.Prompts > 0 {
		rev.Strengths = append(rev.Strengths, ReviewItem{
			Title:    "Structured multi-step instructions stay on track",
			Detail:   "Detailed task checklists help agents execute autonomously with low rework.",
			Evidence: fmt.Sprintf("Structured: %.1f avg turns, %.0f%% rework (%d prompts)", structured.AvgTurns, structured.CorrectionRate*100, structured.Prompts),
			Metric:   fmt.Sprintf("%.0f%% rework", structured.CorrectionRate*100),
			Severity: "positive",
		})
	}
	if len(rep.Skills) > 0 {
		top := rep.Skills[0]
		rev.Strengths = append(rev.Strengths, ReviewItem{
			Title:    fmt.Sprintf("Reusable workflow anchored around %s", top.Name),
			Detail:   "Repeatedly invoking standard skills/commands keeps execution consistent across sessions.",
			Evidence: fmt.Sprintf("%s used %dx across %d sessions", top.Name, top.Invocations, top.Sessions),
			Metric:   fmt.Sprintf("%dx", top.Invocations),
			Severity: "positive",
		})
	}
	if len(rev.Strengths) == 0 {
		rev.Strengths = append(rev.Strengths, ReviewItem{
			Title:    "Steady multi-session execution rhythm",
			Detail:   "Sessions stay reasonably bounded in turn depth across your active workspace.",
			Evidence: fmt.Sprintf("%d sessions · %d prompts · %.1f avg turns", rep.Summary.Sessions, rep.Summary.Prompts, rep.Summary.AvgTurns),
			Metric:   fmt.Sprintf("%.1f turns", rep.Summary.AvgTurns),
			Severity: "positive",
		})
	}

	// 2. Friction & Improvements
	if shortVague.Prompts >= 3 && (shortVague.CorrectionRate >= 0.15 || (grounded.Prompts > 0 && shortVague.AvgTurns >= grounded.AvgTurns*1.4)) {
		rev.Improvements = append(rev.Improvements, ReviewItem{
			Title:    "Short under-specified prompts trigger extra rework",
			Detail:   "Very short prompts without file paths or expected behavior require noticeably more turns and steering.",
			Evidence: fmt.Sprintf("Short/vague: %d prompts · %.1f avg turns · %.0f%% rework", shortVague.Prompts, shortVague.AvgTurns, shortVague.CorrectionRate*100),
			Metric:   fmt.Sprintf("%.1f turns", shortVague.AvgTurns),
			Severity: "high",
		})
		rev.Recommendations = append(rev.Recommendations, ReviewRecommendation{
			ID:       "rec-prompt-grounding",
			Title:    "Lead prompts with target file paths and acceptance check",
			Topic:    "workflows",
			Lesson:   "Include exact target file paths, failing command/error output, and verification criteria in the first prompt to avoid multi-turn rework.",
			Kind:     "kb_rule",
			Evidence: fmt.Sprintf("short_vague %.1f turns vs grounded %.1f turns", shortVague.AvgTurns, grounded.AvgTurns),
		})
	}

	for _, tl := range rep.Tools {
		if tl.Loops > 0 || (tl.Calls >= 5 && tl.FailureRate >= 0.25) {
			sev := "medium"
			if tl.Loops > 0 || tl.FailureRate >= 0.4 {
				sev = "high"
			}
			ev := fmt.Sprintf("%s: %d/%d errors (%.0f%%)", tl.Tool, tl.Errors, tl.Calls, tl.FailureRate*100)
			if tl.Loops > 0 {
				ev += fmt.Sprintf(" · %d consecutive failure loops (>=3x)", tl.Loops)
			}
			if tl.TopError != "" {
				ev += " · sample: " + tl.TopError
			}
			rev.Improvements = append(rev.Improvements, ReviewItem{
				Title:    fmt.Sprintf("Recurring %s failures slow down sessions", tl.Tool),
				Detail:   "Repeated tool failures indicate a missing prerequisite check, wrong environment flag, or stale shell alias.",
				Evidence: ev,
				Metric:   fmt.Sprintf("%.0f%% fail", tl.FailureRate*100),
				Severity: sev,
			})
			rev.Recommendations = append(rev.Recommendations, ReviewRecommendation{
				ID:       "rec-tool-" + sanitizeRecSlug(tl.Tool),
				Title:    fmt.Sprintf("Codify preflight check for %s failures", tl.Tool),
				Topic:    "pitfalls",
				Lesson:   fmt.Sprintf("Before running %s repeatedly, verify prerequisites and fail fast after 2 identical errors instead of looping (observed %d errors / %d loops).", tl.Tool, tl.Errors, tl.Loops),
				Kind:     "workflow_fix",
				Evidence: ev,
			})
			break // Keep top offending tool crisp.
		}
	}

	if rep.Summary.HighFrictionCount > 0 && rep.Summary.HighFrictionRate >= 0.10 {
		topProj := ""
		if len(rep.Friction) > 0 && rep.Friction[0].Project != "" {
			topProj = " (heaviest in " + rep.Friction[0].Project + ")"
		}
		rev.Improvements = append(rev.Improvements, ReviewItem{
			Title:    "High-friction sessions warrant early circuit-breakers",
			Detail:   fmt.Sprintf("%d of %d sessions hit high friction%s. Pausing to re-ground scope after 2 corrections prevents runaway turns.", rep.Summary.HighFrictionCount, rep.Summary.Sessions, topProj),
			Evidence: fmt.Sprintf("%.0f%% high-friction rate · %.0f%% overall rework", rep.Summary.HighFrictionRate*100, rep.Summary.CorrectionRate*100),
			Metric:   fmt.Sprintf("%d sessions", rep.Summary.HighFrictionCount),
			Severity: "medium",
		})
	}

	if rep.Heatmap.LateNightPct >= 0.20 {
		rev.Improvements = append(rev.Improvements, ReviewItem{
			Title:    "Late-night prompt concentration (23:00–03:59)",
			Detail:   "A notable share of prompting happens late at night; queueing non-urgent multi-step runs for daytime review reduces fatigue rework.",
			Evidence: fmt.Sprintf("%.0f%% of prompts sent between 23:00 and 03:59", rep.Heatmap.LateNightPct*100),
			Metric:   fmt.Sprintf("%.0f%% late", rep.Heatmap.LateNightPct*100),
			Severity: "medium",
		})
	}

	if len(rep.DormantSkills) >= 3 {
		names := make([]string, 0, 4)
		for i := 0; i < len(rep.DormantSkills) && i < 4; i++ {
			names = append(names, rep.DormantSkills[i].Name)
		}
		ev := fmt.Sprintf("%d of %d installed skills unused in this window (e.g. %s)", len(rep.DormantSkills), rep.InstalledCount, strings.Join(names, ", "))
		rev.Recommendations = append(rev.Recommendations, ReviewRecommendation{
			ID:       "rec-dormant-skills",
			Title:    fmt.Sprintf("Prune or re-surface %d dormant skills", len(rep.DormantSkills)),
			Topic:    "workflows",
			Lesson:   fmt.Sprintf("Audit unused installed skills (%s) to reduce prompt context clutter or add explicit trigger hints where they are still wanted.", strings.Join(names, ", ")),
			Kind:     "skill_prune",
			Evidence: ev,
		})
	}

	if len(rev.Improvements) == 0 {
		rev.Improvements = append(rev.Improvements, ReviewItem{
			Title:    "No severe friction clusters detected",
			Detail:   "Rework and tool error rates stayed within healthy bounds in this window; consider expanding the window to 90d for broader trends.",
			Evidence: fmt.Sprintf("%.0f%% rework · %d high-friction sessions", rep.Summary.CorrectionRate*100, rep.Summary.HighFrictionCount),
			Metric:   fmt.Sprintf("%.0f%% rework", rep.Summary.CorrectionRate*100),
			Severity: "positive",
		})
	}

	if len(rev.Recommendations) == 0 {
		rev.Recommendations = append(rev.Recommendations, ReviewRecommendation{
			ID:       "rec-keep-baseline",
			Title:    "Record winning prompt patterns in HQ KB",
			Topic:    "best-practices",
			Lesson:   "Capture repeatable project setup and verification commands into gtmux KB so every new agent session starts grounded on turn one.",
			Kind:     "kb_rule",
			Evidence: fmt.Sprintf("%d sessions analyzed · %.1f avg turns", rep.Summary.Sessions, rep.Summary.AvgTurns),
		})
	}

	rev.Headline = fmt.Sprintf(
		"Reviewed %d sessions (%d sampled, %d sensitive spans masked): %d strengths, %d friction signals, %d actionable recommendations.",
		rep.Summary.Sessions,
		len(pack.Samples),
		pack.RedactedHits,
		len(rev.Strengths),
		len(rev.Improvements),
		len(rev.Recommendations),
	)
	return rev
}

func sanitizeRecSlug(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else {
			b.WriteByte('-')
		}
	}
	res := strings.Trim(b.String(), "-")
	if res == "" {
		return "tool"
	}
	return res
}
