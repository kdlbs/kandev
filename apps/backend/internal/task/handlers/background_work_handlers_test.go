package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/service"
	ws "github.com/kandev/kandev/pkg/websocket"
)

type bgWorkMockRepo struct {
	mockRepository
	workloads map[string]*models.BackgroundWorkload
}

func (r *bgWorkMockRepo) ListBackgroundWorkloadsBySession(ctx context.Context, sessionID string) ([]*models.BackgroundWorkload, error) {
	var list []*models.BackgroundWorkload
	for _, w := range r.workloads {
		if w.SessionID == sessionID {
			list = append(list, w)
		}
	}
	return list, nil
}

func (r *bgWorkMockRepo) GetBackgroundWorkload(ctx context.Context, sessionID, id string) (*models.BackgroundWorkload, error) {
	w := r.workloads[id]
	if w != nil && w.SessionID == sessionID {
		return w, nil
	}
	return nil, nil
}

func (r *bgWorkMockRepo) UpsertBackgroundWorkload(ctx context.Context, workload *models.BackgroundWorkload) error {
	r.workloads[workload.ID] = workload
	return nil
}

func (r *bgWorkMockRepo) DeleteBackgroundWorkloadsBySession(ctx context.Context, sessionID string) error {
	return nil
}

func (r *bgWorkMockRepo) ListSessionIDsWithOpenBackgroundWork(ctx context.Context) ([]string, error) {
	return nil, nil
}

func (r *bgWorkMockRepo) UpsertBackgroundRun(ctx context.Context, run *models.BackgroundRun) error {
	return nil
}

func (r *bgWorkMockRepo) GetBackgroundRun(ctx context.Context, sessionID, id string) (*models.BackgroundRun, error) {
	return nil, nil
}

func (r *bgWorkMockRepo) ListBackgroundRunsByWorkload(ctx context.Context, sessionID, workloadID string) ([]*models.BackgroundRun, error) {
	return nil, nil
}

func (r *bgWorkMockRepo) ReserveBackgroundActionReceipt(ctx context.Context, receipt *models.BackgroundActionReceipt) error {
	return nil
}

func (r *bgWorkMockRepo) RecordBackgroundActionReceipt(ctx context.Context, receipt *models.BackgroundActionReceipt) error {
	return nil
}

func (r *bgWorkMockRepo) GetBackgroundActionReceipt(ctx context.Context, sessionID, operationID string) (*models.BackgroundActionReceipt, error) {
	return nil, nil
}

func (r *bgWorkMockRepo) GetTaskSession(ctx context.Context, id string) (*models.TaskSession, error) {
	return &models.TaskSession{ID: id, TaskID: "task-1"}, nil
}

type mockDispatcher struct{ calls int }

func (d *mockDispatcher) ExecuteBackgroundWorkAction(ctx context.Context, executionID string, req streams.BackgroundWorkActionRequest) (streams.BackgroundWorkActionResponse, error) {
	d.calls++
	return streams.BackgroundWorkActionResponse{
		Success: true,
		WorkID:  req.WorkID,
		Action:  req.Action,
	}, nil
}

func newTestBackgroundWorkHandlers(t *testing.T) (*TaskHandlers, *bgWorkMockRepo) {
	gin.SetMode(gin.TestMode)
	log := newTestLogger(t)
	repo := &bgWorkMockRepo{
		workloads: map[string]*models.BackgroundWorkload{
			"work-1": {
				ID:        "work-1",
				TaskID:    "task-1",
				SessionID: "session-1",
				Kind:      "shell",
				Title:     "Build",
				State:     "running",
				Capabilities: streams.EncodeWorkloadCapabilities(streams.WorkloadCapabilities{
					Discovery: "snapshot",
					Actions: map[streams.WorkloadActionKind]streams.ActionCapability{
						streams.WorkloadActionStop: {Supported: true, Available: true},
					},
				}),
			},
		},
	}
	svc := service.NewService(service.Repos{
		Workspaces:     repo,
		Tasks:          repo,
		Sessions:       repo,
		BackgroundWork: repo,
	}, nil, log, service.RepositoryDiscoveryConfig{})
	svc.SetBackgroundWorkActionDispatcher(&mockDispatcher{})
	h := &TaskHandlers{service: svc, logger: log}
	return h, repo
}

func TestHTTPListBackgroundWorkloads(t *testing.T) {
	h, _ := newTestBackgroundWorkHandlers(t)
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/task-sessions/session-1/background-work", nil)
	c.Params = gin.Params{{Key: "id", Value: "session-1"}}

	h.httpListBackgroundWorkloads(c)

	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), "work-1")
}

