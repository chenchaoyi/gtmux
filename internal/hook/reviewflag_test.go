package hook

import (
	"testing"
	"time"

	"github.com/chenchaoyi/gtmux/internal/radar"
)

func TestHookReviewFlagLifecycle(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	origAttended := reviewFlagAttended
	origIsHQ := reviewFlagIsHQ
	origNow := reviewFlagNow
	t.Cleanup(func() {
		reviewFlagAttended = origAttended
		reviewFlagIsHQ = origIsHQ
		reviewFlagNow = origNow
	})

	now := time.Unix(1700001000, 0)
	reviewFlagNow = func() time.Time { return now }
	attended := false
	isHQ := false
	reviewFlagAttended = func(string) bool { return attended }
	reviewFlagIsHQ = func(string) bool { return isHQ }

	// Unattended worker Stop after 5s marks auto.
	applyReviewFlagForHook("Stop", "%21", true, now.Add(-5*time.Second))
	f, ok := radar.ReadReviewFlag("%21")
	if !ok || f.Source != radar.ReviewSourceAuto {
		t.Fatalf("expected auto flag on unattended Stop >=3s, got %+v ok=%v", f, ok)
	}

	// UserPromptSubmit clears auto flag.
	applyReviewFlagForHook("UserPromptSubmit", "%21", false, time.Time{})
	if _, ok := radar.ReadReviewFlag("%21"); ok {
		t.Fatalf("expected auto flag cleared on UserPromptSubmit")
	}

	// Manual flag survives UserPromptSubmit and subsequent Stop.
	if err := radar.MarkReviewFlag("%21", radar.ReviewSourceManual, now); err != nil {
		t.Fatal(err)
	}
	applyReviewFlagForHook("UserPromptSubmit", "%21", false, time.Time{})
	f, ok = radar.ReadReviewFlag("%21")
	if !ok || f.Source != radar.ReviewSourceManual {
		t.Fatalf("expected manual flag preserved across UserPromptSubmit, got %+v ok=%v", f, ok)
	}

	// Attended pane Stop does not auto-mark.
	attended = true
	applyReviewFlagForHook("Stop", "%22", true, now.Add(-10*time.Second))
	if _, ok := radar.ReadReviewFlag("%22"); ok {
		t.Fatalf("expected attended pane Stop not to auto-mark")
	}

	// Supervisor (HQ) pane Stop does not auto-mark.
	attended = false
	isHQ = true
	applyReviewFlagForHook("Stop", "%23", true, now.Add(-10*time.Second))
	if _, ok := radar.ReadReviewFlag("%23"); ok {
		t.Fatalf("expected HQ pane Stop not to auto-mark")
	}

	// Short blip (<3s) Stop does not auto-mark.
	isHQ = false
	applyReviewFlagForHook("Stop", "%24", true, now.Add(-1*time.Second))
	if _, ok := radar.ReadReviewFlag("%24"); ok {
		t.Fatalf("expected <3s blip Stop not to auto-mark")
	}
}
