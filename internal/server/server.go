// Package server exposes gtmux's radar and authorized control over HTTP for the remote
// mobile app. It is pure transport: every tmux/agent capability is injected via
// Deps, so this package never imports internal/app (no import cycle) and stays
// unit-testable with fakes.
//
// Routes:
//
//	GET  /api/health        — liveness/reachability probe (unauthenticated)
//	GET  /api/agents        — the `gtmux agents --json` array (byte-identical)
//	GET  /api/panes         — the `gtmux panes --json` array (EVERY pane, tiered)
//	GET  /api/pane?id=%N    — a pane's current screen text (read-only)
//	POST /api/focus?id=%N   — select that pane locally (no input injection)
//	POST /api/send          — type text / a control key into a pane (WRITE)
//
// Security model: every /api/* route (except health) requires a Bearer token,
// compared in constant time. /api/send WRITES to a terminal (tmux send-keys), so
// the token now also gates terminal input — a leaked token allows running
// commands on the Mac. Keep the token secret and the tunnel deliberate.
//
// Caller SCOPE (web-shared-input): auth() resolves each token to a scope — master,
// device (a paired phone), or guest (a share link) — and carries it in the request
// context. master/device have full input; a GUEST's /api/send is gated by the share
// policy (host consent + a per-pane allowlist, POST /api/share/config, master-only),
// so a shared link can type only into the panes the host chose. GET /api/share returns
// the caller's own input capability so a UI mirrors (never widens) the server gate.
package server

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"github.com/chenchaoyi/gtmux/internal/artifact"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/chenchaoyi/gtmux/internal/diag"
	"github.com/chenchaoyi/gtmux/internal/panecommands"
	"github.com/chenchaoyi/gtmux/internal/panefocus"
	"github.com/chenchaoyi/gtmux/internal/prompt"
	"github.com/chenchaoyi/gtmux/internal/restorejob"
	"github.com/chenchaoyi/gtmux/internal/sessionpolicy"
	"github.com/chenchaoyi/gtmux/internal/terminal"
	"github.com/chenchaoyi/gtmux/internal/terminalkeys"
)

