package backend

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"trace-browser/backend/internal/apppath"
)

func TestRpaAssistantPackagedSmokeRejectsNonemptyAndEmitsProof(t *testing.T) {
	root := filepath.Join(t.TempDir(), "trace-ai-state")
	var output bytes.Buffer
	handled, err := HandleRpaAssistantSmoke([]string{"trace-browser", "--rpa-assistant-smoke", "--state-root", root}, &output)
	if !handled || err != nil {
		t.Fatalf("handled=%t err=%v", handled, err)
	}
	var proof RpaAssistantSmokeProof
	if err := json.Unmarshal(output.Bytes(), &proof); err != nil {
		t.Fatal(err)
	}
	if !proof.BackupDenied || !proof.MemoryOnlyState || proof.BrowserStarted || proof.CredentialAccessed {
		t.Fatalf("proof=%+v", proof)
	}
	nonempty := filepath.Join(t.TempDir(), "nonempty")
	if err := os.MkdirAll(nonempty, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(nonempty, "canary"), []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := HandleRpaAssistantSmoke([]string{"trace-browser", "--rpa-assistant-smoke", "--state-root", nonempty}, &output); err == nil {
		t.Fatal("nonempty root accepted")
	}
}

func TestRpaAssistantPackagedSmokeRejectsDefaultStateDescendant(t *testing.T) {
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	defaultRoot := apppath.StateRoot(filepath.Dir(executable))
	if _, err := validateRpaAssistantSmokeRoot(filepath.Join(defaultRoot, "package-smoke-child")); err == nil {
		t.Fatal("default state descendant accepted")
	}
}
