package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.uber.org/zap"

	agentctl "github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/agentctl"
)

// errLeftoverAgentStopFailed reports that an agent process left behind by an
// earlier execution is still running in the agentctl instance and could not be
// stopped, so a new agent cannot be configured there. The text is user-facing.
var errLeftoverAgentStopFailed = errors.New(
	"a previous agent process is still running in this environment and could not be stopped; " +
		"stop it from the environment and resume again")

var errLeftoverAgentStartupSuperseded = errors.New("leftover agent stop was superseded by a newer startup")

const leftoverAgentStopTimeout = 30 * time.Second

var (
	// leftoverAgentExitTimeout bounds the wait for the stopped process to exit.
	leftoverAgentExitTimeout = 15 * time.Second
	// leftoverAgentPollInterval paces the wait for the stopped process to exit.
	leftoverAgentPollInterval = 250 * time.Millisecond
)

// stopLeftoverAgent closes the old updates socket, stops only its agent process,
// and waits until agentctl reports that process has exited. Workspace tools stay
// active. It is called only after configure refused because an agent was still
// running, and is never retried by the caller.
func (m *Manager) stopLeftoverAgent(
	ctx context.Context,
	execution *AgentExecution,
	client *agentctl.Client,
	startupGeneration uint64,
) error {
	fields := []zap.Field{zap.String("execution_id", execution.ID), zap.String("session_id", execution.SessionID)}
	m.logger.Warn("agentctl still has a running agent from a previous execution; stopping it before start", fields...)
	execution.startupLifecycleMu.Lock()
	if execution.startupAttemptGeneration != startupGeneration {
		execution.startupLifecycleMu.Unlock()
		return errLeftoverAgentStartupSuperseded
	}
	client.CloseUpdatesStream()
	execution.startupLifecycleMu.Unlock()

	stopCtx, cancel := context.WithTimeout(ctx, leftoverAgentStopTimeout)
	defer cancel()
	if err := client.StopAgentProcess(stopCtx); err != nil {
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
