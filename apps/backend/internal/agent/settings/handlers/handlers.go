package handlers

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/kandev/kandev/internal/agent/agents"
	"github.com/kandev/kandev/internal/agent/managedruntime"
	"github.com/kandev/kandev/internal/agent/mcpconfig"
	"github.com/kandev/kandev/internal/agent/mcpconfig/registry"
	"github.com/kandev/kandev/internal/agent/settings/controller"
	"github.com/kandev/kandev/internal/agent/settings/dto"
	"github.com/kandev/kandev/internal/authz"
	"github.com/kandev/kandev/internal/common/httpmw"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/executors/policy"
	ws "github.com/kandev/kandev/pkg/websocket"
	"go.uber.org/zap"
)

const queryTrue = "true"

var availableAgentsBroadcastTimeout = 10 * time.Second

// hostCLIWarmupTimeout bounds the background vendor CLI model refresh started
// by a discovery request.
var hostCLIWarmupTimeout = 30 * time.Second

type Handlers struct {
	controller  *controller.Controller
	hub         Broadcaster
	logger      *logger.Logger
	interlock   gin.HandlerFunc
	catalog     *mcpconfig.CatalogService
	selections  *mcpconfig.SelectionService
	marketplace *registry.MarketplaceService
}

type Broadcaster interface {
	Broadcast(msg *ws.Message)
}

func NewHandlers(ctrl *controller.Controller, hub Broadcaster, log *logger.Logger, interlockToken string) *Handlers {
	return &Handlers{
		controller: ctrl,
		hub:        hub,
		logger:     log.WithFields(zap.String("component", "agent-settings-handlers")),
		interlock:  httpmw.InterimSettingsInterlock(interlockToken),
	}
}

func RegisterRoutes(router *gin.Engine, ctrl *controller.Controller, hub Broadcaster, log *logger.Logger, interlockToken string) {
	RegisterRoutesWithMCPCatalog(router, ctrl, hub, log, interlockToken, nil, nil)
}

// RegisterRoutesWithMCPCatalog registers agent settings and the workspace MCP catalog.
func RegisterRoutesWithMCPCatalog(
	router *gin.Engine,
	ctrl *controller.Controller,
	hub Broadcaster,
	log *logger.Logger,
	interlockToken string,
	repo mcpconfig.CatalogRepository,
	authorizer mcpconfig.WorkspaceAuthorizer,
) {
	RegisterRoutesWithMCPCatalogAndMarketplace(router, ctrl, hub, log, interlockToken, repo, authorizer, nil)
}

// RegisterRoutesWithMCPCatalogAndMarketplace registers catalog and discovery dependencies.
func RegisterRoutesWithMCPCatalogAndMarketplace(
	router *gin.Engine,
	ctrl *controller.Controller,
	hub Broadcaster,
	log *logger.Logger,
	interlockToken string,
	repo mcpconfig.CatalogRepository,
	authorizer mcpconfig.WorkspaceAuthorizer,
	marketplace *registry.MarketplaceService,
) {
	RegisterRoutesWithMCPCatalogAndMarketplaceAndSelections(
		router, ctrl, hub, log, interlockToken, repo, authorizer, marketplace, nil,
	)
}

// RegisterRoutesWithMCPCatalogAndMarketplaceAndSelections registers the MCP
// catalog, marketplace, and typed scope-selection APIs.
func RegisterRoutesWithMCPCatalogAndMarketplaceAndSelections(
	router *gin.Engine,
	ctrl *controller.Controller,
	hub Broadcaster,
	log *logger.Logger,
	interlockToken string,
	repo mcpconfig.CatalogRepository,
	authorizer mcpconfig.WorkspaceAuthorizer,
	marketplace *registry.MarketplaceService,
	selections *mcpconfig.SelectionService,
	configureCatalog ...func(*mcpconfig.CatalogService),
) {
	// Wire the install job store with the same broadcaster used by other
	// agent-settings notifications so streaming install events reach the UI.
	if ctrl != nil {
		ctrl.SetJobBroadcaster(hub)
	}
	handlers := NewHandlers(ctrl, hub, log, interlockToken)
	if repo != nil {
		catalog := mcpconfig.NewCatalogService(repo)
		catalog.SetWorkspaceAuthorizer(authorizer)
		for _, configure := range configureCatalog {
			configure(catalog)
		}
		if selections != nil {
			selections.ConfigureCatalogUsage(catalog)
		}
		handlers.catalog = catalog
	}
	handlers.marketplace = marketplace
	handlers.selections = selections
	handlers.registerHTTP(router)
}

