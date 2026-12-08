package state

import (
	"fmt"
	"hash/fnv"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
)

// Frame tracking gives a working-vs-idle signal for agents that don't animate a
// title spinner (e.g. Codex sets no pane title at all). We sample a pane's
// visible content each poll: a working agent's screen keeps changing (streaming,
// spinner, elapsed timer); an idle one sitting at its prompt is static. One file
// per pane under frame/, holding "<lastPoll> <lastChange> <hash>".
//
// This is a per-pane record, NOT part of the cross-process state contract the
// hook writes — it's purely an internal accelerator for `agents`.

// frameStaleSec: a baseline older than this means we weren't being polled (e.g.
// a one-shot `gtmux agents` long after the last), so the old frame is not a
// valid comparison — reset rather than false-positive "working".
const frameStaleSec = 6

// frameActiveSec: report "working" while a change was seen within this window.
// Bridges the gap between 1.5s polls (and a ~1Hz elapsed-timer tick) so a busy
// agent doesn't flicker idle, while a finished one settles to idle within ~4s.
const frameActiveSec = 4

// FrameDir holds the per-pane content-frame records.
func FrameDir() string { return StorePath("frame") }

func framePath(pane string) string { return filepath.Join(FrameDir(), pane) }

// frameHash is a cheap content fingerprint (cgo-free, collision risk irrelevant
// here — we only compare a pane against its own previous frame).
func frameHash(content string) string {
	h := fnv.New64a()
	_, _ = h.Write([]byte(content))
	return strconv.FormatUint(h.Sum64(), 16)
}

// frameWorking is the pure decision: given the previous record and the current
// observation, return the new lastChange time and whether the pane is animating
// (working). Separated from disk I/O so it's unit-testable.
//
//   - No usable baseline (first sight, or the last poll was too long ago) →
//     record the frame but report idle; we need two consecutive recent samples.
//   - Otherwise the pane is working if its content changed now, or changed within
//     the last frameActiveSec.
func frameWorking(now, prevPoll, prevChange int64, prevHash, curHash string) (newChange int64, working bool) {
	if prevHash == "" || now-prevPoll > frameStaleSec {
		return 0, false
	}
	newChange = prevChange
	if curHash != prevHash {
		newChange = now
	}
	working = newChange != 0 && now-newChange < frameActiveSec
	return newChange, working
}

// frameFlushIntervalSec bounds how often an unchanged static frame refreshes
// its on-disk timestamp so standalone CLI readers stay within frameStaleSec (6s)
// while avoiding per-1.5s open+ftruncate+write churn in serve.
const frameFlushIntervalSec = 3

type frameCacheEntry struct {
	lastPoll      int64
	lastChange    int64
	hash          string
	lastFlushedAt int64
	flushedSize   int64
	flushedModNs  int64
}

var (
	frameCacheMu    sync.Mutex
	frameCache      = map[string]frameCacheEntry{}
	perfFrameReads  atomic.Int64
	perfFrameWrites atomic.Int64
)

// PaneFrameWorking records pane's current visible content and reports whether the
// pane is actively changing (working) vs static (idle). `now` is unix seconds.
// First/stale observation returns false until a change is seen on a later poll.
func PaneFrameWorking(pane, content string, now int64) bool {
	p := framePath(pane)
	var prevPoll, prevChange int64
	var prevHash string
	var lastFlushedAt int64
	cacheHit := false

	frameCacheMu.Lock()
	entry, ok := frameCache[p]
	frameCacheMu.Unlock()
	if ok {
		if fi, err := os.Stat(p); err == nil && fi.Size() == entry.flushedSize && fi.ModTime().UnixNano() == entry.flushedModNs {
			prevPoll, prevChange, prevHash = entry.lastPoll, entry.lastChange, entry.hash
			lastFlushedAt = entry.lastFlushedAt
			cacheHit = true
		}
	}
	if !cacheHit {
		perfFrameReads.Add(1)
		if b, err := os.ReadFile(p); err == nil {
			if f := strings.Fields(string(b)); len(f) == 3 {
				prevPoll, _ = strconv.ParseInt(f[0], 10, 64)
				prevChange, _ = strconv.ParseInt(f[1], 10, 64)
				prevHash = f[2]
				lastFlushedAt = prevPoll
			}
		}
	}
	curHash := frameHash(content)
	newChange, working := frameWorking(now, prevPoll, prevChange, prevHash, curHash)

	needWrite := !cacheHit || curHash != prevHash || newChange != prevChange ||
		now < lastFlushedAt || now-lastFlushedAt >= frameFlushIntervalSec
	flushedSize, flushedModNs := entry.flushedSize, entry.flushedModNs
	if needWrite {
		if err := MkdirAll(FrameDir(), 0o755); err == nil {
			perfFrameWrites.Add(1)
			if WriteFile(p, []byte(fmt.Sprintf("%d %d %s\n", now, newChange, curHash)), 0o644) == nil {
				lastFlushedAt = now
				if fi, err := os.Stat(p); err == nil {
					flushedSize, flushedModNs = fi.Size(), fi.ModTime().UnixNano()
				}
			}
		}
	}
	frameCacheMu.Lock()
	if len(frameCache) >= 256 {
		frameCache = map[string]frameCacheEntry{}
	}
	frameCache[p] = frameCacheEntry{
		lastPoll:      now,
		lastChange:    newChange,
		hash:          curHash,
		lastFlushedAt: lastFlushedAt,
		flushedSize:   flushedSize,
		flushedModNs:  flushedModNs,
	}
	frameCacheMu.Unlock()
	return working
}
