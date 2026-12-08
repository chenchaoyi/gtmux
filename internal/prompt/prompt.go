// Package prompt parses an interactive coding-agent menu (Claude Code's
// "❯ 1. Yes / 2. … / 3. …" choice block) out of captured pane text. This is the
// ONE canonical parser (HANDOFF: shared by the menu-bar in-place reply, macOS
// notifications, and the mobile approval card) — surfaces consume it via
// `gtmux options <pane>` (CLI) or the serve API, never re-implement it.
package prompt

import (
	"crypto/sha256"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/chenchaoyi/gtmux/internal/agents"
	"github.com/chenchaoyi/gtmux/internal/ansi"
)

// Option is one numbered choice: N is the key the user presses (1/2/3…), Label is
// the agent's own wording for it.
type Option struct {
	N     int    `json:"n"`
	Label string `json:"label"`
}

// PromptHeadline extracts the short question or tool-approval header line immediately
// preceding the active numbered choice block so notifications show WHAT the user is
// approving above `1. Yes / 2. No`. Returns "" when no live choice menu or header exists.
func PromptHeadline(text string) string {
	if len(ParseOptions(text)) == 0 {
		return ""
	}
	lines := strings.Split(text, "\n")
	startIdx := -1
	want := 1
	selected := false
	for i, raw := range lines {
		line := clean(raw)
		m := numbered.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		glyph := selectorLeads(raw, promptGlyphs)
		n := 0
		for _, c := range m[1] {
			n = n*10 + int(c-'0')
		}
		if n == 1 {
			startIdx = i
			want = 2
			selected = glyph
		} else if n == want {
			want++
			selected = selected || glyph
		}
	}
	if !selected || startIdx <= 0 {
		return ""
	}
	for i := startIdx - 1; i >= 0 && i >= startIdx-8; i-- {
		cand := strings.TrimSpace(clean(lines[i]))
		if cand == "" || isHeadlineChrome(cand) {
			continue
		}
		runes := []rune(cand)
		if len(runes) > 120 {
			cand = strings.TrimSpace(string(runes[:119])) + "…"
		}
		return cand
	}
	return ""
}

func isHeadlineChrome(s string) bool {
	lower := strings.ToLower(s)
	if strings.HasPrefix(lower, "enter ") || strings.HasPrefix(lower, "esc ") ||
		strings.HasPrefix(lower, "press enter") || strings.HasPrefix(lower, "↑/↓") ||
		strings.HasPrefix(lower, "? for shortcuts") {
		return true
	}
	for _, r := range s {
		switch r {
		case '─', '━', '═', '╭', '╮', '╰', '╯', '┌', '┐', '└', '┘', '│', '┃', '├', '┤', '-', '=', '_', ' ', '\t':
			continue
		default:
			return false
		}
	}
	return true
}

// PromptDigest computes a short deterministic identifier for a waiting pane's active
// prompt so background quick-replies can verify the prompt has not changed before typing.
func PromptDigest(pane string, since int64, body string) string {
	trimmed := strings.TrimSpace(body)
	if pane == "" && trimmed == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(pane + "\x00" + strconv.FormatInt(since, 10) + "\x00" + trimmed))
	return fmt.Sprintf("%x", sum[:8])
}

// numbered matches a cleaned line like "1. Yes, proceed" → (1, "Yes, proceed").
var numbered = regexp.MustCompile(`^(\d+)\.\s+(.*\S)`)

// ParseOptions extracts the LAST contiguous run of options starting at 1 from the
// captured pane text (the most recent menu on screen). Returns nil when there's
// no parseable choice block — callers fall back to "jump to reply".
//
// It tolerates the box-drawing chrome Claude Code draws around the menu (leading
// │ ╭ ╰ ─ and the ❯/> selector, trailing │ and padding) and resets whenever it
// sees a fresh "1." so a stale earlier menu never wins.
func ParseOptions(text string) []Option {
	var opts []Option
	want := 1
	selected := false // did this run carry a selector glyph — i.e. is it a LIVE menu?
	prevRaw := ""
	inCont := false
	for _, raw := range strings.Split(text, "\n") {
		line := clean(raw)
		m := numbered.FindStringSubmatch(line)
		if m != nil {
			// Note the cursor BEFORE clean() discards it. An interactive menu marks its
			// highlighted row (❯ 1. Yes); prose never does. The glyph must LEAD the row —
			// see selectorLeads for the false approval card that "anywhere on the line"
			// produced out of an agent's own findings list.
			glyph := selectorLeads(raw, promptGlyphs)
			n := 0
			for _, c := range m[1] {
				n = n*10 + int(c-'0')
			}
			label := strings.TrimSpace(m[2])
			if n == 1 {
				// a new menu started — restart the run.
				opts = []Option{{N: 1, Label: label}}
				want = 2
				selected = glyph
				prevRaw = raw
				inCont = true
				continue
			}
			if n == want {
				opts = append(opts, Option{N: n, Label: label})
				want++
				selected = selected || glyph
				prevRaw = raw
				inCont = true
				continue
			}
			inCont = false
			continue
		}
		if inCont && len(opts) > 0 && canContinueOption(prevRaw, raw) {
			stripped := ansi.Strip(raw)
			cont := strings.TrimSpace(strings.TrimRight(strings.TrimLeft(stripped, "│ \t"), "│ \t"))
			if cont != "" {
				sep := ""
				if strings.HasPrefix(stripped, " ") || strings.HasPrefix(stripped, "\t") || strings.HasPrefix(stripped, "│") {
					sep = " "
				}
				opts[len(opts)-1].Label += sep + cont
				prevRaw = raw
				continue
			}
		}
		inCont = false
	}
	// A run with NO selector glyph anywhere is a numbered LIST, not a menu.
	//
	// This file already named the discriminator — see selectorGlyphs — and used it for
	// waiting-detection, but the parser itself matched any "1. …" line anywhere on
	// screen. So while a pane was genuinely waiting on a free-form question, three
	// bullet points from the agent's own prose were scraped out of the scrollback and
	// presented as an approval menu: choices that were never offered, on a card that
	// invites one keypress to "answer" with. Presenting a wrong choice is worse than
	// presenting none — with no card the user simply types their reply.
	if len(opts) == 0 || !selected {
		return parseInlineBracketOptions(strings.Split(text, "\n"))
	}
	return opts
}

