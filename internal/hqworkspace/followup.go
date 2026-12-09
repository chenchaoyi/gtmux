package hqworkspace

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"

	"github.com/chenchaoyi/gtmux/internal/state"
)

// Responsibility is an explicit, reviewed next step. Citations never confer
// permissions. No scheduler in this package executes the recorded intent.
type Responsibility struct {
	ReviewRequired bool          `json:"review_required,omitempty"`
	StepID         string        `json:"step_id"`
	Action         string        `json:"action"`
	AuthorityRef   string        `json:"authority_ref"`
	Intent         *ActionIntent `json:"intent,omitempty"`
	Drive          *DriveRef     `json:"drive,omitempty"`
	Hold           *GoalHold     `json:"hold,omitempty"`
}

type ActionIntent struct {
	ID     string       `json:"id"`
	Ref    string       `json:"ref"` // exact task/message/native-goal identity
	Target Conversation `json:"target"`
	At     int64        `json:"at"`
}

type DriveRef struct {
	ObservationID string `json:"observation_id"`
}

// DriveProof is supplied by a source adapter, never synthesized from idle/working
// or an unstructured report. Ref and action bind receipts to one saved intent.
type DriveProof struct {
	Evidence  string `json:"evidence,omitempty"`
	StepID    string `json:"step_id"`
	ActionID  string `json:"action_id"`
	Ref       string `json:"ref"`
	State     string `json:"state"` // queued | received | progress | background | native
	NextCheck int64  `json:"next_check"`
}

const (
	// HoldAuditMaxExtensions flags an external hold for closure audit once HQ
	// has rolled next_check forward this many times without resolving it.
	HoldAuditMaxExtensions = 2
	// HoldAuditMaxAgeSeconds flags an external hold for closure audit once it
	// has persisted for 7 days.
	HoldAuditMaxAgeSeconds int64 = 7 * 24 * 3600
)

const (
	// Valid condition-driven GoalHold trigger kinds (docs/design/PROACTIVE-HQ.md Phase 3).
	HoldTriggerPaneDone   = "on_pane_done"
	HoldTriggerPRCI       = "on_pr_ci"
	HoldTriggerUserReturn = "on_user_return"
	HoldTriggerResourceOK = "on_resource_ok"
)

// ValidHoldTriggerKind reports whether kind is a supported conditional GoalHold trigger.
func ValidHoldTriggerKind(kind string) bool {
	switch kind {
	case HoldTriggerPaneDone, HoldTriggerPRCI, HoldTriggerUserReturn, HoldTriggerResourceOK:
		return true
	default:
		return false
	}
}

type GoalHold struct {
	Kind            string `json:"kind"` // paused | refused | external
	SourceRef       string `json:"source_ref"`
	Condition       string `json:"condition"`
	NextCheck       int64  `json:"next_check,omitempty"`
	Since           int64  `json:"since,omitempty"`
	Extensions      int    `json:"extensions,omitempty"`
	TriggerKind     string `json:"trigger_kind,omitempty"`     // on_pane_done | on_pr_ci | on_user_return | on_resource_ok
	TriggerTarget   string `json:"trigger_target,omitempty"`   // e.g. %pane, repo#pr, disk|battery
	TriggeredAt     int64  `json:"triggered_at,omitempty"`     // non-zero once condition fired
	TriggerEvidence string `json:"trigger_evidence,omitempty"` // deterministic evidence summary
}

type GoalStatus struct {
	FollowupID    string `json:"followup_id"`
	State         string `json:"state"` // verify | owes-hq | queued | driving | waiting-user | held | terminal
	Reason        string `json:"reason"`
	ObservationID string `json:"observation_id,omitempty"`
	NextCheck     int64  `json:"next_check,omitempty"`
	ClosureAudit  bool   `json:"closure_audit,omitempty"`
}

// IsHeld reports whether an open matter is currently parked under an explicit
// external wait, user pause, or user refusal rather than actively executing.
func IsHeld(m Matter) bool {
	return m.State == "open" && m.Responsibility != nil && m.Responsibility.Hold != nil
}

