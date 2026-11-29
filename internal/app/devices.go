package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/chenchaoyi/gtmux/internal/i18n"
)

// cmdDevices implements `gtmux devices` — list the phones paired via per-device
// tokens, and revoke one. It talks to the LOCAL running radar (which owns the
// roster in memory); editing the file under a live serve would just get clobbered,
// so management goes through the server so a revoke takes effect immediately.
//
//	gtmux devices                     list paired devices
//	gtmux devices revoke <id>         revoke a device's token (effective now)
//	gtmux devices --push              list devices annotated with their push token
//	gtmux devices --forget-push <sel> drop push tokens (<id> | orphans | all)
//	gtmux devices [--port N]
func cmdDevices(args []string) int {
	port := defaultServePort
	revokeID := ""
	pushMode := false
	forgetSel := ""
	for i := 0; i < len(args); i++ {
		switch a := args[i]; {
		case a == "-h" || a == "--help":
			i18n.Say("usage: gtmux devices [--port N] [--push] [--forget-push <id|orphans|all>]  |  gtmux devices revoke <id>",
				"用法：gtmux devices [--port N] [--push] [--forget-push <id|orphans|all>]  |  gtmux devices revoke <id>")
			return 0
		case a == "--push":
			pushMode = true
		case a == "--forget-push":
			if i+1 < len(args) {
				forgetSel = args[i+1]
				i++
			} else {
				i18n.Sae("gtmux devices --forget-push: missing <id|orphans|all>",
					"gtmux devices --forget-push: 缺少 <id|orphans|all>")
				return 2
			}
		case a == "revoke":
			if i+1 < len(args) {
				revokeID = args[i+1]
				i++
			} else {
				i18n.Sae("gtmux devices revoke: missing <id>", "gtmux devices revoke: 缺少 <id>")
				return 2
			}
		case a == "--port" || a == "-p":
			if i+1 >= len(args) {
				i18n.Sae("gtmux devices: --port needs a port number (1..65535)",
					"gtmux devices: --port 需要端口号（1..65535）")
				return 2
			}
			n, err := strconv.Atoi(args[i+1])
			if err != nil || n <= 0 || n > 65535 {
				i18n.Sae("gtmux devices: invalid --port", "gtmux devices: 无效的 --port")
				return 2
			}
			port = n
			i++
		case strings.HasPrefix(a, "--port="):
			n, err := strconv.Atoi(strings.TrimPrefix(a, "--port="))
			if err != nil || n <= 0 || n > 65535 {
				i18n.Sae("gtmux devices: invalid --port", "gtmux devices: 无效的 --port")
				return 2
			}
			port = n
		default:
			i18n.Sae("gtmux devices: unknown option '"+a+"'", "gtmux devices: 未知选项 '"+a+"'")
			return 2
		}
	}

	base := fmt.Sprintf("http://127.0.0.1:%d", port)
	token := resolveServeToken("")
	if forgetSel != "" {
		return forgetPush(base, token, forgetSel)
	}
	if pushMode {
		return listPush(base, token)
	}
	if revokeID != "" {
		return revokeDevice(base, token, revokeID)
	}
	return listDevices(base, token)
}

// pushTokenRow mirrors GET /api/push/tokens (redacted — prefix only, never the token).
type pushTokenRow struct {
	DeviceID    string   `json:"deviceId"`
	TokenPrefix string   `json:"tokenPrefix"`
	Platform    string   `json:"platform"`
	Env         string   `json:"env"`
	Kinds       []string `json:"kinds"`
	Origin      string   `json:"origin"`
	Paused      bool     `json:"paused"`
}

