package server

import (
	"slices"
	"testing"

	"pgregory.net/rapid"
)

type shareLatticeMachine struct {
	mgr           *ShareManager
	curEpoch      string
	stampedEpoch  string
	enabled       bool
	inputSet      map[string]bool
	viewSet       map[string]bool
	savedStates   []ShareState
	broadcasts    int
	lastBroadView []string
	lastBroadIn   []string
}

func (m *shareLatticeMachine) init(rt *rapid.T) {
	m.curEpoch = rapid.SampledFrom([]string{"", "epoch-a", "epoch-b"}).Draw(rt, "initCurEpoch")
	initEpoch := rapid.SampledFrom([]string{"", "epoch-a", "epoch-b"}).Draw(rt, "initStampedEpoch")
	initEnabled := rapid.Bool().Draw(rt, "initEnabled")
	initPanes := drawPaneList(rt, "initPanes")
	initView := drawPaneList(rt, "initView")

	m.savedStates = nil
	m.broadcasts = 0
	m.mgr = NewShareManager(ShareState{
		Enabled:   initEnabled,
		Panes:     initPanes,
		ViewPanes: initView,
		PaneEpoch: initEpoch,
	}, func(st ShareState) {
		m.savedStates = append(m.savedStates, st)
	})
	m.mgr.SetEpochSource(func() string { return m.curEpoch })
	m.mgr.OnBroadcast(func(view, input []string) {
		m.broadcasts++
		m.lastBroadView = append([]string(nil), view...)
		m.lastBroadIn = append([]string(nil), input...)
	})

	m.enabled = initEnabled
	m.stampedEpoch = initEpoch
	m.inputSet = map[string]bool{}
	m.viewSet = map[string]bool{}
	for _, p := range initView {
		if p != "" {
			m.viewSet[p] = true
		}
	}
	for _, p := range initPanes {
		if p != "" {
			m.inputSet[p] = true
			m.viewSet[p] = true
		}
	}
}

func drawPaneList(rt *rapid.T, label string) []string {
	return rapid.SliceOfN(
		rapid.SampledFrom([]string{"", "%1", "%2", "%3", "%4", "%5"}),
		0, 6,
	).Draw(rt, label)
}

func (m *shareLatticeMachine) ApplyConfig(rt *rapid.T) {
	var enPtr *bool
	var inPtr, viewPtr *[]string
	if rapid.Bool().Draw(rt, "setEnabled") {
		v := rapid.Bool().Draw(rt, "enabledVal")
		enPtr = &v
		m.enabled = v
	}
	if rapid.Bool().Draw(rt, "setView") {
		v := drawPaneList(rt, "viewList")
		viewPtr = &v
		m.viewSet = map[string]bool{}
		for _, p := range v {
			if p != "" {
				m.viewSet[p] = true
			}
		}
	}
	if rapid.Bool().Draw(rt, "setInput") {
		v := drawPaneList(rt, "inputList")
		inPtr = &v
		m.inputSet = map[string]bool{}
		for _, p := range v {
			if p != "" {
				m.inputSet[p] = true
			}
		}
	}
	// Reference lattice closure: input_panes ⊆ view_panes always holds.
	for p := range m.inputSet {
		m.viewSet[p] = true
	}

	bBefore := m.broadcasts
	sBefore := len(m.savedStates)
	st := m.mgr.SetConfig(enPtr, inPtr, viewPtr)

	if len(m.savedStates) != sBefore+1 {
		rt.Fatalf("SetConfig must persist exactly once: saves %d -> %d", sBefore, len(m.savedStates))
	}
	listsChanged := inPtr != nil || viewPtr != nil
	if listsChanged {
		if m.broadcasts != bBefore+1 {
			rt.Fatalf("expected broadcast on pane list change: %d -> %d", bBefore, m.broadcasts)
		}
		if !slices.Equal(m.lastBroadView, st.ViewPanes) || !slices.Equal(m.lastBroadIn, st.Panes) {
			rt.Fatalf("broadcast mismatch: got view=%v in=%v, state view=%v in=%v",
				m.lastBroadView, m.lastBroadIn, st.ViewPanes, st.Panes)
		}
	} else if m.broadcasts != bBefore {
		rt.Fatalf("unexpected broadcast when pane lists were nil: %d -> %d", bBefore, m.broadcasts)
	}
}

func (m *shareLatticeMachine) ChangeTmuxEpoch(rt *rapid.T) {
	m.curEpoch = rapid.SampledFrom([]string{"", "epoch-a", "epoch-b", "epoch-c"}).Draw(rt, "newEpoch")
}

func (m *shareLatticeMachine) StampCurrentEpoch(rt *rapid.T) {
	m.mgr.StampEpoch()
	m.stampedEpoch = m.curEpoch
}

func (m *shareLatticeMachine) Check(rt *rapid.T) {
	st := m.mgr.State()
	if st.Enabled != m.enabled || m.mgr.InputEnabled() != m.enabled {
		rt.Fatalf("enabled mismatch: state=%v InputEnabled=%v model=%v", st.Enabled, m.mgr.InputEnabled(), m.enabled)
	}
	// Strictly sorted, deduplicated, non-empty slices.
	for name, list := range map[string][]string{"Panes": st.Panes, "ViewPanes": st.ViewPanes} {
		for i, p := range list {
			if p == "" {
				rt.Fatalf("%s contains empty pane id: %v", name, list)
			}
			if i > 0 && list[i-1] >= p {
				rt.Fatalf("%s not strictly sorted/deduped: %v", name, list)
			}
		}
	}
	// Lattice invariant: input_panes ⊆ view_panes.
	viewMap := map[string]bool{}
	for _, p := range st.ViewPanes {
		viewMap[p] = true
	}
	for _, p := range st.Panes {
		if !viewMap[p] {
			rt.Fatalf("lattice violation: input pane %q not in ViewPanes %v", p, st.ViewPanes)
		}
	}
	// Exact model agreement.
	if !slices.Equal(st.Panes, sortedKeys(m.inputSet)) {
		rt.Fatalf("Panes mismatch: got %v, want %v", st.Panes, sortedKeys(m.inputSet))
	}
	if !slices.Equal(st.ViewPanes, sortedKeys(m.viewSet)) {
		rt.Fatalf("ViewPanes mismatch: got %v, want %v", st.ViewPanes, sortedKeys(m.viewSet))
	}
	// Fail-closed pane_epoch staleness check.
	wantStale := m.curEpoch != "" && m.stampedEpoch != m.curEpoch
	if got := m.mgr.GrantsStale(); got != wantStale {
		rt.Fatalf("GrantsStale() = %v, want %v (cur=%q stamped=%q)", got, wantStale, m.curEpoch, m.stampedEpoch)
	}
}

// TestPBT013_SharePermissionLatticeAndEpochStateMachine verifies the guest share
// permission lattice (input_panes ⊆ view_panes), broadcast parity, and fail-closed
// pane_epoch staleness across arbitrary config/epoch sequences (Wave 2 PBT-013).
func TestPBT013_SharePermissionLatticeAndEpochStateMachine(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		sm := &shareLatticeMachine{}
		sm.init(rt)
		rt.Repeat(rapid.StateMachineActions(sm))
	})
}
