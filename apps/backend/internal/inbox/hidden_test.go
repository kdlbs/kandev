package inbox

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/task/models"
)

type sidecarStub struct {
	entries []models.InboxItemSidecar
}

func (s *sidecarStub) ListInboxItemSidecars(_ context.Context, userID, workspaceID string, now time.Time) ([]models.InboxItemSidecar, error) {
	var result []models.InboxItemSidecar
	for _, entry := range s.entries {
		if entry.UserID != userID || entry.WorkspaceID != workspaceID {
			continue
		}
		if entry.State == models.InboxItemSidecarSnoozed && (entry.SnoozeUntil == nil || !entry.SnoozeUntil.After(now)) {
			continue
		}
		result = append(result, entry)
	}
	return result, nil
}

func (s *sidecarStub) UpsertInboxItemSidecar(_ context.Context, entry models.InboxItemSidecar, _ time.Time) error {
	for i, old := range s.entries {
		if old.UserID == entry.UserID && old.Kind == entry.Kind && old.Key == entry.Key {
			s.entries[i] = entry
			return nil
		}
	}
	s.entries = append(s.entries, entry)
	return nil
}

func (s *sidecarStub) DeleteInboxItemSidecar(_ context.Context, userID, workspaceID string, kind models.InboxItemKind, key string) error {
	kept := s.entries[:0]
	for _, entry := range s.entries {
		if entry.UserID == userID && entry.WorkspaceID == workspaceID && entry.Kind == kind && entry.Key == key {
			continue
		}
		kept = append(kept, entry)
	}
	s.entries = kept
	return nil
}

func TestListViewHidesOnlyCurrentRevisionAndReportsWake(t *testing.T) {
	now := time.Now().UTC()
	currentAt := now.Add(-time.Hour)
	staleAt := now.Add(-2 * time.Hour)
	wake := now.Add(time.Hour)
	reader := &readerStub{failed: &models.FailedInboxPage{Rows: []models.FailedInboxTaskRow{
		{TaskID: "failed-current", SessionID: "session-current", FailureInstant: &currentAt},
		{TaskID: "failed-stale", SessionID: "session-current", FailureInstant: &staleAt},
		{TaskID: "failed-visible", SessionID: "session-visible", FailureInstant: timePtr(now.Add(-30 * time.Minute))},
	}}}
	store := &sidecarStub{entries: []models.InboxItemSidecar{
		{UserID: "user-a", WorkspaceID: "workspace-a", Kind: models.InboxItemKindFailed, Key: "failed-current",
			Revision: failedRevision("session-current", &currentAt), State: models.InboxItemSidecarSnoozed, SnoozeUntil: &wake},
		{UserID: "user-a", WorkspaceID: "workspace-a", Kind: models.InboxItemKindFailed, Key: "failed-stale",
			Revision: "old-session:old-failure", State: models.InboxItemSidecarDismissed},
		{UserID: "user-b", WorkspaceID: "workspace-a", Kind: models.InboxItemKindFailed, Key: "failed-stale",
			Revision: failedRevision("session-current", &staleAt), State: models.InboxItemSidecarDismissed},
	}}
	service := NewService(reader, store)
	visible := service.ListView(context.Background(), "workspace-a", "user-a", needsYouView)
	visibleTasks := map[string]bool{}
	for _, item := range visible.Items {
		visibleTasks[item.TaskID] = true
	}
	if len(visible.Items) != 2 || !visibleTasks["failed-stale"] || !visibleTasks["failed-visible"] {
		t.Fatalf("needs-you items = %+v, want changed revision and never-hidden item", visible.Items)
	}
	if visible.HiddenTotal != 1 || visible.NextWakeAt == nil || !visible.NextWakeAt.Equal(wake) {
		t.Fatalf("hidden summary = (%d, %v), want one item and %v", visible.HiddenTotal, visible.NextWakeAt, wake)
	}
	hidden := service.ListView(context.Background(), "workspace-a", "user-a", "hidden")
	if len(hidden.Items) != 1 || hidden.Items[0].TaskID != "failed-current" || hidden.Items[0].Hidden == nil {
		t.Fatalf("hidden items = %+v, want only current snoozed item", hidden.Items)
	}
}

func TestListHiddenReturnsAllSixtyItems(t *testing.T) {
	now := time.Now().UTC()
	reader := &readerStub{failed: &models.FailedInboxPage{}}
	store := &sidecarStub{}
	for i := 0; i < 60; i++ {
		id := fmt.Sprintf("failed-%02d", i)
		at := now.Add(-time.Duration(i+1) * time.Minute)
		reader.failed.Rows = append(reader.failed.Rows, models.FailedInboxTaskRow{TaskID: id, SessionID: "session-" + id, FailureInstant: &at})
		store.entries = append(store.entries, models.InboxItemSidecar{
			UserID: "user", WorkspaceID: "workspace", Kind: models.InboxItemKindFailed, Key: id,
			Revision: failedRevision("session-"+id, &at), State: models.InboxItemSidecarDismissed,
		})
	}
	got := NewService(reader, store).ListView(context.Background(), "workspace", "user", "hidden")
	if len(got.Items) != 60 || got.HiddenTotal != 60 {
		t.Fatalf("hidden result = %d items, total %d; want 60", len(got.Items), got.HiddenTotal)
	}
}

