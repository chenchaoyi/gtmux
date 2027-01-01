package insights

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/chenchaoyi/gtmux/internal/dsh"
	"github.com/chenchaoyi/gtmux/internal/mine"

	"github.com/chenchaoyi/gtmux/internal/transcript"
	"github.com/klauspost/compress/zstd"
)

const (
	maxScanLineBytes = 4 << 20 // 4 MiB line cap for large tool outputs
	streakLoopFloor  = 3       // consecutive errors of the same tool that count as a loop
)

var (
	skillPathRe   = regexp.MustCompile(`skills/([a-zA-Z0-9._-]+)/SKILL\.md`)
	slashCmdRe    = regexp.MustCompile(`^/([a-zA-Z][a-zA-Z0-9:_-]{2,48})(?:\s|$)`)
	dollarSkillRe = regexp.MustCompile(`(?:^|\s)\$([a-z][a-z0-9]*(?:[-:][a-z0-9_-]+)+)(?:\s|$)`)
	fencedCodeRe  = regexp.MustCompile("(?s)```.*?```")
	inlineCodeRe  = regexp.MustCompile("`[^`\\n]+`")
	imagePathRe   = regexp.MustCompile(`(?i)\.(png|jpe?g|webp|gif)\b`)
	filePathRe    = regexp.MustCompile(`(?:^|[\s(\["'` + "`" + `])(?:[a-zA-Z0-9_.-]+/)+[a-zA-Z0-9_.-]+\.[a-zA-Z0-9]{1,8}\b`)
	exitCodeRe    = regexp.MustCompile(`(?i)(?:exit(?:ed)?(?:\s+with)?(?:\s+code|\s+status)?[:=\s]+|Process exited with code\s+)([1-9][0-9]*)`)

	// Built-in probe/control slash commands that are not user workflow skills.
	nonSkillSlash = map[string]bool{
		"model": true, "compact": true, "resume": true, "config": true,
		"permissions": true, "context": true, "cost": true, "mcp": true,
		"skills": true, "init": true, "fast": true, "plan": true,
		"fork": true, "diff": true, "agents": true,
		"feedback": true, "memory": true, "theme": true, "doctor": true,
		"terminal-setup": true, "sandbox": true, "approvals": true,
		"effort": true,
		"usage":  true, "clear": true, "exit": true, "quit": true,
		"help": true, "status": true, "new": true, "logout": true, "login": true,
	}

	zhCorrectionCues = []string{
		"不对", "不是这", "不是那", "应该是", "别这", "不要这", "你没", "怎么又", "还是不",
		"错了", "我说的是", "明明", "测过没", "没测", "为什么还", "太浓", "太重", "不够",
		"不专业", "重新设计", "重新做", "不行", "又复发", "又出现", "不是已经", "我不是要",
	}
	enCorrectionCues = []string{
		"that's wrong", "that is wrong", "not what i", "you didn't", "you did not",
		"you should have", "you broke", "again?", "still broken", "still not", "revert that",
		"i said", "i asked for", "did you even", "why is it still", "that's not it", "wrong file",
	}
)

// sessionAccumulator folds streamed events into a SessionSummary + carryState.
type sessionAccumulator struct {
	s            *SessionSummary
	c            *carryState
	machineHeads map[string]bool
	loc          *time.Location
}

func newAccumulator(s *SessionSummary, c *carryState, machineHeads map[string]bool) *sessionAccumulator {
	if s.HourBins == nil {
		s.HourBins = map[string]int{}
	}
	if s.Buckets == nil {
		s.Buckets = map[string]PromptBucketAccum{}
	}
	if s.Skills == nil {
		s.Skills = map[string]int{}
	}
	if s.Tools == nil {
		s.Tools = map[string]ToolAccum{}
	}
	if c.PendingTools == nil {
		c.PendingTools = map[string]string{}
	}
	if c.ToolStreaks == nil {
		c.ToolStreaks = map[string]int{}
	}
	if c.LoopCounted == nil {
		c.LoopCounted = map[string]bool{}
	}
	return &sessionAccumulator{
		s:            s,
		c:            c,
		machineHeads: machineHeads,
		loc:          time.Local,
	}
}

func (a *sessionAccumulator) meta(sessionID, cwd string) {
	if a.s.SessionID == "" && sessionID != "" {
		a.s.SessionID = sessionID
	}
	if a.s.Project == "" && cwd != "" {
		a.s.Project = normalizeProject(cwd)
	}
}

func (a *sessionAccumulator) touchTime(ts int64) {
	if ts <= 0 {
		return
	}
	if a.s.FirstAt == 0 || ts < a.s.FirstAt {
		a.s.FirstAt = ts
	}
	if ts > a.s.LastAt {
		a.s.LastAt = ts
	}
}

func (a *sessionAccumulator) recordSkill(name string) {
	a.recordSkillWithFloor(name, 3)
}

func (a *sessionAccumulator) recordAuthoritativeSkill(name string) {
	a.recordSkillWithFloor(name, 2)
}

