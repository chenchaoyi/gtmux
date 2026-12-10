// Command relay is the gtmux push relay: a tiny, stateless, dumb forwarder.
// `gtmux serve` (on the user's Mac) POSTs minimal push intents here; the relay
// holds the platform push credentials (APNs and FCM) — which are tied
// to the app's developer account, NOT the user's — and forwards each intent to
// the right gateway. It keeps no device roster or notification-history database.
// Payloads can contain task titles, visible agent choices and Mac/pane identifiers;
// these fields may include work content. Self-hosting still delivers through APNs
// and needs credentials for the app's bundle identifier.
//
// Secrets (APNs .p8 key, key id, team id, topic, relay token) come from the
// environment only — never commit them.
package main

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"
)

// pushRequest is the wire payload from `gtmux serve` (mirrors internal/server
// PushIntent; the two services share a JSON contract, not a Go type).
type pushRequest struct {
	Token          string         `json:"token"`
	Platform       string         `json:"platform"` // "ios" | "android"
	Env            string         `json:"env,omitempty"`
	LiveActivity   bool           `json:"liveActivity,omitempty"`
	Event          *string        `json:"event,omitempty"`
	ContentState   map[string]any `json:"contentState,omitempty"`
	StaleDate      int64          `json:"staleDate,omitempty"`
	DismissalDate  int64          `json:"dismissalDate,omitempty"`
	Timestamp      int64          `json:"timestamp,omitempty"`
	Priority       int            `json:"priority,omitempty"`
	RelevanceScore *float64       `json:"relevanceScore,omitempty"`
	AttributesType string         `json:"attributesType,omitempty"`
	Attributes     map[string]any `json:"attributes,omitempty"`
	Alert          map[string]any `json:"alert,omitempty"`
	Title          string         `json:"title"`
	Body           string         `json:"body"`
	Subtitle       string         `json:"subtitle,omitempty"` // the sending Mac's name (which server)
	Pane           string         `json:"pane"`
	Kind           string         `json:"kind"`
	// Options is how many numbered choices the waiting pane offers, so the quick-reply
	// category can have that many buttons. Pointer: absent (older Mac) must stay
	// distinguishable from 0 (nothing parseable → offer no buttons). See waitingCategory.
	Options *int `json:"options,omitempty"`
	// Silent badge/dismiss sync: a content-available push with no alert, used
	// to keep the app-icon badge correct across devices and to dismiss a
	// resolved agent's banner.
	Silent            bool   `json:"silent,omitempty"`
	Badge             *int   `json:"badge,omitempty"`
	CollapseID        string `json:"collapseId,omitempty"`
	ThreadID          string `json:"threadId,omitempty"`
	InterruptionLevel string `json:"interruptionLevel,omitempty"`
	Expiration        int64  `json:"expiration,omitempty"`
	Sound             string `json:"sound,omitempty"`
	AgentKey          string `json:"agentKey,omitempty"`
	ServerID          string `json:"serverId,omitempty"`
	SessionID         string `json:"sessionId,omitempty"`
	HomeID            string `json:"homeId,omitempty"`
	PromptID          string `json:"promptId,omitempty"`
	ErrorText         string `json:"errorText,omitempty"`
	DismissPane       string `json:"dismissPane,omitempty"`
}

// Pusher delivers one push to a platform gateway.
type Pusher interface {
	Push(ctx context.Context, req pushRequest) error
}

// relayServer routes intents to a Pusher per platform.
type relayServer struct {
	token   string            // required bearer to authenticate the calling Mac
	pushers map[string]Pusher // platform → gateway
}

func (s *relayServer) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			writeJSON(w, http.StatusMethodNotAllowed, errBody("method not allowed"))
			return
		}
		if r.Method == http.MethodHead {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "service": "gtmux-relay"})
	})
	mux.HandleFunc("/push", s.handlePush)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			writeJSON(w, http.StatusNotFound, errBody("not found"))
			return
		}
		s.handlePush(w, r)
	})
	return mux
}

