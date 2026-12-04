package app

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"github.com/chenchaoyi/gtmux/internal/diag"
	"github.com/chenchaoyi/gtmux/internal/knowledge"
	"io"
	"os"
	"path"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/chenchaoyi/gtmux/internal/agentenv"
	"github.com/chenchaoyi/gtmux/internal/agents"
	"github.com/chenchaoyi/gtmux/internal/dispatch"
	"github.com/chenchaoyi/gtmux/internal/dispatchbridge"
	"github.com/chenchaoyi/gtmux/internal/driver"
	"github.com/chenchaoyi/gtmux/internal/events"
	"github.com/chenchaoyi/gtmux/internal/hostplatform"
	"github.com/chenchaoyi/gtmux/internal/hqpane"
	"github.com/chenchaoyi/gtmux/internal/i18n"
	"github.com/chenchaoyi/gtmux/internal/limits"
	"github.com/chenchaoyi/gtmux/internal/radar"
	"github.com/chenchaoyi/gtmux/internal/resume"
	"github.com/chenchaoyi/gtmux/internal/routing"
	"github.com/chenchaoyi/gtmux/internal/state"
	"github.com/chenchaoyi/gtmux/internal/terminal"
	"github.com/chenchaoyi/gtmux/internal/tmux"
	"github.com/chenchaoyi/gtmux/internal/transcript"
)

// spawnJSON is the `gtmux spawn --json` contract.
type spawnJSON struct {
	TaskID     string `json:"task_id,omitempty"`
	MatterID   string `json:"matter_id,omitempty"`
	Membership string `json:"membership,omitempty"`
	PaneID     string `json:"pane_id"`
	// Loc is the LIVE tmux locator session:window.pane — the window's tmux number,
	// recomputed each read so it stays correct under renumber-windows (never baked
	// into the name). Title is the window/pane purpose slug. Together they are the
	// standard handle for a spawned window: "<loc> (%pane) · <title>".
	Loc       string `json:"loc,omitempty"`
	Title     string `json:"title,omitempty"`
	Session   string `json:"session"`
	Preset    string `json:"preset,omitempty"`
	Agent     string `json:"agent,omitempty"`
	Model     string `json:"model,omitempty"`
	Effort    string `json:"effort,omitempty"`
	Delivered bool   `json:"delivered"`
	State     string `json:"state"`
	// JudgedBy attributes the verdict to its evidence layer — "driver" (the
	// agent's submit event on the session-events stream) or "screen" (Layer-1
	// screen read) — so a misjudged delivery can be pinned to the layer that erred.
	JudgedBy string `json:"judged_by,omitempty"`
	Evidence string `json:"evidence,omitempty"`
}

// cmdSpawn implements `gtmux spawn` — verified programmatic dispatch. It launches a
// coding agent (new session / reuse --pane / --worktree), through the network proxy
// by construction, waits for it to come up, delivers the task with land-verification,
// and records the dispatch in the ledger. See openspec agent-dispatch.
func cmdSpawn(args []string) int {
	spawnActed = false
	rc := spawnRun(args)
	if rc == 1 && !spawnActed {
		diag.Did("act.spawn", "", diag.Failed, "an agent was not launched", "exit", rc)
	}
	return rc
}

// spawnActed says spawnReport recorded this run's act, so cmdSpawn records only a run
// that failed before it got that far.
var spawnActed bool

