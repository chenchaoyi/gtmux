package panecommands

import (
	"os"
	"path/filepath"
	"testing"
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
