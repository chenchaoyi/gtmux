// Package dispatch implements verified task delivery to a coding-agent pane —
// the machinery behind `gtmux spawn` and `gtmux send`'s default verify. Its
// centerpiece is Deliver: paste the task, then confirm it actually LANDED, with
// deterministic hook evidence preferred and a hardened screen-read as a fallback.
// All I/O is injected (see IO), so the whole state machine is unit-testable
// without tmux — the CLI stays cgo-free.
package dispatch

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/chenchaoyi/gtmux/internal/ansi"
	"github.com/chenchaoyi/gtmux/internal/prompt"
)

// DraftOfColored answers "is there an unsubmitted draft in this pane's input box?".
//
// It takes a COLOR capture (`capture-pane -e`) and is the ONLY answer to that question.
// A plain-capture twin existed and was deleted in the 2026-09-07 audit: it had no caller
// left, and keeping it around was a trap rather than a convenience — the plain capture
// strips the SGR-faint markers, so Claude's dim ghost suggestion reads as a typed draft,
// which is exactly the v0.46.2 bug where every send refused with "someone is typing".
// Anything asking about a draft wants this function, or `BoxEmpty` above it.
//
// Given a COLOR capture (`capture-pane -e`),
// it EXCLUDES any text the agent renders FAINT (SGR 2) before locating the draft — that
// is Claude Code's suggested-next-command GHOST text (a dim autosuggestion that needs a
// key to accept), which is NOT user input. It also excludes uniform muted-color empty-box
// placeholders (such as Antigravity CLI's truecolor mode hint matching its `? for shortcuts`
// footer) when no unstyled user input is present. Real user input uses normal/active
// brightness, so excluding faint and uniform muted placeholders never hides real drafts.
// Callers that match a SPECIFIC payload (Deliver's verify, the wake-ack `#id`) keep using
// plain SplitInputRegion.
func DraftOfColored(coloredCapture string) (draft string, structured bool) {
	_, draft, structured = SplitInputRegion(ansi.StripDroppingFaint(coloredCapture))
	if structured && draft != "" && isMutedPlaceholderDraft(coloredCapture, draft) {
		return "", true
	}
	return draft, structured
}

// SplitInputRegion divides a full-screen capture into the HISTORY region (the
// conversation transcript, above the input box) and the DRAFT region (what sits in
// the input box, not yet submitted). Most agent TUIs (Claude Code, Codex) draw a
// box around the input; its top/bottom borders are the structural separator, so
// "❯ text" inside the box is unambiguously a DRAFT — not something already
// submitted. This is the fix for the "is ❯ text draft or sent?" ambiguity.
//
// Location, not a fixed offset: we find the LAST box (its bottom border scanning up,
// then its top border) and take the lines between the borders as the draft. History
// is everything above the top border. When no box is present (a plain readline
// prompt), degrade to: draft = the tail from the last prompt marker.
//
// `structured` reports whether a real input region (box or recognized prompt) was
// found. When false, the capture has no locatable draft (e.g. a plain shell prompt),
// so a caller MUST NOT treat an empty draft as a fragment — there's nothing to
// destroy-and-retry; post-submit verification decides instead.
//
// Exported because the HQ wake channel's ack needs the same distinction: a batch id
// found in the DRAFT means the paste landed but the Enter did not — the opposite of
// delivered.
func SplitInputRegion(capture string) (history, draft string, structured bool) {
	lines := strings.Split(capture, "\n")
	// Find the bottom border: the last box-border line in the capture.
	bottom := -1
	for i := len(lines) - 1; i >= 0; i-- {
		if isBoxBorder(lines[i]) {
			bottom = i
			break
		}
	}
	if bottom < 0 {
		return splitByPrompt(lines)
	}
	// A prompt line BELOW the last border means that border is not the input box's: it is
	// a box the transcript is showing — Claude's input box in a captured pane that Codex
	// printed as tool output, say — and the real composer is the prompt underneath. Taking
	// the quoted box for the input region put the wake id that HQ had queued or received
	// in neither region, and every such wake was re-pasted and then dropped as unconfirmed
	// although it had arrived (2026-10-03, six times).
	for _, l := range lines[bottom+1:] {
		if isPromptLine(l) {
			return splitByPrompt(lines)
		}
	}
	// Find the top border: the next box-border above the bottom one.
	top := -1
	for i := bottom - 1; i >= 0; i-- {
		if isBoxBorder(lines[i]) {
			top = i
			break
		}
	}
	if top < 0 {
		// A single border, two shapes:
		//   - a left-edge box CLOSED by a bottom rule (opencode: "┃  text" lines above
		//     a "╹▀▀▀" border) — the draft is the ┃/│-prefixed block ABOVE the border;
		//   - a lone TOP rule over the input — the draft is BELOW it.
		if edge := leftEdgeBlockStart(lines, bottom); edge >= 0 {
			return strings.Join(lines[:edge], "\n"), stripBoxChrome(lines[edge:bottom]), true
		}
		return strings.Join(lines[:bottom], "\n"), stripBoxChrome(lines[bottom+1:]), true
	}
	if !anyPromptLine(lines[top+1 : bottom]) {
		if prevTop := adjacentUpperPromptBox(lines, top); prevTop >= 0 {
			return strings.Join(lines[:prevTop], "\n"), stripBoxChrome(lines[prevTop+1 : top]), true
		}
	}
	history = strings.Join(lines[:top], "\n")
	draft = stripBoxChrome(lines[top+1 : bottom])
	return history, draft, true
}

