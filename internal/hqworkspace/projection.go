package hqworkspace

import "strings"

const (
	// StaleNoSessionSeconds marks an unheld open matter with zero live execution
	// sessions as stale after 24 hours of silence.
	StaleNoSessionSeconds int64 = 24 * 3600
	// StaleDefaultSeconds marks an unheld open matter with no working or waiting
	// sessions as stale after 48 hours of silence.
	StaleDefaultSeconds int64 = 48 * 3600
)

// LiveSession represents an exact currently alive execution candidate matched by
// the caller from the live agent roster.
type LiveSession struct {
	Conversation Conversation
	Status       string
}

// MatterBriefing is a deterministic human-in-the-loop summary derived strictly
// from explicit matter records, recorded timestamps, and exact live sessions.
// It never invents clocks, infers completion, or dispatches actions.
type MatterBriefing struct {
	Health              string `json:"health"` // active | quiet | stale | needs-input | held | terminal
	Stale               bool   `json:"stale,omitempty"`
	LastActivityAt      int64  `json:"last_activity_at,omitempty"`
	IdleSeconds         int64  `json:"idle_seconds,omitempty"`
	ActiveSessionCount  int    `json:"active_session_count"`
	WorkingSessionCount int    `json:"working_session_count"`
	WaitingSessionCount int    `json:"waiting_session_count"`
	LiveSessionsKnown   bool   `json:"live_sessions_known"`
	HumanActionNeeded   bool   `json:"human_action_needed"`
	Summary             string `json:"summary,omitempty"`
	SummaryKind         string `json:"summary_kind,omitempty"` // assessment | report | progress | result | decision | error | empty
	SummaryAt           int64  `json:"summary_at,omitempty"`
	NextStep            string `json:"next_step,omitempty"`
	HoldKind            string `json:"hold_kind,omitempty"`
	HoldExtensions      int    `json:"hold_extensions,omitempty"`
	ClosureAudit        bool   `json:"closure_audit,omitempty"`
}

// DecisionMeta classifies the current lifecycle status of an HQ decision message
// in a matter timeline using the complete workspace store.
type DecisionMeta struct {
	Status     string `json:"decision_status,omitempty"` // active | answered | withdrawn | superseded
	ResolvedBy string `json:"resolved_by,omitempty"`
	ResolvedAt int64  `json:"resolved_at,omitempty"`
}

// MatterProjection keeps current assessment, latest source, next responsibility,
// and deterministic HITL briefing separate. An unassessed receipt never
// overwrites an assessment or a question.
type MatterProjection struct {
	Assessment         *OverviewPreview `json:"assessment,omitempty"`
	LatestReceipt      *OverviewPreview `json:"latest_receipt,omitempty"`
	NextResponsibility GoalStatus       `json:"next_responsibility"`
	Briefing           *MatterBriefing  `json:"briefing,omitempty"`
}

func ProjectMatter(d Database, m Matter, now int64) MatterProjection {
	return ProjectMatterWithSessions(d, m, now, nil, false)
}

func ProjectMatterWithSessions(d Database, m Matter, now int64, live []LiveSession, liveKnown bool) MatterProjection {
	nextResp := GoalResponsibility(d, m, now)
	out := MatterProjection{NextResponsibility: nextResp}
	if m.Assessment != "" {
		body, clipped := overviewExcerpt(m.Assessment, 768)
		out.Assessment = &OverviewPreview{Kind: "assessment", Body: body, At: m.AssessmentAt, Revision: m.AssessmentRevision, Truncated: clipped}
	}
	var latest Observation
	for _, q := range d.Reconciliations {
		o := q.Observation
		if o.Kind == "goal-followup" || CanonicalMatter(d, o.MatterID) != m.ID {
			continue
		}
		if o.OccurredAt > latest.OccurredAt || o.OccurredAt == latest.OccurredAt && o.ID > latest.ID {
			latest = o
		}
	}
	if latest.ID != "" {
		body, clipped := overviewExcerpt(latest.Body, 768)
		out.LatestReceipt = &OverviewPreview{MessageID: latest.ID, SourceRef: latest.Ref, Kind: latest.Kind, Body: body, At: latest.OccurredAt, Revision: latest.MatterRevision, Truncated: clipped}
	}
	brief := buildMatterBriefing(d, m, now, nextResp, latest, live, liveKnown)
	out.Briefing = &brief
	return out
}