func (h *Handlers) registerHTTP(router *gin.Engine) {
	api := router.Group("/api/v1")
	// Agents, agent profiles and the runtimes behind them are org configuration:
	// org.config.manage is the scope that names exactly this surface. Reads stay
	// open to any identity; every mutation is gated. h.interlock is a
	// concurrent-edit guard, not an authorization check, so it does not stand in
	// for this.
	cfg := authz.RequireOrgScope(authz.ScopeOrgConfigManage)
	api.GET("/agents/discovery", h.httpDiscoverAgents)
	api.GET("/agents/available", h.httpListAvailableAgents)
	api.GET("/agents", h.httpListAgents)
	api.GET("/agents/:id/mcp-discovery", h.httpDiscoverAgentMCP)
	api.POST("/agents/:id/plugin-discovery", cfg, h.httpDiscoverCopilotPlugins)
	api.POST("/agents", cfg, h.interlock, h.httpCreateAgent)
	api.POST("/agents/tui", cfg, h.interlock, h.httpCreateCustomTUIAgent)
	api.GET("/agents/tui/mcp-strategies", h.httpListMCPStrategies)
	api.PATCH("/agents/tui/:id/mcp", cfg, h.interlock, h.httpUpdateCustomTUIAgentMCP)
	api.GET("/agents/:id", h.httpGetAgent)
	api.PATCH("/agents/:id", cfg, h.interlock, h.httpUpdateAgent)
	api.DELETE("/agents/:id", cfg, h.interlock, h.httpDeleteAgent)
	api.POST("/agents/:id/profiles", cfg, h.interlock, h.httpCreateProfile)
	api.PUT("/agents/:id/profiles/order", cfg, h.interlock, h.httpReorderAgentProfiles)
	api.GET("/agents/:id/logo", h.httpGetAgentLogo)
	api.GET("/agent-models/:agentName", h.httpGetAgentModels)
	api.POST("/agent-models/:agentName/probe", cfg, h.httpProbeAgentProfile)
	api.POST("/agent-models/:agentName/resolve", h.httpResolveAgentModelConfig)
	api.POST("/agent-command-preview/:agentName", h.httpPreviewAgentCommand)
	api.POST("/agent-install/:agentName", cfg, h.interlock, h.httpInstallAgent)
	api.GET("/agent-update/status", h.httpListAgentUpdateStatuses)
	api.POST("/agent-update/grok-acp/retry", cfg, h.interlock, h.httpRetryGrokUpdateCheck)
	api.PATCH("/agent-update/:agentName/automatic", cfg, h.interlock, h.httpSetAutomaticRuntimeUpdates)
	api.GET("/agent-update/:agentName/preview", h.httpPreviewAgentUpdate)
	api.GET("/agent-install/jobs", h.httpListInstallJobs)
	api.GET("/agent-install/jobs/:id", h.httpGetInstallJob)
	api.POST("/agent-update/:agentName", cfg, h.interlock, h.httpUpdateAgentRuntime)
	api.GET("/agent-update/jobs", h.httpListAgentUpdateJobs)
	api.GET("/agent-update/jobs/:id", h.httpGetAgentUpdateJob)
	api.PATCH("/agent-profiles/:id", cfg, h.interlock, h.httpUpdateProfile)
	api.DELETE("/agent-profiles/:id", cfg, h.interlock, h.httpDeleteProfile)
	api.POST("/agent-profiles/:id/duplicate", cfg, h.interlock, h.httpDuplicateProfile)
	api.GET("/agent-profiles/:id/mcp-config", h.httpGetProfileMcpConfig)
	api.POST("/agent-profiles/:id/mcp-config", cfg, h.interlock, h.httpUpdateProfileMcpConfig)
	api.GET("/agent-profiles/:id/mcp-selections", h.httpListProfileMCPSelections)
	api.PUT("/agent-profiles/:id/mcp-selections", h.interlock, h.httpReplaceProfileMCPSelections)
	api.GET("/repositories/:id/mcp-selections", h.httpListRepositoryMCPSelections)
	api.PUT("/repositories/:id/mcp-selections", h.interlock, h.httpReplaceRepositoryMCPSelections)
	api.GET("/tasks/:id/mcp-selections", h.httpListTaskMCPSelections)
	api.PUT("/tasks/:id/mcp-selections", h.interlock, h.httpReplaceTaskMCPSelections)
	api.GET("/task-sessions/:id/mcp-selections", h.httpListTaskSessionMCPSelections)
	api.PUT("/task-sessions/:id/mcp-selections", h.interlock, h.httpReplaceTaskSessionMCPSelections)
	api.GET("/workspaces/:id/mcp-profile-owners", h.httpListMCPProfileOwners)
	api.GET("/workspaces/:id/mcp-profile-owners/:profileID", h.httpGetMCPProfileOwner)
	api.GET("/workspaces/:id/mcp-servers", h.httpListMCPCatalog)
	api.POST("/workspaces/:id/mcp-servers", h.interlock, h.httpCreateMCPCatalog)
	api.GET("/workspaces/:id/mcp-servers/:serverID", h.httpGetMCPCatalog)
	api.GET("/workspaces/:id/mcp-servers/:serverID/usage", h.httpMCPCatalogUsage)
	api.PATCH("/workspaces/:id/mcp-servers/:serverID", h.interlock, h.httpUpdateMCPCatalog)
	api.DELETE("/workspaces/:id/mcp-servers/:serverID", h.interlock, h.httpDeleteMCPCatalog)
	api.GET("/mcp-marketplace", h.httpSearchMCPMarketplace)
	api.GET("/mcp-marketplace/entry", h.httpGetMCPMarketplaceEntry)
	api.POST("/mcp-marketplace/refresh", h.interlock, h.httpRefreshMCPMarketplace)
	api.POST("/workspaces/:id/mcp-marketplace/install", h.interlock, h.httpInstallMCPMarketplace)
	// The owner release is the only way to lift a provider account-block hold;
	// profile edits and enablement never release it.
	api.POST("/agent-profiles/:id/account-block/release", cfg, h.interlock, h.httpReleaseAccountBlock)
	api.GET("/routing/circuits", h.httpListRoutingCircuits)
}

