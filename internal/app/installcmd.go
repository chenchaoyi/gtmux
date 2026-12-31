// `gtmux install [hooks|app|all|skill]` and `gtmux uninstall [hooks|app|all|skill]` — a
// symmetric pair, replacing the hyphenated `install-hooks` / `uninstall-hooks` /
// `uninstall-app` (which still work, unannounced, so nobody's muscle memory breaks).
//
// With no target either one ASKS rather than guessing. That matters most for
// uninstall, where the two targets have very different consequences — removing the
// hooks stops their direct state reports, removing the app kills desktop notifications — so choosing for the
// user would be exactly the wrong kind of helpful. install asks for symmetry: the
// same command shape should behave the same way.
package app

import (
	"bufio"
	"os"
	"strings"

	"github.com/chenchaoyi/gtmux/internal/diag"
	"github.com/chenchaoyi/gtmux/internal/hostplatform"
	"github.com/chenchaoyi/gtmux/internal/i18n"
)

// splitTarget pulls the target out of args and passes everything else through, so
// flags the underlying commands understand (--agent, --yes) still reach them.
func splitTarget(args []string) (target string, rest []string, help bool) {
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "-h" || a == "--help":
			return "", nil, true
		case a == "--agent":
			rest = append(rest, a)
			if i+1 < len(args) {
				i++
				rest = append(rest, args[i])
			}
		case strings.HasPrefix(a, "-"):
			rest = append(rest, a)
		case target == "":
			target = a
		default:
			rest = append(rest, a)
		}
	}
	return target, rest, false
}

func installCloudflared(rest []string) int {
	yes := false
	for _, arg := range rest {
		if arg != "-y" && arg != "--yes" {
			i18n.Sae("gtmux install cloudflared: unknown option '"+arg+"'",
				"gtmux install cloudflared: 未知选项 '"+arg+"'")
			return 2
		}
		yes = true
	}
	if requireCloudflared(yes) == "" {
		return 1
	}
	return checkRunningCloudflaredUpdate()
}

func cmdInstall(args []string) int {
	target, rest, help := splitTarget(args)
	if help {
		return installUsage()
	}
	if target == "" {
		for _, a := range rest {
			if a != "-y" && a != "--yes" && a != "--agent" && !strings.HasPrefix(a, "--agent=") && !isKnownHookAgentOrAuto(a) {
				if strings.HasPrefix(a, "-") {
					i18n.Sae("gtmux install: unknown option '"+a+"'", "gtmux install: 未知选项 '"+a+"'")
					return 2
				}
			}
		}
		if target = askTarget(true); target == "" {
			return 1
		}
	}
	switch target {
	case "skill":
		return cmdSkill("install", rest)
	case "cloudflared":
		return installCloudflared(rest)
	case "refresh-owned":
		if len(rest) != 2 || rest[0] != "--agent" || rest[1] != "dsh" {
			i18n.Sae("Use gtmux install refresh-owned --agent dsh", "请使用 gtmux install refresh-owned --agent dsh")
			return 2
		}
		return refreshOwnedDSHBridge()
	case "hooks":
		return cmdInstallHooks(rest)
	case "app":
		for _, a := range rest {
			if a != "-y" && a != "--yes" {
				i18n.Sae("gtmux install app: unknown option '"+a+"'",
					"gtmux install app: 未知选项 '"+a+"'")
				return 2
			}
		}
		return installAppAct()
	case "all":
		if rc := cmdInstallHooks(rest); rc != 0 {
			return rc
		}
		if rc := updateInstalledCloudflared(); rc != 0 {
			return rc
		}
		if !hostplatform.Current().MenuBar {
			return 0
		}
		return installAppAct()
	default:
		i18n.Sae("gtmux install: unknown target '"+target+"' (expected hooks, app, all, skill, status, or cloudflared)",
			"gtmux install: 未知安装目标 '"+target+"'（可选：hooks、app、all、skill、status、cloudflared）")
		installHelp(true)
		return 2
	}
}

func isKnownHookAgentOrAuto(s string) bool {
	if s == "auto" {
		return true
	}
	for _, k := range installableHookAgentKeys() {
		if s == k {
			return true
		}
	}
	return false
}

func cmdUninstall(args []string) int {
	target, rest, help := splitTarget(args)
	if help {
		return uninstallUsage()
	}
	if target == "" {
		for _, a := range rest {
			if a != "-y" && a != "--yes" && a != "--agent" && !strings.HasPrefix(a, "--agent=") && !isKnownHookAgentOrAuto(a) {
				if strings.HasPrefix(a, "-") {
					i18n.Sae("gtmux uninstall: unknown option '"+a+"'", "gtmux uninstall: 未知选项 '"+a+"'")
					return 2
				}
			}
		}
		if target = askTarget(false); target == "" {
			return 1
		}
	}
	switch target {
	case "skill":
		return cmdSkill("uninstall", rest)
	case "hooks":
		return cmdUninstallHooks(rest)
	case "app":
		return cmdUninstallApp(rest)
	case "all":
		hooks, app := allRemovalArgs(rest)
		if rc := cmdUninstallHooks(hooks); rc != 0 {
			return rc
		}
		if !hostplatform.Current().MenuBar {
			return 0
		}
		return cmdUninstallApp(app)
	default:
		i18n.Sae("gtmux uninstall: unsupported target '"+target+"' (supported: hooks, app, all, skill)",
			"gtmux uninstall: 不支持卸载目标 '"+target+"'（支持：hooks、app、all、skill）")
		uninstallHelp(true)
		return 2
	}
}

func installAppAct() int {
	return diag.DidRC("act.install.app", "Gtmux.app", installApp(), "installed the menu-bar app")
}

