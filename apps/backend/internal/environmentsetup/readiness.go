package environmentsetup

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/kandev/kandev/internal/authz"
	taskmodels "github.com/kandev/kandev/internal/task/models"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
)

const readinessStaleAfter = 30 * 24 * time.Hour

// Readiness states returned per agent profile.
const (
	ReadinessStateMissingCredentials = "missing_credentials"
	ReadinessStateFailed             = "failed"
	ReadinessStateChanged            = "changed"
	ReadinessStateStale              = "stale"
	ReadinessStateUntested           = "untested"
	ReadinessStateReady              = "ready"
)

// ReadinessRequest evaluates a draft task selection.
type ReadinessRequest struct {
	WorkspaceID            string            `json:"workspace_id"`
	WorkflowID             string            `json:"workflow_id"`
	AgentProfileID         string            `json:"agent_profile_id"`
	WorkflowAgentOverrides map[string]string `json:"workflow_agent_overrides,omitempty"`
	ExecutorProfileID      string            `json:"executor_profile_id,omitempty"`
	ExecutorID             string            `json:"executor_id,omitempty"`
}

// AgentReadiness is one evaluated agent profile with the steps using it. It
// carries no credential detail.
type AgentReadiness struct {
	AgentProfileID        string     `json:"agent_profile_id"`
	AgentName             string     `json:"agent_name,omitempty"`
	State                 string     `json:"state"`
	Blocked               bool       `json:"blocked"`
	Warn                  bool       `json:"warn"`
	StepIDs               []string   `json:"step_ids,omitempty"`
	StepNames             []string   `json:"step_names,omitempty"`
	SourceAgentProfileIDs []string   `json:"source_agent_profile_ids,omitempty"`
	CheckedAt             *time.Time `json:"checked_at,omitempty"`
}

// ReadinessResponse is the evaluated readiness for all distinct agents.
type ReadinessResponse struct {
	Agents  []AgentReadiness `json:"agents"`
	Blocked bool             `json:"blocked"`
}

// EvaluateReadiness evaluates the starting agent and every fixed workflow
// step agent after replacements. Missing credentials block; failed, changed,
// stale and (with an active setup) untested agents warn.
func (s *Service) EvaluateReadiness(ctx context.Context, req ReadinessRequest) (*ReadinessResponse, error) {
	if err := s.requireConfigured(); err != nil {
		return nil, err
	}
	if strings.TrimSpace(req.WorkspaceID) == "" {
		return nil, fmt.Errorf("%w: workspace_id is required", ErrInvalidInput)
	}
	if strings.TrimSpace(req.WorkflowID) == "" && strings.TrimSpace(req.AgentProfileID) == "" {
		return nil, fmt.Errorf("%w: workflow_id or agent_profile_id is required", ErrInvalidInput)
	}
	if err := s.tasks.AuthorizeWorkspaceScope(ctx, req.WorkspaceID, authz.ScopeWorkspaceRead); err != nil {
		return nil, ErrForbidden
	}
	profile, executor, err := s.resolveReadinessProfile(ctx, req)
	if err != nil {
		return nil, err
	}
	if !EligibleExecutor(executor, profile) {
		return &ReadinessResponse{Agents: []AgentReadiness{}}, nil
	}
	steps, err := s.workflowStepsForReadiness(ctx, req.WorkflowID)
	if err != nil {
		return nil, err
	}
	selections := readinessSelections(req, steps)
	active, err := s.store.GetActiveEnvironmentSetupRevision(ctx, profile.ID)
	if err != nil {
		return nil, err
	}
	hasActiveSetup := active != nil
	results, err := s.store.ListEnvironmentSetupAgentResults(ctx, profile.ID)
	if err != nil {
		return nil, err
	}
	resultByAgent := make(map[string]*taskmodels.EnvironmentSetupAgentResult, len(results))
	for _, result := range results {
		if result != nil {
			resultByAgent[result.AgentProfileID] = result
		}
	}
	response := &ReadinessResponse{Agents: make([]AgentReadiness, 0, len(selections)), Blocked: false}
	for _, selection := range selections {
		readiness := s.evaluateAgentReadiness(ctx, selection, profile, executor, resultByAgent[selection.agentProfileID], hasActiveSetup)
		if readiness.Blocked {
			response.Blocked = true
		}
		response.Agents = append(response.Agents, readiness)
	}
	return response, nil
}

