package inbox

import (
	"context"
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/kandev/kandev/internal/failedinbox"
	"github.com/kandev/kandev/internal/task/models"
)

const (
	defaultLimit       = 50
	hiddenView         = "hidden"
	questionItemKind   = "question"
	permissionItemKind = "permission"
	recoveryItemKind   = "recovery"
	unansweredItemKind = "unanswered"
	failedItemKind     = "failed"
)

type Reader interface {
	ListPendingInteractions(context.Context, models.PendingInteractionFilter) ([]*models.Interaction, error)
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
	GetTasksByIDs(context.Context, []string) ([]*models.Task, error)
}

type PRItemResolver interface {
	ResolveInboxAttentionItem(context.Context, string, string) (string, bool, error)
	ListVisibleInboxAttentionTaskIDs(ctx context.Context, workspaceID, userID string, taskIDs []string) (map[string]struct{}, error)
}

type Item struct {
	Kind      string       `json:"kind"`
	Key       string       `json:"key"`
	Revision  string       `json:"revision"`
	Group     string       `json:"group"`
	TaskID    string       `json:"task_id"`
	TaskTitle string       `json:"task_title"`
	SessionID string       `json:"session_id"`
	Since     time.Time    `json:"since"`
	Hidden    *HiddenState `json:"hidden"`
	Detail    interface{}  `json:"detail"`
}

type HiddenState struct {
	State       models.InboxItemSidecarState `json:"state"`
	SnoozeUntil *time.Time                   `json:"snooze_until"`
}

type SourceStatus struct {
	Status  string `json:"status"`
	HasMore bool   `json:"has_more"`
}

type Result struct {
	View        string                  `json:"view"`
	Items       []Item                  `json:"items"`
	Sources     map[string]SourceStatus `json:"sources"`
	HiddenTotal int                     `json:"hidden_total"`
	NextWakeAt  *time.Time              `json:"next_wake_at"`
}

type Service struct {
	reader     Reader
	sidecar    SidecarStore
	prResolver PRItemResolver
	readMarker SessionReadMarker
}

func NewService(reader Reader, sidecars ...SidecarStore) *Service {
	service := &Service{reader: reader}
	if len(sidecars) > 0 {
		service.sidecar = sidecars[0]
	}
	return service
}

func (s *Service) SetPRItemResolver(resolver PRItemResolver) {
	s.prResolver = resolver
}

func (s *Service) List(ctx context.Context, workspaceID, userID string) Result {
	return s.ListView(ctx, workspaceID, userID, needsYouView)
}

func (s *Service) ListView(ctx context.Context, workspaceID, userID, view string) Result {
	return s.listView(ctx, workspaceID, userID, view, defaultLimit)
}

