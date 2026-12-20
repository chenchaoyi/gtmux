package app

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/chenchaoyi/gtmux/internal/dispatch"
	"github.com/chenchaoyi/gtmux/internal/server"
)

func TestMSD002PhoneInputOptsIntoDirectUserDeliveryAndKeepsDraftProtection(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	for _, id := range []string{"", "stable-phone-message"} {
		o := phoneDeliverOpts("%8", "codex", id, dispatch.Tuning{})
		if !o.DirectUserInput || o.ClobberDraft || o.DeliveryID != id {
			t.Fatal(o)
		}
	}
}

func TestMSD002PhoneReceiptCacheKeepsQueueMeaningAndExpiry(t *testing.T) {
	sendCacheMu.Lock()
	old := phoneReceipts
	phoneReceipts = map[string]phoneReceipt{}
	sendCacheMu.Unlock()
	t.Cleanup(func() { sendCacheMu.Lock(); phoneReceipts = old; sendCacheMu.Unlock() })
	key := "%1\x00same-id"
	rememberPhoneReceipt(key, server.InputReceipt{State: "queued", SendID: "same-id"})
	got, ok := readPhoneReceipt(key)
	if !ok || got.State != "queued" || got.SendID != "same-id" {
		t.Fatal(got, ok)
	}
	if _, ok := readPhoneReceipt("%2\x00same-id"); ok {
		t.Fatal("receipt crossed panes")
	}
	sendCacheMu.Lock()
	phoneReceipts[key] = phoneReceipt{receipt: got, at: time.Now().Unix() - sendCacheTTLSec - 1}
	sendCacheMu.Unlock()
	if _, ok := readPhoneReceipt(key); ok {
		t.Fatal("expired receipt revived")
	}
	rememberPhoneReceipt("fresh", server.InputReceipt{State: "accepted"})
	sendCacheMu.Lock()
	_, exists := phoneReceipts[key]
	sendCacheMu.Unlock()
	if exists {
		t.Fatal("expired receipt retained")
	}
}

func TestUSU001LookupPhoneSendStatusCoversReceiptsCommandsAndInFlight(t *testing.T) {
	sendCacheMu.Lock()
	oldReceipts := phoneReceipts
	oldSending := phoneSending
	phoneReceipts = map[string]phoneReceipt{}
	phoneSending = map[string]*inFlightPhoneSend{}
	sendCacheMu.Unlock()
	t.Cleanup(func() {
		sendCacheMu.Lock()
		phoneReceipts = oldReceipts
		phoneSending = oldSending
		sendCacheMu.Unlock()
	})

	rememberPhoneReceipt("%7\x00msg-1", server.InputReceipt{State: "submitted", SendID: "msg-1"})
	rememberPhoneReceipt("%7\x00cmd\x00cmd-1", server.InputReceipt{State: "submitted", SendID: "cmd-1"})
	sendCacheMu.Lock()
	phoneSending["%7\x00msg-flight"] = &inFlightPhoneSend{done: make(chan struct{})}
	sendCacheMu.Unlock()

	if status, rec := lookupPhoneSendStatus("%7", "msg-1"); status != "confirmed" || rec.State != "submitted" {
		t.Fatalf("plain receipt: got %q %+v", status, rec)
	}
	if status, rec := lookupPhoneSendStatus("%7", "cmd-1"); status != "confirmed" || rec.State != "submitted" {
		t.Fatalf("cmd receipt: got %q %+v", status, rec)
	}
	if status, _ := lookupPhoneSendStatus("%7", "msg-flight"); status != "in_flight" {
		t.Fatalf("in-flight send: got %q", status)
	}
	if status, _ := lookupPhoneSendStatus("%8", "msg-1"); status != "unknown" {
		t.Fatalf("other pane must be unknown: got %q", status)
	}
	if status, _ := lookupPhoneSendStatus("%7", "missing"); status != "unknown" {
		t.Fatalf("missing send: got %q", status)
	}
}

func isolatePhoneSendCache(t *testing.T) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	sendCacheMu.Lock()
	oldReceipts := phoneReceipts
	oldSending := phoneSending
	oldObserved := sendToPaneObservedFunc
	phoneReceipts = map[string]phoneReceipt{}
	phoneSending = map[string]*inFlightPhoneSend{}
	sendCacheMu.Unlock()
	t.Cleanup(func() {
		sendCacheMu.Lock()
		phoneReceipts = oldReceipts
		phoneSending = oldSending
		sendToPaneObservedFunc = oldObserved
		sendCacheMu.Unlock()
	})
}

