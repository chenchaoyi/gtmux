package app

import (
	"fmt"
	"strings"

	"github.com/chenchaoyi/gtmux/internal/i18n"
	"github.com/chenchaoyi/gtmux/internal/resume"
)

type resumeAttempt struct {
	Pane, Loc, State string
	IssueState       string
	Record, Before   resume.Record
	IssuedAt         int64
	Native           *resume.NativeRestoreAttempt
}

type resumeAttemptCounts struct {
	Confirmed int
	Running   int
	Pending   int
	Skipped   int
}

// renderRestoreSection renders a bounded section header (`── Title ────────`)
// with zero ANSI escape sequences so output stays clean on TTYs and pipes alike.
func renderRestoreSection(title string, width int) string {
	width = maxInt(20, min(width, 100))
	lead := "── " + restoreInline(title) + " "
	w := i18n.DispWidth(lead)
	if w >= width {
		return i18n.TruncDisp(lead, width) + "\n"
	}
	return lead + strings.Repeat("─", width-w) + "\n"
}

func resumeAttemptConfirmed(attempt resumeAttempt, current resume.Record, live bool) bool {
	if attempt.Native != nil {
		if live && attempt.Record.Frontend != "" {
			return resume.ConfirmManagedRestoreAttempt(*attempt.Native, current)
		}
		return live && resume.ConfirmNativeRestoreAttempt(*attempt.Native, current)
	}
	return live && current.Agent == attempt.Record.Agent && current.SessionID == attempt.Record.SessionID &&
		current.HomeID == attempt.Record.HomeID && current.UpdatedAt >= attempt.IssuedAt &&
		(current.Frontend != "" && current.Frontend != attempt.Before.Frontend || current.UpdatedAt > attempt.Before.UpdatedAt)
}

func resumeStateLabel(state string) string {
	switch state {
	case "confirmed":
		return i18n.Tr("Confirmed", "已确认")
	case "process-running":
		return i18n.Tr("Process running · awaiting conversation binding", "进程运行中 · 等待会话绑定")
	case "launching":
		return i18n.Tr("Command sent · awaiting startup", "命令已发送 · 等待启动")
	case "pending":
		return i18n.Tr("Command sent · awaiting startup", "命令已发送 · 待启动确认")
	case "startup-timeout":
		return i18n.Tr("Startup wait timed out · inspect pane; no automatic replay", "启动等待已超时 · 请检查窗格，不会自动重发")
	case "cancelled":
		return i18n.Tr("Startup queue cancelled · no further commands sent", "启动队列已取消 · 不再发送后续命令")
	case "prefilled":
		return i18n.Tr("Prefilled · press Enter in pane", "已预填 · 到窗格按回车")
	case "unknown":
		return i18n.Tr("Result unknown · inspect the original pane; no automatic replay", "结果未知 · 请检查原窗格，不会自动重发")
	case "already-attempted":
		return i18n.Tr("Already attempted this boot · inspect the original pane", "本次开机已尝试恢复 · 请检查原窗格")
	case "executable-unavailable":
		return i18n.Tr("Deferred · native executable could not be verified", "暂缓恢复 · 无法核实原生可执行文件")
	case "managed-frontend-unavailable":
		return i18n.Tr("Deferred · managed Codex bridge unavailable", "暂缓恢复 · Codex 会话桥接不可用")
	case "incumbent-unavailable":
		return i18n.Tr("Deferred · saved pane ownership could not be read", "暂缓恢复 · 无法读取窗格归属记录")
	case "capability-unknown", "reservation-unavailable":
		return i18n.Tr("Deferred · startup could not be safely prepared", "暂缓恢复 · 尚无法安全准备启动")
	case "target-changed":
		return i18n.Tr("Skipped · target changed before sending", "已跳过 · 发送前目标发生变化")
	case "missing":
		return i18n.Tr("Skipped · no saved conversation", "已跳过 · 对话尚未保存或已不存在")
	case "unreadable":
		return i18n.Tr("Skipped · history unreadable", "已跳过 · 无法读取历史")
	case "invalid":
		return i18n.Tr("Skipped · invalid history", "已跳过 · 历史文件无效")
	case "foreign-home":
		return i18n.Tr("Skipped · different Codex home", "已跳过 · Codex 存储目录不同")
	}
	return i18n.Tr("Command could not be sent", "恢复命令未能发送")
}

