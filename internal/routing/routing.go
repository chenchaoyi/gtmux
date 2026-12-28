package routing

import (
	"fmt"
	"os/exec"
	"sort"
	"strings"
	"time"

	"github.com/chenchaoyi/gtmux/internal/agents"
	"github.com/chenchaoyi/gtmux/internal/limits"
	"github.com/chenchaoyi/gtmux/internal/toolpath"
	"github.com/chenchaoyi/gtmux/internal/usercfg"
)

// DefaultQuotaWarnPct is the window usage percentage at or above which an
// agent's subscription quota is treated as tight for candidate fallback and
// effort step-down.
const DefaultQuotaWarnPct = 85

// Quota states emitted by Resolve and QuotaStatus.
const (
	QuotaHealthy   = "healthy"
	QuotaTight     = "tight"
	QuotaExhausted = "exhausted"
	QuotaUnknown   = "unknown"
)

// PresetConfig defines one named routing preset (built-in or user-configured).
// Candidates are evaluated in priority order; omitting Model keeps each CLI's
// own primary model so zero-config presets never hardcode stale model versions.
type PresetConfig struct {
	Name           string    `json:"name,omitempty"`
	Description    string    `json:"description,omitempty"`
	Effort         string    `json:"effort,omitempty"`
	FallbackEffort string    `json:"fallbackEffort,omitempty"`
	Candidates     []Profile `json:"candidates,omitempty"`
	Builtin        bool      `json:"builtin,omitempty"`
}

// HQConfig configures HQ's optional default cruise gear in config.json.
type HQConfig struct {
	Preset          string   `json:"preset,omitempty"`
	Agent           string   `json:"agent,omitempty"`
	Model           string   `json:"model,omitempty"`
	Effort          string   `json:"effort,omitempty"`
	ProviderProfile string   `json:"provider_profile,omitempty"`
	ExtraArgs       []string `json:"extra_args,omitempty"`
}

// Config is the optional "routing" section of ~/.config/gtmux/config.json.
type Config struct {
	QuotaWarnPct int                     `json:"quotaWarnPct,omitempty"`
	HQ           HQConfig                `json:"hq,omitempty"`
	Presets      map[string]PresetConfig `json:"presets,omitempty"`
}

// Request asks Resolve for an execution profile and launch recipe.
type Request struct {
	For             string   `json:"for,omitempty"` // "spawn" (default) | "hq"
	Preset          string   `json:"preset,omitempty"`
	Agent           string   `json:"agent,omitempty"`
	Model           string   `json:"model,omitempty"`
	Effort          string   `json:"effort,omitempty"`
	ProviderProfile string   `json:"provider_profile,omitempty"`
	ExtraArgs       []string `json:"extra_args,omitempty"`
	DefaultAgent    string   `json:"default_agent,omitempty"`
}

// Env supplies live dependencies to Resolve so tests stay deterministic.
type Env struct {
	probeCLI  bool
	Config    Config
	Limits    limits.Report
	HasLimits bool
	LookPath  func(string) (string, error)
}

// Result is the transparent, auditable outcome of Resolve.
type Result struct {
	Preset        string   `json:"preset,omitempty"`
	Profile       Profile  `json:"profile"`
	LaunchCmd     string   `json:"launch_cmd,omitempty"`
	QuotaState    string   `json:"quota_state"`
	QuotaPct      int      `json:"quota_pct,omitempty"`
	QuotaDetail   string   `json:"quota_detail,omitempty"`
	QuotaFallback bool     `json:"quota_fallback,omitempty"`
	FallbackFrom  string   `json:"fallback_from,omitempty"`
	Reason        string   `json:"reason,omitempty"`
	Notes         []string `json:"notes,omitempty"`
}

var defaultAgentOrder = []string{"claude", "codex", "agy", "kimi", "opencode"}