func spawnRun(args []string) int {
	var (
		paneFlag, worktree, preset, model, effort, agent, cwd, title, goalFile, matter string
		agentExplicit, noOpen, headless, oneshot, force, asJSON, injectKB              bool
		timeout                                                                        time.Duration
		goalParts                                                                      []string
	)
	agent = "claude"
	for i := 0; i < len(args); i++ {
		a := args[i]
		needVal := func(flag string) (string, bool) {
			if i+1 >= len(args) {
				i18n.Sae("gtmux spawn: "+flag+" needs a value", "gtmux spawn: "+flag+" 需要参数值")
				return "", false
			}
			i++
			return args[i], true
		}
		needEqVal := func(flag, prefix string) (string, bool) {
			v := strings.TrimPrefix(a, prefix)
			if v == "" {
				i18n.Sae("gtmux spawn: "+flag+" needs a value", "gtmux spawn: "+flag+" 需要参数值")
				return "", false
			}
			return v, true
		}
		switch {
		case a == "-h" || a == "--help":
			spawnHelp(os.Stdout)
			return 0
		case a == "--pane":
			v, ok := needVal("--pane")
			if !ok {
				return 2
			}
			paneFlag = v
		case strings.HasPrefix(a, "--pane="):
			v, ok := needEqVal("--pane", "--pane=")
			if !ok {
				return 2
			}
			paneFlag = v
		case a == "--worktree" || a == "--wt":
			v, ok := needVal(a)
			if !ok {
				return 2
			}
			worktree = v
		case strings.HasPrefix(a, "--worktree="):
			v, ok := needEqVal("--worktree", "--worktree=")
			if !ok {
				return 2
			}
			worktree = v
		case strings.HasPrefix(a, "--wt="):
			v, ok := needEqVal("--wt", "--wt=")
			if !ok {
				return 2
			}
			worktree = v
		case a == "--preset":
			v, ok := needVal("--preset")
			if !ok {
				return 2
			}
			preset = v
		case strings.HasPrefix(a, "--preset="):
			v, ok := needEqVal("--preset", "--preset=")
			if !ok {
				return 2
			}
			preset = v
		case a == "--model" || a == "-m":
			v, ok := needVal(a)
			if !ok {
				return 2
			}
			model = v
		case strings.HasPrefix(a, "--model="):
			v, ok := needEqVal("--model", "--model=")
			if !ok {
				return 2
			}
			model = v
		case a == "--effort":
			v, ok := needVal("--effort")
			if !ok {
				return 2
			}
			effort = v
		case strings.HasPrefix(a, "--effort="):
			v, ok := needEqVal("--effort", "--effort=")
			if !ok {
				return 2
			}
			effort = v
		case a == "--agent":
			v, ok := needVal("--agent")
			if !ok {
				return 2
			}
			agent = v
			agentExplicit = true
		case strings.HasPrefix(a, "--agent="):
			v, ok := needEqVal("--agent", "--agent=")
			if !ok {
				return 2
			}
			agent = v
			agentExplicit = true
		case a == "--cwd":
			v, ok := needVal("--cwd")
			if !ok {
				return 2
			}
			cwd = v
		case strings.HasPrefix(a, "--cwd="):
			v, ok := needEqVal("--cwd", "--cwd=")
			if !ok {
				return 2
			}
			cwd = v
		case a == "--title":
			v, ok := needVal("--title")
			if !ok {
				return 2
			}
			title = v
		case strings.HasPrefix(a, "--title="):
			v, ok := needEqVal("--title", "--title=")
			if !ok {
				return 2
			}
			title = v
		case a == "--matter":
			v, ok := needVal("--matter")
			if !ok || v == "" {
				return 2
			}
			matter = v
		case strings.HasPrefix(a, "--matter="):
			v, ok := needEqVal("--matter", "--matter=")
			if !ok {
				return 2
			}
			matter = v
		case a == "--goal-file":
			v, ok := needVal("--goal-file")
			if !ok || v == "" {
				return 2
			}
			goalFile = v
		case strings.HasPrefix(a, "--goal-file="):
			v, ok := needEqVal("--goal-file", "--goal-file=")
			if !ok {
				return 2
			}
			goalFile = v
		case a == "--no-open":
			noOpen = true
		case a == "--headless":
			// Background heavy work (B/B2): no terminal tab pops, the window is marked
			// background — but the pane still exists, so it stays proxied, land-verified,
			// tracked, and reapable like any dispatch.
			headless, noOpen = true, true
		case a == "--oneshot":
			// One-shot non-interactive worker through the agent driver's headless
			// mode (agent-drivers P5): the goal travels as argv, lifecycle truth
			// comes from the structured output stream + exit code. Distinct from
			// --headless (which only suppresses the terminal tab): a one-shot run
			// cannot be taken over — its pane is watch-only until it exits.
			oneshot = true
		case a == "--force":
			force = true
		case a == "--inject-kb":
			injectKB = true
		case a == "--json":
			asJSON = true
		case a == "--timeout":
			v, ok := needVal("--timeout")
			if !ok {
				return 2
			}
			d, err := time.ParseDuration(v)
			if err != nil || d <= 0 {
				i18n.Sae("gtmux spawn: invalid --timeout duration '"+v+"'",
					"gtmux spawn: 无效的 --timeout 时长 '"+v+"'")
				return 2
			}
			timeout = d
		case strings.HasPrefix(a, "--timeout="):
			v, ok := needEqVal("--timeout", "--timeout=")
			if !ok {
				return 2
			}
			d, err := time.ParseDuration(v)
			if err != nil || d <= 0 {
				i18n.Sae("gtmux spawn: invalid --timeout duration '"+v+"'",
					"gtmux spawn: 无效的 --timeout 时长 '"+v+"'")
				return 2
			}
			timeout = d
		case strings.HasPrefix(a, "-") && a != "-":
			i18n.Sae("gtmux spawn: unknown option '"+a+"'", "gtmux spawn: 未知选项 '"+a+"'")
			return 2
		default:
			goalParts = append(goalParts, a)
		}
	}
	goal, rc := spawnGoal(goalFile, goalParts, os.Stdin)
	if rc != 0 {
		return rc
	}
	if err := validateSpawnMatter(workspaceStore(), matter); err != nil {
		fmt.Fprintln(os.Stderr, "gtmux spawn:", err)
		return 2
	}
	profile := routing.Profile{Agent: agent, Model: model, Effort: effort}
	var routeRes routing.Result
	hasRoute := false
	if preset != "" || effort != "" {
		req := routing.Request{
			For:          "spawn",
			Preset:       preset,
			Model:        model,
			Effort:       effort,
			DefaultAgent: "claude",
		}
		if agentExplicit || preset == "" {
			req.Agent = agent
		}
		resolved, err := routing.ResolveLive(req)
		if err != nil {
			fmt.Fprintln(os.Stderr, "gtmux spawn:", err)
			return 2
		}
		routeRes = resolved
		hasRoute = true
		profile = resolved.Profile
		preset = resolved.Preset
		agent = resolved.Profile.Agent
		model = resolved.Profile.Model
		effort = resolved.Profile.Effort
	}
	if agent == "dsh" && paneFlag == "" {
		if oneshot || model != "" || effort != "" {
			i18n.Sae("DSH terminal spawn does not accept --oneshot, --model, or --effort; choose the model in dst.", "DSH 终端派发暂不接受 --oneshot、--model 或 --effort；请在 dst 中选择模型。")
			return 2
		}
		profile, oldProfile, configuredProfile, profileErr := prepareDSTProfile(agentInstallers["dsh"], true)
		if lookTool("dst") == "" || profile == "" || profileErr != nil || string(oldProfile) != string(configuredProfile) || rowDSHHook(agentInstallers["dsh"]).status != stOK {
			i18n.Sae("Install dst and run gtmux install hooks --agent dsh before spawning a DSH terminal.", "请先安装 dst 并运行 gtmux install hooks --agent dsh，再启动 DSH 终端。")
			return 2
		}
	}
	started := time.Now().Unix()
	bindingToken := ""
	explicitSID := ""
	if matter != "" && paneFlag != "" {
		if rec, ok := resume.LoadLive(tmux.Display(paneFlag, "#{session_name}:#{window_index}.#{pane_index}")); ok && rec.Agent == agent {
			explicitSID = rec.SessionID
		}
	}
	record := func(id string, task dispatch.Task) string {
		task.MatterID = matter
		task.MatterBinding = bindingToken
		task.Preset = preset
		task.Effort = effort
		if matter != "" && (task.Delivered || task.State == string(dispatch.StateQueued)) {
			loc := tmux.Display(task.Pane, "#{session_name}:#{window_index}.#{pane_index}")
			if rec, ok := resume.LoadLive(loc); ok && rec.Agent == agent && (rec.UpdatedAt >= started || explicitSID != "" && rec.SessionID == explicitSID) {
				task.MatterSessionID, task.MatterHomeID = rec.SessionID, rec.HomeID
				if rec.Agent == "codex" && task.MatterHomeID == "" {
					task.MatterHomeID = transcript.CodexHomeID()
				}
			}
		}
		return recordDispatch(id, task)
	}
	// --oneshot is accepted ONLY for an agent whose driver has the headless
	// capability — an explicit refusal, never a silent degrade to an interactive
	// spawn (the caller asked for structured lifecycle guarantees).
	if oneshot && driver.For(agent).Headless == nil {
		i18n.Sae("gtmux spawn: --oneshot needs a headless-capable agent ('"+agent+"' has no headless mode); drop --oneshot for an interactive spawn",
			"gtmux spawn: --oneshot 需要具备 headless 能力的 agent（'"+agent+"' 没有）；去掉 --oneshot 改用交互式派发")
		return 2
	}
	if tmux.Bin == "" {
		i18n.Sae("tmux not installed (brew install tmux)", "未安装 tmux（brew install tmux）")
		return 1
	}

	// hq-home-quarantine: a worker must NEVER run in the HQ home. The home's
	// AGENTS.md is the supervisor charter — an agent launched there reads it and
	// starts impersonating HQ (spawning more workers: the recursion incident).
	// Without --cwd the new session inherits the CALLER's cwd, which for a spawn
	// issued from the HQ pane IS the HQ home — so the default is exactly the trap.
	// Hard refusal, with the fix in the message.
	if dir, bad := spawnDirInHQHome(paneFlag, cwd); bad {
		i18n.Sae("gtmux spawn: refusing to run a worker in the HQ home ("+dir+"): its AGENTS.md is the HQ charter, so the worker would take itself for HQ. Pass --cwd <project dir>.",
			"gtmux spawn: 拒绝在 HQ 主目录（"+dir+"）里跑执行 session：那里的 AGENTS.md 是 HQ 章程，worker 会误当自己是 HQ。请加 --cwd <项目目录>。")
		return 2
	}

	tune := dispatch.LoadTuning()
	if timeout > 0 {
		tune.DeliverTimeout = int64(timeout.Seconds())
	}

	// Pre-flight (advisory — warns, never blocks). Silenced in --json mode.
	var injectedKB knowledge.ConsultResult
	dispatchGoal := goal
	if injectKB {
		var block string
		injectedKB, block = buildSpawnKBInjection(cwd, goal)
		if block != "" {
			dispatchGoal = goal + "\n\n" + block
			if !asJSON {
				ids := make([]string, 0, len(injectedKB.Items))
				for _, it := range injectedKB.Items {
					ids = append(ids, it.ID)
				}
				i18n.Say("• injected KB context ("+strconv.Itoa(len(ids))+" card(s)): "+strings.Join(ids, ", "),
					"• 已附带知识库上下文（"+strconv.Itoa(len(ids))+" 张卡片）："+strings.Join(ids, ", "))
			}
		}
	}
	if !asJSON {
		if hasRoute {
			routeLine := routeRes.Profile.Agent
			if routeRes.Preset != "" {
				routeLine = routeRes.Preset + " → " + routeLine
			}
			if routeRes.Profile.Model != "" {
				routeLine += " (" + routeRes.Profile.Model + ")"
			}
			if routeRes.Profile.Effort != "" {
				routeLine += " effort=" + routeRes.Profile.Effort
			}
			if routeRes.Reason != "" {
				routeLine += " · " + routeRes.Reason
			}
			i18n.Say("• route: "+routeLine, "• 路由："+routeLine)
		}
		spawnPreflight(model, cwd, goal)
	}

	// Target a pane: reuse --pane, RESUME a previous attempt's undelivered session, or
	// create a fresh session (optionally in a worktree).
	pane, session, ownSession, wtPath, branch, resumeID, rc, launchErr := spawnTargetWithProfile(paneFlag, worktree, cwd, dispatchGoal, profile, title, noOpen, headless, oneshot, asJSON, matter)
	if rc != 0 {
		return rc
	}
	// The launch line could not be typed into a pane spawn has already chosen or made.
	// Recorded like a ready-timeout, with the full handle: a session it created stays
	// reclaimable and the next identical spawn adopts it instead of making another, and a
	// pane it reused keeps its owner (%12's review of #1423).
	if launchErr != nil {
		res := dispatch.Result{State: dispatch.StateFailed,
			Evidence: "the launch line could not be typed into " + pane + ": " + launchErr.Error()}
		taskID := record(resumeID, dispatch.Task{
			Pane: pane, Session: session, Agent: agent, Model: model,
			Cwd: cwd, Worktree: wtPath, Branch: branch, Goal: radar.Snip(goal, 200),
			Delivered: false, State: string(res.State),
			OwnSession: ownSession, Source: dispatch.SourceHQDispatched,
		})
		return spawnFail(asJSON, taskID, pane, session, res)
	}

	// One-shot: the goal already traveled as argv inside the launch command — there
	// is nothing to paste and nothing to land-verify (the receipt is free by
	// construction). Lifecycle truth arrives from the runner's stream/exit-code
	// records; the dispatch is tracked and reapable like any other.
	if oneshot {
		res := dispatch.Result{Delivered: true, State: dispatch.StateLanded,
			JudgedBy: dispatch.JudgedByDriver, Evidence: "one-shot: goal delivered to the runner"}
		dispatch.MarkAwaited(pane)
		taskID := record(resumeID, dispatch.Task{
			Pane: pane, Session: session, Agent: agent, Model: model,
			Cwd: cwd, Worktree: wtPath, Branch: branch, Goal: radar.Snip(goal, 200),
			Delivered: true, State: string(res.State),
			OwnSession: ownSession, Source: dispatch.SourceHQDispatched,
		})
		return spawnReport(asJSON, taskID, pane, session, res)
	}

	// Delivery is a four-state handshake: launched → ready → content-verified →
	// submitted. WaitAgentReady is the READY gate — it blocks until the composer is
	// input-ready and settled (no startup/trust gate, no boot banner, two stable
	// captures), NOT merely until the agent process is up. Pasting a long goal before
	// that truncates it and swallows the Enter. On timeout we FAIL with the pane's
	// capture as evidence and never paste into a not-ready pane.
	if !dispatchbridge.WaitAgentReady(pane, agent, time.Duration(tune.ReadyTimeout)*time.Second) {
		// The ledger entry is written even here. A ready-timeout leaves a live, EMPTY
		// session behind, and an unrecorded one is invisible to both `gtmux reap` and the
		// resume path above — which is precisely how two failed dispatches left two orphan
		// sessions nobody could reclaim. Recorded, the next identical spawn adopts it.
		res := dispatch.Result{State: dispatch.StateFailed,
			Evidence: readyTimeoutEvidence(pane, agent)}
		taskID := record(resumeID, dispatch.Task{
			Pane: pane, Session: session, Agent: agent, Model: model,
			Cwd: cwd, Worktree: wtPath, Branch: branch, Goal: radar.Snip(goal, 200),
			Delivered: false, State: string(res.State),
			OwnSession: ownSession, Source: dispatch.SourceHQDispatched,
		})
		return spawnFail(asJSON, taskID, pane, session, res)
	}

	// content-verified + submitted: Deliver pastes atomically (bracketed paste-buffer),
	// confirms the FULL goal (head AND tail) holds before Enter, and re-confirms a
	// swallowed Enter without a blind re-paste. Reused as-is (send-submit-reliability);
	// it now runs against a READY composer, so a "fragment" verdict is a real drop, not
	// a mid-boot repaint.
	payload := spawnBindingPayload(pane, agent, dispatchGoal+"\n\n"+relayContext)
	bindingToken = transcript.SessionBindingToken(payload)
	res := dispatch.Deliver(dispatchbridge.DispatchIO(pane, agent), dispatchbridge.DeliverOpts(pane, agent, force, tune), payload)
	// The sender's side of the story, exactly as `gtmux send` records it
	// (hq-action-journal). It was missing here, which left the audit trail able to
	// account for every hand-typed delivery and none of the DISPATCHED ones — the
	// larger half. A reader asking "who put this prompt in the pane" got no answer for
	// the one case gtmux itself caused (issue #1160).
	events.AuditSend(pane, string(res.State), goal, time.Now().Unix())

	// HQ awaits this dispatch's completion (done-wake-keyed-on-awaited): mark the pane so
	// its next `done` wakes HQ immediately even if the pane is attended.
	if res.Delivered {
		dispatch.MarkAwaited(pane)
	}

	// Record the dispatch (even on failure, so a created session/worktree is reclaimable).
	taskID := ""
	if ownSession || wtPath != "" || res.Delivered {
		taskID = record(resumeID, dispatch.Task{
			Pane: pane, Session: session, Agent: agent, Model: model,
			Cwd: cwd, Worktree: wtPath, Branch: branch, Goal: radar.Snip(goal, 200),
			Delivered: res.Delivered, State: string(res.State), OwnSession: ownSession,
			Source: dispatch.SourceHQDispatched,
		})
	}
	if res.Delivered && len(injectedKB.Items) > 0 {
		recordSpawnKBUsage(taskID, pane, injectedKB)
	}

	return spawnReport(asJSON, taskID, pane, session, res)
}

