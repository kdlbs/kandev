package statussummary

import (
	"context"
	"fmt"
	"math/rand"
	"sync"
	"time"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
)

// SummaryStore is the small persistence boundary needed by the live
// projector. Keeping it local to this package avoids making the projector
// depend on the task repository package, which already imports this model.
type SummaryStore interface {
	LoadTaskStatusSummaries(ctx context.Context, taskIDs []string) (map[string]*TaskStatusSummary, error)
	CompareAndUpdateTaskStatusSummary(ctx context.Context, stored *StoredTaskStatusSummary) (bool, error)
}

// WorkspaceResolver fills in workspace ownership for source events that only
// carry task_id (session, message, and Git observations historically do not
// include workspace_id in their payloads).
type WorkspaceResolver func(context.Context, string) (string, error)

// GitObservation is the bounded source state for one repository. It is kept
// internal to the projector and never serialized into the task summary.
type GitObservation struct {
	Repository string
	Summary    GitSummary
}

// GitObservationLoader rehydrates the keyed repository observations that are
// needed when a projector is recreated after a process restart.
type GitObservationLoader func(context.Context, string) ([]GitObservation, error)

// PendingActionLoader returns the authoritative pending action for every
// input-capable session belonging to one task.
type PendingActionLoader func(context.Context, string) (map[string]string, error)

// SessionObservationSnapshot is the authoritative keyed session state needed
// to rebuild aggregates that cannot be recovered from their single summary
// representative after a restart or compare-and-set loss.
type SessionObservationSnapshot struct {
	Sessions         []RebuildSession
	ActivityObserved bool
	ErrorsObserved   bool
	// UnreadObserved is true when every session's unread ranks were read. A failed read leaves it false so the stored unread
	// aggregate stays authoritative.
	UnreadObserved bool
}

// SessionObservationLoader rehydrates the complete session, activity, and
// error source observations for one task.
type SessionObservationLoader func(context.Context, string) (SessionObservationSnapshot, error)

// TaskLaunchErrorObservation reports whether the task-owned launch-error key
// was observed. A malformed key is not authoritative, so callers can retain
// the last valid summary while an absent key explicitly clears the projection.
type TaskLaunchErrorObservation struct {
	Error    *ActiveErrorSummary
	Observed bool
}

// TaskLaunchErrorLoader reads the bounded task-owned pre-session error source.
type TaskLaunchErrorLoader func(context.Context, string) (TaskLaunchErrorObservation, error)

// TaskTurnErrorObservation reports whether the task-owned turn-error key was
// observed. An observed absence clears the projection; an unobserved source
// keeps the last valid one.
type TaskTurnErrorObservation struct {
	Error    *TurnErrorSummary
	Observed bool
}

// TaskTurnErrorLoader reads the bounded failed-turn attention pointer.
type TaskTurnErrorLoader func(context.Context, string) (TaskTurnErrorObservation, error)

// TaskActivityLoader rehydrates the durable maximum activity timestamp for a
// task when a projector starts with a legacy or incomplete summary row.
type TaskActivityLoader func(context.Context, string) (*time.Time, error)

// PullRequestLoader rehydrates the keyed PR observations needed to preserve
// sibling pull requests across projector restarts and CAS rebases.
type PullRequestLoader func(context.Context, string) ([]PullRequestInput, error)

// LaunchQueueLoader reads the task-owned automatic launch queue. The loader
// returns nil when the task has no deferred launch.
type LaunchQueueLoader func(context.Context, string) (*LaunchQueueSummary, error)

// CompletionGateLoader reads the bounded current completion state for one task.
type CompletionGateLoader func(context.Context, string) (*CompletionGateSummary, error)

// WorkflowCompletionLoader reads the bounded current automatic-exit state.
type WorkflowCompletionLoader func(context.Context, string) (*WorkflowCompletionSummary, error)

// QuotaWaitLoader reads the task's live limit wait. The loader returns nil when
// no session of the task is parked on a provider limit.
type QuotaWaitLoader func(context.Context, string) (*QuotaWaitSummary, error)

// SummaryUpdated is the complete replacement payload sent to workspace
// subscribers. It intentionally contains no transcript, file list, or source
// event payload.
type SummaryUpdated struct {
	TaskID      string            `json:"task_id"`
	WorkspaceID string            `json:"workspace_id"`
	Summary     TaskStatusSummary `json:"status_summary"`
}

// GetWorkspaceID lets the WebSocket broadcaster route the event without
// reflecting into the replacement payload.
func (e SummaryUpdated) GetWorkspaceID() string { return e.WorkspaceID }

