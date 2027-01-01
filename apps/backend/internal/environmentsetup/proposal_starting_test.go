package environmentsetup

import (
	"context"
	"testing"

	taskmodels "github.com/kandev/kandev/internal/task/models"
)

type startingProposalTasks struct {
	*proposalTestTasks
	session *taskmodels.TaskSession
}

func (t *startingProposalTasks) GetTaskSession(context.Context, string) (*taskmodels.TaskSession, error) {
	return t.session, nil
}

func TestEnvironmentSetupStartingRunCanSubmitProposalBeforeSessionIsRecorded(t *testing.T) {
	const taskID = "setup-task"
	const sessionID = "setup-session"
	task := &taskmodels.Task{
		ID: taskID, Origin: taskmodels.TaskOriginEnvironmentSetup, IsEphemeral: true,
		Repositories: []*taskmodels.TaskRepository{{RepositoryID: "repo-1", BaseBranch: "main"}},
	}
	run := &taskmodels.EnvironmentSetupRun{
		ID: "run-1", ExecutorProfileID: "profile-1", WorkspaceID: "ws-1", TaskID: taskID,
		Status: taskmodels.EnvironmentSetupRunStarting,
	}
	store := &proposalTestStore{stubStore: &stubStore{}, activeRun: run}
	tasks := &startingProposalTasks{
		proposalTestTasks: &proposalTestTasks{stubTasks: &stubTasks{
			profile:    &taskmodels.ExecutorProfile{ID: "profile-1", ExecutorID: "exec-1"},
			executor:   &taskmodels.Executor{ID: "exec-1", Type: taskmodels.ExecutorTypeMockRemote},
			repository: &taskmodels.Repository{ID: "repo-1", WorkspaceID: "ws-1", Name: "kandev"},
			task:       task,
		}},
		session: &taskmodels.TaskSession{ID: sessionID, TaskID: taskID},
	}
	svc := newSetupTestService(store, tasks, Dependencies{})

	authorized, err := svc.EnvironmentSetupSessionAuthorized(context.Background(), taskID, sessionID)
	if err != nil || !authorized {
		t.Fatalf("EnvironmentSetupSessionAuthorized = %v, %v; want starting task session authorized", authorized, err)
	}
	view, err := svc.SubmitProposal(context.Background(), taskID, sessionID, ProposalInput{
		Summary:      "Prepared during launch",
		SharedScript: "echo shared",
		Repositories: []ProposalRepositoryInput{{RepositoryID: "repo-1", Script: "echo repo", CheckCommand: "true"}},
	})
	if err != nil || view == nil || view.Status != taskmodels.EnvironmentSetupRevisionProposed {
		t.Fatalf("SubmitProposal before session is recorded = %+v, %v; want proposed", view, err)
	}
}

func TestEnvironmentSetupPrepareOnlyProposalKeepsSavedScripts(t *testing.T) {
	const taskID = "setup-task"
	const sessionID = "setup-session"
	task := &taskmodels.Task{
		ID: taskID, Origin: taskmodels.TaskOriginEnvironmentSetup, IsEphemeral: true,
		Repositories: []*taskmodels.TaskRepository{{RepositoryID: "repo-1", BaseBranch: "main"}},
	}
	run := &taskmodels.EnvironmentSetupRun{
		ID: "run-1", ExecutorProfileID: "profile-1", WorkspaceID: "ws-1", TaskID: taskID,
		Status: taskmodels.EnvironmentSetupRunStarting,
	}
	active := &taskmodels.EnvironmentSetupRevision{
		ID: "active-revision", ExecutorProfileID: "profile-1", Status: taskmodels.EnvironmentSetupRevisionActive,
		SharedScript:    "echo saved shared",
		Repositories:    []taskmodels.EnvironmentSetupRepository{{RepositoryID: "repo-1", Script: "echo saved repo", CheckCommand: "true"}},
		RequiredSecrets: []taskmodels.EnvironmentSetupRequiredSecret{{Key: "TOKEN", Purpose: "install"}},
	}
	store := &proposalTestStore{stubStore: &stubStore{activeRevision: active}, activeRun: run}
	tasks := &startingProposalTasks{
		proposalTestTasks: &proposalTestTasks{stubTasks: &stubTasks{
			profile:    &taskmodels.ExecutorProfile{ID: "profile-1", ExecutorID: "exec-1"},
			executor:   &taskmodels.Executor{ID: "exec-1", Type: taskmodels.ExecutorTypeMockRemote},
			repository: &taskmodels.Repository{ID: "repo-1", WorkspaceID: "ws-1", Name: "kandev"},
			task:       task,
		}},
		session: &taskmodels.TaskSession{ID: sessionID, TaskID: taskID},
	}
	svc := newSetupTestService(store, tasks, Dependencies{})
	prepare := "echo new prepare"
	if _, err := svc.SubmitProposal(context.Background(), taskID, sessionID, ProposalInput{PrepareScript: &prepare}); err != nil {
		t.Fatal(err)
	}
	if len(store.created) != 1 {
		t.Fatalf("created revisions = %d, want 1", len(store.created))
	}
	revision := store.created[0]
	if revision.SharedScript != active.SharedScript || len(revision.Repositories) != 1 ||
		revision.Repositories[0].Script != "echo saved repo" || len(revision.RequiredSecrets) != 1 {
		t.Fatalf("prepare-only setup proposal dropped saved scripts: %+v", revision)
	}
}
