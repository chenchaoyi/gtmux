package app

import (
	"fmt"
	"os"
	"strings"

	"github.com/chenchaoyi/gtmux/internal/i18n"
	"github.com/chenchaoyi/gtmux/internal/radar"
	"github.com/chenchaoyi/gtmux/internal/tmux"
)

// agentsSummary renders "N agents · [X waiting ·] Y working · Z idle".
func agentsSummary(panes []radar.Pane) string {
	managed := make([]radar.Pane, 0, len(panes))
	for _, p := range panes {
		if !p.StatusOnlyDesktop() {
			managed = append(managed, p)
		}
	}
	panes = managed
	s := i18n.Pl(len(panes), "agent")
	if len(panes) == 0 {
		return s
	}
	var nWork, nWait, nRun int
	for _, p := range panes {
		switch p.Status {
		case "working":
			nWork++
		case "waiting":
			nWait++
		case "idle":
		default:
			nRun++
		}
	}
	// A count of zero is a word that says nothing: "0 working · 0 idle" on a two-pane
	// fleet is most of the line spent on states nobody is in.
	parts := []string{}
	if nWait > 0 {
		parts = append(parts, fmt.Sprintf(i18n.Tr("%d waiting", "%d 等输入"), nWait))
	}
	if nWork > 0 {
		parts = append(parts, fmt.Sprintf(i18n.Tr("%d working", "%d 工作中"), nWork))
	}
	if nIdle := len(panes) - nWork - nWait - nRun; nIdle > 0 {
		parts = append(parts, fmt.Sprintf(i18n.Tr("%d idle", "%d 空闲"), nIdle))
	}
	// `running` used to be counted as idle, which made the summary disagree with the
	// board under it: "4 idle" over a list showing three. A pane with no agent turn to
	// speak of is its own thing, and the list has said so since it started grouping.
	if nRun > 0 {
		parts = append(parts, fmt.Sprintf(i18n.Tr("%d running", "%d 运行中"), nRun))
	}
	return s + " · " + strings.Join(parts, " · ")
}

// cmdAgents implements `gtmux agents [--watch] [--popup] [--json [--pane %N]]`.
func cmdAgents(args []string) int {
	watch, popup, asJSON := false, false, false
	pane := ""
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch a {
		case "-h", "--help":
			commandHelp("agents")
			return 0
		case "--watch", "-w":
			watch = true
		case "--popup":
			popup = true // close the TUI after a jump (used by the prefix+a popup)
		case "--json":
			asJSON = true
		case "--pane":
			i++
			if i >= len(args) {
				i18n.Sae("--pane requires a pane ID", "--pane 需要窗格 ID")
				return 1
			}
			pane = args[i]
			if len(pane) < 2 || pane[0] != '%' {
				i18n.Sae("invalid pane ID", "窗格 ID 无效")
				return 1
			}
			for _, c := range pane[1:] {
				if c < '0' || c > '9' {
					i18n.Sae("invalid pane ID", "窗格 ID 无效")
					return 1
				}
			}
		default:
			i18n.Sae("gtmux agents: unknown option '"+a+"'", "gtmux agents: 未知选项 '"+a+"'")
			return 2
		}
	}
	if pane != "" {
		if !asJSON || watch || popup {
			i18n.Sae("--pane requires --json without --watch or --popup", "--pane 须与 --json 同用，不可与 --watch 或 --popup 同用")
			return 1
		}
		b, err := radar.PaneAgentsJSONBytes(pane)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		fmt.Println(string(b))
		return 0
	}
	// The JSON is the agents contract, and it lists native sessions (agents outside tmux,
	// sensed by their hooks) with no tmux server too: the radar then scans no panes and
	// still adds them. Printing [] here first dropped them (%12, 2026-10-06).
	if asJSON {
		return agentsJSON()
	}
	if !tmux.ServerUp() {
		i18n.Say("No tmux server running", "没有运行中的 tmux server")
		return 1
	}
	if watch {
		return runWatch(popup)
	}

	panes := radar.GatherAgents()
	fmt.Print(agentsTable(panes))
	if len(panes) == 0 {
		i18n.Say("No coding-agent panes found.", "没有发现 coding-agent 的 pane。")
		return 0
	}
	return 0
}

