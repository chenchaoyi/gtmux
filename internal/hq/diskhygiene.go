// Disk hygiene (resource-watch): gtmux bounds its OWN on-disk footprint. The two paths
// that actually grow without limit are (a) the always-on LaunchAgent logs
// `~/.local/share/gtmux/{serve,tunnel,selftunnel}.log` — launchd's StandardOut/ErrPath,
// which launchd NEVER rotates — and (b) the phone-upload sink `uploads/`, written on every
// /api/upload and never trimmed. (The event journal + feed spool are already bounded by
// their own rotation, so they are deliberately NOT touched here.) A time-gated sweep on the
// serve slow-tick caps the logs to a recent tail and prunes the uploads dir by age + size.
package hq

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/chenchaoyi/gtmux/internal/agentprofile"
	"github.com/chenchaoyi/gtmux/internal/relay"
	"github.com/chenchaoyi/gtmux/internal/resume"
	"github.com/chenchaoyi/gtmux/internal/state"
	"github.com/chenchaoyi/gtmux/internal/tmux"
	"github.com/chenchaoyi/gtmux/internal/usage"
)

const (
	// logMaxBytes / logKeepBytes cap a launchd log: over 8 MB it is trimmed to its last
	// ~2 MB, so the file stays bounded while the O_APPEND writer keeps appending after it.
	logMaxBytes  int64 = 8 << 20
	logKeepBytes int64 = 2 << 20

	// uploadsMaxAge / uploadsMaxTotal bound the phone-upload sink: drop anything older than
	// 7 days, then, if still over 200 MB, delete oldest-first until under the cap.
	uploadsMaxAge         = 7 * 24 * time.Hour
	uploadsMaxTotal int64 = 200 << 20

	// markerMaxAge ages out the per-pane EPHEMERAL churn markers of DEAD panes. A pane
	// tmux still has keeps its markers whatever their age: frame and cpu are rewritten
	// each sample, but goalchanged is written only when a goal changes and sends only when
	// something is sent, so a live pane quiet for two weeks lost them to the mtime alone
	// (%12, 2026-10-06). When tmux cannot be asked, no pane is known dead, and the
	// markers wait for a sweep that can tell.
	markerMaxAge = 14 * 24 * time.Hour

	// crashBurstMaxAge ages out short-window StopFailure burst counters under crashburst/.
	crashBurstMaxAge = 24 * time.Hour

	// noSizeCap disables pruneDir's size trimming so it only ages entries out (used for the
	// marker dirs, which have no size budget — just a staleness cutoff).
	noSizeCap int64 = 1 << 62

	// hygieneInterval throttles the sweep — housekeeping, not a per-tick concern.
	hygieneInterval int64 = 30 * 60
)

// churnMarkerDirs are the per-pane ephemeral marker dirs that accumulate a file per pane
// and never clean up a dead pane's leftover. Deliberately NOT resume/usage/usagewarn —
// those back the digest + idle-since computation and must not be aged out.
var churnMarkerDirs = []string{"frame", "cpu", "goalchanged", "sends", "spinwatch"}

// LaunchdCaptures are the launchd StandardOut/ErrPath redirects, which launchd never
// rotates: the ones under logs/ and, until each plist is regenerated, the legacy names in
// the data root.
func LaunchdCaptures() []string {
	out, _ := filepath.Glob(filepath.Join(state.LogsDir(), "*.stderr"))
	for _, name := range state.LegacyCaptures {
		out = append(out, filepath.Join(state.Dir(), name))
	}
	return out
}

// hygieneLastPath records the last hygiene sweep time (unix seconds) so the sweep runs at
// most once per hygieneInterval even though the slow-tick fires every 20 s.
func hygieneLastPath() string { return state.StorePath("disk-hygiene-last") }

