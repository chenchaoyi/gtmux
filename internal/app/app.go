// Package app wires gtmux's commands together: it parses the global --lang flag,
// dispatches to each subcommand, and holds the command implementations
// (agents, overview, restore, focus, and the live watch TUI).
package app

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"

	"github.com/chenchaoyi/gtmux/internal/connect"
	"github.com/chenchaoyi/gtmux/internal/diag"
	"github.com/chenchaoyi/gtmux/internal/hook"
	"github.com/chenchaoyi/gtmux/internal/hq"
	"github.com/chenchaoyi/gtmux/internal/hqnudge"
	"github.com/chenchaoyi/gtmux/internal/i18n"
	"github.com/chenchaoyi/gtmux/internal/state"
	"github.com/chenchaoyi/gtmux/internal/usercfg"
)

// selfPath is the absolute path to this binary (for popup re-exec).
func selfPath() string {
	if p, err := os.Executable(); err == nil && p != "" {
		return p
	}
	return "gtmux"
}

// resolveLang resolves the default output language: GTMUX_LANG when set to a
// known value; else config.json's "lang" (the MACHINE-level choice — the one
// that keeps a launchd-started serve, hook subprocesses, and the user's shell
// speaking the same language, since none of them share an environment); else
// the system locale (LC_ALL over LANG, POSIX order — a zh* locale reads Chinese
// without any gtmux-specific setup); else English. A set-but-unknown value at
// either explicit layer is an explicit (if broken) choice and does NOT fall
// through — except the config value "auto", which deliberately means "follow
// the locale". (A global --lang flag is applied after this and beats all of it.)
func resolveLang(get func(string) string, cfgLang string) string {
	if l := get("GTMUX_LANG"); l != "" {
		if l == "zh" || l == "en" {
			return l
		}
		return "en"
	}
	if cfgLang != "" && cfgLang != "auto" {
		if cfgLang == "zh" || cfgLang == "en" {
			return cfgLang
		}
		return "en"
	}
	for _, k := range []string{"LC_ALL", "LANG"} {
		if strings.HasPrefix(get(k), "zh") {
			return "zh"
		}
	}
	return "en"
}

// Run is the CLI entry point. It resolves the language, dispatches the
// subcommand, and returns the process exit code.
var workspaceProbeOnce sync.Once

