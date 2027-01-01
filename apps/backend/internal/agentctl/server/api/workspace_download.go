package api

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/kandev/kandev/internal/agentctl/server/process"
	agentctltypes "github.com/kandev/kandev/internal/agentctl/types"
)

// handleFileDownload streams one workspace file of any size, with range support.
func (s *Server) handleFileDownload(c *gin.Context) {
	path := c.Query("path")
	if path == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "path is required"})
		return
	}
	scopedPath, err := s.procMgr.JoinRepoPath(c.Query("repo"), path)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	file, info, err := s.procMgr.GetWorkspaceTracker().OpenFileDownload(scopedPath)
	if err != nil {
		if errors.Is(err, process.ErrFileNotFound) {
			c.Header(agentctltypes.WorkspaceDownloadReasonHeader, agentctltypes.WorkspaceDownloadReasonFileNotFound)
			c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	defer func() { _ = file.Close() }()

	// Several ranges produce a multipart body whose boundary lives in Content-Type,
	// which the backend replaces. HTTP allows ignoring Range, so send the whole file.
	if strings.Contains(c.GetHeader("Range"), ",") {
		c.Request.Header.Del("Range")
	}

	// Last-Modified has one-second resolution, so only the ETag may validate a resume.
	etag := fmt.Sprintf(`"%x-%x"`, info.Size(), info.ModTime().UnixNano())
	if validator := c.GetHeader("If-Range"); validator != "" && validator != etag {
		c.Request.Header.Del("Range")
	}

	c.Header("Content-Type", "application/octet-stream")
	c.Header("ETag", etag)
	http.ServeContent(c.Writer, c.Request, "", info.ModTime(), file)
}
