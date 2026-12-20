// Package panecommands discovers per-pane agent commands (built-in controls,
// interactive TUI commands, and custom command files) and SKILL.md skills, and
// classifies or formats remote command/skill invocations so non-terminal
// surfaces never accidentally send slash commands as ordinary chat prompts.
package panecommands

import (
	"bytes"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/chenchaoyi/gtmux/internal/state"
)

const (
	maxSkillsDiscovered = 200
	maxCustomCommands   = 100
	maxSkillFileBytes   = 16 * 1024
	maxCommandFileBytes = 8 * 1024
	maxDescriptionRunes = 2000
)

// Catalog is the per-pane discovery payload returned by GET /api/pane/commands.
type Catalog struct {
	Agent       string    `json:"agent"`
	Cwd         string    `json:"cwd,omitempty"`
	SkillPrefix string    `json:"skill_prefix"`
	Commands    []Command `json:"commands"`
	Skills      []Skill   `json:"skills"`
}

// Command describes one built-in control, interactive TUI command, or custom
// slash command available for a pane.
type Command struct {
	ID              string `json:"id"`
	Kind            string `json:"kind"` // "control" | "tui" | "custom"
	Action          string `json:"action,omitempty"`
	Slash           string `json:"slash"`
	Title           string `json:"title"`
	TitleZh         string `json:"title_zh"`
	Description     string `json:"description"`
	DescriptionZh   string `json:"description_zh"`
	InputHint       string `json:"input_hint,omitempty"`
	InputHintZh     string `json:"input_hint_zh,omitempty"`
	RequiresConfirm bool   `json:"requires_confirm,omitempty"`
	InteractiveTUI  bool   `json:"interactive_tui,omitempty"`
	Source          string `json:"source"` // "builtin" | "project" | "user"
}

// Skill describes one SKILL.md capability bundle discovered in the pane's
// workspace or user home. Slugs stay language-agnostic across locales.
type Skill struct {
	Slug                   string `json:"slug"`
	Name                   string `json:"name"`
	Description            string `json:"description"`
	ArgumentHint           string `json:"argument_hint,omitempty"`
	Source                 string `json:"source"` // "project" | "user"
	DisableModelInvocation bool   `json:"disable_model_invocation,omitempty"`
}

// CommandRequest is the JSON payload accepted by POST /api/command.
type CommandRequest struct {
	ID        string   `json:"id"`
	Kind      string   `json:"kind"` // "control" | "tui" | "custom" | "command" | "skill"
	Action    string   `json:"action,omitempty"`
	Slash     string   `json:"slash,omitempty"`
	Arguments string   `json:"arguments,omitempty"`
	Skills    []string `json:"skills,omitempty"`
	Prompt    string   `json:"prompt,omitempty"`
	SendID    string   `json:"send_id,omitempty"`
}

// NormalizeAgent maps display names, binaries, or aliases onto a canonical
// lowercase agent key.
func NormalizeAgent(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	switch {
	case s == "" || s == "unknown":
		return ""
	case strings.Contains(s, "claude"):
		return "claude"
	case strings.Contains(s, "codex"):
		return "codex"
	case s == "agy" || strings.Contains(s, "antigravity"):
		return "agy"
	case s == "dsh" || s == "dst" || strings.Contains(s, "deepseek"):
		return "dsh"
	case strings.Contains(s, "kimi"):
		return "kimi"
	case strings.Contains(s, "opencode"):
		return "opencode"
	case strings.Contains(s, "cursor"):
		return "cursor"
	case strings.Contains(s, "gemini"):
		return "gemini"
	default:
		return s
	}
}

// SkillPrefix returns the target agent's native skill mention prefix.
func SkillPrefix(agent string) string {
	if NormalizeAgent(agent) == "codex" {
		return "$"
	}
	return "/"
}

// ControlSlash maps a semantic control action ("clear", "compact", "exit") onto
// the target agent's concrete slash command.
func ControlSlash(agent, action string) string {
	a := NormalizeAgent(agent)
	switch strings.ToLower(strings.TrimSpace(action)) {
	case "clear", "new":
		switch a {
		case "codex", "dsh", "opencode":
			return "/new"
		default:
			return "/clear"
		}
	case "compact":
		return "/compact"
	case "exit":
		return "/exit"
	default:
		return ""
	}
}

