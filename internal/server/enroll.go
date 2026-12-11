package server

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/chenchaoyi/gtmux/internal/diag"
)

// enrollCodeTTL bounds how long a pairing code is valid. Short, because the code
// is shown in a QR and is the only thing standing between a scanner and a device
// token — so a leaked screenshot goes stale fast.
const enrollCodeTTL = 5 * time.Minute

// enrollBodyLimit leaves room for a code and a 40-rune device label, including
// JSON escapes, without allowing anonymous callers to allocate unbounded bodies.
const enrollBodyLimit = 4096

// EnrolledDevice is one paired phone in the roster. It authenticates with its OWN
// Token (never the shared master token), so a device can be revoked individually
// and the pairing QR can carry a throwaway code instead of a lasting credential.
type EnrolledDevice struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	NameIsCustom bool   `json:"nameIsCustom,omitempty"`
	Token        string `json:"token"`
	EnrolledAt   int64  `json:"enrolledAt"`
	LastSeen     int64  `json:"lastSeen,omitempty"`
	// Platform is the device's self-reported client tag ("iOS 17.5") or its sniffed
	// browser ("Safari · macOS") — refreshed on each authed request so the paired-device
	// roster shows what a device IS, not just a generic "browser"/"iPhone". Additive.
	Platform string `json:"platform,omitempty"`
	// LastIP is the address the device was last seen from. The commander's reason for
	// wanting it plainly: this is YOUR Mac, and "who is connected to it" is only a real
	// answer if you can spot an address that should not be there and act on it.
	LastIP string `json:"lastIP,omitempty"`
	// Scope is "" (a paired device — the owner's own surface, unrestricted input) or
	// "guest" (a share link — input-restricted by the share gate). Additive/back-compat.
	Scope string `json:"scope,omitempty"`
	// Per-link guest scope (pair-share-model): the panes THIS link may see / type
	// into (input ⊆ view, normalized on every write), and an optional expiry (unix
	// seconds; 0 = never — past it the token stops authenticating). nil/0 on owner
	// devices (unrestricted). ScopeSet marks that the per-link lists are
	// authoritative — it distinguishes an explicitly-emptied scope from a legacy
	// entry awaiting the one-time global-list migration (empty slices are dropped
	// by omitempty on persist, so the flag carries the difference).
	ViewPanes  []string `json:"viewPanes,omitempty"`
	InputPanes []string `json:"inputPanes,omitempty"`
	ExpiresAt  int64    `json:"expiresAt,omitempty"`
	ScopeSet   bool     `json:"scopeSet,omitempty"`
	// PaneEpoch binds THIS guest link's pane IDs to the tmux server lifetime they
	// were granted against so minting or editing another link cannot un-stale
	// older pre-restart guest links.
	PaneEpoch string `json:"paneEpoch,omitempty"`
	// Code is a guest link's SHORT form: eight characters a person can read out, which
	// redeem for the token above. It is minted with the link and lasts exactly as long,
	// so the link and its code are one artifact rather than two (share-link-is-the-code).
	// Absent on owner devices, and on guest links minted before it existed.
	Code string `json:"code,omitempty"`
}

// Expired reports whether the entry has an expiry in the past.
func (d EnrolledDevice) Expired(now int64) bool {
	return d.ExpiresAt > 0 && now > d.ExpiresAt
}

// MayView reports whether THIS link may see pane (per-link view allowlist).
func (d EnrolledDevice) MayView(pane string) bool {
	for _, p := range d.ViewPanes {
		if p == pane {
			return true
		}
	}
	return false
}

// MayInput reports whether THIS link may type into pane (per-link input allowlist —
// the host-level consent gate is checked separately by the ShareManager).
func (d EnrolledDevice) MayInput(pane string) bool {
	for _, p := range d.InputPanes {
		if p == pane {
			return true
		}
	}
	return false
}

// normalizeScope dedups + sorts both lists and enforces input ⊆ view (every
// input-allowed pane is unioned into view). Returns non-nil slices.
func normalizeScope(view, input []string) (v, in []string) {
	vs, is := map[string]bool{}, map[string]bool{}
	for _, p := range view {
		if p != "" {
			vs[p] = true
		}
	}
	for _, p := range input {
		if p != "" {
			is[p] = true
			vs[p] = true // input implies view
		}
	}
	v, in = make([]string, 0, len(vs)), make([]string, 0, len(is))
	for p := range vs {
		v = append(v, p)
	}
	for p := range is {
		in = append(in, p)
	}
	sort.Strings(v)
	sort.Strings(in)
	return v, in
}

