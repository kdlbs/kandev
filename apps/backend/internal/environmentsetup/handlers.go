package environmentsetup

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/common/logger"
	taskmodels "github.com/kandev/kandev/internal/task/models"
)

// Handlers serves the profile-scoped environment setup HTTP routes.
type Handlers struct {
	service *Service
	logger  *logger.Logger
}

// NewHandlers creates the HTTP handlers.
func NewHandlers(service *Service, log *logger.Logger) *Handlers {
	if log == nil {
		log = logger.Default()
	}
	return &Handlers{service: service, logger: log.WithFields(zap.String("component", "environmentsetup-http"))}
}

// RegisterRoutes mounts all environment setup routes under
// /api/v1/executor-profiles/:profileId.
func RegisterRoutes(router *gin.Engine, service *Service, log *logger.Logger) {
	h := NewHandlers(service, log)
	router.GET("/api/v1/workspaces/:id/environment-setup-tasks", h.httpListSetupTasks)
	api := router.Group("/api/v1/executor-profiles/:profileId")
	api.GET("/environment-setup", h.httpSnapshot)
	api.DELETE("/environment-setup", h.httpRemove)
	api.GET("/environment-setup/revisions", h.httpListRevisions)
	api.POST("/environment-setup/revisions", h.httpCreateRevision)
	api.POST("/environment-setup/runs", h.httpStartRun)
	api.POST("/environment-setup/runs/:runId/cancel", h.httpCancelRun)
	api.POST("/environment-setup/runs/:runId/retry-cleanup", h.httpRetryRunCleanup)
	api.POST("/environment-setup/revisions/:revisionId/approve", h.httpApproveRevision)
	api.POST("/environment-setup/revisions/:revisionId/request-changes", h.httpRequestChanges)
	api.POST("/environment-setup/checks", h.httpStartCheck)
	api.POST("/environment-setup/checks/:checkId/cancel", h.httpCancelCheck)
	api.POST("/environment-setup/checks/:checkId/retry-cleanup", h.httpRetryCleanup)
	api.POST("/agent-readiness", h.httpAgentReadiness)
}

func (h *Handlers) httpSnapshot(c *gin.Context) {
	snapshot, err := h.service.GetSnapshot(c.Request.Context(), c.Param("profileId"))
	if err != nil {
		h.writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, snapshot)
}

func (h *Handlers) httpListSetupTasks(c *gin.Context) {
	tasks, err := h.service.ListSetupTasks(c.Request.Context(), c.Param("id"))
	if err != nil {
		h.writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"tasks": tasks})
}

func (h *Handlers) httpRemove(c *gin.Context) {
	err := h.service.RemoveSetup(c.Request.Context(), c.Param("profileId"))
	if err != nil {
		h.writeError(c, err)
		return
	}
	snapshot, snapErr := h.service.GetSnapshot(c.Request.Context(), c.Param("profileId"))
	if snapErr != nil {
		h.writeError(c, snapErr)
		return
	}
	c.JSON(http.StatusOK, snapshot)
}

func (h *Handlers) httpListRevisions(c *gin.Context) {
	revisions, err := h.service.ListRevisions(c.Request.Context(), c.Param("profileId"))
	if err != nil {
		h.writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"revisions": revisions})
}

func (h *Handlers) httpCreateRevision(c *gin.Context) {
	var input RevisionInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid payload: " + err.Error(), "code": "invalid_input"})
		return
	}
	var (
		view *RevisionView
		err  error
	)
	if input.SourceRevisionID != "" && input.SharedScript == "" && len(input.Repositories) == 0 && len(input.RequiredSecrets) == 0 {
		view, err = h.service.CreateManualRevisionFromSource(c.Request.Context(), c.Param("profileId"), input.SourceRevisionID)
	} else {
		view, err = h.service.CreateManualRevision(c.Request.Context(), c.Param("profileId"), input)
	}
	if err != nil {
		h.writeError(c, err)
		return
	}
	c.JSON(http.StatusCreated, view)
}

func (h *Handlers) httpStartRun(c *gin.Context) {
	var req StartRunRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid payload: " + err.Error(), "code": "invalid_input"})
		return
	}
	run, err := h.service.StartRun(c.Request.Context(), c.Param("profileId"), &req)
	if err != nil {
		h.writeError(c, err)
		return
	}
	c.JSON(http.StatusCreated, run)
}

func (h *Handlers) httpCancelRun(c *gin.Context) {
	if err := h.service.CancelRun(c.Request.Context(), c.Param("profileId"), c.Param("runId")); err != nil {
		h.writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"cancelled": true})
}

func (h *Handlers) httpRetryRunCleanup(c *gin.Context) {
	run, err := h.service.RetryRunCleanup(c.Request.Context(), c.Param("profileId"), c.Param("runId"))
	if err != nil {
		h.writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, runView(run))
}

type approveRequest struct {
	Digest         string                                     `json:"digest"`
	SecretBindings []taskmodels.EnvironmentSetupSecretBinding `json:"secret_bindings"`
}

