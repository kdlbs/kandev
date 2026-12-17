package backendapp

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/kandev/kandev/internal/orchestrator"
	taskservice "github.com/kandev/kandev/internal/task/service"
)

type projectWorkerArchiveAdapter struct {
	handoff      *taskservice.HandoffService
	tasks        *taskservice.Service
	orchestrator *orchestrator.Service
}

func (a projectWorkerArchiveAdapter) ArchiveAgentProjectWorkerLeaf(
	ctx context.Context,
	guard taskservice.ProjectWorkerArchiveGuard,
	preflight func(context.Context) error,
) (*taskservice.CascadeOutcome, error) {
	if a.handoff == nil || a.tasks == nil || a.orchestrator == nil {
		return nil, errors.New("project worker archive fence is unavailable")
	}
	release, err := fenceProjectSessions(ctx, a.tasks, a.orchestrator, guard.TaskID, true)
	if err != nil {
		return nil, err
	}
	defer release()
	return a.handoff.ArchiveAgentProjectWorkerLeaf(ctx, guard, preflight)
}

func (a projectCoordinatorModeSwitcherAdapter) FenceCoordinatorSessions(ctx context.Context, taskID string) (func(), error) {
	return fenceProjectSessions(ctx, a.tasks, a.orchestrator, taskID, false)
}

func fenceProjectSessions(ctx context.Context, tasks *taskservice.Service, svc *orchestrator.Service, taskID string, requireSession bool) (func(), error) {
	if tasks == nil || svc == nil {
		return nil, errors.New("project session control is unavailable")
	}
	releaseTask, admitted := svc.TryAdmitProjectTask(taskID)
	if !admitted {
		return nil, errors.New("project task launch is in progress")
	}
	releaseSessions, err := fenceExistingProjectSessions(ctx, tasks, svc, taskID, requireSession)
	if err != nil {
		releaseTask()
		return nil, err
	}
	return func() {
		releaseSessions()
		releaseTask()
	}, nil
}

func fenceExistingProjectSessions(ctx context.Context, tasks *taskservice.Service, svc *orchestrator.Service, taskID string, requireSession bool) (func(), error) {
	sessions, err := tasks.ListTaskSessions(ctx, taskID)
	if err != nil {
		return nil, fmt.Errorf("list project sessions: %w", err)
	}
	ids := make([]string, 0, len(sessions))
	for _, session := range sessions {
		if session == nil || session.ID == "" {
			return nil, errors.New("project session identity is incomplete")
		}
		ids = append(ids, session.ID)
	}
	if requireSession && len(ids) == 0 {
		return nil, errors.New("worker session inventory is empty")
	}
	slices.Sort(ids)
	var releases []func()
	unlock := func() {
		for i := len(releases) - 1; i >= 0; i-- {
			releases[i]()
		}
	}
	for _, id := range slices.Compact(ids) {
		release, acquired := svc.AcquireSessionLifecycleFenceContext(ctx, id)
		if !acquired {
			unlock()
			return nil, errors.New("project session lifecycle fence unavailable")
		}
		releases = append(releases, release)
	}
	return unlock, nil
}

func (a projectWorkerArchiveAdapter) ArchiveAgentProjectTree(
	ctx context.Context,
	projectID, rootID string,
) (*taskservice.CascadeOutcome, error) {
	return a.handoff.ArchiveAgentProjectTree(ctx, projectID, rootID)
}

func (a projectWorkerArchiveAdapter) UnarchiveAgentProjectTree(
	ctx context.Context,
	projectID, rootID string,
) (*taskservice.CascadeOutcome, error) {
	return a.handoff.UnarchiveAgentProjectTree(ctx, projectID, rootID)
}

func (a projectWorkerArchiveAdapter) DeleteAgentProjectTree(
	ctx context.Context,
	projectID, rootID string,
	options taskservice.DeleteTaskOptions,
) (*taskservice.CascadeOutcome, error) {
	return a.handoff.DeleteAgentProjectTree(ctx, projectID, rootID, options)
}

func (a projectWorkerArchiveAdapter) SetAgentProjectActionAuthorizer(
	check func(context.Context, string, string) error,
) {
	a.handoff.SetAgentProjectActionAuthorizer(check)
}
