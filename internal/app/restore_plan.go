package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"

	"github.com/chenchaoyi/gtmux/internal/i18n"
	"github.com/chenchaoyi/gtmux/internal/radar"
	"github.com/chenchaoyi/gtmux/internal/resume"
	"github.com/chenchaoyi/gtmux/internal/tmux"
	"github.com/chenchaoyi/gtmux/internal/transcript"
)

// restorePlan is what `gtmux restore` is about to bring back — the sessions in the
// last tmux-resurrect save, each annotated with the agent conversations that will be
// resumed into it. It's the SAME data behind two surfaces: the CLI prints it as a
// progress + review checklist. The menu bar uses the pending projection to
// expand its one-line "restore" affordance into the actual session list. Building it
// is READ-ONLY (no tmux, no side effects), so it's safe to compute before a restore
// or to poll from the app.
type restorePlan struct {
	Unreadable bool                 `json:"unreadable,omitempty"`
	SavePath   string               `json:"savePath"`
	Sessions   []restorePlanSession `json:"sessions"`
}

type restorePlanSession struct {
	Name    string             `json:"name"`
	Windows int                `json:"windows"`
	Panes   int                `json:"panes"`
	Agents  []restorePlanAgent `json:"agents,omitempty"`
	State   string             `json:"state,omitempty"` // pending preview only: missing or detached
}

type restorePlanAgent struct {
	RecoveryState string `json:"recoveryState,omitempty"`
	CheckpointID  string `json:"checkpointSessionId,omitempty"`
	Agent         string `json:"agent"`
	Loc           string `json:"loc"`
	Cwd           string `json:"cwd,omitempty"`
	SessionID     string `json:"sessionId"`
	Goal          string `json:"goal,omitempty"`
	Alive         bool   `json:"alive"` // the conversation is still on disk (resumable)
}

// buildRestorePlan reads the resurrect last save + resume records into a plan. Empty
// (SavePath "") when there's nothing saved to restore.
func buildRestorePlan() restorePlan { return buildRestorePlanFrom(resurrectLastSave()) }

// buildRestorePlanFrom is buildRestorePlan over an explicit save path (the seam for
// tests); the resume records + transcripts still come from the ambient state dir.
//
// It walks the SAVE, not the resume store, and applies the same liveness gate and
// the same conversation-picking order as resumeAgents — the plan is a promise about
// what restore will do, so the two must not be able to disagree. (They used to: the
// plan listed a conversation for any pane position that had ever hosted one, which
// is exactly the phantom the resume path was injecting.)
func buildRestorePlanFrom(save string) restorePlan {
	if save == "" {
		return restorePlan{}
	}
	return buildRestorePlanFromLayout(loadSavedLayout(save))
}

func buildRestorePlanFromLayout(layout savedLayout) restorePlan {
	plan := restorePlan{SavePath: layout.SavePath, Unreadable: layout.ReadError != nil}
	if plan.Unreadable {
		return plan
	}

	// Session rows in first-appearance order, counting distinct windows and distinct
	// window.pane positions (a set, so a duplicated save line can't inflate a count).
	at := map[string]int{}
	windows := map[string]map[string]bool{}
	positions := map[string]map[string]bool{}
	for _, sp := range layout.Panes {
		i, seen := at[sp.Session]
		if !seen {
			plan.Sessions = append(plan.Sessions, restorePlanSession{Name: sp.Session})
			i = len(plan.Sessions) - 1
			at[sp.Session] = i
			windows[sp.Session] = map[string]bool{}
			positions[sp.Session] = map[string]bool{}
		}
		windows[sp.Session][sp.Window] = true
		positions[sp.Session][sp.Window+"."+sp.Pane] = true
		plan.Sessions[i].Windows = len(windows[sp.Session])
		plan.Sessions[i].Panes = len(positions[sp.Session])
	}

	// Only panes the save shows running an agent get a conversation listed — a pane
	// that was a plain shell when the layout was saved is coming back as a plain
	// shell, whatever its (never-pruned) resume record remembers.
	records := resume.AllLocated()
	used := map[string]bool{}
	occupied := map[string]bool{}
	for loc := range layout.ByLoc {
		occupied[loc] = true
	}
	add := func(sp savedPane, rec resume.Record) {
		if rec.SessionID == "" || used[rec.SessionID] {
			return
		}
		used[rec.SessionID] = true
		alive := false
		recovery, checkpoint := "", ""
		if rec.Agent == "codex" {
			recovery = resume.Recovery(rec).State
			alive = recovery == transcript.RecoveryReady
			if !alive && rec.RecoverySessionID != "" && rec.RecoverySessionID != rec.SessionID {
				prior := rec
				prior.SessionID = rec.RecoverySessionID
				if _, ready := resume.Resolve(prior); ready {
					checkpoint = rec.RecoverySessionID
				}
			}
		} else {
			_, alive = resume.Resolve(rec)
		}
		i := at[sp.Session]
		plan.Sessions[i].Agents = append(plan.Sessions[i].Agents, restorePlanAgent{
			RecoveryState: recovery, CheckpointID: checkpoint,
			Agent:     rec.Agent,
			Loc:       sp.Loc,
			Cwd:       rec.Cwd,
			SessionID: rec.SessionID,
			Goal:      planGoal(rec.Agent, rec.SessionID),
			Alive:     alive,
		})
	}

	var pending []savedPane
	for _, sp := range layout.Panes {
		if !sp.resumeEvidence().allowsResume() {
			continue
		}
		if rec, ok := sp.restorableRecord(); ok && rec.SessionID != "" {
			add(sp, rec)
			continue
		}
		if agent, id := sp.savedSessionID(); id != "" {
			add(sp, resume.Record{Agent: agent, SessionID: id, Cwd: sp.Dir})
			continue
		}
		pending = append(pending, sp)
	}
	for _, sp := range pending {
		if rec, _ := pickCwdFallback(sp.Loc, sp.Dir, records, used, layout.Ref, occupied); rec != nil {
			add(sp, rec.Record)
		}
	}
	return plan
}

