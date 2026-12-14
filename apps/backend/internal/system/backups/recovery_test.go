package backups

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/system/jobs"
	"github.com/kdlbs/kandev/apps/backend/internal/system/restart"
)

type recoveryTestRestart struct{ calls int }

func (r *recoveryTestRestart) Capability(context.Context) restart.Capability {
	return restart.Capability{Supported: true}
}

func (r *recoveryTestRestart) RequestRestart(context.Context) (restart.RestartResponse, error) {
	r.calls++
	return restart.RestartResponse{Accepted: true}, nil
}

func TestRestoreRecoveryAfterPersistenceCloses(t *testing.T) {
	svc, _ := newTestService(t)
	require.NoError(t, enableRestoreTestWAL(svc))
	receipt, err := svc.createSnapshot(context.Background(), true)
	require.NoError(t, err)
	var unavailable atomic.Bool
	svc.PersistenceUnavailable = func() { unavailable.Store(true) }
	manager := &recoveryTestRestart{}
	router := gin.New()
	RegisterRecoveryRoutes(router, svc, manager, "test-boot")
	router.Use(func(c *gin.Context) {
		if unavailable.Load() {
			c.AbortWithStatus(http.StatusServiceUnavailable)
		}
	})
	group := router.Group("/api/v1/system")
	RegisterRoutes(group, group, svc)
	router.GET("/api/v1/tasks", func(c *gin.Context) { c.Status(http.StatusOK) })

	send := func(method, path, body, proof string) *httptest.ResponseRecorder {
		request := httptest.NewRequest(method, path, bytes.NewBufferString(body))
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("X-Kandev-Restore-Recovery", proof)
		result := httptest.NewRecorder()
		router.ServeHTTP(result, request)
		return result
	}
	response := send("POST", "/api/v1/system/backups/"+receipt.Name+"/restore", `{"confirm":"RESTORE"}`, "")
	require.Equal(t, http.StatusAccepted, response.Code)
	var accepted map[string]string
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &accepted))
	id, proof := accepted["job_id"], accepted["recovery_proof"]
	require.NotEmpty(t, proof)
	require.Equal(t, jobs.StateSucceeded, waitRestoreTerminal(t, svc, id).State)

	path := "/api/v1/system/restore-recovery/" + id
	require.Equal(t, http.StatusServiceUnavailable, send("GET", "/api/v1/tasks", "", "").Code)
	require.Equal(t, http.StatusNotFound, send("GET", path, "", "").Code)
	require.Equal(t, http.StatusNotFound, send("GET", path+"-different", "", proof).Code)
	status := send("GET", path, "", proof)
	require.Equal(t, http.StatusOK, status.Code)
	require.Contains(t, status.Body.String(), `"boot_id":"test-boot"`)
	require.Contains(t, status.Body.String(), `"restart_required":true`)
	results := make(chan int, 2)
	var requests sync.WaitGroup
	for range 2 {
		requests.Go(func() {
			results <- send("POST", path+"/restart", "", proof).Code
		})
	}
	requests.Wait()
	for range 2 {
		require.Equal(t, http.StatusAccepted, <-results)
	}
	require.Equal(t, 1, manager.calls)

	svc.recoveries[id].expires = time.Now().Add(-time.Minute)
	require.Equal(t, http.StatusNotFound, send("GET", path, "", proof).Code)
	require.Equal(t, http.StatusNotFound, send("POST", path+"/restart", "", proof).Code)
	require.Equal(t, 1, manager.calls)
}
