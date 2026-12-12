package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/chenchaoyi/gtmux/internal/diag"
	"github.com/chenchaoyi/gtmux/internal/events"
	"github.com/chenchaoyi/gtmux/internal/hqworkspace"
	"github.com/chenchaoyi/gtmux/internal/i18n"
	"github.com/chenchaoyi/gtmux/internal/state"
)

// workspaceAction is shared by the local CLI and its native consumer. Message
// bodies travel over stdin, never shell interpolation or process arguments.
type workspaceAction struct {
	ReviewRef         string                      `json:"review_ref,omitempty"`
	AuthorityRef      string                      `json:"authority_ref,omitempty"`
	VerifiedUserEvent string                      `json:"verified_user_event,omitempty"`
	ReplyID           string                      `json:"reply_id,omitempty"`
	Responsibility    *hqworkspace.Responsibility `json:"responsibility,omitempty"`
	ResumeRef         string                      `json:"resume_ref,omitempty"`
	RequestRevision   uint64                      `json:"request_revision,omitempty"`
	ObservationID     string                      `json:"observation_id,omitempty"`
	Generation        uint64                      `json:"generation,omitempty"`
	Decision          string                      `json:"decision,omitempty"`
	NextCheck         int64                       `json:"next_check,omitempty"`
	DryRun            bool                        `json:"dry_run,omitempty"`

	UserInput            *hqworkspace.UserInput  `json:"user_input,omitempty"`
	Op                   string                  `json:"op"`
	ID                   string                  `json:"id"`
	Matter               string                  `json:"matter,omitempty"`
	Into                 string                  `json:"into,omitempty"`
	Title                string                  `json:"title,omitempty"`
	Body                 string                  `json:"body,omitempty"`
	State                string                  `json:"state,omitempty"`
	Kind                 string                  `json:"kind,omitempty"`
	ReplyTo              string                  `json:"reply_to,omitempty"`
	Revision             uint64                  `json:"revision,omitempty"`
	Association          hqworkspace.Association `json:"association,omitempty"`
	AssociationID        string                  `json:"association_id,omitempty"`
	Associations         []string                `json:"associations,omitempty"`
	From                 int64                   `json:"from,omitempty"`
	Until                int64                   `json:"until,omitempty"`
	AcknowledgeUncertain bool                    `json:"acknowledge_uncertain,omitempty"`
	Origin               hqworkspace.Origin      `json:"origin,omitempty"`
}

func workspaceStore() *hqworkspace.Store { return hqworkspace.New(state.HQHome()) }

