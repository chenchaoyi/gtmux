package radar

import (
	"path/filepath"
	"strings"

	"github.com/chenchaoyi/gtmux/internal/agents"
	"github.com/chenchaoyi/gtmux/internal/dispatch"
)

// canonicalAgentKey normalizes either a manifest key/alias ("claude", "agy") or a
// radar display label ("Claude Code", "Antigravity") to its canonical agent key.
func canonicalAgentKey(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if m, ok := agents.For(strings.ToLower(s)); ok {
		return m.Key
	}
	if k := agents.KeyForLabel(s); k != "" {
		return k
	}
	return strings.ToLower(s)
}

func normPath(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	if real, err := filepath.EvalSymlinks(p); err == nil {
		p = real
	}
	return filepath.Clean(p)
}

func sameOrSubdir(root, child string) bool {
	r, c := normPath(root), normPath(child)
	if r == "" || c == "" {
		return true
	}
	if r == c {
		return true
	}
	return strings.HasPrefix(c, r+string(filepath.Separator))
}

// TaskMatchesPane reports whether a live radar pane still belongs to a dispatch ledger
// task. tmux recycles pane IDs (%7, %18, ...) after server restarts, so matching on
// PaneID alone resurrects months-old tasks onto unrelated live panes (including HQ).
func TaskMatchesPane(t dispatch.Task, p Pane) bool {
	if t.Pane == "" || p.PaneID != t.Pane {
		return false
	}
	if p.role == "supervisor" {
		return false
	}
	if ta, pa := canonicalAgentKey(t.Agent), canonicalAgentKey(p.Agent); ta != "" && pa != "" && ta != pa {
		return false
	}
	paneSess := p.session
	if paneSess == "" && p.Loc != "" {
		if i := strings.IndexByte(p.Loc, ':'); i > 0 {
			paneSess = p.Loc[:i]
		}
	}
	if t.Session != "" && paneSess != "" && t.Session != paneSess {
		return false
	}
	if t.Worktree != "" && p.cwd != "" && !sameOrSubdir(t.Worktree, p.cwd) {
		return false
	}
	return true
}

// PaneSnapshotForTaskJoin constructs a Pane with identity fields populated for unit tests
// outside package radar.
func PaneSnapshotForTaskJoin(paneID, status, agent, session, cwd, role string) Pane {
	return Pane{
		PaneID:  paneID,
		Status:  status,
		Agent:   agent,
		session: session,
		cwd:     cwd,
		role:    role,
	}
}
