package github

import (
	"context"
	"errors"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	taskmodels "github.com/kandev/kandev/internal/task/models"
)

// ListInboxAttentionForBoot supplies the local badge seed.
func (s *Service) ListInboxAttentionForBoot(ctx context.Context, workspace string) (*InboxAttentionPage, error) {
	return s.listInboxAttention(ctx, workspace, "", false, inboxAttentionDefaultLimit, "", inboxAttentionBootScanLimit)
}

func (s *Service) ListInboxAttentionForBootUser(ctx context.Context, workspace, userID string) (*InboxAttentionPage, error) {
	return s.listInboxAttention(ctx, workspace, userID, false, inboxAttentionDefaultLimit, "", inboxAttentionBootScanLimit)
}

func (s *Service) SetInboxTaskReader(reader InboxTaskReader) {
	s.inboxTaskReader = reader
	s.inboxItemSidecarReader = nil
	if hiddenReader, ok := reader.(InboxItemSidecarReader); ok {
		s.inboxItemSidecarReader = hiddenReader
	}
}

func (s *Service) SetSubscribedPRProvider(provider SubscribedPRProvider) {
	s.mu.Lock()
	s.subscribedPRProvider = provider
	s.mu.Unlock()
}

func (s *Service) subscribedPRTargets(ctx context.Context) ([]SubscribedPRTarget, error) {
	s.mu.Lock()
	provider := s.subscribedPRProvider
	s.mu.Unlock()
	if provider == nil {
		return nil, nil
	}
	return provider.ListSubscribedPRTargets(ctx)
}

// ListInboxAttention only reads local, authorized state; provider I/O has another owner.
func (s *Service) ListInboxAttention(ctx context.Context, workspace string, limit int, rawCursor string) (*InboxAttentionPage, error) {
	return s.listInboxAttention(ctx, workspace, "", false, normalizeInboxAttentionLimit(limit), rawCursor, inboxAttentionScanLimit)
}

func (s *Service) ListInboxAttentionForUser(
	ctx context.Context,
	workspace, userID, view string,
	limit int,
	rawCursor string,
) (*InboxAttentionPage, error) {
	return s.listInboxAttention(ctx, workspace, userID, view == "hidden", normalizeInboxAttentionLimit(limit), rawCursor, inboxAttentionScanLimit)
}

func (s *Service) listInboxAttention(
	ctx context.Context,
	workspace, userID string,
	hiddenOnly bool,
	limit int,
	rawCursor string,
	scanLimit int,
) (*InboxAttentionPage, error) {
	if err := s.authorizeWorkspaceAccess(ctx, workspace); err != nil {
		return nil, err
	}
	cursor, err := decodeInboxCursor(rawCursor, workspace)
	if err != nil {
		return nil, err
	}
	page := &InboxAttentionPage{Tasks: []InboxAttentionTask{}, Complete: true, Health: InboxAttentionHealth{State: inboxHealthReady}}
	connection, err := s.store.GetWorkspaceConnection(ctx, workspace)
	if err != nil {
		return nil, err
	}
	if connection == nil {
		return s.listInboxAttentionWithoutConnection(ctx, workspace, page)
	}
	if connection.Status != ConnectionStatusActive {
		page.Complete = false
		page.Health.State = inboxHealthAuthRequired
		return page, nil
	}
	return s.listConnectedInboxAttention(ctx, workspace, userID, hiddenOnly, connection.GitHubHost, cursor, limit, scanLimit, page)
}

func normalizeInboxAttentionLimit(limit int) int {
	if limit <= 0 || limit > inboxAttentionMaxLimit {
		return inboxAttentionDefaultLimit
	}
	return limit
}

func (s *Service) listInboxAttentionWithoutConnection(
	ctx context.Context, workspace string, page *InboxAttentionPage,
) (*InboxAttentionPage, error) {
	rows, err := s.store.listInboxCandidates(ctx, workspace, inboxAttentionCursor{}, 1)
	if err != nil {
		return nil, err
	}
	page.Complete = len(rows) == 0
	page.Health.State = "not_configured"
	return page, nil
}