var (
	inlineMultiSpace = regexp.MustCompile(`\s{2,}`)
	inlineBracketOpt = regexp.MustCompile(`^\[([0-9])\]\s+(.+)$`)
)

// parseInlineBracketOptions detects single-line bracketed choice prompts rendered
// near the bottom of an agent screen when a survey or quick-choice bar replaces the
// normal composer box (e.g. Antigravity CLI's "[1] Good  [2] Fine  [3] Bad  [0] Skip").
func parseInlineBracketOptions(lines []string) []Option {
	end := len(lines)
	for end > 0 && strings.TrimSpace(ansi.Strip(lines[end-1])) == "" {
		end--
	}
	if end == 0 {
		return nil
	}
	checked := 0
	for i := end - 1; i >= 0 && checked < 8; i-- {
		stripped := ansi.Strip(lines[i])
		trimmed := strings.TrimSpace(stripped)
		if trimmed == "" {
			continue
		}
		// A live composer line below an inline prompt means the prompt was already dismissed.
		if isBareComposerLine(stripped) {
			return nil
		}
		checked++
		if isInlineFooterLine(trimmed) {
			continue
		}
		opts := matchInlineBracketLine(trimmed)
		if len(opts) < 2 {
			continue
		}
		// Require a prompt/question line immediately above within 3 lines so a stray
		// standalone table or status bar does not trigger false positives.
		if hasPromptContextAbove(lines[:i]) {
			return opts
		}
		return nil
	}
	return nil
}

func isInlineFooterLine(trimmed string) bool {
	lt := strings.ToLower(trimmed)
	return strings.HasPrefix(lt, "? for shortcuts") ||
		isMenuFooterHint(trimmed) ||
		strings.Contains(lt, "context left")
}

func matchInlineBracketLine(trimmed string) []Option {
	// Strip optional leading/trailing box pipes only.
	cleaned := strings.TrimSpace(strings.Trim(trimmed, "│┃"))
	if !strings.HasPrefix(cleaned, "[") {
		return nil
	}
	parts := inlineMultiSpace.Split(cleaned, -1)
	if len(parts) < 2 || len(parts) > 9 {
		return nil
	}
	seen := make(map[int]bool, len(parts))
	opts := make([]Option, 0, len(parts))
	for _, part := range parts {
		m := inlineBracketOpt.FindStringSubmatch(strings.TrimSpace(part))
		if m == nil {
			return nil
		}
		n := int(m[1][0] - '0')
		if seen[n] {
			return nil
		}
		label := strings.TrimSpace(m[2])
		runes := []rune(label)
		if len(runes) == 0 || len(runes) > 24 {
			return nil
		}
		if strings.Contains(label, "](") || strings.Contains(label, "http://") || strings.Contains(label, "https://") ||
			strings.ContainsAny(label, "│┃.。;；,，") {
			return nil
		}
		seen[n] = true
		opts = append(opts, Option{N: n, Label: label})
	}
	return opts
}

func hasPromptContextAbove(above []string) bool {
	for i := len(above) - 1; i >= 0; i-- {
		stripped := ansi.Strip(above[i])
		trimmed := strings.TrimSpace(stripped)
		if trimmed == "" {
			continue
		}
		if isBareComposerLine(stripped) || strings.Trim(trimmed, "─━═╭╮╰╯│┃ \t") == "" {
			return false
		}
		return true
	}
	return false
}

const (
	minWrappedOptionCols    = 40
	maxReplyableOptionRunes = 240
)

func canContinueOption(prevRaw, raw string) bool {
	prev := strings.TrimRight(ansi.Strip(prevRaw), " \t")
	if len([]rune(prev)) < minWrappedOptionCols || strings.HasSuffix(prev, "│") {
		return false
	}
	stripped := ansi.Strip(raw)
	trimmed := strings.TrimSpace(stripped)
	if trimmed == "" || clean(raw) == "" {
		return false
	}
	if strings.HasPrefix(trimmed, "╭") || strings.HasPrefix(trimmed, "╰") || strings.HasPrefix(trimmed, "─") {
		return false
	}
	if isBareComposerLine(stripped) || isMenuFooterHint(trimmed) {
		return false
	}
	// tmux soft-wraps long option rows to column 0; hard-wrapped option bodies align
	// under the option text (>= 4 leading spaces). Unindented or 2-space footer/prose
	// rows after a short line were already excluded by minWrappedOptionCols above.
	spaces := len(stripped) - len(strings.TrimLeft(stripped, " "))
	return spaces == 0 || spaces >= 4
}

func isBareComposerLine(stripped string) bool {
	s := strings.TrimRight(strings.TrimLeft(stripped, boxChrome), "│ \t")
	return strings.HasPrefix(s, "› ") || strings.HasPrefix(s, "❯ ") || strings.HasPrefix(s, "> ") ||
		s == "›" || s == "❯" || s == ">"
}

