package app

import (
	"context"
	"fmt"
	"maps"
	"os"
	"os/signal"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/chenchaoyi/gtmux/internal/agentenv"
	"github.com/chenchaoyi/gtmux/internal/diag"
	"github.com/chenchaoyi/gtmux/internal/i18n"
	"github.com/chenchaoyi/gtmux/internal/notify"
	"github.com/chenchaoyi/gtmux/internal/radar"
	"github.com/chenchaoyi/gtmux/internal/resume"
	"github.com/chenchaoyi/gtmux/internal/tmux"
	"github.com/chenchaoyi/gtmux/internal/usercfg"
)

// resumeMode is how `restore` relaunches captured agent conversations.
type resumeMode int

const (
	resumeAuto resumeMode = iota // send the resume command AND press Enter
	resumeType                   // type the command into the pane, leave it for you to run/delete
	resumeOff                    // don't touch the panes
)

// restoreResumeFlag is set from `restore --resume-agents=auto|type|off`; "" means
// fall back to the autoResumeAgentSessions config (default on → auto).
var restoreResumeFlag = ""

func normalizeResumeFlag(raw string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "auto":
		return "auto", true
	case "type", "manual":
		return "type", true
	case "off", "false", "none", "0":
		return "off", true
	}
	return "", false
}

// effectiveResumeMode resolves the flag, else the config, else the default (auto).
func effectiveResumeMode() resumeMode {
	switch restoreResumeFlag {
	case "auto":
		return resumeAuto
	case "type":
		return resumeType
	case "off":
		return resumeOff
	}
	if autoResumeEnabled() {
		return resumeAuto
	}
	return resumeType // toggle off → type-but-don't-run (you press Enter or delete)
}

// autoResumeEnabled reads ~/.config/gtmux/config.json's autoResumeAgentSessions,
// defaulting to true (on) when the file/key is absent or unreadable.
func autoResumeEnabled() bool {
	var c struct {
		AutoResumeAgentSessions *bool `json:"autoResumeAgentSessions"`
	}
	if usercfg.Load(&c) != nil || c.AutoResumeAgentSessions == nil {
		return true
	}
	return *c.AutoResumeAgentSessions
}

// resumeAgents relaunches captured agent conversations into freshly-restored
// panes (#4). tmux-resurrect restores layout/dirs but NOT running programs, so a
// restored pane sits at a shell; for each such pane that WAS RUNNING AN AGENT when
// the layout was saved, we rebuild its `<agent> --resume <id>` command (with a cd
// into the original dir) and either run it (auto) or pre-fill it (type). Panes
// already running a program are skipped so re-running restore never clobbers a live
// agent.
//
// Two questions, two sources — keeping them apart is the whole design:
//
//   - "was an agent ALIVE in this pane?" — the tmux-resurrect save (restoresave.go).
//     It is a snapshot of the fleet minutes before the machine went down, and the
//     only witness to what was running. A pane the save shows at a bare shell is
//     never touched, no matter what its resume record remembers.
//   - "WHICH conversation?" — the resume record at the pane's locator, which the
//     hooks keep current (it follows /clear and compaction; the save's command line
//     only knows the id the process was launched with). When a pane with agent
//     evidence has no record, the save's own `--resume <id>` is the fallback, and
//     only then does the cwd+position guess run.
//
// A conversation is used at most once (dedup by session id).
func resumeAgents() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	resumeAgentsContext(ctx)
}

