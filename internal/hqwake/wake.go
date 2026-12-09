// Package hqwake is the deterministic WAKE side of HQ perception (hq-perception-v2):
// it builds the signal lines gtmux types into the HQ pane (the only knock), tracks
// the outcome tally behind the summary tick, and stamps/reads HQ's pull freshness.
//
// The split it implements: perception DATA stays pull-side (events/digest — silent,
// zero tokens), and AROUSAL is exactly one channel — a compact, visually-distinct
// wake line per decision-dense event plus a gated periodic tick. Everything here is
// plain code: no LLM, no tmux (delivery stays in hqnudge; callers wire the two).
package hqwake

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/chenchaoyi/gtmux/internal/state"
	"github.com/chenchaoyi/gtmux/internal/transcript"
)

// Wake classes — the ONLY event kinds allowed to type into the HQ pane
// (hq-wake-protocol). Everything else reaches HQ by pull.
const (
	ClassWaiting     = "waiting"
	ClassResolved    = "resolved"
	ClassAsks        = "asks"
	ClassDone        = "done"
	ClassCrash       = "crash"
	ClassGoalChanged = "goal-changed"
	ClassNewSession  = "new-session"
	ClassReapSuggest = "reap-suggest"
	ClassTick        = "tick"
	// ClassStuckWaiting is the lifecycle watchdog's escalation: a pane that has been
	// waiting on the user past the timeout. Declared late — it was emitted for months as
	// a hand-built `[gtmux] stuck·waiting …` line, which no playbook taught and PriorityOf
	// could not even recognize as a wake class (it queued as a default-priority outcome
	// rather than the escalation it is).
	ClassStuckWaiting = "stuck·waiting"
	// ClassStuckWorking alerts HQ once per continuous working episode when a non-HQ
	// worker pane remains continuously `working` past the stall threshold (proactive-hq).
	ClassStuckWorking = "stuck·working"
	ClassAgentRelay   = "agent-relay"
)

// Wake classes raised outside this package's own vocabulary (built by the serve
// tick and the feed/wake watchdogs), listed here so the priority table is complete.
const (
	ClassResourceWarn = "resource·warn"
	ClassLimitsWarn   = "limits·warn"
	ClassUsageWarn    = "usage·warn"
	ClassWakeDegraded = "wake-degraded"
	// ClassTunnel says remote access changed: the tunnel went down (the phone cannot reach
	// this Mac) or came back. HQ cannot fix a tunnel, but it relays to a commander who may
	// be away from the Mac, and a phone that cannot connect is exactly what they need told
	// before they find out by trying. Raised by the serve slow tick from the tunnel's own
	// status file, on a transition only.
	ClassTunnel = "tunnel"
	// ClassDistill / ClassSelfCheck are the periodic MAINTENANCE knocks raised by the
	// serve slow-tick's own sensors. They were originally spec'd as feed-only control
	// records — "a low-urgency maintenance signal, NOT a typed wake line" — which, for a
	// purely event-driven HQ with no clock of its own, meant delivered to nobody: over
	// 13 days of correctly-fired triggers, zero passes ran. They knock now, but at the
	// LOWEST priority, so the original intent (never interrupt decision traffic) is kept
	// by the queue order rather than by silence.
	ClassDistill   = "distill"
	ClassSelfCheck = "self-check"
	// ClassSelfRotate is the SESSION-HEALTH knock, and the only class whose subject is the
	// supervisor itself. Every other class asks "what happened out in the fleet?"; this one
	// asks "is the thing that answers that question still fit to?". It exists because the
	// degradation it watches for is invisible from the inside: on 2026-08-03 an HQ session
	// deep into its context read its OWN prior turn as the commander's input and withdrew a
	// correct suspicion on the strength of it. The faculty that would have to notice is the
	// one that failed. So gtmux watches from outside, and — since HQ is not running between
	// wakes and owns no timer — the resident tick is the only thing that can.
	ClassSelfRotate = "self-rotate"
	// ClassHQRecover is the bounded 1x self-heal wake raised when HQ's own previous turn
	// aborted on a transient API/network error (e.g. 404/429/5xx/EOF/timeout) so HQ
	// reconciles board, events, and workspace instead of sitting paralyzed.
	ClassHQRecover = "hq-recover"
	// ClassUnread is the COMPLETENESS net, and the only class that is not about a kind of
	// event at all: it fires when the stream has moved past HQ's consumption watermark and
	// stayed there. Every other class is a judgment gtmux makes about an event's
	// importance — a judgment it lacks the context to make, which is why each unanticipated
	// scenario went silently missing until a whitelist entry was added for it. This one
	// asks only "is HQ behind?", which needs no context, and so it cannot have a blind
	// spot. It carries no severity claim, just a count and the cursor to pull from.
	ClassUnread = "unread"
	// ClassMatterNeglect wakes HQ when open workspace matters cross stale (24h/48h)
	// or closure-audit (hold extensions >= 2 or >= 7d) thresholds (proactive-hq).
	ClassMatterNeglect = "matter·neglect"
	// ClassHorizonBrief is the scheduled morning/EOD horizon digest trigger, strictly
	// zero-change gated and suppressed during configured quiet hours (proactive-hq).
	ClassHorizonBrief = "horizon·brief"
	// ClassGitHygiene wakes HQ on offline local Git hygiene findings or dual-pane
	// same-branch collisions (proactive-hq Phase 3).
	ClassGitHygiene = "git·hygiene"
	// ClassPRWatch wakes HQ on opt-in cached PR/CI findings (proactive-hq Phase 3).
	ClassPRWatch = "pr·watch"
)

