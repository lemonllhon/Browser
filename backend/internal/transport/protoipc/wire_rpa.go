package protoipc

import (
	"fmt"

	"google.golang.org/protobuf/encoding/protowire"
)

const (
	MethodRpaWorkflowList   = "trace.rpa.WorkflowList"
	MethodRpaWorkflowCreate = "trace.rpa.WorkflowCreate"
	MethodRpaWorkflowUpdate = "trace.rpa.WorkflowUpdate"
	MethodRpaWorkflowDelete = "trace.rpa.WorkflowDelete"
	MethodRpaTaskList       = "trace.rpa.TaskList"
	MethodRpaTaskCreate     = "trace.rpa.TaskCreate"
	MethodRpaTaskUpdate     = "trace.rpa.TaskUpdate"
	MethodRpaTaskDelete     = "trace.rpa.TaskDelete"
	MethodRpaTaskEnabledSet = "trace.rpa.TaskEnabledSet"
	MethodRpaTaskRunNow     = "trace.rpa.TaskRunNow"
	MethodRpaRunList        = "trace.rpa.RunList"
	MethodRpaSchedulerGet   = "trace.rpa.SchedulerGet"
	MethodRpaSchedulerSave  = "trace.rpa.SchedulerSave"
)

type RpaWorkflow struct {
	WorkflowID     string
	Name           string
	Remark         string
	DefinitionJSON string
	CreatedAt      string
	UpdatedAt      string
	Revision       int64
}

type RpaWorkflowInput struct {
	Name           string
	Remark         string
	DefinitionJSON string
}

type RpaWorkflowListResponse struct {
	Workflows []RpaWorkflow
}

type RpaWorkflowCreateRequest struct {
	Workflow RpaWorkflowInput
}

type RpaWorkflowUpdateRequest struct {
	WorkflowID          string
	Workflow            RpaWorkflowInput
	ExpectedRevision    int64
	HasExpectedRevision bool
}

type RpaWorkflowIDRequest struct {
	WorkflowID string
}

type RpaWorkflowResponse struct {
	Workflow RpaWorkflow
}

type RpaTask struct {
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
	IntervalValue   int32
	IntervalUnit    string
	CreatedAt       string
	UpdatedAt       string
	LastRunAt       string
	RunCount        int32
	ConfigJSON      string
}

type RpaTaskInput struct {
	TaskName        string
	WorkflowID      string
	Remark          string
	TaskType        string
	StartTime       string
	ProfileIDs      []string
	InstanceRunMode string
	IntervalValue   int32
	IntervalUnit    string
	ConfigJSON      string
}

type RpaTaskListResponse struct {
	Tasks []RpaTask
}

type RpaTaskCreateRequest struct {
	Task RpaTaskInput
}

type RpaTaskUpdateRequest struct {
	TaskID string
	Task   RpaTaskInput
}

type RpaTaskIDRequest struct {
	TaskID string
}

type RpaTaskEnabledSetRequest struct {
	TaskID  string
	Enabled bool
}

type RpaTaskResponse struct {
	Task RpaTask
}

type RpaRunInstance struct {
	InstanceTemplateID string
	RunInstanceID      string
	RunID              string
	ProfileID          string
	SortOrder          int32
	Status             string
	StartedAt          string
	EndedAt            string
	DurationMs         int64
	Error              string
	CreatedAt          string
	DesignerRunID      string
	DesignerStatus     string
	DesignerStepCount  int32
	RetryCount         int32
}

type RpaRun struct {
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
	Instances       []RpaRunInstance
}

type RpaRunListRequest struct {
	TaskID string
	Limit  int32
}

type RpaRunListResponse struct {
	Runs []RpaRun
}

type RpaTaskRunNowResponse struct {
	Task RpaTask
	Run  RpaRun
}

type RpaSchedulerPolicyRequest struct {
	PolicyJSON string
}

func EncodeRpaWorkflowListResponse(message RpaWorkflowListResponse) []byte {
	var out []byte
	for _, workflow := range message.Workflows {
		out = appendBytesField(out, 1, EncodeRpaWorkflow(workflow))
	}
	return out
}

