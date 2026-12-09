package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/chenchaoyi/gtmux/internal/agentclient"
	"github.com/chenchaoyi/gtmux/internal/agents"
	"github.com/chenchaoyi/gtmux/internal/artifact"
	"github.com/chenchaoyi/gtmux/internal/diag"
	"github.com/chenchaoyi/gtmux/internal/dispatch"
	"github.com/chenchaoyi/gtmux/internal/dispatchbridge"
	"github.com/chenchaoyi/gtmux/internal/events"
	"github.com/chenchaoyi/gtmux/internal/hostplatform"
	"github.com/chenchaoyi/gtmux/internal/hq"
	"github.com/chenchaoyi/gtmux/internal/hqpane"
	"github.com/chenchaoyi/gtmux/internal/humanize"
	"github.com/chenchaoyi/gtmux/internal/i18n"
	"github.com/chenchaoyi/gtmux/internal/knowledge"
	"github.com/chenchaoyi/gtmux/internal/radar"
	"github.com/chenchaoyi/gtmux/internal/resume"
	"github.com/chenchaoyi/gtmux/internal/server"
	"github.com/chenchaoyi/gtmux/internal/servermode"
	"github.com/chenchaoyi/gtmux/internal/state"
	"github.com/chenchaoyi/gtmux/internal/terminal"
	"github.com/chenchaoyi/gtmux/internal/tmux"
	"github.com/chenchaoyi/gtmux/internal/transcript"
)

// check status levels.
const (
	stOK   = iota // ✓ good
	stRec         // ⚠ recommended (a feature degrades without it)
	stMiss        // ✗ blocking (a core feature breaks without it)
	stInfo        // · neutral note
)

// dcheck is one rendered row: a status, a short label, the current value, and a
// dim one-line "why it matters" note.
type dcheck struct {
	status             int
	label, value, note string
}

// dsection groups related checks under a heading.
type dsection struct {
	title string
	rows  []dcheck
}

func statusGlyph(status int) (glyph, color string) {
	switch status {
	case stRec:
		return "⚠", i18n.Yellow
	case stMiss:
		return "✗", i18n.Red
	case stInfo:
		return "·", i18n.Dim
	default:
		return "✓", i18n.Green
	}
}

// cmdDoctor implements `gtmux doctor`: a grouped, READ-ONLY health check (Layer 1)
// mapping each gtmux feature to the tmux / terminal / hook prerequisite it needs.
// With `--fix` it then walks the recommended fixes, explaining and confirming each
// one (Layer 2, see doctorFix); `--yes` applies them all without prompting.
func cmdDoctor(args []string) int { return cmdDoctorWithAdmission(args, false) }

func cmdDoctorWithAdmission(args []string, needsAdmissionForFix bool) int {
	for _, flag := range args {
		if layoutDoctorFlag(flag) {
			if len(args) != 1 {
				i18n.Sae("doctor: each storage layout flag must be used alone", "doctor：数据布局参数必须单独使用")
				return 2
			}
			return cmdDoctorLayout(flag)
		}
	}
	fix, yes := false, false
	jsonOut, noPrompt, inTerminal := false, false, false
	bundle, bundlePath, withEvents := false, "", false
	forceProgress := false
	pruneProfileLocks := false
	for i := 0; i < len(args); i++ {
		switch a := args[i]; {
		case a == "-h" || a == "--help":
			commandHelp("doctor")
			return 0
		case a == "--json":
			jsonOut = true
		case a == "--no-prompt":
			noPrompt = true
		case a == "--terminal":
			inTerminal = true
		case a == "--fix":
			fix = true
		case a == "--progress":
			forceProgress = true
		case a == "--prune-profile-locks":
			pruneProfileLocks = true
		case a == "-y" || a == "--yes":
			yes = true
		case a == "--bundle":
			bundle = true
			if i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
				i++
				bundlePath = args[i]
			}
		case strings.HasPrefix(a, "--bundle="):
			bundle, bundlePath = true, strings.TrimPrefix(a, "--bundle=")
		case a == "--with-events":
			withEvents = true
		default:
			i18n.Sae("gtmux doctor: unknown option '"+a+"'", "gtmux doctor: 未知选项 '"+a+"'")
			return 2
		}
	}
	if pruneProfileLocks {
		if len(args) != 1 {
			i18n.Sae("doctor: --prune-profile-locks must be used on its own", "doctor：--prune-profile-locks 需单独使用")
			return 2
		}
		return doctorPruneProfileLocks(confirmRisky)
	}
	if withEvents && !bundle {
		i18n.Sae("gtmux doctor: --with-events goes with --bundle", "gtmux doctor：--with-events 要和 --bundle 一起用")
		return 2
	}

	if yes && !fix {
		i18n.Sae("gtmux doctor: --yes requires --fix", "gtmux doctor：--yes 需配合 --fix 使用")
		return 2
	}
	if (jsonOut || noPrompt) && (fix || yes || bundle || withEvents || inTerminal) || inTerminal && (!fix || yes || bundle || withEvents) {
		i18n.Sae("doctor: read-only flags cannot be combined with repairs or bundles; --terminal requires --fix without --yes", "doctor：只读检查不能同时修复或打包；--terminal 需配合 --fix，不能使用 --yes")
		return 2
	}
	if inTerminal {
		if !hostplatform.Current().DesktopFocus {
			i18n.Sae("A desktop repair window is unavailable on this host. Run `gtmux doctor --fix` in the current terminal.", "此服务器不支持打开桌面修复窗口。请在当前终端运行 `gtmux doctor --fix`。")
			return 2
		}
		bin, err := os.Executable()
		if err == nil {
			_, err = terminal.Active().OpenWindow(shellQuote(bin) + " --lang=" + i18n.Lang() + " doctor --fix")
		}
		if err != nil {
			i18n.Sae("Could not open repair terminal: "+err.Error(), "无法打开修复终端："+err.Error())
			return 1
		}
		return 0
	}
	progress := doctorProgress(forceProgress)
	secs := doctorSectionsWithProgress(progress)
	if jsonOut {
		return writeDoctorJSON(os.Stdout, secs, time.Now())
	}
	if bundle {
		return doctorBundle(bundlePath, withEvents, secs)
	}

	fmt.Printf("%sgtmux doctor%s %s· %s · %s%s\n\n", i18n.Bold, i18n.Reset, i18n.Dim, runtime.GOOS, i18n.Tr("environment (read-only)", "环境检查（只读）"), i18n.Reset)
	_, rec, miss := renderSections(secs)
	renderDoctorResults(os.Stdout, secs)

	if fix {
		fmt.Println()
		return doctorFix(yes, progress)
	}
	if rec > 0 || miss > 0 {
		// Don't make the user re-run from scratch with --fix: if we're on a TTY,
		// offer to walk the fixes right here (each step still explains + asks).
		// Off a TTY (piped / CI), just print the hint and keep doctor read-only.
		if !noPrompt && isTTY() {
			fmt.Println()
			if confirm(i18n.Tr("  Review available repairs now? [Y/n] ", "  现在查看可修复项？[Y/n] ")) {
				fmt.Println()
				if needsAdmissionForFix {
					return Run([]string{"--lang=" + i18n.Lang(), "doctor", "--fix"})
				}
				return doctorFix(false, progress)
			}
			i18n.Say("  → run `gtmux doctor --fix` to apply available repairs",
				"  → 运行 `gtmux doctor --fix` 处理可修复项")
		} else {
			i18n.Say("  → run `gtmux doctor --fix` to apply available repairs",
				"  → 运行 `gtmux doctor --fix` 处理可修复项")
		}
	}
	if miss > 0 {
		return 1
	}
	return 0
}

// renderSections prints the grouped checks with aligned columns and returns the
// tally (ok / recommended / blocking).
func renderSections(secs []dsection) (ok, rec, miss int) {
	lw, vw := 0, 0
	for _, s := range secs {
		for _, r := range s.rows {
			if w := i18n.DispWidth(r.label); w > lw {
				lw = w
			}
			if w := i18n.DispWidth(r.value); w > vw {
				vw = w
			}
		}
	}
	for _, s := range secs {
		fmt.Printf("  %s%s%s\n", i18n.Bold, s.title, i18n.Reset)
		for _, r := range s.rows {
			switch r.status {
			case stOK:
				ok++
			case stRec:
				rec++
			case stMiss:
				miss++
			}
			glyph, color := statusGlyph(r.status)
			note := ""
			if r.note != "" {
				note = "   " + i18n.Dim + r.note + i18n.Reset
			}
			fmt.Printf("    %s%s%s  %s  %s%s\n",
				color, glyph, i18n.Reset,
				i18n.PadRight(r.label, lw),
				i18n.PadRight(r.value, vw), note)
		}
		fmt.Println()
	}
	return ok, rec, miss
}

// doctorProgress writes to stderr so a slow check cannot leave the command
// apparently frozen before its report. Piped output stays unchanged unless
// --progress is requested explicitly.
func doctorProgress(force bool) func(string) {
	fi, err := os.Stderr.Stat()
	if !force && (err != nil || fi.Mode()&os.ModeCharDevice == 0) {
		return nil
	}
	return func(stage string) {
		fmt.Fprintf(os.Stderr, "%s\n", stage)
	}
}

type doctorSectionCheck struct {
	title string
	check func() []dcheck
}

type doctorRowCheck struct {
	label string
	check func() dcheck
}

// announce each potentially expensive row before running it. The agent section
// contains transcript and event scans; section-level progress alone leaves a
// user staring at "5/10" without knowing which scan is slow.
func collectDoctorRows(checks []doctorRowCheck, progress func(string)) []dcheck {
	rows := make([]dcheck, 0, len(checks))
	for _, c := range checks {
		if progress != nil {
			progress(fmt.Sprintf(i18n.Tr("  Agents & notifications: %s", "  agent 与通知：%s"), c.label))
		}
		rows = append(rows, c.check())
	}
	return rows
}

// collectDoctorSections announces each stage before starting it. The callback
// remains on stderr while a probe is slow, making the last stage actionable.
func collectDoctorSections(checks []doctorSectionCheck, progress func(string)) []dsection {
	secs := make([]dsection, 0, len(checks))
	for i, c := range checks {
		if progress != nil {
			progress(fmt.Sprintf(i18n.Tr("Checking %d/%d: %s", "检查 %d/%d：%s"), i+1, len(checks), c.title))
		}
		secs = append(secs, dsection{c.title, c.check()})
	}
	return secs
}

// Keep CLI relevance separate from checking the retained hook configuration.
func doctorAgentHookChecks() []doctorRowCheck {
	var checks []doctorRowCheck
	if agentHookPresent("claude") {
		checks = append(checks,
			doctorRowCheck{i18n.Tr("Claude Code hook", "Claude Code hook"), rowClaudeHook},
			doctorRowCheck{i18n.Tr("Claude Code renderer", "Claude Code 渲染器"), rowClaudeTUI})
	}
	if agentHookPresent("codex") {
		checks = append(checks, doctorRowCheck{i18n.Tr("Codex hook", "Codex hook"), rowCodexHook})
	}
	if agentHookPresent("kimi") {
		checks = append(checks, doctorRowCheck{i18n.Tr("Kimi Code hook", "Kimi Code hook"), rowKimiHook})
	}
	for _, key := range additionalHookAgents {
		if agentHookPresent(key) {
			key := key
			checks = append(checks, doctorRowCheck{agentInstallers[key].display + " hook", func() dcheck { return rowAgentHook(key) }})
		}
	}
	if agentHookPresent("dsh") {
		checks = append(checks, doctorRowCheck{"DeepSeek Harness terminal", rowDSHTerminal})
	}
	return checks
}

// doctorSectionsWithProgress runs every check and groups rows by concern.
func doctorSectionsWithProgress(progress func(string)) []dsection {
	now := time.Now().Unix()
	checks := []doctorSectionCheck{
		// The gtmux install itself, FIRST — CLI + menu-bar app versions (a drift is the
		// first thing you see) + config validity.
		{i18n.Tr("gtmux", "gtmux"), versionChecks},
		{i18n.Tr("tmux", "tmux"), func() []dcheck {
			return append([]dcheck{rowTmux(), rowLocale()}, tmuxSettingsChecks()...)
		}},
		{i18n.Tr("Restore after reboot", "重启后恢复"), restoreRebootChecks},
		{i18n.Tr("Terminal", "终端"), terminalChecks},
		{i18n.Tr("Agents & notifications", "agent 与通知"), func() []dcheck {
			checks := doctorAgentHookChecks()
			checks = append(checks,
				doctorRowCheck{i18n.Tr("chat binding", "会话绑定"), rowStaleBindings},
				doctorRowCheck{i18n.Tr("hook traffic", "hook 通路"), rowHookSilence})
			return collectDoctorRows(checks, progress)
		}},
		// The menu-bar app is its own concern — install state + version + on-disk path.
		{i18n.Tr("Menu-bar app", "菜单栏 app"), appChecks},
		{i18n.Tr("Remote access", "远程访问"), remoteChecks},
		{i18n.Tr("Storage", "存储"), func() []dcheck {
			return []dcheck{rowWorkflowStorageLayout(), rowWakeStorage(), rowCacheStaging(), rowDiskUsage(), rowUploads(), rowArtifacts(),
				rowInputSpool(), rowInputArchive(), rowLegacyProfileLocks(), rowHQMemory(), rowHQProcessMaterials()}
		}},
		{i18n.Tr("Logs", "日志"), func() []dcheck { return logsChecks(time.Unix(now, 0)) }},
	}
	// Only for a machine that actually runs a supervisor — on any other install these
	// rows would report a cadence for a thing that does not exist.
	if fileExists(state.HQHome()) {
		checks = append(checks, doctorSectionCheck{i18n.Tr("HQ", "HQ"), func() []dcheck { return hqChecks(now) }})
	}
	return collectDoctorSections(checks, progress)
}

// hqConsumptionCheck reports whether HQ is keeping up with the event stream — the
// observability half of the consumption watermark (hq-watermark-wakes). Perception is
// silent by design in BOTH directions: a knock leaves no trace on any screen the user
// reads, and so does a knock that never lands. Before this row, "HQ has consumed nothing
// for two hours" was indistinguishable from "nothing happened for two hours", and the only
// detector was the commander noticing that a finished job went unremarked — which is
// exactly how the 2026-08-01 miss surfaced.
func hqConsumptionCheck(now int64) dcheck {
	label := i18n.Tr("event consumption", "事件消费")
	c := hq.ConsumptionStatus(now)
	switch c.State {
	case hq.MaintenanceNever:
		return dcheck{stInfo, label, i18n.Tr("nothing read yet", "尚未读取"),
			i18n.Tr("HQ has not pulled the stream yet; that is expected before its first wake",
				"HQ 还没拉过事件流，首次唤醒前属正常")}
	case hq.MaintenanceSlipped:
		value := strconv.Itoa(c.Unread) + i18n.Tr(" behind", " 条未消费")
		if c.StandingSec > 0 {
			value += " · " + humanize.AgeShort(c.StandingSec)
		}
		// Name the CAUSE when gtmux can see it. "Check the input box" is a guess, and on
		// 2026-09-02 it was the wrong one: the box was empty and the pane was scrolled
		// into copy-mode, where every knock is held (correctly) and none arrives. The
		// reason is a field gtmux already reads; it just never asked.
		if why := unreachableHQ(); why != "" {
			return dcheck{stRec, label, value, why}
		}
		return dcheck{stRec, label, value,
			i18n.Tr("HQ is not reading the events it is knocked about. Check the HQ pane for text stuck in its input box",
				"HQ 没在读敲给它的事件，检查 HQ 窗格的输入框是不是卡住了")}
	default:
		if c.Unread == 0 {
			return dcheck{stOK, label, i18n.Tr("caught up", "已跟上"),
				i18n.Tr("HQ has read the stream through its end", "HQ 已读到事件流末尾")}
		}
		return dcheck{stOK, label, strconv.Itoa(c.Unread) + i18n.Tr(" behind", " 条未消费"),
			i18n.Tr("a normal in-flight backlog; gtmux keeps knocking until HQ reads it",
				"正常的在途增量，HQ 读到之前会一直敲门")}
	}
}