func TestHTTPGetBackgroundWorkload(t *testing.T) {
	h, _ := newTestBackgroundWorkHandlers(t)
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/task-sessions/session-1/background-work/work-1", nil)
	c.Params = gin.Params{{Key: "id", Value: "session-1"}, {Key: "workId", Value: "work-1"}}

	h.httpGetBackgroundWorkload(c)

	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), "Build")
}

// TestToWorkloadObservationUsesPersistedCapabilities pins that HTTP/WS
// hydration reads the adapter's recorded declaration instead of reconstructing
// controls from the row state or kind.
func TestToWorkloadObservationUsesPersistedCapabilities(t *testing.T) {
	stopSupported := streams.WorkloadCapabilities{
		Discovery: "snapshot",
		Output:    "stream",
		Actions: map[streams.WorkloadActionKind]streams.ActionCapability{
			streams.WorkloadActionStop: {Supported: true, Available: true},
			streams.WorkloadActionInterrupt: {
				Supported: false,
				Available: false,
				Reason:    string(streams.ActionReasonUnsupported),
			},
		},
	}
	row := &models.BackgroundWorkload{
		State:        string(streams.RunStateRunning),
		Kind:         string(streams.WorkloadKindShell),
		Command:      "npm run build --watch",
		Capabilities: streams.EncodeWorkloadCapabilities(stopSupported),
	}

	running := toWorkloadObservation(row)
	require.Equal(t, "snapshot", running.Capabilities.Discovery)
	require.Equal(t, "stream", running.Capabilities.Output)
	require.True(t, running.Capabilities.Actions[streams.WorkloadActionStop].Available)
	require.Equal(t, row.Command, running.Command)

	row.State = string(streams.RunStateCompleted)
	completed := toWorkloadObservation(row)
	require.True(t, completed.Capabilities.Actions[streams.WorkloadActionStop].Supported,
		"static support is preserved")
	require.False(t, completed.Capabilities.Actions[streams.WorkloadActionStop].Available,
		"a terminal workload cannot accept a control")
}

// TestToWorkloadObservationHydratesObservationOnlyDeclaration pins the
// observation-only OpenCode shape through the same HTTP/WS projection: output
// is explicitly unavailable and no control is exposed, even while running.
func TestToWorkloadObservationHydratesObservationOnlyDeclaration(t *testing.T) {
	declaration := streams.WorkloadCapabilities{
		Discovery: "events_only",
		Output:    "none",
	}
	row := &models.BackgroundWorkload{
		State:        string(streams.RunStateRunning),
		Kind:         string(streams.WorkloadKindShell),
		Capabilities: streams.EncodeWorkloadCapabilities(declaration),
	}
	obs := toWorkloadObservation(row)
	require.Equal(t, "events_only", obs.Capabilities.Discovery)
	require.Equal(t, "none", obs.Capabilities.Output)
	require.Empty(t, obs.Capabilities.Actions)
}

// TestToWorkloadObservationWithoutDeclarationFallsBackToUnavailable pins the
// truthful fallback for rows with no adapter declaration, including legacy rows
// and observation-only OpenCode jobs. No control or live output is invented.
func TestToWorkloadObservationWithoutDeclarationFallsBackToUnavailable(t *testing.T) {
	row := &models.BackgroundWorkload{
		State: string(streams.RunStateRunning),
		Kind:  string(streams.WorkloadKindShell),
	}
	obs := toWorkloadObservation(row)
	require.Empty(t, obs.Capabilities.Discovery)
	require.Empty(t, obs.Capabilities.Output)
	require.Empty(t, obs.Capabilities.Actions)
}

func TestHTTPExecuteBackgroundAction(t *testing.T) {
	h, _ := newTestBackgroundWorkHandlers(t)
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/task-sessions/session-1/background-work/work-1/action", strings.NewReader(`{"action":"stop"}`))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Params = gin.Params{{Key: "id", Value: "session-1"}, {Key: "workId", Value: "work-1"}}

	h.httpExecuteBackgroundAction(c)

	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `"success":true`)
}

