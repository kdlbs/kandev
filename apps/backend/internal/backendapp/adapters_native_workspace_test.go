package backendapp

import (
	"testing"

	orchestratorexecutor "github.com/kandev/kandev/internal/orchestrator/executor"
)

func TestBuildLifecycleLaunchRequestUsesNativeWorkspaceLayout(t *testing.T) {
	req := &orchestratorexecutor.LaunchAgentRequest{
		WorkspaceLayout:       "repository",
		NativeWorkspacePath:   "/tasks/task",
		NativeWorkspaceLayout: "task_root",
	}
	launch := buildLifecycleLaunchRequest(req, "/tasks/task/first", "")
	if launch.NativeWorkspacePath != "/tasks/task" || launch.WorkspaceLayout != "task_root" {
		t.Fatalf("lifecycle received directory %q and layout %q", launch.NativeWorkspacePath, launch.WorkspaceLayout)
	}
	if req.WorkspaceLayout != "repository" {
		t.Fatalf("persisted layout changed to %q", req.WorkspaceLayout)
	}
}
