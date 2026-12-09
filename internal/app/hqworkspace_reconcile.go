package app

import (
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/chenchaoyi/gtmux/internal/agents"
	"github.com/chenchaoyi/gtmux/internal/conversation"
	"github.com/chenchaoyi/gtmux/internal/diag"
	"github.com/chenchaoyi/gtmux/internal/events"
	"github.com/chenchaoyi/gtmux/internal/hqnudge"
	"github.com/chenchaoyi/gtmux/internal/hqpane"
	"github.com/chenchaoyi/gtmux/internal/hqwake"
	"github.com/chenchaoyi/gtmux/internal/hqworkspace"
	"github.com/chenchaoyi/gtmux/internal/relay"
	"github.com/chenchaoyi/gtmux/internal/resume"
	"github.com/chenchaoyi/gtmux/internal/sessionpolicy"
	"github.com/chenchaoyi/gtmux/internal/state"
)

var workspaceAssessmentOwner = func() string {
	c, ok := currentCaller()
	if !ok {
		return ""
	}
	sid := c.ThreadID
	if sid == "" && c.Pane != "" {
		sid = state.ReadMarker(state.ActivePath(c.Pane))
	}
	if sid == "" {
		return ""
	}
	return c.Agent + ":" + c.HomeID + ":" + sid
}

// These adapters are replaceable by synthetic sources in component tests.
var workspaceReadEvents = events.ReadSince
var workspaceEventSequence = events.CurrentSeq
var workspaceRelayRecords = relay.List
var workspaceObserveEvent = sessionpolicy.ObserveEvent
var workspaceReconcileWake = enqueueWorkspaceReconciliationWake

func enqueueWorkspaceReconciliationWake(line string) {
	key := "workspace-reconciliation"
	if strings.Contains(line, workspaceContinuationWake) {
		key = "workspace-continuation"
	}
	hqnudge.EnqueueKeyed(key, line)
}

const (
	workspaceEmptyCheckpointMaxSkip     = 400
	workspaceEmptyCheckpointIntervalSec = 15 * 60
)

type workspaceEventSkipEntry struct {
	cursor           int64
	skippedThrough   int64
	lastCheckpointAt int64
}

var (
	workspaceEventSkipMu sync.Mutex
	workspaceEventSkip   = map[string]workspaceEventSkipEntry{}
)

func workspaceShouldDeferEmptyCheckpoint(dir string, cursor, last, now int64) bool {
	if last <= cursor {
		return true
	}
	key := filepath.Clean(dir)
	workspaceEventSkipMu.Lock()
	defer workspaceEventSkipMu.Unlock()
	if len(workspaceEventSkip) >= 32 {
		workspaceEventSkip = map[string]workspaceEventSkipEntry{}
	}
	st, ok := workspaceEventSkip[key]
	if !ok || st.cursor != cursor || now < st.lastCheckpointAt {
		workspaceEventSkip[key] = workspaceEventSkipEntry{
			cursor:           cursor,
			skippedThrough:   last,
			lastCheckpointAt: now,
		}
		return last-cursor < workspaceEmptyCheckpointMaxSkip
	}
	if last-cursor >= workspaceEmptyCheckpointMaxSkip || now-st.lastCheckpointAt >= workspaceEmptyCheckpointIntervalSec {
		return false
	}
	st.skippedThrough = last
	workspaceEventSkip[key] = st
	return true
}

func workspaceRecordCommittedCheckpoint(dir string, cursor, now int64) {
	key := filepath.Clean(dir)
	workspaceEventSkipMu.Lock()
	workspaceEventSkip[key] = workspaceEventSkipEntry{
		cursor:           cursor,
		skippedThrough:   cursor,
		lastCheckpointAt: now,
	}
	workspaceEventSkipMu.Unlock()
}

func workspaceReadFromCursor(dir string, cursor int64) int64 {
	key := filepath.Clean(dir)
	workspaceEventSkipMu.Lock()
	st, ok := workspaceEventSkip[key]
	workspaceEventSkipMu.Unlock()
	if ok && st.cursor == cursor && st.skippedThrough > cursor {
		return st.skippedThrough
	}
	return cursor
}

