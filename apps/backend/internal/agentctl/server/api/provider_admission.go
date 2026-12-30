package api

import (
	"net/http"

	"github.com/gin-gonic/gin"
	ws "github.com/kandev/kandev/pkg/websocket"
)

const agentActionStderr = "agent.stderr"
const agentActionListPermissions = "agent.permissions.list"
const reasonProviderReplacementPending = "provider_replacement_pending"
const agentActionCancel = "agent.cancel"
const providerReasonKey = "reason"
const agentActionBackgroundProbe = "agent.background.probe"
const agentActionReplacementProbe = "agent.replacement.probe"
const agentActionBackgroundBlock = "agent.background.block_requests"

func (s *Server) providerAdmissionMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		release, err := s.procMgr.BeginProviderOperation("")
		if err != nil {
			c.AbortWithStatusJSON(http.StatusConflict, gin.H{errKey: "provider replacement is in progress", providerReasonKey: reasonProviderReplacementPending})
			return
		}
		defer release()
		c.Next()
	}
}

func providerActionNeedsAdmission(action string) bool {
	switch action {
	case agentActionStderr, agentActionListPermissions, "agent.permissions.cancel", agentActionCancel,
		agentActionBackgroundProbe, agentActionReplacementProbe, agentActionBackgroundBlock, "agent.auth.status":
		return false
	default:
		return true
	}
}

func (s *Server) providerAdmissionError(msg *ws.Message) *ws.Message {
	response, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeConflict, "provider replacement is in progress", map[string]any{providerReasonKey: reasonProviderReplacementPending})
	return response
}
