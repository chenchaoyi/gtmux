// Package routing unifies model, reasoning-effort, and named-preset resolution
// across gtmux spawn, oneshot workers, HQ launch/gear-shift rotations, and
// knowledge dream runs. It is a leaf package: it imports only registry, limits,
// and config leaves so both internal/hq and internal/app can share one dialect
// and capability table without import cycles.
package routing

import (
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/chenchaoyi/gtmux/internal/agentclient"
	"github.com/chenchaoyi/gtmux/internal/agents"
)

// Profile describes one concrete agent launch recipe. All fields beyond Agent
// are optional; omitting Model preserves the underlying CLI's own primary model.
type Profile struct {
	Agent           string   `json:"agent,omitempty"`
	Model           string   `json:"model,omitempty"`
	Effort          string   `json:"effort,omitempty"`
	ProviderProfile string   `json:"provider_profile,omitempty"`
	ExtraArgs       []string `json:"extra_args,omitempty"`
}

// Capability declares what CLI tuning flags an agent supports natively.
type Capability struct {
	Key                     string   `json:"key"`
	SupportsModel           bool     `json:"supports_model"`
	Efforts                 []string `json:"efforts,omitempty"`
	SupportsProviderProfile bool     `json:"supports_provider_profile"`
	ExitInput               string   `json:"exit_input,omitempty"`
}

var capabilities = map[string]Capability{
	"claude": {
		Key:           "claude",
		SupportsModel: true,
		Efforts:       []string{"low", "medium", "high", "max"},
		ExitInput:     "/exit",
	},
	"codex": {
		Key:                     "codex",
		SupportsModel:           true,
		Efforts:                 []string{"minimal", "low", "medium", "high", "xhigh"},
		SupportsProviderProfile: true,
		ExitInput:               "/exit",
	},
	"agy": {
		Key:           "agy",
		SupportsModel: true,
		Efforts:       []string{"low", "medium", "high", "xhigh", "max"},
		ExitInput:     "/exit",
	},
	"kimi": {
		Key:                     "kimi",
		SupportsModel:           true,
		SupportsProviderProfile: true,
		ExitInput:               "/exit",
	},
	"opencode": {
		Key:           "opencode",
		SupportsModel: true,
	},
	"dsh": {
		Key:           "dsh",
		SupportsModel: false,
	},
}

// AgentKey normalizes an agent key, binary path, or interactive command string
// (for example "/opt/homebrew/bin/codex --model gpt-5") to a canonical key.
func AgentKey(cmd string) string {
	fields := strings.Fields(strings.TrimSpace(cmd))
	if len(fields) == 0 {
		return ""
	}
	// Skip leading KEY=VALUE env assignments when callers pass an env-prefixed command.
	first := ""
	for _, f := range fields {
		if strings.Contains(f, "=") && !strings.HasPrefix(f, "-") && !strings.HasPrefix(f, "/") {
			continue
		}
		first = strings.Trim(f, `"'`)
		break
	}
	if first == "" {
		first = strings.Trim(fields[0], `"'`)
	}
	base := strings.ToLower(filepath.Base(first))
	switch base {
	case "dsh", "deepseek-harness", "dst":
		return "dsh"
	case "antigravity", "agy":
		return "agy"
	case "cursor-agent", "cursor":
		return "cursor"
	}
	if m, ok := agents.For(base); ok {
		return m.Key
	}
	for _, m := range agents.All() {
		if len(m.Resume) > 0 && strings.EqualFold(filepath.Base(m.Resume[0]), base) {
			return m.Key
		}
		for _, d := range m.Detect {
			if strings.EqualFold(filepath.Base(d), base) {
				return m.Key
			}
		}
		for _, tc := range m.TerminalClients {
			if strings.EqualFold(filepath.Base(tc), base) {
				return m.Key
			}
		}
	}
	return base
}

// CapabilitiesFor returns the declared CLI tuning capabilities for an agent key
// or command string. Unknown agents default to model-only with no effort flag.
func CapabilitiesFor(agent string) Capability {
	key := AgentKey(agent)
	if c, ok := capabilities[key]; ok {
		return c
	}
	return Capability{Key: key, SupportsModel: key != ""}
}

