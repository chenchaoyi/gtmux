package dispatch

import (
	"strings"
	"testing"

	"github.com/chenchaoyi/gtmux/internal/ansi"
)

func TestCIWS001CodexInlineStatus(t *testing.T) {
	const model = "\n\n  GPT-6.3-Astra medium · ~/work\n  "
	for _, hint := range []string{"\x1b[1m←\x1b[0m for agents · \x1b[1m?\x1b[0m for shortcuts", "? for shortcuts", "← for agents"} {
		for _, counter := range []string{"⚠ 1 warning · f2 to view", "⚠ 2 warnings · \x1b[1mf2\x1b[0m to view"} {
			footer := model + hint + strings.Repeat(" ", 58) + counter + "\n"
			frame := "› \x1b[2mAsk Codex to do anything\x1b[0m" + footer
			if d, ok := DraftOfColored(frame); !ok || d != "" {
				t.Errorf("idle status treated as draft %q", d)
			}
			if _, d, ok := SplitInputRegion("› wake #abc123\n\n  > edited" + ansi.Strip(footer)); !ok || d != "wake #abc123\n\n> edited" {
				t.Errorf("edited draft %q", d)
			}
		}
	}
	for _, tail := range []string{"? for shortcuts    ⚠ local warning", "← for agents    ⚠ 2 warnings · f2 to view more", "⚠ real warning\n  ← for agents    ⚠ 2 warnings · f2 to view", "1. Yes\n2. No\nEnter to select\n  ? for shortcuts    ⚠ 1 warning · f2 to view"} {
		if d, ok := DraftOfColored("› " + model + tail); ok && d == "" {
			t.Errorf("unsafe empty composer: %q", tail)
		}
	}
}