func (s *Service) listConnectedInboxAttention(
	ctx context.Context, workspace, userID string,
	hiddenOnly bool,
	githubHost string,
	cursor inboxAttentionCursor, limit, scanLimit int, page *InboxAttentionPage,
) (*InboxAttentionPage, error) {
	fingerprint, err := s.WorkspaceConnectionFingerprint(ctx, workspace)
	if err != nil {
		return nil, err
	}
	settings, err := s.store.GetWorkspaceSettings(ctx, workspace)
	if err != nil {
		return nil, err
	}
	settingsCopy := *settings
	settingsCopy.GitHubHost = githubHost
	hiddenStates, hiddenTaskIDs, err := s.currentHiddenInboxTasks(ctx, workspace, userID, fingerprint, &settingsCopy)
	if err != nil {
		return nil, err
	}
	page.HiddenTotal = len(hiddenStates)
	page.NextWakeAt = inboxAttentionNextWakeAt(hiddenStates)
	rows, err := s.listInboxAttentionRows(ctx, workspace, cursor, scanLimit+1, hiddenTaskIDs, hiddenOnly)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		if hiddenOnly {
			page.Health = s.inboxHealthSnapshotContext(ctx, workspace, fingerprint)
		} else {
			healthCtx := withInboxHealthCandidates(ctx, rows, cursor.ID == "")
			page.Health = s.inboxHealthSnapshotContext(healthCtx, workspace, fingerprint)
		}
		page.Complete = page.Health.State == inboxHealthReady
		s.settleInboxHealth(page, nil)
		return page, nil
	}
	if s.inboxTaskReader == nil {
		return nil, errors.New("PR inbox task reader unavailable")
	}
	scanRows := rows
	var boundary *TaskPR
	if len(rows) > scanLimit {
		boundary = rows[scanLimit]
		page.HasMore = true
		scanRows = rows[:scanLimit]
	}
	tasks, err := s.inboxTaskReader.LoadPRInboxTaskState(ctx, inboxTaskIDs(scanRows))
	if err != nil {
		return nil, err
	}
	if hiddenOnly {
		page.Health = s.inboxHealthSnapshotContext(ctx, workspace, fingerprint)
	} else {
		healthCtx := withInboxHealthPreloaded(ctx, scanRows, cursor.ID == "" && !page.HasMore, tasks, &settingsCopy)
		page.Health = s.inboxHealthSnapshotContext(healthCtx, workspace, fingerprint)
	}
	page.Complete = page.Health.State == inboxHealthReady
	page, err = s.projectInboxAttention(ctx, page, scanRows, boundary, workspace, fingerprint, &settingsCopy, tasks, hiddenStates, hiddenOnly, limit)
	if err != nil {
		return nil, err
	}
	scope := &inboxAttentionScope{fingerprint: fingerprint, settings: &settingsCopy}
	return page, s.setSplitTaskRevisions(ctx, workspace, scope, cursor.TaskID, page.Tasks)
}

func (s *Service) listInboxAttentionRows(
	ctx context.Context, workspace string, cursor inboxAttentionCursor, limit int, hiddenTaskIDs []string, hiddenOnly bool,
) ([]*TaskPR, error) {
	if hiddenOnly {
		return s.listInboxCandidatesForTaskIDs(ctx, workspace, cursor, limit, hiddenTaskIDs)
	}
	return s.listInboxCandidatesExcludingTaskIDs(ctx, workspace, cursor, limit, hiddenTaskIDs)
}

// setSplitTaskRevisions gives a task that crosses a page boundary the revision
// of all its pull requests, or none when it has too many for one.
func (s *Service) setSplitTaskRevisions(
	ctx context.Context, workspace string, scope *inboxAttentionScope, continuedTaskID string, tasks []InboxAttentionTask,
) error {
	var split []string
	for _, task := range tasks {
		if task.PRsIncomplete || task.TaskID == continuedTaskID {
			split = append(split, task.TaskID)
		}
	}
	if len(split) == 0 {
		return nil
	}
	parts, err := s.actionableInboxParts(ctx, workspace, scope, split)
	if err != nil {
		return err
	}
	revisions := inboxTaskRevisions(parts)
	for i := range tasks {
		if slices.Contains(split, tasks[i].TaskID) {
			tasks[i].Revision = revisions[tasks[i].TaskID]
		}
	}
	return nil
}