func (s *Service) resolveReadinessProfile(
	ctx context.Context,
	req ReadinessRequest,
) (*taskmodels.ExecutorProfile, *taskmodels.Executor, error) {
	executorID := strings.TrimSpace(req.ExecutorID)
	profileID := strings.TrimSpace(req.ExecutorProfileID)
	if profileID == "" && executorID == "" {
		executorID = s.workspaceDefaultReadinessExecutor(ctx, req.WorkspaceID)
	}
	if profileID == "" {
		if executorID == "" {
			return nil, nil, fmt.Errorf("%w: executor_profile_id is required", ErrInvalidInput)
		}
		profile, executor, err := s.defaultReadinessSelection(ctx, executorID)
		if err != nil {
			return nil, nil, err
		}
		if profile == nil {
			return nil, executor, nil
		}
		profileID = profile.ID
	}
	return s.resolveReadinessProfileByID(ctx, profileID, executorID)
}

func (s *Service) workspaceDefaultReadinessExecutor(ctx context.Context, workspaceID string) string {
	workspace, err := s.tasks.GetWorkspace(ctx, workspaceID)
	if err != nil || workspace == nil || workspace.DefaultExecutorID == nil {
		return ""
	}
	return strings.TrimSpace(*workspace.DefaultExecutorID)
}

func (s *Service) defaultReadinessSelection(
	ctx context.Context,
	executorID string,
) (*taskmodels.ExecutorProfile, *taskmodels.Executor, error) {
	profile, err := s.defaultProfileForExecutor(ctx, executorID)
	if err != nil || profile != nil {
		return profile, nil, err
	}
	executor, err := s.tasks.GetExecutor(ctx, executorID)
	if err != nil || executor == nil {
		return nil, nil, ErrNotFound
	}
	return nil, executor, nil
}

func (s *Service) resolveReadinessProfileByID(
	ctx context.Context,
	profileID string,
	executorID string,
) (*taskmodels.ExecutorProfile, *taskmodels.Executor, error) {
	profile, err := s.tasks.GetExecutorProfile(ctx, profileID)
	if err != nil || profile == nil {
		return nil, nil, ErrNotFound
	}
	if executorID != "" && profile.ExecutorID != executorID {
		return nil, nil, ErrInvalidInput
	}
	executor, err := s.tasks.GetExecutor(ctx, profile.ExecutorID)
	if err != nil || executor == nil {
		return nil, nil, ErrNotFound
	}
	return profile, executor, nil
}

func (s *Service) defaultProfileForExecutor(ctx context.Context, executorID string) (*taskmodels.ExecutorProfile, error) {
	provider, ok := s.tasks.(interface {
		ListExecutorProfiles(ctx context.Context, executorID string) ([]*taskmodels.ExecutorProfile, error)
	})
	if !ok {
		return nil, nil
	}
	profiles, err := provider.ListExecutorProfiles(ctx, executorID)
	if err != nil || len(profiles) != 1 {
		return nil, err
	}
	return profiles[0], nil
}

func (s *Service) workflowStepsForReadiness(ctx context.Context, workflowID string) ([]*wfmodels.WorkflowStep, error) {
	if s.workflowSteps == nil || strings.TrimSpace(workflowID) == "" {
		return nil, nil
	}
	return s.workflowSteps.ListStepsByWorkflow(ctx, workflowID)
}

type readinessSelection struct {
	agentProfileID        string
	stepIDs               []string
	stepNames             []string
	sourceAgentProfileIDs []string
}

// readinessSelectionSet groups workflow steps by the agent profile that will
// run them, in first-use order.
type readinessSelectionSet struct {
	ordered []*readinessSelection
	byAgent map[string]*readinessSelection
}

func (set *readinessSelectionSet) add(agentID, sourceID, stepID, stepName string) {
	agentID = strings.TrimSpace(agentID)
	if agentID == "" {
		return
	}
	selection := set.byAgent[agentID]
	if selection == nil {
		selection = &readinessSelection{
			agentProfileID:        agentID,
			stepIDs:               []string{},
			stepNames:             []string{},
			sourceAgentProfileIDs: []string{},
		}
		set.byAgent[agentID] = selection
		set.ordered = append(set.ordered, selection)
	}
	sourceID = strings.TrimSpace(sourceID)
	if sourceID != "" && !containsString(selection.sourceAgentProfileIDs, sourceID) {
		selection.sourceAgentProfileIDs = append(selection.sourceAgentProfileIDs, sourceID)
	}
	if stepID != "" && !containsString(selection.stepIDs, stepID) {
		selection.stepIDs = append(selection.stepIDs, stepID)
		selection.stepNames = append(selection.stepNames, stepName)
	}
}

