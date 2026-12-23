package app

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/chenchaoyi/gtmux/assets"
	"github.com/chenchaoyi/gtmux/internal/agentclient"
	"github.com/chenchaoyi/gtmux/internal/agents"
	"github.com/chenchaoyi/gtmux/internal/ansi"
	"github.com/chenchaoyi/gtmux/internal/artifact"
	"github.com/chenchaoyi/gtmux/internal/diag"
	"github.com/chenchaoyi/gtmux/internal/dispatch"
	"github.com/chenchaoyi/gtmux/internal/dispatchbridge"
	"github.com/chenchaoyi/gtmux/internal/dshfeed"
	"github.com/chenchaoyi/gtmux/internal/events"
	"github.com/chenchaoyi/gtmux/internal/hook"
	"github.com/chenchaoyi/gtmux/internal/hostinfo"
	"github.com/chenchaoyi/gtmux/internal/hq"
	"github.com/chenchaoyi/gtmux/internal/hqpane"
	"github.com/chenchaoyi/gtmux/internal/i18n"
	"github.com/chenchaoyi/gtmux/internal/knowledge"
	"github.com/chenchaoyi/gtmux/internal/memdiag"
	"github.com/chenchaoyi/gtmux/internal/panecommands"
	"github.com/chenchaoyi/gtmux/internal/panefocus"
	"github.com/chenchaoyi/gtmux/internal/prompt"
	"github.com/chenchaoyi/gtmux/internal/radar"
	"github.com/chenchaoyi/gtmux/internal/restorejob"
	"github.com/chenchaoyi/gtmux/internal/resume"
	"github.com/chenchaoyi/gtmux/internal/server"
	"github.com/chenchaoyi/gtmux/internal/servermode"
	"github.com/chenchaoyi/gtmux/internal/sessionpolicy"
	"github.com/chenchaoyi/gtmux/internal/state"
	"github.com/chenchaoyi/gtmux/internal/terminal"
	"github.com/chenchaoyi/gtmux/internal/terminalkeys"
	"github.com/chenchaoyi/gtmux/internal/tmux"
	"github.com/chenchaoyi/gtmux/internal/transcript"
)

const defaultServePort = 8765

// rosterMgr is the live enroll manager, so the slow tick can flush what the hot auth path
// recorded. A package var because the tick closure is built before serve assembles deps.
var rosterMgr *server.EnrollManager

// activeServeServer holds the running server instance so review-flag auto-clears
// triggered by send/command/focus/key input can bump the SSE agents revision.
var activeServeServer atomic.Pointer[server.Server]

func canonicalReviewPaneID(target string) string {
	t := strings.TrimSpace(target)
	if state.IsPaneID(t) {
		return t
	}
	if t == "" {
		return ""
	}
	if resolved := strings.TrimSpace(tmux.Display(t, "#{pane_id}")); state.IsPaneID(resolved) {
		return resolved
	}
	return ""
}

func autoClearPaneReviewFlag(target string) bool {
	pane := canonicalReviewPaneID(target)
	if pane == "" {
		return false
	}
	cleared, err := radar.AutoClearReviewFlag(pane)
	if err != nil || !cleared {
		return false
	}
	if srv := activeServeServer.Load(); srv != nil {
		srv.BumpAgents()
	}
	return true
}

// flushRoster persists last-seen / platform / address when a request changed them.
func flushRoster() {
	if rosterMgr != nil {
		rosterMgr.FlushIfDirty()
	}
}

// cmdServe exposes the remote HTTP API, including terminal input and owner controls.
// It binds all IPv4 interfaces by default; --bind narrows the listening address.
// Health and code redemption are public; other API routes authenticate bearer tokens
// and enforce their endpoint-specific permissions in internal/server.
func cmdServe(args []string) int {
	port := defaultServePort
	bind := "0.0.0.0"
	token := ""
	explicitName := ""
	relayURL := ""
	relayToken := ""
	service := false
	unservice := false
	memoryDir := ""

	for i := 0; i < len(args); i++ {
		a := args[i]
		next := func() (string, bool) {
			if i+1 < len(args) {
				i++
				return args[i], true
			}
			return "", false
		}
		switch {
		case a == "-h" || a == "--help":
			commandHelp("serve")
			return 0
		case a == "--port", a == "-p":
			v, ok := next()
			if !ok {
				return serveUsageErr()
			}
			n, err := strconv.Atoi(v)
			if err != nil || n <= 0 || n > 65535 {
				i18n.Sae("gtmux serve: invalid --port", "gtmux serve: 无效的 --port")
				return 2
			}
			port = n
		case strings.HasPrefix(a, "--port="):
			n, err := strconv.Atoi(strings.TrimPrefix(a, "--port="))
			if err != nil || n <= 0 || n > 65535 {
				i18n.Sae("gtmux serve: invalid --port", "gtmux serve: 无效的 --port")
				return 2
			}
			port = n
		case a == "--bind":
			v, ok := next()
			if !ok {
				return serveUsageErr()
			}
			bind = v
		case strings.HasPrefix(a, "--bind="):
			bind = strings.TrimPrefix(a, "--bind=")
		case a == "--token":
			v, ok := next()
			if !ok {
				return serveUsageErr()
			}
			token = v
		case strings.HasPrefix(a, "--token="):
			token = strings.TrimPrefix(a, "--token=")
		case a == "--name":
			v, ok := next()
			if !ok {
				return serveUsageErr()
			}
			explicitName = v
		case strings.HasPrefix(a, "--name="):
			explicitName = strings.TrimPrefix(a, "--name=")
		case a == "--relay-url":
			v, ok := next()
			if !ok {
				return serveUsageErr()
			}
			relayURL = v
		case strings.HasPrefix(a, "--relay-url="):
			relayURL = strings.TrimPrefix(a, "--relay-url=")
		case a == "--relay-token":
			v, ok := next()
			if !ok {
				return serveUsageErr()
			}
			relayToken = v
		case strings.HasPrefix(a, "--relay-token="):
			relayToken = strings.TrimPrefix(a, "--relay-token=")
		case a == "--service":
			service = true
		case a == "--unservice":
			unservice = true
		case a == "--memory-diagnostics":
			v, ok := next()
			if !ok || v == "" {
				return serveUsageErr()
			}
			memoryDir = v
		case strings.HasPrefix(a, "--memory-diagnostics="):
			memoryDir = strings.TrimPrefix(a, "--memory-diagnostics=")
			if memoryDir == "" {
				return serveUsageErr()
			}
		default:
			i18n.Sae("gtmux serve: unknown option '"+a+"'", "gtmux serve: 未知选项 '"+a+"'")
			return 2
		}
	}

	if memoryDir != "" && (service || unservice) {
		i18n.Sae("gtmux serve: --memory-diagnostics is only for a foreground serve", "gtmux serve: --memory-diagnostics 仅用于前台 serve")
		return 2
	}
	// LAN access as a managed launchd agent — the free local-network remote mode,
	// the counterpart to the always-on tunnel (`gtmux tunnel --service`).
	if unservice {
		return serviceRemoveAll()
	}
	if service {
		return serveServiceInstall(port, explicitName)
	}

	// Before the first byte is written: under launchd stdout and stderr are a log file
	// launchd created world-readable, in a home other accounts on the Mac can list.
	privatizeStdio()
	listener, lease, err := bindServePort(bind, port)
	if err != nil {
		i18n.Sae("gtmux serve: "+err.Error(), "gtmux serve: "+err.Error())
		return 1
	}
	defer lease.Close()
	defer listener.Close()
	// No credentials, status, housekeeping or API work precedes a successful bind.
	memory := startMemoryDiagnostics(memoryDir)
	defer memory.Close()
	token = resolveServeToken(token)
	// Whatever a later log line happens to carry, these never reach the log store.
	diag.RegisterSecret(token)
	diag.RegisterSecret(relayToken)
	// Other processes write under both roots with their own umask; start from private.
	go hq.Housekeep()
	srv := newServeServer(bind, port, token, relayURL, relayToken, explicitName)
	toTerminal := stdoutIsTerminal()
	pairCode := ""
	if toTerminal {
		// A code nobody will see is only a credential sitting in a log.
		pairCode = srv.MintEnroll()
	}
	printServeBanner(os.Stdout, bind, port, token, pairCode, toTerminal)
	serveRunning = serveIdentity{bind: bind, port: port, boot: srv.Boot()}
	publishServeStatus()
	// From here this process is the daemon: what it does on its own is the system's.
	// (`serve --service` above is a command someone ran, and keeps their name.)
	diag.SetProcess("serve", "system")
	diag.For("serve").Info("serve.start", "serve started", "bind", bind, "port", port,
		"boot", srv.Boot(), "backend", tunnelBackend())
	hbCtx, stopHB := context.WithCancel(context.Background())
	defer stopHB()
	startServerModeHeartbeatLoop(hbCtx)
	stopOnSignal(func() { stopHB(); _ = memory.Close() })
	if err := srv.Serve(listener); err != nil {
		diag.For("serve").Error("serve.stop", "serve stopped: it could not keep listening", "error", err)
		i18n.Sae("gtmux serve: "+err.Error(), "gtmux serve: "+err.Error())
		return 1
	}
	return 0
}

// serveIdentity is what status/serve.json reports about the running serve.
type serveIdentity struct {
	bind string
	port int
	boot string
}

var serveRunning serveIdentity

// serveStatusStale is how old status/serve.json may get before readers call serve gone;
// the slow tick (every 20s) refreshes it well inside that.
const serveStatusStale = 90 * time.Second

// publishServeStatus writes status/serve.json. No-op outside a running serve.
func publishServeStatus() {
	if serveRunning.port == 0 {
		return
	}
	diag.Publish("serve", "running", serveStatusStale, map[string]any{
		"bind": serveRunning.bind, "port": serveRunning.port, "boot": serveRunning.boot,
		"backend": tunnelBackend(),
	})
}

// tunnelBackend names how this host is reachable from outside: the Direct tunnel, the
// Standard one, or neither (LAN only, or remote access off).
func tunnelBackend() string {
	switch {
	case selfTunnelInstalled():
		return "direct"
	case fileExists(tunnelAgentPath()):
		return "standard"
	}
	return "none"
}

// stopOnSignal records serve's own end when launchd or a terminal stops it, so the log
// says it stopped rather than leaving a gap that looks like a crash. It then dies of the
// same signal, not with exit 0: launchd's restart decision depends on how the process
// ended, and logging must not change that.
func stopOnSignal(cleanup ...func()) {
	c := make(chan os.Signal, 1)
	signal.Notify(c, os.Interrupt, syscall.SIGTERM)
	go func() {
		sig := <-c
		for _, close := range cleanup {
			close()
		}
		diag.For("serve").Info("serve.stop", "serve stopped on a signal", "signal", sig.String())
		signal.Reset(sig)
		if s, ok := sig.(syscall.Signal); ok {
			_ = syscall.Kill(os.Getpid(), s)
		}
	}()
}

// Diagnostics are optional: an unsafe/unavailable directory must never prevent
// the primary service from starting, or silently enable a less private fallback.
func startMemoryDiagnostics(dir string) *memdiag.Server {
	s, err := memdiag.Start(dir, Version)
	if err != nil {
		i18n.Sae("gtmux: memory diagnostics disabled: "+err.Error(), "gtmux: 内存诊断未启用："+err.Error())
	} else if s != nil {
		i18n.Sae("gtmux: local memory diagnostics: "+s.Path, "gtmux: 本机内存诊断："+s.Path)
	}
	return s
}

