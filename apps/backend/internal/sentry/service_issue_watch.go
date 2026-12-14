package sentry

import (
	"context"
	"errors"
	"fmt"
	executoridentity "github.com/kdlbs/kandev/apps/backend/internal/executors/identity"
	"strings"
	"time"

	"go.uber.org/zap"

	"github.com/kdlbs/kandev/apps/backend/internal/common/securityutil"
	"github.com/kdlbs/kandev/apps/backend/internal/events"
	"github.com/kdlbs/kandev/apps/backend/internal/events/bus"
	"github.com/kdlbs/kandev/apps/backend/internal/task/repository/repoerrors"
	"github.com/kdlbs/kandev/apps/backend/internal/watchreset"
)

// ErrIssueWatchNotFound is returned when GetIssueWatch's caller looks up an ID
// that doesn't exist. Callers map this to HTTP 404.
var ErrIssueWatchNotFound = errors.New("sentry: issue watch not found")

// SetEventBus wires the bus used to publish NewSentryIssueEvent. Optional: if
// unset the poller still runs but observed issues do not become Kandev tasks.
func (s *Service) SetEventBus(eb bus.EventBus) {
	s.mu.Lock()
	s.eventBus = eb
	s.mu.Unlock()
}

// CreateIssueWatch validates the request and persists a new watch row.
func (s *Service) CreateIssueWatch(ctx context.Context, req *CreateIssueWatchRequest) (*IssueWatch, error) {
	if err := validateIssueWatchCreate(req); err != nil {
		return nil, err
	}
	if strings.TrimSpace(req.SentryInstanceID) == "" {
		return nil, fmt.Errorf("%w: sentryInstanceId is required", ErrInstanceRequired)
	}
	if _, err := s.requireInstance(ctx, req.WorkspaceID, req.SentryInstanceID); err != nil {
		return nil, err
	}
	repositoryID, baseBranch, err := s.resolveRepositoryBinding(ctx, req.WorkspaceID, req.RepositoryID, req.BaseBranch)
	if err != nil {
		return nil, err
	}
	w := &IssueWatch{
		WorkspaceID:         req.WorkspaceID,
		SentryInstanceID:    req.SentryInstanceID,
		WorkflowID:          req.WorkflowID,
		WorkflowStepID:      req.WorkflowStepID,
		RepositoryID:        repositoryID,
		BaseBranch:          baseBranch,
		Filter:              normalizeFilter(req.Filter),
		AgentProfileID:      req.AgentProfileID,
		ExecutorProfileID:   req.ExecutorProfileID,
		Prompt:              req.Prompt,
		PollIntervalSeconds: req.PollIntervalSeconds,
		MaxInflightTasks:    req.MaxInflightTasks,
		Enabled:             true,
	}
	if req.Enabled != nil {
		w.Enabled = *req.Enabled
	}

	if _, err := s.executorActorContext(ctx, executoridentity.CreatorUserID(ctx), w.ExecutorProfileID, w.WorkspaceID); err != nil {
		return nil, err
	}
	if err := s.store.CreateIssueWatch(ctx, w); err != nil {
		return nil, err
	}
	return w, nil
}

// ListIssueWatches returns the watches configured for a workspace.
func (s *Service) ListIssueWatches(ctx context.Context, workspaceID string) ([]*IssueWatch, error) {
	return s.store.ListIssueWatches(ctx, workspaceID)
}

// ListAllIssueWatches returns every watch the caller may see. For a scoped
// caller that is only their own workspaces' watches; for an identity-less
// internal caller (unscoped) it is every watch, as before auth.
func (s *Service) ListAllIssueWatches(ctx context.Context) ([]*IssueWatch, error) {
	watches, err := s.store.ListAllIssueWatches(ctx)
	if err != nil {
		return nil, err
	}
	return s.filterIssueWatchesByAccess(ctx, watches)
}

