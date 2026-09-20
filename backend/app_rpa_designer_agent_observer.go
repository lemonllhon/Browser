package backend

import (
	"context"
	"fmt"

	"trace-browser/backend/internal/rpaassistant/agent"
	"trace-browser/backend/internal/rpaassistant/grounding"
)

// aiAgentPageObserver 为 Agent Loop 提供当前页面的脱敏摘要。
//
// observation 包含 URL、标题、DOM signature 和有界元素摘要，
// 复用 grounding collector 的脱敏输出，不传 raw HTML/cookie/token。
type aiAgentPageObserver struct {
	app         *App
	session     *rpaDesignerTargetSession
	contextMode string
	grounding   *aiAgentGroundingState
}

func (o *aiAgentPageObserver) Observe(ctx context.Context) (map[string]any, error) {
	if o.app == nil || o.session == nil {
		return nil, context.Canceled
	}
	observation := map[string]any{
		"profileId":   o.session.ProfileID,
		"targetId":    o.session.Target.Id,
		"targetUrl":   o.session.TargetURL,
		"contextMode": o.contextMode,
	}
	service, err := o.app.rpaAssistantGroundingService()
	if err != nil {
		return nil, fmt.Errorf("grounding_unavailable: %w", err)
	}
	if service == nil {
		return nil, fmt.Errorf("grounding_unavailable: grounding service is nil")
	}
	summary, page, err := service.CaptureContext(ctx,
		grounding.CaptureRequest{ProfileID: o.session.ProfileID, TargetID: o.session.Target.Id},
		grounding.ContextRequest{},
	)
	if err != nil {
		return nil, fmt.Errorf("grounding_capture_failed: %w", err)
	}
	if o.grounding == nil {
		return nil, fmt.Errorf("grounding_unavailable: agent grounding state is nil")
	}
	o.grounding.update(summary, page)
	observation["domSignature"] = summary.DOMSignature
	observation["url"] = summary.URL
	observation["title"] = summary.Title
	observation["elementCount"] = summary.ElementCount
	observation["classification"] = summary.Classification
	observation["redactedCount"] = summary.Redaction.RedactedCount
	observation["truncatedCount"] = summary.Redaction.TruncatedCount
	observation["elements"] = o.grounding.safeElements(page)
	return observation, nil
}

var _ agent.Observer = (*aiAgentPageObserver)(nil)
