package server

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/chenchaoyi/gtmux/internal/connect"
	"github.com/chenchaoyi/gtmux/internal/diag"
)

const (
	remoteRouteCacheTTL      = 60 * time.Second
	remoteProbeTimeoutSingle = 8 * time.Second
	remoteProbeTimeoutMulti  = 5 * time.Second
	remoteProbeMaxBytes      = 2 << 20
)

func (s *Server) sharedRemoteTransport() *http.Transport {
	s.remoteRoutes.transportOnce.Do(func() {
		if base, ok := http.DefaultTransport.(*http.Transport); ok {
			tr := base.Clone()
			tr.MaxIdleConnsPerHost = 8
			tr.IdleConnTimeout = 120 * time.Second
			tr.TLSHandshakeTimeout = 7 * time.Second
			s.remoteRoutes.transport = tr
			return
		}
		s.remoteRoutes.transport = &http.Transport{
			MaxIdleConnsPerHost: 8,
			IdleConnTimeout:     120 * time.Second,
			TLSHandshakeTimeout: 7 * time.Second,
		}
	})
	return s.remoteRoutes.transport
}

type remoteRouteEntry struct {
	url string
	at  time.Time
}

type remoteRouteCache struct {
	mu            sync.Mutex
	entries       map[string]remoteRouteEntry
	transportOnce sync.Once
	transport     *http.Transport
}

func (c *remoteRouteCache) get(id string) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.entries == nil {
		return ""
	}
	e, ok := c.entries[id]
	if !ok || time.Since(e.at) > remoteRouteCacheTTL {
		return ""
	}
	return e.url
}

func (c *remoteRouteCache) set(id, rawURL string) {
	rawURL = strings.TrimRight(strings.TrimSpace(rawURL), "/")
	if id == "" || rawURL == "" {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.entries == nil {
		c.entries = make(map[string]remoteRouteEntry)
	}
	c.entries[id] = remoteRouteEntry{url: rawURL, at: time.Now()}
}

func (c *remoteRouteCache) delete(id string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.entries, id)
}

func (s *Server) remoteCandidates(entry connect.RemoteEntry) []string {
	seen := make(map[string]struct{}, 1+len(entry.Alts)+1)
	var out []string
	add := func(raw string) {
		u := strings.TrimRight(strings.TrimSpace(raw), "/")
		if u == "" {
			return
		}
		if _, dup := seen[u]; dup {
			return
		}
		seen[u] = struct{}{}
		out = append(out, u)
	}
	if cached := s.remoteRoutes.get(entry.ID); cached != "" {
		if cached == strings.TrimRight(strings.TrimSpace(entry.URL), "/") {
			add(cached)
		} else if validCached, ok := connect.ValidRemoteAltURL(cached); ok {
			add(validCached)
		}
	}
	add(entry.URL)
	for _, alt := range entry.Alts {
		if validAlt, ok := connect.ValidRemoteAltURL(alt); ok {
			add(validAlt)
		}
	}
	return out
}

type remoteSummary struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	URL     string   `json:"url"`
	Alts    []string `json:"alts,omitempty"`
	Probed  bool     `json:"probed,omitempty"`
	Online  bool     `json:"online,omitempty"`
	Waiting int      `json:"waiting,omitempty"`
	Working int      `json:"working,omitempty"`
	Idle    int      `json:"idle,omitempty"`
	Total   int      `json:"total,omitempty"`
	Error   string   `json:"error,omitempty"`
}

type remotesListResponse struct {
	Local struct {
		Name string `json:"name"`
		Host string `json:"host"`
	} `json:"local"`
	Remotes []remoteSummary `json:"remotes"`
}

func (s *Server) localServerIdentity() (name, host string) {
	host, _ = os.Hostname()
	host = strings.TrimSuffix(strings.TrimSuffix(host, ".local"), ".localdomain")
	name = strings.TrimSpace(s.cfg.ServerName)
	if name == "" {
		name = host
	}
	if name == "" {
		name = "This machine"
	}
	return name, host
}

