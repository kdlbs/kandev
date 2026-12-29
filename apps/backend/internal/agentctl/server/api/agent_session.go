package api

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/kandev/kandev/internal/agentctl/server/adapter"
	"github.com/kandev/kandev/internal/agentctl/server/process"
)

// AgentSessionAssociation is authenticated evidence that binds a live native
// conversation to the Kandev session and delivery generation that own it.
type AgentSessionAssociation struct {
	InstanceID            string `json:"instance_id"`
	SessionID             string `json:"session_id"`
	IncarnationID         string `json:"incarnation_id"`
	HarnessGeneration     uint64 `json:"harness_generation"`
	NativeSessionID       string `json:"native_session_id"`
	AgentStatus           string `json:"agent_status"`
	SupportsSessionResume *bool  `json:"supports_session_resume,omitempty"`
	SupportsSessionLoad   *bool  `json:"supports_session_load,omitempty"`
}

func (s *Server) handleAgentSessionAssociation(c *gin.Context) {
	if s.procMgr == nil || s.cfg == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"code": "AGENT_SESSION_UNAVAILABLE"})
		return
	}
	generation := s.procMgr.ProcessGeneration()
	agentAdapter := s.procMgr.GetAdapter()
	association := AgentSessionAssociation{
		InstanceID:        s.cfg.InstanceID,
		SessionID:         s.cfg.SessionID,
		IncarnationID:     s.cfg.DeliveryIncarnationID,
		HarnessGeneration: s.cfg.DeliveryHarnessGeneration,
		AgentStatus:       string(s.procMgr.Status()),
	}
	if agentAdapter != nil {
		association.NativeSessionID = agentAdapter.GetSessionID()
		if association.NativeSessionID != "" && association.AgentStatus == string(process.StatusRunning) {
			var resume, load bool
			if capabilities, ok := agentAdapter.(adapter.SessionCapabilityProvider); ok {
				resume, load = capabilities.SupportsSessionResume(), capabilities.SupportsSessionLoad()
			}
			association.SupportsSessionResume, association.SupportsSessionLoad = &resume, &load
		}
	}
	if s.procMgr.GetAdapter() != agentAdapter || s.procMgr.Status() != process.Status(association.AgentStatus) ||
		s.procMgr.ProcessGeneration() != generation {
		association.NativeSessionID = ""
		association.SupportsSessionResume, association.SupportsSessionLoad = nil, nil
	}
	c.JSON(http.StatusOK, association)
}
