package dynamic

import (
	"context"
	"errors"
)

type LifecycleEventKind string

const (
	LifecycleProcessStarted     LifecycleEventKind = "process_started"
	LifecycleProcessStartFailed LifecycleEventKind = "process_start_failed"
)

// LifecycleEvent is a provider-neutral downstream lifecycle signal delivered
// to the conductor. Only events matching the active execution and generation
// reach route-state transitions.
type LifecycleEvent struct {
	SessionID   string
	ExecutionID string
	Generation  int64
	Kind        LifecycleEventKind
	Reason      string
}

type LifecycleSubscription interface {
	Close() error
}

type DownstreamLifecycleSource interface {
	SubscribeLifecycle(
		ctx context.Context,
		sessionID string,
		handler func(context.Context, LifecycleEvent),
	) (LifecycleSubscription, error)
}

type LifecycleObserver func(context.Context, LifecycleEvent)

type lifecycleSubscriptionRecord struct {
	subscription LifecycleSubscription
	generation   int64
	executionID  string
}

func (c *Conductor) subscribeLifecycle(
	ctx context.Context,
	sessionID string,
	generation int64,
	execution DownstreamExecution,
) {
	source, ok := c.downstream.(DownstreamLifecycleSource)
	if !ok {
		return
	}
	subscription, err := source.SubscribeLifecycle(ctx, sessionID, func(eventCtx context.Context, event LifecycleEvent) {
		c.handleLifecycleSubscriptionEvent(eventCtx, sessionID, event)
	})
	if err != nil || subscription == nil {
		return
	}
	c.mu.Lock()
	current, stillActive := c.active[sessionID]
	if !stillActive || current.execution.ID != execution.ID || current.generation != generation {
		c.mu.Unlock()
		_ = subscription.Close()
		return
	}
	if previous := c.subscriptions[sessionID]; previous.subscription != nil {
		previous = c.subscriptions[sessionID]
		delete(c.subscriptions, sessionID)
		c.mu.Unlock()
		_ = previous.subscription.Close()
		c.mu.Lock()
		if current, stillActive := c.active[sessionID]; !stillActive ||
			current.execution.ID != execution.ID || current.generation != generation {
			c.mu.Unlock()
			_ = subscription.Close()
			return
		}
	}
	c.subscriptions[sessionID] = lifecycleSubscriptionRecord{
		subscription: subscription, generation: generation, executionID: execution.ID,
	}
	c.mu.Unlock()
}

func (c *Conductor) handleLifecycleSubscriptionEvent(
	ctx context.Context,
	sessionID string,
	event LifecycleEvent,
) {
	c.mu.Lock()
	active, ok := c.active[sessionID]
	c.mu.Unlock()
	if !ok || event.ExecutionID != active.execution.ID || active.generation != event.Generation &&
		event.Generation != 0 {
		return
	}
	switch event.Kind {
	case LifecycleProcessStarted:
		_ = c.NotifyProcessStarted(ctx, sessionID, event.ExecutionID, active.generation)
	case LifecycleProcessStartFailed:
		_ = c.NotifyProcessStartFailed(ctx, sessionID, event.ExecutionID, active.generation, event.Reason)
	}
}

func (c *Conductor) closeLifecycleSubscription(sessionID, executionID string, generation int64) {
	c.mu.Lock()
	record, ok := c.subscriptions[sessionID]
	if ok && (executionID == "" || record.executionID == executionID) &&
		(generation == 0 || record.generation == generation) {
		delete(c.subscriptions, sessionID)
	} else {
		ok = false
	}
	c.mu.Unlock()
	if ok && record.subscription != nil {
		_ = record.subscription.Close()
	}
}

