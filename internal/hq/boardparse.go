package hq

import (
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/chenchaoyi/gtmux/internal/hqworkspace"
	"github.com/chenchaoyi/gtmux/internal/radar"
	"github.com/chenchaoyi/gtmux/internal/resource"
	"github.com/chenchaoyi/gtmux/internal/state"
)

// BoardPayload is the wire JSON returned by GET /api/hq/board and `gtmux hq --board --json`.
// Exists, UpdatedAt, and Text remain unchanged for backward compatibility; Structured adds
// a deterministic, zero-LLM executive summary correlated with live fleet telemetry.
type BoardPayload struct {
	Exists     bool             `json:"exists"`
	UpdatedAt  int64            `json:"updated_at,omitempty"`
	Text       string           `json:"text,omitempty"`
	Structured *BoardStructured `json:"structured,omitempty"`
}

// BoardStructured holds the parsed executive posture of notes/board.md joined with live
// fleet state, host resource health, and freshness budgets.
type BoardStructured struct {
	Version        int                  `json:"version"`
	Freshness      BoardFreshness       `json:"freshness"`
	Fleet          BoardFleetSummary    `json:"fleet"`
	Decisions      []BoardDecision      `json:"decisions"`
	Panes          []BoardPaneItem      `json:"panes"`
	Reaped         []BoardPaneItem      `json:"reaped,omitempty"`
	UntrackedPanes []BoardUntrackedPane `json:"untracked_panes,omitempty"`
	Handoffs       []BoardHandoffGroup  `json:"handoffs"`
	Standing       []BoardStandingItem  `json:"standing"`
	ExtraSections  []BoardExtraSection  `json:"extra_sections,omitempty"`
}

// BoardFreshness reports recency and budget health for notes/board.md.
type BoardFreshness struct {
	UpdatedAt int64 `json:"updated_at"`
	AgeSec    int64 `json:"age_sec"`
	Stale     bool  `json:"stale"`
	Bytes     int   `json:"bytes"`
	Lines     int   `json:"lines"`
	Oversize  bool  `json:"oversize"`
}

// BoardFleetSummary provides 3-second executive KPIs across the live fleet and board.
type BoardFleetSummary struct {
	TotalLive       int    `json:"total_live"`
	Waiting         int    `json:"waiting"`
	Working         int    `json:"working"`
	Errored         int    `json:"errored"`
	Idle            int    `json:"idle"`
	Shell           int    `json:"shell"`
	TrackedPanes    int    `json:"tracked_panes"`
	Decisions       int    `json:"decisions"`
	OpenProposals   int    `json:"open_proposals"`
	ActiveMatters   int    `json:"active_matters"`
	ResourceTier    string `json:"resource_tier,omitempty"`
	ResourceSummary string `json:"resource_summary,omitempty"`
	HQVerdict       string `json:"hq_verdict,omitempty"`
	DriftUntracked  int    `json:"drift_untracked"`
	DriftGone       int    `json:"drift_gone"`
}

// BoardDecision is one numbered item extracted from "Still waiting on you" / "还等你定的".
type BoardDecision struct {
	ID            string `json:"id"`
	Number        int    `json:"number"`
	Group         string `json:"group,omitempty"`
	Headline      string `json:"headline"`
	Detail        string `json:"detail,omitempty"`
	HasSuggestion bool   `json:"has_suggestion,omitempty"`
	MatterID      string `json:"matter_id,omitempty"`
}

// BoardPaneItem is one pane row from the board correlated with live tmux/agent telemetry.
type BoardPaneItem struct {
	ID           string   `json:"id"`
	PaneID       string   `json:"pane_id,omitempty"`
	PaneIDs      []string `json:"pane_ids,omitempty"`
	Loc          string   `json:"loc,omitempty"`
	Doing        string   `json:"doing"`
	DispatchedBy string   `json:"dispatched_by,omitempty"`
	Priority     string   `json:"priority,omitempty"`
	State        string   `json:"state,omitempty"`
	Headline     string   `json:"headline"`
	YourCall     string   `json:"your_call,omitempty"`
	Lesson       string   `json:"lesson,omitempty"`
	LivePresent  bool     `json:"live_present"`
	LiveStatus   string   `json:"live_status,omitempty"`
	LiveAgent    string   `json:"live_agent,omitempty"`
	LiveRole     string   `json:"live_role,omitempty"`
	LiveSinceSec int64    `json:"live_since_sec,omitempty"`
	LiveError    string   `json:"live_error,omitempty"`
	Category     string   `json:"category"` // attention | active | supervisor | idle | gone | shell | reaped
	IsReaped     bool     `json:"is_reaped,omitempty"`
}

