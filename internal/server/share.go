package server

import (
	"encoding/json"
	"net/http"
	"sort"
	"strconv"
	"sync"
	"time"

	"github.com/chenchaoyi/gtmux/internal/diag"
)

// ShareState is the host's shared-input policy: whether guests may type at all
// (Enabled, default false), the per-pane allowlist they may TYPE into (Panes), and
// the separate per-pane allowlist they may SEE (ViewPanes). Invariant: input ⊆ view
// (a pane a guest may type into is always one it may see). Both default empty, so a
// fresh guest sees nothing and types nowhere.
type ShareState struct {
	Enabled   bool     `json:"enabled"`
	Panes     []string `json:"panes"`
	ViewPanes []string `json:"view_panes"`
	// PaneEpoch identifies the tmux SERVER these pane grants were made against. tmux
	// pane ids (%N) are unique only within one server lifetime — after a restart they
	// are reassigned from scratch, so a stored "%17" silently comes to mean a DIFFERENT
	// pane. Grants stamped with a different epoch than the running server are STALE and
	// are refused (fail closed) until the owner re-grants. Empty = never stamped, which
	// is also treated as stale whenever a tmux server is running.
	PaneEpoch string `json:"pane_epoch,omitempty"`
}

// ShareManager holds the shared-input policy for the running serve. A guest token's
// view and input are gated by it; the master/devices are unaffected. Persisted via
// save so the host's consent + allowlists survive a serve restart.
type ShareManager struct {
	broadcast func(view, input []string) // fan-out hook (legacy global edits → every link)
	mu        sync.Mutex
	enabled   bool
	panes     map[string]bool // input allowlist
	viewPanes map[string]bool // view allowlist (⊇ panes)
	save      func(ShareState)
	// epoch is the tmux server identity the current pane grants were made against;
	// curEpoch reports the RUNNING server's identity ("" when none/unknown). A mismatch
	// means every stored pane id may now point at a different pane → refuse them.
	epoch    string
	curEpoch func() string
}

// NewShareManager seeds from persisted state (default: off, no panes). A pane on the
// input allowlist is always viewable (input ⊆ view), so we union Panes into the view
// set — this also migrates an old share.json that had only `panes`: those previously
// shared panes stay viewable, everything else becomes invisible (secure default).
func NewShareManager(initial ShareState, save func(ShareState)) *ShareManager {
	m := &ShareManager{panes: map[string]bool{}, viewPanes: map[string]bool{}, save: save, enabled: initial.Enabled, epoch: initial.PaneEpoch}
	for _, p := range initial.ViewPanes {
		if p != "" {
			m.viewPanes[p] = true
		}
	}
	for _, p := range initial.Panes {
		if p != "" {
			m.panes[p] = true
			m.viewPanes[p] = true // input implies view
		}
	}
	return m
}

// State returns the current policy (panes sorted for a stable display).
func (m *ShareManager) State() ShareState {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.stateLocked()
}

func (m *ShareManager) stateLocked() ShareState {
	return ShareState{Enabled: m.enabled, Panes: sortedKeys(m.panes), ViewPanes: sortedKeys(m.viewPanes), PaneEpoch: m.epoch}
}

// SetEpochSource injects the running tmux server's identity source. Without it (or with
// an unknown identity) nothing is considered stale, so a build that can't see tmux
// behaves exactly as before.
func (m *ShareManager) SetEpochSource(f func() string) {
	m.mu.Lock()
	m.curEpoch = f
	m.mu.Unlock()
}

// CurrentEpoch returns the running tmux server identity, or "" when unavailable.
func (m *ShareManager) CurrentEpoch() string {
	m.mu.Lock()
	fn := m.curEpoch
	m.mu.Unlock()
	if fn == nil {
		return ""
	}
	return fn()
}

// GuestStale reports whether ONE guest device's pane grants are stale against
// the running tmux server. A per-link PaneEpoch is authoritative; legacy guest
// devices minted before per-link epochs fall back to the global ShareManager epoch.
func (m *ShareManager) GuestStale(dev EnrolledDevice) bool {
	m.mu.Lock()
	fn := m.curEpoch
	globalEpoch := m.epoch
	m.mu.Unlock()
	if fn == nil {
		return false
	}
	cur := fn()
	if cur == "" {
		return false
	}
	if dev.PaneEpoch != "" {
		return dev.PaneEpoch != cur
	}
	return globalEpoch != cur
}

// GrantsStale reports whether the stored pane grants belong to a DIFFERENT tmux server
// than the one running — i.e. every stored pane id may now address an unrelated pane.
// Callers MUST refuse pane-scoped access when this is true (fail closed): after a
// reboot+restore, "%17" is simply not the pane the owner shared.
//
// It is false when no tmux server identity is available (nothing to compare, and no
// panes to serve anyway), so this can never lock out a working setup by accident.
func (m *ShareManager) GrantsStale() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.curEpoch == nil {
		return false
	}
	cur := m.curEpoch()
	if cur == "" {
		return false // no running tmux server to disagree with
	}
	return m.epoch != cur
}

