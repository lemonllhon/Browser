package protoipc

import "google.golang.org/protobuf/encoding/protowire"

const (
	MethodAppLegacyDetect = "trace.app.LegacyAppDetect"
	MethodAppLegacyTrash  = "trace.app.LegacyAppTrash"
)

type LegacyAppDetectResult struct {
	Found         bool
	AppPath       string
	MetadataPaths []string
}

type LegacyAppTrashRequest struct {
	AppPath       string
	MetadataPaths []string
}

func EncodeLegacyAppDetectResult(message LegacyAppDetectResult) []byte {
	var out []byte
	out = appendBoolField(out, 1, message.Found)
	out = appendStringField(out, 2, message.AppPath)
	for _, path := range message.MetadataPaths {
		out = appendStringField(out, 3, path)
	}
	return out
}

func DecodeLegacyAppDetectResult(payload []byte) (LegacyAppDetectResult, error) {
	var result LegacyAppDetectResult
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		switch field {
		case 1:
			boolValue, err := consumeBoolValue(wireType, value)
			result.Found = boolValue
			return err
		case 2:
			text, err := consumeStringValue(wireType, value)
			result.AppPath = text
			return err
		case 3:
			text, err := consumeStringValue(wireType, value)
			if err == nil {
				result.MetadataPaths = append(result.MetadataPaths, text)
			}
			return err
		default:
			return nil
		}
	})
	if err != nil {
		return LegacyAppDetectResult{}, err
	}
	return result, nil
}

func EncodeLegacyAppTrashRequest(message LegacyAppTrashRequest) []byte {
	var out []byte
	out = appendStringField(out, 1, message.AppPath)
	for _, path := range message.MetadataPaths {
		out = appendStringField(out, 2, path)
	}
	return out
}

func DecodeLegacyAppTrashRequest(payload []byte) (LegacyAppTrashRequest, error) {
	var result LegacyAppTrashRequest
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		switch field {
		case 1:
			text, err := consumeStringValue(wireType, value)
			result.AppPath = text
			return err
		case 2:
			text, err := consumeStringValue(wireType, value)
			if err == nil {
				result.MetadataPaths = append(result.MetadataPaths, text)
			}
			return err
		default:
			return nil
		}
	})
	if err != nil {
		return LegacyAppTrashRequest{}, err
	}
	return result, nil
}
