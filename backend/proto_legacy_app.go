package backend

import (
	"context"

	"trace-browser/backend/internal/transport/protoipc"
)

func registerProtoLegacyAppHandlers(app *App, dispatcher *protoipc.Dispatcher) {
	if app == nil || dispatcher == nil {
		return
	}
	dispatcher.Register(protoipc.MethodAppLegacyDetect, app.handleProtoLegacyAppDetect)
	dispatcher.Register(protoipc.MethodAppLegacyTrash, app.handleProtoLegacyAppTrash)
}

func (a *App) handleProtoLegacyAppDetect(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	appPath, appFound := DetectLegacyAppBundle()
	metadataPaths := DetectLegacyAppMetadata()
	return protoipc.EncodeLegacyAppDetectResult(protoipc.LegacyAppDetectResult{
		Found:         appFound || len(metadataPaths) > 0,
		AppPath:       appPath,
		MetadataPaths: metadataPaths,
	}), nil
}

func (a *App) handleProtoLegacyAppTrash(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	input, err := protoipc.DecodeLegacyAppTrashRequest(request.Payload)
	if err != nil {
		return nil, &protoipc.RPCError{
			Code:    protoipc.ErrorCodeInvalidPayload,
			Message: "LegacyAppTrashRequest 解码失败",
			Details: err.Error(),
		}
	}
	if err := TrashLegacyAppBundleAndMetadata(input.AppPath, input.MetadataPaths); err != nil {
		return nil, protoBrowserOperationError("移除旧版应用残留失败", err)
	}
	return protoipc.EncodeBrowserActionResponse(protoipc.BrowserActionResponse{OK: true}), nil
}