// spawnGoal resolves the dispatch goal from either the FILE channel (`--goal-file
// <path|->`) or the positional argv words — never both.
//
// The file channel exists because argv is not a safe carrier for a natural-language
// instruction: the caller's shell parses it first, so a backtick spans gets EXECUTED
// inside double quotes, a `$word` is expanded, and a newline ends the command. The file
// path has no shell on it at all — bytes go file → here → `tmux load-buffer -` (a pipe)
// → the agent's input box. A conflict is an ERROR rather than a precedence rule: when a
// caller supplies both, which one they meant is genuinely unknown.
func spawnGoal(goalFile string, goalParts []string, stdin io.Reader) (string, int) {
	positional := strings.TrimSpace(strings.Join(goalParts, " "))
	if goalFile == "" {
		if positional == "" {
			return "", spawnUsage()
		}
		return positional, 0
	}
	if positional != "" {
		i18n.Sae("gtmux spawn: --goal-file and a positional goal are mutually exclusive; pass one of them",
			"gtmux spawn: --goal-file 与位置参数任务只能二选一")
		return "", 2
	}
	goal, err := dispatch.ReadPayload(goalFile, stdin)
	if err != nil {
		i18n.Sae("gtmux spawn: --goal-file: "+err.Error(), "gtmux spawn: --goal-file: "+err.Error())
		return "", 2
	}
	return goal, 0
}

