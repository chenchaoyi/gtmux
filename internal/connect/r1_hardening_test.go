package connect

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestR1H004_RemotesLockingBoundedDecodeAndAltURLValidation(t *testing.T) {
	t.Run("concurrent_rmw_mutations_preserve_all_records", func(t *testing.T) {
		t.Setenv("HOME", t.TempDir())
		const n = 16
		var wg sync.WaitGroup
		errCh := make(chan error, n)
		for i := 0; i < n; i++ {
			wg.Add(1)
			go func(idx int) {
				defer wg.Done()
				base := fmt.Sprintf("https://host-%02d.example.test", idx)
				tok := fmt.Sprintf("tok-%02d", idx)
				if _, err := SaveRemote(base, tok, fmt.Sprintf("Host %02d", idx), []string{fmt.Sprintf("https://alt-%02d.example.test", idx)}); err != nil {
					errCh <- err
					return
				}
				if err := SaveRemoteAddresses(base, []string{fmt.Sprintf("https://alt2-%02d.example.test", idx)}); err != nil {
					errCh <- err
				}
			}(i)
		}
		wg.Wait()
		close(errCh)
		for err := range errCh {
			t.Fatalf("concurrent remote mutation failed: %v", err)
		}
		list := ListRemotes()
		if len(list) != n {
			t.Fatalf("ListRemotes count = %d, want %d (lost update detected)", len(list), n)
		}
	})

	t.Run("alt_url_validation_rejects_http_and_loopback", func(t *testing.T) {
		t.Setenv("HOME", t.TempDir())
		bad := []string{
			"",
			"http://remote.example.test/p1",
			"https://localhost/p1",
			"https://sub.localhost/p1",
			"https://127.0.0.1/p1",
			"https://127.0.0.2:8443/p1",
			"https://[::1]/p1",
			"https://0.0.0.0/p1",
			"https://user:pass@remote.example.test/p1",
			"https:///no-host",
			"ftp://remote.example.test/p1",
		}
		for _, u := range bad {
			if _, ok := ValidRemoteAltURL(u); ok {
				t.Fatalf("ValidRemoteAltURL(%q) = true, want false", u)
			}
		}
		good := "https://la.gtmux.example.test/p35047/"
		clean, ok := ValidRemoteAltURL(good)
		if !ok || clean != "https://la.gtmux.example.test/p35047" {
			t.Fatalf("ValidRemoteAltURL(%q) = (%q, %v)", good, clean, ok)
		}

		entry, err := SaveRemote("https://primary.example.test/p1", "tok-1", "Primary", append(bad, good))
		if err != nil {
			t.Fatalf("SaveRemote: %v", err)
		}
		if len(entry.Alts) != 1 || entry.Alts[0] != "https://la.gtmux.example.test/p35047" {
			t.Fatalf("saved Alts = %v, want only valid https non-loopback URL", entry.Alts)
		}

		// Even if an unsafe alt was written to remotes.json manually, FindMoved refuses to probe it.
		var probed atomic.Bool
		localSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			probed.Store(true)
			_, _ = w.Write([]byte(`{"all":true}`))
		}))
		defer localSrv.Close()
		if err := saveRemotes(map[string]Remote{
			"https://primary.example.test/p1": {ID: "primary", Name: "Primary", Token: "tok-1", Alts: []string{localSrv.URL}},
		}); err != nil {
			t.Fatalf("saveRemotes: %v", err)
		}
		if got := FindMoved(context.Background(), "https://primary.example.test/p1", "tok-1"); got != "" {
			t.Fatalf("FindMoved returned unsafe alt %q", got)
		}
		if probed.Load() {
			t.Fatal("FindMoved probed a disallowed loopback http:// alt")
		}
	})

	t.Run("client_and_enroll_bound_upstream_json_to_2MiB", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"token":"tok","serverName":"`))
			chunk := bytes.Repeat([]byte("a"), 64*1024)
			for i := 0; i < 40; i++ {
				_, _ = w.Write(chunk)
			}
			_, _ = w.Write([]byte(`"}`))
		}))
		defer srv.Close()

		c := NewClient(srv.URL, "tok")
		if _, err := c.Share(context.Background()); err == nil {
			t.Fatal("Client.Share accepted >2 MiB JSON body")
		}
		if _, err := RedeemEnrollCodeFull(context.Background(), srv.URL, "code", "dev"); err == nil {
			t.Fatal("RedeemEnrollCodeFull accepted >2 MiB JSON body")
		}
	})
}

func TestR1H005_AttachClientReadDeadlineAndPingKeepalive(t *testing.T) {
	prevPing, prevPong, prevWrite := attachClientPingInterval, attachClientPongWait, attachClientWriteWait
	attachClientPingInterval = 40 * time.Millisecond
	attachClientPongWait = 120 * time.Millisecond
	attachClientWriteWait = 500 * time.Millisecond
	t.Cleanup(func() {
		attachClientPingInterval = prevPing
		attachClientPongWait = prevPong
		attachClientWriteWait = prevWrite
	})

	var sawPing atomic.Int32
	blockServer := make(chan struct{})
	defer close(blockServer)

	upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		// Intercept client ping without replying with pong to simulate a blackholed tunnel.
		conn.SetPingHandler(func(string) error {
			sawPing.Add(1)
			return nil
		})
		go func() {
			for {
				if _, _, err := conn.ReadMessage(); err != nil {
					return
				}
			}
		}()
		<-blockServer
	}))
	defer srv.Close()

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http")
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial ws: %v", err)
	}
	defer conn.Close()

	started := time.Now()
	err = runAttachSession(conn, nil, &bytes.Buffer{}, true, false, false)
	elapsed := time.Since(started)
	if err == nil {
		t.Fatal("expected timeout error from silent WebSocket peer, got nil")
	}
	if elapsed > 2*time.Second {
		t.Fatalf("attach client took too long to time out: %v", elapsed)
	}
	if sawPing.Load() < 1 {
		t.Fatalf("expected at least 1 keepalive ping sent, got %d", sawPing.Load())
	}
}