// handleRemotes manages the owner's paired remote servers persisted in remotes.json.
// Share guests are strictly denied (403 Forbidden), and bearer tokens never appear
// in any response payload.
func (s *Server) handleRemotes(w http.ResponseWriter, r *http.Request) {
	if callerScope(r.Context()) == scopeGuest {
		writeJSON(w, http.StatusForbidden, errBody("not allowed for a guest connection"))
		return
	}
	switch r.Method {
	case http.MethodGet:
		entries := connect.ListRemotes()
		var resp remotesListResponse
		resp.Local.Name, resp.Local.Host = s.localServerIdentity()
		resp.Remotes = make([]remoteSummary, len(entries))
		for i, e := range entries {
			resp.Remotes[i] = remoteSummary{
				ID:   e.ID,
				Name: e.Name,
				URL:  e.URL,
				Alts: e.Alts,
			}
		}
		if r.URL.Query().Get("probe") == "1" && len(entries) > 0 {
			s.probeRemotes(r.Context(), resp.Remotes)
		}
		writeJSON(w, http.StatusOK, resp)

	case http.MethodPost:
		var req struct {
			Target string `json:"target"`
			Code   string `json:"code"`
			Token  string `json:"token"`
			Name   string `json:"name"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, errBody("bad json"))
			return
		}
		if strings.TrimSpace(req.Target) == "" {
			writeJSON(w, http.StatusBadRequest, errBody("missing target"))
			return
		}
		tgt, err := connect.ParseTarget(req.Target, req.Token, req.Code)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, errBody(err.Error()))
			return
		}
		if tgt.Scope == connect.ScopeGuest {
			writeJSON(w, http.StatusBadRequest, errBody("share links cannot be added as a remote server; use a pairing link"))
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
		defer cancel()

		serverName := strings.TrimSpace(req.Name)
		if tgt.EnrollCode != "" {
			localName, _ := s.localServerIdentity()
			res, err := connect.RedeemEnrollCodeFull(ctx, tgt.URL, tgt.EnrollCode, localName)
			if err != nil {
				writeJSON(w, http.StatusBadGateway, errBody(err.Error()))
				return
			}
			tgt.Token = res.Token
			if serverName == "" {
				serverName = res.ServerName
			}
		}
		if tgt.Token == "" {
			writeJSON(w, http.StatusBadRequest, errBody("missing pairing code or owner token"))
			return
		}
		client := connect.NewClient(tgt.URL, tgt.Token)
		capResp, err := client.Share(ctx)
		if err != nil {
			writeJSON(w, http.StatusBadGateway, errBody("could not verify remote server: "+err.Error()))
			return
		}
		if !capResp.All {
			writeJSON(w, http.StatusForbidden, errBody("only owner-paired servers can be connected"))
			return
		}
		alts := client.Addresses(ctx)
		entry, err := connect.SaveRemote(tgt.URL, tgt.Token, serverName, alts)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, errBody(err.Error()))
			return
		}
		lg.Act("act.remotes", actorOf(r.Context()), entry.ID, diag.OK, "paired remote server", "action", "add")
		writeJSON(w, http.StatusOK, map[string]any{"remote": entry})

	case http.MethodPatch:
		var req struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, errBody("bad json"))
			return
		}
		entry, err := connect.RenameRemote(req.ID, req.Name)
		if err != nil {
			if strings.Contains(err.Error(), "not found") {
				writeJSON(w, http.StatusNotFound, errBody(err.Error()))
				return
			}
			writeJSON(w, http.StatusBadRequest, errBody(err.Error()))
			return
		}
		lg.Act("act.remotes", actorOf(r.Context()), entry.ID, diag.OK, "renamed remote server", "action", "rename")
		writeJSON(w, http.StatusOK, map[string]any{"remote": entry})

	case http.MethodDelete:
		id := strings.TrimSpace(r.URL.Query().Get("id"))
		if id == "" {
			writeJSON(w, http.StatusBadRequest, errBody("missing id"))
			return
		}
		removed, err := connect.RemoveRemote(id)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, errBody(err.Error()))
			return
		}
		if !removed {
			writeJSON(w, http.StatusNotFound, errBody("remote not found"))
			return
		}
		s.remoteRoutes.delete(id)
		lg.Act("act.remotes", actorOf(r.Context()), id, diag.OK, "removed remote server", "action", "remove")
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})

	default:
		writeJSON(w, http.StatusMethodNotAllowed, errBody("method not allowed"))
	}
}

func (s *Server) probeRemotes(ctx context.Context, list []remoteSummary) {
	var wg sync.WaitGroup
	tr := s.sharedRemoteTransport()
	for i := range list {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			list[idx].Probed = true
			entry, tok, ok := connect.FindRemote(list[idx].ID)
			if !ok || tok == "" {
				list[idx].Error = "not paired"
				return
			}
			candidates := s.remoteCandidates(entry)
			perTry := remoteProbeTimeoutSingle
			if len(candidates) > 1 {
				perTry = remoteProbeTimeoutMulti
			}
			probeClient := &http.Client{Transport: tr, Timeout: perTry}
			lastErr := "unreachable"
			for _, cand := range candidates {
				pctx, cancel := context.WithTimeout(ctx, perTry)
				req, err := http.NewRequestWithContext(pctx, http.MethodGet, cand+"/api/agents", nil)
				if err != nil {
					cancel()
					lastErr = err.Error()
					continue
				}
				req.Header.Set("Authorization", "Bearer "+tok)
				resp, err := probeClient.Do(req)
				if err != nil {
					cancel()
					lastErr = "unreachable"
					continue
				}
				if resp.StatusCode != http.StatusOK {
					statusErr := http.StatusText(resp.StatusCode)
					resp.Body.Close()
					cancel()
					lastErr = statusErr
					if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
						break
					}
					continue
				}
				var agents []struct {
					Status string `json:"status"`
				}
				decErr := json.NewDecoder(io.LimitReader(resp.Body, remoteProbeMaxBytes)).Decode(&agents)
				resp.Body.Close()
				cancel()
				if decErr != nil {
					lastErr = "invalid response"
					continue
				}
				s.remoteRoutes.set(entry.ID, cand)
				list[idx].Online = true
				list[idx].Error = ""
				list[idx].Total = len(agents)
				for _, a := range agents {
					switch strings.ToLower(a.Status) {
					case "waiting":
						list[idx].Waiting++
					case "working":
						list[idx].Working++
					default:
						list[idx].Idle++
					}
				}
				return
			}
			list[idx].Error = lastErr
		}(i)
	}
	wg.Wait()
}

type remoteFailoverTransport struct {
	base       http.RoundTripper
	candidates []*url.URL
	rest       string
	remoteID   string
	cache      *remoteRouteCache
}

func (t *remoteFailoverTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	rt := t.base
	if rt == nil {
		rt = http.DefaultTransport
	}
	var lastErr error
	for i, cand := range t.candidates {
		attempt := req
		if i > 0 {
			if req.Body != nil && req.Body != http.NoBody && req.GetBody == nil {
				break
			}
			attempt = req.Clone(req.Context())
			if req.GetBody != nil {
				body, err := req.GetBody()
				if err != nil {
					break
				}
				attempt.Body = body
			}
		}
		basePath := strings.TrimRight(cand.Path, "/")
		attempt.URL.Scheme = cand.Scheme
		attempt.URL.Host = cand.Host
		attempt.URL.Path = basePath + t.rest
		attempt.URL.RawPath = ""
		attempt.Host = cand.Host
		resp, err := rt.RoundTrip(attempt)
		if err == nil {
			t.cache.set(t.remoteID, cand.String())
			return resp, nil
		}
		lastErr = err
		if req.Context().Err() != nil {
			break
		}
	}
	return nil, lastErr
}

// handleRemoteProxy forwards owner-authenticated /api/remote/<id>/api/* requests to
// a saved remote server from remotes.json, injecting that remote's owner token,
// failing over across saved alternate URLs on dial errors, translating upstream 401
// responses to 502 so local browser credentials are never cleared, and flushing SSE
// responses immediately.
func (s *Server) handleRemoteProxy(w http.ResponseWriter, r *http.Request) {
	if callerScope(r.Context()) == scopeGuest {
		writeJSON(w, http.StatusForbidden, errBody("not allowed for a guest connection"))
		return
	}
	trimmed := strings.TrimPrefix(r.URL.Path, "/api/remote/")
	slash := strings.IndexByte(trimmed, '/')
	if slash <= 0 {
		writeJSON(w, http.StatusNotFound, errBody("missing remote path"))
		return
	}
	id := trimmed[:slash]
	rest := trimmed[slash:]
	if !strings.HasPrefix(rest, "/api/") {
		writeJSON(w, http.StatusNotFound, errBody("only /api/* paths may be proxied"))
		return
	}
	// Block recursive proxying through another host's remote endpoints.
	if rest == "/api/remotes" || strings.HasPrefix(rest, "/api/remote/") {
		writeJSON(w, http.StatusBadRequest, errBody("recursive remote proxying is not allowed"))
		return
	}
	entry, tok, ok := connect.FindRemote(id)
	if !ok || tok == "" {
		writeJSON(w, http.StatusNotFound, errBody("remote server not found"))
		return
	}
	var candidates []*url.URL
	for _, raw := range s.remoteCandidates(entry) {
		u, err := url.Parse(raw)
		if err == nil && u.Scheme != "" && u.Host != "" {
			candidates = append(candidates, u)
		}
	}
	if len(candidates) == 0 {
		writeJSON(w, http.StatusBadGateway, errBody("invalid remote server url"))
		return
	}

	var streamOpenOp, streamCloseOp string
	switch rest {
	case "/api/events":
		streamOpenOp, streamCloseOp = "live_open", "live_close"
	case "/api/attach":
		streamOpenOp, streamCloseOp = "attach_open", "attach_close"
	}
	var streamMu sync.Mutex
	var streamOpened bool
	var streamOpenedAt time.Time

	targetURL := candidates[0]
	basePath := strings.TrimRight(targetURL.Path, "/")
	proxy := &httputil.ReverseProxy{
		FlushInterval: -1,
		Transport: &remoteFailoverTransport{
			base:       s.sharedRemoteTransport(),
			candidates: candidates,
			rest:       rest,
			remoteID:   entry.ID,
			cache:      &s.remoteRoutes,
		},
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(targetURL)
			pr.Out.URL.Path = basePath + rest
			pr.Out.URL.RawPath = ""
			pr.Out.URL.RawQuery = r.URL.RawQuery
			pr.Out.Host = targetURL.Host
			pr.Out.Header.Del("Cookie")
			pr.Out.Header.Set("Authorization", "Bearer "+tok)
		},
		ModifyResponse: func(resp *http.Response) error {
			if resp.StatusCode == http.StatusUnauthorized {
				// Never pass an upstream 401 back to the browser as 401 — the browser
				// treats 401 as its local owner token being revoked and logs out.
				_, _ = io.Copy(io.Discard, resp.Body)
				_ = resp.Body.Close()
				body := []byte(`{"error":"remote server credentials rejected; re-pair this remote","remote_auth_error":true}`)
				resp.StatusCode = http.StatusBadGateway
				resp.Status = "502 Bad Gateway"
				resp.Body = io.NopCloser(bytes.NewReader(body))
				resp.ContentLength = int64(len(body))
				resp.Header.Set("Content-Type", "application/json")
				resp.Header.Set("Content-Length", strconv.Itoa(len(body)))
				return nil
			}
			if streamOpenOp != "" && resp.StatusCode < http.StatusBadRequest {
				streamMu.Lock()
				if !streamOpened {
					streamOpened = true
					streamOpenedAt = time.Now()
					s.recordAccess(r, streamOpenOp, resp.StatusCode, 0)
				}
				streamMu.Unlock()
			}
			return nil
		},
		ErrorHandler: func(rw http.ResponseWriter, req *http.Request, proxyErr error) {
			if req.Context().Err() != nil {
				return
			}
			writeJSON(rw, http.StatusBadGateway, errBody("remote server unreachable: "+proxyErr.Error()))
		},
	}
	defer func() {
		streamMu.Lock()
		opened := streamOpened
		openedAt := streamOpenedAt
		streamMu.Unlock()
		if opened {
			s.recordAccess(r, streamCloseOp, http.StatusOK, time.Since(openedAt))
		}
	}()
	proxy.ServeHTTP(w, r)
}
