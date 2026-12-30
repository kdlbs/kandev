package executor

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

type retainedResumeManager struct {
	*mockAgentManager
	clean func(string, string, time.Time) bool
}

func (m *retainedResumeManager) CleanupStaleExecutionBySessionIDIfCurrentResult(_ context.Context, sessionID, executionID string, updatedAt time.Time) (bool, error) {
	return m.clean(sessionID, executionID, updatedAt), nil
}

func TestStartupRoundStaleExecution(t *testing.T) {
	for _, current := range []bool{true, false} {
		t.Run(fmt.Sprintf("current=%t", current), func(t *testing.T) {
			repo := newMockRepository()
			setupLiveResumeTestFixture(repo)
			observed := time.Now().UTC()
			row := repo.executorsRunning["sess-1"]
			row.AgentExecutionID = "exec-stale"
			row.UpdatedAt = observed
			cleaned := false
			manager := &retainedResumeManager{
				mockAgentManager: &mockAgentManager{
					isAgentRunningForSessionFunc: func(context.Context, string) bool { return false },
					launchAgentFunc: func(_ context.Context, req *LaunchAgentRequest) (*LaunchAgentResponse, error) {
						if req.RequiredNativeConversationID != "token-abc" || req.ACPSessionID != "token-abc" || req.TaskDescription != "" {
							t.Fatal("lost pinned promptless resume")
						}
						if !cleaned {
							return nil, lifecycle.ErrAgentAlreadyRunning
						}
						return &LaunchAgentResponse{AgentExecutionID: "exec-new", Status: v1.AgentStatusStarting}, nil
					},
				},
				clean: func(sessionID, executionID string, updatedAt time.Time) bool {
					if sessionID != "sess-1" || executionID != "exec-stale" || !updatedAt.Equal(observed) {
						t.Fatal("cleanup did not identify original execution")
					}
					cleaned = current
					return current
				},
			}
			e := newTestExecutor(t, manager, repo)
			ctx := WithStartupRecoveryRound(context.Background(), 1)
			execution, err := e.ResumeSessionWithOptions(ctx, repo.sessions["sess-1"], true, ResumeOptions{
				RequiredNativeConversationID: "token-abc", NoInitialPrompt: true,
			})
			if manager.cleanupStaleExecutionCallCount != 0 {
				t.Fatal("unconditional cleanup")
			}
			if !current {
				if err == nil || execution != nil || manager.launchAgentCallCount != 1 {
					t.Fatalf("retried after execution changed: %+v, %v", execution, err)
				}
				return
			}
			if err != nil || execution == nil || execution.AgentExecutionID != "exec-new" || manager.launchAgentCallCount != 2 {
				t.Fatalf("failed to resume after cleanup: %+v, %v", execution, err)
			}
		})
	}
}
