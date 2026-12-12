package server

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/chenchaoyi/gtmux/internal/diag"
	"github.com/chenchaoyi/gtmux/internal/prompt"
	"github.com/chenchaoyi/gtmux/internal/sessionpolicy"
)

// DeviceToken is a registered push target. The Mac (gtmux serve) keeps these so
// the relay can stay stateless — every push intent carries its own token.
type DeviceToken struct {
	Token    string `json:"token"`
	Platform string `json:"platform"` // "ios" | "android" | "harmony"
	// APNs environment this token belongs to: "sandbox" (dev-signed build) or
	// "production" (App Store / TestFlight). Forwarded on each intent so ONE relay
	// serves both. Empty = let the relay fall back to its default.
	Env string `json:"env,omitempty"`
	// Kinds the device wants ("waiting"/"done"). Empty = all (backward compat),
	// so a device can opt out of e.g. "done" notifications.
	Kinds []string `json:"kinds,omitempty"`
	// DeviceID is the roster id of the enrolled device that registered this token —
	// stamped server-side at register from the caller's own bearer token, NEVER the
	// request body. Revoking that device drops the token (UnregisterByDevice); the
	// CLI can inspect/clear by it. Empty = no device: either the serve's own token
	// registered it (Origin "master") or it is UNATTRIBUTED, paused until registered
	// again and cleared by the "orphans" selector; see Origin.
	DeviceID string `json:"deviceId,omitempty"`
	// Origin is "master" for a token registered with the serve's own token: the owner, at
	// the Mac's own credential, so there is no device to bind. Stamped server-side like
	// DeviceID, never read from the body. A token with neither is UNATTRIBUTED: stored
	// before either existed, by the owner or, before registration was owner-only, by a
	// share link, and nothing in the record tells which (v0.28.0 accepted a guest's
	// register with no device id at all). It is kept but not sent to until it is
	// registered again, which the owner's app does on launch, on returning to the
	// foreground and on a settings change; a share link can no longer register.
	Origin string `json:"origin,omitempty"`
	// ActivityStartToken is the iOS 17.2+ ActivityKit push-to-start token persisted per
	// device so the server can start a Live Activity remotely even after app kill or restart.
	ActivityStartToken string `json:"activityStartToken,omitempty"`
	// SnoozeUntil is the Unix timestamp (seconds) until which visible alert pushes
	// are suppressed for this token. Persisted in push-tokens.json so snooze survives
	// `gtmux serve` restarts and resumes automatically once expired.
	SnoozeUntil int64 `json:"snooze_until,omitempty"`
}

// originMaster marks a token registered with the serve's own token; see DeviceToken.Origin.
const originMaster = "master"

// attributed reports whether the token says who registered it: an enrolled device, or
// the serve's own token.
func (d DeviceToken) attributed() bool { return d.DeviceID != "" || d.Origin == originMaster }

// wants reports whether this device wants a notification of the given kind.
func (d DeviceToken) wants(kind string) bool {
	if len(d.Kinds) == 0 {
		return true
	}
	for _, k := range d.Kinds {
		if k == kind || (kind == "error" && k == "waiting") || (kind == KindHQHighlight && k == "waiting") {
			return true
		}
	}
	return false
}

// PushIntent is one notification to deliver, sent from gtmux serve to the relay.
// It is intentionally minimal (no conversation content) — title/body are short
// status lines, so a dumb relay only ever sees a device token + a one-liner.
type PushIntent struct {
	Token    string `json:"token"`
	Platform string `json:"platform"`
	Env      string `json:"env,omitempty"` // APNs env of this token — relay routes on it
	Title    string `json:"title"`
	Body     string `json:"body"`
	Pane     string `json:"pane"`               // jump target for the notification tap
	Kind     string `json:"kind"`               // "waiting" | "done"
	Subtitle string `json:"subtitle,omitempty"` // this Mac's name — WHICH server, for multi-server
	// Options is how many numbered choices the waiting pane is actually offering, so the
	// relay can pick a quick-reply category with THAT many buttons.
	//
	// It exists because the buttons were lying. An iOS category's actions are fixed at
	// registration, so every waiting push showed "1 · Yes / 2 · Always / 3 · No" — and on
	// the two-option prompt Claude shows constantly ("1. Yes / 2. No, and tell Claude what
	// to do"), the button labelled ALWAYS sent the answer that means NO, while a third
	// button offered a digit that was not a choice at all. Labels now say only the number;
	// the count decides how many appear.
	//
	// A POINTER on purpose: absent (an older Mac that cannot count) must stay
	// distinguishable from 0 (a new Mac saying "no parseable menu — offer no buttons").
	Options *int `json:"options,omitempty"`
	// Live Activity push-to-start/update/end: when set, Token is the activity push token
	// (or iOS 17.2+ push-to-start token when Event == "start").
	LiveActivity   bool           `json:"liveActivity,omitempty"`
	Event          string         `json:"event,omitempty"` // "start" | "update" | "end"
	ContentState   map[string]any `json:"contentState,omitempty"`
	StaleDate      int64          `json:"staleDate,omitempty"`
	DismissalDate  int64          `json:"dismissalDate,omitempty"`
	Timestamp      int64          `json:"timestamp,omitempty"`
	Priority       int            `json:"priority,omitempty"` // 5 (keepalive) or 10 (urgent)
	RelevanceScore *float64       `json:"relevanceScore,omitempty"`
	AttributesType string         `json:"attributesType,omitempty"`
	Attributes     map[string]any `json:"attributes,omitempty"`
	Alert          map[string]any `json:"alert,omitempty"`
	// Silent badge/dismiss sync: a content-available push (no alert) that keeps
	// the app-icon badge correct on every device and dismisses a resolved agent's
	// banner. Badge is the absolute waiting count; CollapseID is server-scoped.
	Silent            bool   `json:"silent,omitempty"`
	Badge             *int   `json:"badge,omitempty"`
	CollapseID        string `json:"collapseId,omitempty"`
	ThreadID          string `json:"threadId,omitempty"`
	InterruptionLevel string `json:"interruptionLevel,omitempty"`
	Expiration        int64  `json:"expiration,omitempty"`
	Sound             string `json:"sound,omitempty"`
	AgentKey          string `json:"agentKey,omitempty"`
	ServerID          string `json:"serverId,omitempty"`
	SessionID         string `json:"sessionId,omitempty"`
	HomeID            string `json:"homeId,omitempty"`
	PromptID          string `json:"promptId,omitempty"`
	ErrorText         string `json:"errorText,omitempty"`
	DismissPane       string `json:"dismissPane,omitempty"`
}

// Relay forwards a push intent onward to the push gateway (APNs/FCM/HMS). The
// HTTP implementation talks to the gtmux push relay service; tests use a fake.
type Relay interface {
	Send(PushIntent) error
}

