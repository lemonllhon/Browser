package backend

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"trace-browser/backend/internal/rpa/authorization"
	"trace-browser/backend/internal/rpaassistant/grounding"
	sharedrpa "trace-browser/shared/rpa"
)

type rpaPreparedAuthorization struct {
	snapshot   authorization.RunStartSnapshot
	assessment authorization.RiskAssessment
	definition rpaDesignerWorkflowDefinition
	resume     *RpaDesignerRunResumeContext
}

func (a *App) RpaDesignerRunPreflight(ctx context.Context, input RpaDesignerRunInput) (authorization.PreflightResult, error) {
	if strings.TrimSpace(input.RunID) == "" {
		return authorization.PreflightResult{}, &authorization.Error{Code: authorization.CodeInvalidRunRequest, Message: "trial run ID is required"}
	}
	prepared, err := a.prepareRpaDesignerAuthorization(ctx, input, authorization.RunOriginInteractive)
	if err != nil {
		return authorization.PreflightResult{}, err
	}
	if a.rpaTrialPermits == nil {
		return authorization.PreflightResult{}, fmt.Errorf("RPA trial authorization is unavailable")
	}
	return a.rpaTrialPermits.Preflight(prepared.snapshot, prepared.assessment)
}

func (a *App) RpaDesignerTrialPermitIssue(ctx context.Context, preflightID string) (authorization.TrialPermit, error) {
	if a == nil || a.rpaTrialPermits == nil {
		return authorization.TrialPermit{}, fmt.Errorf("RPA trial authorization is unavailable")
	}
	previous, err := a.rpaTrialPermits.SnapshotForIssue(strings.TrimSpace(preflightID))
	if err != nil {
		return authorization.TrialPermit{}, err
	}
	input, err := rpaDesignerInputFromRunStart(previous)
	if err != nil {
		return authorization.TrialPermit{}, err
	}
	prepared, err := a.prepareRpaDesignerAuthorization(ctx, input, authorization.RunOriginInteractive)
	if err != nil {
		return authorization.TrialPermit{}, err
	}
	return a.rpaTrialPermits.Issue(preflightID, prepared.snapshot, prepared.assessment)
}

func (a *App) RpaDesignerTrialPermitRevoke(permitID string) error {
	if a == nil || a.rpaTrialPermits == nil {
		return fmt.Errorf("RPA trial authorization is unavailable")
	}
	return a.rpaTrialPermits.Revoke(strings.TrimSpace(permitID))
}

