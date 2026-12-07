package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/chenchaoyi/gtmux/internal/panecommands"
)

// TestPaneCommandsAndCommandRouteScoping verifies PCS-003: GET /api/pane/commands
// and POST /api/command enforce owner and share-guest scopes, pass structured
// command payloads cleanly, and POST /api/send propagates optional mode.
func TestPaneCommandsAndCommandRouteScoping(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	oldSettle := sendSettle
	sendSettle = 0
	t.Cleanup(func() { sendSettle = oldSettle })

	enroll := NewEnrollManager(nil, nil)
	share := NewShareManager(ShareState{}, nil)
	share.OnBroadcast(enroll.BroadcastGuestScopes)
	on := true
	share.SetConfig(&on, nil, nil)
	guest := enroll.MintGuest("guest", []string{"%1"}, []string{"%1"}, 0)

	var gotCmd panecommands.CommandRequest
	var gotMode string
	var gotSendText string

	s := New(Config{Token: "owner-token"}, Deps{
		Enroll: enroll,
		Share:  share,
		PaneText: func(id string) (string, bool) {
			return "screen-" + id, true
		},
		PaneCommands: func(id string) (panecommands.Catalog, error) {
			return panecommands.Catalog{
				Agent:       "codex",
				Cwd:         "/tmp/repo",
				SkillPrefix: "$",
				Commands:    panecommands.BuiltinCommands("codex"),
				Skills: []panecommands.Skill{
					{Slug: "openspec-propose", Name: "openspec-propose", Source: "project"},
				},
			}, nil
		},
		RunCommand: func(req panecommands.CommandRequest) (InputReceipt, error) {
			gotCmd = req
			return InputReceipt{State: "submitted", SendID: req.SendID}, nil
		},
		SendWithMode: func(id, text, key string, enter bool, sendID, mode string) (InputReceipt, error) {
			gotSendText = text
			gotMode = mode
			return InputReceipt{State: "submitted", SendID: sendID}, nil
		},
	})
	h := s.Handler()

	// Owner reads GET /api/pane/commands.
	req := httptest.NewRequest(http.MethodGet, "/api/pane/commands?id=%252", nil)
	req.Header.Set("Authorization", "Bearer owner-token")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("owner GET /api/pane/commands = %d, want 200 (%s)", rr.Code, rr.Body.String())
	}
	var cat panecommands.Catalog
	if err := json.Unmarshal(rr.Body.Bytes(), &cat); err != nil {
		t.Fatal(err)
	}
	if cat.Agent != "codex" || cat.SkillPrefix != "$" || len(cat.Skills) != 1 {
		t.Fatalf("unexpected catalog: %+v", cat)
	}

	// Guest cannot discover or execute commands on unshared pane %2.
	reqGuestDenied := httptest.NewRequest(http.MethodGet, "/api/pane/commands?id=%252", nil)
	reqGuestDenied.Header.Set("Authorization", "Bearer "+guest.Token)
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, reqGuestDenied)
	if rr.Code != http.StatusForbidden {
		t.Fatalf("unshared guest GET /api/pane/commands = %d, want 403", rr.Code)
	}

	reqGuestCmdDenied := httptest.NewRequest(http.MethodPost, "/api/command", strings.NewReader(`{"id":"%2","kind":"control","action":"exit"}`))
	reqGuestCmdDenied.Header.Set("Authorization", "Bearer "+guest.Token)
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, reqGuestCmdDenied)
	if rr.Code != http.StatusForbidden {
		t.Fatalf("unshared guest POST /api/command = %d, want 403", rr.Code)
	}

	// Shared guest can execute on %1.
	reqGuestCmdOK := httptest.NewRequest(http.MethodPost, "/api/command", strings.NewReader(`{"id":"%1","kind":"skill","skills":["openspec-propose"],"prompt":"draft spec","send_id":"cmd-1"}`))
	reqGuestCmdOK.Header.Set("Authorization", "Bearer "+guest.Token)
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, reqGuestCmdOK)
	if rr.Code != http.StatusOK {
		t.Fatalf("shared guest POST /api/command = %d, want 200 (%s)", rr.Code, rr.Body.String())
	}
	if gotCmd.ID != "%1" || gotCmd.Kind != "skill" || len(gotCmd.Skills) != 1 || gotCmd.Prompt != "draft spec" {
		t.Fatalf("unexpected RunCommand payload: %+v", gotCmd)
	}

	// POST /api/send propagates mode="terminal".
	reqSend := httptest.NewRequest(http.MethodPost, "/api/send", strings.NewReader(`{"id":"%1","text":"/status","enter":true,"mode":"terminal","send_id":"s-1"}`))
	reqSend.Header.Set("Authorization", "Bearer owner-token")
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, reqSend)
	if rr.Code != http.StatusOK {
		t.Fatalf("POST /api/send with mode = %d, want 200 (%s)", rr.Code, rr.Body.String())
	}
	if gotSendText != "/status" || gotMode != "terminal" {
		t.Fatalf("SendWithMode got (%q, %q), want (/status, terminal)", gotSendText, gotMode)
	}
}

func TestCCR002CommandEndpointReturnsCommandAndOutput(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	oldSettle := sendSettle
	sendSettle = 0
	t.Cleanup(func() { sendSettle = oldSettle })

	s := New(Config{Token: "owner-token"}, Deps{
		PaneText: func(id string) (string, bool) {
			return "> /rename gtmux general dev\n  └ Conversation renamed to: gtmux general dev\n", true
		},
		RunCommand: func(req panecommands.CommandRequest) (InputReceipt, error) {
			return InputReceipt{
				State:   "submitted",
				SendID:  req.SendID,
				Command: "/rename gtmux general dev",
				Output:  "Conversation renamed to: gtmux general dev",
			}, nil
		},
	})
	req := httptest.NewRequest(http.MethodPost, "/api/command", strings.NewReader(`{"id":"%14","kind":"command","slash":"/rename","arguments":"gtmux general dev","send_id":"cmd-r1"}`))
	req.Header.Set("Authorization", "Bearer owner-token")
	rr := httptest.NewRecorder()
	s.Handler().ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("POST /api/command = %d, want 200 (%s)", rr.Code, rr.Body.String())
	}
	var resp struct {
		Status   string       `json:"status"`
		Delivery InputReceipt `json:"delivery"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Delivery.Command != "/rename gtmux general dev" {
		t.Fatalf("delivery.command = %q, want /rename gtmux general dev", resp.Delivery.Command)
	}
	if resp.Delivery.Output != "Conversation renamed to: gtmux general dev" {
		t.Fatalf("delivery.output = %q, want extracted rename output", resp.Delivery.Output)
	}
}
