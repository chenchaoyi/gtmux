package server

import (
	"compress/gzip"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// The HQ page's whole reason to exist is data the radar doesn't have. These pin the two
// endpoints that carry it (hq-command-page): owner-only, and "absent" is never an error.

// hqTestServer builds a server whose only credential is the master token.
func hqTestServer(t *testing.T, d Deps) *Server {
	t.Helper()
	return New(Config{Addr: "127.0.0.1:0", Token: "master"}, d)
}

func hqGet(t *testing.T, s *Server, path, token string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, req)
	return w
}

func TestHQBoardServesTextAndTime(t *testing.T) {
	s := hqTestServer(t, Deps{HQBoard: func() (string, int64, bool) {
		return "# situation\n- dev waiting", 1750000000, true
	}})
	w := hqGet(t, s, "/api/hq/board", "master")
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d; want 200", w.Code)
	}
	var got hqBoardResponse
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if !got.Exists || got.UpdatedAt != 1750000000 || got.Text == "" {
		t.Errorf("board = %+v; want exists with text and updated_at", got)
	}
}

// A supervisor that never wrote a board is normal — the page degrades to its
// deterministic line. An error here would put a red state on a healthy setup.
func TestHQBoardAbsentIsNotAnError(t *testing.T) {
	for name, d := range map[string]Deps{
		"no board":      {HQBoard: func() (string, int64, bool) { return "", 0, false }},
		"no dependency": {},
	} {
		t.Run(name, func(t *testing.T) {
			w := hqGet(t, hqTestServer(t, d), "/api/hq/board", "master")
			if w.Code != http.StatusOK {
				t.Fatalf("status = %d; want 200", w.Code)
			}
			var got hqBoardResponse
			if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			if got.Exists || got.Text != "" {
				t.Errorf("board = %+v; want exists:false and no text", got)
			}
		})
	}
}

func TestHQEventsPassesSeverityAndBoundedLimit(t *testing.T) {
	var gotSev string
	var gotLimit int
	s := hqTestServer(t, Deps{HQEvents: func(sev string, limit int, _ bool) ([]byte, error) {
		gotSev, gotLimit = sev, limit
		return []byte(`[{"event":"Waiting"}]`), nil
	}})

	if w := hqGet(t, s, "/api/hq/events?severity=notable&limit=5", "master"); w.Code != http.StatusOK {
		t.Fatalf("status = %d; want 200", w.Code)
	}
	if gotSev != "notable" || gotLimit != 5 {
		t.Errorf("dep called with (%q, %d); want (notable, 5)", gotSev, gotLimit)
	}

	// A junk or oversized limit must still render a feed, not 400 the client.
	for query, want := range map[string]int{
		"":              hqEventsDefaultLimit,
		"&limit=abc":    hqEventsDefaultLimit,
		"&limit=0":      hqEventsDefaultLimit,
		"&limit=-3":     hqEventsDefaultLimit,
		"&limit=100000": hqEventsMaxLimit,
	} {
		if w := hqGet(t, s, "/api/hq/events?severity=notable"+query, "master"); w.Code != http.StatusOK {
			t.Fatalf("limit %q: status = %d; want 200", query, w.Code)
		}
		if gotLimit != want {
			t.Errorf("limit %q → %d; want %d", query, gotLimit, want)
		}
	}
}

// No ledger dependency yields an empty feed, not a 503: "nothing happened" and "I can't
// tell you" look identical to a reader, and only one of them needs an error state.
func TestHQEventsWithoutDependencyIsEmptyNotError(t *testing.T) {
	w := hqGet(t, hqTestServer(t, Deps{}), "/api/hq/events", "master")
	if w.Code != http.StatusOK || w.Body.String() != "[]" {
		t.Errorf("status=%d body=%q; want 200 []", w.Code, w.Body.String())
	}
}

