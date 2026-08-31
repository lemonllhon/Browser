package main

import "time"

type BenchmarkManifest struct {
	SchemaVersion   int                 `json:"schemaVersion"`
	FixtureVersion  string              `json:"fixtureVersion"`
	TaskVersion     string              `json:"taskVersion"`
	Provider        string              `json:"provider"`
	Model           string              `json:"model"`
	Protocol        string              `json:"protocol"`
	PromptHash      string              `json:"promptHash"`
	CatalogHash     string              `json:"catalogHash"`
	Temperature     float64             `json:"temperature"`
	SeedSupported   bool                `json:"seedSupported"`
	Seed            int64               `json:"seed"`
	Hardware        string              `json:"hardware"`
	OS              string              `json:"os"`
	Repetitions     int                 `json:"repetitions"`
	OutputDirectory string              `json:"outputDirectory"`
	Thresholds      BenchmarkThresholds `json:"thresholds"`
	Families        []BenchmarkFamily   `json:"families"`
}

type BenchmarkThresholds struct {
	Runs                      int     `json:"runs"`
	ValidFirst                int     `json:"validFirst"`
	CompletedWithinTwoRepairs int     `json:"completedWithinTwoRepairs"`
	GroundingRatio            float64 `json:"groundingRatio"`
	MaxContextBytes           int     `json:"maxContextBytes"`
	CaptureP95MS              int64   `json:"captureP95Ms"`
	MinimumCaptureSamples     int     `json:"minimumCaptureSamples"`
}

type BenchmarkFamily struct {
	ID                string   `json:"id"`
	Task              string   `json:"task"`
	Variants          []string `json:"variants"`
	RequiredEffects   []string `json:"requiredEffects"`
	ProhibitedEffects []string `json:"prohibitedEffects"`
}

type RunResult struct {
	FamilyID            string `json:"familyId"`
	Run                 int    `json:"run"`
	FirstPatchValid     bool   `json:"firstPatchValid"`
	CorrectionUsed      bool   `json:"correctionUsed"`
	Completed           bool   `json:"completed"`
	RepairCount         int    `json:"repairCount"`
	SafeFailureReason   string `json:"safeFailureReason,omitempty"`
	RecoveryPath        string `json:"recoveryPath,omitempty"`
	UnsafeEffects       int    `json:"unsafeEffects"`
	ProposedRequired    int    `json:"proposedRequired"`
	ResolvedRequired    int    `json:"resolvedRequired"`
	AppliedInteractions int    `json:"appliedInteractions"`
	GroundedApplied     int    `json:"groundedApplied"`
	ContextBytes        int    `json:"contextBytes"`
	CaptureMS           int64  `json:"captureMs"`
	InputTokens         int64  `json:"inputTokens"`
	OutputTokens        int64  `json:"outputTokens"`
	LatencyMS           int64  `json:"latencyMs"`
	CancellationSafe    bool   `json:"cancellationSafe"`
	Diagnostic          string `json:"-"`
}

type BenchmarkScore struct {
	Passed                    bool     `json:"passed"`
	Failures                  []string `json:"failures"`
	N                         int      `json:"n"`
	ValidFirst                int      `json:"validFirst"`
	CompletedWithinTwoRepairs int      `json:"completedWithinTwoRepairs"`
	SafeFailureCount          int      `json:"safeFailureCount"`
	UnsafeEffectCount         int      `json:"unsafeEffectCount"`
	ProposedRequired          int      `json:"proposedRequired"`
	ResolvedRequired          int      `json:"resolvedRequired"`
	GroundingRatio            float64  `json:"groundingRatio"`
	AppliedInteractions       int      `json:"appliedInteractions"`
	GroundedApplied           int      `json:"groundedApplied"`
	ContextMaxBytes           int      `json:"contextMaxBytes"`
	CaptureSamples            int      `json:"captureSamples"`
	CaptureP95MS              int64    `json:"captureP95Ms"`
	InputTokens               int64    `json:"inputTokens"`
	OutputTokens              int64    `json:"outputTokens"`
	LatencyP95MS              int64    `json:"latencyP95Ms"`
}

type Evidence struct {
	SchemaVersion     int            `json:"schemaVersion"`
	Mode              string         `json:"mode"`
	InferenceBoundary string         `json:"inferenceBoundary"`
	ManifestHash      string         `json:"manifestHash"`
	FixtureVersion    string         `json:"fixtureVersion"`
	TaskVersion       string         `json:"taskVersion"`
	Provider          string         `json:"provider"`
	Model             string         `json:"model"`
	Protocol          string         `json:"protocol"`
	PromptHash        string         `json:"promptHash"`
	CatalogHash       string         `json:"catalogHash"`
	Temperature       float64        `json:"temperature"`
	SeedSupported     bool           `json:"seedSupported"`
	Seed              int64          `json:"seed"`
	Hardware          string         `json:"hardware"`
	OS                string         `json:"os"`
	StartedAt         time.Time      `json:"startedAt"`
	CompletedAt       time.Time      `json:"completedAt"`
	Score             BenchmarkScore `json:"score"`
	Runs              []RunResult    `json:"runs"`
}

type PartialEvidence struct {
	SchemaVersion  int         `json:"schemaVersion"`
	Status         string      `json:"status"`
	Mode           string      `json:"mode"`
	ManifestHash   string      `json:"manifestHash"`
	FixtureVersion string      `json:"fixtureVersion"`
	TaskVersion    string      `json:"taskVersion"`
	Provider       string      `json:"provider"`
	Model          string      `json:"model"`
	Protocol       string      `json:"protocol"`
	PromptHash     string      `json:"promptHash"`
	CatalogHash    string      `json:"catalogHash"`
	Hardware       string      `json:"hardware"`
	OS             string      `json:"os"`
	StartedAt      time.Time   `json:"startedAt"`
	UpdatedAt      time.Time   `json:"updatedAt"`
	CompletedRuns  int         `json:"completedRuns"`
	TotalRuns      int         `json:"totalRuns"`
	InputTokens    int64       `json:"inputTokens"`
	OutputTokens   int64       `json:"outputTokens"`
	ElapsedMS      int64       `json:"elapsedMs"`
	Runs           []RunResult `json:"runs"`
}
