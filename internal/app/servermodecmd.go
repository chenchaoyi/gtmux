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
			"  合上盖子也不会睡，这台 Mac 现在不休眠。")
		if !st.OwnedByGtmux {
			i18n.Say("  ⚠ gtmux did not set this. Reporting only; it will not be changed for you.",
				"  ⚠ 这不是 gtmux 开的。只报告、不会替你改动。")
			i18n.Say("    To undo it yourself: sudo pmset -a disablesleep 0",
				"    想自己关掉：sudo pmset -a disablesleep 0")
		}
	case servermode.StateLapsed:
		i18n.Say("  ⚠ gtmux's record says server mode is on, but the kernel says sleep is enabled.",
			"  ⚠ gtmux 的记录说服务器模式开着，但内核说睡眠是允许的。")
		i18n.Say("    Something turned it off underneath us. Treat the closed-lid session as over.",
			"    有别的东西在底下把它关掉了，请认为合盖会话已经结束。")
	case servermode.StateUnknown:
		i18n.Say("  ⚠ The kernel's sleep setting cannot be read right now, so whether this Mac sleeps is unknown.",
			"  ⚠ 现在读不到内核的睡眠设置，不知道这台 Mac 会不会睡。")
		if st.OwnedByGtmux {
			i18n.Say("    gtmux's record says server mode is on; it is kept until a reading settles it.",
				"    gtmux 的记录是服务器模式开着；在读到确定结果之前保留这条记录。")
		}
	default:
		i18n.Say("  This Mac sleeps normally (closing the lid sleeps it).",
			"  这台 Mac 会正常睡眠（合盖即睡）。")
	}

	// The two readings disagree only transiently (the plist lags a write), so say
	// which one is authoritative rather than leaving a reader to guess. With no live
	// reading there is nothing to compare the stored one against.
	if st.State != servermode.StateUnknown {
		if st.PersistedDisableSleep != st.SystemDisableSleep {
			i18n.Say(fmt.Sprintf("  note: live=%v, persisted=%v. The live reading wins; the stored one lags a write.",
				st.SystemDisableSleep, st.PersistedDisableSleep),
				fmt.Sprintf("  注意：活状态=%v、落盘=%v。以活状态为准，落盘值会滞后。",
					st.SystemDisableSleep, st.PersistedDisableSleep))
		} else if st.PersistedDisableSleep {
			i18n.Say("  This survives a reboot; it is stored in the system's power settings.",
				"  这项设置会跨重启保留，它写在系统电源设置里。")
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
		return i18n.Tr("thermal", "过热保护恢复睡眠")
	case servermode.ReasonUninstalled:
		return i18n.Tr("uninstalled", "卸载时恢复睡眠")
	case servermode.ReasonLapsed:
		return i18n.Tr("lapsed", "设置意外失效")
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
		return i18n.Tr("✕ not supported: the kernel power state is unreadable here, and gtmux will not manage a state it cannot see.",
			"✕ 不支持：这里读不到内核电源状态，gtmux 不会去管理一个它看不见的状态。")
	case servermode.ReasonUnverifiedOS:
		return i18n.Tr("⚠ unverified on macOS "+p.OSVersion+" (tested on 26.x). It relies on an undocumented setting, so verify it once: enable, close the lid 2 min, check it kept serving.",
			"⚠ macOS "+p.OSVersion+" 未经验证（我们只测过 26.x）。它依赖一项未公开文档的设置，请验证一次：开启后合盖 2 分钟，再看是否一直在服务。")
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
	out("  Keep this Mac working with the lid closed; configured serve/tunnel services can keep answering.\n"+
		"  This does not start remote access. With no subcommand, report status only.",
		"  让这台 Mac 合盖也继续工作，已经配好的 serve/隧道才能继续应答。\n  不会替你开启远程访问；不给子命令时只报告状态。")
	out("  status  the real state: sleep setting, who owns it, power, guard health, platform.",
		"  status  真实状态：睡眠设置、归属、电源、守护健康度、平台支持情况。")
	out("  on      asks for administrator authorization once (uses sudo in a local terminal,\n"+
		"          supporting Touch ID when pam_tid is enabled), then verifies it took effect.",
		"  on      请求一次管理员授权（本地终端优先走 sudo，开启 pam_tid 后支持指纹），之后确认确实生效。")
	out("  off     restores sleep. With the guard installed, no password: an unprivileged marker wakes it.\n"+
		"          With no guard installed, it asks for an administrator authorization instead.",
		"  off     恢复睡眠。装了守护时不需要密码，一个免特权的标记就能唤醒它；没有守护时会请求一次管理员授权。")
	out("  No expiry timer. You can turn it off; the guard also restores sleep if its safety checks fail.\n"+
		"  On battery it restores sleep at 20%, warning at 30%.",
		"  不设到期计时器。你可以关闭；安全检查不通过时，守卫也会恢复睡眠。\n  用电池时在 20% 恢复睡眠，30% 时提醒。")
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
			i18n.Say("awake is already on; the lid may close.", "已经开着了，合盖不会睡。")
			return 0
		}
		i18n.Sae("sleep is already disabled on this Mac, and gtmux did not do it, so gtmux will not take it over.",
			"这台 Mac 的睡眠已经被禁用，而且不是 gtmux 干的，所以 gtmux 不接管它。")
		i18n.Say("  Undo it yourself first if you want gtmux to manage it: sudo pmset -a disablesleep 0",
			"  想让 gtmux 管理它，请先自己关掉：sudo pmset -a disablesleep 0")
		return 1
	}
	if line := serverModePlatformLine(st.Platform); line != "" && !st.Platform.OK {
		fmt.Println(line)
		return 1
	}

	// What the user is about to accept, in the terms that actually matter to them.
	i18n.Say("This keeps the Mac running with the lid closed (server mode).",
		"这会让 Mac 合上盖子也继续运行（服务器模式）。")
	i18n.Say("  · It stays on until you turn it off; it does not expire.",
		"  · 开启后会一直生效，直到你自己关闭，不会自动到期。")
	fmt.Printf("  · %s\n", i18n.Tr(
		fmt.Sprintf("On battery it keeps going and restores sleep at %d%% (you are warned at %d%%).",
			20, servermode.EnableThresholdPct),
		fmt.Sprintf("用电池时也继续跑，掉到 %d%% 才恢复睡眠（%d%% 时会先提醒你）。",
			20, servermode.EnableThresholdPct)))
	i18n.Say("  · A closed lid dissipates heat worse. Put it on a hard surface, keep it out of a bag. A fanless Air suffers most.",
		"  · 合盖散热更差，放硬质平面上、别塞进包里；无风扇的 Air 影响最大。")
	i18n.Say("  · If remote access is configured, it can stay available while you are away from this Mac.",
		"  · 如果配好了远程访问，你不在 Mac 旁边时，它也可能一直可用。")
	if !serveIsRunning() {
		i18n.Say("  ⚠ Neither `gtmux serve` nor a tunnel is running, so server mode would keep this Mac awake for nothing.",
			"  ⚠ `gtmux serve` 和隧道都没在跑，现在开启只会让 Mac 白白醒着。")
	}
	if !st.Platform.Verified {
		fmt.Println("  " + serverModePlatformLine(st.Platform))
	}
	if !yes && !confirm(i18n.Tr("Turn it on?", "开启？")) {
		return 1
	}

	switch err := servermode.Enable(); {
	case err == nil:
		markServerModeExitsSeen() // every end from here on is news, however late it is seen
		i18n.Say("awake is on, and the kernel confirms it.",
			"已开启，并且已向内核确认真的生效。")
		if !st.Platform.Verified {
			i18n.Say("  Please verify once: close the lid for 2 minutes, then check it kept serving.",
				"  请验证一次：合盖 2 分钟，再看它是否一直在服务。")
		}
		return 0
	case errors.Is(err, servermode.ErrNoAuth):
		i18n.Sae("authorization declined, nothing was changed.", "未获授权，什么都没有改动。")
		i18n.Say("  Enabling needs an administrator password typed at this machine (it cannot be done remotely).",
			"  开启需要在这台机器上输入管理员密码（无法远程完成）。")
		return 1
	case errors.Is(err, servermode.ErrLowBattery):
		i18n.Sae("refused: "+err.Error(), "已拒绝："+err.Error())
		return 1
	case errors.Is(err, servermode.ErrNotVerified):
		i18n.Sae("the setting was applied but the kernel did not take it, so server mode is off.",
			"设置发出去了，但内核没有采纳，服务器模式并未开启。")
		i18n.Say("  This is the honest answer for a macOS where the mechanism does not work. Anything applied was undone.",
			"  这就是「这个 macOS 上机制不生效」的诚实答案。已做的改动都撤回了。")
		return 1
	case errors.Is(err, servermode.ErrGuardMissing):
		i18n.Sae("the safety guard could not be installed, so the change was undone.",
			"恢复睡眠的守护装不上，改动已撤回。")
		i18n.Say("  gtmux will not leave a Mac unable to sleep with nothing able to restore it.",
			"  gtmux 不会让一台 Mac 处于「不能睡、又没人能恢复」的状态。")
		return 1
	default:
		i18n.Sae("gtmux awake on: "+err.Error(), "gtmux awake on: "+err.Error())
		return 1
	}
}

// The machine-facing calls serverModeOff makes; tests stand in for them.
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
		i18n.Say("awake is already off; this Mac sleeps normally.", "已经是关闭的，这台 Mac 正常睡眠。")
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
		if errors.Is(err, servermode.ErrNotVerified) {
			i18n.Sae("gtmux awake off: the kernel did not confirm that sleep is back (it still reads disabled, or cannot be read).",
				"gtmux awake off：内核没有确认睡眠已恢复（读到的仍是禁止睡眠，或者读不到）。")
			return 1
		}
		i18n.Sae("gtmux awake off: "+err.Error(), "gtmux awake off: "+err.Error())
		return 1
	}
	switch on, known := smReadSleep(); {
	case !known:
		i18n.Say("stand-down requested; the kernel's sleep setting cannot be read, so it is not confirmed yet.",
			"已请求关闭；读不到内核的睡眠设置，所以还没有确认。")
	case on:
		i18n.Say("stand-down requested; the guard will restore sleep shortly.",
			"已请求关闭，守护会在很短时间内恢复睡眠。")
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
