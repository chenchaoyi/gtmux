package transcript

import (
	"os"
	"sync"
	"sync/atomic"
)

const fileStatCacheCap = 512

type fileStatKey struct {
	kind string
	path string
}

type fileStatStamp struct {
	size  int64
	modNs int64
}

type fileStatEntry struct {
	stamp fileStatStamp
	val   any
}

var (
	fileStatMu     sync.RWMutex
	fileStatCache  = map[fileStatKey]fileStatEntry{}
	perfReadMisses atomic.Int64
)

func statStamp(fi os.FileInfo) fileStatStamp {
	return fileStatStamp{size: fi.Size(), modNs: fi.ModTime().UnixNano()}
}

func getFileStatCache(kind, path string, fi os.FileInfo) (any, bool) {
	key := fileStatKey{kind: kind, path: path}
	want := statStamp(fi)
	fileStatMu.RLock()
	e, ok := fileStatCache[key]
	fileStatMu.RUnlock()
	if ok && e.stamp == want {
		return e.val, true
	}
	return nil, false
}

func putFileStatCache(kind, path string, fi os.FileInfo, val any) {
	key := fileStatKey{kind: kind, path: path}
	fileStatMu.Lock()
	if len(fileStatCache) >= fileStatCacheCap {
		fileStatCache = map[fileStatKey]fileStatEntry{}
	}
	fileStatCache[key] = fileStatEntry{stamp: statStamp(fi), val: val}
	fileStatMu.Unlock()
}

// PerfFileReadMisses returns cumulative stat-cache misses (actual file reads)
// across cached transcript metadata helpers for deterministic regression tests.
func PerfFileReadMisses() int64 {
	return perfReadMisses.Load()
}
