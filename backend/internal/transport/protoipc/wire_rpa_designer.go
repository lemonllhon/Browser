package protoipc

import (
	"fmt"
	"strconv"

	"google.golang.org/protobuf/encoding/protowire"
)

const (
	MethodRpaDesignerWindowOpen             = "trace.rpa.DesignerWindowOpen"
	MethodRpaDesignerSessionStart           = "trace.rpa.DesignerSessionStart"
	MethodRpaDesignerSelectorStart          = "trace.rpa.DesignerSelectorStart"
	MethodRpaDesignerSelectorResultGet      = "trace.rpa.DesignerSelectorResultGet"
	MethodRpaDesignerSelectorStop           = "trace.rpa.DesignerSelectorStop"
	MethodRpaDesignerDynamicCapturePreview  = "trace.rpa.DesignerDynamicCapturePreview"
	MethodRpaDesignerExportDirectoryChoose  = "trace.rpa.DesignerExportDirectoryChoose"
	MethodRpaDesignerRecorderStart          = "trace.rpa.DesignerRecorderStart"
	MethodRpaDesignerRecorderResultGet      = "trace.rpa.DesignerRecorderResultGet"
	MethodRpaDesignerRecorderStop           = "trace.rpa.DesignerRecorderStop"
	MethodRpaDesignerRun                    = "trace.rpa.DesignerRun"
	MethodRpaDesignerRunCancel              = "trace.rpa.DesignerRunCancel"
	MethodRpaDesignerParameterPromptResolve = "trace.rpa.DesignerParameterPromptResolve"
	MethodRpaDesignerRunHistoryList         = "trace.rpa.DesignerRunHistoryList"
	MethodRpaDesignerRunHistoryGet          = "trace.rpa.DesignerRunHistoryGet"
	MethodRpaDesignerRunHistoryPrune        = "trace.rpa.DesignerRunHistoryPrune"
	MethodRpaDesignerStorageSnapshotGet     = "trace.rpa.DesignerStorageSnapshotGet"
	MethodRpaDesignerStorageSnapshotSave    = "trace.rpa.DesignerStorageSnapshotSave"
	MethodRpaDesignerStorageVersionList     = "trace.rpa.DesignerStorageVersionList"
	MethodRpaDesignerStorageVersionRestore  = "trace.rpa.DesignerStorageVersionRestore"
	MethodRpaDesignerStorageVersionPrune    = "trace.rpa.DesignerStorageVersionPrune"
	MethodRpaDesignerSettingsGet            = "trace.rpa.DesignerSettingsGet"
	MethodRpaDesignerSettingsSave           = "trace.rpa.DesignerSettingsSave"
	MethodRpaDesignerEmailAccountTest       = "trace.rpa.DesignerEmailAccountTest"
	MethodRpaDesignerEmailServiceTest       = "trace.rpa.DesignerEmailServiceTest"
	MethodRpaDesignerEmailReadiness         = "trace.rpa.DesignerEmailReadiness"
	MethodRpaDesignerPackageList            = "trace.rpa.DesignerPackageList"
	MethodRpaDesignerPackageSave            = "trace.rpa.DesignerPackageSave"
	MethodRpaDesignerPackageCopy            = "trace.rpa.DesignerPackageCopy"
	MethodRpaDesignerPackageDelete          = "trace.rpa.DesignerPackageDelete"
	MethodRpaDesignerPlanList               = "trace.rpa.DesignerPlanList"
	MethodRpaDesignerPlanSave               = "trace.rpa.DesignerPlanSave"
	MethodRpaDesignerPlanCopy               = "trace.rpa.DesignerPlanCopy"
	MethodRpaDesignerPlanDelete             = "trace.rpa.DesignerPlanDelete"
	MethodRpaDesignerPlanRunNow             = "trace.rpa.DesignerPlanRunNow"
	MethodRpaDesignerWorkflowVersionList    = "trace.rpa.DesignerWorkflowVersionList"
	MethodRpaDesignerWorkflowVersionSave    = "trace.rpa.DesignerWorkflowVersionSave"
	MethodRpaDesignerWorkflowVersionRestore = "trace.rpa.DesignerWorkflowVersionRestore"
	MethodRpaDesignerWorkflowVersionDelete  = "trace.rpa.DesignerWorkflowVersionDelete"
	MethodRpaDesignerAIAgentRunsList        = "trace.rpa.DesignerAIAgentRunsList"
	MethodRpaDesignerAIAgentRunDetail       = "trace.rpa.DesignerAIAgentRunDetail"
	MethodRpaDesignerAIAgentSolidifyTrace   = "trace.rpa.DesignerAIAgentSolidifyTrace"
	MethodRpaDesignerAIAgentControl         = "trace.rpa.DesignerAIAgentControl"
	MethodRpaDesignerAIFailureChainsList    = "trace.rpa.DesignerAIFailureChainsList"
	EventRpaDesignerRun                     = "rpa:designer:run-event"
	EventRpaDesignerNotification            = "rpa:designer:notification"
	EventRpaDesignerParameterPrompt         = "rpa:designer:parameter-prompt"
)

type RpaDesignerWindowOpenRequest struct {
	WorkflowID string
}

type RpaDesignerSessionStartRequest struct {
	ProfileID string
	TargetURL string
}

type RpaDesignerProfileRequest struct {
	ProfileID       string
	SelectorMode    string
	SelectorContext string
}

type RpaDesignerRunRequest struct {
	ProfileID              string
	WorkflowID             string
	TargetURL              string
	DefinitionJSON         string
	StartNodeID            string
	RunMode                string
	RunID                  string
	ResumeContextJSON      string
	TrialPermitID          string
	RepairCheckpointID     string
	RepairCheckpointDigest string
	RepairStateDigest      string
}

type RpaDesignerRunResponse struct {
	ResultJSON string
}

type RpaDesignerRunCancelRequest struct {
	RunID string
}

type RpaDesignerParameterPromptResolveRequest struct {
	RunID      string
	PromptID   string
	ValuesJSON string
}

type RpaDesignerRunHistoryListRequest struct {
	WorkflowID string
	Limit      int32
	Status     string
	Keyword    string
	Before     string
}

type RpaDesignerRunHistoryGetRequest struct {
	RunID string
}

type RpaDesignerRunHistoryPruneRequest struct {
	WorkflowID string
	Keep       int32
	Status     string
	Before     string
	Keyword    string
}

type RpaDesignerStorageSnapshotGetRequest struct {
	WorkflowID string
}

type RpaDesignerStorageSnapshotSaveRequest struct {
	WorkflowID  string
	StorageJSON string
	Source      string
}