func (h *Handlers) httpDiscoverAgents(c *gin.Context) {
	h.controller.InvalidateDiscoveryCache()
	resp, err := h.controller.ListDiscovery(c.Request.Context())
	if errors.Is(err, policy.ErrHostDisabled) {
		c.JSON(http.StatusForbidden, policy.DescribeDenial(err))
		return
	}
	if err != nil {
		h.logger.Error("failed to discover agents", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to discover agents"})
		return
	}
	c.JSON(http.StatusOK, resp)
	h.broadcastAvailableAgentsAsync()
	// An Agents settings page load and a Rescan both land here. Re-read any
	// stale vendor CLI catalogue off the response path so the model selector
	// reflects the CLI currently on disk.
	h.warmHostCLIModelsAsync()
}

// warmHostCLIModelsAsync refreshes stale vendor CLI model catalogues without
// delaying the discovery response.
func (h *Handlers) warmHostCLIModelsAsync() {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), hostCLIWarmupTimeout)
		defer cancel()
		h.controller.WarmHostCLIModels(ctx)
	}()
}

func (h *Handlers) httpListAvailableAgents(c *gin.Context) {
	resp, err := h.controller.ListAvailableAgents(c.Request.Context())
	if err != nil {
		h.logger.Error("failed to list available agents", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to list available agents"})
		return
	}
	c.JSON(http.StatusOK, resp)
}

// httpInstallAgent enqueues an async install and returns the job snapshot.
// The install runs in a goroutine; clients track progress via WS
// (agent.install.started/output/finished) or by polling /agent-install/jobs/:id.
//
// Idempotent: a second POST for the same agent while a job is running returns
// the existing job_id rather than starting a duplicate.
func (h *Handlers) httpInstallAgent(c *gin.Context) {
	name, ok := requireAgentName(c)
	if !ok {
		return
	}
	h.enqueueMaintenance(c, name, "install", func() (any, error) {
		return h.controller.EnqueueInstall(name)
	}, classifyInstallError)
}

func (h *Handlers) httpUpdateAgentRuntime(c *gin.Context) {
	name, ok := requireAgentName(c)
	if !ok {
		return
	}
	var request dto.AgentUpdateRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "target version is required"})
		return
	}
	request.TargetVersion = strings.TrimSpace(request.TargetVersion)
	request.TargetFamily = strings.TrimSpace(request.TargetFamily)
	if request.UseDefault && (request.TargetVersion != "" || request.TargetFamily != "" || request.ExpectedRuntimeRevision != 0) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "target version and use_default cannot be combined"})
		return
	}
	if request.TargetFamily != "" && request.TargetFamily != "v2" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "target family is invalid"})
		return
	}
	if h.controller.IsHarnessUpdate(name) && (request.TargetVersion != "" || request.UseDefault) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "self-update does not accept a target version or use_default"})
		return
	}
	if !h.controller.IsHarnessUpdate(name) && !request.UseDefault && request.TargetVersion == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "target version is required"})
		return
	}
	if request.ReviewedRuntime != nil && !validReviewedRuntimeRequest(c, name, h, request) {
		return
	}
	h.enqueueMaintenance(c, name, "update", func() (any, error) {
		if request.UseDefault {
			return h.controller.EnqueueAgentUpdateUseDefault(c.Request.Context(), name)
		}
		if request.TargetFamily == "v2" {
			if request.ExpectedRuntimeRevision == 0 {
				return nil, controller.ErrRuntimeMigrationUnsupported
			}
			return h.controller.EnqueueOpenCodeMigration(
				c.Request.Context(), name, request.TargetVersion, request.ExpectedRuntimeRevision,
			)
		}
		if request.ExpectedRuntimeRevision != 0 {
			return nil, controller.ErrRuntimeMigrationUnsupported
		}
		if request.ReviewedRuntime != nil {
			return h.controller.EnqueueReviewedAgentUpdate(
				c.Request.Context(), name, request.TargetVersion, *request.ReviewedRuntime,
			)
		}
		return h.controller.EnqueueAgentUpdate(c.Request.Context(), name, request.TargetVersion)
	}, classifyUpdateError)
}