// hqSessionHealthCheck reports whether the supervisor's own session is still fit to judge
// (hq-self-rotate). Every other row in this section asks about HQ's products; this one asks
// about HQ. It exists because the degradation it names — a long, near-full session starting
// to read its OWN output as input that came from outside — cannot be self-detected, so
// without a row here the only detector left is the commander noticing that HQ believed
// something he never said. That is exactly how it surfaced on 2026-08-03.
func hqSessionHealthCheck(now int64) dcheck {
	return hqSessionHealthCheckFor(hq.SessionHealthStatus(now))
}

func hqSessionHealthCheckFor(h hq.SessionHealthRow) dcheck {
	label := i18n.Tr("HQ conversation health", "HQ 对话健康")
	switch h.State {
	case hq.MaintenanceNever:
		// No live HQ, or no session recorded for it yet. Informational, NOT a warning: an
		// absent supervisor is not a degraded one, and a doctor that flagged every machine
		// with an HQ home and no HQ running would be ignored on the day it was right.
		return dcheck{stInfo, label, i18n.Tr("no live HQ", "HQ 未在运行"),
			i18n.Tr("nothing to judge; start one with `gtmux hq`", "无可判读，`gtmux hq` 可启动")}
	case hq.MaintenanceSlipped:
		// The FIGURES stay in the value column (same shape as the healthy row, so the two
		// are comparable at a glance) and the crossed threshold leads the note — it is the
		// reason, and a reader who disputes it needs to see which line was crossed.
		if !h.CanRotate {
			return dcheck{stRec, label, h.Figures(),
				i18n.Tr("Rotation threshold reached ("+h.Over+"). This HQ agent does not support automatic rotation; update the board and knowledge base, then start a new conversation manually.",
					"已达轮换阈值（"+h.Over+"）。当前 HQ agent 不支持自动轮换，请先更新态势板和知识库，再手动开启新会话。")}
		}
		if h.AutoRotate && !h.Stuck {
			return dcheck{stOK, label, h.Figures(),
				i18n.Tr("Auto-rotation is enabled ("+h.Over+"); HQ will rotate automatically when idle.",
					"已启用自动轮换（"+h.Over+"），HQ 将在合适时机自动切换新会话。")}
		}
		if h.AutoRotate && h.Stuck {
			return dcheck{stRec, label, h.Figures(),
				i18n.Tr("Auto-rotation appears stuck ("+h.Over+"). Update the board and knowledge base, then run `gtmux hq --rotate`.",
					"自动轮换疑似卡住（"+h.Over+"）。请先更新态势板和知识库，再运行 `gtmux hq --rotate` 手动切换。")}
		}
		return dcheck{stRec, label, h.Figures(),
			i18n.Tr("Rotation threshold reached ("+h.Over+"). Update the board and knowledge base, then run `gtmux hq --rotate`.",
				"已达轮换阈值（"+h.Over+"）。请先更新态势板和知识库，再运行 `gtmux hq --rotate` 开启新会话。")}
	default:
		return dcheck{stOK, label, h.Figures(),
			i18n.Tr("Within rotation thresholds",
				"在轮换阈值以内")}
	}
}

// hqMaintenanceChecks reports whether HQ's two periodic rituals are actually running.
// They are raised by the resident serve process, so a stalled cadence means something
// systemic (serve down, the HQ pane unresolvable, a wedged sensor) — and it is otherwise
// invisible: both passes are silent by design, so "it has not distilled in three weeks"
// looks exactly like "nothing needed distilling". This row is the difference.
func hqMaintenanceChecks(now int64) []dcheck {
	distill, selfCheck := hq.MaintenanceStatus(now)
	return []dcheck{
		maintenanceRow(distill,
			i18n.Tr("knowledge distill", "知识蒸馏"),
			i18n.Tr("weekly pass folds the fleet's lessons into the knowledge base",
				"每周把舰队的教训沉淀进知识库"),
			i18n.Tr("no distill for over a week plus grace. Is `gtmux serve` running with a live HQ?",
				"超过一周（含宽限）没有蒸馏，`gtmux serve` 还在跑吗？HQ 还活着吗？")),
		maintenanceRow(selfCheck,
			i18n.Tr("HQ self-check", "HQ 自检"),
			i18n.Tr("daily pass checks ledger / feed / records health", "每日自检账本、感知与档案健康"),
			i18n.Tr("no self-check for over a day plus grace. Is `gtmux serve` running with a live HQ?",
				"超过一天（含宽限）没有自检，`gtmux serve` 还在跑吗？HQ 还活着吗？")),
		promotionsRow(hq.PromotionsStatus(now)),
		knowledgeSyncRow(),
	}
}

// vaultRow reports the sensitive-entry KB vault health (key custody and encryption coverage).
func vaultRow() dcheck {
	label := i18n.Tr("HQ sensitive vault", "HQ 敏感知识加密库")
	st := knowledge.VaultStatus()
	if st.SensitiveTotal == 0 && !st.Initialized {
		return dcheck{stInfo, label, i18n.Tr("not initialized", "未初始化"),
			i18n.Tr("created automatically on the first --sensitive entry, or run `gtmux knowledge vault init`",
				"写入首条 --sensitive 条目时自动创建，或运行 `gtmux knowledge vault init`")}
	}
	if st.SensitiveEncrypted > 0 && !st.KeyReachable {
		return dcheck{stMiss, label,
			fmt.Sprintf(i18n.Tr("key missing · %d encrypted", "缺少密钥 · %d 条已加密"), st.SensitiveEncrypted),
			i18n.Tr("import your recovery key with `gtmux knowledge vault import-key` or set GTMUX_KB_KEY",
				"请运行 `gtmux knowledge vault import-key` 导入恢复密钥，或设置 GTMUX_KB_KEY")}
	}
	if st.SensitivePlaintext > 0 {
		return dcheck{stRec, label,
			fmt.Sprintf(i18n.Tr("%d plaintext · %d encrypted", "%d 条明文 · %d 条已加密"), st.SensitivePlaintext, st.SensitiveEncrypted),
			i18n.Tr("run `gtmux knowledge vault encrypt` from HQ home to encrypt sensitive entries at rest",
				"请在 HQ 目录运行 `gtmux knowledge vault encrypt` 将敏感条目落盘加密")}
	}
	val := fmt.Sprintf("%s · %d %s", st.Backend, st.SensitiveEncrypted, i18n.Tr("encrypted", "条已加密"))
	return dcheck{stOK, label, val,
		i18n.Tr("sensitive entries encrypted at rest (pub "+st.PublicKeyFingerprint+")",
			"敏感条目已静态加密（公钥指纹 "+st.PublicKeyFingerprint+"）")}
}

// localCharterRow reports HQ's LOCAL.md footprint against the 24 KiB always-loaded budget.
func localCharterRow() dcheck {
	label := i18n.Tr("HQ local charter", "HQ 本地守则")
	for _, row := range knowledge.CarrierBudgetStatus() {
		if row.Name != "LOCAL.md" {
			continue
		}
		if !row.Exists {
			return dcheck{stInfo, label, i18n.Tr("absent", "未创建"),
				i18n.Tr("no LOCAL.md yet; HQ uses managed defaults", "尚未创建 LOCAL.md，使用默认托管守则")}
		}
		val := fmt.Sprintf("%.1f KiB · %d %s", float64(row.Bytes)/1024, row.Lines, i18n.Tr("lines", "行"))
		if row.OverBudget {
			return dcheck{stRec, label, val,
				fmt.Sprintf(i18n.Tr("LOCAL.md exceeds the %d KiB always-loaded budget — trim superseded or verbose sections back into scoped KB entries",
					"LOCAL.md 超过 %d KiB 常驻预算 — 建议把已过时或冗长复盘段精简回知识库，保留纯常驻规则"), row.Budget/1024)}
		}
		return dcheck{stOK, label, val,
			fmt.Sprintf(i18n.Tr("within the %d KiB always-loaded budget", "在 %d KiB 常驻预算内"), row.Budget/1024)}
	}
	return dcheck{stInfo, label, i18n.Tr("absent", "未创建"), ""}
}

// promotionsRow reports the knowledge export queue (hq-promotion-exit): quiet when
// empty or young, flagged once the oldest pending brief has stood past its floor —
// a promotion nobody carries is silent rot, and this row is where it stops being
// silent.
func promotionsRow(r hq.PromotionsRow) dcheck {
	label := i18n.Tr("knowledge promotions", "知识晋升队列")
	switch {
	case r.Pending == 0:
		return dcheck{stOK, label, i18n.Tr("queue clear", "队列已清空"),
			i18n.Tr("no charter-level lesson is waiting to land", "没有待落地的守则级教训")}
	case r.State == hq.MaintenanceSlipped:
		return dcheck{stRec, label,
			fmt.Sprintf(i18n.Tr("%d pending · oldest %s", "%d 条待落地 · 最久 %s"),
				r.Pending, humanize.AgeShort(r.OldestSec)),
			i18n.Tr("a brief has waited past its floor. Land it in its carrier (a project AGENTS.md, a runbook, LOCAL.md, or a gtmux issue), then `gtmux knowledge land <id> --ref …`",
				"有简报滞留超期，请落到它的载体（项目 AGENTS.md、runbook、LOCAL.md 或 gtmux issue），再用 `gtmux knowledge land <id> --ref …` 闭环")}
	default:
		return dcheck{stOK, label,
			fmt.Sprintf(i18n.Tr("%d pending · oldest %s", "%d 条待落地 · 最久 %s"),
				r.Pending, humanize.AgeShort(r.OldestSec)),
			i18n.Tr("briefs under knowledge/promotions/ await landing", "knowledge/promotions/ 下的简报等待落地")}
	}
}

// maintenanceRow renders one cadence verdict. A pass inside its floor is OK; one in the
// grace window is a neutral note (the zero-change gate legitimately skips quiet periods);
// past that it is a ⚠, because the cadence itself has stopped.
func maintenanceRow(r hq.MaintenanceRow, label, okNote, slipNote string) dcheck {
	if r.Pending {
		status := stInfo
		if r.AgeSec > 3600 {
			status = stRec
		}
		return dcheck{status, label,
			i18n.Tr("requested ", "已请求 ") + humanize.AgeShort(r.AgeSec) + i18n.Tr(" ago", "前"),
			i18n.Tr("waiting for HQ's completion receipt", "等待 HQ 完成回执")}
	}
	switch r.State {
	case hq.MaintenanceNever:
		return dcheck{stInfo, label, i18n.Tr("never requested", "从未请求"),
			i18n.Tr("no pass requested yet; expected on a fresh HQ", "尚未请求，新装 HQ 属正常")}
	case hq.MaintenanceSlipped:
		return dcheck{stRec, label, humanize.AgeShort(r.AgeSec) + i18n.Tr(" ago", "前"), slipNote}
	default:
		return dcheck{stOK, label, humanize.AgeShort(r.AgeSec) + i18n.Tr(" ago", "前"), okNote}
	}
}

// diskAmberBytes / diskRedBytes are the state-dir footprint thresholds the storage
// sentinel warns at. Disk hygiene (diskHygieneSweep) keeps a healthy install well under
// 100 MB; amber flags one trending large, red flags one an unrotated log or a stuck
// hygiene pass has let balloon (the multi-GB incident this guards against).
const (
	diskAmberBytes int64 = 500 << 20 // 500 MB
	diskRedBytes   int64 = 2 << 30   // 2 GB
)

// rowDiskUsage reports the total gtmux state-dir footprint and flags a runaway — the
// visible half of disk hygiene: the sweep keeps it bounded, this makes a breach legible
// before the disk does. An unrotated launchd capture is the usual culprit.
// rowHQMemory reports what the supervisor has accumulated, and what is protecting it.
//
// The row exists because the answer was "nothing", and nobody could have known: HQ's
// memory is the one thing gtmux holds that is not reproducible — a board it rewrote for
// three months, a curated knowledge base, and a LOCAL.md that is seeded ONCE and so does
// not come back if it goes. On the machine this was written for that was 6.1 MB with no
// export, no snapshot, no Time Machine destination and no cloud folder.
//
// It reports the SIZE of what is at risk, not just a tick, because "backed up" and "6 MB
// of irreplaceable notes are backed up" are different sentences to read at 2am.
func rowHQMemory() dcheck {
	label := i18n.Tr("HQ records", "HQ 档案")
	st := hq.ReadMemoryState()
	if !st.Exists {
		return dcheck{stInfo, label, i18n.Tr("none yet", "还没有"),
			i18n.Tr("no HQ on this machine", "这台机器上没有 HQ")}
	}
	size := humanBytes(st.Bytes)
	age := ""
	if st.OldestUnix > 0 {
		if d := int((time.Now().Unix() - st.OldestUnix) / 86400); d > 0 {
			age = fmt.Sprintf(i18n.Tr(", %dd of it", "，积累 %d 天"), d)
		}
	}
	backup := hq.ReadSnapshotOverview()
	note := fmt.Sprintf(i18n.Tr("Auto-backup: %d recovery points (policy: gtmux config snapshots)", "自动备份：%d 份恢复点（策略见 gtmux config snapshots）"), backup.ManagedPoints)
	if backup.LegacyArchives > 0 {
		note += fmt.Sprintf(i18n.Tr(" · %d legacy archives", " · %d 份旧档案"), backup.LegacyArchives)
	}
	status := stOK
	if !backup.Policy.Enabled {
		status = stInfo
		note += i18n.Tr(" · auto-backup off", " · 自动备份已关闭")
	} else if backup.LastError != "" {
		status = stRec
		note += i18n.Tr(" · last backup failed (existing points kept): ", " · 上次备份失败（已保留现有恢复点）：") + doctorSnapshotFailure(backup.LastError)
	} else if backup.ManagedPoints == 0 {
		status = stRec
		note += i18n.Tr(" · run `gtmux serve` for auto-backups, or `gtmux hq --export <path>` to export manually", " · 运行 `gtmux serve` 开启自动备份，或用 `gtmux hq --export <路径>` 手动导出")
	}
	note += " · " + hq.OffMachineHint()
	return dcheck{status, label, size + age, note}
}

func doctorSnapshotFailure(reason string) string {
	if strings.HasPrefix(reason, "HQ records exceed restore limits") {
		return i18n.Tr("exceeds backup safety limit (128 MiB or 10,000 files); remove extra or temporary files from HQ and try again", "超过备份安全上限（128 MiB 或 10,000 个文件），请先清理 HQ 中的大文件或临时文件再试")
	}
	return reason
}

func rowHQProcessMaterials() dcheck {
	return hqProcessMaterialsRow(hq.ReadProcessMaterialState())
}