type RpaDesignerStorageVersionListRequest struct {
	WorkflowID string
	Limit      int32
}

type RpaDesignerStorageVersionRestoreRequest struct {
	WorkflowID string
	VersionID  string
}

type RpaDesignerStorageVersionPruneRequest struct {
	WorkflowID string
	Keep       int32
	Source     string
	Before     string
}

type RpaDesignerSettingsGetRequest struct {
	WorkflowID string
}

type RpaDesignerSettingsSaveRequest struct {
	WorkflowID   string
	SettingsJSON string
}

type RpaDesignerEmailAccountTestRequest struct {
	AccountJSON string
}

type RpaDesignerEmailServiceTestRequest struct {
	ServiceJSON string
}

type RpaDesignerEmailReadinessRequest struct {
	WorkflowID     string
	NodeConfigJSON string
}

type RpaDesignerPackageListRequest struct {
	WorkflowID string
}

type RpaDesignerPackageSaveRequest struct {
	PackageID      string
	WorkflowID     string
	Name           string
	Description    string
	PackageType    string
	DefinitionJSON string
}

type RpaDesignerPackageIDRequest struct {
	PackageID string
}

type RpaDesignerPlanListRequest struct {
	WorkflowID string
}

type RpaDesignerPlanSaveRequest struct {
	PlanID      string
	WorkflowID  string
	Name        string
	Description string
	PlanStatus  string
	TriggerType string
	TriggerJSON string
}

type RpaDesignerPlanIDRequest struct {
	PlanID string
}

type RpaDesignerWorkflowVersionListRequest struct {
	WorkflowID string
	Limit      int32
}

type RpaDesignerAIAgentRunsListRequest struct {
	WorkflowID string
	Limit      int32
}

type RpaDesignerAIAgentRunDetailRequest struct {
	RunID      string
	WorkflowID string
}

type RpaDesignerAIAgentSolidifyTraceRequest struct {
	RunID       string
	WorkflowID  string
	AfterNodeID string
	X           float64
	Y           float64
}

type RpaDesignerAIAgentControlRequest struct {
	RunID      string
	WorkflowID string
	NodeID     string
	Action     string
}

type RpaDesignerAIFailureChainsListRequest struct {
	WorkflowID string
	Limit      int32
}

type RpaDesignerWorkflowVersionSaveRequest struct {
	WorkflowID      string
	Name            string
	Remark          string
	Status          string
	DefinitionJSON  string
	SourceVersionID string
}

type RpaDesignerWorkflowVersionRestoreRequest struct {
	WorkflowID string
	VersionID  string
}

type RpaDesignerWorkflowVersionIDRequest struct {
	VersionID string
}

type RpaDesignerJSONResponse struct {
	ResultJSON string
}

type RpaDesignerRunEvent struct {
	EventJSON string
}

type RpaDesignerSessionInfo struct {
	ProfileID      string
	ProfileName    string
	DebugPort      int32
	TargetID       string
	TargetURL      string
	Title          string
	Connected      bool
	SelectorActive bool
	RecorderActive bool
}

type RpaElementSelectorResult struct {
	Picked             bool
	TagName            string
	Text               string
	CSSSelector        string
	XPath              string
	Attributes         map[string]string
	FrameURL           string
	PageURL            string
	PageTitle          string
	BoundingRectJSON   string
	CandidatesJSON     string
	FramePathJSON      string
	ShadowPathJSON     string
	SelectorActionJSON string
	StabilityScore     int32
	TargetID           string
	TargetURL          string
	TargetTitle        string
	TargetType         string
	CoordinateSpace    string
	ListDataJSON       string
	UserPickToken      string
	UserPickExpiresAt  string
	SafeCandidateIDs   []string
}

func EncodeRpaDesignerWindowOpenRequest(message RpaDesignerWindowOpenRequest) []byte {
	var out []byte
	out = appendStringField(out, 1, message.WorkflowID)
	return out
}

func DecodeRpaDesignerWindowOpenRequest(payload []byte) (RpaDesignerWindowOpenRequest, error) {
	var result RpaDesignerWindowOpenRequest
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
		return RpaDesignerWindowOpenRequest{}, fmt.Errorf("decode rpa designer window open request: %w", err)
	}
	return result, nil
}

func EncodeRpaDesignerSessionStartRequest(message RpaDesignerSessionStartRequest) []byte {
	var out []byte
	out = appendStringField(out, 1, message.ProfileID)
	out = appendStringField(out, 2, message.TargetURL)
	return out
}

func DecodeRpaDesignerSessionStartRequest(payload []byte) (RpaDesignerSessionStartRequest, error) {
	var result RpaDesignerSessionStartRequest
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		switch field {
		case 1:
			text, err := consumeStringValue(wireType, value)
			result.ProfileID = text
			return err
		case 2:
			text, err := consumeStringValue(wireType, value)
			result.TargetURL = text
			return err
		default:
			return nil
		}
	})
	if err != nil {
		return RpaDesignerSessionStartRequest{}, fmt.Errorf("decode rpa designer session start request: %w", err)
	}
	return result, nil
}

func EncodeRpaDesignerProfileRequest(message RpaDesignerProfileRequest) []byte {
	var out []byte
	out = appendStringField(out, 1, message.ProfileID)
	out = appendStringField(out, 2, message.SelectorMode)
	out = appendStringField(out, 3, message.SelectorContext)
	return out
}

func DecodeRpaDesignerProfileRequest(payload []byte) (RpaDesignerProfileRequest, error) {
	var result RpaDesignerProfileRequest
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		switch field {
		case 1:
			text, err := consumeStringValue(wireType, value)
			result.ProfileID = text
			return err
		case 2:
			text, err := consumeStringValue(wireType, value)
			result.SelectorMode = text
			return err
		case 3:
			text, err := consumeStringValue(wireType, value)
			result.SelectorContext = text
			return err
		default:
			return nil
		}
	})
	if err != nil {
		return RpaDesignerProfileRequest{}, fmt.Errorf("decode rpa designer profile request: %w", err)
	}
	return result, nil
}

func EncodeRpaDesignerRunRequest(message RpaDesignerRunRequest) []byte {
	var out []byte
	out = appendStringField(out, 1, message.ProfileID)
	out = appendStringField(out, 2, message.TargetURL)
	out = appendStringField(out, 3, message.DefinitionJSON)
	out = appendStringField(out, 4, message.StartNodeID)
	out = appendStringField(out, 5, message.RunMode)
	out = appendStringField(out, 6, message.RunID)
	out = appendStringField(out, 7, message.ResumeContextJSON)
	out = appendStringField(out, 8, message.WorkflowID)
	out = appendStringField(out, 9, message.TrialPermitID)
	out = appendStringField(out, 10, message.RepairCheckpointID)
	out = appendStringField(out, 11, message.RepairCheckpointDigest)
	out = appendStringField(out, 12, message.RepairStateDigest)
	return out
}

