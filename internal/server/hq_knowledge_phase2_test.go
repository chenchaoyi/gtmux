package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/chenchaoyi/gtmux/internal/agents"
	"github.com/chenchaoyi/gtmux/internal/knowledge"
)

func TestKBP2002CaptureAndGovernanceActOwnerOnlyAndRouting(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	for _, m := range agents.All() {
		if m.InstructionsEnv != "" {
			t.Setenv(m.InstructionsEnv, "")
		}
	}
	for _, carrier := range knowledge.Carriers() {
		rel, err := filepath.Rel(home, carrier.Path)
		if err != nil || !filepath.IsLocal(rel) {
			t.Fatalf("instruction carrier outside fixture home: %s", carrier.Agent)
		}
	}
	if err := os.MkdirAll(filepath.Join(home, ".config", "gtmux", "hq"), 0o755); err != nil {
		t.Fatal(err)
	}

	enroll := NewEnrollManager(nil, nil)
	guest := enroll.MintGuest("guest", []string{"%1"}, []string{"%1"}, 0)

	s := New(Config{Token: "owner-token"}, Deps{
		Enroll: enroll,
		HQKnowledgeCapture: func(topic, lesson string) ([]byte, error) {
			c, err := knowledge.KnowledgeCapture(topic, lesson)
			if err != nil {
				return nil, err
			}
			return json.Marshal(c)
		},
		HQKnowledgeActExt: func(req KnowledgeActRequest) (KnowledgeActResult, error) {
			switch req.Op {
			case "dismiss":
				return KnowledgeActResult{}, knowledge.KnowledgeDismiss(req.ID, req.Why)
			case "sync":
				rep, err := knowledge.KnowledgeSync()
				return KnowledgeActResult{Sync: rep}, err
			case "promote":
				ref, err := knowledge.KnowledgePromote(req.ID, req.Audience, req.Repo, req.Why, req.CarryNow)
				return KnowledgeActResult{Ref: ref}, err
			case "confirm":
				return KnowledgeActResult{}, knowledge.KnowledgeConfirm(req.ID)
			default:
				return KnowledgeActResult{}, nil
			}
		},
	})
	h := s.Handler()

	// Guest receives 403 on capture and act.
	reqGuestCap := httptest.NewRequest(http.MethodPost, "/api/hq/knowledge/capture", strings.NewReader(`{"topic":"pitfalls","lesson":"guest leak"}`))
	reqGuestCap.Header.Set("Authorization", "Bearer "+guest.Token)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, reqGuestCap)
	if rr.Code != http.StatusForbidden {
		t.Fatalf("guest capture = %d, want 403", rr.Code)
	}

	reqGuestAct := httptest.NewRequest(http.MethodPost, "/api/hq/knowledge/act", strings.NewReader(`{"op":"sync"}`))
	reqGuestAct.Header.Set("Authorization", "Bearer "+guest.Token)
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, reqGuestAct)
	if rr.Code != http.StatusForbidden {
		t.Fatalf("guest act = %d, want 403", rr.Code)
	}

	// Owner captures a note cleanly.
	reqOwnerCap := httptest.NewRequest(http.MethodPost, "/api/hq/knowledge/capture", strings.NewReader(`{"topic":"pitfalls","lesson":"Always quote shell args"}`))
	reqOwnerCap.Header.Set("Authorization", "Bearer owner-token")
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, reqOwnerCap)
	if rr.Code != http.StatusOK {
		t.Fatalf("owner capture = %d (%s), want 200", rr.Code, rr.Body.String())
	}
	var capResp struct {
		OK        bool `json:"ok"`
		Candidate struct {
			Key   string `json:"key"`
			Topic string `json:"topic"`
		} `json:"candidate"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &capResp); err != nil {
		t.Fatal(err)
	}
	if !capResp.OK || capResp.Candidate.Key == "" {
		t.Fatalf("unexpected capture response: %+v", capResp)
	}

	// Owner dismisses the captured note cleanly.
	dismissBody := `{"op":"dismiss","id":"` + capResp.Candidate.Key + `","why":"duplicate"}`
	reqDismiss := httptest.NewRequest(http.MethodPost, "/api/hq/knowledge/act", strings.NewReader(dismissBody))
	reqDismiss.Header.Set("Authorization", "Bearer owner-token")
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, reqDismiss)
	if rr.Code != http.StatusOK {
		t.Fatalf("owner dismiss = %d (%s), want 200", rr.Code, rr.Body.String())
	}

	// Owner syncs local carriers.
	reqSync := httptest.NewRequest(http.MethodPost, "/api/hq/knowledge/act", strings.NewReader(`{"op":"sync"}`))
	reqSync.Header.Set("Authorization", "Bearer owner-token")
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, reqSync)
	if rr.Code != http.StatusOK {
		t.Fatalf("owner sync = %d (%s), want 200", rr.Code, rr.Body.String())
	}

	// Unknown verb is rejected with 400.
	reqBad := httptest.NewRequest(http.MethodPost, "/api/hq/knowledge/act", strings.NewReader(`{"op":"delete_all"}`))
	reqBad.Header.Set("Authorization", "Bearer owner-token")
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, reqBad)
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("unknown op = %d, want 400", rr.Code)
	}
}