func (s *Service) listView(ctx context.Context, workspaceID, userID, view string, sourceLimit int) Result {
	result := Result{View: view, Items: []Item{}, Sources: map[string]SourceStatus{}}
	if workspaceID == "" {
		return result
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	now := time.Now().UTC()
	var sidecars []models.InboxItemSidecar
	if s.sidecar != nil {
		var err error
		sidecars, err = s.sidecar.ListInboxItemSidecars(ctx, userID, workspaceID, now)
		if err != nil {
			result.Sources["hidden_state"] = SourceStatus{Status: sourceUnavailable}
			return result
		}
	}
	rows, statuses, errorsBySource := s.loadSources(ctx, workspaceID, userID, now, view, sidecars, sourceLimit)
	switch view {
	case needsYouView:
		rows = filterGenericHidden(rows, sidecars, now, false)
		rows, statuses = boundSourceRows(rows, statuses, sourceLimit)
		if sourceLimit == defaultLimit {
			if hiddenRows, hiddenStatuses, _ := s.loadSources(ctx, workspaceID, userID, now, hiddenView, sidecars, sourceLimit); hiddenStatuses != nil {
				result.HiddenTotal = len(hiddenRows)
				result.NextWakeAt = nextWakeAt(hiddenRows)
				for source, status := range hiddenStatuses {
					if status.Status != "ok" {
						statuses[source] = status
					}
				}
			}
		}
		rows = suppressFailedDuplicates(rows, errorsBySource)
	case hiddenView:
		result.HiddenTotal = len(rows)
		result.NextWakeAt = nextWakeAt(rows)
	}
	result.Sources = statuses
	s.enrichAndOrder(ctx, rows)
	result.Items = rows
	return result
}

func (s *Service) loadSources(
	ctx context.Context,
	workspaceID, userID string,
	now time.Time,
	view string,
	sidecars []models.InboxItemSidecar,
	sourceLimit int,
) ([]Item, map[string]SourceStatus, map[string]error) {
	var rows []Item
	statuses := make(map[string]SourceStatus, 5)
	errorsBySource := make(map[string]error, 5)
	limit := sourceLimit
	if view == hiddenView {
		limit = len(sidecars) + 1
	} else {
		limit += len(sidecars)
	}
	reads := make([]sourceRead, 5)
	var wait sync.WaitGroup
	wait.Add(len(reads))
	go func() {
		defer wait.Done()
		reads[0] = s.loadQuestionSource(ctx, workspaceID, userID, now, view, limit)
	}()
	go func() {
		defer wait.Done()
		reads[1] = s.loadPermissionSource(ctx, workspaceID, view, sidecars, limit)
	}()
	go func() {
		defer wait.Done()
		reads[2] = s.loadRecoverySource(ctx, workspaceID, view, sidecars, limit)
	}()
	go func() {
		defer wait.Done()
		reads[3] = s.loadUnansweredSource(ctx, workspaceID, userID, now, view, limit)
	}()
	go func() {
		defer wait.Done()
		reads[4] = s.loadFailedSource(ctx, workspaceID, view, sidecars, limit)
	}()
	wait.Wait()
	for i, kind := range []string{"questions", "permissions", "recovery", "unanswered", "failed"} {
		source := reads[i]
		if source.err != nil {
			statuses[kind] = SourceStatus{Status: sourceUnavailable}
			errorsBySource[kind] = source.err
			continue
		}
		statuses[kind] = SourceStatus{Status: "ok", HasMore: source.more}
		rows = append(rows, source.items...)
	}
	if view == hiddenView {
		rows = filterGenericHidden(rows, sidecars, now, true)
		genericRows := make([]Item, 0, len(rows))
		legacyRows := make([]Item, 0, len(rows))
		for _, row := range rows {
			if row.Kind == questionItemKind || row.Kind == unansweredItemKind {
				legacyRows = append(legacyRows, row)
			} else {
				genericRows = append(genericRows, row)
			}
		}
		enrichedRows, err := s.enrichLegacyHiddenState(ctx, legacyRows, userID)
		if err != nil {
			statuses["questions"] = SourceStatus{Status: sourceUnavailable}
			statuses["unanswered"] = SourceStatus{Status: sourceUnavailable}
			return genericRows, statuses, errorsBySource
		}
		rows = genericRows
		rows = append(rows, enrichedRows...)
	}
	return rows, statuses, errorsBySource
}

func (s *Service) visibleNeedsYouTaskIDs(ctx context.Context, workspaceID, userID string, limit int) (map[string]struct{}, error) {
	now := time.Now().UTC()
	var sidecars []models.InboxItemSidecar
	if s.sidecar != nil {
		var err error
		sidecars, err = s.sidecar.ListInboxItemSidecars(ctx, userID, workspaceID, now)
		if err != nil {
			return nil, fmt.Errorf("load inbox hidden state: %w", err)
		}
	}
	rows, statuses, _ := s.loadSources(ctx, workspaceID, userID, now, needsYouView, sidecars, limit)
	for source, status := range statuses {
		if status.Status != "ok" || status.HasMore {
			return nil, fmt.Errorf("load complete needs-you source %q: unavailable or truncated", source)
		}
	}
	rows = filterGenericHidden(rows, sidecars, now, false)
	rows, _ = boundSourceRows(rows, statuses, limit)
	rows = suppressFailedDuplicates(rows, map[string]error{})
	taskIDs := make(map[string]struct{}, len(rows))
	for _, item := range rows {
		taskIDs[item.TaskID] = struct{}{}
	}
	return taskIDs, nil
}

type sourceRead struct {
	items []Item
	more  bool
	err   error
}

func (s *Service) loadQuestionSource(ctx context.Context, workspaceID, userID string, now time.Time, view string, limit int) sourceRead {
	if view == hiddenView {
		var err error
		limit, err = s.hiddenQuestionLimit(ctx, workspaceID, userID, now)
		if err != nil {
			return sourceRead{err: err}
		}
	}
	if limit <= 0 {
		return sourceRead{}
	}
	items, more, err := s.questionItems(ctx, workspaceID, userID, now, limit, view == hiddenView)
	return sourceRead{items: items, more: more, err: err}
}

func (s *Service) loadPermissionSource(ctx context.Context, workspaceID, view string, sidecars []models.InboxItemSidecar, limit int) sourceRead {
	keys := sidecarKeys(sidecars, models.InboxItemKindPermission)
	if view != hiddenView {
		keys = nil
	} else if len(keys) == 0 {
		return sourceRead{}
	}
	items, more, err := s.interactionItems(ctx, workspaceID, models.InteractionKindPermission, permissionItemKind, limit, keys)
	return sourceRead{items: items, more: more, err: err}
}

func (s *Service) loadRecoverySource(ctx context.Context, workspaceID, view string, sidecars []models.InboxItemSidecar, limit int) sourceRead {
	keys := sidecarKeys(sidecars, models.InboxItemKindRecovery)
	if view != hiddenView {
		keys = nil
	} else if len(keys) == 0 {
		return sourceRead{}
	}
	blocks, more, err := s.listRecoveryBlocks(ctx, models.ListWorkspaceRecoveryBlocksOptions{
		WorkspaceID: workspaceID, Limit: limit, ExcludeArchivedTasks: true, BlockIDs: keys,
	})
	items := make([]Item, 0, len(blocks))
	for _, block := range blocks {
		items = append(items, Item{Kind: recoveryItemKind, Key: block.BlockID, Group: "blocking", TaskID: block.TaskID,
			TaskTitle: block.TaskTitle, SessionID: block.SessionID, Since: block.CreatedAt, Detail: block})
	}
	return sourceRead{items: items, more: more, err: err}
}

func (s *Service) listRecoveryBlocks(
	ctx context.Context,
	options models.ListWorkspaceRecoveryBlocksOptions,
) ([]models.WorkspaceRecoveryBlockSummary, bool, error) {
	keys := uniqueInboxStrings(options.BlockIDs)
	if len(keys) <= inboxIDChunkSize {
		options.BlockIDs = keys
		return s.reader.ListOpenWorkspaceRecoveryBlocks(ctx, options)
	}
	var blocks []models.WorkspaceRecoveryBlockSummary
	hasMore := false
	for _, chunk := range chunkInboxStrings(keys, inboxIDChunkSize) {
		chunkOptions := options
		chunkOptions.BlockIDs = chunk
		page, more, err := s.reader.ListOpenWorkspaceRecoveryBlocks(ctx, chunkOptions)
		if err != nil {
			return nil, false, err
		}
		blocks = append(blocks, page...)
		hasMore = hasMore || more
	}
	sort.Slice(blocks, func(i, j int) bool {
		if !blocks[i].CreatedAt.Equal(blocks[j].CreatedAt) {
			return blocks[i].CreatedAt.Before(blocks[j].CreatedAt)
		}
		return blocks[i].BlockID < blocks[j].BlockID
	})
	if len(blocks) > options.Limit {
		blocks = blocks[:options.Limit]
		hasMore = true
	}
	return blocks, hasMore, nil
}

const inboxIDChunkSize = 400

func chunkInboxStrings(values []string, size int) [][]string {
	chunks := make([][]string, 0, (len(values)+size-1)/size)
	for start := 0; start < len(values); start += size {
		end := min(start+size, len(values))
		chunks = append(chunks, values[start:end])
	}
	return chunks
}

func uniqueInboxStrings(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	unique := make([]string, 0, len(values))
	for _, value := range values {
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		unique = append(unique, value)
	}
	return unique
}

func (s *Service) loadUnansweredSource(ctx context.Context, workspaceID, userID string, now time.Time, view string, limit int) sourceRead {
	if view == hiddenView {
		var err error
		limit, err = s.hiddenUnansweredLimit(ctx, workspaceID, userID, now)
		if err != nil {
			return sourceRead{err: err}
		}
	}
	if limit <= 0 {
		return sourceRead{}
	}
	items, more, err := s.unansweredItems(ctx, workspaceID, userID, now, limit, view == hiddenView)
	return sourceRead{items: items, more: more, err: err}
}

func (s *Service) loadFailedSource(ctx context.Context, workspaceID, view string, sidecars []models.InboxItemSidecar, limit int) sourceRead {
	keys := sidecarKeys(sidecars, models.InboxItemKindFailed)
	if view != hiddenView {
		keys = nil
	} else if len(keys) == 0 {
		return sourceRead{}
	}
	items, more, err := s.failedItems(ctx, workspaceID, limit, keys)
	return sourceRead{items: items, more: more, err: err}
}

func suppressFailedDuplicates(rows []Item, errorsBySource map[string]error) []Item {
	for _, source := range []string{"questions", "permissions", "recovery"} {
		if errorsBySource[source] != nil {
			return rows
		}
	}
	blockingTasks := make(map[string]struct{})
	for _, item := range rows {
		if item.Group == "blocking" {
			blockingTasks[item.TaskID] = struct{}{}
		}
	}
	kept := rows[:0]
	for _, item := range rows {
		if item.Kind == failedItemKind {
			if _, blocked := blockingTasks[item.TaskID]; blocked {
				continue
			}
		}
		kept = append(kept, item)
	}
	return kept
}

func (s *Service) enrichAndOrder(ctx context.Context, rows []Item) {
	if titles, err := s.taskTitles(ctx, rows); err == nil {
		for i := range rows {
			if rows[i].TaskTitle == "" {
				rows[i].TaskTitle = titles[rows[i].TaskID]
			}
		}
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].Group != rows[j].Group {
			return rows[i].Group == "blocking"
		}
		if rows[i].Group == "waiting" && rows[i].Kind != rows[j].Kind {
			return rows[i].Kind == failedItemKind
		}
		if !rows[i].Since.Equal(rows[j].Since) {
			if rows[i].Kind == failedItemKind {
				return rows[i].Since.After(rows[j].Since)
			}
			return rows[i].Since.Before(rows[j].Since)
		}
		if rows[i].TaskID != rows[j].TaskID {
			return rows[i].TaskID < rows[j].TaskID
		}
		return rows[i].Key < rows[j].Key
	})
}