func (a *sessionAccumulator) recordSkillWithFloor(name string, minLen int) {
	name = strings.TrimSpace(strings.TrimPrefix(name, "/"))
	name = strings.TrimPrefix(name, "$")
	if name == "" || len(name) < minLen || len(name) > 64 {
		return
	}
	if nonSkillSlash[strings.ToLower(name)] || strings.ToUpper(name) == name {
		return
	}
	a.s.Skills[name]++
}

func stripCodeSpans(raw string) string {
	if !strings.Contains(raw, "`") {
		return raw
	}
	s := fencedCodeRe.ReplaceAllString(raw, " ")
	return inlineCodeRe.ReplaceAllString(s, " ")
}

func (a *sessionAccumulator) extractSkillsFromText(raw string, allowDollar bool) {
	if raw == "" {
		return
	}
	for _, m := range skillPathRe.FindAllStringSubmatch(raw, 4) {
		if len(m) >= 2 {
			a.recordAuthoritativeSkill(m[1])
		}
	}
	if allowDollar {
		prose := stripCodeSpans(raw)
		for _, m := range dollarSkillRe.FindAllStringSubmatch(prose, 4) {
			if len(m) >= 2 {
				a.recordSkill(m[1])
			}
		}
	}
}

func (a *sessionAccumulator) humanPrompt(raw string, ts int64, hasImage bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return
	}
	// Spawn appends this footer to a dispatched goal. The audit ring may
	// already have rolled over when we first encounter an archived session.
	if strings.Contains(trimmed, "\n[gtmux agent note]") && strings.Contains(trimmed, "gtmux relay report|ask") {
		a.c.LastBucket, a.c.HasAssistant = "", false
		return
	}
	trimmed = transcript.UnwrapWorkspaceMessage(trimmed)
	if transcript.IsSystemWakePrompt(trimmed) || strings.HasPrefix(trimmed, "<codex_internal_context>") || strings.HasPrefix(trimmed, "<subagent_notification>") || strings.HasPrefix(trimmed, "<external_codex_apps_open_page>") {
		a.c.LastBucket = ""
		a.c.HasAssistant = false
		return
	}

	text, kind := transcript.ClassifyUserPrompt(trimmed)
	if kind == transcript.PromptDrop {
		a.c.LastBucket = ""
		a.c.HasAssistant = false
		return
	}
	if kind == transcript.PromptSlash {
		a.c.LastBucket, a.c.HasAssistant = "", false
		if text != "" {
			a.recordSkill(text)
		}
		return
	}

	if text == "" {
		return
	}
	if len(a.machineHeads) > 0 {
		if k := mine.HeadKey(text); k != "" && a.machineHeads[k] {
			a.c.LastBucket = ""
			a.c.HasAssistant = false
			return
		}
	}
	if m := slashCmdRe.FindStringSubmatch(text); len(m) > 1 && nonSkillSlash[strings.ToLower(m[1])] {
		a.c.LastBucket, a.c.HasAssistant = "", false
		return
	}
	a.touchTime(ts)

	// Capture slash command or $skill prefix on typed prompts.
	if m := slashCmdRe.FindStringSubmatch(text); len(m) >= 2 {
		a.recordSkill(m[1])
	}
	a.extractSkillsFromText(text, true)

	a.s.PromptCount++
	a.s.TurnCount++

	if ts > 0 {
		t := time.Unix(ts, 0).In(a.loc)
		wd := (int(t.Weekday()) + 6) % 7 // Mon=0 .. Sun=6
		key := fmt.Sprintf("%d:%d", wd, t.Hour())
		a.s.HourBins[key]++
	}

	// If this human message reacts with a correction after an assistant reply,
	// attribute the rework back to the preceding prompt style bucket.
	if a.c.HasAssistant && isCorrectionLine(text) {
		a.s.CorrectionCount++
		if a.c.LastBucket != "" {
			b := a.s.Buckets[a.c.LastBucket]
			b.Corrections++
			a.s.Buckets[a.c.LastBucket] = b
		}
	}

	bucket := classifyPromptBucket(text, hasImage)
	b := a.s.Buckets[bucket]
	b.Prompts++
	b.Turns++
	a.s.Buckets[bucket] = b
	a.c.LastBucket = bucket
	a.c.HasAssistant = false
}

func (a *sessionAccumulator) assistantReply(ts int64) {
	if a.c.LastBucket == "" {
		return
	}
	a.touchTime(ts)
	a.c.HasAssistant = true
	b := a.s.Buckets[a.c.LastBucket]
	b.Turns++
	a.s.Buckets[a.c.LastBucket] = b
}