func holdOriginTime(m Matter, h *GoalHold) int64 {
	if h != nil && h.Since > 0 {
		return h.Since
	}
	if m.AssessmentAt > 0 {
		return m.AssessmentAt
	}
	if m.CreatedAt > 0 {
		return m.CreatedAt
	}
	return m.UpdatedAt
}

func holdNeedsClosureAudit(m Matter, h *GoalHold, now int64) bool {
	if h == nil || h.Kind != "external" {
		return false
	}
	if h.Extensions >= HoldAuditMaxExtensions {
		return true
	}
	since := holdOriginTime(m, h)
	return since > 0 && now > since && now-since >= HoldAuditMaxAgeSeconds
}

func sameHoldCore(a, b *GoalHold) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.Kind == b.Kind && a.SourceRef == b.SourceRef && a.Condition == b.Condition && a.NextCheck == b.NextCheck && a.TriggerKind == b.TriggerKind && a.TriggerTarget == b.TriggerTarget
}

func goalKey(m Matter) string {
	step, action, authority := "verify", "", ""
	if p := m.Responsibility; p != nil {
		step, action, authority = p.StepID, p.Action, p.AuthorityRef
	}
	b, _ := json.Marshal([]string{m.ID, step, action, authority})
	return fmt.Sprintf("goal-%x", sha256.Sum256(b))
}

func GoalFollowupID(m Matter) string { return goalKey(m) }

func GoalResponsibility(d Database, m Matter, now int64) (out GoalStatus) {
	defer func() {
		out.FollowupID = goalKey(m)
		if goalOwed(out) && out.ObservationID == "" {
			if o := pendingReply(d, m); o.ID != "" {
				out.ObservationID = o.ID
				out.Reason = o.Ref + " — " + o.Body + " " + out.Reason
			}
		}
	}()
	if m.MergedInto != "" || m.State == "completed" || m.State == "closed" {
		return GoalStatus{State: "terminal", Reason: "explicit terminal state"}
	}
	if q := m.UserInput; q != nil && m.State == "needs-input" && q.AnswerID == "" {
		return GoalStatus{State: "waiting-user", Reason: q.Prompt}
	}
	if m.State == "needs-input" && m.UserInput == nil {
		return GoalStatus{State: "verify", Reason: "HQ must clarify the legacy unstructured question"}
	}
	p := m.Responsibility
	if p == nil {
		return GoalStatus{State: "verify", Reason: "HQ must verify authority and next responsibility; legacy records do not authorize execution"}
	}
	if h := p.Hold; h != nil {
		if h.Kind == "paused" || h.Kind == "refused" {
			return GoalStatus{State: "held", Reason: h.Kind + ": " + h.Condition}
		}
		if h.Kind == "external" && h.TriggeredAt > 0 {
			reason := "condition trigger fired (" + h.TriggerKind + ")"
			if strings.TrimSpace(h.TriggerEvidence) != "" {
				reason += ": " + strings.TrimSpace(h.TriggerEvidence)
			}
			return GoalStatus{State: "owes-hq", Reason: reason, ClosureAudit: holdNeedsClosureAudit(m, h, now)}
		}
		if h.Kind == "external" && h.NextCheck > now {
			return GoalStatus{State: "held", Reason: h.Condition, NextCheck: h.NextCheck, ClosureAudit: holdNeedsClosureAudit(m, h, now)}
		}
		if holdNeedsClosureAudit(m, h, now) {
			return GoalStatus{State: "owes-hq", ClosureAudit: true, Reason: "external hold has persisted without change; audit for completion, superseding release, or batched user archive instead of extending again"}
		}
		return GoalStatus{State: "owes-hq", Reason: "HQ must recheck the external condition; elapsed time is not permission"}
	}
	if p.ReviewRequired {
		return GoalStatus{State: "verify", Reason: "restored responsibility requires explicit HQ review before any action"}
	}
	if m.UserInput != nil {
		return GoalStatus{State: "owes-hq", Reason: "HQ must verify the saved answer and clear the exact question"}
	}
	if p.Intent != nil && p.Drive == nil {
		if a := d.IntentAttempts[p.Intent.ID]; a.ReplyID != "" {
			return replyResponsibility(d, a, now)
		}
	}
	if p.Intent == nil || p.Drive == nil {
		return GoalStatus{State: "owes-hq", Reason: "next step has no verified drive; check existing intent before any delivery"}
	}
	if a, ok := d.IntentAttempts[p.Intent.ID]; ok && (a.State == "uncertain" || a.State == "submitting" || a.State == "held") && p.Drive.ObservationID == "drive-"+p.Intent.ID {
		return GoalStatus{State: "verify", Reason: "submission outcome is unknown; verify original receipts before any new action"}
	}
	q, ok := d.Reconciliations[p.Drive.ObservationID]
	o := q.Observation
	proof := o.DriveProof
	i := p.Intent
	if a := d.IntentAttempts[i.ID]; a.ReplyID != "" && !replyExecutionProof(o) {
		return replyResponsibility(d, a, now)
	}
	if fact := pendingReply(d, m); fact.ID != "" && !replyExecutionProof(o) {
		return GoalStatus{State: "owes-hq", Reason: fact.Ref + "; HQ must reconcile the existing receipt for step " + p.StepID + "; execution evidence is outstanding", ObservationID: fact.ID}
	}
	if !ok || !driveEvidenceMatches(d, m, o, now) {
		return GoalStatus{State: "verify", Reason: "drive evidence does not cover this step, action and exact conversation"}
	}
	current, _ := MatchObservation(d, i.Target, now)
	if current != m.ID {
		return GoalStatus{State: "verify", Reason: "drive membership or interval is unavailable or ambiguous"}
	}
	if proof.NextCheck <= now {
		return GoalStatus{State: "verify", Reason: "drive check is due; missing probes never authorize replay", ObservationID: o.ID}
	}
	switch proof.State {
	case "queued":
		return GoalStatus{State: "queued", Reason: "reliably queued, awaiting receipt; do not resend", ObservationID: o.ID, NextCheck: proof.NextCheck}
	case "received", "progress", "background", "native":
		return GoalStatus{State: "driving", Reason: "verified " + proof.State + " receipt for this step", ObservationID: o.ID, NextCheck: proof.NextCheck}
	}
	return GoalStatus{State: "verify", Reason: "unknown drive verdict"}
}