// maxComposerBoxLines bounds how far above an auxiliary drawer border we scan for the
// real prompt composer's top border. Real composers are compact; conversation transcripts
// higher up must not be mistaken for an adjacent composer box.
const maxComposerBoxLines = 32

func anyPromptLine(lines []string) bool {
	for _, l := range lines {
		if isPromptLine(l) {
			return true
		}
	}
	return false
}

// adjacentUpperPromptBox detects a stacked two-box footer where an agent TUI (such as
// Antigravity CLI with background tasks running) renders a non-prompt task/status drawer
// box directly beneath the real prompt-bearing composer box. It returns the upper box's
// top border index only when the nearest border within maxComposerBoxLines above lowerTop
// encloses a region whose first non-empty line is a recognized prompt marker.
func adjacentUpperPromptBox(lines []string, lowerTop int) int {
	limit := max(0, lowerTop-maxComposerBoxLines)
	prevTop := -1
	for i := lowerTop - 1; i >= limit; i-- {
		if isBoxBorder(lines[i]) {
			prevTop = i
			break
		}
	}
	if prevTop < 0 {
		return -1
	}
	for _, l := range lines[prevTop+1 : lowerTop] {
		if strings.TrimSpace(l) == "" {
			continue
		}
		if isPromptLine(l) {
			return prevTop
		}
		return -1
	}
	return -1
}

// splitByPrompt is the no-box degrade path: the draft is the tail starting at the
// last prompt marker line ("❯ ", "> ", "│ > "), history is everything before it.
// structured is false when NO prompt marker is found (a plain shell), so the caller
// won't misread "no draft" as a fragment.
func splitByPrompt(lines []string) (history, draft string, structured bool) {
	mark := -1
	for i := len(lines) - 1; i >= 0; i-- {
		if isPromptLine(lines[i]) {
			mark = i
			break
		}
	}
	// Codex indents continuation rows. Quoted text may itself begin
	// with a prompt glyph, even after a blank paragraph.
	if mark >= 0 && strings.HasPrefix(lines[mark], "  ") {
		for j := mark - 1; j >= 0; j-- {
			if strings.HasPrefix(lines[j], "›") && isPromptLine(lines[j]) {
				mark = j
				break
			}
			if strings.TrimSpace(lines[j]) != "" && !strings.HasPrefix(lines[j], "  ") {
				break
			}
		}
	}
	if mark < 0 {
		// No structure at all — treat the whole capture as history (nothing is
		// confidently a draft), so a landing must show up in history to count.
		return strings.Join(lines, "\n"), "", false
	}
	// An empty line separates the composer from status, but may also
	// separate paragraphs inside the composer. Peel only known footer rows.
	end := mark + 1
	for end < len(lines) && strings.TrimSpace(lines[end]) != "" {
		end++
	}
	tail := lines[end:]
	if strings.HasPrefix(strings.TrimSpace(lines[mark]), "›") && end < len(lines) {
		last := len(lines)
		for last > end && strings.TrimSpace(lines[last-1]) == "" {
			last--
		}
		footer := last
		for footer > end {
			row := strings.TrimSpace(lines[footer-1])
			switch {
			case codexStatus.MatchString(row):
				footer--
			case footer >= end+2 && strings.HasSuffix(strings.TrimSpace(lines[footer-2]), "/") && codexStatus.MatchString(strings.TrimSpace(lines[footer-2])) && strings.HasPrefix(lines[footer-1], "  ") && !strings.ContainsAny(row, " ⚠"):
				// A narrow Codex status row wraps the working directory after a slash.
				footer -= 2
			case footer >= end+2 && strings.HasPrefix(strings.TrimSpace(lines[footer-2]), "⚠ ") && codexStatus.MatchString(strings.TrimSpace(lines[footer-2])+" "+row):
				footer -= 2
			default:
				return splitCodexPrompt(lines, mark, end, last, footer)
			}
		}
		return splitCodexPrompt(lines, mark, end, last, footer)
	}
	if looksLikePostPromptTurnOutput(tail) {
		return strings.Join(lines, "\n"), "", false
	}
	return strings.Join(lines[:mark], "\n"), stripBoxChrome(lines[mark:end]), true
}