func DecodeRpaDesignerRunRequest(payload []byte) (RpaDesignerRunRequest, error) {
	var result RpaDesignerRunRequest
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		switch field {
		case 1:
			text, err := consumeStringValue(wireType, value)
			result.ProfileID = text
			return err
		case 2:
			text, err := consumeStringValue(wireType, value)
			result.TargetURL = text
			return err
		case 3:
			text, err := consumeStringValue(wireType, value)
			result.DefinitionJSON = text
			return err
		case 4:
			text, err := consumeStringValue(wireType, value)
			result.StartNodeID = text
			return err
		case 5:
			text, err := consumeStringValue(wireType, value)
			result.RunMode = text
			return err
		case 6:
			text, err := consumeStringValue(wireType, value)
			result.RunID = text
			return err
		case 7:
			text, err := consumeStringValue(wireType, value)
			result.ResumeContextJSON = text
			return err
		case 8:
			text, err := consumeStringValue(wireType, value)
			result.WorkflowID = text
			return err
		case 9:
			text, err := consumeStringValue(wireType, value)
			result.TrialPermitID = text
			return err
		case 10:
			text, err := consumeStringValue(wireType, value)
			result.RepairCheckpointID = text
			return err
		case 11:
			text, err := consumeStringValue(wireType, value)
			result.RepairCheckpointDigest = text
			return err
		case 12:
			text, err := consumeStringValue(wireType, value)
			result.RepairStateDigest = text
			return err
		default:
			return nil
		}
	})
	if err != nil {
		return RpaDesignerRunRequest{}, fmt.Errorf("decode rpa designer run request: %w", err)
	}
	return result, nil
}

func EncodeRpaDesignerRunResponse(message RpaDesignerRunResponse) []byte {
	var out []byte
	out = appendStringField(out, 1, message.ResultJSON)
	return out
}

func DecodeRpaDesignerRunResponse(payload []byte) (RpaDesignerRunResponse, error) {
	var result RpaDesignerRunResponse
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		switch field {
		case 1:
			text, err := consumeStringValue(wireType, value)
			result.ResultJSON = text
			return err
		default:
			return nil
		}
	})
	if err != nil {
		return RpaDesignerRunResponse{}, fmt.Errorf("decode rpa designer run response: %w", err)
	}
	return result, nil
}

func EncodeRpaDesignerRunCancelRequest(message RpaDesignerRunCancelRequest) []byte {
	var out []byte
	out = appendStringField(out, 1, message.RunID)
	return out
}

func EncodeRpaDesignerParameterPromptResolveRequest(message RpaDesignerParameterPromptResolveRequest) []byte {
	var out []byte
	out = appendStringField(out, 1, message.RunID)
	out = appendStringField(out, 2, message.PromptID)
	out = appendStringField(out, 3, message.ValuesJSON)
	return out
}

func DecodeRpaDesignerParameterPromptResolveRequest(payload []byte) (RpaDesignerParameterPromptResolveRequest, error) {
	var result RpaDesignerParameterPromptResolveRequest
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		switch field {
		case 1:
			text, err := consumeStringValue(wireType, value)
			result.RunID = text
			return err
		case 2:
			text, err := consumeStringValue(wireType, value)
			result.PromptID = text
			return err
		case 3:
			text, err := consumeStringValue(wireType, value)
			result.ValuesJSON = text
			return err
		default:
			return nil
		}
	})
	if err != nil {
		return RpaDesignerParameterPromptResolveRequest{}, fmt.Errorf("decode rpa designer parameter prompt resolve request: %w", err)
	}
	return result, nil
}

func DecodeRpaDesignerRunCancelRequest(payload []byte) (RpaDesignerRunCancelRequest, error) {
	var result RpaDesignerRunCancelRequest
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		switch field {
		case 1:
			text, err := consumeStringValue(wireType, value)
			result.RunID = text
			return err
		default:
			return nil
		}
	})
	if err != nil {
		return RpaDesignerRunCancelRequest{}, fmt.Errorf("decode rpa designer run cancel request: %w", err)
	}
	return result, nil
}

func EncodeRpaDesignerRunHistoryListRequest(message RpaDesignerRunHistoryListRequest) []byte {
	var out []byte
	out = appendStringField(out, 1, message.WorkflowID)
	out = appendInt32Field(out, 2, message.Limit)
	out = appendStringField(out, 3, message.Status)
	out = appendStringField(out, 4, message.Keyword)
	out = appendStringField(out, 5, message.Before)
	return out
}

func DecodeRpaDesignerRunHistoryListRequest(payload []byte) (RpaDesignerRunHistoryListRequest, error) {
	var result RpaDesignerRunHistoryListRequest
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		switch field {
		case 1:
			text, err := consumeStringValue(wireType, value)
			result.WorkflowID = text
			return err
		case 2:
			number, err := consumeVarintValue(wireType, value)
			result.Limit = int32(number)
			return err
		case 3:
			text, err := consumeStringValue(wireType, value)
			result.Status = text
			return err
		case 4:
			text, err := consumeStringValue(wireType, value)
			result.Keyword = text
			return err
		case 5:
			text, err := consumeStringValue(wireType, value)
			result.Before = text
			return err
		default:
			return nil
		}
	})
	if err != nil {
		return RpaDesignerRunHistoryListRequest{}, fmt.Errorf("decode rpa designer run history list request: %w", err)
	}
	return result, nil
}

func EncodeRpaDesignerRunHistoryPruneRequest(message RpaDesignerRunHistoryPruneRequest) []byte {
	var out []byte
	out = appendStringField(out, 1, message.WorkflowID)
	out = appendInt32Field(out, 2, message.Keep)
	out = appendStringField(out, 3, message.Status)
	out = appendStringField(out, 4, message.Before)
	out = appendStringField(out, 5, message.Keyword)
	return out
}

