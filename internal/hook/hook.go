// Package hook implements `gtmux hook`: the state producer + notifier that
// Claude Code runs on Stop / Notification / UserPromptSubmit. It transitions the
// on-disk markers in internal/state by event TIMING (never message keywords —
// keyword detection proved fragile and was removed) and fires a desktop
// notification, suppressed when you're already watching that session's tab.
package hook

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/chenchaoyi/gtmux/internal/agentclient"
	"github.com/chenchaoyi/gtmux/internal/agentprofile"
	"github.com/chenchaoyi/gtmux/internal/agents"
	"github.com/chenchaoyi/gtmux/internal/codexterminal"
	"github.com/chenchaoyi/gtmux/internal/diag"
	"github.com/chenchaoyi/gtmux/internal/dsh"
	"github.com/chenchaoyi/gtmux/internal/events"
	"github.com/chenchaoyi/gtmux/internal/hqnudge"
	"github.com/chenchaoyi/gtmux/internal/hqpane"
	"github.com/chenchaoyi/gtmux/internal/hqworkspace"
	"github.com/chenchaoyi/gtmux/internal/i18n"
	"github.com/chenchaoyi/gtmux/internal/launchhost"
	"github.com/chenchaoyi/gtmux/internal/limits"
	"github.com/chenchaoyi/gtmux/internal/native"
	"github.com/chenchaoyi/gtmux/internal/notify"
	"github.com/chenchaoyi/gtmux/internal/prompt"
	"github.com/chenchaoyi/gtmux/internal/radar"
	"github.com/chenchaoyi/gtmux/internal/resume"
	"github.com/chenchaoyi/gtmux/internal/sessionpolicy"
	"github.com/chenchaoyi/gtmux/internal/state"
	"github.com/chenchaoyi/gtmux/internal/tabalert"
	"github.com/chenchaoyi/gtmux/internal/terminal"
	"github.com/chenchaoyi/gtmux/internal/tmux"
	"github.com/chenchaoyi/gtmux/internal/transcript"
)

// agentDisplay lists the coding agents gtmux recognizes at hook time, mapping
// `gtmux hook --agent <key>` to a notification display name. An agent absent here
// is a no-op (preserves "unknown agent does nothing"). This is just the
// known-agent gate + display name; per-agent EVENT SEMANTICS live in classify.go
// (each agent's own table, else the generic table). Install support for each is
// in install-hooks.
var agentDisplay = agents.DisplayNames()

// sendDesktopNotification routes desktop notifications; tests override it so
// notification assertions remain deterministic across macOS and Linux.
var sendDesktopNotification = notify.Send

// extractEvent returns the raw event from a positional hook arg: the token
// itself, or — when it's a JSON object (e.g. Codex's notify payload) — its
// "type" field.
func extractEvent(token string) string {
	if t := strings.TrimSpace(token); strings.HasPrefix(t, "{") {
		var p struct {
			Type string `json:"type"`
		}
		if json.Unmarshal([]byte(t), &p) == nil && p.Type != "" {
			return p.Type
		}
	}
	return token
}

// extractResumeFields tolerantly pulls a resumable session id and cwd from a hook
// payload whose key names vary by agent (Claude uses session_id/cwd; others use
// conversation_id, working_directory, …). Best-effort: returns "" for anything missing.
func extractResumeFields(raw []byte) (sid, cwd string) {
	var m map[string]any
	if json.Unmarshal(raw, &m) != nil {
		return "", ""
	}
	for _, k := range []string{"session_id", "sessionId", "conversation_id", "conversationId"} {
		if s, ok := m[k].(string); ok && s != "" {
			sid = s
			break
		}
	}
	for _, k := range []string{"cwd", "working_directory", "project_dir", "projectDir"} {
		if s, ok := m[k].(string); ok && s != "" {
			cwd = s
			break
		}
	}
	return sid, cwd
}

// decision is what a hook event implies, independent of the filesystem. Keeping
// it pure makes the (event, active-marker?) → mutations mapping unit-testable.
// compactManual is the trigger an agent reports on a compaction someone asked for by
// typing `/compact` at the prompt, as opposed to one the filling context forced mid-turn
// ("auto"). Claude's name for it; the decision keys on this value alone.
const compactManual = "manual"

type decision struct {
	setActive       bool // touch active/<pane>
	clearActive     bool // rm active/<pane>
	clearWaiting    bool // rm waiting/<pane>
	setWaiting      bool // touch waiting/<pane>
	setLastFinished bool // write <pane> to last-finished
	setFinished     bool // touch finished/<pane> (turn ended → idle; its mtime = now)
	clearFinished   bool // rm finished/<pane> (no longer idle: working/waiting/voided)
	notify          bool // fire a desktop notification
}

// decide maps a hook event (and whether an active turn is in progress for the
// pane) to its side effects. This is the heart of the hook and the contract the
// workspace depends on:
//
//   - UserPromptSubmit → start a turn (active on, waiting off); state-only, no notify.
//   - Stop             → end a turn (active+waiting off), record last-finished, notify.
//   - Notification     → record last-finished, notify; mark waiting ONLY mid-turn
//     (active present). A Notification while idle is Claude's idle nudge, not a
//     real "blocked on you", so it must NOT set waiting.
//   - Waiting           → the classifier confirmed an approval/plan/question is
//     pending (a side-effecting tool, ExitPlanMode, AskUserQuestion, …), so mark
//     waiting unconditionally and notify; the turn is still in progress.
//   - Resumed           → that pending wait was just answered (the plan/question
//     tool finished, the approval was responded to), so clear waiting silently;
//     the turn is still in progress, so we don't notify. It also RE-ARMS the turn
//     marker: a no-op when one is already there (Touch leaves its mtime, so the turn
//     start is preserved), and a recovery when something removed it mid-turn.
//
// sameSessionTurn says the event comes from the very session that owns the turn in
// progress. It only matters to SessionStart — see there.
// journalWorthy says whether an event belongs in the session journal.
//
// Everything does, except a `Resumed` that cleared nothing. Resumed is what a finished
// tool produces, and a Claude turn runs about ten tools (measured: 4711 calls over 459
// turns). Registering the tool event unscoped — which is what lets an approved
// permission clear its own waiting mark — would therefore add roughly 3500 records a
// day against a current total of 970, and that stream is what HQ's consumption
// watermark reads. A tool finishing is not news; a WAIT ending is, and that is the
// Resumed this keeps.
//
// The wake side already drew the same line (`d.clearWaiting && hadWaiting`), so this
// only brings the journal into agreement with it.
func journalWorthy(event string, hadWaiting bool) bool {
	return event != "Resumed" || hadWaiting
}

