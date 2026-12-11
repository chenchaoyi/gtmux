package connect

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/gorilla/websocket"
	"golang.org/x/term"
)

// detachKey is a local force-detach: Ctrl-] (0x1D, telnet's escape) — rare in normal
// use. The CLEAN detach is tmux's own `<prefix> d`, which exits the server-side client
// and closes the stream; Ctrl-] is the escape hatch for a stuck link.
const detachKey = 0x1D

var (
	attachClientPingInterval = 20 * time.Second
	attachClientPongWait     = 45 * time.Second
	attachClientWriteWait    = 10 * time.Second
)

// wsURL rewrites an http(s) base into a ws(s) /api/attach URL for a pane id. It carries
// the local terminal's $TERM so the remote tmux client can honor it (the server uses it
// only if the remote has terminfo for it, else a safe fallback).
func wsURL(base, paneID string) string {
	u := base
	if strings.HasPrefix(u, "https://") {
		u = "wss://" + strings.TrimPrefix(u, "https://")
	} else if strings.HasPrefix(u, "http://") {
		u = "ws://" + strings.TrimPrefix(u, "http://")
	}
	return strings.TrimRight(u, "/") + "/api/attach?id=" + url.QueryEscape(paneID) +
		"&term=" + url.QueryEscape(os.Getenv("TERM"))
}

func attachWSURL(base, paneID string, predict bool) string {
	if predict {
		return wsURL(base, paneID) + "&predict=1"
	}
	return wsURL(base, paneID) + "&predict=0"
}

// RunAttach opens the attach WebSocket and passes the local terminal through to the
// remote pane: raw mode, stdin→INPUT (unless readOnly), OUTPUT→stdout, SIGWINCH→RESIZE.
// It ALWAYS restores the terminal on exit (normal detach, error, or signal).
func RunAttach(base, token, paneID string, readOnly, predict bool) error {
	if !term.IsTerminal(int(os.Stdin.Fd())) {
		return fmt.Errorf("gtmux attach needs an interactive terminal")
	}
	conn, resp, err := websocket.DefaultDialer.Dial(attachWSURL(base, paneID, predict), http.Header{
		"Authorization": {"Bearer " + token},
	})
	if err != nil {
		if resp != nil {
			// Say the serve's reason, not just its status: a share link is refused for a
			// reason the reader can act on (open it in a browser), and "HTTP 403" said none.
			if why := refusalReason(resp); why != "" {
				return fmt.Errorf("attach refused (HTTP %d): %s", resp.StatusCode, why)
			}
			return fmt.Errorf("attach refused (HTTP %d)", resp.StatusCode)
		}
		return fmt.Errorf("can't reach the server: %w", err)
	}
	defer conn.Close()
	conn.SetReadLimit(1 << 20)

	// Raw mode — and restore it no matter how we exit.
	fd := int(os.Stdin.Fd())
	oldState, err := term.MakeRaw(fd)
	if err != nil {
		return fmt.Errorf("raw mode: %w", err)
	}
	restore := func() { _ = term.Restore(fd, oldState) }
	defer restore()

	err = runAttachSession(conn, os.Stdin, os.Stdout, readOnly, predict, true)
	restore()
	// Best-effort clean close so the server tears the tmux client down promptly.
	_ = conn.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""), time.Now().Add(time.Second))
	return err
}

