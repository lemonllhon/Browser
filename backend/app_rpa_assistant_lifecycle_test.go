package backend

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"testing"

	"trace-browser/backend/internal/rpaassistant/providersettings"
	"trace-browser/backend/internal/rpaassistant/store"
	"trace-browser/backend/internal/transport/protoipc"
)

type fakeRpaAssistantPrivateStore struct {
	path     string
	closeErr error
	onClose  func()
}

type recordingRpaAssistantPrivateStore struct {
	rpaAssistantPrivateStore
	onClose func()
}

func (s *recordingRpaAssistantPrivateStore) Close() error {
	if s.onClose != nil {
		s.onClose()
	}
	return s.rpaAssistantPrivateStore.Close()
}

func (s *fakeRpaAssistantPrivateStore) Path() string {
	return s.path
}

func (s *fakeRpaAssistantPrivateStore) Close() error {
	if s.onClose != nil {
		s.onClose()
	}
	return s.closeErr
}

func TestRpaAssistantProviderLifecycle(t *testing.T) {
	registry := newRpaAssistantOperationRegistry()
	registry.resume()
	privateStore := &fakeRpaAssistantPrivateStore{path: filepath.Join(t.TempDir(), "local-private", "rpa-assistant.db")}
	runtime := &rpaAssistantRuntime{
		private:    privateStore,
		settings:   &fakeRpaAssistantSettingsService{},
		operations: registry,
	}
	runtime.maintenance = &rpaAssistantMaintenanceCoordinator{runtime: runtime}
	operationCtx, done, err := registry.begin(context.Background(), "active-provider-operation")
	if err != nil {
		t.Fatal(err)
	}
	drained := make(chan struct{})
	go func() {
		<-operationCtx.Done()
		done()
		close(drained)
	}()
	if err := runtime.close(); err != nil {
		t.Fatal(err)
	}
	<-drained
	if runtime.private != nil || runtime.settings != nil {
		t.Fatal("shutdown retained private store or settings service")
	}
}

