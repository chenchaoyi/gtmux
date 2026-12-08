package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"hash/crc32"
	"io"
	"net/http"
	neturl "net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/chenchaoyi/gtmux/internal/diag"
	"github.com/chenchaoyi/gtmux/internal/i18n"
	"github.com/chenchaoyi/gtmux/internal/state"
	chclient "github.com/jpillora/chisel/client"
)

// Self-hosted tunnel backend (`gtmux tunnel --backend self`). Instead of Cloudflare,
// the Mac dials out over 443/WebSocket to the user's OWN VPS + domain —
// indistinguishable from ordinary HTTPS, so it survives networks that DNS-hijack
// Cloudflare's edge (`*.argotunnel.com`). The user runs the server side (chisel +
// a TLS reverse proxy) on their VPS; see deploy/self-tunnel/. Config is manual (own
// server): GTMUX_SELFTUNNEL_URL (https://tunnel.example.com) + GTMUX_SELFTUNNEL_SECRET
// (chisel auth, user:pass).
//
// The tunnel client is the jpillora/chisel LIBRARY run IN-PROCESS — there is NO
// standalone `chisel` binary on disk. That's both simpler (nothing to download/manage)
// and avoids shipping a separate file that endpoint scanners flag as a dual-use
// hacktool: it's just gtmux's own signed binary making an outbound WebSocket. (This
// defeats file/hash signature scanners, not behavioral network monitoring — the
// outbound tunnel must be permitted by your network in the first place.)

const (
	selfTunnelAgentLabel       = "com.gtmux.remotelink"
	legacySelfTunnelAgentLabel = "com.gtmux.selftunnel"
	// Per-device reverse-tunnel port band on the shared VPS. Each Mac derives a
	// STABLE port in [selfPortBase, selfPortBase+selfPortSpan) from its device id, so
	// multiple Macs on the SAME gtmux Direct server never collide on one fixed port
	// (the old fixed 9000 was single-tenant). The VPS reverse proxy routes
	// <base>/p<port>/… → 127.0.0.1:<port>, giving each Mac its own pairing URL.
	// The band stays inside 20000–59999 so the proxy's port matcher can reject a
	// crafted path that would otherwise reach a system service.
	selfPortBase = 20000
	selfPortSpan = 40000
)

// selfTunnelPort is this host's VPS-side reverse-tunnel port: the one the provisioner
// assigned at redeem when there is one, else the one derived from the device id.
//
// The assigned port is authoritative because the server now ALLOWS only it: each device
// account may bind exactly its own port, and two devices whose derived ports collide get
// different ones (openspec/changes/direct-per-device-accounts). A self-hoster's own server
// assigns nothing, and keeps the derived port as before.
func selfTunnelPort() int {
	if p := readSelfTunnelPort(); p >= selfPortBase && p < selfPortBase+selfPortSpan {
		return p
	}
	return selfPortBase + int(crc32.ChecksumIEEE([]byte(resolveDeviceID()))%selfPortSpan)
}

// selfTunnelPairURL turns the tunnel base ("https://tunnel.ccy.dev") into THIS
// device's pairing URL ("https://tunnel.ccy.dev/p<port>") — the path the VPS routes
// to this host's reverse port. The QR/phone use it as the base for every /api call
// (the app just string-concats "/api/…", so the prefix is preserved). The chisel
// DIAL target stays the bare base; only the pairing URL carries the /p<port> path.
func selfTunnelPairURL(base string) string {
	return selfTunnelPairURLPort(base, selfTunnelPort())
}

// selfTunnelPairURLPort is the same for a port already in hand: the address list names
// this host's port on servers it is not connected to, where selfTunnelPort() would be a
// fresh lookup for a number that is the same everywhere.
func selfTunnelPairURLPort(base string, port int) string {
	if base == "" || port == 0 {
		return ""
	}
	return strings.TrimRight(base, "/") + "/p" + strconv.Itoa(port)
}

// removeLegacyChiselBinary deletes the standalone chisel the OLD Direct backend
// downloaded to ~/.local/bin/gtmux-chisel. The client is now in-process, so that
// file is dead weight — and it's the very artifact an endpoint scanner flags. So we
// proactively remove it on any Direct run. Best-effort; a user's own `chisel` on
// PATH is left untouched (we only remove the gtmux-managed copy).
func removeLegacyChiselBinary() {
	_ = os.Remove(filepath.Join(homeDir(), ".local", "bin", "gtmux-chisel"))
}

