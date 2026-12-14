package runtime

import (
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/office/models"
)

func TestTaskUpdatePermission(t *testing.T) {
	for _, tc := range []struct {
		permissions  string
		status, edit bool
	}{
		{"{}", true, false}, {`{"can_update_tasks":true}`, true, true}, {`{"can_update_tasks":false}`, false, false},
	} {
		caps := FromAgent(&models.AgentInstance{Permissions: tc.permissions})
		if caps.CanUpdateTaskStatus != tc.status || caps.Allows("update_task") != tc.edit {
			t.Errorf("%s: status=%v edit=%v", tc.permissions, caps.CanUpdateTaskStatus, caps.Allows("update_task"))
		}
	}
}