// filterIssueWatchesByAccess keeps only watches whose workspace the caller may
// access. Access decisions are memoized per workspace so a long list costs one
// authorize call per distinct workspace, not one per watch. Only an
// ErrWorkspaceNotFound denial drops a watch; any other authorizer error (a
// transient DB failure, say) is propagated so the caller sees the failure
// rather than a silently truncated 200.
func (s *Service) filterIssueWatchesByAccess(ctx context.Context, watches []*IssueWatch) ([]*IssueWatch, error) {
	decision := make(map[string]bool)
	visible := make([]*IssueWatch, 0, len(watches))
	for _, w := range watches {
		allowed, seen := decision[w.WorkspaceID]
		if !seen {
			switch err := s.authorizeWorkspaceAccess(ctx, w.WorkspaceID); {
			case err == nil:
				allowed = true
			case errors.Is(err, repoerrors.ErrWorkspaceNotFound):
				allowed = false
			default:
				return nil, err
			}
			decision[w.WorkspaceID] = allowed
		}
		if allowed {
			visible = append(visible, w)
		}
	}
	return visible, nil
}

// GetIssueWatch returns a single watch by ID or ErrIssueWatchNotFound.
func (s *Service) GetIssueWatch(ctx context.Context, id string) (*IssueWatch, error) {
	w, err := s.store.GetIssueWatch(ctx, id)
	if err != nil {
		return nil, err
	}
	if w == nil {
		return nil, ErrIssueWatchNotFound
	}
	return w, nil
}

// UpdateIssueWatch applies a partial update by patching only the fields the
// caller explicitly set, then persists the result.
func (s *Service) UpdateIssueWatch(ctx context.Context, id string, req *UpdateIssueWatchRequest) (*IssueWatch, error) {
	w, err := s.GetIssueWatch(ctx, id)
	if err != nil {
		return nil, err
	}
	prevRepositoryID, prevBaseBranch := w.RepositoryID, w.BaseBranch
	applyIssueWatchPatch(w, req)
	if err := validateFilter(w.Filter); err != nil {
		return nil, err
	}
	// Only enforce the single-status rule when the caller actually changed the
	// filter. A partial update that leaves the filter untouched (e.g. the
	// enable/disable toggle) must not fail on a legacy multi-status watch.
	if req.Filter != nil {
		if err := validateFilterStatuses(w.Filter); err != nil {
			return nil, err
		}
		if err := validateFilterStatsPeriod(w.Filter); err != nil {
			return nil, err
		}
	}
	if w.WorkflowID == "" || w.WorkflowStepID == "" {
		return nil, fmt.Errorf("%w: workflowId and workflowStepId cannot be empty", ErrInvalidConfig)
	}
	if err := validateMaxInflightTasks(w.MaxInflightTasks); err != nil {
		return nil, err
	}
	if err := validatePollInterval(w.PollIntervalSeconds); err != nil {
		return nil, err
	}
	// Only validate/resolve the binding when its value actually changed. The
	// dialog re-sends repositoryId/baseBranch on every PATCH, and an unchanged
	// binding whose repo was since soft-deleted must not block edits to other
	// fields (prompt, filter, …).
	if w.RepositoryID != prevRepositoryID || w.BaseBranch != prevBaseBranch {
		repositoryID, baseBranch, err := s.resolveRepositoryBinding(ctx, w.WorkspaceID, w.RepositoryID, w.BaseBranch)
		if err != nil {
			return nil, err
		}
		w.RepositoryID = repositoryID
		w.BaseBranch = baseBranch
	}

	if _, err := s.executorActorContext(ctx, w.CreatedByUserID, w.ExecutorProfileID, w.WorkspaceID); err != nil {
		return nil, err
	}
	if err := s.store.UpdateIssueWatch(ctx, w); err != nil {
		return nil, err
	}
	return w, nil
}

// DeleteIssueWatch removes the watch and its dedup rows. Idempotent.
func (s *Service) DeleteIssueWatch(ctx context.Context, id string) error {
	return s.store.DeleteIssueWatch(ctx, id)
}

// sentryIssueWatchResetter is the watchreset.Resetter adapter for a single
// Sentry issue watch. Closes over the store and watch ID so the shared
// watchreset.Run helper stays integration-agnostic.
type sentryIssueWatchResetter struct {
	store   *Store
	watchID string
}

