package plugins

import (
	"context"
	"errors"

	"go.uber.org/zap"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	agentsettings "github.com/kandev/kandev/internal/agent/settings/controller"
	agentsettingsmodels "github.com/kandev/kandev/internal/agent/settings/models"
	"github.com/kdlbs/kandev/pluginsdk"
)

func (h *pluginHost) AgentProfileModels() pluginsdk.AgentProfileModelWriter {
	if !h.capabilities.CanWrite(resourceAgentProfiles) {
		return deniedAgentProfileModelWriter{}
	}
	if h.agentProfiles == nil {
		return h.UnimplementedHostData.AgentProfileModels()
	}
	return agentProfileModelWriter{host: h}
}

type deniedAgentProfileModelWriter struct{}

func (deniedAgentProfileModelWriter) Replace(context.Context, pluginsdk.ReplaceProfileModelInput) (*pluginsdk.ReplaceProfileModelResult, error) {
	return nil, permissionDenied(apiWriteCapability(resourceAgentProfiles))
}

type agentProfileModelWriter struct{ host *pluginHost }

func (w agentProfileModelWriter) Replace(ctx context.Context, in pluginsdk.ReplaceProfileModelInput) (*pluginsdk.ReplaceProfileModelResult, error) {
	result, err := w.host.agentProfiles.ReplaceProfileModel(ctx, agentsettings.ReplaceProfileModelRequest{
		PluginID: w.host.pluginID, ProfileID: in.ProfileID,
		Field: agentsettingsmodels.ProfileModelField(in.Field), Expected: in.Expected, Model: in.Model,
	})
	if err != nil {
		return nil, w.host.replaceProfileModelStatus(err)
	}
	return &pluginsdk.ReplaceProfileModelResult{
		Outcome: pluginsdk.ProfileModelOutcome(result.Outcome), CurrentModel: result.CurrentModel,
	}, nil
}

// replaceProfileModelStatus maps a refusal to the code a plugin may act on and a
// fixed sentence for its user. Other errors can contain local details, so only
// the log receives them.
func (h *pluginHost) replaceProfileModelStatus(err error) error {
	switch {
	case errors.Is(err, agentsettings.ErrProfileModelRequest):
		return status.Error(codes.InvalidArgument, "A known model field, the expected model and the new model are required.")
	case errors.Is(err, agentsettings.ErrAgentProfileNotFound):
		return status.Error(codes.NotFound, "The agent profile was not found.")
	case errors.Is(err, agentsettings.ErrProfileModelNotReplaceable):
		return status.Error(codes.FailedPrecondition, "This profile's model cannot be replaced. It is dynamic, or uses a custom provider or Copilot Fusion.")
	case errors.Is(err, agentsettings.ErrProfileModelExactRule):
		return status.Error(codes.FailedPrecondition, "The profile's exact model rule does not allow this change.")
	case errors.Is(err, agentsettings.ErrProfileModelNotOffered):
		return status.Error(codes.FailedPrecondition, "The profile does not offer this model.")
	case errors.Is(err, agentsettings.ErrProfileModelsUnavailable):
		return status.Error(codes.Unavailable, "The profile's models cannot be checked now.")
	case errors.Is(err, agentsettings.ErrProfileChanged):
		return status.Error(codes.Unavailable, "The profile was saved during the check. Try again.")
	}
	if h.log != nil {
		h.log.Warn("plugin profile model replacement failed", zap.String("plugin_id", h.pluginID), zap.Error(err))
	}
	return status.Error(codes.Internal, "The profile model could not be replaced.")
}