func ingestWorkspaceObservations(s *hqworkspace.Store, now int64) error {
	d, err := s.Read()
	if err != nil {
		return err
	}
	attentionStart := d.ObservationCursors[workspaceRelayAttentionCursor]
	if attentionStart == 0 {
		if err := s.Ingest(workspaceRelayAttentionCursor, 0, now, nil, now); err != nil {
			return err
		}
		attentionStart = now
	}
	cursor, initialized := d.ObservationCursors["events"]
	if !initialized {
		// Prospective activation: no historical bulk reconciliation on upgrade.
		return s.ActivateObservations(workspaceEventSequence(), now)
	}
	realEvents := reflect.ValueOf(workspaceReadEvents).Pointer() == reflect.ValueOf(events.ReadSince).Pointer()
	readCursor := cursor
	if realEvents {
		if skipped := workspaceReadFromCursor(s.Dir(), cursor); skipped > readCursor && workspaceEventSequence() >= skipped {
			readCursor = skipped
		}
	}
	var rows []events.Record
	var gap bool
	if !(readCursor > 0 && realEvents && readCursor == workspaceEventSequence()) {
		rows, gap = workspaceReadEvents(readCursor)
	}
	last := readCursor
	observations := []hqworkspace.Observation{}
	sawLifecycleEvent := false
	var scope []resume.Located
	var senders map[int64]string
	senderScan := false
	for i, r := range rows {
		if i >= 500 {
			break
		}
		if r.Seq > last {
			last = r.Seq
		}
		if r.Event != "Stop" && r.Event != "StopFailure" && r.Event != "UserPromptSubmit" {
			continue
		}
		if r.Event == "UserPromptSubmit" && r.Origin != events.OriginInstruction {
			continue
		}
		sawLifecycleEvent = true
		if !workspaceObserveEvent(r.Pane, r.Agent, r.AgentSession, r.Client, r.Ts, r.HomeID) {
			continue
		}
		agent := agents.KeyForLabel(r.Agent)
		if agent == "" {
			agent = r.Agent
		}
		c := hqworkspace.Conversation{Agent: agent, HomeID: r.HomeID, SessionID: r.AgentSession}
		matches := hqworkspace.ObservationMatters(d, c, r.Ts)
		kind, matter, body := r.Event, "", r.Summary
		if len(matches) == 1 {
			matter = matches[0]
		} else if workspaceTriageSource(r, c) {
			if r.Event == "UserPromptSubmit" {
				if !senderScan {
					senders = events.AuthorOf(rows)
					senderScan = true
				}
				if senders[r.Seq] != "" || (r.Actor != "" && r.Actor != "user") {
					continue
				}
			}
			if scope == nil && r.TerminalRole == "" {
				scope = readWorkspaceTriageScope()
			}
			if workspaceTriageSupervisor(r, c, scope) {
				continue
			}
			c.Pane = r.Pane // historical context only; the tuple is the identity
			if r.Pane == "" {
				body = "" // consent-gated native content stays in the original source
			}
			kind = "triage-unassigned:" + kind
			if len(matches) > 1 {
				kind = "triage-ambiguous:" + r.Event
			}
		} else if !workspaceHasConversation(d, c) {
			continue
		}
		// The event time identifies execution membership, not a goal revision
		// or user authorization. Neither is supplied by the journal.
		observations = append(observations, hqworkspace.Observation{RecordingPolicy: r.RecordingPolicy, Continuation: matter != "" && (r.Event == "Stop" || r.Event == "StopFailure"), ID: "event-" + strconv.FormatInt(r.Seq, 10), Kind: kind, MatterID: matter, Body: body, Ref: fmt.Sprintf("events:%d", r.Seq), Conversation: c, OccurredAt: r.Ts})
	}
	if gap || workspaceEventSequence() < cursor {
		observations = append(observations, hqworkspace.Observation{ID: fmt.Sprintf("event-gap-%d-%d", cursor, last), Kind: "source-gap", Ref: fmt.Sprintf("events after %d through %d", cursor, last)})
		// A sequence sampled after an empty scan may include a concurrent
		// append that this read never returned. Preserve the cursor until an
		// actual processed row supplies a safe checkpoint, including on gaps.
	}
	if len(observations) > 0 || sawLifecycleEvent || !workspaceShouldDeferEmptyCheckpoint(s.Dir(), cursor, last, now) {
		if err = s.Ingest("events", cursor, last, observations, now); err != nil {
			return err
		}
		workspaceRecordCommittedCheckpoint(s.Dir(), last, now)
	}
	// Relay is itself a durable source. Its receipt may be read/closed separately;
	// workspace assessment never grants authority to reply or execute its request.
	start := d.ObservationCursors["relay-start"]
	if start == 0 {
		return s.Ingest("relay-start", 0, now, nil, now)
	}
	var facts []hqworkspace.Observation
	for _, r := range workspaceRelayRecords() {
		inbox := eligibleWorkspaceReply(r)
		if r.CreatedAt < start && !(inbox && (r.ReplyAt >= start || r.FetchedAt >= start)) {
			continue
		}
		c := hqworkspace.Conversation{Agent: r.Agent, HomeID: r.HomeID, SessionID: r.ThreadID}
		reqID := "relay-" + r.ID
		request, seen := d.Reconciliations[reqID]
		archivedReq := !seen && d.IsArchivedObservation(reqID)
		o := request.Observation
		if archivedReq {
			// Request was already settled and archived; preserve conversation/ref
			// only so any brand-new later reply stage can still be checked.
			o = hqworkspace.Observation{ID: reqID, Ref: "relay:" + r.ID, Conversation: c}
		} else if !seen {
			matter, _ := hqworkspace.MatchObservation(d, c, r.CreatedAt)
			o = hqworkspace.Observation{ID: reqID, Kind: "relay-" + r.Kind, MatterID: matter, Body: r.Body, Ref: "relay:" + r.ID, Conversation: c, OccurredAt: r.CreatedAt}
			if r.Kind == "report" && r.For != "user" {
				o.DriveProof = workspaceRelayDriveProof(r.Body, matter)
				o.Continuation = matter != "" && o.DriveProof == nil
				o.RelayAttention = r.CreatedAt > attentionStart && o.DriveProof == nil && workspaceManagedRelayAttention(r)
			}
			facts = append(facts, o)
		}
		if r.ReplyAt <= 0 || r.ReplyAt > now || !o.Conversation.Same(c) {
			continue
		}
		// Stage IDs cannot collide with request IDs. Never copy the reply body.
		stage := func(prefix, kind, body string, when int64) {
			id := prefix + ":" + r.ID
			if _, exists := d.Reconciliations[id]; !exists && !d.IsArchivedObservation(id) {
				facts = append(facts, hqworkspace.Observation{ID: id, Kind: kind, MatterID: o.MatterID, Conversation: c, Ref: o.Ref, Body: body, OccurredAt: when})
			}
		}
		if !inbox {
			if r.State == "replied" && r.Agent == "codex" && (r.ReplyAttempt != "" || r.Delivered) {
				stage("legacy-reply", "relay-legacy-delivery", "Historical reply delivery record. Inspect the original transport receipt; no continuation is eligible.", r.ReplyAt)
			}
			continue
		}
		stage("inbox", "relay-inbox", "Reply entered the source inbox. HQ must check fetch and next responsibility.", r.ReplyAt)
		if n := r.Notice; n != nil && n.At >= r.ReplyAt && n.At <= now {
			switch n.State {
			case "submitting", "accepted", "unconfirmed":
				stage("notice-"+n.State, "relay-notice", "Short active-turn inbox hint: "+n.State, n.At)
			}
		}
		if r.FetchedAt >= r.ReplyAt && r.FetchedAt <= now {
			stage("fetched", "relay-fetched", "Source fetched the reply. HQ must check execution evidence for the authorized step.", r.FetchedAt)
		}
	}
	if len(facts) > 0 {
		return s.Ingest("relay-start", start, start, facts, now)
	}
	return nil
}