func decide(event string, activePresent, sameSessionTurn bool, compactTrigger string) decision {
	switch event {
	case "UserPromptSubmit", "TurnStarted":
		return decision{setActive: true, clearWaiting: true, clearFinished: true}
	case "Stop":
		// Turn ended → the pane is now idle; stamp finished/<pane> so its idle
		// duration is measured from NOW, not from the last TUI redraw.
		return decision{clearActive: true, clearWaiting: true, setLastFinished: true, setFinished: true, notify: true}
	case "Notification":
		// A Notification mid-turn marks waiting; the idle nudge (no active turn)
		// leaves the pane's existing finished stamp intact.
		return decision{setWaiting: activePresent, clearFinished: activePresent, setLastFinished: true, notify: true}
	case "Waiting":
		return decision{setWaiting: true, clearFinished: true, notify: true}
	case "Resumed":
		// A pending plan/question/approval was answered → the agent is working again.
		// Clear the wait silently and don't notify.
		//
		// setActive is a REPAIR, not a state change: Touch leaves an existing marker's
		// mtime alone, so a normal turn keeps its real start time, while a turn whose
		// marker went missing gets one back. The agent just finished a tool, which is
		// only something a running turn does — so if nothing says a turn is running,
		// something is wrong and this is the cheapest place to notice.
		return decision{setActive: true, clearWaiting: true, clearFinished: true}
	case "StopFailure":
		// The turn DIED on an agent/API failure — over, but NOT a normal finish:
		// clear the turn state without stamping finished (a crash must never read
		// as done) and without the finish notification. The crash is recorded to
		// the event stream (severity important) and wakes HQ.
		return decision{clearActive: true, clearWaiting: true}
	case "Interrupt":
		return decision{clearActive: true, clearWaiting: true, clearFinished: true}
	case "SessionStart":
		// A session announcing itself normally voids this pane's turn state: a marker
		// orphaned by a PRIOR session — or by a pane id reused across a tmux restart —
		// must not linger as a phantom "working"/"needs you", and the next
		// UserPromptSubmit re-arms.
		//
		// But that reasoning only holds for a DIFFERENT session. Claude announces a
		// SessionStart mid-turn when it compacts, carrying the same session id, and the
		// turn then continues without another prompt — so voiding it left a pane that
		// worked for another twenty minutes reading "idle", with nothing able to correct
		// it. Measured on %41: prompt at 23:41:13, SessionStart at 23:47:43 with the
		// identical session id, still "Incubating…" at 00:01.
		//
		// Same session + a turn in progress → the conversation is continuing, so leave
		// its state exactly as it is. (Same shape as staleStop, which ignores a Stop
		// from a session that no longer owns the pane.)
		if sameSessionTurn {
			return decision{}
		}
		return decision{clearActive: true, clearWaiting: true, clearFinished: true}
	case "SessionEnd":
		// Ending is unconditional: whoever it belonged to, the turn is over.
		return decision{clearActive: true, clearWaiting: true, clearFinished: true}
	case "PostCompact":
		// Compaction finished. Whether a turn continues depends on WHY it ran, and the
		// agent says which (compactTrigger):
		//
		//   - "auto": the context filled mid-turn; the same turn carries on afterwards
		//     with no further prompt. Re-arm the marker (Touch leaves an existing one's
		//     mtime alone, so a live turn keeps its real start) so a pane cannot come out
		//     of a compaction looking idle while it works.
		//   - "manual": someone typed `/compact` at the prompt. No turn was running and
		//     none starts — nothing will ever send a Stop to end one — so arming a marker
		//     here is what left an idle pane reading "working" for thirteen minutes on
		//     2026-09-15 (%20: PostCompact 15:54:22, next event the user's prompt at
		//     16:07:53). Touch nothing; the state the pane had before the compaction is
		//     the state it still has.
		//
		// An agent that does not say (no trigger field) is read as the mid-turn case: that
		// is the one the re-arm was written for, and the cost of being wrong there was a
		// pane working for twenty minutes while reading idle (%41, 2026-08-20).
		if compactTrigger == compactManual {
			return decision{}
		}
		return decision{setActive: true}
	case "PreCompact":
		// State-neutral: recorded to the event stream (so a `/compact` is confirmable
		// by a dispatcher) but touches NO marker — the turn's working/idle state is
		// unchanged by compaction starting.
		return decision{}
	default:
		return decision{}
	}
}

// agentAncestorPID walks up from this hook process to the agent process that
// spawned it — skipping shells + gtmux itself — so a later "move to tmux" can
// exit the original once its conversation is resumed under tmux. Returns
// (pid, comm); (0, "") when it can't tell (then we don't touch any process).
func agentAncestorPID() (int, string) {
	pid := os.Getpid()
	for i := 0; i < 8; i++ {
		ppid, comm := psInfo(pid)
		if i > 0 && comm != "" && !isShellComm(comm) {
			return pid, comm // an ancestor that isn't a shell/gtmux → the agent
		}
		if ppid <= 1 {
			return 0, ""
		}
		pid = ppid
	}
	return 0, ""
}

// psInfo returns a pid's parent pid + short command name (macOS/Linux `ps`).
func psInfo(pid int) (ppid int, comm string) {
	out, err := exec.Command("ps", "-o", "ppid=,comm=", "-p", strconv.Itoa(pid)).Output()
	if err != nil {
		return 0, ""
	}
	f := strings.Fields(strings.TrimSpace(string(out)))
	if len(f) < 2 {
		return 0, ""
	}
	ppid, _ = strconv.Atoi(f[0])
	return ppid, filepath.Base(f[len(f)-1])
}

func isShellComm(comm string) bool { return agents.ShellProcess(comm) }

// isSpareProcess reports whether comm names an agent's internal warm-spare/pool
// process rather than a real user-facing session. Claude pre-warms subprocesses
// named "bg-spare"; one can fire a hook (with a session id but no conversation),
// which must NOT be sensed as a native session.
func isSpareProcess(comm string) bool {
	return comm == "bg-spare"
}

// backgroundTask is one entry of Claude's Stop-payload `background_tasks` array:
// in-flight background work registered in the session. `Type` is a label like
// "shell"/"subagent"/"monitor"/"workflow"; `Command` is present only for shells.
type backgroundTask struct {
	Type        string `json:"type"`
	Status      string `json:"status"`
	Description string `json:"description"`
	Command     string `json:"command"`
}

// bgLabelMax caps the one-line label stored in the bg marker (a display hint).
const bgLabelMax = 80

// terminalBGStatus reports whether a background task's status means it's no longer
// in flight. Claude's array is documented to hold only running/pending/backgrounded
// work, but we filter defensively so a lingering finished entry can't keep a pane
// marked. Unknown statuses count as in-flight (fail toward showing the modifier).
func terminalBGStatus(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "completed", "complete", "done", "finished", "succeeded",
		"failed", "error", "errored", "killed", "exited", "cancelled",
		"canceled", "stopped", "terminated":
		return true
	}
	return false
}

// summarizeBackground returns how many background tasks are still in flight and a
// short label for them — the first shell's command line if any, else the first
// task's description (or type). Empty/nil input → (0, "").
// firstMeaningfulCommand reduces a background task's command to something a row can say.
//
// The label used to be the command verbatim, and a marker file keeps one line — so a
// SCRIPT-shaped command was labelled by its first line, which is almost never the part
// that says what it does. Seen on a real row: `prev=""`, the opening variable assignment
// of a polling loop, sitting where "what is running in the background" belongs.
//
// So: skip the lines that carry no information on their own — blank, comment, shell
// options, exports, plain assignments — and join what is left on one line. Everything is
// skipped only until the first real command; nothing is dropped from the middle, because
// a label that silently omits part of a command is worse than a long one (the caller
// truncates).
func firstMeaningfulCommand(cmd string) string {
	var out []string
	for _, raw := range strings.Split(cmd, "\n") {
		line := strings.TrimSpace(raw)
		if len(out) == 0 && (line == "" || strings.HasPrefix(line, "#") ||
			assignmentOnly(line) || strings.HasPrefix(line, "set ") || strings.HasPrefix(line, "export ")) {
			continue // still in the preamble
		}
		if line == "" {
			continue
		}
		out = append(out, line)
	}
	if len(out) == 0 {
		// All preamble (a command that really is just `X=1`): say that rather than nothing.
		return strings.TrimSpace(strings.ReplaceAll(cmd, "\n", " "))
	}
	return strings.Join(out, " ")
}

// assignmentOnly reports whether a line is nothing but `NAME=value` — a shell preamble
// that describes no work.
func assignmentOnly(line string) bool {
	eq := strings.IndexByte(line, '=')
	if eq <= 0 {
		return false
	}
	name := line[:eq]
	for i := 0; i < len(name); i++ {
		c := name[i]
		ok := c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (i > 0 && c >= '0' && c <= '9')
		if !ok {
			return false
		}
	}
	// `A=1 command args` IS a command (an env prefix); only a bare assignment is preamble.
	return !strings.ContainsAny(strings.TrimSpace(line[eq+1:]), " \t")
}

// notifySubtitle leads a banner's second line with the pane id.
//
// A notification is the one surface where the list is not on screen: you get a title, a
// truncated subtitle, and no way to look around. Measured on a real fleet, FOUR sessions
// held two panes each, and the worst pair was indistinguishable —
//
//	title "MP" / subtitle "api-service 服务端需求"
//	title "MP" / subtitle "api-service featu…"
//
// — same session name, same opening words, and macOS truncates the rest. `%11` costs four
// characters and is the same token the click jumps to, the pane browser leads with, and HQ
// refers to. Same rule as every other surface: the id is the anchor, the label is a gloss.
func notifySubtitle(pane, display string) string {
	if pane == "" {
		return display
	}
	if display == "" {
		return pane
	}
	return pane + " · " + display
}

func summarizeBackground(tasks []backgroundTask) (count int, label string) {
	count, label, _ = summarizeBackgroundDetail(tasks)
	return count, label
}

func summarizeBackgroundDetail(tasks []backgroundTask) (count int, label string, items []state.BackgroundItem) {
	inFlight := tasks[:0:0]
	for _, t := range tasks {
		if !terminalBGStatus(t.Status) {
			inFlight = append(inFlight, t)
		}
	}
	if len(inFlight) == 0 {
		return 0, "", nil
	}
	items = make([]state.BackgroundItem, 0, len(inFlight))
	for _, t := range inFlight {
		itemLabel := firstMeaningfulCommand(t.Command)
		if itemLabel == "" {
			if d := strings.TrimSpace(t.Description); d != "" {
				itemLabel = d
			} else {
				itemLabel = strings.TrimSpace(t.Type)
			}
		}
		kind := "task"
		if strings.Contains(strings.ToLower(t.Type), "agent") {
			kind = "subagent"
		}
		if itemLabel != "" {
			items = append(items, state.BackgroundItem{
				Kind:   kind,
				Label:  clampBgLabel(itemLabel),
				Detail: strings.TrimSpace(t.Status),
			})
		}
		if label == "" {
			if c := firstMeaningfulCommand(t.Command); c != "" {
				label = c
			}
		}
	}
	if label == "" {
		first := inFlight[0]
		if d := strings.TrimSpace(first.Description); d != "" {
			label = d
		} else {
			label = strings.TrimSpace(first.Type)
		}
	}
	if len(label) > bgLabelMax {
		label = strings.TrimSpace(label[:bgLabelMax]) + "…"
	}
	return len(inFlight), label, items
}

