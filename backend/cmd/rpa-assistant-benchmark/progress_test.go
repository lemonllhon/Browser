package main

import (
	"encoding/json"
	"os"
	"testing"
	"time"

	"trace-browser/backend/internal/rpaassistant/provider"
)

func TestPartialEvidencePersistsCompletedRunsAndBillingUsage(t *testing.T) {
	started := time.Date(2026, 8, 31, 0, 0, 0, 0, time.UTC)
	manifest := benchmarkTestManifest()
	runs := []RunResult{
		{FamilyID: manifest.Families[0].ID, Run: 1, InputTokens: 100, OutputTokens: 20},
		{FamilyID: manifest.Families[0].ID, Run: 2, InputTokens: 150, OutputTokens: 30},
	}
	partial := buildPartialEvidence(manifest, "manifest-hash", "hardware", "windows/amd64", started, runs)
	if partial.CompletedRuns != 2 || partial.TotalRuns != 50 || partial.InputTokens != 250 || partial.OutputTokens != 50 {
		t.Fatalf("partial counters = %+v", partial)
	}

	directory := t.TempDir()
	if err := writePartialEvidence(directory, "model-quality", partial); err != nil {
		t.Fatal(err)
	}
	partial.Runs = append(partial.Runs, RunResult{FamilyID: manifest.Families[0].ID, Run: 3, InputTokens: 10, OutputTokens: 5})
	partial.CompletedRuns = 3
	partial.InputTokens += 10
	partial.OutputTokens += 5
	if err := writePartialEvidence(directory, "model-quality", partial); err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(partialEvidencePath(directory, "model-quality", started, 3))
	if err != nil {
		t.Fatal(err)
	}
	var restored PartialEvidence
	if err := json.Unmarshal(data, &restored); err != nil {
		t.Fatal(err)
	}
	if restored.CompletedRuns != 3 || len(restored.Runs) != 3 || restored.InputTokens != 260 || restored.OutputTokens != 55 {
		t.Fatalf("restored partial = %+v", restored)
	}
}

func TestMergeProviderUsageKeepsInitialAndCorrectionBilling(t *testing.T) {
	initialInput, initialOutput, initialTotal := int64(100), int64(20), int64(120)
	correctionInput, correctionOutput, correctionTotal := int64(140), int64(30), int64(170)
	merged := mergeProviderUsage(
		&provider.Usage{InputTokens: &initialInput, OutputTokens: &initialOutput, TotalTokens: &initialTotal},
		&provider.Usage{InputTokens: &correctionInput, OutputTokens: &correctionOutput, TotalTokens: &correctionTotal},
	)
	if pointerValue(merged.InputTokens) != 240 || pointerValue(merged.OutputTokens) != 50 || pointerValue(merged.TotalTokens) != 290 {
		t.Fatalf("merged usage = %+v", merged)
	}
}