func buildMatterBriefing(d Database, m Matter, now int64, nextResp GoalStatus, latestObs Observation, live []LiveSession, liveKnown bool) MatterBriefing {
	// Find latest message timestamp (any speaker) and latest HQ report for fallback summary.
	var latestMsgAt int64
	var latestHQ Message
	for _, msg := range d.Messages {
		if CanonicalMatter(d, msg.MatterID) != m.ID {
			continue
		}
		if msg.At > latestMsgAt {
			latestMsgAt = msg.At
		}
		if msg.Speaker == "hq" && validKind(msg.Kind) {
			if latestHQ.ID == "" || msg.Seq > latestHQ.Seq || (msg.Seq == latestHQ.Seq && msg.ID > latestHQ.ID) {
				latestHQ = msg
			}
		}
	}

	// Prefer explicit activity clocks (assessment, messages, observations) over UpdatedAt
	// so metadata-only edits (such as renames) do not fabricate recent progress.
	lastAt := m.AssessmentAt
	if latestMsgAt > lastAt {
		lastAt = latestMsgAt
	}
	if latestObs.OccurredAt > lastAt {
		lastAt = latestObs.OccurredAt
	}
	if lastAt == 0 && m.UpdatedAt > 0 {
		lastAt = m.UpdatedAt
	}

	var idleSec int64
	if lastAt > 0 && now > lastAt {
		idleSec = now - lastAt
	}

	// Match exact ongoing execution associations against live sessions.
	hasOngoingExec := false
	ongoing := []Conversation{}
	for _, a := range m.Participants {
		if a.RemovedAt == 0 && a.Role == "execution" && a.Until == 0 {
			hasOngoingExec = true
			ongoing = append(ongoing, a.Conversation)
		}
	}

	activeCount, workingCount, waitingCount := 0, 0, 0
	known := liveKnown
	if !hasOngoingExec {
		// Zero ongoing execution links means zero active sessions deterministically.
		known = true
	} else if liveKnown {
		seen := map[string]bool{}
		for _, cand := range live {
			key := cand.Conversation.Agent + "/" + cand.Conversation.HomeID + "/" + cand.Conversation.SessionID
			if seen[key] {
				continue
			}
			for _, target := range ongoing {
				if target.Same(cand.Conversation) {
					seen[key] = true
					activeCount++
					switch cand.Status {
					case "working":
						workingCount++
					case "waiting":
						waitingCount++
					}
					break
				}
			}
		}
	}

	b := MatterBriefing{
		LastActivityAt:      lastAt,
		IdleSeconds:         idleSec,
		ActiveSessionCount:  activeCount,
		WorkingSessionCount: workingCount,
		WaitingSessionCount: waitingCount,
		LiveSessionsKnown:   known,
	}

	// Summary prefers stored assessment (keeping SummaryAt honest when unset),
	// falling back to latest HQ message when assessment is empty.
	if body, _ := overviewExcerpt(m.Assessment, 768); body != "" {
		b.Summary = body
		b.SummaryKind = "assessment"
		b.SummaryAt = m.AssessmentAt
	} else if latestHQ.ID != "" {
		body, _ := overviewExcerpt(latestHQ.Body, 768)
		b.Summary = body
		b.SummaryKind = latestHQ.Kind
		b.SummaryAt = latestHQ.At
	} else {
		b.SummaryKind = "empty"
	}

	// Next step summarizes the explicit pending prompt, hold condition, or planned action.
	if m.State == "needs-input" && m.UserInput != nil && m.UserInput.AnswerID == "" {
		b.NextStep = strings.TrimSpace(m.UserInput.Prompt)
	} else if m.Responsibility != nil {
		if m.Responsibility.Hold != nil && strings.TrimSpace(m.Responsibility.Hold.Condition) != "" {
			b.NextStep = strings.TrimSpace(m.Responsibility.Hold.Condition)
		} else if strings.TrimSpace(m.Responsibility.Action) != "" {
			b.NextStep = strings.TrimSpace(m.Responsibility.Action)
		}
	}

	if m.State == "open" && m.Responsibility != nil && m.Responsibility.Hold != nil {
		b.HoldKind = m.Responsibility.Hold.Kind
		b.HoldExtensions = m.Responsibility.Hold.Extensions
		b.ClosureAudit = holdNeedsClosureAudit(m, m.Responsibility.Hold, now)
	}

	// Deterministic health and staleness verdict.
	switch {
	case m.MergedInto != "" || m.State == "completed" || m.State == "closed":
		b.Health = "terminal"
		b.Stale = false
		b.HumanActionNeeded = false
	case m.State == "needs-input" && m.UserInput != nil && m.UserInput.AnswerID == "":
		b.Health = "needs-input"
		b.Stale = idleSec >= StaleNoSessionSeconds
		b.HumanActionNeeded = true
	case m.State == "open" && (workingCount > 0 || waitingCount > 0) && b.HoldKind != "paused" && b.HoldKind != "refused":
		b.Health = "active"
		b.Stale = false
		b.HumanActionNeeded = waitingCount > 0
	case nextResp.State == "held":
		b.Health = "held"
		b.Stale = b.ClosureAudit
		b.HumanActionNeeded = false
	case m.State == "open" && workingCount == 0 && waitingCount == 0 &&
		((known && activeCount == 0 && idleSec >= StaleNoSessionSeconds) || idleSec >= StaleDefaultSeconds):
		b.Health = "stale"
		b.Stale = true
		b.HumanActionNeeded = true
	default:
		b.Health = "quiet"
		b.Stale = false
		b.HumanActionNeeded = false
	}

	return b
}

