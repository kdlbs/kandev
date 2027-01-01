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
	gotTask string
	gotSess string
	input   environmentsetup.ProposalInput
	view    *environmentsetup.TaskEnvironmentSetupView
	err     error
}

func (f *fakeEnvironmentSetupService) SubmitProposal(ctx context.Context, taskID, sessionID string, input environmentsetup.ProposalInput) (*environmentsetup.RevisionView, error) {
	f.gotTask, f.gotSess, f.input = taskID, sessionID, input
	if f.err != nil {
		return nil, f.err
	}
	return &environmentsetup.RevisionView{ID: "rev-1"}, nil
}

func (f *fakeEnvironmentSetupService) GetTaskEnvironmentSetup(_ context.Context, taskID, sessionID string) (*environmentsetup.TaskEnvironmentSetupView, error) {
	f.gotTask, f.gotSess = taskID, sessionID
	return f.view, nil
}

func TestProposeEnvironmentSetupHandlerUsesPrincipalAndRejectsOtherTask(t *testing.T) {
	svc := &fakeEnvironmentSetupService{}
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
			"summary":        "Install tools",
			"shared_script":  "mise install go",
			"prepare_script": "mise install node",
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
		assert.Equal(t, "mise install node", *svc.input.PrepareScript)
		assert.Equal(t, []taskmodels.EnvironmentSetupRequiredSecret{{Key: "NPM_TOKEN", Purpose: "Install packages"}}, svc.input.RequiredSecrets)
		assert.Contains(t, string(resp.Payload), "awaiting_review")
	})
}

func TestProposeEnvironmentSetupRegistrationRequiresService(t *testing.T) {
	h := &Handlers{logger: testLogger(t)}
	dispatcher := ws.NewDispatcher()
	h.registerEnvironmentSetupHandlers(dispatcher)
	assert.False(t, dispatcher.HasHandler(ws.ActionMCPProposeEnvironmentSetup))
	h.environmentSetup = &fakeEnvironmentSetupService{}
	h.registerEnvironmentSetupHandlers(dispatcher)
	assert.True(t, dispatcher.HasHandler(ws.ActionMCPProposeEnvironmentSetup))
	assert.True(t, dispatcher.HasHandler("mcp.get_environment_setup"))
}

func TestProposeEnvironmentSetupHandlerReturnsConflictCodes(t *testing.T) {
	for _, test := range []struct {
		name string
		err  error
		code string
	}{
		{name: "active revision changed", err: taskmodels.ErrEnvironmentSetupRevisionChanged, code: "revision_changed"},
		{name: "active run", err: taskmodels.ErrEnvironmentSetupRunActive, code: "run_active"},
		{name: "running check", err: taskmodels.ErrEnvironmentSetupCheckRunning, code: "check_running"},
		{name: "open proposal", err: taskmodels.ErrEnvironmentSetupProposalOpen, code: "proposal_open"},
	} {
		t.Run(test.name, func(t *testing.T) {
			svc := &fakeEnvironmentSetupService{err: test.err}
			h := &Handlers{environmentSetup: svc, logger: testLogger(t)}
			msg := makeWSMessage(t, ws.ActionMCPProposeEnvironmentSetup, map[string]interface{}{})
			ctx := mcpscope.WithPrincipal(context.Background(), mcpscope.Principal{
				CallerTaskID: "task-1", CallerSessionID: "session-1",
			})
			response, err := h.handleProposeEnvironmentSetup(ctx, msg)
			require.NoError(t, err)
			assert.Equal(t, ws.MessageTypeError, response.Type)
			assert.Contains(t, string(response.Payload), test.code)
		})
	}
}

func TestProposeEnvironmentSetupHandlerAcceptsPrepareScriptOnly(t *testing.T) {
	svc := &fakeEnvironmentSetupService{}
	h := &Handlers{environmentSetup: svc, logger: testLogger(t)}
	msg := makeWSMessage(t, ws.ActionMCPProposeEnvironmentSetup, map[string]interface{}{
		"prepare_script": "echo approved prepare",
	})
	ctx := mcpscope.WithPrincipal(context.Background(), mcpscope.Principal{
		CallerTaskID: "task-1", CallerSessionID: "session-1",
	})
	response, err := h.handleProposeEnvironmentSetup(ctx, msg)
	require.NoError(t, err)
	assert.Equal(t, ws.MessageTypeResponse, response.Type)
	if svc.input.PrepareScript == nil || *svc.input.PrepareScript != "echo approved prepare" || len(svc.input.Repositories) != 0 {
		t.Fatalf("prepare-only input = %+v", svc.input)
	}
}

func TestGetEnvironmentSetupHandlerUsesPrincipal(t *testing.T) {
	svc := &fakeEnvironmentSetupService{view: &environmentsetup.TaskEnvironmentSetupView{SharedScript: "echo saved"}}
	h := &Handlers{environmentSetup: svc, logger: testLogger(t)}
	msg := makeWSMessage(t, "mcp.get_environment_setup", map[string]interface{}{"task_id": "forged-task", "profile_id": "forged-profile"})
	ctx := mcpscope.WithPrincipal(context.Background(), mcpscope.Principal{
		CallerTaskID: "task-1", CallerSessionID: "session-1",
	})
	resp, err := h.handleGetEnvironmentSetup(ctx, msg)
	require.NoError(t, err)
	require.NotNil(t, resp)
	assert.Equal(t, ws.MessageTypeResponse, resp.Type)
	assert.Equal(t, "task-1", svc.gotTask)
	assert.Equal(t, "session-1", svc.gotSess)
	assert.Contains(t, string(resp.Payload), "echo saved")
}

func TestGetEnvironmentSetupHandlerRequiresPrincipal(t *testing.T) {
	h := &Handlers{environmentSetup: &fakeEnvironmentSetupService{}, logger: testLogger(t)}
	msg := makeWSMessage(t, "mcp.get_environment_setup", map[string]interface{}{})
	resp, err := h.handleGetEnvironmentSetup(context.Background(), msg)
	require.NoError(t, err)
	require.NotNil(t, resp)
	assert.Equal(t, ws.MessageTypeError, resp.Type)
}