func selfTunnelAgentPath() string {
	return serviceManager().Path(selfTunnelAgentLabel)
}

func legacySelfTunnelAgentPath() string {
	return serviceManager().Path(legacySelfTunnelAgentLabel)
}

// selfTunnelAgentLabels returns all Direct service labels (current first, then legacy).
func selfTunnelAgentLabels() []string {
	return []string{selfTunnelAgentLabel, legacySelfTunnelAgentLabel}
}

// selfTunnelAgentPaths returns the service file paths for all Direct service labels.
func selfTunnelAgentPaths() []string {
	return []string{selfTunnelAgentPath(), legacySelfTunnelAgentPath()}
}

// installedSelfTunnelAgentLabel returns the installed Direct service label
// (preferring the current label over legacy), or "" when neither exists.
func installedSelfTunnelAgentLabel() string {
	for _, label := range selfTunnelAgentLabels() {
		if fileExists(serviceManager().Path(label)) {
			return label
		}
	}
	return ""
}

// selfTunnelInstalled reports whether any Direct service file (current or legacy) exists.
func selfTunnelInstalled() bool {
	return installedSelfTunnelAgentLabel() != ""
}

// selfTunnelLoaded reports whether any Direct service (current or legacy) is active.
func selfTunnelLoaded() bool {
	for _, label := range selfTunnelAgentLabels() {
		if serviceLoaded(label) {
			return true
		}
	}
	return false
}

// managedServiceLabels lists every gtmux-managed user service label, including legacy Direct.
func managedServiceLabels() []string {
	return []string{serveAgentLabel, tunnelAgentLabel, selfTunnelAgentLabel, legacySelfTunnelAgentLabel}
}

// selfTunnelConfPath is the shared config the CLI reads and the menu-bar writes so
// both agree on the self-hosted server (URL + chisel secret). 0600 (holds the secret).
// Format: `url=…` / `secret=…` lines.
func selfTunnelConfPath() string {
	return filepath.Join(state.ConfigDir(), "selftunnel.conf")
}

// selfTunnelConfig reads the Direct server config from the env, else the shared
// config file (written by `gtmux tunnel --redeem <code>` or by a user who runs their
// OWN server), or explains how to get it and returns ok=false. The config is NEVER
// baked into the binary — Direct is gtmux's paid tunnel, so the server + its chisel
// secret are handed out ONLY on a valid access code (validated server-side), which
// lets the repo stay fully public.
func selfTunnelConfig() (url, secret string, ok bool) {
	url = strings.TrimSpace(os.Getenv("GTMUX_SELFTUNNEL_URL"))
	secret = strings.TrimSpace(os.Getenv("GTMUX_SELFTUNNEL_SECRET"))
	if url == "" || secret == "" {
		fu, fs := readSelfTunnelConf()
		if url == "" {
			url = fu
		}
		if secret == "" {
			secret = fs
		}
	}
	if url == "" || secret == "" {
		i18n.Sae("Direct isn't unlocked on this host. Redeem your access code:  gtmux tunnel --redeem <code>",
			"这台计算机还没解锁 Direct。用你的访问码解锁：  gtmux tunnel --redeem <码>")
		i18n.Sae("  (get an access code: https://ccy.dev/projects/gtmux/direct)",
			"  （获取访问码：https://ccy.dev/projects/gtmux/direct）")
		i18n.Sae("  (or point at your own server via GTMUX_SELFTUNNEL_URL + GTMUX_SELFTUNNEL_SECRET / "+selfTunnelConfPath()+", see deploy/self-tunnel/README.md)",
			"  （或用 GTMUX_SELFTUNNEL_URL + GTMUX_SELFTUNNEL_SECRET / "+selfTunnelConfPath()+" 指向你自己的服务器，见 deploy/self-tunnel/README.md）")
		return "", "", false
	}
	return url, secret, true
}

// writeSelfTunnelConf saves the Direct server config (0600 — it holds the secret) so
// selfTunnelConfig picks it up on the normal path. Written by `--redeem` and by a move,
// with the port the provisioner assigned (0 = none, keep deriving it) and which server
// this host is on ("" = the one server a deployment has when it lists none).
func writeSelfTunnelConf(url, secret string, port int, server string) error {
	p := selfTunnelConfPath()
	if err := state.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	body := "url=" + url + "\nsecret=" + secret + "\n"
	if port > 0 {
		body += "port=" + strconv.Itoa(port) + "\n"
	}
	if server != "" {
		body += "server=" + server + "\n"
	}
	return state.WriteFile(p, []byte(body), 0o600)
}