// recordDispatch writes the ledger entry for this dispatch, UPDATING the entry of a
// resumed prior attempt (id != "") instead of adding a second one. A retry has to
// converge on ONE ledger row per dispatch — otherwise every failed attempt leaves its
// own row and `gtmux tasks` accumulates ghosts of the same task. The original
// CreatedAt/FirstSeen are preserved so the attention ledger keeps the dispatch's real age.
func recordDispatch(id string, t dispatch.Task) string {
	now := time.Now()
	if id != "" {
		if prev, ok := dispatch.LoadTask(id); ok {
			t.ID, t.CreatedAt, t.FirstSeen = prev.ID, prev.CreatedAt, prev.FirstSeen
			t.SnoozeUntil = prev.SnoozeUntil
		}
	}
	if t.ID == "" {
		t.ID = dispatch.NewID(now.UnixNano())
	}
	if t.CreatedAt == 0 {
		t.CreatedAt = now.Unix()
	}
	t.LastUpdate = now.Unix()
	_ = dispatch.AddTask(t)
	return t.ID
}

// spawnTarget resolves the destination pane, creating a session/worktree as needed
// and launching the agent through the proxy (for --oneshot, the headless runner —
// the goal rides the launch command itself). Returns the pane, session, whether we
// created the session, the worktree path/branch, and a non-zero rc on failure.
// spawnDirInHQHome reports whether this spawn would put a worker in the HQ home —
// the directory whose AGENTS.md is the supervisor charter. Three routes in: an
// explicit --cwd naming it, NO --cwd (the session inherits the caller's cwd — the
// exact trap when HQ itself dispatches), or --pane reuse of a pane sitting there.
// Comparison is symlink-normalized via hqpane.SameDir.
func spawnDirInHQHome(paneFlag, cwd string) (dir string, bad bool) {
	home := state.HQHome()
	if paneFlag != "" {
		if p := tmux.Display(paneFlag, "#{pane_current_path}"); hqpane.SameDir(p, home) {
			return p, true
		}
		return "", false
	}
	eff := cwd
	if eff == "" {
		wd, err := os.Getwd()
		if err != nil {
			return "", false
		}
		eff = wd
	}
	if hqpane.SameDir(eff, home) {
		return eff, true
	}
	return "", false
}

func spawnTarget(paneFlag, worktree, cwd, goal, agent, model, title string, noOpen, headless, oneshot, asJSON bool, matters ...string) (pane, session string, ownSession bool, wtPath, branch, resumeID string, rc int, launchErr error) {
	return spawnTargetWithProfile(paneFlag, worktree, cwd, goal, routing.Profile{Agent: agent, Model: model}, title, noOpen, headless, oneshot, asJSON, matters...)
}

