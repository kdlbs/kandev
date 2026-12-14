package executor

import (
	"context"
	"errors"
	"fmt"

	"github.com/kdlbs/kandev/apps/backend/internal/executors/authmode"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/kdlbs/kandev/apps/backend/internal/task/repository/repoerrors"
)

// Reload environment sources independently of the immutable workload snapshot.
// Secret references remain unresolved until lifecycle's launch checkpoint.
func (e *Executor) restoreKubernetesProfileEnvironment(
	ctx context.Context, config *executorConfig, recorded map[string]interface{},
) error {
	if config.Metadata != nil {
		config.Metadata[profileKeyRemoteAuthSecrets] = ""
		config.Metadata[profileKeyRemoteCredentials] = ""
	}
	profileID, _ := recorded["executor_profile_id"].(string)
	if profileID == "" {
		return nil
	}
	profile, err := e.repo.GetExecutorProfile(ctx, profileID)
	if errors.Is(err, repoerrors.ErrExecutorProfileNotFound) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("resume Kubernetes executor: load recorded profile environment: %w", err)
	}
	if profile == nil {
		return nil
	}
	if profile.ExecutorID != config.ExecutorID {
		return errors.New("resume Kubernetes executor: recorded profile belongs to a different executor")
	}
	if err := validateStoredExecutorProfileLaunchPolicy(profile.Config); err != nil {
		return fmt.Errorf("resume Kubernetes executor: recorded profile is not launchable: %w", err)
	}
	config.ProfileEnvVars = append([]models.ProfileEnvVar(nil), profile.EnvVars...)
	config.ProfileConfig = cloneStringMap(profile.Config)
	config.ProfileResolved = true
	mode, explicit, err := authmode.ResolveDetails(authmode.Input{
		ExecutorType: config.ExecutorType,
		Config:       profile.Config,
	})
	if err != nil {
		return fmt.Errorf("resume Kubernetes executor: recorded profile has an invalid agent authentication mode: %w", err)
	}
	config.AgentAuthMode = mode
	config.AgentAuthModeExplicit = explicit
	if config.Metadata != nil {
		config.Metadata[profileKeyRemoteAuthSecrets] = profile.Config[profileKeyRemoteAuthSecrets]
		config.Metadata[profileKeyRemoteCredentials] = profile.Config[profileKeyRemoteCredentials]
	}
	return nil
}
