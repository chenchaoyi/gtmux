package hqworkspace

import (
	"errors"
	"reflect"
	"sort"
	"strings"
)

// Observation is immutable input, not permission to execute or change a goal.
// ID is namespaced by its producer; Ref points to the original durable record.
type Observation struct {
	RelayAttention  bool         `json:"relay_attention,omitempty"`
	Continuation    bool         `json:"continuation,omitempty"`
	RecordingPolicy string       `json:"recording_policy,omitempty"`
	DriveProof      *DriveProof  `json:"drive_proof,omitempty"`
	ID              string       `json:"id"`
	Kind            string       `json:"kind"`
	MatterID        string       `json:"matter_id,omitempty"`
	MatterRevision  uint64       `json:"matter_revision,omitempty"`
	Body            string       `json:"body,omitempty"`
	Ref             string       `json:"ref,omitempty"`
	Conversation    Conversation `json:"conversation,omitempty"`
	OccurredAt      int64        `json:"occurred_at"`
}

type Reconciliation struct {
	RelayAttentionAt    int64       `json:"relay_attention_at,omitempty"`
	ReviewedEventCursor *int64      `json:"reviewed_event_cursor,omitempty"`
	GoalPremise         string      `json:"goal_premise,omitempty"`
	ReminderAt          int64       `json:"reminder_at,omitempty"`
	ReminderCount       uint64      `json:"reminder_count,omitempty"`
	Observation         Observation `json:"observation"`
	State               string      `json:"state"` // pending | recorded | leased | assessed | deferred | conflict | superseded
	ClaimedAt           int64       `json:"claimed_at,omitempty"`
	ReceivedAt          int64       `json:"received_at"`
	Owner               string      `json:"owner,omitempty"`
	Generation          uint64      `json:"generation"`
	LeaseUntil          int64       `json:"lease_until,omitempty"`
	NextCheck           int64       `json:"next_check,omitempty"`
	ReceiptID           string      `json:"receipt_id,omitempty"`
}

type Assessment struct {
	ReviewRef      string          `json:"review_ref,omitempty"`
	Responsibility *Responsibility `json:"responsibility,omitempty"`
	ResumeRef      string          `json:"resume_ref,omitempty"`
	ID             string          `json:"id"`
	ObservationID  string          `json:"observation_id"`
	Owner          string          `json:"owner"`
	Generation     uint64          `json:"generation"`
	MatterID       string          `json:"matter_id,omitempty"`
	Revision       uint64          `json:"revision,omitempty"`
	Decision       string          `json:"decision"` // noted | no-followup | transition | deferred | conflict | responsibility
	State          string          `json:"state,omitempty"`
	Reason         string          `json:"reason"`
	NextCheck      int64           `json:"next_check,omitempty"`
}

type AssessmentReceipt struct {
	HandoffID           string     `json:"handoff_id,omitempty"`
	ReviewedEventCursor *int64     `json:"reviewed_event_cursor,omitempty"`
	Assessment          Assessment `json:"assessment"`
	At                  int64      `json:"at"`
	BeforeRevision      uint64     `json:"before_revision,omitempty"`
	AfterRevision       uint64     `json:"after_revision,omitempty"`
	QueueState          string     `json:"queue_state"`
}

func recordObservation(d *Database, o Observation, at int64) error {
	if o.ID == "" || len(o.ID) > 160 || o.Kind == "" || len(o.Kind) > 80 || len(o.Body) > 65536 || len(o.Ref) > 2048 {
		return errors.New("invalid observation")
	}
	if d.IsArchivedObservation(o.ID) {
		return nil
	}
	if old, ok := d.Reconciliations[o.ID]; ok {
		if !reflect.DeepEqual(old.Observation, o) {
			return ErrConflict
		}
		return nil
	}
	status := "pending"
	if o.Kind == "relay-attribution" || o.Kind == "relay-notice" || o.Kind == "relay-legacy-delivery" {
		status = "recorded"
	}
	d.Reconciliations[o.ID] = Reconciliation{Observation: o, State: status, ReceivedAt: at}
	changed(d, at, "observation", o.MatterID, o.ID, o.Kind)
	return nil
}

