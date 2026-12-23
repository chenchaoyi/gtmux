package app

import (
	"testing"
	"time"

	"github.com/chenchaoyi/gtmux/internal/dispatch"
)

// TestRunSlashCommandKeystrokesDraftGuardAndAutocompleteEnter verifies PCS-004:
// slash-command execution refuses foreign drafts, types literal keystrokes
// (never bracketed paste), and sends one bounded follow-up Enter when a TUI
// autocomplete popup retains the exact slash command after the first Enter.
func TestRunSlashCommandKeystrokesDraftGuardAndAutocompleteEnter(t *testing.T) {
	// 1. Foreign draft -> refused cleanly without typing.
	t.Run("refuses foreign draft without typing", func(t *testing.T) {
		typed := 0
		enters := 0
		res := runSlashCommand(slashCommandIO{
			boxEmpty: func() bool { return false },
			sendKeys: func(string) error { typed++; return nil },
			enter:    func() error { enters++; return nil },
			sleep:    func(time.Duration) {},
		}, "/exit")
		if res.Submitted() || res.State != dispatch.StateRefusedDraft || res.FailureCode != dispatch.InputDraftPresent {
			t.Fatalf("expected StateRefusedDraft, got %+v", res)
		}
		if typed != 0 || enters != 0 {
			t.Fatalf("must not type or press Enter when draft present: typed=%d enters=%d", typed, enters)
		}
	})

	// 2. Empty composer -> keystrokes + single Enter when command submits immediately.
	t.Run("empty box submits with keystrokes and one enter", func(t *testing.T) {
		var sentText string
		enters := 0
		res := runSlashCommand(slashCommandIO{
			boxEmpty: func() bool { return true },
			sendKeys: func(s string) error { sentText = s; return nil },
			enter:    func() error { enters++; return nil },
			captureColor: func() string {
				if enters == 0 {
					return "❯ " + sentText
				}
				return "────────────\n❯ \n────────────"
			},
			sleep: func(time.Duration) {},
		}, "/exit")
		if !res.Submitted() || sentText != "/exit" || enters != 1 {
			t.Fatalf("got res=%+v sentText=%q enters=%d, want submitted /exit with 1 enter", res, sentText, enters)
		}
	})

	// 3. Autocomplete popup leaves exact slash command in box after first Enter -> one follow-up Enter.
	t.Run("autocomplete popup triggers one bounded follow-up enter", func(t *testing.T) {
		enters := 0
		res := runSlashCommand(slashCommandIO{
			boxEmpty: func() bool { return true },
			sendKeys: func(string) error { return nil },
			enter:    func() error { enters++; return nil },
			captureColor: func() string {
				return "────────────\n❯ /exit\n────────────"
			},
			sleep: func(time.Duration) {},
		}, "/exit")
		if !res.Submitted() || enters != 2 || res.Attempts != 2 {
			t.Fatalf("expected 2 bounded enters for autocomplete popup, got res=%+v enters=%d", res, enters)
		}
	})
}

func TestGTS004PhoneProof(t *testing.T) {
	reads := 0
	r := runSlashCommand(slashCommandIO{boxEmpty: func() bool { return true }, sendKeys: func(string) error { return nil }, enter: func() error { t.Fatal("submitted edit"); return nil }, captureColor: func() string {
		reads++
		if reads == 1 {
			return "› /exit"
		}
		return "› /exit edited"
	}}, "/exit")
	if r.Submitted() {
		t.Fatal(r)
	}
	t.Setenv("HOME", t.TempDir())
	now := time.Now().Unix()
	if err := dispatch.AddTask(dispatch.Task{ID: "trial", Pane: "%1", Goal: "do this", CreatedAt: now}); err != nil {
		t.Fatal(err)
	}
	for _, result := range []dispatch.Result{{State: dispatch.StateSubmitted}, {State: dispatch.StateQueued}, {State: dispatch.StateLanded, Delivered: true}} {
		recordPhoneDelivery(result, "%1", "do this", now)
		if task, ok := dispatch.LoadTask("trial"); !ok || task.Delivered != result.Delivered {
			t.Fatal(task, result)
		}
	}
}
