package app

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/chenchaoyi/gtmux/internal/connect"
	"github.com/chenchaoyi/gtmux/internal/diag"
	"github.com/chenchaoyi/gtmux/internal/i18n"
)

// cmdRemotes implements `gtmux remotes [list|add|remove|rename]` to manage the
// paired remote servers stored in ~/.config/gtmux/remotes.json (0600) and shared
// across CLI (`gtmux attach`), Web, and macOS menu-bar Switch Server views.
func cmdRemotes(args []string) int {
	sub := "list"
	rest := args
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		sub = strings.ToLower(args[0])
		rest = args[1:]
	}
	switch sub {
	case "-h", "--help", "help":
		return remotesUsage()
	case "list", "ls":
		return cmdRemotesList(rest)
	case "add", "pair", "connect":
		return cmdRemotesAdd(rest)
	case "rename":
		return cmdRemotesRename(rest)
	case "remove", "rm", "delete":
		return cmdRemotesRemove(rest)
	default:
		if strings.HasPrefix(sub, "-") && (sub == "-h" || sub == "--help") {
			return remotesUsage()
		}
		i18n.Sae("gtmux remotes: unknown subcommand "+sub, "gtmux remotes: 未知子命令 "+sub)
		return 2
	}
}

func remotesUsage() int {
	i18n.Say(
		`gtmux remotes [list|add|rename|remove]

Manage remote gtmux servers paired with this machine (shared by CLI, Web, and menu-bar).

  gtmux remotes [list] [--json]                         List paired remote servers
  gtmux remotes add <pair-link|url> [--code C] [--name N] Pair and save a remote server
  gtmux remotes rename <id|url> <name>                  Rename a saved remote server
  gtmux remotes remove <id|url>                         Remove a saved remote server`,
		`gtmux remotes [list|add|rename|remove]

管理已与本机配对的远端 gtmux 服务器（CLI、Web 与菜单栏共享同一列表）。

  gtmux remotes [list] [--json]                         列出已配对的远端服务器
  gtmux remotes add <配对链接|地址> [--code 短码] [--name 名称]  配对并保存远端服务器
  gtmux remotes rename <id|地址> <新名称>                重命名已保存的远端服务器
  gtmux remotes remove <id|地址>                         移除已保存的远端服务器`,
	)
	return 0
}

func cmdRemotesList(args []string) int {
	asJSON := false
	for _, a := range args {
		switch a {
		case "-h", "--help":
			return remotesUsage()
		case "--json":
			asJSON = true
		default:
			i18n.Sae("gtmux remotes list: unknown flag "+a, "gtmux remotes list: 未知参数 "+a)
			return 2
		}
	}
	list := connect.ListRemotes()
	if asJSON {
		b, _ := json.MarshalIndent(list, "", "  ")
		fmt.Println(string(b))
		return 0
	}
	if len(list) == 0 {
		i18n.Say(
			"No paired remote servers. Add one with: gtmux remotes add <pair-link>",
			"尚未连接其他服务器。可使用：gtmux remotes add <配对链接>",
		)
		return 0
	}
	for _, r := range list {
		fmt.Printf("%-18s %-20s %s\n", r.ID, r.Name, r.URL)
	}
	return 0
}