// Sigil opens every injected line. U+00BB — Latin-1-safe, so it survives the
// hostile-locale class of mangling that once ate ✳ (see tmux-utf8 fix v0.11.3).
const Sigil = "»"

// Startup briefing texts are also recognized when retiring old rotation queue entries.
const (
	StartupBriefingEN = "» gtmux·startup │ your first turn — produce your STARTUP BRIEFING per AGENTS.md."
	StartupBriefingZH = "» gtmux·startup │ 你的第一轮 —— 按 AGENTS.md 产出你的启动简报。"
)

// Wake priorities (hq-wake-reliability): the delivery queue drains highest priority
// first, oldest-first within a priority, so a decision-dense knock never waits behind
// a backlog of standing warnings — and, at the queue cap, a standing warning (which
// re-fires on the next tick) is evicted rather than a goal-changed (which never does).
const (
	PriorityDecision = 0 // the user or an agent is blocked on this being seen
	PriorityOutcome  = 1 // something finished/appeared/left — judge it, but it keeps
	PriorityStanding = 2 // a standing condition that re-fires on its own cadence
)

// PriorityDefault is the priority of a line whose class is unknown — including a queue
// entry written by an older gtmux, whose filename carries no priority field at all.
const PriorityDefault = PriorityOutcome

// classPriority is the wake-class → priority table. A class absent from it takes
// PriorityDefault.
var classPriority = map[string]int{
	ClassWaiting:      PriorityDecision,
	ClassAgentRelay:   PriorityDecision,
	ClassAsks:         PriorityDecision,
	ClassGoalChanged:  PriorityDecision,
	ClassCrash:        PriorityDecision,
	ClassWakeDegraded: PriorityDecision,
	ClassDone:         PriorityOutcome,
	ClassResolved:     PriorityOutcome,
	ClassNewSession:   PriorityOutcome,
	ClassReapSuggest:  PriorityOutcome,
	ClassTunnel:       PriorityOutcome,
	ClassTick:         PriorityOutcome,
	ClassHQRecover:    PriorityOutcome,
	ClassStuckWaiting: PriorityDecision,
	ClassStuckWorking: PriorityOutcome,
	ClassResourceWarn: PriorityStanding,
	ClassLimitsWarn:   PriorityStanding,
	ClassUsageWarn:    PriorityStanding,
	// Maintenance is the definition of a standing condition: it re-fires on its own
	// cadence, so it must both drain LAST and be evicted FIRST at the queue cap.
	ClassDistill:   PriorityStanding,
	ClassSelfCheck: PriorityStanding,
	// Self-rotate is standing for the same reason, and deliberately NOT decision priority
	// despite what it is about: a supervisor too heavy to judge well still has to unblock
	// the agent that is waiting on a human RIGHT NOW. Its own hygiene goes behind that, and
	// it loses nothing by being evicted at the cap — the breach re-knocks until it rotates.
	ClassSelfRotate: PriorityStanding,
	// Unread is standing by the same definition — it re-fires as long as the debt stands,
	// so evicting it costs nothing, and it must never arrive ahead of the decision knock
	// it is the backstop for.
	ClassUnread:        PriorityStanding,
	ClassMatterNeglect: PriorityStanding,
	ClassHorizonBrief:  PriorityStanding,
	ClassGitHygiene:    PriorityStanding,
	ClassPRWatch:       PriorityStanding,
}

