package backendapp

import (
	"context"
	"errors"
	"testing"

	"github.com/jmoiron/sqlx"
	_ "github.com/mattn/go-sqlite3"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/notifications/models"
	"github.com/kandev/kandev/internal/notifications/providers"
	notificationservice "github.com/kandev/kandev/internal/notifications/service"
	notificationstore "github.com/kandev/kandev/internal/notifications/store"
	userstore "github.com/kandev/kandev/internal/user/store"
)

type permissionRequestEventPayload struct {
	TaskID               string `json:"task_id"`
	SessionID            string `json:"session_id"`
	PendingID            string `json:"pending_id"`
	AutoApprovedOptionID string `json:"auto_approved_option_id,omitempty"`
	AutoApprovalPending  bool   `json:"auto_approval_pending,omitempty"`
}

func TestPermissionNotificationOccurrenceAcceptsTypedAndMapPayloads(t *testing.T) {
	typed := permissionRequestEventPayload{TaskID: "t1", SessionID: "s1", PendingID: "p1"}
	asMap := map[string]interface{}{"task_id": "t1", "session_id": "s1", "pending_id": "p1"}
	for name, data := range map[string]any{"struct": typed, "map": asMap} {
		taskID, sessionID, pendingID, ok := permissionNotificationOccurrence(data)
		if !ok || taskID != "t1" || sessionID != "s1" || pendingID != "p1" {
			t.Errorf("%s: got %q %q %q %v", name, taskID, sessionID, pendingID, ok)
		}
	}
}

func TestPermissionNotificationOccurrenceSkipsAutoAnsweredAndIncomplete(t *testing.T) {
	cases := map[string]permissionRequestEventPayload{
		"auto approved": {TaskID: "t1", SessionID: "s1", PendingID: "p1", AutoApprovedOptionID: "allow"},
		"auto pending":  {TaskID: "t1", SessionID: "s1", PendingID: "p1", AutoApprovalPending: true},
		"no pending id": {TaskID: "t1", SessionID: "s1"},
		"no session":    {TaskID: "t1", PendingID: "p1"},
	}
	for name, payload := range cases {
		if _, _, _, ok := permissionNotificationOccurrence(payload); ok {
			t.Errorf("%s: must not notify", name)
		}
	}
}

func TestFailedSessionOccurrenceFiresOnlyOnTransitionIntoFailed(t *testing.T) {
	event := func(old, next, updated string) *bus.Event {
		return &bus.Event{ID: "evt-1", Data: map[string]interface{}{
			"task_id": "t1", "session_id": "s1", "old_state": old, "new_state": next, "updated_at": updated,
		}}
	}
	taskID, sessionID, occurrence, ok := failedSessionOccurrence(event("RUNNING", "FAILED", "2026-01-01T00:00:00Z"))
	if !ok || taskID != "t1" || sessionID != "s1" || occurrence != "s1:failed:2026-01-01T00:00:00Z" {
		t.Fatalf("got %q %q %q %v", taskID, sessionID, occurrence, ok)
	}
	if _, _, occ, _ := failedSessionOccurrence(event("RUNNING", "FAILED", "2026-02-02T00:00:00Z")); occ == occurrence {
		t.Error("separate failures of one session must produce distinct occurrence IDs")
	}
	if _, _, occ, ok := failedSessionOccurrence(event("RUNNING", "FAILED", "")); !ok || occ != "s1:failed:evt-1" {
		t.Errorf("missing updated_at should fall back to the event id, got %q %v", occ, ok)
	}
	for name, e := range map[string]*bus.Event{
		"already failed": event("FAILED", "FAILED", "x"),
		"other state":    event("RUNNING", "COMPLETED", "x"),
	} {
		if _, _, _, ok := failedSessionOccurrence(e); ok {
			t.Errorf("%s: must not notify", name)
		}
	}
}

type turnFailureCapture struct {
	messages []providers.Message
	err      error
}

func (*turnFailureCapture) Available() bool                       { return true }
func (*turnFailureCapture) Validate(map[string]interface{}) error { return nil }
func (c *turnFailureCapture) Send(_ context.Context, m providers.Message) error {
	if c.err == nil {
		c.messages = append(c.messages, m)
	}
	return c.err
}

func TestResumableTurnDelivery(t *testing.T) {
	ctx := context.Background()
	db, err := sqlx.Open("sqlite3", ":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	db.SetMaxOpenConns(1)
	repo, cleanup, err := notificationstore.Provide(ctx, db, db)
	require.NoError(t, err)
	t.Cleanup(func() { _ = cleanup() })
	log, err := logger.NewFromZap(zap.NewNop())
	require.NoError(t, err)
	capture := &turnFailureCapture{}
	start := func() (*notificationservice.Service, *bus.MemoryEventBus) {
		svc := notificationservice.NewService(repo, nil, nil, log, nil, false)
		svc.RegisterProvider(models.ProviderTypeApprise, capture)
		b := bus.NewMemoryEventBus(log)
		t.Cleanup(b.Close)
		subscribeSessionAttentionNotifications(b, svc, log)
		return svc, b
	}
	svc, b := start()
	for _, p := range []struct {
		name    string
		enabled bool
		events  []string
	}{
		{"both", true, []string{"session.failed", "session.turn_finished"}},
		{"disabled", false, []string{"session.failed"}},
		{"success", true, []string{"session.turn_finished"}},
	} {
		_, err = svc.CreateProvider(ctx, userstore.DefaultUserID, p.name, models.ProviderTypeApprise, map[string]interface{}{}, p.enabled, p.events)
		require.NoError(t, err)
	}
	const subject = "task_session.turn_failed"
	publish := func(task, session, turn string) {
		require.NoError(t, b.Publish(ctx, subject, bus.NewEvent(subject, "test", map[string]any{"task_id": task, "session_id": session, "turn_id": turn, "error": "private"})))
	}
	publish("", "s", "a")
	publish("t", "", "a")
	publish("t", "s", "a")
	publish("t", "s", "a")
	require.Len(t, capture.messages, 1)
	_, b = start()
	publish("t", "s", "a")
	capture.err = errors.New("offline")
	publish("t", "s", "b")
	capture.err = nil
	publish("t", "s", "b")
	require.Len(t, capture.messages, 2)
	for _, m := range capture.messages {
		require.Equal(t, "session.failed", m.EventType)
		require.Contains(t, m.Body, "resume")
		require.NotContains(t, m.Body, "private")
	}
	var ids []string
	require.NoError(t, db.Select(&ids, "SELECT occurrence_id FROM notification_deliveries WHERE task_session_id = 's' ORDER BY occurrence_id"))
	require.Equal(t, []string{"s:turn_failed:a", "s:turn_failed:b"}, ids)

	// A failure without a turn ID uses the envelope identity.
	event := bus.NewEvent(subject, "test", map[string]string{"task_id": "t", "session_id": "s"})
	require.NoError(t, b.Publish(ctx, subject, event))
	require.NoError(t, b.Publish(ctx, subject, event))
	require.Len(t, capture.messages, 3)
	require.Equal(t, "s:turn_failed:"+event.ID, capture.messages[2].OccurrenceID)
	event.ID = ""
	require.NoError(t, b.Publish(ctx, subject, event))
	require.Len(t, capture.messages, 3)
}