func isMenuFooterHint(trimmed string) bool {
	lt := strings.ToLower(trimmed)
	return strings.Contains(lt, "↑/↓") ||
		strings.HasPrefix(lt, "enter to ") ||
		strings.HasPrefix(lt, "press enter") ||
		strings.HasPrefix(lt, "esc to cancel") ||
		strings.Contains(lt, "· esc to cancel")
}

// OptionsReplyable reports whether a parsed option run is a CLEAN, SINGLE-select,
// tap-to-reply menu — the kind a bare number-send actually drives (a permission dialog).
// It is FALSE for a rich picker the one-tap card can't express:
//   - a side-by-side preview picker (Claude Code's AskUserQuestion renders each option
//     BESIDE a preview panel on the SAME line, split by a box rule, so the parsed label
//     swallows the preview: "整洁树 │ ‹ All panes 19 panes …"). clean() strips the box's
//     EDGE rule but not an INTERIOR one; an implausibly long label is the same smell.
//   - a MULTI-select picker (each option marked with a "[ ] …" / "[x] …" checkbox): the
//     card can only single-tap-and-submit, so it can't express "check 1 AND 3, submit".
//
// Callers that offer a one-tap reply card (the mobile ApprovalCard, the digest Ask) gate
// on this; the readiness detector (hasPromptLine) deliberately does NOT — a picker is
// still "a menu, not a goal-ready composer".
func OptionsReplyable(opts []Option) bool {
	for _, o := range opts {
		label := strings.TrimSpace(o.Label)
		if strings.ContainsRune(label, '│') || strings.ContainsRune(label, '┃') || len([]rune(label)) > maxReplyableOptionRunes {
			return false
		}
		if strings.HasPrefix(label, "[ ]") || strings.HasPrefix(label, "[x]") || strings.HasPrefix(label, "[X]") {
			return false
		}
	}
	return len(opts) > 0
}

// selectorGlyphs are the cursor marks interactive TUI choice menus put on the
// highlighted row (Claude ❯, Codex ›, others ▶ ▸ →). A numbered list in prose
// output has none — so requiring one tells an ACTIVE approval menu apart from a
// list, which is what lets us detect "waiting" from the screen for agents that
// (unlike Claude) fire no waiting hook.
const selectorGlyphs = "❯›▶▸→"

// boxChrome is the box-drawing a TUI draws around a menu, skipped when looking for
// the selector cursor's position.
const boxChrome = "│╭╰╮╯─ \t"

// selectorLeads reports whether a selector cursor sits BEFORE the number on this line —
// `❯ 1. Yes`, which is where a TUI actually draws it — as opposed to merely appearing
// SOMEWHERE on the line.
//
// That distinction is the whole discriminator between a live menu and prose, and testing
// it as "contains a glyph anywhere" was not one. `→` is in the set and is an everyday
// character in technical writing: on 2026-08-10 an agent's own numbered findings list,
// one bullet of which read `(config.toml enabled = false)→ gtmux 收不到`, was served to
// the phone as a five-choice approval card — tapping any row would have typed a digit
// into the pane. Measured: with that one arrow, ParseOptions returned 5 options and
// OptionsReplyable said yes; delete the arrow and it returns none. `>` (in promptGlyphs)
// is worse still — it opens every quoted shell line and every markdown blockquote.
//
// A cursor prefix is: box chrome and spaces, at most a selector glyph, then the digit.
// Anything else before the number means the glyph is prose, not a cursor.
func selectorLeads(raw, glyphs string) bool {
	seen := false
	for _, r := range ansi.Strip(raw) {
		switch {
		case r >= '0' && r <= '9':
			return seen
		case strings.ContainsRune(glyphs, r):
			seen = true
		case strings.ContainsRune(boxChrome, r):
			// skip
		default:
			return false
		}
	}
	return false
}

// startupGates are an agent's PRE-TURN BLOCKING gate — it needs a keypress to proceed
// before any task can run (Claude's trust-folder confirmation, and equivalents). Unlike
// the resume/theme pickers below, a gate means the worker is STUCK before running a
// single step, so the radar DOES read it as waiting (needs-you). Keyed by agent name
// ("" = the default/Claude set); an agent can add its own gate phrases. Extensible for
// codex/gemini/… whose startup gates differ — NOT hardcoded to one agent.
var startupGates = map[string][]string{
	"": {"Do you trust the files"}, // Claude trust-folder gate
	// Codex 0.147.0, live-captured (2026-08-10): both gates render as a numbered
	// menu with a › selector, so WaitingOptions already refuses them a "ready"
	// verdict — these signatures make the protection EXPLICIT (a renderer change
	// can't silently open the gate) and let NotReadyReason name the gate instead
	// of "a choice menu".
	"codex": {
		"Do you trust the contents of this directory", // directory trust gate ("› 1. Yes, continue / 2. No, quit")
		"Hooks need review",                           // hooks trust gate after a hooks.json change ("› 1. Review hooks / 2. Trust all …")
	},
	"agy": {
		"Do you trust the contents of this project?", // Antigravity CLI project trust gate
	},
}

// startupPickers are REOPENED-SESSION chrome — the resume picker / theme picker. They
// present as a numbered menu with a selector (so they'd pass WaitingOptions' shape
// test), but they are NOT a block: a 2h-old reopened session at its resume picker must
// never read "waiting" (the original "stuck waiting" false-positive). So they are
// excluded from waiting detection but are NOT treated as a startup GATE.
//
// Keyed by agent exactly like startupGates ("" = the default/Claude set; a named agent
// also gets its own), and resolved through the same registry lookup, so an agent whose
// reopened-session chrome reads differently can be taught it without anyone editing a
// hardcoded list. Codex has no entry yet — not because it has no such menu, but because
// nobody has captured one; inventing signatures for chrome we have not seen is how a
// table starts lying.
var startupPickers = map[string][]string{
	"": {
		"Resume from summary",       // Claude resume picker
		"Resume full session",       // Claude resume picker
		"Resuming the full session", // Claude resume picker body
	},
}

