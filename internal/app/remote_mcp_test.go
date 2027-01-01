package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/chenchaoyi/gtmux/internal/relay"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type assistantFixture struct {
	*remoteResource
	cfg remotePolicy
}

func (f *assistantFixture) save(t *testing.T) {
	t.Helper()
	data, err := json.Marshal(f.cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f.path, data, 0600); err != nil {
		t.Fatal(err)
	}
}

func setupAssistant(t *testing.T) *assistantFixture {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	const issuer = "https://auth.example.test"
	const resource = "https://example.test/mcp"
	provider := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, pass, ok := r.BasicAuth()
		if r.Method != "POST" || !ok || user != "checker" || pass != "fixture-secret" || r.URL.Path != "/inspect" || r.FormValue("token_type_hint") != "access_token" {
			t.Error("unexpected introspection")
			w.WriteHeader(403)
			return
		}
		token := r.FormValue("token")
		claims := map[string]any{"iss": issuer, "active": true, "exp": time.Now().Unix() + 500, "aud": []string{resource}, "sub": "owner", "client_id": "first", "gtmux_conversation": "one", "scope": strings.Join(assistantScopes, " ")}
		switch token {
		case "fixture-token":
		case "inactive":
			claims["active"] = false
		case "expired":
			claims["exp"] = time.Now().Unix()
		case "future":
			claims["nbf"] = time.Now().Unix() + 20
		case "no-exp":
			delete(claims, "exp")
		case "foreign":
			claims["iss"] = "https://elsewhere.test"
		case "wrong-resource":
			claims["aud"] = "https://example.test/"
		case "wrong-client":
			claims["client_id"] = "unknown"
		case "wrong-person":
			claims["sub"] = "other"
		case "other-client":
			claims["client_id"] = "second"
		case "other-conversation":
			claims["gtmux_conversation"] = "two"
		case "no-conversation":
			delete(claims, "gtmux_conversation")
		case "read":
			claims["scope"] = assistantRead
			claims["aud"] = resource
		case "no-read":
			claims["scope"] = assistantReport
		case "redirect":
			http.Redirect(w, r, "/leaked", http.StatusTemporaryRedirect)
			return
		default:
			w.WriteHeader(500)
			return
		}
		_ = json.NewEncoder(w).Encode(claims)
	}))
	t.Cleanup(provider.Close)
	path := filepath.Join(t.TempDir(), "policy.json")
	f := &assistantFixture{&remoteResource{path: path}, remotePolicy{remoteEndpoint{9080, resource, issuer, provider.URL + "/inspect", "checker", "fixture-secret"}, []remoteGrant{
		{"phone", "first", "owner", []string{assistantRead, assistantInbox, assistantReport}},
		{"tablet", "second", "owner", assistantScopes},
	}}}
	f.save(t)
	s, err := newRemoteResource(path, provider.Client().Transport)
	if err != nil {
		t.Fatal(err)
	}
	f.remoteResource = s
	return f
}

func (f *assistantFixture) request(token, body string) *http.Request {
	r := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:9080/mcp", strings.NewReader(body))
	r.Header.Set("Accept", "application/json, text/event-stream")
	r.Header.Set("Content-Type", "application/json")
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	return r
}

func (f *assistantFixture) send(t *testing.T, r *http.Request, code int) *httptest.ResponseRecorder {
	t.Helper()
	w := httptest.NewRecorder()
	f.ServeHTTP(w, r)
	if w.Code != code || strings.Contains(w.Body.String(), "fixture-secret") || strings.Contains(w.Body.String(), "fixture-token") {
		t.Fatalf("unexpected response %d: %.320s", w.Code, w.Body.String())
	}
	return w
}

const listAssistantTools = `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}`

func (f *assistantFixture) call(t *testing.T, token, name, args string, fail bool) string {
	t.Helper()
	body := `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"gtmux_` + name + `","arguments":` + args + `}}`
	w := f.send(t, f.request(token, body), 200)
	var response struct {
		Error  json.RawMessage `json:"error"`
		Result struct {
			IsError bool            `json:"isError"`
			Data    json.RawMessage `json:"structuredContent"`
		} `json:"result"`
	}
	if json.Unmarshal(w.Body.Bytes(), &response) != nil || fail != (response.Error != nil || response.Result.IsError) || (!fail && response.Result.Data == nil) {
		t.Fatalf("tool %s: %.350s", name, w.Body.String())
	}
	return string(response.Result.Data)
}