func hqProcessMaterialsRow(s hq.ProcessMaterialState) dcheck {
	label := i18n.Tr("Project material in HQ", "HQ 内的项目过程材料")
	if s.Files == 0 && !s.Incomplete {
		if s.UnclassifiedArchiveBytes > 0 {
			return dcheck{stInfo, label, i18n.Tr("archives need review", "有归档待确认"),
				fmt.Sprintf(i18n.Tr("%s of unclassified archives in HQ; check whether they are still needed before removing.", "HQ 中有 %s 未分类归档，清理前请先确认是否还需要。"), humanBytes(s.UnclassifiedArchiveBytes))}
		}
		return dcheck{stOK, label, i18n.Tr("none identified", "未发现"), ""}
	}
	var breakdown []string
	if s.RelayBytes > 0 {
		breakdown = append(breakdown, fmt.Sprintf(i18n.Tr("raw exports %s", "原始导出 %s"), humanBytes(s.RelayBytes)))
	}
	if s.AttachmentBytes > 0 {
		breakdown = append(breakdown, fmt.Sprintf(i18n.Tr("attachments %s", "附件 %s"), humanBytes(s.AttachmentBytes)))
	}
	if s.SourceBytes > 0 {
		breakdown = append(breakdown, fmt.Sprintf(i18n.Tr("source %s", "源码 %s"), humanBytes(s.SourceBytes)))
	}
	prefix := ""
	if len(breakdown) > 0 {
		prefix = strings.Join(breakdown, " · ") + i18n.Tr(". ", "。")
	}
	note := prefix + i18n.Tr("Move project files to their project directory and keep only summaries and references in HQ; confirm before deleting (knowledge, tasks, and backups are not touched).", "项目过程文件建议放到对应项目目录，HQ 只留摘要和索引；清理前请人工确认（不会动知识库、事项和备份）。")
	if s.Incomplete {
		note += i18n.Tr(" Scan incomplete; remaining files were left untouched.", " 扫描未完成，其余文件未改动。")
	}
	if s.UnclassifiedArchiveBytes > 0 {
		note += i18n.Tr(" Other unclassified archives also need review before removal.", " 另有未分类归档，清理前请先确认。")
	}
	return dcheck{stRec, label, fmt.Sprintf(i18n.Tr("%s · %d files", "%s · %d 个文件"), humanBytes(s.Bytes), s.Files), note}
}

// --- individual checks (read-only) ---

func rowTmux() dcheck {
	if tmux.Bin == "" {
		return dcheck{stMiss, i18n.Tr("tmux", "tmux"), i18n.Tr("not found", "未找到"),
			tmuxInstallHint()}
	}
	ver := ""
	if v := tmux.Lines("-V"); len(v) > 0 {
		ver = strings.TrimPrefix(v[0], "tmux ")
	}
	note := ""
	if newer := brewOutdatedVersion("tmux"); newer != "" {
		note = i18n.Tr("newer available: "+newer+" (brew upgrade tmux)",
			"有新版 "+newer+"（brew upgrade tmux）")
	}
	return dcheck{stOK, i18n.Tr("tmux", "tmux"), ver, note}
}

// rowLocale flags when the locale new tmux panes start with isn't UTF-8. Without a
// UTF-8 LC_CTYPE/LANG, tmux substitutes every non-ASCII byte with "_"/"?" — so CJK
// (中文) file names render as ? and the ✳/braille agent glyphs `classifyAgent`
// keys off get mangled. gtmux forces UTF-8 on its OWN tmux calls (internal/tmux),
// but panes and shells you open inherit the tmux SERVER's global environment, so that
// is what this reads. It read gtmux's own environment instead, which says nothing
// about the server: a UTF-8 shell over a C server read fine, and the reverse read as a
// problem (%12, 2026-10-06). With no server running there are no panes yet, and this
// shell's environment is what one started from here would get; when the server could
// not be asked, the row says it did not check rather than guessing.
func rowLocale() dcheck {
	label := i18n.Tr("locale", "字符集")
	note := i18n.Tr("UTF-8 so 中文 names + agent glyphs render right",
		"UTF-8 才能正确显示中文名称与 agent 图标")
	loc := effectiveLocale()
	if !loc.known {
		return dcheck{stInfo, label, i18n.Tr("not checked", "未核"),
			i18n.Tr("could not read the tmux server's environment", "读不到 tmux server 的环境")}
	}
	if !loc.server {
		note = i18n.Tr("no tmux server yet; this shell's: ", "还没有 tmux server；这是当前 shell 的：") + note
	}
	if isUTF8Locale(loc.value) {
		return dcheck{stOK, label, loc.value, note}
	}
	val := loc.value
	if val == "" {
		val = i18n.Tr("unset", "未设置")
	}
	why := i18n.Tr("not UTF-8: 中文 file names show as ?; set a UTF-8 LANG",
		"非 UTF-8：中文文件名显示为 ?；需设置 UTF-8 的 LANG")
	if loc.from != "" && loc.from != "LANG" {
		why = i18n.Tr("not UTF-8 ("+loc.from+" is set, and it outranks LANG): 中文 file names show as ?",
			"非 UTF-8（设置了 "+loc.from+"，它优先于 LANG）：中文文件名显示为 ?")
	}
	return dcheck{stRec, label, val, why}
}

// paneLocale is the locale a new tmux pane starts with, and where it was read.
type paneLocale struct {
	value  string // the effective setting, "" when none is set
	from   string // LC_ALL, LC_CTYPE or LANG: which one decided; "" when none is set
	server bool   // read from the tmux server (false: no server; this shell's)
	known  bool   // false: the server could not be asked
}

// localeEnv is the environment the locale is read from: the tmux server's global one
// (`show-environment -g`), this process's when tmux says no server is running, and
// unknown otherwise. A variable so a test can stand in for tmux.
var localeEnv = func() (env map[string]string, server, known bool) {
	out, err := tmux.Run("show-environment", "-g")
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) && tmux.NoServer(string(ee.Stderr)) {
			own := map[string]string{}
			for _, k := range []string{"LC_ALL", "LC_CTYPE", "LANG"} {
				if v := os.Getenv(k); v != "" {
					own[k] = v
				}
			}
			return own, false, true
		}
		return nil, false, false
	}
	return parseTmuxEnv(out), true, true
}

// parseTmuxEnv reads `show-environment` output: NAME=value lines; "-NAME" marks a
// variable removed from the environment, which is no setting.
func parseTmuxEnv(out string) map[string]string {
	env := map[string]string{}
	for _, ln := range strings.Split(out, "\n") {
		if k, v, ok := strings.Cut(strings.TrimSpace(ln), "="); ok && k != "" && !strings.HasPrefix(k, "-") {
			env[k] = v
		}
	}
	return env
}

// effectiveLocale applies POSIX precedence (LC_ALL > LC_CTYPE > LANG) to localeEnv.
func effectiveLocale() paneLocale {
	env, server, known := localeEnv()
	if !known {
		return paneLocale{}
	}
	for _, k := range []string{"LC_ALL", "LC_CTYPE", "LANG"} {
		if v := env[k]; v != "" {
			return paneLocale{value: v, from: k, server: server, known: true}
		}
	}
	return paneLocale{server: server, known: true}
}

// isUTF8Locale reports whether a locale string selects the UTF-8 charset.
func isUTF8Locale(v string) bool {
	u := strings.ToUpper(v)
	return strings.Contains(u, "UTF-8") || strings.Contains(u, "UTF8")
}

func rowSetTitles() dcheck {
	label := i18n.Tr("set-titles", "set-titles")
	note := i18n.Tr("focus/restore locate tabs by this title", "focus/restore 靠此标题定位 tab")
	if tmuxOpt("set-titles") == "on" && tmuxOpt("set-titles-string") == "#S — #W" {
		return dcheck{stOK, label, "on · '#S — #W'", note}
	}
	return dcheck{stMiss, label, i18n.Tr("not set", "未设置"), note}
}

// titleSaysSomething reports whether a pane's title tells you anything about the work in
// it — the question the pane browser silently answers every time it falls back to the
// command name.
//
// Measured on a real fleet: of four plain shell panes, one title was `:/Users/you`, one was
// empty, one was the machine's own host name, and the fourth was the same. All four rows
// therefore read `bash`, while the agent pane beside them read 整理这周的发布清单和回归结果 —
// because the agent WRITES its title and a shell does not. So the three junk shapes are:
// empty, a path (many prompts set the title to the cwd), and the command itself.
//
// The host name is already stripped upstream by the pane producer, so it arrives empty.
func titleSaysSomething(title, command string) bool {
	t := strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(title), ":"))
	if t == "" || t == strings.TrimSpace(command) {
		return false
	}
	return !strings.HasPrefix(t, "/") && !strings.HasPrefix(t, "~")
}

// rowPaneTitles reports how many PLAIN panes can say what they are for.
//
// Agent panes are excluded on purpose: an agent sets its own title, so counting them would
// report a healthy fleet made entirely of rows the user cannot tell apart. This measures
// the OUTCOME (what the panes' titles actually are) rather than looking for a hook in a
// shell rc, which can be written a hundred ways.
func rowPaneTitles() dcheck {
	label := i18n.Tr("pane titles", "pane 标题")
	note := i18n.Tr("a plain pane says what it is for, not just \"bash\"", "普通 pane 能说出自己在干嘛，而不只是一个 \"bash\"")
	var plain, named int
	for _, p := range radar.GatherPanes() {
		if p.Tier == "agent" {
			continue
		}
		plain++
		if titleSaysSomething(p.Title, p.Command) {
			named++
		}
	}
	// Whether the hook is INSTALLED changes what an unnamed pane means. It only titles
	// shells started after it, so right after `--fix` writes it every existing pane is
	// still unnamed — and the post-fix summary, which re-reads these rows and lists any
	// that are still "to improve", told the user their fix had not worked seconds after
	// it did. An old pane is not something to go fix; it is something that ages out.
	installed := shellHookInstalled()
	switch {
	case plain == 0:
		return dcheck{stInfo, label, i18n.Tr("no plain panes", "没有普通 pane"), note}
	case named == plain:
		return dcheck{stOK, label, i18n.Tr("all named", "都有名字"), note}
	case installed:
		return dcheck{stInfo, label,
			// Total first in Chinese: a bare "3/12" is read as a date before it is read
			// as a count (2026-09-24).
			fmt.Sprintf(i18n.Tr("%[1]d of %[2]d named · hook installed", "%[2]d 个里 %[1]d 个有名字 · 钩子已装"), named, plain),
			i18n.Tr("panes opened before the hook keep their old titles", "钩子之前开的 pane 保持原标题")}
	case named > 0:
		return dcheck{stRec, label,
			fmt.Sprintf(i18n.Tr("%[1]d of %[2]d named", "%[2]d 个里 %[1]d 个有名字"), named, plain), note}
	default:
		return dcheck{stRec, label,
			fmt.Sprintf(i18n.Tr("none of %d named", "%d 个都没有名字"), plain), note}
	}
}

// shellHookInstalled reports whether the pane-title hook is in the startup file a tmux
// pane sources. Checked by MARKER, not by behaviour — the behaviour it produces cannot be
// observed in panes that were opened before it existed, which is the whole point.
func shellHookInstalled() bool {
	rc, _ := shellRCPath()
	b, err := os.ReadFile(rc)
	return err == nil && strings.Contains(string(b), paneTitleMarker)
}

// hyperlinkFeature is the terminal-features flag that lets tmux pass OSC 8 hyperlinks
// through to the outer terminal. Without it tmux DROPS them: it only writes a hyperlink
// for a terminal it believes supports one, and no terminal claims the capability by
// default. Measured on this machine — `terminal-features` listed clipboard/cstyle/focus/
// title and no hyperlinks, and clicking a link in a tmux pane did nothing.
const hyperlinkFeature = ",*:hyperlinks"

// minHyperlinkTmux is the first tmux that KNOWS this feature name. `terminal-features`
// arrived in 3.2, but `hyperlinks` only in 3.4 — writing it into an older config is not a
// no-op, it is a startup error on a line the user did not write themselves.
const minHyperlinkTmux = "3.4"

// tmuxVersion returns the running tmux's version ("3.7b" → "3.7b"), or "" when unknown.
func tmuxVersion() string {
	v := tmux.Lines("-V")
	if len(v) == 0 {
		return ""
	}
	return strings.TrimSpace(strings.TrimPrefix(v[0], "tmux "))
}

// tmuxAtLeast compares a tmux version against a "major.minor" floor, tolerating the
// letter suffix tmux uses for its release candidates and point releases ("3.7b", "3.4a").
// Unknown or unparseable → false: a feature is offered only when it is known to exist.
func tmuxAtLeast(ver, floor string) bool {
	num := func(s string) (int, int) {
		var maj, min int
		f := strings.SplitN(s, ".", 2)
		maj, _ = strconv.Atoi(strings.TrimFunc(f[0], func(r rune) bool { return r < '0' || r > '9' }))
		if len(f) > 1 {
			min, _ = strconv.Atoi(strings.TrimFunc(f[1], func(r rune) bool { return r < '0' || r > '9' }))
		}
		return maj, min
	}
	vMaj, vMin := num(ver)
	fMaj, fMin := num(floor)
	if vMaj == 0 {
		return false // unknown
	}
	return vMaj > fMaj || (vMaj == fMaj && vMin >= fMin)
}

// rowHyperlinks reports whether a clickable link in a pane actually reaches the terminal.
func rowHyperlinks() dcheck {
	label := i18n.Tr("clickable links", "可点击的链接")
	note := i18n.Tr("a link printed in a pane is clickable", "pane 里打印的链接可以点开")
	ver := tmuxVersion()
	if !tmuxAtLeast(ver, minHyperlinkTmux) {
		return dcheck{stInfo, label,
			i18n.Tr("needs tmux "+minHyperlinkTmux+"+", "需要 tmux "+minHyperlinkTmux+"+"),
			i18n.Tr("update tmux using its package manager for hyperlink support",
				"请通过包管理器升级 tmux，以支持可点击链接")}
	}
	if strings.Contains(tmuxOptAll("terminal-features"), "hyperlinks") {
		return dcheck{stOK, label, i18n.Tr("on", "已开"), note}
	}
	return dcheck{stRec, label, i18n.Tr("tmux drops them", "被 tmux 丢弃"),
		i18n.Tr("tmux only forwards a link to a terminal that claims the capability",
			"tmux 只会把链接转发给声明了该能力的终端")}
}

// paneIDsInWindowName is the automatic-rename-format that puts every pane's `%N` into its
// window's name — and therefore into the terminal TAB, since set-titles-string is
// `#S — #W` (tmux-id-surface phase 2).
//
// Why the window NAME and not set-titles-string: the tab then carries the ids without
// gtmux touching the title format, so the ghostty/iTerm2 title MATCHERS need no change —
// they prefix-match on the session and the ids land after the `#S — ` separator. That
// coupling is the risk this design avoids on purpose: `tab-alert`'s `● ` prefix broke
// every jump on 2026-08-13 for exactly that reason.
const paneIDsInWindowName = "#{b:pane_current_path} #{P:#{pane_id} }"

// paneIDsRefreshHook forces the name to be recomputed when a pane CLOSES.
//
// Measured 2026-08-14 on an isolated server: adding a pane re-evaluates
// automatic-rename-format immediately, but REMOVING one does not — the name kept a dead
// `%1` while `%0 %2` were the live panes. Toggling the option off and on inside a
// `pane-exited` hook forces the recompute, and it stays correct across consecutive kills.
// So this hook is REQUIRED for the format to stay true, not a nicety.
const paneIDsRefreshHook = "set-window-option automatic-rename off ; set-window-option automatic-rename on"

