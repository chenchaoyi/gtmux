package hq

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/chenchaoyi/gtmux/internal/routing"
	"github.com/chenchaoyi/gtmux/internal/state"
)

// hqGearConfig stores HQ's remembered default cruise gear inside the HQ home
// alongside .gtmux-hq-agent.
type hqGearConfig struct {
	Preset  string          `json:"preset,omitempty"`
	Profile routing.Profile `json:"profile"`
}

// hqGearState tracks HQ's live active gear versus its default cruise gear so a
// --temporary gear-shift rotation can auto-revert on the next routine rotation.
type hqGearState struct {
	ActivePreset  string          `json:"active_preset,omitempty"`
	Active        routing.Profile `json:"active"`
	DefaultPreset string          `json:"default_preset,omitempty"`
	Default       routing.Profile `json:"default"`
	Temporary     bool            `json:"temporary,omitempty"`
	Reason        string          `json:"reason,omitempty"`
	UpdatedAt     int64           `json:"updated_at,omitempty"`
}

// RotationOptions customizes `gtmux hq --rotate`. Leaving all gear fields empty
// runs a context-only rotation (or auto-reverts an active --temporary override).
type RotationOptions struct {
	Preset       string
	Agent        string
	Model        string
	Effort       string
	Temporary    bool
	ResetDefault bool
	SelfHeal     bool
	Reason       string
}

func (o RotationOptions) hasGearFlags() bool {
	return strings.TrimSpace(o.Preset) != "" ||
		strings.TrimSpace(o.Agent) != "" ||
		strings.TrimSpace(o.Model) != "" ||
		strings.TrimSpace(o.Effort) != ""
}

func hqGearConfigPath() string { return filepath.Join(state.HQHome(), ".gtmux-hq-gear.json") }
func hqGearStatePath() string  { return state.WorkflowPath("hqwake", "hq-gear-state.json") }

func readHQGearConfig() (hqGearConfig, bool) {
	b, err := os.ReadFile(hqGearConfigPath())
	if err != nil {
		return hqGearConfig{}, false
	}
	var cfg hqGearConfig
	if json.Unmarshal(b, &cfg) != nil {
		return hqGearConfig{}, false
	}
	return cfg, true
}

func writeHQGearConfig(cfg hqGearConfig) error {
	b, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return state.WriteFile(hqGearConfigPath(), append(b, '\n'), 0o644)
}

func readHQGearState() (hqGearState, bool) {
	b, err := os.ReadFile(hqGearStatePath())
	if err != nil {
		return hqGearState{}, false
	}
	var st hqGearState
	if json.Unmarshal(b, &st) != nil {
		return hqGearState{}, false
	}
	return st, true
}

func writeHQGearState(st hqGearState) error {
	b, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	return state.WriteFile(hqGearStatePath(), append(b, '\n'), 0o644)
}

// resolveHQLaunchCommand resolves HQ's full launch command (base agent + cruise
// or explicit model/effort/preset tuning) and persists the default cruise gear
// when explicit flags are supplied.
func resolveHQLaunchCommand(flagAgent, flagPreset, flagModel, flagEffort string) (string, routing.Profile, string, error) {
	cfg := routing.LoadConfig().HQ
	saved, hasSaved := readHQGearConfig()

	effectiveFlagAgent := strings.TrimSpace(flagAgent)
	if effectiveFlagAgent == "" && strings.TrimSpace(cfg.Agent) != "" && readHQAgentChoice() == "" {
		effectiveFlagAgent = strings.TrimSpace(cfg.Agent)
	}
	baseAgent := resolveHQLaunchAgent(effectiveFlagAgent)

	preset := strings.TrimSpace(flagPreset)
	model := strings.TrimSpace(flagModel)
	effort := strings.TrimSpace(flagEffort)
	providerProfile := strings.TrimSpace(cfg.ProviderProfile)
	extraArgs := append([]string(nil), cfg.ExtraArgs...)

	explicitGear := preset != "" || model != "" || effort != ""
	if !explicitGear {
		if hasSaved {
			if saved.Preset != "" {
				preset = saved.Preset
			}
			if saved.Profile.Model != "" {
				model = saved.Profile.Model
			}
			if saved.Profile.Effort != "" {
				effort = saved.Profile.Effort
			}
			if saved.Profile.ProviderProfile != "" {
				providerProfile = saved.Profile.ProviderProfile
			}
			if len(saved.Profile.ExtraArgs) > 0 {
				extraArgs = append([]string(nil), saved.Profile.ExtraArgs...)
			}
		}
		if preset == "" && strings.TrimSpace(cfg.Preset) != "" {
			preset = strings.TrimSpace(cfg.Preset)
		}
		if model == "" && strings.TrimSpace(cfg.Model) != "" {
			model = strings.TrimSpace(cfg.Model)
		}
		if effort == "" && strings.TrimSpace(cfg.Effort) != "" {
			effort = strings.TrimSpace(cfg.Effort)
		}
	}
	// Default HQ launch uses the built-in zero-config cruise preset (primary model
	// with balanced routine effort, stepping down under tight quota) unless the
	// user explicitly opted out with effort="default"/"none" in config.json.
	if preset == "" && effort == "" {
		preset = "cruise"
	}
	if strings.EqualFold(effort, "default") || strings.EqualFold(effort, "none") {
		effort = ""
		preset = ""
	}

	req := routing.Request{
		For:             "hq",
		Preset:          preset,
		Agent:           baseAgent,
		Model:           model,
		Effort:          effort,
		ProviderProfile: providerProfile,
		ExtraArgs:       extraArgs,
		DefaultAgent:    baseAgent,
	}
	res, err := routing.ResolveLive(req)
	if err != nil {
		return "", routing.Profile{}, "", err
	}
	rawCmd := hqLaunchOptions(baseAgent)
	fullCmd, err := routing.ApplyLaunchCommand(rawCmd, res.Profile)
	if err != nil {
		return "", routing.Profile{}, "", err
	}
	if explicitGear {
		_ = writeHQGearConfig(hqGearConfig{Preset: res.Preset, Profile: res.Profile})
	}
	_ = writeHQGearState(hqGearState{
		ActivePreset:  res.Preset,
		Active:        res.Profile,
		DefaultPreset: res.Preset,
		Default:       res.Profile,
		Temporary:     false,
		UpdatedAt:     time.Now().Unix(),
	})
	return fullCmd, res.Profile, res.Preset, nil
}