// Codex can right-align the F2 counter on the same row as shortcut
// hints when the composer is idle. Both components must match in full.
const (
	codexHints   = `(?:← for agents(?: · \? for shortcuts)?|\? for shortcuts)`
	codexCounter = `⚠ [0-9]+ warnings? · [fF]2 to view`
	codexModel   = `(?i:gpt-[^ ]+|o[0-9]+)(?: .*)? · .+|(?i:gpt-[^ ]+ (?:low|medium|high|xhigh))(?:/|~/).+`
)

var codexStatus = regexp.MustCompile(`^(?:` + codexHints + `(?: +` + codexCounter + `)?|` + codexCounter + `|` + codexModel + `)$`)

func looksLikePostPromptTurnOutput(tail []string) bool {
	if len(tail) == 0 {
		return false
	}
	if prompt.WaitingOptions(strings.Join(tail, "\n")) != nil {
		return true
	}
	for _, raw := range tail {
		t := strings.TrimSpace(raw)
		if t == "" {
			continue
		}
		for _, prefix := range []string{"○ ", "● ", "⏺ ", "⚠ ", "✦ ", "⟣ ", "Error ID:", "• Ran ", "• Edited ", "• Worked for ", "✻ "} {
			if strings.HasPrefix(t, prefix) {
				return true
			}
		}
	}
	return false
}

// labeledBorderMinRun is the shortest CONTIGUOUS run of horizontal rule characters that
// makes a line carrying label text still a border. A titled box rule (Claude Code 2.x
// titles the input box, e.g. "──────── SAT ──" or "──── Context left …: 41% ──") always
// spans much of the width, so its rule run is long; a real content line has at most a
// stray dash or two scattered among its text, never an 8-long run. 8 sits far below any
// real border and far above any content line.
const labeledBorderMinRun = 8

// isBoxBorder reports whether a line is a horizontal box-drawing border (the top/bottom
// of an input box): a horizontal box-drawing RUN (with corners, pipes, and spacing),
// long enough not to be a stray single glyph. A pure content line ("│ > hello │") has no
// rule and is NOT a border. A TITLED rule ("──── SAT ──") IS a border — the label is
// tolerated only when a long contiguous rule run is present, because a mis-recognized
// titled top border was splitting the draft into the status footer and failing every
// send into a Claude Code 2.x pane ("the input box didn't confirm the full message").
func isBoxBorder(line string) bool {
	t := strings.TrimSpace(line)
	if utf8.RuneCountInString(t) < 3 {
		return false
	}
	horiz, label, run, maxRun := 0, 0, 0, 0
	for _, r := range t {
		switch r {
		case '─', '━', '═', '╌', '╍', '┄', '┅', '┈', '┉',
			// half-block rules some TUIs draw the input box with (opencode's
			// bottom border is "╹▀▀▀▀…"). NOT the full block '█', which the
			// opencode/ASCII banners are made of — those must stay non-borders.
			'▀', '▄', '▔', '▁':
			horiz++
			run++
			if run > maxRun {
				maxRun = run
			}
		case '╭', '╮', '╰', '╯', '┌', '┐', '└', '┘', '├', '┤', '┬', '┴', '┼',
			'│', '┃', '║', '╹', '╻', '╺', '╸', ' ', '\t':
			// allowed border furniture, but not itself a "horizontal run"
			run = 0
		default:
			label++ // embedded label text (a titled box rule, e.g. "──── SAT ──")
			run = 0
		}
	}
	if horiz < 2 { // require a real horizontal run, not just corners/pipes
		return false
	}
	// A pure rule / furniture line is a border (the original behavior). A line that ALSO
	// carries label text is a border only if it has a long CONTIGUOUS rule run — the
	// title of a box, not a content line that happens to hold a dash or two.
	return label == 0 || maxRun >= labeledBorderMinRun
}

