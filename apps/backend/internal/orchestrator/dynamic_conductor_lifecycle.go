package orchestrator

import (
	"context"
	"sync"

	dynamicruntime "github.com/kandev/kandev/internal/agent/runtime/dynamic"
	"github.com/kandev/kandev/internal/orchestrator/executor"
)

type dynamicConductorLifecycleSubscription struct {
	once   sync.Once
	cancel func()
}

func (s *dynamicConductorLifecycleSubscription) Close() error {
	if s != nil {
		s.once.Do(func() {
			if s.cancel != nil {
				s.cancel()
			}
		})
	}
	return nil
}

// SubscribeLifecycle connects a dynamic session's conductor to the executor's
// process lifecycle notifications. The conductor owns closing this
// subscription across fallback, stop, and conductor shutdown.
func (d *dynamicTaskDownstream) SubscribeLifecycle(
	ctx context.Context,
	sessionID string,
	handler func(context.Context, dynamicruntime.LifecycleEvent),
) (dynamicruntime.LifecycleSubscription, error) {
	if d == nil || d.service == nil || d.service.executor == nil || sessionID == "" {
		return nil, nil
	}
	cancel := d.service.executor.SubscribeAgentProcessLifecycle(func(eventCtx context.Context, event executor.AgentProcessLifecycleEvent) {
		if event.SessionID != sessionID {
			return
		}
		kind := dynamicruntime.LifecycleEventKind("")
		switch event.Kind {
		case executor.AgentProcessStarted:
			kind = dynamicruntime.LifecycleProcessStarted
		case executor.AgentProcessStartFailed:
			kind = dynamicruntime.LifecycleProcessStartFailed
		default:
			return
		}
		handler(eventCtx, dynamicruntime.LifecycleEvent{
			SessionID: sessionID, ExecutionID: event.ExecutionID,
			Kind: kind, Reason: "agent_process_start_failed",
		})
	})
	return &dynamicConductorLifecycleSubscription{cancel: cancel}, nil
}

// handleConductorLifecycleEvent projects route transitions already committed
// by the conductor into the task-session row and route events.
func (s *Service) handleConductorLifecycleEvent(ctx context.Context, event dynamicruntime.LifecycleEvent) {
	switch event.Kind {
	case dynamicruntime.LifecycleProcessStarted:
		s.projectDynamicRouteActive(ctx, event.SessionID, event.Generation)
	case dynamicruntime.LifecycleProcessStartFailed:
		session, changed := s.projectDynamicRouteActionRequired(
			ctx, event.SessionID, event.Generation, event.Reason,
		)
		if session == nil || !changed {
			return
		}
		updatedAt := session.UpdatedAt
		s.publishTaskSessionStateChanged(
			ctx, session.TaskID, session.ID, session.State, session.State,
			session.ErrorMessage, &updatedAt, session,
		)
	}
}
