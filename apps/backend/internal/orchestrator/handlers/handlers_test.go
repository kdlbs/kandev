package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/orchestrator"
	"github.com/kandev/kandev/internal/worktree"
	ws "github.com/kandev/kandev/pkg/websocket"
	"github.com/stretchr/testify/require"
)

func setupOrchestratorHandlers(t *testing.T) *Handlers {
	t.Helper()
	log, err := logger.NewLogger(logger.LoggingConfig{
		Level:      "error",
		Format:     "console",
		OutputPath: "stderr",
	})
	require.NoError(t, err)
	return NewHandlers(&orchestrator.Service{}, log)
}

func TestWsRecoverSessionCancelRetryReportsServiceResult(t *testing.T) {
	handlers := setupOrchestratorHandlers(t)
	response, err := handlers.wsRecoverSession(context.Background(), createTestMessage(t, ws.ActionSessionRecover, map[string]interface{}{
		"task_id":    "t1",
		"session_id": "s1",
		"action":     "cancel_retry",
	}))
	require.NoError(t, err)

	var payload struct {
		Cancelled bool `json:"cancelled"`
	}
	require.NoError(t, json.Unmarshal(response.Payload, &payload))
	require.False(t, payload.Cancelled)
}

func TestWsRecoverWorkspaceInventoryRequiresIdempotencyKeyBeforeServiceAccess(t *testing.T) {
	handlers := setupOrchestratorHandlers(t)
	response, err := handlers.wsRecoverSession(context.Background(), createTestMessage(t, ws.ActionSessionRecover, map[string]interface{}{
		"task_id": "t1", "session_id": "s1", "action": "repair_workspace_inventory",
	}))
	require.NoError(t, err)
	payload := parseError(t, response)
	require.Equal(t, ws.ErrorCodeValidation, payload.Code)
}

func TestWSRouteActionReportsNonDynamicProfileAsValidation(t *testing.T) {
	service := &orchestrator.Service{}
	service.SetRouteActionHandler(func(context.Context, orchestrator.RouteActionRequest) (*orchestrator.RouteActionResult, error) {
		return nil, orchestrator.ErrRouteActionRequiresDynamicProfile
	})
	handlers := setupOrchestratorHandlers(t)
	handlers.service = service

	response, err := handlers.wsRouteAction(context.Background(), createTestMessage(t, ws.ActionSessionRouteAction, map[string]interface{}{
		"session_id": "session-1",
		"action":     string(orchestrator.RouteActionRetry),
	}))
	require.NoError(t, err)
	payload := parseError(t, response)
	require.Equal(t, ws.ErrorCodeValidation, payload.Code)
	require.Equal(t, orchestrator.ErrRouteActionRequiresDynamicProfile.Error(), payload.Message)
}

func TestMaterializedRouteProfileChangeReportsValidation(t *testing.T) {
	msg := createTestMessage(t, ws.ActionSessionLaunch, map[string]interface{}{})
	response, err := materializedRouteProfileChangeResponse(msg, orchestrator.ErrMaterializedRouteProfileChange)
	require.NoError(t, err)
	require.NotNil(t, response)
	payload := parseError(t, response)
	require.Equal(t, ws.ErrorCodeValidation, payload.Code)
	require.Equal(t, orchestrator.ErrMaterializedRouteProfileChange.Error(), payload.Message)

	response, err = materializedRouteProfileChangeResponse(msg, errors.New("unrelated launch failure"))
	require.NoError(t, err)
	require.Nil(t, response)
}

func TestWsRecoverSessionValidatesSettingsPolicyAndOriginalAction(t *testing.T) {
	handlers := setupOrchestratorHandlers(t)
	tests := []struct {
		name   string
		action string
		policy string
	}{
		{name: "unsupported policy", action: "resume", policy: "future_policy"},
		{name: "runtime retry alias", action: "runtime_retry", policy: "provider_restored"},
		{name: "inventory repair", action: "repair_workspace_inventory", policy: "provider_restored"},
		{name: "branch replacement", action: "resume_new_branch", policy: "provider_restored"},
		{name: "cancel retry", action: "cancel_retry", policy: "provider_restored"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			response, err := handlers.wsRecoverSession(context.Background(), createTestMessage(t, ws.ActionSessionRecover, map[string]interface{}{
				"task_id":         "task-1",
				"session_id":      "session-1",
				"action":          tt.action,
				"settings_policy": tt.policy,
				"idempotency_key": "inventory-repair",
			}))
			require.NoError(t, err)
			require.Equal(t, ws.ErrorCodeValidation, parseError(t, response).Code)
		})
	}
}

