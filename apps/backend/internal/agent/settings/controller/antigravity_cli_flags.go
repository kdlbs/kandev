package controller

import (
	"github.com/kdlbs/kandev/apps/backend/internal/agent/agents"
	"github.com/kdlbs/kandev/apps/backend/internal/agent/settings/cliflags"
	"github.com/kdlbs/kandev/apps/backend/internal/agent/settings/models"
)

func normalizeAntigravityCLIFlags(agentID string, flags []models.CLIFlag) []models.CLIFlag {
	if agentID != agents.AntigravityACPAgentID {
		return flags
	}
	return cliflags.NormalizeExactFlag(flags, cliflags.AntigravitySkipPermissionsFlag)
}
