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

func countResumeAttempts(attempts []resumeAttempt) (confirmed, pending, skipped int) {
	for _, a := range attempts {
		switch {
		case a.State == "confirmed":
			confirmed++
		case a.State == "pending", a.State == "prefilled",
			a.State == "startup-timeout" && a.IssueState == "pending":
			pending++
		default:
			skipped++
		}
	}
	return confirmed, pending, skipped
}

func renderResumeAttempts(attempts []resumeAttempt, width int) string {
	if len(attempts) == 0 {
		return ""
	}
	width = maxInt(20, min(width, 100))
	confirmed, pending, skipped := countResumeAttempts(attempts)
	var b strings.Builder
	line := func(s string) {
		for _, part := range wrapRestoreCell(s, width) {
			b.WriteString(part + "\n")
		}
	}
	line(i18n.Tr("Conversation startup", "对话启动结果"))
	line(fmt.Sprintf(i18n.Tr("%d confirmed · %d pending · %d skipped/failed", "%d 个已确认 · %d 个待确认 · %d 个跳过或失败"), confirmed, pending, skipped))
	nameWidth := min(32, width/3)
	for _, a := range attempts {
		name := a.Loc
		if name == "" {
			name = a.Pane
		}
		prefix := "  " + i18n.PadRight(i18n.TruncDisp(restoreInline(name), nameWidth), nameWidth) + "  "
		label := resumeAttemptLabel(a)
		for i, part := range wrapRestoreCell(a.Pane+" · "+label, width-nameWidth-4) {
			if i == 0 {
				b.WriteString(prefix + part + "\n")
			} else {
				b.WriteString(strings.Repeat(" ", nameWidth+4) + part + "\n")
			}
		}
	}
	line(i18n.Tr("Details: ", "详细记录：") + restoreTraceHint)
	return b.String()
}

// renderResumeSummary renders a compact post-stream summary without repeating
// every per-pane row already printed during serial launch.
func renderResumeSummary(attempts, settled []resumeAttempt, width int) string {
	if len(attempts) == 0 {
		return ""
	}
	width = maxInt(20, min(width, 100))
	confirmed, pending, skipped := countResumeAttempts(attempts)
	var b strings.Builder
	line := func(s string) {
		for _, part := range wrapRestoreCell(s, width) {
			b.WriteString(part + "\n")
		}
	}
	line(i18n.Tr("Conversation startup", "对话启动结果"))
	line(fmt.Sprintf(i18n.Tr("%d confirmed · %d pending · %d skipped/failed", "%d 个已确认 · %d 个待确认 · %d 个跳过或失败"), confirmed, pending, skipped))
	if len(settled) > 0 {
		line(i18n.Tr("Confirmed after launch:", "启动后已确认："))
		nameWidth := min(32, width/3)
		for _, a := range settled {
			name := a.Loc
			if name == "" {
				name = a.Pane
			}
			prefix := "  " + i18n.PadRight(i18n.TruncDisp(restoreInline(name), nameWidth), nameWidth) + "  "
			for i, part := range wrapRestoreCell(a.Pane+" · "+resumeStateLabel("confirmed"), width-nameWidth-4) {
				if i == 0 {
					b.WriteString(prefix + part + "\n")
				} else {
					b.WriteString(strings.Repeat(" ", nameWidth+4) + part + "\n")
				}
			}
		}
	}
	if pending > 0 {
		line(i18n.Tr(
			"Some agents confirm after their first turn; run gtmux agents to check status.",
			"部分 agent（如 Antigravity）在首轮交互前不会上报启动事件，可运行 gtmux agents 查看状态。"))
	}
	line(i18n.Tr("Details: ", "详细记录：") + restoreTraceHint)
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
			line += string(r)
		}
		out = append(out, line)
	}
	return out
}

func resumeAttemptLabel(a resumeAttempt) string {
	label := resumeStateLabel(a.State)
	if a.IssueState != a.State && (a.IssueState == "unknown" || a.IssueState == "send-failed") {
		label = resumeStateLabel(a.IssueState) + " · " + label
	}
	return label
}

// os.Stdout writes this terminal result before the serial gate can start B.
func renderResumeProgress(a resumeAttempt, width int) string {
	return strings.Join(wrapRestoreCell(restoreInline(a.Loc)+" · "+a.Pane+" · "+resumeAttemptLabel(a), width), "\n") + "\n"
}
