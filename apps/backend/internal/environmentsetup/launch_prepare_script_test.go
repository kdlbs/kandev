package environmentsetup

import (
	"context"
	"testing"

	executorpkg "github.com/kandev/kandev/internal/orchestrator/executor"
	taskmodels "github.com/kandev/kandev/internal/task/models"
)

type launchPlanTestStore struct {
	*stubStore
	check     *taskmodels.EnvironmentSetupCheck
	revisions map[string]*taskmodels.EnvironmentSetupRevision
}

func (s *launchPlanTestStore) GetEnvironmentSetupCheckByTask(context.Context, string) (*taskmodels.EnvironmentSetupCheck, error) {
	return s.check, nil
}

func (s *launchPlanTestStore) GetEnvironmentSetupRevision(_ context.Context, id string) (*taskmodels.EnvironmentSetupRevision, error) {
	if revision := s.revisions[id]; revision != nil {
		return revision, nil
	}
	return nil, taskmodels.ErrEnvironmentSetupRevisionNotFound
}

func TestResolvedEnvironmentSetupLaunchUsesCurrentPrepareScriptExceptCandidate(t *testing.T) {
	approved := "echo approved A"
	active := &taskmodels.EnvironmentSetupRevision{
		ID: "revision-A", ExecutorProfileID: "profile-1", Status: taskmodels.EnvironmentSetupRevisionActive,
		PrepareScript: &approved, SharedScript: "echo shared",
	}
	checks := []struct {
		name       string
		origin     string
		check      *taskmodels.EnvironmentSetupCheck
		wantScript *string
	}{
		{name: "ordinary launch", wantScript: nil},
		{name: "verify uses current profile", origin: taskmodels.TaskOriginEnvironmentCheck,
			check: &taskmodels.EnvironmentSetupCheck{ID: "check-verify", ExecutorProfileID: "profile-1", RevisionID: active.ID, Kind: taskmodels.EnvironmentSetupCheckVerify},
		},
		{name: "agents with revision use current profile", origin: taskmodels.TaskOriginEnvironmentCheck,
			check: &taskmodels.EnvironmentSetupCheck{ID: "check-agents-with-revision", ExecutorProfileID: "profile-1", RevisionID: active.ID, Kind: taskmodels.EnvironmentSetupCheckAgents},
		},
		{name: "agents without revision use current profile", origin: taskmodels.TaskOriginEnvironmentCheck,
			check: &taskmodels.EnvironmentSetupCheck{ID: "check-agents-without-revision", ExecutorProfileID: "profile-1", Kind: taskmodels.EnvironmentSetupCheckAgents},
		},
		{name: "candidate retains proposed text", origin: taskmodels.TaskOriginEnvironmentCheck,
			check:      &taskmodels.EnvironmentSetupCheck{ID: "check-candidate", ExecutorProfileID: "profile-1", RevisionID: active.ID, Kind: taskmodels.EnvironmentSetupCheckCandidate},
			wantScript: &approved,
		},
	}
	for _, test := range checks {
		t.Run(test.name, func(t *testing.T) {
			store := &launchPlanTestStore{
				stubStore: &stubStore{activeRevision: active}, check: test.check,
				revisions: map[string]*taskmodels.EnvironmentSetupRevision{active.ID: active},
			}
			tasks := &stubTasks{task: &taskmodels.Task{ID: "task-1", Origin: test.origin}}
			svc := newSetupTestService(store, tasks, Dependencies{})
			plan, err := svc.ResolveEnvironmentSetupLaunch(context.Background(), structToLaunchRequest("task-1"))
			if err != nil {
				t.Fatalf("ResolveEnvironmentSetupLaunch: %v", err)
			}
			if plan == nil {
				t.Fatal("launch plan is nil")
			}
			if test.wantScript == nil {
				if plan.PrepareScript != nil {
					t.Fatalf("launch plan carries revision prepare script %q", *plan.PrepareScript)
				}
				return
			}
			if plan == nil || plan.PrepareScript == nil || *plan.PrepareScript != *test.wantScript {
				t.Fatalf("launch plan prepare script = %+v, want %q", plan, *test.wantScript)
			}
		})
	}
}

func structToLaunchRequest(taskID string) executorpkg.EnvironmentSetupLaunchRequest {
	return executorpkg.EnvironmentSetupLaunchRequest{
		TaskID: taskID, ExecutorProfileID: "profile-1", ExecutorType: string(taskmodels.ExecutorTypeSprites),
	}
}

func TestCandidateEnvironmentSetupPlanUsesProposedPrepareScript(t *testing.T) {
	prepare := "echo approved candidate"
	plan := environmentSetupPlanFromRevision(&taskmodels.EnvironmentSetupRevision{
		ID: "revision-1", ExecutorProfileID: "profile-1", PrepareScript: &prepare,
	}, string(taskmodels.EnvironmentSetupCheckCandidate), true)
	if plan == nil || !plan.RunChecks || plan.PrepareScript == nil || *plan.PrepareScript != prepare {
		t.Fatalf("candidate launch plan = %+v", plan)
	}
}