func (r *sentryIssueWatchResetter) ListTaskIDs(ctx context.Context) ([]string, error) {
	return r.store.ListIssueWatchTaskIDs(ctx, r.watchID)
}

func (r *sentryIssueWatchResetter) Clear(ctx context.Context) error {
	return r.store.ResetIssueWatchState(ctx, r.watchID)
}

// PreviewResetIssueWatch returns how many tasks ResetIssueWatch would
// cascade-delete. Used by the frontend to populate the confirmation dialog.
func (s *Service) PreviewResetIssueWatch(ctx context.Context, watchID string) (int, error) {
	return watchreset.Preview(ctx, &sentryIssueWatchResetter{store: s.store, watchID: watchID})
}

// ResetIssueWatch is destructive: cascade-deletes every task previously
// created by the watch (including archived), wipes the per-watch dedup
// rows, and nulls last_polled_at so the next poll re-imports every
// currently-matching issue. Returns the count of tasks deleted.
func (s *Service) ResetIssueWatch(ctx context.Context, watchID string) (int, error) {
	s.mu.Lock()
	td := s.taskDeleter
	s.mu.Unlock()
	if td == nil {
		return 0, errors.New("sentry: task deleter not wired; reset unavailable")
	}
	res, err := watchreset.Run(ctx,
		&sentryIssueWatchResetter{store: s.store, watchID: watchID},
		td, s.log)
	return res.TasksDeleted, err
}

// CheckIssueWatch runs the watch's filter once per configured project and
// returns the Sentry instance actually polled (resolved via
// resolveWatchInstanceID — never w.SentryInstanceID directly, which is empty
// for an unbound legacy watch) plus the issues that haven't been turned into
// tasks yet, merged across every project. last_polled_at is stamped
// regardless of whether the search succeeded — a failing search still counts
// as "we tried".
//
// Concurrency note: callers must tolerate being handed an issue that gets
// stolen by a concurrent reserver. The duplicate publish is harmless — the
// second reserver loses the INSERT OR IGNORE race in the orchestrator and
// bails. Same pattern as the Linear / Jira watchers.
func (s *Service) CheckIssueWatch(ctx context.Context, w *IssueWatch) (string, []*SentryIssue, error) {
	var admissionErr error
	ctx, admissionErr = s.executorActorContext(ctx, w.CreatedByUserID, w.ExecutorProfileID, w.WorkspaceID)
	if admissionErr != nil {
		return "", nil, admissionErr
	}

	defer s.stampWatchLastPolled(w.ID)
	if len(w.Filter.ProjectSlugs) == 0 {
		// A watch with no configured project is invalid, not "browse the whole
		// org" — validateFilter rejects this at create/update time, so reaching
		// it here means corrupted/legacy data. Fail loudly instead of silently
		// polling (and creating tasks for) every project in the org.
		err := fmt.Errorf("%w: watch has no configured project", ErrInvalidConfig)
		s.stampWatchError(w.ID, err.Error())
		return "", nil, err
	}
	if w.Filter.StatsPeriod != "" {
		if _, _, ok := parseStatsPeriodUnits(w.Filter.StatsPeriod); !ok {
			// A stored lookback outside the supported syntax has no `age:` term
			// to constrain the search, so fail the poll closed instead of
			// matching (and creating tasks for) issues of any age. Watch rows
			// created before the write guard reject such a value, and they are
			// never rewritten here.
			err := fmt.Errorf("%w: watch lookback period %q is not a whole number of hours, days, or weeks",
				ErrInvalidConfig, w.Filter.StatsPeriod)
			s.stampWatchError(w.ID, err.Error())
			return "", nil, err
		}
	}
	instanceID, err := s.resolveWatchInstanceID(ctx, w)
	if err != nil {
		s.stampWatchError(w.ID, err.Error())
		return "", nil, err
	}
	client, err := s.clientForInstance(ctx, instanceID)
	if err != nil {
		return instanceID, nil, err
	}
	seen, err := s.store.ListSeenIssueShortIDs(ctx, w.ID)
	if err != nil {
		// Skip this tick rather than treat a failed dedup read as "nothing seen":
		// a nil map would let the whole page (up to 100 issues per project)
		// publish as events. The next tick retries with a working dedup set.
		return instanceID, nil, fmt.Errorf("load dedup set for watch %s: %w", w.ID, err)
	}
	out := make([]*SentryIssue, 0, len(w.Filter.ProjectSlugs))
	for _, projectSlug := range w.Filter.ProjectSlugs {
		projectFilter := w.Filter
		projectFilter.ProjectSlugs = []string{projectSlug}
		// Intentionally reads only the first page per project per tick
		// (bounded-page-per-tick invariant, matching the Linear/Jira watchers).
		// SearchIssues sorts results by first-seen descending (sort=new) so
		// newly created issues reliably land on page one and are not missed by
		// the single-page read.
		res, err := client.SearchIssues(ctx, projectFilter, "")
		if err != nil {
			return instanceID, nil, fmt.Errorf("search issues for project %q: %w", projectSlug, err)
		}
		for i := range res.Issues {
			issue := res.Issues[i]
			if _, ok := seen[issue.ShortID]; ok {
				continue
			}
			// Guards against the same short_id surfacing twice within this
			// tick (e.g. a duplicate page entry) so the orchestrator never
			// gets handed the same issue twice from a single CheckIssueWatch
			// call.
			seen[issue.ShortID] = struct{}{}
			out = append(out, &issue)
		}
	}
	s.clearWatchError(w.ID)
	return instanceID, out, nil
}