func (a *sessionAccumulator) toolCall(callID, name, rawArgs string, ts int64) {
	if a.c.LastBucket != "" {
		a.touchTime(ts)
	}
	norm := normalizeToolName(name)
	if norm == "" {
		return
	}
	if callID != "" {
		if _, ok := a.c.PendingTools[callID]; ok {
			return
		}
		// Bound pending map size for pathological logs.
		if len(a.c.PendingTools) > 512 {
			a.c.PendingTools = map[string]string{}
		}
		a.c.PendingTools[callID] = norm
	}
	ta := a.s.Tools[norm]
	ta.Calls++
	a.s.Tools[norm] = ta

	// Detect Skill reads/invocations from tool arguments or skill tool calls
	// (do not parse $vars inside shell/tool arguments as skills).
	if rawArgs != "" {
		if norm == "read_file" || norm == "run_command" {
			a.extractSkillsFromText(rawArgs, false)
		}
		lower := strings.ToLower(norm)
		if lower == "skill" || lower == "load_skill" {
			var obj struct {
				Name  string `json:"name"`
				Skill string `json:"skill"`
			}
			if json.Unmarshal([]byte(rawArgs), &obj) == nil {
				if obj.Name != "" {
					a.recordAuthoritativeSkill(obj.Name)
				} else if obj.Skill != "" {
					a.recordAuthoritativeSkill(obj.Skill)
				}
			}
		}
	}
}

// Only a pending call may supply a result. Explicit agent status always
// wins over output text (which can quote arbitrary failing commands).
func (a *sessionAccumulator) toolResult(callID string, isErr bool, body string, ts int64) {
	tool, ok := a.c.PendingTools[callID]
	if !ok {
		return
	}
	delete(a.c.PendingTools, callID)
	a.outcome(tool, isErr, body, ts)
}

func (a *sessionAccumulator) outcome(tool string, isErr bool, body string, ts int64) {
	ta, ok := a.s.Tools[tool]
	if !ok {
		return
	}
	if a.c.LastBucket != "" {
		a.touchTime(ts)
	}
	if isErr {
		ta.Errors++
		streak := a.c.ToolStreaks[tool] + 1
		a.c.ToolStreaks[tool] = streak
		if streak > ta.MaxStreak {
			ta.MaxStreak = streak
		}
		if streak >= streakLoopFloor && !a.c.LoopCounted[tool] {
			ta.Loops++
			a.c.LoopCounted[tool] = true
		}
		if ta.TopError == "" {
			ta.TopError, _ = RedactText(compactErrorSample(body))
		}
	} else {
		a.c.ToolStreaks[tool] = 0
		a.c.LoopCounted[tool] = false
	}
	a.s.Tools[tool] = ta
}

func (a *sessionAccumulator) addDeltaTokens(inTok, cachedTok, outTok int64) {
	if inTok > 0 {
		a.s.InputTokens += inTok
	}
	if cachedTok > 0 {
		a.s.CachedTokens += cachedTok
	}
	if outTok > 0 {
		a.s.OutputTokens += outTok
	}
}

func (a *sessionAccumulator) setCumulativeTokens(inTok, cachedTok, outTok int64) {
	if inTok > a.c.LastCumIn {
		a.s.InputTokens += inTok - a.c.LastCumIn
		a.c.LastCumIn = inTok
	}
	if cachedTok > a.c.LastCumCached {
		a.s.CachedTokens += cachedTok - a.c.LastCumCached
		a.c.LastCumCached = cachedTok
	}
	if outTok > a.c.LastCumOut {
		a.s.OutputTokens += outTok - a.c.LastCumOut
		a.c.LastCumOut = outTok
	}
}

func (a *sessionAccumulator) finalizeFriction() {
	var totalToolErrors, totalToolLoops int
	for _, ta := range a.s.Tools {
		totalToolErrors += ta.Errors
		totalToolLoops += ta.Loops
	}
	score := 0
	var reasons []string
	if totalToolLoops > 0 {
		score += totalToolLoops * 35
		reasons = append(reasons, fmt.Sprintf("tool_loop:%d", totalToolLoops))
	}
	if a.s.PromptCount >= 3 {
		corrRate := float64(a.s.CorrectionCount) / float64(a.s.PromptCount)
		if corrRate >= 0.35 && a.s.CorrectionCount >= 2 {
			score += int(corrRate * 60)
			reasons = append(reasons, fmt.Sprintf("high_rework:%d%%", int(corrRate*100+0.5)))
		}
	}
	if totalToolErrors >= 5 {
		score += totalToolErrors * 4
		reasons = append(reasons, fmt.Sprintf("tool_errors:%d", totalToolErrors))
	}
	if a.s.TurnCount >= 40 && a.s.CorrectionCount >= 3 {
		score += 15
		reasons = append(reasons, "long_rework_session")
	}
	if score > 100 {
		score = 100
	}
	a.s.FrictionScore = score
	a.s.FrictionReasons = reasons
}

func classifyPromptBucket(text string, hasImage bool) string {
	if hasImage || imagePathRe.MatchString(text) || filePathRe.MatchString(text) ||
		strings.Contains(text, "```") || strings.Contains(text, "Error:") ||
		strings.Contains(text, "FAIL\t") || strings.Contains(text, "traceback") {
		return BucketGrounded
	}
	runes := utf8.RuneCountInString(text)
	lines := strings.Count(text, "\n") + 1
	if runes >= 80 || lines >= 3 {
		return BucketStructured
	}
	if runes >= 20 {
		return BucketMedium
	}
	return BucketShortVague
}

func isCorrectionLine(text string) bool {
	if utf8.RuneCountInString(text) > 600 {
		return false
	}

	for _, p := range zhCorrectionCues {
		if strings.Contains(text, p) {
			return true
		}
	}
	lower := strings.ToLower(text)
	for _, p := range enCorrectionCues {
		if strings.Contains(lower, p) {
			return true
		}
	}
	return false
}

