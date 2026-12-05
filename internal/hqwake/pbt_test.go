package hqwake

import (
	"os"
	"path/filepath"
	"testing"

	"pgregory.net/rapid"
)

type watermarkMachine struct {
	t   *testing.T
	wm  int64 // reference model: WatermarkUnset (-1) or >= 0
	dir string
}

func (m *watermarkMachine) init(rt *rapid.T) {
	dir := filepath.Join(m.t.TempDir(), "home")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		rt.Fatalf("mkdir temp home: %v", err)
	}
	if err := os.Setenv("HOME", dir); err != nil {
		rt.Fatalf("setenv HOME: %v", err)
	}
	m.dir = dir
	m.wm = WatermarkUnset
}

func (m *watermarkMachine) ConsumeSeq(rt *rapid.T) {
	seq := rapid.Int64Range(-10, 500).Draw(rt, "seq")
	moved := Consume(seq)
	wantMoved := seq >= 0 && seq > m.wm
	if wantMoved {
		m.wm = seq
	}
	if moved != wantMoved {
		rt.Fatalf("Consume(%d) moved=%v, want %v (model wm=%d)", seq, moved, wantMoved, m.wm)
	}
}

func (m *watermarkMachine) ConsumeContiguousOrSkipRead(rt *rapid.T) {
	from := rapid.Int64Range(-5, 500).Draw(rt, "from")
	to := rapid.Int64Range(-5, 500).Draw(rt, "to")
	moved := ConsumeRead(from, to)

	var wantMoved bool
	if m.wm != WatermarkUnset && from > m.wm {
		// Skip-ahead peek: must NEVER advance the watermark.
		wantMoved = false
	} else if to >= 0 && to > m.wm {
		m.wm = to
		wantMoved = true
	}
	if moved != wantMoved {
		rt.Fatalf("ConsumeRead(%d, %d) moved=%v, want %v (model wm=%d)", from, to, moved, wantMoved, m.wm)
	}
}

func (m *watermarkMachine) InjectCorruptFile(rt *rapid.T) {
	payload := rapid.SampledFrom([]string{"", "not-a-number", "-42", "  \n"}).Draw(rt, "corrupt")
	p := watermarkPath()
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		rt.Fatalf("mkdir watermark dir: %v", err)
	}
	if err := os.WriteFile(p, []byte(payload), 0o600); err != nil {
		rt.Fatalf("write corrupt watermark: %v", err)
	}
	// A corrupt or negative existing file must fail safe to 0, never WatermarkUnset.
	m.wm = 0
}

func (m *watermarkMachine) Check(rt *rapid.T) {
	got := Consumed()
	if got != m.wm {
		rt.Fatalf("Consumed() = %d, want %d", got, m.wm)
	}
}

// TestPBT012_WatermarkMonotonicityAndSkipAheadRefusal verifies HQ consumption
// watermark monotonicity, bootstrap from WatermarkUnset, skip-ahead rejection,
// and corrupt-file fail-safe across arbitrary action sequences (Wave 2 PBT-012).
func TestPBT012_WatermarkMonotonicityAndSkipAheadRefusal(t *testing.T) {
	origHome := os.Getenv("HOME")
	t.Cleanup(func() { _ = os.Setenv("HOME", origHome) })

	rapid.Check(t, func(rt *rapid.T) {
		sm := &watermarkMachine{t: t}
		sm.init(rt)
		rt.Repeat(rapid.StateMachineActions(sm))
	})
}
