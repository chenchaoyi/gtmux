package server

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	previewCookieName   = "gtmux_preview"
	previewEnterPrefix  = "/_gtmux/preview/enter/"
	previewMaxSessions  = 32
	previewSessionTTL   = 30 * time.Minute
	previewEnterTTL     = 30 * time.Second
	previewDialTimeout  = 1500 * time.Millisecond
	previewMaxBodyBytes = 4096
)

type previewSession struct {
	id           string
	enterToken   string
	enterExpires time.Time
	dialAddr     string
	hostHeader   string
	port         int
	initialPath  string
	basePath     string
	deviceID     string
	expiresAt    time.Time
	lastUsed     time.Time
}

type previewStore struct {
	mu           sync.Mutex
	sessions     map[string]*previewSession
	enters       map[string]string // enterToken -> session id
	expiredPaths map[string]string // deleted/expired session id -> basePath (bounded)
	now          func() time.Time
}

func newPreviewStore() *previewStore {
	return &previewStore{
		sessions:     make(map[string]*previewSession),
		enters:       make(map[string]string),
		expiredPaths: make(map[string]string),
		now:          time.Now,
	}
}

func (p *previewStore) create(dialAddr, hostHeader string, port int, initialPath, basePath, deviceID string) (*previewSession, error) {
	id, err := randomHex(32)
	if err != nil {
		return nil, err
	}
	enterTok, err := randomHex(32)
	if err != nil {
		return nil, err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	now := p.now()
	p.pruneLocked(now)
	for len(p.sessions) >= previewMaxSessions {
		p.evictOldestLocked()
	}
	sess := &previewSession{
		id:           id,
		enterToken:   enterTok,
		enterExpires: now.Add(previewEnterTTL),
		dialAddr:     dialAddr,
		hostHeader:   hostHeader,
		port:         port,
		initialPath:  initialPath,
		basePath:     basePath,
		deviceID:     deviceID,
		expiresAt:    now.Add(previewSessionTTL),
		lastUsed:     now,
	}
	p.sessions[id] = sess
	p.enters[enterTok] = id
	cp := *sess
	return &cp, nil
}

func (p *previewStore) redeemEnter(enterToken string, deviceAllowed func(string) bool) (*previewSession, bool) {
	if enterToken == "" {
		return nil, false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	now := p.now()
	p.pruneLocked(now)
	id, ok := p.enters[enterToken]
	if !ok {
		return nil, false
	}
	delete(p.enters, enterToken) // single-use: always burn on first attempt
	sess, ok := p.sessions[id]
	if !ok || now.After(sess.enterExpires) || now.After(sess.expiresAt) {
		return nil, false
	}
	sess.enterToken = ""
	if deviceAllowed != nil && sess.deviceID != "" && !deviceAllowed(sess.deviceID) {
		delete(p.sessions, id)
		return nil, false
	}
	sess.lastUsed = now
	sess.expiresAt = now.Add(previewSessionTTL)
	cp := *sess
	return &cp, true
}

func (p *previewStore) touch(id string, deviceAllowed func(string) bool) (*previewSession, string, bool) {
	if id == "" {
		return nil, "", false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	now := p.now()
	p.pruneLocked(now)
	sess, ok := p.sessions[id]
	if !ok || now.After(sess.expiresAt) {
		return nil, p.expiredPaths[id], false
	}
	if deviceAllowed != nil && sess.deviceID != "" && !deviceAllowed(sess.deviceID) {
		bp := sess.basePath
		p.deleteLocked(id)
		return nil, bp, false
	}
	sess.lastUsed = now
	sess.expiresAt = now.Add(previewSessionTTL)
	cp := *sess
	return &cp, "", true
}

func (p *previewStore) delete(id string) bool {
	if id == "" {
		return false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.deleteLocked(id)
}

func (p *previewStore) deleteLocked(id string) bool {
	sess, ok := p.sessions[id]
	if !ok {
		return false
	}
	if sess.basePath != "" {
		if len(p.expiredPaths) >= previewMaxSessions*4 {
			clear(p.expiredPaths)
		}
		p.expiredPaths[id] = sess.basePath
	}
	if sess.enterToken != "" {
		delete(p.enters, sess.enterToken)
	}
	delete(p.sessions, id)
	return true
}

func (p *previewStore) pruneLocked(now time.Time) {
	for tok, id := range p.enters {
		sess, ok := p.sessions[id]
		if !ok || now.After(sess.enterExpires) || now.After(sess.expiresAt) {
			delete(p.enters, tok)
		}
	}
	for id, sess := range p.sessions {
		if now.After(sess.expiresAt) {
			p.deleteLocked(id)
		}
	}
}

func (p *previewStore) evictOldestLocked() {
	var oldestID string
	var oldestTime time.Time
	for id, sess := range p.sessions {
		if oldestID == "" || sess.lastUsed.Before(oldestTime) {
			oldestID = id
			oldestTime = sess.lastUsed
		}
	}
	if oldestID != "" {
		p.deleteLocked(oldestID)
	}
}

func randomHex(nBytes int) (string, error) {
	b := make([]byte, nBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

type parsedLoopbackTarget struct {
	dialCandidates []string
	hostHeader     string
	port           int
	initialPath    string
}

func parseLoopbackPreviewTarget(raw string, selfPorts map[int]bool) (parsedLoopbackTarget, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || len(trimmed) > 4096 {
		return parsedLoopbackTarget{}, errors.New("invalid preview URL")
	}
	for i := 0; i < len(trimmed); i++ {
		if trimmed[i] < 0x20 || trimmed[i] == 0x7f {
			return parsedLoopbackTarget{}, errors.New("invalid preview URL")
		}
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return parsedLoopbackTarget{}, errors.New("invalid preview URL")
	}
	if !strings.EqualFold(u.Scheme, "http") {
		return parsedLoopbackTarget{}, errors.New("preview URL must use http://")
	}
	if u.User != nil {
		return parsedLoopbackTarget{}, errors.New("preview URL cannot include credentials")
	}
	host := strings.ToLower(u.Hostname())
	if host != "127.0.0.1" && host != "localhost" && host != "::1" {
		return parsedLoopbackTarget{}, errors.New("preview URL must target localhost, 127.0.0.1, or [::1]")
	}
	portStr := u.Port()
	if portStr == "" {
		return parsedLoopbackTarget{}, errors.New("preview URL must specify an explicit port")
	}
	port, err := strconv.Atoi(portStr)
	if err != nil || port < 1 || port > 65535 {
		return parsedLoopbackTarget{}, errors.New("preview URL port must be between 1 and 65535")
	}
	if selfPorts[port] {
		return parsedLoopbackTarget{}, errors.New("cannot preview gtmux's own server port")
	}
	path := u.EscapedPath()
	if path == "" {
		path = "/"
	}
	if !isSafeRelativePreviewPath(u.Path, path) {
		return parsedLoopbackTarget{}, errors.New("invalid preview URL path")
	}
	if u.RawQuery != "" {
		path += "?" + u.RawQuery
	}
	if frag := u.EscapedFragment(); frag != "" {
		path += "#" + frag
	}

	var candidates []string
	var hostHeader string
	switch host {
	case "127.0.0.1":
		addr := net.JoinHostPort("127.0.0.1", portStr)
		candidates = []string{addr}
		hostHeader = addr
	case "::1":
		addr := net.JoinHostPort("::1", portStr)
		candidates = []string{addr}
		hostHeader = addr
	case "localhost":
		candidates = []string{
			net.JoinHostPort("127.0.0.1", portStr),
			net.JoinHostPort("::1", portStr),
		}
		hostHeader = net.JoinHostPort("localhost", portStr)
	}
	return parsedLoopbackTarget{
		dialCandidates: candidates,
		hostHeader:     hostHeader,
		port:           port,
		initialPath:    path,
	}, nil
}

func probeLoopback(ctx context.Context, candidates []string) (string, error) {
	dialer := &net.Dialer{Timeout: previewDialTimeout}
	var lastErr error
	for _, addr := range candidates {
		conn, err := dialer.DialContext(ctx, "tcp", addr)
		if err == nil {
			_ = conn.Close()
			return addr, nil
		}
		lastErr = err
	}
	if lastErr == nil {
		lastErr = errors.New("no loopback address available")
	}
	return "", lastErr
}

func (s *Server) previewSelfPorts(r *http.Request) map[int]bool {
	ports := make(map[int]bool)
	if p := int(s.listenPort.Load()); p > 0 {
		ports[p] = true
	}
	if _, portStr, err := net.SplitHostPort(s.cfg.Addr); err == nil {
		if p, err := strconv.Atoi(portStr); err == nil && p > 0 {
			ports[p] = true
		}
	}
	if r != nil && r.Host != "" {
		if h, portStr, err := net.SplitHostPort(r.Host); err == nil {
			hl := strings.ToLower(h)
			if hl == "127.0.0.1" || hl == "localhost" || hl == "::1" {
				if p, err := strconv.Atoi(portStr); err == nil && p > 0 {
					ports[p] = true
				}
			}
		}
	}
	return ports
}

func (s *Server) isPreviewDeviceAllowed(deviceID string) bool {
	if deviceID == "" || s.deps.Enroll == nil {
		return true
	}
	return s.deps.Enroll.IsOwnerDevice(deviceID)
}

func (s *Server) hasValidGtmuxBearer(r *http.Request) bool {
	const prefix = "Bearer "
	h := r.Header.Get("Authorization")
	if !strings.HasPrefix(h, prefix) {
		return false
	}
	tok := strings.TrimPrefix(h, prefix)
	if tok == "" {
		return false
	}
	if subtle.ConstantTimeCompare([]byte(tok), []byte(s.cfg.Token)) == 1 {
		return true
	}
	if s.deps.Enroll != nil && s.deps.Enroll.ValidToken(tok) {
		return true
	}
	return false
}

// handlePreviewSessions creates (POST) or deletes (DELETE) an owner-only localhost
// web preview session. Guest share links are strictly refused.
func (s *Server) handlePreviewSessions(w http.ResponseWriter, r *http.Request) {
	if callerScope(r.Context()) == scopeGuest {
		writeJSON(w, http.StatusForbidden, map[string]string{
			"error": "forbidden: localhost preview is available to owner devices only",
			"code":  "forbidden",
		})
		return
	}
	switch r.Method {
	case http.MethodDelete:
		id := strings.TrimSpace(r.URL.Query().Get("id"))
		if id == "" {
			writeJSON(w, http.StatusBadRequest, errBody("missing id"))
			return
		}
		s.preview.delete(id)
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	case http.MethodPost:
		var body struct {
			URL      string `json:"url"`
			BasePath string `json:"base_path"`
		}
		dec := json.NewDecoder(io.LimitReader(r.Body, previewMaxBodyBytes))
		if err := dec.Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{
				"error": "invalid request body",
				"code":  "invalid",
			})
			return
		}
		basePath, err := normalizePreviewBasePath(body.BasePath)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{
				"error": err.Error(),
				"code":  "invalid",
			})
			return
		}
		target, err := parseLoopbackPreviewTarget(body.URL, s.previewSelfPorts(r))
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{
				"error": err.Error(),
				"code":  "invalid",
			})
			return
		}
		dialAddr, err := probeLoopback(r.Context(), target.dialCandidates)
		if err != nil {
			writeJSON(w, http.StatusBadGateway, map[string]string{
				"error": fmt.Sprintf("no local web server is listening on %s", target.hostHeader),
				"code":  "unreachable",
			})
			return
		}
		deviceID := ""
		if d, ok := r.Context().Value(accessDeviceCtxKey).(EnrolledDevice); ok {
			deviceID = d.ID
		}
		sess, err := s.preview.create(dialAddr, target.hostHeader, target.port, target.initialPath, basePath, deviceID)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, errBody("could not create preview session"))
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"id":         sess.id,
			"target":     sess.hostHeader,
			"path":       sess.initialPath,
			"base_path":  sess.basePath,
			"entry_url":  sess.basePath + previewEnterPrefix + sess.enterToken,
			"expires_at": sess.expiresAt.Unix(),
		})
	default:
		writeJSON(w, http.StatusMethodNotAllowed, errBody("method not allowed"))
	}
}