// PushManager holds registered device tokens and, on each agent alert, forwards
// one intent per token to the relay. It owns no APNs credentials (those live in
// the relay), so the Mac only ever makes an outbound HTTPS call.
type PushManager struct {
	mu     sync.Mutex
	tokens map[string]DeviceToken
	// activity push tokens for Live Activity push-to-update (in-memory; the app
	// re-registers on each launch / activity start). token → APNs env (for routing).
	activityTokens map[string]string
	// activityDev is the roster id of the device that registered each activity token,
	// stamped from its bearer token like DeviceToken.DeviceID. Revoking the device drops
	// its activity tokens with its alert tokens; the activity tokens had no owner, so a
	// revoked phone's lock-screen card went on receiving updates (2026-10-06 audit).
	activityDev map[string]string
	// eligible says whether a device id may still receive this Mac's pushes: an enrolled
	// device that is not a share link. Set by the server from the roster; nil allows all.
	// A token whose device fails it is skipped at send time, NOT deleted: a guest link
	// registered before registration was owner-only, and its token stays in the store
	// (visible to `gtmux devices --push`, removable there) but is never sent to.
	eligible func(deviceID string) bool
	// When each token was registered and when a push last went out for it. Kept so
	// the link can be INSPECTED: a Live Activity that quietly stops updating is
	// otherwise invisible from every side — the card just freezes with its own timer
	// still running, and nothing on the Mac says whether a token is even held.
	activityAt map[string]int64
	lastPushAt int64
	// A push that did not land. Counted rather than alerted: one failure on a phone in
	// a lift is ordinary; a count that keeps climbing is a channel that has stopped.
	activityFails       int
	activityConsecFails int
	activityLastSuccess int64
	lastFailAt          int64
	pushFails           int
	pushConsecFails     int
	pushLastSuccess     int64
	lastPushFailAt      int64
	// lastBadgeWaiting tracks the last waiting count pushed via silent badge sync so
	// working/idle flips with unchanged Waiting (especially 0->0) never emit redundant
	// silent badge=0 pushes that wipe Android done banners or clobber multi-host badges.
	lastBadgeWaiting int
	// Per-token serialized + coalesced Live Activity queues (latest pending intent wins).
	actQueues map[string]*actTokenQueue
	// Per-device Push-to-Start cooldown (unix seconds) so active fleets don't spam starts.
	startCooldown map[string]int64
	// statusSource is checked immediately before a done push leaves the Mac. A pane
	// can start a new turn after the hub queued the prior completion alert; sending
	// that queued alert would make the phone report a finished task that is running.
	statusSource func() []AgentStatus
	// The last tally pushed, so a newly registered activity gets the current state
	// instead of waiting for the fleet to change.
	lastTally atomic.Pointer[Tally]
	relay     Relay
	save      func([]DeviceToken) // optional persistence hook
	// gen numbers every persisted token snapshot (bumped under mu), and savedGen is
	// the newest snapshot written to disk (under saveMu). Because snapshots are
	// taken under mu and persisted after releasing it, monotonic gating prevents an
	// older concurrent save from overwriting a newer mutation (such as a revoke).
	gen      uint64
	saveMu   sync.Mutex
	savedGen uint64
	// format returns the copy AND how many numbered choices the pane offers, so the
	// quick-reply category can have that many buttons. -1 = unknown (no counting).
	format     func(Alert) (title, body string, options int)
	serverName string           // this Mac's name → notification subtitle (WHICH server)
	serverID   string           // stable short server scope for collapse-id, thread-id, and routing
	now        func() time.Time // optional clock override for deterministic tests; defaults to time.Now
}

func (p *PushManager) nowTime() time.Time {
	if p != nil {
		p.mu.Lock()
		fn := p.now
		p.mu.Unlock()
		if fn != nil {
			return fn()
		}
	}
	return time.Now()
}

type actTokenQueue struct {
	running bool
	hasNext bool
	next    PushIntent
	nextDev string
	endDrop bool
}

// SetServerID sets the stable server identifier used to scope collapse-id, thread-id,
// and push routing across multi-host fleets.
func (p *PushManager) SetServerID(id string) {
	if p == nil {
		return
	}
	p.mu.Lock()
	p.serverID = strings.TrimSpace(id)
	p.mu.Unlock()
}

func (p *PushManager) effectiveServerID() string {
	p.mu.Lock()
	id, name := p.serverID, p.serverName
	p.mu.Unlock()
	if id != "" {
		return id
	}
	if name == "" {
		return ""
	}
	sum := sha256.Sum256([]byte("gtmux-server\x00" + name))
	return fmt.Sprintf("%x", sum[:6])
}

// SetStatusSource lets the server revalidate queued completion alerts against the
// latest radar snapshot. It is optional for standalone PushManager tests/users.
func (p *PushManager) SetStatusSource(source func() []AgentStatus) {
	if p == nil {
		return
	}
	p.mu.Lock()
	p.statusSource = source
	p.mu.Unlock()
}

// NewPushManager builds a manager seeded with any persisted tokens. relay may be
// a no-op (empty relay URL) — registration still works, forwarding is just off.
func NewPushManager(relay Relay, initial []DeviceToken, save func([]DeviceToken), serverName string, format func(Alert) (string, string, int)) *PushManager {
	m := &PushManager{
		tokens:         map[string]DeviceToken{},
		activityTokens: map[string]string{},
		actQueues:      map[string]*actTokenQueue{},
		startCooldown:  map[string]int64{},
		relay:          relay,
		save:           save,
		format:         format,
		serverName:     serverName,
	}
	for _, d := range initial {
		if d.Token != "" {
			m.tokens[d.Token] = d
		}
	}
	return m
}

// Register adds or refreshes a device token and persists the set (preserving any
// previously persisted ActivityStartToken and active SnoozeUntil for the same owner
// when omitted).
func (p *PushManager) Register(d DeviceToken) {
	if d.Token == "" {
		return
	}
	if d.Platform == "" {
		d.Platform = "ios"
	}
	nowUnix := p.nowTime().Unix()
	p.mu.Lock()
	if prev, ok := p.tokens[d.Token]; ok {
		if d.ActivityStartToken == "" && prev.ActivityStartToken != "" {
			d.ActivityStartToken = prev.ActivityStartToken
		}
		if d.SnoozeUntil == 0 && prev.SnoozeUntil > nowUnix && prev.DeviceID == d.DeviceID && prev.Origin == d.Origin {
			d.SnoozeUntil = prev.SnoozeUntil
		}
	}
	p.tokens[d.Token] = d
	gen, snap := p.persistSnapshotLocked()
	p.mu.Unlock()
	p.persist(gen, snap)
}

// Snooze sets or clears a host-side visible-alert snooze window on registered tokens
// owned by the caller (matching DeviceID when non-empty, or Origin == "master" for
// master-token callers). When token is non-empty, only that owned token is updated;
// otherwise all registered tokens owned by the caller are updated. durationSec == 0
// clears snooze immediately; positive values are clamped to maxPushSnoozeSec.
// Persists atomically only when at least one token's SnoozeUntil changes.
func (p *PushManager) Snooze(deviceID, origin, token string, durationSec int, now time.Time) (snoozeUntil int64, matched int) {
	if p == nil {
		return 0, 0
	}
	if deviceID == "" && origin != originMaster {
		return 0, 0
	}
	if now.IsZero() {
		now = p.nowTime()
	}
	var targetUntil int64
	if durationSec > 0 {
		if durationSec > maxPushSnoozeSec {
			durationSec = maxPushSnoozeSec
		}
		targetUntil = now.Unix() + int64(durationSec)
	}
	p.mu.Lock()
	changed := false
	for tok, d := range p.tokens {
		if token != "" && tok != token {
			continue
		}
		owned := false
		if deviceID != "" {
			owned = d.DeviceID == deviceID
		} else if origin == originMaster {
			owned = d.Origin == originMaster
		}
		if !owned {
			continue
		}
		matched++
		if d.SnoozeUntil != targetUntil {
			d.SnoozeUntil = targetUntil
			p.tokens[tok] = d
			changed = true
		}
	}
	var gen uint64
	var snap []DeviceToken
	if changed {
		gen, snap = p.persistSnapshotLocked()
	}
	p.mu.Unlock()
	if changed {
		p.persist(gen, snap)
	}
	if matched == 0 {
		return 0, 0
	}
	return targetUntil, matched
}

// Unregister drops a device token — the phone has unpaired this Mac (removed the
// server), so this Mac must stop forwarding alerts and silent-badge pushes to it.
// Idempotent; persists only when the token was actually present. Each Mac keeps its
// own token set, so removing one paired server never affects the others.
func (p *PushManager) Unregister(token string) {
	if token == "" {
		return
	}
	p.mu.Lock()
	_, had := p.tokens[token]
	delete(p.tokens, token)
	var gen uint64
	var snap []DeviceToken
	if had {
		gen, snap = p.persistSnapshotLocked()
	}
	p.mu.Unlock()
	if had {
		p.persist(gen, snap)
	}
}

// UnregisterByDevice drops EVERY token bound to an enrolled device id (a device may
// have registered more than once across reinstalls), its Live Activity tokens included,
// so revoking that device stops its notifications without touching the on-disk store by
// hand. An empty id is a no-op — a legacy revoke must NOT blanket-drop the tokens with
// an empty id (the serve's own, and the paused unattributed ones; `forget orphans` is the
// way to clear the latter). Persists only when something was removed. Returns the count of
// alert tokens removed.
func (p *PushManager) UnregisterByDevice(deviceID string) int {
	if deviceID == "" {
		return 0
	}
	return p.forget(deviceID, false, false)
}

