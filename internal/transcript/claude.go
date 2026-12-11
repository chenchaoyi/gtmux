package transcript

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"

	"github.com/chenchaoyi/gtmux/internal/state"
)

// Claude Code logs live at ~/.claude/projects/<cwd-slug>/<sessionId>.jsonl, one
// JSON event per line. We glob by sessionId so we never reconstruct the cwd-slug
// encoding. Each line has a top-level `type`; the conversation is reconstructed
// linearly (a full parentUuid DAG is overkill for a recent-history glance):
//   user prompt → assistant text/tool_use* … → final assistant text.
//
// Schema notes (from the 2026-06 prior-art survey, see docs/design/RESEARCH-…):
//   - message.content is `string | block[]`; user prompts are often a bare string.
//   - tool results come back as `user` events whose content is tool_result blocks
//     — those are NOT new prompts, so they don't open a turn.
//   - the FINAL assistant message has stop_reason=="end_turn" (tool_use is mid-turn);
//     we approximate by letting the latest assistant text win.
//   - isMeta (slash-command echo), isSidechain (sub-agent) and isCompactSummary (the
//     post-/compact continuation message, which reads as a user prompt but is written by
//     the harness) entries are skipped so they don't pollute the main timeline.
//   - unknown `type` values (ai-title/queue-operation/attachment/…) are ignored.

type claudeLine struct {
	Type        string `json:"type"`
	IsMeta      bool   `json:"isMeta"`
	IsSidechain bool   `json:"isSidechain"`
	// isCompactSummary marks the continuation message Claude writes after a /compact:
	// role "user", plain-string content, beginning "This session is being continued from
	// a previous conversation…". Nobody typed it. Without this flag it parses as an
	// ordinary prompt, and every surface then shows the summary of the last session as
	// something the COMMANDER said — the same confusion that made an HQ shift misread its
	// own output as an instruction on 2026-08-03. Verified against two real logs on this
	// machine: the flag is present and no other field distinguishes the entry.
	IsCompactSummary bool `json:"isCompactSummary"`
	// isApiErrorMessage marks an assistant entry that IS an API/tool error (Claude
	// Code writes one per failed attempt, e.g. "API Error: Unable to connect to
	// API"). Only meaningful as the LAST message — mid-turn ones usually recovered.
	IsAPIError bool           `json:"isApiErrorMessage"`
	Timestamp  string         `json:"timestamp"`
	Message    *claudeMessage `json:"message"`
}

type claudeMessage struct {
	Role       string          `json:"role"`
	Content    json.RawMessage `json:"content"`
	StopReason string          `json:"stop_reason"`
}

type claudeBlock struct {
	Type    string          `json:"type"`
	Text    string          `json:"text"`
	Name    string          `json:"name"`
	Input   json.RawMessage `json:"input"`
	Content json.RawMessage `json:"content"` // tool_result payload (string | block[])
}

const claudePathCacheCap = 512

var (
	claudePathMu    sync.Mutex
	claudePathHome  string
	claudePathCache = map[string]string{}
)

func claudeLogPath(sessionID string) string {
	if sessionID == "" {
		return ""
	}
	projectsDir := claudeProjectsDir()
	claudePathMu.Lock()
	if claudePathHome != projectsDir {
		claudePathHome = projectsDir
		claudePathCache = map[string]string{}
	}
	cached := claudePathCache[sessionID]
	claudePathMu.Unlock()
	if cached != "" {
		if fi, err := os.Stat(cached); err == nil && !fi.IsDir() {
			return cached
		}
	}
	matches, _ := filepath.Glob(filepath.Join(projectsDir, "*", sessionID+".jsonl"))
	if len(matches) > 0 {
		claudePathMu.Lock()
		if len(claudePathCache) >= claudePathCacheCap {
			claudePathCache = map[string]string{}
		}
		claudePathCache[sessionID] = matches[0]
		claudePathMu.Unlock()
		return matches[0]
	}
	return ""
}

func claudeProjectsDir() string {
	return filepath.Join(state.Home(), ".claude", "projects")
}