// EnrollManager holds the device roster plus short-lived, single-use enroll codes.
// Pairing flow: a trusted surface (the running serve, via the authenticated mint
// endpoint) issues a code into the QR; the phone redeems it ONCE for its own
// device token. Codes expire fast and can't be reused.
type EnrollManager struct {
	mu      sync.Mutex
	devices map[string]EnrolledDevice // keyed by token
	codes   map[string]int64          // code → unix expiry
	save    func([]EnrolledDevice)    // optional persistence hook
	// dirty: the hot auth path changed something worth keeping (last-seen, platform,
	// address) and no save has run since. Flushed on the serve tick, not per request.
	dirty bool
	now   func() time.Time // injectable clock (tests)
	// spent remembers, for an hour, why a code can no longer be redeemed, so a rejected
	// scan is logged as "expired" or "used" rather than one undifferentiated failure. A
	// code that is neither was never issued by this boot, which is what a code minted
	// before a restart looks like. This is the question 2026-09-19's failed pairing could
	// not answer.
	spent map[string]spentCode
	// boot names this manager's lifetime, and so the lifetime of every code it holds:
	// codes live only in memory, so a serve restart drops them all. A pairing window
	// compares it against the boot its code was minted under and mints again when it
	// changes; without it a QR kept showing a code the new serve had never heard of,
	// and the phone that scanned it was told the code expired.
	boot string
	// gen numbers every roster snapshot (bumped under mu), and savedGen is the newest one
	// on disk (under saveMu). A snapshot is taken under the lock but written after it is
	// released, so two requests at once can WRITE in the opposite order from the one they
	// CHANGED things in; without these a stale roster could land last and undo whatever
	// the newer one did, a revoke included, from the next restart on.
	gen      uint64
	saveMu   sync.Mutex
	savedGen uint64
}

// snapshotLocked numbers a mutation and returns the roster as it now stands. The caller
// holds mu, and releases it before handing both to persist.
func (m *EnrollManager) snapshotLocked() (uint64, []EnrolledDevice) {
	m.gen++
	return m.gen, m.devicesLocked()
}

// persist writes a snapshot unless a newer one is already on disk, so the file only ever
// moves forward. Every roster write goes through here, synchronously: a snapshot taken
// later under the lock contains every change before it, which is what makes "newest
// wins" the same as "nothing lost".
func (m *EnrollManager) persist(gen uint64, snap []EnrolledDevice) {
	if m.save == nil {
		return
	}
	m.saveMu.Lock()
	defer m.saveMu.Unlock()
	if gen <= m.savedGen {
		return
	}
	m.save(snap)
	m.savedGen = gen
}

// NewEnrollManager seeds the roster with any persisted devices.
func NewEnrollManager(initial []EnrolledDevice, save func([]EnrolledDevice)) *EnrollManager {
	m := &EnrollManager{
		devices: map[string]EnrolledDevice{},
		codes:   map[string]int64{},
		spent:   map[string]spentCode{},
		save:    save,
		now:     time.Now,
		boot:    randHex(8),
	}
	for _, d := range initial {
		if d.Token != "" {
			m.devices[d.Token] = d
			diag.RegisterSecret(d.Token)
		}
	}
	return m
}

// Boot is the id of this manager's lifetime; see the field.
func (m *EnrollManager) Boot() string { return m.boot }

// Mint creates a short-lived, single-use enroll code for a pairing QR. Kept
// SHORT on purpose (8 bytes = 64-bit, single-use, 5-min TTL) so the pairing QR
// stays small/scannable — see the module-count footgun note in app/qr.go.
func (m *EnrollManager) Mint() string {
	code := randHex(8)
	m.mu.Lock()
	m.pruneLocked()
	m.codes[code] = m.now().Add(enrollCodeTTL).Unix()
	m.mu.Unlock()
	return code
}

// Why a code could not be redeemed.
const (
	RedeemExpired = "expired" // issued by this boot, and its 5 minutes ran out
	RedeemUsed    = "used"    // issued by this boot, and already redeemed once
	RedeemUnknown = "unknown" // not issued by this boot: a typo, or minted before a restart
)

