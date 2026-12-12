package server

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/chenchaoyi/gtmux/internal/state"
)

const (
	// KindHQHighlight is the PushIntent.Kind used for HQ-authored dynamic summary pushes.
	KindHQHighlight = "hq-highlight"

	// DefaultHQNotifyMaxPerHour bounds routine HQ highlight pushes per rolling 60m window.
	DefaultHQNotifyMaxPerHour = 3
	// DefaultHQNotifyDedupSec suppresses identical matter/content highlights within 2 hours.
	DefaultHQNotifyDedupSec int64 = 7200
)

// HQNotifyRequest is the payload accepted by master-only POST /api/hq/notify.
type HQNotifyRequest struct {
	Title      string `json:"title"`
	Body       string `json:"body"`
	Pane       string `json:"pane,omitempty"`
	SessionID  string `json:"session_id,omitempty"`
	HomeID     string `json:"home_id,omitempty"`
	MatterID   string `json:"matter_id,omitempty"`
	ProposalID string `json:"proposal_id,omitempty"`
	Urgency    string `json:"urgency,omitempty"`   // normal | high | critical
	HarmTier   string `json:"harm_tier,omitempty"` // low | medium | high (optional; low respects final-slot reservation)
	AwayOnly   bool   `json:"away_only,omitempty"`
}

// HQNotifyResult is the structured JSON response from POST /api/hq/notify.
type HQNotifyResult struct {
	Sent       int    `json:"sent"`
	Suppressed bool   `json:"suppressed"`
	Reason     string `json:"reason,omitempty"`
	Channel    string `json:"channel"`
	DedupKey   string `json:"dedup_key,omitempty"`
	Presence   string `json:"presence,omitempty"`
}

// HQNotifyLedger tracks rolling hourly sends and recent dedup timestamps on disk.
type HQNotifyLedger struct {
	SentAt  []int64          `json:"sent_at,omitempty"`
	DedupAt map[string]int64 `json:"dedup_at,omitempty"`
}

// HQNotifyGateInput holds all inputs for the pure HQ highlight gating decision.
type HQNotifyGateInput struct {
	Req         HQNotifyRequest
	Now         int64
	QuietActive bool   // true when manual quiet or hqSchedule quiet hours raise threshold to Critical
	Presence    string // deep_focus | breakpoint | available | away | ""
	MaxPerHour  int    // <=0 defaults to DefaultHQNotifyMaxPerHour
	DedupSec    int64  // <=0 defaults to DefaultHQNotifyDedupSec
	Ledger      HQNotifyLedger
}

// HQNotifyGateVerdict is the deterministic output of EvaluateHQNotifyGate.
type HQNotifyGateVerdict struct {
	Allow    bool
	Reason   string
	DedupKey string
	Next     HQNotifyLedger
}

// HQNotifyDedupKey computes a stable dedup key for an HQ highlight request.
func HQNotifyDedupKey(req HQNotifyRequest) string {
	if id := strings.TrimSpace(req.MatterID); id != "" {
		return "matter:" + id
	}
	if id := strings.TrimSpace(req.ProposalID); id != "" {
		return "proposal:" + id
	}
	raw := strings.ToLower(strings.TrimSpace(req.Pane) + "|" + strings.TrimSpace(req.SessionID) + "|" + strings.TrimSpace(req.Title))
	sum := sha256.Sum256([]byte(raw))
	return "msg:" + hex.EncodeToString(sum[:8])
}