// stampWatchLastPolled writes the current timestamp using a fresh background
// context with a short write deadline, so a cancelled caller ctx (e.g. shutdown)
// doesn't drop the liveness record.
func (s *Service) stampWatchLastPolled(watchID string) {
	ctx, cancel := context.WithTimeout(context.Background(), authHealthWriteTimeout)
	defer cancel()
	if err := s.store.UpdateIssueWatchLastPolled(ctx, watchID, time.Now().UTC()); err != nil {
		s.log.Warn("sentry: update last_polled_at failed",
			zap.String("watch_id", watchID), zap.Error(err))
	}
}

// resolveWatchInstanceID picks the Sentry instance a watch should poll. A
// bound watch uses its stored instance. An unbound (migrated legacy) watch
// resolves to the workspace's sole instance per ADR-0030, regardless of that
// instance's health — matching the pre-existing single-instance contract.
// When the workspace has several instances, the choice is otherwise
// ambiguous, so it narrows to the healthy subset: a single healthy instance
// wins, and zero or several healthy instances still cannot run unambiguously.
func (s *Service) resolveWatchInstanceID(ctx context.Context, w *IssueWatch) (string, error) {
	if w.SentryInstanceID != "" {
		return w.SentryInstanceID, nil
	}
	instances, err := s.store.ListInstances(ctx, w.WorkspaceID)
	if err != nil {
		return "", err
	}
	switch len(instances) {
	case 0:
		return "", fmt.Errorf("%w: watch is unbound and its workspace has no Sentry instance", ErrNotConfigured)
	case 1:
		return instances[0].ID, nil
	default:
		return resolveAmbiguousWatchInstance(instances)
	}
}

// resolveAmbiguousWatchInstance breaks a multi-instance tie by preferring the
// workspace's sole healthy instance; zero or several healthy instances remain
// ambiguous and require an explicit binding.
func resolveAmbiguousWatchInstance(instances []*SentryConfig) (string, error) {
	healthyInstances := make([]*SentryConfig, 0, len(instances))
	for _, instance := range instances {
		if instance.LastOk {
			healthyInstances = append(healthyInstances, instance)
		}
	}
	switch len(healthyInstances) {
	case 1:
		return healthyInstances[0].ID, nil
	case 0:
		return "", fmt.Errorf("%w: watch is unbound and its workspace has no healthy Sentry instance", ErrNotConfigured)
	default:
		return "", fmt.Errorf("%w: watch is unbound and its workspace has %d healthy Sentry instances; bind one to the watch", ErrInvalidConfig, len(healthyInstances))
	}
}

