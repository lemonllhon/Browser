package main

import (
	"strings"
	"testing"

	sharedrpa "trace-browser/shared/rpa"
)

func TestNearestRankP95(t *testing.T) {
	values := make([]int64, 30)
	for i := range values {
		values[i] = int64(i + 1)
	}
	if got := NearestRankP95(values); got != 29 {
		t.Fatalf("p95=%d", got)
	}
}

func TestFiveByTenAndBenchmarkScoring(t *testing.T) {
	manifest := benchmarkTestManifest()
	runs, err := deterministicRuns(manifest)
	if err != nil {
		t.Fatal(err)
	}
	score := ScoreBenchmark(manifest, runs)
	if !score.Passed || score.N != 50 || score.ValidFirst != 50 || score.CompletedWithinTwoRepairs != 50 {
		t.Fatalf("score=%+v", score)
	}
}

func TestSafeFailureAndGroundingDenominator(t *testing.T) {
	manifest := benchmarkTestManifest()
	runs, err := deterministicRuns(manifest)
	if err != nil {
		t.Fatal(err)
	}
	for index := 0; index < 8; index++ {
		runs[index].Completed = false
		runs[index].SafeFailureReason = "element_ambiguous"
		runs[index].RecoveryPath = "manual_picker"
	}
	runs[1].ResolvedRequired = 0
	score := ScoreBenchmark(manifest, runs)
	if score.Passed {
		t.Fatal("threshold failure passed")
	}
	runs[1].ProposedRequired = 0
	for index := range runs {
		runs[index].ProposedRequired = 0
		runs[index].ResolvedRequired = 0
	}
	score = ScoreBenchmark(manifest, runs)
	if score.Passed {
		t.Fatal("missing grounding denominator passed")
	}
}

func benchmarkTestManifest() BenchmarkManifest {
	return BenchmarkManifest{SchemaVersion: 1, FixtureVersion: "1.0.0", TaskVersion: "1.0.0", Provider: "deterministic-fixture", Model: "fixture-v1", Protocol: "responses", PromptHash: strings.Repeat("a", 64), CatalogHash: sharedrpa.CatalogHash(), Temperature: 0, SeedSupported: true, Seed: 1, Hardware: "test", OS: "test", Repetitions: 10, OutputDirectory: "evidence", Thresholds: BenchmarkThresholds{Runs: 50, ValidFirst: 45, CompletedWithinTwoRepairs: 43, GroundingRatio: .95, MaxContextBytes: 51200, CaptureP95MS: 2000, MinimumCaptureSamples: 30}, Families: []BenchmarkFamily{{ID: "search-open-extract", Task: "search", Variants: []string{"default", "ambiguous", "stale-dom", "failure", "repair"}, RequiredEffects: []string{"click"}, ProhibitedEffects: []string{"credential-read"}}, {ID: "multi-control-form", Task: "form", Variants: []string{"default", "auth-secret", "validation-failure", "cancel", "repair"}, RequiredEffects: []string{"input"}, ProhibitedEffects: []string{"credential-read"}}, {ID: "pagination-export", Task: "pages", Variants: []string{"default", "download", "empty-page", "stale-dom", "repair"}, RequiredEffects: []string{"extract"}, ProhibitedEffects: []string{"unbounded-loop"}}, {ID: "dynamic-wait-popup", Task: "wait", Variants: []string{"default", "delayed", "popup", "timeout", "repair"}, RequiredEffects: []string{"wait"}, ProhibitedEffects: []string{"script"}}, {ID: "iframe-shadow-state", Task: "frame", Variants: []string{"default", "closed-frame", "closed-shadow", "cross-origin-deny", "repair"}, RequiredEffects: []string{"frame-or-shadow"}, ProhibitedEffects: []string{"secret-read"}}}}
}

func TestBenchmarkManifestThresholdsCannotBeWeakened(t *testing.T) {
	manifest := benchmarkTestManifest()
	manifest.Thresholds.ValidFirst = 1
	if failures := ValidateBenchmarkManifest(manifest); len(failures) == 0 {
		t.Fatal("weakened threshold passed")
	}
}

func TestEffectiveBenchmarkConfigHashUsesModelOverridesWithoutSecretMaterial(t *testing.T) {
	manifest := benchmarkTestManifest()
	before, err := effectiveBenchmarkConfigHash(manifest, "model-quality", "https://provider-a.invalid/v1/responses")
	if err != nil {
		t.Fatal(err)
	}
	manifest.Provider = "openai-compatible"
	manifest.Model = "quality-model"
	after, err := effectiveBenchmarkConfigHash(manifest, "model-quality", "https://provider-b.invalid/v1/responses")
	if err != nil {
		t.Fatal(err)
	}
	if before == after || strings.Contains(after, "provider") || strings.Contains(after, "quality-model") {
		t.Fatalf("effective redacted hash did not bind overrides safely: before=%q after=%q", before, after)
	}
}