// newServeServer builds the gtmux HTTP server, radar and pane control (shared by `gtmux serve`
// and `gtmux tunnel`, which starts it in-process when one isn't already up).
func newServeServer(bind string, port int, token, relayURL, relayToken string, explicitName ...string) *server.Server {
	addr := net.JoinHostPort(bind, strconv.Itoa(port))

	// Delivery-side premise probes for the standing wake classes (standing-wake-backoff).
	// Registered before any tick can enqueue, so no wake can slip past unvalidated.
	hq.RegisterWakeProbes()

	deps := server.Deps{
		RestorePreview: restorePreviewSnapshot,
		RestoreStart:   startRemoteRestore,
		RestoreStatus:  (restorejob.Store{}).Get,
		CreateSession: func(name, requestID string) (server.SessionCreated, error) {
			result, err := createDetachedSession(name, requestID, state.Home())
			if err != nil {
				if errors.Is(err, errSessionNameExists) {
					return server.SessionCreated{}, &server.SessionCreateError{Code: "name_exists"}
				}
				if errors.Is(err, errSessionRequestChanged) {
					return server.SessionCreated{}, &server.SessionCreateError{Code: "request_changed"}
				}
				return server.SessionCreated{}, err
			}
			return server.SessionCreated{Session: result.Session, PaneID: result.PaneID, Window: result.Window, Pane: result.Pane, Loc: result.Loc}, nil
		},
		// With or without a tmux server, as `agents --json`: native rows exist without one.
		AgentsJSON: radar.CachedAgentsJSONBytes,
		PanesJSON: func() ([]byte, error) {
			if !tmux.ServerUp() { // no tmux → empty array, same as `panes --json`
				return []byte("[]"), nil
			}
			return radar.PanesJSONBytes()
		},
		PaneText: func(id string) (string, bool) {
			if tmux.Bin == "" || tmux.Display(id, "#{pane_id}") == "" {
				return "", false
			}
			return tmux.CapturePaneColor(id), true
		},
		PaneScreen: func(id string) (string, bool) {
			text, err := tmux.CapturePaneChecked(id)
			return text, err == nil
		},
		// The supervisor's fleet view (goal/last/ask per agent) — same bytes as
		// `gtmux digest --json`; includes native rows even with no tmux server.
		DigestJSON: radar.DigestJSONBytes,
		// usage-watch: token usage + threshold warnings, same bytes as the CLI.
		UsageJSON: radar.UsageJSONBytes,
		// resource-watch: machine resource snapshot, same bytes as `gtmux resource --json`.
		ResourceJSON: radar.ResourceJSONBytes,
		// The Direct routes this host may take, and the move between them, for the
		// owner's phone. serve only carries them; the operation is the same one
		// `gtmux tunnel --server <id>` performs (openspec/changes/phone-moves-the-route).
		Routes:    directRoutesForServe,
		Tasks:     tasksForServe,
		MoveRoute: moveDirectRoute,
		// Server mode: readable remotely, revocable remotely, never enablable remotely
		// (enabling needs an authorization typed at the Mac).
		ServerModeJSON: func() ([]byte, error) { return json.Marshal(servermode.Current()) },
		// DisableRemote, not Disable: a remote caller must never raise a password
		// prompt on an unattended Mac (nobody would answer it, and the handler would
		// block waiting). The marker is enough — the guard finishes the job.
		ServerModeOff: servermode.DisableRemote,
		// What serverModeTick last read, so a change reaches owner clients as an `awake`
		// event without a second system read.
		ServerModeSignature: serverModeSignature,
		// resource-watch + limits-watch: the SINGLE-WRITER warn evaluator (no race).
		// Also backstops the tmux-resurrect save: if continuum's autosave is disarmed,
		// gtmux keeps the save fresh itself (a no-op when the save is already recent).
		// serverModeTick rides the same single-writer cadence: heartbeat (what keeps
		// the guard from restoring sleep), the battery warning that must reach a user
		// who is away, and detection of a closed-lid session that silently died.
		// The roster's hot-path facts (last seen, platform, address) are marked dirty
		// rather than written per request; this is where they reach disk. Without it a
		// serve restart erased what every paired device IS — measured on the commander's
		// Mac, where a paired browser row had no platform at all.
		OnSlowTick: func() {
			serverModeTick()
			hq.SlowTickEval()
			maybeCompactWorkspace()
			maybeInstallRestoreClosedHook(selfPath(), time.Now())
			maybeBackstopSave()
			flushRoster()
			publishServeStatus()
			sampleStandardTunnel()
		},
		// The HQ nudge drain's backstop: a knock queued behind a half-typed draft
		// lands within seconds of the box clearing, not on the sampling cadence.
		OnFastTick: func() {
			serverModeFastHeartbeat(time.Now())
			dshfeed.Schedule()
			workspaceServeFastTick()
			hq.DrainHQNudges()
		},
		// The approval card's options are gated on the agent having ASKED — the hook's
		// waiting KIND (permission/plan/question), not merely the marker's existence.
		// gtmux's own slow tick writes that marker too (kinds `startup`/`draft`) from a
		// screen inference, and letting that open the endpoint turned an agent's prose
		// list into a tappable approval card. See hook.IsAskKind.
		HasPendingAsk: hasPendingAsk,
		PaneCursor:    paneCursor,
		PaneColumns:   paneColumns,
		PaneGeometry:  paneGeometry,
		// attach-predictive-echo: the pane's cursor CELL + alt-screen flag, streamed as
		// OpCursor frames so the attach client has the authoritative cursor without
		// emulating a terminal. `alternate_on` is the precise full-screen-TUI signal.
		AttachCursor: attachCursor,
		Focus: func(id string) error {
			pane := canonicalReviewPaneID(id)
			err := panefocus.FocusPaneByID(id)
			if err == nil {
				if pane == "" {
					pane = id
				}
				autoClearPaneReviewFlag(pane)
			}
			return err
		},
		Send:                sendToPane,
		SendWithReceipt:     sendToPaneWithReceipt,
		SendWithMode:        sendToPaneWithMode,
		SendWithModeContext: sendToPaneWithModeContext,
		SendStatus:          lookupPhoneSendStatus,
		PaneCommands:        paneCommandsForPane,
		RunCommand:          runPaneCommand,
		RunCommandContext:   runPaneCommandContext,
		InputTarget:         terminalInputTarget,
		InputKey:            sendTerminalKey,
		// `gtmux attach` bridges a tmux client (spawned in a server-side PTY) to a WS.
		// Resolve the pane's session and attach to it. Only owners and paired devices get
		// here: the handler refuses a share link before this runs, because this client
		// sees the whole session. attach-session (not new-session) keeps it leak-free —
		// the multi-client size trade-off is a documented follow-up.
		AttachCommand: func(paneID string) ([]string, bool) {
			if tmux.Bin == "" {
				return nil, false
			}
			session := tmux.Display(paneID, "#{session_name}")
			if session == "" {
				return nil, false
			}
			// `-u` forces UTF-8 so CJK (and other wide chars) render instead of being
			// substituted with placeholder dashes — the serve's launchd env has no
			// UTF-8 locale (see the LC_CTYPE the attach handler also sets). Same fix as
			// internal/tmux uses for the radar.
			return []string{tmux.Bin, "-u", "attach-session", "-t", session}, true
		},
		Upload:                saveUpload,
		Icon:                  agentIconPNG,
		Diff:                  diffForPane,
		Transcript:            transcriptForPane,
		TranscriptConditional: transcriptPaneReadConditional,
		TranscriptWindow:      transcriptWindowForPane,
		TranscriptObserved:    transcriptObservedForPane,
		ToolInput:             fullToolInput,
		ArtifactResolve:       resolveConversationDocument,
		ArtifactRelated:       artifact.Related,
		ArtifactContent: func(id, sid, home string) (artifact.File, io.ReadSeekCloser, error) {
			f, err := artifact.Resolve("gtmux-file:"+id, sid, home)
			if err != nil {
				return artifact.File{}, nil, err
			}
			return artifact.Open(f.ID)
		},
		ParticipantProfile: participantProfile,
		SessionTranscript: func(id, home string) ([]byte, server.TranscriptMeta, error) {
			return desktopTranscriptRead(id, "", home)
		},
		SessionTranscriptConditional: func(id, home, ifNoneMatch string, includeContext bool) ([]byte, server.TranscriptMeta, error) {
			return desktopTranscriptReadConditional(id, home, ifNoneMatch, includeContext, false)
		},
		HQBoard:     hq.Board,
		HQBoardJSON: hq.BoardJSON,
		HQWorkspace: workspaceHTTPRead,
		HQProposals: hqProposalsJSON,
		HQProposalAct: func(req server.HQProposalActRequest) ([]byte, error) {
			res, err := hqProposalActWithFeedback(req, time.Now().Unix())
			if err != nil {
				return nil, err
			}
			return json.Marshal(res)
		},
		HQCalibration:         hqCalibrationJSON,
		HQCalibrationOverride: hqCalibrationOverrideJSON,
		HQCalibrationOmission: hqCalibrationOmissionJSON,
		HQNotifyContext:       hqNotifyContext,
		HQNotifyVoI:           hqNotifyVoI,
		OnHQNotifyAudit:       hqNotifyAudit,
		// The knowledge base, owner-only (hq-knowledge-on-phone). The act dep closes the
		// verb list a second time: serve decides what a phone may do, the domain decides
		// what each verb means.
		HQKnowledge:                func() ([]byte, error) { return knowledge.KnowledgeIndexJSON(time.Now().Unix()) },
		HQKnowledgeBodyMatch:       knowledge.KnowledgeBodyMatchIDs,
		HQMemory:                   hq.WriteMemoryArchive,
		HQKnowledgeEntry:           knowledge.KnowledgeEntryJSON,
		HQKnowledgeEntryWithReveal: knowledge.KnowledgeEntryWithRevealJSON,
		HQKnowledgeHealth:          func() ([]byte, error) { return knowledge.KnowledgeHealthJSON(time.Now().Unix()) },
		HQKnowledgeCapture: func(topic, lesson string) ([]byte, error) {
			c, err := knowledge.KnowledgeCapture(topic, lesson)
			if err != nil {
				return nil, err
			}
			return json.Marshal(c)
		},
		HQKnowledgeRevise: func(req server.KnowledgeReviseRequest) (server.KnowledgeReviseResult, error) {
			res, err := knowledge.KnowledgeRevise(knowledge.KnowledgeReviseRequest{
				ID:           req.ID,
				BaseRevision: req.BaseRevision,
				Title:        req.Title,
				Body:         req.Body,
				AltLang:      req.AltLang,
				AltTitle:     req.AltTitle,
				AltBody:      req.AltBody,
				Why:          req.Why,
				Evidence:     req.Evidence,
			})
			if err != nil {
				if errors.Is(err, knowledge.ErrRevisionConflict) {
					return server.KnowledgeReviseResult{}, fmt.Errorf("%w: %s", server.ErrKnowledgeConflict, err.Error())
				}
				return server.KnowledgeReviseResult{}, err
			}
			return server.KnowledgeReviseResult{
				ProposalID:      res.ProposalID,
				Committed:       res.Committed,
				AlreadyApplied:  res.AlreadyApplied,
				Entries:         res.Entries,
				PendingCarriers: res.PendingCarriers,
			}, nil
		},
		HQKnowledgeHistory: func(id string, reveal bool) ([]byte, error) {
			h, err := knowledge.KnowledgeHistory(id, reveal)
			if err != nil {
				return nil, err
			}
			return json.Marshal(h)
		},
		HQKnowledgeActExt: func(req server.KnowledgeActRequest) (server.KnowledgeActResult, error) {
			switch req.Op {
			case "land":
				return server.KnowledgeActResult{}, knowledge.KnowledgeLand(req.ID, req.Ref, req.Revision)
			case "retire":
				return server.KnowledgeActResult{}, knowledge.KnowledgeRetire(req.ID, req.Why)
			case "carry":
				ref, err := knowledge.KnowledgeCarry(req.ID)
				return server.KnowledgeActResult{Ref: ref}, err
			case "withdraw":
				return server.KnowledgeActResult{}, knowledge.KnowledgeWithdraw(req.ID, req.Why)
			case "promote":
				ref, err := knowledge.KnowledgePromote(req.ID, req.Audience, req.Repo, req.Why, req.CarryNow)
				return server.KnowledgeActResult{Ref: ref}, err
			case "dismiss":
				return server.KnowledgeActResult{}, knowledge.KnowledgeDismiss(req.ID, req.Why)
			case "confirm":
				return server.KnowledgeActResult{}, knowledge.KnowledgeConfirm(req.ID)
			case "sync":
				rep, err := knowledge.KnowledgeSync()
				return server.KnowledgeActResult{Sync: rep}, err
			}
			return server.KnowledgeActResult{}, fmt.Errorf("unknown knowledge op %q", req.Op)
		},
		HQEvents: hq.EventsJSON,
		Insights: func(days int, agent, project string, refresh bool) (any, error) {
			return loadOrSyncInsights(days, agent, project, refresh)
		},
		InsightsSessions: func(days int, agent, project string, frictionOnly bool, limit int) (any, error) {
			return loadOrSyncInsightsSessions(days, agent, project, frictionOnly, limit)
		},
		InsightsLatestReview: func() (any, error) {
			return loadInsightsLatestReview()
		},
		InsightsGenerateReview: func(days int, agent, project string) (any, error) {
			return runInsightsReview(days, agent, project)
		},
		InsightsCaptureKB: func(topic, lesson, reviewID, recommendationID string) (any, error) {
			return captureInsightsKB(topic, lesson, reviewID, recommendationID)
		},
		Theme:         terminal.Appearance,
		Host:          serveHostInfo,
		OnClients:     writeRemoteClients,
		AgentStatuses: serveAgentStatuses,
		SessionFollow: func(id string, next *sessionpolicy.Settings, actor, home string) (sessionpolicy.Settings, error) {
			return serveSessionFollowAs(id, next, actor, home)
		},
	}

	// Push: tokens live here (the relay stays stateless); alerts are forwarded
	// out to the relay, which holds the APNs key. With no explicit --relay-url
	// (e.g. the serve that `gtmux tunnel` / always-on starts), fall back to the
	// hosted relay so notifications work by default.
	if relayURL == "" {
		relayURL, relayToken = resolveRelay()
	}
	displayName := serverDisplayName(explicitName...)
	serverID := resolveServerID()
	deps.Host = func() any { return serveHostInfoWithID(serverID) }
	deps.CheckPromptID = func(pane, promptID string) bool {
		return checkWaitingPromptID(pane, promptID, serveAgentStatuses, deps.PaneText)
	}
	relay := server.NewHTTPRelay(relayURL, relayToken)
	deps.Push = server.NewPushManager(relay, loadPushTokens(), savePushTokens, displayName,
		func(a server.Alert) (string, string, int) { return pushCopy(a, deps.PaneText) })
	deps.Push.SetServerID(serverID)

	// Per-device enrollment: a phone pairs via a short-lived code for its own
	// token (revocable, and the QR stops being a lasting credential). The master
	// token keeps working, so existing pairings are unaffected.
	deps.Enroll = server.NewEnrollManager(loadDevices(), saveDevices)
	rosterMgr = deps.Enroll

	// Shared-input policy (web-shared-input): the host's consent + per-pane allowlist
	// that gates a GUEST share link's input. Default off; persisted like the roster.
	deps.Share = server.NewShareManager(loadShareState(), saveShareState)
	// Pane grants are only meaningful within one tmux server lifetime (ids are reassigned
	// on restart), so bind them to the server's identity: pid + its start time.
	deps.Share.SetEpochSource(tmuxServerEpoch)

	// pair-share-model: per-link guest scope. Legacy links (minted before per-link
	// scope) get a ONE-TIME copy of the global lists so upgrade preserves behavior;
	// the legacy global mutations keep their meaning by fanning out to every link.
	st := deps.Share.State()
	deps.Enroll.MigrateGuestScopes(st.ViewPanes, st.Panes)
	deps.Share.OnBroadcast(deps.Enroll.BroadcastGuestScopes)

	srv := server.New(server.Config{Addr: addr, Token: token, ServerName: displayName, ServerID: serverID}, deps)
	activeServeServer.Store(srv)
	deps.Push.SetStatusSource(serveCachedAgentStatuses)
	return srv
}

