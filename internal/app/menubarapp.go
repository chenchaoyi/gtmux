package app

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/chenchaoyi/gtmux/internal/diag"
	"github.com/chenchaoyi/gtmux/internal/hostplatform"
	"github.com/chenchaoyi/gtmux/internal/i18n"
	"github.com/chenchaoyi/gtmux/internal/servermode"
)

// The menu-bar app (Gtmux.app, bundle id com.gtmux.menubar) is the native Swift
// app in macapp/. It's distributed prebuilt — installed by the curl installer
// (install.sh) or built from source via macapp/build.sh — so there's no Go
// "install-app" anymore. uninstall-app stays for a clean removal.

const menubarBundleID = "com.gtmux.menubar"

func gtmuxAppPath() string { return filepath.Join(homeDir(), "Applications", "Gtmux.app") }

// installedAppPath returns where Gtmux.app actually is (~/Applications preferred, the
// Homebrew-cask default /Applications as a fallback), or "" if it isn't installed.
func installedAppPath() string {
	paths := installedAppCandidates(homeDir(), "/Applications/Gtmux.app")
	if len(paths) > 0 {
		return paths[0]
	}
	return ""
}

// cmdApp launches the menu-bar app (Gtmux.app). Handy after install/reboot, or when
// a teammate can't find how to start it — it's a menu-bar-only app (no dock icon),
// so `open` puts the status dot in the top-right menu bar.
func cmdApp(args []string) int {
	if hasHelpFlag(args) {
		commandHelp("app")
		return 0
	}
	if len(args) > 0 {
		i18n.Sae("gtmux app: unknown option '"+args[0]+"'", "gtmux app: 未知选项 '"+args[0]+"'")
		return 2
	}
	if !hostplatform.Current().MenuBar {
		i18n.Sae("The menu-bar app requires macOS. Use gtmux serve and connect from the phone or browser.", "菜单栏 App 仅适用于 macOS。可运行 gtmux serve，从手机或浏览器连接。")
		return 2
	}
	app := installedAppPath()
	if app == "" {
		i18n.Say("Gtmux.app isn't installed. Install it, then re-run `gtmux app`:",
			"未安装 Gtmux.app。装好后再跑 `gtmux app`：")
		i18n.Say("  `gtmux install app` (or `gtmux doctor --fix`), or `brew install --cask chenchaoyi/tap/gtmux-app`",
			"  `gtmux install app`（或 `gtmux doctor --fix`），或 `brew install --cask chenchaoyi/tap/gtmux-app`")
		return 1
	}
	err := exec.Command("open", app).Run()
	diag.Did("act.app.launch", "Gtmux.app", diag.Outcome(err), "launched the menu-bar app", "error", err)
	if err != nil {
		i18n.Sae("couldn't launch Gtmux.app: "+err.Error(), "启动 Gtmux.app 失败："+err.Error())
		return 1
	}
	i18n.Say("✓ launched the menu-bar app. Look for the status dot in the top-right menu bar (no dock icon).",
		"✓ 已启动菜单栏 app，看屏幕右上角菜单栏的状态点（无 dock 图标）。")
	return 0
}

func launchAgentPath() string {
	return filepath.Join(homeDir(), "Library", "LaunchAgents", menubarBundleID+".plist")
}

// cmdUninstallApp removes ~/Applications/Gtmux.app, its login item, and stops a
// running instance.
func cmdUninstallApp(args []string) int {
	if hasHelpFlag(args) {
		return uninstallApp(args)
	}
	return diag.DidRC("act.uninstall.app", "Gtmux.app", uninstallApp(args), "removed the menu-bar app")
}

func uninstallApp(args []string) int {
	for _, a := range args {
		if a == "-h" || a == "--help" {
			commandHelp("uninstall")
			return 0
		}
		if a == "-y" || a == "--yes" {
			continue
		}
		i18n.Sae("gtmux uninstall app: unknown option '"+a+"'", "gtmux uninstall app: 未知选项 '"+a+"'")
		return 2
	}
	if !hostplatform.Current().MenuBar {
		i18n.Sae("The menu-bar app is not available on this platform; no app or power settings were changed.", "此平台不提供菜单栏 App，未修改应用或电源设置。")
		return 2
	}
	// Server mode outlives the app by design (the guard is a system daemon), so
	// uninstalling has to stand it down explicitly — otherwise a user could remove
	// gtmux and be left with a Mac that will not sleep and nothing left to explain
	// why. The marker is unprivileged, so this needs no password: the guard sees it
	// and restores sleep on its next tick, then deletes itself. A kernel that cannot be
	// read may be keeping the Mac awake, so it gets the marker too.
	if on, known := servermode.ReadSleepDisabled(); on || !known {
		if err := servermode.Revoke(); err == nil && known {
			i18n.Say("· server mode stood down; sleep will be restored shortly",
				"· 已请求关闭服务器模式，睡眠很快会恢复")
		} else if err == nil {
			i18n.Say("· the kernel's sleep setting cannot be read; asked server mode to stand down in case it is on",
				"· 读不到内核的睡眠设置；已请求关闭服务器模式，以防它还开着")
		}
	}
	runQuiet("launchctl", "unload", "-w", launchAgentPath())
	_ = os.Remove(launchAgentPath())
	runQuiet("pkill", "-f", filepath.Join("Gtmux.app", "Contents", "MacOS", "GtmuxBar"))

	app := gtmuxAppPath()
	runQuiet(lsregister, "-u", app)
	kind, err := removeAppBundle(app)
	return reportAppRemoval(kind, err)
}

// appRemoval is what uninstalling found at ~/Applications/Gtmux.app.
type appRemoval int

const (
	appRemoved appRemoval = iota
	appNotThere
	appRemoveFailed
)

// removeAppBundle deletes the app bundle at app, and says whether there was one. It used
// to call os.RemoveAll and report success either way, and RemoveAll returns nil for a
// path that does not exist — so a Gtmux.app Homebrew had put in /Applications (the cask
// default, which installedAppPath also finds) was left in place under "✓ removed".
// Only this path is touched; whether to remove /Applications/Gtmux.app too is a
// separate decision.
func removeAppBundle(app string) (appRemoval, error) {
	if _, err := os.Lstat(app); errors.Is(err, os.ErrNotExist) {
		return appNotThere, nil
	} else if err != nil {
		return appRemoveFailed, err
	}
	if err := os.RemoveAll(app); err != nil {
		return appRemoveFailed, err
	}
	return appRemoved, nil
}

// reportAppRemoval says what removeAppBundle did and returns the exit code. Finding no
// app is not a failure (the login item and the running app are already dealt with), but
// it is said as what it is, with the way to remove a Homebrew install.
func reportAppRemoval(kind appRemoval, err error) int {
	switch kind {
	case appRemoveFailed:
		i18n.Sae("failed to remove Gtmux.app: "+err.Error(), "删除 Gtmux.app 失败："+err.Error())
		return 1
	case appNotThere:
		i18n.Say("· removed the login item; there is no Gtmux.app in ~/Applications, so no app was removed",
			"· 已删除登录项；~/Applications 下没有 Gtmux.app，所以没有删除任何 app")
		i18n.Say("  If Homebrew installed it: brew uninstall --cask chenchaoyi/tap/gtmux-app",
			"  如果是 Homebrew 装的：brew uninstall --cask chenchaoyi/tap/gtmux-app")
		return 0
	default:
		i18n.Say("✓ removed Gtmux.app and its login item", "✓ 已删除 Gtmux.app 及登录项")
		return 0
	}
}
