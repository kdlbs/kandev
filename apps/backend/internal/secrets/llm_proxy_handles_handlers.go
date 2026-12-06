package secrets

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

func (h *Handler) httpListLLMProxyHandles(c *gin.Context) {
	handles, err := h.service.ListLLMProxyHandles(c.Request.Context(), c.Param("id"))
	if err != nil {
		h.writeLLMProxyHandleError(c, err)
		return
	}
	if handles == nil {
		handles = []*LLMProxySecretHandle{}
	}
	c.JSON(http.StatusOK, handles)
}

func (h *Handler) httpCreateLLMProxyHandle(c *gin.Context) {
	var req CreateLLMProxySecretHandleRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid payload"})
		return
	}
	handle, err := h.service.CreateLLMProxyHandle(c.Request.Context(), c.Param("id"), &req)
	if err != nil {
		h.writeLLMProxyHandleError(c, err)
		return
	}
	c.JSON(http.StatusCreated, handle)
}

func (h *Handler) httpRevokeLLMProxyHandle(c *gin.Context) {
	err := h.service.RevokeLLMProxyHandle(
		c.Request.Context(), c.Param("id"), c.Param("handle_id"))
	if err != nil {
		h.writeLLMProxyHandleError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) writeLLMProxyHandleError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrLLMProxyHandlesRequireAuth):
		c.JSON(http.StatusForbidden, gin.H{"error": ErrLLMProxyHandlesRequireAuth.Error()})
	case errors.Is(err, ErrForbidden):
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden"})
	case errors.Is(err, ErrWorkspaceAccessDenied), errors.Is(err, ErrNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "handle or workspace not found"})
	case errors.Is(err, ErrLLMProxyCredentialAuthRequired):
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden"})
	case errors.Is(err, ErrLLMProxyHandleValidation):
		c.JSON(http.StatusBadRequest, gin.H{"error": ErrLLMProxyHandleValidation.Error()})
	case errors.Is(err, ErrLLMProxyCredentialUnavailable):
		h.logger.Error("llm proxy handle operation unavailable", zap.Error(err))
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "llm proxy credential service unavailable"})
	default:
		h.logger.Error("llm proxy handle operation failed", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
	}
}
