package app

import (
	"encoding/json"
	"os"
	"slices"
	"strings"

	"github.com/chenchaoyi/gtmux/internal/hostplatform"
	"github.com/chenchaoyi/gtmux/internal/i18n"
	"github.com/chenchaoyi/gtmux/internal/state"
)

// Configuration can outlive a CLI. Never run a provider's version probe or
// select its settings just because that executable happens to be on PATH.
func registeredHookAgents() []string {
	keys := []string{}
	for _, key := range installableHookAgentKeys() {
		inst := agentInstallers[key]
		var present bool
		switch key {
		case "claude":
			present = len(gtmuxHookEventsIn(claudeSettingsPath())) > 0
		case "kimi":
			data, _ := os.ReadFile(kimiConfigPath())
			_, present, _ = stripKimiBlock(string(data))
		case "kiro":
			legacy := kiroInstaller(false)
			profile, _ := loadJSONObject(legacy.configPath())
			present = hasKiroActions(profile) || agentHooksInstalled(legacy) || agentHooksInstalled(kiroInstaller(true))
		case "codex":
			rc, _ := shellRCPath()
			data, _ := os.ReadFile(rc)
			present = strings.Contains(string(data), codexTerminalBegin) || agentHooksInstalled(inst)
		default:
			present = agentHooksInstalled(inst)
		}
		if present {
			keys = append(keys, key)
		}
	}
	return keys
}

type componentInventory struct {
	Hooks     []string    `json:"registered_hooks"`
	UserApp   bool        `json:"user_app"`
	LoginItem bool        `json:"login_item_file"`
	SystemApp bool        `json:"system_app"`
	Skill     skillResult `json:"skill"`
	Services  bool        `json:"service_files"`
	Retain    []string    `json:"retained_by_uninstall_all"`
}

func inspectComponents() componentInventory {
	skill, err := manageSkill(state.Home(), "status", true)
	if err != nil && skill.State != "conflict" {
		skill.State = "unknown"
	}
	r := componentInventory{Hooks: registeredHookAgents(), Skill: skill, Retain: []string{"cli", "services", "system_app", "skill", "records", "pairings"}}
	if hostplatform.Current().MenuBar {
		r.UserApp = fileExists(gtmuxAppPath())
		r.SystemApp = fileExists("/Applications/Gtmux.app")
		r.LoginItem = fileExists(launchAgentPath())
	}
	r.Services = fileExists(serveAgentPath()) || fileExists(tunnelAgentPath()) || fileExists(selfTunnelAgentPath()) || fileExists(legacySelfTunnelAgentPath())
	return r
}

func componentCommand(sub string, args []string) (int, bool) {
	target, flags, help := splitTarget(args)
	if help {
		return 0, false
	}
	if target == "skill" && slices.Contains(flags, "--dry-run") {
		return cmdSkill(sub, flags), true
	}
	preview := sub == "uninstall" && (target == "" || target == "all") && slices.Contains(flags, "--dry-run")
	if !preview && !(sub == "install" && target == "status") {
		return 0, false
	}
	for _, a := range flags {
		if a != "--json" && !(preview && a == "--dry-run") {
			i18n.Sae("Use install status or uninstall --dry-run with optional --json.", "请使用 install status 或 uninstall --dry-run，可附加 --json。")
			return 2, true
		}
	}
	r := inspectComponents()
	if slices.Contains(flags, "--json") {
		_ = json.NewEncoder(os.Stdout).Encode(r)
		return 0, true
	}
	if preview {
		i18n.Say("Preview of uninstall all. No changes made.", "预览卸载范围，尚未更改任何文件。")
	}
	en, zh := strings.Join(r.Hooks, ", "), strings.Join(r.Hooks, "、")
	if len(r.Hooks) == 0 {
		en, zh = "none detected", "未检测到"
	}
	i18n.Say("Registered hooks · "+en, "已登记的 hook · "+zh)
	if r.UserApp || r.LoginItem {
		i18n.Say("User app or login item · gtmux uninstall app", "用户目录应用或登录项 · gtmux uninstall app")
	}
	if r.SystemApp {
		i18n.Say("System app · remove through its installer", "系统目录应用 · 请通过原安装渠道卸载")
	}
	if r.Services {
		i18n.Say("Remote service files · gtmux serve --unservice", "远程服务配置 · gtmux serve --unservice")
	}
	label := map[string]string{"installed": "已安装", "absent": "未安装", "unmanaged": "未安装，已保留现有目录", "outdated": "旧版本", "conflict": "有冲突，保留原文件", "unknown": "无法读取"}[r.Skill.State]
	i18n.Say("Skill · "+r.Skill.State+" · gtmux uninstall skill", "技能 · "+label+" · gtmux uninstall skill")
	i18n.Say("uninstall all targets hooks, the user app and login item. It keeps the CLI, services, system app, skill, records and pairings.", "uninstall all 仅卸载已登记的 hook、用户目录应用及登录项。保留 CLI、远程服务、系统目录应用、技能、记录和配对。")
	return 0, true
}