// BuiltinPresets returns the zero-config presets shipped with gtmux.
func BuiltinPresets() map[string]PresetConfig {
	return map[string]PresetConfig{
		"cruise": {
			Name:           "cruise",
			Description:    "HQ routine patrol and triage: primary model with balanced effort, stepping down under tight quota",
			Effort:         "medium",
			FallbackEffort: "low",
			Builtin:        true,
		},
		"fast": {
			Name:        "fast",
			Description: "Quick lookups, docs, lightweight checks, and mechanical edits",
			Effort:      "low",
			Builtin:     true,
		},
		"standard": {
			Name:           "standard",
			Description:    "Everyday feature implementation, bug fixes, and test work",
			Effort:         "medium",
			FallbackEffort: "low",
			Builtin:        true,
		},
		"deep": {
			Name:           "deep",
			Description:    "Architecture design, hard debugging, cross-repo arbitration, and independent verification",
			Effort:         "high",
			FallbackEffort: "medium",
			Builtin:        true,
		},
	}
}

// LoadConfig reads the optional "routing" section from ~/.config/gtmux/config.json.
// Missing or unreadable config yields zero-config defaults.
func LoadConfig() Config {
	var doc struct {
		Routing Config `json:"routing"`
	}
	_ = usercfg.Load(&doc)
	return doc.Routing
}

func (c Config) warnPct() int {
	if c.QuotaWarnPct > 0 && c.QuotaWarnPct <= 100 {
		return c.QuotaWarnPct
	}
	return DefaultQuotaWarnPct
}

// EffectivePresets merges built-in presets with user overrides and custom
// presets from config.json in deterministic display order.
func EffectivePresets(cfg Config) []PresetConfig {
	merged := BuiltinPresets()
	for rawName, userP := range cfg.Presets {
		name := strings.ToLower(strings.TrimSpace(rawName))
		if name == "" {
			continue
		}
		base, exists := merged[name]
		if !exists {
			base = PresetConfig{Name: name}
		}
		if userP.Description != "" {
			base.Description = userP.Description
		}
		if userP.Effort != "" {
			base.Effort = strings.ToLower(strings.TrimSpace(userP.Effort))
		}
		if userP.FallbackEffort != "" {
			base.FallbackEffort = strings.ToLower(strings.TrimSpace(userP.FallbackEffort))
		}
		if len(userP.Candidates) > 0 {
			base.Candidates = append([]Profile(nil), userP.Candidates...)
		}
		merged[name] = base
	}
	order := []string{"cruise", "fast", "standard", "deep"}
	var extra []string
	for k := range merged {
		if k != "cruise" && k != "fast" && k != "standard" && k != "deep" {
			extra = append(extra, k)
		}
	}
	sort.Strings(extra)
	out := make([]PresetConfig, 0, len(merged))
	for _, k := range append(order, extra...) {
		if p, ok := merged[k]; ok {
			p.Name = k
			out = append(out, p)
		}
	}
	return out
}

func lookupPreset(cfg Config, name string) (PresetConfig, bool) {
	want := strings.ToLower(strings.TrimSpace(name))
	for _, p := range EffectivePresets(cfg) {
		if p.Name == want {
			return p, true
		}
	}
	return PresetConfig{}, false
}