// validReviewedRuntimeRequest keeps review evidence on the ordinary pinned
// update form. Migration, return-to-default, harness, and revision-shaped
// requests keep their legacy wire contracts and reject mixed evidence.
func validReviewedRuntimeRequest(
	c *gin.Context,
	name string,
	h *Handlers,
	request dto.AgentUpdateRequest,
) bool {
	if h.controller.IsHarnessUpdate(name) ||
		request.UseDefault ||
		request.TargetFamily != "" ||
		request.ExpectedRuntimeRevision != 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "reviewed runtime cannot be combined with this update form"})
		return false
	}
	evidence := request.ReviewedRuntime
	if evidence == nil ||
		strings.TrimSpace(evidence.RuntimeID) == "" ||
		strings.TrimSpace(evidence.Package) == "" ||
		strings.TrimSpace(evidence.CurrentVersion) == "" ||
		strings.TrimSpace(evidence.EffectiveVersion) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "reviewed runtime evidence is incomplete"})
		return false
	}
	return true
}

func (h *Handlers) httpPreviewAgentUpdate(c *gin.Context) {
	name, ok := requireAgentName(c)
	if !ok {
		return
	}
	targetVersion := strings.TrimSpace(c.Query("target_version"))
	targetFamily := strings.TrimSpace(c.Query("target_family"))
	useDefault := false
	if raw := strings.TrimSpace(c.Query("use_default")); raw != "" {
		parsed, err := strconv.ParseBool(raw)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "use_default must be a boolean"})
			return
		}
		useDefault = parsed
	}
	if useDefault && (targetVersion != "" || targetFamily != "") {
		c.JSON(http.StatusBadRequest, gin.H{"error": "target version and use_default cannot be combined"})
		return
	}
	extendUpdateStatusWriteDeadline(c)
	var preview *dto.AgentUpdatePreviewDTO
	var err error
	switch {
	case targetFamily != "":
		if useDefault {
			c.JSON(http.StatusBadRequest, gin.H{"error": "target family cannot be combined with use_default"})
			return
		}
		preview, err = h.controller.PreviewAgentUpdateFamily(c.Request.Context(), name, targetVersion, targetFamily)
	case useDefault:
		preview, err = h.controller.PreviewAgentUpdateUseDefault(c.Request.Context(), name)
	default:
		preview, err = h.controller.PreviewAgentUpdate(c.Request.Context(), name, targetVersion)
	}
	if err == nil {
		c.JSON(http.StatusOK, preview)
		return
	}
	if status, message, matched := classifyUpdatePreviewError(err); matched {
		c.JSON(status, gin.H{"error": message})
		return
	}
	h.logger.Error("failed to preview agent runtime update", zap.String("agent", name), zap.Error(err))
	c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to preview agent update"})
}

