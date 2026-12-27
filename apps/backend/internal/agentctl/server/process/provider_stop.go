package process

import (
	"context"
	"errors"
	"time"

	"go.uber.org/zap"
)

func (m *Manager) stopWithWorkspace(ctx context.Context, workspace bool) error {
	m.stopInProgress.Add(1)
	defer m.stopInProgress.Add(-1)
	if err := m.passthrough.StopAll(ctx); err != nil {
		return err
	}
	defer m.closeOpenCodePlugin(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()

	// Stop intentionally serializes the full teardown under m.mu. The shutdown
	// path closes adapters, stdin, shell sessions, and process groups as one
	// lifecycle transition; concurrent readers may briefly block while process
	// group reaping finishes.

	// Stop trackers before the status guard: passthrough never calls Start() so the early return below would otherwise leak them.
	var comparisonStopErr error
	if workspace {
		m.stopWorkspaceTrackers()
		var drained bool
		comparisonStopErr, drained = m.stopComparisonTargetOperations(ctx)
		if drained {
			defer m.reopenComparisonTargetOperations()
		}
	}

	grace := m.processExitGrace(ctx)
	if !workspace {
		// Retirement must still reap the group and persist its receipt before the request expires.
		grace = min(grace, processDefaultExitGrace)
	}
	return m.stopAgentProcessLocked(ctx, comparisonStopErr, workspace, grace)
}

func (m *Manager) stopAgentProcessLocked(ctx context.Context, comparisonStopErr error, workspace bool, grace time.Duration) error {
	status := m.Status()
	if status == StatusStopped || status == StatusStopping {
		m.logger.Info("Stop called but already stopped/stopping",
			zap.String("status", string(status)),
			zap.Int("pid", m.agentPID()))
		if status == StatusStopped {
			return m.finishStoppedProvider(ctx, workspace, comparisonStopErr)
		}
		return nil
	}

	m.logger.Info("stopping agent process - START",
		zap.Int("pid", m.agentPID()),
		zap.String("protocol", m.agentProtocol()))
	m.logger.Debug("agent process stop requested",
		zap.Int("pid", m.agentPID()),
		zap.String("protocol", m.agentProtocol()))
	m.status.Store(StatusStopping)
	if stopping := m.shutdownIntent.Load(); stopping != nil {
		stopping.Store(true)
	}

	auxiliaryStopErr := errors.Join(comparisonStopErr, m.stopWorkspaceProcessesIfRequested(ctx, workspace))
	m.captureTurnProcessGroupsBeforeStopLocked()
	m.captureOpenCodeServers()
	m.closeAdapterAndStdin()
	m.killProcessGroupIfRequired()
	mainStopErr := m.waitForProcessExitWithGrace(ctx, grace)
	serverErr := m.reapOpenCodeServers(ctx)

	m.status.Store(StatusStopped)
	m.logger.Info("stopping agent process - COMPLETE")
	if stopErr := errors.Join(auxiliaryStopErr, mainStopErr, serverErr); stopErr != nil {
		m.mainReapPending.Store(mainStopErr != nil)
		return stopErr
	}
	m.mainReapPending.Store(false)
	return nil
}

func (m *Manager) finishStoppedProvider(ctx context.Context, workspace bool, comparisonStopErr error) error {
	// The agent process reaches StatusStopped on its own whenever the
	// child exits without an explicit Stop (waitForExit stores it). The
	// adapter and stopCh were never torn down in that case, so do it
	// here — otherwise the adapter's update worker and forwardUpdates
	// stay alive for the lifetime of the manager. The call is a no-op
	// after a normal stop, in which case behaviour is unchanged.
	tornDown := m.closeAdapterAndStdin()
	stopErr := errors.Join(comparisonStopErr, m.reapOpenCodeServers(ctx))
	if err := m.stopWorkspaceProcessesIfRequested(ctx, workspace); err != nil {
		return errors.Join(stopErr, err)
	}
	switch {
	case m.mainReapPending.Load():
		if err := m.waitForProcessExit(ctx); err != nil {
			return errors.Join(stopErr, err)
		}
		m.mainReapPending.Store(false)
	case tornDown:
		m.drainAfterLateTeardown(ctx)
	}
	return stopErr
}

func (m *Manager) providerCleanupPending() bool {
	return m.mainReapPending.Load() || m.openCodeServers.Load() != nil
}

// ProviderTerminationConfirmed requires all owned provider processes to exit.
func (m *Manager) ProviderTerminationConfirmed() bool {
	return m.Status() == StatusStopped && !m.providerCleanupPending() && m.AgentProcessIdentity() == nil
}
