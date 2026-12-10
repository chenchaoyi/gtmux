package server

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/chenchaoyi/gtmux/internal/diag"
)

// writeRaw sends an already-marshaled JSON body.
func writeRaw(w http.ResponseWriter, b []byte) {
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(b)
}

// Serving what only the SUPERVISOR knows (hq-command-page).
//
// The radar answers "what is true right now, per session". These two endpoints answer the
// questions it structurally cannot: what does the supervisor THINK is going on (its
// situation board — the one considered synthesis anywhere in the product), and what has
// HAPPENED (the severity-tagged event ledger). Without them a remote HQ page has nothing
// to show but a second copy of the radar, which is exactly the page this change replaces.
//
// Both are OWNER surfaces, refused to a guest for the same reason /api/digest and
// /api/usage are: they carry the whole fleet and the supervisor's private assessment,
// neither of which is part of a scoped share.

// hqEventsDefaultLimit / hqEventsMaxLimit bound the ledger slice. A phone renders a feed,
// not a log file, and an unbounded response over a tunnel is the client's problem to
// download and the server's to marshal.
const (
	hqEventsDefaultLimit = 40
	hqEventsMaxLimit     = 200
)

// hqBoardResponse is the shape of GET /api/hq/board. Exists is explicit so a client can
// say "the supervisor keeps no board yet" instead of guessing from an empty string.
type hqBoardResponse struct {
	Exists    bool   `json:"exists"`
	UpdatedAt int64  `json:"updated_at,omitempty"` // unix secs the board was last written
	Text      string `json:"text,omitempty"`
}

// handleHQBoard serves the supervisor's situation board, read-only.
func (s *Server) handleHQBoard(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeJSON(w, http.StatusMethodNotAllowed, errBody("method not allowed"))
		return
	}
	if callerScope(r.Context()) == scopeGuest {
		writeJSON(w, http.StatusForbidden, errBody("forbidden: not shared"))
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	if s.deps.HQBoardJSON != nil {
		b, err := s.deps.HQBoardJSON()
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, errBody(err.Error()))
			return
		}
		writeRaw(w, b)
		return
	}
	// A missing dependency and a missing board are the same answer to the client, so
	// neither is an error: the page degrades to its deterministic assessment line.
	if s.deps.HQBoard == nil {
		writeJSON(w, http.StatusOK, hqBoardResponse{})
		return
	}
	text, mod, ok := s.deps.HQBoard()
	if !ok {
		writeJSON(w, http.StatusOK, hqBoardResponse{})
		return
	}
	writeJSON(w, http.StatusOK, hqBoardResponse{Exists: true, UpdatedAt: mod, Text: text})
}

// handleHQEvents serves the event ledger at a severity floor, newest first.
func (s *Server) handleHQEvents(w http.ResponseWriter, r *http.Request) {
	if callerScope(r.Context()) == scopeGuest {
		writeJSON(w, http.StatusForbidden, errBody("forbidden: not shared"))
		return
	}
	if s.deps.HQEvents == nil {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte("[]"))
		return
	}
	// ?acts=1 narrows the feed to what the SUPERVISION did. It is additive: a client that
	// does not send it sees exactly the feed it always saw.
	acts := r.URL.Query().Get("acts") == "1"
	b, err := s.deps.HQEvents(r.URL.Query().Get("severity"), hqEventsLimit(r.URL.Query().Get("limit")), acts)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errBody("events error"))
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(b)
}

// hqEventsLimit parses ?limit, clamping to [1, hqEventsMaxLimit]; anything unparseable or
// non-positive falls back to the default rather than being rejected — a feed request with
// a junk limit should still render a feed.
func hqEventsLimit(raw string) int {
	n, err := strconv.Atoi(raw)
	if err != nil || n <= 0 {
		return hqEventsDefaultLimit
	}
	if n > hqEventsMaxLimit {
		return hqEventsMaxLimit
	}
	return n
}

// The knowledge base, remotely (hq-knowledge-on-phone).
//
// Same OWNER rule as the board and the ledger above, for the same reason: the base is the
// supervisor's private assessment of how this machine works, not part of a scoped share.
//
// Reads are split index/detail on size: a few hundred entries with bodies is megabytes
// over a tunnel, and the same identities without them are tens of kilobytes. Writes carry
// exactly two verbs — `land` and `retire` — because those are the two a phone can honestly
// perform in one short line. `add` and `supersede` need prose, and prose typed on a phone
// is how a knowledge base fills with entries nobody wants to read.