// readSelfTunnelServer is the server= line: which Direct server this host was last put on.
// "" when the config predates the server list, which is the implicit single server.
func readSelfTunnelServer() string {
	b, err := os.ReadFile(selfTunnelConfPath())
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(b), "\n") {
		if k, v, found := strings.Cut(strings.TrimSpace(line), "="); found && strings.TrimSpace(k) == "server" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// redeemDirectCode validates a paid Direct access code with the control-plane Worker
// and, on success, writes the returned server config to selftunnel.conf — so Direct
// then works via the normal self-tunnel path. The server + its chisel secret are
// NEVER in the binary; the Worker hands them out only for a valid code.
func redeemDirectCode(code, region string) int {
	code = strings.TrimSpace(code)
	if code == "" {
		i18n.Sae("usage: gtmux tunnel --redeem <code>", "用法：gtmux tunnel --redeem <码>")
		return 2
	}
	url, secret, port, server, err := redeemDirect(code, region)
	if err != nil {
		if err == errInvalidCode {
			i18n.Sae("gtmux tunnel: that Direct code is invalid or has been revoked.",
				"gtmux tunnel: 这个 Direct 码无效或已被吊销。")
		} else if err == errCodeFull {
			i18n.Sae("gtmux tunnel: that Direct code is already in use on as many devices as it allows.",
				"gtmux tunnel: 这个 Direct 码已经在它允许的最多台设备上使用了。")
		} else {
			i18n.Sae("gtmux tunnel: couldn't reach the unlock service (network?): "+err.Error(),
				"gtmux tunnel: 连不上解锁服务（网络？）："+err.Error())
		}
		return 1
	}
	if err := writeSelfTunnelConf(url, secret, port, server); err != nil {
		i18n.Sae("gtmux tunnel: "+err.Error(), "gtmux tunnel: "+err.Error())
		return 1
	}
	i18n.Say("✓ Direct unlocked on this host. Turn it on: the menu bar's Anywhere → Direct, or `gtmux tunnel --backend self`.",
		"✓ 这台计算机已解锁 Direct。开启：菜单栏 Anywhere → Direct，或 `gtmux tunnel --backend self`。")
	if server != "" {
		i18n.Say("  Server: "+server+" ("+url+"). Others:  gtmux tunnel --servers",
			"  服务器："+server+"（"+url+"）。还有哪些：  gtmux tunnel --servers")
	}
	return 0
}

// errInvalidCode marks a 403 from the unlock service (bad/revoked code) so the caller
// can say so precisely instead of blaming the network.
var errInvalidCode = fmt.Errorf("invalid or revoked code")

// errCodeFull marks a 409: the code has already minted accounts for as many devices as
// it may (each device has its own account now, so a code is no longer unlimited).
var errCodeFull = fmt.Errorf("code in use on its maximum number of devices")

// redeemDirect POSTs the code to the control-plane Worker's /direct/redeem and returns
// the Direct server config on success: the URL, THIS device's account, and the port it
// may bind. Retries transient network/5xx across the primary + fallback bases (same
// resilience as provisionTunnel).
func redeemDirect(code, region string) (url, secret string, port int, server string, err error) {
	api := tunnelAPI()
	bases := []string{api}
	if fb := tunnelAPIFallback(); fb != "" && fb != api {
		bases = append(bases, fb)
	}
	payload := map[string]string{"code": code, "deviceId": resolveDeviceID()}
	if region != "" {
		payload["region"] = region
	}
	body, _ := json.Marshal(payload)
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		for _, base := range bases {
			req, e := http.NewRequest("POST", strings.TrimRight(base, "/")+"/direct/redeem", bytes.NewReader(body))
			if e != nil {
				lastErr = e
				continue
			}
			req.Header.Set("Content-Type", "application/json")
			res, e := (&http.Client{Timeout: 20 * time.Second}).Do(req)
			if e != nil {
				lastErr = e
				continue // network → retry
			}
			data, _ := io.ReadAll(io.LimitReader(res.Body, 1<<16))
			_ = res.Body.Close()
			if res.StatusCode == 403 {
				return "", "", 0, "", errInvalidCode
			}
			if res.StatusCode == 409 {
				return "", "", 0, "", errCodeFull
			}
			if res.StatusCode != 200 {
				lastErr = fmt.Errorf("HTTP %d", res.StatusCode)
				if res.StatusCode < 500 {
					return "", "", 0, "", lastErr // 4xx won't improve
				}
				continue
			}
			var r struct {
				URL    string `json:"url"`
				Secret string `json:"secret"`
				Port   int    `json:"port"`
				Server string `json:"server"`
			}
			if e := json.Unmarshal(data, &r); e != nil {
				lastErr = e
				continue
			}
			if r.URL == "" || r.Secret == "" {
				return "", "", 0, "", fmt.Errorf("incomplete redeem response")
			}
			return r.URL, r.Secret, r.Port, r.Server, nil
		}
		time.Sleep(time.Duration(attempt+1) * 500 * time.Millisecond)
	}
	return "", "", 0, "", lastErr
}

