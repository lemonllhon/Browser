package protoipc

import "testing"

func TestRpaRunInstanceTemplateProvenanceRoundTrip(t *testing.T) {
	original := RpaRunInstance{RunInstanceID: "instance", RunID: "run", ProfileID: "profile", InstanceTemplateID: "template", SortOrder: 2, Status: "success", DesignerRunID: "designer", RetryCount: 1}
	decoded, err := DecodeRpaRunInstance(EncodeRpaRunInstance(original))
	if err != nil || decoded != original {
		t.Fatalf("template mapping lost: %+v %v", decoded, err)
	}
	original.InstanceTemplateID = ""
	decoded, err = DecodeRpaRunInstance(EncodeRpaRunInstance(original))
	if err != nil || decoded != original {
		t.Fatalf("legacy instance failed: %+v %v", decoded, err)
	}
}
