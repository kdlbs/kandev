package inbox

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/kandev/kandev/internal/authz"
	"github.com/kandev/kandev/internal/clarification"
)

const needsYouView = "needs-you"

type authorizer interface {
	AuthorizeWorkspaceScope(context.Context, string, authz.Scope) error
}

type Handler struct {
	authorizer authorizer
	service    *Service
}

func RegisterRoutes(router *gin.Engine, auth authorizer, service *Service, enabled bool) {
	if !enabled {
		return
	}
	h := &Handler{authorizer: auth, service: service}
	router.GET("/api/v1/inbox", h.list)
	router.POST("/api/v1/inbox/updates/read", h.markUpdatesRead)
	router.PUT("/api/v1/inbox/hidden", h.hide)
	router.DELETE("/api/v1/inbox/hidden", h.restore)
}

func (h *Handler) list(c *gin.Context) {
	workspaceID := strings.TrimSpace(c.Query("workspace_id"))
	if workspaceID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "workspace_id is required"})
		return
	}
	if err := h.authorizer.AuthorizeWorkspaceScope(c.Request.Context(), workspaceID, authz.ScopeWorkspaceRead); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
		return
	}
	view := strings.TrimSpace(c.Query("view"))
	if view == "" {
		view = needsYouView
	}
	if view != needsYouView && view != hiddenView && view != "updates" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "view must be needs-you, hidden, or updates"})
		return
	}
	if view == "updates" {
		result, err := h.service.ListUpdates(c.Request.Context(), workspaceID, clarification.InboxUserID(c.Request.Context()))
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "inbox updates could not be loaded"})
			return
		}
		c.JSON(http.StatusOK, result)
		return
	}
	c.JSON(http.StatusOK, h.service.ListView(c.Request.Context(), workspaceID, clarification.InboxUserID(c.Request.Context()), view))
}

type updatesReadRequest struct {
	WorkspaceID string       `json:"workspace_id"`
	Updates     []UpdateRead `json:"updates"`
}

func (h *Handler) markUpdatesRead(c *gin.Context) {
	var request updatesReadRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid inbox updates read"})
		return
	}
	request.WorkspaceID = strings.TrimSpace(request.WorkspaceID)
	if request.WorkspaceID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "workspace_id is required"})
		return
	}
	if err := h.authorizer.AuthorizeWorkspaceScope(c.Request.Context(), request.WorkspaceID, authz.ScopeWorkspaceRead); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
		return
	}
	if err := h.service.MarkUpdatesRead(c.Request.Context(), request.WorkspaceID, request.Updates); err != nil {
		if errors.Is(err, ErrInvalidUpdatesRead) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid inbox updates read"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "inbox updates could not be marked read"})
		return
	}
	c.Status(http.StatusNoContent)
}

type hideRequest struct {
	WorkspaceID string `json:"workspace_id"`
	Kind        string `json:"kind"`
	Key         string `json:"key"`
	Revision    string `json:"revision"`
	State       string `json:"state"`
	Duration    string `json:"duration"`
}

func (h *Handler) hide(c *gin.Context) {
	var request hideRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid inbox hidden item"})
		return
	}
	request.WorkspaceID = strings.TrimSpace(request.WorkspaceID)
	request.Kind = strings.TrimSpace(request.Kind)
	request.Key = strings.TrimSpace(request.Key)
	if request.WorkspaceID == "" || request.Kind == "" || request.Key == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "workspace_id, kind, and key are required"})
		return
	}
	if err := h.authorizer.AuthorizeWorkspaceScope(c.Request.Context(), request.WorkspaceID, authz.ScopeWorkspaceRead); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
		return
	}
	err := h.service.HideItem(c.Request.Context(), clarification.InboxUserID(c.Request.Context()), request.WorkspaceID,
		request.Kind, request.Key, request.Revision, request.State, request.Duration, time.Now().UTC())
	writeHiddenError(c, err)
}

func (h *Handler) restore(c *gin.Context) {
	workspaceID := strings.TrimSpace(c.Query("workspace_id"))
	kind := strings.TrimSpace(c.Query("kind"))
	key := strings.TrimSpace(c.Query("key"))
	if workspaceID == "" || kind == "" || key == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "workspace_id, kind, and key are required"})
		return
	}
	if err := h.authorizer.AuthorizeWorkspaceScope(c.Request.Context(), workspaceID, authz.ScopeWorkspaceRead); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
		return
	}
	err := h.service.RestoreItem(c.Request.Context(), clarification.InboxUserID(c.Request.Context()), workspaceID, kind, key)
	writeHiddenError(c, err)
}

func writeHiddenError(c *gin.Context, err error) {
	switch {
	case err == nil:
		c.Status(http.StatusNoContent)
	case errors.Is(err, ErrHiddenItemNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
	case errors.Is(err, ErrHiddenItemRevision):
		c.JSON(http.StatusConflict, gin.H{"error": "inbox item changed"})
	case errors.Is(err, ErrInvalidHiddenState):
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid inbox hidden state"})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to update inbox item"})
	}
}
