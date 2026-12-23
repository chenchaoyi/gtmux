package dispatchbridge

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/chenchaoyi/gtmux/internal/agentclient"
	"github.com/chenchaoyi/gtmux/internal/agents"
	"github.com/chenchaoyi/gtmux/internal/dispatch"
	"github.com/chenchaoyi/gtmux/internal/driver"
	"github.com/chenchaoyi/gtmux/internal/events"
	"github.com/chenchaoyi/gtmux/internal/prompt"
	"github.com/chenchaoyi/gtmux/internal/resume"
	"github.com/chenchaoyi/gtmux/internal/tmux"
)

// pollInterval is how often the deliver-verify loop re-reads the pane/stream.
const pollInterval = 300 * time.Millisecond

// hookEquipped reports whether an agent launch command has the delivery-receipt
// capability (its hooks feed the event stream, so the event-first verify path
// applies). Since P1 the fact is the driver registry's Receipt capability — which
// makes it switchable: `driver.<agent>.receipt: off` (or `driver.enable: off`)
// forces the pure Layer-1 screen-read verification for fault isolation.
func hookEquipped(agentCmd string) bool {
	return driver.For(agentKey(agentCmd)).Receipt != nil
}

// eventsForPane maps recent session-events for a pane (Ts >= sinceTs) into the
// reduced form dispatch verify consumes.
func eventsForPane(pane string, sinceTs int64) []dispatch.Ev {
	return eventsForPaneSession(pane, sinceTs, "")
}

// Codex's shared app-server can stamp another client's pane on an ownerless
// hook. A delivery receipt needs the bound conversation ID as well as the pane.
func eventsForPaneSession(pane string, sinceTs int64, codexSession string) []dispatch.Ev {
	now := time.Now().Unix()
	win := now - sinceTs + 2
	if win < 1 {
		win = 1
	}
	var out []dispatch.Ev
	for _, r := range events.Read(win, now) {
		if r.Pane != pane || r.Ts < sinceTs ||
			(codexSession != "" && r.AgentSession != codexSession) {
			continue
		}
		var kind string
		switch r.Event {
		case "UserPromptSubmit":
			kind = dispatch.EvSubmit
		case "Stop":
			kind = dispatch.EvStop
		case "PreCompact":
			kind = dispatch.EvCompact
		default:
			continue
		}
		out = append(out, dispatch.Ev{Seq: r.Seq, DispatchHash: r.DispatchHash, Kind: kind, Head: r.Summary, Ts: r.Ts})
	}
	return out
}

var (
	tmuxDisplayFn    = tmux.Display
	loadLiveResumeFn = resume.LoadLive
)