func TestPSI001InFlightDuplicateSendIDCoalescesSuccessSingleExecution(t *testing.T) {
	isolatePhoneSendCache(t)

	started := make(chan struct{})
	release := make(chan struct{})
	var calls atomic.Int32
	sendToPaneObservedFunc = func(id, text, key string, enter bool, sendID string, observe func(dispatch.Result)) error {
		if calls.Add(1) == 1 {
			close(started)
			<-release
		}
		if observe != nil {
			observe(dispatch.Result{State: dispatch.StateSubmitted, Delivered: true})
		}
		return nil
	}

	const waiters = 4
	results := make([]server.InputReceipt, waiters+1)
	errs := make([]error, waiters+1)
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		results[0], errs[0] = sendToPaneWithReceiptCoreContext(context.Background(), "%7", "ship it", "", true, "dup-ok-1")
	}()

	<-started
	for i := 1; i <= waiters; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			results[idx], errs[idx] = sendToPaneWithReceiptCoreContext(context.Background(), "%7", "ship it", "", true, "dup-ok-1")
		}(i)
	}
	time.Sleep(25 * time.Millisecond)
	close(release)
	wg.Wait()

	if got := calls.Load(); got != 1 {
		t.Fatalf("underlying pane send executed %d times, want 1", got)
	}
	for i := range results {
		if errs[i] != nil {
			t.Fatalf("caller %d got unexpected err: %v", i, errs[i])
		}
		if results[i] != results[0] || results[i].State != "submitted" || results[i].SendID != "dup-ok-1" {
			t.Fatalf("caller %d receipt = %+v, want %+v", i, results[i], results[0])
		}
	}
	sendCacheMu.Lock()
	_, stillInFlight := phoneSending["%7\x00dup-ok-1"]
	_, cached := phoneReceipts["%7\x00dup-ok-1"]
	sendCacheMu.Unlock()
	if stillInFlight || !cached {
		t.Fatalf("expected clean post-success state: stillInFlight=%v cached=%v", stillInFlight, cached)
	}
}

func TestPSI001InFlightDuplicateSendIDPropagatesFailureAndAllowsFreshRetry(t *testing.T) {
	isolatePhoneSendCache(t)

	started := make(chan struct{})
	release := make(chan struct{})
	boom := errors.New("pane busy")
	var calls atomic.Int32
	sendToPaneObservedFunc = func(id, text, key string, enter bool, sendID string, observe func(dispatch.Result)) error {
		n := calls.Add(1)
		if n == 1 {
			close(started)
			<-release
			return boom
		}
		if observe != nil {
			observe(dispatch.Result{State: dispatch.StateSubmitted, Delivered: true})
		}
		return nil
	}

	var (
		r1, r2 server.InputReceipt
		e1, e2 error
		wg     sync.WaitGroup
	)
	wg.Add(1)
	go func() {
		defer wg.Done()
		r1, e1 = sendToPaneWithReceiptCoreContext(context.Background(), "%7", "retry me", "", true, "dup-fail-1")
	}()
	<-started
	wg.Add(1)
	go func() {
		defer wg.Done()
		r2, e2 = sendToPaneWithReceiptCoreContext(context.Background(), "%7", "retry me", "", true, "dup-fail-1")
	}()
	time.Sleep(25 * time.Millisecond)
	close(release)
	wg.Wait()

	if calls.Load() != 1 {
		t.Fatalf("first wave calls = %d, want 1", calls.Load())
	}
	if !errors.Is(e1, boom) || !errors.Is(e2, boom) {
		t.Fatalf("expected both callers to receive exact error %v, got e1=%v e2=%v (r1=%+v r2=%+v)", boom, e1, e2, r1, r2)
	}

	// Failed attempt must not cache receipt and must allow a fresh retry with the same send_id.
	r3, e3 := sendToPaneWithReceiptCoreContext(context.Background(), "%7", "retry me", "", true, "dup-fail-1")
	if e3 != nil || r3.State != "submitted" || r3.SendID != "dup-fail-1" {
		t.Fatalf("fresh retry after failure = (%+v, %v), want submitted", r3, e3)
	}
	if calls.Load() != 2 {
		t.Fatalf("expected fresh retry to execute underlying send (calls=%d, want 2)", calls.Load())
	}
}