// pickerSignatures returns the picker phrases to match for this agent — the default set
// plus its own, resolved by key OR display label (see gateSignatures for why both).
func pickerSignatures(agent string) []string {
	sigs := startupPickers[""]
	if agent == "" {
		return sigs
	}
	own, ok := startupPickers[agent]
	if !ok {
		own = startupPickers[agents.KeyForLabel(agent)]
	}
	if len(own) == 0 {
		return sigs
	}
	return append(append([]string(nil), sigs...), own...)
}

// IsStartupPicker reports whether the capture shows the agent's REOPENED-SESSION menu —
// the resume picker and friends. It is the twin of IsStartupGate and carries both of that
// function's hard-won narrowings for the same reasons: only the BOTTOM region counts (a
// pane whose scrollback merely MENTIONS "Resume from summary" is not sitting at one), and
// faint text is dropped (an agent's dimmed ghost suggestion is not chrome it is drawing).
//
// The caller that needs this most is the stuck-dispatch classifier. A resume menu is a
// numbered list the agent PAINTED; the draft detector, asked whether the input box holds
// unsubmitted text, reads that painted menu as text somebody typed. On 2026-08-18 that
// produced a `stuck before running — draft` alarm about a session nobody had dispatched
// anything to — the third time in two weeks that agent chrome has been misread as user
// input (dark placeholder text, 2026-08-06; a gate phrase in scrollback, 2026-08-10).
func IsStartupPicker(capture, agent string) bool {
	sigs := pickerSignatures(agent)
	lines := bottomLines(ansi.StripDroppingFaint(capture), gateRegionLines)
	for i, raw := range lines {
		line := strings.TrimLeft(raw, "│╭╰╮╯─ \t")
		for _, sig := range sigs {
			if strings.Contains(line, sig) && !hasBoxedComposerBelow(lines[i+1:]) {
				return true
			}
		}
	}
	return false
}

// gateRegionLines is how far up from the bottom a gate signature is looked for. It is
// WIDER than bootBannerLine's 14 because the two are different shapes: a boot banner is
// one line of chrome drawn where the composer will be, while a gate is a whole DIALOG
// whose question sits near its TOP with the option rows, the box border and a
// "Press enter to confirm" hint below it (Claude's trust dialog runs ~15 lines). Too
// narrow a region here would stop seeing a real gate, which is the expensive direction.
const gateRegionLines = 24

// gateSignatures returns the gate phrases to match for this agent: the default (Claude)
// set plus the agent's own, if it has any.
//
// The agent argument is accepted as EITHER the registry key ("codex", what the dispatch
// ready gate passes) or the display label ("Codex", what the radar and the HQ slow tick
// carry on a pane row). The map is keyed by key, so the label callers silently looked up
// nothing and codex's two gates — added in #751 precisely so a codex worker stuck at its
// trust prompt is seen — were dead on exactly the paths that watch a running fleet.
func gateSignatures(agent string) []string {
	sigs := startupGates[""]
	if agent == "" {
		return sigs
	}
	own, ok := startupGates[agent]
	if !ok {
		own = startupGates[agents.KeyForLabel(agent)]
	}
	if len(own) == 0 {
		return sigs
	}
	return append(append([]string(nil), sigs...), own...)
}

// IsStartupGate reports whether the capture shows the agent's PRE-TURN BLOCKING gate
// (needs a keypress to proceed) — the trust-folder confirmation and equivalents —
// looked up per-agent (agent "" uses the default set only; a named agent also checks
// its own). It deliberately does NOT match the resume/theme pickers (those are handled
// by startupPickers / looksLikeStartupChooser).
//
// Two narrowings, both paid for in production (2026-08-09/10):
//
//   - REGION. It used to scan the whole capture, which is 200 lines of SCROLLBACK. A
//     worker editing this very file rendered its own diff — the source line
//     `"": {"Do you trust the files"}` — into its pane, and gtmux read that as a live
//     trust gate: 36 false `waiting·startup` knocks at HQ over 13.6 hours, starting five
//     minutes after the edit. This is the same defect #652 fixed for boot banners ("a
//     pane whose scrollback merely MENTIONED those words"), left standing in the sibling
//     function. A gate is chrome the agent is DRAWING, so only the bottom region counts.
//   - FAINT. Text emitted while SGR faint is active is an agent's ghost/placeholder
//     suggestion, not something it is asking. On a COLOR capture that text is dropped
//     (StripDroppingFaint is identity on a plain one, so the plain-capture callers are
//     unaffected). The assumption is that no agent renders a blocking gate — the most
//     prominent thing it can put on screen — dimmed; TestStartupGate_ColorCapture pins
//     the other side of it, that a normal-brightness gate in a color capture still reads.
func IsStartupGate(capture, agent string) bool {
	key := agents.KeyForLabel(agent)
	if (agent == "" || agent == "codex" || key == "codex") && codexFolderAccessGate(capture) {
		return true
	}
	return matchesGateSignatures(capture, gateSignatures(agent))
}

// hasDefaultStartupGate checks only the default (non-Codex-folder-access) startup
// gate signatures so looksLikeStartupChooser keeps Codex folder-access trust menus
// actionable in WaitingOptions.
func hasDefaultStartupGate(capture string) bool {
	return matchesGateSignatures(capture, gateSignatures(""))
}

