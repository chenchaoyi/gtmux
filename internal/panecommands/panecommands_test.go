package panecommands

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
)

// TestDiscoverBuiltinsCustomCommandsAndSkills verifies PCS-001: agent-aware
// built-in controls (/clear vs /new, requires_confirm on /exit), project-over-user
// SKILL.md precedence with frontmatter metadata, and custom command discovery.
func TestDiscoverBuiltinsCustomCommandsAndSkills(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	cwd := filepath.Join(t.TempDir(), "repo")

	writeFile := func(path, content string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// Overlapping project and user skills with the same slug ("openspec-propose").
	writeFile(filepath.Join(cwd, ".agents", "skills", "openspec-propose", "SKILL.md"), `---
name: openspec-propose
description: >
  Project-specific OpenSpec proposal generator
argument-hint: "<change-id>"
disable-model-invocation: true
---
# Body
`)
	writeFile(filepath.Join(home, ".agents", "skills", "openspec-propose", "SKILL.md"), `---
name: openspec-propose
description: User global copy that should be shadowed
---
`)
	writeFile(filepath.Join(home, ".claude", "skills", "code-review", "SKILL.md"), `---
name: code-review
description: "Senior engineer code review"
---
`)
	writeFile(filepath.Join(cwd, ".claude", "commands", "ship-pr.md"), `---
description: Verify gates and open a pull request
argument-hint: "[branch]"
---
Ship it.
`)

	claudeCat := Discover("Claude Code", cwd)
	if claudeCat.Agent != "claude" || claudeCat.SkillPrefix != "/" {
		t.Fatalf("claude catalog header = (%q, %q), want (claude, /)", claudeCat.Agent, claudeCat.SkillPrefix)
	}

	var gotClear, gotExit, gotCustom *Command
	for i := range claudeCat.Commands {
		c := &claudeCat.Commands[i]
		switch {
		case c.Action == "clear":
			gotClear = c
		case c.Action == "exit":
			gotExit = c
		case c.Slash == "/ship-pr":
			gotCustom = c
		}
	}
	if gotClear == nil || gotClear.Slash != "/clear" {
		t.Fatalf("claude clear command = %+v, want /clear", gotClear)
	}
	if gotExit == nil || gotExit.Slash != "/exit" || !gotExit.RequiresConfirm {
		t.Fatalf("claude exit command = %+v, want /exit with requires_confirm=true", gotExit)
	}
	if gotCustom == nil || gotCustom.Source != "project" || gotCustom.InputHint != "[branch]" {
		t.Fatalf("project custom command = %+v, want project /ship-pr with hint [branch]", gotCustom)
	}

	if len(claudeCat.Skills) != 2 {
		t.Fatalf("expected 2 deduplicated skills, got %d: %+v", len(claudeCat.Skills), claudeCat.Skills)
	}
	if claudeCat.Skills[0].Slug != "openspec-propose" || claudeCat.Skills[0].Source != "project" {
		t.Errorf("project skill must come first and shadow user copy: %+v", claudeCat.Skills[0])
	}
	if claudeCat.Skills[0].ArgumentHint != "<change-id>" || !claudeCat.Skills[0].DisableModelInvocation {
		t.Errorf("skill frontmatter metadata lost: %+v", claudeCat.Skills[0])
	}
	if claudeCat.Skills[1].Slug != "code-review" || claudeCat.Skills[1].Source != "user" {
		t.Errorf("user skill = %+v, want code-review (user)", claudeCat.Skills[1])
	}

	codexCat := Discover("Codex", cwd)
	if codexCat.Agent != "codex" || codexCat.SkillPrefix != "$" {
		t.Fatalf("codex catalog header = (%q, %q), want (codex, $)", codexCat.Agent, codexCat.SkillPrefix)
	}
	for _, c := range codexCat.Commands {
		if c.Action == "clear" && c.Slash != "/new" {
			t.Errorf("codex clear command = %q, want /new", c.Slash)
		}
	}
}

// TestComposeSkillInvocationAndSlashClassification verifies PCS-002: multi-skill
// formatting per agent syntax and bare slash command vs chat prose classification.
func TestComposeSkillInvocationAndSlashClassification(t *testing.T) {
	// Codex uses $slug syntax.
	got, ks := ComposeSkillInvocation("codex", []string{"openspec-propose", "$code-review", "openspec-propose"}, "review PR #1")
	if want := "$openspec-propose $code-review review PR #1"; got != want || ks {
		t.Errorf("codex multi-skill = (%q, %v), want (%q, false)", got, ks, want)
	}

	// Claude uses /slug syntax; bare single skill uses keystroke command path.
	got, ks = ComposeSkillInvocation("claude", []string{"/openspec-propose"}, "")
	if want := "/openspec-propose"; got != want || !ks {
		t.Errorf("claude bare skill = (%q, %v), want (%q, true)", got, ks, want)
	}

	// Claude multi-skill with prompt stays prompt delivery.
	got, ks = ComposeSkillInvocation("claude", []string{"openspec-propose", "humanizer"}, "draft spec")
	if want := "/openspec-propose /humanizer draft spec"; got != want || ks {
		t.Errorf("claude multi-skill = (%q, %v), want (%q, false)", got, ks, want)
	}

	// Slash command routing classification across chat, terminal, and command modes.
	cases := []struct {
		name string
		text string
		mode string
		want bool
	}{
		{"bare /exit in chat routes as command", "/exit", "chat", true},
		{"bare /clear in empty mode routes as command", "/clear", "", true},
		{"bare /new in chat routes as command", "/new", "chat", true},
		{"/compact with focus in chat routes as command", "/compact focus on auth", "chat", true},
		{"/exit with trailing words in chat stays chat", "/exit is broken in TUI", "chat", false},
		{"prose mentioning /exit stays chat", "please check how /exit works", "chat", false},
		{"multiline starting with /exit stays chat", "/exit\nnext line", "chat", false},
		{"arbitrary /model in chat stays chat unless command/terminal", "/model", "chat", false},
		{"arbitrary /model in terminal routes as command", "/model", "terminal", true},
		{"arbitrary /status in command mode routes as command", "/status", "command", true},
		{"non-slash in terminal stays normal input", "ls -la", "terminal", false},
	}
	for _, tc := range cases {
		_, ok := ShouldRouteAsCommand(tc.text, tc.mode)
		if ok != tc.want {
			t.Errorf("%s: ShouldRouteAsCommand(%q, %q) = %v, want %v", tc.name, tc.text, tc.mode, ok, tc.want)
		}
	}
}

// TestDiscoverPreservesFullCJKAndMultilineDescriptions verifies SDF-001:
// long Chinese/English SKILL.md and custom command descriptions are preserved
// without 180-byte UTF-8 truncation, plain multi-line YAML continuations are
// joined, and pathological >2000-rune descriptions cap cleanly on a rune boundary.
func TestDiscoverPreservesFullCJKAndMultilineDescriptions(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	cwd := filepath.Join(t.TempDir(), "repo")

	writeFile := func(path, content string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// Over 300 runes (~800+ UTF-8 bytes) with trailing trigger keywords that used
	// to be chopped off at byte 180.
	longCJK := "审查 Markdown 测试用例的标题、前置条件、测试步骤和预期结果质量，按固定 Markdown 报告结构输出结果。" +
		"支持通过 git diff 自动定位变更的用例文件并批量评审，并逐条核查边界条件、数据准备、断言完整性与可重复执行性。" +
		"当用户提到用例评审、检查用例质量、评审本次变更的用例、评审PR中的用例、评审远程仓库/远程分支的用例，或提供本地用例 .md 文件要求审查时使用。"
	if len(longCJK) <= 300 {
		t.Fatalf("test fixture too short: %d bytes", len(longCJK))
	}

	writeFile(filepath.Join(cwd, ".agents", "skills", "testcase-review", "SKILL.md"), "---\nname: testcase-review\ndescription: "+longCJK+"\n---\n")
	writeFile(filepath.Join(cwd, ".agents", "skills", "multiline-plain", "SKILL.md"), "---\nname: multiline-plain\ndescription: First line of plain YAML description\n  continued on second indented line with trigger-tail.\n---\n")
	huge := strings.Repeat("测", maxDescriptionRunes+250)
	writeFile(filepath.Join(cwd, ".agents", "skills", "huge-desc", "SKILL.md"), "---\nname: huge-desc\ndescription: "+huge+"\n---\n")
	writeFile(filepath.Join(cwd, ".claude", "commands", "long-cmd.md"), "---\ndescription: "+longCJK+"\n---\n")

	cat := Discover("Claude Code", cwd)
	bySlug := map[string]Skill{}
	for _, s := range cat.Skills {
		bySlug[s.Slug] = s
	}

	if got := bySlug["testcase-review"].Description; got != longCJK {
		t.Errorf("long CJK skill description was truncated:\ngot:  %q\nwant: %q", got, longCJK)
	}
	if got := bySlug["multiline-plain"].Description; !strings.Contains(got, "trigger-tail.") {
		t.Errorf("plain multi-line YAML continuation lost: %q", got)
	}
	if got := bySlug["huge-desc"].Description; !strings.HasSuffix(got, "…") || utf8.RuneCountInString(got) != maxDescriptionRunes+1 {
		t.Errorf("huge description rune cap = %d (suffix=%v), want %d with ellipsis",
			utf8.RuneCountInString(got), strings.HasSuffix(got, "…"), maxDescriptionRunes+1)
	}

	var gotCmd *Command
	for i := range cat.Commands {
		if cat.Commands[i].Slash == "/long-cmd" {
			gotCmd = &cat.Commands[i]
			break
		}
	}
	if gotCmd == nil || gotCmd.Description != longCJK {
		t.Errorf("custom command long CJK description lost: %+v", gotCmd)
	}
}

func TestCHO001ExpandedBuiltinCommandsIncludeRenameAndAgentBuiltins(t *testing.T) {
	cases := []struct {
		agent string
		want  []string
	}{
		{"claude", []string{"/clear", "/compact", "/exit", "/model", "/rename", "/resume", "/rewind", "/diff", "/permissions", "/status", "/plan", "/cost", "/context"}},
		{"codex", []string{"/new", "/compact", "/exit", "/model", "/rename", "/resume", "/diff", "/review", "/status", "/plan", "/approvals"}},
		{"agy", []string{"/clear", "/compact", "/exit", "/model", "/rename", "/plan", "/goal", "/boost", "/grill-me", "/schedule", "/teamwork", "/learn", "/browser", "/status"}},
		{"opencode", []string{"/new", "/compact", "/exit", "/models", "/rename", "/sessions", "/status"}},
	}
	for _, tc := range cases {
		cmds := BuiltinCommands(tc.agent)
		bySlash := map[string]Command{}
		for _, c := range cmds {
			bySlash[c.Slash] = c
		}
		for _, slash := range tc.want {
			c, ok := bySlash[slash]
			if !ok {
				t.Errorf("agent %q missing built-in command %q", tc.agent, slash)
				continue
			}
			if slash == "/rename" && (c.InputHint == "" || c.InputHintZh == "") {
				t.Errorf("agent %q /rename missing localized input hint: %+v", tc.agent, c)
			}
		}
	}
}

func TestCSP001PromptBearingBuiltinsExposeInputHints(t *testing.T) {
	staged := map[string][]string{
		"claude": {"/compact", "/rename", "/plan"},
		"codex":  {"/compact", "/rename", "/plan", "/review"},
		"agy":    {"/compact", "/rename", "/plan", "/goal", "/boost", "/grill-me", "/schedule", "/teamwork", "/learn", "/browser"},
	}
	immediate := map[string][]string{
		"claude": {"/clear", "/exit", "/model", "/status"},
		"codex":  {"/new", "/exit", "/model", "/status"},
		"agy":    {"/clear", "/exit", "/model", "/status"},
	}
	for agent, slashes := range staged {
		bySlash := map[string]Command{}
		for _, c := range BuiltinCommands(agent) {
			bySlash[c.Slash] = c
		}
		for _, slash := range slashes {
			c, ok := bySlash[slash]
			if !ok {
				t.Fatalf("agent %q missing %q", agent, slash)
			}
			if c.InputHint == "" || c.InputHintZh == "" {
				t.Errorf("agent %q prompt-bearing command %q missing bilingual input hints: %+v", agent, slash, c)
			}
		}
		for _, slash := range immediate[agent] {
			c, ok := bySlash[slash]
			if !ok {
				t.Fatalf("agent %q missing %q", agent, slash)
			}
			if c.InputHint != "" || c.InputHintZh != "" {
				t.Errorf("agent %q immediate command %q should not have input hints: %+v", agent, slash, c)
			}
		}
	}
}

func TestCRL001InteractiveTUIScopedToPickers(t *testing.T) {
	pickers := map[string]bool{
		"/model":       true,
		"/models":      true,
		"/resume":      true,
		"/rewind":      true,
		"/permissions": true,
		"/approvals":   true,
		"/sessions":    true,
	}
	for _, agent := range []string{"claude", "codex", "agy", "opencode", "kimi"} {
		for _, c := range BuiltinCommands(agent) {
			if c.Kind == "control" {
				if c.InteractiveTUI {
					t.Errorf("agent %q control command %q must not set InteractiveTUI", agent, c.Slash)
				}
				continue
			}
			if c.Kind != "tui" {
				t.Errorf("agent %q non-control built-in %q kind = %q, want tui", agent, c.Slash, c.Kind)
			}
			wantInteractive := pickers[c.Slash]
			if c.InteractiveTUI != wantInteractive {
				t.Errorf("agent %q command %q InteractiveTUI = %v, want %v", agent, c.Slash, c.InteractiveTUI, wantInteractive)
			}
		}
	}
}