func (s *Service) projectInboxAttention(
	ctx context.Context, page *InboxAttentionPage, rows []*TaskPR, boundary *TaskPR,
	workspace, fingerprint string, settings *WorkspaceSettings,
	tasks map[string]taskmodels.PRInboxTaskState,
	hiddenStates map[string]InboxAttentionHidden,
	hiddenOnly bool,
	limit int,
) (*InboxAttentionPage, error) {
	options, err := s.store.ListTaskPRAutomationOptionsByTaskIDs(ctx, inboxTaskIDs(rows))
	if err != nil {
		return nil, err
	}
	indexes := make(map[string]int)
	prCount := 0
	var last *TaskPR
	var observed []time.Time
	for _, pr := range rows {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		task, found := tasks[pr.TaskID]
		if !found || !inboxTaskEligible(task, pr, workspace, settings) {
			last = pr
			continue
		}
		if pr.IsDraft == nil || !*pr.IsDraft {
			observed = append(observed, inboxStatusObservedAt(pr.InboxEvidence))
		}
		classified := classifyInboxPR(pr, inboxAutoMergeOption(options[pr.TaskID], pr), fingerprint, s.now())
		if !classified.complete {
			page.Complete = false
		}
		if len(classified.reasons) == 0 {
			last = pr
			continue
		}
		hidden := hiddenStates[pr.TaskID]
		if hiddenOnly != (hidden != (InboxAttentionHidden{})) {
			last = pr
			continue
		}
		if !appendInboxAttentionPR(page, indexes, pr, task, classified.reasons, limit, prCount) {
			page.HasMore = true
			boundary = pr
			break
		}
		prCount++
		last = pr
	}
	finished := finishInboxPage(page, last, boundary, workspace)
	s.settleInboxHealth(finished, observed)
	for i := range finished.Tasks {
		if state, ok := hiddenStates[finished.Tasks[i].TaskID]; ok {
			finished.Tasks[i].Hidden = &state
		}
	}
	return finished, nil
}

func finishInboxPage(page *InboxAttentionPage, last, boundary *TaskPR, workspace string) *InboxAttentionPage {
	if page.HasMore && last != nil {
		page.NextCursor = encodeInboxCursor(workspace, last)
		if len(page.Tasks) > 0 && boundary != nil {
			page.Tasks[len(page.Tasks)-1].PRsIncomplete = page.Tasks[len(page.Tasks)-1].TaskID == boundary.TaskID
		}
	}
	for i := range page.Tasks {
		if !page.Tasks[i].PRsIncomplete {
			page.Tasks[i].Revision = inboxAttentionTaskRevision(page.Tasks[i].PRs)
		}
	}
	page.Count = len(page.Tasks)
	return page
}

// settleInboxHealth reports unavailable status once refreshes stay overdue.
// A single failed poll only makes the page incomplete. Authorization and rate
// limit failures need no waiting period.
func (s *Service) settleInboxHealth(page *InboxAttentionPage, observed []time.Time) {
	overdue, unobserved := false, false
	now := s.now()
	for _, at := range observed {
		if at.IsZero() {
			unobserved = true
			continue
		}
		// Evidence ages while Kandev is not running.
		if at.Before(s.startedAt) {
			at = s.startedAt
		}
		overdue = overdue || now.Sub(at) > inboxEvidenceFreshnessWindow
	}
	failed := page.Health.State == inboxHealthDegraded
	transient := failed && page.Health.Category == PRDiscoveryHealthUnavailable && page.Health.RetryAt == nil
	switch {
	case overdue && page.Health.State == inboxHealthReady:
		page.Complete = false
		page.Health = InboxAttentionHealth{State: inboxHealthDegraded, Category: PRDiscoveryHealthUnavailable}
	case transient && !overdue && !unobserved:
		page.Health = InboxAttentionHealth{State: string(WorkflowAttentionUnknown)}
	case !page.Complete && page.Health.State == inboxHealthReady:
		page.Health.State = string(WorkflowAttentionUnknown)
	}
}

