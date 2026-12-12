package server

import (
	"sync"
	"testing"
)

func TestC2GC007PushManagerMonotonicPersistNeverOverwritesNewerSnapshot(t *testing.T) {
	var (
		mu          sync.Mutex
		saved       []DeviceToken
		persistHits int
	)
	pm := NewPushManager(nil, nil, func(snap []DeviceToken) {
		mu.Lock()
		saved = append([]DeviceToken(nil), snap...)
		persistHits++
		mu.Unlock()
	}, "Mac", nil)

	// 1. Register a token, then simulate an older snapshot arriving at persist
	//    AFTER Unregister has already persisted a newer generation.
	pm.Register(DeviceToken{Token: "tok-a", Platform: "ios", DeviceID: "dev-1"})
	pm.mu.Lock()
	staleGen, staleSnap := pm.persistSnapshotLocked()
	pm.mu.Unlock()

	pm.Unregister("tok-a")

	// Late arrival of the older snapshot must be dropped (staleGen <= savedGen).
	pm.persist(staleGen, staleSnap)
	mu.Lock()
	if len(saved) != 0 {
		t.Fatalf("stale snapshot resurrected unregistered token: %+v", saved)
	}
	mu.Unlock()

	// 2. Same guarantee across RegisterActivityStartFor, forgetActivityStartToken, and UnregisterByDevice.
	pm.Register(DeviceToken{Token: "tok-b", Platform: "ios", DeviceID: "dev-2"})
	pm.RegisterActivityStartFor("start-1", "production", "dev-2")

	pm.mu.Lock()
	olderGen, olderSnap := pm.persistSnapshotLocked()
	pm.mu.Unlock()

	pm.forgetActivityStartToken("start-1")
	pm.persist(olderGen, olderSnap)

	mu.Lock()
	if len(saved) != 1 || saved[0].ActivityStartToken != "" {
		t.Fatalf("stale snapshot resurrected forgotten activityStartToken: %+v", saved)
	}
	mu.Unlock()

	pm.mu.Lock()
	beforeRevokeGen, beforeRevokeSnap := pm.persistSnapshotLocked()
	pm.mu.Unlock()

	if removed := pm.UnregisterByDevice("dev-2"); removed != 1 {
		t.Fatalf("UnregisterByDevice removed = %d, want 1", removed)
	}
	pm.persist(beforeRevokeGen, beforeRevokeSnap)

	mu.Lock()
	if len(saved) != 0 {
		t.Fatalf("stale snapshot resurrected revoked device token: %+v", saved)
	}
	if persistHits == 0 {
		t.Fatal("expected at least one persist call")
	}
	mu.Unlock()
}
