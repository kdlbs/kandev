package httpapi

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/kandev/kandev/internal/auth"
)

func (h *Handlers) localLogin(c *gin.Context) {
	ctx := c.Request.Context()
	if err := h.svc.AuthorizeSSOApproval(ctx); err != nil {
		writeSSOApprovalError(c, err)
		return
	}
	settings, err := h.svc.LocalLogin(ctx)
	if err != nil {
		h.writeAuthError(c, err)
		return
	}
	c.JSON(http.StatusOK, settings)
}

func (h *Handlers) saveLocalLogin(c *gin.Context) {
	var input struct {
		Value auth.LocalLoginMode `json:"value"`
	}
	if c.ShouldBindJSON(&input) != nil {
		c.JSON(http.StatusBadRequest, gin.H{ssoAPIErrorKey: "invalid local sign-in policy"})
		return
	}
	if err := h.svc.SaveLocalLogin(c.Request.Context(), input.Value); err != nil {
		h.writeAuthError(c, err)
		return
	}
	h.localLogin(c)
}
