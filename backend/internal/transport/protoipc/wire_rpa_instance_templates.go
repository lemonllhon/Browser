package protoipc

import "google.golang.org/protobuf/encoding/protowire"

const (
	MethodRpaInstanceTemplateList          = "trace.rpa.InstanceTemplateList"
	MethodRpaInstanceTemplateGet           = "trace.rpa.InstanceTemplateGet"
	MethodRpaInstanceTemplateSave          = "trace.rpa.InstanceTemplateSave"
	MethodRpaInstanceTemplateDelete        = "trace.rpa.InstanceTemplateDelete"
	MethodRpaInstanceTemplateCreateProfile = "trace.rpa.InstanceTemplateCreateProfile"
)

type RpaInstanceTemplateRequest struct{ JSON string }

func EncodeRpaInstanceTemplateRequest(message RpaInstanceTemplateRequest) []byte {
	return appendStringField(nil, 1, message.JSON)
}

func DecodeRpaInstanceTemplateRequest(payload []byte) (RpaInstanceTemplateRequest, error) {
	var result RpaInstanceTemplateRequest
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		if field != 1 {
			return nil
		}
		text, err := consumeStringValue(wireType, value)
		result.JSON = text
		return err
	})
	return result, err
}