// SetEligible installs the roster check sends consult; see PushManager.eligible.
func (p *PushManager) SetEligible(fn func(deviceID string) bool) {
	p.mu.Lock()
	p.eligible = fn
	p.mu.Unlock()
}

// sendableToken reports whether an alert token may be sent to now: an attributed token
// whose device, if any, may still receive pushes. An unattributed token is paused; see
// DeviceToken.Origin.
func (p *PushManager) sendableToken(d DeviceToken) bool {
	return d.attributed() && p.sendableTo(d.DeviceID)
}

// sendableTo reports whether a token registered by deviceID may be sent to now. An
// empty id is the serve's own token: Live Activity tokens are held in memory only, so
// every one was registered after registration became owner-only. Checked per token at
// send time, so a device revoked while a send is being prepared is skipped from then
// on; a request already handed to the relay is not recalled.
func (p *PushManager) sendableTo(deviceID string) bool {
	if deviceID == "" {
		return true
	}
	p.mu.Lock()
	fn := p.eligible
	p.mu.Unlock()
	return fn == nil || fn(deviceID)
}

// Forget drops tokens by selector for the master-token cleanup surface:
// a non-empty deviceID drops that device's tokens; orphans drops only UNATTRIBUTED
// tokens (empty deviceId and an origin other than "master"; a token bound to a device
// that is gone is not an orphan, the device id selects it); all drops every token.
// Persists once if anything changed; returns the count removed.
func (p *PushManager) Forget(deviceID string, orphans, all bool) int {
	return p.forget(deviceID, orphans, all)
}

func (p *PushManager) forget(deviceID string, orphans, all bool) int {
	type endedAct struct{ token, env string }
	p.mu.Lock()
	removed := 0
	for tok, d := range p.tokens {
		match := all ||
			(orphans && !d.attributed()) ||
			(deviceID != "" && d.DeviceID == deviceID)
		if match {
			delete(p.tokens, tok)
			removed++
		}
	}
	var ended []endedAct
	for tok, env := range p.activityTokens {
		dev := p.activityDev[tok]
		match := all ||
			(orphans && dev == "") ||
			(deviceID != "" && dev == deviceID)
		if match {
			ended = append(ended, endedAct{tok, env})
			delete(p.activityTokens, tok)
			delete(p.activityAt, tok)
			delete(p.activityDev, tok)
		}
	}
	if all {
		clear(p.startCooldown)
	} else if deviceID != "" {
		delete(p.startCooldown, deviceID)
	}
	var gen uint64
	var snap []DeviceToken
	if removed > 0 {
		gen, snap = p.persistSnapshotLocked()
	}
	relay := p.relay
	p.mu.Unlock()
	if removed > 0 {
		p.persist(gen, snap)
	}
	if relay != nil && len(ended) > 0 {
		now := time.Now().Unix()
		for _, ea := range ended {
			p.enqueueActivityIntent(ea.token, "", PushIntent{
				Token: ea.token, Env: ea.env, LiveActivity: true, Event: "end",
				Timestamp: now, DismissalDate: now, Priority: 5,
			}, false)
		}
	}
	return removed
}

// UnregisterActivity drops a Live Activity push token (the device removed this
// server) so this Mac stops pushing lock-screen tally updates to it — and, when the
// token was actually held, best-effort pushes an END with immediate dismissal-date
// so a card this Mac was keeping alive disappears right away. Idempotent.
func (p *PushManager) UnregisterActivity(token string) {
	if token == "" {
		return
	}
	p.mu.Lock()
	env, had := p.activityTokens[token]
	delete(p.activityTokens, token)
	delete(p.activityAt, token)
	delete(p.activityDev, token)
	relay := p.relay
	p.mu.Unlock()
	if had && relay != nil {
		now := time.Now().Unix()
		p.enqueueActivityIntent(token, "", PushIntent{
			Token: token, Env: env, LiveActivity: true, Event: "end",
			Timestamp: now, DismissalDate: now, Priority: 10,
		}, false)
	}
}

func (p *PushManager) snapshotLocked() []DeviceToken {
	out := make([]DeviceToken, 0, len(p.tokens))
	for _, d := range p.tokens {
		out = append(out, d)
	}
	return out
}

func (p *PushManager) persistSnapshotLocked() (uint64, []DeviceToken) {
	p.gen++
	return p.gen, p.snapshotLocked()
}

func (p *PushManager) persist(gen uint64, snap []DeviceToken) {
	if p.save == nil {
		return
	}
	p.saveMu.Lock()
	defer p.saveMu.Unlock()
	if gen <= p.savedGen {
		return
	}
	p.save(snap)
	p.savedGen = gen
}

// Tokens returns a snapshot of the registered device tokens.
func (p *PushManager) Tokens() []DeviceToken {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.snapshotLocked()
}

// RegisterActivity records a Live Activity push token so the tally can be pushed
// to the lock screen even when the app is closed.
func (p *PushManager) RegisterActivity(token, env string) { p.RegisterActivityFor(token, env, "") }

// RegisterActivityFor is RegisterActivity for a token registered by an enrolled device,
// evicting any superseded activity tokens previously held for that same deviceID and
// unicasting the current tally ONLY to the newly registered token.
func (p *PushManager) RegisterActivityFor(token, env, deviceID string) {
	if token == "" {
		return
	}
	p.mu.Lock()
	if p.activityTokens == nil {
		p.activityTokens = map[string]string{}
	}
	if p.activityDev == nil {
		p.activityDev = map[string]string{}
	}
	if p.activityAt == nil {
		p.activityAt = map[string]int64{}
	}
	if deviceID != "" {
		for oldTok, oldDev := range p.activityDev {
			if oldDev == deviceID && oldTok != token {
				delete(p.activityTokens, oldTok)
				delete(p.activityAt, oldTok)
				delete(p.activityDev, oldTok)
			}
		}
		p.activityDev[token] = deviceID
	} else {
		delete(p.activityDev, token)
	}
	p.activityTokens[token] = env
	p.activityAt[token] = time.Now().Unix()
	p.mu.Unlock()
	if last := p.lastTally.Load(); last != nil {
		p.pushLiveActivityTo(*last, token, env, deviceID, 10)
	}
}

// RegisterActivityStartFor persists an iOS 17.2+ ActivityKit push-to-start token on
// the matching device's alert token record(s) so this Mac can remotely start a Live
// Activity even when the app was killed or `gtmux serve` restarted.
func (p *PushManager) RegisterActivityStartFor(startToken, env, deviceID string) {
	if p == nil {
		return
	}
	p.mu.Lock()
	changed := false
	for tok, d := range p.tokens {
		if d.Platform != "" && d.Platform != "ios" {
			continue
		}
		match := (deviceID != "" && d.DeviceID == deviceID) || (deviceID == "" && d.Origin == originMaster)
		if !match {
			continue
		}
		if d.ActivityStartToken != startToken || (env != "" && d.Env == "") {
			d.ActivityStartToken = startToken
			if env != "" && d.Env == "" {
				d.Env = env
			}
			p.tokens[tok] = d
			changed = true
		}
	}
	var gen uint64
	var snap []DeviceToken
	if changed {
		gen, snap = p.persistSnapshotLocked()
	}
	p.mu.Unlock()
	if changed {
		p.persist(gen, snap)
	}
}

// RepushLast re-sends the last tally to every registered activity. Called when a phone
// reconnects: it may be holding a card from before it went away, and nothing else
// re-sends — the next push waits for the fleet to change.
func (p *PushManager) RepushLast() {
	if p == nil {
		return
	}
	if last := p.lastTally.Load(); last != nil {
		p.PushLiveActivity(*last)
	}
}

// RememberTally keeps the last tally so a newly registered activity can be handed the
// current state immediately. Written by the hub's tally hook, read on registration.
func (p *PushManager) RememberTally(t Tally) {
	if p == nil {
		return
	}
	p.lastTally.Store(&t)
}

func truncateRunes(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	if max <= 1 {
		return string(r[:max])
	}
	return strings.TrimSpace(string(r[:max-1])) + "…"
}

func tallyTotalWorkers(t Tally) int {
	return t.Waiting + t.Working + t.Idle + t.Errored + t.Bg + t.Running
}

