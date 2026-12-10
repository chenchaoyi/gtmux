package hq

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"pgregory.net/rapid"
)

func TestPBT028_ParseBoardRobustnessDriftConservationAndStableIDs(t *testing.T) {
	now := int64(1_760_000_000)

	rapid.Check(t, func(t *rapid.T) {
		// Property 1: Never panics on arbitrary messy Markdown, fences, and pipes.
		raw := rapid.String().Draw(t, "arbitraryMarkdown")
		age := rapid.Int64Range(0, 100*3600).Draw(t, "age")
		res := ParseBoard(raw, now-age, now, nil)
		if res == nil || res.Version != 1 {
			t.Fatalf("ParseBoard returned invalid struct on arbitrary input")
		}
		if res.Fleet.TotalLive < 0 || res.Fleet.Decisions < 0 || res.Fleet.DriftUntracked < 0 || res.Fleet.DriftGone < 0 {
			t.Fatalf("negative fleet KPI count: %+v", res.Fleet)
		}

		// Property 2: Live agent conservation (every live non-shell pane appears in
		// either tracked board panes or untracked_panes, never both) + permutation invariance.
		nLive := rapid.IntRange(0, 10).Draw(t, "nLive")
		livePanes := make([]BoardLivePane, nLive)
		statuses := []string{"waiting", "working", "idle", "running"}
		agents := []string{"claude", "codex", "agy", ""}
		var tableLines []string
		tableLines = append(tableLines, "## ① Now — live panes", "| pane | loc | doing | dispatched by | state | your call |", "|---|---|---|---|---|---|")
		for i := 0; i < nLive; i++ {
			pid := fmt.Sprintf("%%%d", i+1)
			ag := rapid.SampledFrom(agents).Draw(t, fmt.Sprintf("agent-%d", i))
			st := rapid.SampledFrom(statuses).Draw(t, fmt.Sprintf("status-%d", i))
			livePanes[i] = BoardLivePane{
				PaneID: pid,
				Loc:    fmt.Sprintf("proj-%d:0.0", i),
				Agent:  ag,
				Status: st,
			}
			if rapid.Bool().Draw(t, fmt.Sprintf("onBoard-%d", i)) {
				tableLines = append(tableLines, fmt.Sprintf("| %s | proj-%d:0.0 | Task %d | user | Working on %d | |", pid, i, i, i))
			}
		}
		doc := strings.Join(tableLines, "\n") + "\n\n## ② Handoff log — newest first\n\n### 2026-12-09 — Base\n- 12:00 **Item**: done\n"

		orig := ParseBoard(doc, now-60, now, &BoardLiveContext{Panes: livePanes})

		tracked := map[string]bool{}
		for _, p := range orig.Panes {
			for _, id := range p.PaneIDs {
				tracked[id] = true
			}
		}
		untracked := map[string]bool{}
		for _, u := range orig.UntrackedPanes {
			if tracked[u.PaneID] {
				t.Fatalf("live pane %s appeared in both tracked Panes and UntrackedPanes", u.PaneID)
			}
			untracked[u.PaneID] = true
		}
		for _, lp := range livePanes {
			if lp.Agent == "" {
				continue
			}
			if !tracked[lp.PaneID] && !untracked[lp.PaneID] {
				t.Fatalf("live agent pane %s missing from both tracked Panes and UntrackedPanes", lp.PaneID)
			}
		}

		// Permutation invariance on live.Panes slice.
		perm := append([]BoardLivePane(nil), livePanes...)
		for i := len(perm) - 1; i > 0; i-- {
			j := rapid.IntRange(0, i).Draw(t, fmt.Sprintf("swap-%d", i))
			perm[i], perm[j] = perm[j], perm[i]
		}
		permuted := ParseBoard(doc, now-60, now, &BoardLiveContext{Panes: perm})
		if !reflect.DeepEqual(orig, permuted) {
			t.Fatalf("ParseBoard is not invariant to live.Panes permutation")
		}

		// Property 3: Prepending a new dated handoff group never mutates existing group IDs.
		prepended := strings.Replace(doc, "## ② Handoff log — newest first\n\n", "## ② Handoff log — newest first\n\n### 2026-12-10 — New\n- 08:00 **Fresh**: ok\n\n", 1)
		afterPrepend := ParseBoard(prepended, now-60, now, &BoardLiveContext{Panes: livePanes})
		if len(orig.Handoffs) != 1 || len(afterPrepend.Handoffs) != 2 || orig.Handoffs[0].ID != afterPrepend.Handoffs[1].ID {
			t.Fatalf("handoff group ID unstable across prepend")
		}
	})
}