// Ingest commits observations and the producer checkpoint together. It never
// interprets an observation as a user answer, authorization or delivery request.
func (s *Store) Ingest(source string, expected, cursor int64, observations []Observation, at int64) error {
	if source == "" || cursor < 0 || cursor < expected {
		return errors.New("invalid observation checkpoint")
	}
	return s.transaction(func(d *Database) error {
		if d.ObservationCursors[source] != expected {
			return ErrConflict
		}
		for _, o := range observations {
			_, seen := d.Reconciliations[o.ID]
			if d.IsArchivedObservation(o.ID) {
				seen = true
			}
			if err := recordObservation(d, o, at); err != nil {
				return err
			}
			if !seen && o.Continuation {
				reopenDeferredGoal(d, o, at)
			}
		}
		for _, o := range observations {
			if o.Kind == "relay-fetched" {
				key := "inbox:" + strings.TrimPrefix(o.Ref, "relay:")
				if old, ok := d.Reconciliations[key]; ok && old.State != "superseded" {
					old.State = "superseded"
					old.LeaseUntil = 0
					old.Generation++
					d.Reconciliations[key] = old
					changed(d, at, "inbox-fetched", o.MatterID, key, o.ID)
				}
			}
			if o.DriveProof != nil {
				attachDrive(d, o, at)
			}
		}
		if _, ok := d.ObservationCursors[source]; !ok || cursor != expected {
			d.ObservationCursors[source] = cursor
			changed(d, at, "observation-checkpoint", "", source, "")
		}
		return nil
	})
}

func ReconciliationQueue(d Database, now int64) []Reconciliation {
	out := []Reconciliation{}
	for _, q := range d.Reconciliations {
		if q.State == "recorded" || q.State == "superseded" || q.State == "assessed" || q.State == "conflict" || q.State == "deferred" && q.NextCheck > now {
			continue
		}
		out = append(out, q)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].ReceivedAt == out[j].ReceivedAt {
			return out[i].Observation.ID < out[j].Observation.ID
		}
		return out[i].ReceivedAt < out[j].ReceivedAt
	})
	return out
}

func (s *Store) ClaimObservation(id, owner string, at int64) (Reconciliation, error) {
	var out Reconciliation
	if owner == "" || len(owner) > 256 {
		return out, errors.New("verified assessor identity required")
	}
	err := s.transaction(func(d *Database) error {
		q, ok := d.Reconciliations[id]
		if !ok {
			return ErrNotFound
		}
		if q.State == "leased" && q.LeaseUntil > at {
			if q.Owner != owner {
				return ErrConflict
			}
			out = q
			return nil
		}
		if q.Observation.Kind == "goal-followup" {
			m, ok := d.Matters[q.Observation.MatterID]
			if !ok || q.Observation.ID != goalKey(m) || m.State == "completed" || m.State == "closed" || m.MergedInto != "" {
				return ErrConflict
			}
			q.GoalPremise = goalPremise(*d, m, at)
			cursor := d.ObservationCursors["events"]
			q.ReviewedEventCursor = &cursor
		} else if q.State == "assessed" {
			receipt := q.Observation.Kind == "relay-inbox" || q.Observation.Kind == "relay-fetched"
			if !receipt || replyDischarged(*d, strings.TrimPrefix(q.Observation.Ref, "relay:")) {
				return ErrConflict
			}
		} else if q.State == "recorded" || q.State == "superseded" || q.State == "conflict" || q.State == "deferred" && q.NextCheck > at {
			return ErrConflict
		}
		q.State = "leased"
		q.Owner = owner
		q.ClaimedAt = at
		q.Generation++
		q.LeaseUntil = at + 300
		d.Reconciliations[id] = q
		out = q
		changed(d, at, "observation-claimed", q.Observation.MatterID, id, owner)
		return nil
	})
	return out, err
}