func inboxAttentionTaskRevision(prs []InboxAttentionPR) string {
	parts := make([]inboxPRRevisionPart, 0, len(prs))
	for _, pr := range prs {
		reasons := make([]string, 0, len(pr.Reasons))
		for _, reason := range pr.Reasons {
			reasons = append(reasons, reason.Kind)
		}
		sort.Strings(reasons)
		parts = append(parts, inboxPRRevisionPart{
			Host: pr.GitHubHost, Owner: pr.Owner, Repo: pr.Repo,
			Number: pr.Number, HeadSHA: pr.HeadSHA, Reasons: reasons,
		})
	}
	return inboxAttentionRevision(parts)
}

func inboxTaskEligible(task taskmodels.PRInboxTaskState, pr *TaskPR, workspace string, settings *WorkspaceSettings) bool {
	if task.WorkspaceID != workspace || task.Archived || task.Ephemeral || task.Running {
		return false
	}
	return normalizedResourceHost(pr.GitHubHost) == normalizedResourceHost(settings.GitHubHost) && repositoryInWorkspaceScope(settings, pr.Owner, pr.Repo)
}

func appendInboxAttentionPR(page *InboxAttentionPage, indexes map[string]int, pr *TaskPR, task taskmodels.PRInboxTaskState, reasons []InboxAttentionReason, limit, prCount int) bool {
	index, exists := indexes[pr.TaskID]
	if (!exists && len(page.Tasks) >= limit) || prCount >= inboxAttentionMaxLimit {
		return false
	}
	if !exists {
		index = len(page.Tasks)
		indexes[pr.TaskID] = index
		page.Tasks = append(page.Tasks, InboxAttentionTask{
			TaskID: pr.TaskID, TaskTitle: inboxBoundedText(task.Title, 1024),
			FixSessionID: task.FixSessionID, FixSessionTurnID: task.FixSessionTurnID, PRs: []InboxAttentionPR{},
		})
	}
	view, linkComplete := inboxPRView(pr, reasons)
	if !linkComplete {
		page.Complete = false
	}
	page.Tasks[index].PRs = append(page.Tasks[index].PRs, view)
	return true
}

func inboxTaskIDs(rows []*TaskPR) []string {
	seen := make(map[string]bool)
	ids := make([]string, 0)
	for _, pr := range rows {
		if !seen[pr.TaskID] {
			seen[pr.TaskID] = true
			ids = append(ids, pr.TaskID)
		}
	}
	return ids
}

func inboxAutoMergeOption(options []*TaskPRAutomationOptions, pr *TaskPR) bool {
	for _, option := range options {
		if option.PRNumber == pr.PRNumber && option.RepositoryID == pr.RepositoryID {
			return option.AutoMergeEnabled
		}
	}
	return false
}

func inboxPRView(pr *TaskPR, reasons []InboxAttentionReason) (InboxAttentionPR, bool) {
	link := ""
	complete := true
	if parsed, err := url.Parse(pr.PRURL); err == nil && len(pr.PRURL) < 2048 && parsed.Scheme == "https" && parsed.User == nil && parsed.RawQuery == "" && parsed.Fragment == "" {
		host := normalizedResourceHost(pr.GitHubHost)
		if parsed.Hostname() == defaultGitHubHost || (host != "" && strings.EqualFold(parsed.Hostname(), host)) {
			link = pr.PRURL
		}
	}
	if pr.PRURL != "" && link == "" {
		complete = false
	}
	return InboxAttentionPR{pr.ID, pr.GitHubHost, pr.Owner, pr.Repo, pr.PRNumber, link, pr.HeadSHA, reasons}, complete
}

func inboxBoundedText(text string, max int) string {
	if len(text) <= max {
		return text
	}
	text = text[:max]
	for !utf8.ValidString(text) {
		text = text[:len(text)-1]
	}
	return text
}

func (s *Service) inboxHealthSnapshot(workspace, fingerprint string) InboxAttentionHealth {
	return s.inboxHealthSnapshotContext(context.Background(), workspace, fingerprint)
}