// Discover scans built-in commands, custom command files, and SKILL.md skills
// for a pane's agent and working directory using state.Home() as the user root.
func Discover(agent, cwd string) Catalog {
	return DiscoverWithHome(agent, cwd, state.Home())
}

// DiscoverWithHome is the pure filesystem discovery core with an injectable
// user home directory.
func DiscoverWithHome(agent, cwd, home string) Catalog {
	norm := NormalizeAgent(agent)
	cleanCwd := cleanAbsDir(cwd)
	cleanHome := cleanAbsDir(home)

	commands := BuiltinCommands(norm)
	custom := discoverCustomCommands(norm, cleanCwd, cleanHome)
	seenSlash := map[string]bool{}
	for _, c := range commands {
		seenSlash[strings.ToLower(c.Slash)] = true
	}
	for _, c := range custom {
		if seenSlash[strings.ToLower(c.Slash)] {
			continue
		}
		seenSlash[strings.ToLower(c.Slash)] = true
		commands = append(commands, c)
	}

	skills := discoverSkills(cleanCwd, cleanHome)
	return Catalog{
		Agent:       norm,
		Cwd:         cleanCwd,
		SkillPrefix: SkillPrefix(norm),
		Commands:    commands,
		Skills:      skills,
	}
}

// BuiltinCommands returns the agent-aware built-in control and TUI commands.
func BuiltinCommands(agent string) []Command {
	a := NormalizeAgent(agent)
	clearSlash := ControlSlash(a, "clear")
	cmds := []Command{
		{
			ID:            "control.clear",
			Kind:          "control",
			Action:        "clear",
			Slash:         clearSlash,
			Title:         "New / Clear conversation",
			TitleZh:       "清空 / 新建对话",
			Description:   "Start a fresh conversation in this session (" + clearSlash + ")",
			DescriptionZh: "在当前会话开启一轮全新对话（" + clearSlash + "）",
			Source:        "builtin",
		},
		{
			ID:            "control.compact",
			Kind:          "control",
			Action:        "compact",
			Slash:         "/compact",
			Title:         "Compact context",
			TitleZh:       "压缩上下文",
			Description:   "Summarize conversation history to free context window",
			DescriptionZh: "总结当前对话历史以释放上下文窗口",
			InputHint:     "Optional focus instructions…",
			InputHintZh:   "可选：指定压缩保留重点…",
			Source:        "builtin",
		},
		{
			ID:              "control.exit",
			Kind:            "control",
			Action:          "exit",
			Slash:           "/exit",
			Title:           "Exit agent",
			TitleZh:         "退出 Agent",
			Description:     "Close the running agent CLI and return the pane to shell",
			DescriptionZh:   "退出当前运行的 Agent CLI 并回到终端 shell",
			RequiresConfirm: true,
			Source:          "builtin",
		},
	}

	addTUI := func(slash, title, titleZh, desc, descZh string, hints ...string) {
		var hintEn, hintZh string
		if len(hints) >= 2 {
			hintEn, hintZh = hints[0], hints[1]
		}
		cmds = append(cmds, Command{
			ID:             "tui." + strings.TrimPrefix(slash, "/"),
			Kind:           "tui",
			Slash:          slash,
			Title:          title,
			TitleZh:        titleZh,
			Description:    desc,
			DescriptionZh:  descZh,
			InputHint:      hintEn,
			InputHintZh:    hintZh,
			InteractiveTUI: IsInteractiveTUISlash(slash),
			Source:         "builtin",
		})
	}

	switch a {
	case "claude":
		addTUI("/model", "Switch model", "切换模型", "Open Claude's model selector in the terminal", "在终端中打开 Claude 模型选择器")
		addTUI("/rename", "Rename session", "重命名会话", "Rename the current Claude Code session", "重命名当前 Claude Code 会话", "New session name…", "输入新会话名称…")
		addTUI("/resume", "Resume session", "恢复会话", "Pick a previous Claude Code session to resume", "选择并恢复历史 Claude Code 会话")
		addTUI("/rewind", "Rewind turn", "回退对话", "Rewind conversation and/or code to an earlier checkpoint", "回退对话或代码到之前的检查点")
		addTUI("/diff", "View diff", "查看变更", "Inspect pending workspace git changes", "查看当前工作区 git 变更")
		addTUI("/permissions", "Permissions", "权限设置", "Inspect or adjust tool approval rules", "查看或调整工具授权规则")
		addTUI("/status", "Session status", "会话状态", "Show current session and account status", "查看当前会话与账号状态")
		addTUI("/plan", "Plan mode", "规划模式", "Toggle read-only planning mode before editing", "切换到只读规划模式", "Optional task to plan…", "可选：输入要规划的任务…")
		addTUI("/cost", "Session cost", "会话消耗", "Show token usage and cost for this session", "查看当前会话的 token 与费用统计")
		addTUI("/context", "Context usage", "上下文占用", "Inspect current context window breakdown", "查看当前上下文窗口占用明细")
	case "codex":
		addTUI("/model", "Switch model", "切换模型", "Open Codex's model and reasoning picker", "在终端中打开 Codex 模型与推理强度选择器")
		addTUI("/rename", "Rename thread", "重命名会话", "Rename the current Codex thread", "重命名当前 Codex 会话", "New thread name…", "输入新会话名称…")
		addTUI("/resume", "Resume thread", "恢复会话", "Pick a previous Codex thread to resume", "选择并恢复历史 Codex 会话")
		addTUI("/diff", "View diff", "查看变更", "Inspect current workspace git diff", "查看当前工作区 git 变更")
		addTUI("/review", "Review changes", "代码评审", "Run Codex's built-in code review", "执行 Codex 内置代码评审", "Optional review focus…", "可选：输入评审重点…")
		addTUI("/status", "Session status", "会话状态", "Show current Codex thread and limits status", "查看当前 Codex 线程与额度状态")
		addTUI("/plan", "Plan mode", "规划模式", "Enter planning mode for structured steps", "进入规划模式拆解步骤", "Optional task to plan…", "可选：输入要规划的任务…")
		addTUI("/approvals", "Approvals", "审批策略", "Adjust Codex command approval policy", "调整 Codex 命令审批策略")
	case "agy":
		addTUI("/model", "Switch model", "切换模型", "Switch the active Antigravity model", "切换当前 Antigravity 模型")
		addTUI("/rename", "Rename conversation", "重命名对话", "Rename the current Antigravity conversation", "重命名当前 Antigravity 对话", "New conversation name…", "输入新对话名称…")
		addTUI("/plan", "Plan mode", "规划模式", "Plan changes step-by-step before coding", "编码前分步规划方案", "Optional task to plan…", "可选：输入要规划的任务…")
		addTUI("/goal", "Goal mode", "长任务模式", "Run a thorough goal-driven session", "开启目标驱动的长任务模式", "Goal or task to run…", "输入目标或长任务说明…")
		addTUI("/boost", "Boost mode", "深度模式", "Deep thinking, strategic planning, and rigorous verification", "开启深度思考、规划与严格校验模式", "Task for deep thinking & verification…", "输入需要深度规划与验证的任务…")
		addTUI("/grill-me", "Grill me", "交互式对齐", "Align on a plan through an interactive design interview", "通过交互式追问对齐方案与设计决策", "Plan or design topic to align on…", "输入需要对齐的方案或问题…")
		addTUI("/schedule", "Schedule task", "定时任务", "Set a recurring schedule or one-time timer", "配置定时循环任务或一次性提醒", "Schedule or reminder instruction…", "输入定时或提醒任务说明…")
		addTUI("/teamwork", "Teamwork", "多 Agent 协作", "Coordinate multiple autonomous agents on a large task", "启动多 Agent 协作处理复杂任务", "Project or task for multi-agent team…", "输入多 Agent 协作任务说明…")
		addTUI("/learn", "Learn rule", "沉淀规则", "Persist a correction or setup workflow for future tasks", "将纠错或复杂配置沉淀为长期行为", "Lesson or workflow to remember…", "输入要沉淀的经验或规范…")
		addTUI("/browser", "Browser mode", "浏览器操作", "Browse, search, or interact with web applications", "使用浏览器访问、搜索或操作网页", "Web task or URL to inspect…", "输入浏览器任务或目标网址…")
		addTUI("/status", "Session status", "会话状态", "Show current Antigravity session status", "查看当前会话状态")
	case "opencode":
		addTUI("/models", "Switch model", "切换模型", "Open OpenCode model selector", "打开 OpenCode 模型选择器")
		addTUI("/rename", "Rename session", "重命名会话", "Rename the current OpenCode session", "重命名当前 OpenCode 会话", "New session name…", "输入新会话名称…")
		addTUI("/sessions", "Switch session", "切换会话", "List or switch OpenCode sessions", "查看或切换 OpenCode 会话")
		addTUI("/status", "Session status", "会话状态", "Show current OpenCode session status", "查看当前 OpenCode 会话状态")
	default:
		addTUI("/model", "Switch model", "切换模型", "Open the agent's model selector", "打开模型选择器")
		addTUI("/rename", "Rename session", "重命名会话", "Rename the current agent session", "重命名当前会话", "New session name…", "输入新会话名称…")
		addTUI("/status", "Session status", "会话状态", "Show current agent session status", "查看当前会话状态")
	}

	return cmds
}

