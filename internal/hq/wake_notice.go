package hq

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/chenchaoyi/gtmux/internal/diag"
	"github.com/chenchaoyi/gtmux/internal/hqnudge"
	"github.com/chenchaoyi/gtmux/internal/hqsurface"
	"github.com/chenchaoyi/gtmux/internal/i18n"
	"github.com/chenchaoyi/gtmux/internal/notify"
	"github.com/chenchaoyi/gtmux/internal/state"
)

const wakeNoticeInterval = int64((15 * time.Minute) / time.Second)
const wakeNoticeLedgerLimit = 128 << 10
const channelWakeAttentionID = "channel/wake-delivery"

var errWakeNoticeLedgerTooLarge = errors.New("wake notice state exceeds the size limit")

type WorkspaceAttention struct {
	MatterID   string
	EvidenceID string
	NeedsUser  bool
}

var wakeDesktopNotice = notify.TrySend
var writeWakeNoticeLedger = state.WritePrivateFile

type wakeNotice struct {
	message           string
	desktopID         string
	observedAt        int64 // zero for conditions without an occurrence timestamp
	workspaceDecision bool
}

func watchWakeHealth(now int64, view hqnudge.Health) {
	alerts := make(map[string]wakeNotice)
	for _, issue := range view.Issues {
		if issue.Reason == "submission-unknown" || issue.Reason == "terminal-submission-unknown" {
			// Standalone past RPC uncertainty is retained in ReadHealth / doctor and
			// reconciled automatically; do not page the desktop unless the channel blocks.
			continue
		}
		why, action := wakeIssueAdvice(issue.Reason)
		obs := wakeObservedAt(issue.FirstAt)
		timing := fmt.Sprintf(i18n.Tr("First observed %s", "首次出现于 %s"), obs)
		if issue.Reason == "accepted-unverified" {
			timing = fmt.Sprintf(i18n.Tr("Latest proof deadline %s", "最近核验截止于 %s"), wakeObservedAt(issue.LastAt))
		}
		if issue.Reason == "stalled" {
			if cause := wakeHeldCause(); cause != "" {
				why = wakeHeldCauseDisplay(cause)
				action = wakeNotifyMessage(cause)
			}
		}
		sep := i18n.Tr(". ", "。")
		end := i18n.Tr("", "")
		msg := fmt.Sprintf("%s.%s%s", why+"", " "+timing+". ", action)
		if i18n.Lang() == "zh" {
			_ = sep
			_ = end
			msg = fmt.Sprintf("%s（%s）。%s", why, timing, strings.TrimSuffix(action, "。")) + "。"
		}
		alerts[issue.Reason] = wakeNotice{
			desktopID:  channelWakeAttentionID,
			message:    msg,
			observedAt: wakeNoticeOccurrence(issue),
		}
	}
	summary := fmt.Sprintf(
		i18n.Tr("%d queued, %d uncertain, %d retained refusals.", "当前队列：%d 待投递，%d 待核销，%d 留存拒绝。"),
		view.Queued, view.Uncertain, view.Refused,
	)
	title := i18n.Tr("HQ wake delivery needs attention", "HQ 唤醒投递需要处理")
	publishWakeNotices("channel", title, alerts, now, len(alerts), summary)
}

func wakeHeldCauseDisplay(cause string) string {
	if i18n.Lang() != "zh" {
		return cause
	}
	switch {
	case strings.Contains(cause, "feedback survey"):
		return "可选的 CLI 体验评分条占住了 HQ 输入框"
	case strings.Contains(cause, "waiting for user input"):
		return "HQ 正在等待用户输入"
	case strings.Contains(cause, "busy or its active marker"):
		return "HQ 窗格处于忙碌状态或活跃标记尚未清除"
	case strings.Contains(cause, "copy-mode"):
		return "HQ 窗格处于滚动复制模式（copy-mode）"
	case strings.Contains(cause, "unsent text"):
		return "HQ 窗格输入框内有未提交草稿"
	case strings.Contains(cause, "no input box"):
		return "无法在 HQ 窗格读取到输入框"
	default:
		return cause
	}
}

func wakeNoticeOccurrence(issue hqnudge.WakeIssue) int64 {
	switch issue.Reason {
	case "claim-conflict", "terminal-draft-blocked":
		// A rescan can keep seeing the same conflict.
		return issue.FirstAt
	case "accepted-unverified", "queue-pressure", "input-refused", "retry-exhausted", "observation-archived",
		"submission-unknown", "terminal-submission-unknown":
		// These timestamps advance for recorded incidents, not retained file counts.
		return issue.LastAt
	default:
		return 0
	}
}