func resumeAgentsContext(parent context.Context) {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	mode := effectiveResumeMode()
	if mode == resumeOff {
		restoreLogf("restore.resume", "resumeAgents: mode=off — not touching panes")
		return
	}

	// The liveness gate. With no parseable save there is no evidence to gate on, so
	// behave exactly as before rather than refusing every resume — a missing save
	// must degrade to the old behavior, not to silence.
	layout := loadResumeLayout(resurrectLastSave())
	if layout.ReadError != nil {
		i18n.Sae("Could not read the saved layout.", "无法读取布局存档。")
		return
	}
	used := map[string]bool{} // issued in this batch, including uncertain writes
	panes, occupied, initiallyUnavailable, ok := restoreFleet(layout, used)
	if !ok {
		restoreLogf("restore.resume", "cannot establish live pane inventory")
		return
	}
	selections := map[string]*nativeRestoreSelection{}
	for _, p := range panes {
		incumbent, err := nativeRestoreReadIncumbent(p.loc)
		selections[p.loc] = &nativeRestoreSelection{Path: layout.SavePath, Digest: layout.Digest, ReadError: layout.ReadError, Incumbent: incumbent, IncumbentError: err}
	}
	gated := len(layout.Panes) > 0
	restoreLogf("restore.resume", "resumeAgents: mode=%d shellPanes=%d savedPanes=%d liveness-gate=%v",
		mode, len(panes), len(layout.Panes), gated)
	if gated {
		eligible := panes[:0:0]
		for _, p := range panes {
			sp, ok := layout.ByLoc[p.loc]
			ev := evidenceMissing
			if ok {
				ev = sp.resumeEvidence()
			}
			if !ev.allowsResume() {
				restoreLogf("restore.resume", "resume[not-live] pane=%s loc=%s cwd=%s — save says %s (cmd=%q full=%q shifted=%v); not resuming",
					p.id, p.loc, p.cwd, ev, sp.Cmd, sp.Full, sp.Shifted)
				continue
			}
			if ev == evidenceUnclear {
				restoreLogf("restore.resume", "resume[unclear] pane=%s loc=%s — save can't name what ran (cmd=%q shifted=%v); allowing the resume",
					p.id, p.loc, sp.Cmd, sp.Shifted)
			}
			eligible = append(eligible, p)
		}
		panes = eligible
	}

	// Exact-owner pass still precedes guesses; tmux enumeration cannot change order.
	sort.SliceStable(panes, func(i, j int) bool {
		return restoreSerialLess(panes[i].loc, panes[i].id, panes[j].loc, panes[j].id)
	})

	nativeCapabilities := map[nativeRestoreBinary]nativeRestoreCapability{}
	n := 0
	var attempts []resumeAttempt
	issue := func(paneID string, rec resume.Record) (resumeAttempt, bool) {
		if ctx.Err() != nil || remoteRestoreError != nil {
			return resumeAttempt{}, false
		}
		reportRemoteRestore("agents", attempts)
		if ctx.Err() != nil || remoteRestoreError != nil {
			return resumeAttempt{}, false
		}
		loc := ""
		for _, p := range panes {
			if p.id == paneID {
				loc = p.loc
				break
			}
		}
		if initiallyUnavailable[rec.SessionID] || used[rec.SessionID] {
			return resumeAttempt{}, false
		}
		// Resume from where the conversation is actually FILED, not the cwd we last saw
		// the pane in — an agent that `cd`s mid-session moves the latter, and resuming
		// from the moved-to dir fails with "No conversation found with session ID".
		// A conversation that's gone entirely is skipped rather than left as an error
		// on the user's screen.
		rec, alive := resume.Resolve(rec)
		if !alive {
			status := "missing"
			if rec.Agent == "codex" {
				status = resume.Recovery(rec).State
			}
			attempt := resumeAttempt{Pane: paneID, Loc: loc, Record: rec, State: status}
			restoreLogf("restore.resume", "resume[skip] pane=%s session=%s — conversation not on disk (deleted/expired)", paneID, rec.SessionID)
			return attempt, false
		}
		expected, allowed := remoteRestoreTargets[loc]
		if (remoteRestoreSessions != nil && (!allowed || rec.Agent != expected.Agent || rec.SessionID != expected.SessionID || (expected.HomeID != "" && rec.HomeID != expected.HomeID))) || !remotePaneStillEligible(paneID, loc) {
			reason := "remote-pane-ineligible"
			if remoteRestoreSessions != nil && (!allowed || rec.Agent != expected.Agent || rec.SessionID != expected.SessionID || (expected.HomeID != "" && rec.HomeID != expected.HomeID)) {
				reason = "remote-target-mismatch"
			}
			restoreLogf("restore.resume", "resume[target-changed] pane=%s loc=%s agent=%s reason=%s", paneID, loc, rec.Agent, reason)
			return resumeAttempt{Pane: paneID, Loc: loc, Record: rec, State: "target-changed"}, false
		}
		return routeRestoreCommand(ctx, paneID, loc, rec, nativeCapabilities, mode, used, selections[loc])
	}

	serial := newRestoreSerialGate(ctx, mode, len(panes))
	streamed := map[string]bool{}
	headerPrinted := false
	serial.stop = func() bool {
		reportRemoteRestore("agents", attempts)
		if remoteRestoreError != nil {
			cancel()
		}
		return ctx.Err() != nil
	}
	serial.publish = func(a resumeAttempt) {
		if a.Pane == "" {
			return
		}
		if len(attempts) > 0 && attempts[len(attempts)-1].Pane == a.Pane {
			attempts[len(attempts)-1] = a
		} else {
			attempts = append(attempts, a)
		}
		restoreLogf("restore.resume", "resume[serial] pane=%s loc=%s state=%s issue=%s", a.Pane, a.Loc, a.State, a.IssueState)
		if a.State == "confirmed" {
			diag.For("restore").Act("act.resume.confirmed", diag.Caller(), a.Pane, diag.OK,
				"confirmed the target conversation after its resume command", "conversation", a.Record.SessionID)
		}
		if remoteRestoreProgress == nil && a.State != "pending" {
			if !headerPrinted {
				fmt.Print(renderResumeStreamHeader(termWidth()))
				headerPrinted = true
			}
			fmt.Print(renderResumeProgress(a, termWidth()))
			streamed[a.Pane] = true
		}
		reportRemoteRestore("agents", attempts)
	}
	run := func(paneID string, rec resume.Record) bool {
		_, sent := serial.run(func() (resumeAttempt, bool) { return issue(paneID, rec) })
		return sent
	}

	// Pass 1 — the pane's own evidence: its exact-locator record (hook-fresh), else
	// the conversation id the SAVE recorded this very pane resuming. Both are about
	// THIS pane; the guess in pass 2 is not, so it must not run first and claim a
	// conversation another pane can prove is its own.
	type exactMatch struct {
		pane   shellPane
		rec    resume.Record
		source string
	}
	var exact []exactMatch
	var pending []shellPane
	for _, p := range panes {
		if serial.stopped {
			break
		}
		rec, ok := resume.LoadLive(p.loc)
		if gated {
			rec, ok = layout.ByLoc[p.loc].restorableRecord()
		}
		src := "exact"
		if !ok {
			if agent, id := layout.ByLoc[p.loc].savedSessionID(); id != "" {
				rec, ok, src = resume.Record{Agent: agent, SessionID: id, Cwd: layout.ByLoc[p.loc].Dir}, true, "save-cmd"
			}
		}
		if !ok {
			pending = append(pending, p)
			continue
		}
		exact = append(exact, exactMatch{p, rec, src})
	}
	var history []resume.Located
	if len(pending) > 0 {
		history = resume.AllLocated()
	}
	for _, match := range exact {
		if serial.stopped {
			break
		}
		p, rec, src := match.pane, match.rec, match.source
		ran := run(p.id, rec)
		restoreLogf("restore.resume", "resume[%s] pane=%s loc=%s cwd=%s → session=%s ran=%v", src, p.id, p.loc, p.cwd, rec.SessionID, ran)
		if ran {
			n++
			actResumed(p.id, rec, src)
		}
	}
	// Pass 2 — fallback for panes whose exact locator had no record and whose saved
	// command line carried no id: recover a conversation ONLY when a saved record
	// shares this pane's cwd AND its original window.pane layout position (see
	// pickCwdFallback). This pass is a GUESS — the record it finds belonged to some
	// other locator — so on top of the liveness gate it also refuses records nobody
	// has touched in weeks.
	if len(pending) > 0 && !serial.stopped {
		for _, p := range pending {
			if serial.stopped {
				break
			}
			// Prefer the directory the SAVE recorded for this pane: it is the
			// pre-reboot truth, while the live cwd is "/" whenever resurrect failed
			// to restore the pane's directory (which the shifted-line bug causes).
			cwd := p.cwd
			if d := layout.ByLoc[p.loc].Dir; d != "" {
				cwd = d
			}
			maps.Copy(initiallyUnavailable, used)
			chosen, cands := pickCwdFallback(p.loc, cwd, history, initiallyUnavailable, layout.Ref, occupied)
			if chosen == nil {
				restoreLogf("restore.resume", "resume[no-match] pane=%s loc=%s cwd=%s eligible-candidates=%d (ownership protected; ambiguous candidates refused)", p.id, p.loc, cwd, cands)
				i18n.Sae(fmt.Sprintf("Skipped %s: no unique, unclaimed conversation could be identified.", p.loc),
					fmt.Sprintf("未恢复 %s 的 agent：无法确定唯一且未被其他窗格占用的会话。", p.loc))
				continue
			}
			selections[p.loc].Fallback = &restoreFallback{source: *chosen, target: p.loc, cwd: cwd, layout: layout, previouslyIssued: maps.Clone(used)}
			ran := run(p.id, chosen.Record)
			restoreLogf("restore.resume", "resume[cwd-fallback] pane=%s loc=%s cwd=%s → session=%s ran=%v",
				p.id, p.loc, cwd, chosen.SessionID, ran)
			if ran {
				n++
				actResumed(p.id, chosen.Record, "cwd-fallback")
			}
		}
	}

	hasWaiting := false
	for _, a := range attempts {
		if a.IssueState == "pending" && (a.State == "launching" || a.State == "startup-timeout") {
			hasWaiting = true
			break
		}
	}
	if hasWaiting && remoteRestoreProgress == nil {
		i18n.Say("  Waiting for agent startup confirmation…", "  正在确认启动状态…")
	}
	settled := serial.settle(attempts, func(a resumeAttempt) {
		restoreLogf("restore.resume", "resume[settle] pane=%s loc=%s state=%s", a.Pane, a.Loc, a.State)
		if a.State == "confirmed" {
			diag.For("restore").Act("act.resume.confirmed", diag.Caller(), a.Pane, diag.OK,
				"confirmed the target conversation after its resume command", "conversation", a.Record.SessionID)
		}
		reportRemoteRestore("agents", attempts)
	})

	reportRemoteRestore("agents", attempts)
	if n > 0 || len(attempts) > 0 {
		deferAutosaveForRestore(time.Now())
	}
	restoreLogf("restore.resume", "resumeAgents: done resumed=%d", n)
	reportResume(mode, n, len(attempts) > 0)
	reportRemoteRestore("agents", attempts)
	allStreamed := remoteRestoreProgress == nil && len(attempts) > 0
	for _, a := range attempts {
		if !streamed[a.Pane] {
			allStreamed = false
			break
		}
	}
	if allStreamed {
		fmt.Print(renderResumeSummary(attempts, settled, termWidth()))
	} else {
		fmt.Print(renderResumeAttempts(attempts, termWidth()))
	}
}