func timeOrZero(value *time.Time) time.Time {
	if value == nil {
		return time.Time{}
	}
	return *value
}

func (s *Service) taskTitles(ctx context.Context, items []Item) (map[string]string, error) {
	ids := make([]string, 0, len(items))
	seen := make(map[string]struct{}, len(items))
	for _, item := range items {
		if item.TaskID == "" {
			continue
		}
		if _, ok := seen[item.TaskID]; ok {
			continue
		}
		seen[item.TaskID] = struct{}{}
		ids = append(ids, item.TaskID)
	}
	tasks, err := s.reader.GetTasksByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	titles := make(map[string]string, len(tasks))
	for _, task := range tasks {
		if task != nil {
			titles[task.ID] = task.Title
		}
	}
	return titles, nil
}

func (s *Service) questionItems(ctx context.Context, workspaceID, userID string, now time.Time, limit int, hiddenOnly bool) ([]Item, bool, error) {
	page, err := s.reader.ListUnresolvedClarificationBundles(ctx, models.ListClarificationBundlesOptions{
		Unscoped: true, WorkspaceID: workspaceID, ExcludeArchivedTasks: true, Limit: limit,
		Sidecar: &models.ClarificationSidecarFilter{UserID: userID, Only: hiddenOnly, Now: now},
	})
	if err != nil || page == nil {
		return nil, false, err
	}
	if len(page.Bundles) == 0 {
		return []Item{}, page.HasMore, nil
	}
	pendingIDs := make([]string, 0, len(page.Bundles))
	for _, bundle := range page.Bundles {
		pendingIDs = append(pendingIDs, bundle.PendingID)
	}
	messages, err := s.reader.FindMessagesByPendingIDs(ctx, pendingIDs)
	if err != nil {
		return nil, false, err
	}
	items := make([]Item, 0, len(page.Bundles))
	for _, bundle := range page.Bundles {
		bundleMessages := messages[bundle.PendingID]
		if len(bundleMessages) == 0 {
			continue
		}
		items = append(items, Item{Kind: questionItemKind, Key: bundle.PendingID, Group: "blocking", TaskID: bundle.TaskID,
			SessionID: bundle.SessionID, Since: bundle.CreatedAt, Detail: bundleMessages})
	}
	return items, page.HasMore, nil
}