func tallyRelevanceScore(t Tally) float64 {
	switch {
	case t.Waiting > 0:
		return 100
	case t.Errored > 0:
		return 90
	case t.Working > 0 || t.Bg > 0 || t.Running > 0:
		return 60
	case t.Idle > 0:
		return 20
	default:
		return 10
	}
}

func buildLiveActivityContentState(t Tally, serverID string) map[string]any {
	items := make([]map[string]any, 0, len(t.Items))
	for _, it := range t.Items {
		row := map[string]any{
			"title":  truncateRunes(it.Title, 90),
			"status": it.Status,
			"since":  it.Since,
		}
		if it.PaneID != "" {
			row["paneId"] = it.PaneID
		}
		if key := canonicalAgentKey(it.Agent); key != "" {
			row["agent"] = key
		}
		items = append(items, row)
	}
	cs := map[string]any{
		"waiting":        t.Waiting,
		"working":        t.Working,
		"idle":           t.Idle,
		"errored":        t.Errored,
		"bg":             t.Bg,
		"running":        t.Running,
		"waitingTitle":   truncateRunes(t.WaitingTitle, 120),
		"waitingSession": truncateRunes(t.WaitingSession, 64),
		"items":          items,
		"more":           t.More,
	}
	if t.WaitingPane != "" {
		cs["waitingPane"] = t.WaitingPane
	}
	if key := canonicalAgentKey(t.WaitingAgent); key != "" {
		cs["waitingAgent"] = key
	}
	if serverID != "" {
		cs["serverId"] = serverID
	}
	return cs
}

// PushLiveActivityBeat refreshes Live Activity stale-dates on the periodic 5-minute
// heartbeat using low priority (apns-priority: 5) so Apple's push budget is conserved.
func (p *PushManager) PushLiveActivityBeat(t Tally) {
	if tallyTotalWorkers(t) == 0 {
		return
	}
	p.pushLiveActivityWithPriority(t, 5, false)
}

// PushLiveActivity forwards the current tally to every registered Live Activity
// push token (serialized + coalesced per token, with source timestamps). When all
// workers have exited (total == 0), ends active cards immediately with dismissal-date.
func (p *PushManager) PushLiveActivity(t Tally) {
	p.pushLiveActivityWithPriority(t, 10, true)
}

func (p *PushManager) pushLiveActivityWithPriority(t Tally, priority int, allowStart bool) {
	if p == nil || p.relay == nil {
		return
	}
	type actTok struct{ token, env, dev string }
	now := time.Now().Unix()
	total := tallyTotalWorkers(t)
	serverID := p.effectiveServerID()

	p.mu.Lock()
	toks := make([]actTok, 0, len(p.activityTokens))
	activeDevs := make(map[string]bool, len(p.activityDev))
	for tok, env := range p.activityTokens {
		dev := p.activityDev[tok]
		toks = append(toks, actTok{tok, env, dev})
		if dev != "" {
			activeDevs[dev] = true
		}
	}
	if len(toks) > 0 {
		p.lastPushAt = now
	}
	serverName := p.serverName
	// Collect Push-to-Start candidates for devices with active work and no live card.
	type startCand struct{ token, env, dev string }
	var starts []startCand
	if allowStart && (t.Waiting > 0 || t.Working > 0 || t.Errored > 0) {
		if p.startCooldown == nil {
			p.startCooldown = map[string]int64{}
		}
		seenStart := map[string]bool{}
		for _, d := range p.tokens {
			if !d.attributed() {
				continue
			}
			if d.ActivityStartToken == "" || seenStart[d.ActivityStartToken] {
				continue
			}
			if d.Platform != "" && d.Platform != "ios" {
				continue
			}
			if d.DeviceID != "" && activeDevs[d.DeviceID] {
				continue
			}
			if d.DeviceID == "" && len(toks) > 0 {
				continue
			}
			coolKey := d.DeviceID
			if coolKey == "" {
				coolKey = d.ActivityStartToken
			}
			if now-p.startCooldown[coolKey] < 60 {
				continue
			}
			p.startCooldown[coolKey] = now
			seenStart[d.ActivityStartToken] = true
			starts = append(starts, startCand{token: d.ActivityStartToken, env: d.Env, dev: d.DeviceID})
		}
	}
	p.mu.Unlock()

	if total == 0 {
		for _, tk := range toks {
			if !p.sendableTo(tk.dev) {
				continue
			}
			p.enqueueActivityIntent(tk.token, tk.dev, PushIntent{
				Token: tk.token, Env: tk.env, LiveActivity: true, Event: "end",
				Timestamp: now, DismissalDate: now, Priority: 5,
			}, true)
		}
		return
	}

	cs := buildLiveActivityContentState(t, serverID)
	stale := now + int64(liveActivityStale/time.Second)
	score := tallyRelevanceScore(t)
	for _, tk := range toks {
		if !p.sendableTo(tk.dev) {
			continue
		}
		p.enqueueActivityIntent(tk.token, tk.dev, PushIntent{
			Token: tk.token, Env: tk.env, LiveActivity: true, Event: "update",
			ContentState: cs, StaleDate: stale, Timestamp: now, Priority: priority,
			RelevanceScore: &score,
		}, false)
	}
	if len(starts) > 0 {
		attrs := map[string]any{"title": "gtmux", "server": serverName}
		if serverID != "" {
			attrs["serverId"] = serverID
		}
		for _, sc := range starts {
			if !p.sendableTo(sc.dev) {
				continue
			}
			p.enqueueActivityIntent(sc.token, sc.dev, PushIntent{
				Token: sc.token, Env: sc.env, LiveActivity: true, Event: "start",
				AttributesType: "GtmuxActivityAttributes", Attributes: attrs,
				ContentState: cs, StaleDate: stale, Timestamp: now, Priority: 10,
				RelevanceScore: &score,
			}, false)
		}
	}
}

func (p *PushManager) pushLiveActivityTo(t Tally, token, env, dev string, priority int) {
	if p == nil || p.relay == nil || token == "" || !p.sendableTo(dev) {
		return
	}
	now := time.Now().Unix()
	if tallyTotalWorkers(t) == 0 {
		p.enqueueActivityIntent(token, dev, PushIntent{
			Token: token, Env: env, LiveActivity: true, Event: "end",
			Timestamp: now, DismissalDate: now, Priority: 5,
		}, true)
		return
	}
	cs := buildLiveActivityContentState(t, p.effectiveServerID())
	stale := now + int64(liveActivityStale/time.Second)
	score := tallyRelevanceScore(t)
	p.mu.Lock()
	p.lastPushAt = now
	p.mu.Unlock()
	p.enqueueActivityIntent(token, dev, PushIntent{
		Token: token, Env: env, LiveActivity: true, Event: "update",
		ContentState: cs, StaleDate: stale, Timestamp: now, Priority: priority,
		RelevanceScore: &score,
	}, false)
}

// enqueueActivityIntent serializes Live Activity pushes per token and coalesces
// bursts (keeping only the latest pending intent while one send is in flight), so
// rapid status flips never race out of order over HTTP.
func (p *PushManager) enqueueActivityIntent(token, dev string, intent PushIntent, dropAfterEnd bool) {
	p.mu.Lock()
	if p.actQueues == nil {
		p.actQueues = map[string]*actTokenQueue{}
	}
	q := p.actQueues[token]
	if q == nil {
		q = &actTokenQueue{}
		p.actQueues[token] = q
	}
	q.next = intent
	q.nextDev = dev
	q.hasNext = true
	q.endDrop = dropAfterEnd
	if q.running {
		p.mu.Unlock()
		return
	}
	q.running = true
	p.mu.Unlock()

	go p.drainActivityQueue(token, q)
}

func (p *PushManager) drainActivityQueue(token string, q *actTokenQueue) {
	for {
		p.mu.Lock()
		if !q.hasNext {
			q.running = false
			delete(p.actQueues, token)
			p.mu.Unlock()
			return
		}
		intent := q.next
		dev := q.nextDev
		dropAfterEnd := q.endDrop
		q.hasNext = false
		q.endDrop = false
		relay := p.relay
		p.mu.Unlock()

		if relay == nil {
			continue
		}
		if dev != "" && !p.sendableTo(dev) {
			continue
		}
		err := relay.Send(intent)
		if err == nil {
			p.noteActivitySuccess()
			if dropAfterEnd && intent.Event == "end" {
				p.forgetActivity(token)
			}
			continue
		}
		var ae *APNsError
		if errors.As(err, &ae) && ae.Gone() {
			if intent.Event == "start" {
				p.forgetActivityStartToken(token)
			} else {
				p.forgetActivity(token)
			}
			continue
		}
		p.noteActivityFailure()
	}
}

