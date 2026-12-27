package api

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/kandev/kandev/internal/agentctl/server/process"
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
		status := http.StatusBadRequest
		if errors.Is(err, process.ErrFileNotFound) {
			status = http.StatusNotFound
		}
		c.JSON(status, gin.H{"error": err.Error()})
		return
	}
	defer func() { _ = file.Close() }()

	c.Header("Content-Type", "application/octet-stream")
	// Last-Modified has one-second resolution, so resuming needs a finer validator.
	c.Header("ETag", fmt.Sprintf(`"%x-%x"`, info.Size(), info.ModTime().UnixNano()))
	http.ServeContent(c.Writer, c.Request, "", info.ModTime(), file)
}