// claudeStep folds one Claude log line into the parse state: a real user prompt
// opens a turn; tool_result-only user events are skipped; assistant text/tool_use
// extend the open turn (latest text wins → the final reply).
func claudeStep(line string, st *parseState) {
	var e claudeLine
	if json.Unmarshal([]byte(line), &e) != nil || e.Message == nil || e.IsSidechain {
		return
	}
	switch e.Type {
	case "user":
		if e.IsMeta || e.IsCompactSummary {
			raw := claudeContextText(e.Message.Content)
			if e.IsCompactSummary {
				st.addContext("Conversation summary", raw, "claude/user.compact-summary", e.Timestamp)
			} else {
				if out, ok := extractClaudeLocalCommandOutput(raw); ok {
					if out != "" && st.cur != nil && st.cur.Kind == "command" {
						st.addText(out)
					}
					return
				}
				st.promptContexts(raw, "claude/user.meta", e.Timestamp)
			}
			return
		}
		prompt, isPrompt := claudePrompt(e.Message.Content)
		if !isPrompt {
			raw := claudeContextText(e.Message.Content)
			if cmd, ok := extractClaudeLocalCommand(raw); ok {
				st.openCommand(cmd, e.Timestamp)
				if out, ok := extractClaudeLocalCommandOutput(raw); ok && out != "" {
					st.addText(out)
				}
				return
			}
			if out, ok := extractClaudeLocalCommandOutput(raw); ok {
				if out != "" && st.cur != nil && st.cur.Kind == "command" {
					st.addText(out)
				}
				return
			}
			st.promptContexts(raw, "claude/user.content", e.Timestamp)
			return // a tool_result-only user event — not a new turn
		}
		st.open(prompt, e.Timestamp)
		st.promptContexts(claudeContextText(e.Message.Content), "claude/user.content", e.Timestamp)
	case "assistant":
		st.ensure() // tail may have started mid-turn (no preceding prompt)
		text, steps := claudeAssistant(e.Message.Content)
		if st.cur != nil && st.cur.Kind == "command" && (text != "" || len(steps) > 0) {
			// Prompt-expanding slash commands and skills run as full assistant turns
			// once the model emits prose or tool steps.
			st.cur.Kind = ""
		}
		if text != "" {
			st.addText(text) // each assistant text starts a new bubble
		}
		st.addSteps(steps) // its tool calls attach to that bubble (intermediate process)
	}
}

func claudeContextText(raw json.RawMessage) string {
	var text string
	if json.Unmarshal(raw, &text) == nil {
		return text
	}
	var blocks []claudeBlock
	if json.Unmarshal(raw, &blocks) != nil {
		return ""
	}
	var parts []string
	for _, block := range blocks {
		if block.Type == "text" {
			parts = append(parts, block.Text)
		}
	}
	return strings.Join(parts, "\n")
}

// claudePrompt extracts a user-typed prompt from message.content. Returns ok=false
// when the content is a tool result (not a real prompt) or empty/meta wrapper.
func claudePrompt(raw json.RawMessage) (string, bool) {
	if len(raw) == 0 {
		return "", false
	}
	// content as a bare string (the common typed-prompt case).
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return CleanUserPrompt(s)
	}
	// content as blocks: collect typed text, plus any user feedback embedded in a
	// tool_result (a tool REJECTED with "No, and tell Claude what to do" — the typed
	// message lives inside the rejection result, not a plain prompt; without this it
	// silently vanishes from the chat). Plain tool_result OUTPUT still yields nothing.
	var blocks []claudeBlock
	if json.Unmarshal(raw, &blocks) != nil {
		return "", false
	}
	var parts []string
	for _, b := range blocks {
		if b.Type == "text" && strings.TrimSpace(b.Text) != "" {
			parts = append(parts, strings.TrimSpace(b.Text))
		} else if b.Type == "tool_result" {
			if fb := toolResultFeedback(b.Content); fb != "" {
				parts = append(parts, fb)
			}
		}
	}
	if len(parts) == 0 {
		return "", false // tool_result OUTPUT / image only
	}
	return CleanUserPrompt(strings.Join(parts, "\n"))
}

// rejectFeedbackMarker precedes the user's typed message inside a tool_result when
// they reject a tool use with "No, and tell Claude what to do (esc)" — Claude Code
// embeds the feedback in the rejection result rather than logging a plain prompt.
const rejectFeedbackMarker = "To tell you how to proceed, the user said:"

