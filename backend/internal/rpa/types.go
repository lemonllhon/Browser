package rpa

const (
	TaskTypeImmediate = "immediate"
	TaskTypeScheduled = "scheduled"
	TaskTypeLoop      = "loop"

	TaskStatusPending = "pending"
	TaskStatusSuccess = "success"
	TaskStatusFailed  = "failed"

	RunStatusRunning       = "running"
	RunStatusSuccess       = "success"
	RunStatusFailed        = "failed"
	RunStatusPartialFailed = "partial_failed"
	RunStatusCancelled     = "cancelled"

	RunTriggerManual    = "manual"
	RunTriggerScheduled = "scheduled"
	RunTriggerLoop      = "loop"
	RunTriggerRetry     = "retry"

	InstanceRunModeSequential = "sequential"
	InstanceRunModeParallel   = "parallel"

	IntervalUnitMinute = "minute"
	IntervalUnitHour   = "hour"
	IntervalUnitDay    = "day"

	DesignerWorkflowVersionStatusDraft     = "draft"
	DesignerWorkflowVersionStatusPublished = "published"
	DesignerWorkflowVersionStatusRestored  = "restored"

	SchedulerTargetRpaTask      = "rpa-task"
	SchedulerTargetDesignerPlan = "designer-plan"
)

type Workflow struct {
	WorkflowID     string
	Name           string
	Remark         string
	DefinitionJSON string
	CreatedAt      string
	UpdatedAt      string
	Revision       int64
}

type WorkflowInput struct {
	Name           string
	Remark         string
	DefinitionJSON string
}

type Task struct {
	TaskID          string
	TaskName        string
	WorkflowID      string
	Remark          string
	TaskType        string
	StartTime       string
	Status          string
	Enabled         bool
	ProfileIDs      []string
	InstanceRunMode string
	IntervalValue   int
	IntervalUnit    string
	CreatedAt       string
	UpdatedAt       string
	LastRunAt       string
	RunCount        int
	ConfigJSON      string
}

type TaskInput struct {
	TaskName        string
	WorkflowID      string
	Remark          string
	TaskType        string
	StartTime       string
	ProfileIDs      []string
	InstanceRunMode string
	IntervalValue   int
	IntervalUnit    string
	ConfigJSON      string
}

type Run struct {
	InstanceTemplateID string
	RunID              string
	TaskID             string
	TaskName           string
	WorkflowID         string
	TriggerType        string
	InstanceRunMode    string
	Status             string
	StartedAt          string
	EndedAt            string
	DurationMs         int64
	Error              string
	CreatedAt          string
	Instances          []RunInstance
}

type RunInstance struct {
	InstanceTemplateID string
	RunInstanceID      string
	RunID              string
	ProfileID          string
	SortOrder          int
	Status             string
	StartedAt          string
	EndedAt            string
	DurationMs         int64
	Error              string
	CreatedAt          string
	DesignerRunID      string
	DesignerStatus     string
	DesignerStepCount  int
	RetryCount         int
}

type RunTaskResult struct {
	Task Task
	Run  Run
}

type SchedulerPolicy struct {
	MaxConcurrentTasks       int
	MaxConcurrentPlans       int
	MaxRetryCount            int
	RetryBackoffSeconds      int
	MissedWindowGraceSeconds int
	CompensateMissedWindows  bool
	UpdatedAt                string
}

type SchedulerPolicyInput struct {
	MaxConcurrentTasks       int
	MaxConcurrentPlans       int
	MaxRetryCount            int
	RetryBackoffSeconds      int
	MissedWindowGraceSeconds int
	CompensateMissedWindows  bool
}

type SchedulerState struct {
	TargetType      string
	TargetID        string
	NextRunAt       string
	Running         bool
	LastStartedAt   string
	LastFinishedAt  string
	LastError       string
	LastErrorAt     string
	RetryCount      int
	LastRunID       string
	LastScheduleKey string
	UpdatedAt       string
}

type SchedulerStateInput struct {
	TargetType      string
	TargetID        string
	NextRunAt       string
	Running         bool
	LastStartedAt   string
	LastFinishedAt  string
	LastError       string
	LastErrorAt     string
	RetryCount      int
	LastRunID       string
	LastScheduleKey string
}

type DesignerRunRecord struct {
	RunID       string
	WorkflowID  string
	RunMode     string
	StartNodeID string
	ProfileID   string
	TargetURL   string
	Status      string
	StartedAt   string
	EndedAt     string
	DurationMs  int64
	Error       string
	ResultJSON  string
	StorageJSON string
	CreatedAt   string
}

type DesignerRunInput struct {
	RunID       string
	WorkflowID  string
	RunMode     string
	StartNodeID string
	ProfileID   string
	TargetURL   string
	Status      string
	StartedAt   string
	EndedAt     string
	DurationMs  int64
	Error       string
	ResultJSON  string
	StorageJSON string
}

type DesignerRunListFilter struct {
	WorkflowID string
	Status     string
	Keyword    string
	Before     string
	Limit      int
}

type DesignerRunPruneFilter struct {
	WorkflowID string
	Keep       int
	Status     string
	Before     string
	Keyword    string
}

type DesignerStorageSnapshot struct {
	WorkflowID   string
	StorageJSON  string
	UpdatedRunID string
	UpdatedAt    string
}

type DesignerStorageInput struct {
	WorkflowID   string
	StorageJSON  string
	UpdatedRunID string
	UpdatedAt    string
	Source       string
}

type DesignerStorageVersionPruneFilter struct {
	WorkflowID string
	Keep       int
	Source     string
	Before     string
}

type DesignerStorageVersionRecord struct {
	VersionID   string
	WorkflowID  string
	Source      string
	SourceID    string
	StorageJSON string
	CreatedAt   string
}

type DesignerSettingsRecord struct {
	WorkflowID   string
	SettingsJSON string
	UpdatedAt    string
}

type DesignerSettingsInput struct {
	WorkflowID   string
	SettingsJSON string
	UpdatedAt    string
}

type DesignerPackageRecord struct {
	PackageID      string
	WorkflowID     string
	Name           string
	Description    string
	PackageType    string
	DefinitionJSON string
	CreatedAt      string
	UpdatedAt      string
}

type DesignerPackageInput struct {
	PackageID      string
	WorkflowID     string
	Name           string
	Description    string
	PackageType    string
	DefinitionJSON string
}

type DesignerPlanRecord struct {
	PlanID      string
	WorkflowID  string
	Name        string
	Description string
	PlanStatus  string
	TriggerType string
	TriggerJSON string
	CreatedAt   string
	UpdatedAt   string
}

type DesignerPlanInput struct {
	PlanID      string
	WorkflowID  string
	Name        string
	Description string
	PlanStatus  string
	TriggerType string
	TriggerJSON string
}

type DesignerWorkflowVersionRecord struct {
	VersionID       string
	WorkflowID      string
	VersionNo       int
	Name            string
	Remark          string
	Status          string
	DefinitionJSON  string
	SourceVersionID string
	CreatedAt       string
}

type DesignerWorkflowVersionInput struct {
	WorkflowID      string
	Name            string
	Remark          string
	Status          string
	DefinitionJSON  string
	SourceVersionID string
}
