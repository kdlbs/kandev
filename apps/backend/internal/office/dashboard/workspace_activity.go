package dashboard

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/office/repository/sqlite"
	"go.uber.org/zap"
)

type workspaceActivityReader interface {
	ReadWorkspaceActivity(context.Context, string, string, sqlite.WorkspaceActivityCursor, time.Time) (*sqlite.WorkspaceActivityPage, error)
}

func workspaceActivityCursor(raw string, now time.Time) (sqlite.WorkspaceActivityCursor, bool) {
	if raw == "" {
		return sqlite.WorkspaceActivityCursor{AsOf: now}, true
	}
	var cursor sqlite.WorkspaceActivityCursor
	if len(raw) > 512 {
		return cursor, false
	}
	data, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil || json.Unmarshal(data, &cursor) != nil {
		return cursor, false
	}
	return cursor, cursor.ID != "" && len(cursor.ID) <= 180 &&
		!cursor.AsOf.After(now) && !cursor.AsOf.Before(now.Add(-24*time.Hour)) &&
		!cursor.At.After(cursor.AsOf) && !cursor.At.Before(cursor.AsOf.Add(-24*time.Hour))
}

func (h *Handler) recentWorkspaceActivity(c *gin.Context) {
	if rejectAgentTaskReader(c) {
		return
	}
	c.Header("Cache-Control", "no-store")
	reader, ok := h.svc.repo.(workspaceActivityReader)
	if !ok {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "workspace activity unavailable"})
		return
	}
	now := time.Now().UTC()
	cursor, ok := workspaceActivityCursor(c.Query("cursor"), now)
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid activity cursor"})
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()
	var viewerID string
	if identity, ok := authn.IdentityFromContext(ctx); ok && !identity.Synthetic {
		viewerID = identity.UserID
	}
	page, err := reader.ReadWorkspaceActivity(ctx, c.Param("wsId"), viewerID, cursor, now)
	if err != nil {
		h.logger.Warn("workspace activity read failed", zap.Error(err))
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "workspace activity unavailable"})
		return
	}
	next := ""
	if page.NextCursor != nil {
		raw, err := json.Marshal(page.NextCursor)
		if err != nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": "workspace activity unavailable"})
			return
		}
		next = base64.RawURLEncoding.EncodeToString(raw)
	}
	c.JSON(http.StatusOK, gin.H{"events": page.Events, "next_cursor": next})
}