// DispatchIO builds the live tmux/events I/O for delivering to a pane.
func DispatchIO(pane string, agentCmd ...string) dispatch.IO {
	fg := tmuxDisplayFn(pane, "#{pane_current_command}")
	fgOtherAgent := isNonCodexAgentCommand(fg)
	isCodex := fg == "codex"
	if !fgOtherAgent && len(agentCmd) > 0 && agentKey(agentCmd[0]) == "codex" {
		isCodex = true
	}
	loc := tmuxDisplayFn(pane, "#{session_name}:#{window_index}.#{pane_index}")
	boundSession := ""
	if !isCodex && loc != "" {
		if r, ok := loadLiveResumeFn(loc); ok && r.Agent != "" && len(agentCmd) > 0 && agentKey(agentCmd[0]) == r.Agent {
			boundSession = r.SessionID
		}
	}
	var (
		codexMu      sync.Mutex
		codexSession string
	)
	resolveCodexSession := func() string {
		codexMu.Lock()
		defer codexMu.Unlock()
		if codexSession != "" {
			return codexSession
		}
		if loc == "" {
			loc = tmuxDisplayFn(pane, "#{session_name}:#{window_index}.#{pane_index}")
		}
		if loc != "" {
			if r, ok := loadLiveResumeFn(loc); ok && r.Agent == "codex" && r.SessionID != "" {
				codexSession = r.SessionID
			}
		}
		return codexSession
	}
	if isCodex {
		_ = resolveCodexSession()
		// An unbound Codex has no trustworthy pane-only receipt. The screen
		// verifier remains available while unbound, and once session binding
		// confirms during delivery, Events lazily resolves and caches SessionID.
	}
	dio := dispatch.IO{
		Capture:      func() string { return tmux.CaptureFull(pane) },
		CaptureColor: func() string { return tmux.CaptureFullColor(pane) },
		Paste:        func(text string) error { return tmux.Paste(pane, text) },
		Enter:        func() error { return tmux.SendKey(pane, "Enter") },
		ClearDraft:   func() error { return tmux.SendKey(pane, "C-u") },
		InMode:       func() bool { return tmux.InMode(pane) },
		ExitMode:     func() error { return tmux.ExitCopyMode(pane) },
		EventCursor:  events.CurrentSeq,
		Events: func(since int64) []dispatch.Ev {
			if isCodex {
				sid := resolveCodexSession()
				if sid == "" {
					return nil
				}
				return eventsForPaneSession(pane, since, sid)
			}
			return eventsForPaneSession(pane, since, boundSession)
		},
		Now:        func() int64 { return time.Now().Unix() },
		Sleep:      func() { time.Sleep(pollInterval) },
		RecentSend: dispatch.RecentSend,
		RecordSend: dispatch.RecordSend,
		ForgetSend: dispatch.ForgetSend,
	}
	knownDSH := len(agentCmd) > 0 && agentKey(agentCmd[0]) == "dsh"
	if _, ok := agentclient.ForPane(pane); ok || knownDSH || agentclient.CandidatePane(pane) {
		return agentclient.WrapIO(pane, dio, agentclient.ForPane)
	}
	if loc == "" {
		loc = tmuxDisplayFn(pane, "#{session_name}:#{window_index}.#{pane_index}")
	}
	if record, ok := resume.Load(loc); ok && record.Agent == "codex" && record.Frontend != "" && !isRetiredCodexReplacedByOtherAgent(fg, record) {
		dio.SubmitNative = codexNativeSubmit(pane)
		dio.PriorDeliveryUnknown = func(opts dispatch.Opts) bool {
			return agentclient.PriorDeliveryUnknown(pane, opts.DeliveryID)
		}
		return dio
	}
	var fallbackErr error
	dio.Begin = func(opts dispatch.Opts, _ string) {
		fallbackErr = agentclient.TerminalFallbackError(pane, opts.DeliveryID)
	}
	dio.PreflightError = func() error { return fallbackErr }
	return dio
}

// RotationIO builds the live I/O for submitting an HQ rotation slash command
// (`/new` or `/clear`). For DeepSeek Harness (`dst`), `/new` is a TUI slash
// command and must NOT be wrapped into `/gtmux-send` (which invokes
// agent.followup as a user prompt); instead it validates the live attachment
// and composer readiness, normalizes `dst` chrome for BoxEmpty, and sends raw
// Paste + Enter. All other agents reuse DispatchIO directly.
func RotationIO(pane, agent string) dispatch.IO {
	if agent != "dsh" {
		return DispatchIO(pane, agent)
	}
	rawFrame := func() string { return tmux.CaptureFullColor(pane) }
	return dispatch.IO{
		Capture:      func() string { return agentclient.NormalizeFrame(tmux.CaptureFull(pane), false) },
		CaptureColor: func() string { return agentclient.NormalizeFrame(tmux.CaptureFullColor(pane), true) },
		Paste: func(text string) error {
			if a, ok := agentclient.ForPane(pane); !ok || a.Agent != "dsh" {
				return errors.New("DeepSeek Harness terminal attachment is unavailable for rotation")
			}
			if !prompt.IsComposerReady(rawFrame(), "dsh") {
				return errors.New("DeepSeek Harness terminal composer is unavailable for rotation")
			}
			return tmux.Paste(pane, text)
		},
		Enter: func() error {
			if a, ok := agentclient.ForPane(pane); !ok || a.Agent != "dsh" {
				return errors.New("DeepSeek Harness terminal attachment changed before rotation submit")
			}
			return tmux.SendKey(pane, "Enter")
		},
		InMode: func() bool { return tmux.InMode(pane) },
		Now:    func() int64 { return time.Now().Unix() },
		Sleep:  func() { time.Sleep(pollInterval) },
	}
}

