package app

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/chenchaoyi/gtmux/internal/diag"
	"github.com/chenchaoyi/gtmux/internal/i18n"
	"github.com/chenchaoyi/gtmux/internal/releasefeed"
	"github.com/chenchaoyi/gtmux/internal/state"
)

// updateCheckJSON is the `gtmux update --check --json` payload the menu-bar app
// reads to decide whether to surface a "new version available" prompt.
type updateCheckJSON struct {
	Current   string `json:"current"`
	Latest    string `json:"latest"`
	Update    bool   `json:"update"`
	Error     string `json:"error,omitempty"`
	Source    string `json:"source,omitempty"`
	Warning   string `json:"warning,omitempty"`
	CLIUpdate bool   `json:"cli_update"`
	AppUpdate bool   `json:"app_update"`
}

// updateCheckPayload builds the --json result. `update` is true when `latest` is newer
// than EITHER the CLI (`cur`) OR the installed menu-bar app (`app`, "" when absent) — so a
// STALE app still surfaces the prompt even when the CLI is already current. Without this,
// a CLI-ahead-of-app machine reported "no update" and the app could never escape being
// behind (the reported version-inconsistency loop). An empty latest means the release API
// was unreachable (`error` set, `update` stays false so the app never prompts on failure).
func updateCheckPayload(cur, app, latest string) updateCheckJSON {
	cliBehind, appBehind := newerRelease(latest, cur), app != "" && newerRelease(latest, app)
	out := updateCheckJSON{Current: cur, Latest: latest, Update: cliBehind || appBehind, CLIUpdate: cliBehind, AppUpdate: appBehind}
	if latest == "" {
		out.Error = "couldn't reach the release API"
	} else if !out.Update && (!comparableRelease(cur) || (app != "" && !comparableRelease(app))) {
		out.Error = "installed component version is unknown; automatic replacement skipped"
	}
	return out
}

// installedAppVersion reads the on-disk menu-bar bundle's CFBundleShortVersionString
// (~/Applications preferred, /Applications fallback — where install.sh and the Homebrew
// cask put Gtmux.app). "" if no app / unreadable / not macOS. Read from the plist, not any
// in-memory value, so it reflects the ACTUAL installed app — the input that lets
// `gtmux update` refresh a stale app while the CLI is already current.
func installedAppVersion() string {
	if runtime.GOOS != "darwin" {
		return ""
	}
	for _, app := range installedAppCandidates(state.Home(), "/Applications/Gtmux.app") {
		if v := appBundleVersion(app); v != "" {
			return v
		}
	}
	return ""
}

// An existing bundle with unreadable metadata is unknown, not an absent app that
// the updater may install over. Keep doctor's historical version reader unchanged.
func installedAppUpdateVersion() string {
	if runtime.GOOS != "darwin" {
		return ""
	}
	return appVersionForUpdate(installedAppCandidates(state.Home(), "/Applications/Gtmux.app"))
}

func appVersionForUpdate(candidates []string) string {
	if len(candidates) == 0 {
		return ""
	}
	// Version lookup must follow the same first-bundle choice as replacement.
	// Falling back to another bundle could overwrite an unknown/newer first one.
	if v := appBundleVersion(candidates[0]); v != "" {
		return v
	}
	return "unknown"
}

func appBundleVersion(app string) string {
	plist := filepath.Join(app, "Contents", "Info.plist")
	out, err := exec.Command("/usr/libexec/PlistBuddy", "-c", "Print :CFBundleShortVersionString", plist).Output()
	if err != nil {
		return ""
	}
	return strings.TrimPrefix(strings.TrimSpace(string(out)), "v")
}

// installedAppCandidates is the single install-location check shared by doctor,
// doctor --fix, and update. Homebrew uses /Applications; the standalone installer
// usually uses ~/Applications. A bundle without Info.plist is incomplete.
func installedAppCandidates(home, systemPath string) []string {
	paths := []string{filepath.Join(home, "Applications", "Gtmux.app"), systemPath}
	var found []string
	for _, path := range paths {
		if fi, err := os.Stat(filepath.Join(path, "Contents", "Info.plist")); err == nil && !fi.IsDir() {
			found = append(found, path)
		}
	}
	return found
}

