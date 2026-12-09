package radar

import (
	"strconv"
	"strings"

	"github.com/chenchaoyi/gtmux/internal/agentclient"
	"github.com/chenchaoyi/gtmux/internal/agents"
	"github.com/chenchaoyi/gtmux/internal/tmux"
)

// LivePaneAgent describes the live process state observed for a single tmux pane.
// Restore settle uses this batched snapshot to verify whether an accepted resume
// command actually launched its expected agent binary instead of staying at a shell.
type LivePaneAgent struct {
	Pane      string
	Loc       string
	Command   string
	DriverKey string
}

// LivePaneAgents captures one batched tmux pane listing and one process snapshot,
// resolving the live agent driver key for every non-shell pane.
func LivePaneAgents() map[string]LivePaneAgent {
	raw, err := tmux.Run("list-panes", "-a", "-F",
		"#{pane_id}\t#{session_name}:#{window_index}.#{pane_index}\t#{pane_pid}\t#{pane_current_command}")
	if err != nil || strings.TrimSpace(raw) == "" {
		return nil
	}
	return livePaneAgentsFrom(raw, procSnapshot(), LoadProfiles())
}

// livePaneAgentsFrom is the pure, testable core of LivePaneAgents.
func livePaneAgentsFrom(raw string, procs map[int]procInfo, profiles []agentProfile) map[string]LivePaneAgent {
	children := make(map[int][]int, len(procs))
	for p, info := range procs {
		children[info.ppid] = append(children[info.ppid], p)
	}
	out := map[string]LivePaneAgent{}
	for _, line := range strings.Split(strings.TrimSpace(raw), "\n") {
		if line == "" {
			continue
		}
		f := strings.SplitN(line, "\t", 4)
		if len(f) != 4 || f[0] == "" || f[2] == "" {
			continue
		}
		paneID, loc, pidStr, fgCmd := f[0], f[1], f[2], strings.TrimSpace(f[3])
		key := ""
		if !IsShellCommand(fgCmd) {
			if a, ok := agentclient.ForPane(paneID); ok && a.Agent != "" {
				if k := agents.KeyForLabel(a.Agent); k != "" {
					key = k
				} else {
					key = strings.ToLower(strings.TrimSpace(a.Agent))
				}
			}
			if key == "" {
				if pid, err := strconv.Atoi(strings.TrimSpace(pidStr)); err == nil && pid > 0 {
					key = driverKeyFromSubtreeIndexed(pid, procs, children, profiles)
				}
			}
			if key == "" {
				key = driverKeyFromCommand(fgCmd, profiles)
			}
		}
		out[paneID] = LivePaneAgent{
			Pane:      paneID,
			Loc:       loc,
			Command:   fgCmd,
			DriverKey: key,
		}
	}
	return out
}

// managedCodexFrontendCommand reports whether a process command line is an
// interactive `gtmux codex` wrapper (argv0 basename == "gtmux" and argv1 == "codex").
func managedCodexFrontendCommand(command string) bool {
	fields := strings.Fields(command)
	if len(fields) < 2 {
		return false
	}
	base := fields[0]
	if i := strings.LastIndexByte(base, '/'); i >= 0 {
		base = base[i+1:]
	}
	return base == "gtmux" && fields[1] == "codex"
}

// AgentDriverKey resolves a pane's driver key ("claude"/"codex"/…) — the identity
// the dispatch layer keys hook-equipped off (and thus whether the receipt-backed
// verification applies to a send). It deliberately does NOT trust
// pane_current_command: Claude Code renames its process to its VERSION there (e.g.
// "2.1.220") and several agents run as bare "node", so the foreground command name
// misses the real agent. Instead it walks the pane's process subtree exactly like
// GatherAgents does — the same path that lets the radar identify these panes at all.
// Returns "" when no known agent runs under the pane (a plain shell, or ps failed).
func AgentDriverKey(paneID string) string {
	if paneID == "" {
		return ""
	}
	if a, ok := agentclient.ForPane(paneID); ok {
		return a.Agent
	}
	if agentclient.CandidatePane(paneID) {
		return "dsh" // the transport refuses input until the actual binding is verified
	}
	profiles := LoadProfiles()
	pidStr := strings.TrimSpace(tmux.Display(paneID, "#{pane_pid}"))
	if pid, err := strconv.Atoi(pidStr); err == nil {
		if key := driverKeyFromSubtree(pid, procSnapshot(), profiles); key != "" {
			return key
		}
	}
	cmd := strings.TrimSpace(tmux.Display(paneID, "#{pane_current_command}"))
	return driverKeyFromCommand(cmd, profiles)
}

// driverKeyFromCommand resolves an agent driver key directly from a foreground command
// name (including version-named native Claude Code binaries such as "2.1.220").
func driverKeyFromCommand(cmd string, profiles []agentProfile) string {
	if cmd == "" {
		return ""
	}
	name, live := cmdIsLiveAgent(cmd, profiles)
	if !live || name == "" {
		return ""
	}
	for i := range profiles {
		if profiles[i].Name == name && len(profiles[i].Commands) > 0 {
			return profiles[i].Commands[0]
		}
	}
	return ""
}

// driverKeyFromSubtree is the pure core of AgentDriverKey: it walks pid's subtree in
// procs for a known agent and maps the profile's display name back to its driver key
// (the profile's first command). "" when nothing under pid is a known agent.
func driverKeyFromSubtree(pid int, procs map[int]procInfo, profiles []agentProfile) string {
	children := map[int][]int{}
	for p, info := range procs {
		children[info.ppid] = append(children[info.ppid], p)
	}
	return driverKeyFromSubtreeIndexed(pid, procs, children, profiles)
}

func driverKeyFromSubtreeIndexed(pid int, procs map[int]procInfo, children map[int][]int, profiles []agentProfile) string {
	name := agentInSubtree(pid, procs, children, profiles)
	if name == "" {
		if subtreeHasManagedCodex(pid, procs, children) {
			return "codex"
		}
		return ""
	}
	for i := range profiles {
		if profiles[i].Name == name && len(profiles[i].Commands) > 0 {
			return profiles[i].Commands[0]
		}
	}
	return ""
}

func subtreeHasManagedCodex(panePid int, procs map[int]procInfo, children map[int][]int) bool {
	seen := map[int]bool{}
	queue := []int{panePid}
	for len(queue) > 0 {
		pid := queue[0]
		queue = queue[1:]
		if seen[pid] {
			continue
		}
		seen[pid] = true
		if info, ok := procs[pid]; ok && managedCodexFrontendCommand(info.command) {
			return true
		}
		queue = append(queue, children[pid]...)
	}
	return false
}