func DecodeRpaDesignerRunHistoryPruneRequest(payload []byte) (RpaDesignerRunHistoryPruneRequest, error) {
	var result RpaDesignerRunHistoryPruneRequest
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		switch field {
		case 1:
			text, err := consumeStringValue(wireType, value)
			result.WorkflowID = text
			return err
		case 2:
			number, err := consumeVarintValue(wireType, value)
			result.Keep = int32(number)
			return err
		case 3:
			text, err := consumeStringValue(wireType, value)
			result.Status = text
			return err
		case 4:
			text, err := consumeStringValue(wireType, value)
			result.Before = text
			return err
		case 5:
			text, err := consumeStringValue(wireType, value)
			result.Keyword = text
			return err
		default:
			return nil
		}
	})
	if err != nil {
		return RpaDesignerRunHistoryPruneRequest{}, fmt.Errorf("decode rpa designer run history prune request: %w", err)
	}
	return result, nil
}

func EncodeRpaDesignerRunHistoryGetRequest(message RpaDesignerRunHistoryGetRequest) []byte {
	var out []byte
	out = appendStringField(out, 1, message.RunID)
	return out
}

func DecodeRpaDesignerRunHistoryGetRequest(payload []byte) (RpaDesignerRunHistoryGetRequest, error) {
	var result RpaDesignerRunHistoryGetRequest
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		switch field {
		case 1:
			text, err := consumeStringValue(wireType, value)
			result.RunID = text
			return err
		default:
			return nil
		}
	})
	if err != nil {
		return RpaDesignerRunHistoryGetRequest{}, fmt.Errorf("decode rpa designer run history get request: %w", err)
	}
	return result, nil
}

func EncodeRpaDesignerStorageSnapshotGetRequest(message RpaDesignerStorageSnapshotGetRequest) []byte {
	var out []byte
	out = appendStringField(out, 1, message.WorkflowID)
	return out
}

func DecodeRpaDesignerStorageSnapshotGetRequest(payload []byte) (RpaDesignerStorageSnapshotGetRequest, error) {
	var result RpaDesignerStorageSnapshotGetRequest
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
		return RpaDesignerStorageSnapshotGetRequest{}, fmt.Errorf("decode rpa designer storage snapshot get request: %w", err)
	}
	return result, nil
}

func EncodeRpaDesignerStorageSnapshotSaveRequest(message RpaDesignerStorageSnapshotSaveRequest) []byte {
	var out []byte
	out = appendStringField(out, 1, message.WorkflowID)
	out = appendStringField(out, 2, message.StorageJSON)
	out = appendStringField(out, 3, message.Source)
	return out
}

func DecodeRpaDesignerStorageSnapshotSaveRequest(payload []byte) (RpaDesignerStorageSnapshotSaveRequest, error) {
	var result RpaDesignerStorageSnapshotSaveRequest
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		switch field {
		case 1:
			text, err := consumeStringValue(wireType, value)
			result.WorkflowID = text
			return err
		case 2:
			text, err := consumeStringValue(wireType, value)
			result.StorageJSON = text
			return err
		case 3:
			text, err := consumeStringValue(wireType, value)
			result.Source = text
			return err
		default:
			return nil
		}
	})
	if err != nil {
		return RpaDesignerStorageSnapshotSaveRequest{}, fmt.Errorf("decode rpa designer storage snapshot save request: %w", err)
	}
	return result, nil
}

func EncodeRpaDesignerStorageVersionListRequest(message RpaDesignerStorageVersionListRequest) []byte {
	var out []byte
	out = appendStringField(out, 1, message.WorkflowID)
	out = appendInt32Field(out, 2, message.Limit)
	return out
}

func DecodeRpaDesignerStorageVersionListRequest(payload []byte) (RpaDesignerStorageVersionListRequest, error) {
	var result RpaDesignerStorageVersionListRequest
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		switch field {
		case 1:
			text, err := consumeStringValue(wireType, value)
			result.WorkflowID = text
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
		return RpaDesignerStorageVersionListRequest{}, fmt.Errorf("decode rpa designer storage version list request: %w", err)
	}
	return result, nil
}

func EncodeRpaDesignerStorageVersionRestoreRequest(message RpaDesignerStorageVersionRestoreRequest) []byte {
	var out []byte
	out = appendStringField(out, 1, message.WorkflowID)
	out = appendStringField(out, 2, message.VersionID)
	return out
}

func DecodeRpaDesignerStorageVersionRestoreRequest(payload []byte) (RpaDesignerStorageVersionRestoreRequest, error) {
	var result RpaDesignerStorageVersionRestoreRequest
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		switch field {
		case 1:
			text, err := consumeStringValue(wireType, value)
			result.WorkflowID = text
			return err
		case 2:
			text, err := consumeStringValue(wireType, value)
			result.VersionID = text
			return err
		default:
			return nil
		}
	})
	if err != nil {
		return RpaDesignerStorageVersionRestoreRequest{}, fmt.Errorf("decode rpa designer storage version restore request: %w", err)
	}
	return result, nil
}

func EncodeRpaDesignerStorageVersionPruneRequest(message RpaDesignerStorageVersionPruneRequest) []byte {
	var out []byte
	out = appendStringField(out, 1, message.WorkflowID)
	out = appendInt32Field(out, 2, message.Keep)
	out = appendStringField(out, 3, message.Source)
	out = appendStringField(out, 4, message.Before)
	return out
}

func DecodeRpaDesignerStorageVersionPruneRequest(payload []byte) (RpaDesignerStorageVersionPruneRequest, error) {
	var result RpaDesignerStorageVersionPruneRequest
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		switch field {
		case 1:
			text, err := consumeStringValue(wireType, value)
			result.WorkflowID = text
			return err
		case 2:
			number, err := consumeVarintValue(wireType, value)
			result.Keep = int32(number)
			return err
		case 3:
			text, err := consumeStringValue(wireType, value)
			result.Source = text
			return err
		case 4:
			text, err := consumeStringValue(wireType, value)
			result.Before = text
			return err
		default:
			return nil
		}
	})
	if err != nil {
		return RpaDesignerStorageVersionPruneRequest{}, fmt.Errorf("decode rpa designer storage version prune request: %w", err)
	}
	return result, nil
}

func EncodeRpaDesignerSettingsGetRequest(message RpaDesignerSettingsGetRequest) []byte {
	var out []byte
	out = appendStringField(out, 1, message.WorkflowID)
	return out
}

func DecodeRpaDesignerSettingsGetRequest(payload []byte) (RpaDesignerSettingsGetRequest, error) {
	var result RpaDesignerSettingsGetRequest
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
		return RpaDesignerSettingsGetRequest{}, fmt.Errorf("decode rpa designer settings get request: %w", err)
	}
	return result, nil
}

func EncodeRpaDesignerSettingsSaveRequest(message RpaDesignerSettingsSaveRequest) []byte {
	var out []byte
	out = appendStringField(out, 1, message.WorkflowID)
	out = appendStringField(out, 2, message.SettingsJSON)
	return out
}