// IsInteractiveTUISlash reports whether a built-in slash command opens an
// interactive terminal picker that requires live terminal view / keystroke
// navigation, as opposed to executing one-shot or accepting inline arguments.
func IsInteractiveTUISlash(slash string) bool {
	switch strings.ToLower(strings.TrimSpace(slash)) {
	case "/model", "/models", "/resume", "/rewind", "/permissions", "/approvals", "/sessions":
		return true
	default:
		return false
	}
}

// ComposeSkillInvocation builds the native agent invocation string for selected
// skill slugs and optional user prompt. When a single slash-prefixed skill is
// invoked with no extra prompt text, useKeystroke is true so the caller executes
// it via TUI keystrokes instead of a prompt wrapper.
func ComposeSkillInvocation(agent string, skills []string, prompt string) (text string, useKeystroke bool) {
	prefix := SkillPrefix(agent)
	seen := map[string]bool{}
	tokens := make([]string, 0, len(skills))
	for _, raw := range skills {
		slug := sanitizeSlug(raw)
		if slug == "" || seen[slug] {
			continue
		}
		seen[slug] = true
		tokens = append(tokens, prefix+slug)
	}
	trimmedPrompt := strings.TrimSpace(prompt)
	if len(tokens) == 0 {
		return trimmedPrompt, false
	}
	head := strings.Join(tokens, " ")
	if trimmedPrompt == "" {
		return head, len(tokens) == 1 && prefix == "/"
	}
	return head + " " + trimmedPrompt, false
}