type ProjectorConfig struct {
	Store                   SummaryStore
	EventBus                bus.EventBus
	ResolveWorkspace        WorkspaceResolver
	LoadGitObservations     GitObservationLoader
	LoadPendingActions      PendingActionLoader
	LoadSessionObservations SessionObservationLoader
	LoadTaskLaunchError     TaskLaunchErrorLoader
	LoadTaskTurnError       TaskTurnErrorLoader
	LoadTaskActivity        TaskActivityLoader
	LoadPullRequests        PullRequestLoader
	LoadLaunchQueue         LaunchQueueLoader
	LoadCompletionGate      CompletionGateLoader
	LoadWorkflowCompletion  WorkflowCompletionLoader
	// LoadSessionUnreadState reads unread ranks for sessions when an event
	// needs them. Nil keeps the stored unread aggregate as the projection.
	LoadSessionUnreadState SessionUnreadStateLoader
	// LoadQuotaWait projects a session parked on a provider limit. It is
	// refreshed on session lifecycle events, which is when a routing decision
	// can install or clear such a wait; nil disables the projection.
	LoadQuotaWait QuotaWaitLoader
	// LoadLatestMessages reads the newest previewable agent message per
	// session. Nil keeps message text out of the projection, which is how the
	// card-latest-message feature is turned off.
	LoadLatestMessages LatestMessageLoader
	// CountQueuedPrompts returns the number of prompts currently en-queued for
	// a task across all of its sessions (pending semantics identical to
	// message.queue.get). Wired from the messagequeue service at the
	// composition root; nil disables queued-prompt projection.
	CountQueuedPrompts func(context.Context, string) (int, error)
	Logger             *logger.Logger
	Now                func() time.Time
	// RetryBackoff paces genuine compare-and-set retries so two writers that
	// collide do not immediately collide again. It receives the zero-based
	// retry attempt (0 for the wait before the second try) and must return
	// once the caller should retry, or ctx.Err() if ctx is done first. Nil
	// selects the built-in bounded exponential backoff with jitter; tests may
	// inject a fast/no-op implementation to keep unit tests instantaneous
	// while still exercising the retry path.
	RetryBackoff func(ctx context.Context, attempt int) error
	// UnreadRiseHold defers a write whose only change is a newly unread
	// session, so a prompt mark-read of the displayed session coalesces with
	// it. It also groups the updates of a latest message that is still being
	// written. Zero writes every such change immediately.
	UnreadRiseHold time.Duration
	// ScheduleUnreadFlush runs flush after delay and returns a cancel
	// function. Nil uses a timer; tests inject a manual scheduler.
	ScheduleUnreadFlush func(delay time.Duration, flush func()) (cancel func())
}

// Projector converts authoritative, bounded occurrences into one complete
// task summary. It serializes source application and persistence per task so
// independent tasks do not block one another during a burst. Raw stream events
// are never subscribed to here.
type Projector struct {
	store                   SummaryStore
	eventBus                bus.EventBus
	resolveWorkspace        WorkspaceResolver
	loadGitObservations     GitObservationLoader
	loadPendingActions      PendingActionLoader
	loadSessionObservations SessionObservationLoader
	loadTaskLaunchError     TaskLaunchErrorLoader
	loadTaskTurnError       TaskTurnErrorLoader
	loadTaskActivity        TaskActivityLoader
	loadPullRequests        PullRequestLoader
	loadLaunchQueue         LaunchQueueLoader
	loadCompletionGate      CompletionGateLoader
	loadWorkflowCompletion  WorkflowCompletionLoader
	loadSessionUnreadState  SessionUnreadStateLoader
	loadQuotaWait           QuotaWaitLoader
	loadLatestMessages      LatestMessageLoader
	countQueuedPrompts      func(context.Context, string) (int, error)
	logger                  *logger.Logger
	now                     func() time.Time
	retryBackoff            func(ctx context.Context, attempt int) error
	unreadRiseHold          time.Duration
	scheduleUnreadFlush     func(delay time.Duration, flush func()) (cancel func())

	mu         sync.Mutex
	state      map[string]*projectionState
	taskLockMu sync.Mutex
	taskLocks  map[string]*taskProjectionLock
	subs       []bus.Subscription

	flushMu       sync.Mutex
	unreadFlushes map[string]func()
	closed        bool
}

type taskProjectionLock struct {
	mu   sync.Mutex
	refs int
}