func (s *Service) interactionItems(ctx context.Context, workspaceID string, interactionKind models.InteractionKind, itemKind string, limit int, keys []string) ([]Item, bool, error) {
	interactions, err := s.reader.ListPendingInteractions(ctx, models.PendingInteractionFilter{
		WorkspaceID: workspaceID, ExcludeArchivedTasks: true, ItemKeys: keys,
		Kinds: []string{string(interactionKind)}, Limit: limit + 1,
	})
	if err != nil {
		return nil, false, err
	}
	more := len(interactions) > limit
	if more {
		interactions = interactions[:limit]
	}
	items := make([]Item, 0, len(interactions))
	for _, interaction := range interactions {
		if interaction == nil {
			continue
		}
		key := interaction.ID
		if interactionKind == models.InteractionKindPermission {
			key = interaction.SessionID + ":" + interaction.RequestID
		}
		items = append(items, Item{Kind: itemKind, Key: key, Group: "blocking", TaskID: interaction.TaskID,
			SessionID: interaction.SessionID, Since: interaction.CreatedAt, Detail: interaction})
	}
	return items, more, nil
}

func (s *Service) unansweredItems(ctx context.Context, workspaceID, userID string, now time.Time, limit int, hiddenOnly bool) ([]Item, bool, error) {
	page, err := s.reader.ListUnansweredClarificationBundles(ctx, models.ListUnansweredClarificationsOptions{
		WorkspaceIDs: []string{workspaceID}, Limit: limit,
		Sidecar: &models.ClarificationSidecarFilter{UserID: userID, Only: hiddenOnly, Now: now}, Now: now,
	})
	if err != nil || page == nil {
		return nil, false, err
	}
	items := make([]Item, 0, len(page.Bundles))
	if len(page.Bundles) == 0 {
		return items, page.HasMore, nil
	}
	pendingIDs := make([]string, 0, len(page.Bundles))
	for _, bundle := range page.Bundles {
		pendingIDs = append(pendingIDs, bundle.PendingID)
	}
	messages, err := s.reader.FindMessagesByPendingIDs(ctx, pendingIDs)
	if err != nil {
		return nil, false, err
	}
	for _, bundle := range page.Bundles {
		items = append(items, Item{Kind: unansweredItemKind, Key: bundle.PendingID, Group: "waiting", TaskID: bundle.TaskID,
			SessionID: bundle.SessionID, Since: bundle.CreatedAt, Detail: messages[bundle.PendingID]})
	}
	return items, page.HasMore, nil
}