// BoardUntrackedPane is a live agent pane present in tmux but not yet listed on board.md.
type BoardUntrackedPane struct {
	PaneID   string `json:"pane_id"`
	Loc      string `json:"loc,omitempty"`
	Agent    string `json:"agent,omitempty"`
	Status   string `json:"status,omitempty"`
	Role     string `json:"role,omitempty"`
	Task     string `json:"task,omitempty"`
	SinceSec int64  `json:"since_sec,omitempty"`
}

// BoardHandoffGroup is one dated subsection under "## ② Handoff log" / "## ② 交接记录".
type BoardHandoffGroup struct {
	ID      string              `json:"id"`
	Date    string              `json:"date,omitempty"`
	Title   string              `json:"title"`
	Entries []BoardHandoffEntry `json:"entries"`
	Body    string              `json:"body,omitempty"`
}

// BoardHandoffEntry is one milestone bullet inside a dated handoff group.
type BoardHandoffEntry struct {
	ID       string   `json:"id"`
	Time     string   `json:"time,omitempty"`
	Headline string   `json:"headline"`
	Body     string   `json:"body,omitempty"`
	Panes    []string `json:"panes,omitempty"`
}

// BoardStandingItem is one durable policy bullet under "Standing context" / "常备边界".
type BoardStandingItem struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Body  string `json:"body"`
}

// BoardExtraSection preserves any custom user section outside the standard board structure.
type BoardExtraSection struct {
	ID    string `json:"id"`
	Level int    `json:"level"`
	Title string `json:"title"`
	Body  string `json:"body"`
}

// BoardLivePane is the minimal live pane snapshot passed into ParseBoard for correlation.
type BoardLivePane struct {
	PaneID   string
	Loc      string
	Agent    string
	Status   string
	Role     string
	Task     string
	SinceSec int64
	Error    string
}

// BoardLiveContext supplies optional live host/fleet telemetry to ParseBoard.
type BoardLiveContext struct {
	Panes           []BoardLivePane
	ResourceTier    string
	ResourceSummary string
	HQVerdict       string
	OpenProposals   int
	ActiveMatters   int
}

const (
	boardStaleActiveSec = 6 * 3600
	boardStaleQuietSec  = 24 * 3600
)

var (
	boardPaneIDRe      = regexp.MustCompile(`%[0-9]+`)
	boardNumberedRe    = regexp.MustCompile(`^\s*(\d+)[.、)]\s+(.+)$`)
	boardBoldGroupRe   = regexp.MustCompile(`^\s*\*\*([^*\n]+)\*\*\s*$`)
	boardDatePrefixRe  = regexp.MustCompile(`^(\d{4}-\d{2}-\d{2})\b`)
	boardTimePrefixRe  = regexp.MustCompile(`^(\d{1,2}:\d{2})\s+(.+)$`)
	boardBoldLeadRe    = regexp.MustCompile(`^\*\*([^*]+)\*\*\s*(?:[:：—-]\s*)?(.*)$`)
	boardBacktickSlug  = regexp.MustCompile("`([a-z0-9][a-z0-9-]{4,80})`")
	boardAuditParenRe  = regexp.MustCompile(`[（(][^（）()]{0,120}(?:events:\d+|rev\s+\d+|→\s*completed|原\s*` + "`" + `?%\d+` + "`" + `?)[^（）()]*[）)]`)
	boardSuggestPhrase = []string{"i suggest", "i recommend", "我建议", "我推荐"}
)

type rawBoardSec struct {
	level int
	title string
	lines []string
}

// BoardJSON builds the full BoardPayload JSON (raw + live-correlated structured summary)
// used by both GET /api/hq/board and `gtmux hq --board --json`.
func BoardJSON() ([]byte, error) {
	text, mod, ok := Board()
	if !ok {
		return json.Marshal(BoardPayload{Exists: false})
	}
	now := time.Now().Unix()
	live := collectBoardLiveContext(now)
	payload := BoardPayload{
		Exists:     true,
		UpdatedAt:  mod,
		Text:       text,
		Structured: ParseBoard(text, mod, now, live),
	}
	return json.Marshal(payload)
}

