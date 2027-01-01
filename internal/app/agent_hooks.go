package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/chenchaoyi/gtmux/internal/hostplatform"
	"github.com/chenchaoyi/gtmux/internal/i18n"
	"github.com/chenchaoyi/gtmux/internal/state"
)

// This file installs gtmux's `hook` into coding agents OTHER than Claude
// (gemini / cursor / copilot / kiro). The hook runtime already classifies these
// agents (internal/hook/classify.go); this is just the per-agent config WRITER.
//
// The shapes are ported from cmux's AgentHookDefinitions: each agent reads a
// JSON hooks file in one of three layouts (flat / nested / kiro-agent). We map
// each agent's NATIVE event key to the canonical gtmux hook token that the
// classifier expects, so a single `gtmux hook --agent <key> <token>` invocation
// per event drives the radar. Lifecycle tokens (UserPromptSubmit/Stop) and the
// always-blocking approval token (PermissionRequest) are resolved by the generic
// classifier table; tool-discriminated feed events (PreToolUse/PostToolUse,
// kiro's preToolUse/postToolUse) pass the agent's native name + payload through.

// agentHookFormat is the on-disk layout of an agent's hooks file.
type agentHookFormat int

const (
	// formatFlat: {"hooks":{"<evt>":[{"command":"…"}]},"version":1} — Cursor.
	formatFlat agentHookFormat = iota
	// formatNested: {"hooks":{"<evt>":[{"hooks":[{"type":"command","command":"…","timeout":N}]}]}}
	// — Gemini/Copilot (Claude-settings-shaped).
	formatNested
	// formatKiro: flat command entries carrying timeout_ms, plus an agent-def
	// wrapper (name/description/tools) — Kiro's ~/.kiro/agents/<name>.json.
	formatKiro
	// formatCopilot: {"version":1,"hooks":{"<Event>":[{"type":"command","bash":"…",
	// "timeoutSec":N}]}} in ~/.copilot/hooks/<file>.json (one file per tool) — Copilot
	// CLI. Distinct from formatNested: flat entries keyed on `bash`/`timeoutSec`.
	formatCopilot
	// formatCodex: Codex's hooks.json — SAME outer/inner nesting as formatNested
	// ({"hooks":{"<Event>":[{"hooks":[{type,command}]}]}}, verified against Codex's
	// HooksFile: events MUST sit under a top-level "hooks" object, root-level event
	// keys are rejected). Two differences from formatNested: Codex's `timeout` is in
	// SECONDS (not ms), and we install SYNCHRONOUSLY (no `async` key) with a small
	// codexHookTimeoutSec backstop — Codex 0.146 SKIPS async hooks, so `async:true`
	// meant UserPromptSubmit/Stop never fired; the sync hook instead records and
	// detaches its own slow work so it returns in milliseconds (see entry / hook.Run).
	// Enabled by `features.hooks = true` in ~/.codex/config.toml.
	formatCodex
	formatKiroV3
	// formatAgy: Antigravity CLI (~/.gemini/config/hooks.json) — top-level map of
	// named hook entries (we own "gtmux"), with flat lifecycle arrays and grouped
	// matcher arrays for tool events (timeout in seconds).
	formatAgy
)

// feedTimeoutMs is the long timeout for tool feed events (they can block on you).
const feedTimeoutMs = 120000

// agentHookBinding maps one native config event key to the gtmux hook token.
type agentHookBinding struct {
	key   string // the agent-native event key written in the config file
	event string // the token passed to `gtmux hook --agent <agent> <event>`
	feed  bool   // a tool feed event (long timeout) vs a lifecycle event
}

