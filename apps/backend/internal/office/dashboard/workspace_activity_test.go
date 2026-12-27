package dashboard

import (
	"encoding/base64"
	"encoding/json"
	"github.com/gin-gonic/gin"
	"github.com/kandev/kandev/internal/office/models"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/office/repository/sqlite"
	"github.com/stretchr/testify/require"
)

func TestWorkspaceActivityCursorAnchorsTheWindow(t *testing.T) {
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	first, ok := workspaceActivityCursor("", now)
	require.True(t, ok)
	require.Equal(t, now, first.AsOf)

	next := sqlite.WorkspaceActivityCursor{AsOf: now, At: now.Add(-time.Minute), ID: "task:1"}
	raw, err := json.Marshal(next)
	require.NoError(t, err)
	token := base64.RawURLEncoding.EncodeToString(raw)
	page, ok := workspaceActivityCursor(token, now.Add(time.Minute))
	require.True(t, ok)
	require.Equal(t, next, page)
	_, ok = workspaceActivityCursor(token, now.Add(25*time.Hour))
	require.False(t, ok)
	_, ok = workspaceActivityCursor("not-a-cursor", now)
	require.False(t, ok)
}

func TestWorkspaceActivityRejectsAgentTaskReaders(t *testing.T) {
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodGet, "/activity?view=recent", nil)
	c.Set("agent_caller", &models.AgentInstance{ID: "agent"})
	new(Handler).listActivity(c)
	require.Equal(t, http.StatusForbidden, recorder.Code)
}
