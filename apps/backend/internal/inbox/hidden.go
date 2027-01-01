package inbox

import (
	"context"
	"errors"
	"time"

	"github.com/kandev/kandev/internal/task/models"
)

type SidecarStore interface {
	ListInboxItemSidecars(context.Context, string, string, time.Time) ([]models.InboxItemSidecar, error)
	UpsertInboxItemSidecar(context.Context, models.InboxItemSidecar, time.Time) error
	DeleteInboxItemSidecar(context.Context, string, string, models.InboxItemKind, string) error
}

var (
	ErrHiddenItemNotFound = errors.New("inbox item not found")
	ErrHiddenItemRevision = errors.New("inbox item revision changed")
	ErrInvalidHiddenState = errors.New("invalid inbox hidden state")
)

func (s *Service) HideItem(
	ctx context.Context,
	userID, workspaceID, kind, key, revision, state, duration string,
	now time.Time,
) error {
	legacyQuestion := isLegacyQuestionKind(kind)
	if !legacyQuestion && s.sidecar == nil {
		return ErrInvalidHiddenState
	}
	item, err := s.currentItem(ctx, workspaceID, kind, key)
	if err != nil {
		return err
	}
	if item.Revision != revision {
		return ErrHiddenItemRevision
	}
	if legacyQuestion {
		return s.hideClarificationItem(ctx, userID, kind, key, state, duration, now)
	}
	return s.hideGenericItem(ctx, userID, workspaceID, kind, key, revision, state, duration, now)
}

func (s *Service) hideClarificationItem(
	ctx context.Context, userID, kind, key, state, duration string, now time.Time,
) error {
	legacyState := models.ClarificationSidecarState(state)
	var snoozeUntil *time.Time
	switch legacyState {
	case models.ClarificationSidecarSnoozed:
		until, ok := snoozeEnd(duration, now)
		if !ok {
			return ErrInvalidHiddenState
		}
		snoozeUntil = &until
	case models.ClarificationSidecarDismissed:
		if kind != questionItemKind {
			return ErrInvalidHiddenState
		}
	default:
		return ErrInvalidHiddenState
	}
	return s.reader.UpsertClarificationInboxSidecar(ctx, userID, key, legacyState, snoozeUntil, now)
}

func (s *Service) hideGenericItem(
	ctx context.Context, userID, workspaceID, kind, key, revision, state, duration string, now time.Time,
) error {
	entry := models.InboxItemSidecar{
		UserID: userID, WorkspaceID: workspaceID, Kind: models.InboxItemKind(kind),
		Key: key, Revision: revision, UpdatedAt: now,
	}
	switch models.InboxItemSidecarState(state) {
	case models.InboxItemSidecarSnoozed:
		until, ok := snoozeEnd(duration, now)
		if !ok {
			return ErrInvalidHiddenState
		}
		entry.State = models.InboxItemSidecarSnoozed
		entry.SnoozeUntil = &until
	case models.InboxItemSidecarDismissed:
		if entry.Kind != models.InboxItemKindFailed {
			return ErrInvalidHiddenState
		}
		entry.State = models.InboxItemSidecarDismissed
	default:
		return ErrInvalidHiddenState
	}
	return s.sidecar.UpsertInboxItemSidecar(ctx, entry, now)
}

func isLegacyQuestionKind(kind string) bool {
	return kind == questionItemKind || kind == unansweredItemKind
}

func (s *Service) RestoreItem(ctx context.Context, userID, workspaceID, kind, key string) error {
	if isLegacyQuestionKind(kind) {
		if _, err := s.currentItem(ctx, workspaceID, kind, key); err != nil {
			return err
		}
		return s.reader.DeleteClarificationInboxSidecar(ctx, userID, key)
	}
	if s.sidecar == nil {
		return ErrInvalidHiddenState
	}
	if kind != permissionItemKind && kind != recoveryItemKind && kind != failedItemKind && kind != string(models.InboxItemKindPullRequest) {
		return ErrInvalidHiddenState
	}
	return s.sidecar.DeleteInboxItemSidecar(ctx, userID, workspaceID, models.InboxItemKind(kind), key)
}

