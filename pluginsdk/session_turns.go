package pluginsdk

import (
	"context"

	pluginv1 "github.com/kdlbs/kandev/pluginsdk/proto/kandev/plugin/v1"
)

// SessionTurnQuery selects retained agent turns for one workspace and exactly
// one task or session selector. StartedFrom is inclusive and StartedBefore is
// exclusive; nil bounds are omitted. Times are UTC RFC3339Nano strings.
type SessionTurnQuery struct {
	RequestID     string
	WorkspaceID   string
	TaskID        string
	SessionID     string
	StartedFrom   *string
	StartedBefore *string
	Page          ExactReadPage
}

// SessionTurnObservation is one retained agent turn's timing. CompletedAt is
// nil while the turn is open.
type SessionTurnObservation struct {
	TurnID      string
	SessionID   string
	StartedAt   string
	CompletedAt *string
}

type SessionTurnPage struct {
	Items    []SessionTurnObservation
	PageInfo ExactReadPageInfo
}

// SessionTurnReader is the optional workspace-authorized turn timing reader.
type SessionTurnReader interface {
	ListSessionTurns(context.Context, SessionTurnQuery) (SessionTurnPage, error)
}

// SessionTurnHost is an optional Host extension. The base Host interface stays
// unchanged so existing implementations keep working.
type SessionTurnHost interface {
	SessionTurns() SessionTurnReader
}

// HostSessionTurns reports whether host exposes the optional turn timing
// reader. A remote Host wrapper always reports true; a call against an older
// server then fails with Unimplemented.
func HostSessionTurns(host Host) (SessionTurnReader, bool) {
	extended, ok := host.(SessionTurnHost)
	if !ok || extended.SessionTurns() == nil {
		return nil, false
	}
	return extended.SessionTurns(), true
}

type grpcSessionTurnReader struct{ client pluginv1.HostClient }

func (h *grpcHostClient) SessionTurns() SessionTurnReader {
	return grpcSessionTurnReader{client: h.client}
}

func (r grpcSessionTurnReader) ListSessionTurns(ctx context.Context, q SessionTurnQuery) (SessionTurnPage, error) {
	response, err := r.client.ListSessionTurnsExact(ctx, &pluginv1.ListSessionTurnsExactRequest{
		RequestId: q.RequestID, WorkspaceId: q.WorkspaceID,
		TaskId: q.TaskID, SessionId: q.SessionID,
		StartedFrom: q.StartedFrom, StartedBefore: q.StartedBefore,
		Page: exactReadPageToProto(q.Page),
	})
	if err != nil {
		return SessionTurnPage{}, err
	}
	items := make([]SessionTurnObservation, len(response.GetItems()))
	for i, item := range response.GetItems() {
		items[i] = sessionTurnObservationFromProto(item)
	}
	return SessionTurnPage{Items: items, PageInfo: exactReadPageInfoFromProto(response.GetPageInfo())}, nil
}

func sessionTurnObservationToProto(value SessionTurnObservation) *pluginv1.SessionTurnObservation {
	return &pluginv1.SessionTurnObservation{
		TurnId: value.TurnID, SessionId: value.SessionID,
		StartedAt: value.StartedAt, CompletedAt: value.CompletedAt,
	}
}

func sessionTurnObservationFromProto(value *pluginv1.SessionTurnObservation) SessionTurnObservation {
	if value == nil {
		return SessionTurnObservation{}
	}
	return SessionTurnObservation{
		TurnID: value.GetTurnId(), SessionID: value.GetSessionId(),
		StartedAt: value.GetStartedAt(), CompletedAt: value.CompletedAt,
	}
}