func (s *Service) failedItems(ctx context.Context, workspaceID string, limit int, keys []string) ([]Item, bool, error) {
	page, err := s.reader.ListFailedInboxTasks(ctx, models.ListFailedInboxOptions{WorkspaceID: workspaceID, TaskIDs: keys, Limit: limit})
	if err != nil || page == nil {
		return nil, false, err
	}
	items := make([]Item, 0, len(page.Rows))
	for _, row := range page.Rows {
		revision := failedRevision(row.SessionID, row.FailureInstant)
		items = append(items, Item{Kind: failedItemKind, Key: row.TaskID, Revision: revision, Group: "waiting", TaskID: row.TaskID,
			TaskTitle: row.Title, SessionID: row.SessionID, Since: timeOrZero(row.FailureInstant), Detail: failedDetail{TaskID: row.TaskID,
				Title: row.Title, WorkspaceID: row.WorkspaceID, Origin: row.Origin, FailureInstant: row.FailureInstant,
				Reason: failedinbox.SanitizeAndTruncateReason(row.Reason)}})
	}
	return items, page.HasMore, nil
}

func (s *Service) hiddenQuestionLimit(ctx context.Context, workspaceID, userID string, now time.Time) (int, error) {
	summary, err := s.reader.CountHiddenClarificationBundles(ctx, models.ListClarificationBundlesOptions{
		Unscoped: true, WorkspaceID: workspaceID, Limit: 1,
		Sidecar: &models.ClarificationSidecarFilter{UserID: userID, Only: true, Now: now},
	})
	if err != nil {
		return 0, err
	}
	return summary.HiddenCount, nil
}

func (s *Service) hiddenUnansweredLimit(ctx context.Context, workspaceID, userID string, now time.Time) (int, error) {
	return s.reader.CountUnansweredClarificationBundles(ctx, models.ListUnansweredClarificationsOptions{
		WorkspaceIDs: []string{workspaceID},
		Sidecar:      &models.ClarificationSidecarFilter{UserID: userID, Only: true, Now: now},
		Now:          now,
	})
}

type failedDetail struct {
	TaskID         string     `json:"task_id"`
	Title          string     `json:"title"`
	WorkspaceID    string     `json:"workspace_id"`
	Origin         string     `json:"origin"`
	FailureInstant *time.Time `json:"failure_instant,omitempty"`
	Reason         string     `json:"reason"`
}