func (s *Service) inboxHealthSnapshotContext(ctx context.Context, workspace, fingerprint string) InboxAttentionHealth {
	prefix := workspace + "\x00" + fingerprint + "\x00"
	records := s.inboxHealthRecords(prefix)
	if len(records) == 0 {
		return InboxAttentionHealth{State: inboxHealthReady}
	}
	relevant, complete := s.inboxRelevantHealthTargets(ctx, workspace, records, prefix)
	health := InboxAttentionHealth{State: inboxHealthReady}
	for key, failure := range records {
		if key != prefix+"*" && !relevant[key] && complete {
			s.removeInboxHealthIfUnchanged(key, failure)
			continue
		}
		if failure.State != inboxHealthReady {
			health = combineInboxHealth(health, failure)
		}
	}
	return health
}

func (s *Service) inboxHealthRecords(prefix string) map[string]InboxAttentionHealth {
	s.inboxHealthMu.Lock()
	defer s.inboxHealthMu.Unlock()
	records := make(map[string]InboxAttentionHealth)
	for key, health := range s.inboxHealth {
		if strings.HasPrefix(key, prefix) {
			records[key] = health
		}
	}
	return records
}

func (s *Service) removeInboxHealthIfUnchanged(key string, expected InboxAttentionHealth) {
	s.inboxHealthMu.Lock()
	defer s.inboxHealthMu.Unlock()
	current, found := s.inboxHealth[key]
	if found && current.State == expected.State && current.ObservedAt != nil && expected.ObservedAt != nil && current.ObservedAt.Equal(*expected.ObservedAt) {
		delete(s.inboxHealth, key)
	}
}

type inboxHealthCandidatesKey struct{}
type inboxHealthCandidates struct {
	rows            []*TaskPR
	fullyEnumerated bool
	tasks           map[string]taskmodels.PRInboxTaskState
	settings        *WorkspaceSettings
}

func withInboxHealthCandidates(ctx context.Context, rows []*TaskPR, fullyEnumerated bool) context.Context {
	return withInboxHealthPreloaded(ctx, rows, fullyEnumerated, nil, nil)
}

func withInboxHealthPreloaded(
	ctx context.Context, rows []*TaskPR, fullyEnumerated bool,
	tasks map[string]taskmodels.PRInboxTaskState, settings *WorkspaceSettings,
) context.Context {
	if len(rows) > inboxAttentionScanLimit {
		rows = rows[:inboxAttentionScanLimit]
		fullyEnumerated = false
	}
	return context.WithValue(ctx, inboxHealthCandidatesKey{}, inboxHealthCandidates{rows, fullyEnumerated, tasks, settings})
}

func (s *Service) loadInboxHealthCandidates(ctx context.Context, workspace string) ([]*TaskPR, bool, error) {
	if candidates, ok := ctx.Value(inboxHealthCandidatesKey{}).(inboxHealthCandidates); ok {
		return candidates.rows, candidates.fullyEnumerated, nil
	}
	rows, err := s.store.listInboxCandidates(ctx, workspace, inboxAttentionCursor{}, inboxAttentionScanLimit+1)
	complete := len(rows) <= inboxAttentionScanLimit
	if !complete {
		rows = rows[:inboxAttentionScanLimit]
	}
	return rows, complete, err
}

// An incomplete local scan retains unproven failures; absence beyond the bound
// is not evidence that a failed target stopped contributing to the Inbox.
func (s *Service) inboxRelevantHealthTargets(ctx context.Context, workspace string, failures map[string]InboxAttentionHealth, prefix string) (map[string]bool, bool) {
	relevant := make(map[string]bool)
	if s.inboxTaskReader == nil {
		return relevant, false
	}
	rows, complete, err := s.loadInboxHealthCandidates(ctx, workspace)
	if err != nil {
		return relevant, false
	}
	initialCount := len(rows)
	if !complete {
		rows, err = s.completeInboxHealthTargets(ctx, workspace, rows, failures, prefix)
		if err != nil {
			return relevant, false
		}
		complete = true
	}
	candidates, _ := ctx.Value(inboxHealthCandidatesKey{}).(inboxHealthCandidates)
	tasks, err := s.resolveInboxHealthTasks(ctx, rows, initialCount, candidates.tasks)
	if err != nil {
		return relevant, false
	}
	settings := candidates.settings
	if settings == nil {
		settings, err = s.loadInboxHealthSettings(ctx, workspace)
		if err != nil || settings == nil {
			return relevant, false
		}
	}
	return s.filterInboxHealthTargets(ctx, workspace, rows, tasks, settings, failures, prefix, complete)
}

