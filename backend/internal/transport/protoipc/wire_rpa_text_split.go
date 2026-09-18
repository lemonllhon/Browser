package protoipc

import "google.golang.org/protobuf/encoding/protowire"

const MethodRpaDesignerTextSplitPreview = "trace.rpa.DesignerTextSplitPreview"

type RpaDesignerTextSplitPreviewRequest struct {
	ConfigJSON string
}

func EncodeRpaDesignerTextSplitPreviewRequest(message RpaDesignerTextSplitPreviewRequest) []byte {
	return appendStringField(nil, 1, message.ConfigJSON)
}

func DecodeRpaDesignerTextSplitPreviewRequest(payload []byte) (RpaDesignerTextSplitPreviewRequest, error) {
	var result RpaDesignerTextSplitPreviewRequest
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		if field == 1 {
			text, err := consumeStringValue(wireType, value)
			result.ConfigJSON = text
			return err
		}
		return nil
	})
	return result, err
}
