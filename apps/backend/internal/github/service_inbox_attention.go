package github

import (
	"context"
	"errors"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	taskmodels "github.com/kandev/kandev/internal/task/models"
)

func (s *Service) SetInboxTaskReader(reader InboxTaskReader) { s.inboxTaskReader = reader }

// ListInboxAttention only reads local, authorized state; provider I/O has another owner.
func (s *Service) ListInboxAttention(ctx context.Context, workspace string, limit int, rawCursor string) (*InboxAttentionPage, error) {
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
		page.Complete = false
		page.Health.State = "not_configured"
		return page, nil
	}
	if connection.Status != ConnectionStatusActive {
		page.Complete = false
		page.Health.State = inboxHealthAuthRequired
		return page, nil
	}
	fingerprint, err := s.WorkspaceConnectionFingerprint(ctx, workspace)
	if err != nil {
		return nil, err
	}
	rows, err := s.store.listInboxCandidates(ctx, workspace, cursor, inboxAttentionScanLimit+1)
	if err != nil {
		return nil, err
	}
	healthCtx := withInboxHealthCandidates(ctx, rows, cursor.ID == "" && len(rows) <= inboxAttentionScanLimit)
	page.Health = s.inboxHealthSnapshotContext(healthCtx, workspace, fingerprint)
	page.Complete = page.Health.State == inboxHealthReady
	if len(rows) == 0 {
		return page, nil
	}
	if s.inboxTaskReader == nil {
		return nil, errors.New("PR inbox task reader unavailable")
	}
	settings, err := s.store.GetWorkspaceSettings(ctx, workspace)
	if err != nil {
		return nil, err
	}
	if limit <= 0 || limit > inboxAttentionMaxLimit {
		limit = inboxAttentionDefaultLimit
	}
	settingsCopy := *settings
	settingsCopy.GitHubHost = connection.GitHubHost
	return s.projectInboxAttention(ctx, page, rows, workspace, fingerprint, &settingsCopy, limit)
}

func (s *Service) projectInboxAttention(ctx context.Context, page *InboxAttentionPage, rows []*TaskPR, workspace, fingerprint string, settings *WorkspaceSettings, limit int) (*InboxAttentionPage, error) {
	var boundary *TaskPR
	if len(rows) > inboxAttentionScanLimit {
		boundary = rows[inboxAttentionScanLimit]
		page.HasMore = true
		rows = rows[:inboxAttentionScanLimit]
	}
	ids := inboxTaskIDs(rows)
	tasks, err := s.inboxTaskReader.LoadPRInboxTaskState(ctx, ids)
	if err != nil {
		return nil, err
	}
	options, err := s.store.ListTaskPRAutomationOptionsByTaskIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	indexes := make(map[string]int)
	prCount := 0
	var last *TaskPR
	for _, pr := range rows {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		task, found := tasks[pr.TaskID]
		if !found || !inboxTaskEligible(task, pr, workspace, settings) {
			last = pr
			continue
		}
		classified := classifyInboxPR(pr, inboxAutoMergeOption(options[pr.TaskID], pr), fingerprint, s.now())
		if !classified.complete {
			page.Complete = false
		}
		if len(classified.reasons) == 0 {
			last = pr
			continue
		}
		if !appendInboxAttentionPR(page, indexes, pr, task.Title, classified.reasons, limit, prCount) {
			page.HasMore = true
			boundary = pr
			break
		}
		prCount++
		last = pr
	}
	return finishInboxPage(page, last, boundary, workspace), nil
}

func finishInboxPage(page *InboxAttentionPage, last, boundary *TaskPR, workspace string) *InboxAttentionPage {
	if page.HasMore && last != nil {
		page.NextCursor = encodeInboxCursor(workspace, last)
		if len(page.Tasks) > 0 && boundary != nil {
			page.Tasks[len(page.Tasks)-1].PRsIncomplete = page.Tasks[len(page.Tasks)-1].TaskID == boundary.TaskID
		}
	}
	page.Count = len(page.Tasks)
	if !page.Complete && page.Health.State == inboxHealthReady {
		page.Health.State = string(WorkflowAttentionUnknown)
	}
	return page
}