type shellPane struct{ id, loc, cwd string }

// The same inventory determines initial eligibility and final fallback ownership.
func restoreFleet(layout savedLayout, issued map[string]bool) (shells []shellPane, occupied, unavailable map[string]bool, ok bool) {
	raw, err := tmux.Run("list-panes", "-a", "-F", "#{pane_id}\t#{pane_current_command}\t#{session_name}:#{window_index}.#{pane_index}\t#{pane_current_path}")
	if err != nil || raw == "" {
		return nil, nil, nil, false
	}
	occupied = make(map[string]bool, len(layout.ByLoc))
	for loc := range layout.ByLoc {
		occupied[loc] = true
	}
	unavailable = maps.Clone(issued)
	for _, line := range strings.Split(raw, "\n") {
		f := strings.SplitN(line, "\t", 4)
		if len(f) != 4 || f[0] == "" || f[2] == "" {
			return nil, nil, nil, false
		}
		occupied[f[2]] = true
		if !isShellCommand(f[1]) {
			if rec, ok := resume.LoadLive(f[2]); ok && rec.SessionID != "" {
				unavailable[rec.SessionID] = true
			}
		} else if remoteRestoreSessions == nil || remoteRestoreSessions[locSession(f[2])] {
			shells = append(shells, shellPane{f[0], f[2], f[3]})
		}
	}
	return shells, occupied, unavailable, true
}

