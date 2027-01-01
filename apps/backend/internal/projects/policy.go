package projects

import (
	"context"
	"errors"
	"fmt"
	"strings"

	settingsmodels "github.com/kandev/kandev/internal/agent/settings/models"
	mcpprofile "github.com/kandev/kandev/internal/mcp/profile"
	"github.com/kandev/kandev/internal/task/models"
)

var (
	ErrDelegationUnavailable = errors.New("enforced delegation is unavailable")
	ErrCoordinatorBusy       = errors.New("coordinator must be idle before changing delegation mode")
)

type projectDelegationPolicy interface {
	EnforcedEligibility(context.Context, *Project, *settingsmodels.AgentProfile) (bool, string)
}

// projectCoordinatorModeSwitcher stops the coordinator process and invalidates
// its native resume identity before a delegation mode change commits.
type projectCoordinatorModeSwitcher interface {
	FenceCoordinatorSessions(context.Context, string) (func(), error)
	PrepareCoordinatorModeChange(context.Context, string) error
	CoordinatorBusyOrPending(context.Context, string) (bool, error)
}

func (s *Service) SetDelegationPolicy(policy projectDelegationPolicy) {
	s.delegationPolicy = policy
}

func (s *Service) SetCoordinatorModeSwitcher(switcher projectCoordinatorModeSwitcher) {
	s.modeSwitcher = switcher
}

func (s *Service) delegationEligibility(ctx context.Context, project *Project) (bool, string) {
	if project == nil {
		return false, "project is unavailable"
	}
	if s.profiles == nil {
		return false, "coordinator profile is unavailable"
	}
	profile, err := s.profiles.GetAgentProfile(ctx, project.CoordinatorProfileID)
	if err != nil || profile == nil || !profile.Enabled || profile.DeletedAt != nil {
		return false, "coordinator profile is unavailable"
	}
	if s.delegationPolicy == nil {
		return false, "enforced delegation is not verified for this coordinator profile"
	}
	eligible, reason := s.delegationPolicy.EnforcedEligibility(ctx, project, profile)
	if eligible {
		return true, ""
	}
	if strings.TrimSpace(reason) == "" {
		reason = "enforced delegation is not available for the coordinator profile"
	}
	return false, reason
}

func (s *Service) coordinatorBusyOrPending(ctx context.Context, coordinatorTaskID string) (bool, error) {
	if s.modeSwitcher != nil {
		return s.modeSwitcher.CoordinatorBusyOrPending(ctx, coordinatorTaskID)
	}
	if reader, ok := s.tasks.(projectSessionReader); ok {
		if busy, err := s.coordinatorHasActiveSession(ctx, coordinatorTaskID, reader); busy || err != nil {
			return busy, err
		}
	}
	if checker, ok := s.tasks.(projectPendingInputChecker); ok {
		return checker.ProjectWorkerHasPendingInput(ctx, coordinatorTaskID)
	}
	return false, nil
}

func (s *Service) validateDelegationModeForCreate(ctx context.Context, project *Project, requested string) (string, error) {
	mode, ok := normalizeDelegationMode(requested)
	if !ok {
		return "", fmt.Errorf("%w: delegation_mode must be advisory or enforced", ErrInvalidProject)
	}
	if mode == DelegationModeEnforced {
		eligible, reason := s.delegationEligibility(ctx, project)
		if !eligible {
			return "", fmt.Errorf("%w: %s", ErrDelegationUnavailable, reason)
		}
	}
	return mode, nil
}

func (s *Service) applyDelegationModeUpdate(ctx context.Context, project *Project, requested *string) error {
	if requested == nil {
		return nil
	}
	mode, ok := normalizeDelegationMode(*requested)
	if !ok {
		return fmt.Errorf("%w: delegation_mode must be advisory or enforced", ErrInvalidProject)
	}
	current := normalizedDelegationMode(project.DelegationMode)
	if mode == current {
		return nil
	}
	if mode == DelegationModeEnforced {
		eligible, reason := s.delegationEligibility(ctx, project)
		if !eligible {
			return fmt.Errorf("%w: %s", ErrDelegationUnavailable, reason)
		}
	}
	busy, err := s.coordinatorBusyOrPending(ctx, project.MainTaskID)
	if err != nil {
		return err
	}
	if busy {
		return ErrCoordinatorBusy
	}
	if s.modeSwitcher != nil {
		if err := s.modeSwitcher.PrepareCoordinatorModeChange(ctx, project.MainTaskID); err != nil {
			return fmt.Errorf("prepare coordinator mode change: %w", err)
		}
	}
	project.DelegationMode = mode
	return nil
}

