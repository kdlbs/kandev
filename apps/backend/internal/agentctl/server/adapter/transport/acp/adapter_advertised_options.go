package acp

import (
	"context"

	"github.com/coder/acp-go-sdk"

	"github.com/kandev/kandev/internal/agentctl/sessionmodel"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

// legacyRequestConn sends a dialect's session/set_model request, with its
// metadata, in place of the bare fallback.
type legacyRequestConn struct {
	sessionmodel.SDKConn
	request acp.UnstableSetSessionModelRequest
}

func (c legacyRequestConn) UnstableSetSessionModel(
	ctx context.Context,
	_ acp.UnstableSetSessionModelRequest,
) (acp.UnstableSetSessionModelResponse, error) {
	return c.SDKConn.UnstableSetSessionModel(ctx, c.request)
}

// withoutAdvertised moves a session to the legacy option path after the agent
// reports that it has no session/set_config_option.
func withoutAdvertised(options []streams.ConfigOption) []streams.ConfigOption {
	out := cloneConfigOptions(options)
	for i := range out {
		out[i].Advertised = false
	}
	return out
}

func (a *Adapter) applyAdvertisedOption(
	ctx context.Context,
	request configOptionApplyRequest,
	rpc *dialectRPC,
) (streams.ConfigurationResult, error) {
	request.configID = rpc.advertisedID
	result, err := a.applyConfigOptionStandard(ctx, request)
	if err == nil {
		return result, nil
	}
	if !sessionmodel.IsMethodNotFound(err) || rpc.request.ModelId == "" {
		return result, rpc.formatError(err)
	}
	request.cachedConfig = withoutAdvertised(request.cachedConfig)
	legacy := *rpc
	legacy.advertisedID = ""
	return a.applyConfigOptionRPC(ctx, request, &legacy)
}
