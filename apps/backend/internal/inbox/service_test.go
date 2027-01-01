package inbox

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/task/models"
)

type readerStub struct {
	tasks                 []*models.Task
	interactions          []*models.Interaction
	interactionErr        error
	questions             *models.ClarificationBundlePage
	questionOptions       models.ListClarificationBundlesOptions
	questionListLimit     int
	messages              map[string][]*models.Message
	blocks                []models.WorkspaceRecoveryBlockSummary
	blockErr              error
	recoveryOptions       models.ListWorkspaceRecoveryBlocksOptions
	recoveryBatchSizes    []int
	unresolvedErr         error
	failed                *models.FailedInboxPage
	failedErr             error
	unanswered            *models.ClarificationBundlePage
	unansweredErr         error
	unansweredOptions     models.ListUnansweredClarificationsOptions
	hiddenQuestionCount   int
	hiddenUnansweredCount int
	clarificationStates   map[string]models.ClarificationInboxHiddenBundle
	clarificationStateErr error
	clarificationWrites   []clarificationSidecarWrite
	clarificationDeletes  []string
}

type clarificationSidecarWrite struct {
	userID      string
	pendingID   string
	state       models.ClarificationSidecarState
	snoozeUntil *time.Time
}

func (r *readerStub) ListPendingInteractions(_ context.Context, filter models.PendingInteractionFilter) ([]*models.Interaction, error) {
	if r.interactionErr != nil {
		return nil, r.interactionErr
	}
	if len(filter.Kinds) == 0 {
		return r.interactions, nil
	}
	filtered := make([]*models.Interaction, 0)
	for _, interaction := range r.interactions {
		if interaction == nil || string(interaction.Kind) != filter.Kinds[0] {
			continue
		}
		if len(filter.ItemKeys) > 0 && !containsString(filter.ItemKeys, interaction.SessionID+":"+interaction.RequestID) {
			continue
		}
		filtered = append(filtered, interaction)
	}
	if filter.Limit > 0 && len(filtered) > filter.Limit {
		filtered = filtered[:filter.Limit]
	}
	return filtered, nil
}
func (r *readerStub) ListOpenWorkspaceRecoveryBlocks(_ context.Context, options models.ListWorkspaceRecoveryBlocksOptions) ([]models.WorkspaceRecoveryBlockSummary, bool, error) {
	r.recoveryOptions = options
	r.recoveryBatchSizes = append(r.recoveryBatchSizes, len(options.BlockIDs))
	blocks := r.blocks
	if len(options.BlockIDs) > 0 {
		filtered := make([]models.WorkspaceRecoveryBlockSummary, 0)
		for _, block := range blocks {
			if containsString(options.BlockIDs, block.BlockID) {
				filtered = append(filtered, block)
			}
		}
		blocks = filtered
	}
	more := len(blocks) > options.Limit
	if more {
		blocks = blocks[:options.Limit]
	}
	return blocks, more, r.blockErr
}
func (r *readerStub) ListFailedInboxTasks(_ context.Context, options models.ListFailedInboxOptions) (*models.FailedInboxPage, error) {
	if r.failed == nil {
		return nil, r.failedErr
	}
	page := *r.failed
	page.Rows = append([]models.FailedInboxTaskRow(nil), r.failed.Rows...)
	if len(options.TaskIDs) > 0 {
		filtered := make([]models.FailedInboxTaskRow, 0)
		for _, row := range page.Rows {
			if containsString(options.TaskIDs, row.TaskID) {
				filtered = append(filtered, row)
			}
		}
		page.Rows = filtered
	}
	if options.Limit > 0 && len(page.Rows) > options.Limit {
		page.Rows = page.Rows[:options.Limit]
		page.HasMore = true
	}
	return &page, r.failedErr
}
func (r *readerStub) ListUnresolvedClarificationBundles(_ context.Context, options models.ListClarificationBundlesOptions) (*models.ClarificationBundlePage, error) {
	r.questionOptions = options
	r.questionListLimit = options.Limit
	if r.unresolvedErr != nil {
		return nil, r.unresolvedErr
	}
	if r.questions == nil {
		return &models.ClarificationBundlePage{}, nil
	}
	if options.PendingID != "" {
		page := &models.ClarificationBundlePage{}
		for _, bundle := range r.questions.Bundles {
			if bundle.PendingID == options.PendingID {
				page.Bundles = append(page.Bundles, bundle)
			}
		}
		return page, nil
	}
	return r.questions, nil
}
func (r *readerStub) ListUnansweredClarificationBundles(_ context.Context, options models.ListUnansweredClarificationsOptions) (*models.ClarificationBundlePage, error) {
	r.unansweredOptions = options
	if r.unansweredErr != nil {
		return nil, r.unansweredErr
	}
	if r.unanswered == nil || options.PendingID == "" {
		return r.unanswered, nil
	}
	page := &models.ClarificationBundlePage{}
	for _, bundle := range r.unanswered.Bundles {
		if bundle.PendingID == options.PendingID {
			page.Bundles = append(page.Bundles, bundle)
		}
	}
	return page, nil
}
func (r *readerStub) CountHiddenClarificationBundles(context.Context, models.ListClarificationBundlesOptions) (models.ClarificationInboxHiddenSummary, error) {
	return models.ClarificationInboxHiddenSummary{HiddenCount: r.hiddenQuestionCount}, nil
}
func (r *readerStub) CountUnansweredClarificationBundles(context.Context, models.ListUnansweredClarificationsOptions) (int, error) {
	return r.hiddenUnansweredCount, nil
}
func (r *readerStub) FindMessagesByPendingIDs(context.Context, []string) (map[string][]*models.Message, error) {
	return r.messages, nil
}
func (r *readerStub) GetClarificationInboxSidecarStates(_ context.Context, _ string, ids []string) (map[string]models.ClarificationInboxHiddenBundle, error) {
	states := make(map[string]models.ClarificationInboxHiddenBundle)
	if r.clarificationStateErr != nil {
		return states, r.clarificationStateErr
	}
	for _, id := range ids {
		if state, ok := r.clarificationStates[id]; ok {
			states[id] = state
		}
	}
	return states, nil
}

