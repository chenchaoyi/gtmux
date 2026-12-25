// `gtmux awake on` — keep this Mac working with the lid closed so an already
// configured serve and tunnel can keep answering (openspec change server-mode).
// With no subcommand, `gtmux awake` only reports the state.
//
// `status` reports the truth about the machine and about who owns that state. `on`
// takes one administrator authorization, which disables sleep and installs a
// de-escalation-only guard, and confirms the kernel took it. `off` writes an
// unprivileged stand-down that the guard acts on; only with no guard installed does it
// ask for an authorization to restore sleep itself.
//
// The reporting here deliberately shows BOTH sleep readings — the live kernel one
// and the persisted one — because they answer different questions ("will it sleep
// now" vs "will it still be disabled after a reboot"), and conflating them is what
// made an earlier draft report a Mac as healthy while it could not sleep.
package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/chenchaoyi/gtmux/internal/diag"
	"github.com/chenchaoyi/gtmux/internal/i18n"
	"github.com/chenchaoyi/gtmux/internal/servermode"
)

// cmdServerMode implements `gtmux awake [status|on|off] [--json]`.
//
// `server-mode` was the name it shipped under in v0.44.0 and still works — it is the
// only day-to-day command that ever carried a hyphen, which is why it was shortened.
func cmdServerMode(invokedAs string, args []string) int {
	if invokedAs == "server-mode" {
		i18n.Sae("note: `gtmux server-mode` is now `gtmux awake` (the old name still works).",
			"提示：`gtmux server-mode` 已改名为 `gtmux awake`（旧名仍可用）。")
	}
	jsonOut, yes := false, false
	sub := "status"
	subSet := false
	for _, a := range args {
		switch a {
		case "--json":
			jsonOut = true
		case "--yes", "-y":
			yes = true
		case "-h", "--help":
			return serverModeUsage()
		case "status", "on", "off":
			if subSet {
				i18n.Sae("gtmux awake: unexpected extra subcommand '"+a+"'",
					"gtmux awake: 多余的子命令 '"+a+"'")
				return 2
			}
			sub = a
			subSet = true
		default:
			i18n.Sae("gtmux awake: unknown option '"+a+"'",
				"gtmux awake: 未知选项 '"+a+"'")
			serverModeHelp(true)
			return 2
		}
	}
	switch sub {
	case "on":
		return diag.DidRC("act.awake.on", "sleep", serverModeOn(yes), "kept the Mac awake with the lid closed")
	case "off":
		return diag.DidRC("act.awake.off", "sleep", serverModeOff(), "requested that sleep be restored")
	}
	return serverModeStatus(jsonOut)
}

func serverModeStatus(jsonOut bool) int {
	st := servermode.Current()
	if jsonOut {
		b, _ := json.MarshalIndent(st, "", "  ")
		fmt.Println(string(b))
		return 0
	}

	// Headline: state · tier · how long · power.
	// The headline names the COMMAND, not the feature: someone who typed `gtmux awake`
	// should read `awake = …` back. The longer "server mode" framing lives in help and
	// docs, where there is room to explain it.
	head := i18n.Tr("awake", "保持唤醒") + " = " + serverModeStateLabel(st.State)
	if st.Tier != "" {
		head += " (" + serverModeTierLabel(st.Tier) + ")"
	}
	if st.Since > 0 {
		head += "  ·  " + i18n.Tr("up ", "已运行 ") + fmtDurShort(time.Now().Unix()-st.Since)
	}
	head += "  ·  " + i18n.Tr("power ", "电源 ") + serverModePowerLabel(st.Power)
	if st.BatteryPct > 0 {
		head += fmt.Sprintf(" %d%%", st.BatteryPct)
	}
	fmt.Println(head)

	switch st.State {
	case servermode.StateOn:
		i18n.Say("  The lid may close; this Mac will not sleep.",
			"  合盖后 Mac 继续运行。")
		if !st.OwnedByGtmux {
			i18n.Say("  ⚠ gtmux did not set this. Reporting only; it will not be changed for you.",
				"  ⚠ 此设置由其他程序或用户管理，gtmux 不会更改。")
			i18n.Say("    To undo it yourself: sudo pmset -a disablesleep 0",
				"    手动恢复睡眠：sudo pmset -a disablesleep 0")
		}
	case servermode.StateLapsed:
		i18n.Say("  ⚠ Server mode is no longer active. Closing the lid may put this Mac to sleep.",
			"  ⚠ 服务器模式已失效，合盖后 Mac 可能进入睡眠。")
	case servermode.StateUnknown:
		i18n.Say("  ⚠ Cannot read the sleep setting. Keep the lid open until you can confirm the status.",
			"  ⚠ 无法读取睡眠设置。确认状态前，请勿合盖。")
	default:
		i18n.Say("  This Mac sleeps normally (closing the lid sleeps it).",
			"  Mac 合盖后正常睡眠。")
	}

	// The two readings disagree only transiently (the plist lags a write), so say
	// which one is authoritative rather than leaving a reader to guess. With no live
	// reading there is nothing to compare the stored one against.
	if st.State != servermode.StateUnknown {
		if st.PersistedDisableSleep != st.SystemDisableSleep {
			i18n.Say("  The saved setting differs from the current status shown above.", "  已保存的设置与当前状态不同，请以上方显示的状态为准。")
		} else if st.PersistedDisableSleep {
			i18n.Say("  This survives a reboot; it is stored in the system's power settings.",
				"  重启后此设置仍会保留。")
		}
	}

	fmt.Println("  " + i18n.Tr("guard: ", "守护：") + serverModeGuardLabel(st.Guard))
	if line := serverModePlatformLine(st.Platform); line != "" {
		fmt.Println("  " + line)
	}
	if st.LastExit != nil {
		fmt.Printf("  %s%s (%s)\n", i18n.Tr("last exit: ", "上次结束："),
			serverModeExitReasonLabel(st.LastExit.Reason), time.Unix(st.LastExit.At, 0).Format("2006-01-02 15:04"))
	}
	return 0
}