// Historical attribution is independent of today's probe deadline and membership.
// A late report can prove this action happened without proving it is still active.
func driveEvidenceMatches(d Database, m Matter, o Observation, now int64) bool {
	p := m.Responsibility
	proof := o.DriveProof
	if p == nil || p.Intent == nil || proof == nil {
		return false
	}
	i := p.Intent
	if proof.StepID != p.StepID || proof.ActionID != i.ID || proof.Ref != i.Ref || !o.Conversation.Same(i.Target) || CanonicalMatter(d, o.MatterID) != m.ID || o.OccurredAt < i.At || o.OccurredAt > now || proof.NextCheck <= o.OccurredAt {
		return false
	}
	switch proof.State {
	case "queued", "received", "progress", "background", "native":
	default:
		return false
	}
	id, _ := MatchObservation(d, o.Conversation, o.OccurredAt)
	return id == m.ID
}

func goalOwed(g GoalStatus) bool { return g.State == "verify" || g.State == "owes-hq" }

func validateResponsibility(d Database, m Matter, p Responsibility, now int64) error {
	if !validID(p.StepID) {
		return errors.New("stable step_id required")
	}
	for _, v := range []string{p.Action, p.AuthorityRef} {
		if _, e := text(v, 2048); e != nil {
			return e
		}
	}
	if p.Hold != nil && (p.Intent != nil || p.Drive != nil) {
		return errors.New("hold and drive intent are mutually exclusive")
	}
	if i := p.Intent; i != nil {
		if !validID(i.ID) || i.Target.Agent == "" || i.Target.SessionID == "" || i.At <= 0 || i.At > now {
			return errors.New("intent needs stable action ID, exact target and timestamp")
		}
		if _, e := text(i.Ref, 2048); e != nil {
			return e
		}
		id, _ := MatchObservation(d, i.Target, now)
		if id != m.ID {
			return errors.New("intent target is not unambiguously associated with this matter")
		}
	}
	if p.Drive != nil && p.Intent == nil {
		return errors.New("drive requires a previously saved intent")
	}
	old := m.Responsibility
	if p.Intent != nil {
		if old != nil && old.Intent != nil && old.Intent.ID != p.Intent.ID && !goalOwed(GoalResponsibility(d, m, now)) {
			return errors.New("existing queued or running intent must be reconciled before replacing it")
		}
		if attempt, ok := d.IntentAttempts[p.Intent.ID]; ok && (attempt.MatterID != m.ID || attempt.StepID != p.StepID || !reflect.DeepEqual(attempt.Intent, *p.Intent)) {
			return ErrConflict
		}
		// An action ID remains immutable even across step revisions and failed sends.
		for _, r := range d.Assessments {
			if x := r.Assessment.Responsibility; x != nil && x.Intent != nil && CanonicalMatter(d, r.Assessment.MatterID) == m.ID && x.StepID == p.StepID && x.AuthorityRef == p.AuthorityRef && x.Intent.ID != p.Intent.ID && d.IntentAttempts[x.Intent.ID].ReplyID != "" {
				return errors.New("this authorized step already has a reply continuation; verify its original receipt")
			}
			if x := r.Assessment.Responsibility; CanonicalMatter(d, r.Assessment.MatterID) == m.ID && sameIntentWork(x, &p) && x.Intent.ID != p.Intent.ID {
				return errors.New("this work already has a saved action identity; a new step label does not authorize replay")
			}
			if x := r.Assessment.Responsibility; r.Assessment.MatterID == m.ID && x != nil && x.Intent != nil && x.StepID == p.StepID && x.Action == p.Action && x.AuthorityRef == p.AuthorityRef && x.Intent.ID != p.Intent.ID {
				return errors.New("the material step already has a saved action ID; verify its original outcome instead of replacing it")
			}
			if x := r.Assessment.Responsibility; x != nil && x.Intent != nil && x.Intent.ID == p.Intent.ID && (!reflect.DeepEqual(x.Intent, p.Intent) || x.StepID != p.StepID || x.Action != p.Action || x.AuthorityRef != p.AuthorityRef) {
				return ErrConflict
			}
		}
	}
	if p.Drive != nil {
		if old == nil || old.Intent == nil || !reflect.DeepEqual(old.Intent, p.Intent) || old.StepID != p.StepID || old.Action != p.Action || old.AuthorityRef != p.AuthorityRef {
			return errors.New("save intent before attaching a receipt")
		}
		candidate := m
		candidate.Responsibility = &p
		g := GoalResponsibility(d, candidate, now)
		if g.State != "queued" && g.State != "driving" {
			return errors.New(g.Reason)
		}
	}
	if h := p.Hold; h != nil {
		if h.Kind != "paused" && h.Kind != "refused" && h.Kind != "external" {
			return errors.New("invalid hold kind")
		}
		for _, v := range []string{h.SourceRef, h.Condition} {
			if _, e := text(v, 2048); e != nil {
				return e
			}
		}
		if h.Kind == "external" && h.NextCheck <= now {
			return errors.New("external hold requires a future condition check")
		}
		if h.Kind != "external" && h.NextCheck != 0 {
			return errors.New("user pause/refusal cannot expire")
		}
		if h.TriggerKind != "" {
			if h.Kind != "external" {
				return errors.New("condition triggers are only allowed on external holds")
			}
			if !ValidHoldTriggerKind(h.TriggerKind) {
				return fmt.Errorf("invalid hold trigger_kind %q", h.TriggerKind)
			}
		}
	}
	return nil
}

