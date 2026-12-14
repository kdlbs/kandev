package runtime

import (
	"context"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/office/models"
)

func TestActionsModifyAgentUsesPermissionFieldPrecondition(t *testing.T) {
	t.Run("unrelated patch leaves permissions unwritten", func(t *testing.T) {
		name := "Updated name"
		modifier := &recordingAgentModifier{agents: map[string]*models.AgentInstance{
			"agent-2": {
				ID: "agent-2", WorkspaceID: "ws-1", Name: "Old",
				Role: models.AgentRoleWorker, Permissions: `{"can_update_tasks":false}`,
			},
		}}
		actions := NewActions(ActionDependencies{AgentModifier: modifier})
		run := RunContext{WorkspaceID: "ws-1", Capabilities: Capabilities{CanModifyAgents: true}}

		if _, err := actions.ModifyAgent(context.Background(), run, "agent-2", ModifyAgentInput{Name: &name}); err != nil {
			t.Fatalf("ModifyAgent: %v", err)
		}
		if len(modifier.permissionPreconditions) != 1 || modifier.permissionPreconditions[0] != nil {
			t.Fatalf("permission preconditions = %#v, want one omitted-field update", modifier.permissionPreconditions)
		}
	})

	t.Run("permission replacement compares the read value", func(t *testing.T) {
		permissions := `{"can_update_tasks":true}`
		modifier := &recordingAgentModifier{agents: map[string]*models.AgentInstance{
			"agent-2": {
				ID: "agent-2", WorkspaceID: "ws-1", Name: "Old",
				Role: models.AgentRoleWorker, Permissions: `{"can_update_tasks":false}`,
			},
		}}
		actions := NewActions(ActionDependencies{AgentModifier: modifier})
		run := RunContext{WorkspaceID: "ws-1", Capabilities: Capabilities{
			CanModifyAgents: true,
			CanUpdateTasks:  true,
		}}

		if _, err := actions.ModifyAgent(context.Background(), run, "agent-2", ModifyAgentInput{Permissions: &permissions}); err != nil {
			t.Fatalf("ModifyAgent: %v", err)
		}
		if len(modifier.permissionPreconditions) != 1 || modifier.permissionPreconditions[0] == nil ||
			*modifier.permissionPreconditions[0] != `{"can_update_tasks":false}` {
			t.Fatalf("permission preconditions = %#v, want the original permission map", modifier.permissionPreconditions)
		}
	})
}