// ShouldRouteAsCommand reports whether a raw text submission should bypass
// ordinary chat prompt delivery and execute as a TUI slash command.
//
// In "command" or "terminal" mode, any valid single-line `/command [args...]`
// routes as a command. In default "chat" mode, only bare single-line control
// commands (`/exit`, `/clear`, `/new`, `/compact`, or `/compact <focus>`)
// route as commands so prose mentioning `/exit` never triggers an action.
func ShouldRouteAsCommand(text, mode string) (string, bool) {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" || strings.ContainsAny(trimmed, "\r\n") {
		return "", false
	}
	if !strings.HasPrefix(trimmed, "/") {
		return "", false
	}
	fields := strings.Fields(trimmed)
	if len(fields) == 0 {
		return "", false
	}
	cmd := fields[0]
	if !isValidSlashToken(cmd) {
		return "", false
	}
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "command", "terminal":
		return trimmed, true
	}
	// Chat mode: intercept only bare control slash commands.
	lowerCmd := strings.ToLower(cmd)
	switch lowerCmd {
	case "/exit", "/clear", "/new":
		if len(fields) == 1 {
			return trimmed, true
		}
	case "/compact":
		return trimmed, true
	}
	return "", false
}

// ShouldRouteAsAgentCommand classifies a raw text submission against both
// generic slash routing (ShouldRouteAsCommand) and the target pane's discovered
// agent command catalog (built-in + workspace/user custom commands, excluding
// skills and confirmation-gated commands like /exit with trailing prose).
func ShouldRouteAsAgentCommand(agent, cwd, text, mode string) (CommandRequest, bool) {
	if hasForbiddenCommandControl(text) {
		return CommandRequest{}, false
	}
	if slashLine, ok := ShouldRouteAsCommand(text, mode); ok {
		fields := strings.Fields(slashLine)
		if len(fields) == 0 {
			return CommandRequest{}, false
		}
		var args string
		if len(fields) > 1 {
			args = strings.Join(fields[1:], " ")
		}
		return CommandRequest{Kind: "command", Slash: fields[0], Arguments: args}, true
	}
	normMode := strings.ToLower(strings.TrimSpace(mode))
	if normMode != "" && normMode != "chat" {
		return CommandRequest{}, false
	}
	trimmed := strings.TrimSpace(text)
	if trimmed == "" || strings.ContainsAny(trimmed, "\r\n") || !strings.HasPrefix(trimmed, "/") {
		return CommandRequest{}, false
	}
	fields := strings.Fields(trimmed)
	if len(fields) == 0 || !isValidSlashToken(fields[0]) {
		return CommandRequest{}, false
	}
	slash := fields[0]
	var args string
	if len(fields) > 1 {
		args = strings.Join(fields[1:], " ")
	}
	for _, c := range Discover(agent, cwd).Commands {
		if !strings.EqualFold(c.Slash, slash) {
			continue
		}
		if c.RequiresConfirm {
			return CommandRequest{}, false
		}
		kind := c.Kind
		if kind == "" {
			kind = "command"
		}
		return CommandRequest{
			Kind:      kind,
			Action:    c.Action,
			Slash:     c.Slash,
			Arguments: args,
		}, true
	}
	return CommandRequest{}, false
}