type spentCode struct {
	why string
	at  int64
}

// spentKeep bounds how long, and how many, spent codes are remembered.
const (
	spentKeepSec = 3600
	spentKeepMax = 256
)

// Redeem exchanges a valid code for a fresh per-device token, consuming the code.
// ok=false for an unknown/expired code.
func (m *EnrollManager) Redeem(code, name string) (EnrolledDevice, bool) {
	d, why := m.RedeemWhy(code, name)
	return d, why == ""
}

// RedeemWhy is Redeem that says why it failed: RedeemExpired, RedeemUsed or
// RedeemUnknown, or "" on success.
func (m *EnrollManager) RedeemWhy(code, name string) (EnrolledDevice, string) {
	m.mu.Lock()
	m.pruneLocked()
	// A SHARE code first: it opens an existing guest link and creates nothing. Unknown
	// here means "not one of those", and the owner pairing codes below get their turn.
	if d, why, handled := m.redeemShareCodeLocked(code); handled {
		m.mu.Unlock()
		return d, why
	}
	exp, ok := m.codes[code]
	if !ok || m.now().Unix() > exp {
		why := RedeemUnknown
		if sp, seen := m.spent[code]; seen {
			why = sp.why
		} else if ok {
			why = RedeemExpired
		}
		m.mu.Unlock()
		return EnrolledDevice{}, why
	}
	delete(m.codes, code) // single use
	m.spent[code] = spentCode{why: RedeemUsed, at: m.now().Unix()}
	d := EnrolledDevice{
		ID:         randHex(8),
		Name:       sanitizeDeviceName(name),
		Token:      randHex(32),
		EnrolledAt: m.now().Unix(),
	}
	m.devices[d.Token] = d
	gen, snap := m.snapshotLocked()
	m.mu.Unlock()
	diag.RegisterSecret(d.Token)
	m.persist(gen, snap)
	return d, ""
}

// MintGuest creates a GUEST share token (scope "guest") directly — the owner hands
// this out in a share link. It carries its OWN per-link scope (pair-share-model):
// which panes it may see/type into (input ⊆ view, normalized here) and an optional
// expiry. It is persisted and individually revocable by ID like any roster entry.
// No enroll code is involved: the owner is the one minting it.
func (m *EnrollManager) MintGuest(label string, view, input []string, expiresAt int64) EnrolledDevice {
	v, in := normalizeScope(view, input)
	m.mu.Lock()
	d := EnrolledDevice{
		ID:         randHex(8),
		Name:       sanitizeDeviceName(label),
		Token:      randHex(32),
		Code:       newShareCode(),
		EnrolledAt: m.now().Unix(),
		Scope:      "guest",
		ViewPanes:  v,
		InputPanes: in,
		ExpiresAt:  expiresAt,
		ScopeSet:   true,
	}
	m.devices[d.Token] = d
	diag.RegisterSecret(d.Token)
	gen, snap := m.snapshotLocked()
	m.mu.Unlock()
	m.persist(gen, snap)
	return d
}

// SetGuestScope edits ONE guest link's scope by id: a nil slice/pointer leaves that
// facet untouched (per-flag replace semantics). Returns the updated entry;
// ok=false for an unknown id or a non-guest entry.
func (m *EnrollManager) SetGuestScope(id string, view, input *[]string, expiresAt *int64) (EnrolledDevice, bool) {
	m.mu.Lock()
	var updated EnrolledDevice
	found := false
	for tok, d := range m.devices {
		if d.ID != id || d.Scope != "guest" {
			continue
		}
		v, in := d.ViewPanes, d.InputPanes
		if view != nil {
			v = *view
		}
		if input != nil {
			in = *input
		}
		d.ViewPanes, d.InputPanes = normalizeScope(v, in)
		if expiresAt != nil {
			d.ExpiresAt = *expiresAt
		}
		d.ScopeSet = true
		m.devices[tok] = d
		updated, found = d, true
		break
	}
	gen, snap := m.snapshotLocked()
	m.mu.Unlock()
	if found {
		m.persist(gen, snap)
	}
	return updated, found
}

