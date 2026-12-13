package hq

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/chenchaoyi/gtmux/internal/relay"
	"github.com/chenchaoyi/gtmux/internal/state"
)

func TestTrimFileTail(t *testing.T) {
	dir := t.TempDir()

	// Missing file → no-op, no error.
	if err := trimFileTail(filepath.Join(dir, "nope.log"), 100, 50); err != nil {
		t.Fatalf("missing file should be a no-op, got %v", err)
	}

	// Under cap → untouched.
	small := filepath.Join(dir, "small.log")
	if err := os.WriteFile(small, []byte("line1\nline2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := trimFileTail(small, 1<<20, 1<<10); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(small); string(b) != "line1\nline2\n" {
		t.Fatalf("under-cap file changed: %q", b)
	}

	// Over cap → trimmed to the tail, starting on a clean line boundary.
	big := filepath.Join(dir, "big.log")
	var sb strings.Builder
	for i := 0; i < 5000; i++ {
		sb.WriteString("some log line here that takes up space\n")
	}
	orig := sb.String()
	if err := os.WriteFile(big, []byte(orig), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := trimFileTail(big, 8<<10, 2<<10); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(big)
	if int64(len(got)) > 2<<10 {
		t.Fatalf("trimmed size %d exceeds keepBytes", len(got))
	}
	if len(got) == 0 || got[0] == '\n' {
		t.Fatalf("trimmed head should start on a clean line, got %q…", got[:min(20, len(got))])
	}
	if !bytes.HasSuffix([]byte(orig), got) {
		t.Fatalf("trimmed content must be a suffix of the original")
	}
	// Every retained line must be a whole original line (no partial leading line).
	if !strings.HasSuffix(string(got), "\n") {
		t.Fatalf("tail should end on a newline")
	}
	for _, ln := range strings.Split(strings.TrimSuffix(string(got), "\n"), "\n") {
		if ln != "some log line here that takes up space" {
			t.Fatalf("partial line retained: %q", ln)
		}
	}
}

func TestPruneDir(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)

	// Missing dir → no-op.
	if err := pruneDir(filepath.Join(t.TempDir(), "nope"), time.Hour, 100, now, nil); err != nil {
		t.Fatalf("missing dir should be a no-op, got %v", err)
	}

	dir := t.TempDir()
	write := func(name string, size int, age time.Duration) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, bytes.Repeat([]byte("x"), size), 0o644); err != nil {
			t.Fatal(err)
		}
		mt := now.Add(-age)
		if err := os.Chtimes(p, mt, mt); err != nil {
			t.Fatal(err)
		}
		return p
	}

	// Age pruning: older-than-maxAge is deleted, recent survives.
	old := write("old.bin", 10, 48*time.Hour)
	recent := write("recent.bin", 10, time.Minute)
	if err := pruneDir(dir, 24*time.Hour, 1<<30, now, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatalf("aged-out file should be deleted")
	}
	if _, err := os.Stat(recent); err != nil {
		t.Fatalf("recent file should survive, got %v", err)
	}

	// Size pruning: all within maxAge but over the total cap → oldest-first deleted.
	dir2 := t.TempDir()
	writeIn := func(d, name string, size int, age time.Duration) string {
		p := filepath.Join(d, name)
		_ = os.WriteFile(p, bytes.Repeat([]byte("y"), size), 0o644)
		mt := now.Add(-age)
		_ = os.Chtimes(p, mt, mt)
		return p
	}
	oldest := writeIn(dir2, "a.bin", 100, 3*time.Hour)
	mid := writeIn(dir2, "b.bin", 100, 2*time.Hour)
	newest := writeIn(dir2, "c.bin", 100, 1*time.Hour)
	// cap 250 → total 300, must drop the single oldest (100) to reach 200 ≤ 250.
	if err := pruneDir(dir2, 24*time.Hour, 250, now, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(oldest); !os.IsNotExist(err) {
		t.Fatalf("oldest should be deleted first")
	}
	for _, p := range []string{mid, newest} {
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("%s should survive under the cap, got %v", filepath.Base(p), err)
		}
	}

	// Fresh small dir → nothing deleted.
	dir3 := t.TempDir()
	keep := writeIn(dir3, "keep.bin", 10, time.Minute)
	if err := pruneDir(dir3, 24*time.Hour, 1<<30, now, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(keep); err != nil {
		t.Fatalf("small fresh dir should be untouched, got %v", err)
	}
}