func (h *Handlers) httpApproveRevision(c *gin.Context) {
	var req approveRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid payload: " + err.Error(), "code": "invalid_input"})
		return
	}
	check, err := h.service.ApproveRevision(c.Request.Context(), c.Param("profileId"), c.Param("revisionId"), req.Digest, req.SecretBindings)
	if err != nil {
		h.writeError(c, err)
		return
	}
	c.JSON(http.StatusAccepted, gin.H{"check": check})
}

func (h *Handlers) httpRequestChanges(c *gin.Context) {
	var req struct {
		Message string `json:"message"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid payload: " + err.Error(), "code": "invalid_input"})
		return
	}
	if err := h.service.RequestChanges(c.Request.Context(), c.Param("profileId"), c.Param("revisionId"), req.Message); err != nil {
		h.writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (h *Handlers) httpStartCheck(c *gin.Context) {
	var req StartCheckRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid payload: " + err.Error(), "code": "invalid_input"})
		return
	}
	check, err := h.service.StartCheck(c.Request.Context(), c.Param("profileId"), req)
	if err != nil {
		h.writeError(c, err)
		return
	}
	c.JSON(http.StatusCreated, check)
}

func (h *Handlers) httpCancelCheck(c *gin.Context) {
	check, err := h.service.CancelCheck(c.Request.Context(), c.Param("profileId"), c.Param("checkId"))
	if err != nil {
		h.writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, h.service.visibleCheck(c.Request.Context(), check))
}

func (h *Handlers) httpRetryCleanup(c *gin.Context) {
	check, err := h.service.RetryCleanup(c.Request.Context(), c.Param("profileId"), c.Param("checkId"))
	if err != nil {
		h.writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, h.service.visibleCheck(c.Request.Context(), check))
}

func (h *Handlers) httpAgentReadiness(c *gin.Context) {
	var req ReadinessRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid payload: " + err.Error(), "code": "invalid_input"})
		return
	}
	response, err := h.service.EvaluateReadiness(c.Request.Context(), req)
	if err != nil {
		h.writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, response)
}

func (h *Handlers) writeError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrNotFound), errors.Is(err, ErrRevisionNotFound), errors.Is(err, ErrRunNotFound), errors.Is(err, ErrCheckNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "environment setup not found"})
	case errors.Is(err, ErrIneligibleProfile):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error(), "code": "ineligible_profile", "error_code": "ineligible_profile"})
	case errors.Is(err, ErrForbidden):
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden"})
	case errors.Is(err, ErrInvalidInput):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error(), "code": "invalid_input", "error_code": "invalid_input"})
	case errors.Is(err, ErrAgentCredentials):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error(), "code": "agent_credentials", "error_code": "agent_credentials"})
	case errors.Is(err, ErrDigestMismatch), errors.Is(err, taskmodels.ErrEnvironmentSetupRevisionChanged),
		errors.Is(err, taskmodels.ErrEnvironmentSetupActiveRevisionChanged):
		c.JSON(http.StatusConflict, gin.H{"error": "the proposal changed; reload it before approving", "code": "revision_changed", "error_code": "revision_changed"})
	case errors.Is(err, taskmodels.ErrEnvironmentSetupPrepareScriptChanged):
		c.JSON(http.StatusConflict, gin.H{"error": "prepare_script_changed: the profile prepare script changed; read the current script and propose again", "code": "prepare_script_changed", "error_code": "prepare_script_changed"})
	case errors.Is(err, taskmodels.ErrEnvironmentSetupProposalOpen):
		c.JSON(http.StatusConflict, gin.H{"error": "another environment setup proposal is open", "code": "proposal_open", "error_code": "proposal_open"})
	case errors.Is(err, taskmodels.ErrEnvironmentSetupRunActive):
		c.JSON(http.StatusConflict, gin.H{"error": "a setup task is already active for this profile", "code": "run_active", "error_code": "run_active"})
	case errors.Is(err, taskmodels.ErrEnvironmentSetupCheckRunning):
		c.JSON(http.StatusConflict, gin.H{"error": "a clean check is already running for this profile", "code": "check_running", "error_code": "check_running"})
	case errors.Is(err, ErrRunActiveManualEdit):
		c.JSON(http.StatusConflict, gin.H{"error": "stop the active setup before editing scripts manually", "code": "run_active_manual_edit", "error_code": "run_active_manual_edit"})
	case errors.Is(err, ErrRunInactive):
		c.JSON(http.StatusConflict, gin.H{"error": "the setup agent is no longer active; start a new setup or edit manually", "code": "run_inactive", "error_code": "run_inactive"})
	case errors.Is(err, ErrSecretRequired):
		c.JSON(http.StatusConflict, gin.H{"error": err.Error(), "code": "secret_required", "error_code": "secret_required"})
	case errors.Is(err, ErrSecretValueIncluded):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error(), "code": "secret_value_included", "error_code": "secret_value_included"})
	default:
		h.logger.Error("environment setup request failed", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "environment setup request failed"})
	}
}
