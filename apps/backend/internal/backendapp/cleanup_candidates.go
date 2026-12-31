package backendapp

import (
	"context"
	"errors"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/system/cleanup"
	tasksqlite "github.com/kandev/kandev/internal/task/repository/sqlite"
)

// cleanupCandidatesAdapter maps the system coordinator's narrow review
// contract onto the task-owned repository candidate queries and writers.
type cleanupCandidatesAdapter struct {
	repo *tasksqlite.Repository
}

var _ cleanup.CleanupCandidates = cleanupCandidatesAdapter{}
var _ cleanup.CleanupCapabilities = cleanupCandidatesAdapter{}

func (a cleanupCandidatesAdapter) Capabilities(_ context.Context) []cleanup.CategoryCapability {
	capabilities := cleanup.AllCategoryCapabilities()
	if a.repo == nil {
		for index := range capabilities {
			capabilities[index].Available = false
			capabilities[index].Reason = "unsupported"
		}
		return capabilities
	}
	for index := range capabilities {
		if capabilities[index].ID == cleanup.CategoryDeliveryData {
			capabilities[index].Available = false
			capabilities[index].Reason = "safe_identity_unavailable"
		}
	}
	return capabilities
}

func (a cleanupCandidatesAdapter) PreviewPage(
	ctx context.Context,
	selection cleanup.NormalizedSelection,
	cursor cleanup.Cursor,
	upper cleanup.UpperBounds,
	limits cleanup.PageLimits,
) (cleanup.CandidatePage, error) {
	if a.repo == nil {
		return cleanup.CandidatePage{}, errors.New("unsupported")
	}
	cutoffs := map[string]time.Time{}
	var categories []string
	for _, category := range selection.Categories {
		if category.Enabled {
			cutoffs[category.ID] = category.Cutoff
			categories = append(categories, category.ID)
		}
	}
	request := tasksqlite.CleanupPreviewRequest{
		Scope: string(selection.Scope), Cutoffs: cutoffs,
		Categories: categories,
		Cursor:     cleanupCursorToRepository(cursor),
		Upper:      cleanupUpperToRepository(upper),
		Limit:      limits.MaxRows, ByteLimit: limits.MaxBytes,
		Now: time.Now().UTC(), RuleSetVersion: selection.RuleSetVersion,
	}
	result, err := a.repo.PreviewCleanupPage(ctx, request)
	if err != nil {
		if errors.Is(err, tasksqlite.ErrCleanupDatabaseChanged) {
			return cleanup.CandidatePage{}, errors.New("database_changed")
		}
		return cleanup.CandidatePage{}, err
	}
	page := cleanup.CandidatePage{
		Next: repoCursorToCleanup(result.Next), Done: result.Done,
		Partial: result.Partial, LimitReached: result.Partial,
		Skipped: result.Skipped, Upper: repositoryUpperToCleanup(result.Upper),
		UnavailableCategories: result.Unavailable,
	}
	for _, item := range result.Items {
		page.Items = append(page.Items, cleanup.CandidateItem{
			Category: item.Category, Key: item.Key, TaskID: item.TaskID, Owner: item.Owner,
			Version: item.Version, Bytes: item.Bytes, AllocatedBytes: item.AllocatedBytes,
			ExternalBytes: item.ExternalBytes, RefOID: item.RefOID,
		})
	}
	return page, nil
}

func (a cleanupCandidatesAdapter) ApplyPage(
	ctx context.Context,
	tx *sqlx.Tx,
	approved cleanup.ApprovedPage,
) (cleanup.ApplyResult, error) {
	if a.repo == nil || tx == nil {
		return cleanup.ApplyResult{}, errors.New("unsupported")
	}
	items := make([]tasksqlite.CleanupCandidateItem, 0, len(approved.Items))
	for _, item := range approved.Items {
		items = append(items, tasksqlite.CleanupCandidateItem{
			Category: item.Category, Key: item.Key, TaskID: item.TaskID, Owner: item.Owner,
			Version: item.Version, Bytes: item.Bytes, AllocatedBytes: item.AllocatedBytes,
			ExternalBytes: item.ExternalBytes, RefOID: item.RefOID,
		})
	}
	result, err := a.repo.ApplyCleanupPage(ctx, tx, tasksqlite.CleanupApplyRequest{
		Category: approved.Category, Scope: string(approved.Scope), Cutoff: approved.Cutoff,
		Now: approved.Now, RuleSetVersion: approved.RuleSetVersion, Items: items,
	})
	if err != nil {
		return cleanup.ApplyResult{}, err
	}
	return cleanup.ApplyResult{Applied: result.Applied, Bytes: result.Bytes, Skipped: result.Skipped, ChangedMessageIDs: result.ChangedMessageIDs, HistoryCleanup: result.HistoryCleanup}, nil
}

// Adapter helpers keep the cleanup package independent of repository types.

func cleanupCursorToRepository(cursor cleanup.Cursor) tasksqlite.CleanupPreviewCursor {
	return tasksqlite.CleanupPreviewCursor{
		Category: cursor.Category, TaskAfter: cursor.TaskAfter, TaskID: cursor.TaskID,
		SessionAfter: cursor.SessionAfter, SessionID: cursor.SessionID,
		KeyAfter: cursor.KeyAfter, MessageRow: cursor.MessageRow,
	}
}

func repoCursorToCleanup(cursor tasksqlite.CleanupPreviewCursor) cleanup.Cursor {
	return cleanup.Cursor{
		Category: cursor.Category, TaskAfter: cursor.TaskAfter, TaskID: cursor.TaskID,
		SessionAfter: cursor.SessionAfter, SessionID: cursor.SessionID,
		KeyAfter: cursor.KeyAfter, MessageRow: cursor.MessageRow,
	}
}

func cleanupUpperToRepository(upper cleanup.UpperBounds) tasksqlite.CleanupUpper {
	return tasksqlite.CleanupUpper{
		SchemaVersion: upper.SchemaVersion, UpperTask: upper.UpperTask,
		UpperMessageRow: upper.UpperMessageRow, UpperMessageID: upper.UpperMessageID,
		UpperJob: upper.UpperJob, UpperHistoryTask: upper.UpperHistoryTask,
		UpperHistoryChangeSet: upper.UpperHistoryChangeSet,
		UpperPlanTask:         upper.UpperPlanTask, UpperSnapshotID: upper.UpperSnapshotID,
		UpperPayloadDigest: upper.UpperPayloadDigest,
	}
}

func repositoryUpperToCleanup(upper tasksqlite.CleanupUpper) cleanup.UpperBounds {
	return cleanup.UpperBounds{
		SchemaVersion: upper.SchemaVersion, UpperTask: upper.UpperTask,
		UpperMessageRow: upper.UpperMessageRow, UpperMessageID: upper.UpperMessageID,
		UpperJob: upper.UpperJob, UpperHistoryTask: upper.UpperHistoryTask,
		UpperHistoryChangeSet: upper.UpperHistoryChangeSet,
		UpperPlanTask:         upper.UpperPlanTask, UpperSnapshotID: upper.UpperSnapshotID,
		UpperPayloadDigest: upper.UpperPayloadDigest,
	}
}