func TestListHiddenKeepsGenericItemsWhenClarificationSidecarReadFails(t *testing.T) {
	reader := &readerStub{
		questions:             &models.ClarificationBundlePage{Bundles: []models.ClarificationBundleSummary{{PendingID: "question", TaskID: "task-question"}}},
		messages:              map[string][]*models.Message{"question": {{ID: "question-message"}}},
		clarificationStateErr: errors.New("question sidecar read failed"),
		failed: &models.FailedInboxPage{Rows: []models.FailedInboxTaskRow{{
			TaskID: "failed", SessionID: "failed-session", FailureInstant: timePtr(time.Now().UTC()),
		}}},
	}
	sidecars := &sidecarStub{entries: []models.InboxItemSidecar{{
		UserID: "user", WorkspaceID: "workspace", Kind: models.InboxItemKindFailed, Key: "failed",
		Revision: failedRevision("failed-session", reader.failed.Rows[0].FailureInstant),
		State:    models.InboxItemSidecarDismissed,
	}}}

	got := NewService(reader, sidecars).ListView(context.Background(), "workspace", "user", hiddenView)
	if len(got.Items) != 1 || got.Items[0].Kind != failedItemKind {
		t.Fatalf("hidden items = %+v, want the loaded failed item retained", got.Items)
	}
	if got.Sources["questions"].Status != sourceUnavailable || got.Sources["unanswered"].Status != sourceUnavailable {
		t.Fatalf("question source statuses = %+v, want both unavailable", got.Sources)
	}
}
func (r *readerStub) UpsertClarificationInboxSidecar(_ context.Context, userID, pendingID string, state models.ClarificationSidecarState, snoozeUntil *time.Time, _ time.Time) error {
	r.clarificationWrites = append(r.clarificationWrites, clarificationSidecarWrite{
		userID: userID, pendingID: pendingID, state: state, snoozeUntil: snoozeUntil,
	})
	return nil
}
func (r *readerStub) DeleteClarificationInboxSidecar(_ context.Context, _, pendingID string) error {
	r.clarificationDeletes = append(r.clarificationDeletes, pendingID)
	return nil
}
func (r *readerStub) GetTasksByIDs(_ context.Context, ids []string) ([]*models.Task, error) {
	if len(ids) == 0 {
		return r.tasks, nil
	}
	matched := make([]*models.Task, 0, len(ids))
	for _, task := range r.tasks {
		if task != nil && containsString(ids, task.ID) {
			matched = append(matched, task)
		}
	}
	return matched, nil
}