// buildPendingRestorePlan is the menu bar's read-only availability projection.
// External histories never enter this set. A missing server is known empty; an
// unreadable server is unknown and must not make every saved session look missing.
func buildPendingRestorePlan() (restorePlan, error) {
	return pendingRestorePlan(resurrectLastSave(), tmux.Run)
}

func pendingRestorePlan(save string, query func(...string) (string, error)) (restorePlan, error) {
	return pendingRestoreLayout(loadSavedLayout(save), query)
}

func pendingRestoreLayout(layout savedLayout, query func(...string) (string, error)) (restorePlan, error) {
	if layout.ReadError != nil {
		return restorePlan{}, layout.ReadError
	}
	out, err := query("list-panes", "-a", "-F", "#{session_attached}\t#{window_id}\t#{pane_id}\t#{session_name}")
	if err != nil {
		var ee *exec.ExitError
		if !errors.As(err, &ee) || !tmux.NoServer(string(ee.Stderr)) {
			return restorePlan{}, fmt.Errorf("read restore availability: %w", err)
		}
		out = ""
	}
	live := map[string]bool{}
	detached := map[string]int{}
	windows := map[string]map[string]bool{}
	panes := map[string]map[string]bool{}
	plan := restorePlan{SavePath: layout.SavePath}
	for _, line := range strings.Split(out, "\n") {
		if line == "" {
			continue
		}
		fields := strings.SplitN(line, "\t", 4)
		if len(fields) != 4 || fields[1] == "" || fields[2] == "" || fields[3] == "" {
			return restorePlan{}, fmt.Errorf("invalid restore availability response")
		}
		attached, parseErr := strconv.Atoi(fields[0])
		if parseErr != nil || attached < 0 {
			return restorePlan{}, fmt.Errorf("invalid restore attachment count")
		}
		name := fields[3]
		live[name] = true
		if attached != 0 {
			continue
		}
		i, seen := detached[name]
		if !seen {
			i = len(plan.Sessions)
			detached[name] = i
			plan.Sessions = append(plan.Sessions, restorePlanSession{Name: name, State: "detached"})
			windows[name], panes[name] = map[string]bool{}, map[string]bool{}
		}
		windows[name][fields[1]], panes[name][fields[2]] = true, true
		plan.Sessions[i].Windows, plan.Sessions[i].Panes = len(windows[name]), len(panes[name])
	}
	layout = omitClosedRestorePanes(layout, restoreClosedForLayout(layout, query).Names)
	// Avoid resolving transcripts at all when every saved session is already live.
	for _, sp := range layout.Panes {
		if live[sp.Session] {
			continue
		}
		for _, session := range buildRestorePlanFromLayout(layout).Sessions {
			if !live[session.Name] {
				session.State = "missing"
				plan.Sessions = append(plan.Sessions, session)
			}
		}
		break
	}
	return plan, nil
}

// locSession returns the session-name part of a locator ("session:window.pane" →
// "session"). Split on the LAST colon so a session name that itself contains a colon
// survives (the window.pane tail never does).
func locSession(loc string) string {
	if i := strings.LastIndex(loc, ":"); i >= 0 {
		return loc[:i]
	}
	return loc
}

// planGoal is the conversation's goal (its last user prompt), best-effort — "" when
// the transcript can't be read. Cheap: one tail turn.
func planGoal(agent, sessionID string) string {
	turns, err := transcript.Load(agent, sessionID, 1)
	if err != nil || len(turns) == 0 {
		return ""
	}
	return radar.Snip(turns[len(turns)-1].Prompt, 80)
}

// agentCount is the TOTAL agent count across the plan (resumable ↻ + dead ×).
func (p restorePlan) agentCount() int {
	n := 0
	for _, s := range p.Sessions {
		n += len(s.Agents)
	}
	return n
}

// resumableCount is how many agents will ACTUALLY come back — the ↻ ones whose
// transcript is still on disk. It's the number the end-of-restore "resumed N" reports,
// so the header should show this (not agentCount) or the two read as an off-by-one.
func (p restorePlan) resumableCount() int {
	n := 0
	for _, s := range p.Sessions {
		for _, a := range s.Agents {
			if a.Alive {
				n++
			}
		}
	}
	return n
}

