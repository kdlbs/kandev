package handlers

import (
	"errors"
	"io"
	"mime"
	"net/http"
	"path"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/agent/runtime"
	agentctltypes "github.com/kandev/kandev/internal/agentctl/types"
)

var workspaceDownloadResponseHeaders = []string{
	"Accept-Ranges", "Content-Length", "Content-Range", "ETag", "Last-Modified",
}

// httpDownloadWorkspaceFile streams one workspace file of any size. HEAD
// reports whether the download can start, without a body.
func (h *ProcessHandlers) httpDownloadWorkspaceFile(c *gin.Context) {
	sessionID := c.Param("id")
	if h.denySessionAccess(c, sessionID) {
		return
	}
	filePath := c.Query("path")
	if filePath == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "path is required"})
		return
	}
	// The server's write deadline would cut off a long transfer.
	if err := http.NewResponseController(c.Writer).SetWriteDeadline(time.Time{}); err != nil {
		h.logger.Warn("workspace download keeps the server write deadline", zap.Error(err))
	}
	download, endDownload, err := runtime.OpenWorkspaceDownload(
		c.Request.Context(), h.lifecycleMgr, sessionID, agentctltypes.WorkspaceDownloadRequest{
			Method: c.Request.Method,
			Path:   filePath,
			Repo:   c.Query("repo"),
			Header: downloadRequestHeader(c),
		})
	if err != nil {
		h.respondWorkspaceDownloadError(c, sessionID, err)
		return
	}
	defer endDownload()
	defer func() { _ = download.Body.Close() }()

	writeWorkspaceDownloadHeaders(c, download, filePath)
	if c.Request.Method == http.MethodHead {
		return
	}
	// Show the download in the browser before a slow source fills the buffer.
	c.Writer.Flush()
	// A short copy leaves Content-Length unmet, so the client sees a failed
	// transfer instead of a complete file.
	if _, err := io.Copy(c.Writer, download.Body); err != nil {
		h.logger.Debug("workspace download ended early", zap.String("session_id", sessionID), zap.Error(err))
	}
}

// downloadRequestHeader forwards the caller's range and conditional headers. A
// version from the checked download makes a whole-file GET fail before any of its
// bytes are sent when the file changed. A resumed transfer validates the version with
// If-Range instead, so a changed file restarts from its first byte. Anchor downloads
// cannot set headers, so the version travels in the query.
func downloadRequestHeader(c *gin.Context) http.Header {
	header := c.Request.Header.Clone()
	version := c.Query("version")
	if version == "" || c.Request.Method != http.MethodGet {
		return header
	}
	if header.Get("Range") != "" {
		if header.Get("If-Range") == "" {
			header.Set("If-Range", version)
		}
		return header
	}
	header.Set("If-Match", version)
	return header
}

func writeWorkspaceDownloadHeaders(c *gin.Context, download *agentctltypes.WorkspaceDownload, filePath string) {
	for _, name := range workspaceDownloadResponseHeaders {
		if value := download.Header.Get(name); value != "" {
			c.Header(name, value)
		}
	}
	c.Header("Cache-Control", "private, no-store")
	c.Header("X-Content-Type-Options", "nosniff")
	if download.StatusCode == http.StatusOK || download.StatusCode == http.StatusPartialContent {
		c.Header("Content-Type", "application/octet-stream")
		disposition := mime.FormatMediaType("attachment", map[string]string{"filename": path.Base(filePath)})
		if disposition == "" {
			disposition = "attachment"
		}
		c.Header("Content-Disposition", disposition)
	}
	c.Status(download.StatusCode)
	c.Writer.WriteHeaderNow()
}

func (h *ProcessHandlers) respondWorkspaceDownloadError(c *gin.Context, sessionID string, err error) {
	if errors.Is(err, runtime.ErrWorkspaceNotReady) {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": runtime.ErrWorkspaceNotReady.Error()})
		return
	}
	var refused *agentctltypes.WorkspaceDownloadError
	if errors.As(err, &refused) {
		h.respondWorkspaceDownloadRefusal(c, sessionID, refused)
		return
	}
	h.logger.Warn("workspace download failed to start", zap.String("session_id", sessionID), zap.Error(err))
	c.JSON(http.StatusBadGateway, gin.H{"error": "workspace download failed"})
}

// workspaceDownloadUnsupportedReason marks a helper that predates the download
// route. The web app reads the bounded file instead, or asks for an update.
const workspaceDownloadUnsupportedReason = "download_unsupported"

// respondWorkspaceDownloadRefusal separates a missing file from a helper without the
// route: agentctl's refusal for a missing file names its reason in a header, and a
// plain 404 does not.
func (h *ProcessHandlers) respondWorkspaceDownloadRefusal(c *gin.Context, sessionID string, refused *agentctltypes.WorkspaceDownloadError) {
	switch {
	case refused.StatusCode == http.StatusBadRequest:
		c.JSON(http.StatusBadRequest, gin.H{"error": refused.Message})
	case refused.StatusCode == http.StatusNotFound && refused.Reason == agentctltypes.WorkspaceDownloadReasonFileNotFound:
		c.JSON(http.StatusNotFound, gin.H{"error": refused.Message, "reason": refused.Reason})
	case refused.StatusCode == http.StatusNotFound:
		c.JSON(http.StatusNotImplemented, gin.H{
			"error":  "workspace helper does not support downloads",
			"reason": workspaceDownloadUnsupportedReason,
		})
	default:
		h.logger.Warn("workspace helper refused download",
			zap.String("session_id", sessionID),
			zap.Int("status", refused.StatusCode),
			zap.String("message", refused.Message))
		c.JSON(http.StatusBadGateway, gin.H{"error": "workspace download failed"})
	}
}
