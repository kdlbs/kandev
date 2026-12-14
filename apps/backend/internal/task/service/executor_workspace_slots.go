package service

import (
	"fmt"
	"strings"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/profileenv"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

func prepareExecutorProfileEnv(in, previous []models.ProfileEnvVar, executorType models.ExecutorType, removedSlotIDs ...string) ([]models.ProfileEnvVar, error) {
	for i, entry := range in {
		workspace := entry.WorkspaceSecretSlotID != "" || (entry.WorkspaceProvided != nil && *entry.WorkspaceProvided)
		if workspace && strings.EqualFold(strings.TrimSpace(entry.Key), spritesTokenEnvKey) {
			return nil, fmt.Errorf("%w: profile env_vars[%d] provisioning token cannot use a workspace source", ErrInvalidExecutorConfig, i)
		}
	}
	if executorType == models.ExecutorTypeSprites {
		in = mergeSpritesTokenEnvVars(previous, in)
	}
	prepared, err := profileenv.PrepareSlots(in, previous, removedSlotIDs...)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidExecutorConfig, err)
	}
	return prepared, nil
}