// agentsTable renders the whole `gtmux agents` screen: the header, one line per pane and
// the jump hint. It is a function rather than a run of Printf calls so the sample block
// in the README can be CHECKED against the real output (TestREADMEAgentsSampleIsReal)
// instead of transcribed by hand — the transcription had drifted to an em dash the code
// never prints and a jump line it never writes.
func agentsTable(panes []radar.Pane) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%sgtmux %s%s · %s\n\n", i18n.Bold, i18n.Tr("agents", "agent"), i18n.Reset, agentsSummary(panes))
	if len(panes) == 0 {
		return b.String()
	}
	for _, p := range panes {
		glyph, color, label := statusStyle(p.Status)
		task := p.Task
		if task == "" {
			task = i18n.Dim + "—" + i18n.Reset
		}
		// errored idle: an amber ⚠ modifier (NOT red — red is waiting), and surface
		// the failure summary as the task so "ended on an error" is visible at a glance.
		// The U+FE0E is what makes the amber reach it: without a text-presentation
		// selector the terminal draws the colour-emoji triangle, which ignores SGR
		// entirely — the same trick the mobile renderer uses (HQDisc.tsx).
		if p.Errored {
			glyph, color, label = erroredGlyph, i18n.Amber, i18n.Tr("errored", "报错")
			if p.ErrorText != "" {
				task = i18n.Amber + p.ErrorText + i18n.Reset
			}
		}
		// background-running idle: keep the green ✓ idle glyph (it IS idle), but flag
		// with an amber ⧗ modifier (NOT red) that background work is still in flight.
		if p.Bg && !p.Errored {
			n := ""
			if p.BgCount > 1 {
				n = fmt.Sprintf("%d", p.BgCount)
			}
			mark := i18n.Amber + "⧗" + n + " " + i18n.Tr("background running", "后台运行中") + i18n.Reset
			if p.BgText != "" {
				task = mark + i18n.Dim + " · " + p.BgText + i18n.Reset
			} else {
				task = mark
			}
		}
		dot := ""
		if p.Activity {
			dot = i18n.Yellow + " •" + i18n.Reset
		}
		done := ""
		if p.Latest {
			done = i18n.Yellow + i18n.Tr("  latest", "  最近完成") + i18n.Reset
		}
		location := p.Loc
		if p.DesktopClient() == "unconfirmed" {
			location = i18n.Tr("external session", "外部会话")
		}
		if host := p.LaunchHostDisplay(); host != nil {
			location = host.Name
		}
		fmt.Fprintf(&b, "%s%s%s %s%s%s %s%s%s %s%s%s %s%s%s%s\n",
			color, glyph, i18n.Reset,
			color, i18n.PadRight(label, 8), i18n.Reset,
			i18n.Bold, i18n.PadRight(p.Agent, 12), i18n.Reset,
			i18n.Bold, i18n.PadRight(location, 22), i18n.Reset,
			task, dot, i18n.Dim+" "+p.PaneID+i18n.Reset, done)
	}
	examplePane := ""
	for _, p := range panes {
		if p.PaneID != "" {
			examplePane = p.PaneID
			break
		}
	}
	if examplePane != "" {
		fmt.Fprintf(&b, "\n%s%s%s\n", i18n.Dim,
			i18n.Tr("jump: gtmux focus <pane>   (e.g. gtmux focus "+examplePane+")",
				"跳转：gtmux focus <pane>   （例如 gtmux focus "+examplePane+"）"), i18n.Reset)
	}
	return b.String()
}

// agentsJSON prints the live agents as a JSON array (stable shape; no colors,
// no screen-scraping — for scripts and the menu-bar app).
func agentsJSON() int {
	b, err := radar.AgentsJSONBytes()
	if err != nil {
		i18n.Sae("json error: "+err.Error(), "json 错误："+err.Error())
		return 1
	}
	fmt.Println(string(b))
	return 0
}

// agentGlyph is the mark each status wears in the terminal, and it is a table rather
// than four literals because the live screen and the one-shot list both draw it.
//
// Text-presentation characters only. `⏸` and `✳` carry EMOJI presentation, so a terminal
// is free to render them from a colour emoji font that ignores the colour it was given —
// which would have left the red on the word "waiting" and not on the mark beside it, the
// one place the eye lands first. These four are also DESIGN §9's own shapes: the double
// bar, the spinner, the check, the dot.
// erroredGlyph is the amber modifier a failed turn wears, with the U+FE0E that asks
// for the monochrome text triangle. Bare U+26A0 comes out of a colour-emoji font on
// macOS, and a colour-emoji glyph ignores the amber it is supposed to be wearing —
// the same defect that took ⏸ and ✳ off the status glyphs.
const erroredGlyph = "\u26a0\ufe0e"

var agentGlyph = map[string]string{
	"waiting": "‖",
	"working": "⠿",
	"idle":    "✓",
	"running": "●",
}

func statusStyle(status string) (glyph, color, label string) {
	switch status {
	case "working":
		return agentGlyph[status], i18n.Cyan, i18n.Tr("working", "工作中")
	case "waiting":
		return agentGlyph[status], i18n.Red, i18n.Tr("waiting", "等输入")
	case "idle":
		return agentGlyph[status], i18n.Green, i18n.Tr("idle", "空闲")
	default:
		return agentGlyph["running"], i18n.Dim, i18n.Tr("running", "运行中")
	}
}