func serveUsageErr() int {
	i18n.Sae("usage: gtmux serve [--port N] [--bind ADDR] [--name NAME] [--token TOKEN] [--service|--unservice] [--relay-url URL] [--relay-token TOKEN]",
		"用法：gtmux serve [--port N] [--bind ADDR] [--name NAME] [--token TOKEN] [--service|--unservice] [--relay-url URL] [--relay-token TOKEN]")
	return 2
}

// paneCursor returns the pane's text cursor for /api/pane: column x (0-based), Up =
// rows above the last captured line (pane_height-1-cursor_y, so it's anchored to the
// bottom and survives the phone having fewer rows than the Mac pane), and whether
// the pane's cursor is visible (hidden by alt-screen TUIs).
// attachCursor reports the pane's cursor CELL (x,y) plus whether it is on the ALTERNATE
// screen — the attach bridge streams this as OpCursor so the client gets the
// authoritative cursor without a terminal emulator (attach-predictive-echo). `alt` is
// what a cursor-visible flag can't tell us: vim shows a cursor, but predicting inside it
// is unsafe.
func attachCursor(id string) (x, y int, alt, ok bool) {
	if tmux.Bin == "" {
		return 0, 0, false, false
	}
	f := strings.Fields(tmux.Display(id, "#{cursor_x} #{cursor_y} #{alternate_on}"))
	if len(f) < 3 {
		return 0, 0, false, false
	}
	cx, err1 := strconv.Atoi(f[0])
	cy, err2 := strconv.Atoi(f[1])
	if err1 != nil || err2 != nil || cx < 0 || cy < 0 {
		return 0, 0, false, false
	}
	return cx, cy, f[2] == "1", true
}

// tmuxServerEpoch identifies the RUNNING tmux server, so share grants can be bound to it.
// tmux pane ids (%N) are unique only within one server lifetime — after a restart they
// are reassigned, and a stored grant would silently address a different pane. The pid
// alone is not enough (pids get reused), so it is paired with the process START TIME.
// Returns "" when no tmux server is running or the identity can't be read; callers then
// treat nothing as stale (there are no panes to serve anyway).
func tmuxServerEpoch() string {
	if tmux.Bin == "" || !tmux.ServerUp() {
		return ""
	}
	pid := strings.TrimSpace(tmux.Display("", "#{pid}"))
	if pid == "" {
		return ""
	}
	out, err := exec.Command("ps", "-o", "lstart=", "-p", pid).Output()
	if err != nil {
		return "" // can't prove identity → don't invalidate a working setup
	}
	started := strings.Join(strings.Fields(string(out)), " ")
	if started == "" {
		return ""
	}
	return pid + "@" + started
}

func paneCursor(id string) (x, up int, visible, ok bool) {
	if tmux.Bin == "" {
		return 0, 0, false, false
	}
	f := strings.Fields(tmux.Display(id, "#{cursor_x} #{cursor_y} #{pane_height} #{cursor_flag}"))
	return cursorFromFields(f)
}

// paneColumns reports the Mac pane's actual grid width, so a phone can show
// captured rows without rewrapping a wide TUI. A failed lookup leaves the
// optional API field absent instead of inventing a width.
func paneColumns(id string) int {
	if tmux.Bin == "" {
		return 0
	}
	n, err := strconv.Atoi(strings.TrimSpace(tmux.Display(id, "#{pane_width}")))
	if err != nil || n <= 0 {
		return 0
	}
	return n
}

func paneGeometry(id string) (cols, x, up int, visible, cursorOK bool) {
	if tmux.Bin == "" {
		return 0, 0, 0, false, false
	}
	f := strings.Fields(tmux.Display(id, "#{pane_width} #{cursor_x} #{cursor_y} #{pane_height} #{cursor_flag}"))
	if len(f) != 5 {
		return 0, 0, 0, false, false
	}
	if n, err := strconv.Atoi(f[0]); err == nil && n > 0 {
		cols = n
	}
	x, up, visible, cursorOK = cursorFromFields(f[1:])
	return cols, x, up, visible, cursorOK
}

// cursorFromFields is the pure half of paneCursor: it turns tmux's
// "cursor_x cursor_y pane_height cursor_flag" fields into the bottom-anchored
// cursor (Up = pane_height-1-cursor_y, clamped at 0). Split out so the anchoring
// math is unit-testable without a running tmux.
func cursorFromFields(f []string) (x, up int, visible, ok bool) {
	if len(f) != 4 {
		return 0, 0, false, false
	}
	cx, e1 := strconv.Atoi(f[0])
	cy, e2 := strconv.Atoi(f[1])
	h, e3 := strconv.Atoi(f[2])
	if e1 != nil || e2 != nil || e3 != nil || h <= 0 {
		return 0, 0, false, false
	}
	if up = h - 1 - cy; up < 0 {
		up = 0
	}
	return cx, up, f[3] == "1", true
}

// pushTokensPath is where registered device push tokens persist across restarts.
func pushTokensPath() string {
	return filepath.Join(state.ConfigDir(), "push-tokens.json")
}

func loadPushTokens() []server.DeviceToken {
	b, err := os.ReadFile(pushTokensPath())
	if err != nil {
		return nil
	}
	var out []server.DeviceToken
	_ = json.Unmarshal(b, &out)
	return out
}

func savePushTokens(toks []server.DeviceToken) {
	path := pushTokensPath()
	if b, err := json.Marshal(toks); err == nil {
		_ = state.WritePrivateFile(path, b)
	}
}

// devicesPath is where the enrolled-device roster persists (per-device tokens).
func devicesPath() string {
	return filepath.Join(state.ConfigDir(), "devices.json")
}

func sharePath() string {
	return filepath.Join(state.ConfigDir(), "share.json")
}

func loadShareState() server.ShareState {
	var st server.ShareState
	if b, err := os.ReadFile(sharePath()); err == nil {
		_ = json.Unmarshal(b, &st)
	}
	return st
}

func saveShareState(st server.ShareState) {
	path := sharePath()
	if b, err := json.Marshal(st); err == nil {
		_ = state.WritePrivateFile(path, b)
	}
}

func loadDevices() []server.EnrolledDevice {
	b, err := os.ReadFile(devicesPath())
	if err != nil {
		return nil
	}
	var out []server.EnrolledDevice
	_ = json.Unmarshal(b, &out)
	return out
}

func saveDevices(d []server.EnrolledDevice) {
	path := devicesPath()
	if b, err := json.Marshal(d); err == nil {
		_ = state.WritePrivateFile(path, b)
	}
}

// pushCopy renders an alert into a bilingual notification title/body
// (en/zh via GTMUX_LANG). The body is the agent's current task.
// pushCopy builds the notification (title, body). The TITLE is the agent's session
// name (its task/title — the bold line in the app/popover), matching the macOS
// banner, instead of "<Agent> needs you"; the state (needs you / finished) is the
// body. Falls back to the locator then a generic word when the task is empty.
func pushCopy(a server.Alert, paneText func(string) (string, bool)) (string, string, int) {
	title := a.Task
	if title == "" {
		title = a.Loc
	}
	if title == "" {
		title = i18n.Tr("agent", "agent")
	}
	// The pane id LEADS the title, for the reason the desktop banner does the same: a
	// notification has no list to look at, and on a real fleet four sessions held two
	// panes each whose tasks began with the same words. It goes at the FRONT because iOS
	// truncates the tail — an id appended is an id thrown away.
	//
	// NOT in the subtitle, which looks like the natural home: the relay copies the
	// subtitle into the payload's `server` field, and the app matches THAT against its
	// saved servers to route the tap to the right Mac. Appending a pane to it would send
	// the tap looking for a server named "<Mac> · %11".
	if a.Pane != "" {
		title = a.Pane + " · " + title
	}
	if a.Kind == "error" {
		if a.ErrorText != "" {
			return title, "⚠ " + a.ErrorText, 0
		}
		return title, i18n.Tr("⚠ Turn ended with an error", "⚠ 本轮执行异常中断"), 0
	}
	if a.Client == "chatgpt_desktop" {
		if a.Kind == "waiting" {
			return title, i18n.Tr("Needs your attention · continue in ChatGPT desktop", "需要处理，请在 ChatGPT 桌面版继续"), 0
		}
		return title, i18n.Tr("Turn finished in ChatGPT desktop", "ChatGPT 桌面版本轮结束"), 0
	}
	if a.Client == "unconfirmed" {
		// An unconfirmed controller can belong to any supported native agent.
		// It is read-only here, so never parse a pane or offer reply buttons.
		if a.Kind == "waiting" {
			return title, i18n.Tr("Needs your attention · continue in the original app", "需要处理，请在原应用中继续"), 0
		}
		return title, i18n.Tr("Turn finished", "本轮已结束"), 0
	}
	if a.Kind == "waiting" {
		// Body = this session's ACTUAL choices, so expanding the notification shows
		// what you're being asked (not a generic "needs you"). Falls back to the
		// plain phrase when the pane has no parseable menu.
		//
		// The COUNT rides along, because the quick-reply buttons must not offer a
		// choice the pane is not making. 0 = nothing parseable → no buttons at all.
		body, n := optionsBody(a.Pane, paneText)
		switch {
		case body != "" && a.Repeat:
			return title, i18n.Tr("Still waiting · ", "仍在等待 · ") + body, n
		case body != "":
			return title, body, n
		case a.Repeat:
			return title, i18n.Tr("Still needs you", "仍在等你输入"), 0
		default:
			return title, i18n.Tr("Needs you", "等你输入"), 0
		}
	}
	return title, i18n.Tr("Turn finished", "本轮结束"), 0
}