// EvaluateHQNotifyGate enforces quiet hours, DeepFocus suppression, away-only opt-in,
// rolling 1-hour rate cap, and per-key dedup cooldown purely and deterministically.
func EvaluateHQNotifyGate(in HQNotifyGateInput) HQNotifyGateVerdict {
	maxPerHour := in.MaxPerHour
	if maxPerHour <= 0 {
		maxPerHour = DefaultHQNotifyMaxPerHour
	}
	dedupSec := in.DedupSec
	if dedupSec <= 0 {
		dedupSec = DefaultHQNotifyDedupSec
	}
	now := in.Now
	if now <= 0 {
		now = time.Now().Unix()
	}

	// Prune stale entries from a fresh copy of the ledger.
	next := HQNotifyLedger{DedupAt: map[string]int64{}}
	for _, ts := range in.Ledger.SentAt {
		if ts > 0 && now-ts < 3600 && ts <= now+60 {
			next.SentAt = append(next.SentAt, ts)
		}
	}
	for k, ts := range in.Ledger.DedupAt {
		if ts > 0 && now-ts < dedupSec && ts <= now+60 {
			next.DedupAt[k] = ts
		}
	}

	key := HQNotifyDedupKey(in.Req)
	urgency := strings.ToLower(strings.TrimSpace(in.Req.Urgency))
	harmTier := strings.ToLower(strings.TrimSpace(in.Req.HarmTier))
	isCritical := urgency == "critical"

	if in.QuietActive && !isCritical {
		return HQNotifyGateVerdict{Allow: false, Reason: "quiet-hours", DedupKey: key, Next: next}
	}
	if in.Presence == "deep_focus" && !isCritical {
		return HQNotifyGateVerdict{Allow: false, Reason: "deep-focus", DedupKey: key, Next: next}
	}
	if in.Req.AwayOnly && in.Presence != "away" && !isCritical {
		return HQNotifyGateVerdict{Allow: false, Reason: "not-away", DedupKey: key, Next: next}
	}
	if !isCritical {
		if last, ok := next.DedupAt[key]; ok && now-last < dedupSec {
			return HQNotifyGateVerdict{Allow: false, Reason: "dedup-cooldown", DedupKey: key, Next: next}
		}
		if len(next.SentAt) >= maxPerHour {
			return HQNotifyGateVerdict{Allow: false, Reason: "rate-limited", DedupKey: key, Next: next}
		}
		// Reserve the final hourly slot against low-harm routine chatter so high-impact
		// alerts retain delivery capacity within the rolling hour (Proactive HQ Phase 5).
		if maxPerHour >= 2 && harmTier == "low" && len(next.SentAt) >= maxPerHour-1 {
			return HQNotifyGateVerdict{Allow: false, Reason: "harm-budget-reserved", DedupKey: key, Next: next}
		}
	}

	next.SentAt = append(next.SentAt, now)
	next.DedupAt[key] = now
	return HQNotifyGateVerdict{Allow: true, DedupKey: key, Next: next}
}

func hqNotifyLedgerPath() string {
	return state.StorePath("hq-notify-ledger.json")
}

func loadHQNotifyLedger() HQNotifyLedger {
	b, err := os.ReadFile(hqNotifyLedgerPath())
	if err != nil {
		return HQNotifyLedger{DedupAt: map[string]int64{}}
	}
	var l HQNotifyLedger
	if err := json.Unmarshal(b, &l); err != nil {
		return HQNotifyLedger{DedupAt: map[string]int64{}}
	}
	if l.DedupAt == nil {
		l.DedupAt = map[string]int64{}
	}
	return l
}

func saveHQNotifyLedger(l HQNotifyLedger) {
	b, err := json.Marshal(l)
	if err != nil {
		return
	}
	_ = state.WritePrivateFile(hqNotifyLedgerPath(), b)
}

// PushHQHighlight delivers an HQ-authored dynamic summary push to all eligible
// registered devices using KindHQHighlight ("hq-highlight").
func (p *PushManager) PushHQHighlight(req HQNotifyRequest, dedupKey string) int {
	if p == nil {
		return 0
	}
	serverID := p.effectiveServerID()
	interruption := "active"
	if strings.EqualFold(strings.TrimSpace(req.Urgency), "high") || strings.EqualFold(strings.TrimSpace(req.Urgency), "critical") {
		interruption = "time-sensitive"
	}
	pane := strings.TrimSpace(req.Pane)
	if pane == "" && strings.TrimSpace(req.SessionID) == "" {
		// Encode HQ workspace destination when no specific pane/session is attached.
		if mid := strings.TrimSpace(req.MatterID); mid != "" {
			pane = "hq:matter:" + mid
		} else if pid := strings.TrimSpace(req.ProposalID); pid != "" {
			pane = "hq:proposal:" + pid
		} else {
			pane = "hq:overview"
		}
	}
	tried := 0
	nowUnix := p.nowTime().Unix()
	for _, d := range p.Tokens() {
		if !p.sendableToken(d) || !d.wants(KindHQHighlight) || d.SnoozeUntil > nowUnix {
			continue
		}
		tried++
		p.sendNotification(PushIntent{
			Token:             d.Token,
			Platform:          d.Platform,
			Env:               d.Env,
			Title:             strings.TrimSpace(req.Title),
			Body:              strings.TrimSpace(req.Body),
			Subtitle:          p.serverName,
			Pane:              pane,
			Kind:              KindHQHighlight,
			CollapseID:        dedupKey,
			ThreadID:          KindHQHighlight,
			InterruptionLevel: interruption,
			ServerID:          serverID,
			SessionID:         strings.TrimSpace(req.SessionID),
			HomeID:            strings.TrimSpace(req.HomeID),
		})
	}
	return tried
}