func hasForbiddenCommandControl(s string) bool {
	for _, r := range s {
		if unicode.IsControl(r) && r != '\r' && r != '\n' && r != '\t' {
			return true
		}
	}
	return false
}

// ResolveCommandLine resolves a structured CommandRequest (control/tui/custom/command)
// into a validated single-line slash command ready for TUI keystroke execution.
func ResolveCommandLine(agent string, req CommandRequest) (string, bool) {
	if hasForbiddenCommandControl(req.Slash) || hasForbiddenCommandControl(req.Arguments) {
		return "", false
	}
	slash := strings.TrimSpace(req.Slash)
	if slash == "" && req.Action != "" {
		slash = ControlSlash(agent, req.Action)
	}
	if slash == "" {
		return "", false
	}
	if !strings.HasPrefix(slash, "/") {
		slash = "/" + slash
	}
	if strings.ContainsAny(slash, "\r\n") {
		return "", false
	}
	fields := strings.Fields(slash)
	if len(fields) == 0 || !isValidSlashToken(fields[0]) {
		return "", false
	}
	slash = fields[0]
	args := req.Arguments
	if len(fields) > 1 {
		inlineArgs := strings.Join(fields[1:], " ")
		if strings.TrimSpace(args) != "" {
			args = inlineArgs + " " + args
		} else {
			args = inlineArgs
		}
	}
	args = strings.Join(strings.Fields(args), " ")
	if args != "" {
		return slash + " " + args, true
	}
	return slash, true
}

func isValidSlashToken(s string) bool {
	if len(s) < 2 || s[0] != '/' {
		return false
	}
	for i := 1; i < len(s); i++ {
		c := s[i]
		ok := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') ||
			(c >= '0' && c <= '9') || c == '-' || c == '_' || c == '.' || c == ':'
		if !ok {
			return false
		}
		if i == 1 && (c == '-' || c == '.' || c == ':') {
			return false
		}
	}
	return true
}

func sanitizeSlug(raw string) string {
	s := strings.TrimSpace(raw)
	s = strings.TrimLeft(s, "/$")
	if s == "" || strings.ContainsAny(s, " \t\r\n") {
		return ""
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		ok := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') ||
			(c >= '0' && c <= '9') || c == '-' || c == '_' || c == '.' || c == ':'
		if !ok {
			return ""
		}
	}
	return s
}

func cleanAbsDir(dir string) string {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return ""
	}
	return filepath.Clean(dir)
}

type searchRoot struct {
	dir    string
	source string
	prefix string
}

