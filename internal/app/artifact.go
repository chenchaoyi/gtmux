package app

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/chenchaoyi/gtmux/internal/artifact"
	"github.com/chenchaoyi/gtmux/internal/diag"
	"github.com/chenchaoyi/gtmux/internal/i18n"
)

func artifactHelp(toStderr bool) {
	out := i18n.Say
	if toStderr {
		out = i18n.Sae
	}
	out("Usage: gtmux artifact add FILE --session-id ID [--home-id ID] [--json]\nAlso: gtmux artifact list | gtmux artifact remove ID | gtmux artifact show REF [--json] | gtmux artifact open REF [--print-url] [--port PORT]\nPublishes one private, immutable document for your paired devices; guests cannot read it. The original file is unchanged.",
		"用法：gtmux artifact add 文件 --session-id 会话ID [--home-id 目录身份] [--json]\n其他操作：gtmux artifact list | gtmux artifact remove ID | gtmux artifact show REF [--json] | gtmux artifact open REF [--print-url] [--port PORT]\n发布一个私有文件快照，供本人已配对设备查看；访客不能读取。原文件不变。")
}

func cmdArtifact(args []string) int {
	for _, a := range args {
		if a == "--help" || a == "-h" {
			artifactHelp(false)
			return 0
		}
	}
	if len(args) > 0 && (args[0] == "show" || args[0] == "open") {
		return cmdArtifactView(args)
	}
	if len(args) > 0 && args[0] == "list" {
		if len(args) != 1 {
			i18n.Sae("gtmux artifact list: unexpected argument '"+args[1]+"'", "gtmux artifact list: 多余的参数 '"+args[1]+"'")
			return 2
		}
		files, err := artifact.List()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		_ = json.NewEncoder(os.Stdout).Encode(files)
		return 0
	}
	if len(args) == 2 && args[0] == "remove" {
		if len(args[1]) != 32 || strings.Trim(args[1], "0123456789abcdef") != "" {
			i18n.Sae("gtmux artifact remove: invalid snapshot ID", "gtmux artifact remove: 快照 ID 无效")
			return 2
		}
		if err := artifact.Remove(args[1]); err != nil {
			diag.For("artifact").Act("act.artifact", diag.Caller(), "", diag.Failed, "document removal failed", "id", args[1])
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		diag.For("artifact").Act("act.artifact", diag.Caller(), "", diag.OK, "document copy removed", "id", args[1])
		return 0
	}
	if len(args) == 0 || args[0] != "add" {
		artifactHelp(true)
		return 2
	}
	var source, session, home string
	structured := false
	for i := 1; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--session-id" || a == "--home-id":
			if i+1 >= len(args) {
				i18n.Sae("gtmux artifact add: "+a+" requires a value", "gtmux artifact add: "+a+" 需要指定参数值")
				return 2
			}
			flag := a
			i++
			if flag == "--session-id" {
				session = args[i]
			} else {
				home = args[i]
			}
		case strings.HasPrefix(a, "--session-id="):
			session = strings.TrimPrefix(a, "--session-id=")
		case strings.HasPrefix(a, "--home-id="):
			home = strings.TrimPrefix(a, "--home-id=")
		case a == "--json":
			structured = true
		default:
			if strings.HasPrefix(a, "-") || source != "" {
				i18n.Sae("gtmux artifact add: unknown or duplicate argument '"+a+"'", "gtmux artifact add: 未知或重复参数 '"+a+"'")
				return 2
			}
			source = a
		}
	}
	if source == "" || session == "" {
		i18n.Sae("A file and its conversation ID are required.", "请指定文件和所属会话 ID。")
		return 2
	}
	file, err := artifact.Add(source, session, home)
	if err != nil {
		diag.For("artifact").Act("act.artifact", diag.Caller(), session, diag.Failed, "document publication failed")
		i18n.Sae("Could not publish document: "+err.Error(), "无法提供文件预览："+err.Error())
		return 1
	}
	diag.For("artifact").Act("act.artifact", diag.Caller(), session, diag.OK, "document published", "id", file.ID, "bytes", file.Bytes)
	preview, previewErr := localArtifactPreviewURL(file, 0)
	if previewErr != nil {
		i18n.Sae(fmt.Sprintf("Snapshot registered. Local preview unavailable: %v. Retry with gtmux artifact open %s.", previewErr, file.ID),
			fmt.Sprintf("已登记文件快照。本机预览暂不可用：%v。稍后可运行 gtmux artifact open %s 重试。", previewErr, file.ID))
	}

	if structured {
		_ = json.NewEncoder(os.Stdout).Encode(struct {
			artifact.File
			Reference       string `json:"reference"`
			LocalPreviewURL string `json:"local_preview_url,omitempty"`
		}{file, file.Reference(), preview})
	} else {
		fmt.Printf("[%s](%s)\n", strings.NewReplacer("[", "", "]", "").Replace(file.Name), file.Reference())
		if preview != "" {
			fmt.Printf("[%s](%s)\n", i18n.Tr("Open on this computer", "在此电脑打开"), preview)
		}
	}
	return 0
}
