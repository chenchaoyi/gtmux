package app

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/chenchaoyi/gtmux/internal/events"
	"github.com/chenchaoyi/gtmux/internal/i18n"
	"github.com/chenchaoyi/gtmux/internal/insights"
	"github.com/chenchaoyi/gtmux/internal/knowledge"
	"github.com/chenchaoyi/gtmux/internal/mine"
)

func insightsMachineHeads() map[string]bool {
	recs := events.Recent(0, 0, 4096, func(r events.Record) bool {
		return r.Event == events.AuditEventSend &&
			(r.Actor == "hq" || strings.HasPrefix(r.Actor, "agent:"))
	})
	sums := make([]string, 0, len(recs))
	for _, r := range recs {
		sums = append(sums, r.Summary)
	}
	return mine.HeadsFromSendSummaries(sums)
}

func currentInsights(now time.Time, refresh bool) (insights.Index, int64, error) {
	dir := insights.Dir()
	idx, size, err := insights.LoadIndex(dir)
	if err != nil || !refresh && idx.LastSyncAt != 0 && now.Unix()-idx.LastSyncAt <= 600 {
		return idx, size, err
	}
	budget := 1500 * time.Millisecond
	if refresh {
		budget = 0
	}
	if _, err := insights.Sync(dir, insights.SyncOptions{Now: now, MachineHeads: insightsMachineHeads(), Budget: budget}); err != nil {
		return insights.Index{}, 0, err
	}
	return insights.LoadIndex(dir)
}

func loadOrSyncInsights(days int, agent, project string, refresh bool) (insights.Report, error) {
	now := time.Now()
	idx, size, err := currentInsights(now, refresh)
	if err != nil {
		return insights.Report{}, err
	}
	rep := insights.BuildReport(idx, size, insights.QueryOptions{
		Now:     now,
		Days:    days,
		Agent:   agent,
		Project: project,
	})
	if rev, rerr := insights.LoadLatestReview(insights.Dir()); rerr == nil && rev != nil && rev.Days == rep.Days && rev.Agent == agent && rev.Project == project {
		rep.LatestReview = rev
	}
	return rep, nil
}

func loadInsightsLatestReview() (*insights.ReviewReport, error) {
	return insights.LoadLatestReview(insights.Dir())
}

func runInsightsReview(days int, agent, project string) (insights.ReviewReport, error) {
	now := time.Now()
	idx, _, err := currentInsights(now, false)
	if err != nil {
		return insights.ReviewReport{}, err
	}
	return insights.GenerateReview(insights.Dir(), idx, insights.ReviewOptions{
		Now:     now,
		Days:    days,
		Agent:   agent,
		Project: project,
	})
}

func captureInsightsKB(topic, lesson, reviewID, recID string) (map[string]any, error) {
	if strings.EqualFold(strings.TrimSpace(topic), "workflow") {
		topic = "workflows"
	}
	cand, err := knowledge.KnowledgeCapture(topic, lesson)
	if err != nil {
		return nil, err
	}
	marked := false
	if recID != "" {
		marked, _ = insights.MarkRecommendationSaved(insights.Dir(), reviewID, recID)
	}
	return map[string]any{
		"ok":          true,
		"candidate":   cand,
		"saved_to_kb": true,
		"marked":      marked,
	}, nil
}

func loadOrSyncInsightsSessions(days int, agent, project string, frictionOnly bool, limit int) (insights.SessionsResponse, error) {
	return queryInsightsSessions(days, agent, project, frictionOnly, limit, false)
}

func queryInsightsSessions(days int, agent, project string, frictionOnly bool, limit int, refresh bool) (insights.SessionsResponse, error) {
	now := time.Now()
	idx, _, err := currentInsights(now, refresh)
	if err != nil {
		return insights.SessionsResponse{}, err
	}
	return insights.ListSessions(idx, insights.QueryOptions{
		Now:          now,
		Days:         days,
		Agent:        agent,
		Project:      project,
		FrictionOnly: frictionOnly,
		Limit:        limit,
	}), nil
}

