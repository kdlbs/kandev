package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"

	runtimeenv "github.com/kandev/kandev/internal/agent/runtime/environment"
	agentruntime "github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/executors/authmode"
	"github.com/kandev/kandev/internal/task/models"
)

// RepositoryBindingDraft replaces one attached repository's stored bindings
// in a conflict check, so callers can test an unsaved edit.
type RepositoryBindingDraft struct {
	RepositoryID string
	Bindings     []models.RepositorySecretBinding
}

// TaskEnvironmentConflictRequest names the launch inputs of one task session.
// Draft, when set, replaces one attached repository's stored bindings.
type TaskEnvironmentConflictRequest struct {
	SessionID         string
	ExecutorID        string
	TaskID            string
	TaskEnvironmentID string
	WorkspaceID       string
	ExecutorProfileID string
	AgentProfileID    string
	ExecutorType      string
	Draft             *RepositoryBindingDraft
}

// TaskEnvironmentConflictResult contains only redacted source identities and
// conflict keys. It never carries environment definitions or secret refs.
type TaskEnvironmentConflictResult struct {
	Conflicts []*runtimeenv.ConflictError
	Sources   []runtimeenv.SourceDisposition
}

// TaskEnvironmentConflicts reports the environment keys that the next launch
// of this task would reject. It evaluates the same repository, executor
// profile, and agent profile definitions a launch resolves, and never reveals
// a secret.
func (m *Manager) TaskEnvironmentConflicts(ctx context.Context, req TaskEnvironmentConflictRequest) (*TaskEnvironmentConflictResult, error) {
	if req.ExecutorType == "" || models.ExecutorType(req.ExecutorType).Runtime() == agentruntime.RuntimeUnknown {
		return nil, fmt.Errorf("task environment executor type is unavailable")
	}
	if m.executorAdmission != nil {
		var err error
		ctx, err = m.executorAdmission(models.WithReadOnlyExecutorAdmission(ctx), req.SessionID, req.ExecutorID, req.ExecutorProfileID)
		if err != nil {
			return nil, err
		}
	}
	inputs, err := m.taskEnvironmentInputs(ctx, req)
	if err != nil {
		return nil, err
	}
	policy, err := m.taskEnvironmentProviderPolicy(ctx, req, inputs)
	if err != nil {
		return nil, err
	}
	selection := runtimeenv.SelectSources(inputs.definitions, policy)
	return &TaskEnvironmentConflictResult{
		Conflicts: selection.Conflicts,
		Sources:   selection.Sources,
	}, nil
}

// TaskEnvironmentPendingResult is the outcome of a pending check. Recorded is
// true for a verified comparison. Untracked is true when the session has no
// usable baseline for its current execution, so only a new launch can track
// it; any other unrecorded result may change on retry.
type TaskEnvironmentPendingResult struct {
	Changes   []runtimeenv.KeyChange
	Recorded  bool
	Untracked bool
}

// TaskEnvironmentPending reports the keys whose current user-manageable
// definitions differ from the session's launch record. recorded is false
// when the session has no record. It never reveals a secret.
func (m *Manager) TaskEnvironmentPending(ctx context.Context, sessionID string, req TaskEnvironmentConflictRequest) ([]runtimeenv.KeyChange, bool, error) {
	result, err := m.TaskEnvironmentPendingStatus(ctx, sessionID, req)
	return result.Changes, result.Recorded, err
}

// TaskEnvironmentPendingStatus is TaskEnvironmentPending with the reason an
// unrecorded result has no comparison.
func (m *Manager) TaskEnvironmentPendingStatus(ctx context.Context, sessionID string, req TaskEnvironmentConflictRequest) (TaskEnvironmentPendingResult, error) {
	if req.SessionID != sessionID || sessionID == "" {
		return TaskEnvironmentPendingResult{}, nil
	}
	admittedExecutorID, admittedProfileID := req.ExecutorID, req.ExecutorProfileID
	var err error
	if m.executorAdmission != nil {
		ctx, err = m.executorAdmission(models.WithReadOnlyExecutorAdmission(ctx), req.SessionID, req.ExecutorID, req.ExecutorProfileID)
		if err != nil {
			return TaskEnvironmentPendingResult{}, err
		}
	}
	trust, valid, err := m.loadPendingSlotTrust(ctx, sessionID, &req)
	if err != nil || !valid {
		return TaskEnvironmentPendingResult{}, err
	}
	if ctx, err = m.admitPendingSelection(ctx, sessionID, &req, admittedExecutorID, admittedProfileID); err != nil {
		return TaskEnvironmentPendingResult{}, err
	}
	record, executionID, current, err := m.pendingLaunchExecution(ctx, sessionID, req)
	if err != nil {
		return TaskEnvironmentPendingResult{}, err
	}
	if !current {
		return TaskEnvironmentPendingResult{Untracked: true}, nil
	}
	return m.comparePendingLaunchRecord(ctx, sessionID, req, record, executionID, bindLaunchAuthority(trust, record))
}

