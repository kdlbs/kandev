package gitlab

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/integrations/healthpoll"
)

const (
	defaultMRPollInterval     = 1 * time.Minute
	defaultReviewPollInterval = 5 * time.Minute
	defaultIssuePollInterval  = 5 * time.Minute
)

// Poller runs background loops for MR monitoring + review/issue queue checking.
type Poller struct {
	service       *Service
	eventBus      bus.EventBus
	logger        *logger.Logger
	auth          *healthpoll.Poller
	subscribedMRs SubscribedMRProvider

	mu      sync.Mutex
	cancel  context.CancelFunc
	wg      sync.WaitGroup
	started bool
}

// NewPoller creates a new background poller.
func NewPoller(svc *Service, eventBus bus.EventBus, log *logger.Logger) *Poller {
	if svc == nil {
		return nil
	}
	return &Poller{
		service: svc, eventBus: eventBus, logger: log,
		auth: healthpoll.New("gitlab", gitLabHealthProber{service: svc}, log),
	}
}

func (p *Poller) SetSubscribedMRProvider(provider SubscribedMRProvider) {
	if p == nil {
		return
	}
	p.mu.Lock()
	p.subscribedMRs = provider
	p.mu.Unlock()
}

// Start kicks off the polling loops. Repeated Start calls are no-ops.
// Safe to call concurrently with Stop.
func (p *Poller) Start(ctx context.Context) {
	if p == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.started {
		return
	}
	p.started = true
	ctx, p.cancel = context.WithCancel(ctx)
	p.auth.Start(ctx)

	p.wg.Add(3)
	go p.mrMonitorLoop(ctx)
	go p.reviewWatchLoop(ctx)
	go p.issueWatchLoop(ctx)
}

// Stop cancels all loops and waits for them to drain. Safe to call
// concurrently with Start.
func (p *Poller) Stop() {
	if p == nil {
		return
	}
	p.mu.Lock()
	if !p.started || p.cancel == nil {
		p.mu.Unlock()
		return
	}
	cancel := p.cancel
	p.mu.Unlock()
	cancel()
	p.auth.Stop()
	p.wg.Wait()
	p.mu.Lock()
	p.started = false
	p.mu.Unlock()
}

type gitLabHealthProber struct {
	service *Service
}

func (p gitLabHealthProber) HasConfig(ctx context.Context) (bool, error) {
	p.service.mu.RLock()
	store := p.service.store
	p.service.mu.RUnlock()
	if store == nil {
		return false, nil
	}
	ids, err := store.ListConfigWorkspaceIDs(ctx)
	return len(ids) > 0, err
}

func (p gitLabHealthProber) RecordAuthHealth(ctx context.Context) {
	p.service.RecordWorkspaceAuthHealth(ctx)
}

// --- MR watcher loop ---

func (p *Poller) mrMonitorLoop(ctx context.Context) {
	defer p.wg.Done()
	ticker := time.NewTicker(defaultMRPollInterval)
	defer ticker.Stop()

	// Initial run.
	p.runMRMonitor(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			p.runMRMonitor(ctx)
		}
	}
}

func (p *Poller) runMRMonitor(ctx context.Context) {
	watches, err := p.service.ListActiveMRWatches(ctx)
	if err != nil {
		// Log and fall through to the independent lifecycle sync pass below —
		// a failure listing legacy watches must not also stop lifecycle
		// notifications for every subscribed task.
		p.logger.Warn("gitlab poller: list MR watches", zap.Error(err))
		watches = nil
	}
	for _, w := range watches {
		if ctx.Err() != nil {
			return
		}
		if _, _, err := p.service.CheckMRWatch(ctx, w); err != nil {
			p.logger.Debug("gitlab poller: check MR watch",
				zap.String("watch_id", w.ID), zap.Error(err))
		}
	}
	p.runMRLifecycleSync(ctx)
}

// runMRLifecycleSync re-syncs every linked MR whose task has at least one
// lifecycle notification, auto-fix, or auto-merge switch enabled, and
// publishes gitlab.task_mr.updated so the orchestrator's automation
// evaluation pass runs on the fresh state (AC22). A sync failure is recorded
// on the per-MR checkpoint (AC25) rather than aborting the pass — one broken
// MR must not block the rest.
func (p *Poller) runMRLifecycleSync(ctx context.Context) {
	rows, err := p.service.ListAutomationSubscribedTaskMRs(ctx)
	if err != nil {
		p.logger.Warn("gitlab poller: list automation-subscribed task MRs", zap.Error(err))
		rows = nil
	}
	p.mu.Lock()
	provider := p.subscribedMRs
	p.mu.Unlock()
	var targets []SubscribedMRTarget
	if provider != nil {
		targets, err = provider.ListSubscribedMRTargets(ctx)
		if err != nil {
			p.logger.Warn("gitlab poller: list subscription-subscribed task MRs", zap.Error(err))
			targets = nil
		}
	}
	for _, row := range mergeMRLifecycleCandidates(rows, targets) {
		if ctx.Err() != nil {
			return
		}
		p.syncOneLifecycleMR(ctx, row)
	}
}

