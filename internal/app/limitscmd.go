// `gtmux limits` — real subscription-window remaining (5h session + weekly),
// via the cached `claude -p /usage` scrape (see openspec limits-watch). Also
// folded into `gtmux usage` / GET /api/usage as the `limits` block.
package app

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/chenchaoyi/gtmux/internal/humanize"
	"github.com/chenchaoyi/gtmux/internal/i18n"
	"github.com/chenchaoyi/gtmux/internal/limits"
	"github.com/chenchaoyi/gtmux/internal/radar"
)

// limitsReport is the CLI/API shape (thin wrapper over limits.Report).
func currentLimits(force bool) limits.Report {
	r, _ := limits.Get(limits.LoadConfig(), force, time.Now())
	return r
}

// cmdLimits implements `gtmux limits [--json] [--refresh] [--agent <keys>]`.
func cmdLimits(args []string) int {
	jsonOut, force := false, false
	var rawAgents []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--json":
			jsonOut = true
		case a == "--refresh":
			force = true
		case a == "--agent" || a == "--agents":
			if i+1 >= len(args) || strings.TrimSpace(args[i+1]) == "" {
				i18n.Sae("gtmux limits: --agent requires one or more agent keys", "gtmux limits: --agent 需要指定至少一个 agent")
				return 2
			}
			i++
			rawAgents = append(rawAgents, args[i])
		case strings.HasPrefix(a, "--agent=") || strings.HasPrefix(a, "--agents="):
			val := a[strings.IndexByte(a, '=')+1:]
			if strings.TrimSpace(val) == "" {
				i18n.Sae("gtmux limits: --agent requires one or more agent keys", "gtmux limits: --agent 需要指定至少一个 agent")
				return 2
			}
			rawAgents = append(rawAgents, val)
		case a == "-h" || a == "--help":
			commandHelp("limits")
			return 0
		default:
			i18n.Sae("gtmux limits: unknown option '"+a+"'", "gtmux limits: 未知选项 '"+a+"'")
			return 2
		}
	}
	var filterKeys []string
	if len(rawAgents) > 0 {
		valid, unknown := radar.NormalizeUsageAgentKeys(rawAgents)
		if len(unknown) > 0 {
			i18n.Sae("gtmux limits: unknown agent '"+unknown[0]+"'", "gtmux limits: 未知 agent '"+unknown[0]+"'")
			return 2
		}
		if len(valid) == 0 {
			i18n.Sae("gtmux limits: --agent requires one or more agent keys", "gtmux limits: --agent 需要指定至少一个 agent")
			return 2
		}
		filterKeys = valid
	}
	now := time.Now()
	r := currentLimits(force)
	if len(filterKeys) > 0 {
		r = radar.FilterUsageReport(radar.UsageReport{Limits: r}, filterKeys, now).Limits
	}
	if jsonOut {
		b, _ := json.MarshalIndent(r, "", "  ")
		fmt.Println(string(b))
		return 0
	}
	if len(r.Windows) == 0 && len(r.Unknown) == 0 && len(r.Balances) == 0 {
		i18n.Say("No subscription-window or balance data yet.",
			"当前暂无可用的订阅窗口或账户余额数据。")
		return 0
	}
	if len(r.Windows) > 0 || len(r.Unknown) > 0 {
		fmt.Println(i18n.Dim + i18n.Tr("% used, and when the window comes back", "已用多少，以及窗口什么时候回来") + i18n.Reset)
		for _, w := range r.Windows {
			fmt.Println("  " + planRow(w, now))
		}
		for _, u := range r.Unknown {
			fmt.Println(unknownLine(u))
		}
	}
	if len(r.Balances) > 0 {
		if len(r.Windows) > 0 || len(r.Unknown) > 0 {
			fmt.Println()
		}
		fmt.Println(i18n.Bold + i18n.Tr("BALANCES", "余额") + i18n.Reset)
		for _, b := range r.Balances {
			for _, w := range b.Wallets {
				kind := i18n.Tr("recharge", "充值")
				if w.Kind == "bonus" {
					kind = i18n.Tr("bonus", "赠送")
				}
				fmt.Printf("  %-14s %s %s (%s)\n", b.AgentName, w.Currency, w.Amount, kind)
			}
		}
	}
	if line := capLine(r, now); line != "" {
		fmt.Println()
		fmt.Println("  " + line)
	}
	if footer := formatLimitsFooter(r, now); footer != "" {
		fmt.Println(footer)
	}
	return 0
}

