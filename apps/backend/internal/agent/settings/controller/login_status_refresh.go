package controller

import (
	"context"
	"time"

	"go.uber.org/zap"
)

// loginStatusRefreshTimeout bounds the probe that follows a login session.
const loginStatusRefreshTimeout = 60 * time.Second

// RefreshAgentStatusAfterLogin re-probes an agent whose login session ended and
// broadcasts the resulting snapshot. It returns without waiting for the probe.
// IDs that are not inference agents, such as host shells, are ignored.
func (c *Controller) RefreshAgentStatusAfterLogin(agentID string) {
	if c == nil || c.hostUtility == nil {
		return
	}
	if _, ok := c.agentRegistry.GetInferenceAgent(agentID); !ok {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), loginStatusRefreshTimeout)
		defer cancel()
		if _, err := c.hostUtility.Refresh(ctx, agentID); err != nil {
			c.logger.Debug("capability refresh after login failed",
				zap.String("agent", agentID), zap.Error(err))
		}
		c.BroadcastAvailableAgents()
	}()
}
