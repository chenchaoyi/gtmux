// The journal's AUDIT sub-namespace (hq-action-journal): gtmux's own acts —
// a wake delivered or dropped, a supervisor-driven send, a reap, a rotation —
// recorded in the same stream that already journals everyone else.
//
// Audit records are TRAIL, not debt. They document acts their actor already
// knows about, so the unread tally and the supervisor's default pull both
// exclude them (a delivered wake that minted fresh debt would knock about
// itself forever — the self-feeding loop the watermark work killed). They nest
// inside the `gtmux:` control namespace on purpose: every sensor that excludes
// control records from its measured deltas covers them with no further case
// analysis.
//
// Each audit function also writes the act to the local log (internal/diag) in the same
// call, so the two records of one act cannot disagree. The log keeps who, what and how it
// ended, never the text: a wake's payload and a send's message stay in the journal, which
// HQ reads, and the log carries their length and a short hash.
package events

import (
	"strings"

	"github.com/chenchaoyi/gtmux/internal/diag"
)

// AuditPrefix namespaces the audit trail inside the control namespace, so
// IsControl(r) is true for every audit record by construction.
const AuditPrefix = ControlPrefix + "audit:"

// IsAudit reports whether a record is gtmux's own audit trail — an act already
// known to its actor, excluded from the consumption debt and the supervisor's
// default pull, never from the log.
func IsAudit(r Record) bool { return strings.HasPrefix(r.Event, AuditPrefix) }

// Audit event names.
const (
	// AuditEventWakeDelivered records one CONFIRMED wake batch: the id and the
	// full coalesced payload, one record per batch.
	AuditEventWakeDelivered = AuditPrefix + "wake-delivered"
	// Native input was accepted; neither model-read nor source-event consumption.
	AuditEventWakeAccepted = AuditPrefix + "wake-accepted"
	// AuditEventWakeDropped records one dropped wake line and why — the control
	// trace "never silently dropped" needs to be a journal property.
	AuditEventWakeDropped = AuditPrefix + "wake-dropped"
	// AuditEventSend records a `gtmux send` text delivery's settlement.
	AuditEventSend = AuditPrefix + "send"
	// AuditEventReap records a reap that actually reclaimed a dispatch, written
	// before the ledger entry it describes is removed.
	AuditEventReap = AuditPrefix + "reap"
	// AuditEventRotate records the `gtmux hq --rotate` act with the retiring
	// session id — the pointer the state files overwrite.
	AuditEventRotate          = AuditPrefix + "rotate"
	AuditEventRotateRequested = AuditPrefix + "rotate-requested"
	AuditEventRotateFailed    = AuditPrefix + "rotate-failed"
	// AuditEventHQSession records the health sensor observing the HQ session id
	// change: the successor chain that survives every handoff.
	AuditEventHQSession = AuditPrefix + "hq-session"
	// AuditEventKnowledge records one knowledge-ledger mutation (add / supersede /
	// retire / a dismissed capture candidate), so the knowledge base's change
	// history rides the same stream as everything else.
	AuditEventKnowledge = AuditPrefix + "knowledge"
	// AuditEventHQSurveyDismissed records gtmux automatically dismissing an
	// optional CLI feedback survey that was blocking the HQ composer.
	AuditEventHQSurveyDismissed = AuditPrefix + "hq-survey-dismissed"
	// AuditEventHQSelfHealRetry records gtmux enqueueing a bounded single-shot
	// recovery wake after HQ itself aborted on a transient API/network error.
	AuditEventHQSelfHealRetry = AuditPrefix + "hq-self-heal-retry"
	// AuditEventHQSelfHealRotate records gtmux queueing guarded HQ rotation after
	// consecutive transient errors proved the current HQ session is broken.
	AuditEventHQSelfHealRotate = AuditPrefix + "hq-self-heal-rotate"
)

// Wake-drop reasons (the wake-dropped record's vocabulary).
const (
	// DropEvicted — the queue cap evicted the lowest-priority oldest entry.
	DropEvicted = "evicted"
	// DropQueueFull — an incoming wake ranked below all occupied slots.
	DropQueueFull = "queue-full"
	// DropUnconfirmed — the ack budget was exhausted (drain path or an abandoned
	// Enter repair); the degradation counter has already announced the doubt.
	DropUnconfirmed = "unconfirmed"
	// DropSuperseded — the delivery-side revalidation probe found the premise
	// gone, so the line was dropped instead of delivered stale.
	DropSuperseded        = "superseded"
	DropWaitSourceRetired = "wait-source-retired"
	DropWaitResolved      = "wait-resolved"
	// DropExpiredOffline — an expired transient wake queued while HQ was offline was
	// collapsed into one compact catch-up summary when HQ started.
	DropExpiredOffline = "expired-offline"
	// DropExpiredDeadSession — a .legacy-uncertain wake from a dead/rotated HQ
	// session or with exhausted rescue budget was auto-retired after its bounded TTL.
	DropExpiredDeadSession = "expired-dead-session"
)

