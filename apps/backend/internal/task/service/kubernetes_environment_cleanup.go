package service

import (
	"context"
	"errors"
	"fmt"
	agentkubernetes "github.com/kdlbs/kandev/apps/backend/internal/agent/kubernetes"
	"strings"

	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

func (s *Service) teardownKubernetesEnvironment(ctx context.Context, env *models.TaskEnvironment) error {
	record, err := s.kubernetesInventory(ctx, env)
	if err != nil || record == nil {
		return err
	}
	destroyer, ok := s.envDestroyer.(interface {
		DestroyKubernetesEnvironment(context.Context, *models.TaskEnvironment) error
	})
	if !ok {
		return fmt.Errorf("kubernetes environment destroyer is unavailable")
	}
	return destroyer.DestroyKubernetesEnvironment(ctx, env)
}

func (s *Service) hasKubernetesEnvironmentInventory(ctx context.Context, executorID string) (bool, error) {
	store, ok := s.taskEnvironments.(interface {
		ListKubernetesEnvironments(context.Context) ([]*models.KubernetesEnvironment, error)
	})
	if !ok {
		return false, nil
	}
	records, err := store.ListKubernetesEnvironments(ctx)
	if err != nil {
		return false, err
	}
	for _, record := range records {
		if record == nil {
			continue
		}
		id, _ := record.Metadata[agentkubernetes.MetadataKeyResourceExecutorID].(string)
		if strings.TrimSpace(id) == "" || id == executorID {
			return true, nil
		}
	}
	return false, nil
}

func (s *Service) kubernetesInventory(ctx context.Context, env *models.TaskEnvironment) (*models.KubernetesEnvironment, error) {
	if env.ExecutorType != string(models.ExecutorTypeKubernetes) {
		return nil, nil
	}
	inventory, ok := s.taskEnvironments.(interface {
		GetKubernetesEnvironment(context.Context, string) (*models.KubernetesEnvironment, error)
	})
	if !ok {
		return nil, nil
	}
	record, err := inventory.GetKubernetesEnvironment(ctx, env.ID)
	if errors.Is(err, models.ErrKubernetesEnvironmentNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if record == nil || record.TaskID != env.TaskID || record.EnvironmentID != env.ID {
		return nil, models.ErrWorkspaceReuseUnsafe
	}
	return record, nil
}

func (s *Service) resetRetainedKubernetesSandbox(ctx context.Context, env *models.TaskEnvironment) (bool, error) {
	record, err := s.kubernetesInventory(ctx, env)
	if err != nil || record == nil {
		return false, err
	}
	if kind, _ := record.Metadata[agentkubernetes.MetadataKeySandboxRootKind].(string); kind == "" {
		return false, nil
	}
	resetter, ok := s.envDestroyer.(interface {
		ResetKubernetesSandbox(context.Context, *models.TaskEnvironment) error
	})
	if !ok {
		return true, errors.New("no Sandbox reset handler is available")
	}
	return true, resetter.ResetKubernetesSandbox(ctx, env)
}
