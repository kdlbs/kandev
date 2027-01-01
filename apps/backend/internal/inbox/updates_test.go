package inbox

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/statussummary"
)

type updateReaderStub struct {
	*readerStub
	candidates       []models.InboxUpdateCandidate
	candidateErr     error
	candidateOptions models.ListInboxUpdateCandidatesOptions
	unread           map[string]statussummary.SessionUnreadState
	unreadErr        error
	unreadSessionIDs []string
}

func (r *updateReaderStub) ListInboxUpdateCandidates(_ context.Context, options models.ListInboxUpdateCandidatesOptions) ([]models.InboxUpdateCandidate, bool, error) {
	r.candidateOptions = options
	return r.candidates, false, r.candidateErr
}

func (r *updateReaderStub) ListSessionUnreadState(_ context.Context, ids []string) (map[string]statussummary.SessionUnreadState, error) {
	r.unreadSessionIDs = append([]string(nil), ids...)
	filtered := make(map[string]statussummary.SessionUnreadState, len(ids))
	for _, id := range ids {
		if state, ok := r.unread[id]; ok {
			filtered[id] = state
		}
	}
	return filtered, r.unreadErr
}

type sessionReadMarkerStub struct {
	sessions map[string]*models.TaskSession
	marked   []UpdateRead
	getErr   error
	err      error
}

func (m *sessionReadMarkerStub) GetTaskSession(_ context.Context, id string) (*models.TaskSession, error) {
	if m.getErr != nil {
		return nil, m.getErr
	}
	session := m.sessions[id]
	if session == nil {
		return nil, models.ErrTaskSessionNotFound
	}
	return session, nil
}

func TestMarkUpdatesReadPropagatesSessionReadErrors(t *testing.T) {
	reader := &updateReaderStub{readerStub: &readerStub{}}
	marker := &sessionReadMarkerStub{getErr: errors.New("database unavailable")}
	service := NewService(reader)
	service.SetSessionReadMarker(marker)

	err := service.MarkUpdatesRead(context.Background(), "workspace", []UpdateRead{{
		SessionID: "session", MessageID: "message",
	}})
	if err == nil || errors.Is(err, ErrInvalidUpdatesRead) {
		t.Fatalf("MarkUpdatesRead error = %v, want the database error preserved", err)
	}
}

func (m *sessionReadMarkerStub) MarkSessionRead(_ context.Context, sessionID, messageID string) (*models.TaskSession, error) {
	m.marked = append(m.marked, UpdateRead{SessionID: sessionID, MessageID: messageID})
	return m.sessions[sessionID], m.err
}

func TestListUpdatesUsesUnreadStateAndExcludesNeedsYouTasks(t *testing.T) {
	now := time.Now().UTC()
	reader := &updateReaderStub{
		readerStub: &readerStub{interactions: []*models.Interaction{{
			ID: "permission", Kind: models.InteractionKindPermission, TaskID: "blocked-task", SessionID: "blocked-session", RequestID: "request",
		}}},
		candidates: []models.InboxUpdateCandidate{
			{TaskID: "newest", TaskTitle: "Newest", SessionID: "session-newest", AgentName: "Claude", CompletedAt: now},
			{TaskID: "blocked-task", TaskTitle: "Blocked", SessionID: "blocked-session", CompletedAt: now.Add(-time.Minute)},
			{TaskID: "read", TaskTitle: "Read", SessionID: "session-read", CompletedAt: now.Add(-2 * time.Minute)},
			{TaskID: "older", TaskTitle: "Older", SessionID: "session-older", CompletedAt: now.Add(-3 * time.Minute)},
		},
		unread: map[string]statussummary.SessionUnreadState{
			"session-newest":  {Newest: statussummary.NewUnreadRank("msg-new", now)},
			"blocked-session": {Newest: statussummary.NewUnreadRank("msg-blocked", now)},
			"session-read":    {Read: statussummary.NewUnreadRank("msg-read", now), Newest: statussummary.NewUnreadRank("msg-read", now)},
			"session-older":   {Newest: statussummary.NewUnreadRank("msg-old", now.Add(-time.Minute))},
		},
	}
	got, err := NewService(reader).ListUpdates(context.Background(), "workspace", "user")
	if err != nil {
		t.Fatal(err)
	}
	if got.View != "updates" || got.Count != 2 || got.HasMore || len(got.Items) != 2 {
		t.Fatalf("result = %+v, want the two unread, non-blocked candidates", got)
	}
	if got.Items[0].TaskID != "newest" || got.Items[0].MessageID != "msg-new" || got.Items[1].TaskID != "older" {
		t.Fatalf("items = %+v, want newest unread first and no Needs-you duplicate", got.Items)
	}
	if got.Items[0].AgentName != "Claude" || got.Items[1].AgentName != "" {
		t.Fatalf("items = %+v, want the agent name when the session has one", got.Items)
	}
	if reader.candidateOptions.WorkspaceID != "workspace" || reader.candidateOptions.Limit != updateCandidateCap || time.Since(reader.candidateOptions.Since) > updateWindow+time.Second {
		t.Fatalf("candidate query options = %+v", reader.candidateOptions)
	}
}

