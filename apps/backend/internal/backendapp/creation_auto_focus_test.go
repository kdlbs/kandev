package backendapp

import (
	userdto "github.com/kdlbs/kandev/apps/backend/internal/user/dto"
	"testing"
)

func TestAutoFocusNewTasksBootProjection(t *testing.T) {
	for _, enabled := range []bool{true, false} {
		got := mapUserSettingsState(userdto.UserSettingsResponse{Settings: userdto.UserSettingsDTO{AutoFocusNewTasks: enabled}}, "workspace")
		if got["autoFocusNewTasks"] != enabled {
			t.Fatalf("boot autoFocusNewTasks = %#v, want %v", got["autoFocusNewTasks"], enabled)
		}
	}
}
