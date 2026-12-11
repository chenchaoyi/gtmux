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
			"该时间窗口内暂无会话记录，运行若干 agent 会话后再生成复盘。",
		)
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
			Title: i18n.Tr("Strong prompt cache reuse", "提示词缓存复用率高"),
			Detail: i18n.Tr(
				"Long-lived context stays warm across turns, reducing redundant input token cost.",
				"长上下文在多轮对话中保持热缓存，显著降低重复输入 Token 开销。",
			),
			Evidence: trf(
				"%d sessions · %.0f%% cache hit rate",
				"%d 个会话 · %.0f%% 缓存命中率",
				rep.Summary.Sessions, rep.Summary.CacheHitRate*100,
			),
			Metric:   trf("%.0f%% cache", "%.0f%% 缓存", rep.Summary.CacheHitRate*100),
			Severity: "positive",
		})
	}
	if grounded.Prompts > 0 && (shortVague.Prompts == 0 || grounded.AvgTurns <= shortVague.AvgTurns || grounded.CorrectionRate <= shortVague.CorrectionRate) {
		detail := i18n.Tr(
			"Prompts anchored with file paths, error excerpts, or commands converge cleanly with fewer follow-up clarifications.",
			"带文件路径、报错片段或明确命令的提示词能更快收敛，明显减少追问与返工。",
		)
		ev := trf(
			"Grounded: %.1f avg turns, %.0f%% rework (%d prompts)",
			"有依据提示：均 %.1f 轮，%.0f%% 纠偏（%d 条）",
			grounded.AvgTurns, grounded.CorrectionRate*100, grounded.Prompts,
		)
		if shortVague.Prompts > 0 {
			ev += trf(
				" vs Short/vague: %.1f avg turns, %.0f%% rework",
				"；对比简短模糊：均 %.1f 轮，%.0f%% 纠偏",
				shortVague.AvgTurns, shortVague.CorrectionRate*100,
			)
		}
		rev.Strengths = append(rev.Strengths, ReviewItem{
			Title:    i18n.Tr("File-grounded prompts drive fast convergence", "带文件与上下文依据的提示收敛更快"),
			Detail:   detail,
			Evidence: ev,
			Metric:   trf("%.1f turns", "%.1f 轮", grounded.AvgTurns),
			Severity: "positive",
		})
	} else if structured.Prompts > 0 {
		rev.Strengths = append(rev.Strengths, ReviewItem{
			Title: i18n.Tr("Structured multi-step instructions stay on track", "结构化多步指令执行更稳"),
			Detail: i18n.Tr(
				"Detailed task checklists help agents execute autonomously with low rework.",
				"清晰的分步清单能让 agent 自主推进并保持较低返工率。",
			),
			Evidence: trf(
				"Structured: %.1f avg turns, %.0f%% rework (%d prompts)",
				"结构化提示：均 %.1f 轮，%.0f%% 纠偏（%d 条）",
				structured.AvgTurns, structured.CorrectionRate*100, structured.Prompts,
			),
			Metric:   trf("%.0f%% rework", "%.0f%% 纠偏", structured.CorrectionRate*100),
			Severity: "positive",
		})
	}
	if len(rep.Skills) > 0 {
		top := rep.Skills[0]
		rev.Strengths = append(rev.Strengths, ReviewItem{
			Title: trf("Reusable workflow anchored around %s", "已围绕 %s 形成可复用工作流", top.Name),
			Detail: i18n.Tr(
				"Repeatedly invoking standard skills/commands keeps execution consistent across sessions.",
				"跨会话反复调用标准 Skill/命令，有助于保持一致的执行质量。",
			),
			Evidence: trf(
				"%s used %dx across %d sessions",
				"%s 共调用 %d 次（覆盖 %d 个会话）",
				top.Name, top.Invocations, top.Sessions,
			),
			Metric:   fmt.Sprintf("%dx", top.Invocations),
			Severity: "positive",
		})
	}
	if len(rev.Strengths) == 0 {
		rev.Strengths = append(rev.Strengths, ReviewItem{
			Title: i18n.Tr("Steady multi-session execution rhythm", "多会话执行节奏平稳"),
			Detail: i18n.Tr(
				"Sessions stay reasonably bounded in turn depth across your active workspace.",
				"活跃工作区内的会话轮次保持在合理区间内。",
			),
			Evidence: trf(
				"%d sessions · %d prompts · %.1f avg turns",
				"%d 个会话 · %d 条提示 · 均 %.1f 轮",
				rep.Summary.Sessions, rep.Summary.Prompts, rep.Summary.AvgTurns,
			),
			Metric:   trf("%.1f turns", "%.1f 轮", rep.Summary.AvgTurns),
			Severity: "positive",
		})
	}

	// 2. Friction & Improvements
	if shortVague.Prompts >= 3 && (shortVague.CorrectionRate >= 0.15 || (grounded.Prompts > 0 && shortVague.AvgTurns >= grounded.AvgTurns*1.4)) {
		rev.Improvements = append(rev.Improvements, ReviewItem{
			Title: i18n.Tr("Short under-specified prompts trigger extra rework", "过短且缺少上下文的提示带来额外轮次"),
			Detail: i18n.Tr(
				"Very short prompts without file paths or expected behavior require noticeably more turns and steering.",
				"未附带文件路径或验收标准的简短指令，往往需要更多来回澄清与纠偏。",
			),
			Evidence: trf(
				"Short/vague: %d prompts · %.1f avg turns · %.0f%% rework",
				"简短模糊：%d 条提示 · 均 %.1f 轮 · %.0f%% 纠偏",
				shortVague.Prompts, shortVague.AvgTurns, shortVague.CorrectionRate*100,
			),
			Metric:   trf("%.1f turns", "%.1f 轮", shortVague.AvgTurns),
			Severity: "high",
		})
		rev.Recommendations = append(rev.Recommendations, ReviewRecommendation{
			ID:    "rec-prompt-grounding",
			Title: i18n.Tr("Lead prompts with target file paths and acceptance check", "首轮提示直接给出目标文件与验收标准"),
			Topic: "workflows",
			Lesson: i18n.Tr(
				"Include exact target file paths, failing command/error output, and verification criteria in the first prompt to avoid multi-turn rework.",
				"首轮指令直接附带精确文件路径、失败命令或报错原文及验收标准，可明显减少多轮返工。",
			),
			Kind: "kb_rule",
			Evidence: trf(
				"short_vague %.1f turns vs grounded %.1f turns",
				"简短模糊均 %.1f 轮 vs 有依据均 %.1f 轮",
				shortVague.AvgTurns, grounded.AvgTurns,
			),
		})
	}

	for _, tl := range rep.Tools {
		if tl.Loops > 0 || (tl.Calls >= 5 && tl.FailureRate >= 0.25) {
			sev := "medium"
			if tl.Loops > 0 || tl.FailureRate >= 0.4 {
				sev = "high"
			}
			ev := trf(
				"%s: %d/%d errors (%.0f%%)",
				"%s：%d/%d 次失败（%.0f%%）",
				tl.Tool, tl.Errors, tl.Calls, tl.FailureRate*100,
			)
			if tl.Loops > 0 {
				ev += trf(
					" · %d consecutive failure loops (>=3x)",
					" · %d 次连续失败循环（>=3次）",
					tl.Loops,
				)
			}
			if tl.TopError != "" {
				ev += i18n.Tr(" · sample: ", " · 典型报错：") + tl.TopError
			}
			rev.Improvements = append(rev.Improvements, ReviewItem{
				Title: trf("Recurring %s failures slow down sessions", "%s 反复报错拖慢会话推进", tl.Tool),
				Detail: i18n.Tr(
					"Repeated tool failures indicate a missing prerequisite check, wrong environment flag, or stale shell alias.",
					"同一工具连续报错通常意味着缺少前置检查、环境参数错误或旧 shell 别名干扰。",
				),
				Evidence: ev,
				Metric:   trf("%.0f%% fail", "%.0f%% 失败", tl.FailureRate*100),
				Severity: sev,
			})
			rev.Recommendations = append(rev.Recommendations, ReviewRecommendation{
				ID:    "rec-tool-" + sanitizeRecSlug(tl.Tool),
				Title: trf("Codify preflight check for %s failures", "为 %s 报错沉淀前置检查规则", tl.Tool),
				Topic: "pitfalls",
				Lesson: trf(
					"Before running %s repeatedly, verify prerequisites and fail fast after 2 identical errors instead of looping (observed %d errors / %d loops).",
					"反复调用 %s 前先校验前置条件；连续出现 2 次相同报错立即停下排查而非继续重试（已观测 %d 次报错 / %d 次循环）。",
					tl.Tool, tl.Errors, tl.Loops,
				),
				Kind:     "workflow_fix",
				Evidence: ev,
			})
			break // Keep top offending tool crisp.
		}
	}

	if rep.Summary.HighFrictionCount > 0 && rep.Summary.HighFrictionRate >= 0.10 {
		topProj := ""
		if len(rep.Friction) > 0 && rep.Friction[0].Project != "" {
			topProj = trf(" (heaviest in %s)", "（集中在 %s）", rep.Friction[0].Project)
		}
		rev.Improvements = append(rev.Improvements, ReviewItem{
			Title: i18n.Tr("High-friction sessions warrant early circuit-breakers", "高摩擦会话适合更早触发止损重对齐"),
			Detail: trf(
				"%d of %d sessions hit high friction%s. Pausing to re-ground scope after 2 corrections prevents runaway turns.",
				"%d/%d 个会话出现高摩擦%s；连续纠偏 2 次后暂停重对齐范围，可避免轮次失控。",
				rep.Summary.HighFrictionCount, rep.Summary.Sessions, topProj,
			),
			Evidence: trf(
				"%.0f%% high-friction rate · %.0f%% overall rework",
				"%.0f%% 高摩擦率 · %.0f%% 整体纠偏率",
				rep.Summary.HighFrictionRate*100, rep.Summary.CorrectionRate*100,
			),
			Metric:   trf("%d sessions", "%d 个会话", rep.Summary.HighFrictionCount),
			Severity: "medium",
		})
	}

	if rep.Heatmap.LateNightPct >= 0.20 {
		rev.Improvements = append(rev.Improvements, ReviewItem{
			Title: i18n.Tr("Late-night prompt concentration (23:00–03:59)", "深夜提示占比较高（23:00–03:59）"),
			Detail: i18n.Tr(
				"A notable share of prompting happens late at night; queueing non-urgent multi-step runs for daytime review reduces fatigue rework.",
				"相当比例的对话集中在深夜，将非紧急多步任务排到白天复核可降低疲劳返工。",
			),
			Evidence: trf(
				"%.0f%% of prompts sent between 23:00 and 03:59",
				"%.0f%% 的提示发送于 23:00–03:59 时段",
				rep.Heatmap.LateNightPct*100,
			),
			Metric:   trf("%.0f%% late", "%.0f%% 深夜", rep.Heatmap.LateNightPct*100),
			Severity: "medium",
		})
	}

	if len(rep.DormantSkills) >= 3 {
		names := make([]string, 0, 4)
		for i := 0; i < len(rep.DormantSkills) && i < 4; i++ {
			names = append(names, rep.DormantSkills[i].Name)
		}
		ev := trf(
			"%d of %d installed skills unused in this window (e.g. %s)",
			"已安装 %d 个 Skill 中有 %d 个在本周期 0 调用（如 %s）",
			len(rep.DormantSkills), rep.InstalledCount, strings.Join(names, ", "),
		)
		if i18n.Lang() == "zh" {
			ev = fmt.Sprintf("已安装 %d 个 Skill 中有 %d 个在本周期 0 调用（如 %s）", rep.InstalledCount, len(rep.DormantSkills), strings.Join(names, ", "))
		}
		rev.Recommendations = append(rev.Recommendations, ReviewRecommendation{
			ID:    "rec-dormant-skills",
			Title: trf("Prune or re-surface %d dormant skills", "清理或重新激活 %d 个沉睡 Skill", len(rep.DormantSkills)),
			Topic: "workflows",
			Lesson: trf(
				"Audit unused installed skills (%s) to reduce prompt context clutter or add explicit trigger hints where they are still wanted.",
				"定期盘点零调用的已装 Skill（如 %s），移除冗余项以减少上下文噪声，或为仍需使用的 Skill 补充明确触发词。",
				strings.Join(names, ", "),
			),
			Kind:     "skill_prune",
			Evidence: ev,
		})
	}

	if len(rev.Improvements) == 0 {
		rev.Improvements = append(rev.Improvements, ReviewItem{
			Title: i18n.Tr("No severe friction clusters detected", "未发现明显高摩擦聚集"),
			Detail: i18n.Tr(
				"Rework and tool error rates stayed within healthy bounds in this window; consider expanding the window to 90d for broader trends.",
				"本周期内纠偏率与工具报错率均处于健康区间，可切换至 90 天窗口观察长期趋势。",
			),
			Evidence: trf(
				"%.0f%% rework · %d high-friction sessions",
				"%.0f%% 纠偏 · %d 个高摩擦会话",
				rep.Summary.CorrectionRate*100, rep.Summary.HighFrictionCount,
			),
			Metric:   trf("%.0f%% rework", "%.0f%% 纠偏", rep.Summary.CorrectionRate*100),
			Severity: "positive",
		})
	}

	if len(rev.Recommendations) == 0 {
		rev.Recommendations = append(rev.Recommendations, ReviewRecommendation{
			ID:    "rec-keep-baseline",
			Title: i18n.Tr("Record winning prompt patterns in HQ KB", "将高效提示范式沉淀至 HQ 知识库"),
			Topic: "best-practices",
			Lesson: i18n.Tr(
				"Capture repeatable project setup and verification commands into gtmux KB so every new agent session starts grounded on turn one.",
				"把可复用的项目启动与验证命令沉淀进 gtmux 知识库，让每个新会话第一轮就具备完整依据。",
			),
			Kind: "kb_rule",
			Evidence: trf(
				"%d sessions analyzed · %.1f avg turns",
				"已分析 %d 个会话 · 均 %.1f 轮",
				rep.Summary.Sessions, rep.Summary.AvgTurns,
			),
		})
	}

	rev.Headline = trf(
		"Reviewed %d sessions (%d sampled, %d sensitive spans masked): %d strengths, %d friction signals, %d actionable recommendations.",
		"已复盘 %d 个会话（抽样 %d 个，脱敏 %d 处敏感片段）：%d 项优势、%d 项摩擦信号、%d 条可执行建议。",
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
