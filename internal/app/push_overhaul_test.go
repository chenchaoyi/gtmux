package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/chenchaoyi/gtmux/internal/prompt"
	"github.com/chenchaoyi/gtmux/internal/server"
)

func TestOptionsBodyIncludesHeadlineAndPromptIDGuard(t *testing.T) {
	screen := strings.Join([]string{
		"────────────────────────────────",
		"Allow Bash: git push origin main?",
		"",
		"  ❯ 1. Yes",
		"    2. Always allow",
		"    3. No",
	}, "\n")
	paneText := func(pane string) (string, bool) {
		if pane == "%7" {
			return screen, true
		}
		return "", false
	}

	body, n := optionsBody("%7", paneText)
	if n != 3 {
		t.Fatalf("options count = %d, want 3", n)
	}
	if !strings.HasPrefix(body, "Allow Bash: git push origin main?\n1. Yes") {
		t.Fatalf("optionsBody missing headline prefix: %q", body)
	}

	since := int64(1700000500)
	statuses := func() []server.AgentStatus {
		return []server.AgentStatus{{PaneID: "%7", Status: "waiting", Since: since}}
	}
	validID := prompt.PromptDigest("%7", since, body)
	if !checkWaitingPromptID("%7", validID, statuses, paneText) {
		t.Fatalf("expected matching prompt_id %q to pass", validID)
	}
	if checkWaitingPromptID("%7", "stale-digest", statuses, paneText) {
		t.Fatalf("expected stale prompt_id to fail")
	}

	// Verify POST /api/send enforces CheckPromptID with 409 Conflict before typing.
	var typed []string
	srv := server.New(server.Config{Addr: "127.0.0.1:0", Token: "tok"}, server.Deps{
		Send: func(id, text, key string, enter bool, sendID string) error {
			typed = append(typed, id+":"+text)
			return nil
		},
		CheckPromptID: func(pane, promptID string) bool {
			return checkWaitingPromptID(pane, promptID, statuses, paneText)
		},
	})
	h := srv.Handler()

	// Stale prompt_id → 409 Conflict, Send not called.
	reqBad := httptest.NewRequest(http.MethodPost, "/api/send", strings.NewReader(`{"id":"%7","text":"1","enter":true,"prompt_id":"wrong"}`))
	reqBad.Header.Set("Authorization", "Bearer tok")
	rrBad := httptest.NewRecorder()
	h.ServeHTTP(rrBad, reqBad)
	if rrBad.Code != http.StatusConflict {
		t.Fatalf("stale prompt_id status = %d, want 409 (%s)", rrBad.Code, rrBad.Body.String())
	}
	var conflictBody map[string]any
	if err := json.Unmarshal(rrBad.Body.Bytes(), &conflictBody); err != nil {
		t.Fatalf("decode 409 body: %v", err)
	}
	if conflictBody["code"] != "prompt-changed" || conflictBody["submission"] != "not-submitted" {
		t.Fatalf("unexpected 409 body: %+v", conflictBody)
	}
	if len(typed) != 0 {
		t.Fatalf("Send should not run on 409 conflict, got %v", typed)
	}

	// Matching prompt_id → 200 OK, Send called.
	reqOK := httptest.NewRequest(http.MethodPost, "/api/send", strings.NewReader(`{"id":"%7","text":"1","enter":true,"prompt_id":"`+validID+`"}`))
	reqOK.Header.Set("Authorization", "Bearer tok")
	rrOK := httptest.NewRecorder()
	h.ServeHTTP(rrOK, reqOK)
	if rrOK.Code != http.StatusOK {
		t.Fatalf("matching prompt_id status = %d, want 200 (%s)", rrOK.Code, rrOK.Body.String())
	}
	if len(typed) != 1 || typed[0] != "%7:1" {
		t.Fatalf("expected Send to receive %%7:1, got %v", typed)
	}

	// Doctor check surfaces failure counters and Push-to-Start readiness.
	now := int64(1700001000)
	chkFail := evalLiveActivityCheck(1, now-60, 2, now-30, 1, now-10, 0, now)
	if chkFail.status != stRec || !strings.Contains(chkFail.value, "3") {
		t.Fatalf("expected warning status on push failures, got %+v", chkFail)
	}
	chkPTS := evalLiveActivityCheck(0, 0, 0, 0, 0, 0, 1, now)
	if chkPTS.status != stOK {
		t.Fatalf("expected OK status when Push-to-Start is ready with 0 failures, got %+v", chkPTS)
	}
}

func TestOptionsBodySkipsNonReplyableMultiSelectPicker(t *testing.T) {
	multiSelect := strings.Join([]string{
		"Select tools to enable:",
		"  ❯ 1. [ ] Read files",
		"    2. [x] Run tests",
		"    3. [ ] Edit code",
	}, "\n")
	opts := prompt.ParseOptions(multiSelect)
	if len(opts) == 0 {
		t.Fatalf("expected fixture to parse options, got 0")
	}
	if prompt.OptionsReplyable(opts) {
		t.Fatalf("expected multi-select fixture to be non-replyable")
	}
	body, n := optionsBody("%9", func(pane string) (string, bool) {
		if pane == "%9" {
			return multiSelect, true
		}
		return "", false
	})
	if body != "" || n != 0 {
		t.Fatalf("optionsBody on non-replyable picker = (%q, %d), want (\"\", 0)", body, n)
	}
}