// leftEdgeBlockStart returns the first index of the consecutive block of left-edge
// box lines ("┃ …" / "│ …") immediately above the border at `bottom`, or -1 when the
// line directly above the border is not a left-edge line (so the border is a plain
// top rule, not the bottom of a left-edge box). This locates opencode's composer,
// whose input box is drawn with a left ┃ edge and a ╹▀▀▀ bottom rule but NO top rule.
func leftEdgeBlockStart(lines []string, bottom int) int {
	isLeftEdge := func(s string) bool {
		t := strings.TrimSpace(s)
		return strings.HasPrefix(t, "┃") || strings.HasPrefix(t, "│")
	}
	if bottom-1 < 0 || !isLeftEdge(lines[bottom-1]) {
		return -1
	}
	start := bottom - 1
	for start-1 >= 0 && isLeftEdge(lines[start-1]) {
		start--
	}
	return start
}

// isPromptLine reports whether a line looks like an input prompt (a leading ❯/›/>,
// optionally wrapped in a box pipe). Used only on the no-box degrade path.
func isPromptLine(line string) bool {
	t := strings.TrimSpace(line)
	t = strings.TrimPrefix(t, "│")
	t = strings.TrimPrefix(t, "┃")
	t = strings.TrimSpace(t)
	for _, p := range []string{"❯", "›", ">", "▌"} {
		if strings.HasPrefix(t, p) {
			return true
		}
	}
	return false
}

// stripBoxChrome removes leading/trailing box pipes and prompt markers from draft
// lines so the residual is the user's actual draft text, then joins them. Prompt
// markers (❯, ›, >) appear only on the composer's first non-empty row; stripping them
// on continuation rows corrupts wrapped user/wake payloads that happen to wrap a
// literal ❯/›/> onto a subsequent row (especially the final row, which TrimSpace then
// drops). Outer box walls (│, ┃) and gutter bars (▌) still strip per row.
func stripBoxChrome(lines []string) string {
	var out []string
	promptDone := false
	for _, ln := range lines {
		t := ln
		t = strings.TrimSpace(t)
		t = strings.TrimPrefix(t, "│")
		t = strings.TrimSuffix(t, "│")
		t = strings.TrimPrefix(t, "┃")
		t = strings.TrimSuffix(t, "┃")
		t = strings.TrimSpace(t)
		if t == "" {
			out = append(out, "")
			continue
		}
		if strings.HasPrefix(t, "▌ ") || strings.HasPrefix(t, "▌") {
			t = strings.TrimSpace(strings.TrimPrefix(t, "▌"))
		}
		if !promptDone {
			for _, p := range []string{"❯ ", "› ", "> ", "❯", "›", ">"} {
				if strings.HasPrefix(t, p) {
					t = strings.TrimSpace(strings.TrimPrefix(t, p))
					break
				}
			}
			promptDone = true
		}
		out = append(out, t)
	}
	return strings.TrimSpace(strings.Join(out, "\n"))
}

// ReachReason names why gtmux cannot type into a pane right now. It exists because the
// guard below already worked all of this out and then threw it away, returning a bare
// no — so every surface that reported the consequence had to guess at the cause.
//
// Measured 2026-09-02: the supervisor's pane sat in copy-mode for 1h40m, 18 wakes queued
// correctly behind the guard, and the three places that noticed said "hook installed but
// not firing — restart the agent", "check whether the input box is stuck", and "wake
// channel not landing". All three were describing one fact none of them named, and the
// fix was one keypress.
type ReachReason string