// ExitInput returns the agent's clean interactive exit command used during
// process-level HQ gear-shift relaunches, or "" when unsupported.
func ExitInput(agent string) string {
	return CapabilitiesFor(agent).ExitInput
}

// ValidateEffort checks whether effort is supported by agent. An empty effort
// is always valid (means "use CLI default").
func ValidateEffort(agent, effort string) error {
	effort = strings.ToLower(strings.TrimSpace(effort))
	if effort == "" {
		return nil
	}
	cap := CapabilitiesFor(agent)
	if len(cap.Efforts) == 0 {
		return fmt.Errorf("agent %q does not support CLI --effort", cap.Key)
	}
	if !slices.Contains(cap.Efforts, effort) {
		return fmt.Errorf("unsupported --effort %q for %s (supported: %s)", effort, cap.Key, strings.Join(cap.Efforts, ", "))
	}
	return nil
}

// ValidateProfile validates model, effort, and provider profile compatibility
// against the target agent's declared capabilities.
func ValidateProfile(p Profile, explicitEffort bool) error {
	key := AgentKey(p.Agent)
	if key == "" {
		return fmt.Errorf("agent is required")
	}
	cap := CapabilitiesFor(key)
	if strings.TrimSpace(p.Model) != "" && !cap.SupportsModel {
		if key == "dsh" {
			return fmt.Errorf("DSH terminal launch does not accept --model; choose the model in dst")
		}
		return fmt.Errorf("agent %q does not support CLI --model", key)
	}
	if strings.TrimSpace(p.Effort) != "" && (explicitEffort || len(cap.Efforts) > 0) {
		if err := ValidateEffort(key, p.Effort); err != nil {
			return err
		}
	}
	if strings.TrimSpace(p.ProviderProfile) != "" && !cap.SupportsProviderProfile {
		return fmt.Errorf("agent %q does not support provider_profile %q", key, p.ProviderProfile)
	}
	return nil
}

// EffortArgs returns the portable dialect without running a CLI probe.
// Live Codex launches prefer a supported mode-specific argument.
func EffortArgs(agent, effort string) ([]string, error) {
	effort = strings.ToLower(strings.TrimSpace(effort))
	if effort == "" {
		return nil, nil
	}
	if err := ValidateEffort(agent, effort); err != nil {
		return nil, err
	}
	switch AgentKey(agent) {
	case "claude", "agy":
		return []string{"--effort", effort}, nil
	case "codex":
		return []string{"-c", "model_reasoning_effort=" + strconv.Quote(effort)}, nil
	default:
		return nil, fmt.Errorf("agent %q does not support CLI --effort", AgentKey(agent))
	}
}

// ModelArgs returns the native CLI argv tokens for setting model on an agent.
func ModelArgs(agent, model string) ([]string, error) {
	model = strings.TrimSpace(model)
	if model == "" {
		return nil, nil
	}
	cap := CapabilitiesFor(agent)
	if !cap.SupportsModel {
		if cap.Key == "dsh" {
			return nil, fmt.Errorf("DSH terminal launch does not accept --model; choose the model in dst")
		}
		return nil, fmt.Errorf("agent %q does not support CLI --model", cap.Key)
	}
	switch cap.Key {
	case "codex":
		return []string{"-m", model}, nil
	default:
		return []string{"--model", model}, nil
	}
}

// ProviderProfileArgs returns the native CLI argv tokens for a provider profile.
func ProviderProfileArgs(agent, name string) ([]string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, nil
	}
	cap := CapabilitiesFor(agent)
	if !cap.SupportsProviderProfile {
		return nil, fmt.Errorf("agent %q does not support provider_profile %q", cap.Key, name)
	}
	switch cap.Key {
	case "codex":
		return []string{"-p", name}, nil
	case "kimi":
		return []string{"--agent", name}, nil
	default:
		return nil, fmt.Errorf("agent %q does not support provider_profile %q", cap.Key, name)
	}
}