func resumeStateGlyph(state string) string {
	switch state {
	case "confirmed":
		return "✓"
	case "process-running":
		return "●"
	case "launching", "pending":
		return "→"
	case "prefilled":
		return "↻"
	case "startup-timeout", "unknown", "send-failed":
		return "⚠"
	default:
		return "×"
	}
}

func resumeAttemptCountsDetailed(attempts []resumeAttempt) resumeAttemptCounts {
	var c resumeAttemptCounts
	for _, a := range attempts {
		switch {
		case a.State == "confirmed":
			c.Confirmed++
		case a.State == "process-running":
			c.Running++
		case a.State == "launching", a.State == "pending", a.State == "prefilled",
			a.State == "startup-timeout" && a.IssueState == "pending":
			c.Pending++
		default:
			c.Skipped++
		}
	}
	return c
}

func formatResumeTotals(c resumeAttemptCounts) string {
	if c.Running > 0 {
		return fmt.Sprintf(i18n.Tr(
			"%d confirmed · %d running · %d pending · %d skipped/failed",
			"%d 个已确认 · %d 个进程运行中 · %d 个待确认 · %d 个跳过或失败"),
			c.Confirmed, c.Running, c.Pending, c.Skipped)
	}
	return fmt.Sprintf(i18n.Tr(
		"%d confirmed · %d pending · %d skipped/failed",
		"%d 个已确认 · %d 个待确认 · %d 个跳过或失败"),
		c.Confirmed, c.Pending, c.Skipped)
}

func resumeAttemptAgentTag(a resumeAttempt) string {
	return restoreInline(a.Record.Agent)
}

func resumeAttemptLabel(a resumeAttempt) string {
	if a.State == "process-running" {
		if !agentConfirmsByHook(a.Record.Agent) {
			return i18n.Tr("Process running · binds after first turn", "进程运行中 · 首轮交互后绑定")
		}
		return i18n.Tr("Process running · awaiting conversation binding", "进程运行中 · 等待会话绑定")
	}
	label := resumeStateLabel(a.State)
	if a.IssueState != a.State && (a.IssueState == "unknown" || a.IssueState == "send-failed") {
		label = resumeStateLabel(a.IssueState) + " · " + label
	}
	return label
}

func resumeAttemptDisplayName(a resumeAttempt) string {
	if a.Loc != "" {
		return restoreInline(a.Loc)
	}
	return restoreInline(a.Pane)
}

func resumeRowCols(width int, hasAgent bool) (nameW, paneW, agentW int, tabular bool) {
	if width < 56 {
		return 0, 0, 0, false
	}
	if width < 72 {
		nameW = min(18, maxInt(12, width/4))
	} else {
		nameW = min(30, maxInt(16, width/3))
	}
	paneW = 5
	if hasAgent {
		agentW = 7
	}
	return nameW, paneW, agentW, true
}

// renderResumeStreamHeader renders the column header matching renderResumeProgress.
func renderResumeStreamHeader(width int) string {
	width = maxInt(20, min(width, 100))
	nameW, paneW, agentW, tabular := resumeRowCols(width, true)
	if !tabular {
		return ""
	}
	statusW := maxInt(6, width-2-nameW-2-paneW-1-agentW-2)
	head := "  " +
		i18n.PadRight(i18n.TruncDisp(i18n.Tr("Session:win.pane", "会话:窗口.窗格"), nameW), nameW) + "  " +
		i18n.PadRight(i18n.Tr("Pane", "窗格"), paneW) + " " +
		i18n.PadRight(i18n.Tr("Agent", "Agent"), agentW) + "  " +
		i18n.TruncDisp(i18n.Tr("Status", "状态"), statusW)
	return head + "\n  " + strings.Repeat("─", width-2) + "\n"
}

