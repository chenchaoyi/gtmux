package app

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/chenchaoyi/gtmux/internal/agentenv"
	"github.com/chenchaoyi/gtmux/internal/diag"
	"github.com/chenchaoyi/gtmux/internal/hq"
	"github.com/chenchaoyi/gtmux/internal/i18n"
	"github.com/chenchaoyi/gtmux/internal/state"
	"github.com/chenchaoyi/gtmux/internal/tabalert"
	"github.com/chenchaoyi/gtmux/internal/usercfg"
)

func configPath() string { return usercfg.Path() }

// cmdConfig implements `gtmux config agent-proxy [off|on|<url>]` — set or show how
// agent launches are proxied. The choice is EXPLICIT: gtmux never probes the network
// (TUN vs a double-VPN can't be told apart). The env var GTMUX_AGENT_PROXY overrides
// the config for a per-network switch.
func cmdConfig(args []string) int {
	for _, a := range args {
		if a == "-h" || a == "--help" {
			return configUsage()
		}
	}
	if len(args) == 0 {
		return configOverview()
	}
	switch args[0] {
	case "list", "show":
		return configOverview()
	case "snapshots":
		return configSnapshots(args[1:])
	case "agent-proxy":
		return configAgentProxy(args[1:])
	case "tab-alert":
		return configTabAlert(args[1:])
	case "lang":
		return configLang(args[1:])
	case "debug":
		return configDebugKey(args[1:])
	default:
		i18n.Sae("gtmux config: unknown key '"+args[0]+"'", "gtmux config: 未知配置项 '"+args[0]+"'")
		configHelp(true)
		return 2
	}
}

func configOverview() int {
	holder := struct {
		Policy hq.SnapshotPolicy `json:"hqSnapshots"`
	}{hq.DefaultSnapshotPolicy()}
	_ = usercfg.Load(&holder)
	snap := holder.Policy
	snapState := "off"
	if snap.Enabled {
		snapState = fmt.Sprintf("on (keep %d, max %d MB, every %dm)", snap.Keep, snap.MaxMB, snap.IntervalMinutes)
	}
	tabState := "off"
	if tabalert.Enabled() {
		tabState = "on"
	}
	debugState := diag.DebugSwitch()
	if debugState == "" {
		debugState = "off"
	}
	i18n.Say(
		fmt.Sprintf(
			"gtmux settings (%s)\n\n"+
				"General\n"+
				"  lang          = %s  (GTMUX_LANG > config > locale)\n"+
				"  agent-proxy   = %s  (GTMUX_AGENT_PROXY > config)\n\n"+
				"Notifications & Alerts\n"+
				"  tab-alert     = %s  (tmux title marker)\n\n"+
				"Diagnostics & Snapshots\n"+
				"  debug         = %s\n"+
				"  snapshots     = %s\n\n"+
				"Run `gtmux config --help` for usage.",
			configPath(), i18n.Lang(), shownProxy(), tabState, debugState, snapState,
		),
		fmt.Sprintf(
			"gtmux 设置（%s）\n\n"+
				"通用\n"+
				"  lang          = %s（GTMUX_LANG > 配置 > 系统 locale）\n"+
				"  agent-proxy   = %s（GTMUX_AGENT_PROXY > 配置）\n\n"+
				"通知与提示\n"+
				"  tab-alert     = %s（tmux 标签标记）\n\n"+
				"诊断与快照\n"+
				"  debug         = %s\n"+
				"  snapshots     = %s\n\n"+
				"查看详细用法请运行 `gtmux config --help`。",
			configPath(), i18n.Lang(), shownProxy(), tabState, debugState, snapState,
		),
	)
	return 0
}

