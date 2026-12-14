package websocket

import (
	"fmt"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"sync"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	agentruntime "github.com/kdlbs/kandev/apps/backend/internal/agent/runtime"
	"github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/lifecycle"
	"github.com/kdlbs/kandev/apps/backend/internal/common/logger"
)

// proxyEntry caches the upstream endpoint and lease generation used by a proxy.
type proxyEntry struct {
	proxy        *httputil.ReverseProxy
	target       string
	generation   string
	runtimeEpoch uint64
}

// VscodeProxyHandler reverse-proxies HTTP and WebSocket traffic to code-server
// running inside an agentctl instance.
type VscodeProxyHandler struct {
	lifecycleMgr *lifecycle.Manager
	logger       *logger.Logger

	// Cache proxies per session to avoid re-creation
	mu      sync.Mutex
	proxies map[string]*proxyEntry
}

// NewVscodeProxyHandler creates a new VS Code proxy handler.
func NewVscodeProxyHandler(lifecycleMgr *lifecycle.Manager, log *logger.Logger) *VscodeProxyHandler {
	return &VscodeProxyHandler{
		lifecycleMgr: lifecycleMgr,
		logger:       log.WithFields(zap.String("component", "vscode-proxy")),
		proxies:      make(map[string]*proxyEntry),
	}
}

// HandleVscodeProxy handles all HTTP/WS requests to /vscode/:sessionId/*path.
// It resolves the session to find the agentctl host and VS Code port,
// then reverse-proxies the request to code-server.
func (h *VscodeProxyHandler) HandleVscodeProxy(c *gin.Context) {
	sessionID := c.Param("sessionId")
	if sessionID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "sessionId is required"})
		return
	}

	// Per-user scoping (opt-in auth): requireConnectionAuth only proves the
	// caller is authenticated, not that they own this session. This proxy
	// resolves the execution by a bare in-memory lookup (and a per-session
	// cache), so authorize here before anything is served.
	if err := h.lifecycleMgr.CheckSessionExecAccess(c.Request.Context(), sessionID); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "session not found"})
		return
	}

	proxy, agentctlClient, err := h.resolveProxy(c, sessionID)
	if err != nil {
		return // error already written to response
	}
	boundCtx, cancel, err := agentctlClient.RuntimeBoundContext(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "agent runtime unavailable"})
		return
	}
	defer cancel()
	c.Request = c.Request.WithContext(boundCtx)

	// Strip the /vscode/:sessionId prefix from the request path
	originalPath := c.Request.URL.Path
	prefix := "/vscode/" + sessionID
	newPath := strings.TrimPrefix(originalPath, prefix)
	if newPath == "" || newPath == "/" {
		// Keep a trailing slash for compatibility with older agentctl instances
		// that only register /api/v1/vscode/proxy/*path.
		c.Request.URL.Path = "/api/v1/vscode/proxy/"
	} else {
		c.Request.URL.Path = "/api/v1/vscode/proxy" + newPath
	}
	c.Request.URL.RawPath = ""
	h.logger.Debug("rewrote vscode proxy path",
		zap.String("session_id", sessionID),
		zap.String("original_path", originalPath),
		zap.String("rewritten_path", c.Request.URL.Path),
		zap.String("method", c.Request.Method))
	h.logger.Debug("forwarding vscode proxy request to agentctl",
		zap.String("session_id", sessionID),
		zap.String("upstream_path", c.Request.URL.Path),
		zap.String("method", c.Request.Method))

	// ReverseProxy panics with http.ErrAbortHandler when the client disconnects
	// mid-stream (e.g. closing the VS Code panel). Recover silently to avoid
	// scary stack traces in the logs from Gin's recovery middleware.
	defer func() {
		if r := recover(); r != nil {
			if r == http.ErrAbortHandler {
				h.logger.Debug("vscode proxy: client disconnected", zap.String("session_id", sessionID))
				return
			}
			panic(r) // re-panic for unexpected errors
		}
	}()

	proxy.ServeHTTP(c.Writer, c.Request)
}