func TestNeedsYouFiltersSixtyHiddenItemsBeforeKeepingVisibleFailure(t *testing.T) {
	now := time.Now().UTC()
	reader := &readerStub{failed: &models.FailedInboxPage{}}
	store := &sidecarStub{}
	for i := 0; i < 60; i++ {
		id := fmt.Sprintf("failed-%02d", i)
		at := now.Add(-time.Duration(i+1) * time.Minute)
		reader.failed.Rows = append(reader.failed.Rows, models.FailedInboxTaskRow{TaskID: id, SessionID: "session-" + id, FailureInstant: &at})
		store.entries = append(store.entries, models.InboxItemSidecar{
			UserID: "user", WorkspaceID: "workspace", Kind: models.InboxItemKindFailed, Key: id,
			Revision: failedRevision("session-"+id, &at), State: models.InboxItemSidecarDismissed,
		})
	}
	visibleAt := now.Add(-time.Hour)
	reader.failed.Rows = append(reader.failed.Rows, models.FailedInboxTaskRow{TaskID: "visible", SessionID: "session-visible", FailureInstant: &visibleAt})

	got := NewService(reader, store).ListView(context.Background(), "workspace", "user", needsYouView)
	if got.HiddenTotal != 60 || len(got.Items) != 1 || got.Items[0].TaskID != "visible" {
		t.Fatalf("needs-you items = %+v, hidden_total = %d; want one visible item beside 60 hidden items", got.Items, got.HiddenTotal)
	}
}

func TestHideItemDismissesFailedTaskAtCurrentRevision(t *testing.T) {
	failureAt := time.Now().UTC().Add(-time.Hour)
	reader := &readerStub{failed: &models.FailedInboxPage{Rows: []models.FailedInboxTaskRow{{
		TaskID: "failed", SessionID: "session-failed", FailureInstant: &failureAt,
	}}}}
	store := &sidecarStub{}
	service := NewService(reader, store)
	revision := failedRevision("session-failed", &failureAt)
	if err := service.HideItem(context.Background(), "user", "workspace", "failed", "failed", revision, "dismissed", "", time.Now().UTC()); err != nil {
		t.Fatalf("dismiss failed task: %v", err)
	}
	if len(store.entries) != 1 || store.entries[0].State != models.InboxItemSidecarDismissed || store.entries[0].Revision != revision {
		t.Fatalf("failed sidecars = %+v, want dismissal at current revision", store.entries)
	}
}

func TestHideItemSnoozesAndRestoresRecovery(t *testing.T) {
	reader := &readerStub{blocks: []models.WorkspaceRecoveryBlockSummary{{BlockID: "block", TaskID: "task"}}}
	store := &sidecarStub{}
	service := NewService(reader, store)
	now := time.Now().UTC()
	if err := service.HideItem(context.Background(), "user", "workspace", "recovery", "block", "", "snoozed", "24h", now); err != nil {
		t.Fatalf("snooze recovery: %v", err)
	}
	if len(store.entries) != 1 || store.entries[0].Kind != models.InboxItemKindRecovery ||
		store.entries[0].SnoozeUntil == nil || !store.entries[0].SnoozeUntil.Equal(now.Add(24*time.Hour)) {
		t.Fatalf("recovery sidecars = %+v, want one 24-hour snooze", store.entries)
	}
	if got := service.ListView(context.Background(), "workspace", "user", needsYouView); len(got.Items) != 0 {
		t.Fatalf("needs-you items after snooze = %+v, want empty", got.Items)
	}
	if got := service.ListView(context.Background(), "workspace", "user", hiddenView); len(got.Items) != 1 || got.Items[0].Key != "block" {
		t.Fatalf("hidden items after snooze = %+v, want the recovery", got.Items)
	}
	if err := service.RestoreItem(context.Background(), "user", "workspace", "recovery", "block"); err != nil {
		t.Fatalf("restore recovery: %v", err)
	}
	if len(store.entries) != 0 {
		t.Fatalf("recovery sidecars after restore = %+v, want none", store.entries)
	}
	if got := service.ListView(context.Background(), "workspace", "user", needsYouView); len(got.Items) != 1 || got.Items[0].Key != "block" {
		t.Fatalf("needs-you items after restore = %+v, want recovery", got.Items)
	}
}

