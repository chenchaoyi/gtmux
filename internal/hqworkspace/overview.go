package hqworkspace

import (
	"sort"
	"strings"
)

// Overview is a bounded read projection of explicit workspace records, not an
// inference about goals, progress or task completion from a transcript.
type Overview struct {
	GeneratedAt int64             `json:"generated_at"`
	Since       int64             `json:"since"`
	HumanInput  []OverviewItem    `json:"human_input"`
	AwaitingHQ  []OverviewItem    `json:"awaiting_hq"`
	NeedsInput  []OverviewItem    `json:"needs_input"`
	Following   []OverviewItem    `json:"following"`
	OnHold      []OverviewItem    `json:"on_hold,omitempty"`
	Proposals   []Proposal        `json:"proposals,omitempty"`
	Decisions   OverviewDecisions `json:"decisions"`
	Recent      []OverviewChange  `json:"recent"`
	RecentTotal int               `json:"recent_total"`
}

// OverviewDecisions summarizes the unified two-tier user decision inbox
// (Blocking items first, non-blocking HQ Suggestions second).
type OverviewDecisions struct {
	BlockingCount    int `json:"blocking_count"`
	SuggestionsCount int `json:"suggestions_count"`
	TotalCount       int `json:"total_count"`
}

type OverviewItem struct {
	MatterProjection
	MatterID string           `json:"matter_id"`
	Preview  *OverviewPreview `json:"preview,omitempty"`
}

type OverviewPreview struct {
	SourceRef string `json:"source_ref,omitempty"`
	Revision  uint64 `json:"revision,omitempty"`
	MessageID string `json:"message_id,omitempty"`
	Kind      string `json:"kind"`
	Body      string `json:"body"`
	At        int64  `json:"at,omitempty"`
	Truncated bool   `json:"truncated,omitempty"`
}

type OverviewChange struct {
	Seq      uint64 `json:"seq"`
	At       int64  `json:"at"`
	MatterID string `json:"matter_id"`
	Kind     string `json:"kind"`
	State    string `json:"state,omitempty"`
}

// HasActiveExecution reports whether m has any active non-reference participant
// currently working or waiting in the live session roster.
func HasActiveExecution(m Matter, live []LiveSession) bool {
	if len(live) == 0 || len(m.Participants) == 0 {
		return false
	}
	for _, p := range m.Participants {
		if p.Until != 0 || p.RemovedAt != 0 || p.Role == "reference" {
			continue
		}
		for _, cand := range live {
			if (cand.Status == "working" || cand.Status == "waiting") && p.Conversation.Same(cand.Conversation) {
				return true
			}
		}
	}
	return false
}

// IsHeldWithLive separates genuine holds (user paused/refused, or external waits
// with no actively running execution session) from actively running matters whose
// external hold is only a scheduled next-check marker.
func IsHeldWithLive(m Matter, live []LiveSession) bool {
	if !IsHeld(m) {
		return false
	}
	if m.Responsibility.Hold.Kind == "external" && HasActiveExecution(m, live) {
		return false
	}
	return true
}

func BuildOverview(d Database, now int64) Overview {
	return buildOverview(d, now, nil, false)
}

func BuildOverviewWithLive(d Database, now int64, live []LiveSession) Overview {
	return buildOverview(d, now, live, true)
}