func normalizeToolName(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}
	if idx := strings.LastIndex(name, ":"); idx >= 0 && idx+1 < len(name) {
		name = name[idx+1:]
	}
	switch strings.ToLower(name) {
	case "bash", "exec_command", "shell", "local_shell", "exec", "run_command", "run_shell_command":
		return "run_command"
	case "edit", "edit_file", "replace_file_content", "multi_replace_file_content", "apply_patch":
		return "edit_file"
	case "write", "write_file", "write_to_file":
		return "write_file"
	case "read", "read_file", "view_file":
		return "read_file"
	case "grep", "grep_search", "find_by_name", "glob":
		return "search_files"
	case "websearch", "web_search", "search_web":
		return "search_web"
	default:
		return name
	}
}

func normalizeProject(cwd string) string {
	cwd = strings.TrimSpace(cwd)
	if cwd == "" {
		return ""
	}
	base := filepath.Base(filepath.Clean(cwd))
	if filepath.IsAbs(cwd) {
		dir := filepath.Clean(cwd)
		if filepath.Dir(dir) == "/Users" || filepath.Dir(dir) == "/home" || dir == "/root" {
			return ""
		}
		for d := dir; d != filepath.Dir(d); d = filepath.Dir(d) {
			git := filepath.Join(d, ".git")
			if info, err := os.Lstat(git); err == nil {
				if info.IsDir() {
					return filepath.Base(d)
				}
				if info.Mode().IsRegular() && info.Size() < 4096 {
					raw, _ := os.ReadFile(git)
					if target, ok := strings.CutPrefix(strings.TrimSpace(string(raw)), "gitdir: "); ok {
						if !filepath.IsAbs(target) {
							target = filepath.Join(d, target)
						}
						worktrees := filepath.Dir(target)
						if filepath.Base(worktrees) == "worktrees" && filepath.Base(filepath.Dir(worktrees)) == ".git" {
							return filepath.Base(filepath.Dir(filepath.Dir(worktrees)))
						}
					}
				}
				break
			}
			// Historical sibling worktrees can outlive their .git pointer.
			if repo, ok := strings.CutSuffix(filepath.Base(d), "-wt"); ok && repo != "" {
				if info, err := os.Stat(filepath.Join(filepath.Dir(d), repo, ".git")); err == nil && info.IsDir() {
					return repo
				}
			}
		}
		if strings.HasPrefix(dir, "/private/tmp/") || strings.HasPrefix(dir, "/tmp/") || strings.HasPrefix(dir, "/var/folders/") || strings.HasPrefix(dir, "/private/var/folders/") {
			return ""
		}
	}
	if base == "-" || base == "new-chat" || base == ".." || base == "." || base == "/" || base == "" {
		return ""
	}
	return base
}

func trimValidUTF8Prefix(s string, maxBytes int) string {
	if len(s) <= maxBytes {
		return s
	}
	s = s[:maxBytes]
	for len(s) > 0 {
		r, size := utf8.DecodeLastRuneInString(s)
		if r != utf8.RuneError || size != 1 {
			break
		}
		s = s[:len(s)-1]
	}
	return s
}

func detectToolErrorSample(body string) string {
	if body == "" {
		return ""
	}
	if m := exitCodeRe.FindStringIndex(strings.TrimSpace(body)); m != nil && m[0] == 0 {
		return compactErrorSample(body)
	}
	head := trimValidUTF8Prefix(body, 400)
	lower := strings.ToLower(strings.TrimSpace(head))
	for _, marker := range []string{
		"apply_patch verification failed", "error:", "failed to ", "permission denied",
		"no such file or directory", "not found in file", "syntax error",
		"compilation failed", "unexpected eof",
	} {
		if strings.HasPrefix(lower, marker) {
			return compactErrorSample(head)
		}
	}
	return ""
}

func compactErrorSample(s string) string {
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if runes := []rune(line); len(runes) > 96 {
			line = string(runes[:96]) + "…"
		}
		return line
	}
	return ""
}

func parseTS(s string) int64 {
	if s == "" {
		return 0
	}
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return 0
	}
	return t.Unix()
}