// nativeStateFor maps a canonical lifecycle event to the state stored for a
// non-tmux (native) session. remove=true drops the record (the session ended).
// "" state = no change (an event that doesn't move a native session's state).
func nativeStateFor(event string) (st string, remove bool) {
	switch event {
	case "SessionEnd":
		return "", true
	case "Stop", "Interrupt":
		return "idle", false
	case "StopFailure":
		// The turn died on an agent/API error: it is over, as it is for a tmux pane, whose
		// turn state decide clears. It used to leave the native record as it was, so a
		// session that crashed mid-turn read "working" (or "waiting") until its next
		// hook (%12, 2026-10-06). Idle is the only state the record has for "no turn
		// running". Where the transcript reader can tell the last message was an error
		// (today a readable Claude log ending on an API error) the radar marks the row
		// errored, as it does a tmux row; elsewhere the row reads plain idle.
		return "idle", false
	case "Waiting", "Notification": // Notification only reaches here as a wait
		return "waiting", false
	case "UserPromptSubmit", "TurnStarted", "Resumed":
		return "working", false
	case "SessionStart":
		return "idle", false
	}
	return "", false
}

// waitBody is the notification body for a "needs you" event, tailored to the
// kind of wait (permission / plan / question), else a generic prompt.
func waitBody(k Kind) string {
	switch k {
	case KindPlan:
		return i18n.Tr("Plan ready for review.", "计划已就绪，等你确认。")
	case KindQuestion:
		return i18n.Tr("Waiting for your answer.", "有个问题需要你回答。")
	case KindPermission:
		return i18n.Tr("Approval needed to continue.", "需要你确认后才能继续。")
	default:
		return i18n.Tr("Your input is needed to continue.", "需要你回复后才能继续。")
	}
}

// staleStop reports whether a terminal event is from a superseded session — a newer agent
// session now owns the pane — and must be ignored. It fires only when BOTH the
// recorded active session and the event's session are known, so the pre-session
// behavior (and agents that send no session id) is unchanged.
func staleStop(event, activeSession, eventSession string) bool {
	return (event == "Stop" || event == "Interrupt" || event == "StopFailure" || event == "SessionEnd") && activeSession != "" && eventSession != "" && activeSession != eventSession
}

// applyState performs a decision's filesystem mutations for pane.
func applyState(d decision, pane string) {
	if d.setActive {
		_ = state.Touch(state.ActivePath(pane))
	}
	if d.clearActive {
		state.Remove(state.ActivePath(pane))
	}
	if d.clearWaiting {
		state.Remove(state.WaitingPath(pane))
	}
	if d.setWaiting {
		_ = state.Touch(state.WaitingPath(pane))
	}
	if d.setLastFinished {
		_ = state.WriteLastFinished(pane)
	}
	if d.clearFinished {
		state.Remove(state.FinishedPath(pane))
	}
	if d.setFinished {
		// Remove first so a fresh Touch stamps mtime = NOW (Touch leaves an existing
		// marker's mtime untouched), making idle duration measured from this Stop.
		state.Remove(state.FinishedPath(pane))
		_ = state.Touch(state.FinishedPath(pane))
	}
}

// stdinIsTerminal reports whether stdin is a character device (a TTY or /dev/null) —
// the case where io.ReadAll must NOT be called: a TTY read blocks forever (never
// EOFs) and would steal the agent's keyboard input, and /dev/null yields nothing
// anyway. A real pipe (echo | gtmux hook, Claude's settings.json) or a file redirect
// is NOT a character device, so its payload is still drained. cgo-free (os only).
func stdinIsTerminal(stdin io.Reader) bool {
	f, ok := stdin.(*os.File)
	if !ok {
		return false
	}
	fi, err := f.Stat()
	if err != nil {
		return false
	}
	return fi.Mode()&os.ModeCharDevice != 0
}

// Run executes one hook invocation. args come after `gtmux hook`:
//   - `--agent <key>` selects the agent (default "claude" — Claude's settings.json
//     calls `gtmux hook` with no args, so the default keeps it working unchanged).
//   - a positional token is the raw event name (e.g. Codex passes "turn-ended");
//     otherwise the event is read from stdin's JSON `hook_event_name` (Claude).
//
// stdin is drained when it carries a payload (an unread pipe can block the caller),
// but NEVER when it is a terminal: a plugin that runs `gtmux hook` without redirecting
// stdin inherits the AGENT's controlling TTY, and io.ReadAll on a TTY never EOFs — the
// hook would hang in the agent's foreground process group and STEAL its keyboard input
// (the opencode-plugin wedge: every send after the first silently failed because a
// blocked `gtmux hook … Stop` held the pane's input). A TTY carries no JSON payload
// anyway (the event is the positional arg), so skip it. Always returns 0 — a hook must
// never fail the agent's turn.
// shouldDetachSyncHook reports whether this invocation should re-exec itself detached: a
// sync hook (codex/agy, which blocks the turn) that is not already the detached worker.
// Pure, so the decision is unit-testable without spawning a process.
func shouldDetachSyncHook(agentKey string, args []string) bool {
	return (agentKey == "codex" || agentKey == "agy") && !argsHave(args, "--detached")
}

func argsHave(args []string, flag string) bool {
	for _, a := range args {
		if a == flag {
			return true
		}
	}
	return false
}

// startDetachedHookWorker re-execs `gtmux hook --detached <args>` in its OWN session
// (setsid, so it survives this process exiting) with the buffered payload on stdin, and
// returns immediately — so a SYNC hook does not block the agent's turn on tmux
// captures/nudges. Returns false if it could not start (caller then runs synchronously).
// Unix-only build (darwin/linux), so SysProcAttr.Setsid is available.
func startDetachedHookWorker(args []string, payload []byte, origin launchhost.Evidence, process launchhost.AgentProcess) bool {
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	return spawnDetached(exe, append([]string{"hook", "--detached"}, args...), payload, launchHostEnv+"="+launchhost.Encode(origin), agentProcessEnv+"="+launchhost.EncodeAgent(process))
}

// spawnDetached starts exe in its own session with payload as its stdin, and returns
// without waiting.
//
// The payload rides in a file, never a pipe. Given any stdin that is not an *os.File,
// os/exec copies it in a goroutine of THIS process — and this process exits right after
// Start, so the copy usually died before it wrote a byte. The worker then read an empty
// payload: no session id, no cwd, no prompt. That was nearly every Codex hook (11 of 413
// UserPromptSubmit records in two days carried a summary), which left every Codex
// delivery without its receipt and made `gtmux send` and the HQ wake judge by the screen
// alone. A file has no copier: the worker reads the bytes whenever it gets to them.
func spawnDetached(exe string, argv []string, payload []byte, extraEnv ...string) bool {
	f, err := payloadFile(payload)
	if err != nil {
		return false
	}
	defer f.Close() // the worker holds its own copy of the descriptor
	cmd := exec.Command(exe, argv...)
	cmd.Stdin = f // discard stdout/stderr (nil)
	cmd.Env = append(os.Environ(), extraEnv...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return false
	}
	_ = cmd.Process.Release() // don't wait/reap — let it run free
	return true
}