// StampGuestEpoch records the tmux server epoch on ONE guest link so its pane
// allowlists are validated independently of other links.
func (m *EnrollManager) StampGuestEpoch(id, epoch string) {
	if id == "" || epoch == "" {
		return
	}
	m.mu.Lock()
	changed := false
	for tok, d := range m.devices {
		if d.ID != id || d.Scope != "guest" {
			continue
		}
		d.PaneEpoch = epoch
		m.devices[tok] = d
		changed = true
		break
	}
	gen, snap := m.snapshotLocked()
	m.mu.Unlock()
	if changed {
		m.persist(gen, snap)
	}
}

// StampAllGuestEpochs stamps the tmux server epoch on every guest link (used
// only when the owner performs an explicit global broadcast pane-list update).
func (m *EnrollManager) StampAllGuestEpochs(epoch string) {
	if epoch == "" {
		return
	}
	m.mu.Lock()
	changed := false
	for tok, d := range m.devices {
		if d.Scope != "guest" {
			continue
		}
		d.PaneEpoch = epoch
		m.devices[tok] = d
		changed = true
	}
	gen, snap := m.snapshotLocked()
	m.mu.Unlock()
	if changed {
		m.persist(gen, snap)
	}
}

// BroadcastGuestScopes replaces EVERY guest link's allowlists with the given lists —
// the legacy global-mutation semantics (pair-share-model: the old global forms fan
// out, so pre-per-link UIs keep their exact observed behavior).
func (m *EnrollManager) BroadcastGuestScopes(view, input []string) {
	v, in := normalizeScope(view, input)
	m.mu.Lock()
	changed := false
	for tok, d := range m.devices {
		if d.Scope != "guest" {
			continue
		}
		d.ViewPanes, d.InputPanes = append([]string(nil), v...), append([]string(nil), in...)
		d.ScopeSet = true
		m.devices[tok] = d
		changed = true
	}
	gen, snap := m.snapshotLocked()
	m.mu.Unlock()
	if changed {
		m.persist(gen, snap)
	}
}

// MigrateGuestScopes gives every legacy guest entry (minted before per-link scope;
// ScopeSet false) a ONE-TIME copy of the global lists, preserving pre-upgrade
// behavior exactly. Explicitly-scoped links are never touched. Called once at serve
// wiring.
func (m *EnrollManager) MigrateGuestScopes(view, input []string) {
	v, in := normalizeScope(view, input)
	m.mu.Lock()
	changed := false
	for tok, d := range m.devices {
		if d.Scope != "guest" || d.ScopeSet {
			continue
		}
		d.ViewPanes, d.InputPanes = append([]string(nil), v...), append([]string(nil), in...)
		d.ScopeSet = true
		m.devices[tok] = d
		changed = true
	}
	gen, snap := m.snapshotLocked()
	m.mu.Unlock()
	if changed {
		m.persist(gen, snap)
	}
}

