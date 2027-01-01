package handlers

import (
	"context"
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/kandev/kandev/internal/agent/hostutility"
	"github.com/kandev/kandev/internal/auth/authn"
)

type loginRequest struct {
	Agent    string `json:"agent" binding:"required,oneof=codex-acp codex-app-server"`
	Revision string `json:"revision" binding:"required,max=128"`
	Method   string `json:"method" binding:"required,oneof=device browser"`
}

type codexLoginService interface {
	StartCodexLogin(context.Context, hostutility.CodexLoginOwner, string, string, string) (hostutility.CodexLoginSnapshot, error)
	CodexLogin(context.Context, hostutility.CodexLoginOwner, string, bool) (hostutility.CodexLoginSnapshot, bool)
}

func (h *Handlers) codexLogin(c *gin.Context) {
	if h.hostUtility == nil {
		c.Header("Cache-Control", "private, no-store")
		c.Status(http.StatusServiceUnavailable)
		return
	}
	serveCodexLogin(c, h.hostUtility)
}

func serveCodexLogin(c *gin.Context, service codexLoginService) {
	c.Header("Cache-Control", "private, no-store")
	identity, ok := authn.FromGin(c)
	client := c.GetHeader("X-Kandev-Login-Client")
	if !ok || uuid.Validate(client) != nil || c.GetHeader("Sec-Fetch-Site") == "cross-site" {
		c.Status(http.StatusForbidden)
		return
	}
	owner := hostutility.CodexLoginOwner{Identity: identity, Client: client}
	ctx := c.Request.Context()
	if c.Request.Method != http.MethodPost {
		snapshot, found := service.CodexLogin(ctx, owner, c.Param("attemptID"), c.Request.Method == http.MethodDelete)
		if !found {
			c.Status(http.StatusNotFound)
			return
		}
		c.JSON(http.StatusOK, snapshot)
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 2048)
	var req loginRequest
	if c.ShouldBindJSON(&req) != nil {
		c.Status(http.StatusBadRequest)
		return
	}
	snapshot, err := service.StartCodexLogin(ctx, owner, req.Agent, req.Revision, req.Method)
	switch {
	case errors.Is(err, hostutility.ErrCodexLoginBusy):
		c.Status(http.StatusConflict)
	case err != nil:
		c.Status(http.StatusUnprocessableEntity)
	default:
		c.JSON(http.StatusOK, snapshot)
	}
}