// A captured managed terminal identity is evidence even if its original
// pane later disappears. Pane-less rows require explicit consent for this home.
func workspaceTriageSource(r events.Record, c hqworkspace.Conversation) bool {
	if r.Seq <= 0 || r.Ts <= 0 || c.SessionID == "" {
		return false
	}
	if _, ok := agents.For(c.Agent); !ok {
		return false
	}
	if r.Pane != "" {
		// Incomplete terminal rows cannot prove management. Do not resolve
		// a provider home until the recorded terminal identity qualifies.
		return strings.HasPrefix(r.Pane, "%") && r.Session != "" && c.HomeID == conversation.HomeID(c.Agent)
	}
	return workspaceTriageFollowed(c, r.Ts)
}

func workspaceTriageFollowed(c hqworkspace.Conversation, at int64) bool {
	if c.HomeID == "" || c.HomeID != conversation.HomeID(c.Agent) {
		return false
	}
	follow := sessionpolicy.GetFor(c.Agent, c.SessionID)
	return follow.HQ && follow.FollowSince > 0 && at >= follow.FollowSince
}

func readWorkspaceTriageScope() []resume.Located {
	// This is a fallback for events that predate capture-time role metadata.
	out := []resume.Located{}
	for _, r := range resume.AllLocated() {
		if r.SessionID != "" && r.UpdatedAt > 0 && hqpane.SameDir(r.Cwd, state.HQHome()) {
			out = append(out, r)
		}
	}
	return out
}