// cmdUpdate implements `gtmux update` — self-update to the latest release by
// downloading release assets and verifying the CLI against GitHub checksums.
// Mirrors may supply CLI bytes, but never checksums, scripts, or the menu-bar app.
// `--check` only reports; `--cli-only` skips the app. Updating in place is safe:
// the updater atomic-swaps the binary, and a running executable keeps its inode.
func cmdUpdate(args []string) int {
	checkOnly, cliOnly, jsonOut := false, false, false
	for _, a := range args {
		switch a {
		case "-h", "--help":
			i18n.Say("usage: gtmux update [--check [--json]] [--cli-only]",
				"用法：gtmux update [--check [--json]] [--cli-only]")
			i18n.Say("  Update gtmux (CLI + menu-bar app) to the latest release.",
				"  把 gtmux（CLI + 菜单栏 app）更新到最新版。")
			i18n.Say("  --check: only report if a newer version exists. --cli-only: skip the app.",
				"  --check：只检查有无新版。--cli-only：只更新 CLI，不动 app。")
			i18n.Say("  --json: with --check, print {current,latest,update} as JSON (for the app).",
				"  --json：配合 --check，以 JSON 输出 {current,latest,update}（供 app 调用）。")
			return 0
		case "--check":
			checkOnly = true
		case "--json":
			jsonOut = true
			checkOnly = true // JSON is a machine-readable check; never installs
		case "--cli-only":
			cliOnly = true
		default:
			i18n.Sae("gtmux update: unknown option '"+a+"'", "gtmux update: 未知选项 '"+a+"'")
			return 2
		}
	}

	return performUpdate(checkOnly, cliOnly, jsonOut, updateOperations{
		current: Version, appVersion: installedAppUpdateVersion, latest: fetchLatestRelease,
		install: runReleaseInstaller, changes: printWhatChanged,
		doctor:       func() { postUpdateDoctor(installedCLIPath(), 90*time.Second) },
		dependencies: updateInstalledCloudflared,
	})
}

// Keep the command's decision/output path testable without network or installation.
type updateOperations struct {
	current      string
	appVersion   func() string
	latest       func() latestRelease
	install      func(bool, string) (releaseInstallResult, int)
	changes      func(string, string)
	doctor       func()
	dependencies func() int
}

func performUpdate(checkOnly, cliOnly, jsonOut bool, ops updateOperations) int {
	cur := strings.TrimPrefix(ops.current, "v")
	release := ops.latest()
	latest := strings.TrimPrefix(release.Tag, "v")
	appV := ""
	if !cliOnly && os.Getenv("GTMUX_NO_APP") == "" {
		appV = ops.appVersion()
	}
	payload := updateCheckPayload(cur, appV, latest)
	payload.Source = release.Source
	if release.Source == "invalid-signature" {
		payload.Error = "official release signature verification failed"
	}
	if release.Source == "jsdelivr" {
		payload.Warning = "cached release index may be behind GitHub"
		// Older consumers already treat an error without an update as an
		// inconclusive check, rather than claiming the installation is current.
		if !payload.Update {
			payload.Error = payload.Warning
		}
	}
	if jsonOut {
		b, _ := json.Marshal(payload)
		fmt.Println(string(b))
		return 0
	}
	if release.Source == "invalid-signature" {
		i18n.Sae("gtmux update: official release signature verification failed; stopped.", "gtmux update: 官方发布签名校验失败，已停止。")
		return 1
	}
	pinned := !checkOnly && os.Getenv("GTMUX_VERSION") != ""
	if latest == "" && !pinned {
		i18n.Sae("gtmux update: couldn't resolve a stable release from the release API.",
			"gtmux update: 无法从发布接口确定稳定版本。")
		return 1
	}
	if payload.Warning != "" {
		i18n.Sae("GitHub latest is unavailable; the cached release index may be behind.",
			"无法确认 GitHub 最新版，缓存版本索引可能落后。")
	}
	// GTMUX_VERSION is the existing explicit install pin, including downgrades.
	// Checks always describe the discovered release, never the installation pin.
	if !payload.Update && !pinned {
		i18n.Say("No newer comparable release found (CLI "+cur+", release "+latest+").",
			"未发现可比较的更新版本（CLI "+cur+"，发布版本 "+latest+"）。")
		if !checkOnly && !cliOnly && ops.dependencies != nil {
			return ops.dependencies()
		}
		return 0
	}
	if checkOnly {
		i18n.Say("update available: "+latest+"  (run `gtmux update`)",
			"有可更新版本："+latest+"  （运行 `gtmux update`）")
		return 0
	}
	if pinned {
		latest = strings.TrimPrefix(os.Getenv("GTMUX_VERSION"), "v")
	}
	i18n.Say("Updating selected components to "+latest+" …", "正在将需要更新的组件更新到 "+latest+" …")
	result, rc := ops.install(cliOnly, release.Tag)
	if rc == 0 && !cliOnly && ops.dependencies != nil {
		rc = ops.dependencies()
	}
	diag.DidRC("act.update", "gtmux", rc, "update components",
		"from", cur, "to", latest, "cliOnly", cliOnly)
	if result.CLIInstalled || result.AppInstalled {
		from := cur
		if result.AppInstalled && (!result.CLIInstalled || newerRelease(cur, appV)) {
			from = appV
		}
		ops.changes(from, latest)
		if result.CLIInstalled && os.Getenv("GTMUX_ACTOR") != "menubar" {
			ops.doctor()
		}
	}
	return rc
}