func TestRAC001RemoteAuthorization(t *testing.T) {
	f := setupAssistant(t)
	for _, path := range []string{assistantMetadata, assistantMetadata + "/mcp"} {
		w := f.send(t, httptest.NewRequest("GET", "http://127.0.0.1:9080"+path, nil), 200)
		if !strings.Contains(w.Body.String(), f.cfg.Issuer) || !strings.Contains(w.Body.String(), f.cfg.Resource) || strings.Contains(w.Body.String(), "checker") {
			t.Fatal(w.Body.String())
		}
	}
	for _, token := range []string{"", "inactive", "expired", "future", "no-exp", "foreign", "wrong-resource", "wrong-client", "wrong-person", "no-read"} {
		w := f.send(t, f.request(token, listAssistantTools), 401)
		if !strings.Contains(w.Header().Get("WWW-Authenticate"), "https://example.test"+assistantMetadata+"/mcp") {
			t.Fatal("missing resource discovery")
		}
	}
	f.send(t, f.request("redirect", listAssistantTools), 503)
	f.send(t, f.request("outage", listAssistantTools), 503)
	f.send(t, f.request("fixture-token", `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"example","version":"1"}}}`), 200)
}

// Exercise MCP negotiation and discovery through a real loopback transport.
// The fixture acts as the upstream proxy, with no external credentials.
func (f *assistantFixture) connect(t *testing.T) *mcp.ClientSession {
	t.Helper()
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Host = "127.0.0.1:9080"
		r.Header.Set("Authorization", "Bearer fixture-token")
		f.ServeHTTP(w, r)
	}))
	t.Cleanup(proxy.Close)
	client := mcp.NewClient(&mcp.Implementation{Name: "fixture", Version: "1"}, nil)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	t.Cleanup(cancel)
	sess, err := client.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: proxy.URL + "/mcp", HTTPClient: proxy.Client(), DisableStandaloneSSE: true, MaxRetries: -1}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sess.Close() })
	return sess
}

func TestRAC002ScopeAndRevocation(t *testing.T) {
	f := setupAssistant(t)
	for _, test := range []struct {
		token              string
		count              int
		report, ask, inbox bool
	}{
		{"read", 2, false, false, false}, {"no-conversation", 3, true, false, false}, {"fixture-token", 5, true, false, true}, {"other-client", 6, true, true, true},
	} {
		r := f.request(test.token, listAssistantTools)
		r.Header.Set("X-Conversation-ID", "one")
		w := f.send(t, r, 200)
		s := w.Body.String()
		if strings.Count(s, `"name":"gtmux_`) != test.count || strings.Contains(s, "gtmux_hq_report") != test.report || strings.Contains(s, "gtmux_hq_ask") != test.ask || strings.Contains(s, "gtmux_hq_read") != test.inbox || strings.Contains(s, "gtmux_hq_inbox") != test.inbox {
			t.Fatalf("%s: %.400s", test.token, s)
		}
	}
	f.call(t, "no-conversation", "hq_read", `{"id":"sample"}`, true)
	f.call(t, "read", "hq_report", `{"id":"sample","body":"unauthorized"}`, true)
	if s := f.call(t, "no-conversation", "context", "{}", false); !strings.Contains(s, `"can_read_replies":false`) {
		t.Fatal(s)
	}
	client := f.connect(t)
	tools, err := client.ListTools(t.Context(), nil)
	if err != nil || len(tools.Tools) != 5 {
		t.Fatalf("discovery failed: %v", err)
	}
	for _, tool := range tools.Tools {
		want := []string{assistantRead}
		switch tool.Name {
		case "gtmux_hq_inbox", "gtmux_hq_read":
			want = append(want, assistantInbox)
		case "gtmux_hq_report":
			want = append(want, assistantReport)
		}
		declared, _ := json.Marshal(tool.Meta["securitySchemes"])
		expected, _ := json.Marshal([]map[string]any{{"type": "oauth2", "scopes": want}})
		if string(declared) != string(expected) {
			t.Fatalf("%s declared %s", tool.Name, declared)
		}
	}
	if s := callAgentTool(t, client, "context", noArgs{}, false); !strings.Contains(s, "remote") {
		t.Fatal(s)
	}
	f.cfg.Grants = f.cfg.Grants[1:]
	f.save(t)
	if _, err := client.ListTools(t.Context(), nil); err == nil {
		t.Fatal("existing client retained access")
	}
	f.send(t, f.request("fixture-token", listAssistantTools), 401)
	f.send(t, f.request("other-client", listAssistantTools), 200)
	if len(relay.List()) != 0 {
		t.Fatal("unexpected writes")
	}
}

