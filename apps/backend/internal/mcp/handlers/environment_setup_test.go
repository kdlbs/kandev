package handlers

import (
	"context"
	"testing"

	"github.com/kandev/kandev/internal/environmentsetup"
	mcpscope "github.com/kandev/kandev/internal/mcp/scope"
	taskmodels "github.com/kandev/kandev/internal/task/models"
	ws "github.com/kandev/kandev/pkg/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeEnvironmentSetupService struct {
	enabled bool
	gotTask string
	gotSess string
	input   environmentsetup.ProposalInput
}

func (f *fakeEnvironmentSetupService) Enabled() bool { return f.enabled }
func (f *fakeEnvironmentSetupService) SubmitProposal(ctx context.Context, taskID, sessionID string, input environmentsetup.ProposalInput) (*environmentsetup.RevisionView, error) {
	f.gotTask, f.gotSess, f.input = taskID, sessionID, input
	return &environmentsetup.RevisionView{ID: "rev-1"}, nil
}

func TestProposeEnvironmentSetupHandlerUsesPrincipalAndRejectsOtherTask(t *testing.T) {
	svc := &fakeEnvironmentSetupService{enabled: true}
	h := &Handlers{environmentSetup: svc, logger: testLogger(t)}
	principal := mcpscope.Principal{CallerTaskID: "task-1", CallerSessionID: "session-1"}

	t.Run("missing principal", func(t *testing.T) {
		msg := makeWSMessage(t, ws.ActionMCPProposeEnvironmentSetup, map[string]interface{}{"summary": "x"})
		resp, err := h.handleProposeEnvironmentSetup(context.Background(), msg)
		require.NoError(t, err)
		require.NotNil(t, resp)
		assert.Equal(t, ws.MessageTypeError, resp.Type)
	})

	t.Run("other task is refused", func(t *testing.T) {
		msg := makeWSMessage(t, ws.ActionMCPProposeEnvironmentSetup, map[string]interface{}{
			"task_id": "task-other", "summary": "x",
		})
		ctx := mcpscope.WithPrincipal(context.Background(), principal)
		resp, err := h.handleProposeEnvironmentSetup(ctx, msg)
		require.NoError(t, err)
		require.NotNil(t, resp)
		assert.Equal(t, ws.MessageTypeError, resp.Type)
		assert.Empty(t, svc.gotTask)
	})

	t.Run("matching principal forwards proposal", func(t *testing.T) {
		msg := makeWSMessage(t, ws.ActionMCPProposeEnvironmentSetup, map[string]interface{}{
			"summary":       "Install tools",
			"shared_script": "mise install go",
			"repositories": []map[string]interface{}{
				{"repository_id": "repo-1", "script": "pnpm install", "check_command": "pnpm test"},
			},
			"required_secrets": []map[string]interface{}{
				{"key": "NPM_TOKEN", "purpose": "Install packages"},
			},
		})
		ctx := mcpscope.WithPrincipal(context.Background(), principal)
		resp, err := h.handleProposeEnvironmentSetup(ctx, msg)
		require.NoError(t, err)
		require.NotNil(t, resp)
		assert.Equal(t, ws.MessageTypeResponse, resp.Type)
		assert.Equal(t, "task-1", svc.gotTask)
		assert.Equal(t, "session-1", svc.gotSess)
		assert.Equal(t, "Install tools", svc.input.Summary)
		assert.Equal(t, []taskmodels.EnvironmentSetupRequiredSecret{{Key: "NPM_TOKEN", Purpose: "Install packages"}}, svc.input.RequiredSecrets)
		assert.Contains(t, string(resp.Payload), "awaiting_review")
	})
}

func TestProposeEnvironmentSetupRegistrationRequiresEnabledService(t *testing.T) {
	h := &Handlers{environmentSetup: &fakeEnvironmentSetupService{enabled: false}, logger: testLogger(t)}
	dispatcher := ws.NewDispatcher()
	h.registerEnvironmentSetupHandlers(dispatcher)
	assert.False(t, dispatcher.HasHandler(ws.ActionMCPProposeEnvironmentSetup))
	h.environmentSetup = &fakeEnvironmentSetupService{enabled: true}
	h.registerEnvironmentSetupHandlers(dispatcher)
	assert.True(t, dispatcher.HasHandler(ws.ActionMCPProposeEnvironmentSetup))
}
