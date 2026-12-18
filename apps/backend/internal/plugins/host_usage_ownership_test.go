package plugins

import (
	"context"
	"testing"

	analyticsmodels "github.com/kandev/kandev/internal/analytics/models"
	"github.com/kandev/kandev/internal/common/usagehistory"
	"github.com/kandev/kandev/internal/plugins/manifest"
	taskmodels "github.com/kandev/kandev/internal/task/models"
	"github.com/kdlbs/kandev/pluginsdk"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type ownershipHostSource struct {
	beginCalls       int
	workspace        string
	workspaceAllowed bool
}

func (s *ownershipHostSource) ListCanonicalSessionUsageMeasurements(context.Context, analyticsmodels.SessionUsageFilter) ([]analyticsmodels.SessionUsageMeasurement, error) {
	return nil, nil
}

func (s *ownershipHostSource) BeginUsageOwnershipGeneration(ctx context.Context, _ string, request pluginsdk.UsageOwnershipGenerationBeginRequestV1) (pluginsdk.UsageOwnershipGenerationV1, error) {
	s.beginCalls++
	s.workspace = request.WorkspaceID
	s.workspaceAllowed = usagehistory.WorkspaceAllowed(ctx, request.WorkspaceID)
	return pluginsdk.UsageOwnershipGenerationV1{
		Status: pluginsdk.UsageOwnershipStatusAcceptedV1, SupportedSchemaVersion: pluginsdk.UsageOwnershipSchemaVersionV1,
		GenerationID: "generation-id", NamespaceKey: make([]byte, pluginsdk.UsageOwnershipNamespaceKeySizeV1),
		Limits: pluginsdk.UsageOwnershipGenerationLimitsV1{
			MaxClaimsPerChunk: pluginsdk.UsageOwnershipMaxClaimsPerChunkV1, MaxChunkBytes: pluginsdk.UsageOwnershipMaxChunkBytesV1,
			MaxManifestPageBytes: pluginsdk.UsageOwnershipMaxManifestPageBytesV1,
			MaxSourcesPerPage:    pluginsdk.UsageOwnershipMaxSourcesPerPageV1, MaxManifestPages: pluginsdk.UsageOwnershipMaxManifestPagesV1,
			MaxSources: pluginsdk.UsageOwnershipMaxSourcesV1, MaxChunks: pluginsdk.UsageOwnershipMaxChunksV1,
			MaxGenerationBytes: pluginsdk.UsageOwnershipMaxGenerationBytesV1,
		},
	}, nil
}

func (*ownershipHostSource) StageUsageOwnershipManifestPage(context.Context, string, pluginsdk.UsageOwnershipManifestPageV1) (pluginsdk.UsageOwnershipManifestPageResultV1, error) {
	return pluginsdk.UsageOwnershipManifestPageResultV1{Status: pluginsdk.UsageOwnershipStatusAcceptedV1, SupportedSchemaVersion: 1}, nil
}

func (*ownershipHostSource) StageUsageOwnershipClaimChunk(context.Context, string, pluginsdk.UsageOwnershipClaimChunkV1) (pluginsdk.UsageOwnershipClaimChunkResultV1, error) {
	return pluginsdk.UsageOwnershipClaimChunkResultV1{Status: pluginsdk.UsageOwnershipStatusAcceptedV1, SupportedSchemaVersion: 1}, nil
}

func (*ownershipHostSource) SealUsageOwnershipGeneration(context.Context, string, pluginsdk.UsageOwnershipSealRequestV1) (pluginsdk.UsageOwnershipSealResultV1, error) {
	return pluginsdk.UsageOwnershipSealResultV1{Status: pluginsdk.UsageOwnershipStatusIncompleteV1, SupportedSchemaVersion: 1}, nil
}

func (*ownershipHostSource) GetUsageOwnershipGenerationReceipt(context.Context, string, string) (pluginsdk.UsageOwnershipReceiptResultV1, error) {
	return pluginsdk.UsageOwnershipReceiptResultV1{Status: pluginsdk.UsageOwnershipStatusNotFoundV1, SupportedSchemaVersion: 1}, nil
}

func (*ownershipHostSource) AbortUsageOwnershipGeneration(context.Context, string, string) (pluginsdk.UsageOwnershipAbortResultV1, error) {
	return pluginsdk.UsageOwnershipAbortResultV1{Status: pluginsdk.UsageOwnershipStatusAbortedV1, SupportedSchemaVersion: 1}, nil
}

// @covers AC-COSTS-USAGE-HISTORY-004.7 AC-COSTS-USAGE-HISTORY-004.9
func TestUsageOwnershipHostAuthorizationAndCapability(t *testing.T) {
	fixture := newTestDataHost(manifest.Capabilities{APIWrite: []string{"session_usage"}})
	fixture.tasks.workspaces = []*taskmodels.Workspace{{ID: "usage-ws"}}
	fixture.host.pluginID = "ownership-reader"
	source := &ownershipHostSource{}
	fixture.host.usageDep = func() sessionUsageSource { return source }
	client := dialPluginHostOverWire(t, fixture.host)
	api, ok := pluginsdk.HostUsageOwnership(client)
	require.True(t, ok)
	ctx := t.Context()
	request := pluginsdk.UsageOwnershipGenerationBeginRequestV1{
		RequestID: pluginsdk.NewUsageOwnershipRequestIDV1(), WorkspaceID: "usage-ws", TargetSnapshotID: "snapshot", TargetSnapshotUpperBound: 1,
	}
	result, err := api.BeginGeneration(ctx, request)
	require.NoError(t, err)
	require.Equal(t, pluginsdk.UsageOwnershipStatusAcceptedV1, result.Status)
	require.Equal(t, 1, source.beginCalls)
	require.Equal(t, "usage-ws", source.workspace)
	require.True(t, source.workspaceAllowed)

	request.WorkspaceID = "foreign-ws"
	_, err = api.BeginGeneration(ctx, request)
	require.Equal(t, codes.NotFound, status.Code(err))
	require.Equal(t, 1, source.beginCalls, "foreign workspace requests must not reach the staging service")

	fixture.host.capabilities = manifest.Capabilities{}
	request.WorkspaceID = "usage-ws"
	_, err = api.BeginGeneration(ctx, request)
	require.Equal(t, codes.PermissionDenied, status.Code(err))
	require.Equal(t, 1, source.beginCalls, "capability denial must happen before staging")
}