type projectionState struct {
	workspaceID       string
	revision          uint64
	current           *TaskStatusSummary
	queuedCount       int
	lastActivityAt    *time.Time
	sessions          map[string]sessionObservation
	sessionsObserved  bool
	pending           map[string]string
	pendingRequests   map[string]pendingRequestIdentity
	taskPending       string
	pendingObserved   bool
	activityObserved  bool
	errors            map[string]*ActiveErrorSummary
	taskError         *ActiveErrorSummary
	taskErrorObserved bool
	turnError         *TurnErrorSummary
	turnErrorObserved bool
	// clearedErrorStamps records, per session, the stamp of the last error this
	// projection cleared, so a durable breadcrumb replayed on a later session
	// event cannot re-arm an error affordance the agent already recovered from.
	clearedErrorStamps         map[string]string
	errorsObserved             bool
	git                        map[string]GitSummary
	gitBaseline                *GitSummary
	gitObserved                bool
	prs                        map[string]pullRequestObservation
	prBaseline                 *PullRequestSummary
	prObserved                 bool
	launchQueue                *LaunchQueueSummary
	launchQueueObserved        bool
	completionGate             *CompletionGateSummary
	completionGateObserved     bool
	workflowCompletion         *WorkflowCompletionSummary
	workflowCompletionObserved bool
	// unreadObserved means every session's unread ranks come from an
	// authoritative read; otherwise unreadBaseline is the projected list.
	unreadObserved    bool
	unreadBaseline    []string
	quotaWait         *QuotaWaitSummary
	quotaWaitObserved bool
	// latestMessages holds the newest previewable agent message per session
	// once latestObserved is set; until then latestBaseline is projected.
	latestMessages map[string]SessionLatestMessages
	latestObserved bool
	latestBaseline *LatestMessageSummary
}

type sessionObservation struct {
	id                  string
	state               string
	isPrimary           bool
	foregroundActivity  string
	activeSubagentCount int
	unread              sessionUnreadRanks
}

type pendingRequestIdentity struct {
	messageType string
	pendingID   string
}

type pullRequestObservation struct {
	state                     string
	isDraft                   *bool
	owner                     string
	repo                      string
	number                    int
	url                       string
	reviewState               string
	checksState               string
	checkDisplayState         string
	checkDisplayAuthoritative bool
	checkDisplayActive        bool
	mergeableState            string
	hasMergeConflicts         *bool
	mergeQueueState           string
	unresolvedReviewCount     int
	reviewCount               int
	pendingReviewCount        int
	requiredReviews           int
	requiredReviewsUnmet      *bool
	checksTotal               int
	checksPassing             int
	autoFixEnabled            bool
	autoMergeEnabled          bool
	headSHA                   string
	workflowAttentionState    string
	workflowAttentionHeadSHA  string
	workflowAttentionStale    bool
}

func NewProjector(cfg ProjectorConfig) *Projector {
	log := cfg.Logger
	if log == nil {
		log = logger.Default()
	}
	now := cfg.Now
	if now == nil {
		now = func() time.Time { return time.Now().UTC() }
	}
	retryBackoff := cfg.RetryBackoff
	if retryBackoff == nil {
		retryBackoff = defaultCASRetryBackoff
	}
	scheduleUnreadFlush := cfg.ScheduleUnreadFlush
	if scheduleUnreadFlush == nil {
		scheduleUnreadFlush = scheduleWithTimer
	}
	return &Projector{
		store:                   cfg.Store,
		eventBus:                cfg.EventBus,
		resolveWorkspace:        cfg.ResolveWorkspace,
		loadGitObservations:     cfg.LoadGitObservations,
		loadPendingActions:      cfg.LoadPendingActions,
		loadSessionObservations: cfg.LoadSessionObservations,
		loadTaskLaunchError:     cfg.LoadTaskLaunchError,
		loadTaskTurnError:       cfg.LoadTaskTurnError,
		loadTaskActivity:        cfg.LoadTaskActivity,
		loadPullRequests:        cfg.LoadPullRequests,
		loadLaunchQueue:         cfg.LoadLaunchQueue,
		loadCompletionGate:      cfg.LoadCompletionGate,
		loadWorkflowCompletion:  cfg.LoadWorkflowCompletion,
		loadSessionUnreadState:  cfg.LoadSessionUnreadState,
		loadQuotaWait:           cfg.LoadQuotaWait,
		loadLatestMessages:      cfg.LoadLatestMessages,
		countQueuedPrompts:      cfg.CountQueuedPrompts,
		logger:                  log.WithFields(zap.String("component", "task-status-summary-projector")),
		now:                     now,
		retryBackoff:            retryBackoff,
		unreadRiseHold:          cfg.UnreadRiseHold,
		scheduleUnreadFlush:     scheduleUnreadFlush,
		state:                   make(map[string]*projectionState),
		taskLocks:               make(map[string]*taskProjectionLock),
		unreadFlushes:           make(map[string]func()),
	}
}