// ClassOf extracts the wake class name (e.g. "done", "waiting·permission",
// "resource·warn") from a rendered wake line (`» [<grade>] gtmux·<class> …`).
// Returns "" for non-wake lines.
func ClassOf(line string) string {
	head := strings.TrimPrefix(strings.TrimSpace(line), Sigil)
	head = strings.TrimSpace(head)
	// Step over the grade glyph the line now leads with (hq-signal-ergonomics). Reading
	// the class out of the line is what keeps the wake vocabulary in ONE table, so the
	// parser has to follow the grammar when the grammar grows.
	for _, g := range []Grade{GradeDecision, GradeAttention, GradeLedger} {
		if rest, ok := strings.CutPrefix(head, g.Glyph()); ok {
			head = strings.TrimSpace(rest)
			break
		}
	}
	if !strings.HasPrefix(head, "gtmux·") {
		return ""
	}
	class := strings.TrimPrefix(head, "gtmux·")
	if i := strings.IndexAny(class, " \t"); i >= 0 {
		class = class[:i]
	}
	return class
}

// PriorityOf reads a wake line's class out of its own `» gtmux·<class>` prefix and
// returns that class's delivery priority. Parsing the line (rather than threading a
// priority through every call site) keeps the wake vocabulary in ONE place — this
// table — and means a line built anywhere is queued correctly. A `waiting·permission`
// class matches on its `waiting` stem.
func PriorityOf(line string) int {
	class := ClassOf(line)
	if class == "" {
		return PriorityDefault
	}
	if p, ok := classPriority[class]; ok {
		return p
	}
	if stem, _, found := cutClass(class); found { // waiting·permission → waiting
		if p, ok := classPriority[stem]; ok {
			return p
		}
	}
	return PriorityDefault
}

// cutClass splits a compound class at its `·` (waiting·permission → waiting). Shared, so
// the priority table and the grade table can never disagree about what a stem is.
func cutClass(class string) (stem, rest string, found bool) { return strings.Cut(class, "·") }

// sep separates the columnar fields. U+2502 (box drawing) reads as a column rule
// and is pinned by the format fixture test.
const sep = " │ "

// FieldSep exposes the separator so a delivery-side probe can split a RENDERED line back
// into its head and fields and re-render one of them. The queue holds text, not structs
// (a closure cannot survive a serve restart), so a probe that needs to update a stale
// figure has only the string to work from — and it must not guess at the format.
func FieldSep() string { return sep }

// Line builds one wake line: `» <grade> gtmux·<class>  <head> │ f1 │ f2 …`. Empty fields
// are skipped so callers can pass optionals unconditionally. head is typically
// `<loc> (<pane>)`; agent/user-authored payloads must already be DATA-labelled
// (goal:"…" / title:"…" / tail:"…") by the caller.
func Line(class, head string, fields ...string) string {
	var b strings.Builder
	b.WriteString(Sigil)
	b.WriteString(" ")
	// The GRADE leads, in a fixed position right after the sigil, so a screen of signal
	// lines can be read by weight before it is read by words (hq-signal-ergonomics). It
	// is a projection of the class — see grade.go — never a second opinion about it.
	b.WriteString(GradeOf(class).Glyph())
	b.WriteString(" gtmux·")
	b.WriteString(class)
	if head = strings.TrimSpace(head); head != "" {
		b.WriteString("  ")
		b.WriteString(head)
	}
	for _, f := range fields {
		if f = strings.TrimSpace(f); f != "" {
			b.WriteString(sep)
			b.WriteString(f)
		}
	}
	return b.String()
}

// WorkspaceReconciliationLine is the ordinary workbench tick. Continuation
// and relay notices use their own signatures.
func WorkspaceReconciliationLine(pending int, repeated bool) string {
	tail := "HQ coordination remains due"
	if repeated {
		tail = "HQ has not completed its coordination after repeated reminders"
	}
	return Line(ClassTick, "workspace reconciliation", fmt.Sprintf("pending:%d", pending),
		tail+"; pull: gtmux hq workspace reconcile --json")
}

// dir is hqwake's private state home (markers + tally) under the gtmux state dir.
func dir() string { return state.WorkflowPath("hqwake") }

// ── done per-pane merge window ────────────────────────────────────────────────

// doneLastPath stamps the last immediate done-wake delivery per pane.
func doneLastPath(pane string) string { return filepath.Join(dir(), "done-last-"+pane) }

// DoneDue reports whether an immediate done wake for pane is outside the merge
// window (true → deliver now + stamp), or inside it (false → the caller queues a
// keyed replacement due at the returned time). now/gap in unix seconds.
func DoneDue(pane string, now, gapSec int64) (due bool, dueAt int64) {
	fi, err := os.Stat(doneLastPath(pane))
	if err != nil || now-fi.ModTime().Unix() >= gapSec {
		return true, now
	}
	return false, fi.ModTime().Unix() + gapSec
}

// StampDone records a delivered immediate done wake for the merge window.
func StampDone(pane string, now int64) {
	if err := state.MkdirAll(dir(), 0o755); err != nil {
		return
	}
	p := doneLastPath(pane)
	_ = state.WriteFile(p, nil, 0o644)
	t := time.Unix(now, 0)
	_ = os.Chtimes(p, t, t)
}

