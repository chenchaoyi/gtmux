package radar

import (
	"strings"
	"testing"
)

// SSW-001: Verify that screen-derived waiting markers ("startup", "draft", and
// screen-only "permission" on agy/kiro) clear immediately once the pane returns to
// a clean idle composer, while preserving active gates, live menus, real drafts,
// unreadable captures, and hook-driven Claude/Codex waits.
func TestSSW001_ScreenDerivedWaitCleared(t *testing.T) {
	rule := "\x1b[38;2;65;72;104m" + strings.Repeat("─", 80) + "\x1b[39m"
	prompt := "\x1b[38;2;122;162;247m>\x1b[39m "
	muted := "\x1b[38;2;126;134;173m"
	resetFG := "\x1b[39m"
	footer := muted + "? for shortcuts" + resetFG + "   \x1b[38;2;255;158;100mauto" + muted + " · Gemini 4 Neon · high" + resetFG

	// Exact idle Antigravity CLI 1.5.30 post-trust splash screen (including prior
	// shell banner in scrollback) that previously stayed stuck as red `waiting`.
	agyIdleSplash := strings.Join([]string{
		"The default interactive shell is now zsh.",
		"For more details, please visit https://support.apple.com/kb/HT208050.",
		"user@host /private/tmp/work $ agy --model gemini-4-neon --effort high",
		"",
		"  Antigravity CLI 1.5.30",
		"  Gemini 4 Neon (High)",
		"  /private/tmp/work",
		"",
		rule,
		prompt + muted + "Auto mode: edits & safe commands auto-approved" + resetFG,
		rule,
		footer,
	}, "\n")

	agyTrustGate := strings.Join([]string{
		"Do you trust the contents of this project?",
		"  › 1. Yes, trust this project",
		"    2. No, exit",
	}, "\n")

	agyRealDraft := strings.Join([]string{
		"Antigravity CLI 1.5.30",
		rule,
		prompt + "finish the benchmark report",
		rule,
		footer,
	}, "\n")

	claudeTrustGate := strings.Join([]string{
		"Do you trust the files in this folder?",
		"  ❯ 1. Yes, proceed",
		"    2. No, exit",
	}, "\n")

	claudeIdle := strings.Join([]string{
		"Claude Code",
		rule,
		"❯ ",
		rule,
	}, "\n")

	liveApproval := strings.Join([]string{
		"Allow bash command?",
		"  › 1. Yes",
		"    2. No",
	}, "\n")

	cases := []struct {
		name       string
		agent      string
		markerKind string
		colorCap   string
		want       bool
	}{
		{
			name:       "agy accepted trust gate now showing idle splash clears startup marker",
			agent:      "Antigravity",
			markerKind: "startup",
			colorCap:   agyIdleSplash,
			want:       true,
		},
		{
			name:       "agy active trust gate keeps startup marker",
			agent:      "Antigravity",
			markerKind: "startup",
			colorCap:   agyTrustGate,
			want:       false,
		},
		{
			name:       "claude active trust gate keeps startup marker",
			agent:      "Claude Code",
			markerKind: "startup",
			colorCap:   claudeTrustGate,
			want:       false,
		},
		{
			name:       "claude accepted trust gate clears startup marker",
			agent:      "Claude Code",
			markerKind: "startup",
			colorCap:   claudeIdle,
			want:       true,
		},
		{
			name:       "unreadable empty capture fails safe for startup marker",
			agent:      "Antigravity",
			markerKind: "startup",
			colorCap:   "   \n\n",
			want:       false,
		},
		{
			name:       "empty agy muted-placeholder box clears draft marker",
			agent:      "Antigravity",
			markerKind: "draft",
			colorCap:   agyIdleSplash,
			want:       true,
		},
		{
			name:       "real typed user draft keeps draft marker",
			agent:      "Antigravity",
			markerKind: "draft",
			colorCap:   agyRealDraft,
			want:       false,
		},
		{
			name:       "unreadable empty capture fails safe for draft marker",
			agent:      "Antigravity",
			markerKind: "draft",
			colorCap:   "",
			want:       false,
		},
		{
			name:       "agy permission marker clears once menu leaves screen",
			agent:      "Antigravity",
			markerKind: "permission",
			colorCap:   agyIdleSplash,
			want:       true,
		},
		{
			name:       "kiro permission marker clears once menu leaves screen",
			agent:      "Kiro",
			markerKind: "permission",
			colorCap:   claudeIdle,
			want:       true,
		},
		{
			name:       "agy permission marker stays while live approval menu is visible",
			agent:      "Antigravity",
			markerKind: "permission",
			colorCap:   liveApproval,
			want:       false,
		},
		{
			name:       "hook-driven claude permission marker is never cleared by screen heuristic",
			agent:      "Claude Code",
			markerKind: "permission",
			colorCap:   claudeIdle,
			want:       false,
		},
		{
			name:       "hook-driven codex permission marker is left to codexReadyContradictsWait",
			agent:      "Codex",
			markerKind: "permission",
			colorCap:   claudeIdle,
			want:       false,
		},
		{
			name:       "question marker is never cleared by screen-derived rule",
			agent:      "Antigravity",
			markerKind: "question",
			colorCap:   agyIdleSplash,
			want:       false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := screenDerivedWaitCleared(tc.agent, tc.markerKind, tc.colorCap, ""); got != tc.want {
				t.Fatalf("screenDerivedWaitCleared(%q, %q) = %v, want %v", tc.agent, tc.markerKind, got, tc.want)
			}
		})
	}
}