func collectBoardLiveContext(now int64) *BoardLiveContext {
	ctx := &BoardLiveContext{}
	panes := radar.GatherAgents()
	ctx.Panes = make([]BoardLivePane, 0, len(panes))
	for _, p := range panes {
		sinceSec := int64(0)
		if p.Since > 0 && now >= p.Since {
			sinceSec = now - p.Since
		}
		errMsg := strings.TrimSpace(state.ReadMarker(state.TurnErrorPath(p.PaneID)))
		ctx.Panes = append(ctx.Panes, BoardLivePane{
			PaneID:   p.PaneID,
			Loc:      p.Loc,
			Agent:    p.Agent,
			Status:   p.Status,
			Role:     p.Role(),
			Task:     p.Task,
			SinceSec: sinceSec,
			Error:    errMsg,
		})
	}
	m := resource.MachineSnapshot()
	if m.Tier != "" {
		ctx.ResourceTier = m.Tier
	} else {
		ctx.ResourceTier = "normal"
	}
	ctx.ResourceSummary = strings.TrimSpace(m.Warn)
	if db, err := hqworkspace.New(state.HQHome()).Read(); err == nil {
		ov := hqworkspace.BuildOverview(db, now)
		ctx.OpenProposals = len(ov.Proposals)
		ctx.ActiveMatters = len(ov.HumanInput) + len(ov.AwaitingHQ) + len(ov.Following) + len(ov.OnHold)
	}
	return ctx
}

