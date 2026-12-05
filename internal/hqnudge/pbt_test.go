package hqnudge

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"pgregory.net/rapid"
)

type hqNudgeMachine struct {
	t         *testing.T
	f         *fake
	seq       int
	userDraft string // non-empty when the user currently has unsubmitted text in the box
}

func (m *hqNudgeMachine) init(rt *rapid.T) {
	dir := filepath.Join(m.t.TempDir(), "home")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		rt.Fatalf("mkdir temp home: %v", err)
	}
	if err := os.Setenv("HOME", dir); err != nil {
		rt.Fatalf("setenv HOME: %v", err)
	}
	m.f = &fake{}
	m.seq = 0
	m.userDraft = ""
}

func (m *hqNudgeMachine) EnqueueWaiting(rt *rapid.T) {
	m.seq++
	msg := fmt.Sprintf("» ◆ gtmux·waiting  %%1 — approve-%d", m.seq)
	enqueue(m.f.io(), msg)
}

func (m *hqNudgeMachine) EnqueueDone(rt *rapid.T) {
	m.seq++
	msg := fmt.Sprintf("» ◇ gtmux·done  %%2 — finished-%d", m.seq)
	enqueue(m.f.io(), msg)
}

func (m *hqNudgeMachine) EnqueueStanding(rt *rapid.T) {
	m.seq++
	msg := fmt.Sprintf("» · gtmux·tick  fleet-%d", m.seq)
	enqueue(m.f.io(), msg)
}

func (m *hqNudgeMachine) UserTypesDraft(rt *rapid.T) {
	// Only type into an empty box so we cleanly distinguish user text from a
	// stranded swallowed-Enter wake sitting in f.draft.
	if m.f.draft != "" {
		return
	}
	tag := fmt.Sprintf("USER_DRAFT_%d", rapid.IntRange(1, 999).Draw(rt, "tag"))
	m.f.draft = tag
	m.userDraft = tag
}

func (m *hqNudgeMachine) UserClearsDraft(rt *rapid.T) {
	if m.userDraft == "" {
		return
	}
	if m.f.draft == m.userDraft {
		m.f.draft = ""
	}
	m.userDraft = ""
}

func (m *hqNudgeMachine) ToggleCopyMode(rt *rapid.T) {
	m.f.inMode = !m.f.inMode
}

func (m *hqNudgeMachine) ToggleSwallow(rt *rapid.T) {
	m.f.swallow = !m.f.swallow
}

func (m *hqNudgeMachine) DrainOnce(rt *rapid.T) {
	hadStuck := stuckCount(m.t) > 0
	wasCopyMode := m.f.inMode
	hadUserDraft := m.userDraft != "" && m.f.draft == m.userDraft
	pastesBefore := m.f.pastes

	drain(m.f.io(), "%hq")

	// Copy-mode hold must never paste into the pane.
	if wasCopyMode && m.f.pastes != pastesBefore {
		rt.Fatalf("copy-mode hold pasted into pane: pastes %d -> %d", pastesBefore, m.f.pastes)
	}
	// Active user draft must never be pasted onto.
	if hadUserDraft && m.f.pastes != pastesBefore {
		rt.Fatalf("user draft was pasted onto: draft=%q pastes %d -> %d", m.userDraft, pastesBefore, m.f.pastes)
	}
	// Recovering a stranded .stuck batch with Enter must not re-paste it.
	if hadStuck && !wasCopyMode && !hadUserDraft && !m.f.swallow && m.f.pastes > pastesBefore {
		// Note: after the stranded batch is cleared by Enter-only, a single drain
		// may proceed to paste a *new* queued batch only if more entries waited in
		// the queue. Verify the stranded batch itself was submitted first without
		// duplicating its batch id in history.
		seen := map[string]bool{}
		for _, h := range m.f.history {
			if idx := strings.LastIndex(h, " · #"); idx >= 0 {
				id := h[idx+3:]
				if seen[id] {
					rt.Fatalf("duplicate batch id %q submitted during stuck recovery: history=%v", id, m.f.history)
				}
				seen[id] = true
			}
		}
	}
}