func TestWSForkConversationRequiresIdentityAndMapsServiceError(t *testing.T) {
	log, err := logger.NewLogger(logger.LoggingConfig{Level: "error", Format: "console", OutputPath: "stderr"})
	require.NoError(t, err)
	handlers := NewHandlers(&orchestrator.Service{}, log)

	missing := createTestMessage(t, ws.ActionSessionFork, map[string]interface{}{"task_id": "task-1"})
	response, err := handlers.wsForkConversation(context.Background(), missing)
	require.NoError(t, err)
	require.Equal(t, ws.ErrorCodeValidation, parseError(t, response).Code)

	valid := createTestMessage(t, ws.ActionSessionFork, map[string]interface{}{
		"task_id": "task-1", "session_id": "session-1", "turn_id": "turn-1",
		"request_id": "7e9d7199-15bd-4fe3-897c-0861314a4be2",
	})
	response, err = handlers.wsForkConversation(context.Background(), valid)
	require.NoError(t, err)
	require.Equal(t, ws.ErrorCodeInternalError, parseError(t, response).Code)
}

func TestBranchRecoveryConflictResponsePreservesRecoveryDetails(t *testing.T) {
	msg := createTestMessage(t, ws.ActionSessionRecover, map[string]interface{}{})
	err := &orchestrator.BranchRecoveryError{
		Cause:          errors.New("branch is gone"),
		SessionID:      "session-1",
		RepositoryID:   "repo-1",
		OriginalBranch: "feature/lost",
		BaseBranch:     "main",
	}

	response, responseErr := branchRecoveryConflictResponse(msg, err)
	require.NoError(t, responseErr)
	require.NotNil(t, response)
	payload := parseError(t, response)
	require.Equal(t, ws.ErrorCodeConflict, payload.Code)
	require.Equal(t, "feature/lost", payload.Details["original_branch"])
	require.Equal(t, "main", payload.Details["base_branch"])
	require.Equal(t, "resume_new_branch", payload.Details["recovery_action"])
}

func TestRecoveryInspectionConflictResponseIsSanitized(t *testing.T) {
	msg := createTestMessage(t, ws.ActionSessionRecover, map[string]interface{}{})
	err := &worktree.RecoveryInspectionContentionError{}

	response, responseErr := recoveryInspectionConflictResponse(msg, err)
	require.NoError(t, responseErr)
	require.NotNil(t, response)
	payload := parseError(t, response)
	require.Equal(t, ws.ErrorCodeConflict, payload.Code)
	require.Equal(t, "workspace recovery inspection is busy", payload.Message)
	require.Equal(t, "recovery_inspection_busy", payload.Details["kind"])

	joined := errors.Join(err, errors.New("lifecycle cleanup failed"))
	response, responseErr = recoveryInspectionConflictResponse(msg, joined)
	require.NoError(t, responseErr)
	require.Nil(t, response, "joined lifecycle failures must use normal failure handling")
}

func TestSessionRecoveryGuardConflictResponseMapsRetryableToConflict(t *testing.T) {
	msg := createTestMessage(t, ws.ActionSessionLaunch, map[string]interface{}{})
	err := &orchestrator.SessionRecoveryGuardError{
		Cause:     errors.New("session is guarded pending recovery"),
		SessionID: "session-1",
		Retryable: true,
		Reason:    "executor_plugin_unavailable",
	}

	response, responseErr := sessionRecoveryGuardConflictResponse(msg, err)
	require.NoError(t, responseErr)
	require.NotNil(t, response)
	payload := parseError(t, response)
	require.Equal(t, ws.ErrorCodeConflict, payload.Code)
	require.Equal(t, "session_recovery_in_progress", payload.Details["kind"])
	require.Equal(t, true, payload.Details["retryable"])
	require.Equal(t, "session-1", payload.Details["session_id"])
	require.Equal(t, "executor_plugin_unavailable", payload.Details["reason"])
}

func TestSessionRecoveryGuardConflictResponseMapsNonRetryableToUnavailable(t *testing.T) {
	msg := createTestMessage(t, ws.ActionSessionLaunch, map[string]interface{}{})
	err := &orchestrator.SessionRecoveryGuardError{
		Cause:     errors.New("session has an unstoppable agent from a prior launch"),
		SessionID: "session-2",
		Retryable: false,
	}

	response, responseErr := sessionRecoveryGuardConflictResponse(msg, err)
	require.NoError(t, responseErr)
	require.NotNil(t, response)
	payload := parseError(t, response)
	require.Equal(t, ws.ErrorCodeUnavailable, payload.Code)
	require.Equal(t, "session_recovery_unstoppable", payload.Details["kind"])
	require.Equal(t, false, payload.Details["retryable"])
	require.Equal(t, "session-2", payload.Details["session_id"])
}

func TestSessionRecoveryGuardConflictResponseIgnoresUnrelatedError(t *testing.T) {
	msg := createTestMessage(t, ws.ActionSessionLaunch, map[string]interface{}{})

	response, responseErr := sessionRecoveryGuardConflictResponse(msg, errors.New("boom"))

	require.NoError(t, responseErr)
	require.Nil(t, response)
}

type restoreRequiredTestError struct {
	reason string
}

func (e restoreRequiredTestError) Error() string { return "restore is required" }

func (e restoreRequiredTestError) RecoveryReason() string { return e.reason }