// agentInstaller describes how to write one agent's hooks file.
type agentInstaller struct {
	key        string // gtmux --agent key (also the cmux agent name)
	display    string
	relDir     string // path under ~ , e.g. ".cursor"
	file       string // file name, e.g. "hooks.json"
	envDir     string // env var that overrides ~/relDir (optional)
	envSubpath string // appended to the env-override dir (optional)
	format     agentHookFormat
	timeoutMs  int                // lifecycle hook timeout (formatNested/formatKiro)
	dedicated  bool               // the file is wholly gtmux's → remove it on uninstall
	bindings   []agentHookBinding // native event key → gtmux token
	retired    []string           // obsolete native keys whose gtmux entries must be removed
	note       func() string      // optional post-install note

	// plugin, when set, makes this a PLUGIN installer rather than a JSON
	// command-hook one: the agent's only extension point is a code plugin (e.g.
	// opencode's JS plugins), so `install` writes plugin(bin) verbatim to
	// configPath() (always dedicated — the file is wholly gtmux's) and `uninstall`
	// removes it. bindings/format are unused in this mode; the event mapping lives
	// inside the plugin source.
	plugin func(bin string) string
	// writePlugin owns provider-specific artifacts and migrations. Shared by install
	// and doctor; one provider must never run another provider's migration.
	writePlugin func(agentInstaller, string) error
}