// ParseBoard deterministically parses notes/board.md into an executive summary correlated
// with optional live fleet context. It never panics on malformed Markdown and is invariant
// to the ordering of live.Panes.
func ParseBoard(text string, updatedAt, now int64, live *BoardLiveContext) *BoardStructured {
	out := &BoardStructured{
		Version:   1,
		Decisions: []BoardDecision{},
		Panes:     []BoardPaneItem{},
		Handoffs:  []BoardHandoffGroup{},
		Standing:  []BoardStandingItem{},
	}

	// Build normalized deterministic lookup of live panes.
	liveByID := map[string]BoardLivePane{}
	var sortedLive []BoardLivePane
	if live != nil {
		sortedLive = append(sortedLive, live.Panes...)
		sort.Slice(sortedLive, func(i, j int) bool { return sortedLive[i].PaneID < sortedLive[j].PaneID })
		for _, lp := range sortedLive {
			if lp.PaneID != "" {
				liveByID[lp.PaneID] = lp
			}
		}
		out.Fleet.ResourceTier = live.ResourceTier
		out.Fleet.ResourceSummary = live.ResourceSummary
		out.Fleet.HQVerdict = live.HQVerdict
		out.Fleet.OpenProposals = live.OpenProposals
		out.Fleet.ActiveMatters = live.ActiveMatters
	}

	// Count live fleet KPIs from live context.
	activeLiveCount := 0
	for _, lp := range sortedLive {
		out.Fleet.TotalLive++
		if lp.Agent == "" {
			out.Fleet.Shell++
			continue
		}
		switch {
		case lp.Error != "" || lp.Status == "errored":
			out.Fleet.Errored++
			activeLiveCount++
		case lp.Status == "waiting":
			out.Fleet.Waiting++
			activeLiveCount++
		case lp.Status == "working":
			out.Fleet.Working++
			activeLiveCount++
		default:
			out.Fleet.Idle++
		}
	}

	// Freshness & budget metrics.
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	ageSec := int64(0)
	if updatedAt > 0 && now > updatedAt {
		ageSec = now - updatedAt
	}
	stale := false
	if updatedAt > 0 {
		if activeLiveCount > 0 && ageSec > boardStaleActiveSec {
			stale = true
		} else if ageSec > boardStaleQuietSec {
			stale = true
		}
	}
	out.Freshness = BoardFreshness{
		UpdatedAt: updatedAt,
		AgeSec:    ageSec,
		Stale:     stale,
		Bytes:     len(text),
		Lines:     len(lines),
		Oversize:  len(text) > BoardByteBudget || len(lines) > BoardLineBudget,
	}

	// Split Markdown into fence-aware sections.
	sections := splitBoardSections(lines)
	trackedIDs := map[string]bool{}
	seenIDs := map[string]int{}
	inHandoff := false

	for _, sec := range sections {
		if sec.level == 0 {
			continue // Preamble / seed boilerplate above first ##
		}
		titleTrim := strings.TrimSpace(sec.title)
		if sec.level == 2 {
			inHandoff = isHandoffHeading(titleTrim)
		}

		switch {
		case isAskSectionHeading(titleTrim):
			for _, dec := range parseBoardDecisions(sec.lines) {
				dec.ID = uniqueBoardID(seenIDs, dec.ID)
				out.Decisions = append(out.Decisions, dec)
			}
		case isReapedHeading(titleTrim):
			rows := parseBoardPaneRows(sec.lines, true, liveByID)
			out.Reaped = append(out.Reaped, rows...)
		case isStandingHeading(titleTrim):
			items := parseBoardStanding(sec.lines)
			if len(items) > 0 {
				for _, it := range items {
					it.ID = uniqueBoardID(seenIDs, it.ID)
					out.Standing = append(out.Standing, it)
				}
			} else if body := strings.TrimSpace(strings.Join(sec.lines, "\n")); body != "" {
				out.ExtraSections = append(out.ExtraSections, BoardExtraSection{
					ID:    uniqueBoardID(seenIDs, "sec-"+shortBoardHash(titleTrim)),
					Level: sec.level,
					Title: titleTrim,
					Body:  body,
				})
			}
		case sec.level == 2 && isLivePanesHeading(titleTrim):
			rows, remaining := parseBoardPaneSection(sec.lines, liveByID)
			for _, r := range rows {
				if r.IsReaped {
					out.Reaped = append(out.Reaped, r)
					continue
				}
				out.Panes = append(out.Panes, r)
				for _, pid := range r.PaneIDs {
					trackedIDs[pid] = true
				}
			}
			if rem := strings.TrimSpace(remaining); rem != "" && !isSeedPlaceholderOnly(rem) {
				out.ExtraSections = append(out.ExtraSections, BoardExtraSection{
					ID:    uniqueBoardID(seenIDs, "sec-"+shortBoardHash(titleTrim+":notes")),
					Level: 3,
					Title: titleTrim,
					Body:  rem,
				})
			}
		case inHandoff && sec.level == 3:
			grp := parseHandoffGroup(titleTrim, sec.lines)
			if len(grp.Entries) > 0 || grp.Body != "" {
				grp.ID = uniqueBoardID(seenIDs, grp.ID)
				out.Handoffs = append(out.Handoffs, grp)
			}
		case inHandoff && sec.level == 2:
			// Trailing archive footer or direct bullets under ## ② without a ### heading.
			if body := strings.TrimSpace(strings.Join(sec.lines, "\n")); body != "" && !isSeedPlaceholderOnly(body) {
				entries := parseHandoffBullets(sec.lines, "ho-top")
				if len(entries) > 0 {
					out.Handoffs = append(out.Handoffs, BoardHandoffGroup{
						ID:      uniqueBoardID(seenIDs, "ho-"+shortBoardHash(titleTrim)),
						Title:   titleTrim,
						Entries: entries,
					})
				} else {
					out.ExtraSections = append(out.ExtraSections, BoardExtraSection{
						ID:    uniqueBoardID(seenIDs, "sec-"+shortBoardHash(titleTrim)),
						Level: sec.level,
						Title: titleTrim,
						Body:  body,
					})
				}
			}
		default:
			// Check if an unrecognised section nonetheless contains a pane table.
			rows, remaining := parseBoardPaneSection(sec.lines, liveByID)
			if len(rows) > 0 {
				for _, r := range rows {
					if r.IsReaped {
						out.Reaped = append(out.Reaped, r)
					} else {
						out.Panes = append(out.Panes, r)
						for _, pid := range r.PaneIDs {
							trackedIDs[pid] = true
						}
					}
				}
				if rem := strings.TrimSpace(remaining); rem != "" && !isSeedPlaceholderOnly(rem) {
					out.ExtraSections = append(out.ExtraSections, BoardExtraSection{
						ID:    uniqueBoardID(seenIDs, "sec-"+shortBoardHash(titleTrim)),
						Level: sec.level,
						Title: titleTrim,
						Body:  rem,
					})
				}
			} else if body := strings.TrimSpace(strings.Join(sec.lines, "\n")); body != "" && !isSeedPlaceholderOnly(body) {
				out.ExtraSections = append(out.ExtraSections, BoardExtraSection{
					ID:    uniqueBoardID(seenIDs, "sec-"+shortBoardHash(titleTrim)),
					Level: sec.level,
					Title: titleTrim,
					Body:  body,
				})
			}
		}
	}

	// Sort panes deterministically by operational priority, preserving document order on ties.
	sort.SliceStable(out.Panes, func(i, j int) bool {
		return boardCategoryRank(out.Panes[i].Category) < boardCategoryRank(out.Panes[j].Category)
	})

	// Detect live agent panes absent from the board (drift_untracked) and single gone rows (drift_gone).
	for _, lp := range sortedLive {
		if lp.Agent == "" || lp.PaneID == "" {
			continue
		}
		if !trackedIDs[lp.PaneID] {
			out.UntrackedPanes = append(out.UntrackedPanes, BoardUntrackedPane{
				PaneID:   lp.PaneID,
				Loc:      lp.Loc,
				Agent:    lp.Agent,
				Status:   lp.Status,
				Role:     lp.Role,
				Task:     lp.Task,
				SinceSec: lp.SinceSec,
			})
		}
	}
	for _, p := range out.Panes {
		if p.Category == "gone" {
			out.Fleet.DriftGone++
		}
	}
	out.Fleet.TrackedPanes = len(out.Panes)
	out.Fleet.Decisions = len(out.Decisions)
	out.Fleet.DriftUntracked = len(out.UntrackedPanes)
	if out.Fleet.HQVerdict == "" {
		out.Fleet.HQVerdict = deriveBoardVerdict(out.Fleet)
	}
	return out
}

