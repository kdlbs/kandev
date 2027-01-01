package orchestrator

import (
	"context"
	"errors"
	"testing"

	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/task/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

func TestStartupRoundRetainedExecution(t *testing.T) {
	for _, native := range []string{"original", "different", ""} {
		t.Run("live-"+native, func(t *testing.T) {
			ctx := context.Background()
			repo := setupTestRepo(t)
			seedTaskAndSession(t, repo, "task1", "session1", models.TaskSessionStateWaitingForInput)
			session, err := repo.GetTaskSession(ctx, "session1")
			if err != nil {
				t.Fatal(err)
			}
			session.AgentProfileID = "profile1"
			session.AgentExecutionID = "exec-old-1"
			if err := repo.UpdateTaskSession(ctx, session); err != nil {
				t.Fatal(err)
			}
			seedExecutorRunning(t, repo, "session1", "task1", "exec-old-1")
			mgr := &mockAgentManager{
				repoForExecutionLookup:        repo,
				isAgentRunningFn:              func(context.Context, string) bool { return true },
				isAgentReadyFn:                func(context.Context, string) bool { return true },
				getACPSessionIDForSessionFunc: func(string) (string, bool) { return native, native != "" },
				launchAgentFunc: func(context.Context, *executor.LaunchAgentRequest) (*executor.LaunchAgentResponse, error) {
					t.Fatal("launched a second agent")
					return nil, nil
				},
			}
			taskRepo := newMockTaskRepo()
			taskRepo.tasks["task1"] = &v1.Task{ID: "task1", Title: "Test Task", State: v1.TaskStateInProgress}
			svc := createTestServiceWithAgent(repo, newMockStepGetter(), taskRepo, mgr)
			svc.executor = withTestCapabilities(executor.NewExecutor(mgr, repo, testLogger(), executor.ExecutorConfig{}))
			round := &startupRecoveryRound{taskID: "task1", sessionID: "session1", nativeID: "original"}
			round.ordinal.Add(1)
			ctx = context.WithValue(ctx, startupRoundKey{}, round)
			exec, err := svc.ResumeTaskSessionWithOptions(ctx, "task1", "session1", executor.ResumeOptions{
				RequiredNativeConversationID:   round.nativeID,
				NoInitialPrompt:                true,
				SuppressInitialMessageBackfill: true,
			})
			if native != "original" {
				if !errors.Is(err, executor.ErrExecutionAlreadyRunning) || exec != nil {
					t.Fatalf("unverified execution adopted: %+v, %v", exec, err)
				}
				return
			}
			if err != nil || exec == nil || exec.SessionState != v1.TaskSessionStateWaitingForInput {
				t.Fatalf("retained execution was not reused: %+v, %v", exec, err)
			}
		})
	}
}