// toolResultFeedback returns the user's typed feedback from a tool_result block's
// content, or "" when there is none. A real tool OUTPUT result has array content
// (or a string without the marker) → "". A plain rejection ("…wait for the user to
// tell you how to proceed.") lacks the marker → "".
func toolResultFeedback(content json.RawMessage) string {
	if len(content) == 0 {
		return ""
	}
	var s string
	if json.Unmarshal(content, &s) != nil {
		return "" // array/object content = real tool output, not feedback
	}
	i := strings.Index(s, rejectFeedbackMarker)
	if i < 0 {
		return ""
	}
	return strings.TrimSpace(s[i+len(rejectFeedbackMarker):])
}

// harnessBlockRe strips the synthetic XML-ish blocks the Claude Code harness
// injects INTO user content — context reminders and background-task notices. They
// are not typed by the user, so they must never surface as chat prompts (a turn
// that is ONLY such a block collapses to empty and is dropped; one appended to a
// real prompt is just trimmed off). `\b[^>]*>` tolerates attributes on the open tag.
var harnessBlockRe = regexp.MustCompile(`(?s)<(system-reminder|task-notification)\b[^>]*>.*?</(system-reminder|task-notification)>`)

// harnessOpenRe strips a DANGLING open block — a `<task-notification>`/`<system-reminder>`
// whose close tag is absent (truncated/streamed content). Without this a fragment like
// `<task-notification> <task-id>b50xphl27</` survives and is read back as a goal.
var harnessOpenRe = regexp.MustCompile(`(?s)<(system-reminder|task-notification)\b[^>]*>.*`)

// CleanUserPrompt strips system-injected content (harness reminder/task-notification
// blocks — closed OR truncated, `[SYSTEM NOTIFICATION …]` notices, and gtmux's own
// wake lines echoed back into a pane) from a raw prompt, and reports whether a real
// user-TYPED prompt remains. Shared by the transcript parser AND the hook's
// UserPromptSubmit path, so a system injection never surfaces as a goal or a nudge.
//
// It answers "does this render as a chat turn". A caller deciding whether the USER
// ACTED wants ClassifyUserPrompt instead — a slash command is not typed prose, but it
// is very much the user doing something.
func CleanUserPrompt(s string) (string, bool) {
	if text, kind := ClassifyUserPrompt(s); kind == PromptUser {
		return text, true
	}
	return "", false // a slash command's NAME is not a prompt — see ClassifyUserPrompt
}

// Prompt kinds — what a raw UserPromptSubmit payload actually IS.
const (
	PromptUser  = "user"  // prose the user typed; text is the cleaned prompt
	PromptSlash = "slash" // a slash-command invocation; text is the command name
	PromptDrop  = "drop"  // not authored by the user (harness, gtmux's own echo) — silent
)

// ClassifyUserPrompt strips system-injected content and classifies what remains.
// The distinction PromptSlash makes exists because a slash command (`/compact`,
// `/model`, a custom `/deploy`) carries no prose and so used to be dropped as "not a
// user prompt" — reaching HQ as silence, even though it changes what a session is
// doing. It is a user ACT with a machine-readable name, not a message.
func ClassifyUserPrompt(s string) (text, kind string) {
	s = stripInjected(s)
	s = unwrapQuestionReplies(s)
	switch {
	case s == "":
		return "", PromptDrop
	case isSlashWrapper(s):
		return slashCommandName(s), PromptSlash
	case isClaudeMetaPrompt(s):
		return "", PromptDrop
	default:
		return normalizePromptMedia(s), PromptUser
	}
}

// gtmuxEchoPrefixes are gtmux's own injected lines. Our wake line landing back in a
// pane's prompt (an echo, a copy-paste) must never read back as a user goal. The `»`
// form is the current wake format; `[gtmux]` is the retired one, kept for old panes.
//
// The bare `» ` is deliberate: since hq-signal-ergonomics the line carries an attention
// GRADE glyph between the sigil and `gtmux·`, so matching `» gtmux·` literally stopped
// recognising our own lines — and a wake echoed back would have been read as a real user
// goal (a `goal-changed` wake about ourselves, at instruction severity). Matching the
// sigil alone is both simpler and robust to the grammar growing again; no user prompt
// begins with `» ` in practice, and the retired form stays for old panes.
var gtmuxEchoPrefixes = []string{"[gtmux]", Sigil + " "}