// AnnotateMessageDecisions returns deterministic lifecycle metadata for every
// HQ decision message belonging to canonical matterID across the entire store.
func AnnotateMessageDecisions(d Database, matterID string) map[string]DecisionMeta {
	out := map[string]DecisionMeta{}
	canonical := CanonicalMatter(d, matterID)
	if canonical == "" {
		return out
	}
	m, ok := d.Matters[canonical]
	if !ok {
		return out
	}

	// Index replies referencing decision message IDs across the canonical matter.
	userReply := map[string]Message{}
	hqClear := map[string]Message{}
	decisions := []Message{}
	for _, msg := range d.Messages {
		if CanonicalMatter(d, msg.MatterID) != canonical {
			continue
		}
		if msg.Speaker == "hq" && (msg.Kind == "decision" || msg.UserInput != nil) {
			decisions = append(decisions, msg)
		}
		if msg.ReplyTo == "" {
			continue
		}
		if msg.Speaker == "user" && msg.Delivery != "cancelled" {
			prev, exists := userReply[msg.ReplyTo]
			if !exists || msg.Seq > prev.Seq {
				userReply[msg.ReplyTo] = msg
			}
		} else if msg.Speaker == "hq" {
			prev, exists := hqClear[msg.ReplyTo]
			if !exists || msg.Seq > prev.Seq {
				hqClear[msg.ReplyTo] = msg
			}
		}
	}

	for _, msg := range decisions {
		if m.State == "needs-input" && m.UserInput != nil && m.UserInput.ID == msg.ID && m.UserInput.AnswerID == "" {
			out[msg.ID] = DecisionMeta{Status: "active"}
			continue
		}
		if m.UserInput != nil && m.UserInput.ID == msg.ID && m.UserInput.AnswerID != "" {
			ans := d.Messages[m.UserInput.AnswerID]
			out[msg.ID] = DecisionMeta{Status: "answered", ResolvedBy: m.UserInput.AnswerID, ResolvedAt: ans.At}
			continue
		}
		if reply, hasUser := userReply[msg.ID]; hasUser {
			out[msg.ID] = DecisionMeta{Status: "answered", ResolvedBy: reply.ID, ResolvedAt: reply.At}
			continue
		}
		if clearMsg, hasClear := hqClear[msg.ID]; hasClear {
			out[msg.ID] = DecisionMeta{Status: "withdrawn", ResolvedBy: clearMsg.ID, ResolvedAt: clearMsg.At}
			continue
		}
		meta := DecisionMeta{Status: "superseded"}
		if m.UpdatedAt > msg.At {
			meta.ResolvedAt = m.UpdatedAt
		}
		out[msg.ID] = meta
	}
	return out
}