func configAgentProxy(args []string) int {
	if len(args) == 0 { // show the resolved value a launch would use
		i18n.Say("agent-proxy (launch) = "+shownProxy(), "起 agent 代理 = "+shownProxy())
		return 0
	}
	if args[0] == "-h" || args[0] == "--help" {
		return configUsage()
	}
	v := strings.TrimSpace(args[0])
	if v != "off" && !strings.Contains(v, "://") {
		i18n.Sae("gtmux config agent-proxy: value must be a proxy URL or 'off'",
			"gtmux config agent-proxy: 取值须为代理 URL 或 off")
		return 2
	}
	if err := setConfigKey("agentProxy", v); err != nil {
		i18n.Sae("gtmux config: "+err.Error(), "gtmux config: "+err.Error())
		return 1
	}
	i18n.Say("set agentProxy = "+v+"  (launch now: "+shownProxy()+")",
		"已设置 agentProxy = "+v+"（现在起 agent："+shownProxy()+"）")
	return 0
}

// configLang implements `gtmux config lang [en|zh|auto]` — the MACHINE-level
// language. It exists because processes do not share an environment: a
// launchd-started serve and a hook subprocess have no GTMUX_LANG and no user
// locale, so without a config-level choice the wake suffixes and desktop
// notifications they emit could disagree with the language the user's own
// shell sees. `auto` explicitly means "follow the system locale"; the
// GTMUX_LANG env var still overrides per-process, and --lang per-invocation.
func configLang(args []string) int {
	if len(args) == 0 { // show the resolved value this process is using
		i18n.Say("lang = "+i18n.Lang()+"  (GTMUX_LANG env > config > locale)",
			"lang = "+i18n.Lang()+"（GTMUX_LANG 环境变量 > 配置 > 系统 locale）")
		return 0
	}
	if args[0] == "-h" || args[0] == "--help" {
		return configUsage()
	}
	v := strings.TrimSpace(args[0])
	if v != "en" && v != "zh" && v != "auto" {
		i18n.Sae("gtmux config lang: value must be en, zh, or auto",
			"gtmux config lang: 取值须为 en、zh 或 auto")
		return 2
	}
	if err := setConfigKey("lang", v); err != nil {
		i18n.Sae("gtmux config: "+err.Error(), "gtmux config: "+err.Error())
		return 1
	}
	i18n.Say("set lang = "+v, "已设置 lang = "+v)
	return 0
}

// configDebugKey implements `gtmux config debug [on|off|<components>]` — how much
// detail every gtmux process writes to the log store.
//
// It lives in config.json rather than in a shell variable because the processes that
// most need turning up are the ones no shell reaches: the launchd serve, the tunnel
// client, the hook. A value takes effect on the next process, and `on` means every
// component, which is what someone chasing a problem wants before they know which part
// is at fault.
func configDebugKey(args []string) int {
	if len(args) == 0 {
		if v := diag.DebugSwitch(); v != "" {
			i18n.Say("debug = "+v, "debug = "+v)
		} else {
			i18n.Say("debug = off (only the ordinary entries are recorded)",
				"debug = off（只记常规条目）")
		}
		return 0
	}
	if args[0] == "-h" || args[0] == "--help" {
		return configUsage()
	}
	v := strings.TrimSpace(args[0])
	switch v {
	case "on", "1", "true", "all":
		v = "all"
	case "off", "0", "false", "none":
		v = ""
	}
	if err := setConfigKey("debug", v); err != nil {
		i18n.Sae("gtmux config: "+err.Error(), "gtmux config: "+err.Error())
		return 1
	}
	if v == "" {
		i18n.Say("set debug = off. Processes already running keep their current level.",
			"已设置 debug = off。已经在跑的进程保持原来的级别。")
	} else {
		i18n.Say("set debug = "+v+". It applies to each process as it starts; the store still keeps "+
			"its usual days and size.",
			"已设置 debug = "+v+"。进程启动时生效；日志库的保留天数和大小不变。")
	}
	return 0
}

// shownProxy is the proxy a launch WOULD apply now (config + env resolved).
func shownProxy() string {
	if a := agentenv.Active(); a != "" {
		return a
	}
	return i18n.Tr("off (no proxy)", "关闭（不使用代理）")
}

