package dashboard

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/kandev/kandev/internal/office/repository/sqlite"
	"go.uber.org/zap"
)

type controlHistoryRepository interface {
	ReadControlHistory(context.Context, string, time.Time) (*sqlite.ControlHistory, error)
}

// controlView is the opt-in query value that selects a control projection on
// an existing workspace route.
const controlView = "control"

// controlUnavailable is the error body of a control read that cannot answer.
const controlUnavailable = "control projection unavailable"

// controlHistory serves the opt-in recorded 24-hour event projection on the
// existing workspace activity route. Without view=control the legacy activity
// payload is unchanged.
func (h *Handler) controlHistory(c *gin.Context) bool {
	reader, ok := h.labels.(controlHistoryRepository)
	return h.serveControlWindow(c, "control history", ok, func(ctx context.Context, now time.Time) (any, error) {
		return reader.ReadControlHistory(ctx, c.Param("wsId"), now)
	})
}

// serveControlWindow answers a fixed 24-hour control projection when the
// caller asked for view=control, and reports false otherwise so the route
// keeps its legacy payload. A missing reader or a failed read is HTTP 503,
// never a partial result.
func (h *Handler) serveControlWindow(c *gin.Context, name string, available bool, read func(context.Context, time.Time) (any, error)) bool {
	if c.Query("view") != controlView {
		return false
	}
	if !available {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": controlUnavailable})
		return true
	}
	if hours := c.Query("window_hours"); hours != "" && hours != "24" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "window_hours must be 24"})
		return true
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()
	value, err := read(ctx, time.Now().UTC())
	if err != nil {
		h.logger.Warn(name+" read failed", zap.Error(err))
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": controlUnavailable})
		return true
	}
	c.JSON(http.StatusOK, value)
	return true
}
