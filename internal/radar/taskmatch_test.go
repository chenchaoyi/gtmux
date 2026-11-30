package radar

import (
	"testing"

	"github.com/chenchaoyi/gtmux/internal/dispatch"
)

func TestTaskMatchesPaneRejectsReusedSupervisorAgentSessionAndWorktree(t *testing.T) {
	// Matching worker pane succeeds (display label "Codex" matches key "codex").
	worker := PaneSnapshotForTaskJoin("%45", "idle", "Codex", "fix-auth", "/repo/wt-auth/sub", "")
	good := dispatch.Task{ID: "t1", Pane: "%45", Agent: "codex", Session: "fix-auth", Worktree: "/repo/wt-auth"}
	if !TaskMatchesPane(good, worker) {
		t.Fatal("matching worker pane should match task")
	}

	// Reused by HQ supervisor pane (even if pane ID matches).
	hqPane := PaneSnapshotForTaskJoin("%18", "idle", "Antigravity", "Gtmux HQ", "/Users/u/.config/gtmux/hq", "supervisor")
	oldHQCollision := dispatch.Task{ID: "%18", Pane: "%18", Agent: "codex"}
	if TaskMatchesPane(oldHQCollision, hqPane) {
		t.Fatal("supervisor pane must never match a historical task")
	}
	// Even if task agent was empty, supervisor role still refuses.
	if TaskMatchesPane(dispatch.Task{ID: "%18", Pane: "%18"}, hqPane) {
		t.Fatal("supervisor pane must never match even when task agent is empty")
	}

	// Reused by a different agent (old claude %7 vs live agy %7).
	agyPane := PaneSnapshotForTaskJoin("%7", "idle", "Antigravity", "site", "/repo/site", "")
	oldClaude := dispatch.Task{ID: "%7", Pane: "%7", Agent: "claude"}
	if TaskMatchesPane(oldClaude, agyPane) {
		t.Fatal("reused pane running a different agent must not match")
	}

	// Reused by a different tmux session.
	otherSess := PaneSnapshotForTaskJoin("%45", "idle", "Codex", "other-session", "/repo/wt-auth", "")
	if TaskMatchesPane(good, otherSess) {
		t.Fatal("reused pane in a different session must not match")
	}

	// Reused in an unrelated worktree/cwd.
	otherCwd := PaneSnapshotForTaskJoin("%45", "idle", "Codex", "fix-auth", "/repo/other", "")
	if TaskMatchesPane(good, otherCwd) {
		t.Fatal("reused pane in an unrelated directory must not match")
	}
}
