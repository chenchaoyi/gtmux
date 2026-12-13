// Package resource is the resource-watch layer (see openspec resource-watch):
// a deterministic, cgo-free snapshot of local machine resources (disk / memory /
// CPU), per-agent attribution (RSS + CPU by pane process tree, isomorphic to
// token accounting), and actionable reclaim candidates (heavy orphan processes
// no live pane owns). HQ weighs these when dispatching and, when severe, advises
// reclaim or holding new sessions.
//
// Sampling uses independent macOS command and Linux procfs/statfs adapters,
// with portable process attribution. No cgo.
package resource

import (
	"fmt"

	"github.com/chenchaoyi/gtmux/internal/i18n"
)

// Tier is a severity level shared by the resources.
type Tier int

const (
	TierNormal Tier = iota
	TierAmber       // warn
	TierRed         // critical
)

func (t Tier) String() string {
	switch t {
	case TierAmber:
		return "amber"
	case TierRed:
		return "red"
	default:
		return "normal"
	}
}

// Machine is the whole-machine resource snapshot.
type Machine struct {
	DiskFreeGB int     `json:"disk_free_gb"`
	DiskUsePct int     `json:"disk_use_pct"`
	MemFreePct int     `json:"mem_free_pct"`
	MemTier    string  `json:"mem_tier"`   // normal | warn | critical (kernel pressure level)
	LoadRatio  float64 `json:"load_ratio"` // 1-min loadavg ÷ ncpu
	NCPU       int     `json:"ncpu"`
	Warn       string  `json:"warn,omitempty"` // the first resource at/over amber, "" = fine
	// WarnKey names the same condition as data (WarnDiskLow, …), so a surface that
	// speaks another language than this process can word it itself; "" when Warn is.
	WarnKey string `json:"warn_key,omitempty"`
	// Tier is the overall severity — "amber" (soft heads-up) | "red" (genuine
	// bottleneck); omitted when normal. Consumers use it to decide how loud to be:
	// only "red" is an act-now bottleneck (the mobile HQ disc reddens on "red" alone,
	// never on a soft "amber" — a 37GB-free amber is not an emergency).
	Tier string `json:"tier,omitempty"`
	// Battery is the power/charge snapshot (macOS `pmset`; nil on a desktop / Linux with
	// no battery). A LOW charge counts toward Warn/Tier only while ON BATTERY — on AC the
	// level is irrelevant. So HQ (and the surfaces) know to plug in before the fleet dies.
	Battery *Battery `json:"battery,omitempty"`
	// Read records which sources answered with a reading, so a zero that stands for "no
	// answer" is not taken for a measured one. Not serialized: the JSON is unchanged.
	Read Readings `json:"-"`
}

// Readings says which sources of a sample gave a reading: df's free and capacity, the
// memory pressure level, the load average with a core count, and pmset's answer (a
// desktop's answer, with no battery line, is a reading too).
type Readings struct {
	Disk, Memory, Load, Battery bool
	// BatteryNotApplicable is distinct from a failed battery reading.
	BatteryNotApplicable bool
}

// Battery is the machine's power/charge state (macOS `pmset -g batt`).
type Battery struct {
	Present  bool   `json:"present"`             // an internal battery exists (false on a desktop)
	Percent  int    `json:"percent"`             // charge 0–100
	OnAC     bool   `json:"on_ac"`               // drawing from AC power (charging or topped up)
	State    string `json:"state,omitempty"`     // charging | discharging | charged | …(pmset's word)
	TimeLeft string `json:"time_left,omitempty"` // "H:MM" to empty (discharging) / full (charging); "" if none
}

// AgentUse is one agent's attributed resource use (its pane process tree).
type AgentUse struct {
	RSSMB    int     `json:"rss_mb"`
	CPU      float64 `json:"cpu"`                  // summed %CPU across the tree
	Procs    int     `json:"procs,omitempty"`      // total processes in the pane subtree
	TopCmd   string  `json:"top_cmd,omitempty"`    // basename of the heaviest process in the tree
	TopRSSMB int     `json:"top_rss_mb,omitempty"` // RSS MB of TopCmd
}

