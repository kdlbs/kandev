package executor

import (
	"context"
	"sync"
)

// AgentProcessLifecycleEvent is the provider-neutral process-start signal
// delivered to each subscribed owner after the executor's own bookkeeping.
type AgentProcessLifecycleEvent struct {
	Kind        string
	TaskID      string
	SessionID   string
	ExecutionID string
	Err         error
}

const (
	AgentProcessStarted     = "started"
	AgentProcessStartFailed = "start_failed"
)

// SubscribeAgentProcessLifecycle registers an additional process-start
// observer without replacing the orchestrator's primary callback. The returned
// cancel is idempotent.
func (e *Executor) SubscribeAgentProcessLifecycle(
	handler func(context.Context, AgentProcessLifecycleEvent),
) func() {
	if e == nil || handler == nil {
		return func() {}
	}
	e.agentProcessLifecycleMu.Lock()
	if e.agentProcessLifecycleSubs == nil {
		e.agentProcessLifecycleSubs = make(map[uint64]func(context.Context, AgentProcessLifecycleEvent))
	}
	e.nextAgentProcessLifecycleSubID++
	id := e.nextAgentProcessLifecycleSubID
	e.agentProcessLifecycleSubs[id] = handler
	e.agentProcessLifecycleMu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			e.agentProcessLifecycleMu.Lock()
			delete(e.agentProcessLifecycleSubs, id)
			e.agentProcessLifecycleMu.Unlock()
		})
	}
}

func (e *Executor) agentProcessLifecycleHandlers() []func(context.Context, AgentProcessLifecycleEvent) {
	e.agentProcessLifecycleMu.RLock()
	defer e.agentProcessLifecycleMu.RUnlock()
	if len(e.agentProcessLifecycleSubs) == 0 {
		return nil
	}
	handlers := make([]func(context.Context, AgentProcessLifecycleEvent), 0, len(e.agentProcessLifecycleSubs))
	for _, handler := range e.agentProcessLifecycleSubs {
		handlers = append(handlers, handler)
	}
	return handlers
}

func (e *Executor) notifyAgentProcessStarted(
	ctx context.Context, taskID, sessionID, agentExecutionID string,
) {
	if e.onAgentProcessStarted != nil {
		e.onAgentProcessStarted(ctx, taskID, sessionID, agentExecutionID)
	}
	for _, handler := range e.agentProcessLifecycleHandlers() {
		handler(ctx, AgentProcessLifecycleEvent{
			Kind: AgentProcessStarted, TaskID: taskID, SessionID: sessionID,
			ExecutionID: agentExecutionID,
		})
	}
}

func (e *Executor) notifyAgentProcessStartFailed(
	ctx context.Context, taskID, sessionID, agentExecutionID string, err error,
) {
	if e.onAgentProcessStartFailed != nil {
		e.onAgentProcessStartFailed(ctx, taskID, sessionID, agentExecutionID, err)
	}
	for _, handler := range e.agentProcessLifecycleHandlers() {
		handler(ctx, AgentProcessLifecycleEvent{
			Kind: AgentProcessStartFailed, TaskID: taskID, SessionID: sessionID,
			ExecutionID: agentExecutionID, Err: err,
		})
	}
}