func DecodeRpaWorkflowListResponse(payload []byte) (RpaWorkflowListResponse, error) {
	var result RpaWorkflowListResponse
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		switch field {
		case 1:
			data, err := consumeBytesValue(wireType, value)
			if err != nil {
				return err
			}
			workflow, err := DecodeRpaWorkflow(data)
			if err != nil {
				return err
			}
			result.Workflows = append(result.Workflows, workflow)
			return nil
		default:
			return nil
		}
	})
	if err != nil {
		return RpaWorkflowListResponse{}, fmt.Errorf("decode rpa workflow list response: %w", err)
	}
	return result, nil
}

func EncodeRpaWorkflowCreateRequest(message RpaWorkflowCreateRequest) []byte {
	var out []byte
	out = appendBytesField(out, 1, EncodeRpaWorkflowInput(message.Workflow))
	return out
}

func DecodeRpaWorkflowCreateRequest(payload []byte) (RpaWorkflowCreateRequest, error) {
	var result RpaWorkflowCreateRequest
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		switch field {
		case 1:
			data, err := consumeBytesValue(wireType, value)
			if err != nil {
				return err
			}
			workflow, err := DecodeRpaWorkflowInput(data)
			result.Workflow = workflow
			return err
		default:
			return nil
		}
	})
	if err != nil {
		return RpaWorkflowCreateRequest{}, fmt.Errorf("decode rpa workflow create request: %w", err)
	}
	return result, nil
}

func EncodeRpaWorkflowUpdateRequest(message RpaWorkflowUpdateRequest) []byte {
	var out []byte
	out = appendStringField(out, 1, message.WorkflowID)
	out = appendBytesField(out, 2, EncodeRpaWorkflowInput(message.Workflow))
	out = appendInt64Field(out, 3, message.ExpectedRevision)
	out = appendBoolField(out, 4, message.HasExpectedRevision)
	return out
}

func DecodeRpaWorkflowUpdateRequest(payload []byte) (RpaWorkflowUpdateRequest, error) {
	var result RpaWorkflowUpdateRequest
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		switch field {
		case 1:
			text, err := consumeStringValue(wireType, value)
			result.WorkflowID = text
			return err
		case 2:
			data, err := consumeBytesValue(wireType, value)
			if err != nil {
				return err
			}
			workflow, err := DecodeRpaWorkflowInput(data)
			result.Workflow = workflow
			return err
		case 3:
			number, err := consumeVarintValue(wireType, value)
			result.ExpectedRevision = int64(number)
			return err
		case 4:
			number, err := consumeVarintValue(wireType, value)
			result.HasExpectedRevision = number != 0
			return err
		default:
			return nil
		}
	})
	if err != nil {
		return RpaWorkflowUpdateRequest{}, fmt.Errorf("decode rpa workflow update request: %w", err)
	}
	return result, nil
}

func EncodeRpaWorkflowIDRequest(message RpaWorkflowIDRequest) []byte {
	var out []byte
	out = appendStringField(out, 1, message.WorkflowID)
	return out
}

func DecodeRpaWorkflowIDRequest(payload []byte) (RpaWorkflowIDRequest, error) {
	var result RpaWorkflowIDRequest
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		switch field {
		case 1:
			text, err := consumeStringValue(wireType, value)
			result.WorkflowID = text
			return err
		default:
			return nil
		}
	})
	if err != nil {
		return RpaWorkflowIDRequest{}, fmt.Errorf("decode rpa workflow id request: %w", err)
	}
	return result, nil
}

func EncodeRpaWorkflowResponse(message RpaWorkflowResponse) []byte {
	var out []byte
	out = appendBytesField(out, 1, EncodeRpaWorkflow(message.Workflow))
	return out
}

func DecodeRpaWorkflowResponse(payload []byte) (RpaWorkflowResponse, error) {
	var result RpaWorkflowResponse
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		switch field {
		case 1:
			data, err := consumeBytesValue(wireType, value)
			if err != nil {
				return err
			}
			workflow, err := DecodeRpaWorkflow(data)
			result.Workflow = workflow
			return err
		default:
			return nil
		}
	})
	if err != nil {
		return RpaWorkflowResponse{}, fmt.Errorf("decode rpa workflow response: %w", err)
	}
	return result, nil
}

func EncodeRpaTaskListResponse(message RpaTaskListResponse) []byte {
	var out []byte
	for _, task := range message.Tasks {
		out = appendBytesField(out, 1, EncodeRpaTask(task))
	}
	return out
}

