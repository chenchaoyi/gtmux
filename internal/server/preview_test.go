package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func newTestPreviewServer(t *testing.T) (*Server, *httptest.Server, *EnrollManager, string, string) {
	t.Helper()
	enroll := NewEnrollManager(nil, nil)
	code := enroll.Mint()
	dev, ok := enroll.Redeem(code, "iPhone")
	if !ok {
		t.Fatal("failed to redeem owner device")
	}
	guest := enroll.MintGuest("alice", []string{"%1"}, nil, time.Now().Add(time.Hour).Unix())

	srv := New(Config{Token: "master-token"}, Deps{
		Enroll: enroll,
		AgentsJSON: func() ([]byte, error) {
			return []byte(`[{"pane_id":"%1","agent":"claude"}]`), nil
		},
	})
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	return srv, ts, enroll, dev.Token, guest.Token
}

func TestPreviewSessionCreationSecurityAndValidation(t *testing.T) {
	_, ts, _, ownerTok, guestTok := newTestPreviewServer(t)

	// Local upstream dev server
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, "hello dev")
	}))
	defer upstream.Close()
	upURL, _ := url.Parse(upstream.URL)
	tsURL, _ := url.Parse(ts.URL)

	postSession := func(token, rawURL string) *http.Response {
		t.Helper()
		payload, _ := json.Marshal(map[string]string{"url": rawURL})
		req, err := http.NewRequest(http.MethodPost, ts.URL+"/api/preview/sessions", bytes.NewReader(payload))
		if err != nil {
			t.Fatal(err)
		}
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return resp
	}

	// 1. Unauthenticated -> 401
	resp := postSession("", upstream.URL+"/")
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unauthenticated status = %d, want 401", resp.StatusCode)
	}

	// 2. Guest share link -> 403
	resp = postSession(guestTok, upstream.URL+"/")
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("guest status = %d, want 403", resp.StatusCode)
	}

	// 3. Invalid / non-loopback / SSRF / self-port -> 400
	badURLs := []string{
		"",
		"https://127.0.0.1:4321/",
		"http://192.168.1.10:3000/",
		"http://169.254.169.254:80/latest/meta-data",
		"http://example.com:80/",
		"http://localhost.evil.test:3000/",
		"http://user:pass@127.0.0.1:4321/",
		"http://127.0.0.1/",
		"http://localhost/",
		"http://127.0.0.1:0/",
		"http://127.0.0.1:99999/",
		"http://127.0.0.1:" + tsURL.Port() + "/api/health",
		"http://localhost:" + tsURL.Port() + "/",
	}
	for _, u := range badURLs {
		r := postSession(ownerTok, u)
		r.Body.Close()
		if r.StatusCode != http.StatusBadRequest {
			t.Fatalf("bad URL %q status = %d, want 400", u, r.StatusCode)
		}
	}

	// 4. Unreachable closed loopback port -> 502 with code=unreachable
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	closedPort := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	resp = postSession(ownerTok, fmt.Sprintf("http://127.0.0.1:%d/app", closedPort))
	var unreachBody map[string]string
	_ = json.NewDecoder(resp.Body).Decode(&unreachBody)
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadGateway || unreachBody["code"] != "unreachable" {
		t.Fatalf("unreachable status=%d body=%v, want 502 code=unreachable", resp.StatusCode, unreachBody)
	}

	// 5. Valid owner request -> 200 with session metadata
	resp = postSession(ownerTok, fmt.Sprintf("http://127.0.0.1:%s/writing/post?draft=1", upURL.Port()))
	var okBody struct {
		ID        string `json:"id"`
		Target    string `json:"target"`
		Path      string `json:"path"`
		EntryURL  string `json:"entry_url"`
		ExpiresAt int64  `json:"expires_at"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&okBody)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("valid status = %d, want 200", resp.StatusCode)
	}
	if len(okBody.ID) != 64 || okBody.Target != "127.0.0.1:"+upURL.Port() || okBody.Path != "/writing/post?draft=1" {
		t.Fatalf("unexpected session payload: %+v", okBody)
	}
	if !strings.HasPrefix(okBody.EntryURL, previewEnterPrefix) || okBody.ExpiresAt <= time.Now().Unix() {
		t.Fatalf("unexpected entry_url/expires_at: %+v", okBody)
	}
}

func TestPreviewProxyAssetsRedirectsWebSocketAndIsolation(t *testing.T) {
	srv, ts, enroll, ownerTok, _ := newTestPreviewServer(t)

	wsUpgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	var upstreamAddr string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/writing/post":
			// Upstream must see rewritten Host and Origin, and must NOT see gtmux_preview cookie.
			w.Header().Set("X-Seen-Host", r.Host)
			w.Header().Set("X-Seen-Cookie", r.Header.Get("Cookie"))
			w.Header().Set("X-Seen-Origin", r.Header.Get("Origin"))
			w.Header().Set("Set-Cookie", "gtmux_preview=hijack; Path=/")
			w.Header().Add("Set-Cookie", "app_sess=ok123; Path=/")
			_, _ = io.WriteString(w, "<html><script src='/_astro/app.js'></script></html>")
		case "/_astro/app.js":
			w.Header().Set("Content-Type", "application/javascript")
			_, _ = io.WriteString(w, "console.log('astro');")
		case "/redir":
			http.Redirect(w, r, "http://"+upstreamAddr+"/final?ok=1", http.StatusFound)
		case "/hmr":
			conn, err := wsUpgrader.Upgrade(w, r, nil)
			if err != nil {
				return
			}
			defer conn.Close()
			mt, msg, err := conn.ReadMessage()
			if err == nil {
				_ = conn.WriteMessage(mt, append([]byte("hmr:"), msg...))
			}
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer upstream.Close()
	upURL, _ := url.Parse(upstream.URL)
	upstreamAddr = upURL.Host

	// Create session
	payload, _ := json.Marshal(map[string]string{"url": upstream.URL + "/writing/post?draft=1"})
	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/preview/sessions", bytes.NewReader(payload))
	req.Header.Set("Authorization", "Bearer "+ownerTok)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	var sess struct {
		ID       string `json:"id"`
		EntryURL string `json:"entry_url"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&sess)
	resp.Body.Close()

	noRedirect := &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}

	// 1. First entry redeems token -> 302 + HttpOnly cookie
	enterResp, err := noRedirect.Get(ts.URL + sess.EntryURL)
	if err != nil {
		t.Fatal(err)
	}
	enterResp.Body.Close()
	if enterResp.StatusCode != http.StatusFound || enterResp.Header.Get("Location") != "/writing/post?draft=1" {
		t.Fatalf("enter status=%d loc=%q, want 302 /writing/post?draft=1", enterResp.StatusCode, enterResp.Header.Get("Location"))
	}
	var previewCookie *http.Cookie
	for _, c := range enterResp.Cookies() {
		if c.Name == previewCookieName {
			previewCookie = c
		}
	}
	if previewCookie == nil || !previewCookie.HttpOnly || previewCookie.Value != sess.ID || previewCookie.Path != "/" {
		t.Fatalf("unexpected preview cookie: %+v", previewCookie)
	}

	// 2. Second entry with same token is rejected (single-use) -> 410
	enterAgain, err := noRedirect.Get(ts.URL + sess.EntryURL)
	if err != nil {
		t.Fatal(err)
	}
	enterAgain.Body.Close()
	if enterAgain.StatusCode != http.StatusGone {
		t.Fatalf("reused enter token status = %d, want 410", enterAgain.StatusCode)
	}

	// 3. Proxied page request rewrites Host/Origin, strips gtmux_preview cookie, keeps app cookie, blocks upstream Set-Cookie hijack
	pageReq, _ := http.NewRequest(http.MethodGet, ts.URL+"/writing/post", nil)
	pageReq.Header.Set("Cookie", fmt.Sprintf("%s=%s; app_sess=fromclient", previewCookieName, sess.ID))
	pageReq.Header.Set("Origin", ts.URL)
	pageResp, err := noRedirect.Do(pageReq)
	if err != nil {
		t.Fatal(err)
	}
	bodyBytes, _ := io.ReadAll(pageResp.Body)
	pageResp.Body.Close()
	if pageResp.StatusCode != http.StatusOK || !strings.Contains(string(bodyBytes), "/_astro/app.js") {
		t.Fatalf("page status=%d body=%q", pageResp.StatusCode, string(bodyBytes))
	}
	if pageResp.Header.Get("X-Seen-Host") != upstreamAddr {
		t.Fatalf("upstream Host = %q, want %q", pageResp.Header.Get("X-Seen-Host"), upstreamAddr)
	}
	if pageResp.Header.Get("X-Seen-Origin") != "http://"+upstreamAddr {
		t.Fatalf("upstream Origin = %q, want %q", pageResp.Header.Get("X-Seen-Origin"), "http://"+upstreamAddr)
	}
	if pageResp.Header.Get("X-Seen-Cookie") != "app_sess=fromclient" {
		t.Fatalf("upstream Cookie = %q, want app_sess=fromclient (gtmux_preview stripped)", pageResp.Header.Get("X-Seen-Cookie"))
	}
	for _, c := range pageResp.Cookies() {
		if c.Name == previewCookieName {
			t.Fatalf("upstream was allowed to set %s cookie", previewCookieName)
		}
	}

	// 4. Root-relative asset works cleanly
	assetReq, _ := http.NewRequest(http.MethodGet, ts.URL+"/_astro/app.js", nil)
	assetReq.Header.Set("Cookie", previewCookieName+"="+sess.ID)
	assetResp, err := noRedirect.Do(assetReq)
	if err != nil {
		t.Fatal(err)
	}
	assetBody, _ := io.ReadAll(assetResp.Body)
	assetResp.Body.Close()
	if assetResp.StatusCode != http.StatusOK || string(assetBody) != "console.log('astro');" {
		t.Fatalf("asset status=%d body=%q", assetResp.StatusCode, string(assetBody))
	}

	// 5. Upstream loopback redirect is rewritten to relative path
	redirReq, _ := http.NewRequest(http.MethodGet, ts.URL+"/redir", nil)
	redirReq.Header.Set("Cookie", previewCookieName+"="+sess.ID)
	redirResp, err := noRedirect.Do(redirReq)
	if err != nil {
		t.Fatal(err)
	}
	redirResp.Body.Close()
	if redirResp.StatusCode != http.StatusFound || redirResp.Header.Get("Location") != "/final?ok=1" {
		t.Fatalf("redirect status=%d loc=%q, want 302 /final?ok=1", redirResp.StatusCode, redirResp.Header.Get("Location"))
	}

	// 6. WebSocket HMR upgrade tunnels bidirectionally
	wsURL := "ws" + strings.TrimPrefix(ts.URL, "http") + "/hmr"
	wsHeaders := http.Header{"Cookie": []string{previewCookieName + "=" + sess.ID}}
	wsConn, _, err := websocket.DefaultDialer.Dial(wsURL, wsHeaders)
	if err != nil {
		t.Fatalf("websocket dial through preview proxy failed: %v", err)
	}
	if err := wsConn.WriteMessage(websocket.TextMessage, []byte("ping")); err != nil {
		t.Fatal(err)
	}
	_, echo, err := wsConn.ReadMessage()
	_ = wsConn.Close()
	if err != nil || string(echo) != "hmr:ping" {
		t.Fatalf("websocket echo = %q err=%v, want hmr:ping", string(echo), err)
	}

	// 7. Authenticated gtmux Bearer request is NOT hijacked even if preview cookie is attached
	apiReq, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/agents", nil)
	apiReq.Header.Set("Authorization", "Bearer "+ownerTok)
	apiReq.Header.Set("Cookie", previewCookieName+"="+sess.ID)
	apiResp, err := noRedirect.Do(apiReq)
	if err != nil {
		t.Fatal(err)
	}
	apiBody, _ := io.ReadAll(apiResp.Body)
	apiResp.Body.Close()
	if apiResp.StatusCode != http.StatusOK || !strings.Contains(string(apiBody), `"pane_id":"%1"`) {
		t.Fatalf("authenticated /api/agents was hijacked: status=%d body=%q", apiResp.StatusCode, string(apiBody))
	}

	// 8. DELETE revokes session; subsequent preview request gets 410 (never falls through to Web UI)
	delReq, _ := http.NewRequest(http.MethodDelete, ts.URL+"/api/preview/sessions?id="+sess.ID, nil)
	delReq.Header.Set("Authorization", "Bearer "+ownerTok)
	delResp, err := http.DefaultClient.Do(delReq)
	if err != nil {
		t.Fatal(err)
	}
	delResp.Body.Close()
	if delResp.StatusCode != http.StatusOK {
		t.Fatalf("delete status = %d, want 200", delResp.StatusCode)
	}

	afterReq, _ := http.NewRequest(http.MethodGet, ts.URL+"/writing/post", nil)
	afterReq.Header.Set("Cookie", previewCookieName+"="+sess.ID)
	afterResp, err := noRedirect.Do(afterReq)
	if err != nil {
		t.Fatal(err)
	}
	afterResp.Body.Close()
	if afterResp.StatusCode != http.StatusGone || afterResp.Header.Get("X-Gtmux-Preview-Status") != "expired" {
		t.Fatalf("post-delete status=%d header=%q, want 410 expired", afterResp.StatusCode, afterResp.Header.Get("X-Gtmux-Preview-Status"))
	}

	// 9. Revoking the enrolled device immediately invalidates any active preview session it created
	req2, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/preview/sessions", bytes.NewReader(payload))
	req2.Header.Set("Authorization", "Bearer "+ownerTok)
	req2.Header.Set("Content-Type", "application/json")
	resp2, err := http.DefaultClient.Do(req2)
	if err != nil {
		t.Fatal(err)
	}
	var sess2 struct {
		ID string `json:"id"`
	}
	_ = json.NewDecoder(resp2.Body).Decode(&sess2)
	resp2.Body.Close()
	dev, ok := enroll.DeviceByToken(ownerTok)
	if !ok {
		t.Fatal("device missing")
	}
	enroll.Revoke(dev.ID)
	if _, _, ok := srv.preview.touch(sess2.ID, srv.isPreviewDeviceAllowed); ok {
		t.Fatal("preview session remained valid after device revocation")
	}
}

