package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"trace-browser/backend/internal/rpaassistant/store"
)

type smokeProof struct {
	SchemaVersion        int    `json:"schemaVersion"`
	AppIdentity          string `json:"appIdentity"`
	PrivatePath          string `json:"privatePath"`
	PrivateSchemaVersion int    `json:"privateSchemaVersion"`
	BackupDenied         bool   `json:"backupDenied"`
	MemoryOnlyState      bool   `json:"memoryOnlyState"`
	CredentialAccessed   bool   `json:"credentialAccessed"`
	BrowserStarted       bool   `json:"browserStarted"`
}

func main() {
	app := flag.String("app", "", "staged Trace Browser executable")
	stateRoot := flag.String("state-root", "", "empty temporary state root")
	flag.Parse()
	if err := run(*app, *stateRoot); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(appPath, stateRoot string) error {
	appPath, err := filepath.Abs(strings.TrimSpace(appPath))
	if err != nil {
		return err
	}
	if info, err := os.Stat(appPath); err != nil || info.IsDir() {
		return fmt.Errorf("packaged app is unavailable")
	}
	stateRoot, err = filepath.Abs(strings.TrimSpace(stateRoot))
	if err != nil {
		return err
	}
	if entries, readErr := os.ReadDir(stateRoot); readErr == nil && len(entries) != 0 {
		return fmt.Errorf("packaged smoke state root must be empty")
	} else if readErr != nil && !os.IsNotExist(readErr) {
		return readErr
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, appPath, "--rpa-assistant-smoke", "--state-root", stateRoot)
	var stdout, stderr bytes.Buffer
	command.Stdout = &limitedWriter{target: &stdout, remaining: 64 * 1024}
	command.Stderr = &limitedWriter{target: &stderr, remaining: 64 * 1024}
	if err := command.Run(); err != nil {
		return fmt.Errorf("packaged smoke process failed: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	var proof smokeProof
	if err := json.Unmarshal(bytes.TrimSpace(stdout.Bytes()), &proof); err != nil {
		return fmt.Errorf("decode packaged smoke proof: %w", err)
	}
	if proof.SchemaVersion != 1 || proof.AppIdentity != "trace-browser" || proof.PrivatePath != "data/local-private/rpa-assistant.db" || proof.PrivateSchemaVersion != store.CurrentSchemaVersion || !proof.BackupDenied || !proof.MemoryOnlyState || proof.CredentialAccessed || proof.BrowserStarted {
		return fmt.Errorf("packaged smoke proof failed boundary validation")
	}
	encoded := strings.ToLower(stdout.String())
	for _, forbidden := range []string{"api_key", "bearer ", "cookie:", filepath.ToSlash(stateRoot), filepath.ToSlash(appPath)} {
		if forbidden != "" && strings.Contains(encoded, strings.ToLower(forbidden)) {
			return fmt.Errorf("packaged smoke proof contains private data")
		}
	}
	return nil
}

type limitedWriter struct {
	target    *bytes.Buffer
	remaining int
}

func (w *limitedWriter) Write(value []byte) (int, error) {
	original := len(value)
	if original > w.remaining {
		value = value[:w.remaining]
	}
	_, _ = w.target.Write(value)
	w.remaining -= len(value)
	if original > len(value) {
		return original, fmt.Errorf("packaged smoke output exceeded limit")
	}
	return original, nil
}
