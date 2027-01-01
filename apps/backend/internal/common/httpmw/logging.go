package httpmw

import (
	"time"

	"github.com/gin-gonic/gin"
	"github.com/kandev/kandev/internal/common/logger"
	"go.uber.org/zap"
)

// statusClientClosedRequest is nginx's 499, returned by handlers when the
// caller abandoned the request. Go defines no constant for it.
const statusClientClosedRequest = 499

// DefaultQuietPathSlowThreshold is the latency above which a successful
// high-frequency poll remains visible in debug logs. Faster successful polls
// stay silent so a long-running instance does not fill its log with routine
// liveness traffic.
const DefaultQuietPathSlowThreshold = 250 * time.Millisecond

// RequestLogger logs HTTP request details after the handler completes.
func RequestLogger(log *logger.Logger, serverName string) gin.HandlerFunc {
	return requestLogger(log, serverName, 0, nil)
}

// RequestLoggerWithQuietPaths logs HTTP requests like RequestLogger, but
// suppresses the DEBUG line for successful (2xx) requests below slowThreshold
// whose resolved path is one of quietPaths. Slow quiet-path requests keep
// their DEBUG line, and non-2xx responses keep the existing WARN/DEBUG
// classification.
func RequestLoggerWithQuietPaths(
	log *logger.Logger,
	serverName string,
	slowThreshold time.Duration,
	quietPaths ...string,
) gin.HandlerFunc {
	quiet := make(map[string]struct{}, len(quietPaths))
	for _, path := range quietPaths {
		quiet[path] = struct{}{}
	}
	return requestLogger(log, serverName, slowThreshold, quiet)
}

func requestLogger(
	log *logger.Logger,
	serverName string,
	slowThreshold time.Duration,
	quiet map[string]struct{},
) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		path := c.FullPath()
		if path == "" {
			path = c.Request.URL.Path
		}

		c.Next()

		latency := time.Since(start)
		status := c.Writer.Status()
		size := c.Writer.Size()
		if size < 0 {
			size = 0
		}

		if _, ok := quiet[path]; ok &&
			status >= 200 && status < 300 && latency < slowThreshold {
			return
		}

		fields := []zap.Field{
			zap.String("server", serverName),
			zap.String("method", c.Request.Method),
			zap.String("path", path),
			zap.Int("status", status),
			zap.Int64("duration_ms", latency.Milliseconds()),
			zap.Int("bytes", size),
		}
		switch {
		// 404 and 499 are routine: one is a miss, the other is the caller
		// hanging up mid-request. Neither means something went wrong here.
		case status >= 400 && status != 404 && status != statusClientClosedRequest:
			if route := c.FullPath(); route != "" {
				// The registered template carries no request data, so the
				// agentctl log relay can forward it. The path cannot cross.
				fields = append(fields, zap.String("route", route))
			}
			log.Warn("http", fields...)
		default:
			log.Debug("http", fields...)
		}
	}
}