func (s *Service) resolveInboxHealthTasks(
	ctx context.Context, rows []*TaskPR, preloadedCount int, preloaded map[string]taskmodels.PRInboxTaskState,
) (map[string]taskmodels.PRInboxTaskState, error) {
	if preloaded == nil {
		return s.inboxTaskReader.LoadPRInboxTaskState(ctx, inboxTaskIDs(rows))
	}
	if len(rows) <= preloadedCount {
		return preloaded, nil
	}
	extra, err := s.inboxTaskReader.LoadPRInboxTaskState(ctx, inboxTaskIDs(rows[preloadedCount:]))
	if err != nil {
		return nil, err
	}
	if len(extra) == 0 {
		return preloaded, nil
	}
	merged := make(map[string]taskmodels.PRInboxTaskState, len(preloaded)+len(extra))
	for k, v := range preloaded {
		merged[k] = v
	}
	for k, v := range extra {
		merged[k] = v
	}
	return merged, nil
}

func (s *Service) loadInboxHealthSettings(ctx context.Context, workspace string) (*WorkspaceSettings, error) {
	settings, err := s.store.GetWorkspaceSettings(ctx, workspace)
	if err != nil {
		return nil, err
	}
	connection, err := s.store.GetWorkspaceConnection(ctx, workspace)
	if err != nil || connection == nil {
		return nil, err
	}
	settingsCopy := *settings
	settingsCopy.GitHubHost = connection.GitHubHost
	return &settingsCopy, nil
}

func (s *Service) filterInboxHealthTargets(ctx context.Context, workspace string, rows []*TaskPR, tasks map[string]taskmodels.PRInboxTaskState, settings *WorkspaceSettings, failures map[string]InboxAttentionHealth, prefix string, complete bool) (map[string]bool, bool) {
	relevant := make(map[string]bool)
	for _, row := range rows {
		key := prefix + inboxMonitorTarget(workspace, row.GitHubHost, row.Owner, row.Repo, row.PRNumber)
		if _, failed := failures[key]; !failed {
			continue
		}
		task, found := tasks[row.TaskID]
		task.Running = false // Activity hides rows, but does not cancel provider admission.
		if !found || row.State != prStateOpen || row.DetachedAt != nil || !inboxTaskEligible(task, row, workspace, settings) {
			continue
		}
		retired, err := s.store.HasRetiredPRWatchByTaskRepoBranch(ctx, row.TaskID, row.RepositoryID, row.HeadBranch)
		if err != nil {
			return relevant, false
		}
		if !retired && row.PRNumber > 0 {
			watch, watchErr := s.store.GetPRWatchByTaskRepoPRNumber(ctx, row.TaskID, row.RepositoryID, row.PRNumber)
			if watchErr != nil {
				return relevant, false
			}
			retired = watch != nil && watch.RetiredAt != nil
		}
		if !retired {
			relevant[key] = true
		}
	}
	return relevant, complete
}

func combineInboxHealth(current, next InboxAttentionHealth) InboxAttentionHealth {
	retry := current.RetryAt
	if next.RetryAt != nil && (retry == nil || next.RetryAt.After(*retry)) {
		retry = next.RetryAt
	}
	if current.State == inboxHealthReady || next.State == inboxHealthAuthRequired || (current.State != inboxHealthAuthRequired && next.ObservedAt != nil && current.ObservedAt != nil && next.ObservedAt.After(*current.ObservedAt)) {
		current = next
	}
	current.RetryAt = retry
	return current
}

type inboxSyncScopeKey struct{}
type inboxSyncScope struct {
	fingerprint string
	attemptedAt time.Time
	targets     []string
}

// Capture connection and target identity before I/O. Outcomes from a different
// credential generation or an older same-target attempt cannot replace health.
func (s *Service) withInboxSyncScope(ctx context.Context, workspace string) context.Context {
	fingerprint, _ := s.WorkspaceConnectionFingerprint(ctx, workspace)
	return context.WithValue(ctx, inboxSyncScopeKey{}, inboxSyncScope{fingerprint: fingerprint, attemptedAt: s.now()})
}

