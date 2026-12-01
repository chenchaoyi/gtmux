package radar

import (
	"regexp"
	"strings"
	"unicode"
)

var (
	reAgyQueuedAltM = regexp.MustCompile(`(?i)\(\s*alt\+m\s+to\s+send\s+immediately\s*\)\s*$`)
	reAgyEditQueued = regexp.MustCompile(`(?i)press\s+up\s+to\s+edit\s+queued\s+messages`)
)

const (
	agyQueuedMaxItems = 8
	agyQueuedMaxRunes = 240
)

// parseAgyQueuedMessages extracts user messages queued inside Antigravity's TUI
// while a turn is active. Antigravity renders queued messages directly above the
// composer rule as `▸ <text> (alt+m to send immediately)` alongside the footer
// hint `Press up to edit queued messages`, and does not persist them to
// transcript.jsonl until the active turn finishes and dequeues them.
func parseAgyQueuedMessages(frame string) []string {
	if strings.TrimSpace(frame) == "" {
		return nil
	}
	clean := reAgyANSI.ReplaceAllString(frame, "")
	clean = strings.ReplaceAll(clean, "\r\n", "\n")
	lines := strings.Split(clean, "\n")

	// Check the bottom 20 non-empty lines for the queued-messages footer hint,
	// tolerating soft-wrapping across narrow mobile viewports.
	var tail []string
	for i := len(lines) - 1; i >= 0 && len(tail) < 20; i-- {
		if t := strings.TrimSpace(lines[i]); t != "" {
			tail = append([]string{t}, tail...)
		}
	}
	hasFooterHint := reAgyEditQueued.MatchString(strings.Join(tail, " "))

	// Only inspect lines above the composer prompt (`>`) so ordinary prose is ignored.
	limit := len(lines)
	for i := len(lines) - 1; i >= 0; i-- {
		trimmed := strings.TrimSpace(lines[i])
		if strings.HasPrefix(trimmed, ">") {
			limit = i
			break
		}
	}

	var out []string
	for i := 0; i < limit && len(out) < agyQueuedMaxItems; i++ {
		trimmed := strings.TrimSpace(lines[i])
		if !strings.HasPrefix(trimmed, "▸") {
			continue
		}
		var parts []string
		first := strings.TrimSpace(strings.TrimPrefix(trimmed, "▸"))
		if first != "" {
			parts = append(parts, first)
		}
		j := i + 1
		for ; j < limit && j < i+12; j++ {
			next := strings.TrimSpace(lines[j])
			if next == "" || isAgyRuleLine(next) || strings.HasPrefix(next, "▸") ||
				strings.HasPrefix(next, "●") || strings.HasPrefix(next, ">") ||
				strings.HasPrefix(next, "? for shortcuts") || strings.HasPrefix(next, "Press up to edit") {
				break
			}
			parts = append(parts, next)
		}
		i = j - 1
		joined := joinAgyWrappedLines(parts)
		hasAltM := reAgyQueuedAltM.MatchString(joined)
		if !hasAltM && !hasFooterHint {
			continue
		}
		text := strings.TrimSpace(reAgyQueuedAltM.ReplaceAllString(joined, ""))
		if text == "" {
			continue
		}
		runes := []rune(text)
		if len(runes) > agyQueuedMaxRunes {
			text = strings.TrimSpace(string(runes[:agyQueuedMaxRunes-1])) + "…"
		}
		out = append(out, text)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// joinAgyWrappedLines rejoins soft-wrapped terminal lines without inserting
// spurious spaces between adjacent CJK characters.
func joinAgyWrappedLines(parts []string) string {
	if len(parts) == 0 {
		return ""
	}
	var b strings.Builder
	for idx, p := range parts {
		if p == "" {
			continue
		}
		if b.Len() > 0 && idx > 0 {
			prevRunes := []rune(b.String())
			nextRunes := []rune(p)
			if len(prevRunes) > 0 && len(nextRunes) > 0 {
				if !isCJK(prevRunes[len(prevRunes)-1]) || !isCJK(nextRunes[0]) {
					b.WriteByte(' ')
				}
			}
		}
		b.WriteString(p)
	}
	return strings.TrimSpace(b.String())
}

func isCJK(r rune) bool {
	return unicode.Is(unicode.Han, r) || unicode.Is(unicode.Hiragana, r) || unicode.Is(unicode.Katakana, r) ||
		(r >= 0x3000 && r <= 0x303F) || (r >= 0xFF00 && r <= 0xFFEF)
}