func buildOverview(d Database, now int64, live []LiveSession, liveKnown bool) Overview {
	out := Overview{GeneratedAt: now, Since: now - 86400, HumanInput: []OverviewItem{}, AwaitingHQ: []OverviewItem{}, NeedsInput: []OverviewItem{}, Following: []OverviewItem{}, Recent: []OverviewChange{}}
	wanted := map[string]bool{}
	for _, m := range Matters(d) {
		item := OverviewItem{MatterID: m.ID}
		held := IsHeld(m)
		if liveKnown {
			held = IsHeldWithLive(m, live)
		}
		switch {
		case m.State == "needs-input" && len(out.NeedsInput) < 3:
			out.NeedsInput = append(out.NeedsInput, item)
		case m.State == "open" && held && len(out.OnHold) < 3:
			out.OnHold = append(out.OnHold, item)
		case m.State == "open" && !held && len(out.Following) < 3:
			out.Following = append(out.Following, item)
		default:
			continue
		}
		wanted[m.ID] = true
	}
	// needs_input stays as a compatibility projection for older clients.
	// New clients distinguish a concrete human question from HQ's own follow-up.
	blockingTotal := 0
	for _, m := range Matters(d) {
		g := GoalResponsibility(d, m, now)
		if m.State != "needs-input" && !goalOwed(g) {
			continue
		}
		item := OverviewItem{MatterID: m.ID}
		if m.State == "needs-input" && m.UserInput != nil && m.UserInput.AnswerID == "" {
			blockingTotal++
			if len(out.HumanInput) >= 3 {
				continue
			}
			out.HumanInput = append(out.HumanInput, item)
		} else {
			if len(out.AwaitingHQ) >= 3 {
				continue
			}
			out.AwaitingHQ = append(out.AwaitingHQ, item)
		}
		wanted[m.ID] = true
	}
	latest := map[string]Message{}
	canonical := map[string]string{}
	resolve := func(id string) string {
		if value, ok := canonical[id]; ok {
			return value
		}
		value := CanonicalMatter(d, id)
		canonical[id] = value
		return value
	}
	for _, msg := range d.Messages {
		if msg.Speaker != "hq" || !validKind(msg.Kind) {
			continue
		}
		id := resolve(msg.MatterID)
		if !wanted[id] {
			continue
		}
		previous, exists := latest[id]
		if !exists || msg.Seq > previous.Seq || msg.Seq == previous.Seq && msg.ID > previous.ID {
			latest[id] = msg
		}
	}
	for _, items := range [][]OverviewItem{out.NeedsInput, out.Following, out.OnHold, out.HumanInput, out.AwaitingHQ} {
		for i := range items {
			if liveKnown {
				items[i].MatterProjection = ProjectMatterWithSessions(d, d.Matters[items[i].MatterID], now, live, true)
			} else {
				items[i].MatterProjection = ProjectMatter(d, d.Matters[items[i].MatterID], now)
			}
			if q := d.Matters[items[i].MatterID].UserInput; q != nil && d.Matters[items[i].MatterID].State == "needs-input" {
				items[i].Preview = &OverviewPreview{MessageID: q.ID, Kind: "question", Body: q.Prompt, At: q.At}
			} else if g := items[i].NextResponsibility; strings.HasPrefix(g.ObservationID, "inbox:") || strings.HasPrefix(g.ObservationID, "fetched:") {
				body, clipped := overviewExcerpt(g.Reason, 768)
				items[i].Preview = &OverviewPreview{Kind: "goal-followup", SourceRef: g.ObservationID, Body: body, Truncated: clipped}
			} else if msg, ok := latest[items[i].MatterID]; ok {
				body, clipped := overviewExcerpt(msg.Body, 768)
				items[i].Preview = &OverviewPreview{MessageID: msg.ID, Kind: msg.Kind, Body: body, At: msg.At, Truncated: clipped}
			} else if body, clipped := overviewExcerpt(d.Matters[items[i].MatterID].Assessment, 768); body != "" {
				// UpdatedAt also changes on linking/renaming, so it is not an
				// assessment timestamp or the start of a wait.
				items[i].Preview = &OverviewPreview{Kind: "assessment", Body: body, Truncated: clipped}
			}
		}
	}
	changes := append([]Change(nil), d.Changes...)
	sort.Slice(changes, func(i, j int) bool {
		if changes[i].At != changes[j].At {
			return changes[i].At > changes[j].At
		}
		return changes[i].Seq > changes[j].Seq
	})
	seen := map[string]bool{}
	for _, c := range changes {
		if c.At <= 0 || c.At < out.Since || c.At > now {
			continue
		}
		state := ""
		switch c.Kind {
		case "update":
			if !validState(c.Detail) {
				continue
			}
			state = c.Detail
		case "delivery-uncertain":
			if d.Messages[c.Target].Delivery != "uncertain" {
				continue
			}
		case "register", "hq-result", "hq-decision", "hq-error", "merge", "split":
			state = d.Messages[c.Target].MatterState
		default:
			continue
		}
		id := resolve(c.Matter)
		if c.Kind == "split" {
			id = resolve(c.Target)
		}
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		out.RecentTotal++
		if len(out.Recent) < 5 {
			out.Recent = append(out.Recent, OverviewChange{Seq: c.Seq, At: c.At, MatterID: id, Kind: c.Kind, State: state})
		}
	}
	out.Proposals = OpenProposals(d, now)
	out.Decisions = OverviewDecisions{
		BlockingCount:    blockingTotal,
		SuggestionsCount: len(out.Proposals),
		TotalCount:       blockingTotal + len(out.Proposals),
	}
	return out
}

func overviewExcerpt(body string, limit int) (string, bool) {
	body = strings.TrimSpace(body)
	n := 0
	for i := range body {
		if n == limit {
			return body[:i], true
		}
		n++
	}
	return body, false
}
