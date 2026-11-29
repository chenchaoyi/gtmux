package radar

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/chenchaoyi/gtmux/internal/state"
)

var (
	reAgyANSI        = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]`)
	reAgyTasksFooter = regexp.MustCompile(`(\d+)\s*task\(s\)\s*·\s*/tasks`)
	reAgyRunningHead = regexp.MustCompile(`●\s*\[\d{2}:\d{2}:\d{2}\]\s*`)
)

const agyScreenLabelMax = 80

// parseAgyScreenBackground inspects a captured Antigravity (`agy`) TUI frame for its
// live TaskManager status footer (`N task(s) · /tasks`) and active task banner
// (`● [HH:MM:SS] <cmd> running`). Both patterns tolerate terminal soft-wrapping across
// narrow mobile viewports (e.g. `1 task(s) · /\ntasks` and `... ru\nnning`).
//
// `settledZero` is true when the frame positively displays agy's idle footer (`? for shortcuts`)
// without an active turn (`esc to cancel`) and without `task(s) · /tasks`, allowing a stale
// on-disk `bg/<pane>` marker to be cleared if a background task finished while idle.
func parseAgyScreenBackground(frame string) (count int, label string, settledZero bool) {
	if strings.TrimSpace(frame) == "" {
		return 0, "", false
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
	if m := reAgyTasksFooter.FindStringSubmatch(joinedTail); len(m) == 2 {
		if n, err := strconv.Atoi(m[1]); err == nil && n > 0 {
			count = n
		}
	}
	if count == 0 {
		hasShortcuts := strings.Contains(joinedTail, "? for shortcuts")
		turnActive := strings.Contains(joinedTail, "esc to cancel")
		return 0, "", hasShortcuts && !turnActive
	}

	// Extract the most recent `● [HH:MM:SS] <description> running` block above the prompt.
	label = extractAgyRunningBanner(lines)
	return count, label, false
}

func extractAgyRunningBanner(lines []string) string {
	start := -1
	for i := len(lines) - 1; i >= 0; i-- {
		if reAgyRunningHead.MatchString(lines[i]) {
			start = i
			break
		}
	}
	if start < 0 {
		return ""
	}
	var block strings.Builder
	for i := start; i < len(lines) && i < start+12; i++ {
		trimmed := strings.TrimSpace(lines[i])
		if i > start && (trimmed == "" || isAgyRuleLine(trimmed) || strings.HasPrefix(trimmed, "? for shortcuts") || strings.HasPrefix(trimmed, ">")) {
			break
		}
		block.WriteString(lines[i])
	}
	text := block.String()
	loc := reAgyRunningHead.FindStringIndex(text)
	if loc == nil {
		return ""
	}
	text = strings.TrimSpace(text[loc[1]:])
	if strings.HasSuffix(text, "running") {
		text = strings.TrimSpace(strings.TrimSuffix(text, "running"))
	}
	text = strings.Join(strings.Fields(text), " ")
	runes := []rune(text)
	if len(runes) > agyScreenLabelMax {
		text = strings.TrimSpace(string(runes[:agyScreenLabelMax-1])) + "…"
	}
	return text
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
// regardless of whether background tasks (`N task(s) · /tasks`) are still running.
// Used so subtree CPU or TUI banner repaints from background commands do not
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

func reconcileAgyBackground(paneID, frame string, bg bool, bgCount int, bgText string) (bool, int, string) {
	screenCount, screenLabel, settledZero := parseAgyScreenBackground(frame)
	if screenCount > 0 {
		label := bgText
		if label == "" {
			label = screenLabel
		}
		return true, screenCount, label
	}
	if bg && settledZero {
		state.ClearBackground(paneID)
		return false, 0, ""
	}
	return bg, bgCount, bgText
}