// readSelfTunnelPort is the port= line of the shared config file, 0 when absent or unreadable.
func readSelfTunnelPort() int {
	b, err := os.ReadFile(selfTunnelConfPath())
	if err != nil {
		return 0
	}
	for _, line := range strings.Split(string(b), "\n") {
		if k, v, found := strings.Cut(strings.TrimSpace(line), "="); found && strings.TrimSpace(k) == "port" {
			n, _ := strconv.Atoi(strings.TrimSpace(v))
			return n
		}
	}
	return 0
}

// readSelfTunnelConf parses url= / secret= from the shared config file ("" when absent).
func readSelfTunnelConf() (url, secret string) {
	b, err := os.ReadFile(selfTunnelConfPath())
	if err != nil {
		return "", ""
	}
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		if k, v, found := strings.Cut(line, "="); found {
			switch strings.TrimSpace(k) {
			case "url":
				url = strings.TrimSpace(v)
			case "secret":
				secret = strings.TrimSpace(v)
			}
		}
	}
	return url, secret
}

// tunnelSelf runs the self-hosted tunnel in the foreground: it ensures chisel, starts
// gtmux serve if needed, dials the user's VPS, and prints the pairing block
// with the user's own domain (the phone pairs to {url, token} exactly as with Cloudflare).
func tunnelSelf(port int, name string, explicitName ...string) int {
	url, secret, ok := selfTunnelConfig()
	if !ok {
		return 2
	}
	removeLegacyChiselBinary() // in-process now — drop the flagged standalone binary
	token, err := startLocalRadar(port, explicitName...)
	if err != nil {
		i18n.Sae("gtmux tunnel: local radar unavailable: "+err.Error(), "gtmux tunnel: 本机雷达未就绪："+err.Error())
		return 1
	}
	pairURL := selfTunnelPairURL(url) // per-device path so multiple Macs don't collide
	writeTunnelURL(pairURL)
	publishTunnelAddresses(pairURL)
	if !serviceInstalled() {
		defer func() { removeTunnelURL(); removeTunnelAddresses() }()
	}
	i18n.Say("Starting your self-hosted tunnel…", "正在启动自建隧道…")
	return runSelfTunnelClient(url, secret, port, func() {
		printTunnelPairing(pairURL, token, name, port, true)
	})
}

