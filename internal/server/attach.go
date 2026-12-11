package server

import (
	"crypto/subtle"
	"net/http"
	"os"
	"os/exec"
	"sync"
	"sync/atomic"
	"time"

	"github.com/creack/pty"
	"github.com/gorilla/websocket"

	"github.com/chenchaoyi/gtmux/internal/connect"
	"github.com/chenchaoyi/gtmux/internal/diag"
)

// attachCursorInterval paces the OpCursor sampler — fast enough to reconcile a
// prediction quickly, slow enough that a `display-message` per tick is negligible.
const attachCursorInterval = 120 * time.Millisecond

var (
	attachPingInterval     = 20 * time.Second
	attachPongWait         = 45 * time.Second
	attachWriteWait        = 10 * time.Second
	attachIdleCursorWindow = 2 * time.Second
	attachMaxReadBytes     = int64(64 << 10)
)

// GuestAttachRefused is the refusal a share link gets from /api/attach; see handleAttach.
const GuestAttachRefused = "forbidden: a share link cannot open a terminal: it would show the whole tmux session, not only the shared panes. Open the link in a browser instead."

// attachRecheckInterval is how often an open terminal re-checks the caller's token, so a
// revoked caller's session ends within it rather than whenever the caller detaches.
var attachRecheckInterval = 2 * time.Second

// attachNoticeWait bounds the "access revoked" notice: how long it may wait for the
// output pump's write lock, and then how long its own write may take.
var attachNoticeWait = 500 * time.Millisecond

// attachUpgrader upgrades /api/attach to a WebSocket. The bearer token (checked by
// auth() before we get here) is the security boundary, so Origin is not gated.
var attachUpgrader = websocket.Upgrader{
	ReadBufferSize:  32 * 1024,
	WriteBufferSize: 32 * 1024,
	CheckOrigin:     func(*http.Request) bool { return true },
}

