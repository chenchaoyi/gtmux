package insights

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

// scanCursor reads Cursor Agent JSONL transcripts incrementally without cgo.
// Typical paths:
//   - ~/.cursor/projects/<project-slug>/agent-transcripts/<uuid>/<uuid>.jsonl
//   - ~/.cursor/projects/<project-slug>/agent-transcripts/<uuid>.jsonl
func scanCursor(path string, start int64, acc *sessionAccumulator) (int64, int64, error) {
	type cursorBlock struct {
		Type      string          `json:"type"`
		Text      string          `json:"text"`
		ID        string          `json:"id"`
		Name      string          `json:"name"`
		Input     json.RawMessage `json:"input"`
		ToolUseID string          `json:"tool_use_id"`
		IsError   bool            `json:"is_error"`
		Content   json.RawMessage `json:"content"`
	}
	type cursorRec struct {
		Role      string `json:"role"`
		Timestamp string `json:"timestamp"`
		CreatedAt string `json:"created_at"`
		SessionID string `json:"session_id"`
		CWD       string `json:"cwd"`
		Message   *struct {
			Role    string          `json:"role"`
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
	fallbackProject := cursorProjectFromPath(path)
	fallbackTS := fileMtimeUnix(path)
	acc.meta(fallbackSession, fallbackProject)

	return readLinesFrom(path, start, func(line string) {
		var rec cursorRec
		if json.Unmarshal([]byte(line), &rec) != nil {
			return
		}
		if rec.SessionID != "" {
			acc.s.SessionID = rec.SessionID
		}
		if rec.CWD != "" {
			acc.s.Project = normalizeProject(rec.CWD)
		}
		role := rec.Role
		if role == "" && rec.Message != nil {
			role = rec.Message.Role
		}
		ts := parseTS(rec.Timestamp)
		if ts == 0 {
			ts = parseTS(rec.CreatedAt)
		}
		if ts == 0 {
			ts = fallbackTS
		}
		if rec.Message == nil {
			return
		}
		if rec.Message.Usage != nil {
			u := rec.Message.Usage
			acc.addDeltaTokens(u.InputTokens+u.CacheCreationInput, u.CacheReadInput, u.OutputTokens)
		}

		// Plain string content.
		var plain string
		if json.Unmarshal(rec.Message.Content, &plain) == nil {
			plain = strings.TrimSpace(plain)
			if plain == "" {
				return
			}
			switch role {
			case "user":
				acc.humanPrompt(plain, ts, false)
			case "assistant":
				acc.assistantReply(ts)
			}
			return
		}

		// Structured block array content.
		var blocks []cursorBlock
		if json.Unmarshal(rec.Message.Content, &blocks) != nil {
			return
		}
		switch role {
		case "assistant":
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
		case "user":
			var texts []string
			hasImage := false
			for _, b := range blocks {
				switch b.Type {
				case "text":
					if strings.TrimSpace(b.Text) != "" {
						texts = append(texts, b.Text)
					}
				case "image", "input_image":
					hasImage = true
				case "tool_result":
					acc.toolResult(b.ToolUseID, b.IsError, flattenRawText(b.Content), ts)
				}
			}
			if joined := strings.TrimSpace(strings.Join(texts, "\n")); joined != "" {
				acc.humanPrompt(joined, ts, hasImage)
			}
		}
	})
}

func cursorProjectFromPath(path string) string {
	clean := filepath.ToSlash(filepath.Clean(path))
	const marker = "/projects/"
	idx := strings.Index(clean, marker)
	if idx < 0 {
		return ""
	}
	rest := clean[idx+len(marker):]
	slug, _, _ := strings.Cut(rest, "/")
	slug = strings.TrimSpace(slug)
	if slug == "" || strings.HasPrefix(slug, ".") {
		return ""
	}
	// Cursor project slugs dash-encode absolute paths like Users-alice-work-myrepo.
	// Return the last meaningful segment if it looks like a path slug, or the slug itself.
	if strings.HasPrefix(slug, "Users-") || strings.HasPrefix(slug, "home-") {
		parts := strings.Split(slug, "-")
		if len(parts) > 0 {
			// Skip temporary var-folders paths by keeping the slug label short.
			return slug
		}
	}
	return slug
}

// scanGemini reads Gemini CLI chat transcripts (`~/.gemini/tmp/<project>/chats/session-*.json`
// or `.jsonl`) in pure Go without cgo.
func scanGemini(path string, start int64, acc *sessionAccumulator) (int64, int64, error) {
	project := geminiProjectFromPath(path)
	fallbackSession := strings.TrimSuffix(strings.TrimSuffix(filepath.Base(path), ".jsonl"), ".json")
	fallbackTS := fileMtimeUnix(path)
	defer acc.meta(fallbackSession, project)

	if strings.HasSuffix(strings.ToLower(path), ".jsonl") {
		return readLinesFrom(path, start, func(line string) {
			applyGeminiJSONRecord([]byte(line), fallbackSession, project, fallbackTS, acc)
		})
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		return start, 0, err
	}
	if !json.Valid(raw) {
		return start, 0, os.ErrInvalid
	}
	applyGeminiSnapshot(raw, fallbackSession, project, fallbackTS, acc)
	return int64(len(raw)), int64(len(raw)), nil
}

type geminiToolCall struct {
	ID            string          `json:"id"`
	Name          string          `json:"name"`
	Status        string          `json:"status"`
	Args          json.RawMessage `json:"args"`
	Result        json.RawMessage `json:"result"`
	ResultDisplay json.RawMessage `json:"resultDisplay"`
}

type geminiTokens struct {
	Input   int64 `json:"input"`
	Output  int64 `json:"output"`
	Cached  int64 `json:"cached"`
	Thought int64 `json:"thought"`
	Tool    int64 `json:"tool"`
}

type geminiMessage struct {
	Type      string           `json:"type"`
	Role      string           `json:"role"`
	Timestamp string           `json:"timestamp"`
	Content   json.RawMessage  `json:"content"`
	ToolCalls []geminiToolCall `json:"toolCalls"`
	Tokens    *geminiTokens    `json:"tokens"`
}

func applyGeminiSnapshot(raw []byte, fallbackSession, project string, fallbackTS int64, acc *sessionAccumulator) {
	var snap struct {
		SessionID string          `json:"sessionId"`
		Messages  []geminiMessage `json:"messages"`
	}
	if json.Unmarshal(raw, &snap) != nil {
		return
	}
	sid := snap.SessionID
	if sid == "" {
		sid = fallbackSession
	}
	acc.meta(sid, project)
	for _, m := range snap.Messages {
		applyGeminiMessage(m, fallbackTS, acc)
	}
}

func applyGeminiJSONRecord(raw []byte, fallbackSession, project string, fallbackTS int64, acc *sessionAccumulator) {
	var rec struct {
		SessionID string           `json:"sessionId"`
		Message   *geminiMessage   `json:"message"`
		Type      string           `json:"type"`
		Role      string           `json:"role"`
		Timestamp string           `json:"timestamp"`
		Content   json.RawMessage  `json:"content"`
		ToolCalls []geminiToolCall `json:"toolCalls"`
		Tokens    *geminiTokens    `json:"tokens"`
	}
	if json.Unmarshal(raw, &rec) != nil {
		return
	}
	if rec.SessionID != "" {
		acc.s.SessionID = rec.SessionID
		acc.meta("", project)
	}
	if rec.Message != nil {
		applyGeminiMessage(*rec.Message, fallbackTS, acc)
		return
	}
	if rec.Role != "" || rec.Type != "" || len(rec.ToolCalls) > 0 || rec.Tokens != nil {
		applyGeminiMessage(geminiMessage{
			Type:      rec.Type,
			Role:      rec.Role,
			Timestamp: rec.Timestamp,
			Content:   rec.Content,
			ToolCalls: rec.ToolCalls,
			Tokens:    rec.Tokens,
		}, fallbackTS, acc)
	}
}

func applyGeminiMessage(m geminiMessage, fallbackTS int64, acc *sessionAccumulator) {
	ts := parseTS(m.Timestamp)
	if ts == 0 {
		ts = fallbackTS
	}
	if m.Tokens != nil {
		nonCached := m.Tokens.Input - m.Tokens.Cached
		if nonCached < 0 {
			nonCached = 0
		}
		acc.addDeltaTokens(nonCached, m.Tokens.Cached, m.Tokens.Output+m.Tokens.Thought)
	}
	kind := strings.ToLower(strings.TrimSpace(m.Type))
	if kind == "" {
		kind = strings.ToLower(strings.TrimSpace(m.Role))
	}
	text := flattenRawText(m.Content)
	switch kind {
	case "user":
		if strings.TrimSpace(text) != "" {
			acc.humanPrompt(text, ts, false)
		}
	case "gemini", "model", "assistant":
		if strings.TrimSpace(text) != "" {
			acc.assistantReply(ts)
		}
	}
	for _, tc := range m.ToolCalls {
		acc.toolCall(tc.ID, tc.Name, string(tc.Args), ts)
		status := strings.ToLower(strings.TrimSpace(tc.Status))
		if status == "" {
			continue
		}
		isErr := status == "error" || status == "failed" || status == "cancelled" || status == "canceled"
		body := flattenRawText(tc.ResultDisplay)
		if body == "" {
			body = flattenRawText(tc.Result)
		}
		if isErr || status == "success" || status == "completed" {
			if tc.ID == "" {
				acc.outcome(normalizeToolName(tc.Name), isErr, body, ts)
			} else {
				acc.toolResult(tc.ID, isErr, body, ts)
			}
		}
	}
}

func geminiProjectFromPath(path string) string {
	// Expected: ~/.gemini/tmp/<project>/chats/session-*.json
	chatsDir := filepath.Dir(path)
	projDir := filepath.Dir(chatsDir)
	if raw, err := os.ReadFile(filepath.Join(projDir, ".project_root")); err == nil {
		if root := strings.TrimSpace(string(raw)); root != "" {
			return root
		}
	}
	base := filepath.Base(projDir)
	if base == "" || base == "." || base == "tmp" {
		return ""
	}
	return base
}

func fileMtimeUnix(path string) int64 {
	if fi, err := os.Stat(path); err == nil {
		return fi.ModTime().Unix()
	}
	return 0
}