// QuotaStatus summarizes an agent's live subscription pressure from a cached
// limits.Report. Stale windows are ignored so expired readings never force a
// bogus fallback.
func QuotaStatus(rep limits.Report, agent string, warnPct int) (string, int, string) {
	if warnPct <= 0 || warnPct > 100 {
		warnPct = DefaultQuotaWarnPct
	}
	key := AgentKey(agent)
	if key == "" {
		return QuotaUnknown, 0, ""
	}
	matched := false
	maxPct := 0
	worstRank := 0 // 0=healthy, 1=warn, 2=full
	tierPct := -1
	detail := ""
	for _, w := range rep.Windows {
		if w.Stale {
			continue
		}
		if AgentKey(w.Agent) != key {
			continue
		}
		matched = true
		if w.PctUsed > maxPct {
			maxPct = w.PctUsed
		}
		rank := 0
		if w.Tier == limits.TierFull || w.PctUsed >= 100 {
			rank = 2
		} else if w.Tier == limits.TierWarn || w.PctUsed >= warnPct {
			rank = 1
		}
		candDetail := fmt.Sprintf("%s %d%%", w.Label, w.PctUsed)
		if rank > worstRank || (rank == worstRank && (w.PctUsed > tierPct || (w.PctUsed == tierPct && (detail == "" || candDetail < detail)))) {
			worstRank = rank
			tierPct = w.PctUsed
			detail = candDetail
		}
	}
	if !matched {
		return QuotaUnknown, 0, ""
	}
	switch worstRank {
	case 2:
		return QuotaExhausted, maxPct, detail
	case 1:
		return QuotaTight, maxPct, detail
	default:
		return QuotaHealthy, maxPct, detail
	}
}

func lookToolPath(name string) (string, error) {
	if p := toolpath.Look(name); p != "" {
		return p, nil
	}
	return "", exec.ErrNotFound
}

// ResolveLive runs Resolve against the current user config, cached limits
// snapshot (with live Codex rollouts and staleness/expiry filtering, never
// spawning subprocesses), and toolpath binary lookup.
func ResolveLive(req Request) (Result, error) {
	rep, ok := limits.ReadCached(limits.LoadConfig(), time.Now())
	return Resolve(req, Env{
		Config:    LoadConfig(),
		Limits:    rep,
		HasLimits: ok,
		LookPath:  lookToolPath, probeCLI: true,
	})
}

