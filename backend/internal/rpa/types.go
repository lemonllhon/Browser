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

	InstanceRunModeSequential = "sequential"
	InstanceRunModeParallel   = "parallel"

	IntervalUnitMinute = "minute"
	IntervalUnitHour   = "hour"
	IntervalUnitDay    = "day"
)

type Workflow struct {
	WorkflowID     string
	Name           string
	Remark         string
	DefinitionJSON string
	CreatedAt      string
	UpdatedAt      string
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
}

type Run struct {
	RunID           string
	TaskID          string
	TaskName        string
	WorkflowID      string
	TriggerType     string
	InstanceRunMode string
	Status          string
	StartedAt       string
	EndedAt         string
	DurationMs      int64
	Error           string
	CreatedAt       string
	Instances       []RunInstance
}

type RunInstance struct {
	RunInstanceID string
	RunID         string
	ProfileID     string
	SortOrder     int
	Status        string
	StartedAt     string
	EndedAt       string
	DurationMs    int64
	Error         string
	CreatedAt     string
}

type RunTaskResult struct {
	Task Task
	Run  Run
}