// TestDiskHygieneSweep verifies the wired sweep caps ALL four launchd logs (incl.
// restore.log), ages out a dead pane's churn marker while keeping a fresh one, and
// respects its ≤ 1/30-min throttle.
// noServer stands in for a tmux with no server running: no pane is alive, so only the
// mtime decides.
func noServer(t *testing.T) {
	t.Helper()
	saved := livePanes
	livePanes = func() (map[string]bool, bool) { return map[string]bool{}, true }
	t.Cleanup(func() { livePanes = saved })
}

func TestDiskHygieneSweep(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	noServer(t)
	base := state.Dir()
	if err := os.MkdirAll(base, 0o755); err != nil {
		t.Fatal(err)
	}
	now := int64(2_000_000)

	// Over-cap launchd captures: the legacy names in the data root, which a plist keeps
	// until it is regenerated, and the ones under logs/. restore.log is retired, not
	// capped: its entries go to the store now.
	big := bytes.Repeat([]byte("x"), int(logMaxBytes)+4096)
	if err := os.MkdirAll(state.LogsDir(), 0o700); err != nil {
		t.Fatal(err)
	}
	captures := []string{
		filepath.Join(base, "serve.log"), filepath.Join(base, "tunnel.log"), filepath.Join(base, "selftunnel.log"),
		state.CapturePath("serve"), state.CapturePath("tunnel"),
	}
	for _, p := range append(captures, filepath.Join(base, "restore.log")) {
		if err := os.WriteFile(p, big, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// A dead pane's churn marker (old mtime) and a live one (fresh) in a marker dir.
	frameDir := filepath.Join(base, "frame")
	if err := os.MkdirAll(frameDir, 0o755); err != nil {
		t.Fatal(err)
	}
	dead := filepath.Join(frameDir, "%dead")
	live := filepath.Join(frameDir, "%live")
	_ = os.WriteFile(dead, []byte("stale"), 0o644)
	_ = os.WriteFile(live, []byte("fresh"), 0o644)
	oldT := time.Unix(now, 0).Add(-30 * 24 * time.Hour)
	freshT := time.Unix(now, 0).Add(-time.Minute)
	_ = os.Chtimes(dead, oldT, oldT)
	_ = os.Chtimes(live, freshT, freshT)

	diskHygieneSweep(now)

	for _, p := range captures {
		fi, err := os.Stat(p)
		if err != nil || fi.Size() > logMaxBytes {
			t.Fatalf("%s not capped: size=%v err=%v", p, fi, err)
		}
	}
	if _, err := os.Stat(filepath.Join(base, "restore.log")); !os.IsNotExist(err) {
		t.Fatalf("restore.log should be retired, got %v", err)
	}
	if _, err := os.Stat(dead); !os.IsNotExist(err) {
		t.Fatalf("dead pane's stale marker should be aged out")
	}
	if _, err := os.Stat(live); err != nil {
		t.Fatalf("live pane's fresh marker must survive, got %v", err)
	}

	// Throttle: a second sweep within the interval is a no-op even if a log is big again.
	if err := os.WriteFile(filepath.Join(base, "serve.log"), big, 0o644); err != nil {
		t.Fatal(err)
	}
	diskHygieneSweep(now + hygieneInterval - 1)
	if fi, _ := os.Stat(filepath.Join(base, "serve.log")); fi == nil || fi.Size() <= logMaxBytes {
		t.Fatalf("throttled sweep should NOT re-cap the log")
	}
	// Past the interval it runs again.
	diskHygieneSweep(now + hygieneInterval + 1)
	if fi, _ := os.Stat(filepath.Join(base, "serve.log")); fi == nil || fi.Size() > logMaxBytes {
		t.Fatalf("post-interval sweep should re-cap the log")
	}
}

// TestRowDiskUsage exercises the doctor storage sentinel's three tiers via sparse files
// (Truncate reports a large logical size without consuming disk).

// A pane tmux still has keeps its markers however old: goalchanged and sends are written
// only when something happens, so a live pane quiet for two weeks lost them (%12,
// 2026-10-06). A dead pane's old ones still go; with no server running every pane is
// dead; and when tmux could not be asked nothing is known dead, so nothing goes.
func TestHygieneKeepsALivePanesMarkers(t *testing.T) {
	all := []string{"goalchanged/%7", "sends/%7.json", "frame/%7", "goalchanged/%9", "sends/%9.json"}
	for _, tc := range []struct {
		name  string
		live  map[string]bool
		known bool
		keep  []string // marker files that survive
		gone  []string
	}{
		{"tmux answered", map[string]bool{"%7": true}, true,
			[]string{"goalchanged/%7", "sends/%7.json", "frame/%7"}, []string{"goalchanged/%9", "sends/%9.json"}},
		{"no server running", map[string]bool{}, true, nil, all},
		{"tmux could not be asked", nil, false, all, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("HOME", t.TempDir())
			saved := livePanes
			livePanes = func() (map[string]bool, bool) { return tc.live, tc.known }
			t.Cleanup(func() { livePanes = saved })
			now := int64(2_000_000)
			old := time.Unix(now, 0).Add(-30 * 24 * time.Hour)
			for _, rel := range append(append([]string{}, tc.keep...), tc.gone...) {
				p := filepath.Join(state.Dir(), rel)
				if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
					t.Fatal(err)
				}
				_ = os.Chtimes(p, old, old)
			}
			diskHygieneSweep(now)
			for _, rel := range tc.keep {
				if _, err := os.Stat(filepath.Join(state.Dir(), rel)); err != nil {
					t.Errorf("%s was removed: its pane is live", rel)
				}
			}
			for _, rel := range tc.gone {
				if _, err := os.Stat(filepath.Join(state.Dir(), rel)); !os.IsNotExist(err) {
					t.Errorf("%s survived past its age (err %v)", rel, err)
				}
			}
		})
	}
}