// Audit summary budgets (bytes of rendered text, truncated rune-safe). A wake
// batch is already capped near 800 chars by the delivery layer; the send head
// mirrors the 200-char reply-tail convention.
const (
	auditWakeMax      = 1000
	auditSendMax      = 200
	auditReapMax      = 300
	auditKnowledgeMax = 300
)

// auditLine renders arbitrary payload text as one bounded journal-safe line:
// newlines collapse to spaces and over-budget text truncates at a rune
// boundary with an ellipsis.
func auditLine(s string, max int) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) <= max {
		return s
	}
	cut := 0
	for i := range s { // ranges by rune start, so the cut never splits a rune
		if i > max {
			break
		}
		cut = i
	}
	return s[:cut] + "…"
}

// auditAppend stamps the invariant parts of every audit record: routine
// severity (a trail never asks for attention) and the caller's clock.
func auditAppend(r Record, now int64) string {
	return auditAppendWithID(r, now, "")
}

func auditAppendWithID(r Record, now int64, id string) string {
	if id == "" {
		id = diag.NewOpID()
	}
	r.Ts = now
	r.Severity = SevRoutine
	r.OpID = id
	Append(r)
	return id
}

// AuditWakeDelivered journals one confirmed wake batch. pane is the HQ pane it
// landed in; payload is the full coalesced line, id included.
func AuditWakeDelivered(pane, payload string, now int64) {
	id := auditAppend(Record{
		Event: AuditEventWakeDelivered, Pane: pane,
		Summary: auditLine(payload, auditWakeMax),
	}, now)
	diag.For("hq").Act("act.wake.delivered", "system", pane, diag.OK, "a wake reached HQ",
		"batch", batchTag(payload), "bytes", len(payload), "op_id", id)
}

// AuditWakeDeliveredChecked lets a durable observer retain its witness until
// the event journal accepts it. The observer serializes attempts for an op ID.
func AuditWakeDeliveredChecked(pane, payload, id string, now int64) (bool, error) {
	summary := auditLine(payload, auditWakeMax)
	found, err := retainedWakeAudit(id, pane, summary)
	if err != nil || found {
		return false, err
	}
	err = AppendChecked(Record{Event: AuditEventWakeDelivered, Pane: pane, Summary: summary,
		Ts: now, Severity: SevRoutine, OpID: id})
	if err == nil {
		diag.For("hq").Act("act.wake.delivered", "system", pane, diag.OK, "a wake reached HQ",
			"batch", batchTag(payload), "bytes", len(payload), "op_id", id)
	}
	return err == nil, err
}

func AuditWakeAccepted(pane, payload string, now int64) {
	id := auditAppend(Record{Event: AuditEventWakeAccepted, Pane: pane, Summary: auditLine(payload, auditWakeMax)}, now)
	diag.For("hq").Act("act.wake.accepted", "system", pane, diag.OK, "native HQ wake input accepted; consumption unconfirmed",
		"batch", batchTag(payload), "bytes", len(payload), "op_id", id)
}

// batchTag is a wake batch's trailing "#id", the one part of its payload the log keeps:
// it matches the record to HQ's receipt without carrying the lines.
func batchTag(payload string) string {
	f := strings.Fields(payload)
	if len(f) == 0 {
		return ""
	}
	last := f[len(f)-1]
	if len(last) < 2 || len(last) > 17 || last[0] != '#' {
		return ""
	}
	for _, c := range last[1:] {
		if !strings.ContainsRune("0123456789abcdef", c) {
			return ""
		}
	}
	return last
}

// AuditWakeDropped journals one dropped wake line with its reason
// (DropEvicted / DropUnconfirmed / DropSuperseded / DropQueueFull / DropExpiredOffline / DropExpiredDeadSession).
func AuditWakeDropped(reason, line string, now int64) {
	id := auditAppend(Record{
		Event:   AuditEventWakeDropped,
		Summary: reason + ": " + auditLine(line, auditWakeMax),
	}, now)
	// Unconfirmed means the channel failed; superseded, expired-offline, and
	// expired-dead-session are clean housekeeping; eviction and queue-full are
	// capacity refusals.
	outcome, key := diag.Refused, "reason"
	switch reason {
	case DropUnconfirmed:
		outcome, key = diag.Failed, "error"
	case DropSuperseded, DropExpiredOffline, DropExpiredDeadSession:
		outcome, key = diag.OK, "reason"
	}
	diag.For("hq").Act("act.wake.dropped", "system", "hq", outcome, "a wake was not delivered",
		key, reason, "bytes", len(line), "op_id", id)
}