func deriveBoardVerdict(f BoardFleetSummary) string {
	switch {
	case f.Waiting > 0 || f.Decisions > 0 || f.Errored > 0:
		return "needs_you"
	case f.ResourceTier == "red":
		return "resource"
	case f.Working > 0:
		return "working"
	default:
		return "normal"
	}
}

func boardCategoryRank(cat string) int {
	switch cat {
	case "attention":
		return 0
	case "active":
		return 1
	case "supervisor":
		return 2
	case "idle":
		return 3
	case "gone":
		return 4
	case "shell":
		return 5
	default:
		return 6
	}
}

func splitBoardSections(lines []string) []rawBoardSec {
	var out []rawBoardSec
	cur := rawBoardSec{level: 0}
	inFence := false
	fenceChar := byte(0)

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			ch := trimmed[0]
			if !inFence {
				inFence = true
				fenceChar = ch
			} else if ch == fenceChar {
				inFence = false
				fenceChar = 0
			}
			cur.lines = append(cur.lines, line)
			continue
		}
		if !inFence {
			if strings.HasPrefix(line, "## ") && !strings.HasPrefix(line, "### ") {
				out = append(out, cur)
				cur = rawBoardSec{level: 2, title: strings.TrimSpace(line[3:])}
				continue
			}
			if strings.HasPrefix(line, "### ") && !strings.HasPrefix(line, "#### ") {
				out = append(out, cur)
				cur = rawBoardSec{level: 3, title: strings.TrimSpace(line[4:])}
				continue
			}
		}
		cur.lines = append(cur.lines, line)
	}
	out = append(out, cur)
	return out
}

func isAskSectionHeading(title string) bool {
	low := strings.ToLower(strings.TrimSpace(title))
	return low == strings.ToLower(AskHeadingEN) || strings.TrimSpace(title) == AskHeadingZH ||
		strings.Contains(low, "still waiting on you") || strings.Contains(title, "还等你定的")
}

func isLivePanesHeading(title string) bool {
	low := strings.ToLower(title)
	return strings.Contains(low, "live panes") || strings.Contains(low, "now —") ||
		strings.Contains(title, "在跑的 pane") || strings.Contains(title, "现状")
}

func isReapedHeading(title string) bool {
	low := strings.ToLower(title)
	return strings.Contains(low, "reaped") || strings.Contains(title, "已回收")
}

func isHandoffHeading(title string) bool {
	low := strings.ToLower(title)
	return strings.Contains(low, "handoff") || strings.Contains(title, "交接记录")
}

func isStandingHeading(title string) bool {
	low := strings.ToLower(title)
	return strings.Contains(low, "standing context") || strings.Contains(title, "常备边界") || strings.Contains(title, "常设边界")
}

func isSeedPlaceholderOnly(s string) bool {
	t := strings.TrimSpace(s)
	return t == "" || strings.HasPrefix(t, "<!--") && strings.HasSuffix(t, "-->")
}

func parseBoardDecisions(lines []string) []BoardDecision {
	out := []BoardDecision{}
	curGroup := ""
	var cur *BoardDecision
	flush := func() {
		if cur == nil {
			return
		}
		cur.Detail = strings.TrimSpace(cur.Detail)
		low := strings.ToLower(cur.Headline + " " + cur.Detail)
		for _, p := range boardSuggestPhrase {
			if strings.Contains(low, p) {
				cur.HasSuggestion = true
				break
			}
		}
		if m := boardBacktickSlug.FindStringSubmatch(cur.Detail); len(m) == 2 {
			cur.MatterID = m[1]
		}
		out = append(out, *cur)
		cur = nil
	}
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "<!--") {
			continue
		}
		if m := boardBoldGroupRe.FindStringSubmatch(line); len(m) == 2 {
			flush()
			curGroup = strings.TrimSpace(m[1])
			continue
		}
		if m := boardNumberedRe.FindStringSubmatch(line); len(m) == 3 {
			flush()
			num, _ := strconv.Atoi(m[1])
			cur = &BoardDecision{
				ID:       fmt.Sprintf("d-%d", num),
				Number:   num,
				Group:    curGroup,
				Headline: strings.TrimSpace(m[2]),
			}
			continue
		}
		if cur != nil {
			if cur.Detail != "" {
				cur.Detail += "\n"
			}
			cur.Detail += trimmed
		}
	}
	flush()
	return out
}