// ActivateRoute commits a generation-fenced starting -> active transition and
// notifies the projection observer. Missing or stale routes are a no-op.
func (c *Conductor) ActivateRoute(ctx context.Context, sessionID string, generation int64) error {
	if sessionID == "" || generation <= 0 {
		return nil
	}
	if c.engine != nil {
		state, ok, err := c.engine.LoadState(ctx, sessionID)
		if err != nil {
			return err
		}
		if ok && state.Generation != generation {
			return nil
		}
		if err := c.engine.MarkActive(ctx, sessionID, generation); err != nil &&
			!errors.Is(err, ErrRouteStateNotFound) && !errors.Is(err, ErrStaleGeneration) {
			return err
		}
	}
	c.emitLifecycle(ctx, LifecycleEvent{
		SessionID: sessionID, Generation: generation, Kind: LifecycleProcessStarted,
	})
	return nil
}

// NotifyProcessStarted completes a claimed route after the concrete process
// starts. It fences the event against active ownership and durable route state,
// transitions the route to active, and then notifies the projection observer.
func (c *Conductor) NotifyProcessStarted(
	ctx context.Context,
	sessionID, executionID string,
	generation int64,
) error {
	if sessionID == "" || executionID == "" {
		return nil
	}
	generation, err := c.fenceLifecycleGeneration(sessionID, executionID, generation)
	if err != nil || generation <= 0 {
		return err
	}
	if c.engine != nil {
		if err := c.notifyRouteStarted(ctx, sessionID, generation); err != nil {
			return err
		}
	}
	c.emitLifecycle(ctx, LifecycleEvent{
		SessionID: sessionID, ExecutionID: executionID,
		Generation: generation, Kind: LifecycleProcessStarted,
	})
	return nil
}

// NotifyProcessStartFailed marks an unconfirmed launch action_required and
// notifies the projection observer only when the route actually transitions.
func (c *Conductor) NotifyProcessStartFailed(
	ctx context.Context,
	sessionID, executionID string,
	generation int64,
	reason string,
) error {
	if sessionID == "" || executionID == "" {
		return nil
	}
	generation, err := c.fenceLifecycleGeneration(sessionID, executionID, generation)
	if err != nil || generation <= 0 {
		return err
	}
	if reason == "" {
		reason = "agent_process_start_failed"
	}
	if c.engine != nil {
		transitioned, err := c.markLifecycleRouteActionRequired(ctx, sessionID, generation, reason)
		if err != nil || !transitioned {
			return err
		}
	}
	c.emitLifecycle(ctx, LifecycleEvent{
		SessionID: sessionID, ExecutionID: executionID,
		Generation: generation, Kind: LifecycleProcessStartFailed, Reason: reason,
	})
	return nil
}

func (c *Conductor) fenceLifecycleGeneration(sessionID, executionID string, generation int64) (int64, error) {
	c.mu.Lock()
	active, hasActive := c.active[sessionID]
	c.mu.Unlock()
	if !hasActive {
		return generation, nil
	}
	if active.execution.ID != "" && active.execution.ID != executionID {
		return 0, ErrStaleGeneration
	}
	if generation > 0 && active.generation > 0 && active.generation != generation {
		return 0, ErrStaleGeneration
	}
	if generation <= 0 {
		generation = active.generation
	}
	return generation, nil
}

func (c *Conductor) notifyRouteStarted(ctx context.Context, sessionID string, generation int64) error {
	state, ok, err := c.engine.LoadState(ctx, sessionID)
	if err != nil {
		return err
	}
	if ok && state.Generation != generation {
		return ErrStaleGeneration
	}
	return c.markLifecycleRouteActive(ctx, sessionID, generation)
}

func (c *Conductor) markLifecycleRouteActive(ctx context.Context, sessionID string, generation int64) error {
	err := c.engine.MarkActive(ctx, sessionID, generation)
	if errors.Is(err, ErrRouteStateNotFound) {
		return nil
	}
	return err
}

func (c *Conductor) markLifecycleRouteActionRequired(
	ctx context.Context, sessionID string, generation int64, reason string,
) (bool, error) {
	decision, err := c.engine.MarkActionRequired(ctx, sessionID, generation, reason)
	if errors.Is(err, ErrRouteStateNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return decision.Status == "action_required", nil
}

func (c *Conductor) emitLifecycle(ctx context.Context, event LifecycleEvent) {
	if c.lifecycleObserver != nil {
		c.lifecycleObserver(ctx, event)
	}
}