func TestRestoreGenericHiddenItemDeletesStaleSidecar(t *testing.T) {
	store := &sidecarStub{entries: []models.InboxItemSidecar{{
		UserID: "user", WorkspaceID: "workspace", Kind: models.InboxItemKindRecovery,
		Key: "removed-block", State: models.InboxItemSidecarDismissed,
	}}}
	service := NewService(&readerStub{}, store)
	if err := service.RestoreItem(context.Background(), "user", "workspace", recoveryItemKind, "removed-block"); err != nil {
		t.Fatalf("restore stale recovery sidecar: %v", err)
	}
	if len(store.entries) != 0 {
		t.Fatalf("sidecars after stale restore = %+v, want none", store.entries)
	}
}

func TestCurrentQuestionAndUnansweredItemsUseTargetedQueries(t *testing.T) {
	reader := &readerStub{
		questions: &models.ClarificationBundlePage{Bundles: []models.ClarificationBundleSummary{{
			PendingID: "question-target", SessionID: "session-question", TaskID: "task-question",
		}}},
		unanswered: &models.ClarificationBundlePage{Bundles: []models.ClarificationBundleSummary{{
			PendingID: "unanswered-target", SessionID: "session-unanswered", TaskID: "task-unanswered",
		}}},
		messages: map[string][]*models.Message{
			"question-target":   {{ID: "question-message"}},
			"unanswered-target": {{ID: "unanswered-message"}},
		},
	}
	service := NewService(reader)
	question, err := service.currentItem(context.Background(), "workspace", questionItemKind, "question-target")
	if err != nil || question.Key != "question-target" || reader.questionOptions.PendingID != "question-target" {
		t.Fatalf("targeted question = %+v, options=%+v, err=%v", question, reader.questionOptions, err)
	}
	unanswered, err := service.currentItem(context.Background(), "workspace", unansweredItemKind, "unanswered-target")
	if err != nil || unanswered.Key != "unanswered-target" || reader.unansweredOptions.PendingID != "unanswered-target" {
		t.Fatalf("targeted unanswered item = %+v, options=%+v, err=%v", unanswered, reader.unansweredOptions, err)
	}
}

func TestCurrentQuestionPropagatesSourceReadFailure(t *testing.T) {
	readErr := errors.New("question query failed")
	service := NewService(&readerStub{unresolvedErr: readErr})
	_, err := service.currentItem(context.Background(), "workspace", questionItemKind, "question")
	if !errors.Is(err, readErr) {
		t.Fatalf("currentItem error = %v, want source error", err)
	}
}

func TestListHiddenIncludesExistingQuestionSidecar(t *testing.T) {
	now := time.Now().UTC()
	wake := now.Add(time.Hour)
	reader := &readerStub{
		questions:           &models.ClarificationBundlePage{Bundles: []models.ClarificationBundleSummary{{PendingID: "pending-question", TaskID: "task-question"}}},
		messages:            map[string][]*models.Message{"pending-question": {{ID: "question-message"}}},
		hiddenQuestionCount: 1,
		clarificationStates: map[string]models.ClarificationInboxHiddenBundle{
			"pending-question": {PendingID: "pending-question", State: models.ClarificationSidecarSnoozed, SnoozeUntil: &wake},
		},
	}
	got := NewService(reader, &sidecarStub{}).ListView(context.Background(), "workspace", "user", "hidden")
	if len(got.Items) != 1 || got.Items[0].Kind != "question" || got.Items[0].Hidden == nil ||
		got.Items[0].Hidden.State != models.InboxItemSidecarSnoozed || got.NextWakeAt == nil || !got.NextWakeAt.Equal(wake) {
		t.Fatalf("hidden question = %+v, wake=%v", got.Items, got.NextWakeAt)
	}
	if reader.questionOptions.Sidecar == nil || !reader.questionOptions.Sidecar.Only {
		t.Fatalf("hidden question filter = %+v, want Only=true", reader.questionOptions.Sidecar)
	}
}

