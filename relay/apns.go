package main

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"sync"
	"time"
)

var (
	apnsTokenPattern = regexp.MustCompile(`^[0-9a-fA-F]{32,512}$`)
	errBadAPNSToken  = errors.New("bad token")
)

func validAPNSToken(token string) bool {
	return apnsTokenPattern.MatchString(token)
}

// apnsProd / apnsSandbox are Apple's push endpoints. Sandbox is for development
// builds signed for development; production is for Ad Hoc / App Store / TestFlight.
const (
	apnsProd    = "https://api.push.apple.com"
	apnsSandbox = "https://api.sandbox.push.apple.com"
)

// apnsPusher delivers notifications to APNs over HTTP/2 using token-based (.p8)
// auth. The provider JWT is cached and refreshed (Apple requires 20–60 min).
type apnsPusher struct {
	baseURL string // injectable so tests can point at a fake Apple
	topic   string // the app's bundle id (apns-topic)
	keyID   string
	teamID  string
	key     *ecdsa.PrivateKey
	client  *http.Client

	mu    sync.Mutex
	jwt   string
	jwtAt time.Time
}

// newAPNSPusher builds a pusher from a PKCS#8 .p8 key (PEM bytes) and ids.
func newAPNSPusher(baseURL, topic, keyID, teamID string, p8 []byte) (*apnsPusher, error) {
	key, err := parseP8(p8)
	if err != nil {
		return nil, err
	}
	if baseURL == "" {
		baseURL = apnsProd
	}
	return &apnsPusher{
		baseURL: baseURL,
		topic:   topic,
		keyID:   keyID,
		teamID:  teamID,
		key:     key,
		// APNs requires HTTP/2; net/http negotiates h2 over TLS automatically.
		client: &http.Client{Timeout: 8 * time.Second},
	}, nil
}

// Push sends an alert, badge sync or Live Activity update to APNs for req.Token.
func (a *apnsPusher) Push(ctx context.Context, req pushRequest) error {
	if !validAPNSToken(req.Token) {
		return errBadAPNSToken
	}
	jwt, err := a.bearer()
	if err != nil {
		return err
	}
	payload, headers := apnsRequest(req, jwt, a.topic, time.Now().Unix())
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	url := a.endpoint(req.Env) + "/3/device/" + req.Token
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return err
	}
	for name, value := range headers {
		httpReq.Header.Set(name, value)
	}

	resp, err := a.client.Do(httpReq)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusOK {
		return nil
	}
	// APNs returns a JSON {"reason":"..."} on failure (e.g. BadDeviceToken).
	rb, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<12))
	return &apnsFailure{Status: resp.StatusCode, Detail: string(rb)}
}

// apnsPayload builds the aps dictionary. Pane rides along as a custom key so the
// app can deep-link the notification tap to the right pane.
func apnsPayload(req pushRequest) map[string]any {
	aps := map[string]any{}
	if req.Silent {
		// Badge/dismiss sync: no alert, no sound — just content-available so the OS
		// wakes the app, plus the absolute badge. The pane lets the app remove a
		// resolved agent's delivered banner.
		aps["content-available"] = 1
	} else {
		alert := map[string]any{
			"title": req.Title,
			"body":  req.Body,
		}
		// subtitle = which Mac (multi-server): the bold line between title and body.
		if req.Subtitle != "" {
			alert["subtitle"] = req.Subtitle
		}
		aps["alert"] = alert
		if req.Sound != "none" {
			if req.Sound != "" {
				aps["sound"] = req.Sound
			} else {
				aps["sound"] = "default"
			}
		}
		// mutable-content wakes the app's Notification Service Extension, which
		// attaches an agent/status badge to the banner.
		aps["mutable-content"] = 1
		if req.ThreadID != "" {
			aps["thread-id"] = req.ThreadID
		}
		switch req.InterruptionLevel {
		case "passive", "active", "time-sensitive", "critical":
			aps["interruption-level"] = req.InterruptionLevel
		}
		// `waiting` pushes carry a quick-reply category so iOS shows numbered actions
		// the app answers in-background. WHICH one depends on how many choices the pane
		// is actually offering — see waitingCategory.
		if req.Kind == "waiting" {
			if cat := waitingCategory(req.Options); cat != "" {
				aps["category"] = cat
			}
		}
	}
	// An absolute badge value (the live waiting count) is authoritative on every
	// device — so a second, offline phone clears its red dot on the next push.
	if req.Badge != nil {
		aps["badge"] = *req.Badge
	}
	out := map[string]any{
		"aps":  aps,
		"pane": req.Pane,
		"kind": req.Kind,
		// top-level (readable on tap) so the app can route to the RIGHT server; same
		// value as aps.alert.subtitle, which is display-only.
		"server": req.Subtitle,
	}
	if req.AgentKey != "" {
		out["agentKey"] = req.AgentKey
	}
	if req.ServerID != "" {
		out["serverId"] = req.ServerID
	}
	if req.SessionID != "" {
		out["sessionId"] = req.SessionID
	}
	if req.HomeID != "" {
		out["homeId"] = req.HomeID
	}
	if req.PromptID != "" {
		out["promptId"] = req.PromptID
	}
	if req.ErrorText != "" {
		out["errorText"] = req.ErrorText
	}
	if req.DismissPane != "" {
		out["dismissPane"] = req.DismissPane
	}
	return out
}