// resolveProxy reuses a cached proxy only while its endpoint and lease generation match.
func (h *VscodeProxyHandler) resolveProxy(c *gin.Context, sessionID string) (*httputil.ReverseProxy, *agentruntime.AgentCtlClient, error) {
	execution, ok := h.lifecycleMgr.GetExecutionBySessionID(sessionID)
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "session not found or no active execution"})
		return nil, nil, fmt.Errorf("session not found")
	}

	agentctlClient, releaseClient := execution.AcquireAgentCtlClient()
	defer releaseClient()
	if agentctlClient == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "agentctl client not available"})
		return nil, nil, fmt.Errorf("agentctl client not available")
	}
	generation, err := agentctlClient.ConnectionGeneration(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "agentctl connection is unavailable"})
		return nil, nil, fmt.Errorf("resolve agentctl connection generation: %w", err)
	}
	if !agentctlClient.RuntimeCurrent() {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "agent runtime unavailable"})
		return nil, nil, fmt.Errorf("agent runtime unavailable")
	}
	baseURL := agentctlClient.BaseURL()

	h.mu.Lock()
	defer h.mu.Unlock()
	runtimeEpoch := agentctlClient.RuntimeEpoch()
	if entry, ok := h.proxies[sessionID]; ok && entry.target == baseURL && entry.generation == generation &&
		entry.runtimeEpoch == runtimeEpoch && agentctlClient.RuntimeCurrent() {
		h.logger.Debug("reusing cached vscode proxy",
			zap.String("session_id", sessionID),
			zap.String("target", entry.target))
		return entry.proxy, agentctlClient, nil
	}

	vscodeStatus, err := agentctlClient.VscodeStatus(c.Request.Context())
	if err != nil {
		h.logger.Error("failed to get vscode status", zap.Error(err), zap.String("session_id", sessionID))
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "failed to get vscode status"})
		return nil, nil, err
	}
	h.logger.Debug("resolved vscode upstream status",
		zap.String("session_id", sessionID),
		zap.String("status", vscodeStatus.Status),
		zap.Int("port", vscodeStatus.Port),
		zap.String("url", vscodeStatus.URL),
		zap.String("error", vscodeStatus.Error),
		zap.String("message", vscodeStatus.Message))

	if vscodeStatus.Status != "running" {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "code-server is not running"})
		return nil, nil, fmt.Errorf("code-server not running")
	}

	target, err := url.Parse(baseURL)
	if err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "failed to resolve agentctl target"})
		return nil, nil, err
	}

	proxy := h.createProxy(sessionID, target, agentctlClient.ProxyTransport())
	h.proxies[sessionID] = &proxyEntry{
		proxy: proxy, target: baseURL, generation: generation, runtimeEpoch: runtimeEpoch,
	}

	h.logger.Info("created vscode proxy for session",
		zap.String("session_id", sessionID),
		zap.String("execution_id", execution.ID),
		zap.Stringer("runtime", execution.RuntimeName),
		zap.String("target", baseURL))
	return proxy, agentctlClient, nil
}

// createProxy builds a reverse proxy for the given target URL.
func (h *VscodeProxyHandler) createProxy(sessionID string, target *url.URL, transport http.RoundTripper) *httputil.ReverseProxy {
	proxy := httputil.NewSingleHostReverseProxy(target)
	proxy.Transport = transport

	// Allow WebSocket upgrades by preserving hop-by-hop headers
	originalDirector := proxy.Director
	proxy.Director = func(req *http.Request) {
		originalDirector(req)
		// Preserve WebSocket headers that SingleHostReverseProxy strips
		if req.Header.Get("Upgrade") != "" {
			req.Header.Set("Connection", "Upgrade")
		}
	}

	// Handle WebSocket connections
	proxy.ModifyResponse = func(resp *http.Response) error {
		h.logger.Debug("vscode upstream response",
			zap.String("session_id", sessionID),
			zap.Int("status", resp.StatusCode),
			zap.String("request_path", resp.Request.URL.Path))
		// Remove hop-by-hop restriction for WebSocket upgrades
		if resp.StatusCode == http.StatusSwitchingProtocols {
			resp.Header.Set("Connection", "Upgrade")
		}
		return nil
	}

	proxy.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
		h.logger.Error("vscode proxy error",
			zap.String("session_id", sessionID),
			zap.String("request_path", r.URL.Path),
			zap.Error(err))
		// Remove cached proxy on error so it gets recreated
		h.InvalidateProxy(sessionID)
		http.Error(w, "VS Code proxy error", http.StatusBadGateway)
	}

	return proxy
}

// InvalidateProxy removes a cached proxy for a session (e.g., when VS Code stops).
func (h *VscodeProxyHandler) InvalidateProxy(sessionID string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.proxies, sessionID)
}
