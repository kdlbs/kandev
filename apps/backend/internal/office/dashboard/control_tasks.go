package dashboard

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/kandev/kandev/internal/office/repository/sqlite"
	"go.uber.org/zap"
)

type controlTaskListRepository interface {
	ListControlTasks(context.Context, string, string, int, time.Time) (*sqlite.ControlTaskList, error)
}

// controlTasks serves the opt-in per-task control read on the existing
// authorized task list route. Without view=control the legacy payload is
// unchanged.
func (h *Handler) controlTasks(c *gin.Context) bool {
	if c.Query("view") != "control" {
		return false
	}
	reader, ok := h.labels.(controlTaskListRepository)
	if !ok {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "control projection unavailable"})
		return true
	}
	filter := c.DefaultQuery("filter", "all")
	limit, err := strconv.Atoi(c.DefaultQuery("limit", "50"))
	if err != nil || limit < 1 || limit > 500 || (filter != "all" && filter != "waiting") {
		c.JSON(http.StatusBadRequest, gin.H{"error": "filter must be all or waiting and limit 1..500"})
		return true
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()
	tasks, err := reader.ListControlTasks(ctx, c.Param("wsId"), filter, limit, time.Now().UTC())
	if err != nil {
		h.logger.Warn("control task read failed", zap.Error(err))
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "control projection unavailable"})
		return true
	}
	c.JSON(http.StatusOK, tasks)
	return true
}