// KnowledgeActRequest is the request shape of POST /api/hq/knowledge/act.
type KnowledgeActRequest struct {
	Op       string `json:"op"`                  // land | retire | carry | withdraw | promote | dismiss | sync | confirm
	ID       string `json:"id,omitempty"`        // entry id or candidate key (for dismiss)
	Ref      string `json:"ref,omitempty"`       // land: where it landed
	Why      string `json:"why,omitempty"`       // retire / withdraw / promote / dismiss reason
	Revision string `json:"revision,omitempty"`  // land: the revision the reader confirmed
	Audience string `json:"audience,omitempty"`  // promote: hq | machine | repo | everyone
	Repo     string `json:"repo,omitempty"`      // promote: repo path when audience=="repo"
	CarryNow bool   `json:"carry_now,omitempty"` // promote: immediately carry into target carrier
}

// KnowledgeActResult carries optional additive receipts returned by POST /api/hq/knowledge/act.
type KnowledgeActResult struct {
	Ref  string `json:"ref,omitempty"`
	Sync any    `json:"sync,omitempty"`
}

type knowledgeCaptureRequest struct {
	Topic  string `json:"topic"`
	Lesson string `json:"lesson"`
}

// filterKnowledgeIndex applies optional ?topic=, ?kind=, ?scope=, and ?q= filters to a
// marshaled KnowledgeIndexPayload JSON while preserving all top-level metadata fields.
// When ?q= is set, metadata matches rank ahead of body-only matches.
func filterKnowledgeIndex(raw []byte, topic, kind, scope, q string, bodyMatches map[string]bool) ([]byte, error) {
	if topic == "" && kind == "" && scope == "" && q == "" {
		return raw, nil
	}
	var payload map[string]any
	if err := json.Unmarshal(raw, &payload); err != nil {
		return raw, nil
	}
	entries, ok := payload["entries"].([]any)
	if !ok {
		return raw, nil
	}
	terms := strings.Fields(strings.ToLower(strings.TrimSpace(q)))
	metaMatched := make([]any, 0, len(entries))
	bodyOnly := make([]any, 0)
	for _, item := range entries {
		row, ok := item.(map[string]any)
		if !ok {
			continue
		}
		if topic != "" {
			if s, _ := row["topic"].(string); s != topic {
				continue
			}
		}
		if kind != "" {
			if s, _ := row["kind"].(string); s != kind {
				continue
			}
		}
		if scope != "" {
			switch scope {
			case "rules":
				aud, _ := row["audience"].(string)
				prom, _ := row["promoted_at"].(float64)
				land, _ := row["landed_at"].(float64)
				if aud == "" && prom == 0 && land == 0 {
					continue
				}
			case "vault":
				sens, _ := row["sensitive"].(bool)
				enc, _ := row["encrypted"].(bool)
				if !sens && !enc {
					continue
				}
			case "tools":
				hasTool, _ := row["has_tool"].(bool)
				if !hasTool {
					continue
				}
			}
		}
		if len(terms) > 0 {
			id, _ := row["id"].(string)
			var sb strings.Builder
			for _, field := range []string{"id", "title", "alt_title", "topic", "kind", "snippet", "alt_snippet"} {
				if s, _ := row[field].(string); s != "" {
					sb.WriteString(strings.ToLower(s))
					sb.WriteByte(' ')
				}
			}
			if tags, ok := row["tags"].([]any); ok {
				for _, tv := range tags {
					if s, _ := tv.(string); s != "" {
						sb.WriteString(strings.ToLower(s))
						sb.WriteByte(' ')
					}
				}
			}
			hay := sb.String()
			inMeta := true
			for _, term := range terms {
				if !strings.Contains(hay, term) {
					inMeta = false
					break
				}
			}
			if inMeta {
				metaMatched = append(metaMatched, row)
				continue
			}
			if bodyMatches != nil && bodyMatches[id] {
				bodyOnly = append(bodyOnly, row)
			}
			continue
		}
		metaMatched = append(metaMatched, row)
	}
	payload["entries"] = append(metaMatched, bodyOnly...)
	return json.Marshal(payload)
}

// knowledgeETag computes a stable content ETag for /api/hq/knowledge, ignoring
// wall-clock oldest_sec drift so idle 30s polls return 304 Not Modified until an
// entry, topic, promotion, or candidate actually changes.
func knowledgeETag(raw []byte) string {
	hashInput := raw
	var payload map[string]any
	if json.Unmarshal(raw, &payload) == nil {
		for _, k := range []string{"promotions", "candidates"} {
			if q, ok := payload[k].(map[string]any); ok {
				delete(q, "oldest_sec")
			}
		}
		if stable, err := json.Marshal(payload); err == nil {
			hashInput = stable
		}
	}
	sum := sha256.Sum256(hashInput)
	return `"kb-` + hex.EncodeToString(sum[:8]) + `"`
}