// TokenScope returns an enrolled token's scope — "guest" for a share link, "device"
// for a paired device (scope "") — updating LastSeen, and ok=false for an unknown
// token. An EXPIRED guest link reads as unknown (pair-share-model): past its expiry
// the token stops authenticating exactly like a revoked one. auth() uses it to
// authorize per scope.
func (m *EnrollManager) TokenScope(tok string) (scope string, ok bool) {
	if tok == "" {
		return "", false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	d, ok := m.devices[tok]
	if !ok {
		return "", false
	}
	if d.Expired(m.now().Unix()) {
		return "", false
	}
	d.LastSeen = m.now().Unix()
	m.devices[tok] = d
	m.dirty = true
	if d.Scope == "guest" {
		return "guest", true
	}
	return "device", true
}

// TokenByID returns a GUEST link's token by its id, so a FULL caller (owner) can
// re-copy the share URL after minting (owner-remote-admin). Only guest entries are
// returned — a paired device's token is never handed back.
func (m *EnrollManager) TokenByID(id string) (token, label string, ok bool) {
	t, l, _, o := m.LinkByID(id)
	return t, l, o
}

// LinkByID is TokenByID plus the link's CODE, its short public form. Both come from one
// lookup because every caller that hands a link over shows both.
func (m *EnrollManager) LinkByID(id string) (token, label, code string, ok bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, d := range m.devices {
		if d.ID == id && d.Scope == "guest" {
			return d.Token, d.Name, d.Code, true
		}
	}
	return "", "", "", false
}

// DeviceByToken returns the enrolled device a token belongs to (for showing WHO
// is connected). Read-only; ok=false for the master token or any unknown token.
// IsOwnerDevice reports whether id names a device on the roster that is the owner's own
// (a paired device, not a share link). Push sends consult it; see PushManager.eligible.
func (m *EnrollManager) IsOwnerDevice(id string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, d := range m.devices {
		if d.ID == id {
			return d.Scope != scopeGuest
		}
	}
	return false
}

func (m *EnrollManager) DeviceByToken(tok string) (EnrolledDevice, bool) {
	if tok == "" {
		return EnrolledDevice{}, false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	d, ok := m.devices[tok]
	return d, ok
}

// ValidToken reports whether tok belongs to an enrolled device (best-effort
// LastSeen update, not persisted — kept cheap so it runs on every request).
func (m *EnrollManager) ValidToken(tok string) bool {
	if tok == "" {
		return false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	d, ok := m.devices[tok]
	if !ok {
		return false
	}
	if d.Expired(m.now().Unix()) {
		return false
	}
	d.LastSeen = m.now().Unix()
	m.devices[tok] = d
	return true
}

// SetPlatform records a device's self-reported client tag / sniffed browser platform
// (e.g. "iOS 17.5", "Safari · macOS") from the current request, so the paired-device
// roster shows what a device IS, not a generic name. In-memory + best-effort (like
// LastSeen); an empty value is ignored so a request without the header never clobbers a
// known one, and it only writes on a CHANGE (cheap on the hot auth path).
func (m *EnrollManager) SetPlatform(tok, platform string) { m.SetClient(tok, platform, "") }

// SetClient records what a device IS and where it connected from.
//
// Both are written on the hot auth path, so this marks the roster DIRTY rather than
// saving: a disk write per request is not acceptable, and losing the value entirely is
// what happened before. `platform` used to live only in memory, so a serve restart erased
// it — measured on the commander's own Mac, where the paired "browser" row had no platform
// at all despite having connected, while the phone (which re-reports on every request)
// still had one. A periodic flush keeps both.
//
// An empty value never clobbers a known one: a request without the header, or one from a
// path with no address, must not erase what an earlier request established.
func (m *EnrollManager) SetClient(tok, platform, ip string) {
	if tok == "" || (platform == "" && ip == "") {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	d, ok := m.devices[tok]
	if !ok {
		return
	}
	changed := false
	if platform != "" && d.Platform != platform {
		d.Platform, changed = platform, true
	}
	if ip != "" && d.LastIP != ip {
		d.LastIP, changed = ip, true
	}
	if changed {
		m.devices[tok] = d
		m.dirty = true
	}
}

// FlushIfDirty persists the roster when the hot path has changed it (last-seen, platform,
// address). Called from the serve tick — the alternative is writing on every request.
func (m *EnrollManager) FlushIfDirty() {
	m.mu.Lock()
	if !m.dirty || m.save == nil {
		m.mu.Unlock()
		return
	}
	m.dirty = false
	gen, snap := m.snapshotLocked()
	m.mu.Unlock()
	m.persist(gen, snap)
}

// Devices returns the roster (without tokens would be nicer for display, but the
// CLI that lists them runs out-of-process off the file; in-process callers get all).
func (m *EnrollManager) Devices() []EnrolledDevice {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.devicesLocked()
}

// Revoke removes a device by id, returning whether one was found.
func (m *EnrollManager) Revoke(id string) bool {
	found, _ := m.RevokeBy(id, true)
	return found
}

// RevokeBy removes a roster entry by id, honoring the caller's scope
// (owner-remote-admin, decision B): allowDevice=true (a master) may revoke ANY
// entry; allowDevice=false (an owner device) may revoke ONLY a `guest` link.
// Returns (removed, refused): refused=true means the entry exists but is a paired
// device the caller may not revoke — the handler maps that to 403.
func (m *EnrollManager) RevokeBy(id string, allowDevice bool) (removed, refused bool) {
	m.mu.Lock()
	for tok, d := range m.devices {
		if d.ID != id {
			continue
		}
		if !allowDevice && d.Scope != "guest" {
			m.mu.Unlock()
			return false, true // a paired device — owner may not revoke it
		}
		delete(m.devices, tok)
		gen, snap := m.snapshotLocked()
		m.mu.Unlock()
		m.persist(gen, snap)
		return true, false
	}
	m.mu.Unlock()
	return false, false // no such id
}

// devicesLocked snapshots the roster IN ORDER: most recently seen first, a device that
// has never checked in last, ties broken by enrolment then id.
//
// The order belongs to the data, not to each renderer. It came from a map, so two calls a
// second apart returned different orders — which is what the commander saw as "the menu bar
// and the app disagree": neither sorts, so each was showing a different shuffle of the same
// list. A never-seen device sorts last on purpose: an entry that has never connected is the
// least informative row on the page, and the most likely one to revoke.
func (m *EnrollManager) devicesLocked() []EnrolledDevice {
	out := make([]EnrolledDevice, 0, len(m.devices))
	for _, d := range m.devices {
		out = append(out, d)
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.LastSeen != b.LastSeen {
			return a.LastSeen > b.LastSeen // 0 (never seen) falls to the end
		}
		if a.EnrolledAt != b.EnrolledAt {
			return a.EnrolledAt > b.EnrolledAt
		}
		return a.ID < b.ID // total order, so the list never shuffles between polls
	})
	return out
}

func (m *EnrollManager) pruneLocked() {
	now := m.now().Unix()
	for c, exp := range m.codes {
		if now > exp {
			delete(m.codes, c)
			m.spent[c] = spentCode{why: RedeemExpired, at: now}
		}
	}
	for c, sp := range m.spent {
		if now-sp.at > spentKeepSec || len(m.spent) > spentKeepMax {
			delete(m.spent, c)
		}
	}
}

// cleanDeviceName keeps a bounded UTF-8 label without control characters.
func cleanDeviceName(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, strings.ToValidUTF8(s, ""))
	runes := []rune(strings.TrimSpace(s))
	if len(runes) > 40 {
		runes = runes[:40]
	}
	return string(runes)
}

func sanitizeDeviceName(s string) string {
	if name := cleanDeviceName(s); name != "" {
		return name
	}
	return "phone"
}

// RenameOwner edits a roster label without changing identity, authentication or scope.
func (m *EnrollManager) RenameOwner(id, name string) (string, bool) {
	name = cleanDeviceName(name)
	if name == "" {
		return "", false
	}
	m.mu.Lock()
	for tok, d := range m.devices {
		if d.ID != id || d.Scope == "guest" {
			continue
		}
		if d.Name == name && d.NameIsCustom {
			m.mu.Unlock()
			return name, true
		}
		d.Name = name
		d.NameIsCustom = true
		m.devices[tok] = d
		gen, snap := m.snapshotLocked()
		m.mu.Unlock()
		m.persist(gen, snap)
		return name, true
	}
	m.mu.Unlock()
	return "", false
}

// handleRenameDevice is master-only, like administering paired devices on the Mac.
func (s *Server) handleRenameDevice(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, errBody("method not allowed"))
		return
	}
	if callerScope(r.Context()) != scopeMaster {
		writeJSON(w, http.StatusForbidden, errBody("forbidden: paired devices are managed on the Mac"))
		return
	}
	if s.deps.Enroll == nil {
		writeJSON(w, http.StatusServiceUnavailable, errBody("enrollment not configured"))
		return
	}
	var body struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil || body.ID == "" || cleanDeviceName(body.Name) == "" {
		writeJSON(w, http.StatusBadRequest, errBody("invalid request"))
		return
	}
	name, ok := s.deps.Enroll.RenameOwner(body.ID, body.Name)
	if !ok {
		writeJSON(w, http.StatusNotFound, errBody("paired device not found"))
		return
	}
	lg.Act("act.device.rename", actorOf(r.Context()), body.ID, diag.OK, "renamed a paired device", "name", name)
	writeJSON(w, http.StatusOK, map[string]string{"id": body.ID, "name": name})
}