// ── resolved dedup (a cleared wait is announced ONCE) ────────────────────────

// resolvedClaimPath stamps the last resolved-wake emission per pane.
func resolvedClaimPath(pane string) string { return filepath.Join(dir(), "resolved-claim-"+pane) }

// ResolvedClaimTTL bounds the window in which a resolved wake for a pane, once emitted
// by EITHER channel (the hook fast path or the slow-tick transition backstop),
// suppresses a duplicate from the other. Short: it only needs to cover the
// near-simultaneous race between the two observers of the same clear (the slow-tick
// also drops the lingering waiting marker on emit, so a later Stop-hook resolved is
// already gated out by `hadWaiting`).
const ResolvedClaimTTL = 30

// ClaimResolved reports whether the caller should EMIT a resolved wake for pane now:
// true when no resolved was emitted for it within ResolvedClaimTTL seconds — and it
// stamps the claim so the OTHER channel skips the duplicate — false otherwise. This is
// the dedup that makes a single cleared wait announce exactly one resolved, whichever
// channel (hook or slow-tick) observes the clear first. Best-effort on I/O error: it
// returns true (a possible duplicate resolved is harmless; a dropped one is not).
func ClaimResolved(pane string, now int64) bool {
	if err := state.MkdirAll(dir(), 0o755); err != nil {
		return true
	}
	p := resolvedClaimPath(pane)
	if last := state.ReadInt64Marker(p); last > 0 && now-last < ResolvedClaimTTL {
		return false
	}
	_ = state.WriteInt64Marker(p, now)
	return true
}

// ── pull freshness (consumer-side, replaces producer-heartbeat suppression) ──

// pullStampPath records when HQ last pulled the stream (events --since-seq /
// digest run from the HQ home).
func pullStampPath() string { return filepath.Join(dir(), "last-pull") }

// StampPull records an HQ-side pull now. Called by the CLI when a delta-read runs
// with the HQ home as cwd (the same cwd-keyed role rule the radar uses).
func StampPull() {
	if err := state.MkdirAll(dir(), 0o755); err != nil {
		return
	}
	_ = state.WriteFile(pullStampPath(), nil, 0o644)
	now := time.Now()
	_ = os.Chtimes(pullStampPath(), now, now)
}

// pullStaleSecs is the staleness threshold: past it, wake lines carry a catch-up
// hint. Generous — its job is nudging a brain that stopped pulling, not pacing one.
const pullStaleSecs = 30 * 60

// PullHint returns a pull-overdue hint field when HQ hasn't pulled within the
// staleness threshold ("" when fresh). sinceSeq is the suggested catch-up cursor;
// pass 0 when no cursor is known — the hint then recommends a full digest
// reconcile instead of an events replay.
func PullHint(now, sinceSeq int64) string {
	fi, err := os.Stat(pullStampPath())
	if err == nil && now-fi.ModTime().Unix() < pullStaleSecs {
		return ""
	}
	if sinceSeq <= 0 {
		return "pull overdue — reconcile: gtmux digest --json"
	}
	return fmt.Sprintf("pull overdue — run: gtmux events --since-seq %d --json", sinceSeq)
}

// BatchID extracts the trailing wake-batch id (`… · #a3f1c2`) from a submitted
// wake batch — the line hqnudge types, which always OPENS with the wake sigil and
// CLOSES with the id. "" for anything else. The hook records this id as the
// UserPromptSubmit Summary of a wake submission: the batch text itself is
// stripped as gtmux's own echo (it must never read back as a user prompt or
// goal), but its id becomes the wake channel's delivery receipt — hqnudge
// confirms a delivery from the HQ session's own submit event instead of a
// scroll-fragile screen read (openspec agent-drivers P2).
func BatchID(s string) string {
	// Claude Code 2.1.277+ records a pasted prompt wrapped in pasted_content tags; the
	// batch is inside them.
	t := strings.TrimSpace(transcript.UnwrapPasted(s))
	// Sigil alone: the line now carries a grade glyph before `gtmux·` (see grade.go), and
	// an ack that stopped recognising its own batch would have re-sent every wake forever.
	if !strings.HasPrefix(t, Sigil+" ") {
		return ""
	}
	j := strings.LastIndex(t, "#")
	if j < 0 || !strings.HasSuffix(t[:j], " · ") {
		return ""
	}
	id := t[j:]
	if len(id) != 1+batchIDHexLen {
		return ""
	}
	for i := 1; i < len(id); i++ {
		if c := id[i]; (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return ""
		}
	}
	return id
}

// batchIDHexLen is the hex length of a wake batch id (hqnudge.batchID's cut).
const batchIDHexLen = 6