// Both carry the WHOLE fleet plus the supervisor's private assessment — owner surfaces,
// exactly like /api/digest and /api/usage.
func TestHQSurfacesAreRefusedToAGuest(t *testing.T) {
	enroll := NewEnrollManager(nil, nil)
	guest := enroll.MintGuest("visitor", []string{"%1"}, nil, 0)
	s := hqTestServer(t, Deps{
		Enroll:   enroll,
		HQBoard:  func() (string, int64, bool) { return "secret assessment", 1, true },
		HQEvents: func(string, int, bool) ([]byte, error) { return []byte(`[{"event":"Waiting"}]`), nil },
		HQKnowledge: func() ([]byte, error) {
			return []byte(`{"entries":[{"title":"secret lesson"}]}`), nil
		},
		HQKnowledgeEntry: func(string) ([]byte, bool, error) {
			return []byte(`{"body":"secret lesson"}`), true, nil
		},
		HQKnowledgeAct: func(string, string, string, string, string) error { return nil },
		HQMemory: func(w io.Writer) (int64, error) {
			n, _ := w.Write([]byte("secret archive"))
			return int64(n), nil
		},
	})
	for _, p := range []string{
		"/api/hq/board", "/api/hq/events",
		"/api/hq/knowledge", "/api/hq/knowledge/entry?id=x", "/api/hq/knowledge/act",
		// The memory archive is the whole of it in one file — board, knowledge base and
		// the operator's LOCAL.md. A guest link is for watching a pane.
		"/api/hq/memory",
	} {
		w := hqGet(t, s, p, guest.Token)
		if w.Code != http.StatusForbidden {
			t.Errorf("%s as guest -> %d; want 403", p, w.Code)
		}
		if body := w.Body.String(); strings.Contains(body, "secret") || strings.Contains(body, "Waiting") {
			t.Errorf("%s leaked owner data to a guest: %s", p, body)
		}
	}
}

// A truncated history must be ANNOUNCED, so a client can say "earlier turns not shown"
// instead of presenting part of a conversation as the whole one. It rides a header, not
// an envelope: the body stays the plain turn array older app builds already parse
// (transcript-render-bounds).
func TestTranscriptAnnouncesDroppedTurns(t *testing.T) {
	body := []byte(`[{"prompt":"hi","response":"yo"}]`)
	for name, tc := range map[string]struct {
		dropped    int
		wantHeader string
	}{
		"truncated": {dropped: 112, wantHeader: "112"},
		"whole":     {dropped: 0, wantHeader: ""}, // nothing dropped → no header at all
	} {
		t.Run(name, func(t *testing.T) {
			d := tc.dropped
			s := hqTestServer(t, Deps{Transcript: func(string, int) ([]byte, TranscriptMeta, error) {
				return body, TranscriptMeta{Dropped: d}, nil
			}})
			w := hqGet(t, s, "/api/transcript?id=%251", "master")
			if w.Code != http.StatusOK {
				t.Fatalf("status = %d; want 200", w.Code)
			}
			if got := w.Header().Get("X-Gtmux-Turns-Dropped"); got != tc.wantHeader {
				t.Errorf("dropped header = %q; want %q", got, tc.wantHeader)
			}
			if w.Body.String() != string(body) {
				t.Errorf("body = %s; want the turn array unchanged (no envelope)", w.Body.String())
			}
		})
	}
}

// A conversation that was STARTED OVER must be announced the same way a truncated one
// is. The turns served are complete for the session and still not the whole story —
// what came before is in a previous session log this endpoint never reads. Unannounced,
// a cleared HQ shift reads as a broken app: on 2026-08-09 one showed three bubbles and
// cost a diagnosis (chat-transcript).
func TestTranscriptAnnouncesASessionReset(t *testing.T) {
	body := []byte(`[{"prompt":"hi","response":"yo"}]`)
	for name, tc := range map[string]struct {
		meta     TranscriptMeta
		wantKind string
		wantAt   string
	}{
		"cleared":       {meta: TranscriptMeta{Reset: "clear", ResetAt: 1786253049}, wantKind: "clear", wantAt: "1786253049"},
		"new":           {meta: TranscriptMeta{Reset: "new", ResetAt: 1786253049}, wantKind: "new", wantAt: "1786253049"},
		"clock unknown": {meta: TranscriptMeta{Reset: "clear"}, wantKind: "clear", wantAt: ""}, // kind alone is still worth saying
		"ordinary":      {meta: TranscriptMeta{}, wantKind: "", wantAt: ""},                    // no reset → no headers at all
	} {
		t.Run(name, func(t *testing.T) {
			m := tc.meta
			s := hqTestServer(t, Deps{Transcript: func(string, int) ([]byte, TranscriptMeta, error) {
				return body, m, nil
			}})
			w := hqGet(t, s, "/api/transcript?id=%251", "master")
			if w.Code != http.StatusOK {
				t.Fatalf("status = %d; want 200", w.Code)
			}
			if got := w.Header().Get("X-Gtmux-Session-Reset"); got != tc.wantKind {
				t.Errorf("reset header = %q; want %q", got, tc.wantKind)
			}
			if got := w.Header().Get("X-Gtmux-Session-Reset-At"); got != tc.wantAt {
				t.Errorf("reset-at header = %q; want %q", got, tc.wantAt)
			}
			if w.Body.String() != string(body) {
				t.Errorf("body = %s; want the turn array unchanged (no envelope)", w.Body.String())
			}
		})
	}
}

