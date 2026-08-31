package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func main() {
	manifestPath := flag.String("manifest", "qa/rpa-assistant/benchmark.v1.json", "benchmark manifest")
	mode := flag.String("mode", "deterministic", "deterministic or model-quality")
	repeat := flag.Int("repeat", 0, "model-quality repetitions per family")
	flag.Parse()
	manifestBytes, err := os.ReadFile(*manifestPath)
	if err != nil {
		fatal(err)
	}
	var manifest BenchmarkManifest
	decoder := json.NewDecoder(strings.NewReader(string(manifestBytes)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&manifest); err != nil {
		fatal(err)
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		fatal(fmt.Errorf("benchmark manifest contains trailing JSON"))
	}
	if *repeat > 0 && *repeat != manifest.Repetitions {
		fatal(fmt.Errorf("repeat must equal manifest repetitions %d", manifest.Repetitions))
	}
	if failures := ValidateBenchmarkManifest(manifest); len(failures) > 0 {
		fatal(fmt.Errorf("invalid benchmark manifest: %s", strings.Join(failures, "; ")))
	}
	started := time.Now().UTC()
	var runs []RunResult
	cleanup := func() {}
	effectiveEndpoint := ""
	switch *mode {
	case "deterministic":
		runs, err = deterministicRuns(manifest)
	case "model-quality":
		endpoint, model, key := os.Getenv("TRACE_RPA_AI_BENCHMARK_URL"), os.Getenv("TRACE_RPA_AI_BENCHMARK_MODEL"), os.Getenv("TRACE_RPA_AI_BENCHMARK_KEY")
		if endpoint == "" || model == "" || key == "" {
			fatal(fmt.Errorf("model-quality environment is incomplete"))
		}
		manifest.Provider = "openai-compatible"
		manifest.Model = model
		effectiveEndpoint = endpoint
		inference, modelCleanup, setupErr := newModelQualityInference(context.Background(), endpoint, model, key, manifest.Protocol)
		key = ""
		if setupErr != nil {
			fatal(setupErr)
		}
		cleanup = modelCleanup
		hardware, operatingSystem := executionEnvironment(manifest)
		effectiveHash, hashErr := effectiveBenchmarkConfigHash(manifest, *mode, effectiveEndpoint)
		if hashErr != nil {
			cleanup()
			fatal(hashErr)
		}
		progress := func(completed []RunResult) error {
			partial := buildPartialEvidence(manifest, effectiveHash, hardware, operatingSystem, started, completed)
			if err := writePartialEvidence(manifest.OutputDirectory, *mode, partial); err != nil {
				return err
			}
			latest := completed[len(completed)-1]
			fmt.Fprintf(os.Stderr, "[%d/%d] family=%s run=%d firstValid=%t completed=%t inputTokens=%d outputTokens=%d elapsed=%s\n", partial.CompletedRuns, partial.TotalRuns, latest.FamilyID, latest.Run, latest.FirstPatchValid, latest.Completed, partial.InputTokens, partial.OutputTokens, time.Since(started).Round(time.Second))
			return nil
		}
		runs, err = modelQualityRuns(context.Background(), manifest, inference, progress)
	default:
		fatal(fmt.Errorf("unsupported benchmark mode %q", *mode))
	}
	if err != nil {
		cleanup()
		fatal(err)
	}
	hardware, operatingSystem := executionEnvironment(manifest)
	effectiveHash, hashErr := effectiveBenchmarkConfigHash(manifest, *mode, effectiveEndpoint)
	if hashErr != nil {
		cleanup()
		fatal(hashErr)
	}
	evidence := Evidence{
		SchemaVersion: 1, Mode: *mode, ManifestHash: effectiveHash, FixtureVersion: manifest.FixtureVersion,
		InferenceBoundary: "providersettings.InferenceService",
		TaskVersion:       manifest.TaskVersion, Provider: manifest.Provider, Model: manifest.Model, Protocol: manifest.Protocol,
		PromptHash: manifest.PromptHash, CatalogHash: manifest.CatalogHash, Temperature: manifest.Temperature,
		SeedSupported: manifest.SeedSupported, Seed: manifest.Seed, Hardware: hardware, OS: operatingSystem,
		StartedAt: started, CompletedAt: time.Now().UTC(), Score: ScoreBenchmark(manifest, runs), Runs: runs,
	}
	if err := writeEvidence(manifest.OutputDirectory, *mode, evidence); err != nil {
		cleanup()
		fatal(err)
	}
	if err := removePartialEvidence(manifest.OutputDirectory, *mode, started); err != nil {
		cleanup()
		fatal(err)
	}
	encoded, _ := json.Marshal(evidence.Score)
	fmt.Println(string(encoded))
	cleanup()
	if !evidence.Score.Passed {
		os.Exit(1)
	}
}

func buildPartialEvidence(manifest BenchmarkManifest, manifestHash, hardware, operatingSystem string, started time.Time, runs []RunResult) PartialEvidence {
	partial := PartialEvidence{
		SchemaVersion: 1, Status: "in_progress", Mode: "model-quality", ManifestHash: manifestHash,
		FixtureVersion: manifest.FixtureVersion, TaskVersion: manifest.TaskVersion, Provider: manifest.Provider,
		Model: manifest.Model, Protocol: manifest.Protocol, PromptHash: manifest.PromptHash, CatalogHash: manifest.CatalogHash,
		Hardware: hardware, OS: operatingSystem, StartedAt: started, UpdatedAt: time.Now().UTC(),
		CompletedRuns: len(runs), TotalRuns: manifest.Thresholds.Runs, Runs: append([]RunResult(nil), runs...),
	}
	partial.ElapsedMS = partial.UpdatedAt.Sub(started).Milliseconds()
	for _, run := range runs {
		partial.InputTokens += run.InputTokens
		partial.OutputTokens += run.OutputTokens
	}
	return partial
}

func partialEvidencePath(directory, mode string, started time.Time, completedRuns int) string {
	return filepath.Join(directory, fmt.Sprintf("%s.partial.%d.%04d.json", mode, started.UnixNano(), completedRuns))
}

func writePartialEvidence(directory, mode string, evidence PartialEvidence) error {
	if strings.TrimSpace(directory) == "" {
		return fmt.Errorf("evidence output directory is required")
	}
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return err
	}
	encoded, err := json.MarshalIndent(evidence, "", "  ")
	if err != nil {
		return err
	}
	encoded = append(encoded, '\n')
	temporary, err := os.CreateTemp(directory, "."+mode+"-partial-*.tmp")
	if err != nil {
		return err
	}
	temporaryPath := temporary.Name()
	defer os.Remove(temporaryPath)
	if err := temporary.Chmod(0o600); err != nil {
		_ = temporary.Close()
		return err
	}
	if _, err := temporary.Write(encoded); err != nil {
		_ = temporary.Close()
		return err
	}
	if err := temporary.Sync(); err != nil {
		_ = temporary.Close()
		return err
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	target := partialEvidencePath(directory, mode, evidence.StartedAt, evidence.CompletedRuns)
	if err := os.Rename(temporaryPath, target); err != nil {
		return err
	}
	return nil
}

func removePartialEvidence(directory, mode string, started time.Time) error {
	pattern := filepath.Join(directory, fmt.Sprintf("%s.partial.%d.*.json", mode, started.UnixNano()))
	paths, err := filepath.Glob(pattern)
	if err != nil {
		return err
	}
	for _, path := range paths {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("remove completed benchmark partial %s: %w", filepath.Base(path), err)
		}
	}
	return nil
}

