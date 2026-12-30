package debug

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/kandev/kandev/internal/common/logger"
	"go.uber.org/zap"
)

type agentctlProfileSource interface {
	CheckSessionAccess(context.Context, string) error
	CaptureAgentctlProfile(context.Context, string, string) (io.ReadCloser, error)
}

// RegisterAgentctlProfileRoutes requires the caller to supply an administrator-only group.
func RegisterAgentctlProfileRoutes(group *gin.RouterGroup, source agentctlProfileSource, log *logger.Logger) {
	slot := make(chan struct{}, 1)
	group.GET("/agentctl/sessions/:sessionID/:profile", func(c *gin.Context) {
		profile := c.Param("profile")
		if c.Request.URL.RawQuery != "" || (profile != "heap" && profile != "allocs" && profile != "memory") {
			c.AbortWithStatus(http.StatusBadRequest)
			return
		}
		started := time.Now()
		if log != nil {
			defer func() {
				log.Info("agentctl profile capture", zap.String("profile", profile), zap.Int("status", c.Writer.Status()), zap.Int("bytes", c.Writer.Size()), zap.Duration("duration", time.Since(started)))
			}()
		}
		if err := source.CheckSessionAccess(c.Request.Context(), c.Param("sessionID")); err != nil {
			c.AbortWithStatus(http.StatusNotFound)
			return
		}
		select {
		case slot <- struct{}{}:
			defer func() { <-slot }()
		default:
			c.AbortWithStatus(http.StatusTooManyRequests)
			return
		}
		capture, err := source.CaptureAgentctlProfile(c.Request.Context(), c.Param("sessionID"), profile)
		if err != nil {
			status := http.StatusBadGateway
			var statusErr interface{ StatusCode() int }
			if errors.As(err, &statusErr) {
				status = statusErr.StatusCode()
			}
			c.AbortWithStatus(status)
			return
		}
		defer func() { _ = capture.Close() }()
		file, ok := capture.(interface{ Stat() (os.FileInfo, error) })
		if !ok {
			c.AbortWithStatus(http.StatusBadGateway)
			return
		}
		stat, err := file.Stat()
		if err != nil {
			c.AbortWithStatus(http.StatusServiceUnavailable)
			return
		}
		c.Header("Cache-Control", "no-store")
		c.Header("X-Kandev-Profile-Scope", "process")
		c.Header("Content-Length", strconv.FormatInt(stat.Size(), 10))
		if profile == "memory" {
			c.Header("Content-Type", "application/json")
		} else {
			c.Header("Content-Type", "application/octet-stream")
		}
		controller := http.NewResponseController(c.Writer)
		if err := controller.SetWriteDeadline(time.Now().Add(30 * time.Second)); err == nil {
			defer func() { _ = controller.SetWriteDeadline(time.Time{}) }()
		}
		_, _ = io.Copy(c.Writer, capture)
	})
}