func (a *App) prepareRpaDesignerAuthorization(ctx context.Context, input RpaDesignerRunInput, origin authorization.RunOrigin) (rpaPreparedAuthorization, error) {
	if a == nil {
		return rpaPreparedAuthorization{}, fmt.Errorf("应用尚未初始化")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	mode, err := authorization.ParseInteractiveRunMode(input.RunMode)
	if err != nil {
		return rpaPreparedAuthorization{}, err
	}
	canonical, err := parseRpaDesignerCanonicalWorkflowDefinition(input.DefinitionJSON)
	if err != nil {
		return rpaPreparedAuthorization{}, err
	}
	if len(canonical.Nodes) == 0 {
		return rpaPreparedAuthorization{}, fmt.Errorf("当前工作流没有可执行节点")
	}
	resume, err := parseRpaDesignerResumeContext(input.ResumeContextJSON)
	if err != nil {
		return rpaPreparedAuthorization{}, err
	}
	startNodeID := strings.TrimSpace(input.StartNodeID)
	repairCheckpointID := strings.TrimSpace(input.RepairCheckpointID)
	repairCheckpointDigest := strings.TrimSpace(input.RepairCheckpointDigest)
	repairStateDigest := strings.TrimSpace(input.RepairStateDigest)
	if repairCheckpointID != "" && (resume != nil || repairCheckpointDigest == "" || repairStateDigest == "" || mode != authorization.InteractiveRunFromNode) {
		return rpaPreparedAuthorization{}, &authorization.Error{Code: authorization.CodeRepairResumeMismatch, Message: "repair resume checkpoint binding is invalid"}
	}
	if resume != nil {
		if startNodeID == "" {
			startNodeID = resume.CurrentNodeID
		}
		if mode != authorization.InteractiveRunFromNode {
			return rpaPreparedAuthorization{}, fmt.Errorf("恢复上下文仅允许 from-node 运行")
		}
	}
	if (mode == authorization.InteractiveRunFromNode || mode == authorization.InteractiveRunSingleNode) && startNodeID == "" {
		return rpaPreparedAuthorization{}, &authorization.Error{Code: authorization.CodeInvalidRunRequest, Message: "selected run mode requires a start node"}
	}
	workflowID := strings.TrimSpace(input.WorkflowID)
	data, err := a.readRpaAuthorizationSnapshot(ctx, workflowID)
	if err != nil {
		return rpaPreparedAuthorization{}, err
	}
	internalDefinition := rpaDesignerWorkflowDefinitionFromCanonical(canonical)
	timeoutMS := rpaDesignerResolvedRunnerTimeoutMs(data.Settings, internalDefinition)
	if timeoutMS != intFromAnyWithDefault(data.Settings["runnerTimeoutMs"], 600000) {
		data.Settings = cloneAnyMap(data.Settings)
		data.Settings["runnerTimeoutMs"] = timeoutMS
		data.Settings["runnerTimeoutAutoExtended"] = true
	}
	profileID := strings.TrimSpace(input.ProfileID)
	if profileID == "" {
		profileID = strings.TrimSpace(stringFromAny(data.Settings["defaultProfileId"]))
	}
	if profileID == "" {
		return rpaPreparedAuthorization{}, fmt.Errorf("请选择用于 Designer 试运行的实例")
	}
	targetID := ""
	targetURL := strings.TrimSpace(input.TargetURL)
	var pinnedSession rpaDesignerTargetSession
	if origin == authorization.RunOriginInteractive {
		pinnedSession, err = a.resolveRpaDesignerRunSession(profileID)
		if err != nil {
			if repairCheckpointID != "" {
				return rpaPreparedAuthorization{}, &authorization.Error{
					Code: authorization.CodeRepairCheckpointStale, Message: "修复断点绑定的页面已不可用，请执行完整重跑", Cause: err,
				}
			}
			if resume != nil {
				return rpaPreparedAuthorization{}, &authorization.Error{
					Code: authorization.CodeBindingStale, Message: "暂停运行绑定的页面已不可用，请执行完整重跑", Cause: err,
				}
			}
			return rpaPreparedAuthorization{}, &authorization.Error{
				Code: authorization.CodeInvalidRunRequest, Message: "请先在 Designer 点击“连接页面”启动实例并打开目标页面，然后重试", Retriable: true, Cause: err,
			}
		}
		targetID = strings.TrimSpace(pinnedSession.Target.Id)
		targetURL = strings.TrimSpace(pinnedSession.Target.Url)
		if targetID == "" || targetURL == "" {
			return rpaPreparedAuthorization{}, &authorization.Error{Code: authorization.CodeInvalidRunRequest, Message: "live RPA target ID and URL are required"}
		}
	} else if session, sessionErr := a.resolveRpaDesignerRunSession(profileID); sessionErr == nil {
		targetID = strings.TrimSpace(session.Target.Id)
		if targetURL == "" {
			targetURL = strings.TrimSpace(session.Target.Url)
		}
	}
	repairResumeState := resumeContextMap(resume)
	if repairCheckpointID != "" {
		if a.rpaAssistant == nil || a.rpaAssistant.checkpoints == nil {
			return rpaPreparedAuthorization{}, &authorization.Error{Code: authorization.CodeRepairCheckpointStale, Message: "repair checkpoint authority is unavailable", Retriable: true}
		}
		checkpoint, checkpointErr := a.rpaAssistant.checkpoints.Validate(repairCheckpointID, repairCheckpointDigest, profileID, targetID, time.Now().UTC())
		currentExecutionHash, executionHashErr := sharedrpa.ExecutionHash(canonical)
		if checkpointErr != nil || executionHashErr != nil || checkpoint.StateDigest != repairStateDigest || checkpoint.WorkflowID != workflowID || checkpoint.NodeID != startNodeID || checkpoint.CommittedExecutionHash == "" || checkpoint.CommittedExecutionHash != currentExecutionHash {
			return rpaPreparedAuthorization{}, &authorization.Error{Code: authorization.CodeRepairCheckpointStale, Message: "repair checkpoint is stale or mismatched", Retriable: true, Cause: checkpointErr}
		}
		repairResumeState, checkpointErr = a.rpaAssistant.checkpoints.StateForPreflight(repairCheckpointID, repairCheckpointDigest, profileID, targetID, time.Now().UTC())
		if checkpointErr != nil {
			return rpaPreparedAuthorization{}, checkpointErr
		}
	}
	bindings := grounding.BindingVerification{Fresh: true, Results: []grounding.BindingResult{}}
	var groundingService *grounding.Service
	if origin == authorization.RunOriginInteractive {
		service, serviceErr := a.rpaAssistantGroundingService()
		if serviceErr != nil {
			return rpaPreparedAuthorization{}, serviceErr
		}
		bindings, err = service.VerifyBindings(ctx, grounding.VerifyBindingsRequest{ProfileID: profileID, TargetID: targetID, Definition: canonical})
		if err != nil {
			return rpaPreparedAuthorization{}, err
		}
		groundingService = service
		bindings = namespaceBindingVerification(bindings, workflowID, "root")
		currentSession, sessionErr := a.resolveRpaDesignerRunSession(profileID)
		if sessionErr != nil {
			return rpaPreparedAuthorization{}, fmt.Errorf("reacquire live RPA target: %w", sessionErr)
		}
		if !rpaDesignerTargetIdentityMatches(targetID, targetURL, currentSession) {
			return rpaPreparedAuthorization{}, &authorization.Error{Code: authorization.CodeBindingStale, Message: "page target changed during authorization preflight", Retriable: true}
		}
	}
	request := authorization.InteractiveRunRequest{
		RunID: strings.TrimSpace(input.RunID), WorkflowID: workflowID, Definition: canonical,
		ProfileID: profileID, TargetID: targetID, TargetURL: targetURL,
		Mode: mode, StartNodeID: startNodeID, Resume: repairResumeState, Origin: origin,
		RepairCheckpointID: repairCheckpointID, RepairCheckpointDigest: repairCheckpointDigest, RepairStateDigest: repairStateDigest,
	}
	reader := authorization.RunSnapshotReaderFunc(func(context.Context, string) (authorization.RunSnapshotData, error) { return data, nil })
	snapshot, err := authorization.BuildRunStartSnapshot(ctx, reader, request, bindings)
	if err != nil {
		return rpaPreparedAuthorization{}, err
	}
	if origin == authorization.RunOriginInteractive && len(snapshot.Dependencies) > 0 {
		bindings, err = verifyDependencyBindings(ctx, groundingService, snapshot, bindings)
		if err != nil {
			return rpaPreparedAuthorization{}, err
		}
		currentSession, sessionErr := a.resolveRpaDesignerRunSession(profileID)
		if sessionErr != nil {
			return rpaPreparedAuthorization{}, fmt.Errorf("reacquire live RPA target after dependency verification: %w", sessionErr)
		}
		if !rpaDesignerTargetIdentityMatches(targetID, targetURL, currentSession) {
			return rpaPreparedAuthorization{}, &authorization.Error{Code: authorization.CodeBindingStale, Message: "page target changed during dependency authorization", Retriable: true}
		}
		snapshot, err = authorization.BuildRunStartSnapshot(ctx, reader, request, bindings)
		if err != nil {
			return rpaPreparedAuthorization{}, err
		}
	}
	assessment := authorization.RiskAssessment{Level: authorization.RiskLow, Findings: []authorization.RiskFinding{}, ActionIDs: []string{}}
	if origin == authorization.RunOriginInteractive {
		policy, policyErr := authorization.DefaultRiskPolicy()
		if policyErr != nil {
			return rpaPreparedAuthorization{}, policyErr
		}
		assessment, err = authorization.AssessReachableRisk(ctx, policy, snapshot)
		if err != nil {
			return rpaPreparedAuthorization{}, err
		}
	}
	return rpaPreparedAuthorization{snapshot: snapshot, assessment: assessment, definition: rpaDesignerWorkflowDefinitionFromCanonical(snapshot.Definition), resume: resume}, nil
}

func (a *App) readRpaAuthorizationSnapshot(ctx context.Context, workflowID string) (authorization.RunSnapshotData, error) {
	dao, err := a.ensureRpaDAO()
	if err != nil {
		return authorization.RunSnapshotData{}, err
	}
	persisted, err := dao.ReadRunSnapshot(ctx, workflowID)
	if err != nil {
		return authorization.RunSnapshotData{}, err
	}
	settings := map[string]any{}
	if strings.TrimSpace(persisted.Settings.SettingsJSON) != "" {
		if err := json.Unmarshal([]byte(persisted.Settings.SettingsJSON), &settings); err != nil {
			return authorization.RunSnapshotData{}, fmt.Errorf("Designer 设置解析失败: %w", err)
		}
	}
	settings = normalizeRpaDesignerSettings(settings)
	storage := map[string]any{}
	if strings.TrimSpace(persisted.Storage.StorageJSON) != "" {
		if err := json.Unmarshal([]byte(persisted.Storage.StorageJSON), &storage); err != nil {
			return authorization.RunSnapshotData{}, fmt.Errorf("Designer 存储快照解析失败: %w", err)
		}
	}
	storage = normalizeRpaDesignerStorage(a.rpaDesignerUnprotectStorage(workflowID, storage))
	result := authorization.RunSnapshotData{
		Settings: settings, Storage: storage,
		Workflows: map[string]authorization.WorkflowDependency{}, Packages: map[string]authorization.PackageDependency{},
	}
	for id, workflow := range persisted.Workflows {
		result.Workflows[id] = authorization.WorkflowDependency{WorkflowID: id, Name: workflow.Name, DefinitionJSON: workflow.DefinitionJSON}
	}
	for id, pkg := range persisted.Packages {
		result.Packages[id] = authorization.PackageDependency{
			PackageID: id, WorkflowID: pkg.WorkflowID, Name: pkg.Name, PackageType: pkg.PackageType, DefinitionJSON: pkg.DefinitionJSON,
		}
	}
	return result, nil
}

func rpaDesignerInputFromRunStart(snapshot authorization.RunStartSnapshot) (RpaDesignerRunInput, error) {
	definitionJSON, err := json.Marshal(snapshot.Definition)
	if err != nil {
		return RpaDesignerRunInput{}, err
	}
	resumeJSON := ""
	if len(snapshot.Resume) > 0 && snapshot.RepairCheckpointID == "" {
		encoded, marshalErr := json.Marshal(snapshot.Resume)
		if marshalErr != nil {
			return RpaDesignerRunInput{}, marshalErr
		}
		resumeJSON = string(encoded)
	}
	return RpaDesignerRunInput{
		RunID: snapshot.RunID, WorkflowID: snapshot.WorkflowID, ProfileID: snapshot.ProfileID,
		TargetURL: snapshot.TargetURL, DefinitionJSON: string(definitionJSON), StartNodeID: snapshot.StartNodeID,
		RunMode: string(snapshot.Mode), ResumeContextJSON: resumeJSON,
		RepairCheckpointID: snapshot.RepairCheckpointID, RepairCheckpointDigest: snapshot.RepairCheckpointDigest,
		RepairStateDigest: snapshot.RepairStateDigest,
	}, nil
}

func resumeContextMap(resume *RpaDesignerRunResumeContext) map[string]any {
	if resume == nil {
		return map[string]any{}
	}
	data, _ := json.Marshal(resume)
	result := map[string]any{}
	_ = json.Unmarshal(data, &result)
	return result
}

func namespaceBindingVerification(verification grounding.BindingVerification, ownerID, callPath string) grounding.BindingVerification {
	verification.Results = append([]grounding.BindingResult(nil), verification.Results...)
	for index := range verification.Results {
		verification.Results[index].OwnerID = ownerID
		verification.Results[index].CallPath = callPath
	}
	return verification
}

func verifyDependencyBindings(ctx context.Context, service *grounding.Service, snapshot authorization.RunStartSnapshot, combined grounding.BindingVerification) (grounding.BindingVerification, error) {
	if service == nil {
		return grounding.BindingVerification{}, fmt.Errorf("RPA assistant grounding is unavailable")
	}
	keys := make([]string, 0, len(snapshot.Dependencies))
	for key := range snapshot.Dependencies {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		dependency := snapshot.Dependencies[key]
		verification, err := service.VerifyBindings(ctx, grounding.VerifyBindingsRequest{
			ProfileID: snapshot.ProfileID, TargetID: snapshot.TargetID, Definition: dependency.Definition,
		})
		if err != nil {
			return grounding.BindingVerification{}, err
		}
		if !verification.Fresh {
			return grounding.BindingVerification{}, &authorization.Error{Code: authorization.CodeBindingStale, Message: "nested selector bindings are stale or ambiguous", Retriable: true}
		}
		if combined.DOMSignature != "" && verification.DOMSignature != "" && combined.DOMSignature != verification.DOMSignature {
			return grounding.BindingVerification{}, &authorization.Error{Code: authorization.CodeBindingStale, Message: "page changed while nested selector bindings were verified", Retriable: true}
		}
		if combined.DOMSignature == "" {
			combined.DOMSignature = verification.DOMSignature
		}
		combined.CheckedBindingCount += verification.CheckedBindingCount * len(dependency.CallPaths)
		combined.LegacySelectorCount += verification.LegacySelectorCount * len(dependency.CallPaths)
		for _, callPath := range dependency.CallPaths {
			namespaced := namespaceBindingVerification(verification, dependency.Reachable.OwnerID, callPath)
			combined.Results = append(combined.Results, namespaced.Results...)
		}
	}
	return combined, nil
}
