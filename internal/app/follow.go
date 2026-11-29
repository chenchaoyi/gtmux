package app

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/chenchaoyi/gtmux/internal/diag"
	"github.com/chenchaoyi/gtmux/internal/events"
	"github.com/chenchaoyi/gtmux/internal/i18n"
	"github.com/chenchaoyi/gtmux/internal/sessionpolicy"
)

func serveSessionFollow(id string, next *sessionpolicy.Settings) (sessionpolicy.Settings, error) {
	return serveSessionFollowAs(id, next, diag.Caller())
}

func serveSessionFollowAs(id string, next *sessionpolicy.Settings, actor string, homes ...string) (sessionpolicy.Settings, error) {
	home := ""
	if len(homes) > 0 {
		home = homes[0]
	}
	ref, resolveErr := sessionpolicy.Resolve(id, home)
	if resolveErr != nil {
		return sessionpolicy.Settings{}, sessionpolicy.ErrUnverified
	}
	if next == nil {
		return sessionpolicy.GetFor(ref.Agent, id), nil
	}
	saved, err := sessionpolicy.SaveFor(ref.Agent, id, *next)
	if err != nil {
		diag.For("session-follow").Act("act.session.follow", actor, id, diag.Failed, "could not save conversation permissions", "error", err)
		return saved, err
	}
	diag.For("session-follow").Act("act.session.follow", actor, id, diag.OK, "conversation permissions saved", "hq", saved.HQ, "notify", saved.Notify, "knowledge", saved.Knowledge, "revision", saved.Revision)
	// No conversation text in this receipt; permissions are reviewable after the row disappears.
	events.Append(events.Record{Event: "gtmux:audit:session-follow", Agent: ref.Agent, AgentSession: id, HomeID: ref.HomeID, Client: "unconfirmed", Actor: actor, Outcome: "saved", Summary: fmt.Sprintf("hq=%t notify=%t knowledge=%t revision=%d", saved.HQ, saved.Notify, saved.Knowledge, saved.Revision)})
	return saved, nil
}

func cmdFollow(args []string) int {
	for _, a := range args {
		if a == "-h" || a == "--help" {
			commandHelp("follow")
			return 0
		}
	}
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		commandHelp("follow")
		return 2
	}
	id := args[0]
	home := ""
	for i := 1; i < len(args); i++ {
		switch {
		case args[i] == "--home-id":
			if i+1 >= len(args) || !sessionpolicy.ValidHome(args[i+1]) {
				i18n.Sae("gtmux follow: invalid or missing --home-id", "gtmux follow：无效或缺失的 --home-id")
				return 2
			}
			home = args[i+1]
			args = append(args[:i], args[i+2:]...)
			i--
		case strings.HasPrefix(args[i], "--home-id="):
			val := strings.TrimPrefix(args[i], "--home-id=")
			if !sessionpolicy.ValidHome(val) {
				i18n.Sae("gtmux follow: invalid or missing --home-id", "gtmux follow：无效或缺失的 --home-id")
				return 2
			}
			home = val
			args = append(args[:i], args[i+1:]...)
			i--
		}
	}
	next, err := serveSessionFollowAs(id, nil, diag.Caller(), home)
	if err != nil {
		i18n.Sae("gtmux follow: "+err.Error(), "gtmux follow：未找到可确认身份的会话")
		return 1
	}
	writing, jsonOut := false, false
	for i := 1; i < len(args); i++ {
		a := args[i]
		if a == "--json" {
			jsonOut = true
			continue
		}
		if a == "--help" || a == "-h" {
			commandHelp("follow")
			return 0
		}
		if i+1 >= len(args) {
			commandHelp("follow")
			return 2
		}
		i++
		value := args[i]
		if a == "--revision" {
			n, e := strconv.ParseInt(value, 10, 64)
			if e != nil || n < 0 {
				return 2
			}
			next.Revision = n
			continue
		}
		if value != "on" && value != "off" {
			commandHelp("follow")
			return 2
		}
		switch a {
		case "--hq":
			next.HQ = value == "on"
		case "--notify":
			next.Notify = value == "on"
		case "--knowledge":
			next.Knowledge = value == "on"
		default:
			commandHelp("follow")
			return 2
		}
		writing = true
	}
	if writing {
		next, err = serveSessionFollowAs(id, &next, diag.Caller(), home)
	}
	if err != nil {
		i18n.Sae("gtmux follow: "+err.Error(), "gtmux follow：保存失败，请重新读取设置后重试（"+err.Error()+"）")
		return 1
	}
	if jsonOut {
		b, _ := json.Marshal(next)
		fmt.Println(string(b))
	} else {
		onOff := func(v bool) string {
			if v {
				return i18n.Tr("true", "开")
			}
			return i18n.Tr("false", "关")
		}
		fmt.Println(i18n.Tr("HQ follow", "HQ 跟进") + ": " + onOff(next.HQ) + " · " + i18n.Tr("notifications", "通知") + ": " + onOff(next.Notify) + " · " + i18n.Tr("knowledge", "知识沉淀") + ": " + onOff(next.Knowledge))
	}
	return 0
}