// setConfigKey merges one key into config.json, preserving any other keys.
func setConfigKey(key string, value any) error {
	m := map[string]any{}
	if b, err := os.ReadFile(configPath()); err == nil {
		_ = json.Unmarshal(b, &m)
	}
	m[key] = value
	err := writeConfigMap(m)
	// The key, not the value: a proxy URL can carry a password.
	diag.Did("act.config.set", key, diag.Outcome(err), "changed a setting", "error", err)
	return err
}

func writeConfigMap(m map[string]any) error {
	if err := state.MkdirAll(filepath.Dir(configPath()), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return state.WriteFile(configPath(), append(b, '\n'), 0o644)
}

func configHelp(toStderr bool) {
	out := i18n.Say
	if toStderr {
		out = i18n.Sae
	}
	out(
		"usage: gtmux config snapshots [on|off] [--keep 3] [--max-mb 64] [--interval-minutes 15]\n"+
			"  Shows only snapshot settings; existing legacy archives are not pruned.\n\n"+
			"usage: gtmux config agent-proxy [<url>|off]\n"+
			"  <url>  HTTP(S) proxy to apply when gtmux launches an agent (e.g. http://127.0.0.1:PORT)\n"+
			"  off    no proxy, launch bare (the default when unset)\n"+
			"  (no value shows the current resolved proxy; env GTMUX_AGENT_PROXY overrides)\n"+
			"\nusage: gtmux config lang [en|zh|auto]\n"+
			"  en|zh  the machine-level output language, one choice every gtmux process shares\n"+
			"         (a launchd serve and your shell have different environments; this doesn't)\n"+
			"  auto   follow the system locale (LC_ALL/LANG; zh* reads Chinese)\n"+
			"  (no value shows the resolved language; GTMUX_LANG env and --lang override)\n"+
			"\nusage: gtmux config tab-alert [on|off]\n"+
			"  on   mark the terminal TAB of a session that has an agent waiting on you (default off)\n"+
			"  off  restore your own title format\n"+
			"  (only waiting marks; working/idle never do, because marking everything marks nothing)\n"+
			"\nusage: gtmux config debug [on|off|<components>]\n"+
			"  on            record extra detail from every part of gtmux\n"+
			"  off           back to the ordinary entries (the default)\n"+
			"  <components>  just these, comma-separated: serve, tunnel, hook, cli, hq, menubar\n"+
			"  (for chasing something specific; `gtmux logs --stats` says whether it is on)",
		"用法：gtmux config snapshots [on|off] [--keep 3] [--max-mb 64] [--interval-minutes 15]\n"+
			"  仅显示快照设置；不会裁剪现存旧档案。\n\n"+
			"用法：gtmux config agent-proxy [<url>|off]\n"+
			"  <url>  起 agent 时应用的 HTTP(S) 代理（如 http://127.0.0.1:端口）\n"+
			"  off    不加代理，裸起（未设时的默认）\n"+
			"  （不带值则显示当前生效值；环境变量 GTMUX_AGENT_PROXY 优先）\n"+
			"\n用法：gtmux config lang [en|zh|auto]\n"+
			"  en|zh  机器级输出语言，所有 gtmux 进程共用这一个选择\n"+
			"         （launchd 起的 serve 和你的 shell 环境不同；这个配置不受影响）\n"+
			"  auto   跟随系统 locale（LC_ALL/LANG；zh* 即中文）\n"+
			"  （不带值则显示当前生效语言；GTMUX_LANG 环境变量与 --lang 优先）\n"+
			"\n用法：gtmux config tab-alert [on|off]\n"+
			"  on   有 agent 在等你的 session，其终端标签标上 "+tabalert.Marker+"（默认关）\n"+
			"  off  还原你原来的标题格式\n"+
			"  （只标 waiting；working/idle 从不标，全标就等于全不标）\n"+
			"\n用法：gtmux config debug [on|off|<组件>]\n"+
			"  on       gtmux 的每个部分都多记一些细节\n"+
			"  off      回到常规条目（默认）\n"+
			"  <组件>   只记这些，逗号分隔：serve、tunnel、hook、cli、hq、menubar\n"+
			"  （为追某个具体问题用；`gtmux logs --stats` 会说它是不是开着）")
}

func configUsage() int {
	configHelp(false)
	return 0
}

// configTabAlert turns the terminal-tab attention marker on or off.
//
// It is OFF by default and must stay that way: enabling rewrites `set-titles-string`,
// which is the user's own tmux configuration. gtmux PREPENDS to whatever is there and
// stores the original, so disabling restores exactly what it found — and it refuses to
// restore over a format the user has edited since, because overwriting their edit with a
// stale snapshot is worse than leaving a prefix they can delete.
func configTabAlert(args []string) int {
	if len(args) == 0 {
		if tabalert.Enabled() {
			i18n.Say("tab-alert = on: a tab whose session has an agent waiting shows "+tabalert.Marker,
				"tab-alert = on：有 agent 在等你的 session，其终端标签会显示 "+tabalert.Marker)
		} else {
			i18n.Say("tab-alert = off", "tab-alert = off")
		}
		return 0
	}
	switch strings.TrimSpace(args[0]) {
	case "on":
		if err := tabalert.Enable(); err != nil {
			i18n.Sae("gtmux config tab-alert: "+err.Error(), "gtmux config tab-alert: "+err.Error())
			return 1
		}
		tabalert.Reconcile()
		i18n.Say("tab-alert on: your title format was kept, the marker only goes in front of it",
			"tab-alert 已开：你原来的标题格式保留，标记只加在它前面")
		return 0
	case "off":
		restored, err := tabalert.Disable()
		if err != nil {
			i18n.Sae("gtmux config tab-alert: "+err.Error(), "gtmux config tab-alert: "+err.Error())
			return 1
		}
		if !restored {
			i18n.Sae("gtmux config tab-alert: the title format is not the one gtmux installed, so it was left untouched",
				"gtmux config tab-alert: 当前标题格式不是 gtmux 装的那个，未改动")
			return 1
		}
		i18n.Say("tab-alert off: your original title format is back",
			"tab-alert 已关：你原来的标题格式已还原")
		return 0
	default:
		i18n.Sae("gtmux config tab-alert: value must be 'on' or 'off'",
			"gtmux config tab-alert: 取值须为 on 或 off")
		return 2
	}
}

// Snapshot settings are a narrow projection; never print the full user config.
func configSnapshots(args []string) int {
	holder := struct {
		Policy hq.SnapshotPolicy `json:"hqSnapshots"`
	}{hq.DefaultSnapshotPolicy()}
	err := usercfg.Load(&holder)
	c := holder.Policy
	if err != nil {
		i18n.Sae("Invalid snapshot configuration", "快照配置无效")
		return 1
	}
	changed := len(args) > 0
	if len(args) > 0 && (args[0] == "on" || args[0] == "off") {
		c.Enabled = args[0] == "on"
		args = args[1:]
	}
	fs := flag.NewFlagSet("snapshots", flag.ContinueOnError)
	fs.IntVar(&c.Keep, "keep", c.Keep, "recovery points")
	fs.IntVar(&c.MaxMB, "max-mb", c.MaxMB, "managed compressed archive budget")
	fs.IntVar(&c.IntervalMinutes, "interval-minutes", c.IntervalMinutes, "minimum interval")
	if fs.Parse(args) != nil || fs.NArg() != 0 {
		return 2
	}
	if err := hq.ValidateSnapshotPolicy(c); err != nil {
		i18n.Sae(err.Error(), err.Error())
		return 2
	}
	if changed {
		if err := setConfigKey("hqSnapshots", c); err != nil {
			return 1
		}
	}
	b, err := json.Marshal(c)
	if err != nil {
		return 1
	}
	fmt.Println(string(b))
	return 0
}
