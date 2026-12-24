package service

import (
	"context"
	"fmt"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/executors/spritelogin"
	"github.com/kandev/kandev/internal/task/models"
)

func validateSpriteHostSelection(ctx context.Context, t models.ExecutorType, config map[string]string, env []models.ProfileEnvVar) error {
	if config[spritelogin.Key] == "" {
		return nil
	}
	id, ok := authn.IdentityFromContext(ctx)
	if !ok || !id.Synthetic || !id.IsAdmin() || !spritelogin.ValidSpriteLogin(t, config, env) {
		return fmt.Errorf("%w: choose a single GitHub account on a single-user Sprite profile without another token", ErrInvalidExecutorConfig)
	}
	return nil
}
