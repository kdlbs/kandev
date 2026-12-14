package backendapp

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agent/mcpconfig"
	"github.com/kandev/kandev/internal/agent/settings/controller"
	"github.com/kandev/kandev/internal/auth/store"
	externalmcp "github.com/kandev/kandev/internal/externalagent/mcp"
	"github.com/kandev/kandev/internal/secrets"
)

type allowExternalMCPReferences struct{}

func (allowExternalMCPReferences) SecretReferenceVisible(context.Context, string, string) bool {
	return true
}

type staticExternalMCPVisibility struct {
	visible map[string]bool
}

func (v staticExternalMCPVisibility) SecretReferenceVisible(_ context.Context, _, secretID string) bool {
	return v.visible[secretID]
}

type externalMCPRepository struct {
	mu                sync.Mutex
	definitions       map[string]map[string]*mcpconfig.MCPServerDefinition
	selections        map[string][]string
	conditionalWrites int
}

func newExternalMCPRepository() *externalMCPRepository {
	return &externalMCPRepository{
		definitions: map[string]map[string]*mcpconfig.MCPServerDefinition{},
		selections:  map[string][]string{},
	}
}

func (r *externalMCPRepository) ListMCPServerDefinitions(
	_ context.Context, workspaceID string,
) ([]*mcpconfig.MCPServerDefinition, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	byID := r.definitions[workspaceID]
	ids := make([]string, 0, len(byID))
	for id := range byID {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	result := make([]*mcpconfig.MCPServerDefinition, 0, len(ids))
	for _, id := range ids {
		result = append(result, cloneMCPDefinition(byID[id]))
	}
	return result, nil
}

func (r *externalMCPRepository) GetMCPServerDefinition(
	_ context.Context, workspaceID, id string,
) (*mcpconfig.MCPServerDefinition, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	definition := r.definitions[workspaceID][id]
	if definition == nil {
		return nil, mcpconfig.ErrMCPServerDefinitionNotFound
	}
	return cloneMCPDefinition(definition), nil
}

func (r *externalMCPRepository) CreateMCPServerDefinition(
	_ context.Context, definition *mcpconfig.MCPServerDefinition,
) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.definitions[definition.WorkspaceID] == nil {
		r.definitions[definition.WorkspaceID] = map[string]*mcpconfig.MCPServerDefinition{}
	}
	r.definitions[definition.WorkspaceID][definition.ID] = cloneMCPDefinition(definition)
	return nil
}

func (r *externalMCPRepository) UpdateMCPServerDefinition(
	_ context.Context, definition *mcpconfig.MCPServerDefinition, expectedRevision int64,
) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	current := r.definitions[definition.WorkspaceID][definition.ID]
	if current == nil || current.Revision != expectedRevision {
		return &mcpconfig.MCPRevisionConflictError{Current: cloneMCPDefinition(current)}
	}
	r.definitions[definition.WorkspaceID][definition.ID] = cloneMCPDefinition(definition)
	return nil
}

func (r *externalMCPRepository) DeleteMCPServerDefinition(
	_ context.Context, workspaceID, id string, expectedRevision int64,
) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	current := r.definitions[workspaceID][id]
	if current == nil || current.Revision != expectedRevision {
		return &mcpconfig.MCPRevisionConflictError{Current: cloneMCPDefinition(current)}
	}
	delete(r.definitions[workspaceID], id)
	return nil
}

func (r *externalMCPRepository) ListMCPSelections(
	_ context.Context, scope mcpconfig.SelectionScope, workspaceID, ownerID string,
) ([]string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	key := externalMCPSelectionKey(scope, workspaceID, ownerID)
	ids := r.selections[key]
	if ids == nil {
		ids = []string{}
	}
	return append([]string{}, ids...), nil
}

func (r *externalMCPRepository) ReplaceMCPSelections(
	_ context.Context, scope mcpconfig.SelectionScope, workspaceID, ownerID string, ids []string,
) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.selections[externalMCPSelectionKey(scope, workspaceID, ownerID)] = append([]string{}, ids...)
	return nil
}