// comparePendingLaunchRecord compares the current execution's record with
// current settings. A differences-only record never verifies a match.
func (m *Manager) comparePendingLaunchRecord(
	ctx context.Context,
	sessionID string,
	req TaskEnvironmentConflictRequest,
	record *runtimeenv.LaunchRecord,
	executionID string,
	trust pendingSlotTrust,
) (TaskEnvironmentPendingResult, error) {
	changes, comparable, err := m.pendingTaskEnvironmentChanges(ctx, req, record, trust)
	if err != nil || !comparable {
		return TaskEnvironmentPendingResult{}, err
	}
	if record.DifferencesOnly && len(changes) == 0 {
		return TaskEnvironmentPendingResult{Untracked: true}, nil
	}
	stillCurrent, err := m.taskEnvironmentExecutionMatches(ctx, sessionID, req.TaskID, executionID)
	if err != nil || !stillCurrent {
		return TaskEnvironmentPendingResult{}, err
	}
	return TaskEnvironmentPendingResult{Changes: changes, Recorded: true}, nil
}

// admitPendingSelection reauthorizes session-derived executor/profile IDs
// when a later session read differs from the initial admitted request.
func (m *Manager) admitPendingSelection(
	ctx context.Context,
	sessionID string,
	req *TaskEnvironmentConflictRequest,
	admittedExecutorID, admittedProfileID string,
) (context.Context, error) {
	if m.executorAdmission == nil ||
		(req.ExecutorID == admittedExecutorID && req.ExecutorProfileID == admittedProfileID) {
		return ctx, nil
	}
	return m.executorAdmission(models.WithReadOnlyExecutorAdmission(ctx), sessionID, req.ExecutorID, req.ExecutorProfileID)
}

func (m *Manager) pendingLaunchExecution(
	ctx context.Context,
	sessionID string,
	req TaskEnvironmentConflictRequest,
) (*runtimeenv.LaunchRecord, string, bool, error) {
	record, err := m.readLaunchEnvironmentRecord(ctx, sessionID)
	if err != nil || record == nil {
		return nil, "", false, err
	}
	if req.TaskID == "" || req.TaskEnvironmentID == "" || record.EnvironmentID != req.TaskEnvironmentID {
		return nil, "", false, nil
	}
	executionID, found, err := m.currentTaskEnvironmentExecution(ctx, sessionID, req.TaskID)
	if err != nil || !found || record.ExecutionID != executionID {
		return nil, "", false, err
	}
	return record, executionID, true, nil
}

func (m *Manager) pendingTaskEnvironmentChanges(
	ctx context.Context,
	req TaskEnvironmentConflictRequest,
	record *runtimeenv.LaunchRecord,
	trust pendingSlotTrust,
) ([]runtimeenv.KeyChange, bool, error) {
	req.Draft = nil
	definitions, comparable, err := m.taskEnvironmentDefinitionsForPending(ctx, req, record)
	if err != nil || !comparable {
		return nil, false, err
	}
	definitions = runtimeenv.EffectiveIndexedDefinitions(definitions)
	slots, ok := m.resolvePendingSlotEvidence(ctx, record, definitions, trust)
	if !ok {
		return nil, false, nil
	}
	revision, err := m.secretValueRevisions(ctx, definitions)
	if err != nil {
		return nil, false, err
	}
	changes, ok := runtimeenv.DiffLaunchRecordWithSlots(*record, definitions, revision, slots)
	if !ok {
		return nil, false, nil
	}
	return changes, true, nil
}

func (m *Manager) taskEnvironmentExecutionMatches(
	ctx context.Context,
	sessionID, taskID, executionID string,
) (bool, error) {
	currentExecutionID, found, err := m.currentTaskEnvironmentExecution(ctx, sessionID, taskID)
	if err != nil {
		return false, err
	}
	return found && currentExecutionID == executionID, nil
}

func (m *Manager) currentTaskEnvironmentExecution(ctx context.Context, sessionID, taskID string) (string, bool, error) {
	reader, ok := m.runningWriter.(executorRunningReader)
	if !ok {
		return "", false, nil
	}
	running, err := reader.GetExecutorRunningBySessionID(ctx, sessionID)
	if errors.Is(err, models.ErrExecutorRunningNotFound) || (err == nil && running == nil) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	if running.SessionID != sessionID || running.TaskID != taskID || strings.TrimSpace(running.AgentExecutionID) == "" {
		return "", false, nil
	}
	return running.AgentExecutionID, true, nil
}

func (m *Manager) taskEnvironmentDefinitionsForPending(
	ctx context.Context,
	req TaskEnvironmentConflictRequest,
	record *runtimeenv.LaunchRecord,
) ([]runtimeenv.Definition, bool, error) {
	if req.ExecutorType == "" && req.AgentProfileID == "" && record.ProviderPolicy == nil {
		definitions, err := m.taskEnvironmentDefinitions(ctx, req)
		return definitions, true, err
	}
	inputs, err := m.taskEnvironmentInputs(ctx, req)
	if err != nil {
		return nil, false, err
	}
	policy, err := m.taskEnvironmentProviderPolicy(ctx, req, inputs)
	if err != nil {
		return nil, false, err
	}
	if !sameProviderPolicy(record.ProviderPolicy, policy) {
		return nil, false, nil
	}
	return inputs.definitions, true, nil
}