func (p *PushManager) forgetActivityStartToken(startToken string) {
	p.mu.Lock()
	changed := false
	for tok, d := range p.tokens {
		if d.ActivityStartToken == startToken {
			d.ActivityStartToken = ""
			p.tokens[tok] = d
			changed = true
		}
	}
	var gen uint64
	var snap []DeviceToken
	if changed {
		gen, snap = p.persistSnapshotLocked()
	}
	p.mu.Unlock()
	if changed {
		p.persist(gen, snap)
	}
}

// forgetActivity drops a token APNs has told us is dead.
func (p *PushManager) forgetActivity(token string) {
	p.mu.Lock()
	delete(p.activityTokens, token)
	delete(p.activityAt, token)
	delete(p.activityDev, token)
	p.mu.Unlock()
}

// noteActivitySuccess resets the consecutive Live Activity failure streak once
// a delivery succeeds so transient network blips stop warning after recovery.
func (p *PushManager) noteActivitySuccess() {
	now := time.Now().Unix()
	p.mu.Lock()
	p.activityConsecFails = 0
	p.activityLastSuccess = now
	p.lastPushAt = now
	p.mu.Unlock()
}

// notePushSuccess resets the consecutive alert/silent push failure streak once
// a delivery succeeds.
func (p *PushManager) notePushSuccess() {
	now := time.Now().Unix()
	p.mu.Lock()
	p.pushConsecFails = 0
	p.pushLastSuccess = now
	p.mu.Unlock()
}

// noteActivityFailure records that a Live Activity push did not land, surfaced in
// GET /api/push/tokens and `gtmux doctor`.
func (p *PushManager) noteActivityFailure() {
	p.mu.Lock()
	p.activityFails++
	p.activityConsecFails++
	p.lastFailAt = time.Now().Unix()
	p.mu.Unlock()
}

// notePushFailure records a non-dead alert/silent push failure (429/5xx/network).
func (p *PushManager) notePushFailure() {
	p.mu.Lock()
	p.pushFails++
	p.pushConsecFails++
	p.lastPushFailAt = time.Now().Unix()
	p.mu.Unlock()
}