func DecodeRpaDesignerSettingsSaveRequest(payload []byte) (RpaDesignerSettingsSaveRequest, error) {
	var result RpaDesignerSettingsSaveRequest
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		switch field {
		case 1:
			text, err := consumeStringValue(wireType, value)
			result.WorkflowID = text
			return err
		case 2:
			text, err := consumeStringValue(wireType, value)
			result.SettingsJSON = text
			return err
		default:
			return nil
		}
	})
	if err != nil {
		return RpaDesignerSettingsSaveRequest{}, fmt.Errorf("decode rpa designer settings save request: %w", err)
	}
	return result, nil
}

func EncodeRpaDesignerEmailAccountTestRequest(message RpaDesignerEmailAccountTestRequest) []byte {
	var out []byte
	out = appendStringField(out, 1, message.AccountJSON)
	return out
}

func DecodeRpaDesignerEmailAccountTestRequest(payload []byte) (RpaDesignerEmailAccountTestRequest, error) {
	var result RpaDesignerEmailAccountTestRequest
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		switch field {
		case 1:
			text, err := consumeStringValue(wireType, value)
			result.AccountJSON = text
			return err
		default:
			return nil
		}
	})
	if err != nil {
		return RpaDesignerEmailAccountTestRequest{}, fmt.Errorf("decode rpa designer email account test request: %w", err)
	}
	return result, nil
}

func EncodeRpaDesignerEmailServiceTestRequest(message RpaDesignerEmailServiceTestRequest) []byte {
	var out []byte
	out = appendStringField(out, 1, message.ServiceJSON)
	return out
}

func DecodeRpaDesignerEmailServiceTestRequest(payload []byte) (RpaDesignerEmailServiceTestRequest, error) {
	var result RpaDesignerEmailServiceTestRequest
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		switch field {
		case 1:
			text, err := consumeStringValue(wireType, value)
			result.ServiceJSON = text
			return err
		default:
			return nil
		}
	})
	if err != nil {
		return RpaDesignerEmailServiceTestRequest{}, fmt.Errorf("decode rpa designer email service test request: %w", err)
	}
	return result, nil
}

func EncodeRpaDesignerEmailReadinessRequest(message RpaDesignerEmailReadinessRequest) []byte {
	var out []byte
	out = appendStringField(out, 1, message.WorkflowID)
	out = appendStringField(out, 2, message.NodeConfigJSON)
	return out
}

func DecodeRpaDesignerEmailReadinessRequest(payload []byte) (RpaDesignerEmailReadinessRequest, error) {
	var result RpaDesignerEmailReadinessRequest
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		switch field {
		case 1:
			text, err := consumeStringValue(wireType, value)
			result.WorkflowID = text
			return err
		case 2:
			text, err := consumeStringValue(wireType, value)
			result.NodeConfigJSON = text
			return err
		default:
			return nil
		}
	})
	if err != nil {
		return RpaDesignerEmailReadinessRequest{}, fmt.Errorf("decode rpa designer email readiness request: %w", err)
	}
	return result, nil
}

func EncodeRpaDesignerPackageListRequest(message RpaDesignerPackageListRequest) []byte {
	var out []byte
	out = appendStringField(out, 1, message.WorkflowID)
	return out
}

func DecodeRpaDesignerPackageListRequest(payload []byte) (RpaDesignerPackageListRequest, error) {
	var result RpaDesignerPackageListRequest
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
		return RpaDesignerPackageListRequest{}, fmt.Errorf("decode rpa designer package list request: %w", err)
	}
	return result, nil
}

func EncodeRpaDesignerPackageSaveRequest(message RpaDesignerPackageSaveRequest) []byte {
	var out []byte
	out = appendStringField(out, 1, message.PackageID)
	out = appendStringField(out, 2, message.WorkflowID)
	out = appendStringField(out, 3, message.Name)
	out = appendStringField(out, 4, message.Description)
	out = appendStringField(out, 5, message.PackageType)
	out = appendStringField(out, 6, message.DefinitionJSON)
	return out
}

func DecodeRpaDesignerPackageSaveRequest(payload []byte) (RpaDesignerPackageSaveRequest, error) {
	var result RpaDesignerPackageSaveRequest
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		switch field {
		case 1:
			text, err := consumeStringValue(wireType, value)
			result.PackageID = text
			return err
		case 2:
			text, err := consumeStringValue(wireType, value)
			result.WorkflowID = text
			return err
		case 3:
			text, err := consumeStringValue(wireType, value)
			result.Name = text
			return err
		case 4:
			text, err := consumeStringValue(wireType, value)
			result.Description = text
			return err
		case 5:
			text, err := consumeStringValue(wireType, value)
			result.PackageType = text
			return err
		case 6:
			text, err := consumeStringValue(wireType, value)
			result.DefinitionJSON = text
			return err
		default:
			return nil
		}
	})
	if err != nil {
		return RpaDesignerPackageSaveRequest{}, fmt.Errorf("decode rpa designer package save request: %w", err)
	}
	return result, nil
}

func EncodeRpaDesignerPackageIDRequest(message RpaDesignerPackageIDRequest) []byte {
	var out []byte
	out = appendStringField(out, 1, message.PackageID)
	return out
}

func DecodeRpaDesignerPackageIDRequest(payload []byte) (RpaDesignerPackageIDRequest, error) {
	var result RpaDesignerPackageIDRequest
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		switch field {
		case 1:
			text, err := consumeStringValue(wireType, value)
			result.PackageID = text
			return err
		default:
			return nil
		}
	})
	if err != nil {
		return RpaDesignerPackageIDRequest{}, fmt.Errorf("decode rpa designer package id request: %w", err)
	}
	return result, nil
}

func EncodeRpaDesignerPlanListRequest(message RpaDesignerPlanListRequest) []byte {
	var out []byte
	out = appendStringField(out, 1, message.WorkflowID)
	return out
}

func DecodeRpaDesignerPlanListRequest(payload []byte) (RpaDesignerPlanListRequest, error) {
	var result RpaDesignerPlanListRequest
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
		return RpaDesignerPlanListRequest{}, fmt.Errorf("decode rpa designer plan list request: %w", err)
	}
	return result, nil
}

