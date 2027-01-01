package pluginsdk

import (
	"bytes"
	"context"
	"net"
	"testing"

	pluginv1 "github.com/kdlbs/kandev/pluginsdk/proto/kandev/plugin/v1"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
)

type usageOwnershipRecordingAPI struct {
	beginRequest UsageOwnershipGenerationBeginRequestV1
	manifestPage UsageOwnershipManifestPageV1
	claimChunk   UsageOwnershipClaimChunkV1
	sealRequest  UsageOwnershipSealRequestV1
	receiptID    string
	abortID      string
	receipt      UsageOwnershipGenerationReceiptV1
}

func (a *usageOwnershipRecordingAPI) BeginGeneration(_ context.Context, request UsageOwnershipGenerationBeginRequestV1) (UsageOwnershipGenerationV1, error) {
	a.beginRequest = request
	return UsageOwnershipGenerationV1{
		Status: UsageOwnershipStatusAcceptedV1, SupportedSchemaVersion: UsageOwnershipSchemaVersionV1,
		LegacyReconstructionRequired: true,
		GenerationID:                 "generation-1", NamespaceKey: bytes.Repeat([]byte{0x42}, UsageOwnershipNamespaceKeySizeV1),
		BaseScopeGeneration: 8, Limits: usageOwnershipTestLimits(),
	}, nil
}

func (a *usageOwnershipRecordingAPI) StageManifestPage(_ context.Context, page UsageOwnershipManifestPageV1) (UsageOwnershipManifestPageResultV1, error) {
	a.manifestPage = page
	return UsageOwnershipManifestPageResultV1{Status: UsageOwnershipStatusAcceptedV1, SupportedSchemaVersion: UsageOwnershipSchemaVersionV1, AcceptedPageIndex: page.PageIndex}, nil
}

func (a *usageOwnershipRecordingAPI) StageClaimChunk(_ context.Context, chunk UsageOwnershipClaimChunkV1) (UsageOwnershipClaimChunkResultV1, error) {
	a.claimChunk = chunk
	return UsageOwnershipClaimChunkResultV1{
		Status: UsageOwnershipStatusAcceptedV1, SupportedSchemaVersion: UsageOwnershipSchemaVersionV1,
		SourceHandle: cloneUsageOwnershipBytes(chunk.SourceHandle), SubjectBinding: chunk.SubjectBinding, AcceptedChunkIndex: chunk.ChunkIndex,
	}, nil
}

func (a *usageOwnershipRecordingAPI) SealGeneration(_ context.Context, request UsageOwnershipSealRequestV1) (UsageOwnershipSealResultV1, error) {
	a.sealRequest = request
	receipt := UsageOwnershipGenerationReceiptV1{
		GenerationID: request.GenerationID, ReceiptID: "receipt-1", State: UsageOwnershipReceiptStateSealedV1,
		BaseScopeGeneration: 8, ManifestDigest: cloneUsageOwnershipBytes(request.ManifestDigest),
	}
	a.receipt = receipt
	return UsageOwnershipSealResultV1{Status: UsageOwnershipStatusSealedV1, SupportedSchemaVersion: UsageOwnershipSchemaVersionV1, Receipt: &receipt}, nil
}

func (a *usageOwnershipRecordingAPI) GetGenerationReceipt(_ context.Context, generationID string) (UsageOwnershipReceiptResultV1, error) {
	a.receiptID = generationID
	receipt := a.receipt
	receipt.State = UsageOwnershipReceiptStateCommittedV1
	published := int64(9)
	receipt.PublishedScopeGeneration = &published
	return UsageOwnershipReceiptResultV1{Status: UsageOwnershipStatusFoundV1, SupportedSchemaVersion: UsageOwnershipSchemaVersionV1, Receipt: &receipt}, nil
}

func (a *usageOwnershipRecordingAPI) AbortGeneration(_ context.Context, generationID string) (UsageOwnershipAbortResultV1, error) {
	a.abortID = generationID
	return UsageOwnershipAbortResultV1{Status: "sealed", SupportedSchemaVersion: UsageOwnershipSchemaVersionV1}, nil
}

type usageOwnershipRecordingHost struct {
	*recordingHost
	api UsageOwnershipAPI
}

func (h *usageOwnershipRecordingHost) UsageOwnership() UsageOwnershipAPI {
	return h.api
}