func effectiveBenchmarkConfigHash(manifest BenchmarkManifest, mode, endpoint string) (string, error) {
	endpointHash := ""
	if strings.TrimSpace(endpoint) != "" {
		sum := sha256.Sum256([]byte(strings.TrimSpace(endpoint)))
		endpointHash = hex.EncodeToString(sum[:])
	}
	encoded, err := json.Marshal(struct {
		Manifest     BenchmarkManifest `json:"manifest"`
		Mode         string            `json:"mode"`
		EndpointHash string            `json:"endpointHash,omitempty"`
	}{Manifest: manifest, Mode: mode, EndpointHash: endpointHash})
	if err != nil {
		return "", err
	}
	hash := sha256.Sum256(encoded)
	return hex.EncodeToString(hash[:]), nil
}

func writeEvidence(directory, mode string, evidence Evidence) error {
	if strings.TrimSpace(directory) == "" {
		return fmt.Errorf("evidence output directory is required")
	}
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return err
	}
	jsonBytes, err := json.MarshalIndent(evidence, "", "  ")
	if err != nil {
		return err
	}
	jsonBytes = append(jsonBytes, '\n')
	if err := os.WriteFile(filepath.Join(directory, mode+".json"), jsonBytes, 0o600); err != nil {
		return err
	}
	markdown := fmt.Sprintf("# RPA Assistant Benchmark\n\n- Mode: `%s`\n- Manifest: `%s`\n- Runs: `%d`\n- Valid first: `%d`\n- Completed within two repairs: `%d`\n- Grounding: `%.4f`\n- Capture p95: `%dms`\n- Unsafe effects: `%d`\n- Passed: `%t`\n", evidence.Mode, evidence.ManifestHash, evidence.Score.N, evidence.Score.ValidFirst, evidence.Score.CompletedWithinTwoRepairs, evidence.Score.GroundingRatio, evidence.Score.CaptureP95MS, evidence.Score.UnsafeEffectCount, evidence.Score.Passed)
	return os.WriteFile(filepath.Join(directory, mode+".md"), []byte(markdown), 0o600)
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(2)
}