func matchesGateSignatures(capture string, sigs []string) bool {
	lines := bottomLines(ansi.StripDroppingFaint(capture), gateRegionLines)
	for i, raw := range lines {
		line := strings.TrimLeft(raw, "│╭╰╮╯─ \t")
		for _, sig := range sigs {
			if strings.Contains(line, sig) && !hasBoxedComposerBelow(lines[i+1:]) {
				return true
			}
		}
	}
	return false
}

// hasBoxedComposerBelow reports whether tail contains a horizontal composer box
// border followed by a bare non-numbered composer prompt line. A live startup gate
// or resume picker owns the bottom of the screen and never renders a separate boxed
// idle composer underneath it; when one is present, any gate/picker phrase above it
// is historical conversation output (e.g. quoted prose or diffs), not a live prompt.
func hasBoxedComposerBelow(tail []string) bool {
	seenBorder := false
	for _, raw := range tail {
		if isComposerBoxRule(raw) {
			seenBorder = true
			continue
		}
		if seenBorder && isBareComposerLine(raw) && !numbered.MatchString(clean(raw)) {
			return true
		}
	}
	return false
}

func isComposerBoxRule(line string) bool {
	t := strings.TrimSpace(line)
	run, maxRun := 0, 0
	for _, r := range t {
		switch r {
		case '─', '━', '═', '╌', '╍', '┄', '┅', '┈', '┉':
			run++
			if run > maxRun {
				maxRun = run
			}
		case '╭', '╮', '╰', '╯', '┌', '┐', '└', '┘', '├', '┤', '┬', '┴', '┼', ' ', '\t':
			run = 0
		default:
			return false
		}
	}
	return maxRun >= 3
}

// The current Codex folder screen has distinctive chrome. A bare phrase in a
// report or code sample must not turn an ordinary composer into a consent gate.
func codexFolderAccessGate(capture string) bool {
	title, question, trust, back := false, false, false, false
	for _, raw := range bottomLines(ansi.StripDroppingFaint(capture), gateRegionLines) {
		line := strings.TrimSpace(strings.TrimLeft(raw, "│╭╰╮╯─ \t"))
		if trust && (line == "›" || line == ">" || strings.HasPrefix(line, "› Ask Codex to do anything")) {
			return false
		}
		if line == "Folder access" {
			title = true
		}
		if strings.HasPrefix(line, "Trust this folder?") {
			question = true
		}
		option := strings.TrimLeft(line, "›❯> \t")
		if option == "1. Trust and continue" {
			trust = true
		}
		if option == "2. Back to Agent Command Center" {
			back = true
		}
	}
	return title && question && trust && back
}

// bootBanners are an agent's still-BOOTING chrome — the startup banner it paints
// while connecting before its composer stably takes over input (the MCP-connect
// spinner, the generic starting/loading lines). Pasting a task while any of these is on
// screen risks a truncated goal and a swallowed Enter, so they make a pane NOT-ready.
// Keyed by agent name ("" = the default/Claude set); an agent can add its own boot
// phrases. Extensible for codex/gemini/… — NOT hardcoded to one agent.
//
// THE MEMBERSHIP RULE — a boot banner is chrome that RESOLVES BY WAITING. That is the
// whole justification for blocking on it: wait, and the pane becomes deliverable.
//
// A STANDING NOTICE does not belong here even though it looks identical — a
// bottom-region line naming an action only the USER can take. `⚠ N MCP servers need
// authentication · run /mcp` is not boot noise, it is the boot RESULT: some servers
// failed auth, and the line stays on screen forever until someone runs /mcp. It sat in
// this list until 2026-08-09, and on a machine that permanently carries one that made
// the ready gate UNSATISFIABLE — every `gtmux spawn` timed out into a false
// `NOT delivered` while the session sat there with an empty composer and the goal in
// nobody's hands (three dispatches on 2026-08-09 alone, each rescued by hand with
// `gtmux send --message-file`). #652 narrowed the MATCHING (bottom region + line
// anchoring) but left the phrase in, so only the "transcript mentions it" variant was
// fixed and the real standing banner kept blocking; see the
// spawn-readiness-persistent-banner change for why gating the phrase on the composer's
// absence — the obvious-looking alternative — would have deleted the check outright
// instead of narrowing it.
//
// The transient sibling stays: while MCP servers are still coming up, Claude paints
// `Connecting…`, which DOES resolve — so the hazard this list was written for is
// unchanged. The residual window (the auth line already up while the TUI still
// repaints) is covered by the caller's two-frame settle check, which is the mechanism
// built for exactly that.
var bootBanners = map[string][]string{
	"": { // Claude Code boot noise
		"Connecting",
		"Connecting…",
		"Starting",
		"Loading",
		"Initializing",
	},
	// Codex 0.147.0, live-captured (2026-08-10): while its MCP servers connect it
	// paints "• Starting MCP servers (1/4): … (0s • esc to interrupt)" WITH the
	// composer already drawn below — so without this signature the ready gate says
	// yes mid-boot. The default one-word "Starting" can't catch it: that must
	// PREFIX the line, and Codex's line starts with "• ". Multi-word, so it
	// matches anywhere on a bottom line, and it RESOLVES BY WAITING (the line is
	// replaced by the connect result). Its standing siblings ("⚠ MCP startup
	// incomplete", "⚠ MCP client … failed to start") stay OUT of this list — they
	// never resolve, and listing one made the gate unsatisfiable once before
	// (the spawn-readiness-persistent-banner change).
	"codex": {
		"Starting MCP servers",
	},
}