func (s *Service) currentItem(ctx context.Context, workspaceID, kind, key string) (Item, error) {
	if kind == string(models.InboxItemKindPullRequest) {
		if s.prResolver == nil {
			return Item{}, ErrHiddenItemNotFound
		}
		revision, available, err := s.prResolver.ResolveInboxAttentionItem(ctx, workspaceID, key)
		if err != nil {
			return Item{}, err
		}
		if !available {
			return Item{}, ErrHiddenItemNotFound
		}
		return Item{Kind: kind, Key: key, Revision: revision}, nil
	}
	switch kind {
	case permissionItemKind:
		return s.currentPermissionItem(ctx, workspaceID, key)
	case recoveryItemKind:
		return s.currentRecoveryItem(ctx, workspaceID, key)
	case failedItemKind:
		return s.currentFailedItem(ctx, workspaceID, key)
	case questionItemKind:
		return s.currentQuestionItem(ctx, workspaceID, key)
	case unansweredItemKind:
		return s.currentUnansweredItem(ctx, workspaceID, key)
	default:
		return Item{}, ErrHiddenItemNotFound
	}
}

func (s *Service) currentPermissionItem(ctx context.Context, workspaceID, key string) (Item, error) {
	items, _, err := s.interactionItems(
		ctx, workspaceID, models.InteractionKindPermission, permissionItemKind, 1, []string{key},
	)
	if err != nil {
		return Item{}, err
	}
	if len(items) == 1 {
		return items[0], nil
	}
	return Item{}, ErrHiddenItemNotFound
}

func (s *Service) currentRecoveryItem(ctx context.Context, workspaceID, key string) (Item, error) {
	blocks, _, err := s.reader.ListOpenWorkspaceRecoveryBlocks(ctx, models.ListWorkspaceRecoveryBlocksOptions{
		WorkspaceID: workspaceID, ExcludeArchivedTasks: true, BlockIDs: []string{key}, Limit: 1,
	})
	if err != nil {
		return Item{}, err
	}
	if len(blocks) == 1 {
		block := blocks[0]
		return Item{Kind: recoveryItemKind, Key: block.BlockID, Group: "blocking", TaskID: block.TaskID,
			TaskTitle: block.TaskTitle, SessionID: block.SessionID, Since: block.CreatedAt, Detail: block}, nil
	}
	return Item{}, ErrHiddenItemNotFound
}

func (s *Service) currentFailedItem(ctx context.Context, workspaceID, key string) (Item, error) {
	items, _, err := s.failedItems(ctx, workspaceID, 1, []string{key})
	if err != nil {
		return Item{}, err
	}
	if len(items) == 1 {
		return items[0], nil
	}
	return Item{}, ErrHiddenItemNotFound
}

func (s *Service) currentQuestionItem(ctx context.Context, workspaceID, key string) (Item, error) {
	page, err := s.reader.ListUnresolvedClarificationBundles(ctx, models.ListClarificationBundlesOptions{
		Unscoped: true, WorkspaceID: workspaceID, ExcludeArchivedTasks: true, PendingID: key, Limit: 1,
	})
	if err != nil {
		return Item{}, err
	}
	if page == nil || len(page.Bundles) != 1 {
		return Item{}, ErrHiddenItemNotFound
	}
	bundle := page.Bundles[0]
	messages, err := s.reader.FindMessagesByPendingIDs(ctx, []string{key})
	if err != nil {
		return Item{}, err
	}
	if len(messages[key]) == 0 {
		return Item{}, ErrHiddenItemNotFound
	}
	return Item{Kind: questionItemKind, Key: key, Group: "blocking", TaskID: bundle.TaskID,
		SessionID: bundle.SessionID, Since: bundle.CreatedAt, Detail: messages[key]}, nil
}

func (s *Service) currentUnansweredItem(ctx context.Context, workspaceID, key string) (Item, error) {
	page, err := s.reader.ListUnansweredClarificationBundles(ctx, models.ListUnansweredClarificationsOptions{
		WorkspaceIDs: []string{workspaceID}, PendingID: key, Limit: 1, Now: time.Now().UTC(),
	})
	if err != nil {
		return Item{}, err
	}
	if page == nil || len(page.Bundles) != 1 {
		return Item{}, ErrHiddenItemNotFound
	}
	bundle := page.Bundles[0]
	messages, err := s.reader.FindMessagesByPendingIDs(ctx, []string{key})
	if err != nil {
		return Item{}, err
	}
	return Item{Kind: unansweredItemKind, Key: key, Group: "waiting", TaskID: bundle.TaskID,
		SessionID: bundle.SessionID, Since: bundle.CreatedAt, Detail: messages[key]}, nil
}

