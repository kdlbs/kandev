package plugins

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"runtime"
	"testing"

	"github.com/kandev/kandev/internal/analytics/models"
	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/plugins/pkgtar/pkgtartest"
	taskmodels "github.com/kandev/kandev/internal/task/models"
	taskservice "github.com/kandev/kandev/internal/task/service"
	"github.com/kdlbs/kandev/pluginsdk"
	"github.com/stretchr/testify/require"
)

type readLiveUsageSourceFunc func(context.Context, string, string, string) (models.LiveUsageSource, error)

func (read readLiveUsageSourceFunc) ReadLiveUsageSource(ctx context.Context, workspace, task, session string) (models.LiveUsageSource, error) {
	return read(ctx, workspace, task, session)
}

func liveUsageActionPackage(t *testing.T) *bytes.Buffer {
	t.Helper()
	yaml := fmt.Sprintf(`
id: kandev-plugin-live-cost
api_version: 1
version: "1.0.0"
display_name: Live Cost
capabilities:
  api_read: [session_usage]
actions:
  - key: cost
    scope: task
    max_body_bytes: 128
    live_usage_source: true
  - key: ordinary
    scope: task
    max_body_bytes: 128
runtime:
  type: binary
  executables:
    %s-%s: server/plugin
`, runtime.GOOS, runtime.GOARCH)
	var archive bytes.Buffer
	require.NoError(t, pkgtartest.WritePackage(&archive, map[string][]byte{
		"manifest.yaml": []byte(yaml), "server/plugin": []byte("#!/bin/sh\necho fake\n"),
	}))
	return &archive
}

func TestLiveUsageActionContext(t *testing.T) {
	const root = "/api/plugins/kandev-plugin-live-cost/actions/"
	const envelope = `{"taskId":"task","sessionId":"session","body":{}}`
	invoker := &recordingActionInvoker{response: &pluginsdk.PluginActionResponse{Body: []byte(`{"cost":24}`)}}
	router, service := newActionTestRouter(t, invoker)
	tasks := &fakeTaskDataSource{
		tasksByID:      map[string]*taskmodels.Task{"task": {ID: "task", WorkspaceID: "workspace-1"}},
		sessionsByTask: map[string][]*taskmodels.TaskSession{"task": {{ID: "session", TaskID: "task"}}},
	}
	service.taskData = tasks
	_, err := service.Install(t.Context(), liveUsageActionPackage(t))
	require.NoError(t, err)

	source := models.LiveUsageSource{
		ScopeID: "scope", TaskIncarnationID: "task-version", SessionIncarnationID: "session-version", TranscriptID: "local",
		AgentReportedUsage: &models.AgentReportedUsage{Reported: true, InputTokens: 40, OutputTokens: 2, TotalTokens: 42, CostSubcents: 7, Currency: "USD"},
	}
	reads := 0
	service.SetLiveUsageSource(readLiveUsageSourceFunc(func(ctx context.Context, workspace, task, session string) (models.LiveUsageSource, error) {
		reads++
		identity, ok := authn.IdentityFromContext(ctx)
		require.True(t, ok)
		require.Equal(t, "user-1", identity.UserID)
		require.Equal(t, []string{"workspace-1", "task", "session"}, []string{workspace, task, session})
		return source, nil
	}))

	denied := doAuthenticatedActionRequest(router, root+"cost", `{"taskId":"task","sessionId":"unexpected","body":{}}`)
	require.Equal(t, http.StatusNotFound, denied.Code)
	require.Zero(t, reads)
	require.Zero(t, invoker.calls)

	ordinary := doAuthenticatedActionRequest(router, root+"ordinary", envelope)
	require.Equal(t, http.StatusOK, ordinary.Code)
	require.Nil(t, invoker.request.Context.LiveUsageSource)
	require.Zero(t, reads)

	allowed := doAuthenticatedActionRequest(router, root+"cost", envelope)
	require.Equal(t, http.StatusOK, allowed.Code)
	require.Equal(t, pluginsdk.LiveUsageSourceEligible, invoker.request.Context.LiveUsageSource.Status)
	require.Equal(t, "local", invoker.request.Context.LiveUsageSource.TranscriptID)
	reported := invoker.request.Context.LiveUsageSource.AgentReportedUsage
	require.NotNil(t, reported)
	require.True(t, reported.Reported)
	require.NotNil(t, reported.Tokens)
	require.EqualValues(t, 42, *reported.Tokens.TotalTokens)
	require.EqualValues(t, 7, reported.CostSubcents)
	require.Equal(t, "USD", reported.Currency)
	require.Equal(t, 2, reads)

	invoker.invoke = func(context.Context, string, *pluginsdk.PluginActionRequest) (*pluginsdk.PluginActionResponse, error) {
		source.SessionIncarnationID = "replacement"
		return invoker.response, nil
	}
	changed := doAuthenticatedActionRequest(router, root+"cost", envelope)
	require.Equal(t, http.StatusConflict, changed.Code)
	require.NotContains(t, changed.Body.String(), "cost")

	for _, tc := range []struct {
		name   string
		err    error
		status int
	}{
		{name: "task storage unavailable", err: errors.New("task store offline"), status: http.StatusServiceUnavailable},
		{name: "task access denied", err: taskservice.ErrForbidden, status: http.StatusNotFound},
	} {
		t.Run(tc.name, func(t *testing.T) {
			invoker.invoke = func(context.Context, string, *pluginsdk.PluginActionRequest) (*pluginsdk.PluginActionResponse, error) {
				service.taskData = failingMessageTaskSource{taskDataSource: tasks, err: tc.err}
				return invoker.response, nil
			}
			response := doAuthenticatedActionRequest(router, root+"cost", envelope)
			service.taskData = tasks
			require.Equal(t, tc.status, response.Code)
			require.NotContains(t, response.Body.String(), "cost")
			require.NotContains(t, response.Body.String(), tc.err.Error())
		})
	}

	invoker.invoke = func(context.Context, string, *pluginsdk.PluginActionRequest) (*pluginsdk.PluginActionResponse, error) {
		delete(tasks.tasksByID, "task")
		return invoker.response, nil
	}
	revoked := doAuthenticatedActionRequest(router, root+"cost", envelope)
	require.Equal(t, http.StatusNotFound, revoked.Code)
	require.NotContains(t, revoked.Body.String(), "cost")
}
