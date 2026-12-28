package lifecycle

import (
	"context"
	"errors"
	"sync"
	"time"
)

// idleSuspensionDownloadWait bounds how long a download waits for a running idle suspension.
const idleSuspensionDownloadWait = 30 * time.Second

// BeginWorkspaceDownload resolves the execution that serves sessionID's files
// and keeps idle suspension from stopping its runtime until the returned
// function is called. When a suspension has already started, it waits for the
// outcome and resolves the workspace again. It does not hold the agentctl
// client lease, so client replacement and terminal stop never wait for a download.
func BeginWorkspaceDownload(
	ctx context.Context, lookup WorkspaceExecutionLookup, sessionID string,
) (*AgentExecution, func(), error) {
	execution, err := ResolveWorkspaceExecutionForRead(ctx, lookup, sessionID)
	if err != nil {
		return nil, nil, err
	}
	end, err := execution.beginWorkspaceDownload()
	if !errors.Is(err, ErrIdleSuspensionInProgress) {
		return execution, end, err
	}
	if err := execution.waitForIdleSuspension(ctx); err != nil {
		return nil, nil, err
	}
	if execution, err = ResolveWorkspaceExecutionForRead(ctx, lookup, sessionID); err != nil {
		return nil, nil, err
	}
	end, err = execution.beginWorkspaceDownload()
	return execution, end, err
}

// beginWorkspaceDownload shares idleSuspensionMu with beginIdleSuspension, so a
// suspension either counts this download or has already refused it.
func (ae *AgentExecution) beginWorkspaceDownload() (func(), error) {
	ae.idleSuspensionMu.Lock()
	defer ae.idleSuspensionMu.Unlock()
	if ae.idleSuspensionInProgress.Load() || ae.idleSuspensionAgentStopped.Load() {
		return nil, ErrIdleSuspensionInProgress
	}
	ae.activeWorkspaceDownloads.Add(1)
	return sync.OnceFunc(func() { ae.activeWorkspaceDownloads.Add(-1) }), nil
}

// waitForIdleSuspension returns once the suspension holding the lifecycle lock is over.
func (ae *AgentExecution) waitForIdleSuspension(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, idleSuspensionDownloadWait)
	defer cancel()
	if err := ae.remoteInstanceLifecycleMu.LockContext(ctx); err != nil {
		return err
	}
	ae.remoteInstanceLifecycleMu.Unlock()
	return nil
}
