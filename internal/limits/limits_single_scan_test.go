package limits

import (
	"testing"
	"time"
)

func TestWithCodexScansRolloutsOnce(t *testing.T) {
	old := codexReadFn
	calls := 0
	codexReadFn = func(now time.Time) ([]Window, bool) {
		calls++
		return nil, true
	}
	t.Cleanup(func() { codexReadFn = old })

	rep, ok := withCodex(Report{}, false, DefaultConfig, time.Now())
	if !ok {
		t.Fatal("expected withCodex to report ok=true when Codex is recently rolled-over")
	}
	if calls != 1 {
		t.Fatalf("codexReadFn called %d times, want 1", calls)
	}
	if len(rep.Unknown) != 1 || rep.Unknown[0].Agent != "codex" {
		t.Fatalf("expected codex rolled-over unknown plan, got %+v", rep.Unknown)
	}
}