func isRequestHTTPS(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	return strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")), "https")
}

func newLoopbackPreviewTransport() *http.Transport {
	return &http.Transport{
		// Never inherit HTTP_PROXY / HTTPS_PROXY for local loopback dev servers.
		Proxy: nil,
		DialContext: (&net.Dialer{
			Timeout:   previewDialTimeout,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		ForceAttemptHTTP2:     false,
		MaxIdleConns:          32,
		IdleConnTimeout:       30 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
	}
}

func isSafeRelativePreviewPath(decodedPath, escapedPath string) bool {
	return strings.HasPrefix(escapedPath, "/") &&
		!strings.HasPrefix(escapedPath, "//") &&
		!strings.HasPrefix(decodedPath, "//") &&
		!strings.Contains(decodedPath, "\\") &&
		!strings.Contains(escapedPath, "\\")
}

func (s *Server) handlePreviewEnter(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	token := strings.TrimPrefix(r.URL.Path, previewEnterPrefix)
	if token == "" || strings.Contains(token, "/") {
		writePreviewExpired(w, r, false, "")
		return
	}
	sess, ok := s.preview.redeemEnter(token, s.isPreviewDeviceAllowed)
	if !ok {
		writePreviewExpired(w, r, false, "")
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     previewCookieName,
		Value:    sess.id,
		Path:     previewCookiePath(sess.basePath),
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   isRequestHTTPS(r),
	})
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, prefixRelativePath(sess.initialPath, sess.basePath), http.StatusFound)
}

