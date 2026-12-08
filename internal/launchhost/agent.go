package launchhost

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// AgentProcess is private hook-to-worker process evidence, separate from the
// display-only launch host. Backend liveness never establishes frontend control.
type AgentProcess struct {
	PID          int    `json:"pid"`
	Comm         string `json:"comm"`
	Start        string `json:"start"`
	ObservedAt   int64  `json:"observed_at"`
	ObservedAtNS int64  `json:"observed_at_ns,omitempty"`
}

// ObserveAgent captures the nearest recognized agent before a hook is detached.
// It uses the same metadata reader, bounds and chain revalidation as host capture,
// but does not require a recognizable host application.
func ObserveAgent(commands []string) AgentProcess {
	ctx, cancel := context.WithTimeout(context.Background(), budget)
	defer cancel()
	i := inspector{read: func(pid int) (process, bool) { return readProcess(ctx, pid) }}
	observedAt := time.Now()
	p := i.agent(os.Getppid(), commands, observedAt.Unix())
	if p.PID > 1 {
		p.ObservedAtNS = observedAt.UnixNano()
	}
	return p
}

func (i inspector) agent(pid int, commands []string, now int64) AgentProcess {
	var chain []process
	seen := map[int]bool{}
	for range maxDepth {
		if pid <= 1 || seen[pid] {
			return AgentProcess{}
		}
		seen[pid] = true
		p, ok := i.read(pid)
		if !ok || p.PID != pid || p.Start == "" || p.Parent == pid {
			return AgentProcess{}
		}
		chain = append(chain, p)
		name := strings.TrimPrefix(filepath.Base(p.Command), "-")
		recognized := false
		for _, c := range commands {
			if name == c {
				recognized = true
				break
			}
		}
		if recognized {
			for _, old := range chain {
				fresh, ok := i.read(old.PID)
				if !ok || fresh != old {
					return AgentProcess{}
				}
			}
			return AgentProcess{PID: p.PID, Comm: name, Start: p.Start, ObservedAt: now}
		}
		if !shell(name) {
			return AgentProcess{}
		}
		pid = p.Parent
	}
	return AgentProcess{}
}

var agentProcessRead = readProcess
var agentProcessesRead = readProcesses

// ReadAgent reads one current process incarnation, without arguments or a scan.
func ReadAgent(pid int) (AgentProcess, bool) {
	return ReadAgentContext(context.Background(), pid)
}

// ReadAgents reads multiple current process incarnations in a single bounded ps
// invocation, returning only PIDs whose metadata parsed cleanly. Zero PIDs
// perform zero subprocesses.
func ReadAgents(pids []int) map[int]AgentProcess {
	if len(pids) == 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), budget)
	defer cancel()
	read := agentProcessesRead
	done := make(chan map[int]process, 1)
	go func() { done <- read(ctx, pids) }()
	var procs map[int]process
	select {
	case <-ctx.Done():
		return nil
	case procs = <-done:
	}
	if ctx.Err() != nil || len(procs) == 0 {
		return nil
	}
	now := time.Now().Unix()
	out := make(map[int]AgentProcess, len(procs))
	for pid, p := range procs {
		out[pid] = AgentProcess{PID: p.PID, Comm: filepath.Base(p.Command), Start: p.Start, ObservedAt: now}
	}
	return out
}

// ReadAgentContext never grants a process read a new budget past its caller's
// startup deadline. Legacy readers retain the same per-read bound.
func ReadAgentContext(parent context.Context, pid int) (AgentProcess, bool) {
	ctx, cancel := context.WithTimeout(parent, budget)
	defer cancel()
	if ctx.Err() != nil {
		return AgentProcess{}, false
	}
	read := agentProcessRead
	type result struct {
		p  process
		ok bool
	}
	done := make(chan result, 1)
	// The worker owns the reader's output until it settles. Cancellation does
	// not require waiting for an uninterruptible child process to exit.
	go func() { p, ok := read(ctx, pid); done <- result{p, ok} }()
	var p process
	var ok bool
	select {
	case <-ctx.Done():
		return AgentProcess{}, false
	case r := <-done:
		p, ok = r.p, r.ok
	}
	if ctx.Err() != nil || !ok {
		return AgentProcess{}, false
	}
	return AgentProcess{PID: p.PID, Comm: filepath.Base(p.Command), Start: p.Start, ObservedAt: time.Now().Unix()}, true
}

func EncodeAgent(p AgentProcess) string {
	if !validAgent(p) {
		return ""
	}
	b, _ := json.Marshal(p)
	return string(b)
}
func DecodeAgent(raw string, now int64) AgentProcess {
	var p AgentProcess
	if len(raw) > 512 || json.Unmarshal([]byte(raw), &p) != nil || !validAgent(p) || p.ObservedAt > now+2 || now-p.ObservedAt > 60 {
		return AgentProcess{}
	}
	return p
}
func validAgent(p AgentProcess) bool {
	return p.PID > 1 && validName(p.Comm, "process") && p.ObservedAt > 0 && len(p.Start) > 0 && len(p.Start) < 64 &&
		!strings.ContainsAny(p.Start, "\r\n\x00") &&
		(p.ObservedAtNS == 0 || time.Unix(0, p.ObservedAtNS).Unix() == p.ObservedAt)
}
