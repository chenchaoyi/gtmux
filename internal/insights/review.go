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

	"github.com/chenchaoyi/gtmux/internal/i18n"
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
	rev.ensureLists()
	return &rev, nil
}

// Clients render these lists directly, including on an empty review or a
// partial response from a custom runner.
func (rev *ReviewReport) ensureLists() {
	if rev.Strengths == nil {
		rev.Strengths = []ReviewItem{}
	}
	if rev.Improvements == nil {
		rev.Improvements = []ReviewItem{}
	}
	if rev.Recommendations == nil {
		rev.Recommendations = []ReviewRecommendation{}
	}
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
	return writeAtomicPrivate(p, b)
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

	rev.ensureLists()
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
	// Guarantee final redaction pass across all emitted prose and project labels.
	rev.Project, _ = RedactText(rev.Project)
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

func trf(en, zh string, args ...any) string {
	return fmt.Sprintf(i18n.Tr(en, zh), args...)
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
		rev.Headline = i18n.Tr(
			"No sessions in this window yet — run a few agent sessions and regenerate.",
			"这段时间没有可复盘的会话。可以扩大时间范围再试。",
		)
		return rev
	}

	summary := rep.Summary
	rev.Headline = trf("Reviewed %d sessions with %d prompts. %d sessions had high friction.",
		"已复盘 %d 个会话，共 %d 条提示，%d 个会话出现较多返工或工具失败。", summary.Sessions, summary.Prompts, summary.HighFrictionCount)
	if summary.CacheHitRate >= 0.55 {
		rev.Strengths = append(rev.Strengths, ReviewItem{
			Title:    i18n.Tr("Most recorded input came from cache", "多数输入命中了缓存"),
			Detail:   i18n.Tr("Only agents reporting token usage contribute to this share.", "这个比例只涵盖上报了用量的工具。"),
			Evidence: trf("%d of %d input tokens were cached", "输入共 %[2]d 个 token，其中 %[1]d 个命中缓存", summary.CachedTokens, summary.InputTokens+summary.CachedTokens),
			Metric:   trf("%.1f%% cached", "缓存占 %.1f%%", summary.CacheHitRate*100), Severity: "positive"})
	}
	if len(rep.Skills) > 0 && rep.Skills[0].Sessions >= 2 {
		top := rep.Skills[0]
		rev.Strengths = append(rev.Strengths, ReviewItem{
			Title:    trf("%s appeared in multiple sessions", "多个会话用到了 %s", top.Name),
			Detail:   i18n.Tr("Check which steps you reuse when updating this workflow.", "更新这套流程时，可以先核对哪些步骤在不同任务中都用得上。"),
			Evidence: trf("%d recorded uses across %d sessions", "共记录到 %d 次使用，分布在 %d 个会话中", top.Invocations, top.Sessions),
			Metric:   trf("%d sessions", "%d 个会话", top.Sessions), Severity: "positive"})
	}
	if len(rev.Strengths) == 0 {
		rev.Strengths = append(rev.Strengths, ReviewItem{
			Title:    i18n.Tr("Sessions below the friction threshold", "未达到高摩擦阈值的会话"),
			Detail:   i18n.Tr("A low score alone cannot confirm that a task succeeded.", "分数低只能说明记录里的摩擦信号少，任务是否完成还要看验收结果。"),
			Evidence: trf("%d of %d sessions scored below 25", "共 %[2]d 个会话，%[1]d 个低于 25 分", summary.Sessions-summary.HighFrictionCount, summary.Sessions),
			Metric:   trf("%d sessions", "%d 个会话", summary.Sessions-summary.HighFrictionCount), Severity: "neutral"})
	}

	if rep.PromptFinding != "" {
		rev.Improvements = append(rev.Improvements, ReviewItem{
			Title:    i18n.Tr("Compare follow-up corrections", "不同提示之后的纠偏情况"),
			Detail:   i18n.Tr("Short replies can be confirmations. Compare similar tasks before changing how you ask.", "短回复可能只是确认。先对照同类任务，再决定要不要改变提问方式。"),
			Evidence: rep.PromptFinding, Metric: trf("%.1f%% overall", "总体纠偏率 %.1f%%", summary.CorrectionRate*100), Severity: "medium"})
		rev.Recommendations = append(rev.Recommendations, ReviewRecommendation{
			ID: "rec-prompt-grounding", Topic: "workflows", Kind: "kb_rule", Evidence: rep.PromptFinding,
			Title:  i18n.Tr("Check what the next prompt corrected", "看下一条提示具体纠正了什么"),
			Lesson: i18n.Tr("Compare two similar tasks. If both corrections changed the expected result, state that result up front next time and check whether it still needs clarification.", "找两个相似任务，看纠偏是否都在补充预期结果。如果是，下次先写明验收条件，再看是否还需要补充。")})
	}
	for _, tl := range rep.Tools {
		if tl.Loops == 0 && (tl.Calls < 5 || tl.FailureRate < 0.25) {
			continue
		}
		ev := trf("%d failures in %d calls across %d affected sessions. %d runs of 3+ failures, longest streak %d.",
			"%[2]d 次调用中有 %[1]d 次失败，涉及 %[3]d 个会话。连续失败至少 3 次的有 %[4]d 组，最长连续失败 %[5]d 次。", tl.Errors, tl.Calls, tl.AffectedSessions, tl.Loops, tl.MaxStreak)
		lesson := i18n.Tr("Compare the first failed call with the next success. Change one input at a time and check whether the same failure returns.", "对照第一次失败和随后成功的调用，每次只改一个参数，检查同样的错误是否还会出现。")
		switch tl.Tool {
		case "edit_file":
			lesson = i18n.Tr("Read the current target lines before retrying a patch. Apply a smaller change and verify the diff.", "重试前先读目标行的最新内容，缩小补丁范围，改完核对差异。")
		case "run_command":
			lesson = i18n.Tr("Check the first nonzero exit code and working directory. Rerun just the failed command and verify its exit status.", "先看第一次非零退出码和当时的工作目录。单独重跑失败的命令，核对退出码。")
		case "search_web", "web_fetch":
			lesson = i18n.Tr("Check whether the first failure was a timeout, an access error or an empty result. Retry timeouts once. For an empty result, narrow the query or use the source directly.", "先区分超时、无权访问和查无结果。超时可重试一次，查无结果就缩小搜索范围或直接查原始来源。")
		case "read_file", "search_files":
			lesson = i18n.Tr("Confirm the repository root and target path. Try one known file before widening the search.", "先确认仓库根目录和目标路径，用一个已知文件验证，再扩大查找范围。")
		}
		rev.Improvements = append(rev.Improvements, ReviewItem{
			Title:    trf("%s failed in %d sessions", "%s 在 %d 个会话中失败过", tl.Tool, tl.AffectedSessions),
			Detail:   i18n.Tr("A streak counts consecutive failures of this tool within a session. A success ends it.", "同一会话里，这个工具连续失败至少 3 次计一组，成功一次就重新计数。"),
			Evidence: ev, Metric: trf("%.1f%% failed", "失败率 %.1f%%", tl.FailureRate*100), Severity: "high"})
		rev.Recommendations = append(rev.Recommendations, ReviewRecommendation{
			ID: "rec-tool-" + sanitizeRecSlug(tl.Tool), Topic: "pitfalls", Kind: "workflow_fix", Evidence: ev,
			Title: trf("Before retrying %s", "重试 %s 前先检查", tl.Tool), Lesson: lesson})
		break
	}
	if len(rev.Recommendations) == 0 {
		ev := trf("%d corrections in %d prompts", "%[2]d 条提示中有 %[1]d 条可能是纠偏", summary.CorrectionCount, summary.Prompts)
		rev.Recommendations = append(rev.Recommendations, ReviewRecommendation{
			ID: "rec-keep-baseline", Topic: "workflows", Kind: "kb_rule", Evidence: ev,
			Title:  i18n.Tr("Keep a comparison for the next review", "给下次复盘留一组对照"),
			Lesson: i18n.Tr("Repeat this review for the same agent and project after the next batch of tasks. Compare correction counts alongside prompt totals.", "下一批任务结束后，选择相同的工具和项目再复盘一次。对照纠偏条数和提示总数，看看变化是否只是因为任务变多了。")})
	}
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