// Deps are the read and control capabilities the HTTP layer needs. The caller
// (internal/app) supplies them from gtmux's existing internals, so this package
// stays decoupled from app and easy to test with fakes.
type Deps struct {
	RestorePreview     func() (restorejob.Snapshot, error)
	RestoreStart       func(id, revision string) (*restorejob.Job, error)
	RestoreStatus      func(id string) (*restorejob.Job, error)
	ParticipantProfile func(pane, sessionID, homeID, at string) (any, error)
	InputTarget        func(id string) (terminalkeys.Target, error)
	InputKey           func(id, binding string, event terminalkeys.Event, action *terminalkeys.ActionRequest) error
	SessionFollow      func(string, *sessionpolicy.Settings, string, string) (sessionpolicy.Settings, error)
	// AgentsJSON returns the marshaled agents array — byte-identical to
	// `gtmux agents --json` — so app, menu-bar app, and mobile app share one
	// contract. It should return an empty JSON array (not an error) when no
	// tmux server is running.
	AgentsJSON func() ([]byte, error)

	// PanesJSON returns the marshaled ALL-panes array — byte-identical to
	// `gtmux panes --json` (tiered-pane-control): every tmux pane tiered agent/plain,
	// for the pane browser. Empty array (not an error) when no tmux server runs.
	// Optional: nil → GET /api/panes is 503.
	PanesJSON func() ([]byte, error)

	// PaneText returns a pane's current screen text (read-only capture-pane).
	// ok is false when the pane no longer exists.
	PaneText func(id string) (text string, ok bool)
	// PaneScreen returns only the current visible screen, never scrollback.
	PaneScreen func(id string) (text string, ok bool)
	// PaneColumns is the source tmux grid width. Optional: nil or an invalid
	// result omits cols, so older/non-tmux callers keep the existing response.
	PaneColumns func(id string) int

	// HasPendingAsk reports whether the AGENT ITSELF asked something and is waiting on
	// the answer — a permission request, a plan, or a question, per the hook's waiting
	// KIND. handleOptions consults it so the approval card's 1/2/3 choices are only ever
	// parsed for a pane that genuinely posed a choice; a numbered list in ordinary output
	// must never surface as an approval menu.
	//
	// It is deliberately NOT "does the waiting marker exist". That was the previous
	// contract, and it was not the same question: gtmux's own slow tick writes that same
	// marker for a dispatch it infers from the SCREEN is stuck, and one such false
	// inference opened this endpoint on a pane whose agent had asked nothing (2026-08-10).
	// See hook.IsAskKind — the predicate this must be wired to.
	//
	// Optional: nil → no gate (the parse runs unconditionally, legacy behavior).
	HasPendingAsk func(id string) bool

	// PaneCursor returns the pane's text cursor: column x (0-based) and Up = rows
	// above the last captured line, plus whether it's visible. Optional: nil → the
	// pane response omits the cursor (the renderer then shows none / its own).
	PaneCursor func(id string) (x, up int, visible, ok bool)
	// PaneGeometry optionally combines PaneColumns and PaneCursor in a single query.
	PaneGeometry func(id string) (cols, x, up int, visible, cursorOK bool)

	// AttachCursor returns the pane's cursor CELL (x,y) plus whether the pane is on
	// the ALTERNATE screen — the attach bridge streams this as OpCursor frames so the
	// attach client gets the authoritative cursor without emulating a terminal
	// (attach-predictive-echo). `alt` is the precise "full-screen TUI" signal that a
	// mere cursor-visible flag can't give (vim shows a cursor). Optional: nil → the
	// bridge sends no cursor frames and clients simply never predict.
	AttachCursor func(id string) (x, y int, alt, ok bool)

	// CreateSession creates a detached default-shell session for an owner. A repeat
	// request ID must return the same live session, not create another one.
	CreateSession func(name, requestID string) (SessionCreated, error)

	// Focus selects a pane locally — the "back at your desk, you're already on
	// it" action. It injects no input. err is non-nil if the pane is gone.
	Focus func(id string) error

	// AttachCommand returns the argv of a tmux CLIENT to spawn in a server-side PTY
	// for `GET /api/attach` (e.g. `tmux attach-session -t <session-of-pane>`), so the
	// handler can bridge that PTY to the WebSocket. ok=false when the pane is gone.
	// Optional: nil → /api/attach returns 503. Injected so the server stays decoupled
	// from tmux (the pane→session resolution lives in the wiring).
	AttachCommand func(paneID string) (argv []string, ok bool)

	// Send types into a pane (WRITE). Exactly one of text/key is used: a non-empty
	// key sends that NAMED key (validated against an allowlist by the impl); else
	// text is typed literally, plus Enter when enter is true. err if the pane is
	// gone or the key isn't allowed. Optional: nil → POST /api/send returns 503.
	Send func(id, text, key string, enter bool, sendID string) error
	// SendWithReceipt is preferred when present. Acceptance is distinct from a
	// queued submission and neither means the model has read/completed the input.
	SendWithReceipt func(id, text, key string, enter bool, sendID string) (InputReceipt, error)
	// SendWithMode is preferred over SendWithReceipt when present so explicit
	// terminal/command mode submissions route slash commands cleanly.
	SendWithMode func(id, text, key string, enter bool, sendID, mode string) (InputReceipt, error)
	// SendWithModeContext is preferred over SendWithMode when present so in-flight
	// duplicate send_id waiters honor the HTTP caller's request context cancellation.
	SendWithModeContext func(ctx context.Context, id, text, key string, enter bool, sendID, mode string) (InputReceipt, error)
	// SendStatus returns the read-only delivery state of a prior send attempt by
	// (pane, sendID): ("confirmed", receipt), ("in_flight", zero), or ("unknown", zero).
	// Optional: nil -> GET /api/send/status returns 503.
	SendStatus func(id, sendID string) (status string, receipt InputReceipt)
	// PaneCommands discovers built-in controls, custom commands, and SKILL.md
	// skills scoped to a pane's agent and working directory. Optional: nil → 503.
	PaneCommands func(id string) (panecommands.Catalog, error)
	// RunCommand executes a structured control command, TUI slash command, or
	// multi-skill invocation for a pane. Optional: nil → 503.
	RunCommand func(req panecommands.CommandRequest) (InputReceipt, error)
	// RunCommandContext is preferred over RunCommand when present so in-flight
	// duplicate send_id waiters honor the HTTP caller's request context cancellation.
	RunCommandContext func(ctx context.Context, req panecommands.CommandRequest) (InputReceipt, error)

	// CheckPromptID optionally verifies that a waiting pane is still presenting the
	// exact prompt digest carried in a notification quick-reply (`prompt_id`). When
	// set and false, POST /api/send refuses with 409 Conflict before typing.
	CheckPromptID func(pane, promptID string) bool

	// Upload saves an uploaded file on the Mac and returns its local path (so the
	// phone can hand a photo/file to an agent by path). Optional: nil → POST
	// /api/upload returns 503.
	Upload func(name string, data []byte) (path string, err error)

	// Icon returns a PNG of the named agent's identity icon (from the user's
	// installed app, like the menu-bar app — nothing bundled), or nil. Optional.
	Icon func(agent string) []byte

	// Diff returns a unified `git diff` (working tree vs HEAD, plus untracked) of
	// the pane's current working directory — "what did the agent change". Empty
	// string when the cwd isn't a git repo. Optional: nil → GET /api/diff is 503.
	Diff func(id string) (diff string, err error)

	// Host describes the machine serve runs on (names, OS, hardware, tool versions and
	// how long serve has run) for the phone's server details. Owner-only. Optional:
	// nil → GET /api/host is 503.
	Host func() any

	// Theme returns the active host terminal's resolved appearance (colors + font)
	// so the pane mirror can match the user's real terminal. Optional: nil → GET
	// /api/theme is 503.
	Theme func() terminal.Theme

	// Transcript returns the marshaled chat-history turns for a pane (the agent's
	// conversation parsed into prompt → collapsed steps → final response), as a
	// JSON array, plus what a client needs to describe what it is NOT showing.
	// Empty array (not error) when the pane has no resumable session or the agent's
	// log isn't found. Optional: nil → GET /api/transcript is 503.
	// earlier is how many previous sessions to stitch in front of the current one
	// (hq-console-history): 0 is the current session alone.
	ToolInput             func(sessionID, homeID, ref string) ([]byte, error)
	Transcript            func(id string, earlier int) (turns []byte, meta TranscriptMeta, err error)
	TranscriptConditional func(id string, earlier, limit int, ifNoneMatch string, includeContext bool) (turns []byte, meta TranscriptMeta, err error)
	// TranscriptWindow is opt-in recent20 or metadata-only history preparation.
	// Authorization above it and the cursor policy below it remain unchanged.
	TranscriptWindow func(id string, earlier int, historyOnly bool) (turns []byte, meta TranscriptMeta, err error)
	// Owner opt-in only; this is history, never current input authority.
	TranscriptObserved func(id string, earlier, limit int) (turns []byte, meta TranscriptMeta, err error)
	// SessionTranscript reads verified desktop sessions, never arbitrary file paths.
	SessionTranscript            func(id, homeID string) (turns []byte, meta TranscriptMeta, err error)
	SessionTranscriptConditional func(id, homeID, ifNoneMatch string, includeContext bool) (turns []byte, meta TranscriptMeta, err error)
	// Documents are snapshots of explicit publications or verified conversation links.
	ArtifactResolve func(reference, sessionID, homeID string) (artifact.File, error)
	ArtifactRelated func(reference, parentID, sessionID, homeID string) (artifact.File, error)
	ArtifactContent func(id, sessionID, homeID string) (artifact.File, io.ReadSeekCloser, error)

	// HQBoard returns the supervisor's situation board — the synthesis it maintains by
	// hand so its picture of the fleet survives a context reset — plus when it was last
	// written (unix secs). ok=false means no board exists, which is an ordinary state
	// (a supervisor that has never written one), NOT an error. Optional: nil → GET
	// /api/hq/board reports no board rather than 503, since "no board" is the same
	// answer either way and a client shouldn't need to tell the two apart.
	// HQWorkspace returns the read-only CLI list/detail projection (empty matter = overview).
	HQWorkspace func(matter string, before uint64) ([]byte, error)

	HQBoard func() (text string, modUnix int64, ok bool)
	// HQBoardJSON returns the enriched BoardPayload JSON (exists, updated_at, text, structured).
	HQBoardJSON func() ([]byte, error)

	// HQProposals returns the marshaled proposals tray (open or all) + advice stats.
	HQProposals   func(all bool) ([]byte, error)
	HQProposalAct func(req HQProposalActRequest) ([]byte, error)
	// HQCalibration returns the marshaled HQ calibration snapshot (tally, per-category
	// stats with user overrides applied, and recent feedback items).
	HQCalibration         func() ([]byte, error)
	HQCalibrationOverride func(req HQCalibrationOverrideRequest) ([]byte, error)
	HQCalibrationOmission func(req HQCalibrationOmissionRequest) ([]byte, error)
	// HQNotifyContext returns (quietActive, presenceState) for gating POST /api/hq/notify.
	HQNotifyContext func(now int64) (quietActive bool, presence string)
	// HQNotifyVoI evaluates deterministic Value-of-Information (h_i = L(let go) - L(act))
	// for non-critical HQ highlights, returning skip=true when preventable harm is zero
	// (e.g. commander actively focused on target pane) without consuming hourly quota.
	HQNotifyVoI func(req HQNotifyRequest, presence string, now int64) (skip bool, reason string)
	// OnHQNotifyAudit records every sent or suppressed HQ highlight push to the event journal.
	OnHQNotifyAudit func(req HQNotifyRequest, res HQNotifyResult)

	// HQEvents returns the marshaled event ledger at a severity FLOOR ("" = all),
	// newest first, capped at limit records — the fleet's recent history, which the
	// radar's present-instant view cannot show. Optional: nil → GET /api/hq/events
	// serves an empty array (a client renders "no activity", not an error).
	HQEvents func(severity string, limit int, actsOnly bool) ([]byte, error)

	// HQKnowledge returns the marshaled knowledge INDEX — every live entry's identity,
	// topic, title, promotion state and provenance, without bodies — plus the topic
	// vocabulary and the two maintenance queues (pending promotions, pending capture
	// candidates). Optional: nil → GET /api/hq/knowledge serves an empty base, since a
	// Mac with no HQ home is an ordinary machine rather than a failure.
	HQKnowledge func() ([]byte, error)

	// HQKnowledgeBodyMatch returns live entry IDs whose plaintext body matches all
	// whitespace-separated query terms in q. Optional: nil falls back to metadata-only q.
	HQKnowledgeBodyMatch func(q string) (map[string]bool, error)

	// HQMemory writes the supervisor's whole memory — board, knowledge base and the
	// operator's LOCAL.md — as one archive.
	//
	// A stream rather than a []byte: it is megabytes, and every byte held in memory
	// here is held in a daemon that runs all day to serve rows of JSON.
	HQMemory func(w io.Writer) (int64, error)

	// HQKnowledgeEntry returns one live entry WITH its body. ok=false is "no such live
	// entry" (a retired one is gone from the live set by design). Optional: nil → 404.
	HQKnowledgeEntry func(id string) (b []byte, ok bool, err error)

	// HQKnowledgeEntryWithReveal is preferred over HQKnowledgeEntry when set so GUI readers
	// can request masked-by-default sensitive reads (?reveal=0) without touching the vault key.
	HQKnowledgeEntryWithReveal func(id string, reveal bool) (b []byte, ok bool, err error)

	// HQKnowledgeHealth returns owner-only read-only governance health (carrier sync states,
	// 24 KiB rule budgets, lint counts with escalation suggestions, and vault custody status).
	HQKnowledgeHealth func() ([]byte, error)

	// HQKnowledgeAct performs one of the four legacy remote knowledge mutations.
	// When HQKnowledgeActExt is wired, handleHQKnowledgeAct routes all governance
	// ops (land|retire|carry|withdraw|promote|dismiss|sync|confirm) through it.
	HQKnowledgeAct     func(op, id, ref, why, revision string) error
	HQKnowledgeActExt  func(req KnowledgeActRequest) (KnowledgeActResult, error)
	HQKnowledgeCapture func(topic, lesson string) ([]byte, error)
	HQKnowledgeRevise  func(req KnowledgeReviseRequest) (KnowledgeReviseResult, error)
	HQKnowledgeHistory func(id string, reveal bool) ([]byte, error)

	// Insights returns the deterministic multi-agent session insights report.
	Insights func(days int, agent, project string, refresh bool) (any, error)
	// InsightsSessions returns drillable session summaries for the insights view.
	InsightsSessions func(days int, agent, project string, frictionOnly bool, limit int) (any, error)
	// InsightsLatestReview returns the most recently generated opt-in coaching review (or nil).
	InsightsLatestReview func() (any, error)
	// InsightsGenerateReview runs an opt-in redacted periodic deep review and persists it.
	InsightsGenerateReview func(days int, agent, project string) (any, error)
	// InsightsCaptureKB captures an insights coaching recommendation into HQ Knowledge.
	InsightsCaptureKB func(topic, lesson, reviewID, recommendationID string) (any, error)

	// AgentStatuses returns a lean snapshot of current agents for the SSE loop
	// to diff (status transitions → `alert` events + push). Optional: if nil,
	// GET /api/events still serves heartbeats but emits no agents/alert events.
	AgentStatuses func() []AgentStatus

	// OnAlert, if set, is called for every waiting/done transition the events
	// loop detects — the hook a push manager uses to forward alerts to the relay
	// without re-deriving them. Optional. Ignored when Push is set (the manager's
	// OnAlert is used instead).
	OnAlert func(Alert)

	// Push, if set, enables POST /api/push/register and receives every alert for
	// forwarding to the relay. Optional: when nil, push registration returns 503.
	Push *PushManager

	// OnClients, if set, is called with the live roster of connected SSE clients
	// (each phone/browser actively viewing) whenever it changes, plus a heartbeat on
	// each tick while non-empty — so the menu-bar app can show WHO is connected and
	// detect a dead serve via staleness. Optional.
	OnClients func([]ClientInfo)

	// Enroll, if set, lets a phone pair via a short-lived code (POST /api/enroll)
	// for its own per-device token, which auth then accepts alongside the master
	// token. Optional: when nil, /api/enroll is 503 and only the master token works.
	Enroll *EnrollManager
	// Share, if set, holds the shared-input policy (consent + per-pane allowlist) that
	// gates a GUEST token's /api/send. Optional: nil → guests can never type.
	Share *ShareManager

	// Routes / MoveRoute are the Direct routes this Mac may use and the move between
	// them — the same operation `gtmux tunnel --server <id>` performs, reached from the
	// owner's phone (openspec/changes/phone-moves-the-route). A paired device is the
	// owner at a distance; a guest is refused, and never shown the option.
	// Optional: nil → both endpoints answer 503.
	Routes func() ([]RouteInfo, error)
	// Tasks is the dispatch ledger joined with each task's live pane status
	// (chat-background-tasks). Owner-only at the handler.
	Tasks     func() ([]TaskInfo, error)
	MoveRoute func(id string) error

	// DigestJSON returns the marshaled agent-digest array — byte-identical to
	// `gtmux digest --json` (the supervisor's fleet view: goal/last/ask per row).
	// ServerModeJSON / ServerModeOff back GET+POST /api/awake. Optional: nil →
	// the endpoint is 503 rather than pretending the machine has no such state.
	// There is deliberately no "turn on" hook: enabling needs a local administrator
	// authorization, and an unattended machine has nobody to answer it.
	ServerModeJSON func() ([]byte, error)
	ServerModeOff  func() error
	// ServerModeSignature returns a short signature of the server-mode state as the slow
	// tick last read it ("" when nothing has been read). A change is pushed to OWNER
	// clients as an `awake` event, so a remote surface re-reads instead of waiting for
	// its own poll. Optional: nil → no such event. It must not read the system itself:
	// the slow tick already did, and this runs right after it.
	ServerModeSignature func() string

	// Additive to AgentsJSON. Optional: nil → GET /api/digest is 503.
	DigestJSON func() ([]byte, error)

	// UsageJSON returns the marshaled usage report — byte-identical to
	// `gtmux usage --json` (usage-watch). Optional: nil → GET /api/usage is 503.
	UsageJSON func() ([]byte, error)

	// ResourceJSON returns the marshaled machine resource snapshot — byte-identical
	// to `gtmux resource --json`. Optional: nil → GET /api/resource is 503.
	ResourceJSON func() ([]byte, error)

	// OnSlowTick, if set, is called on a slow cadence (~20s) from the hub's single
	// goroutine — the SINGLE-WRITER place to sample resources + evaluate limits and
	// emit resource·warn / limits·warn nudges without the read-check-write race a
	// getter-invoked-by-many-callers has. Optional.
	OnSlowTick func()

	// OnFastTick, if set, is called on a fast cadence (~3s) from the same single
	// goroutine. It exists for work that must feel immediate and costs ~nothing when
	// there is none: the HQ nudge drain (a knock queued behind a half-typed draft
	// must land in seconds, and the slow tick's cadence is paced by df/ps sampling
	// that has nothing to do with it). Keep whatever runs here cheaply gated.
	// Optional.
	OnFastTick func()
}

