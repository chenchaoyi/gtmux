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
	"sync"
	"sync/atomic"
	"time"

	"github.com/chenchaoyi/gtmux/internal/diag"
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
		if k == kind || (kind == "error" && k == "waiting") {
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
	// Live Activity push-to-update: when set, Token is the activity push token and
	// ContentState replaces the lock-screen activity's state (even app-killed).
	LiveActivity bool           `json:"liveActivity,omitempty"`
	Event        string         `json:"event,omitempty"` // "update" | "end"
	ContentState map[string]any `json:"contentState,omitempty"`
	// StaleDate (unix seconds) is when iOS should consider a Live Activity update
	// STALE — after which the widget dims to an "offline" state. Refreshed on every
	// push + a periodic heartbeat, so a dead server (no more pushes) lets the card go
	// stale on its own instead of showing a frozen tally forever. Live Activity only.
	StaleDate int64 `json:"staleDate,omitempty"`
	// Silent badge/dismiss sync (6a): a content-available push (no alert) that keeps
	// the app-icon badge correct on every device and collapses a resolved agent's
	// banner. Badge is the absolute waiting count; CollapseID is the agent's pane.
	Silent     bool   `json:"silent,omitempty"`
	Badge      *int   `json:"badge,omitempty"`
	CollapseID string `json:"collapseId,omitempty"`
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
	activityFails int
	lastFailAt    int64
	// statusSource is checked immediately before a done push leaves the Mac. A pane
	// can start a new turn after the hub queued the prior completion alert; sending
	// that queued alert would make the phone report a finished task that is running.
	statusSource func() []AgentStatus
	// The last tally pushed, so a newly registered activity gets the current state
	// instead of waiting for the fleet to change.
	lastTally atomic.Pointer[Tally]
	relay     Relay
	save      func([]DeviceToken) // optional persistence hook
	// format returns the copy AND how many numbered choices the pane offers, so the
	// quick-reply category can have that many buttons. -1 = unknown (no counting).
	format     func(Alert) (title, body string, options int)
	serverName string // this Mac's name → notification subtitle (WHICH server)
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
	m := &PushManager{tokens: map[string]DeviceToken{}, activityTokens: map[string]string{}, relay: relay, save: save, format: format, serverName: serverName}
	for _, d := range initial {
		if d.Token != "" {
			m.tokens[d.Token] = d
		}
	}
	return m
}

// Register adds or refreshes a device token and persists the set.
func (p *PushManager) Register(d DeviceToken) {
	if d.Token == "" {
		return
	}
	if d.Platform == "" {
		d.Platform = "ios"
	}
	p.mu.Lock()
	p.tokens[d.Token] = d
	snap := p.snapshotLocked()
	p.mu.Unlock()
	if p.save != nil {
		p.save(snap)
	}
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
	snap := p.snapshotLocked()
	p.mu.Unlock()
	if had && p.save != nil {
		p.save(snap)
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
	p.mu.Lock()
	for tok, dev := range p.activityDev {
		if dev == deviceID {
			delete(p.activityTokens, tok)
			delete(p.activityAt, tok)
			delete(p.activityDev, tok)
		}
	}
	p.mu.Unlock()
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
	snap := p.snapshotLocked()
	p.mu.Unlock()
	if removed > 0 && p.save != nil {
		p.save(snap)
	}
	return removed
}

// UnregisterActivity drops a Live Activity push token (the device removed this
// server) so this Mac stops pushing lock-screen tally updates to it — and, when the
// token was actually held, best-effort pushes an END so a card this Mac was keeping
// alive disappears even if the app couldn't end it locally (e.g. it was force-killed).
// Activity tokens are in-memory (re-registered each launch), so nothing is persisted.
// Idempotent.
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
		go func() {
			_ = relay.Send(PushIntent{Token: token, Env: env, LiveActivity: true, Event: "end"})
		}()
	}
}

