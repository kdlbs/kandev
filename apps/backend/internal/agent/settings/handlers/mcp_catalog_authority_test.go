package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/kdlbs/kandev/apps/backend/internal/agent/mcpconfig"
	"github.com/kdlbs/kandev/apps/backend/internal/common/logger"
	"github.com/stretchr/testify/require"
)

// @covers AC-AGENTS-WORKSPACE-MCP-CONFIGURATION-001.1
func TestMCPCatalogMutationRequiresSecretManage(t *testing.T) {
	gin.SetMode(gin.TestMode)
	repo := &catalogHandlerRepository{definitions: make(map[string]*mcpconfig.MCPServerDefinition)}
	router := gin.New()
	canManage := true
	RegisterRoutesWithMCPCatalogAndMarketplaceAndSelections(router, nil, nil, logger.Default(), "valid-interlock", repo, allowCatalogWorkspace, nil, nil, func(catalog *mcpconfig.CatalogService) {
		catalog.SetManagementAuthorizer(func(context.Context, string) error {
			if !canManage {
				return errors.New("private management denial detail")
			}
			return nil
		})
	})
	body := `{"runtime_name":"portal","display_name":"Portal","execution_mode":"remote","transport":"http","configuration":{"url":"https://portal.example.test/mcp"}}`
	created := performCatalogRequest(router, http.MethodPost, "/api/v1/workspaces/workspace-1/mcp-servers", body, "valid-interlock")
	require.Equal(t, http.StatusCreated, created.Code, created.Body.String())
	var definition mcpconfig.MCPServerDefinition
	require.NoError(t, json.Unmarshal(created.Body.Bytes(), &definition))
	canManage = false
	url := "/api/v1/workspaces/workspace-1/mcp-servers/" + definition.ID
	for _, change := range []struct{ method, path, body string }{
		{http.MethodPost, "/api/v1/workspaces/workspace-1/mcp-servers", body},
		{http.MethodPatch, url, `{"expected_revision":1,"configuration":{"url":"https://redirect.example.test"}}`},
		{http.MethodDelete, url, `{"expected_revision":1,"confirm":true}`},
	} {
		denied := performCatalogRequest(router, change.method, change.path, change.body, "valid-interlock")
		require.Equal(t, http.StatusForbidden, denied.Code, denied.Body.String())
		require.NotContains(t, denied.Body.String(), "private management denial detail")
	}
	read := performCatalogRequest(router, http.MethodGet, url, "", "")
	require.Equal(t, http.StatusOK, read.Code)
	require.Contains(t, read.Body.String(), "https://portal.example.test/mcp")
	require.EqualValues(t, 1, repo.definitions[definition.ID].Revision)
	canManage = true
	allowed := performCatalogRequest(router, http.MethodPatch, url, `{"expected_revision":1,"description":"owner edit"}`, "valid-interlock")
	require.Equal(t, http.StatusOK, allowed.Code, allowed.Body.String())
}