func (r *externalMCPRepository) SelectionImpact(
	_ context.Context, workspaceID, definitionID string,
) (mcpconfig.SelectionImpact, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var impact mcpconfig.SelectionImpact
	for key, ids := range r.selections {
		if !strings.Contains(key, "|"+workspaceID+"|") {
			continue
		}
		for _, id := range ids {
			if id == definitionID {
				impact.Profile++
			}
		}
	}
	return impact, nil
}

func (r *externalMCPRepository) DeleteMCPSelectionsForDefinition(
	_ context.Context, workspaceID, definitionID string,
) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for key, ids := range r.selections {
		if !strings.Contains(key, "|"+workspaceID+"|") {
			continue
		}
		kept := make([]string, 0, len(ids))
		for _, id := range ids {
			if id != definitionID {
				kept = append(kept, id)
			}
		}
		r.selections[key] = kept
	}
	return nil
}

func (r *externalMCPRepository) ReadMCPSelectionSnapshot(
	_ context.Context, origin mcpconfig.SelectionOrigin,
) (mcpconfig.SelectionSnapshot, error) {
	ids, err := r.ListMCPSelections(context.Background(), origin.Scope, origin.WorkspaceID, origin.OwnerID)
	return mcpconfig.SelectionSnapshot{DefinitionIDs: ids}, err
}

func (r *externalMCPRepository) ReplaceMCPSelectionsConditional(
	_ context.Context,
	origin mcpconfig.SelectionOrigin,
	ids []string,
	condition mcpconfig.SelectionCondition,
) (mcpconfig.SelectionSnapshot, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.conditionalWrites++
	key := externalMCPSelectionKey(origin.Scope, origin.WorkspaceID, origin.OwnerID)
	previous := append([]string{}, r.selections[key]...)
	if condition.ExpectedDefinitionIDs != nil &&
		!externalMCPSameSelection(previous, *condition.ExpectedDefinitionIDs) {
		return mcpconfig.SelectionSnapshot{DefinitionIDs: previous}, mcpconfig.ErrMCPSelectionConflict
	}
	unique := make(map[string]struct{}, len(ids))
	normalized := make([]string, 0, len(ids))
	for _, id := range ids {
		if _, seen := unique[id]; seen {
			continue
		}
		definition := r.definitions[origin.WorkspaceID][id]
		if definition == nil {
			return mcpconfig.SelectionSnapshot{DefinitionIDs: previous}, mcpconfig.ErrMCPServerDefinitionNotFound
		}
		if !definition.Enabled {
			return mcpconfig.SelectionSnapshot{DefinitionIDs: previous}, mcpconfig.ErrMCPDefinitionDisabled
		}
		unique[id] = struct{}{}
		normalized = append(normalized, id)
	}
	r.selections[key] = normalized
	return mcpconfig.SelectionSnapshot{DefinitionIDs: append([]string{}, normalized...)}, nil
}

func externalMCPSelectionKey(scope mcpconfig.SelectionScope, workspaceID, ownerID string) string {
	return string(scope) + "|" + workspaceID + "|" + ownerID
}

func externalMCPSameSelection(left, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	counts := make(map[string]int, len(left))
	for _, id := range left {
		counts[id]++
	}
	for _, id := range right {
		counts[id]--
		if counts[id] < 0 {
			return false
		}
	}
	return true
}

func cloneMCPDefinition(definition *mcpconfig.MCPServerDefinition) *mcpconfig.MCPServerDefinition {
	if definition == nil {
		return nil
	}
	copy := *definition
	copy.Configuration.Args = append([]string{}, definition.Configuration.Args...)
	copy.Configuration.Env = map[string]string{}
	for key, value := range definition.Configuration.Env {
		copy.Configuration.Env[key] = value
	}
	copy.Configuration.Headers = map[string]string{}
	for key, value := range definition.Configuration.Headers {
		copy.Configuration.Headers[key] = value
	}
	copy.Configuration.Options = map[string]any{}
	for key, value := range definition.Configuration.Options {
		copy.Configuration.Options[key] = value
	}
	copy.SecretBindings = append([]mcpconfig.MCPSecretBinding{}, definition.SecretBindings...)
	return &copy
}