// Automatic updates only select stable triples (optional build metadata). Unknown
// installed versions are left alone. For prerelease/dev builds, compare the numeric
// baseline conservatively: the same stable triple must not replace a newer local build.
func newerRelease(target, current string) bool {
	target = strings.TrimSpace(target)
	current = strings.TrimSpace(current)
	if !releaseTagPattern.MatchString(target) || !releaseTagPattern.MatchString(current) || strings.Contains(strings.SplitN(target, "+", 2)[0], "-") {
		return false
	}
	t, tok := parseSemver(target)
	c, cok := parseSemver(current)
	return tok && cok && compareSemver(t, c) > 0
}

func comparableRelease(version string) bool {
	_, ok := parseSemver(version)
	return ok && releaseTagPattern.MatchString(strings.TrimSpace(version))
}

// printWhatChanged summarises the versions just crossed. Best-effort and SILENT on
// failure: this runs after a SUCCESSFUL install, so an error here would be noise about a
// cosmetic step — and worse, would read as though the update itself had gone wrong.
func printWhatChanged(from, to string) {
	if to == "" {
		return
	}
	entries := changesBetween(fetchReleases(), from, to)
	lines, omitted := flatten(entries, changelogMax)
	if len(lines) == 0 {
		return
	}
	fmt.Println()
	i18n.Say(i18n.Bold+"  What changed"+i18n.Reset, i18n.Bold+"  本次更新"+i18n.Reset)
	for _, l := range lines {
		fmt.Println("    · " + l)
	}
	if omitted > 0 {
		i18n.Say(i18n.Dim+"    +"+strconv.Itoa(omitted)+" more (gtmux whatsnew)"+i18n.Reset,
			i18n.Dim+"    还有 "+strconv.Itoa(omitted)+" 条（gtmux whatsnew）"+i18n.Reset)
	}
}

// runInstaller installs release assets using local code. Remote scripts are never
// fetched or executed. Shared by update, install app, and doctor --fix.
const partialUpdateExit = 3

func runInstaller(cliOnly bool, version string) int {
	_, rc := runReleaseInstaller(cliOnly, version)
	return rc
}

func runReleaseInstaller(cliOnly bool, version string) (releaseInstallResult, int) {
	installer, err := newReleaseInstaller(cliOnly, version)
	var result releaseInstallResult
	if err == nil {
		result, err = installer.install()
	}
	if result.CLIInstalled {
		restartServeAgents()
	}
	return result, reportReleaseInstall(result, err)
}