type restoreFallback struct {
	source           resume.Located
	target, cwd      string
	layout           savedLayout
	previouslyIssued map[string]bool // excludes this item's own native reservation
}

func (f *restoreFallback) stillUnique() bool {
	history := resume.AllLocated()
	_, occupied, unavailable, ok := restoreFleet(f.layout, f.previouslyIssued)
	if !ok {
		return false
	}
	current, _ := pickCwdFallback(f.target, f.cwd, history, unavailable, f.layout.Ref, occupied)
	if current == nil || *current != f.source {
		return false
	}
	owner, err := nativeRestoreReadIncumbent(f.source.Loc)
	return err == nil && owner.Exists && owner.Record == f.source.Record
}

// fallbackMaxAge bounds how old a record may be to be recovered by the CWD FALLBACK
// (never by an exact-locator match, which is evidence rather than a guess). Measured
// against the save's own timestamp, so it asks "had anyone touched this conversation
// in the fortnight before the machine went down?" — a guess drawn from an older
// record is far likelier to be a ghost locator than the conversation that was live.
const fallbackMaxAge = 14 * 24 * time.Hour

// pickCwdFallback chooses the record to recover into a restored pane whose exact
// locator had no saved record. A candidate must share the pane's cwd AND the same
// window.pane layout position (session may have been renamed, but tmux-resurrect
// preserves window/pane indices) — position agreement is the evidence that THIS
// pane hosted THAT conversation. A pane that only shares a directory (a plain shell
// that never ran an agent) matches no record at its position and gets nil, which is
// what stops historical conversations being injected into every project-dir pane
// after a restore. An existing original locator disproves the rename assumption.
// Only one distinct unclaimed conversation may match; recency cannot settle ambiguity.
//
// ref is the save's timestamp; candidates older than fallbackMaxAge before it are
// skipped. A zero ref disables that check (no dated evidence to compare against).
func pickCwdFallback(loc, cwd string, all []resume.Located, used map[string]bool, ref time.Time, occupied map[string]bool) (rec *resume.Located, candidates int) {
	if cwd == "" {
		return nil, 0
	}
	wp := posSuffix(loc)
	seen := map[string]bool{}
	for i := range all {
		r := &all[i]
		if r.SessionID == "" || r.Cwd != cwd || used[r.SessionID] || occupied[r.Loc] || posSuffix(r.Loc) != wp || seen[r.SessionID] {
			continue
		}
		if tooStaleToGuess(r.Record, ref) {
			continue
		}
		seen[r.SessionID] = true
		candidates++
		if rec == nil {
			rec = r
		}
	}
	if candidates != 1 {
		return nil, candidates
	}
	return rec, candidates
}