func discoverSkills(cwd, home string) []Skill {
	var roots []searchRoot
	if cwd != "" {
		roots = append(roots,
			searchRoot{dir: filepath.Join(cwd, ".agents", "skills"), source: "project"},
			searchRoot{dir: filepath.Join(cwd, ".claude", "skills"), source: "project"},
			searchRoot{dir: filepath.Join(cwd, ".cursor", "skills"), source: "project"},
			searchRoot{dir: filepath.Join(cwd, ".codex", "skills"), source: "project"},
		)
	}
	if home != "" {
		roots = append(roots,
			searchRoot{dir: filepath.Join(home, ".agents", "skills"), source: "user"},
			searchRoot{dir: filepath.Join(home, ".claude", "skills"), source: "user"},
			searchRoot{dir: filepath.Join(home, ".codex", "skills"), source: "user"},
			searchRoot{dir: filepath.Join(home, ".cursor", "skills"), source: "user"},
			searchRoot{dir: filepath.Join(home, ".gemini", "config", "skills"), source: "user"},
			searchRoot{dir: filepath.Join(home, ".gemini", "antigravity-cli", "builtin", "skills"), source: "user"},
		)
	}

	seen := map[string]bool{}
	out := make([]Skill, 0)
	for _, root := range roots {
		if len(out) >= maxSkillsDiscovered {
			break
		}
		entries, err := os.ReadDir(root.dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if len(out) >= maxSkillsDiscovered {
				break
			}
			name := e.Name()
			if strings.HasPrefix(name, ".") {
				continue
			}
			skillFile := filepath.Join(root.dir, name, "SKILL.md")
			info, err := os.Stat(skillFile)
			if err != nil || info.IsDir() {
				continue
			}
			body, err := readBounded(skillFile, maxSkillFileBytes)
			if err != nil {
				continue
			}
			fm := parseFrontmatter(body)
			slug := sanitizeSlug(fm["name"])
			if slug == "" {
				slug = sanitizeSlug(name)
			}
			if slug == "" {
				continue
			}
			key := strings.ToLower(slug)
			if seen[key] {
				continue
			}
			seen[key] = true
			desc := normalizeDescription(fm["description"], maxDescriptionRunes)
			argHint := strings.TrimSpace(fm["argument-hint"])
			if argHint == "" {
				argHint = strings.TrimSpace(fm["argument_hint"])
			}
			disableAuto := strings.EqualFold(strings.TrimSpace(fm["disable-model-invocation"]), "true") ||
				strings.EqualFold(strings.TrimSpace(fm["disable_model_invocation"]), "true")
			displayName := strings.TrimSpace(fm["name"])
			if displayName == "" {
				displayName = slug
			}
			out = append(out, Skill{
				Slug:                   slug,
				Name:                   displayName,
				Description:            desc,
				ArgumentHint:           argHint,
				Source:                 root.source,
				DisableModelInvocation: disableAuto,
			})
		}
	}

	sort.Slice(out, func(i, j int) bool {
		if out[i].Source != out[j].Source {
			return out[i].Source == "project"
		}
		return strings.ToLower(out[i].Slug) < strings.ToLower(out[j].Slug)
	})
	return out
}

func discoverCustomCommands(agent, cwd, home string) []Command {
	codexPrefix := "/"
	if agent == "codex" {
		codexPrefix = "/prompts:"
	}
	var roots []searchRoot
	if cwd != "" {
		roots = append(roots,
			searchRoot{dir: filepath.Join(cwd, ".claude", "commands"), source: "project", prefix: "/"},
			searchRoot{dir: filepath.Join(cwd, ".cursor", "commands"), source: "project", prefix: "/"},
			searchRoot{dir: filepath.Join(cwd, ".codex", "prompts"), source: "project", prefix: codexPrefix},
		)
	}
	if home != "" {
		roots = append(roots,
			searchRoot{dir: filepath.Join(home, ".claude", "commands"), source: "user", prefix: "/"},
			searchRoot{dir: filepath.Join(home, ".codex", "prompts"), source: "user", prefix: codexPrefix},
		)
	}

	seen := map[string]bool{}
	out := make([]Command, 0)
	for _, root := range roots {
		if len(out) >= maxCustomCommands {
			break
		}
		entries, err := os.ReadDir(root.dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if len(out) >= maxCustomCommands {
				break
			}
			if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".md") || strings.HasPrefix(e.Name(), ".") {
				continue
			}
			stem := strings.TrimSuffix(e.Name(), filepath.Ext(e.Name()))
			slug := sanitizeSlug(stem)
			if slug == "" {
				continue
			}
			slash := root.prefix + slug
			key := strings.ToLower(slash)
			if seen[key] {
				continue
			}
			seen[key] = true

			body, err := readBounded(filepath.Join(root.dir, e.Name()), maxCommandFileBytes)
			if err != nil {
				continue
			}
			fm := parseFrontmatter(body)
			desc := normalizeDescription(fm["description"], maxDescriptionRunes)
			if desc == "" {
				desc = firstBodyLine(body, maxDescriptionRunes)
			}
			argHint := strings.TrimSpace(fm["argument-hint"])
			if argHint == "" {
				argHint = strings.TrimSpace(fm["argument_hint"])
			}
			out = append(out, Command{
				ID:            "custom." + root.source + "." + slug,
				Kind:          "custom",
				Slash:         slash,
				Title:         slash,
				TitleZh:       slash,
				Description:   desc,
				DescriptionZh: desc,
				InputHint:     argHint,
				InputHintZh:   argHint,
				Source:        root.source,
			})
		}
	}

	sort.Slice(out, func(i, j int) bool {
		if out[i].Source != out[j].Source {
			return out[i].Source == "project"
		}
		return strings.ToLower(out[i].Slash) < strings.ToLower(out[j].Slash)
	})
	return out
}

