package hqnudge

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/chenchaoyi/gtmux/internal/diag"
	"github.com/chenchaoyi/gtmux/internal/events"
	"github.com/chenchaoyi/gtmux/internal/hqwake"
)

// CollapseStaleOnStart collapses expired ordinary transient wakes queued while HQ
// was offline into one compact catch-up summary wake before HQ begins draining.
//
// Scope is strictly bounded:
//   - Only ordinary pending `.txt` entries with zero prior attempts/retries and no
//     active `.sending` claim are considered.
//   - Protected slots (`.hqrelay`, `.hqwait`, `.hqbrief`), in-flight
//     claims (`.sending`, `.stuck`), uncertain records, urgent wake classes
//     (`waiting`, `asks`, `crash`, `agent-relay`, `stuck·waiting`, `wake-degraded`,
//     `self-rotate`), and fresh entries (`age <= maxAge`) are never touched.
//   - Every collapsed entry is audited via `events.AuditWakeDropped` with reason
//     `events.DropExpiredOffline` so nothing vanishes silently.
func CollapseStaleOnStart(nowNano int64, maxAge time.Duration) int {
	if maxAge <= 0 {
		return 0
	}
	release, err := lockQueue()
	if err != nil {
		queueFailure(nowNano, err)
		return 0
	}
	defer release()

	entries, err := inspectQueue()
	if err != nil {
		queueFailure(nowNano, err)
		return 0
	}
	if len(entries) == 0 {
		return 0
	}

	nowSec := nowNano / int64(time.Second)
	collapsed := 0
	byClass := map[string]int{}

	for _, e := range entries {
		name := e.Name()
		if wakeFileSuffix(name) != ".txt" || !e.Type().IsRegular() {
			continue
		}
		if attemptsOf(name) != 0 {
			continue
		}
		retry, valid := parseRetry(name)
		if !valid || retry.Number != 0 {
			continue
		}
		path := filepath.Join(queueDir(), name)
		if _, err := os.Lstat(path + sendingSuffix); !errors.Is(err, os.ErrNotExist) {
			continue
		}
		entryNano := dueOf(name)
		if entryNano <= 0 {
			info, err := e.Info()
			if err != nil {
				continue
			}
			entryNano = info.ModTime().UnixNano()
		}
		if entryNano <= 0 || nowNano-entryNano <= int64(maxAge) {
			continue
		}
		body, err := readNativeBytes(path)
		if err != nil {
			continue
		}
		wake, err := readWakeLine(path, body)
		if err != nil {
			continue
		}
		line := strings.TrimSpace(wake.Line)
		if line == "" || !isCollapsibleOfflineWake(line) {
			continue
		}
		if err := os.Remove(path); err != nil {
			if !errors.Is(err, os.ErrNotExist) {
				queueFailure(nowNano, err)
			}
			continue
		}
		events.AuditWakeDropped(events.DropExpiredOffline, line, nowSec)
		collapsed++
		byClass[hqwake.ClassOf(line)]++
	}

	if collapsed > 0 {
		summary := hqwake.Line(
			hqwake.ClassTick,
			fmt.Sprintf("collapsed %d stale offline wakes (%s)", collapsed, summaryClasses(byClass)),
			"reconcile: gtmux digest --json",
		)
		name := fmt.Sprintf("%019d-%d-%s.p%d.txt", nowNano, os.Getpid(), diag.NewOpID(), hqwake.PriorityOf(summary))
		wakeStage("act.wake.scheduled", name, "", diag.OK, "stale-collapse")
		admitQueued(name, summary, nowNano)
	}
	return collapsed
}

// isCollapsibleOfflineWake reports whether line belongs to a transient wake class
// whose value expires after HQ has been offline for hours. Urgent decision wakes
// (`waiting`, `asks`, `crash`, `agent-relay`, `stuck·waiting`, `wake-degraded`)
// and session/system health wakes (`self-rotate`, `tunnel`, `distill`, `self-check`)
// are deliberately excluded.
func isCollapsibleOfflineWake(line string) bool {
	switch hqwake.ClassOf(line) {
	case hqwake.ClassDone,
		hqwake.ClassGoalChanged,
		hqwake.ClassNewSession,
		hqwake.ClassTick,
		hqwake.ClassHQRecover,
		hqwake.ClassUnread,
		hqwake.ClassResolved,
		hqwake.ClassReapSuggest,
		hqwake.ClassResourceWarn,
		hqwake.ClassLimitsWarn,
		hqwake.ClassUsageWarn,
		hqwake.ClassMatterNeglect,
		hqwake.ClassHorizonBrief,
		hqwake.ClassGitHygiene,
		hqwake.ClassPRWatch,
		hqwake.ClassStuckWorking:
		return true
	}
	return false
}

// summaryClasses renders a deterministic compact class breakdown such as
// `3 done · 2 goal-changed · 1 tick` (capped to four named classes).
func summaryClasses(byClass map[string]int) string {
	type item struct {
		class string
		n     int
	}
	items := make([]item, 0, len(byClass))
	for c, n := range byClass {
		items = append(items, item{class: c, n: n})
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].n != items[j].n {
			return items[i].n > items[j].n
		}
		return items[i].class < items[j].class
	})
	const maxClasses = 4
	parts := make([]string, 0, min(len(items), maxClasses)+1)
	for i, it := range items {
		if i >= maxClasses {
			parts = append(parts, fmt.Sprintf("+%d more", len(items)-i))
			break
		}
		parts = append(parts, fmt.Sprintf("%d %s", it.n, it.class))
	}
	return strings.Join(parts, " · ")
}
