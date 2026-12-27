package plugins

import (
	"context"
	"errors"
	"testing"

	"github.com/kandev/kandev/internal/plugins/manifest"
	taskmodels "github.com/kandev/kandev/internal/task/models"
	"github.com/kdlbs/kandev/pluginsdk"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type ownershipHostPublicationFailure struct {
	*ownershipHostSource
	err error
}

func (s *ownershipHostPublicationFailure) SealUsageOwnershipGeneration(context.Context, string, pluginsdk.UsageOwnershipSealRequestV1) (pluginsdk.UsageOwnershipSealResultV1, error) {
	return pluginsdk.UsageOwnershipSealResultV1{Status: pluginsdk.UsageOwnershipStatusSealedV1}, s.err
}

func TestUsageOwnershipHostMapsPublicationFailureToUnavailable(t *testing.T) {
	fixture := newTestDataHost(manifest.Capabilities{APIWrite: []string{"session_usage"}})
	fixture.tasks.workspaces = []*taskmodels.Workspace{{ID: "usage-ws"}}
	fixture.host.pluginID = "ownership-reader"
	source := &ownershipHostPublicationFailure{
		ownershipHostSource: &ownershipHostSource{},
		err:                 errors.New("private database detail"),
	}
	fixture.host.usageDep = func() sessionUsageSource { return source }
	client := dialPluginHostOverWire(t, fixture.host)
	api, ok := pluginsdk.HostUsageOwnership(client)
	require.True(t, ok)

	_, err := api.SealGeneration(t.Context(), pluginsdk.UsageOwnershipSealRequestV1{
		GenerationID: "generation", ManifestDigest: make([]byte, pluginsdk.UsageOwnershipDigestSizeV1),
	})
	require.Equal(t, codes.Unavailable, status.Code(err))
	require.Equal(t, "retained usage is unavailable", status.Convert(err).Message())
}