func serverModeTierLabel(tier string) string {
	switch tier {
	case servermode.TierClamshell:
		return i18n.Tr("clamshell", "合盖防休眠")
	case servermode.TierLidOpen:
		return i18n.Tr("lid-open", "防空闲休眠")
	default:
		return tier
	}
}

func serverModePowerLabel(power string) string {
	switch power {
	case servermode.PowerAC:
		return i18n.Tr("ac", "外接电源")
	case servermode.PowerBattery:
		return i18n.Tr("battery", "电池")
	default:
		return power
	}
}

func serverModeExitReasonLabel(reason string) string {
	switch reason {
	case servermode.ReasonRevoked:
		return i18n.Tr("revoked", "手动关闭")
	case servermode.ReasonBatteryLow:
		return i18n.Tr("battery-low", "低电量恢复睡眠")
	case servermode.ReasonStaleHeartbeat:
		return i18n.Tr("stale-heartbeat", "心跳超时恢复睡眠")
	case servermode.ReasonBootReconcile:
		return i18n.Tr("boot-reconcile", "开机自检恢复睡眠")
	case servermode.ReasonThermal:
		return i18n.Tr("thermal", "温度过高，已恢复睡眠")
	case servermode.ReasonUninstalled:
		return i18n.Tr("uninstalled", "卸载时已恢复睡眠")
	case servermode.ReasonLapsed:
		return i18n.Tr("lapsed", "设置已失效，已恢复睡眠")
	default:
		return reason
	}
}

func serverModeStateLabel(state string) string {
	switch state {
	case servermode.StateOn:
		return i18n.Tr("on", "开启")
	case servermode.StateLapsed:
		return i18n.Tr("lapsed", "已失效")
	case servermode.StateUnknown:
		return i18n.Tr("unknown", "未知")
	default:
		return i18n.Tr("off", "关闭")
	}
}

// serverModeGuardLabel describes the de-escalation-only guard. Absent is not a
// neutral fact while server mode is on: nothing would give sleep back if gtmux died.
func serverModeGuardLabel(g servermode.Guard) string {
	switch {
	case g.Installed && g.Healthy:
		return i18n.Tr("installed · healthy", "已安装 · 健康")
	case g.Installed:
		return i18n.Tr("incomplete: it cannot restore sleep in this state",
			"不完整：这种状态下它无法恢复睡眠")
	default:
		return i18n.Tr("not installed", "未安装")
	}
}