// @covers AC-COSTS-USAGE-HISTORY-004.7, AC-COSTS-USAGE-HISTORY-004.9
func TestUsageOwnershipClientAndHostAdapterRoundTrip(t *testing.T) {
	api := &usageOwnershipRecordingAPI{}
	host := dialHostOverBufconn(t, &usageOwnershipRecordingHost{recordingHost: &recordingHost{}, api: api})
	ownership, ok := HostUsageOwnership(host)
	require.True(t, ok)

	beginRequest := UsageOwnershipGenerationBeginRequestV1{
		RequestID: NewUsageOwnershipRequestIDV1(), WorkspaceID: "workspace-1",
		TargetSnapshotID: "snapshot-1", TargetSnapshotUpperBound: 41, ReconstructLegacyObservations: true,
	}
	generation, err := ownership.BeginGeneration(context.Background(), beginRequest)
	require.NoError(t, err)
	require.Equal(t, beginRequest, api.beginRequest)
	require.Equal(t, "generation-1", generation.GenerationID)
	require.True(t, generation.LegacyReconstructionRequired)
	require.EqualValues(t, 8, generation.BaseScopeGeneration)
	require.Len(t, generation.NamespaceKey, UsageOwnershipNamespaceKeySizeV1)

	page := UsageOwnershipManifestPageV1{
		GenerationID: generation.GenerationID, PageIndex: 0,
		Sources: []UsageOwnershipSourceManifestV1{{
			SourceHandle: bytes.Repeat([]byte{0x01}, UsageOwnershipDigestSizeV1), SubjectBinding: "binding-1",
			SourceOrderRank: 0, SourceFingerprint: "size:42;mtime:1734282000", ReaderSemanticsVersion: "codex-rollout-claims-v1/tokscale-core-4.23.0",
			Operation: UsageOwnershipSourceReplaceV1, ExpectedClaimCount: 1, ExpectedChunkCount: 1,
		}},
	}
	pageResult, err := ownership.StageManifestPage(context.Background(), page)
	require.NoError(t, err)
	require.Equal(t, UsageOwnershipStatusAcceptedV1, pageResult.Status)
	require.Equal(t, page, api.manifestPage)

	chunk := usageOwnershipTestChunk(generation.GenerationID)
	chunkResult, err := ownership.StageClaimChunk(context.Background(), chunk)
	require.NoError(t, err)
	require.Equal(t, UsageOwnershipStatusAcceptedV1, chunkResult.Status)
	require.Equal(t, chunk, api.claimChunk)

	manifestDigest, err := ComputeUsageOwnershipManifestDigestV1([]UsageOwnershipManifestPageV1{page})
	require.NoError(t, err)
	sealRequest := UsageOwnershipSealRequestV1{GenerationID: generation.GenerationID, ManifestPageCount: 1, SourceCount: 1, ManifestDigest: manifestDigest}
	sealed, err := ownership.SealGeneration(context.Background(), sealRequest)
	require.NoError(t, err)
	require.Equal(t, UsageOwnershipStatusSealedV1, sealed.Status)
	require.Equal(t, sealRequest, api.sealRequest)
	require.NotNil(t, sealed.Receipt)
	require.Equal(t, UsageOwnershipReceiptStateSealedV1, sealed.Receipt.State)
	require.Nil(t, sealed.Receipt.PublishedScopeGeneration, "sealing must not claim publication")

	receipt, err := ownership.GetGenerationReceipt(context.Background(), generation.GenerationID)
	require.NoError(t, err)
	require.Equal(t, generation.GenerationID, api.receiptID)
	require.Equal(t, UsageOwnershipReceiptStateCommittedV1, receipt.Receipt.State)
	require.EqualValues(t, 9, *receipt.Receipt.PublishedScopeGeneration)

	aborted, err := ownership.AbortGeneration(context.Background(), generation.GenerationID)
	require.NoError(t, err)
	require.Equal(t, "sealed", aborted.Status, "abort cannot undo a sealed generation")
	require.Equal(t, generation.GenerationID, api.abortID)
}

func TestUsageOwnershipLegacyReconstructionIsAnExplicitBeginWireSignal(t *testing.T) {
	request := (&pluginv1.BeginUsageOwnershipGenerationV1Request{}).ProtoReflect().Descriptor()
	response := (&pluginv1.BeginUsageOwnershipGenerationV1Response{}).ProtoReflect().Descriptor()
	require.NotNil(t, request.Fields().ByName("reconstruct_legacy_observations"))
	require.NotNil(t, response.Fields().ByName("legacy_reconstruction_required"))
}

// @covers AC-COSTS-USAGE-HISTORY-004.7, AC-COSTS-USAGE-HISTORY-004.9
func TestUsageOwnershipOldHostNegotiatesUnimplementedAndNewHostRejectsFutureVersion(t *testing.T) {
	_, oldHost := dialRawHostClient(t, func(server *grpc.Server) {
		pluginv1.RegisterHostServer(server, &pluginv1.UnimplementedHostServer{})
	})
	ownership, ok := HostUsageOwnership(oldHost)
	require.True(t, ok)
	_, err := ownership.BeginGeneration(context.Background(), UsageOwnershipGenerationBeginRequestV1{
		RequestID: NewUsageOwnershipRequestIDV1(), WorkspaceID: "workspace-1", TargetSnapshotID: "snapshot-1",
	})
	require.Equal(t, codes.Unimplemented, status.Code(err), "old Hosts must keep their existing APIs and reject the optional RPC")

	api := &usageOwnershipRecordingAPI{}
	rawClient, _ := dialOwnershipHostOverBufconn(t, &usageOwnershipRecordingHost{recordingHost: &recordingHost{}, api: api})
	response, err := rawClient.BeginUsageOwnershipGenerationV1(context.Background(), &pluginv1.BeginUsageOwnershipGenerationV1Request{
		SchemaVersion: UsageOwnershipSchemaVersionV1 + 1, RequestId: NewUsageOwnershipRequestIDV1(),
		WorkspaceId: "workspace-1", TargetSnapshotId: "snapshot-1",
	})
	require.NoError(t, err)
	require.Equal(t, UsageOwnershipStatusUnsupportedVersionV1, response.GetStatus())
	require.Equal(t, UsageOwnershipSchemaVersionV1, response.GetSupportedSchemaVersion())
	require.Empty(t, api.beginRequest.RequestID, "unsupported versions must not reach the Host implementation")
}