func TestWSBackgroundWorkHandlers(t *testing.T) {
	h, _ := newTestBackgroundWorkHandlers(t)
	ctx := context.Background()

	t.Run("wsListBackgroundWorkloads", func(t *testing.T) {
		msg, err := ws.NewRequest("req-1", ws.ActionSessionBackgroundWorkList, map[string]interface{}{"session_id": "session-1"})
		require.NoError(t, err)
		resp, err := h.wsListBackgroundWorkloads(ctx, msg)
		require.NoError(t, err)
		assert.Equal(t, ws.MessageTypeResponse, resp.Type)
	})

	t.Run("wsGetBackgroundWorkload", func(t *testing.T) {
		msg, err := ws.NewRequest("req-2", ws.ActionSessionBackgroundWorkGet, map[string]interface{}{"session_id": "session-1", "work_id": "work-1"})
		require.NoError(t, err)
		resp, err := h.wsGetBackgroundWorkload(ctx, msg)
		require.NoError(t, err)
		assert.Equal(t, ws.MessageTypeResponse, resp.Type)
	})

	t.Run("wsExecuteBackgroundAction", func(t *testing.T) {
		msg, err := ws.NewRequest("req-3", ws.ActionSessionBackgroundWorkAction, map[string]interface{}{
			"session_id": "session-1",
			"work_id":    "work-1",
			"action":     "stop",
		})
		require.NoError(t, err)
		resp, err := h.wsExecuteBackgroundAction(ctx, msg)
		require.NoError(t, err)
		assert.Equal(t, ws.MessageTypeResponse, resp.Type)
	})
}

func (r *bgWorkMockRepo) SettleBackgroundWorkloads(context.Context, string, time.Time, time.Time) ([]*models.BackgroundWorkload, error) {
	return nil, nil
}

func (r *bgWorkMockRepo) RepairUnverifiedBackgroundLaunches(context.Context, string) ([]*models.BackgroundWorkload, error) {
	return nil, nil
}

func (r *bgWorkMockRepo) UpsertBackgroundWorkloadAndRun(
	_ context.Context,
	workload *models.BackgroundWorkload,
	_ *models.BackgroundRun,
) error {
	r.workloads[workload.ID] = workload
	return nil
}

func (r *bgWorkMockRepo) CompareAndSwapBackgroundWorkloadAndRun(
	_ context.Context,
	workload *models.BackgroundWorkload,
	run *models.BackgroundRun,
	_ *int64,
) (*models.BackgroundWorkload, *models.BackgroundRun, error) {
	r.workloads[workload.ID] = workload
	return workload, run, nil
}

func TestBackgroundWorkTransportAccess(t *testing.T) {
	h, _ := newTestBackgroundWorkHandlers(t)
	dispatcher := &mockDispatcher{}
	h.service.SetBackgroundWorkActionDispatcher(dispatcher)
	for _, tc := range []struct {
		name, session, action string
		ctx                   context.Context
	}{
		{"unowned", "session-1", "stop", authn.WithIdentity(context.Background(), authn.Identity{UserID: "other", Role: authn.RoleMember})},
		{"wrong session", "session-2", "stop", context.Background()},
		{"unsupported", "session-1", "write_input", context.Background()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			payload := map[string]string{"session_id": tc.session, "work_id": "work-1", "action": tc.action}
			if tc.name != "unsupported" {
				rec := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(rec)
				c.Request = httptest.NewRequestWithContext(tc.ctx, http.MethodGet, "/", nil)
				c.Params = gin.Params{{Key: "id", Value: tc.session}, {Key: "workId", Value: "work-1"}}
				h.httpGetBackgroundWorkload(c)
				require.GreaterOrEqual(t, rec.Code, 400)
				msg, err := ws.NewRequest("read", ws.ActionSessionBackgroundWorkGet, payload)
				require.NoError(t, err)
				reply, err := h.wsGetBackgroundWorkload(tc.ctx, msg)
				require.NoError(t, err)
				require.Equal(t, ws.MessageTypeError, reply.Type)
			}
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequestWithContext(tc.ctx, http.MethodPost, "/", strings.NewReader(`{"action":"`+tc.action+`"}`))
			c.Params = gin.Params{{Key: "id", Value: tc.session}, {Key: "workId", Value: "work-1"}}
			h.httpExecuteBackgroundAction(c)
			require.Equal(t, http.StatusBadRequest, rec.Code)
			msg, err := ws.NewRequest("action", ws.ActionSessionBackgroundWorkAction, payload)
			require.NoError(t, err)
			reply, err := h.wsExecuteBackgroundAction(tc.ctx, msg)
			require.NoError(t, err)
			require.Equal(t, ws.MessageTypeError, reply.Type)
			require.Zero(t, dispatcher.calls)
		})
	}
}