// optionsBody formats a waiting pane's 1/2/3 choices for the notification body — the
// same parser the reply UI uses. "" when none.
//
// ONE OPTION PER LINE. They used to be joined with spaces, which on a long-pressed
// notification read as a run-on sentence: "1. Yes  2. Yes, allow reading from
// sessions-window-truth/ during this session  3. No" — three choices you have to parse
// out of one paragraph, at the moment you are being asked to pick one. The buttons
// underneath cannot carry this text (an iOS category's actions are static, so they say
// "1 · Yes / 2 · Always / 3 · No" whatever the options are), which makes the body the
// only place the REAL wording appears. It has to be legible there.
func optionsBody(pane string, paneText func(string) (string, bool)) (string, int) {
	if pane == "" || paneText == nil {
		return "", 0
	}
	text, ok := paneText(pane)
	if !ok {
		return "", 0
	}
	opts := prompt.ParseOptions(text)
	if !prompt.OptionsReplyable(opts) {
		return "", 0
	}
	parts := make([]string, 0, len(opts)+1)
	if head := prompt.PromptHeadline(text); head != "" {
		parts = append(parts, head)
	}
	for _, o := range opts {
		parts = append(parts, fmt.Sprintf("%d. %s", o.N, o.Label))
	}
	return strings.Join(parts, "\n"), len(opts)
}

// checkWaitingPromptID confirms that `pane` is still waiting on the exact prompt
// that produced `promptID`, preventing a stale notification quick-reply from
// typing into a different question or an active turn.
func checkWaitingPromptID(pane, promptID string, statuses func() []server.AgentStatus, paneText func(string) (string, bool)) bool {
	if pane == "" || promptID == "" || statuses == nil {
		return false
	}
	for _, s := range statuses() {
		if s.PaneID != pane {
			continue
		}
		if s.Status != "waiting" {
			return false
		}
		body, n := optionsBody(pane, paneText)
		if n <= 0 {
			body = ""
		}
		return prompt.PromptDigest(pane, s.Since, body) == promptID
	}
	return false
}

// resolveServerID returns a stable, non-secret per-host identifier persisted in
// ~/.config/gtmux/server-id (16 hex chars). Used to disambiguate push routing,
// collapse-ids, notification threads, and Live Activities across hosts sharing a
// display name.
func resolveServerID() string {
	path := filepath.Join(state.ConfigDir(), "server-id")
	if b, err := os.ReadFile(path); err == nil {
		if id := strings.TrimSpace(string(b)); id != "" {
			return id
		}
	}
	id := randToken()
	if len(id) > 16 {
		id = id[:16]
	}
	if err := state.MkdirAll(filepath.Dir(path), 0o700); err == nil {
		_ = state.WritePrivateFile(path, []byte(id+"\n"))
	}
	return id
}

// resolveServeToken returns the explicit flag token, or a persistent one from
// ~/.config/gtmux/serve-token (generating + writing it 0600 on first run).
func resolveServeToken(flagToken string) string {
	if flagToken != "" {
		return flagToken
	}
	path := filepath.Join(state.ConfigDir(), "serve-token")
	if b, err := os.ReadFile(path); err == nil {
		if tok := strings.TrimSpace(string(b)); tok != "" {
			return tok
		}
	}
	tok := randToken()
	if err := state.MkdirAll(filepath.Dir(path), 0o700); err == nil {
		_ = state.WritePrivateFile(path, []byte(tok+"\n"))
	}
	return tok
}

// randToken returns 16 random bytes hex-encoded (128 bits).
func randToken() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		// crypto/rand failing is catastrophic; fail closed with a marker the
		// operator will notice rather than a silent weak token.
		return "INSECURE-RANDOM-FAILED"
	}
	return hex.EncodeToString(b)
}

// allowedSendKeys whitelists the named control keys POST /api/send accepts (a
// tmux key name must never be free-form — the rest goes through as literal text).
var allowedSendKeys = terminalkeys.LegacyKeys()

// maxDiffBytes caps the diff payload so a huge working tree can't bloat the phone
// (the rest is the agent's recent edits; a 400 KB head is plenty to review).
const maxDiffBytes = 400 << 10

// diffForPane returns a unified `git diff` (working tree vs HEAD) plus a list of
// untracked files for the pane's current working directory — "what did the agent
// change". Returns "" (no error) when the cwd isn't a git repo. Read-only; git
// runs with color disabled so the phone renders the raw unified diff.
func diffForPane(id string) (string, error) {
	if tmux.Bin == "" || tmux.Display(id, "#{pane_id}") == "" {
		return "", fmt.Errorf("pane not found")
	}
	cwd := tmux.Display(id, "#{pane_current_path}")
	if cwd == "" {
		return "", fmt.Errorf("pane not found")
	}
	return diffForCwd(cwd)
}

// serverDisplayName is this host's human name, shown as the push notification's
// subtitle so a phone paired to several Macs can tell WHICH one an alert came from.
// Prefers the macOS ComputerName (matches the pairing QR's Host.localizedName —
// e.g. "Alex's MacBook Pro"); falls back to the network hostname, then "Mac".
// cgo-free (shells out to scutil).
func resolveServerDisplayName(explicitName, computerName, hostname string) string {
	if n := strings.TrimSpace(explicitName); n != "" {
		return n
	}
	if n := strings.TrimSpace(computerName); n != "" {
		return n
	}
	h := strings.TrimSpace(hostname)
	for _, suffix := range []string{".localdomain", ".local"} {
		if strings.HasSuffix(strings.ToLower(h), suffix) {
			h = strings.TrimSpace(h[:len(h)-len(suffix)])
			break
		}
	}
	if h != "" {
		return h
	}
	return "Server"
}

func serverDisplayName(explicitName ...string) string {
	exp := ""
	if len(explicitName) > 0 {
		exp = explicitName[0]
	}
	h, _ := os.Hostname()
	return resolveServerDisplayName(exp, hostinfo.Get(tmux.Bin).ComputerName, h)
}

// writeRemoteClients records the live remote-viewer roster + count + timestamp so
// the menu-bar app can show WHO is connected (paired phones by name; browsers as
// anonymous "Safari · macOS"-style entries). Written on every SSE connect/disconnect
// and heartbeated while clients are connected, so a dead serve's file goes stale and
// the app treats it as disconnected. `count` is kept for older readers. Best-effort.
func writeRemoteClients(clients []server.ClientInfo) {
	if err := state.MkdirAll(state.Dir(), 0o755); err != nil {
		return
	}
	if clients == nil {
		clients = []server.ClientInfo{}
	}
	b, err := json.Marshal(struct {
		Clients []server.ClientInfo `json:"clients"`
		Count   int                 `json:"count"`
		At      int64               `json:"at"`
	}{Clients: clients, Count: len(clients), At: time.Now().Unix()})
	if err != nil {
		return
	}
	_ = state.WritePrivateFile(state.RemoteClientsPath(), b)
}

// maxTranscriptTurns is the FIRST bound on the chat-history payload — how many turns
// the parser is asked for. It is set high because it is not the bound that protects the
// client: see transcriptByteBudget.
const maxTranscriptTurns = 300

// transcriptByteBudget is the bound that actually matters. A turn cap bounds the wrong
// dimension: turns vary in size by orders of magnitude, so a count can't imply a payload
// a phone can hold. Measured on a real long-running session, 147 turns — half of
// maxTranscriptTurns — marshaled to 1.76 MB carrying 1,885 reply bubbles and 2,974 tool
// steps, which the chat view renders eagerly; that is an out-of-memory kill, not a slow
// screen (transcript-render-bounds).
//
// 512 KiB keeps a generous tail (tens of turns) while staying an ordinary parse and an
// ordinary allocation on a phone.
const transcriptByteBudget = 512 << 10

// transcriptForPane returns the pane's parsed chat history as a JSON array of
// turns for GET /api/transcript. It maps the pane → its resume record (agent +
// session id, captured by the hooks) → the agent's on-disk conversation log.
// A verified session without recorded messages returns []; unavailable identity
// or a source read failure is reported separately, never disguised as empty chat.
func transcriptForPane(id string, earlier int) ([]byte, server.TranscriptMeta, error) {
	return transcriptPaneRead(id, earlier, maxTranscriptTurns)
}

// The opt-in reader serves a small recent window. History requests resolve the
// exact pane/session and cursor policy without first parsing the latest window.
func transcriptWindowForPane(id string, earlier int, historyOnly bool) ([]byte, server.TranscriptMeta, error) {
	limit := 20
	if historyOnly {
		limit = 0
	}
	return transcriptPaneRead(id, earlier, limit)
}

func transcriptPaneRead(id string, earlier, limit int) ([]byte, server.TranscriptMeta, error) {
	return transcriptPaneReadFull(id, earlier, limit, "", false, true)
}

func transcriptPaneReadConditional(id string, earlier, limit int, ifNoneMatch string, includeContext bool) ([]byte, server.TranscriptMeta, error) {
	return transcriptPaneReadFull(id, earlier, limit, ifNoneMatch, includeContext, false)
}

func transcriptPaneReadFull(id string, earlier, limit int, ifNoneMatch string, includeContext, rawContext bool) ([]byte, server.TranscriptMeta, error) {
	empty := []byte("[]")
	var meta server.TranscriptMeta
	if tmux.Bin == "" || tmux.Display(id, "#{pane_id}") == "" {
		return empty, meta, nil
	}
	loc := tmux.Display(id, "#{session_name}:#{window_index}.#{pane_index}")
	if loc == "" {
		return empty, meta, nil
	}
	rec, recovered, associationErr := resume.ConversationRecord(loc)
	ok := associationErr == nil
	if a, bound := agentclient.ForPane(id); bound {
		rec, ok = resume.Record{Agent: a.Agent, SessionID: a.SessionID, HomeID: a.HomeID, Cwd: a.Cwd, TerminalClient: a.Client}, true
		recovered = false
	} else if ok && rec.Agent == "dsh" {
		return empty, meta, server.ErrConversationUnassociated
	}
	if !ok {
		return empty, meta, server.ErrConversationUnassociated
	}
	if liveKey := radar.AgentDriverKey(id); liveKey != "" && rec.Agent != "" && rec.Agent != liveKey {
		return empty, meta, server.ErrConversationUnassociated
	}
	return transcriptRecordReadFull(id, rec, recovered, earlier, limit, ifNoneMatch, includeContext, rawContext)
}

func transcriptRecordRead(id string, rec resume.Record, recovered bool, earlier, limit int) ([]byte, server.TranscriptMeta, error) {
	return transcriptRecordReadFull(id, rec, recovered, earlier, limit, "", false, true)
}

