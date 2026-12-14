package backendapp

import (
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/orchestrator"
)

// @covers AC-CANVASES-AGENT-WEB-APPS-004.1
func TestCanvasEditDispatchesPromptWithoutWaitingForTurn(t *testing.T) {
	tasks, canvasReader, releases, artifacts := newCanvasEditTestDependencies()
	launcher := &fakeCanvasEditLauncher{
		launchResponse: &orchestrator.LaunchSessionResponse{
			Success:          true,
			TaskID:           "task-edit",
			SessionID:        "session-edit",
			AgentExecutionID: "execution-edit",
		},
	}
	service := newCanvasEditService(
		tasks, canvasReader, releases, artifacts, launcher,
		&fakeCanvasEditSessionStore{},
		&fakeCanvasEditExecutionResolver{client: &fakeCanvasEditAgentCtl{}},
	)

	if _, err := service.start(t.Context(), "canvas-a", ""); err != nil {
		t.Fatalf("start: %v", err)
	}
	if !launcher.promptDispatchOnly {
		t.Fatal("canvas edit must dispatch the prompt without waiting for the agent turn")
	}
}
