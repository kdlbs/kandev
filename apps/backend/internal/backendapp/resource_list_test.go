package backendapp

import (
	"context"
	"errors"
	"testing"

	"github.com/kandev/kandev/internal/auth/authn"
	taskmodels "github.com/kandev/kandev/internal/task/models"
)

type fakeResourceSessions struct {
	sessions     map[string]*taskmodels.TaskSession
	tasks        map[string]*taskmodels.Task
	environments map[string]*taskmodels.TaskEnvironment
}

func (f fakeResourceSessions) GetTaskSession(_ context.Context, id string) (*taskmodels.TaskSession, error) {
	session, ok := f.sessions[id]
	if !ok {
		return nil, errors.New("session missing")
	}
	return session, nil
}

func (f fakeResourceSessions) GetTask(_ context.Context, id string) (*taskmodels.Task, error) {
	task, ok := f.tasks[id]
	if !ok {
		return nil, errors.New("task missing")
	}
	return task, nil
}

func (f fakeResourceSessions) GetTaskEnvironment(_ context.Context, id string) (*taskmodels.TaskEnvironment, error) {
	environment, ok := f.environments[id]
	if !ok {
		return nil, errors.New("environment missing")
	}
	return environment, nil
}

// @covers AC-PLATFORM-RESOURCES-004.2, AC-PLATFORM-RESOURCES-001.5
func TestResourceSessionListerPagesAccessibleRunningSessions(t *testing.T) {
	store := fakeResourceSessions{
		sessions: map[string]*taskmodels.TaskSession{
			"s1": {
				ID: "s1", TaskID: "t1", Name: "Build", AgentExecutionID: "e1",
				ExecutorSnapshot: map[string]interface{}{"executor_type": "ssh", "executor_profile_name": "SSH build"},
			},
			"s2": {ID: "s2", TaskID: "t2", Name: "Tests", AgentExecutionID: "e2"},
			"s3": {ID: "s3", TaskID: "t3", Name: "Hidden", AgentExecutionID: "e3"},
			"s4": {ID: "s4", TaskID: "t4", Name: "Stopped", AgentExecutionID: "e4"},
		},
		tasks: map[string]*taskmodels.Task{
			"t1": {ID: "t1", Title: "Storage tests"},
			"t2": {ID: "t2", Title: "Run suite"},
			"t3": {ID: "t3", Title: "Private task"},
			"t4": {ID: "t4", Title: "Stopped task"},
		},
	}
	running := func() []string { return []string{"s1", "s2", "s3"} }
	lister := resourceSessionLister{
		runningSessions: running,
		sessions:        store,
		authorize: func(ctx context.Context, sessionID string) error {
			identity, _ := authn.IdentityFromContext(ctx)
			if identity.UserID == "viewer" && sessionID == "s3" {
				return errors.New("denied")
			}
			return nil
		},
	}
	ctx := authn.WithIdentity(context.Background(), authn.Identity{UserID: "viewer", Role: authn.RoleMember})
	page, err := lister.ListResourceSessions(ctx, "", 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Sessions) != 1 || page.Sessions[0].SessionID != "s1" ||
		page.Sessions[0].TaskTitle != "Storage tests" || page.Sessions[0].SessionName != "Build" ||
		page.Sessions[0].ExecutorLabel != "SSH build" || page.Sessions[0].ExecutionID != "e1" ||
		page.NextCursor != "s1" {
		t.Fatalf("first page = %#v, want s1 and next cursor s1", page)
	}
	second, err := lister.ListResourceSessions(ctx, page.NextCursor, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(second.Sessions) != 1 || second.Sessions[0].SessionID != "s2" ||
		second.NextCursor != "" {
		t.Fatalf("second page = %#v, want s2 without more pages", second)
	}
}

type fakeResourceExecutors struct {
	executors map[string]*taskmodels.Executor
}

func (f fakeResourceExecutors) GetExecutor(_ context.Context, id string) (*taskmodels.Executor, error) {
	executor, ok := f.executors[id]
	if !ok {
		return nil, errors.New("executor missing")
	}
	return executor, nil
}

// @covers AC-PLATFORM-RESOURCES-004.2, AC-PLATFORM-RESOURCES-004.3
func TestResourceSessionListerResolvesExecutorNameWithoutRawIDs(t *testing.T) {
	store := fakeResourceSessions{
		sessions: map[string]*taskmodels.TaskSession{
			"s1": {
				ID: "s1", TaskID: "t1", AgentExecutionID: "exec-uuid-1",
				ExecutorID: taskmodels.ExecutorIDWorktree, ExecutionRuntime: "standalone",
				AgentProfileSnapshot: map[string]interface{}{"agent_name": "Claude"},
			},
		},
		tasks: map[string]*taskmodels.Task{
			"t1": {ID: "t1", Title: "Worktree task"},
		},
	}
	lister := resourceSessionLister{
		runningSessions: func() []string { return []string{"s1"} },
		sessions:        store,
		executors: fakeResourceExecutors{executors: map[string]*taskmodels.Executor{
			taskmodels.ExecutorIDWorktree: {
				ID: taskmodels.ExecutorIDWorktree, Name: resourceWorktreeExecutorName, Type: taskmodels.ExecutorTypeWorktree,
			},
		}},
	}
	page, err := lister.ListResourceSessions(context.Background(), "", 50)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Sessions) != 1 {
		t.Fatalf("sessions = %#v, want one", page.Sessions)
	}
	row := page.Sessions[0]
	if row.ExecutorLabel != resourceWorktreeExecutorName || row.ExecutorType != string(taskmodels.ExecutorTypeWorktree) {
		t.Fatalf("executor = %q/%q, want Worktree/worktree", row.ExecutorLabel, row.ExecutorType)
	}
	if row.SessionName != "Claude" {
		t.Fatalf("session name = %q, want agent fallback Claude", row.SessionName)
	}
}

// @covers AC-PLATFORM-RESOURCES-004.2, AC-PLATFORM-RESOURCES-004.3
func TestResourceSessionListerFallsBackToTaskEnvironmentExecutor(t *testing.T) {
	store := fakeResourceSessions{
		sessions: map[string]*taskmodels.TaskSession{
			"s1": {
				ID: "s1", TaskID: "t1", Name: "Build", AgentExecutionID: "exec-uuid-1",
				TaskEnvironmentID: "env-1",
			},
		},
		tasks: map[string]*taskmodels.Task{
			"t1": {ID: "t1", Title: "Environment fallback task"},
		},
		environments: map[string]*taskmodels.TaskEnvironment{
			"env-1": {
				ID: "env-1", TaskID: "t1", ExecutorType: string(taskmodels.ExecutorTypeWorktree),
			},
		},
	}
	lister := resourceSessionLister{
		runningSessions: func() []string { return []string{"s1"} },
		sessions:        store,
		environments:    store,
	}
	page, err := lister.ListResourceSessions(context.Background(), "", 50)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Sessions) != 1 {
		t.Fatalf("sessions = %#v, want one", page.Sessions)
	}
	row := page.Sessions[0]
	if row.ExecutorLabel != resourceWorktreeExecutorName || row.ExecutorType != string(taskmodels.ExecutorTypeWorktree) {
		t.Fatalf("executor = %q/%q, want Worktree/worktree from task environment", row.ExecutorLabel, row.ExecutorType)
	}
}