// agentInstallers are the non-Claude agents `install-hooks --agent <key>` can wire.
var agentInstallers = map[string]agentInstaller{
	"dsh": {key: "dsh", display: "DeepSeek Harness", relDir: ".dsh", envDir: "DSH_HOME", file: "gtmux/gtmux.mjs", dedicated: true, plugin: dshPluginJS, writePlugin: installDSHPlugin},
	"codex": {
		// Codex's hooks system (~/.codex/hooks.json + features.hooks=true) — the
		// additive path that COEXISTS with an existing `notify` (e.g. computer-use),
		// unlike the single-slot legacy notify. hooks.json is the nested shape:
		//   "<Event>": [ { "hooks": [ { "type":"command", "command":… } ] } ].
		// The features.hooks toml flag is handled separately (installCodexHooks).
		key: "codex", display: "Codex", relDir: ".codex", file: "hooks.json",
		envDir: "CODEX_HOME", format: formatCodex, timeoutMs: 10000,
		bindings: []agentHookBinding{
			{key: "UserPromptSubmit", event: "UserPromptSubmit"},
			{key: "PermissionRequest", event: "PermissionRequest"}, // needs-you approval
			{key: "Stop", event: "Stop"},
			{key: "Interrupt", event: "Interrupt"},
			{key: "SessionStart", event: "SessionStart"},
			{key: "SessionEnd", event: "SessionEnd"},
			// Tool events: with none of these, a codex pane's "needs you" mark could
			// only clear on the next prompt or at the end of the turn — so an approval
			// answered mid-turn kept reading as blocked. PostToolUse also repairs a
			// turn marker that went missing.
			{key: "PreToolUse", event: "PreToolUse", feed: true},
			{key: "PostToolUse", event: "PostToolUse", feed: true},
			// Compaction: same signal Claude gets — a turn carrying on through one.
			{key: "PreCompact", event: "PreCompact"},
			{key: "PostCompact", event: "PostCompact"},
		},
	},
	"cursor": {
		key: "cursor", display: "Cursor", relDir: ".cursor", file: "hooks.json",
		envDir: "CURSOR_HOME", format: formatFlat,
		retired: []string{"afterAgentResponse", "beforeShellExecution", "beforeMCPExecution"},
		bindings: []agentHookBinding{
			{key: "beforeSubmitPrompt", event: "UserPromptSubmit"},
			{key: "stop", event: "Stop"},                       // terminal outcome is in payload.status
			{key: "afterShellExecution", event: "PostToolUse"}, // resolved → clear waiting
			{key: "afterMCPExecution", event: "PostToolUse"},   // resolved → clear waiting
			// sessionStart was missing, so a marker orphaned by a previous conversation
			// in that pane had nothing to clear it.
			{key: "sessionStart", event: "SessionStart"},
			{key: "sessionEnd", event: "SessionEnd"}, // clear markers when the conversation ends
			{key: "preCompact", event: "PreCompact"},
			{key: "postToolUseFailure", event: "PostToolUseFailure", feed: true},
			{key: "postToolUse", event: "Resumed", feed: true},
		},
	},
	"gemini": {
		retired: []string{"PreToolUse", "PostToolUse"},
		key:     "gemini", display: "Gemini", relDir: ".gemini", file: "settings.json",
		format: formatNested, timeoutMs: 10000,
		bindings: []agentHookBinding{
			{key: "BeforeAgent", event: "UserPromptSubmit"},
			{key: "AfterAgent", event: "Stop"},
			{key: "BeforeModel", event: "Profile", feed: true},
			{key: "AfterModel", event: "Profile", feed: true},
			// Gemini names its tool hooks Before/After Tool, NOT Pre/Post — the old
			// Pre/PostToolUse keys silently never fired. The gtmux TOKEN stays
			// canonical (Pre/PostToolUse) so the classifier still handles it.
			{key: "BeforeTool", event: "PreToolUse", feed: true},
			{key: "AfterTool", event: "PostToolUse", feed: true},
			{key: "SessionStart", event: "SessionStart"}, // clear markers on (re)start
			{key: "SessionEnd", event: "SessionEnd"},     // clear markers on end
			{key: "Notification", event: "Notification"}, // gemini's needs-you channel
			{key: "PreCompress", event: "PreCompact"},    // gemini's name for a compaction
		},
	},
	"copilot": {
		// Copilot CLI reads ~/.copilot/hooks/<file>.json (one file per source),
		// NOT ~/.copilot/config.json — the old path/format silently never fired.
		// Shape is {"version":1,"hooks":{"<Event>":[{"type":"command","bash":…,
		// "timeoutSec":N}]}} with PascalCase event keys. A dedicated gtmux file.
		key: "copilot", display: "Copilot", relDir: ".copilot/hooks", file: "gtmux.json",
		envDir: "COPILOT_HOME", envSubpath: "hooks", format: formatCopilot, timeoutMs: 5000,
		dedicated: true,
		bindings: []agentHookBinding{
			{key: "UserPromptSubmit", event: "UserPromptSubmit"},
			{key: "Stop", event: "Stop"},
			{key: "PermissionRequest", event: "PermissionRequest"}, // Copilot's own approval event
			{key: "SessionStart", event: "SessionStart"},
			{key: "SessionEnd", event: "SessionEnd"},
			{key: "PreToolUse", event: "PreToolUse", feed: true},
			{key: "PostToolUse", event: "Resumed", feed: true},
			{key: "PostToolUseFailure", event: "Resumed", feed: true},
			{key: "ErrorOccurred", event: "ErrorOccurred"},
			{key: "PreCompact", event: "PreCompact"},
		},
	},
	"kiro": {
		key: "kiro", display: "Kiro", relDir: ".kiro/agents", file: "gtmux.json",
		envDir: "KIRO_HOME", envSubpath: "agents", format: formatKiro, timeoutMs: 5000,
		dedicated: true,
		bindings: []agentHookBinding{
			{key: "agentSpawn", event: "SessionStart"},
			{key: "userPromptSubmit", event: "UserPromptSubmit"},
			{key: "stop", event: "Stop"},
			{key: "preToolUse", event: "preToolUse", feed: true},   // kiro classifier table
			{key: "postToolUse", event: "postToolUse", feed: true}, // resolved → clear waiting
		},
		note: func() string {
			return i18n.Tr(
				"Kiro applies these only when run as the gtmux agent. Start it with `kiro-cli chat --agent gtmux`, or set it default: `kiro-cli settings chat.defaultAgent gtmux`.",
				"Kiro 仅在以 gtmux agent 运行时应用这些 hook。用 `kiro-cli chat --agent gtmux` 启动，或设为默认：`kiro-cli settings chat.defaultAgent gtmux`。")
		},
	},
	// opencode's only extension point is a JS plugin — not a command-hook config —
	// so this installs a plugin (dedicated file) instead of merging JSON. The
	// plugin subscribes to opencode's events and shells out to `gtmux hook`.
	"agy": {
		key: "agy", display: "Antigravity", relDir: ".gemini/config", file: "hooks.json",
		envDir: "AGY_CONFIG_DIR", format: formatAgy, timeoutMs: 10000,
		bindings: []agentHookBinding{
			{key: "SessionStart", event: "SessionStart"},
			{key: "PreInvocation", event: "PreInvocation"},
			{key: "PostToolUse", event: "PostToolUse", feed: true},
			{key: "Stop", event: "Stop"},
		},
	},
	"opencode": {
		key: "opencode", display: "opencode",
		relDir: ".config/opencode/plugins", file: "gtmux.js",
		dedicated:   true,
		plugin:      opencodePluginJS,
		writePlugin: installOpencodePlugin,
		note: func() string {
			return i18n.Tr(
				"opencode auto-loads the plugin from ~/.config/opencode/plugins/ on start.",
				"opencode 启动时自动从 ~/.config/opencode/plugins/ 加载该插件。")
		},
	},
}