func TestListUpdatesBoundsVisibleRowsAndReportsMore(t *testing.T) {
	now := time.Now().UTC()
	reader := &updateReaderStub{readerStub: &readerStub{}}
	reader.unread = make(map[string]statussummary.SessionUnreadState, updateItemLimit+1)
	for i := updateItemLimit; i >= 0; i-- {
		sessionID := fmt.Sprintf("session-%02d", i)
		reader.candidates = append(reader.candidates, models.InboxUpdateCandidate{
			TaskID: fmt.Sprintf("task-%02d", i), SessionID: sessionID, CompletedAt: now.Add(-time.Duration(i) * time.Minute),
		})
		reader.unread[sessionID] = statussummary.SessionUnreadState{Newest: statussummary.NewUnreadRank("message-"+sessionID, now)}
	}
	got, err := NewService(reader).ListUpdates(context.Background(), "workspace", "user")
	if err != nil {
		t.Fatal(err)
	}
	if got.Count != updateItemLimit || len(got.Items) != updateItemLimit || !got.HasMore {
		t.Fatalf("count=%d rows=%d has_more=%v, want 50 rows and has_more", got.Count, len(got.Items), got.HasMore)
	}
}

func TestListUpdatesExcludesVisiblePullRequestTasksBeforeLimit(t *testing.T) {
	now := time.Now().UTC()
	reader := &updateReaderStub{readerStub: &readerStub{}, unread: map[string]statussummary.SessionUnreadState{}}
	visible := map[string]struct{}{}
	for i := 0; i <= updateItemLimit; i++ {
		taskID, sessionID := fmt.Sprintf("task-%02d", i), fmt.Sprintf("session-%02d", i)
		reader.candidates = append(reader.candidates, models.InboxUpdateCandidate{
			TaskID: taskID, SessionID: sessionID, CompletedAt: now.Add(-time.Duration(i) * time.Minute),
		})
		reader.unread[sessionID] = statussummary.SessionUnreadState{Newest: statussummary.NewUnreadRank("message", now)}
		if i < updateItemLimit {
			visible[taskID] = struct{}{}
		}
	}
	service := NewService(reader)
	service.SetPRItemResolver(prResolverStub{visible: visible})
	got, err := service.ListUpdates(context.Background(), "workspace", "user")
	if err != nil {
		t.Fatal(err)
	}
	if got.HasMore || len(got.Items) != 1 || got.Items[0].TaskID != "task-50" {
		t.Fatalf("updates = %+v, want only the task without a visible pull request", got)
	}

	service.SetPRItemResolver(prResolverStub{visibleErr: errors.New("pull request read failed")})
	got, err = service.ListUpdates(context.Background(), "workspace", "user")
	if err == nil || len(got.Items) != 0 {
		t.Fatalf("updates = %+v err = %v, want an error when pull request visibility is unknown", got, err)
	}
}

func TestListUpdatesFailsClosedWhenNeedsYouSourceIsIncomplete(t *testing.T) {
	reader := &updateReaderStub{readerStub: &readerStub{interactionErr: errors.New("permission source unavailable")}}
	got, err := NewService(reader).ListUpdates(context.Background(), "workspace", "user")
	if err == nil || got.Count != 0 || len(got.Items) != 0 {
		t.Fatalf("result=%+v err=%v, want an empty error result", got, err)
	}
}

func TestListUpdatesFailsClosedWhenNeedsYouSourceIsTruncated(t *testing.T) {
	reader := &updateReaderStub{
		readerStub: &readerStub{failed: &models.FailedInboxPage{
			Rows:    []models.FailedInboxTaskRow{{TaskID: "failed-task", SessionID: "failed-session"}},
			HasMore: true,
		}},
		candidates: []models.InboxUpdateCandidate{{TaskID: "update-task", SessionID: "update-session"}},
	}
	got, err := NewService(reader).ListUpdates(context.Background(), "workspace", "user")
	if err == nil || got.Count != 0 || len(got.Items) != 0 {
		t.Fatalf("result=%+v err=%v, want an empty error result", got, err)
	}
	if reader.candidateOptions.Limit != 0 {
		t.Fatalf("update candidates were queried despite an incomplete Needs you source: %+v", reader.candidateOptions)
	}
}

func TestMarkUpdatesReadValidatesWorkspaceAndMarksSuppliedMessages(t *testing.T) {
	reader := &updateReaderStub{readerStub: &readerStub{tasks: []*models.Task{{ID: "task-1", WorkspaceID: "workspace"}, {ID: "task-2", WorkspaceID: "other"}}}}
	marker := &sessionReadMarkerStub{sessions: map[string]*models.TaskSession{
		"session-1": {ID: "session-1", TaskID: "task-1"},
		"session-2": {ID: "session-2", TaskID: "task-2"},
	}}
	service := NewService(reader)
	service.SetSessionReadMarker(marker)

	if err := service.MarkUpdatesRead(context.Background(), "workspace", []UpdateRead{{SessionID: "session-1", MessageID: "message-1"}}); err != nil {
		t.Fatal(err)
	}
	if len(marker.marked) != 1 || marker.marked[0] != (UpdateRead{SessionID: "session-1", MessageID: "message-1"}) {
		t.Fatalf("marked = %+v", marker.marked)
	}
	if err := service.MarkUpdatesRead(context.Background(), "workspace", []UpdateRead{{SessionID: "session-2", MessageID: "message-2"}}); !errors.Is(err, ErrInvalidUpdatesRead) {
		t.Fatalf("foreign workspace error = %v, want ErrInvalidUpdatesRead", err)
	}
	if err := service.MarkUpdatesRead(context.Background(), "workspace", []UpdateRead{{SessionID: "session-1", MessageID: "message-1"}, {SessionID: "session-1", MessageID: "message-2"}}); !errors.Is(err, ErrInvalidUpdatesRead) {
		t.Fatalf("duplicate session error = %v, want ErrInvalidUpdatesRead", err)
	}
	if len(marker.marked) != 1 {
		t.Fatalf("invalid batches reached the marker: %+v", marker.marked)
	}
}