// tooStaleToGuess reports whether a record is too old to be worth guessing from.
func tooStaleToGuess(r resume.Record, ref time.Time) bool {
	if ref.IsZero() || r.UpdatedAt == 0 {
		return false // nothing to compare — don't invent a reason to drop it
	}
	return ref.Sub(time.Unix(r.UpdatedAt, 0)) > fallbackMaxAge
}

// posSuffix returns the window.pane part of a locator ("session:window.pane" →
// "window.pane"). It splits on the LAST colon so a session name containing a colon
// doesn't corrupt the position. A locator with no colon returns unchanged.
func posSuffix(loc string) string {
	if i := strings.LastIndex(loc, ":"); i >= 0 {
		return loc[i+1:]
	}
	return loc
}

// reportResume posts a menu-bar notification and prints a fallback notice when
// no structured attempt report follows.
func reportResume(mode resumeMode, n int, hasSummary bool) {
	if n == 0 {
		if !hasSummary {
			fmt.Println()
			i18n.Say("Agents: no new conversations resumed (no match, or panes already running).",
				"Agent：未接回新对话（无匹配记录，或窗格已在运行）。")
		}
		return
	}
	if mode == resumeAuto {
		if !hasSummary {
			fmt.Println()
			i18n.Say(fmt.Sprintf("Agents: started %d resume command(s).", n),
				fmt.Sprintf("Agent：已启动 %d 条接回命令。", n))
		}
		notify.Send(notify.Options{
			Kind:    "done",
			Title:   "gtmux",
			Message: fmt.Sprintf("已发送 %d 条恢复命令", n),
		})
	} else {
		if !hasSummary {
			fmt.Println()
			i18n.Say(fmt.Sprintf("↻ pre-filled %d agent resume command(s); press Enter in each pane to run.", n),
				fmt.Sprintf("↻ 已在 %d 个窗格预填 agent 接回命令，按 Enter 执行。", n))
		}
		notify.Send(notify.Options{
			Kind:    "done",
			Title:   "gtmux",
			Message: fmt.Sprintf("↻ 已在 %d 个窗格预填接回命令", n),
		})
	}
}

