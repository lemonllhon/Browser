package protoipc

import (
	"testing"

	"google.golang.org/protobuf/encoding/protowire"
)

func TestRpaDesignerTrialCodec(t *testing.T) {
	preflight := RpaDesignerRunPreflightRequest{ProfileID: "profile", WorkflowID: "workflow", RunID: "run", RunMode: "workflow"}
	decoded, err := DecodeRpaDesignerRunPreflightRequest(EncodeRpaDesignerRunPreflightRequest(preflight))
	if err != nil || decoded.ProfileID != preflight.ProfileID || decoded.WorkflowID != preflight.WorkflowID {
		t.Fatalf("preflight round trip = %#v, %v", decoded, err)
	}
	issue, err := DecodeRpaDesignerTrialPermitIssueRequest(EncodeRpaDesignerTrialPermitIssueRequest(RpaDesignerTrialPermitIssueRequest{PreflightID: "preflight"}))
	if err != nil || issue.PreflightID != "preflight" {
		t.Fatalf("issue round trip = %#v, %v", issue, err)
	}
	revoke, err := DecodeRpaDesignerTrialPermitRevokeRequest(EncodeRpaDesignerTrialPermitRevokeRequest(RpaDesignerTrialPermitRevokeRequest{PermitID: "permit"}))
	if err != nil || revoke.PermitID != "permit" {
		t.Fatalf("revoke round trip = %#v, %v", revoke, err)
	}
}

func TestRpaDesignerRunRequestField9(t *testing.T) {
	message := RpaDesignerRunRequest{ProfileID: "profile", RunMode: "workflow", TrialPermitID: "permit", RepairCheckpointID: "checkpoint", RepairCheckpointDigest: "digest", RepairStateDigest: "state"}
	payload := EncodeRpaDesignerRunRequest(message)
	payload = protowire.AppendTag(payload, 99, protowire.BytesType)
	payload = protowire.AppendString(payload, "ignored")
	decoded, err := DecodeRpaDesignerRunRequest(payload)
	if err != nil {
		t.Fatal(err)
	}
	if decoded.TrialPermitID != "permit" || decoded.ProfileID != "profile" {
		t.Fatalf("field 9 compatibility = %#v", decoded)
	}
	oldClient, err := DecodeRpaDesignerRunRequest(EncodeRpaDesignerRunRequest(RpaDesignerRunRequest{ProfileID: "old"}))
	if err != nil || oldClient.TrialPermitID != "" {
		t.Fatalf("old-client field 9 default = %#v, %v", oldClient, err)
	}
}