// rowPaneIDsInTabs reports whether the terminal tab can name the panes it is showing.
//
// RECOMMENDED, never required: without it every gtmux surface still works — this is about
// being able to read a tab and know which panes are behind it, which is the "global sense"
// tmux-id-surface exists for. gtmux does NOT write it: `automatic-rename-format` is the
// user's own configuration, and on the machine this was designed against it was already
// set to something better than gtmux would have guessed.
func rowPaneIDsInTabs() dcheck {
	label := i18n.Tr("pane ids in tab titles", "标签页标题带 pane id")
	note := i18n.Tr("read a tab and know which panes it holds", "看一眼标签就知道它有哪些 pane")
	fmtOpt := tmuxOpt("automatic-rename-format")
	hasIDs := strings.Contains(fmtOpt, "#{pane_id}")
	hasHook := strings.Contains(tmuxHook("pane-exited"), "automatic-rename")
	switch {
	case hasIDs && hasHook:
		// Report what the WINDOWS say, not what the option says. Measured on a real fleet
		// minutes after the option was applied: 2 of 12 windows carried ids. The rest had
		// `automatic-rename` OFF — tmux turns it off for any window that was ever renamed
		// by hand, and the format simply does not reach those. A row that reads ✓ while
		// ten tabs show nothing is the same defect as comparing a format to a literal:
		// it checks the setting instead of the outcome.
		named, total, manual := windowsNamingTheirPanes()
		switch {
		case total == 0:
			return dcheck{stOK, label, i18n.Tr("on · refresh hook set", "已开 · 刷新 hook 已设"), note}
		case named == total:
			return dcheck{stOK, label, i18n.Tr("on · every window", "已开 · 每个窗口都带"), note}
		case manual > 0:
			return dcheck{stInfo, label,
				fmt.Sprintf(i18n.Tr("%[1]d of %[2]d windows (%[3]d named by hand)", "%[2]d 个窗口里 %[1]d 个（%[3]d 个是你手动命名的）"), named, total, manual),
				i18n.Tr("a hand-renamed window keeps its name; gtmux will not rename it back",
					"手动命名过的窗口保持原名，gtmux 不会替你改回去")}
		default:
			return dcheck{stRec, label,
				fmt.Sprintf(i18n.Tr("%[1]d of %[2]d windows", "%[2]d 个窗口里 %[1]d 个"), named, total),
				i18n.Tr("the rest refresh on their next activity", "其余窗口下次有动静时会刷新")}
		}
	case hasIDs:
		// The half-configured case is worth calling out separately: the ids are there but
		// go stale on a pane close, which is worse than not having them — a name that
		// lists a pane which no longer exists.
		return dcheck{stRec, label, i18n.Tr("on, but no pane-exited hook (ids go stale)",
			"已开，但缺 pane-exited hook（关 pane 后会过期）"), note}
	default:
		return dcheck{stRec, label, i18n.Tr("not set", "未设置"), note}
	}
}

// windowNameFollowsCommand reports whether a window's name is derived from its foreground
// COMMAND — the shape that renders a Claude pane as its version string. It says nothing
// about whose format it is: see windowNameIsDefault.
func windowNameFollowsCommand(format string) bool {
	return format == "" || strings.Contains(format, "pane_current_command")
}

// windowNameIsDefault reports whether a format is tmux's own default rather than one the
// user chose — the only kind doctor may flag and `doctor --fix` may replace.
//
// The defaults are listed whole. Testing only whether the format CONTAINS the command
// read `my-project: #{pane_current_command}` as default, and --fix replaced the user's
// format; stripping tmux's decorations and comparing what remained then read a format of
// nothing but `#{?pane_dead,[dead],}` as default too (%12, 2026-10-06). Only one bare
// literal was the first bug: tmux 3.7's default is the decorated form, and every default
// install was reported as custom. A tmux that decorates its default in some new way reads
// as custom, which keeps the format: the safe direction.
var tmuxWindowNameDefaults = []string{
	"",
	"#{pane_current_command}",
	"#{?pane_in_mode,[tmux],#{pane_current_command}}#{?pane_dead,[dead],}", // tmux 2.6 – 3.7
}

func windowNameIsDefault(format string) bool {
	return slices.Contains(tmuxWindowNameDefaults, strings.TrimSpace(format))
}

// windowsNamingTheirPanes counts how many windows actually carry a pane id in their name,
// and how many CANNOT because they were renamed by hand with no ids of their own —
// `automatic-rename` off (tmux turns it off permanently for a window the moment someone
// renames it) and no `%` in the name to show for it.
//
// `automatic-rename` off does NOT by itself mean "no ids": `gtmux spawn` renames its own
// windows (also turning the option off) but backfills every pane's `%id` into the name by
// hand — see spawn.go's windowNameWithPaneIDs. Counting every off-window as unnamed used to
// report a fleet full of spawned, ID-bearing windows as "named by hand" (the same "checks
// the setting instead of the outcome" mistake this whole check exists to avoid), so the
// name itself — not the option — decides `named` vs `manual`.
//
// That distinction is the whole point of reporting it: "8 of 12" with no reason reads as a
// bug, while "8 of 12, 4 named by hand" is a complete answer the user can act on.
func windowsNamingTheirPanes() (named, total, manual int) {
	for _, line := range tmux.Lines("list-windows", "-a", "-F", "#{automatic-rename}\t#{window_name}") {
		f := strings.SplitN(line, "\t", 2)
		if len(f) < 2 {
			continue
		}
		total++
		if strings.Contains(f[1], "%") {
			named++
			continue
		}
		if f[0] == "0" {
			manual++
		}
	}
	return named, total, manual
}

// rowWindowNameSource reports what a window name is made of.
//
// tmux's DEFAULT is `#{pane_current_command}`, which for a Claude pane renders its VERSION
// STRING — `2.1.229`, the #659 fact — so a default user's tab reads `gtmux dev — 2.1.229`.
// That is the "window names drift" problem in its real form, and the fix is a one-line
// format the user owns, not gtmux renaming their windows (which would turn
// `automatic-rename` off and overwrite whatever they had).
func rowWindowNameSource() dcheck {
	label := i18n.Tr("window-name source", "窗口名来源")
	fmtOpt := strings.TrimSpace(tmuxOpt("automatic-rename-format"))
	switch {
	case windowNameIsDefault(fmtOpt):
		return dcheck{stRec, label, i18n.Tr("the foreground command (an agent shows its version)",
			"前台命令（agent 会显示成版本号）"),
			i18n.Tr("prefer the directory: #{b:pane_current_path}", "建议改用目录名：#{b:pane_current_path}")}
	case windowNameFollowsCommand(fmtOpt):
		return dcheck{stOK, label, fmtOpt, i18n.Tr("custom, left alone (it includes the foreground command, so an agent pane shows its version)",
			"自定义，不动它（其中有前台命令，agent pane 会显示版本号）")}
	default:
		return dcheck{stOK, label, fmtOpt, i18n.Tr("custom, left alone", "自定义，不动它")}
	}
}

func rowHistory() dcheck {
	label := i18n.Tr("history-limit", "history-limit")
	hl := tmuxOpt("history-limit")
	if v, _ := strconv.Atoi(hl); v >= 10000 {
		return dcheck{stOK, label, hl, i18n.Tr("scrollback depth", "滚动缓冲深度")}
	}
	return dcheck{stRec, label, hl, i18n.Tr("raise to ~50000 for deeper snapshots", "调到 ~50000 获得更深快照")}
}

func rowPlugins() []dcheck {
	specs := []struct{ dir, label, en, zh string }{
		{"tpm", i18n.Tr("TPM", "TPM"), "plugin manager", "插件管理器"},
		{"tmux-resurrect", i18n.Tr("tmux-resurrect", "tmux-resurrect"), "restores layout after reboot", "重启后恢复布局"},
		{"tmux-continuum", i18n.Tr("tmux-continuum", "tmux-continuum"), "auto-save + auto-restore", "自动存档 + 恢复"},
	}
	rows := make([]dcheck, 0, len(specs))
	for _, s := range specs {
		if pluginDir(s.dir) != "" {
			rows = append(rows, dcheck{stOK, s.label, i18n.Tr("installed", "已装"), i18n.Tr(s.en, s.zh)})
		} else {
			rows = append(rows, dcheck{stRec, s.label, i18n.Tr("missing", "未装"), i18n.Tr(s.en, s.zh)})
		}
	}
	return rows
}

func rowCapture() dcheck {
	label := i18n.Tr("capture-pane", "capture-pane")
	note := i18n.Tr("snapshot scrollback on restore", "restore 时带回 scrollback")
	if tmuxOpt("@resurrect-capture-pane-contents") == "on" {
		return dcheck{stOK, label, "on", note}
	}
	return dcheck{stRec, label, "off", note}
}

// restoreRebootChecks assembles the "Restore after reboot" rows. The autosave-armed
// check is appended only when continuum is installed AND a server is up (its trigger
// lives in the running status-right) — otherwise there's nothing meaningful to read.
func restoreRebootChecks() []dcheck {
	rows := rowPlugins()
	if tmux.Bin == "" || tmuxOptionsError() != nil {
		return append(rows, dcheck{stInfo, i18n.Tr("live restore settings", "当前恢复设置"),
			i18n.Tr("not checked", "未检查"), i18n.Tr("see the tmux connection check", "请先处理 tmux 连接问题")})
	}
	rows = append(rows, rowCapture(), rowAutoRestore())
	if pluginDir("tmux-continuum") != "" && tmux.ServerUp() {
		rows = append(rows, rowAutoSave())
	}
	return rows
}

// rowAutoSave verifies continuum's autosave is actually armed: its save trigger must be
// in the running status-right, else continuum never saves and a reboot restores an
// ancient snapshot (the exact silent failure the restore-save-reliability change guards).
func rowAutoSave() dcheck {
	return autoSaveCheck(tmuxOpt("status-right"), resurrectLastSave(), readBackstopReceipt(),
		tmux.Display("", "#{socket_path}"), tmux.Display("", "#{pid}"), time.Now())
}

func rowAutoRestore() dcheck {
	label := i18n.Tr("auto-restore", "auto-restore")
	note := i18n.Tr("continuum restores on tmux start", "tmux 启动时 continuum 自动恢复")
	if tmuxOpt("@continuum-restore") == "on" {
		return dcheck{stOK, label, "on", note}
	}
	return dcheck{stRec, label, "off", note}
}

func rowTerminal() dcheck {
	name := terminal.DetectedName()
	label := i18n.Tr("host", "宿主终端")
	if name == "warp" {
		// Warp has no per-tab scripting: restore/new work (launch configs), focus
		// lands on the app (exact tab only for gtmux-opened tabs). Be honest here.
		return dcheck{stOK, label, name, i18n.Tr("restore / new supported; focus is best-effort (Warp has no tab scripting)",
			"restore / new 可用；focus 尽力而为（Warp 无 tab 脚本接口）")}
	}
	if terminal.HasDriver(name) {
		return dcheck{stOK, label, name, i18n.Tr("focus / restore / new supported", "focus / restore / new 可用")}
	}
	return dcheck{stRec, label, name, i18n.Tr("no driver: agents work, focus/restore don't", "暂无驱动，agents 照常，focus/restore 不可用")}
}

func rowClaudeHook() dcheck {
	label := i18n.Tr("Claude Code hook", "Claude Code hook")
	if hookPolicyDisabled("claude", claudeSettingsPath()) {
		return dcheck{stRec, label, i18n.Tr("disabled by settings", "配置已禁用"), i18n.Tr("enable hooks in Claude Code settings", "请在 Claude Code 设置中启用 hook")}
	}
	if claudeHookInstalled() {
		// Installed is not the same fact as installed COMPLETELY — the check codex got
		// (#865) never covered Claude, whose hooks come from hookEvents rather than an
		// agentInstaller. Measured here: PreCompact and PostCompact were in gtmux's list
		// and in neither the settings file nor any event received in 48 days, while this
		// row read a plain green "installed". Nothing rewrites the file on update; that
		// is `install hooks`, and nobody re-runs it unprompted.
		if missing := missingClaudeHookEvents(); len(missing) > 0 {
			return dcheck{stRec, label,
				fmt.Sprintf(i18n.Tr("%d events missing", "缺 %d 个事件"), len(missing)),
				i18n.Tr("this hooks file predates events gtmux now uses ("+strings.Join(missing, ", ")+"). `gtmux doctor --fix` adds them (restart the sessions to load it)",
					"这份 hook 配置早于 gtmux 现在用的事件（"+strings.Join(missing, "、")+"）。`gtmux doctor --fix` 可以补上（补完要重启会话才加载）")}
		}
		return dcheck{stOK, label, i18n.Tr("configured", "已配置"), i18n.Tr("⏸ needs-input + notifications", "⏸ 需要输入 + 通知")}
	}
	return dcheck{stRec, label, i18n.Tr("not configured", "未配置"), i18n.Tr("⏸ needs-input + notifications", "⏸ 需要输入 + 通知")}
}

func rowCodexHook() dcheck {
	label := i18n.Tr("Codex hook", "Codex hook")
	if hookPolicyDisabled("codex", agentInstallers["codex"].configPath()) {
		return dcheck{stRec, label, i18n.Tr("disabled by settings", "配置已禁用"), i18n.Tr("enable hooks in Codex settings", "请在 Codex 设置中启用 hook")}
	}
	// Installed via the preferred hooks system (precise state), or the legacy notify.
	if codexHooksWired() {
		if codexHooksStale() {
			// Present but marked async, which Codex 0.146.0 skips — it reports "installed"
			// yet never fires. A real fix, not a note.
			return dcheck{stRec, label, i18n.Tr("legacy async configuration", "旧版 async 配置"),
				i18n.Tr("run `gtmux doctor --fix` to upgrade to bounded sync hooks; old Codex releases skipped async", "跑 `gtmux doctor --fix` 升级为有时限的同步 hook；旧版 Codex 会跳过 async")}
		}
		// Installed is not the same fact as installed COMPLETELY, and only the first
		// was ever checked. A hooks file written by an older gtmux keeps working and
		// keeps reading ✓ while missing every event added since — measured here: 5 of
		// the 9 events Codex should carry, so its tool and compaction events had been
		// shipped for days and were reaching nobody. Nothing rewrites an agent's hooks
		// file on update; that is `install hooks`, and nobody re-runs it unprompted.
		if missing := missingAgentHookEvents("codex"); len(missing) > 0 {
			return dcheck{stRec, label,
				fmt.Sprintf(i18n.Tr("%d hook events need repair", "%d 个 hook 事件需要修复"), len(missing)),
				i18n.Tr("missing or non-executable gtmux hooks for "+strings.Join(missing, ", ")+". Run `gtmux doctor --fix` to repair them, then review the hooks in Codex",
					strings.Join(missing, "、")+" 缺少可执行的 gtmux hook。运行 `gtmux doctor --fix` 修复，再到 Codex 检查 hook")}
		}
		return dcheck{stOK, label, i18n.Tr("configured", "已配置"), i18n.Tr("precise state + notifications", "状态精准 + 通知")}
	}
	if codexNotifyIsGtmux() {
		return dcheck{stOK, label, i18n.Tr("configured (notify)", "已配置（notify）"), i18n.Tr("turn-done notifications", "turn 结束通知")}
	}
	// Only reached for a discoverable Codex CLI, so an un-wired hook is a real
	// improvement (`--fix` offers it), not a neutral note. Detection still works
	// without it, but you miss precise per-event
	// state + notifications.
	return dcheck{stRec, label, i18n.Tr("not configured", "未配置"), i18n.Tr("install for precise state + notifications", "接入以获精准状态 + 通知")}
}