func etagMatches(header, etag string) bool {
	if header == "" || etag == "" {
		return false
	}
	for _, part := range strings.Split(header, ",") {
		p := strings.TrimSpace(part)
		p = strings.TrimPrefix(p, "W/")
		if p == "*" || p == etag {
			return true
		}
	}
	return false
}

// handleHQKnowledge serves the index — every live entry's identity and state, no bodies.
func (s *Server) handleHQKnowledge(w http.ResponseWriter, r *http.Request) {
	if callerScope(r.Context()) == scopeGuest {
		writeJSON(w, http.StatusForbidden, errBody("forbidden: not shared"))
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	// No dependency and no knowledge base are the same answer to a client, so neither is
	// an error: it renders "nothing recorded yet" either way.
	var b []byte
	if s.deps.HQKnowledge == nil {
		b = []byte(`{"entries":[],"topics":[],"promotions":{"pending":0},"candidates":{"pending":0}}`)
	} else {
		var err error
		b, err = s.deps.HQKnowledge()
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, errBody("knowledge unavailable"))
			return
		}
	}
	q := r.URL.Query()
	queryText := strings.TrimSpace(q.Get("q"))
	var bodyMatches map[string]bool
	if queryText != "" && s.deps.HQKnowledgeBodyMatch != nil {
		if m, err := s.deps.HQKnowledgeBodyMatch(queryText); err == nil {
			bodyMatches = m
		}
	}
	filtered, err := filterKnowledgeIndex(b, q.Get("topic"), q.Get("kind"), q.Get("scope"), queryText, bodyMatches)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errBody("knowledge unavailable"))
		return
	}
	etag := knowledgeETag(filtered)
	w.Header().Set("ETag", etag)
	w.Header().Set("Vary", "Accept-Encoding")
	if etagMatches(r.Header.Get("If-None-Match"), etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	if len(filtered) >= 1024 && strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
		var buf bytes.Buffer
		gz := gzip.NewWriter(&buf)
		if _, err := gz.Write(filtered); err == nil && gz.Close() == nil {
			w.Header().Set("Content-Encoding", "gzip")
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(buf.Bytes())
			return
		}
	}
	writeRaw(w, filtered)
}

// handleHQKnowledgeEntry serves one entry, with its body.
// Passing reveal=0 skips decrypting sensitive/encrypted entries so GUI readers can mask them
// by default until the owner explicitly asks to reveal.
func (s *Server) handleHQKnowledgeEntry(w http.ResponseWriter, r *http.Request) {
	if callerScope(r.Context()) == scopeGuest {
		writeJSON(w, http.StatusForbidden, errBody("forbidden: not shared"))
		return
	}
	id := r.URL.Query().Get("id")
	if id == "" {
		writeJSON(w, http.StatusBadRequest, errBody("id required"))
		return
	}
	revealParam := strings.TrimSpace(strings.ToLower(r.URL.Query().Get("reveal")))
	reveal := revealParam != "0" && revealParam != "false"
	var (
		b   []byte
		ok  bool
		err error
	)
	switch {
	case s.deps.HQKnowledgeEntryWithReveal != nil:
		b, ok, err = s.deps.HQKnowledgeEntryWithReveal(id, reveal)
	case s.deps.HQKnowledgeEntry != nil:
		b, ok, err = s.deps.HQKnowledgeEntry(id)
	default:
		writeJSON(w, http.StatusNotFound, errBody("no such entry"))
		return
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errBody("knowledge unavailable"))
		return
	}
	if !ok {
		writeJSON(w, http.StatusNotFound, errBody("no such entry"))
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeRaw(w, b)
}

// handleHQKnowledgeHealth serves owner-only KMS health: carrier sync, 24 KiB rule budgets,
// lint counts + top escalation suggestions, and sensitive vault custody status.
func (s *Server) handleHQKnowledgeHealth(w http.ResponseWriter, r *http.Request) {
	if callerScope(r.Context()) == scopeGuest {
		writeJSON(w, http.StatusForbidden, errBody("forbidden: not shared"))
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	if s.deps.HQKnowledgeHealth == nil {
		writeRaw(w, []byte(`{"carriers":[],"budgets":{"limit_bytes":24576},"lint":{"counts":{}},"vault":{}}`))
		return
	}
	b, err := s.deps.HQKnowledgeHealth()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errBody("knowledge health unavailable"))
		return
	}
	writeRaw(w, b)
}