func reportReleaseInstall(result releaseInstallResult, err error) int {
	if err != nil {
		i18n.Sae("gtmux: update failed: "+err.Error(), "gtmux: 更新失败："+err.Error())
		return 1
	}
	if result.AppError != nil {
		cli := "CLI unchanged"
		cliZH := "CLI 未变更"
		if result.CLIInstalled {
			cli = "CLI installed"
			cliZH = "CLI 已安装"
		}
		app := "menu-bar app not installed"
		appZH := "菜单栏 app 未安装"
		if result.AppInstalled {
			app = "menu-bar app installed, activation failed"
			appZH = "菜单栏 app 已安装，激活失败"
		}
		next := "retry `gtmux update` (or `gtmux install app` if absent)"
		nextZH := "重试 `gtmux update`（未装 App 时用 `gtmux install app`）"
		if result.AppInstalled {
			next = "run `gtmux app` from a desktop session; check the app's login setting"
			nextZH = "请在桌面会话运行 `gtmux app`，并检查 App 登录启动设置"
		}
		i18n.Sae("gtmux: "+cli+"; "+app+"; "+next+": "+result.AppError.Error(),
			"gtmux: "+cliZH+"；"+appZH+"；"+nextZH+"："+result.AppError.Error())
		return partialUpdateExit
	}
	return 0
}

// restartServeAgents re-execs the long-running user services that run the gtmux binary, so
// a freshly installed one takes effect immediately: serve, and the Direct remote-link client.
// It also smoothly migrates legacy com.gtmux.selftunnel (or a com.gtmux.remotelink service
// still invoking tunnel-client) to com.gtmux.remotelink with `remote-link --port <n>`,
// preserving the configured port, valid executable path, and active/inactive state.
// The platform service adapter bounds every manager call; inactive services are not started.
func restartServeAgents() {
	if serviceLoaded(serveAgentLabel) {
		restartUserServiceWithLog(serveAgentLabel)
	}
	restartOrMigrateDirectAgent()
}

func restartUserServiceWithLog(label string) {
	if err := serviceManager().Restart(label); err != nil {
		i18n.Sae("Could not restart "+label+". Restart it manually to use the update.", "未能重启 "+label+"，请手动重启后使用新版。")
	} else {
		i18n.Say("Restarted "+label+" with the updated binary.", "已使用新版重启 "+label+"。")
	}
}

