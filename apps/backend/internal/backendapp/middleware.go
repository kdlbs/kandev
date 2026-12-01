package backendapp

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	authhttpmw "github.com/kandev/kandev/internal/auth/httpmw"
	"github.com/kandev/kandev/internal/common/httpmw"
)

// corsMiddleware returns a CORS middleware for HTTP and WebSocket connections.
func corsMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		if authhttpmw.IsBrowserTransportPath(c.Request.URL.Path) {
			c.Next()
			return
		}
		if origin := c.Request.Header.Get("Origin"); origin != "" {
			opaqueRuntime := origin == "null" && strings.HasPrefix(c.Request.URL.Path, "/api/v1/plugins/web-apps/runtime/")
			if !opaqueRuntime && !httpmw.AllowedOrigin(origin, c.Request.Host) {
				// Disallowed cross-origin browser request: reject every method
				// (including GET/HEAD) with 403. Letting one reach the handler
				// yields nothing legitimate — a response the browser could read
				// cross-origin needs CORS headers we only emit for allowed
				// origins — but it does expose side-effecting endpoints to
				// drive-by CSRF: a browser "simple request" (e.g. a
				// multipart/form-data POST, CORS-safelisted so it skips
				// preflight) or even a plain GET (plugin webhooks are
				// registered for GET as well as POST, see plugins/handlers.go)
				// would still trigger the side effect even though the page
				// can't read the response. Non-browser clients (CLI/curl) and
				// resource loads (<img>/<script>) send no Origin and take the
				// branch below, so this doesn't break them.
				c.AbortWithStatus(http.StatusForbidden)
				return
			}

			c.Header("Access-Control-Allow-Origin", origin)
			c.Header("Vary", "Origin")
			if opaqueRuntime {
				c.Header("Access-Control-Allow-Credentials", "false")
			} else {
				c.Header("Access-Control-Allow-Credentials", "true")
			}
		} else {
			c.Header("Access-Control-Allow-Origin", "*")
		}
		c.Header("Access-Control-Allow-Methods", "GET, POST, PATCH, PUT, DELETE, OPTIONS")
		c.Header("Access-Control-Allow-Headers", "Origin, Content-Type, Authorization, If-Match, Last-Event-ID, X-Kandev-Interim-Settings-Interlock, Upgrade, Connection, Sec-WebSocket-Key, Sec-WebSocket-Version, Sec-WebSocket-Protocol")
		c.Header("Access-Control-Expose-Headers", "WWW-Authenticate")

		if c.Request.Method == "OPTIONS" {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}

		c.Next()
	}
}