// opencodePluginJS is the gtmux bridge plugin for opencode: a JS module using
// opencode's REAL plugin API (@opencode-ai/plugin) — a single `event` hook that
// switches on event.type, plus a `chat.message` hook that fires on a user submit
// and carries the prompt parts. (opencode does NOT use per-event-name hook keys;
// verified against opencode 1.18.11 — session.idle fires on turn-done, chat.message
// on the user submit.) The plugin's shell (Bun's `$`) inherits the opencode process
// env — including TMUX_PANE — so `gtmux hook` resolves the pane it runs in. For the
// send RECEIPT, the user prompt is piped as `{"prompt":…}` on the hook's stdin so
// eventSummary records the needle dispatch verify matches. bin is the gtmux path.
func opencodePluginJS(bin string) string {
	// Template with two placeholders: %BT% → a JS template-literal backtick (Bun's
	// shell $), which a Go raw string cannot contain; %BIN% → the quoted gtmux path.
	const tmpl = `// gtmux hook bridge for opencode — generated by "gtmux install-hooks --agent opencode".
// Maps opencode's event + chat.message plugin hooks onto gtmux hook events so
// waiting/done, receipt-verified dispatch, notifications, AND the gtmux-owned
// transcript (goal/last/ask) light up. Do NOT edit — re-run the installer to
// regenerate. A missing/renamed event just no-ops (gtmux falls back to its screen
// read; absence of an event is never a failure).
export const GtmuxHook = async ({ $, client, directory }) => {
  const BIN = %BIN%;
  // fire = a no-payload event. "< /dev/null" is LOAD-BEARING: without it Bun's $
  // hands the hook opencode's controlling TTY as stdin, and the hook (which drains
  // stdin) blocks forever on a TTY and STEALS opencode's keyboard input — every send
  // after the first then fails. gtmux hook guards this too, but keep the redirect so
  // an old binary is safe. pipe = a JSON payload on stdin (a pipe, never the TTY).
  const fire = (event) => $%BT%${BIN} hook --agent opencode ${event} < /dev/null%BT%.quiet().catch(() => {});
  const pipe = (token, obj) => $%BT%echo ${JSON.stringify(obj)} | ${BIN} hook --agent opencode ${token}%BT%.quiet().catch(() => {});
  const MAP = {
    "session.created": "SessionStart",
    "session.deleted": "SessionEnd",
    // A crashed session is not a clean end. It used to map to SessionEnd, so a turn
    // that died read exactly like one that finished — no crash severity, no wake, and
    // a "finished" stamp it never earned. StopFailure is the event for it.
    // Past tense: opencode fires this when compaction is DONE and the turn carries on,
    // which is PostCompact. As PreCompact it changed no state, so a turn marker lost
    // around a compaction stayed lost.
    "session.compacted": "PostCompact",
    "permission.asked": "PermissionRequest",
    "permission.replied": "Resumed",
    "question.asked": "Question",
    "question.replied": "Resumed",
    "question.rejected": "Resumed",
  };
  // opencode keeps no readable transcript on disk, so gtmux builds its OWN: the
  // assistant's text streams in via message.part.updated (part.text is the FULL text
  // so far), and we flush the latest completed assistant message on session.idle
  // (piped with Stop). Only the newest assistant message per session is retained.
  const partText = {};      // messageID -> { partID: text }
  const lastAssistant = {}; // sessionID -> messageID
  const roots = new Map();
  const active = new Set();
  const ended = new Map();
  const recordedTools = new Set();
  const isRoot = async (sid, info) => {
    if (!sid) return false;
    if (info) roots.set(sid, !info.parentID);
    if (roots.has(sid)) return roots.get(sid);
    try {
      const result = await client.session.get({ path: { id: sid } });
      if (!result.data) return false;
      roots.set(sid, !result.data.parentID);
      return roots.get(sid);
    } catch { return false; } // unknown ownership must not change another pane
  };
  const joinParts = (m) => (m ? Object.keys(m).sort().map((k) => m[k]).join("") : "");
  return {
    event: async ({ event }) => {
      const type = (event && event.type) || "";
      const props = (event && event.properties) || {};
      const info = props.info;
      const sid = props.sessionID || (info && info.sessionID) || (props.part && props.part.sessionID) || (info && info.id) || "";
      const sessionInfo = type.startsWith("session.") && info ? info : undefined;
      if (!(await isRoot(sid, sessionInfo))) return;
      if (type === "session.error") {
        const error = props.error || {};
        const token = error.name === "MessageAbortedError" ? "Interrupt" : "StopFailure";
        ended.set(sid, token);
        active.delete(sid);
        await pipe(token, { session_id: sid, cwd: directory, error: (error.data && error.data.message) || error.name || "" });
        return;
      }
      if (type === "session.status" && props.status && props.status.type === "busy") {
        if (!active.has(sid)) {
          active.add(sid); ended.delete(sid);
          await pipe("TurnStarted", { session_id: sid, cwd: directory });
        }
        return;
      }
      if (type === "message.part.updated") {
        const part = props.part;
        if (part && part.type === "tool" && part.callID && part.tool && part.state && part.state.status !== "pending" && part.state.input && !recordedTools.has(sid + "/" + part.callID)) {
          recordedTools.add(sid + "/" + part.callID);
          if (recordedTools.size > 2048) recordedTools.delete(recordedTools.values().next().value);
          await pipe("Transcript", { session_id: sid, cwd: directory, transcript: { kind: "tool", id: part.callID, name: part.tool, input: part.state.input } });
        }
        if (part && part.type === "text" && part.messageID) {
          (partText[part.messageID] = partText[part.messageID] || {})[part.id] = part.text || "";
        }
        return;
      }
      if (type === "message.updated") {
        const info = props.info;
        if (info && info.role === "assistant" && info.sessionID) {
          const prev = lastAssistant[info.sessionID];
          if (prev && prev !== info.id) delete partText[prev];
          lastAssistant[info.sessionID] = info.id;
        }
        return;
      }
      if (type === "session.idle" || (type === "session.status" && props.status && props.status.type === "idle")) {
        if (ended.has(sid) || !active.has(sid)) return;
        active.delete(sid);
        const mid = sid && lastAssistant[sid];
        const text = joinParts(mid && partText[mid]);
        if (mid) { delete partText[mid]; delete lastAssistant[sid]; }
        await pipe("Stop", { session_id: sid, assistant: text, cwd: directory });
        return;
      }
      const token = MAP[type];
      if (token) {
        if (token === "SessionEnd") { active.delete(sid); ended.delete(sid); }
        await pipe(token, { session_id: sid, cwd: directory });
      }
    },
    "chat.params": async (input, output) => {
      if (!active.has(input.sessionID) || ["title", "compaction"].includes(input.agent) || !(await isRoot(input.sessionID))) return;
      await pipe("Profile", {session_id: input.sessionID, cwd: directory, gtmux_profile: {
        model: input.model.id, provider: input.model.providerID, role: input.agent,
        variant: input.message?.variant || "", effort: typeof output.options?.reasoningEffort === "string" ? output.options.reasoningEffort : "",
      }});
    },
    "chat.message": async (input, output) => {
      const parts = (output && output.parts) || [];
      const text = parts.filter((p) => p && p.type === "text").map((p) => p.text).join("\n").trim();
      const sid = (output && output.message && output.message.sessionID) || "";
      if (text && await isRoot(sid)) {
        active.add(sid); ended.delete(sid);
        await pipe("Profile", {session_id: sid, cwd: directory, gtmux_profile: {
          model: input.model?.modelID || "", provider: input.model?.providerID || "", role: input.agent || "", variant: input.variant || "",
        }});
        await pipe("UserPromptSubmit", { session_id: sid, prompt: text, cwd: directory });
      }
    },
  };
};
`
	js := strings.ReplaceAll(tmpl, "%BT%", "`")
	js = strings.ReplaceAll(js, "%BIN%", strconv.Quote(bin))
	return js + strings.ReplaceAll(opencodeV2Plugin, strconv.Quote("__GTMUX_BIN__"), strconv.Quote(bin))
}

