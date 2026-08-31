package backend

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"strings"
	"time"

	"trace-browser/backend/internal/rpaassistant"
	"trace-browser/backend/internal/rpaassistant/grounding"
)

func (a *App) captureRpaAssistantScreenshot(ctx context.Context, summary grounding.SnapshotSummary) (rpaassistant.ScreenshotAuthorization, error) {
	if a == nil || a.rpaAssistant == nil || a.rpaAssistant.screenshots == nil {
		return rpaassistant.ScreenshotAuthorization{}, fmt.Errorf("RPA assistant screenshot storage is unavailable")
	}
	if err := ctx.Err(); err != nil {
		return rpaassistant.ScreenshotAuthorization{}, err
	}
	session, err := a.rpaDesignerSessionForProfile(summary.ProfileID)
	if err != nil {
		return rpaassistant.ScreenshotAuthorization{}, err
	}
	targets, err := rpaDesignerDiscoverInjectableTargets(&session, true)
	if err != nil {
		return rpaassistant.ScreenshotAuthorization{}, err
	}
	target, err := groundingRootTarget(session.Target, targets, summary.TargetID)
	if err != nil || target.Id != summary.TargetID || strings.TrimSpace(target.WebSocketURL) == "" {
		return rpaassistant.ScreenshotAuthorization{}, fmt.Errorf("snapshot screenshot target is unavailable")
	}
	result, err := cdpCallWebSocketWithTimeout(target.WebSocketURL, "Page.captureScreenshot", map[string]any{
		"format": "png", "fromSurface": true, "captureBeyondViewport": false,
	}, 5*time.Second)
	if err != nil {
		return rpaassistant.ScreenshotAuthorization{}, err
	}
	encoded := []byte(strings.TrimSpace(stringFromAny(result["data"])))
	delete(result, "data")
	defer zeroRpaAssistantBytes(encoded)
	imageBytes := make([]byte, base64.StdEncoding.DecodedLen(len(encoded)))
	decoded, err := base64.StdEncoding.Decode(imageBytes, encoded)
	if err != nil {
		return rpaassistant.ScreenshotAuthorization{}, fmt.Errorf("decode snapshot screenshot: %w", err)
	}
	imageBytes = imageBytes[:decoded]
	defer zeroRpaAssistantBytes(imageBytes)
	config, format, err := image.DecodeConfig(bytes.NewReader(imageBytes))
	if err != nil {
		return rpaassistant.ScreenshotAuthorization{}, fmt.Errorf("decode snapshot screenshot dimensions: %w", err)
	}
	if format != "png" {
		return rpaassistant.ScreenshotAuthorization{}, fmt.Errorf("snapshot screenshot format is not PNG")
	}
	if err := ctx.Err(); err != nil {
		return rpaassistant.ScreenshotAuthorization{}, err
	}
	if !rpaDesignerSessionIsCurrent(session) {
		return rpaassistant.ScreenshotAuthorization{}, fmt.Errorf("snapshot screenshot session changed during capture")
	}
	digest := sha256.Sum256(imageBytes)
	return a.rpaAssistant.screenshots.RegisterSnapshot(rpaassistant.ScreenshotImage{
		SnapshotID: summary.SnapshotID, ProfileID: summary.ProfileID, TargetID: summary.TargetID,
		ImageSHA256: hex.EncodeToString(digest[:]), MIME: "image/png", Width: config.Width, Height: config.Height,
		ImageBytes: imageBytes,
	})
}

func zeroRpaAssistantBytes(value []byte) {
	for index := range value {
		value[index] = 0
	}
}