func restartOrMigrateDirectAgent() {
	newPath := selfTunnelAgentPath()
	legacyPath := legacySelfTunnelAgentPath()
	newExists := fileExists(newPath)
	legacyExists := fileExists(legacyPath)
	newLoaded := serviceLoaded(selfTunnelAgentLabel)
	legacyLoaded := serviceLoaded(legacySelfTunnelAgentLabel)
	if !newExists && !legacyExists && !newLoaded && !legacyLoaded {
		return
	}

	var newData, legacyData []byte
	var newExec, newSubcmd string
	var newPort int
	if newExists {
		if b, err := os.ReadFile(newPath); err == nil {
			newData = b
			newExec, newSubcmd, newPort = parseDirectServiceArgs(b)
		}
	}
	var legacyExec string
	var legacyPort int
	if legacyExists {
		if b, err := os.ReadFile(legacyPath); err == nil {
			legacyData = b
			legacyExec, _, legacyPort = parseDirectServiceArgs(b)
		}
	}

	migratingLegacy := legacyExists || legacyLoaded
	refreshingSubcmd := !migratingLegacy && newExists && newSubcmd == "tunnel-client"
	if !migratingLegacy && !refreshingSubcmd {
		if newLoaded {
			restartUserServiceWithLog(selfTunnelAgentLabel)
		}
		return
	}

	unlock, err := lockRemoteServices()
	if err != nil {
		i18n.Sae("Skipped Direct service migration while remote services are busy; restarting active service.",
			"远程服务正在更新，暂缓 Direct 服务迁移，先重启当前运行中的服务。")
		for _, label := range selfTunnelAgentLabels() {
			if serviceLoaded(label) {
				restartUserServiceWithLog(label)
			}
		}
		return
	}
	defer unlock()

	wasLoaded := newLoaded || legacyLoaded
	execCandidate := legacyExec
	port := legacyPort
	if newExists {
		if newExec != "" {
			execCandidate = newExec
		}
		if validServicePort(newPort) {
			port = newPort
		}
	}
	if !validServicePort(port) {
		port = defaultServePort
	}
	bin := resolveDirectServiceExecutable(execCandidate)

	_ = state.MkdirAll(state.LogsDir(), 0o700)
	args := []string{bin, "remote-link", "--port", strconv.Itoa(port)}
	if err := writeUserService(newPath, selfTunnelAgentLabel, args, state.CapturePath("tunnel")); err != nil {
		i18n.Sae("Could not write "+selfTunnelAgentLabel+" during migration: "+err.Error(),
			"迁移期间未能写入 "+selfTunnelAgentLabel+"："+err.Error())
		if legacyLoaded {
			restartUserServiceWithLog(legacySelfTunnelAgentLabel)
		} else if newLoaded {
			restartUserServiceWithLog(selfTunnelAgentLabel)
		}
		return
	}

	if migratingLegacy {
		if newLoaded {
			if err := userService("unload", newPath); err != nil {
				i18n.Sae("Could not stop existing "+selfTunnelAgentLabel+" during migration: "+err.Error(),
					"迁移期间未能停止已有 "+selfTunnelAgentLabel+"："+err.Error())
				restoreServiceFile(newPath, newExists, newData)
				return
			}
		}
		if legacyLoaded {
			if err := userService("unload", legacyPath); err != nil {
				i18n.Sae("Could not unload "+legacySelfTunnelAgentLabel+" during migration: "+err.Error(),
					"迁移期间未能卸载 "+legacySelfTunnelAgentLabel+"："+err.Error())
				restoreServiceFile(newPath, newExists, newData)
				return
			}
		} else if legacyExists {
			_ = userService("unload", legacyPath)
		}
		if legacyExists {
			if err := os.Remove(legacyPath); err != nil && !os.IsNotExist(err) {
				i18n.Sae("Could not remove "+legacySelfTunnelAgentLabel+" during migration: "+err.Error(),
					"迁移期间未能移除 "+legacySelfTunnelAgentLabel+"："+err.Error())
				restoreServiceFile(newPath, newExists, newData)
				if legacyLoaded {
					_ = userService("load", legacyPath)
				}
				return
			}
		}
		if wasLoaded {
			if err := userService("load", newPath); err != nil {
				i18n.Sae("Could not start "+selfTunnelAgentLabel+" after migration: "+err.Error(),
					"迁移后未能启动 "+selfTunnelAgentLabel+"："+err.Error())
				restoreServiceFile(newPath, newExists, newData)
				if legacyExists && len(legacyData) > 0 {
					if state.WriteFile(legacyPath, legacyData, 0o600) == nil && legacyLoaded {
						_ = userService("load", legacyPath)
					}
				}
				return
			}
		}
		i18n.Say("Migrated "+legacySelfTunnelAgentLabel+" → "+selfTunnelAgentLabel+" (remote-link).",
			"已将 "+legacySelfTunnelAgentLabel+" 平滑迁移为 "+selfTunnelAgentLabel+"（remote-link）。")
		return
	}

	if wasLoaded {
		if err := userService("unload", newPath); err != nil {
			i18n.Sae("Could not stop "+selfTunnelAgentLabel+" to apply remote-link update: "+err.Error(),
				"未能停止 "+selfTunnelAgentLabel+" 以应用 remote-link 更新："+err.Error())
			restoreServiceFile(newPath, newExists, newData)
			return
		}
		if err := userService("load", newPath); err != nil {
			i18n.Sae("Could not start "+selfTunnelAgentLabel+" after remote-link update: "+err.Error(),
				"更新为 remote-link 后未能启动 "+selfTunnelAgentLabel+"："+err.Error())
			restoreServiceFile(newPath, newExists, newData)
			_ = userService("load", newPath)
			return
		}
		i18n.Say("Updated "+selfTunnelAgentLabel+" to use remote-link and restarted.",
			"已将 "+selfTunnelAgentLabel+" 更新为 remote-link 并重启。")
		return
	}
	i18n.Say("Updated "+selfTunnelAgentLabel+" to use remote-link.",
		"已将 "+selfTunnelAgentLabel+" 更新为 remote-link。")
}

func restoreServiceFile(path string, existed bool, prev []byte) {
	if !existed {
		_ = os.Remove(path)
		return
	}
	if len(prev) > 0 {
		_ = state.WriteFile(path, prev, 0o600)
	}
}

func validServicePort(p int) bool {
	return p >= 1 && p <= 65535
}

func resolveDirectServiceExecutable(existing string) string {
	if existing != "" && filepath.IsAbs(existing) && filepath.Clean(existing) == existing && filepath.Base(existing) == "gtmux" {
		if st, err := os.Stat(existing); err == nil && st.Mode().IsRegular() && st.Mode().Perm()&0o111 != 0 {
			return existing
		}
	}
	return selfPath()
}

