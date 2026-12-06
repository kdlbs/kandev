package orchestrator

import (
	"context"
	"testing"

	"github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/task/models"
)

func TestGetTaskSessionStatus_PluginExecutorEmbeddedVscodeFollowsDeclaredCapability(t *testing.T) {
	for name, tc := range map[string]struct {
		withRunning bool
		editorCap   bool
		want        bool
	}{
		"capability declared":       {withRunning: true, editorCap: true, want: true},
		"capability not declared":   {withRunning: true, editorCap: false, want: false},
		"no running executor state": {withRunning: false, want: false},
	} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			repo := setupTestRepo(t)
			seedTaskAndSession(t, repo, "task1", "session1", models.TaskSessionStateWaitingForInput)
			if err := repo.CreateExecutor(ctx, &models.Executor{
				ID: "executor-plugin", Name: "Plugin", Type: models.ExecutorTypePluginRemote, Status: models.ExecutorStatusActive,
			}); err != nil {
				t.Fatalf("create executor: %v", err)
			}
			session, err := repo.GetTaskSession(ctx, "session1")
			if err != nil {
				t.Fatalf("get session: %v", err)
			}
			session.ExecutorID = "executor-plugin"
			if err := repo.UpdateTaskSession(ctx, session); err != nil {
				t.Fatalf("update session: %v", err)
			}
			if tc.withRunning {
				if err := repo.UpsertExecutorRunning(ctx, &models.ExecutorRunning{
					TaskID: "task1", SessionID: "session1", AgentExecutionID: "execution-1",
					Runtime: agentruntime.RuntimePluginRemote, Status: models.ExecutorRunningStatusRunning,
					Metadata: map[string]any{"plugin_executor": map[string]any{
						"capabilities": map[string]any{"embedded_editor": tc.editorCap},
					}},
				}); err != nil {
					t.Fatalf("upsert executor running: %v", err)
				}
			}
			svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), &mockAgentManager{})
			svc.executor = withTestCapabilities(executor.NewExecutor(svc.agentManager, repo, testLogger(), executor.ExecutorConfig{}))
			resp, err := svc.GetTaskSessionStatus(ctx, "task1", "session1")
			if err != nil {
				t.Fatalf("GetTaskSessionStatus: %v", err)
			}
			if resp.Capabilities.EmbeddedVscode != tc.want {
				t.Fatalf("embedded_vscode = %v, want %v", resp.Capabilities.EmbeddedVscode, tc.want)
			}
		})
	}
}