func TestRestoreRequiredRecoveryResponseExposesBoundedContinuationDetails(t *testing.T) {
	msg := createTestMessage(t, ws.ActionSessionRecover, map[string]interface{}{})
	response, responseErr := restoreRequiredRecoveryResponse(msg, restoreRequiredTestError{
		reason: "native_state_missing",
	}, "session-1")
	require.NoError(t, responseErr)
	require.NotNil(t, response)
	payload := parseError(t, response)
	require.Equal(t, ws.ErrorCodeConflict, payload.Code)
	require.Equal(t, "session_restore_required", payload.Details["kind"])
	require.Equal(t, "continue_from_history", payload.Details["recovery_action"])
	require.Equal(t, "native_state_missing", payload.Details["reason"])
	require.Equal(t, "session-1", payload.Details["session_id"])
}

func TestRestoreRequiredRecoveryResponseDoesNotExposeUnboundedReasons(t *testing.T) {
	msg := createTestMessage(t, ws.ActionSessionRecover, map[string]interface{}{})
	response, responseErr := restoreRequiredRecoveryResponse(msg, restoreRequiredTestError{
		reason: "transport_failure",
	}, "session-1")
	require.NoError(t, responseErr)
	require.Nil(t, response)
}

func TestWsEnsureSessionRequestParsesAutoStartOverride(t *testing.T) {
	tests := []struct {
		name      string
		payload   map[string]interface{}
		wantSet   bool
		wantValue bool
	}{
		{name: "absent auto_start stays nil", payload: map[string]interface{}{"task_id": "t1"}, wantSet: false},
		{name: "auto_start false parses", payload: map[string]interface{}{"task_id": "t1", "auto_start": false}, wantSet: true, wantValue: false},
		{name: "auto_start true parses", payload: map[string]interface{}{"task_id": "t1", "auto_start": true}, wantSet: true, wantValue: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			msg := createTestMessage(t, ws.ActionSessionEnsure, tt.payload)
			var req wsEnsureSessionRequest
			require.NoError(t, msg.ParsePayload(&req))
			if tt.wantSet {
				require.NotNil(t, req.AutoStart, "auto_start should be set")
				require.Equal(t, tt.wantValue, *req.AutoStart)
			} else {
				require.Nil(t, req.AutoStart, "auto_start should be absent")
			}
		})
	}
}

func TestWsRespondToPermissionRequiresTaskAndRequestIdentity(t *testing.T) {
	handlers := setupOrchestratorHandlers(t)
	for _, test := range []struct {
		name    string
		payload map[string]any
		want    string
	}{
		{
			name: "missing task",
			payload: map[string]any{
				"session_id": "session-1", "request_id": "request-1", "pending_id": "pending-1", "option_id": "allow-once",
			},
			want: "task_id is required",
		},
		{
			name: "missing request generation",
			payload: map[string]any{
				"task_id": "task-1", "session_id": "session-1", "pending_id": "pending-1", "option_id": "allow-once",
			},
			want: "request_id is required",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			response, err := handlers.wsRespondToPermission(context.Background(), createTestMessage(t, ws.ActionPermissionRespond, test.payload))
			require.NoError(t, err)
			var payload ws.ErrorPayload
			require.NoError(t, json.Unmarshal(response.Payload, &payload))
			require.Equal(t, ws.ErrorCodeValidation, payload.Code)
			require.Equal(t, test.want, payload.Message)
		})
	}
}

func TestWsRecoverRelocationRequiresErrorStampBeforeServiceAccess(t *testing.T) {
	handlers := setupOrchestratorHandlers(t)
	response, err := handlers.wsRecoverSession(context.Background(), createTestMessage(t, ws.ActionSessionRecover, map[string]interface{}{
		"task_id": "t1", "session_id": "s1", "action": "relocate_and_resume",
	}))
	require.NoError(t, err)
	payload := parseError(t, response)
	require.Equal(t, ws.ErrorCodeValidation, payload.Code)
	require.Contains(t, payload.Message, "error_stamp")
}

func TestAdHocValidation(t *testing.T) {
	h := setupOrchestratorHandlers(t)
	for key, value := range map[string]any{"auto_start": true, "session_id": "s", "workflow_step_id": "w", "activation_source": "session_open", "intent": "resume", "recovery_action": "fresh_start"} {
		response, err := h.wsLaunchSession(t.Context(), createTestMessage(t, "session.launch", map[string]any{"task_id": "task", "ad_hoc": true, key: value}))
		require.NoError(t, err)
		require.Equal(t, ws.ErrorCodeValidation, parseError(t, response).Code, key)
	}
}

func TestAdHocLaunchErrorsUseValidationCode(t *testing.T) {
	for _, err := range []error{
		orchestrator.ErrInvalidAdHocLaunch,
		orchestrator.ErrAdHocOfficeSessionUnsupported,
	} {
		require.True(t, isLaunchValidationError(err), err.Error())
	}
	require.False(t, isLaunchValidationError(errors.New("unexpected launch failure")))
}