func TestPreviewHardeningBoundaryRedirectsAndProxyIsolation(t *testing.T) {
	_, ts, _, ownerTok, _ := newTestPreviewServer(t)

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ok":
			w.Header().Set("X-Seen-Origin", r.Header.Get("Origin"))
			_, _ = io.WriteString(w, "ok")
		case "/open-redir":
			w.Header().Set("Location", "http://"+r.Host+"//evil.example/phish")
			w.WriteHeader(http.StatusFound)
		case "/proto-rel":
			w.Header().Set("Location", "//"+r.Host+"/next?a=1")
			w.WriteHeader(http.StatusFound)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer upstream.Close()
	upURL, _ := url.Parse(upstream.URL)

	// 1. Open-redirect paths (//evil and /\evil) rejected on session creation
	for _, bad := range []string{
		upstream.URL + "//evil.example/phish",
		upstream.URL + `/\evil.example/phish`,
	} {
		payload, _ := json.Marshal(map[string]string{"url": bad})
		req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/preview/sessions", bytes.NewReader(payload))
		req.Header.Set("Authorization", "Bearer "+ownerTok)
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("bad path %q status=%d, want 400", bad, resp.StatusCode)
		}
	}

	// Create a valid session
	payload, _ := json.Marshal(map[string]string{"url": upstream.URL + "/ok"})
	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/preview/sessions", bytes.NewReader(payload))
	req.Header.Set("Authorization", "Bearer "+ownerTok)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	var sess struct {
		ID       string `json:"id"`
		EntryURL string `json:"entry_url"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&sess)
	resp.Body.Close()

	noRedirect := &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}

	// 2. HEAD on /_gtmux/preview/enter/<token> is refused (405) and does NOT burn the token
	headReq, _ := http.NewRequest(http.MethodHead, ts.URL+sess.EntryURL, nil)
	headResp, err := noRedirect.Do(headReq)
	if err != nil {
		t.Fatal(err)
	}
	headResp.Body.Close()
	if headResp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("HEAD enter status = %d, want 405", headResp.StatusCode)
	}
	getResp, err := noRedirect.Get(ts.URL + sess.EntryURL)
	if err != nil {
		t.Fatal(err)
	}
	getResp.Body.Close()
	if getResp.StatusCode != http.StatusFound {
		t.Fatalf("GET enter after HEAD status = %d, want 302", getResp.StatusCode)
	}

	// 3. Invalid /enter/ request must NOT emit Set-Cookie that clears an active session
	badEnterReq, _ := http.NewRequest(http.MethodGet, ts.URL+previewEnterPrefix+"invalid", nil)
	badEnterReq.Header.Set("Cookie", previewCookieName+"="+sess.ID)
	badEnterResp, err := noRedirect.Do(badEnterReq)
	if err != nil {
		t.Fatal(err)
	}
	badEnterResp.Body.Close()
	if badEnterResp.StatusCode != http.StatusGone {
		t.Fatalf("invalid enter status = %d, want 410", badEnterResp.StatusCode)
	}
	for _, c := range badEnterResp.Cookies() {
		if c.Name == previewCookieName {
			t.Fatalf("invalid enter must not modify existing %s cookie: %+v", previewCookieName, c)
		}
	}

	// 4. Loopback proxy bypasses HTTP_PROXY environment variable
	t.Setenv("HTTP_PROXY", "http://127.0.0.1:1")
	t.Setenv("NO_PROXY", "")
	okReq, _ := http.NewRequest(http.MethodGet, ts.URL+"/ok", nil)
	okReq.Header.Set("Cookie", previewCookieName+"="+sess.ID)
	okResp, err := noRedirect.Do(okReq)
	if err != nil {
		t.Fatal(err)
	}
	okBody, _ := io.ReadAll(okResp.Body)
	okResp.Body.Close()
	if okResp.StatusCode != http.StatusOK || string(okBody) != "ok" {
		t.Fatalf("proxy under HTTP_PROXY status=%d body=%q, want 200 ok", okResp.StatusCode, string(okBody))
	}

	// 5. Open-redirect Location is NOT rewritten to protocol-relative //evil.example
	openRedirReq, _ := http.NewRequest(http.MethodGet, ts.URL+"/open-redir", nil)
	openRedirReq.Header.Set("Cookie", previewCookieName+"="+sess.ID)
	openRedirResp, err := noRedirect.Do(openRedirReq)
	if err != nil {
		t.Fatal(err)
	}
	openRedirResp.Body.Close()
	if loc := openRedirResp.Header.Get("Location"); strings.HasPrefix(loc, "//") {
		t.Fatalf("Location was rewritten to protocol-relative open redirect %q", loc)
	}

	// 6. Protocol-relative same-port loopback redirect IS rewritten to relative path
	protoRelReq, _ := http.NewRequest(http.MethodGet, ts.URL+"/proto-rel", nil)
	protoRelReq.Header.Set("Cookie", previewCookieName+"="+sess.ID)
	protoRelResp, err := noRedirect.Do(protoRelReq)
	if err != nil {
		t.Fatal(err)
	}
	protoRelResp.Body.Close()
	if loc := protoRelResp.Header.Get("Location"); loc != "/next?a=1" {
		t.Fatalf("proto-rel Location = %q, want /next?a=1", loc)
	}

	// 7. Default-port Origin normalization and Location rewrite helpers
	hdr := http.Header{"Origin": []string{"https://dev.example.com"}}
	rewriteUpstreamOrigin(hdr, "Origin", "dev.example.com:443", true, upURL.Host, false)
	if got := hdr.Get("Origin"); got != "http://"+upURL.Host {
		t.Fatalf("normalized Origin = %q, want http://%s", got, upURL.Host)
	}
	locHdr := http.Header{"Location": []string{"http://localhost/home#sec%201"}}
	rewriteLoopbackLocation(locHdr, 80)
	if got := locHdr.Get("Location"); got != "/home#sec%201" {
		t.Fatalf("port-80 Location = %q, want /home#sec%%201", got)
	}

	// 8. Expired cookie keeps sentinel (MaxAge >= 0, non-empty value) so next request stays 410, never Web UI
	expReq, _ := http.NewRequest(http.MethodGet, ts.URL+"/", nil)
	expReq.Header.Set("Cookie", previewCookieName+"=does-not-exist")
	expResp, err := noRedirect.Do(expReq)
	if err != nil {
		t.Fatal(err)
	}
	expResp.Body.Close()
	if expResp.StatusCode != http.StatusGone {
		t.Fatalf("expired status = %d, want 410", expResp.StatusCode)
	}
	var sentinel *http.Cookie
	for _, c := range expResp.Cookies() {
		if c.Name == previewCookieName {
			sentinel = c
		}
	}
	if sentinel == nil || sentinel.MaxAge < 0 || sentinel.Value == "" {
		t.Fatalf("expired response must set non-deleting sentinel cookie, got %+v", sentinel)
	}
	followReq, _ := http.NewRequest(http.MethodGet, ts.URL+"/", nil)
	followReq.Header.Set("Cookie", sentinel.Name+"="+sentinel.Value)
	followResp, err := noRedirect.Do(followReq)
	if err != nil {
		t.Fatal(err)
	}
	followResp.Body.Close()
	if followResp.StatusCode != http.StatusGone {
		t.Fatalf("follow-up with sentinel cookie status = %d, want 410 (must not fall through to Web UI)", followResp.StatusCode)
	}
}

func TestPreviewPathPrefixedTunnel(t *testing.T) {
	var lastReferer string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lastReferer = r.Header.Get("Referer")
		switch r.URL.Path {
		case "/writing/post":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = io.WriteString(w, `<!doctype html><html><head><link rel="canonical" href="https://ccy.dev/writing/post"><link rel="icon" href="/favicon.svg"><style>@font-face{src:url(/node_modules/font.woff2) format('woff2');}</style><script type="module" src="/@vite/client"></script></head><body><a href="/writing/next">Next</a><a href="//cdn.example.com/lib.js">CDN</a><a href="/p35047/already">Already</a><img srcset="/img/1x.png 1x, /img/2x.png 2x"></body></html>`)
		case "/styles/app.css":
			w.Header().Set("Content-Type", "text/css")
			_, _ = io.WriteString(w, `@import "/styles/base.css"; body{background:url("/images/bg.png");color:url(https://cdn.example.com/x.png);}`)
		case "/app.js":
			w.Header().Set("Content-Type", "text/javascript")
			_, _ = io.WriteString(w, `import {a} from "/node_modules/a.js"; import "/styles/app.css"; const m = import('/chunks/c.js');`)
		case "/redir":
			w.Header().Set("Location", "/writing/post?ok=1")
			w.WriteHeader(http.StatusFound)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer upstream.Close()
	upURL, _ := url.Parse(upstream.URL)

	srv := New(Config{Addr: "127.0.0.1:0", Token: "secret-tok"}, Deps{})
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()
	noRedirect := &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}

	// 1. Malformed base_path values are rejected with 400.
	for _, bad := range []string{"/p35047/../other", "//evil", "no-leading-slash", "/p35047?q=1", "/p35047\"<script>"} {
		body, _ := json.Marshal(map[string]string{"url": upstream.URL + "/writing/post", "base_path": bad})
		req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/preview/sessions", bytes.NewReader(body))
		req.Header.Set("Authorization", "Bearer secret-tok")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("bad base_path %q request failed: %v", bad, err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("bad base_path %q status = %d, want 400", bad, resp.StatusCode)
		}
	}

	// 2. Valid base_path creates a tenant-prefixed entry_url and Path=/p35047 cookie.
	createBody, _ := json.Marshal(map[string]string{"url": upstream.URL + "/writing/post", "base_path": "/p35047/"})
	createReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/preview/sessions", bytes.NewReader(createBody))
	createReq.Header.Set("Authorization", "Bearer secret-tok")
	createResp, err := http.DefaultClient.Do(createReq)
	if err != nil {
		t.Fatal(err)
	}
	var sess struct {
		ID       string `json:"id"`
		BasePath string `json:"base_path"`
		EntryURL string `json:"entry_url"`
	}
	if err := json.NewDecoder(createResp.Body).Decode(&sess); err != nil {
		t.Fatal(err)
	}
	createResp.Body.Close()
	if createResp.StatusCode != http.StatusOK || sess.BasePath != "/p35047" {
		t.Fatalf("create status=%d sess=%+v", createResp.StatusCode, sess)
	}
	if !strings.HasPrefix(sess.EntryURL, "/p35047"+previewEnterPrefix) {
		t.Fatalf("entry_url = %q, want prefix /p35047%s", sess.EntryURL, previewEnterPrefix)
	}

	// Caddy strips /p35047 before forwarding to serve; simulate that hop.
	strippedEnter := strings.TrimPrefix(sess.EntryURL, "/p35047")
	enterResp, err := noRedirect.Get(ts.URL + strippedEnter)
	if err != nil {
		t.Fatal(err)
	}
	enterResp.Body.Close()
	if enterResp.StatusCode != http.StatusFound || enterResp.Header.Get("Location") != "/p35047/writing/post" {
		t.Fatalf("enter status=%d location=%q", enterResp.StatusCode, enterResp.Header.Get("Location"))
	}
	var pCookie *http.Cookie
	for _, c := range enterResp.Cookies() {
		if c.Name == previewCookieName {
			pCookie = c
		}
	}
	if pCookie == nil || pCookie.Path != "/p35047" {
		t.Fatalf("preview cookie = %+v, want Path=/p35047", pCookie)
	}

	// 3. HTML rewrites attributes, srcset, inline <style> font URLs, injects shim, preserves external/already-prefixed URLs, and strips basePath from Referer.
	htmlReq, _ := http.NewRequest(http.MethodGet, ts.URL+"/writing/post", nil)
	htmlReq.Header.Set("Cookie", previewCookieName+"="+sess.ID)
	htmlReq.Header.Set("Referer", ts.URL+"/p35047/writing/index")
	htmlResp, err := noRedirect.Do(htmlReq)
	if err != nil {
		t.Fatal(err)
	}
	htmlBytes, _ := io.ReadAll(htmlResp.Body)
	htmlResp.Body.Close()
	htmlStr := string(htmlBytes)
	for _, want := range []string{
		`href="https://ccy.dev/writing/post"`,
		`href="/p35047/favicon.svg"`,
		`url(/p35047/node_modules/font.woff2)`,
		`src="/p35047/@vite/client"`,
		`href="/p35047/writing/next"`,
		`href="//cdn.example.com/lib.js"`,
		`href="/p35047/already"`,
		`srcset="/p35047/img/1x.png 1x, /p35047/img/2x.png 2x"`,
		`data-gtmux-preview-shim`,
	} {
		if !strings.Contains(htmlStr, want) {
			t.Fatalf("rewritten HTML missing %q:\n%s", want, htmlStr)
		}
	}
	if strings.Contains(htmlStr, "/p35047/p35047/") {
		t.Fatalf("HTML double-prefixed base_path:\n%s", htmlStr)
	}
	if lastReferer != "http://"+upURL.Host+"/writing/index" {
		t.Fatalf("upstream Referer = %q, want http://%s/writing/index", lastReferer, upURL.Host)
	}

	// 4. CSS and JS ESM rewrites.
	cssReq, _ := http.NewRequest(http.MethodGet, ts.URL+"/styles/app.css", nil)
	cssReq.Header.Set("Cookie", previewCookieName+"="+sess.ID)
	cssResp, err := noRedirect.Do(cssReq)
	if err != nil {
		t.Fatal(err)
	}
	cssBytes, _ := io.ReadAll(cssResp.Body)
	cssResp.Body.Close()
	cssStr := string(cssBytes)
	if !strings.Contains(cssStr, `@import "/p35047/styles/base.css"`) ||
		!strings.Contains(cssStr, `url("/p35047/images/bg.png")`) ||
		!strings.Contains(cssStr, `url(https://cdn.example.com/x.png)`) {
		t.Fatalf("rewritten CSS unexpected: %s", cssStr)
	}

	jsReq, _ := http.NewRequest(http.MethodGet, ts.URL+"/app.js", nil)
	jsReq.Header.Set("Cookie", previewCookieName+"="+sess.ID)
	jsResp, err := noRedirect.Do(jsReq)
	if err != nil {
		t.Fatal(err)
	}
	jsBytes, _ := io.ReadAll(jsResp.Body)
	jsResp.Body.Close()
	jsStr := string(jsBytes)
	if !strings.Contains(jsStr, `from "/p35047/node_modules/a.js"`) ||
		!strings.Contains(jsStr, `import "/p35047/styles/app.css"`) ||
		!strings.Contains(jsStr, `import('/p35047/chunks/c.js')`) {
		t.Fatalf("rewritten JS unexpected: %s", jsStr)
	}

	// 5. Relative Location redirect is prefixed with /p35047.
	redirReq, _ := http.NewRequest(http.MethodGet, ts.URL+"/redir", nil)
	redirReq.Header.Set("Cookie", previewCookieName+"="+sess.ID)
	redirResp, err := noRedirect.Do(redirReq)
	if err != nil {
		t.Fatal(err)
	}
	redirResp.Body.Close()
	if loc := redirResp.Header.Get("Location"); loc != "/p35047/writing/post?ok=1" {
		t.Fatalf("redirect Location = %q, want /p35047/writing/post?ok=1", loc)
	}

	// 6. Deleting session keeps 410 sentinel cookie strictly scoped to Path=/p35047 (never Path=/).
	delReq, _ := http.NewRequest(http.MethodDelete, ts.URL+"/api/preview/sessions?id="+sess.ID, nil)
	delReq.Header.Set("Authorization", "Bearer secret-tok")
	delResp, err := http.DefaultClient.Do(delReq)
	if err != nil {
		t.Fatal(err)
	}
	delResp.Body.Close()
	afterReq, _ := http.NewRequest(http.MethodGet, ts.URL+"/writing/post", nil)
	afterReq.Header.Set("Cookie", previewCookieName+"="+sess.ID)
	afterResp, err := noRedirect.Do(afterReq)
	if err != nil {
		t.Fatal(err)
	}
	afterResp.Body.Close()
	if afterResp.StatusCode != http.StatusGone {
		t.Fatalf("after-delete status = %d, want 410", afterResp.StatusCode)
	}
	var expCookie *http.Cookie
	for _, c := range afterResp.Cookies() {
		if c.Name == previewCookieName {
			expCookie = c
		}
	}
	if expCookie == nil || expCookie.Path != "/p35047" {
		t.Fatalf("expired tenant sentinel cookie = %+v, want Path=/p35047", expCookie)
	}
}