func workspaceTriageSupervisor(r events.Record, c hqworkspace.Conversation, legacy []resume.Located) bool {
	if r.TerminalRole != "" {
		return r.TerminalRole == events.TerminalRoleHQ
	}
	for _, saved := range legacy {
		// A later role cannot explain an older event. For terminal events,
		// the captured session must also match the durable location.
		if saved.UpdatedAt > r.Ts || saved.Agent != c.Agent || saved.HomeID != c.HomeID || saved.SessionID != c.SessionID {
			continue
		}
		if r.Pane == "" || strings.HasPrefix(saved.Loc, r.Session+":") {
			return true
		}
	}
	return false
}

func workspaceHasConversation(d hqworkspace.Database, c hqworkspace.Conversation) bool {
	if c.Agent == "" || c.SessionID == "" {
		return false
	}
	for _, m := range d.Matters {
		for _, a := range m.Participants {
			if a.Conversation.Agent == c.Agent && a.Conversation.SessionID == c.SessionID {
				return true
			}
		}
	}
	return false
}

// Called by serve's periodic loop, separately from instruction delivery. Restart
// resumes the durable cursor and expired leases; a wake is not an assessment.
var workspaceReconciliationRunner workspaceRunner
var workspaceReconciliationNext int64
var workspaceReconciliationWakeAt int64
var workspaceGoalCheckStamp int64
var workspaceReconciliationNow = func() int64 { return time.Now().Unix() }

const workspaceReconciliationInterval = 30

func scheduleWorkspaceReconciliation() {
	if workspaceReconciliationRunner.running.Load() {
		return // Leave a marker received during the current scan for the next tick.
	}
	now := workspaceReconciliationNow()
	stamp := hqworkspace.GoalCheckStamp(state.HQHome())
	if now < workspaceReconciliationNext && stamp <= workspaceGoalCheckStamp {
		return
	}
	workspaceReconciliationNext = now + workspaceReconciliationInterval
	workspaceGoalCheckStamp = stamp
	workspaceReconciliationRunner.start(func() {
		s, err := workspaceForReconciliation(workspaceStore(), now)
		if err != nil {
			diag.ReportStoreFailure("hq-workspace-attention", err)
			return
		}
		if err := ingestWorkspaceObservations(s, now); err != nil {
			diag.ReportStoreFailure("hq-reconciliation", err)
			return
		}
		checkedAt := workspaceReconciliationNow()
		// Ingestion may cross a second boundary. Schedule the next scan on
		// the same clock sample used to record the reminder's retry deadline.
		workspaceReconciliationNext = checkedAt + workspaceReconciliationInterval
		next, err := notifyWorkspaceReconciliation(s, checkedAt, workspaceReconciliationWakeAt)
		if err != nil {
			diag.ReportStoreFailure("hq-reconciliation", err)
			return
		}
		workspaceReconciliationWakeAt = next
		if err := pumpWorkspaceReplies(s, time.Now().Unix()); err != nil {
			diag.ReportStoreFailure("hq-reply-continuation", err)
		}
	})
}

func workspaceReconciliationJSON(s *hqworkspace.Store, now int64) (json.RawMessage, error) {
	d, err := s.Read()
	if err != nil {
		return nil, err
	}
	return json.Marshal(map[string]any{"revision": d.Revision, "pending": hqworkspace.ReconciliationQueue(d, now), "assessments": d.Assessments, "goals": workspaceGoalStatuses(d, now), "reply_observations": hqworkspace.ReplyObservations(d), "intent_attempts": d.IntentAttempts})
}