func transcriptRecordReadFull(id string, rec resume.Record, recovered bool, earlier, limit int, ifNoneMatch string, includeContext, rawContext bool) ([]byte, server.TranscriptMeta, error) {
	empty := []byte("[]")
	meta := server.TranscriptMeta{AssociationRecovered: recovered, ContextPrepared: !rawContext}
	meta.History = func(ctx context.Context, before string) ([]byte, server.TranscriptMeta, error) {
		sid := transcript.HistorySession(before)
		agent := rec.Agent
		if sid != rec.SessionID {
			allowed := false
			if id != "" && hqpane.Find() == id {
				current := rec.SessionID
				for n := 0; n < 64; n++ {
					previous, a := events.HQSessionPredecessorLink(current, time.Now().Unix())
					if previous == "" {
						break
					}
					if previous == sid {
						agent = a
						if agent == "" {
							agent = transcript.AgentForSession(sid)
						}
						allowed = agent != ""
						break
					}
					current = previous
				}
			}
			if !allowed {
				return nil, server.TranscriptMeta{}, transcript.ErrHistoryChanged
			}
		}
		return transcriptHistoryPage(ctx, agent, sid, before, func(ts []transcript.Turn) []transcript.Turn {
			ts = stampSenders(ts, id, time.Now().Unix())
			ts, _ = stampRelaySenders(ts, rec.HomeID)
			return ts
		})
	}
	if limit == 0 {
		return empty, meta, nil
	}
	// Read BEFORE the turns and report it even when there are none: a session cleared a
	// moment ago has an empty transcript, and that is exactly when the reader most needs
	// to be told why rather than shown a blank screen.
	meta.Reset, meta.ResetAt = transcript.SessionOrigin(rec.Agent, rec.SessionID)
	if meta.Reset != "" && rec.SessionID != "" {
		// A reset belongs to the new source even before it has any turns.
		sum := sha256.Sum256([]byte(rec.Agent + "\x00" + rec.HomeID + "\x00" + rec.SessionID))
		meta.ResetID = hex.EncodeToString(sum[:])
	}
	turns, err := transcript.Load(rec.Agent, rec.SessionID, limit)
	turns = append([]transcript.Turn(nil), turns...)
	if err != nil {
		return empty, meta, server.ErrConversationUnavailable
	}
	for i := range turns {
		turns[i].Agent = rec.Agent
		turns[i].SessionID = rec.SessionID
	}
	// Earlier sessions (hq-console-history): a `/clear` starts a new session id and a
	// new log, and the HQ health sensor journals which id replaced which. Walking that
	// chain backwards stitches the conversation the reader was actually having, oldest
	// first, with a break marked on the first turn of each later session. Only HQ's
	// sessions are chained; any other pane has nothing before its current log.
	now := time.Now().Unix()
	oldest := rec.SessionID
	if id != "" && hqpane.Find() == id {
		turns, oldest = stitchEarlier(turns, rec.SessionID, meta.Reset, meta.ResetAt, earlier, now)
		if predecessor, agent := events.HQSessionPredecessorLink(oldest, now); predecessor != "" {
			if agent == "" {
				agent = transcript.AgentForSession(predecessor)
			}
			meta.EarlierAvailable = agent != "" && transcript.LogPath(agent, predecessor) != ""
		}
	}
	if len(turns) == 0 {
		return empty, meta, nil
	}
	// The validator: WHICH logs, and how far they have grown. Both halves matter — a log
	// grows as the agent talks, and the session id changes when a pane rebinds (the
	// case that had a reader staring at five-hour-old history on 2026-08-18).
	senderRevision := ""
	if rec.Agent == "dsh" {
		by, revision := events.Sends.MessageSenders(rec.Agent, rec.HomeID, rec.SessionID)
		turns, senderRevision = stampMessageSenders(turns, by), revision
	}
	var relayRevision string
	turns, relayRevision = stampRelaySenders(turns, rec.HomeID)
	senderRevision += relayRevision
	baseEtag := ""
	if revision := transcript.LogRevision(rec.Agent, rec.SessionID); revision != "" {
		baseEtag = fmt.Sprintf("W/%q", fmt.Sprintf("profile-v6-window%d-%s-%s-%s-%s", limit, rec.SessionID, revision, oldest, senderRevision))
	}
	hasContext := turnsHaveContext(turns)
	cacheKey := fmt.Sprintf("pane:%s:%s:%d:%d:%t", id, rec.SessionID, limit, earlier, includeContext)
	if rawContext {
		meta.Etag = baseEtag
	} else {
		meta.Etag = contextETag(baseEtag, hasContext, includeContext)
		if dropped, ok := lookupTranscriptETagMeta(cacheKey, ifNoneMatch, meta.Etag); ok {
			meta.Dropped = dropped
			return nil, meta, nil
		}
	}
	// Who put each prompt there, for the ones gtmux delivered on someone else's behalf
	// (who-sent-this-turn). After the stitch, so an earlier session's turns are attributed
	// too; before the budget, so the budget measures turns as they are sent (the sender
	// adds bytes). A turn the budget then drops has still been looked up.
	if rec.Agent != "dsh" {
		turns = stampSenders(turns, id, now)
	}
	if !rawContext && hasContext && !includeContext {
		turns = stripTurnsContext(turns)
	}
	// The budget grows with the sessions asked for, else the stitched history would be
	// cut back to the newest turns and the earlier session never reach the reader.
	kept, dropped := turnsWithinBudget(turns, transcriptByteBudget*(1+min(earlier, 3)))
	if len(kept) > 0 {
		transcript.SetHistoryCursor(kept[0].Agent, kept[0].SessionID, kept)
		if kept[0].Ordinal > 0 {
			dropped = max(dropped, kept[0].Ordinal-1)
		}
	}
	if !rawContext {
		storeTranscriptETagMeta(cacheKey, meta.Etag, dropped)
	}
	b, err := json.Marshal(kept)
	if err != nil {
		return empty, meta, nil
	}
	meta.Dropped = dropped
	return b, meta, nil
}

// stitchEarlier prepends up to `earlier` previous sessions of the chain that ends at
// sessionID, marking the first turn of each later session with the break that began it.
// It returns the stitched turns and the oldest session id reached, so the caller can say
// whether one more exists. A hop whose log is unreadable ends the walk.
func stitchEarlier(turns []transcript.Turn, sessionID, reset string, resetAt int64, earlier int, now int64) ([]transcript.Turn, string) {
	oldest := sessionID
	for i := 0; i < earlier; i++ {
		pred, predAgent := events.HQSessionPredecessorLink(oldest, now)
		if pred == "" {
			break
		}
		if predAgent == "" {
			predAgent = transcript.AgentForSession(pred)
		}
		if predAgent == "" {
			break
		}
		prev, err := transcript.Load(predAgent, pred, maxTranscriptTurns)
		if err != nil || len(prev) == 0 {
			break
		}
		prev = slices.Clone(prev)
		for j := range prev {
			prev[j].Agent = predAgent
			prev[j].SessionID = pred
		}
		if len(turns) > 0 {
			turns = slices.Clone(turns)
			t := turns[0]
			t.Break = &transcript.SessionBreak{Kind: reset, At: resetAt}
			turns[0] = t
		}
		reset, resetAt = transcript.SessionOrigin(predAgent, pred)
		turns = append(prev, turns...)
		oldest = pred
	}
	return turns, oldest
}

// turnsWithinBudget keeps the NEWEST turns that fit `budget` bytes and reports how many
// older ones it dropped. Newest-first because the tail is what the reader opened chat to
// see; the earlier history is reachable in the terminal view and the log itself.
//
// It always keeps at least one turn: a single turn larger than the budget is still the
// turn the user is looking at, and serving nothing instead would turn a heavy screen into
// an empty one.
func turnsWithinBudget(turns []transcript.Turn, budget int) (kept []transcript.Turn, dropped int) {
	size := 0
	first := len(turns) // index of the oldest turn we keep
	for i := len(turns) - 1; i >= 0; i-- {
		b, err := json.Marshal(turns[i])
		if err != nil {
			break
		}
		// +1 for the comma/bracket overhead this turn adds to the array.
		if size+len(b)+1 > budget && first < len(turns) {
			break
		}
		size += len(b) + 1
		first = i
	}
	return turns[first:], first
}

// sendToPane types into a pane for POST /api/send (a WRITE). A non-empty key must
// be in the allowlist; otherwise the text is pasted (+ Enter when enter).
//
// The API stays FAST — it does not verify the LANDING the way the CLI's default send
// does — but for a text+Enter reply it does confirm the DRAFT before submitting:
// dispatch.PasteAndSubmit pastes, waits (bounded) for the full payload to render in
// the input box, THEN sends Enter. A blind paste-then-Enter raced the composer and
// submitted a multi-line reply truncated (or left an unterminated paste that ate the
// Enter). The pre-submit confirm removes that race without the CLI's post-submit
// verify budget, so the phone path stays fast (a healthy paste confirms in a frame).
func sendToPane(id, text, key string, enter bool, sendID string) error {
	_, err := sendToPaneWithReceipt(id, text, key, enter, sendID)
	return err
}

func sendToPaneWithReceipt(id, text, key string, enter bool, sendID string) (server.InputReceipt, error) {
	return sendToPaneWithMode(id, text, key, enter, sendID, "")
}

func sendToPaneWithMode(id, text, key string, enter bool, sendID, mode string) (server.InputReceipt, error) {
	return sendToPaneWithModeContext(context.Background(), id, text, key, enter, sendID, mode)
}

func sendToPaneWithModeContext(ctx context.Context, id, text, key string, enter bool, sendID, mode string) (server.InputReceipt, error) {
	if key == "" && enter && strings.HasPrefix(strings.TrimSpace(text), "/") {
		pane := tmux.Display(id, "#{pane_id}")
		if pane == "" {
			if _, ok := panecommands.ShouldRouteAsCommand(text, mode); ok {
				return server.InputReceipt{}, fmt.Errorf("pane not found")
			}
		} else {
			agentCmd, plain := resolvePaneAgent(pane)
			if !plain {
				cwd := strings.TrimSpace(tmux.Display(pane, "#{pane_current_path}"))
				if req, ok := panecommands.ShouldRouteAsAgentCommand(agentCmd, cwd, text, mode); ok {
					if slashLine, valid := panecommands.ResolveCommandLine(agentCmd, req); valid {
						rec, err := runSlashCommandForPaneContext(ctx, pane, agentCmd, slashLine, sendID, true)
						if err == nil {
							autoClearPaneReviewFlag(pane)
						}
						return rec, err
					}
				}
			}
		}
	}
	rec, err := sendToPaneWithReceiptCoreContext(ctx, id, text, key, enter, sendID)
	if err == nil {
		autoClearPaneReviewFlag(id)
	}
	return rec, err
}

func sendToPaneWithReceiptCoreContext(ctx context.Context, id, text, key string, enter bool, sendID string) (server.InputReceipt, error) {
	receipt := server.InputReceipt{State: "submitted", SendID: sendID}
	cacheKey := ""
	var inflight *inFlightPhoneSend
	if sendID != "" && text != "" && enter && key == "" {
		cacheKey = id + "\x00" + sendID
		cached, known, cur, owner := beginPhoneSend(cacheKey)
		if known {
			return cached, nil
		}
		if !owner {
			return waitInFlightPhoneSend(ctx, cur)
		}
		inflight = cur
		finished := false
		defer func() {
			if !finished {
				finishPhoneSend(cacheKey, inflight, server.InputReceipt{}, phoneSendFailure(dispatch.Result{Submission: dispatch.SubmissionUnknown}))
			}
		}()
		err := sendToPaneObservedFunc(id, text, key, enter, sendID, func(result dispatch.Result) {
			if result.State == dispatch.StateSubmitted {
				return
			}
			receipt.State = "queued"
			if result.Delivered || result.Delivery == "active-turn" || result.Delivery == "started-turn" {
				receipt.State = "accepted"
			}
		})
		finished = true
		if err != nil {
			finishPhoneSend(cacheKey, inflight, server.InputReceipt{}, err)
			return server.InputReceipt{}, err
		}
		finishPhoneSend(cacheKey, inflight, receipt, nil)
		return receipt, nil
	}
	err := sendToPaneObservedFunc(id, text, key, enter, sendID, func(result dispatch.Result) {
		if result.State == dispatch.StateSubmitted {
			return
		}
		receipt.State = "queued"
		if result.Delivered || result.Delivery == "active-turn" || result.Delivery == "started-turn" {
			receipt.State = "accepted"
		}
	})
	if err != nil {
		return server.InputReceipt{}, err
	}
	return receipt, nil
}

type phoneReceipt struct {
	receipt server.InputReceipt
	at      int64
}

type inFlightPhoneSend struct {
	done    chan struct{}
	receipt server.InputReceipt
	err     error
}

var (
	sendCacheMu            sync.Mutex
	phoneReceipts          = map[string]phoneReceipt{}
	phoneSending           = map[string]*inFlightPhoneSend{}
	sendToPaneObservedFunc = sendToPaneObserved
)

const sendCacheTTLSec = 5 * 60

func beginPhoneSend(key string) (receipt server.InputReceipt, known bool, inflight *inFlightPhoneSend, owner bool) {
	sendCacheMu.Lock()
	defer sendCacheMu.Unlock()
	if r, ok := phoneReceipts[key]; ok && time.Now().Unix()-r.at < sendCacheTTLSec {
		return r.receipt, true, nil, false
	}
	if cur, ok := phoneSending[key]; ok && cur != nil {
		return server.InputReceipt{}, false, cur, false
	}
	cur := &inFlightPhoneSend{done: make(chan struct{})}
	phoneSending[key] = cur
	return server.InputReceipt{}, false, cur, true
}

