package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/chenchaoyi/gtmux/internal/i18n"
	"github.com/chenchaoyi/gtmux/internal/relay"
	"github.com/chenchaoyi/gtmux/internal/state"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	assistantRead     = "gtmux.read"
	assistantInbox    = "gtmux.inbox"
	assistantReport   = "gtmux.report"
	assistantAsk      = "gtmux.ask"
	assistantMetadata = "/.well-known/oauth-protected-resource"
)

var assistantScopes = []string{assistantRead, assistantReport, assistantAsk, assistantInbox}
var assistantID = regexp.MustCompile(`^[A-Za-z0-9_-]{3,40}$`)

type remoteGrant struct {
	ID      string   `json:"id"`
	Client  string   `json:"client_id"`
	Subject string   `json:"sub"`
	Scopes  []string `json:"scopes"`
}

type remoteEndpoint struct {
	Port          int    `json:"port"`
	Resource      string `json:"resource"`
	Issuer        string `json:"issuer"`
	Introspection string `json:"introspection_endpoint"`
	Username      string `json:"introspection_client_id"`
	Secret        string `json:"introspection_client_secret"`
}

type remotePolicy struct {
	remoteEndpoint
	Grants []remoteGrant `json:"grants"`
}

var errPolicy = errors.New("invalid remote policy")