// Config configures the listener and auth token.
type Config struct {
	Addr       string // host:port to bind, e.g. "0.0.0.0:8765"
	Token      string // required Bearer token for every /api/* route (except health)
	ServerName string // optional human display name returned on POST /api/enroll
	ServerID   string // optional stable non-secret server identifier returned on POST /api/enroll
}

// Server wraps Config + Deps into an http.Handler and a listener.
type Server struct {
	cfg  Config
	deps Deps
	hub  *hub
	// redeem bounds how fast a code can be guessed at the unauthenticated enroll door.
	// A share link's code is short enough to read out loud only because of this.
	redeem           *redeemLimiter
	accessReads      accessReads
	keyInputs        keyInputs
	preview          *previewStore
	previewTransport *http.Transport
	remoteRoutes     remoteRouteCache
	hqNotifyMu       sync.Mutex
	listenPort       atomic.Int32
}

// New returns a Server. cfg.Token must be non-empty (callers generate one).
func New(cfg Config, deps Deps) *Server {
	onAlert := deps.OnAlert
	if deps.Push != nil { // the push manager forwards alerts to the relay
		onAlert = deps.Push.OnAlert
	}
	s := &Server{
		cfg:              cfg,
		keyInputs:        keyInputs{boot: newKeyBoot(), secret: newKeyBoot(), receipts: make(map[string]keyReceipt)},
		deps:             deps,
		redeem:           newRedeemLimiter(),
		preview:          newPreviewStore(),
		previewTransport: newLoopbackPreviewTransport(),
		hub:              newHub(deps.AgentStatuses, eventsInterval, onAlert),
	}
	if deps.Push != nil && deps.Enroll != nil {
		// A push goes to the owner's devices only: an enrolled device that is not a
		// share link, and is still on the roster.
		deps.Push.SetEligible(deps.Enroll.IsOwnerDevice)
	}
	if deps.Push != nil { // on every tally change: Live Activity update + silent badge sync
		if cfg.ServerID != "" {
			deps.Push.SetServerID(cfg.ServerID)
		}
		deps.Push.SetStatusSource(deps.AgentStatuses)
		s.hub.onTally = deps.Push.OnTally
		// Heartbeat re-pushes ONLY the Live Activity at low priority (apns-priority: 5)
		// to refresh its stale-date without burning high-priority budget or waking the
		// badge channel.
		s.hub.onTallyBeat = deps.Push.PushLiveActivityBeat
		s.hub.onWaitingResolved = deps.Push.OnWaitingResolved
		s.hub.onClientBack = deps.Push.RepushLast
	}
	s.hub.onClients = deps.OnClients   // remote-viewer indicator (count of live SSE clients)
	s.hub.onSlowTick = deps.OnSlowTick // single-writer resource/limits evaluator + nudge
	s.hub.serverModeSig = deps.ServerModeSignature
	s.hub.onFastTick = deps.OnFastTick // single-writer HQ nudge drain (must feel immediate)
	return s
}

// MintEnroll returns a fresh short-lived single-use pairing code (for a browser
// pairing link), or "" if enrollment isn't configured.
// Boot is the enroll manager's lifetime id (see EnrollManager.Boot), or "" without one.
func (s *Server) Boot() string {
	if s.deps.Enroll == nil {
		return ""
	}
	return s.deps.Enroll.Boot()
}

func (s *Server) MintEnroll() string {
	if s.deps.Enroll == nil {
		return ""
	}
	return s.deps.Enroll.Mint()
}