// A send the pane never submitted must be REPORTED. serve used to discard the
// paste-and-submit verdict and return nil, so the API answered success while the
// message sat unsubmitted in the input box — the phone showed it as sent and the only
// way to learn otherwise was to walk over to the Mac.
func TestSendReportsAMessageThatWasNotSubmitted(t *testing.T) {
	s := hqTestServer(t, Deps{
		Send: func(_, text, _ string, _ bool, _ string) error {
			if text == "a very long message" {
				return errSendNotSubmitted
			}
			return nil
		},
	})
	post := func(text string) *httptest.ResponseRecorder {
		body := `{"id":"%1","text":"` + text + `","enter":true}`
		req := httptest.NewRequest(http.MethodPost, "/api/send", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer master")
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, req)
		return w
	}
	if w := post("a very long message"); w.Code == http.StatusOK {
		t.Error("an unsubmitted send answered 200 — the client cannot tell it failed")
	} else if !strings.Contains(w.Body.String(), "send failed") {
		t.Errorf("body = %s; want a send-failed error the client can surface", w.Body.String())
	}
	if w := post("ok"); w.Code != http.StatusOK {
		t.Errorf("a normal send = %d; want 200", w.Code)
	}
}

var errSendNotSubmitted = errSend("not submitted: the pane's input box did not settle on the full message")

type errSend string

func (e errSend) Error() string { return string(e) }

// The supervisor is a META layer: hq-meta-layer took it out of the lockscreen tally and
// the "who's waiting" headline, but left the alert loop firing for it — so HQ still
// PUSHED notifications worded and routed exactly like a worker's, for a session the radar
// deliberately no longer lists as one. Getting a push for something you can't find in the
// list is what made the meta-layer read as broken rather than as a layer.
func TestSupervisorProducesNoWorkerAlerts(t *testing.T) {
	var alerts []Alert
	var cur []AgentStatus
	h := newHub(func() []AgentStatus { return cur }, 0, func(a Alert) { alerts = append(alerts, a) })
	h.renudge = time.Hour

	worker := AgentStatus{PaneID: "%7", Agent: "Claude Code", Loc: "api:0.0", Status: "working"}
	hq := AgentStatus{PaneID: "%5", Agent: "Claude Code", Loc: "HQ:0.0", Status: "working", Role: "supervisor"}

	cur = []AgentStatus{worker, hq}
	h.tick() // baseline snapshot — no alerts on first observation
	worker.Status, hq.Status = "waiting", "waiting"
	cur = []AgentStatus{worker, hq}
	h.tick()

	for _, a := range alerts {
		if a.Pane == "%5" {
			t.Errorf("the supervisor emitted a worker alert: %+v", a)
		}
	}
	if len(alerts) == 0 {
		t.Fatal("the WORKER's alert went missing — the gate must be role-scoped, not a blanket mute")
	}

	// ...and a supervisor finishing a turn must not push a "done" either.
	alerts = nil
	worker.Status, hq.Status = "working", "working"
	cur = []AgentStatus{worker, hq}
	h.tick()
	worker.Status, hq.Status = "idle", "idle"
	cur = []AgentStatus{worker, hq}
	h.tick()
	for _, a := range alerts {
		if a.Pane == "%5" {
			t.Errorf("the supervisor emitted a done alert: %+v", a)
		}
	}
}

// ?acts=1 has to reach the producer, or the phone's acts zone silently gets the whole
// mixed feed — which on a real machine is 3.9 hours of mostly wake plumbing where the
// day held 37 acts.
func TestHQEventsActsParamReachesTheProducer(t *testing.T) {
	var gotActs []bool
	s := hqTestServer(t, Deps{HQEvents: func(_ string, _ int, actsOnly bool) ([]byte, error) {
		gotActs = append(gotActs, actsOnly)
		return []byte(`[]`), nil
	}})
	for _, q := range []string{"?acts=1", "", "?acts=0", "?acts=yes"} {
		hqGet(t, s, "/api/hq/events"+q, "master")
	}
	// Only the exact opt-in narrows the feed: anything else must behave as it always did,
	// so a client that does not know the parameter is unaffected.
	if want := []bool{true, false, false, false}; !equalBools(gotActs, want) {
		t.Errorf("actsOnly per request = %v, want %v", gotActs, want)
	}
}