func writePreviewExpired(w http.ResponseWriter, r *http.Request, keepBoundary bool, basePath string) {
	if keepBoundary {
		// Keep a non-valid sentinel cookie instead of deleting it so subsequent
		// navigations in the preview WebView continue hitting 410 Gone and can
		// never fall through to gtmux's Web UI.
		http.SetCookie(w, &http.Cookie{
			Name:     previewCookieName,
			Value:    "expired",
			Path:     previewCookiePath(basePath),
			HttpOnly: true,
			SameSite: http.SameSiteLaxMode,
			Secure:   isRequestHTTPS(r),
		})
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Gtmux-Preview-Status", "expired")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusGone)
	_, _ = io.WriteString(w, "<!doctype html><meta charset=utf-8><meta name=viewport content='width=device-width,initial-scale=1'><title>Preview expired</title><style>body{font-family:-apple-system,system-ui,sans-serif;padding:32px;color:#444;text-align:center}</style><h3>Preview session expired</h3><p>Tap Reload to reconnect to the local web server.</p>")
}

// previewMiddleware routes isolated preview WebView requests (carrying a gtmux_preview
// cookie and no gtmux Bearer token) to the bound loopback dev server.
func (s *Server) previewMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, previewEnterPrefix) {
			s.handlePreviewEnter(w, r)
			return
		}
		cookie, err := r.Cookie(previewCookieName)
		if err != nil || cookie.Value == "" {
			next.ServeHTTP(w, r)
			return
		}
		if s.hasValidGtmuxBearer(r) {
			next.ServeHTTP(w, r)
			return
		}
		sess, expiredBasePath, ok := s.preview.touch(cookie.Value, s.isPreviewDeviceAllowed)
		if !ok {
			writePreviewExpired(w, r, true, expiredBasePath)
			return
		}
		s.servePreviewProxy(w, r, sess)
	})
}

