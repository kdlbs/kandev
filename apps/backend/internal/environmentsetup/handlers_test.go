package environmentsetup

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/kandev/kandev/internal/orchestrator"
	taskmodels "github.com/kandev/kandev/internal/task/models"
)

func TestEnvironmentSetupStartRunHandlerReturnsCreatedBeforeSlowLaunch(t *testing.T) {
	gin.SetMode(gin.TestMode)
	store := &runLaunchTestStore{stubStore: &stubStore{}}
	launchStarted := make(chan struct{})
	releaseLaunch := make(chan struct{})
	var releaseOnce sync.Once
	release := func() { releaseOnce.Do(func() { close(releaseLaunch) }) }
	svc, _ := newRunLaunchTestService(store, launchSessionFunc(func(ctx context.Context, _ *orchestrator.LaunchSessionRequest) (*orchestrator.LaunchSessionResponse, error) {
		close(launchStarted)
		select {
		case <-releaseLaunch:
			return &orchestrator.LaunchSessionResponse{SessionID: "setup-session"}, nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}), time.Minute)
	router := gin.New()
	RegisterRoutes(router, svc, nil)
	server := httptest.NewUnstartedServer(router)
	server.Config.WriteTimeout = 100 * time.Millisecond
	server.Start()
	defer server.Close()
	defer release()

	payload, err := json.Marshal(StartRunRequest{
		Repositories:   []RunRepositoryInput{{RepositoryID: "repo-1"}},
		AgentProfileID: "agent-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	requestDone := make(chan struct {
		status int
		view   RunView
		err    error
	}, 1)
	go func() {
		response, requestErr := http.Post(server.URL+"/api/v1/executor-profiles/profile-1/environment-setup/runs", "application/json", bytes.NewReader(payload))
		if requestErr != nil {
			requestDone <- struct {
				status int
				view   RunView
				err    error
			}{err: requestErr}
			return
		}
		defer func() { _ = response.Body.Close() }()
		var view RunView
		decodeErr := json.NewDecoder(response.Body).Decode(&view)
		requestDone <- struct {
			status int
			view   RunView
			err    error
		}{status: response.StatusCode, view: view, err: decodeErr}
	}()

	var response struct {
		status int
		view   RunView
		err    error
	}
	select {
	case response = <-requestDone:
	case <-time.After(750 * time.Millisecond):
		t.Fatal("setup request waited for remote launch")
	}
	if response.err != nil || response.status != http.StatusCreated || response.view.Status != taskmodels.EnvironmentSetupRunStarting {
		t.Fatalf("start response = status %d, run %+v, error %v; want 201 starting", response.status, response.view, response.err)
	}
	select {
	case <-launchStarted:
	case <-time.After(time.Second):
		t.Fatal("launch worker did not start")
	}
	time.Sleep(250 * time.Millisecond)
	if run := store.snapshot(); run == nil || run.Status != taskmodels.EnvironmentSetupRunStarting {
		t.Fatalf("run while launcher is blocked = %+v, want starting", run)
	}
	release()
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		run := store.snapshot()
		if run != nil && run.Status == taskmodels.EnvironmentSetupRunActive && run.SessionID == "setup-session" {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("run after launch = %+v, want active session", store.snapshot())
}