// handleHQKnowledgeCapture queues a captured lesson into the pending-distill spool.
func (s *Server) handleHQKnowledgeCapture(w http.ResponseWriter, r *http.Request) {
	if callerScope(r.Context()) == scopeGuest {
		writeJSON(w, http.StatusForbidden, errBody("forbidden: not shared"))
		return
	}
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, errBody("POST required"))
		return
	}
	var req knowledgeCaptureRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, errBody("bad request body"))
		return
	}
	if s.deps.HQKnowledgeCapture == nil {
		writeJSON(w, http.StatusServiceUnavailable, errBody("knowledge capture unavailable"))
		return
	}
	var raw []byte
	err := diag.As(actorOf(r.Context()), func() error {
		var cerr error
		raw, cerr = s.deps.HQKnowledgeCapture(req.Topic, req.Lesson)
		return cerr
	})
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errBody(err.Error()))
		return
	}
	var cand any
	_ = json.Unmarshal(raw, &cand)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "candidate": cand})
}

// ErrKnowledgeConflict marks an optimistic CAS base_revision mismatch on knowledge revise.
var ErrKnowledgeConflict = errors.New("revision conflict")

// KnowledgeReviseRequest is the JSON payload for POST /api/hq/knowledge/revise.
type KnowledgeReviseRequest struct {
	ID           string   `json:"id"`
	BaseRevision string   `json:"base_revision"`
	Title        string   `json:"title"`
	Body         string   `json:"body"`
	AltLang      string   `json:"alt_lang,omitempty"`
	AltTitle     string   `json:"alt_title,omitempty"`
	AltBody      string   `json:"alt_body,omitempty"`
	Why          string   `json:"why,omitempty"`
	Evidence     []string `json:"evidence,omitempty"`
}

// KnowledgeReviseResult is returned on a committed CAS revision.
type KnowledgeReviseResult struct {
	ProposalID      string   `json:"proposal_id"`
	Committed       bool     `json:"committed"`
	AlreadyApplied  bool     `json:"already_applied,omitempty"`
	Entries         []string `json:"entries"`
	PendingCarriers []string `json:"pending_carriers,omitempty"`
}

// handleHQKnowledgeRevise performs an optimistic CAS edit on a live knowledge entry.
func (s *Server) handleHQKnowledgeRevise(w http.ResponseWriter, r *http.Request) {
	if callerScope(r.Context()) == scopeGuest {
		writeJSON(w, http.StatusForbidden, errBody("forbidden: not shared"))
		return
	}
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, errBody("POST required"))
		return
	}
	var req KnowledgeReviseRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 512*1024)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, errBody("bad request body"))
		return
	}
	if strings.TrimSpace(req.ID) == "" || strings.TrimSpace(req.BaseRevision) == "" || strings.TrimSpace(req.Title) == "" {
		writeJSON(w, http.StatusBadRequest, errBody("revise needs id, base_revision, and title"))
		return
	}
	if s.deps.HQKnowledgeRevise == nil {
		writeJSON(w, http.StatusServiceUnavailable, errBody("knowledge revise unavailable"))
		return
	}
	var res KnowledgeReviseResult
	err := diag.As(actorOf(r.Context()), func() error {
		var rerr error
		res, rerr = s.deps.HQKnowledgeRevise(req)
		return rerr
	})
	if err != nil {
		if errors.Is(err, ErrKnowledgeConflict) {
			writeJSON(w, http.StatusConflict, errBody(err.Error()))
			return
		}
		writeJSON(w, http.StatusBadRequest, errBody(err.Error()))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":               true,
		"proposal_id":      res.ProposalID,
		"committed":        res.Committed,
		"already_applied":  res.AlreadyApplied,
		"entries":          res.Entries,
		"pending_carriers": res.PendingCarriers,
	})
}

// handleHQKnowledgeHistory returns read-only revision history for one entry ID.
func (s *Server) handleHQKnowledgeHistory(w http.ResponseWriter, r *http.Request) {
	if callerScope(r.Context()) == scopeGuest {
		writeJSON(w, http.StatusForbidden, errBody("forbidden: not shared"))
		return
	}
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, errBody("GET required"))
		return
	}
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	if id == "" {
		writeJSON(w, http.StatusBadRequest, errBody("id required"))
		return
	}
	if s.deps.HQKnowledgeHistory == nil {
		writeJSON(w, http.StatusServiceUnavailable, errBody("knowledge history unavailable"))
		return
	}
	reveal := r.URL.Query().Get("reveal") == "1" || r.URL.Query().Get("reveal") == "true"
	b, err := s.deps.HQKnowledgeHistory(id, reveal)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errBody(err.Error()))
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeRaw(w, b)
}