// diskHygieneSweep caps the never-rotated launchd logs and prunes the uploads dir. It is
// time-gated (≤ 1/30 min), best-effort (every step tolerates a missing path / I/O error),
// and silent — housekeeping emits no HQ nudge.
func diskHygieneSweep(now int64) {
	last, _ := strconv.ParseInt(state.ReadMarker(hygieneLastPath()), 10, 64)
	if now-last < hygieneInterval {
		return
	}
	_ = state.WriteInt64Marker(hygieneLastPath(), now)

	nowT := time.Unix(now, 0)
	// 1) launchd daemon logs — unrotated StandardOut/ErrPath redirects. Cap to the tail.
	for _, p := range LaunchdCaptures() {
		_ = trimFileTail(p, logMaxBytes, logKeepBytes)
	}
	// 2) phone uploads — never pruned. Age out old files, then LRU-trim to a size budget.
	_ = pruneDir(state.RootStorePath("uploads"), uploadsMaxAge, uploadsMaxTotal, nowT, nil)
	// 3) per-pane ephemeral churn markers of DEAD panes — age them out (size uncapped).
	// Only when tmux answered (its panes, or that no server is running): a failed query
	// shows nothing about which panes are gone, and is not read as "all of them" (HQ's
	// review of 83fae5d0).
	if live, known := livePanes(); known {
		for _, name := range churnMarkerDirs {
			_ = pruneDir(state.StorePath(name), markerMaxAge, noSizeCap, nowT, func(file string) bool {
				return live[strings.TrimSuffix(file, ".json")] // "%12", or the send record "%12.json"
			})
		}
	}
	// Prune short-window crash-burst dedup markers older than 24h.
	_ = pruneDir(state.StorePath("crashburst"), crashBurstMaxAge, noSizeCap, nowT, nil)
	// Prune stale dedup markers under gitwatch/ and prwatch/, preserving active
	// scheduler/cache files (`last-run`, `cache.json`).
	for _, dir := range []string{"gitwatch", "prwatch"} {
		_ = pruneDir(state.StorePath(dir), markerMaxAge, noSizeCap, nowT, func(file string) bool {
			return !strings.HasPrefix(file, "seen-")
		})
	}
	// Prune stale per-matter neglect dedup markers older than 14 days.
	_ = pruneDir(state.StorePath("matter-neglect"), markerMaxAge, noSizeCap, nowT, nil)
	// Prune expired, unheld L2 action-lease metadata files under action-leases/.
	pruneStaleActionLeases(nowT)
	// 4) dead Codex frontend socket dirs, retired frontend receipts, stale orphan
	// per-session usage counter files whose backing native transcripts no longer exist,
	// and lossless cold archival of stale relay records (>30d) into relay/archive/YYYY-MM.jsonl.
	_, _, _ = agentprofile.ProfileScratch(nowT, true)
	pruneCodexFrontendSockets(nowT)
	resume.PruneCodexFrontends(nowT)
	_ = usage.PruneStaleCounters(nowT, usage.DefaultStaleCounterMaxAge, nil)
	_, _ = relay.ArchiveStale(nowT, relay.DefaultArchiveMaxAge)
	// 5) privacy and the log store: other processes write under the roots with their own
	// umask (the HQ agent writes its board), so modes are re-narrowed every sweep.
	Housekeep()
}

// pruneStaleActionLeases removes expired, unheld JSON metadata files under
// action-leases/ without unlinking flock files that concurrent processes may open.
func pruneStaleActionLeases(now time.Time) {
	dir := actionLeaseDir()
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	nowUnix := now.Unix()
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || entry.Type()&os.ModeSymlink != 0 || !strings.HasSuffix(name, ".json") {
			continue
		}
		key := strings.TrimSuffix(name, ".json")
		if key == "" {
			continue
		}
		metaPath := filepath.Join(dir, name)
		fi, err := entry.Info()
		if err != nil {
			continue
		}
		expired := false
		if b, err := os.ReadFile(metaPath); err == nil {
			var meta actionLeaseMeta
			if json.Unmarshal(b, &meta) == nil && meta.ExpiresAt > 0 {
				if nowUnix < meta.ExpiresAt {
					continue
				}
				expired = true
			}
		}
		if !expired && now.Sub(fi.ModTime()) <= markerMaxAge {
			continue
		}
		probe, err := state.TryLeaseIn(dir, key)
		if err != nil {
			continue // lease is currently held or unreadable; leave metadata intact
		}
		_ = os.Remove(metaPath)
		_ = probe.Close()
	}
}

