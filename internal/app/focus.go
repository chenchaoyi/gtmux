package app

import (
	"regexp"
	"strings"

	"github.com/chenchaoyi/gtmux/internal/diag"
	"github.com/chenchaoyi/gtmux/internal/ghostty"
	"github.com/chenchaoyi/gtmux/internal/hostplatform"
	"github.com/chenchaoyi/gtmux/internal/i18n"
	"github.com/chenchaoyi/gtmux/internal/panefocus"
	"github.com/chenchaoyi/gtmux/internal/radar"
	"github.com/chenchaoyi/gtmux/internal/state"
	"github.com/chenchaoyi/gtmux/internal/terminal"
	"github.com/chenchaoyi/gtmux/internal/tmux"
)

var paneIDRe = regexp.MustCompile(`^%[0-9]+(?:$|\.)`)

// cmdFocus implements `gtmux focus <session|pane-id>`.
// A tmux pane id (%N) first selects that window+pane inside its session (so the
// session displays that exact pane), then its Ghostty tab is brought forward.
func cmdFocus(args []string) int {
	rc, attrs := focus(args)
	if target := focusTarget(args); target != "" {
		diag.DidRC("act.focus", target, rc, "brought a pane to the front", attrs...)
	}
	return rc
}

// focusTarget is what a focus call names: the pane or session, "--last", or the terminal
// app of a native jump. Help names nothing.
func focusTarget(args []string) string {
	for i, a := range args {
		switch a {
		case "-h", "--help":
			return ""
		case "--terminal":
			if i+1 < len(args) {
				return args[i+1]
			}
		case "--tab":
		default:
			if i == 0 || (args[i-1] != "--terminal" && args[i-1] != "--tab") {
				return a
			}
		}
	}
	return ""
}