func DecodeRpaTaskListResponse(payload []byte) (RpaTaskListResponse, error) {
	var result RpaTaskListResponse
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		switch field {
		case 1:
			data, err := consumeBytesValue(wireType, value)
			if err != nil {
				return err
			}
			task, err := DecodeRpaTask(data)
			if err != nil {
				return err
			}
			result.Tasks = append(result.Tasks, task)
			return nil
		default:
			return nil
		}
	})
	if err != nil {
		return RpaTaskListResponse{}, fmt.Errorf("decode rpa task list response: %w", err)
	}
	return result, nil
}

func EncodeRpaTaskCreateRequest(message RpaTaskCreateRequest) []byte {
	var out []byte
	out = appendBytesField(out, 1, EncodeRpaTaskInput(message.Task))
	return out
}

func DecodeRpaTaskCreateRequest(payload []byte) (RpaTaskCreateRequest, error) {
	var result RpaTaskCreateRequest
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		switch field {
		case 1:
			data, err := consumeBytesValue(wireType, value)
			if err != nil {
				return err
			}
			task, err := DecodeRpaTaskInput(data)
			result.Task = task
			return err
		default:
			return nil
		}
	})
	if err != nil {
		return RpaTaskCreateRequest{}, fmt.Errorf("decode rpa task create request: %w", err)
	}
	return result, nil
}

func EncodeRpaTaskUpdateRequest(message RpaTaskUpdateRequest) []byte {
	var out []byte
	out = appendStringField(out, 1, message.TaskID)
	out = appendBytesField(out, 2, EncodeRpaTaskInput(message.Task))
	return out
}

func DecodeRpaTaskUpdateRequest(payload []byte) (RpaTaskUpdateRequest, error) {
	var result RpaTaskUpdateRequest
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		switch field {
		case 1:
			text, err := consumeStringValue(wireType, value)
			result.TaskID = text
			return err
		case 2:
			data, err := consumeBytesValue(wireType, value)
			if err != nil {
				return err
			}
			task, err := DecodeRpaTaskInput(data)
			result.Task = task
			return err
		default:
			return nil
		}
	})
	if err != nil {
		return RpaTaskUpdateRequest{}, fmt.Errorf("decode rpa task update request: %w", err)
	}
	return result, nil
}

func EncodeRpaTaskIDRequest(message RpaTaskIDRequest) []byte {
	var out []byte
	out = appendStringField(out, 1, message.TaskID)
	return out
}

func DecodeRpaTaskIDRequest(payload []byte) (RpaTaskIDRequest, error) {
	var result RpaTaskIDRequest
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		switch field {
		case 1:
			text, err := consumeStringValue(wireType, value)
			result.TaskID = text
			return err
		default:
			return nil
		}
	})
	if err != nil {
		return RpaTaskIDRequest{}, fmt.Errorf("decode rpa task id request: %w", err)
	}
	return result, nil
}

func EncodeRpaTaskEnabledSetRequest(message RpaTaskEnabledSetRequest) []byte {
	var out []byte
	out = appendStringField(out, 1, message.TaskID)
	out = appendBoolField(out, 2, message.Enabled)
	return out
}

func DecodeRpaTaskEnabledSetRequest(payload []byte) (RpaTaskEnabledSetRequest, error) {
	var result RpaTaskEnabledSetRequest
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		switch field {
		case 1:
			text, err := consumeStringValue(wireType, value)
			result.TaskID = text
			return err
		case 2:
			value, err := consumeBoolValue(wireType, value)
			result.Enabled = value
			return err
		default:
			return nil
		}
	})
	if err != nil {
		return RpaTaskEnabledSetRequest{}, fmt.Errorf("decode rpa task enabled set request: %w", err)
	}
	return result, nil
}

func EncodeRpaTaskResponse(message RpaTaskResponse) []byte {
	var out []byte
	out = appendBytesField(out, 1, EncodeRpaTask(message.Task))
	return out
}