func waitInFlightPhoneSend(ctx context.Context, inflight *inFlightPhoneSend) (server.InputReceipt, error) {
	select {
	case <-inflight.done:
		return inflight.receipt, inflight.err
	default:
	}
	if ctx == nil {
		<-inflight.done
		return inflight.receipt, inflight.err
	}
	select {
	case <-inflight.done:
		return inflight.receipt, inflight.err
	case <-ctx.Done():
		return server.InputReceipt{}, ctx.Err()
	}
}

func finishPhoneSend(key string, inflight *inFlightPhoneSend, receipt server.InputReceipt, err error) {
	if inflight == nil {
		return
	}
	inflight.receipt = receipt
	inflight.err = err
	sendCacheMu.Lock()
	if err == nil {
		now := time.Now().Unix()
		phoneReceipts[key] = phoneReceipt{receipt: receipt, at: now}
		for k, r := range phoneReceipts {
			if now-r.at >= sendCacheTTLSec {
				delete(phoneReceipts, k)
			}
		}
	}
	if phoneSending[key] == inflight {
		delete(phoneSending, key)
	}
	sendCacheMu.Unlock()
	close(inflight.done)
}

func readPhoneReceipt(key string) (server.InputReceipt, bool) {
	sendCacheMu.Lock()
	defer sendCacheMu.Unlock()
	r, ok := phoneReceipts[key]
	return r.receipt, ok && time.Now().Unix()-r.at < sendCacheTTLSec
}

func lookupPhoneSendStatus(id, sendID string) (string, server.InputReceipt) {
	if id == "" || sendID == "" {
		return "unknown", server.InputReceipt{SendID: sendID}
	}
	candidates := []string{id}
	if pane := tmux.Display(id, "#{pane_id}"); pane != "" && pane != id {
		candidates = append(candidates, pane)
	}
	sendCacheMu.Lock()
	defer sendCacheMu.Unlock()
	now := time.Now().Unix()
	inFlight := false
	for _, c := range candidates {
		for _, key := range []string{c + "\x00" + sendID, c + "\x00cmd\x00" + sendID} {
			if r, ok := phoneReceipts[key]; ok && now-r.at < sendCacheTTLSec {
				rec := r.receipt
				if rec.SendID == "" {
					rec.SendID = sendID
				}
				return "confirmed", rec
			}
			if phoneSending[key] != nil {
				inFlight = true
			}
		}
	}
	if inFlight {
		return "in_flight", server.InputReceipt{SendID: sendID}
	}
	return "unknown", server.InputReceipt{SendID: sendID}
}
func rememberPhoneReceipt(key string, receipt server.InputReceipt) {
	sendCacheMu.Lock()
	defer sendCacheMu.Unlock()
	now := time.Now().Unix()
	phoneReceipts[key] = phoneReceipt{receipt: receipt, at: now}
	for k, r := range phoneReceipts {
		if now-r.at >= sendCacheTTLSec {
			delete(phoneReceipts, k)
		}
	}
}

func sendToPaneObserved(id, text, key string, enter bool, sendID string, observe func(dispatch.Result)) error {
	pane := tmux.Display(id, "#{pane_id}")
	if pane == "" {
		return fmt.Errorf("pane not found")
	}
	if key != "" && !terminalkeys.Legacy(key) {
		return fmt.Errorf("key not allowed")
	}
	// A pane in copy/view-mode swallows input as mode-nav commands; drop out first so
	// the phone's key/text actually reaches the agent (matches the CLI send path).
	_ = tmux.ExitCopyMode(id)
	if key != "" {
		if !allowedSendKeys[key] {
			return fmt.Errorf("key not allowed")
		}
		return tmux.SendKey(id, key)
	}
	if text != "" && enter {
		// Resolve an alias to the same pane ID used by the durable native index.
		id = pane
		// FAST ECHO. The phone send returns as soon as the keystrokes LAND
		// (paste→confirm→submit via PasteAndSubmit); it does NOT block on the post-submit
		// verify loop. Routing this through the verified `Deliver` regressed /api/send: the
		// response — which carries the input echo — waited for the receipt/screen
		// confirmation, so the typed text appeared only on the next poll cycle. That
		// blocking verify is redundant now that #659 fixed hook-equipped detection: the
		// pre-submit paste guard (with #659/#672's correct per-agent composer detection)
		// confirms the full draft reliably, and the agent's own submit still lands on the
		// event stream for anyone who wants it. IDEMPOTENCY (A) is preserved — a retry with
		// a sendID that already landed is a no-op — and MarkAwaited still arms the done-wake.
		// Resolve the agent from the pane's PROCESS SUBTREE, not pane_current_command
		// (Claude renames its process to its version, so the foreground command misses
		// "claude" — see radar.AgentDriverKey); the paste guard uses it to select the
		// per-agent composer signatures. Fall back to the foreground command if the
		// subtree yields nothing.
		agentCmd, plain := resolvePaneAgent(id)
		if plain {
			// PLAIN TERMINAL (a bare-shell pane from the pane browser): no agent input
			// box exists, and the box-confirm pipeline false-fails on stale box borders
			// in the pane's scrollback (see plainsend.go). Type + Enter directly; the
			// shell's echo in the response snapshot is the confirmation. No MarkAwaited
			// — there is no agent whose completion could be awaited.
			if err := agentclient.TerminalFallbackError(id, sendID); err != nil {
				return phoneSendFailure(dispatch.InputFailureResult(err, 0))
			}
			if err := typePlain(id, text); err != nil {
				return phoneSendFailure(dispatch.InputFailureResult(err, 0))
			}
			return nil
		}
		opts := phoneDeliverOpts(id, agentCmd, sendID, dispatch.LoadTuning())
		result := dispatch.PasteAndSubmitResult(sendDispatchIO(id, agentCmd), opts, text)
		if !result.Submitted() {
			return phoneSendFailure(result)
		}
		if observe != nil {
			observe(result)
		}
		now := time.Now().Unix()
		recordPhoneDelivery(result, id, text, now)
		if actor := diag.Caller(); actor == "hq" || strings.HasPrefix(actor, "agent:") {
			events.AuditSend(id, string(result.State), text, now)
		}
		dispatch.MarkAwaited(id)
		return nil
	}
	if text != "" {
		// A SINGLE-LINE send with no submit is a KEYSTROKE, not a paste. An agent's
		// numbered menu (Claude's "❯ 1. Yes …") commits on the digit KEYPRESS; a
		// bracketed paste of "1" is inserted as literal text and never selects the option
		// — the "tapping a number in the approval card does nothing" regression, from when
		// text delivery switched to the paste buffer. Only MULTI-LINE text needs the paste
		// buffer (bracketed, so its newlines don't submit line-by-line).
		if keystrokeText(text) {
			if err := tmux.SendText(id, text, false); err != nil { // send-keys -l
				return err
			}
		} else if err := tmux.Paste(id, text); err != nil {
			return err
		}
	}
	if enter {
		return tmux.SendKey(id, "Enter")
	}
	return nil
}

// keystrokeText reports whether text should be delivered as literal KEYSTROKES
// (`send-keys -l`) rather than the bracketed paste buffer: a non-empty SINGLE line.
// Keystrokes are what an agent's numbered menu commits on (a bracketed paste of a
// digit selects nothing); the paste buffer is only needed for MULTI-LINE text, so its
// newlines don't reach the TUI as bare Returns that submit each line separately.
func keystrokeText(text string) bool {
	return text != "" && !strings.Contains(text, "\n")
}

// paneCommandsForPane discovers the built-in controls, interactive TUI commands,
// custom command files, and SKILL.md skills scoped to a pane's agent and cwd.
func paneCommandsForPane(id string) (panecommands.Catalog, error) {
	pane := tmux.Display(id, "#{pane_id}")
	if pane == "" {
		return panecommands.Catalog{}, fmt.Errorf("pane not found")
	}
	agentCmd, plain := resolvePaneAgent(pane)
	if plain {
		agentCmd = ""
	}
	cwd := strings.TrimSpace(tmux.Display(pane, "#{pane_current_path}"))
	return panecommands.Discover(agentCmd, cwd), nil
}

// runPaneCommand executes a structured command or multi-skill invocation for a pane.
func runPaneCommand(req panecommands.CommandRequest) (server.InputReceipt, error) {
	return runPaneCommandContext(context.Background(), req)
}

func runPaneCommandContext(ctx context.Context, req panecommands.CommandRequest) (rec server.InputReceipt, err error) {
	pane := tmux.Display(req.ID, "#{pane_id}")
	if pane == "" {
		return server.InputReceipt{}, fmt.Errorf("pane not found")
	}
	defer func() {
		if err == nil {
			autoClearPaneReviewFlag(pane)
		}
	}()
	agentCmd, plain := resolvePaneAgent(pane)
	if strings.EqualFold(req.Kind, "skill") {
		text, useKeystroke := panecommands.ComposeSkillInvocation(agentCmd, req.Skills, req.Prompt)
		if text == "" {
			return server.InputReceipt{}, fmt.Errorf("nothing to send")
		}
		if useKeystroke && !plain {
			return runSlashCommandForPaneContext(ctx, pane, agentCmd, text, req.SendID, false)
		}
		return sendToPaneWithReceiptCoreContext(ctx, pane, text, "", true, req.SendID)
	}
	slashLine, ok := panecommands.ResolveCommandLine(agentCmd, req)
	if !ok {
		return server.InputReceipt{}, fmt.Errorf("invalid command")
	}
	if plain {
		before := tmux.CaptureFullColor(pane)
		if err := typePlain(pane, slashLine); err != nil {
			return server.InputReceipt{}, phoneSendFailure(dispatch.InputFailureResult(err, 0))
		}
		time.Sleep(150 * time.Millisecond)
		after := tmux.CaptureFullColor(pane)
		return server.InputReceipt{
			State:   "submitted",
			SendID:  req.SendID,
			Command: slashLine,
			Output:  extractCommandOutput(before, after, slashLine),
		}, nil
	}
	return runSlashCommandForPaneContext(ctx, pane, agentCmd, slashLine, req.SendID, true)
}

func recordPhoneDelivery(result dispatch.Result, id, text string, now int64) {
	if result.Delivered {
		dispatch.MarkDelivered(id, text, now)
	}
}

type slashCommandIO struct {
	hold         func() string
	boxEmpty     func() bool
	exitCopyMode func() error
	sendKeys     func(text string) error
	enter        func() error
	captureColor func() string
	sleep        func(time.Duration)
}

// runSlashCommand executes a TUI slash command via literal keystrokes (never
// native user-prompt wrapping or bracketed paste) after confirming an empty
// composer. If a TUI autocomplete popup consumes the first Enter while leaving
// the exact slash line in the composer, one bounded follow-up Enter submits it.
func runSlashCommand(io slashCommandIO, slashLine string) dispatch.Result {
	if io.exitCopyMode != nil {
		if err := io.exitCopyMode(); err != nil {
			return dispatch.InputFailureResult(err, 0)
		}
	}
	if io.boxEmpty == nil || !io.boxEmpty() || (io.hold != nil && io.hold() != "") {
		return dispatch.Result{
			State:       dispatch.StateRefusedDraft,
			Submission:  dispatch.SubmissionNotSubmitted,
			FailureCode: dispatch.InputDraftPresent,
			Evidence:    "input box holds unsubmitted text",
		}
	}
	if err := io.sendKeys(slashLine); err != nil {
		return dispatch.InputFailureResult(err, 0)
	}
	if io.sleep != nil {
		io.sleep(80 * time.Millisecond)
	}
	guard := dispatch.IO{CaptureColor: io.captureColor, Hold: io.hold, Sleep: func() {
		if io.sleep != nil {
			io.sleep(80 * time.Millisecond)
		}
	}}
	if !dispatch.StableCommand(guard, slashLine) {
		return dispatch.Result{State: dispatch.StateRefusedDraft, Submission: dispatch.SubmissionNotSubmitted, FailureCode: dispatch.InputDraftPresent, Evidence: "command changed or composer unavailable before Enter"}
	}
	if err := io.enter(); err != nil {
		return dispatch.InputFailureResult(err, 1)
	}
	attempts := 1
	if io.captureColor != nil {
		if io.sleep != nil {
			io.sleep(120 * time.Millisecond)
		}
		if dispatch.StableCommand(guard, slashLine) {
			if err := io.enter(); err != nil {
				return dispatch.InputFailureResult(err, 2)
			}
			attempts = 2
		}
	}
	return dispatch.Result{State: dispatch.StateSubmitted, Attempts: attempts}
}