func snoozeEnd(duration string, now time.Time) (time.Time, bool) {
	var span time.Duration
	switch duration {
	case "1h":
		span = time.Hour
	case "4h":
		span = 4 * time.Hour
	case "24h":
		span = 24 * time.Hour
	default:
		return time.Time{}, false
	}
	return now.Add(span), true
}

func failedRevision(sessionID string, failureAt *time.Time) string {
	if sessionID == "" || failureAt == nil {
		return ""
	}
	return sessionID + ":" + failureAt.UTC().Format(time.RFC3339Nano)
}

func sidecarKeys(sidecars []models.InboxItemSidecar, kind models.InboxItemKind) []string {
	keys := make([]string, 0)
	for _, sidecar := range sidecars {
		if sidecar.Kind == kind {
			keys = append(keys, sidecar.Key)
		}
	}
	return keys
}

func filterGenericHidden(items []Item, sidecars []models.InboxItemSidecar, now time.Time, hiddenOnly bool) []Item {
	filtered := make([]Item, 0, len(items))
	for _, item := range items {
		if item.Kind == questionItemKind || item.Kind == unansweredItemKind {
			filtered = append(filtered, item)
			continue
		}
		hidden := genericHiddenState(item, sidecars, now)
		if hiddenOnly {
			if hidden != nil {
				item.Hidden = hidden
				filtered = append(filtered, item)
			}
			continue
		}
		if hidden == nil {
			item.Hidden = nil
			filtered = append(filtered, item)
		}
	}
	return filtered
}

func genericHiddenState(item Item, sidecars []models.InboxItemSidecar, now time.Time) *HiddenState {
	for _, sidecar := range sidecars {
		if string(sidecar.Kind) != item.Kind || sidecar.Key != item.Key || sidecar.Revision != item.Revision {
			continue
		}
		if sidecar.State == models.InboxItemSidecarSnoozed &&
			(sidecar.SnoozeUntil == nil || !sidecar.SnoozeUntil.After(now)) {
			return nil
		}
		return &HiddenState{State: sidecar.State, SnoozeUntil: sidecar.SnoozeUntil}
	}
	return nil
}

func boundSourceRows(items []Item, sources map[string]SourceStatus, limit int) ([]Item, map[string]SourceStatus) {
	bySource := map[string][]Item{}
	for _, item := range items {
		bySource[item.Kind] = append(bySource[item.Kind], item)
	}
	out := make([]Item, 0, len(items))
	for _, source := range []struct{ kind, statusKey string }{
		{questionItemKind, "questions"},
		{permissionItemKind, "permissions"},
		{recoveryItemKind, "recovery"},
		{failedItemKind, "failed"},
		{unansweredItemKind, "unanswered"},
	} {
		rows := bySource[source.kind]
		status := sources[source.statusKey]
		if len(rows) > limit {
			rows = rows[:limit]
			status.HasMore = true
		}
		sources[source.statusKey] = status
		out = append(out, rows...)
	}
	return out, sources
}

func nextWakeAt(items []Item) *time.Time {
	var next *time.Time
	for _, item := range items {
		if item.Hidden == nil || item.Hidden.State != models.InboxItemSidecarSnoozed || item.Hidden.SnoozeUntil == nil {
			continue
		}
		if next == nil || item.Hidden.SnoozeUntil.Before(*next) {
			copy := *item.Hidden.SnoozeUntil
			next = &copy
		}
	}
	return next
}

func (s *Service) enrichLegacyHiddenState(ctx context.Context, rows []Item, userID string) ([]Item, error) {
	ids := make([]string, 0)
	for _, item := range rows {
		if item.Kind == questionItemKind || item.Kind == unansweredItemKind {
			ids = append(ids, item.Key)
		}
	}
	states, err := s.reader.GetClarificationInboxSidecarStates(ctx, userID, ids)
	if err != nil {
		return nil, err
	}
	for i := range rows {
		state, ok := states[rows[i].Key]
		if ok {
			rows[i].Hidden = &HiddenState{State: models.InboxItemSidecarState(state.State), SnoozeUntil: state.SnoozeUntil}
		}
	}
	return rows, nil
}
