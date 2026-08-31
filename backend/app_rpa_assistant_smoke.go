package backend

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"trace-browser/backend/internal/apppath"
	"trace-browser/backend/internal/backup"
	"trace-browser/backend/internal/rpa/authorization"
	"trace-browser/backend/internal/rpaassistant/repair"
	"trace-browser/backend/internal/rpaassistant/store"
)

type RpaAssistantSmokeProof struct {
	SchemaVersion        int    `json:"schemaVersion"`
	AppIdentity          string `json:"appIdentity"`
	PrivatePath          string `json:"privatePath"`
	PrivateSchemaVersion int    `json:"privateSchemaVersion"`
	BackupDenied         bool   `json:"backupDenied"`
	MemoryOnlyState      bool   `json:"memoryOnlyState"`
	CredentialAccessed   bool   `json:"credentialAccessed"`
	BrowserStarted       bool   `json:"browserStarted"`
}

func HandleRpaAssistantSmoke(args []string, output io.Writer) (bool, error) {
	enabled, stateRoot, err := parseRpaAssistantSmokeArgs(args)
	if !enabled || err != nil {
		return enabled, err
	}
	if output == nil {
		output = io.Discard
	}
	root, err := validateRpaAssistantSmokeRoot(stateRoot)
	if err != nil {
		return true, err
	}
	if err := os.MkdirAll(root, 0o700); err != nil {
		return true, err
	}
	privateStore, err := store.Open(root)
	if err != nil {
		return true, err
	}
	version, versionErr := privateStore.SchemaVersion(context.Background())
	privatePath := privateStore.Path()
	closeErr := privateStore.Close()
	if versionErr != nil || closeErr != nil {
		return true, errors.Join(versionErr, closeErr)
	}
	manager := repair.NewCheckpointManager(nil, nil)
	checkpoint, checkpointErr := manager.Capture(repair.CheckpointInput{
		RunID: "smoke-run", WorkflowID: "smoke-workflow", ExecutionHash: strings.Repeat("a", 64), RunStartHash: strings.Repeat("b", 64),
		ProfileID: "smoke-profile", TargetID: "smoke-target", NodeID: "smoke-node", NodeHash: strings.Repeat("c", 64),
		DependencyDigest: strings.Repeat("d", 64), Variables: map[string]any{"smoke": true}, LastOutput: map[string]any{},
		PredecessorHashes: map[string]string{}, PageBindingSignature: strings.Repeat("e", 64), RiskLevel: authorization.RiskLow,
		CapturedAt: time.Now().UTC(),
	})
	manager.Shutdown()
	if checkpointErr != nil {
		return true, checkpointErr
	}
	relative, err := filepath.Rel(root, privatePath)
	if err != nil {
		return true, err
	}
	proof := RpaAssistantSmokeProof{
		SchemaVersion: 1, AppIdentity: "trace-browser", PrivatePath: filepath.ToSlash(relative), PrivateSchemaVersion: version,
		BackupDenied: backup.IsAIPrivatePath(filepath.ToSlash(relative)), MemoryOnlyState: checkpoint.CheckpointID != "",
		CredentialAccessed: false, BrowserStarted: false,
	}
	if !proof.BackupDenied || !proof.MemoryOnlyState {
		return true, errors.New("rpa assistant packaged smoke boundary failed")
	}
	return true, json.NewEncoder(output).Encode(proof)
}

func parseRpaAssistantSmokeArgs(args []string) (bool, string, error) {
	enabled := false
	stateRoot := ""
	for index := 1; index < len(args); index++ {
		switch args[index] {
		case "--rpa-assistant-smoke":
			enabled = true
		case "--state-root":
			if index+1 >= len(args) {
				return true, "", errors.New("rpa assistant smoke state root is missing")
			}
			index++
			stateRoot = args[index]
		default:
			if enabled {
				return true, "", fmt.Errorf("unsupported rpa assistant smoke argument %q", args[index])
			}
		}
	}
	if enabled && strings.TrimSpace(stateRoot) == "" {
		return true, "", errors.New("rpa assistant smoke requires --state-root")
	}
	return enabled, stateRoot, nil
}

func validateRpaAssistantSmokeRoot(raw string) (string, error) {
	root, err := filepath.Abs(strings.TrimSpace(raw))
	if err != nil || root == filepath.VolumeName(root)+string(os.PathSeparator) {
		return "", errors.New("rpa assistant smoke state root is unsafe")
	}
	executable, _ := os.Executable()
	defaultRoot := apppath.StateRoot(filepath.Dir(executable))
	if smokePathsOverlap(root, defaultRoot) {
		return "", errors.New("rpa assistant smoke rejects default user state root")
	}
	if info, statErr := os.Lstat(root); statErr == nil {
		if !info.IsDir() {
			return "", errors.New("rpa assistant smoke state root is not a directory")
		}
		entries, readErr := os.ReadDir(root)
		if readErr != nil || len(entries) != 0 {
			return "", errors.New("rpa assistant smoke requires an empty state root")
		}
	} else if !os.IsNotExist(statErr) {
		return "", statErr
	}
	return root, nil
}

func sameSmokePath(left, right string) bool {
	leftAbs, leftErr := filepath.Abs(left)
	rightAbs, rightErr := filepath.Abs(right)
	return leftErr == nil && rightErr == nil && strings.EqualFold(filepath.Clean(leftAbs), filepath.Clean(rightAbs))
}

func smokePathsOverlap(left, right string) bool {
	left = canonicalSmokePath(left)
	right = canonicalSmokePath(right)
	if sameSmokePath(left, right) {
		return true
	}
	leftRelative, leftErr := filepath.Rel(left, right)
	rightRelative, rightErr := filepath.Rel(right, left)
	return leftErr == nil && leftRelative != ".." && !strings.HasPrefix(leftRelative, ".."+string(os.PathSeparator)) ||
		rightErr == nil && rightRelative != ".." && !strings.HasPrefix(rightRelative, ".."+string(os.PathSeparator))
}

func canonicalSmokePath(value string) string {
	value, err := filepath.Abs(value)
	if err != nil {
		return filepath.Clean(value)
	}
	if resolved, err := filepath.EvalSymlinks(value); err == nil {
		return filepath.Clean(resolved)
	}
	parent := filepath.Dir(value)
	if resolved, err := filepath.EvalSymlinks(parent); err == nil {
		return filepath.Join(resolved, filepath.Base(value))
	}
	return filepath.Clean(value)
}