// Handler builds the routed, token-guarded http.Handler (exposed for tests).
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/health", s.handleHealth) // unauthenticated probe
	mux.HandleFunc("/api/enroll", s.handleEnroll) // unauthenticated: the short-lived code IS the credential
	mux.Handle("/api/enroll/mint", s.auth(http.HandlerFunc(s.handleEnrollMint)))
	mux.Handle("/api/access-history", s.auth(http.HandlerFunc(s.handleAccessHistory)))
	mux.Handle("/api/devices", s.auth(http.HandlerFunc(s.handleDevices)))
	mux.Handle("/api/devices/rename", s.auth(http.HandlerFunc(s.handleRenameDevice)))
	mux.Handle("/api/devices/revoke", s.auth(http.HandlerFunc(s.handleRevoke)))
	mux.Handle("/api/addresses", s.auth(http.HandlerFunc(s.handleAddresses))) // any: where else this Mac answers
	mux.Handle("/api/session-follow", s.auth(http.HandlerFunc(s.handleSessionFollow)))
	mux.Handle("/api/routes", s.auth(http.HandlerFunc(s.handleRoutes)))            // OWNER: the Direct routes, and moving between them
	mux.Handle("/api/remotes", s.auth(http.HandlerFunc(s.handleRemotes)))          // OWNER: paired remote servers in remotes.json
	mux.Handle("/api/remote/", s.auth(http.HandlerFunc(s.handleRemoteProxy)))      // OWNER: transparent proxy to a paired remote server
	mux.Handle("/api/tasks", s.auth(http.HandlerFunc(s.handleTasks)))              // OWNER: what was dispatched, and whether it is still running
	mux.Handle("/api/share", s.auth(http.HandlerFunc(s.handleShare)))              // any: the caller's capability
	mux.Handle("/api/share/config", s.auth(http.HandlerFunc(s.handleShareConfig))) // full: consent + allowlist
	mux.Handle("/api/share/new", s.auth(http.HandlerFunc(s.handleShareNew)))       // full: mint a guest link
	mux.Handle("/api/share/set", s.auth(http.HandlerFunc(s.handleShareSet)))       // full: edit ONE link's scope
	mux.Handle("/api/share/link", s.auth(http.HandlerFunc(s.handleShareLink)))     // full: re-copy a link's URL
	mux.Handle("/api/share/code", s.auth(http.HandlerFunc(s.handleShareCode)))     // full: a link's short code
	mux.Handle("/api/agents", s.auth(http.HandlerFunc(s.handleAgents)))
	mux.Handle("/api/review-flag", s.auth(http.HandlerFunc(s.handleReviewFlag)))
	mux.Handle("/api/panes", s.auth(http.HandlerFunc(s.handlePanes)))
	mux.Handle("/api/digest", s.auth(http.HandlerFunc(s.handleDigest)))
	mux.Handle("/api/awake", s.auth(http.HandlerFunc(s.handleServerMode)))
	mux.Handle("/api/usage", s.auth(http.HandlerFunc(s.handleUsage)))
	mux.Handle("/api/insights", s.auth(http.HandlerFunc(s.handleInsights)))
	mux.Handle("/api/insights/sessions", s.auth(http.HandlerFunc(s.handleInsightsSessions)))
	mux.Handle("/api/insights/review", s.auth(http.HandlerFunc(s.handleInsightsReview)))
	mux.Handle("/api/insights/kb", s.auth(http.HandlerFunc(s.handleInsightsKB)))
	mux.Handle("/api/resource", s.auth(http.HandlerFunc(s.handleResource)))
	mux.Handle("/api/hq/workspace", s.auth(http.HandlerFunc(s.handleHQWorkspace)))
	mux.Handle("/api/hq/proposals", s.auth(http.HandlerFunc(s.handleHQProposals)))                      // owner: non-blocking HQ proposals tray
	mux.Handle("/api/hq/proposals/act", s.auth(http.HandlerFunc(s.handleHQProposalAct)))                // owner: 1-tap proposal disposition
	mux.Handle("/api/hq/calibration", s.auth(http.HandlerFunc(s.handleHQCalibration)))                  // owner: HQ judgment scorecard & user overrides
	mux.Handle("/api/hq/calibration/override", s.auth(http.HandlerFunc(s.handleHQCalibrationOverride))) // owner: set/clear category proactivity override
	mux.Handle("/api/hq/calibration/omission", s.auth(http.HandlerFunc(s.handleHQCalibrationOmission))) // owner: report missed HQ alert (omission)
	mux.Handle("/api/hq/notify", s.auth(http.HandlerFunc(s.handleHQNotify)))                            // master-only: gated HQ dynamic summary push
	mux.Handle("/api/hq/board", s.auth(http.HandlerFunc(s.handleHQBoard)))                              // owner: the supervisor's situation board
	mux.Handle("/api/hq/events", s.auth(http.HandlerFunc(s.handleHQEvents)))                            // owner: severity-floored event ledger
	mux.Handle("/api/hq/knowledge", s.auth(http.HandlerFunc(s.handleHQKnowledge)))                      // owner: the knowledge index
	mux.Handle("/api/hq/knowledge/entry", s.auth(http.HandlerFunc(s.handleHQKnowledgeEntry)))           // owner: one entry, with its body
	mux.Handle("/api/hq/knowledge/health", s.auth(http.HandlerFunc(s.handleHQKnowledgeHealth)))         // owner: carrier sync, budgets, lint, vault
	mux.Handle("/api/hq/knowledge/capture", s.auth(http.HandlerFunc(s.handleHQKnowledgeCapture)))       // owner: queue captured note
	mux.Handle("/api/hq/knowledge/revise", s.auth(http.HandlerFunc(s.handleHQKnowledgeRevise)))         // owner: CAS in-place edit
	mux.Handle("/api/hq/knowledge/history", s.auth(http.HandlerFunc(s.handleHQKnowledgeHistory)))       // owner: read-only revision history
	mux.Handle("/api/hq/knowledge/act", s.auth(http.HandlerFunc(s.handleHQKnowledgeAct)))               // owner: governance actions
	mux.Handle("/api/hq/memory", s.auth(http.HandlerFunc(s.handleHQMemory)))                            // owner: the whole memory, as one archive
	mux.Handle("/api/pane", s.auth(http.HandlerFunc(s.handlePane)))
	mux.Handle("/api/pane/commands", s.auth(http.HandlerFunc(s.handlePaneCommands)))
	mux.Handle("/api/attach", s.auth(http.HandlerFunc(s.handleAttach))) // WS: raw PTY attach, scope-gated
	mux.Handle("/api/options", s.auth(http.HandlerFunc(s.handleOptions)))
	mux.Handle("/api/interaction", s.auth(http.HandlerFunc(s.handleInteraction)))
	mux.Handle("/api/restore", s.auth(http.HandlerFunc(s.handleRestore)))
	mux.Handle("/api/restore/job", s.auth(http.HandlerFunc(s.handleRestoreJob)))
	mux.Handle("/api/sessions", s.auth(http.HandlerFunc(s.handleCreateSession)))
	mux.Handle("/api/focus", s.auth(http.HandlerFunc(s.handleFocus)))
	mux.Handle("/api/send", s.auth(http.HandlerFunc(s.handleSend)))
	mux.Handle("/api/send/status", s.auth(http.HandlerFunc(s.handleSendStatus)))
	mux.Handle("/api/command", s.auth(http.HandlerFunc(s.handleCommand)))
	mux.Handle("/api/input-capabilities", s.auth(http.HandlerFunc(s.handleInputCapabilities)))
	mux.Handle("/api/upload", s.auth(http.HandlerFunc(s.handleUpload)))
	mux.Handle("/api/icon", s.auth(http.HandlerFunc(s.handleIcon)))
	mux.Handle("/api/diff", s.auth(http.HandlerFunc(s.handleDiff)))
	mux.Handle("/api/tool-input", s.auth(http.HandlerFunc(s.handleToolInput)))
	mux.Handle("/api/transcript", s.auth(http.HandlerFunc(s.handleTranscript)))
	mux.Handle("/api/artifacts/resolve", s.auth(http.HandlerFunc(s.handleArtifactResolve)))
	mux.Handle("/api/artifacts/content", s.auth(http.HandlerFunc(s.handleArtifactContent)))
	mux.Handle("/api/preview/sessions", s.auth(http.HandlerFunc(s.handlePreviewSessions)))
	mux.Handle("/api/session/transcript", s.auth(http.HandlerFunc(s.handleSessionTranscript)))
	mux.Handle("/api/participant-profile", s.auth(http.HandlerFunc(s.handleParticipantProfile)))
	mux.Handle("/api/host", s.auth(http.HandlerFunc(s.handleHost)))
	mux.Handle("/api/theme", s.auth(http.HandlerFunc(s.handleTheme)))
	mux.Handle("/api/events", s.auth(http.HandlerFunc(s.handleEvents)))
	mux.Handle("/api/push/register", s.auth(http.HandlerFunc(s.handleRegister)))
	mux.Handle("/api/push/unregister", s.auth(http.HandlerFunc(s.handleUnregister)))
	mux.Handle("/api/push/snooze", s.auth(http.HandlerFunc(s.handlePushSnooze)))
	mux.Handle("/api/push/activity", s.auth(http.HandlerFunc(s.handleActivityRegister)))
	mux.Handle("/api/push/activity-start", s.auth(http.HandlerFunc(s.handleActivityStartRegister)))
	mux.Handle("/api/push/test", s.auth(http.HandlerFunc(s.handleTest)))
	mux.Handle("/api/push/tokens", s.auth(http.HandlerFunc(s.handleTokens)))
	mux.Handle("/api/push/forget", s.auth(http.HandlerFunc(s.handleForget)))
	// Browser web UI (unauthenticated static assets; API actions enforce scope). Registered
	// at "/" so the specific /api/* patterns take precedence; this only ever serves
	// non-API paths (index.html, app.js, style.css, vendor/*).
	mux.Handle("/", webHandler())
	return s.recoverPanics(s.previewMiddleware(mux))
}

func (s *Server) Serve(listener net.Listener) error {
	if tcp, ok := listener.Addr().(*net.TCPAddr); ok && tcp.Port > 0 {
		s.listenPort.Store(int32(tcp.Port))
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go s.hub.run(ctx)
	return s.httpServer().Serve(listener)
}

// How long a connection may take to finish sending its request headers, and how long an
// idle keep-alive connection is held open between requests.
//
// This used http.ListenAndServe, which sets neither, so a client could take forever to
// send its headers and hold a connection (and a file descriptor) the whole time. On the
// local network nothing sits in front of the serve to cut that off (found in the
// 2026-09-22 self-check).
//
// Neither bounds a RESPONSE, which is why they and only they are set: the event stream
// and the attach terminal hold one response open for as long as the reader is there, and
// a ReadTimeout or WriteTimeout would cut them off mid-stream.
var (
	readHeaderTimeout = 10 * time.Second
	idleTimeout       = 2 * time.Minute
)

// httpServer is the HTTP server this serve runs, built in one place so a test can run
// exactly what production runs.
func (s *Server) httpServer() *http.Server {
	return &http.Server{
		Addr:              s.cfg.Addr,
		Handler:           s.Handler(),
		ReadHeaderTimeout: readHeaderTimeout,
		IdleTimeout:       idleTimeout,
	}
}

// auth wraps next with constant-time Bearer-token verification.
// Caller scopes carried in the request context by auth(): the host's own master
// token, a paired device (the owner's phone — full input), or a guest share link
// (input-restricted by the share gate).
const (
	scopeMaster = "master"
	scopeDevice = "device"
	scopeGuest  = "guest"
)

type ctxKey int

const (
	scopeCtxKey  ctxKey = 0
	deviceCtxKey ctxKey = 1
)

// callerScope returns the authenticated caller's scope ("" if unset).
func callerScope(ctx context.Context) string {
	s, _ := ctx.Value(scopeCtxKey).(string)
	return s
}

// callerDevice returns the authenticated GUEST caller's roster entry — the link
// whose per-link scope gates its reads/inputs (pair-share-model). ok=false for
// master/device callers (unrestricted) and when unset.
func callerDevice(ctx context.Context) (EnrolledDevice, bool) {
	d, ok := ctx.Value(deviceCtxKey).(EnrolledDevice)
	return d, ok
}

func (s *Server) auth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		const prefix = "Bearer "
		h := r.Header.Get("Authorization")
		tok := ""
		if strings.HasPrefix(h, prefix) {
			tok = strings.TrimPrefix(h, prefix)
		}
		scope := scopeMaster
		ctx := r.Context()
		if subtle.ConstantTimeCompare([]byte(tok), []byte(s.cfg.Token)) != 1 {
			sc, ok := "", false
			if s.deps.Enroll != nil {
				sc, ok = s.deps.Enroll.TokenScope(tok)
			}
			if !ok {
				authRejects.note(r)
				writeJSON(w, http.StatusUnauthorized, errBody("unauthorized"))
				return
			}
			scope = sc // scopeDevice | scopeGuest
			// Refresh the device's platform ("iOS 17.5" / "Safari · macOS") from this
			// request so the paired-device roster shows what it IS — the phone sends
			// X-Gtmux-Client, a browser is sniffed from the User-Agent.
			s.deps.Enroll.SetClient(tok, s.clientPlatform(r), clientIP(r))
			// A guest's request carries ITS link (per-link scope) so every gate
			// downstream checks the caller's own allowlists, not a global set.
			if d, ok := s.deps.Enroll.DeviceByToken(tok); ok {
				ctx = context.WithValue(ctx, accessDeviceCtxKey, d)
				if scope == scopeGuest {
					ctx = context.WithValue(ctx, deviceCtxKey, d)
				}
				ctx = context.WithValue(ctx, actorCtxKey, deviceActor(d))
			}
		} else {
			ctx = context.WithValue(ctx, actorCtxKey, ownerActor(r))
		}
		s.serveAudited(next, w, r.WithContext(context.WithValue(ctx, scopeCtxKey, scope)))
	})
}