// parseDirectServiceArgs extracts executable, subcommand, and --port from either a
// macOS launchd plist or a Linux systemd user unit.
func parseDirectServiceArgs(data []byte) (execPath, subcmd string, port int) {
	args := parsePlistProgramArguments(data)
	if len(args) == 0 {
		args = parseSystemdExecStartArgs(data)
	}
	if len(args) > 0 {
		execPath = args[0]
	}
	if len(args) > 1 {
		subcmd = args[1]
	}
	for i := 1; i < len(args); i++ {
		if args[i] == "--port" && i+1 < len(args) {
			if p, err := strconv.Atoi(args[i+1]); err == nil && validServicePort(p) {
				port = p
			}
			break
		}
		if raw, ok := strings.CutPrefix(args[i], "--port="); ok {
			if p, err := strconv.Atoi(raw); err == nil && validServicePort(p) {
				port = p
			}
			break
		}
	}
	return execPath, subcmd, port
}

func parsePlistProgramArguments(data []byte) []string {
	dec := xml.NewDecoder(bytes.NewReader(data))
	key := ""
	inArgs := false
	var args []string
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch node := tok.(type) {
		case xml.StartElement:
			switch node.Name.Local {
			case "key":
				if dec.DecodeElement(&key, &node) != nil {
					return nil
				}
			case "array":
				if key == "ProgramArguments" {
					inArgs = true
				}
			case "string":
				if inArgs {
					var v string
					if dec.DecodeElement(&v, &node) != nil {
						return nil
					}
					args = append(args, v)
				}
			}
		case xml.EndElement:
			if node.Name.Local == "array" && inArgs {
				return args
			}
		}
	}
	return nil
}

func parseSystemdExecStartArgs(data []byte) []string {
	text := string(data)
	firstLine, _, _ := strings.Cut(text, "\n")
	if encoded, ok := strings.CutPrefix(strings.TrimSpace(firstLine), "# gtmux-spec: "); ok {
		if raw, err := base64.StdEncoding.DecodeString(encoded); err == nil {
			var spec struct {
				Args []string `json:"Args"`
			}
			if json.Unmarshal(raw, &spec) == nil && len(spec.Args) > 0 {
				return spec.Args
			}
		}
	}
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		val, ok := strings.CutPrefix(line, "ExecStart=")
		if !ok {
			continue
		}
		val = strings.TrimLeft(strings.TrimSpace(val), ":@-!+")
		if args := splitSystemdArgs(val); len(args) > 0 {
			return args
		}
	}
	return nil
}

func splitSystemdArgs(s string) []string {
	var args []string
	var cur strings.Builder
	inToken := false
	inQuote := false
	escaped := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if escaped {
			cur.WriteByte(c)
			escaped = false
			inToken = true
			continue
		}
		if c == '\\' {
			escaped = true
			inToken = true
			continue
		}
		if c == '"' {
			inQuote = !inQuote
			inToken = true
			continue
		}
		if !inQuote && (c == ' ' || c == '\t') {
			if inToken {
				args = append(args, strings.ReplaceAll(cur.String(), "%%", "%"))
				cur.Reset()
				inToken = false
			}
			continue
		}
		cur.WriteByte(c)
		inToken = true
	}
	if inToken {
		args = append(args, strings.ReplaceAll(cur.String(), "%%", "%"))
	}
	return args
}

// runBounded runs an external command with a hard timeout, returning a non-nil error
// if it fails OR exceeds the deadline (the process is killed). Used for best-effort
// maintenance calls that must never hang an interactive command.
func runBounded(timeout time.Duration, name string, args ...string) error {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	return exec.CommandContext(ctx, name, args...).Run()
}

// Release lookup authenticates official mirror metadata first. Network failures
// retain the API, official latest redirect and cached index; invalid signatures stop.
type latestRelease struct{ Tag, Source string }

func fetchLatestTag() string { return fetchLatestRelease().Tag }