func cmdInsights(args []string) int {
	if len(args) > 0 && args[0] == "review" {
		return cmdInsightsReview(args[1:])
	}
	days := 30
	var agent, project string
	var asJSON, sessionsOnly, frictionOnly, refresh bool
	limit := 50

	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "-h", "--help":
			commandHelp("insights")
			return 0
		case "--json":
			asJSON = true
		case "--sessions":
			sessionsOnly = true
		case "--friction-only":
			frictionOnly = true
		case "--refresh":
			refresh = true
		case "--days":
			if i+1 >= len(args) {
				i18n.Sae("gtmux insights: --days requires a number (0 for all)", "gtmux insights: --days 需要数字（0 表示全部）")
				return 2
			}
			i++
			n, err := strconv.Atoi(args[i])
			if err != nil || n < 0 {
				i18n.Sae("gtmux insights: invalid --days "+args[i], "gtmux insights: 无效的 --days 参数 "+args[i])
				return 2
			}
			days = insights.NormalizeDays(n)
		case "--agent":
			if i+1 >= len(args) {
				i18n.Sae("gtmux insights: --agent requires a value", "gtmux insights: --agent 需要参数值")
				return 2
			}
			i++
			agent = strings.TrimSpace(args[i])
		case "--project":
			if i+1 >= len(args) {
				i18n.Sae("gtmux insights: --project requires a value", "gtmux insights: --project 需要参数值")
				return 2
			}
			i++
			project = strings.TrimSpace(args[i])
		case "--limit":
			if i+1 >= len(args) {
				i18n.Sae("gtmux insights: --limit requires a number", "gtmux insights: --limit 需要数字")
				return 2
			}
			i++
			n, err := strconv.Atoi(args[i])
			if err != nil || n <= 0 || n > 200 {
				i18n.Sae("gtmux insights: --limit must be 1..200", "gtmux insights: --limit 须为 1..200")
				return 2
			}
			limit = n
		default:
			i18n.Sae("gtmux insights: unknown option "+args[i], "gtmux insights: 未知选项 "+args[i])
			return 2
		}
	}

	if sessionsOnly {
		res, err := queryInsightsSessions(days, agent, project, frictionOnly, limit, refresh)
		if err != nil {
			i18n.Sae("gtmux insights: "+err.Error(), "gtmux insights: "+err.Error())
			return 1
		}
		if asJSON {
			b, _ := json.Marshal(res)
			fmt.Println(string(b))
			return 0
		}
		renderInsightsSessionsText(res)
		return 0
	}

	rep, err := loadOrSyncInsights(days, agent, project, refresh)
	if err != nil {
		i18n.Sae("gtmux insights: "+err.Error(), "gtmux insights: "+err.Error())
		return 1
	}
	if asJSON {
		b, _ := json.Marshal(rep)
		fmt.Println(string(b))
		return 0
	}
	renderInsightsText(rep)
	return 0
}