// handleAttach bridges a tmux pane's PTY to a WebSocket (the `gtmux attach` client), for
// the owner and paired devices only. The pane→tmux-client command is injected
// (AttachCommand) so this stays decoupled from tmux.
func (s *Server) handleAttach(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	if id == "" {
		writeJSON(w, http.StatusBadRequest, errBody("missing id"))
		return
	}
	// A share link cannot open a terminal. The bridge runs a tmux CLIENT attached to the
	// pane's session, and a link grants panes, not sessions. Reproduced on an isolated
	// serve (2026-10-06): a link granted one pane received its window's other, unshared
	// pane on the first frame; and a link that may type pressed the tmux prefix, opened
	// the command prompt and switched the client to another session, whose output then
	// streamed. The old gate checked the requested pane and dropped a view-only guest's
	// input, which bounded neither. Until the bridge can carry one pane alone, a guest has
	// the browser and phone views, which are scoped per pane.
	if callerScope(r.Context()) == scopeGuest {
		writeJSON(w, http.StatusForbidden, errBody(GuestAttachRefused))
		return
	}
	if s.deps.AttachCommand == nil {
		writeJSON(w, http.StatusServiceUnavailable, errBody("attach not configured"))
		return
	}
	argv, ok := s.deps.AttachCommand(id)
	if !ok || len(argv) == 0 {
		writeJSON(w, http.StatusNotFound, errBody("pane not found"))
		return
	}
	pingInterval := attachPingInterval
	pongWait := attachPongWait
	writeWait := attachWriteWait
	idleCursorWindow := attachIdleCursorWindow
	maxReadBytes := attachMaxReadBytes
	recheckInterval := attachRecheckInterval
	noticeWait := attachNoticeWait

	conn, err := attachUpgrader.Upgrade(w, r, nil)
	if err != nil {
		return // Upgrade already wrote the error
	}
	defer conn.Close()
	conn.SetReadLimit(maxReadBytes)
	_ = conn.SetReadDeadline(time.Now().Add(pongWait))
	conn.SetPongHandler(func(string) error {
		_ = conn.SetReadDeadline(time.Now().Add(pongWait))
		return nil
	})

	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Env = attachEnv(resolveTerm(r.URL.Query().Get("term")))
	ptmx, err := pty.Start(cmd)
	if err != nil {
		s.recordAccessOutcome(r, "attach_open", http.StatusSwitchingProtocols, 0, diag.Failed)
		lg.Act("act.attach", actorOf(r.Context()), id, diag.Failed, "a remote terminal session could not start", "error", err)
		_ = conn.WriteMessage(websocket.BinaryMessage, connect.Encode(connect.OpOutput, []byte("\r\n[gtmux] attach failed: "+err.Error()+"\r\n")))
		return
	}
	// end stops the session from whichever side gives out first: the WebSocket, the tmux
	// client, its PTY. Closing the PTY alone did not: on macOS a read blocked on a quiet
	// terminal is not woken by it, so a revoked session with nothing to print stayed open
	// with its notice sent (%12's re-verification, 2026-10-06), and a client that dropped
	// off a quiet pane left its handler and tmux client behind. Ending the tmux client
	// closes the terminal's other side, and the read returns. Killing it only detaches:
	// the session lives on.
	var endOnce sync.Once
	stop := make(chan struct{}) // closed by end: releases a pump waiting on a PAUSE
	end := func() {
		endOnce.Do(func() {
			close(stop)
			_ = conn.Close()
			if cmd.Process != nil {
				_ = cmd.Process.Kill()
			}
			_ = ptmx.Close()
		})
	}
	// exited closes once the tmux client has ended and been reaped. It is reaped the
	// moment it ends, paused or not: a paused session whose program ended used to keep it
	// as a zombie, and stay open, until the client resumed or left (%12, 2026-10-06).
	// Its end ends the session: the pump sends what it holds and drains the terminal,
	// then stops. On macOS, a program may remain in the exiting state while its final
	// PTY output is unread (measured; other systems not checked); such a program waits
	// like any program with held output.
	exited := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(exited)
	}()
	defer func() {
		end()
		<-exited
	}()
	// Who opened a terminal on this Mac, into which pane, and for how long.
	opened := time.Now()
	s.recordAccess(r, "attach_open", http.StatusSwitchingProtocols, 0)
	defer func() { s.recordAccess(r, "attach_close", http.StatusOK, time.Since(opened)) }()
	lg.Act("act.attach", actorOf(r.Context()), id, diag.OK, "a remote terminal session opened",
		"via", via(r))
	defer func() {
		lg.Info("attach.closed", "a remote terminal session ended", "pane", id,
			"actor", actorOf(r.Context()), "seconds", int(time.Since(opened).Seconds()))
	}()

	done := make(chan struct{})
	// gorilla/websocket forbids concurrent writes, and the cursor sampler below writes
	// alongside the output pump. Output takes the lock normally; the sampler only
	// TryLocks, so a cursor frame can NEVER delay or block the PTY stream.
	var wmu sync.Mutex

	// flow is the client's PAUSE/RESUME, per connection (remote-terminal-client: the
	// bridge honors them).
	flow := newFlowGate()
	var lastActivityNano atomic.Int64
	lastActivityNano.Store(time.Now().UnixNano())

	// PTY → WS: read raw pane bytes and send OUTPUT frames. WriteMessage is
	// synchronous, so a slow client backpressures this read (TCP → pty → tmux),
	// bounding memory without an explicit queue. Ends when the pty closes (detach/exit).
	// A PAUSE is honored at both ends of a read: no read starts while paused, and bytes
	// a read already returned are held (at most one buffer) until RESUME rather than
	// sent. Whether a frame may start is decided under wmu, so a PAUSE read while the
	// pump waited for the lock (the cursor sampler holds it) still holds the frame; it
	// used to be sent once the lock came free (%12, 2026-10-06). A frame already being
	// written when PAUSE arrives completes. The waits never hold wmu, and end()
	// releases them. Once the program has ended (exited), the pause no longer holds
	// anything: what was read is sent, the terminal is drained, and the session ends.
	go func() {
		defer close(done)
		buf := make([]byte, 32*1024)
		for {
			if !flow.wait(stop, exited) {
				return
			}
			n, err := ptmx.Read(buf)
			if n > 0 {
				lastActivityNano.Store(time.Now().UnixNano())
				for {
					if !flow.wait(stop, exited) {
						return
					}
					wmu.Lock()
					if !flow.paused() || isClosed(exited) {
						break // the frame starts, with the lock held
					}
					wmu.Unlock() // paused while we waited for the lock: wait again
				}
				_ = conn.SetWriteDeadline(time.Now().Add(writeWait))
				werr := conn.WriteMessage(websocket.BinaryMessage, connect.Encode(connect.OpOutput, buf[:n]))
				wmu.Unlock()
				if werr != nil {
					return
				}
			}
			if err != nil {
				return
			}
		}
	}()

	var bg sync.WaitGroup

	// WebSocket keepalive: promptly detect silently dropped peers on quiet panes so
	// the server-side PTY and tmux client are reaped instead of leaking indefinitely.
	bg.Add(1)
	go func() {
		defer bg.Done()
		t := time.NewTicker(pingInterval)
		defer t.Stop()
		for {
			select {
			case <-done:
				return
			case <-t.C:
				wmu.Lock()
				_ = conn.SetWriteDeadline(time.Now().Add(writeWait))
				werr := conn.WriteMessage(websocket.PingMessage, nil)
				wmu.Unlock()
				if werr != nil {
					end()
					return
				}
			}
		}
	}()

	// Cursor sampler → WS (attach-predictive-echo): stream the pane's tmux cursor +
	// alt-screen flag so the client has the AUTHORITATIVE cursor without emulating a
	// terminal. Coalesced (sent only when it changed), gated when paused or idle, and
	// TryLock'd (skipped whenever the output pump is mid-write) — a dropped sample is
	// harmless, the next tick carries it. Opt-out via ?predict=0 skips it entirely.
	if s.deps.AttachCursor != nil && r.URL.Query().Get("predict") != "0" {
		bg.Add(1)
		go func() {
			defer bg.Done()
			t := time.NewTicker(attachCursorInterval)
			defer t.Stop()
			var last connect.Cursor
			var have bool
			for {
				select {
				case <-done:
					return
				case <-t.C:
					if flow.paused() || time.Now().UnixNano()-lastActivityNano.Load() > int64(idleCursorWindow) {
						continue
					}
					x, y, alt, ok := s.deps.AttachCursor(id)
					if !ok {
						continue
					}
					c := connect.Cursor{X: x, Y: y, Alt: alt}
					if have && c == last {
						continue // unchanged → don't spend a frame
					}
					if !wmu.TryLock() {
						continue // output is writing; never queue behind it
					}
					if flow.paused() { // checked under the lock, as the pump does
						wmu.Unlock()
						continue // the client asked for nothing more until RESUME
					}
					_ = conn.SetWriteDeadline(time.Now().Add(writeWait))
					werr := conn.WriteMessage(websocket.BinaryMessage, connect.EncodeCursor(x, y, alt))
					wmu.Unlock()
					if werr != nil {
						return
					}
					last, have = c, true
				}
			}
		}()
	}

	// Revoking a device or a share link ends its open terminal too. auth() checks the
	// token once, before the upgrade: measured on an isolated serve (2026-10-06), a
	// revoked link's and a revoked device's sessions both kept streaming the pane, while
	// any new request with the same token was already refused. The serve's own token
	// does not change while it runs, so only enrolled tokens are re-checked.
	if tok := bearerToken(r); tok != "" && s.deps.Enroll != nil &&
		subtle.ConstantTimeCompare([]byte(tok), []byte(s.cfg.Token)) != 1 {
		bg.Add(1)
		go func() {
			defer bg.Done()
			t := time.NewTicker(recheckInterval)
			defer t.Stop()
			for {
				select {
				case <-done:
					return
				case <-t.C:
					if _, ok := s.deps.Enroll.TokenScope(tok); ok {
						continue
					}
					lg.Act("act.attach", actorOf(r.Context()), id, diag.OK, "a remote terminal session was closed: its access was revoked")
					// The notice is best effort and bounded. The output pump holds wmu
					// for a whole write, and a client that stops reading keeps that
					// write open (TCP backpressure), so waiting for the lock kept a
					// revoked session open for as long as its client stalled (%12's
					// reproduction, 2026-10-06). The session ends whether or not the
					// notice was written: closing the connection is what releases a
					// stuck write.
					if tryLockFor(&wmu, noticeWait) {
						_ = conn.SetWriteDeadline(time.Now().Add(noticeWait))
						_ = conn.WriteMessage(websocket.BinaryMessage, connect.Encode(connect.OpOutput, []byte("\r\n[gtmux] access revoked\r\n")))
						wmu.Unlock()
					}
					end()
					return
				}
			}
		}()
	}

	// WS → PTY: input + resize. Runs in its own goroutine so input (e.g. Ctrl-C) is
	// never blocked behind output backpressure.
	bg.Add(1)
	go func() {
		defer bg.Done()
		for {
			mt, data, err := conn.ReadMessage()
			if err != nil {
				end()
				return
			}
			_ = conn.SetReadDeadline(time.Now().Add(pongWait))
			if mt != websocket.BinaryMessage {
				continue
			}
			op, payload, ok := connect.Decode(data)
			if !ok {
				continue
			}
			switch op {
			case connect.OpInput:
				lastActivityNano.Store(time.Now().UnixNano())
				_, _ = ptmx.Write(payload)
			case connect.OpResize:
				lastActivityNano.Store(time.Now().UnixNano())
				if cols, rows, ok := connect.DecodeResize(payload); ok {
					_ = pty.Setsize(ptmx, &pty.Winsize{Rows: uint16(rows), Cols: uint16(cols)})
				}
			case connect.OpPause:
				// Flow control, not input: any caller may pause its own stream.
				flow.pause()
			case connect.OpResume:
				lastActivityNano.Store(time.Now().UnixNano())
				flow.resume()
			}
		}
	}()

	<-done
	end()
	bg.Wait()
}

