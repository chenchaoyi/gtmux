package dispatch

import (
	"strings"
	"testing"
)

// PSP-003: Antigravity CLI (`agy`) renders its empty-composer placeholder hint in
// muted truecolor (matching its `? for shortcuts` footer) rather than SGR-2 faint.
// DraftOfColored and Reach must recognize that idle placeholder as an empty box so
// HQ startup briefing, wake delivery, and `gtmux send` succeed, while real user
// drafts (unstyled or active-colored text) remain strictly protected.
func TestPSP003_DraftOfColoredRecognizesAgyMutedPlaceholderAndProtectsRealDrafts(t *testing.T) {
	rule := "\x1b[38;2;65;72;104m" + strings.Repeat("─", 80) + "\x1b[39m"
	prompt := "\x1b[38;2;122;162;247m>\x1b[39m "
	muted := "\x1b[38;2;126;134;173m"
	resetFG := "\x1b[39m"
	footer := muted + "? for shortcuts" + resetFG + "   \x1b[38;2;255;158;100mauto" + muted + " · Gemini 4 Neon · high" + resetFG

	idleModes := []string{
		"Auto mode: edits & safe commands auto-approved (shift+tab to cycle)",
		"Accept-edits mode: file edits auto-approved (shift+tab to cycle)",
		"Plan mode: research & plan only (shift+tab to cycle)",
		"Best-of-N mode: parallel arms, /model to pick models (shift+tab to cycle)",
		"Ask anything...",
	}
	for _, hint := range idleModes {
		frame := strings.Join([]string{
			"Antigravity CLI 1.5.20",
			rule,
			prompt + muted + hint + resetFG,
			rule,
			footer,
		}, "\n")
		draft, structured := DraftOfColored(frame)
		if !structured || draft != "" {
			t.Fatalf("idle agy placeholder %q: DraftOfColored = (%q, %v), want (\"\", true)", hint, draft, structured)
		}
		reason, ok := Reach(IO{
			CaptureColor: func() string { return frame },
			InMode:       func() bool { return false },
			Sleep:        func() {},
		})
		if !ok || reason != "" {
			t.Fatalf("idle agy placeholder %q: Reach = (%q, %v), want (\"\", true)", hint, reason, ok)
		}
	}

	// Cropped capture without the `? for shortcuts` footer still recognizes explicit
	// muted mode placeholders.
	cropped := strings.Join([]string{
		rule,
		prompt + "\x1b[38;5;244mAuto mode: edits & safe commands auto-approved (shift+tab to cycle)\x1b[39m",
		rule,
	}, "\n")
	if draft, structured := DraftOfColored(cropped); !structured || draft != "" {
		t.Fatalf("cropped muted agy mode placeholder: DraftOfColored = (%q, %v), want (\"\", true)", draft, structured)
	}

	// Real user input (unstyled default foreground) MUST remain a draft even when
	// `? for shortcuts` sits below the box.
	typed := strings.Join([]string{
		rule,
		prompt + "check PR #1978",
		rule,
		footer,
	}, "\n")
	if draft, structured := DraftOfColored(typed); !structured || draft != "check PR #1978" {
		t.Fatalf("real typed draft in agy: DraftOfColored = (%q, %v), want (\"check PR #1978\", true)", draft, structured)
	}
	if reason, ok := Reach(IO{
		CaptureColor: func() string { return typed },
		InMode:       func() bool { return false },
		Sleep:        func() {},
	}); ok || reason != ReachDraft {
		t.Fatalf("real typed draft in agy: Reach = (%q, %v), want (%q, false)", reason, ok, ReachDraft)
	}

	// Even if a user literally types the placeholder sentence unstyled (or in active
	// bright foreground different from the muted footer), it MUST stay protected.
	literalUnstyled := strings.Join([]string{
		rule,
		prompt + "Auto mode: edits & safe commands auto-approved (shift+tab to cycle)",
		rule,
		footer,
	}, "\n")
	if draft, structured := DraftOfColored(literalUnstyled); !structured || draft == "" {
		t.Fatalf("unstyled placeholder text typed by user must stay protected: (%q, %v)", draft, structured)
	}

	pastedWake := strings.Join([]string{
		rule,
		prompt + "\x1b[38;2;192;202;245m» ◆ gtmux·waiting %12 #abc123\x1b[39m",
		rule,
		footer,
	}, "\n")
	if draft, structured := DraftOfColored(pastedWake); !structured || !strings.Contains(draft, "#abc123") {
		t.Fatalf("active-color pasted wake in agy must stay detectable for stuck-Enter repair: (%q, %v)", draft, structured)
	}
}

// SSW-002: Narrow panes can truncate or wrap Antigravity's muted mode placeholder
// (dropping `(shift+tab to cycle)` or splitting across two lines without a matching
// footer). Uniform muted placeholders must still read as an empty composer while
// unstyled user text with the same wording remains protected.
func TestSSW002_NarrowCroppedAndWrappedAgyModePlaceholders(t *testing.T) {
	rule := "\x1b[38;2;65;72;104m" + strings.Repeat("─", 52) + "\x1b[39m"
	prompt := "\x1b[38;2;122;162;247m>\x1b[39m "
	muted := "\x1b[38;2;126;134;173m"
	resetFG := "\x1b[39m"

	truncated := strings.Join([]string{
		"Antigravity CLI 1.5.30",
		rule,
		prompt + muted + "Auto mode: edits & safe commands auto-approved" + resetFG,
		rule,
	}, "\n")
	if draft, structured := DraftOfColored(truncated); !structured || draft != "" {
		t.Fatalf("truncated muted agy placeholder: DraftOfColored = (%q, %v), want (\"\", true)", draft, structured)
	}
	if reason, ok := Reach(IO{
		CaptureColor: func() string { return truncated },
		InMode:       func() bool { return false },
		Sleep:        func() {},
	}); !ok || reason != "" {
		t.Fatalf("truncated muted agy placeholder: Reach = (%q, %v), want (\"\", true)", reason, ok)
	}

	wrapped := strings.Join([]string{
		"Antigravity CLI 1.5.30",
		rule,
		prompt + muted + "Auto mode: edits & safe commands auto-approved" + resetFG,
		"  " + muted + "(shift+tab to cycle)" + resetFG,
		rule,
	}, "\n")
	if draft, structured := DraftOfColored(wrapped); !structured || draft != "" {
		t.Fatalf("wrapped muted agy placeholder: DraftOfColored = (%q, %v), want (\"\", true)", draft, structured)
	}

	unstyledTruncated := strings.Join([]string{
		"Antigravity CLI 1.5.30",
		rule,
		prompt + "Auto mode: edits & safe commands auto-approved",
		rule,
	}, "\n")
	if draft, structured := DraftOfColored(unstyledTruncated); !structured || draft == "" {
		t.Fatalf("unstyled truncated placeholder typed by user must stay protected: (%q, %v)", draft, structured)
	}
	if reason, ok := Reach(IO{
		CaptureColor: func() string { return unstyledTruncated },
		InMode:       func() bool { return false },
		Sleep:        func() {},
	}); ok || reason != ReachDraft {
		t.Fatalf("unstyled truncated placeholder: Reach = (%q, %v), want (%q, false)", reason, ok, ReachDraft)
	}
}