func renderInsightsText(rep insights.Report) {
	windowLabel := i18n.Tr(fmt.Sprintf("last %dd", rep.Days), fmt.Sprintf("近 %d 天", rep.Days))
	if rep.Days == 0 {
		windowLabel = i18n.Tr("all time", "全部时间")
	}
	fmt.Printf("%s · %s\n", i18n.Tr("gtmux insights", "gtmux 会话洞察"), windowLabel)
	fmt.Printf("  %s: %d (%d %s, %.1f %s)\n",
		i18n.Tr("Prompts", "真实 Prompt"),
		rep.Summary.Prompts,
		rep.Summary.Sessions,
		i18n.Tr("sessions", "会话"),
		rep.Summary.AvgTurns,
		i18n.Tr("avg turns", "均轮次"),
	)
	fmt.Printf("  %s: %s (%.0f%% %s)  ·  %s: %.1f%%  ·  %s: %d\n",
		i18n.Tr("Tokens", "Token"),
		formatCompactTokens(rep.Summary.TotalTokens),
		rep.Summary.CacheHitRate*100,
		i18n.Tr("cache hit", "缓存命中"),
		i18n.Tr("Rework", "纠偏率"),
		rep.Summary.CorrectionRate*100,
		i18n.Tr("High friction", "高摩擦"),
		rep.Summary.HighFrictionCount,
	)

	if len(rep.PromptBuckets) > 0 {
		fmt.Println("\n" + i18n.Tr("Prompt style vs rework:", "Prompt 风格与返工率："))
		for _, b := range rep.PromptBuckets {
			if b.Prompts == 0 {
				continue
			}
			label := map[string]string{
				insights.BucketShortVague: i18n.Tr("Short (<20 chars)", "短提示（不足 20 字）"),
				insights.BucketMedium:     i18n.Tr("Medium", "中等长度"),
				insights.BucketStructured: i18n.Tr("Long or multiline", "长文或多行"),
				insights.BucketGrounded:   i18n.Tr("Grounded", "带上下文"),
			}[b.ID]
			fmt.Printf(i18n.Tr("  %-18s %4d prompts  %5.1f%% corrections  %.1f messages/prompt\n", "  %-12s %4d 条提示  %5.1f%% 纠偏  每条平均 %.1f 条消息\n"),
				label, b.Prompts, b.CorrectionRate*100, b.AvgTurns)
		}
	}

	if rep.PromptFinding != "" {
		fmt.Println("  " + rep.PromptFinding)
	}
	if len(rep.Skills) > 0 {
		fmt.Println("\n" + i18n.Tr("Top skills & commands:", "高频 Skills 与命令："))
		for i, sk := range rep.Skills {
			if i >= 8 {
				break
			}
			fmt.Printf(i18n.Tr("  %-28s %4d calls  (%d sessions)\n", "  %-28s %4d 次（%d 个会话）\n"), sk.Name, sk.Invocations, sk.Sessions)
		}
	}
	if len(rep.DormantSkills) > 0 {
		fmt.Printf("  %s: %d\n", i18n.Tr("Dormant installed skills (0 calls)", "沉睡已装 Skill（0 次调用）"), len(rep.DormantSkills))
	}

	if len(rep.Tools) > 0 {
		fmt.Println("\n" + i18n.Tr("Tool reliability & friction:", "工具可靠性与摩擦："))
		for i, tl := range rep.Tools {
			if i >= 8 {
				break
			}
			fmt.Printf(i18n.Tr("  %-18s %d/%d failed (%5.1f%%)  %d loops  %d sessions affected\n", "  %-18s %d/%d 次失败（%5.1f%%）  连续失败 %d 组  涉及 %d 个会话\n"), tl.Tool, tl.Errors, tl.Calls, tl.FailureRate*100, tl.Loops, tl.AffectedSessions)
		}
	}
}

func cmdInsightsReview(args []string) int {
	days := 30
	var agent, project string
	var asJSON, cached bool

	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "-h", "--help":
			commandHelp("insights")
			return 0
		case "--json":
			asJSON = true
		case "--cached":
			cached = true
		case "--days":
			if i+1 >= len(args) {
				i18n.Sae("gtmux insights review: --days requires a number (0 for all)", "gtmux insights review: --days 需要数字（0 表示全部）")
				return 2
			}
			i++
			n, err := strconv.Atoi(args[i])
			if err != nil || n < 0 {
				i18n.Sae("gtmux insights review: invalid --days "+args[i], "gtmux insights review: 无效的 --days 参数 "+args[i])
				return 2
			}
			days = insights.NormalizeDays(n)
		case "--agent":
			if i+1 >= len(args) {
				i18n.Sae("gtmux insights review: --agent requires a value", "gtmux insights review: --agent 需要参数值")
				return 2
			}
			i++
			agent = strings.TrimSpace(args[i])
		case "--project":
			if i+1 >= len(args) {
				i18n.Sae("gtmux insights review: --project requires a value", "gtmux insights review: --project 需要参数值")
				return 2
			}
			i++
			project = strings.TrimSpace(args[i])
		default:
			i18n.Sae("gtmux insights review: unknown option "+args[i], "gtmux insights review: 未知选项 "+args[i])
			return 2
		}
	}

	var rev insights.ReviewReport
	if cached {
		prev, err := loadInsightsLatestReview()
		if err != nil {
			i18n.Sae("gtmux insights review: "+err.Error(), "gtmux insights review: "+err.Error())
			return 1
		}
		if prev == nil {
			if asJSON {
				fmt.Println(`{"review":null}`)
				return 0
			}
			fmt.Println(i18n.Tr("No cached coaching review yet. Run `gtmux insights review` to generate one.", "暂无已生成的复盘缓存，请运行 `gtmux insights review` 生成。"))
			return 0
		}
		rev = *prev
	} else {
		var err error
		rev, err = runInsightsReview(days, agent, project)
		if err != nil {
			i18n.Sae("gtmux insights review: "+err.Error(), "gtmux insights review: "+err.Error())
			return 1
		}
	}

	if asJSON {
		b, _ := json.Marshal(rev)
		fmt.Println(string(b))
		return 0
	}
	renderInsightsReviewText(rev)
	return 0
}