// renderResumeProgress formats one terminal progress line before the serial gate can start B.
func renderResumeProgress(a resumeAttempt, width int) string {
	width = maxInt(20, min(width, 100))
	glyph := resumeStateGlyph(a.State)
	name := resumeAttemptDisplayName(a)
	pane := restoreInline(a.Pane)
	agent := resumeAttemptAgentTag(a)
	label := resumeAttemptLabel(a)

	nameW, paneW, agentW, tabular := resumeRowCols(width, true)
	if !tabular {
		parts := []string{glyph + " " + name}
		if pane != "" {
			parts = append(parts, pane)
		}
		if agent != "" {
			parts = append(parts, agent)
		}
		parts = append(parts, label)
		return strings.Join(wrapRestoreCell(strings.Join(parts, " · "), width), "\n") + "\n"
	}
	prefix := glyph + " " +
		i18n.PadRight(i18n.TruncDisp(name, nameW), nameW) + "  " +
		i18n.PadRight(i18n.TruncDisp(pane, paneW), paneW) + " " +
		i18n.PadRight(i18n.TruncDisp(agent, agentW), agentW) + "  "
	indent := i18n.DispWidth(prefix)
	statusW := maxInt(8, width-indent)
	var b strings.Builder
	for i, part := range wrapRestoreCell(label, statusW) {
		if i == 0 {
			b.WriteString(prefix + part + "\n")
		} else {
			b.WriteString(strings.Repeat(" ", indent) + part + "\n")
		}
	}
	return b.String()
}

func renderResumeAttempts(attempts []resumeAttempt, width int) string {
	return renderResumeReport(attempts, width, false)
}

// renderResumeSummary renders a priority-ordered, grouped post-settle summary so
// users see exceptions first and healthy confirmed/running groups cleanly without
// repetitive per-pane boilerplate.
func renderResumeSummary(attempts, settled []resumeAttempt, width int) string {
	_ = settled
	return renderResumeReport(attempts, width, true)
}