// payloadFile is payload in an already-unlinked temporary file, rewound: nothing is left on
// disk once the last descriptor closes.
func payloadFile(payload []byte) (*os.File, error) {
	f, err := state.CreateTemp("", "gtmux-hook-*")
	if err != nil {
		return nil, err
	}
	_ = os.Remove(f.Name())
	if _, err := f.Write(payload); err != nil {
		f.Close()
		return nil, err
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}

func Run(stdin io.Reader, args []string) int {
	observedAt := time.Now().UnixNano()
	diag.SetProcess("hook", "system")
	var raw []byte
	agentKey := "claude"
	rawEvent := ""
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--agent":
			if i+1 < len(args) {
				agentKey = args[i+1]
				i++
			}
		default:
			if rawEvent == "" && !strings.HasPrefix(args[i], "-") {
				rawEvent = extractEvent(args[i])
			}
		}
	}
	defer func() {
		writeAgyHookResponse(agentKey, rawEvent, args)
	}()
	if !stdinIsTerminal(stdin) {
		if agentKey == "dsh" && rawEvent == "Usage" {
			raw, _ = io.ReadAll(io.LimitReader(stdin, (64<<10)+1))
		} else if agentKey == "gemini" && rawEvent == "Profile" {
			raw, _ = agentprofile.ReadModelHook(stdin)
			_, _ = io.Copy(io.Discard, stdin)
		} else {
			raw, _ = io.ReadAll(stdin)
		}
	}
	if agentKey == "dsh" && rawEvent == "Usage" {
		limits.ObserveDSHAccount(raw, time.Now())
		return 0
	}
	// Subagent hooks carry the parent's session_id or a distinct rootConversationId.
	// They must never change the parent's lifecycle, profile, binding or HQ wake state.
	if agentKey == "codex" {
		var child struct {
			ID string `json:"agent_id"`
		}
		_ = json.Unmarshal(raw, &child)
		if child.ID != "" {
			return 0
		}
	}
	if agentKey == "agy" && isAgySubagentHook(os.Getenv("TMUX_PANE"), raw) {
		return 0
	}
	// Capture historical ancestry before setsid/reparenting loses the launch chain.
	originEvent := rawEvent
	originTool := ""
	{
		var head struct {
			Event      string `json:"hook_event_name"`
			EventCamel string `json:"hookEventName"`
			ToolName   string `json:"tool_name"`
			ToolCall   *struct {
				Name string `json:"name"`
			} `json:"toolCall"`
		}
		_ = json.Unmarshal(raw, &head)
		if originEvent == "" {
			originEvent = head.Event
			if originEvent == "" {
				originEvent = head.EventCamel
			}
		}
		originTool = head.ToolName
		if originTool == "" && head.ToolCall != nil {
			originTool = head.ToolCall.Name
		}
	}
	originLifecycle := classifyPayload(agentKey, originEvent, originTool, raw).Lifecycle
	if originLifecycle == "" {
		originLifecycle = originEvent
	}
	// Capture allowlisted profile facts before a worker loses its parent chain.
	if !argsHave(args, "--detached") {
		if sid, _ := extractResumeFields(raw); sid != "" {
			home := ""
			if agentKey == "codex" {
				home = transcript.CodexHomeID()
			}
			if agentKey == "dsh" {
				home = dsh.HomeID()
			}
			agentprofile.Observe(agentKey, sid, home, originLifecycle, raw, true)
		}
	}
	origin := hookLaunchHost(agentKey, originLifecycle, argsHave(args, "--detached"))
	process := hookAgentProcess(agentKey, argsHave(args, "--detached"))
	// Codex and Antigravity CLI hooks run synchronously, so a hook blocks the turn
	// until this process returns. Re-exec ourselves DETACHED to do slow work and
	// return immediately (after emitting agy's JSON stdout via defer).
	if shouldDetachSyncHook(agentKey, args) && startHookWorker(args, raw, origin, process) {
		return 0
	}
	// A detached worker that read nothing lost its payload on the way: say so, or the event
	// lands with no session, cwd or prompt and nothing explains the missing receipt.
	if argsHave(args, "--detached") && len(strings.TrimSpace(string(raw))) == 0 {
		diag.For("hook").Warn("hook.payload.empty", "a detached hook worker read no payload", "agent", agentKey, "event", rawEvent)
	}
	var payload struct {
		HookEventName      string          `json:"hook_event_name"`
		HookEventNameCamel string          `json:"hookEventName"`
		OpencodeV2         bool            `json:"opencode_v2"`
		OpencodePrivate    bool            `json:"opencode_private"`
		Transcript         json.RawMessage `json:"transcript"`
		TurnID             string          `json:"turn_id"`
		SessionID          string          `json:"session_id"` // the agent's session id (Claude); "" otherwise
		TerminalClient     string          `json:"terminal_client"`
		ClientPID          int             `json:"client_pid"`
		ClientInstance     string          `json:"client_instance"`
		ToolName           string          `json:"tool_name"` // the tool a PreToolUse refers to (Claude)
		ToolCall           *struct {
			Name string `json:"name"`
		} `json:"toolCall"`
		Cwd              string `json:"cwd"`               // the agent's working dir (Claude)
		NotificationType string `json:"notification_type"` // Claude Notification kind (permission_prompt / idle_prompt / …)
		// Why a compaction ran (Claude's PreCompact/PostCompact): "auto" when the context
		// filled mid-turn, "manual" when someone typed `/compact` at the prompt. Absent on
		// agents that do not say → "" (read as the mid-turn case, the one the re-arm was
		// written for).
		Trigger string `json:"trigger"`
		// The submitted prompt (UserPromptSubmit) — the goal, the summary, and the
		// dispatch-verify head all come from it. RAW because agents disagree about its
		// TYPE: Claude sends a string, Kimi sends an array of content parts. Decoding
		// into a string simply left it empty (the Unmarshal error here is ignored, by
		// design, so one unknown field never costs the rest of the payload) — which on
		// Kimi meant every prompt reached gtmux with no text: no goal, no summary, and
		// a `goal-changed` wake that could not say what changed.
		Prompt        json.RawMessage `json:"prompt"`
		LastUserInput string          `json:"lastUserInput"` // Antigravity CLI camelCase prompt
		Assistant     string          `json:"assistant"`     // the final assistant text (opencode Stop) — gtmux-owned transcript (Tier 2)
		Error         json.RawMessage `json:"error"`         // Agents send either a string or an object.
		ErrorMessage  string          `json:"error_message"`
		// Claude's Stop/SubagentStop payload lists in-flight background work still
		// registered in the session ("running/pending + backgrounded"), so a hook can
		// tell "session is done" from "session is paused waiting for background work".
		// Antigravity (`agy`) reports the equivalent signal via `fullyIdle` + `transcriptPath`.
		// Optional + best-effort: absent/renamed → empty, never an error.
		BackgroundTasks []backgroundTask `json:"background_tasks"`
		FullyIdle       *bool            `json:"fullyIdle"`
		TranscriptPath  string           `json:"transcriptPath"`
	}
	_ = json.Unmarshal(raw, &payload)
	opencodePane := ""
	if agentKey == "opencode" && payload.OpencodeV2 && payload.OpencodePrivate {
		opencodePane = opencodePrivatePane()
	}
	if agentKey == "opencode" && rawEvent == "Transcript" {
		// A shared service cannot opt untracked desktop conversations into content
		// collection. Terminal scope is proved from the private server's live ancestry.
		if !payload.OpencodeV2 || payload.OpencodePrivate && opencodePane != "" {
			transcript.AppendOpencodeEvent(payload.SessionID, payload.Transcript)
		}
		return 0
	}
	errorText := hookError(payload.Error, payload.ErrorMessage)
	promptText := textOfPrompt(payload.Prompt)
	if promptText == "" && payload.LastUserInput != "" {
		promptText = cleanAgyPromptText(payload.LastUserInput)
	}
	if rawEvent == "" {
		rawEvent = payload.HookEventName
		if rawEvent == "" {
			rawEvent = payload.HookEventNameCamel
		}
	}
	if payload.ToolName == "" && payload.ToolCall != nil {
		payload.ToolName = payload.ToolCall.Name
	}
	agentSession := payload.SessionID
	resumeCwd := payload.Cwd
	if agentSession == "" || resumeCwd == "" {
		// Other agents key the id/cwd differently — fall back to a tolerant scan.
		sid, cwd := extractResumeFields(raw)
		if agentSession == "" {
			agentSession = sid
		}
		if resumeCwd == "" {
			resumeCwd = cwd
		}
	}

	display, known := agentDisplay[agentKey]
	if !known {
		return 0 // unknown agent → no-op
	}
	// Classify the raw event into a canonical lifecycle + (for Waiting) a kind.
	class := classifyPayload(agentKey, rawEvent, payload.ToolName, raw)
	event := class.Lifecycle
	waitKind := class.Kind
	// Claude's Notification carries a notification_type telling us exactly what it
	// is — so we don't guess from timing. Route the "needs you" kinds to Waiting and
	// let everything else (idle nudge, auth success, completion) stay telemetry. When
	// the field is absent (older Claude), fall back to the legacy mid-turn heuristic
	// (decide() only raises waiting when a turn is active).
	if agentKey == "claude" && rawEvent == "Notification" {
		switch payload.NotificationType {
		case "permission_prompt", "agent_needs_input":
			event, waitKind = "Notification", KindPermission
		case "elicitation_dialog":
			event, waitKind = "Notification", KindQuestion
		case "":
			event, waitKind = "Notification", KindPermission // no type → legacy heuristic
		default:
			event = "" // idle_prompt / auth_success / agent_completed / … → not a wait
		}
	}
	if event == "" {
		debugf("telemetry no-op: agent=%s raw=%q tool=%q", agentKey, rawEvent, payload.ToolName)
		return 0
	}

	// opencode has no on-disk conversation log, so gtmux keeps its OWN transcript:
	// the plugin pipes the user prompt (UserPromptSubmit) and the final assistant
	// text (Stop) alongside the session id, and we append them for the digest's
	// goal/last/ask (Tier 2). Empty text/session is a no-op; other agents read their
	// own logs and never take this path.
	if agentKey == "opencode" && agentSession != "" && (!payload.OpencodeV2 || payload.OpencodePrivate && opencodePane != "") {
		switch rawEvent {
		case "UserPromptSubmit":
			transcript.AppendOpencode(agentSession, "user", promptText)
		case "Stop":
			transcript.AppendOpencode(agentSession, "assistant", payload.Assistant)
		}
	}

	// The pane id ($TMUX_PANE, e.g. %12) is the state key. Outside tmux we can't
	// key state or name the session — degrade to a generic, state-less notify.
	//
	// The env var is the FIRST signal, no longer the only one: an agent may run its
	// conversation in a process that inherits neither the tty nor the tmux env
	// (Claude Code's background session host), and such a hook used to be filed as a
	// native session while the pane it belongs to went silently blind. When the env
	// is empty we ask the process tree instead — see paneidentity.go.
	envPane := os.Getenv("TMUX_PANE")
	pane := envPane
	codexPaneChecked := agentKey == "dsh" || agentKey == "opencode" && payload.OpencodeV2
	if agentKey == "opencode" && payload.OpencodeV2 {
		pane = ""
		if payload.OpencodePrivate {
			pane = opencodePane
		}
	}
	codexProcessBound := false
	if agentKey == "dsh" {
		pane = ""
	} // A shared Web server's launcher never owns a pane.
	var terminalAttachment agentclient.Attachment
	if agentKey == "dsh" && payload.TerminalClient != "" {
		if a, ok := terminalForSession(agentKey, dsh.HomeID(), agentSession); ok &&
			a.Client == payload.TerminalClient && a.PID == payload.ClientPID && a.Instance == payload.ClientInstance {
			terminalAttachment = a
			pane = a.Pane
		}
	}
	if agentKey == "codex" && rawEvent == "UserPromptSubmit" && transcript.SessionBindingToken(promptText) != "" {
		// A rejected witness must not be bypassed by the older unique-cwd
		// fallback. Leave it pane-less until its exact target can be verified.
		pane = codexSubmittedBinding(promptText, agentSession, time.Now().Unix())
		codexPaneChecked = true
	}
	if !codexPaneChecked && agentKey == "codex" && !isHelperSession(agentSession) && !isHelperPrompt(promptText) {
		if f, ok := codexHookFrontend(transcript.CodexHomeID(), agentSession); ok &&
			process.PID == f.BackendPID && process.Start == f.BackendStart {
			pane, codexPaneChecked = f.Pane, true
		}
	}
	if !codexPaneChecked && agentKey == "codex" && !isHelperSession(agentSession) &&
		!(event == "UserPromptSubmit" && isHelperPrompt(promptText)) {
		if resolved := bindCodexHookProcess(agentSession, resumeCwd, event, process, time.Now().Unix()); resolved != "" {
			pane, codexPaneChecked, codexProcessBound = resolved, true, true
		}
	}
	if !codexPaneChecked && agentKey == "codex" && (event == "Stop" || event == "Interrupt" || event == "StopFailure") && resumeCwd == "" {
		// Some Codex completions arrive without session/cwd and inherit the
		// app-server's first client's TMUX_PANE. Match a unique completed rollout
		// to its active binding; never end the inherited pane on that evidence.
		panes := codexPanes()
		boundaryKind := "task_complete"
		if event == "Interrupt" {
			boundaryKind = "turn_aborted"
		}
		if event == "StopFailure" {
			boundaryKind = ""
		}
		resolved, sid := codexEndPane(boundaryKind, agentSession, panes, codexBoundSessions(panes),
			codexActiveSessions(panes), transcript.CodexLastTurnBoundary, time.Now())
		if resolved != pane {
			debugf("codex Stop pane corrected: inherited=%s resolved=%s", pane, resolved)
		}
		pane = resolved
		if agentSession == "" {
			agentSession = sid
		}
		codexPaneChecked = true
	} else if !codexPaneChecked && agentKey == "codex" && resumeCwd != "" {
		// Codex may run hooks from a shared app-server that inherited another
		// client's TMUX_PANE. Its payload cwd belongs to this session, so check
		// the env pane against the live Codex panes before writing any pane state.
		panes := codexPanes()
		resolved := codexPaneForCwd(pane, resumeCwd, agentSession, panes, codexBoundSessions(panes))
		if resolved != pane {
			debugf("codex pane corrected by hook cwd: env=%s resolved=%s", pane, resolved)
		}
		pane = resolved
		codexPaneChecked = true
	} else if !codexPaneChecked && agentKey == "codex" && event == "Waiting" {
		// PermissionRequest may carry neither cwd nor session id. The shared
		// app-server's inherited TMUX_PANE then points at its first client, not
		// necessarily the one displaying the approval. Only a unique bound
		// session can own this hook; radar senses a menu in its own pane later.
		panes := codexPanes()
		resolved := codexWaitingPane(agentSession, panes, codexBoundSessions(panes))
		if resolved != pane {
			debugf("codex Waiting pane corrected: inherited=%s resolved=%s", pane, resolved)
		}
		pane = resolved
		codexPaneChecked = true
	}
	if agentKey == "codex" && event == "SessionEnd" && agentSession != "" {
		// Every end belongs to its session ID, including unregistered clients
		// and helper sessions. A native record is not ownership proof: its
		// absence must never permit an inherited pane to end another turn.
		bound := codexBoundSessions(codexPanes())
		if bound[pane] != agentSession {
			if pane != "" {
				diag.For("hook").Info("codex.session_end.pane_mismatch", "rejected a pane not bound to the ending session",
					"env_pane", envPane, "candidate_pane", pane, "agent_session", agentSession,
					"bound_session", bound[pane], "cwd_present", resumeCwd != "")
			}
			pane = ""
		}
		codexPaneChecked = true
	}
	if pane == "" && !codexPaneChecked {
		if p := paneFromAncestry(); p != "" {
			debugf("pane resolved from ancestry (no $TMUX_PANE): %s", p)
			pane = p
		}
	}
	if agentKey == "agy" && envPane == "" && pane != "" && isAgySubagentHook(pane, raw) {
		return 0
	}
	if agentKey == "dsh" {
		pane = terminalAttachment.Pane
	}

	// Reject explicit late same-turn repair before saving resume/native observations
	// or mutating markers. A genuine new start and legacy unknown IDs remain usable.
	if agentKey == "codex" && decide(event, false, false, payload.Trigger).setActive &&
		completedCodexRearm(event, pane, agentSession, payload.TurnID) {
		return 0
	}

	session := ""
	if pane != "" {
		session = tmux.Display(pane, "#{session_name}")
	}
	// Codex PermissionRequest fires BEFORE its auto-review decides whether a
	// human is needed. A hook event alone is therefore not a waiting signal:
	// confirm a live approval menu that survives a short settling interval.
	// The hook is already detached, so this does not hold up Codex. Ownerless
	// requests remain for the radar's per-pane screen fallback.
	if agentKey == "codex" && event == "Waiting" {
		if pane == "" || !confirmCodexHumanWait(pane, tmux.CapturePane, time.Sleep) {
			reason := "no_live_menu"
			if pane == "" {
				reason = "no_verified_pane"
			}
			debugf("codex PermissionRequest is not a user wait: pane=%q reason=%s", pane, reason)
			diag.For("hook").Act("act.wait.suppressed", "system", pane, diag.OK,
				"Codex permission request did not require user input", "reason", reason, "agent", agentKey)
			return 0
		}
	}

	// Capture a resumable session for `restore` (#4): if we know the agent's
	// session id and a stable tmux locator, persist {agent, id, cwd} so a reboot
	// can relaunch the conversation. Keyed by session:window.pane — the same
	// coordinates tmux-resurrect restores by — so the record matches post-reboot.
	homeID, creationClient := "", ""
	if agentKey == "codex" {
		homeID, creationClient = transcript.CodexHomeID(), transcript.CodexClient(agentSession)
	}
	if agentKey == "dsh" {
		homeID = dsh.HomeID()
	}
	goal := ""
	if event == "UserPromptSubmit" {
		goal = goalOf(promptText)
	}
	// Snapshot role before this hook can create or update its own resume
	// record. Otherwise a late worker event can attest to its own identity.
	role := ""
	if pane != "" && session != "" && agentSession != "" &&
		(event == "Stop" || event == "StopFailure" || goal != "") {
		role = workspaceTerminalRole(pane, agentKey, homeID, agentSession, resumeCwd)
	}
	if pane != "" && !codexProcessBound && (resume.Resumable(agentKey) || terminalAttachment.Client != "") {
		if loc := tmux.Display(pane, "#{session_name}:#{window_index}.#{pane_index}"); loc != "" {
			cwd := resumeCwd
			if cwd == "" {
				cwd = tmux.Display(pane, "#{pane_current_path}")
			}
			sid := agentSession
			if sid == "" && agentKey == "codex" {
				// Codex's notify carries no conversation id — derive it from the
				// on-disk rollout whose session_meta.cwd is this pane's dir. Without
				// this, restore couldn't resume Codex and its chat mode stayed empty.
				sid, _ = transcript.CodexSessionForCwd(cwd)
			}
			// Only a real conversation may take a pane it doesn't already own: the agent
			// runs slash commands (`/usage`) as their OWN session in the SAME pane, and
			// letting one of those claim the record pointed restore at a command stub
			// instead of the work session. See resumeowner.go.
			if sid != "" && (terminalAttachment.Client != "" || ownsPane(loc, agentKey, sid)) {
				var hqObservation resume.HQObservation
				if (event == "SessionStart" || event == "UserPromptSubmit") &&
					hqpane.SameDir(cwd, state.HQHome()) {
					generation := tmux.PaneGeneration(pane)
					switch agentKey {
					case "claude":
						client, ok := codexterminal.ForegroundClaude(pane, os.Getpid())
						if generation != "" && ok && generation == tmux.PaneGeneration(pane) {
							hqObservation = resume.HQObservation{Generation: generation, ObservedAtNS: observedAt,
								ClientPID: client.PID, ClientBirth: client.Start, ClientTTY: client.TTY}
						}
					case "agy":
						client, ok := codexterminal.ForegroundAgy(pane, 0)
						fresh, freshOK := launchhost.ReadAgent(client.PID)
						if generation != "" && ok && freshOK && process.PID == client.PID &&
							process.Start != "" && fresh.Start == process.Start &&
							process.ObservedAtNS > 0 && generation == tmux.PaneGeneration(pane) {
							hqObservation = resume.HQObservation{Generation: generation, ObservedAtNS: process.ObservedAtNS,
								ClientPID: client.PID, ClientBirth: client.Start, ClientTTY: client.TTY}
						}
					}
				}
				_ = resume.SaveObserved(loc, resume.Record{
					HQObservation:  hqObservation,
					HomeID:         homeID,
					TerminalClient: terminalAttachment.Client,
					Agent:          agentKey, SessionID: sid, Cwd: cwd,
					Launcher:  launcherFor(loc, pane, agentKey, event),
					UpdatedAt: time.Now().Unix(),
				})
			} else if sid == "" && event == "SessionStart" {
				// A newly launched different agent with no conversation id yet must clear
				// any stale resume binding left behind by a prior agent on this locator so
				// chat/profile readers never serve the previous agent's conversation.
				if prev, ok := resume.Load(loc); ok && prev.Agent != "" && prev.Agent != agentKey {
					resume.Remove(loc)
				}
			}
		}
	}

	// Agent-internal helper filter (see helper.go): a pane-less session whose
	// UserPromptSubmit carries a known helper system prompt is not anyone's
	// session — don't sense it, don't stream it, don't bill it to HQ's unread
	// debt. Its SessionStart has already streamed (nothing identified it yet), so
	// append the pairing pane-less SessionEnd: the existing lifecycle-BLINK
	// exclusion (hq's unreadBlinks, count and pull alike) then swallows the pair.
	// The marker makes every later event of the session a no-op.
	if pane == "" && agentSession != "" {
		if event == "UserPromptSubmit" && isHelperPrompt(promptText) {
			markHelperSession(agentSession)
			native.Remove(agentSession, homeID) // drop what its SessionStart just recorded
			events.Append(events.Record{Ts: time.Now().Unix(), Event: "SessionEnd", Agent: display, AgentSession: agentSession})
			debugf("helper session filtered: agent=%s session=%q", agentKey, agentSession)
			return 0
		}
		if isHelperSession(agentSession) {
			if event == "SessionEnd" {
				unmarkHelperSession(agentSession)
			}
			debugf("helper session event swallowed: agent=%s event=%s session=%q", agentKey, event, agentSession)
			return 0
		}
	}

	// Outside tmux (no pane) we can't key pane state, but the hook still carries a
	// session_id + cwd — so record the session so the radar can SENSE it as a
	// `source: "native"` row (sense-only: no view/jump/send). Keyed by session, not
	// pane. SessionEnd removes it; other lifecycle events set working/waiting/idle.
	// SessionEnd belongs to the session ID even if its inherited pane is wrong.
	// Other agents retire their native record; shared Codex frontends need stronger proof.
	if event == "SessionEnd" && agentSession != "" {
		if agentKey != "codex" {
			native.Remove(agentSession, homeID)
		}
		// Codex's shared backend PID is not a frontend attachment identity. A late
		// SessionEnd cannot retire another frontend's newer observation. Exact binding
		// receipts and ordinary process/grace pruning remain the retirement evidence.
	}
	if pane == "" && agentSession != "" {
		previous, _ := native.Load(agentSession, homeID)
		if staleTurnEvent(event, previous.TurnID, payload.TurnID) ||
			((event == "Resumed" || event == "Waiting" || event == "Stop") && previous.EndReason != "") {
			return 0
		}
		nativeTurnID := previous.TurnID
		if event == "UserPromptSubmit" || event == "TurnStarted" {
			nativeTurnID = payload.TurnID
		}
		if agentKey == "codex" && event != "SessionStart" && event != "SessionEnd" {
			if err := sessionpolicy.MarkExternal(agentSession, time.Now().Unix()); err != nil {
				diag.For("hook").Warn("external.fence.failed", "could not save native consent boundary", "agent_session", agentSession, "error", err)
			}
		}
		if st, remove := nativeStateFor(event); !remove && st != "" {
			pid, comm := 0, ""
			processStart := ""
			if agentKey == "codex" || agentKey == "agy" {
				pid, comm, processStart = process.PID, process.Comm, process.Start
			} else {
				pid, comm = agentAncestorPID()
			}
			host := previous.LaunchHost
			if launchIdentityEvent(originLifecycle) {
				host = origin
			}
			// Skip an agent's internal warm-spare/pool process (Claude's "bg-spare"):
			// it fires hooks with a session id but is never a real user-facing session
			// (no conversation), so recording it would pop a phantom "native" radar row.
			if !isSpareProcess(comm) {
				if err := native.Save(native.Record{
					Agent: agentKey, SessionID: agentSession, Cwd: resumeCwd,
					HomeID: homeID, CreationClient: creationClient, LaunchHost: host,
					Event: event,
					State: st, UpdatedAt: time.Now().Unix(), PID: pid, Comm: comm, ProcessStart: processStart,
					ProcessObservedAtNS: process.ObservedAtNS,
					EndReason:           turnOutcome(event), TurnID: nativeTurnID,
					// The hook runs under the agent, under the shell, under the terminal
					// app — so its own env/ancestry names the hosting terminal (Warp,
					// Ghostty, …) for the radar row's `terminal` field.
					Terminal: terminal.HostAppName(),
				}); err != nil {
					diag.For("hook").Warn("native.save.failed", "could not persist native observation", "agent_session", agentSession, "event", event, "error", err)
				}
			}
		}
	}

	// A Stop from a SUPERSEDED agent session (a newer session now owns this pane,
	// e.g. after /clear or a relaunch) must not clear the current session's state
	// or notify — it's a late, out-of-order hook (cmux issue #5908).
	if pane != "" && staleStop(event, state.ReadMarker(state.ActivePath(pane)), agentSession) {
		debugf("ignored stale Stop: agent=%s event-session=%q active-session=%q",
			agentKey, agentSession, state.ReadMarker(state.ActivePath(pane)))
		return 0
	}

	activePresent := pane != "" && state.Exists(state.ActivePath(pane))
	priorWaitKind := ""
	hadWaiting := false
	turnStart := int64(0) // the active marker's mtime = turn start (for the done wake's duration)
	var turnStartTime time.Time
	if pane != "" {
		priorWaitKind = state.ReadMarker(state.WaitingPath(pane))
		hadWaiting = state.Exists(state.WaitingPath(pane))
		if fi, err := os.Stat(state.ActivePath(pane)); err == nil {
			turnStartTime = fi.ModTime()
			turnStart = turnStartTime.Unix()
		}
	}
	// A SessionStart (or any event) from the session that owns the in-flight turn is
	// that conversation continuing, not a new one taking the pane.
	sameSessionTurn := activePresent && agentSession != "" &&
		agentSession == state.ReadMarker(state.ActivePath(pane))
	d := decide(event, activePresent, sameSessionTurn, payload.Trigger)
	if pane != "" {
		if !acceptPaneTurn(event, pane, payload.TurnID, sameSessionTurn) {
			return 0
		}
		applyState(d, pane)
		applyTurnOutcome(event, pane, errorText)
		if d.setFinished {
			if err := state.RecordCompletion(pane, agentKey, agentSession, payload.TurnID, time.Now()); err != nil {
				diag.For("hook").Warn("completion.write_failed", "could not persist turn completion evidence", "error", err)
			}
		}
		if terminalAttachment.Pane == pane && agentclient.ProvidesLifecycle(terminalAttachment.Client) {
			if err := agentclient.ObserveLifecycle(terminalAttachment, event, payload.TurnID, time.Now()); err != nil {
				diag.For("hook").Warn("terminal.lifecycle.write_failed", "native lifecycle evidence could not be saved", "error", err.Error())
			}
		}
		// Record the agent session on the active marker so a later superseded Stop
		// can be told apart (#5908). No session id → plain marker, unchanged.
		// Touch preserves a continuation's start, but rewriting the same payload
		// would undo that by replacing its mtime. Actual starts still refresh it.
		continuingCodex := agentKey == "codex" && sameSessionTurn && (event == "Resumed" || event == "PostCompact")
		if d.setActive && agentSession != "" && !continuingCodex {
			_ = state.WriteMarker(state.ActivePath(pane), agentSession)
		}
		// The waiting marker carries the KIND (permission/plan/question) so the
		// radar + notification can say what's actually needed.
		if d.setWaiting {
			_ = state.WriteMarker(state.WaitingPath(pane), string(waitKind))
		}
		// Terminal-tab attention marker (tabalert): the FAST path. A tab that should say
		// "someone here is blocked" says it the moment the agent's own event lands, not on
		// the next tick. The slow tick reconciles as a backstop for a missed event — the
		// same hook-fast / tick-backstop shape the rest of gtmux uses.
		if d.setWaiting || d.clearWaiting {
			tabalert.Reconcile()
		}
		// Background-work modifier: on Stop, record whether the settled turn still
		// has in-flight background work (Claude's background_tasks or Antigravity's
		// fullyIdle + transcript tail) so the radar can mark the idle row "background
		// running" and list parallel items; an empty set clears it. Any transition
		// that leaves the pane not-idle (clearFinished) drops the marker too.
		switch {
		case event == "Stop":
			count, label, items := summarizeBackgroundDetail(payload.BackgroundTasks)
			if agentKey == "agy" && count == 0 {
				count, label, items = summarizeAgyBackground(payload.FullyIdle, payload.TranscriptPath, agentSession)
			}
			if count > 0 {
				// Do not fire a premature desktop "done" notification while parallel
				// subagents or background commands are still in flight.
				d.notify = false
				diag.For("hook").Act("act.notify.suppressed", "system", pane, diag.OK,
					"suppressed a completion notification while background work is still running",
					"reason", "background_running", "agent", agentKey, "bg_count", count)
			}
			_ = state.WriteBackgroundItems(pane, count, label, items)
		case d.clearFinished || event == "StopFailure":
			state.ClearBackground(pane)
		}
		if event == "SessionEnd" || (event == "SessionStart" && !sameSessionTurn) {
			state.Remove(state.UsageWarnPath(pane))
		}
		applyReviewFlagForHook(event, pane, activePresent, turnStartTime)
	}
	// Don't re-notify a Waiting already flagged with the same kind — a generic
	// agent's PreToolUse can re-fire while you're still deciding.
	if event == "Waiting" && waitKind != "" && priorWaitKind == string(waitKind) {
		d.notify = false
	}
	debugf("agent=%s raw=%q event=%s kind=%q pane=%q session=%q agent-session=%q active=%v notify=%v",
		agentKey, rawEvent, event, waitKind, pane, session, agentSession, activePresent, d.notify)

	// Session-events (session-events change): append this lifecycle event to the
	// rotated events.jsonl — the same source feeding the markers/notify/nudge —
	// so gtmux HQ (and any consumer) can SUBSCRIBE to all sessions' execution by
	// tailing `gtmux events`. Best-effort; never blocks the hook.
	// Additive summary/class (hq-dispatch): on a prompt submission, record the
	// prompt's normalized head so a dispatcher can confirm delivery from the stream
	// (not by screen-reading); on a turn end, record the reply tail + asking/report.
	// goal is the submission's INSTRUCTION ("" when the payload is harness-injected
	// content or our own wake line echoed back). Computed once and used twice: it stamps
	// the record's origin (which lifts a real instruction out of `routine` — an HQ that
	// pulls a filtered stream must be able to SEE what the user told a session to do)
	// and it is the goal-changed wake's payload. One classifier, so the tier and the
	// wake can never disagree about what a user act is.
	client := ""
	if pane == "" && (agentKey == "codex" || agentKey == "dsh" || agentKey == "opencode" && payload.OpencodeV2) {
		client = "unconfirmed"
	}
	var learning *bool
	if client == "unconfirmed" {
		allowed := sessionpolicy.LearnEvent(pane, agentKey, agentSession, client, time.Now().Unix(), homeID)
		learning = &allowed
	}
	observe := sessionpolicy.ObserveEvent(pane, agentKey, agentSession, client, time.Now().Unix(), homeID)
	summary, evClass := "", ""
	if event != "" {
		if observe {
			summary, evClass = eventSummary(event, promptText, pane, agentSession, agentKey)
		}
		// A crash record carries the error head as its summary (DATA) so the wake
		// line and the pulled delta both name what killed the turn.
		if event == "StopFailure" && summary == "" {
			summary = clampData(errorText, 100)
		}
		origin := ""
		if goal != "" {
			origin = events.OriginInstruction
		}
		if journalWorthy(event, hadWaiting) {
			events.Append(events.Record{
				Ts: time.Now().Unix(), Event: event, State: decisionState(d, event),
				Pane: pane, Session: session, Agent: display, Kind: string(waitKind),
				DispatchHash: matchedDispatchHash(event, pane, promptText, observe), Summary: summary, Class: evClass, Origin: origin, TerminalRole: role,
				// Recorded on EVERY event, not just the pane-less ones: which record will
				// need attributing later is not knowable when it is written.
				AgentSession: agentSession, HomeID: homeID, Client: client, KnowledgeAllowed: learning,
			})
		}
	}

	// HQ wake channel (hq-perception-v2). All gated on a live HQ pane (no HQ → zero
	// cost) + hqNudge; every line goes through hqwake's signal format + hqnudge's
	// draft guard. The wake is the ONLY knock — no producer-side suppression.
	if pane != "" {
		// Enrollment (建联): the first hook from a never-seen pane wakes HQ once to
		// enroll the newcomer; SessionEnd un-enrolls (and tallies the departure).
		if event == "SessionEnd" {
			unenroll(pane)
		} else {
			ensureEnrolled(pane, display)
		}
		// Enter-waiting (P1): a FRESH waiting transition informs a live hq pane. Before
		// the viewing suppression — that gate is the USER's eyes; HQ learns regardless.
		if d.notify && d.setWaiting {
			nudgeSupervisor(pane, string(waitKind), agentKey, homeID, agentSession, payload.TurnID)
		}
		// Resolved edge (incident ⑤): a wait that EXISTED is now cleared (the user
		// answered in-pane, or the agent resumed) → tell HQ so it drops any stale chase.
		if d.clearWaiting && hadWaiting &&
			(event == "UserPromptSubmit" || event == "TurnStarted" || event == "Resumed" || event == "Stop" || event == "StopFailure" || event == "Interrupt") {
			nudgeResolved(pane, priorWaitKind)
		}
		// Dual-channel awareness: the user submitted a NEW prompt directly into a pane
		// (not via HQ). Tell a live HQ so it senses this user-direct task rather than
		// working from a stale ledger. `goal` is the full instruction, not the event
		// summary: the summary is a 40-rune head built for dispatch matching, and it is
		// empty for a slash command — which is a user act, not silence.
		// nudgeGoalChanged dedups per pane and excludes HQ's own prompts.
		if event == "UserPromptSubmit" {
			nudgeGoalChanged(pane, goal)
		}
		// A crashed turn (StopFailure) must never read as a finish — wake HQ as such,
		// and surface a burst-gated desktop attention banner for non-HQ worker panes.
		if event == "StopFailure" {
			if nudgeCrash(pane, errorText) && client != "unconfirmed" {
				_, isHQ := hqpane.FindOther(pane)
				if !isHQ && !(session != "" && terminal.ForSession(session).IsViewing(session)) {
					title := session
					if title == "" {
						title = display
					}
					msg := i18n.Tr("Turn ended with an error. Open the session to inspect.", "本轮执行异常中断，打开会话查看。")
					if clean := clampData(strings.TrimSpace(errorText), 140); clean != "" {
						msg = "⚠ " + clean
					}
					sendDesktopNotification(notify.Options{
						Kind:     "attention",
						Title:    title,
						Subtitle: notifySubtitle(pane, display),
						Message:  msg,
						Pane:     pane,
						Session:  session,
						IconPath: radar.BuiltinIconPath(agentKey),
					})
					diag.For("hook").Act("act.notify", "system", pane, diag.OK, "queued a desktop crash notification",
						"kind", "attention", "agent", agentKey)
				}
			}
		}
		if event == "Stop" {
			// ANY session's completion — tracked dispatch or user-direct alike — wakes
			// HQ for a judgment (unattended; attended completions tally into the tick).
			// The dispatch ledger status is DERIVED live (it settles to "done" itself).
			if evClass == "asking" {
				// Turn-end awareness (incident ⑥): a reply that ASKED the user a question
				// (no menu raised) wakes as `asks`; the done wake would be redundant.
				nudgeAsking(pane, summary)
			} else {
				wakeDone(pane, summary, turnStart)
			}
			// Reclaim-suggest sweep (incident ⑦): surface any dispatch that now looks
			// safely reclaimable. Runs only with a live HQ; git checks touch rare candidates.
			sweepReapSuggestions()
		}
	}

	if event == "Stop" {
		_ = hqworkspace.RequestGoalCheck(state.HQHome())
	}

	// Draft-guard drain: a turn-end (any pane's Stop, but HQ's own especially) is a
	// natural empty-box moment — flush any nudges queued behind a half-typed HQ draft.
	// Cheap-gated: Pending() is a dir scan, so we only compute the HQ pane / capture it
	// when something is actually waiting.
	if event == "Stop" && hqnudge.Pending() {
		hqnudge.Drain(findSupervisorPane(""))
	}

	// Usage-watch (usage-watch change): every event refreshes this session's token
	// counters and evaluates the session layers → amber marker + a once-per-layer
	// hq nudge. Tool-call-driven hooks make this near-real-time during real burn.
	watchUsage(agentKey, agentSession, pane)

	if client == "unconfirmed" {
		// Desktop alerts use the polling hub, with identity and owner notification consent.
		if d.notify {
			diag.For("hook").Act("act.notify.suppressed", "system", pane, diag.OK,
				"notification uses the consent-aware server route", "reason", "server_route", "agent", agentKey)
		}
		return 0
	}
	if !d.notify {
		return 0
	}
	if session != "" && terminal.ForSession(session).IsViewing(session) {
		debugf("suppressed: already viewing session=%q", session)
		diag.For("hook").Act("act.notify.suppressed", "system", pane, diag.OK,
			"suppressed a notification for the session being viewed", "reason", "already_viewing", "agent", agentKey)
		return 0
	}

	icon := radar.BuiltinIconPath(agentKey)
	// Differentiate copy/sound: "finished" (calm) vs "needs your input" (urgent).
	// The session name is the bold title; the agent name is the subtitle.
	kind := "done"
	body := i18n.Tr("Turn finished. Open the session to review.", "本轮已结束，打开会话查看。")
	if event == "Notification" || event == "Waiting" {
		kind = "input"
		body = waitBody(waitKind)
	}
	// HQ is a meta-layer: suppress its ROUTINE `done` notification — a chief-of-staff
	// finishing a think-cycle constantly must not buzz the user (the noise it exists to
	// reduce). Its `input` (it needs your decision) is the one thing HQ should surface,
	// so that still fires. hqpane.FindOther(self) resolves whether THIS pane is the HQ.
	if kind == "done" {
		isHQ := false
		if pane != "" {
			_, isHQ = hqpane.FindOther(pane)
		}
		if reason := doneNotificationSuppression(agentKey, pane, isHQ); reason != "" {
			debugf("suppressed done notification reason=%s pane=%q", reason, pane)
			diag.For("hook").Act("act.notify.suppressed", "system", pane, diag.OK,
				"suppressed a completion notification", "reason", reason, "agent", agentKey)
			return 0
		}
	}
	title := session
	if title == "" {
		title = display
	}
	sendDesktopNotification(notify.Options{
		Kind:     kind,
		Title:    title,
		Subtitle: notifySubtitle(pane, display),
		Message:  body,
		Pane:     pane,
		Session:  session,
		IconPath: icon,
	})
	diag.For("hook").Act("act.notify", "system", pane, diag.OK, "queued a desktop notification",
		"kind", kind, "agent", agentKey)
	return 0
}

