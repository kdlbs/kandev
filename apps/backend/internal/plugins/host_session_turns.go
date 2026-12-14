package plugins

import (
	"context"
	"errors"
	"time"

	taskmodels "github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/kdlbs/kandev/apps/backend/internal/task/repository/repoerrors"
	"github.com/kdlbs/kandev/pluginsdk"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const (
	sessionTurnsListMethod  = "ListSessionTurnsExact"
	sessionTurnsCapability  = "host.v2.read:session_turns"
	sessionTurnsSourceLimit = exactSnapshotMaxRows + 1
)

// sessionTurnTimingSource is the narrow slice of the task service that backs
// the workspace-authorized turn timing read.
type sessionTurnTimingSource interface {
	ListSessionTurnTimings(context.Context, taskmodels.SessionTurnTimingFilter) (taskmodels.SessionTurnTimingResult, error)
}

type pluginHostSessionTurns struct{ host *pluginHost }

type normalizedSessionTurnFilter struct {
	taskID        string
	sessionID     string
	startedFrom   *time.Time
	startedBefore *time.Time
}

type sessionTurnFilterDigest struct {
	TaskID        string `json:"task_id,omitempty"`
	SessionID     string `json:"session_id,omitempty"`
	StartedFrom   string `json:"started_from,omitempty"`
	StartedBefore string `json:"started_before,omitempty"`
}

func (h *pluginHost) SessionTurns() pluginsdk.SessionTurnReader {
	return pluginHostSessionTurns{host: h}
}

func (h *pluginHost) sessionTurnTimingSource() (sessionTurnTimingSource, error) {
	source, ok := h.taskData.(sessionTurnTimingSource)
	if !ok || source == nil {
		return nil, status.Error(codes.Unavailable, "session turn timing source is unavailable")
	}
	return source, nil
}

func (r pluginHostSessionTurns) ListSessionTurns(
	ctx context.Context,
	q pluginsdk.SessionTurnQuery,
) (pluginsdk.SessionTurnPage, error) {
	filter, err := normalizeSessionTurnFilter(q)
	if err != nil {
		return pluginsdk.SessionTurnPage{}, err
	}
	identity, unlock, err := r.host.exactReadAdmission(ctx, q.RequestID, q.WorkspaceID,
		sessionTurnsListMethod, sessionTurnsCapability, filter.digest())
	if err != nil {
		return pluginsdk.SessionTurnPage{}, err
	}
	defer unlock()
	source, err := r.host.sessionTurnTimingSource()
	if err != nil {
		return pluginsdk.SessionTurnPage{}, err
	}
	if q.Page.SnapshotVersion != "" {
		if err := sessionTurnScopeCheck(ctx, source, filter.sourceQuery(q.WorkspaceID, 0)); err != nil {
			return pluginsdk.SessionTurnPage{}, err
		}
	}
	items, info, err := exactPage(r.host, identity, q.RequestID, q.Page, func() ([]pluginsdk.SessionTurnObservation, error) {
		result, err := source.ListSessionTurnTimings(ctx, filter.sourceQuery(q.WorkspaceID, sessionTurnsSourceLimit))
		if err != nil {
			return nil, sessionTurnTimingSourceError(err)
		}
		if !result.TargetVisible {
			return nil, sessionTurnTimingNotFound()
		}
		if len(result.Items) > exactSnapshotMaxRows {
			return nil, status.Error(codes.ResourceExhausted, "session turn timing snapshot exceeds its bounded size")
		}
		return sessionTurnObservations(result.Items), nil
	})
	return pluginsdk.SessionTurnPage{Items: items, PageInfo: info}, err
}

func sessionTurnScopeCheck(
	ctx context.Context,
	source sessionTurnTimingSource,
	filter taskmodels.SessionTurnTimingFilter,
) error {
	result, err := source.ListSessionTurnTimings(ctx, filter)
	if err != nil {
		return sessionTurnTimingSourceError(err)
	}
	if !result.TargetVisible {
		return sessionTurnTimingNotFound()
	}
	return nil
}

func normalizeSessionTurnFilter(q pluginsdk.SessionTurnQuery) (normalizedSessionTurnFilter, error) {
	filter := normalizedSessionTurnFilter{taskID: q.TaskID, sessionID: q.SessionID}
	if (q.TaskID == "") == (q.SessionID == "") {
		return filter, status.Error(codes.InvalidArgument, "exactly one of task_id or session_id is required")
	}
	if q.TaskID != "" && !isBoundedApprovalIdentifier(q.TaskID) {
		return filter, status.Error(codes.InvalidArgument, "task_id is invalid")
	}
	if q.SessionID != "" && !isBoundedApprovalIdentifier(q.SessionID) {
		return filter, status.Error(codes.InvalidArgument, "session_id is invalid")
	}
	startedFrom, err := normalizeSessionTurnTime(q.StartedFrom, "started_from")
	if err != nil {
		return filter, err
	}
	startedBefore, err := normalizeSessionTurnTime(q.StartedBefore, "started_before")
	if err != nil {
		return filter, err
	}
	if startedFrom != nil && startedBefore != nil && !startedFrom.Before(*startedBefore) {
		return filter, status.Error(codes.InvalidArgument, "started_from must be before started_before")
	}
	filter.startedFrom = startedFrom
	filter.startedBefore = startedBefore
	return filter, nil
}

func normalizeSessionTurnTime(value *string, field string) (*time.Time, error) {
	if value == nil {
		return nil, nil
	}
	parsed, err := time.Parse(time.RFC3339Nano, *value)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "%s is not a valid RFC3339 timestamp", field)
	}
	utc := parsed.UTC()
	return &utc, nil
}