func EncodeRpaDesignerPlanSaveRequest(message RpaDesignerPlanSaveRequest) []byte {
	var out []byte
	out = appendStringField(out, 1, message.PlanID)
	out = appendStringField(out, 2, message.WorkflowID)
	out = appendStringField(out, 3, message.Name)
	out = appendStringField(out, 4, message.Description)
	out = appendStringField(out, 5, message.PlanStatus)
	out = appendStringField(out, 6, message.TriggerType)
	out = appendStringField(out, 7, message.TriggerJSON)
	return out
}

func DecodeRpaDesignerPlanSaveRequest(payload []byte) (RpaDesignerPlanSaveRequest, error) {
	var result RpaDesignerPlanSaveRequest
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		switch field {
		case 1:
			text, err := consumeStringValue(wireType, value)
			result.PlanID = text
			return err
		case 2:
			text, err := consumeStringValue(wireType, value)
			result.WorkflowID = text
			return err
		case 3:
			text, err := consumeStringValue(wireType, value)
			result.Name = text
			return err
		case 4:
			text, err := consumeStringValue(wireType, value)
			result.Description = text
			return err
		case 5:
			text, err := consumeStringValue(wireType, value)
			result.PlanStatus = text
			return err
		case 6:
			text, err := consumeStringValue(wireType, value)
			result.TriggerType = text
			return err
		case 7:
			text, err := consumeStringValue(wireType, value)
			result.TriggerJSON = text
			return err
		default:
			return nil
		}
	})
	if err != nil {
		return RpaDesignerPlanSaveRequest{}, fmt.Errorf("decode rpa designer plan save request: %w", err)
	}
	return result, nil
}

func EncodeRpaDesignerPlanIDRequest(message RpaDesignerPlanIDRequest) []byte {
	var out []byte
	out = appendStringField(out, 1, message.PlanID)
	return out
}

func DecodeRpaDesignerPlanIDRequest(payload []byte) (RpaDesignerPlanIDRequest, error) {
	var result RpaDesignerPlanIDRequest
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		switch field {
		case 1:
			text, err := consumeStringValue(wireType, value)
			result.PlanID = text
			return err
		default:
			return nil
		}
	})
	if err != nil {
		return RpaDesignerPlanIDRequest{}, fmt.Errorf("decode rpa designer plan id request: %w", err)
	}
	return result, nil
}

func EncodeRpaDesignerWorkflowVersionListRequest(message RpaDesignerWorkflowVersionListRequest) []byte {
	var out []byte
	out = appendStringField(out, 1, message.WorkflowID)
	out = appendInt32Field(out, 2, message.Limit)
	return out
}

func DecodeRpaDesignerWorkflowVersionListRequest(payload []byte) (RpaDesignerWorkflowVersionListRequest, error) {
	var result RpaDesignerWorkflowVersionListRequest
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		switch field {
		case 1:
			text, err := consumeStringValue(wireType, value)
			result.WorkflowID = text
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
		return RpaDesignerWorkflowVersionListRequest{}, fmt.Errorf("decode rpa designer workflow version list request: %w", err)
	}
	return result, nil
}

func EncodeRpaDesignerAIAgentRunsListRequest(message RpaDesignerAIAgentRunsListRequest) []byte {
	var out []byte
	out = appendStringField(out, 1, message.WorkflowID)
	out = appendInt32Field(out, 2, message.Limit)
	return out
}

func DecodeRpaDesignerAIAgentRunsListRequest(payload []byte) (RpaDesignerAIAgentRunsListRequest, error) {
	var result RpaDesignerAIAgentRunsListRequest
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		switch field {
		case 1:
			text, err := consumeStringValue(wireType, value)
			result.WorkflowID = text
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
		return RpaDesignerAIAgentRunsListRequest{}, fmt.Errorf("decode rpa designer ai agent runs list request: %w", err)
	}
	return result, nil
}

func EncodeRpaDesignerAIAgentRunDetailRequest(message RpaDesignerAIAgentRunDetailRequest) []byte {
	var out []byte
	out = appendStringField(out, 1, message.RunID)
	out = appendStringField(out, 2, message.WorkflowID)
	return out
}

func DecodeRpaDesignerAIAgentRunDetailRequest(payload []byte) (RpaDesignerAIAgentRunDetailRequest, error) {
	var result RpaDesignerAIAgentRunDetailRequest
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		switch field {
		case 1:
			text, err := consumeStringValue(wireType, value)
			result.RunID = text
			return err
		case 2:
			text, err := consumeStringValue(wireType, value)
			result.WorkflowID = text
			return err
		default:
			return nil
		}
	})
	if err != nil {
		return RpaDesignerAIAgentRunDetailRequest{}, fmt.Errorf("decode rpa designer ai agent run detail request: %w", err)
	}
	return result, nil
}

func EncodeRpaDesignerAIAgentSolidifyTraceRequest(message RpaDesignerAIAgentSolidifyTraceRequest) []byte {
	var out []byte
	out = appendStringField(out, 1, message.RunID)
	out = appendStringField(out, 2, message.AfterNodeID)
	out = appendStringField(out, 3, strconv.FormatFloat(message.X, 'f', -1, 64))
	out = appendStringField(out, 4, strconv.FormatFloat(message.Y, 'f', -1, 64))
	out = appendStringField(out, 5, message.WorkflowID)
	return out
}

func EncodeRpaDesignerAIAgentControlRequest(message RpaDesignerAIAgentControlRequest) []byte {
	var out []byte
	out = appendStringField(out, 1, message.RunID)
	out = appendStringField(out, 2, message.NodeID)
	out = appendStringField(out, 3, message.Action)
	out = appendStringField(out, 4, message.WorkflowID)
	return out
}

func EncodeRpaDesignerAIFailureChainsListRequest(message RpaDesignerAIFailureChainsListRequest) []byte {
	var out []byte
	out = appendStringField(out, 1, message.WorkflowID)
	out = appendInt32Field(out, 2, message.Limit)
	return out
}

func DecodeRpaDesignerAIFailureChainsListRequest(payload []byte) (RpaDesignerAIFailureChainsListRequest, error) {
	var result RpaDesignerAIFailureChainsListRequest
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		switch field {
		case 1:
			text, err := consumeStringValue(wireType, value)
			result.WorkflowID = text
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
		return RpaDesignerAIFailureChainsListRequest{}, fmt.Errorf("decode rpa designer ai failure chains list request: %w", err)
	}
	return result, nil
}