// Resolve deterministically computes the concrete execution profile, launch
// command, quota state, and explanation for a spawn or HQ request.
func Resolve(req Request, env Env) (Result, error) {
	if env.LookPath == nil {
		env.LookPath = lookToolPath
	}
	warnPct := env.Config.warnPct()
	presetName := strings.ToLower(strings.TrimSpace(req.Preset))
	var preset PresetConfig
	hasPreset := false
	if presetName != "" {
		p, ok := lookupPreset(env.Config, presetName)
		if !ok {
			return Result{}, fmt.Errorf("unknown routing preset %q (run `gtmux route presets` to list available presets)", presetName)
		}
		preset = p
		hasPreset = true
	}

	explicitAgent := strings.TrimSpace(req.Agent)
	explicitModel := strings.TrimSpace(req.Model)
	explicitEffort := strings.ToLower(strings.TrimSpace(req.Effort))
	explicitPP := strings.TrimSpace(req.ProviderProfile)

	var chosen Profile
	var fallbackFrom string
	var quotaFallback bool
	var reason string
	var notes []string
	var effortFromPreset bool

	pickCandidate := func(cands []Profile) (Profile, bool, string) {
		type scored struct {
			p      Profile
			state  string
			pct    int
			detail string
		}
		var installed []scored
		for _, c := range cands {
			if !agentInstalled(c.Agent, env.LookPath) {
				continue
			}
			st, pct, det := QuotaUnknown, 0, ""
			if env.HasLimits {
				st, pct, det = QuotaStatus(env.Limits, c.Agent, warnPct)
			}
			installed = append(installed, scored{p: c, state: st, pct: pct, detail: det})
		}
		if len(installed) == 0 {
			return Profile{}, false, ""
		}
		// Prefer the highest-priority installed candidate with healthy or unknown quota.
		for i, sc := range installed {
			if sc.state == QuotaHealthy || sc.state == QuotaUnknown {
				if i > 0 {
					return sc.p, true, fmt.Sprintf("agent %s quota %s (%s)", AgentKey(installed[0].p.Agent), installed[0].state, installed[0].detail)
				}
				return sc.p, false, ""
			}
		}
		// All installed candidates are tight or exhausted: pick the least-saturated usable one.
		bestIdx := 0
		for i := 1; i < len(installed); i++ {
			if installed[i].state == QuotaExhausted && installed[bestIdx].state != QuotaExhausted {
				continue
			}
			if installed[i].state != QuotaExhausted && installed[bestIdx].state == QuotaExhausted {
				bestIdx = i
				continue
			}
			if installed[i].pct < installed[bestIdx].pct {
				bestIdx = i
			}
		}
		if bestIdx > 0 {
			return installed[bestIdx].p, true, fmt.Sprintf("agent %s quota %s (%s)", AgentKey(installed[0].p.Agent), installed[0].state, installed[0].detail)
		}
		return installed[0].p, false, ""
	}

	switch {
	case explicitAgent != "":
		chosen.Agent = explicitAgent
		if hasPreset {
			// If a configured candidate matches the pinned agent, inherit its model/effort/extra_args.
			wantKey := AgentKey(explicitAgent)
			for _, c := range preset.Candidates {
				if AgentKey(c.Agent) == wantKey {
					chosen.Model = c.Model
					chosen.Effort = c.Effort
					chosen.ProviderProfile = c.ProviderProfile
					chosen.ExtraArgs = append([]string(nil), c.ExtraArgs...)
					break
				}
			}
			if chosen.Effort == "" && preset.Effort != "" {
				chosen.Effort = preset.Effort
				effortFromPreset = true
			}
			reason = fmt.Sprintf("preset %s pinned to %s", preset.Name, wantKey)
		} else {
			reason = fmt.Sprintf("explicit agent %s", AgentKey(explicitAgent))
		}
	case hasPreset && len(preset.Candidates) > 0:
		picked, fellBack, from := pickCandidate(preset.Candidates)
		if picked.Agent != "" {
			chosen = picked
			chosen.ExtraArgs = append([]string(nil), picked.ExtraArgs...)
			if chosen.Effort == "" && preset.Effort != "" {
				chosen.Effort = preset.Effort
				effortFromPreset = true
			}
			if fellBack {
				quotaFallback = true
				fallbackFrom = from
				reason = fmt.Sprintf("preset %s shifted to %s (%s)", preset.Name, AgentKey(chosen.Agent), from)
			} else {
				reason = fmt.Sprintf("preset %s candidate %s", preset.Name, AgentKey(chosen.Agent))
			}
		} else {
			// None of the configured candidates are installed: fall back to default agent.
			chosen.Agent = fallbackDefaultAgent(req.DefaultAgent, env.LookPath)
			chosen.Effort = preset.Effort
			effortFromPreset = preset.Effort != ""
			notes = append(notes, "configured preset candidates unavailable on PATH; fell back to default installed agent")
			reason = fmt.Sprintf("preset %s fallback to %s", preset.Name, AgentKey(chosen.Agent))
		}
	case hasPreset:
		if req.For == "hq" && strings.TrimSpace(req.DefaultAgent) != "" {
			chosen.Agent = strings.TrimSpace(req.DefaultAgent)
			chosen.Effort = preset.Effort
			effortFromPreset = preset.Effort != ""
			reason = fmt.Sprintf("preset %s on HQ agent %s", preset.Name, AgentKey(chosen.Agent))
		} else {
			cands := make([]Profile, 0, len(defaultAgentOrder))
			for _, k := range defaultAgentOrder {
				cands = append(cands, Profile{Agent: k, Effort: preset.Effort})
			}
			picked, fellBack, from := pickCandidate(cands)
			if picked.Agent != "" {
				chosen = picked
				effortFromPreset = preset.Effort != ""
				if fellBack {
					quotaFallback = true
					fallbackFrom = from
					reason = fmt.Sprintf("preset %s shifted to %s (%s)", preset.Name, AgentKey(chosen.Agent), from)
				} else {
					reason = fmt.Sprintf("preset %s zero-config agent %s", preset.Name, AgentKey(chosen.Agent))
				}
			} else {
				chosen.Agent = fallbackDefaultAgent(req.DefaultAgent, env.LookPath)
				chosen.Effort = preset.Effort
				effortFromPreset = preset.Effort != ""
				reason = fmt.Sprintf("preset %s default agent %s", preset.Name, AgentKey(chosen.Agent))
			}
		}
	default:
		chosen.Agent = fallbackDefaultAgent(req.DefaultAgent, env.LookPath)
		reason = fmt.Sprintf("default agent %s", AgentKey(chosen.Agent))
	}

	// Overlay explicit caller parameters (explicit caller flags always win).
	if explicitModel != "" {
		chosen.Model = explicitModel
	}
	if explicitEffort != "" {
		chosen.Effort = explicitEffort
		effortFromPreset = false
	}
	if explicitPP != "" {
		chosen.ProviderProfile = explicitPP
	}
	if len(req.ExtraArgs) > 0 {
		chosen.ExtraArgs = append(chosen.ExtraArgs, req.ExtraArgs...)
	}

	// Check live quota for the selected agent and apply effort step-down when
	// quota is tight/exhausted and the effort was not explicitly forced.
	qState, qPct, qDetail := QuotaUnknown, 0, ""
	if env.HasLimits {
		qState, qPct, qDetail = QuotaStatus(env.Limits, chosen.Agent, warnPct)
	}
	if hasPreset && explicitEffort == "" && (qState == QuotaTight || qState == QuotaExhausted) && preset.FallbackEffort != "" && chosen.Effort != "" && chosen.Effort != preset.FallbackEffort {
		prev := chosen.Effort
		chosen.Effort = preset.FallbackEffort
		quotaFallback = true
		if fallbackFrom == "" {
			fallbackFrom = fmt.Sprintf("effort %s (%s)", prev, qDetail)
		}
		reason = fmt.Sprintf("preset %s stepped down effort %s→%s (%s)", preset.Name, prev, chosen.Effort, qDetail)
	}

	// Zero-config preset effort is cleanly omitted on agents without a CLI effort flag.
	cap := CapabilitiesFor(chosen.Agent)
	if chosen.Effort != "" && len(cap.Efforts) == 0 && explicitEffort == "" && effortFromPreset {
		notes = append(notes, fmt.Sprintf("effort %q omitted (%s has no CLI effort flag)", chosen.Effort, cap.Key))
		chosen.Effort = ""
	}
	if err := ValidateProfile(chosen, explicitEffort != ""); err != nil {
		return Result{}, err
	}

	launchCmd, err := launchCommand(BaseInteractiveCommand(chosen.Agent), chosen, false, env.probeCLI)
	if err != nil {
		return Result{}, err
	}
	return Result{
		Preset:        presetName,
		Profile:       chosen,
		LaunchCmd:     launchCmd,
		QuotaState:    qState,
		QuotaPct:      qPct,
		QuotaDetail:   qDetail,
		QuotaFallback: quotaFallback,
		FallbackFrom:  fallbackFrom,
		Reason:        reason,
		Notes:         notes,
	}, nil
}

func agentInstalled(agent string, lookPath func(string) (string, error)) bool {
	if lookPath == nil {
		return false
	}
	key := AgentKey(agent)
	if key == "" {
		return false
	}
	bin := key
	if m, ok := agents.For(key); ok {
		switch {
		case len(m.Resume) > 0:
			bin = m.Resume[0]
		case len(m.Detect) > 0:
			bin = m.Detect[0]
		case len(m.TerminalClients) > 0:
			bin = m.TerminalClients[0]
		}
	}
	_, err := lookPath(bin)
	return err == nil
}

func fallbackDefaultAgent(preferred string, lookPath func(string) (string, error)) string {
	if strings.TrimSpace(preferred) != "" {
		return strings.TrimSpace(preferred)
	}
	for _, k := range defaultAgentOrder {
		if agentInstalled(k, lookPath) {
			return k
		}
	}
	return "claude"
}