func (s *Server) servePreviewProxy(w http.ResponseWriter, r *http.Request, sess *previewSession) {
	targetURL := &url.URL{Scheme: "http", Host: sess.dialAddr}
	incomingHost := r.Host
	incomingHTTPS := isRequestHTTPS(r)
	transport := s.previewTransport
	if transport == nil {
		transport = newLoopbackPreviewTransport()
	}
	proxy := &httputil.ReverseProxy{
		Transport:     transport,
		FlushInterval: -1,
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(targetURL)
			pr.Out.Host = sess.hostHeader
			stripPreviewCookie(pr.Out.Header)
			if sess.basePath != "" {
				pr.Out.Header.Del("Accept-Encoding")
				stripBasePathFromHeaderURL(pr.Out.Header, "Referer", sess.basePath)
			}
			rewriteUpstreamOrigin(pr.Out.Header, "Origin", incomingHost, incomingHTTPS, sess.hostHeader, false)
			rewriteUpstreamOrigin(pr.Out.Header, "Referer", incomingHost, incomingHTTPS, sess.hostHeader, true)
		},
		ModifyResponse: func(resp *http.Response) error {
			stripPreviewSetCookie(resp.Header)
			rewriteLoopbackLocation(resp.Header, sess.port)
			if sess.basePath != "" {
				prefixRelativeLocation(resp.Header, sess.basePath)
				return rewritePreviewResponse(resp, sess.basePath, sess.port)
			}
			return nil
		},
		ErrorHandler: func(rw http.ResponseWriter, req *http.Request, err error) {
			rw.Header().Set("Cache-Control", "no-store")
			rw.Header().Set("X-Gtmux-Preview-Status", "unreachable")
			rw.Header().Set("Content-Type", "text/html; charset=utf-8")
			rw.WriteHeader(http.StatusBadGateway)
			_, _ = fmt.Fprintf(rw,
				"<!doctype html><meta charset=utf-8><meta name=viewport content='width=device-width,initial-scale=1'><title>Server unreachable</title><style>body{font-family:-apple-system,system-ui,sans-serif;padding:32px;color:#444;text-align:center}</style><h3>Local server unreachable</h3><p>Could not reach <code>%s</code>. Check that it is still running and tap Reload.</p>",
				html.EscapeString(sess.hostHeader))
		},
	}
	proxy.ServeHTTP(w, r)
}

