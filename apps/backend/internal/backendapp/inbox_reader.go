package backendapp

import (
	"context"
	"time"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/statussummary"
)

type inboxReaderAdapter struct {
	tasks taskInboxReader
	repo  inboxRepositoryReader
}

type taskInboxReader interface {
	ListPendingInteractions(context.Context, models.PendingInteractionFilter) ([]*models.Interaction, error)
	GetTasksByIDs(context.Context, []string) ([]*models.Task, error)
}

type inboxRepositoryReader interface {
	ListUnresolvedClarificationBundles(context.Context, models.ListClarificationBundlesOptions) (*models.ClarificationBundlePage, error)
	CountHiddenClarificationBundles(context.Context, models.ListClarificationBundlesOptions) (models.ClarificationInboxHiddenSummary, error)
	ListOpenWorkspaceRecoveryBlocks(context.Context, models.ListWorkspaceRecoveryBlocksOptions) ([]models.WorkspaceRecoveryBlockSummary, bool, error)
	ListFailedInboxTasks(context.Context, models.ListFailedInboxOptions) (*models.FailedInboxPage, error)
	ListUnansweredClarificationBundles(context.Context, models.ListUnansweredClarificationsOptions) (*models.ClarificationBundlePage, error)
	CountUnansweredClarificationBundles(context.Context, models.ListUnansweredClarificationsOptions) (int, error)
	FindMessagesByPendingIDs(context.Context, []string) (map[string][]*models.Message, error)
	GetClarificationInboxSidecarStates(context.Context, string, []string) (map[string]models.ClarificationInboxHiddenBundle, error)
	UpsertClarificationInboxSidecar(context.Context, string, string, models.ClarificationSidecarState, *time.Time, time.Time) error
	DeleteClarificationInboxSidecar(context.Context, string, string) error
	ListInboxItemSidecars(context.Context, string, string, time.Time) ([]models.InboxItemSidecar, error)
	UpsertInboxItemSidecar(context.Context, models.InboxItemSidecar, time.Time) error
	DeleteInboxItemSidecar(context.Context, string, string, models.InboxItemKind, string) error
	ListInboxUpdateCandidates(context.Context, models.ListInboxUpdateCandidatesOptions) ([]models.InboxUpdateCandidate, bool, error)
	ListSessionUnreadState(context.Context, []string) (map[string]statussummary.SessionUnreadState, error)
}

func (a inboxReaderAdapter) ListPendingInteractions(ctx context.Context, filter models.PendingInteractionFilter) ([]*models.Interaction, error) {
	return a.tasks.ListPendingInteractions(ctx, filter)
}

func (a inboxReaderAdapter) GetTasksByIDs(ctx context.Context, ids []string) ([]*models.Task, error) {
	return a.tasks.GetTasksByIDs(ctx, ids)
}

func (a inboxReaderAdapter) ListOpenWorkspaceRecoveryBlocks(ctx context.Context, opts models.ListWorkspaceRecoveryBlocksOptions) ([]models.WorkspaceRecoveryBlockSummary, bool, error) {
	return a.repo.ListOpenWorkspaceRecoveryBlocks(ctx, opts)
}

func (a inboxReaderAdapter) ListUnresolvedClarificationBundles(ctx context.Context, opts models.ListClarificationBundlesOptions) (*models.ClarificationBundlePage, error) {
	return a.repo.ListUnresolvedClarificationBundles(ctx, opts)
}

func (a inboxReaderAdapter) CountHiddenClarificationBundles(ctx context.Context, opts models.ListClarificationBundlesOptions) (models.ClarificationInboxHiddenSummary, error) {
	return a.repo.CountHiddenClarificationBundles(ctx, opts)
}

func (a inboxReaderAdapter) ListFailedInboxTasks(ctx context.Context, opts models.ListFailedInboxOptions) (*models.FailedInboxPage, error) {
	return a.repo.ListFailedInboxTasks(ctx, opts)
}

func (a inboxReaderAdapter) ListUnansweredClarificationBundles(ctx context.Context, opts models.ListUnansweredClarificationsOptions) (*models.ClarificationBundlePage, error) {
	return a.repo.ListUnansweredClarificationBundles(ctx, opts)
}

func (a inboxReaderAdapter) CountUnansweredClarificationBundles(ctx context.Context, opts models.ListUnansweredClarificationsOptions) (int, error) {
	return a.repo.CountUnansweredClarificationBundles(ctx, opts)
}

func (a inboxReaderAdapter) FindMessagesByPendingIDs(ctx context.Context, ids []string) (map[string][]*models.Message, error) {
	return a.repo.FindMessagesByPendingIDs(ctx, ids)
}

func (a inboxReaderAdapter) GetClarificationInboxSidecarStates(ctx context.Context, userID string, ids []string) (map[string]models.ClarificationInboxHiddenBundle, error) {
	return a.repo.GetClarificationInboxSidecarStates(ctx, userID, ids)
}

func (a inboxReaderAdapter) UpsertClarificationInboxSidecar(ctx context.Context, userID, pendingID string, state models.ClarificationSidecarState, snoozeUntil *time.Time, now time.Time) error {
	return a.repo.UpsertClarificationInboxSidecar(ctx, userID, pendingID, state, snoozeUntil, now)
}

func (a inboxReaderAdapter) DeleteClarificationInboxSidecar(ctx context.Context, userID, pendingID string) error {
	return a.repo.DeleteClarificationInboxSidecar(ctx, userID, pendingID)
}

func (a inboxReaderAdapter) ListInboxItemSidecars(ctx context.Context, userID, workspaceID string, now time.Time) ([]models.InboxItemSidecar, error) {
	return a.repo.ListInboxItemSidecars(ctx, userID, workspaceID, now)
}

func (a inboxReaderAdapter) UpsertInboxItemSidecar(ctx context.Context, entry models.InboxItemSidecar, now time.Time) error {
	return a.repo.UpsertInboxItemSidecar(ctx, entry, now)
}

func (a inboxReaderAdapter) DeleteInboxItemSidecar(ctx context.Context, userID, workspaceID string, kind models.InboxItemKind, key string) error {
	return a.repo.DeleteInboxItemSidecar(ctx, userID, workspaceID, kind, key)
}

func (a inboxReaderAdapter) ListInboxUpdateCandidates(ctx context.Context, options models.ListInboxUpdateCandidatesOptions) ([]models.InboxUpdateCandidate, bool, error) {
	return a.repo.ListInboxUpdateCandidates(ctx, options)
}

func (a inboxReaderAdapter) ListSessionUnreadState(ctx context.Context, sessionIDs []string) (map[string]statussummary.SessionUnreadState, error) {
	return a.repo.ListSessionUnreadState(ctx, sessionIDs)
}