// readLinesFrom scans complete newline-terminated lines from byte offset start.
// Returning the exact byte offset immediately after the last complete '\n'
// guarantees arbitrary incremental chunk splits never split or lose a JSON record.
func readLinesFrom(path string, start int64, fn func(line string)) (int64, int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return start, 0, err
	}
	defer f.Close()
	if start > 0 {
		if _, err := f.Seek(start, io.SeekStart); err != nil {
			return start, 0, err
		}
	}
	var reader io.Reader = f
	if strings.HasSuffix(path, ".zst") {
		decoder, err := zstd.NewReader(f, zstd.WithDecoderConcurrency(1), zstd.WithDecoderMaxMemory(64<<20))
		if err != nil {
			return start, 0, err
		}
		defer decoder.Close()
		reader = decoder
	}
	r := bufio.NewReaderSize(reader, 64*1024)
	offset := start
	var bytesRead int64
	var buf []byte
	var lineBytes int64
	oversized := false
	for {
		frag, err := r.ReadSlice('\n')
		if len(frag) > 0 {
			lineBytes += int64(len(frag))
			if !oversized {
				if lineBytes > maxScanLineBytes {
					oversized = true
					buf = nil
				} else if err == bufio.ErrBufferFull || len(buf) > 0 {
					buf = append(buf, frag...)
				}
			}
		}
		if err == bufio.ErrBufferFull {
			continue
		}
		if err == nil {
			offset += lineBytes
			bytesRead += lineBytes
			if !oversized {
				raw := frag
				if len(buf) > 0 {
					raw = buf
				}
				fn(strings.TrimRight(string(raw), "\r\n"))
			}
			if cap(buf) > 256*1024 {
				buf = nil
			} else {
				buf = buf[:0]
			}
			lineBytes = 0
			oversized = false
			continue
		}
		if err == io.EOF {
			if lineBytes > 0 && !oversized {
				raw := frag
				if len(buf) > 0 {
					raw = buf
				}
				// Complete trailing line without final newline at EOF.
				trimmed := strings.TrimSpace(string(raw))
				if len(trimmed) > 0 && json.Valid([]byte(trimmed)) {
					offset += lineBytes
					bytesRead += lineBytes
					fn(trimmed)
				}
			}
			return offset, bytesRead, nil
		}
		return offset, bytesRead, err
	}
}

// scanFile incrementally advances a single agent transcript file.
func scanFile(agent, path string, start int64, acc *sessionAccumulator) (int64, int64, error) {
	switch agent {
	case "claude":
		return scanClaude(path, start, acc)
	case "codex":
		return scanCodex(path, start, acc)
	case "agy":
		return scanAgy(path, start, acc)
	case "kimi":
		return scanKimi(path, start, acc)
	case "opencode":
		return scanOpencode(path, start, acc)
	case "dsh":
		return scanDSH(path, start, acc)
	case "cursor":
		return scanCursor(path, start, acc)
	case "gemini":
		return scanGemini(path, start, acc)
	default:
		return start, 0, nil
	}
}

func scanClaude(path string, start int64, acc *sessionAccumulator) (int64, int64, error) {
	type claudeBlock struct {
		Type      string          `json:"type"`
		Text      string          `json:"text"`
		ID        string          `json:"id"`
		Name      string          `json:"name"`
		Input     json.RawMessage `json:"input"`
		ToolUseID string          `json:"tool_use_id"`
		IsError   bool            `json:"is_error"`
		Content   json.RawMessage `json:"content"`
	}
	type claudeRec struct {
		Type             string `json:"type"`
		SessionID        string `json:"sessionId"`
		CWD              string `json:"cwd"`
		Timestamp        string `json:"timestamp"`
		IsMeta           bool   `json:"isMeta"`
		IsSidechain      bool   `json:"isSidechain"`
		IsCompactSummary bool   `json:"isCompactSummary"`
		Message          *struct {
			Content json.RawMessage `json:"content"`
			Usage   *struct {
				InputTokens        int64 `json:"input_tokens"`
				OutputTokens       int64 `json:"output_tokens"`
				CacheReadInput     int64 `json:"cache_read_input_tokens"`
				CacheCreationInput int64 `json:"cache_creation_input_tokens"`
			} `json:"usage"`
		} `json:"message"`
	}

	fallbackSession := strings.TrimSuffix(filepath.Base(path), ".jsonl")
	return readLinesFrom(path, start, func(line string) {
		var rec claudeRec
		if json.Unmarshal([]byte(line), &rec) != nil || rec.Message == nil || rec.IsSidechain {
			return
		}
		sid := rec.SessionID
		if sid == "" {
			sid = fallbackSession
		}
		acc.meta(sid, rec.CWD)
		ts := parseTS(rec.Timestamp)
		switch rec.Type {
		case "assistant":
			if rec.Message.Usage != nil {
				u := rec.Message.Usage
				acc.addDeltaTokens(u.InputTokens+u.CacheCreationInput, u.CacheReadInput, u.OutputTokens)
			}
			var blocks []claudeBlock
			if json.Unmarshal(rec.Message.Content, &blocks) == nil {
				hasText := false
				for _, b := range blocks {
					switch b.Type {
					case "text":
						if strings.TrimSpace(b.Text) != "" {
							hasText = true
						}
					case "tool_use":
						acc.toolCall(b.ID, b.Name, string(b.Input), ts)
					}
				}
				if hasText {
					acc.assistantReply(ts)
				}
			} else {
				var s string
				if json.Unmarshal(rec.Message.Content, &s) == nil && strings.TrimSpace(s) != "" {
					acc.assistantReply(ts)
				}
			}
		case "user":
			if rec.IsMeta || rec.IsCompactSummary {
				return
			}
			var blocks []claudeBlock
			if json.Unmarshal(rec.Message.Content, &blocks) == nil {
				var hasToolResult, hasImage bool
				var texts []string
				for _, b := range blocks {
					switch b.Type {
					case "tool_result":
						hasToolResult = true
						acc.toolResult(b.ToolUseID, b.IsError, flattenRawText(b.Content), ts)
					case "image":
						hasImage = true
					case "text":
						if strings.TrimSpace(b.Text) != "" {
							texts = append(texts, b.Text)
						}
					}
				}
				if hasToolResult {
					return
				}
				acc.humanPrompt(strings.Join(texts, "\n"), ts, hasImage)
				return
			}
			var s string
			if json.Unmarshal(rec.Message.Content, &s) == nil {
				acc.humanPrompt(s, ts, false)
			}
		}
	})
}