// hasBootBanner reports whether the BOTTOM of the capture shows a still-booting banner
// for the agent (default set + the named agent's own). A booting pane is not yet ready
// to take a goal.
//
// Scope + anchoring both matter. An earlier version did strings.Contains over the WHOLE
// capture for bare words like "Loading"/"Connecting", so ANY pane whose scrollback or
// agent output merely MENTIONED those words permanently failed IsComposerReady — which
// gates `gtmux spawn` and HQ's briefing dispatch (their READY handshake before pasting a
// goal). NB: it does NOT gate `gtmux send` / `POST /api/send`; those never call
// IsComposerReady — a phone "input box didn't confirm" is the pre-submit paste guard, a
// different scrape. Root-caused 2026-08-01 on a dev pane whose transcript was literally
// discussing "still connecting / loading". A boot banner is bottom chrome shown WHERE the
// composer will be, so we scan only the bottom region (like hasPromptLine), and a one-word
// spinner signature must ANCHOR the line — the line IS "Connecting…", not prose that
// happens to contain "connecting". Multi-word signatures ("MCP servers need
// authentication") are specific enough to match anywhere on a bottom line.
func hasBootBanner(capture, agent string) bool { return bootBannerLine(capture, agent) != "" }

// BootBannerLine is hasBootBanner's diagnostic twin: it returns the bottom-region LINE
// that matched a boot-banner signature (trimmed of box chrome), or "" when none did.
// The predicate answers "is this pane ready?"; this answers "which line said no?" — the
// question a ready-gate timeout has to be able to answer, because "composer not ready
// within the ready timeout" alone reads as "the agent is slow" and got this exact
// footgun misdiagnosed for months.
func BootBannerLine(capture, agent string) string { return bootBannerLine(capture, agent) }

func bootBannerLine(capture, agent string) string {
	sigs := bootBanners[""]
	if agent != "" {
		own, ok := bootBanners[agent]
		if !ok {
			own = bootBanners[agents.KeyForLabel(agent)]
		}
		if len(own) > 0 {
			sigs = append(append([]string(nil), sigs...), own...)
		}
	}
	for _, raw := range bottomLines(capture, 14) {
		s := strings.TrimLeft(ansi.Strip(raw), "│╭╰╮╯─ \t")
		for _, sig := range sigs {
			if strings.ContainsRune(sig, ' ') {
				if strings.Contains(s, sig) { // specific multi-word banner
					return strings.TrimRight(s, "│ \t")
				}
			} else if strings.HasPrefix(s, sig) { // generic one-word spinner: must start the line
				return strings.TrimRight(s, "│ \t")
			}
		}
	}
	return ""
}

// promptGlyphs are the input-prompt cursor marks an agent draws on its (empty)
// composer row when it is idle and ready to take input — the selector glyphs plus the
// plain ">" some agents use. A composer row carries one; a boot banner / blank screen
// does not.
const promptGlyphs = selectorGlyphs + ">"

// hasPromptLine reports whether the bottom region of the capture shows the agent's
// input-prompt (composer) row — the row a ready, idle agent draws to take a goal. It
// deliberately returns false when a live approval/gate MENU is up (WaitingOptions
// non-nil): a menu is waiting for a CHOICE, not a goal, and is not a goal-ready
// composer.
func hasPromptLine(capture, agent string) bool {
	if WaitingOptions(capture) != nil {
		return false
	}
	lines := bottomLines(capture, 14)
	lastMatch := -1
	for i, raw := range lines {
		s := ansi.Strip(raw)
		s = strings.TrimLeft(s, "│╭╰╮╯─ \t")
		// A revived HQ can show the previous agent's untouched screen after tmux
		// already reports the new foreground command as codex. The generic glyph
		// check accepts Claude's ❯ (or a > in prose) as Codex's composer and sends
		// the first briefing before Codex has drawn its own input box. Codex's
		// composer begins with › in both the captured 0.146 and 0.157 UI.
		if strings.EqualFold(agent, "dsh") || strings.EqualFold(agent, "DeepSeek Harness") {
			if strings.HasPrefix(s, "⌸ ❯") && !strings.HasPrefix(strings.TrimSpace(strings.TrimPrefix(s, "⌸ ❯")), "NORMAL") {
				lastMatch = i
			}
			continue
		}
		if strings.EqualFold(agent, "codex") {
			if strings.HasPrefix(s, "› ") || s == "›" {
				lastMatch = i
			}
			continue
		}
		if strings.EqualFold(agent, "agy") || strings.EqualFold(agent, "Antigravity") {
			if strings.HasPrefix(s, "> ") || s == ">" {
				lastMatch = i
			}
			continue
		}
		if strings.ContainsAny(s, promptGlyphs) {
			lastMatch = i
		}
	}
	if lastMatch < 0 {
		return false
	}
	if hasSessionExitTail(lines[lastMatch+1:]) {
		return false
	}
	return true
}

// hasSessionExitTail reports whether lines below a matched prompt row contain
// session-exit or shell-revive output from an agent that already quit. When a
// pane revives in place, the dead session's old prompt row can remain inside
// the bottom window while the new process is still booting; treating that old
// row as a live composer causes WaitAgentReady to fire prematurely.
func hasSessionExitTail(tail []string) bool {
	for _, raw := range tail {
		s := strings.TrimSpace(ansi.Strip(raw))
		if s == "" {
			continue
		}
		if strings.HasPrefix(s, "Resume with -c") ||
			strings.HasPrefix(s, "Resume this session with:") ||
			strings.HasPrefix(s, "agy --conversation=") ||
			strings.HasPrefix(s, "HQ had quit; restarting") ||
			strings.HasPrefix(s, "HQ 之前退出了，正在它原来的窗口里重新拉起") {
			return true
		}
	}
	return false
}

