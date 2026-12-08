// Local machine resource snapshot shared by the CLI (`gtmux resource`), the usage
// report, and the serve-tick evaluator. A leaf-only helper (tmux + resource).
package radar

import (
	"encoding/json"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/chenchaoyi/gtmux/internal/i18n"
	"github.com/chenchaoyi/gtmux/internal/resource"
	"github.com/chenchaoyi/gtmux/internal/tmux"
)

const (
	maxResourceHistoryPoints = 24
	minResourceSampleGapSecs = 10
)

type resourceHistoryRing struct {
	mu      sync.Mutex
	samples []resource.Sample
}

var processResourceHistory resourceHistoryRing

func (r *resourceHistoryRing) record(nowUnix int64, m resource.Machine) []resource.Sample {
	r.mu.Lock()
	defer r.mu.Unlock()
	next := resource.Sample{
		At:         nowUnix,
		MemFreePct: m.MemFreePct,
		DiskUsePct: m.DiskUsePct,
		LoadRatio:  math.Round(m.LoadRatio*100) / 100,
	}
	if n := len(r.samples); n > 0 {
		last := r.samples[n-1]
		unchanged := last.MemFreePct == next.MemFreePct &&
			last.DiskUsePct == next.DiskUsePct &&
			last.LoadRatio == next.LoadRatio
		if nowUnix-last.At < minResourceSampleGapSecs && unchanged {
			return append([]resource.Sample(nil), r.samples...)
		}
	}
	r.samples = append(r.samples, next)
	if len(r.samples) > maxResourceHistoryPoints {
		r.samples = append([]resource.Sample(nil), r.samples[len(r.samples)-maxResourceHistoryPoints:]...)
	}
	return append([]resource.Sample(nil), r.samples...)
}

// livePanePIDs maps each live tmux pane id → its pane pid (the process-tree root
// for attribution). Empty when no tmux server.
func livePanePIDs() map[string]int {
	out := map[string]int{}
	if tmux.Bin == "" {
		return out
	}
	for _, line := range tmux.Lines("list-panes", "-a", "-F", "#{pane_id}\t#{pane_pid}") {
		f := strings.SplitN(line, "\t", 2)
		if len(f) == 2 {
			if pid, err := strconv.Atoi(strings.TrimSpace(f[1])); err == nil {
				out[f[0]] = pid
			}
		}
	}
	return out
}

// CurrentResource is the live snapshot (shared by the CLI, the usage report, and
// the serve-tick evaluator).
func CurrentResource() resource.Report {
	rep := resource.Snapshot(livePanePIDs())
	rep.History = processResourceHistory.record(time.Now().Unix(), rep.Machine)
	return rep
}

// ResourceJSONBytes returns CurrentResource encoded as JSON bytes for GET /api/resource.
func ResourceJSONBytes() ([]byte, error) {
	return json.Marshal(CurrentResource())
}

// PreflightResource warns (to stderr) when a machine resource is at its RED line
// before adding load (gtmux hq / new). Returns true when it warned. Never blocks.
func PreflightResource() bool {
	m := CurrentResource().Machine
	if resource.MachineTier(m) < resource.TierRed {
		return false
	}
	i18n.Sae("⚠ resource red line: "+m.Warn+"; consider reclaiming or holding before you add load.",
		"⚠ 资源红线："+m.Warn+"；建议先回收或暂缓，再新增负载。")
	return true
}
