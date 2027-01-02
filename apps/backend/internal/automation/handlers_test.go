package automation

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/authz"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	taskservice "github.com/kandev/kandev/internal/task/service"
	ws "github.com/kandev/kandev/pkg/websocket"
)

func newTestService(t *testing.T) *Service {
	t.Helper()
	store := setupTestStore(t)
	log, err := logger.NewFromZap(zap.NewNop())
	if err != nil {
		t.Fatal(err)
	}
	eb := bus.NewMemoryEventBus(log)
	return NewService(store, eb, log)
}

func TestCreateAutomationResponse_IncludesWebhookSecret(t *testing.T) {
	// Mirrors the WS create flow: the server should return the plaintext
	// webhook secret exactly once, so the UI can show it to the user.
	svc := newTestService(t)
	log, _ := logger.NewFromZap(zap.NewNop())
	ctx := context.Background()

	req, err := ws.NewRequest("req-1", ws.ActionAutomationCreate, &CreateAutomationRequest{
		WorkspaceID:       "ws-1",
		Name:              "with secret",
		WorkflowID:        "wf-1",
		WorkflowStepID:    "step-1",
		AgentProfileID:    "agent-1",
		ExecutorProfileID: "exec-1",
	})
	if err != nil {
		t.Fatal(err)
	}

	resp, err := wsCreate(svc, log)(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Type != ws.MessageTypeResponse {
		t.Fatalf("expected response, got %v: %s", resp.Type, string(resp.Payload))
	}

	var got CreateAutomationResponse
	if err := json.Unmarshal(resp.Payload, &got); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if got.Automation == nil {
		t.Fatalf("expected automation in response, got %+v", got)
	}
	if got.ID == "" {
		t.Fatalf("expected non-empty automation id, got %+v", got)
	}
	if got.WebhookSecret == "" {
		t.Fatal("expected non-empty webhook secret in create response")
	}
}

func TestWsRevealWebhookSecret_Roundtrip(t *testing.T) {
	svc := newTestService(t)
	log, _ := logger.NewFromZap(zap.NewNop())
	ctx := context.Background()

	a, err := svc.CreateAutomation(ctx, &CreateAutomationRequest{
		WorkspaceID:       "ws-1",
		Name:              "reveal me",
		WorkflowID:        "wf-1",
		WorkflowStepID:    "step-1",
		AgentProfileID:    "agent-1",
		ExecutorProfileID: "exec-1",
	})
	if err != nil {
		t.Fatal(err)
	}

	req, _ := ws.NewRequest("req-1", ws.ActionAutomationWebhookRevealSecret, map[string]any{"id": a.ID, "workspace_id": "ws-1"})
	resp, err := wsRevealWebhookSecret(svc, log)(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Type != ws.MessageTypeResponse {
		t.Fatalf("expected response, got %v: %s", resp.Type, string(resp.Payload))
	}

	var got RevealWebhookSecretResponse
	if err := json.Unmarshal(resp.Payload, &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if got.WebhookSecret == "" {
		t.Fatal("expected non-empty webhook secret")
	}
	// The reveal must return the same secret that the store generated —
	// otherwise the user's copy from the create response would stop working.
	if got.WebhookSecret != a.WebhookSecret {
		t.Errorf("reveal returned a different secret than create: reveal=%q create=%q", got.WebhookSecret, a.WebhookSecret)
	}
}

func TestWsRevealWebhookSecret_NotFound(t *testing.T) {
	svc := newTestService(t)
	log, _ := logger.NewFromZap(zap.NewNop())
	ctx := context.Background()

	req, _ := ws.NewRequest("req-1", ws.ActionAutomationWebhookRevealSecret, map[string]any{"id": "does-not-exist", "workspace_id": "ws-1"})
	resp, err := wsRevealWebhookSecret(svc, log)(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Type != ws.MessageTypeError {
		t.Fatalf("expected error response, got %v: %s", resp.Type, string(resp.Payload))
	}

	var ep ws.ErrorPayload
	if err := json.Unmarshal(resp.Payload, &ep); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if ep.Code != ws.ErrorCodeNotFound {
		t.Errorf("expected NOT_FOUND, got %q", ep.Code)
	}
}

func TestWsRevealWebhookSecret_RequiresID(t *testing.T) {
	svc := newTestService(t)
	log, _ := logger.NewFromZap(zap.NewNop())
	ctx := context.Background()

	req, _ := ws.NewRequest("req-1", ws.ActionAutomationWebhookRevealSecret, map[string]any{})
	resp, err := wsRevealWebhookSecret(svc, log)(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Type != ws.MessageTypeError {
		t.Fatalf("expected error, got %v: %s", resp.Type, string(resp.Payload))
	}
	var ep ws.ErrorPayload
	if err := json.Unmarshal(resp.Payload, &ep); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if ep.Code != ws.ErrorCodeBadRequest {
		t.Errorf("expected BAD_REQUEST, got %q", ep.Code)
	}
}

func TestWsRevealWebhookSecret_RejectsCrossWorkspace(t *testing.T) {
	svc := newTestService(t)
	log, _ := logger.NewFromZap(zap.NewNop())
	ctx := context.Background()

	// Create automation in workspace A.
	a, err := svc.CreateAutomation(ctx, &CreateAutomationRequest{
		WorkspaceID:       "ws-A",
		Name:              "workspace A automation",
		WorkflowID:        "wf-1",
		WorkflowStepID:    "step-1",
		AgentProfileID:    "agent-1",
		ExecutorProfileID: "exec-1",
	})
	if err != nil {
		t.Fatal(err)
	}

	// Attempt to reveal using workspace B's id — must return NOT_FOUND, not the secret.
	req, _ := ws.NewRequest("req-1", ws.ActionAutomationWebhookRevealSecret, map[string]any{"id": a.ID, "workspace_id": "ws-B"})
	resp, err := wsRevealWebhookSecret(svc, log)(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Type != ws.MessageTypeError {
		t.Fatalf("expected error response for cross-workspace reveal, got %v: %s", resp.Type, string(resp.Payload))
	}

	var ep ws.ErrorPayload
	if err := json.Unmarshal(resp.Payload, &ep); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if ep.Code != ws.ErrorCodeNotFound {
		t.Errorf("expected NOT_FOUND to avoid disclosing existence, got %q", ep.Code)
	}
}

func TestWsRevealWebhookSecretMapsWorkspaceNotFound(t *testing.T) {
	svc := newTestService(t)
	log, _ := logger.NewFromZap(zap.NewNop())
	a, err := svc.CreateAutomation(context.Background(), &CreateAutomationRequest{
		WorkspaceID: "ws-hidden", Name: "hidden automation", WorkflowID: "wf-1", WorkflowStepID: "step-1",
		AgentProfileID: "agent-1", ExecutorProfileID: "exec-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	svc.SetWorkspaceScopeAuthorizer(func(context.Context, string, authz.Scope) error {
		return repoerrors.ErrWorkspaceNotFound
	})
	req, _ := ws.NewRequest("req-1", ws.ActionAutomationWebhookRevealSecret, map[string]any{
		"id": a.ID, "workspace_id": a.WorkspaceID,
	})
	resp, err := wsRevealWebhookSecret(svc, log)(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	var payload ws.ErrorPayload
	if err := resp.ParsePayload(&payload); err != nil {
		t.Fatal(err)
	}
	if resp.Type != ws.MessageTypeError || payload.Code != ws.ErrorCodeNotFound || payload.Message != "automation not found" {
		t.Fatalf("reveal response = %s %s, want generic not-found", payload.Code, payload.Message)
	}
}

func TestWsRevealWebhookSecretSanitizesUnknownErrors(t *testing.T) {
	svc := newTestService(t)
	log, _ := logger.NewFromZap(zap.NewNop())
	a, err := svc.CreateAutomation(context.Background(), &CreateAutomationRequest{
		WorkspaceID: "ws-secret", Name: "secret automation", WorkflowID: "wf-1", WorkflowStepID: "step-1",
		AgentProfileID: "agent-1", ExecutorProfileID: "exec-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	svc.SetWorkspaceScopeAuthorizer(func(context.Context, string, authz.Scope) error {
		return errors.New("storage detail private-secret-value")
	})
	req, _ := ws.NewRequest("req-1", ws.ActionAutomationWebhookRevealSecret, map[string]any{
		"id": a.ID, "workspace_id": a.WorkspaceID,
	})
	resp, err := wsRevealWebhookSecret(svc, log)(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Type != ws.MessageTypeError || strings.Contains(string(resp.Payload), "private-secret-value") {
		t.Fatalf("reveal response leaked internal failure: %s", string(resp.Payload))
	}
	var payload ws.ErrorPayload
	if err := resp.ParsePayload(&payload); err != nil {
		t.Fatal(err)
	}
	if payload.Code != ws.ErrorCodeInternalError || payload.Message != "failed to load webhook secret" {
		t.Fatalf("reveal response = %s %s, want sanitized internal error", payload.Code, payload.Message)
	}
}

func TestWsDeleteRun_DeletesRun(t *testing.T) {
	svc := newTestService(t)
	log, _ := logger.NewFromZap(zap.NewNop())
	ctx := context.Background()

	// Create an automation and a run.
	a := &Automation{WorkspaceID: "ws-1", Name: "X", WorkflowID: "wf-1", WorkflowStepID: "s-1", Enabled: true}
	if err := svc.store.CreateAutomation(ctx, a); err != nil {
		t.Fatal(err)
	}
	run := &AutomationRun{
		AutomationID: a.ID,
		TriggerType:  TriggerTypeScheduled,
		Status:       RunStatusSkipped,
		TriggerData:  json.RawMessage(`{}`),
	}
	if err := svc.store.CreateRun(ctx, run); err != nil {
		t.Fatal(err)
	}

	req, err := ws.NewRequest("req-del", ws.ActionAutomationRunDelete, map[string]string{"run_id": run.ID, "workspace_id": "ws-1"})
	if err != nil {
		t.Fatal(err)
	}
	resp, err := wsDeleteRun(svc, log)(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Type != ws.MessageTypeResponse {
		t.Fatalf("expected response, got %v: %s", resp.Type, string(resp.Payload))
	}

	// Run should be gone.
	got, _ := svc.store.GetRun(ctx, run.ID)
	if got != nil {
		t.Error("expected run to be deleted")
	}
}

func TestWsDeleteRun_RequiresRunID(t *testing.T) {
	svc := newTestService(t)
	log, _ := logger.NewFromZap(zap.NewNop())
	ctx := context.Background()

	req, err := ws.NewRequest("req-1", ws.ActionAutomationRunDelete, map[string]string{"workspace_id": "ws-1"})
	if err != nil {
		t.Fatal(err)
	}
	resp, err := wsDeleteRun(svc, log)(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	var ep struct {
		Code string `json:"code"`
	}
	_ = json.Unmarshal(resp.Payload, &ep)
	if ep.Code != ws.ErrorCodeBadRequest {
		t.Errorf("expected BAD_REQUEST, got %q", ep.Code)
	}
}

func TestWsDeleteRun_RequiresWorkspaceID(t *testing.T) {
	svc := newTestService(t)
	log, _ := logger.NewFromZap(zap.NewNop())
	ctx := context.Background()

	req, err := ws.NewRequest("req-1", ws.ActionAutomationRunDelete, map[string]string{"run_id": "run-1"})
	if err != nil {
		t.Fatal(err)
	}
	resp, err := wsDeleteRun(svc, log)(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	var ep ws.ErrorPayload
	_ = json.Unmarshal(resp.Payload, &ep)
	if ep.Code != ws.ErrorCodeBadRequest {
		t.Errorf("expected BAD_REQUEST, got %q", ep.Code)
	}
}

func TestWsDeleteRun_RejectsCrossWorkspace(t *testing.T) {
	svc := newTestService(t)
	log, _ := logger.NewFromZap(zap.NewNop())
	ctx := context.Background()

	// Run belongs to an automation in workspace A.
	a := &Automation{WorkspaceID: "ws-A", Name: "X", WorkflowID: "wf-1", WorkflowStepID: "s-1", Enabled: true}
	if err := svc.store.CreateAutomation(ctx, a); err != nil {
		t.Fatal(err)
	}
	run := &AutomationRun{
		AutomationID: a.ID,
		TriggerType:  TriggerTypeScheduled,
		Status:       RunStatusSkipped,
		TriggerData:  json.RawMessage(`{}`),
	}
	if err := svc.store.CreateRun(ctx, run); err != nil {
		t.Fatal(err)
	}

	// A caller in workspace B must not be able to delete it.
	req, _ := ws.NewRequest("req-1", ws.ActionAutomationRunDelete, map[string]any{"run_id": run.ID, "workspace_id": "ws-B"})
	resp, err := wsDeleteRun(svc, log)(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Type != ws.MessageTypeError {
		t.Fatalf("expected error response for cross-workspace delete, got %v: %s", resp.Type, string(resp.Payload))
	}
	var ep ws.ErrorPayload
	if err := json.Unmarshal(resp.Payload, &ep); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if ep.Code != ws.ErrorCodeNotFound {
		t.Errorf("expected NOT_FOUND to avoid disclosing existence, got %q", ep.Code)
	}

	// The run must survive the rejected request.
	got, _ := svc.store.GetRun(ctx, run.ID)
	if got == nil {
		t.Error("run was deleted despite cross-workspace mismatch — regression")
	}
}

func TestWsDeleteAllRuns_ClearsAllRuns(t *testing.T) {
	svc := newTestService(t)
	log, _ := logger.NewFromZap(zap.NewNop())
	ctx := context.Background()

	a := &Automation{WorkspaceID: "ws-1", Name: "Y", WorkflowID: "wf-1", WorkflowStepID: "s-1", Enabled: true}
	if err := svc.store.CreateAutomation(ctx, a); err != nil {
		t.Fatal(err)
	}
	for range 3 {
		if err := svc.store.CreateRun(ctx, &AutomationRun{
			AutomationID: a.ID,
			TriggerType:  TriggerTypeScheduled,
			Status:       RunStatusSkipped,
			TriggerData:  json.RawMessage(`{}`),
		}); err != nil {
			t.Fatal(err)
		}
	}

	req, err := ws.NewRequest("req-all", ws.ActionAutomationRunsDeleteAll, map[string]string{"automation_id": a.ID, "workspace_id": "ws-1"})
	if err != nil {
		t.Fatal(err)
	}
	resp, err := wsDeleteAllRuns(svc, log)(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Type != ws.MessageTypeResponse {
		t.Fatalf("expected response, got %v: %s", resp.Type, string(resp.Payload))
	}

	runs, _ := svc.store.ListRuns(ctx, a.ID, 50)
	if len(runs) != 0 {
		t.Errorf("expected 0 runs after delete-all, got %d", len(runs))
	}
}

func TestWsDeleteAllRuns_RequiresWorkspaceID(t *testing.T) {
	svc := newTestService(t)
	log, _ := logger.NewFromZap(zap.NewNop())
	ctx := context.Background()

	req, err := ws.NewRequest("req-1", ws.ActionAutomationRunsDeleteAll, map[string]string{"automation_id": "auto-1"})
	if err != nil {
		t.Fatal(err)
	}
	resp, err := wsDeleteAllRuns(svc, log)(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	var ep ws.ErrorPayload
	_ = json.Unmarshal(resp.Payload, &ep)
	if ep.Code != ws.ErrorCodeBadRequest {
		t.Errorf("expected BAD_REQUEST, got %q", ep.Code)
	}
}

func TestWsDeleteAllRuns_RejectsCrossWorkspace(t *testing.T) {
	svc := newTestService(t)
	log, _ := logger.NewFromZap(zap.NewNop())
	ctx := context.Background()

	a := &Automation{WorkspaceID: "ws-A", Name: "Y", WorkflowID: "wf-1", WorkflowStepID: "s-1", Enabled: true}
	if err := svc.store.CreateAutomation(ctx, a); err != nil {
		t.Fatal(err)
	}
	if err := svc.store.CreateRun(ctx, &AutomationRun{
		AutomationID: a.ID,
		TriggerType:  TriggerTypeScheduled,
		Status:       RunStatusSkipped,
		TriggerData:  json.RawMessage(`{}`),
	}); err != nil {
		t.Fatal(err)
	}

	req, _ := ws.NewRequest("req-1", ws.ActionAutomationRunsDeleteAll, map[string]any{"automation_id": a.ID, "workspace_id": "ws-B"})
	resp, err := wsDeleteAllRuns(svc, log)(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Type != ws.MessageTypeError {
		t.Fatalf("expected error response for cross-workspace delete-all, got %v: %s", resp.Type, string(resp.Payload))
	}
	var ep ws.ErrorPayload
	if err := json.Unmarshal(resp.Payload, &ep); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if ep.Code != ws.ErrorCodeNotFound {
		t.Errorf("expected NOT_FOUND to avoid disclosing existence, got %q", ep.Code)
	}

	// Runs must survive the rejected request.
	runs, _ := svc.store.ListRuns(ctx, a.ID, 50)
	if len(runs) != 1 {
		t.Errorf("expected the run to survive a rejected cross-workspace delete-all, got %d runs", len(runs))
	}
}

// A manual trigger that the concurrency cap turns away must say so. Before
// this, the handler answered triggered = true for a run that never started,
// so clicking "trigger" on a busy automation looked identical to a fire.
func TestWsManualTrigger_ReportsConcurrencyCapSkip(t *testing.T) {
	svc := newTestService(t)
	log, _ := logger.NewFromZap(zap.NewNop())
	ctx := context.Background()

	a := &Automation{
		WorkspaceID:       "ws-1",
		Name:              "busy",
		WorkflowID:        "wf-1",
		WorkflowStepID:    "s-1",
		Enabled:           true,
		MaxConcurrentRuns: 1,
	}
	if err := svc.store.CreateAutomation(ctx, a); err != nil {
		t.Fatal(err)
	}
	// An in-flight run occupies the only slot.
	if err := svc.store.CreateRun(ctx, &AutomationRun{
		AutomationID: a.ID,
		TriggerType:  TriggerTypeScheduled,
		Status:       RunStatusTaskCreated,
		TaskID:       "task-in-flight",
		TriggerData:  json.RawMessage(`{}`),
	}); err != nil {
		t.Fatal(err)
	}

	req, err := ws.NewRequest("req-trigger", ws.ActionAutomationTrigger, map[string]string{"id": a.ID})
	if err != nil {
		t.Fatal(err)
	}
	resp, err := wsManualTrigger(svc, log)(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Type != ws.MessageTypeResponse {
		t.Fatalf("expected response, got %v: %s", resp.Type, string(resp.Payload))
	}

	var payload struct {
		Triggered bool   `json:"triggered"`
		Skipped   bool   `json:"skipped"`
		Reason    string `json:"reason"`
	}
	if err := json.Unmarshal(resp.Payload, &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Triggered {
		t.Error("expected triggered = false when the cap turned the trigger away")
	}
	if !payload.Skipped {
		t.Error("expected skipped = true")
	}
	if payload.Reason == "" {
		t.Error("expected a reason the caller can show")
	}
}

func TestWsManualTrigger_ReportsAFire(t *testing.T) {
	svc := newTestService(t)
	log, _ := logger.NewFromZap(zap.NewNop())
	ctx := context.Background()

	a := &Automation{
		WorkspaceID:       "ws-1",
		Name:              "idle",
		WorkflowID:        "wf-1",
		WorkflowStepID:    "s-1",
		Enabled:           true,
		MaxConcurrentRuns: 1,
	}
	if err := svc.store.CreateAutomation(ctx, a); err != nil {
		t.Fatal(err)
	}

	req, err := ws.NewRequest("req-trigger", ws.ActionAutomationTrigger, map[string]string{"id": a.ID})
	if err != nil {
		t.Fatal(err)
	}
	resp, err := wsManualTrigger(svc, log)(ctx, req)
	if err != nil {
		t.Fatal(err)
	}

	var payload struct {
		Triggered bool   `json:"triggered"`
		Skipped   bool   `json:"skipped"`
		Reason    string `json:"reason"`
	}
	if err := json.Unmarshal(resp.Payload, &payload); err != nil {
		t.Fatal(err)
	}
	if !payload.Triggered || payload.Skipped {
		t.Fatalf("expected a fire, got triggered=%v skipped=%v reason=%q",
			payload.Triggered, payload.Skipped, payload.Reason)
	}
}

// The Run button stays clickable on a disabled automation. Before this the
// handler answered triggered=true and moved last_triggered_at for a run the
// orchestrator would then discard.
func TestWsManualTrigger_DisabledAutomationIsReportedAsSkipped(t *testing.T) {
	svc := newTestService(t)
	log, _ := logger.NewFromZap(zap.NewNop())
	ctx := context.Background()

	a := &Automation{
		WorkspaceID: "ws-1", Name: "off", WorkflowID: "wf-1", WorkflowStepID: "s-1",
		Enabled: false, MaxConcurrentRuns: 1,
	}
	if err := svc.store.CreateAutomation(ctx, a); err != nil {
		t.Fatal(err)
	}

	req, err := ws.NewRequest("req-disabled", ws.ActionAutomationTrigger, map[string]string{"id": a.ID})
	if err != nil {
		t.Fatal(err)
	}
	resp, err := wsManualTrigger(svc, log)(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	var payload struct {
		Triggered bool   `json:"triggered"`
		Skipped   bool   `json:"skipped"`
		Reason    string `json:"reason"`
	}
	if err := json.Unmarshal(resp.Payload, &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Triggered || !payload.Skipped {
		t.Fatalf("expected a skip, got triggered=%v skipped=%v", payload.Triggered, payload.Skipped)
	}
	if payload.Reason == "" {
		t.Error("expected a reason naming the disabled automation")
	}
	// A run that never happened must not advance the schedule's own clock.
	reloaded, err := svc.store.GetAutomation(ctx, a.ID)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.LastTriggeredAt != nil {
		t.Error("expected last_triggered_at to stay unset for a skipped fire")
	}
}

func TestAutomationMutationHandlersMapForbiddenScope(t *testing.T) {
	svc := newTestService(t)
	log, _ := logger.NewFromZap(zap.NewNop())
	ctx := context.Background()
	a := &Automation{WorkspaceID: "ws-1", Name: "restricted", Enabled: true, WebhookSecret: "secret"}
	if err := svc.store.CreateAutomation(ctx, a); err != nil {
		t.Fatal(err)
	}
	svc.SetWorkspaceAuthorizer(func(context.Context, string) error { return nil })
	svc.SetWorkspaceScopeAuthorizer(func(_ context.Context, workspaceID string, scope authz.Scope) error {
		if workspaceID != a.WorkspaceID || scope != authz.ScopeTaskWrite {
			t.Fatalf("scope authorization called with %q/%q", workspaceID, scope)
		}
		return taskservice.ErrForbidden
	})

	cases := []struct {
		name    string
		request *ws.Message
		handler func(context.Context, *ws.Message) (*ws.Message, error)
	}{
		{
			name:    "manual run",
			request: mustWSRequest(t, ws.ActionAutomationTrigger, map[string]string{"id": a.ID}),
			handler: wsManualTrigger(svc, log),
		},
		{
			name:    "webhook secret",
			request: mustWSRequest(t, ws.ActionAutomationWebhookRevealSecret, map[string]string{"id": a.ID, "workspace_id": a.WorkspaceID}),
			handler: wsRevealWebhookSecret(svc, log),
		},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			response, err := test.handler(ctx, test.request)
			if err != nil {
				t.Fatal(err)
			}
			if response.Type != ws.MessageTypeError {
				t.Fatalf("response type = %q, want error: %s", response.Type, string(response.Payload))
			}
			var payload ws.ErrorPayload
			if err := json.Unmarshal(response.Payload, &payload); err != nil {
				t.Fatal(err)
			}
			if payload.Code != ws.ErrorCodeForbidden {
				t.Fatalf("error code = %q, want FORBIDDEN", payload.Code)
			}
			if strings.Contains(string(response.Payload), a.WebhookSecret) {
				t.Fatal("forbidden response must not expose the secret")
			}
		})
	}
	runs, err := svc.store.ListRuns(ctx, a.ID, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 0 {
		t.Fatalf("forbidden manual run created %d runs", len(runs))
	}
}

func mustWSRequest(t *testing.T, action string, payload any) *ws.Message {
	t.Helper()
	request, err := ws.NewRequest("req-forbidden", action, payload)
	if err != nil {
		t.Fatal(err)
	}
	return request
}

// The editor's own regex accepts expressions robfig/cron rejects. Saving one
// produced an automation that looked scheduled and never fired.