func cmdRemotesAdd(args []string) int {
	var target, code, token, name string
	asJSON := false
	for i := 0; i < len(args); i++ {
		switch a := args[i]; {
		case a == "-h" || a == "--help":
			return remotesUsage()
		case a == "--json":
			asJSON = true
		case a == "--code" && i+1 < len(args):
			i++
			code = args[i]
		case strings.HasPrefix(a, "--code="):
			code = strings.TrimPrefix(a, "--code=")
		case a == "--token" && i+1 < len(args):
			i++
			token = args[i]
		case strings.HasPrefix(a, "--token="):
			token = strings.TrimPrefix(a, "--token=")
		case a == "--name" && i+1 < len(args):
			i++
			name = args[i]
		case strings.HasPrefix(a, "--name="):
			name = strings.TrimPrefix(a, "--name=")
		case strings.HasPrefix(a, "-"):
			i18n.Sae("gtmux remotes add: unknown flag "+a, "gtmux remotes add: 未知参数 "+a)
			return 2
		default:
			if target == "" {
				target = a
			}
		}
	}
	if target == "" {
		i18n.Sae("Usage: gtmux remotes add <pair-link|url> [--code CODE] [--name NAME]",
			"用法：gtmux remotes add <配对链接|地址> [--code 短码] [--name 名称]")
		return 2
	}
	tgt, err := connect.ParseTarget(target, token, code)
	if err != nil {
		i18n.Sae("gtmux remotes add: "+err.Error(), "gtmux remotes add: "+err.Error())
		return 2
	}
	if tgt.Scope == connect.ScopeGuest {
		i18n.Sae("gtmux remotes add: share links cannot be added; use a pairing link",
			"gtmux remotes add: 访客分享链接不能作为服务器添加，请使用配对链接")
		return 2
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()

	serverName := strings.TrimSpace(name)
	if tgt.EnrollCode != "" {
		host, _ := os.Hostname()
		res, err := connect.RedeemEnrollCodeFull(ctx, tgt.URL, tgt.EnrollCode, host)
		if err != nil {
			i18n.Sae("gtmux remotes add: pairing failed ("+err.Error()+")",
				"gtmux remotes add: 配对失败（"+err.Error()+"）")
			return 1
		}
		tgt.Token = res.Token
		if serverName == "" {
			serverName = res.ServerName
		}
	}
	if tgt.Token == "" {
		i18n.Sae("gtmux remotes add: missing pairing code or owner token",
			"gtmux remotes add: 缺少配对码或所有者令牌")
		return 2
	}
	c := connect.NewClient(tgt.URL, tgt.Token)
	capResp, err := c.Share(ctx)
	if err != nil {
		i18n.Sae("gtmux remotes add: auth failed ("+err.Error()+")",
			"gtmux remotes add: 鉴权失败（"+err.Error()+"）")
		return 1
	}
	if !capResp.All {
		i18n.Sae("gtmux remotes add: only owner-paired servers can be added",
			"gtmux remotes add: 仅支持添加所有者配对服务器")
		return 1
	}
	alts := c.Addresses(ctx)
	entry, err := connect.SaveRemote(tgt.URL, tgt.Token, serverName, alts)
	if err != nil {
		i18n.Sae("gtmux remotes add: "+err.Error(), "gtmux remotes add: "+err.Error())
		return 1
	}
	diag.For("cli").Act("act.remotes", diag.Caller(), entry.ID, diag.OK, "paired remote server", "action", "add")
	if asJSON {
		b, _ := json.MarshalIndent(entry, "", "  ")
		fmt.Println(string(b))
		return 0
	}
	i18n.Say(
		fmt.Sprintf("Connected server %s (%s) → %s", entry.Name, entry.ID, entry.URL),
		fmt.Sprintf("已连接服务器 %s（%s）→ %s", entry.Name, entry.ID, entry.URL),
	)
	return 0
}

func cmdRemotesRename(args []string) int {
	if len(args) < 2 {
		i18n.Sae("Usage: gtmux remotes rename <id|url> <name>", "用法：gtmux remotes rename <id|地址> <新名称>")
		return 2
	}
	entry, err := connect.RenameRemote(args[0], strings.Join(args[1:], " "))
	if err != nil {
		i18n.Sae("gtmux remotes rename: "+err.Error(), "gtmux remotes rename: "+err.Error())
		return 1
	}
	diag.For("cli").Act("act.remotes", diag.Caller(), entry.ID, diag.OK, "renamed remote server", "action", "rename")
	i18n.Say(
		fmt.Sprintf("Renamed %s → %s", entry.ID, entry.Name),
		fmt.Sprintf("已将 %s 重命名为 %s", entry.ID, entry.Name),
	)
	return 0
}

func cmdRemotesRemove(args []string) int {
	if len(args) < 1 {
		i18n.Sae("Usage: gtmux remotes remove <id|url>", "用法：gtmux remotes remove <id|地址>")
		return 2
	}
	removed, err := connect.RemoveRemote(args[0])
	if err != nil {
		i18n.Sae("gtmux remotes remove: "+err.Error(), "gtmux remotes remove: "+err.Error())
		return 1
	}
	if !removed {
		i18n.Sae("gtmux remotes remove: remote not found: "+args[0],
			"gtmux remotes remove: 未找到远端服务器："+args[0])
		return 1
	}
	diag.For("cli").Act("act.remotes", diag.Caller(), args[0], diag.OK, "removed remote server", "action", "remove")
	i18n.Say("Removed remote "+args[0], "已移除远端服务器 "+args[0])
	return 0
}