// mayReachPane is the ONE answer to "may this caller touch that pane?", written once
// because it was previously written per route and therefore not on every route.
//
// A guest link names the panes it may see. The pane-screen route checked that; the diff,
// the transcript, the pending-ask options and the focus jump did not, each taking a pane
// id from the query and acting on it. The gate here is the same one that route had, minus
// the copy: a new per-pane route calls this rather than remembering a paragraph.
//
// Master and device callers pass — the owner's own surfaces are not scoped by a share
// link. A guest also fails while its grants are stale, which is the pane-screen route's
// existing rule and belongs to every pane route for the same reason.
func (s *Server) mayReachPane(w http.ResponseWriter, r *http.Request, id string) bool {
	if callerScope(r.Context()) != scopeGuest {
		return true
	}
	dev, ok := callerDevice(r.Context())
	if s.deps.Share != nil && s.deps.Share.GuestStale(dev) {
		writeJSON(w, http.StatusForbidden, errBody("forbidden: share is stale (tmux restarted) — the owner must re-grant"))
		return false
	}
	if !ok || !dev.MayView(id) {
		writeJSON(w, http.StatusForbidden, errBody("forbidden: pane not shared"))
		return false
	}
	return true
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	body := map[string]string{"status": "ok", "service": "gtmux"}
	// boot changes whenever the serve restarts. A pairing window polls this to learn
	// that the code on its QR died with the old process. It is a random id, not a
	// timestamp, so the unauthenticated probe says nothing about uptime.
	if s.deps.Enroll != nil {
		body["boot"] = s.deps.Enroll.Boot()
	}
	writeJSON(w, http.StatusOK, body)
}

func (s *Server) handleAgents(w http.ResponseWriter, r *http.Request) {
	b, err := s.deps.AgentsJSON()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errBody("agents error"))
		return
	}
	// A guest sees ONLY the panes on ITS OWN link's view allowlist (pair-share-
	// model); a full caller (master / paired device) gets the byte-identical radar.
	if callerScope(r.Context()) == scopeGuest {
		dev, ok := callerDevice(r.Context())
		if !ok {
			dev = EnrolledDevice{} // no resolvable link → sees nothing
		}
		b = filterAgentsForGuest(b, dev, s.deps.Share != nil && s.deps.Share.GuestStale(dev))
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(b)
}

// handlePanes serves the ALL-panes array (GET /api/panes, tiered-pane-control) — the
// pane browser's data. A guest is filtered to its view allowlist by the SAME
// pane_id filter as /api/agents (PaneRow also carries pane_id), so a shared link can
// never see a pane the owner didn't share.
func (s *Server) handlePanes(w http.ResponseWriter, r *http.Request) {
	if s.deps.PanesJSON == nil {
		writeJSON(w, http.StatusServiceUnavailable, errBody("panes unavailable"))
		return
	}
	b, err := s.deps.PanesJSON()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errBody("panes error"))
		return
	}
	if callerScope(r.Context()) == scopeGuest {
		dev, ok := callerDevice(r.Context())
		if !ok {
			dev = EnrolledDevice{}
		}
		b = filterAgentsForGuest(b, dev, s.deps.Share != nil && s.deps.Share.GuestStale(dev))
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(b)
}

// filterAgentsForGuest drops every agent row whose pane is not on THE CALLER
// LINK's view allowlist (pair-share-model), preserving each surviving row
// byte-for-byte. An empty scope yields an empty radar — a guest can never see
// more than nothing.
func filterAgentsForGuest(raw []byte, dev EnrolledDevice, stale bool) []byte {
	// Grants made against a PREVIOUS tmux server address pane ids that have since been
	// reassigned — showing anything risks revealing a pane the owner never shared.
	if stale {
		return []byte("[]")
	}
	var rows []json.RawMessage
	if err := json.Unmarshal(raw, &rows); err != nil {
		return []byte("[]")
	}
	kept := make([]json.RawMessage, 0, len(rows))
	for _, row := range rows {
		var id struct {
			PaneID string `json:"pane_id"`
		}
		if json.Unmarshal(row, &id) == nil && id.PaneID != "" && dev.MayView(id.PaneID) {
			// Historical candidate IDs are owner-only, even for a shared pane.
			var fields map[string]json.RawMessage
			if json.Unmarshal(row, &fields) != nil {
				continue
			}
			delete(fields, "observed_conversation")
			delete(fields, "cwd")
			delete(fields, "icon")
			delete(fields, "launch_host")
			delete(fields, "needs_review")
			delete(fields, "review_source")
			delete(fields, "review_at")
			row, _ = json.Marshal(fields)
			kept = append(kept, row)
		}
	}
	out, err := json.Marshal(kept)
	if err != nil {
		return []byte("[]")
	}
	return out
}

// handleUsage serves the usage-watch report (GET /api/usage), byte-identical to
// `gtmux usage --json`.
func (s *Server) handleUsage(w http.ResponseWriter, r *http.Request) {
	// Usage exposes the whole fleet + token budgets — an owner/HQ surface, not part
	// of a scoped guest's shared view.
	if callerScope(r.Context()) == scopeGuest {
		writeJSON(w, http.StatusForbidden, errBody("forbidden: not shared"))
		return
	}
	if s.deps.UsageJSON == nil {
		writeJSON(w, http.StatusServiceUnavailable, errBody("usage unavailable"))
		return
	}
	b, err := s.deps.UsageJSON()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errBody("usage error"))
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(b)
}

// handleResource serves the machine resource snapshot (GET /api/resource),
// byte-identical to `gtmux resource --json`. Owner-only, like /api/usage.
func (s *Server) handleResource(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, errBody("method not allowed"))
		return
	}
	if callerScope(r.Context()) == scopeGuest {
		writeJSON(w, http.StatusForbidden, errBody("forbidden: not shared"))
		return
	}
	if s.deps.ResourceJSON == nil {
		writeJSON(w, http.StatusServiceUnavailable, errBody("resource unavailable"))
		return
	}
	b, err := s.deps.ResourceJSON()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errBody("resource error"))
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(b)
}

// handleDigest serves the agent-digest array (GET /api/digest) — the supervisor's
// fleet view, byte-identical to `gtmux digest --json`.
func (s *Server) handleDigest(w http.ResponseWriter, r *http.Request) {
	// The digest is the supervisor's whole-fleet view — an owner/HQ surface, never
	// exposed to a scoped guest.
	if callerScope(r.Context()) == scopeGuest {
		writeJSON(w, http.StatusForbidden, errBody("forbidden: not shared"))
		return
	}
	if s.deps.DigestJSON == nil {
		writeJSON(w, http.StatusServiceUnavailable, errBody("digest unavailable"))
		return
	}
	b, err := s.deps.DigestJSON()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errBody("digest error"))
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(b)
}

// paneResponse is the JSON shape of GET /api/pane.
type paneResponse struct {
	ID     string      `json:"id"`
	Text   string      `json:"text"`
	Cols   int         `json:"cols,omitempty"`
	Cursor *paneCursor `json:"cursor,omitempty"`
}

// paneCursor is the pane's text cursor, positioned RELATIVE TO THE BOTTOM so it
// survives the phone's terminal having a different row count than the Mac pane:
// Up = rows up from the last captured line, X = column (0-based), Visible = the
// pane's cursor flag (false in alt-screen TUIs that hide it).
type paneCursor struct {
	X       int  `json:"x"`
	Up      int  `json:"up"`
	Visible bool `json:"visible"`
}

func (s *Server) handlePane(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	if id == "" {
		writeJSON(w, http.StatusBadRequest, errBody("missing id"))
		return
	}
	if !s.mayReachPane(w, r, id) {
		return
	}
	text, ok := s.deps.PaneText(id)
	if !ok {
		writeJSON(w, http.StatusNotFound, errBody("pane not found"))
		return
	}
	resp := paneResponse{ID: id, Text: text}
	s.fillPaneGeometry(id, &resp.Cols, &resp.Cursor)
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) fillPaneGeometry(id string, colsOut *int, cursorOut **paneCursor) {
	if s.deps.PaneGeometry != nil {
		cols, x, up, vis, ok := s.deps.PaneGeometry(id)
		if cols > 0 {
			*colsOut = cols
		}
		if ok {
			*cursorOut = &paneCursor{X: x, Up: up, Visible: vis}
		}
		return
	}
	if s.deps.PaneColumns != nil {
		if cols := s.deps.PaneColumns(id); cols > 0 {
			*colsOut = cols
		}
	}
	if s.deps.PaneCursor != nil {
		if x, up, vis, ok := s.deps.PaneCursor(id); ok {
			*cursorOut = &paneCursor{X: x, Up: up, Visible: vis}
		}
	}
}