func resolveHQDefaultCruise(currentAgent string) (routing.Profile, string, string, error) {
	saved, hasSaved := readHQGearConfig()
	cfg := routing.LoadConfig().HQ
	preset := "cruise"
	model := ""
	effort := ""
	agent := currentAgent
	providerProfile := strings.TrimSpace(cfg.ProviderProfile)
	extraArgs := append([]string(nil), cfg.ExtraArgs...)

	if hasSaved {
		if saved.Profile.Agent != "" {
			agent = saved.Profile.Agent
		}
		if saved.Preset != "" {
			preset = saved.Preset
		}
		model = saved.Profile.Model
		effort = saved.Profile.Effort
		if saved.Profile.ProviderProfile != "" {
			providerProfile = saved.Profile.ProviderProfile
		}
		if len(saved.Profile.ExtraArgs) > 0 {
			extraArgs = append([]string(nil), saved.Profile.ExtraArgs...)
		}
	} else {
		if strings.TrimSpace(cfg.Agent) != "" {
			agent = strings.TrimSpace(cfg.Agent)
		}
		if strings.TrimSpace(cfg.Preset) != "" {
			preset = strings.TrimSpace(cfg.Preset)
		}
		if strings.TrimSpace(cfg.Model) != "" {
			model = strings.TrimSpace(cfg.Model)
		}
		if strings.TrimSpace(cfg.Effort) != "" {
			effort = strings.TrimSpace(cfg.Effort)
		}
	}
	if strings.EqualFold(effort, "default") || strings.EqualFold(effort, "none") {
		effort = ""
		preset = ""
	}
	if strings.TrimSpace(agent) == "" {
		agent = currentAgent
	}
	res, err := routing.ResolveLive(routing.Request{
		For:             "hq",
		Preset:          preset,
		Agent:           agent,
		Model:           model,
		Effort:          effort,
		ProviderProfile: providerProfile,
		ExtraArgs:       extraArgs,
		DefaultAgent:    currentAgent,
	})
	if err != nil {
		return routing.Profile{}, "", "", err
	}
	fullCmd, err := routing.ApplyLaunchCommand(hqLaunchOptions(res.Profile.Agent), res.Profile)
	if err != nil {
		return routing.Profile{}, "", "", err
	}
	return res.Profile, res.Preset, fullCmd, nil
}

func commitHQGearAfterRotation(r rotationRequest, now int64) {
	if r.Mode != rotationModeRelaunch {
		return
	}
	prev, hasPrev := readHQGearState()
	defProfile := prev.Default
	defPreset := prev.DefaultPreset
	if !hasPrev || defProfile.Agent == "" {
		if p, pr, _, err := resolveHQDefaultCruise(r.Agent); err == nil {
			defProfile, defPreset = p, pr
		}
	}
	targetProfile := routing.Profile{
		Agent:           r.effectiveTargetAgent(),
		Model:           r.TargetModel,
		Effort:          r.TargetEffort,
		ProviderProfile: r.TargetProviderProfile,
	}
	if !r.Temporary {
		defProfile = targetProfile
		defPreset = r.TargetPreset
		_ = writeHQGearConfig(hqGearConfig{Preset: r.TargetPreset, Profile: targetProfile})
		if targetProfile.Agent != "" {
			_ = writeHQAgentChoice(targetProfile.Agent)
		}
	}
	_ = writeHQGearState(hqGearState{
		ActivePreset:  r.TargetPreset,
		Active:        targetProfile,
		DefaultPreset: defPreset,
		Default:       defProfile,
		Temporary:     r.Temporary,
		Reason:        r.Reason,
		UpdatedAt:     now,
	})
}
