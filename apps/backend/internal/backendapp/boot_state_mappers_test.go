package backendapp

import (
	"testing"

	taskdto "github.com/kandev/kandev/internal/task/dto"
)

func TestMapWorkspaceItemStateIncludesWIPSessionlessReleasePolicy(t *testing.T) {
	state := mapWorkspaceItemState(taskdto.WorkspaceDTO{
		ID:                                "workspace",
		WIPSessionlessReleaseEnabled:      true,
		WIPSessionlessReleaseGraceMinutes: 37,
	})

	if enabled, ok := state["wip_sessionless_release_enabled"].(bool); !ok || !enabled {
		t.Errorf("wip_sessionless_release_enabled = %v, want true", state["wip_sessionless_release_enabled"])
	}
	if grace, ok := state["wip_sessionless_release_grace_minutes"].(int); !ok || grace != 37 {
		t.Errorf("wip_sessionless_release_grace_minutes = %v, want 37", state["wip_sessionless_release_grace_minutes"])
	}
}
