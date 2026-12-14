package orchestrator

import (
	"context"
	"errors"

	kubeexecutor "github.com/kdlbs/kandev/apps/backend/internal/agent/kubernetes"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

const autoResumeBlockedStoppedSandbox = "sandbox_explicit_activation_required"

func (s *Service) stoppedSandboxRequiresActivation(ctx context.Context, session *models.TaskSession) bool {
	kubernetes := string(models.ExecutorTypeKubernetes.Runtime())
	if session.TaskEnvironmentID == "" || (session.ExecutionRuntime != "" && session.ExecutionRuntime != kubernetes) {
		return false
	}
	switch session.State {
	case models.TaskSessionStateCancelled, models.TaskSessionStateCompleted, models.TaskSessionStateFailed:
	default:
		running, err := s.repo.GetExecutorRunningBySessionID(ctx, session.ID)
		if errors.Is(err, models.ErrExecutorRunningNotFound) {
			return false
		}
		if err == nil && (running == nil ||
			(running.IdleSuspensionState != models.ExecutorIdleSuspensionSuspended &&
				running.IdleSuspensionState != models.ExecutorIdleSuspensionAgentStopped)) {
			return false
		}
		// Unreadable provenance cannot authorize passive Sandbox activation.
	}
	reader, ok := s.repo.(interface {
		GetKubernetesEnvironment(context.Context, string) (*models.KubernetesEnvironment, error)
	})
	if !ok {
		return false
	}
	record, err := reader.GetKubernetesEnvironment(ctx, session.TaskEnvironmentID)
	if err != nil {
		return session.ExecutionRuntime == kubernetes && !errors.Is(err, models.ErrKubernetesEnvironmentNotFound)
	}
	if record == nil || record.TaskID != session.TaskID {
		return false
	}
	kind, _ := record.Metadata[kubeexecutor.MetadataKeySandboxRootKind].(string)
	return kind != ""
}