func (h *Handlers) httpRetryGrokUpdateCheck(c *gin.Context) {
	h.controller.InvalidateNativeUpdateCheck("grok-acp")
	h.httpListAgentUpdateStatuses(c)
}

func (h *Handlers) httpListAgentUpdateStatuses(c *gin.Context) {
	extendUpdateStatusWriteDeadline(c)
	resp, err := h.controller.ListAgentUpdateStatuses(c.Request.Context())
	if err != nil {
		h.logger.Error("failed to list agent runtime update statuses", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to list agent update statuses"})
		return
	}
	c.JSON(http.StatusOK, resp)
}

func (h *Handlers) broadcastProfileMCPConfigUpdated(profileID, workspaceID string) {
	if h.hub == nil || profileID == "" {
		return
	}
	var scopedWorkspaceID any
	if workspaceID != "" {
		scopedWorkspaceID = workspaceID
	}
	notification, err := ws.NewNotification(ws.ActionAgentProfileMCPConfigUpdated, gin.H{
		"profile_id":   profileID,
		"workspace_id": scopedWorkspaceID,
	})
	if err != nil {
		return
	}
	if workspaceID != "" {
		workspaceHub, ok := h.hub.(interface {
			BroadcastToWorkspaceOrDrop(string, *ws.Message)
		})
		if ok {
			workspaceHub.BroadcastToWorkspaceOrDrop(workspaceID, notification)
		}
		return
	}
	//ws:global profile MCP updates without workspace ownership are global.
	h.hub.Broadcast(notification)
}

func requireAgentName(c *gin.Context) (string, bool) {
	name := strings.TrimSpace(c.Param("agentName"))
	if name == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "agent name is required"})
		return "", false
	}
	return name, true
}

func writeMaintenanceConflictIfPresent(c *gin.Context, err error) bool {
	var conflict *controller.MaintenanceConflictError
	if !errors.As(err, &conflict) {
		return false
	}
	writeMaintenanceConflict(c, conflict)
	return true
}

func writeReviewChangedIfPresent(c *gin.Context, err error) bool {
	if !errors.Is(err, controller.ErrRuntimeReviewChanged) {
		return false
	}
	c.JSON(http.StatusConflict, gin.H{
		"error": "runtime changed after review; refresh the preview",
		"code":  "runtime_review_changed",
	})
	return true
}

type maintenanceErrorClassifier func(error) (int, string, bool)

func (h *Handlers) enqueueMaintenance(
	c *gin.Context,
	name string,
	kind string,
	enqueue func() (any, error),
	classify maintenanceErrorClassifier,
) {
	job, err := enqueue()
	if err == nil {
		c.JSON(http.StatusAccepted, job)
		return
	}
	if policy.ErrorCode(err) != "" {
		c.JSON(http.StatusForbidden, policy.DescribeDenial(err))
		return
	}
	if writeMaintenanceConflictIfPresent(c, err) {
		return
	}
	if writeReviewChangedIfPresent(c, err) {
		return
	}
	if status, message, matched := classify(err); matched {
		c.JSON(status, gin.H{"error": message})
		return
	}
	h.logger.Error("failed to enqueue agent maintenance",
		zap.String("agent", name), zap.String("kind", kind), zap.Error(err))
	c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to enqueue agent " + kind})
}

func classifyInstallError(err error) (int, string, bool) {
	switch {
	case errors.Is(err, controller.ErrAgentNotFound):
		return http.StatusNotFound, "agent not found", true
	case errors.Is(err, controller.ErrInstallScriptEmpty):
		return http.StatusBadRequest, "agent has no install script", true
	case errors.Is(err, controller.ErrJobStoreUnavailable):
		return http.StatusServiceUnavailable, "install service not ready", true
	default:
		return 0, "", false
	}
}