func DecodeRpaTaskResponse(payload []byte) (RpaTaskResponse, error) {
	var result RpaTaskResponse
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		switch field {
		case 1:
			data, err := consumeBytesValue(wireType, value)
			if err != nil {
				return err
			}
			task, err := DecodeRpaTask(data)
			result.Task = task
			return err
		default:
			return nil
		}
	})
	if err != nil {
		return RpaTaskResponse{}, fmt.Errorf("decode rpa task response: %w", err)
	}
	return result, nil
}

func EncodeRpaRunListRequest(message RpaRunListRequest) []byte {
	var out []byte
	out = appendStringField(out, 1, message.TaskID)
	out = appendInt32Field(out, 2, message.Limit)
	return out
}

func DecodeRpaRunListRequest(payload []byte) (RpaRunListRequest, error) {
	var result RpaRunListRequest
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		switch field {
		case 1:
			text, err := consumeStringValue(wireType, value)
			result.TaskID = text
			return err
		case 2:
			number, err := consumeVarintValue(wireType, value)
			result.Limit = int32(number)
			return err
		default:
			return nil
		}
	})
	if err != nil {
		return RpaRunListRequest{}, fmt.Errorf("decode rpa run list request: %w", err)
	}
	return result, nil
}

func EncodeRpaRunListResponse(message RpaRunListResponse) []byte {
	var out []byte
	for _, run := range message.Runs {
		out = appendBytesField(out, 1, EncodeRpaRun(run))
	}
	return out
}

func DecodeRpaRunListResponse(payload []byte) (RpaRunListResponse, error) {
	var result RpaRunListResponse
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		switch field {
		case 1:
			data, err := consumeBytesValue(wireType, value)
			if err != nil {
				return err
			}
			run, err := DecodeRpaRun(data)
			if err != nil {
				return err
			}
			result.Runs = append(result.Runs, run)
			return nil
		default:
			return nil
		}
	})
	if err != nil {
		return RpaRunListResponse{}, fmt.Errorf("decode rpa run list response: %w", err)
	}
	return result, nil
}

func EncodeRpaTaskRunNowResponse(message RpaTaskRunNowResponse) []byte {
	var out []byte
	out = appendBytesField(out, 1, EncodeRpaTask(message.Task))
	out = appendBytesField(out, 2, EncodeRpaRun(message.Run))
	return out
}

func DecodeRpaTaskRunNowResponse(payload []byte) (RpaTaskRunNowResponse, error) {
	var result RpaTaskRunNowResponse
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		switch field {
		case 1:
			data, err := consumeBytesValue(wireType, value)
			if err != nil {
				return err
			}
			task, err := DecodeRpaTask(data)
			result.Task = task
			return err
		case 2:
			data, err := consumeBytesValue(wireType, value)
			if err != nil {
				return err
			}
			run, err := DecodeRpaRun(data)
			result.Run = run
			return err
		default:
			return nil
		}
	})
	if err != nil {
		return RpaTaskRunNowResponse{}, fmt.Errorf("decode rpa task run now response: %w", err)
	}
	return result, nil
}

func EncodeRpaWorkflowInput(message RpaWorkflowInput) []byte {
	var out []byte
	out = appendStringField(out, 1, message.Name)
	out = appendStringField(out, 2, message.Remark)
	out = appendStringField(out, 3, message.DefinitionJSON)
	return out
}

func DecodeRpaWorkflowInput(payload []byte) (RpaWorkflowInput, error) {
	var result RpaWorkflowInput
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		switch field {
		case 1:
			text, err := consumeStringValue(wireType, value)
			result.Name = text
			return err
		case 2:
			text, err := consumeStringValue(wireType, value)
			result.Remark = text
			return err
		case 3:
			text, err := consumeStringValue(wireType, value)
			result.DefinitionJSON = text
			return err
		default:
			return nil
		}
	})
	if err != nil {
		return RpaWorkflowInput{}, fmt.Errorf("decode rpa workflow input: %w", err)
	}
	return result, nil
}

func EncodeRpaWorkflow(message RpaWorkflow) []byte {
	var out []byte
	out = appendStringField(out, 1, message.WorkflowID)
	out = appendStringField(out, 2, message.Name)
	out = appendStringField(out, 3, message.Remark)
	out = appendStringField(out, 4, message.DefinitionJSON)
	out = appendStringField(out, 5, message.CreatedAt)
	out = appendStringField(out, 6, message.UpdatedAt)
	out = appendInt64Field(out, 7, message.Revision)
	return out
}

