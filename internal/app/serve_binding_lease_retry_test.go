package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/chenchaoyi/gtmux/internal/agentclient"
	"github.com/chenchaoyi/gtmux/internal/launchhost"
	"github.com/chenchaoyi/gtmux/internal/resume"
	"github.com/chenchaoyi/gtmux/internal/server"
	"github.com/chenchaoyi/gtmux/internal/state"
	"github.com/chenchaoyi/gtmux/internal/tmux"
	"github.com/chenchaoyi/gtmux/internal/transcript"
)

func TestCBH003AuthenticatedRoutesRefuseOldETagsUntilBindingRecovers(t *testing.T) {
	pane, indexPath, proofPath := doctorAssociationFixture(t)
	stub := filepath.Join(t.TempDir(), "tmux")
	sink := filepath.Join(t.TempDir(), "terminal-writes")
	t.Setenv("CBH_FIXTURE_SINK", sink)
	script := fmt.Sprintf("#!/bin/sh\ncase \"$2\" in send-keys|load-buffer|paste-buffer) printf x >> \"$CBH_FIXTURE_SINK\";; esac\ncase \"$6\" in\n  '#{pane_current_command}') printf 'codex';;\n  '#{pane_id}') printf '%%s\\n' '%s';;\n  *pane_pid*) printf '%%s\\t100\\t%%s\\n' '%s' '%s';;\n  '#{session_name}:#{window_index}.#{pane_index}') printf '%%s\\n' '%s';;\nesac\n", pane.PaneID, pane.PaneID, pane.Loc, pane.Loc)
	if err := os.WriteFile(stub, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	oldTmux := tmux.Bin
	tmux.Bin = stub
	t.Cleanup(func() { tmux.Bin = oldTmux })
	writeJSON := func(path string, value any) {
		t.Helper()
		data, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	proofBytes, err := os.ReadFile(proofPath)
	if err != nil {
		t.Fatal(err)
	}
	var proof resume.CodexFrontend
	if err := json.Unmarshal(proofBytes, &proof); err != nil {
		t.Fatal(err)
	}
	bridge, ok := launchhost.ReadAgent(os.Getpid())
	if !ok {
		t.Fatal("could not observe the fixture bridge process")
	}
	proof.BridgePID, proof.BridgeStart = bridge.PID, bridge.Start
	proof.UpdatedAt = time.Now().UnixMilli()
	writeJSON(proofPath, proof)
	original, ok := resume.Load(pane.Loc)
	if !ok {
		t.Fatal("missing fixture index")
	}
	now := time.Now().Add(-time.Minute)
	history := writeCodexSession(t, transcript.CodexHome(), "2026/01/01", proof.SessionID, proof.Cwd, now)
	appendTurn := func(message string, at time.Time) {
		t.Helper()
		f, err := os.OpenFile(history, os.O_APPEND|os.O_WRONLY, 0600)
		if err != nil {
			t.Fatal(err)
		}
		_, writeErr := fmt.Fprintf(f, `{"timestamp":%q,"type":"event_msg","payload":{"type":"user_message","message":%q}}`+"\n", at.Format(time.RFC3339Nano), message)
		if closeErr := f.Close(); writeErr != nil || closeErr != nil {
			t.Fatalf("could not append synthetic history: %v %v", writeErr, closeErr)
		}
	}
	for i := range 21 {
		appendTurn(fmt.Sprintf("older synthetic turn %d", i), now.Add(time.Duration(i+1)*time.Second))
	}
	appendTurn("second synthetic turn", now.Add(22*time.Second))

	enroll := server.NewEnrollManager(nil, nil)
	paired, ok := enroll.Redeem(enroll.Mint(), "synthetic paired reader")
	if !ok {
		t.Fatal("synthetic enrollment failed")
	}
	outside := enroll.MintGuest("out of scope", []string{"%100"}, nil, 0)
	guest := enroll.MintGuest("read only", []string{pane.PaneID}, nil, 0)
	const owner = "binding-fixture-owner"
	local := httptest.NewServer(server.New(server.Config{Token: owner}, server.Deps{
		Enroll: enroll, TranscriptConditional: transcriptPaneReadConditional, TranscriptObserved: transcriptObservedForPane,
		SendWithReceipt: sendToPaneWithReceipt,
	}).Handler())
	defer local.Close()
	target, err := url.Parse(local.URL)
	if err != nil {
		t.Fatal(err)
	}
	const prefix = "/p12345"
	direct := httptest.NewTLSServer(http.StripPrefix(prefix, httputil.NewSingleHostReverseProxy(target)))
	defer direct.Close()

	type route struct {
		client     *http.Client
		base, auth string
	}
	routes := []route{{local.Client(), local.URL, owner}, {direct.Client(), direct.URL + prefix, paired.Token}}
	type reply struct {
		status int
		header http.Header
		body   []byte
	}
	read := func(r route, auth, tag, extra string) reply {
		t.Helper()
		req, err := http.NewRequest(http.MethodGet, r.base+"/api/transcript?recent=1&id="+url.QueryEscape(pane.PaneID)+extra, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+auth)
		req.Header.Set("If-None-Match", tag)
		res, err := r.client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		body, err := io.ReadAll(res.Body)
		if err != nil {
			t.Fatal(err)
		}
		return reply{res.StatusCode, res.Header, body}
	}
	const association = "X-Gtmux-Conversation-State"
	checkVerified := func(got reply) string {
		t.Helper()
		tag := got.header.Get("ETag")
		if got.status != 200 || got.header.Get(association) != "verified" || tag == "" ||
			!bytes.Contains(got.body, []byte("second synthetic turn")) || got.header.Get("X-Gtmux-Session-Reset") != "" {
			t.Fatalf("expected a verified 200 with existing history, status=%d headers=%v", got.status, got.header)
		}
		return tag
	}
	checkNotModified := func(got reply, tag string) {
		t.Helper()
		if got.status != 304 || len(got.body) != 0 || got.header.Get("ETag") != tag || got.header.Get(association) != "verified" {
			t.Fatalf("expected an empty verified 304 with the same tag, got %d", got.status)
		}
	}
	checkRefusal := func(got reply) {
		t.Helper()
		if got.status != 409 || !bytes.Contains(got.body, []byte("conversation-unassociated")) ||
			got.header.Get(association) == "verified" || got.header.Get("ETag") != "" {
			t.Fatalf("an old validator masked the association refusal, status=%d", got.status)
		}
	}
	checkInputRefused := func(r route, sendID string) {
		t.Helper()
		body, err := json.Marshal(map[string]any{"id": pane.PaneID, "text": "synthetic refused input", "enter": true, "send_id": sendID})
		if err != nil {
			t.Fatal(err)
		}
		request, err := http.NewRequest(http.MethodPost, r.base+"/api/send", bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Authorization", "Bearer "+r.auth)
		request.Header.Set("Content-Type", "application/json")
		response, err := r.client.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		got, err := io.ReadAll(response.Body)
		if err != nil || response.StatusCode != 400 || !bytes.Contains(got, []byte("not-submitted")) {
			t.Fatalf("managed input was not refused before submission, status=%d err=%v", response.StatusCode, err)
		}
		for _, path := range []string{sink, agentclient.InputDir()} {
			if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("refused input reached the terminal or native queue")
			}
		}
	}
	tags := make([]string, len(routes))
	var initial []byte
	var cursor string
	for i, r := range routes {
		got := read(r, r.auth, "", "")
		tags[i] = checkVerified(got)
		if i == 0 {
			initial = got.body
			var turns []transcript.Turn
			if err := json.Unmarshal(initial, &turns); err != nil || len(turns) == 0 || turns[0].HistoryBefore == "" {
				t.Fatal("initial history lacked its paging cursor", err)
			}
			cursor = turns[0].HistoryBefore
		} else if !bytes.Equal(initial, got.body) {
			t.Fatal("the two authenticated routes read different history")
		}
		checkNotModified(read(r, r.auth, tags[i], ""), tags[i])
		if got := read(r, "invalid", tags[i], ""); got.status != 401 {
			t.Fatalf("invalid authentication returned %d", got.status)
		}
		if got := read(r, outside.Token, tags[i], ""); got.status != 403 {
			t.Fatalf("out-of-scope guest returned %d", got.status)
		}
	}

	held, err := state.TryLease("codex-frontend-binding")
	if err != nil {
		t.Fatal(err)
	}
	defer held.Close()
	heldAt := time.Now()
	if _, err := resume.RefreshCodexFrontend(proof); !errors.Is(err, state.ErrLeaseHeld) {
		t.Fatal("fixture publisher did not encounter the held lease", err)
	}
	time.Sleep(time.Until(time.UnixMilli(proof.UpdatedAt).Add(5200 * time.Millisecond)))
	for i, r := range routes {
		checkRefusal(read(r, r.auth, tags[i], ""))
		checkRefusal(read(r, guest.Token, tags[i], "&observation=1"))
		checkInputRefused(r, fmt.Sprintf("expired-%d", i))
	}
	time.Sleep(time.Until(heldAt.Add(11 * time.Second)))
	_ = held.Close()

	refreshed, err := resume.RefreshCodexFrontend(proof)
	if err != nil {
		t.Fatal("normal renewal did not recover the original binding", err)
	}
	mismatch := original
	mismatch.HomeID = "different-fixture-home"
	writeJSON(indexPath, mismatch)
	for i, r := range routes {
		checkRefusal(read(r, r.auth, tags[i], ""))
		checkInputRefused(r, fmt.Sprintf("mismatch-%d", i))
	}
	writeJSON(indexPath, original)
	for i, r := range routes {
		got := read(r, r.auth, "", "")
		tags[i] = checkVerified(got)
		if !bytes.Equal(initial, got.body) {
			t.Fatal("recovering the original binding changed the history")
		}
		checkNotModified(read(r, r.auth, tags[i], ""), tags[i])
		paged := read(r, r.auth, tags[i], "&before="+url.QueryEscape(cursor))
		if paged.status != 200 || paged.header.Get("X-Gtmux-History-Page") != "1" || paged.header.Get("X-Gtmux-Session-Reset") != "" {
			t.Fatalf("original history cursor was not honored, status %d", paged.status)
		}
	}
	appendTurn("third synthetic turn", now.Add(23*time.Second))
	for i, r := range routes {
		got := read(r, r.auth, tags[i], "")
		if checkVerified(got) == tags[i] || !strings.Contains(string(got.body), "third synthetic turn") {
			t.Fatal("updated history reused the old validator")
		}
	}
	for range 16 {
		time.Sleep(time.Second)
		refreshed, err = resume.RefreshCodexFrontend(refreshed)
		if err != nil {
			t.Fatal("renewal failed during sustained recovery", err)
		}
		for _, r := range routes {
			checkVerified(read(r, r.auth, "", ""))
		}
	}
	if !enroll.Revoke(paired.ID) {
		t.Fatal("synthetic paired credential could not be revoked")
	}
	if got := read(routes[1], paired.Token, tags[1], ""); got.status != 401 {
		t.Fatalf("revoked credential returned %d", got.status)
	}
}