// WatchWorkspaceAttention projects actionable workbench state independently of
// the pane and wake transport. Routine recheck clocks stay in the workspace.
func WatchWorkspaceAttention(now int64, rows []WorkspaceAttention) {
	alerts := make(map[string]wakeNotice, len(rows))
	for _, row := range rows {
		action := i18n.Tr("Review the saved attempt before retrying", "重试前请先核对已保存的尝试记录")
		reason := "blocked"
		if row.NeedsUser {
			action = i18n.Tr("Answer the pending question", "请答复待确认的问题")
			reason = "decision"
		}
		key := row.MatterID + "@" + reason + "@" + row.EvidenceID
		msg := fmt.Sprintf("%s in the HQ workspace for %s.", action, row.MatterID)
		if i18n.Lang() == "zh" {
			msg = fmt.Sprintf("事项 %s 需要处理：%s（打开 HQ 工作台查看）。", row.MatterID, action)
		}
		alerts[key] = wakeNotice{
			desktopID:         "workspace/" + row.MatterID,
			message:           msg,
			workspaceDecision: row.NeedsUser,
		}
	}
	publishWakeNotices("workspace", i18n.Tr("HQ workspace needs attention", "HQ 工作台需要处理"), alerts, now, 8, "")
}

func wakeObservedAt(at int64) string {
	if at <= 0 {
		return i18n.Tr("at this check", "本次检查时")
	}
	if i18n.Lang() == "zh" {
		return time.Unix(at, 0).Local().Format("01-02 15:04")
	}
	return time.Unix(at, 0).Format(time.RFC3339)
}

func wakeIssueAdvice(reason string) (string, string) {
	switch reason {
	case "claim-conflict":
		return i18n.Tr("A wake generation conflicts with retained evidence", "唤醒投递版本与留存记录不一致"),
			i18n.Tr("Independent wakes can continue. Verify the original receipts before deciding whether to retire the conflicting evidence.",
				"新的独立唤醒照常投递，可在空闲时运行 gtmux doctor 查看留存记录。")
	case "recovery-evidence":
		return i18n.Tr("Wake recovery evidence could not be safely read", "唤醒恢复记录读取异常"),
			i18n.Tr("Automatic dispatch is held. Inspect the local diagnostics and recover the original evidence before making a new attempt.",
				"自动投递已暂停保护，请运行 gtmux doctor 检查本地状态目录。")
	case "queue-io":
		return i18n.Tr("Wake queue I/O failed", "唤醒队列读写失败"),
			i18n.Tr("Check the reported state path or available space. Use the original workspace matter for urgent work.",
				"请检查磁盘剩余空间或状态目录权限。")
	case "queue-pressure":
		return i18n.Tr("Wake queue capacity was exceeded", "唤醒队列已达容量上限"),
			i18n.Tr("The scheduler keeps higher-priority work. Open the workspace to inspect due matters and verify which still need a report.",
				"高优先级事项已优先保留，请打开 HQ 窗格检查是否有长期阻塞。")
	case "retry-exhausted":
		return i18n.Tr("A wake reached its safe retry limit", "唤醒投递已达安全重试上限"),
			i18n.Tr("The original is retained. Check whether the workspace matter still needs action before deciding on a new attempt.",
				"原记录已安全保留，请打开 HQ 工作台确认事项是否仍需跟进。")
	case "target-unavailable":
		return i18n.Tr("The HQ pane identity could not be verified", "无法确认当前 HQ 窗格身份"),
			i18n.Tr("Automatic input remains queued. Reopen the original HQ conversation or verify the current attachment.",
				"待投递唤醒已暂存排队，请重新打开或恢复 HQ 会话。")
	case "input-refused":
		return i18n.Tr("A wake could not be safely submitted to its original target", "唤醒未能安全提交至原目标 HQ 窗格"),
			i18n.Tr("Verify the HQ identity and check the original workspace matter before requesting another attempt.",
				"请确认 HQ 会话状态正常后再继续。")
	case "observation-archived":
		return i18n.Tr("Some accepted wakes exceeded the active proof window", "部分已接收唤醒超出回执核验时间窗"),
			i18n.Tr("Receiver acknowledgements are retained in the local wake archive. Review the affected workspace matter before deciding on a new attempt.",
				"接收凭据已归档留存，避免自动重复投递，请查看对应工作台事项。")
	case "accepted-unverified":
		return i18n.Tr("The receiver accepted a wake without independent start or delivery evidence", "HQ 已接收唤醒，但尚未观测到独立的回合启动回执"),
			i18n.Tr("An automatic replay would risk duplication. Check the original matter and the exact receiver receipt.",
				"为避免重复触发不会自动重发，请打开 HQ 窗格确认是否已正常处理。")
	case "terminal-draft-blocked":
		return i18n.Tr("HQ may have an unsent draft", "HQ 输入框可能有未发送的消息"),
			i18n.Tr("Check the full text in HQ before sending. Automatic input has paused.", "请打开 HQ 核对完整内容后再发送。自动输入已暂停。")
	case "submission-unknown", "terminal-submission-unknown":
		return i18n.Tr("A submitted wake has no confirmed outcome", "一条唤醒提交结果暂未确认"),
			i18n.Tr("The original attempt is retained. Verify its receipt before deciding whether any manual action is needed.",
				"原始记录已保留并将在后续拉取后自动核销。")
	default:
		return i18n.Tr("HQ wake delivery has not progressed", "HQ 唤醒队列暂未推进"),
			i18n.Tr("Automatic drains continue to respect input guards. Verify the HQ pane and check the workspace for urgent work.",
				"自动投递仍在等待输入保护解除，请检查 HQ 窗格输入框或当前状态。")
	}
}

