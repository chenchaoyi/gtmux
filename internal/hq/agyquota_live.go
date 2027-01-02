package hq

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/chenchaoyi/gtmux/internal/agentcaller"
	"github.com/chenchaoyi/gtmux/internal/ansi"
	"github.com/chenchaoyi/gtmux/internal/dispatch"
	"github.com/chenchaoyi/gtmux/internal/dispatchbridge"
	"github.com/chenchaoyi/gtmux/internal/events"
	"github.com/chenchaoyi/gtmux/internal/hqpane"
	"github.com/chenchaoyi/gtmux/internal/hqworkspace"
	"github.com/chenchaoyi/gtmux/internal/limits"
	"github.com/chenchaoyi/gtmux/internal/prompt"
	"github.com/chenchaoyi/gtmux/internal/radar"
	"github.com/chenchaoyi/gtmux/internal/resume"
	"github.com/chenchaoyi/gtmux/internal/state"
	"github.com/chenchaoyi/gtmux/internal/tmux"
)

type quotaPlan struct {
	Pane, SID, Session, Loc, Generation, Cwd, Scope, Model, Frame, Tail string
	Failure, FailedAt, Step, Boundary, Planned                          int64
}

func (p quotaPlan) token() string {
	return strconv.FormatInt(p.Planned, 10) + "." + quotaHash(p)
}

func quotaFrame(pane string) string {
	frame, err := tmux.Run("capture-pane", "-p", "-e", "-t", pane)
	if err != nil {
		return ""
	}
	return frame
}

func (p quotaPlan) sameTarget() bool {
	r, ok := resume.LoadLive(p.Loc)
	return ok && r.Agent == "agy" && r.SessionID == p.SID && r.HomeID == "" &&
		tmux.Display(p.Pane, "#{pane_id}\t#{session_name}:#{window_index}.#{pane_index}\t#{pid}:#{session_created}:#{pane_pid}\t#{pane_current_path}\t#{pane_current_command}\t#{pane_in_mode}\t#{synchronize-panes}") == strings.Join([]string{p.Pane, p.Loc, p.Generation, p.Cwd, "agy", "0", "0"}, "\t")
}

func (p quotaPlan) context() string {
	now := time.Now()
	if p.Planned > now.Unix() || now.Unix()-p.Planned > DefaultYieldMaxAgeSec {
		return "plan-stale"
	}
	if !p.sameTarget() || state.Exists(state.ActivePath(p.Pane)) || state.Exists(state.WaitingPath(p.Pane)) || state.Exists(state.BackgroundPath(p.Pane)) {
		return "target-changed-or-busy"
	}
	db, err := hqworkspace.New(state.HQHome()).ExistingOnly().Read()
	if err != nil || quotaScope(db, p.SID, p.FailedAt) != p.Scope {
		return "scope-changed"
	}
	if quotaRecovered(limits.CachedAgy(now), p.FailedAt, now.Unix()) == 0 {
		return "limits-not-recovered"
	}
	steps, err := quotaTail(p.SID)
	if err != nil || quotaHash(steps) != p.Tail {
		return "transcript-changed"
	}
	rows, gap := events.ReadSince(p.Failure)
	high, err := events.VerifiedSequence()
	if err != nil || gap || int64(len(rows)) != high-p.Failure || LatestUserInstructionSeqForTarget(rows, p.Pane, p.Session) > 0 {
		return "user-or-history-changed"
	}
	for _, r := range rows {
		if (r.Pane == p.Pane || r.AgentSession == p.SID) && (!events.IsControl(r) || r.Event == events.AuditEventSend) {
			return "new-activity"
		}
	}
	if raw, err := yieldListClientsFn(); err != nil {
		return "focus-unknown"
	} else if focused, idle := parseFocusedClientIdle(raw, p.Pane, p.Session, now.Unix()); focused && idle < DefaultActiveFocusWindowSec {
		return "active-user-focus"
	}
	if !p.sameTarget() || time.Now().Unix()-p.Planned > DefaultYieldMaxAgeSec {
		return "target-or-plan-changed"
	}
	return ""
}

func (p quotaPlan) sheetGuard() string {
	if why := p.context(); why != "" {
		return why
	}
	if quotaDuplicate(p.Pane, time.Now().Unix()) {
		return "duplicate"
	}
	frame := quotaFrame(p.Pane)
	if quotaSheet(frame) != p.Model || quotaHash(frame) != p.Frame {
		return "sheet-changed"
	}
	return ""
}