// AuditWaitingWakeDropped records the exact source for an affirmative queue-time
// decision. The caller keeps the line eligible if the audit cannot be written.
func AuditWaitingWakeDropped(reason, line, pane, loc, task, session, home string, now int64) error {
	return AppendChecked(Record{Event: AuditEventWakeDropped, Pane: pane, Loc: loc, TaskID: task,
		AgentSession: session, HomeID: home, Outcome: reason, Ts: now,
		Severity: SevRoutine, OpID: diag.NewOpID(), Summary: reason + ": " + auditLine(line, auditWakeMax)})
}

// AuditSend journals a `gtmux send` text delivery's settlement: the target pane, the
// outcome state, a bounded head of the payload, and WHO sent it.
//
// The sender is the same value the action line below stamps, so the two trails cannot
// disagree about one act. It is what lets a reader attribute a turn later: pane + head
// says WHICH message, and the actor says whose it was (who-sent-this-turn).
func AuditSend(pane, state, payload string, now int64) {
	auditSend(pane, state, payload, now, "", "")
}

// AuditSendFailure retains the send journal's state and adds the classified
// reason and submission boundary to the diagnostic action.
func AuditSendFailure(pane, state, payload string, now int64, code, submission string) {
	auditSend(pane, state, payload, now, code, submission)
}

func auditSend(pane, state, payload string, now int64, code, submission string) {
	id := auditAppend(Record{
		Event: AuditEventSend, Pane: pane, Actor: diag.Caller(),
		Summary: state + ": " + auditLine(payload, auditSendMax),
	}, now)
	outcome, msg := sendOutcome(state)
	kv := []any{"state", state, "bytes", len(payload), "sha", diag.Sum(payload), "op_id", id}
	if code != "" {
		kv = append(kv, "failure_code", code, "submission", submission)
		if submission == "not-submitted" {
			outcome, msg = diag.Refused, "input was refused before submission"
		} else if submission == "unknown" {
			outcome, msg = diag.Failed, "input submission was not confirmed"
		}
	}
	switch outcome {
	case diag.Refused:
		kv = append(kv, "reason", state)
	case diag.Failed:
		kv = append(kv, "error", state)
	}
	diag.Did("act.send", pane, outcome, msg, kv...)
}

// Outcome maps a delivery's settlement state to an action outcome, for every act that
// ends in one: a send, a spawn, HQ's startup briefing.
//
// A REFUSAL IS NOT A FAILURE. `refused-draft` is the draft guard declining to type into
// a pane that already held someone's unsubmitted line — the guard working, exactly as
// designed — and `refused-duplicate` is the interlock turning away a payload that was
// already sent. Recording either as `failed` put a red mark on gtmux's diagnostics for
// doing the right thing (seen in the Diagnostics window, 2026-09-20). `queued` is not a
// failure either: the payload was accepted and sits behind the current turn.
//
// The states are dispatch's (landed, queued, failed, refused-*) plus the unverified
// paths' sent and staged. It takes a string rather than dispatch.State so the packages
// that record an act do not all have to import dispatch.
func Outcome(state string) string {
	switch {
	case strings.HasPrefix(state, "refused"):
		return diag.Refused
	case state == "failed":
		return diag.Failed
	}
	return diag.OK
}

// sendOutcome adds the sentence a send's entry carries to that outcome.
func sendOutcome(state string) (outcome, msg string) {
	switch out := Outcome(state); out {
	case diag.Refused:
		return out, "typing into a pane was refused"
	case diag.Failed:
		return out, "typing into a pane was not confirmed"
	default:
		if state == "staged" {
			return out, "typed into a pane without submitting"
		}
		return out, "typed into a pane"
	}
}

// ReapContext identifies only a verified task/resource attachment. Closing a pane
// does not claim that a shared backend writer or stored conversation was deleted.
type ReapContext struct {
	TaskID, Pane, Loc, Session, AgentSession, BindingID string
	ResourceClosed                                      bool
	Failed                                              []string
}