func sameProviderPolicy(left, right *runtimeenv.ProviderPolicy) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}
	return left.Mode == right.Mode && sameProviderPolicyStrings(left.Keys, right.Keys) &&
		sameProviderPolicyStrings(left.Prefixes, right.Prefixes)
}

func sameProviderPolicyStrings(left, right []string) bool {
	leftSorted := append([]string(nil), left...)
	rightSorted := append([]string(nil), right...)
	sort.Strings(leftSorted)
	sort.Strings(rightSorted)
	return slices.Equal(leftSorted, rightSorted)
}

// taskEnvironmentDefinitions collects the repository, executor profile, and
// agent profile definitions a launch of this task resolves.
func (m *Manager) taskEnvironmentDefinitions(ctx context.Context, req TaskEnvironmentConflictRequest) ([]runtimeenv.Definition, error) {
	inputs, err := m.taskEnvironmentInputs(ctx, req)
	if err != nil {
		return nil, err
	}
	return inputs.definitions, nil
}

type taskEnvironmentInputs struct {
	definitions     []runtimeenv.Definition
	executorProfile *models.ExecutorProfile
	agentProfile    *AgentProfileInfo
}

func (m *Manager) taskEnvironmentInputs(ctx context.Context, req TaskEnvironmentConflictRequest) (*taskEnvironmentInputs, error) {
	definitions, err := m.repositoryEnvironmentDefinitionsWithDraft(ctx, req.TaskID, req.WorkspaceID, req.Draft)
	if err != nil {
		return nil, err
	}
	var executorProfile *models.ExecutorProfile
	if m.executorProfileReader != nil && req.ExecutorProfileID != "" {
		executorProfile, err = m.executorProfileReader.GetExecutorProfile(ctx, req.ExecutorProfileID)
		if err != nil {
			return nil, fmt.Errorf("load executor profile: %w", err)
		}
		if executorProfile == nil {
			return nil, fmt.Errorf("executor profile is unavailable")
		}
		definitions = append(definitions, executorProfileEnvironmentDefinitionsFromProfile(executorProfile)...)
	}
	var profileInfo *AgentProfileInfo
	if m.profileResolver != nil && req.AgentProfileID != "" {
		profileInfo, err = m.profileResolver.ResolveProfile(ctx, req.AgentProfileID)
		if err != nil {
			return nil, fmt.Errorf("load agent profile: %w", err)
		}
		appendAgentProfileDefinitions(&definitions, profileInfo)
	}
	return &taskEnvironmentInputs{
		definitions:     definitions,
		executorProfile: executorProfile,
		agentProfile:    profileInfo,
	}, nil
}

func (m *Manager) taskEnvironmentProviderPolicy(
	ctx context.Context,
	req TaskEnvironmentConflictRequest,
	inputs *taskEnvironmentInputs,
) (*runtimeenv.ProviderPolicy, error) {
	if inputs == nil || inputs.executorProfile == nil || inputs.agentProfile == nil {
		return nil, fmt.Errorf("task environment launch policy inputs are unavailable")
	}
	if m.registry == nil {
		return nil, fmt.Errorf("task environment agent registry is unavailable")
	}
	agentConfig, ok := m.registry.Get(inputs.agentProfile.AgentName)
	if !ok || agentConfig == nil {
		return nil, fmt.Errorf("task environment agent configuration is unavailable")
	}
	launchReq := &LaunchRequest{
		TaskID:                  req.TaskID,
		SessionID:               req.SessionID,
		WorkspaceID:             req.WorkspaceID,
		AgentProfileID:          req.AgentProfileID,
		ExecutorType:            req.ExecutorType,
		ExecutorProfileConfig:   inputs.executorProfile.Config,
		ExecutorProfileEnvVars:  inputs.executorProfile.EnvVars,
		ExecutorProfileResolved: true,
	}
	if err := m.resolveAgentAuthMode(launchReq, agentConfig, inputs.agentProfile); err != nil {
		return nil, fmt.Errorf("resolve task environment authentication policy: %w", err)
	}
	if err := m.resolveConfiguredLLMProxyIntent(launchReq, agentConfig); err != nil {
		return nil, fmt.Errorf("resolve task environment proxy policy: %w", err)
	}
	if launchReq.LLMProxy == nil && models.IsRemoteExecutorType(models.ExecutorType(req.ExecutorType)) {
		selected, err := m.selectedProviderDefinitions(ctx, launchReq, agentConfig)
		if err != nil {
			return nil, fmt.Errorf("resolve selected provider inputs: %w", err)
		}
		inputs.definitions = append(inputs.definitions, selected...)
	}
	if launchReq.AgentAuthMode != authmode.Executor && launchReq.LLMProxy == nil {
		appendRequiredCredentialDefinitions(ctx, &inputs.definitions, m.credsMgr, agentConfig)
	}
	return launchProviderPolicy(launchReq, agentConfig), nil
}