func containsString(values []string, value string) bool {
	for _, candidate := range values {
		if candidate == value {
			return true
		}
	}
	return false
}

func TestListCombinesSourcesAndSuppressesFailedTaskWithBlockingItem(t *testing.T) {
	now := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	reader := &readerStub{
		interactions: []*models.Interaction{{ID: "question-1", Kind: models.InteractionKindClarification, TaskID: "task-1", CreatedAt: now},
			{ID: "permission-1", Kind: models.InteractionKindPermission, TaskID: "task-2", SessionID: "session-2", RequestID: "request-2", CreatedAt: now.Add(time.Minute)}},
		questions: &models.ClarificationBundlePage{Bundles: []models.ClarificationBundleSummary{{PendingID: "question-1", TaskID: "task-1", CreatedAt: now}}},
		blocks:    []models.WorkspaceRecoveryBlockSummary{{BlockID: "block-1", TaskID: "task-3", CreatedAt: now.Add(-time.Minute)}},
		failed: &models.FailedInboxPage{Rows: []models.FailedInboxTaskRow{
			{TaskID: "task-1"}, {TaskID: "task-4", FailureInstant: timePtr(now.Add(2 * time.Minute))},
			{TaskID: "task-5", SessionID: "session-5", FailureInstant: timePtr(now.Add(3 * time.Minute))},
		}},
		unanswered: &models.ClarificationBundlePage{Bundles: []models.ClarificationBundleSummary{{PendingID: "unanswered-5", TaskID: "task-5", CreatedAt: now.Add(4 * time.Minute)}}},
		messages:   map[string][]*models.Message{"question-1": {{ID: "question-message"}}, "unanswered-5": {{ID: "unanswered-message"}}},
	}
	got := NewService(reader).List(context.Background(), "workspace-1", "user-1")
	if got.Sources["questions"].Status != "ok" || got.Sources["permissions"].Status != "ok" || got.Sources["recovery"].Status != "ok" {
		t.Fatalf("source status = %+v", got.Sources)
	}
	if len(got.Sources) != 5 {
		t.Fatalf("source statuses = %+v, want only the five canonical sources", got.Sources)
	}
	if len(got.Items) != 6 {
		t.Fatalf("items = %+v, want three blocking items and three waiting items", got.Items)
	}
	for _, item := range got.Items {
		if item.Kind == "failed" && item.TaskID == "task-1" {
			t.Fatal("failed task with a blocking question should be suppressed")
		}
	}
	if got.Items[0].Kind != "recovery" || got.Items[3].Kind != "failed" || got.Items[3].TaskID != "task-5" || got.Items[4].TaskID != "task-4" || got.Items[5].Kind != "unanswered" {
		t.Fatalf("ordered items = %+v; want blocking oldest-first, then failed newest-first, then unanswered", got.Items)
	}
	if reader.questionOptions.WorkspaceID != "workspace-1" || !reader.questionOptions.Unscoped || reader.questionOptions.Sidecar == nil || reader.questionOptions.Sidecar.UserID != "user-1" {
		t.Fatalf("question options = %+v, want workspace and user sidecar filtering", reader.questionOptions)
	}
	if !reader.recoveryOptions.ExcludeArchivedTasks {
		t.Fatalf("recovery options = %+v, want archived tasks excluded", reader.recoveryOptions)
	}
	if reader.unansweredOptions.Sidecar == nil || reader.unansweredOptions.Sidecar.UserID != "user-1" {
		t.Fatalf("unanswered options = %+v, want user sidecar filtering", reader.unansweredOptions)
	}
	if got.Items[2].Kind != "permission" || got.Items[2].Key != "session-2:request-2" {
		t.Fatalf("permission item = %+v, want session and request identity", got.Items[2])
	}
	if got.Items[3].Revision != "session-5:2026-12-31T12:03:00Z" {
		t.Fatalf("failed item revision = %q, want selected session and failure instant", got.Items[3].Revision)
	}
}