func stripPreviewCookie(h http.Header) {
	rawValues := h.Values("Cookie")
	if len(rawValues) == 0 {
		return
	}
	var kept []string
	for _, raw := range rawValues {
		for _, part := range strings.Split(raw, ";") {
			p := strings.TrimSpace(part)
			if p == "" {
				continue
			}
			if name, _, ok := strings.Cut(p, "="); ok && strings.TrimSpace(name) == previewCookieName {
				continue
			}
			kept = append(kept, p)
		}
	}
	if len(kept) == 0 {
		h.Del("Cookie")
	} else {
		h.Set("Cookie", strings.Join(kept, "; "))
	}
}

func stripPreviewSetCookie(h http.Header) {
	vals := h.Values("Set-Cookie")
	if len(vals) == 0 {
		return
	}
	filtered := vals[:0]
	changed := false
	for _, v := range vals {
		if name, _, ok := strings.Cut(v, "="); ok && strings.TrimSpace(name) == previewCookieName {
			changed = true
			continue
		}
		filtered = append(filtered, v)
	}
	if changed {
		h.Del("Set-Cookie")
		for _, v := range filtered {
			h.Add("Set-Cookie", v)
		}
	}
}

func canonicalHostPort(hostport string, isHTTPS bool) string {
	h := strings.TrimSpace(hostport)
	if h == "" {
		return ""
	}
	defaultPort := "80"
	if isHTTPS {
		defaultPort = "443"
	}
	host, port, err := net.SplitHostPort(h)
	if err != nil {
		// No explicit port; strip brackets for IPv6 literals if present.
		host = strings.TrimPrefix(strings.TrimSuffix(h, "]"), "[")
		port = defaultPort
	}
	if port == "" {
		port = defaultPort
	}
	return net.JoinHostPort(strings.ToLower(host), port)
}

func rewriteUpstreamOrigin(h http.Header, headerName, incomingHost string, incomingHTTPS bool, targetHost string, keepPath bool) {
	val := h.Get(headerName)
	if val == "" || incomingHost == "" {
		return
	}
	u, err := url.Parse(val)
	if err != nil || u.Host == "" {
		return
	}
	originHTTPS := strings.EqualFold(u.Scheme, "https") || strings.EqualFold(u.Scheme, "wss")
	if canonicalHostPort(u.Host, originHTTPS) != canonicalHostPort(incomingHost, incomingHTTPS) {
		return
	}
	u.Scheme = "http"
	u.Host = targetHost
	if !keepPath {
		u.Path = ""
		u.RawPath = ""
		u.RawQuery = ""
		u.Fragment = ""
	}
	h.Set(headerName, u.String())
}

func rewriteLoopbackLocation(h http.Header, port int) {
	loc := h.Get("Location")
	if loc == "" {
		return
	}
	u, err := url.Parse(loc)
	if err != nil {
		return
	}
	if u.Scheme != "" && !strings.EqualFold(u.Scheme, "http") {
		return
	}
	if u.Host == "" {
		return
	}
	host := strings.ToLower(u.Hostname())
	if host != "127.0.0.1" && host != "localhost" && host != "::1" {
		return
	}
	portStr := u.Port()
	if portStr == "" {
		if strings.EqualFold(u.Scheme, "http") {
			portStr = "80"
		} else {
			return
		}
	}
	p, err := strconv.Atoi(portStr)
	if err != nil || p != port {
		return
	}
	rel := u.EscapedPath()
	if rel == "" {
		rel = "/"
	}
	if !isSafeRelativePreviewPath(u.Path, rel) {
		return
	}
	if u.RawQuery != "" {
		rel += "?" + u.RawQuery
	}
	if frag := u.EscapedFragment(); frag != "" {
		rel += "#" + frag
	}
	h.Set("Location", rel)
}