// C2HQ-008: diskHygieneSweep prunes stale matter-neglect/ markers older than 14 days
// while preserving fresh markers.
func TestC2HQ008_DiskHygienePrunesStaleMatterNeglectMarkers(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	saved := livePanes
	livePanes = func() (map[string]bool, bool) { return map[string]bool{}, true }
	t.Cleanup(func() { livePanes = saved })

	now := int64(2_000_000_000)
	nowT := time.Unix(now, 0)
	stalePath := matterNeglectMarker("m-old-1")
	freshPath := matterNeglectMarker("m-fresh-1")
	for _, p := range []string{stalePath, freshPath} {
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("1999000000"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	oldTime := nowT.Add(-15 * 24 * time.Hour)
	freshTime := nowT.Add(-2 * 24 * time.Hour)
	if err := os.Chtimes(stalePath, oldTime, oldTime); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(freshPath, freshTime, freshTime); err != nil {
		t.Fatal(err)
	}

	diskHygieneSweep(now)

	if _, err := os.Stat(stalePath); !os.IsNotExist(err) {
		t.Fatalf("stale matter-neglect marker (>14d) should have been pruned (err=%v)", err)
	}
	if _, err := os.Stat(freshPath); err != nil {
		t.Fatalf("fresh matter-neglect marker (<14d) must survive (err=%v)", err)
	}
}

// RLH-002: diskHygieneSweep archives stale terminal relay records (>30d) into
// lossless cold JSONL while keeping recent records hot and Get transparent.
func TestRLH002_DiskHygieneArchivesStaleRelayRecords(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	noServer(t)

	nowT := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	oldT := nowT.Add(-45 * 24 * time.Hour)
	freshT := nowT.Add(-5 * 24 * time.Hour)

	relayDir := state.StorePath("relay")
	if err := os.MkdirAll(relayDir, 0o700); err != nil {
		t.Fatal(err)
	}
	writeRaw := func(id string, created time.Time) string {
		t.Helper()
		p := filepath.Join(relayDir, id+".json")
		body := `{"id":"` + id + `","kind":"report","pane":"%1","session":"work","pane_pid":"100","body":"done","for":"hq","state":"closed","created_at":` +
			strconv.FormatInt(created.Unix(), 10) + `,"claimed_at":` + strconv.FormatInt(created.Unix(), 10) + `}`
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, created, created); err != nil {
			t.Fatal(err)
		}
		return p
	}
	staleFile := writeRaw("hygiene-stale-closed", oldT)
	freshFile := writeRaw("hygiene-fresh-closed", freshT)

	diskHygieneSweep(nowT.Unix())

	if _, err := os.Stat(staleFile); !os.IsNotExist(err) {
		t.Fatalf("stale closed relay file should be archived out of hot dir (err=%v)", err)
	}
	if _, err := os.Stat(freshFile); err != nil {
		t.Fatalf("fresh closed relay file must remain hot (err=%v)", err)
	}
	hot := relay.List()
	if len(hot) != 1 || hot[0].ID != "hygiene-fresh-closed" {
		t.Fatalf("relay.List() = %+v, want only hygiene-fresh-closed", hot)
	}
	got, err := relay.Get("hygiene-stale-closed")
	if err != nil || got.ID != "hygiene-stale-closed" || got.State != "closed" {
		t.Fatalf("relay.Get(archived) = (%+v, %v), want verbatim closed record", got, err)
	}
}
