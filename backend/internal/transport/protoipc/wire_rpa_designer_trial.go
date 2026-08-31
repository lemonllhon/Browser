package protoipc

import (
	"fmt"

	"google.golang.org/protobuf/encoding/protowire"
)

const (
	MethodRpaDesignerRunPreflight      = "trace.rpa.DesignerRunPreflight"
	MethodRpaDesignerTrialPermitIssue  = "trace.rpa.DesignerTrialPermitIssue"
	MethodRpaDesignerTrialPermitRevoke = "trace.rpa.DesignerTrialPermitRevoke"
)

type RpaDesignerRunPreflightRequest RpaDesignerRunRequest

type RpaDesignerRunPreflightResponse struct {
	ResultJSON string
}

type RpaDesignerTrialPermitIssueRequest struct {
	PreflightID string
}

type RpaDesignerTrialPermitIssueResponse struct {
	ResultJSON string
}

type RpaDesignerTrialPermitRevokeRequest struct {
	PermitID string
}

func EncodeRpaDesignerRunPreflightRequest(message RpaDesignerRunPreflightRequest) []byte {
	return EncodeRpaDesignerRunRequest(RpaDesignerRunRequest(message))
}

func DecodeRpaDesignerRunPreflightRequest(payload []byte) (RpaDesignerRunPreflightRequest, error) {
	message, err := DecodeRpaDesignerRunRequest(payload)
	return RpaDesignerRunPreflightRequest(message), err
}

func EncodeRpaDesignerRunPreflightResponse(message RpaDesignerRunPreflightResponse) []byte {
	return appendStringField(nil, 1, message.ResultJSON)
}

func DecodeRpaDesignerRunPreflightResponse(payload []byte) (RpaDesignerRunPreflightResponse, error) {
	var result RpaDesignerRunPreflightResponse
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		if field != 1 {
			return nil
		}
		text, err := consumeStringValue(wireType, value)
		result.ResultJSON = text
		return err
	})
	if err != nil {
		return RpaDesignerRunPreflightResponse{}, fmt.Errorf("decode Designer preflight response: %w", err)
	}
	return result, nil
}

func EncodeRpaDesignerTrialPermitIssueRequest(message RpaDesignerTrialPermitIssueRequest) []byte {
	return appendStringField(nil, 1, message.PreflightID)
}

func DecodeRpaDesignerTrialPermitIssueRequest(payload []byte) (RpaDesignerTrialPermitIssueRequest, error) {
	var result RpaDesignerTrialPermitIssueRequest
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		if field != 1 {
			return nil
		}
		text, err := consumeStringValue(wireType, value)
		result.PreflightID = text
		return err
	})
	if err != nil {
		return RpaDesignerTrialPermitIssueRequest{}, fmt.Errorf("decode Designer trial permit issue request: %w", err)
	}
	return result, nil
}

func EncodeRpaDesignerTrialPermitIssueResponse(message RpaDesignerTrialPermitIssueResponse) []byte {
	return appendStringField(nil, 1, message.ResultJSON)
}

func DecodeRpaDesignerTrialPermitIssueResponse(payload []byte) (RpaDesignerTrialPermitIssueResponse, error) {
	var result RpaDesignerTrialPermitIssueResponse
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		if field != 1 {
			return nil
		}
		text, err := consumeStringValue(wireType, value)
		result.ResultJSON = text
		return err
	})
	if err != nil {
		return RpaDesignerTrialPermitIssueResponse{}, fmt.Errorf("decode Designer trial permit issue response: %w", err)
	}
	return result, nil
}

func EncodeRpaDesignerTrialPermitRevokeRequest(message RpaDesignerTrialPermitRevokeRequest) []byte {
	return appendStringField(nil, 1, message.PermitID)
}

func DecodeRpaDesignerTrialPermitRevokeRequest(payload []byte) (RpaDesignerTrialPermitRevokeRequest, error) {
	var result RpaDesignerTrialPermitRevokeRequest
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		if field != 1 {
			return nil
		}
		text, err := consumeStringValue(wireType, value)
		result.PermitID = text
		return err
	})
	if err != nil {
		return RpaDesignerTrialPermitRevokeRequest{}, fmt.Errorf("decode Designer trial permit revoke request: %w", err)
	}
	return result, nil
}