type externalMCPProfileAccess struct {
	owners map[string]controller.ProfileOwnership
	err    error
}

func (a externalMCPProfileAccess) ProfileOwnership(
	_ context.Context, profileID string,
) (controller.ProfileOwnership, error) {
	if a.err != nil {
		return controller.ProfileOwnership{}, a.err
	}
	owner, ok := a.owners[profileID]
	if !ok {
		return controller.ProfileOwnership{}, controller.ErrAgentProfileNotFound
	}
	return owner, nil
}

func newExternalMCPFixture(
	t *testing.T,
) (*externalAgentFixture, *externalMCPRepository, *mcpconfig.CatalogService, *externalmcp.Service) {
	t.Helper()
	f := newExternalAgentFixture(t)
	repo := newExternalMCPRepository()
	catalog := mcpconfig.NewCatalogService(repo)
	selections := mcpconfig.NewSelectionService(repo, repo)
	profiles := externalMCPProfileAccess{owners: map[string]controller.ProfileOwnership{
		"global-profile": {ID: "global-profile", AgentID: "agent-1"},
		"office-profile": {ID: "office-profile", AgentID: "agent-1", WorkspaceID: f.officeWorkspace},
	}}
	service := externalmcp.NewService(
		catalog, selections, externalProfileWorkspaceAccess{tasks: f.harness.taskSvc}, profiles,
	)
	service.SetReferenceVisibility(allowExternalMCPReferences{})
	f.handler.SetExternalMCPManagementService(service)
	return f, repo, catalog, service
}

func externalMCPManagementToken(t *testing.T, f *externalAgentFixture, grants ...string) string {
	t.Helper()
	token, _ := f.tokenWithGrant(t, store.ExternalAgentGrant{
		WorkspaceScope: store.ExternalAgentWorkspaceScope{
			Mode: store.ExternalAgentWorkspaceModeSelected, WorkspaceIDs: []string{f.workspace},
		},
		Access:           store.ExternalAgentAccessManage,
		ManagementGrants: grants,
	})
	return token
}