// tunnelSelfServiceInstall registers the always-on self-hosted tunnel: a serve
// LaunchAgent (loopback radar) + a chisel LaunchAgent dialing the user's VPS.
func tunnelSelfServiceInstall(port int, name string, yes bool, explicitName ...string) int {
	if !preflightUserServices() {
		return 1
	}
	// Only presence matters here — the remote-link SERVICE re-reads url+secret from
	// selftunnel.conf at run time, so the secret never lands in the plist or `ps`.
	url, _, ok := selfTunnelConfig()
	if !ok {
		return 2
	}
	removeLegacyChiselBinary() // in-process now — drop the flagged standalone binary
	if !yes {
		i18n.Say(i18n.Bold+"Enable the background Direct tunnel?"+i18n.Reset,
			i18n.Bold+"开启后台直连隧道？"+i18n.Reset)
		i18n.Say(i18n.Dim+"  Registers two background services (chisel + gtmux serve). It's a standing"+i18n.Reset,
			i18n.Dim+"  会注册两个后台服务（chisel + gtmux serve）。这是一个持续暴露"+i18n.Reset)
		i18n.Say(i18n.Dim+"  exposure (token-gated). Turn off with `gtmux tunnel --unservice`."+i18n.Reset,
			i18n.Dim+"（有 token 把关）。用 `gtmux tunnel --unservice` 关闭。"+i18n.Reset)
		if !confirmRisky(i18n.Tr("Enable always-on? [y/N] ", "开启 always-on？[y/N] ")) {
			i18n.Say("Skipped.", "已跳过。")
			return 0
		}
	}

	unlock, err := lockRemoteServices()
	if err != nil {
		i18n.Sae("Remote access is being updated; try again shortly.", "远程访问正在更新，请稍后重试。")
		return 1
	}
	defer unlock()
	_ = state.MkdirAll(state.LogsDir(), 0o700) // launchd will not create the capture's directory
	// serve on loopback (the tunnel reaches it locally).
	if err := writeUserService(serveAgentPath(), serveAgentLabel,
		serveServiceArgs("127.0.0.1", port, explicitName...),
		state.CapturePath("serve")); err != nil {
		i18n.Sae("gtmux tunnel: "+err.Error(), "gtmux tunnel: "+err.Error())
		return 1
	}
	// In-process Direct remote-link client as a user service: `gtmux remote-link --port <n>`.
	// The url+secret are read from selftunnel.conf (0600) by that command, so NO
	// secret lands in the plist or `ps` — cleaner than the old chisel-binary agent
	// that carried AUTH in the plist env.
	if err := writeUserService(selfTunnelAgentPath(), selfTunnelAgentLabel,
		[]string{selfPath(), "remote-link", "--port", strconv.Itoa(port)},
		state.CapturePath("tunnel")); err != nil {
		i18n.Sae("gtmux tunnel: "+err.Error(), "gtmux tunnel: "+err.Error())
		return 1
	}
	writeTunnelURL(selfTunnelPairURL(url))

	// Backends are mutually exclusive — retire a Cloudflare tunnel agent AND any
	// legacy com.gtmux.selftunnel agent so switching or reinstalling never leaves
	// duplicate tunnel agents fighting for serve.
	for _, stale := range []string{tunnelAgentPath(), legacySelfTunnelAgentPath()} {
		if fileExists(stale) {
			if err := removeUserServices(stale); err != nil {
				i18n.Sae(err.Error(), err.Error())
				return 1
			}
		}
	}
	if err := stopUserServices(serveAgentPath(), selfTunnelAgentPath()); err != nil {
		i18n.Sae(err.Error(), err.Error())
		return 1
	}
	if err := userService("load", serveAgentPath()); err != nil {
		i18n.Sae("gtmux tunnel: start server service: "+err.Error(), "gtmux tunnel: 启动服务失败："+err.Error())
		return 1
	}
	if err := userService("load", selfTunnelAgentPath()); err != nil {
		i18n.Sae("gtmux tunnel: start Direct service: "+err.Error(), "gtmux tunnel: 启动 Direct 服务失败："+err.Error())
		return 1
	}
	printServicePersistence()
	printPairingBlock(selfTunnelPairURL(url), resolveServeToken(""), name, port)
	i18n.Say(i18n.Dim+"Always-on (self-hosted) enabled. Turn off: `gtmux tunnel --unservice`."+i18n.Reset,
		i18n.Dim+"Always-on（自建）已开启。关闭：`gtmux tunnel --unservice`。"+i18n.Reset)
	return 0
}

// cmdSelfTunnelClient runs the in-process Direct remote-link client — the user
// service's ProgramArguments (`gtmux remote-link --port <n>`, or legacy `tunnel-client`).
// It reads the server URL + secret from selftunnel.conf (never argv/env), so no secret is
// exposed in the plist or `ps`. Blocks; chisel reconnects on drops and launchd
// restarts it on exit.
func cmdSelfTunnelClient(args []string) int {
	diag.SetProcess("tunnel", "system")
	port := defaultServePort
	for i := 0; i < len(args); i++ {
		if args[i] == "--port" && i+1 < len(args) {
			if p, err := strconv.Atoi(args[i+1]); err == nil {
				port = p
			}
			i++
		}
	}
	url, secret, ok := selfTunnelConfig()
	if !ok {
		return 1
	}
	// Where else this host can be found, for a phone whose saved address stops answering
	// after a move. Asking the provisioner costs one request at start, and failing to
	// reach it just leaves the list at today's single address.
	publishTunnelAddresses(selfTunnelPairURL(url))
	return runSelfTunnelClient(url, secret, port, nil)
}