// workspaceTerminalRole binds the supervisor stamp to the live source
// conversation. A stale hook for a replaced occupant does not inherit the role.
func workspaceTerminalRole(pane, agent, home, session, sourceCwd string) string {
	if _, self := hqpane.FindOther(pane); !self {
		return events.TerminalRoleWorker
	}
	hqHome := state.HQHome()
	if hqpane.SameDir(sourceCwd, hqHome) {
		loc := tmux.Display(pane, "#{session_name}:#{window_index}.#{pane_index}")
		if r, ok := resume.LoadLive(loc); ok && r.Agent == agent && r.HomeID == home &&
			r.SessionID == session && hqpane.SameDir(r.Cwd, hqHome) {
			return events.TerminalRoleHQ
		}
	}
	// Distinguish an attempted check from a legacy event. The consumer must
	// not derive HQ from resume metadata that this hook writes afterward.
	return events.TerminalRoleUnverified
}

// Codex's shared app-server may emit a Stop without enough evidence to bind it
// to a pane. Sending that Stop as "Codex / Codex" both loses the HQ distinction
// and offers a jump that has no target. Keep the lifecycle event for later
// attribution, but do not turn it into a desktop completion banner.
func doneNotificationSuppression(agentKey, pane string, isHQ bool) string {
	if isHQ {
		return "hq_routine"
	}
	if agentKey == "codex" && pane == "" {
		return "unattributed_codex"
	}
	return ""
}