func runSlashCommandForPaneContext(ctx context.Context, pane, agentCmd, slashLine, sendID string, captureReceipt bool) (server.InputReceipt, error) {
	cacheKey := ""
	var inflight *inFlightPhoneSend
	finished := false
	if sendID != "" {
		cacheKey = pane + "\x00cmd\x00" + sendID
		cached, known, cur, owner := beginPhoneSend(cacheKey)
		if known {
			return cached, nil
		}
		if !owner {
			return waitInFlightPhoneSend(ctx, cur)
		}
		inflight = cur
		defer func() {
			if !finished {
				finishPhoneSend(cacheKey, inflight, server.InputReceipt{}, phoneSendFailure(dispatch.Result{Submission: dispatch.SubmissionUnknown}))
			}
		}()
	}
	isDSH := panecommands.NormalizeAgent(agentCmd) == "dsh"
	captureColor := func() string {
		raw := tmux.CaptureFullColor(pane)
		if isDSH {
			return agentclient.NormalizeFrame(raw, true)
		}
		return raw
	}
	var before string
	if captureReceipt {
		before = captureColor()
	}
	stamp := tmux.PaneGeneration(pane)
	command := tmux.Display(pane, "#{pane_current_command}")
	res := runSlashCommand(slashCommandIO{
		hold: func() string {
			if ctx.Err() != nil || stamp == "" || command == "" || tmux.InMode(pane) || tmux.PaneGeneration(pane) != stamp || tmux.Display(pane, "#{pane_current_command}") != command {
				return "terminal target changed"
			}
			return ""
		},
		boxEmpty: func() bool {
			return dispatch.BoxEmpty(dispatch.IO{
				CaptureColor: captureColor,
				InMode:       func() bool { return tmux.InMode(pane) },
				Sleep:        func() { time.Sleep(120 * time.Millisecond) },
			})
		},
		exitCopyMode: func() error { return tmux.ExitCopyMode(pane) },
		sendKeys:     func(text string) error { return tmux.SendText(pane, text, false) },
		enter:        func() error { return tmux.SendKey(pane, "Enter") },
		captureColor: captureColor,
		sleep:        time.Sleep,
	}, slashLine)
	if !res.Submitted() {
		err := phoneSendFailure(res)
		if inflight != nil {
			finished = true
			finishPhoneSend(cacheKey, inflight, server.InputReceipt{}, err)
		}
		return server.InputReceipt{}, err
	}
	receipt := server.InputReceipt{State: "submitted", SendID: sendID}
	if captureReceipt {
		receipt.Command = slashLine
		time.Sleep(180 * time.Millisecond)
		receipt.Output = extractCommandOutput(before, captureColor(), slashLine)
	}
	if inflight != nil {
		finished = true
		finishPhoneSend(cacheKey, inflight, receipt, nil)
	}
	return receipt, nil
}

func stripCmdANSI(s string) string {
	if !strings.ContainsRune(s, '\x1b') {
		return s
	}
	return ansi.StripDroppingFaint(s)
}

func trimCommandBoxBorders(line string) string {
	t := strings.TrimSpace(line)
	for _, b := range []string{"│", "┃"} {
		if strings.HasPrefix(t, b) {
			t = strings.TrimSpace(strings.TrimPrefix(t, b))
			break
		}
	}
	for _, b := range []string{"│", "┃"} {
		if strings.HasSuffix(t, b) {
			t = strings.TrimSpace(strings.TrimSuffix(t, b))
			break
		}
	}
	return t
}

func isAntigravityModeChrome(inner string) bool {
	s := strings.Join(strings.Fields(inner), " ")
	if s == "" {
		return false
	}
	promptBody := s
	hasPrompt := false
	for _, p := range []string{"> ", "❯ ", "› "} {
		if strings.HasPrefix(promptBody, p) {
			promptBody = strings.TrimSpace(strings.TrimPrefix(promptBody, p))
			hasPrompt = true
			break
		}
	}
	lowerPrompt := strings.ToLower(promptBody)
	if hasPrompt {
		for _, prefix := range []string{
			"auto mode:",
			"plan mode:",
			"safe mode:",
			"accept-edits mode:",
			"best-of-n mode:",
		} {
			if strings.HasPrefix(lowerPrompt, prefix) {
				return true
			}
		}
	}
	for _, prefix := range []string{
		"auto mode: edits & safe commands auto-approved",
		"accept-edits mode: file edits auto-approved",
		"plan mode: research & plan only",
		"safe mode:",
		"best-of-n mode: parallel arms",
	} {
		if strings.HasPrefix(strings.ToLower(s), prefix) {
			return true
		}
	}
	return false
}

func isCommandChromeLine(line string) bool {
	t := strings.TrimSpace(line)
	if t == "" {
		return true
	}
	inner := trimCommandBoxBorders(t)
	if inner == "" {
		return true
	}
	// Bare prompt glyphs with no command text (including inside boxed composers).
	if inner == ">" || inner == "❯" || inner == "›" || inner == "$" || inner == "%" {
		return true
	}
	if isAntigravityModeChrome(inner) {
		return true
	}
	// Pure horizontal rules / box borders.
	allRule := true
	for _, r := range t {
		switch r {
		case '─', '━', '═', '┄', '┈', '╌', '—', '-', '=', '_', ' ', '╭', '╮', '╰', '╯', '│', '┃', '┌', '┐', '└', '┘', '┏', '┓', '┗', '┛', '┼', '╋', '┬', '┳', '┴', '┻', '├', '┣', '┤', '┫':
		default:
			allRule = false
		}
		if !allRule {
			break
		}
	}
	if allRule {
		return true
	}
	lower := strings.ToLower(inner)
	if strings.Contains(lower, "? for shortcuts") || strings.Contains(lower, "shift+tab to cycle") {
		return true
	}
	return false
}

func normalizeCommandEchoLine(line string) string {
	t := trimCommandBoxBorders(line)
	for _, p := range []string{"> ", "❯ ", "› ", "$ ", "% "} {
		if strings.HasPrefix(t, p) {
			t = strings.TrimSpace(strings.TrimPrefix(t, p))
			break
		}
	}
	return strings.Join(strings.Fields(t), " ")
}

func stripCommandTreePrefix(line string) string {
	t := strings.TrimSpace(line)
	for _, p := range []string{"└ ", "╰ ", "⎿ ", "├ ", "│ ", "└", "╰", "⎿"} {
		if strings.HasPrefix(t, p) {
			return strings.TrimSpace(strings.TrimPrefix(t, p))
		}
	}
	return t
}

func cleanPaneCommandLines(raw string) []string {
	plain := stripCmdANSI(strings.ReplaceAll(raw, "\r\n", "\n"))
	plain = strings.ReplaceAll(plain, "\r", "\n")
	rawLines := strings.Split(plain, "\n")
	out := make([]string, 0, len(rawLines))
	for _, ln := range rawLines {
		t := strings.TrimSpace(ln)
		if isCommandChromeLine(t) {
			continue
		}
		out = append(out, t)
	}
	return out
}

// extractCommandOutput extracts bounded, human-readable output produced by a
// slash command by diffing pre-command and post-command pane captures.
func extractCommandOutput(before, after, slashLine string) string {
	beforeLines := cleanPaneCommandLines(before)
	afterLines := cleanPaneCommandLines(after)
	if len(afterLines) == 0 {
		return ""
	}
	normSlash := strings.Join(strings.Fields(strings.TrimSpace(slashLine)), " ")
	cmdHead := normSlash
	if sp := strings.IndexByte(cmdHead, ' '); sp > 0 {
		cmdHead = cmdHead[:sp]
	}

	// Narrow to the delta after the longest matching prefix and before any
	// unchanged trailing footer (e.g. persistent status bar), or after the
	// trailing anchor of beforeLines when scrollback shifted lines upward.
	start := 0
	for start < len(beforeLines) && start < len(afterLines) && beforeLines[start] == afterLines[start] {
		start++
	}
	bEnd, aEnd := len(beforeLines), len(afterLines)
	for bEnd > start && aEnd > start && beforeLines[bEnd-1] == afterLines[aEnd-1] {
		bEnd--
		aEnd--
	}
	anchored := start > 0
	if start == 0 && bEnd > 0 {
		anchor := beforeLines[bEnd-1]
		for i := aEnd - 1; i >= 0; i-- {
			if afterLines[i] == anchor {
				start = i + 1
				anchored = true
				break
			}
		}
	}
	delta := afterLines[start:aEnd]
	if len(delta) == 0 {
		return ""
	}

	// If the echoed slash command appears inside delta, collect lines after it.
	cmdIdx := -1
	for i := len(delta) - 1; i >= 0; i-- {
		norm := normalizeCommandEchoLine(delta[i])
		if norm == normSlash || (cmdHead != "" && (norm == cmdHead || strings.HasPrefix(norm, cmdHead+" "))) {
			cmdIdx = i
			break
		}
	}
	if cmdIdx >= 0 {
		delta = delta[cmdIdx+1:]
	} else if len(beforeLines) == 0 || !anchored {
		// Without a pre-command baseline or a matched anchor, avoid returning
		// unrelated ancient scrollback when the command echo is absent.
		return ""
	}
	if len(delta) == 0 {
		return ""
	}

	const (
		maxLines = 6
		maxRunes = 600
	)
	collected := make([]string, 0, maxLines)
	totalRunes := 0
	for _, ln := range delta {
		cleaned := stripCommandTreePrefix(ln)
		if cleaned == "" {
			continue
		}
		if len(collected) >= maxLines {
			break
		}
		r := []rune(cleaned)
		if totalRunes+len(r) > maxRunes {
			rem := maxRunes - totalRunes
			if rem > 1 {
				collected = append(collected, string(r[:rem-1])+"…")
			}
			break
		}
		collected = append(collected, cleaned)
		totalRunes += len(r)
	}
	return strings.Join(collected, "\n")
}

// saveUpload writes an uploaded file under ~/.local/share/gtmux/uploads with a
// random prefix (no collisions / overwrites) and returns its path, so the phone
// can hand a photo/file to an agent running as the same OS user.
func saveUpload(name string, data []byte) (string, error) {
	safe := sanitizeFilename(name)
	if safe == "" {
		safe = "upload"
	}
	path := filepath.Join(uploadsDir(), randToken()[:8]+"-"+safe)
	if err := state.WritePrivateFile(path, data); err != nil {
		return "", err
	}
	return state.UploadReference(path), nil
}

// sanitizeFilename keeps just the base name with a conservative charset, so an
// uploaded name can't escape the uploads dir or inject anything.
func sanitizeFilename(name string) string {
	name = filepath.Base(name)
	var b strings.Builder
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9',
			r == '.', r == '-', r == '_':
			b.WriteRune(r)
		default:
			b.WriteRune('_')
		}
	}
	out := strings.TrimLeft(b.String(), ".") // no leading dots
	if len(out) > 80 {
		out = out[len(out)-80:]
	}
	return out
}

// agentIconPNG prefers the embedded identity PNG, then falls back to the configured
// image path or an installed .app's icon via sips (cached by app mtime), or nil.
func agentIconPNG(name string) []byte {
	// Prefer the COMMITTED, embedded icon (agents keyed by the registry key) — the
	// out-of-box source that ships in the binary, so mobile/web show an agent's icon
	// with no installed app and no drop-in. Falls back to the installed-app icon / a
	// direct path when no committed icon exists (see CLAUDE.md §6).
	// Spelled EITHER WAY. `name` is usually a display label ("Codex"), because that is
	// what a radar row carries — but a caller that only knows the identity has the
	// registry KEY ("codex"), and the key is the identity's source of truth. The phone's
	// usage sheet is exactly that caller: an agent with a plan but no live session never
	// reaches a radar row, so it had only the key, asked with it, and got a 404 — Codex
	// showed the neutral monogram beside a plan it had read fine (2026-09-10).
	if b := assets.AgentIcon(name); b != nil {
		return b
	}
	if b := assets.AgentIcon(agents.KeyForLabel(name)); b != nil {
		return b
	}
	hint := radar.IconFor(name, radar.LoadProfiles())
	if hint == "" {
		return nil
	}
	if !strings.HasSuffix(hint, ".app") {
		b, _ := os.ReadFile(hint) // a direct image path
		return b
	}
	cacheDir := filepath.Join(state.CacheDir(), "icon-cache")
	_ = state.MkdirAll(cacheDir, 0o755)
	cache := filepath.Join(cacheDir, sanitizeFilename(name)+"-"+strconv.FormatInt(radar.FileMtime(hint), 10)+".png")
	if b, err := os.ReadFile(cache); err == nil {
		return b
	}
	icns := appIcns(hint)
	if icns == "" {
		return nil
	}
	if exec.Command("sips", "-s", "format", "png", "-Z", "64", icns, "--out", cache).Run() != nil {
		return nil
	}
	b, _ := os.ReadFile(cache)
	return b
}