// ErrBadRequest flags client validation failures returned by server deps so HTTP
// handlers emit 400 Bad Request while storage/unexpected errors emit 500.
var ErrBadRequest = errors.New("bad request")

// HQProposalActRequest is the wire payload for POST /api/hq/proposals/act.
type HQProposalActRequest struct {
	ID       string `json:"id"`
	Action   string `json:"action"` // approve | defer | dismiss | always
	Reason   string `json:"reason,omitempty"`
	DeferSec int64  `json:"defer_sec,omitempty"`
}

func (s *Server) handleHQProposals(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, errBody("method not allowed"))
		return
	}
	if callerScope(r.Context()) == scopeGuest {
		writeJSON(w, http.StatusForbidden, errBody("forbidden"))
		return
	}
	if s.deps.HQProposals == nil {
		writeRaw(w, []byte(`{"proposals":[]}`))
		return
	}
	all := r.URL.Query().Get("all") == "1" || r.URL.Query().Get("all") == "true"
	b, err := s.deps.HQProposals(all)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errBody(err.Error()))
		return
	}
	writeRaw(w, b)
}

func (s *Server) handleHQProposalAct(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, errBody("method not allowed"))
		return
	}
	if callerScope(r.Context()) == scopeGuest {
		writeJSON(w, http.StatusForbidden, errBody("forbidden"))
		return
	}
	if s.deps.HQProposalAct == nil {
		writeJSON(w, http.StatusNotImplemented, errBody("proposals unavailable"))
		return
	}
	var req HQProposalActRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, errBody("invalid json"))
		return
	}
	if strings.TrimSpace(req.ID) == "" || strings.TrimSpace(req.Action) == "" {
		writeJSON(w, http.StatusBadRequest, errBody("id and action are required"))
		return
	}
	b, err := s.deps.HQProposalAct(req)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errBody(err.Error()))
		return
	}
	writeRaw(w, b)
}

// HQCalibrationOverrideRequest updates or clears a user proactivity override for
// a single advice/proposal category.
type HQCalibrationOverrideRequest struct {
	About  string `json:"about"`
	Mode   string `json:"mode"` // auto | normal | quiet
	Reason string `json:"reason,omitempty"`
}

// HQCalibrationOmissionRequest records a user-reported HQ missed alert (omission).
type HQCalibrationOmissionRequest struct {
	What  string `json:"what"`
	Why   string `json:"why,omitempty"`
	About string `json:"about,omitempty"`
	Harm  string `json:"harm,omitempty"` // low | medium | high
}

func (s *Server) handleHQCalibration(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, errBody("method not allowed"))
		return
	}
	if callerScope(r.Context()) == scopeGuest {
		writeJSON(w, http.StatusForbidden, errBody("forbidden"))
		return
	}
	if s.deps.HQCalibration == nil {
		writeRaw(w, []byte(`{"window_days":30,"tally":{},"categories":[],"recent_feedback":[]}`))
		return
	}
	b, err := s.deps.HQCalibration()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errBody(err.Error()))
		return
	}
	writeRaw(w, b)
}