// Sample is one bounded in-memory machine reading point for short-term trend sparklines.
type Sample struct {
	At         int64   `json:"at"`
	MemFreePct int     `json:"mem_free_pct"`
	DiskUsePct int     `json:"disk_use_pct"`
	LoadRatio  float64 `json:"load_ratio"`
}

// Orphan is a heavy process no live pane owns — a reclaim candidate.
type Orphan struct {
	PID   int     `json:"pid"`
	RSSMB int     `json:"rss_mb"`
	CPU   float64 `json:"cpu"`
	Comm  string  `json:"comm"`
	Kind  string  `json:"kind,omitempty"` // curated label: "simulator" | "dev-server" | ""
	Hint  string  `json:"hint,omitempty"` // how to reclaim
}

// Report is the full resource-watch snapshot (CLI/API/digest shape).
type Report struct {
	Machine Machine             `json:"machine"`
	Agents  map[string]AgentUse `json:"agents,omitempty"` // keyed by pane id
	Orphans []Orphan            `json:"orphans,omitempty"`
	History []Sample            `json:"history,omitempty"` // bounded in-memory recent trend samples
}

// Snapshot samples the machine and (given the live panes' pids) attributes use +
// finds reclaim candidates. panePIDs maps a pane id → its root pid (0 to skip).
// MachineSnapshot samples ONLY the machine (disk/memory/load + its warn and tier),
// skipping the process attribution Snapshot does.
//
// The distinction is not micro-optimization. Snapshot's second half runs a full-table
// `ps`, and a wedged process once hung that call and froze the whole radar with it
// (memory ps-wedge-freezes-radar). A caller that needs the tier and nothing else —
// the HQ verdict on every digest — must not take that risk on a hot path.
func MachineSnapshot() Machine {
	cfg := loadConfig()
	m := sampleMachine()
	m.Warn, m.WarnKey = evalMachine(m, cfg)
	if t := m.WarnTier(cfg); t != TierNormal {
		m.Tier = t.String()
	}
	return m
}

func Snapshot(panePIDs map[string]int) Report {
	cfg := loadConfig()
	m := sampleMachine()
	m.Warn, m.WarnKey = evalMachine(m, cfg)
	if t := m.WarnTier(cfg); t != TierNormal {
		m.Tier = t.String()
	}
	rep := Report{Machine: m}
	if procs := sampleProcs(); len(procs) > 0 {
		rep.Agents, rep.Orphans = attribute(procs, panePIDs, cfg)
	}
	return rep
}

// The warn keys: the condition evalMachine found, as data. A surface words them.
const (
	WarnDiskCritical    = "disk-critical"
	WarnDiskLow         = "disk-low"
	WarnMemoryCritical  = "memory-critical"
	WarnMemoryWarn      = "memory-warn"
	WarnLoadCritical    = "load-critical"
	WarnLoadHigh        = "load-high"
	WarnBatteryCritical = "battery-critical"
	WarnBatteryLow      = "battery-low"
)

// evalMachine returns the first resource at/over amber as a compact warn string in
// this process's language, and its key ("" = all normal). Disk first (hard to
// recover), then memory, then load, then battery.
func evalMachine(m Machine, cfg config) (string, string) {
	switch diskTier(m, cfg) {
	// Each line NAMES the condition, the way the memory lines below always have. A tier
	// is a judgment this package made; printing only the reading leaves the surface to
	// colour a normal-looking number and hope the reader infers the rest ("disk 19GB
	// free" in amber reads as a false alarm).
	case TierRed:
		return fmt.Sprintf(i18n.Tr("disk critical · %dGB free", "磁盘告急 · 剩 %dGB"), m.DiskFreeGB), WarnDiskCritical
	case TierAmber:
		return fmt.Sprintf(i18n.Tr("disk getting low · %dGB free", "磁盘快满了 · 剩 %dGB"), m.DiskFreeGB), WarnDiskLow
	}
	switch memTierOf(m.MemTier) {
	case TierRed:
		return i18n.Tr("memory critical", "内存告急"), WarnMemoryCritical
	case TierAmber:
		return i18n.Tr("memory warn", "内存吃紧"), WarnMemoryWarn
	}
	switch loadTier(m.LoadRatio, cfg) {
	case TierRed:
		return fmt.Sprintf(i18n.Tr("load critical · %.1f×cores", "负载告急 · %.1f 倍核数"), m.LoadRatio), WarnLoadCritical
	case TierAmber:
		return fmt.Sprintf(i18n.Tr("load high · %.1f×cores", "负载偏高 · %.1f 倍核数"), m.LoadRatio), WarnLoadHigh
	}
	switch batteryTier(m, cfg) {
	case TierRed:
		return fmt.Sprintf(i18n.Tr("battery critical · %d%%", "电量告急 · %d%%"), m.Battery.Percent), WarnBatteryCritical
	case TierAmber:
		return fmt.Sprintf(i18n.Tr("battery low · %d%%", "电量偏低 · %d%%"), m.Battery.Percent), WarnBatteryLow
	}
	return "", ""
}

