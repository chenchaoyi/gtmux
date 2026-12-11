package connect

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// maxRemoteJSONBytes bounds upstream JSON response decoding so a malicious or
// broken remote server cannot exhaust client memory.
const maxRemoteJSONBytes int64 = 2 << 20

// Agent is the subset of `gtmux agents --json` the attach client needs to pick a pane.
type Agent struct {
	PaneID  string `json:"pane_id"`
	Session string `json:"session"`
	Agent   string `json:"agent"`
	Status  string `json:"status"`
	Task    string `json:"task"`
	Loc     string `json:"loc"`
	Source  string `json:"source,omitempty"` // "tmux" | "native"
}

// Cap mirrors GET /api/share — the caller's own scope. All ⇒ owner (full); else a
// guest scoped to ViewPanes/Panes.
type Cap struct {
	Input     bool     `json:"input"`
	All       bool     `json:"all"`
	Panes     []string `json:"panes"`
	ViewPanes []string `json:"view_panes"`
}

// Client is a small consumer of the serve HTTP contract (reachability + scope + the
// pane list) used to set up an attach. The attach stream itself is a WebSocket (see
// attach.go), not one of these request/response calls.
type Client struct {
	base  string
	token string
	http  *http.Client
}

// setupTimeout bounds the request/response calls that precede the attach stream.
//
// It is generous on purpose. These calls hit /api/agents, whose cost scales with the
// number of panes and with whatever else the host is doing — on a loaded machine it has
// been measured in seconds, and it travels a tunnel on top of that. The previous 8s
// budget turned an ordinary slow moment into `context deadline exceeded`, which reads
// like the server is unreachable when it is merely busy. Waiting longer costs a user
// nothing they notice; failing early costs them the session.
const setupTimeout = 45 * time.Second

// NewClient builds a client for a base URL + bearer token.
func NewClient(base, token string) *Client {
	return &Client{base: strings.TrimRight(base, "/"), token: token, http: &http.Client{Timeout: setupTimeout}}
}

// Health is a reachability check (unauthenticated).
func (c *Client) Health(ctx context.Context) bool {
	r, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+"/api/health", nil)
	if err != nil {
		return false
	}
	resp, err := c.http.Do(r)
	if err != nil {
		return false
	}
	resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}

// Addresses is where else this host answers (GET /api/addresses): its port on each
// Direct server it may use, the one in use first. An empty list is an ordinary answer —
// no tunnel, or a serve too old to know the question.
func (c *Client) Addresses(ctx context.Context) []string {
	var reply struct {
		Addresses []string `json:"addresses"`
	}
	if err := c.getJSON(ctx, "/api/addresses", &reply); err != nil {
		return nil
	}
	return reply.Addresses
}

// Share reads the caller's scope (GET /api/share): All ⇒ owner, else guest.
func (c *Client) Share(ctx context.Context) (Cap, error) {
	var cap Cap
	if err := c.getJSON(ctx, "/api/share", &cap); err != nil {
		return Cap{}, err
	}
	return cap, nil
}

// Agents fetches the (scope-filtered) radar so `gtmux attach` can pick a pane.
func (c *Client) Agents(ctx context.Context) ([]Agent, error) {
	var a []Agent
	if err := c.getJSON(ctx, "/api/agents", &a); err != nil {
		return nil, err
	}
	return a, nil
}

func (c *Client) getJSON(ctx context.Context, path string, out any) error {
	r, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+path, nil)
	if err != nil {
		return err
	}
	r.Header.Set("Authorization", "Bearer "+c.token)
	resp, err := c.http.Do(r)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("GET %s: HTTP %d", path, resp.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, maxRemoteJSONBytes)).Decode(out)
}

// EnrollResult holds the owner token and optional display name returned by POST /api/enroll.
type EnrollResult struct {
	Token      string
	ServerName string
}

// RedeemEnrollCodeFull exchanges a one-time pair code for THIS terminal's own owner
// device token and the host's advertised serverName (POST /api/enroll — unauthenticated;
// the code IS the credential). name labels the device in the host's roster (`gtmux pair list`).
func RedeemEnrollCodeFull(ctx context.Context, base, code, name string) (EnrollResult, error) {
	body, _ := json.Marshal(map[string]string{"enrollCode": code, "name": name})
	r, err := http.NewRequestWithContext(ctx, http.MethodPost,
		strings.TrimRight(base, "/")+"/api/enroll", bytes.NewReader(body))
	if err != nil {
		return EnrollResult{}, err
	}
	r.Header.Set("Content-Type", "application/json")
	resp, err := (&http.Client{Timeout: setupTimeout}).Do(r)
	if err != nil {
		return EnrollResult{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return EnrollResult{}, fmt.Errorf("enroll: HTTP %d (code expired? mint a fresh one with gtmux pair)", resp.StatusCode)
	}
	var out struct {
		Token      string `json:"token"`
		ServerName string `json:"serverName"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxRemoteJSONBytes)).Decode(&out); err != nil || out.Token == "" {
		return EnrollResult{}, fmt.Errorf("enroll: bad response")
	}
	return EnrollResult{Token: out.Token, ServerName: strings.TrimSpace(out.ServerName)}, nil
}

// RedeemEnrollCode exchanges a one-time pair code for THIS terminal's own owner
// device token (POST /api/enroll — unauthenticated; the code IS the credential).
// name labels the device in the host's roster (`gtmux pair list`).
func RedeemEnrollCode(ctx context.Context, base, code, name string) (string, error) {
	res, err := RedeemEnrollCodeFull(ctx, base, code, name)
	if err != nil {
		return "", err
	}
	return res.Token, nil
}
