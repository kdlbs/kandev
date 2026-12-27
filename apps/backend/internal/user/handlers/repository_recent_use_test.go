package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/jmoiron/sqlx"
	_ "github.com/mattn/go-sqlite3"

	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/user/controller"
	"github.com/kandev/kandev/internal/user/service"
	userstore "github.com/kandev/kandev/internal/user/store"
	"go.uber.org/zap"
)

func TestHTTPGetRepositoryRecentUseReturnsAccessibleWorkspaces(t *testing.T) {
	conn, err := sqlx.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	conn.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = conn.Close() })
	repo, cleanup, err := userstore.Provide(conn, conn)
	if err != nil {
		t.Fatalf("create user repository: %v", err)
	}
	t.Cleanup(func() { _ = cleanup() })
	log, err := logger.NewFromZap(zap.NewNop())
	if err != nil {
		t.Fatalf("create logger: %v", err)
	}
	svc := service.NewService(repo, nil, log)
	svc.SetSidebarWorkspaceAccess(func(context.Context) ([]string, error) {
		return []string{"workspace-visible"}, nil
	})
	for _, workspaceID := range []string{"workspace-visible", "workspace-inaccessible"} {
		if _, err := svc.RecordRepositoryRecentUse(t.Context(), workspaceID, []string{"repo-" + workspaceID}); err != nil {
			t.Fatalf("record %s history: %v", workspaceID, err)
		}
	}

	gin.SetMode(gin.TestMode)
	router := gin.New()
	NewHandlers(controller.NewController(svc), log).registerHTTP(router)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/user/repository-recent-use", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("GET recent-use status = %d, want %d: %s", response.Code, http.StatusOK, response.Body.String())
	}
	var records []struct {
		WorkspaceID   string   `json:"workspace_id"`
		RepositoryIDs []string `json:"repository_ids"`
		Revision      int64    `json:"revision"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &records); err != nil {
		t.Fatalf("decode GET recent-use: %v", err)
	}
	if len(records) != 1 || records[0].WorkspaceID != "workspace-visible" || records[0].Revision != 1 {
		t.Fatalf("GET records = %+v, want only visible workspace at revision 1", records)
	}
	if len(records[0].RepositoryIDs) != 1 || records[0].RepositoryIDs[0] != "repo-workspace-visible" {
		t.Fatalf("repository_ids = %v, want visible workspace repository", records[0].RepositoryIDs)
	}
}