func inspectQuota(pane, sid string, seq, planned int64) (quotaPlan, string) {
	p := quotaPlan{Pane: pane, SID: sid, Failure: seq, Planned: planned}
	if !state.IsPaneID(pane) || sid == "" || seq <= 0 || !agentcaller.IsHQ() || pane == hqpane.Find() {
		return p, "hq-worker-only"
	}
	rows, _, err := events.VerifiedSince(seq - 1)
	failure, ok := quotaFailure(rows, pane, sid, seq)
	if err != nil || !ok {
		return p, "missing-or-superseded-failure"
	}
	p.FailedAt = failure.Ts
	if !quotaUnclaimed(quotaPath(sid, seq, "claimed")) {
		return p, "already-claimed"
	}
	db, err := hqworkspace.New(state.HQHome()).ExistingOnly().Read()
	p.Scope = quotaScope(db, sid, p.FailedAt)
	if err != nil || p.Scope == "" {
		return p, "outside-open-execution"
	}
	live := radar.GatherPaneAgents(pane)
	if len(live) != 1 || live[0].PaneID != pane || !quotaIdle(live[0]) {
		return p, "not-idle-quota-worker"
	}
	p.Loc = live[0].Loc
	p.Session, _, _ = strings.Cut(p.Loc, ":")
	p.Generation = tmux.PaneGeneration(pane)
	p.Cwd = tmux.Display(pane, "#{pane_current_path}")
	if p.Session == "" || failure.Session != p.Session || p.Generation == "" || p.Cwd == "" || !p.sameTarget() {
		return p, "identity-or-mode"
	}
	steps, err := quotaTail(sid)
	if err != nil {
		return p, "unreadable-transcript"
	}
	last := steps[len(steps)-1]
	at, err := time.Parse(time.RFC3339Nano, last.At)
	if err != nil || at.Unix() > failure.Ts || last.Type == "USER_INPUT" {
		return p, "unsettled-transcript"
	}
	p.Step, p.Tail = *last.Index, quotaHash(steps)
	p.Boundary, ok = quotaBoundary(steps)
	if !ok || !quotaUnclaimed(quotaPath(sid, p.Boundary, "boundary")) {
		return p, "unproven-or-repeated-turn"
	}
	frame := quotaFrame(pane)
	p.Model, p.Frame = quotaSheet(frame), quotaHash(frame)
	if p.Model == "" {
		return p, "unrecognized-sheet"
	}
	return p, p.sheetGuard()
}

type quotaAction struct {
	guard   func() string
	claim   func() error
	escape  func() error
	empty   func() bool
	deliver func() dispatch.Result
	started func() bool
}

func (a quotaAction) run() string {
	if why := a.guard(); why != "" {
		return why
	}
	if a.claim() != nil {
		return "claim-failed"
	}
	if why := a.guard(); why != "" {
		return why
	}
	if a.escape() != nil {
		return "escape-uncertain"
	}
	if !a.empty() {
		return "composer-not-clear"
	}
	if r := a.deliver(); !r.Delivered || r.State != dispatch.StateLanded {
		return fmt.Sprintf("delivery-%s attempts=%d submission=%s", r.State, r.Attempts, r.Submission)
	}
	if !a.started() {
		return "work-unconfirmed"
	}
	return "started"
}

func (p quotaPlan) deliver(receipt *quotaReceipt) dispatch.Result {
	io := dispatchbridge.DispatchIO(p.Pane, "agy")
	opts := dispatchbridge.DeliverOpts(p.Pane, "agy", false, dispatch.LoadTuning())
	frame := func() string { return quotaFrame(p.Pane) }
	io = receipt.track(io, func(pasted bool) bool { return p.context() == "" && quotaComposer(frame(), p.Model, pasted) }, quotaReceipt.save)
	r := guardedQuotaDelivery(io, opts, p.Model, p.context, frame)
	if !r.Submitted() {
		events.AuditSendFailure(p.Pane, string(r.State), quotaContinue, time.Now().Unix(), string(r.FailureCode), string(r.Submission))
	} else {
		events.AuditSend(p.Pane, string(r.State), quotaContinue, time.Now().Unix())
	}
	return r
}

func guardedQuotaDelivery(io dispatch.IO, opts dispatch.Opts, model string, context func() string, frame func() string) dispatch.Result {
	opts.PasteRetries = 0
	io.ExitMode, io.ClearDraft = nil, nil
	opts.DeliverTimeout = min(opts.DeliverTimeout, dispatch.DefaultTuning().DeliverTimeout)
	pasted, submitted := false, false
	paste, enter := io.Paste, io.Enter
	io.Hold = func() string {
		if submitted {
			return "single-submit"
		}
		if why := context(); why != "" {
			return why
		}
		if !quotaComposer(frame(), model, pasted) {
			return "composer-changed"
		}
		return ""
	}
	io.Paste = func(text string) error {
		if pasted || text != quotaContinue || io.Hold() != "" {
			return errors.New("quota paste held")
		}
		pasted = true
		return paste(text)
	}
	io.Enter = func() error {
		if !pasted || io.Hold() != "" {
			return errors.New("quota submit held")
		}
		submitted = true
		return enter()
	}
	if io.SubmitNative != nil {
		return dispatch.Result{State: dispatch.StateRefusedWaiting}
	}
	return dispatch.Deliver(io, opts, quotaContinue)
}

