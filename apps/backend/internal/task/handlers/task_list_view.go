package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// parseTaskListView reads the uniform ?view= opt-in shared by multi-task HTTP
// routes. Omitted and "full" keep the canonical TaskDTO default; an explicit
// unknown value is a client error.
func parseTaskListView(c *gin.Context) (summary bool, ok bool) {
	switch c.Query("view") {
	case "", "full":
		return false, true
	case "summary":
		return true, true
	default:
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid view"})
		return false, false
	}
}