func parseBoardPaneSection(lines []string, liveByID map[string]BoardLivePane) ([]BoardPaneItem, string) {
	var items []BoardPaneItem
	var rest []string
	i := 0
	for i < len(lines) {
		if i+1 < len(lines) && looksLikeTableHeader(lines[i], lines[i+1]) {
			header := splitTableRow(lines[i])
			j := i + 2
			var bodyRows [][]string
			for j < len(lines) && strings.Contains(lines[j], "|") && strings.TrimSpace(lines[j]) != "" {
				bodyRows = append(bodyRows, splitTableRow(lines[j]))
				j++
			}
			if parsed, ok := rowsToBoardPanes(header, bodyRows, false, liveByID); ok {
				items = append(items, parsed...)
				i = j
				continue
			}
			// Non-pane table: preserve in remaining text.
			rest = append(rest, lines[i:j]...)
			i = j
			continue
		}
		rest = append(rest, lines[i])
		i++
	}
	return items, strings.Join(rest, "\n")
}

func parseBoardPaneRows(lines []string, forceReaped bool, liveByID map[string]BoardLivePane) []BoardPaneItem {
	items := []BoardPaneItem{}
	for i := 0; i < len(lines); i++ {
		if i+1 < len(lines) && looksLikeTableHeader(lines[i], lines[i+1]) {
			header := splitTableRow(lines[i])
			j := i + 2
			var bodyRows [][]string
			for j < len(lines) && strings.Contains(lines[j], "|") && strings.TrimSpace(lines[j]) != "" {
				bodyRows = append(bodyRows, splitTableRow(lines[j]))
				j++
			}
			if parsed, ok := rowsToBoardPanes(header, bodyRows, forceReaped, liveByID); ok {
				items = append(items, parsed...)
			}
			i = j - 1
		}
	}
	return items
}

func looksLikeTableHeader(h, sep string) bool {
	ht := strings.TrimSpace(h)
	st := strings.TrimSpace(sep)
	if !strings.Contains(ht, "|") || !strings.Contains(st, "|") || !strings.Contains(st, "---") {
		return false
	}
	for _, cell := range splitTableRow(st) {
		c := strings.Trim(strings.TrimSpace(cell), ":-")
		if c != "" {
			return false
		}
	}
	return true
}

// splitTableRow splits a Markdown table row on unescaped pipes outside inline backtick spans.
func splitTableRow(line string) []string {
	s := strings.TrimSpace(line)
	s = strings.TrimPrefix(s, "|")
	s = strings.TrimSuffix(s, "|")
	var cells []string
	var buf strings.Builder
	inCode := false
	escaped := false
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if escaped {
			buf.WriteByte(ch)
			escaped = false
			continue
		}
		if ch == '\\' && !inCode {
			escaped = true
			continue
		}
		if ch == '`' {
			inCode = !inCode
			buf.WriteByte(ch)
			continue
		}
		if ch == '|' && !inCode {
			cells = append(cells, strings.TrimSpace(buf.String()))
			buf.Reset()
			continue
		}
		buf.WriteByte(ch)
	}
	cells = append(cells, strings.TrimSpace(buf.String()))
	return cells
}