func TestExplicitInitializeAIMaintenanceWindows(t *testing.T) {
	t.Run("ordered active operation drain and open sqlite reopen", func(t *testing.T) {
		root := t.TempDir()
		privateStore, err := store.Open(root)
		if err != nil {
			t.Fatal(err)
		}
		var orderMu sync.Mutex
		var order []string
		appendOrder := func(step string) {
			orderMu.Lock()
			order = append(order, step)
			orderMu.Unlock()
		}
		service := &fakeRpaAssistantSettingsService{onPurge: func() { appendOrder("purge") }}
		recordedStore := &recordingRpaAssistantPrivateStore{rpaAssistantPrivateStore: privateStore, onClose: func() { appendOrder("close") }}
		registry := newRpaAssistantOperationRegistry()
		registry.resume()
		runtime := &rpaAssistantRuntime{
			private:    recordedStore,
			settings:   service,
			operations: registry,
			removeAll: func(path string) error {
				appendOrder("remove")
				return os.RemoveAll(path)
			},
		}
		runtime.openStore = func(context.Context) (rpaAssistantPrivateStore, rpaAssistantSettingsService, error) {
			appendOrder("reopen")
			reopened, err := store.Open(root)
			return reopened, &fakeRpaAssistantSettingsService{}, err
		}
		runtime.maintenance = &rpaAssistantMaintenanceCoordinator{runtime: runtime}

		operationCtx, done, err := registry.begin(context.Background(), "active-discovery")
		if err != nil {
			t.Fatal(err)
		}
		go func() {
			<-operationCtx.Done()
			appendOrder("cancel_wait")
			done()
		}()
		if err := runtime.maintenance.InitializeSystem(context.Background(), func() error {
			if _, done, beginErr := registry.begin(context.Background(), "blocked-during-reset"); beginErr == nil {
				done()
				t.Fatal("provider admission resumed before outer reset completed")
			}
			appendOrder("reset")
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		defer runtime.close()
		orderMu.Lock()
		gotOrder := append([]string(nil), order...)
		orderMu.Unlock()
		if !reflect.DeepEqual(gotOrder, []string{"cancel_wait", "purge", "close", "remove", "reopen", "reset"}) {
			t.Fatalf("maintenance order changed: %v", gotOrder)
		}
		if _, err := os.Stat(filepath.Join(root, store.PrivateDatabaseRelativePath)); err != nil {
			t.Fatalf("empty private store was not reopened: %v", err)
		}
	})

	t.Run("key delete or purge failure preserves open store", func(t *testing.T) {
		privateStore := &fakeRpaAssistantPrivateStore{path: filepath.Join(t.TempDir(), "local-private", "rpa-assistant.db")}
		service := &fakeRpaAssistantSettingsService{purgeErr: errors.New("credential delete failed")}
		runtime := newMaintenanceTestRuntime(privateStore, service)
		if err := runtime.maintenance.InitializeSystem(context.Background(), nil); err == nil || sanitizeRpaAssistantError(err).code != "provider_maintenance_purge_failed" {
			t.Fatalf("unexpected purge failure: %v", err)
		}
		if runtime.private != privateStore || runtime.settings != service {
			t.Fatal("purge failure discarded prior store")
		}
		assertRpaAssistantRegistryAccepting(t, runtime.operations)
	})

	t.Run("outer reset failure resumes only after callback returns", func(t *testing.T) {
		privateStore := &fakeRpaAssistantPrivateStore{path: filepath.Join(t.TempDir(), "local-private", "rpa-assistant.db")}
		runtimeState := newMaintenanceTestRuntime(privateStore, &fakeRpaAssistantSettingsService{})
		resetErr := errors.New("outer reset failed")
		err := runtimeState.maintenance.InitializeSystem(context.Background(), func() error {
			if _, done, beginErr := runtimeState.operations.begin(context.Background(), "blocked-during-failed-reset"); beginErr == nil {
				done()
				t.Fatal("provider admission resumed inside failed outer reset")
			}
			return resetErr
		})
		if !errors.Is(err, resetErr) {
			t.Fatalf("outer reset error = %v", err)
		}
		assertRpaAssistantRegistryAccepting(t, runtimeState.operations)
	})

	t.Run("close failure aborts before directory removal", func(t *testing.T) {
		var removed bool
		privateStore := &fakeRpaAssistantPrivateStore{path: filepath.Join(t.TempDir(), "local-private", "rpa-assistant.db"), closeErr: errors.New("close failed")}
		runtime := newMaintenanceTestRuntime(privateStore, &fakeRpaAssistantSettingsService{})
		runtime.removeAll = func(string) error { removed = true; return nil }
		if err := runtime.maintenance.InitializeSystem(context.Background(), nil); err == nil || sanitizeRpaAssistantError(err).code != "provider_maintenance_close_failed" {
			t.Fatalf("unexpected close failure: %v", err)
		}
		if removed {
			t.Fatal("directory removal ran after close failure")
		}
		assertRpaAssistantRegistryAccepting(t, runtime.operations)
	})

	t.Run("directory delete failure reopens purged store", func(t *testing.T) {
		privateStore := &fakeRpaAssistantPrivateStore{path: filepath.Join(t.TempDir(), "local-private", "rpa-assistant.db")}
		runtime := newMaintenanceTestRuntime(privateStore, &fakeRpaAssistantSettingsService{})
		runtime.removeAll = func(string) error { return errors.New("remove failed") }
		if err := runtime.maintenance.InitializeSystem(context.Background(), nil); err == nil || sanitizeRpaAssistantError(err).code != "provider_maintenance_remove_failed" {
			t.Fatalf("unexpected remove failure: %v", err)
		}
		if runtime.private == nil || runtime.settings == nil {
			t.Fatal("remove failure did not reopen private store")
		}
		assertRpaAssistantRegistryAccepting(t, runtime.operations)
	})

	t.Run("reopen failure leaves admission closed", func(t *testing.T) {
		privateStore := &fakeRpaAssistantPrivateStore{path: filepath.Join(t.TempDir(), "local-private", "rpa-assistant.db")}
		runtime := newMaintenanceTestRuntime(privateStore, &fakeRpaAssistantSettingsService{})
		runtime.openStore = func(context.Context) (rpaAssistantPrivateStore, rpaAssistantSettingsService, error) {
			return nil, nil, errors.New("reopen failed")
		}
		if err := runtime.maintenance.InitializeSystem(context.Background(), nil); err == nil || sanitizeRpaAssistantError(err).code != "provider_maintenance_reopen_failed" {
			t.Fatalf("unexpected reopen failure: %v", err)
		}
		if _, done, beginErr := runtime.operations.begin(context.Background(), "must-not-start"); beginErr == nil {
			done()
			t.Fatal("provider admission reopened without a usable store")
		}
	})
}

func TestRpaAssistantStartupOpenFailureRetriesThroughSettingsGet(t *testing.T) {
	registry := newRpaAssistantOperationRegistry()
	runtime := &rpaAssistantRuntime{operations: registry}
	privateStore := &fakeRpaAssistantPrivateStore{path: filepath.Join(t.TempDir(), "local-private", "rpa-assistant.db")}
	service := &fakeRpaAssistantSettingsService{snapshot: providersettings.ProviderSnapshot{Revision: 3}}
	attempts := 0
	runtime.openStore = func(context.Context) (rpaAssistantPrivateStore, rpaAssistantSettingsService, error) {
		attempts++
		if attempts == 1 {
			return nil, nil, errors.New("raw-open-path-canary")
		}
		return privateStore, service, nil
	}
	runtime.maintenance = &rpaAssistantMaintenanceCoordinator{runtime: runtime}

	if err := runtime.ensureOpen(context.Background()); err == nil || sanitizeRpaAssistantError(err).code != "provider_settings_unavailable" || strings.Contains(err.Error(), "raw-open-path-canary") {
		t.Fatalf("startup open failure was not sanitized: %v", err)
	}
	app := NewApp(t.TempDir())
	app.rpaAssistant = runtime
	payload, rpcErr := app.handleProtoRpaAssistantProviderSettingsGet(context.Background(), protoipc.Envelope{RequestID: "retry-settings"})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	snapshot, err := protoipc.DecodeRpaAssistantProviderSnapshot(payload)
	if err != nil || snapshot.Revision != 3 || attempts != 2 {
		t.Fatalf("settings retry result = %#v, attempts=%d, err=%v", snapshot, attempts, err)
	}
	assertRpaAssistantRegistryAccepting(t, registry)
}

func TestRpaAssistantShutdownPreventsMaintenanceReopen(t *testing.T) {
	runtime := newMaintenanceTestRuntime(
		&fakeRpaAssistantPrivateStore{path: filepath.Join(t.TempDir(), "local-private", "rpa-assistant.db")},
		&fakeRpaAssistantSettingsService{},
	)
	opens := 0
	runtime.openStore = func(context.Context) (rpaAssistantPrivateStore, rpaAssistantSettingsService, error) {
		opens++
		return &fakeRpaAssistantPrivateStore{path: filepath.Join(t.TempDir(), "local-private", "rpa-assistant.db")}, &fakeRpaAssistantSettingsService{}, nil
	}
	if err := runtime.close(); err != nil {
		t.Fatal(err)
	}
	resetCalled := false
	err := runtime.maintenance.InitializeSystem(context.Background(), func() error {
		resetCalled = true
		return nil
	})
	if err == nil || sanitizeRpaAssistantError(err).code != "provider_settings_unavailable" {
		t.Fatalf("maintenance after shutdown error = %v", err)
	}
	if opens != 0 || resetCalled || runtime.hasUsableStore() {
		t.Fatalf("shutdown allowed maintenance recovery: opens=%d reset=%v usable=%v", opens, resetCalled, runtime.hasUsableStore())
	}
	if _, done, beginErr := runtime.operations.begin(context.Background(), "after-shutdown"); beginErr == nil {
		done()
		t.Fatal("provider admission resumed after shutdown")
	}
}

func TestRpaAssistantShutdownIntentStopsInFlightMaintenanceRecovery(t *testing.T) {
	enteredPurge := make(chan struct{})
	releasePurge := make(chan struct{})
	service := &fakeRpaAssistantSettingsService{onPurge: func() {
		close(enteredPurge)
		<-releasePurge
	}}
	runtimeState := newMaintenanceTestRuntime(
		&fakeRpaAssistantPrivateStore{path: filepath.Join(t.TempDir(), "local-private", "rpa-assistant.db")},
		service,
	)
	opens := 0
	runtimeState.openStore = func(context.Context) (rpaAssistantPrivateStore, rpaAssistantSettingsService, error) {
		opens++
		return &fakeRpaAssistantPrivateStore{path: filepath.Join(t.TempDir(), "local-private", "rpa-assistant.db")}, &fakeRpaAssistantSettingsService{}, nil
	}
	resetCalled := false
	maintenanceDone := make(chan error, 1)
	go func() {
		maintenanceDone <- runtimeState.maintenance.InitializeSystem(context.Background(), func() error {
			resetCalled = true
			return nil
		})
	}()
	<-enteredPurge
	shutdownDone := make(chan error, 1)
	go func() { shutdownDone <- runtimeState.close() }()
	for !runtimeState.maintenance.shutdownRequested.Load() {
		runtime.Gosched()
	}
	close(releasePurge)
	if err := <-maintenanceDone; err == nil {
		t.Fatal("maintenance succeeded after shutdown intent")
	}
	if err := <-shutdownDone; err != nil {
		t.Fatal(err)
	}
	if opens != 0 || resetCalled || runtimeState.hasUsableStore() {
		t.Fatalf("maintenance survived shutdown: opens=%d reset=%v usable=%v", opens, resetCalled, runtimeState.hasUsableStore())
	}
}

func newMaintenanceTestRuntime(privateStore rpaAssistantPrivateStore, service rpaAssistantSettingsService) *rpaAssistantRuntime {
	registry := newRpaAssistantOperationRegistry()
	registry.resume()
	runtime := &rpaAssistantRuntime{
		private:    privateStore,
		settings:   service,
		operations: registry,
		removeAll:  func(string) error { return nil },
	}
	runtime.openStore = func(context.Context) (rpaAssistantPrivateStore, rpaAssistantSettingsService, error) {
		return &fakeRpaAssistantPrivateStore{path: privateStore.Path()}, &fakeRpaAssistantSettingsService{}, nil
	}
	runtime.maintenance = &rpaAssistantMaintenanceCoordinator{runtime: runtime}
	return runtime
}

func assertRpaAssistantRegistryAccepting(t *testing.T, registry *rpaAssistantOperationRegistry) {
	t.Helper()
	_, done, err := registry.begin(context.Background(), "admission-check")
	if err != nil {
		t.Fatalf("provider admission did not recover: %v", err)
	}
	done()
}