func fetchLatestRelease() latestRelease {
	if officialMirrorEnabled(os.Getenv("GTMUX_REPO"), os.Getenv("GTMUX_INSTALL_MIRROR")) {
		if m, err := releasefeed.Fetch(context.Background(), nil, ""); err == nil {
			return latestRelease{"v" + m.Version, "official-mirror"}
		} else if errors.Is(err, releasefeed.ErrInvalid) {
			return latestRelease{Source: "invalid-signature"}
		}
	}
	return resolveLatestRelease(httpGetBytes, fetchLatestReleaseLink)
}

func officialMirrorEnabled(repo, mirror string) bool {
	return (repo == "" || repo == "chenchaoyi/gtmux") && (mirror == "" || mirror == "auto")
}

func resolveLatestRelease(get func(string, time.Duration) []byte, latestLink func() string) latestRelease {
	if b := get("https://api.github.com/repos/chenchaoyi/gtmux/releases/latest", 10*time.Second); b != nil {
		if tag := parseTagName(string(b)); newerRelease(tag, "0.0.0") {
			return latestRelease{tag, "github"}
		}
	}
	if tag := latestLink(); newerRelease(tag, "0.0.0") {
		return latestRelease{tag, "github-latest"}
	}
	if b := get("https://data.jsdelivr.com/v1/packages/gh/chenchaoyi/gtmux", 10*time.Second); b != nil {
		if tag := parseJsdelivrLatest(string(b)); tag != "" {
			return latestRelease{tag, "jsdelivr"}
		}
	}
	return latestRelease{}
}

// Read only the first response from the official endpoint. Never follow a
// redirect supplied by a response, or infer a release from arbitrary page HTML.
func fetchLatestReleaseLink() string {
	client := &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	req, err := http.NewRequest(http.MethodHead, "https://github.com/chenchaoyi/gtmux/releases/latest", nil)
	if err != nil {
		return ""
	}
	resp, err := client.Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	return releaseTagFromRedirect(resp)
}

func releaseTagFromRedirect(resp *http.Response) string {
	switch resp.StatusCode {
	case http.StatusMovedPermanently, http.StatusFound, http.StatusSeeOther, http.StatusTemporaryRedirect, http.StatusPermanentRedirect:
	default:
		return ""
	}
	base, _ := url.Parse("https://github.com/chenchaoyi/gtmux/releases/latest")
	location, err := url.Parse(resp.Header.Get("Location"))
	if err != nil {
		return ""
	}
	u := base.ResolveReference(location)
	const prefix = "/chenchaoyi/gtmux/releases/tag/"
	if u.Scheme != "https" || u.Host != "github.com" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || !strings.HasPrefix(u.EscapedPath(), prefix) {
		return ""
	}
	tag := strings.TrimPrefix(u.EscapedPath(), prefix)
	if !newerRelease(tag, "0.0.0") {
		return ""
	}
	return tag
}

// parseTagName pulls "tag_name":"vX.Y.Z" out of the GitHub releases/latest JSON
// "" if absent, malformed, draft or prerelease.
func parseTagName(body string) string {
	var release struct {
		Tag        string `json:"tag_name"`
		Draft      bool   `json:"draft"`
		Prerelease bool   `json:"prerelease"`
	}
	if json.Unmarshal([]byte(body), &release) != nil || release.Draft || release.Prerelease {
		return ""
	}
	return release.Tag
}

// parseJsdelivrLatest selects the highest stable numeric version in the cached
// index. Returns it tag-shaped ("vX.Y.Z").
func parseJsdelivrLatest(body string) string {
	var d struct {
		Versions []struct {
			Version string `json:"version"`
		} `json:"versions"`
	}
	if json.Unmarshal([]byte(body), &d) != nil || len(d.Versions) == 0 {
		return ""
	}
	// Do not trust list order or select prereleases as stable updates.
	v := ""
	for _, entry := range d.Versions {
		candidate := strings.TrimSpace(entry.Version)
		if newerRelease(candidate, "0.0.0") && (v == "" || newerRelease(candidate, v)) {
			v = candidate
		}
	}
	if v == "" {
		return ""
	}
	if !strings.HasPrefix(v, "v") {
		v = "v" + v
	}
	return v
}

func httpGetBytes(url string, timeout time.Duration) []byte {
	client := &http.Client{Timeout: timeout}
	resp, err := client.Get(url)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil
	}
	return b
}