// FailureStats reports accumulated non-dead Live Activity and alert push failures.
func (p *PushManager) FailureStats() (activityFails int, activityLastFail int64, pushFails int, pushLastFail int64) {
	if p == nil {
		return 0, 0, 0, 0
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.activityFails, p.lastFailAt, p.pushFails, p.lastPushFailAt
}

// DeliveryStats reports active consecutive failure streaks and last confirmed
// delivery timestamps for Live Activity updates and alert/silent pushes.
func (p *PushManager) DeliveryStats() (activityConsecFails int, activityLastSuccess int64, pushConsecFails int, pushLastSuccess int64) {
	if p == nil {
		return 0, 0, 0, 0
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.activityConsecFails, p.activityLastSuccess, p.pushConsecFails, p.pushLastSuccess
}

// liveActivityStale is how far ahead each Live Activity push sets its stale-date. It
// must exceed the heartbeat interval (liveActivityBeat, 5 min; else a healthy but idle
// server would let the card go stale between beats); the margin absorbs push latency and
// jitter. Each update is prepared with stale-date = the moment it is prepared + 40 min;
// if the updates before a server stopped were delivered with negligible delay, the 5 min
// cadence puts the card's dimming about 35–40 min after the stop. Nothing here
// guarantees delivery or when the lock screen redraws: a phone that missed earlier pushes
// dims sooner, and a delayed one later.
const liveActivityStale = 40 * time.Minute

// OnAlert is wired as the hub's alert hook. It dispatches asynchronously so a
// slow relay never stalls the SSE diff loop.
func (p *PushManager) OnAlert(a Alert) {
	if p.relay == nil {
		return
	}
	go p.dispatch(a)
}

// dispatch forwards one intent per registered token that wants this kind
// (best-effort: a dead token must not stop the others). Synchronous — OnAlert
// runs it in a goroutine.
func (p *PushManager) dispatch(a Alert) {
	if !p.alertStillCurrent(a) {
		return
	}
	agentKey := canonicalAgentKey(a.Agent)
	// Recheck immediately before delivery: a queued alert must respect revocation.
	if a.Client == "chatgpt_desktop" || a.Client == "unconfirmed" {
		if !sessionpolicy.ValidHome(a.HomeID) {
			return
		}
		v := sessionpolicy.GetFor(agentKey, a.SessionID)
		if !v.HQ || !v.Notify {
			return
		}
	}
	title, body, opts := p.copy(a)
	serverID := p.effectiveServerID()
	promptID := a.PromptID
	if promptID == "" && a.Kind == "waiting" && a.Pane != "" {
		cleanBody := ""
		if opts > 0 {
			cleanBody = strings.TrimPrefix(body, "Still waiting · ")
			cleanBody = strings.TrimPrefix(cleanBody, "仍在等待 · ")
		}
		promptID = prompt.PromptDigest(a.Pane, a.Since, cleanBody)
	}
	now := p.nowTime().Unix()
	exp := now + 120
	interruption := "passive"
	if a.Kind == "waiting" || a.Kind == "error" {
		exp = now + 300
		interruption = "active"
	}
	collapseID := p.alertCollapseID(a)
	threadID := serverID
	for _, d := range p.Tokens() {
		if !d.wants(a.Kind) || !p.sendableToken(d) || d.SnoozeUntil > now {
			continue
		}
		if !p.alertStillCurrent(a) {
			return
		}
		p.sendNotification(PushIntent{
			Token: d.Token, Platform: d.Platform, Env: d.Env,
			Title: title, Body: body, Subtitle: p.serverName, Pane: a.Pane, Kind: a.Kind,
			Options:           optionCount(opts),
			CollapseID:        collapseID,
			ThreadID:          threadID,
			InterruptionLevel: interruption,
			Expiration:        exp,
			AgentKey:          agentKey,
			ServerID:          serverID,
			SessionID:         a.SessionID,
			HomeID:            a.HomeID,
			PromptID:          promptID,
			ErrorText:         a.ErrorText,
		})
	}
}

// alertStillCurrent prevents a queued done alert from crossing a new turn. The
// hub's transition was valid when observed; this second read protects the user
// from the normal race where the same pane is prompted again before APNs delivery.
func (p *PushManager) alertStillCurrent(a Alert) bool {
	if a.Kind != "done" {
		return true
	}
	p.mu.Lock()
	source := p.statusSource
	p.mu.Unlock()
	if source == nil {
		return true
	}
	for _, s := range source() {
		matches := a.Pane != "" && s.PaneID == a.Pane
		if a.Pane == "" {
			matches = s.SessionID != "" && s.SessionID == a.SessionID && s.HomeID == a.HomeID
		}
		if matches {
			return s.Status == "idle" && s.EndReason == "" && s.Confirmed &&
				s.CompletionID == a.CompletionID && s.Instance == a.Instance &&
				(s.Agent == "" || s.Agent == a.Agent) && s.SessionID == a.SessionID && s.HomeID == a.HomeID &&
				!s.StatusOnly && s.Role != "supervisor" && (!s.explicitNotifyConsent() || s.Notify)
		}
	}
	return false // the pane/session disappeared; do not deliver a stale completion
}

// OnTally is the hub's tally hook: it pushes the Live Activity update AND, only
// when the waiting count itself changed, a silent badge sync so unrelated working
// or idle churn does not burn silent push budget or disturb Android notifications.
func (p *PushManager) OnTally(t Tally) {
	p.RememberTally(t)
	p.PushLiveActivity(t)
	p.mu.Lock()
	changed := p.lastBadgeWaiting != t.Waiting
	if changed {
		p.lastBadgeWaiting = t.Waiting
	}
	p.mu.Unlock()
	if changed {
		go p.pushBadge(t.Waiting)
	}
}

// OnWaitingResolved fans a silent push instructing paired devices to remove the
// stale waiting banner for a pane (or native session) once it is answered or gone.
func (p *PushManager) OnWaitingResolved(pane, sessionID, homeID string) {
	if p == nil || p.relay == nil || (pane == "" && sessionID == "") {
		return
	}
	go p.pushDismissPane(pane, sessionID, homeID)
}

func (p *PushManager) pushDismissPane(pane, sessionID, homeID string) {
	if p == nil || p.relay == nil || (pane == "" && sessionID == "") {
		return
	}
	collapseID := p.alertCollapseID(Alert{Pane: pane, SessionID: sessionID, HomeID: homeID, Kind: "waiting"})
	serverID := p.effectiveServerID()
	dismissTarget := pane
	if dismissTarget == "" {
		dismissTarget = sessionID
	}
	for _, d := range p.Tokens() {
		if !p.sendableToken(d) {
			continue
		}
		p.sendNotification(PushIntent{
			Token:       d.Token,
			Platform:    d.Platform,
			Env:         d.Env,
			Subtitle:    p.serverName,
			ServerID:    serverID,
			SessionID:   sessionID,
			HomeID:      homeID,
			Silent:      true,
			DismissPane: dismissTarget,
			CollapseID:  collapseID,
		})
	}
}

// pushBadge fans a silent, absolute-badge push out to every registered device so a
// second (even offline-until-now) phone clears its red dot to the true count.
func (p *PushManager) pushBadge(waiting int) {
	if p == nil || p.relay == nil {
		return
	}
	n := waiting
	serverID := p.effectiveServerID()
	for _, d := range p.Tokens() {
		if !p.sendableToken(d) {
			continue
		}
		p.sendNotification(PushIntent{
			Token: d.Token, Platform: d.Platform, Env: d.Env, Subtitle: p.serverName, ServerID: serverID, Silent: true, Badge: &n,
		})
	}
}

// sendNotification retires tokens only when the upstream push provider
// definitively reports the device registration gone (FCM UNREGISTERED, or APNs
// 410 Unregistered / 400 BadDeviceToken). Transient or config errors keep it and
// increment the failure counter surfaced by /api/push/tokens and `gtmux doctor`.
func (p *PushManager) sendNotification(intent PushIntent) {
	err := p.relay.Send(intent)
	if err == nil {
		p.notePushSuccess()
		return
	}
	var failure *FCMError
	if intent.Platform == "android" && errors.As(err, &failure) && failure.Code == "UNREGISTERED" {
		p.Unregister(intent.Token)
		return
	}
	var apnsFailure *APNsError
	if (intent.Platform == "" || intent.Platform == "ios") && errors.As(err, &apnsFailure) && apnsFailure.DeadDeviceToken() {
		p.Unregister(intent.Token)
		return
	}
	p.notePushFailure()
}

// Test sends a REALISTIC sample notification to every registered device so the
// settings screen shows the ACTUAL banner — same kind ("waiting" → the "needs you"
// style + kind badge via the Notification Service Extension), server-name subtitle,
// and localized title/body as a genuine alert — not a bare "test" banner. Ignores
// kind prefs. Returns the number of devices it tried.
func (p *PushManager) Test() int {
	a := Alert{Kind: "waiting", Agent: "Claude Code", Task: "npm test · Bash", Pane: "gtmux-test"}
	title, body, opts := p.copy(a)
	serverID := p.effectiveServerID()
	agentKey := canonicalAgentKey(a.Agent)
	// Checked right before each send, as dispatch and pushBadge do: a device revoked
	// while an earlier one is being sent to is skipped (%12's re-verification found this
	// loop filtering everyone first). The count is the sends actually attempted.
	tried := 0
	for _, d := range p.Tokens() {
		if !p.sendableToken(d) {
			continue
		}
		tried++
		p.sendNotification(PushIntent{
			Token: d.Token, Platform: d.Platform, Env: d.Env,
			Title: title, Body: body, Subtitle: p.serverName,
			Pane: a.Pane, Kind: a.Kind, Options: optionCount(opts), CollapseID: p.alertCollapseID(a),
			ThreadID: serverID, InterruptionLevel: "active", AgentKey: agentKey, ServerID: serverID,
		})
	}
	return tried
}

// copy builds the notification title/body, via the injected formatter (i18n) or
// a plain English fallback.
func (p *PushManager) copy(a Alert) (string, string, int) {
	if p.format != nil {
		return p.format(a)
	}
	name := a.Agent
	if name == "" {
		name = "agent"
	}
	if a.Kind == "waiting" {
		if a.Repeat {
			return name + " still needs you", a.Task, -1
		}
		return name + " needs you", a.Task, -1
	}
	if a.Kind == "error" {
		body := a.ErrorText
		if body == "" {
			body = a.Task
		}
		return name + " hit an error", body, 0
	}
	return name + " finished", a.Task, -1
}

const (
	maxJSONControlBodyBytes = 64 << 10
	maxPushTokenBytes       = 512
	maxPushSnoozeSec        = 24 * 60 * 60
)

// handleRegister implements POST /api/push/register. 503 when push is unconfigured
// (no PushManager), so the app can detect remote push isn't available.
func (s *Server) handleRegister(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, errBody("method not allowed"))
		return
	}
	// The owner's alerts are the owner's: a share link may not register for them. The
	// app never asked, but the server accepted a guest's token and then sent it every
	// alert, panes outside the link's view included (2026-10-06 audit).
	if !s.fullOnly(w, r) {
		return
	}
	if s.deps.Push == nil {
		writeJSON(w, http.StatusServiceUnavailable, errBody("push not configured"))
		return
	}
	var d DeviceToken
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxJSONControlBodyBytes)).Decode(&d); err != nil || d.Token == "" || len(d.Token) > maxPushTokenBytes {
		writeJSON(w, http.StatusBadRequest, errBody("invalid token"))
		return
	}
	// Bind the token to the caller's OWN enrolled device (from the bearer token, not
	// the body — a caller can't claim another device's id), or mark it as the serve's
	// own token's. Neither field is taken from the body: a caller can't claim either.
	// SnoozeUntil is also cleared from the body; only /api/push/snooze mutates it.
	d.DeviceID, d.Origin, d.SnoozeUntil = "", "", 0
	if s.deps.Enroll != nil {
		if dev, ok := s.deps.Enroll.DeviceByToken(bearerToken(r)); ok {
			d.DeviceID = dev.ID
		}
	}
	if d.DeviceID == "" && callerScope(r.Context()) == scopeMaster {
		d.Origin = originMaster
	}
	s.deps.Push.Register(d)
	lg.Act("act.push.register", actorOf(r.Context()), "push", diag.OK, "registered a device for push notifications",
		"env", d.Env)
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// handleUnregister implements POST /api/push/unregister — drop a device's APNs token
// and/or Live Activity token so this Mac stops pushing (alerts, silent badge, and
// lock-screen updates) to a phone that has removed it as a server. Idempotent: 200
// even if a token was never registered (the caller is best-effort on removal). At
// least one of token / activityToken must be present.
func (s *Server) handleUnregister(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, errBody("method not allowed"))
		return
	}
	if !s.fullOnly(w, r) { // a link holds no registration to remove
		return
	}
	if s.deps.Push == nil {
		writeJSON(w, http.StatusServiceUnavailable, errBody("push not configured"))
		return
	}
	var d struct {
		Token         string `json:"token"`
		ActivityToken string `json:"activityToken"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxJSONControlBodyBytes)).Decode(&d); err != nil || (d.Token == "" && d.ActivityToken == "") || len(d.Token) > maxPushTokenBytes || len(d.ActivityToken) > maxPushTokenBytes {
		writeJSON(w, http.StatusBadRequest, errBody("invalid token"))
		return
	}
	if d.Token != "" {
		s.deps.Push.Unregister(d.Token) // stop alerts + silent-badge pushes
	}
	if d.ActivityToken != "" {
		s.deps.Push.UnregisterActivity(d.ActivityToken) // stop Live Activity updates + end the card
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// handlePushSnooze implements POST /api/push/snooze — temporarily suppress visible
// alert pushes for caller-owned registered tokens while keeping silent badge syncs,
// silent dismissals, and Live Activity updates active. Owner-only (403 for guests).
func (s *Server) handlePushSnooze(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, errBody("method not allowed"))
		return
	}
	if !s.fullOnly(w, r) {
		return
	}
	if s.deps.Push == nil {
		writeJSON(w, http.StatusServiceUnavailable, errBody("push not configured"))
		return
	}
	var req struct {
		DurationSec *int    `json:"duration_sec"`
		Token       *string `json:"token"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxJSONControlBodyBytes))
	if err := dec.Decode(&req); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeJSON(w, http.StatusRequestEntityTooLarge, errBody("request body too large"))
			return
		}
		writeJSON(w, http.StatusBadRequest, errBody("invalid snooze request"))
		return
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeJSON(w, http.StatusRequestEntityTooLarge, errBody("request body too large"))
			return
		}
		writeJSON(w, http.StatusBadRequest, errBody("invalid snooze request"))
		return
	}
	if req.DurationSec == nil || *req.DurationSec < 0 || *req.DurationSec > maxPushSnoozeSec {
		writeJSON(w, http.StatusBadRequest, errBody("invalid snooze duration"))
		return
	}
	tok := ""
	if req.Token != nil {
		if *req.Token == "" || len(*req.Token) > maxPushTokenBytes {
			writeJSON(w, http.StatusBadRequest, errBody("invalid token"))
			return
		}
		tok = *req.Token
	}
	devID, origin := "", ""
	if s.deps.Enroll != nil {
		if dev, ok := s.deps.Enroll.DeviceByToken(bearerToken(r)); ok {
			devID = dev.ID
		}
	}
	if devID == "" && callerScope(r.Context()) == scopeMaster {
		origin = originMaster
	}
	until, matched := s.deps.Push.Snooze(devID, origin, tok, *req.DurationSec, time.Time{})
	lg.Act("act.push.snooze", actorOf(r.Context()), "push", diag.OK, "updated push notification snooze",
		"duration_sec", *req.DurationSec, "matched", matched, "snooze_until", until)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":           true,
		"snooze_until": until,
		"duration_sec": *req.DurationSec,
		"matched":      matched,
	})
}