// configPath resolves where this agent's hooks file lives, honoring its env override.
func (inst agentInstaller) configPath() string {
	if inst.key == "opencode" {
		return filepath.Join(opencodeConfigDir(), "plugins", inst.file)
	}
	if inst.envDir != "" {
		if v := os.Getenv(inst.envDir); v != "" {
			base := v
			if inst.envSubpath != "" {
				base = filepath.Join(base, inst.envSubpath)
			}
			return filepath.Join(base, inst.file)
		}
	}
	return filepath.Join(homeDir(), inst.relDir, inst.file)
}

// hookCommand is the command string written for one binding.
func (inst agentInstaller) hookCommand(bin string, b agentHookBinding) string {
	return fmt.Sprintf("%s hook --agent %s %s", bin, inst.key, b.event)
}

// timeoutFor returns the timeout (ms) for a binding: long for feed events.
func (inst agentInstaller) timeoutFor(b agentHookBinding) int {
	if b.feed {
		return feedTimeoutMs
	}
	return inst.timeoutMs
}

// writeAgentHookFiles is the shared installation path, including multi-file plugins.
func writeAgentHookFiles(inst agentInstaller, bin string) error {
	if inst.plugin != nil {
		if inst.writePlugin == nil {
			return fmt.Errorf("no plugin writer registered for %s", inst.key)
		}
		return inst.writePlugin(inst, bin)
	}
	return updateAgentSettings(inst, inst.configPath(), bin, true)
}