func scanCodex(path string, start int64, acc *sessionAccumulator) (int64, int64, error) {
	type codexTokens struct {
		InputTokens  int64 `json:"input_tokens"`
		CachedTokens int64 `json:"cached_input_tokens"`
		OutputTokens int64 `json:"output_tokens"`
	}
	type codexRec struct {
		Timestamp string          `json:"timestamp"`
		Type      string          `json:"type"`
		Payload   json.RawMessage `json:"payload"`
	}
	type codexPayload struct {
		Source    json.RawMessage `json:"source"`
		Type      string          `json:"type"`
		Role      string          `json:"role"`
		ID        string          `json:"id"`
		SessionID string          `json:"session_id"`
		Cwd       string          `json:"cwd"`
		Name      string          `json:"name"`
		CallID    string          `json:"call_id"`
		Arguments string          `json:"arguments"`
		Output    json.RawMessage `json:"output"`
		Content   []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
		Info *struct {
			Total codexTokens `json:"total_token_usage"`
		} `json:"info"`
	}

	fallbackSession := strings.TrimSuffix(strings.TrimSuffix(filepath.Base(path), ".zst"), ".jsonl")
	return readLinesFrom(path, start, func(line string) {
		var rec codexRec
		if acc.c.Subagent || json.Unmarshal([]byte(line), &rec) != nil {
			return
		}
		var p codexPayload
		if json.Unmarshal(rec.Payload, &p) != nil {
			return
		}
		ts := parseTS(rec.Timestamp)
		switch rec.Type {
		case "session_meta":
			var source struct{ Subagent json.RawMessage }
			if json.Unmarshal(p.Source, &source) == nil && len(source.Subagent) > 0 {
				acc.c.Subagent = true
			}
			sid := p.ID
			if sid == "" {
				sid = p.SessionID
			}
			if sid == "" {
				sid = fallbackSession
			}
			acc.meta(sid, p.Cwd)
		case "event_msg":
			if p.Type == "token_count" && p.Info != nil {
				t := p.Info.Total
				nonCached := t.InputTokens - t.CachedTokens
				if nonCached < 0 {
					nonCached = 0
				}
				acc.setCumulativeTokens(nonCached, t.CachedTokens, t.OutputTokens)
			}
		case "response_item":

			if acc.s.SessionID == "" {
				acc.meta(fallbackSession, "")
			}
			switch p.Type {
			case "message":
				var texts []string
				hasImage := false
				for _, b := range p.Content {
					if b.Type == "input_image" || b.Type == "image" {
						hasImage = true
					}
					if strings.TrimSpace(b.Text) != "" {
						texts = append(texts, b.Text)
					}
				}
				text := strings.Join(texts, "\n")
				switch p.Role {
				case "assistant":
					if text != "" {
						acc.assistantReply(ts)
					}
				case "user":
					if transcript.IsCodexInjectedMessage(text) {
						acc.c.LastBucket, acc.c.HasAssistant = "", false
						return
					}
					acc.humanPrompt(text, ts, hasImage)
				}
			case "function_call", "custom_tool_call":
				name := p.Name
				if p.Type == "custom_tool_call" && name == "exec" {
					name = "code_exec"
				}
				acc.toolCall(p.CallID, name, p.Arguments, ts)
			case "function_call_output", "custom_tool_call_output":
				body, failed := codexOutcome(p.Output)
				acc.toolResult(p.CallID, failed, body, ts)
			}
		}
	})
}