func TestPSI001InFlightDuplicateWaiterRespectsContextCancelAndHTTPThreading(t *testing.T) {
	isolatePhoneSendCache(t)

	started := make(chan struct{})
	release := make(chan struct{})
	var calls atomic.Int32
	sendToPaneObservedFunc = func(id, text, key string, enter bool, sendID string, observe func(dispatch.Result)) error {
		if calls.Add(1) == 1 {
			close(started)
			<-release
		}
		if observe != nil {
			observe(dispatch.Result{State: dispatch.StateSubmitted, Delivered: true})
		}
		return nil
	}

	handler := server.New(server.Config{Token: "owner-tok"}, server.Deps{
		SendWithModeContext: sendToPaneWithModeContext,
	}).Handler()

	// Start primary request over HTTP POST /api/send.
	primaryDone := make(chan *httptest.ResponseRecorder, 1)
	go func() {
		req := httptest.NewRequest(http.MethodPost, "/api/send", strings.NewReader(`{"id":"%7","text":"hello","enter":true,"send_id":"dup-ctx-1"}`))
		req.Header.Set("Authorization", "Bearer owner-tok")
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)
		primaryDone <- rr
	}()

	<-started

	// Duplicate waiter cancels its request context promptly without aborting primary.
	waiterCtx, cancel := context.WithCancel(context.Background())
	waiterErr := make(chan error, 1)
	go func() {
		_, err := sendToPaneWithReceiptCoreContext(waiterCtx, "%7", "hello", "", true, "dup-ctx-1")
		waiterErr <- err
	}()
	time.Sleep(20 * time.Millisecond)
	cancel()

	select {
	case err := <-waiterErr:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("canceled waiter err = %v, want context.Canceled", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("canceled waiter did not return promptly")
	}

	// Primary is still unaffected and completes cleanly once released.
	close(release)
	rr := <-primaryDone
	if rr.Code != http.StatusOK {
		t.Fatalf("primary HTTP /api/send = %d %s, want 200", rr.Code, rr.Body.String())
	}
	var body struct {
		Delivery *server.InputReceipt `json:"delivery"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode primary response: %v", err)
	}
	if body.Delivery == nil || body.Delivery.SendID != "dup-ctx-1" || body.Delivery.State != "submitted" {
		t.Fatalf("unexpected primary delivery receipt: %+v", body.Delivery)
	}
	if calls.Load() != 1 {
		t.Fatalf("underlying send calls = %d, want 1", calls.Load())
	}
	sendCacheMu.Lock()
	remaining := len(phoneSending)
	sendCacheMu.Unlock()
	if remaining != 0 {
		t.Fatalf("phoneSending leaked %d entries", remaining)
	}
}

func TestPSI001InFlightPrimaryPanicReleasesWaitersAndCleansMap(t *testing.T) {
	isolatePhoneSendCache(t)

	started := make(chan struct{})
	release := make(chan struct{})
	sendToPaneObservedFunc = func(id, text, key string, enter bool, sendID string, observe func(dispatch.Result)) error {
		close(started)
		<-release
		panic("synthetic send panic")
	}

	primaryPanicked := make(chan any, 1)
	go func() {
		defer func() { primaryPanicked <- recover() }()
		_, _ = sendToPaneWithReceiptCoreContext(context.Background(), "%7", "boom", "", true, "dup-panic-1")
	}()
	<-started

	waiterErr := make(chan error, 1)
	go func() {
		_, err := sendToPaneWithReceiptCoreContext(context.Background(), "%7", "boom", "", true, "dup-panic-1")
		waiterErr <- err
	}()
	time.Sleep(20 * time.Millisecond)
	close(release)

	if rec := <-primaryPanicked; rec == nil {
		t.Fatal("expected primary panic to propagate")
	}
	select {
	case err := <-waiterErr:
		if err == nil {
			t.Fatal("expected waiter to receive error after primary panic")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("waiter hung after primary panic")
	}
	sendCacheMu.Lock()
	remaining := len(phoneSending)
	sendCacheMu.Unlock()
	if remaining != 0 {
		t.Fatalf("phoneSending leaked %d entries after panic", remaining)
	}
}