const scanCursorFileName = "scan-cursor.json"

type scanCursorState struct {
	GoalScanAfter string `json:"goal_scan_after,omitempty"`
	UpdatedAt     int64  `json:"updated_at,omitempty"`
}

func scanCursorPath(workspaceDir string) string {
	return filepath.Join(workspaceDir, RuntimeDirName, scanCursorFileName)
}

func readScanCursor(workspaceDir string) (string, bool) {
	b, err := os.ReadFile(scanCursorPath(workspaceDir))
	if err != nil {
		return "", false
	}
	var st scanCursorState
	if json.Unmarshal(b, &st) != nil {
		return "", false
	}
	return st.GoalScanAfter, true
}

func writeScanCursor(workspaceDir, cursor string, now int64) error {
	dir := filepath.Join(workspaceDir, RuntimeDirName)
	if err := state.MkdirAll(dir, 0700); err != nil {
		return err
	}
	b, err := json.Marshal(scanCursorState{GoalScanAfter: cursor, UpdatedAt: now})
	if err != nil {
		return err
	}
	f, err := state.CreateTemp(dir, ".scan-cursor-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	if err := f.Chmod(0600); err != nil {
		return err
	}
	if _, err := f.Write(b); err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), scanCursorPath(workspaceDir))
}

func buildGoalFollowupIndex(d Database) map[string][]string {
	idx := make(map[string][]string)
	for id, q := range d.Reconciliations {
		if q.Observation.Kind == "goal-followup" && q.State != "superseded" {
			idx[q.Observation.MatterID] = append(idx[q.Observation.MatterID], id)
		}
	}
	return idx
}