func workspaceHelp() int {
	fmt.Println(`gtmux hq workspace list [--overview] [--stored] --json
gtmux hq workspace show <matter-id|global|activity> [--before SEQ] [--earlier N] --json
gtmux hq workspace participant <matter-id> <association-id> --json
gtmux hq workspace act --stdin --json
gtmux hq workspace drain --json
gtmux hq workspace reconcile --json
gtmux hq workspace compact --json

The workspace keeps explicit goals, conversation membership and instruction receipts.
list --stored reads only saved matters/overview, without live or historical session discovery.
act reads ONE JSON object from stdin. Operations: create, register, send, report, request-input, clear-input, update,
associate, unlink, move, interval, merge, split, cancel, retry, focus, claim, assess, drive, resume-reply.
create needs id/title/body (one new goal and first instruction); send needs id/body
and optional matter; report needs id/kind/body and optional matter/reply_to/state.
Reports return projection:pending-reconciliation; state is a proposal, never a transition.
update with body or state requires the nonzero current matter revision; resolve current questions explicitly first.
reconcile lists due observations and assessment receipts without consuming or executing them.
claim needs observation_id; assess needs id/observation_id/generation/decision/body (plus matter/revision when required).
Decisions depend on observation.kind:
  - triage-unassigned:* / triage-ambiguous:*: requires review_ref; supports handoff (needs current matter/revision), or no-followup / deferred (must omit matter and revision).
  - relay-inbox / relay-fetched: allows no-followup (reviewed unbound inbox receipt), noted, deferred, or conflict; must NOT pass review_ref or handoff.
  - ordinary assigned relay-report/messages/events: use noted|transition|deferred|conflict (no no-followup, no review_ref/handoff).
  - goal-followup: ordinary goal follow-up assessment (responsibility, transition, or deferred; noted/conflict only when nothing is owed; no no-followup or review_ref/handoff).
Handoff needs an exact execution association, current matter and revision. Its handoff_id identifies
the goal follow-up. It does not grant authority. Deferred needs future next_check; transition needs state.
responsibility is an explicit current-revision HQ decision, only on a goal-followup observation.
It saves responsibility {step_id,action,authority_ref,intent?,drive?,hold?}; it never sends.
Intent needs {id,ref,target:{agent,home_id,session_id},at}; cite existing authority, never infer it.
A user pause/refusal requires resume_ref before changing its hold.
drive needs matter/id (saved intent ID)/revision, is HQ-only, and attempts that action once
through ordinary delivery gates. queued means awaiting receipt; unknown/refused attempts
are not retried. Inspect intent_attempts before planning another action.
resume-reply needs matter/id/revision/reply_id. HQ reviews the existing authorized step
and its message:ID (user instruction or verified answer to a cleared question) before arming
one idle-only fetch reminder. For a verified original direct user assignment, cite events:N
as authority_ref and verified_user_event after checking original authorship and scope.
Review the original action again after a later user confirmation. resume-reply may add its
authority_ref without rewriting the plan. A verified later membership records attribution
separately; a previous ordinary drive remains reserved for reconciliation.
reply_observations retains receipt stages after noted. Assess no-followup on an unbound receipt
to record that HQ has verified it needs no action.
Inspect the goal and intent_attempts for the fetch, input blocker and execution evidence.
Both are HQ-only. assess accepts dry_run:true. A stale observation cannot transition a newer matter.
send may include request_revision with reply_to; legacy exact question IDs remain supported.
register needs id/title/body/state/origin {kind: board|task|conversation, ref: citation}.
request-input needs matter/revision/user_input {id,kind:decision|manual|information,prompt,why,impact,choices?}.
clear-input needs matter/revision/id/reply_to (question ID)/body (verified resolution).
These two operations are HQ-only; they never send a user instruction or execute a choice.
It enrolls verified existing work without a user instruction or delivery. register and
report are accepted only from the current HQ pane. Association uses an exact agent,
home/session identity and from/until timestamps, never a title or recycled pane.
drain attempts only previously saved pending instructions; uncertain submissions
require explicit acknowledged retry. Reading never consumes HQ event watermark.`)
	return 0
}