func spawnTargetWithProfile(paneFlag, worktree, cwd, goal string, profile routing.Profile, title string, noOpen, headless, oneshot, asJSON bool, matters ...string) (pane, session string, ownSession bool, wtPath, branch, resumeID string, rc int, launchErr error) {
	agent := profile.Agent
	launch := func(pane string) error { launchAgentWithProfile(pane, profile); return nil }
	if oneshot {
		cmd, staged, err := oneshotCommandWithProfile(profile, goal)
		if err != nil {
			i18n.Sae("gtmux spawn: --oneshot could not stage its goal ("+err.Error()+"); nothing was launched",
				"gtmux spawn: --oneshot 无法暂存任务内容（"+err.Error()+"）；什么都没有启动")
			return "", "", false, "", "", "", 1, nil
		}
		launched := false
		defer func() {
			if !launched && staged != "" {
				_ = os.Remove(staged) // never typed: the staged goal is nobody's now
			}
		}()
		launch = func(pane string) error {
			if err := oneshotLaunch(pane, cmd); err != nil {
				return err
			}
			launched = true
			return nil
		}
	}
	// Reuse an existing pane.
	if paneFlag != "" {
		if tmux.Display(paneFlag, "#{pane_id}") == "" {
			i18n.Sae("gtmux spawn: pane "+paneFlag+" not found", "gtmux spawn: 找不到 pane "+paneFlag)
			return "", "", false, "", "", "", 1, nil
		}
		pane = tmux.Display(paneFlag, "#{pane_id}")
		session = tmux.Display(paneFlag, "#{session_name}")
		bareShell := dispatchbridge.ShellCommands[tmux.Display(pane, "#{pane_current_command}")]
		// A one-shot is a shell COMMAND: it can only be typed into a bare shell —
		// never into a pane already running an agent (that would paste a shell line
		// into a composer).
		if oneshot && !bareShell {
			i18n.Sae("gtmux spawn: --oneshot needs a bare-shell pane ("+pane+" is running something)",
				"gtmux spawn: --oneshot 需要空 shell 的 pane（"+pane+" 正在运行程序）")
			return "", "", false, "", "", "", 1, nil
		}
		// If the pane already runs an agent, deliver into it (skip launch); else launch.
		if bareShell {
			if err := launch(pane); err != nil {
				return pane, session, false, "", "", "", 0, err
			}
		}
		nameDispatchWindow(pane, spawnSlug(title, "", goal), headless) // task-named for a readable fleet
		return pane, session, false, "", "", "", 0, nil
	}

	// Acquire a worktree if requested. AddWorktree is idempotent, so re-running a
	// dispatch whose first attempt already created the worktree ADOPTS it instead of
	// failing on the occupied path.
	runDir := cwd
	var wt dispatch.Worktree
	if worktree != "" {
		acquired, err := dispatch.AddWorktree(cwd, worktree)
		if err != nil {
			i18n.Sae("gtmux spawn: worktree: "+err.Error(), "gtmux spawn: worktree 失败："+err.Error())
			return "", "", false, "", "", "", 1, nil
		}
		wt = acquired
		wtPath, branch, runDir = wt.Path, wt.Branch, wt.Path
		if !asJSON {
			if wt.Reused {
				i18n.Say("• worktree "+wt.Path+" ("+wt.Branch+"), reused",
					"• 复用已有 worktree "+wt.Path+"（"+wt.Branch+"）")
			} else {
				i18n.Say("• worktree "+wt.Path+" ("+wt.Branch+")", "• 已建 worktree "+wt.Path+"（"+wt.Branch+"）")
			}
		}
		// On stderr in both modes: a --json caller (HQ) reads it too, and the agent is
		// about to start work on that base.
		if en, zh := worktreeBaseNote(wt.Branch, wt.Path, wt.Base); en != "" {
			i18n.Sae(en, zh)
		}
	}

	// RESUME a previous attempt that created a session but never delivered its goal —
	// the state a crashed/timed-out dispatch leaves behind. Without this, re-running the
	// identical command parked a SECOND empty session beside the first (the session name
	// was merely uniquified), and every retry made the cleanup bigger.
	name := spawnSessionName(title, branch, goal)
	matter := ""
	if len(matters) > 0 {
		matter = matters[0]
	}
	if prev, ok := dispatch.ResumableTask(wtPath, name); ok && prev.MatterID == matter {
		if live := tmux.Display(prev.Pane, "#{pane_id}"); live == prev.Pane {
			if !asJSON {
				i18n.Say("• resuming the previous attempt in "+prev.Pane+" (goal was never delivered)",
					"• 复用上次未送达的派活 "+prev.Pane+"（目标此前没投递成功）")
			}
			// The prior attempt may have died before or during launch, leaving a bare
			// shell; relaunch then. A pane already running the agent is left alone.
			if dispatchbridge.ShellCommands[tmux.Display(prev.Pane, "#{pane_current_command}")] {
				if err := launch(prev.Pane); err != nil {
					return prev.Pane, tmux.Display(prev.Pane, "#{session_name}"), true, wtPath, branch, prev.ID, 0, err
				}
			}
			nameDispatchWindow(prev.Pane, spawnSlug(title, branch, goal), headless)
			return prev.Pane, tmux.Display(prev.Pane, "#{session_name}"), true, wtPath, branch, prev.ID, 0, nil
		}
	}

	// Terminal clients start as the new pane command, so shell initialization
	// cannot swallow their launch Enter. Existing panes retain the usual path.
	directCommand := ""
	if manifest, known := agents.For(agent); known && len(manifest.TerminalClients) > 0 && !oneshot {
		directCommand = agentenv.Launch(agentLaunchCommandWithProfile(profile))
	}
	// Create a detached session (named from the branch/goal), optionally in runDir.
	create := newSessionArgs(uniqueSessionName(name, sessionExists))
	startDir := runDir
	if startDir == "" {
		startDir = sessionStartDir() // never "/" when serve or the menu bar spawns
	}
	if startDir != "" {
		create = append(create, "-c", startDir)
	}
	if directCommand != "" {
		create = append(create, directCommand)
	}
	created, err := tmux.Run(create...)
	if err != nil || created == "" {
		// Name collision / bad name → let tmux auto-name.
		auto := []string{"new-session", "-d", "-P", "-F", "#{session_name}"}
		if startDir != "" {
			auto = append(auto, "-c", startDir)
		}
		if directCommand != "" {
			auto = append(auto, directCommand)
		}
		created, err = tmux.Run(auto...)
	}
	if err != nil || created == "" {
		// Nothing survived that a re-run could adopt, so roll back what THIS call made.
		rollbackWorktree(wt, asJSON)
		i18n.Sae("gtmux spawn: failed to create a session", "gtmux spawn: 创建 session 失败")
		return "", "", false, "", "", "", 1, nil
	}
	pane = tmux.Display(created, "#{pane_id}")
	if directCommand == "" {
		if err := launch(pane); err != nil {
			return pane, created, true, wtPath, branch, "", 0, err
		}
	}
	nameDispatchWindow(pane, spawnSlug(title, branch, goal), headless) // task-named for a readable fleet

	// Open an UNFOCUSED terminal tab (never steal focus) unless --no-open.
	if !noOpen && hostplatform.Current().DesktopFocus {
		term := terminal.Active()
		_, _ = term.SpawnTabs([]string{created}, false)
	}
	return pane, created, true, wtPath, branch, "", 0, nil
}

// rollbackWorktree undoes a worktree (and branch) that THIS invocation created, after a
// later step failed with no pane to hand back. It deliberately touches neither a REUSED
// worktree nor a pre-existing branch: those belong to an earlier attempt (or to the
// user), and destroying them is how a cleanup turns into data loss.
func rollbackWorktree(wt dispatch.Worktree, asJSON bool) {
	if wt.Path == "" || wt.Reused {
		return
	}
	main := dispatch.MainRepo(wt.Path) // resolve BEFORE removal — afterwards there is no dir to ask
	if err := dispatch.RemoveWorktree(wt.Path, false); err != nil {
		if !asJSON {
			i18n.Sae("• could not roll back the worktree "+wt.Path+": "+err.Error(),
				"• 回滚 worktree 失败 "+wt.Path+"："+err.Error())
		}
		return
	}
	if wt.NewBranch {
		_ = dispatch.DeleteBranch(main, wt.Branch, true)
	}
	if !asJSON {
		i18n.Say("• rolled back the worktree "+wt.Path, "• 已回滚 worktree "+wt.Path)
	}
}

// nameDispatchWindow names the dispatch's window + pane after the task slug so a glance
// at tmux reads what the fleet is doing (charter C). It pins the window name (turns OFF
// automatic-rename, which would otherwise track the running command) and sets the pane
// title. Best-effort — a naming failure never fails the dispatch.
//
// Turning automatic-rename off is exactly what stops tmux's own automatic-rename-format
// (doctor.go's paneIDsInWindowName, `#{P:#{pane_id} }`) from ever touching this window
// again — so a spawned window would otherwise NEVER carry its pane's %N, title or not.
// windowNameWithPaneIDs backfills the same ids by hand, once, at naming time.
func nameDispatchWindow(pane, slug string, headless bool) {
	if slug == "" || pane == "" {
		return
	}
	_, _ = tmux.Run("set-window-option", "-t", pane, "automatic-rename", "off")
	_, _ = tmux.Run("rename-window", "-t", pane, windowNameWithPaneIDs(pane, slug, headless))
	_, _ = tmux.Run("select-pane", "-t", pane, "-T", slug)
}