const (
	// ReachCopyMode: the pane is scrolled into tmux copy/view-mode, where injected keys
	// are eaten as navigation (`f` jumps, `/` searches) instead of reaching the agent.
	ReachCopyMode ReachReason = "copy-mode"
	// ReachDraft: someone has unsubmitted text in the box. Typing would append to it and
	// submit both.
	ReachDraft ReachReason = "draft"
	// ReachWaiting: an interactive choice menu or actionable prompt is active on screen
	// in place of the composer (e.g. a permission prompt or trust gate).
	ReachWaiting ReachReason = "waiting"
	// ReachFeedbackSurvey: an optional CLI feedback/satisfaction survey replaced the
	// composer (e.g. "[1] Good  [2] Fine  [3] Bad  [0] Skip"). Still not reachable for
	// normal pasting, but distinct from an actionable wait so HQ can auto-dismiss it
	// and diagnostics do not claim HQ is waiting for a user decision.
	ReachFeedbackSurvey ReachReason = "feedback-survey"
	// ReachUnreadable: no input region could be located in the capture — an unknown TUI,
	// a pane mid-render, or no agent at all. Never typed into on a guess.
	ReachUnreadable ReachReason = "unreadable"
)

// Reach reports whether a pane can be typed into right now, and names the reason when it
// cannot. Confirmed over TWO frames, because one frame can catch a render mid-flight.
//
// It is the single answer to "may I type here?" — the one question every path that puts
// text into an agent's composer has to ask first. It lives here, and not in each caller,
// because the caller list keeps growing: the guard was written for `gtmux send`, then
// again for the wake nudge, and when HQ's own session rotation was added it typed
// `/clear` straight into the pane with no check at all, landing on a half-typed `%11 `
// and submitting `%11 /clear` as an instruction (2026-08-29).
//
// Not-reachable is the safe answer to everything it cannot read.
func Reach(io IO) (ReachReason, bool) {
	if io.InMode != nil && io.InMode() {
		return ReachCopyMode, false
	}
	// The COLOR capture excludes Claude Code's FAINT ghost suggestion, which a plain
	// capture reports as a typed draft — the false positive that would hold every
	// delivery behind text nobody wrote.
	capture := io.CaptureColor
	if capture == nil {
		capture = io.Capture
	}
	if capture == nil {
		return ReachUnreadable, false // no eyes, no typing
	}
	if r, ok := reachFrame(capture()); !ok {
		return r, false
	}
	if io.Sleep != nil {
		io.Sleep()
	}
	if r, ok := reachFrame(capture()); !ok {
		return r, false
	}
	return "", true
}

func reachFrame(capture string) (ReachReason, bool) {
	stripped := ansi.StripDroppingFaint(capture)
	if prompt.WaitingOptions(stripped) != nil {
		if prompt.IsFeedbackSurvey(stripped) {
			return ReachFeedbackSurvey, false
		}
		return ReachWaiting, false
	}
	draft, structured := DraftOfColored(capture)
	if !structured {
		return ReachUnreadable, false
	}
	if strings.TrimSpace(draft) != "" {
		return ReachDraft, false
	}
	return "", true
}

// BoxEmpty is Reach without the reason — kept because most callers only need the verdict.
func BoxEmpty(io IO) bool {
	_, ok := Reach(io)
	return ok
}

// ReachSingleFrame performs the same copy-mode, waiting-prompt, and empty-draft
// checks as Reach on a single capture without sleeping. Intended only as an
// immediate pre-paste re-check right after a two-frame Reach passed under the
// same input lock.
func ReachSingleFrame(io IO) (ReachReason, bool) {
	if io.InMode != nil && io.InMode() {
		return ReachCopyMode, false
	}
	capture := io.CaptureColor
	if capture == nil {
		capture = io.Capture
	}
	if capture == nil {
		return ReachUnreadable, false
	}
	return reachFrame(capture())
}

// BoxEmptySingleFrame is ReachSingleFrame without the reason.
func BoxEmptySingleFrame(io IO) bool {
	_, ok := ReachSingleFrame(io)
	return ok
}

type styledRune struct {
	r  rune
	fg string
}

// isMutedPlaceholderDraft detects an empty boxed composer whose placeholder hint is
// rendered in a uniform muted foreground color (truecolor, 256-color, or SGR 90) rather
// than SGR-2 faint — specifically Antigravity CLI (`agy`), whose empty input box shows
// e.g. `Auto mode: edits & safe commands auto-approved (shift+tab to cycle)` in the same
// muted gray truecolor as its `? for shortcuts` footer. Any unstyled/default-foreground
// text or mixed-color text returns false so real user drafts are never treated as empty.
func isMutedPlaceholderDraft(coloredCapture, draft string) bool {
	normRaw := strings.ReplaceAll(coloredCapture, "\r\n", "\n")
	rawLines := strings.Split(normRaw, "\n")
	plainLines := strings.Split(ansi.Strip(normRaw), "\n")
	if len(rawLines) != len(plainLines) {
		return false
	}
	top, bottom := boxedComposerBounds(plainLines)
	if top < 0 || bottom < 0 {
		return false
	}
	draftFG, ok := uniformDraftFG(rawLines[top+1 : bottom])
	if !ok {
		return false
	}
	if footFG, ok := footerHintFG(rawLines[bottom+1:], "? for shortcuts"); ok && footFG == draftFG {
		return true
	}
	return isKnownModePlaceholder(draft)
}