// DeliverOpts builds the verify options for a pane + agent, applying tuning.
func DeliverOpts(pane, agentCmd string, force bool, tune dispatch.Tuning) dispatch.Opts {
	return dispatch.Opts{
		Pane:         pane,
		HookEquipped: hookEquipped(agentCmd),
		Force:        force,
		// The operator's `--force` means "send it anyway", which covers BOTH refusals:
		// the re-send interlock and the draft guard. The phone's send passes its sendID as
		// force too, so serve resets ClobberDraft after this (phoneDeliverOpts): a remote
		// send never waives draft protection.
		ClobberDraft: force,
		// The draft guard applies only where a draft MEANS something: a pane a known agent
		// drives. Routing fails safe to this pipeline for any non-shell pane (vim, ssh, a
		// TUI app), and those have no composer for the guard to read.
		HasComposer:    knownAgent(agentCmd),
		ResendWindow:   tune.ResendWindow,
		DeliverTimeout: tune.DeliverTimeout,
		HookGrace:      tune.HookGrace,
		PasteRetries:   2,
		EnterRetries:   3,
	}
}

// ShellCommands are foreground commands that mean "still a bare shell, no agent yet"
// — used to tell when a launched agent has actually taken over the pane.
var ShellCommands = map[string]bool{
	"sh": true, "bash": true, "zsh": true, "dash": true, "fish": true,
	"-sh": true, "-bash": true, "-zsh": true, "login": true, "tmux": true,
}

// SelfCommand is gtmux's own name as a pane's foreground command. It is never the agent
// the ready gate is waiting for, and saying so is not pedantry: `gtmux hq` can be run IN
// the pane it is about to hand to the agent. While it runs, that pane's foreground
// command is gtmux, the screen still shows the PREVIOUS session's scrollback — an old
// composer row and all — and the gate read that as a ready composer, so the briefing was
// pasted into a tty gtmux itself was holding. The shell then fed it to the agent as
// stdin, which is how a startup briefing ended up as an unsubmitted draft (2026-09-20).
const SelfCommand = "gtmux"

// agentTookOver reports whether a pane's foreground command can be the agent we launched:
// not a shell, and not gtmux.
func agentTookOver(cmd string) bool {
	return cmd != "" && !ShellCommands[cmd] && cmd != SelfCommand
}

// WaitAgentReady is the READY gate of the spawn delivery handshake
// (launched → ready → content-verified → submitted). It waits until a pane's composer
// is input-ready and SETTLED before the caller pastes a goal — process liveness alone
// is necessary but NOT sufficient, because a freshly launched agent's TUI is still
// painting a startup banner / trust gate / MCP-connect spinner, and pasting a long goal
// into that unstable window truncates the goal and swallows the Enter.
//
// It proceeds in two phases under one deadline:
//   - launched: the foreground command is neither a bare shell nor gtmux itself (the
//     agent took the pane over);
//   - ready: two CONSECUTIVE identical captures both satisfy prompt.IsComposerReady
//     (prompt row present, no startup/trust gate, no boot banner) — the settle check
//     that guards against catching the composer between two repaints of the banner.
//
// Returns false on timeout so the caller reports failure with evidence and does NOT
// paste into a pane that never became ready. agentCmd is the launch command (its
// basename selects the per-agent readiness signatures; "" uses the default set).
//
// When the agent's driver provides the session-start signal (Ready), the settle
// requirement may SHORT-CIRCUIT: once the event proves the session came up, ONE
// input-ready capture suffices — a slow-settling boot (MCP noise churning the
// screen) no longer runs out the clock waiting for two identical frames. The
// event's ABSENCE changes nothing (I2): the full two-frame gate applies unchanged.
// FrameHash fingerprints a captured terminal frame so callers reviving an agent
// in an existing pane can require the new process to paint past the pre-launch
// scrollback before declaring the composer ready.
func FrameHash(capture string) string {
	trimmed := strings.TrimSpace(capture)
	if trimmed == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(trimmed))
	return hex.EncodeToString(sum[:16])
}

func WaitAgentReady(pane, agentCmd string, timeout time.Duration) bool {
	return WaitAgentReadyAfter(pane, agentCmd, timeout, "")
}