// agy hides the shortcut hint when the draft becomes nonempty. Match only
// the active footer and the complete single-line box, never historical links.
func quotaComposer(frame, model string, pasted bool) bool {
	plain := ansi.Strip(frame)
	lines := strings.Split(strings.TrimRight(plain, " \t\r\n"), "\n")
	if len(lines) < 4 || quotaBusy.MatchString(plain) || prompt.WaitingOptions(plain) != nil || strings.Contains(plain, "esc close") {
		return false
	}
	box := lines[len(lines)-4:]
	if !quotaRule.MatchString(strings.TrimSpace(box[0])) || strings.TrimSpace(box[0]) != strings.TrimSpace(box[2]) {
		return false
	}
	footer := strings.Join(strings.Fields(box[3]), " ")
	if !pasted && (!strings.HasPrefix(footer, "? for shortcuts ") || len([]rune(box[0])) < len(quotaContinue)+3) {
		return false
	}
	match := quotaModel.FindStringSubmatch(strings.TrimPrefix(footer, "? for shortcuts "))
	if match == nil || match[1] != model {
		return false
	}
	d, ok := dispatch.DraftOfColored(frame)
	if !ok {
		return false
	}
	if pasted {
		return d == quotaContinue && strings.TrimLeft(box[1], " ") == "> "+quotaContinue
	}
	return d == "" && strings.HasPrefix(strings.TrimSpace(box[1]), ">")
}

// AgyQuotaRecovery returns a short-lived plan on check. Only the confirmed
// form can claim an attempt. The generic key and force paths are unreachable.
func AgyQuotaRecovery(pane, sid string, seq int64, token string) (string, bool) {
	planned := time.Now().Unix()
	if token != "" {
		ts, _, _ := strings.Cut(token, ".")
		planned, _ = strconv.ParseInt(ts, 10, 64)
	}
	p, why := inspectQuota(pane, sid, seq, planned)
	if why != "" {
		return why, false
	}
	if token == "" {
		return p.token(), true
	}
	if p.token() != token {
		return "plan-changed", false
	}
	root, branch, _, _ := dispatch.WorktreeContext(p.Cwd)
	if root == "" {
		root = p.Cwd
	} else if main := dispatch.MainRepo(root); main != "" {
		root = main
	}
	v, release := EnforceCommanderYield(YieldRequest{TargetPane: pane, TargetSession: p.Session, ObservedSeq: seq, PlannedAt: planned}, root, branch, "send", func(id, session string, seq int64) YieldSnapshot {
		return gatherYieldSnapshot(id, session, seq, func(s *YieldSnapshot) {
			s.ComposerClear = p.sheetGuard() == ""
		})
	})
	defer release()
	if v.Yield {
		return v.Reason, false
	}
	receipt := quotaReceipt{Plan: p}
	a := quotaAction{
		guard: p.sheetGuard,
		claim: func() error {
			if err := quotaClaim(quotaPath(sid, seq, "claimed")); err != nil {
				return err
			}
			return quotaClaim(quotaPath(sid, p.Boundary, "boundary"))
		},
		escape: func() error { return tmux.SendKey(pane, "Escape") },
		empty: func() bool {
			time.Sleep(300 * time.Millisecond)
			io := dispatchbridge.DispatchIO(pane, "agy")
			return dispatch.BoxEmpty(io) && quotaComposer(quotaFrame(pane), p.Model, false)
		},
		deliver: func() dispatch.Result { receipt.Submitted = time.Now().Unix(); return p.deliver(&receipt) },
		started: func() bool {
			steps, ok := quotaWorkEvidence(p)
			return ok && quotaStarted(steps, p.Step, receipt.Submitted)
		},
	}
	result := a.run()
	if receipt.Stage != "" {
		result = receipt.finish(result, quotaWorkEvidence, notifyQuotaPending)
	}
	events.Append(events.Record{Ts: time.Now().Unix(), Event: "gtmux:audit:agy-quota", Pane: pane, AgentSession: sid, Summary: fmt.Sprintf("failure=%d %s", seq, result)})
	return result, result == "started"
}