// rowKimiHook reports whether gtmux's managed block is in Kimi's config.toml.
//
// "Installed" and "installed completely" are different facts, and Codex taught that
// the hard way: a hooks file written by an older gtmux keeps reading ✓ while missing
// every event added since. So this counts the bindings, not the block.
func rowKimiHook() dcheck {
	label := i18n.Tr("Kimi Code hook", "Kimi Code hook")
	if missing := missingKimiHookEvents(); missing != nil {
		if len(missing) == 0 {
			return dcheck{stOK, label, i18n.Tr("configured", "已配置"),
				i18n.Tr("precise state + notifications", "状态精准 + 通知")}
		}
		return dcheck{stRec, label,
			fmt.Sprintf(i18n.Tr("%d events missing", "缺 %d 个事件"), len(missing)),
			i18n.Tr("this block predates events gtmux now uses ("+strings.Join(missing, ", ")+"). `gtmux doctor --fix` adds them (restart the sessions to load it)",
				"这块配置早于 gtmux 现在用的事件（"+strings.Join(missing, "、")+"）。`gtmux doctor --fix` 可以补上（补完要重启会话才加载）")}
	}
	return dcheck{stRec, label, i18n.Tr("not configured", "未配置"),
		i18n.Tr("install for precise state + notifications", "接入以获精准状态 + 通知")}
}

// rowCloudflared surfaces the optional tunnel client. It's only needed for
// `gtmux tunnel` (remote phone access), so a missing one is neutral (·), not a
// problem — `doctor --fix` offers to install it.
func rowCloudflared() dcheck {
	label := i18n.Tr("cloudflared", "cloudflared")
	if bin := lookTool("cloudflared"); bin != "" {
		version, err := checkCloudflared(bin)
		if err != nil {
			if version == "" {
				version = i18n.Tr("version unknown", "版本未知")
			}
			note := i18n.Tr("Update through the original installation channel. Standard requires a fixed version; Direct does not use this executable.", "请通过原安装渠道更新。Standard 需要安全版本；Direct 不使用这个程序。")
			return dcheck{stRec, label, version + i18n.Tr(" · security update required", " · 需要安全更新"), note}
		}
		if tunnelBackend() == "direct" {
			return dcheck{stInfo, label, version + i18n.Tr(" · not used by Direct", " · Direct 未使用"), i18n.Tr("Installed for Standard; no cloudflared restart is needed for Direct.", "已为 Standard 安装；Direct 不需要重启 cloudflared。")}
		}
		if tunnelBackend() == "standard" && serviceLoaded(tunnelAgentLabel) {
			running := runningCloudflaredVersion()
			if _, err := cloudflaredVersionSafe("cloudflared version "+running, runtime.GOOS, false); err != nil {
				if running == "" {
					running = i18n.Tr("unverified", "未确认")
				}
				return dcheck{stRec, label, i18n.Tr("installed ", "已安装 ") + version + i18n.Tr(" · running ", " · 运行 ") + running,
					i18n.Tr("Run gtmux tunnel --service --recover, then check the connection. Restarting drops existing long-lived connections; a new file alone does not update the running process.", "运行 gtmux tunnel --service --recover 后检查连接。重启会断开已有长连接；只更新文件不会更新运行中的进程。")}
			}
		}
		return dcheck{stOK, label, version, i18n.Tr("Meets the known security minimum. Restart an older running connector after upgrading.", "满足已知安全版本要求。升级后，仍运行旧版本的连接进程需要重启。")}
	}
	if tunnelBackend() == "direct" {
		return dcheck{stInfo, label, i18n.Tr("not used", "用不到"),
			i18n.Tr("remote access runs over Direct; cloudflared serves only the Standard tunnel",
				"远程访问走的是 Direct；cloudflared 只给 Standard 隧道用")}
	}
	return dcheck{stInfo, label, i18n.Tr("not installed", "未装"),
		i18n.Tr("optional, only for `gtmux tunnel`", "可选，仅 `gtmux tunnel` 需要")}
}

// --- gtmux install (version + config) ---

// versionChecks is the FIRST section: the gtmux install itself. CLI + menu-bar app
// versions (so a drift between them is the first thing you see — after the recent
// CLI-ahead-of-app confusion), plus config validity.
func versionChecks() []dcheck {
	cli := strings.TrimPrefix(Version, "v")
	rows := []dcheck{{stOK, i18n.Tr("cli", "命令行"), "v" + cli, cliPathNote()}}
	app := installedAppVersion()
	switch {
	case !hostplatform.Current().MenuBar:
		// No native menu-bar application exists on this host.

	case app == "":
		rows = append(rows, dcheck{stInfo, i18n.Tr("app", "app"), i18n.Tr("not installed", "未装"),
			i18n.Tr("menu-bar app not installed; run `gtmux install app` (or `gtmux doctor --fix`)",
				"菜单栏 app 未装，跑 `gtmux install app`（或 `gtmux doctor --fix`）")})
	case app == cli:
		rows = append(rows, dcheck{stOK, i18n.Tr("app", "app"), "v" + app,
			i18n.Tr("menu-bar app matches the CLI", "菜单栏 app 与 CLI 一致")})
	default:
		rows = append(rows, dcheck{stRec, i18n.Tr("app", "app"), "v" + app,
			appVersionMismatchNote(app, cli)})
	}
	return append(rows, rowConfig())
}

// compareSemverStrings compares dotted numeric version strings (e.g. "1.0.223").
func compareSemverStrings(a, b string) int {
	pa, pb := strings.Split(strings.TrimPrefix(a, "v"), "."), strings.Split(strings.TrimPrefix(b, "v"), ".")
	n := len(pa)
	if len(pb) > n {
		n = len(pb)
	}
	for i := 0; i < n; i++ {
		var va, vb int
		if i < len(pa) {
			fmt.Sscanf(pa[i], "%d", &va)
		}
		if i < len(pb) {
			fmt.Sscanf(pb[i], "%d", &vb)
		}
		if va < vb {
			return -1
		}
		if va > vb {
			return 1
		}
	}
	return 0
}

func appVersionMismatchNote(app, cli string) string {
	if compareSemverStrings(app, cli) > 0 {
		return i18n.Tr("menu-bar app (v"+app+") is newer than the CLI (v"+cli+"); run `gtmux update`",
			"菜单栏 app（v"+app+"）新于 CLI（v"+cli+"），跑 `gtmux update` 保持一致")
	}
	return i18n.Tr("menu-bar app is behind the CLI (v"+cli+"); run `gtmux update`",
		"菜单栏 app 落后于 CLI（v"+cli+"），跑 `gtmux update`")
}

// cliPathNote is the on-disk location of the running gtmux binary (falls back to the
// standard install path if the executable path can't be resolved).
func cliPathNote() string {
	if p, err := os.Executable(); err == nil && p != "" {
		return p
	}
	return filepath.Join(homeDir(), ".local", "bin", "gtmux")
}

// rowConfig validates ~/.config/gtmux/config.json parses — a malformed config is silently
// ignored (defaults used), so a typo can quietly drop every setting.
func rowConfig() dcheck {
	label := i18n.Tr("config", "配置")
	path := filepath.Join(state.ConfigDir(), "config.json")
	b, err := os.ReadFile(path)
	if err != nil {
		return dcheck{stInfo, label, i18n.Tr("defaults", "默认"),
			i18n.Tr("no config.json, all defaults", "无 config.json，全用默认")}
	}
	if !json.Valid(b) {
		return dcheck{stRec, label, i18n.Tr("invalid JSON", "JSON 有误"),
			i18n.Tr("config.json isn't valid JSON, so its settings are ignored; fix or delete it",
				"config.json 不是合法 JSON，设置被忽略；修好或删掉")}
	}
	return dcheck{stOK, label, i18n.Tr("valid", "合法"), "~/.config/gtmux/config.json"}
}

// --- terminal detection ---

// knownTerminals: the terminals gtmux recognizes, by display name, app bundle, and the
// driver KEY that internal/terminal resolves a host to. Whether gtmux can DRIVE one
// (focus/restore/new) is NOT recorded here — terminal.HasDriver answers that, and a
// second copy of the answer can only ever go stale against the registry.
//
// It held one. The `driver` field it replaces was blank for every terminal without a
// driver, which made the field two facts at once: the terminal's identity, and whether
// it is supported. Both readers below got it wrong in the same direction. Registering a
// kitty driver would have left this row calling kitty sensed-only, because the blank
// short-circuited the HasDriver call that would have said otherwise. And running INSIDE
// kitty, Apple Terminal or WezTerm today, the "other terminals" row lists the terminal
// you are sitting in: the skip-the-host test needed a non-blank driver to fire.
var knownTerminals = []struct {
	name, bundle string
	// key is the terminal's IDENTITY, never its support status. Keep those apart: the
	// single field they shared meant "no driver" and "not the host" at once, and merging
	// them again reintroduces both readers' bugs (see the paragraph above).
	key string
}{
	{"Ghostty", "Ghostty.app", "ghostty"},
	{"cmux", "cmux.app", "cmux"},
	{"iTerm2", "iTerm.app", "iterm2"},
	{"Apple Terminal", "Terminal.app", "appleterminal"},
	{"kitty", "kitty.app", "kitty"},
	{"WezTerm", "WezTerm.app", "wezterm"},
	{"Alacritty", "Alacritty.app", "alacritty"},
	{"Warp", "Warp.app", "warp"},
}

func terminalChecks() []dcheck { return platformTerminalChecks() }

// terminalHasDriver is the registry's answer to "can gtmux drive this terminal?".
// Indirected so a test can present a registry gtmux does not have yet: the defect this
// replaced was a hard-coded copy of the answer, and a copy that is accurate TODAY is
// invisible to any test that only asks about today.
var terminalHasDriver = terminal.HasDriver

// terminalInstalled reports whether a terminal .app bundle is present in the usual dirs.
func terminalInstalled(bundle string) bool {
	dirs := []string{"/Applications", filepath.Join(homeDir(), "Applications")}
	if bundle == "Terminal.app" { // Apple Terminal ships in the system utilities
		dirs = append(dirs, "/System/Applications/Utilities", "/Applications/Utilities")
	}
	for _, d := range dirs {
		if fileExists(filepath.Join(d, bundle)) {
			return true
		}
	}
	return false
}

// rowOtherTerminals lists terminals installed BESIDES the current host, each marked
// supported (has a gtmux driver → focus/restore/new work) or sensed-only.
func rowOtherTerminals() dcheck {
	label := i18n.Tr("other terminals", "其它终端")
	host := terminal.DetectedName()
	var parts []string
	for _, t := range knownTerminals {
		if t.key == host {
			continue // the host is the row above, driver or not
		}
		if !terminalInstalled(t.bundle) {
			continue
		}
		switch {
		case !terminalHasDriver(t.key):
			parts = append(parts, t.name+i18n.Tr(" (sensed)", "（仅感知）"))
		case t.key == "warp":
			// Warp has no per-tab scripting; rowTerminal says the same about the host.
			parts = append(parts, t.name+i18n.Tr(" (best-effort)", "（尽力支持）"))
		default:
			parts = append(parts, t.name+i18n.Tr(" (supported)", "（支持）"))
		}
	}
	if len(parts) == 0 {
		return dcheck{stInfo, label, i18n.Tr("none", "无"),
			i18n.Tr("only the host terminal is installed", "只装了宿主终端")}
	}
	return dcheck{stInfo, label, strconv.Itoa(len(parts)), strings.Join(parts, " · ")}
}

// --- menu-bar app (its own section) ---

// appChecks is the menu-bar app as its own concern: install state + version + on-disk
// path, and whether it's current with the CLI (the version-inconsistency the recent update
// fix now resolves).
func appChecks() []dcheck {
	if !hostplatform.Current().MenuBar {
		return []dcheck{{stInfo, i18n.Tr("menu-bar app", "菜单栏 App"), i18n.Tr("not applicable", "不适用"), i18n.Tr("Use the phone or browser with gtmux serve.", "运行 gtmux serve 后，从手机或浏览器连接。")}}
	}
	path := installedAppPath()
	if path == "" {
		return []dcheck{{stRec, i18n.Tr("installed", "安装"), i18n.Tr("not installed", "未装"),
			i18n.Tr("needed for desktop notifications; run `gtmux install app` (or `gtmux doctor --fix`)",
				"桌面通知需要它，跑 `gtmux install app`（或 `gtmux doctor --fix`）")}}
	}
	app := installedAppVersion()
	ver := i18n.Tr("unknown", "未知")
	if app != "" {
		ver = "v" + app
	}
	rows := []dcheck{
		{stOK, i18n.Tr("installed", "安装"), ver, i18n.Tr("delivers desktop notifications", "负责发桌面通知")},
		{stOK, i18n.Tr("path", "路径"), path, i18n.Tr("on-disk bundle", "磁盘上的 bundle")},
	}
	cli := strings.TrimPrefix(Version, "v")
	if app != "" && cli != "" && app != cli {
		if compareSemverStrings(app, cli) > 0 {
			rows = append(rows, dcheck{stRec, i18n.Tr("up to date", "是否最新"), i18n.Tr("ahead of CLI", "新于 CLI"),
				i18n.Tr("app v"+app+" > CLI v"+cli+"; `gtmux update` aligns both",
					"app v"+app+" > CLI v"+cli+"，`gtmux update` 可同步两者版本")})
		} else {
			rows = append(rows, dcheck{stRec, i18n.Tr("up to date", "是否最新"), i18n.Tr("behind CLI", "落后 CLI"),
				i18n.Tr("app v"+app+" < CLI v"+cli+"; `gtmux update` refreshes it",
					"app v"+app+" < CLI v"+cli+"，`gtmux update` 能更新滞后的 app")})
		}
	}
	return rows
}

// --- remote access ---

func remoteChecks() []dcheck {
	rows := append([]dcheck{rowCloudflared()}, platformSleepChecks()...)
	rows = append(rows, rowServeRunning())
	if r, ok := rowTunnel(); ok {
		rows = append(rows, r)
	}
	return append(append(rows, rowLiveActivity()), platformServiceChecks()...)
}

