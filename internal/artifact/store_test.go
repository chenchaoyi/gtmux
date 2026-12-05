package artifact

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPublishedSnapshotIsBoundedAndIndependentOfSource(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	source := filepath.Join(t.TempDir(), "report.html")
	if err := os.WriteFile(source, []byte("<html>first</html>"), 0600); err != nil {
		t.Fatal(err)
	}
	first, err := Add(source, "session-one", "home-one")
	if err != nil {
		t.Fatal(err)
	}
	again, err := Add(source, "session-one", "home-one")
	if err != nil || first.ID != again.ID {
		t.Fatal("same bytes should reuse the registered snapshot", err)
	}
	for _, scope := range [][2]string{{"other", "home-one"}, {"session-one", "other"}, {"", ""}} {
		if _, err := Resolve(first.Reference(), scope[0], scope[1]); err == nil {
			t.Fatal("reference crossed a conversation boundary")
		}
	}
	if got, err := Resolve(source, "session-one", "home-one"); err != nil || got.ID != first.ID {
		t.Fatal("registered original link did not resolve", err)
	}
	if err := os.Remove(source); err != nil {
		t.Fatal(err)
	}
	meta, fd, err := Open(first.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer fd.Close()
	b, err := io.ReadAll(fd)
	if err != nil || string(b) != "<html>first</html>" || meta.SHA256 != first.SHA256 {
		t.Fatal("source removal changed the published bytes", err)
	}
	for _, suffix := range []string{".data", ".json"} {
		info, err := os.Stat(filepath.Join(directory(), first.ID+suffix))
		if err != nil || info.Mode().Perm() != 0600 {
			t.Fatal("snapshot is not private", err)
		}
	}
	if _, err := Resolve(filepath.Join(t.TempDir(), "unpublished.html"), "session-one", "home-one"); err == nil {
		t.Fatal("arbitrary local path was treated as published")
	}
}

func TestPublicationRefusesLinksSecretsAndOversize(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	dir := t.TempDir()
	source := filepath.Join(dir, "report.txt")
	if err := os.WriteFile(source, []byte("safe"), 0600); err != nil {
		t.Fatal(err)
	}
	symlink := filepath.Join(dir, "linked.txt")
	if err := os.Symlink(source, symlink); err != nil {
		t.Fatal(err)
	}
	if _, err := Add(symlink, "session", ""); err == nil {
		t.Fatal("symlink publication allowed")
	}
	hardlink := filepath.Join(dir, "hardlink.txt")
	if err := os.Link(source, hardlink); err != nil {
		t.Fatal(err)
	}
	if _, err := Add(hardlink, "session", ""); err == nil {
		t.Fatal("hard-link publication allowed")
	}
	for _, name := range []string{".env", "id_rsa.pem", ".ssh/report.txt"} {
		file := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte("not for publication"), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := Add(file, "session", ""); err == nil {
			t.Fatal("credential location/format allowed", name)
		}
	}
	large := filepath.Join(dir, "large.txt")
	f, err := os.Create(large)
	if err != nil {
		t.Fatal(err)
	}
	if err = f.Truncate(MaxBytes + 1); err != nil {
		t.Fatal(err)
	}
	f.Close()
	if _, err := Add(large, "session", ""); err == nil {
		t.Fatal("oversized file allowed")
	}
}

func TestTamperingAndEscapingIDsFailClosed(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	source := filepath.Join(t.TempDir(), "report.md")
	if err := os.WriteFile(source, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	f, err := Add(source, "session", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory(), f.ID+".data"), []byte("modified"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, fd, err := Open(f.ID); err == nil || fd != nil {
		t.Fatal("modified snapshot served")
	}
	for _, id := range []string{"../report", strings.Repeat("a", 33), "", f.ID + "/other"} {
		if _, err := Get(id); err == nil {
			t.Fatal("bad identifier allowed", id)
		}
	}
}

func TestRepublishingUsesExactReferencesAndNewestRegisteredPath(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	source := filepath.Join(t.TempDir(), "report.txt")
	os.WriteFile(source, []byte("version one"), 0600)
	first, err := Add(source, "session", "")
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(source, []byte("version two"), 0600)
	second, err := Add(source, "session", "")
	if err != nil {
		t.Fatal(err)
	}
	latest, err := Resolve(source, "session", "")
	if err != nil || latest.ID != second.ID || second.Sequence <= first.Sequence {
		t.Fatal("latest path is ambiguous", err)
	}
	exact, err := Resolve(first.Reference(), "session", "")
	if err != nil || exact.ID != first.ID {
		t.Fatal("an immutable reference drifted", err)
	}
	rows, err := List()
	if err != nil || len(rows) != 2 || rows[0].ID != second.ID {
		t.Fatal(rows, err)
	}
	if err = Remove(second.ID); err != nil {
		t.Fatal(err)
	}
	if _, _, err = Open(second.ID); err == nil {
		t.Fatal("removed copy remains downloadable")
	}
	if bytes, err := os.ReadFile(source); err != nil || string(bytes) != "version two" {
		t.Fatal("source was changed by removal", err)
	}
	// A corrupt data entry is not silently accepted as a valid publication.
	os.Remove(filepath.Join(directory(), first.ID+".data"))
	os.WriteFile(source, []byte("version one"), 0600)
	_, _, err = Open(first.ID)
	if err == nil {
		t.Fatal("missing content opened")
	}
}

func TestRegistryQuotaAndRemoval(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	source := filepath.Join(t.TempDir(), "report.txt")
	var first File
	for i := 0; i < MaxFiles; i++ {
		if err := os.WriteFile(source, []byte(strings.Repeat("x", i+1)), 0600); err != nil {
			t.Fatal(err)
		}
		file, err := Add(source, "session", "")
		if err != nil {
			t.Fatal(i, err)
		}
		if i == 0 {
			first = file
		}
	}
	os.WriteFile(source, []byte("next"), 0600)
	if _, err := Add(source, "session", ""); err != ErrLimit {
		t.Fatal("quota did not stop publication", err)
	}
	if err := Remove(first.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := Add(source, "session", ""); err != nil {
		t.Fatal("explicit removal did not restore capacity", err)
	}
}

func TestACD001_AutomaticLinkSnapshotsEvictWithoutRevoking(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	dir := t.TempDir()
	pinnedPath := filepath.Join(dir, "pinned.txt")
	if err := os.WriteFile(pinnedPath, []byte("pinned deliverable"), 0600); err != nil {
		t.Fatal(err)
	}
	pinned, err := Add(pinnedPath, "session", "")
	if err != nil {
		t.Fatal(err)
	}

	iterPath := filepath.Join(dir, "mockup.html")
	if err := os.WriteFile(iterPath, []byte("<h1>v1</h1>"), 0600); err != nil {
		t.Fatal(err)
	}
	v1, err := Linked(iterPath, "session", "")
	if err != nil || !v1.Automatic {
		t.Fatal("expected automatic snapshot", v1, err)
	}

	liveZero := filepath.Join(dir, "live-0.md")
	var evictedLive File
	for i := 0; i < MaxFiles-2; i++ {
		p := filepath.Join(dir, fmt.Sprintf("live-%d.md", i))
		if err := os.WriteFile(p, []byte(fmt.Sprintf("# doc %d", i)), 0600); err != nil {
			t.Fatal(err)
		}
		f, err := Linked(p, "session", "")
		if err != nil {
			t.Fatal(i, err)
		}
		if i == 0 {
			evictedLive = f
		}
	}

	// Store is now at MaxFiles (1 pinned + 1 mockup v1 + MaxFiles-2 live).
	// Updating mockup.html and opening via Linked must evict superseded v1 first.
	if err := os.WriteFile(iterPath, []byte("<h1>v2</h1>"), 0600); err != nil {
		t.Fatal(err)
	}
	v2, err := Linked(iterPath, "session", "")
	if err != nil {
		t.Fatal("superseded automatic copy was not evicted:", err)
	}
	if _, err := Get(v1.ID); !errors.Is(err, ErrUnavailable) {
		t.Fatal("expected superseded v1 to be evicted, got", err)
	}
	if _, err := Get(v2.ID); err != nil {
		t.Fatal("expected v2 to remain:", err)
	}

	// Opening one more distinct live file evicts the oldest live-source automatic copy (live-0).
	extraPath := filepath.Join(dir, "extra.md")
	if err := os.WriteFile(extraPath, []byte("# extra"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Linked(extraPath, "session", ""); err != nil {
		t.Fatal("oldest live-source automatic copy was not evicted:", err)
	}
	if _, err := Get(evictedLive.ID); !errors.Is(err, ErrUnavailable) {
		t.Fatal("expected oldest live-source copy to be evicted, got", err)
	}
	if _, err := Get(pinned.ID); err != nil {
		t.Fatal("pinned Add copy must not be evicted:", err)
	}

	// Re-clicking the evicted live-source file must re-snapshot cleanly (no .revocations entry).
	reopened, err := Linked(liveZero, "session", "")
	if err != nil || reopened.ID != evictedLive.ID {
		t.Fatal("evicted live-source copy could not be recreated on click:", reopened, err)
	}
}

func TestACD002_InspectAndPruneReclaimSafeEntriesOnly(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	work := t.TempDir()
	now := time.Now()

	// 1) Explicit pinned copy — never reclaimable.
	pinnedSrc := filepath.Join(work, "pinned.md")
	os.WriteFile(pinnedSrc, []byte("pinned"), 0600)
	pinned, err := Add(pinnedSrc, "s1", "")
	if err != nil {
		t.Fatal(err)
	}

	// 2) Superseded + latest automatic copies at same source path.
	autoSrc := filepath.Join(work, "iter.html")
	os.WriteFile(autoSrc, []byte("iter-1"), 0600)
	superseded, err := Linked(autoSrc, "s1", "")
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(autoSrc, []byte("iter-2"), 0600)
	latestAuto, err := Linked(autoSrc, "s1", "")
	if err != nil {
		t.Fatal(err)
	}

	// 3) Missing /tmp snapshot older than 7 days — reclaimable even if non-automatic.
	oldTmp := filepath.Join(os.TempDir(), fmt.Sprintf("gtmux-stale-%d.html", now.UnixNano()))
	os.WriteFile(oldTmp, []byte("old-tmp-body"), 0600)
	staleTmp, err := Add(oldTmp, "s1", "")
	if err != nil {
		t.Fatal(err)
	}
	os.Remove(oldTmp)
	backdateSnapshot(t, staleTmp.ID, now.Add(-8*24*time.Hour).Unix())

	// 4) Missing /tmp snapshot from 1 hour ago — kept within the 7-day grace window.
	recentTmp := filepath.Join(os.TempDir(), fmt.Sprintf("gtmux-recent-%d.html", now.UnixNano()))
	os.WriteFile(recentTmp, []byte("recent-tmp"), 0600)
	freshTmp, err := Add(recentTmp, "s1", "")
	if err != nil {
		t.Fatal(err)
	}
	os.Remove(recentTmp)

	// 5) >30-day-old automatic snapshot whose source still exists — reclaimable.
	agedSrc := filepath.Join(work, "aged.md")
	os.WriteFile(agedSrc, []byte("aged-live"), 0600)
	agedAuto, err := Linked(agedSrc, "s1", "")
	if err != nil {
		t.Fatal(err)
	}
	backdateSnapshot(t, agedAuto.ID, now.Add(-31*24*time.Hour).Unix())

	summary, err := Inspect(now)
	if err != nil {
		t.Fatal(err)
	}
	if summary.Files != 6 || summary.ReclaimableFiles != 3 {
		t.Fatalf("unexpected inspect summary: %+v", summary)
	}

	res, err := Prune(now)
	if err != nil {
		t.Fatal(err)
	}
	if res.Removed != 3 {
		t.Fatalf("expected 3 pruned copies, got %+v", res)
	}
	for _, goneID := range []string{superseded.ID, staleTmp.ID, agedAuto.ID} {
		if _, err := Get(goneID); !errors.Is(err, ErrUnavailable) {
			t.Fatalf("expected %s to be pruned, got %v", goneID, err)
		}
	}
	for _, keptID := range []string{pinned.ID, latestAuto.ID, freshTmp.ID} {
		if _, err := Get(keptID); err != nil {
			t.Fatalf("expected %s to be preserved, got %v", keptID, err)
		}
	}
	if _, err := os.Stat(agedSrc); err != nil {
		t.Fatal("prune must never delete user source files:", err)
	}
}

func backdateSnapshot(t *testing.T, id string, createdAt int64) {
	t.Helper()
	f, err := Get(id)
	if err != nil {
		t.Fatal(err)
	}
	f.CreatedAt = createdAt
	b, err := json.Marshal(f)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory(), id+".json"), b, 0600); err != nil {
		t.Fatal(err)
	}
}