func DecodeRpaWorkflow(payload []byte) (RpaWorkflow, error) {
	var result RpaWorkflow
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		switch field {
		case 1:
			text, err := consumeStringValue(wireType, value)
			result.WorkflowID = text
			return err
		case 2:
			text, err := consumeStringValue(wireType, value)
			result.Name = text
			return err
		case 3:
			text, err := consumeStringValue(wireType, value)
			result.Remark = text
			return err
		case 4:
			text, err := consumeStringValue(wireType, value)
			result.DefinitionJSON = text
			return err
		case 5:
			text, err := consumeStringValue(wireType, value)
			result.CreatedAt = text
			return err
		case 6:
			text, err := consumeStringValue(wireType, value)
			result.UpdatedAt = text
			return err
		case 7:
			number, err := consumeVarintValue(wireType, value)
			result.Revision = int64(number)
			return err
		default:
			return nil
		}
	})
	if err != nil {
		return RpaWorkflow{}, fmt.Errorf("decode rpa workflow: %w", err)
	}
	return result, nil
}

func EncodeRpaTaskInput(message RpaTaskInput) []byte {
	var out []byte
	out = appendStringField(out, 1, message.TaskName)
	out = appendStringField(out, 2, message.WorkflowID)
	out = appendStringField(out, 3, message.Remark)
	out = appendStringField(out, 4, message.TaskType)
	out = appendStringField(out, 5, message.StartTime)
	out = appendRepeatedStringField(out, 6, message.ProfileIDs)
	out = appendStringField(out, 7, message.InstanceRunMode)
	out = appendInt32Field(out, 8, message.IntervalValue)
	out = appendStringField(out, 9, message.IntervalUnit)
	out = appendStringField(out, 10, message.ConfigJSON)
	return out
}

func DecodeRpaTaskInput(payload []byte) (RpaTaskInput, error) {
	var result RpaTaskInput
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		switch field {
		case 1:
			text, err := consumeStringValue(wireType, value)
			result.TaskName = text
			return err
		case 2:
			text, err := consumeStringValue(wireType, value)
			result.WorkflowID = text
			return err
		case 3:
			text, err := consumeStringValue(wireType, value)
			result.Remark = text
			return err
		case 4:
			text, err := consumeStringValue(wireType, value)
			result.TaskType = text
			return err
		case 5:
			text, err := consumeStringValue(wireType, value)
			result.StartTime = text
			return err
		case 6:
			text, err := consumeStringValue(wireType, value)
			result.ProfileIDs = append(result.ProfileIDs, text)
			return err
		case 7:
			text, err := consumeStringValue(wireType, value)
			result.InstanceRunMode = text
			return err
		case 8:
			number, err := consumeVarintValue(wireType, value)
			result.IntervalValue = int32(number)
			return err
		case 9:
			text, err := consumeStringValue(wireType, value)
			result.IntervalUnit = text
			return err
		case 10:
			text, err := consumeStringValue(wireType, value)
			result.ConfigJSON = text
			return err
		default:
			return nil
		}
	})
	if err != nil {
		return RpaTaskInput{}, fmt.Errorf("decode rpa task input: %w", err)
	}
	return result, nil
}

func EncodeRpaTask(message RpaTask) []byte {
	var out []byte
	out = appendStringField(out, 1, message.TaskID)
	out = appendStringField(out, 2, message.TaskName)
	out = appendStringField(out, 3, message.WorkflowID)
	out = appendStringField(out, 4, message.Remark)
	out = appendStringField(out, 5, message.TaskType)
	out = appendStringField(out, 6, message.StartTime)
	out = appendStringField(out, 7, message.Status)
	out = appendBoolField(out, 8, message.Enabled)
	out = appendRepeatedStringField(out, 9, message.ProfileIDs)
	out = appendStringField(out, 10, message.InstanceRunMode)
	out = appendInt32Field(out, 11, message.IntervalValue)
	out = appendStringField(out, 12, message.IntervalUnit)
	out = appendStringField(out, 13, message.CreatedAt)
	out = appendStringField(out, 14, message.UpdatedAt)
	out = appendStringField(out, 15, message.LastRunAt)
	out = appendInt32Field(out, 16, message.RunCount)
	out = appendStringField(out, 17, message.ConfigJSON)
	return out
}