func TestRAC003ConversationBoundary(t *testing.T) {
	f := setupAssistant(t)
	const message = `{"id":"same-id","body":"only for HQ"}`
	const read = `{"id":"same-id"}`
	for range 2 {
		if s := f.call(t, "fixture-token", "hq_report", message, false); strings.Contains(s, "only for HQ") || !strings.Contains(s, "pending") || strings.Contains(s, "rm-") {
			t.Fatal(s)
		}
	}
	f.call(t, "fixture-token", "hq_report", `{"id":"same-id","body":"different content"}`, true)
	f.call(t, "fixture-token", "hq_report", `{"id":"../bad","body":"wrong ID"}`, true)
	f.call(t, "fixture-token", "hq_report", `{"id":"large","body":"`+strings.Repeat("a", 4097)+`"}`, true)
	rows := relay.List()
	if len(rows) != 1 {
		t.Fatal("duplicate or invalid write")
	}
	r := rows[0]
	if r.Agent != relay.RemoteAgent || r.Pane != "" || r.For != "hq" || relay.SourceMatches(r, relay.Source{Agent: "codex", HomeID: r.HomeID, ThreadID: r.ThreadID}) {
		t.Fatal("unsafe remote source")
	}
	if _, err := relay.Claim(r.ID); err != nil {
		t.Fatal(err)
	}
	reply, err := relay.Resolve(r.ID, "private answer")
	if err != nil || reply.ReplyChannel != "inbox" || deliverRelayReply(r.ID) != 0 {
		t.Fatal("remote reply requires inbox")
	}
	for _, token := range []string{"other-client", "other-conversation"} {
		f.call(t, token, "hq_read", read, true)
		f.call(t, token, "hq_report", message, false)
		if s := f.call(t, token, "hq_inbox", "{}", false); strings.Contains(s, "same-id") {
			t.Fatal(s)
		}
		if s := f.call(t, token, "hq_read", read, false); strings.Contains(s, "private answer") {
			t.Fatal("reply leaked")
		}
	}
	if len(relay.List()) != 3 {
		t.Fatal("request identities collided")
	}
	if s := f.call(t, "fixture-token", "hq_inbox", "{}", false); !strings.Contains(s, "same-id") || strings.Contains(s, "private answer") {
		t.Fatal(s)
	}
	if s := f.call(t, "fixture-token", "hq_read", read, false); !strings.Contains(s, "private answer") {
		t.Fatal(s)
	}
	saved, err := relay.Get(r.ID)
	if err != nil || saved.Delivered || saved.ReplyAttempt != "" || saved.FetchedAt == 0 {
		t.Fatal("unexpected delivery state")
	}
}