// flowGate is one attach connection's PAUSE/RESUME state. Repeated frames are
// idempotent, and a RESUME without a PAUSE does nothing.
type flowGate struct {
	mu   sync.Mutex
	open chan struct{} // closed while the stream may flow; replaced by a PAUSE
}

func newFlowGate() *flowGate {
	g := &flowGate{open: make(chan struct{})}
	close(g.open)
	return g
}

func (g *flowGate) pause() {
	g.mu.Lock()
	defer g.mu.Unlock()
	select {
	case <-g.open:
		g.open = make(chan struct{})
	default: // already paused
	}
}

func (g *flowGate) resume() {
	g.mu.Lock()
	defer g.mu.Unlock()
	select {
	case <-g.open: // already flowing
	default:
		close(g.open)
	}
}

func (g *flowGate) paused() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	select {
	case <-g.open:
		return false
	default:
		return true
	}
}

// wait returns true once the stream may flow or the program has ended (exited), and
// false when stop closes first.
func (g *flowGate) wait(stop, exited <-chan struct{}) bool {
	g.mu.Lock()
	open := g.open
	g.mu.Unlock()
	select {
	case <-open:
		return true
	case <-exited:
		return true
	case <-stop:
		return false
	}
}

// isClosed reports whether ch has been closed, without waiting.
func isClosed(ch <-chan struct{}) bool {
	select {
	case <-ch:
		return true
	default:
		return false
	}
}

