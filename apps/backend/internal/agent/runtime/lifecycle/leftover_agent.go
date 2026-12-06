package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.uber.org/zap"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
)

// errLeftoverAgentStopFailed reports that an agent process left behind by an
// earlier execution is still running in the agentctl instance and could not be
// stopped, so a new agent cannot be configured there. The text is user-facing.
var errLeftoverAgentStopFailed = errors.New(
	"a previous agent process is still running in this environment and could not be stopped; " +
		"stop it from the environment and resume again")

const leftoverAgentStopTimeout = 30 * time.Second

var (
	// leftoverAgentExitTimeout bounds the wait for the stopped process to exit.
	leftoverAgentExitTimeout = 15 * time.Second
	// leftoverAgentPollInterval paces the wait for the stopped process to exit.
	leftoverAgentPollInterval = 250 * time.Millisecond
)

// stopLeftoverAgent stops the agent process an earlier execution left running
// in this execution's agentctl instance and waits until agentctl reports it has
// exited. It is called only after agentctl refused to configure because the
// agent was still running, and is never retried by the caller. When ctx ends
// first, ctx's error is returned so a cancelled launch is not reported as a
// process that could not be stopped.
func (m *Manager) stopLeftoverAgent(ctx context.Context, execution *AgentExecution, client *agentctl.Client) error {
	fields := []zap.Field{zap.String("execution_id", execution.ID), zap.String("session_id", execution.SessionID)}
	m.logger.Warn("agentctl still has a running agent from a previous execution; stopping it before start", fields...)

	stopCtx, cancel := context.WithTimeout(ctx, leftoverAgentStopTimeout)
	defer cancel()
	if err := client.Stop(stopCtx); err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		m.logger.Error("failed to stop leftover agent", append(fields, zap.Error(err))...)
		return fmt.Errorf("%w: %v", errLeftoverAgentStopFailed, err)
	}

	deadline := time.Now().Add(leftoverAgentExitTimeout)
	for {
		statusCtx, statusCancel := context.WithTimeout(ctx, 5*time.Second)
		status, err := client.GetStatus(statusCtx)
		statusCancel()
		if err == nil && !status.IsAgentRunning() {
			m.logger.Info("leftover agent stopped", fields...)
			return nil
		}
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		if time.Now().After(deadline) {
			if err == nil {
				err = errors.New("agent still running after stop")
			}
			m.logger.Error("leftover agent did not exit", append(fields, zap.Error(err))...)
			return fmt.Errorf("%w: %v", errLeftoverAgentStopFailed, err)
		}
		select {
		case <-time.After(leftoverAgentPollInterval):
		case <-ctx.Done():
		}
	}
}