// windowNameWithPaneIDs is windowName with every pane in the window's %N appended —
// ascending by id, the same order tmux's own `#{P:#{pane_id} }` produces (verified against
// a real tmux server: pane_index order does NOT match it, ascending pane_id does).
func windowNameWithPaneIDs(pane, slug string, headless bool) string {
	name := windowName(slug, headless)
	ids := tmux.Lines("list-panes", "-t", pane, "-F", "#{pane_id}")
	if len(ids) == 0 {
		return name
	}
	sort.Slice(ids, func(i, j int) bool {
		a, _ := strconv.Atoi(strings.TrimPrefix(ids[i], "%"))
		b, _ := strconv.Atoi(strings.TrimPrefix(ids[j], "%"))
		return a < b
	})
	return name + " " + strings.Join(ids, " ")
}

// headlessMarker prefixes a background (`--headless`) dispatch's window name so a glance
// at tmux distinguishes windows the user should WATCH from background work (charter C).
const headlessMarker = "⌁ "

// windowName is the window title for a dispatch: the task slug, prefixed with the
// background marker for a headless dispatch.
func windowName(slug string, headless bool) string {
	if headless && slug != "" {
		return headlessMarker + slug
	}
	return slug
}

// spawnSlug derives a short, tmux-friendly task slug for the window/pane title: an
// explicit --title, else the worktree branch's leaf (feat/menubar-width → menubar-width),
// else a normalized head of the goal.
func spawnSlug(title, branch, goal string) string {
	if s := slugify(title); s != "" {
		return s
	}
	if branch != "" {
		if s := slugify(path.Base(branch)); s != "" {
			return s
		}
	}
	return slugify(firstWords(goal, 4))
}

// slugify lowercases, collapses any run of non-alphanumeric characters to a single '-',
// trims stray '-', and caps the length — a safe, readable tmux window name.
func slugify(s string) string {
	var b strings.Builder
	prevDash := false
	for _, r := range strings.ToLower(strings.TrimSpace(s)) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			prevDash = false
		} else if !prevDash && b.Len() > 0 {
			b.WriteByte('-')
			prevDash = true
		}
	}
	out := strings.Trim(b.String(), "-")
	if len(out) > 24 {
		out = strings.Trim(out[:24], "-")
	}
	return out
}

// firstWords returns the first n whitespace-separated words of s.
func firstWords(s string, n int) string {
	f := strings.Fields(s)
	if len(f) > n {
		f = f[:n]
	}
	return strings.Join(f, " ")
}

// launchAgent types the proxy-wrapped agent launch command into a pane's shell —
// the proxy is applied BY CONSTRUCTION (fixes incident ①).
func launchAgent(pane, agent, model string) {
	launchAgentWithProfile(pane, routing.Profile{Agent: agent, Model: model})
}

func launchAgentWithProfile(pane string, p routing.Profile) {
	_ = tmux.SendText(pane, agentenv.Launch(agentLaunchCommandWithProfile(p)), true)
}

func agentLaunchCommand(agent, model string) string {
	return agentLaunchCommandWithProfile(routing.Profile{Agent: agent, Model: model})
}

func agentLaunchCommandWithProfile(p routing.Profile) string {
	base := routing.BaseInteractiveCommand(p.Agent)
	cmd, err := routing.ApplyLaunchCommand(base, p)
	if err != nil {
		cmd = base
		if p.Model != "" {
			cmd += " --model " + p.Model
		}
	}
	if fields := strings.Fields(cmd); len(fields) > 0 && path.Base(fields[0]) == "codex" && !strings.Contains(cmd, "--ask-for-approval") && !strings.Contains(cmd, "--approve-for-me") && !strings.Contains(cmd, "approval_policy=") && !strings.Contains(cmd, "approvals_reviewer=") && !strings.Contains(cmd, "--dangerously-bypass-approvals-and-sandbox") && !strings.Contains(" "+cmd+" ", " -a ") && !strings.Contains(cmd, "--sandbox") && !strings.Contains(" "+cmd+" ", " -s ") {
		// The same auto-review mode HQ runs with: a dispatched worker's routine requests
		// are reviewed for the user instead of stopping the task to wait on them.
		cmd += " --approve-for-me"
	}
	return cmd
}

// spawnPreflight prints advisory checks: which proxy the launch will apply, the
// machine resource watermark, a model suggestion when the window is tight, and the
// pitfalls/workflows knowledge that matches this dispatch (the consult half-loop's tool
// layer — surfacing captured knowledge at the moment work starts).
func spawnPreflight(model, cwd, goal string) {
	if u := agentenv.Active(); u != "" {
		i18n.Say("• proxy: "+u, "• 代理："+u)
	} else {
		i18n.Say("• proxy: none (direct); if the agent 403s, a proxy may be needed",
			"• 代理：无（直连）；若 agent 报 403，可能需要代理")
	}
	radar.PreflightResource()
	if model == "" {
		if r, ok := limits.Load(); ok && r.Warn != "" {
			i18n.Say("• subscription tight ("+r.Warn+"); consider --model sonnet/haiku",
				"• 订阅额度紧张（"+r.Warn+"）；可考虑 --model sonnet/haiku")
		}
	}
	if _, kb := knowledge.ConsultForSpawn(cwd, goal, 300); kb != "" {
		fmt.Println(kb)
	}
}

// buildSpawnKBInjection queries scoped, non-sensitive, non-hypothesis worker cards
// (<=300 estimated tokens, at most 3 cards) and formats a bounded context block for
// `gtmux spawn --inject-kb`. Returns an empty block when no scoped cards match.
func buildSpawnKBInjection(cwd, goal string) (knowledge.ConsultResult, string) {
	res, _ := knowledge.ConsultForSpawn(cwd, goal, 300)
	if len(res.Items) == 0 {
		return knowledge.ConsultResult{}, ""
	}
	var b strings.Builder
	b.WriteString("<!-- gtmux:kb-context -->\n")
	b.WriteString("Relevant workspace knowledge (non-sensitive, bounded):\n")
	for _, it := range res.Items {
		b.WriteString("- [" + it.ID + "] " + strings.ReplaceAll(strings.TrimSpace(it.Card), "\n", " · ") + "\n")
	}
	b.WriteString("<!-- /gtmux:kb-context -->")
	return res, b.String()
}