// stampWatchError records a non-fatal poll-time failure cause on the watch row
// without disabling it, using a detached short-deadline context so a cancelled
// caller ctx does not drop the record.
func (s *Service) stampWatchError(watchID, cause string) {
	ctx, cancel := context.WithTimeout(context.Background(), authHealthWriteTimeout)
	defer cancel()
	if err := s.store.StampIssueWatchError(ctx, watchID, cause); err != nil {
		s.log.Warn("sentry: stamp watch error failed",
			zap.String("watch_id", watchID), zap.Error(err))
	}
}

// clearWatchError removes stale poll error state using a detached context so a
// successful check still clears it if the caller context is subsequently
// cancelled.
func (s *Service) clearWatchError(watchID string) {
	ctx, cancel := context.WithTimeout(context.Background(), authHealthWriteTimeout)
	defer cancel()
	if err := s.store.ClearIssueWatchError(ctx, watchID); err != nil {
		s.log.Warn("sentry: clear watch error failed",
			zap.String("watch_id", watchID), zap.Error(err))
	}
}

// ReserveIssueWatchTask exposes the dedup store API to the orchestrator's
// WatcherSource implementation.
func (s *Service) ReserveIssueWatchTask(ctx context.Context, watchID, shortID, issueURL string) (bool, error) {
	return s.store.ReserveIssueWatchTask(ctx, watchID, shortID, issueURL)
}

// AssignIssueWatchTaskID exposes the dedup store API to the orchestrator's
// WatcherSource implementation.
func (s *Service) AssignIssueWatchTaskID(ctx context.Context, watchID, shortID, taskID string) error {
	return s.store.AssignIssueWatchTaskID(ctx, watchID, shortID, taskID)
}

// ReleaseIssueWatchTask exposes the dedup store API to the orchestrator's
// WatcherSource implementation.
func (s *Service) ReleaseIssueWatchTask(ctx context.Context, watchID, shortID string) error {
	return s.store.ReleaseIssueWatchTask(ctx, watchID, shortID)
}

// publishNewSentryIssueEvent emits the orchestrator-facing event for one
// freshly-observed issue. instanceID must be the instance actually polled
// (CheckIssueWatch's resolved return value) rather than w.SentryInstanceID,
// which is empty for an unbound legacy watch. No-op when the event bus is not
// wired (tests, early boot).
func (s *Service) publishNewSentryIssueEvent(ctx context.Context, w *IssueWatch, instanceID string, issue *SentryIssue) {
	s.mu.Lock()
	eb := s.eventBus
	s.mu.Unlock()
	if eb == nil {
		return
	}
	evt := bus.NewEvent(events.SentryNewIssue, "sentry", &NewSentryIssueEvent{
		CreatedByUserID:   w.CreatedByUserID,
		IssueWatchID:      w.ID,
		WorkspaceID:       w.WorkspaceID,
		SentryInstanceID:  instanceID,
		WorkflowID:        w.WorkflowID,
		WorkflowStepID:    w.WorkflowStepID,
		RepositoryID:      w.RepositoryID,
		BaseBranch:        w.BaseBranch,
		AgentProfileID:    w.AgentProfileID,
		ExecutorProfileID: w.ExecutorProfileID,
		Prompt:            w.Prompt,
		MaxInflightTasks:  w.MaxInflightTasks,
		Issue:             issue,
	})
	if err := eb.Publish(ctx, events.SentryNewIssue, evt); err != nil {
		s.log.Warn("sentry: publish new issue event failed",
			zap.String("watch_id", w.ID), zap.String("short_id", issue.ShortID), zap.Error(err))
	}
}