func scanAgy(path string, start int64, acc *sessionAccumulator) (int64, int64, error) {
	type agyRec struct {
		Step      *int   `json:"step_index"`
		CallID    string `json:"tool_call_id"`
		ID        string `json:"call_id"`
		CacheRead int64  `json:"cache_read_tokens"`
		Source    string `json:"source"`
		Type      string `json:"type"`
		Status    string `json:"status"`
		Error     string `json:"error"`
		CreatedAt string `json:"created_at"`
		Content   string `json:"content"`
		ToolName  string `json:"tool_name"`
		ToolCalls []struct {
			ID   string          `json:"id"`
			Name string          `json:"name"`
			Args json.RawMessage `json:"args"`
		} `json:"tool_calls"`
		InputTokens  int64 `json:"input_tokens"`
		CachedTokens int64 `json:"cached_tokens"`
		OutputTokens int64 `json:"output_tokens"`
		Usage        *struct {
			InputTokens  int64 `json:"input_tokens"`
			CachedTokens int64 `json:"cached_tokens"`
			OutputTokens int64 `json:"output_tokens"`
		} `json:"usage"`
	}
	session := filepath.Base(filepath.Dir(filepath.Dir(filepath.Dir(path))))
	acc.meta(session, "")
	return readLinesFrom(path, start, func(line string) {
		var r agyRec
		if json.Unmarshal([]byte(line), &r) != nil {
			return
		}
		ts := parseTS(r.CreatedAt)
		switch r.Type {
		case "USER_INPUT":
			acc.c.AgyBatch = nil
			if r.Source != "" && r.Source != "USER_EXPLICIT" {
				return
			}
			text := transcript.CleanAgyUserContent(r.Content)
			if text == "" {
				return
			}
			acc.humanPrompt(text, ts, false)
		case "PLANNER_RESPONSE":
			if r.Source != "" && r.Source != "MODEL" {
				return
			}
			if r.Usage != nil {
				acc.addDeltaTokens(r.Usage.InputTokens, r.Usage.CachedTokens, r.Usage.OutputTokens)
			} else if r.InputTokens > 0 || r.OutputTokens > 0 || r.CachedTokens > 0 {
				acc.addDeltaTokens(r.InputTokens, max(r.CacheRead, r.CachedTokens), r.OutputTokens)
			}
			acc.c.AgyBatch = nil
			for i, tc := range r.ToolCalls {
				acc.toolCall(tc.ID, tc.Name, string(tc.Args), ts)
				if i >= 512 {
					continue
				}
				step := -1
				if r.Step != nil {
					step = *r.Step + i + 1
				}
				acc.c.AgyBatch = append(acc.c.AgyBatch, pendingStep{Step: step, ID: tc.ID, Name: normalizeToolName(tc.Name)})
			}
			if !strings.EqualFold(r.Status, "ERROR") && strings.TrimSpace(r.Content) != "" {
				acc.assistantReply(ts)
			}
		case "GENERIC", "TOOL_RESPONSE":
			if r.ID == "" {
				r.ID = r.CallID
			}
			if r.Source == "SYSTEM" {
				return
			}
			failed := strings.EqualFold(r.Status, "ERROR") || r.Error != ""
			if !failed && r.Status != "" && r.Status != "DONE" && r.Status != "SUCCESS" {
				return
			}
			body := r.Error
			if body == "" {
				body = r.Content
			}
			acc.agyOutcome(r.ID, r.ToolName, r.Step, failed, body, ts)
		}
	})
}

func scanKimi(path string, start int64, acc *sessionAccumulator) (int64, int64, error) {
	type kimiRec struct {
		AgentID string `json:"agentId"`
		Type    string `json:"type"`
		Time    int64  `json:"time"`
		Message *struct {
			Role      string                                 `json:"role"`
			Origin    json.RawMessage                        `json:"origin"`
			Partial   bool                                   `json:"partial"`
			ToolCalls []struct{ ID, Name, Arguments string } `json:"toolCalls"`
			Content   []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
		} `json:"message"`
		Event *struct {
			ToolCallID string `json:"toolCallId"`
			Name       string
			Args       json.RawMessage
			Part       struct{ Type, Text string }
			Type       string `json:"type"`
			Usage      *struct {
				InputOther         int64 `json:"inputOther"`
				Output             int64 `json:"output"`
				InputCacheRead     int64 `json:"inputCacheRead"`
				InputCacheCreation int64 `json:"inputCacheCreation"`
			} `json:"usage"`
		} `json:"event"`
	}
	session := filepath.Base(filepath.Dir(filepath.Dir(filepath.Dir(path))))
	acc.meta(session, "")
	return readLinesFrom(path, start, func(line string) {
		var r kimiRec
		if json.Unmarshal([]byte(line), &r) != nil {
			return
		}
		if r.AgentID != "" && r.AgentID != "main" {
			return
		}
		ts := r.Time / 1000
		switch r.Type {
		case "context.append_loop_event":
			if ev := r.Event; ev != nil {
				switch ev.Type {
				case "tool.call":
					acc.toolCall(ev.ToolCallID, ev.Name, string(ev.Args), ts)
				case "content.part":
					if ev.Part.Type == "text" && strings.TrimSpace(ev.Part.Text) != "" {
						acc.assistantReply(ts)
					}
				}
			}
			if r.Event != nil && r.Event.Usage != nil {
				u := r.Event.Usage
				acc.addDeltaTokens(u.InputOther+u.InputCacheCreation, u.InputCacheRead, u.Output)
			}
		case "context.append_message":
			if r.Message == nil || r.Message.Partial {
				return
			}
			var texts []string
			for _, p := range r.Message.Content {
				if p.Type == "text" && strings.TrimSpace(p.Text) != "" {
					texts = append(texts, p.Text)
				}
			}
			text := strings.Join(texts, "\n")
			switch r.Message.Role {
			case "assistant":
				for _, tc := range r.Message.ToolCalls {
					acc.toolCall(tc.ID, tc.Name, tc.Arguments, ts)
				}
				if text != "" {
					acc.assistantReply(ts)
				}
			case "user":
				if orig := parseKimiOrigin(r.Message.Origin); orig != "" && orig != "user" {
					return
				}
				acc.humanPrompt(text, ts, false)
			}
		}
	})
}