// bearer returns a cached provider JWT, minting a fresh one when older than
// ~50 minutes (inside Apple's 60-minute ceiling).
func (a *apnsPusher) bearer() (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.jwt != "" && time.Since(a.jwtAt) < 50*time.Minute {
		return a.jwt, nil
	}
	tok, err := signProviderJWT(a.key, a.teamID, a.keyID, time.Now())
	if err != nil {
		return "", err
	}
	a.jwt, a.jwtAt = tok, time.Now()
	return tok, nil
}

// signProviderJWT produces an APNs provider token: ES256-signed JWT with header
// {alg:ES256,kid} and claims {iss:teamID,iat}.
func signProviderJWT(key *ecdsa.PrivateKey, teamID, keyID string, now time.Time) (string, error) {
	header, err := json.Marshal(map[string]string{"alg": "ES256", "kid": keyID})
	if err != nil {
		return "", err
	}
	claims, err := json.Marshal(map[string]any{"iss": teamID, "iat": now.Unix()})
	if err != nil {
		return "", err
	}
	signingInput := b64(header) + "." + b64(claims)
	digest := sha256.Sum256([]byte(signingInput))
	r, s, err := ecdsa.Sign(rand.Reader, key, digest[:])
	if err != nil {
		return "", err
	}
	// JWS ES256 signature is R||S, each left-padded to the curve size (32 bytes).
	sig := append(leftPad(r.Bytes(), 32), leftPad(s.Bytes(), 32)...)
	return signingInput + "." + b64(sig), nil
}

// parseP8 parses an Apple AuthKey .p8 (PKCS#8, EC P-256) PEM into a private key.
func parseP8(pemBytes []byte) (*ecdsa.PrivateKey, error) {
	block, _ := pem.Decode(pemBytes)
	if block == nil {
		return nil, errors.New("apns: no PEM block in key")
	}
	k, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("apns: parse PKCS8: %w", err)
	}
	ec, ok := k.(*ecdsa.PrivateKey)
	if !ok {
		return nil, errors.New("apns: key is not ECDSA")
	}
	return ec, nil
}

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

// leftPad returns b left-padded with zero bytes to size (APNs ES256 needs fixed
// 32-byte R and S even when a value's big-endian form is shorter).
func leftPad(b []byte, size int) []byte {
	if len(b) >= size {
		return b
	}
	out := make([]byte, size)
	copy(out[size-len(b):], b)
	return out
}

// waitingCategory picks the quick-reply category by how many numbered choices the pane
// is ACTUALLY offering.
//
// One fixed category was a bug, not a simplification: an iOS category's actions are
// frozen at registration, so every waiting push showed three buttons reading
// "1 · Yes / 2 · Always / 3 · No" — and Claude's common two-option prompt is
// "1. Yes / 2. No, and tell Claude what to do", where the button labelled ALWAYS sends
// the answer that means NO and the third button offers a digit that is not a choice.
//
// `options` absent = an older Mac that cannot count: keep the old category so its quick
// reply still works. `options` 0 = a new Mac saying nothing was parseable: NO category,
// so no buttons are offered for choices we cannot see.
func waitingCategory(options *int) string {
	if options == nil {
		return "AGENT_WAITING"
	}
	if *options < 2 {
		return ""
	}
	n := *options
	if n > 4 {
		n = 4
	}
	return fmt.Sprintf("AGENT_WAITING_%d", n)
}
