package pluginsdk

import (
	"context"

	pluginv1 "github.com/kdlbs/kandev/pluginsdk/proto/kandev/plugin/v1"
)

// AgentProfileModelHost is an optional Host extension. It is kept separate
// from Host so existing host implementations remain source-compatible.
type AgentProfileModelHost interface {
	AgentProfileModels() AgentProfileModelWriter
}

// AgentProfileModelWriter changes the saved models of instance-wide agent
// profiles. It requires api_write:agent_profiles.
type AgentProfileModelWriter interface {
	// Replace saves in.Model only while the field still holds in.Expected and
	// the profile itself offers in.Model. A repeated call reports
	// ProfileModelUnchanged, so it is safe to retry.
	Replace(ctx context.Context, in ReplaceProfileModelInput) (*ReplaceProfileModelResult, error)
}

// AgentProfileModels returns the optional agent-profile model writer.
func AgentProfileModels(host Host) (AgentProfileModelWriter, bool) {
	provider, ok := host.(AgentProfileModelHost)
	if !ok {
		return nil, false
	}
	return provider.AgentProfileModels(), true
}

// ProfileModelField selects the profile setting to replace.
type ProfileModelField string

const (
	// ProfileModelStart is the model of a new session.
	ProfileModelStart ProfileModelField = "start"
	// ProfileModelFallback is the model a session switches to when the start
	// model is unavailable.
	ProfileModelFallback ProfileModelField = "fallback"
)

// ProfileModelOutcome reports what Replace did.
type ProfileModelOutcome string

const (
	// ProfileModelReplaced means the new model was saved.
	ProfileModelReplaced ProfileModelOutcome = "replaced"
	// ProfileModelUnchanged means the field already held the new model.
	ProfileModelUnchanged ProfileModelOutcome = "unchanged"
	// ProfileModelConflict means the field held neither the expected nor the
	// new model. Nothing was saved.
	ProfileModelConflict ProfileModelOutcome = "conflict"
)

// ReplaceProfileModelInput is one conditional model change.
type ReplaceProfileModelInput struct {
	ProfileID string
	Field     ProfileModelField
	Expected  string
	Model     string
}

// ReplaceProfileModelResult holds the outcome and the value that is saved after
// the call.
type ReplaceProfileModelResult struct {
	Outcome      ProfileModelOutcome
	CurrentModel string
}

func (h *grpcHostClient) AgentProfileModels() AgentProfileModelWriter {
	return grpcAgentProfileModelWriter{client: h.client}
}

type grpcAgentProfileModelWriter struct {
	client pluginv1.HostClient
}

func (w grpcAgentProfileModelWriter) Replace(ctx context.Context, in ReplaceProfileModelInput) (*ReplaceProfileModelResult, error) {
	resp, err := w.client.ReplaceAgentProfileModel(ctx, &pluginv1.ReplaceAgentProfileModelRequest{
		ProfileId: in.ProfileID, Field: string(in.Field), ExpectedModel: in.Expected, Model: in.Model,
	})
	if err != nil {
		return nil, err
	}
	return &ReplaceProfileModelResult{
		Outcome: ProfileModelOutcome(resp.GetOutcome()), CurrentModel: resp.GetCurrentModel(),
	}, nil
}

func (s *grpcHostServer) ReplaceAgentProfileModel(ctx context.Context, req *pluginv1.ReplaceAgentProfileModelRequest) (*pluginv1.ReplaceAgentProfileModelResponse, error) {
	provider, ok := s.impl.(AgentProfileModelHost)
	if !ok {
		return nil, errUnimplementedHostData("agent_profile_models")
	}
	result, err := provider.AgentProfileModels().Replace(ctx, ReplaceProfileModelInput{
		ProfileID: req.GetProfileId(), Field: ProfileModelField(req.GetField()),
		Expected: req.GetExpectedModel(), Model: req.GetModel(),
	})
	if err != nil {
		return nil, err
	}
	return &pluginv1.ReplaceAgentProfileModelResponse{
		Outcome: string(result.Outcome), CurrentModel: result.CurrentModel,
	}, nil
}

func (UnimplementedHostData) AgentProfileModels() AgentProfileModelWriter {
	return unimplementedAgentProfileModelWriter{}
}

type unimplementedAgentProfileModelWriter struct{}

func (unimplementedAgentProfileModelWriter) Replace(context.Context, ReplaceProfileModelInput) (*ReplaceProfileModelResult, error) {
	return nil, errUnimplementedHostData("agent_profile_models")
}