// listPush renders the roster annotated with each device's push token (env·kinds), then
// the tokens the roster does not show: those registered with this Mac's own token, those
// bound to a device no longer paired (paused; cleared by that id), and UNATTRIBUTED ones
// (paused; cleared with `--forget-push orphans`). A paused token is kept, not sent to.
func listPush(base, token string) int {
	req, _ := http.NewRequest(http.MethodGet, base+"/api/push/tokens", nil)
	authLocal(req, token)
	resp, err := (&http.Client{Timeout: 3 * time.Second}).Do(req)
	if err != nil {
		i18n.Sae("gtmux devices: can't reach the local serve. Start it with `gtmux serve`.",
			"gtmux devices: 连不上本地 serve，先用 `gtmux serve` 启动。")
		return 1
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		i18n.Sae(fmt.Sprintf("gtmux devices: serve returned %d (push tokens are host-only)", resp.StatusCode),
			fmt.Sprintf("gtmux devices: 服务返回 %d（推送 token 仅限本机）", resp.StatusCode))
		return 1
	}
	var out struct {
		Tokens []pushTokenRow `json:"tokens"`
	}
	if json.NewDecoder(resp.Body).Decode(&out) != nil {
		i18n.Sae("gtmux devices: bad response", "gtmux devices: 响应解析失败")
		return 1
	}
	// A device may hold more than one token (a reinstall, a repeat registration), so
	// each device keeps a list: a map of single rows showed only the last one.
	byDevice := map[string][]pushTokenRow{}
	var orphans, own []pushTokenRow
	for _, t := range out.Tokens {
		switch {
		case t.DeviceID != "":
			byDevice[t.DeviceID] = append(byDevice[t.DeviceID], t)
		case t.Origin == "master":
			own = append(own, t)
		default:
			orphans = append(orphans, t)
		}
	}
	devices, ok := fetchDevices(base, token)
	if !ok {
		return 1
	}
	i18n.Say("Push tokens by device:", "各设备的推送 token：")
	if len(devices) == 0 {
		i18n.Say("  (no paired devices)", "  （没有配对设备）")
	}
	for _, d := range devices {
		toks := byDevice[d.ID]
		if len(toks) == 0 {
			fmt.Printf("  %s  %-24s  %s\n", d.ID, deviceDisplayName(d.Name), i18n.Tr("(no push token)", "（无推送 token）"))
			continue
		}
		for i, t := range toks {
			id, name := d.ID, deviceDisplayName(d.Name)
			if i > 0 { // a further token of the same device, under it
				id, name = strings.Repeat(" ", len(d.ID)), ""
			}
			fmt.Printf("  %s  %-24s  %s\n", id, name, pushMark(t))
		}
	}
	if len(own) > 0 {
		fmt.Println()
		i18n.Say(fmt.Sprintf("%d push token(s) registered with this Mac's own token:", len(own)),
			fmt.Sprintf("%d 个用这台 Mac 自己的 token 注册的推送 token：", len(own)))
		for _, t := range own {
			fmt.Printf("  %s…  %s\n", t.TokenPrefix, t.Platform)
		}
	}
	// Bound to a device the roster no longer has: kept, paused, and invisible above.
	paired := map[string]bool{}
	for _, d := range devices {
		paired[d.ID] = true
	}
	var gone []pushTokenRow
	for _, t := range out.Tokens {
		if t.DeviceID != "" && !paired[t.DeviceID] {
			gone = append(gone, t)
		}
	}
	if len(gone) > 0 {
		fmt.Println()
		i18n.Say(fmt.Sprintf("%d push token(s) bound to a device no longer paired, paused:", len(gone)),
			fmt.Sprintf("%d 个绑定在已不再配对的设备上的推送 token，已暂停：", len(gone)))
		for _, t := range gone {
			fmt.Printf("  %s…  %s  %s\n", t.TokenPrefix, t.Platform, t.DeviceID)
		}
		i18n.Say("Clear one:  gtmux devices --forget-push <device-id>", "清除：  gtmux devices --forget-push <设备 id>")
	}
	if len(orphans) > 0 {
		fmt.Println()
		i18n.Say(fmt.Sprintf("%d unattributed push token(s), paused: nothing says who registered them, so nothing is sent to them:", len(orphans)),
			fmt.Sprintf("%d 个无法归属的推送 token，已暂停：记录里看不出是谁注册的，所以不再给它们发送：", len(orphans)))
		for _, t := range orphans {
			fmt.Printf("  %s…  %s\n", t.TokenPrefix, t.Platform)
		}
		i18n.Say("If one is your phone, it resumes once gtmux on the phone registers again: with notifications on for the app and for this Mac, opening gtmux or bringing it to the front does it when this Mac is reachable. Clear the rest:  gtmux devices --forget-push orphans",
			"如果其中有你的手机：在 App 通知和这台 Mac 的通知都开着时，手机上打开 gtmux 或把它切回前台，只要这台 Mac 连得上，它就会重新注册，之后照常推送。其余的清除：  gtmux devices --forget-push orphans")
	}
	return 0
}

// pushMark is one token's state beside its device in the listing.
func pushMark(t pushTokenRow) string {
	if t.Paused {
		return i18n.Tr("push token paused (a share link is not sent pushes)", "推送 token 已暂停（不给分享链接发推送）")
	}
	env := t.Env
	if env == "" {
		env = "?"
	}
	kinds := i18n.Tr("all", "全部")
	if len(t.Kinds) > 0 {
		kinds = strings.Join(t.Kinds, ",")
	}
	return fmt.Sprintf("✓ push %s·%s", env, kinds)
}