func assess(d *Database, a Assessment, at int64) (AssessmentReceipt, error) {
	if old, ok := d.Assessments[a.ID]; ok {
		if reflect.DeepEqual(old.Assessment, a) {
			return old, nil
		}
		return AssessmentReceipt{}, ErrConflict
	}
	var receipt AssessmentReceipt
	if !validID(a.ID) {
		return receipt, errors.New("assessment receipt ID required")
	}
	if _, err := text(a.Reason, 32768); err != nil {
		return receipt, err
	}
	q, ok := d.Reconciliations[a.ObservationID]
	if !ok {
		return receipt, ErrNotFound
	}
	if q.State != "leased" || q.Owner != a.Owner || q.Generation != a.Generation || q.LeaseUntil <= at {
		return receipt, ErrConflict
	}
	triage := q.Observation.NeedsTriage()
	if !triage && q.Observation.MatterID != a.MatterID && CanonicalMatter(*d, q.Observation.MatterID) != a.MatterID {
		return receipt, ErrConflict
	}
	if triage {
		if err := validateTriageAssessment(a); err != nil {
			return receipt, err
		}
	} else if a.ReviewRef != "" || a.Decision == "handoff" {
		return receipt, errors.New("review_ref and handoff require an HQ triage observation")
	}
	var m Matter
	if a.MatterID != "" {
		if a.Revision == 0 {
			return receipt, ErrConflict
		}
		var err error
		m, err = getMatter(d, a.MatterID, a.Revision)
		if err != nil {
			return receipt, err
		}
	}
	if a.Responsibility != nil && a.Decision != "responsibility" {
		return receipt, errors.New("responsibility requires explicit responsibility decision")
	}
	if q.Observation.Kind == "goal-followup" && (q.Observation.ID != goalKey(m) || q.GoalPremise != goalPremise(*d, m, at)) {
		return receipt, ErrConflict
	}
	if q.Observation.Kind == "goal-followup" && (a.Decision == "noted" || a.Decision == "conflict") && goalOwed(GoalResponsibility(*d, m, at)) {
		return receipt, errors.New("goal still owes HQ a verified drive, real question, valid hold or explicit terminal assessment")
	}
	if a.ResumeRef != "" && a.Decision != "responsibility" {
		return receipt, errors.New("resume_ref requires responsibility decision")
	}
	receipt = AssessmentReceipt{Assessment: a, At: at, BeforeRevision: m.Revision, AfterRevision: m.Revision}
	switch a.Decision {
	case "handoff":
		var err error
		receipt.HandoffID, err = handoffTriage(d, q.Observation, m, at)
		if err != nil {
			return receipt, err
		}
		q.State = "assessed"
	case "responsibility":
		if q.Observation.Kind != "goal-followup" || a.Responsibility == nil || a.Revision == 0 {
			return receipt, ErrConflict
		}
		if old := m.Responsibility; old != nil && old.Hold != nil && (old.Hold.Kind == "paused" || old.Hold.Kind == "refused") && !sameHoldCore(old.Hold, a.Responsibility.Hold) {
			if _, e := text(a.ResumeRef, 2048); e != nil {
				return receipt, errors.New("explicit user resume citation required to change pause/refusal")
			}
		}
		if e := validateResponsibility(*d, m, *a.Responsibility, at); e != nil {
			return receipt, e
		}
		nextResp := *a.Responsibility
		if nextResp.Hold != nil && nextResp.Hold.Kind == "external" {
			h := *nextResp.Hold
			if old := m.Responsibility; old != nil && old.Hold != nil && old.Hold.Kind == "external" {
				h.Since = holdOriginTime(m, old.Hold)
				if h.Since <= 0 {
					h.Since = at
				}
				h.Extensions = old.Hold.Extensions
				if h.NextCheck > old.Hold.NextCheck {
					h.Extensions++
				}
			} else {
				h.Since = at
				h.Extensions = 0
			}
			nextResp.Hold = &h
		}
		m.Responsibility = &nextResp
		receipt.ReviewedEventCursor = q.ReviewedEventCursor
		q.State = "pending"
	case "no-followup":
		if triage {
			q.State = "assessed"
			break
		}
		if q.Observation.Kind != "relay-inbox" && q.Observation.Kind != "relay-fetched" {
			return receipt, errors.New("no-followup requires a reviewed inbox receipt")
		}
		for _, attempt := range d.IntentAttempts {
			if "relay:"+attempt.ReplyID == q.Observation.Ref {
				return receipt, errors.New("reconcile the receipt's bound intent before closing its matter")
			}
		}
		q.State = "assessed"
	case "noted":
		q.State = "assessed"
	case "conflict":
		q.State = "conflict"
	case "deferred":
		if a.NextCheck <= at {
			return receipt, errors.New("deferred assessment requires a future next_check")
		}
		q.State = "deferred"
		q.NextCheck = a.NextCheck
	case "transition":
		// Unassigned/old-version evidence can be acknowledged, but cannot mutate a
		// newer target. HQ can issue a separate explicit transition after rereading it.
		if a.MatterID == "" || q.Observation.MatterID != a.MatterID || q.Observation.MatterRevision != a.Revision || a.State == "" {
			return receipt, ErrConflict
		}
		if err := validateTransition(m, a.State, a.Revision); err != nil {
			return receipt, err
		}
		m.State = a.State
		closeTerminalExecutionParticipants(&m, at)
		m.Assessment = a.Reason
		q.State = "assessed"
	default:
		return receipt, errors.New("invalid assessment decision")
	}
	if a.Decision != "transition" && a.State != "" {
		return receipt, errors.New("state requires transition decision")
	}
	if a.Decision != "deferred" && a.NextCheck != 0 {
		return receipt, errors.New("next_check requires deferred decision")
	}
	changed(d, at, "assessment", a.MatterID, a.ID, a.Decision)
	if a.Decision == "transition" || a.Decision == "responsibility" {
		if a.Decision == "transition" {
			m.AssessmentAt = at
			m.AssessmentRevision = d.Revision
		}
		saveMatter(d, m, at)
		receipt.AfterRevision = d.Revision
	}
	q.LeaseUntil = 0
	q.ReceiptID = a.ID
	d.Reconciliations[a.ObservationID] = q
	receipt.QueueState = q.State
	d.Assessments[a.ID] = receipt
	if q.Observation.Kind == "goal-followup" || a.Decision == "transition" {
		syncGoal(d, d.Matters[m.ID], at)
		receipt.QueueState = d.Reconciliations[a.ObservationID].State
		d.Assessments[a.ID] = receipt
	}
	return receipt, nil
}