// AuditReapResult records settlement before successful ledger removal.
func AuditReapResult(v ReapContext, actions string, now int64) {
	outcome := "resource-closed"
	if !v.ResourceClosed {
		outcome = "resource-not-closed"
	}
	if len(v.Failed) > 0 {
		outcome = "partial-or-failed"
	}
	id := auditAppend(Record{Event: AuditEventReap, Pane: v.Pane, Loc: v.Loc, Session: v.Session,
		TaskID: v.TaskID, AgentSession: v.AgentSession, BindingID: v.BindingID,
		ResourceClosed: &v.ResourceClosed, Outcome: outcome,
		Summary: v.TaskID + ": " + auditLine(actions, auditReapMax)}, now)
	diagOutcome := diag.OK
	if len(v.Failed) > 0 {
		diagOutcome = diag.Failed
	}
	diag.Did("act.reap", v.Pane, diagOutcome, "settled dispatch resource reclamation", "task", v.TaskID,
		"agent_session", v.AgentSession, "binding_id", v.BindingID, "resource_closed", v.ResourceClosed,
		"failed_steps", len(v.Failed), "op_id", id)
}

// A request and a pasted slash command are not proof of rotation. Only the
// confirmed record below says that a different, real session ID was observed.
func AuditRotateRequested(agent, retiring, input string, now int64) {
	id := auditAppend(Record{Event: AuditEventRotateRequested, AgentKey: agent,
		AgentSession: retiring, Summary: "session " + retiring + " → queued (" + input + ")"}, now)
	diag.Did("act.hq.rotate", "hq", diag.OK, "queued HQ rotation",
		"retiring", retiring, "agent", agent, "op_id", id)
}

func AuditRotateConfirmed(agent, retiring, successor, input string, now int64) {
	id := auditAppend(Record{Event: AuditEventRotate, AgentKey: agent,
		AgentSession: successor, PreviousAgentKey: agent, PreviousAgentSession: retiring,
		Summary: successor + " replaces " + retiring + " (" + input + ")"}, now)
	diag.Did("act.hq.rotate", "hq", diag.OK, "confirmed a fresh HQ conversation",
		"retiring", retiring, "successor", successor, "agent", agent, "op_id", id)
}

func AuditRotateFailed(agent, retiring, reason string, now int64) {
	id := auditAppend(Record{Event: AuditEventRotateFailed, AgentKey: agent,
		AgentSession: retiring, Summary: "session " + retiring + " → failed: " + reason}, now)
	diag.Did("act.hq.rotate", "hq", diag.Refused, "HQ rotation did not complete",
		"retiring", retiring, "agent", agent, "reason", reason, "op_id", id)
}

// AuditHQSurveyDismissed journals gtmux dismissing an optional CLI feedback
// survey on the HQ pane so queued wakes or rotation can proceed.
func AuditHQSurveyDismissed(pane string, option int, label string, now int64) {
	summary := "dismissed optional CLI feedback survey ([" + strconvItoa(option) + "] " + auditLine(label, 60) + ")"
	id := auditAppend(Record{Event: AuditEventHQSurveyDismissed, Pane: pane, Summary: summary}, now)
	diag.For("hq").Act("act.hq.survey_dismiss", "system", pane, diag.OK, "dismissed optional CLI feedback survey",
		"option", option, "op_id", id)
}

// AuditHQSelfHealRetry journals one bounded recovery wake after HQ aborted on
// a transient API/network error.
func AuditHQSelfHealRetry(pane, agent, sessionID, errSummary string, now int64) {
	summary := "bounded recovery wake after transient HQ error: " + auditLine(errSummary, 160)
	id := auditAppend(Record{Event: AuditEventHQSelfHealRetry, Pane: pane, AgentKey: agent, AgentSession: sessionID, Summary: summary}, now)
	diag.For("hq").Act("act.hq.selfheal_retry", "system", pane, diag.OK, "enqueued bounded HQ recovery wake",
		"agent", agent, "session", sessionID, "op_id", id)
}

// AuditHQSelfHealRotate journals guarded auto-rotation queued after consecutive
// transient HQ errors on the same session.
func AuditHQSelfHealRotate(pane, agent, sessionID, errSummary string, now int64) {
	summary := "queued auto-rotation after consecutive HQ errors: " + auditLine(errSummary, 160)
	id := auditAppend(Record{Event: AuditEventHQSelfHealRotate, Pane: pane, AgentKey: agent, AgentSession: sessionID, Summary: summary}, now)
	diag.For("hq").Act("act.hq.selfheal_rotate", "system", pane, diag.OK, "queued HQ self-heal rotation",
		"agent", agent, "session", sessionID, "op_id", id)
}

func strconvItoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	neg := n < 0
	if neg {
		n = -n
	}
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

// AuditKnowledge journals one knowledge-ledger mutation. summary is the verb's
// own rendering ("add pitfalls/x (capture …)", "retire pitfalls/x: why").
func AuditKnowledge(summary string, now int64) {
	AuditKnowledgeWithID(summary, now, "")
}