func cmdHQWorkspace(args []string) int {
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" {
		return workspaceHelp()
	}
	for _, a := range args[1:] {
		if a == "--help" || a == "-h" {
			return workspaceHelp()
		}
	}
	verb := args[0]
	before := uint64(0)
	earlier := 0
	stdin := false
	overview := false
	stored := false
	if verb == "overview" {
		verb = "list"
		overview = true
	}
	rest := []string{}
	badFlag := func(en, zh string) int {
		i18n.Sae("gtmux hq workspace: "+en, "gtmux hq workspace："+zh)
		return 2
	}
	for i := 1; i < len(args); i++ {
		switch args[i] {
		case "--json":
		case "--overview":
			overview = true
		case "--stored":
			stored = true
		case "--stdin":
			stdin = true
		case "--before", "--earlier":
			flag := args[i]
			i++
			if i >= len(args) {
				return badFlag(flag+" requires a non-negative integer", flag+" 需要指定非负整数")
			}
			n, err := strconv.ParseUint(args[i], 10, 64)
			if err != nil {
				return badFlag("invalid integer for "+flag, flag+" 的整数值无效")
			}
			if flag == "--before" {
				before = n
			} else {
				if n > 20 {
					return badFlag("--earlier must be <= 20", "--earlier 最大为 20")
				}
				earlier = int(n)
			}
		default:
			if strings.HasPrefix(args[i], "-") {
				return badFlag("unknown option '"+args[i]+"'", "未知选项 '"+args[i]+"'")
			}
			rest = append(rest, args[i])
		}
	}
	var result any
	if (overview || stored) && verb != "list" {
		return badFlag("--overview and --stored are only valid with list", "--overview 与 --stored 仅适用于 list")
	}
	var err error
	s := workspaceStore()
	switch verb {
	case "list":
		if len(rest) != 0 || stdin {
			return 2
		}
		if stored {
			var data hqworkspace.Database
			data, err = s.Read()
			if err == nil {
				value := workspaceStoredSnapshot(data, overview, time.Now().Unix())
				included := false
				value.SourcesIncluded = &included
				result = value
			}
		} else {
			result, err = workspaceSnapshot(s, overview, time.Now().Unix())
		}
	case "reconcile":
		if len(rest) != 0 || stdin {
			return 2
		}
		result, err = workspaceReconciliationJSON(s, time.Now().Unix())
	case "show":
		if len(rest) != 1 || stdin {
			return 2
		}
		result, err = workspaceDetail(s, rest[0], before, earlier)
	case "participant":
		if len(rest) != 2 || stdin {
			return 2
		}
		result, err = workspaceParticipant(s, rest[0], rest[1])
	case "act":
		if !stdin || len(rest) != 0 {
			return 2
		}
		var action workspaceAction
		action, err = readWorkspaceAction(os.Stdin)
		if err == nil {
			result, err = applyWorkspaceAction(s, action, time.Now().Unix())
		}
	case "drain":
		if len(rest) != 0 || stdin {
			return 2
		}
		var attempted bool
		attempted, err = pumpWorkspace(s, time.Now().Unix())
		result = map[string]bool{"attempted": attempted}
	case "compact":
		if len(rest) != 0 || stdin {
			return 2
		}
		result, err = s.Compact(time.Now().Unix(), hqworkspace.DefaultCompactionPolicy())
	default:
		fmt.Fprintln(os.Stderr, "unknown HQ workspace command:", verb)
		return 2
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "gtmux hq workspace:", err)
		return 1
	}
	b, err := json.Marshal(result)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	fmt.Println(string(b))
	return 0
}

func readWorkspaceAction(reader io.Reader) (workspaceAction, error) {
	var a workspaceAction
	b, err := io.ReadAll(io.LimitReader(reader, 65537))
	if err != nil {
		return a, err
	}
	if len(b) > 65536 {
		return a, errors.New("workspace request exceeds 64KiB")
	}
	d := json.NewDecoder(strings.NewReader(string(b)))
	d.DisallowUnknownFields()
	if err = d.Decode(&a); err != nil {
		return a, err
	}
	var extra any
	if err = d.Decode(&extra); err != io.EOF {
		return a, errors.New("expected one workspace action")
	}
	return a, nil
}

