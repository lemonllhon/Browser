package rpa

const (
	TaskTypeImmediate = "immediate"
	TaskTypeScheduled = "scheduled"
	TaskTypeLoop      = "loop"

	TaskStatusPending = "pending"
	TaskStatusSuccess = "success"
	TaskStatusFailed  = "failed"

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
