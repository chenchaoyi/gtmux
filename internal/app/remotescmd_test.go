package app

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/chenchaoyi/gtmux/internal/connect"
)

// TestRemotesCLIAddListRenameRemove verifies SSD-003: gtmux remotes add redeems
// a pair link with serverName, list --json prints entries without tokens, and
// rename / remove persist cleanly.
func TestRemotesCLIAddListRenameRemove(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	secretTok := "cli-remote-secret-999"

	remoteSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/enroll":
			_ = json.NewEncoder(w).Encode(map[string]string{"token": secretTok, "serverName": "bwh"})
		case "/api/share":
			if r.Header.Get("Authorization") != "Bearer "+secretTok {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"all": true, "input": true})
		case "/api/addresses":
			_ = json.NewEncoder(w).Encode(map[string]any{"addresses": []string{}})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer remoteSrv.Close()

	captureStdout := func(fn func() int) (int, string) {
		old := os.Stdout
		r, w, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		os.Stdout = w
		code := fn()
		_ = w.Close()
		os.Stdout = old
		var buf bytes.Buffer
		_, _ = io.Copy(&buf, r)
		_ = r.Close()
		return code, buf.String()
	}

	if code, out := captureStdout(func() int {
		return cmdRemotes([]string{"add", remoteSrv.URL + "/#c=CODE-1"})
	}); code != 0 {
		t.Fatalf("remotes add failed (rc=%d): %s", code, out)
	}

	code, out := captureStdout(func() int {
		return cmdRemotes([]string{"list", "--json"})
	})
	if code != 0 {
		t.Fatalf("remotes list --json rc=%d (%s)", code, out)
	}
	if strings.Contains(out, secretTok) {
		t.Fatalf("remotes list leaked secret token: %s", out)
	}
	var entries []connect.RemoteEntry
	if err := json.Unmarshal([]byte(out), &entries); err != nil {
		t.Fatalf("decode list json: %v (%s)", err, out)
	}
	if len(entries) != 1 || entries[0].ID != "bwh" || entries[0].Name != "bwh" {
		t.Fatalf("unexpected entries: %+v", entries)
	}

	if code, _ := captureStdout(func() int {
		return cmdRemotes([]string{"rename", "bwh", "BWH Prod"})
	}); code != 0 {
		t.Fatalf("remotes rename rc=%d", code)
	}
	if got := connect.ListRemotes(); len(got) != 1 || got[0].Name != "BWH Prod" {
		t.Fatalf("after rename: %+v", got)
	}

	if code, _ := captureStdout(func() int {
		return cmdRemotes([]string{"remove", "bwh"})
	}); code != 0 {
		t.Fatalf("remotes remove rc=%d", code)
	}
	if got := connect.ListRemotes(); len(got) != 0 {
		t.Fatalf("after remove expected 0 remotes, got %+v", got)
	}
}
