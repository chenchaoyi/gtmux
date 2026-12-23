package dispatch

import "testing"

func TestHWCP003CodexWarningFooter(t *testing.T) {
	for _, counter := range []string{"⚠ 1 warning · f2 to view", "⚠ 2 warnings · f2 to view"} {
		frame := "Worked for 5s\n\n› owned draft\n\n  GPT-6 medium · ~/work\n       " + counter + "\n"
		if h, d, ok := SplitInputRegion(frame); !ok || d != "owned draft" || ContainsHead(h, "owned draft") {
			t.Fatalf("misclassified composer: %q %v", d, ok)
		}
		if d, ok := DraftOfColored("\x1b[1m›\x1b[0m owned draft\n\n  \x1b[2mGPT-6 medium\x1b[0m\n   \x1b[33m" + counter + "\x1b[0m"); !ok || d != "owned draft" {
			t.Fatalf("colored draft: %q %v", d, ok)
		}
	}
	for _, s := range []string{"› old\n\n⚠ actual warning", "› old\n\n⚠ 2 warnings · f2 to view more", "❯ old\n\n⚠ 2 warnings · f2 to view", "› old\n\n• Ran tool\n⚠ 2 warnings · f2 to view", "› old\n\n⚠ 2 warnings · f2 to view\n• Edited file", "› old\n\n⚠ 2 warnings · f2 to view\n1. Yes\n2. No\nEnter to select"} {
		if _, d, ok := SplitInputRegion(s); ok || d != "" {
			t.Errorf("historical prompt became editable: %q", s)
		}
	}
}
