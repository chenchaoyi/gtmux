package app

import (
	"strings"

	"github.com/chenchaoyi/gtmux/internal/diag"
	"github.com/chenchaoyi/gtmux/internal/hostplatform"
	"github.com/chenchaoyi/gtmux/internal/i18n"
	"github.com/chenchaoyi/gtmux/internal/radar"
	"github.com/chenchaoyi/gtmux/internal/terminal"
	"github.com/chenchaoyi/gtmux/internal/tmux"
)

// cmdNew implements `gtmux new [name]`: create a detached tmux session (tmux
// auto-names it when no name is given) and open a configured terminal tab attached to it.
// Usable from the CLI and as the menu-bar app's "New session" action.
func cmdNew(args []string) int {
	name := ""
	for _, a := range args {
		switch {
		case a == "-h" || a == "--help":
			commandHelp("new")
			return 0
		case strings.HasPrefix(a, "-"):
			i18n.Sae("gtmux new: unknown option '"+a+"'", "gtmux new: 未知选项 '"+a+"'")
			return 2
		case name != "":
			i18n.Sae("gtmux new: unexpected extra argument '"+a+"'", "gtmux new: 多余的参数 '"+a+"'")
			return 2
		default:
			name = a
		}
	}
	if tmux.Bin == "" {
		i18n.Sae("tmux not installed (brew install tmux)", "未安装 tmux（brew install tmux）")
		return 1
	}
	radar.PreflightResource() // warn (not block) if a machine resource is at its red line

	result, err := createDetachedSession(name, "", sessionStartDir())
	if err != nil {
		diag.Did("act.new", name, diag.Failed, "a new tmux session was not created", "error", err)
		i18n.Sae("failed to create session", "创建 session 失败")
		return 1
	}
	created := result.Session
	diag.Did("act.new", created, diag.OK, "created a tmux session")
	i18n.Say("Created session '"+created+"'", "已创建 session '"+created+"'")

	if !hostplatform.Current().DesktopFocus {
		i18n.Say("attach with:  tmux attach -t "+created, "接回：  tmux attach -t "+created)
		return 0
	}
	term := terminal.Active()
	if _, err := term.SpawnTabs([]string{created}, false); err != nil {
		i18n.Sae("could not open a "+term.Name()+" tab; attach with:  tmux attach -t "+created,
			"无法打开 "+term.Name()+" tab，请手动接回：  tmux attach -t "+created)
		return 1
	}
	return 0
}
