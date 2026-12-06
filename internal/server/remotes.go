package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/chenchaoyi/gtmux/internal/connect"
	"github.com/chenchaoyi/gtmux/internal/diag"
)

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
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})

	default:
		writeJSON(w, http.StatusMethodNotAllowed, errBody("method not allowed"))
	}
}

func (s *Server) probeRemotes(ctx context.Context, list []remoteSummary) {
	var wg sync.WaitGroup
	probeClient := &http.Client{Timeout: 4 * time.Second}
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
			pctx, cancel := context.WithTimeout(ctx, 4*time.Second)
			defer cancel()
			req, err := http.NewRequestWithContext(pctx, http.MethodGet, strings.TrimRight(entry.URL, "/")+"/api/agents", nil)
			if err != nil {
				list[idx].Error = err.Error()
				return
			}
			req.Header.Set("Authorization", "Bearer "+tok)
			resp, err := probeClient.Do(req)
			if err != nil {
				list[idx].Error = "unreachable"
				return
			}
			defer resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				list[idx].Error = http.StatusText(resp.StatusCode)
				return
			}
			var agents []struct {
				Status string `json:"status"`
			}
			if err := json.NewDecoder(resp.Body).Decode(&agents); err != nil {
				list[idx].Error = "invalid response"
				return
			}
			list[idx].Online = true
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
		}(i)
	}
	wg.Wait()
}

// handleRemoteProxy forwards owner-authenticated /api/remote/<id>/api/* requests to
// a saved remote server from remotes.json, injecting that remote's owner token and
// flushing SSE responses immediately.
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
	targetURL, err := url.Parse(strings.TrimRight(entry.URL, "/"))
	if err != nil || targetURL.Scheme == "" || targetURL.Host == "" {
		writeJSON(w, http.StatusBadGateway, errBody("invalid remote server url"))
		return
	}

	basePath := strings.TrimRight(targetURL.Path, "/")
	proxy := &httputil.ReverseProxy{
		FlushInterval: -1,
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(targetURL)
			pr.Out.URL.Path = basePath + rest
			pr.Out.URL.RawPath = ""
			pr.Out.URL.RawQuery = r.URL.RawQuery
			pr.Out.Host = targetURL.Host
			pr.Out.Header.Del("Cookie")
			pr.Out.Header.Set("Authorization", "Bearer "+tok)
		},
		ErrorHandler: func(rw http.ResponseWriter, req *http.Request, proxyErr error) {
			if req.Context().Err() != nil {
				return
			}
			writeJSON(rw, http.StatusBadGateway, errBody("remote server unreachable: "+proxyErr.Error()))
		},
	}
	proxy.ServeHTTP(w, r)
}