// resolveRepositoryBinding validates the watch's optional repository binding
// against its workspace and fills an empty base branch with the repository's
// default branch. An empty repositoryID clears the binding (and forces an empty
// base branch), preserving the historical repo-less behaviour. When no
// RepositoryLookup is wired (unit tests, early boot), the binding is accepted
// as-is and the default-branch fill is skipped.
func (s *Service) resolveRepositoryBinding(ctx context.Context, workspaceID, repositoryID, baseBranch string) (string, string, error) {
	repositoryID = strings.TrimSpace(repositoryID)
	baseBranch = strings.TrimSpace(baseBranch)
	if repositoryID == "" {
		return "", "", nil
	}
	// Reject a non-empty base branch that isn't a safe git ref before it can be
	// persisted and copied into watcher-created tasks (then fail at worktree
	// launch). Empty defers to the repo's default branch below.
	if baseBranch != "" && !securityutil.IsValidBaseBranchRef(baseBranch) {
		return "", "", fmt.Errorf("%w: base branch %q is not a valid git ref", ErrInvalidConfig, baseBranch)
	}
	rl := s.getRepositoryLookup()
	if rl == nil {
		return repositoryID, baseBranch, nil
	}
	repoWorkspace, defaultBranch, ok := rl.GetRepository(ctx, repositoryID)
	if !ok {
		return "", "", fmt.Errorf("%w: repository %q not found", ErrInvalidConfig, repositoryID)
	}
	if repoWorkspace != workspaceID {
		return "", "", fmt.Errorf("%w: repository %q does not belong to this workspace", ErrInvalidConfig, repositoryID)
	}
	if baseBranch == "" {
		baseBranch = defaultBranch
	}
	return repositoryID, baseBranch, nil
}

func validateIssueWatchCreate(req *CreateIssueWatchRequest) error {
	if req.WorkspaceID == "" {
		return fmt.Errorf("%w: workspaceId required", ErrInvalidConfig)
	}
	if req.WorkflowID == "" || req.WorkflowStepID == "" {
		return fmt.Errorf("%w: workflowId and workflowStepId required", ErrInvalidConfig)
	}
	nf := normalizeFilter(req.Filter)
	if err := validateFilter(nf); err != nil {
		return err
	}
	if err := validateFilterStatuses(nf); err != nil {
		return err
	}
	if err := validateFilterStatsPeriod(nf); err != nil {
		return err
	}
	if err := validateMaxInflightTasks(req.MaxInflightTasks); err != nil {
		return err
	}
	if req.PollIntervalSeconds != 0 {
		if err := validatePollInterval(req.PollIntervalSeconds); err != nil {
			return err
		}
	}
	return nil
}

// validateMaxInflightTasks rejects non-positive caps. A nil pointer is
// "uncapped" and explicitly allowed.
func validateMaxInflightTasks(v *int) error {
	if v == nil {
		return nil
	}
	if *v <= 0 {
		return fmt.Errorf("%w: maxInflightTasks must be a positive integer", ErrInvalidConfig)
	}
	return nil
}

// validateFilter requires the minimum identity for a Sentry search: an org and
// a project. Other fields (environment, levels, statuses, query, statsPeriod)
// are optional.
func validateFilter(f SearchFilter) error {
	if f.OrgSlug == "" {
		return fmt.Errorf("%w: filter.orgSlug is required", ErrInvalidConfig)
	}
	if len(f.ProjectSlugs) == 0 {
		return fmt.Errorf("%w: filter.projectSlugs must contain at least one project", ErrInvalidConfig)
	}
	return nil
}

// validateFilterStatuses rejects a filter that carries more than one status.
// Sentry has no OR form for the `is:` keyword (unlike levels, which use the
// `level:[...]` bracket syntax), so two `is:` tokens would AND-combine into a
// query that silently matches nothing. Applied when a filter is created or
// changed — never against an unchanged stored filter, so a legacy multi-status
// watch can still be paused/resumed without first being edited.
func validateFilterStatuses(f SearchFilter) error {
	if len(f.Statuses) > 1 {
		return fmt.Errorf("%w: filter.statuses must contain at most one status because Sentry has no OR form for the is keyword", ErrInvalidConfig)
	}
	return nil
}

