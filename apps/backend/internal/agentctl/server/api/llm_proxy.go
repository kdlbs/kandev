package api

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/llmproxy"
	llmproxytypes "github.com/kdlbs/kandev/apps/backend/internal/agentctl/types/llmproxy"
)

func (s *Server) proxyOrUnavailable(c *gin.Context) *llmproxy.Server {
	if s.llmProxy == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "llm proxy is unavailable"})
		return nil
	}
	if !c.GetBool(authenticatedControlContextKey) {
		c.JSON(http.StatusForbidden, gin.H{"error": "authenticated control is required for llm proxy operations"})
		return nil
	}
	if invalidated := credentialInvalidatedFromContext(c); invalidated != nil {
		select {
		case <-invalidated:
			c.JSON(http.StatusUnauthorized, gin.H{"error": "control credential was invalidated"})
			return nil
		default:
		}
	}
	return s.llmProxy
}

func (s *Server) authorizedLLMProxyOwner(c *gin.Context, owner llmproxytypes.Owner) bool {
	if s.cfg.LLMProxy == nil || s.cfg.LLMProxy.Owner != owner {
		c.JSON(http.StatusForbidden, gin.H{"error": "llm proxy owner does not match this instance", "code": "owner_mismatch"})
		return false
	}
	if invalidated := credentialInvalidatedFromContext(c); invalidated != nil {
		select {
		case <-invalidated:
			c.JSON(http.StatusUnauthorized, gin.H{"error": "control credential was invalidated"})
			return false
		default:
		}
	}
	return true
}

func ownerFromHeaders(c *gin.Context) (llmproxytypes.Owner, bool) {
	harness, err := strconv.ParseUint(c.GetHeader(llmproxytypes.HeaderHarnessGeneration), 10, 64)
	if err != nil || harness == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid harness generation"})
		return llmproxytypes.Owner{}, false
	}
	owner := llmproxytypes.Owner{
		SessionID:         c.GetHeader(llmproxytypes.HeaderSessionID),
		ExecutionID:       c.GetHeader(llmproxytypes.HeaderExecutionID),
		HarnessGeneration: harness,
	}
	if err := owner.Validate(); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return llmproxytypes.Owner{}, false
	}
	return owner, true
}

func (s *Server) handleLLMProxyBindingProbe(c *gin.Context) {
	proxy := s.proxyOrUnavailable(c)
	if proxy == nil {
		return
	}
	owner, ok := ownerFromHeaders(c)
	if !ok {
		return
	}
	if !s.authorizedLLMProxyOwner(c, owner) {
		return
	}
	c.JSON(http.StatusOK, proxy.Probe(owner))
}

func (s *Server) handleLLMProxyBindingInstall(c *gin.Context) {
	proxy := s.proxyOrUnavailable(c)
	if proxy == nil {
		return
	}
	var req llmproxytypes.InstallRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body: " + err.Error()})
		return
	}
	if !s.authorizedLLMProxyOwner(c, req.Binding.Owner) {
		return
	}
	status, err := proxy.Install(req)
	if err != nil {
		writeProxyError(c, err)
		return
	}
	c.JSON(http.StatusOK, status)
}

func (s *Server) handleLLMProxyRevoke(c *gin.Context) {
	proxy := s.proxyOrUnavailable(c)
	if proxy == nil {
		return
	}
	var req llmproxytypes.RevokeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body: " + err.Error()})
		return
	}
	if !s.authorizedLLMProxyOwner(c, req.Owner) {
		return
	}
	status, err := proxy.Revoke(req)
	if err != nil {
		writeProxyError(c, err)
		return
	}
	c.JSON(http.StatusOK, status)
}

func (s *Server) handleLLMProxyTunnel(c *gin.Context) {
	proxy := s.proxyOrUnavailable(c)
	if proxy == nil {
		return
	}
	owner, ok := ownerFromHeaders(c)
	if !ok || !s.authorizedLLMProxyOwner(c, owner) {
		return
	}
	proxy.ServeTunnelWithInvalidation(c.Writer, c.Request, credentialInvalidatedFromContext(c))
}

func (s *Server) handleLLMProxyMetrics(c *gin.Context) {
	proxy := s.proxyOrUnavailable(c)
	if proxy == nil {
		return
	}
	c.Header("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	proxy.Metrics().WritePrometheus(c.Writer)
}

func writeProxyError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, llmproxy.ErrAuthRequired):
		c.Data(http.StatusUnauthorized, "application/json", []byte(llmproxytypes.AuthRequiredBody))
	case errors.Is(err, llmproxy.ErrBindingConflict):
		c.JSON(http.StatusConflict, gin.H{"error": "stale llm proxy generation"})
	default:
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	}
}
