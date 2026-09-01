package backend

import (
	"context"
	"fmt"
	"strings"

	"trace-browser/backend/internal/rpaassistant/grounding"
)

func (c *rpaAssistantGroundingCollector) OpenDestination(ctx context.Context, req grounding.DestinationRequest) (grounding.DestinationLease, error) {
	if c == nil || c.app == nil {
		return grounding.DestinationLease{}, fmt.Errorf("grounding collector app is unavailable")
	}
	destinationURL := strings.TrimSpace(req.URL)
	if destinationURL == "" || strings.EqualFold(destinationURL, "about:blank") || !grounding.PageURLGroundable(destinationURL) {
		return grounding.DestinationLease{}, fmt.Errorf("destination URL is not eligible for page grounding")
	}
	if err := ctx.Err(); err != nil {
		return grounding.DestinationLease{}, err
	}
	session, err := c.app.rpaDesignerSessionForProfile(req.ProfileID)
	if err != nil {
		return grounding.DestinationLease{}, err
	}
	previous := session.Target
	if active, activeErr := activeWindowSyncTargetForPort(session.DebugPort); activeErr == nil {
		previous = active
	}
	targets, err := pageWebSocketTargets(session.DebugPort)
	if err != nil {
		return grounding.DestinationLease{}, err
	}
	target := findWindowSyncTargetByURL(targets, destinationURL)
	created := strings.TrimSpace(target.Id) == ""
	if created {
		target, err = createWindowSyncTarget(session.DebugPort, destinationURL)
		if err != nil {
			return grounding.DestinationLease{}, err
		}
	}
	lease := grounding.DestinationLease{
		ProfileID: req.ProfileID, TargetID: target.Id, PreviousTargetID: previous.Id,
		PreviousURL: previous.Url, Created: created,
	}
	if err := activateWindowSyncTarget(session.DebugPort, target); err != nil {
		_ = c.CloseDestination(context.Background(), lease)
		return grounding.DestinationLease{}, err
	}
	session.Target = target
	session.TargetURL = destinationURL
	if !storeRpaDesignerSession(session) {
		_ = c.CloseDestination(context.Background(), lease)
		return grounding.DestinationLease{}, fmt.Errorf("RPA Designer session changed while opening the destination page")
	}
	if err := rpaDesignerWaitForTargetPageInteractive(ctx, session.DebugPort, target, 10000); err != nil {
		_ = c.CloseDestination(context.Background(), lease)
		return grounding.DestinationLease{}, err
	}
	if refreshed, refreshErr := rpaDesignerTargetByID(session.DebugPort, target.Id, destinationURL); refreshErr == nil {
		session.Target = refreshed
		session.TargetURL = refreshed.Url
		storeRpaDesignerSession(session)
	}
	return lease, nil
}

func (c *rpaAssistantGroundingCollector) CloseDestination(_ context.Context, lease grounding.DestinationLease) error {
	if c == nil || c.app == nil || strings.TrimSpace(lease.ProfileID) == "" {
		return nil
	}
	session, err := c.app.rpaDesignerSessionForProfile(lease.ProfileID)
	if err != nil {
		return err
	}
	shouldRestore := session.Target.Id == lease.TargetID
	if active, activeErr := activeWindowSyncTargetForPort(session.DebugPort); activeErr == nil {
		shouldRestore = active.Id == lease.TargetID
	}
	if lease.Created && strings.TrimSpace(lease.TargetID) != "" {
		if err := closeWindowSyncTarget(session.DebugPort, lease.TargetID); err != nil {
			return err
		}
	}
	if !shouldRestore {
		return nil
	}
	targets, err := pageWebSocketTargets(session.DebugPort)
	if err != nil {
		return err
	}
	var restore windowSyncTarget
	for _, target := range targets {
		if target.Id == lease.PreviousTargetID {
			restore = target
			break
		}
	}
	if strings.TrimSpace(restore.Id) == "" && strings.TrimSpace(lease.PreviousURL) != "" {
		restore = findWindowSyncTargetByURL(targets, lease.PreviousURL)
	}
	if strings.TrimSpace(restore.Id) == "" {
		_, restore = activeWindowSyncTarget(targets)
	}
	if strings.TrimSpace(restore.Id) == "" {
		return nil
	}
	if err := activateWindowSyncTarget(session.DebugPort, restore); err != nil {
		return err
	}
	session.Target = restore
	session.TargetURL = restore.Url
	storeRpaDesignerSession(session)
	return nil
}
