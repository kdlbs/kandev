package pluginsdk

import (
	pluginv1 "github.com/kdlbs/kandev/pluginsdk/proto/kandev/plugin/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// UsageCollectionCurrentTargetQueryV1 selects at most one current authorized
// target. Every nonempty field is an exact constraint. WorkspaceID is required.
// At least one constraint is required; SnapshotID and Cursor are forbidden.
type UsageCollectionCurrentTargetQueryV1 struct {
	TaskID            string
	SessionID         string
	ExternalSessionID string
	SubjectBinding    string
}

func (v *UsageCollectionCurrentTargetQueryV1) toProto() *pluginv1.UsageCollectionCurrentTargetQueryV1 {
	if v == nil {
		return nil
	}
	return &pluginv1.UsageCollectionCurrentTargetQueryV1{TaskId: v.TaskID, SessionId: v.SessionID, ExternalSessionId: v.ExternalSessionID, SubjectBinding: v.SubjectBinding}
}

func usageCollectionCurrentTargetQueryV1FromProto(v *pluginv1.UsageCollectionCurrentTargetQueryV1) *UsageCollectionCurrentTargetQueryV1 {
	if v == nil {
		return nil
	}
	return &UsageCollectionCurrentTargetQueryV1{TaskID: v.GetTaskId(), SessionID: v.GetSessionId(), ExternalSessionID: v.GetExternalSessionId(), SubjectBinding: v.GetSubjectBinding()}
}

func validateUsageCurrentTargetQuery(query UsageCollectionTargetQueryV1) error {
	point := query.CurrentTarget
	if point == nil {
		return nil
	}
	if query.WorkspaceID == "" || query.SnapshotID != "" || query.Cursor != "" ||
		point.TaskID == "" && point.SessionID == "" && point.ExternalSessionID == "" && point.SubjectBinding == "" {
		return status.Error(codes.InvalidArgument, "current target lookup requires a workspace and exact constraint without a snapshot or cursor")
	}
	return nil
}

func validateUsageCollectionTargetQuery(query UsageCollectionTargetQueryV1) error {
	if err := validateUsageCurrentTargetQuery(query); err != nil {
		return err
	}
	if err := validateUsageSnapshotRetentionQuery(query); err != nil {
		return err
	}
	if query.ValidateSnapshotOnly && (query.WorkspaceID == "" || query.SnapshotID == "" || query.Cursor != "" ||
		query.Limit != 1 || query.CurrentTarget != nil) {
		return status.Error(codes.InvalidArgument, "snapshot-only validation requires one existing workspace snapshot without a cursor")
	}
	return nil
}

func validateUsageSnapshotRetentionQuery(query UsageCollectionTargetQueryV1) error {
	if err := validateUsageSnapshotRetentionRole(query.SnapshotRetentionRole, query.ReleaseSnapshotRetention); err != nil {
		return err
	}
	if query.SnapshotRetentionRole == "" && !query.ReleaseSnapshotRetention {
		return nil
	}
	if query.ValidateSnapshotOnly || query.CurrentTarget != nil || query.WorkspaceID == "" || query.Cursor != "" {
		return status.Error(codes.InvalidArgument, "usage snapshot retention requires a workspace snapshot query")
	}
	if query.SnapshotID != "" && query.Limit != 1 {
		return status.Error(codes.InvalidArgument, "usage snapshot retention requires a single snapshot metadata query")
	}
	if query.ReleaseSnapshotRetention && query.SnapshotID == "" {
		return status.Error(codes.InvalidArgument, "usage snapshot retention release requires an existing snapshot")
	}
	return nil
}

func validateUsageSnapshotRetentionRole(role string, release bool) error {
	if role != "" && role != "import_pending" && role != "import_current" && role != "reconciliation" {
		return status.Error(codes.InvalidArgument, "usage snapshot retention role is unsupported")
	}
	if release && role == "" {
		return status.Error(codes.InvalidArgument, "usage snapshot retention release requires a role")
	}
	return nil
}

func validateUsageCurrentTargetPage(query UsageCollectionTargetQueryV1, page UsageCollectionTargetPageV1) error {
	for _, target := range page.Targets {
		if len(target.OwnershipSourceHandle) != 0 && len(target.OwnershipSourceHandle) != UsageOwnershipDigestSizeV1 {
			return status.Error(codes.FailedPrecondition, "the Host returned a malformed ownership source handle")
		}
		if prior := target.PriorOwnershipSource; prior != nil &&
			(len(target.OwnershipSourceHandle) != UsageOwnershipDigestSizeV1 || prior.SourceOrderRank > 1<<63-1 ||
				prior.SourceFingerprint == "" || len(prior.SourceFingerprint) > 1024 || prior.ReaderSemanticsVersion == "" ||
				len(prior.ReaderSemanticsVersion) > 1024 || prior.SourceRevision <= 0) {
			return status.Error(codes.FailedPrecondition, "the Host returned malformed prior ownership metadata")
		}
	}
	if query.ValidateSnapshotOnly {
		if page.Preparing || page.CurrentTarget || page.SnapshotID != query.SnapshotID || page.NextCursor != "" || page.HasMore || len(page.Targets) != 0 {
			return status.Error(codes.FailedPrecondition, "the Host returned target data for snapshot-only validation")
		}
		return nil
	}
	if query.SnapshotRetentionRole != "" || query.ReleaseSnapshotRetention {
		if page.Preparing {
			if query.SnapshotID != "" || query.ReleaseSnapshotRetention || page.SnapshotID != "" || page.SnapshotUpperBound != 0 ||
				len(page.Targets) != 0 || page.NextCursor != "" || page.HasMore || page.CurrentTarget {
				return status.Error(codes.FailedPrecondition, "the Host returned invalid snapshot preparation state")
			}
		} else if !page.SnapshotRetentionApplied {
			return status.Error(codes.FailedPrecondition, "the Host did not acknowledge snapshot retention")
		}
	}
	if query.SnapshotRetentionRole != "" && query.SnapshotID != "" {
		if page.Preparing || page.CurrentTarget || page.SnapshotID != query.SnapshotID || page.NextCursor != "" || page.HasMore || len(page.Targets) != 0 {
			return status.Error(codes.FailedPrecondition, "the Host returned target data for snapshot retention")
		}
		return nil
	}
	if query.CurrentTarget == nil {
		return nil
	}
	if !page.CurrentTarget {
		return status.Error(codes.Unimplemented, "the Host does not acknowledge current target lookup")
	}
	if len(page.Targets) > 1 || page.SnapshotID != "" || page.SnapshotUpperBound != 0 || page.NextCursor != "" || page.HasMore || page.Preparing {
		return status.Error(codes.FailedPrecondition, "the Host returned enumeration state for a current target lookup")
	}
	return nil
}