func (m *hqNudgeMachine) DrainUntilClear(rt *rapid.T) {
	// Make the pane cleanly reachable and verify all queued/stuck wakes drain out.
	m.f.inMode = false
	m.f.swallow = false
	if m.userDraft != "" && m.f.draft == m.userDraft {
		m.f.draft = ""
		m.userDraft = ""
	}
	for i := 0; i < 8 && (queuedCount(m.t) > 0 || stuckCount(m.t) > 0); i++ {
		// Advance the fake clock past enterRepairBackoff between ticks so a parked
		// .stuck batch is eligible for Enter-only repair.
		m.f.nano += int64(enterRepairBackoff) + int64(time.Second)
		drain(m.f.io(), "%hq")
	}
	if q := queuedCount(m.t); q != 0 {
		rt.Fatalf("expected queue to drain completely when reachable; remaining=%d stuck=%d", q, stuckCount(m.t))
	}
	if s := stuckCount(m.t); s != 0 {
		rt.Fatalf("expected stuck claims to clear when reachable; remaining=%d", s)
	}
}

func (m *hqNudgeMachine) Check(rt *rapid.T) {
	// Global safety invariant: no submitted history line may ever combine a user
	// draft with a wake payload.
	for _, h := range m.f.history {
		if strings.Contains(h, "USER_DRAFT_") {
			rt.Fatalf("user draft leaked into submitted wake history: %q", h)
		}
	}
	// Queue size never exceeds maxQueueEntries.
	if q := queuedCount(m.t); q > maxQueueEntries {
		rt.Fatalf("queued count %d exceeded maxQueueEntries (%d)", q, maxQueueEntries)
	}
}

// TestPBT011_HQNudgeQueueAndRecoveryStateMachine verifies draft protection,
// copy-mode holds, swallowed-Enter repair without duplicate batch IDs, and
// eventual delivery across randomized operation sequences (Wave 2 PBT-011).
func TestPBT011_HQNudgeQueueAndRecoveryStateMachine(t *testing.T) {
	origHome := os.Getenv("HOME")
	t.Cleanup(func() { _ = os.Setenv("HOME", origHome) })

	rapid.Check(t, func(rt *rapid.T) {
		sm := &hqNudgeMachine{t: t}
		sm.init(rt)
		rt.Repeat(rapid.StateMachineActions(sm))
	})

	// Focused property: a swallowed Enter on a fresh batch always parks .stuck
	// and repairs on the next reachable drain with zero extra paste calls.
	t.Run("swallowed_enter_repairs_enter_only", func(t *testing.T) {
		rapid.Check(t, func(rt *rapid.T) {
			dir := filepath.Join(t.TempDir(), "home")
			if err := os.MkdirAll(dir, 0o700); err != nil {
				rt.Fatalf("mkdir: %v", err)
			}
			_ = os.Setenv("HOME", dir)
			f := &fake{swallow: true}
			n := rapid.IntRange(1, 4).Draw(rt, "batchSize")
			for i := 0; i < n; i++ {
				enqueue(f.io(), fmt.Sprintf("» ◆ gtmux·waiting  %%%d — task-%d", i+1, i+1))
			}
			drain(f.io(), "%hq")
			if stuckCount(t) != n {
				rt.Fatalf("expected %d stuck claims after swallowed Enter, got %d", n, stuckCount(t))
			}
			pastesAfterSwallow := f.pastes
			f.swallow = false
			f.nano += int64(enterRepairBackoff) + int64(time.Second)
			drain(f.io(), "%hq")
			if f.pastes != pastesAfterSwallow {
				rt.Fatalf("swallowed-Enter repair must be Enter-only; pastes increased %d -> %d", pastesAfterSwallow, f.pastes)
			}
			if stuckCount(t) != 0 || queuedCount(t) != 0 || len(f.history) != 1 {
				rt.Fatalf("expected clean single submission after repair: stuck=%d queued=%d history=%d", stuckCount(t), queuedCount(t), len(f.history))
			}
		})
	})
}