// serverModePlatformLine explains the preflight verdict. It says nothing on a
// verified machine (no noise), refuses loudly when the mechanism is absent, and on
// an unverified OS says exactly that — unverified, not unsupported — because the
// project has measured one configuration and a hard version allowlist would break
// this on every future macOS.
func serverModePlatformLine(p servermode.Support) string {
	switch p.Reason {
	case servermode.ReasonNotMacOS:
		return i18n.Tr("✕ not supported: server mode is macOS-only.",
			"✕ 不支持：服务器模式仅适用于 macOS。")
	case servermode.ReasonNoSetting:
		return i18n.Tr("✕ not supported: this macOS no longer accepts the sleep setting gtmux relies on ("+p.OSVersion+").",
			"✕ 不支持：这个 macOS 已不接受 gtmux 依赖的睡眠设置（"+p.OSVersion+"）。")
	case servermode.ReasonNoReadback:
		return i18n.Tr("Cannot read the sleep setting. Server mode is unavailable.", "无法读取睡眠设置，服务器模式不可用。")
	case servermode.ReasonUnverifiedOS:
		return i18n.Tr("Not tested on macOS "+p.OSVersion+". After enabling, close the lid for 2 minutes and check the connection.",
			"尚未在 macOS "+p.OSVersion+" 上验证。开启后请合盖 2 分钟，再检查连接。")
	}
	return ""
}

func serverModeHelp(toStderr bool) {
	out := i18n.Say
	if toStderr {
		out = i18n.Sae
	}
	out("usage: gtmux awake [status|on|off] [--json] [--yes]",
		"用法：gtmux awake [status|on|off] [--json] [--yes]")
	out("  Keep this Mac running with the lid closed. This does not start remote access.",
		"  让 Mac 合盖后继续运行，不会开启远程访问。")
	out("  status  Show sleep, power and safety status (default).", "  status  查看睡眠、电源和保护状态（默认）。")
	out("  on      Requires administrator approval. Touch ID works if configured for sudo.",
		"  on      开启并验证。需要管理员授权，已配置 sudo 指纹验证时可用触控 ID。")
	out("  off     Restore sleep. Requires approval only if the guard is missing.",
		"  off     恢复睡眠。仅在未安装睡眠保护时需要管理员授权。")
	out("  No time limit. Safety checks can restore sleep automatically.",
		"  无时间限制。安全检查未通过时会自动恢复睡眠。")
	out(fmt.Sprintf("  On battery, start at %[1]d%% or higher. Warning at %[1]d%%, sleep at 20%%.", servermode.EnableThresholdPct),
		fmt.Sprintf("  使用电池时，至少需 %[1]d%% 电量才能开启。降至 %[1]d%% 时提醒，降至 20%% 时恢复睡眠。", servermode.EnableThresholdPct))
}

func serverModeUsage() int {
	serverModeHelp(false)
	return 0
}

// serverModeOn enables the clamshell tier. The order here is deliberate: every
// refusal that can be decided WITHOUT privilege happens before the password prompt,
// so a user is never asked to authorize something that was going to be refused.
func serverModeOn(yes bool) int {
	st := servermode.Current()
	if st.SystemDisableSleep {
		if st.OwnedByGtmux {
			i18n.Say("awake is already on; the lid may close.", "服务器模式已开启。")
			return 0
		}
		i18n.Sae("sleep is already disabled on this Mac, and gtmux did not do it, so gtmux will not take it over.",
			"其他设置已阻止这台 Mac 睡眠，gtmux 不会覆盖该设置。")
		i18n.Say("  Undo it yourself first if you want gtmux to manage it: sudo pmset -a disablesleep 0",
			"  如需改由 gtmux 管理，请先恢复睡眠：sudo pmset -a disablesleep 0")
		return 1
	}
	if line := serverModePlatformLine(st.Platform); line != "" && !st.Platform.OK {
		fmt.Fprintln(os.Stderr, line)
		return 1
	}

	// What the user is about to accept, in the terms that actually matter to them.
	i18n.Say("Server mode keeps this Mac running with the lid closed until turned off.",
		"服务器模式会让 Mac 合盖后继续运行，直到关闭该模式。")
	fmt.Printf(i18n.Tr("  · On battery, you’ll get a warning at %d%% and sleep will resume at 20%%.\n", "  · 用电池时，电量降至 %d%% 会提醒，降至 20%% 自动恢复睡眠。\n"), servermode.EnableThresholdPct)
	i18n.Say("  · Keep the Mac ventilated. Do not leave it in a bag.", "  · 请保持通风，勿放入包内。")
	i18n.Say("  · Existing remote access may remain available while unattended.", "  · 锁屏后，已授权的设备仍可尝试远程连接。")
	if !serveIsRunning() {
		i18n.Say("  · Remote access is not running. Server mode won’t start it.", "  · 远程服务未运行。开启此模式不会启动远程服务。")
	}
	if !st.Platform.Verified {
		fmt.Println("  " + serverModePlatformLine(st.Platform))
	}
	if !yes && !confirm(i18n.Tr("Turn it on?", "开启？")) {
		return 1
	}

	if err := servermode.Enable(); err != nil {
		fmt.Fprintln(os.Stderr, serverModeFailure(err, true))
		return 1
	}
	markServerModeExitsSeen()
	i18n.Say("Server mode is on.", "服务器模式已开启。")
	return 0
}

