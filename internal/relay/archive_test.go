package relay

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRLH001_ArchiveStaleEligibilityAndLosslessColdFallback(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	// Deterministic PID liveness stub: only PID 4242 is alive.
	origAlive := processAliveFn
	processAliveFn = func(pid int) bool { return pid == 4242 }
	t.Cleanup(func() { processAliveFn = origAlive })

	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	oldOct := time.Date(2026, 10, 10, 8, 0, 0, 0, time.UTC)
	oldNov := time.Date(2026, 11, 5, 8, 0, 0, 0, time.UTC)
	recent := now.Add(-5 * 24 * time.Hour)

	seed := func(r Request, modTime time.Time) {
		t.Helper()
		if err := os.MkdirAll(dir(), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := write(r); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path(r.ID), modTime, modTime); err != nil {
			t.Fatal(err)
		}
	}

	largeBody := strings.Repeat("x", 70*1024) // >64 KiB scanner default buffer check

	// Eligible for archival (>30d):
	closedOct := Request{
		ID: "closed-oct", Kind: "report", Pane: "%1", Session: "s1", PanePID: "100",
		Body: largeBody, For: "hq", State: "closed",
		CreatedAt: oldOct.Unix(), ClaimedAt: oldOct.Add(time.Minute).Unix(),
	}
	repliedFetched := Request{
		ID: "replied-fetched", Kind: "ask", Agent: "codex", HomeID: "h1", ThreadID: "t1",
		Pane: "%2", Session: "s1", PanePID: "101", Body: "old codex ask", For: "hq",
		State: "replied", Reply: "done", ReplyChannel: "inbox",
		CreatedAt: oldNov.Unix(), ClaimedAt: oldNov.Unix(),
		ReplyAt: oldNov.Add(time.Minute).Unix(), FetchedAt: oldNov.Add(2 * time.Minute).Unix(),
	}
	repliedDelivered := Request{
		ID: "replied-delivered", Kind: "ask", Pane: "%3", Session: "s1", PanePID: "102",
		Body: "old pushed ask", For: "hq", State: "replied", Reply: "pushed",
		Delivered: true, CreatedAt: oldOct.Add(time.Hour).Unix(),
		ClaimedAt: oldOct.Add(time.Hour).Unix(), ReplyAt: oldOct.Add(2 * time.Hour).Unix(),
	}
	pendingDeadReport := Request{
		ID: "pending-dead-report", Kind: "report", Pane: "%4", Session: "s1",
		SourcePID: 9999, PanePID: "8888", Body: "orphaned progress", For: "hq",
		State: "pending", CreatedAt: oldNov.Add(time.Hour).Unix(),
	}
	pendingNoPIDReport := Request{
		ID: "pending-nopid-report", Kind: "report", Pane: "%5", Session: "s1",
		Body: "legacy report without pid", For: "hq", State: "pending",
		CreatedAt: oldOct.Add(3 * time.Hour).Unix(),
	}

	// Must stay hot:
	repliedUnread := Request{
		ID: "replied-unread", Kind: "ask", Agent: "codex", HomeID: "h1", ThreadID: "t1",
		Pane: "%6", Session: "s1", PanePID: "103", Body: "unread reply", For: "hq",
		State: "replied", Reply: "still unread", ReplyChannel: "inbox",
		CreatedAt: oldOct.Unix(), ReplyAt: oldOct.Add(time.Minute).Unix(),
	}
	pendingLiveSourcePID := Request{
		ID: "pending-live-src", Kind: "report", Pane: "%7", Session: "s1",
		SourcePID: 4242, PanePID: "8888", Body: "live source", For: "hq",
		State: "pending", CreatedAt: oldOct.Unix(),
	}
	pendingLivePanePID := Request{
		ID: "pending-live-pane", Kind: "report", Pane: "%8", Session: "s1",
		SourcePID: 9999, PanePID: "4242", Body: "live pane", For: "hq",
		State: "pending", CreatedAt: oldOct.Unix(),
	}
	pendingUserReport := Request{
		ID: "pending-user-report", Kind: "report", Pane: "%9", Session: "s1",
		SourcePID: 9999, PanePID: "8888", Body: "needs user", For: "user", Blocking: true,
		State: "pending", CreatedAt: oldOct.Unix(),
	}
	pendingAsk := Request{
		ID: "pending-ask", Kind: "ask", Pane: "%10", Session: "s1",
		SourcePID: 9999, PanePID: "8888", Body: "still pending ask", For: "hq", Blocking: true,
		State: "pending", CreatedAt: oldOct.Unix(),
	}
	claimedOld := Request{
		ID: "claimed-old", Kind: "report", Pane: "%11", Session: "s1",
		Body: "claimed", For: "hq", State: "claimed",
		CreatedAt: oldOct.Unix(), ClaimedAt: oldOct.Add(time.Minute).Unix(),
	}
	freshClosed := Request{
		ID: "fresh-closed", Kind: "report", Pane: "%12", Session: "s1",
		Body: "recent close", For: "hq", State: "closed",
		CreatedAt: recent.Unix(), ClaimedAt: recent.Unix(),
	}
	closedRecentlyMod := Request{
		ID: "closed-recently-mod", Kind: "report", Pane: "%13", Session: "s1",
		Body: "created long ago but closed recently", For: "hq", State: "closed",
		CreatedAt: oldOct.Unix(), ClaimedAt: oldOct.Unix(),
	}

	for _, r := range []Request{
		closedOct, repliedFetched, repliedDelivered, pendingDeadReport, pendingNoPIDReport,
		repliedUnread, pendingLiveSourcePID, pendingLivePanePID, pendingUserReport,
		pendingAsk, claimedOld,
	} {
		seed(r, time.Unix(r.CreatedAt, 0))
	}
	seed(freshClosed, recent)
	seed(closedRecentlyMod, recent)

	// Simulate a crash duplicate: pre-write pendingNoPIDReport into 2026-10.jsonl
	// before running ArchiveStale so we verify zero duplicate append + clean hot removal.
	if err := os.MkdirAll(archiveDir(), 0o700); err != nil {
		t.Fatal(err)
	}
	preLine, err := json.Marshal(pendingNoPIDReport)
	if err != nil {
		t.Fatal(err)
	}
	octArchive := filepath.Join(archiveDir(), "2026-10.jsonl")
	if err := os.WriteFile(octArchive, append(preLine, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}

	archived, err := ArchiveStale(now, DefaultArchiveMaxAge)
	if err != nil {
		t.Fatalf("ArchiveStale error: %v", err)
	}
	if archived != 5 {
		t.Fatalf("archived = %d, want 5", archived)
	}

	// Verify archive file permissions and monthly grouping.
	novArchive := filepath.Join(archiveDir(), "2026-11.jsonl")
	for _, p := range []string{octArchive, novArchive} {
		fi, err := os.Stat(p)
		if err != nil {
			t.Fatalf("expected archive file %s: %v", p, err)
		}
		if fi.Mode().Perm() != 0o600 {
			t.Fatalf("archive file %s mode = %o, want 0600", p, fi.Mode().Perm())
		}
	}
	// Verify pending-nopid-report was not duplicated in 2026-10.jsonl.
	octBytes, err := os.ReadFile(octArchive)
	if err != nil {
		t.Fatal(err)
	}
	if count := strings.Count(string(octBytes), `"pending-nopid-report"`); count != 1 {
		t.Fatalf("expected exactly 1 archive entry for pending-nopid-report, got %d", count)
	}

	// Verify hot List() contains ONLY the 8 kept records (never cold archive entries).
	hot := List()
	if len(hot) != 8 {
		t.Fatalf("hot List() len = %d, want 8", len(hot))
	}
	hotSet := make(map[string]bool, len(hot))
	for _, r := range hot {
		hotSet[r.ID] = true
	}
	for _, wantHot := range []string{
		"replied-unread", "pending-live-src", "pending-live-pane",
		"pending-user-report", "pending-ask", "claimed-old",
		"fresh-closed", "closed-recently-mod",
	} {
		if !hotSet[wantHot] {
			t.Errorf("expected %s to remain hot", wantHot)
		}
	}

	// Verify hot files for archived records are gone, yet Get and GetFromExistingStore
	// transparently recover every archived record verbatim.
	for _, wantArchived := range []Request{
		closedOct, repliedFetched, repliedDelivered, pendingDeadReport, pendingNoPIDReport,
	} {
		if _, err := os.Stat(path(wantArchived.ID)); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("hot file for %s still exists (err=%v)", wantArchived.ID, err)
		}
		got, err := Get(wantArchived.ID)
		if err != nil {
			t.Fatalf("Get(%s) failed: %v", wantArchived.ID, err)
		}
		if got.ID != wantArchived.ID || got.Body != wantArchived.Body || got.Reply != wantArchived.Reply || got.State != wantArchived.State {
			t.Errorf("Get(%s) mismatch: got %+v", wantArchived.ID, got)
		}
		gotRoot, err := GetFromExistingStore(wantArchived.ID)
		if err != nil {
			t.Fatalf("GetFromExistingStore(%s) failed: %v", wantArchived.ID, err)
		}
		if gotRoot.ID != wantArchived.ID || gotRoot.Body != wantArchived.Body || gotRoot.State != wantArchived.State {
			t.Errorf("GetFromExistingStore(%s) mismatch: got %+v", wantArchived.ID, gotRoot)
		}
	}

	// Missing ID still returns ErrMissing.
	if _, err := Get("nonexistent-id"); !errors.Is(err, ErrMissing) {
		t.Fatalf("Get(nonexistent) = %v, want ErrMissing", err)
	}
	if _, err := GetFromExistingStore("nonexistent-id"); !errors.Is(err, ErrMissing) {
		t.Fatalf("GetFromExistingStore(nonexistent) = %v, want ErrMissing", err)
	}

	// Inbox stays hot-only: unread Codex reply appears, archived fetched Codex reply does not.
	codexSrc := Source{Agent: "codex", HomeID: "h1", ThreadID: "t1"}
	inboxRows := Inbox(codexSrc, true, 20)
	if len(inboxRows) != 1 || inboxRows[0].ID != "replied-unread" {
		t.Fatalf("Inbox(all=true) = %+v, want only hot replied-unread", inboxRows)
	}

	// Fetch on an already-fetched archived Codex record succeeds read-only (powers `relay show`).
	fetched, err := Fetch(repliedFetched.ID, codexSrc)
	if err != nil || fetched.ID != repliedFetched.ID || fetched.Reply != repliedFetched.Reply {
		t.Fatalf("Fetch(archived) = (%+v, %v), want verbatim reply", fetched, err)
	}
	// Wrong source is still rejected on archived records.
	if _, err := Fetch(repliedFetched.ID, Source{Agent: "codex", HomeID: "h1", ThreadID: "other"}); !errors.Is(err, ErrState) {
		t.Fatalf("Fetch(archived, wrong source) = %v, want ErrState", err)
	}

	// Put with an archived ID preserves idempotency and conflict protection.
	samePut, fresh, err := Put(Request{
		ID: closedOct.ID, Kind: closedOct.Kind, Pane: closedOct.Pane, Session: closedOct.Session,
		PanePID: closedOct.PanePID, Body: closedOct.Body, For: closedOct.For,
	})
	if err != nil || fresh || samePut.State != "closed" {
		t.Fatalf("idempotent Put on archived ID = (%+v, %v, %v)", samePut, fresh, err)
	}
	if _, _, err := Put(Request{
		ID: closedOct.ID, Kind: closedOct.Kind, Pane: closedOct.Pane, Session: closedOct.Session,
		PanePID: closedOct.PanePID, Body: "mutated body", For: closedOct.For,
	}); !errors.Is(err, ErrConflict) {
		t.Fatalf("conflicting Put on archived ID = %v, want ErrConflict", err)
	}

	// ListArchived returns all 5 deduplicated records sorted by CreatedAt ascending.
	allArchived := ListArchived()
	if len(allArchived) != 5 {
		t.Fatalf("ListArchived len = %d, want 5", len(allArchived))
	}
	for i := 1; i < len(allArchived); i++ {
		if allArchived[i].CreatedAt < allArchived[i-1].CreatedAt {
			t.Fatalf("ListArchived not sorted ascending: %+v", allArchived)
		}
	}

	// Idempotent second run archives 0 additional records.
	if again, err := ArchiveStale(now, DefaultArchiveMaxAge); err != nil || again != 0 {
		t.Fatalf("second ArchiveStale = (%d, %v), want (0, nil)", again, err)
	}
}