// Sigil is the rune every gtmux wake line opens with (hqwake.Sigil — duplicated here
// rather than imported, so the transcript parser stays free of the wake channel).
const Sigil = "»"

// stripInjected removes non-user-typed content: harness XML blocks (closed then any
// dangling open one), then any LINE that is a `[SYSTEM NOTIFICATION …]` notice or one
// of gtmux's own injected lines — INCLUDING the continuation of a wake line whose
// quoted field spans lines. A wake line quotes the commander's instruction
// (`said:"…"`, `tail:"…"`), and when that instruction itself contained newlines the
// rest of it lands on lines that carry no sigil. Dropping only the sigil line let those
// lines through as "typed" text: the transcript miner harvested them as the commander's
// words and queued one instruction three times (2026-09-12, measured by HQ: 10 of 12
// leads sourced from its own pane were such echoes). The continuation is recognised by
// quote parity — a sigil line that leaves a `"` open owns every following line until
// one closes it — so a typed line that FOLLOWS a balanced wake line (a `gtmux send`
// landing on a box that already held one) still survives, as dispatch's needle
// pipeline requires.
func stripInjected(s string) string {
	s = UnwrapPasted(s)
	s = harnessBlockRe.ReplaceAllString(s, "")
	s = harnessOpenRe.ReplaceAllString(s, "")
	var kept []string
	inQuote := false
	for _, ln := range strings.Split(s, "\n") {
		t := strings.TrimSpace(ln)
		if sessionBindingLine.MatchString(t) {
			continue
		}
		if inQuote {
			if strings.Count(t, `"`)%2 == 1 {
				inQuote = false
			}
			continue // still inside the wake line's quoted field
		}
		if isGtmuxEchoLine(t) {
			inQuote = strings.Count(t, `"`)%2 == 1
			continue
		}
		if isInjectedLine(t) {
			continue
		}
		kept = append(kept, ln)
	}
	return strings.TrimSpace(strings.Join(kept, "\n"))
}

// pastedTagRe matches the tags Claude Code (2.1.277 and later) wraps around pasted text
// when it records a prompt: `<pasted_content id="676c">` … `</pasted_content id="676c">`,
// the closing tag carrying the id too.
var pastedTagRe = regexp.MustCompile(`</?pasted_content(?:\s+id="[^"]*")?\s*>`)

// UnwrapPasted removes Claude's pasted-content tags and keeps what they wrap.
//
// gtmux delivers by pasting (a wake batch into HQ's pane, a `gtmux send` into a worker),
// so from 2.1.277 every such prompt arrived wrapped. Nothing here recognised the tags:
// a wake batch no longer reduced to nothing, so the phone's HQ chat showed the empty tag
// pair as a message from the user; the wake's batch id no longer sat at the end, so the
// delivery receipt stopped matching; and a send's fingerprint began with the tag, so it
// never matched the payload it came from. Deliveries still confirmed, through the screen
// read the receipt exists to replace. Unwrapping here, first, puts every reader back on
// the text the user or gtmux actually submitted.
func UnwrapPasted(s string) string {
	if !strings.Contains(s, "pasted_content") {
		return s
	}
	return strings.TrimSpace(pastedTagRe.ReplaceAllString(s, ""))
}

// isGtmuxEchoLine reports whether a line is one of gtmux's own injected wake or control lines.
// Real human workspace messages (`[gtmux workspace message ...]`) are never matched here.
func isGtmuxEchoLine(t string) bool {
	if strings.HasPrefix(t, "[gtmux workspace message ") {
		return false
	}
	if strings.HasPrefix(t, "[CONTROL gtmux:") {
		return true
	}
	for _, p := range gtmuxEchoPrefixes {
		if strings.HasPrefix(t, p) {
			return true
		}
	}
	if strings.HasPrefix(t, Sigil) {
		rest := strings.TrimSpace(strings.TrimPrefix(t, Sigil))
		if strings.HasPrefix(rest, "gtmux·") {
			return true
		}
		for _, g := range []string{"·", "◆", "▸", "●", "▲"} {
			if strings.HasPrefix(rest, g) && strings.Contains(rest, "gtmux·") {
				return true
			}
		}
	}
	return false
}

