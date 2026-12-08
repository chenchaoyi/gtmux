package dshfeed

import (
	"testing"

	"github.com/chenchaoyi/gtmux/internal/agentclient"
)

func TestPerfGuardDSHFeedZeroRewriteWhenIdle(t *testing.T) {
	a, path := fixture(t)
	appendText(t, path, publicLine(1, "synthetic initial"))

	x := &Reconciler{}
	beforeInitial := perfProgressWrites.Load()
	x.Tick([]agentclient.Attachment{a})
	if got := perfProgressWrites.Load() - beforeInitial; got != 1 {
		t.Fatalf("initial tick writes = %d, want 1", got)
	}
	if messageCount() != 1 {
		t.Fatalf("messageCount = %d, want 1", messageCount())
	}

	beforeIdle := perfProgressWrites.Load()
	for i := 0; i < 10; i++ {
		x.Tick([]agentclient.Attachment{a})
	}
	if got := perfProgressWrites.Load() - beforeIdle; got != 0 {
		t.Fatalf("idle ticks performed %d saveProgress writes, want 0", got)
	}

	appendText(t, path, publicLine(2, "synthetic appended"))
	beforeAppend := perfProgressWrites.Load()
	x.Tick([]agentclient.Attachment{a})
	if got := perfProgressWrites.Load() - beforeAppend; got != 1 {
		t.Fatalf("append tick writes = %d, want 1", got)
	}
	if messageCount() != 2 {
		t.Fatalf("messageCount after append = %d, want 2", messageCount())
	}
}