// installApp downloads and installs official release assets. The app is a SIGNED bundle, so
// unlike the hooks it cannot be assembled locally — this is the same path
// `doctor --fix` takes.
func installApp() int {
	if !hostplatform.Current().MenuBar {
		i18n.Sae("The menu-bar app requires macOS. Use gtmux serve and connect from the phone or browser.", "菜单栏 App 仅适用于 macOS。可运行 gtmux serve，从手机或浏览器连接。")
		return 2
	}

	if installedAppPath() != "" {
		i18n.Say("the menu-bar app is already installed; `gtmux app` launches it.",
			"菜单栏 app 已安装，用 `gtmux app` 启动它。")
		return 0
	}
	i18n.Say("Downloading the official release (it adds the signed menu-bar app).",
		"正在下载官方发布包（用于安装已签名的菜单栏 app）。")
	i18n.Say("  Why the app: desktop notifications come from it, and nothing else posts them.",
		"  为什么需要它：桌面通知由它负责发出，没有它就没有通知。")
	return runInstaller(false, fetchLatestTag())
}

// askTarget offers the choice. It states the CONSEQUENCE of each option rather than
// just its name — "hooks" means nothing to someone who has not read the docs, while
// "the radar stops seeing who's waiting" is the thing they actually care about.
func askTarget(install bool) string {
	if !isTTY() {
		verb := "uninstall"
		if install {
			verb = "install"
		}
		i18n.Sae("gtmux "+verb+": say what to work on: hooks | app | all",
			"gtmux "+verb+"：请指定对象，hooks | app | all")
		return ""
	}
	if install {
		i18n.Say("What should gtmux install?", "要安装什么？")
		i18n.Say("  1  hooks   the agent hooks, how the radar sees who's waiting",
			"  1  hooks   agent 钩子，雷达靠它知道谁在等你")
		i18n.Say("  2  app     the menu-bar app, which delivers desktop notifications",
			"  2  app     菜单栏 app，桌面通知由它发出")
	} else {
		i18n.Say("What should gtmux remove?", "要卸载什么？")
		i18n.Say("  1  hooks   the agent hooks; their direct state reports stop",
			"  1  hooks   agent 钩子，它们的直接状态上报将停止")
		i18n.Say("  2  app     the menu-bar app and its login item; no more desktop notifications",
			"  2  app     菜单栏 app 及登录项，桌面通知将停止")
	}
	i18n.Say("  3  all     hooks and app", "  3  all     hook 和应用")
	i18n.Say("  q  cancel", "  q  取消")
	os.Stdout.WriteString("> ")
	line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
	switch strings.ToLower(strings.TrimSpace(line)) {
	case "1", "hooks":
		return "hooks"
	case "2", "app":
		return "app"
	case "3", "all", "both":
		return "all"
	}
	i18n.Say("cancelled, nothing was changed.", "已取消，什么都没有改动。")
	return ""
}

func installHelp(toStderr bool) {
	out := i18n.Say
	if toStderr {
		out = i18n.Sae
	}
	out("usage: gtmux install [hooks|app|all|skill|status|cloudflared|refresh-owned]", "用法：gtmux install [hooks|app|all|skill|status|cloudflared|refresh-owned]")
	out("  skill [--dry-run] [--json]  install the gtmux skill", "  skill [--dry-run] [--json]  安装 gtmux 技能")
	out("  status [--json]  inspect hooks, app, services and skill", "  status [--json]  查看 hook、应用、服务和技能状态")
	out("  cloudflared [--yes]  install/update the Standard tunnel client through its original channel",
		"  cloudflared [--yes]  通过原渠道安装或更新 Standard 隧道客户端")
	out("  hooks  install the agent hooks (how the radar sees who's waiting)",
		"  hooks  安装 agent 钩子（雷达靠它知道谁在等你）")
	out("  app    install the menu-bar app (it delivers desktop notifications)",
		"  app    安装菜单栏 app（桌面通知由它发出）")
	out("  all    both", "  all    两者都装")
	out("  hooks takes --agent <key|auto> and --yes; defaults to Claude. With no target it asks.",
		"  hooks 支持 --agent <key|auto> 与 --yes，默认 Claude；不给安装对象时会询问。")
}

func installUsage() int {
	installHelp(false)
	return 0
}

func uninstallHelp(toStderr bool) {
	out := i18n.Say
	if toStderr {
		out = i18n.Sae
	}
	out("usage: gtmux uninstall [hooks|app|all|skill]", "用法：gtmux uninstall [hooks|app|all|skill]")
	out("  skill [--dry-run] [--json]  remove the unmodified skill", "  skill [--dry-run] [--json]  仅卸载未经修改的技能")
	out("  hooks  remove the agent hooks (their direct state reports stop)",
		"  hooks  卸载 agent 钩子（它们的直接状态上报将停止）")
	out("  app    remove the menu-bar app + login item (no more desktop notifications)",
		"  app    卸载菜单栏 app 及登录项（桌面通知将停止）")
	out("  all    registered hooks and user app; skill stays separate", "  all    卸载已登记的 hook 和用户目录应用，保留技能")
	out("  With no target it asks, because the two have very different consequences.",
		"  不给参数时会询问，两者的后果差别很大，不替你猜。")
}

func uninstallUsage() int {
	uninstallHelp(false)
	return 0
}

func allRemovalArgs(args []string) (hooks, app []string) {
	selected := false
	for _, a := range args {
		if a == "--agent" || strings.HasPrefix(a, "--agent=") {
			selected = true
		}
		if a == "-y" || a == "--yes" {
			app = append(app, a)
		}
	}
	if !selected {
		hooks = []string{"--agent", "auto"}
	}
	return append(hooks, args...), app
}