func withInboxSyncTargets(ctx context.Context, targets []string) context.Context {
	scope, _ := ctx.Value(inboxSyncScopeKey{}).(inboxSyncScope)
	scope.targets = targets
	return context.WithValue(ctx, inboxSyncScopeKey{}, scope)
}

func inboxRowHealthTargets(rows []*TaskPR) []string {
	targets := make([]string, 0, len(rows))
	for _, row := range rows {
		targets = append(targets, inboxMonitorTarget(row.WorkspaceID, row.GitHubHost, row.Owner, row.Repo, row.PRNumber))
	}
	return targets
}

func inboxWatchHealthTargets(watches []*PRWatch) []string {
	targets := make([]string, 0, len(watches))
	for _, watch := range watches {
		if watch != nil && watch.PRNumber > 0 {
			targets = append(targets, inboxMonitorTarget(watch.WorkspaceID, watch.GitHubHost, watch.Owner, watch.Repo, watch.PRNumber))
		}
	}
	return targets
}

func inboxOutcomeIgnored(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, errInboxNoObservation) || errors.Is(err, errGraphQLUnsupported) {
		return true
	}
	err, _ = inboxOutcomeWithoutLocalAdmission(err)
	if err == nil {
		return true
	}
	var admission *AdmissionDeferredError
	return errors.As(err, &admission) && admission.RetrySource == RetrySourceNone
}

func inboxOutcomeWithoutLocalAdmission(err error) (error, bool) {
	if err == nil {
		return nil, false
	}
	if joined, ok := err.(interface{ Unwrap() []error }); ok {
		causes := joined.Unwrap()
		filtered := make([]error, 0, len(causes))
		changed := false
		for _, cause := range causes {
			remaining, causeChanged := inboxOutcomeWithoutLocalAdmission(cause)
			changed = changed || causeChanged
			if remaining != nil {
				filtered = append(filtered, remaining)
			}
		}
		if !changed {
			return err, false
		}
		return errors.Join(filtered...), true
	}
	if admission, ok := err.(*AdmissionDeferredError); ok {
		if inboxLocalAdmissionReason(admission.Reason) {
			return nil, true
		}
		return err, false
	}
	if wrapped, ok := err.(interface{ Unwrap() error }); ok {
		remaining, changed := inboxOutcomeWithoutLocalAdmission(wrapped.Unwrap())
		if changed {
			return remaining, true
		}
	}
	var admission *AdmissionDeferredError
	if errors.As(err, &admission) && inboxLocalAdmissionReason(admission.Reason) {
		return nil, true
	}
	return err, false
}

func inboxLocalAdmissionReason(reason string) bool {
	switch reason {
	case rateLimitBlockBackgroundPacing, rateLimitBlockBackgroundBusy, rateLimitBlockInteractiveWaiting:
		return true
	default:
		return false
	}
}

func inboxHealthFromError(err error, at time.Time) InboxAttentionHealth {
	health := InboxAttentionHealth{State: inboxHealthReady, ObservedAt: &at}
	if err == nil {
		return health
	}
	health.State, health.Category = inboxHealthDegraded, ClassifyPRDiscoveryError(err)
	status, _ := githubAuthErrorResponse(err)
	if status == 401 || status == 403 {
		health.State = inboxHealthAuthRequired
	}
	var deferred *AdmissionDeferredError
	if errors.As(err, &deferred) && !deferred.RetryAt.IsZero() {
		health.RetryAt, health.Category = &deferred.RetryAt, PRDiscoveryHealthRateLimited
	}
	var api *GitHubAPIError
	if errors.As(err, &api) && !api.RetryAt.IsZero() {
		retry := api.RetryAt
		health.RetryAt = &retry
	}
	return health
}