func readinessSelections(req ReadinessRequest, steps []*wfmodels.WorkflowStep) []readinessSelection {
	set := &readinessSelectionSet{byAgent: make(map[string]*readinessSelection)}
	set.add(req.AgentProfileID, req.AgentProfileID, "", "")
	for _, step := range steps {
		if step == nil || step.WorkflowID != req.WorkflowID || step.SessionTarget != nil {
			continue
		}
		sourceID := strings.TrimSpace(step.AgentProfileID)
		if sourceID == "" {
			continue
		}
		effective := sourceID
		if replacement := strings.TrimSpace(req.WorkflowAgentOverrides[sourceID]); replacement != "" {
			effective = replacement
		}
		name := step.Name
		if name == "" {
			name = step.ID
		}
		set.add(effective, sourceID, step.ID, name)
	}
	out := make([]readinessSelection, 0, len(set.ordered))
	for _, selection := range set.ordered {
		out = append(out, *selection)
	}
	return out
}

func containsString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

func (s *Service) evaluateAgentReadiness(
	ctx context.Context,
	selection readinessSelection,
	executorProfile *taskmodels.ExecutorProfile,
	executor *taskmodels.Executor,
	result *taskmodels.EnvironmentSetupAgentResult,
	hasActiveSetup bool,
) AgentReadiness {
	out := AgentReadiness{
		AgentProfileID:        selection.agentProfileID,
		StepIDs:               selection.stepIDs,
		StepNames:             selection.stepNames,
		SourceAgentProfileIDs: selection.sourceAgentProfileIDs,
		State:                 ReadinessStateReady,
	}
	agentName, usable := s.agentUsableOnExecutor(ctx, selection.agentProfileID, executorProfile, executor)
	out.AgentName = agentName
	if !usable {
		out.State = ReadinessStateMissingCredentials
		out.Blocked = true
		return out
	}
	if result == nil {
		out.State = ReadinessStateReady
		if hasActiveSetup {
			out.State = ReadinessStateUntested
			out.Warn = true
		}
		return out
	}
	checked := result.CheckedAt
	out.CheckedAt = &checked
	fingerprint := s.agentConfigFingerprint(ctx, executorProfile, selection.agentProfileID)
	switch {
	case agentResultFailed(result):
		out.State = ReadinessStateFailed
		out.Warn = true
	case result.ConfigFingerprint != "" && fingerprint != "" && result.ConfigFingerprint != fingerprint:
		out.State = ReadinessStateChanged
		out.Warn = true
	case !result.CheckedAt.IsZero() && s.now().Sub(result.CheckedAt) > readinessStaleAfter:
		out.State = ReadinessStateStale
		out.Warn = true
	case result.Unsupported:
		out.State = ReadinessStateReady
	default:
		out.State = ReadinessStateReady
	}
	return out
}

// agentUsableOnExecutor returns the agent profile's name and whether it is
// enabled and has the credentials the executor needs.
func (s *Service) agentUsableOnExecutor(
	ctx context.Context,
	agentProfileID string,
	executorProfile *taskmodels.ExecutorProfile,
	executor *taskmodels.Executor,
) (string, bool) {
	if s.agentProfiles == nil {
		return "", true
	}
	agentProfile, err := s.agentProfiles.GetAgentProfile(ctx, agentProfileID)
	if err != nil || agentProfile == nil {
		return "", false
	}
	if agentProfile.DeletedAt != nil || !agentProfile.Enabled {
		return agentProfile.Name, false
	}
	if s.agentValidator == nil {
		return agentProfile.Name, true
	}
	err = s.agentValidator.ValidateAgentProfileForExecutor(ctx, agentProfile, executor, executorProfile)
	return agentProfile.Name, err == nil
}

func agentResultFailed(result *taskmodels.EnvironmentSetupAgentResult) bool {
	if result == nil || result.Unsupported {
		return false
	}
	return result.Installed == taskmodels.EnvironmentSetupAgentFailed ||
		result.SignedIn == taskmodels.EnvironmentSetupAgentFailed ||
		result.Prompted == taskmodels.EnvironmentSetupAgentFailed
}
