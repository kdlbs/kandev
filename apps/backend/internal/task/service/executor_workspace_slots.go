package service

import (
	"fmt"
	"strings"

	"github.com/kandev/kandev/internal/agent/profileenv"
	"github.com/kandev/kandev/internal/task/models"
)

func prepareExecutorProfileEnv(in, previous []models.ProfileEnvVar, executorType models.ExecutorType) ([]models.ProfileEnvVar, error) {
	for i, entry := range in {
		workspace := entry.WorkspaceSecretSlotID != "" || (entry.WorkspaceProvided != nil && *entry.WorkspaceProvided)
		if workspace && strings.EqualFold(strings.TrimSpace(entry.Key), spritesTokenEnvKey) {
			return nil, fmt.Errorf("profile env_vars[%d] provisioning token cannot use a workspace source", i)
		}
	}
	if executorType == models.ExecutorTypeSprites {
		in = mergeSpritesTokenEnvVars(previous, in)
	}
	return profileenv.PrepareSlots(in, previous)
}