// handleTokens implements GET /api/push/tokens — MASTER only. Returns the registered
// push tokens REDACTED (a short prefix only, never the full secret) with their device
// binding, so the Mac's own CLI can inspect + clean up the store. A device/guest is 403.
func (s *Server) handleTokens(w http.ResponseWriter, r *http.Request) {
	if callerScope(r.Context()) != scopeMaster {
		writeJSON(w, http.StatusForbidden, errBody("forbidden: host-only"))
		return
	}
	if s.deps.Push == nil {
		writeJSON(w, http.StatusServiceUnavailable, errBody("push not configured"))
		return
	}
	type activityRow struct {
		TokenPrefix  string `json:"tokenPrefix"`
		Env          string `json:"env,omitempty"`
		RegisteredAt int64  `json:"registeredAt,omitempty"`
	}
	type row struct {
		DeviceID    string   `json:"deviceId,omitempty"`
		TokenPrefix string   `json:"tokenPrefix"`
		Platform    string   `json:"platform"`
		Env         string   `json:"env,omitempty"`
		Kinds       []string `json:"kinds,omitempty"`
		Origin      string   `json:"origin,omitempty"`
		Paused      bool     `json:"paused,omitempty"`       // kept, but nothing is sent to it now
		SnoozeUntil int64    `json:"snooze_until,omitempty"` // active snooze expiry (omitted when 0 or expired)
	}
	nowUnix := s.deps.Push.nowTime().Unix()
	out := make([]row, 0)
	for _, d := range s.deps.Push.Tokens() {
		// Paused = nothing is sent to it now: unattributed, or bound to a share link or a
		// device no longer on the roster. The same check every send makes.
		snoozeUntil := int64(0)
		if d.SnoozeUntil > nowUnix {
			snoozeUntil = d.SnoozeUntil
		}
		out = append(out, row{DeviceID: d.DeviceID, TokenPrefix: redactToken(d.Token), Platform: d.Platform, Env: d.Env, Kinds: d.Kinds,
			Origin: d.Origin, Paused: !s.deps.Push.sendableToken(d), SnoozeUntil: snoozeUntil})
	}
	// Live Activity registrations, reported ALONGSIDE the device tokens rather than
	// mixed in: they are a different thing with a different lifetime, and the reason
	// they are here at all is that a lock-screen card which stops updating had no
	// observable surface anywhere — not in the CLI, not in doctor, not in a log.
	acts, lastPush := s.deps.Push.ActivityStatus()
	actFails, actLastFail, pushFails, pushLastFail := s.deps.Push.FailureStats()
	actConsecFails, actLastSuccess, pushConsecFails, pushLastSuccess := s.deps.Push.DeliveryStats()
	startCount := 0
	for _, d := range s.deps.Push.Tokens() {
		if d.ActivityStartToken != "" {
			startCount++
		}
	}
	arows := make([]activityRow, 0, len(acts))
	for tok, a := range acts {
		arows = append(arows, activityRow{TokenPrefix: redactToken(tok), Env: a.Env, RegisteredAt: a.RegisteredAt})
	}
	sort.Slice(arows, func(i, j int) bool { return arows[i].RegisteredAt > arows[j].RegisteredAt })
	writeJSON(w, http.StatusOK, map[string]any{
		"tokens":              out,
		"activities":          arows,
		"activityLastPush":    lastPush,
		"activityFails":       actFails,
		"activityLastFail":    actLastFail,
		"activityConsecFails": actConsecFails,
		"activityLastSuccess": actLastSuccess,
		"pushFails":           pushFails,
		"pushLastFail":        pushLastFail,
		"pushConsecFails":     pushConsecFails,
		"pushLastSuccess":     pushLastSuccess,
		"activityStartTokens": startCount,
	})
}

// ActivityInfo is one Live Activity registration as reported to a caller.
type ActivityInfo struct {
	Env          string
	RegisteredAt int64
}