func DecodeRpaTask(payload []byte) (RpaTask, error) {
	var result RpaTask
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		switch field {
		case 1:
			text, err := consumeStringValue(wireType, value)
			result.TaskID = text
			return err
		case 2:
			text, err := consumeStringValue(wireType, value)
			result.TaskName = text
			return err
		case 3:
			text, err := consumeStringValue(wireType, value)
			result.WorkflowID = text
			return err
		case 4:
			text, err := consumeStringValue(wireType, value)
			result.Remark = text
			return err
		case 5:
			text, err := consumeStringValue(wireType, value)
			result.TaskType = text
			return err
		case 6:
			text, err := consumeStringValue(wireType, value)
			result.StartTime = text
			return err
		case 7:
			text, err := consumeStringValue(wireType, value)
			result.Status = text
			return err
		case 8:
			value, err := consumeBoolValue(wireType, value)
			result.Enabled = value
			return err
		case 9:
			text, err := consumeStringValue(wireType, value)
			result.ProfileIDs = append(result.ProfileIDs, text)
			return err
		case 10:
			text, err := consumeStringValue(wireType, value)
			result.InstanceRunMode = text
			return err
		case 11:
			number, err := consumeVarintValue(wireType, value)
			result.IntervalValue = int32(number)
			return err
		case 12:
			text, err := consumeStringValue(wireType, value)
			result.IntervalUnit = text
			return err
		case 13:
			text, err := consumeStringValue(wireType, value)
			result.CreatedAt = text
			return err
		case 14:
			text, err := consumeStringValue(wireType, value)
			result.UpdatedAt = text
			return err
		case 15:
			text, err := consumeStringValue(wireType, value)
			result.LastRunAt = text
			return err
		case 16:
			number, err := consumeVarintValue(wireType, value)
			result.RunCount = int32(number)
			return err
		case 17:
			text, err := consumeStringValue(wireType, value)
			result.ConfigJSON = text
			return err
		default:
			return nil
		}
	})
	if err != nil {
		return RpaTask{}, fmt.Errorf("decode rpa task: %w", err)
	}
	return result, nil
}

func EncodeRpaRun(message RpaRun) []byte {
	var out []byte
	out = appendStringField(out, 1, message.RunID)
	out = appendStringField(out, 2, message.TaskID)
	out = appendStringField(out, 3, message.TaskName)
	out = appendStringField(out, 4, message.WorkflowID)
	out = appendStringField(out, 5, message.TriggerType)
	out = appendStringField(out, 6, message.InstanceRunMode)
	out = appendStringField(out, 7, message.Status)
	out = appendStringField(out, 8, message.StartedAt)
	out = appendStringField(out, 9, message.EndedAt)
	out = appendInt64Field(out, 10, message.DurationMs)
	out = appendStringField(out, 11, message.Error)
	out = appendStringField(out, 12, message.CreatedAt)
	for _, instance := range message.Instances {
		out = appendBytesField(out, 13, EncodeRpaRunInstance(instance))
	}
	return out
}

func DecodeRpaRun(payload []byte) (RpaRun, error) {
	var result RpaRun
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		switch field {
		case 1:
			text, err := consumeStringValue(wireType, value)
			result.RunID = text
			return err
		case 2:
			text, err := consumeStringValue(wireType, value)
			result.TaskID = text
			return err
		case 3:
			text, err := consumeStringValue(wireType, value)
			result.TaskName = text
			return err
		case 4:
			text, err := consumeStringValue(wireType, value)
			result.WorkflowID = text
			return err
		case 5:
			text, err := consumeStringValue(wireType, value)
			result.TriggerType = text
			return err
		case 6:
			text, err := consumeStringValue(wireType, value)
			result.InstanceRunMode = text
			return err
		case 7:
			text, err := consumeStringValue(wireType, value)
			result.Status = text
			return err
		case 8:
			text, err := consumeStringValue(wireType, value)
			result.StartedAt = text
			return err
		case 9:
			text, err := consumeStringValue(wireType, value)
			result.EndedAt = text
			return err
		case 10:
			number, err := consumeVarintValue(wireType, value)
			result.DurationMs = int64(number)
			return err
		case 11:
			text, err := consumeStringValue(wireType, value)
			result.Error = text
			return err
		case 12:
			text, err := consumeStringValue(wireType, value)
			result.CreatedAt = text
			return err
		case 13:
			data, err := consumeBytesValue(wireType, value)
			if err != nil {
				return err
			}
			instance, err := DecodeRpaRunInstance(data)
			if err != nil {
				return err
			}
			result.Instances = append(result.Instances, instance)
			return nil
		default:
			return nil
		}
	})
	if err != nil {
		return RpaRun{}, fmt.Errorf("decode rpa run: %w", err)
	}
	return result, nil
}