func mergeMRLifecycleCandidates(rows []*TaskMR, targets []SubscribedMRTarget) []*TaskMR {
	result := make([]*TaskMR, 0, len(rows)+len(targets))
	seen := make(map[string]struct{}, len(rows)+len(targets))
	add := func(row *TaskMR) {
		if row == nil || row.TaskID == "" || row.ProjectPath == "" || row.MRIID < 1 {
			return
		}
		key := strings.ToLower(strings.Join([]string{
			row.TaskID, row.RepositoryID, row.Host, row.ProjectPath, fmt.Sprint(row.MRIID),
		}, "\x00"))
		if _, ok := seen[key]; ok {
			return
		}
		seen[key] = struct{}{}
		result = append(result, row)
	}
	for _, row := range rows {
		add(row)
	}
	for _, target := range targets {
		add(&TaskMR{
			TaskID: target.TaskID, RepositoryID: target.RepositoryID, Host: target.GitLabHost,
			ProjectPath: target.ProjectPath, MRIID: target.MRIID,
		})
	}
	return result
}

func (p *Poller) syncOneLifecycleMR(ctx context.Context, row *TaskMR) {
	result, err := p.service.syncTaskMRStrictWithObservation(
		ctx, row.TaskID, row.RepositoryID, row.ProjectPath, row.MRIID, row.Host,
	)
	if err != nil {
		p.logger.Debug("gitlab poller: MR lifecycle sync failed",
			zap.String("task_id", row.TaskID), zap.String("project", row.ProjectPath),
			zap.Int("iid", row.MRIID), zap.Error(err))
		if recErr := p.service.RecordTaskMRSyncError(
			ctx, row.TaskID, row.RepositoryID, row.ProjectPath, row.MRIID, err.Error(),
		); recErr != nil {
			p.logger.Debug("gitlab poller: record MR lifecycle error failed", zap.Error(recErr))
		}
		return
	}
	if clearErr := p.service.ClearTaskMRSyncError(
		ctx, row.TaskID, row.RepositoryID, row.ProjectPath, row.MRIID,
	); clearErr != nil {
		p.logger.Debug("gitlab poller: clear MR lifecycle error failed", zap.Error(clearErr))
	}
	p.service.publishTaskMRLifecycleSyncEvent(ctx, result.taskMR, result.reviewers, result.reviewersValid)
}

// --- Review watcher loop ---

func (p *Poller) reviewWatchLoop(ctx context.Context) {
	defer p.wg.Done()
	ticker := time.NewTicker(defaultReviewPollInterval)
	defer ticker.Stop()

	p.runReviewWatch(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			p.runReviewWatch(ctx)
		}
	}
}

func (p *Poller) runReviewWatch(ctx context.Context) {
	watches, err := p.service.ListAllReviewWatches(ctx)
	if err != nil {
		p.logger.Warn("gitlab poller: list review watches", zap.Error(err))
		return
	}
	now := time.Now().UTC()
	for _, w := range watches {
		if ctx.Err() != nil {
			return
		}
		if !w.Enabled || !shouldPollWatch(w.LastPolledAt, w.PollIntervalSeconds, now) {
			continue
		}
		newMRs, err := p.service.CheckReviewWatch(ctx, w)
		if err != nil {
			p.logger.Debug("gitlab poller: review watch check",
				zap.String("watch_id", w.ID), zap.Error(err))
			continue
		}
		for _, mr := range newMRs {
			p.service.publishNewReviewMREvent(ctx, w, mr)
		}
	}
}

// --- Issue watcher loop ---

func (p *Poller) issueWatchLoop(ctx context.Context) {
	defer p.wg.Done()
	ticker := time.NewTicker(defaultIssuePollInterval)
	defer ticker.Stop()

	p.runIssueWatch(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			p.runIssueWatch(ctx)
		}
	}
}

func (p *Poller) runIssueWatch(ctx context.Context) {
	watches, err := p.service.ListAllIssueWatches(ctx)
	if err != nil {
		p.logger.Warn("gitlab poller: list issue watches", zap.Error(err))
		return
	}
	now := time.Now().UTC()
	for _, w := range watches {
		if ctx.Err() != nil {
			return
		}
		if !w.Enabled || !shouldPollWatch(w.LastPolledAt, w.PollIntervalSeconds, now) {
			continue
		}
		newIssues, err := p.service.CheckIssueWatch(ctx, w)
		if err != nil {
			p.logger.Debug("gitlab poller: issue watch check",
				zap.String("watch_id", w.ID), zap.Error(err))
			continue
		}
		for _, issue := range newIssues {
			p.service.publishNewIssueEvent(ctx, w, issue)
		}
	}
}

func shouldPollWatch(last *time.Time, intervalSec int, now time.Time) bool {
	if last == nil {
		return true
	}
	if intervalSec <= 0 {
		intervalSec = defaultWatchPollIntervalSec
	}
	return now.Sub(*last) >= time.Duration(intervalSec)*time.Second
}