func readBounded(path string, limit int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	buf := make([]byte, limit)
	n, err := f.Read(buf)
	if err != nil && n == 0 {
		return nil, err
	}
	return buf[:n], nil
}

// parseFrontmatter parses simple YAML frontmatter delimited by leading `---`.
// Supports single-line scalar fields and basic folded/literal multi-line blocks.
func parseFrontmatter(raw []byte) map[string]string {
	out := map[string]string{}
	text := strings.ReplaceAll(string(bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf"))), "\r\n", "\n")
	if !strings.HasPrefix(text, "---\n") {
		return out
	}
	rest := text[len("---\n"):]
	end := strings.Index(rest, "\n---")
	if end < 0 {
		return out
	}
	lines := strings.Split(rest[:end], "\n")
	var blockKey string
	var blockLines []string
	var plainKey string
	flushBlock := func() {
		if blockKey != "" {
			out[blockKey] = strings.TrimSpace(strings.Join(blockLines, " "))
			blockKey = ""
			blockLines = nil
		}
	}
	for _, line := range lines {
		if blockKey != "" {
			if strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") {
				if trimmed := strings.TrimSpace(line); trimmed != "" {
					blockLines = append(blockLines, trimmed)
				}
				continue
			}
			flushBlock()
		}
		if plainKey != "" && (strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t")) {
			trimmed := strings.TrimSpace(line)
			if trimmed != "" && !strings.HasPrefix(trimmed, "#") && !strings.HasPrefix(trimmed, "- ") {
				out[plainKey] = strings.TrimSpace(out[plainKey] + " " + trimmed)
			}
			continue
		}
		plainKey = ""
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		k, v, ok := strings.Cut(trimmed, ":")
		if !ok {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(k))
		val := strings.TrimSpace(v)
		if val == "|" || val == ">" || val == "|-" || val == ">-" {
			blockKey = key
			blockLines = nil
			continue
		}
		out[key] = unquoteYAML(val)
		if val != "" && !strings.HasPrefix(val, "\"") && !strings.HasPrefix(val, "'") {
			plainKey = key
		}
	}
	flushBlock()
	return out
}

func unquoteYAML(s string) string {
	if len(s) >= 2 {
		if (s[0] == '"' && s[len(s)-1] == '"') || (s[0] == '\'' && s[len(s)-1] == '\'') {
			return s[1 : len(s)-1]
		}
	}
	return s
}

func firstBodyLine(raw []byte, maxRunes int) string {
	text := strings.ReplaceAll(string(raw), "\r\n", "\n")
	if strings.HasPrefix(text, "---\n") {
		if end := strings.Index(text[4:], "\n---"); end >= 0 {
			text = text[4+end+4:]
		}
	}
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(line), "#"))
		if line != "" {
			return normalizeDescription(line, maxRunes)
		}
	}
	return ""
}

// normalizeDescription collapses whitespace while preserving the full readable
// description up to maxRunes Unicode runes instead of truncating by UTF-8 bytes.
func normalizeDescription(s string, maxRunes int) string {
	s = strings.Join(strings.Fields(s), " ")
	if maxRunes <= 0 || utf8.RuneCountInString(s) <= maxRunes {
		return s
	}
	runes := []rune(s)
	return strings.TrimSpace(string(runes[:maxRunes])) + "…"
}