func rowsToBoardPanes(header []string, rows [][]string, forceReaped bool, liveByID map[string]BoardLivePane) ([]BoardPaneItem, bool) {
	cols := map[string]int{
		"pane": -1, "loc": -1, "doing": -1, "dispatched": -1,
		"priority": -1, "state": -1, "call": -1, "lesson": -1,
	}
	for idx, h := range header {
		low := strings.ToLower(strings.TrimSpace(h))
		switch {
		case low == "pane" || strings.Contains(low, "窗格"):
			cols["pane"] = idx
		case low == "loc" || low == "location" || strings.Contains(low, "位置") || strings.Contains(low, "会话"):
			cols["loc"] = idx
		case strings.Contains(low, "doing") || low == "task" || strings.Contains(low, "在做什么") || strings.Contains(low, "任务"):
			cols["doing"] = idx
		case strings.Contains(low, "dispatched") || strings.Contains(low, "谁派") || strings.Contains(low, "来源"):
			cols["dispatched"] = idx
		case strings.Contains(low, "priority") || strings.Contains(low, "优先级"):
			cols["priority"] = idx
		case strings.Contains(low, "state") || strings.Contains(low, "status") || strings.Contains(low, "状态"):
			cols["state"] = idx
		case strings.Contains(low, "call") || strings.Contains(low, "等你定") || strings.Contains(low, "待定"):
			cols["call"] = idx
		case strings.Contains(low, "lesson") || strings.Contains(low, "教训"):
			cols["lesson"] = idx
		}
	}
	if cols["pane"] < 0 || (cols["doing"] < 0 && cols["state"] < 0) {
		return nil, false
	}
	cellAt := func(r []string, key string) string {
		i := cols[key]
		if i < 0 || i >= len(r) {
			return ""
		}
		return strings.TrimSpace(r[i])
	}

	var out []BoardPaneItem
	for rowIdx, r := range rows {
		paneRaw := cellAt(r, "pane")
		doing := cellAt(r, "doing")
		stateStr := cellAt(r, "state")
		if paneRaw == "" && doing == "" && stateStr == "" {
			continue
		}
		// Skip untouched seed placeholder rows.
		if isPlaceholderCell(paneRaw) || (isPlaceholderCell(doing) && isPlaceholderCell(stateStr)) {
			continue
		}

		paneIDs := dedupStrings(boardPaneIDRe.FindAllString(paneRaw, -1))
		primaryID := ""
		if len(paneIDs) == 1 {
			primaryID = paneIDs[0]
		}
		isReaped := forceReaped || strings.Contains(strings.ToLower(paneRaw), "reaped") || strings.Contains(paneRaw, "已回收")
		loc := cellAt(r, "loc")
		dispatched := cellAt(r, "dispatched")
		priority := cellAt(r, "priority")
		call := cellAt(r, "call")
		lesson := cellAt(r, "lesson")

		item := BoardPaneItem{
			ID:           fmt.Sprintf("pane-%s-%d", shortBoardHash(paneRaw+"|"+loc+"|"+doing), rowIdx),
			PaneID:       primaryID,
			PaneIDs:      paneIDs,
			Loc:          loc,
			Doing:        cleanDisplayText(doing, false),
			DispatchedBy: dispatched,
			Priority:     priority,
			State:        stateStr,
			Headline:     extractConciseHeadline(stateStr, doing),
			YourCall:     call,
			Lesson:       lesson,
			IsReaped:     isReaped,
		}

		if isReaped {
			item.Category = "reaped"
			out = append(out, item)
			continue
		}

		isGrouped := len(paneIDs) > 1
		isShellHint := isGrouped || looksLikeShellRow(doing, dispatched, stateStr)

		if primaryID != "" {
			if lp, ok := liveByID[primaryID]; ok {
				item.LivePresent = true
				item.LiveStatus = lp.Status
				item.LiveAgent = lp.Agent
				item.LiveRole = lp.Role
				item.LiveSinceSec = lp.SinceSec
				item.LiveError = lp.Error
				if item.Loc == "" && lp.Loc != "" {
					item.Loc = lp.Loc
				}
			}
		}

		switch {
		case item.LiveError != "" || item.LiveStatus == "errored" || item.LiveStatus == "waiting" || call != "":
			item.Category = "attention"
		case item.LiveStatus == "working":
			item.Category = "active"
		case item.LiveRole == "supervisor":
			item.Category = "supervisor"
		case isShellHint || (item.LivePresent && item.LiveAgent == ""):
			item.Category = "shell"
		case !item.LivePresent && primaryID != "" && len(liveByID) > 0:
			item.Category = "gone"
		default:
			item.Category = "idle"
		}
		out = append(out, item)
	}
	return out, true
}

func isPlaceholderCell(s string) bool {
	t := strings.TrimSpace(s)
	return (strings.HasPrefix(t, "_") && strings.HasSuffix(t, "_") && len(t) > 2) ||
		strings.Contains(t, "what it is doing") || strings.Contains(t, "它在做什么")
}

func looksLikeShellRow(doing, dispatched, stateStr string) bool {
	joined := strings.ToLower(doing + " " + dispatched + " " + stateStr)
	return strings.Contains(joined, "shell/工具") || strings.Contains(joined, "shell / 工具") ||
		strings.Contains(joined, "日常 shell") || strings.HasPrefix(strings.ToLower(strings.TrimSpace(stateStr)), "shell")
}

func extractConciseHeadline(stateStr, fallback string) string {
	src := strings.TrimSpace(stateStr)
	if src == "" {
		src = strings.TrimSpace(fallback)
	}
	cleaned := cleanDisplayText(src, true)
	if cleaned == "" {
		cleaned = cleanDisplayText(src, false)
	}
	return clipBoardRunes(cleaned, 140)
}