// AuditKnowledgeWithID preserves the operation id already committed to the
// knowledge ledger. Legacy callers without a ledger op receive a new id.
func AuditKnowledgeWithID(summary string, now int64, opID string) {
	AuditKnowledgeOutcome(summary, now, opID, "committed", "ledger")
}

// AuditKnowledgeOutcome correlates the ledger decision and failures. Diagnostics
// retain controlled outcomes/phase and identities, never the source text or reason.
func AuditKnowledgeOutcome(summary string, now int64, opID, outcome, phase string) {
	operationID := auditAppendWithID(Record{
		Event: AuditEventKnowledge, Summary: auditLine(summary, auditKnowledgeMax),
		Outcome: outcome, Phase: phase,
	}, now, opID)
	verb, entryID := knowledgeVerb(summary)
	result := diag.OK
	if outcome == "failed" || outcome == "committed-view-failed" {
		result = diag.Failed
	}
	diag.Did("act.knowledge", entryID, result, "knowledge operation result", "verb", verb, "op_id", operationID, "outcome", outcome, "phase", phase)
}

// knowledgeVerb reads the verb and the entry id off an audit summary ("retire
// pitfalls/x: why", "add pitfalls/x (capture …)"). The log keeps those two and never the
// reason, which is the author's text.
func knowledgeVerb(summary string) (verb, id string) {
	f := strings.Fields(summary)
	if len(f) > 0 {
		verb = f[0]
	}
	if len(f) > 1 {
		id = strings.TrimRight(f[1], ":")
	}
	return verb, id
}

// AuditHQSession journals the successor chain when the health sensor observes
// the HQ session id REPLACE a known predecessor. A first observation is not a
// replacement and writes nothing (callers guard): nothing is being lost — the
// live resume record still names that session — and a healthy first sight
// keeping the stream untouched is the sensors' silence discipline.
func AuditHQSession(successor, predecessor string, now int64) {
	AuditHQSessionAgents("", successor, "", predecessor, now)
}

// AuditHQSessionAgents records the replacement chain plus the canonical agent keys.
// The summary stays stable for old readers; the structured fields let new readers retain
// identity even if a local transcript log is later moved or removed.
func AuditHQSessionAgents(successorAgent, successor, predecessorAgent, predecessor string, now int64) {
	id := auditAppend(Record{
		Event:                AuditEventHQSession,
		Summary:              successor + " replaces " + predecessor,
		AgentKey:             successorAgent,
		AgentSession:         successor,
		PreviousAgentKey:     predecessorAgent,
		PreviousAgentSession: predecessor,
	}, now)
	diag.For("hq").Info("hq.session.replaced", "HQ's conversation was replaced",
		"session", successor, "previous", predecessor, "op_id", id)
}

// IsSupervisorAct reports whether a record is something the SUPERVISION did — a
// dispatch, a reclaim, a knowledge entry, a self-audit, a rotation, an alarm about the
// supervision itself — as opposed to the fleet's own lifecycle.
//
// Wake DELIVERY is deliberately not one. It is plumbing: gtmux knocking on HQ's door,
// measured at 1532 records in one week against 39 acts in the same period, so counting
// it as work would bury everything that is. The channel's failure still surfaces, as the
// `wake-degraded` alarm, which is the part worth hearing.
//
// The rule lives here rather than in each consumer because a feed that filters on it
// (GET /api/hq/events?acts=1) and a reader that renders it must agree about what an act
// is; two copies of this predicate would drift the moment a new audit kind is added.
func IsSupervisorAct(r Record) bool {
	if !strings.HasPrefix(r.Event, "gtmux:") {
		return false
	}
	return r.Event != AuditEventWakeDelivered && r.Event != AuditEventWakeDropped && r.Event != AuditEventWakeAccepted
}

// HQSessionPredecessor returns the session id the given HQ session replaced, from the
// `hq-session` audit trail, or "" when the journal holds no such record (the first
// session the sensor ever saw, or a handoff older than the journal's two generations).
// It is what lets a reader walk a cleared conversation BACK into the one before it.
func HQSessionPredecessor(successor string, now int64) string {
	previous, _ := HQSessionPredecessorLink(successor, now)
	return previous
}

// HQSessionPredecessorLink returns the predecessor session id and its persisted agent
// key when available. Legacy records return an empty agent key and preserve the old
// summary-based lookup behavior.
func HQSessionPredecessorLink(successor string, _ int64) (sessionID, agentKey string) {
	return hqSessions.Predecessor(successor)
}
