package backendapp

import (
	"context"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/orchestrator"
)

func TestOrchestratorWrapperForwardsPostMessageGuidance(t *testing.T) {
	var wrapper any = &orchestratorWrapper{svc: &orchestrator.Service{}}
	resolver, ok := wrapper.(interface {
		TaskSessionPostMessageGuidance(ctx context.Context, taskID, sessionID string) (bool, error)
	})
	if !ok {
		t.Fatal("production message adapter omits post-message guidance, so first prompts lose the Claude question routing")
	}
	enabled, err := resolver.TaskSessionPostMessageGuidance(context.Background(), "", "")
	if err != nil || enabled {
		t.Fatalf("guidance without an executor = %v, %v; want false, nil", enabled, err)
	}
}