func renderResumeReport(attempts []resumeAttempt, width int, postStream bool) string {
	if len(attempts) == 0 {
		return ""
	}
	width = maxInt(20, min(width, 100))
	counts := resumeAttemptCountsDetailed(attempts)
	var b strings.Builder
	if postStream {
		b.WriteByte('\n')
	}
	line := func(s string) {
		for _, part := range wrapRestoreCell(s, width) {
			b.WriteString(part + "\n")
		}
	}
	indentedLine := func(indent, s string) {
		iw := i18n.DispWidth(indent)
		for _, part := range wrapRestoreCell(s, maxInt(1, width-iw)) {
			b.WriteString(indent + part + "\n")
		}
	}

	line(i18n.Tr("Conversation startup", "对话启动结果") + " · " + formatResumeTotals(counts))

	hasAgent := false
	var attention, skipped, confirmed, running, prefilled []resumeAttempt
	for _, a := range attempts {
		if a.Record.Agent != "" {
			hasAgent = true
		}
		switch a.State {
		case "confirmed":
			confirmed = append(confirmed, a)
		case "process-running":
			running = append(running, a)
		case "prefilled":
			prefilled = append(prefilled, a)
		case "startup-timeout", "launching", "pending", "unknown", "send-failed", "cancelled":
			attention = append(attention, a)
		default:
			skipped = append(skipped, a)
		}
	}

	nameW, paneW, agentW, tabular := resumeRowCols(width, hasAgent)
	writeGroupRow := func(a resumeAttempt, detail string) {
		name := resumeAttemptDisplayName(a)
		pane := restoreInline(a.Pane)
		agent := resumeAttemptAgentTag(a)
		if !tabular {
			parts := []string{name}
			if pane != "" {
				parts = append(parts, pane)
			}
			if agent != "" {
				parts = append(parts, agent)
			}
			if detail != "" {
				parts = append(parts, detail)
			}
			indentedLine("    ", strings.Join(parts, " · "))
			return
		}
		rowIndent := "    "
		narrowNameW := maxInt(10, nameW-2)
		prefix := rowIndent +
			i18n.PadRight(i18n.TruncDisp(name, narrowNameW), narrowNameW) + "  " +
			i18n.PadRight(i18n.TruncDisp(pane, paneW), paneW)
		if agentW > 0 {
			prefix += " " + i18n.PadRight(i18n.TruncDisp(agent, agentW), agentW)
		}
		if detail == "" {
			b.WriteString(i18n.TruncDisp(strings.TrimRight(prefix, " "), width) + "\n")
			return
		}
		prefix += "  "
		indent := i18n.DispWidth(prefix)
		detailW := maxInt(8, width-indent)
		for i, part := range wrapRestoreCell(detail, detailW) {
			if i == 0 {
				b.WriteString(prefix + part + "\n")
			} else {
				b.WriteString(strings.Repeat(" ", indent) + part + "\n")
			}
		}
	}

	if len(attention) > 0 {
		indentedLine("  ", fmt.Sprintf("⚠ "+i18n.Tr("Needs attention (%d)", "需要检查（%d）"), len(attention)))
		for _, a := range attention {
			writeGroupRow(a, resumeAttemptLabel(a))
		}
	}
	if len(skipped) > 0 {
		indentedLine("  ", fmt.Sprintf("× "+i18n.Tr("Skipped or deferred (%d)", "已跳过或暂缓（%d）"), len(skipped)))
		for _, a := range skipped {
			writeGroupRow(a, resumeAttemptLabel(a))
		}
	}
	if len(confirmed) > 0 {
		indentedLine("  ", fmt.Sprintf("✓ "+i18n.Tr("Confirmed (%d)", "已确认（%d）"), len(confirmed)))
		for _, a := range confirmed {
			writeGroupRow(a, "")
		}
	}
	if len(running) > 0 {
		allNonHook := true
		for _, a := range running {
			if agentConfirmsByHook(a.Record.Agent) {
				allNonHook = false
				break
			}
		}
		groupTitle := fmt.Sprintf("● "+i18n.Tr("Process running (%d)", "进程运行中（%d）"), len(running))
		if allNonHook {
			groupTitle = fmt.Sprintf("● "+i18n.Tr("Process running (%d · binds after first turn)", "进程运行中（%d · 首轮交互后绑定）"), len(running))
		}
		indentedLine("  ", groupTitle)
		for _, a := range running {
			note := ""
			if !allNonHook {
				if agentConfirmsByHook(a.Record.Agent) {
					note = i18n.Tr("awaiting conversation binding", "等待会话绑定")
				} else {
					note = i18n.Tr("binds after first turn", "首轮交互后绑定")
				}
			}
			writeGroupRow(a, note)
		}
	}
	if len(prefilled) > 0 {
		indentedLine("  ", fmt.Sprintf("↻ "+i18n.Tr("Prefilled (%d · press Enter in pane)", "已预填（%d · 到窗格按回车）"), len(prefilled)))
		for _, a := range prefilled {
			writeGroupRow(a, "")
		}
	}

	if counts.Running > 0 || counts.Pending > 0 {
		line(i18n.Tr(
			"Tip: run gtmux agents to inspect live agent status.",
			"提示：可运行 gtmux agents 查看各 agent 实时状态。"))
	}
	line(i18n.Tr("Restore log: ", "恢复日志：") + restoreTraceHint)
	return b.String()
}

// Preserve complete IDs and commands even when an unbroken token is wider than
// the column. WrapDisp deliberately leaves such words intact for normal prose.
func wrapRestoreCell(text string, width int) []string {
	width = maxInt(1, width)
	var out []string
	for _, part := range i18n.WrapDisp(text, width) {
		line := ""
		for _, r := range part {
			if line != "" && i18n.DispWidth(line+string(r)) > width {
				out = append(out, line)
				line = ""
			}
			if line == "" && r == ' ' {
				continue
			}
			line += string(r)
		}
		out = append(out, line)
	}
	return out
}