// forgetPush drops push tokens by selector: an id → that device's token(s); "orphans" →
// only unattributed tokens (no device id, not the serve's own); "all" → every token. Revoking a device already drops its
// token, so this is mainly for orphans and belt-and-suspenders cleanup.
func forgetPush(base, token, sel string) int {
	payload := map[string]any{}
	switch sel {
	case "orphans":
		payload["orphans"] = true
	case "all":
		payload["all"] = true
	default:
		payload["deviceId"] = sel
	}
	body, _ := json.Marshal(payload)
	req, _ := http.NewRequest(http.MethodPost, base+"/api/push/forget", bytes.NewReader(body))
	authLocal(req, token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := (&http.Client{Timeout: 3 * time.Second}).Do(req)
	if err != nil {
		i18n.Sae("gtmux devices: can't reach the local serve. Start it with `gtmux serve`.",
			"gtmux devices: 连不上本地 serve，先用 `gtmux serve` 启动。")
		return 1
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		i18n.Sae(fmt.Sprintf("gtmux devices: serve returned %d (push tokens are host-only)", resp.StatusCode),
			fmt.Sprintf("gtmux devices: 服务返回 %d（推送 token 仅限本机）", resp.StatusCode))
		return 1
	}
	var out struct {
		Forgotten int `json:"forgotten"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&out)
	i18n.Say(fmt.Sprintf("✓ dropped %d push token(s); those devices stop receiving notifications.", out.Forgotten),
		fmt.Sprintf("✓ 已删除 %d 个推送 token，这些设备不再收到通知。", out.Forgotten))
	return 0
}

// deviceListEntry mirrors the GET /api/devices shape (no tokens). Scope is "" for a
// paired device or "guest" for a share link.
type deviceListEntry struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	EnrolledAt int64  `json:"enrolledAt"`
	LastSeen   int64  `json:"lastSeen"`
	// Platform is what the device IS — "iOS 17.5" (the app's self-reported tag) or
	// "Safari · macOS" (a browser, sniffed from the User-Agent). Absent until the
	// device's first authenticated request after the serve learned to record it.
	Platform string `json:"platform,omitempty"`
	// LastIP is where it last connected from.
	LastIP string `json:"lastIP,omitempty"`
	Scope  string `json:"scope,omitempty"`
	// Per-link guest scope (pair-share-model); absent on owner devices.
	ViewPanes  []string `json:"viewPanes,omitempty"`
	InputPanes []string `json:"inputPanes,omitempty"`
	ExpiresAt  int64    `json:"expiresAt,omitempty"`
}

// fetchDevices GETs the roster (shared by `gtmux devices` and `gtmux pair list`).
func fetchDevices(base, token string) ([]deviceListEntry, bool) {
	req, _ := http.NewRequest(http.MethodGet, base+"/api/devices", nil)
	authLocal(req, token)
	resp, err := (&http.Client{Timeout: 3 * time.Second}).Do(req)
	if err != nil {
		i18n.Sae("gtmux: can't reach the local serve. Start it with `gtmux serve` (or `gtmux tunnel`).",
			"gtmux: 连不上本地 serve，先用 `gtmux serve`（或 `gtmux tunnel`）启动。")
		return nil, false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		i18n.Sae(fmt.Sprintf("gtmux: serve returned %d", resp.StatusCode),
			fmt.Sprintf("gtmux: 服务返回 %d", resp.StatusCode))
		return nil, false
	}
	var out struct {
		Devices []deviceListEntry `json:"devices"`
	}
	if json.NewDecoder(resp.Body).Decode(&out) != nil {
		i18n.Sae("gtmux: bad response", "gtmux: 响应解析失败")
		return nil, false
	}
	return out.Devices, true
}

func listDevices(base, token string) int {
	req, _ := http.NewRequest(http.MethodGet, base+"/api/devices", nil)
	authLocal(req, token)
	resp, err := (&http.Client{Timeout: 3 * time.Second}).Do(req)
	if err != nil {
		i18n.Sae("gtmux devices: can't reach the local radar. Start it with `gtmux serve` (or `gtmux tunnel`).",
			"gtmux devices: 连不上本地雷达，先用 `gtmux serve`（或 `gtmux tunnel`）启动。")
		return 1
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		i18n.Sae(fmt.Sprintf("gtmux devices: radar returned %d", resp.StatusCode),
			fmt.Sprintf("gtmux devices: 雷达返回 %d", resp.StatusCode))
		return 1
	}
	var out struct {
		Devices []deviceListEntry `json:"devices"`
	}
	if json.NewDecoder(resp.Body).Decode(&out) != nil {
		i18n.Sae("gtmux devices: bad response", "gtmux devices: 响应解析失败")
		return 1
	}
	if len(out.Devices) == 0 {
		i18n.Say("No paired devices yet. Pair one with `gtmux pair` (or `gtmux tunnel` for remote access).",
			"还没有配对的设备。用 `gtmux pair` 配一台（远程访问可先跑 `gtmux tunnel`）。")
		return 0
	}
	i18n.Say(fmt.Sprintf("%d paired device(s):", len(out.Devices)),
		fmt.Sprintf("已配对 %d 台设备：", len(out.Devices)))
	for _, d := range out.Devices {
		label := deviceDisplayName(d.Name)
		if d.Platform != "" {
			label += " (" + d.Platform + ")"
		}
		fmt.Printf("  %s  %-30s  %s%s%s\n", d.ID, label, i18n.Tr("paired ", "配对于 "), fmtAgo(d.EnrolledAt), lastSeenSuffix(d.LastSeen))
	}
	i18n.Say("Revoke one:  gtmux devices revoke <id>", "吊销某台：  gtmux devices revoke <id>")
	return 0
}

func revokeDevice(base, token, id string) int {
	// Read the roster BEFORE the revoke: afterwards the entry is gone and the line could
	// only name the id back to the person who typed it.
	what := revokedWhat(base, token, id)
	body, _ := json.Marshal(map[string]string{"id": id})
	req, _ := http.NewRequest(http.MethodPost, base+"/api/devices/revoke", bytes.NewReader(body))
	authLocal(req, token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := (&http.Client{Timeout: 3 * time.Second}).Do(req)
	if err != nil {
		i18n.Sae("gtmux devices: can't reach the local radar. Start it with `gtmux serve`.",
			"gtmux devices: 连不上本地雷达，先用 `gtmux serve` 启动。")
		return 1
	}
	defer resp.Body.Close()
	var out struct {
		Revoked bool `json:"revoked"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&out)
	if !out.Revoked {
		i18n.Sae("No device with id "+id+".", "没有 id 为 "+id+" 的设备。")
		return 1
	}
	i18n.Say("✓ revoked "+what+": its token no longer works.",
		"✓ 已吊销 "+what+"，该 token 即刻失效。")
	return 0
}

// revokedWhat names the device a revoke is about to take out, not only its id. An id is exact
// and says nothing to the person reading the line, and the roster's names are general on
// purpose ("iPad"), so the answer is the name with what separates it from its twin: the
// platform and where it last connected from. Best effort — if the roster cannot be read
// in the moment after the revoke, the id alone still tells the truth.
func revokedWhat(base, token, id string) string {
	devs, ok := fetchDevices(base, token)
	if !ok {
		return id
	}
	return labelForRevoke(devs, id)
}

// labelForRevoke is the naming itself, split out so it is tested without a serve.
func labelForRevoke(devs []deviceListEntry, id string) string {
	for _, d := range devs {
		if d.ID != id {
			continue
		}
		label := deviceDisplayName(d.Name)
		var extra []string
		if d.Platform != "" {
			extra = append(extra, d.Platform)
		}
		if d.LastIP != "" {
			extra = append(extra, d.LastIP)
		}
		if len(extra) > 0 {
			label += " (" + strings.Join(extra, " · ") + ")"
		}
		return label + " · " + id
	}
	return id
}

// fmtAgo renders a unix time as a coarse "Nm/h/d ago" (bilingual-neutral digits).
func fmtAgo(unix int64) string {
	if unix == 0 {
		return "?"
	}
	d := time.Since(time.Unix(unix, 0))
	switch {
	case d < time.Minute:
		return i18n.Tr("just now", "刚刚")
	case d < time.Hour:
		return fmt.Sprintf("%dm %s", int(d.Minutes()), i18n.Tr("ago", "前"))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh %s", int(d.Hours()), i18n.Tr("ago", "前"))
	default:
		return fmt.Sprintf("%dd %s", int(d.Hours()/24), i18n.Tr("ago", "前"))
	}
}

func lastSeenSuffix(unix int64) string {
	if unix == 0 {
		return ""
	}
	return "  ·  " + i18n.Tr("last seen ", "最近活跃 ") + fmtAgo(unix)
}
