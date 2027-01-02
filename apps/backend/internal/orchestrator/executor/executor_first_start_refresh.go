package executor

import (
	"context"
	"fmt"
	"time"

	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/worktree"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

type firstStartWorktreeManagerProvider interface {
	WorktreeManager() *worktree.Manager
}

type firstStartPreparationStepReporter interface {
	ReportRepositoryPreparationStep(context.Context, agentruntime.PrepareStep)
}

type firstStartEnvironmentSessionReader interface {
	ListTaskSessionsByTaskEnvironment(context.Context, string) ([]*models.TaskSession, error)
}

type firstStartSessionTurnReader interface {
	ListTurnsBySession(context.Context, string) ([]*models.Turn, error)
}

type firstStartSessionLivenessProber interface {
	ProbeAgentRunningForSession(context.Context, string) (bool, error)
}

// refreshFirstStartWorktrees advances the Kandev-created worktrees in a ready,
// task-owned host Worktree environment before an initial prompt is delivered.
// Resume and reused environments with any recorded turns or running agents are
// deliberately left unchanged.
func (e *Executor) refreshFirstStartWorktrees(
	ctx context.Context,
	task *v1.Task,
	launchSession *models.TaskSession,
	initialTurnID string,
	env *models.TaskEnvironment,
	allRepos []*repoInfo,
) error {
	if !firstStartRefreshLaunchEligible(e, task, launchSession, env) {
		return nil
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	managerProvider, ok := e.agentManager.(firstStartWorktreeManagerProvider)
	if !ok || managerProvider.WorktreeManager() == nil {
		return nil
	}
	if !e.firstStartEnvironmentUnused(ctx, env.ID, launchSession, initialTurnID) {
		return ctx.Err()
	}
	rows, err := e.firstStartRefreshEnvironmentRepos(ctx, task.ID, env.ID)
	if err != nil || len(rows) == 0 {
		return err
	}

	plans := buildRepoBranchPlans(allRepos)
	for _, row := range rows {
		if !firstStartRefreshEnvironmentRepoRowEligible(row) {
			continue
		}
		info := firstStartRepoInfoForEnvironmentRow(row, allRepos, plans)
		if !firstStartRepoInfoEligible(info) {
			continue
		}
		if err := e.refreshFirstStartWorktreeRow(
			ctx, task.ID, env.ID, launchSession, initialTurnID, managerProvider.WorktreeManager(), info, row,
		); err != nil {
			return err
		}
	}
	return nil
}

func firstStartRefreshLaunchEligible(
	e *Executor,
	task *v1.Task,
	launchSession *models.TaskSession,
	env *models.TaskEnvironment,
) bool {
	if e == nil || task == nil || launchSession == nil || env == nil || e.repo == nil ||
		env.ID == "" || env.TaskID != task.ID || env.Status != models.TaskEnvironmentStatusReady {
		return false
	}
	executorType, ok := env.EffectiveExecutorType()
	return ok && executorType == models.ExecutorTypeWorktree
}

func (e *Executor) firstStartRefreshEnvironmentRepos(
	ctx context.Context,
	taskID, environmentID string,
) ([]*models.TaskEnvironmentRepo, error) {
	currentEnv, err := e.repo.GetTaskEnvironment(ctx, environmentID)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil || currentEnv == nil || currentEnv.ID != environmentID || currentEnv.TaskID != taskID ||
		currentEnv.Status != models.TaskEnvironmentStatusReady {
		return nil, nil
	}
	rows, err := e.repo.ListTaskEnvironmentRepos(ctx, environmentID)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		return nil, nil
	}
	return rows, nil
}

func firstStartRefreshEnvironmentRepoRowEligible(row *models.TaskEnvironmentRepo) bool {
	return row != nil && row.Status == models.TaskEnvironmentRepoStatusActive &&
		row.WorktreeID != "" && row.WorktreeOrigin == models.WorktreeOriginKandev
}

func (e *Executor) refreshFirstStartWorktreeRow(
	ctx context.Context,
	taskID, environmentID string,
	launchSession *models.TaskSession,
	initialTurnID string,
	manager *worktree.Manager,
	info *repoInfo,
	row *models.TaskEnvironmentRepo,
) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	stepName := firstStartRefreshStepName(info, row)
	stepStartedAt := time.Now().UTC()
	progressSeen := false
	managerResult, refreshErr := manager.RefreshWorktreeForFirstStart(
		ctx,
		worktree.FirstStartRefreshRequest{
			TaskID: taskID, TaskEnvironmentID: environmentID, RepositoryID: row.RepositoryID,
			RepositoryPath: info.RepositoryPath, WorktreeID: row.WorktreeID,
			WorktreeOrigin: row.WorktreeOrigin, BaseBranch: info.BaseBranch,
			PullBeforeWorktree: info.PullBeforeWorktree,
			CanRefresh: func(refreshCtx context.Context) bool {
				return e.firstStartEnvironmentUnused(refreshCtx, environmentID, launchSession, initialTurnID)
			},
			OnSyncProgress: func(event worktree.SyncProgressEvent) {
				progressSeen = true
				e.reportFirstStartRefreshStep(ctx, agentruntime.PrepareStep{
					Name: stepName, Kind: agentruntime.PrepareStepKindWorktreeBaseRefresh,
					Status: firstStartPrepareStatus(event.Status), Output: event.Output,
					Warning: event.Warning, WarningDetail: event.WarningDetail,
					StartedAt: &stepStartedAt,
				})
			},
		},
	)
	if refreshErr != nil {
		if progressSeen {
			ended := time.Now().UTC()
			e.reportFirstStartRefreshStep(ctx, agentruntime.PrepareStep{
				Name: stepName, Kind: agentruntime.PrepareStepKindWorktreeBaseRefresh,
				Status: agentruntime.PrepareStepFailed, Error: refreshErr.Error(),
				StartedAt: &stepStartedAt, EndedAt: &ended,
			})
		}
		return refreshErr
	}
	if !progressSeen {
		return nil
	}
	ended := time.Now().UTC()
	step := firstStartRefreshResultStep(stepName, managerResult, stepStartedAt, ended)
	e.reportFirstStartRefreshStep(ctx, step)
	return nil
}