func TestNeedsYouKeepsVisiblePermissionAndRecoveryBesideHiddenItems(t *testing.T) {
	now := time.Now().UTC()
	wake := now.Add(time.Hour)
	reader := &readerStub{
		interactions: []*models.Interaction{
			{Kind: models.InteractionKindPermission, TaskID: "task-hidden", SessionID: "session-hidden", RequestID: "request-hidden"},
			{Kind: models.InteractionKindPermission, TaskID: "task-visible", SessionID: "session-visible", RequestID: "request-visible"},
		},
		blocks: []models.WorkspaceRecoveryBlockSummary{
			{BlockID: "block-hidden", TaskID: "task-hidden", CreatedAt: now},
			{BlockID: "block-visible", TaskID: "task-visible", CreatedAt: now.Add(time.Minute)},
		},
	}
	store := &sidecarStub{entries: []models.InboxItemSidecar{
		{UserID: "user", WorkspaceID: "workspace", Kind: models.InboxItemKindPermission, Key: "session-hidden:request-hidden",
			State: models.InboxItemSidecarSnoozed, SnoozeUntil: &wake},
		{UserID: "user", WorkspaceID: "workspace", Kind: models.InboxItemKindRecovery, Key: "block-hidden",
			State: models.InboxItemSidecarSnoozed, SnoozeUntil: &wake},
	}}
	service := NewService(reader, store)
	visible := service.ListView(context.Background(), "workspace", "user", needsYouView)
	if len(visible.Items) != 2 || visible.Items[0].Key != "session-visible:request-visible" || visible.Items[1].Key != "block-visible" {
		t.Fatalf("needs-you items = %+v, want the visible permission and recovery items", visible.Items)
	}
	hidden := service.ListView(context.Background(), "workspace", "user", hiddenView)
	if len(hidden.Items) != 2 || hidden.HiddenTotal != 2 {
		t.Fatalf("hidden items = %+v, total %d; want both snoozed items", hidden.Items, hidden.HiddenTotal)
	}
}

func TestHideItemSnoozesPermissionAndRejectsDismissal(t *testing.T) {
	reader := &readerStub{interactions: []*models.Interaction{{
		ID: "permission", Kind: models.InteractionKindPermission, TaskID: "task", SessionID: "session", RequestID: "request",
	}}}
	store := &sidecarStub{}
	service := NewService(reader, store)
	now := time.Now().UTC()
	if err := service.HideItem(context.Background(), "user", "workspace", "permission", "session:request", "", "snoozed", "1h", now); err != nil {
		t.Fatalf("HideItem permission snooze: %v", err)
	}
	if len(store.entries) != 1 || store.entries[0].SnoozeUntil == nil || !store.entries[0].SnoozeUntil.Equal(now.Add(time.Hour)) {
		t.Fatalf("sidecars = %+v, want one-hour snooze", store.entries)
	}
	if err := service.HideItem(context.Background(), "user", "workspace", "permission", "session:request", "", "dismissed", "", now); !errors.Is(err, ErrInvalidHiddenState) {
		t.Fatalf("permission dismissal error = %v, want invalid state", err)
	}
}

func TestHideItemUsesClarificationSidecarForQuestions(t *testing.T) {
	reader := &readerStub{
		questions:  &models.ClarificationBundlePage{Bundles: []models.ClarificationBundleSummary{{PendingID: "question", TaskID: "task-question"}}},
		unanswered: &models.ClarificationBundlePage{Bundles: []models.ClarificationBundleSummary{{PendingID: "unanswered", TaskID: "task-unanswered"}}},
		messages:   map[string][]*models.Message{"question": {{ID: "question-message"}}, "unanswered": {{ID: "unanswered-message"}}},
	}
	store := &sidecarStub{}
	service := NewService(reader, store)
	now := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)

	if err := service.HideItem(context.Background(), "user", "workspace", "question", "question", "", "dismissed", "", now); err != nil {
		t.Fatalf("dismiss question: %v", err)
	}
	if got := reader.clarificationWrites; len(got) != 1 || got[0].pendingID != "question" || got[0].state != models.ClarificationSidecarDismissed {
		t.Fatalf("question sidecar writes = %+v, want one dismissed legacy sidecar", got)
	}

	if err := service.HideItem(context.Background(), "user", "workspace", "unanswered", "unanswered", "", "snoozed", "4h", now); err != nil {
		t.Fatalf("snooze unanswered question: %v", err)
	}
	if got := reader.clarificationWrites; len(got) != 2 || got[1].pendingID != "unanswered" ||
		got[1].state != models.ClarificationSidecarSnoozed || got[1].snoozeUntil == nil || !got[1].snoozeUntil.Equal(now.Add(4*time.Hour)) {
		t.Fatalf("question sidecar writes = %+v, want a four-hour unanswered snooze", got)
	}
	if err := service.HideItem(context.Background(), "user", "workspace", "unanswered", "unanswered", "", "dismissed", "", now); !errors.Is(err, ErrInvalidHiddenState) {
		t.Fatalf("dismiss unanswered question error = %v, want invalid state", err)
	}
	if err := service.RestoreItem(context.Background(), "user", "workspace", "question", "question"); err != nil {
		t.Fatalf("restore question: %v", err)
	}
	if len(reader.clarificationDeletes) != 1 || reader.clarificationDeletes[0] != "question" {
		t.Fatalf("question sidecar deletes = %v, want question", reader.clarificationDeletes)
	}
	if len(store.entries) != 0 {
		t.Fatal("question state must not be written to the new generic sidecar")
	}
}