// recordSpawnKBUsage records a best-effort self-reported `shown` usage receipt for
// cards attached via `--inject-kb`. Errors are ignored so usage telemetry never blocks spawn.
func recordSpawnKBUsage(taskID, pane string, res knowledge.ConsultResult) {
	if len(res.Items) == 0 || res.PlanID == "" {
		return
	}
	keySource := taskID
	if keySource == "" {
		keySource = pane + ":" + strconv.FormatInt(time.Now().Unix(), 10)
	}
	taskKey := fmt.Sprintf("%x", sha256.Sum256([]byte(keySource)))
	items := make([]knowledge.UsageItem, 0, len(res.Items))
	for _, it := range res.Items {
		items = append(items, knowledge.UsageItem{
			ID:          it.ID,
			Revision:    it.Revision,
			ContentHash: it.ContentHash,
		})
	}
	_, _ = knowledge.RecordUsage(knowledge.UsageReceipt{
		Version:     1,
		TaskKey:     taskKey,
		PlanID:      res.PlanID,
		Purpose:     "task",
		Stage:       "shown",
		Observation: "self_report",
		Items:       items,
	})
}

// spawnSessionName derives a tmux session name from the branch, else the goal head.
func spawnSessionName(title, branch, goal string) string {
	// TITLE FIRST. --title is the caller stating what this session is FOR, and it was
	// reaching only the window name — the session kept a name derived from the goal, on
	// every path, not just when delivery failed. That is where names like
	// `你是一次性-worker(不是-HQ,不要` came from: a goal's opening words used verbatim.
	src := firstNonEmpty(title, branch, goal)
	var b strings.Builder
	for _, r := range src {
		switch {
		case r == '.' || r == ':' || r == '/' || unicode.IsSpace(r):
			b.WriteRune('-') // tmux treats . and : as target separators
		case unicode.IsPunct(r) && r != '-' && r != '_':
			// Brackets, commas and friends survived the old mapping and made session
			// names that read as noise and are awkward to type as a tmux target.
			b.WriteRune('-')
		default:
			b.WriteRune(r)
		}
	}
	name := collapseDashes(strings.Trim(b.String(), "-"))
	// Truncate by RUNE, not byte. The old cut was `name[:40]`, which slices mid-character
	// on any multi-byte script and yields mojibake — latent for any goal over 40 bytes,
	// which two Chinese words already are.
	if r := []rune(name); len(r) > spawnNameMaxRunes {
		name = strings.Trim(string(r[:spawnNameMaxRunes]), "-")
	}
	return name
}

// sessionExists reports whether a tmux session of that name is live.
func sessionExists(name string) bool {
	return tmux.OK("has-session", "-t", "="+name)
}

// spawnNameMaxRunes bounds a session name so it stays readable in a status line and
// typable as a tmux target.
const spawnNameMaxRunes = 24

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// collapseDashes squeezes runs of '-' left by sanitizing adjacent punctuation.
func collapseDashes(s string) string {
	for strings.Contains(s, "--") {
		s = strings.ReplaceAll(s, "--", "-")
	}
	return s
}

// uniqueSessionName appends a numeric suffix until the name is free.
//
// Without this a name collision fell through to tmux's own auto-naming, which numbers
// sessions — that is where a session called `12` came from. A collision is ordinary (two
// dispatches for the same goal), and answering it with a bare number throws away the name
// the caller asked for instead of adjusting it.
func uniqueSessionName(name string, exists func(string) bool) string {
	if name == "" {
		return ""
	}
	if !exists(name) {
		return name
	}
	for i := 2; i < 100; i++ {
		cand := name + "-" + strconv.Itoa(i)
		if !exists(cand) {
			return cand
		}
	}
	return ""
}

// spawnHandle formats the STANDARD handle for a spawned window: "<loc> (%pane) · <title>"
// — the live tmux number (loc, so you can jump by number, correct under
// renumber-windows) plus the concise purpose title. Degrades gracefully when loc/title
// are unknown. Pure, so the format is unit-testable.
func spawnHandle(loc, pane, title string) string {
	h := pane
	if loc != "" {
		h = loc + " (" + pane + ")"
	}
	if title != "" {
		h += " · " + title
	}
	return h
}

// spawnLocator reads the spawned pane's LIVE standard handle: its tmux locator
// (session:window.pane — the window number, live so renumber-windows never staled it)
// and its purpose title (the pane title = the slug we set). Best-effort ("" on failure).
func spawnLocator(pane string) (loc, title string) {
	if pane == "" {
		return "", ""
	}
	loc = tmux.Display(pane, "#{session_name}:#{window_index}.#{pane_index}")
	title = strings.TrimSpace(tmux.Display(pane, "#{pane_title}"))
	return loc, title
}

// readyTimeoutEvidence is what a ready-gate timeout reports. It LEADS with the blocking
// condition and follows with the pane's bottom region.
//
// Both halves are the fix for a measured failure, not polish. The old message was
// `agent composer not ready within the ready timeout` + the FULL capture — 224 lines /
// 11.8 KB of live agent TUI on the machine that hit this. It named nothing, so a pane
// held by a permanent banner read as "the agent is slow" (the misdiagnosis this footgun
// survived on for months), and the `✗ NOT delivered` line that introduced it was the
// head of a wall that looked like an ordinary startup log — reported as "spawn didn't
// error" when it had errored, on stderr, with exit 1.
func readyTimeoutEvidence(pane, agent string) string {
	return readyTimeoutEvidenceOf(dispatchbridge.ReadyBlocker(pane, agent))
}

func readyTimeoutEvidenceOf(blocker, capture string) string {
	e := "agent composer not ready within the ready timeout — blocked by: " + blocker
	if tail := dispatch.EvidenceTail(capture); tail != "" {
		e += "\n" + tail
	}
	return e
}

// spawnReport prints the outcome and returns the exit code (non-zero unless landed).
func spawnReport(asJSON bool, taskID, pane, session string, res dispatch.Result) int {
	spawnActed = true
	matter, membership, taskPreset, taskAgent, taskModel, taskEffort := "", "", "", "", "", ""
	if task, ok := dispatch.LoadTask(taskID); ok {
		taskPreset, taskAgent, taskModel, taskEffort = task.Preset, task.Agent, task.Model, task.Effort
		if task.MatterID != "" {
			matter, membership = task.MatterID, "pending-binding"
			if task.MatterLinked {
				membership = "linked"
			} else if linked, err := linkWorkspaceTask(workspaceStore(), task, workspaceCandidates(), time.Now().Unix()); err != nil {
				diag.For("workspace").Warn("workspace.association.failed", "dispatch association could not be confirmed", "task", taskID, "error", err)
			} else if linked {
				membership = "linked"
			}
		}
	}
	// One rule for every act that ends in a delivery (events.Outcome): a refusal is not a
	// failure. This branch used to read "delivered or queued, else failed", which put a
	// red error on the draft guard declining to type over someone's half-written line.
	outcome := events.Outcome(string(res.State))
	// The goal is the author's words and stays in the ledger; the act keeps its fate.
	diag.Did("act.spawn", pane, outcome, "launched an agent with a task", "task", taskID,
		"session", session, "state", string(res.State), "judgedBy", res.JudgedBy)
	loc, title := spawnLocator(pane)
	handle := spawnHandle(loc, pane, title)
	if asJSON {
		b, _ := json.MarshalIndent(spawnJSON{
			TaskID: taskID, MatterID: matter, Membership: membership, PaneID: pane, Loc: loc, Title: title, Session: session,
			Preset: taskPreset, Agent: taskAgent, Model: taskModel, Effort: taskEffort,
			Delivered: res.Delivered, State: string(res.State), JudgedBy: res.JudgedBy,
			Evidence: res.Evidence,
		}, "", "  ")
		fmt.Println(string(b))
	} else {
		switch res.State {
		case dispatch.StateLanded:
			i18n.Say("✓ dispatched → "+handle, "✓ 已派活 → "+handle)
		case dispatch.StateQueued:
			i18n.Say("• queued → "+handle+", runs after the current turn",
				"• 已排队 → "+handle+"，当前这轮结束后执行")
		case dispatch.StateRefusedDup:
			// The handle belongs on the FAILURE lines most of all: a bare "%37" is the
			// one identifier you can't act on — you can't jump to it, and it says nothing
			// about which session or what the window was for. A failed dispatch leaves a
			// live session behind, so naming it is how you find it.
			i18n.Sae("✗ refused → "+handle+": identical payload re-sent within the window (use --force)",
				"✗ 拒发 → "+handle+"：时间窗内重复相同内容（要重发用 --force）")
		default:
			i18n.Sae("✗ not delivered → "+handle+". Evidence:\n"+res.Evidence,
				"✗ 未送达 → "+handle+"。证据：\n"+res.Evidence)
		}
	}
	if res.Delivered {
		return 0
	}
	return 1
}