func equalBools(a, b []bool) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// errTest is a domain refusal, for the act test below.
var errTest = errors.New("no live entry")

// The knowledge endpoints (hq-knowledge-on-phone). The reads degrade to an empty base
// rather than an error, and the write door accepts exactly two verbs.

func TestHQKnowledgeAbsentIsAnEmptyBase(t *testing.T) {
	// A Mac with no HQ home is an ordinary machine; a client renders "nothing recorded".
	w := hqGet(t, hqTestServer(t, Deps{}), "/api/hq/knowledge", "master")
	var got struct {
		Entries []json.RawMessage `json:"entries"`
		Topics  []json.RawMessage `json:"topics"`
	}
	if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &got) != nil {
		t.Fatalf("status=%d body=%q; want 200 and an empty base", w.Code, w.Body.String())
	}
	if len(got.Entries) != 0 || len(got.Topics) != 0 {
		t.Errorf("want empty collections, got %+v", got)
	}
}

func TestHQKnowledgeEntryNeedsAnID(t *testing.T) {
	s := hqTestServer(t, Deps{
		HQKnowledgeEntry: func(id string) ([]byte, bool, error) {
			if id != "pitfalls/x" {
				return nil, false, nil
			}
			return []byte(`{"id":"pitfalls/x","body":"the lesson"}`), true, nil
		},
	})
	if w := hqGet(t, s, "/api/hq/knowledge/entry", "master"); w.Code != http.StatusBadRequest {
		t.Errorf("no id -> %d; want 400", w.Code)
	}
	if w := hqGet(t, s, "/api/hq/knowledge/entry?id=nope", "master"); w.Code != http.StatusNotFound {
		t.Errorf("unknown id -> %d; want 404", w.Code)
	}
	w := hqGet(t, s, "/api/hq/knowledge/entry?id=pitfalls/x", "master")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "the lesson") {
		t.Errorf("status=%d body=%q; want the entry with its body", w.Code, w.Body.String())
	}
}

func TestHQKnowledgeActClosesTheVerbList(t *testing.T) {
	var ran []string
	s := hqTestServer(t, Deps{
		HQKnowledgeAct: func(op, id, ref, why, revision string) error {
			ran = append(ran, op+" "+id+" "+ref+why+revision)
			if id == "" {
				return errTest
			}
			return nil
		},
	})
	post := func(body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/hq/knowledge/act", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer master")
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, req)
		return w
	}
	if w := post(`{"op":"land","id":"pitfalls/x","ref":"AGENTS.md","revision":"read-version"}`); w.Code != http.StatusOK {
		t.Errorf("land -> %d %s; want 200", w.Code, w.Body.String())
	}
	if w := post(`{"op":"retire","id":"pitfalls/x","why":"wrong"}`); w.Code != http.StatusOK {
		t.Errorf("retire -> %d; want 200", w.Code)
	}
	// hq-knowledge-engine: the two acts the screens gained — gtmux carries a promotion
	// for the audiences it can reach, and a promotion can be withdrawn.
	if w := post(`{"op":"carry","id":"pitfalls/x"}`); w.Code != http.StatusOK {
		t.Errorf("carry -> %d; want 200", w.Code)
	}
	if w := post(`{"op":"withdraw","id":"pitfalls/x","why":"not worth carrying"}`); w.Code != http.StatusOK {
		t.Errorf("withdraw -> %d; want 200", w.Code)
	}
	// A verb this surface has not decided a phone should have never reaches the ledger.
	if w := post(`{"op":"add","id":"pitfalls/x"}`); w.Code != http.StatusBadRequest {
		t.Errorf("add -> %d; want 400", w.Code)
	}
	// The domain's own refusal (a missing id, an unpromoted entry) surfaces as 400 with
	// its message, not as a 500.
	if w := post(`{"op":"land","revision":"read-version"}`); w.Code != http.StatusBadRequest {
		t.Errorf("land with no id -> %d; want 400", w.Code)
	}
	if w := post(`{"op":"land","id":"pitfalls/x","ref":"AGENTS.md"}`); w.Code != http.StatusBadRequest {
		t.Errorf("missing revision -> %d; want 400", w.Code)
	}
	if len(ran) == 0 || ran[0] != "land pitfalls/x AGENTS.mdread-version" {
		t.Errorf("lost revision: %v", ran)
	}
	if len(ran) != 5 {
		t.Errorf("the dep must see only the accepted verbs: %v", ran)
	}
}

