package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	settingsmodels "github.com/kdlbs/kandev/apps/backend/internal/agent/settings/models"
	taskmodels "github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

// ErrInvalidExternalLaunchProfile reports a launch profile that cannot run on
// the workspace's effective executor. The external create handler rejects it
// before any task row is allocated.
var ErrInvalidExternalLaunchProfile = errors.New("invalid external launch profile")

// SetAgentProfileValidation installs the profile reader and executor
// compatibility validator used by external launch admission. Backend
// composition wires the same dependencies through Repos; this setter supports
// focused fixtures that start from a prebuilt service.
func (s *Service) SetAgentProfileValidation(reader AgentProfileReader, validator AgentProfileExecutorValidator) {
	s.agentProfiles = reader
	s.agentProfileExecutorValidator = validator
}

// ResolveExternalLaunchAdmission checks an explicit external-agent Kanban
// launch before task creation and returns the effective executor selection.
// The handler must pass the same selection into creation so admission and the
// launch use identical executor and profile settings. It performs no
// allocation.
func (s *Service) ResolveExternalLaunchAdmission(ctx context.Context, workspaceID, profileID string) (string, string, error) {
	profile, err := s.externalLaunchProfile(ctx, workspaceID, profileID)
	if err != nil {
		return "", "", err
	}
	if s.workspaces == nil || s.executors == nil || s.agentProfileExecutorValidator == nil {
		return "", "", fmt.Errorf("external launch admission is unavailable")
	}
	executor, executorProfile, err := s.externalLaunchExecutor(ctx, workspaceID)
	if err != nil {
		return "", "", err
	}
	executorCtx := taskmodels.WithExecutorWorkspace(ctx, workspaceID)
	if err := s.agentProfileExecutorValidator.ValidateAgentProfileForExecutor(executorCtx, profile, executor, executorProfile); err != nil {
		return "", "", fmt.Errorf("%w: %v", ErrInvalidExternalLaunchProfile, err)
	}
	if executor == nil {
		return "", "", nil
	}
	if executorProfile == nil {
		return executor.ID, "", nil
	}
	return executor.ID, executorProfile.ID, nil
}

func (s *Service) externalLaunchProfile(
	ctx context.Context, workspaceID, profileID string,
) (*settingsmodels.AgentProfile, error) {
	profileID = strings.TrimSpace(profileID)
	if profileID == "" {
		return nil, fmt.Errorf("%w: agent_profile_id is required", ErrInvalidExternalLaunchProfile)
	}
	if s.agentProfiles == nil {
		return nil, fmt.Errorf("%w: profile validation is unavailable", ErrInvalidExternalLaunchProfile)
	}
	profile, err := s.agentProfiles.GetAgentProfile(ctx, profileID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("%w: %q is unavailable", ErrInvalidExternalLaunchProfile, profileID)
		}
		return nil, fmt.Errorf("look up launch profile %q: %w", profileID, err)
	}
	if profile == nil || profile.DeletedAt != nil || !profile.Enabled {
		return nil, fmt.Errorf("%w: %q is unavailable", ErrInvalidExternalLaunchProfile, profileID)
	}
	if profile.WorkspaceID != "" && profile.WorkspaceID != workspaceID {
		return nil, fmt.Errorf("%w: %q is unavailable", ErrInvalidExternalLaunchProfile, profileID)
	}
	return profile, nil
}

func (s *Service) externalLaunchExecutor(
	ctx context.Context, workspaceID string,
) (*taskmodels.Executor, *taskmodels.ExecutorProfile, error) {
	workspace, err := s.workspaces.GetWorkspace(ctx, workspaceID)
	if err != nil {
		return nil, nil, err
	}
	executorID := taskmodels.ExecutorIDLocal
	if workspace != nil && workspace.DefaultExecutorID != nil && strings.TrimSpace(*workspace.DefaultExecutorID) != "" {
		executorID = strings.TrimSpace(*workspace.DefaultExecutorID)
	}
	executor, err := s.GetExecutor(ctx, executorID)
	if err != nil {
		return nil, nil, err
	}
	if executor == nil || executor.DeletedAt != nil || executor.Status == taskmodels.ExecutorStatusDisabled {
		return nil, nil, fmt.Errorf("%w: executor %q is unavailable", ErrInvalidExternalLaunchProfile, executorID)
	}
	// The external API has no executor-profile selector. Leave the profile
	// empty so launch admission and execution use the workspace's normal
	// selection instead of an arbitrary list-order profile.
	return executor, nil, nil
}
