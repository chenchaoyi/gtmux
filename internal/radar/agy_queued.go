package radar

import (
	"regexp"
	"strings"
	"unicode"
)

var (
	reAgyQueuedAltM  = regexp.MustCompile(`(?i)\(\s*alt\+m\s+to\s+send\s+immediately\s*\)\s*$`)
	reAgyEditQueued  = regexp.MustCompile(`(?i)press\s+up\s+to\s+edit\s+queued\s+messages`)
	reAgyThoughtLine = regexp.MustCompile(`(?i)^▸\s*thought\s+for\b`)
)

const (
	agyQueuedMaxItems = 8
	agyQueuedMaxRunes = 240
	agyQueuedMaxWrap  = 12
)

// parseAgyQueuedMessages extracts user messages queued inside Antigravity's TUI
// while a turn is active. Antigravity renders queued messages contiguously
// directly above the composer top rule as `▸ <text> (alt+m to send immediately)`
// alongside the footer hint `Press up to edit queued messages`, and does not
// persist them to transcript.jsonl until the active turn finishes and dequeues
// them. Scanning strictly upward from the composer top rule prevents historical
// `▸` web-search citations or `▸ Thought for ...` headers earlier in scrollback
// from being misclassified as queued messages.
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

	// Locate the bottom-most composer prompt (`>`) and step directly above its top rule.
	limit := -1
	for i := len(lines) - 1; i >= 0; i-- {
		if strings.HasPrefix(strings.TrimSpace(lines[i]), ">") {
			limit = i
			break
		}
	}
	if limit <= 0 {
		return nil
	}
	bandEnd := limit - 1
	for bandEnd >= 0 && strings.TrimSpace(lines[bandEnd]) == "" {
		bandEnd--
	}
	for bandEnd >= 0 && isAgyRuleLine(strings.TrimSpace(lines[bandEnd])) {
		bandEnd--
	}
	if bandEnd < 0 {
		return nil
	}

	// Walk upward through the contiguous queued-messages band immediately above
	// the composer top rule, stopping at the first boundary (blank line, rule,
	// braille spinner, status marker, or thought disclosure header).
	var revOut []string
	var contRev []string
	for i := bandEnd; i >= 0 && len(revOut) < agyQueuedMaxItems; i-- {
		trimmed := strings.TrimSpace(lines[i])
		if isAgyQueuedBoundary(trimmed) {
			break
		}
		if strings.HasPrefix(trimmed, "▸") {
			parts := make([]string, 0, len(contRev)+1)
			if first := strings.TrimSpace(strings.TrimPrefix(trimmed, "▸")); first != "" {
				parts = append(parts, first)
			}
			for k := len(contRev) - 1; k >= 0; k-- {
				parts = append(parts, contRev[k])
			}
			contRev = nil

			joined := joinAgyWrappedLines(parts)
			hasAltM := reAgyQueuedAltM.MatchString(joined)
			if !hasAltM && !hasFooterHint {
				break
			}
			text := strings.TrimSpace(reAgyQueuedAltM.ReplaceAllString(joined, ""))
			if text == "" {
				continue
			}
			runes := []rune(text)
			if len(runes) > agyQueuedMaxRunes {
				text = strings.TrimSpace(string(runes[:agyQueuedMaxRunes-1])) + "…"
			}
			revOut = append(revOut, text)
			continue
		}
		contRev = append(contRev, trimmed)
		if len(contRev) > agyQueuedMaxWrap {
			break
		}
	}
	if len(revOut) == 0 {
		return nil
	}
	for l, r := 0, len(revOut)-1; l < r; l, r = l+1, r-1 {
		revOut[l], revOut[r] = revOut[r], revOut[l]
	}
	return revOut
}

// isAgyQueuedBoundary reports whether a trimmed line cannot belong to the
// contiguous queued-messages block directly above Antigravity's composer rule.
func isAgyQueuedBoundary(trimmed string) bool {
	if trimmed == "" || isAgyRuleLine(trimmed) || reAgyThoughtLine.MatchString(trimmed) {
		return true
	}
	if strings.HasPrefix(trimmed, "●") || strings.HasPrefix(trimmed, "○") ||
		strings.HasPrefix(trimmed, "✓") || strings.HasPrefix(trimmed, "✗") ||
		strings.HasPrefix(trimmed, "…") || strings.HasPrefix(trimmed, ">") ||
		strings.HasPrefix(trimmed, "? for shortcuts") || strings.HasPrefix(trimmed, "Press up to edit") {
		return true
	}
	for _, r := range trimmed {
		// Braille Patterns (U+2800..U+28FF) are Antigravity's active turn spinner.
		return r >= 0x2800 && r <= 0x28FF
	}
	return false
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