func (s *Service) recordInboxSyncOutcome(ctx context.Context, workspace string, err error) {
	if inboxOutcomeIgnored(err) {
		return
	}
	fingerprint, lookupErr := s.WorkspaceConnectionFingerprint(ctx, workspace)
	if lookupErr != nil || fingerprint == "" {
		return
	}
	scope, scoped := ctx.Value(inboxSyncScopeKey{}).(inboxSyncScope)
	if scoped && scope.fingerprint != fingerprint {
		return
	}
	at := s.now()
	if scoped {
		at = scope.attemptedAt
	}
	targets := scope.targets
	if len(targets) == 0 {
		targets = []string{"*"}
	}
	healthErr, _ := inboxOutcomeWithoutLocalAdmission(err)
	health := inboxHealthFromError(healthErr, at)
	s.inboxHealthMu.Lock()
	defer s.inboxHealthMu.Unlock()
	if s.inboxHealth == nil {
		s.inboxHealth = make(map[string]InboxAttentionHealth)
	}
	prefix := workspace + "\x00" + fingerprint + "\x00"
	for _, target := range targets {
		key := prefix + target
		previous := s.inboxHealth[key]
		if previous.ObservedAt != nil && previous.ObservedAt.After(at) {
			continue
		}
		s.inboxHealth[key] = health
	}
	for key := range s.inboxHealth {
		if strings.HasPrefix(key, workspace+"\x00") && !strings.HasPrefix(key, prefix) {
			delete(s.inboxHealth, key)
		}
	}
}

// InboxAttentionRetryAt preserves deadlines for targets that still contribute.
func (s *Service) InboxAttentionRetryAt(ctx context.Context, workspace string) (*time.Time, error) {
	fingerprint, err := s.WorkspaceConnectionFingerprint(ctx, workspace)
	if err != nil {
		return nil, err
	}
	return s.inboxHealthSnapshotContext(ctx, workspace, fingerprint).RetryAt, nil
}

func (s *Service) recordInboxWatchOutcome(ctx context.Context, workspace string, watches []*PRWatch, outcome prWatchSyncOutcome) {
	for _, result := range outcome.Results {
		if result.Watch != nil && result.SyncFailed {
			s.recordInboxSyncOutcome(withInboxSyncTargets(ctx, inboxWatchHealthTargets([]*PRWatch{result.Watch})), workspace, errors.New("PR status persistence failed"))
		}
		if result.Watch != nil && result.Status != nil && result.Status.PR != nil && result.Applied && !result.SyncFailed {
			s.recordInboxSyncOutcome(withInboxSyncTargets(ctx, inboxWatchHealthTargets([]*PRWatch{result.Watch})), workspace, nil)
		}
	}
	if outcome.Err == nil {
		return
	}
	pending := append(prWatchStatusPendingWatches(outcome.Pending), prWatchWorkflowPendingWatches(outcome.Pending)...)
	if len(pending) == 0 {
		pending = watches
	}
	targets := inboxWatchHealthTargets(pending)
	if len(targets) > 0 {
		s.recordInboxSyncOutcome(withInboxSyncTargets(ctx, targets), workspace, outcome.Err)
	}
}

// Probe only known health targets absent from the bounded projection scan.
func (s *Service) completeInboxHealthTargets(ctx context.Context, workspace string, rows []*TaskPR, records map[string]InboxAttentionHealth, prefix string) ([]*TaskPR, error) {
	seen := make(map[string]bool, len(rows))
	for _, row := range rows {
		seen[inboxMonitorTarget(workspace, row.GitHubHost, row.Owner, row.Repo, row.PRNumber)] = true
	}
	for key := range records {
		target := strings.TrimPrefix(key, prefix)
		if target == "*" || seen[target] {
			continue
		}
		parts := strings.Split(target, "\x00")
		if len(parts) != 3 || parts[0] != workspace {
			return nil, errors.New("invalid PR health identity")
		}
		repository, rawNumber, ok := strings.Cut(parts[2], "#")
		owner, repo, valid := strings.Cut(repository, "/")
		number, err := strconv.Atoi(rawNumber)
		if !ok || !valid || err != nil {
			return nil, errors.New("invalid PR health target")
		}
		associations, err := s.store.ListTaskPRsByPRNumberForHost(ctx, workspace, parts[1], owner, repo, number)
		if err != nil {
			return nil, err
		}
		rows = append(rows, associations...)
	}
	return rows, nil
}