func TestListKeepsFailedTaskWhenBlockingSourceUnavailable(t *testing.T) {
	reader := &readerStub{blockErr: errors.New("recovery query failed"), failed: &models.FailedInboxPage{Rows: []models.FailedInboxTaskRow{{TaskID: "task-1"}}}}
	got := NewService(reader).List(context.Background(), "workspace-1", "user-1")
	if got.Sources["recovery"].Status != "unavailable" {
		t.Fatalf("recovery source = %+v, want unavailable", got.Sources["recovery"])
	}
	if len(got.Items) != 1 || got.Items[0].Kind != "failed" {
		t.Fatalf("items = %+v, want failed task retained", got.Items)
	}
}

func timePtr(value time.Time) *time.Time { return &value }

func TestListBoundsQuestionSourceAndSetsHasMore(t *testing.T) {
	reader := &readerStub{questions: &models.ClarificationBundlePage{HasMore: true}}
	for i := 0; i < defaultLimit; i++ {
		pendingID := fmt.Sprintf("question-%d", i)
		reader.questions.Bundles = append(reader.questions.Bundles, models.ClarificationBundleSummary{PendingID: pendingID})
		reader.messages = appendQuestionMessages(reader.messages, pendingID)
	}
	got := NewService(reader).List(context.Background(), "workspace-1", "user-1")
	if len(got.Items) != defaultLimit {
		t.Fatalf("item count = %d, want %d", len(got.Items), defaultLimit)
	}
	if !got.Sources["questions"].HasMore {
		t.Fatal("questions has_more = false, want true")
	}
	if reader.questionListLimit != defaultLimit {
		t.Fatalf("question source limit = %d, want %d", reader.questionListLimit, defaultLimit)
	}
}

func appendQuestionMessages(messages map[string][]*models.Message, pendingID string) map[string][]*models.Message {
	if messages == nil {
		messages = make(map[string][]*models.Message)
	}
	messages[pendingID] = []*models.Message{{ID: "message-" + pendingID}}
	return messages
}

func TestListSanitizesFailedReasonBeforeReturningDetail(t *testing.T) {
	reader := &readerStub{failed: &models.FailedInboxPage{Rows: []models.FailedInboxTaskRow{{TaskID: "failed-1", Reason: string([]byte{0xff})}}}}
	got := NewService(reader).List(context.Background(), "workspace-1", "user-1")
	for _, item := range got.Items {
		if item.Kind == "failed" {
			detail, ok := item.Detail.(failedDetail)
			if !ok || detail.Reason != "�" {
				t.Fatalf("failed detail = %#v, want sanitized reason", item.Detail)
			}
			return
		}
	}
	t.Fatal("failed task was not returned")
}

func TestListUnansweredFailureDoesNotPreventBlockingFailedSuppression(t *testing.T) {
	reader := &readerStub{
		questions:     &models.ClarificationBundlePage{Bundles: []models.ClarificationBundleSummary{{PendingID: "question-1", TaskID: "task-1"}}},
		messages:      map[string][]*models.Message{"question-1": {{ID: "question-message"}}},
		failed:        &models.FailedInboxPage{Rows: []models.FailedInboxTaskRow{{TaskID: "task-1"}}},
		unansweredErr: errors.New("unanswered source down"),
	}
	got := NewService(reader).List(context.Background(), "workspace-1", "user-1")
	if got.Sources["unanswered"].Status != "unavailable" {
		t.Fatalf("unanswered source = %+v, want unavailable", got.Sources["unanswered"])
	}
	for _, item := range got.Items {
		if item.Kind == "failed" {
			t.Fatal("visible blocking question should suppress the failed item even when unanswered source is unavailable")
		}
	}
}