// gtmuxCoordinationEnvelopePrefixes lists non-human coordination and automation
// envelopes injected by gtmux. Real human `[gtmux workspace message ...]` turns
// are never included here.
var gtmuxCoordinationEnvelopePrefixes = []string{
	"[gtmux HQ inbox notice ",
	"[gtmux HQ coordination]",
	"[gtmux HQ reply to agent request ",
	"[gtmux agent note]",
	"[gtmux goal-step ",
	"[gtmux relay ",
}

func isGtmuxCoordinationEnvelope(t string) bool {
	for _, p := range gtmuxCoordinationEnvelopePrefixes {
		if strings.HasPrefix(t, p) {
			return true
		}
	}
	return false
}

// IsSystemWakePrompt reports whether raw consists solely of gtmux system-injected wake,
// control, coordination, or notification lines (as opposed to human prose or a real
// `[gtmux workspace message ...]` turn).
func IsSystemWakePrompt(raw string) bool {
	s := strings.TrimSpace(UnwrapPasted(raw))
	if s == "" || strings.HasPrefix(s, "[gtmux workspace message ") {
		return false
	}
	s = harnessBlockRe.ReplaceAllString(s, "")
	s = harnessOpenRe.ReplaceAllString(s, "")
	s = strings.TrimSpace(s)
	if s == "" || strings.HasPrefix(s, "[gtmux workspace message ") {
		return false
	}
	if isGtmuxCoordinationEnvelope(s) {
		return true
	}
	matchedSystem := false
	inQuote := false
	for _, ln := range strings.Split(s, "\n") {
		t := strings.TrimSpace(ln)
		if t == "" || sessionBindingLine.MatchString(t) {
			continue
		}
		if inQuote {
			if strings.Count(t, `"`)%2 == 1 {
				inQuote = false
			}
			continue
		}
		if isGtmuxCoordinationEnvelope(t) {
			return true
		}
		if isGtmuxEchoLine(t) {
			matchedSystem = true
			inQuote = strings.Count(t, `"`)%2 == 1
			continue
		}
		if isInjectedLine(t) {
			matchedSystem = true
			continue
		}
		return false
	}
	return matchedSystem
}

// UnwrapWorkspaceMessage strips the `[gtmux workspace message <id>; <ctx>]` delivery
// header from a human-authored HQ workspace message so analytics classify the real
// user body accurately. Non-workspace prompts are returned unchanged.
func UnwrapWorkspaceMessage(raw string) string {
	s := strings.TrimSpace(UnwrapPasted(raw))
	if !strings.HasPrefix(s, "[gtmux workspace message ") {
		return raw
	}
	if _, body, ok := strings.Cut(s, "\n"); ok {
		if trimmed := strings.TrimSpace(body); trimmed != "" {
			return trimmed
		}
	}
	return raw
}

// isInjectedLine reports whether a line was injected rather than typed.
func isInjectedLine(t string) bool {
	if strings.HasPrefix(t, "[SYSTEM NOTIFICATION") {
		return true
	}
	return isGtmuxEchoLine(t)
}

// claudeWrapperTags are the exact synthetic tags Claude injects as "user" content.
// Matching the EXACT tags (not the loose `<command-` prefix this once used) keeps a
// real prompt that happens to open with an angle bracket out of the filter.
var claudeWrapperTags = []string{
	"<command-name>", "<command-message>", "<command-args>",
	"<local-command-stdout>", "<local-command-stderr>",
}

// localCommandCaveat opens the wrapper Claude puts around local-command output.
const localCommandCaveat = "Caveat: The messages below were generated by the user while running local commands"

// isClaudeMetaPrompt filters the synthetic wrappers Claude injects as "user" content
// (slash-command echoes, local-command stdout, the local-command caveat).
func isClaudeMetaPrompt(s string) bool {
	if strings.HasPrefix(s, localCommandCaveat) {
		return true
	}
	for _, tag := range claudeWrapperTags {
		if strings.HasPrefix(s, tag) {
			return true
		}
	}
	return false
}

// isSlashWrapper reports whether the payload is a slash-command invocation — the
// `<command-name>` wrapper. Command OUTPUT (`<local-command-stdout>`) is not: the
// user's act was the command, and it already waked on its own submission.
func isSlashWrapper(s string) bool { return strings.HasPrefix(s, "<command-name>") }

