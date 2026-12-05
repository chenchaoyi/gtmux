package radar

import (
	"reflect"
	"testing"
)

func TestAQM001ParseAgyQueuedMessages(t *testing.T) {
	// 1. Narrow mobile viewport with CJK soft-wrapping and (alt+m to send immediately).
	wrappedFrame := "\x1b[32m● Ran 12 commands\x1b[0m\n" +
		"⣿ Running command... 1s\n" +
		"▸ board 这一段话不知所云，AI 味道太浓了，做好\n" +
		"优化，以及这个页面有什么其他值得优化的地方一起\n" +
		"看看... (alt+m to send immediately)\n" +
		"──────────────────────────────────────\n" +
		"> \n" +
		"──────────────────────────────────────\n" +
		"● [23:23:24] gh pr checks 2005 --watch running\n" +
		"──────────────────────────────────────\n" +
		"Press up to edit queued messages\n" +
		"auto · Gemini 4 Neon · high · 1 task(s) · /tasks\n"

	got := parseAgyQueuedMessages(wrappedFrame)
	want := []string{"board 这一段话不知所云，AI 味道太浓了，做好优化，以及这个页面有什么其他值得优化的地方一起看看..."}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("wrappedFrame got %#v, want %#v", got, want)
	}

	// 2. Multiple queued messages with soft-wrapped hint.
	multiFrame := "▸ First follow-up\n" +
		"question (alt+m to\n" +
		"send immediately)\n" +
		"▸ Second check on\n" +
		"CI status\n" +
		"──────────────────────────\n" +
		"> \n" +
		"──────────────────────────\n" +
		"Press up to edit\n" +
		"queued messages\n"

	gotMulti := parseAgyQueuedMessages(multiFrame)
	wantMulti := []string{"First follow-up question", "Second check on CI status"}
	if !reflect.DeepEqual(gotMulti, wantMulti) {
		t.Fatalf("multiFrame got %#v, want %#v", gotMulti, wantMulti)
	}

	// 3. Ordinary idle/working frame without queued messages returns nil.
	idleFrame := "● Done running tests.\n" +
		"──────────────────────────\n" +
		"> \n" +
		"──────────────────────────\n" +
		"? for shortcuts\n"
	if gotIdle := parseAgyQueuedMessages(idleFrame); gotIdle != nil {
		t.Fatalf("idleFrame got %#v, want nil", gotIdle)
	}

	// 4. Ordinary ▸ bullet in prose without alt+m or queued footer is ignored.
	proseFrame := "▸ just a normal bullet in output\n" +
		"──────────────────────────\n" +
		"> \n" +
		"? for shortcuts\n"
	if gotProse := parseAgyQueuedMessages(proseFrame); gotProse != nil {
		t.Fatalf("proseFrame got %#v, want nil", gotProse)
	}
}

func TestCHP001ParseAgyQueuedMessagesIgnoresScrollbackCitationsAndThoughts(t *testing.T) {
	// Historical web-search citations (▸ github.com) and ▸ Thought for headers
	// earlier in scrollback must never be misclassified as queued messages even
	// when the footer shows "Press up to edit queued messages", and must not
	// crowd out the real queued prompt sitting directly above the composer rule.
	frameWithHistory := "● Searched web for \"model effort routing\"\n" +
		"  ▸ github.com\n" +
		"  ▸ github.com\n" +
		"  ▸ github.com\n" +
		"  ▸ github.com\n" +
		"  ▸ github.com\n" +
		"  ▸ github.com\n" +
		"  ▸ github.com\n" +
		"  ▸ github.com\n" +
		"▸ Thought for 15s\n" +
		"● Drafted routing proposal.\n" +
		"⣾ Running command... 2s\n" +
		"▸ 可以 (alt+m to send immediately)\n" +
		"──────────────────────────────────────\n" +
		"> \n" +
		"──────────────────────────────────────\n" +
		"Press up to edit queued messages\n"

	got := parseAgyQueuedMessages(frameWithHistory)
	want := []string{"可以"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("frameWithHistory got %#v, want %#v", got, want)
	}

	// When no queued message sits directly above the composer top rule (e.g. a
	// stale footer hint or only historical citations + thought header above the
	// rule), return nil rather than promoting historical lines.
	noQueuedBand := "● Searched web\n" +
		"  ▸ github.com\n" +
		"▸ Thought for 12s\n" +
		"──────────────────────────────────────\n" +
		"> \n" +
		"──────────────────────────────────────\n" +
		"Press up to edit queued messages\n"
	if gotEmpty := parseAgyQueuedMessages(noQueuedBand); gotEmpty != nil {
		t.Fatalf("noQueuedBand got %#v, want nil", gotEmpty)
	}

	// A blank line separating historical ▸ output from the composer top rule
	// also terminates the queued band.
	blankSeparated := "  ▸ github.com\n" +
		"\n" +
		"──────────────────────────────────────\n" +
		"> \n" +
		"──────────────────────────────────────\n" +
		"Press up to edit queued messages\n"
	if gotBlank := parseAgyQueuedMessages(blankSeparated); gotBlank != nil {
		t.Fatalf("blankSeparated got %#v, want nil", gotBlank)
	}
}