func boxedComposerBounds(lines []string) (top, bottom int) {
	bottom = -1
	for i := len(lines) - 1; i >= 0; i-- {
		if isBoxBorder(lines[i]) {
			bottom = i
			break
		}
	}
	if bottom < 0 {
		return -1, -1
	}
	for _, l := range lines[bottom+1:] {
		if isPromptLine(l) {
			return -1, -1
		}
	}
	top = -1
	for i := bottom - 1; i >= 0; i-- {
		if isBoxBorder(lines[i]) {
			top = i
			break
		}
	}
	if top < 0 {
		return -1, -1
	}
	if !anyPromptLine(lines[top+1 : bottom]) {
		if prevTop := adjacentUpperPromptBox(lines, top); prevTop >= 0 {
			return prevTop, top
		}
	}
	return top, bottom
}

func uniformDraftFG(rawBox []string) (string, bool) {
	draftFG := ""
	for _, rawLine := range rawBox {
		rs := trimBoxChromeStyled(parseStyledLine(rawLine))
		for _, sr := range rs {
			if unicode.IsSpace(sr.r) {
				continue
			}
			if sr.fg == "" {
				return "", false
			}
			if draftFG == "" {
				draftFG = sr.fg
			} else if sr.fg != draftFG {
				return "", false
			}
		}
	}
	if draftFG == "" || !isMutedFGToken(draftFG) {
		return "", false
	}
	return draftFG, true
}

func trimBoxChromeStyled(rs []styledRune) []styledRune {
	trimSpace := func(s []styledRune) []styledRune {
		for len(s) > 0 && unicode.IsSpace(s[0].r) {
			s = s[1:]
		}
		for len(s) > 0 && unicode.IsSpace(s[len(s)-1].r) {
			s = s[:len(s)-1]
		}
		return s
	}
	rs = trimSpace(rs)
	if len(rs) > 0 && (rs[0].r == '│' || rs[0].r == '┃') {
		rs = rs[1:]
	}
	if len(rs) > 0 && (rs[len(rs)-1].r == '│' || rs[len(rs)-1].r == '┃') {
		rs = rs[:len(rs)-1]
	}
	rs = trimSpace(rs)
	if len(rs) > 0 {
		switch rs[0].r {
		case '❯', '›', '>', '▌':
			rs = trimSpace(rs[1:])
		}
	}
	return rs
}

func footerHintFG(rawFooter []string, hint string) (string, bool) {
	hintRunes := []rune(hint)
	if len(hintRunes) == 0 {
		return "", false
	}
	for _, rawLine := range rawFooter {
		rs := parseStyledLine(rawLine)
		for i := 0; i+len(hintRunes) <= len(rs); i++ {
			match := true
			for j, want := range hintRunes {
				if rs[i+j].r != want {
					match = false
					break
				}
			}
			if !match {
				continue
			}
			fg := ""
			uniform := true
			for j := range hintRunes {
				if unicode.IsSpace(rs[i+j].r) {
					continue
				}
				if rs[i+j].fg == "" {
					uniform = false
					break
				}
				if fg == "" {
					fg = rs[i+j].fg
				} else if rs[i+j].fg != fg {
					uniform = false
					break
				}
			}
			if uniform && fg != "" && isMutedFGToken(fg) {
				return fg, true
			}
		}
	}
	return "", false
}

func isMutedFGToken(fg string) bool {
	return fg == "90" || strings.HasPrefix(fg, "38;2;") || strings.HasPrefix(fg, "38;5;")
}