func selectGoalScanBatch(d Database, after string, limit int) (batch []string, nextCursor string) {
	if len(d.Matters) == 0 {
		return nil, ""
	}
	ids := make([]string, 0, len(d.Matters))
	for id := range d.Matters {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	start := sort.SearchStrings(ids, after)
	for start < len(ids) && ids[start] <= after {
		start++
	}
	if start == len(ids) {
		start = 0
	}
	end := min(start+limit, len(ids))
	if end < len(ids) && end > start {
		nextCursor = ids[end-1]
	}
	return ids[start:end], nextCursor
}

func syncGoalNeedsMutation(d Database, m Matter, now int64, byMatter map[string][]string) bool {
	key := goalKey(m)
	g := GoalResponsibility(d, m, now)
	for _, id := range byMatter[m.ID] {
		if id != key {
			return true
		}
	}
	q, exists := d.Reconciliations[key]
	if !exists {
		return g.State != "terminal"
	}
	if q.State == "leased" && q.LeaseUntil > now {
		return q.GoalPremise != goalPremise(d, m, now)
	}
	if !goalOwed(g) {
		return q.State != "assessed"
	}
	return q.State == "assessed" || q.State == "conflict" || q.State == "superseded"
}

// ScanGoals resumes a bounded persistent sweep even when there are no new events.
// It only records HQ debt. It cannot send, spawn, answer a question or resume work.
// When no scanned matter needs a state change, only runtime/scan-cursor.json
// advances, avoiding full-snapshot rewrites and audit change noise.
func (s *Store) ScanGoals(now int64, limit int) error {
	if limit < 1 || limit > 64 {
		limit = 64
	}
	cached, exists, err := s.readCached()
	if err != nil {
		return err
	}
	if !exists || len(cached.Matters) == 0 {
		return nil
	}
	after, hasRuntimeCursor := readScanCursor(s.dir)
	if !hasRuntimeCursor {
		after = cached.GoalScanAfter
	}
	batch, cursor := selectGoalScanBatch(cached, after, limit)
	byMatter := buildGoalFollowupIndex(cached)
	needsWrite := false
	for _, id := range batch {
		if syncGoalNeedsMutation(cached, cached.Matters[id], now, byMatter) {
			needsWrite = true
			break
		}
	}
	if !needsWrite {
		if !hasRuntimeCursor || cursor != after {
			return writeScanCursor(s.dir, cursor, now)
		}
		return nil
	}
	var committedCursor string
	err = s.transaction(func(d *Database) error {
		curAfter, ok := readScanCursor(s.dir)
		if !ok {
			curAfter = d.GoalScanAfter
		}
		txBatch, txCursor := selectGoalScanBatch(*d, curAfter, limit)
		committedCursor = txCursor
		txIdx := buildGoalFollowupIndex(*d)
		for _, id := range txBatch {
			syncGoalIndexed(d, d.Matters[id], now, txIdx)
		}
		d.GoalScanAfter = txCursor
		return nil
	})
	if err != nil {
		return err
	}
	return writeScanCursor(s.dir, committedCursor, now)
}

func syncGoal(d *Database, m Matter, now int64) {
	syncGoalIndexed(d, m, now, nil)
}

func syncGoalIndexed(d *Database, m Matter, now int64, byMatter map[string][]string) {
	key := goalKey(m)
	g := GoalResponsibility(*d, m, now)
	if byMatter != nil {
		for _, id := range byMatter[m.ID] {
			if id == key {
				continue
			}
			q, ok := d.Reconciliations[id]
			if !ok || q.Observation.Kind != "goal-followup" || q.Observation.MatterID != m.ID || q.State == "superseded" {
				continue
			}
			q.State = "superseded"
			q.LeaseUntil = 0
			q.Generation++
			d.Reconciliations[id] = q
			changed(d, now, "goal-superseded", m.ID, id, key)
		}
	} else {
		for id, q := range d.Reconciliations {
			if q.Observation.Kind != "goal-followup" || q.Observation.MatterID != m.ID || id == key || q.State == "superseded" {
				continue
			}
			q.State = "superseded"
			q.LeaseUntil = 0
			q.Generation++
			d.Reconciliations[id] = q
			changed(d, now, "goal-superseded", m.ID, id, key)
		}
	}
	q, exists := d.Reconciliations[key]
	if !exists {
		if g.State == "terminal" {
			return
		}
		_ = recordObservation(d, Observation{ID: key, Kind: "goal-followup", MatterID: m.ID, MatterRevision: m.Revision, Ref: "matter:" + m.ID, Body: "HQ must verify the current next responsibility; observation acknowledgement is not goal execution.", OccurredAt: now}, now)
		if !goalOwed(g) {
			q := d.Reconciliations[key]
			q.State = "assessed"
			d.Reconciliations[key] = q
		}
		return
	}
	if q.State == "leased" && q.LeaseUntil > now {
		if q.GoalPremise == goalPremise(*d, m, now) {
			return
		}
		q.State = "pending"
		if !goalOwed(g) {
			q.State = "assessed"
		}
		q.LeaseUntil = 0
		q.Generation++
		q.GoalPremise = ""
		d.Reconciliations[key] = q
		changed(d, now, "goal-premise-changed", m.ID, key, g.State)
		return
	}
	if !goalOwed(g) {
		if q.State != "assessed" {
			q.State = "assessed"
			q.LeaseUntil = 0
			q.Generation++
			d.Reconciliations[key] = q
			changed(d, now, "goal-covered", m.ID, key, g.State)
		}
	} else if q.State == "assessed" || q.State == "conflict" || q.State == "superseded" {
		q.State = "pending"
		q.LeaseUntil = 0
		q.Generation++
		d.Reconciliations[key] = q
		changed(d, now, "goal-uncovered", m.ID, key, g.State)
	}
}

// RemindGoals coalesces goal reminders across process restarts. A reminder is
// never action coverage; repeated misses are explicitly HQ coordination debt.
func (s *Store) RemindGoals(now int64) (count int, repeated bool, err error) {
	cached, exists, err := s.readCached()
	if err != nil {
		return 0, false, err
	}
	if !exists {
		return 0, false, nil
	}
	due := false
	for _, q := range ReconciliationQueue(cached, now) {
		if q.Observation.Kind != "goal-followup" {
			continue
		}
		m, ok := cached.Matters[q.Observation.MatterID]
		if ok && goalOwed(GoalResponsibility(cached, m, now)) && (q.ReminderAt == 0 || now >= q.ReminderAt+300) {
			due = true
			break
		}
	}
	if !due {
		return 0, false, nil
	}
	err = s.transaction(func(d *Database) error {
		for _, q := range ReconciliationQueue(*d, now) {
			if q.Observation.Kind != "goal-followup" {
				continue
			}
			m, ok := d.Matters[q.Observation.MatterID]
			if !ok || !goalOwed(GoalResponsibility(*d, m, now)) || q.ReminderAt != 0 && now < q.ReminderAt+300 {
				continue
			}
			q.ReminderAt = now
			q.ReminderCount++
			count++
			repeated = repeated || q.ReminderCount >= 3
			d.Reconciliations[q.Observation.ID] = q
			changed(d, now, "goal-reminder", m.ID, q.Observation.ID, "HQ coordination remains due")
		}
		return nil
	})
	return
}

// Step labels, citation wording and pane hints do not change the physical work.
// The work reference plus the normalized instruction bind a recovery to
// its original action; business changes still need an explicit new instruction.
func sameIntentWork(a, b *Responsibility) bool {
	return a != nil && b != nil && a.Intent != nil && b.Intent != nil && strings.TrimSpace(a.Intent.Ref) == strings.TrimSpace(b.Intent.Ref) && strings.Join(strings.Fields(a.Action), " ") == strings.Join(strings.Fields(b.Action), " ")
}

// A claim snapshots only action/hold/question/coverage facts. Routine scans and
// observation reads do not renew or revoke it; time matters only when coverage
// actually expires. Matter revision independently fences all explicit edits.
func goalPremise(d Database, m Matter, now int64) string {
	b, _ := json.Marshal(struct {
		State          string
		Responsibility *Responsibility
		Question       *UserInput
		Coverage       GoalStatus
	}{m.State, m.Responsibility, m.UserInput, GoalResponsibility(d, m, now)})
	return fmt.Sprintf("%x", sha256.Sum256(b))
}

// EvaluateHoldTriggers evaluates condition-driven external holds against eval.
// Strictly zero-write-when-idle: reads the cached snapshot first and only opens
// a write transaction if at least one active external hold actually fires.
func (s *Store) EvaluateHoldTriggers(now int64, eval func(m Matter, h GoalHold) (fired bool, evidence string)) (int, error) {
	if eval == nil {
		return 0, nil
	}
	cached, exists, err := s.readCached()
	if err != nil || !exists {
		return 0, err
	}
	type hit struct {
		matterID string
		evidence string
	}
	var hits []hit
	for _, m := range cached.Matters {
		if m.State != "open" || m.MergedInto != "" || m.Responsibility == nil || m.Responsibility.Hold == nil {
			continue
		}
		h := m.Responsibility.Hold
		if h.Kind != "external" || h.TriggerKind == "" || h.TriggeredAt > 0 {
			continue
		}
		if fired, ev := eval(m, *h); fired {
			hits = append(hits, hit{matterID: m.ID, evidence: strings.TrimSpace(ev)})
		}
	}
	if len(hits) == 0 {
		return 0, nil
	}
	firedCount := 0
	err = s.transaction(func(d *Database) error {
		for _, item := range hits {
			m, ok := d.Matters[item.matterID]
			if !ok || m.State != "open" || m.Responsibility == nil || m.Responsibility.Hold == nil {
				continue
			}
			h := *m.Responsibility.Hold
			if h.Kind != "external" || h.TriggerKind == "" || h.TriggeredAt > 0 {
				continue
			}
			h.TriggeredAt = now
			h.TriggerEvidence = item.evidence
			r := *m.Responsibility
			r.Hold = &h
			m.Responsibility = &r
			m.UpdatedAt = now
			m.Revision++
			d.Matters[item.matterID] = m
			d.Revision++
			changed(d, now, "hold-trigger-fired", m.ID, h.TriggerKind, item.evidence)
			firedCount++
		}
		return nil
	})
	if err == nil && firedCount > 0 {
		_ = RequestGoalCheck(filepath.Dir(s.dir))
	}
	return firedCount, err
}