func runAttachSession(conn *websocket.Conn, in io.Reader, out io.Writer, readOnly, predict, watchSignals bool) error {
	pingInterval := attachClientPingInterval
	pongWait := attachClientPongWait
	writeWait := attachClientWriteWait

	// gorilla/websocket forbids concurrent writes, and multiple goroutines send frames:
	// the input pump, the SIGWINCH resizer, and the ping keepalive ticker. Every frame
	// write is serialized by wsMu.
	var wsMu sync.Mutex
	sendFrame := func(b []byte) error {
		wsMu.Lock()
		defer wsMu.Unlock()
		_ = conn.SetWriteDeadline(time.Now().Add(writeWait))
		return conn.WriteMessage(websocket.BinaryMessage, b)
	}

	refreshReadDeadline := func() {
		if pongWait > 0 {
			_ = conn.SetReadDeadline(time.Now().Add(pongWait))
		}
	}
	refreshReadDeadline()
	conn.SetPongHandler(func(string) error {
		refreshReadDeadline()
		return nil
	})
	conn.SetPingHandler(func(appData string) error {
		refreshReadDeadline()
		wsMu.Lock()
		defer wsMu.Unlock()
		_ = conn.SetWriteDeadline(time.Now().Add(writeWait))
		return conn.WriteMessage(websocket.PongMessage, []byte(appData))
	})

	stop := make(chan struct{})
	defer close(stop)

	if watchSignals {
		// Tell the server our current size, then keep it in step on SIGWINCH.
		sendSize(sendFrame)
		winch := make(chan os.Signal, 1)
		signal.Notify(winch, syscall.SIGWINCH)
		defer signal.Stop(winch)
		go func() {
			for {
				select {
				case <-stop:
					return
				case <-winch:
					sendSize(sendFrame)
				}
			}
		}()
	}

	done := make(chan error, 3)

	// Client-side WebSocket keepalive: promptly detect silently dropped tunnels so
	// the terminal restores cleanly instead of hanging indefinitely.
	if pingInterval > 0 {
		go func() {
			t := time.NewTicker(pingInterval)
			defer t.Stop()
			for {
				select {
				case <-stop:
					return
				case <-t.C:
					wsMu.Lock()
					_ = conn.SetWriteDeadline(time.Now().Add(writeWait))
					werr := conn.WriteMessage(websocket.PingMessage, nil)
					wsMu.Unlock()
					if werr != nil {
						done <- werr
						return
					}
				}
			}
		}()
	}

	// Predictive local echo (attach-predictive-echo). Disabled unless --predict, in which
	// case it draws unconfirmed keystrokes and erases them before authoritative output.
	// BOTH goroutines write to the terminal now (input draws predictions, output writes
	// the real bytes), so every write is serialized by outMu.
	pred := NewPredictor(predict)
	var outMu sync.Mutex
	writeOut := func(b []byte) error {
		if len(b) == 0 {
			return nil
		}
		outMu.Lock()
		_, err := out.Write(b)
		outMu.Unlock()
		return err
	}

	// OUTPUT → stdout (raw). Ends when the pane detaches/exits (WS close) or deadline expires.
	go func() {
		for {
			mt, data, err := conn.ReadMessage()
			if err != nil {
				if websocket.IsCloseError(err, websocket.CloseNormalClosure, websocket.CloseGoingAway) {
					done <- nil
				} else if ne, ok := err.(interface{ Timeout() bool }); ok && ne.Timeout() {
					done <- fmt.Errorf("remote connection timed out: %w", err)
				} else {
					done <- nil // clean end (server closed / detached)
				}
				return
			}
			refreshReadDeadline()
			if mt != websocket.BinaryMessage {
				continue
			}
			op, payload, ok := Decode(data)
			if !ok {
				continue
			}
			switch op {
			case OpOutput:
				// The server screen is authoritative: erase any outstanding predictions
				// FIRST, then write the real bytes onto the clean line.
				outMu.Lock()
				_, werr := out.Write(append(pred.OnOutput(), payload...))
				outMu.Unlock()
				if werr != nil {
					done <- werr
					return
				}
			case OpCursor:
				// The authoritative cursor: re-arms the epoch, carries the alt-screen flag,
				// and closes the round-trip measurement that gates prediction.
				if c, cok := DecodeCursor(payload); cok {
					pred.OnCursor(c)
				}
			}
		}
	}()

	// stdin → INPUT. A read-only attach never sends. Ctrl-] force-detaches locally.
	if in != nil {
		go func() {
			buf := make([]byte, 4096)
			for {
				n, err := in.Read(buf)
				if n > 0 {
					if i := indexByte(buf[:n], detachKey); i >= 0 {
						done <- nil // local detach
						return
					}
					if !readOnly {
						if werr := sendFrame(Encode(OpInput, buf[:n])); werr != nil {
							done <- werr
							return
						}
						// The raw key is already on its way — prediction only paints locally.
						if werr := writeOut(pred.OnInput(buf[:n])); werr != nil {
							done <- werr
							return
						}
					}
				}
				if err != nil {
					if err != io.EOF {
						done <- err
					} else {
						done <- nil
					}
					return
				}
			}
		}()
	}

	return <-done
}

// sendSize sends the current terminal size as a RESIZE frame (best-effort). It takes the
// serialized sender rather than the raw conn so a resize can never race the input pump.
func sendSize(send func([]byte) error) {
	if w, h, err := term.GetSize(int(os.Stdout.Fd())); err == nil && w > 0 && h > 0 {
		_ = send(EncodeResize(w, h))
	}
}

func indexByte(b []byte, c byte) int {
	for i, x := range b {
		if x == c {
			return i
		}
	}
	return -1
}

// refusalReason reads the serve's {"error": "..."} from a refused upgrade, if it sent one.
func refusalReason(resp *http.Response) string {
	if resp == nil || resp.Body == nil {
		return ""
	}
	var body struct {
		Error string `json:"error"`
	}
	if json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&body) != nil {
		return ""
	}
	return strings.TrimPrefix(body.Error, "forbidden: ")
}