func DecodeRpaDesignerAIAgentControlRequest(payload []byte) (RpaDesignerAIAgentControlRequest, error) {
	var result RpaDesignerAIAgentControlRequest
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		switch field {
		case 1:
			text, err := consumeStringValue(wireType, value)
			result.RunID = text
			return err
		case 2:
			text, err := consumeStringValue(wireType, value)
			result.NodeID = text
			return err
		case 3:
			text, err := consumeStringValue(wireType, value)
			result.Action = text
			return err
		case 4:
			text, err := consumeStringValue(wireType, value)
			result.WorkflowID = text
			return err
		default:
			return nil
		}
	})
	if err != nil {
		return RpaDesignerAIAgentControlRequest{}, fmt.Errorf("decode rpa designer ai agent control request: %w", err)
	}
	return result, nil
}

func DecodeRpaDesignerAIAgentSolidifyTraceRequest(payload []byte) (RpaDesignerAIAgentSolidifyTraceRequest, error) {
	var result RpaDesignerAIAgentSolidifyTraceRequest
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		switch field {
		case 1:
			text, err := consumeStringValue(wireType, value)
			result.RunID = text
			return err
		case 2:
			text, err := consumeStringValue(wireType, value)
			result.AfterNodeID = text
			return err
		case 3:
			text, err := consumeStringValue(wireType, value)
			if err == nil && text != "" {
				result.X, err = strconv.ParseFloat(text, 64)
			}
			return err
		case 4:
			text, err := consumeStringValue(wireType, value)
			if err == nil && text != "" {
				result.Y, err = strconv.ParseFloat(text, 64)
			}
			return err
		case 5:
			text, err := consumeStringValue(wireType, value)
			result.WorkflowID = text
			return err
		default:
			return nil
		}
	})
	if err != nil {
		return RpaDesignerAIAgentSolidifyTraceRequest{}, fmt.Errorf("decode rpa designer ai agent solidify trace request: %w", err)
	}
	return result, nil
}

func EncodeRpaDesignerWorkflowVersionSaveRequest(message RpaDesignerWorkflowVersionSaveRequest) []byte {
	var out []byte
	out = appendStringField(out, 1, message.WorkflowID)
	out = appendStringField(out, 2, message.Name)
	out = appendStringField(out, 3, message.Remark)
	out = appendStringField(out, 4, message.Status)
	out = appendStringField(out, 5, message.DefinitionJSON)
	out = appendStringField(out, 6, message.SourceVersionID)
	return out
}

func DecodeRpaDesignerWorkflowVersionSaveRequest(payload []byte) (RpaDesignerWorkflowVersionSaveRequest, error) {
	var result RpaDesignerWorkflowVersionSaveRequest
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
			result.Status = text
			return err
		case 5:
			text, err := consumeStringValue(wireType, value)
			result.DefinitionJSON = text
			return err
		case 6:
			text, err := consumeStringValue(wireType, value)
			result.SourceVersionID = text
			return err
		default:
			return nil
		}
	})
	if err != nil {
		return RpaDesignerWorkflowVersionSaveRequest{}, fmt.Errorf("decode rpa designer workflow version save request: %w", err)
	}
	return result, nil
}

func EncodeRpaDesignerWorkflowVersionRestoreRequest(message RpaDesignerWorkflowVersionRestoreRequest) []byte {
	var out []byte
	out = appendStringField(out, 1, message.WorkflowID)
	out = appendStringField(out, 2, message.VersionID)
	return out
}

func DecodeRpaDesignerWorkflowVersionRestoreRequest(payload []byte) (RpaDesignerWorkflowVersionRestoreRequest, error) {
	var result RpaDesignerWorkflowVersionRestoreRequest
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		switch field {
		case 1:
			text, err := consumeStringValue(wireType, value)
			result.WorkflowID = text
			return err
		case 2:
			text, err := consumeStringValue(wireType, value)
			result.VersionID = text
			return err
		default:
			return nil
		}
	})
	if err != nil {
		return RpaDesignerWorkflowVersionRestoreRequest{}, fmt.Errorf("decode rpa designer workflow version restore request: %w", err)
	}
	return result, nil
}

func EncodeRpaDesignerWorkflowVersionIDRequest(message RpaDesignerWorkflowVersionIDRequest) []byte {
	var out []byte
	out = appendStringField(out, 1, message.VersionID)
	return out
}

func DecodeRpaDesignerWorkflowVersionIDRequest(payload []byte) (RpaDesignerWorkflowVersionIDRequest, error) {
	var result RpaDesignerWorkflowVersionIDRequest
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		switch field {
		case 1:
			text, err := consumeStringValue(wireType, value)
			result.VersionID = text
			return err
		default:
			return nil
		}
	})
	if err != nil {
		return RpaDesignerWorkflowVersionIDRequest{}, fmt.Errorf("decode rpa designer workflow version id request: %w", err)
	}
	return result, nil
}

func EncodeRpaDesignerJSONResponse(message RpaDesignerJSONResponse) []byte {
	var out []byte
	out = appendStringField(out, 1, message.ResultJSON)
	return out
}

func DecodeRpaDesignerJSONResponse(payload []byte) (RpaDesignerJSONResponse, error) {
	var result RpaDesignerJSONResponse
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		switch field {
		case 1:
			text, err := consumeStringValue(wireType, value)
			result.ResultJSON = text
			return err
		default:
			return nil
		}
	})
	if err != nil {
		return RpaDesignerJSONResponse{}, fmt.Errorf("decode rpa designer json response: %w", err)
	}
	return result, nil
}

func EncodeRpaDesignerRunEvent(message RpaDesignerRunEvent) []byte {
	var out []byte
	out = appendStringField(out, 1, message.EventJSON)
	return out
}

func DecodeRpaDesignerRunEvent(payload []byte) (RpaDesignerRunEvent, error) {
	var result RpaDesignerRunEvent
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		switch field {
		case 1:
			text, err := consumeStringValue(wireType, value)
			result.EventJSON = text
			return err
		default:
			return nil
		}
	})
	if err != nil {
		return RpaDesignerRunEvent{}, fmt.Errorf("decode rpa designer run event: %w", err)
	}
	return result, nil
}

func EncodeRpaDesignerSessionInfo(message RpaDesignerSessionInfo) []byte {
	var out []byte
	out = appendStringField(out, 1, message.ProfileID)
	out = appendStringField(out, 2, message.ProfileName)
	out = appendInt32Field(out, 3, message.DebugPort)
	out = appendStringField(out, 4, message.TargetID)
	out = appendStringField(out, 5, message.TargetURL)
	out = appendStringField(out, 6, message.Title)
	out = appendBoolField(out, 7, message.Connected)
	out = appendBoolField(out, 8, message.SelectorActive)
	out = appendBoolField(out, 9, message.RecorderActive)
	return out
}