func classifyUpdateError(err error) (int, string, bool) {
	switch {
	case errors.Is(err, controller.ErrAgentNotFound):
		return http.StatusNotFound, "agent not found", true
	case errors.Is(err, controller.ErrRuntimeUpdateUnsupported):
		return http.StatusBadRequest, "agent runtime update unsupported", true
	case errors.Is(err, controller.ErrRuntimeUpdaterUnavailable):
		return http.StatusServiceUnavailable, "agent update service not ready", true
	case errors.Is(err, controller.ErrRuntimeUpdateTargetRequired):
		return http.StatusBadRequest, "target version is required", true
	case errors.Is(err, controller.ErrRuntimeUpdateTargetInvalid):
		return http.StatusBadRequest, "target version is invalid", true
	case errors.Is(err, controller.ErrRuntimeUpdateTargetMissing):
		return http.StatusBadRequest, "target version is not published", true
	case errors.Is(err, controller.ErrRuntimeReviewInvalid):
		return http.StatusBadRequest, "runtime review evidence is invalid", true
	case errors.Is(err, controller.ErrRuntimeReviewChanged):
		return http.StatusConflict, "runtime changed after review; refresh the preview", true
	case errors.Is(err, controller.ErrRuntimeMigrationUnsupported):
		return http.StatusBadRequest, "OpenCode runtime migration is unavailable", true
	case errors.Is(err, controller.ErrRuntimeMigrationBlocked):
		return http.StatusConflict, "OpenCode runtime migration is blocked by active work", true
	case errors.Is(err, managedruntime.ErrOpenCodeSelectionRevisionConflict):
		return http.StatusConflict, "OpenCode runtime changed; refresh the preview", true
	default:
		return 0, "", false
	}
}

func classifyUpdatePreviewError(err error) (int, string, bool) {
	if status, message, matched := classifyUpdateError(err); matched {
		return status, message, true
	}
	if errors.Is(err, controller.ErrRuntimeUpdatePreviewFailed) {
		return http.StatusBadGateway, "unable to resolve runtime versions", true
	}
	if errors.Is(err, controller.ErrRuntimeUpdateTargetInvalid) {
		return http.StatusBadRequest, "target version is invalid", true
	}
	if errors.Is(err, controller.ErrRuntimeUpdateTargetMissing) {
		return http.StatusBadRequest, "target version is not published", true
	}
	if errors.Is(err, controller.ErrRuntimeMigrationUnsupported) {
		return http.StatusBadRequest, "OpenCode runtime migration is unavailable", true
	}
	return 0, "", false
}

func (h *Handlers) httpListAgentUpdateJobs(c *gin.Context) {
	c.JSON(http.StatusOK, dto.ListAgentUpdateJobsResponse{Jobs: h.controller.ListAgentUpdateJobs()})
}

func (h *Handlers) httpGetAgentUpdateJob(c *gin.Context) {
	id := strings.TrimSpace(c.Param("id"))
	if id == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "job id is required"})
		return
	}
	job, ok := h.controller.GetAgentUpdateJob(id)
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "job not found"})
		return
	}
	c.JSON(http.StatusOK, job)
}

func writeMaintenanceConflict(c *gin.Context, conflict *controller.MaintenanceConflictError) {
	c.JSON(http.StatusConflict, gin.H{
		"error":         conflict.Error(),
		"active_job_id": conflict.Active.JobID,
		"active_kind":   conflict.Active.Kind,
	})
}

func (h *Handlers) httpListInstallJobs(c *gin.Context) {
	c.JSON(http.StatusOK, dto.ListInstallJobsResponse{Jobs: h.controller.ListInstallJobs()})
}

func (h *Handlers) httpGetInstallJob(c *gin.Context) {
	id := strings.TrimSpace(c.Param("id"))
	if id == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "job id is required"})
		return
	}
	job, ok := h.controller.GetInstallJob(id)
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "job not found"})
		return
	}
	c.JSON(http.StatusOK, job)
}

func (h *Handlers) broadcastAvailableAgentsAsync() {
	if h.hub == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), availableAgentsBroadcastTimeout)
		defer cancel()

		availableResp, err := h.controller.ListAvailableAgents(ctx)
		if err != nil {
			h.logger.Error("failed to list available agents for broadcast", zap.Error(err))
			return
		}
		notification, _ := ws.NewNotification(ws.ActionAgentAvailableUpdated, gin.H{
			"agents": availableResp.Agents,
		})
		h.hub.Broadcast(notification)
	}()
}

func canManageAgentSettings(c *gin.Context) bool {
	return authz.SubjectOrgScopes(authz.SubjectFromGin(c)).Has(authz.ScopeOrgConfigManage)
}