// Assess has no delivery adapter. A dry run uses the same validation on a
// private snapshot; the transaction is the only authority for a committed result.
func (s *Store) Assess(a Assessment, at int64, dryRun bool) (AssessmentReceipt, error) {
	if dryRun {
		d, err := s.Read()
		if err != nil {
			return AssessmentReceipt{}, err
		}
		return assess(&d, a, at)
	}
	var out AssessmentReceipt
	err := s.transaction(func(d *Database) error { var err error; out, err = assess(d, a, at); return err })
	return out, err
}

func validateTransition(m Matter, state string, revision uint64) error {
	if revision == 0 || revision != m.Revision {
		return ErrConflict
	}
	if !validState(state) {
		return errors.New("invalid matter state")
	}
	if m.UserInput != nil && state != "needs-input" {
		return errors.New("resolve the current question with clear-input and its revision before changing state")
	}
	return nil
}

// MatchObservation never uses pane/title. Legacy inclusive interval endpoints
// are intentionally ambiguous at a shared second, rather than guessed away.
func MatchObservation(d Database, c Conversation, at int64) (string, uint64) {
	ids := ObservationMatters(d, c, at)
	if len(ids) == 1 {
		return ids[0], d.Matters[ids[0]].Revision
	}
	return "", 0
}

// closeTerminalExecutionParticipants bounds active open-ended execution
// associations at the transition timestamp when a matter becomes completed or
// closed, preventing later events on a reused session from colliding with it.
func closeTerminalExecutionParticipants(m *Matter, at int64) {
	if m.State != "completed" && m.State != "closed" {
		return
	}
	for i := range m.Participants {
		a := &m.Participants[i]
		if a.Role == "execution" && a.RemovedAt == 0 && a.Until == 0 && at >= a.From {
			a.Until = at
		}
	}
}

// effectiveParticipantUntil returns an association's explicit Until boundary,
// or for legacy unclosed execution associations on already-terminal canonical
// matters, bounds the interval by the canonical matter's UpdatedAt timestamp.
func effectiveParticipantUntil(d Database, m Matter, a Association) int64 {
	if a.Until != 0 {
		return a.Until
	}
	canon := m
	if cm, ok := d.Matters[CanonicalMatter(d, m.ID)]; ok {
		canon = cm
	}
	if (canon.State == "completed" || canon.State == "closed") && canon.UpdatedAt > 0 && canon.UpdatedAt >= a.From {
		return canon.UpdatedAt
	}
	return 0
}

// ObservationMatters returns the canonical execution matches at the source
// event time. Overlapping associations cannot elect a matter by iteration order.
func ObservationMatters(d Database, c Conversation, at int64) []string {
	if c.Agent == "" || c.SessionID == "" {
		return nil
	}
	ids := map[string]bool{}
	for _, m := range d.Matters {
		for _, a := range m.Participants {
			until := effectiveParticipantUntil(d, m, a)
			if a.Role != "execution" || !a.Conversation.Same(c) || at < a.From || until != 0 && at > until || a.RemovedAt != 0 && at >= a.RemovedAt {
				continue
			}
			ids[CanonicalMatter(d, m.ID)] = true
		}
	}
	out := make([]string, 0, len(ids))
	for id := range ids {
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}

// ActivateObservations establishes one prospective boundary for all producers.
func (s *Store) ActivateObservations(sequence, at int64) error {
	return s.transaction(func(d *Database) error {
		if _, ok := d.ObservationCursors["events"]; ok {
			return nil
		}
		d.ObservationCursors["events"] = sequence
		d.ObservationCursors["relay-start"] = at
		changed(d, at, "observation-activated", "", "", "")
		return nil
	})
}