// localServeGet reads a host-only endpoint off the serve running on this Mac. Kept
// small and local to doctor: it answers "what does the RUNNING process think", which no
// file on disk can (the Live Activity token is held in memory by design).
func localServeGet(path string) ([]byte, error) {
	req, err := http.NewRequest(http.MethodGet, fmt.Sprintf("http://127.0.0.1:%d%s", defaultServePort, path), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+resolveServeToken(""))
	req.Header.Set(server.ActorHeader, "system")
	resp, err := (&http.Client{Timeout: 2 * time.Second}).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("serve returned %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 1<<20))
}

// rowLiveActivity reports whether this Mac can still update the phone's lock-screen
// card.
//
// The card is the one surface that FAILS INVISIBLY. Its relative times are rendered on
// the phone from the last pushed state, so when the Mac stops pushing, the card does not
// go blank or stale-looking — it keeps counting, and reads as a session that has been
// working for hours. Measured 2026-08-22: nearly three hours of that, while the phone
// was connected the whole time and nothing on either side said the push token was gone.
//
// The token lives in the running serve's memory, so this asks the serve rather than a
// file. No serve, or no push configured, is not a fault to report here — rowServeRunning
// covers the first and push is optional.
func rowLiveActivity() dcheck {
	label := i18n.Tr("lock-screen card", "锁屏卡片")
	note := i18n.Tr("This server pushes Live Activity updates to the phone.",
		"手机实时活动由此服务器推送更新。")
	body, err := localServeGet("/api/push/tokens")
	if err != nil {
		return dcheck{stInfo, label, i18n.Tr("serve not answering", "服务未响应"), note}
	}
	var payload struct {
		Activities []struct {
			Env          string `json:"env"`
			RegisteredAt int64  `json:"registeredAt"`
		} `json:"activities"`
		LastPush            int64 `json:"activityLastPush"`
		ActivityFails       int   `json:"activityFails"`
		ActivityLastFail    int64 `json:"activityLastFail"`
		ActivityConsecFails *int  `json:"activityConsecFails"`
		ActivityLastSuccess int64 `json:"activityLastSuccess"`
		PushFails           int   `json:"pushFails"`
		PushLastFail        int64 `json:"pushLastFail"`
		PushConsecFails     *int  `json:"pushConsecFails"`
		PushLastSuccess     int64 `json:"pushLastSuccess"`
		ActivityStartTokens int   `json:"activityStartTokens"`
	}
	if json.Unmarshal(body, &payload) != nil {
		return dcheck{stInfo, label, i18n.Tr("unreadable", "读不出"), note}
	}
	h := liveActivityHealth{
		registered:         len(payload.Activities),
		lastPush:           payload.LastPush,
		actFails:           payload.ActivityFails,
		actLastFail:        payload.ActivityLastFail,
		actLastSuccess:     payload.ActivityLastSuccess,
		pushFails:          payload.PushFails,
		pushLastFail:       payload.PushLastFail,
		pushLastSuccess:    payload.PushLastSuccess,
		startTokens:        payload.ActivityStartTokens,
		now:                time.Now().Unix(),
		hasActConsecFails:  payload.ActivityConsecFails != nil,
		hasPushConsecFails: payload.PushConsecFails != nil,
	}
	if payload.ActivityConsecFails != nil {
		h.actConsecFails = *payload.ActivityConsecFails
	}
	if payload.PushConsecFails != nil {
		h.pushConsecFails = *payload.PushConsecFails
	}
	return evalLiveActivityHealth(h)
}

type liveActivityHealth struct {
	registered         int
	lastPush           int64
	actFails           int
	actLastFail        int64
	actConsecFails     int
	hasActConsecFails  bool
	actLastSuccess     int64
	pushFails          int
	pushLastFail       int64
	pushConsecFails    int
	hasPushConsecFails bool
	pushLastSuccess    int64
	startTokens        int
	now                int64
}

func evalLiveActivityCheck(registered int, lastPush int64, actFails int, actLastFail int64, pushFails int, pushLastFail int64, startTokens int, now int64) dcheck {
	return evalLiveActivityHealth(liveActivityHealth{
		registered:   registered,
		lastPush:     lastPush,
		actFails:     actFails,
		actLastFail:  actLastFail,
		pushFails:    pushFails,
		pushLastFail: pushLastFail,
		startTokens:  startTokens,
		now:          now,
	})
}

func (h liveActivityHealth) activeFailureCounts() (actActive, pushActive int) {
	if h.hasActConsecFails {
		actActive = h.actConsecFails
	} else if h.actFails > 0 {
		// Older serve builds omit consecutive failure counters; if a newer push succeeded
		// after the last failure, treat the earlier blip as recovered.
		if !(h.lastPush > 0 && h.actLastFail > 0 && h.lastPush > h.actLastFail) {
			actActive = h.actFails
		}
	}
	if h.hasPushConsecFails {
		pushActive = h.pushConsecFails
	} else if h.pushFails > 0 {
		if !(h.pushLastSuccess > 0 && h.pushLastFail > 0 && h.pushLastSuccess > h.pushLastFail) {
			pushActive = h.pushFails
		}
	}
	return actActive, pushActive
}

func evalLiveActivityHealth(h liveActivityHealth) dcheck {
	label := i18n.Tr("lock-screen card", "锁屏卡片")
	note := i18n.Tr("This server pushes Live Activity updates to the phone.",
		"手机实时活动由此服务器推送更新。")
	actActive, pushActive := h.activeFailureCounts()
	activeTotal := actActive + pushActive
	histTotal := h.actFails + h.pushFails
	if h.registered == 0 {
		if h.startTokens > 0 {
			val := fmt.Sprintf(i18n.Tr("idle · Push-to-Start ready (%d)", "空闲 · 已支持远程拉起 (%d)"), h.startTokens)
			if activeTotal > 0 {
				val += fmt.Sprintf(i18n.Tr(" · %d push failures", " · %d 次推送失败"), activeTotal)
				return dcheck{stRec, label, val, i18n.Tr("Push updates are failing. Check relay connectivity and `gtmux logs`.", "推送失败，请检查 relay 连通性与 `gtmux logs`。")}
			}
			okNote := i18n.Tr("No card is currently open, but a Push-to-Start token is registered so active work can start one remotely.", "当前未开启卡片，但已注册远程拉起 token，有任务活跃时可自动开启。")
			if histTotal > 0 {
				okNote = fmt.Sprintf(i18n.Tr("Push delivery recovered after %d earlier failures.", "推送已恢复（此前有 %d 次失败）。"), histTotal)
			}
			return dcheck{stOK, label, val, okNote}
		}
		if pushActive > 0 {
			return dcheck{stRec, label, fmt.Sprintf(i18n.Tr("no card · %d alert failures", "无卡片 · %d 次通知失败"), pushActive),
				i18n.Tr("Alert pushes are failing. Check relay connectivity and `gtmux logs`.", "通知推送失败，请检查 relay 连通性与 `gtmux logs`。")}
		}
		return dcheck{stInfo, label, i18n.Tr("no card registered", "没有已注册的卡片"),
			i18n.Tr("No Live Activity is registered with this server. Open the phone app to start one or register it again.",
				"此服务器没有已注册的实时活动。请打开手机 App 启动或重新注册。")}
	}
	val := fmt.Sprintf(i18n.Tr("%d registered", "已注册 %d 个"), h.registered)
	lastOK := h.actLastSuccess
	if lastOK == 0 {
		lastOK = h.lastPush
	}
	if lastOK > 0 {
		val += " · " + i18n.Tr("last push ", "上次推送 ") + humanize.AgeShort(h.now-lastOK)
	}
	if activeTotal > 0 {
		failAt := int64(0)
		if actActive > 0 && h.actLastFail > failAt {
			failAt = h.actLastFail
		}
		if pushActive > 0 && h.pushLastFail > failAt {
			failAt = h.pushLastFail
		}
		val += fmt.Sprintf(i18n.Tr(" · %d failures", " · %d 次失败"), activeTotal)
		if failAt > 0 {
			val += " (" + humanize.AgeShort(h.now-failAt) + ")"
		}
		return dcheck{stRec, label, val, i18n.Tr("Live Activity push updates are failing. Check relay connectivity and `gtmux logs`.", "实时活动推送失败，请检查 relay 连通性与 `gtmux logs`。")}
	}
	if histTotal > 0 {
		note = fmt.Sprintf(i18n.Tr("This server pushes Live Activity updates to the phone (recovered after %d earlier failures).",
			"手机实时活动由此服务器推送更新（此前有 %d 次失败，现已恢复）。"), histTotal)
	}
	return dcheck{stOK, label, val, note}
}

// rowServeRunning reports whether a local gtmux serve is actually LISTENING (the phone's
// endpoint), not just whether cloudflared is installed — an installed tunnel with no serve
// behind it still can't answer the phone.
func rowServeRunning() dcheck {
	label := i18n.Tr("serve", "服务")
	c, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", defaultServePort), 400*time.Millisecond)
	if err != nil {
		return dcheck{stInfo, label, i18n.Tr("not running", "未运行"),
			i18n.Tr("No listener on :8765. Run `gtmux serve` for foreground access or `gtmux serve --service` for a background service. A server using another port is not checked here.",
				"本机 :8765 没有监听服务。运行 `gtmux serve` 在前台启动，或用 `gtmux serve --service` 配置后台服务；此项不检查其他端口。")}
	}
	_ = c.Close()
	// Running locally is not the same as reachable: under Anywhere the phone comes in
	// through the tunnel, so the claim waits for the tunnel's own status.
	note := i18n.Tr("A local listener is present; confirm connectivity from the phone's network.", "本机已有监听服务；请在手机所在网络确认能否连接。")
	if tunnelBackend() != "none" {
		// "Connected" is this Mac's own health check of the tunnel's public address. It
		// shows the tunnel works from here, not that the phone's network reaches it, so
		// it says no more than that (%12, 2026-10-06: it said "from anywhere").
		if st, fresh := diag.ReadStatus("tunnel"); fresh && st.State == tunnelConnected {
			note = i18n.Tr("A local listener is present and the server's last tunnel check passed. Confirm connectivity from the phone's network.",
				"本机已有监听服务，最近一次隧道检查通过。请在手机所在网络确认能否连接。")
		} else {
			note = i18n.Tr("A local listener is present. Check the tunnel result and confirm connectivity from the phone.",
				"本机已有监听服务。请查看隧道检查结果，并在手机上确认连接。")
		}
	}
	return dcheck{stOK, label, i18n.Tr("running :8765", "运行中 :8765"), note}
}

// rowTunnel reports the tunnel from status/tunnel.json, for either backend. ok=false
// when this Mac has no tunnel set up (LAN only, or remote access off).
func rowTunnel() (dcheck, bool) {
	backend := tunnelBackend()
	if backend == "none" {
		return dcheck{}, false
	}
	label := i18n.Tr("tunnel", "隧道")
	st, fresh := diag.ReadStatus("tunnel")
	if !fresh {
		return dcheck{stRec, label, backend + i18n.Tr(" · no current status", " · 没有最新状态"),
			i18n.Tr("the tunnel service is not reporting; is it running? `gtmux tunnel --service` restarts it",
				"隧道服务没在上报状态，它还在跑吗？`gtmux tunnel --service` 可以重启")}, true
	}
	since := st.Since.Local().Format("01-02 15:04")
	switch st.State {
	case tunnelConnected:
		return dcheck{stOK, label, fmt.Sprintf("%s · %s %s", backend, i18n.Tr("connected since", "已连上，自"), since),
			i18n.Tr("checked end to end, the way the phone connects", "按手机连接的路径端到端验证过")}, true
	case tunnelDown:
		errText, _ := st.Detail["lastError"].(string)
		note := i18n.Tr("`gtmux logs --component tunnel` has the history", "`gtmux logs --component tunnel` 有来龙去脉")
		if strings.TrimSpace(errText) != "" {
			note = errText + " · " + note
		}
		return dcheck{stRec, label, fmt.Sprintf("%s · %s %s", backend, i18n.Tr("down since", "断开，自"), since),
			note}, true
	}
	return dcheck{stInfo, label, backend + i18n.Tr(" · connecting", " · 连接中"), ""}, true
}

// --- storage: phone uploads ---

// rowUploads surfaces attachments kept for use by the receiving agent.
func rowUploads() dcheck {
	label := i18n.Tr("phone uploads", "手机上传")
	n, size := dirCountSize(uploadsDir())
	if n == 0 {
		return dcheck{stInfo, label, i18n.Tr("empty", "空"),
			i18n.Tr("images the phone sends into a pane stage here", "手机发进 pane 的图片暂存在此")}
	}
	note := uploadsDir() + i18n.Tr(" · review active attachment references before removing anything", " · 清理前请核对仍在使用的附件引用")
	val := fmt.Sprintf("%s (%d)", humanBytes(size), n)
	if size >= 100<<20 { // 100 MB — worth clearing
		return dcheck{stRec, label, val, note}
	}
	return dcheck{stInfo, label, val, note}
}

func rowArtifacts() dcheck {
	label := i18n.Tr("conversation previews", "会话文件预览")
	st, err := artifact.Inspect(time.Now())
	if err != nil {
		return dcheck{stRec, label, i18n.Tr("unreadable", "无法读取"),
			state.RootStorePath("artifacts") + " · " + err.Error()}
	}
	if st.Files == 0 {
		return dcheck{stInfo, label, i18n.Tr("empty", "空"),
			i18n.Tr("private snapshots of conversation files opened on paired devices", "供已配对设备预览的会话文件私有快照")}
	}
	val := fmt.Sprintf("%s / %s (%d/%d)", humanBytes(st.Bytes), humanBytes(artifact.MaxStoredBytes), st.Files, artifact.MaxFiles)
	note := state.RootStorePath("artifacts")
	if st.ReclaimableFiles > 0 {
		note += fmt.Sprintf(i18n.Tr(" · %s (%d) reclaimable (`gtmux doctor --fix` or `gtmux artifact prune`)",
			" · 可安全回收 %s（%d 份，运行 `gtmux doctor --fix` 或 `gtmux artifact prune`）"),
			humanBytes(st.ReclaimableBytes), st.ReclaimableFiles)
	}
	if st.Files >= artifact.MaxFiles || st.Bytes >= artifact.MaxStoredBytes {
		if st.ReclaimableFiles == 0 {
			note += i18n.Tr(" · preview storage is full; inspect pinned copies with `gtmux artifact list`",
				" · 预览空间已满；可用 `gtmux artifact list` 查看显式保留的快照")
		}
		return dcheck{stMiss, label, val, note}
	}
	if st.Files >= artifact.MaxFiles*4/5 || st.Bytes >= artifact.MaxStoredBytes*4/5 || st.ReclaimableBytes >= 100<<20 {
		return dcheck{stRec, label, val, note}
	}
	return dcheck{stInfo, label, val, note}
}

// uploadsDir is where a file handed to an agent by path lives: the phone's uploads
// (saveUpload) and `gtmux send --attach` alike, pruned by age and size (diskhygiene).
func uploadsDir() string { return state.RootStorePath("uploads") }

// dirCountSize returns the file count + total bytes of a directory tree (0,0 if absent).
func dirCountSize(dir string) (int, int64) {
	var n int
	var size int64
	_ = filepath.WalkDir(dir, func(_ string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		n++
		if info, e := d.Info(); e == nil {
			size += info.Size()
		}
		return nil
	})
	return n, size
}

// --- HQ (supervisor health, detailed) ---

// hqChecks reports the supervisor's own health in more detail than a single cadence line:
// its home, the situation board's freshness, the knowledge base's shape, and the
// maintenance cadences. Only assembled when an HQ home exists.
func hqChecks(now int64) []dcheck {
	rows := []dcheck{
		{stOK, i18n.Tr("home", "家目录"), i18n.Tr("present", "存在"), state.HQHome()},
		rowHQBoard(now),
		rowHQKnowledge(),
		vaultRow(),
		localCharterRow(),
		hqConsumptionCheck(now),
		hqSessionHealthCheck(now),
	}
	return append(rows, hqMaintenanceChecks(now)...)
}

// rowHQBoard reports the situation board's readability, freshness, and overall
// budget. Routine per-entry trimming is handled internally by HQ's self-check
// rather than escalated to the user in doctor.
func rowHQBoard(now int64) dcheck {
	label := i18n.Tr("board", "看板")
	boardPath := hq.BoardPath()
	info, err := os.Stat(boardPath)
	if err != nil {
		if os.IsNotExist(err) {
			return dcheck{stInfo, label, i18n.Tr("none yet", "尚无"),
				i18n.Tr("notes/board.md not written yet; HQ writes it as it works", "HQ 尚未创建 notes/board.md 态势记录。")}
		}
		return dcheck{stRec, label, i18n.Tr("unreadable", "无法读取"),
			i18n.Tr("Cannot inspect notes/board.md: ", "无法读取 notes/board.md：") + err.Error()}
	}
	if info.IsDir() {
		return dcheck{stRec, label, i18n.Tr("invalid path", "路径异常"),
			i18n.Tr("notes/board.md is a directory instead of a Markdown file.", "notes/board.md 是目录而非 Markdown 文件。")}
	}
	raw, err := os.ReadFile(boardPath)
	if err != nil {
		return dcheck{stRec, label, i18n.Tr("unreadable", "无法读取"),
			i18n.Tr("Cannot read notes/board.md: ", "无法读取 notes/board.md：") + err.Error()}
	}
	if !utf8.Valid(raw) {
		return dcheck{stRec, label, i18n.Tr("corrupted", "文件损坏"),
			i18n.Tr("notes/board.md is not valid UTF-8 text. Check or restore it from HQ snapshots.", "notes/board.md 内容不是有效 UTF-8 文本，请检查或从 HQ 快照恢复。")}
	}
	val := humanize.AgeShort(now-info.ModTime().Unix()) + i18n.Tr(" ago · ", "前 · ") + humanBytes(info.Size())
	if bytes, lines, over := hq.OversizeBoard(); over {
		return dcheck{stRec, label, val, fmt.Sprintf(i18n.Tr(
			"Board exceeds overall budget (%s, %d lines; limit %s / %d lines). Trim ## ② Handoff log to at most 10 entries and move older history to notes or knowledge.",
			"态势板整体超出上限（%s，%d 行；上限 %s / %d 行）。请精简 ## ② 交接记录至 10 条以内，并将历史迁入笔记或知识库。"),
			humanBytes(int64(bytes)), lines, humanBytes(hq.BoardByteBudget), hq.BoardLineBudget)}
	}
	return dcheck{stOK, label, val, i18n.Tr("HQ's persistent situation board (survives resets)", "HQ 的常驻情况看板（跨重置保存）")}
}

// rowHQKnowledge reports the knowledge base's shape: curated topics + how much is queued
// for the next distill pass (the learning loop's inbox).
func rowHQKnowledge() dcheck {
	return rowHQKnowledgeAt(knowledge.Dir())
}

func rowHQKnowledgeAt(kdir string) dcheck {
	label := i18n.Tr("knowledge base", "知识库")
	topics := 0
	entries, _ := os.ReadDir(kdir)
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".md") {
			topics++
		}
	}
	if topics == 0 {
		return dcheck{stInfo, label, i18n.Tr("none", "无"),
			i18n.Tr("no knowledge topics yet; HQ files its lessons here", "尚无知识主题，HQ 会在此沉淀教训")}
	}
	val := fmt.Sprintf(i18n.Tr("%d topics", "%d 主题"), topics)
	pending, err := knowledge.ReadPendingCandidatesAt(kdir)
	if err != nil {
		return dcheck{stRec, label, val, i18n.Tr("Pending candidates could not be read", "无法读取待处理候选")}
	}
	note := fmt.Sprintf(i18n.Tr("curated lessons; %d pending distill", "沉淀的教训；%d 条待蒸馏"), len(pending))
	return dcheck{stOK, label, val, note}
}