func firstStartRefreshResultStep(
	stepName string,
	managerResult worktree.FirstStartRefreshResult,
	startedAt, endedAt time.Time,
) agentruntime.PrepareStep {
	step := agentruntime.PrepareStep{
		Name: stepName, Kind: agentruntime.PrepareStepKindWorktreeBaseRefresh,
		Status: agentruntime.PrepareStepCompleted, StartedAt: &startedAt, EndedAt: &endedAt,
		Warning: managerResult.Warning, WarningDetail: managerResult.WarningDetail,
	}
	switch {
	case !managerResult.Eligible:
		step.Status = agentruntime.PrepareStepSkipped
		step.Output = "The worktree changed eligibility while its base was being checked."
	case managerResult.Warning != "":
		step.Output = managerResult.Warning
	case managerResult.CommitsAhead > 0:
		step.Output = fmt.Sprintf("Advanced the worktree by %d commit(s).", managerResult.CommitsAhead)
	default:
		step.Output = "The worktree already matches the refreshed base."
	}
	return step
}

func (e *Executor) firstStartEnvironmentUnused(
	ctx context.Context,
	environmentID string,
	launchSession *models.TaskSession,
	initialTurnID string,
) bool {
	sessionReader, ok := e.repo.(firstStartEnvironmentSessionReader)
	turnReader, turnReaderOK := e.repo.(firstStartSessionTurnReader)
	if !ok || !turnReaderOK || e.agentManager == nil || environmentID == "" {
		return false
	}
	sessions, err := sessionReader.ListTaskSessionsByTaskEnvironment(ctx, environmentID)
	if err != nil || ctx.Err() != nil {
		return false
	}
	checkSessions, ok := firstStartSessionsToCheck(sessions, launchSession)
	if !ok {
		return false
	}
	for _, session := range checkSessions {
		allowedTurnID := ""
		if launchSession != nil && session.ID == launchSession.ID {
			allowedTurnID = initialTurnID
		}
		if !e.firstStartSessionUnused(ctx, turnReader, session.ID, allowedTurnID) {
			return false
		}
	}
	return true
}

