package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/service"
)

type compressedShellDetailRepo struct{ mockRepository }

func (r *compressedShellDetailRepo) GetMessage(context.Context, string) (*models.Message, error) {
	return &models.Message{
		ID: "converted", TaskSessionID: "session", Type: models.MessageTypeToolExecute,
		UpdatedAt:     time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC),
		PayloadDigest: "payload-digest",
		Metadata: map[string]any{
			"status": "complete",
			"normalized": map[string]any{
				"kind": "shell_exec",
				"shell_exec": map[string]any{"output": map[string]any{
					"has_output": true, "stdout_bytes": 19, "stderr_bytes": 4,
				}},
			},
		},
	}, nil
}

func (r *compressedShellDetailRepo) RehydrateMessagePayload(_ context.Context, message *models.Message) error {
	if message.PayloadDigest != "payload-digest" {
		return nil
	}
	exitCode := 2
	message.Metadata, _ = models.RehydrateShellOutput(message.Metadata, models.ShellExecOutputSnapshot{
		Stdout: "converted stdout\n", Stderr: "oops", ExitCode: &exitCode, Truncated: true,
	})
	return nil
}

func TestHTTPGetConvertedShellOutputPayload(t *testing.T) {
	log := newTestLogger(t)
	repo := &compressedShellDetailRepo{}
	svc := service.NewService(service.Repos{Workspaces: repo, Tasks: repo, Messages: repo, Turns: repo, Sessions: repo}, nil, log, service.RepositoryDiscoveryConfig{})
	h := &MessageHandlers{service: svc, logger: log}
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/task-sessions/session/messages/converted/shell-output", nil)
	c.Params = gin.Params{{Key: "id", Value: "session"}, {Key: "message_id", Value: "converted"}}
	h.httpGetShellOutput(c)
	require.Equal(t, http.StatusOK, recorder.Code)
	body := recorder.Body.String()
	require.Contains(t, body, `"stdout":"converted stdout\n"`)
	require.Contains(t, body, `"stderr":"oops"`)
	require.Contains(t, body, `"exit_code":2`)
	require.Contains(t, body, `"truncated":true`)
}