// hq-console-history: the client asks for earlier sessions with ?earlier=N, and learns
// from a header whether one more exists before the oldest it was served.
func TestTranscriptStitchesEarlierSessionsOnRequest(t *testing.T) {
	var asked int
	s := hqTestServer(t, Deps{Transcript: func(_ string, earlier int) ([]byte, TranscriptMeta, error) {
		asked = earlier
		return []byte(`[{"prompt":"a","response":"b"}]`), TranscriptMeta{EarlierAvailable: earlier < 2}, nil
	}})
	w := hqGet(t, s, "/api/transcript?id=%251&earlier=1", "master")
	if asked != 1 {
		t.Errorf("earlier passed through = %d, want 1", asked)
	}
	if got := w.Header().Get("X-Gtmux-Earlier-Available"); got != "1" {
		t.Errorf("earlier-available header = %q, want 1", got)
	}
	w = hqGet(t, s, "/api/transcript?id=%251&earlier=2", "master")
	if got := w.Header().Get("X-Gtmux-Earlier-Available"); got != "" {
		t.Errorf("earlier-available header at the end of the chain = %q, want none", got)
	}
}

func TestHQKnowledgeETagGzipAndFiltering(t *testing.T) {
	oldest := 100
	s := hqTestServer(t, Deps{HQKnowledge: func() ([]byte, error) {
		oldest += 10
		pad := strings.Repeat("x", 1200)
		return json.Marshal(map[string]any{
			"entries": []map[string]any{
				{"id": "pitfalls/alias-noop", "topic": "pitfalls", "kind": "pitfalls", "title": "interactive alias makes rm noop " + pad},
				{"id": "workflows/release-tag", "topic": "workflows", "kind": "howto", "title": "release tag checklist"},
			},
			"topics": []map[string]any{
				{"name": "pitfalls", "count": 1, "builtin": true},
				{"name": "workflows", "count": 1, "builtin": true},
			},
			"promotions": map[string]any{"pending": 1, "oldest_sec": oldest},
			"candidates": map[string]any{"pending": 2, "oldest_sec": oldest + 5},
		})
	}})

	// 1. Initial 200 carries Cache-Control: no-store and ETag.
	w1 := hqGet(t, s, "/api/hq/knowledge", "master")
	if w1.Code != http.StatusOK {
		t.Fatalf("initial status = %d; want 200", w1.Code)
	}
	if cc := w1.Header().Get("Cache-Control"); cc != "no-store" {
		t.Errorf("Cache-Control = %q; want no-store", cc)
	}
	etag := w1.Header().Get("ETag")
	if etag == "" {
		t.Fatal("missing ETag header")
	}

	// 2. Matching If-None-Match returns 304 Not Modified even though oldest_sec advanced.
	req2 := httptest.NewRequest(http.MethodGet, "/api/hq/knowledge", nil)
	req2.Header.Set("Authorization", "Bearer master")
	req2.Header.Set("If-None-Match", etag)
	w2 := httptest.NewRecorder()
	s.Handler().ServeHTTP(w2, req2)
	if w2.Code != http.StatusNotModified {
		t.Fatalf("conditional status = %d; want 304", w2.Code)
	}
	if w2.Body.Len() != 0 {
		t.Errorf("304 response must have empty body, got %d bytes", w2.Body.Len())
	}

	// 3. Accept-Encoding: gzip returns valid gzipped JSON.
	req3 := httptest.NewRequest(http.MethodGet, "/api/hq/knowledge", nil)
	req3.Header.Set("Authorization", "Bearer master")
	req3.Header.Set("Accept-Encoding", "gzip")
	w3 := httptest.NewRecorder()
	s.Handler().ServeHTTP(w3, req3)
	if w3.Code != http.StatusOK {
		t.Fatalf("gzip status = %d; want 200", w3.Code)
	}
	if ce := w3.Header().Get("Content-Encoding"); ce != "gzip" {
		t.Fatalf("Content-Encoding = %q; want gzip", ce)
	}
	gz, err := gzip.NewReader(w3.Body)
	if err != nil {
		t.Fatalf("gzip reader: %v", err)
	}
	plain, err := io.ReadAll(gz)
	_ = gz.Close()
	if err != nil {
		t.Fatalf("gzip read: %v", err)
	}
	var decoded struct {
		Entries []struct {
			ID string `json:"id"`
		} `json:"entries"`
	}
	if err := json.Unmarshal(plain, &decoded); err != nil || len(decoded.Entries) != 2 {
		t.Fatalf("decoded gzipped payload = %+v %v", decoded, err)
	}

	// 4. Optional ?topic=&kind=&q= filtering returns only matching entries.
	w4 := hqGet(t, s, "/api/hq/knowledge?topic=pitfalls&kind=pitfalls&q=alias", "master")
	if w4.Code != http.StatusOK {
		t.Fatalf("filtered status = %d; want 200", w4.Code)
	}
	var filtered struct {
		Entries []struct {
			ID string `json:"id"`
		} `json:"entries"`
	}
	if err := json.Unmarshal(w4.Body.Bytes(), &filtered); err != nil {
		t.Fatalf("filtered json: %v", err)
	}
	if len(filtered.Entries) != 1 || filtered.Entries[0].ID != "pitfalls/alias-noop" {
		t.Fatalf("filtered entries = %+v; want only pitfalls/alias-noop", filtered.Entries)
	}
}