func firstStartSessionsToCheck(
	sessions []*models.TaskSession,
	launchSession *models.TaskSession,
) ([]*models.TaskSession, bool) {
	seen := make(map[string]struct{}, len(sessions)+1)
	checkSessions := make([]*models.TaskSession, 0, len(sessions)+1)
	for _, session := range sessions {
		if session == nil || session.ID == "" {
			return nil, false
		}
		if _, ok := seen[session.ID]; ok {
			continue
		}
		seen[session.ID] = struct{}{}
		checkSessions = append(checkSessions, session)
	}
	if launchSession != nil && launchSession.ID != "" {
		if _, ok := seen[launchSession.ID]; !ok {
			checkSessions = append(checkSessions, launchSession)
		}
	}
	return checkSessions, true
}

func (e *Executor) firstStartSessionUnused(
	ctx context.Context,
	turnReader firstStartSessionTurnReader,
	sessionID string,
	allowedTurnID string,
) bool {
	turns, err := turnReader.ListTurnsBySession(ctx, sessionID)
	if err != nil || ctx.Err() != nil {
		return false
	}
	for _, turn := range turns {
		if turn == nil || turn.ID == "" || turn.ID != allowedTurnID {
			return false
		}
	}
	prober, ok := e.agentManager.(firstStartSessionLivenessProber)
	if !ok {
		return false
	}
	running, err := prober.ProbeAgentRunningForSession(ctx, sessionID)
	return err == nil && !running && ctx.Err() == nil
}

func firstStartRepoInfoForEnvironmentRow(
	row *models.TaskEnvironmentRepo,
	allRepos []*repoInfo,
	plans map[*repoInfo]repoBranchPlan,
) *repoInfo {
	if row == nil {
		return nil
	}
	var match *repoInfo
	for _, info := range allRepos {
		if info == nil || info.RepositoryID != row.RepositoryID {
			continue
		}
		plan, ok := plans[info]
		if !ok || (row.BranchSlug != "" && row.BranchSlug != plan.identitySlug) {
			continue
		}
		if match != nil {
			return nil
		}
		match = info
	}
	return match
}

func firstStartRepoInfoEligible(info *repoInfo) bool {
	return info != nil && info.PullBeforeWorktree && info.RepositoryPath != "" && info.BaseBranch != "" &&
		info.CheckoutBranch == "" && info.PRNumber == 0 && info.ComparisonTarget == nil &&
		info.QualifiedPRBase == nil && info.RemoteContribution == nil
}

func firstStartRefreshStepName(info *repoInfo, row *models.TaskEnvironmentRepo) string {
	name := "Refresh worktree base"
	if info != nil && info.Repository != nil && info.Repository.Name != "" {
		name += " (" + info.Repository.Name + ")"
	} else if row != nil && row.RepositoryID != "" {
		name += " (" + row.RepositoryID + ")"
	}
	if row != nil && row.BranchSlug != "" {
		name += " [" + row.BranchSlug + "]"
	}
	return name
}

func firstStartPrepareStatus(status worktree.SyncProgressStatus) agentruntime.PrepareStepStatus {
	switch status {
	case worktree.SyncProgressRunning:
		return agentruntime.PrepareStepRunning
	case worktree.SyncProgressFailed:
		// A failed refresh is non-fatal and is presented as a completed step
		// with a warning once the manager returns its best-effort outcome.
		return agentruntime.PrepareStepCompleted
	default:
		return agentruntime.PrepareStepCompleted
	}
}

func (e *Executor) reportFirstStartRefreshStep(ctx context.Context, step agentruntime.PrepareStep) {
	if reporter, ok := e.agentManager.(firstStartPreparationStepReporter); ok {
		reporter.ReportRepositoryPreparationStep(ctx, step)
	}
}
