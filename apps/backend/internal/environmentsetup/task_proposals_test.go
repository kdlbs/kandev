package environmentsetup

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/kandev/kandev/internal/authz"
	taskmodels "github.com/kandev/kandev/internal/task/models"
)

type ordinaryTaskProposalTasks struct {
	*proposalTestTasks
	environment      *taskmodels.TaskEnvironment
	session          *taskmodels.TaskSession
	profileErr       error
	workspaceAuthErr error
}

func (t *ordinaryTaskProposalTasks) GetTaskSession(context.Context, string) (*taskmodels.TaskSession, error) {
	return t.session, nil
}

func (t *ordinaryTaskProposalTasks) GetTaskEnvironmentByTaskID(context.Context, string) (*taskmodels.TaskEnvironment, error) {
	return t.environment, nil
}

func (t *ordinaryTaskProposalTasks) GetExecutorProfile(context.Context, string) (*taskmodels.ExecutorProfile, error) {
	if t.profileErr != nil {
		return nil, t.profileErr
	}
	return t.profile, nil
}

func (t *ordinaryTaskProposalTasks) AuthorizeTaskWorkspaceScope(context.Context, string, string, authz.Scope) error {
	return t.workspaceAuthErr
}

func TestEnvironmentSetupSessionAuthorizedForOrdinaryRemoteTask(t *testing.T) {
	t.Run("own remote environment", func(t *testing.T) {
		svc, _, taskID, sessionID := ordinaryTaskProposalFixture()
		authorized, err := svc.EnvironmentSetupSessionAuthorized(context.Background(), taskID, sessionID)
		if err != nil || !authorized {
			t.Fatalf("authorized = %v, %v; want true", authorized, err)
		}
	})

	tests := []struct {
		name   string
		change func(*ordinaryTaskProposalTasks)
	}{
		{name: "session belongs to another task", change: func(tasks *ordinaryTaskProposalTasks) {
			tasks.session.TaskID = "other-task"
		}},
		{name: "session profile differs from task environment", change: func(tasks *ordinaryTaskProposalTasks) {
			tasks.session.ExecutorProfileID = "other-profile"
		}},
		{name: "no task-owned environment", change: func(tasks *ordinaryTaskProposalTasks) {
			tasks.environment = nil
		}},
		{name: "local environment", change: func(tasks *ordinaryTaskProposalTasks) {
			tasks.environment.ExecutorType = string(taskmodels.ExecutorTypeLocal)
		}},
		{name: "passthrough session", change: func(tasks *ordinaryTaskProposalTasks) {
			tasks.session.IsPassthrough = true
		}},
		{name: "profile access denied", change: func(tasks *ordinaryTaskProposalTasks) {
			tasks.profileErr = errors.New("profile access denied")
		}},
		{name: "workspace access denied", change: func(tasks *ordinaryTaskProposalTasks) {
			tasks.workspaceAuthErr = errors.New("workspace access denied")
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			svc, tasks, taskID, sessionID := ordinaryTaskProposalFixture()
			test.change(tasks)
			authorized, err := svc.EnvironmentSetupSessionAuthorized(context.Background(), taskID, sessionID)
			if err != nil || authorized {
				t.Fatalf("authorized = %v, %v; want false", authorized, err)
			}
		})
	}

	for _, task := range []*taskmodels.Task{
		{IsEphemeral: true},
		{IsFromOffice: true},
		{Origin: taskmodels.TaskOriginAutomationRun},
		{AgentProjectID: "project"},
	} {
		t.Run("ineligible task surface", func(t *testing.T) {
			svc, tasks, taskID, sessionID := ordinaryTaskProposalFixture()
			*tasks.task = *task
			tasks.task.ID = taskID
			tasks.task.WorkspaceID = "workspace-1"
			authorized, err := svc.EnvironmentSetupSessionAuthorized(context.Background(), taskID, sessionID)
			if err != nil || authorized {
				t.Fatalf("authorized = %v, %v; want false", authorized, err)
			}
		})
	}
}

