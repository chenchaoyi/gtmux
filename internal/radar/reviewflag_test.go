package radar

import (
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/chenchaoyi/gtmux/internal/state"
)

func TestReviewFlagAutoMarkAndManualProtection(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	now := time.Unix(1700000100, 0)

	// Blip (< 3s) is skipped.
	if marked, err := RecordTurnCompletion("%10", false, false, 2.9, now); err != nil || marked {
		t.Fatalf("expected <3s blip to be skipped, got marked=%v err=%v", marked, err)
	}
	if _, ok := ReadReviewFlag("%10"); ok {
		t.Fatalf("expected no flag for <3s blip")
	}

	// Attended pane is skipped.
	if marked, err := RecordTurnCompletion("%10", false, true, 12.0, now); err != nil || marked {
		t.Fatalf("expected attended pane to be skipped, got marked=%v err=%v", marked, err)
	}

	// Supervisor (HQ) pane is skipped for automatic marking.
	if marked, err := RecordTurnCompletion("%10", true, false, 12.0, now); err != nil || marked {
		t.Fatalf("expected supervisor pane to be skipped, got marked=%v err=%v", marked, err)
	}

	// Unattended non-supervisor turn >= 3s writes source=auto with 0600 permissions.
	if marked, err := RecordTurnCompletion("%10", false, false, 3.0, now); err != nil || !marked {
		t.Fatalf("expected unattended >=3s worker turn to mark auto, got marked=%v err=%v", marked, err)
	}
	f, ok := ReadReviewFlag("%10")
	if !ok || f.Source != ReviewSourceAuto || f.MarkedAt != now.Unix() {
		t.Fatalf("unexpected auto flag: %+v ok=%v", f, ok)
	}
	fi, err := os.Stat(state.ReviewFlagPath("%10"))
	if err != nil {
		t.Fatalf("stat review flag: %v", err)
	}
	if perm := fi.Mode().Perm(); perm != state.PrivateFile {
		t.Fatalf("expected 0600 permissions, got %o", perm)
	}

	// Manual mark upgrades auto -> manual, and a subsequent auto mark never downgrades manual.
	manualAt := now.Add(30 * time.Second)
	if err := MarkReviewFlag("%10", ReviewSourceManual, manualAt); err != nil {
		t.Fatalf("MarkReviewFlag manual: %v", err)
	}
	if marked, err := RecordTurnCompletion("%10", false, false, 15.0, manualAt.Add(10*time.Second)); err != nil || marked {
		t.Fatalf("expected existing manual flag not to be downgraded, got marked=%v err=%v", marked, err)
	}
	f, ok = ReadReviewFlag("%10")
	if !ok || f.Source != ReviewSourceManual || f.MarkedAt != manualAt.Unix() {
		t.Fatalf("expected manual flag to remain intact, got %+v ok=%v", f, ok)
	}

	// Invalid pane IDs are rejected.
	if err := MarkReviewFlag("../bad", ReviewSourceManual, now); err == nil {
		t.Fatalf("expected error for invalid pane ID")
	}
}

func TestReviewFlagTransitionsAndClearSemantics(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	now := time.Unix(1700000200, 0)

	if err := MarkReviewFlag("%1", ReviewSourceAuto, now); err != nil {
		t.Fatalf("mark auto: %v", err)
	}
	if err := MarkReviewFlag("%2", ReviewSourceManual, now.Add(5*time.Second)); err != nil {
		t.Fatalf("mark manual: %v", err)
	}

	// auto_clear removes auto flag only and preserves manual flag.
	if cleared, err := AutoClearReviewFlag("%1"); err != nil || !cleared {
		t.Fatalf("expected auto flag cleared, got cleared=%v err=%v", cleared, err)
	}
	if _, ok := ReadReviewFlag("%1"); ok {
		t.Fatalf("expected %%1 to be cleared")
	}
	if cleared, err := AutoClearReviewFlag("%2"); err != nil || cleared {
		t.Fatalf("expected manual flag preserved by auto_clear, got cleared=%v err=%v", cleared, err)
	}
	if f, ok := ReadReviewFlag("%2"); !ok || f.Source != ReviewSourceManual {
		t.Fatalf("expected %%2 manual flag still present, got %+v ok=%v", f, ok)
	}

	// Explicit clear removes manual flag too.
	if err := ClearReviewFlag("%2"); err != nil {
		t.Fatalf("ClearReviewFlag: %v", err)
	}
	if _, ok := ReadReviewFlag("%2"); ok {
		t.Fatalf("expected %%2 cleared")
	}

	// ClearAll removes both auto and manual flags.
	if err := MarkReviewFlag("%3", ReviewSourceAuto, now); err != nil {
		t.Fatal(err)
	}
	if err := MarkReviewFlag("%4", ReviewSourceManual, now); err != nil {
		t.Fatal(err)
	}
	if err := ClearAllReviewFlags(); err != nil {
		t.Fatalf("ClearAllReviewFlags: %v", err)
	}
	if flags := ReadReviewFlags(nil); len(flags) != 0 {
		t.Fatalf("expected zero flags after ClearAll, got %+v", flags)
	}
}

