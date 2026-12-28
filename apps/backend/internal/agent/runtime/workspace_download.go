package runtime

import (
	"context"
	"errors"

	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	agentctltypes "github.com/kandev/kandev/internal/agentctl/types"
)

// ErrWorkspaceNotReady reports that no runtime can serve the session's files.
var ErrWorkspaceNotReady = errors.New("workspace not ready")

// OpenWorkspaceDownload starts a download of one workspace file. The runtime is
// protected from idle suspension until the returned function is called. The
// agentctl client lease ends once response headers arrive, so a paused browser
// never blocks client replacement or terminal stop.
func OpenWorkspaceDownload(
	ctx context.Context,
	lookup lifecycle.WorkspaceExecutionLookup,
	sessionID string,
	request agentctltypes.WorkspaceDownloadRequest,
) (*agentctltypes.WorkspaceDownload, func(), error) {
	execution, endDownload, err := lifecycle.BeginWorkspaceDownload(ctx, lookup, sessionID)
	if err != nil {
		return nil, nil, errors.Join(ErrWorkspaceNotReady, err)
	}
	client, release := execution.AcquireAgentCtlClient()
	defer release()
	if client == nil {
		endDownload()
		return nil, nil, ErrWorkspaceNotReady
	}
	download, err := client.OpenWorkspaceFileDownload(ctx, request)
	if err != nil {
		endDownload()
		return nil, nil, err
	}
	return download, endDownload, nil
}
