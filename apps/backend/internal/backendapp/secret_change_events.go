package backendapp

import (
	"context"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/secrets"
)

// secretChangePublisher publishes events.SecretChanged on the event bus. A
// failed publish is logged and never fails the secret write.
func secretChangePublisher(eventBus bus.EventBus, log *logger.Logger) func(context.Context, secrets.ChangeEvent) {
	return func(ctx context.Context, change secrets.ChangeEvent) {
		if eventBus == nil {
			return
		}
		data := map[string]interface{}{
			"secret_id":     change.SecretID,
			"workspace_id":  change.WorkspaceID,
			"actor_user_id": change.ActorUserID,
			"personal":      change.Personal,
		}
		if err := eventBus.Publish(ctx, events.SecretChanged, bus.NewEvent(events.SecretChanged, "secrets", data)); err != nil {
			log.Warn("failed to publish secret change", zap.String("secret_id", change.SecretID), zap.Error(err))
		}
	}
}
