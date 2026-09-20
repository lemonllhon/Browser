package protoipc

import (
	"reflect"
	"testing"
)

func TestRpaDesignerSMSWireContracts(t *testing.T) {
	query := RpaDesignerSMSQueryRequest{WorkflowID: "workflow", NodeConfigJSON: `{"provider":"hero-sms","credentialRef":"main"}`, Action: "get-countries", Refresh: true}
	got, err := DecodeRpaDesignerSMSQueryRequest(EncodeRpaDesignerSMSQueryRequest(query))
	if err != nil || !reflect.DeepEqual(got, query) {
		t.Fatal(got, err)
	}
	credential := RpaDesignerSMSCredentialSaveRequest{WorkflowID: "workflow", Provider: "hero-sms", Ref: "main", Secret: "test-secret"}
	saved, err := DecodeRpaDesignerSMSCredentialSaveRequest(EncodeRpaDesignerSMSCredentialSaveRequest(credential))
	if err != nil || !reflect.DeepEqual(saved, credential) {
		t.Fatal("credential wire mismatch", err)
	}
	if _, err = DecodeRpaDesignerSMSQueryRequest([]byte{0x08, 1}); err == nil {
		t.Fatal("invalid wire type accepted")
	}
}