// A persistent numbered approval menu is the observable user-facing boundary.
// Auto-review screens and completed approval menus do not satisfy WaitingOptions.
// Poll briefly because Codex paints the menu after firing PermissionRequest.
func confirmCodexHumanWait(pane string, capture func(string) string, sleep func(time.Duration)) bool {
	for i := 0; i < 8; i++ {
		if prompt.ActionableWaitingOptions(capture(pane)) != nil {
			sleep(750 * time.Millisecond)
			if prompt.ActionableWaitingOptions(capture(pane)) != nil {
				return true
			}
		}
		sleep(250 * time.Millisecond)
	}
	return false
}

// decisionState maps a hook decision to the derived radar state string for the
// event log (working | waiting | idle | ""), mirroring what the markers encode.
func decisionState(d decision, event string) string {
	switch {
	case event == "StopFailure":
		return "crash"
	case event == "Interrupt":
		return "idle"
	case d.setWaiting:
		return "waiting"
	case d.setActive:
		return "working"
	case event == "Stop" || d.setLastFinished:
		return "idle"
	default:
		return ""
	}
}

// debugf writes one debug entry to the log store when the hook's debug is on
// (GTMUX_DEBUG=hook, `debug` in config.json, or the old GTMUX_HOOK_DEBUG), so "why
// did/didn't it fire" stays diagnosable without rebuilding. It wrote hook.log until the
// store existed; `gtmux logs --component hook --level debug` reads it now. A line never
// carries a wake's or a prompt's text, only its size.
func debugf(format string, a ...any) {
	if !diag.DebugOn("hook") {
		return
	}
	diag.For("hook").Debug("hook.trace", fmt.Sprintf(format, a...))
}

// textOfPrompt reads a UserPromptSubmit prompt whichever way the agent writes it.
//
// Claude sends a plain string; Kimi 0.41.0 sends an ARRAY of content parts
// (`[{"type":"text","text":"…"}]`), which is the same shape its transcript uses. Both
// are read here rather than in one agent's branch, because the field is consumed in
// four places and an empty one is silent in all of them.
//
// Non-text parts (images, audio) contribute nothing, which is correct: the goal line
// and the verify head are text.
func textOfPrompt(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var parts []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if json.Unmarshal(raw, &parts) != nil {
		return ""
	}
	var out []string
	for _, p := range parts {
		if p.Text != "" && (p.Type == "text" || p.Type == "") {
			out = append(out, p.Text)
		}
	}
	return strings.Join(out, "\n")
}