func focus(args []string) (int, []any) {
	for _, a := range args {
		if a == "-h" || a == "--help" {
			commandHelp("focus")
			return 0, nil
		}
	}
	// Native-agent jump (DESIGN §7): gtmux focus --terminal <app> --tab <title>.
	var termApp, tabTitle string
	var rest []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--terminal":
			if i+1 >= len(args) || strings.TrimSpace(args[i+1]) == "" {
				i18n.Sae("gtmux focus: --terminal requires an app name", "gtmux focus: --terminal 需要指定终端应用名")
				return 2, nil
			}
			termApp = args[i+1]
			i++
		case strings.HasPrefix(a, "--terminal="):
			termApp = strings.TrimPrefix(a, "--terminal=")
			if strings.TrimSpace(termApp) == "" {
				i18n.Sae("gtmux focus: --terminal requires an app name", "gtmux focus: --terminal 需要指定终端应用名")
				return 2, nil
			}
		case a == "--tab":
			if i+1 >= len(args) || strings.TrimSpace(args[i+1]) == "" {
				i18n.Sae("gtmux focus: --tab requires a tab title", "gtmux focus: --tab 需要指定标签页标题")
				return 2, nil
			}
			tabTitle = args[i+1]
			i++
		case strings.HasPrefix(a, "--tab="):
			tabTitle = strings.TrimPrefix(a, "--tab=")
			if strings.TrimSpace(tabTitle) == "" {
				i18n.Sae("gtmux focus: --tab requires a tab title", "gtmux focus: --tab 需要指定标签页标题")
				return 2, nil
			}
		case a == "--last" || a == "-l":
			rest = append(rest, a)
		case strings.HasPrefix(a, "-"):
			i18n.Sae("gtmux focus: unknown option '"+a+"'", "gtmux focus: 未知选项 '"+a+"'")
			return 2, nil
		default:
			rest = append(rest, a)
		}
	}
	if (termApp != "") != (tabTitle != "") {
		i18n.Sae("gtmux focus: --terminal and --tab must be used together", "gtmux focus: --terminal 与 --tab 需同时指定")
		return 2, nil
	}
	if termApp != "" && tabTitle != "" {
		if len(rest) > 0 {
			i18n.Sae("gtmux focus: unexpected extra argument '"+rest[0]+"'", "gtmux focus: 多余的参数 '"+rest[0]+"'")
			return 2, nil
		}
		if !hostplatform.Current().DesktopFocus {
			i18n.Sae("Desktop tab focus is unavailable on this host.", "此主机不支持桌面标签页跳转。")
			return 2, nil
		}
		res, err := ghostty.FocusTerminalTab(termApp, tabTitle)
		attrs := []any{"driver", termApp, "stage", "native-tab", "result", res}
		switch {
		case res == "ok" || (err == nil && res == ""):
			return 0, attrs
		case res == "notfound":
			i18n.Sae("No tab titled '"+tabTitle+"' in "+termApp, "在 "+termApp+" 里没有标题为 '"+tabTitle+"' 的 tab")
			return 1, attrs
		default:
			i18n.Sae("AppleScript failed (needs Automation permission)", "AppleScript 执行失败（需要自动化权限）")
			if err != nil {
				attrs = append(attrs, "error", err.Error())
			}
			return 1, attrs
		}
	}
	args = rest
	if len(args) > 1 {
		i18n.Sae("gtmux focus: unexpected extra argument '"+args[1]+"'", "gtmux focus: 多余的参数 '"+args[1]+"'")
		return 2, nil
	}

	target := ""
	if len(args) > 0 {
		target = args[0]
	}
	switch target {
	case "-h", "--help":
		commandHelp("focus")
		return 0, nil
	case "":
		i18n.Sae("usage: gtmux focus <session|pane-id|--last>   (jump to that tab / exact pane)",
			"用法：gtmux focus <session|pane-id|--last>   （跳到那个 tab / 确切 pane）")
		return 2, nil
	case "--last", "-l":
		// Jump to the pane recorded in last-finished (the notification click target).
		last := state.ReadLastFinished()
		if last == "" {
			i18n.Sae("No recently-finished pane recorded yet", "还没有记录最近完成的 pane")
			return 1, []any{"stage", "last-finished"}
		}
		target = last
	}

	if !hostplatform.Current().DesktopFocus {
		rc, attrs := headlessFocus(target)
		if rc == 0 {
			focusedPane := strings.SplitN(target, ".", 2)[0]
			if state.IsPaneID(focusedPane) {
				_, _ = radar.AutoClearReviewFlag(focusedPane)
			}
		}
		return rc, attrs
	}
	if paneIDRe.MatchString(target) {
		if tmux.Bin == "" || tmux.Display(target, "#{pane_id}") == "" {
			i18n.Sae("Pane "+target+" no longer exists", "pane "+target+" 已不存在")
			return 1, []any{"stage", "pane-missing"}
		}
		// Focus is based on this exact live pane. A full agent scan here used
		// seconds only to print an optional warning before any visible jump.
		focusedPane := strings.SplitN(target, ".", 2)[0]
		sess := tmux.Display(target, "#{session_name}")
		win := tmux.Display(target, "#{window_id}")
		if win != "" {
			tmux.OK("select-window", "-t", win)
		}
		tmux.OK("select-pane", "-t", target)
		if state.IsPaneID(focusedPane) {
			_, _ = radar.AutoClearReviewFlag(focusedPane)
		}
		target = sess // fall through to focus this session's Ghostty tab
	}
	if target == "" {
		i18n.Sae("could not resolve a session", "无法解析 session")
		return 1, []any{"stage", "session-resolve"}
	}
	if tmux.Bin == "" || !tmux.OK("has-session", "-t", "="+target) {
		i18n.Sae("Session '"+target+"' no longer exists", "session '"+target+"' 已不存在")
		return 1, []any{"stage", "session-missing", "session", target}
	}

	// Resolve the terminal hosting THIS session, so focus lands on the right app
	// when sessions span multiple terminals (Ghostty + iTerm2). Active() would pick
	// whichever terminal hosts the first tmux client — wrong for a session elsewhere.
	term := terminal.ForSession(target)
	tn := term.Name()
	attrs := []any{"driver", tn, "session", target}
	// Nothing attached means there is no tab to focus — so OPEN one, rather than telling
	// the user to go run another command. This is the same call `gtmux new` and `restore`
	// make. (panefocus does this for the TUI/serve jump; the CLI has its own path and was
	// fixed second, after `gtmux focus %30` on a real detached session still printed the
	// old advice — the change had landed in one of the two places that jump.)
	if !panefocus.Attached(target) {
		if _, err := panefocus.BringForward(target); err != nil {
			i18n.Sae("could not open a "+tn+" tab for '"+target+"': "+err.Error(),
				"无法为 '"+target+"' 打开 "+tn+" 标签页："+err.Error())
			return 1, append(attrs, "stage", "open-tab", "error", err.Error())
		}
		i18n.Say("Nothing was showing '"+target+"', so gtmux opened a "+tn+" tab for it.",
			"之前没有窗口在显示 '"+target+"'，已为它打开一个 "+tn+" 标签页。")
		return 0, append(attrs, "stage", "open-tab")
	}
	res, err := term.FocusTab(target)
	attrs = append(attrs, "stage", "focus-tab", "result", res)
	switch {
	case res == "ok":
		return 0, attrs
	case err != nil || res == "":
		i18n.Sae("AppleScript failed. Needs "+tn+" and Automation permission",
			"AppleScript 执行失败：需要 "+tn+" 及自动化权限。")
		i18n.Sae("(System Settings → Privacy & Security → Automation → allow controlling "+tn+").",
			"（系统设置 → 隐私与安全性 → 自动化 → 允许控制 "+tn+"）。")
		if err != nil {
			attrs = append(attrs, "error", err.Error())
		}
		return 1, attrs
	default:
		i18n.Sae("No "+tn+" tab is showing session '"+target+"' (it may be detached).",
			"没有显示 session '"+target+"' 的 "+tn+" tab（可能尚未接回）。")
		i18n.Sae("Restore it with:  gtmux restore "+target, "接回它：  gtmux restore "+target)
		return 1, attrs
	}
}