// handleOptions returns a waiting pane's interactive 1/2/3 choice block as JSON
// ({"options":[{n,label}…]}) using the SAME parser as the menu-bar / `gtmux
// options` (HANDOFF: one shared parser). The mobile approval card renders these.
func (s *Server) handleOptions(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	if id == "" {
		writeJSON(w, http.StatusBadRequest, errBody("missing id"))
		return
	}
	if !s.mayReachPane(w, r, id) {
		return
	}
	// Options belong to a pane whose AGENT ASKED something — never derive an approval
	// menu from arbitrary screen text (a "1. … 2. …" list in an agent's own message
	// would otherwise read as one). No pending ask → empty, without even parsing.
	if s.deps.HasPendingAsk != nil && !s.deps.HasPendingAsk(id) {
		writeJSON(w, http.StatusOK, map[string]any{"options": []prompt.Option{}})
		return
	}
	text, ok := s.deps.PaneText(id)
	if !ok {
		writeJSON(w, http.StatusNotFound, errBody("pane not found"))
		return
	}
	opts := prompt.ParseOptions(text)
	// Only offer a tap-to-reply card for a CLEAN menu a number-send can actually drive.
	// A rich picker (Claude Code's AskUserQuestion, options beside preview panels) parses
	// to contaminated, undriveable labels — serve NO options so the phone shows no broken
	// card; the user replies in the terminal (arrows/enter/free text) instead.
	if !prompt.OptionsReplyable(opts) {
		opts = nil
	}
	if opts == nil {
		opts = []prompt.Option{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"options": opts})
}

func (s *Server) handleFocus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, errBody("method not allowed"))
		return
	}
	id := r.URL.Query().Get("id")
	if id == "" {
		writeJSON(w, http.StatusBadRequest, errBody("missing id"))
		return
	}
	if !s.mayReachPane(w, r, id) {
		return
	}
	if err := s.deps.Focus(id); err != nil {
		if errors.Is(err, panefocus.ErrUnsupported) {
			lg.Act("act.focus", actorOf(r.Context()), id, diag.Refused, "desktop focus is unavailable on this host", "reason", "unsupported")
			writeJSON(w, http.StatusNotImplemented, errBody("desktop focus is unavailable on this host"))
			return
		}
		lg.Act("act.focus", actorOf(r.Context()), id, diag.Failed, "bringing a pane to the front did not work", "error", err)
		// A pane that is not there is the caller's to know; a pane that is there but
		// whose terminal could not be brought forward is a host failure. Both used to
		// be 404, and the second one used to be 200 (%12, 2026-10-06).
		if errors.Is(err, panefocus.ErrNoPane) {
			writeJSON(w, http.StatusNotFound, errBody("focus failed"))
		} else {
			writeJSON(w, http.StatusBadGateway, errBody("focus failed: the terminal could not be brought forward"))
		}
		return
	}
	lg.Act("act.focus", actorOf(r.Context()), id, diag.OK, "brought a pane to the front", "via", via(r))
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// sendRequest is the JSON body of POST /api/send. Provide `key` for a named
// control key (Enter, C-c, …) OR `text` for literal input (+ `enter`).
type sendRequest struct {
	KeyEvent     *terminalkeys.Event         `json:"key_event,omitempty"`
	InputContext *terminalkeys.Context       `json:"input_context,omitempty"`
	Action       *terminalkeys.ActionRequest `json:"action,omitempty"`
	ID           string                      `json:"id"`
	Text         string                      `json:"text"`
	Key          string                      `json:"key"`
	Enter        bool                        `json:"enter"`
	// SendID is a client-generated idempotency token (reused across a retry) so an
	// ambiguous network failure can be retried without double-sending (send-idempotent-
	// receipt). Optional — an old client that omits it falls back to the payload interlock.
	SendID string `json:"send_id,omitempty"`
	// PromptID optionally binds a notification quick-reply to the exact waiting
	// prompt digest it came from. When set, the server refuses with 409 Conflict if
	// the pane has moved on before typing.
	PromptID string `json:"prompt_id,omitempty"`
	// Mode optionally tags the composer surface ("chat", "terminal", "command")
	// so terminal-view slash commands execute via keystrokes rather than chat prompts.
	Mode string `json:"mode,omitempty"`
}

// Keep legacy decoding tolerant; the new key protocol accepts exactly one form
// and rejects unrecognized nested fields instead of silently dropping modifiers.
func (req *sendRequest) UnmarshalJSON(data []byte) error {
	type plain sendRequest
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	_, event := fields["key_event"]
	_, action := fields["action"]
	_, context := fields["input_context"]
	var p plain
	if event || action || context {
		if event == action || !context {
			return errors.New("invalid key input form")
		}
		for _, name := range []string{"text", "key", "enter"} {
			if _, exists := fields[name]; exists {
				return errors.New("mixed input forms")
			}
		}
		decoder := json.NewDecoder(strings.NewReader(string(data)))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&p); err != nil {
			return err
		}
		if p.KeyEvent == nil && p.Action == nil {
			return errors.New("empty key input")
		}
	} else if err := json.Unmarshal(data, &p); err != nil {
		return err
	}
	*req = sendRequest(p)
	return nil
}

func (s *Server) handleSend(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, errBody("method not allowed"))
		return
	}
	if s.deps.Send == nil && s.deps.SendWithReceipt == nil && s.deps.SendWithMode == nil && s.deps.SendWithModeContext == nil && s.deps.InputKey == nil {
		writeJSON(w, http.StatusServiceUnavailable, errBody("input not available"))
		return
	}
	var req sendRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, errBody("bad json"))
		return
	}
	if req.ID == "" {
		writeJSON(w, http.StatusBadRequest, errBody("missing id"))
		return
	}
	setAccessPane(r, req.ID)
	// Guest gate: a share-link caller may type ONLY when the host consented AND the
	// pane is on THAT LINK's input allowlist (pair-share-model). The owner
	// (master/device) is unrestricted. This is the authoritative server-side check —
	// the web UI only mirrors it.
	if !s.mayInputPane(r, req.ID) {
		lg.Act("act.send", actorOf(r.Context()), req.ID, diag.Refused,
			"typing into a pane was refused: input is not shared for it", "reason", "not-shared")
		writeJSON(w, http.StatusForbidden, errBody("input not shared for this pane"))
		return
	}
	if req.KeyEvent != nil || req.Action != nil {
		if !s.sendKeyEvent(w, r, req) {
			return
		}
		s.writeSendResponse(w, req.ID)
		return
	}
	if s.deps.Send == nil && s.deps.SendWithReceipt == nil && s.deps.SendWithMode == nil && s.deps.SendWithModeContext == nil {
		writeJSON(w, http.StatusServiceUnavailable, errBody("input not available"))
		return
	}
	if req.Key == "" && req.Text == "" && !req.Enter {
		writeJSON(w, http.StatusBadRequest, errBody("nothing to send"))
		return
	}
	if req.PromptID != "" && s.deps.CheckPromptID != nil && !s.deps.CheckPromptID(req.ID, req.PromptID) {
		lg.Act("act.send", actorOf(r.Context()), req.ID, diag.Refused,
			"quick-reply refused: the waiting prompt has already changed", "reason", "prompt-changed")
		writeJSON(w, http.StatusConflict, map[string]any{
			"error":      "prompt changed",
			"code":       "prompt-changed",
			"submission": "not-submitted",
		})
		return
	}
	var receipt *InputReceipt
	var sendErr error
	if s.deps.SendWithModeContext != nil {
		got, err := s.deps.SendWithModeContext(r.Context(), req.ID, req.Text, req.Key, req.Enter, req.SendID, req.Mode)
		sendErr = err
		if got.State == "queued" || got.State == "accepted" || got.State == "submitted" {
			got.SendID = req.SendID
			receipt = &got
		}
	} else if s.deps.SendWithMode != nil {
		got, err := s.deps.SendWithMode(req.ID, req.Text, req.Key, req.Enter, req.SendID, req.Mode)
		sendErr = err
		if got.State == "queued" || got.State == "accepted" || got.State == "submitted" {
			got.SendID = req.SendID
			receipt = &got
		}
	} else if s.deps.SendWithReceipt != nil {
		got, err := s.deps.SendWithReceipt(req.ID, req.Text, req.Key, req.Enter, req.SendID)
		sendErr = err
		if got.State == "queued" || got.State == "accepted" || got.State == "submitted" {
			got.SendID = req.SendID
			receipt = &got
		}
	} else {
		sendErr = s.deps.Send(req.ID, req.Text, req.Key, req.Enter, req.SendID)
	}
	if err := sendErr; err != nil {
		body := sendFailureBody(err, req.SendID)
		outcome := diag.Failed
		if body["submission"] == "not-submitted" {
			outcome = diag.Refused
		}
		kv := []any{"error", err, "failure_code", body["code"], "submission", body["submission"], "bytes", len(req.Text), "key", req.Key}
		if reason := sendFailureReason(err); reason != "" {
			kv = append(kv, "reason", reason)
		}
		lg.Act("act.send", actorOf(r.Context()), req.ID, outcome, "input for a pane was not confirmed", kv...)
		writeJSON(w, http.StatusBadRequest, body)
		return
	}
	lg.Act("act.send", actorOf(r.Context()), req.ID, diag.OK, "accepted input for a pane",
		"bytes", len(req.Text), "sha", diag.Sum(req.Text), "key", req.Key, "enter", req.Enter, "via", via(r), "delivery", receiptState(receipt))
	// Return the freshly-redrawn screen WITH the send so the client renders the echo
	// in a SINGLE round-trip instead of a separate /api/pane fetch — the big latency
	// win over a remote tunnel (two RTTs → one). Settle briefly first so the agent's
	// TUI has a frame to redraw the typed input into the captured screen.
	s.writeSendResponse(w, req.ID, receipt)
}