func notifyWorkspaceReconciliation(s *hqworkspace.Store, now, next int64) (int64, error) {
	if err := s.ScanGoals(now, 64); err != nil {
		return next, err
	}
	d, err := s.Read()
	if err != nil {
		return next, err
	}
	serviceWorkspaceRelayAttention(s, d, now)
	signals, err := s.RemindContinuations(d, now)
	if err != nil {
		return next, err
	}
	if len(signals) > 0 {
		workspaceReconcileWake(workspaceContinuationLine(signals, strconv.FormatInt(now, 10)))
	}
	rows := hqworkspace.ReconciliationWakeQueue(d, now)
	if len(rows) > 0 && now >= next {
		goals, repeated, err := s.RemindGoals(now)
		if err != nil {
			return next, err
		}
		ordinary := 0
		for _, q := range rows {
			if q.Observation.Kind != "goal-followup" {
				ordinary++
			}
		}
		if goals == 0 && ordinary == 0 {
			return next, nil
		}
		workspaceReconcileWake(hqwake.WorkspaceReconciliationLine(len(rows), repeated))
		return now + 300, nil
	}
	return next, nil
}

func workspaceGoalStatuses(d hqworkspace.Database, now int64) map[string]hqworkspace.GoalStatus {
	out := map[string]hqworkspace.GoalStatus{}
	for _, m := range hqworkspace.Matters(d) {
		out[m.ID] = hqworkspace.GoalResponsibility(d, m, now)
	}
	return out
}

// Workers may cite a native/background receipt in this opt-in wire envelope.
// The trusted relay identity and source time remain outside the supplied body.
func workspaceRelayDriveProof(body, matter string) *hqworkspace.DriveProof {
	var envelope struct {
		Schema string                 `json:"schema"`
		Matter string                 `json:"matter"`
		Drive  hqworkspace.DriveProof `json:"drive"`
	}
	decoder := json.NewDecoder(strings.NewReader(body))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&envelope) != nil || envelope.Schema != "gtmux.goal-drive/v1" || envelope.Matter != matter || matter == "" {
		return nil
	}
	var extra any
	if decoder.Decode(&extra) != io.EOF {
		return nil
	}
	switch envelope.Drive.State {
	case "received", "progress", "background", "native":
		return &envelope.Drive
	}
	return nil
}

func workspaceReconciliationProbe(line string) (bool, string) {
	if id, ok := workspaceAttentionLineID(line); ok {
		return revalidateWorkspaceRelayAttention(workspaceStore(), time.Now().Unix(), id, line)
	}
	if !strings.Contains(line, "workspace reconciliation") {
		return true, line
	}
	d, err := workspaceStore().Read()
	if err != nil {
		return true, line
	}
	return revalidateWorkspaceReconciliation(d, time.Now().Unix(), line)
}

const workspaceContinuationWake = "workspace reconciliation follow-up"

func workspaceContinuationLine(rows []hqworkspace.Reconciliation, check string) string {
	latest := rows[len(rows)-1].Observation
	// The queue key coalesces waiting input. The check timestamp gives each
	// periodic attempt its own native delivery ID even if the facts match.
	return hqwake.Line(hqwake.ClassTick, workspaceContinuationWake+" "+check,
		fmt.Sprintf("pending:%d · %s", len(rows), latest.Ref),
		"claim the new evidence: gtmux hq workspace reconcile --json")
}

func revalidateWorkspaceReconciliation(d hqworkspace.Database, now int64, line string) (bool, string) {
	if _, tail, ok := strings.Cut(line, workspaceContinuationWake); ok {
		rows := hqworkspace.ContinuationWakeQueue(d, now)
		if len(rows) == 0 {
			return false, ""
		}
		check, _, _ := strings.Cut(tail, hqwake.FieldSep())
		return true, workspaceContinuationLine(rows, strings.TrimSpace(check))
	}
	pending := 0
	repeated := false
	for _, q := range hqworkspace.ReconciliationWakeQueue(d, now) {
		if q.Observation.Kind == "goal-followup" {
			m, ok := d.Matters[q.Observation.MatterID]
			if ok {
				repeated = repeated || q.ReminderCount >= 3
				g := hqworkspace.GoalResponsibility(d, m, now)
				if g.State != "verify" && g.State != "owes-hq" {
					continue
				}
			}
		}
		pending++
	}
	if pending == 0 {
		return false, ""
	}
	return true, hqwake.WorkspaceReconciliationLine(pending, repeated)
}
