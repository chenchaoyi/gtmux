package server

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestKBP1002KnowledgeEntryRevealParamAndScopeRanking(t *testing.T) {
	var seenReveal []bool
	s := hqTestServer(t, Deps{
		HQKnowledge: func() ([]byte, error) {
			return []byte(`{
				"entries": [
					{"id":"workflows/body-match","revision":"r1","topic":"workflows","title":"Unrelated title","at":200,"has_tool":true},
					{"id":"pitfalls/title-match","revision":"r2","topic":"pitfalls","title":"Needle in title","at":100,"audience":"machine","landed_at":110},
					{"id":"accounts/secret-key","revision":"r3","topic":"accounts","title":"Prod secret","at":150,"sensitive":true,"encrypted":true}
				],
				"topics": [],
				"promotions": {"pending":0},
				"candidates": {"pending":0}
			}`), nil
		},
		HQKnowledgeBodyMatch: func(q string) (map[string]bool, error) {
			if strings.Contains(strings.ToLower(q), "needle") {
				return map[string]bool{"workflows/body-match": true}, nil
			}
			return nil, nil
		},
		HQKnowledgeEntryWithReveal: func(id string, reveal bool) ([]byte, bool, error) {
			seenReveal = append(seenReveal, reveal)
			if id != "accounts/secret-key" {
				return nil, false, nil
			}
			if !reveal {
				return []byte(`{"id":"accounts/secret-key","revision":"r3","topic":"accounts","title":"Prod secret","sensitive":true,"encrypted":true,"body":""}`), true, nil
			}
			return []byte(`{"id":"accounts/secret-key","revision":"r3","topic":"accounts","title":"Prod secret","sensitive":true,"encrypted":true,"body":"decrypted-secret-123"}`), true, nil
		},
	})

	// Explicit reveal=0 returns masked empty body.
	w0 := hqGet(t, s, "/api/hq/knowledge/entry?id=accounts/secret-key&reveal=0", "master")
	if w0.Code != http.StatusOK {
		t.Fatalf("reveal=0 status = %d; want 200", w0.Code)
	}
	var e0 map[string]any
	if err := json.Unmarshal(w0.Body.Bytes(), &e0); err != nil {
		t.Fatal(err)
	}
	if e0["body"] != "" || e0["sensitive"] != true || e0["encrypted"] != true {
		t.Errorf("reveal=0 payload = %+v; want empty body + sensitive + encrypted", e0)
	}

	// Explicit reveal=1 decrypts for owner.
	w1 := hqGet(t, s, "/api/hq/knowledge/entry?id=accounts/secret-key&reveal=1", "master")
	if w1.Code != http.StatusOK {
		t.Fatalf("reveal=1 status = %d; want 200", w1.Code)
	}
	var e1 map[string]any
	if err := json.Unmarshal(w1.Body.Bytes(), &e1); err != nil {
		t.Fatal(err)
	}
	if e1["body"] != "decrypted-secret-123" {
		t.Errorf("reveal=1 body = %v; want decrypted-secret-123", e1["body"])
	}
	if len(seenReveal) != 2 || seenReveal[0] != false || seenReveal[1] != true {
		t.Errorf("seenReveal = %v; want [false true]", seenReveal)
	}

	// Metadata match ranks ahead of body-only match.
	wq := hqGet(t, s, "/api/hq/knowledge?q=needle", "master")
	if wq.Code != http.StatusOK {
		t.Fatalf("q=needle status = %d; want 200", wq.Code)
	}
	var idx struct {
		Entries []struct {
			ID string `json:"id"`
		} `json:"entries"`
	}
	if err := json.Unmarshal(wq.Body.Bytes(), &idx); err != nil {
		t.Fatal(err)
	}
	if len(idx.Entries) != 2 || idx.Entries[0].ID != "pitfalls/title-match" || idx.Entries[1].ID != "workflows/body-match" {
		t.Errorf("ranked q=needle = %+v; want title-match before body-match", idx.Entries)
	}

	// Scope filters isolate rules, vault, and tools cleanly.
	for scope, wantID := range map[string]string{
		"rules": "pitfalls/title-match",
		"vault": "accounts/secret-key",
		"tools": "workflows/body-match",
	} {
		ws := hqGet(t, s, "/api/hq/knowledge?scope="+scope, "master")
		if ws.Code != http.StatusOK {
			t.Fatalf("scope=%s status = %d; want 200", scope, ws.Code)
		}
		var out struct {
			Entries []struct {
				ID string `json:"id"`
			} `json:"entries"`
		}
		if err := json.Unmarshal(ws.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		if len(out.Entries) != 1 || out.Entries[0].ID != wantID {
			t.Errorf("scope=%s entries = %+v; want [%s]", scope, out.Entries, wantID)
		}
	}
}

func TestKBP1003KnowledgeHealthIsOwnerOnlyAndReportsSummary(t *testing.T) {
	enroll := NewEnrollManager(nil, nil)
	guest := enroll.MintGuest("visitor", []string{"%1"}, nil, 0)
	s := hqTestServer(t, Deps{
		Enroll: enroll,
		HQKnowledgeHealth: func() ([]byte, error) {
			return []byte(`{
				"carriers":[{"agent":"claude","path":"/tmp/CLAUDE.md","state":"in-sync"}],
				"budgets":{"local_md_bytes":1024,"machine_md_bytes":512,"limit_bytes":24576},
				"lint":{"counts":{"escalation-due":1},"escalation_due":[{"id":"pitfalls/repeat","topic":"pitfalls","title":"Repeat trap","hits":4}]},
				"vault":{"initialized":true,"key_reachable":true,"backend":"macos-keychain","sensitive_total":1,"sensitive_encrypted":1}
			}`), nil
		},
	})

	wg := hqGet(t, s, "/api/hq/knowledge/health", guest.Token)
	if wg.Code != http.StatusForbidden {
		t.Fatalf("guest /api/hq/knowledge/health = %d; want 403", wg.Code)
	}
	if strings.Contains(wg.Body.String(), "Repeat trap") || strings.Contains(wg.Body.String(), "macos-keychain") {
		t.Errorf("guest response leaked health data: %s", wg.Body.String())
	}

	wo := hqGet(t, s, "/api/hq/knowledge/health", "master")
	if wo.Code != http.StatusOK {
		t.Fatalf("owner /api/hq/knowledge/health = %d; want 200", wo.Code)
	}
	var got struct {
		Carriers []struct {
			Agent string `json:"agent"`
			State string `json:"state"`
		} `json:"carriers"`
		Budgets struct {
			LimitBytes int64 `json:"limit_bytes"`
		} `json:"budgets"`
		Lint struct {
			EscalationDue []struct {
				ID   string `json:"id"`
				Hits int    `json:"hits"`
			} `json:"escalation_due"`
		} `json:"lint"`
		Vault struct {
			Initialized bool `json:"initialized"`
		} `json:"vault"`
	}
	if err := json.Unmarshal(wo.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Carriers) != 1 || got.Carriers[0].State != "in-sync" {
		t.Errorf("carriers = %+v; want 1 in-sync", got.Carriers)
	}
	if got.Budgets.LimitBytes != 24576 {
		t.Errorf("limit_bytes = %d; want 24576", got.Budgets.LimitBytes)
	}
	if len(got.Lint.EscalationDue) != 1 || got.Lint.EscalationDue[0].ID != "pitfalls/repeat" {
		t.Errorf("escalation_due = %+v; want pitfalls/repeat", got.Lint.EscalationDue)
	}
	if !got.Vault.Initialized {
		t.Errorf("vault.initialized = false; want true")
	}
}