func isKnownModePlaceholder(draft string) bool {
	s := strings.Join(strings.Fields(draft), " ")
	if s == "" {
		return false
	}
	if strings.Contains(s, " mode: ") && strings.HasSuffix(s, "(shift+tab to cycle)") {
		return true
	}
	// Narrow panes can truncate the trailing `(shift+tab to cycle)` suffix while
	// keeping the uniform muted foreground style checked by uniformDraftFG.
	for _, prefix := range []string{
		"Auto mode: edits & safe commands auto-approved",
		"Accept-edits mode: file edits auto-approved",
		"Plan mode: research & plan only",
		"Best-of-N mode: parallel arms",
	} {
		if strings.HasPrefix(s, prefix) {
			return true
		}
	}
	return false
}

func parseStyledLine(s string) []styledRune {
	rs := []rune(s)
	out := make([]styledRune, 0, len(rs))
	fg := ""
	for i := 0; i < len(rs); i++ {
		if rs[i] != 0x1b {
			out = append(out, styledRune{r: rs[i], fg: fg})
			continue
		}
		if i+1 >= len(rs) {
			break
		}
		switch rs[i+1] {
		case '[':
			j := i + 2
			for j < len(rs) && !(rs[j] >= '@' && rs[j] <= '~') {
				j++
			}
			if j < len(rs) {
				if rs[j] == 'm' {
					fg = applyForeground(fg, string(rs[i+2:j]))
				}
				i = j
			} else {
				i = len(rs)
			}
		case ']':
			j := i + 2
			for j < len(rs) && rs[j] != 0x07 && !(rs[j] == 0x1b && j+1 < len(rs) && rs[j+1] == '\\') {
				j++
			}
			if j < len(rs) && rs[j] == 0x1b {
				j++
			}
			i = j
		default:
			i++
		}
	}
	return out
}

func applyForeground(fg, params string) string {
	if params == "" {
		return ""
	}
	parts := strings.Split(params, ";")
	for i := 0; i < len(parts); i++ {
		p := parts[i]
		switch p {
		case "0", "39":
			fg = ""
		case "30", "31", "32", "33", "34", "35", "36", "37",
			"90", "91", "92", "93", "94", "95", "96", "97":
			fg = p
		case "38":
			if i+2 < len(parts) && parts[i+1] == "5" {
				fg = "38;5;" + parts[i+2]
				i += 2
			} else if i+4 < len(parts) && parts[i+1] == "2" {
				fg = "38;2;" + parts[i+2] + ";" + parts[i+3] + ";" + parts[i+4]
				i += 4
			} else if i+1 < len(parts) {
				i++
			}
		case "48", "58":
			if i+1 < len(parts) {
				switch parts[i+1] {
				case "5":
					i += 2
				case "2":
					i += 4
				default:
					i++
				}
			}
		}
	}
	return fg
}

// Leave every paragraph before the final status block in the draft.
func splitCodexPrompt(lines []string, mark, end, last, footer int) (string, string, bool) {
	if footer < last && strings.TrimSpace(lines[footer-1]) == "" {
		last = footer
	}
	if looksLikePostPromptTurnOutput(lines[end:last]) {
		return strings.Join(lines, "\n"), "", false
	}
	return strings.Join(lines[:mark], "\n"), stripBoxChrome(lines[mark:last]), true
}

// The selected completion below agy's input box starts with the same "> "
// as the composer. Never treat a menu selection alone as a typed command.
func agyResetDraft(raw string) (string, bool) {
	plain := strings.TrimRight(ansi.Strip(raw), "\n")
	rows := strings.Split(plain, "\n")
	n := len(rows)
	if n < 2 || strings.TrimSpace(rows[n-2]) != "↑/↓ Navigate · enter Select · tab Complete" {
		return DraftOfColored(raw)
	}
	if !strings.HasPrefix(rows[n-1], "esc to cancel") {
		return "", false
	}
	for i := n - 3; i >= 2; i-- {
		if !isBoxBorder(rows[i]) {
			continue
		}
		if i+1 >= n-2 || rows[i-2] != rows[i] || rows[i-1] != "> /clear" ||
			strings.Join(strings.Fields(rows[i+1]), " ") != "> /clear Clear conversation and start a new one" {
			return "", false
		}
		for _, row := range rows[i+2 : n-2] {
			if row != "" && !strings.HasPrefix(row, "  /") && !strings.HasPrefix(row, "   ↓ ") {
				return "", false
			}
		}
		// Run the same draft parser on the actual composer, excluding the menu.
		colored := strings.Split(raw, "\n")
		if len(colored) <= i {
			return "", false
		}
		return DraftOfColored(strings.Join(colored[i-2:i+1], "\n"))
	}
	return "", false
}