func (s *Server) handleHQCalibrationOverride(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, errBody("method not allowed"))
		return
	}
	if callerScope(r.Context()) == scopeGuest {
		writeJSON(w, http.StatusForbidden, errBody("forbidden"))
		return
	}
	if s.deps.HQCalibrationOverride == nil {
		writeJSON(w, http.StatusNotImplemented, errBody("calibration unavailable"))
		return
	}
	var req HQCalibrationOverrideRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, errBody("invalid json"))
		return
	}
	if strings.TrimSpace(req.About) == "" {
		writeJSON(w, http.StatusBadRequest, errBody("about is required"))
		return
	}
	b, err := s.deps.HQCalibrationOverride(req)
	if err != nil {
		code := http.StatusInternalServerError
		if errors.Is(err, ErrBadRequest) {
			code = http.StatusBadRequest
		}
		writeJSON(w, code, errBody(err.Error()))
		return
	}
	writeRaw(w, b)
}

func (s *Server) handleHQCalibrationOmission(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, errBody("method not allowed"))
		return
	}
	if callerScope(r.Context()) == scopeGuest {
		writeJSON(w, http.StatusForbidden, errBody("forbidden"))
		return
	}
	if s.deps.HQCalibrationOmission == nil {
		writeJSON(w, http.StatusNotImplemented, errBody("calibration unavailable"))
		return
	}
	var req HQCalibrationOmissionRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, errBody("invalid json"))
		return
	}
	if strings.TrimSpace(req.What) == "" {
		writeJSON(w, http.StatusBadRequest, errBody("what is required"))
		return
	}
	b, err := s.deps.HQCalibrationOmission(req)
	if err != nil {
		code := http.StatusInternalServerError
		if errors.Is(err, ErrBadRequest) {
			code = http.StatusBadRequest
		}
		writeJSON(w, code, errBody(err.Error()))
		return
	}
	writeRaw(w, b)
}

func (s *Server) handleHQNotify(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, errBody("method not allowed"))
		return
	}
	if callerScope(r.Context()) != scopeMaster {
		writeJSON(w, http.StatusForbidden, errBody("forbidden: master token required"))
		return
	}
	var req HQNotifyRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, errBody("invalid json"))
		return
	}
	req.Title = strings.TrimSpace(req.Title)
	req.Body = strings.TrimSpace(req.Body)
	if req.Title == "" || req.Body == "" {
		writeJSON(w, http.StatusBadRequest, errBody("title and body are required"))
		return
	}
	var res HQNotifyResult
	func() {
		s.hqNotifyMu.Lock()
		defer s.hqNotifyMu.Unlock()

		now := time.Now().Unix()
		quietActive := false
		presence := "available"
		if s.deps.HQNotifyContext != nil {
			quietActive, presence = s.deps.HQNotifyContext(now)
		}
		ledger := loadHQNotifyLedger()
		verdict := EvaluateHQNotifyGate(HQNotifyGateInput{
			Req:         req,
			Now:         now,
			QuietActive: quietActive,
			Presence:    presence,
			Ledger:      ledger,
		})
		res = HQNotifyResult{
			Channel:  KindHQHighlight,
			DedupKey: verdict.DedupKey,
			Presence: presence,
		}
		if !verdict.Allow {
			res.Suppressed = true
			res.Reason = verdict.Reason
			return
		}
		isCritical := strings.EqualFold(strings.TrimSpace(req.Urgency), "critical")
		if !isCritical && s.deps.HQNotifyVoI != nil {
			if skip, reason := s.deps.HQNotifyVoI(req, presence, now); skip {
				res.Suppressed = true
				if reason == "" {
					reason = "voi-skip"
				}
				res.Reason = reason
				return
			}
		}
		if s.deps.Push == nil {
			res.Suppressed = true
			res.Reason = "push-unconfigured"
			return
		}
		sent := s.deps.Push.PushHQHighlight(req, verdict.DedupKey)
		res.Sent = sent
		if sent > 0 {
			saveHQNotifyLedger(verdict.Next)
		} else {
			res.Suppressed = true
			res.Reason = "no-eligible-devices"
		}
	}()
	if s.deps.OnHQNotifyAudit != nil {
		s.deps.OnHQNotifyAudit(req, res)
	}
	writeJSON(w, http.StatusOK, res)
}