func scanOpencode(path string, start int64, acc *sessionAccumulator) (int64, int64, error) {
	type ocRec struct {
		Timestamp string `json:"timestamp"`
		Role      string `json:"role"`
		Text      string `json:"text"`
	}
	session := strings.TrimSuffix(filepath.Base(path), ".jsonl")
	acc.meta(session, "")
	return readLinesFrom(path, start, func(line string) {
		var r ocRec
		if json.Unmarshal([]byte(line), &r) != nil {
			return
		}
		ts := parseTS(r.Timestamp)
		switch r.Role {
		case "assistant":
			if strings.TrimSpace(r.Text) != "" {
				acc.assistantReply(ts)
			}
		case "user":
			acc.humanPrompt(r.Text, ts, false)
		}
	})
}

func scanDSH(path string, start int64, acc *sessionAccumulator) (int64, int64, error) {
	info, err := os.Stat(path)
	if err != nil {
		return start, 0, err
	}
	cursor := dsh.Cursor{Offset: start, File: info}
	err = dsh.Scan(path, &cursor, func() {}, func(line []byte) error {
		var e dsh.Event
		if err := json.Unmarshal(line, &e); err != nil {
			return err
		}
		if e.Type == "session" {
			var h dsh.Header
			if json.Unmarshal(line, &h) != nil || h.Version != 4 || h.Origin == "subagent" || h.ID == "" {
				return dsh.ErrUnsupported
			}
			acc.meta(h.ID, h.Cwd)
			return nil
		}
		if !e.AppendsHistory() {
			return nil
		}
		ts := e.Time / 1000
		if m, ok, err := dsh.PublicMessage(e); err != nil {
			return err
		} else if ok {
			if m.Role == "user" {
				acc.humanPrompt(m.Text, ts, false)
			} else {
				acc.assistantReply(ts)
			}
		}
		switch e.Type {
		case "tool/call":
			var d struct{ CallID, Name, Arguments string }
			if json.Unmarshal(e.Data, &d) == nil {
				acc.toolCall(d.CallID, d.Name, d.Arguments, ts)
			}
		case "tool/result":
			var d struct {
				Message struct {
					ToolCallID string
					IsError    bool
					Content    json.RawMessage
				}
			}
			if json.Unmarshal(e.Data, &d) == nil {
				acc.toolResult(d.Message.ToolCallID, d.Message.IsError, flattenRawText(d.Message.Content), ts)
			}
		}
		return nil
	})
	if err == nil && acc.s.SessionID != "" {
		if usage, err := dsh.Sessions.Usage(acc.s.SessionID); err == nil {
			u := usage.Total
			acc.s.InputTokens, acc.s.CachedTokens, acc.s.OutputTokens = u.Input+u.CacheWrite, u.CacheRead, u.Output
		}
	}
	return cursor.Offset, cursor.Offset - start, err
}

func flattenRawText(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var blocks []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if json.Unmarshal(raw, &blocks) == nil {
		var parts []string
		for _, b := range blocks {
			if (b.Type == "text" || b.Type == "input_text" || b.Type == "output_text" || b.Type == "") && b.Text != "" {
				parts = append(parts, b.Text)
			}
		}
		return strings.Join(parts, "\n")
	}
	return ""
}

func codexOutcome(raw json.RawMessage) (string, bool) {
	body := flattenRawText(raw)
	if strings.HasPrefix(strings.TrimSpace(body), "{") {
		var w struct {
			Output   string
			Metadata struct {
				Exit *int `json:"exit_code"`
			}
		}
		if json.Unmarshal([]byte(body), &w) == nil && w.Metadata.Exit != nil {
			return w.Output, *w.Metadata.Exit != 0
		}
	}
	// Only inspect the execution envelope, never a printed source file.
	head, output, hasOutput := strings.Cut(body, "\nOutput:")
	if hasOutput {
		if exitCodeRe.MatchString(head) {
			return strings.TrimSpace(output), true
		}
		return "", false
	}
	if sample := detectToolErrorSample(body); sample != "" {
		return sample, true
	}
	return "", false
}

type pendingStep struct {
	Step int    `json:"step"`
	ID   string `json:"id,omitempty"`
	Name string `json:"name"`
}

func (a *sessionAccumulator) agyOutcome(id, name string, step *int, failed bool, body string, ts int64) {
	batch := a.c.AgyBatch
	for i, p := range batch {
		if id != "" && p.ID != id {
			continue
		}
		if id == "" && step != nil && p.Step >= 0 && *step != p.Step {
			continue
		}
		if id == "" && name != "" && p.Name != normalizeToolName(name) {
			continue
		}
		a.c.AgyBatch = append(batch[:i], batch[i+1:]...)
		if p.ID != "" {
			a.toolResult(p.ID, failed, body, ts)
		} else if p.Name != "" {
			a.outcome(p.Name, failed, body, ts)
		}
		return
	}
	if id != "" {
		a.toolResult(id, failed, body, ts)
	}
}

func parseKimiOrigin(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var o struct {
		Kind string `json:"kind"`
	}
	if json.Unmarshal(raw, &o) == nil {
		return o.Kind
	}
	return ""
}