// brewOutdatedVersion returns the newer version Homebrew has for a formula, or "" when
// it's current / not brew-managed / brew absent. `brew outdated --json=v2` reads the local
// formula cache; Homebrew may still block on a lock or child process, so bound it.
func brewOutdatedVersion(formula string) string {
	brew := lookTool("brew")
	if brew == "" {
		return ""
	}
	return brewOutdatedVersionWithTimeout(brew, formula, 5*time.Second)
}

func brewOutdatedVersionWithTimeout(brew, formula string, timeout time.Duration) string {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, brew, "outdated", "--json=v2", formula)
	cmd.Env = append(os.Environ(), "HOMEBREW_NO_AUTO_UPDATE=1")
	cmd.WaitDelay = 200 * time.Millisecond
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	var parsed struct {
		Formulae []struct {
			CurrentVersion string `json:"current_version"`
		} `json:"formulae"`
	}
	if json.Unmarshal(out, &parsed) != nil || len(parsed.Formulae) == 0 {
		return ""
	}
	return parsed.Formulae[0].CurrentVersion
}

// --- shared probes (also used by doctorFix) ---

// A failed read is not evidence that the user's options are missing. Check the
// connection before deriving recommendations or rewriting configuration.
func tmuxOptionsError() error {
	_, err := tmux.Run("show-options", "-g")
	return err
}

func tmuxErrorText(err error) string {
	var exit *exec.ExitError
	if errors.As(err, &exit) && len(exit.Stderr) > 0 {
		return strings.TrimSpace(string(exit.Stderr))
	}
	return err.Error()
}

func tmuxSettingsChecks() []dcheck {
	if tmux.Bin == "" {
		return nil // rowTmux already explains the missing executable.
	}
	if err := tmuxOptionsError(); err != nil {
		return []dcheck{{stMiss, i18n.Tr("tmux connection", "tmux 连接"), tmuxErrorText(err),
			i18n.Tr("cannot read live settings; start tmux or run doctor from a terminal with access to its socket",
				"无法读取当前设置；请启动 tmux，或在能访问其 socket 的终端运行 doctor")}}
	}
	var rows []dcheck
	if hostplatform.Current().DesktopFocus {
		rows = append(rows, rowSetTitles(), rowWindowNameSource(), rowPaneIDsInTabs())
	}
	return append(rows, rowPaneTitles(), rowHyperlinks(), rowHistory())
}

// tmuxOpt reads a global tmux option's value ("" if unset/error).
func tmuxOpt(name string) string {
	lines := tmux.Lines("show", "-gv", name)
	if len(lines) == 0 {
		return ""
	}
	return strings.TrimSpace(lines[0])
}

// tmuxOptAll is tmuxOpt for an ARRAY option. `show -gv terminal-features` prints one
// line per entry, and tmuxOpt keeps only the first — so a `set -as` append landed on a
// later line and read as absent. That made the hyperlinks step re-offer itself forever
// (caught by its idempotency check, not by reading the code).
func tmuxOptAll(name string) string {
	return strings.Join(tmux.Lines("show", "-gv", name), "\n")
}

// tmuxHook returns a hook's command, or "" when it is unset.
//
// It asks for the hook BY NAME. Measured: `show-hooks -g` without a name does not list a
// hook that has been set — it prints the known hook names — so scanning that output for
// one would report every configured hook as absent. With a name it prints
// `pane-exited[0] <command>`, so the value is what follows the first space.
func tmuxHook(name string) string {
	lines := tmux.Lines("show-hooks", "-g", name)
	if len(lines) == 0 {
		return ""
	}
	f := strings.SplitN(strings.TrimSpace(lines[0]), " ", 2)
	if len(f) < 2 {
		return ""
	}
	return strings.TrimSpace(f[1])
}

// pluginDir returns the install dir of a TPM plugin if present.
func pluginDir(name string) string {
	for _, base := range []string{
		filepath.Join(homeDir(), ".tmux", "plugins"),
		filepath.Join(homeDir(), ".config", "tmux", "plugins"),
	} {
		p := filepath.Join(base, name)
		if fi, err := os.Stat(p); err == nil && fi.IsDir() {
			return p
		}
	}
	return ""
}

// claudeHookInstalled reports whether ~/.claude/settings.json has a gtmux hook.
func claudeHookInstalled() bool {
	b, err := os.ReadFile(claudeSettingsPath())
	if err != nil {
		return false
	}
	var m map[string]any
	if json.Unmarshal(b, &m) != nil {
		return false
	}
	hooks, _ := m["hooks"].(map[string]any)
	for _, ev := range hooks {
		arr, _ := ev.([]any)
		for _, item := range arr {
			obj, _ := item.(map[string]any)
			inner, _ := obj["hooks"].([]any)
			for _, h := range inner {
				ho, _ := h.(map[string]any)
				if cmd, _ := ho["command"].(string); isGtmuxHookCommand(cmd) {
					return true
				}
			}
		}
	}
	return false
}

// codexNotifyIsGtmux reports whether Codex's notify points at gtmux.
func codexNotifyIsGtmux() bool {
	b, err := os.ReadFile(filepath.Join(homeDir(), ".codex", "config.toml"))
	if err != nil {
		return false
	}
	for _, line := range strings.Split(string(b), "\n") {
		l := strings.TrimSpace(line)
		if strings.HasPrefix(l, "notify") && strings.Contains(l, "gtmux") && strings.Contains(l, "codex") {
			return true
		}
	}
	return false
}

// Keep the doctor's size labels independent of the supervisor package.
func humanBytes(n int64) string {
	switch {
	case n >= 1<<30:
		return strconv.FormatFloat(float64(n)/(1<<30), 'f', 1, 64) + " GB"
	case n >= 1<<20:
		return strconv.FormatInt(n>>20, 10) + " MB"
	case n >= 1<<10:
		return strconv.FormatInt(n>>10, 10) + " KB"
	default:
		return strconv.FormatInt(n, 10) + " B"
	}
}

// --- server mode (openspec change server-mode) ---

// sleepChecksFor is the pure decision half, so every branch is testable without
// touching the machine.
func sleepChecksFor(st servermode.Status, stale bool) []dcheck {
	if !st.SystemDisableSleep && !st.PersistedDisableSleep && !st.OwnedByGtmux {
		return nil // never used here — say nothing
	}
	label := i18n.Tr("sleep setting", "睡眠设置")
	manual := i18n.Tr("undo it with: sudo pmset -a disablesleep 0",
		"手动恢复：sudo pmset -a disablesleep 0")

	switch {
	case st.State == servermode.StateUnknown:
		return []dcheck{{stRec, label, i18n.Tr("cannot be read", "读不到"),
			i18n.Tr("the kernel's power node cannot be read, so whether this Mac sleeps is unknown",
				"读不到内核的电源节点，不知道这台 Mac 会不会睡")}}

	case st.State == servermode.StateLapsed:
		return []dcheck{{stRec, label, i18n.Tr("lapsed", "已失效"),
			i18n.Tr("gtmux thinks server mode is on but the kernel disabled it; treat the closed-lid session as over",
				"gtmux 以为服务器模式开着，但内核已关闭，请认为合盖会话已结束")}}

	case st.SystemDisableSleep && !st.OwnedByGtmux:
		return []dcheck{{stRec, label, i18n.Tr("this Mac will not sleep", "这台 Mac 不会睡眠"),
			i18n.Tr("not set by gtmux; reported only, never changed for you. ", "不是 gtmux 设的，只报告、不代改。") + manual}}

	case st.SystemDisableSleep:
		// Ours. Fresh heartbeat = server mode in use; stale = left behind.
		if !stale {
			return []dcheck{{stOK, label, i18n.Tr("server mode on", "服务器模式开启中"),
				i18n.Tr("deliberate: the lid may close", "有意为之：合盖不会睡")}}
		}
		return []dcheck{{stMiss, label, i18n.Tr("left disabled by gtmux", "被 gtmux 留在关闭睡眠状态"),
			i18n.Tr("no live server mode; this Mac cannot sleep. ", "没有在运行的服务器模式，而这台 Mac 无法睡眠。") + manual}}

	default:
		// Live sleep is fine but the persisted value would disable it again.
		return []dcheck{{stRec, label, i18n.Tr("persisted as disabled", "落盘为禁止睡眠"),
			i18n.Tr("sleeps now, but the stored setting would disable it after a reboot. ",
				"现在能睡，但落盘的设置会在重启后再次禁止。") + manual}}
	}
}

// staleBindingLead is how far ahead an UNBOUND session must be before the binding
// beside it is called stale. A few minutes of lead is normal: an agent that just
// started a new session fires its hook moments later and the binding catches up.
const staleBindingLead = 10 * 60

// staleBindingFresh bounds the row to a binding that is stale RIGHT NOW: the
// unclaimed session beside it must itself have been active within this window.
//
// Without it the row flags leftovers. Measured on a real fleet: pane %17 is bound to
// a session last spoken to 22 days ago and shares its directory with an unrelated
// session from two weeks before that — newer than the binding, owned by nobody, and
// completely inert. That is a folder with old files in it, not a pane whose chat is
// lying to its reader.
//
// The trade-off is deliberate and worth stating: a binding that went stale days ago
// and then went quiet is NOT reported, because at that point it is indistinguishable
// from the leftovers. What this row catches is the case that costs hours — a live
// conversation running beside a pane that is still serving the old one.
const staleBindingFresh = 2 * 60 * 60

// rowStaleBindings reports panes whose chat is being served from a log the agent
// has moved on from.
//
// On 2026-08-18 pane %13 spent 5h15m in exactly that state: Claude moved the
// conversation into a background session host, the hook lost its $TMUX_PANE and was
// filed as a native session, and the pane's binding kept naming a log whose last
// message was five hours old. Nothing errored anywhere — the phone showed a calm,
// complete conversation and the radar showed a settled `idle`.
//
// paneidentity.go closes the way that binding went stale. This row exists because the
// SILENCE is the real defect: a binding can go stale for reasons we have not met yet,
// and a reader must never again be shown five-hour-old history as if it were current.
//
// The question it asks is the one that actually distinguishes the failure: does this
// pane's own session DIRECTORY hold a NEWER conversation that no pane is bound to? A
// first attempt compared the pane's tmux activity against its log instead, and flagged
// 13 of 13 panes on a real fleet — `window_activity` is a WINDOW's clock, so a
// neighbouring pane's output makes a month-idle agent look busy. An unclaimed newer
// session in the same directory is the evidence; anything else is a proxy for it.
func rowStaleBindings() dcheck {
	return staleBindingsFor(radar.GatherPanes(), time.Now().Unix(), verifiedCodexChatBinding)
}

