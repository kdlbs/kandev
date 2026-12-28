package plugins

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	agentsettings "github.com/kandev/kandev/internal/agent/settings/controller"
	agentsettingsdto "github.com/kandev/kandev/internal/agent/settings/dto"
	agentsettingsmodels "github.com/kandev/kandev/internal/agent/settings/models"
	"github.com/kandev/kandev/internal/plugins/manifest"
	"github.com/kdlbs/kandev/pluginsdk"
)

var replaceStartModel = pluginsdk.ReplaceProfileModelInput{
	ProfileID: "profile-1", Field: pluginsdk.ProfileModelStart, Expected: "v1", Model: "v2",
}

// dialCollaborationHost enables the caller policy that rejects conversation
// calls without a live caller.
func dialCollaborationHost(t *testing.T, d *testDataHost) (pluginsdk.Host, pluginsdk.AgentProfileModelWriter) {
	t.Helper()
	d.host.service = &Service{}
	d.host.service.SetHostCallContextPolicy(true, func(context.Context, bool) error { return nil })
	host := dialPluginHostOverWire(t, d.host)
	_, err := host.Tasks().Get(context.Background(), "task-1")
	require.Equal(t, codes.PermissionDenied, status.Code(err))
	require.ErrorContains(t, err, "requires a live caller context")
	writer, ok := pluginsdk.AgentProfileModels(host)
	require.True(t, ok)
	return host, writer
}

func TestReplaceAgentProfileModelWire(t *testing.T) {
	d := newTestDataHost(manifest.Capabilities{
		APIRead: []string{"tasks", "agent_profiles"}, APIWrite: []string{"agent_profiles"},
	})
	d.profiles.resp = &agentsettingsdto.ListAgentsResponse{Agents: []agentsettingsdto.AgentDTO{{
		Profiles: []agentsettingsdto.AgentProfileDTO{{
			ID: "profile-1", Model: "v1", FallbackModel: "back", Kind: "concrete", Enabled: true, RequireExactModel: true,
		}},
	}}}
	host, writer := dialCollaborationHost(t, d)

	profiles, _, err := host.AgentProfiles().List(context.Background(), pluginsdk.Page{})
	require.NoError(t, err)
	require.Equal(t, []pluginsdk.AgentProfile{{
		ID: "profile-1", Model: "v1", FallbackModel: "back", Kind: "concrete", Enabled: true, RequireExactModel: true,
	}}, profiles)

	got, err := writer.Replace(context.Background(), replaceStartModel)
	require.NoError(t, err)
	require.Equal(t, &pluginsdk.ReplaceProfileModelResult{
		Outcome: pluginsdk.ProfileModelConflict, CurrentModel: "person-choice",
	}, got)
	require.Equal(t, []agentsettings.ReplaceProfileModelRequest{{
		PluginID: "p1", ProfileID: "profile-1", Field: agentsettingsmodels.ProfileModelStart, Expected: "v1", Model: "v2",
	}}, d.profiles.replaced)
}

func TestReplaceAgentProfileModelWireRequiresWriteCapability(t *testing.T) {
	d := newTestDataHost(manifest.Capabilities{
		APIRead: []string{"tasks", "agent_profiles"}, APIWrite: []string{"tasks"},
	})
	_, writer := dialCollaborationHost(t, d)
	_, err := writer.Replace(context.Background(), replaceStartModel)
	require.Equal(t, codes.PermissionDenied, status.Code(err))
	require.ErrorContains(t, err, "capability 'api_write:agent_profiles' not declared")
	require.Empty(t, d.profiles.replaced)
}

func TestReplaceAgentProfileModelWireRefusals(t *testing.T) {
	d := newTestDataHost(manifest.Capabilities{APIWrite: []string{"agent_profiles"}})
	writer, ok := pluginsdk.AgentProfileModels(dialPluginHostOverWire(t, d.host))
	require.True(t, ok)
	for _, tc := range []struct {
		err  error
		code codes.Code
	}{
		{agentsettings.ErrProfileModelRequest, codes.InvalidArgument},
		{agentsettings.ErrAgentProfileNotFound, codes.NotFound},
		{agentsettings.ErrProfileModelNotReplaceable, codes.FailedPrecondition},
		{agentsettings.ErrProfileModelExactRule, codes.FailedPrecondition},
		{agentsettings.ErrProfileModelNotOffered, codes.FailedPrecondition},
		{agentsettings.ErrProfileModelsUnavailable, codes.Unavailable},
		{agentsettings.ErrProfileChanged, codes.Unavailable},
		{errors.New("open /home/person/kandev.db: TOKEN=value"), codes.Internal},
	} {
		d.profiles.replaceErr = tc.err
		_, err := writer.Replace(context.Background(), replaceStartModel)
		require.Equal(t, tc.code, status.Code(err), "%v", tc.err)
		message := status.Convert(err).Message()
		require.NotEmpty(t, message)
		require.NotContains(t, message, "/home/person")
		require.NotContains(t, message, "TOKEN")
	}
}