// installAgentHooks writes (or removes) one non-Claude agent's hooks file.
// Idempotent and reversible, preserving any foreign hooks already present.
func installAgentHooks(inst agentInstaller, yes bool) int {
	if inst.key == "dsh" {
		return installDSHHooks(inst)
	}
	bin := selfPath()
	path := inst.configPath()
	if inst.plugin != nil {
		if err := writeAgentHookFiles(inst, bin); err != nil {
			i18n.Sae(fmt.Sprintf("failed to write %s: %v", path, err),
				fmt.Sprintf("写入 %s 失败：%v", path, err))
			return 1
		}
		i18n.Say(fmt.Sprintf("✓ installed the gtmux plugin for %s at %s", inst.display, path),
			fmt.Sprintf("✓ 已为 %s 在 %s 安装 gtmux 插件", inst.display, path))
		if inst.note != nil {
			i18n.Say("• "+inst.note(), "• "+inst.note())
		}
		i18n.Say(fmt.Sprintf("Done. Restart %s to load the plugin.", inst.display),
			fmt.Sprintf("完成。重启 %s 以加载插件。", inst.display))
		return 0
	}
	if err := updateAgentSettings(inst, path, bin, true); err != nil {
		i18n.Sae(fmt.Sprintf("failed to update %s: %v", path, err),
			fmt.Sprintf("更新 %s 失败：%v", path, err))
		return 1
	}
	i18n.Say(fmt.Sprintf("✓ registered 'gtmux hook' for %s in %s", inst.display, path),
		fmt.Sprintf("✓ 已为 %s 在 %s 注册 'gtmux hook'", inst.display, path))
	if inst.format == formatAgy && agyHookPolicyDisabled(path) {
		i18n.Say("The gtmux hook group is still disabled. Enable it in hooks.json to use these hooks.",
			"gtmux 这组 hook 仍处于停用状态。如需使用，请在 hooks.json 中启用。")
		return 0
	}
	if inst.note != nil {
		i18n.Say("• "+inst.note(), "• "+inst.note())
	}
	if hostplatform.Current().MenuBar && installedAppPath() == "" {
		i18n.Say("• install the menu-bar app to get desktop notifications: `gtmux install app` (or `gtmux doctor --fix`)",
			"• 安装菜单栏 app 才能收到桌面通知：`gtmux install app`（或 `gtmux doctor --fix`）")
	}
	i18n.Say(fmt.Sprintf("Done. Restart %s to load the hooks.", inst.display),
		fmt.Sprintf("完成。重启 %s 以加载 hook。", inst.display))
	return 0
}