// sameBearer compares the Authorization header against "Bearer "+expected over
// fixed-length SHA-256 digests so neither token length nor prefix timing leaks.
func sameBearer(supplied, expected string) bool {
	if expected == "" || supplied == "" || len(supplied) > 1024 {
		return false
	}
	a := sha256.Sum256([]byte(supplied))
	b := sha256.Sum256([]byte("Bearer " + expected))
	return subtle.ConstantTimeCompare(a[:], b[:]) == 1
}

func (s *relayServer) handlePush(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, errBody("method not allowed"))
		return
	}
	if s.token == "" {
		writeJSON(w, http.StatusServiceUnavailable, errBody("relay unavailable"))
		return
	}
	if !sameBearer(r.Header.Get("Authorization"), s.token) {
		writeJSON(w, http.StatusUnauthorized, errBody("unauthorized"))
		return
	}
	var req pushRequest
	if r.ContentLength > 64<<10 {
		writeJSON(w, http.StatusRequestEntityTooLarge, errBody("request too large"))
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	decoder := json.NewDecoder(r.Body)
	if err := decoder.Decode(&req); err != nil {
		var limit *http.MaxBytesError
		if errors.As(err, &limit) {
			writeJSON(w, http.StatusRequestEntityTooLarge, errBody("request too large"))
		} else {
			writeJSON(w, http.StatusBadRequest, errBody("invalid request"))
		}
		return
	}
	var extra json.RawMessage
	if err := decoder.Decode(&extra); err != io.EOF {
		var limit *http.MaxBytesError
		if errors.As(err, &limit) {
			writeJSON(w, http.StatusRequestEntityTooLarge, errBody("request too large"))
		} else {
			writeJSON(w, http.StatusBadRequest, errBody("invalid request"))
		}
		return
	}
	if req.Token == "" {
		writeJSON(w, http.StatusBadRequest, errBody("invalid request"))
		return
	}
	platform := req.Platform
	if platform == "" {
		platform = "ios"
	}
	switch platform {
	case "ios":
		if !validAPNSToken(req.Token) {
			writeJSON(w, http.StatusBadRequest, errBody("bad token"))
			return
		}
		if s.pushers["ios"] == nil {
			writeJSON(w, http.StatusServiceUnavailable, errBody("ios push is not configured"))
			return
		}
	case "android":
		if _, err := fcmMessage(req); err != nil {
			writeJSON(w, http.StatusBadRequest, errBody(err.Error()))
			return
		}
		if s.pushers["android"] == nil {
			writeJSON(w, http.StatusServiceUnavailable, errBody("android push is not configured"))
			return
		}
	}
	pusher := s.pushers[platform]
	if pusher == nil {
		writeJSON(w, http.StatusBadRequest, errBody("unsupported platform: "+platform))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	if err := pusher.Push(ctx, req); err != nil {
		var rejection *apnsFailure
		var fcm *fcmFailure
		var badFCM *fcmValidationError
		if errors.Is(err, errBadAPNSToken) {
			writeJSON(w, http.StatusBadRequest, errBody("bad token"))
		} else if errors.As(err, &badFCM) {
			writeJSON(w, http.StatusBadRequest, errBody(badFCM.Error()))
		} else if errors.As(err, &rejection) {
			writeJSON(w, http.StatusBadGateway, map[string]any{"error": "apns", "status": rejection.Status, "detail": rejection.Detail})
		} else if errors.As(err, &fcm) {
			writeJSON(w, http.StatusBadGateway, map[string]any{"error": "fcm", "status": fcm.Status, "code": fcm.Code})
		} else {
			writeJSON(w, http.StatusBadGateway, errBody("push failed: "+err.Error()))
		}
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func errBody(msg string) map[string]string { return map[string]string{"error": msg} }

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