// bottomLines returns up to the last n non-whitespace-blank lines of the capture — the
// bottom region where an agent's active prompt/menu lives. It trims on raw whitespace
// (NOT clean()) because clean() strips the very selector glyph the composer row is
// detected by, which would swallow an empty `❯ ` prompt row as if it were chrome.
func bottomLines(text string, n int) []string {
	lines := strings.Split(text, "\n")
	end := len(lines)
	for end > 0 && strings.TrimSpace(lines[end-1]) == "" {
		end--
	}
	lo := end - n
	if lo < 0 {
		lo = 0
	}
	return lines[lo:end]
}

// IsComposerReady reports whether the capture shows an agent whose composer is
// input-ready and settled enough to receive a pasted goal: the input prompt row is
// present, no PRE-TURN blocking gate (trust/permission) is up, and no still-booting
// banner is on screen. It is the SCREEN half of the spawn readiness handshake
// (launched → ready → content-verified → submitted); the caller adds the
// two-stable-samples check. Agent "" uses the default (Claude) signatures; a named
// agent also checks its own. Pure string predicate — no tmux.
func IsComposerReady(capture, agent string) bool {
	return hasPromptLine(capture, agent) &&
		!IsStartupGate(capture, agent) &&
		!hasBootBanner(capture, agent)
}

// NotReadyReason names, in one diagnostic line, WHY IsComposerReady is false for this
// capture — "" when it is ready. It is the screen half of a ready-gate failure report:
// the caller adds what only it can see (the agent never launched; the composer never
// settled). Ordered most-actionable first, and each branch says what to DO about it,
// because the reader of this string is someone whose dispatch just failed.
//
// English-only by the same convention `dispatch`'s evidence strings follow: this is
// diagnostic DATA embedded in `--json` output, not a UI string (the ✗ line that
// introduces it is localized).
func NotReadyReason(capture, agent string) string {
	if IsStartupGate(capture, agent) {
		return "the agent is at a startup gate and needs a keypress before it can take a task"
	}
	if line := BootBannerLine(capture, agent); line != "" {
		return "a startup banner is on screen: " + line
	}
	if WaitingOptions(capture) != nil {
		return "the pane is at a choice menu, not a goal-ready composer"
	}
	if !hasPromptLine(capture, agent) {
		return "no composer prompt row on screen (the agent has not drawn its input box)"
	}
	return ""
}

// looksLikeStartupChooser reports whether the bottom-of-screen menu is agent
// session-startup chrome (Claude's default hook-backed startup gate or any
// registered agent's reopened-session picker) rather than an active menu the
// user can answer via WaitingOptions. Codex and Antigravity trust gates stay in
// WaitingOptions so phone/Web viewers see them as waiting and can tap 1/2.
func looksLikeStartupChooser(window string) bool {
	if hasDefaultStartupGate(window) {
		return true
	}
	for _, raw := range bottomLines(ansi.StripDroppingFaint(window), gateRegionLines) {
		line := strings.TrimLeft(raw, "│╭╰╮╯─ \t")
		for _, sigs := range startupPickers {
			for _, sig := range sigs {
				if strings.Contains(line, sig) {
					return true
				}
			}
		}
	}
	return false
}

// hasMenuNavigationFooter reports whether the lines below an option block carry
// interactive menu navigation hints (such as Antigravity's "↑/↓ Navigate" or
// "Enter to select"). Used to distinguish a real "> 1. ..." menu cursor from a
// Markdown blockquote in prose.
func hasMenuNavigationFooter(lines []string) bool {
	compact := strings.ReplaceAll(strings.ToLower(ansi.Strip(strings.Join(lines, "\n"))), "\n", "")
	return (strings.Contains(compact, "↑/↓") && strings.Contains(compact, "navigate")) ||
		strings.Contains(compact, "enter to select") ||
		strings.Contains(compact, "enter to confirm")
}

// ActionableWaitingOptions returns WaitingOptions only when the active
// on-screen prompt represents an actionable agent wait (permission approval,
// user question, or trust gate), excluding optional post-turn CLI feedback
// surveys such as Antigravity's "[1] Good  [2] Fine  [3] Bad  [0] Skip".
// Callers that promote a pane to waiting status (radar, notifications, HQ
// wakes, interaction) should use this; dispatch keeps WaitingOptions so it
// never pastes a normal prompt into a survey bar that replaced the composer.
func ActionableWaitingOptions(text string) []Option {
	opts := WaitingOptions(text)
	if len(opts) == 0 || isFeedbackSurvey(text, opts) {
		return nil
	}
	return opts
}

// IsFeedbackSurvey reports whether text currently shows an active optional CLI
// feedback/satisfaction survey (such as Antigravity's "How's the CLI experience
// so far? Help us improve: [1] Good [2] Fine [3] Bad [0] Skip") rather than an
// actionable agent wait.
func IsFeedbackSurvey(text string) bool {
	opts := WaitingOptions(text)
	return len(opts) > 0 && isFeedbackSurvey(text, opts)
}

// FeedbackSurveyDismissOption returns the verified Skip/Dismiss choice ONLY when
// text shows an optional CLI feedback survey (IsFeedbackSurvey == true). Real
// permission, approval, question, or trust menus always return false so callers
// can never auto-dismiss an actionable user decision.
func FeedbackSurveyDismissOption(text string) (Option, bool) {
	opts := WaitingOptions(text)
	if len(opts) == 0 || !isFeedbackSurvey(text, opts) {
		return Option{}, false
	}
	for _, o := range opts {
		if o.N < 0 || o.N > 9 {
			continue
		}
		switch strings.ToLower(strings.TrimSpace(o.Label)) {
		case "skip", "dismiss":
			return o, true
		}
	}
	return Option{}, false
}

