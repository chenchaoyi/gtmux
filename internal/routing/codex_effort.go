package routing

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/chenchaoyi/gtmux/internal/state"
)

// Interactive and exec parsers can ship different flags in the same binary.
// Probe the exact executable, never a shell command or an agent prompt.
func codexHelp(binary string, headless bool) string {
	if binary != "codex" {
		return ""
	}
	args := []string{"--help"}
	if headless {
		args = []string{"exec", "--help"}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, binary, args...)
	cmd.WaitDelay = 250 * time.Millisecond
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return string(out)
}

func nativeEffort(help string) bool {
	for _, line := range strings.Split(help, "\n") {
		f := strings.Fields(line)
		if len(f) > 0 && (f[0] == "--effort" || len(f) > 1 && strings.HasPrefix(f[0], "-") && strings.HasSuffix(f[0], ",") && f[1] == "--effort") {
			return true
		}
	}
	return false
}

// ExecEffortArgs keeps compatibility with clients released before exec --effort.
func ExecEffortArgs(effort string) ([]string, error) {
	legacy, err := EffortArgs("codex", effort)
	if err != nil || len(legacy) == 0 {
		return legacy, err
	}
	if nativeEffort(codexHelp("codex", true)) {
		return []string{"--effort", strings.ToLower(strings.TrimSpace(effort))}, nil
	}
	return legacy, nil
}

// Layer only an effort setting. Publish a complete file atomically and never
// replace a user file, including when two dispatches start simultaneously.
func effortProfile(effort string, prepare bool) (string, bool) {
	home := os.Getenv("CODEX_HOME")
	if home == "" {
		h := state.Home()
		if h == "" {
			return "", false
		}
		home = filepath.Join(h, ".codex")
	}
	if !filepath.IsAbs(home) {
		return "", false
	}
	name := "gtmux-effort-" + effort
	path := filepath.Join(home, name+".config.toml")
	body := fmt.Sprintf("model_reasoning_effort = %q\n", effort)
	matches := func() bool {
		info, err := os.Lstat(path)
		if err != nil || !info.Mode().IsRegular() || info.Size() != int64(len(body)) {
			return false
		}
		b, err := os.ReadFile(path)
		return err == nil && string(b) == body
	}
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		return name, matches()
	}
	if !prepare {
		return name, true
	}
	if state.MkdirAll(home, 0700) != nil {
		return "", false
	}
	f, err := state.CreateTemp(home, ".gtmux-effort-*")
	if err != nil {
		return "", false
	}
	defer os.Remove(f.Name())
	_, err = f.WriteString(body)
	if cerr := f.Close(); err != nil || cerr != nil {
		return "", false
	}
	if err = os.Link(f.Name(), path); err != nil && !os.IsExist(err) {
		return "", false
	}
	return name, matches()
}

func interactiveEffort(cmd string, p Profile, level string, prepare bool) ([]string, error) {
	key := AgentKey(cmd)
	legacy, err := EffortArgs(key, level)
	if err != nil || key != "codex" || len(legacy) == 0 {
		return legacy, err
	}
	fields := strings.Fields(cmd)
	if len(fields) == 0 {
		return legacy, nil
	}
	help := codexHelp(fields[0], false)
	if nativeEffort(help) {
		return []string{"--effort", level}, nil
	}
	if strings.Contains(help, "--profile <CONFIG_PROFILE_V2>") && p.ProviderProfile == "" && !hasProviderProfileFlag(key, cmd+" "+strings.Join(p.ExtraArgs, " ")) {
		if name, ok := effortProfile(level, prepare); ok {
			return []string{"--profile", name}, nil
		}
	}
	return legacy, nil
}