// WaitAgentReadyAfter behaves like WaitAgentReady while rejecting captures whose
// FrameHash still equals staleFrameHash (untouched pre-launch scrollback left by
// an exited session in the same pane).
func WaitAgentReadyAfter(pane, agentCmd string, timeout time.Duration, staleFrameHash string) bool {
	deadline := time.Now().Add(timeout)
	g := readyGate{
		agent:     agentKey(agentCmd),
		staleHash: staleFrameHash,
		sessionUp: driverReady(pane, agentKey(agentCmd)),
	}
	for {
		cmd := readyCommand(pane, tmux.Display(pane, "#{pane_current_command}"), g.agent)
		if g.step(cmd,
			func() string { return tmux.CaptureFull(pane) }) && terminalTransportReady(pane, g.agent, agentclient.ForPane) {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(pollInterval)
	}
}

// ReadyBlocker names what kept a pane from becoming ready — read AFTER WaitAgentReady
// returned false, so a caller's failure report can say WHICH line said no instead of
// only "not ready within the timeout". That distinction is the whole difference between
// "the agent is slow, retry" and "this machine carries a banner the gate can never
// satisfy": the latter was misread as the former for months, because the timeout message
// named nothing and the evidence was 200 lines of scrollback.
//
// It reads the pane ONCE (cheap, and only on the failure path) and returns that frame
// alongside the verdict, so a caller's evidence quotes the very capture the verdict was
// read from rather than a second, possibly different one.
//
// Two of the conditions are invisible to the pure screen predicate and are decided here:
// the agent never launched at all, and a composer that IS ready-looking on this frame —
// which means the gate died on the settle requirement, i.e. the screen kept repainting.
func ReadyBlocker(pane, agentCmd string) (blocker, capture string) {
	agent := agentKey(agentCmd)
	cmd := readyCommand(pane, tmux.Display(pane, "#{pane_current_command}"), agent)
	if cmd == "" {
		return "the pane is gone", ""
	}
	capture = tmux.CaptureFull(pane)
	return readyBlockerSnapshot(cmd, capture, agent, func() bool { return terminalTransportReady(pane, agent, agentclient.ForPane) }), capture
}

// Startup consent exists before a thread can establish its native attachment.
// Name that visible gate before an absent post-start attachment masks it.
func readyBlockerSnapshot(cmd, capture, agent string, transport func() bool) string {
	if prompt.IsStartupGate(capture, agent) {
		return readyBlockerOf(capture, agent)
	}
	if cmd == SelfCommand {
		return "gtmux itself is still the foreground command in that pane, so the agent has not taken it over"
	}
	if ShellCommands[cmd] {
		return "the agent never started — the pane is still a bare shell (" + cmd + ")"
	}
	if !transport() {
		return "the native terminal attachment or its input grant is not ready"
	}
	return readyBlockerOf(capture, agent)
}

var codexReadyTarget = resume.CodexFrontendForPane
var dshReadyTarget = agentclient.ForPane

func readyCommand(pane, command, wanted string) string {
	if wanted == "codex" && (command == SelfCommand || ShellCommands[command]) {
		if _, verified := codexReadyTarget(pane); verified {
			return "codex"
		}
	}
	if wanted == "dsh" {
		if a, verified := dshReadyTarget(pane); verified && a.Agent == "dsh" {
			return "dsh"
		}
	}
	return command
}

// readyBlockerOf is ReadyBlocker's pure half (the tmux-free part the tests drive), in
// the same shape as readyGate.step.
func readyBlockerOf(capture, agent string) string {
	if r := prompt.NotReadyReason(capture, agent); r != "" {
		return r
	}
	return "the composer never settled — the screen kept repainting through the timeout"
}

// driverReady wires the driver's session-start signal for the ready gate; nil when
// the capability is absent (hook-less agent) or switched off (`driver.<agent>.ready`).
// The launch moment is NOW (WaitAgentReady runs right after the launch keystroke),
// with a 1s margin so a same-second event is not missed.
func driverReady(pane, agent string) func() bool {
	d := driver.For(agent)
	if d.Ready == nil {
		return nil
	}
	since := time.Now().Unix() - 1
	return func() bool { return d.Ready(pane, since) }
}

// readyGate is the (pure, tmux-free) settle state machine WaitAgentReady drives: it
// reaches `launched` once the foreground command leaves the shell set, then reports
// ready when two CONSECUTIVE identical captures both satisfy IsComposerReady — or,
// when the driver's session-start signal has fired, on the FIRST ready capture (the
// event deterministically proves the session came up, so the settle wait is
// redundant; the gate/banner/prompt checks still apply to that one capture).
type readyGate struct {
	agent     string
	staleHash string
	launched  bool
	prev      string
	sessionUp func() bool // driver session-start signal; nil → no short-circuit
}

// step advances the gate by one sample. cmd is the pane's foreground command; capture
// is called ONLY once launched (so an un-launched poll pays no capture cost). Returns
// true when the composer is ready and settled (or ready once, session-start proven —
// the signal is polled only on a ready-but-unsettled frame, so it costs nothing on
// the settled path, and the poll that returns true is also the one that returns).
func (g *readyGate) step(cmd string, capture func() string) bool {
	if !g.launched && agentTookOver(cmd) {
		g.launched = true
	}
	if !g.launched {
		return false
	}
	c := capture()
	if g.staleHash != "" && FrameHash(c) == g.staleHash {
		return false
	}
	if prompt.IsComposerReady(c, g.agent) &&
		(c == g.prev || (g.sessionUp != nil && g.sessionUp())) {
		return true
	}
	g.prev = c
	return false
}

// knownAgent reports whether a launch/foreground command names an agent in the registry —
// the fact that decides whether a pane has a composer whose draft is worth protecting.
func knownAgent(agentCmd string) bool {
	_, ok := agents.For(agentKey(agentCmd))
	return ok
}

// isNonCodexAgentCommand reports whether a pane's foreground command names a
// known coding agent other than Codex (including Claude Code 2.x semver binaries).
func isNonCodexAgentCommand(cmd string) bool {
	key := agentKey(cmd)
	if key == "" {
		return false
	}
	if m, ok := agents.For(key); ok {
		return m.Key != "codex"
	}
	return isClaudeSemverCommand(key)
}

func isClaudeSemverCommand(name string) bool {
	parts := strings.Split(name, ".")
	if len(parts) != 3 {
		return false
	}
	for _, p := range parts {
		if p == "" {
			return false
		}
		for i := 0; i < len(p); i++ {
			if p[i] < '0' || p[i] > '9' {
				return false
			}
		}
	}
	return true
}

// isRetiredCodexReplacedByOtherAgent reports whether a pane's retained retired
// Codex frontend index has been superseded by a different known agent running
// in the pane foreground (before that replacement agent writes its first turn).
func isRetiredCodexReplacedByOtherAgent(fg string, record resume.Record) bool {
	return record.FrontendRetired && isNonCodexAgentCommand(fg)
}

// agentKey reduces a launch command ("claude --model …", or an env-wrapped
// terminal client like `'env' 'DSH_HOME=...' '/path/dst' --backend dsh .`) to
// the canonical agent key or command basename used by readiness and dispatch.
func agentKey(agentCmd string) string {
	fields := strings.Fields(agentCmd)
	for _, raw := range fields {
		tok := strings.Trim(raw, `"'`)
		if tok == "" {
			continue
		}
		base := filepath.Base(tok)
		if base == "env" || base == "exec" {
			continue
		}
		if strings.Contains(tok, "=") && !strings.HasPrefix(tok, "-") && !strings.HasPrefix(tok, "/") {
			continue
		}
		if m, ok := agents.For(base); ok {
			return m.Key
		}
		for _, m := range agents.All() {
			for _, tc := range m.TerminalClients {
				if tc == base {
					return m.Key
				}
			}
		}
		return base
	}
	return ""
}

// TmuxServerStart is dispatch.PaneEpoch for the binary: when the running tmux server
// started (#{start_time}), read at most once a minute per process. 0 when there is no
// server or the answer is not a number, which filters nothing.
func TmuxServerStart() int64 {
	serverStart.Lock()
	defer serverStart.Unlock()
	if time.Since(serverStart.at) < time.Minute {
		return serverStart.v
	}
	v, err := strconv.ParseInt(strings.TrimSpace(tmux.Display("", "#{start_time}")), 10, 64)
	if err != nil {
		v = 0
	}
	serverStart.v, serverStart.at = v, time.Now()
	return v
}

var serverStart struct {
	sync.Mutex
	v  int64
	at time.Time
}

// Terminal clients need their native receiver as well as a rendered composer.
// A fast first frame must not race bridge activation during managed spawn.
func terminalTransportReady(pane, agent string, lookup func(string) (agentclient.Attachment, bool)) bool {
	m, known := agents.For(agent)
	if !known || len(m.TerminalClients) == 0 {
		return true
	}
	a, ok := lookup(pane)
	return ok && a.Agent == agent && a.ReadyForInput()
}