// slashCommandName extracts the invoked command from a `<command-name>` wrapper
// ("" when it cannot be read — the caller still reports the act, unnamed).
func slashCommandName(s string) string {
	_, rest, found := strings.Cut(s, "<command-name>")
	if !found {
		return ""
	}
	name, _, found := strings.Cut(rest, "</command-name>")
	if !found {
		return ""
	}
	return strings.TrimSpace(name)
}

var (
	claudeAnsiCSIRe = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]`)
	claudeAnsiOSCRe = regexp.MustCompile(`\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)`)
)

func stripClaudeANSI(s string) string {
	if !strings.ContainsRune(s, '\x1b') {
		return s
	}
	s = claudeAnsiOSCRe.ReplaceAllString(s, "")
	return claudeAnsiCSIRe.ReplaceAllString(s, "")
}

func extractClaudeTag(s, tag string) (string, bool) {
	open := "<" + tag + ">"
	closeTag := "</" + tag + ">"
	_, rest, ok := strings.Cut(s, open)
	if !ok {
		return "", false
	}
	body, _, ok := strings.Cut(rest, closeTag)
	if !ok {
		return "", false
	}
	return strings.TrimSpace(body), true
}

// extractClaudeLocalCommand extracts a local slash command invocation
// (`<command-name>` + optional `<command-args>`) from a Claude user log entry.
func extractClaudeLocalCommand(raw string) (string, bool) {
	s := strings.TrimSpace(raw)
	if !strings.Contains(s, "<command-name>") {
		return "", false
	}
	name := slashCommandName(s)
	if name == "" {
		return "", false
	}
	if !strings.HasPrefix(name, "/") {
		name = "/" + name
	}
	if args, ok := extractClaudeTag(s, "command-args"); ok && args != "" {
		return name + " " + args, true
	}
	return name, true
}

// extractClaudeLocalCommandOutput extracts ANSI-stripped output from a Claude
// `<local-command-stdout>` and/or `<local-command-stderr>` log entry.
func extractClaudeLocalCommandOutput(raw string) (string, bool) {
	s := strings.TrimSpace(raw)
	found := false
	var parts []string
	if out, ok := extractClaudeTag(s, "local-command-stdout"); ok {
		found = true
		if cleaned := strings.TrimSpace(stripClaudeANSI(out)); cleaned != "" {
			parts = append(parts, cleaned)
		}
	}
	if out, ok := extractClaudeTag(s, "local-command-stderr"); ok {
		found = true
		if cleaned := strings.TrimSpace(stripClaudeANSI(out)); cleaned != "" {
			parts = append(parts, cleaned)
		}
	}
	if !found {
		return "", false
	}
	return strings.Join(parts, "\n"), true
}

// claudeAssistant returns the concatenated text of an assistant message and its
// tool_use blocks as Steps.
func claudeAssistant(raw json.RawMessage) (string, []Step) {
	var blocks []claudeBlock
	if json.Unmarshal(raw, &blocks) != nil {
		// some assistant messages carry a bare string
		var s string
		if json.Unmarshal(raw, &s) == nil {
			return strings.TrimSpace(s), nil
		}
		return "", nil
	}
	var text []string
	var steps []Step
	for _, b := range blocks {
		switch b.Type {
		case "text":
			if strings.TrimSpace(b.Text) != "" {
				text = append(text, strings.TrimSpace(b.Text))
			}
		case "tool_use":
			steps = append(steps, toolStep(b.Name, b.Name, b.Input, toolDetail(b.Input)))
		}
	}
	return strings.TrimSpace(strings.Join(text, "\n")), steps
}

// toolDetail picks a short, human-meaningful summary from a tool_use input object
// (file path / command / pattern / url …).
func toolDetail(input json.RawMessage) string {
	if len(input) == 0 {
		return ""
	}
	var m map[string]any
	if json.Unmarshal(input, &m) != nil {
		return ""
	}
	for _, k := range []string{"file_path", "path", "command", "pattern", "url", "query", "description", "prompt"} {
		if v, ok := m[k]; ok {
			if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
				return clip(s, 80)
			}
		}
	}
	return ""
}