// limitsFooterReadAt picks the newest fresh source observation time so live
// Codex/Agy/balance readings are not labeled with an older cached Claude scrape
// timestamp. When all sources are stale or lack per-window timestamps, it falls
// back to the newest observed timestamp, then r.At.
func limitsFooterReadAt(r limits.Report) int64 {
	var freshMax, anyMax int64
	for _, w := range r.Windows {
		if w.ObservedAt <= 0 {
			continue
		}
		if w.ObservedAt > anyMax {
			anyMax = w.ObservedAt
		}
		if !w.Stale && w.ObservedAt > freshMax {
			freshMax = w.ObservedAt
		}
	}
	for _, b := range r.Balances {
		if b.ObservedAt <= 0 {
			continue
		}
		if b.ObservedAt > anyMax {
			anyMax = b.ObservedAt
		}
		if b.ObservedAt > freshMax {
			freshMax = b.ObservedAt
		}
	}
	if freshMax > 0 {
		return freshMax
	}
	if anyMax > 0 {
		return anyMax
	}
	return r.At
}

func formatLimitsFooter(r limits.Report, now time.Time) string {
	readAt := limitsFooterReadAt(r)
	if readAt <= 0 {
		return ""
	}
	delta := now.Sub(time.Unix(readAt, 0))
	if delta < time.Minute {
		return i18n.Tr(i18n.Dim+"read just now"+i18n.Reset, i18n.Dim+"刚刚读取"+i18n.Reset)
	}
	age := humanize.AgeShort(int64(delta.Seconds()))
	return i18n.Tr(
		fmt.Sprintf("%sread %s ago%s", i18n.Dim, age, i18n.Reset),
		fmt.Sprintf("%s%s 前读取%s", i18n.Dim, age, i18n.Reset),
	)
}

// unknownLine says why an agent's plan is missing, and what brings it back.
//
// The reason arrives as a key ("rolled-over") and is turned into a sentence here, so the
// wording lives in one place per language rather than inside the package that detected
// it. An unrecognised key still prints the agent — a surface that says nothing is the
// failure being fixed, so it must not be the fallback.
func unknownLine(u limits.UnknownPlan) string {
	switch u.Reason {
	case "rolled-over":
		return i18n.Tr(
			"○ "+u.Agent+"  the window it last reported has ended. "+u.Agent+" writes its plan into its own log, so one turn brings the figure back",
			"○ "+u.Agent+"  上次报告的窗口已经过去，"+u.Agent+" 把额度写在自己的日志里，跑一轮就能重新读到")
	}
	return i18n.Tr("○ "+u.Agent+"  plan not readable right now", "○ "+u.Agent+"  当前读不到额度")
}

// capLine is the sentence under the windows. A window at its cap is the only thing worth
// a sentence, and the sentence a reader needs is not the percentage again: it is when
// that window comes back, and whether anything still works meanwhile.
func capLine(r limits.Report, now time.Time) string {
	var full, widest limits.Window
	for _, w := range r.Windows {
		if w.Stale {
			continue
		}
		if w.Tier == limits.TierFull && full.Label == "" {
			full = w
		}
		// The window that still has room, to say what keeps working: the all-models
		// week outranks a session window, which is short and comes back on its own.
		if w.Tier == "" && w.Kind == limits.KindWeekAll {
			widest = w
		}
	}
	if full.Label == "" {
		if r.Warn != "" {
			return i18n.Amber + fmt.Sprintf(i18n.Tr("%s is close to its cap.", "%s 快到上限了。"), r.Warn) + i18n.Reset
		}
		return ""
	}
	back := ""
	if full.ResetAt != "" {
		back = fmt.Sprintf(i18n.Tr(" until %s", "，%s 才回来"), full.ResetAt)
	} else if full.ResetUnix > now.Unix() {
		back = fmt.Sprintf(i18n.Tr(" for another %s", "，还要 %s"), humanize.AgeShort(full.ResetUnix-now.Unix()))
	}
	line := i18n.Amber + fmt.Sprintf(i18n.Tr("%s is spent%s.", "%s 用完了%s。"), limits.Name(full), back) + i18n.Reset
	if widest.Label != "" {
		line += i18n.Dim + fmt.Sprintf(i18n.Tr(" %s keeps answering; that window is at %d%%.", " %s 照常还能用，那个窗口用了 %d%%。"),
			agentDisplay(widest), widest.PctUsed) + i18n.Reset
	}
	return line
}

// agentDisplay is the agent's own name when the plan carried one, else its key.
func agentDisplay(w limits.Window) string {
	if w.AgentName != "" {
		return w.AgentName
	}
	return w.Agent
}