func TestEnvironmentSetupLaunchAuthorizationUsesSelectedProfileBeforeEnvironmentPersists(t *testing.T) {
	svc, tasks, taskID, sessionID := ordinaryTaskProposalFixture()
	tasks.environment = nil
	launchAuthorizer, ok := any(svc).(interface {
		EnvironmentSetupLaunchSessionAuthorized(context.Context, string, *taskmodels.TaskSession) (bool, error)
	})
	if !ok {
		t.Fatal("environment setup service has no launch-only authorization")
	}
	authorized, err := launchAuthorizer.EnvironmentSetupLaunchSessionAuthorized(context.Background(), taskID, tasks.session)
	if err != nil || !authorized {
		t.Fatalf("launch authorization = %v, %v; want true", authorized, err)
	}
	if authorized, err := svc.EnvironmentSetupSessionAuthorized(context.Background(), taskID, sessionID); err != nil || authorized {
		t.Fatalf("call-time authorization without persisted environment = %v, %v; want false", authorized, err)
	}

	tasks.executor.Type = taskmodels.ExecutorTypeLocal
	if authorized, err := launchAuthorizer.EnvironmentSetupLaunchSessionAuthorized(context.Background(), taskID, tasks.session); err != nil || authorized {
		t.Fatalf("local launch authorization = %v, %v; want false", authorized, err)
	}
}

func TestEnvironmentSetupLaunchAuthorizationAllowsOwnCreatingEnvironmentReservation(t *testing.T) {
	svc, tasks, taskID, _ := ordinaryTaskProposalFixture()
	const environmentID = "environment-creating"
	tasks.environment = &taskmodels.TaskEnvironment{
		ID: environmentID, TaskID: taskID, ExecutorProfileID: tasks.session.ExecutorProfileID,
		ExecutorID: "remote-executor", ExecutorType: string(taskmodels.ExecutorTypeSprites),
		Status: taskmodels.TaskEnvironmentStatusCreating, MaterializationSessionID: tasks.session.ID,
	}
	tasks.session.TaskEnvironmentID = environmentID

	launchAuthorizer := any(svc).(interface {
		EnvironmentSetupLaunchSessionAuthorized(context.Context, string, *taskmodels.TaskSession) (bool, error)
	})
	if authorized, err := launchAuthorizer.EnvironmentSetupLaunchSessionAuthorized(context.Background(), taskID, tasks.session); err != nil || !authorized {
		t.Fatalf("launch authorization for own creating reservation = %v, %v; want true", authorized, err)
	}

	tasks.environment.MaterializationSessionID = "another-session"
	if authorized, err := launchAuthorizer.EnvironmentSetupLaunchSessionAuthorized(context.Background(), taskID, tasks.session); err != nil || authorized {
		t.Fatalf("launch authorization for another session's reservation = %v, %v; want false", authorized, err)
	}
}

func TestGetTaskEnvironmentSetupReturnsEveryFailedStepAndOnlyTaskRepositories(t *testing.T) {
	svc, store, _, sessionID := ordinaryTaskSetupReadFixture()
	view, err := svc.GetTaskEnvironmentSetup(context.Background(), "ordinary-task", sessionID)
	if err != nil {
		t.Fatal(err)
	}
	if view.OtherRepositoryCount != 1 || len(view.Repositories) != 1 || view.Repositories[0].RepositoryID != "repo-1" {
		t.Fatalf("repositories = %+v, other count = %d", view.Repositories, view.OtherRepositoryCount)
	}
	if view.PrepareScript != "echo saved prepare" || len(view.FailedSteps) != 7 {
		t.Fatalf("prepare script = %q, failed steps = %d", view.PrepareScript, len(view.FailedSteps))
	}
	for index, step := range view.FailedSteps {
		if len(step.Output) > 2048 {
			t.Errorf("failed step %d output has %d bytes", index, len(step.Output))
		}
	}
	if store.activeRevision == nil {
		t.Fatal("read changed the saved revision")
	}
}