func applyWorkspaceAction(s *hqworkspace.Store, a workspaceAction, now int64) (any, error) {
	var err error
	var result any = map[string]bool{"ok": true}
	if a.Op == "create" || a.Op == "send" {
		policy := events.RecordingPolicy()
		seq, e := events.VerifiedSequence()
		if e != nil {
			seq = -1
		}
		s = s.WithInstructionCursor(seq, policy)
	}
	switch a.Op {
	case "create":
		result, err = s.Start(a.ID, a.Title, a.ID+"-instruction", a.Body, now)
	case "register":
		if !workspaceIsHQCaller() {
			return nil, errors.New("only the verified current HQ pane may register existing work")
		}
		result, err = s.Register(a.ID, a.Title, a.Body, a.State, a.Origin, now)
	case "send":
		result, err = s.SubmitReplyVersion(a.ID, a.Matter, a.Body, a.ReplyTo, a.RequestRevision, now)
	case "report":
		if !workspaceIsHQCaller() {
			return nil, errors.New("only the verified current HQ pane may publish an HQ report")
		}
		result, err = s.PublishVersion(a.ID, a.Matter, a.ReplyTo, a.Kind, a.Body, a.State, a.Revision, now)
	case "request-input":
		if !workspaceIsHQCaller() {
			return nil, errors.New("only the verified current HQ pane may request human input")
		}
		if a.UserInput == nil {
			return nil, errors.New("user_input is required")
		}
		err = s.RequestInput(a.Matter, *a.UserInput, a.Revision, now)
	case "clear-input":
		if !workspaceIsHQCaller() {
			return nil, errors.New("only the verified current HQ pane may withdraw a human request")
		}
		err = s.ClearInput(a.Matter, a.ReplyTo, a.ID, a.Body, a.Revision, now)
	case "claim", "assess":
		if !workspaceIsHQCaller() {
			return nil, errors.New("only the verified current HQ may assess observations")
		}
		owner := workspaceAssessmentOwner()
		if owner == "" {
			return nil, errors.New("verified current HQ conversation required")
		}
		if a.Op == "claim" {
			result, err = s.ClaimObservation(a.ObservationID, owner, now)
		} else {
			if a.Decision == "handoff" {
				d, e := s.Read()
				if e != nil {
					return nil, e
				}
				o := d.Reconciliations[a.ObservationID].Observation
				if o.NeedsTriage() && o.Conversation.Pane == "" && !workspaceTriageFollowed(o.Conversation, o.OccurredAt) {
					return nil, errors.New("native conversation is outside current HQ follow coverage")
				}
			}
			result, err = s.Assess(hqworkspace.Assessment{ID: a.ID, ReviewRef: a.ReviewRef, ObservationID: a.ObservationID, Owner: owner, Generation: a.Generation, MatterID: a.Matter, Revision: a.Revision, Decision: a.Decision, State: a.State, Reason: a.Body, NextCheck: a.NextCheck, Responsibility: a.Responsibility, ResumeRef: a.ResumeRef}, now, a.DryRun)
		}
	case "drive", "resume-reply":
		if !workspaceIsHQCaller() || workspaceAssessmentOwner() == "" {
			return nil, errors.New("only the verified current HQ may drive a saved intent")
		}
		if a.Op == "resume-reply" {
			var event *hqworkspace.UserEvent
			if a.VerifiedUserEvent != "" {
				event, err = workspaceVerifiedUserEvent(a.VerifiedUserEvent)
				if err != nil {
					return nil, err
				}
			}
			result, err = s.ArmReply(a.Matter, a.ID, a.ReplyID, a.Revision, now, hqworkspace.ReplyReview{AuthorityRef: a.AuthorityRef, UserEvent: event, Reports: workspaceReplyReports(a.Matter, a.ID), MessageHold: workspaceMessageHistoryHold})
		} else {
			result, err = s.DriveIntent(a.Matter, a.ID, a.Revision, now, workspaceDeliverGoal)
		}
	case "update":
		err = s.Update(a.Matter, a.Title, a.State, a.Body, a.Revision, now)
	case "associate":
		if !workspaceKnownConversation(a.Association.Conversation) {
			return nil, errors.New("conversation identity is not available on this Mac")
		}
		err = s.Associate(a.Matter, a.Association, a.Revision, now)
	case "unlink":
		err = s.Move(a.Matter, "", a.AssociationID, a.Revision, now)
	case "move":
		err = s.Move(a.Matter, a.Into, a.AssociationID, a.Revision, now)
	case "interval":
		err = s.Interval(a.Matter, a.AssociationID, a.From, a.Until, a.Revision, now)
	case "merge":
		err = s.Merge(a.Matter, a.Into, a.Revision, now)
	case "split":
		err = s.Split(a.Matter, a.ID, a.Title, a.Associations, a.Revision, now)
	case "cancel":
		err = s.Cancel(a.ID, now)
	case "retry":
		err = s.Retry(a.ID, a.AcknowledgeUncertain, now)
	case "focus":
		err = workspaceFocus(s, a.Matter, a.AssociationID)
	default:
		return nil, errors.New("unknown workspace operation")
	}
	if err != nil {
		outcome := diag.Refused
		if isWorkspaceStorageError(err) {
			outcome = diag.Failed
		}
		diag.Did("act.hq-workspace", a.Matter, outcome, a.Op, "id", a.ID, "association", a.AssociationID, "error", err.Error())
		return nil, err
	}
	diag.Did("act.hq-workspace", a.Matter, diag.OK, a.Op, "id", a.ID, "association", a.AssociationID)
	return result, nil
}

func isWorkspaceStorageError(err error) bool {
	var pathErr *os.PathError
	var linkErr *os.LinkError
	var sysErr *os.SyscallError
	var errno syscall.Errno
	return errors.As(err, &pathErr) || errors.As(err, &linkErr) || errors.As(err, &sysErr) || errors.As(err, &errno)
}