func TestUsageOwnershipHostRejectsInvalidManifestAndClaimDigests(t *testing.T) {
	api := &usageOwnershipRecordingAPI{}
	client, _ := dialOwnershipHostOverBufconn(t, &usageOwnershipRecordingHost{recordingHost: &recordingHost{}, api: api})

	page := UsageOwnershipManifestPageV1{
		GenerationID: "generation-1", PageIndex: 0,
		Sources: []UsageOwnershipSourceManifestV1{{
			SourceHandle: bytes.Repeat([]byte{0x01}, UsageOwnershipDigestSizeV1), SubjectBinding: "binding-1",
			SourceOrderRank: 0, SourceFingerprint: "size:42;mtime:1734282000", ReaderSemanticsVersion: "reader-v1",
			Operation: UsageOwnershipSourceReplaceV1, ExpectedClaimCount: 1, ExpectedChunkCount: 1,
		}},
	}
	pageRequest, err := page.requestProto()
	require.NoError(t, err)
	pageRequest.PageDigest[0] ^= 0xff
	_, err = client.StageUsageOwnershipManifestV1(context.Background(), pageRequest)
	require.Equal(t, codes.InvalidArgument, status.Code(err))
	require.Empty(t, api.manifestPage.GenerationID, "invalid manifest digests must not reach staging")

	chunkRequest, err := usageOwnershipTestChunk("generation-1").requestProto()
	require.NoError(t, err)
	chunkRequest.ChunkDigest[0] ^= 0xff
	_, err = client.StageUsageOwnershipClaimsV1(context.Background(), chunkRequest)
	require.Equal(t, codes.InvalidArgument, status.Code(err))
	require.Empty(t, api.claimChunk.GenerationID, "invalid chunk digests must not reach staging")
}

func usageOwnershipTestLimits() UsageOwnershipGenerationLimitsV1 {
	return UsageOwnershipGenerationLimitsV1{
		MaxClaimsPerChunk: UsageOwnershipMaxClaimsPerChunkV1, MaxChunkBytes: UsageOwnershipMaxChunkBytesV1,
		MaxManifestPageBytes: UsageOwnershipMaxManifestPageBytesV1,
		MaxSourcesPerPage:    UsageOwnershipMaxSourcesPerPageV1, MaxManifestPages: UsageOwnershipMaxManifestPagesV1,
		MaxSources: UsageOwnershipMaxSourcesV1, MaxChunks: UsageOwnershipMaxChunksV1, MaxGenerationBytes: UsageOwnershipMaxGenerationBytesV1,
	}
}

func usageOwnershipTestChunk(generationID string) UsageOwnershipClaimChunkV1 {
	zero := float64(0)
	day := "2026-12-15"
	dayTimezone := "UTC"
	return UsageOwnershipClaimChunkV1{
		GenerationID: generationID, SourceHandle: bytes.Repeat([]byte{0x01}, UsageOwnershipDigestSizeV1), SubjectBinding: "binding-1", ChunkIndex: 0,
		Claims: []UsageOwnershipClaimV1{{
			SourceOrdinal: 5, MessageCount: 1, KeyPresent: true, KeyDigest: bytes.Repeat([]byte{0x02}, UsageOwnershipDigestSizeV1),
			ModelGroup: "gpt-5.1", RawModelID: "gpt-5.1-2026-12-01", ModelProvider: "openai", Client: "codex",
			SourceDay: &day, SourceTimezone: dayTimezone, Tokens: &UsageTokenAmountsV1{InputTokens: int64Pointer(10)},
			Cost: &UsageOwnershipCostV1{ExactUSD: &zero, Source: UsageOwnershipCostEstimatedV1, PriceCoverageComplete: true},
		}},
	}
}

func dialOwnershipHostOverBufconn(t *testing.T, implementation Host) (pluginv1.HostClient, *grpc.ClientConn) {
	t.Helper()
	listener := bufconn.Listen(1024 * 1024)
	server := grpc.NewServer()
	registerHostServer(server, implementation)
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(server.Stop)
	connection, err := grpc.NewClient("passthrough:///bufconn",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return listener.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	require.NoError(t, err)
	t.Cleanup(func() { _ = connection.Close() })
	return pluginv1.NewHostClient(connection), connection
}