// InputReceipt describes only this ingress attempt, never current queue state,
// transcript confirmation or completion. Legacy senders omit it.
func receiptState(receipt *InputReceipt) string {
	if receipt == nil {
		return ""
	}
	return receipt.State
}

type InputReceipt struct {
	State   string `json:"state"`
	SendID  string `json:"send_id,omitempty"`
	Command string `json:"command,omitempty"`
	Output  string `json:"output,omitempty"`
}

type sendStatusResponse struct {
	Status   string        `json:"status"`
	SendID   string        `json:"send_id"`
	Delivery *InputReceipt `json:"delivery,omitempty"`
}

func (s *Server) handleSendStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, errBody("method not allowed"))
		return
	}
	if s.deps.SendStatus == nil {
		writeJSON(w, http.StatusServiceUnavailable, errBody("send status not available"))
		return
	}
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	sendID := strings.TrimSpace(r.URL.Query().Get("send_id"))
	if id == "" || sendID == "" {
		writeJSON(w, http.StatusBadRequest, errBody("missing id or send_id"))
		return
	}
	setAccessPane(r, id)
	if !s.mayInputPane(r, id) {
		writeJSON(w, http.StatusForbidden, errBody("input not shared for this pane"))
		return
	}
	status, receipt := s.deps.SendStatus(id, sendID)
	switch status {
	case "confirmed", "in_flight":
	default:
		status = "unknown"
	}
	resp := sendStatusResponse{Status: status, SendID: sendID}
	if status == "confirmed" && receipt.State != "" {
		receipt.SendID = sendID
		resp.Delivery = &receipt
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) writeSendResponse(w http.ResponseWriter, id string, receipts ...*InputReceipt) {
	resp := sendResponse{Status: "ok"}
	if len(receipts) > 0 {
		resp.Delivery = receipts[0]
	}
	if s.deps.PaneText != nil {
		if sendSettle > 0 {
			time.Sleep(sendSettle)
		}
		if text, ok := s.deps.PaneText(id); ok {
			resp.Text = text
			s.fillPaneGeometry(id, &resp.Cols, &resp.Cursor)
		}
	}
	writeJSON(w, http.StatusOK, resp)
}

// sendSettle is how long handleSend waits after send-keys before snapshotting the
// pane, giving the agent's TUI a frame to redraw the echoed input into the returned
// screen. A var so tests can zero it.
var sendSettle = 90 * time.Millisecond

// sendResponse is POST /api/send's reply: the post-send pane snapshot (text +
// cursor) so the client shows the echo in one round-trip. `status` stays for
// back-compat with older clients that only checked it; `text`/`cursor` are omitted
// when the pane couldn't be read (the client then falls back to its poll).
type sendResponse struct {
	Status   string        `json:"status"`
	Delivery *InputReceipt `json:"delivery,omitempty"`
	Text     string        `json:"text,omitempty"`
	Cols     int           `json:"cols,omitempty"`
	Cursor   *paneCursor   `json:"cursor,omitempty"`
}

// handleUpload accepts a multipart "file" and saves it on the Mac (≤ 30 MB),
// returning {"path": "..."} so the client can reference it to an agent. Guests
// must name their input-allowed pane with ?id=, checked before reading the body.
func (s *Server) handleUpload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, errBody("method not allowed"))
		return
	}
	if s.deps.Upload == nil {
		writeJSON(w, http.StatusServiceUnavailable, errBody("upload not available"))
		return
	}
	id := r.URL.Query().Get("id")
	setAccessPane(r, id)
	if !s.mayInputPane(r, id) {
		lg.Act("act.upload", actorOf(r.Context()), id, diag.Refused,
			"a file upload was refused: input is not shared for this pane", "reason", "not-shared")
		writeJSON(w, http.StatusForbidden, errBody("input not shared for this pane"))
		return
	}
	const maxBytes = 30 << 20
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
	if err := r.ParseMultipartForm(maxBytes); err != nil {
		writeJSON(w, http.StatusBadRequest, errBody("bad upload (too large?)"))
		return
	}
	defer r.MultipartForm.RemoveAll()
	file, header, err := r.FormFile("file")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errBody("missing file"))
		return
	}
	defer file.Close()
	data, err := io.ReadAll(file)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errBody("read failed"))
		return
	}
	path, err := s.deps.Upload(header.Filename, data)
	if err != nil {
		lg.Act("act.upload", actorOf(r.Context()), "uploads", diag.Failed, "a file sent to this Mac was not saved",
			"error", err, "bytes", len(data), "ext", uploadExt(header.Filename))
		writeJSON(w, http.StatusInternalServerError, errBody("save failed: "+err.Error()))
		return
	}
	lg.Act("act.upload", actorOf(r.Context()), "uploads", diag.OK, "saved a file sent to this Mac",
		"bytes", len(data), "ext", uploadExt(header.Filename), "via", via(r))
	writeJSON(w, http.StatusOK, map[string]string{"path": path})
}

// handleHost serves GET /api/host: what this machine is. A guest's share link does not
// cover it (it names the machine and its OS), so a guest gets 403, as for usage. A
// revoked or wrong token is refused 401 by s.auth before this runs.
func (s *Server) handleHost(w http.ResponseWriter, r *http.Request) {
	if callerScope(r.Context()) == scopeGuest {
		writeJSON(w, http.StatusForbidden, errBody("forbidden: not shared"))
		return
	}
	if s.deps.Host == nil {
		writeJSON(w, http.StatusServiceUnavailable, errBody("host details not available"))
		return
	}
	writeJSON(w, http.StatusOK, s.deps.Host())
}

// handleTheme serves the active host terminal's resolved appearance (GET
// /api/theme) so the pane mirror matches the user's real terminal. Read per
// request, so editing the terminal's config is reflected on the next fetch.
func (s *Server) handleTheme(w http.ResponseWriter, r *http.Request) {
	if s.deps.Theme == nil {
		writeJSON(w, http.StatusServiceUnavailable, errBody("theme not available"))
		return
	}
	writeJSON(w, http.StatusOK, s.deps.Theme())
}

