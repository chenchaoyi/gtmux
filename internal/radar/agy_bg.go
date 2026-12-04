package radar

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/chenchaoyi/gtmux/internal/state"
)

var (
	reAgyANSI            = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]`)
	reAgyTasksFooter     = regexp.MustCompile(`(\d+)\s*task\(s\)\s*·\s*/tasks`)
	reAgySubagentsFooter = regexp.MustCompile(`(\d+)\s*subagent\(s\)`)
	reAgyRunningHead     = regexp.MustCompile(`●\s*\[\d{2}:\d{2}:\d{2}\]\s*`)
	reAgySubagentHead    = regexp.MustCompile(`●\s*Agent\(`)
)

const agyScreenLabelMax = 80

// parseAgyScreenBackground inspects a captured Antigravity (`agy`) TUI frame for both
// its live TaskManager status footer (`N task(s) · /tasks` + `● [HH:MM:SS] <cmd> running`)
// and its parallel subagent status footer (`N subagent(s)` + `● Agent(<type>: <role>) · ...`).
// All patterns tolerate terminal soft-wrapping across narrow mobile viewports (e.g.
// `1 task(s) · /\ntasks`, `3 subage\nnt(s)`, and wrapped `● Agent(...)` banners).
//
// `settledZero` is true when the frame positively displays agy's idle footer (`? for shortcuts`)
// without an active turn (`esc to cancel`) and without either `task(s) · /tasks`,
// `subagent(s)`, or live running banners, allowing a stale on-disk `bg/<pane>` marker
// to be cleared once background work finishes while idle.
func parseAgyScreenBackground(frame string) (count int, label string, items []state.BackgroundItem, settledZero bool) {
	if strings.TrimSpace(frame) == "" {
		return 0, "", nil, false
	}
	clean := reAgyANSI.ReplaceAllString(frame, "")
	clean = strings.ReplaceAll(clean, "\r\n", "\n")
	lines := strings.Split(clean, "\n")

	// Inspect the bottom 16 non-empty lines for the status bar, removing soft-wrap newlines.
	var tail []string
	for i := len(lines) - 1; i >= 0 && len(tail) < 16; i-- {
		if strings.TrimSpace(lines[i]) != "" {
			tail = append([]string{lines[i]}, tail...)
		}
	}
	joinedTail := strings.Join(tail, "")
	var taskCount, subagentCount int
	if m := reAgyTasksFooter.FindStringSubmatch(joinedTail); len(m) == 2 {
		if n, err := strconv.Atoi(m[1]); err == nil && n > 0 {
			taskCount = n
		}
	}
	if m := reAgySubagentsFooter.FindStringSubmatch(joinedTail); len(m) == 2 {
		if n, err := strconv.Atoi(m[1]); err == nil && n > 0 {
			subagentCount = n
		}
	}
	count = taskCount + subagentCount

	// Extract all visible live background banners (`● Agent(...)` and `● [HH:MM:SS] ... running`).
	items = extractAgyRunningItems(lines)
	if count == 0 && len(items) > 0 {
		count = len(items)
	}
	if count == 0 {
		hasShortcuts := strings.Contains(joinedTail, "? for shortcuts")
		turnActive := strings.Contains(joinedTail, "esc to cancel")
		return 0, "", nil, hasShortcuts && !turnActive
	}

	if len(items) > 0 {
		label = items[len(items)-1].Label
	}
	return count, label, items, false
}

func extractAgyRunningItems(lines []string) []state.BackgroundItem {
	// Scan the tail of the captured frame (subagent/task banners sit near the composer).
	startIdx := 0
	if len(lines) > 60 {
		startIdx = len(lines) - 60
	}
	var items []state.BackgroundItem
	for i := startIdx; i < len(lines); i++ {
		line := lines[i]
		if reAgySubagentHead.MatchString(line) {
			block, next := collectAgyBannerBlock(lines, i)
			if item, ok := parseAgySubagentBanner(block); ok {
				items = append(items, item)
			}
			i = next - 1
			continue
		}
		if reAgyRunningHead.MatchString(line) {
			block, next := collectAgyBannerBlock(lines, i)
			if item, ok := parseAgyTaskBanner(block); ok {
				items = append(items, item)
			}
			i = next - 1
		}
	}
	return items
}

func collectAgyBannerBlock(lines []string, start int) (string, int) {
	var block strings.Builder
	end := start + 1
	for i := start; i < len(lines) && i < start+12; i++ {
		trimmed := strings.TrimSpace(lines[i])
		if i > start {
			if trimmed == "" || isAgyRuleLine(trimmed) ||
				strings.HasPrefix(trimmed, "? for shortcuts") ||
				strings.HasPrefix(trimmed, ">") ||
				strings.HasPrefix(trimmed, "●") {
				break
			}
		}
		block.WriteString(lines[i])
		end = i + 1
	}
	return block.String(), end
}

func parseAgyTaskBanner(raw string) (state.BackgroundItem, bool) {
	loc := reAgyRunningHead.FindStringIndex(raw)
	if loc == nil {
		return state.BackgroundItem{}, false
	}
	text := strings.TrimSpace(raw[loc[1]:])
	if strings.HasSuffix(text, "running") {
		text = strings.TrimSpace(strings.TrimSuffix(text, "running"))
	}
	text = clampAgyScreenLabel(strings.Join(strings.Fields(text), " "))
	if text == "" {
		return state.BackgroundItem{}, false
	}
	return state.BackgroundItem{Kind: "task", Label: text}, true
}

// parseAgySubagentBanner parses lines such as:
// `● Agent(research: Web and CLI Settings Auditor) · Gemini 4 Neon Reading file · 1m50s`
// into Kind="subagent", Label="Web and CLI Settings Auditor", Detail="Gemini 4 Neon Reading file · 1m50s".
func parseAgySubagentBanner(raw string) (state.BackgroundItem, bool) {
	loc := reAgySubagentHead.FindStringIndex(raw)
	if loc == nil {
		return state.BackgroundItem{}, false
	}
	rest := raw[loc[1]:]
	closeIdx := strings.IndexByte(rest, ')')
	if closeIdx < 0 {
		return state.BackgroundItem{}, false
	}
	head := strings.Join(strings.Fields(rest[:closeIdx]), " ")
	if _, role, found := strings.Cut(head, ":"); found && strings.TrimSpace(role) != "" {
		head = strings.TrimSpace(role)
	}
	head = clampAgyScreenLabel(head)
	if head == "" {
		head = "subagent"
	}
	detail := strings.TrimSpace(rest[closeIdx+1:])
	detail = strings.TrimLeft(detail, " ·•-|")
	detail = clampAgyScreenLabel(strings.Join(strings.Fields(detail), " "))
	return state.BackgroundItem{
		Kind:   "subagent",
		Label:  head,
		Detail: detail,
	}, true
}

func clampAgyScreenLabel(text string) string {
	runes := []rune(strings.TrimSpace(text))
	if len(runes) > agyScreenLabelMax {
		return strings.TrimSpace(string(runes[:agyScreenLabelMax-1])) + "…"
	}
	return string(runes)
}

func isAgyRuleLine(s string) bool {
	if len(s) < 6 {
		return false
	}
	for _, r := range s {
		if r != '─' && r != '-' && r != '━' {
			return false
		}
	}
	return true
}

// agyScreenIsIdleComposer reports whether a captured Antigravity TUI frame
// positively shows its idle composer (`? for shortcuts` without `esc to cancel`),
// regardless of whether background tasks or subagents are still running.
// Used so subtree CPU or TUI banner repaints from background work do not
// override a completed `Stop` marker back to `working`.
func agyScreenIsIdleComposer(frame string) bool {
	if strings.TrimSpace(frame) == "" {
		return false
	}
	clean := reAgyANSI.ReplaceAllString(frame, "")
	clean = strings.ReplaceAll(clean, "\r\n", "\n")
	lines := strings.Split(clean, "\n")
	var tail []string
	for i := len(lines) - 1; i >= 0 && len(tail) < 16; i-- {
		if strings.TrimSpace(lines[i]) != "" {
			tail = append([]string{lines[i]}, tail...)
		}
	}
	joinedTail := strings.Join(tail, "")
	return strings.Contains(joinedTail, "? for shortcuts") && !strings.Contains(joinedTail, "esc to cancel")
}

func reconcileAgyBackground(paneID, frame string, bg bool, bgCount int, bgText string, bgItems []state.BackgroundItem) (bool, int, string, []state.BackgroundItem) {
	screenCount, screenLabel, screenItems, settledZero := parseAgyScreenBackground(frame)
	if screenCount > 0 {
		items := bgItems
		if len(screenItems) > 0 {
			// Live screen items include real-time activity/elapsed details (e.g.
			// "Reading file · 1m50s"); preserve fuller hook labels if any banner was clipped.
			items = mergeAgyBackgroundItems(bgItems, screenItems)
		}
		label := bgText
		if label == "" {
			label = screenLabel
		}
		if label == "" && len(items) > 0 {
			label = items[len(items)-1].Label
		}
		return true, screenCount, label, items
	}
	if bg && settledZero {
		state.ClearBackground(paneID)
		return false, 0, "", nil
	}
	return bg, bgCount, bgText, bgItems
}

// mergeAgyBackgroundItems enriches live screen items with unclipped hook labels when a
// screen task banner was truncated by terminal width, while keeping screen-provided live
// status/elapsed details and order.
func mergeAgyBackgroundItems(hookItems, screenItems []state.BackgroundItem) []state.BackgroundItem {
	if len(hookItems) == 0 {
		return screenItems
	}
	out := make([]state.BackgroundItem, len(screenItems))
	for i, s := range screenItems {
		merged := s
		for _, h := range hookItems {
			if h.Kind != "" && s.Kind != "" && h.Kind != s.Kind {
				continue
			}
			if h.Label != "" && s.Label != "" {
				sPrefix := strings.TrimSuffix(s.Label, "…")
				hCompact := strings.ReplaceAll(h.Label, " ", "")
				sCompact := strings.ReplaceAll(sPrefix, " ", "")
				if (strings.HasPrefix(h.Label, sPrefix) && len(h.Label) > len(s.Label)) ||
					(sCompact != "" && strings.HasPrefix(hCompact, sCompact) && len(hCompact) >= len(sCompact)) {
					merged.Label = h.Label
					break
				}
			}
		}
		out[i] = merged
	}
	return out
}