// BaseInteractiveCommand builds the interactive base command for an agent key
// or explicit command string, preserving DSH terminal client expansion.
func BaseInteractiveCommand(agent string) string {
	trimmed := strings.TrimSpace(agent)
	if trimmed == "" {
		return ""
	}
	cmd := agents.InteractiveCommand(trimmed)
	if manifest, ok := agents.For(trimmed); ok && len(manifest.TerminalClients) > 0 {
		if launch, ok := agentclient.Command(manifest.Key, manifest.TerminalClients[0], ""); ok {
			return launch
		}
	}
	return cmd
}

// ApplyLaunchCommand appends validated model, effort, provider profile, and
// extra_args tokens to an interactive launch command without duplicating flags
// already explicitly present in baseCmd.
func ApplyLaunchCommand(baseCmd string, p Profile) (string, error) {
	return launchCommand(baseCmd, p, true, true)
}

func launchCommand(baseCmd string, p Profile, prepare, probe bool) (string, error) {
	cmd := strings.TrimSpace(baseCmd)
	if cmd == "" {
		cmd = BaseInteractiveCommand(p.Agent)
	}
	if cmd == "" {
		return "", fmt.Errorf("empty agent launch command")
	}
	key := AgentKey(cmd)
	if p.Agent == "" {
		p.Agent = key
	}
	if err := ValidateProfile(p, p.Effort != ""); err != nil {
		return "", err
	}
	var extra []string
	if m := strings.TrimSpace(p.Model); m != "" && !hasModelFlag(cmd) {
		args, err := ModelArgs(key, m)
		if err != nil {
			return "", err
		}
		extra = append(extra, args...)
	}
	if e := strings.ToLower(strings.TrimSpace(p.Effort)); e != "" && !hasEffortFlag(cmd+" "+strings.Join(p.ExtraArgs, " ")) {
		args, err := EffortArgs(key, e)
		if probe && key == "codex" {
			args, err = interactiveEffort(cmd, p, e, prepare)
		}
		if err != nil {
			return "", err
		}
		extra = append(extra, args...)
	}
	if pp := strings.TrimSpace(p.ProviderProfile); pp != "" && !hasProviderProfileFlag(key, cmd) {
		args, err := ProviderProfileArgs(key, pp)
		if err != nil {
			return "", err
		}
		extra = append(extra, args...)
	}
	for _, raw := range p.ExtraArgs {
		if strings.TrimSpace(raw) != "" {
			extra = append(extra, raw)
		}
	}
	if len(extra) == 0 {
		return cmd, nil
	}
	quoted := make([]string, len(extra))
	for i, tok := range extra {
		quoted[i] = ShellQuote(tok)
	}
	return cmd + " " + strings.Join(quoted, " "), nil
}

// ShellQuote quotes a CLI argument safely for POSIX shells when it contains
// whitespace or shell metacharacters, leaving clean flag tokens readable.
func ShellQuote(s string) string {
	if s == "" {
		return "''"
	}
	if isShellSafe(s) {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func isShellSafe(s string) bool {
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		case r == '-' || r == '_' || r == '.' || r == '/' || r == ':' || r == '@' || r == '+' || r == '=':
		default:
			return false
		}
	}
	return true
}

func hasModelFlag(cmd string) bool {
	for _, f := range strings.Fields(cmd) {
		if f == "--model" || f == "-m" || strings.HasPrefix(f, "--model=") || strings.HasPrefix(f, "-m=") {
			return true
		}
	}
	return false
}

func hasEffortFlag(cmd string) bool {
	for _, f := range strings.Fields(cmd) {
		if f == "--effort" || strings.HasPrefix(f, "--effort=") || strings.Contains(f, "model_reasoning_effort=") {
			return true
		}
	}
	return false
}

func hasProviderProfileFlag(key, cmd string) bool {
	for _, f := range strings.Fields(cmd) {
		if key == "codex" && (f == "-p" || strings.HasPrefix(f, "-p=") || f == "--profile" || strings.HasPrefix(f, "--profile=")) {
			return true
		}
		if key == "kimi" && (f == "--agent" || strings.HasPrefix(f, "--agent=")) {
			return true
		}
	}
	return false
}