func privatePolicy(path string) (remotePolicy, error) {
	var cfg remotePolicy
	if !filepath.IsAbs(path) {
		return cfg, errPolicy
	}
	file, err := state.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return cfg, errPolicy
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 || info.Sys().(*syscall.Stat_t).Uid != uint32(os.Geteuid()) {
		return cfg, errPolicy
	}
	data, err := io.ReadAll(io.LimitReader(file, 65537))
	if err != nil || len(data) > 65536 {
		return cfg, errPolicy
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if dec.Decode(&cfg) != nil || dec.Decode(new(any)) != io.EOF || cfg.Port < 1024 || cfg.Port > 65535 || cfg.Username == "" || cfg.Secret == "" || strings.Contains(cfg.Username, ":") {
		return cfg, errPolicy
	}
	if cfg.Resource == cfg.Issuer || cfg.Resource == cfg.Introspection {
		return cfg, errPolicy
	}
	for _, raw := range []string{cfg.Resource, cfg.Issuer, cfg.Introspection} {
		u, err := url.Parse(raw)
		if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || strings.ContainsAny(raw, "?#") || u.String() != raw || (raw == cfg.Resource && u.EscapedPath() != "/mcp") {
			return cfg, errPolicy
		}
	}
	for i, g := range cfg.Grants {
		if !assistantID.MatchString(g.ID) || g.Client == "" || g.Subject == "" || !slices.Contains(g.Scopes, assistantRead) {
			return cfg, errPolicy
		}
		for _, scope := range g.Scopes {
			if !slices.Contains(assistantScopes, scope) {
				return cfg, errPolicy
			}
		}
		for _, prev := range cfg.Grants[:i] {
			if prev.ID == g.ID || (prev.Client == g.Client && prev.Subject == g.Subject) {
				return cfg, errPolicy
			}
		}
	}
	return cfg, nil
}

type remoteToken struct {
	Active       bool            `json:"active"`
	Expires      int64           `json:"exp"`
	NotBefore    int64           `json:"nbf"`
	Issuer       string          `json:"iss"`
	Audience     json.RawMessage `json:"aud"`
	Subject      string          `json:"sub"`
	Client       string          `json:"client_id"`
	Scope        string          `json:"scope"`
	Conversation string          `json:"gtmux_conversation"`
}

func (v remoteToken) forResource(resource string) bool {
	var single string
	var list []string
	return json.Unmarshal(v.Audience, &single) == nil && single == resource || json.Unmarshal(v.Audience, &list) == nil && slices.Contains(list, resource)
}

type remoteResource struct {
	path     string
	endpoint remoteEndpoint
	client   *http.Client
	slots    chan struct{}
}

func newRemoteResource(path string, transport http.RoundTripper) (*remoteResource, error) {
	cfg, err := privatePolicy(path)
	if err != nil {
		return nil, err
	}
	client := &http.Client{Transport: transport, Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return &remoteResource{path, cfg.remoteEndpoint, client, make(chan struct{}, 16)}, nil
}

// Grants are live. An endpoint change requires a restart so that a token
// can never be routed to an unreviewed destination by a file update.
func (s *remoteResource) currentPolicy() (remotePolicy, bool) {
	cfg, err := privatePolicy(s.path)
	return cfg, err == nil && cfg.remoteEndpoint == s.endpoint
}

func (cfg remotePolicy) advertisedScopes() []string {
	scopes := make([]string, 0, len(assistantScopes))
	for _, scope := range assistantScopes {
		for _, grant := range cfg.Grants {
			if slices.Contains(grant.Scopes, scope) {
				scopes = append(scopes, scope)
				break
			}
		}
	}
	return scopes
}

func (s *remoteResource) introspect(ctx context.Context, token string) (remoteToken, error) {
	var result remoteToken
	form := url.Values{"token": {token}, "token_type_hint": {"access_token"}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.endpoint.Introspection, strings.NewReader(form.Encode()))
	if err != nil {
		return result, errPolicy
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	req.SetBasicAuth(url.QueryEscape(s.endpoint.Username), url.QueryEscape(s.endpoint.Secret))
	response, err := s.client.Do(req)
	if err != nil {
		return result, errPolicy
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return result, errPolicy
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, 32769))
	if err != nil || len(body) > 32768 || json.Unmarshal(body, &result) != nil {
		return result, errPolicy
	}
	return result, nil
}

type remotePrincipal struct {
	source callerIdentity
	scopes []string
}

func (s *remoteResource) authorize(t remoteToken) (remotePrincipal, bool) {
	now := time.Now().Unix()
	if !t.Active || t.Expires <= now || t.NotBefore > now || t.Issuer != s.endpoint.Issuer || !t.forResource(s.endpoint.Resource) {
		return remotePrincipal{}, false
	}
	// A grant may have been withdrawn during introspection.
	cfg, ok := s.currentPolicy()
	if !ok {
		return remotePrincipal{}, false
	}
	for _, g := range cfg.Grants {
		if g.Subject != t.Subject || g.Client != t.Client {
			continue
		}
		var scopes []string
		for _, scope := range strings.Fields(t.Scope) {
			if slices.Contains(g.Scopes, scope) && (scope != assistantInbox || strings.TrimSpace(t.Conversation) != "") {
				scopes = append(scopes, scope)
			}
		}
		if !slices.Contains(scopes, assistantRead) {
			break
		}
		// An issuer-provided conversation partitions the ledger. No caller-supplied
		// tool argument, HTTP session ID or forwarded header can choose this identity.
		key, _ := json.Marshal([]string{t.Issuer, cfg.Resource, g.ID, t.Client, t.Subject, t.Conversation})
		digest := sha256.Sum256(key)
		source := callerIdentity{Agent: relay.RemoteAgent, HomeID: g.ID, ThreadID: fmt.Sprintf("%x", digest[:16]), Session: "remote-" + g.ID}
		return remotePrincipal{source, scopes}, true
	}
	return remotePrincipal{}, false
}

func (s *remoteResource) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if len(r.Header.Values("Origin")) != 0 || r.URL.RawQuery != "" || r.Host != net.JoinHostPort("127.0.0.1", fmt.Sprint(s.endpoint.Port)) {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	e := s.endpoint
	if r.URL.Path == assistantMetadata+"/mcp" || r.URL.Path == assistantMetadata {
		if r.Method != http.MethodGet {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		cfg, ok := s.currentPolicy()
		if !ok {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"resource": e.Resource, "authorization_servers": []string{e.Issuer}, "scopes_supported": cfg.advertisedScopes(), "bearer_methods_supported": []string{"header"}})
		return
	}
	if r.URL.Path != "/mcp" {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	if r.ContentLength > 96<<10 {
		w.WriteHeader(http.StatusRequestEntityTooLarge)
		return
	}
	scheme, token, _ := strings.Cut(r.Header.Get("Authorization"), " ")
	reject := func() {
		w.Header().Set("WWW-Authenticate", fmt.Sprintf(`Bearer resource_metadata="%s%s/mcp", scope="%s"`, strings.TrimSuffix(e.Resource, "/mcp"), assistantMetadata, assistantRead))
		w.WriteHeader(http.StatusUnauthorized)
	}
	if len(r.Header.Values("Authorization")) != 1 || !strings.EqualFold(scheme, "Bearer") || token == "" || len(token) > 8192 || strings.ContainsAny(token, " \t,") {
		reject()
		return
	}
	select {
	case s.slots <- struct{}{}:
		defer func() { <-s.slots }()
	default:
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 96<<10))
	if err != nil {
		w.WriteHeader(http.StatusRequestEntityTooLarge)
		return
	}
	r.Body = io.NopCloser(bytes.NewReader(body))
	if cfg, ok := s.currentPolicy(); !ok || len(cfg.Grants) == 0 {
		reject()
		return
	}
	t, err := s.introspect(r.Context(), token)
	if err != nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	p, ok := s.authorize(t)
	if !ok {
		reject()
		return
	}
	srv := p.server()
	handler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return srv }, &mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true, MaxRequestBodyBytes: 96 << 10})
	handler.ServeHTTP(w, r)
}

func runRemoteMCP(path string) int {
	resource, err := newRemoteResource(path, nil)
	if err != nil {
		i18n.Sae("Check the private MCP policy and its file permissions.", "请检查 MCP 授权文件及其权限。")
		return 1
	}
	addr := net.JoinHostPort("127.0.0.1", fmt.Sprint(resource.endpoint.Port))
	server := http.Server{Addr: addr, Handler: resource, ReadTimeout: 12 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 45 * time.Second, MaxHeaderBytes: 16 << 10}
	if err = server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		i18n.Sae("Could not start the local MCP listener.", "无法启动本机 MCP 监听服务。")
		return 1
	}
	return 0
}