// ActivityStatus returns the current Live Activity registrations and when a push last
// went out for any of them. The zero state — no registrations — is the failure this
// exists to make visible: the Mac then pushes nowhere, silently, and the card on the
// lock screen keeps its last content with its own timer still ticking, so it reads as
// "stuck" rather than "disconnected".
func (p *PushManager) ActivityStatus() (map[string]ActivityInfo, int64) {
	if p == nil {
		return nil, 0
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make(map[string]ActivityInfo, len(p.activityTokens))
	for tok, env := range p.activityTokens {
		out[tok] = ActivityInfo{Env: env, RegisteredAt: p.activityAt[tok]}
	}
	return out, p.lastPushAt
}

// handleForget implements POST /api/push/forget {deviceId|orphans|all} — MASTER only.
// Drops the selected push tokens (deviceId → that device's; orphans → only UNATTRIBUTED
// tokens, see Forget; all → every token) and persists. A device/guest is 403.
func (s *Server) handleForget(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, errBody("method not allowed"))
		return
	}
	if callerScope(r.Context()) != scopeMaster {
		writeJSON(w, http.StatusForbidden, errBody("forbidden: host-only"))
		return
	}
	if s.deps.Push == nil {
		writeJSON(w, http.StatusServiceUnavailable, errBody("push not configured"))
		return
	}
	var body struct {
		DeviceID string `json:"deviceId"`
		Orphans  bool   `json:"orphans"`
		All      bool   `json:"all"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxJSONControlBodyBytes)).Decode(&body); err != nil || (body.DeviceID == "" && !body.Orphans && !body.All) {
		writeJSON(w, http.StatusBadRequest, errBody("give deviceId, orphans, or all"))
		return
	}
	n := s.deps.Push.Forget(body.DeviceID, body.Orphans, body.All)
	lg.Act("act.push.forget", actorOf(r.Context()), "push", diag.OK, "forgot push tokens",
		"count", n, "device", body.DeviceID, "orphans", body.Orphans, "all", body.All)
	writeJSON(w, http.StatusOK, map[string]int{"forgotten": n})
}

// redactToken keeps only a short prefix of an APNs token — enough for a human to match
// a row, never enough to push.
func redactToken(t string) string {
	if len(t) <= 10 {
		return t
	}
	return t[:10] + "…"
}

// handleActivityRegister implements POST /api/push/activity — store a Live
// Activity push token so the tally can be pushed to the lock screen app-killed.
func (s *Server) handleActivityRegister(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, errBody("method not allowed"))
		return
	}
	if !s.fullOnly(w, r) { // the tally is the owner's fleet, as the alerts are
		return
	}
	if s.deps.Push == nil {
		writeJSON(w, http.StatusServiceUnavailable, errBody("push not configured"))
		return
	}
	var body struct {
		Token string `json:"token"`
		Env   string `json:"env"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxJSONControlBodyBytes)).Decode(&body); err != nil || body.Token == "" || len(body.Token) > maxPushTokenBytes {
		writeJSON(w, http.StatusBadRequest, errBody("invalid token"))
		return
	}
	// Bound to the caller's own device, as alert tokens are, so revoking it drops this too.
	devID := ""
	if s.deps.Enroll != nil {
		if dev, ok := s.deps.Enroll.DeviceByToken(bearerToken(r)); ok {
			devID = dev.ID
		}
	}
	s.deps.Push.RegisterActivityFor(body.Token, body.Env, devID)
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// handleActivityStartRegister implements POST /api/push/activity-start — store (or clear)
// an iOS 17.2+ ActivityKit push-to-start token bound to the calling owner device.
func (s *Server) handleActivityStartRegister(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, errBody("method not allowed"))
		return
	}
	if !s.fullOnly(w, r) {
		return
	}
	if s.deps.Push == nil {
		writeJSON(w, http.StatusServiceUnavailable, errBody("push not configured"))
		return
	}
	var body struct {
		Token string `json:"token"`
		Env   string `json:"env"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxJSONControlBodyBytes)).Decode(&body); err != nil || len(body.Token) > maxPushTokenBytes {
		writeJSON(w, http.StatusBadRequest, errBody("invalid token"))
		return
	}
	devID := ""
	if s.deps.Enroll != nil {
		if dev, ok := s.deps.Enroll.DeviceByToken(bearerToken(r)); ok {
			devID = dev.ID
		}
	}
	s.deps.Push.RegisterActivityStartFor(body.Token, body.Env, devID)
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// HTTPRelay is the production Relay: it POSTs intents to the gtmux push relay
// service. A blank URL makes Send a no-op (push forwarding disabled).
type HTTPRelay struct {
	url    string
	token  string // optional bearer to authenticate this Mac to the relay
	client *http.Client
}

// NewHTTPRelay returns an HTTPRelay. url "" → Send is a no-op.
func NewHTTPRelay(url, token string) *HTTPRelay {
	return &HTTPRelay{url: url, token: token, client: &http.Client{Timeout: 10 * time.Second}}
}

// Send POSTs the intent as JSON to the relay. Non-2xx is an error.
func (r *HTTPRelay) Send(intent PushIntent) error {
	if r.url == "" {
		return nil
	}
	b, err := json.Marshal(intent)
	if err != nil {
		return err
	}
	req, err := http.NewRequest(http.MethodPost, r.url, bytes.NewReader(b))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if r.token != "" {
		req.Header.Set("Authorization", "Bearer "+r.token)
	}
	resp, err := r.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if resp.StatusCode >= 300 {
		// Carry APNs's OWN verdict, not just the relay's 502. The difference matters:
		// 410 means this token is gone (the activity it belonged to ended), and a Mac
		// that cannot tell that from "the relay is down" keeps pushing to a dead card
		// forever. Switching phones between Macs produces exactly that (2026-09-10).
		var v struct {
			Error  string          `json:"error"`
			Status int             `json:"status"`
			Code   string          `json:"code"`
			Detail json.RawMessage `json:"detail"`
		}
		if json.Unmarshal(body, &v) == nil && v.Status > 0 {
			if v.Error == "apns" {
				return &APNsError{Status: v.Status, Reason: parseAPNsReason(v.Detail)}
			}
			if v.Error == "fcm" && intent.Platform == "android" {
				code := "REJECTED"
				if v.Code == "UNREGISTERED" {
					code = v.Code
				}
				return &FCMError{Status: v.Status, Code: code}
			}
		}
		return fmt.Errorf("relay status %d", resp.StatusCode)
	}
	return nil
}

func parseAPNsReason(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var obj struct {
		Reason string `json:"reason"`
	}
	if json.Unmarshal(raw, &obj) == nil && obj.Reason != "" {
		return obj.Reason
	}
	var str string
	if json.Unmarshal(raw, &str) == nil && str != "" {
		if json.Unmarshal([]byte(str), &obj) == nil {
			return obj.Reason
		}
	}
	return ""
}

// FCMError carries a bounded provider verdict without the provider's private message.
type FCMError struct {
	Status int
	Code   string
}

func (e *FCMError) Error() string { return fmt.Sprintf("fcm status %d (%s)", e.Status, e.Code) }

// APNsError is APNs's own rejection, forwarded through the relay.
type APNsError struct {
	Status int
	Reason string
}

func (e *APNsError) Error() string {
	if e.Reason != "" {
		return fmt.Sprintf("apns status %d (%s)", e.Status, e.Reason)
	}
	return fmt.Sprintf("apns status %d", e.Status)
}

// Gone reports whether APNs said an activity/device token will never work again.
func (e *APNsError) Gone() bool {
	return e.Status == http.StatusGone || (e.Status == http.StatusBadRequest && (e.Reason == "" || e.Reason == "BadDeviceToken"))
}

// DeadDeviceToken reports whether APNs explicitly identified a persisted device
// token as unregistered (410) or invalid/bad (400 BadDeviceToken). Other 400
// errors (such as TopicDisallowed or PayloadTooLarge) do not retire the token.
func (e *APNsError) DeadDeviceToken() bool {
	return e.Status == http.StatusGone || (e.Status == http.StatusBadRequest && e.Reason == "BadDeviceToken")
}

// optionCount turns the formatter's count into the wire field: nil when the count is
// unknown (-1), so an older relay's default quick-reply survives, and a real number
// otherwise — including 0, which says "no parseable menu, offer no buttons".
func optionCount(n int) *int {
	if n < 0 {
		return nil
	}
	return &n
}

// canonicalAgentKey normalizes an agent's display name or alias to its short brand key
// for mobile/notification icon lookup.
func canonicalAgentKey(agent string) string {
	low := strings.ToLower(strings.TrimSpace(agent))
	switch {
	case low == "":
		return ""
	case strings.Contains(low, "claude"):
		return "claude"
	case strings.Contains(low, "codex") || strings.Contains(low, "chatgpt"):
		return "codex"
	case strings.Contains(low, "antigravity") || low == "agy":
		return "agy"
	case strings.Contains(low, "deepseek") || low == "dsh":
		return "dsh"
	case strings.Contains(low, "kimi"):
		return "kimi"
	case strings.Contains(low, "gemini"):
		return "gemini"
	case strings.Contains(low, "opencode"):
		return "opencode"
	case strings.Contains(low, "cursor"):
		return "cursor"
	case strings.Contains(low, "grok"):
		return "grok"
	case strings.Contains(low, "glm"):
		return "glm"
	default:
		return low
	}
}

// alertCollapseID scopes collapse IDs by server identity so multi-host `%N` panes
// never overwrite each other on iOS APNs. When server identity is empty (standalone
// tests), falls back to the bare pane/session identifier.
func (p *PushManager) alertCollapseID(a Alert) string {
	base := alertCollapseID(a)
	if base == "" {
		return ""
	}
	sid := p.effectiveServerID()
	if sid == "" {
		return base
	}
	scoped := sid + ":" + base
	if len(scoped) > 64 {
		sum := sha256.Sum256([]byte(scoped))
		return fmt.Sprintf("%x", sum[:16])
	}
	return scoped
}

// Native conversations have no pane; collapse by their stable conversation identity.
func alertCollapseID(a Alert) string {
	if a.Pane != "" {
		return a.Pane
	}
	if a.SessionID != "" {
		if a.HomeID != "" {
			// APNs collapse IDs are bounded; include scope without leaking paths.
			sum := sha256.Sum256([]byte("native\x00" + a.HomeID + "\x00" + a.SessionID))
			return fmt.Sprintf("%x", sum)
		}
		id := "native:" + a.SessionID
		if len(id) > 64 {
			sum := sha256.Sum256([]byte("native\x00\x00" + a.SessionID))
			return fmt.Sprintf("%x", sum)
		}
		return id
	}
	return ""
}