// appIcns finds a .app's .icns icon (CFBundleIconFile, else the first *.icns).
func appIcns(app string) string {
	res := filepath.Join(app, "Contents", "Resources")
	if out, err := exec.Command("defaults", "read", filepath.Join(app, "Contents", "Info"), "CFBundleIconFile").Output(); err == nil {
		name := strings.TrimSpace(string(out))
		if name != "" {
			if !strings.HasSuffix(name, ".icns") {
				name += ".icns"
			}
			if p := filepath.Join(res, name); fileExists(p) {
				return p
			}
		}
	}
	if m, _ := filepath.Glob(filepath.Join(res, "*.icns")); len(m) > 0 {
		return m[0]
	}
	return ""
}

// printServeBanner tells the user where to point the phone and the token to use.
//
// The token and a pairing link are credentials: either one gets a device full control
// of this host. A person running `gtmux serve` in a terminal needs to see them, so they
// print there. Anywhere else, which in practice means the LaunchAgent writing to
// ~/.local/share/gtmux/serve.log, they do not: that file collected the token on every
// restart (398 copies on the machine it was found on) and a fresh pairing code with
// each one, readable by every account on the Mac.
func printServeBanner(w io.Writer, bind string, port int, token, pairCode string, toTerminal bool) {
	say := func(en, zh string) { fmt.Fprintln(w, i18n.Tr(en, zh)) }
	say("gtmux serve: remote access to this host's gtmux; the token can also type into panes (keep this behind a VPN/tunnel)",
		"gtmux serve：这台计算机的 gtmux 远程入口，token 也能往 pane 里输入（请放在 VPN/隧道之后）")
	if toTerminal {
		fmt.Fprintf(w, "  token: %s\n", token)
	} else {
		say("  token: kept out of this log (it is in ~/.config/gtmux/serve-token unless you passed --token)",
			"  token：不写进日志（在 ~/.config/gtmux/serve-token 里，除非你启动时用 --token 指定了）")
	}
	hosts := reachableHosts(bind)
	for _, host := range hosts {
		fmt.Fprintf(w, "  http://%s/api/agents\n", net.JoinHostPort(host, strconv.Itoa(port)))
	}
	// Browser: open the web UI on another computer. The pairing link carries a
	// short-lived single-use code (NOT the master token) that pairs an owner device.
	say("  open in a browser (pair it first; a paired owner can watch and type):", "  在浏览器里打开（先配对；配好的 owner 能看也能输入）：")
	for _, host := range hosts {
		fmt.Fprintf(w, "    http://%s/\n", net.JoinHostPort(host, strconv.Itoa(port)))
	}
	if pairCode != "" && len(hosts) > 0 {
		base := net.JoinHostPort(hosts[0], strconv.Itoa(port))
		say("  one-time pairing link (expires in 5 min, so open it promptly):",
			"  一次性配对链接（5 分钟内有效，请尽快打开）：")
		fmt.Fprintf(w, "    http://%s/#c=%s\n", base, pairCode)
	} else if !toTerminal {
		say("  pair a device: gtmux pair, or the menu bar's Pair a device",
			"  配对设备：gtmux pair，或菜单栏里的「配对新设备」")
	}
	say("  test: curl -H \"Authorization: Bearer <token>\" <url>",
		"  自测：curl -H \"Authorization: Bearer <token>\" <url>")
}

// stdoutIsTerminal reports whether serve is printing to a person rather than a file.
func stdoutIsTerminal() bool {
	fi, err := os.Stdout.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}

// privatizeStdio narrows stdout and stderr to their owner when they are plain files.
// launchd creates a LaunchAgent's log with the default umask, 0644, and the
// directories above it are 0755, so any account on the Mac could read everything
// serve ever wrote there, the token included. Changing the mode of the open file
// also covers a log that already exists, and whatever it already holds.
func privatizeStdio() {
	for _, f := range []*os.File{os.Stdout, os.Stderr} {
		if fi, err := f.Stat(); err == nil && fi.Mode().IsRegular() {
			_ = f.Chmod(0o600)
		}
	}
}

// reachableHosts lists candidate hosts to advertise. A specific --bind is
// returned as-is; a wildcard bind expands to the non-loopback IPv4 interface
// addresses (the intranet/VPN IPs the phone routes to).
func reachableHosts(bind string) []string {
	if bind != "" && bind != "0.0.0.0" && bind != "::" {
		return []string{bind}
	}
	var hosts []string
	addrs, _ := net.InterfaceAddrs()
	for _, a := range addrs {
		if ipnet, ok := a.(*net.IPNet); ok && !ipnet.IP.IsLoopback() && ipnet.IP.To4() != nil {
			hosts = append(hosts, ipnet.IP.String())
		}
	}
	if len(hosts) == 0 {
		hosts = []string{"localhost"}
	}
	return hosts
}

// hasPendingAsk reports whether this pane's AGENT asked something and is waiting on the
// answer. It is what gates the approval card's choices (server.Deps.HasPendingAsk).
//
// The waiting marker alone does NOT answer that question, which is the bug this exists to
// prevent: gtmux's own slow tick writes the same marker for a dispatch it infers from the
// SCREEN is stuck (kinds `startup` / `draft`). On 2026-08-10 one such false inference
// opened the options endpoint on a pane whose agent had asked nothing, and its numbered
// prose findings were served to the phone as a five-choice approval card. The marker's
// KIND is what distinguishes the two, so read the kind and ask hook.IsAskKind.
//
// Named (not an inline closure) so the wiring itself is testable — "which predicate is
// actually wired here" is the thing that regressed.
func hasPendingAsk(id string) bool {
	if state.Exists(state.WaitingPath(id)) {
		return hook.IsAskKind(state.ReadMarker(state.WaitingPath(id)))
	}
	return radar.PaneHasScreenAsk(id)
}

// phoneDeliverOpts are the delivery options for a phone send (POST /api/send). Its
// sendID makes it idempotent, so the re-send interlock is waived (Force); the DRAFT
// guard never is. A send from another device lands in a pane whose owner may be typing,
// and a paste appends: delivering would submit their half-written line with the phone's
// text. DeliverOpts maps the operator's --force onto both, and this path used it with
// force = (sendID != ""), so since #734 every phone send carried ClobberDraft and skipped
// the guard (found reading the code, 2026-10-06; CLAUDE.md and the agent-dispatch spec
// both say the phone stays protected).
func phoneDeliverOpts(pane, agentCmd, sendID string, tune dispatch.Tuning) dispatch.Opts {
	opts := dispatchbridge.DeliverOpts(pane, agentCmd, sendID != "", tune)
	opts.DeliveryID = sendID
	opts.DirectUserInput = true
	opts.ClobberDraft = false
	return opts
}

// serveStarted is when this serve process started, for the phone's server details.
var serveStarted = time.Now().Unix()

// hostJSON is GET /api/host: the machine (hostinfo.Info) plus this gtmux's version and
// how long serve has run.
type hostJSON struct {
	hostinfo.Info
	GtmuxVersion string `json:"gtmux_version"`
	ServeStarted int64  `json:"serve_started"`
	ServerID     string `json:"server_id,omitempty"`
}

func serveHostInfo() any {
	return serveHostInfoWithID(resolveServerID())
}

func serveHostInfoWithID(serverID string) any {
	return hostJSON{Info: hostinfo.Get(tmux.Bin), GtmuxVersion: Version, ServeStarted: serveStarted, ServerID: serverID}
}

// serveAgentStatuses is the SSE loop's lean agent snapshot. Like /api/agents it is taken
// with or without a tmux server: a native session (an agent outside tmux, sensed by its
// hooks) exists without one, and returning nothing when tmux was down hid it from the
// stream (%12, 2026-10-06). With no server the radar scans no panes, and its orphan-marker
// sweep does not run on an empty scan.
func serveAgentStatuses() []server.AgentStatus {
	return agentStatusesFromPanes(radar.RefreshAgentsSnapshotWith(serveReviewSampler.observe))
}

// serveCachedAgentStatuses reads the 1.5s-cached radar snapshot so fan-out callers
// (such as APNs alert suppression across N paired devices) do not trigger 1+N full
// tmux/transcript scans on one completion event.
func serveCachedAgentStatuses() []server.AgentStatus {
	return agentStatusesFromPanes(radar.CachedAgents())
}

func agentStatusesFromPanes(panes []radar.Pane) []server.AgentStatus {
	out := make([]server.AgentStatus, 0, len(panes))
	for _, p := range panes {
		revision := int64(0)
		if p.Follow != nil {
			revision = p.Follow.Revision
		}
		var bgSig string
		if len(p.BgItems) > 0 {
			var b strings.Builder
			for _, it := range p.BgItems {
				b.WriteString(it.Kind)
				b.WriteByte('|')
				b.WriteString(it.Label)
				b.WriteByte('|')
				b.WriteString(it.Detail)
				b.WriteByte('\n')
			}
			bgSig = b.String()
		}
		out = append(out, server.AgentStatus{
			FollowRevision: revision, PaneID: p.PaneID, Agent: p.Agent, Loc: p.Loc, Task: p.Task, Status: p.Status,
			Bg: p.Bg, BgCount: p.BgCount, BgText: p.BgText, BgSig: bgSig,
			EndReason: p.EndReason, Errored: p.Errored, ErrorText: p.ErrorText, Confirmed: p.Confirmed, CompletionID: p.CompletionID, CompletedAt: p.CompletedAt, Instance: p.Instance,
			Since: p.Since, Role: p.Role(), SessionID: p.NativeSessionID(), HomeID: p.NativeHomeID(), Client: p.DesktopClient(), StatusOnly: p.StatusOnlyDesktop(), Notify: p.DesktopNotifications(),
			NeedsReview: p.NeedsReview, ReviewSource: p.ReviewSource, ReviewAt: p.ReviewAt,
		})
	}
	return out
}

// Explicit owner-only history selection. The caller must first try the ordinary
// reader and opt into this weaker, visibly read-only association. It never grants
// current-session or input authority, nor stitches an unconfirmed HQ chain.
func transcriptObservedForPane(id string, earlier, limit int) ([]byte, server.TranscriptMeta, error) {
	loc := tmux.Display(id, "#{session_name}:#{window_index}.#{pane_index}")
	if liveKey := radar.AgentDriverKey(id); liveKey != "" && liveKey != "codex" {
		return nil, server.TranscriptMeta{}, server.ErrConversationUnassociated
	}
	views := observedConversationViews(transcript.NewCodexPathScope(), map[string]string{id: loc}, time.Now().Unix())
	view, ok := views[id]
	if !ok || loc == "" {
		return nil, server.TranscriptMeta{}, server.ErrConversationUnassociated
	}
	b, meta, err := transcriptRecordRead("", resume.Record{Agent: "codex", SessionID: view.SessionID, HomeID: view.HomeID}, false, 0, limit)
	meta.AssociationReadOnly = true
	meta.Etag = fmt.Sprintf("W/%q", fmt.Sprintf("observed-v1-%x", sha256.Sum256([]byte(view.HomeID+"\x00"+view.SessionID+"\x00"+meta.Etag))))
	history := meta.History
	meta.History = func(ctx context.Context, before string) ([]byte, server.TranscriptMeta, error) {
		b, m, e := history(ctx, before)
		m.AssociationReadOnly = true
		return b, m, e
	}
	return b, meta, err
}

var observedConversationViews = resume.ObservedCodexConversations