func EncodeRpaRunInstance(message RpaRunInstance) []byte {
	var out []byte
	out = appendStringField(out, 1, message.RunInstanceID)
	out = appendStringField(out, 2, message.RunID)
	out = appendStringField(out, 3, message.ProfileID)
	out = appendInt32Field(out, 4, message.SortOrder)
	out = appendStringField(out, 5, message.Status)
	out = appendStringField(out, 6, message.StartedAt)
	out = appendStringField(out, 7, message.EndedAt)
	out = appendInt64Field(out, 8, message.DurationMs)
	out = appendStringField(out, 9, message.Error)
	out = appendStringField(out, 10, message.CreatedAt)
	out = appendStringField(out, 11, message.DesignerRunID)
	out = appendStringField(out, 12, message.DesignerStatus)
	out = appendInt32Field(out, 13, message.DesignerStepCount)
	out = appendInt32Field(out, 14, message.RetryCount)
	out = appendStringField(out, 15, message.InstanceTemplateID)
	return out
}

func DecodeRpaRunInstance(payload []byte) (RpaRunInstance, error) {
	var result RpaRunInstance
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		switch field {
		case 1:
			text, err := consumeStringValue(wireType, value)
			result.RunInstanceID = text
			return err
		case 2:
			text, err := consumeStringValue(wireType, value)
			result.RunID = text
			return err
		case 3:
			text, err := consumeStringValue(wireType, value)
			result.ProfileID = text
			return err
		case 4:
			number, err := consumeVarintValue(wireType, value)
			result.SortOrder = int32(number)
			return err
		case 5:
			text, err := consumeStringValue(wireType, value)
			result.Status = text
			return err
		case 6:
			text, err := consumeStringValue(wireType, value)
			result.StartedAt = text
			return err
		case 7:
			text, err := consumeStringValue(wireType, value)
			result.EndedAt = text
			return err
		case 8:
			number, err := consumeVarintValue(wireType, value)
			result.DurationMs = int64(number)
			return err
		case 9:
			text, err := consumeStringValue(wireType, value)
			result.Error = text
			return err
		case 10:
			text, err := consumeStringValue(wireType, value)
			result.CreatedAt = text
			return err
		case 11:
			text, err := consumeStringValue(wireType, value)
			result.DesignerRunID = text
			return err
		case 12:
			text, err := consumeStringValue(wireType, value)
			result.DesignerStatus = text
			return err
		case 13:
			number, err := consumeVarintValue(wireType, value)
			result.DesignerStepCount = int32(number)
			return err
		case 14:
			number, err := consumeVarintValue(wireType, value)
			result.RetryCount = int32(number)
			return err
		case 15:
			text, err := consumeStringValue(wireType, value)
			result.InstanceTemplateID = text
			return err
		default:
			return nil
		}
	})
	if err != nil {
		return RpaRunInstance{}, fmt.Errorf("decode rpa run instance: %w", err)
	}
	return result, nil
}

func EncodeRpaSchedulerPolicyRequest(message RpaSchedulerPolicyRequest) []byte {
	var out []byte
	out = appendStringField(out, 1, message.PolicyJSON)
	return out
}

func DecodeRpaSchedulerPolicyRequest(payload []byte) (RpaSchedulerPolicyRequest, error) {
	var result RpaSchedulerPolicyRequest
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		switch field {
		case 1:
			text, err := consumeStringValue(wireType, value)
			result.PolicyJSON = text
			return err
		default:
			return nil
		}
	})
	if err != nil {
		return RpaSchedulerPolicyRequest{}, fmt.Errorf("decode rpa scheduler policy request: %w", err)
	}
	return result, nil
}