// spawnFail is spawnReport for an early failure with no ledger entry.
func spawnFail(asJSON bool, taskID, pane, session string, res dispatch.Result) int {
	return spawnReport(asJSON, taskID, pane, session, res)
}

// worktreeBaseNote says where a new --worktree branch (its worktree at path) started when
// that is not the default branch's tip, and how to move it there. Empty when there is
// nothing to say.
func worktreeBaseNote(branch, path string, b dispatch.BranchBase) (en, zh string) {
	if !b.Stale() {
		return "", ""
	}
	from := b.Commit
	if b.Ref != "" {
		from = b.Ref + " @ " + b.Commit
	}
	// A remote base is only as fresh as the last fetch; a local one is the whole story.
	fetched, fetchedZH := "", ""
	if strings.Contains(b.Upstream, "/") {
		fetched, fetchedZH = ", as of the last fetch", "（按上次 fetch）"
	}
	var enParts, zhParts []string
	if b.Behind > 0 {
		enParts = append(enParts, commitsEN(b.Behind)+" behind "+b.Upstream)
		zhParts = append(zhParts, fmt.Sprintf("比 %s 落后 %d 个提交", b.Upstream, b.Behind))
	}
	if b.Ahead > 0 {
		enParts = append(enParts, commitsEN(b.Ahead)+" not on it")
		zhParts = append(zhParts, fmt.Sprintf("有 %d 个提交不在 %s 上", b.Ahead, b.Upstream))
	}
	// The note prints after the branch exists, so the fix for THIS dispatch is a move,
	// not a create. rebase --onto keeps whatever the new branch gained on top of its base
	// and refuses on a dirty tree, so it cannot throw an agent's work away.
	dir := shellWord(path)
	en = "• note: " + branch + " starts from " + from + " (checked out where spawn ran), " +
		strings.Join(enParts, " and ") + fetched + ". To move it onto " + b.Upstream +
		", with the agent stopped: git -C " + dir + " rebase --onto " + b.Upstream + " " + b.Commit +
		". Next time, create the branch first (git branch " + branch + " " + b.Upstream + "); spawn uses an existing branch as it is."
	zh = "• 注意：" + branch + " 是从 " + from + "（spawn 运行处当前签出的提交）开出的，" +
		strings.Join(zhParts, "，") + fetchedZH + "。要挪到 " + b.Upstream + " 上，先让 agent 停下，再运行：git -C " + dir +
		" rebase --onto " + b.Upstream + " " + b.Commit + "。下次先建好分支（git branch " + branch + " " +
		b.Upstream + "）再 spawn，已有的分支会原样使用。"
	return en, zh
}

// shellWord quotes s for a command line only when it needs it, so the common path stays
// readable and one with a space still pastes as one argument.
func shellWord(s string) string {
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("/._-+@%=:,", r)) {
			return shellQuote(s)
		}
	}
	return s
}

func commitsEN(n int) string {
	if n == 1 {
		return "1 commit"
	}
	return fmt.Sprintf("%d commits", n)
}

func spawnHelp(w io.Writer) {
	en := "usage: gtmux spawn [--pane <id>] [--worktree <branch>] [--title <slug>] [--matter <id>] [--preset <name>] [--model <m>] [--effort <level>] [--agent <cmd>] [--cwd <dir>] [--timeout <dur>] [--inject-kb] [--headless] [--oneshot] [--no-open] [--force] [--json] (--goal-file <path|-> | <goal…>)\n" +
		"  --goal-file reads the goal from a file (or - for stdin). Use it for any goal that is\n" +
		"  more than one short line: a goal passed as an argument must survive shell parsing first,\n" +
		"  and backticks/$/quotes/newlines do not.\n" +
		"  --preset <name>  apply a named routing preset (built-in: fast, standard, deep, cruise; see `gtmux route presets`).\n" +
		"  --effort <level>  set reasoning effort (agent-dependent, e.g. low, medium, high, xhigh, max).\n" +
		"  --inject-kb  attach up to 3 scoped, non-sensitive KB cards (<=300 tokens) to the dispatched goal.\n" +
		"  --matter <id>  explicitly associate this dispatch with an HQ workspace matter.\n" +
		"  --timeout <dur>  override the delivery confirmation timeout (e.g. 45s, 2m)."
	zh := "用法：gtmux spawn [--pane <id>] [--worktree <分支>] [--title <名>] [--matter <id>] [--preset <预设>] [--model <模型>] [--effort <强度>] [--agent <命令>] [--cwd <目录>] [--timeout <时长>] [--inject-kb] [--headless] [--oneshot] [--no-open] [--force] [--json] (--goal-file <文件|-> | <任务…>)\n" +
		"  --goal-file 从文件（或 - 即 stdin）读取任务内容；凡是超过一行的指令都用它：\n" +
		"  作为命令行参数传的任务必须先过 shell 解析，反引号/$/引号/换行都活不下来。\n" +
		"  --preset <预设>  应用命名路由预设（内置：fast、standard、deep、cruise；详见 `gtmux route presets`）。\n" +
		"  --effort <强度>  设置推理强度（按 agent 支持情况，如 low、medium、high、xhigh、max）。\n" +
		"  --inject-kb  自动附带最多 3 条匹配的非敏感、非假设知识库卡片（<=300 tokens）到任务正文。\n" +
		"  --matter <id>  显式将本次派发关联到指定的 HQ 工作台事项。\n" +
		"  --timeout <时长>  覆盖投递确认超时时间（如 45s、2m）。"
	fmt.Fprintln(w, i18n.Tr(en, zh))
}

func spawnUsage() int {
	spawnHelp(os.Stderr)
	return 2
}