// handleEnroll implements POST /api/enroll — UNAUTHENTICATED, because the
// short-lived single-use code in the body IS the credential. It redeems the code
// for this device's own token, which auth then accepts going forward.
func (s *Server) handleEnroll(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, errBody("method not allowed"))
		return
	}
	if s.deps.Enroll == nil {
		writeJSON(w, http.StatusServiceUnavailable, errBody("enrollment not configured"))
		return
	}
	// Check the entire body before parsing or redeeming: a decoder can stop at a
	// valid JSON prefix while an oversized suffix remains unread. Bound the actual
	// stream, regardless of Content-Length (including chunked requests).
	payload, err := io.ReadAll(http.MaxBytesReader(w, r.Body, enrollBodyLimit))
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			writeJSON(w, http.StatusRequestEntityTooLarge, errBody("request too large"))
		} else {
			writeJSON(w, http.StatusBadRequest, errBody("invalid request"))
		}
		return
	}
	var body struct {
		EnrollCode string `json:"enrollCode"`
		Name       string `json:"name"`
	}
	if err := json.Unmarshal(payload, &body); err != nil || body.EnrollCode == "" {
		writeJSON(w, http.StatusBadRequest, errBody("invalid request"))
		return
	}
	// Guessing is what this door has to survive: a share link's code is short enough to
	// read out loud, which is a safe trade only while nobody can sit here trying codes.
	ip := clientIP(r)
	if s.redeem != nil && !s.redeem.allow(ip) {
		lg.Act("act.pair", "anonymous", "", diag.Refused, "too many codes were tried at once",
			"reason", "rate-limited", "via", via(r))
		writeJSON(w, http.StatusTooManyRequests, errBody("too many attempts; wait a minute"))
		return
	}
	d, why := s.deps.Enroll.RedeemWhy(body.EnrollCode, body.Name)
	if why != "" {
		if s.redeem != nil {
			s.redeem.failed(ip)
		}
		// The line 2026-09-19 needed: which of the three it was, and from where.
		lg.Act("act.pair", "anonymous", "", diag.Refused, "a pairing code was not accepted",
			"reason", why, "boot", s.deps.Enroll.Boot(), "via", via(r), "name", sanitizeDeviceName(body.Name))
		writeJSON(w, http.StatusUnauthorized, errBody("invalid or expired enroll code"))
		return
	}
	if d.Scope != "guest" {
		s.deps.Enroll.SetClient(d.Token, s.clientPlatform(r), clientIP(r))
	}
	// A guest code opens an existing share link; an owner code created a device. The
	// trail has to tell those apart: one handed out full control, the other handed out
	// the panes the owner had already chosen.
	msg, scope := "paired a device", "owner"
	if d.Scope == "guest" {
		msg, scope = "opened a share link with its code", "guest"
	}
	ctx := context.WithValue(r.Context(), accessDeviceCtxKey, d)
	ctx = context.WithValue(ctx, actorCtxKey, deviceActor(d))
	ctx = context.WithValue(ctx, scopeCtxKey, scopeDevice)
	if d.Scope == scopeGuest {
		ctx = context.WithValue(ctx, scopeCtxKey, scopeGuest)
	}
	// Resolve refreshed client metadata without ever recording the redeemed code.
	if current, ok := s.deps.Enroll.DeviceByToken(d.Token); ok {
		ctx = context.WithValue(ctx, accessDeviceCtxKey, current)
	}
	s.recordAccess(r.WithContext(ctx), "pair", http.StatusOK, 0)
	lg.Act("act.pair", deviceActor(d), d.ID, diag.OK, msg,
		"name", d.Name, "scope", scope, "via", via(r))
	// scope tells the client what it was given, so a phone that redeemed a share link's
	// code keeps that token as a guest rather than guessing from the link's form.
	resp := map[string]string{"token": d.Token, "deviceId": d.ID, "scope": scope}
	if name := strings.TrimSpace(s.cfg.ServerName); name != "" {
		resp["serverName"] = name
	}
	if id := strings.TrimSpace(s.cfg.ServerID); id != "" {
		resp["serverId"] = id
	}
	writeJSON(w, http.StatusOK, resp)
}

