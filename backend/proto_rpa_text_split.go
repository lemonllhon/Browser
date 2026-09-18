package backend

import (
	"context"
	"encoding/json"

	"trace-browser/backend/internal/transport/protoipc"
)

func (a *App) handleProtoRpaDesignerTextSplitPreview(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	input, err := protoipc.DecodeRpaDesignerTextSplitPreviewRequest(request.Payload)
	if err != nil {
		return nil, protoRpaDesignerInvalidPayload("文本拆分预览请求解码失败", err)
	}
	config := map[string]any{}
	if err := json.Unmarshal([]byte(input.ConfigJSON), &config); err != nil {
		return nil, protoRpaDesignerInvalidPayload("文本拆分配置解析失败", err)
	}
	items, err := rpaDesignerSplitText(ctx, config)
	if err != nil {
		return nil, protoRpaDesignerOperationError("文本拆分预览失败", err)
	}
	count := len(items)
	if len(items) > 100 {
		items = items[:100]
	}
	return encodeProtoRpaDesignerJSONResponse(map[string]any{"items": items, "count": count, "truncated": count > len(items)})
}