func Run(argv []string) int {
	workspaceProbeOnce.Do(func() { hqnudge.RegisterRevalidator(workspaceReconciliationProbe) })
	diag.SetVersion(Version)
	// Default language: env, then the machine-level config, then the locale; a
	// global --lang=en|zh flag overrides all of it.
	var lc struct {
		Lang string `json:"lang"`
	}
	_ = usercfg.Load(&lc) // malformed/missing config → empty, i.e. locale fallback
	i18n.SetLang(resolveLang(os.Getenv, lc.Lang))
	// A terminal bridge forwards Codex's argv verbatim, including tokens that
	// happen to share a spelling with gtmux's global options.
	codexAt := 0
	for codexAt < len(argv) {
		if strings.HasPrefix(argv[codexAt], "--lang=") {
			codexAt++
			continue
		}
		if argv[codexAt] == "--lang" && codexAt+1 < len(argv) {
			codexAt += 2
			continue
		}
		break
	}
	if codexAt < len(argv) && argv[codexAt] == "codex" {
		for i := 0; i < codexAt; i++ {
			lang := strings.TrimPrefix(argv[i], "--lang=")
			if argv[i] == "--lang" {
				i++
				lang = argv[i]
			}
			if lang != "en" && lang != "zh" {
				i18n.Sae("gtmux: unknown --lang value (use en|zh)", "gtmux: 无效的 --lang（可用 en|zh）")
				return 2
			}
			i18n.SetLang(lang)
		}
		lease, ok := enterRuntimeLayout("codex", nil)
		if !ok {
			return 1
		}
		defer lease.Close()
		return cmdCodex(argv[codexAt+1:])
	}
	var args []string
	subSeen := false
	subName := ""
	for i := 0; i < len(argv); i++ {
		a := argv[i]
		if a == "--" {
			args = append(args, argv[i:]...)
			break
		}
		if a == "--lang" || strings.HasPrefix(a, "--lang=") {
			val := strings.TrimPrefix(a, "--lang=")
			if a == "--lang" {
				if i+1 >= len(argv) {
					i18n.Sae("gtmux: --lang requires en or zh", "gtmux: --lang 需要指定 en 或 zh")
					return 2
				}
				val = argv[i+1]
			}
			// `gtmux knowledge` verbs (`list`/`show`/`add`/`alt`) accept `--lang`
			// with arbitrary language codes or filters; pass post-subcommand tokens through.
			if subSeen && subName == "knowledge" {
				args = append(args, a)
				if a == "--lang" {
					i++
					args = append(args, val)
				}
				continue
			}
			if val != "en" && val != "zh" {
				i18n.Sae("gtmux: unknown --lang value (use en|zh)", "gtmux: 无效的 --lang（可用 en|zh）")
				return 2
			}
			i18n.SetLang(val)
			if a == "--lang" {
				i++
			}
			// `gtmux hq --lang zh|--lang=zh` also sets HQ's charter language.
			if subSeen && subName == "hq" {
				args = append(args, "--lang="+val)
			}
			continue
		}
		if !subSeen && !strings.HasPrefix(a, "-") {
			subSeen = true
			subName = a
		}
		args = append(args, a)
	}

	// Bare `gtmux` (no command) prints usage. Run `gtmux overview` for the summary.
	sub := ""
	if len(args) > 0 {
		sub = args[0]
		args = args[1:]
	}

	// Inspections must also work on a read-only home without creating a lease.
	if (sub == "mcp" || sub == "context") && (slices.Contains(args, "--help") || slices.Contains(args, "-h")) {
		commandHelp(sub)
		return 0
	}
	if sub == "install" || sub == "uninstall" {
		if rc, handled := componentCommand(sub, args); handled {
			return rc
		}
	}
	if sub == "storage" {
		if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
			commandHelp(sub)
			return 0
		}
		if len(args) == 0 || args[0] == "status" || args[0] == "verify" || args[0] == "--json" || (args[0] == "cleanup" && slices.Contains(args, "--dry-run")) {
			if err := state.CheckStorageLayout(); err != nil {
				return guidedStorageFailure(err)
			}
			return cmdStorage(args)
		}
	}
	if sub == "_storage-init" {
		if len(args) != 0 {
			return 2
		}
		if err := initializeNewPurposeStorage(); err != nil {
			return guidedStorageFailure(err)
		}
		return 0
	}
	// A configuration-only repair must remain reachable before a data root
	// exists. Its structured stdout receipt does not require a disk journal.
	if sub == "install" && slices.Equal(args, []string{"refresh-owned", "--agent", "dsh"}) {
		if _, err := os.Lstat(state.Dir()); os.IsNotExist(err) {
			return reportOwnedDSHRefresh(false)
		}
	}
	if rc, handled := doctorStorageEntry(sub, args); handled {
		return rc
	}
	lease, ok := enterRuntimeLayout(sub, args)
	if !ok {
		return 1
	}
	defer lease.Close()
	if actor := commandDiagnosticActor(); actor != "" {
		defer diag.PushProcess("cli", actor)()
	}
	switch sub {
	case "screenshot":
		return cmdScreenshot(args)
	case "codex":
		return cmdCodex(args)
	case "opencode":
		return cmdOpencode(args)
	case "", "-h", "--help", "help":
		// `--help --json` is the same table as data; `help <command>` is that one
		// command. Everything else is the screen.
		for _, a := range args {
			if a == "--json" {
				return usageJSON()
			}
		}
		if len(args) > 0 {
			if args[0] == "hq" && len(args) > 1 {
				if args[1] == "workspace" {
					return workspaceHelp()
				}
				if args[1] == "proposals" {
					return cmdHQProposals([]string{"--help"})
				}
				if args[1] == "notify" {
					return cmdHQNotify([]string{"--help"})
				}
			}
			if args[0] != "hq" && findCommand(args[0]) == nil {
				return unknownCommandError(args[0])
			}
			commandHelp(args[0])
			return 0
		}
		usage()
		return 0
	case "-v", "--version", "version":
		if len(args) == 1 && args[0] == "--storage-format" {
			fmt.Println(state.PurposeFormatCapability)
			return 0
		}
		if len(args) == 1 && (args[0] == "-h" || args[0] == "--help") {
			i18n.Say("usage: gtmux version [--storage-format]", "用法：gtmux version [--storage-format]")
			return 0
		}
		if len(args) > 0 {
			i18n.Sae("gtmux version: unknown option '"+args[0]+"'", "gtmux version: 未知选项 '"+args[0]+"'")
			return 2
		}
		fmt.Println("gtmux " + Version)
		return 0
	case "overview", "ov":
		return cmdOverview(args)
	case "restore", "re":
		return cmdRestore(args)
	case "focus", "fo":
		return cmdFocus(args)
	case "agents", "ag":
		return cmdAgents(args)
	case "panes":
		return cmdPanes(args)
	case "digest", "dg":
		return cmdDigest(args)
	case "usage":
		return cmdUsage(args)
	case "insights":
		return cmdInsights(args)
	case "events":
		return hq.CmdEvents(args)
	case "resource", "res":
		return cmdResource(args)
	case "limits":
		return cmdLimits(args)
	case "logs", "log":
		return cmdLogs(args)
	case "quiet":
		return cmdQuiet(args)
	case "awake", "server-mode": // server-mode: the pre-0.44.1 name, still accepted
		return cmdServerMode(sub, args)
	case "config":
		return cmdConfig(args)
	case "share":
		return cmdShare(args)
	case "hq":
		return cmdHQDispatch(args)
	case "status", "st":
		return cmdStatus(args)
	case "spawn":
		return cmdSpawn(args)
	case "route":
		return cmdRoute(args)
	case "mcp":
		// Release the command lease before waiting on the long-lived transport.
		var source callerIdentity
		var valid bool
		if len(args) == 0 || args[0] != "--remote-config" {
			source, valid = currentCaller()
		}
		lease.Close()
		return cmdMCP(args, source, valid)
	case "context":
		return cmdAgentContext(args)
	case "relay":
		return cmdRelay(args)
	case "tasks":
		return hq.CmdTasks(args)
	case "capture":
		return hq.CmdCapture(args)
	case "advice":
		return CmdAdvice(args)
	case "knowledge":
		return hq.CmdKnowledge(args)
	case "reap":
		return cmdReap(args)
	case "send":
		return cmdSend(args)
	case "options", "opts":
		return cmdOptions(args)
	case "new", "n":
		return cmdNew(args)
	case "artifact":
		return cmdArtifact(args)
	case "transcript":
		return cmdTranscript(args)
	case "follow":
		return cmdFollow(args)
	case "adopt":
		return cmdAdopt(args)
	case "attach":
		return connect.Run(args)
	case "remotes":
		return cmdRemotes(args)
	case "pair":
		return cmdPair(args)
	case "serve":
		return cmdServe(args)
	case "tunnel":
		return cmdTunnel(args)
	case "remote-link", "tunnel-client": // hidden: the always-on Direct remote-link client (user service; tunnel-client kept as alias)
		return cmdSelfTunnelClient(args)
	case "oneshot-run": // hidden: the in-pane runner behind `gtmux spawn --oneshot`
		return cmdOneshotRun(args)
	case "devices":
		return cmdDevices(args)
	case "save-tab-order":
		return cmdSaveTabOrder(args)
	case "hook":
		return hook.Run(os.Stdin, args)
	case "storage":
		return cmdStorage(args)
	case "doctor", "dr":
		return cmdDoctorWithAdmission(args, lease == nil && readOnlyDoctor(sub, args))
	case "update", "upgrade":
		return cmdUpdate(args)
	case "whatsnew":
		return cmdWhatsnew(args)
	case "install":
		return cmdInstall(args)
	case "install-hooks": // pre-0.44.1 name, still accepted
		return cmdInstallHooks(args)
	case "uninstall":
		return cmdUninstall(args)
	case "uninstall-hooks": // pre-0.44.1 name, still accepted
		return cmdUninstallHooks(args)
	case "app", "menubar":
		return cmdApp(args)
	case "uninstall-app":
		return cmdUninstallApp(args)
	default:
		return unknownCommandError(sub)
	}
}

func unknownCommandError(sub string) int {
	// The closest commands first, because a mistyped name is almost always a near
	// miss; the screen is one line away for everything else.
	var names []string
	for _, c := range helpCommands {
		if !c.Internal {
			names = append(names, c.Name)
		}
	}
	if near := i18n.Nearest(sub, names, 3); len(near) > 0 {
		i18n.Sae("gtmux: no command called '"+sub+"'. Did you mean: "+strings.Join(near, ", ")+"?",
			"gtmux: 没有 '"+sub+"' 这个命令。你是想用："+strings.Join(near, "、")+"？")
	} else {
		i18n.Sae("gtmux: no command called '"+sub+"'.", "gtmux: 没有 '"+sub+"' 这个命令。")
	}
	i18n.Sae("  gtmux --help lists them all.", "  gtmux --help 里是全部命令。")
	return 2
}
