package runtime

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/kandev/kandev/internal/office/models"
	"github.com/kandev/kandev/internal/office/shared"
)

func TestTaskUpdatePermissionCannotBeRaisedThroughProfileReplacement(t *testing.T) {
	agent := &models.AgentInstance{ID: "agent", WorkspaceID: "workspace", Permissions: `{"can_update_tasks":false}`}
	store := &recordingAgentModifier{agents: map[string]*models.AgentInstance{"agent": agent}}
	actions := NewActions(ActionDependencies{AgentModifier: store})
	run := RunContext{WorkspaceID: "workspace", AgentID: "agent", Capabilities: Capabilities{CanModifyAgents: true}}
	for _, replacement := range []string{"{}", `{"can_update_tasks":true}`} {
		_, err := actions.ModifyAgent(context.Background(), run, agent.ID, ModifyAgentInput{Permissions: &replacement})
		if !errors.Is(err, shared.ErrForbidden) || len(store.updated) != 0 || FromAgent(agent).CanUpdateTaskStatus {
			t.Fatalf("profile changed on denial: %v", err)
		}
	}
}

func TestStatusAccessRestoredOnTokenMintedDuringExplicitDenial(t *testing.T) {
	h := newRuntimeHandlerHarness(t, FromAgent(&models.AgentInstance{Permissions: `{"can_update_tasks":false}`}))
	// The stored profile inherits status-only access after the override is cleared.
	resp := h.request(t, http.MethodPost, "/runtime/tasks/task-1/status", map[string]string{"status": "in_review"})
	if resp.Code != http.StatusOK {
		t.Fatalf("status after restoring inheritance: %d %s", resp.Code, resp.Body.String())
	}
}

func TestSignedTaskEditRevocation(t *testing.T) {
	h := newRuntimeHandlerHarness(t, Capabilities{CanUpdateTasks: true, CanUpdateTaskStatus: true})
	agent, err := h.agentSvc.GetAgentInstance(context.Background(), "agent-1")
	if err != nil {
		t.Fatal(err)
	}
	grant := func(value string) {
		t.Helper()
		agent.Permissions = value
		if err := h.repository.UpdateAgentInstance(context.Background(), agent); err != nil {
			t.Fatal(err)
		}
	}
	edit := map[string]string{"title": "First playable"}
	patch := func(id string, body any, want int) {
		t.Helper()
		r := h.request(t, http.MethodPatch, "/runtime/tasks/"+id, body)
		if r.Code != want {
			t.Fatalf("%s: got %d %s, want %d", id, r.Code, r.Body.String(), want)
		}
	}
	patch("task-1", edit, http.StatusForbidden)
	grant(`{"can_update_tasks":true}`)
	patch("other", edit, http.StatusForbidden)
	patch("task-1", map[string]string{"priority": "high"}, http.StatusBadRequest)
	patch("task-1", map[string]string{"title": "one", "workspace_id": "ws-1"}, http.StatusBadRequest)
	grant(`{"can_update_tasks":false}`)
	patch("task-1", edit, http.StatusForbidden)
	status := func(want int) {
		t.Helper()
		r := h.request(t, http.MethodPost, "/runtime/tasks/task-1/status", map[string]string{"status": "in_review"})
		if r.Code != want {
			t.Fatalf("status: %d %s", r.Code, r.Body.String())
		}
	}
	status(http.StatusForbidden)
	grant("{}")
	status(http.StatusOK)
	patch("task-1", edit, http.StatusForbidden)
}