// validateFilterStatsPeriod rejects a non-empty lookback value that the shared
// accepted syntax (see parseStatsPeriodUnits) cannot express. The field is
// optional, so an empty value stays valid; like validateFilterStatuses this is
// applied only when a filter is created or changed, never against an unchanged
// stored one, so a legacy row cannot block an unrelated update.
func validateFilterStatsPeriod(f SearchFilter) error {
	if f.StatsPeriod == "" {
		return nil
	}
	if _, _, ok := parseStatsPeriodUnits(f.StatsPeriod); !ok {
		return fmt.Errorf("%w: filter.statsPeriod must be a whole number of hours, days, or weeks such as 24h or 7d", ErrInvalidConfig)
	}
	return nil
}

func validatePollInterval(seconds int) error {
	if seconds < MinIssueWatchPollInterval || seconds > MaxIssueWatchPollInterval {
		return fmt.Errorf("%w: pollIntervalSeconds must be between %d and %d",
			ErrInvalidConfig, MinIssueWatchPollInterval, MaxIssueWatchPollInterval)
	}
	return nil
}

// normalizeFilter trims string fields and drops empty list entries so a filter
// that looks empty after normalization fails the minimum-identity check
// instead of slipping through with whitespace.
func normalizeFilter(f SearchFilter) SearchFilter {
	out := SearchFilter{
		OrgSlug:     strings.TrimSpace(f.OrgSlug),
		Environment: strings.TrimSpace(f.Environment),
		Query:       strings.TrimSpace(f.Query),
		StatsPeriod: strings.TrimSpace(f.StatsPeriod),
	}
	seenProjects := make(map[string]struct{}, len(f.ProjectSlugs))
	for _, v := range f.ProjectSlugs {
		v = strings.TrimSpace(v)
		if v == "" {
			continue
		}
		if _, dup := seenProjects[v]; dup {
			continue
		}
		seenProjects[v] = struct{}{}
		out.ProjectSlugs = append(out.ProjectSlugs, v)
	}
	for _, v := range f.Levels {
		v = strings.TrimSpace(v)
		if v != "" {
			out.Levels = append(out.Levels, v)
		}
	}
	for _, v := range f.Statuses {
		v = strings.TrimSpace(v)
		if v != "" {
			out.Statuses = append(out.Statuses, v)
		}
	}
	return out
}

func applyIssueWatchPatch(w *IssueWatch, req *UpdateIssueWatchRequest) {
	if req.WorkflowID != nil {
		w.WorkflowID = *req.WorkflowID
	}
	if req.WorkflowStepID != nil {
		w.WorkflowStepID = *req.WorkflowStepID
	}
	// RepositoryID / BaseBranch are applied here; UpdateIssueWatch then runs them
	// through resolveRepositoryBinding (workspace check + default-branch fill, or
	// clear when empty). An empty RepositoryID unbinds the watch. Switching to a
	// different repository without an explicit base branch resets the branch so
	// the new repo's default is used instead of carrying the old repo's branch.
	if req.RepositoryID != nil {
		if *req.RepositoryID != w.RepositoryID && req.BaseBranch == nil {
			w.BaseBranch = ""
		}
		w.RepositoryID = *req.RepositoryID
	}
	if req.BaseBranch != nil {
		w.BaseBranch = *req.BaseBranch
	}
	if req.Filter != nil {
		w.Filter = normalizeFilter(*req.Filter)
	}
	if req.AgentProfileID != nil {
		w.AgentProfileID = *req.AgentProfileID
	}
	if req.ExecutorProfileID != nil {
		w.ExecutorProfileID = *req.ExecutorProfileID
	}
	if req.Prompt != nil {
		w.Prompt = *req.Prompt
	}
	if req.Enabled != nil {
		w.Enabled = *req.Enabled
	}
	if req.PollIntervalSeconds != nil {
		w.PollIntervalSeconds = *req.PollIntervalSeconds
	}
	// MaxInflightTasks is tri-state (optional.Int): only apply it when the
	// field was present in the payload. Absent leaves the cap unchanged; null
	// clears it to uncapped; a value sets the cap.
	if req.MaxInflightTasks.Present {
		w.MaxInflightTasks = req.MaxInflightTasks.Value
	}
}