func inboxTaskEligible(task taskmodels.PRInboxTaskState, pr *TaskPR, workspace string, settings *WorkspaceSettings) bool {
	if task.WorkspaceID != workspace || task.Archived || task.Ephemeral || task.Running {
		return false
	}
	return normalizedResourceHost(pr.GitHubHost) == normalizedResourceHost(settings.GitHubHost) && repositoryInWorkspaceScope(settings, pr.Owner, pr.Repo)
}

func appendInboxAttentionPR(page *InboxAttentionPage, indexes map[string]int, pr *TaskPR, title string, reasons []InboxAttentionReason, limit, prCount int) bool {
	index, exists := indexes[pr.TaskID]
	if (!exists && len(page.Tasks) >= limit) || prCount >= inboxAttentionMaxLimit {
		return false
	}
	if !exists {
		index = len(page.Tasks)
		indexes[pr.TaskID] = index
		page.Tasks = append(page.Tasks, InboxAttentionTask{TaskID: pr.TaskID, TaskTitle: inboxBoundedText(title, 1024), PRs: []InboxAttentionPR{}})
	}
	page.Tasks[index].PRs = append(page.Tasks[index].PRs, inboxPRView(pr, reasons))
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

func inboxPRView(pr *TaskPR, reasons []InboxAttentionReason) InboxAttentionPR {
	link := ""
	if parsed, err := url.Parse(pr.PRURL); err == nil && len(pr.PRURL) < 2048 && parsed.Scheme == "https" && parsed.User == nil && parsed.RawQuery == "" && parsed.Fragment == "" {
		if parsed.Hostname() == defaultGitHubHost || strings.EqualFold(parsed.Hostname(), strings.TrimPrefix(pr.GitHubHost, "https://")) {
			link = pr.PRURL
		}
	}
	return InboxAttentionPR{pr.ID, pr.GitHubHost, pr.Owner, pr.Repo, pr.PRNumber, link, pr.HeadSHA, reasons}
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
}

func withInboxHealthCandidates(ctx context.Context, rows []*TaskPR, fullyEnumerated bool) context.Context {
	if len(rows) > inboxAttentionScanLimit {
		rows = rows[:inboxAttentionScanLimit]
		fullyEnumerated = false
	}
	return context.WithValue(ctx, inboxHealthCandidatesKey{}, inboxHealthCandidates{rows, fullyEnumerated})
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
	if !complete {
		rows, err = s.completeInboxHealthTargets(ctx, workspace, rows, failures, prefix)
		if err != nil {
			return relevant, false
		}
		complete = true
	}
	tasks, err := s.inboxTaskReader.LoadPRInboxTaskState(ctx, inboxTaskIDs(rows))
	if err != nil {
		return relevant, false
	}
	settings, err := s.store.GetWorkspaceSettings(ctx, workspace)
	if err != nil {
		return relevant, false
	}
	connection, err := s.store.GetWorkspaceConnection(ctx, workspace)
	if err != nil || connection == nil {
		return relevant, false
	}
	settings.GitHubHost = connection.GitHubHost
	return s.filterInboxHealthTargets(ctx, workspace, rows, tasks, settings, failures, prefix, complete)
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
	var admission *AdmissionDeferredError
	return errors.Is(err, errInboxNoObservation) || errors.Is(err, errGraphQLUnsupported) || (errors.As(err, &admission) && admission.RetrySource == RetrySourceNone)
}

func inboxHealthFromError(err error, at time.Time) InboxAttentionHealth {
	health := InboxAttentionHealth{State: inboxHealthReady, ObservedAt: &at}
	if err == nil {
		return health
	}
	health.State, health.Category = "degraded", ClassifyPRDiscoveryError(err)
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
	health := inboxHealthFromError(err, at)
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