func (f normalizedSessionTurnFilter) digest() sessionTurnFilterDigest {
	digest := sessionTurnFilterDigest{TaskID: f.taskID, SessionID: f.sessionID}
	if f.startedFrom != nil {
		digest.StartedFrom = f.startedFrom.Format(time.RFC3339Nano)
	}
	if f.startedBefore != nil {
		digest.StartedBefore = f.startedBefore.Format(time.RFC3339Nano)
	}
	return digest
}

func (f normalizedSessionTurnFilter) sourceQuery(workspaceID string, limit int) taskmodels.SessionTurnTimingFilter {
	return taskmodels.SessionTurnTimingFilter{
		WorkspaceID: workspaceID, TaskID: f.taskID, SessionID: f.sessionID,
		StartedFrom: f.startedFrom, StartedBefore: f.startedBefore, Limit: limit,
	}
}

func sessionTurnTimingNotFound() error {
	return status.Error(codes.NotFound, "session turn timing target was not found")
}

func sessionTurnTimingSourceError(err error) error {
	if errors.Is(err, repoerrors.ErrTaskNotFound) || errors.Is(err, repoerrors.ErrWorkspaceNotFound) {
		return sessionTurnTimingNotFound()
	}
	if contextErr := exactReadContextStatus(err); contextErr != nil {
		return contextErr
	}
	if status.Code(err) != codes.Unknown {
		return err
	}
	return status.Error(codes.Unavailable, "session turn timing source is unavailable")
}

func sessionTurnObservations(items []taskmodels.SessionTurnTiming) []pluginsdk.SessionTurnObservation {
	observations := make([]pluginsdk.SessionTurnObservation, 0, len(items))
	for _, item := range items {
		observation := pluginsdk.SessionTurnObservation{
			TurnID: item.TurnID, SessionID: item.SessionID,
			StartedAt: item.StartedAt.UTC().Format(time.RFC3339Nano),
		}
		if item.CompletedAt != nil {
			completed := item.CompletedAt.UTC().Format(time.RFC3339Nano)
			observation.CompletedAt = &completed
		}
		observations = append(observations, observation)
	}
	return observations
}