// deadCount is the rest: agents listed with a × because their conversation is gone from
// disk and can't be resumed. Shown separately so a "17 → 16" never reads as a failure.
func (p restorePlan) deadCount() int { return p.agentCount() - p.resumableCount() }

// printRestorePlanJSON writes the complete saved inventory as JSON. Always emits
// a well-formed object, `{"savePath":"","sessions":null}` when nothing is saved.
func printRestorePlanJSON() {
	b, _ := json.Marshal(buildRestorePlan())
	fmt.Println(string(b))
}

// printRestorePlan shares the inventory between restore and its read-only preview.
// Conversation excerpts belong only in the explicit preview, not boot progress.
func printRestorePlan(p restorePlan, details bool) {
	fmt.Print(renderRestorePlan(p, termWidth(), details))
}

func renderRestorePlan(p restorePlan, width int, details bool) string {
	if p.Unreadable {
		return i18n.Tr("Could not read the saved layout.\n", "无法读取布局存档。\n")
	}
	if len(p.Sessions) == 0 {
		return i18n.Tr("Nothing saved to restore.\n", "没有可恢复的存档。\n")
	}
	// Bound line length even on a very wide display; narrow terminals retain counts.
	width = maxInt(1, min(width, 100))
	var b strings.Builder
	line := func(s string) { b.WriteString(i18n.TruncDisp(s, width) + "\n") }
	b.WriteString(renderRestoreSection(i18n.Tr("Restore plan", "恢复计划"), width))
	line(i18n.Tr(fmt.Sprintf("%d sessions · %d agents resumable", len(p.Sessions), p.resumableCount()),
		fmt.Sprintf("%d 个会话 · %d 个 agent 可接回", len(p.Sessions), p.resumableCount())))
	if dead := p.deadCount(); dead > 0 {
		line(i18n.Tr(fmt.Sprintf("Skipped: %d missing transcripts (×)", dead),
			fmt.Sprintf("跳过：%d 个对话记录缺失（×）", dead)))
	}
	b.WriteByte('\n')
	nameW := min(32, width/3)
	winW, paneW := 4, 5
	row := func(name, windows, panes, agents string) {
		lead := "  " + i18n.PadRight(i18n.TruncDisp(restoreInline(name), nameW), nameW) + "  " +
			i18n.PadLeft(windows, winW) + "  " + i18n.PadLeft(panes, paneW) + "  "
		line(lead + i18n.TruncDisp(agents, width-i18n.DispWidth(lead)))
	}
	row(i18n.Tr("Session", "会话"), i18n.Tr("Win", "窗口"), i18n.Tr("Panes", "窗格"), i18n.Tr("Agents", "Agent"))
	if width >= 12 {
		b.WriteString("  " + strings.Repeat("─", width-2) + "\n")
	}
	for _, s := range p.Sessions {
		counts := map[string]int{}
		var kinds []string
		dead := 0
		for _, a := range s.Agents {
			if !a.Alive {
				dead++
				continue
			}
			kind := restoreInline(a.Agent)
			if counts[kind] == 0 {
				kinds = append(kinds, kind)
			}
			counts[kind]++
		}
		for i, kind := range kinds {
			if counts[kind] > 1 {
				kinds[i] = fmt.Sprintf("%s ×%d", kind, counts[kind])
			}
		}
		if dead > 0 {
			kinds = append(kinds, i18n.Tr(fmt.Sprintf("skip %d", dead), fmt.Sprintf("跳过 %d", dead)))
		}
		agents := strings.Join(kinds, ", ")
		if agents == "" {
			agents = "—"
		}
		row(s.Name, fmt.Sprint(s.Windows), fmt.Sprint(s.Panes), agents)
		if !details {
			continue
		}
		for _, a := range s.Agents {
			mark := "↻"
			if !a.Alive {
				mark = "×" // conversation gone from disk — won't resume
			}
			goal := a.Goal
			if goal == "" {
				goal = a.Cwd
			}
			line(fmt.Sprintf("    %s %s [%s]  %s", mark, restoreInline(a.Agent),
				restoreInline(posSuffix(a.Loc)), restoreInline(goal)))
			if !a.Alive && a.RecoveryState != "" {
				line("      " + resumeStateLabel(a.RecoveryState))
				if a.CheckpointID != "" {
					line(i18n.Tr("      Previous saved thread (not resumed): ", "      上一恢复点（未自动恢复）：") + a.CheckpointID)
				}
			}
		}
	}
	if !details {
		b.WriteByte('\n')
		line(i18n.Tr("Conversation preview: gtmux restore --plan", "对话预览：gtmux restore --plan"))
	}
	b.WriteByte('\n')
	return b.String()
}

// Keep untrusted names/excerpts on one terminal line; never interpret their escapes.
func restoreInline(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < 32 || r == 127 || r >= 0x80 && r <= 0x9f {
			return ' '
		}
		return r
	}, s)
	return strings.Join(strings.Fields(s), " ")
}