// StampEpoch binds the current pane grants to the running tmux server. Called whenever
// the owner (re)grants pane scope, which is exactly the moment the pane ids are known to
// mean what the owner intends.
func (m *ShareManager) StampEpoch() {
	m.mu.Lock()
	if m.curEpoch != nil {
		m.epoch = m.curEpoch()
	}
	st := m.stateLocked()
	save := m.save
	m.mu.Unlock()
	if save != nil {
		save(st)
	}
}

func sortedKeys(set map[string]bool) []string {
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// SetConfig applies partial updates (nil = leave unchanged), enforces input ⊆ view
// (every input pane is also viewable), and persists. A pane-list change also fans
// out to every existing guest link via the broadcast hook (pair-share-model: the
// legacy global forms keep their exact observed behavior — the lists double as the
// TEMPLATE for new links and a BROADCAST edit of existing ones).
func (m *ShareManager) SetConfig(enabled *bool, panes, viewPanes *[]string) ShareState {
	m.mu.Lock()
	if enabled != nil {
		m.enabled = *enabled
	}
	if viewPanes != nil {
		m.viewPanes = toSet(*viewPanes)
	}
	if panes != nil {
		m.panes = toSet(*panes)
	}
	// Invariant: input ⊆ view. An input-allowed pane is always viewable.
	for p := range m.panes {
		m.viewPanes[p] = true
	}
	st := m.stateLocked()
	broadcast := m.broadcast
	listsChanged := panes != nil || viewPanes != nil
	m.mu.Unlock()
	if m.save != nil {
		m.save(st)
	}
	if listsChanged && broadcast != nil {
		broadcast(st.ViewPanes, st.Panes)
	}
	return st
}

// OnBroadcast wires the fan-out hook (serve wiring points it at
// EnrollManager.BroadcastGuestScopes).
func (m *ShareManager) OnBroadcast(fn func(view, input []string)) {
	m.mu.Lock()
	m.broadcast = fn
	m.mu.Unlock()
}

// InputEnabled reports the host-level consent gate for ALL guest typing.
func (m *ShareManager) InputEnabled() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.enabled
}

// mayInputPane is shared by typing and attachments: both let a caller supply
// input to an agent. Owner devices retain their unrestricted, legacy API.
func (s *Server) mayInputPane(r *http.Request, id string) bool {
	if callerScope(r.Context()) != scopeGuest {
		return true
	}
	dev, ok := callerDevice(r.Context())
	return ok && s.deps.Share != nil && s.deps.Share.InputEnabled() &&
		!s.deps.Share.GuestStale(dev) && dev.MayInput(id)
}

func toSet(items []string) map[string]bool {
	set := map[string]bool{}
	for _, p := range items {
		if p != "" {
			set[p] = true
		}
	}
	return set
}

// shareCapability is GET /api/share's reply — the CALLER's view+input capability, so
// a surface shows each pane only where allowed. A full caller can see and type
// anywhere (All); a guest is scoped to its view/input allowlists.
type shareCapability struct {
	Input bool `json:"input"`         // may this caller type at all
	All   bool `json:"all,omitempty"` // full caller: any pane (view + input)
	// Stale: the pane grants were made against a DIFFERENT tmux server (ids since
	// reassigned), so they are refused until the owner re-grants.
	Stale     bool     `json:"stale,omitempty"`
	Panes     []string `json:"panes"`      // guest: the input-allowed panes ([] when off)
	ViewPanes []string `json:"view_panes"` // guest: the view-allowed panes
}

// handleShare implements GET /api/share — AUTHENTICATED, any scope. Returns the
// caller's own capability so the web UI mirrors (never widens) the server gate.
func (s *Server) handleShare(w http.ResponseWriter, r *http.Request) {
	if callerScope(r.Context()) != scopeGuest {
		writeJSON(w, http.StatusOK, shareCapability{Input: true, All: true, Panes: []string{}, ViewPanes: []string{}})
		return
	}
	// A guest's capability resolves from ITS OWN link scope (pair-share-model),
	// gated by the host-level consent for input. Input=true only when the caller
	// can actually type somewhere (consent on AND a non-empty input list).
	cap := shareCapability{Panes: []string{}, ViewPanes: []string{}}
	if dev, ok := callerDevice(r.Context()); ok {
		cap.Stale = s.deps.Share != nil && s.deps.Share.GuestStale(dev)
		if dev.ViewPanes != nil {
			cap.ViewPanes = dev.ViewPanes
		}
		if s.deps.Share != nil && s.deps.Share.InputEnabled() && len(dev.InputPanes) > 0 {
			cap.Input, cap.Panes = true, dev.InputPanes
		}
	} else {
		cap.Stale = s.deps.Share != nil && s.deps.Share.GrantsStale()
	}
	writeJSON(w, http.StatusOK, cap)
}