// runSelfTunnelClient dials the user's VPS over 443/WebSocket with the jpillora/chisel
// client run IN-PROCESS (no standalone binary), reverse-forwarding this device's own
// VPS port → the local serve. onReady (nil for the launchd service) fires once the
// tunnel is confirmed live end-to-end. Blocks until the client stops.
func runSelfTunnelClient(server, secret string, port int, onReady func()) int {
	diag.RegisterSecret(secret)
	// Ask once whether the server still accepts this account before handing it to a client
	// that would retry a refusal forever in silence (see directAccountRefused).
	if directAccountRefused(context.Background(), server, secret) {
		host := server
		if u, err := neturl.Parse(server); err == nil && u.Host != "" {
			host = u.Host
		}
		newTunnelReporter("direct", host, selfTunnelPairURL(server)).report(false,
			"the Direct server refused this host's account: redeem your code again")
		i18n.Sae("gtmux tunnel: the Direct server no longer accepts this host's account (the code was revoked, or its account replaced).",
			"gtmux tunnel: Direct 服务器不再接受这台计算机的账号（码被吊销了，或者账号被替换了）。")
		i18n.Sae("  Redeem your code again:  gtmux tunnel --redeem <code>   (your own server: check GTMUX_SELFTUNNEL_SECRET / "+selfTunnelConfPath()+")",
			"  用你的码重新兑换一次：  gtmux tunnel --redeem <码>   （自己的服务器：检查 GTMUX_SELFTUNNEL_SECRET / "+selfTunnelConfPath()+"）")
		return 1
	}
	remote := fmt.Sprintf("R:127.0.0.1:%d:localhost:%d", selfTunnelPort(), port)
	cl, err := chclient.NewClient(&chclient.Config{
		Server:        server,
		Auth:          secret, // "user:pass" — kept out of argv/ps (it's a field, not a flag)
		KeepAlive:     25 * time.Second,
		MaxRetryCount: -1, // unlimited — chisel's own CLI default; keep reconnecting on drops
		Remotes:       []string{remote},
	})
	if err != nil {
		i18n.Sae("gtmux tunnel: "+err.Error(), "gtmux tunnel: "+err.Error())
		return 1
	}
	// chisel logs to stderr; keep it quiet unless debugging (mirrors the old filter).
	cl.Logger.Info = os.Getenv("GTMUX_TUNNEL_DEBUG") != ""

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	sigc := make(chan os.Signal, 1)
	signal.Notify(sigc, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sigc)
	go func() {
		if _, ok := <-sigc; ok {
			cancel() // Ctrl-C / SIGTERM → graceful teardown
		}
	}()

	if err := cl.Start(ctx); err != nil {
		diag.For("tunnel").Error("tunnel.start.failed", "the Direct tunnel client could not start", "error", err)
		i18n.Sae("gtmux tunnel: failed to start the tunnel client: "+err.Error(),
			"gtmux tunnel: 启动隧道客户端失败："+err.Error())
		return 1
	}
	// status/tunnel.json for as long as the client runs; a graceful stop removes it, so
	// remote access switched off never reads as "the tunnel is down".
	rep := watchSelfTunnel(ctx, server)
	defer func() {
		if ctx.Err() != nil {
			_ = os.Remove(diag.StatusPath("tunnel"))
		}
	}()
	// Signal readiness by probing the pairing URL end-to-end (Mac → VPS → reverse
	// tunnel → local serve) rather than chisel's WS-only "Connected" — this confirms
	// the exact path the phone will use.
	if onReady != nil {
		go waitSelfTunnelReady(ctx, selfTunnelPairURL(server), onReady)
	}
	if err := cl.Wait(); err != nil && ctx.Err() == nil {
		rep.report(false, "the tunnel client exited: "+err.Error())
		i18n.Sae("gtmux tunnel: the tunnel client exited: "+err.Error(),
			"gtmux tunnel: 隧道客户端退出："+err.Error())
		return 1
	}
	return 0
}

// waitSelfTunnelReady polls the pairing URL's unauthenticated /api/health until it
// answers (the full Mac→VPS→tunnel→serve path is live), then fires onReady. Falls
// back to firing after a bounded wait so a slow/blocked probe never hides the pairing.
func waitSelfTunnelReady(ctx context.Context, pairURL string, onReady func()) {
	hc := &http.Client{Timeout: 4 * time.Second}
	url := strings.TrimRight(pairURL, "/") + "/api/health"
	deadline := time.Now().Add(30 * time.Second)
	for {
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if resp, err := hc.Do(req); err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				onReady()
				return
			}
		}
		if time.Now().After(deadline) {
			onReady() // don't hide the pairing block; the tunnel usually settles shortly
			return
		}
		select {
		case <-time.After(700 * time.Millisecond):
		case <-ctx.Done():
			return
		}
	}
}