// batteryTier reports the battery's severity — but ONLY while on battery power. On AC
// (charging or topped up) the charge level is not a concern, so it never warns. nil /
// no battery (a desktop) is always normal.
//
// Present is the validity bit: parseBattery sets it only when it read a percentage, so a
// draining 0% is a reading and the most critical one. It used to be skipped as "no
// reading" (%12, 2026-10-06).
func batteryTier(m Machine, cfg config) Tier {
	b := m.Battery
	if b == nil || !b.Present || b.OnAC {
		return TierNormal
	}
	switch {
	case b.Percent < cfg.BatteryRedPct:
		return TierRed
	case b.Percent < cfg.BatteryAmberPct:
		return TierAmber
	default:
		return TierNormal
	}
}

// diskTier judges free space. A df that failed reads 0 free and 0% used; a full volume
// reads 0 free and a capacity, so a capacity is what makes 0 free a reading — the most
// critical one, which used to be skipped as "no reading" (%12, 2026-10-06).
func diskTier(m Machine, cfg config) Tier {
	if m.DiskFreeGB <= 0 && m.DiskUsePct <= 0 {
		return TierNormal // no reading
	}
	switch {
	case m.DiskFreeGB < cfg.DiskRedGB:
		return TierRed
	case m.DiskFreeGB < cfg.DiskAmberGB:
		return TierAmber
	default:
		return TierNormal
	}
}

func memTierOf(tier string) Tier {
	switch tier {
	case "critical":
		return TierRed
	case "warn":
		return TierAmber
	default:
		return TierNormal
	}
}

func loadTier(ratio float64, cfg config) Tier {
	switch {
	case ratio >= cfg.LoadRed:
		return TierRed
	case ratio >= cfg.LoadAmber:
		return TierAmber
	default:
		return TierNormal
	}
}

// Complete reports whether every source the warn is judged on gave a reading. A sample
// missing one has zeros where that reading should be, which looks exactly like a healthy
// machine, so it cannot say that an alarm is over.
func (m Machine) Complete() bool {
	r := m.Read
	return r.Disk && r.Memory && r.Load && (r.Battery || r.BatteryNotApplicable)
}

// DiskNormal reports whether disk space was read and is within normal thresholds.
func (m Machine) DiskNormal() bool {
	return m.Read.Disk && diskTier(m, loadConfig()) == TierNormal
}

// MemoryNormal reports whether memory pressure was read and is normal.
func (m Machine) MemoryNormal() bool {
	return m.Read.Memory && memTierOf(m.MemTier) == TierNormal
}

// LoadNormal reports whether CPU load was read and is within normal thresholds.
func (m Machine) LoadNormal() bool {
	return m.Read.Load && loadTier(m.LoadRatio, loadConfig()) == TierNormal
}

// BatteryNormal reports whether battery state was read (or is not applicable)
// and is within normal thresholds.
func (m Machine) BatteryNormal() bool {
	return (m.Read.Battery || m.Read.BatteryNotApplicable) && batteryTier(m, loadConfig()) == TierNormal
}

// WarnTier reports the overall machine tier (for surfaces that want a color).
func (m Machine) WarnTier(cfg config) Tier {
	t := diskTier(m, cfg)
	if x := memTierOf(m.MemTier); x > t {
		t = x
	}
	if x := loadTier(m.LoadRatio, cfg); x > t {
		t = x
	}
	if x := batteryTier(m, cfg); x > t {
		t = x
	}
	return t
}

// MachineTier is the exported overall tier using the live config.
func MachineTier(m Machine) Tier { return m.WarnTier(loadConfig()) }