// tryLockFor takes mu if it comes free within d, and reports whether it did.
func tryLockFor(mu *sync.Mutex, d time.Duration) bool {
	deadline := time.Now().Add(d)
	for !mu.TryLock() {
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(5 * time.Millisecond)
	}
	return true
}

// resolveTerm picks the TERM for the tmux client spawned in the PTY. Prefer the
// CLIENT's own $TERM (sent by `gtmux attach`) so the user's real terminal is honored
// (truecolor, Ghostty/kitty features, …) — but ONLY when the remote has terminfo for
// it, else tmux dies with "terminal does not support clear". Fall back to a
// widely-supported terminfo otherwise. The serve's launchd env has no TERM at all.
func resolveTerm(clientTerm string) string {
	clientTerm = sanitizeTerm(clientTerm)
	if clientTerm != "" && termExists(clientTerm) {
		return clientTerm
	}
	return "xterm-256color"
}

// termExists reports whether the remote has a terminfo entry for term (via infocmp).
func termExists(term string) bool {
	return exec.Command("infocmp", "--", term).Run() == nil
}

// sanitizeTerm keeps only terminfo-name-safe characters — a client-supplied TERM
// becomes an env var of a spawned process, so never let arbitrary bytes through.
func sanitizeTerm(s string) string {
	if s == "" || len(s) > 64 || s[0] == '-' {
		return ""
	}
	for _, r := range s {
		if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') ||
			r == '-' || r == '.' || r == '+' || r == '_') {
			return ""
		}
	}
	return s
}

// attachEnv is the environment for the tmux client spawned in the PTY: the resolved
// TERM, plus a UTF-8 locale. The serve's launchd env has NO locale, so without this
// (and `-u` on the tmux command) CJK / wide chars render as placeholder dashes instead
// of the actual glyphs. Matches the internal/tmux UTF-8 fix used for the radar.
func attachEnv(term string) []string {
	return append(os.Environ(), "TERM="+term, "LANG=en_US.UTF-8", "LC_CTYPE=en_US.UTF-8")
}