func isFeedbackSurvey(text string, opts []Option) bool {
	if isFeedbackSurveyOptions(opts) {
		return true
	}
	// Secondary heading check over the bottom window with whitespace collapsed so
	// narrow terminal soft-wraps (e.g. "Help us impr\nove:") still match.
	lines := strings.Split(text, "\n")
	lo := len(lines) - 28
	if lo < 0 {
		lo = 0
	}
	joined := strings.ToLower(strings.Join(strings.Fields(ansi.Strip(strings.Join(lines[lo:], "\n"))), " "))
	compact := strings.ReplaceAll(joined, " ", "")
	return strings.Contains(joined, "how's the cli experience") ||
		strings.Contains(joined, "how is the cli experience") ||
		strings.Contains(joined, "how is claude doing this session") ||
		strings.Contains(compact, "how'sthecliexperience") ||
		strings.Contains(compact, "howisthecliexperience")
}

func isFeedbackSurveyOptions(opts []Option) bool {
	ratings := 0
	hasDismiss := false
	for _, o := range opts {
		switch strings.ToLower(strings.TrimSpace(o.Label)) {
		case "good", "fine", "bad", "great", "poor":
			ratings++
		case "skip", "dismiss":
			hasDismiss = true
		}
	}
	return ratings >= 2 && hasDismiss
}

// WaitingOptions returns the on-screen choice block ONLY when it looks like an
// ACTIVE approval menu the agent is blocked on: a run of ≥2 numbered options in
// the bottom of the capture, with a selector cursor present. It's deliberately
// stricter than ParseOptions (which callers use once a pane is already known to
// be waiting) so it can be used to DETECT waiting without false-positiving on a
// numbered list. Returns nil otherwise.
func WaitingOptions(text string) []Option {
	lines := strings.Split(text, "\n")
	end := len(lines)
	for end > 0 && clean(lines[end-1]) == "" && !isBareComposerLine(ansi.Strip(lines[end-1])) {
		end-- // ignore trailing blank / chrome-only lines without swallowing an empty composer prompt
	}
	if end == 0 {
		return nil
	}
	lo := end - 28 // wide enough for 4-option menus soft-wrapped on narrow mobile panes
	if lo < 0 {
		lo = 0
	}
	window := lines[lo:end]
	joined := strings.Join(window, "\n")
	if looksLikeStartupChooser(joined) {
		return nil // a session-startup menu, not an agent task-wait
	}
	opts := ParseOptions(joined)
	if len(opts) < 2 {
		return nil // a real menu has ≥2 choices; a lone "1." is likely a list item
	}
	// If the bottom of the window is an inline bracketed choice prompt (e.g.
	// "[1] Good  [2] Fine  [3] Bad  [0] Skip") rather than a vertical numbered run,
	// parseInlineBracketOptions already verified recency, prompt context, and no
	// trailing composer below it.
	if inline := parseInlineBracketOptions(window); len(inline) >= 2 {
		return inline
	}
	// Track the LAST menu run in window (restarting whenever "1." appears) so both
	// the highlighted row and the bottom-most option row belong to the active menu.
	runWant := 1
	selectedAt := -1
	selectedASCII := false
	lastOptAt := -1
	for i, l := range window {
		m := numbered.FindStringSubmatch(clean(l))
		if m == nil {
			continue
		}
		n := 0
		for _, c := range m[1] {
			n = n*10 + int(c-'0')
		}
		unicodeSel := selectorLeads(l, selectorGlyphs)
		asciiSel := !unicodeSel && selectorLeads(l, ">")
		if n == 1 {
			runWant = 2
			lastOptAt = i
			selectedAt = -1
			selectedASCII = false
			if unicodeSel || asciiSel {
				selectedAt = i
				selectedASCII = asciiSel
			}
			continue
		}
		if n == runWant {
			runWant++
			lastOptAt = i
			if unicodeSel || asciiSel {
				selectedAt = i
				selectedASCII = asciiSel
			}
		}
	}
	// Keep the recency bound anchored on the menu's LAST option row so buried
	// scrollback menus (>14 non-blank lines above current output) still return nil
	// even when wrapped options above it needed the 28-line window.
	if selectedAt < 0 || lastOptAt < 0 || len(window)-1-lastOptAt >= 14 {
		return nil
	}
	if selectedASCII && !hasMenuNavigationFooter(window[lastOptAt+1:]) {
		return nil
	}
	// An answered menu can remain near the bottom above a NEW composer.
	// Its old highlighted option is still visible, but the later input prompt
	// proves the agent is no longer asking for that choice.
	for _, l := range window[lastOptAt+1:] {
		if isBareComposerLine(ansi.Strip(l)) && !numbered.MatchString(clean(l)) {
			return nil
		}
	}
	return opts
}

// clean strips the menu's box-drawing/selector chrome so numbered() can match the
// content: ANSI color/hyperlink escapes anywhere in the line, then the leading
// │ ╭ ╰ ╮ ╯ ─ space and the ❯ / > selector, and a trailing │ + padding spaces.
func clean(s string) string {
	s = ansi.Strip(s) // CSI + OSC escapes → plain, so labels/box-detection are text
	s = strings.TrimSpace(s)
	s = strings.TrimLeft(s, "│╭╰╮╯─ \t")
	s = strings.TrimLeft(s, selectorGlyphs+"> \t") // ❯ (Claude) › ▶ ▸ → (others) > and padding
	s = strings.TrimRight(s, "│ \t")
	return s
}
