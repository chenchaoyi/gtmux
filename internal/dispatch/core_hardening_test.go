package dispatch

import "testing"

// CQH-005: TasksByPane and IndexTasksByPane load and index live-epoch tasks once
// in O(Tasks) and match TaskForPane for every pane.
func TestCQH005TasksByPaneMatchesTaskForPaneAcrossEpochs(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	prevEpoch := PaneEpoch
	t.Cleanup(func() { PaneEpoch = prevEpoch })
	PaneEpoch = func() int64 { return 500 }

	entries := []Task{
		{ID: "t-old-epoch", Pane: "%1", Goal: "stale server task", CreatedAt: 400},
		{ID: "t-p1-v1", Pane: "%1", Goal: "first live task", CreatedAt: 600},
		{ID: "t-p1-v2", Pane: "%1", Goal: "newest live task", CreatedAt: 700},
		{ID: "t-p2", Pane: "%2", Goal: "pane two task", CreatedAt: 650},
		{ID: "t-no-pane", Pane: "", Goal: "orphan", CreatedAt: 800},
	}
	for _, task := range entries {
		if err := AddTask(task); err != nil {
			t.Fatalf("AddTask(%s): %v", task.ID, err)
		}
	}

	byPane := TasksByPane()
	if len(byPane) != 2 {
		t.Fatalf("TasksByPane len = %d, want 2: %+v", len(byPane), byPane)
	}
	if byPane["%1"].ID != "t-p1-v2" {
		t.Fatalf("byPane[%%1] = %+v, want t-p1-v2", byPane["%1"])
	}
	if byPane["%2"].ID != "t-p2" {
		t.Fatalf("byPane[%%2] = %+v, want t-p2", byPane["%2"])
	}

	for _, pane := range []string{"%1", "%2", "%3"} {
		want, wantOK := TaskForPane(pane)
		got, gotOK := byPane[pane]
		if gotOK != wantOK || got.ID != want.ID {
			t.Fatalf("pane %s mismatch: byPane=(%v,%s) TaskForPane=(%v,%s)", pane, gotOK, got.ID, wantOK, want.ID)
		}
	}
}
