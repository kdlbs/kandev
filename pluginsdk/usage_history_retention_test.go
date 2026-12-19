package pluginsdk

import (
	"context"
	"testing"

	pluginv1 "github.com/kdlbs/kandev/pluginsdk/proto/kandev/plugin/v1"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/reflect/protoreflect"
)

func TestUsageTargetSnapshotRetentionWireFields(t *testing.T) {
	descriptor := (&pluginv1.ListUsageCollectionTargetsV1Request{}).ProtoReflect().Descriptor().Fields()
	role := descriptor.ByName("snapshot_retention_role")
	require.NotNil(t, role, "target queries need an explicit durable retention role")
	require.Equal(t, protoreflect.StringKind, role.Kind())
	require.Equal(t, protoreflect.FieldNumber(7), role.Number())

	release := descriptor.ByName("release_snapshot_retention")
	require.NotNil(t, release, "retention roles need an idempotent release operation")
	require.Equal(t, protoreflect.BoolKind, release.Kind())
	require.Equal(t, protoreflect.FieldNumber(8), release.Number())
	ack := (&pluginv1.ListUsageCollectionTargetsV1Response{}).ProtoReflect().Descriptor().Fields().ByName("snapshot_retention_applied")
	require.NotNil(t, ack, "Hosts must acknowledge retention so older Hosts fail closed")
	require.Equal(t, protoreflect.BoolKind, ack.Kind())
	require.Equal(t, protoreflect.FieldNumber(8), ack.Number())
}

func TestUsageTargetSnapshotRetentionRoundTripAndValidation(t *testing.T) {
	impl := &recordingUsageHistoryReader{page: UsageCollectionTargetPageV1{SnapshotID: "snapshot", SnapshotUpperBound: 17, SnapshotRetentionApplied: true}}
	reader, ok := HostUsageHistory(dialHostOverBufconn(t, &usageHistoryRecordingHost{reader: impl}))
	require.True(t, ok)
	query := UsageCollectionTargetQueryV1{
		WorkspaceID: "ws", Limit: 1, SnapshotID: "snapshot", SnapshotRetentionRole: "reconciliation",
	}
	page, err := reader.ListTargets(context.Background(), query)
	require.NoError(t, err)
	require.Equal(t, query, impl.query, "retention role must cross the gRPC boundary unchanged")
	require.Equal(t, impl.page, page)
	releaseQuery := query
	releaseQuery.ReleaseSnapshotRetention = true
	_, err = reader.ListTargets(context.Background(), releaseQuery)
	require.NoError(t, err)
	require.Equal(t, releaseQuery, impl.query, "release intent must cross the gRPC boundary unchanged")

	for _, bad := range []UsageCollectionTargetQueryV1{
		{WorkspaceID: "ws", Limit: 1, SnapshotRetentionRole: "unknown"},
		{WorkspaceID: "ws", Limit: 1, SnapshotID: "snapshot", SnapshotRetentionRole: "reconciliation", ValidateSnapshotOnly: true},
		{WorkspaceID: "ws", Limit: 1, SnapshotID: "snapshot", ReleaseSnapshotRetention: true},
		{WorkspaceID: "ws", Limit: 2, SnapshotID: "snapshot", SnapshotRetentionRole: "import_current"},
		{WorkspaceID: "ws", Limit: 1, SnapshotRetentionRole: "import_pending", ReleaseSnapshotRetention: true},
		{WorkspaceID: "ws", Limit: 1, SnapshotID: "snapshot", SnapshotRetentionRole: "import_current", CurrentTarget: &UsageCollectionCurrentTargetQueryV1{SessionID: "session"}},
	} {
		_, err := reader.ListTargets(context.Background(), bad)
		require.Equal(t, codes.InvalidArgument, status.Code(err))
	}

	impl.page = UsageCollectionTargetPageV1{
		SnapshotID: "snapshot", SnapshotUpperBound: 17, SnapshotRetentionApplied: true,
		Targets: []UsageCollectionTargetV1{{SubjectBinding: "binding"}},
	}
	_, err = reader.ListTargets(context.Background(), query)
	require.Equal(t, codes.FailedPrecondition, status.Code(err), "retain-only calls must return metadata without targets")
	impl.page = UsageCollectionTargetPageV1{SnapshotID: "snapshot", SnapshotUpperBound: 17}
	_, err = reader.ListTargets(context.Background(), query)
	require.Equal(t, codes.FailedPrecondition, status.Code(err), "older Hosts that ignore the request must fail closed")

	freshQuery := UsageCollectionTargetQueryV1{WorkspaceID: "ws", Limit: 1, SnapshotRetentionRole: "import_pending"}
	impl.page = UsageCollectionTargetPageV1{SnapshotID: "fresh", SnapshotUpperBound: 21, SnapshotRetentionApplied: true}
	page, err = reader.ListTargets(context.Background(), freshQuery)
	require.NoError(t, err, "fresh role-tagged snapshot creation requires an acknowledgement")
	require.Equal(t, impl.page, page)
	impl.page = UsageCollectionTargetPageV1{Preparing: true}
	_, err = reader.ListTargets(context.Background(), freshQuery)
	require.NoError(t, err, "bounded preparation may precede the snapshot pin")
	impl.page = UsageCollectionTargetPageV1{SnapshotID: "fresh", SnapshotUpperBound: 21}
	_, err = reader.ListTargets(context.Background(), freshQuery)
	require.Equal(t, codes.FailedPrecondition, status.Code(err), "fresh role-tagged snapshots without an acknowledgement fail closed")
}
