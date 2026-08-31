package backend

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"

	"trace-browser/backend/internal/rpaassistant/store"
)

type rpaAssistantMaintenanceCoordinator struct {
	mu                sync.Mutex
	runtime           *rpaAssistantRuntime
	shutdownRequested atomic.Bool
	shutdown          bool
}

type rpaAssistantDowngradePurgeResult struct {
	Code                    string `json:"code"`
	CredentialDeleted       bool   `json:"credentialDeleted"`
	PhysicalErasureComplete bool   `json:"physicalErasureComplete"`
	PrivateDirectoryRemoved bool   `json:"privateDirectoryRemoved"`
	DowngradeAllowed        bool   `json:"downgradeAllowed"`
}

func (c *rpaAssistantMaintenanceCoordinator) PurgeForDowngrade(ctx context.Context, confirmation string) (rpaAssistantDowngradePurgeResult, error) {
	if confirmation != store.DowngradePurgeConfirmation {
		return rpaAssistantDowngradePurgeResult{Code: "confirmation_required"}, store.ErrDowngradeConfirmationRequired
	}
	if c == nil || c.runtime == nil {
		return rpaAssistantDowngradePurgeResult{}, newRpaAssistantError("downgrade_purge_unavailable", "Downgrade purge is unavailable.", false, nil)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.shutdownRequested.Load() || c.shutdown {
		return rpaAssistantDowngradePurgeResult{}, newRpaAssistantError("downgrade_purge_unavailable", "Downgrade purge is unavailable.", false, nil)
	}
	runtime := c.runtime
	if runtime.generation != nil {
		runtime.generation.ProviderChanged()
	}
	if err := runtime.operations.stopAndWait(ctx); err != nil {
		return rpaAssistantDowngradePurgeResult{}, newRpaAssistantError("downgrade_purge_cancel_failed", "Assistant operations could not be stopped.", true, err)
	}
	if runtime.generation != nil {
		if err := runtime.generation.WaitIdle(ctx); err != nil {
			return rpaAssistantDowngradePurgeResult{}, newRpaAssistantError("downgrade_purge_cancel_failed", "Assistant generation could not be drained.", true, err)
		}
	}
	runtime.mu.RLock()
	service := runtime.settings
	privateStore := runtime.private
	attachments := runtime.attachments
	runtime.mu.RUnlock()
	concrete, ok := privateStore.(*store.Store)
	if service == nil || !ok || concrete == nil {
		return rpaAssistantDowngradePurgeResult{}, newRpaAssistantError("downgrade_purge_unavailable", "Assistant private storage is unavailable.", false, nil)
	}
	privateDirectory, err := privateDirectoryForStore(privateStore)
	if err != nil {
		return rpaAssistantDowngradePurgeResult{}, err
	}
	if err := service.PurgeAll(ctx); err != nil {
		return rpaAssistantDowngradePurgeResult{}, newRpaAssistantError("downgrade_credential_purge_failed", "Provider credential cleanup failed; downgrade is blocked.", false, err)
	}
	physical, err := concrete.PurgeForDowngrade(ctx, confirmation)
	if err != nil || !physical.PhysicalErasureComplete || !physical.ReadyForRemoval {
		return rpaAssistantDowngradePurgeResult{}, newRpaAssistantError("downgrade_erasure_incomplete", "Assistant private erasure is incomplete; downgrade is blocked.", false, err)
	}
	if attachments != nil {
		attachments.ClearMemory()
	}
	if err := privateStore.Close(); err != nil {
		return rpaAssistantDowngradePurgeResult{}, newRpaAssistantError("downgrade_close_failed", "Assistant private storage could not be closed; downgrade is blocked.", false, err)
	}
	runtime.mu.Lock()
	if runtime.purgeCancel != nil {
		runtime.purgeCancel()
		runtime.purgeCancel = nil
	}
	runtime.private, runtime.settings, runtime.repair, runtime.sessions, runtime.attachments = nil, nil, nil, nil, nil
	runtime.mu.Unlock()
	if runtime.generation != nil {
		runtime.generation.SetAttachmentService(nil)
	}
	if err := runtime.removeAll(privateDirectory); err != nil {
		return rpaAssistantDowngradePurgeResult{}, newRpaAssistantError("downgrade_remove_failed", "Assistant private directory could not be removed; downgrade is blocked.", false, err)
	}
	for _, path := range []string{privateDirectory, concrete.Path(), concrete.Path() + "-wal", concrete.Path() + "-shm"} {
		if _, statErr := os.Lstat(filepath.Clean(path)); !os.IsNotExist(statErr) {
			return rpaAssistantDowngradePurgeResult{}, newRpaAssistantError("downgrade_verify_failed", fmt.Sprintf("Assistant private path remains: %s", filepath.Base(path)), false, statErr)
		}
	}
	return rpaAssistantDowngradePurgeResult{Code: "purged", CredentialDeleted: true, PhysicalErasureComplete: true, PrivateDirectoryRemoved: true, DowngradeAllowed: true}, nil
}

func (c *rpaAssistantMaintenanceCoordinator) EnsureOpen(ctx context.Context) error {
	if c == nil || c.runtime == nil {
		return newRpaAssistantError("provider_settings_unavailable", "Provider settings are unavailable.", true, nil)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.shutdownRequested.Load() || c.shutdown {
		return newRpaAssistantError("provider_settings_unavailable", "Provider settings are unavailable.", true, nil)
	}
	if c.runtime.hasUsableStore() {
		c.runtime.operations.resume()
		return nil
	}
	if err := c.openLocked(ctx); err != nil {
		c.runtime.operations.pause()
		return sanitizeRpaAssistantOpenError(err)
	}
	if c.shutdownRequested.Load() {
		c.runtime.operations.pause()
		return newRpaAssistantError("provider_settings_unavailable", "Provider settings are unavailable.", true, nil)
	}
	c.runtime.operations.resume()
	return nil
}

func (c *rpaAssistantMaintenanceCoordinator) InitializeSystem(ctx context.Context, reset func() error) error {
	if c == nil || c.runtime == nil {
		if reset != nil {
			return reset()
		}
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.shutdownRequested.Load() || c.shutdown {
		return newRpaAssistantError("provider_settings_unavailable", "Provider settings are unavailable.", true, nil)
	}
	runtime := c.runtime
	if runtime.generation != nil {
		runtime.generation.ProviderChanged()
	}
	if err := runtime.operations.stopAndWait(ctx); err != nil {
		return newRpaAssistantError("provider_maintenance_cancel_failed", "Provider operations could not be stopped.", true, err)
	}
	if runtime.generation != nil {
		if err := runtime.generation.WaitIdle(ctx); err != nil {
			return newRpaAssistantError("provider_maintenance_cancel_failed", "Provider generation could not be drained.", true, err)
		}
	}
	resumeWhenDone := true
	defer func() {
		if resumeWhenDone && !c.shutdownRequested.Load() && !c.shutdown && runtime.hasUsableStore() {
			runtime.operations.resume()
			if runtime.generation != nil {
				runtime.generation.ResumeProvider()
			}
		}
	}()

	runtime.mu.RLock()
	service := runtime.settings
	privateStore := runtime.private
	attachments := runtime.attachments
	runtime.mu.RUnlock()
	if service == nil || privateStore == nil {
		if err := c.openLocked(ctx); err != nil {
			resumeWhenDone = false
			return newRpaAssistantError("provider_maintenance_reopen_failed", "Provider private storage could not be opened.", true, err)
		}
		runtime.mu.RLock()
		service = runtime.settings
		privateStore = runtime.private
		runtime.mu.RUnlock()
	}

	privateDirectory, err := privateDirectoryForStore(privateStore)
	if err != nil {
		return newRpaAssistantError("provider_maintenance_path_failed", "Provider private storage path is unavailable.", false, err)
	}
	if err := service.PurgeAll(ctx); err != nil {
		return newRpaAssistantError("provider_maintenance_purge_failed", "Provider credential or private metadata could not be purged.", false, err)
	}
	if attachments != nil {
		attachments.ClearMemory()
	}
	if err := privateStore.Close(); err != nil {
		if reopenErr := c.openLocked(ctx); reopenErr != nil {
			resumeWhenDone = false
			runtime.mu.Lock()
			if runtime.private == privateStore {
				runtime.private = nil
				runtime.settings = nil
			}
			runtime.mu.Unlock()
		}
		return newRpaAssistantError("provider_maintenance_close_failed", "Provider private storage could not be closed.", true, err)
	}
	runtime.mu.Lock()
	if runtime.purgeCancel != nil {
		runtime.purgeCancel()
		runtime.purgeCancel = nil
	}
	runtime.private = nil
	runtime.settings = nil
	runtime.repair = nil
	runtime.sessions = nil
	runtime.attachments = nil
	runtime.mu.Unlock()
	if runtime.generation != nil {
		runtime.generation.SetAttachmentService(nil)
	}

	if err := runtime.removeAll(privateDirectory); err != nil {
		reopenErr := c.openLocked(ctx)
		if reopenErr != nil {
			resumeWhenDone = false
			return newRpaAssistantError("provider_maintenance_remove_failed", "Provider private storage could not be removed or reopened.", true, err)
		}
		return newRpaAssistantError("provider_maintenance_remove_failed", "Provider private storage could not be removed.", true, err)
	}
	if err := c.openLocked(ctx); err != nil {
		resumeWhenDone = false
		return newRpaAssistantError("provider_maintenance_reopen_failed", "Provider private storage could not be reopened.", true, err)
	}
	if c.shutdownRequested.Load() {
		resumeWhenDone = false
		return newRpaAssistantError("provider_settings_unavailable", "Provider settings are unavailable.", true, nil)
	}
	if reset != nil {
		return reset()
	}
	return nil
}

func (c *rpaAssistantMaintenanceCoordinator) Shutdown(ctx context.Context) error {
	if c == nil || c.runtime == nil {
		return nil
	}
	c.shutdownRequested.Store(true)
	_ = c.runtime.operations.shutdownAndWait(ctx)
	if c.runtime.generation != nil {
		c.runtime.generation.Shutdown()
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.shutdown {
		return nil
	}
	c.shutdown = true
	runtime := c.runtime
	runtime.mu.Lock()
	privateStore := runtime.private
	attachments := runtime.attachments
	if runtime.purgeCancel != nil {
		runtime.purgeCancel()
		runtime.purgeCancel = nil
	}
	runtime.private = nil
	runtime.settings = nil
	runtime.repair = nil
	runtime.sessions = nil
	runtime.attachments = nil
	runtime.mu.Unlock()
	if runtime.generation != nil {
		runtime.generation.SetAttachmentService(nil)
	}
	if attachments != nil {
		attachments.ClearMemory()
	}
	var closeErr error
	if privateStore != nil {
		closeErr = privateStore.Close()
	}
	if runtime.memoryOnly != nil {
		runtime.memoryOnly.Shutdown()
	}
	if runtime.persistent != nil {
		runtime.persistent.Shutdown()
	}
	if runtime.grounding != nil {
		runtime.grounding.Shutdown()
	}
	if runtime.repairScopes != nil {
		runtime.repairScopes.Shutdown()
	}
	if runtime.checkpoints != nil {
		runtime.checkpoints.Shutdown()
	}
	return closeErr
}

func (c *rpaAssistantMaintenanceCoordinator) openLocked(ctx context.Context) error {
	privateStore, service, err := c.openStore(ctx)
	if err != nil {
		return err
	}
	if c.shutdownRequested.Load() || c.shutdown {
		_ = privateStore.Close()
		return newRpaAssistantError("provider_settings_unavailable", "Provider settings are unavailable.", true, nil)
	}
	if err := c.runtime.activatePrivateStore(privateStore); err != nil {
		_ = privateStore.Close()
		return err
	}
	c.runtime.mu.Lock()
	c.runtime.private = privateStore
	c.runtime.settings = service
	c.runtime.mu.Unlock()
	return nil
}

func (c *rpaAssistantMaintenanceCoordinator) openStore(ctx context.Context) (rpaAssistantPrivateStore, rpaAssistantSettingsService, error) {
	if c.runtime.openStore == nil || c.shutdownRequested.Load() || c.shutdown {
		return nil, nil, newRpaAssistantError("provider_settings_unavailable", "Provider settings are unavailable.", true, nil)
	}
	return c.runtime.openStore(ctx)
}

func (r *rpaAssistantRuntime) hasUsableStore() bool {
	if r == nil {
		return false
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.private != nil && r.settings != nil
}

func sanitizeRpaAssistantOpenError(err error) *rpaAssistantError {
	sanitized := sanitizeRpaAssistantError(err)
	if sanitized.code == "provider_settings_failed" {
		return newRpaAssistantError("provider_settings_unavailable", "Provider settings are unavailable.", true, err)
	}
	return sanitized
}

func (a *App) initializeRpaAssistantSystem(ctx context.Context, reset func() error) error {
	if a == nil || a.rpaAssistant == nil || a.rpaAssistant.maintenance == nil {
		if reset != nil {
			return reset()
		}
		return nil
	}
	return a.rpaAssistant.maintenance.InitializeSystem(ctx, reset)
}