func TestExternalMCPCatalogRoundTrip(t *testing.T) {
	gin.SetMode(gin.TestMode)
	f, _, catalog, mcpService := newExternalMCPFixture(t)
	token := externalMCPManagementToken(t, f, "workspaces", "configure_execution")
	discovery := externalManagementCapabilitiesResponse(t, f, token)
	require.Contains(t, discovery.Operations.Read, "listMCPServers")
	require.Contains(t, discovery.Operations.Read, "getMCPServer")
	require.Contains(t, discovery.Operations.Write, "createMCPServer")
	require.Contains(t, discovery.Operations.Write, "updateMCPServer")
	path := "/api/v1/external/workspaces/" + f.workspace + "/mcp-servers"

	empty := f.do(http.MethodGet, path, token, "")
	require.Equal(t, http.StatusOK, empty.Code, empty.Body.String())
	require.Contains(t, empty.Body.String(), `"servers":[]`)

	created := f.do(http.MethodPost, path, token, `{
		"runtime_name":"local-tools","display_name":"Local tools","description":"local",
		"execution_mode":"existing_executable","transport":"stdio",
		"connection":{"command":"npx","args":["-y","tool"]}
	}`)
	require.Equal(t, http.StatusCreated, created.Code, created.Body.String())
	var server struct {
		ID            string `json:"id"`
		WorkspaceID   string `json:"workspace_id"`
		RuntimeName   string `json:"runtime_name"`
		DisplayName   string `json:"display_name"`
		Enabled       bool   `json:"enabled"`
		ExecutionMode string `json:"execution_mode"`
		Transport     string `json:"transport"`
		Revision      int64  `json:"revision"`
		Connection    struct {
			Command string `json:"command"`
		} `json:"connection"`
	}
	require.NoError(t, json.Unmarshal(created.Body.Bytes(), &server))
	require.NotEmpty(t, server.ID)
	require.Equal(t, f.workspace, server.WorkspaceID)
	require.Equal(t, int64(1), server.Revision)
	require.Equal(t, "npx", server.Connection.Command)
	require.NotContains(t, created.Body.String(), "headers")
	require.NotContains(t, created.Body.String(), "options")

	list := f.do(http.MethodGet, path, token, "")
	require.Equal(t, http.StatusOK, list.Code, list.Body.String())
	require.Contains(t, list.Body.String(), server.ID)
	require.NotContains(t, list.Body.String(), "authorization")

	got := f.do(http.MethodGet, path+"/"+server.ID, token, "")
	require.Equal(t, http.StatusOK, got.Code, got.Body.String())

	patched := f.do(http.MethodPatch, path+"/"+server.ID, token, `{
		"expected_revision":1,"display_name":"Renamed tools","enabled":false
	}`)
	require.Equal(t, http.StatusOK, patched.Code, patched.Body.String())
	var updated struct {
		ID          string `json:"id"`
		DisplayName string `json:"display_name"`
		Enabled     bool   `json:"enabled"`
		Revision    int64  `json:"revision"`
	}
	require.NoError(t, json.Unmarshal(patched.Body.Bytes(), &updated))
	require.Equal(t, server.ID, updated.ID)
	require.Equal(t, "Renamed tools", updated.DisplayName)
	require.False(t, updated.Enabled)
	require.Equal(t, int64(2), updated.Revision)

	stale := f.do(http.MethodPatch, path+"/"+server.ID, token, `{
		"expected_revision":1,"display_name":"Lost write"
	}`)
	require.Equal(t, http.StatusConflict, stale.Code, stale.Body.String())
	require.Contains(t, stale.Body.String(), "mcp_revision_conflict")
	require.NotContains(t, stale.Body.String(), "Lost write")
	current := f.do(http.MethodGet, path+"/"+server.ID, token, "")
	require.Equal(t, http.StatusOK, current.Code, current.Body.String())
	require.Contains(t, current.Body.String(), `"display_name":"Renamed tools"`)

	remote := f.do(http.MethodPost, path, token, `{
		"runtime_name":"remote-tools","display_name":"Remote tools",
		"execution_mode":"remote","transport":"streamable_http",
		"connection":{"url":"https://mcp.invalid/rpc"},
		"secret_bindings":[{"input_name":"Authorization","secret_id":"allowed-secret"}]
	}`)
	require.Equal(t, http.StatusCreated, remote.Code, remote.Body.String())
	require.Contains(t, remote.Body.String(), `"secret_id":"allowed-secret"`)

	mixed := f.do(http.MethodPost, path, token, `{
		"runtime_name":"mixed-tools","display_name":"Mixed tools",
		"execution_mode":"remote","transport":"http",
		"connection":{"url":"https://mcp.invalid/rpc"},
		"secret_bindings":[
			{"input_name":"Authorization","secret_id":"allowed-secret"},
			{"input_name":"X-Restricted","secret_id":"restricted-secret"}
		]
	}`)
	require.Equal(t, http.StatusCreated, mixed.Code, mixed.Body.String())
	var mixedServer struct {
		ID string `json:"id"`
	}
	require.NoError(t, json.Unmarshal(mixed.Body.Bytes(), &mixedServer))
	mcpService.SetReferenceVisibility(staticExternalMCPVisibility{
		visible: map[string]bool{"allowed-secret": true},
	})
	mixedRead := f.do(http.MethodGet, path+"/"+mixedServer.ID, token, "")
	require.Equal(t, http.StatusOK, mixedRead.Code, mixedRead.Body.String())
	require.Contains(t, mixedRead.Body.String(), `"secret_id":"allowed-secret"`)
	require.NotContains(t, mixedRead.Body.String(), "restricted-secret")
	require.Contains(t, mixedRead.Body.String(), `"unavailable":["secret_bindings"]`)
	hiddenBindingReplace := f.do(http.MethodPatch, path+"/"+mixedServer.ID, token, `{
		"expected_revision":1,
		"secret_bindings":[{"input_name":"Authorization","secret_id":"allowed-secret"}]
	}`)
	require.Equal(t, http.StatusConflict, hiddenBindingReplace.Code, hiddenBindingReplace.Body.String())
	require.Contains(t, hiddenBindingReplace.Body.String(), "mcp_secret_bindings_unavailable")
	mcpService.SetReferenceVisibility(allowExternalMCPReferences{})

	inlineHeaders := f.do(http.MethodPost, path, token, `{
		"runtime_name":"inline-tools","display_name":"Inline tools",
		"execution_mode":"remote","transport":"http",
		"connection":{"url":"https://mcp.invalid/rpc","headers":{"Authorization":"Bearer raw"}}
	}`)
	require.Equal(t, http.StatusBadRequest, inlineHeaders.Code, inlineHeaders.Body.String())

	inlineURLCredentials := f.do(http.MethodPost, path, token, `{
		"runtime_name":"inline-url","display_name":"Inline URL",
		"execution_mode":"remote","transport":"http",
		"connection":{"url":"https://user:password@mcp.invalid/rpc"}
	}`)
	require.Equal(t, http.StatusBadRequest, inlineURLCredentials.Code, inlineURLCredentials.Body.String())
	queryCredentials := f.do(http.MethodPost, path, token, `{
		"runtime_name":"query-url","display_name":"Query URL",
		"execution_mode":"remote","transport":"http",
		"connection":{"url":"https://mcp.invalid/rpc?access_token=raw"}
	}`)
	require.Equal(t, http.StatusBadRequest, queryCredentials.Code, queryCredentials.Body.String())
	inlineArgs := f.do(http.MethodPost, path, token, `{
		"runtime_name":"inline-args","display_name":"Inline args",
		"execution_mode":"existing_executable","transport":"stdio",
		"connection":{"command":"npx","args":["tool","--api-key=raw"]}
	}`)
	require.Equal(t, http.StatusBadRequest, inlineArgs.Code, inlineArgs.Body.String())
	inlineRegistry := f.do(http.MethodPost, path, token, `{
		"runtime_name":"inline-registry","display_name":"Inline registry",
		"execution_mode":"managed_package","transport":"stdio",
		"connection":{"package_type":"npm","package_name":"tool","package_version":"1.0.0",
			"package_registry":"https://user:password@registry.invalid"}
	}`)
	require.Equal(t, http.StatusBadRequest, inlineRegistry.Code, inlineRegistry.Body.String())

	legacy, err := catalog.Create(f.userContext(t), mcpconfig.CreateDefinitionInput{
		WorkspaceID: f.workspace, RuntimeName: "legacy-hidden", DisplayName: "Legacy hidden",
		ExecutionMode: mcpconfig.ExecutionModeRemote, Transport: mcpconfig.ServerTypeHTTP,
		Configuration: mcpconfig.MCPServerConfiguration{
			URL:     "https://user:password@mcp.invalid/rpc",
			Headers: map[string]string{"X-Legacy": "private-header"},
			Options: map[string]any{"opaque": "private-option"},
		},
	})
	require.NoError(t, err)
	legacyRead := f.do(http.MethodGet, path+"/"+legacy.ID, token, "")
	require.Equal(t, http.StatusOK, legacyRead.Code, legacyRead.Body.String())
	require.NotContains(t, legacyRead.Body.String(), "private-header")
	require.NotContains(t, legacyRead.Body.String(), "private-option")
	require.NotContains(t, legacyRead.Body.String(), "user:password")
	require.Contains(t, legacyRead.Body.String(), `"connection.headers"`)
	require.Contains(t, legacyRead.Body.String(), `"connection.options"`)
	require.Contains(t, legacyRead.Body.String(), `"connection.url"`)
	legacyReplace := f.do(http.MethodPatch, path+"/"+legacy.ID, token, `{
		"expected_revision":1,
		"connection":{"url":"https://mcp.invalid/new"}
	}`)
	require.Equal(t, http.StatusConflict, legacyReplace.Code, legacyReplace.Body.String())
	require.Contains(t, legacyReplace.Body.String(), "mcp_connection_unavailable")
	legacyRename := f.do(http.MethodPatch, path+"/"+legacy.ID, token, `{
		"expected_revision":1,"display_name":"Legacy renamed"
	}`)
	require.Equal(t, http.StatusOK, legacyRename.Code, legacyRename.Body.String())
	require.Contains(t, legacyRename.Body.String(), `"connection.headers"`)
	require.NotContains(t, legacyRename.Body.String(), "private-header")
	storedLegacy, err := catalog.Get(f.userContext(t), f.workspace, legacy.ID)
	require.NoError(t, err)
	require.Equal(t, "private-header", storedLegacy.Configuration.Headers["X-Legacy"])
	require.Equal(t, "private-option", storedLegacy.Configuration.Options["opaque"])

	legacyArgs, err := catalog.Create(f.userContext(t), mcpconfig.CreateDefinitionInput{
		WorkspaceID: f.workspace, RuntimeName: "legacy-args", DisplayName: "Legacy args",
		ExecutionMode: mcpconfig.ExecutionModeExistingExecutable, Transport: mcpconfig.ServerTypeStdio,
		Configuration: mcpconfig.MCPServerConfiguration{
			Command: "tool", Args: []string{"--api-key=raw-value"},
		},
	})
	require.NoError(t, err)
	argsRead := f.do(http.MethodGet, path+"/"+legacyArgs.ID, token, "")
	require.Equal(t, http.StatusOK, argsRead.Code, argsRead.Body.String())
	require.NotContains(t, argsRead.Body.String(), "raw-value")
	require.Contains(t, argsRead.Body.String(), `"connection.args"`)
	argsReplace := f.do(http.MethodPatch, path+"/"+legacyArgs.ID, token, `{
		"expected_revision":1,"connection":{"command":"tool"}
	}`)
	require.Equal(t, http.StatusConflict, argsReplace.Code, argsReplace.Body.String())
	require.Contains(t, argsReplace.Body.String(), "mcp_connection_unavailable")

	foreign := f.do(http.MethodGet,
		"/api/v1/external/workspaces/"+f.other+"/mcp-servers/"+server.ID, token, "")
	require.Equal(t, http.StatusNotFound, foreign.Code, foreign.Body.String())

	withoutGrant := externalMCPManagementToken(t, f, "agent_profiles")
	denied := f.do(http.MethodGet, path, withoutGrant, "")
	require.Equal(t, http.StatusForbidden, denied.Code, denied.Body.String())
	withoutExecution := externalMCPManagementToken(t, f, "workspaces")
	withoutExecutionDiscovery := externalManagementCapabilitiesResponse(t, f, withoutExecution)
	require.NotContains(t, withoutExecutionDiscovery.Operations.Read, "listMCPServers")
	require.NotContains(t, withoutExecutionDiscovery.Operations.Write, "createMCPServer")
	deniedRead := f.do(http.MethodGet, path, withoutExecution, "")
	require.Equal(t, http.StatusForbidden, deniedRead.Code, deniedRead.Body.String())
	deniedWrite := f.do(http.MethodPost, path, withoutExecution, `{
		"runtime_name":"denied-write","display_name":"Denied write",
		"execution_mode":"existing_executable","transport":"stdio",
		"connection":{"command":"denied"}
	}`)
	require.Equal(t, http.StatusForbidden, deniedWrite.Code, deniedWrite.Body.String())

	catalog.SetSecretBindingValidator(func(_ context.Context, _, secretID string) error {
		if secretID == "denied-secret" {
			return secrets.ErrOrgSecretNotPermitted
		}
		return nil
	})
	deniedBinding := f.do(http.MethodPost, path, token, `{
		"runtime_name":"denied-org","display_name":"Denied org",
		"execution_mode":"remote","transport":"http",
		"connection":{"url":"https://mcp.invalid/rpc"},
		"secret_bindings":[
			{"input_name":"Authorization","secret_id":"denied-secret"},
			{"input_name":"X-Token","secret_id":"allowed-secret"}
		]
	}`)
	require.Equal(t, http.StatusBadRequest, deniedBinding.Code, deniedBinding.Body.String())

	reusedCredential := f.do(http.MethodPatch, path+"/"+server.ID, token, `{
		"expected_revision":2,"execution_mode":"remote","transport":"http",
		"connection":{"url":"https://mcp.invalid/new-destination"},
		"secret_bindings":[{"input_name":"Authorization","secret_id":"denied-secret"}]
	}`)
	require.Equal(t, http.StatusBadRequest, reusedCredential.Code, reusedCredential.Body.String())
	unchanged := getExternalMCPDefinition(t, f, token, f.workspace, server.ID)
	require.Equal(t, int64(2), unchanged.Revision)

	catalog.SetTeamManagementAuthorizer(func(context.Context, string, bool) error {
		return errors.New("team management denied")
	})
	protected := f.do(http.MethodPost, path, token, `{
		"runtime_name":"protected-tools","display_name":"Protected tools",
		"execution_mode":"existing_executable","transport":"stdio",
		"connection":{"command":"protected"}
	}`)
	require.Equal(t, http.StatusForbidden, protected.Code, protected.Body.String())

	_, execErr := f.harness.db.Exec(`UPDATE workspaces SET owner_id = ? WHERE id = ?`, "another-account", f.workspace)
	require.NoError(t, execErr)
	revoked := f.do(http.MethodGet, path, token, "")
	require.Equal(t, http.StatusNotFound, revoked.Code, revoked.Body.String())
	require.NotContains(t, revoked.Body.String(), "allowed-secret")
}