// uninstallAgentHooks reverses installAgentHooks for one agent.
func uninstallAgentHooks(inst agentInstaller) int {
	if inst.key == "dsh" {
		if err := updateDSHPlugin(inst, "", false); err != nil {
			i18n.Sae(err.Error(), err.Error())
			return 1
		}
		return 0
	}
	path := inst.configPath()
	if inst.plugin != nil {
		// A plugin file is wholly gtmux's — remove it outright (no-op if absent).
		if err := removeOpencodePlugins(inst); err != nil {
			i18n.Sae(fmt.Sprintf("failed to remove %s: %v", path, err),
				fmt.Sprintf("删除 %s 失败：%v", path, err))
			return 1
		}
		i18n.Say(fmt.Sprintf("✓ removed the gtmux plugin for %s from %s", inst.display, path),
			fmt.Sprintf("✓ 已为 %s 从 %s 移除 gtmux 插件", inst.display, path))
		return 0
	}
	if err := updateAgentSettings(inst, path, "", false); err != nil {
		i18n.Sae(fmt.Sprintf("failed to update %s: %v", path, err),
			fmt.Sprintf("更新 %s 失败：%v", path, err))
		return 1
	}
	i18n.Say(fmt.Sprintf("✓ de-registered 'gtmux hook' for %s from %s", inst.display, path),
		fmt.Sprintf("✓ 已为 %s 从 %s 注销 'gtmux hook'", inst.display, path))
	return 0
}

// writeAgentPlugin writes a plugin file (creating its directory), for the plugin
// install model. The file is dedicated to gtmux, so a plain overwrite is correct.
func writeAgentPlugin(path, contents string) error {
	if err := state.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return state.WriteForeign(path, []byte(contents), 0o644)
}

