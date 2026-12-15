package backendapp

import (
	"strings"

	"github.com/kandev/kandev/internal/webapp"
)

// serverOnlyPath reports paths the dev web proxy must never forward to Vite,
// which would answer them with the HTML shell.
func serverOnlyPath(path string) bool {
	return strings.HasPrefix(path, "/api/") || path == websocketRoutePath || path == healthRoutePath || path == readyRoutePath ||
		webapp.ClassifyRoute(path).Kind == webapp.RouteKindPairing
}
