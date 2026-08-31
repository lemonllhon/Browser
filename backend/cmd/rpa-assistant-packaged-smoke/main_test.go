package main

import (
	"bytes"
	"testing"
)

func TestPackagedSmokeOutputBound(t *testing.T) {
	var target bytes.Buffer
	writer := &limitedWriter{target: &target, remaining: 4}
	if count, err := writer.Write([]byte("123456")); err == nil || count != 6 {
		t.Fatalf("count=%d err=%v", count, err)
	}
	if target.String() != "1234" {
		t.Fatalf("target=%q", target.String())
	}
}