func renderInsightsReviewText(rev insights.ReviewReport) {
	fmt.Printf("%s · %s\n", i18n.Tr("gtmux insights review", "gtmux 会话复盘"), rev.ID)
	fmt.Printf("  %s\n", rev.Headline)
	fmt.Printf("  %s: %d  ·  %s: %d\n",
		i18n.Tr("Sampled sessions", "抽样会话"), rev.SampledSessions,
		i18n.Tr("Redacted spans", "脱敏命中"), rev.RedactedHits,
	)
	if len(rev.Strengths) > 0 {
		fmt.Println("\n" + i18n.Tr("Strengths:", "做得好的地方："))
		for _, item := range rev.Strengths {
			fmt.Printf("  + %s (%s)\n    %s\n", item.Title, item.Metric, item.Evidence)
		}
	}
	if len(rev.Improvements) > 0 {
		fmt.Println("\n" + i18n.Tr("Friction & improvements:", "主要摩擦与改进点："))
		for _, item := range rev.Improvements {
			fmt.Printf("  ! %s (%s)\n    %s\n", item.Title, item.Metric, item.Evidence)
		}
	}
	if len(rev.Recommendations) > 0 {
		fmt.Println("\n" + i18n.Tr("Actionable recommendations:", "下次可以试试："))
		for _, rec := range rev.Recommendations {
			saved := ""
			if rec.SavedToKB {
				saved = " [KB]"
			}
			fmt.Printf("  * [%s] %s%s\n    %s\n", rec.Topic, rec.Title, saved, rec.Lesson)
		}
	}
}

func renderInsightsSessionsText(res insights.SessionsResponse) {
	fmt.Printf("%s (%d)\n", i18n.Tr("gtmux insights · sessions", "gtmux 会话洞察 · 会话明细"), res.Total)
	for _, s := range res.Sessions {
		status := ""
		if s.Corrections > 0 {
			status = fmt.Sprintf(i18n.Tr(" · corrections %d (%.1f%%)", " · 纠偏 %d 次（%.1f%%）"), s.Corrections, s.CorrectionRate*100)
		}
		if s.SourceDeleted {
			status += " · " + i18n.Tr("Original log removed", "原日志已清理")
		}
		fmt.Printf(i18n.Tr("  [%2d] %-7s %-16s %3d prompts  %2d errs  %2d loops  %s%s\n", "  [%2d] %-7s %-16s %3d 条提示  %2d 次失败  连续失败 %2d 组  %s%s\n"),
			s.FrictionScore, s.Agent, s.Project, s.Prompts, s.ToolErrors, s.ToolLoops, s.SessionID, status)
	}
}

func formatCompactTokens(n int64) string {
	switch {
	case n >= 1_000_000_000:
		return fmt.Sprintf("%.1fB", float64(n)/1e9)
	case n >= 1_000_000:
		return fmt.Sprintf("%.1fM", float64(n)/1e6)
	case n >= 1_000:
		return fmt.Sprintf("%.1fK", float64(n)/1e3)
	default:
		return strconv.FormatInt(n, 10)
	}
}