func (h *Handlers) httpListAgents(c *gin.Context) {
	var resp *dto.ListAgentsResponse
	var err error
	if canManageAgentSettings(c) {
		resp, err = h.controller.ListAgentsForSettings(c.Request.Context())
	} else {
		resp, err = h.controller.ListAgents(c.Request.Context())
	}
	if err != nil {
		h.logger.Error("failed to list agents", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to list agents"})
		return
	}
	c.JSON(http.StatusOK, resp)
}

type createAgentRequest struct {
	Name        string                      `json:"name"`
	WorkspaceID *string                     `json:"workspace_id,omitempty"`
	Profiles    []createAgentProfileRequest `json:"profiles,omitempty"`
}

type createAgentProfileRequest struct {
	ExecutionGrade          string                 `json:"execution_grade,omitempty"`
	Name                    string                 `json:"name"`
	Model                   string                 `json:"model"`
	FallbackModel           string                 `json:"fallback_model,omitempty"`
	AutoFallback            bool                   `json:"auto_fallback"`
	RequireExactModel       bool                   `json:"require_exact_model"`
	CursorMCPAuthEnabled    *bool                  `json:"cursor_mcp_auth_enabled,omitempty"`
	CursorPluginsMCPEnabled *bool                  `json:"cursor_plugins_mcp_enabled,omitempty"`
	Mode                    string                 `json:"mode,omitempty"`
	CLIFlags                []dto.CLIFlagDTO       `json:"cli_flags,omitempty"`
	EnvVars                 []dto.ProfileEnvVarDTO `json:"env_vars,omitempty"`
	DevinSandboxInherited   bool                   `json:"devin_sandbox_inherited,omitempty"`
	CommandPrefix           string                 `json:"command_prefix,omitempty"`
}

func (h *Handlers) httpCreateAgent(c *gin.Context) {
	var body createAgentRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid payload"})
		return
	}
	if body.Name == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "name is required"})
		return
	}
	profiles := make([]controller.CreateAgentProfileRequest, 0, len(body.Profiles))
	for _, profile := range body.Profiles {
		if strings.TrimSpace(profile.Name) == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "profile name is required"})
			return
		}
		if err := (dto.ProfileCreateRequest{AgentID: body.Name, Name: profile.Name, ExecutionGrade: profile.ExecutionGrade}).Validate(); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		profiles = append(profiles, controller.CreateAgentProfileRequest{
			Name:                    profile.Name,
			ExecutionGrade:          profile.ExecutionGrade,
			Model:                   profile.Model,
			FallbackModel:           profile.FallbackModel,
			AutoFallback:            profile.AutoFallback,
			RequireExactModel:       profile.RequireExactModel,
			CursorMCPAuthEnabled:    profile.CursorMCPAuthEnabled,
			CursorPluginsMCPEnabled: profile.CursorPluginsMCPEnabled,
			Mode:                    profile.Mode,
			CLIFlags:                profile.CLIFlags,
			EnvVars:                 profile.EnvVars,
			DevinSandboxInherited:   profile.DevinSandboxInherited,
			CommandPrefix:           profile.CommandPrefix,
		})
	}
	resp, err := h.controller.CreateAgent(c.Request.Context(), controller.CreateAgentRequest{
		Name:        body.Name,
		WorkspaceID: body.WorkspaceID,
		Profiles:    profiles,
	})
	if err != nil {
		if writeClaudeExactModelAliasConflict(c, err) {
			return
		}
		if errors.Is(err, controller.ErrInvalidProfileEnvVars) || errors.Is(err, controller.ErrInvalidCommandPrefix) ||
			errors.Is(err, controller.ErrInvalidProviderConfig) || errors.Is(err, controller.ErrInvalidDevinPermissionIntent) ||
			errors.Is(err, controller.ErrRequireExactModelNeedsModel) || errors.Is(err, controller.ErrRequireExactModelUnsupported) {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		h.logger.Error("failed to create agent", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, resp)
}

const claudeExactModelAliasConflictMessage = "Choose a full model ID in Start model, or remove ANTHROPIC_MODEL from Environment Variables."

func writeClaudeExactModelAliasConflict(c *gin.Context, err error) bool {
	if !errors.Is(err, controller.ErrClaudeExactModelAliasConflict) {
		return false
	}
	c.JSON(http.StatusBadRequest, gin.H{
		"error":      claudeExactModelAliasConflictMessage,
		"error_code": controller.ClaudeExactModelAliasConflictErrorCode,
	})
	return true
}

func (h *Handlers) httpGetAgent(c *gin.Context) {
	var resp *dto.AgentDTO
	var err error
	if canManageAgentSettings(c) {
		resp, err = h.controller.GetAgentForSettings(c.Request.Context(), c.Param("id"))
	} else {
		resp, err = h.controller.GetAgent(c.Request.Context(), c.Param("id"))
	}
	if err != nil {
		if err == controller.ErrAgentNotFound {
			c.JSON(http.StatusNotFound, gin.H{"error": "agent not found"})
			return
		}
		h.logger.Error("failed to get agent", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to get agent"})
		return
	}
	c.JSON(http.StatusOK, resp)
}

type updateAgentRequest struct {
	WorkspaceID   *string `json:"workspace_id,omitempty"`
	SupportsMCP   *bool   `json:"supports_mcp,omitempty"`
	MCPConfigPath *string `json:"mcp_config_path,omitempty"`
}

func (h *Handlers) httpUpdateAgent(c *gin.Context) {
	var body updateAgentRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid payload"})
		return
	}
	resp, err := h.controller.UpdateAgent(c.Request.Context(), controller.UpdateAgentRequest{
		ID:            c.Param("id"),
		WorkspaceID:   body.WorkspaceID,
		SupportsMCP:   body.SupportsMCP,
		MCPConfigPath: body.MCPConfigPath,
	})
	if err != nil {
		if err == controller.ErrAgentNotFound {
			c.JSON(http.StatusNotFound, gin.H{"error": "agent not found"})
			return
		}
		h.logger.Error("failed to update agent", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to update agent"})
		return
	}
	c.JSON(http.StatusOK, resp)
}

func (h *Handlers) httpDeleteAgent(c *gin.Context) {
	if err := h.controller.DeleteAgent(c.Request.Context(), c.Param("id")); err != nil {
		if err == controller.ErrAgentNotFound {
			c.JSON(http.StatusNotFound, gin.H{"error": "agent not found"})
			return
		}
		h.logger.Error("failed to delete agent", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to delete agent"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"success": true})
	h.broadcastAvailableAgentsAsync()
}

type commandPreviewRequest struct {
	Model                  string           `json:"model"`
	PermissionSettings     map[string]bool  `json:"permission_settings"`
	CLIPassthrough         bool             `json:"cli_passthrough"`
	CLIFlags               []dto.CLIFlagDTO `json:"cli_flags"`
	CommandPrefix          string           `json:"command_prefix,omitempty"`
	CopilotSelectedPlugins []string         `json:"copilot_selected_plugins,omitempty"`
}

func (h *Handlers) httpPreviewAgentCommand(c *gin.Context) {
	agentName := c.Param("agentName")
	if agentName == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "agent name is required"})
		return
	}

	var body commandPreviewRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid payload"})
		return
	}

	resp, err := h.controller.PreviewAgentCommand(c.Request.Context(), agentName, controller.CommandPreviewRequest{
		Model:                  body.Model,
		PermissionSettings:     body.PermissionSettings,
		CLIPassthrough:         body.CLIPassthrough,
		CLIFlags:               body.CLIFlags,
		CommandPrefix:          body.CommandPrefix,
		CopilotSelectedPlugins: body.CopilotSelectedPlugins,
	})
	if err != nil {
		h.logger.Error("failed to preview agent command", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, resp)
}

// httpGetAgentLogo serves agent SVG logos.
// Note: :id here is the agent name (e.g. "claude-code"), not the UUID used by other /agents/:id routes.
func (h *Handlers) httpGetAgentLogo(c *gin.Context) {
	agentName := c.Param("id")
	if agentName == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "agent name is required"})
		return
	}

	variant := agents.LogoLight
	if c.Query("variant") == "dark" {
		variant = agents.LogoDark
	}

	data, err := h.controller.GetAgentLogo(c.Request.Context(), agentName, variant)
	if err != nil {
		if err == controller.ErrAgentNotFound || err == controller.ErrLogoNotAvailable {
			c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
			return
		}
		h.logger.Error("failed to get agent logo", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to get agent logo"})
		return
	}

	c.Header("Cache-Control", "public, max-age=86400")
	c.Data(http.StatusOK, "image/svg+xml", data)
}

func (h *Handlers) httpGetAgentModels(c *gin.Context) {
	agentName := c.Param("agentName")
	if agentName == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "agent name is required"})
		return
	}

	// Check for refresh query parameter
	refresh := c.Query("refresh") == "true"

	resp, err := h.controller.FetchDynamicModels(c.Request.Context(), agentName, refresh)
	if code := policy.ErrorCode(err); code != "" {
		c.JSON(http.StatusForbidden, policy.DescribeDenial(err))
		return
	}
	if err != nil {
		if errors.Is(err, controller.ErrAgentNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "agent not found"})
			return
		}
		h.logger.Error("failed to fetch agent models", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, resp)
}