// deviceInfo is a device roster entry WITHOUT its token (safe to list). Scope is ""
// for a paired device or "guest" for a share link, so a lister can tell them apart.
type deviceInfo struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	NameIsCustom bool   `json:"nameIsCustom,omitempty"`
	EnrolledAt   int64  `json:"enrolledAt"`
	LastSeen     int64  `json:"lastSeen,omitempty"`
	Platform     string `json:"platform,omitempty"` // "iOS 17.5" / "Safari 17 · macOS" — what the device IS
	LastIP       string `json:"lastIP,omitempty"`   // where it last connected from
	Scope        string `json:"scope,omitempty"`
	// Per-link guest scope (pair-share-model), additive: absent on owner devices.
	ViewPanes  []string `json:"viewPanes,omitempty"`
	InputPanes []string `json:"inputPanes,omitempty"`
	ExpiresAt  int64    `json:"expiresAt,omitempty"`
}

// handleDevices implements GET /api/devices — FULL callers only (master or owner
// device; owner-remote-admin). Lists the enrolled devices (no tokens) so the menu
// bar / `gtmux devices` / the phone's manage screen can show them. A guest is
// refused (closing the prior unguarded path).
func (s *Server) handleDevices(w http.ResponseWriter, r *http.Request) {
	if !s.fullOnly(w, r) {
		return
	}
	if s.deps.Enroll == nil {
		writeJSON(w, http.StatusServiceUnavailable, errBody("enrollment not configured"))
		return
	}
	out := make([]deviceInfo, 0)
	for _, d := range s.deps.Enroll.Devices() {
		out = append(out, deviceInfo{ID: d.ID, Name: d.Name, NameIsCustom: d.NameIsCustom, EnrolledAt: d.EnrolledAt, LastSeen: d.LastSeen, Platform: d.Platform, LastIP: d.LastIP, Scope: d.Scope,
			ViewPanes: d.ViewPanes, InputPanes: d.InputPanes, ExpiresAt: d.ExpiresAt})
	}
	writeJSON(w, http.StatusOK, map[string]any{"devices": out})
}

