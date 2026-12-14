package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/lifecycle"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	ws "github.com/kdlbs/kandev/apps/backend/pkg/websocket"
)

func TestSetModeDoesNotPersistAfterRouteSwitch(t *testing.T) {
	setterStarted := make(chan struct{})
	releaseSetter := make(chan struct{})
	var releaseOnce sync.Once
	release := func() { releaseOnce.Do(func() { close(releaseSetter) }) }
	t.Cleanup(release)
	client := startConfigurationAgentctlStream(t, func(request ws.Message, connection *websocket.Conn) {
		close(setterStarted)
		<-releaseSetter
		response, err := ws.NewResponse(request.ID, request.Action, map[string]any{
			"requested": "build", "effective": "build", "confirmed": true,
		})
		if err != nil {
			t.Errorf("create setter response: %v", err)
			return
		}
		if err := connection.WriteJSON(response); err != nil {
			t.Errorf("write setter response: %v", err)
		}
	})

	log := processConfigurationTestLogger(t)
	session := &models.TaskSession{
		ID: "session-stale-mode", TaskID: "task-stale-mode", State: models.TaskSessionStateIdle,
		ExecutionProfileID: "candidate-a", RouteGeneration: 1,
		Metadata: map[string]interface{}{
			models.SessionMetaKeySessionMode: "build",
			models.SessionMetaKeyRuntimeConfigOverrides: models.SessionRuntimeConfig{
				Mode: "build", Model: "model-a", ConfigOptions: map[string]string{"reasoning_effort": "high"},
			},
		},
	}
	repo := &mockRepository{sessions: map[string]*models.TaskSession{session.ID: session}}
	svc := processConfigurationService(repo, repo, log)
	lifecycleMgr := newLifecycleManager(t, log)
	execution := (&lifecycle.ExecutorInstance{InstanceID: "exec-stale-mode", Client: client}).ToAgentExecution(
		&lifecycle.ExecutorCreateRequest{SessionID: session.ID, TaskID: session.TaskID, AgentProfileID: "candidate-a"},
	)
	execution.ACPSessionID = "acp-session"
	setHandlerExecutionInitialized(t, execution)
	addExecution(t, lifecycleMgr, execution)
	router := newProcessStopRouter(t, svc, lifecycleMgr, log)
	request := httptest.NewRequest(http.MethodPost,
		"/api/v1/task-sessions/session-stale-mode/set-mode", strings.NewReader(`{"mode_id":"build"}`))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	requestDone := make(chan struct{})
	go func() {
		router.ServeHTTP(response, request)
		close(requestDone)
	}()

	select {
	case <-setterStarted:
	case <-time.After(5 * time.Second):
		t.Fatal("mode setter did not start")
	}

	// The old provider call is still pending while the route claims its successor.
	session.ExecutionProfileID = "candidate-b"
	session.RouteGeneration = 2
	delete(session.Metadata, models.SessionMetaKeySessionMode)
	overrides, _ := models.LoadSessionRuntimeConfigOverrides(session.Metadata)
	overrides.Mode = ""
	session.Metadata[models.SessionMetaKeyRuntimeConfigOverrides] = overrides
	release()

	select {
	case <-requestDone:
	case <-time.After(5 * time.Second):
		t.Fatal("mode request did not complete")
	}
	if response.Code != http.StatusConflict {
		t.Fatalf("status = %d, want 409: %s", response.Code, response.Body.String())
	}
	var payload sessionConfigurationHTTPResponse
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if payload.ConfigurationResult.Status != "unconfirmed" {
		t.Fatalf("configuration_result = %+v, want unconfirmed stale-route result", payload.ConfigurationResult)
	}
	if _, ok := session.Metadata[models.SessionMetaKeySessionMode]; ok {
		t.Fatalf("stale mode restored session mode: %#v", session.Metadata)
	}
	overrides, _ = models.LoadSessionRuntimeConfigOverrides(session.Metadata)
	if overrides.Mode != "" || overrides.Model != "model-a" || overrides.ConfigOptions["reasoning_effort"] != "high" {
		t.Fatalf("runtime overrides = %+v, want mode cleared with other values retained", overrides)
	}
}
