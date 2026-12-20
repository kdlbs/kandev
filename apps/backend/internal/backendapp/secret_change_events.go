package backendapp

import (
	"context"
	"errors"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/secrets"
)

// secretChangePublisher publishes events.SecretChanged on the event bus. A
// failed publish is logged with only a safe operation and category and never
// fails the secret write.
func secretChangePublisher(eventBus bus.EventBus, log *logger.Logger) func(context.Context, secrets.ChangeEvent) {
	return func(ctx context.Context, change secrets.ChangeEvent) {
		if eventBus == nil {
			return
		}
		data := map[string]interface{}{}
		if change.WorkspaceID != "" {
			data["workspace_id"] = change.WorkspaceID
		}
		if change.ActorUserID != "" {
			data["actor_user_id"] = change.ActorUserID
		}
		if change.Personal {
			data["personal"] = true
		}
		if err := eventBus.Publish(ctx, events.SecretChanged, bus.NewEvent(events.SecretChanged, "secrets", data)); err != nil {
			if log != nil {
				log.Warn("failed to publish secret change",
					zap.String("operation", "publish"),
					zap.String("failure", secretChangeFailureCategory(err)))
			}
		}
	}
}

func secretChangeFailureCategory(err error) string {
	switch {
	case errors.Is(err, context.Canceled):
		return "canceled"
	case errors.Is(err, context.DeadlineExceeded):
		return "deadline_exceeded"
	default:
		return "publish_failed"
	}
}
