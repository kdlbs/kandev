package backendapp

import (
	"context"

	"github.com/kdlbs/kandev/apps/backend/internal/common/logger"
	"github.com/kdlbs/kandev/apps/backend/internal/task/conversationsearch"
)

func startConversationSearch(ctx context.Context, repository any, log *logger.Logger, register func(func() error)) {
	if store, ok := repository.(conversationsearch.Store); ok {
		stop := conversationsearch.Start(ctx, store, log)
		register(func() error { stop(); return nil })
	}
}