func TestRAC004PrivateTransport(t *testing.T) {
	f := setupAssistant(t)
	r := f.request("unused", listAssistantTools)
	r.Header.Set("Origin", "https://example.test")
	f.send(t, r, 403)
	r = f.request("unused", listAssistantTools)
	r.Host = "outside.test"
	f.send(t, r, 403)
	r = f.request("unused", listAssistantTools)
	r.URL.RawQuery = "key=1"
	f.send(t, r, 403)
	for _, length := range []int64{-1, 100000} {
		r = f.request("unused", strings.Repeat("a", 100000))
		r.ContentLength = length
		f.send(t, r, 413)
	}
	checkInvalid := func(path string) {
		t.Helper()
		if _, err := privatePolicy(path); err == nil {
			t.Fatal("accepted invalid policy")
		}
	}
	link := filepath.Join(t.TempDir(), "link")
	checkInvalid(link)
	if err := os.Symlink(f.path, link); err != nil {
		t.Fatal(err)
	}
	checkInvalid(link)
	if err := os.Chmod(f.path, 0644); err != nil {
		t.Fatal(err)
	}
	checkInvalid(f.path)
	f.send(t, f.request("fixture-token", listAssistantTools), 401)
	if err := os.Chmod(f.path, 0600); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(f.path)
	if err != nil {
		t.Fatal(err)
	}
	for _, change := range [][2]string{{"https://", "http://"}, {"9080", "80"}, {"phone", "tablet"}, {"gtmux.ask", "gtmux.admin"}, {"/mcp", "/mcp?token=leak"}, {"{", `{"bind":"0.0.0.0",`}, {"checker", ""}} {
		if err := os.WriteFile(f.path, []byte(strings.Replace(string(data), change[0], change[1], 1)), 0600); err != nil {
			t.Fatal(err)
		}
		checkInvalid(f.path)
	}
}

type policyTestTransport func(*http.Request) (*http.Response, error)

func (rt policyTestTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return rt(req)
}

func TestRAC008PolicyBeforeIntrospection(t *testing.T) {
	f := setupAssistant(t)
	initial := f.cfg
	transport := f.client.Transport
	calls := 0
	revoke := false
	f.client.Transport = policyTestTransport(func(req *http.Request) (*http.Response, error) {
		calls++
		resp, err := transport.RoundTrip(req)
		if revoke {
			f.cfg.Grants = nil
			f.save(t)
		}
		return resp, err
	})
	check := func(code, expected int) {
		t.Helper()
		f.send(t, f.request("fixture-token", listAssistantTools), code)
		if calls != expected {
			t.Errorf("got %d introspections, want %d", calls, expected)
		}
	}
	f.cfg.Secret = "rotated"
	f.save(t)
	check(401, 0)
	f.cfg = initial
	f.cfg.Grants = nil
	f.save(t)
	check(401, 0)
	if err := os.Remove(f.path); err != nil {
		t.Fatal(err)
	}
	check(401, 0)
	f.cfg = initial
	f.save(t)
	revoke = true
	check(401, 1)
	revoke = false
	check(401, 1)
	f.cfg = initial
	f.save(t)
	check(200, 2)
}

func TestRAC009GrantedScopeDiscovery(t *testing.T) {
	f := setupAssistant(t)
	initial := f.cfg
	check := func(code int, expected ...string) {
		t.Helper()
		f.save(t)
		for _, path := range []string{assistantMetadata, assistantMetadata + "/mcp"} {
			w := f.send(t, httptest.NewRequest("GET", "http://127.0.0.1:9080"+path, nil), code)
			if code != 200 {
				if w.Body.Len() != 0 {
					t.Fatal("stale metadata")
				}
				continue
			}
			var data struct {
				Scopes []string `json:"scopes_supported"`
			}
			if json.Unmarshal(w.Body.Bytes(), &data) != nil || data.Scopes == nil || strings.Join(data.Scopes, " ") != strings.Join(expected, " ") {
				t.Errorf("scopes = %v, want %v", data.Scopes, expected)
			}
			for _, field := range []string{"first", "owner", "phone", "checker"} {
				if strings.Contains(w.Body.String(), field) {
					t.Fatal("private policy in metadata")
				}
			}
		}
	}
	f.cfg.Grants = []remoteGrant{initial.Grants[0]}
	f.cfg.Grants[0].Scopes = []string{assistantReport}
	check(503) // A report grant requires read access.
	f.cfg.Grants[0].Scopes = []string{assistantReport, assistantRead}
	check(200, assistantRead, assistantReport)
	f.cfg.Grants[0].Scopes = []string{assistantRead}
	check(200, assistantRead)
	f.cfg.Grants = append(f.cfg.Grants, initial.Grants[1])
	check(200, assistantScopes...)
	f.cfg.Grants = nil
	check(200)
	f.cfg.Issuer = "https://other.example.test"
	check(503)
}