func staleBindingsFor(panes []radar.PaneRow, now int64, verify func(string, resume.Record) bool) dcheck {
	label := i18n.Tr("chat binding", "会话绑定")
	note := i18n.Tr("the chat is served from the log a pane is bound to",
		"手机/网页的对话正是从 pane 绑定的那份记录里读出来的")
	type bound struct {
		pane string
		rec  resume.Record
		path string
		last int64
	}
	var bounds []bound
	verified := 0
	var unavailable, missing, unverified, stopped, focus []string
	addFocus := func(pane string) {
		if len(focus) < 8 && pane != "" && paneIDRe.FindString(pane) == pane {
			focus = append(focus, "gtmux focus "+pane)
		}
	}
	claimed := map[string]bool{} // every session id some pane already owns
	currentClients := map[string]bool{}
	for _, attachment := range agentclient.All() {
		currentClients[attachment.Pane] = true
	}
	for _, p := range panes {
		if p.Tier != "agent" || p.Loc == "" {
			continue
		}
		if currentClients[p.PaneID] {
			verified++ // same exact current-client override as the transcript API
			continue
		}
		currentCodex := agents.KeyForLabel(p.Agent) == "codex"
		rec, ok := resume.Load(p.Loc)
		if !ok || rec.SessionID == "" {
			if doctorExpectsConversation(p.Agent) {
				missing = append(missing, p.PaneID+" (resume-record-unavailable)")
				if currentCodex {
					addFocus(p.PaneID)
				}
			}
			continue
		}
		claimed[rec.SessionID] = true
		if rec.Agent == "codex" && verify(p.Loc, rec) {
			verified++
			// A newer file beside this conversation cannot contradict this
			// exact live frontend. Codex threads share the date directory.
			continue
		}
		if rec.Agent == "codex" && rec.Frontend != "" {
			// A retained index can outlive the agent currently in this pane.
			if currentCodex {
				addFocus(p.PaneID)
			}
			_, live, reason := resume.LoadLiveDiagnostic(p.Loc)
			if !live {
				unavailable = append(unavailable, p.PaneID+" ("+reason+")")
				if resume.LoadFrontendRecoveryKind(p.Loc) == resume.FrontendRecoveryStopped {
					stopped = append(stopped, p.PaneID)
				}
			} else {
				unverified = append(unverified, p.PaneID+" (current-client-unverified)")
			}
			continue // current proof failure is not a directory-recency question
		}
		path := transcript.LogPath(rec.Agent, rec.SessionID)
		if path == "" {
			continue
		}
		bounds = append(bounds, bound{pane: p.PaneID, rec: rec, path: path,
			last: transcript.LastMessageTime(rec.Agent, rec.SessionID)})
	}

	var stale []string
	for _, b := range bounds {
		if b.last == 0 {
			continue // a log we cannot read says nothing about the binding
		}
		newer := newestUnclaimedSession(b.path, b.rec, claimed, b.last)
		if newer > b.last+staleBindingLead && now-newer < staleBindingFresh {
			stale = append(stale, fmt.Sprintf("%s (%s)", b.pane, humanize.AgeShort(now-b.last)))
		}
	}
	switch {
	case len(unavailable) > 0:
		note := doctorAssociationDetails(unavailable, missing, unverified)
		if len(stopped) > 0 {
			note += fmt.Sprintf(i18n.Tr(". Frontend stopped: %s; waiting cannot restore it.", "。前端已退出：%s，等待不会恢复。"), strings.Join(stopped, ", "))
		}
		if len(stopped) < len(unavailable) {
			note += i18n.Tr(" Automatic recovery for the other panes cannot be confirmed.", " 其余窗格的自动恢复无法确认。")
		}
		return dcheck{stMiss, label, fmt.Sprintf(i18n.Tr("%d unavailable", "%d 个未关联"), len(unavailable)),
			note + doctorCodexResumeGuidance(focus)}
	case len(missing)+len(unverified) > 0:
		note := doctorAssociationDetails(missing, unverified)
		if len(focus) == 0 {
			note += i18n.Tr(". Select a conversation in this terminal, or resume it normally if it stays unlinked.",
				"。请在对应终端选定对话；若仍未关联，可正常退出后续开。")
		}
		return dcheck{stRec, label, fmt.Sprintf(i18n.Tr("%d need verification", "%d 个待核实"), len(missing)+len(unverified)),
			note + doctorCodexResumeGuidance(focus)}
	case len(bounds) == 0 && verified == 0:
		return dcheck{stInfo, label, i18n.Tr("nothing bound yet", "暂无绑定"), note}
	case len(bounds) == 0:
		return dcheck{stOK, label,
			fmt.Sprintf(i18n.Tr("%d live", "%d 个在跟"), len(bounds)+verified), note}
	case len(stale) == 0:
		return dcheck{stInfo, label, fmt.Sprintf(i18n.Tr("%d historical bindings; %d current verified", "%d 个历史绑定，%d 个当前关联已核实"), len(bounds), verified),
			i18n.Tr("Retained history is available; it does not prove that an older client is still the current conversation. No automatic rebinding is inferred from log timestamps.", "历史记录仍可读取，但不能据此确认旧客户端仍属于当前对话；不会根据日志时间自动改绑。")}
	default:
		return dcheck{stInfo, label, i18n.Tr("Directory hint only · binding fault unconfirmed", "仅有目录线索，未确认绑定异常"),
			i18n.Tr("Current managed frontends verify their own thread automatically. Nearby history alone does not establish a binding fault; no repair is proposed from directory recency.",
				"受管客户端会自动确认当前线程。同目录下出现较新的历史不足以判定绑定错误，因此不据此要求修复或重新绑定。")}
	}
}

func doctorCodexResumeGuidance(focus []string) string {
	if len(focus) == 0 {
		return ""
	}
	return i18n.Tr(" Open the affected Codex terminal with ", " 打开对应 Codex 窗格：") + strings.Join(focus, ", ") +
		i18n.Tr(". If the link stays unavailable, save any draft and let the current turn finish. Exit normally, then use the original launcher and `CODEX_HOME` if customized. For a standard launch, run `gtmux codex -- resume` in the same pane and select the original conversation.",
			"。若持续未关联，请先保存草稿并等当前回合结束，再正常退出。原来使用自定义启动器或 `CODEX_HOME` 时请沿用。标准启动可在原窗格运行 `gtmux codex -- resume`，选择原对话。")
}

func doctorExpectsConversation(label string) bool {
	key := agents.KeyForLabel(label)
	for _, manifest := range agents.All() {
		if manifest.Key == key {
			return manifest.Content != "" || len(manifest.TerminalClients) > 0
		}
	}
	return false
}

func doctorAssociationDetails(groups ...[]string) string {
	var all []string
	for _, group := range groups {
		all = append(all, group...)
	}
	if len(all) <= 8 {
		return strings.Join(all, "; ")
	}
	return strings.Join(all[:8], "; ") + fmt.Sprintf(i18n.Tr("; and %d more", "；另有 %d 个"), len(all)-8)
}

func verifiedCodexChatBinding(loc string, rec resume.Record) bool {
	f, ok := resume.CodexFrontendForThread(rec.HomeID, rec.SessionID)
	return ok && f.Loc == loc && f.Instance == rec.Frontend
}

// newestUnclaimedSession returns the last-message time of the newest session in
// `boundPath`'s directory that no pane is bound to. Agent-agnostic by construction:
// the directory and the file extension come from the pane's OWN log, so whatever
// layout an agent uses is the layout we search.
//
// Bounded on purpose — the mtime pre-filter means a directory of old sessions costs
// one stat each, and only a genuinely newer file is ever parsed.
func newestUnclaimedSession(boundPath string, rec resume.Record, claimed map[string]bool, boundLast int64) int64 {
	var newest int64
	// Filter against the bound log's last MESSAGE, never against its mtime. The file
	// that started all this had the NEWER mtime of the two — Claude appended a
	// `permission-mode` record to the dead log at 23:09 while the live conversation had
	// moved on at 17:47. An mtime pre-filter therefore skipped the very candidate it
	// existed to find, and this row stayed green through the exact failure it was
	// written for. mtime is a claim; the last message is the fact. (The stat filter
	// inside Neighbours uses boundLast for that reason.)
	for _, n := range transcript.Neighbours(rec.Agent, boundPath, boundLast) {
		if n.ID == rec.SessionID || claimed[n.ID] {
			continue
		}
		if t := transcript.LastMessageTime(rec.Agent, n.ID); t > newest {
			newest = t
		}
	}
	return newest
}

// hookSilenceGrace is how long a turn may run with no further hook event before its
// agent counts as silent. Generous: a session can legitimately work for a long stretch
// inside one turn, and this row must never cry wolf at a pane that is simply thinking.
const hookSilenceGrace int64 = 90 * 60

// rowHookSilence reports agents whose hooks are installed and configured, and which have
// nonetheless gone quiet in the middle of a turn.
//
// This is the failure mode the other hook rows cannot see. They answer "is it installed"
// and "is it installed completely" — both about the FILE. An agent can pass both and
// still be mute: measured 2026-08-29, reinstalling Codex's hooks under a running session
// left every Codex pane firing normally for two hours, then silent from 02:13 across all
// of them, because Codex re-read the changed file and stopped trusting the entries. No
// prompt on screen, nothing in the scrollback, nothing anywhere. An approval sat
// unanswered for six hours while the radar showed the session working.
//
// The evidence is the hook's OWN last word: a pane whose latest event opened a turn
// (`working`) and which has said nothing since for longer than the grace is a channel
// that broke mid-turn — the shape of that incident exactly. A pane whose last word was
// a SessionStart, a Stop or a wait is idle, or waiting on a person, and nothing about it
// disagrees with anything. The first version judged "busy" by tmux's `window_activity`
// instead, and on 2026-09-14 that named fourteen sessions that had been restored after a
// reboot at 09:33 and never touched since: something bumps every window's activity on
// this machine every few minutes (bash panes included), so an eight-hour idle read as
// eight hours of painting with no word. Activity is a claim; the hook's state is the fact.
func rowHookSilence() dcheck {
	label := i18n.Tr("hook traffic", "hook 通路")
	var silentIDs []string
	note := i18n.Tr("an agent whose hooks are installed can still stop firing them",
		"hook 装着、也没坏，仍然可能根本不再触发")
	now := time.Now().Unix()

	// The window is a DURATION (Read's first argument), long enough to hold the newest
	// event of a turn that opened before the grace; the first version passed a timestamp
	// here and scanned the whole log.
	last := map[string]events.Record{} // pane → newest event
	for _, r := range events.Read(48*3600, now) {
		if r.Pane != "" && r.Ts >= last[r.Pane].Ts {
			last[r.Pane] = r
		}
	}

	var agentPanes []string
	for _, p := range radar.GatherPanes() {
		if p.Tier == "agent" {
			agentPanes = append(agentPanes, p.PaneID)
		}
	}
	silent := hookSilentPanes(last, agentPanes, now)
	for _, s := range silent {
		silentIDs = append(silentIDs, strings.SplitN(s, " ", 2)[0])
	}

	switch {
	case len(agentPanes) == 0:
		return dcheck{stInfo, label, i18n.Tr("no agents", "没有 agent"), note}
	case len(silent) == 0:
		return dcheck{stOK, label, fmt.Sprintf(i18n.Tr("%d agents talking", "%d 个 agent 在说话"), len(agentPanes)), note}
	default:
		// A pane in copy-mode is silent for a reason that has nothing to do with hooks,
		// and "restart the agent" would spend a live session on a wrong diagnosis. Say
		// which ones those are instead.
		return dcheck{stRec, label, strings.Join(silent, " · "), hookSilenceNote(panesInMode(silentIDs))}
	}
}

// hookSilentPanes is the judgment, pure: an agent pane counts as silent when its newest
// hook event opened a turn (state `working`) and nothing has followed for longer than
// the grace. A pane with no event at all, or whose last word was a start, a stop or a
// wait, is not silent — it is idle, or waiting on a person, and the hook is not being
// asked to say anything. Each silent pane is rendered "%N (age)".
func hookSilentPanes(last map[string]events.Record, agentPanes []string, now int64) []string {
	var out []string
	for _, id := range agentPanes {
		r, ok := last[id]
		if !ok || r.State != "working" {
			continue
		}
		if now-r.Ts <= hookSilenceGrace {
			continue // a turn that is simply still running
		}
		out = append(out, fmt.Sprintf("%s (%s)", id, humanize.AgeShort(now-r.Ts)))
	}
	return out
}

// hookSilenceNote explains a set of silent panes. A pane in copy-mode is silent for a
// reason that has nothing to do with hooks, and "restart the agent" would spend a live
// session on a wrong diagnosis — so those are named, and the hook advice is kept for the
// rest. Pure, so the wording is testable without a tmux server.
func hookSilenceNote(scrolled []string) string {
	if len(scrolled) > 0 {
		return i18n.Tr("scrolled into copy-mode ("+strings.Join(scrolled, " · ")+"): nothing gtmux types reaches an agent there; press q in that pane. Any others: hooks installed but not firing, so restart that agent",
			"已滚进 copy-mode（"+strings.Join(scrolled, " · ")+"）：在那里 gtmux 打进去的东西一个字都到不了；在该 pane 里按 q 退出。其余的才是 hook 装着没触发，需要重启该 agent")
	}
	return i18n.Tr("these panes are busy but their agent has sent nothing: its hooks are installed and not firing; restart the agent (Codex asks you to trust them again after a hooks change)",
		"这些 pane 在动，agent 却什么都没发：hook 装着但没触发；重启该 agent（Codex 在 hook 配置变更后会重新要求你信任）")
}

// panesInMode returns the subset scrolled into tmux copy/view-mode, where injected keys
// are eaten as navigation commands and never reach the agent.
func panesInMode(ids []string) []string {
	var out []string
	for _, id := range ids {
		if tmux.InMode(id) {
			out = append(out, id)
		}
	}
	return out
}

// unreachableHQ says, in the reader's words, why gtmux cannot currently type into the
// supervisor's pane — or "" when it can (or when there is no HQ to ask about).
//
// The single decision is dispatch.Reach; this only renders it. Three surfaces reported
// the consequence of a held wake channel on 2026-09-02 and none named the cause, because
// the guard that knew it returned a bare no.
func unreachableHQ() string {
	pane := hqpane.Find()
	if pane == "" {
		return ""
	}
	why, ok := dispatch.Reach(dispatchbridge.DispatchIO(pane))
	return reachSentence(pane, why, ok)
}

// reachSentence renders a reach verdict for the reader. Split from the tmux read so the
// wording — the part that decides whether the user knows what to DO — is testable.
func reachSentence(pane string, why dispatch.ReachReason, ok bool) string {
	if ok {
		return ""
	}
	switch why {
	case dispatch.ReachCopyMode:
		return i18n.Tr("the HQ pane "+pane+" is scrolled into copy-mode, so every knock is held there and none arrives; press q in that pane",
			"HQ 窗格 "+pane+" 滚进了 copy-mode，敲门会被一直扣住、一条都到不了；在该 pane 里按 q 退出")
	case dispatch.ReachDraft:
		return i18n.Tr("the HQ pane "+pane+" has unsent text in its input box, so knocks wait instead of appending to it",
			"HQ 窗格 "+pane+" 的输入框里有未提交的内容，敲门会等着，不会拼在它后面")
	case dispatch.ReachWaiting:
		return i18n.Tr("the HQ pane "+pane+" is waiting on an on-screen prompt or choice menu, so knocks wait until it is answered",
			"HQ 窗格 "+pane+" 正在等待屏幕上的选项或提示回应，处理后敲门会自动恢复")
	case dispatch.ReachFeedbackSurvey:
		return i18n.Tr("the HQ pane "+pane+" has an optional CLI feedback survey blocking its composer; gtmux auto-dismisses it when safe, or press 0 (Skip) there",
			"HQ 窗格 "+pane+" 的输入框被可选的 CLI 体验评分条占住了；安全时 gtmux 会自动跳过，也可在该窗格按 0（Skip）关闭")
	default:
		return i18n.Tr("gtmux cannot read an input box in the HQ pane "+pane+", and it will not type on a guess",
			"gtmux 在 HQ 窗格 "+pane+" 里读不出输入框，它不会靠猜往里打字")
	}
}

// knowledgeSyncRow: is what this machine learned reaching every agent on it? Each
// supported agent's global instruction file carries a gtmux block with the machine
// index; a missing or stale block means an agent works without what the others know.
func knowledgeSyncRow() dcheck {
	label := i18n.Tr("knowledge sync", "知识分发")
	if _, err := os.Stat(knowledge.Dir()); err != nil {
		return dcheck{stOK, label, i18n.Tr("no HQ home", "没有 HQ 家目录"),
			i18n.Tr("nothing to distribute yet", "还没有可分发的知识")}
	}
	sts, err := knowledge.CarrierStatuses()
	if err != nil || len(sts) == 0 {
		return dcheck{stOK, label, i18n.Tr("no carriers", "没有载体"), ""}
	}
	var behind, edited []string
	for _, s := range sts {
		switch s.State {
		case knowledge.SyncInSync:
		case knowledge.SyncHandEdited:
			edited = append(edited, s.Agent)
		default:
			behind = append(behind, s.Agent+" ("+string(s.State)+")")
		}
	}
	switch {
	case len(behind) == 0 && len(edited) == 0:
		return dcheck{stOK, label, fmt.Sprintf(i18n.Tr("%d agents in sync", "%d 个 agent 已同步"), len(sts)),
			i18n.Tr("every agent's instruction file carries this machine's knowledge index", "每个 agent 的指令文件都带着本机知识索引")}
	case len(behind) > 0:
		return dcheck{stRec, label, strings.Join(behind, ", "),
			i18n.Tr("`gtmux knowledge sync` (or `gtmux doctor --fix`) refreshes the block; agents load it on their next session",
				"`gtmux knowledge sync`（或 `gtmux doctor --fix`）刷新那一块；agent 下次开会话生效")}
	default:
		return dcheck{stRec, label, i18n.Tr("hand-edited: ", "被手改过：") + strings.Join(edited, ", "),
			i18n.Tr("gtmux's block was edited by hand; review it, then run `gtmux knowledge sync --force`",
				"gtmux 的那一块被手改过，看一眼，再 `gtmux knowledge sync --force`")}
	}
}