func publishWakeNotices(scope, title string, alerts map[string]wakeNotice, now int64, maxNew int, summary string) {
	desktopScope := scope
	if scope == "relay-continuation" {
		desktopScope = "relay"
	}
	if desktopScope == "workspace" || desktopScope == "relay" || desktopScope == "channel" {
		var active []string
		for _, notice := range alerts {
			if notice.desktopID != "" {
				active = append(active, notice.desktopID)
			}
		}
		if err := notify.SyncAttention(desktopScope, active); err != nil {
			// Do not publish an orphan request or start cooldown. A later scan
			// can present the still-active condition after the store recovers.
			diag.ReportStoreFailure("hq-attention-notice", err)
			return
		}
	}
	path := state.WorkflowPath("hqwake", "notices-"+scope+".json")
	previous, readErr := readWakeNotices(path)
	workspace := scope == "workspace"
	if workspace {
		previous, readErr = reconcileWorkspaceNoticeLedger(path, previous, alerts, readErr)
	}
	diag.ReportStoreFailure("hq-wake-notices", readErr)
	ledgerWritable := !workspace || readErr == nil
	next := make(map[string]int64, len(alerts))
	type candidate struct {
		key  string
		last int64
	}
	var ready []candidate
	for key, notice := range alerts {
		if notice.workspaceDecision && !ledgerWritable {
			continue // an unreadable record cannot authorize another attempt
		}
		last, attempted := previous[key]
		if workspace && !notice.workspaceDecision {
			if recent, ok := workspaceNoticeDelivery.blockers[key]; ok {
				last, attempted = recent, true
			}
		}
		if notice.workspaceDecision {
			marker := workspaceNoticePendingPrefix + key
			if at, pending := previous[marker]; pending {
				next[marker] = at
				if attempted {
					next[key] = last
				}
				continue
			}
		}
		if attempted {
			next[key] = last
			if notice.workspaceDecision {
				// Legacy positive timestamps are reused across upgrade.
				if last >= 0 {
					continue
				}
				last = -last // a recorded queue refusal can retry after cooldown
			}
			if notice.observedAt > 0 && notice.observedAt <= last && now >= last {
				continue
			}
		}
		if !attempted || now < last || now-last >= wakeNoticeInterval {
			ready = append(ready, candidate{key: key, last: last})
		}
	}
	sort.Slice(ready, func(i, j int) bool {
		a, b := ready[i], ready[j]
		if a.last == b.last {
			return a.key < b.key
		}
		return a.last < b.last
	})
	changed := !maps.Equal(next, previous)
	selected := ready[:min(maxNew, len(ready))]
	if workspace {
		selected = ready // Skipped reservations do not use a sending slot.
	}
	queued := false
	if summary != "" && len(selected) > 0 {
		lines := []string{summary}
		for _, item := range selected {
			lines = append(lines, alerts[item.key].message)
		}
		summaryID := ""
		if desktopScope == "channel" {
			summaryID = channelWakeAttentionID
		}
		queued = sendWakeNotice(title, strings.Join(lines, "\n"), summaryID, now)
	}
	sent := 0
	for _, item := range selected {
		if sent >= maxNew {
			break
		}
		key := item.key
		notice := alerts[key]
		if notice.workspaceDecision {
			if !ledgerWritable {
				continue
			}
			old, exists := next[key]
			reserveWorkspaceNotice(next, key, now)
			if err := saveWakeNotices(path, next); err != nil {
				repair := workspaceNoticeRepair{key: key, reservedAt: now, value: old, keep: exists}
				repair.apply(next)
				if !errors.Is(err, errWakeNoticeLedgerTooLarge) {
					workspaceNoticeDelivery.repair = &repair
				}
				diag.ReportStoreFailure("hq-wake-notices", err)
				ledgerWritable = false
				continue
			}
		}
		if summary == "" {
			queued = sendWakeNotice(title, notice.message, notice.desktopID, now)
		}
		outcome := diag.OK
		if !queued {
			outcome = diag.Refused
		}
		diag.For("hq").Act("act.wake.notice", "system", scope, outcome, "HQ independent notice",
			"reason", key, "desktop_queued", queued)
		sent++
		if !notice.workspaceDecision {
			next[key] = now
			changed = true
			if workspace {
				workspaceNoticeDelivery.blockers[key] = now
			}
			continue
		}
		result := workspaceNoticeRepair{key: key, reservedAt: now, value: now, keep: true}
		if !queued {
			result.value = -now // a known refusal keeps the original retry time
		}
		result.apply(next)
		if err := saveWakeNotices(path, next); err != nil {
			workspaceNoticeDelivery.repair = &result
			diag.ReportStoreFailure("hq-wake-notices", err)
			ledgerWritable = false
		}
		changed = false // the decision write includes any earlier blocker attempts
	}
	if !changed || !ledgerWritable {
		return
	}
	diag.ReportStoreFailure("hq-wake-notices", saveWakeNotices(path, next))
}

