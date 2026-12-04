package app

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/chenchaoyi/gtmux/internal/i18n"
	"github.com/chenchaoyi/gtmux/internal/routing"
)

// cmdRoute implements `gtmux route`: transparent, read-only inspection of
// built-in/configured presets and deterministic model+effort resolution.
func cmdRoute(args []string) int {
	return runRoute(args, os.Stdout, os.Stderr, routing.ResolveLive, routing.LoadConfig)
}

func runRoute(args []string, stdout, stderr io.Writer, resolve func(routing.Request) (routing.Result, error), loadCfg func() routing.Config) int {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" {
		routeHelp(stdout)
		return 0
	}
	sub := args[0]
	rest := args[1:]
	switch sub {
	case "presets":
		asJSON := false
		for _, a := range rest {
			switch a {
			case "-h", "--help":
				routeHelp(stdout)
				return 0
			case "--json":
				asJSON = true
			default:
				fmt.Fprintln(stderr, i18n.Tr("gtmux route presets: unknown option '"+a+"'", "gtmux route presets: 未知选项 '"+a+"'"))
				return 2
			}
		}
		presets := routing.EffectivePresets(loadCfg())
		if asJSON {
			b, _ := json.MarshalIndent(presets, "", "  ")
			fmt.Fprintln(stdout, string(b))
			return 0
		}
		for _, p := range presets {
			line := fmt.Sprintf("%-10s effort=%-6s", p.Name, nonEmptyOr(p.Effort, "-"))
			if p.FallbackEffort != "" {
				line += fmt.Sprintf(" fallback=%-6s", p.FallbackEffort)
			}
			if len(p.Candidates) > 0 {
				var cands []string
				for _, c := range p.Candidates {
					cands = append(cands, formatCandidateSummary(c))
				}
				line += " [" + strings.Join(cands, " → ") + "]"
			}
			if p.Description != "" {
				line += "  " + p.Description
			}
			fmt.Fprintln(stdout, line)
		}
		return 0

	case "resolve":
		var req routing.Request
		asJSON := false
		for i := 0; i < len(rest); i++ {
			a := rest[i]
			needVal := func(flag string) (string, bool) {
				if i+1 >= len(rest) {
					fmt.Fprintln(stderr, i18n.Tr("gtmux route resolve: "+flag+" needs a value", "gtmux route resolve: "+flag+" 需要参数值"))
					return "", false
				}
				i++
				return rest[i], true
			}
			switch {
			case a == "-h" || a == "--help":
				routeHelp(stdout)
				return 0
			case a == "--json":
				asJSON = true
			case a == "--preset":
				v, ok := needVal("--preset")
				if !ok {
					return 2
				}
				req.Preset = v
			case strings.HasPrefix(a, "--preset="):
				req.Preset = strings.TrimPrefix(a, "--preset=")
			case a == "--agent":
				v, ok := needVal("--agent")
				if !ok {
					return 2
				}
				req.Agent = v
			case strings.HasPrefix(a, "--agent="):
				req.Agent = strings.TrimPrefix(a, "--agent=")
			case a == "--model" || a == "-m":
				v, ok := needVal(a)
				if !ok {
					return 2
				}
				req.Model = v
			case strings.HasPrefix(a, "--model="):
				req.Model = strings.TrimPrefix(a, "--model=")
			case a == "--effort":
				v, ok := needVal("--effort")
				if !ok {
					return 2
				}
				req.Effort = v
			case strings.HasPrefix(a, "--effort="):
				req.Effort = strings.TrimPrefix(a, "--effort=")
			case a == "--for":
				v, ok := needVal("--for")
				if !ok {
					return 2
				}
				req.For = v
			case strings.HasPrefix(a, "--for="):
				req.For = strings.TrimPrefix(a, "--for=")
			default:
				fmt.Fprintln(stderr, i18n.Tr("gtmux route resolve: unknown option '"+a+"'", "gtmux route resolve: 未知选项 '"+a+"'"))
				return 2
			}
		}
		if req.For != "" && req.For != "spawn" && req.For != "hq" {
			fmt.Fprintln(stderr, i18n.Tr("gtmux route resolve: --for takes spawn or hq", "gtmux route resolve: --for 只接受 spawn 或 hq"))
			return 2
		}
		res, err := resolve(req)
		if err != nil {
			fmt.Fprintln(stderr, "gtmux route resolve:", err)
			return 2
		}
		if asJSON {
			b, _ := json.MarshalIndent(res, "", "  ")
			fmt.Fprintln(stdout, string(b))
			return 0
		}
		fmt.Fprintf(stdout, "agent:   %s\n", res.Profile.Agent)
		if res.Preset != "" {
			fmt.Fprintf(stdout, "preset:  %s\n", res.Preset)
		}
		if res.Profile.Model != "" {
			fmt.Fprintf(stdout, "model:   %s\n", res.Profile.Model)
		}
		if res.Profile.Effort != "" {
			fmt.Fprintf(stdout, "effort:  %s\n", res.Profile.Effort)
		}
		if res.Profile.ProviderProfile != "" {
			fmt.Fprintf(stdout, "profile: %s\n", res.Profile.ProviderProfile)
		}
		fmt.Fprintf(stdout, "command: %s\n", res.LaunchCmd)
		quotaLine := res.QuotaState
		if res.QuotaDetail != "" {
			quotaLine += " (" + res.QuotaDetail + ")"
		}
		fmt.Fprintf(stdout, "quota:   %s\n", quotaLine)
		if res.Reason != "" {
			fmt.Fprintf(stdout, "reason:  %s\n", res.Reason)
		}
		for _, n := range res.Notes {
			fmt.Fprintf(stdout, "note:    %s\n", n)
		}
		return 0

	default:
		fmt.Fprintln(stderr, i18n.Tr("gtmux route: unknown subcommand '"+sub+"' (use presets or resolve)", "gtmux route: 未知子命令 '"+sub+"'（可用 presets 或 resolve）"))
		return 2
	}
}

func formatCandidateSummary(p routing.Profile) string {
	s := p.Agent
	if p.Model != "" {
		s += ":" + p.Model
	}
	if p.Effort != "" {
		s += "@" + p.Effort
	}
	return s
}

func nonEmptyOr(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}

func routeHelp(w io.Writer) {
	en := "usage: gtmux route <presets|resolve> [flags]\n" +
		"  gtmux route presets [--json]\n" +
		"      List built-in (cruise, fast, standard, deep) and configured presets.\n" +
		"  gtmux route resolve [--preset <name>] [--agent <key>] [--model <m>] [--effort <level>] [--for spawn|hq] [--json]\n" +
		"      Resolve the concrete agent, model, effort, launch command, and quota decision without launching anything."
	zh := "用法：gtmux route <presets|resolve> [参数]\n" +
		"  gtmux route presets [--json]\n" +
		"      查看内置（cruise、fast、standard、deep）与自定义档位预设。\n" +
		"  gtmux route resolve [--preset <预设>] [--agent <命令>] [--model <模型>] [--effort <强度>] [--for spawn|hq] [--json]\n" +
		"      按当前配置与实时配额解析最终的 agent、模型、推理强度与启动命令（不启动任何进程）。"
	fmt.Fprintln(w, i18n.Tr(en, zh))
}