// handleShareConfig implements GET/POST /api/share/config — MASTER only. GET returns
// the current policy ({enabled, panes}); POST sets consent and/or the allowlist.
// Guests and devices cannot read the full policy, enable sharing, or edit the list.
func (s *Server) handleShareConfig(w http.ResponseWriter, r *http.Request) {
	if !s.fullOnly(w, r) {
		return
	}
	if s.deps.Share == nil {
		writeJSON(w, http.StatusServiceUnavailable, errBody("sharing not configured"))
		return
	}
	if r.Method == http.MethodGet {
		// The owner's view carries STALE too. The gates already refuse a stale grant
		// (attach, the agent filter, send) — but silently: the owner's screens showed a
		// link's scope as if it still worked while every request through it was being
		// turned away. A refusal nobody can see is indistinguishable from a broken app.
		st := s.deps.Share.State()
		writeJSON(w, http.StatusOK, struct {
			ShareState
			Stale bool `json:"stale,omitempty"`
		}{st, s.deps.Share.GrantsStale()})
		return
	}
	var body struct {
		Enabled   *bool     `json:"enabled"`
		Panes     *[]string `json:"panes"`
		ViewPanes *[]string `json:"view_panes"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, errBody("bad json"))
		return
	}
	st := s.deps.Share.SetConfig(body.Enabled, body.Panes, body.ViewPanes)
	consent := "unchanged"
	if body.Enabled != nil {
		consent = strconv.FormatBool(*body.Enabled)
	}
	lg.Act("act.share.config", actorOf(r.Context()), "share", diag.OK, "changed who may type through share links",
		"input_consent", consent)
	// The owner just chose these panes against the RUNNING tmux server — bind the grants
	// to it so a later restart (which reassigns pane ids) can be detected and refused.
	if body.Panes != nil || body.ViewPanes != nil {
		s.deps.Share.StampEpoch()
		if s.deps.Enroll != nil {
			s.deps.Enroll.StampAllGuestEpochs(s.deps.Share.CurrentEpoch())
		}
	}
	writeJSON(w, http.StatusOK, st)
}

// handleShareNew implements POST /api/share/new {label, view?, input?,
// expiresInSec?} — MASTER only. Mints a guest share token with its OWN per-link
// scope (pair-share-model). Omitted scope falls back to the current global lists
// (the TEMPLATE — preserves the legacy "mint, then tick" flow's semantics).
func (s *Server) handleShareNew(w http.ResponseWriter, r *http.Request) {
	if !s.fullOnly(w, r) {
		return
	}
	if s.deps.Enroll == nil {
		writeJSON(w, http.StatusServiceUnavailable, errBody("enrollment not configured"))
		return
	}
	var body struct {
		Label        string    `json:"label"`
		View         *[]string `json:"view"`
		Input        *[]string `json:"input"`
		ExpiresInSec int64     `json:"expiresInSec"`
	}
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body)
	// Template default: no explicit scope → copy the current global lists ONLY
	// while the global template itself belongs to the running tmux server.
	view, input := []string{}, []string{}
	if s.deps.Share != nil && !s.deps.Share.GrantsStale() {
		st := s.deps.Share.State()
		view, input = st.ViewPanes, st.Panes
	}
	if body.View != nil {
		view = *body.View
	}
	if body.Input != nil {
		input = *body.Input
	}
	expiresAt := int64(0)
	if body.ExpiresInSec > 0 {
		expiresAt = time.Now().Unix() + body.ExpiresInSec
	}
	d := s.deps.Enroll.MintGuest(body.Label, view, input, expiresAt)
	// Bind ONLY this new link's pane grants to the running tmux server so older
	// pre-restart links remain stale until individually re-granted.
	if s.deps.Share != nil {
		s.deps.Enroll.StampGuestEpoch(d.ID, s.deps.Share.CurrentEpoch())
	}
	lg.Act("act.share.create", actorOf(r.Context()), "guest:"+d.ID, diag.OK, "created a share link",
		"label", d.Name, "view", len(view), "input", len(input), "expires_at", expiresAt)
	writeJSON(w, http.StatusOK, map[string]string{"token": d.Token, "id": d.ID, "name": d.Name, "code": d.Code})
}

// handleShareSet implements POST /api/share/set {id, view?, input?, expiresInSec?,
// clearExpiry?} — MASTER only. Edits ONE guest link's scope (pair-share-model):
// an omitted facet is untouched; expiresInSec>0 sets a fresh expiry from now;
// clearExpiry removes it.
func (s *Server) handleShareSet(w http.ResponseWriter, r *http.Request) {
	if !s.fullOnly(w, r) {
		return
	}
	if s.deps.Enroll == nil {
		writeJSON(w, http.StatusServiceUnavailable, errBody("enrollment not configured"))
		return
	}
	var body struct {
		ID           string    `json:"id"`
		View         *[]string `json:"view"`
		Input        *[]string `json:"input"`
		ExpiresInSec int64     `json:"expiresInSec"`
		ClearExpiry  bool      `json:"clearExpiry"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil || body.ID == "" {
		writeJSON(w, http.StatusBadRequest, errBody("bad json"))
		return
	}
	var expiresAt *int64
	switch {
	case body.ClearExpiry:
		zero := int64(0)
		expiresAt = &zero
	case body.ExpiresInSec > 0:
		at := time.Now().Unix() + body.ExpiresInSec
		expiresAt = &at
	}
	d, ok := s.deps.Enroll.SetGuestScope(body.ID, body.View, body.Input, expiresAt)
	if !ok {
		writeJSON(w, http.StatusNotFound, errBody("unknown share link"))
		return
	}
	// Re-bind THIS link's epoch ONLY when pane allowlists were actually edited;
	// changing expiry alone must never un-stale pre-restart pane IDs.
	if s.deps.Share != nil && (body.View != nil || body.Input != nil) {
		s.deps.Enroll.StampGuestEpoch(d.ID, s.deps.Share.CurrentEpoch())
	}
	lg.Act("act.share.set", actorOf(r.Context()), "guest:"+d.ID, diag.OK, "changed what a share link can see and type into",
		"view", len(d.ViewPanes), "input", len(d.InputPanes), "expires_at", d.ExpiresAt)
	writeJSON(w, http.StatusOK, map[string]any{
		"id": d.ID, "name": d.Name,
		"viewPanes": d.ViewPanes, "inputPanes": d.InputPanes, "expiresAt": d.ExpiresAt,
	})
}

// handleShareLink implements GET /api/share/link?id=<id> — FULL only. Re-hands the
// share TOKEN for an existing guest link so an owner can re-copy the URL after
// minting (owner-remote-admin: a link is no longer view-once). Only guest links;
// a paired device's token is never returned.
func (s *Server) handleShareLink(w http.ResponseWriter, r *http.Request) {
	if !s.fullOnly(w, r) {
		return
	}
	if s.deps.Enroll == nil {
		writeJSON(w, http.StatusServiceUnavailable, errBody("enrollment not configured"))
		return
	}
	id := r.URL.Query().Get("id")
	if id == "" {
		writeJSON(w, http.StatusBadRequest, errBody("missing id"))
		return
	}
	token, label, code, ok := s.deps.Enroll.LinkByID(id)
	if !ok {
		writeJSON(w, http.StatusNotFound, errBody("unknown share link"))
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"id": id, "label": label, "token": token, "code": code})
}