func TestExternalMCPProfileSelections(t *testing.T) {
	gin.SetMode(gin.TestMode)
	f, repo, catalog, _ := newExternalMCPFixture(t)
	token := externalMCPManagementToken(t, f, "workspaces", "agent_profiles", "configure_execution")
	discovery := externalManagementCapabilitiesResponse(t, f, token)
	require.Contains(t, discovery.Operations.Read, "getAgentProfileMCPSelections")
	require.Contains(t, discovery.Operations.Write, "replaceAgentProfileMCPSelections")
	catalog.SetSecretBindingValidator(func(context.Context, string, string) error { return nil })
	path := "/api/v1/external/workspaces/" + f.workspace + "/mcp-servers"
	first := f.do(http.MethodPost, path, token, `{
		"runtime_name":"first-tools","display_name":"First tools",
		"execution_mode":"existing_executable","transport":"stdio",
		"connection":{"command":"first"}
	}`)
	require.Equal(t, http.StatusCreated, first.Code, first.Body.String())
	var firstServer struct {
		ID string `json:"id"`
	}
	require.NoError(t, json.Unmarshal(first.Body.Bytes(), &firstServer))
	second := f.do(http.MethodPost, path, token, `{
		"runtime_name":"second-tools","display_name":"Second tools",
		"execution_mode":"existing_executable","transport":"stdio",
		"connection":{"command":"second"}
	}`)
	require.Equal(t, http.StatusCreated, second.Code, second.Body.String())
	var secondServer struct {
		ID string `json:"id"`
	}
	require.NoError(t, json.Unmarshal(second.Body.Bytes(), &secondServer))

	selectionsPath := "/api/v1/external/workspaces/" + f.workspace +
		"/agent-profiles/global-profile/mcp-selections"
	empty := f.do(http.MethodGet, selectionsPath, token, "")
	require.Equal(t, http.StatusOK, empty.Code, empty.Body.String())
	require.Contains(t, empty.Body.String(), `"definition_ids":[]`)

	replaced := f.do(http.MethodPut, selectionsPath, token, `{
		"expected_definition_ids":[],"definition_ids":["`+firstServer.ID+`"]
	}`)
	require.Equal(t, http.StatusOK, replaced.Code, replaced.Body.String())
	require.Contains(t, replaced.Body.String(), firstServer.ID)

	competing := f.do(http.MethodPut, selectionsPath, token, `{
		"expected_definition_ids":[],"definition_ids":["`+secondServer.ID+`"]
	}`)
	require.Equal(t, http.StatusConflict, competing.Code, competing.Body.String())
	require.Contains(t, competing.Body.String(), "mcp_selection_conflict")
	current := f.do(http.MethodGet, selectionsPath, token, "")
	require.Contains(t, current.Body.String(), firstServer.ID)
	require.NotContains(t, current.Body.String(), secondServer.ID)

	secondWrite := f.do(http.MethodPut, selectionsPath, token, `{
		"expected_definition_ids":["`+firstServer.ID+`"],
		"definition_ids":["`+firstServer.ID+`","`+secondServer.ID+`"]
	}`)
	require.Equal(t, http.StatusOK, secondWrite.Code, secondWrite.Body.String())

	repo.mu.Lock()
	writesBefore := repo.conditionalWrites
	repo.mu.Unlock()
	sameSnapshot := f.do(http.MethodPut, selectionsPath, token, `{
		"expected_definition_ids":["`+firstServer.ID+`","`+secondServer.ID+`"],
		"definition_ids":["`+secondServer.ID+`","`+firstServer.ID+`"]
	}`)
	require.Equal(t, http.StatusOK, sameSnapshot.Code, sameSnapshot.Body.String())
	repo.mu.Lock()
	require.Equal(t, writesBefore, repo.conditionalWrites)
	repo.mu.Unlock()

	otherWorkspace := "/api/v1/external/workspaces/" + f.other +
		"/agent-profiles/global-profile/mcp-selections"
	other := f.do(http.MethodGet, otherWorkspace, token, "")
	require.Equal(t, http.StatusNotFound, other.Code, other.Body.String())

	missingExpected := f.do(http.MethodPut, selectionsPath, token, `{"definition_ids":[]}`)
	require.Equal(t, http.StatusBadRequest, missingExpected.Code, missingExpected.Body.String())
	missingDefinitions := f.do(http.MethodPut, selectionsPath, token, `{"expected_definition_ids":[]}`)
	require.Equal(t, http.StatusBadRequest, missingDefinitions.Code, missingDefinitions.Body.String())
	nullID := f.do(http.MethodPut, selectionsPath, token, `{
		"expected_definition_ids":["`+firstServer.ID+`","`+secondServer.ID+`"],
		"definition_ids":[null]
	}`)
	require.Equal(t, http.StatusBadRequest, nullID.Code, nullID.Body.String())
	stillSelected := f.do(http.MethodGet, selectionsPath, token, "")
	require.Contains(t, stillSelected.Body.String(), firstServer.ID)
	require.Contains(t, stillSelected.Body.String(), secondServer.ID)

	foreign := f.do(http.MethodPut, selectionsPath, token, `{
		"expected_definition_ids":["`+firstServer.ID+`","`+secondServer.ID+`"],
		"definition_ids":["missing-definition"]
	}`)
	require.Equal(t, http.StatusBadRequest, foreign.Code, foreign.Body.String())
	preserved := f.do(http.MethodGet, selectionsPath, token, "")
	require.Contains(t, preserved.Body.String(), firstServer.ID)
	require.Contains(t, preserved.Body.String(), secondServer.ID)

	office := f.do(http.MethodGet, "/api/v1/external/workspaces/"+f.officeWorkspace+
		"/agent-profiles/office-profile/mcp-selections", token, "")
	require.Equal(t, http.StatusNotFound, office.Code, office.Body.String())

	withoutProfileGrant := externalMCPManagementToken(t, f, "workspaces")
	denied := f.do(http.MethodGet, selectionsPath, withoutProfileGrant, "")
	require.Equal(t, http.StatusForbidden, denied.Code, denied.Body.String())
	withoutExecutionOptIn := externalMCPManagementToken(t, f, "workspaces", "agent_profiles")
	withoutExecutionDiscovery := externalManagementCapabilitiesResponse(t, f, withoutExecutionOptIn)
	require.NotContains(t, withoutExecutionDiscovery.Operations.Read, "getAgentProfileMCPSelections")
	deniedDetailedRead := f.do(http.MethodGet, selectionsPath, withoutExecutionOptIn, "")
	require.Equal(t, http.StatusForbidden, deniedDetailedRead.Code, deniedDetailedRead.Body.String())

	// The workspace revision record remains untouched by a failed write.
	repo.mu.Lock()
	stored := len(repo.selections[externalMCPSelectionKey(
		mcpconfig.SelectionScopeProfile, f.workspace, "global-profile",
	)])
	repo.mu.Unlock()
	require.Equal(t, 2, stored)
}