func TestSubmitTaskProposalKeepsOtherRepositoriesButHidesThemFromAgent(t *testing.T) {
	svc, store, taskID, sessionID := ordinaryTaskSetupReadFixture()
	view, err := svc.SubmitTaskProposal(context.Background(), taskID, sessionID, ProposalInput{
		Summary:      "Update dependencies",
		SharedScript: "echo shared",
		Repositories: []ProposalRepositoryInput{{RepositoryID: "repo-1", Script: "echo changed", CheckCommand: "go test ./..."}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(store.created) != 1 || len(store.created[0].Repositories) != 2 {
		t.Fatalf("saved proposal repositories = %+v", store.created)
	}
	if len(view.Repositories) != 1 || view.Repositories[0].RepositoryID != "repo-1" {
		t.Fatalf("agent proposal view exposed other repositories: %+v", view.Repositories)
	}
	if store.created[0].Repositories[1].RepositoryID != "repo-2" || store.created[0].Repositories[1].Script != "keep other" {
		t.Fatalf("other repository was not kept: %+v", store.created[0].Repositories)
	}
}

type activeRevisionRaceStore struct {
	*proposalTestStore
	active          *taskmodels.EnvironmentSetupRevision
	firstRead       chan struct{}
	resumeFirstRead chan struct{}
	lastReadID      string
	readCount       int
	createCount     int
	forceConflict   bool
}

func (s *activeRevisionRaceStore) GetActiveEnvironmentSetupRevision(context.Context, string) (*taskmodels.EnvironmentSetupRevision, error) {
	s.readCount++
	active := s.active
	s.lastReadID = activeRevisionID(active)
	if s.readCount == 1 && s.firstRead != nil {
		close(s.firstRead)
		<-s.resumeFirstRead
	}
	return active, nil
}

func (s *activeRevisionRaceStore) CreateEnvironmentSetupProposal(_ context.Context, revision *taskmodels.EnvironmentSetupRevision, expectedActiveRevisionID string) error {
	s.createCount++
	if s.forceConflict || expectedActiveRevisionID != activeRevisionID(s.active) || s.lastReadID != expectedActiveRevisionID {
		return taskmodels.ErrEnvironmentSetupActiveRevisionChanged
	}
	return s.CreateEnvironmentSetupRevision(context.Background(), revision)
}

func activeRevisionID(revision *taskmodels.EnvironmentSetupRevision) string {
	if revision == nil {
		return ""
	}
	return revision.ID
}

func TestTaskProposalRetriesWhenActiveSetupChangesAfterRead(t *testing.T) {
	for _, initial := range []*taskmodels.EnvironmentSetupRevision{
		{
			ID: "active-A", Status: taskmodels.EnvironmentSetupRevisionActive,
			Repositories:    []taskmodels.EnvironmentSetupRepository{{RepositoryID: "repo-outside", BaseBranch: "main", Script: "echo A", CheckCommand: "check-A"}},
			RequiredSecrets: []taskmodels.EnvironmentSetupRequiredSecret{{Key: "A_TOKEN", Purpose: "A"}},
			SecretBindings:  []taskmodels.EnvironmentSetupSecretBinding{{Key: "A_TOKEN", SecretID: "secret-A"}},
		},
		nil,
	} {
		name := "active revision changes"
		if initial == nil {
			name = "no active revision becomes active"
		}
		t.Run(name, func(t *testing.T) {
			svc, base, taskID, sessionID := ordinaryTaskSetupReadFixture()
			activeB := &taskmodels.EnvironmentSetupRevision{
				ID: "active-B", Status: taskmodels.EnvironmentSetupRevisionActive,
				SharedScript: "echo B",
				Repositories: []taskmodels.EnvironmentSetupRepository{
					{RepositoryID: "repo-1", BaseBranch: "main", Script: "echo B task repo", CheckCommand: "check-task-B"},
					{RepositoryID: "repo-outside", BaseBranch: "main", Script: "echo B", CheckCommand: "check-B"},
				},
				RequiredSecrets: []taskmodels.EnvironmentSetupRequiredSecret{{Key: "B_TOKEN", Purpose: "B"}},
				SecretBindings:  []taskmodels.EnvironmentSetupSecretBinding{{Key: "B_TOKEN", SecretID: "secret-B"}},
			}
			store := &activeRevisionRaceStore{
				proposalTestStore: base, active: initial,
				firstRead: make(chan struct{}), resumeFirstRead: make(chan struct{}),
			}
			svc.store = store
			result := make(chan error, 1)
			go func() {
				prepare := "echo task prepare"
				_, err := svc.SubmitTaskProposal(context.Background(), taskID, sessionID, ProposalInput{
					PrepareScript: &prepare,
				})
				result <- err
			}()
			<-store.firstRead
			store.active = activeB
			close(store.resumeFirstRead)
			if err := <-result; err != nil {
				t.Fatalf("SubmitTaskProposal: %v", err)
			}
			if store.readCount != 2 || store.createCount != 2 || len(base.created) != 1 {
				t.Fatalf("read/create/stored counts = %d/%d/%d, want 2/2/1", store.readCount, store.createCount, len(base.created))
			}
			saved := base.created[0]
			if saved.SharedScript != "echo B" || len(saved.Repositories) != 2 || saved.Repositories[1].Script != "echo B" ||
				len(saved.RequiredSecrets) != 1 || saved.RequiredSecrets[0].Key != "B_TOKEN" ||
				len(saved.SecretBindings) != 1 || saved.SecretBindings[0].SecretID != "secret-B" {
				t.Fatalf("proposal did not preserve activated revision B: %+v", saved)
			}
		})
	}
}

func TestTaskProposalReturnsRevisionConflictAfterThreeActiveRevisionChanges(t *testing.T) {
	svc, base, taskID, sessionID := ordinaryTaskSetupReadFixture()
	store := &activeRevisionRaceStore{
		proposalTestStore: base,
		active:            &taskmodels.EnvironmentSetupRevision{ID: "active-A", Status: taskmodels.EnvironmentSetupRevisionActive},
		forceConflict:     true,
	}
	svc.store = store
	_, err := svc.SubmitTaskProposal(context.Background(), taskID, sessionID, ProposalInput{
		Repositories: []ProposalRepositoryInput{{RepositoryID: "repo-1", Script: "echo task", CheckCommand: "check-task"}},
	})
	if !errors.Is(err, taskmodels.ErrEnvironmentSetupRevisionChanged) {
		t.Fatalf("SubmitTaskProposal error = %v, want stable revision conflict", err)
	}
	if store.readCount != 3 || store.createCount != 3 || len(base.created) != 0 {
		t.Fatalf("read/create/stored counts = %d/%d/%d, want 3/3/0", store.readCount, store.createCount, len(base.created))
	}
}

func ordinaryTaskSetupReadFixture() (*Service, *proposalTestStore, string, string) {
	svc, tasks, taskID, sessionID := ordinaryTaskProposalFixture()
	store := &proposalTestStore{stubStore: &stubStore{activeRevision: &taskmodels.EnvironmentSetupRevision{
		ID: "active-revision", ExecutorProfileID: "remote-profile", Status: taskmodels.EnvironmentSetupRevisionActive,
		SharedScript: "echo shared",
		Repositories: []taskmodels.EnvironmentSetupRepository{
			{RepositoryID: "repo-1", BaseBranch: "main", Script: "echo original", CheckCommand: "go test ./..."},
			{RepositoryID: "repo-2", BaseBranch: "release", Script: "keep other", CheckCommand: "npm test"},
		},
		RequiredSecrets: []taskmodels.EnvironmentSetupRequiredSecret{{Key: "TOKEN", Purpose: "install"}},
	}}}
	svc.store = store
	tasks.profile.PrepareScript = "echo saved prepare"
	steps := make([]map[string]any, 0, 7)
	for index := 0; index < 7; index++ {
		steps = append(steps, map[string]any{
			"name": "failed step", "status": "failed", "output": strings.Repeat("x", 3000),
		})
	}
	tasks.session.Metadata = map[string]any{"prepare_result": map[string]any{"steps": steps}}
	tasks.repository = &taskmodels.Repository{ID: "repo-1", WorkspaceID: "workspace-1", Name: "one"}
	return svc, store, taskID, sessionID
}

func ordinaryTaskProposalFixture() (*Service, *ordinaryTaskProposalTasks, string, string) {
	const taskID = "ordinary-task"
	const sessionID = "ordinary-session"
	tasks := &ordinaryTaskProposalTasks{
		proposalTestTasks: &proposalTestTasks{stubTasks: &stubTasks{
			profile:  &taskmodels.ExecutorProfile{ID: "remote-profile", ExecutorID: "remote-executor"},
			executor: &taskmodels.Executor{ID: "remote-executor", Type: taskmodels.ExecutorTypeSprites},
			task: &taskmodels.Task{
				ID: taskID, WorkspaceID: "workspace-1",
				Repositories: []*taskmodels.TaskRepository{{RepositoryID: "repo-1", BaseBranch: "main"}},
			},
		}},
		environment: &taskmodels.TaskEnvironment{
			TaskID: taskID, ExecutorType: string(taskmodels.ExecutorTypeSprites),
			ExecutorID: "remote-executor", ExecutorProfileID: "remote-profile",
		},
		session: &taskmodels.TaskSession{ID: sessionID, TaskID: taskID, ExecutorProfileID: "remote-profile"},
	}
	return newSetupTestService(&proposalTestStore{stubStore: &stubStore{}}, tasks, Dependencies{}), tasks, taskID, sessionID
}