func TestReviewFlagPruningAndJSONOverlay(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	now := time.Unix(1700000300, 0)

	if err := MarkReviewFlag("%11", ReviewSourceAuto, now); err != nil {
		t.Fatal(err)
	}
	if err := MarkReviewFlag("%99", ReviewSourceManual, now.Add(10*time.Second)); err != nil {
		t.Fatal(err)
	}

	// ReadReviewFlags with livePanes prunes dead pane %99.
	panes := []Pane{
		{PaneID: "%11", Agent: "Claude Code", Status: "idle", Loc: "dev:0.0"},
		{PaneID: "%12", Agent: "Codex", Status: "idle", Loc: "dev:0.1"},
	}
	ApplyReviewFlags(panes, map[string]bool{"%11": true, "%12": true})
	if !panes[0].NeedsReview || panes[0].ReviewSource != ReviewSourceAuto || panes[0].ReviewAt != now.Unix() {
		t.Fatalf("expected %%11 review flag overlaid, got %+v", panes[0])
	}
	if panes[1].NeedsReview || panes[1].ReviewSource != "" || panes[1].ReviewAt != 0 {
		t.Fatalf("expected %%12 unflagged, got %+v", panes[1])
	}
	if _, ok := ReadReviewFlag("%99"); ok {
		t.Fatalf("expected dead pane %%99 pruned by ReadReviewFlags")
	}

	// Verify JSON serialization omits fields when false and emits them when true.
	raw, err := AgentsJSONBytesFromPanes(panes)
	if err != nil {
		t.Fatalf("AgentsJSONBytesFromPanes: %v", err)
	}
	var rows []map[string]any
	if err := json.Unmarshal(raw, &rows); err != nil {
		t.Fatalf("unmarshal json: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("expected 2 rows, got %d", len(rows))
	}
	if rows[0]["needs_review"] != true || rows[0]["review_source"] != ReviewSourceAuto {
		t.Fatalf("unexpected flagged row json: %+v", rows[0])
	}
	if _, exists := rows[1]["needs_review"]; exists {
		t.Fatalf("expected unflagged row to omit needs_review: %+v", rows[1])
	}

	// Verify state.ReapDeadPaneState also sweeps dead review-flags.
	if err := MarkReviewFlag("%77", ReviewSourceManual, now); err != nil {
		t.Fatal(err)
	}
	if removed := state.ReapDeadPaneState(map[string]bool{"%11": true}); removed == 0 {
		t.Fatalf("expected ReapDeadPaneState to remove %%77")
	}
	if _, ok := ReadReviewFlag("%77"); ok {
		t.Fatalf("expected %%77 removed by ReapDeadPaneState")
	}
}

func TestSAC005ReviewFlagAutoClearAndSnapshotInvalidation(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	origGather := gatherAgentsFn
	t.Cleanup(func() {
		gatherAgentsFn = origGather
		InvalidateAgentsSnapshot()
	})

	gathers := 0
	gatherAgentsFn = func() []Pane {
		gathers++
		panes := []Pane{
			{PaneID: "%10", Agent: "Claude Code", Status: "idle", Loc: "dev:0.0"},
			{PaneID: "%11", Agent: "Codex", Status: "idle", Loc: "dev:0.1"},
		}
		ApplyReviewFlags(panes, map[string]bool{"%10": true, "%11": true})
		return panes
	}

	readJSONMap := func(t *testing.T) map[string]map[string]any {
		t.Helper()
		b, err := CachedAgentsJSONBytes()
		if err != nil {
			t.Fatalf("CachedAgentsJSONBytes: %v", err)
		}
		var rows []map[string]any
		if err := json.Unmarshal(b, &rows); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		out := make(map[string]map[string]any, len(rows))
		for _, r := range rows {
			id, _ := r["pane_id"].(string)
			out[id] = r
		}
		return out
	}

	now := time.Unix(1700000500, 0)

	// 1. RefreshAgentsSnapshotWith runs post(panes) BEFORE marshaling c.body — including
	// re-entrant RecordTurnCompletion -> MarkReviewFlag -> InvalidateAgentsSnapshot without deadlock!
	refreshed := RefreshAgentsSnapshotWith(func(panes []Pane) {
		for i := range panes {
			if panes[i].PaneID == "%10" {
				if marked, err := RecordTurnCompletion("%10", false, false, 8.0, now); err == nil && marked {
					panes[i].NeedsReview = true
					panes[i].ReviewSource = ReviewSourceAuto
					panes[i].ReviewAt = now.Unix()
				}
			}
		}
	})
	if len(refreshed) != 2 || !refreshed[0].NeedsReview {
		t.Fatalf("expected post-mutated %%10 NeedsReview=true, got %+v", refreshed)
	}
	gathersAfterRefresh := gathers
	byID := readJSONMap(t)
	if gathers != gathersAfterRefresh {
		t.Fatalf("CachedAgentsJSONBytes missed fresh post-mutated snapshot (gathers %d -> %d)", gathersAfterRefresh, gathers)
	}
	if byID["%10"]["needs_review"] != true || byID["%10"]["review_source"] != ReviewSourceAuto {
		t.Fatalf("cached JSON missing post() review-flag mutation: %+v", byID["%10"])
	}

	// 2. AutoClearReviewFlag invalidates sharedSnapshot within the 1.5s TTL.
	if cleared, err := AutoClearReviewFlag("%10"); err != nil || !cleared {
		t.Fatalf("AutoClearReviewFlag(%%10) = (%v, %v), want (true, nil)", cleared, err)
	}
	byID = readJSONMap(t)
	if gathers == gathersAfterRefresh {
		t.Fatal("AutoClearReviewFlag did not invalidate sharedSnapshot")
	}
	if _, exists := byID["%10"]["needs_review"]; exists {
		t.Fatalf("expected %%10 needs_review cleared in fresh JSON, got %+v", byID["%10"])
	}

	// 3. MarkReviewFlag (manual), ClearReviewFlag, and ClearAllReviewFlags each invalidate sharedSnapshot.
	if err := MarkReviewFlag("%11", ReviewSourceManual, now); err != nil {
		t.Fatal(err)
	}
	byID = readJSONMap(t)
	if byID["%11"]["needs_review"] != true || byID["%11"]["review_source"] != ReviewSourceManual {
		t.Fatalf("MarkReviewFlag did not invalidate cached JSON: %+v", byID["%11"])
	}
	// AutoClearReviewFlag on manual is a no-op and does not clear or force reload.
	gathersBeforeNoop := gathers
	if cleared, err := AutoClearReviewFlag("%11"); err != nil || cleared {
		t.Fatalf("AutoClearReviewFlag on manual = (%v, %v), want (false, nil)", cleared, err)
	}
	byID = readJSONMap(t)
	if gathers != gathersBeforeNoop || byID["%11"]["needs_review"] != true {
		t.Fatalf("noop AutoClearReviewFlag invalidated cache unexpectedly: gathers %d->%d row=%+v", gathersBeforeNoop, gathers, byID["%11"])
	}

	if err := ClearReviewFlag("%11"); err != nil {
		t.Fatal(err)
	}
	byID = readJSONMap(t)
	if _, exists := byID["%11"]["needs_review"]; exists {
		t.Fatalf("ClearReviewFlag did not invalidate cached JSON: %+v", byID["%11"])
	}

	if err := MarkReviewFlag("%10", ReviewSourceAuto, now); err != nil {
		t.Fatal(err)
	}
	_ = readJSONMap(t)
	if err := ClearAllReviewFlags(); err != nil {
		t.Fatal(err)
	}
	byID = readJSONMap(t)
	if _, exists := byID["%10"]["needs_review"]; exists {
		t.Fatalf("ClearAllReviewFlags did not invalidate cached JSON: %+v", byID["%10"])
	}
}