func (p *PushManager) snapshotLocked() []DeviceToken {
	out := make([]DeviceToken, 0, len(p.tokens))
	for _, d := range p.tokens {
		out = append(out, d)
	}
	return out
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
// so revoking that device drops it.
func (p *PushManager) RegisterActivityFor(token, env, deviceID string) {
	if token == "" {
		return
	}
	p.mu.Lock()
	if p.activityTokens == nil {
		p.activityTokens = map[string]string{}
	}
	p.activityTokens[token] = env
	if p.activityDev == nil {
		p.activityDev = map[string]string{}
	}
	if deviceID != "" {
		p.activityDev[token] = deviceID
	} else {
		delete(p.activityDev, token)
	}
	if p.activityAt == nil {
		p.activityAt = map[string]int64{}
	}
	p.activityAt[token] = time.Now().Unix()
	p.mu.Unlock()
	// Send the CURRENT tally right now. A fresh activity — the app relaunched, the
	// phone rebooted, or it switched to this Mac and started a new card — otherwise
	// shows whatever the app rendered locally and then waits for the fleet to CHANGE,
	// which on a quiet fleet is the 30-minute keepalive away (2026-09-10).
	if last := p.lastTally.Load(); last != nil {
		p.PushLiveActivity(*last)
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

// PushLiveActivity forwards the current tally to every registered Live Activity
// push token (best-effort, async). No-op when no relay or no activity is
// registered. Wired as the hub's onTally hook.
func (p *PushManager) PushLiveActivity(t Tally) {
	if p == nil || p.relay == nil {
		return
	}
	type actTok struct{ token, env, dev string }
	p.mu.Lock()
	toks := make([]actTok, 0, len(p.activityTokens))
	for tok, env := range p.activityTokens {
		toks = append(toks, actTok{tok, env, p.activityDev[tok]})
	}
	if len(toks) > 0 {
		p.lastPushAt = time.Now().Unix()
	}
	p.mu.Unlock()
	if len(toks) == 0 {
		return
	}
	items := make([]map[string]any, 0, len(t.Items))
	for _, it := range t.Items {
		items = append(items, map[string]any{"title": it.Title, "status": it.Status, "since": it.Since})
	}
	cs := map[string]any{
		"waiting": t.Waiting, "working": t.Working, "idle": t.Idle,
		"waitingTitle": t.WaitingTitle, "waitingSession": t.WaitingSession,
		"items": items, "more": t.More,
	}
	stale := time.Now().Add(liveActivityStale).Unix()
	go func() {
		for _, tk := range toks {
			if !p.sendableTo(tk.dev) {
				continue
			}
			err := p.relay.Send(PushIntent{Token: tk.token, Env: tk.env, LiveActivity: true, Event: "update", ContentState: cs, StaleDate: stale})
			if err == nil {
				continue
			}
			// The error used to be discarded. That made two failures invisible and
			// unrecoverable: a card nobody could reach, and a token belonging to an
			// activity that had already ended — which is what a phone switching between
			// Macs leaves behind, since the old Mac keeps its registration (2026-09-10).
			var ae *APNsError
			if errors.As(err, &ae) && ae.Gone() {
				p.forgetActivity(tk.token)
				continue
			}
			p.noteActivityFailure()
		}
	}()
}

// forgetActivity drops a token APNs has told us is dead.
func (p *PushManager) forgetActivity(token string) {
	p.mu.Lock()
	delete(p.activityTokens, token)
	delete(p.activityAt, token)
	delete(p.activityDev, token)
	p.mu.Unlock()
}

// noteActivityFailure records that a push did not land, so a channel that has quietly
// stopped working is visible in `gtmux doctor` instead of only in a card that stopped
// moving. Counting, not alerting: one failed push on a phone in a lift is ordinary.
func (p *PushManager) noteActivityFailure() {
	p.mu.Lock()
	p.activityFails++
	p.lastFailAt = time.Now().Unix()
	p.mu.Unlock()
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
	// Recheck immediately before delivery: a queued alert must respect revocation.
	if a.Client == "chatgpt_desktop" || a.Client == "unconfirmed" {
		if !sessionpolicy.ValidHome(a.HomeID) {
			return
		}
		v := sessionpolicy.Get(a.SessionID)
		if !v.HQ || !v.Notify {
			return
		}
	}
	title, body, opts := p.copy(a)
	for _, d := range p.Tokens() {
		if !d.wants(a.Kind) || !p.sendableToken(d) {
			continue
		}
		if !p.alertStillCurrent(a) {
			return
		}
		p.sendNotification(PushIntent{
			Token: d.Token, Platform: d.Platform, Env: d.Env,
			Title: title, Body: body, Subtitle: p.serverName, Pane: a.Pane, Kind: a.Kind,
			Options: optionCount(opts),
			// Collapse an agent's banners into one: a re-nudge (#89) replaces the
			// prior "needs you" instead of stacking a second banner per agent.
			CollapseID: alertCollapseID(a),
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

// OnTally is the hub's tally hook: it pushes the Live Activity update AND a silent
// badge sync, so the app-icon badge tracks the live waiting count on every device.
func (p *PushManager) OnTally(t Tally) {
	p.RememberTally(t)
	p.PushLiveActivity(t)
	go p.pushBadge(t.Waiting)
}

// pushBadge fans a silent, absolute-badge push out to every registered device so a
// second (even offline-until-now) phone clears its red dot to the true count.
func (p *PushManager) pushBadge(waiting int) {
	if p == nil || p.relay == nil {
		return
	}
	n := waiting
	for _, d := range p.Tokens() {
		if !p.sendableToken(d) {
			continue
		}
		p.sendNotification(PushIntent{
			Token: d.Token, Platform: d.Platform, Env: d.Env, Subtitle: p.serverName, Silent: true, Badge: &n,
		})
	}
}

// sendNotification retires tokens only when the upstream push provider
// definitively reports the device registration gone (FCM UNREGISTERED, or APNs
// 410 Unregistered / 400 BadDeviceToken). Transient or config errors keep it.
func (p *PushManager) sendNotification(intent PushIntent) {
	err := p.relay.Send(intent)
	var failure *FCMError
	if intent.Platform == "android" && errors.As(err, &failure) && failure.Code == "UNREGISTERED" {
		p.Unregister(intent.Token)
		return
	}
	var apnsFailure *APNsError
	if (intent.Platform == "" || intent.Platform == "ios") && errors.As(err, &apnsFailure) && apnsFailure.DeadDeviceToken() {
		p.Unregister(intent.Token)
	}
}

// Test sends a REALISTIC sample notification to every registered device so the
// settings screen shows the ACTUAL banner — same kind ("waiting" → the "needs you"
// style + kind badge via the Notification Service Extension), server-name subtitle,
// and localized title/body as a genuine alert — not a bare "test" banner. Ignores
// kind prefs. Returns the number of devices it tried.
func (p *PushManager) Test() int {
	a := Alert{Kind: "waiting", Agent: "Claude Code", Task: "npm test · Bash", Pane: "gtmux-test"}
	title, body, opts := p.copy(a)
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
			Pane: a.Pane, Kind: a.Kind, Options: optionCount(opts), CollapseID: alertCollapseID(a),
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
	d.DeviceID, d.Origin = "", ""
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
		Paused      bool     `json:"paused,omitempty"` // kept, but nothing is sent to it now
	}
	out := make([]row, 0)
	for _, d := range s.deps.Push.Tokens() {
		// Paused = nothing is sent to it now: unattributed, or bound to a share link or a
		// device no longer on the roster. The same check every send makes.
		out = append(out, row{DeviceID: d.DeviceID, TokenPrefix: redactToken(d.Token), Platform: d.Platform, Env: d.Env, Kinds: d.Kinds,
			Origin: d.Origin, Paused: !s.deps.Push.sendableToken(d)})
	}
	// Live Activity registrations, reported ALONGSIDE the device tokens rather than
	// mixed in: they are a different thing with a different lifetime, and the reason
	// they are here at all is that a lock-screen card which stops updating had no
	// observable surface anywhere — not in the CLI, not in doctor, not in a log.
	acts, lastPush := s.deps.Push.ActivityStatus()
	arows := make([]activityRow, 0, len(acts))
	for tok, a := range acts {
		arows = append(arows, activityRow{TokenPrefix: redactToken(tok), Env: a.Env, RegisteredAt: a.RegisteredAt})
	}
	sort.Slice(arows, func(i, j int) bool { return arows[i].RegisteredAt > arows[j].RegisteredAt })
	writeJSON(w, http.StatusOK, map[string]any{
		"tokens":           out,
		"activities":       arows,
		"activityLastPush": lastPush,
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