// The menu bar displays stderr alone. Keep recovery guidance with the failure.
func serverModeFailure(err error, enabling bool) string {
	var low *servermode.LowBatteryError
	switch {
	case errors.As(err, &low):
		return fmt.Sprintf(i18n.Tr("Battery at %d%%. Connect power or charge to at least %d%%, then try again.", "当前电量 %d%%。请接通电源，或充至 %d%% 后重试。"), low.Percent, servermode.EnableThresholdPct)
	case errors.Is(err, servermode.ErrLowBattery):
		return fmt.Sprintf(i18n.Tr("Connect power or charge to at least %d%%, then try again.", "请接通电源，或充至 %d%% 后重试。"), servermode.EnableThresholdPct)
	case errors.Is(err, servermode.ErrNoAuth):
		return i18n.Tr("Administrator approval is required. Try again on this Mac.", "请在这台 Mac 上重新操作，并使用管理员账户授权。")
	case errors.Is(err, servermode.ErrGuardMissing):
		return i18n.Tr("Could not install sleep protection. Changes were rolled back.", "无法安装睡眠保护，已撤销更改。")
	case errors.Is(err, servermode.ErrUnsupported):
		return i18n.Tr("Server mode is unavailable on this system. Run gtmux awake status for details.", "当前系统无法使用服务器模式。运行 gtmux awake status 查看原因。")
	case errors.Is(err, servermode.ErrNotVerified):
		if enabling {
			return i18n.Tr("The sleep setting did not take effect. Server mode is off.", "睡眠设置未生效，服务器模式未开启。")
		}
		return i18n.Tr("Could not confirm that sleep was restored. Check gtmux awake status.", "无法确认是否已恢复睡眠。请运行 gtmux awake status 检查。")
	case errors.Is(err, servermode.ErrPrivilegedFailed):
		return i18n.Tr("macOS could not apply the authorized change. Check gtmux awake status.", "已授权，但 macOS 未能完成更改。请运行 gtmux awake status 检查。")
	}
	return i18n.Tr("Could not change the sleep setting. Details: ", "无法更改睡眠设置。技术详情：") + err.Error()
}

var (
	smReadSleep      = servermode.ReadSleepDisabled
	smGuardInstalled = servermode.GuardInstalled
	smDisable        = servermode.Disable
)

// serverModeOff turns it off. The stand-down marker goes down first and needs no
// privilege, so even a declined password prompt cannot leave the Mac awake.
func serverModeOff() int {
	// "Already off" needs a reading: an unreadable kernel is not one.
	if on, known := smReadSleep(); known && !on && !smGuardInstalled() {
		i18n.Say("awake is already off; this Mac sleeps normally.", "服务器模式已关闭。")
		return 0
	}
	// The stand-down this starts is the user's own: it is not announced as an exit. The
	// mark goes down only here, where a stand-down really starts, and comes off again if
	// none did; left behind, it would hide a stand-down from elsewhere (%12, 2026-10-06).
	// Disable fails only when the marker could not be written or there is no guard, and
	// in neither case will a guard record an exit for this attempt.
	markLocalServerModeOff(time.Now())
	if err := smDisable(); err != nil {
		clearLocalServerModeOff()
		fmt.Fprintln(os.Stderr, serverModeFailure(err, false))
		return 1
	}
	switch on, known := smReadSleep(); {
	case !known:
		i18n.Say("stand-down requested; the kernel's sleep setting cannot be read, so it is not confirmed yet.",
			"已请求关闭，暂时无法确认是否恢复睡眠。")
	case on:
		i18n.Say("stand-down requested; the guard will restore sleep shortly.",
			"已请求关闭，即将恢复睡眠。")
	default:
		i18n.Say("awake is off; this Mac sleeps normally again.",
			"已关闭，这台 Mac 恢复正常睡眠。")
	}
	return 0
}

// serveIsRunning reports whether anything is actually being served. Enabling server
// mode with nothing listening keeps a Mac awake for no reason.
func serveIsRunning() bool {
	out, _ := exec.Command("pgrep", "-f", "gtmux serve").Output()
	return len(strings.TrimSpace(string(out))) > 0
}