// isShellCommand is the radar's answer, so restore and the radar agree on what a shell is.
var isShellCommand = radar.IsShellCommand

// actResumed records that restore typed a resume command into a pane: the act, where the
// trace above it is the reasoning.
func actResumed(pane string, rec resume.Record, match string) {
	diag.For("restore").Act("act.resume.command", diag.Caller(), pane, diag.OK,
		"sent a conversation resume command; startup not yet confirmed", "agent", rec.Agent, "conversation", rec.SessionID, "match", match)
}

func issueCompatibleRestore(ctx context.Context, paneID, loc string, rec resume.Record, mode resumeMode, used map[string]bool, selection *nativeRestoreSelection) (resumeAttempt, bool) {
	if rec.Agent == "codex" && mode == resumeAuto {
		occupied, err := resume.NativeRestoreOccupied(rec)
		if occupied || err != nil {
			state := "already-attempted"
			if err != nil {
				state = "reservation-unavailable"
			}
			return resumeAttempt{Pane: paneID, Loc: loc, Record: rec, State: state}, false
		}
	}
	cmd, ok := resume.CommandWithBridge(rec, selfPath())
	if !ok {
		return resumeAttempt{}, false
	}
	before, _ := resume.Load(loc)
	attempt := resumeAttempt{Pane: paneID, Loc: loc, Record: rec, Before: before, IssuedAt: time.Now().Unix(), State: "send-failed"}
	if ctx.Err() != nil {
		attempt.State = "cancelled"
		return attempt, false
	}
	cmd = agentenv.Wrap(cmd)
	sourceOK := selection.sourceUnchanged()
	shellOK := sourceOK && restorePaneIsShell(paneID, loc)
	if ctx.Err() != nil {
		attempt.State = "cancelled"
		return attempt, false
	}
	if !shellOK {
		reason := "pane-not-shell"
		if !sourceOK {
			reason = "fallback-source-changed"
		}
		restoreLogf("restore.resume", "resume[target-changed] pane=%s loc=%s agent=%s reason=%s", paneID, loc, rec.Agent, reason)
		attempt.State = "target-changed"
		return attempt, false
	}
	// A lost tmux response can leave a draft or an executed command. Claim the
	// identity before the first write so the next pane cannot submit it again.
	used[rec.SessionID] = true
	if tmux.SendText(paneID, cmd, mode == resumeAuto) == nil {
		attempt.State = "pending"
		if mode == resumeType {
			attempt.State = "prefilled"
		}
		return attempt, true
	}
	attempt.State = "unknown"
	return attempt, false
}

func routeRestoreCommand(ctx context.Context, pane, loc string, rec resume.Record, cache map[nativeRestoreBinary]nativeRestoreCapability, mode resumeMode, used map[string]bool, selection *nativeRestoreSelection) (resumeAttempt, bool) {
	if attempt, handled, sent := tryNativeRestoreContext(ctx, pane, loc, rec, cache, mode, used, selection); handled {
		return attempt, sent
	}
	return issueCompatibleRestore(ctx, pane, loc, rec, mode, used, selection)
}
