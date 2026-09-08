package protoipc

import "testing"

func TestRpaDesignerParameterPromptResolveRequestRoundTrip(t *testing.T) {
	original := RpaDesignerParameterPromptResolveRequest{
		RunID:      "run-1",
		PromptID:   "param-prompt-run-1-42",
		ValuesJSON: `{"vcode":"123456"}`,
	}
	decoded, err := DecodeRpaDesignerParameterPromptResolveRequest(EncodeRpaDesignerParameterPromptResolveRequest(original))
	if err != nil {
		t.Fatalf("解码失败: %v", err)
	}
	if decoded != original {
		t.Fatalf("往返不一致: got=%+v want=%+v", decoded, original)
	}
}
