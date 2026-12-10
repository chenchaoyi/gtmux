package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
)

// CQH-002: saveHQNotifyLedger writes atomically with 0600 permissions.
func TestCQH002SaveHQNotifyLedgerAtomicPrivateWrite(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	prevUmask := syscall.Umask(0)
	defer syscall.Umask(prevUmask)

	saveHQNotifyLedger(HQNotifyLedger{SentAt: []int64{100}, DedupAt: map[string]int64{"k1": 100}})
	path := hqNotifyLedgerPath()
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatal(err)
	}
	before, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}

	saveHQNotifyLedger(HQNotifyLedger{SentAt: []int64{100, 200}, DedupAt: map[string]int64{"k1": 100, "k2": 200}})
	after, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if after.Mode().Perm() != 0o600 {
		t.Fatalf("hq-notify-ledger.json mode = %o, want 0600", after.Mode().Perm())
	}
	if os.SameFile(before, after) {
		t.Fatal("hq-notify-ledger.json was overwritten in place instead of atomic replacement")
	}
	got := loadHQNotifyLedger()
	if len(got.SentAt) != 2 || got.DedupAt["k2"] != 200 {
		t.Fatalf("unexpected reloaded ledger: %+v", got)
	}
}

// CQH-009: concurrent POST /api/hq/notify requests serialize through Server.hqNotifyMu
// so duplicate payloads cannot bypass dedup and distinct payloads cannot bypass the hourly cap.
func TestCQH009HandleHQNotifySerializesConcurrentRequests(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	var relayCalls atomic.Int64
	relay := onSendRelay{send: func(PushIntent) error {
		relayCalls.Add(1)
		return nil
	}}
	pm := NewPushManager(relay, nil, nil, "test-mac", nil)
	pm.Register(DeviceToken{
		Token:    "deadbeef0123456789abcdef01234567",
		Platform: "ios",
		DeviceID: "dev-1",
		Origin:   originMaster,
		Kinds:    []string{"waiting", KindHQHighlight},
	})

	srv := New(Config{Token: "master-secret"}, Deps{
		Push: pm,
		HQNotifyContext: func(now int64) (bool, string) {
			return false, "away"
		},
	})
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	// 1. Burst of identical requests: exactly 1 must send, all others dedup-cooldown.
	const dupN = 12
	var wg sync.WaitGroup
	var sentCount, dedupCount atomic.Int64
	start := make(chan struct{})
	for i := 0; i < dupN; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			body, _ := json.Marshal(HQNotifyRequest{
				Title:    "CI green",
				Body:     "PR #42 ready to merge",
				MatterID: "m-same",
				HarmTier: "high",
			})
			req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/hq/notify", bytes.NewReader(body))
			req.Header.Set("Authorization", "Bearer master-secret")
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Errorf("POST /api/hq/notify: %v", err)
				return
			}
			defer resp.Body.Close()
			var res HQNotifyResult
			if err := json.NewDecoder(resp.Body).Decode(&res); err != nil {
				t.Errorf("decode response: %v", err)
				return
			}
			if res.Sent > 0 {
				sentCount.Add(1)
			} else if res.Suppressed && res.Reason == "dedup-cooldown" {
				dedupCount.Add(1)
			}
		}()
	}
	close(start)
	wg.Wait()

	if sentCount.Load() != 1 || dedupCount.Load() != dupN-1 {
		t.Fatalf("duplicate burst: sent=%d dedup=%d (want 1 and %d)", sentCount.Load(), dedupCount.Load(), dupN-1)
	}

	// 2. Burst of distinct high-harm requests: total sent across both bursts must not
	// exceed DefaultHQNotifyMaxPerHour (3).
	const distinctN = 8
	var extraSent, rateLimited atomic.Int64
	start2 := make(chan struct{})
	for i := 0; i < distinctN; i++ {
		wg.Add(1)
		idx := i
		go func() {
			defer wg.Done()
			<-start2
			body, _ := json.Marshal(HQNotifyRequest{
				Title:    "Distinct alert",
				Body:     "Body",
				MatterID: "m-distinct-" + string(rune('a'+idx)),
				HarmTier: "high",
			})
			req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/hq/notify", bytes.NewReader(body))
			req.Header.Set("Authorization", "Bearer master-secret")
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Errorf("POST distinct: %v", err)
				return
			}
			defer resp.Body.Close()
			var res HQNotifyResult
			if err := json.NewDecoder(resp.Body).Decode(&res); err != nil {
				t.Errorf("decode distinct: %v", err)
				return
			}
			if res.Sent > 0 {
				extraSent.Add(1)
			} else if res.Suppressed && res.Reason == "rate-limited" {
				rateLimited.Add(1)
			}
		}()
	}
	close(start2)
	wg.Wait()

	totalSent := sentCount.Load() + extraSent.Load()
	if totalSent != DefaultHQNotifyMaxPerHour {
		t.Fatalf("total sent = %d, want exactly DefaultHQNotifyMaxPerHour (%d); rateLimited=%d",
			totalSent, DefaultHQNotifyMaxPerHour, rateLimited.Load())
	}
	if led := loadHQNotifyLedger(); len(led.SentAt) != DefaultHQNotifyMaxPerHour {
		t.Fatalf("persisted ledger SentAt len = %d, want %d", len(led.SentAt), DefaultHQNotifyMaxPerHour)
	}
}