// handleHQKnowledgeAct performs one of the closed remote governance mutations:
// land, retire, carry, withdraw, promote, dismiss, sync, and confirm.
func (s *Server) handleHQKnowledgeAct(w http.ResponseWriter, r *http.Request) {
	if callerScope(r.Context()) == scopeGuest {
		writeJSON(w, http.StatusForbidden, errBody("forbidden: not shared"))
		return
	}
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, errBody("POST required"))
		return
	}
	var act KnowledgeActRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&act); err != nil {
		writeJSON(w, http.StatusBadRequest, errBody("bad request body"))
		return
	}
	if s.deps.HQKnowledgeActExt == nil && s.deps.HQKnowledgeAct == nil {
		writeJSON(w, http.StatusServiceUnavailable, errBody("knowledge unavailable"))
		return
	}
	switch act.Op {
	case "land", "retire", "carry", "withdraw", "promote", "dismiss", "sync", "confirm":
	default:
		writeJSON(w, http.StatusBadRequest, errBody("unknown op (land|retire|carry|withdraw|promote|dismiss|sync|confirm)"))
		return
	}
	if act.Op == "land" && strings.TrimSpace(act.Revision) == "" {
		writeJSON(w, http.StatusBadRequest, errBody("land needs the revision read with the entry; refresh and confirm again"))
		return
	}
	var res KnowledgeActResult
	err := diag.As(actorOf(r.Context()), func() error {
		if s.deps.HQKnowledgeActExt != nil {
			var aerr error
			res, aerr = s.deps.HQKnowledgeActExt(act)
			return aerr
		}
		return s.deps.HQKnowledgeAct(act.Op, act.ID, act.Ref, act.Why, act.Revision)
	})
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errBody(err.Error()))
		return
	}
	out := map[string]any{"ok": true}
	if res.Ref != "" {
		out["ref"] = res.Ref
	}
	if res.Sync != nil {
		out["sync"] = res.Sync
	}
	writeJSON(w, http.StatusOK, out)
}

// handleHQMemory serves the supervisor's whole memory as one archive.
//
// OWNER ONLY, and not because of a convention: this is the board, the knowledge base and
// the operator's own LOCAL.md in one file — every project detail the supervisor has
// written down for months. A guest link is for watching a pane, and nothing about being
// handed one implies being handed this.
//
// Streamed straight to the response. It is megabytes, and buffering it would hold that
// in a daemon whose job the rest of the day is serving rows of JSON.
func (s *Server) handleHQMemory(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		writeJSON(w, http.StatusMethodNotAllowed, errBody("GET required"))
		return
	}
	if callerScope(r.Context()) == scopeGuest {
		writeJSON(w, http.StatusForbidden, errBody("forbidden: not shared"))
		return
	}
	if s.deps.HQMemory == nil {
		writeJSON(w, http.StatusNotFound, errBody("no supervisor memory on this machine"))
		return
	}
	name := "gtmux-hq-" + time.Now().Format("20060102") + ".tar.gz"
	w.Header().Set("Content-Type", "application/gzip")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	// No Content-Length: the archive is produced as it is written, and a wrong length
	// is worse than none — a client would truncate a good backup and believe it.
	// The headers are already out by the time this can fail, so there is no clean error
	// response to give. What protects the client is the ABSENT Content-Length above: the
	// stream is chunked, and a chunked body cut short is detectable as incomplete.
	output := &archiveOutput{Writer: w}
	if _, err := s.deps.HQMemory(output); err != nil {
		// Headers may already be committed. Preserve the actual HTTP status while
		// preventing a truncated export from being audited as successful.
		setAccessFailed(r)
		lg.Warn("archive.export", "HQ archive generation failed", "error", err)
		if !output.started {
			w.Header().Del("Content-Disposition")
			writeJSON(w, http.StatusInternalServerError, errBody("HQ archive unavailable"))
		}
	}
}

// HQMemory's returned count need not count HTTP bytes (a failed packer may return
// zero after writing a gzip header). Observe writes instead of guessing whether
// it is still safe to send a JSON error response.
type archiveOutput struct {
	io.Writer
	started bool
}

func (w *archiveOutput) Write(p []byte) (int, error) {
	w.started = true
	return w.Writer.Write(p)
}