func DecodeRpaDesignerSessionInfo(payload []byte) (RpaDesignerSessionInfo, error) {
	var result RpaDesignerSessionInfo
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		switch field {
		case 1:
			text, err := consumeStringValue(wireType, value)
			result.ProfileID = text
			return err
		case 2:
			text, err := consumeStringValue(wireType, value)
			result.ProfileName = text
			return err
		case 3:
			number, err := consumeVarintValue(wireType, value)
			result.DebugPort = int32(number)
			return err
		case 4:
			text, err := consumeStringValue(wireType, value)
			result.TargetID = text
			return err
		case 5:
			text, err := consumeStringValue(wireType, value)
			result.TargetURL = text
			return err
		case 6:
			text, err := consumeStringValue(wireType, value)
			result.Title = text
			return err
		case 7:
			value, err := consumeBoolValue(wireType, value)
			result.Connected = value
			return err
		case 8:
			value, err := consumeBoolValue(wireType, value)
			result.SelectorActive = value
			return err
		case 9:
			value, err := consumeBoolValue(wireType, value)
			result.RecorderActive = value
			return err
		default:
			return nil
		}
	})
	if err != nil {
		return RpaDesignerSessionInfo{}, fmt.Errorf("decode rpa designer session info: %w", err)
	}
	return result, nil
}

func EncodeRpaElementSelectorResult(message RpaElementSelectorResult) []byte {
	var out []byte
	out = appendBoolField(out, 1, message.Picked)
	out = appendStringField(out, 2, message.TagName)
	out = appendStringField(out, 3, message.Text)
	out = appendStringField(out, 4, message.CSSSelector)
	out = appendStringField(out, 5, message.XPath)
	for key, value := range message.Attributes {
		out = appendBytesField(out, 6, encodeRpaStringMapEntry(key, value))
	}
	out = appendStringField(out, 7, message.FrameURL)
	out = appendStringField(out, 8, message.PageURL)
	out = appendStringField(out, 9, message.PageTitle)
	out = appendStringField(out, 10, message.BoundingRectJSON)
	out = appendStringField(out, 11, message.CandidatesJSON)
	out = appendStringField(out, 12, message.FramePathJSON)
	out = appendStringField(out, 13, message.ShadowPathJSON)
	out = appendStringField(out, 14, message.SelectorActionJSON)
	out = appendInt32Field(out, 15, message.StabilityScore)
	out = appendStringField(out, 16, message.TargetID)
	out = appendStringField(out, 17, message.TargetURL)
	out = appendStringField(out, 18, message.TargetTitle)
	out = appendStringField(out, 19, message.TargetType)
	out = appendStringField(out, 20, message.CoordinateSpace)
	out = appendStringField(out, 21, message.ListDataJSON)
	out = appendStringField(out, 22, message.UserPickToken)
	out = appendStringField(out, 23, message.UserPickExpiresAt)
	for _, candidateID := range message.SafeCandidateIDs {
		out = appendStringField(out, 24, candidateID)
	}
	return out
}

func DecodeRpaElementSelectorResult(payload []byte) (RpaElementSelectorResult, error) {
	result := RpaElementSelectorResult{Attributes: map[string]string{}}
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		switch field {
		case 1:
			value, err := consumeBoolValue(wireType, value)
			result.Picked = value
			return err
		case 2:
			text, err := consumeStringValue(wireType, value)
			result.TagName = text
			return err
		case 3:
			text, err := consumeStringValue(wireType, value)
			result.Text = text
			return err
		case 4:
			text, err := consumeStringValue(wireType, value)
			result.CSSSelector = text
			return err
		case 5:
			text, err := consumeStringValue(wireType, value)
			result.XPath = text
			return err
		case 6:
			data, err := consumeBytesValue(wireType, value)
			if err != nil {
				return err
			}
			key, text, err := decodeRpaStringMapEntry(data)
			if err != nil {
				return err
			}
			if key != "" {
				result.Attributes[key] = text
			}
			return nil
		case 7:
			text, err := consumeStringValue(wireType, value)
			result.FrameURL = text
			return err
		case 8:
			text, err := consumeStringValue(wireType, value)
			result.PageURL = text
			return err
		case 9:
			text, err := consumeStringValue(wireType, value)
			result.PageTitle = text
			return err
		case 10:
			text, err := consumeStringValue(wireType, value)
			result.BoundingRectJSON = text
			return err
		case 11:
			text, err := consumeStringValue(wireType, value)
			result.CandidatesJSON = text
			return err
		case 12:
			text, err := consumeStringValue(wireType, value)
			result.FramePathJSON = text
			return err
		case 13:
			text, err := consumeStringValue(wireType, value)
			result.ShadowPathJSON = text
			return err
		case 14:
			text, err := consumeStringValue(wireType, value)
			result.SelectorActionJSON = text
			return err
		case 15:
			number, err := consumeVarintValue(wireType, value)
			result.StabilityScore = int32(number)
			return err
		case 16:
			text, err := consumeStringValue(wireType, value)
			result.TargetID = text
			return err
		case 17:
			text, err := consumeStringValue(wireType, value)
			result.TargetURL = text
			return err
		case 18:
			text, err := consumeStringValue(wireType, value)
			result.TargetTitle = text
			return err
		case 19:
			text, err := consumeStringValue(wireType, value)
			result.TargetType = text
			return err
		case 20:
			text, err := consumeStringValue(wireType, value)
			result.CoordinateSpace = text
			return err
		case 21:
			text, err := consumeStringValue(wireType, value)
			result.ListDataJSON = text
			return err
		case 22:
			text, err := consumeStringValue(wireType, value)
			result.UserPickToken = text
			return err
		case 23:
			text, err := consumeStringValue(wireType, value)
			result.UserPickExpiresAt = text
			return err
		case 24:
			text, err := consumeStringValue(wireType, value)
			result.SafeCandidateIDs = append(result.SafeCandidateIDs, text)
			return err
		default:
			return nil
		}
	})
	if err != nil {
		return RpaElementSelectorResult{}, fmt.Errorf("decode rpa element selector result: %w", err)
	}
	return result, nil
}

func encodeRpaStringMapEntry(key string, value string) []byte {
	var out []byte
	out = appendStringField(out, 1, key)
	out = appendStringField(out, 2, value)
	return out
}

func decodeRpaStringMapEntry(payload []byte) (string, string, error) {
	var key string
	var value string
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, data []byte) error {
		switch field {
		case 1:
			text, err := consumeStringValue(wireType, data)
			key = text
			return err
		case 2:
			text, err := consumeStringValue(wireType, data)
			value = text
			return err
		default:
			return nil
		}
	})
	return key, value, err
}
