package grounding

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestSnapshotStoreExpire(t *testing.T) {
	clock := &testClock{now: time.Date(2026, 8, 31, 0, 0, 0, 0, time.UTC)}
	store := NewSnapshotStore(StoreOptions{Clock: clock, IDGenerator: sequenceIDs(), SnapshotTTL: time.Minute})
	if err := store.Put(PageContextSnapshot{SnapshotID: "snapshot-1", ProfileID: "profile", TargetID: "target", CapturedAt: clock.Now()}); err != nil {
		t.Fatal(err)
	}
	clock.Advance(time.Minute)
	if _, err := store.Get("snapshot-1"); !IsErrorCode(err, CodeSnapshotExpired) {
		t.Fatalf("expected expired snapshot, got %v", err)
	}
}

func TestSnapshotStoreEvict(t *testing.T) {
	clock := &testClock{now: time.Date(2026, 8, 31, 0, 0, 0, 0, time.UTC)}
	store := NewSnapshotStore(StoreOptions{Clock: clock, IDGenerator: sequenceIDs(), ProfileLimit: 2, TotalLimit: 3})
	for _, id := range []string{"one", "two", "three"} {
		if err := store.Put(PageContextSnapshot{SnapshotID: id, ProfileID: "profile", TargetID: "target", CapturedAt: clock.Now()}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := store.Get("one"); !IsErrorCode(err, CodeSnapshotRevoked) {
		t.Fatalf("oldest snapshot was not evicted: %v", err)
	}
	if _, err := store.Get("two"); err != nil {
		t.Fatal(err)
	}
}

func TestSnapshotStoreRevokeConcurrent(t *testing.T) {
	store := NewSnapshotStore(StoreOptions{IDGenerator: sequenceIDs()})
	if err := store.Put(PageContextSnapshot{SnapshotID: "snapshot", ProfileID: "profile", TargetID: "target", CapturedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	var wait sync.WaitGroup
	for index := 0; index < 20; index++ {
		wait.Add(1)
		go func() {
			defer wait.Done()
			_, _ = store.Get("snapshot")
			store.RevokeSnapshot("snapshot")
		}()
	}
	wait.Wait()
	if _, err := store.Get("snapshot"); !IsErrorCode(err, CodeSnapshotRevoked) {
		t.Fatalf("snapshot survived revoke: %v", err)
	}
}

func TestUserPickTokenExpire(t *testing.T) {
	clock := &testClock{now: time.Date(2026, 8, 31, 0, 0, 0, 0, time.UTC)}
	store := NewSnapshotStore(StoreOptions{Clock: clock, IDGenerator: sequenceIDs(), UserPickTTL: time.Minute})
	token, err := store.RegisterUserPick(UserPickObservation{ProfileID: "profile", TargetID: "target"})
	if err != nil {
		t.Fatal(err)
	}
	clock.Advance(time.Minute)
	if _, err := store.ConsumeUserPick(token.Token); !IsErrorCode(err, CodeUserPickExpired) {
		t.Fatalf("expected expired user pick, got %v", err)
	}
}

func TestUserPickTokenConcurrent(t *testing.T) {
	store := NewSnapshotStore(StoreOptions{IDGenerator: sequenceIDs()})
	token, err := store.RegisterUserPick(UserPickObservation{ProfileID: "profile", TargetID: "target"})
	if err != nil {
		t.Fatal(err)
	}
	var wins atomic.Int32
	var wait sync.WaitGroup
	for index := 0; index < 20; index++ {
		wait.Add(1)
		go func() {
			defer wait.Done()
			if _, consumeErr := store.ConsumeUserPick(token.Token); consumeErr == nil {
				wins.Add(1)
			}
		}()
	}
	wait.Wait()
	if wins.Load() != 1 {
		t.Fatalf("consume winners = %d, want 1", wins.Load())
	}
}

func TestUserPickTokenRegisterPurgesExpiredAndCapsDeterministically(t *testing.T) {
	clock := &testClock{now: time.Date(2026, 8, 31, 0, 0, 0, 0, time.UTC)}
	store := NewSnapshotStore(StoreOptions{Clock: clock, IDGenerator: sequenceIDs(), UserPickTTL: time.Minute, TotalLimit: 2})
	expired, err := store.RegisterUserPick(UserPickObservation{ProfileID: "profile", TargetID: "target"})
	if err != nil {
		t.Fatal(err)
	}
	clock.Advance(time.Minute)
	second, err := store.RegisterUserPick(UserPickObservation{ProfileID: "profile", TargetID: "target"})
	if err != nil {
		t.Fatal(err)
	}
	if len(store.userPicks) != 1 {
		t.Fatalf("expired user picks retained: %d", len(store.userPicks))
	}
	third, _ := store.RegisterUserPick(UserPickObservation{ProfileID: "profile", TargetID: "target"})
	fourth, _ := store.RegisterUserPick(UserPickObservation{ProfileID: "profile", TargetID: "target"})
	if _, err := store.ConsumeUserPick(expired.Token); !IsErrorCode(err, CodeUserPickNotFound) {
		t.Fatalf("purged token error = %v", err)
	}
	if _, err := store.ConsumeUserPick(second.Token); !IsErrorCode(err, CodeUserPickNotFound) {
		t.Fatalf("oldest capped token survived: %v", err)
	}
	for _, token := range []string{third.Token, fourth.Token} {
		if _, err := store.ConsumeUserPick(token); err != nil {
			t.Fatalf("retained token %s failed: %v", token, err)
		}
	}
}

func TestSnapshotStoreRestartEmpty(t *testing.T) {
	store := NewSnapshotStore(StoreOptions{IDGenerator: sequenceIDs()})
	if err := store.Put(PageContextSnapshot{SnapshotID: "snapshot", ProfileID: "profile", TargetID: "target"}); err != nil {
		t.Fatal(err)
	}
	store.Shutdown()
	restarted := NewSnapshotStore(StoreOptions{IDGenerator: sequenceIDs()})
	if _, err := restarted.Get("snapshot"); !IsErrorCode(err, CodeSnapshotNotFound) {
		t.Fatalf("snapshot survived restart: %v", err)
	}
}