// casRetryBaseDelay and casRetryMaxDelay bound the in-process wait between a
// rejected compare-and-set and the next retry. These are intentionally small
// (single-digit milliseconds): the goal is only to avoid two writers
// retrying in lockstep, not to throttle event handling. A per-task mutex
// already serializes this projector's own writers, so this backoff exists for
// the cross-writer case (a concurrent boot reconciliation or HTTP rebuild
// racing the live projector on the same row).
const (
	casRetryBaseDelay = 4 * time.Millisecond
	casRetryMaxDelay  = 64 * time.Millisecond
)

// defaultCASRetryBackoff waits a bounded exponential delay with up to +25%
// jitter before a genuine compare-and-set retry. It never increases the
// caller's attempt bound on its own; it only paces the attempts that already
// exist so a competing writer has a chance to finish first.
func defaultCASRetryBackoff(ctx context.Context, attempt int) error {
	delay := casRetryBaseDelay << attempt
	if delay <= 0 || delay > casRetryMaxDelay {
		delay = casRetryMaxDelay
	}
	delay += casRetryJitter(delay)
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// casRetryJitter returns a random offset in [0, base/4] so concurrent
// retriers spread out instead of colliding again on the same tick.
func casRetryJitter(base time.Duration) time.Duration {
	quarter := int64(base / 4)
	if quarter <= 0 {
		return 0
	}
	return time.Duration(rand.Int63n(quarter + 1)) //nolint:gosec
}

// waitForCASRetry backs off before a genuine compare-and-set retry. Callers
// pass the zero-based index of the retry about to be attempted (0 for the
// wait before the second overall attempt).
func (p *Projector) waitForCASRetry(ctx context.Context, attempt int) error {
	backoff := p.retryBackoff
	if backoff == nil {
		backoff = defaultCASRetryBackoff
	}
	return backoff(ctx, attempt)
}

// Start subscribes only to source occurrences that can affect a summary.
// In particular, it does not subscribe to agent.stream, shell, process,
// model, MCP, or per-message streaming subjects.
func (p *Projector) Start(ctx context.Context) error {
	if p == nil || p.eventBus == nil {
		return nil
	}
	patterns := []string{
		events.TaskCreated,
		events.TaskUpdated,
		events.TaskStateChanged,
		events.TaskSessionStateChanged,
		events.SessionRemoved,
		events.TaskSessionActivityChanged,
		events.TaskSessionErrorChanged,
		events.MessageAdded,
		events.MessageUpdated,
		events.MessageDeleted,
		events.TurnStarted,
		events.TurnCompleted,
		events.ClarificationAnswered,
		events.ClarificationPrimaryAnswered,
		events.ClarificationCancelled,
		events.ClarificationStaleDismissed,
		events.BuildPermissionRequestWildcardSubject(),
		events.BuildGitEventWildcardSubject(),
		events.GitHubTaskPRUpdated,
		events.GitHubTaskPRDeleted,
		events.GitHubTaskCIOptionsUpdated,
		events.WorkflowCompletionUpdated,
		events.MessageQueueStatusChanged,
		events.TaskSessionReadCursorChanged,
	}
	for _, pattern := range patterns {
		sub, err := p.eventBus.Subscribe(pattern, p.HandleEvent)
		if err != nil {
			p.Close()
			return fmt.Errorf("subscribe task status summary source %q: %w", pattern, err)
		}
		p.subs = append(p.subs, sub)
	}
	go func() {
		<-ctx.Done()
		p.Close()
	}()
	return nil
}

func (p *Projector) Close() {
	if p == nil {
		return
	}
	p.cancelUnreadFlushes()
	p.mu.Lock()
	subs := p.subs
	p.subs = nil
	p.mu.Unlock()
	for _, sub := range subs {
		if sub != nil && sub.IsValid() {
			_ = sub.Unsubscribe()
		}
	}
}

// HandleEvent is exported for focused tests and for callers that already
// multiplex event-bus subscriptions. Start normally installs it directly.
func (p *Projector) HandleEvent(ctx context.Context, event *bus.Event) error {
	err := p.handleEvent(ctx, event)
	if err != nil {
		recordHandlerFailure()
	}
	return err
}

func (p *Projector) handleEvent(ctx context.Context, event *bus.Event) error {
	if event == nil {
		return nil
	}
	data, err := eventDataMap(event.Data)
	if err != nil {
		return err
	}
	taskID := stringField(data, "task_id")
	if taskID == "" {
		return nil
	}

	unlockTask := p.lockTask(taskID)
	defer unlockTask()

	state, err := p.ensureState(ctx, taskID)
	if err != nil {
		if event.Type == events.MessageQueueStatusChanged && isMissingTaskLookupErr(err) {
			p.dropProjectionState(taskID)
			p.logger.Debug("skipping queue status projection for missing task",
				zap.String("task_id", taskID),
				zap.Error(err))
			return nil
		}
		return err
	}
	if workspaceID := stringField(data, "workspace_id"); workspaceID != "" {
		state.workspaceID = workspaceID
	}
	if state.workspaceID == "" && p.resolveWorkspace != nil {
		state.workspaceID, err = p.resolveWorkspace(ctx, taskID)
		if err != nil {
			// Lifecycle purge publishes queue-status after DeleteTask commits.
			// Only skip verified not-found; transient resolve errors must surface.
			if event.Type == events.MessageQueueStatusChanged && isMissingTaskLookupErr(err) {
				p.dropProjectionState(taskID)
				p.logger.Debug("skipping queue status projection for missing task",
					zap.String("task_id", taskID),
					zap.Error(err))
				return nil
			}
			return fmt.Errorf("resolve task workspace %q: %w", taskID, err)
		}
	}
	if state.workspaceID == "" {
		if event.Type == events.MessageQueueStatusChanged {
			// ensureState may have inserted a placeholder; drop it so deleted
			// tasks do not retain projectionState for the process lifetime.
			p.dropProjectionState(taskID)
			p.logger.Debug("skipping queue status projection without workspace",
				zap.String("task_id", taskID))
			return nil
		}
		return fmt.Errorf("task status summary %q has no workspace", taskID)
	}
	pullRequestChanged := false
	if (event.Type == events.GitHubTaskCIOptionsUpdated || event.Type == events.GitHubTaskPRDeleted) && p.loadPullRequests != nil {
		before := derivePullRequestSummary(state)
		if err := p.restorePullRequestObservations(ctx, taskID, state); err != nil {
			return err
		}
		after := derivePullRequestSummary(state)
		pullRequestChanged = !equalPullRequestSummary(before, after)
		if event.Type == events.GitHubTaskPRDeleted && state.current != nil {
			pullRequestChanged = pullRequestChanged ||
				!equalPullRequestSummary(state.current.PullRequest, after)
		}
	}
	taskErrorChanged := false
	if p.loadTaskLaunchError != nil && isTaskErrorRefreshEvent(event.Type) {
		taskErrorChanged, err = p.refreshTaskLaunchError(ctx, taskID, state)
		if err != nil {
			return err
		}
	}
	turnErrorChanged := false
	if p.loadTaskTurnError != nil && isTaskErrorRefreshEvent(event.Type) {
		turnErrorChanged, err = p.refreshTaskTurnError(ctx, taskID, state)
		if err != nil {
			return err
		}
	}
	launchQueueChanged := false
	if p.loadLaunchQueue != nil && (!state.launchQueueObserved || isLaunchQueueRefreshEvent(event.Type)) {
		nextQueue, loadErr := p.loadLaunchQueue(ctx, taskID)
		if loadErr != nil {
			if event.Type == events.MessageQueueStatusChanged && isMissingTaskLookupErr(loadErr) {
				p.dropProjectionState(taskID)
				p.logger.Debug("skipping queue status projection for missing task",
					zap.String("task_id", taskID),
					zap.Error(loadErr))
				return nil
			}
			return fmt.Errorf("load launch queue for task status summary %q: %w", taskID, loadErr)
		}
		launchQueueChanged = state.current == nil || !state.launchQueueObserved ||
			!equalLaunchQueue(state.launchQueue, nextQueue) || !equalLaunchQueue(state.current.LaunchQueue, nextQueue)
		state.launchQueue = cloneLaunchQueue(nextQueue)
		state.launchQueueObserved = true
	}
	completionGateChanged := false
	if p.loadCompletionGate != nil && isCompletionGateRefreshEvent(event.Type) {
		nextGate, loadErr := p.loadCompletionGate(ctx, taskID)
		if loadErr != nil {
			return fmt.Errorf("load completion gate for task status summary %q: %w", taskID, loadErr)
		}
		completionGateChanged = state.current == nil || !state.completionGateObserved || !equalCompletionGate(state.completionGate, nextGate)
		state.completionGate = cloneCompletionGate(nextGate)
		state.completionGateObserved = true
	}
	workflowCompletionChanged := false
	if p.loadWorkflowCompletion != nil &&
		(!state.workflowCompletionObserved || isWorkflowCompletionRefreshEvent(event.Type)) {
		nextCompletion, loadErr := p.loadWorkflowCompletion(ctx, taskID)
		if loadErr != nil {
			return fmt.Errorf("load workflow completion status for task %q: %w", taskID, loadErr)
		}
		workflowCompletionChanged = state.current == nil || !state.workflowCompletionObserved ||
			!equalWorkflowCompletion(state.workflowCompletion, nextCompletion) ||
			!equalWorkflowCompletion(state.current.WorkflowCompletion, nextCompletion)
		state.workflowCompletion = cloneWorkflowCompletion(nextCompletion)
		state.workflowCompletionObserved = true
	}
	quotaWaitChanged := false
	if p.loadQuotaWait != nil &&
		(!state.quotaWaitObserved || isQuotaWaitRefreshEvent(event.Type)) {
		nextWait, loadErr := p.loadQuotaWait(ctx, taskID)
		if loadErr != nil {
			p.logger.Warn("failed to refresh task quota wait",
				zap.String("task_id", taskID),
				zap.Error(loadErr))
		} else {
			// Compare with the persisted summary too: a restored observation can
			// already match the new read while the stored row still differs.
			quotaWaitChanged = state.current == nil || !state.quotaWaitObserved ||
				!equalQuotaWait(state.quotaWait, nextWait) || !equalQuotaWait(state.current.QuotaWait, nextWait)
			state.quotaWait = cloneQuotaWait(nextWait)
			state.quotaWaitObserved = true
		}
	}

	if event.Type == events.MessageQueueStatusChanged {
		activityChanged := applyTaskActivityEventLocked(state, event.Type, data)
		pendingChanged := false
		if p.loadPendingActions != nil && !state.pendingObserved {
			var refreshErr error
			pendingChanged, refreshErr = p.refreshPendingLocked(ctx, taskID, state)
			if refreshErr != nil {
				return refreshErr
			}
		}
		return p.applyQueueStatusEvent(ctx, state, taskID, pendingChanged || activityChanged || taskErrorChanged || turnErrorChanged || launchQueueChanged || completionGateChanged || workflowCompletionChanged || quotaWaitChanged, event.Type, data)
	}
	p.refreshUnreadBeforeEventLocked(ctx, taskID, state, event.Type, data)
	p.refreshLatestMessagesBeforeEventLocked(ctx, taskID, state, event.Type, data)
	refreshPending := p.loadPendingActions != nil &&
		(!state.pendingObserved || isPendingSensitiveEvent(event.Type, data))
	if refreshPending {
		pendingChanged, refreshErr := p.refreshPendingLocked(ctx, taskID, state)
		if refreshErr != nil {
			return refreshErr
		}
		changed := p.applySourceEventLocked(state, event.Type, data) || pendingChanged || taskErrorChanged || turnErrorChanged || pullRequestChanged || launchQueueChanged || completionGateChanged || workflowCompletionChanged || quotaWaitChanged || heldFieldsDifferFromCurrent(state)
		if changed && p.holdDeferrableChangeLocked(taskID, state) {
			return nil
		}
		return p.persistPendingRefreshLocked(ctx, taskID, state, changed, event.Type, data)
	}

	changed := p.applySourceEventLocked(state, event.Type, data) || taskErrorChanged || turnErrorChanged || pullRequestChanged || launchQueueChanged || completionGateChanged || workflowCompletionChanged || quotaWaitChanged || heldFieldsDifferFromCurrent(state)
	if !changed || p.holdDeferrableChangeLocked(taskID, state) {
		return nil
	}
	return p.persistPendingRefreshLocked(ctx, taskID, state, true, event.Type, data)
}

const maxPendingPersistAttempts = 3

func (p *Projector) persistPendingRefreshLocked(
	ctx context.Context,
	taskID string,
	state *projectionState,
	changed bool,
	eventType string,
	eventData map[string]interface{},
) error {
	if !changed {
		return nil
	}
	for attempt := 0; attempt < maxPendingPersistAttempts; attempt++ {
		accepted, err := p.persistAndPublishLocked(ctx, taskID, state)
		if err != nil {
			return err
		}
		if accepted {
			return nil
		}
		// The rejected writer reloaded the winning summary into state.current.
		// Rebase every derived source before replaying this event; otherwise stale
		// observation maps can overwrite unrelated fields from the winner.
		if err := p.rebaseProjectionStateFromCurrent(ctx, taskID, state); err != nil {
			return err
		}
		if p.loadPendingActions != nil {
			if _, err := p.refreshPendingLocked(ctx, taskID, state); err != nil {
				return err
			}
		}
		if eventType != "" {
			p.applySourceEventLocked(state, eventType, eventData)
		}
		if attempt < maxPendingPersistAttempts-1 {
			recordCASRetry()
			if err := p.waitForCASRetry(ctx, attempt); err != nil {
				return fmt.Errorf("wait before CAS retry refreshing pending task status %q: %w", taskID, err)
			}
		}
	}
	recordCASExhaustion()
	p.logger.Warn("exhausted CAS retries refreshing pending task status",
		zap.String("task_id", taskID),
		zap.Int("attempts", maxPendingPersistAttempts))
	return fmt.Errorf(
		"exhausted CAS retries refreshing pending task status for task %s after %d attempts",
		taskID,
		maxPendingPersistAttempts,
	)
}

// maxQueueCountPersistAttempts bounds the retry loop when a competing writer
// keeps winning the compare-and-set. Each attempt re-reads the stored summary
// (which persistAndPublishLocked syncs into state on rejection) and re-queries
// the authoritative count, so a rejection can never suppress the update by
// leaving state.queuedCount ahead of the persisted value.
const maxQueueCountPersistAttempts = 3

// applyQueueStatusEvent refreshes the task's queued prompt count from the
// authoritative queue store. The event payload's per-session count is not
// reused: the badge is per-task across all sessions, and the queue may have
// changed between the status snapshot and this projection.
func (p *Projector) applyQueueStatusEvent(
	ctx context.Context,
	state *projectionState,
	taskID string,
	sourceChanged bool,
	eventType string,
	eventData map[string]interface{},
) error {
	for attempt := 0; attempt < maxQueueCountPersistAttempts; attempt++ {
		count, err := p.loadQueueCount(ctx, taskID, state)
		if err != nil {
			if persistErr := p.persistQueueSourceOnCountError(ctx, taskID, state, sourceChanged); persistErr != nil {
				return persistErr
			}
			return err
		}
		if !sourceChanged && count == state.queuedCount {
			return nil
		}
		accepted, err := p.persistQueueStatus(ctx, taskID, state, count)
		if err != nil {
			return err
		}
		if accepted {
			return nil
		}
		if err := p.rebaseQueueStatusEvent(ctx, taskID, state, eventType, eventData); err != nil {
			return err
		}
		sourceChanged = true
		if attempt < maxQueueCountPersistAttempts-1 {
			recordCASRetry()
			if err := p.waitForCASRetry(ctx, attempt); err != nil {
				return fmt.Errorf("wait before CAS retry updating queued prompt count %q: %w", taskID, err)
			}
		}
	}
	recordCASExhaustion()
	// The count self-corrects on the next queue event or list load, but a
	// sustained contention run is worth surfacing so a repeated rejector is not
	// silently starved.
	p.logger.Warn("exhausted CAS retries updating queued prompt count",
		zap.String("task_id", taskID),
		zap.Int("attempts", maxQueueCountPersistAttempts))
	return nil
}

func (p *Projector) loadQueueCount(ctx context.Context, taskID string, state *projectionState) (int, error) {
	if p.countQueuedPrompts == nil {
		return state.queuedCount, nil
	}
	count, err := p.countQueuedPrompts(ctx, taskID)
	if err != nil {
		return 0, fmt.Errorf("count queued prompts for task %q: %w", taskID, err)
	}
	return count, nil
}

func (p *Projector) persistQueueSourceOnCountError(
	ctx context.Context,
	taskID string,
	state *projectionState,
	sourceChanged bool,
) error {
	if !sourceChanged {
		return nil
	}
	_, err := p.persistAndPublishLocked(ctx, taskID, state)
	return err
}

func (p *Projector) persistQueueStatus(ctx context.Context, taskID string, state *projectionState, count int) (bool, error) {
	previousCount := state.queuedCount
	state.queuedCount = count
	accepted, err := p.persistAndPublishLocked(ctx, taskID, state)
	if err == nil {
		return accepted, nil
	}
	// Keep in-memory state aligned with the last persisted value so a later
	// zero-count event can retry instead of short-circuiting.
	state.queuedCount = previousCount
	// Delete cascades the summary row (FK) before the post-commit queue-status
	// event. With warm state the recount hits persist rather than resolveWorkspace.
	// Only suppress a verified gone-task failure; transient DB errors propagate.
	if count == 0 && isGoneTaskPersistErr(err) {
		p.logger.Debug("skipping queue status persist for gone task",
			zap.String("task_id", taskID),
			zap.Error(err))
		return true, nil
	}
	return false, err
}

func (p *Projector) rebaseQueueStatusEvent(
	ctx context.Context,
	taskID string,
	state *projectionState,
	eventType string,
	eventData map[string]interface{},
) error {
	// A competing writer may have changed any summary domain. Rebuild every
	// keyed source before recounting so the queue retry cannot overwrite the
	// winner with stale in-memory observations.
	if err := p.rebaseProjectionStateFromCurrent(ctx, taskID, state); err != nil {
		return err
	}
	if eventType != "" {
		applyTaskActivityEventLocked(state, eventType, eventData)
	}
	if p.loadPendingActions == nil {
		return nil
	}
	_, err := p.refreshPendingLocked(ctx, taskID, state)
	return err
}

func (p *Projector) lockTask(taskID string) func() {
	p.taskLockMu.Lock()
	lock := p.taskLocks[taskID]
	if lock == nil {
		lock = &taskProjectionLock{}
		p.taskLocks[taskID] = lock
	}
	lock.refs++
	p.taskLockMu.Unlock()

	lock.mu.Lock()
	return func() {
		lock.mu.Unlock()
		p.taskLockMu.Lock()
		lock.refs--
		if lock.refs == 0 && p.taskLocks[taskID] == lock {
			delete(p.taskLocks, taskID)
		}
		p.taskLockMu.Unlock()
	}
}

// dropProjectionState removes a task's in-memory projection entry. Call under
// the task lock after a queue-status event proves the task no longer exists.
func (p *Projector) dropProjectionState(taskID string) {
	p.mu.Lock()
	delete(p.state, taskID)
	p.mu.Unlock()
}

func (p *Projector) persistAndPublishLocked(ctx context.Context, taskID string, state *projectionState) (bool, error) {
	next := deriveSummary(state)
	if state.current != nil && state.current.SemanticEqual(next) {
		return true, nil
	}
	if state.revision == ^uint64(0) {
		return false, fmt.Errorf("task status summary %q revision overflow", taskID)
	}
	next.Revision = state.revision + 1
	next.UpdatedAt = p.now().UTC()
	if err := next.Validate(); err != nil {
		return false, fmt.Errorf("validate projected task status summary %q: %w", taskID, err)
	}
	if p.store == nil {
		return false, fmt.Errorf("task status summary store is unavailable")
	}
	accepted, err := p.store.CompareAndUpdateTaskStatusSummary(ctx, &StoredTaskStatusSummary{
		TaskID:      taskID,
		WorkspaceID: state.workspaceID,
		Summary:     next,
	})
	if err != nil {
		return false, fmt.Errorf("persist projected task status summary %q: %w", taskID, err)
	}
	if !accepted {
		rows, loadErr := p.store.LoadTaskStatusSummaries(ctx, []string{taskID})
		if loadErr != nil {
			return false, fmt.Errorf("reload projected task status summary %q: %w", taskID, loadErr)
		}
		if stored := rows[taskID]; stored != nil {
			state.current = cloneSummary(stored)
			state.revision = stored.Revision
			state.queuedCount = stored.QueuedPromptCount
			state.lastActivityAt = maxTimePtr(state.lastActivityAt, stored.LastActivityAt)
		}
		return false, nil
	}
	p.noteUnreadFlip(taskID, state.current, next)
	state.current = cloneSummary(&next)
	state.revision = next.Revision
	if p.eventBus != nil {
		payload := SummaryUpdated{TaskID: taskID, WorkspaceID: state.workspaceID, Summary: next}
		if err := p.eventBus.Publish(ctx, events.TaskStatusSummaryUpdated,
			bus.NewEvent(events.TaskStatusSummaryUpdated, "task-status-summary", payload)); err != nil {
			return false, fmt.Errorf("publish task status summary %q: %w", taskID, err)
		}
	}
	return true, nil
}