func saveWakeNotices(path string, notices map[string]int64) error {
	data, err := json.Marshal(notices)
	if err != nil {
		return err
	}
	if len(data) > wakeNoticeLedgerLimit {
		return errWakeNoticeLedgerTooLarge
	}
	return writeWakeNoticeLedger(path, data)
}

func sendWakeNotice(title, message, identity string, now int64) bool {
	journalDegradation(hqsurface.ControlWakeDegraded, message, now)
	return wakeDesktopNotice(notify.Options{Kind: "attention", Title: title, Subtitle: "gtmux", Message: message, AttentionID: identity})
}

func readWakeNotices(path string) (map[string]int64, error) {
	f, err := state.OpenPrivateRead(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, wakeNoticeLedgerLimit+1))
	if err != nil {
		return nil, err
	}
	if len(data) > wakeNoticeLedgerLimit {
		return nil, errWakeNoticeLedgerTooLarge
	}
	var previous map[string]int64
	err = json.Unmarshal(data, &previous)
	return previous, err
}

// RelayAttention identifies a durable source waiting for an HQ claim. A
// reservation records eligibility and says nothing about delivery.
type RelayAttention struct {
	ID         string
	Since      int64
	ReservedAt int64
	Unverified bool
}

func WatchRelayAttention(now int64, rows []RelayAttention) {
	alerts := make(map[string]wakeNotice, len(rows))
	for _, row := range rows {
		reason := "unreserved"
		detail := i18n.Tr("HQ has not reserved a delivery attempt.", "HQ 尚未登记接收该汇报。")
		if row.ReservedAt > 0 {
			reason = "unclaimed"
			detail = i18n.Tr("HQ has not claimed this report.", "HQ 尚未认领该汇报。")
		}
		if row.Unverified {
			reason = "unverified"
			detail = i18n.Tr("HQ could not verify who has claimed this report.", "无法核实该汇报当前的认领状态。")
		}
		key := fmt.Sprintf("%s@%d@%s", row.ID, row.Since, reason)
		msg := fmt.Sprintf("%s Review the original if it needs action: gtmux relay show %s", detail, row.ID)
		if i18n.Lang() == "zh" {
			msg = fmt.Sprintf("%s如需立即处理，可查看原文：gtmux relay show %s", detail, row.ID)
		}
		alerts[key] = wakeNotice{desktopID: "relay/" + row.ID, message: msg}
	}
	publishWakeNotices("relay-continuation", i18n.Tr("HQ report still needs attention", "HQ 汇报仍待处理"), alerts, now, 8, "")
}