// pruneCodexFrontendSockets reaps orphaned client-* socket directories under
// codex-frontends whose Unix socket is missing or refuses connections past a 60s
// startup grace. It never follows symlinks or recursively deletes non-empty trees.
func pruneCodexFrontendSockets(now time.Time) {
	root := state.RootStorePath("codex-frontends")
	entries, err := os.ReadDir(root)
	if err != nil {
		return
	}
	uid := os.Geteuid()
	daemonDir := "codex-daemon-" + strconv.Itoa(uid)
	evalTmp, _ := filepath.EvalSymlinks("/tmp")

	for _, entry := range entries {
		if !strings.HasPrefix(entry.Name(), "client-") || entry.Type()&os.ModeSymlink != 0 || !entry.IsDir() {
			continue
		}
		clientDir := filepath.Join(root, entry.Name())
		info, err := os.Lstat(clientDir)
		if err != nil || !info.IsDir() || now.Sub(info.ModTime()) <= time.Minute {
			continue
		}
		sockPath := filepath.Join(clientDir, "frontend.sock")
		sockInfo, err := os.Lstat(sockPath)
		if errors.Is(err, os.ErrNotExist) {
			_ = os.Remove(clientDir)
			continue
		}
		if err != nil || sockInfo.Mode()&os.ModeSymlink == 0 {
			continue
		}
		target, rlErr := os.Readlink(sockPath)
		if rlErr != nil || !filepath.IsAbs(target) || filepath.Clean(target) != target {
			continue
		}
		tDir := filepath.Dir(target)
		if tDir != filepath.Join("/tmp", daemonDir) && (evalTmp == "" || tDir != filepath.Join(evalTmp, daemonDir)) {
			continue
		}
		if tInfo, stErr := os.Lstat(target); errors.Is(stErr, os.ErrNotExist) {
			_ = os.Remove(sockPath)
			_ = os.Remove(clientDir)
			continue
		} else if stErr != nil || tInfo.Mode()&os.ModeSocket == 0 {
			continue
		} else if st, ok := tInfo.Sys().(*syscall.Stat_t); !ok || int(st.Uid) != uid {
			continue
		}
		conn, dialErr := net.DialTimeout("unix", sockPath, 200*time.Millisecond)
		if dialErr == nil {
			_ = conn.Close()
			continue
		}
		if !errors.Is(dialErr, syscall.ECONNREFUSED) && !errors.Is(dialErr, syscall.ENOENT) && !errors.Is(dialErr, os.ErrNotExist) {
			continue
		}
		_ = os.Remove(target)
		_ = os.Remove(sockPath)
		_ = os.Remove(clientDir)
	}
}

// trimFileTail caps path at maxBytes by rewriting it to keep only its last keepBytes
// (keepBytes should be ≤ maxBytes), dropping the partial first line so the retained head
// starts clean. It is a no-op when the file is under the cap or missing. Best-effort: an
// O_APPEND writer (launchd) keeps appending after the retained tail; at most one write
// racing the rewrite is lost, which is acceptable for a log.
func trimFileTail(path string, maxBytes, keepBytes int64) error {
	fi, err := os.Stat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if fi.Size() <= maxBytes {
		return nil
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	if _, err := f.Seek(-keepBytes, io.SeekEnd); err != nil {
		return err
	}
	tail, err := io.ReadAll(f)
	if err != nil {
		return err
	}
	// Drop the partial leading line so the retained head begins at a record boundary.
	if i := bytes.IndexByte(tail, '\n'); i >= 0 && i+1 <= len(tail) {
		tail = tail[i+1:]
	}
	return state.WriteFile(path, tail, 0o600)
}

// livePanes is the set of panes tmux has, and whether that is known (tmux.PaneIDs). A
// variable so a test can stand in for tmux.
var livePanes = tmux.PaneIDs

// pruneDir bounds a directory: it deletes top-level entries older than maxAge (by mtime),
// then, if the surviving entries still total more than maxTotal bytes, deletes them
// oldest-first until under the cap. An entry keep reports true for is left alone (nil
// keeps nothing). A no-op for a missing/empty dir. Best-effort; it does not recurse (the
// uploads sink is flat).
func pruneDir(dir string, maxAge time.Duration, maxTotal int64, now time.Time, keep func(name string) bool) error {
	ents, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	type item struct {
		path string
		size int64
		mod  time.Time
	}
	var kept []item
	for _, e := range ents {
		if e.IsDir() {
			continue // flat sink; never touch nested dirs
		}
		if keep != nil && keep(e.Name()) {
			continue
		}
		fi, err := e.Info()
		if err != nil {
			continue
		}
		p := filepath.Join(dir, e.Name())
		if now.Sub(fi.ModTime()) > maxAge {
			_ = os.Remove(p) // aged out
			continue
		}
		kept = append(kept, item{path: p, size: fi.Size(), mod: fi.ModTime()})
	}
	var total int64
	for _, it := range kept {
		total += it.size
	}
	if total <= maxTotal {
		return nil
	}
	// Over the size cap: delete oldest-first until under it.
	sort.Slice(kept, func(i, j int) bool { return kept[i].mod.Before(kept[j].mod) })
	for _, it := range kept {
		if total <= maxTotal {
			break
		}
		if os.Remove(it.path) == nil {
			total -= it.size
		}
	}
	return nil
}