func cleanDisplayText(s string, stripAudit bool) string {
	out := strings.TrimSpace(s)
	if stripAudit {
		out = boardAuditParenRe.ReplaceAllString(out, "")
	}
	out = strings.ReplaceAll(out, "**", "")
	out = strings.Join(strings.Fields(out), " ")
	return strings.TrimSpace(out)
}

func parseHandoffGroup(title string, lines []string) BoardHandoffGroup {
	date := ""
	if m := boardDatePrefixRe.FindStringSubmatch(title); len(m) == 2 {
		date = m[1]
	}
	id := "ho-" + shortBoardHash(title)
	entries := parseHandoffBullets(lines, id)
	if entries == nil {
		entries = []BoardHandoffEntry{}
	}
	body := ""
	if len(entries) == 0 {
		body = strings.TrimSpace(strings.Join(lines, "\n"))
	}
	return BoardHandoffGroup{
		ID:      id,
		Date:    date,
		Title:   title,
		Entries: entries,
		Body:    body,
	}
}

func parseHandoffBullets(lines []string, groupID string) []BoardHandoffEntry {
	out := []BoardHandoffEntry{}
	seen := map[string]int{}
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if !strings.HasPrefix(trimmed, "- ") && !strings.HasPrefix(trimmed, "* ") {
			continue
		}
		raw := strings.TrimSpace(trimmed[2:])
		if raw == "" {
			continue
		}
		ts := ""
		rest := raw
		if m := boardTimePrefixRe.FindStringSubmatch(raw); len(m) == 3 {
			ts = m[1]
			rest = strings.TrimSpace(m[2])
		}
		headline := ""
		body := ""
		if m := boardBoldLeadRe.FindStringSubmatch(rest); len(m) == 3 {
			headline = cleanDisplayText(m[1], true)
			body = strings.TrimSpace(m[2])
		} else if idx := strings.IndexAny(rest, "：:"); idx > 0 && idx < 100 {
			headline = cleanDisplayText(rest[:idx], true)
			body = strings.TrimSpace(rest[idx+len(string(rest[idx])):])
			if strings.HasPrefix(rest[idx:], "：") {
				body = strings.TrimSpace(rest[idx+len("："):])
			}
		} else {
			headline = clipBoardRunes(cleanDisplayText(rest, true), 140)
			if len(rest) > len(headline) {
				body = rest
			}
		}
		panes := dedupStrings(boardPaneIDRe.FindAllString(raw, -1))
		out = append(out, BoardHandoffEntry{
			ID:       uniqueBoardID(seen, "he-"+shortBoardHash(groupID+"|"+ts+"|"+headline)),
			Time:     ts,
			Headline: headline,
			Body:     body,
			Panes:    panes,
		})
	}
	return out
}

func parseBoardStanding(lines []string) []BoardStandingItem {
	out := []BoardStandingItem{}
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if !strings.HasPrefix(trimmed, "- ") && !strings.HasPrefix(trimmed, "* ") {
			continue
		}
		raw := strings.TrimSpace(trimmed[2:])
		if raw == "" {
			continue
		}
		label := ""
		body := raw
		if m := boardBoldLeadRe.FindStringSubmatch(raw); len(m) == 3 {
			label = strings.TrimSpace(m[1])
			body = strings.TrimSpace(m[2])
		} else if idx := strings.Index(raw, "："); idx > 0 && idx < 60 {
			label = strings.TrimSpace(raw[:idx])
			body = strings.TrimSpace(raw[idx+len("："):])
		} else if idx := strings.Index(raw, ": "); idx > 0 && idx < 60 {
			label = strings.TrimSpace(raw[:idx])
			body = strings.TrimSpace(raw[idx+2:])
		}
		if label == "" {
			label = clipBoardRunes(cleanDisplayText(raw, false), 40)
		}
		out = append(out, BoardStandingItem{
			ID:    "st-" + shortBoardHash(label),
			Label: label,
			Body:  body,
		})
	}
	return out
}

func dedupStrings(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, s := range in {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

func shortBoardHash(s string) string {
	sum := sha1.Sum([]byte(s))
	return hex.EncodeToString(sum[:])[:10]
}

func uniqueBoardID(seen map[string]int, base string) string {
	seen[base]++
	if seen[base] == 1 {
		return base
	}
	return fmt.Sprintf("%s-%d", base, seen[base])
}

func clipBoardRunes(s string, max int) string {
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	return string([]rune(s)[:max]) + "…"
}
