package pluginsdk

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type sessionTurnTestHost struct {
	automationHistoryTestHost
	reader SessionTurnReader
}

func (h *sessionTurnTestHost) SessionTurns() SessionTurnReader { return h.reader }

type recordingSessionTurnReader struct {
	query SessionTurnQuery
}

func (r *recordingSessionTurnReader) ListSessionTurns(_ context.Context, q SessionTurnQuery) (SessionTurnPage, error) {
	r.query = q
	completed := "2026-11-02T09:10:00Z"
	return SessionTurnPage{
		Items: []SessionTurnObservation{
			{TurnID: "turn-1", SessionID: "session-1", StartedAt: "2026-11-02T09:00:00Z", CompletedAt: &completed},
			{TurnID: "turn-2", SessionID: "session-2", StartedAt: "2026-11-02T10:00:00Z"},
		},
		PageInfo: ExactReadPageInfo{
			HasMore: true, NextCursor: "cursor-1", SnapshotVersion: "snapshot-1",
			ObservedAt: "2026-11-02T11:00:00Z",
			Receipt: HostReadReceipt{
				InstallationID: "installation-1", WorkspaceID: q.WorkspaceID,
				CapabilityRevision: 4, RequestID: q.RequestID,
				SnapshotVersion: "snapshot-1", ObservedAt: "2026-11-02T11:00:00Z",
			},
		},
	}, nil
}

func TestSessionTurnsRoundTrip(t *testing.T) {
	reader := &recordingSessionTurnReader{}
	host := dialHostOverBufconn(t, &sessionTurnTestHost{reader: reader})

	sessionTurns, ok := HostSessionTurns(host)
	require.True(t, ok)
	from := "2026-11-02T09:00:00Z"
	before := "2026-11-02T12:00:00Z"
	page, err := sessionTurns.ListSessionTurns(context.Background(), SessionTurnQuery{
		RequestID: "turns-1", WorkspaceID: "workspace-1", TaskID: "task-1",
		StartedFrom: &from, StartedBefore: &before, Page: ExactReadPage{Limit: 1, Cursor: "cursor-0", SnapshotVersion: "snapshot-0"},
	})
	require.NoError(t, err)
	require.Len(t, page.Items, 2)
	require.Equal(t, "turn-1", page.Items[0].TurnID)
	require.Equal(t, "session-1", page.Items[0].SessionID)
	require.Equal(t, "2026-11-02T09:00:00Z", page.Items[0].StartedAt)
	require.NotNil(t, page.Items[0].CompletedAt)
	require.Equal(t, "2026-11-02T09:10:00Z", *page.Items[0].CompletedAt)
	require.Nil(t, page.Items[1].CompletedAt)
	require.True(t, page.PageInfo.HasMore)
	require.Equal(t, "cursor-1", page.PageInfo.NextCursor)
	require.Equal(t, "snapshot-1", page.PageInfo.SnapshotVersion)
	require.Equal(t, "snapshot-1", page.PageInfo.Receipt.SnapshotVersion)
	require.Equal(t, "turns-1", page.PageInfo.Receipt.RequestID)
	require.Equal(t, "turns-1", reader.query.RequestID)
	require.Equal(t, "task-1", reader.query.TaskID)
	require.Equal(t, &from, reader.query.StartedFrom)
	require.Equal(t, &before, reader.query.StartedBefore)
	require.Equal(t, int32(1), reader.query.Page.Limit)
	require.Equal(t, "cursor-0", reader.query.Page.Cursor)
}

type legacySessionTurnHost struct {
	automationHistoryTestHost
	sessionTurns SessionTurnReader
}

func (h *legacySessionTurnHost) SessionTurns() SessionTurnReader { return h.sessionTurns }

func TestSessionTurnsOptionalHost(t *testing.T) {
	legacy := &legacySessionTurnHost{}
	if _, ok := HostSessionTurns(legacy); ok {
		t.Fatal("a host without the optional reader must not report support")
	}
	host := dialHostOverBufconn(t, legacy)
	reader, ok := HostSessionTurns(host)
	require.True(t, ok, "the remote wrapper exists even when the server lacks the RPC")
	_, err := reader.ListSessionTurns(context.Background(), SessionTurnQuery{RequestID: "old-host", WorkspaceID: "workspace-1", TaskID: "task-1"})
	require.Error(t, err)
	st, ok := status.FromError(err)
	require.True(t, ok)
	require.Equal(t, codes.Unimplemented, st.Code())

	if _, _, err := host.GetState(context.Background(), "scope", "scope-id", "key"); err != nil {
		t.Fatalf("legacy Host methods must keep working: %v", err)
	}
}
