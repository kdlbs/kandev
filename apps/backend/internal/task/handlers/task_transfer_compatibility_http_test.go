package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/auth/authn"
)

func (f *httpTransferFixture) getCompatibility(t *testing.T, actor, workspaceID string) (int, map[string][]string) {
	t.Helper()
	ctx := authn.WithIdentity(context.Background(), identityFor(actor))
	request := httptest.NewRequest(http.MethodGet,
		"/api/v1/tasks/"+transferHTTPTaskID+"/transfer-compatibility?workspace_id="+workspaceID, nil).WithContext(ctx)
	recorder := httptest.NewRecorder()
	f.router.ServeHTTP(recorder, request)
	var body struct {
		Compatible map[string][]string `json:"compatible_step_ids_by_workflow"`
	}
	_ = json.Unmarshal(recorder.Body.Bytes(), &body)
	return recorder.Code, body.Compatible
}

func TestHTTPTaskTransferCompatibilityListsMatchingStepsByWorkflow(t *testing.T) {
	f := newHTTPTransferFixture(t)
	f.exec(t, `UPDATE workflow_steps SET prompt = ? WHERE id = ?`, "different instructions", "step-b-review")
	status, compatible := f.getCompatibility(t, transferHTTPOwner, "ws-b")
	require.Equal(t, http.StatusOK, status)
	require.Equal(t, map[string][]string{"wf-b": {"step-b-work"}}, compatible)

	f.exec(t, `UPDATE workflow_steps SET prompt = ? WHERE id = ?`, "different instructions", "step-b-work")
	status, compatible = f.getCompatibility(t, transferHTTPOwner, "ws-b")
	require.Equal(t, http.StatusOK, status)
	require.Equal(t, map[string][]string{"wf-b": {}}, compatible)
}

func TestHTTPTaskTransferCompatibilityRequiresTransferAccess(t *testing.T) {
	tests := []struct {
		name        string
		actor       string
		source      string
		destination string
		workspace   string
		wantStatus  int
	}{
		{name: "read-only destination", actor: transferHTTPOther, source: "collaborator", destination: "viewer", workspace: "ws-b", wantStatus: http.StatusForbidden},
		{name: "read-only source", actor: transferHTTPOther, source: "viewer", destination: "collaborator", workspace: "ws-b", wantStatus: http.StatusForbidden},
		{name: "foreign owner destination", actor: transferHTTPOwner, workspace: "ws-c", wantStatus: http.StatusNotFound},
		{name: "missing destination", actor: transferHTTPOwner, wantStatus: http.StatusBadRequest},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newHTTPTransferFixture(t)
			if tt.source != "" {
				f.setMember(t, "ws-a", tt.actor, tt.source)
			}
			if tt.destination != "" {
				f.setMember(t, "ws-b", tt.actor, tt.destination)
			}
			f.setMember(t, "ws-c", transferHTTPOwner, "collaborator")
			status, compatible := f.getCompatibility(t, tt.actor, tt.workspace)
			require.Equal(t, tt.wantStatus, status)
			require.Nil(t, compatible)
		})
	}
}