// handleRevoke implements POST /api/devices/revoke {id} — scoped (owner-remote-
// admin, decision B): a guest is refused; an owner device may revoke ONLY a guest
// share link (never a paired device — that stays Mac/master-only); the master may
// revoke anything.
func (s *Server) handleRevoke(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, errBody("method not allowed"))
		return
	}
	if !s.fullOnly(w, r) { // guest refused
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
		writeJSON(w, http.StatusBadRequest, errBody("invalid request"))
		return
	}
	allowDevice := callerScope(r.Context()) == scopeMaster // owner may revoke only guest links
	removed, refused := s.deps.Enroll.RevokeBy(body.ID, allowDevice)
	if refused {
		lg.Act("act.revoke", actorOf(r.Context()), body.ID, diag.Refused,
			"revoking a paired device from another device was refused", "reason", "device-managed-on-mac")
		writeJSON(w, http.StatusForbidden, errBody("forbidden: paired devices are managed on the Mac"))
		return
	}
	if removed {
		lg.Act("act.revoke", actorOf(r.Context()), body.ID, diag.OK, "revoked a device's access")
	}
	// A revoked device must also stop receiving push — the roster and the push-token
	// store are separate, so drop any token bound to this device id (no-op if it never
	// registered one). This is the fix for a removed device that kept getting alerts.
	if removed && s.deps.Push != nil {
		s.deps.Push.UnregisterByDevice(body.ID)
	}
	writeJSON(w, http.StatusOK, map[string]bool{"revoked": removed})
}

// handleEnrollMint implements POST /api/enroll/mint — master or an existing device.
// It hands back a fresh short-lived code for a pairing QR, so an already-trusted
// surface can enroll a new phone without ever putting a lasting token in the QR.
//
// "Already-trusted" excludes a guest, and that sentence was the only thing enforcing
// it. A guest share link is handed to other people on purpose, scoped to named panes
// and expiring; minting is how a surface promotes a NEW one to device scope, which is
// what the owner's own phone holds. Reaching this route from a guest link turned a
// restricted view into the owner's, and every gate downstream was then answering the
// right question about the wrong caller.
//
// fullOnly is the same gate share management uses, and its comment already records
// closing this hole once on the neighbouring device-list route. That fix was applied
// where it was noticed rather than where the property lives, so this route kept it.
func (s *Server) handleEnrollMint(w http.ResponseWriter, r *http.Request) {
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
	code := s.deps.Enroll.Mint()
	lg.Act("act.mint", actorOf(r.Context()), "pairing code", diag.OK, "issued a one-time pairing code",
		"expires_sec", int(enrollCodeTTL.Seconds()))
	writeJSON(w, http.StatusOK, map[string]any{
		"enrollCode":   code,
		"expiresInSec": int(enrollCodeTTL.Seconds()),
		// The boot the code belongs to, in the same response, so a client cannot
		// record a code against a boot that changed between two requests.
		"boot": s.deps.Enroll.Boot(),
	})
}

func randHex(nbytes int) string {
	b := make([]byte, nbytes)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
