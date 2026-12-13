package backups

import (
	"errors"
	"net/http"
	"os"
	"strings"

	"github.com/gin-gonic/gin"
)

// RegisterRoutes wires the backups endpoints onto the /api/v1/system groups.
// Only the metadata listing is readable by any authenticated caller. Creating,
// downloading, restoring, and deleting a snapshot act on the whole install:
// a snapshot is a copy of the multi-user database, so the download route is an
// export of every user's data and belongs behind the admin role along with the
// destructive mutations.
func RegisterRoutes(read, admin *gin.RouterGroup, svc *Service) {
	read.GET("/backups", HandleList(svc))
	admin.POST("/backups", HandleCreate(svc))
	admin.GET("/backups/:name/download", HandleDownload(svc))
	admin.POST("/backups/:name/restore", HandleRestore(svc))
	admin.DELETE("/backups/:name", HandleDelete(svc))
}

// HandleList returns GET /api/v1/system/backups -> { snapshots: [...] }.
func HandleList(svc *Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		snaps, err := svc.List()
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"snapshots": snaps})
	}
}

// HandleCreate returns POST /api/v1/system/backups -> 202 { job_id }.
func HandleCreate(svc *Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		id := svc.Create(c.Request.Context())
		c.JSON(http.StatusAccepted, gin.H{"job_id": id})
	}
}

// HandleDownload returns GET /api/v1/system/backups/:name/download. Streams
// the file as an attachment.
func HandleDownload(svc *Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		name := c.Param("name")
		if _, err := svc.resolveSnapshotPath(name); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid name"})
			return
		}
		reader, size, filename, contentType, err := svc.OpenForDownloadBundle(name)
		if err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
			return
		}
		defer func() { _ = reader.Close() }()
		c.Header("Content-Disposition", `attachment; filename="`+strings.ReplaceAll(filename, `"`, `\"`)+`"`)
		c.Header("Content-Type", contentType)
		c.DataFromReader(http.StatusOK, size, contentType, reader, nil)
	}
}

// HandleRestore returns POST /api/v1/system/backups/:name/restore. Body
// must include {"confirm":"RESTORE"}.
func HandleRestore(svc *Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		name := c.Param("name")
		if _, err := svc.resolveSnapshotPath(name); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid name"})
			return
		}
		var body struct {
			Confirm string `json:"confirm"`
		}
		_ = c.ShouldBindJSON(&body)
		id, proof, err := svc.restoreWithRecovery(c.Request.Context(), name, body.Confirm)
		switch {
		case errors.Is(err, errRestoreConfirm), errors.Is(err, errRestoreUnsupported):
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		case errors.Is(err, errRecoveryCapacity):
			c.JSON(http.StatusTooManyRequests, gin.H{"error": err.Error()})
			return
		case err != nil:
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusAccepted, gin.H{"job_id": id, "recovery_proof": proof})
	}
}

// HandleDelete returns DELETE /api/v1/system/backups/:name -> 204.
func HandleDelete(svc *Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		name := c.Param("name")
		if _, err := svc.resolveSnapshotPath(name); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid name"})
			return
		}
		if err := svc.DeleteContext(c.Request.Context(), name); err != nil {
			// Differentiate by cause: pre-reset rejections and not-found
			// map to client-visible statuses; anything else (filesystem
			// errors etc.) is a 500 so we don't leak raw storage detail.
			switch {
			case strings.Contains(err.Error(), "cannot delete pre-reset"):
				c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
			case errors.Is(err, os.ErrNotExist):
				c.JSON(http.StatusNotFound, gin.H{"error": "snapshot not found"})
			default:
				c.JSON(http.StatusInternalServerError, gin.H{"error": "delete failed"})
			}
			return
		}
		c.Status(http.StatusNoContent)
	}
}