// updateAgentSettings merges (install) or strips (uninstall) gtmux's entries in
// the agent's hooks file, preserving foreign entries and the file's other keys.
func updateAgentSettings(inst agentInstaller, path, bin string, install bool) error {
	if inst.format == formatKiroV3 {
		return updateKiroHooks(inst, path, bin, install)
	}
	if inst.format == formatAgy {
		return updateAgyHooks(inst, path, bin, install)
	}
	m, err := loadJSONObject(path)
	if err != nil {
		return err
	}
	if value, exists := m["hooks"]; exists {
		if _, valid := value.(map[string]any); !valid {
			return fmt.Errorf("hooks must be an object")
		}
	}
	hooks := asObject(m["hooks"])
	if install {
		for _, event := range inst.retired {
			list := removeAgentEntries(asArray(hooks[event]), inst.format)
			if len(list) == 0 {
				delete(hooks, event)
			} else {
				hooks[event] = list
			}
		}
		profileHooks := inst.key != "gemini" || supportsProfileHooks("gemini", profileVersionProbe("gemini"))
		for _, b := range inst.bindings {
			list := removeAgentEntries(asArray(hooks[b.key]), inst.format)
			if b.event != "Profile" || profileHooks {
				list = append(list, inst.entry(bin, b))
			}
			if len(list) == 0 {
				delete(hooks, b.key)
			} else {
				hooks[b.key] = list
			}
		}
	} else if !stripHookCommands(hooks, inst.format) {
		return nil
	}
	backupFile(path)

	// Remove a dedicated profile only when the remaining metadata is
	// exactly the wrapper generated by gtmux.
	if !install && inst.dedicated && len(hooks) == 0 && inst.format == formatKiro &&
		len(m) == 4 && m["name"] == "gtmux" && m["description"] == "gtmux notification + radar bridge hooks for Kiro CLI." &&
		len(asArray(m["tools"])) == 1 && asArray(m["tools"])[0] == "*" {
		return os.Remove(path)
	}

	if len(hooks) == 0 {
		delete(m, "hooks")
	} else {
		m["hooks"] = hooks
	}
	applyFormatWrapper(inst, m, install, len(hooks) > 0)
	if len(m) == 0 {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	return writeJSONObject(path, m)
}

// codexHookTimeoutSec bounds a Codex SYNC command hook (in SECONDS). Codex 0.146.0 does not
// support async hooks, so gtmux installs codex hooks synchronously; a sync hook blocks the
// turn until it returns, so this is a small backstop for the case a `gtmux hook` invocation
// wedges (the normal path detaches its slow work and returns in milliseconds). 3s matches
// Codex's own SessionEnd timeout clamp.
const codexHookTimeoutSec = 3

// entry builds the install entry for a binding in the installer's format.
func (inst agentInstaller) entry(bin string, b agentHookBinding) map[string]any {
	cmd := inst.hookCommand(bin, b)
	switch inst.format {
	case formatNested:
		return map[string]any{"hooks": []any{map[string]any{
			"type": "command", "command": cmd, "timeout": inst.timeoutFor(b),
		}}}
	case formatCodex:
		// Codex's `timeout` is in SECONDS. Codex 0.146.0 does NOT support async command hooks
		// ("async hooks are not supported yet" — it SKIPS every async:true handler except
		// SessionEnd), so async:true meant UserPromptSubmit/Stop NEVER fired and the receipt
		// channel was dead. Install SYNC (no async) — the only way they fire. A sync hook
		// BLOCKS Codex's turn until it returns, so `gtmux hook`'s codex path record-and-DETACHES
		// its slow work (see hook.Run / detachIfCodex) and we cap the timeout small (matching
		// Codex's own SessionEnd 3s clamp) as a wedge backstop.
		return map[string]any{"hooks": []any{map[string]any{
			"type": "command", "command": cmd, "timeout": codexHookTimeoutSec,
		}}}
	case formatKiro:
		return map[string]any{"command": cmd, "timeout_ms": inst.timeoutFor(b)}
	case formatCopilot:
		// Copilot's handler is a flat {type, bash, timeoutSec} — timeout in SECONDS.
		return map[string]any{"type": "command", "bash": cmd, "timeoutSec": inst.timeoutFor(b) / 1000}
	case formatKiroV3:
		return map[string]any{"name": "gtmux-" + b.key, "trigger": b.key,
			"action":  map[string]any{"type": "command", "command": cmd},
			"timeout": inst.timeoutFor(b) / 1000, "enabled": true}
	default: // formatFlat
		return map[string]any{"command": cmd}
	}
}

// Walk stored events, including former bindings. Leave metadata, empty
// lists and foreign handlers intact even when they share a matcher.
func stripHookCommands(events map[string]any, format agentHookFormat) bool {
	changed := false
	for event, value := range events {
		list := asArray(value)
		if len(list) == 0 {
			continue
		}
		kept, nested := list, false
		if format == formatNested || format == formatCodex || format == formatAgy {
			kept, nested = removeNestedCommands(list)
		}
		if format != formatNested && format != formatCodex {
			kept = removeAgentEntries(kept, format)
		}
		if !nested && len(kept) == len(list) {
			continue
		}
		changed = true
		if len(kept) == 0 {
			delete(events, event)
		} else {
			events[event] = kept
		}
	}
	return changed
}

// removeAgentEntries strips gtmux commands from one event's entry list, dropping
// emptied entries and keeping everything foreign — in the given format's shape.
func removeAgentEntries(list []any, format agentHookFormat) []any {
	if format == formatNested || format == formatCodex {
		return removeGtmuxEntries(list) // {"hooks":[{"command":…}]} shape
	}
	// flat / kiro carry the command in "command"; copilot carries it in "bash".
	cmdKey := "command"
	if format == formatCopilot {
		cmdKey = "bash"
	}
	out := make([]any, 0, len(list))
	for _, raw := range list {
		entry, ok := raw.(map[string]any)
		if ok && isGtmuxHookCommand(asString(entry[cmdKey])) {
			continue
		}
		out = append(out, raw)
	}
	return out
}

// applyFormatWrapper sets/clears the file-root keys a format requires beside the
// hooks map: flat's version, kiro's agent-def fields (only when absent).
func applyFormatWrapper(inst agentInstaller, m map[string]any, install, haveHooks bool) {
	switch inst.format {
	case formatFlat, formatCopilot:
		if install && haveHooks {
			m["version"] = 1
		} else if !haveHooks && len(m) == 1 && m["version"] == float64(1) {
			delete(m, "version")
		}
	case formatKiro:
		if install {
			if _, ok := m["name"]; !ok {
				m["name"] = "gtmux"
			}
			if _, ok := m["description"]; !ok {
				m["description"] = "gtmux notification + radar bridge hooks for Kiro CLI."
			}
			if _, ok := m["tools"]; !ok {
				m["tools"] = []any{"*"}
			}
		}
	}
}