func TestKBU001KnowledgeBodySearchAndCandidates(t *testing.T) {
	payload := `{
		"entries": [
			{"id":"pitfalls/alpha","topic":"pitfalls","title":"Generic title","kind":"pitfalls"},
			{"id":"workflows/beta","topic":"workflows","title":"Release checklist","kind":"howto"}
		],
		"topics": [
			{"name":"pitfalls","count":1,"builtin":true},
			{"name":"workflows","count":1,"builtin":true}
		],
		"promotions": {"pending":0},
		"candidates": {"pending":2,"oldest_sec":120},
		"candidate_items": [
			{"key":"pitfalls/cand-1","topic":"pitfalls","lesson":"Check disk space before running jest","at":1796114000},
			{"key":"workflows/cand-2","topic":"workflows","lesson":"Prefer transcript_full.jsonl for agy","at":1796114500}
		]
	}`
	s := hqTestServer(t, Deps{
		HQKnowledge: func() ([]byte, error) { return []byte(payload), nil },
		HQKnowledgeBodyMatch: func(q string) (map[string]bool, error) {
			if strings.Contains(strings.ToLower(q), "reconcile-flag") {
				return map[string]bool{"pitfalls/alpha": true}, nil
			}
			return map[string]bool{}, nil
		},
	})

	// 1. Body-only query matches pitfalls/alpha via HQKnowledgeBodyMatch even though its title has no match.
	w := hqGet(t, s, "/api/hq/knowledge?q=reconcile-flag", "master")
	if w.Code != http.StatusOK {
		t.Fatalf("body search status = %d; want 200", w.Code)
	}
	var res struct {
		Entries []struct {
			ID string `json:"id"`
		} `json:"entries"`
		CandidateItems []struct {
			Key    string `json:"key"`
			Lesson string `json:"lesson"`
		} `json:"candidate_items"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(res.Entries) != 1 || res.Entries[0].ID != "pitfalls/alpha" {
		t.Fatalf("body search entries = %+v; want only pitfalls/alpha", res.Entries)
	}
	if len(res.CandidateItems) != 2 || res.CandidateItems[0].Key != "pitfalls/cand-1" {
		t.Fatalf("candidate_items = %+v; want 2 items", res.CandidateItems)
	}

	// 2. Non-matching query excludes non-matching entries.
	w2 := hqGet(t, s, "/api/hq/knowledge?q=unmatched-needle", "master")
	if w2.Code != http.StatusOK {
		t.Fatalf("unmatched status = %d; want 200", w2.Code)
	}
	var res2 struct {
		Entries []struct {
			ID string `json:"id"`
		} `json:"entries"`
	}
	if err := json.Unmarshal(w2.Body.Bytes(), &res2); err != nil {
		t.Fatalf("unmarshal2: %v", err)
	}
	if len(res2.Entries) != 0 {
		t.Fatalf("unmatched entries = %+v; want empty", res2.Entries)
	}
}