// handleIcon serves a PNG of an agent's identity icon (GET /api/icon?agent=NAME).
func (s *Server) handleIcon(w http.ResponseWriter, r *http.Request) {
	if s.deps.Icon == nil {
		writeJSON(w, http.StatusServiceUnavailable, errBody("icons not available"))
		return
	}
	png := s.deps.Icon(r.URL.Query().Get("agent"))
	if png == nil {
		writeJSON(w, http.StatusNotFound, errBody("no icon"))
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	_, _ = w.Write(png)
}

// diffResponse is the JSON shape of GET /api/diff.
type diffResponse struct {
	ID   string `json:"id"`
	Diff string `json:"diff"` // unified diff text; "" when the cwd isn't a git repo
}

// handleDiff serves a unified `git diff` of the pane's cwd (GET /api/diff?id=%N) —
// "what did the agent change". Read-only.
func (s *Server) handleDiff(w http.ResponseWriter, r *http.Request) {
	if s.deps.Diff == nil {
		writeJSON(w, http.StatusServiceUnavailable, errBody("diff not available"))
		return
	}
	id := r.URL.Query().Get("id")
	if id == "" {
		writeJSON(w, http.StatusBadRequest, errBody("missing id"))
		return
	}
	if !s.mayReachPane(w, r, id) {
		return
	}
	diff, err := s.deps.Diff(id)
	if err != nil {
		writeJSON(w, http.StatusNotFound, errBody("diff failed: "+err.Error()))
		return
	}
	if callerScope(r.Context()) == scopeGuest {
		diff = diffWithoutWorktreePath(diff)
	}
	writeJSON(w, http.StatusOK, diffResponse{ID: id, Diff: diff})
}

// The absolute host worktree root is owner context, not part of a shared patch.
// Preserve branch metadata and every byte after the first actual diff header.
func diffWithoutWorktreePath(diff string) string {
	var out strings.Builder
	preamble := true
	for _, line := range strings.SplitAfter(diff, "\n") {
		if strings.HasPrefix(line, "diff --git ") || strings.HasPrefix(line, "# untracked:") {
			preamble = false
		}
		if preamble && strings.HasPrefix(line, "# worktree ") {
			continue
		}
		out.WriteString(line)
	}
	return out.String()
}

// TranscriptMeta is everything GET /api/transcript reports ALONGSIDE the turn array —
// the two reasons the history on screen may not be the whole conversation. Both ride
// response headers rather than an envelope, so the body stays the plain turn array a
// client predating either signal already parses.
var ErrConversationUnassociated = errors.New("conversation association unavailable")
var ErrConversationUnavailable = errors.New("conversation source unavailable")

type TranscriptMeta struct {
	AssociationRecovered bool
	AssociationReadOnly  bool
	ContextPrepared      bool

	History func(context.Context, string) ([]byte, TranscriptMeta, error)

	// EarlierAvailable is set when a session before the oldest one served is known (the
	// HQ session chain), so a client can offer to load it instead of ending at a wall.
	EarlierAvailable bool
	// Dropped is how many OLDER turns were left out to keep the payload within a size
	// the client can hold (transcript-render-bounds) — reported so a client can say the
	// history is truncated instead of showing part of a conversation as the whole one.
	Dropped int

	// Reset is set ("clear"/"new") when this session BEGAN by starting the conversation
	// over, with ResetAt the unix second it happened. The turns served are then complete
	// for this session and still not the whole story: what came before is in a previous
	// session log this endpoint does not read. Saying so is what keeps a cleared history
	// from reading as a broken one.
	Reset   string
	ResetAt int64
	ResetID string // opaque source generation, independent of the optional clock

	// Etag identifies the LOG this body was built from — its identity plus how far it
	// had grown. The chat view polls while it is open (a pane whose status is stuck can
	// never trigger a refresh any other way), and a poll that re-serves half a megabyte
	// of unchanged turns every few seconds is a cost the phone pays on cellular. With
	// this the unchanged case is a 304 with no body.
	Etag string
}

// handleTranscript serves the pane's parsed chat history (GET /api/transcript?id=%N)
// as a JSON array of turns. Read-only.
func (s *Server) handleTranscript(w http.ResponseWriter, r *http.Request) {
	if s.deps.Transcript == nil && s.deps.TranscriptConditional == nil {
		writeJSON(w, http.StatusServiceUnavailable, errBody("transcript not available"))
		return
	}
	id := r.URL.Query().Get("id")
	if id == "" {
		writeJSON(w, http.StatusBadRequest, errBody("missing id"))
		return
	}
	if !s.mayReachPane(w, r, id) {
		return
	}
	earlier, _ := strconv.Atoi(r.URL.Query().Get("earlier"))
	if earlier < 0 {
		earlier = 0
	}
	includeContext := callerScope(r.Context()) != scopeGuest && r.URL.Query().Get("context") == "1"
	ifNoneMatch := ""
	if r.URL.Query().Get("before") == "" {
		ifNoneMatch = r.Header.Get("If-None-Match")
	}
	var b []byte
	var meta TranscriptMeta
	var err error
	switch {
	case s.deps.TranscriptConditional != nil:
		limit := 300
		if r.URL.Query().Get("recent") == "1" {
			limit = 20
		}
		if r.URL.Query().Get("before") != "" {
			limit = 0
		}
		b, meta, err = s.deps.TranscriptConditional(id, earlier, limit, ifNoneMatch, includeContext)
	case s.deps.TranscriptWindow != nil && (r.URL.Query().Get("recent") == "1" || r.URL.Query().Get("before") != ""):
		b, meta, err = s.deps.TranscriptWindow(id, earlier, r.URL.Query().Get("before") != "")
	default:
		b, meta, err = s.deps.Transcript(id, earlier)
	}
	if errors.Is(err, ErrConversationUnassociated) && callerScope(r.Context()) != scopeGuest && r.URL.Query().Get("observation") == "1" && s.deps.TranscriptObserved != nil {
		limit := 300
		if r.URL.Query().Get("recent") == "1" {
			limit = 20
		}
		if r.URL.Query().Get("before") != "" {
			limit = 0
		}
		b, meta, err = s.deps.TranscriptObserved(id, earlier, limit)
	}
	if err != nil {
		if errors.Is(err, ErrConversationUnassociated) {
			writeJSON(w, http.StatusConflict, map[string]string{"error": "conversation association unavailable", "code": "conversation-unassociated"})
			return
		}
		if errors.Is(err, ErrConversationUnavailable) {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "conversation source unavailable", "code": "conversation-unavailable"})
			return
		}
		writeJSON(w, http.StatusNotFound, errBody("transcript failed: "+err.Error()))
		return
	}

	writeTranscript(w, r, b, meta)
}

func writeTranscript(w http.ResponseWriter, r *http.Request, b []byte, meta TranscriptMeta) {
	w.Header().Set("X-Gtmux-Conversation-State", "verified")
	if meta.AssociationReadOnly {
		w.Header().Set("X-Gtmux-Conversation-State", "last-known")
	} else if meta.AssociationRecovered {
		w.Header().Set("X-Gtmux-Conversation-State", "recovered")
	}
	var err error
	if before := r.URL.Query().Get("before"); before != "" {
		if len(before) > 2048 {
			writeJSON(w, 400, errBody("invalid history cursor"))
			return
		}
		if meta.History == nil {
			writeJSON(w, 501, errBody("history paging unavailable"))
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
		defer cancel()
		b, meta, err = meta.History(ctx, before)
		if err != nil {
			code := 409
			if errors.Is(err, context.DeadlineExceeded) {
				code = 408
			}
			writeJSON(w, code, errBody("history page unavailable; refresh and retry"))
			return
		}
		w.Header().Set("X-Gtmux-History-Page", "1")
		w.Header().Set("Cache-Control", "no-store")
	}

	includeContext := callerScope(r.Context()) != scopeGuest && r.URL.Query().Get("context") == "1"
	b, meta, err = traceContextBody(b, meta, includeContext)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errBody("transcript unavailable"))
		return
	}
	// Additive HEADERS, not an envelope: the body stays the plain turn array every
	// existing client (and the web mirror) already parses, so an app build that predates
	// either signal simply ignores it instead of failing to decode.
	if meta.Dropped > 0 {
		w.Header().Set("X-Gtmux-Turns-Dropped", strconv.Itoa(meta.Dropped))
	}
	if meta.EarlierAvailable {
		w.Header().Set("X-Gtmux-Earlier-Available", "1")
	}
	if meta.Reset != "" {
		w.Header().Set("X-Gtmux-Session-Reset", meta.Reset)
		if meta.ResetID != "" {
			w.Header().Set("X-Gtmux-Session-Reset-ID", meta.ResetID)
		}
		// The clock is sent only WITH the kind: a bare timestamp says nothing a client
		// could phrase, and a kind with an unknown clock is still worth saying.
		if meta.ResetAt > 0 {
			w.Header().Set("X-Gtmux-Session-Reset-At", strconv.FormatInt(meta.ResetAt, 10))
		}
	}
	// Conditional GET, so polling an idle pane costs a round trip and nothing else.
	// Placed AFTER the informational headers above so the 304 carries them too — a
	// client that learns "this history is truncated" from a 200 must not lose that
	// fact the moment the conversation goes quiet.
	if meta.Etag != "" {
		w.Header().Set("ETag", meta.Etag)
		if r.Header.Get("If-None-Match") == meta.Etag {
			w.WriteHeader(http.StatusNotModified)
			return
		}
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(b)
}

// handleTest sends a test push to every registered device (POST /api/push/test),
// so the settings screen can verify notifications end-to-end.
// handleTest fires the sample notification at EVERY registered device, which is what
// makes it a useful "did push survive the last change?" button and also what makes it
// the owner's button rather than anyone's: a guest calling it rings the owner's phone,
// wherever the owner is, as often as it asks. Nothing reaches the guest, so this is the
// nuisance tier — the same one as pulling the owner's terminal to a pane — and it gets
// the same gate for the same reason.
func (s *Server) handleTest(w http.ResponseWriter, r *http.Request) {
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
	n := s.deps.Push.Test()
	writeJSON(w, http.StatusOK, map[string]int{"sent": n})
}

func errBody(msg string) map[string]string { return map[string]string{"error": msg} }

// writeJSON writes v as JSON with the given status. Best-effort: a write error
// after the header is sent can't be reported to the client.
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// handleServerMode serves and revokes server mode (the lid-closed keep-awake state).
//
// The asymmetry this enforces is the feature's core safety property: a remote client
// may READ the state and may turn it OFF, but can never turn it ON. Enabling requires
// an interactive administrator authorization at the machine — there is nobody at an
// unattended Mac to answer it, and a wrong remote enable burns a laptop's battery in a
// bag for days. De-escalation is the safe direction and stays available from anywhere.
//
// Guests cannot see it at all: this is a machine-level control, not a per-pane one.
func (s *Server) handleServerMode(w http.ResponseWriter, r *http.Request) {
	if callerScope(r.Context()) == scopeGuest {
		writeJSON(w, http.StatusForbidden, errBody("forbidden: not shared"))
		return
	}
	switch r.Method {
	case http.MethodGet:
		if s.deps.ServerModeJSON == nil {
			writeJSON(w, http.StatusServiceUnavailable, errBody("server mode unavailable"))
			return
		}
		b, err := s.deps.ServerModeJSON()
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, errBody("server mode error"))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(b)
	case http.MethodPost:
		var body struct {
			On *bool `json:"on"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxJSONControlBodyBytes)).Decode(&body); err != nil {
			var tooLarge *http.MaxBytesError
			if errors.As(err, &tooLarge) {
				writeJSON(w, http.StatusRequestEntityTooLarge, errBody("request too large"))
				return
			}
		}
		if body.On == nil || *body.On {
			// Refused for every client, owner devices included — see the doc comment.
			writeJSON(w, http.StatusForbidden,
				errBody("server mode can only be enabled at the Mac: it needs an administrator authorization typed there"))
			return
		}
		if s.deps.ServerModeOff == nil {
			writeJSON(w, http.StatusServiceUnavailable, errBody("server mode unavailable"))
			return
		}
		if err := s.deps.ServerModeOff(); err != nil {
			writeJSON(w, http.StatusInternalServerError, errBody("could not turn server mode off"))
			return
		}
		// The request is accepted, not the state changed: the guard restores sleep after
		// this returns. Every owner client re-reads now, and again when the slow tick
		// sees the state actually move.
		s.hub.broadcast(awakeEvent())
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	default:
		writeJSON(w, http.StatusMethodNotAllowed, errBody("method not allowed"))
	}
}