// handleShareCode implements POST /api/share/code — an existing share link's short code,
// for a guest who cannot paste. It mints nothing: a link is created with its code, and
// this hands that code back. GET /api/share/link returns the same code beside the link,
// which is what the surfaces use; this door stays for the app versions that call it.
// Owner-only, like every other share-management call.
func (s *Server) handleShareCode(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, errBody("method not allowed"))
		return
	}
	if !s.fullOnly(w, r) {
		return
	}
	if s.deps.Enroll == nil {
		writeJSON(w, http.StatusServiceUnavailable, errBody("enrollment not configured"))
		return
	}
	var body struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxJSONControlBodyBytes)).Decode(&body); err != nil || body.ID == "" {
		writeJSON(w, http.StatusBadRequest, errBody("missing id"))
		return
	}
	code, ok := s.deps.Enroll.ShareCode(body.ID)
	if !ok {
		writeJSON(w, http.StatusNotFound, errBody("unknown or expired share link"))
		return
	}
	// The act, never the code: a code opens the link it belongs to.
	lg.Act("act.share.config", actorOf(r.Context()), body.ID, diag.OK, "read a share link's code")
	writeJSON(w, http.StatusOK, map[string]any{"id": body.ID, "code": code})
}

// fullOnly writes 403 and returns false unless the caller is a FULL surface — the
// master token OR an owner device (a paired phone/browser/terminal). A guest is
// refused. This is the gate for SHARE management (owner-remote-admin, decision B):
// an owner device manages sharing remotely, while the device roster + the door
// stay Mac-scoped (handled separately). It also closes the prior unguarded
// device-list path (a guest could list the roster).
func (s *Server) fullOnly(w http.ResponseWriter, r *http.Request) bool {
	if callerScope(r.Context()) == scopeGuest {
		writeJSON(w, http.StatusForbidden, errBody("forbidden: not shared"))
		return false
	}
	return true
}
