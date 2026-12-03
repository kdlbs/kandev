package dashboard

import (
	"context"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/kandev/kandev/internal/office/repository/sqlite"
)

type controlDashboardRepository interface {
	ReadControlMetrics(context.Context, string, time.Time) (*sqlite.ControlMetrics, error)
}

// The existing workspace GET retains its authorization and default payload.
func (h *Handler) controlDashboard(c *gin.Context) bool {
	reader, ok := h.labels.(controlDashboardRepository)
	return h.serveControlWindow(c, "control dashboard", ok, func(ctx context.Context, now time.Time) (any, error) {
		return reader.ReadControlMetrics(ctx, c.Param("wsId"), now)
	})
}