// DelegationPolicyForTask returns the backend-owned enforced coordinator
// policy for a launch request, or nil for advisory/worker launches. A project
// whose enforced route is no longer verified fails closed.
func (s *Service) DelegationPolicyForTask(
	ctx context.Context,
	workspaceID, projectID, tier string,
) (*mcpprofile.ProjectDelegationPolicy, error) {
	if tier != models.AgentProjectTierCoordinator || strings.TrimSpace(projectID) == "" {
		return nil, nil
	}
	if err := s.requireEnabled(); err != nil {
		return nil, err
	}
	project, err := s.store.Get(ctx, workspaceID, projectID)
	if err != nil {
		return nil, err
	}
	if normalizedDelegationMode(project.DelegationMode) != DelegationModeEnforced {
		return nil, nil
	}
	eligible, reason := s.delegationEligibility(ctx, project)
	if !eligible {
		if strings.TrimSpace(reason) == "" {
			reason = "enforced delegation is not verified for this coordinator profile"
		}
		return nil, fmt.Errorf("%w: %s", ErrDelegationUnavailable, reason)
	}
	policy := &mcpprofile.ProjectDelegationPolicy{
		Enforced: true, AllowedTools: mcpprofile.ProjectCoordinatorToolNames(),
	}
	if err := policy.Validate(); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrDelegationUnavailable, err)
	}
	return policy, nil
}

func (s *Service) coordinatorEnforcementGuard(ctx context.Context, task *models.Task, project *Project) error {
	if task == nil || project == nil || task.AgentProjectTier != models.AgentProjectTierCoordinator {
		return nil
	}
	if normalizedDelegationMode(project.DelegationMode) != DelegationModeEnforced {
		return nil
	}
	eligible, reason := s.delegationEligibility(ctx, project)
	if !eligible {
		return fmt.Errorf("%w: %s", ErrDelegationUnavailable, reason)
	}
	return nil
}

// EnforcedDelegationActive reports whether a verified enforced coordinator
// launch policy applies to this task.
func (s *Service) EnforcedDelegationActive(ctx context.Context, task *models.Task) (bool, error) {
	if task == nil || task.AgentProjectID == "" || task.AgentProjectTier != models.AgentProjectTierCoordinator {
		return false, nil
	}
	project, err := s.store.Get(ctx, task.WorkspaceID, task.AgentProjectID)
	if err != nil {
		return false, err
	}
	if normalizedDelegationMode(project.DelegationMode) != DelegationModeEnforced {
		return false, nil
	}
	eligible, reason := s.delegationEligibility(ctx, project)
	if !eligible {
		return false, fmt.Errorf("%w: %s", ErrDelegationUnavailable, reason)
	}
	return true, nil
}

func (s *Service) coordinatorHasActiveSession(ctx context.Context, coordinatorTaskID string, reader projectSessionReader) (bool, error) {
	sessions, err := reader.ListTaskSessions(ctx, coordinatorTaskID)
	if err != nil {
		return false, err
	}
	turnReader, hasTurns := s.tasks.(projectTurnReader)
	for _, session := range sessions {
		if session == nil {
			continue
		}
		if session.State == models.TaskSessionStateStarting || session.State == models.TaskSessionStateRunning {
			return true, nil
		}
		if hasTurns {
			turn, err := turnReader.GetActiveTurn(ctx, session.ID)
			if err != nil {
				return false, err
			}
			if turn != nil && turn.ID != "" {
				return true, nil
			}
		}
	}
	return false, nil
}
